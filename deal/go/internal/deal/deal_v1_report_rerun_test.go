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

// A report that waits only for the next checkpoint says the same command can
// be run again when it writes no file, and only then: with a file, a rerun
// signs (evidencebook#2793).
func TestOnlyAReportThatWritesNoFileIsMarkedForARerun(t *testing.T) {
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	check := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+v1LnHash+`"`)))["check_id"].(string)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", filepath.Join(t.TempDir(), "paid.json"))
	// With a witness the report asks first; with nobody to send to it makes the
	// checkpoint itself (actionstate#4560).
	alone := v1Profile(t)
	seen := alone
	seen.Checkpoint.Endpoint = "https://witness.example"
	require.NoError(t, cli.SaveProfile(seen, true))
	report := func(args ...string) (map[string]any, error) {
		_, err := invoke(t, "", append([]string{"--profile", "deal", "deal", "report", "--deal", h.dealID}, args...)...)
		require.Error(t, err)
		return cli.FailureResult(err), err
	}
	for _, args := range [][]string{nil, {"--read-only"}} {
		got, err := report(args...)
		assert.Equal(t, 4, cli.ExitCode(err), args)
		assert.Equal(t, "UNRESOLVED", fmt.Sprint(got["status"]), args)
		assert.Equal(t, true, got["retryable"], args)
		actions, jsonErr := json.Marshal(got["available_actions"])
		require.NoError(t, jsonErr)
		assert.JSONEq(t, `[{"action":"deal report"}]`, string(actions), args)
		assert.NotContains(t, string(actions), "tick", "a tick writes and publishes: never a retry step (actionstate#2980)")
		assert.ErrorContains(t, err, "after its last checkpoint", args)
	}
	dir := t.TempDir()
	// A written page makes its own checkpoint (actionstate#4515), so it is
	// not among these.
	for _, flag := range []string{"--out", "--bundle"} {
		got, err := report(flag, filepath.Join(dir, flag[2:]))
		assert.Equal(t, 2, cli.ExitCode(err), flag)
		assert.Equal(t, false, got["retryable"], flag)
		assert.Empty(t, got["available_actions"], flag)
		assert.NoFileExists(t, filepath.Join(dir, flag[2:]))
	}
	require.NoError(t, cli.SaveProfile(alone, true))
	require.Equal(t, "ticked", dealRun(t, "tick", "--now")["state"])
	dealRun(t, "report", "--deal", h.dealID)
}
