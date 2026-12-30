// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A signed approval binds the request's bytes: the named fields must marshal as
// the same members, in name order, did before.
func TestApprovalShapeBytes(t *testing.T) {
	for _, witnesses := range [][]any{nil, {}, {[]any{"name", "key"}}} {
		want := map[string]any{"pack_id": "p", "pack_digest": "d", "card": "a <card> & more"}
		if witnesses != nil {
			want["witnesses"] = witnesses
		}
		was, err := json.Marshal(want)
		require.NoError(t, err)
		now, err := json.Marshal(approvalShape{PackID: "p", PackDigest: "d", Card: "a <card> & more", Witnesses: witnesses})
		require.NoError(t, err)
		assert.Equal(t, string(was), string(now))
	}
}
