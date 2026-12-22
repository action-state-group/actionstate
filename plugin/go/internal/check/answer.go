// SPDX-License-Identifier: Apache-2.0

// Package check answers capsule-cli's check-plugin/v0 contract (capsule-cli
// docs/CHECK-PLUGIN.md; capsule-emit#536) with the rules check that
// capsule-engine already publishes: the Go guard's external check
// (capsule-engine go/guard/external, the evaluation of `capsule-engine guard
// check`).
//
// The action's payload is one external-check-input/v0 document: the record
// being checked and the history the caller read for it. The package reads no
// store and no profile, so it can only judge what the caller sent; which
// profile's history a pin allows is the caller's pin, not this package's.
// The result is one check-plugin-result/v0 answer: the engine's verdict mapped
// to allow, refuse or ask_human, with the ruleset identity and one reason per
// rule that stands against the action.
//
// Every reason is a fixed public string or a pack rule id of an embedded
// pack: the core seals reasons verbatim, so nothing of the record, its
// history, an item reference or an error text from the check may reach one.
package check

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/action-state-group/actionstate/engine/go/guard/external"
	"github.com/action-state-group/actionstate/engine/go/pack"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// Name and Version identify the plugin in every answer (the contract seals
// them with it).
const (
	Name    = "actionstate-check"
	Version = "v0"
)

// MaxInput bounds the check-plugin input that Run reads.
const MaxInput = 64 << 20

// Reason codes the plugin gives. A code for a rule is the rule's pack id.
const (
	CodePayloadRequired  = "payload_required"
	CodeInputInvalid     = "input_invalid"
	CodeCheckFailed      = "check_failed"
	CodeLimitsInvalid    = "limits_invalid"
	CodePackRequired     = "pack_required"
	CodeRulesPinConflict = "rules_pin_conflict"
	CodeRulesDeny        = "rules_deny"
	CodeRulesEscalate    = "rules_escalate"
	CodeNotEvaluable     = "not_evaluable"
	CodeRulesPass        = "rules_pass"
	CodeRuleset          = "ruleset"
)

// Config is what the user's pin fixes. The caller's input cannot change it.
type Config struct {
	// PackID names the embedded pack that is run. It is required: left empty
	// the engine would choose the pack from the caller's rules_pin or
	// party_role, which would let the input pick the policy.
	PackID string
	// Limits is a policy-profile/v0 document of limits the person set, or nil.
	Limits []byte
	// UncheckedCaps are the caps periods the person set no limit for
	// (external.PeriodPerAction, external.PeriodWindow).
	UncheckedCaps []string
}

// decisions maps the engine's verdict to the contract's decision. A verdict
// the table does not hold is refused, never allowed. not_evaluable is a
// refusal, not a question for a person: that is a product choice (Sherlock2's
// recommendation on the evidencebook#1298 plan; Steven's to confirm), not
// something the contract decides, since ask_human would also keep the action
// from running until a person answers. The deal checker's
// adapter maps it to ask_human; the reason code not_evaluable keeps a refusal
// from reading as a denial. This table is the one place the mapping lives.
var decisions = map[string]struct{ decision, code string }{
	"allow":         {cli.DecisionAllow, CodeRulesPass},
	"deny":          {cli.DecisionRefuse, CodeRulesDeny},
	"escalate":      {cli.DecisionAskHuman, CodeRulesEscalate},
	"not_evaluable": {cli.DecisionRefuse, CodeNotEvaluable},
}

// Answer runs the check on in under cfg. It never returns an error: a
// check that cannot be made is a refusal, and its reason says which step.
func Answer(in cli.CheckInput, cfg Config) cli.CheckAnswer {
	if len(bytes.TrimSpace(in.Action.Payload)) == 0 {
		return refuse(CodePayloadRequired, "the check reads the record and its history from the action's payload, so the pin needs send_payload: true; nothing was checked")
	}
	if cfg.PackID == "" {
		return refuse(CodePackRequired, "the pin names no rules pack; the check does not let the payload choose one, so nothing was checked")
	}
	res, err := external.Check(in.Action.Payload, cfg.PackID, cfg.Limits, cfg.UncheckedCaps)
	switch {
	case errors.Is(err, external.ErrLimitsProfile):
		return refuse(CodeLimitsInvalid, "the limits the pin names are not a valid policy-profile/v0 document; nothing was checked")
	case err != nil:
		// The engine's error names the step and, for a schema failure, a path
		// that can hold member names the caller chose, so its text is never
		// sealed; the reason names the possible causes instead.
		return refuse(CodeInputInvalid, "the payload is not a valid external-check-input/v0 document, or the pin names a pack, period or limits the check does not accept for it; nothing was checked")
	}
	if !pinHolds(in.Action.Payload, res) {
		return refuse(CodeRulesPinConflict, "the payload's rules_pin names a pack or definition digest other than the pack the pin runs; nothing was allowed")
	}
	return fromResult(res)
}

// pinHolds says whether the payload's own rules_pin, when it has one, agrees
// with the ruleset that ran. The engine skips that pin when a pack is named,
// so an answer could otherwise carry a digest the input did not ask for. The
// payload was accepted by the engine's schema, so a malformed pin cannot be
// here.
func pinHolds(payload []byte, res external.Result) bool {
	var p struct {
		Pin *struct {
			Pack    string   `json:"pack"`
			Digests []string `json:"definition_digests"`
		} `json:"rules_pin"`
	}
	if json.Unmarshal(payload, &p) != nil || p.Pin == nil {
		return true
	}
	if p.Pin.Pack != "" && p.Pin.Pack != res.RulesetID {
		return false
	}
	return len(p.Pin.Digests) == 0 || slices.Contains(p.Pin.Digests, res.DefinitionDigest)
}

func fromResult(res external.Result) cli.CheckAnswer {
	d, ok := decisions[res.Verdict]
	if !ok {
		return refuse(CodeCheckFailed, "the check gave a verdict this plugin does not know; nothing was allowed")
	}
	ans := cli.CheckAnswer{Schema: cli.CheckResultSchema, Decision: d.decision, Plugin: cli.CheckPluginID{Name: Name, Version: Version}}
	ans.Reasons = append(ans.Reasons, cli.CheckReason{Code: d.code, Text: lead(d.decision, res.Verdict)})
	ids := packRuleIDs()
	seen := map[string]bool{}
	for _, f := range res.Findings {
		// A rule counts when it fails or cannot be evaluated, or when the
		// engine's own disposition says it moved the decision (a rule can be
		// not_applicable and still deny).
		// A rule left unevaluated is a reason only when nothing else decided:
		// the engine reports a rule no check measures as not_evaluable with
		// no effect on the decision.
		// A finding with no check is a rule the pack declares and nothing
		// measures: never a reason.
		notEvaluated := f.Verdict == "not_evaluable" && res.Verdict == "not_evaluable" && f.Check != ""
		if f.Verdict != "fail" && !notEvaluated && f.Disposition == "" {
			continue
		}
		id, _, _ := strings.Cut(f.ID, "#")
		if !ids[id] || seen[id] {
			// An id that is not a rule of an embedded pack is never sealed (it
			// could be an item reference); a rule with two findings (the
			// spending limits) is one reason.
			continue
		}
		seen[id] = true
		ans.Reasons = append(ans.Reasons, cli.CheckReason{Code: id, Text: ruleText(id, f)})
	}
	// The ruleset's identity is public: which rules were applied, and the
	// digest that pins them.
	{
		ans.Reasons = append(ans.Reasons, cli.CheckReason{Code: CodeRuleset, Text: fmt.Sprintf("ruleset %s, definition digest %s", res.RulesetID, res.DefinitionDigest)})
	}
	return ans
}

// ruleText says in fixed words what the rule did: it denied the action, asked
// for a person, or could not be evaluated.
func ruleText(id string, f external.Finding) string {
	switch {
	case f.Verdict == "not_evaluable" && f.Disposition == "deny":
		return "rule " + id + " could not be evaluated, so its fallback applies: it denies the action"
	case f.Verdict == "not_evaluable" && f.Disposition != "":
		return "rule " + id + " could not be evaluated, so its fallback applies: it asks for a person"
	case f.Disposition == "deny":
		return "rule " + id + " denies the action"
	case f.Verdict == "not_evaluable":
		return "rule " + id + " could not be evaluated"
	}
	return "rule " + id + " asks for a person"
}

func lead(decision, verdict string) string {
	switch {
	case decision == cli.DecisionAllow:
		return "no rule of the ruleset stands against the action"
	case verdict == "not_evaluable":
		return "the ruleset could not decide, so the action is refused"
	case decision == cli.DecisionRefuse:
		return "a rule of the ruleset denies the action"
	}
	return "the action needs a person's answer"
}

func refuse(code, text string) cli.CheckAnswer {
	return cli.CheckAnswer{
		Schema:   cli.CheckResultSchema,
		Decision: cli.DecisionRefuse,
		Reasons:  []cli.CheckReason{{Code: code, Text: text}},
		Plugin:   cli.CheckPluginID{Name: Name, Version: Version},
	}
}

var (
	idsOnce sync.Once
	idsSet  map[string]bool
)

// packRuleIDs is the rule ids of every embedded pack, which are public.
func packRuleIDs() map[string]bool {
	idsOnce.Do(func() {
		idsSet = map[string]bool{}
		for _, e := range pack.Embedded() {
			p, err := e.Load()
			if err != nil {
				continue
			}
			for _, r := range p.Rules {
				idsSet[r.ID] = true
			}
		}
	})
	return idsSet
}

// Encode is the one JSON object the plugin prints, and its newline.
func Encode(a cli.CheckAnswer) ([]byte, error) {
	b, err := json.Marshal(a)
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}
