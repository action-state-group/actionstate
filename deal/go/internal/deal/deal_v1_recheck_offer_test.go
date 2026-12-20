// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A check bound before the offer member existed sealed input_sha256 over the
// received_history member alone, so the member being present in the input now
// leaves that digest as it was: the recheck at --sent accepts the same History.
func TestTheBoundInputDigestIgnoresTheOfferMember(t *testing.T) {
	staple := historyStaple(t)
	h := &receivedHistory{About: "counterparty", CounterpartyKeys: []string{staple.holder}, CheckpointKeys: []string{staple.checkpointKey},
		Histories: []receivedHistoryDoc{{Kind: "history_card/2", SHA256: fileSHA256(t, staple.path), RequestBinding: "BOUND", Document: mustRead(t, staple.path)}}}
	without := []byte(`{"schema":"external-check-input/v0","record":{"capsule_id":"c1"},"history":[]}`)
	with := []byte(`{"schema":"external-check-input/v0","record":{"capsule_id":"c1"},"history":[],"offer":{"digest":"` +
		"aa" + `","record":{"body":{}}}}`)
	_, before, err := withReceivedHistory(without, h)
	require.NoError(t, err)
	_, after, err := withReceivedHistory(with, h)
	require.NoError(t, err)
	assert.Equal(t, before, after, "the digest is over received_history, not the whole input")
}

// The recheck of a pay check re-reads the same input as before this change:
// the offer is sent on a seller's commit check only, so a pay check's input,
// and the payload a check plugin binds an approval to, are unchanged.
func TestTheRecheckInputCarriesNoOffer(t *testing.T) {
	esc := checkerPrints("escalate", newMerchant)
	h, check := buyerPaused(t, esc, esc)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	var got map[string]any
	require.NoError(t, json.Unmarshal(mustRead(t, filepath.Join(os.Getenv("CAPSULECTL_PLUGIN_ROOTS"), "rules-seq.input")), &got))
	assert.NotContains(t, got, "offer", "the re-run's input is the check's own")
}
