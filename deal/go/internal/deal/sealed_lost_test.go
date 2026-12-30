// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"path/filepath"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Where a record lost with no trace stops a new deal, receiving its agreement
// and agreeing say which record, and the reader still refuses.
func TestALostRecordSaysANewDealCannotBeReceived(t *testing.T) {
	h, _ := checkedStore(t)
	dir := t.TempDir()
	file, agreement := filepath.Join(dir, "offer.json"), filepath.Join(dir, "agreement.json")
	offer := dealRun(t, "offer", "--input", writeJSON(t, lampAt(3000)(h.seller.party.signer)), "--out", file)["offer"].(string)
	h.seller.act(t)
	dealRun(t, "receive", file)
	dealRun(t, "agree", offer, "--admit", sealAdmit(t, "GO"), "--out", agreement)
	h.buyer.act(t)
	admitted := sealAdmit(t, "GO")
	// Two offers to the buyer: one received and not admitted, one that
	// arrives after the loss.
	first, later := filepath.Join(dir, "first.json"), filepath.Join(dir, "later.json")
	h.seller.act(t)
	dealRun(t, "offer", "--input", writeJSON(t, offerTo(h.buyer.party.signer)), "--out", first)
	dealRun(t, "offer", "--input", writeJSON(t, offerTo(h.buyer.party.signer)), "--out", later)
	h.buyer.act(t)
	unadmitted := dealRun(t, "receive", first)["deal_id"].(string)

	purge(t)
	var lost string
	require.NoError(t, openWritableDB(t).QueryRow(`SELECT capsule_id FROM capsule_store_artifacts WHERE retention_state='purged'`).Scan(&lost))
	said := "Your agent can't receive or agree to a new deal: the contents of an earlier record are missing on this computer (" + lost +
		"). There may be others. There is no repair for this yet. Don't replace your records with an older copy: it could hide a payment."
	for name, args := range map[string][]string{
		"receive": {"receive", agreement},
		"agree":   {"agree", offer, "--admit", admitted},
		"admit":   {"admit", "--deal", unadmitted, "--input", engineOutput(t, "GO", true, nil)},
	} {
		out, err := invoke(t, "", append([]string{"--profile", "deal", "deal"}, args...)...)
		require.Error(t, err, "%s: %s", name, out)
		assert.Equal(t, said, err.Error(), name)
		assert.Equal(t, said, cli.SafeError(err), name)
		if name == "agree" {
			assert.Equal(t, 2, cli.ExitCode(err), name)
		}
		assert.NotContains(t, out, "purged", name)
		if name == "receive" {
			assert.ErrorIs(t, err, evidencebook.ErrCorrupt, "the reader still refuses")
		}
	}
	// A new offer is still made and received.
	dealRun(t, "receive", later)
	dealRun(t, "offer", "--input", writeJSON(t, offerTo(h.seller.party.signer)), "--out", filepath.Join(dir, "mine.json"))
}
