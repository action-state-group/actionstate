// SPDX-License-Identifier: Apache-2.0

package writer

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// See testdata/fixedbytes/README.md: the inputs are this test's own, and the
// expected bytes are the released writer's.

func fixedSources(shared string) Sources {
	in := filepath.Join("testdata", "fixedbytes", "in")
	return Sources{
		Dir:        in,
		KitCSS:     filepath.Join(in, "static", "kit.css"),
		KitDarkCSS: filepath.Join(in, "static", "kit-dark.css"),
		Shared:     filepath.Join(in, shared),
		Skeleton:   filepath.Join(in, "page-skeleton.json"),
	}
}

func TestOutputsWritesTheFixedBytes(t *testing.T) {
	out, err := Outputs(fixedSources("dealing.en.json"))
	require.NoError(t, err)

	want := filepath.Join("testdata", "fixedbytes", "want")
	var expected []string
	require.NoError(t, filepath.WalkDir(want, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		name, err := filepath.Rel(want, path)
		expected = append(expected, strings.Replace(filepath.ToSlash(name), "ts/", "../../ts/src/", 1))
		return err
	}))
	names := make([]string, 0, len(out))
	for name := range out {
		names = append(names, name)
	}
	slices.Sort(names)
	slices.Sort(expected)
	require.Len(t, expected, 16)
	require.Equal(t, expected, names)

	for _, name := range names {
		got, err := os.ReadFile(filepath.Join(want, strings.Replace(name, "../../ts/src/", "ts/", 1)))
		require.NoError(t, err)
		assert.Equal(t, string(got), string(out[name]), name)
	}
}

// A word has one source: the released writer's refusal of a key in both packs,
// with its message, and nothing written.
func TestOutputsRefusesTheFixedWordInBothPacks(t *testing.T) {
	out, err := Outputs(fixedSources(filepath.Join("refusal", "dealing.en.json")))
	assert.EqualError(t, err, `wording key "a.first_last" is in both wording-en.json and dealing.en.json`)
	assert.Nil(t, out)
}
