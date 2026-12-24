// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ranRules is a check event whose id and record digest are both id.
func ranRules(id, verdict, digest string, findings ...dealRulesFinding) sealedEvent {
	return sealedEvent{CapsuleID: id, Digest: id, Event: dealEvent{Kind: "check", Check: &dealCheckResult{Verdict: verdict,
		Rules: &dealRules{Status: "evaluated", RulesetID: "asg/everyday/9.9.9", DefinitionDigest: digest, Findings: findings}}}}
}

func answeredRule(id, verdict string) dealRulesFinding {
	return dealRulesFinding{ID: id, Check: "c/1", Verdict: verdict}
}

func allowedCheck(check string) sealedEvent {
	return sealedEvent{Event: dealEvent{Kind: "approval", Approval: &dealApproval{Check: check, Proceed: true, Approver: "user"}}}
}

func answersOf(c v1CodeChecks) map[string]string {
	out := map[string]string{}
	for _, r := range c.Rules {
		out[r.RuleID] = r.Answer
		if r.Verdict != nil {
			out[r.RuleID] += " " + *r.Verdict
		}
	}
	return out
}

func TestCodeChecksFoldOnlyWhatWentAhead(t *testing.T) {
	got := v1CodeChecksOf([]sealedEvent{
		ranRules("held", "pause", "d", answeredRule("r04-a", "fail")),
		ranRules("first", "pass", "d", answeredRule("r04-a", "pass"), answeredRule("r06-b", "not_applicable"),
			answeredRule("r05-c#per_purchase", "pass"), answeredRule("r05-c#7d", "unchecked"), answeredRule("not-a-rule", "fail")),
		ranRules("second", "pause", "d", answeredRule("r06-b", "not_evaluable"), answeredRule("r04-a", "not_applicable"),
			dealRulesFinding{ID: "r14-d", Verdict: "not_evaluable", Reason: rulesDeclaredNotMeasured}),
		allowedCheck("second"),
	}, false)
	assert.False(t, got.Closed)
	require.NotNil(t, got.RulesetID)
	assert.Equal(t, "asg/everyday/9.9.9", *got.RulesetID)
	assert.Equal(t, map[string]string{
		"r04-a": "pass first", "r05-c": "pass first", "r06-b": "not_evaluable second", "r14-d": "not_run",
	}, answersOf(got), "the held check nobody allowed is not the deal's fail")
}

func TestCodeChecksReadOneVersionOfTheRules(t *testing.T) {
	got := v1CodeChecksOf([]sealedEvent{
		ranRules("old", "pass", "d1", answeredRule("r04-a", "fail")),
		ranRules("new", "pass", "d2", answeredRule("r06-b", "pass")),
	}, true)
	assert.True(t, got.Closed)
	require.NotNil(t, got.DefinitionDigest)
	assert.Equal(t, "d2", *got.DefinitionDigest)
	assert.Equal(t, map[string]string{"r06-b": "pass new"}, answersOf(got))
}

func TestCodeChecksWithNoEverydayCheck(t *testing.T) {
	other := ranRules("x", "pass", "d", answeredRule("r04-a", "fail"))
	other.Event.Check.Rules.RulesetID = "example-rules/1.0.0"
	raw, err := json.Marshal(v1CodeChecksOf([]sealedEvent{other}, false))
	require.NoError(t, err)
	assert.JSONEq(t, `{"closed":false,"ruleset_id":null,"definition_digest":null,"rules":[]}`, string(raw))
}

// A failed rule says whether the person said yes to that very action before it
// (evidencebook#2875): anything else that went ahead is "missing".
func TestCodeChecksSayWhetherTheYesWasThere(t *testing.T) {
	check := func(id, action, verdict string) sealedEvent {
		se := ranRules(id, verdict, "d", answeredRule("r04-a", "fail"))
		se.Event.Check.Action = action
		return se
	}
	held := check("c", "commit", "pause")
	yes := func(id, to string, proceed bool) sealedEvent {
		return sealedEvent{CapsuleID: id, Event: dealEvent{Kind: "approval",
			Approval: &dealApproval{Check: to, Proceed: proceed, Approver: "user"}}}
	}
	act := func(authorizedBy string) sealedEvent {
		return sealedEvent{Event: dealEvent{Kind: "act", Act: &dealAct{Action: "commit", AuthorizedBy: authorizedBy}}}
	}
	for name, c := range map[string]struct {
		events []sealedEvent
		want   string
	}{
		"a yes to that action, before it":     {[]sealedEvent{held, yes("y", "c", true), act("y")}, "given"},
		"allowed, not yet done":               {[]sealedEvent{held, yes("y", "c", true)}, "given"},
		"a yes to something else":             {[]sealedEvent{held, yes("y", "other", true), act("")}, "missing"},
		"a yes only after it":                 {[]sealedEvent{held, act(""), yes("y", "c", true)}, "missing"},
		"a no, then done anyway":              {[]sealedEvent{held, yes("n", "c", false), act("")}, "missing"},
		"a second action on one yes":          {[]sealedEvent{held, yes("y", "c", true), act("y"), act("")}, "missing"},
		"a check that failed but never asked": {[]sealedEvent{check("c", "commit", "pass"), act("c")}, "unknown"},
		"the worst of two checks stands": {[]sealedEvent{held, yes("y", "c", true), act("y"),
			check("c2", "commit", "pause"), act("")}, "missing"},
		"a yes on the card": {[]sealedEvent{held, {CapsuleID: "k", Event: dealEvent{Kind: "approval",
			Approval: &dealApproval{Check: "c", Proceed: true, Approver: "agent_card"}}}, act("k")}, "given"},
		"money received back is no action": {[]sealedEvent{held, {Event: dealEvent{Kind: "act",
			Act: &dealAct{Action: "commit", Direction: "in", Reverses: "p"}}}}, ""},
		"an unapproved cancel that returns money": {[]sealedEvent{held, {Event: dealEvent{Kind: "act",
			Act: &dealAct{Action: "commit", Direction: "in", Reverses: "p", Unchecked: true}}}}, "missing"},
		"an older check's yes taken back, then done on it": {[]sealedEvent{held, yes("y", "c", true), yes("n", "c", false),
			check("c2", "commit", "pause"), act("y")}, "missing"},
		"yes, then no, then done":    {[]sealedEvent{held, yes("y", "c", true), yes("n", "c", false), act("y")}, "missing"},
		"yes, no, yes, then done":    {[]sealedEvent{held, yes("y", "c", true), yes("n", "c", false), yes("y2", "c", true), act("y2")}, "missing"},
		"yes, then no, nothing done": {[]sealedEvent{held, yes("y", "c", true), yes("n", "c", false)}, ""},
		"held and nothing done":      {[]sealedEvent{held}, ""},
		"refused and nothing done":   {[]sealedEvent{held, yes("n", "c", false)}, ""},
	} {
		got := v1CodeChecksOf(c.events, false)
		if c.want == "" {
			assert.Empty(t, got.Rules, name)
			continue
		}
		require.Len(t, got.Rules, 1, name)
		assert.Equal(t, "fail", got.Rules[0].Answer, name)
		assert.Equal(t, c.want, got.Rules[0].Approval, name)
	}
}

// The holder's own bundle of a deal the everyday rules checked lists every
// rule, each answered by a record the bundle holds; no other copy carries it.
func TestTheOwnBundleCarriesTheRuleAnswers(t *testing.T) {
	h := everydayBuyer(t)
	pinEverydayLimits(t, 7000, 10000)
	out := everydayPayCheck(t, h.dealID, 6000, v1LnHash)
	require.Equal(t, "ticked", dealRun(t, "tick", "--now")["state"])
	require.Equal(t, "pause", out["verdict"], "a first payment to a merchant is held: %v", out)

	read := func(args ...string) (map[string]any, string) {
		path := filepath.Join(t.TempDir(), "b.json")
		dealRun(t, append([]string{"report", "--deal", h.dealID, "--bundle", path}, args...)...)
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		var b map[string]any
		require.NoError(t, json.Unmarshal(raw, &b))
		return b["extensions"].(map[string]any), string(raw)
	}
	// Held and not yet allowed: nothing has gone ahead, so nothing is answered.
	before, _ := read()
	for _, r := range before[v1CodeChecksExtension].(map[string]any)["rules"].([]any) {
		assert.Equal(t, "not_run", r.(map[string]any)["answer"])
	}

	decide(t, h.dealID, out["check_id"].(string), "proceed", shownCard(t, out["card"].(string)), "")
	exts, raw := read()
	var whole struct {
		Root string `json:"root"`
	}
	require.NoError(t, json.Unmarshal([]byte(raw), &whole))
	root := whole.Root
	require.NotEmpty(t, root)
	got, ok := exts[v1CodeChecksExtension].(map[string]any)
	require.True(t, ok, "the own bundle carries the answers")
	assert.Equal(t, out["rules"].(map[string]any)["ruleset_id"], got["ruleset_id"])
	rules := got["rules"].([]any)
	require.Len(t, rules, 27)
	answered := 0
	for i, r := range rules {
		m := r.(map[string]any)
		assert.EqualValues(t, i+1, m["rule"])
		if m["answer"] == "not_run" {
			assert.Nil(t, m["record"])
			assert.Nil(t, m["verdict"])
			continue
		}
		answered++
		record, _ := m["record"].(string)
		require.NotEmpty(t, record, "%v", m)
		assert.Equal(t, root, record, "the record is the bundle's own")
		assert.NotEmpty(t, m["verdict"])
	}

	assert.Greater(t, answered, 15, "the everyday rules answer most of their rules")

	shared, _ := read("--share", "counterparty", "--to", "the seller")
	assert.NotContains(t, shared, v1CodeChecksExtension)
}
