package book

import (
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// `report check-wording` accepts what `report build --wording` accepts,
// refuses what it refuses with the same words, and writes no file: not beside
// the pack, not under HOME or the configuration directory, not in the working
// directory.
func TestReportCheckWording(t *testing.T) {
	pack, digest := wordingFixture(t, wordingPackJSON)
	badShape, badShapeDigest := wordingFixture(t, `{"wording_pack_version":"aac.wording-pack/v9","id":"x","locale":"en","entries":{}}`)
	reserved, reservedDigest := wordingFixture(t, `{"wording_pack_version":"aac.wording-pack/v0","id":"x","locale":"en","entries":{"core.title":"Mine"}}`)
	wrongDigest := hex.EncodeToString(make([]byte, 32))
	home, work := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Chdir(work)

	for name, tc := range map[string]struct {
		args []string
		want string // empty: accepted
	}{
		"an accepted pack":             {[]string{"--wording", pack, "--wording-digest", digest}, ""},
		"a digest that does not match": {[]string{"--wording", pack, "--wording-digest", wrongDigest}, "--wording wording pack bytes do not hash to its wording_sha256"},
		"a refused shape":              {[]string{"--wording", badShape, "--wording-digest", badShapeDigest}, "--wording wording pack is not an aac.wording-pack/v0 object"},
		"a reserved key":               {[]string{"--wording", reserved, "--wording-digest", reservedDigest}, `--wording wording pack carries the reserved key "core.title"`},
		"a missing file":               {[]string{"--wording", filepath.Join(work, "none.json"), "--wording-digest", digest}, "none.json"},
		"no digest":                    {[]string{"--wording", pack}, "--wording needs --wording-digest"},
		"no pack":                      {[]string{"--wording-digest", digest}, "--wording-digest needs --wording"},
		"neither flag":                 {nil, "--wording and --wording-digest are required"},
		"a positional argument":        {[]string{pack}, "takes no positional arguments"},
		"a case, which it never reads": {[]string{"--case", "c1"}, "has no flag --case"},
	} {
		t.Run(name, func(t *testing.T) {
			stdout, _, err := invokeSplit(t, append([]string{"report", "check-wording"}, tc.args...)...)
			if tc.want == "" {
				require.NoError(t, err)
				assert.JSONEq(t, `{"spec_version":"capsule-cli-result/v1","voice":"silent","wording_sha256":"`+digest+`","entries":1,"checked_by":"`+wordingChecker()+`"}`, stdout)
			} else {
				require.ErrorIs(t, err, cli.ErrInput)
				assert.Contains(t, err.Error(), tc.want)
				// The viewer's own refusals print one fixed failure object: their
				// messages quote the file's text, which stays on the error line.
				if name == "a digest that does not match" || name == "a refused shape" || name == "a reserved key" {
					assert.JSONEq(t, `{"spec_version":"capsule-cli-result/v1","voice":"error","hold":true,"say":"The wording pack was refused by the viewer's check. The reason is on the error line.","error":"--wording: the viewer's wording check refused the pack; the reason is on the error line"}`, stdout)
				} else {
					assert.Empty(t, stdout)
				}
			}
			assert.Empty(t, filesUnder(t, home))
			assert.Empty(t, filesUnder(t, work))
			assert.Equal(t, wordingPackJSON, string(mustRead(t, pack)))
			entries, err := os.ReadDir(filepath.Dir(pack))
			require.NoError(t, err)
			assert.Len(t, entries, 1)
		})
	}
}

func filesUnder(t *testing.T, root string) []string {
	t.Helper()
	var found []string
	require.NoError(t, filepath.WalkDir(root, func(path string, _ fs.DirEntry, err error) error {
		if err == nil && path != root {
			found = append(found, path)
		}
		return err
	}))
	return found
}

// A pack both commands refuse gets the same error from each.
func TestReportCheckWordingRefusesAsReportBuildDoes(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	bundlePath := filepath.Join(presentationDir, "4-monthly-outcome", "bundle.json")
	pack, digest := wordingFixture(t, wordingPackJSON)
	badShape, badShapeDigest := wordingFixture(t, `{"wording_pack_version":"aac.wording-pack/v9","id":"x","locale":"en","entries":{}}`)

	for name, args := range map[string][]string{
		"a digest that does not match": {"--wording", pack, "--wording-digest", hex.EncodeToString(make([]byte, 32))},
		"a refused shape":              {"--wording", badShape, "--wording-digest", badShapeDigest},
		"a malformed digest":           {"--wording", pack, "--wording-digest", digest[:8]},
	} {
		t.Run(name, func(t *testing.T) {
			_, _, check := invokeSplit(t, append([]string{"report", "check-wording"}, args...)...)
			_, _, build := runReportBuild(t, bundlePath, append([]string{"--card", "outcome"}, args...)...)
			require.ErrorIs(t, check, cli.ErrInput)
			require.ErrorIs(t, build, cli.ErrInput)
			assert.Equal(t, build.Error(), check.Error())
		})
	}
}

// checked_by starts with a fixed name that scripts read as a prefix
// (actionstate#2619): moving the viewer's code must not change it.
func TestCheckedByKeepsItsFixedName(t *testing.T) {
	assert.True(t, strings.HasPrefix(wordingChecker(), "capsule-viewer/go "), wordingChecker())
}
