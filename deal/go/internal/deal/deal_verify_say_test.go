// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const warned = "This file was changed after it was locked. Do not rely on this file."

// deal verify --bundle states its result in one sentence, the one the core's
// verify gives for the same outcome, and changes no other member.
func TestDealVerifyBundleSaysItsResult(t *testing.T) {
	source := filepath.Join(dealVerifyDir, "v1-keep.json")
	out, err := invoke(t, "", "verify", "--bundle", source)
	require.NoError(t, err, out)
	var result map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &result), out)
	assert.Equal(t, "VALID", result["verdict"])
	assert.Equal(t, "Checked: unchanged since it was locked. The log's checkpoint is in an earlier form. Its signature checks, but coverage and place in the log are not independently verified.", result["say"])

	var value map[string]any
	require.NoError(t, json.Unmarshal(mustRead(t, source), &value))
	value["records"].([]any)[0].(map[string]any)["capsule_id"] = "0000000000000000000000000000000000000000000000000000000000000000"
	changed, err := json.Marshal(value)
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "changed.json")
	require.NoError(t, os.WriteFile(path, changed, 0o600))
	out, err = invoke(t, "", "verify", "--bundle", path)
	require.Error(t, err, out)
	require.NoError(t, json.NewDecoder(strings.NewReader(out)).Decode(&result), out)
	assert.Equal(t, "INVALID", result["verdict"])
	assert.Equal(t, warned, result["say"])
}

// A changed file says so in say and in reason, and not to rely on it (#4130):
// an altered report, and an altered sealed payload.
func TestDealVerifySaysAChangedFileMustNotBeReliedOn(t *testing.T) {
	alter := map[string]func(extensions map[string]any){
		"report": func(extensions map[string]any) {
			report := extensions[DealReportExtension].(map[string]any)
			report["agent_input"] = map[string]any{"altered": true}
		},
		"sealed payload": func(extensions map[string]any) {
			payloads := extensions["evidencebook/payloads"].(map[string]any)
			for digest := range payloads {
				payloads[digest] = base64.StdEncoding.EncodeToString([]byte(`{"altered":true}`))
				return
			}
		},
	}
	for name, change := range alter {
		t.Run(name, func(t *testing.T) {
			var value map[string]any
			require.NoError(t, json.Unmarshal(mustRead(t, filepath.Join(dealVerifyDir, "v1-keep.json")), &value))
			change(value["extensions"].(map[string]any))
			raw, err := json.Marshal(value)
			require.NoError(t, err)
			path := filepath.Join(t.TempDir(), "changed.json")
			require.NoError(t, os.WriteFile(path, raw, 0o600))

			out, err := invoke(t, "", "verify", "--bundle", path)
			require.Error(t, err, out)
			var result map[string]any
			require.NoError(t, json.NewDecoder(strings.NewReader(out)).Decode(&result), out)
			assert.Equal(t, "INVALID", result["verdict"])
			assert.Equal(t, warned, result["say"])
			assert.Equal(t, warned, cli.FailureResult(err)["reason"])
		})
	}
}

// The clause is dropped only for a report the deal entry decided; the report's
// own members are untouched.
func TestDealVerifyNarrationKeepsAnUnreadReport(t *testing.T) {
	const clause = "x-deal-report/v0"
	for status, kept := range map[string]bool{"pass": false, "fail": false, "incomplete": true, "uninterpreted": true} {
		entries := []any{
			map[string]any{"kind": DealReportExtension, "status": "uninterpreted"},
			map[string]any{"kind": DealProfileV1, "status": status},
		}
		result := map[string]any{"verdict": "VALID", "extensions": entries}
		say := dealVerifyNarration(&cobra.Command{}, result, nil).Say
		assert.Equal(t, kept, strings.Contains(say, clause), "%s: %s", status, say)
		assert.Len(t, result["extensions"], 2, status)
	}
}

// A pinned pack whose line cannot be filled does not take the warning with it.
func TestDealVerifyWarnsWhenThePinnedLineCannotBeFilled(t *testing.T) {
	dealFixture(t)
	doc := fullPackDoc(t)
	doc["entries"].(map[string]any)["say.verify.changed"] = "Changed {date}"
	out, err := invoke(t, "", "profile", "update", "--profile", "deal", "--wording", writePackDoc(t, doc))
	require.NoError(t, err, out)
	var value map[string]any
	require.NoError(t, json.Unmarshal(mustRead(t, filepath.Join(dealVerifyDir, "v1-keep.json")), &value))
	value["records"].([]any)[0].(map[string]any)["capsule_id"] = strings.Repeat("0", 64)
	raw, err := json.Marshal(value)
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "changed.json")
	require.NoError(t, os.WriteFile(path, raw, 0o600))

	out, err = invoke(t, "", "--profile", "deal", "verify", "--bundle", path)
	require.Error(t, err, out)
	var result map[string]any
	require.NoError(t, json.NewDecoder(strings.NewReader(out)).Decode(&result), out)
	assert.Equal(t, "Do not rely on this file.", result["say"])
}
