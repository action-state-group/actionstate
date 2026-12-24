// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The right file with the right nonce matches; a changed file or a wrong
// nonce does not (actionstate#3185).
func TestOrderCommitmentMatchesOnlyItsFileAndNonce(t *testing.T) {
	digest := func(file string) string {
		sum := sha256.Sum256([]byte(file))
		return hex.EncodeToString(sum[:])
	}
	nonce, other := strings.Repeat("a1", 32), strings.Repeat("b2", 32)
	sealed, err := OrderCommitment(nonce, digest("order"))
	require.NoError(t, err)
	commit := func(n, file string) string {
		c, err := OrderCommitment(n, digest(file))
		require.NoError(t, err)
		return c
	}
	assert.Equal(t, sealed, commit(nonce, "order"))
	assert.NotEqual(t, sealed, commit(nonce, "order "))
	assert.NotEqual(t, sealed, commit(other, "order"))
	assert.NotContains(t, sealed, digest("order"))
	_, err = OrderCommitment(nonce, "not a digest")
	assert.Error(t, err)
}
