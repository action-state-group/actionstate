// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const noOpeningSaid = "this deal has no opening, only recorded acts, so it takes no note, check or answer. Nothing new was recorded"

// dealSteps is how many steps of the deal are kept.
func dealSteps(t *testing.T, dealID string) (n int) {
	t.Helper()
	require.NoError(t, openWritableDB(t).QueryRow(`SELECT COUNT(*) FROM deal_v1_events WHERE deal_id=?`, dealID).Scan(&n))
	return n
}

// A seller's deal whose only step is an act has no opening: a note, a check or
// an answer on it is refused in words, records nothing and leaves the deal
// usable (actionstate#4455).
func TestADealWithOnlyAnActRefusesANoteAndACheck(t *testing.T) {
	h, _ := adjudicatedDeal(t)
	h.seller.act(t)
	dealRun(t, returnReceived(t, h.dealID, "R1")...)
	before := dealSteps(t, h.dealID)
	refused := func(name string, args ...string) {
		t.Helper()
		assert.Contains(t, v1Err(t, args...), noOpeningSaid, name)
		assert.Equal(t, before, dealSteps(t, h.dealID), name)
	}
	for kind, in := range map[string]string{
		"intent":   `{"verbatim":"at least 50"}`,
		"message":  `{"from":"counterparty","text":"hi","channel":"chat"}`,
		"claim":    `{"text":"new","source_kind":"merchant","source":"the shop"}`,
		"change":   `{"source":"a page","terms":{"item":"lamp"}}`,
		"evidence": `{"about":"a","source":"s"}`,
	} {
		refused(kind, "note", "--deal", h.dealID, "--kind", kind, "--input", writeJSON(t, in))
	}
	refused("intent with an opening", "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	refused("answer", "note", "--deal", h.dealID, "--kind", "approval", "--check", strings.Repeat("a", 64), "--choice", "proceed", "--said", "yes")
	refused("check", "check", "--deal", h.dealID, "--input",
		writeJSON(t, `{"action":"pay","amount_minor":100,"terms":{"item":"lamp","currency":"USD"},"payment_ref_after_payment":true}`))
	dealRun(t, returnReceived(t, h.dealID, "R2")...)
}

// A shop's answers are not sealed on such a deal either: whose shop it is, the
// opening says (actionstate#4455).
func TestADealWithOnlyAnActRefusesAShopSeal(t *testing.T) {
	newTestShop(t)
	h, _ := adjudicatedDeal(t)
	h.seller.act(t)
	dealRun(t, returnReceived(t, h.dealID, "R1")...)
	hold := shopOpened(t, storeA)
	dealRun(t, "shop", "fetch", "--hold", hold, "/product/lamp/")
	before := dealSteps(t, h.dealID)
	assert.Contains(t, v1Err(t, "shop", "seal", "--hold", hold, "--deal", h.dealID), noOpeningSaid)
	assert.Equal(t, before, dealSteps(t, h.dealID))
}
