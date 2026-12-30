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

// readsAsPaying is how dealID's steps read where they are steps.
func readsAsPaying(t *testing.T, dealID string, steps []storedStep) (paying bool) {
	t.Helper()
	withSession(t, func(s *dealSession) {
		var err error
		paying, err = s.opensAsPaying(t.Context(), dealID, steps)
		require.NoError(t, err)
	})
	return paying
}

func stepsOf(t *testing.T, dealID string) (steps []storedStep) {
	t.Helper()
	withSession(t, func(s *dealSession) {
		var err error
		steps, err = s.storedSteps(t.Context(), dealID)
		require.NoError(t, err)
	})
	return steps
}

// A seller's first step is one of its acts: no other record of its book is
// read as one.
func TestOnlyAnActIsReadAsASellersFirstStep(t *testing.T) {
	h, _ := adjudicatedDeal(t)
	h.seller.act(t)
	dealRun(t, returnReceived(t, h.dealID, "R1")...)
	dealRun(t, "statement", "--deal", h.dealID, "--statement", "paid_as_agreed=not_met", "--out", filepath.Join(t.TempDir(), "s.json"))
	steps := stepsOf(t, h.dealID)
	assert.False(t, readsAsPaying(t, h.dealID, steps), "the act itself")

	var statement string
	withSession(t, func(s *dealSession) {
		d, err := s.v1DealOf(t.Context(), h.dealID)
		require.NoError(t, err)
		book, err := s.ownBookV1(t.Context(), d)
		require.NoError(t, err)
		last := book[len(book)-1]
		require.Equal(t, xdealv1.TypeStatement, last.Block.RecordType)
		statement, err = xdealv1.Digest(last)
		require.NoError(t, err)
	})
	assert.True(t, readsAsPaying(t, h.dealID, []storedStep{{n: 1, kind: "act", digest: statement}}), "a statement")
}

// A deal's role is read from its own book only.
func TestARoleIsReadFromTheDealsOwnBook(t *testing.T) {
	h := agreedBoth(t, offerTo)
	// A second deal between the same two sides.
	h.buyer.act(t)
	file := filepath.Join(t.TempDir(), "offer.json")
	res := dealRun(t, "offer", "--input", writeJSON(t, offerTo(h.seller.party.signer)), "--out", file)
	other, offer := res["deal_id"].(string), res["offer"].(string)
	h.seller.act(t)
	dealRun(t, "receive", file)
	sellers := filepath.Join(t.TempDir(), "a.json")
	dealRun(t, "agree", offer, "--admit", sealAdmit(t, "GO"), "--out", sellers)
	h.buyer.act(t)
	dealRun(t, "receive", sellers)
	buyers := filepath.Join(t.TempDir(), "b.json")
	dealRun(t, "agree", offer, "--admit", sealAdmit(t, "GO"), "--out", buyers)
	h.seller.act(t)
	dealRun(t, "receive", buyers)
	dealRun(t, returnReceived(t, other, "R1")...)

	// The other deal's sealed act, read for this one with its book.
	steps := stepsOf(t, other)
	execStore(t, `UPDATE deal_versions SET own_log_id=(SELECT own_log_id FROM deal_versions WHERE deal_id=?) WHERE deal_id=?`, other, h.dealID)
	assert.True(t, readsAsPaying(t, h.dealID, steps), "another deal's book says nothing of this deal's role")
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
