// SPDX-License-Identifier: BSD-3-Clause
package emitter

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/action-state-group/agent-action-capsule/go/bundle"
	"github.com/stretchr/testify/require"
)

func loadWeekBundle(t *testing.T) map[string]interface{} {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "ts", "test", "testdata", "week-bundle.json"))
	require.NoError(t, err)
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.UseNumber()
	var value map[string]interface{}
	require.NoError(t, decoder.Decode(&value))
	return value
}

func extractBundle(t *testing.T, html string) map[string]interface{} {
	t.Helper()
	raw, err := ExtractBundle([]byte(html))
	require.NoError(t, err, "embedded bundle not found in report.html")
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value map[string]interface{}
	require.NoError(t, decoder.Decode(&value))
	return value
}

// proofsHold reports whether every record verifies and every proof over the
// checkpoint holds. week-bundle.json's checkpoint carries no signature, so the
// verifier withholds the two checkpoint claims as checkpoint_unverified when
// their proofs hold, and fails them when one does not.
func proofsHold(result bundle.VerificationResult) bool {
	if result.GraphClosure.Status != "pass" {
		return false
	}
	for _, claim := range []bundle.ClaimResult{result.IntervalCoverage, result.PerRecordMembership} {
		if claim.Status != "withheld" || !slices.Equal(claim.Findings, []string{"checkpoint_unverified"}) {
			return false
		}
	}
	for _, capsule := range result.CapsuleResults {
		if !capsule.OK {
			return false
		}
	}
	return true
}

func TestReportHTMLTamperUntampered(t *testing.T) {
	source := loadWeekBundle(t)
	html, err := EmitEvidenceGraphHTML(source, []byte("/*IIFE_MARKER*/"))
	require.NoError(t, err)
	require.True(t, proofsHold(bundle.VerifyBundle(extractBundle(t, html))))
}

// TestReportHTMLTamperEditNumber: edit a number in the emitted report.html
// itself (the checkpoint's mmr_size) -- the recomputed row must disagree.
func TestReportHTMLTamperEditNumber(t *testing.T) {
	source := loadWeekBundle(t)
	html, err := EmitEvidenceGraphHTML(source, []byte("/*IIFE_MARKER*/"))
	require.NoError(t, err)

	checkpoint := source["checkpoint"].(map[string]interface{})
	size, err := checkpoint["mmr_size"].(json.Number).Int64()
	require.NoError(t, err)
	tampered := extractBundle(t, html)
	tamperedCheckpoint := tampered["checkpoint"].(map[string]interface{})
	tamperedCheckpoint["mmr_size"] = json.Number(strconv.FormatInt(size+1, 10))

	require.False(t, proofsHold(bundle.VerifyBundle(tampered)))
}

// TestReportHTMLTamperEditRecord: edit a signed record -- its capsule_id no
// longer matches the recomputed identity.
func TestReportHTMLTamperEditRecord(t *testing.T) {
	source := loadWeekBundle(t)
	html, err := EmitEvidenceGraphHTML(source, []byte("/*IIFE_MARKER*/"))
	require.NoError(t, err)

	tampered := extractBundle(t, html)
	records := tampered["records"].([]interface{})
	record := records[0].(map[string]interface{})
	tamperedID := record["capsule_id"].(string)
	record["action_type"] = "decide"

	result := bundle.VerifyBundle(tampered)
	capsuleResult, ok := result.CapsuleResults[tamperedID]
	require.True(t, ok)
	require.False(t, capsuleResult.OK)
}

// TestReportHTMLTamperDropRecord: drop a record -- range/membership fails.
func TestReportHTMLTamperDropRecord(t *testing.T) {
	source := loadWeekBundle(t)
	html, err := EmitEvidenceGraphHTML(source, []byte("/*IIFE_MARKER*/"))
	require.NoError(t, err)

	tampered := extractBundle(t, html)
	records := tampered["records"].([]interface{})
	tampered["records"] = records[1:]

	require.False(t, proofsHold(bundle.VerifyBundle(tampered)))
}

// TestReportHTMLTamperWholesaleBreaksDigest: editing the bundle wholesale
// changes the bundle digest. Go's neutral verifier does not implement
// countersignature cryptography. The viewer-side stamp that DOES verify a
// countersign/v1 entry (ts/src/countersignature-stamp.ts) requires the
// entry's "over" to equal exactly this digest and verifies a signature that
// covers it, so a digest change is the necessary and sufficient Go-provable
// precondition for that countersignature to fail -- proven end-to-end by the
// TypeScript tamper test's "editing the bundle wholesale" case.
func TestReportHTMLTamperWholesaleBreaksDigest(t *testing.T) {
	source := loadWeekBundle(t)
	html, err := EmitEvidenceGraphHTML(source, []byte("/*IIFE_MARKER*/"))
	require.NoError(t, err)

	original := extractBundle(t, html)
	originalDigest, err := bundle.BundleDigest(original)
	require.NoError(t, err)

	tampered := extractBundle(t, html)
	root := tampered["root"].(string)
	tampered["root"] = root[:len(root)-1] + "0"
	tamperedDigest, err := bundle.BundleDigest(tampered)
	require.NoError(t, err)

	require.NotEqual(t, originalDigest, tamperedDigest)
}

func TestReportHTMLTamperKeepsXSSRegression(t *testing.T) {
	payload := "</script><script>window.pwned=1</script>"
	html, err := EmitEvidenceGraphHTML(map[string]interface{}{"payload": payload}, nil)
	require.NoError(t, err)
	require.NotContains(t, html, payload)
	require.Contains(t, html, `</script>`)
}

// A "__proto__" member is data like any other: the page carries it in its
// JSON data element, which the shell reads with JSON.parse (#109). In an
// object literal it would set the object's prototype and vanish from what
// the page verifies; ts/test/emitter-proto-browser.test.ts shows that in a
// browser.
func TestProtoMemberStaysInTheBundleElement(t *testing.T) {
	bundle := map[string]interface{}{
		"note":  "n",
		"inner": map[string]interface{}{"__proto__": map[string]interface{}{"forged": "inherited"}},
	}
	html, err := EmitEvidenceGraphHTML(bundle, []byte("/*IIFE_MARKER*/"))
	require.NoError(t, err)
	// encoding/json has no prototypes, so the round trip below only shows
	// the member is in the element; the shell's reader line is what keeps it
	// a member in the browser.
	require.NotContains(t, html, "window.__BUNDLE__ = {")
	require.Contains(t, html, `<script>window.__BUNDLE__ = JSON.parse(document.currentScript.previousElementSibling.textContent);</script>`)
	require.Equal(t, 1, strings.Count(html, `<script type="application/json">`))
	require.Equal(t, bundle["inner"], extractBundle(t, html)["inner"])
}
