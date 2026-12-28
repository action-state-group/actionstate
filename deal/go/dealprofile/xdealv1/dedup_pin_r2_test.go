// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"context"
	"encoding/hex"
	"testing"
	"time"

	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPinXDealV1CaseSealAndJCSHelpers(t *testing.T) {
	t.Run("jcsJSON canonicalizes RulingBody with integer remedy amount without float64 error", func(t *testing.T) {
		amt := int64(2500)
		body := RulingBody{
			Row:         "as_described",
			Value:       ValueNotMet,
			Against:     Some(RoleSeller),
			Final:       true,
			RulesDigest: hx('3'),
			Keys:        RulingKeys{Buyer: hx('1'), Seller: hx('2')},
			Read:        RulingRead{Buyer: Some(hx('a')), Seller: NullOf[string]()},
			Remedy:      &RulingRemedy{Kind: "refund", AmountMinor: &amt, Currency: "USD", Due: "2026-11-10T00:00:00Z"},
		}
		got, err := jcsJSON(body)
		require.NoError(t, err)
		assert.Contains(t, string(got), `"amount_minor":2500`)
		assert.Contains(t, string(got), `"row":"as_described"`)
	})

	t.Run("SealRuling and SealDecision chain Prev, handle idempotency, and enforce checks", func(t *testing.T) {
		ctx := context.Background()
		h, adjudicator, dispute, buyerCopy := caseFixture(t)
		c, err := CheckCase(dispute, []CaseCopy{buyerCopy}, adjudicator.key())
		require.NoError(t, err)
		at := time.Date(2026, 11, 3, 10, 0, 0, 0, time.UTC)

		// First record in case book (size == 0 -> Prev == nil), with integer Remedy amount
		// exercising bodyBytes/jcsJSON equality on retry.
		amt := int64(1999)
		body := c.RulingOf(ValueNotMet, Some(RoleSeller), &RulingRemedy{Kind: "refund", AmountMinor: &amt, Currency: "USD", Due: "2026-11-10T00:00:00Z"}, true, "")
		first, err := SealRuling(ctx, adjudicator.shelf, c, body, at)
		require.NoError(t, err)
		assert.False(t, first.Existing)
		assert.Equal(t, uint64(1), first.Seq)
		assert.Nil(t, first.Record.Block.Prev)

		// Idempotent re-seal returns Existing=true with identical digest.
		retry, err := SealRuling(ctx, adjudicator.shelf, c, body, at.Add(time.Minute))
		require.NoError(t, err)
		assert.True(t, retry.Existing)
		assert.Equal(t, first.Digest, retry.Digest)

		// Second record via sealCaseRecord (SealDecision) links Prev to first record's digest.
		log := "deal/" + hex.EncodeToString(seed("pin-challenge-log")[:16])
		h.seller.seal(log, readBack(t, mustOpen(t, h.buyer, caseBuyerLog), 1).Record)
		head, err := mustOpen(t, h.seller, log).Query(ctx, evidencebook.Filter{FromSeq: 1, ToSeq: mustOpen(t, h.seller, log).Size()})
		require.NoError(t, err)
		prev := RefTo(head[len(head)-1].Header.PayloadCommitments[0])
		ad, err := Digest(readBack(t, mustOpen(t, h.seller, log), 1).Record)
		require.NoError(t, err)
		agr := RefTo(ad)
		ref := RefTo(first.Digest)
		_, challengePair := h.seller.seal(log, Record{
			Block: Block{
				Profile: Profile, Canonicalization: Canonicalization, DealID: c.DealID,
				RecordType: TypeDispute, At: "2026-11-03T11:00:00Z", Seq: int64(len(head)) + 1,
				Prev: &prev, AgreementRef: &agr, Seen: NullOf[string](),
			},
			Body: &DisputeBody{Kind: KindChallenge, Ruling: &ref, GroundsCommitment: hx('9')},
		})

		dec, err := SealDecision(ctx, adjudicator.shelf, c, Decide{Challenge: challengePair, Outcome: OutcomeUpheld}, at.Add(2*time.Minute))
		require.NoError(t, err)
		assert.False(t, dec.Decision.Existing)
		assert.Equal(t, uint64(2), dec.Decision.Seq)
		require.NotNil(t, dec.Decision.Record.Block.Prev)
		assert.Equal(t, first.Digest, dec.Decision.Record.Block.Prev.Digest)

		decRetry, err := SealDecision(ctx, adjudicator.shelf, c, Decide{Challenge: challengePair, Outcome: OutcomeUpheld}, at.Add(3*time.Minute))
		require.NoError(t, err)
		assert.True(t, decRetry.Decision.Existing)
		assert.Equal(t, dec.Decision.Digest, decRetry.Decision.Digest)
	})
}
