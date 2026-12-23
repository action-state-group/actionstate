package deal

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The retail rules are a buyer's: a seller's deal is told so, not asked for
// the most they want to pay, whether or not the rules are approved, and
// nothing is sealed (evidencebook#2780).
func TestARetailAdmissionOfASellersDealSaysTheRulesAreForBuying(t *testing.T) {
	agreed := func(t *testing.T) *handshakeV1 { return agreedBoth(t, offerTo) }
	for _, c := range []struct {
		approved bool
		deal     func(*testing.T) *handshakeV1
	}{
		// The seller's side of a buyer's offer: before its opening, after it,
		// and once both sides agreed.
		{true, openedV1}, {false, openedV1}, {true, receivedOffer}, {false, receivedOffer}, {true, agreed}, {false, agreed},
	} {
		approved, h := c.approved, c.deal(t)
		if approved {
			keys := pinApprover(t)
			out, err := approveRetail(t, keys, "allow")
			require.NoError(t, err, out)
		}
		refusedWhole(t, "These shopping rules are for buying, so they can't decide your sale. This check changed nothing in it.", "admit", "--deal", h.dealID, "--pack", retailPackPath(t))
		assert.Empty(t, admissionEvents(t, h.dealID), "approved: %v", approved)
	}
}

// The sale refusal writes nothing: a step a stopped run left to append stays
// pending, as the sentence says (evidencebook#2780).
func TestARetailAdmissionOfASellersDealLeavesAPendingRecordPending(t *testing.T) {
	h := openedV1(t)
	withSession(t, func(s *dealSession) {
		events, err := s.v1Events(t.Context(), h.dealID)
		require.NoError(t, err)
		ev := dealEvent{Kind: "message", Message: &dealMessage{From: "counterparty", Channel: "web", Text: "It ships Monday."}}
		p, err := s.prepareV1(h.dealID, events, ev, false)
		require.NoError(t, err)
		_, err = s.db.ExecContext(t.Context(), `INSERT INTO deal_v1_events (deal_id, n, kind, local, record_digest, payload) VALUES (?, ?, ?, ?, ?, ?)`,
			h.dealID, p.se.Event.N, p.se.Event.Kind, string(p.local), p.se.Digest, p.payload)
		require.NoError(t, err)
	})
	refusedWhole(t, "These shopping rules are for buying, so they can't decide your sale. This check changed nothing in it.",
		"admit", "--deal", h.dealID, "--pack", retailPackPath(t))
	withSession(t, func(s *dealSession) {
		var n int
		require.NoError(t, s.db.QueryRowContext(t.Context(), `SELECT count(*) FROM deal_v1_events WHERE deal_id=? AND length(payload) > 0`, h.dealID).Scan(&n))
		assert.Equal(t, 1, n, "the record is still pending")
	})
}
