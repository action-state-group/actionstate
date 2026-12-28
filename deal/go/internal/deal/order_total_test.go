// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestOrderTotal(t *testing.T) {
	price := int64(6000)
	for _, tc := range []struct {
		quantity, want int64
		ok             bool
	}{{2, 12000, true}, {1, 6000, true}, {0, 6000, true}, {-1, math.MaxInt64, false}, {math.MaxInt64, math.MaxInt64, false}} {
		total, ok := orderTotal(&price, tc.quantity)
		assert.Equal(t, tc.want, *total, "%d", tc.quantity)
		assert.Equal(t, tc.ok, ok, "%d", tc.quantity)
	}
	total, ok := orderTotal(nil, 2)
	assert.Nil(t, total)
	assert.True(t, ok)
}
