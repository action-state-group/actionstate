// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPinInternalDealR2Duplicates(t *testing.T) {
	t.Run("disputeOf handles pointer, value, nil, and wrong body", func(t *testing.T) {
		db := xdealv1.DisputeBody{Kind: xdealv1.KindChallenge}
		pb := xdealv1.ProposeBody{Role: xdealv1.RoleBuyer}

		got, ok := disputeOf(xdealv1.Record{Body: &db})
		require.True(t, ok)
		assert.Equal(t, xdealv1.KindChallenge, got.Kind)

		got, ok = disputeOf(xdealv1.Record{Body: db})
		require.True(t, ok)
		assert.Equal(t, xdealv1.KindChallenge, got.Kind)

		got, ok = disputeOf(xdealv1.Record{Body: nil})
		assert.False(t, ok)
		assert.Nil(t, got)

		got, ok = disputeOf(xdealv1.Record{Body: &pb})
		assert.False(t, ok)
		assert.Nil(t, got)
	})

	t.Run("v1Acts returns nil when empty or unmatched and filters perform/settle in order", func(t *testing.T) {
		assert.Nil(t, v1Acts(nil))
		assert.Nil(t, v1Acts([]xdealv1.Record{}))
		assert.Nil(t, v1Acts([]xdealv1.Record{
			{Block: xdealv1.Block{RecordType: xdealv1.TypePropose, Seq: 1}},
			{Block: xdealv1.Block{RecordType: xdealv1.TypeAgree, Seq: 2}},
		}))

		book := []xdealv1.Record{
			{Block: xdealv1.Block{RecordType: xdealv1.TypeAgree, Seq: 1}},
			{Block: xdealv1.Block{RecordType: xdealv1.TypePerform, Seq: 2}},
			{Block: xdealv1.Block{RecordType: xdealv1.TypeDispute, Seq: 3}},
			{Block: xdealv1.Block{RecordType: xdealv1.TypeSettle, Seq: 4}},
		}
		got := v1Acts(book)
		require.Len(t, got, 2)
		assert.Equal(t, int64(2), got[0].Block.Seq)
		assert.Equal(t, int64(4), got[1].Block.Seq)
	})

	t.Run("paid detects pay act and ignores non-pay or nil acts", func(t *testing.T) {
		assert.False(t, paid(nil))
		assert.False(t, paid([]sealedEvent{}))
		assert.False(t, paid([]sealedEvent{{Event: dealEvent{Kind: "open"}}}))
		assert.False(t, paid([]sealedEvent{{Event: dealEvent{Kind: "act", Act: nil}}}))
		assert.False(t, paid([]sealedEvent{{Event: dealEvent{Kind: "act", Act: &dealAct{Action: "share_contact"}}}}))
		assert.True(t, paid([]sealedEvent{
			{Event: dealEvent{Kind: "open"}},
			{Event: dealEvent{Kind: "act", Act: &dealAct{Action: "pay"}}},
		}))
	})

	t.Run("digestBytesHex matches gateSHA256Hex across empty, ASCII, UTF-8, and binary inputs", func(t *testing.T) {
		for _, in := range [][]byte{nil, {}, []byte("hello"), []byte("café 🚀"), {0x00, 0xff, 0x42}} {
			sum := sha256.Sum256(in)
			want := hex.EncodeToString(sum[:])
			assert.Equal(t, want, digestBytesHex(in))
			assert.Equal(t, want, gateSHA256Hex(in))
		}
	})

	t.Run("v1Step and v1LocalStep enforce N/Prev, set At/Journey, and return stepsMovedError on drift", func(t *testing.T) {
		newV1Side(t)
		withSession(t, func(s *dealSession) {
			dealID := "deal-0123456789abcdef"
			ev := dealEvent{Kind: "open", Journey: "should-clear"}

			p := s.v1Step(dealID, nil, ev, true)
			parts, err := p.step.Build(dealapi.StepFacts{N: 1, Prev: "", At: "2026-10-04T09:00:00Z"})
			require.NoError(t, err)
			assert.NotEmpty(t, parts.Local)
			assert.Nil(t, parts.Record)
			assert.Equal(t, "2026-10-04T09:00:00Z", p.ev.At)
			assert.Equal(t, "", p.ev.Journey)

			// Non-open, non-counterparty_profile step runs the v1Record branch.
			openStep, err := s.prepareV1(dealID, nil, dealEvent{
				Kind: "open",
				Open: &dealOpen{
					Who: dealWho{Name: "Shop"},
					Intent: dealIntent{
						Verbatim: "buy a kettle under $50",
						Allowed:  []string{"pay"},
					},
				},
			}, true)
			require.NoError(t, err)
			openedEvents := []sealedEvent{openStep.se}
			evIntent := dealEvent{
				Kind:   "intent",
				Intent: &dealIntent{Verbatim: "also allow sharing contact for this kettle", Allowed: []string{"pay", "share_contact"}},
			}
			pRec := s.v1Step(dealID, openedEvents, evIntent, false)
			recParts, err := pRec.step.Build(dealapi.StepFacts{N: 2, Prev: openStep.se.Digest, At: "2026-10-04T09:05:00Z"})
			require.NoError(t, err)
			assert.NotEmpty(t, recParts.Local)
			require.NotNil(t, recParts.Record)
			assert.Equal(t, "intent", recParts.Record.RecordType)
			assert.NotEmpty(t, recParts.Record.Body)
			assert.Equal(t, "2026-10-04T09:05:00Z", pRec.ev.At)

			// A step that fails v1Record validation propagates the error and leaves Record nil.
			pBadRec := s.v1Step(dealID, openedEvents, dealEvent{Kind: "act", Act: &dealAct{Action: "pay"}}, false)
			badParts, err := pBadRec.step.Build(dealapi.StepFacts{N: 2, Prev: openStep.se.Digest, At: "2026-10-04T09:06:00Z"})
			require.ErrorIs(t, err, cli.ErrInput)
			assert.Contains(t, err.Error(), "refusing to seal")
			assert.Nil(t, badParts.Record)

			// Mismatched N triggers stepsMovedError.
			pMoved := s.v1Step(dealID, nil, ev, true)
			_, err = pMoved.step.Build(dealapi.StepFacts{N: 2, Prev: "", At: "2026-10-04T09:00:00Z"})
			var moved *stepsMovedError
			require.ErrorAs(t, err, &moved)
			assert.Equal(t, dealID, moved.dealID)

			// v1LocalStep keeps caller-supplied at and digest, and returns stepsMovedError on Prev mismatch.
			lp := s.v1LocalStep(dealID, nil, dealEvent{Kind: "act", Act: &dealAct{Action: "pay"}}, "2026-10-04T10:00:00Z", "abc123")
			lparts, err := lp.step.Build(dealapi.StepFacts{N: 1, Prev: "", At: "2026-10-04T11:00:00Z"})
			require.NoError(t, err)
			assert.Equal(t, "2026-10-04T10:00:00Z", lp.ev.At)
			assert.Equal(t, "abc123", lparts.Digest)
			assert.NotEmpty(t, lparts.Local)

			lpMoved := s.v1LocalStep(dealID, nil, dealEvent{Kind: "act"}, "2026-10-04T10:00:00Z", "abc123")
			_, err = lpMoved.step.Build(dealapi.StepFacts{N: 1, Prev: "wrong-prev", At: "2026-10-04T11:00:00Z"})
			require.ErrorAs(t, err, &moved)
		})
	})

	t.Run("load and verifiedPayload verify sealed payloads and local step chain", func(t *testing.T) {
		dealFixture(t)
		id := dealRun(t, "open", "--input", writeJSON(t, fawnOpen))["deal_id"].(string)
		withSession(t, func(s *dealSession) {
			ctx := t.Context()
			require.NoError(t, s.useDeal(ctx, id, false))
			events, err := s.load(ctx, id)
			require.NoError(t, err)
			require.Len(t, events, 1)
			assert.Equal(t, id, events[0].Event.DealID)
			assert.Equal(t, int64(1), events[0].Event.N)

			got, err := s.verifiedPayload(ctx, events[0].CapsuleID)
			require.NoError(t, err)
			assert.NotEmpty(t, got)
		})
	})
}
