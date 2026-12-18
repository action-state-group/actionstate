// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"crypto/mldsa"
	"encoding/hex"
	"testing"

	"github.com/action-state-group/agent-action-capsule/go/cosekey"
	"github.com/stretchr/testify/assert"
)

func TestMLDSAKeyByItsSize(t *testing.T) {
	for size, alg := range map[int]int64{
		mldsa.MLDSA65().PublicKeySize(): cosekey.AlgMLDSA65,
		mldsa.MLDSA87().PublicKeySize(): cosekey.AlgMLDSA87,
	} {
		key, ok := mldsaKey(hex.EncodeToString(make([]byte, size)))
		assert.True(t, ok)
		assert.Equal(t, alg, int64(key.Alg))
	}
	for _, id := range []string{hex.EncodeToString(make([]byte, 32)), "not hex", ""} {
		_, ok := mldsaKey(id)
		assert.False(t, ok, id)
	}
}
