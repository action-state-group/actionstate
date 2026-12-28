// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPinDealBodyAndJournalHelpers(t *testing.T) {
	t.Run("proposeOf agreeOf settleOf handle pointer value nil and wrong body", func(t *testing.T) {
		pb := xdealv1.ProposeBody{Role: xdealv1.RoleBuyer}
		ab := xdealv1.AgreeBody{Kind: xdealv1.KindAgreement, Role: xdealv1.RoleSeller}
		sb := xdealv1.SettleBody{Leg: xdealv1.LegPayer}

		gotP, ok := proposeOf(xdealv1.Record{Body: &pb})
		require.True(t, ok)
		assert.Equal(t, xdealv1.RoleBuyer, gotP.Role)

		gotP, ok = proposeOf(xdealv1.Record{Body: pb})
		require.True(t, ok)
		assert.Equal(t, xdealv1.RoleBuyer, gotP.Role)

		gotP, ok = proposeOf(xdealv1.Record{Body: nil})
		assert.False(t, ok)
		assert.Nil(t, gotP)

		gotP, ok = proposeOf(xdealv1.Record{Body: &ab})
		assert.False(t, ok)
		assert.Nil(t, gotP)

		gotA, ok := agreeOf(xdealv1.Record{Body: &ab})
		require.True(t, ok)
		assert.Equal(t, xdealv1.KindAgreement, gotA.Kind)

		gotA, ok = agreeOf(xdealv1.Record{Body: ab})
		require.True(t, ok)
		assert.Equal(t, xdealv1.RoleSeller, gotA.Role)

		gotA, ok = agreeOf(xdealv1.Record{Body: &sb})
		assert.False(t, ok)
		assert.Nil(t, gotA)

		gotS, ok := settleOf(xdealv1.Record{Body: &sb})
		require.True(t, ok)
		assert.Equal(t, xdealv1.LegPayer, gotS.Leg)

		gotS, ok = settleOf(xdealv1.Record{Body: sb})
		require.True(t, ok)
		assert.Equal(t, xdealv1.LegPayer, gotS.Leg)

		gotS, ok = settleOf(xdealv1.Record{Body: &pb})
		assert.False(t, ok)
		assert.Nil(t, gotS)
	})

	t.Run("Store journalRecords and journalHolds", func(t *testing.T) {
		s := newSide(t, "pin-journal")
		ctx := t.Context()

		_, recs, err := s.store.journalRecords(ctx)
		require.NoError(t, err)
		assert.Empty(t, recs)

		held, err := s.store.journalHolds(ctx, "deadbeef")
		require.NoError(t, err)
		assert.False(t, held)

		j, err := s.shelf.Journal(ctx)
		require.NoError(t, err)
		rec, err := j.Append(ctx, evidencebook.Entry{
			RecordType:    "test.pin",
			EpistemicType: evidencebook.ProducerClaim,
			Payloads:      [][]byte{[]byte(`{"pin":"one"}`), []byte(`{"pin":"two"}`)},
		})
		require.NoError(t, err)
		require.Len(t, rec.Header.PayloadCommitments, 2)

		_, recs, err = s.store.journalRecords(ctx)
		require.NoError(t, err)
		assert.Len(t, recs, 1)

		held, err = s.store.journalHolds(ctx, rec.Header.PayloadCommitments[1])
		require.NoError(t, err)
		assert.True(t, held)

		held, err = s.store.journalHolds(ctx, "digest-absent")
		require.NoError(t, err)
		assert.False(t, held)
	})
}
