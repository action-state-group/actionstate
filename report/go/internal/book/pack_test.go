package book

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// runPack runs `capsulectl book pack ...` in dir and returns its two streams.
func runPack(t *testing.T, dir string, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	// Compiling asks no capsulectl binary.
	t.Setenv("CAPSULECTL", filepath.Join(t.TempDir(), "absent"))
	t.Chdir(dir)
	root := cli.NewPluginCommand(BookMetadata, BookCommands()...)
	var out, errs bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&errs)
	root.SetArgs(append([]string{"pack"}, args...))
	err = root.Execute()
	if err != nil {
		errs.WriteString(err.Error())
	}
	return out.String(), errs.String(), err
}

// repoRoot is the repository this module is in.
func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../../../..")
	require.NoError(t, err)
	return root
}

// packTree is a copy of one committed pack in a directory of its own.
func packTree(t *testing.T, name string) (dir, source string, committed map[string][]byte) {
	t.Helper()
	from := filepath.Join(repoRoot(t), "packs", name)
	raw, err := os.ReadFile(filepath.Join(from, "pack-source.yaml"))
	require.NoError(t, err)
	dir = t.TempDir()
	source = filepath.Join("packs", name, "pack-source.yaml")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "packs", name), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, source), raw, 0o644))
	entries, err := os.ReadDir(filepath.Join(from, "compiled"))
	require.NoError(t, err)
	committed = map[string][]byte{}
	for _, e := range entries {
		committed[e.Name()], err = os.ReadFile(filepath.Join(from, "compiled", e.Name()))
		require.NoError(t, err)
	}
	return dir, source, committed
}

func TestPackCompileWritesTheCommittedBytes(t *testing.T) {
	for _, name := range []string{"airline-support-outcomes", "buzz-moderation-rules", "claims-outcomes",
		"eu-ai-act-obligations", "everyday-rules", "inference-deals", "uk-fca-handbook-obligations"} {
		t.Run(name, func(t *testing.T) {
			dir, source, committed := packTree(t, name)
			stdout, _, err := runPack(t, dir, "validate", source)
			require.NoError(t, err)
			assert.Contains(t, stdout, `"valid"`)
			assert.NoDirExists(t, filepath.Join(dir, "packs", name, "compiled"))
			stdout, stderr, err := runPack(t, dir, "compile", source, "--out", filepath.Join("packs", name, "compiled"))
			require.NoError(t, err, stderr)
			assert.Contains(t, stdout, "pack_source_digest")
			written, err := os.ReadDir(filepath.Join(dir, "packs", name, "compiled"))
			require.NoError(t, err)
			assert.Len(t, written, len(committed))
			for file, want := range committed {
				got, err := os.ReadFile(filepath.Join(dir, "packs", name, "compiled", file))
				require.NoError(t, err)
				assert.Equal(t, string(want), string(got), file)
			}
		})
	}
}

// A source with a problem is refused by both verbs: nothing is written, and
// the file's text is on the error line, never on stdout.
func TestPackRefusesWithoutWritingOrEchoingTheSource(t *testing.T) {
	const marker = "zz-marker-scope"
	dir, source, _ := packTree(t, "inference-deals")
	raw, err := os.ReadFile(filepath.Join(dir, source))
	require.NoError(t, err)
	bad := strings.Replace(string(raw), "kind: after_the_fact", "kind: "+marker, 1)
	require.NotEqual(t, string(raw), bad)
	require.NoError(t, os.WriteFile(filepath.Join(dir, source), []byte(bad), 0o644))
	held := filepath.Join(dir, "packs", "inference-deals", "compiled")
	require.NoError(t, os.MkdirAll(held, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(held, "compiled.json"), []byte("as it was"), 0o644))
	for _, args := range [][]string{{"validate", source}, {"compile", source, "--out", "packs/inference-deals/compiled"},
		{"compile", source, "--out", "packs/absent/compiled"}} {
		stdout, stderr, err := runPack(t, dir, args...)
		assert.ErrorIs(t, err, cli.ErrInput, args)
		assert.NotContains(t, stdout, marker, args)
		assert.Contains(t, stdout, "the pack source has problems", args)
		assert.Contains(t, stderr, marker, args)
	}
	got, err := os.ReadFile(filepath.Join(held, "compiled.json"))
	require.NoError(t, err)
	assert.Equal(t, "as it was", string(got))
	assert.NoDirExists(t, filepath.Join(dir, "packs", "absent"))

	// The refusal on stdout is the same whatever the file holds.
	one, _, _ := runPack(t, dir, "validate", source)
	require.NoError(t, os.WriteFile(filepath.Join(dir, source), []byte("scope: {kind: after_the_fact}\n"), 0o644))
	many, _, _ := runPack(t, dir, "validate", source)
	assert.Equal(t, one, many)

	require.NoError(t, os.WriteFile(filepath.Join(dir, source), []byte(marker+": [unclosed"), 0o644))
	stdout, _, err := runPack(t, dir, "validate", source)
	assert.ErrorIs(t, err, cli.ErrInput)
	assert.NotContains(t, stdout, marker)
}

func TestPackRefusesAnOutOrSourceItCannotUse(t *testing.T) {
	dir, source, _ := packTree(t, "inference-deals")
	for _, args := range [][]string{{"compile", source}, {"compile", source, "--out", "compiled"},
		{"compile", source, "--out", "../outside/compiled"}, {"validate", "absent.yaml"}, {"validate"},
		{"validate", source, "--case", "c"}} {
		_, _, err := runPack(t, dir, args...)
		assert.Error(t, err, args)
	}
	assert.NoDirExists(t, filepath.Join(dir, "compiled"))
}

func TestPackHelpNamesTheSource(t *testing.T) {
	cmd := packCommands()
	assert.Equal(t, "Check or compile a Terms Pack source", cmd.Short)
	shorts := map[string]string{}
	for _, sub := range cmd.Commands() {
		shorts[sub.Name()] = sub.Short
		assert.Contains(t, sub.Long, "SOURCE is an after-the-fact pack source")
		assert.Nil(t, sub.Flags().Lookup("case"), sub.Name())
	}
	assert.Equal(t, map[string]string{
		"validate": "Check a pack source and list every problem; writes nothing",
		"compile":  "Compile a pack source and write the compiled pack to DIR; writes nothing if the source has a problem",
	}, shorts)
}
