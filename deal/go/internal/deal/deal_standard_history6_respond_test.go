package deal

import (
	"testing"
	"time"

	"github.com/action-state-group/evidencebook/internal/plugin/standardhistory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A holder of x-deal-v1 deals answers a standard_history/6 request with its own
// /6 card as of the newest checkpoint: the bytes `deal standard-history card
// --derivation standard_history/6` derives at that anchor.
func TestRespondAnswersStandardHistory6OverV1Deals(t *testing.T) {
	h := bothAgreed(t)
	h.seller.act(t)
	clockAt(t, time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC))
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	clockAt(t, time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])

	reply := respondCard(t, requestFor(t, standardhistory.Derivation6, fullHistory, ""))
	require.NotNil(t, reply.Envelope, "an envelope, not a refusal")
	require.NoError(t, reply.Envelope.Verify())
	assert.Equal(t, standardhistory.Derivation6, reply.Envelope.Derivation)

	withSession(t, func(s *dealSession) {
		want, err := s.standardHistoryV1(t.Context(), 0, standardhistory.Derivation6)
		require.NoError(t, err)
		assert.Equal(t, want.Card, reply.Envelope.Artifact, "the same card the holder derives itself at that anchor")
		assert.Equal(t, want.AsOf.Anchor, reply.Envelope.Anchor.Digest)
		require.Len(t, want.Deals, 1)
	})
}

// /5 and /6 cards are kept apart: one anchor keeps one card per token, a pin
// is answered with the card of the token it names, and a newer anchor's first
// /6 answer replaces only /6's older card.
func TestRespondKeepsOneCardPerToken(t *testing.T) {
	h := bothAgreed(t)
	h.seller.act(t)
	now := clockAt(t, time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC))
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	*now = now.Add(time.Hour)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])

	five := respondCard(t, requestFor(t, standardhistory.Derivation5, fullHistory, ""))
	six := respondCard(t, requestFor(t, standardhistory.Derivation6, fullHistory, ""))
	require.NotNil(t, five.Envelope)
	require.NotNil(t, six.Envelope)
	require.Equal(t, five.Envelope.Anchor.Digest, six.Envelope.Anchor.Digest, "one anchor")
	assert.NotEqual(t, five.Envelope.Artifact, six.Envelope.Artifact, "each token its own card")

	anchor := five.Envelope.Anchor.Digest
	pinned5 := respondCard(t, requestFor(t, standardhistory.Derivation5, fullHistory, anchor))
	pinned6 := respondCard(t, requestFor(t, standardhistory.Derivation6, fullHistory, anchor))
	require.NotNil(t, pinned5.Envelope)
	require.NotNil(t, pinned6.Envelope)
	assert.Equal(t, five.Envelope.Artifact, pinned5.Envelope.Artifact, "the /5 pin gets the kept /5 card")
	assert.Equal(t, six.Envelope.Artifact, pinned6.Envelope.Artifact, "the /6 pin gets the kept /6 card")

	rows := func() map[string]int {
		out := map[string]int{}
		withSession(t, func(s *dealSession) {
			r, err := s.db.QueryContext(t.Context(), `SELECT derivation, COUNT(*) FROM deal_v1_cards GROUP BY derivation`)
			require.NoError(t, err)
			defer func() { require.NoError(t, r.Close()) }()
			for r.Next() {
				var d string
				var n int
				require.NoError(t, r.Scan(&d, &n))
				out[d] = n
			}
			require.NoError(t, r.Err())
		})
		return out
	}
	assert.Equal(t, map[string]int{standardhistory.Derivation5: 1, standardhistory.Derivation6: 1}, rows())

	*now = now.Add(time.Hour)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	newer := respondCard(t, requestFor(t, standardhistory.Derivation6, fullHistory, ""))
	require.NotNil(t, newer.Envelope)
	require.NotEqual(t, anchor, newer.Envelope.Anchor.Digest)
	assert.Equal(t, map[string]int{standardhistory.Derivation5: 1, standardhistory.Derivation6: 1}, rows(), "the newer /6 card replaced /6's only")
	withSession(t, func(s *dealSession) {
		var kept5 string
		require.NoError(t, s.db.QueryRowContext(t.Context(), `SELECT anchor FROM deal_v1_cards WHERE derivation = ?`, standardhistory.Derivation5).Scan(&kept5))
		assert.Equal(t, anchor, kept5, "/5's card is still the older anchor's until a /5 request is answered")
	})
}
