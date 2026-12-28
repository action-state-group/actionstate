// SPDX-License-Identifier: BSD-3-Clause

package deal

import (
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
)

// A key the capsule library refuses, and a signature no secret made.
var (
	refusedKeyHex       = "01" + strings.Repeat("00", 31)
	refusedSignatureHex = refusedKeyHex + strings.Repeat("00", 32)
)

func TestAnArtifactSignedUnderARefusedKey(t *testing.T) {
	artifact := []byte(`{"a":1}`)
	a := dealArtifactResponse{Artifact: artifact, ArtifactDigest: cli.BytesDigest(artifact),
		KeyID: refusedKeyHex, Sig: refusedSignatureHex}
	assert.ErrorContains(t, a.Verify(), "signature does not verify")
}
