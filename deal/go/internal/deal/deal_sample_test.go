// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// builtSampleChecker is a capsulectl-deal built from this tree: the sample
// runs its own program as the check.
func builtSampleChecker(t *testing.T) {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "capsulectl-deal")
	out, err := exec.Command("go", "build", "-o", bin, "../../cmd/capsulectl-deal").CombinedOutput()
	require.NoError(t, err, string(out))
	old := sampleExecutable
	sampleExecutable = func() (string, error) { return bin, nil }
	t.Cleanup(func() { sampleExecutable = old })
}

// tree is every file under dir with its contents' digest.
func tree(t *testing.T, dir string) map[string][32]byte {
	t.Helper()
	found := map[string][32]byte{}
	require.NoError(t, filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		found[path] = sha256.Sum256(data)
		return err
	}))
	return found
}

func TestDealSample(t *testing.T) {
	builtSampleChecker(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	out, err := invoke(t, "", "deal", "init", "--profile", "deal", "--dir", filepath.Join(home, "deal"), "--no-witness", "--materiality", neutralMateriality)
	require.NoError(t, err, out)
	before := tree(t, home)

	for _, c := range []struct {
		name  string
		wants []string
	}{
		{"pay", []string{"PASSED", "met   r02-ordinary-purchase", "already paid it once", "a shop you have not paid before also asks", "That limit is the sample's, not yours."}},
		{"over-limit", []string{"NEEDS APPROVAL", "That limit is the sample's, not yours.", "asks  r05-spending-limits#per_purchase: over the sample's $50 per-order limit"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			out, err := invoke(t, "", "deal", "sample", c.name)
			require.NoError(t, err, out)
			for _, want := range c.wants {
				assert.Contains(t, out, want)
			}
			assert.Contains(t, out, "Checked by the Terms Pack asg/everyday/0.3.8.")
			assert.True(t, strings.HasSuffix(out, "This was a sample. Nothing was bought or recorded.\n"), out)
			assert.NotContains(t, out, "Could not tell")
			// Nothing reads as the reader's own payment or limit.
			for _, words := range []string{"Pay $", "PAUSED FOR YOU", "you set", "you gave"} {
				assert.NotContains(t, out, words)
			}
		})
	}
	assert.Equal(t, before, tree(t, home), "the reader's own files are unchanged")
}

func TestDealSampleClosing(t *testing.T) {
	assert.Empty(t, sampleClosing("linux", "amd64", true))
	assert.Empty(t, sampleClosing("darwin", "arm64", true))
	assert.Contains(t, sampleClosing("linux", "amd64", false), "until you run the install.\nInstall: https://actionstate.ai/install")
	for _, p := range [][2]string{{"linux", "arm64"}, {"darwin", "arm64"}} {
		assert.Contains(t, sampleClosing(p[0], p[1], false), "not checked on this computer yet", p)
	}
}

func TestDealSampleNotShownWhenNotAsScripted(t *testing.T) {
	overLimit := []dealRulesFinding{{ID: samplePerOrderRule, Verdict: "fail"}}
	for name, c := range map[string]struct {
		amount  int
		checked sampleChecked
	}{
		"a pass that paused": {samplePay, sampleChecked{Verdict: "pause", Rules: dealRules{Status: "evaluated", RulesetID: samplePack}}},
		"rules not run":      {samplePay, sampleChecked{Verdict: "pass", Rules: dealRules{Status: "not_evaluated"}}},
		"another pack":       {sampleOver, sampleChecked{Verdict: "pause", Rules: dealRules{Status: "evaluated", RulesetID: "asg/everyday/0.3.7", Findings: overLimit}}},
		"asks for another reason": {sampleOver, sampleChecked{Verdict: "pause", Rules: dealRules{Status: "evaluated", RulesetID: samplePack,
			Findings: []dealRulesFinding{{ID: "r06-new-merchant", Verdict: "fail"}}}}},
	} {
		text, err := sampleText(c.amount, c.checked, "")
		assert.Error(t, err, name)
		assert.Empty(t, text, name)
	}
}

// The install is in place only while the program the profile pins is there,
// unchanged.
func TestDealSampleInstalled(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	assert.False(t, sampleInstalled(), "no profile")
	program := filepath.Join(home, "checker")
	require.NoError(t, os.WriteFile(program, []byte("one"), 0o700))
	p, _ := profileFixture(t)
	p.Name = "deal"
	p.RulesChecker.Command = []string{program}
	sum := sha256.Sum256([]byte("one"))
	p.RulesChecker.SHA256 = hex.EncodeToString(sum[:])
	require.NoError(t, cli.SaveProfile(p, false))
	assert.True(t, sampleInstalled())
	require.NoError(t, os.WriteFile(program, []byte("two"), 0o700))
	assert.False(t, sampleInstalled(), "changed")
	require.NoError(t, os.Remove(program))
	assert.False(t, sampleInstalled(), "missing")
}
