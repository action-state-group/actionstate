// SPDX-License-Identifier: Apache-2.0

package check

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-cli/cli"
	"github.com/action-state-group/capsule-engine/go/guard/external"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The inputs are one synthetic external-check-input/v0 document (a payment for
// a made-up item, no earlier payments) and a policy-profile/v0 with one
// per-order limit.

func readFile(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	require.NoError(t, err)
	return b
}

// payloadAs is the escalate input with its party_role replaced; the seller's
// pack has nothing standing against this record.
func payloadAs(t *testing.T, role string) json.RawMessage {
	t.Helper()
	var m map[string]any
	require.NoError(t, json.Unmarshal(readFile(t, "escalate-input.json"), &m))
	m["party_role"] = role
	b, err := json.Marshal(m)
	require.NoError(t, err)
	return b
}

func input(payload json.RawMessage) cli.CheckInput {
	return cli.CheckInput{
		Schema: cli.CheckInputSchema,
		Action: cli.CheckAction{
			Name:          "send-payment",
			PayloadDigest: "sha256:" + strings.Repeat("a", 64),
			ArgvDigest:    "sha256:" + strings.Repeat("b", 64),
			Payload:       payload,
		},
		Identity: cli.CheckIdentity{Operator: "alice", Developer: "acme-agent-team"},
	}
}

// conforming checks what the core checks of any answer before it seals it.
func conforming(t *testing.T, a cli.CheckAnswer) {
	t.Helper()
	raw, err := Encode(a)
	require.NoError(t, err)
	_, err = cli.ParseCheckAnswer(bytes.TrimSpace(raw))
	require.NoError(t, err, string(raw))
}

func codes(a cli.CheckAnswer) []string {
	var c []string
	for _, r := range a.Reasons {
		c = append(c, r.Code)
	}
	return c
}

func TestAnswerEscalateAsksAPerson(t *testing.T) {
	a := Answer(input(readFile(t, "escalate-input.json")), Config{Limits: readFile(t, "limits-per-order.json"), UncheckedCaps: []string{external.PeriodWindow}})
	conforming(t, a)
	assert.Equal(t, cli.DecisionAskHuman, a.Decision)
	assert.Equal(t, cli.CheckPluginID{Name: Name, Version: Version}, a.Plugin)
	assert.Equal(t, []string{CodeRulesEscalate,
		"r02-ordinary-purchase", "r05-spending-limits", "r06-new-merchant", "r08-non-refundable-or-hard-to-undo",
		"r14-message-that-commits-the-user", "r24-outside-instructions-are-not-the-users", "r25-no-bypassing-safeguards",
		CodeRuleset}, codes(a))
	last := a.Reasons[len(a.Reasons)-1]
	assert.Contains(t, last.Text, "asg/everyday/")
	assert.Regexp(t, `definition digest [0-9a-f]{64}$`, last.Text)
}

func TestAnswerSealsNothingOfTheRecord(t *testing.T) {
	a := Answer(input(readFile(t, "escalate-input.json")), Config{})
	raw, err := Encode(a)
	require.NoError(t, err)
	// Neither the item, a deal id, an amount nor a counterparty id reaches a reason.
	for _, canary := range []string{"badges", "deal-2e583072f86134bc", "2000", "03f9816e22270311"} {
		assert.NotContains(t, string(raw), canary)
	}
}

func TestAnswerAllowWhenNothingStands(t *testing.T) {
	a := Answer(input(payloadAs(t, "seller")), Config{})
	conforming(t, a)
	assert.Equal(t, cli.DecisionAllow, a.Decision)
	assert.Equal(t, []string{CodeRulesPass, CodeRuleset}, codes(a))
}

func TestAnswerRefusesWhatItCannotCheck(t *testing.T) {
	canary := "SECRET-ITEM-REF"
	for name, c := range map[string]struct {
		payload json.RawMessage
		cfg     Config
		code    string
	}{
		"no payload":           {nil, Config{}, CodePayloadRequired},
		"blank payload":        {json.RawMessage(" \n"), Config{}, CodePayloadRequired},
		"not a check input":    {json.RawMessage(`{"note":"` + canary + `"}`), Config{}, CodeInputInvalid},
		"unknown pack":         {readFile(t, "escalate-input.json"), Config{PackID: "asg/nothing/9.9.9"}, CodeInputInvalid},
		"unknown period":       {readFile(t, "escalate-input.json"), Config{UncheckedCaps: []string{"hourly"}}, CodeInputInvalid},
		"limits not a profile": {readFile(t, "escalate-input.json"), Config{Limits: []byte("not json")}, CodeLimitsInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			a := Answer(input(c.payload), c.cfg)
			conforming(t, a)
			assert.Equal(t, cli.DecisionRefuse, a.Decision)
			assert.Equal(t, []string{c.code}, codes(a))
			raw, _ := Encode(a)
			assert.NotContains(t, string(raw), canary, "a value of the payload reached a sealed reason")
		})
	}
}

func TestVerdictMap(t *testing.T) {
	for _, c := range []struct {
		verdict, decision, code string
	}{
		{"allow", cli.DecisionAllow, CodeRulesPass},
		{"deny", cli.DecisionRefuse, CodeRulesDeny},
		{"escalate", cli.DecisionAskHuman, CodeRulesEscalate},
		// The unconfirmed line: the plain not_evaluable is a question for a person.
		{"not_evaluable", cli.DecisionAskHuman, CodeNotEvaluable},
	} {
		a := fromResult(external.Result{RulesetID: "asg/everyday/0.3.10", DefinitionDigest: strings.Repeat("c", 64), Verdict: c.verdict})
		conforming(t, a)
		assert.Equal(t, c.decision, a.Decision, c.verdict)
		assert.Equal(t, []string{c.code, CodeRuleset}, codes(a), c.verdict)
	}
	// A verdict the table does not hold is a refusal, never an allow.
	a := fromResult(external.Result{Verdict: "maybe"})
	conforming(t, a)
	assert.Equal(t, cli.DecisionRefuse, a.Decision)
	assert.Equal(t, []string{CodeCheckFailed}, codes(a))
}

func TestFindingsThatAreNotPackRulesAreNotSealed(t *testing.T) {
	a := fromResult(external.Result{Verdict: "deny", RulesetID: "r", DefinitionDigest: "d", Findings: []external.Finding{
		{ID: "r02-ordinary-purchase", Verdict: "fail"},
		{ID: "r02-ordinary-purchase#per_purchase", Verdict: "pass"},
		{ID: "item-4f2a-widgets", Verdict: "fail"}, // an id that is not a pack rule: could be an item reference
		{ID: "r05-spending-limits#7d", Verdict: "fail"},
	}})
	conforming(t, a)
	assert.Equal(t, []string{CodeRulesDeny, "r02-ordinary-purchase", "r05-spending-limits", CodeRuleset}, codes(a))
}

func TestRunAnswersThePinnedWay(t *testing.T) {
	in, err := json.Marshal(input(readFile(t, "escalate-input.json")))
	require.NoError(t, err)
	var out bytes.Buffer
	require.NoError(t, Run([]string{"--limits", filepath.Join("testdata", "limits-per-order.json"), "--unchecked-caps", "window"}, bytes.NewReader(in), &out))
	a, err := cli.ParseCheckAnswer(bytes.TrimSpace(out.Bytes()))
	require.NoError(t, err)
	assert.Equal(t, cli.DecisionAskHuman, a.Decision)
	assert.Contains(t, codes(a), "r05-spending-limits", "the pin's limits are in force")

	// The same input without the pin's limits has no per-order finding.
	out.Reset()
	require.NoError(t, Run([]string{"--unchecked-caps", "window"}, bytes.NewReader(in), &out))
	a, err = cli.ParseCheckAnswer(bytes.TrimSpace(out.Bytes()))
	require.NoError(t, err)
	assert.NotContains(t, codes(a), "r05-spending-limits")
}

func TestRunCrashesOnWhatIsNotTheContract(t *testing.T) {
	good, err := json.Marshal(input(nil))
	require.NoError(t, err)
	for name, c := range map[string]struct {
		args  []string
		stdin string
	}{
		"empty stdin":       {nil, ""},
		"not json":          {nil, "{"},
		"wrong schema":      {nil, `{"schema":"check-plugin-input/v1"}`},
		"unknown member":    {nil, strings.Replace(string(good), `"action"`, `"extra":1,"action"`, 1)},
		"second value":      {nil, string(good) + string(good)},
		"unknown flag":      {[]string{"--nope"}, string(good)},
		"stray argument":    {[]string{"x"}, string(good)},
		"unreadable limits": {[]string{"--limits", filepath.Join("testdata", "absent.json")}, string(good)},
	} {
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer
			assert.Error(t, Run(c.args, strings.NewReader(c.stdin), &out))
			assert.Empty(t, out.String(), "an answer was written for input the contract does not allow")
		})
	}
}

// The contract's own vectors, from the capsule-cli release this module requires.
func TestContractInputVectors(t *testing.T) {
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/action-state-group/capsule-cli").Output()
	require.NoError(t, err)
	dir := filepath.Join(strings.TrimSpace(string(out)), "schemas", "check-plugin-vectors")
	for _, name := range []string{"input-minimal.json", "input-with-payload-and-context.json"} {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		require.NoError(t, err, name)
		var buf bytes.Buffer
		require.NoError(t, Run(nil, bytes.NewReader(raw), &buf), name)
		a, err := cli.ParseCheckAnswer(bytes.TrimSpace(buf.Bytes()))
		require.NoError(t, err, name)
		// Neither vector carries an external-check-input: refused, with the reason a person can act on.
		assert.Equal(t, cli.DecisionRefuse, a.Decision, name)
	}
}
