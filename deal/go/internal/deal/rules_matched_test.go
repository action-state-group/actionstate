package deal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// echoMatched is a checker body that names the first record of the history it
// was sent as the one a repeat matched, when asked for it.
const echoMatched = `m=$(sed 's/.*"history":\[//' "$0.input" | grep -o '"capsule_id":"[0-9a-f]\{64\}"' | head -1 | cut -d'"' -f4)
case " $* " in *" --matched-capsule-id "*) extra=',"matched_capsule_id":"'$m'"' ;; *) extra='' ;; esac
printf '%s' '{"schema":"external-check-result/v0","ruleset_id":"example-rules/1.0.0","definition_digest":"` + exampleRulesDigest + `","verdict":"escalate","findings":[{"id":"dedupe","check":"dedupe/1","verdict":"fail","reason":"the same item was bought before"'"$extra"'}]}'`

// olderEngine refuses a flag it does not know with its usage line alone, and
// counts its runs.
const olderEngine = `echo run >> "$0.runs"
case " $* " in *" --matched-capsule-id "*) echo 'usage: capsule-engine guard check [--pack ID] [--limits PROFILE.json] < external-check-input.json' >&2; exit 1 ;; esac
` + `printf '%s' '{"schema":"external-check-result/v0","ruleset_id":"example-rules/1.0.0","definition_digest":"` + exampleRulesDigest + `","verdict":"allow","findings":[]}'`

func pinGuardCheck(t *testing.T, name, body, limit string) string {
	t.Helper()
	// The checker that runs is a copy, so "$0" is not this path.
	path := stubChecker(t, name, "")
	stubChecker(t, name, strings.ReplaceAll(body, "$0", path))
	pinChecker(t, map[string]any{"command": []string{path, "guard", "check"}, "timeout": limit})
	return path
}

// paidDeal records one paid act with a payee, the history a later check sends.
func paidFawnDeal(t *testing.T) {
	t.Helper()
	id := dealRun(t, "open", "--input", writeJSON(t, fawnOpen))["deal_id"].(string)
	dealRun(t, "check", "--deal", id, "--input", writeJSON(t, fawnPay))
	dealRun(t, "note", "--deal", id, "--kind", "act", "--input", writeJSON(t, `{"action":"pay","amount_minor":175,"payee":"sticker_shop_example"}`))
}

// A matched id is shown as the person's own earlier deal, in local output
// only: never sealed, shared or kept in the re-run input (evidencebook#1474).
func TestTheCheckNamesTheEarlierDealARepeatMatched(t *testing.T) {
	dealFixture(t)
	paidFawnDeal(t)
	pinGuardCheck(t, "rules-echo", echoMatched, "60s")
	id := dealRun(t, "open", "--input", writeJSON(t, fawnOpen))["deal_id"].(string)
	check := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, fawnPay))
	line, _ := check["rules_matched_deal"].(string)
	assert.Contains(t, line, "The earlier one, in another deal: $1.75 to sticker_shop_example, ", "%v", check)
	assert.NotContains(t, check["card"], "The earlier one")

	events, _ := dealEvents(t, id)
	raw, err := json.Marshal(events)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "matched_capsule_id")
	assert.NotContains(t, string(raw), "The earlier one")
	shared := filepath.Join(t.TempDir(), "shared.html")
	dealRun(t, "report", "--deal", id, "--share", "counterparty", "--to", "the shop", "--html", shared)
	out, err := os.ReadFile(shared)
	require.NoError(t, err)
	assert.NotContains(t, string(out), "The earlier one")
}

// The setup page pins the check under another name, `check --emit`: it is
// asked for the earlier deal too, and the card says why the rules ask, ahead of
// the item the person did not name (evidencebook#2716, Sherlock's words).
func TestTheCardSaysARepeatUnderTheSetupPagesPin(t *testing.T) {
	const why = "Why I'm asking: another deal went through recently, and I can't tell if this is the same thing again."
	check := func(t *testing.T, body string) map[string]any {
		t.Helper()
		dealFixture(t)
		paidFawnDeal(t)
		path := stubChecker(t, "rules-emit", "")
		stubChecker(t, "rules-emit", strings.ReplaceAll(body, "$0", path)) // the checker that runs is a copy
		pinChecker(t, map[string]any{"command": []string{path, "check", "--emit", "external-check-result/v0", "--pack", "asg/everyday/0.3.8", "--unchecked-caps", "per_action,window"}, "timeout": "60s"})
		id := dealRun(t, "open", "--input", writeJSON(t, fawnOpen))["deal_id"].(string)
		got := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, fawnPay))
		require.Equal(t, "evaluated", got["rules"].(map[string]any)["status"], "%v", got["rules"])
		return got
	}
	repeat := strings.Replace(echoMatched, "the same item was bought before", "the act matches one already taken in another deal recently", 1)
	t.Run("a repeat in another deal", func(t *testing.T) {
		got := check(t, `[ "$1 $2 $3 $4 $5" = "check --emit external-check-result/v0 --matched-capsule-id --pack" ] || { echo "arguments: $*" >&2; exit 1; }
`+repeat)
		assert.Contains(t, got["rules_matched_deal"], "The earlier one, in another deal: $1.75 to sticker_shop_example, ", "%v", got)
		assert.Contains(t, got["card"], why)
		assert.Contains(t, got["card"], "Your rules ask for your OK on this", "the repeat line removes no reason (evidencebook#2726)")
	})
	t.Run("a rule that denies beside it", func(t *testing.T) {
		got := check(t, strings.Replace(repeat, `"verdict":"escalate"`, `"verdict":"deny"`, 1))
		assert.NotContains(t, got["card"], "I can't tell if this is the same thing again", "a refusal asks nothing")
	})
	t.Run("a repeat in the same deal", func(t *testing.T) {
		got := check(t, echoMatched)
		assert.NotContains(t, got["card"], "another deal went through recently")
	})
	t.Run("a rule that did not fail", func(t *testing.T) {
		got := check(t, strings.Replace(repeat, `"verdict":"fail"`, `"verdict":"pass"`, 1))
		assert.NotContains(t, got["card"], "another deal went through recently")
	})
}

func TestTheSubcommandsThatNameAMatch(t *testing.T) {
	for _, tc := range []struct {
		args string
		want int
	}{
		{"guard check", 2},
		{"guard check --pack a", 2},
		{"check --emit external-check-result/v0", 3},
		{"check --emit external-check-result/v0 --pack a --unchecked-caps window", 3},
		{"check --emit external-check-result/v1 --pack a", 0},
		{"check --emit", 0},
		{"check --pack a", 0},
		{"check --emit external-check-result/v0 --other x", 0},
		{"guard", 0},
		{"", 0},
	} {
		assert.Equal(t, tc.want, matchedSubcommand(strings.Fields(tc.args)), tc.args)
	}
}

// An older guard check refuses the flag: the check runs again without it. Any
// other failure is the check's answer, run once.
func TestAnOlderGuardCheckIsRunWithoutTheFlag(t *testing.T) {
	for name, tc := range map[string]struct {
		body, status string
		runs         int
	}{
		"usage refusal":                   {olderEngine, "evaluated", 2},
		"usage among other words":         {`echo run >> "$0.runs"; printf 'the limits file cannot be read\nusage: capsule-engine guard check\n' >&2; exit 1`, "not_evaluated", 1},
		"usage with an error on its line": {`echo run >> "$0.runs"; echo 'usage: capsule-engine guard check: permission denied' >&2; exit 1`, "not_evaluated", 1},
		"an error inside the usage":       {`echo run >> "$0.runs"; printf 'usage: capsule-engine guard check [--pack ID\nerror: unreadable] < external-check-input.json\n' >&2; exit 1`, "not_evaluated", 1},
		"timeout":                         {`echo run >> "$0.runs"; exec sleep 30`, "not_evaluated", 1},
		"other failure":                   {`echo run >> "$0.runs"; echo 'the limits file cannot be read' >&2; exit 1`, "not_evaluated", 1},
	} {
		t.Run(name, func(t *testing.T) {
			dealFixture(t)
			limit := "60s"
			if name == "timeout" {
				limit = "3s"
			}
			path := pinGuardCheck(t, "rules-older", tc.body, limit)
			id := dealRun(t, "open", "--input", writeJSON(t, fawnOpen))["deal_id"].(string)
			check := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, fawnPay))
			assert.Equal(t, tc.status, check["rules"].(map[string]any)["status"], "%v", check)
			if name == "timeout" {
				assert.Contains(t, check["rules"].(map[string]any)["reason"], "did not answer within 3s")
			}
			assert.NotContains(t, check, "rules_matched_deal")
			runs, err := os.ReadFile(path + ".runs")
			require.NoError(t, err)
			assert.Equal(t, tc.runs, strings.Count(string(runs), "run"))
		})
	}
}

func TestTheEarlierDealLine(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.Local)
	at := time.Date(2026, 10, 21, 12, 0, 0, 0, time.Local)
	amount := int64(6000)
	paid := dealAct{Action: "pay", AmountMinor: &amount}
	assert.Equal(t, "The earlier one, in another deal: $60 to Lamp Shop, Oct 21.", earlierDealLine(paid, "Lamp Shop", "USD", at, now, ", in another deal"))
	assert.Equal(t, "The earlier one, in another deal: $60 to Lamp Shop, Oct 21, 2025.", earlierDealLine(paid, "Lamp Shop", "USD", at.AddDate(-1, 0, 0), now, ", in another deal"))
	assert.Equal(t, "The earlier one, in another deal: $60, Oct 21.", earlierDealLine(paid, "", "USD", at, now, ", in another deal"))
	assert.Equal(t, "The earlier one, in another deal: confirming a commitment with Lamp Shop, Oct 21.", earlierDealLine(dealAct{Action: "commit"}, "Lamp Shop", "USD", at, now, ", in another deal"))
	assert.Equal(t, "The earlier one, in another deal: paying Lamp Shop, Oct 21.", earlierDealLine(dealAct{Action: "pay"}, "Lamp Shop", "USD", at, now, ", in another deal"))
	assert.Empty(t, earlierDealLine(dealAct{Action: "commit"}, "", "USD", at, now, ", in another deal"), "an act with no amount and nobody named is dropped")
}

// An x-deal-v1 act is sent under a capsule_id of its own, and resolves.
func TestTheCheckNamesAnEarlierV1Act(t *testing.T) {
	paidDeal(t, paymentOffer)
	legacyV0(t)
	pinGuardCheck(t, "rules-echo", echoMatched, "60s")
	id := dealRun(t, "open", "--input", writeJSON(t, fawnOpen))["deal_id"].(string)
	check := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, fawnPay))
	assert.Contains(t, check["rules_matched_deal"], "The earlier one, in another deal: $", "%v", check)
}

// An act that names no payee is with whoever the check it rests on read, not
// the opening's merchant.
func TestTheEarlierDealNamesWhoTheCheckRead(t *testing.T) {
	events := []sealedEvent{
		{CapsuleID: "open", Event: dealEvent{Kind: "open", Open: &dealOpen{Who: dealWho{Name: "First Shop"}}}},
		{CapsuleID: "snap", Event: dealEvent{Kind: "snapshot", Snapshot: &dealSnapshot{Action: "pay", Who: &dealWho{Name: "Second Shop", Payee: "M. Torres"}}}},
		{CapsuleID: "check", Event: dealEvent{Kind: "check", Check: &dealCheckResult{Snapshot: "snap"}}},
		{CapsuleID: "act", Event: dealEvent{Kind: "act", Act: &dealAct{Action: "pay", AuthorizedBy: "check"}}},
	}
	assert.Equal(t, "M. Torres", actPayee(events, "act"))
	events[3].Event.Act.Payee = "Named Shop"
	assert.Equal(t, "Named Shop", actPayee(events, "act"))
	events[3].Event.Act = &dealAct{Action: "pay"}
	assert.Empty(t, actPayee(events, "act"), "an unchecked act says nobody")
}

// What is kept for a re-run is what the check was given: the flag that asks
// for the match, and the match itself, are not part of it.
func TestAKeptRunDoesNotAskForTheMatch(t *testing.T) {
	dealFixture(t)
	path := stubChecker(t, "rules-keep", "")
	stubChecker(t, "rules-keep", strings.ReplaceAll(echoMatched, "$0", path))
	pinChecker(t, map[string]any{"command": []string{path, "guard", "check"}})
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	id := strings.Repeat("ab", 32)
	input := []byte(`{"history":[{"capsule_id":"` + id + `"}]}`)
	rules := runPinnedChecker(t.Context(), p, dealRoleBuyer, input, nil, true, true)
	require.Equal(t, "evaluated", rules.Status, rules.Reason)
	assert.Equal(t, id, rules.Matched)
	require.NotNil(t, rules.Input)
	assert.Equal(t, input, rules.Input.Input)
	assert.Equal(t, []string{"guard", "check"}, rules.Input.Arguments)
}

func TestAnEarlierActOfThisDealIsNotCalledAnothers(t *testing.T) {
	at := time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC)
	paid := dealAct{Action: "pay"}
	assert.Equal(t, "The earlier one, in this deal: paying Lamp Shop, Oct 21.", earlierDealLine(paid, "Lamp Shop", "USD", at, at, earlierWhere("deal-a", "deal-a")))
	assert.Equal(t, "The earlier one, in another deal: paying Lamp Shop, Oct 21.", earlierDealLine(paid, "Lamp Shop", "USD", at, at, earlierWhere("deal-b", "deal-a")))
	assert.Equal(t, "The earlier one: paying Lamp Shop, Oct 21.", earlierDealLine(paid, "Lamp Shop", "USD", at, at, earlierWhere("", "deal-a")))
}
