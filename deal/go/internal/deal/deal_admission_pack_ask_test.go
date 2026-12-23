package deal

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/deal/go/standardhistory"
	"github.com/action-state-group/actionstate/engine/go/admission"
	"github.com/action-state-group/agent-action-capsule/go/evidencerequest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The shared admission packs ask for a History card a shelf answers by itself,
// and the card rows read the card it serves (actionstate#2734). This is the
// packs' own admission path (capsule-engine's evaluation), not the retail
// rules of `deal admit`.
func TestAShelfAnswersTheSharedAdmissionPacksAsk(t *testing.T) {
	for _, name := range []string{"admission-baseline", "admission-muse-buyer"} {
		t.Run(name, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "packs", name, "compiled", "pack-definition.json"))
			require.NoError(t, err)
			pack, err := admission.Load(raw)
			require.NoError(t, err)

			asked := map[string]bool{}
			for _, row := range pack.Rows {
				if row.Source == admission.SourceCard && row.Ask != "" {
					asked[row.Ask] = true
				}
			}
			require.Len(t, asked, 1, "one card answers every card row that asks")
			var derivation string
			for d := range asked {
				derivation = d
			}

			// servedShopCard requires the shelf's outcome to be the card
			// itself: neither held for the person nor refused.
			served := servedShopCard(t, derivation)
			answer, err := os.ReadFile(served.answer)
			require.NoError(t, err)
			reply, err := evidencerequest.ParseReply(evidencerequest.Message{Octets: answer, MediaType: evidencerequest.MediaTypeJSON})
			require.NoError(t, err)
			require.NotNil(t, reply.Envelope)
			require.NoError(t, reply.Envelope.Verify())
			require.Equal(t, derivation, reply.Envelope.Derivation)

			counts := cardCounts[derivation]
			require.NotNil(t, counts, "the card check reads %s", derivation)
			bands, disputes, err := counts(reply.Envelope.Artifact)
			require.NoError(t, err)
			// The fixture's deal has no price, so the card's bands are present
			// and empty: read, with no track record to earn.
			require.NotNil(t, bands)

			anchor, err := os.ReadFile(served.anchor)
			require.NoError(t, err)
			trusted := [][2]string{{served.endpoint, hex.EncodeToString(served.witnessKey[32:])}}
			witness, witnessed, why := cardWitnessedAt(reply.Envelope.Anchor.Digest, anchor, trusted)
			require.Empty(t, why)

			// A deal in the pack's top tier, so that every card row runs.
			decision := admission.Evaluate(pack, admission.Inputs{
				Now: *served.now, Amount: "500", Currency: "USD",
				Card: admission.Card{State: admission.CardVerified, LatestCheckpointAt: witnessed,
					Witness: witness, Bands: bands, Disputes: disputes},
			})
			results := map[string]admission.RowResult{}
			for _, row := range decision.Rows {
				results[row.Row] = row
			}
			cardRows := 0
			for _, row := range pack.Rows {
				if !strings.HasPrefix(row.Check, "card.") {
					continue
				}
				cardRows++
				require.Contains(t, results, row.ID)
				assert.NotEqual(t, admission.NotRead, results[row.ID].Result, "%s reads the served card", row.ID)
			}
			assert.Equal(t, 8, cardRows)
			for _, id := range []string{"card-verified", "card-fresh", "disputes-against"} {
				assert.Equal(t, admission.Pass, results[id].Result, id)
			}
			assert.Equal(t, admission.Fail, results["band-history"].Result, "no decided priced deal")
		})
	}
}

// The revision the packs asked before 1.3.0 is not answered by itself.
func TestAShelfHoldsAStandardHistory3Ask(t *testing.T) {
	h := bothAgreed(t)
	h.seller.act(t)
	now := clockAt(t, time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC))
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	*now = now.Add(time.Hour)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])

	out := filepath.Join(t.TempDir(), "answer.json")
	res := dealRun(t, "respond", "--request", requestFor(t, standardhistory.Derivation3, fullHistory, ""), "--requester", "a buyer", "--output", out)
	assert.Equal(t, dealOutcomeHeld, res["outcome"], "%v", res)
}
