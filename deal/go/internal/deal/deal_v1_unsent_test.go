// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// An offer cancelled before it was sent is not a dealing (evidencebook#1331):
// the counterparty memory counts a v1 deal only if its offer was sent or paid.
// Every case below runs the real offer, intent, cancel and pay-check verbs.

const unsentWho = `{"type":"purchase","who":{"name":"Kettle Shop","email":"shop@kettle.example"},"recourse":{"rail":"card","refundable":true}}`

// draftOffer writes an offer to a seller and seals the user's intent on it, as
// the ARD demo drafts a deal, and returns the deal id and the offer digest.
func draftOffer(t *testing.T) (dealID, offer string) {
	t.Helper()
	res := dealRun(t, "offer", "--input", writeJSON(t, offerTo(strings.Repeat("e", 64))), "--out", filepath.Join(t.TempDir(), "offer.json"))
	dealID, offer = res["deal_id"].(string), res["offer"].(string)
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, unsentWho))
	return dealID, offer
}

// payPause is a pay check on a v1 deal whose rules checker escalates, so it
// pauses and the card says why.
func payPause(t *testing.T, dealID string) map[string]any {
	t.Helper()
	pinChecker(t, map[string]any{"command": []string{stubChecker(t, "rules-ask", checkerPrints("escalate", `{"id":"x","check":"c/1","verdict":"fail"}`))}})
	ref := strings.Repeat("ab", 32)
	return dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+ref+`"`)))
}

func cancelOffer(t *testing.T, offer string, flags ...string) {
	t.Helper()
	dealRun(t, append([]string{"offer", "cancel", offer, "--out", filepath.Join(t.TempDir(), "cancel.json")}, flags...)...)
}

func firstDealing(t *testing.T, check map[string]any) bool {
	t.Helper()
	return check["recipient"].(map[string]any)["first_time"] == true
}

// A pay check for a seller whose only earlier deal is a draft cancelled with
// --unsent keeps its first-time-dealing line.
func TestAnUnsentCancelledDraftIsNotAnEarlierDealing(t *testing.T) {
	newV1Side(t)
	_, offer := draftOffer(t)
	cancelOffer(t, offer, "--unsent")

	next, _ := draftOffer(t)
	check := payPause(t, next)
	assert.True(t, firstDealing(t, check), "%v", check["recipient"])
	assert.Contains(t, check["card"], "First time dealing with this seller")
}

// The same draft cancelled without the declaration counts, as does one
// cancelled before the flag existed (no marker).
func TestACancelWithoutTheDeclarationStillCounts(t *testing.T) {
	newV1Side(t)
	_, offer := draftOffer(t)
	cancelOffer(t, offer)

	next, _ := draftOffer(t)
	check := payPause(t, next)
	assert.False(t, firstDealing(t, check), "%v", check["recipient"])
	assert.NotContains(t, strings.ToLower(check["card"].(string)), "first time dealing with this seller")
}

// A deal that is more than an offer is refused the declaration, and counts.
func TestUnsentIsRefusedOnADealPastItsOffer(t *testing.T) {
	newV1Side(t)
	dealID, offer := draftOffer(t)
	_, err := v1DB(t).Exec("SELECT 1")
	require.NoError(t, err)
	withSession(t, func(s *dealSession) {
		_, err := s.db.ExecContext(t.Context(), `UPDATE deal_versions SET state='agreed' WHERE deal_id=?`, dealID)
		require.NoError(t, err)
	})
	assert.Contains(t, v1Err(t, "offer", "cancel", offer, "--unsent", "--out", filepath.Join(t.TempDir(), "c.json")), "past its offer")
	withSession(t, func(s *dealSession) {
		unsent, err := s.v1UnsentDeals(t.Context())
		require.NoError(t, err)
		assert.Empty(t, unsent)
	})
}

// A marker on a deal whose cancellation did not complete says nothing: the
// deal is not cancelled, so it counts.
func TestAnUnsentMarkerCountsOnlyOnACancelledDeal(t *testing.T) {
	newV1Side(t)
	dealID, _ := draftOffer(t)
	withSession(t, func(s *dealSession) {
		require.NoError(t, s.markDealUnsent(t.Context(), dealID))
		unsent, err := s.v1UnsentDeals(t.Context())
		require.NoError(t, err)
		assert.Empty(t, unsent, "deal %s is offered, not cancelled", dealID)
	})
}

// Retrying the cancel after a failed --out keeps the declaration and writes
// one cancellation, byte for byte the one a plain cancel writes.
func TestUnsentCancelRetryAndPayload(t *testing.T) {
	newV1Side(t)
	_, offer := draftOffer(t)
	blocker := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(blocker, nil, 0o600))
	bad := filepath.Join(blocker, "cancel.json")
	_, err := invoke(t, "", "--profile", "deal", "deal", "offer", "cancel", offer, "--unsent", "--out", bad)
	require.Error(t, err)
	good := filepath.Join(t.TempDir(), "cancel.json")
	dealRun(t, "offer", "cancel", offer, "--unsent", "--out", good)
	withSession(t, func(s *dealSession) {
		unsent, err := s.v1UnsentDeals(t.Context())
		require.NoError(t, err)
		assert.Len(t, unsent, 1)
	})
	assert.Contains(t, v1Err(t, "offer", "cancel", offer, "--unsent", "--out", good), "already cancelled")
}

// A profile whose only history is an unsent cancelled draft is a new profile
// on its first pause, and the pause says it once.
func TestAnUnsentDraftLeavesTheProfileNew(t *testing.T) {
	newV1Side(t)
	_, offer := draftOffer(t)
	cancelOffer(t, offer, "--unsent")
	next, _ := draftOffer(t)
	first := payPause(t, next)
	assert.Equal(t, true, first["recipient"].(map[string]any)["new_profile"], "%v", first["recipient"])
	require.Equal(t, "pause", first["verdict"])
	again := payPause(t, next)
	assert.NotEqual(t, true, again["recipient"].(map[string]any)["new_profile"], "said once")
}

// v0 memory is unchanged: a v0 deal paid and then cancelled is still an
// earlier dealing (a v0 cancel can undo a paid deal), so the next pay check
// on the same merchant is not a first dealing.
func TestAPaidThenCancelledV0DealStillCounts(t *testing.T) {
	dealFixture(t)
	first := openMerchant(t, "redbubble.com")
	act(t, first, "pay", 600)
	act(t, first, "cancel", 0)

	next := openMerchant(t, "redbubble.com")
	check := dealRun(t, "check", "--deal", next, "--input", writeJSON(t, `{"action":"pay","amount_minor":1200,"authorized_max_minor":1200,"terms":{"price_minor":1200}}`))
	assert.False(t, firstDealing(t, check), "%v", check["recipient"])
}

// A cancel made without the declaration is not turned into an unsent one by
// a later `--unsent` run: it is refused as already cancelled and leaves no
// marker, so the sent-then-cancelled offer keeps counting.
func TestALaterUnsentRunDoesNotRewriteAPlainCancel(t *testing.T) {
	newV1Side(t)
	_, offer := draftOffer(t)
	cancelOffer(t, offer)
	assert.Contains(t, v1Err(t, "offer", "cancel", offer, "--unsent", "--out", filepath.Join(t.TempDir(), "again.json")), "already cancelled")
	withSession(t, func(s *dealSession) {
		unsent, err := s.v1UnsentDeals(t.Context())
		require.NoError(t, err)
		assert.Empty(t, unsent)
	})
}

// An offer the other side has answered (its agreement was received) was sent:
// --unsent is refused, and the deal keeps counting.
func TestUnsentIsRefusedOnAnOfferTheOtherSideAnswered(t *testing.T) {
	h := newHandshakeV1(t)
	h.buyer.act(t)
	dealRun(t, "receive", h.sellerAgree)
	assert.Contains(t, v1Err(t, "offer", "cancel", h.offer, "--unsent", "--out", filepath.Join(t.TempDir(), "c.json")), "past its offer")
	withSession(t, func(s *dealSession) {
		unsent, err := s.v1UnsentDeals(t.Context())
		require.NoError(t, err)
		assert.Empty(t, unsent)
	})
}

// An offer drafted and never cancelled is a dealing, and the cancellation file
// of an unsent cancel carries no mention of the declaration.
func TestAnUncancelledDraftCountsAndTheFileNamesNoDeclaration(t *testing.T) {
	newV1Side(t)
	draftOffer(t)
	next, _ := draftOffer(t)
	assert.False(t, firstDealing(t, payPause(t, next)))

	_, offer := draftOffer(t)
	out := filepath.Join(t.TempDir(), "cancel.json")
	dealRun(t, "offer", "cancel", offer, "--unsent", "--out", out)
	data, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.NotContains(t, strings.ToLower(string(data)), "unsent")
}

// An offer written before deal_v1 had a row per offer takes the declaration
// like any other.
func TestUnsentTakesAnOfferWithoutADealRow(t *testing.T) {
	newV1Side(t)
	_, offer := draftOffer(t)
	_, err := openWritableDB(t).Exec(`DELETE FROM deal_v1`)
	require.NoError(t, err)
	cancelOffer(t, offer, "--unsent")
	next, _ := draftOffer(t)
	assert.True(t, firstDealing(t, payPause(t, next)))
}

// The ARD re-ask: the first draft's pause already noted the new profile, so the
// re-ask after an unsent cancel does not note it again (Sherlock2, evidencebook#1331).
func TestAReAskAfterAnUnsentCancelDoesNotNoteTheNewProfileTwice(t *testing.T) {
	newV1Side(t)
	first, offer := draftOffer(t)
	paused := payPause(t, first)
	require.Equal(t, true, paused["recipient"].(map[string]any)["new_profile"], "%v", paused["recipient"])
	cancelOffer(t, offer, "--unsent")
	second, _ := draftOffer(t)
	again := payPause(t, second)
	assert.True(t, firstDealing(t, again), "the cancelled draft is not a dealing")
	assert.NotEqual(t, true, again["recipient"].(map[string]any)["new_profile"], "said once")
}
