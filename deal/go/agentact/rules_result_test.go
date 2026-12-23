// SPDX-License-Identifier: Apache-2.0

package agentact

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/engine/go/guard"
	"github.com/action-state-group/actionstate/engine/go/guard/external"
	"github.com/action-state-group/actionstate/engine/go/pack"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const capsRule = "r05-spending-limits"

var (
	inputRecord = strings.Repeat("a", 64)
	verdictID   = strings.Repeat("b", 64)
)

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	return raw
}

// sealedAs is what a verdict seals of a checker's result.
func sealedAs(t *testing.T, result []byte) RulesReplay {
	t.Helper()
	var res struct {
		RulesetID        string          `json:"ruleset_id"`
		DefinitionDigest string          `json:"definition_digest"`
		Findings         []SealedFinding `json:"findings"`
	}
	require.NoError(t, json.Unmarshal(result, &res))
	return RulesReplay{RulesetID: res.RulesetID, DefinitionDigest: res.DefinitionDigest, Findings: res.Findings,
		InputRecordID: inputRecord, VerdictDigest: verdictID, GeneratedAt: time.Date(2026, 12, 7, 9, 15, 4, 5, time.UTC)}
}

// recordedHold is the recorded ARD hold: a payment of 2,000 over a per-order
// limit of 1,000, the 7-day period left unchecked.
func recordedHold(t *testing.T) RulesReplay {
	t.Helper()
	r := sealedAs(t, readFile(t, "testdata/ard-hold/result.json"))
	r.Input = RulesInput{DealID: "deal-1", Nonce: strings.Repeat("c", 64), Input: readFile(t, "testdata/ard-hold/input.json"),
		Arguments: []string{"guard", "check", "--limits", "/profile/limits.json", "--unchecked-caps", "window"},
		Files:     []RulesInputFile{{Flag: LimitsFlag, Bytes: readFile(t, "testdata/ard-hold/limits.json")}}}
	return r
}

// checked runs the checker's own evaluation and records it.
func checked(t *testing.T, input, limits []byte, unchecked string) RulesReplay {
	t.Helper()
	arguments := []string{"guard", "check"}
	var files []RulesInputFile
	if limits != nil {
		arguments = append(arguments, "--limits=limits.json")
		files = []RulesInputFile{{Flag: LimitsFlag, Bytes: limits}}
	}
	var periods []string
	if unchecked != "" {
		arguments = append(arguments, "-unchecked-caps", unchecked)
		periods = strings.Split(unchecked, ",")
	}
	res, err := external.Check(input, "", limits, periods)
	require.NoError(t, err)
	raw, err := json.Marshal(res)
	require.NoError(t, err)
	r := sealedAs(t, raw)
	r.Input = RulesInput{DealID: "deal-1", Nonce: strings.Repeat("c", 64), Input: input, Arguments: arguments, Files: files}
	return r
}

type rulesDoc struct {
	GeneratedAt string `json:"generated_at"`
	Claims      []struct {
		ID          string      `json:"id"`
		ContractRef string      `json:"contract_ref"`
		Sufficiency string      `json:"sufficiency"`
		Verdict     string      `json:"verdict"`
		Evidence    []actDigest `json:"evidence"`
	} `json:"claims"`
	Aggregate struct {
		Coverage struct {
			ExcludedNotApplicable int              `json:"excluded_not_applicable"`
			RequirementsCovered   []requirementRef `json:"requirements_covered"`
		} `json:"coverage"`
	} `json:"aggregate"`
}

func replay(t *testing.T, r RulesReplay) (rulesDoc, string) {
	t.Helper()
	raw, contract, err := RulesResult(r)
	require.NoError(t, err)
	var doc rulesDoc
	require.NoError(t, json.Unmarshal(raw, &doc))
	return doc, contract
}

func claimOf(t *testing.T, doc rulesDoc, id string) (sufficiency, verdict string) {
	t.Helper()
	for _, c := range doc.Claims {
		if c.ID == id {
			return c.Sufficiency, c.Verdict
		}
	}
	require.Failf(t, "no claim", "%s", id)
	return "", ""
}

func TestRulesResultOfTheRecordedHold(t *testing.T) {
	doc, contract := replay(t, recordedHold(t))
	assert.Equal(t, "asg/everyday@0.3.10", contract)
	sufficiency, verdict := claimOf(t, doc, capsRule)
	assert.Equal(t, "SATISFIED", sufficiency)
	assert.Equal(t, "not_met", verdict)
	assert.Equal(t, "2026-12-07T09:15:04Z", doc.GeneratedAt)
	for _, c := range doc.Claims {
		assert.Equal(t, contract, c.ContractRef)
		assert.Equal(t, []actDigest{{"SHA-256", inputRecord}, {"SHA-256", verdictID}}, c.Evidence)
	}
	assert.Positive(t, doc.Aggregate.Coverage.ExcludedNotApplicable)
	assert.Len(t, doc.Aggregate.Coverage.RequirementsCovered, len(doc.Claims)+doc.Aggregate.Coverage.ExcludedNotApplicable)
}

func TestRulesResultCaps(t *testing.T) {
	limits := func(perOrder string) []byte {
		return []byte(`{"format":"policy-profile/v0","packs":[{"pack":"asg/everyday","parameters":{"caps":{"per_action_minor":{"money.purchase":` + perOrder + `}}}}]}`)
	}
	incomplete := readFile(t, "testdata/emit/pay-history-incomplete.json")
	for name, c := range map[string]struct {
		input     []byte
		limits    []byte
		unchecked string
		verdict   string
	}{
		"a failing limit stands over one not evaluable": {incomplete, limits("500"), "", "not_met"},
		"no failure and one limit not evaluable":        {incomplete, limits("1000000"), "", "not_evaluable"},
		"an unset period is ignored":                    {incomplete, limits("1000000"), "window", "met"},
		"a passing check":                               {readFile(t, "testdata/emit/pay-history-under.json"), nil, "", "met"},
	} {
		t.Run(name, func(t *testing.T) {
			doc, _ := replay(t, checked(t, c.input, c.limits, c.unchecked))
			_, verdict := claimOf(t, doc, capsRule)
			assert.Equal(t, c.verdict, verdict)
		})
	}
}

func TestRulesResultRefuses(t *testing.T) {
	differing := func(edit func(f []SealedFinding) []SealedFinding) func(*RulesReplay) {
		return func(r *RulesReplay) { r.Findings = edit(r.Findings) }
	}
	capsAt := func(f []SealedFinding) int {
		for i := range f {
			if f[i].ID == capsRule+"#per_purchase" {
				return i
			}
		}
		panic("no caps finding")
	}
	for name, c := range map[string]struct {
		edit func(*RulesReplay)
		want error
	}{
		"another command":       {func(r *RulesReplay) { r.Input.Arguments = []string{"check"} }, ErrUnsupportedInvocation},
		"another flag":          {func(r *RulesReplay) { r.Input.Arguments = []string{"guard", "check", "--strict"} }, ErrUnsupportedInvocation},
		"a named file not held": {func(r *RulesReplay) { r.Input.Files = nil }, ErrUnsupportedInvocation},
		"a file nothing names":  {func(r *RulesReplay) { r.Input.Arguments = []string{"guard", "check"} }, ErrUnsupportedInvocation},
		"an unknown pack":       {func(r *RulesReplay) { r.RulesetID = "asg/everyday/9.9.9" }, ErrUnknownPack},
		"a digest mismatch":     {func(r *RulesReplay) { r.DefinitionDigest = strings.Repeat("0", 64) }, ErrUnknownPack},
		"changed limits": {func(r *RulesReplay) {
			r.Input.Files[0].Bytes = bytes.Replace(r.Input.Files[0].Bytes, []byte("1000"), []byte("5000"), 1)
		}, ErrReplayDiffers},
		"an empty limits file":   {func(r *RulesReplay) { r.Input.Files[0].Bytes = nil }, ErrReplayDiffers},
		"another pack was named": {func(r *RulesReplay) { r.Input.Arguments = append(r.Input.Arguments, "--pack", "asg/everyday/0.3.9") }, ErrReplayDiffers},
		"a finding missing":      {differing(func(f []SealedFinding) []SealedFinding { return f[1:] }), ErrReplayDiffers},
		"a finding twice":        {differing(func(f []SealedFinding) []SealedFinding { return append(f, f[0]) }), ErrReplayDiffers},
		"findings reordered":     {differing(func(f []SealedFinding) []SealedFinding { f[0], f[1] = f[1], f[0]; return f }), ErrReplayDiffers},
		"another value":          {differing(func(f []SealedFinding) []SealedFinding { f[capsAt(f)].Value = json.RawMessage("1999"); return f }), ErrReplayDiffers},
		"a limit absent":         {differing(func(f []SealedFinding) []SealedFinding { f[capsAt(f)].Limit = nil; return f }), ErrReplayDiffers},
		"an empty check where none was sealed": {differing(func(f []SealedFinding) []SealedFinding {
			for i := range f {
				if f[i].Check == nil {
					f[i].Check = new(string)
					return f
				}
			}
			panic("every finding names a check")
		}), ErrReplayDiffers},
		"a disposition absent": {differing(func(f []SealedFinding) []SealedFinding { f[capsAt(f)].Disposition = nil; return f }), ErrReplayDiffers},
	} {
		t.Run(name, func(t *testing.T) {
			r := recordedHold(t)
			c.edit(&r)
			raw, _, err := RulesResult(r)
			assert.ErrorIs(t, err, c.want)
			assert.Nil(t, raw)
		})
	}
}

// A check made with no --pack is replayed with the pack its verdict sealed,
// whatever the checker's default is by then.
func TestRulesResultRunsTheSealedPack(t *testing.T) {
	input := readFile(t, "testdata/emit/pay-history-under.json")
	res, err := external.Check(input, "asg/everyday/0.3.9", nil, nil)
	require.NoError(t, err)
	raw, err := json.Marshal(res)
	require.NoError(t, err)
	r := sealedAs(t, raw)
	r.Input = RulesInput{DealID: "deal-1", Nonce: strings.Repeat("c", 64), Input: input, Arguments: []string{"guard", "check"}}
	_, contract := replay(t, r)
	assert.Equal(t, "asg/everyday@0.3.9", contract)

	// The input's rules_pin chooses the pack where no --pack does, so a
	// sealed pack it does not allow is refused.
	for _, pin := range []string{`{"pack":"asg/everyday/0.3.10"}`, `{"definition_digests":["` + strings.Repeat("0", 64) + `"]}`} {
		r.Input.Input = append([]byte(`{"rules_pin":`+pin+`,`), input[1:]...)
		_, _, err = RulesResult(r)
		assert.ErrorIs(t, err, ErrReplayDiffers, pin)
	}
	r.Input.Input = append([]byte(`{"rules_pin":{"pack":"asg/everyday/0.3.9"},`), input[1:]...)
	replay(t, r)
}

func TestRulesResultNeedsBothDigests(t *testing.T) {
	for _, drop := range []func(*RulesReplay){
		func(r *RulesReplay) { r.InputRecordID = "" },
		func(r *RulesReplay) { r.VerdictDigest = "" },
	} {
		r := recordedHold(t)
		drop(&r)
		raw, _, err := RulesResult(r)
		assert.Error(t, err)
		assert.Nil(t, raw)
	}
}

// No embedded pack leaves every one of its rules not applicable on an input
// we hold, so the rows are built here.
func TestResultOfRowsWithNoApplicableRule(t *testing.T) {
	p, err := pack.LoadEveryday0310()
	require.NoError(t, err)
	_, err = resultOfRows(p, "asg/everyday@0.3.10", []guard.RuleResult{
		{Rule: p.Rules[0].ID, Verdict: guard.VerdictNotApplicable},
		{Rule: "a-row-that-is-no-rule", Verdict: guard.VerdictPass},
	}, []string{inputRecord}, time.Now())
	assert.ErrorIs(t, err, ErrNoRuleApplies)
}

func TestParseGuardCheck(t *testing.T) {
	got, err := ParseGuardCheck([]string{"guard", "check", "--pack=asg/everyday/0.3.10", "-limits", "l.json", "--unchecked-caps", "per_action,window"})
	require.NoError(t, err)
	assert.Equal(t, CheckInvocation{Pack: "asg/everyday/0.3.10", Limits: "l.json", Unchecked: []string{"per_action", "window"}, Subcommand: 2}, got)
	got, err = ParseGuardCheck([]string{"check", "--emit", "external-check-result/v0", "--pack", "asg/everyday/0.3.8", "--limits=l.json"})
	require.NoError(t, err)
	assert.Equal(t, CheckInvocation{Pack: "asg/everyday/0.3.8", Limits: "l.json", Subcommand: 3}, got)
	for _, arguments := range [][]string{nil, {"guard"}, {"guard", "report"}, {"guard", "check", "extra"}, {"guard", "check", "--limits"}, {"--limits", "l", "guard", "check"},
		{"check"}, {"check", "--emit"}, {"check", "--emit", "external-check-result/v1"}, {"check", "--pack", "p", "--emit", "external-check-result/v0"}, {"check", "--emit", "external-check-result/v0", "extra"}} {
		_, err := ParseGuardCheck(arguments)
		assert.ErrorIs(t, err, ErrUnsupportedInvocation, "%v", arguments)
	}
}

func TestRulesInputRoundTripsInOneForm(t *testing.T) {
	in := recordedHold(t).Input
	payload, err := in.Encode()
	require.NoError(t, err)
	got, err := DecodeRulesInput(payload)
	require.NoError(t, err)
	assert.Equal(t, in, got)
	assert.Equal(t, readFile(t, "testdata/ard-hold/input.json"), got.Input, "the checker's exact bytes")
	for name, bad := range map[string]string{
		"an unknown member": strings.Replace(string(payload), `{"arguments"`, `{"also":1,"arguments"`, 1),
		"a member twice":    strings.Replace(string(payload), `{"arguments"`, `{"deal_id":"deal-1","arguments"`, 1),
		"not canonical":     " " + string(payload),
		"not JSON":          "{",
		"no nonce":          strings.Replace(string(payload), `"nonce":"`+in.Nonce+`"`, `"nonce":""`, 1),
	} {
		_, err := DecodeRulesInput([]byte(bad))
		assert.Error(t, err, name)
	}
	in.Nonce = "short"
	_, err = in.Encode()
	assert.Error(t, err)
}
