// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A read-only report that waits only for the next checkpoint says the same
// command can be run again (evidencebook#2793). One that may write makes the
// checkpoint itself, with a witness set up too, whatever file it writes
// (actionstate#4585).
func TestAReadOnlyReportThatWaitsIsMarkedForARerun(t *testing.T) {
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	check := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+v1LnHash+`"`)))["check_id"].(string)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", filepath.Join(t.TempDir(), "paid.json"))
	seen := v1Profile(t)
	seen.Checkpoint.Endpoint = "https://witness.example"
	require.NoError(t, cli.SaveProfile(seen, true))
	_, err := invoke(t, "", "--profile", "deal", "deal", "report", "--deal", h.dealID, "--read-only")
	require.Error(t, err)
	got := cli.FailureResult(err)
	assert.Equal(t, 4, cli.ExitCode(err))
	assert.Equal(t, "UNRESOLVED", fmt.Sprint(got["status"]))
	assert.Equal(t, true, got["retryable"])
	actions, jsonErr := json.Marshal(got["available_actions"])
	require.NoError(t, jsonErr)
	assert.JSONEq(t, `[{"action":"deal report"}]`, string(actions))
	assert.ErrorContains(t, err, "after its last checkpoint")
	dir := t.TempDir()
	for i, flag := range []string{"--out", "--bundle", "--html"} {
		file := filepath.Join(dir, flag[2:])
		out := dealRun(t, "report", "--deal", h.dealID, flag, file)
		assert.FileExists(t, file)
		assert.Equal(t, i == 0, out["checkpoint_made"] == true, "%s: only the first one had a checkpoint to make", flag)
	}
}
