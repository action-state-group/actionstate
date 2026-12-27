// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// deal report says what was bought, in the offer author's words, on both
// sides of an order paid under either protocol's order id (actionstate#3724).
func TestAV1ReportSaysWhatWasAsked(t *testing.T) {
	for _, refType := range []string{"ucp.order_id", "acp.order_id"} {
		t.Run(refType, func(t *testing.T) {
			h := agreedBoth(t, func(key string) string {
				return strings.Replace(oneForum(key), `"owed_by": "buyer",`, `"owed_by": "buyer", "recomputed": true,`, 1)
			})
			raw, err := os.ReadFile(h.offerFile)
			require.NoError(t, err)
			sent, err := xdealv1.VerifySent(raw, nil)
			require.NoError(t, err)
			clockAt(t, time.Date(2026, 11, 1, 10, 20, 0, 0, time.UTC))
			h.buyer.act(t)
			withSession(t, func(s *dealSession) {
				settleLeg(t, s, h.dealID, &xdealv1.SettleBody{Leg: xdealv1.LegPayer,
					Statements: []xdealv1.StatementItem{{Row: "paid_as_agreed", Value: xdealv1.ValueMet}}, Check: refOf(strings.Repeat("1", 64))},
					map[string]any{"version": "0", "leg": "payer_observed", "sealer_role": "payer", "terms_ref": sent.CapsuleID,
						"amount":      map[string]any{"value": "6000", "assetCode": "USD", "assetScale": 2},
						"payment_ref": map[string]any{"type": refType, "value": "order-0001"}, "status": "settled", "observed_at": "2026-11-01T10:15:00Z"})
			})
			clockAt(t, time.Date(2026, 11, 4, 10, 20, 0, 0, time.UTC))
			require.Equal(t, "ticked", dealRun(t, "tick", "--now")["state"])

			got := dealRun(t, "report", "--deal", h.dealID)
			assert.Equal(t, "lamp", got["asked"])
			assert.Equal(t, "buyer", got["asked_by"], "the offer's author, not whoever reads the report")
			assert.NotContains(t, got["report"], "asked", "beside the report, never in it")

			judge := dealRun(t, "report", "--deal", h.dealID, "--share", "adjudicator", "--to", "judge", "--bundle", filepath.Join(t.TempDir(), "judge.json"))
			assert.NotContains(t, judge, "asked")
			assert.NotContains(t, judge, "asked_by")
		})
	}
}

// An offer that names no item: asked is there and empty, with no asked_by.
func TestAV1ReportOfAnOfferWithNoItemAsksNothing(t *testing.T) {
	dealID := noLayerAgreedWith(t, func(offer string) string {
		return strings.Replace(offer, `"item": "lamp", `, "", 1)
	})
	require.Equal(t, "ticked", dealRun(t, "tick", "--now")["state"])
	got := dealRun(t, "report", "--deal", dealID)
	assert.Equal(t, "", got["asked"])
	assert.NotContains(t, got, "asked_by")
}

// After a counter-offer the report says the item and author of the offer the
// agreement cites, on both sides, not those of the deal's first offer.
func TestAV1ReportAsksWhatTheAgreedCounterOfferSays(t *testing.T) {
	seller, buyer := newV1Side(t), newV1Side(t)
	buyer.act(t)
	first := filepath.Join(t.TempDir(), "first.json")
	offered := dealRun(t, "offer", "--input", writeJSON(t, offerTo(seller.party.signer)), "--out", first)
	seller.act(t)
	dealRun(t, "receive", first)
	counter := strings.NewReplacer(`"role": "buyer"`, `"role": "seller"`, `"item": "lamp"`, `"item": "desk lamp"`).Replace(offerTo(buyer.party.signer))
	second := filepath.Join(t.TempDir(), "counter.json")
	countered := dealRun(t, "offer", "--input", writeJSON(t, counter), "--counter-to", offered["offer"].(string), "--out", second)
	buyer.act(t)
	dealRun(t, "receive", second)
	agreement := filepath.Join(t.TempDir(), "agreement.json")
	agreed := dealRun(t, "agree", countered["offer"].(string), "--admit", sealAdmit(t, "GO"), "--out", agreement)
	buyerDeal := agreed["deal_id"].(string)
	seller.act(t)
	dealRun(t, "receive", agreement)
	mine := filepath.Join(t.TempDir(), "mine.json")
	sellerAgreed := dealRun(t, "agree", countered["offer"].(string), "--admit", sealAdmit(t, "GO"), "--out", mine)
	sellerDeal := sellerAgreed["deal_id"].(string)
	require.Equal(t, "ticked", dealRun(t, "tick", "--now")["state"])
	for name, side := range map[string]struct {
		act  func()
		deal string
	}{"seller": {func() { seller.act(t) }, sellerDeal}, "buyer": {func() { buyer.act(t) }, buyerDeal}} {
		side.act()
		require.Equal(t, "ticked", dealRun(t, "tick", "--now")["state"], name)
		got := dealRun(t, "report", "--deal", side.deal)
		assert.Equal(t, "desk lamp", got["asked"], name)
		assert.Equal(t, "seller", got["asked_by"], name)
	}
}
