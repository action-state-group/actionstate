// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

// A seller who has noted nothing is refused a preimage with the missing step
// named, and records the payment once they have (actionstate#4258).
func TestAPreimageBeforeAnyNoteIsRefused(t *testing.T) {
	h := agreedBoth(t, offerTo)
	h.seller.act(t)
	_, hash, node, pfile := syntheticLightning(t, "sale")
	leg := filepath.Join(t.TempDir(), "leg.json")
	args := lnReceived(h, hash, "--preimage-file", pfile, "--received-to", node, "--out", leg)
	msg := v1Err(t, args...)
	assert.Contains(t, msg, "--kind intent")
	assert.NoFileExists(t, leg)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1Intent), "--opening", writeJSON(t, v1Opening))
	dealRun(t, args...)
	assert.FileExists(t, leg)
}

// The same side records what it received without a preimage before any note.
func TestAPaymentWithNoPreimageNeedsNoNote(t *testing.T) {
	h := agreedBoth(t, offerTo)
	h.seller.act(t)
	_, hash, _, _ := syntheticLightning(t, "sale")
	leg := filepath.Join(t.TempDir(), "leg.json")
	dealRun(t, lnReceived(h, hash, "--out", leg)...)
	assert.FileExists(t, leg)
}
