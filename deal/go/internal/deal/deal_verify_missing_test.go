// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A bundle that is not there says how to write it again, naming the profile (#2772).
func TestAMissingBundleSaysHowToWriteItAgain(t *testing.T) {
	dealFixture(t)
	missing := filepath.Join(t.TempDir(), "deal-report.json")
	out, err := invoke(t, "", "--profile", "deal", "verify", "--bundle", missing)
	require.Error(t, err, out)
	for _, want := range []string{"input file not found: " + missing, "capsulectl --profile deal deal report --deal ID", "--bundle '" + missing + "' (--html for a page)", "same --share and --to", "capsulectl --profile deal deal list", "capsulectl profile list"} {
		assert.Contains(t, out+err.Error(), want)
	}
}

// The path stays one argument, and a second input is still refused first (#2772).
func TestAMissingPathWithSpacesAndASecondInput(t *testing.T) {
	dealFixture(t)
	missing := filepath.Join(t.TempDir(), "my receipt.html")
	out, err := invoke(t, "", "--profile", "deal", "verify", "--bundle", missing)
	require.Error(t, err, out)
	assert.Contains(t, out+err.Error(), "--bundle '"+missing+"'")
	out, err = invoke(t, "", "--profile", "deal", "verify", "--bundle", missing, "--capsule", missing)
	require.Error(t, err, out)
	assert.NotContains(t, out+err.Error(), "deal report --deal")
}
