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
	return sealedEvent{Event: dealEvent{Kind: "approval", Approval: &dealApproval{Check: check, Proceed: true}}}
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
