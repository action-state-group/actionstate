// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/evidencebook/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/evidencebook/internal/plugin/standardhistory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A holder of x-deal-v1 deals answers a standard_history/7 request with its
// own /7 card as of the newest checkpoint, the bytes `deal standard-history
// card --derivation standard_history/7` derives at that anchor, beside /6's
// card, which /7 leaves as it was (SH §16).
func TestRespondAnswersStandardHistory7OverV1Deals(t *testing.T) {
	h := bothAgreed(t)
	h.seller.act(t)
	clockAt(t, time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC))
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	clockAt(t, time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])

	seven := respondCard(t, requestFor(t, standardhistory.Derivation7, fullHistory, ""))
	six := respondCard(t, requestFor(t, standardhistory.Derivation6, fullHistory, ""))
	require.NotNil(t, seven.Envelope, "an envelope, not a refusal")
	require.NotNil(t, six.Envelope)
	require.NoError(t, seven.Envelope.Verify())
	assert.Equal(t, standardhistory.Derivation7, seven.Envelope.Derivation)
	assert.Equal(t, standardhistory.Derivation6, six.Envelope.Derivation)
	assert.NotEqual(t, seven.Envelope.Artifact, six.Envelope.Artifact, "each token its own card")

	withSession(t, func(s *dealSession) {
		want, err := s.standardHistoryV1(t.Context(), 0, standardhistory.Derivation7)
		require.NoError(t, err)
		assert.Equal(t, want.Card, seven.Envelope.Artifact, "the same card the holder derives itself at that anchor")
		require.Len(t, want.Deals, 1)
		assert.Empty(t, want.Deals[0].Disputes, "no dispute in this deal")
	})
}

// A real ruling and a challenge made in time, through the books and the
// request path: the seller (the holder) is ruled against, challenges within
// challenge_by, and its /7 card counts the dispute as against_provisional and
// the condition claim not lost; a card of a later anchor, past challenge_by,
// is final here because this holder has no witness, so the challenge's stamp
// resolves to no time and an untimed challenge never keeps a ruling
// provisional (nothing in x-deal-v1 decides a challenge, evidencebook#2441) (evidencebook#2189, SH §16.1).
func TestRespondCountsAChallengedRulingAsProvisional(t *testing.T) {
	h, adj := adjudicatedDeal(t)
	h.buyer.act(t)
	dispute := filepath.Join(t.TempDir(), "dispute.json")
	dealRun(t, "dispute", "--deal", h.dealID, "--row", "paid_as_agreed", "--out", dispute)
	buyerCopy := adjudicatorCopy(t, h.buyer, h.dealID)
	adj.act(t)
	rulingFile := filepath.Join(t.TempDir(), "ruling.json")
	ruled := dealRun(t, "ruling", "--deal", h.dealID, "--row", "paid_as_agreed", "--value", "met", "--against", "seller", "--offer", h.offerFile, "--final",
		"--dispute", dispute, "--copy", buyerCopy, "--out", rulingFile)
	digest := ruled["ruling"].(string)

	h.seller.act(t)
	grounds := filepath.Join(t.TempDir(), "grounds.txt")
	require.NoError(t, os.WriteFile(grounds, []byte("the parcel was delivered on time"), 0o600))
	dealRun(t, "receive", dispute)
	dealRun(t, "receive", rulingFile)
	dealRun(t, "dispute", "--deal", h.dealID, "--challenge", digest, "--grounds", grounds, "--out", filepath.Join(t.TempDir(), "challenge.json"))
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	clockAt(t, cli.Clock().Add(time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])

	withSession(t, func(s *dealSession) {
		card, err := s.standardHistoryV1(t.Context(), 0, standardhistory.Derivation7)
		require.NoError(t, err)
		require.Len(t, card.Deals, 1)
		require.Len(t, card.Deals[0].Disputes, 1)
		d := card.Deals[0].Disputes[0]
		assert.Equal(t, "received", d.Side, "the buyer raised it")
		assert.Equal(t, "against", d.Outcome)
		assert.Equal(t, "provisional", d.Finality, "inside challenge_by, and challenged")
	})

	// The challenge travelled through the books into the sealed status value:
	// the holder's latest fact carries one challenge on the ruling, with the
	// ruling's challenge_by (the ruling's time plus ChallengeWindow).
	withSession(t, func(s *dealSession) {
		got := challengesInLatestFacts(t, s)
		require.Len(t, got, 1, "one ruling in the deal")
		assert.NotEmpty(t, got[0].ChallengeBy)
		assert.Len(t, got[0].Challenges, 1)
	})

	reply := respondCard(t, requestFor(t, standardhistory.Derivation7, fullHistory, ""))
	require.NotNil(t, reply.Envelope, "an envelope, not a refusal")
	require.NoError(t, reply.Envelope.Verify())
	var card struct {
		Disputes struct {
			Received struct {
				ByOutcome map[string]int `json:"by_outcome"`
			} `json:"received"`
		} `json:"disputes"`
	}
	require.NoError(t, json.Unmarshal(reply.Envelope.Artifact, &card))
	assert.Equal(t, 1, card.Disputes.Received.ByOutcome["against_provisional"], "%v", card.Disputes.Received.ByOutcome)

	// A later card, past challenge_by: this holder has no witness, so the
	// challenge's stamp resolves to no time and is not read as made in time (SH §16.1,
	// Sherlock's rule: an untimed challenge never keeps a ruling provisional),
	// and the same ruling is final.
	clockAt(t, cli.Clock().Add(8*24*time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	withSession(t, func(s *dealSession) {
		got := challengesInLatestFacts(t, s)
		require.Len(t, got, 1)
		require.Len(t, got[0].Challenges, 1, "the challenge is still carried")
		assert.NotZero(t, got[0].Challenges[0].Stamp, "its time is a stamp no witness has resolved")
		later, err := s.standardHistoryV1(t.Context(), 0, standardhistory.Derivation7)
		require.NoError(t, err)
		require.Len(t, later.Deals[0].Disputes, 1)
		assert.Equal(t, "final", later.Deals[0].Disputes[0].Finality)
	})
}

// challengesInLatestFacts are the rulings, with their challenge data, of the
// status values in the newest anchor's handover.
func challengesInLatestFacts(t *testing.T, s *dealSession) []xdealv1.StatusRuling {
	t.Helper()
	cadence, err := s.requireMigrated(t.Context())
	require.NoError(t, err)
	anchor, err := cadence.StandardHistoryAnchor(t.Context(), 0)
	require.NoError(t, err)
	handover, err := cadence.Handover(t.Context(), anchor.Tick.N)
	require.NoError(t, err)
	_, p, err := s.cadenceOf(t.Context())
	require.NoError(t, err)
	witnesses, err := pinnedWitnessDirectory(p)
	require.NoError(t, err)
	key, err := cli.PrivateKey(p.Checkpoint.Signing)
	require.NoError(t, err)
	replay, err := evidencebook.VerifyHandover(handover, hex.EncodeToString(key.Public().(ed25519.PublicKey)), witnesses)
	require.NoError(t, err)
	var out []xdealv1.StatusRuling
	for _, l := range replay.Latest {
		if l.Fact.Kind != evidencebook.FactKindBook || l.Fact.Profile != xdealv1.Profile {
			continue
		}
		var v xdealv1.StatusValue
		require.NoError(t, cli.DecodeJSON(l.StatusOpening.Value, &v))
		require.Equal(t, xdealv1.StatusVersion, v.V)
		for _, r := range v.Rows {
			out = append(out, r.Input.Rulings...)
		}
	}
	return out
}
