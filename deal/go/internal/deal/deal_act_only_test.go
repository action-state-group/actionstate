// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A seller's deal whose only step is an act has no opening: a note or a check
// on it is refused in words, records nothing and leaves the deal usable
// (actionstate#4455).
func TestADealWithOnlyAnActRefusesANoteAndACheck(t *testing.T) {
	h, _ := adjudicatedDeal(t)
	h.seller.act(t)
	dealRun(t, returnReceived(t, h.dealID, "R1")...)
	steps := func() (n int) {
		require.NoError(t, openWritableDB(t).QueryRow(`SELECT COUNT(*) FROM deal_v1_events WHERE deal_id=?`, h.dealID).Scan(&n))
		return n
	}
	before := steps()
	const said = "this deal has no opening, only an act recorded on it, so it takes no note and no check. Nothing was recorded"
	for kind, in := range map[string]string{
		"intent":   `{"verbatim":"at least 50"}`,
		"message":  `{"from":"counterparty","text":"hi","channel":"chat"}`,
		"claim":    `{"text":"new","source_kind":"merchant","source":"the shop"}`,
		"change":   `{"source":"a page","terms":{"item":"lamp"}}`,
		"evidence": `{"about":"a","source":"s"}`,
	} {
		assert.Contains(t, v1Err(t, "note", "--deal", h.dealID, "--kind", kind, "--input", writeJSON(t, in)), said, kind)
	}
	assert.Contains(t, v1Err(t, "check", "--deal", h.dealID, "--input",
		writeJSON(t, `{"action":"pay","amount_minor":100,"terms":{"item":"lamp","currency":"USD"},"payment_ref_after_payment":true}`)), said)
	assert.Equal(t, before, steps())
	dealRun(t, returnReceived(t, h.dealID, "R2")...)
}

// A shop's folder is not sealed on such a deal either: whose shop it is, the
// opening says (actionstate#4455).
func TestADealWithOnlyAnActRefusesAShopSeal(t *testing.T) {
	newTestShop(t)
	h, _ := adjudicatedDeal(t)
	h.seller.act(t)
	dealRun(t, returnReceived(t, h.dealID, "R1")...)
	hold := shopOpened(t, storeA)
	dealRun(t, "shop", "fetch", "--hold", hold, "/product/lamp/")
	assert.Contains(t, v1Err(t, "shop", "seal", "--hold", hold, "--deal", h.dealID), "this deal has no opening")
}
