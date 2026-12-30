package xdealv1

import (
	"encoding/hex"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
)

// The first agreement received and the one the holder's own records name must
// both name the holder; where either does not, nothing of the other side's
// counts and no half is carried.
func TestTheReceivedAndTheNamedAgreementMustBothNameTheHolder(t *testing.T) {
	another := newParty(t, "another").key()
	for name, tc := range map[string]struct {
		firstWrong, secondWrong, namesSecond, refused bool
	}{
		"wrong first, records name the right one": {firstWrong: true, namesSecond: true, refused: true},
		"right first, records name the wrong one": {secondWrong: true, namesSecond: true, refused: true},
		"right first, records name a right later": {namesSecond: true},
		"right first, wrong later, none named":    {secondWrong: true},
	} {
		t.Run(name, func(t *testing.T) {
			key := func(h *handshake, wrong bool) string {
				if wrong {
					return another
				}
				return h.buyer.key()
			}
			h := newHandshake(t, func(a *AgreeBody) {
				if tc.firstWrong {
					a.CounterpartyKey = Some(another)
				}
			})
			second := h.agreement
			ab, ok := asAgree(second.Body)
			require.True(t, ok)
			ab.CounterpartyKey = Some(key(h, tc.secondWrong))
			second.Body = &ab
			log := "deal/" + hex.EncodeToString(seed("second seller log")[:16])
			id, pair := h.seller.seal(log, second)

			od, err := Digest(h.offer)
			require.NoError(t, err)
			mine := fxAgreement(&Ref{Type: RecordRef, DigestAlg: DigestAlg, Digest: od}, ref('e'), ref('f'), SideOfferer, RoleBuyer, h.seller.key())
			mine.CheckpointKey, mine.ShelfLogID = h.buyer.checkpointKey(), testCadenceLog
			b := journalBlock(TypeAgree, "2026-11-01T10:00:00Z", true)
			b.Seq, b.Seen = 1, Some(h.agreementID)
			if tc.namesSecond {
				b.Seen = Some(id)
			}
			own := Record{Block: b, Body: mine}
			require.NoError(t, Check(own))

			h.buyer.recUseStatus(nil)
			h.buyer.receive(h.agreementPair, &h.proof)
			h.buyer.tick() // received later: two receipts never share a time
			proof := h.seller.stamp(id)
			h.buyer.receiveRaw(pair, &proof) //nolint:errcheck // kept
			h.buyer.sendOffer(h.offer)
			const ownLog = "deal/b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0"
			h.buyer.seal(ownLog, own)
			_, err = h.buyer.recStampTick()
			require.NoError(t, err)

			r, book, err := h.buyer.status.ReportWithBook(t.Context(), ownLog, copyAt("2026-11-01T11:00:00Z", dealprofile.AudienceKeep))
			require.NoError(t, err)
			assert.Equal(t, tc.refused, r.RestsOn.CounterpartyRefused == RefusedNamesAnother, r.RestsOn.CounterpartyRefused)
			assert.Equal(t, !tc.refused, r.RestsOn.Counterparty != nil, "their book is taken")
			assert.Equal(t, !tc.refused, r.Start.State == StateStarted, "started: %s", r.Start.State)
			half, err := HeldCounterpartyHalfSeen(t.Context(), h.buyer.shelf, book.Agreement, []string{*b.Seen.V})
			require.NoError(t, err)
			assert.Equal(t, !tc.refused, half != nil, "the half")
			why, err := CounterpartyRefusal(t.Context(), h.buyer.shelf, h.offer.Block.DealID, h.seller.key(), h.buyer.key())
			require.NoError(t, err)
			assert.Equal(t, tc.refused, why != "", why)
		})
	}
}
