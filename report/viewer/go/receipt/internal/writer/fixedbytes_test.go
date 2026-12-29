// SPDX-License-Identifier: Apache-2.0

package writer

import (
	"fmt"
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

// fixed compares got with the file of testdata/fixedbytes/edge, byte for
// byte. FIXEDBYTES_OUT=<dir> also writes what was got there, to make the
// files from the released code; the comparison runs either way.
func fixed(t *testing.T, name string, got []byte) {
	t.Helper()
	// Read before writing, so that FIXEDBYTES_OUT naming the fixture folder
	// cannot make the comparison pass; a missing file is written, then fails.
	folder := filepath.Join("testdata", "fixedbytes", "edge")
	want, err := os.ReadFile(filepath.Join(folder, name))
	if out := os.Getenv("FIXEDBYTES_OUT"); out != "" {
		to, err := os.Stat(out)
		require.NoError(t, err)
		fixtures, err := os.Stat(folder)
		require.NoError(t, err)
		require.False(t, os.SameFile(to, fixtures), "FIXEDBYTES_OUT must not be the fixture folder")
		require.NoError(t, os.WriteFile(filepath.Join(out, name), got, 0o644))
	}
	assert.NoError(t, err)
	assert.Equal(t, string(want), string(got), name)
}

// Only the first line is dropped, when it opens the bytes with an SPDX
// comment and ends with a newline: of a comment that runs on to a later line,
// the rest stays.
func TestFixedBytesOfStripLicence(t *testing.T) {
	var out strings.Builder
	for _, in := range []string{
		"", "a\n",
		"// SPDX-License-Identifier: Apache-2.0\na\n",
		"/* SPDX-License-Identifier: Apache-2.0 */\nbody{}\n",
		"// SPDX-License-Identifier: Apache-2.0\r\na\r\n",
		"// SPDX-License-Identifier:\n\nb",
		"// SPDX-License-Identifier: Apache-2.0",
		"/* SPDX-License-Identifier: Apache-2.0\n */\na\n",
		"// SPDX-License-Identifier: A\n// SPDX-License-Identifier: B\n",
		"a\n// SPDX-License-Identifier: Apache-2.0\n",
		"\n// SPDX-License-Identifier: Apache-2.0\n",
		" // SPDX-License-Identifier: Apache-2.0\n",
		"//SPDX-License-Identifier: Apache-2.0\n",
		"# SPDX-License-Identifier: Apache-2.0\n",
		"\ufeff// SPDX-License-Identifier: Apache-2.0\n",
	} {
		fmt.Fprintf(&out, "%q -> %q\n", in, StripLicence([]byte(in)))
	}
	fixed(t, "strip-licence.txt", []byte(out.String()))
}

// A value is written as it is: a "$" in it names no group of the pattern.
func TestFixedBytesOfFillWithADollar(t *testing.T) {
	core := []byte("  var KIND = \"x\"; // @generated KIND\n  var WORDS = {}; // @generated WORDS\nkeep $1\n")
	got, err := Fill(core, map[string]string{"KIND": `"$1 ${2} $$ $name $"`, "WORDS": `{"$0": "\\1 $&"}`})
	require.NoError(t, err)
	fixed(t, "fill-dollar.js", got)
}

// The paths of a checkout's inputs, with "/" whatever the system's separator.
func TestFixedBytesOfDefaultSources(t *testing.T) {
	var out strings.Builder
	for _, dir := range []string{".", "go/receipt", "/checkout/report/viewer/go/receipt", "a/b/../c/", ""} {
		s := DefaultSources(filepath.FromSlash(dir))
		fmt.Fprintf(&out, "%q\n", dir)
		for _, p := range []string{s.Dir, s.KitCSS, s.KitDarkCSS, s.Shared, s.Skeleton} {
			fmt.Fprintf(&out, "  %s\n", filepath.ToSlash(p))
		}
	}
	fixed(t, "default-sources.txt", []byte(out.String()))
}
