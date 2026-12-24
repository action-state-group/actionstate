// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"path/filepath"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A bundle that is not there says so, gives no command and is not retryable (#3151).
func TestAMissingBundleGivesNoInstruction(t *testing.T) {
	dealFixture(t)
	missing := filepath.Join(t.TempDir(), "my receipt.html")
	out, err := invoke(t, "", "--profile", "deal", "verify", "--bundle", missing)
	require.Error(t, err, out)
	said := out + err.Error()
	assert.Contains(t, said, "input file not found: "+missing+". The file is not there, so nothing was verified. The person decides what to do.")
	assert.NotContains(t, said, "deal report")
	assert.False(t, cli.FailureResult(err)["retryable"].(bool))
	// A second input is still refused first (#2772).
	out, err = invoke(t, "", "--profile", "deal", "verify", "--bundle", missing, "--capsule", missing)
	require.Error(t, err, out)
	assert.NotContains(t, out+err.Error(), "nothing was verified")
}
