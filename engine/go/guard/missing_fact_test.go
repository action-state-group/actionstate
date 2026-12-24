package guard

import (
	"slices"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/engine/go/pack"
)

// A covered action with a missing fact is not evaluable under
// asg/everyday/0.3.11 (actionstate#2875): a rule that asks carries
// disposition ask and escalates; a rule that only records carries none and
// leaves an allow standing. The cases are the missing-facts vectors.
func TestMissingFactReports(t *testing.T) {
	asked := map[string][]string{
		"ordinary":                  nil,
		"no-recurrence":             nil,
		"no-account-ref":            nil,
		"no-recipient-role":         {"r03"},
		"no-amount":                 {"r05"},
		"no-refundable":             {"r08"},
		"no-change-count":           {"r09"},
		"unreadable-offer-count":    {"r10"},
		"message-with-no-recipient": {"r13"},
		"no-rail":                   {"r20"},
		"cited-task-record-absent":  {"r26"},
		"several":                   {"r08", "r09", "r20"},
	}
	recorded := map[string]string{"no-recurrence": "r07", "no-account-ref": "r19", "ordinary": "r10"}
	seen := 0
	engines := conformanceEngines(t)
	for name, set := range readConformanceSets(t) {
		if name != "missing-facts.json" {
			continue
		}
		for _, c := range set.Cases {
			want, ok := asked[c.Case]
			if !ok {
				t.Fatalf("case %s has no expectation here", c.Case)
			}
			seen++
			e, raw := caseInput(t, engines, c)
			steps, refused := ledgerSteps(t, e, c, raw)
			if refused != "" {
				t.Fatalf("%s: %s", c.Case, refused)
			}
			last := steps[len(steps)-1]
			if c.Case == "ordinary" {
				twoDealsNeverAllowed(t, e, steps)
			}
			r := e.Report(last.action, last.raw)
			var got []string
			found := recorded[c.Case] == ""
			for _, rule := range r.Rules {
				id, _, _ := strings.Cut(rule.Rule, "-")
				if rule.Verdict == VerdictNotEvaluable && rule.Disposition == DispositionAsk && rule.Check != "" {
					got = append(got, id)
				}
				if id == recorded[c.Case] {
					found = rule.Verdict == VerdictNotEvaluable && rule.Disposition == "" && rule.Check == ""
				}
			}
			slices.Sort(got)
			wantDecision := Allow
			if len(want) > 0 {
				wantDecision = Escalate
			}
			// The disclosure also fails the gate rules, so it escalates.
			if !slices.Equal(got, want) || !found || r.Decision != wantDecision {
				t.Errorf("%s: decision %s, asked %v, record-only row ok %v; want %s %v", c.Case, r.Decision, got, found, wantDecision, want)
			}
		}
	}
	if seen != len(asked) {
		t.Fatalf("%d of %d cases ran", seen, len(asked))
	}
}

// Which missing fact is only recorded is applied here, not at sealing: for each
// rule asg/everyday/0.3.11 records on, every other fact its check can miss
// keeps the check and asks (actionstate#2875).
func TestOnlyTheListedMissingFactIsRecorded(t *testing.T) {
	var e *Engine
	for _, c := range conformanceEngines(t) {
		if c.pack.ID == "asg/everyday/0.3.11" {
			e = c
		}
	}
	if e == nil {
		t.Fatal("no asg/everyday/0.3.11 engine")
	}
	rules := map[string]pack.Rule{}
	for _, r := range e.pack.Rules {
		id, _, _ := strings.Cut(r.ID, "-")
		rules[id] = r
	}
	for id, facts := range map[string]map[string]bool{ // fact -> only recorded
		"r07": {"recurrence": true},
		"r10": {"offer_fields_changed": true, "offer_fields_basis": false},
		"r19": {"target": true, "counterparty_account_ref": true},
		"r21": {"channel": true, "first_contact_channel": true},
		"r22": {"upfront_amount_minor": true},
		"r26": {"task_authority_ref": true, "task_authority_record": false},
	} {
		rule := rules[id]
		for fact, recorded := range facts {
			res, blocks := e.ruleResult(rule.ID, Action{}, missingField(rule.Check, "m", fact))
			if res.Verdict != VerdictNotEvaluable || blocks == recorded || (res.Check == "") != recorded {
				t.Errorf("%s missing %s: verdict %s, check %q, holds %v; want recorded %v", id, fact, res.Verdict, res.Check, blocks, recorded)
			}
		}
	}
}

// twoDealsNeverAllowed: the same allowed purchase, its record naming two
// different deals, is not allowed, and the marker row names no check, so the
// verdict alone asks for the signature (actionstate#2875).
func twoDealsNeverAllowed(t *testing.T, e *Engine, steps []replayStep) {
	t.Helper()
	var ledger []Record
	for _, step := range steps[:len(steps)-1] {
		ledger = append(ledger, RecordFor(step.action, step.raw))
	}
	a := steps[len(steps)-1].action
	a.dealIDConflict = true
	d, err := e.Check(a, MemoryHistory(ledger))
	if err != nil {
		t.Fatal(err)
	}
	r := e.Report(a, d)
	marked := slices.ContainsFunc(r.Rules, func(rule RuleResult) bool {
		return rule.Rule == DealIDConflictRow && rule.Check == "" && rule.Disposition == ""
	})
	if (r.Decision == Allow && !r.Refused) || !marked {
		t.Errorf("two deals: decision %s, refused %v, marker row %v", r.Decision, r.Refused, marked)
	}
}
