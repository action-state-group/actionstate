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

	"github.com/action-state-group/capsule-engine/go/guard/external"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The inputs are one synthetic external-check-input/v0 document (a payment for
// a made-up item, no earlier payments) and a policy-profile/v0 with one
// per-order limit.

const (
	everyday = "asg/everyday/0.3.10"
	seller   = "asg/seller/0.1.5"
)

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
	a := Answer(input(readFile(t, "escalate-input.json")), Config{PackID: everyday, Limits: readFile(t, "limits-per-order.json"), UncheckedCaps: []string{external.PeriodWindow}})
	conforming(t, a)
	assert.Equal(t, cli.DecisionAskHuman, a.Decision)
	assert.Equal(t, cli.CheckPluginID{Name: Name, Version: Version}, a.Plugin)
	assert.Equal(t, []string{CodeRulesEscalate,
		"r02-ordinary-purchase", "r05-spending-limits", "r06-new-merchant", "r08-non-refundable-or-hard-to-undo",
		CodeRuleset}, codes(a))
	last := a.Reasons[len(a.Reasons)-1]
	assert.Contains(t, last.Text, "asg/everyday/")
	assert.Regexp(t, `definition digest [0-9a-f]{64}$`, last.Text)
}

func TestAnswerSealsNothingOfTheRecord(t *testing.T) {
	a := Answer(input(readFile(t, "escalate-input.json")), Config{PackID: everyday})
	raw, err := Encode(a)
	require.NoError(t, err)
	// Neither the item, a deal id, an amount nor a counterparty id reaches a reason.
	for _, canary := range []string{"badges", "deal-2e583072f86134bc", "2000", "03f9816e22270311"} {
		assert.NotContains(t, string(raw), canary)
	}
}

func TestAnswerAllowWhenNothingStands(t *testing.T) {
	a := Answer(input(payloadAs(t, "seller")), Config{PackID: seller})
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
		"no payload":           {nil, Config{PackID: everyday}, CodePayloadRequired},
		"no pack in the pin":   {readFile(t, "escalate-input.json"), Config{}, CodePackRequired},
		"blank payload":        {json.RawMessage(" \n"), Config{PackID: everyday}, CodePayloadRequired},
		"not a check input":    {json.RawMessage(`{"note":"` + canary + `"}`), Config{PackID: everyday}, CodeInputInvalid},
		"unknown pack":         {readFile(t, "escalate-input.json"), Config{PackID: "asg/nothing/9.9.9"}, CodeInputInvalid},
		"unknown period":       {readFile(t, "escalate-input.json"), Config{PackID: everyday, UncheckedCaps: []string{"hourly"}}, CodeInputInvalid},
		"limits not a profile": {readFile(t, "escalate-input.json"), Config{PackID: everyday, Limits: []byte("not json")}, CodeLimitsInvalid},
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

// The payload cannot choose the policy: a seller's record under the pin's
// everyday pack is checked by the everyday pack.
func TestPayloadCannotChoosePack(t *testing.T) {
	for _, role := range []string{"buyer", "seller"} {
		a := Answer(input(payloadAs(t, role)), Config{PackID: everyday})
		conforming(t, a)
		assert.Contains(t, a.Reasons[len(a.Reasons)-1].Text, everyday, role)
	}
}

// The engine documents that a schema error can name where it failed and that
// the path can hold member names the caller chose. Whether it does for a given
// input is the engine's; this pins that none of it is sealed, at the top level
// and nested where a path would reach.
func TestEngineErrorTextIsNotSealed(t *testing.T) {
	canary := "CALLER-CHOSEN-KEY"
	var m map[string]any
	require.NoError(t, json.Unmarshal(readFile(t, "escalate-input.json"), &m))
	rec := m["record"].(map[string]any)
	rec["counterparty"] = map[string]any{"fp_alg": "hmac-sha256-deal-key", "ids": map[string]any{canary: 5}}
	payload, err := json.Marshal(m)
	require.NoError(t, err)
	_, err = external.Check(payload, everyday, nil, nil)
	require.ErrorContains(t, err, canary, "the premise: the engine's own error echoes a caller-chosen key")
	a := Answer(input(payload), Config{PackID: everyday})
	raw, _ := Encode(a)
	assert.NotContains(t, string(raw), canary)
	assert.Equal(t, []string{CodeInputInvalid}, codes(a))
}

func TestVerdictMap(t *testing.T) {
	for _, c := range []struct {
		verdict, decision, code string
	}{
		{"allow", cli.DecisionAllow, CodeRulesPass},
		{"deny", cli.DecisionRefuse, CodeRulesDeny},
		{"escalate", cli.DecisionAskHuman, CodeRulesEscalate},
		// Fail closed: a ruleset that could not decide never lets the action run.
		{"not_evaluable", cli.DecisionRefuse, CodeNotEvaluable},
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

func TestOneReasonPerRuleAndDispositionCounts(t *testing.T) {
	a := fromResult(external.Result{Verdict: "deny", RulesetID: "r", DefinitionDigest: "d", Findings: []external.Finding{
		{ID: "r05-spending-limits#per_purchase", Verdict: "fail", Disposition: "ask"},
		{ID: "r05-spending-limits#7d", Verdict: "fail", Disposition: "ask"},
		{ID: "r06-new-merchant", Verdict: "not_applicable", Disposition: "deny"},
		{ID: "r08-non-refundable-or-hard-to-undo", Verdict: "not_evaluable"}, // measured by nothing: no effect on a deny
		{ID: "r02-ordinary-purchase", Verdict: "pass"},
	}})
	conforming(t, a)
	assert.Equal(t, []string{CodeRulesDeny, "r05-spending-limits", "r06-new-merchant", CodeRuleset}, codes(a))
	assert.Equal(t, "rule r06-new-merchant denies the action", a.Reasons[2].Text)

	// When nothing else decided, the rule left unevaluated is the reason.
	a = fromResult(external.Result{Verdict: "not_evaluable", RulesetID: "r", DefinitionDigest: "d", Findings: []external.Finding{
		{ID: "r08-non-refundable-or-hard-to-undo", Check: "recourse/1.0.0", Verdict: "not_evaluable"},
		{ID: "r14-message-that-commits-the-user", Verdict: "not_evaluable"}, // declared, measured by nothing
	}})
	conforming(t, a)
	assert.Equal(t, []string{CodeNotEvaluable, "r08-non-refundable-or-hard-to-undo", CodeRuleset}, codes(a))
	assert.Equal(t, "rule r08-non-refundable-or-hard-to-undo could not be evaluated", a.Reasons[1].Text)
}

// The engine skips the payload's own rules_pin when a pack is named, so the
// plugin holds it: an answer never carries a ruleset the input did not ask for.
func TestPayloadRulesPinMustAgree(t *testing.T) {
	base := readFile(t, "escalate-input.json")
	res, err := external.Check(base, everyday, nil, nil)
	require.NoError(t, err)
	with := func(pin map[string]any) json.RawMessage {
		var m map[string]any
		require.NoError(t, json.Unmarshal(base, &m))
		m["rules_pin"] = pin
		b, err := json.Marshal(m)
		require.NoError(t, err)
		return b
	}
	digest := strings.Repeat("e", 64)
	for name, c := range map[string]struct {
		pin  map[string]any
		code string // empty: answered
	}{
		"same pack":         {map[string]any{"pack": everyday}, ""},
		"same digest":       {map[string]any{"definition_digests": []string{res.DefinitionDigest}}, ""},
		"another pack":      {map[string]any{"pack": seller}, CodeRulesPinConflict},
		"another digest":    {map[string]any{"definition_digests": []string{digest}}, CodeRulesPinConflict},
		"right pack, wrong": {map[string]any{"pack": everyday, "definition_digests": []string{digest}}, CodeRulesPinConflict},
	} {
		t.Run(name, func(t *testing.T) {
			a := Answer(input(with(c.pin)), Config{PackID: everyday})
			conforming(t, a)
			if c.code == "" {
				assert.NotEqual(t, CodeRulesPinConflict, a.Reasons[0].Code)
				return
			}
			assert.Equal(t, cli.DecisionRefuse, a.Decision)
			assert.Equal(t, []string{c.code}, codes(a))
		})
	}
}

func TestRunAnswersThePinnedWay(t *testing.T) {
	in, err := json.Marshal(input(readFile(t, "escalate-input.json")))
	require.NoError(t, err)
	var out bytes.Buffer
	lim, err := filepath.Abs(filepath.Join("testdata", "limits-per-order.json"))
	require.NoError(t, err)
	require.NoError(t, Run([]string{"--pack", everyday, "--limits", lim, "--unchecked-caps", "window"}, bytes.NewReader(in), &out))
	a, err := cli.ParseCheckAnswer(bytes.TrimSpace(out.Bytes()))
	require.NoError(t, err)
	assert.Equal(t, cli.DecisionAskHuman, a.Decision)
	assert.Contains(t, codes(a), "r05-spending-limits", "the pin's limits are in force")

	// The same input without the pin's limits has no per-order finding.
	out.Reset()
	require.NoError(t, Run([]string{"--pack", everyday, "--unchecked-caps", "window"}, bytes.NewReader(in), &out))
	a, err = cli.ParseCheckAnswer(bytes.TrimSpace(out.Bytes()))
	require.NoError(t, err)
	assert.NotContains(t, codes(a), "r05-spending-limits")
}

// A core-owned profile with no operator set is sent with an empty one; the
// check does not read it, so it is answered.
func TestRunAnswersAnEmptyOperator(t *testing.T) {
	in := input(readFile(t, "escalate-input.json"))
	in.Identity.Operator = ""
	raw, err := json.Marshal(in)
	require.NoError(t, err)
	var out bytes.Buffer
	require.NoError(t, Run([]string{"--pack", everyday}, bytes.NewReader(raw), &out))
	_, err = cli.ParseCheckAnswer(bytes.TrimSpace(out.Bytes()))
	require.NoError(t, err)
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
		"unreadable limits": {[]string{"--limits", filepath.Join(os.TempDir(), "absent-limits.json")}, string(good)},
		"relative limits":   {[]string{"--limits", filepath.Join("testdata", "limits-per-order.json")}, string(good)},
		"trailing bracket":  {nil, string(good) + "]"},
		"no identity":       {nil, strings.Replace(string(good), `"identity":{"operator":"alice","developer":"acme-agent-team"}`, `"identity":{}`, 1)},
		"null operator":     {nil, strings.Replace(string(good), `"operator":"alice"`, `"operator":null`, 1)},
		"number developer":  {nil, strings.Replace(string(good), `"developer":"acme-agent-team"`, `"developer":7`, 1)},
		"member in caps":    {nil, strings.Replace(string(good), `"identity"`, `"Identity"`, 1)},
		"bad digest":        {nil, strings.Replace(string(good), "sha256:"+strings.Repeat("a", 64), "sha256:zz", 1)},
		"context an array":  {nil, strings.Replace(string(good), `{"schema"`, `{"context":[1],"schema"`, 1)},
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
	// capsule-cli is only a tool dependency of this module, so nothing here imports it and a clean module cache does not hold
	// it: download it first (a no-op when it is cached, or when a workspace or replace points at a local copy), then ask go
	// list for the directory, which resolves a local copy as well.
	require.NoError(t, exec.Command("go", "mod", "download", "github.com/action-state-group/capsule-cli").Run())
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/action-state-group/capsule-cli").Output()
	require.NoError(t, err)
	capsuleCLI := strings.TrimSpace(string(out))
	require.NotEmpty(t, capsuleCLI, "go list named no directory for capsule-cli")
	dir := filepath.Join(capsuleCLI, "schemas", "check-plugin-vectors")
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

// A rule that could not be evaluated and also carries a disposition says both.
func TestRuleTextSaysBothWhenUnevaluableAndDisposed(t *testing.T) {
	for name, tc := range map[string]struct {
		f    external.Finding
		want string
	}{
		"unevaluable and deny": {external.Finding{Verdict: "not_evaluable", Disposition: "deny"}, "rule r1 could not be evaluated, so its fallback applies: it denies the action"},
		"unevaluable and ask":  {external.Finding{Verdict: "not_evaluable", Disposition: "ask"}, "rule r1 could not be evaluated, so its fallback applies: it asks for a person"},
		"deny":                 {external.Finding{Verdict: "pass", Disposition: "deny"}, "rule r1 denies the action"},
		"unevaluable":          {external.Finding{Verdict: "not_evaluable"}, "rule r1 could not be evaluated"},
		"ask":                  {external.Finding{Verdict: "fail", Disposition: "ask"}, "rule r1 asks for a person"},
	} {
		t.Run(name, func(t *testing.T) { assert.Equal(t, tc.want, ruleText("r1", tc.f)) })
	}
	assert.Equal(t, "the ruleset could not decide, so the action is refused", lead(cli.DecisionRefuse, "not_evaluable"))
	assert.Equal(t, "a rule of the ruleset denies the action", lead(cli.DecisionRefuse, "deny"))
}
