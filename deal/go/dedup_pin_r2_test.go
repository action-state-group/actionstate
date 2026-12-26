// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPinDealDisputeOfAndActs(t *testing.T) {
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

	t.Run("acts returns nil when empty or unmatched and filters perform/settle in order", func(t *testing.T) {
		assert.Nil(t, acts(nil))
		assert.Nil(t, acts([]xdealv1.Record{}))
		assert.Nil(t, acts([]xdealv1.Record{
			{Block: xdealv1.Block{RecordType: xdealv1.TypePropose, Seq: 1}},
			{Block: xdealv1.Block{RecordType: xdealv1.TypeAgree, Seq: 2}},
		}))

		book := []xdealv1.Record{
			{Block: xdealv1.Block{RecordType: xdealv1.TypeAgree, Seq: 1}},
			{Block: xdealv1.Block{RecordType: xdealv1.TypePerform, Seq: 2}},
			{Block: xdealv1.Block{RecordType: xdealv1.TypeDispute, Seq: 3}},
			{Block: xdealv1.Block{RecordType: xdealv1.TypeSettle, Seq: 4}},
		}
		got := acts(book)
		require.Len(t, got, 2)
		assert.Equal(t, int64(2), got[0].Block.Seq)
		assert.Equal(t, int64(4), got[1].Block.Seq)
	})
}
