// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A recorded response names its responder key as a string, or the peer's copy
// is not read: on the copy itself, and on the side a Result takes from it when
// no openings name a half (actionstate#4054).
func TestAPeerCopyNeedsItsResponderKeyAsAString(t *testing.T) {
	syntheticBundle := []byte(`{"bundle_kind":"evidence-bundle/v2"}`)
	for name, keyID := range map[string]any{"no key": nil, "a number": 12345, "a boolean": true, "an empty string": ""} {
		t.Run(name, func(t *testing.T) {
			ps := newPinnedHalvesStore(t, "peer-key", pinnedDealID)
			reply := pinnedSignedArtifactResponse(t, ps.peerKey, pinnedHex32("key-request"), pinnedHex32("key-anchor")+":1", syntheticBundle, "2026-10-19T10:00:15Z")
			response := pinnedHex32("key-response")
			insertExchangeRow(t, ps, pinnedDealID, 1, dealExchangeResponse, response, pinnedHex32("key-request-row"), 1, pinnedExchangeRecord{
				Type: dealExchangeResponse, DealID: pinnedDealID, At: pinnedHalvesBaseTime.Format(time.RFC3339Nano),
				Outcome: evidencebook.OutcomeArtifact, KeyID: keyID, ResponseDigest: cli.BytesDigest(reply),
			})
			require.NoError(t, ps.session.keepReply(t.Context(), response, reply))

			_, err := ps.session.peerCopy(t.Context(), pinnedDealID, response)
			require.ErrorIs(t, err, cli.ErrConflict)
			assert.Contains(t, cli.SafeError(err), "names no responder key as a string")

			side, err := ps.session.peerSide(t.Context(), pinnedDealID, response, nil)
			require.ErrorIs(t, err, cli.ErrConflict)
			assert.Empty(t, side.book)
		})
	}
}
