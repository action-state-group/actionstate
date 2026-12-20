// SPDX-License-Identifier: Apache-2.0

package report

import (
	"path/filepath"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/action-state-group/evidencebook/internal/plugin/resultplugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Build gates a Result root with capsule-cli's CheckResult (report.go), so
// the capsule-cli this module requires must take the claim member
// `subject_bundle` (AAC Evidence Result section 4.5; capsule-cli#667). The
// vector is aac go/v0.25.0's positive, vendored from capsulectl's testdata.
func TestTheRequiredCapsuleCLITakesASubjectBundle(t *testing.T) {
	raw := mustRead(t, filepath.Join("testdata", "result", "pos-example-org-subject-bundle-result.json"))
	doc, err := cli.DecodeBundleJSON(raw)
	require.NoError(t, err)
	checked, err := resultplugin.CheckResult(doc, "", nil)
	require.NoError(t, err)
	assert.NotEmpty(t, checked.Claims)
}
