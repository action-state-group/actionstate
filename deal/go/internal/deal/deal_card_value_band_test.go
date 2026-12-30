// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/actionstate/internal/plugin/standardhistory"
)

// unitBandStatus states a book's value_band as the programs before
// actionstate#4384 did for two units at $800: the class of one unit's price.
type unitBandStatus struct{ *xdealv1.StatusProvider }

func (u unitBandStatus) BookValues(ctx context.Context, in evidencebook.StatusInput) (string, evidencebook.LinkValue, json.RawMessage, bool, error) {
	id, link, value, ok, err := u.StatusProvider.BookValues(ctx, in)
	value = bytes.Replace(value, []byte(`"value_band":{"currency":"USD","decade":3}`), []byte(`"value_band":{"currency":"USD","decade":2}`), 1)
	return id, link, value, ok, err
}

// bandCardAmount is the one deal's amount on the /6 card of the acting side.
func bandCardAmount(t *testing.T) (amount string) {
	t.Helper()
	withSession(t, func(s *dealSession) {
		got, err := s.standardHistoryV1(t.Context(), 0, standardhistory.Derivation6)
		require.NoError(t, err)
		require.Len(t, got.Deals, 1)
		amount = got.Deals[0].Amount.Value
	})
	return amount
}

// statusFactCurrent says whether the last status fact of the acting side's
// book is the status computed now.
func statusFactCurrent(t *testing.T, dealID string) (current bool) {
	t.Helper()
	withSession(t, func(s *dealSession) {
		d, err := s.v1DealOf(t.Context(), dealID)
		require.NoError(t, err)
		require.NotNil(t, d)
		snap, err := (&xdealv1.StatusProvider{Shelf: s.shelf, OfferPair: s.sentOfferPair}).ReportSnapshot(t.Context(), d.OwnLogID,
			xdealv1.ReportCopy{Audience: dealprofile.AudienceAdjudicator, Full: true, Referee: "r", Nonce: strings.Repeat("0", 64),
				AsOf: time.Date(2026, 11, 5, 0, 0, 0, 0, time.UTC).Format(time.RFC3339)})
		require.NoError(t, err)
		require.NotNil(t, snap.Report.StatusFact)
		current = snap.Report.StatusFact.Current
	})
	return current
}

// Two units at $800 are a $1,000 to $9,999 deal on both cards. A fact an
// earlier program wrote with the unit price's class is not current until the
// next stamp states it again, and a card served before that still verifies
// (actionstate#4384).
func TestAStampCorrectsAnEarlierSizeClass(t *testing.T) {
	old := cadenceStatus
	cadenceStatus = func(p *xdealv1.StatusProvider) evidencebook.BookStatusProvider { return unitBandStatus{p} } //nolint:antislop // the seam built for a test (deal_shelf.go): a tick is a command of its own
	t.Cleanup(func() { cadenceStatus = old })                                                                    //nolint:antislop // as above

	h := newHandshakeV1With(t, func(key string) string {
		return strings.NewReplacer(`"currency": "USD"}`+",\n  \"pack_digest", `"currency": "USD", "price_minor": 80000, "quantity": 2},`+"\n  \"pack_digest",
			`"amount_minor": 6000`, `"amount_minor": 160000`).Replace(offerTo(key))
	})
	h.buyer.act(t)
	dealRun(t, "receive", h.sellerAgree)
	buyerAgree := filepath.Join(t.TempDir(), "buyer-agreement.json")
	dealRun(t, "agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", buyerAgree)
	h.seller.act(t)
	dealRun(t, "receive", buyerAgree)
	served := cardServedBy(t, h, "standard_history/7")
	answer, err := os.ReadFile(served.answer)
	require.NoError(t, err)
	anchor, err := os.ReadFile(served.anchor)
	require.NoError(t, err)
	holder := holderOf(t, h.sellerAgree, served.signer)
	trusted := [][2]string{{served.endpoint, hex.EncodeToString(served.witnessKey.Public().(ed25519.PublicKey))}}
	read := func() servedCard {
		card, err := readBuyerCard(answer, anchor, holder, trusted, *served.now)
		require.NoError(t, err)
		return card
	}
	before := read()
	require.Equal(t, servedCardVerified, before.State, before.Reason)
	assert.Equal(t, "100", bandCardAmount(t), "the earlier program's class")

	cadenceStatus = old //nolint:antislop // as above
	assert.False(t, statusFactCurrent(t, h.dealID), "the fact states the earlier class")
	assert.Equal(t, "100", bandCardAmount(t), "a card bands the stored fact")
	*served.now = served.now.Add(time.Hour)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	assert.True(t, statusFactCurrent(t, h.dealID), "one stamp states the deal's class")
	assert.Equal(t, "1000", bandCardAmount(t))
	assert.Equal(t, before, read(), "the card served before reads as it did")

	h.buyer.act(t)
	dealRun(t, "standard-history", "declare", "--holder-kind", "person")
	*served.now = served.now.Add(time.Hour)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	assert.Equal(t, "1000", bandCardAmount(t), "the buyer's card")
}
