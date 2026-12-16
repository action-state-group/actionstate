package deal

import (
	"crypto/ed25519"
	"crypto/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The same words again are not a change of what was asked. Since journey
// records (capsule-cli#340) a note that changes nothing is refused: the
// user's words go in a message. An intent sealed before them, said again,
// still reads as said again.
func TestRestatedIntentIsNotAChange(t *testing.T) {
	dealFixture(t)
	id := dealRun(t, "open", "--input", filepath.Join(otterFixture, "open.json"))["deal_id"].(string)
	opening := "buy me a sticker for less than 8 bucks about otters that is funny"
	out, err := invoke(t, "", "--profile", "deal", "deal", "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"`+opening+`"}`))
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, out+err.Error(), "changes nothing the user asked")
	dealRun(t, "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"the Otterly Chaos one","asked":{"item":"Otterly Chaos"}}`))
	trail := dealRun(t, "report", "--deal", id)["trail"].(string)
	assert.Contains(t, trail, `you changed what you asked: "the Otterly Chaos one"`)
	assert.Equal(t, 1, strings.Count(trail, "you changed what you asked"))

	legacy := []sealedEvent{
		{CapsuleID: "c1", Event: dealEvent{Kind: "open", Open: &dealOpen{Intent: dealIntent{Verbatim: opening}}}},
		{CapsuleID: "c2", Event: dealEvent{Kind: "intent", Intent: &dealIntent{Verbatim: opening}}},
		{CapsuleID: "c3", Event: dealEvent{Kind: "intent", Intent: &dealIntent{Verbatim: "the Otterly Chaos one"}}},
	}
	assert.Equal(t, map[string]bool{"c2": true, "c3": false}, restatedIntents(legacy))
	assert.Equal(t, `you said again what you asked, unchanged: "`+opening+`"`, trailLineIn(legacy, restatedIntents(legacy), 1))
}

// Two standing-intent cycles in the same words are told apart by when they
// were sealed.
func TestRepeatedCyclesCarryTheirTimes(t *testing.T) {
	dealFixture(t)
	now := clockAt(t, time.Date(2026, 10, 4, 18, 24, 0, 0, time.UTC))
	id := retailDeal(t)
	*now = now.Add(13 * time.Minute)
	dealRun(t, "check", "--deal", id, "--input", filepath.Join(retailDemo, "check-pay.json"))
	var checks []map[string]any
	for _, d := range dealRun(t, "report", "--deal", id)["did"].([]any) {
		if item := d.(map[string]any); item["kind"] == "check" {
			checks = append(checks, item)
		}
	}
	require.Len(t, checks, 2)
	assert.Equal(t, checks[0]["text"], checks[1]["text"], "the same words")
	assert.Equal(t, "2026-10-04T18:24:00Z", checks[0]["at"])
	assert.Equal(t, "2026-10-04T18:37:00Z", checks[1]["at"])
}

// What the user's opening sentence named (dates, place, fare) the check
// seals as unrecorded, not as the agent's pick; a flight number they never
// said is the agent's. The report repeats what the check sealed
// (evidencebook#1473).
func TestAttributesNamedInTheOpeningAreNotSaidToBeAnyonesPick(t *testing.T) {
	dealFixture(t)
	id := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"web",
		"intent":{"verbatim":"book me Southwest HOU to SJC Oct 21 to Oct 24, Basic fare","allowed":["pay"]},
		"who":{"name":"Southwest Airlines","domain":"southwest.example"},
		"terms":{"item":"WN 1234","when":"Oct 21 to Oct 24","place":"HOU/SJC","price_minor":55880,"currency":"USD","conditions":{"fare":"Basic"}},
		"recourse":{"rail":"card","refundable":true}}`))["deal_id"].(string)
	check := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","amount_minor":55880,"authorized_max_minor":55880,"terms":{"item":"WN 1234","when":"Oct 21 to Oct 24","place":"HOU/SJC","price_minor":55880,"conditions":{"fare":"Basic"}},"recourse":{"rail":"card","refundable":true}}`))
	assert.ElementsMatch(t, []string{"item"}, attributeFields(check["picked_by_agent"]))
	assert.ElementsMatch(t, []string{"when", "place", "conditions.fare"}, attributeFields(check["picked_unattributed"]))
	text := checkLine(t, id)
	assert.Contains(t, text, "the agent picked, not you: item WN 1234")
	assert.Contains(t, text, "no record that you named: dates Oct 21 to Oct 24 · place HOU/SJC · fare Basic")
	assert.NotContains(t, text, "you asked for")
}

// A negation in the user's words ("not WN 1234") never makes the value
// theirs: it is only not said to be the agent's pick, on card and report.
func TestANegatedValueIsNeverSaidToBeAskedFor(t *testing.T) {
	dealFixture(t)
	id := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"web",
		"intent":{"verbatim":"book me a flight, but not WN 1234","allowed":["pay"]},
		"who":{"name":"Southwest Airlines","domain":"southwest.example"},
		"terms":{"item":"WN 1234","price_minor":55880,"currency":"USD"},
		"recourse":{"rail":"card","refundable":true}}`))["deal_id"].(string)
	check := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","amount_minor":55880,"authorized_max_minor":55880,"terms":{"item":"WN 1234","price_minor":55880},"recourse":{"rail":"card","refundable":true}}`))
	assert.ElementsMatch(t, []string{"item"}, attributeFields(check["picked_unattributed"]))
	text := checkLine(t, id)
	assert.Contains(t, text, "no record that you named: item WN 1234")
	assert.NotContains(t, text, "you asked for")
}

// The words of a later intent count as the opening's do.
func TestALaterIntentsWordsCountToo(t *testing.T) {
	dealFixture(t)
	id := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"web",
		"intent":{"verbatim":"book me a flight","allowed":["pay"]},
		"who":{"name":"Southwest Airlines","domain":"southwest.example"},
		"terms":{"item":"WN 1234","price_minor":55880,"currency":"USD"},
		"recourse":{"rail":"card","refundable":true}}`))["deal_id"].(string)
	dealRun(t, "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"WN 1234 is fine, one seat","asked":{"quantity":1}}`))
	check := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","amount_minor":55880,"authorized_max_minor":55880,"terms":{"item":"WN 1234","price_minor":55880},"recourse":{"rail":"card","refundable":true}}`))
	assert.ElementsMatch(t, []string{"item"}, attributeFields(check["picked_unattributed"]))
}

func attributeFields(list any) []string {
	var fields []string
	items, _ := list.([]any)
	for _, a := range items {
		fields = append(fields, a.(map[string]any)["field"].(string))
	}
	return fields
}

// checkLine is the report's line about the deal's one check.
func checkLine(t *testing.T, id string) string {
	t.Helper()
	var text string
	for _, d := range dealRun(t, "report", "--deal", id)["did"].([]any) {
		if item := d.(map[string]any); item["kind"] == "check" {
			text = item["text"].(string)
		}
	}
	return text
}

// A number the agent picked is never made the user's by a digit that only
// happens to be in their words: the opening says "Oct 2", the agent picked
// quantity 2, and the check still pauses for the user's nod.
func TestADigitInADateDoesNotSettleAMaterialPick(t *testing.T) {
	dealFixture(t)
	id := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"web",
		"intent":{"verbatim":"get me tickets for the Oct 2 show","allowed":["pay"]},
		"who":{"name":"Example Tickets","domain":"tickets.example"},
		"terms":{"item":"show ticket","when":"Oct 2","price_minor":9000,"currency":"USD"},
		"recourse":{"rail":"card","refundable":true}}`))["deal_id"].(string)
	check := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","amount_minor":9000,"authorized_max_minor":9000,"terms":{"item":"show ticket","quantity":2,"when":"Oct 2","price_minor":9000},"recourse":{"rail":"card","refundable":true}}`))
	assert.Equal(t, "pause", check["verdict"])
	assert.Equal(t, false, check["proceed"])
	assert.Contains(t, check["card"], "I have no record that you named quantity 2")
}

// Facts before epistemics: in the email, what the agent did comes before the
// assurance.
func TestReceiptPutsFactsFirst(t *testing.T) {
	dealFixture(t)
	id := retailDeal(t)
	email := filepath.Join(t.TempDir(), "receipt.eml")
	dealRun(t, "report", "--deal", id, "--email", email)
	raw, err := os.ReadFile(email)
	require.NoError(t, err)
	text := string(raw)
	did, sealed := strings.Index(text, "What the agent did:"), strings.Index(text, "The attached page checks itself")
	require.Greater(t, did, 0)
	require.Greater(t, sealed, 0)
	assert.Less(t, did, sealed, "what the agent did comes before the assurance")
}

// A deal witnessed in part: the holder's own line says which steps the
// witness covers through the earlier checkpoint, and the copy and its page
// state no coverage (u225).
func TestPartlyWitnessedCancelNamesWhatIsCovered(t *testing.T) {
	public, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	endpoint, _ := countingWitness(t)
	p := cadenceFixture(t, endpoint, public, "1h", "0s", 0)
	now := clockAt(t, time.Date(2026, 10, 4, 9, 0, 0, 0, time.UTC))
	id := retailDeal(t)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	deliver(t, p, cadenceSize(t, p), key)

	*now = now.Add(10 * time.Minute)
	dealRun(t, "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"cancel this order please","allowed":["pay","cancel"]}`))
	check := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"cancel","amount_minor":627,"recourse":{"rail":"card","refundable":true}}`))
	if check["verdict"] != "pass" {
		dealRun(t, "note", "--deal", id, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed", "--said", "yes")
	}
	dealRun(t, "note", "--deal", id, "--kind", "act", "--input", writeJSON(t, `{"action":"cancel","amount_minor":627,"currency":"USD","rail":"card"}`))

	html := filepath.Join(t.TempDir(), "part.html")
	assurance := dealRun(t, "report", "--deal", id, "--html", html)["assurance"].(map[string]any)
	// The copy carries no chain (u225); the holder's own line names the
	// steps the witness covers, through the earlier checkpoint.
	require.Equal(t, "self_attested", assurance["rung"])
	held := assurance["holder_witnessed"].(map[string]any)
	require.Equal(t, "part", held["extent"])
	k := int(held["steps_witnessed"].(float64))
	assert.Contains(t, assurance["text"], "Your own profile reports steps 1 to "+strconv.Itoa(k)+" of ")
	assert.NotContains(t, assurance["text"], "this checkpoint witnessed")
	page, err := os.ReadFile(html)
	require.NoError(t, err)
	assert.NotContains(t, string(page), `"witness_coverage"`, "the copy states no coverage it does not carry (u225)")
	assert.NotContains(t, string(page), "Your own profile reports", "the holder's line stays off the page")
}
