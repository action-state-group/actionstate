package deal

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
)

// namesHandshake is a deal agreed by both as far as each may: the offerer's
// agreement, sealed after the acceptor's, names `named` as the other side
// when that is set.
type namesHandshake struct {
	dir               string
	offerer, acceptor v1Side
	dealID, offer     string
}

func namesParties(t *testing.T) namesHandshake {
	t.Helper()
	dir := dealFixture(t)
	dealRun(t, "set-version", "x-deal-v1", "--migrate")
	h := namesHandshake{dir: dir, offerer: v1Side{party: thisDealParty(t)}}
	h.acceptor = newV1Side(t)
	return h
}

func namesAgreed(t *testing.T, offererRole string, names bool) namesHandshake {
	t.Helper()
	h := namesParties(t)
	h.agree(t, offererRole, names)
	return h
}

// agree makes a new offer between the two and takes it as far as each may.
func (h *namesHandshake) agree(t *testing.T, offererRole string, names bool) {
	t.Helper()
	stranger := strings.Repeat("5a", 32)
	tmp := t.TempDir()
	offerFile, theirs, ours := filepath.Join(tmp, "offer.json"), filepath.Join(tmp, "acceptor.json"), filepath.Join(tmp, "offerer.json")

	h.offerer.act(t)
	in := strings.Replace(offerTo(h.acceptor.party.signer), `"role": "buyer"`, `"role": "`+offererRole+`"`, 1)
	res := dealRun(t, "offer", "--input", writeJSON(t, in), "--out", offerFile)
	h.dealID, h.offer = res["deal_id"].(string), res["offer"].(string)
	h.acceptor.act(t)
	dealRun(t, "receive", offerFile)
	dealRun(t, "agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", theirs)
	h.offerer.act(t)
	dealRun(t, "receive", theirs)
	if !names {
		// The offerer's agreement takes the other side's key from its store.
		db, err := sql.Open("sqlite", filepath.Join(h.dir, "deal.db"))
		require.NoError(t, err)
		_, err = db.Exec(`UPDATE deal_v1 SET counterparty_key=? WHERE deal_id=?`, stranger, h.dealID)
		require.NoError(t, err)
		require.NoError(t, db.Close())
		h.offerer.act(t)
	}
	dealRun(t, "agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", ours)
	h.acceptor.act(t)
	dealRun(t, "receive", ours)
}

// payCheck is the buyer's pay check, after its intent and commit check.
func (h *namesHandshake) payCheck(t *testing.T) []string {
	t.Helper()
	h.acceptor.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"commit","terms":{"item":"lamp","price_minor":4500,"currency":"USD"}}`))
	return []string{"check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+strings.Repeat("ab", 32)+`"`))}
}

// The buyer pays only on a shop's agreement that names the buyer, and a new
// offer from the same shop then works.
func TestThePaymentNeedsAShopAgreementThatNamesTheBuyer(t *testing.T) {
	h := namesAgreed(t, "seller", false)
	assert.Contains(t, v1Err(t, h.payCheck(t)...),
		"The shop's agreement names another buyer, so it doesn't count. Ask the shop for a new offer and start again. I haven't paid.")

	wrong := h.dealID
	h.agree(t, "seller", true)
	require.NotEqual(t, wrong, h.dealID)
	check := dealRun(t, h.payCheck(t)...)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check["check_id"].(string), "--sent", "--payment-ref-type", "ln.payment_hash")
}

// The seller's first delivery waits the same way on the buyer's agreement.
func TestTheFirstDeliveryNeedsABuyerAgreementThatNamesTheSeller(t *testing.T) {
	for _, names := range []bool{true, false} {
		t.Run(fmt.Sprint("names the seller ", names), func(t *testing.T) {
			h := namesAgreed(t, "buyer", names)
			ctx := context.WithValue(t.Context(), v1ReceiveKey{}, true)
			s, err := openDealSession(ctx, dealProfile(t))
			require.NoError(t, err)
			defer func() { require.NoError(t, s.close()) }()
			g, err := s.gateFirstAct(ctx, h.dealID, performAct(h.dealID), "")
			require.NoError(t, err)
			assert.Equal(t, names, g.Allowed, "%+v", g)
			if !names {
				assert.Equal(t, xdealv1.RefusedNamesAnother, g.Reason)
				assert.Equal(t, "The buyer's agreement names another seller, so it doesn't count. Ask the buyer for a new offer and start again.", g.Refusal(h.dealID))
				got, err := json.Marshal(g)
				require.NoError(t, err)
				assert.JSONEq(t, `{"gated":true,"allowed":false,"reason":"names_another"}`, string(got))
			}
		})
	}
}

// A buyer holding only their offer pays nothing on a seller's agreement that
// names another buyer: the gate and `settle` refuse without an agreement of
// the buyer's own.
func TestNoPaymentOnAnOfferAndAnAgreementThatNamesAnotherBuyer(t *testing.T) {
	dealFixture(t)
	dealRun(t, "set-version", "x-deal-v1", "--migrate")
	buyer := v1Side{party: thisDealParty(t)}
	sellerDir := dealFixture(t)
	dealRun(t, "set-version", "x-deal-v1", "--migrate")
	seller := v1Side{party: thisDealParty(t)}
	tmp := t.TempDir()
	offerFile, theirs := filepath.Join(tmp, "offer.json"), filepath.Join(tmp, "seller.json")

	buyer.act(t)
	res := dealRun(t, "offer", "--input", writeJSON(t, offerTo(seller.party.signer)), "--out", offerFile)
	dealID, offer := res["deal_id"].(string), res["offer"].(string)
	seller.act(t)
	dealRun(t, "receive", offerFile)
	db, err := sql.Open("sqlite", filepath.Join(sellerDir, "deal.db"))
	require.NoError(t, err)
	_, err = db.Exec(`UPDATE deal_v1 SET counterparty_key=? WHERE deal_id=?`, strings.Repeat("5a", 32), dealID)
	require.NoError(t, err)
	require.NoError(t, db.Close())
	seller.act(t)
	dealRun(t, "agree", offer, "--admit", sealAdmit(t, "GO"), "--out", theirs)

	buyer.act(t)
	dealRun(t, "receive", theirs)
	ctx := context.WithValue(t.Context(), v1ReceiveKey{}, true)
	s, err := openDealSession(ctx, dealProfile(t))
	require.NoError(t, err)
	_, err = s.gateFirstAct(ctx, dealID, performAct(dealID), "")
	require.NoError(t, s.close())
	require.ErrorContains(t, err, "has no agreement of yours yet")
	msg := v1Err(t, "settle", "--deal", dealID, "--check", strings.Repeat("ab", 32), "--sent", "--payment-ref-type", "ln.payment_hash")
	assert.Contains(t, msg, "has no agreement of yours yet")
}
