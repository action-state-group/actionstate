package deal

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/engine/go/pack"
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

// effortChecker is a stub that answers at once: its limit is long, so that a
// loaded machine does not fail the test (actionstate#4566).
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
	return cli.Profile{RulesChecker: cli.ProfileRulesChecker{Command: []string{path, "guard", "check"}, SHA256: sum, Timeout: "60s"}}, path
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

// The Action State plugin 0.0.19 words the refusal its own way, as its
// linux-amd64 binary printed it (actionstate#4064).
func TestThePlugin0019RunsAgainWithoutAgentEffort(t *testing.T) {
	p, path := effortChecker(t, `if grep -q agent_effort "$0.input"; then
  echo "capsulectl actionstate: external-check-input-v0.schema.json: the input does not validate: at '/': additionalProperties" >&2
  exit 1
fi
`+checkerPrints("allow", passFinding))
	got := runRulesChecker(context.Background(), p, dealRoleBuyer, []byte(effortInput), nil, true)
	require.Equal(t, "evaluated", got.Status, got.Reason)
	assert.Equal(t, 2, runs(t, path))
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
		// The 0.0.19 plugin's line is read whole, and no mix of the two forms.
		"its prefix, the other wording": {refuses("capsulectl actionstate: external-check-input-v0.schema.json: does not validate: at '/': additionalProperties"), "refused"},
		"the other prefix, its wording": {refuses("capsule-engine: external-check-input-v0.schema.json: the input does not validate: at '/': additionalProperties"), "refused"},
		"its line and another error":    {refuses("capsulectl actionstate: external-check-input-v0.schema.json: the input does not validate: at '/': additionalProperties; at '/record': type"), "refused"},
	} {
		p, path := effortChecker(t, c.body+checkerPrints("allow", passFinding))
		if c.cause == "timeout" {
			p.RulesChecker.Timeout = "2s"
		}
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
		"capsulectl actionstate: external-check-input-v0.schema.json: the input does not validate: at '/': additionalProperties",
	} {
		assert.True(t, agentEffortRefused.MatchString(line), line)
	}
	for _, line := range []string{
		"capsulectl actionstate: external-check-input-v0.schema.json: the input does not validate: at '/record': additionalProperties",
		"capsulectl actionstate: external-check-input-v0.schema.json: the input does not validate: at '/': additionalProperties; at '/record': type",
		"capsulectl actionstate: external-check-input-v0.schema.json: does not validate: at '/': additionalProperties",
		"capsule-engine: external-check-input-v0.schema.json: the input does not validate: at '/': additionalProperties",
	} {
		assert.False(t, agentEffortRefused.MatchString(line), line)
	}
}

// With nothing bought, a deal settled, cancelled or whose payment failed is out
// of the rule's scope, whatever a check found; the other rules keep their
// answers. A retry that goes through is judged as any purchase.
func TestNoPurchaseOutlivesAFailedCheck(t *testing.T) {
	check := ranRules("c", "pass", "d", answeredRule(effortRuleID, "fail"), answeredRule("r04-a", "fail"))
	check.Event.Check.Action = "pay"
	events := []sealedEvent{dealOpened("purchase"), check, allowedCheck("c")}
	cancel := sealedEvent{Event: dealEvent{Kind: "act", Act: &dealAct{Action: "cancel"}}}
	for name, c := range map[string]struct {
		events  []sealedEvent
		settled bool
		want    string
	}{
		"still open":               {events, false, "fail"},
		"settled":                  {events, true, "not_applicable"},
		"cancelled":                {append(slices.Clone(events), cancel), false, "not_applicable"},
		"open, the payment failed": {append(slices.Clone(events), failedPay(t)), false, "not_applicable"},
		"the retry went through":   {append(slices.Clone(events), failedPay(t), actedOn("pay")), false, "fail"},
	} {
		got := answersOf(v1CodeChecksOf(c.events, c.settled))
		answer, _, _ := strings.Cut(got[effortRuleID], " ")
		assert.Equal(t, c.want, answer, name)
		assert.Equal(t, "fail c", got["r04-a"], name)
	}
}

// failedPay is a payment's act event after its rail said it failed.
func failedPay(t *testing.T) sealedEvent {
	t.Helper()
	amount := int64(6000)
	raw, err := json.Marshal(dealEvent{Kind: "act", Act: &dealAct{Action: "pay", AmountMinor: &amount, Direction: "out", AuthorizedBy: "first"}})
	require.NoError(t, err)
	raw, err = failedActStep(raw)
	require.NoError(t, err)
	var ev dealEvent
	require.NoError(t, json.Unmarshal(raw, &ev))
	return sealedEvent{Event: ev}
}

// A failed payment is no purchase: the retry still has the notes, and the
// deal has bought nothing.
func TestAFailedPaymentEndsNothing(t *testing.T) {
	retry := checkedItem("c", "desk lamp")
	events := []sealedEvent{dealOpened("purchase"), moved(moveSearched, ""), moved(moveOptions, ""),
		moved(moveRecommended, "desk lamp"), failedPay(t), retry}
	assert.Equal(t, agentEffort{true, true, true}, agentEffortOf("c", events))
	bought, unchecked := purchases(events)
	assert.False(t, bought)
	assert.False(t, unchecked)
}

// Of several permitted checks of one purchase, the latest before it answers
// the rule on recorded notes; each purchase still counts.
func TestTheLatestCheckOfAPurchaseStands(t *testing.T) {
	check := func(id, effort, other string) sealedEvent {
		se := ranRules(id, "pass", "d", answeredRule(effortRuleID, effort), answeredRule("r04-a", other))
		se.Event.Check.Action = "pay"
		return se
	}
	open := dealOpened("purchase")
	bare, noted := check("bare", "fail", "fail"), check("noted", "pass", "pass")
	for name, c := range map[string]struct {
		events []sealedEvent
		want   string
	}{
		"noted, then bought":                  {[]sealedEvent{open, bare, noted, actedOn("pay")}, "pass noted"},
		"allowed, not yet bought":             {[]sealedEvent{open, bare, noted}, "pass noted"},
		"the later check is the worse":        {[]sealedEvent{open, noted, bare, actedOn("pay")}, "fail bare"},
		"a failed try between":                {[]sealedEvent{open, bare, failedPay(t), noted, actedOn("pay")}, "pass noted"},
		"an earlier purchase's failure stays": {[]sealedEvent{open, bare, actedOn("pay"), noted, actedOn("pay")}, "fail bare"},
	} {
		got := answersOf(v1CodeChecksOf(c.events, false))
		assert.Equal(t, c.want, got[effortRuleID], name)
		assert.True(t, strings.HasPrefix(got["r04-a"], "fail"), "%s: other rules keep the worst", name)
	}
}

// embeddedEveryday is the embedded asg/everyday versions, oldest first.
func embeddedEveryday(t *testing.T) []pack.Pack {
	t.Helper()
	var out []pack.Pack
	for _, e := range pack.Embedded() {
		p, err := e.Load()
		require.NoError(t, err)
		if strings.HasPrefix(p.ID, everydayRuleset) {
			out = append(out, p)
		}
	}
	require.NotEmpty(t, out)
	return out
}

// A check by a pack from before the rule on recorded notes, then a purchase:
// that pack has no such rule, so the list holds none and says nothing was
// unchecked.
func TestAnOlderPackHasNoRuleOnNotes(t *testing.T) {
	var older pack.Pack
	for _, p := range embeddedEveryday(t) {
		if p.ID == everydayRuleset+"0.3.11" {
			older = p
		}
	}
	require.NotEmpty(t, older.ID)
	check := ranRules("c", "pass", older.DefinitionDigest, answeredRule("r04-a", "pass"))
	check.Event.Check.Rules.RulesetID, check.Event.Check.Action = older.ID, "pay"
	got := v1CodeChecksOf([]sealedEvent{dealOpened("purchase"), check, allowedCheck("c"), actedOn("pay"), actedOn("pay")}, true)
	require.NotEmpty(t, got.Rules)
	for _, r := range got.Rules {
		assert.NotEqual(t, effortRuleID, r.RuleID)
		assert.NotEqual(t, notEvaluableUnchecked, r.NotEvaluableReason, r.RuleID)
	}
}

// effortRuleID is rule 28 of the newest asg/everyday pack. An engine whose
// newest is 0.3.11 predates the rule: this runs once the pin moves.
func TestTheRuleOnNotesIsThePacks(t *testing.T) {
	versions := embeddedEveryday(t)
	newest := versions[len(versions)-1]
	if newest.ID == everydayRuleset+"0.3.11" {
		t.Skip("the pinned engine predates the rule on recorded notes")
	}
	assert.True(t, slices.ContainsFunc(newest.Rules, func(r pack.Rule) bool { return r.ID == effortRuleID }),
		"%s has no %s", newest.ID, effortRuleID)
	assert.Equal(t, "28", everydayRuleID.FindStringSubmatch(effortRuleID)[1])
}
