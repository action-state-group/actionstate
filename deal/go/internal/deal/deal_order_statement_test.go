// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A second order note adds an opening and replaces none, and an opening is no
// order check: no copy says checks were left out because of it
// (actionstate#3185).
func TestOrderOpeningsAreKeptInOrder(t *testing.T) {
	h := buyerOpenedV1(t)
	first := orderOpening{Protocol: "ucp", SHA256: strings.Repeat("1", 64), Nonce: strings.Repeat("a", 64)}
	second := orderOpening{Protocol: "ucp", SHA256: strings.Repeat("2", 64), Nonce: strings.Repeat("b", 64)}
	withSession(t, func(s *dealSession) {
		none, err := s.orderOpeningsOf(t.Context(), h.dealID)
		require.NoError(t, err)
		assert.Empty(t, none)
		require.NoError(t, s.keepOrderOpening(t.Context(), h.dealID, first))
		require.NoError(t, s.keepOrderOpening(t.Context(), h.dealID, second))
		got, err := s.orderOpeningsOf(t.Context(), h.dealID)
		require.NoError(t, err)
		assert.Equal(t, []orderOpening{first, second}, got)
		has, err := s.hasOrderChecks(t.Context(), h.dealID)
		require.NoError(t, err)
		assert.False(t, has)
	})
}
