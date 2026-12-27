// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/require"
)

// profileBytes is every file under the profile's home and what it holds.
func profileBytes(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	require.NoError(t, filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		files[path] = string(raw)
		return err
	}))
	return files
}

// TestStandardHistoryShow: the read gives the declaration as `declare` left it,
// before and after one is made, and changes no file (actionstate#3702).
func TestStandardHistoryShow(t *testing.T) {
	dealFixture(t)
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	home, err := shDir(p) // the folder of the deal store, where the declaration lives
	require.NoError(t, err)

	before := profileBytes(t, home)
	got := dealRun(t, "standard-history", "show")
	require.Equal(t, false, got["declared"])
	require.Equal(t, false, got["answers"])
	require.NotContains(t, got, "holder_kind")
	require.Equal(t, before, profileBytes(t, home))

	for _, tc := range []struct {
		args    []string
		kind    string
		answers bool
	}{
		{[]string{"--holder-kind", "person"}, "person", false},
		{[]string{"--holder-kind", "person", "--answer"}, "person", true},
		{[]string{"--holder-kind", "person", "--no-answer"}, "person", false},
	} {
		dealRun(t, append([]string{"standard-history", "declare"}, tc.args...)...)
		before = profileBytes(t, home)
		got = dealRun(t, "standard-history", "show")
		require.Equal(t, true, got["declared"], tc.args)
		require.Equal(t, tc.kind, got["holder_kind"], tc.args)
		require.Equal(t, tc.answers, got["answers"], tc.args)
		require.Equal(t, before, profileBytes(t, home), tc.args)
	}
}
