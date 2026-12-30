package deal

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// returnReceived has the side in hand record the receipt of a return.
func returnReceived(t *testing.T, dealID, tracking string) []string {
	t.Helper()
	return []string{"perform", "--deal", dealID, "--act", "return_received_unused", "--observed", "carrier_scan",
		"--carrier", "Post", "--tracking", tracking, "--confirm", "--out", filepath.Join(t.TempDir(), "act.json")}
}

// A seller's own second recorded act is read as its own.
func TestASellerRecordsASecondAct(t *testing.T) {
	h, _ := adjudicatedDeal(t)
	h.seller.act(t)
	dealRun(t, returnReceived(t, h.dealID, "R1")...)
	dealRun(t, returnReceived(t, h.dealID, "R2")...)
	dealRun(t, "statement", "--deal", h.dealID, "--statement", "paid_as_agreed=not_met", "--out", filepath.Join(t.TempDir(), "s.json"))
	dealRun(t, "dispute", "--deal", h.dealID, "--row", "paid_as_agreed", "--out", filepath.Join(t.TempDir(), "d.json"))
	dealRun(t, returnReceived(t, h.dealID, "R3")...)
}

// A seller's two acts, a return and a payment received, are read as its own in
// either order.
func TestASellersTwoActsInEitherOrder(t *testing.T) {
	for name, receiptFirst := range map[string]bool{"a return then a receipt": false, "a receipt then a return": true} {
		t.Run(name, func(t *testing.T) {
			h, check := buyerChecked(t, v1LnHash)
			dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
			dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", filepath.Join(t.TempDir(), "paid.json"))
			h.seller.act(t)
			acts := [][]string{returnReceived(t, h.dealID, "R1"), {"settle", "--deal", h.dealID, "--payment-ref-type", "ln.payment_hash",
				"--payment-ref", v1LnHash, "--received", "4500", "--receive-fee", "0", "--status", "settled", "--out", filepath.Join(t.TempDir(), "received.json")}}
			if receiptFirst {
				slices.Reverse(acts)
			}
			for _, args := range acts {
				dealRun(t, args...)
			}
			dealRun(t, returnReceived(t, h.dealID, "R2")...)
		})
	}
}

// A seller's deal whose steps differ from what was sealed reads as before.
func TestASellersStepsAreHeldToTheirRecords(t *testing.T) {
	for name, change := range map[string]string{
		"another number":     `UPDATE deal_v1_events SET local=replace(local,'"n":1,','"n":7,') WHERE deal_id=? AND n=1`,
		"the first not held": `DELETE FROM deal_v1_events WHERE deal_id=? AND n=1`,
		"another kind":       `UPDATE deal_v1_events SET kind='open' WHERE deal_id=? AND n=1`,
	} {
		t.Run(name, func(t *testing.T) {
			h, _ := adjudicatedDeal(t)
			h.seller.act(t)
			dealRun(t, returnReceived(t, h.dealID, "R1")...)
			dealRun(t, returnReceived(t, h.dealID, "R2")...)
			execStore(t, change, h.dealID)
			assert.Contains(t, v1Err(t, returnReceived(t, h.dealID, "R3")...), "no longer match")
		})
	}
}

// A seller's deal that noted its opening and intent keeps them.
func TestASellersOpeningOfAnotherKindReadsAsBefore(t *testing.T) {
	h := agreedBoth(t, offerTo)
	h.seller.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1Intent), "--opening", writeJSON(t, v1Opening))
	execStore(t, `UPDATE deal_v1_events SET local=replace(local,'"kind":"open"','"kind":"act"'), kind='act' WHERE deal_id=? AND n=1`, h.dealID)
	withSession(t, func(s *dealSession) {
		_, _, err := s.verifyRead(t.Context(), h.dealID)
		require.Error(t, err)
		assert.Contains(t, cli.SafeError(err), "no longer match")
	})
}

// A deal's role is read from its own book only.
func TestARoleIsReadFromTheDealsOwnBook(t *testing.T) {
	h, _ := checkedStore(t)
	// A second deal in the same store, where this side sells.
	file := filepath.Join(t.TempDir(), "offer.json")
	h.seller.act(t)
	res := dealRun(t, "offer", "--input", writeJSON(t, offerTo(h.buyer.party.signer)), "--out", file)
	other, offer := res["deal_id"].(string), res["offer"].(string)
	h.buyer.act(t)
	dealRun(t, "receive", file)
	dealRun(t, "agree", offer, "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(t.TempDir(), "a.json"))

	// A step naming the other book's record, read for this deal.
	var steps []storedStep
	withSession(t, func(s *dealSession) {
		d, err := s.v1DealOf(t.Context(), other)
		require.NoError(t, err)
		require.Equal(t, xdealv1.RoleSeller, d.Role)
		steps = []storedStep{{n: 1, kind: "act", digest: d.OwnAgreementDigest}}
	})
	execStore(t, `UPDATE deal_versions SET own_log_id=(SELECT own_log_id FROM deal_versions WHERE deal_id=?) WHERE deal_id=?`, other, h.dealID)
	withSession(t, func(s *dealSession) {
		paying, err := s.opensAsPaying(t.Context(), h.dealID, steps)
		require.NoError(t, err)
		assert.True(t, paying, "another deal's book says nothing of this deal's role")
	})
}

// A buyer's deal keeps its opening and its intent, whatever role its row
// names.
func TestABuyersDealKeepsItsOpeningAndIntent(t *testing.T) {
	for name, changes := range map[string][]string{
		"intent of another kind": {`UPDATE deal_v1_events SET local=replace(local,'"kind":"intent"','"kind":"act"'), kind='act' WHERE deal_id=? AND n=2`},
		"no opening":             {`DELETE FROM deal_v1_events WHERE deal_id=? AND n=1`},
		"no intent":              {`DELETE FROM deal_v1_events WHERE deal_id=? AND n=2`},
		"neither, with another role": {
			`DELETE FROM deal_v1_events WHERE deal_id=? AND n<=2`,
			`UPDATE deal_v1 SET role='seller' WHERE deal_id=?`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			h, check := checkedStore(t)
			for _, change := range changes {
				execStore(t, change, h.dealID)
			}
			assert.Contains(t, v1Err(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash"), "no longer match")
		})
	}
}
