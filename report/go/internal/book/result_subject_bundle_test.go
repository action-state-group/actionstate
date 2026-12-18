package book

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testSubjectBundleDigest = "1aa69730d34c8f15588db4ce8d1990e3d3b9c46aeb333b0adaee20d18dab759b"

// AAC Evidence Result section 4.5: a producer writes the optional claim member
// `subject_bundle` only once its readers' validators include the section.
// Here the producer is `result build` and the readers are `result open` and
// `report build`; all three gate on the pinned capsule-cli's Result schema
// (capsule-cli#667), so each must take the member.
func TestResultBuildSealsASubjectBundleAndItsReadersTakeIt(t *testing.T) {
	b := newResultBook(t)
	claim := testClaim("claim-1", "met", b.capsules[0])
	claim["subject_bundle"] = map[string]any{"digest_alg": "SHA-256", "digest": testSubjectBundleDigest}
	other := testClaim("claim-2", "not_evaluable", b.capsules[1])

	built, out, err := runResultBuild(t, b.profile, resultDoc(claim, other), "--contract", testContract)
	require.NoError(t, err, "result build seals a Result whose claim carries subject_bundle")
	require.NotEmpty(t, built.RecordID)

	// The sealed Result keeps the member on its claim.
	sealed, err := os.ReadFile(out)
	require.NoError(t, err)
	var doc struct {
		Claims []map[string]any `json:"claims"`
	}
	require.NoError(t, json.Unmarshal(sealed, &doc))
	require.Len(t, doc.Claims, 2)
	assert.Equal(t, map[string]any{"digest_alg": "SHA-256", "digest": testSubjectBundleDigest}, doc.Claims[0]["subject_bundle"])
	assert.NotContains(t, doc.Claims[1], "subject_bundle", "a claim without it stays valid")

	// result open reads the Result the producer wrote.
	opened, err := invoke(t, "", "result", "open", out)
	require.NoError(t, err, "result open reads a Result carrying subject_bundle")
	assert.Contains(t, opened, "claim-1")

	// report build reads it from the disclosed bundle.
	bundlePath := filepath.Join(t.TempDir(), "bundle.json")
	_, err = invoke(t, "", "disclose", "--profile", b.profile.Name, "--root", built.RecordID, "--payloads", "selected", "--out", bundlePath)
	require.NoError(t, err)
	report, _, err := runReportBuild(t, bundlePath, "--card", "outcome")
	require.NoError(t, err, "report build reads a Result carrying subject_bundle")
	assert.Equal(t, "written", report.Page)
	assert.Equal(t, "VALID", report.Verdict)
	assert.Equal(t, 2, report.Claims)
}

// result build refuses the malformed forms section 4.5 closes, as the AAC
// vectors name them, before it seals anything.
func TestResultBuildRefusesAMalformedSubjectBundle(t *testing.T) {
	b := newResultBook(t)
	for name, bad := range map[string]any{
		"a string":        testSubjectBundleDigest,
		"a list":          []any{map[string]any{"digest_alg": "SHA-256", "digest": testSubjectBundleDigest}},
		"another alg":     map[string]any{"digest_alg": "SHA-512", "digest": testSubjectBundleDigest},
		"uppercase hex":   map[string]any{"digest_alg": "SHA-256", "digest": strings.ToUpper(testSubjectBundleDigest)},
		"an extra member": map[string]any{"digest_alg": "SHA-256", "digest": testSubjectBundleDigest, "note": "x"},
	} {
		claim := testClaim("claim-1", "met", b.capsules[0])
		claim["subject_bundle"] = bad
		_, _, err := runResultBuild(t, b.profile, resultDoc(claim))
		require.ErrorIs(t, err, cli.ErrInput, name)
	}
}
