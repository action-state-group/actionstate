package guard

import (
	"slices"
	"strings"
	"testing"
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
