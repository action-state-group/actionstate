// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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
	out, err := onceAQueue("sample-capsulectl-deal", bin, func(to string) ([]byte, error) {
		return exec.Command("go", "build", "-o", to, "../../cmd/capsulectl-deal").CombinedOutput()
	})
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
		{"pay", []string{"PASSED", "$30 at Lamp Shop (lamp.example) for a desk lamp: within the sample's limit of $50", "  ok   this seller has been paid before\n", "has one earlier payment to it", "a shop you have not paid before does need approval", "That limit is the sample's, not yours."}},
		{"over-limit", []string{"NEEDS APPROVAL", "$60 at Lamp Shop (lamp.example) for a desk lamp: over the sample's limit of $50", "That limit is the sample's, not yours.", "  needs approval   over the sample's $50 per-order limit\n"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			out, err := invoke(t, "", "deal", "sample", c.name)
			require.NoError(t, err, out)
			for _, want := range c.wants {
				assert.Contains(t, out, want)
			}
			assert.Contains(t, out, "Checked against the Everyday Terms Pack, a ready-made set of spending rules (asg/everyday/0.4.0).")
			assert.True(t, strings.HasSuffix(out, "This was a sample. Nothing was bought or recorded.\n"), out)
			assert.NotContains(t, out, "Could not tell")
			// Every passing line is in words, and a rule the pack only records
			// is no line.
			assert.NotRegexp(t, `  ok   r[0-9]`, out)
			assert.NotContains(t, out, "the agent recorded no note")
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
		assert.Contains(t, sampleClosing(p[0], p[1], false), "yet. You turn it on by hand.\nSteps: https://actionstate.ai/install#mac", p)
	}
	assert.Contains(t, sampleClosing("darwin", "amd64", false), "for Linux x86_64 only today")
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

// The install is in place only while the programs the profile pins are there,
// unchanged: the pinned one, and behind the adapter the inner pin's.
func TestDealSampleInstalled(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("CAPSULECTL_PLUGIN_ROOTS", "")
	assert.False(t, sampleInstalled(), "no profile")
	root := filepath.Join(home, ".local", "lib", "capsulectl", "plugins")
	require.NoError(t, os.MkdirAll(root, 0o700))
	write := func(name, body string) (string, string) {
		path := filepath.Join(root, name)
		require.NoError(t, os.WriteFile(path, []byte(body), 0o700))
		sum := sha256.Sum256([]byte(body))
		return path, hex.EncodeToString(sum[:])
	}
	adapter, adapterSum := write("capsulectl-deal", "adapter")
	inner, innerSum := write("inner", "inner")
	pinBody, err := json.Marshal(map[string]any{"command": []string{inner}, "sha256": innerSum})
	require.NoError(t, err)
	innerPin, innerPinSum := write("rules-check.json", string(pinBody))
	p, _ := profileFixture(t)
	p.Name = "deal"
	p.RulesChecker.Protocol = "check-plugin/v0"
	p.RulesChecker.Command = []string{adapter, checkAdapterName, "--inner-pin", innerPin, "--inner-pin-sha256", innerPinSum}
	p.RulesChecker.SHA256 = adapterSum
	require.NoError(t, cli.SaveProfile(p, false))
	assert.True(t, sampleInstalled())

	for name, change := range map[string][2]string{"the adapter": {"capsulectl-deal", "adapter"}, "the inner program": {"inner", "inner"}, "the inner pin": {"rules-check.json", string(pinBody)}} {
		path := filepath.Join(root, change[0])
		write(change[0], "changed")
		assert.False(t, sampleInstalled(), "%s changed", name)
		require.NoError(t, os.Remove(path))
		assert.False(t, sampleInstalled(), "%s missing", name)
		write(change[0], change[1])
		require.True(t, sampleInstalled(), "%s restored", name)
	}
}
