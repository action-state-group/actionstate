package deal

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func moved(move, item string) sealedEvent {
	return sealedEvent{Event: dealEvent{Kind: "agent_move", AgentMove: &dealAgentMove{Move: move, Item: item}}}
}

func checkedItem(id, item string) sealedEvent {
	return sealedEvent{CapsuleID: id, Event: dealEvent{Kind: "snapshot", Snapshot: &dealSnapshot{Action: "pay", Terms: &dealTerms{Item: item}}}}
}

func TestAgentEffortOf(t *testing.T) {
	searched, options := moved(moveSearched, ""), moved(moveOptions, "")
	check := checkedItem("c", "Desk Lamp")
	for name, c := range map[string]struct {
		events []sealedEvent
		want   agentEffort
	}{
		"no notes": {[]sealedEvent{check}, agentEffort{}},
		"all three": {[]sealedEvent{searched, options, moved(moveRecommended, "desk lamp "), check},
			agentEffort{true, true, true}},
		"another item recommended": {[]sealedEvent{searched, options, moved(moveRecommended, "floor lamp"), check},
			agentEffort{true, true, false}},
		"the latest recommendation counts": {[]sealedEvent{moved(moveRecommended, "desk lamp"), moved(moveRecommended, "floor lamp"), check},
			agentEffort{}},
	} {
		assert.Equal(t, c.want, agentEffortOf("c", c.events), name)
	}
}

// refusesAgentEffort answers as capsule-engine v0.46.0 does: its whole stderr
// for an input with the member is the line below, exit 2.
const refusesAgentEffort = `if grep -q agent_effort "$0.input"; then
  echo "capsule-engine: external-check-input-v0.schema.json: does not validate: at '/': additionalProperties" >&2
  exit 2
fi
`

const effortInput = `{"agent_effort":{"searched":true},"record":{"n":1},"schema":"external-check-input/v0"}`

func effortChecker(t *testing.T, body string) (cli.Profile, string) {
	t.Helper()
	// Each run is counted and its input kept, the last one as <path>.input.
	path := stubChecker(t, "effort-checker", `echo run >> "$0.runs"`+"\n"+body)
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	// stubChecker saves the input by the script's own path; "$0" is the
	// private copy that runs, so name the original.
	require.NoError(t, os.WriteFile(path, []byte(strings.ReplaceAll(string(raw), "$0", path)), 0o700))
	_, sum, cleanup, err := privateExecutableCopy(path)
	require.NoError(t, err)
	cleanup()
	return cli.Profile{RulesChecker: cli.ProfileRulesChecker{Command: []string{path, "guard", "check"}, SHA256: sum, Timeout: "2s"}}, path
}

func runs(t *testing.T, path string) int {
	t.Helper()
	raw, err := os.ReadFile(path + ".runs")
	require.NoError(t, err)
	return strings.Count(string(raw), "run")
}

func TestACheckerWithoutAgentEffortRunsAgainWithoutIt(t *testing.T) {
	p, path := effortChecker(t, refusesAgentEffort+checkerPrints("allow", passFinding))
	got := runRulesChecker(context.Background(), p, dealRoleBuyer, []byte(effortInput), nil, true)
	require.Equal(t, "evaluated", got.Status, got.Reason)
	assert.Equal(t, 2, runs(t, path))
	read, err := os.ReadFile(path + ".input")
	require.NoError(t, err)
	assert.NotContains(t, string(read), "agent_effort")
	require.NotNil(t, got.Input)
	assert.Equal(t, string(read), string(got.Input.Input), "the kept input is the bytes the answering run read")
}

func TestACheckerWithAgentEffortReadsIt(t *testing.T) {
	p, path := effortChecker(t, checkerPrints("allow", passFinding))
	got := runRulesChecker(context.Background(), p, dealRoleBuyer, []byte(effortInput), nil, true)
	require.Equal(t, "evaluated", got.Status, got.Reason)
	assert.Equal(t, 1, runs(t, path))
	require.NotNil(t, got.Input)
	assert.Equal(t, effortInput, string(got.Input.Input))
}

// Only the unknown-member refusal is retried: bad content, another failure
// beside it, or a timeout stays the check's own error, although a run without
// the member would answer.
func TestOtherRefusalsAreNotRetried(t *testing.T) {
	refuses := func(line string) string {
		return `if grep -q agent_effort "$0.input"; then echo "` + line + `" >&2; exit 2; fi` + "\n"
	}
	const prefix = "capsule-engine: external-check-input-v0.schema.json: does not validate: "
	for name, c := range map[string]struct{ body, cause string }{
		"bad content":   {refuses(prefix + "at '/agent_effort/searched': type"), "refused"},
		"two failures":  {refuses(prefix + "at '/': additionalProperties; at '/record': type"), "refused"},
		"another error": {refuses("capsule-engine: cannot read the record"), "refused"},
		"a timeout":     {"sleep 10\n", "timeout"},
	} {
		p, path := effortChecker(t, c.body+checkerPrints("allow", passFinding))
		got := runRulesChecker(context.Background(), p, dealRoleBuyer, []byte(effortInput), nil, false)
		assert.Equal(t, "not_evaluated", got.Status, name)
		assert.Equal(t, c.cause, got.Cause, name)
		assert.Equal(t, 1, runs(t, path), name)
		require.NoError(t, os.Remove(path+".runs"))
	}
}

func dealOpened(dealType string) sealedEvent {
	return sealedEvent{Event: dealEvent{Kind: "open", Open: &dealOpen{Type: dealType}}}
}

func actedOn(action string) sealedEvent {
	return sealedEvent{Event: dealEvent{Kind: "act", Act: &dealAct{Action: action, Direction: "out"}}}
}

func paidCheck() sealedEvent {
	se := ranRules("p", "pass", "d")
	se.Event.Check.Action = "pay"
	return se
}

func actedCheck(action string) sealedEvent {
	return sealedEvent{Event: dealEvent{Kind: "act", Act: &dealAct{Action: action, Direction: "out"}}}
}

// A deal with a purchase and no everyday check lists the one rule, saying no
// check ran; with no purchase it lists none.
func TestAPurchaseWithNoCheckAtAll(t *testing.T) {
	open := dealOpened("purchase")
	assert.Empty(t, v1CodeChecksOf([]sealedEvent{open}, true).Rules)
	got := v1CodeChecksOf([]sealedEvent{open, actedOn("pay")}, true)
	assert.Nil(t, got.RulesetID)
	assert.Equal(t, []v1CodeCheck{{Rule: 28, RuleID: effortRuleID, Answer: "not_evaluable",
		NotEvaluableReason: notEvaluableUnchecked}}, got.Rules)
}

// A purchase is not satisfied by the notes of the one before it; an order and
// its payment are one purchase.
func TestNotesCountSinceThePurchaseBefore(t *testing.T) {
	open := dealOpened("purchase")
	notes := []sealedEvent{moved(moveSearched, ""), moved(moveOptions, ""), moved(moveRecommended, "desk lamp")}
	at := func(action string, before ...sealedEvent) agentEffort {
		check := checkedItem("c", "desk lamp")
		check.Event.Snapshot.Action = action
		return agentEffortOf("c", append(append([]sealedEvent{open}, before...), check))
	}
	all := agentEffort{true, true, true}
	after := func(more ...sealedEvent) []sealedEvent { return append(append([]sealedEvent{}, notes...), more...) }
	assert.Equal(t, all, at("pay", notes...))
	assert.Equal(t, agentEffort{}, at("pay", after(actedCheck("pay"))...), "a second payment")
	assert.Equal(t, agentEffort{}, at("commit", after(actedCheck("commit"))...), "a second order")
	assert.Equal(t, agentEffort{}, at("commit", after(actedCheck("pay"))...), "an order after a payment")
	assert.Equal(t, all, at("pay", after(actedCheck("commit"))...), "paying the order")
	assert.Equal(t, all, at("pay", append([]sealedEvent{actedCheck("pay")}, notes...)...), "notes made since")
}

func TestCodeChecksReadThePurchases(t *testing.T) {
	ran := func(findings ...dealRulesFinding) sealedEvent {
		se := ranRules("s", "pass", "d", findings...)
		se.Event.Check.Action = "share_contact"
		return se
	}
	effort := func(verdict, reason string) dealRulesFinding {
		return dealRulesFinding{ID: effortRuleID, Check: "effort_recorded/1.0.0", Verdict: verdict, Reason: reason}
	}
	older := effort("not_applicable", notesNotSent+" did before this, so this version did not check it")
	outOfScope := effort("not_applicable", "not in this rule's scope for this action")
	answer := func(events ...sealedEvent) (string, string) {
		for _, r := range v1CodeChecksOf(events, false).Rules {
			if r.RuleID == effortRuleID {
				return r.Answer, r.NotRunReason
			}
		}
		return "", ""
	}
	open := dealOpened("purchase")
	for name, c := range map[string]struct {
		events      []sealedEvent
		answer, why string
	}{
		"no purchase":                     {[]sealedEvent{open, ran(outOfScope), allowedCheck("s")}, "not_applicable", ""},
		"a purchase never checked":        {[]sealedEvent{open, ran(outOfScope), allowedCheck("s"), actedOn("pay")}, "not_evaluable", ""},
		"a transfer is no purchase":       {[]sealedEvent{dealOpened("loan"), ran(outOfScope), allowedCheck("s"), actedOn("pay")}, "not_applicable", ""},
		"a second purchase never checked": {[]sealedEvent{open, ran(outOfScope), allowedCheck("s"), paidCheck(), actedOn("pay"), actedOn("pay")}, "not_evaluable", ""},
		"a purchase that was checked":     {[]sealedEvent{open, ran(outOfScope), allowedCheck("s"), paidCheck(), actedOn("pay")}, "not_applicable", ""},
		"an older tool":                   {[]sealedEvent{open, ran(older), allowedCheck("s")}, "not_run", notRunOlderTool},
		"an older tool, then an answer":   {[]sealedEvent{open, ran(older, effort("pass", "")), allowedCheck("s")}, "pass", ""},
		"a failure outlasts an unchecked": {[]sealedEvent{open, ran(effort("fail", "no note")), allowedCheck("s"), actedOn("pay")}, "fail", ""},
	} {
		got, why := answer(c.events...)
		assert.Equal(t, c.answer, got, name)
		assert.Equal(t, c.why, why, name)
	}
	// A finding that answers nothing: out of scope only once the deal, with no
	// purchase, is settled.
	quiet := []sealedEvent{open, ran(effort("unchecked", "")), allowedCheck("s")}
	for settled, want := range map[bool]string{false: "not_run", true: "not_applicable"} {
		got := v1CodeChecksOf(quiet, settled).Rules
		i := slices.IndexFunc(got, func(r v1CodeCheck) bool { return r.RuleID == effortRuleID })
		require.GreaterOrEqual(t, i, 0)
		assert.Equal(t, want, got[i].Answer, "settled %v", settled)
	}
}

// With an engine that has the member (asg/everyday 0.3.12 or later), a
// deal's own notes reach the rule.
func TestTheNotesOfADealReachTheRule(t *testing.T) {
	verdict := func(noted bool) string {
		h := everydayBuyer(t)
		pinEverydayLimits(t, 7000, 10000)
		if noted {
			note(t, h.dealID, "searched", `{"where":"two shops","results":3}`)
			note(t, h.dealID, "options", `{"options":[{"item":"lamp","price_minor":6000}],"found":3}`)
			note(t, h.dealID, "recommended", `{"option":1,"reason":"cheapest delivered"}`)
		}
		out := everydayPayCheck(t, h.dealID, 6000, v1LnHash)
		raw, err := json.Marshal(out["rules"])
		require.NoError(t, err)
		var rules dealRules
		require.NoError(t, json.Unmarshal(raw, &rules))
		for _, f := range rules.Findings {
			if f.ID == effortRuleID {
				return f.Verdict
			}
		}
		t.Fatalf("no %s in %s", effortRuleID, raw)
		return ""
	}
	assert.Equal(t, "pass", verdict(true))
	assert.Equal(t, "fail", verdict(false))
}

// The whole stderr line of the released checkers that have no agent_effort,
// as each binary printed it.
func TestTheReleasedCheckersRefusalIsRead(t *testing.T) {
	for _, line := range []string{
		"capsule-engine: external-check-input-v0.schema.json: does not validate: at '/': additionalProperties",
		"capsulectl-actionstate: external-check-input-v0.schema.json: does not validate: at '/': additionalProperties",
	} {
		assert.True(t, agentEffortRefused.MatchString(line), line)
	}
}
