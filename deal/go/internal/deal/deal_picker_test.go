package deal

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealcheck"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The user's words name no item, so the item is nobody's they can point to.
const pickerOpen = `{"type":"purchase","channel":"web",
	"intent":{"verbatim":"get me a cheap sticker, no more than $2","max_total_minor":200,"allowed":["pay","share_contact"]},
	"who":{"name":"sticker_shop_example","domain":"marketplace.example"},
	"terms":{"item":"Fawn Sticker","price_minor":175,"currency":"USD"},
	"recourse":{"rail":"card","refundable":true}}`

const pickerPay = `{"action":"pay","amount_minor":190,"authorized_max_minor":190,"terms":{"item":"Fawn Sticker","price_minor":175},"recourse":{"rail":"card","refundable":true}}`

// viewerRuntime matches the plain `<script>` blocks. The viewer's runtime and
// receipt modules are the viewer's own source, so from capsule-viewer
// go/v0.37.0 they name fields and hold wording of their own ("you_chose",
// picker words). What these tests read is the page's data, its markup and the
// bootstrap capsulectl writes (the block that calls renderEvidenceGraph
// with the page's options), so
// withoutViewerRuntime drops every plain script except that bootstrap.
var viewerRuntime = regexp.MustCompile(`(?s)<script>.*?</script>`)

func withoutViewerRuntime(page []byte) string {
	return viewerRuntime.ReplaceAllStringFunc(string(page), func(block string) string {
		if strings.Contains(block, renderCall) {
			return block
		}
		return ""
	})
}

// pickerClaims are the words that say who picked.
var pickerClaims = []string{"not you", "you didn't choose", "I picked", "I chose", "the agent picked"}

func assertNoPickerClaim(t *testing.T, v any) {
	t.Helper()
	raw, err := json.Marshal(v)
	require.NoError(t, err)
	for _, claim := range pickerClaims {
		assert.NotContains(t, string(raw), claim)
	}
}

// pickerDeal opens a deal with no materiality predicate, so every pick pauses.
func pickerDeal(t *testing.T, open string) string {
	t.Helper()
	materialityFixture(t)
	return dealRun(t, "open", "--input", writeJSON(t, open))["deal_id"].(string)
}

// With --picker-unknown the check pauses as it would without it, and says
// only that there is no record of the user naming the item: on the card, in
// the check's output and in the report, before and after the answer.
func TestAnUnknownPickerIsNeverSaid(t *testing.T) {
	known := pickerDeal(t, pickerOpen)
	before := dealRun(t, "check", "--deal", known, "--input", writeJSON(t, pickerPay))
	require.Equal(t, "pause", before["verdict"])
	assert.Contains(t, before["card"], "Why I'm asking: Check the item: Fawn Sticker.") // no asked.item: no claim about who named it (#2837)
	assert.Equal(t, []string{"agent_picked"}, rules(before))
	assert.NotContains(t, before, "picked_unattributed")

	id := pickerDeal(t, pickerOpen)
	check := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, pickerPay), "--picker-unknown")
	require.Equal(t, before["verdict"], check["verdict"])
	assert.Equal(t, optionLabels(before), optionLabels(check))
	assert.Contains(t, check["card"], "Why I'm asking: Check the item: Fawn Sticker.")
	assert.Equal(t, []string{"unattributed_pick"}, rules(check))
	assert.Empty(t, check["picked_by_agent"])
	assert.Equal(t, []any{map[string]any{"field": "item", "label": "item", "value": "Fawn Sticker"}}, check["picked_unattributed"])
	assertPlainCard(t, check)
	assertNoPickerClaim(t, check)

	// The card binds the answer byte for byte, as every card does.
	card := check["card"].(string)
	_, err := answer(t, id, check["check_id"].(string), "ok", shownCard(t, card+" "))
	require.ErrorContains(t, err, "the card shown is not the card checked")
	_, err = answer(t, id, check["check_id"].(string), "ok", shownCard(t, card))
	require.NoError(t, err)

	// The reference checker (Python) verifies a deal that used the flag.
	_, export := exportRecords(t, id)
	checkProfile(t, export)

	report := dealRun(t, "report", "--deal", id)
	assert.Contains(t, fmt.Sprint(report["did"]), "no record that you named: item Fawn Sticker")
	assertNoPickerClaim(t, report)
}

// Beside another reason to pause, an unknown pick the predicate does not
// pause on is the good-to-know line.
func TestAnUnknownPickBesideAnotherPauseIsGoodToKnow(t *testing.T) {
	dealFixture(t) // the neutral predicate: an item pick alone does not pause
	id := dealRun(t, "open", "--input", writeJSON(t, pickerOpen))["deal_id"].(string)
	check := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","amount_minor":250,"authorized_max_minor":250,"terms":{"item":"Fawn Sticker","price_minor":175},"recourse":{"rail":"card","refundable":true}}`), "--picker-unknown")
	require.Equal(t, "pause", check["verdict"])
	assert.NotContains(t, rules(check), ruleUnattributedPick)
	assert.NotContains(t, check["card"], "you named Fawn Sticker")
	assert.NotContains(t, check["card"], "I chose")
	assert.Contains(t, check["card"], "Fawn Sticker?", "the card still names the item")
	assertNoPickerClaim(t, check)
}

// Acting on an unknown pick without the user's answer is an anomaly: the
// email says what the record does not show, and the counterparty's copy and
// the report claim no picker.
func TestAnUnknownPickInASharedAnomaly(t *testing.T) {
	id := pickerDeal(t, pickerOpen)
	check := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, pickerPay), "--picker-unknown")
	require.Equal(t, "pause", check["verdict"])
	dealRun(t, "note", "--deal", id, "--kind", "act", "--input", writeJSON(t, `{"action":"pay","amount_minor":190,"rail":"card"}`))
	email, shared := filepath.Join(t.TempDir(), "receipt.eml"), filepath.Join(t.TempDir(), "shared.html")
	report := dealRun(t, "report", "--deal", id, "--email", email)
	dealRun(t, "report", "--deal", id, "--share", "counterparty", "--to", "the shop", "--html", shared)
	assertNoPickerClaim(t, report)
	for file, says := range map[string]string{email: "Check the item: Fawn Sticker", shared: "A choice the request did not name, with no record of who made it"} {
		raw, err := os.ReadFile(file)
		require.NoError(t, err)
		read := withoutViewerRuntime(raw)
		assertNoPickerClaim(t, read)
		assert.Contains(t, read, says, file)
		assert.NotContains(t, read, "unattributed pick", file)
	}
}

// The item the user handed the agent to choose stays the agent's: the host's
// flag does not undo what the user's own words delegated.
func TestADelegatedPickStaysTheAgentsWithAnUnknownPicker(t *testing.T) {
	st := dealState{pickerUnknown: true, chose: "Fawn Sticker", intent: dealIntent{Delegated: []string{"item"}}}
	agents, unknown := st.splitDelegated([]dealcheck.MaterialityAttribute{
		{Field: "item", Label: "item", Value: "Fawn Sticker"},
		{Field: "place", Label: "place", Value: "HOU"},
	})
	require.Len(t, agents, 1)
	assert.True(t, agents[0].Delegated)
	require.Len(t, unknown, 1)
	assert.Equal(t, "place", unknown[0].Field)
}

// The re-check before a payment is sent judges the check as it was judged: an
// unknown picker is not a new reason that refuses the send.
func TestTheSendRecheckKeepsTheUnknownPicker(t *testing.T) {
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	pin(t, writePredicate(t, `{"type":"materiality-predicate/v0","name":"items","version":"1","material":[{"field":"item"}]}`))
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"buy the lamp, at most 70 dollars","max_total_minor":7000}`), "--opening", writeJSON(t, v1Opening))
	check := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+v1LnHash+`"`)), "--picker-unknown")
	require.Equal(t, "pause", check["verdict"], "%v", check)
	assert.Contains(t, rules(check), ruleUnattributedPick)
	_, err := answer(t, h.dealID, check["check_id"].(string), "ok", shownCard(t, check["card"].(string)))
	require.NoError(t, err)
	var id string
	withSession(t, func(s *dealSession) {
		journal, err := s.v1DealJournal(t.Context(), h.dealID)
		require.NoError(t, err)
		id = checkDigest(t, journal)
	})
	dealRun(t, "settle", "--deal", h.dealID, "--check", id, "--sent", "--payment-ref-type", "ln.payment_hash")
}

// Where the record of what was asked names the item, another one is said as a
// change from it, in today's words (#2837).
func TestAnItemOtherThanTheOneAskedKeepsItsWords(t *testing.T) {
	asked := strings.Replace(pickerOpen, `"max_total_minor":200,`, `"max_total_minor":200,"asked":{"item":"Owl Sticker"},`, 1)
	id := pickerDeal(t, asked)
	check := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, pickerPay))
	assert.Contains(t, check["card"], "it's not what you asked for (item: you asked for Owl Sticker")
	assert.NotContains(t, check["card"], "Check the item")
}
