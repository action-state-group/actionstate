// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/action-state-group/actionstate/engine/go/pack"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// v1CodeChecksExtension is the holder's own bundle's member saying what the
// everyday rules' code checks answered, rule by rule (evidencebook#2875), so
// that the judged half runs only on what they did not answer. It is not signed,
// and no copy made for someone else carries it.
const v1CodeChecksExtension = "x-deal-code-checks/v0"

// v1CodeChecks is that member. RulesetID and DefinitionDigest are null when
// no check of the deal ran the everyday rules.
type v1CodeChecks struct {
	// Closed is the report's computed "settled": v1 has no close record, and a
	// settled deal has no payment left.
	Closed           bool          `json:"closed"`
	RulesetID        *string       `json:"ruleset_id"`
	DefinitionDigest *string       `json:"definition_digest"`
	Rules            []v1CodeCheck `json:"rules"`
}

// v1CodeCheck is one rule's answer. Record is a record of the same bundle for
// the judged half to cite, its root (a check is private to the holder's
// journal, so no bundle holds it); Verdict is the digest of the check's verdict
// record, a name only. Both are null when the rule is not_run.
type v1CodeCheck struct {
	Rule    int     `json:"rule"`
	RuleID  string  `json:"rule_id"`
	Answer  string  `json:"answer"`
	Record  *string `json:"record"`
	Verdict *string `json:"verdict"`
}

const everydayRuleset = "asg/everyday/"

var everydayRuleID = regexp.MustCompile(`^r([0-9]{2})-`)

// codeAnswerRank orders the answers when a rule has several: the highest
// stands.
var codeAnswerRank = map[string]int{"not_run": 0, "not_applicable": 1, "pass": 2, "not_evaluable": 3, "fail": 4}

// v1CodeChecksOf folds the everyday rules' findings of the deal's checks. Only
// a check whose action went ahead counts: one that passed, or one the answer to
// which let it proceed. A check that held an action nobody then allowed is not
// the deal's fail. Checks under different versions of the rules are not mixed:
// the newest one's definition digest is read, and no other.
func v1CodeChecksOf(events []sealedEvent, settled bool) v1CodeChecks {
	out := v1CodeChecks{Closed: settled, Rules: []v1CodeCheck{}}
	allowed := map[string]bool{}
	for _, se := range events {
		if a := se.Event.Approval; se.Event.Kind == "approval" && a != nil && a.Proceed && a.Reason == "" {
			allowed[a.Check] = true
		}
	}
	var ran, ahead []sealedEvent
	for _, se := range events {
		ck := se.Event.Check
		if se.Event.Kind != "check" || ck == nil || ck.Rules == nil || ck.Rules.Status != "evaluated" ||
			!strings.HasPrefix(ck.Rules.RulesetID, everydayRuleset) {
			continue
		}
		ran = append(ran, se)
		if ck.Verdict == "pass" || allowed[se.CapsuleID] {
			ahead = append(ahead, se)
		}
	}
	if len(ran) == 0 {
		return out
	}
	newest := ran[len(ran)-1]
	if len(ahead) > 0 {
		newest = ahead[len(ahead)-1]
	}
	id, digest := newest.Event.Check.Rules.RulesetID, newest.Event.Check.Rules.DefinitionDigest
	out.RulesetID, out.DefinitionDigest = &id, &digest

	byID := map[string]v1CodeCheck{}
	rule := func(ruleID string) (v1CodeCheck, bool) {
		m := everydayRuleID.FindStringSubmatch(ruleID)
		if m == nil {
			return v1CodeCheck{}, false
		}
		if c, ok := byID[ruleID]; ok {
			return c, true
		}
		n, _ := strconv.Atoi(m[1])
		return v1CodeCheck{Rule: n, RuleID: ruleID, Answer: "not_run"}, true
	}
	// Every rule of the pack, when this build embeds it: a rule no finding
	// names (a spending limit the host left unchecked) is listed as not_run.
	for _, ruleID := range embeddedRuleIDs(id, digest) {
		if c, ok := rule(ruleID); ok {
			byID[ruleID] = c
		}
	}
	for _, se := range ahead {
		if se.Event.Check.Rules.DefinitionDigest != digest {
			continue
		}
		verdict := se.Digest
		for _, f := range se.Event.Check.Rules.Findings {
			// A rule with several limits has a finding each, "<rule>#<limit>".
			ruleID, _, _ := strings.Cut(f.ID, "#")
			c, ok := rule(ruleID)
			if !ok {
				continue
			}
			answer := f.Verdict
			if isDeclaredRule(f) {
				answer = "not_run"
			}
			// "unchecked" and any word not ranked here answer nothing.
			if codeAnswerRank[answer] > codeAnswerRank[c.Answer] {
				c.Answer, c.Verdict = answer, &verdict
			}
			byID[ruleID] = c
		}
	}
	for _, c := range byID {
		out.Rules = append(out.Rules, c)
	}
	slices.SortFunc(out.Rules, func(a, b v1CodeCheck) int { return strings.Compare(a.RuleID, b.RuleID) })
	return out
}

// citeRoot sets every answered rule's record to the bundle's root.
func (c *v1CodeChecks) citeRoot(root string) {
	for i := range c.Rules {
		if c.Rules[i].Answer != "not_run" {
			c.Rules[i].Record = &root
		}
	}
}

// withCodeChecks adds the member to the built bundle, whose root the answered
// rules cite.
func withCodeChecks(bundle []byte, checks v1CodeChecks) ([]byte, error) {
	var b map[string]interface{}
	dec := json.NewDecoder(bytes.NewReader(bundle))
	dec.UseNumber()
	if err := dec.Decode(&b); err != nil {
		return nil, err
	}
	root, _ := b["root"].(string)
	exts, ok := b["extensions"].(map[string]interface{})
	if root == "" || !ok {
		return nil, fmt.Errorf("%w: the bundle has no root or no extensions to carry the rule answers", cli.ErrConflict)
	}
	checks.citeRoot(root)
	exts[v1CodeChecksExtension] = checks
	// The bundle keeps its text as built: no HTML escaping of it.
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(b); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// embeddedRuleIDs are the rule ids of the embedded pack with this id and
// definition digest, none when this build does not embed it.
func embeddedRuleIDs(id, digest string) []string {
	for _, e := range pack.Embedded() {
		p, err := e.Load()
		if err != nil || p.ID != id || p.DefinitionDigest != digest {
			continue
		}
		ids := make([]string, 0, len(p.Rules))
		for _, r := range p.Rules {
			ids = append(ids, r.ID)
		}
		return ids
	}
	return nil
}
