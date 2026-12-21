// SPDX-License-Identifier: Apache-2.0

package report

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The report module and the Rust crate read bundles the store produces, and
// the store's tests that hold them to the producer run in capsule-evidence.
// This holds the copies here to the pinned module's.
func TestStoreFixturesAreThePinnedModules(t *testing.T) {
	dir, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/action-state-group/capsule-evidence/go").Output()
	require.NoError(t, err)
	for _, set := range []string{"derived-report", "settlement-receipts"} {
		theirs := filepath.Join(strings.TrimSpace(string(dir)), "store", "testdata", set)
		assert.Equal(t, storeFixtureFiles(t, theirs), storeFixtureFiles(t, filepath.Join("testdata", set)), "report/go/testdata/%s", set)
	}
}

// storeFixtureFiles is every file under dir, by its path in it.
func storeFixtureFiles(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	require.NoError(t, filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		require.NoError(t, err)
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		out[rel] = string(data)
		return nil
	}))
	return out
}
