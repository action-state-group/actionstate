// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/action-state-group/evidencebook/deal/go/standardhistory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A holder of x-deal-v1 deals serves a standard_history/8 card from its shelf
// on request, through the books, the sealed status value (version 3) and the
// request path: the seller holds a buyer's dispute and its card counts it
// unanswered until the seller's statement answers it (SH §17.1), and counts
// the sale under the forum class its agreement names (SH §17.2). /5 stays the
// default of `deal standard-history card`, and /7's card is as before.
func TestRespondServesStandardHistory8FromTheShelf(t *testing.T) {
	h, _ := adjudicatedDeal(t)
	h.buyer.act(t)
	dispute := filepath.Join(t.TempDir(), "dispute.json")
	dealRun(t, "dispute", "--deal", h.dealID, "--row", "paid_as_agreed", "--out", dispute)

	h.seller.act(t)
	received := dealRun(t, "receive", dispute)
	digest, _ := received["dispute"].(string)
	require.NotEmpty(t, digest, "receive prints the dispute's digest")
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	clockAt(t, cli.Clock().Add(time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])

	type tallies struct {
		Unanswered struct {
			Of      int `json:"of"`
			Count   int `json:"count"`
			Waiting int `json:"waiting"`
		} `json:"unanswered"`
		Forums map[string]int `json:"agreed_forums"`
	}
	serve := func(derivation string) (string, tallies) {
		t.Helper()
		reply := respondCard(t, requestFor(t, derivation, fullHistory, ""))
		require.NotNil(t, reply.Envelope, "an envelope, not a refusal")
		require.NoError(t, reply.Envelope.Verify())
		var c tallies
		require.NoError(t, json.Unmarshal(reply.Envelope.Artifact, &c))
		return reply.Envelope.Derivation, c
	}
	derivation, before := serve(standardhistory.Derivation8)
	assert.Equal(t, standardhistory.Derivation8, derivation)
	assert.Equal(t, 1, before.Unanswered.Of, "one dispute received on a sale")
	assert.Equal(t, 1, before.Unanswered.Count, "no answer is held: it has no time, so no window to wait in")
	assert.Equal(t, map[string]int{"of": 1, "none": 0, "auto": 1, "network": 0, "rail": 0, "external": 0}, before.Forums)

	// The seller answers it; the next checkpoint's card counts it answered.
	h.seller.act(t)
	dealRun(t, "statement", "--deal", h.dealID, "--statement", "paid_as_agreed=met", "--answer", digest, "--out", filepath.Join(t.TempDir(), "answer.json"))
	clockAt(t, cli.Clock().Add(time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	_, after := serve(standardhistory.Derivation8)
	assert.Equal(t, 1, after.Unanswered.Of)
	assert.Equal(t, 0, after.Unanswered.Count, "answered")
	assert.Equal(t, 0, after.Unanswered.Waiting)

	// /7 over the same shelf is served as before, with neither tally.
	derivation, _ = serve(standardhistory.Derivation7)
	assert.Equal(t, standardhistory.Derivation7, derivation)
}
