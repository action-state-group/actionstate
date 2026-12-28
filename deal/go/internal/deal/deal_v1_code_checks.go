// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"maps"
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
	// Approval, on a fail only, says whether the person said yes to the action
	// the rule failed on: "given", "missing" or "unknown".
	Approval string `json:"approval,omitempty"`
	// NotRunReason, on a not_run only, says why when it is not that no check
	// measures the rule: notRunOlderTool.
	NotRunReason string `json:"not_run_reason,omitempty"`
	// NotEvaluableReason, on a not_evaluable only, says that no check ran:
	// notEvaluableUnchecked.
	NotEvaluableReason string `json:"not_evaluable_reason,omitempty"`
}

const (
	// notRunOlderTool: the check ran from a tool that sends no agent_effort.
	notRunOlderTool = "older_tool"
	// notEvaluableUnchecked: the deal took a purchase no everyday check ran
	// for.
	notEvaluableUnchecked = "purchase_not_checked"
	// notesNotSent starts the reason the engine gives that rule then
	// (capsule-engine's guard effortNotSent).
	notesNotSent = "the tool sent no notes of what the agent did before this"
	// effortRuleID is the everyday rule on what was recorded before a
	// purchase (asg/everyday 0.3.12).
	effortRuleID = "r28-record-how-the-purchase-was-chosen"
)

// codeAnswerWeight orders two findings of one rule: codeAnswerRank's order,
// with an older tool's not_run above a rule that does not apply and below any
// answer.
func codeAnswerWeight(answer, notRunReason string) int {
	if notRunReason == notRunOlderTool {
		return 2*codeAnswerRank["not_applicable"] + 1
	}
	return 2 * codeAnswerRank[answer]
}

// counted purchases are the classes the rule on recorded notes counts.
var countedPurchases = []string{classMoneyPurchase, classBookingCreate}

// cancelled says whether the deal holds a cancellation.
func cancelled(events []sealedEvent) bool {
	return slices.ContainsFunc(events, func(se sealedEvent) bool {
		return se.Event.Kind == "act" && se.Event.Act != nil && se.Event.Act.Action == "cancel"
	})
}

// paymentFailed says whether the deal holds a payment that failed.
func paymentFailed(events []sealedEvent) bool {
	return slices.ContainsFunc(events, func(se sealedEvent) bool {
		return se.Event.Kind == "act" && se.Event.Act != nil && failedPayment(*se.Event.Act)
	})
}

// failedPayment says whether an act is a payment that failed (failedActStep):
// its approval stays used and it keeps no amount and no direction.
func failedPayment(a dealAct) bool {
	return a.Action == "pay" && a.AuthorizedBy != "" && a.AmountMinor == nil && a.Direction == ""
}

// returnAct says whether an act is a return sent: an x-deal-v1 return is kept
// as a commit that names it (v1ActEvent).
func returnAct(a dealAct) bool {
	return a.Action == "commit" && (a.Description == xdealv1.ActReturnUsed || a.Description == xdealv1.ActReturnUnused)
}

// returnCheck is the check a return cites, through the approval that
// authorized it; "" for any other act, and for a return that cites none.
func returnCheck(events []sealedEvent, a dealAct) string {
	if !returnAct(a) || a.AuthorizedBy == "" {
		return ""
	}
	for _, se := range events {
		if se.CapsuleID == a.AuthorizedBy && se.Event.Approval != nil {
			return se.Event.Approval.Check
		}
	}
	return ""
}

// returnChecks names the checks the deal's returns cite: each is about its
// return, so it replaces no purchase's check and precedes no purchase.
func returnChecks(events []sealedEvent) map[string]bool {
	out := map[string]bool{}
	for _, se := range events {
		if ev := se.Event; ev.Kind == "act" && ev.Act != nil {
			if check := returnCheck(events, *ev.Act); check != "" {
				out[check] = true
			}
		}
	}
	return out
}

// purchaseAct says whether an event of this deal is a purchase taken: a failed
// payment is none, and neither is a return.
func purchaseAct(events []sealedEvent, ev dealEvent) bool {
	if len(events) == 0 || events[0].Event.Open == nil || ev.Kind != "act" || ev.Act == nil || ev.Act.Direction == "in" || failedPayment(*ev.Act) || returnAct(*ev.Act) {
		return false
	}
	return slices.Contains(countedPurchases,
		dealRoleActionClass(dealRole(events), events[0].Event.Open.Type, ev.Act.Action, ev.Act.Direction))
}

// everydayEvaluated says whether an event is a check the everyday rules ran.
func everydayEvaluated(ev dealEvent) bool {
	ck := ev.Check
	return ev.Kind == "check" && ck != nil && ck.Rules != nil && ck.Rules.Status == "evaluated" &&
		strings.HasPrefix(ck.Rules.RulesetID, everydayRuleset)
}

// replacedChecks names the checks of a purchase that a later permitted check
// of the same purchase replaced: the rule on recorded notes reads the latest
// one before the purchase, not the worst.
func replacedChecks(events []sealedEvent, permitted map[string]string) map[string]bool {
	latest, out := map[string]string{}, returnChecks(events)
	returns := returnChecks(events)
	// failed are the checks whose payment failed: they bought nothing, so once
	// the deal holds a purchase they answer nothing for it.
	failed, bought := map[string]bool{}, false
	for _, se := range events {
		switch ev := se.Event; {
		case everydayEvaluated(ev) && permitted[se.CapsuleID] != "" && !returns[se.CapsuleID]:
			if before, ok := latest[ev.Check.Action]; ok {
				out[before] = true
			}
			latest[ev.Check.Action] = se.CapsuleID
		case ev.Kind == "act" && ev.Act != nil && failedPayment(*ev.Act):
			if check := latest[ev.Act.Action]; check != "" {
				failed[check] = true
			}
		case purchaseAct(events, ev):
			bought = true
			delete(failed, latest[ev.Act.Action])
			delete(latest, ev.Act.Action)
		}
	}
	if bought {
		maps.Copy(out, failed)
	}
	return out
}

// purchases says whether the deal took a purchase at all, and whether it took
// one that no everyday check of that action preceded.
func purchases(events []sealedEvent) (any, unchecked bool) {
	checked, returns := map[string]bool{}, returnChecks(events)
	for _, se := range events {
		switch ev := se.Event; {
		case everydayEvaluated(ev) && !returns[se.CapsuleID]:
			checked[ev.Check.Action] = true // until the next action of that kind
		case purchaseAct(events, ev):
			any = true
			unchecked = unchecked || !checked[ev.Act.Action]
			delete(checked, ev.Act.Action)
		}
	}
	return any, unchecked
}

const everydayRuleset = "asg/everyday/"

var everydayRuleID = regexp.MustCompile(`^r([0-9]{2})-`)

// codeAnswerRank orders the answers when a rule has several: the highest
// stands.
var codeAnswerRank = map[string]int{"not_run": 0, "not_applicable": 1, "pass": 2, "not_evaluable": 3, "fail": 4}

// approvalRank orders a rule's failing actions: the worst one stands.
var approvalRank = map[string]int{"given": 1, "unknown": 2, "missing": 3}

// checkApprovals says, for every check whose action went ahead or was allowed
// to, what the journal holds of the person's yes to it. An act or a telling
// follows the latest check of its action. "missing": one followed with no
// authorization, so no yes to that very action was on record before it (a
// refusal, a later yes, changed details). "given": the person allowed the
// check, and nothing went ahead without it. "unknown": the check did not ask.
// A check that held an action nothing then recorded or allowed is not listed.
func checkApprovals(events []sealedEvent) map[string]string {
	out := map[string]string{}
	latest := map[string]string{} // action -> its latest check
	missing := map[string]bool{}
	// A check answered anything but proceed: no later yes to it counts
	// (actionstate#2969).
	saidNo := map[string]bool{}
	approves := map[string]string{} // approval -> the check it answers
	for _, se := range events {
		action, authorized := "", ""
		switch ev := se.Event; {
		case ev.Kind == "check" && ev.Check != nil:
			latest[ev.Check.Action] = se.CapsuleID
			if ev.Check.Verdict == "pass" {
				out[se.CapsuleID] = "unknown"
			}
		case ev.Kind == "approval" && ev.Approval != nil:
			// "user" answered in their own words, "agent_card" answered the card;
			// either authorizes a payment (xdealv1 personApprover).
			approves[se.CapsuleID] = ev.Approval.Check
			switch a := ev.Approval; {
			case !a.Proceed:
				saidNo[a.Check] = true
				delete(out, a.Check)
			case !saidNo[a.Check] && a.Reason == "" && (a.Approver == "user" || a.Approver == "agent_card"):
				out[a.Check] = "given"
			}
		case ev.Kind == "act" && ev.Act != nil && !refundCredit(*ev.Act):
			action, authorized = ev.Act.Action, ev.Act.AuthorizedBy
		case ev.Kind == "disclosure" && ev.Disclosure != nil:
			action, authorized = ev.Disclosure.action(), ev.Disclosure.AuthorizedBy
		}
		if check := latest[action]; action != "" && check != "" && (authorized == "" || saidNo[check]) {
			missing[check] = true
		}
		// The yes it names may be of an earlier check than the latest one.
		if check := approves[authorized]; action != "" && saidNo[check] {
			missing[check] = true
		}
	}
	for check := range missing {
		out[check] = "missing"
	}
	return out
}

// refundCredit is the act capsulectl itself writes for money received back
// (creditV1Refund): the other party sent it, so it is no action taken without a
// yes. A cancel the agent records unapproved is marked unchecked.
func refundCredit(a dealAct) bool {
	return a.Direction == "in" && a.Reverses != "" && !a.Unchecked && a.AuthorizedBy == ""
}

// v1CodeChecksOf folds the everyday rules' findings of the deal's checks. Only
// a check whose action went ahead or was allowed counts (checkApprovals): a
// check that held an action nobody then took or allowed is not the deal's fail.
// Checks under different versions of the rules are not mixed: the newest one's
// definition digest is read, and no other.
func v1CodeChecksOf(events []sealedEvent, settled bool) v1CodeChecks {
	out := v1CodeChecks{Closed: settled, Rules: []v1CodeCheck{}}
	approvals := checkApprovals(events)
	var ran, ahead []sealedEvent
	for _, se := range events {
		if !everydayEvaluated(se.Event) {
			continue
		}
		ran = append(ran, se)
		if approvals[se.CapsuleID] != "" {
			ahead = append(ahead, se)
		}
	}
	if len(ran) == 0 {
		// No ruleset to read, and still not the same as no purchase: the rule
		// on recorded notes says that no check ran.
		if bought, _ := purchases(events); bought {
			n, _ := strconv.Atoi(everydayRuleID.FindStringSubmatch(effortRuleID)[1])
			out.Rules = append(out.Rules, v1CodeCheck{Rule: n, RuleID: effortRuleID,
				Answer: "not_evaluable", NotEvaluableReason: notEvaluableUnchecked})
		}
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
	replaced := replacedChecks(events, approvals)
	for _, se := range ahead {
		if se.Event.Check.Rules.DefinitionDigest != digest {
			continue
		}
		verdict := se.Digest
		for _, f := range se.Event.Check.Rules.Findings {
			// A rule with several limits has a finding each, "<rule>#<limit>".
			ruleID, _, _ := strings.Cut(f.ID, "#")
			c, ok := rule(ruleID)
			if !ok || ruleID == effortRuleID && replaced[se.CapsuleID] {
				continue
			}
			answer, why := f.Verdict, ""
			if isDeclaredRule(f) {
				answer = "not_run"
			}
			if answer == "not_applicable" && strings.HasPrefix(f.Reason, notesNotSent) {
				answer, why = "not_run", notRunOlderTool
			}
			// "unchecked" and any word not ranked here answer nothing.
			approval := ""
			if answer == "fail" {
				approval = approvals[se.CapsuleID]
			}
			weight, held := codeAnswerWeight(answer, why), codeAnswerWeight(c.Answer, c.NotRunReason)
			if weight > held || weight == held && approvalRank[approval] > approvalRank[c.Approval] {
				c.Answer, c.Verdict, c.Approval, c.NotRunReason = answer, &verdict, approval, why
				if why != "" {
					c.Verdict = nil // a not_run cites no verdict
				}
			}
			byID[ruleID] = c
		}
	}
	// The rule on recorded notes reads the deal's purchases too: one never
	// checked is not_evaluable. With nothing bought, a deal settled, cancelled or
	// whose payment failed is out of the rule's scope, whatever a check in it
	// found; an older tool's deal still reads not checked.
	if c, ok := byID[effortRuleID]; ok {
		switch bought, unchecked := purchases(events); {
		case unchecked && c.Answer != "fail":
			c.Answer, c.Verdict, c.NotRunReason = "not_evaluable", nil, ""
			c.NotEvaluableReason = notEvaluableUnchecked
		case !bought && c.NotRunReason == "" && (settled || cancelled(events) || paymentFailed(events)):
			c.Answer, c.Verdict, c.Approval = "not_applicable", nil, ""
		}
		byID[effortRuleID] = c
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
