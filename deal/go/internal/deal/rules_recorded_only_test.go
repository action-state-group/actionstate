package deal

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// From asg/everyday/0.3.11 an unevaluated rule with no disposition is only
// recorded: it holds nothing and is no reason on the card (actionstate#2875).
// Older packs and other rulesets keep holding on it, and an overall
// not_evaluable holds whatever its findings say.
func TestRecordedOnly(t *testing.T) {
	finding := dealRulesFinding{ID: "r21-unexpected-channel-change", Verdict: "not_evaluable"}
	rules := func(id, verdict string) *dealRules {
		return &dealRules{Status: "evaluated", RulesetID: id, Verdict: verdict, Findings: []dealRulesFinding{finding}}
	}
	assert.True(t, recordedOnly(rules("asg/everyday/0.3.11", "allow"), finding))
	assert.True(t, recordedOnly(rules("asg/everyday/0.3.12", "escalate"), finding))
	assert.True(t, recordedOnly(rules("asg/everyday/0.4.0", "allow"), finding))
	for _, r := range []*dealRules{
		rules("asg/everyday/0.3.10", "allow"),
		rules("asg/everyday/0.3.11", "not_evaluable"),
		rules("stub-rules/0.3.11", "allow"),
		rules("asg/everyday/0.3.+11", "allow"),
		rules("asg/everyday/0.4.-1", "allow"),
		rules("asg/everyday/0.3.011", "allow"),
	} {
		assert.False(t, recordedOnly(r, finding), "%s %s", r.RulesetID, r.Verdict)
	}
	measured := finding
	measured.Check = "channel_change/1.1.0"
	assert.False(t, recordedOnly(rules("asg/everyday/0.3.11", "allow"), measured), "a finding naming its check is measured")
	asking := finding
	asking.Disposition = "ask"
	assert.False(t, recordedOnly(rules("asg/everyday/0.3.11", "escalate"), asking))

	assert.Empty(t, rulesDifferences(rules("asg/everyday/0.3.11", "allow")))
	assert.Len(t, rulesDifferences(rules("asg/everyday/0.3.10", "allow")), 1)
}

// The refund reason stands alone only when nothing else failed or went
// unchecked.
func TestRefundUnknown(t *testing.T) {
	refund := dealRulesFinding{ID: "r08-non-refundable-or-hard-to-undo", Check: "refundability/1.1.0", Verdict: "not_evaluable", Disposition: "ask"}
	check := func(findings ...dealRulesFinding) dealCheckResult {
		return dealCheckResult{Rules: &dealRules{Status: "evaluated", RulesetID: "asg/everyday/0.3.11", Verdict: "escalate", Findings: findings}}
	}
	recorded := dealRulesFinding{ID: "r21-unexpected-channel-change", Verdict: "not_evaluable"}
	assert.True(t, refundUnknownAlone(check(refund, recorded)))
	failing := check(refund, dealRulesFinding{ID: "r06-new-merchant", Verdict: "fail", Disposition: "ask"})
	assert.True(t, refundUnknown(failing))
	assert.False(t, refundUnknownAlone(failing))
	assert.False(t, refundUnknown(check(recorded)))
	assert.False(t, refundUnknown(dealCheckResult{}))
}

// An answer of 0.3.11 that drops a finding's check where the pack does not
// only record the rule is refused before it is sealed.
func TestCheckerUnnamed(t *testing.T) {
	answer := func(ruleset, finding string) []byte {
		return []byte(`{"ruleset_id":"` + ruleset + `","findings":[` + finding + `]}`)
	}
	for _, finding := range []string{
		`{"id":"r07-subscription-or-free-trial","verdict":"not_evaluable","reason":"the deal states no recurrence"}`,
		`{"id":"r14-message","verdict":"not_evaluable","reason":"declared, not measured"}`,
		`{"id":"r14-message","verdict":"not_evaluable","reason":"deal body has no action"}`,
		`{"id":"deal_id_conflict","verdict":"not_evaluable","reason":"the record states its deal twice"}`,
		`{"id":"r26-inside-the-task","verdict":"not_evaluable","reason":"the deal states no task_authority_ref"}`,
		`{"id":"r10-terms-changed","verdict":"not_evaluable","reason":"the deal states no offer_fields_changed"}`,
		`{"id":"r08-non-refundable","check":"refundability/1.1.0","verdict":"not_evaluable","disposition":"ask"}`,
		`{"id":"r08-non-refundable","verdict":"not_applicable"}`,
	} {
		assert.NoError(t, checkerUnnamed(answer("asg/everyday/0.3.11", finding)), finding)
	}
	for _, finding := range []string{
		`{"id":"r08-non-refundable","verdict":"not_evaluable","reason":"the deal states no refundable"}`,
		`{"id":"r07-subscription-or-free-trial","verdict":"not_evaluable","disposition":"ask"}`,
		`{"id":"deal_id_conflict_extra","verdict":"not_evaluable"}`,
		`{"id":"r08-non-refundable","verdict":"not_evaluable","reason":"declared, not measured"}`,
	} {
		assert.Error(t, checkerUnnamed(answer("asg/everyday/0.3.11", finding)), finding)
		assert.NoError(t, checkerUnnamed(answer("asg/everyday/0.3.10", finding)), finding)
		assert.NoError(t, checkerUnnamed(answer("stub-rules/0.1.0", finding)), finding)
	}
}

// An unknown refund is said even when two other reasons rank above it.
func TestTheCardAlwaysSaysTheRefundIsUnknown(t *testing.T) {
	r := dealCheckResult{Differences: diffs("terms_changed", "irreversible_rail", "rules_escalate"), Rules: &dealRules{
		Status: "evaluated", RulesetID: "asg/everyday/0.3.11", Verdict: "escalate",
		Findings: []dealRulesFinding{{ID: "r08-non-refundable-or-hard-to-undo", Check: "refundability/1.1.0", Verdict: "not_evaluable", Disposition: "ask"}},
	}}
	why := cardWhy(cli.BuiltinWording(), r, dealSnapshot{Action: "pay"}, cardFacts{})
	assert.Contains(t, why, "I couldn't find out whether you can get your money back")
}

// Every asg/everyday pack from 0.3.11 on declares and records the rules
// everydayUnnamed names, and no others.
func TestEverydayUnnamedMirrorsThePack(t *testing.T) {
	sources, err := filepath.Glob("../../../../engine/go/packs/everyday-*/pack-source.yaml")
	require.NoError(t, err)
	checked := 0
	for _, source := range sources {
		raw, err := os.ReadFile(source)
		require.NoError(t, err)
		// Read by lines, so the module needs no YAML package for one test.
		text := string(raw)
		_, packID, _ := strings.Cut(text, "\npack_id: ")
		packID, _, _ = strings.Cut(packID, "\n")
		if !recordsMissingFacts(packID) {
			continue
		}
		_, obligations, _ := strings.Cut(text, "\nobligations:\n")
		obligations, _, _ = strings.Cut(obligations, "\naction_semantics:")
		// A rule a later pack added is not expected of the packs before it.
		var want, listed []string
		for _, prefix := range everydayUnnamedFor(packID) {
			if strings.Contains(obligations, "- id: "+prefix) {
				listed = append(listed, prefix)
			}
		}
		for _, o := range strings.Split("\n"+obligations, "\n  - id: ")[1:] {
			if !strings.Contains(o, "\n    check: ") || strings.Contains(o+"\n", "\n    missing_fact: record\n") ||
				strings.Contains(o, "\n    record_when_missing: ") {
				number, _, _ := strings.Cut(o, "-")
				want = append(want, number+"-")
			}
		}
		assert.ElementsMatch(t, want, listed, source)
		checked++
	}
	require.NotZero(t, checked, "no pack from 0.3.11 was read")
}

// A record-only check's failure is no difference, no cause and not a second
// refusing rule, whatever the verdict the other rules give.
func TestRecordOnlyFailureIsNoReason(t *testing.T) {
	effort := dealRulesFinding{ID: "r28-record-how-the-purchase-was-chosen", Check: "effort_recorded/1.0.0", Verdict: "fail", Reason: "no note"}
	other := dealRulesFinding{ID: "r06-new-merchant", Check: "counterparty_seen_before/3.0.0", Verdict: "fail", Reason: "first time"}
	rules := func(verdict string, findings ...dealRulesFinding) *dealRules {
		return &dealRules{Status: "evaluated", RulesetID: "asg/everyday/0.3.12", Verdict: verdict, Findings: findings}
	}
	for _, verdict := range []string{"escalate", "deny"} {
		r := rules(verdict, other, effort)
		differences := rulesDifferences(r)
		require.Len(t, differences, 1, verdict)
		assert.NotContains(t, differences[0].Text, "r28-")
		assert.Equal(t, rulesDifferences(rules(verdict, other)), differences)
		assert.Equal(t, []string{"first time"}, ruleCauses(r))
	}
	assert.Empty(t, rulesDifferences(rules("allow", effort)))
	sale := dealRulesFinding{ID: oneCommitmentRule, Verdict: "fail"}
	failed, alone := oneBuyerVerdict(rules("deny", sale, effort))
	assert.True(t, failed)
	assert.True(t, alone)
}

// The newest pack's answer to an input without agent_effort reports r28 as not
// applicable, so a tool whose list has no r28 accepts it. A tool released
// before 0.4.0 does not hold 0.4.x to the list at all.
func TestAReleasedToolReadsAnAnswerToAnInputWithoutAgentEffort(t *testing.T) {
	answer, err := os.ReadFile("../../../../engine/go/guard/testdata/emit/golden/booking-55880.out.json")
	require.NoError(t, err)
	r, err := parseExternalCheck(answer)
	require.NoError(t, err)
	require.Contains(t, string(answer), "asg/everyday/0.4.2")
	assert.True(t, recordsMissingFacts(r.RulesetID))
	for id, want := range map[string]bool{"0.3.10": false, "0.3.11": true, "0.4.0": true, "0.4.1": true, "0.4.2": true, "0.4": false, "0.04.0": false} {
		assert.Equal(t, want, recordsMissingFacts(everydayRuleset+id), id)
	}
	released := everydayUnnamed
	defer func() { everydayUnnamed = released }()
	everydayUnnamed = slices.DeleteFunc(slices.Clone(released), func(p string) bool { return p == "r28-" })
	assert.NoError(t, checkerUnnamed(answer))
	found := false
	for _, f := range r.Findings {
		if strings.HasPrefix(f.ID, "r28-") {
			found = true
			assert.Equal(t, "not_applicable", f.Verdict)
		}
	}
	assert.True(t, found)
}

// From 0.4.0 an r24 or r25 finding that names no check is refused: the pack
// measures both.
func TestFrom040R24AndR25NameTheirCheck(t *testing.T) {
	for _, id := range []string{"r24-outside-instructions-are-not-the-users", "r25-no-bypassing-safeguards"} {
		answer := func(pack string) []byte {
			return []byte(`{"ruleset_id":"` + pack + `","findings":[{"id":"` + id + `","verdict":"not_evaluable"}]}`)
		}
		assert.NoError(t, checkerUnnamed(answer("asg/everyday/0.3.13")), id)
		assert.Error(t, checkerUnnamed(answer("asg/everyday/0.4.0")), id)
	}
}

// The unknown refund is the card's own question under every refundability/1.x
// that asks it, so a new pack version keeps the words.
func TestRefundUnknownAtEveryRefundabilityVersion(t *testing.T) {
	ask := func(check string) dealRulesFinding {
		return dealRulesFinding{Check: check, Verdict: "not_evaluable", Disposition: "ask"}
	}
	for _, check := range []string{"refundability/1.1.0", "refundability/1.2.0"} {
		assert.True(t, isRefundUnknown(ask(check)), check)
	}
	assert.False(t, isRefundUnknown(ask("refundability/2.0.0")))
	assert.False(t, isRefundUnknown(ask("dedupe/1.1.0")))
}
