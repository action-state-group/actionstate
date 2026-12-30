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

// The report the deal section decided is listed as read, pass or fail, and is
// not among what was not read (#4131).
func TestDealVerifyListsTheReportItChecked(t *testing.T) {
	source := filepath.Join(dealVerifyDir, "v1-keep.json")
	var value map[string]any
	require.NoError(t, json.Unmarshal(mustRead(t, source), &value))
	value["extensions"].(map[string]any)[DealReportExtension].(map[string]any)["agent_input"] = map[string]any{"altered": true}
	raw, err := json.Marshal(value)
	require.NoError(t, err)
	altered := filepath.Join(t.TempDir(), "altered.json")
	require.NoError(t, os.WriteFile(altered, raw, 0o600))

	for status, path := range map[string]string{"pass": source, "fail": altered} {
		out, _ := invoke(t, "", "verify", "--bundle", path)
		var result map[string]any
		require.NoError(t, json.NewDecoder(strings.NewReader(out)).Decode(&result), out)
		var entry map[string]any
		for _, e := range result["extensions"].([]any) {
			if e.(map[string]any)["kind"] == DealReportExtension {
				entry = e.(map[string]any)
			}
		}
		assert.Equal(t, status, entry["status"], out)
		assert.Equal(t, "capsulectl-deal", entry["read_by"], out)
		assert.Equal(t, "standalone", entry["report"], out)
		assert.NotContains(t, result, "not_read", out)
		assert.NotContains(t, result["say"], DealReportExtension)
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

// Every value of the report is checked: a changed one, or an added member, is
// never "pass". The letter case of hex is not a value: it is the same bytes.
func TestDealVerifyFailsAChangeToAnyMemberOfTheReport(t *testing.T) {
	raw := mustRead(t, filepath.Join(dealVerifyDir, "v1-keep.json"))
	part := func() (map[string]any, map[string]any) {
		var doc map[string]any
		require.NoError(t, json.Unmarshal(raw, &doc))
		return doc, doc["extensions"].(map[string]any)[DealReportExtension].(map[string]any)
	}
	status := func(doc map[string]any) any {
		changed, err := json.Marshal(doc)
		require.NoError(t, err)
		value, err := cli.DecodeBundleJSON(changed)
		require.NoError(t, err)
		_, _, report, err := dealAssess(value)
		require.NoError(t, err)
		for _, entry := range report["extensions"].([]map[string]any) {
			if entry["kind"] == DealReportExtension {
				return entry["status"]
			}
		}
		return nil
	}
	_, report := part()
	for member := range report {
		doc, report := part()
		report[member].(map[string]any)["added"] = true
		assert.Equal(t, "fail", status(doc), "%s: added member", member)
		for field := range report[member].(map[string]any) {
			doc, report := part()
			report[member].(map[string]any)[field] = "changed"
			assert.Equal(t, "fail", status(doc), "%s.%s", member, field)
		}
	}
}

// The help says what "pass" on a standalone report does not say.
func TestDealVerifyHelpExplainsAStandaloneReport(t *testing.T) {
	out, err := invoke(t, "", "verify", "--help")
	require.NoError(t, err, out)
	assert.Contains(t, strings.Join(strings.Fields(out), " "), standaloneReportHelp)
}
