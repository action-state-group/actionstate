// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// capsule-viewer's `by` token: lower-case letters, digits, dot, dash and
// underscore, at most 32 characters (docs/design/history-view.md).
var viewerByToken = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,31}$`)

func checkOf(t *testing.T, report map[string]any, name string) map[string]any {
	t.Helper()
	c, ok := report[name].(map[string]any)
	require.True(t, ok, "report has %s: %v", name, report)
	return c
}

// A check that ran (pass or fail) carries by and at; one that did not (a
// withheld check), a missing one, and the witnesses entry carry neither.
func TestStampOwnChecks(t *testing.T) {
	in := `{"verdict":"INCOMPLETE","n":12345678901234567890,
		"producer_signatures":{"status":"pass","findings":[]},
		"interval_coverage":{"status":"fail","findings":["gap"]},
		"graph_closure":{"status":"withheld","findings":[]},
		"per_record_membership":{"status":"pass","findings":[]},
		"witnesses":{"status":"pass","findings":[],"receipts":[]}}`
	ran := time.Date(2026, 12, 12, 9, 30, 15, 0, time.FixedZone("x", -6*3600))
	out, err := stampOwnChecks([]byte(in), ran)
	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, json.Unmarshal(out, &got))
	for _, name := range []string{"producer_signatures", "interval_coverage", "per_record_membership"} {
		c := checkOf(t, got, name)
		assert.Equal(t, "capsulectl", c["by"], name)
		assert.Equal(t, "2026-12-12T15:30:15Z", c["at"], name+": UTC time of the run")
		assert.Regexp(t, viewerByToken, c["by"])
	}
	assert.Equal(t, []any{"gap"}, checkOf(t, got, "interval_coverage")["findings"], "the finding is kept")
	for _, name := range []string{"graph_closure", "witnesses"} {
		c := checkOf(t, got, name)
		assert.NotContains(t, c, "by", name)
		assert.NotContains(t, c, "at", name)
	}
	assert.NotContains(t, got, "checkpoint", "a missing check is not invented")
	assert.Contains(t, string(out), "12345678901234567890", "numbers are kept as printed")
	assert.Equal(t, "INCOMPLETE", got["verdict"])

	_, err = stampOwnChecks([]byte("not json"), ran)
	assert.Error(t, err)
}

// pageChecks are the five record checks of a page's embedded report.
var pageChecks = []string{"producer_signatures", "interval_coverage", "graph_closure", "per_record_membership", "checkpoint"}

// Your own copy's page names this capsulectl as the checker of each check it
// ran, at a time within the run; a copy for the other side or an adjudicator
// (the report the page would carry for it) names no one (evidencebook#1617).
func TestAV1ReportPageStampsOnlyYourOwnCopy(t *testing.T) {
	usePluginVerify(t)
	h := agreedBoth(t, oneForum)
	h.buyer.act(t)
	before := time.Now().UTC().Add(-time.Second)
	file := filepath.Join(t.TempDir(), "receipt.html")
	dealRun(t, "report", "--deal", h.dealID, "--html", file)
	after := time.Now().UTC().Add(time.Second)
	page, err := os.ReadFile(file)
	require.NoError(t, err)
	own := pageVerifyReport(t, page)
	stamped := 0
	for _, name := range pageChecks {
		c := checkOf(t, own, name)
		status, _ := c["status"].(string)
		if status != "pass" && status != "fail" {
			assert.NotContains(t, c, "by", name+" did not run")
			assert.NotContains(t, c, "at", name+" did not run")
			continue
		}
		stamped++
		assert.Equal(t, "capsulectl", c["by"], name)
		ranAt, err := time.Parse("2006-01-02T15:04:05Z", c["at"].(string))
		require.NoError(t, err, name)
		assert.False(t, ranAt.Before(before.Truncate(time.Second)) || ranAt.After(after), "%s at %v", name, ranAt)
	}
	assert.Positive(t, stamped, "a book whose checks ran names its checker: %v", own)
	assert.NotContains(t, checkOf(t, own, "witnesses"), "by")

	for _, share := range [][]string{{"counterparty", "Kettle Shop"}, {"adjudicator", "Lamp Court"}} {
		copyPath := filepath.Join(t.TempDir(), share[0]+".json")
		dealRun(t, "report", "--deal", h.dealID, "--share", share[0], "--to", share[1], "--bundle", copyPath)
		bundle, err := os.ReadFile(copyPath)
		require.NoError(t, err)
		// The report a reader gets from verify for that copy names no checker.
		plain, err := selfVerifyReport(t.Context(), bundle, nil, "", nil)
		require.NoError(t, err, share[0])
		var plainReport map[string]any
		require.NoError(t, json.Unmarshal(plain, &plainReport))
		for _, name := range pageChecks {
			assert.NotContains(t, checkOf(t, plainReport, name), "by", share[0]+" "+name)
			assert.NotContains(t, checkOf(t, plainReport, name), "at", share[0]+" "+name)
		}
		shared, err := v1ReportPage(t.Context(), bundle, "capsulectl deal verify --bundle copy.json", nil, "", nil, false, false, nil, false, nil)
		require.NoError(t, err, share[0])
		report := pageVerifyReport(t, shared)
		for _, name := range append([]string{"witnesses"}, pageChecks...) {
			c, ok := report[name].(map[string]any)
			if !ok {
				continue
			}
			assert.NotContains(t, c, "by", share[0]+" "+name)
			assert.NotContains(t, c, "at", share[0]+" "+name)
		}
	}
}
