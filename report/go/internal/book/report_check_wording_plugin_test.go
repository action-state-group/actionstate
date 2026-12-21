package book

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The in-process tests speak with the plugin's pack as its main registers it.
func init() { RegisterWording() }

// A pack with unread keys is refused by the built plugin the way a person
// meets it: exit 2, one stderr line naming the sorted bad keys, and one error
// object on stdout whose spoken message names the cause but not the keys,
// which are the file's text (evidencebook#1926, #2447).
// A good pack's result is untouched.
func TestCheckWordingUnreadKeysSpeakThroughThePlugin(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "capsulectl-book")
	out, err := exec.Command("go", "build", "-o", bin, "../../cmd/capsulectl-book").CombinedOutput()
	require.NoError(t, err, string(out))
	home := t.TempDir()
	run := func(args ...string) (stdout, stderr string, code int) {
		cmd := exec.Command(bin, append([]string{"report", "check-wording"}, args...)...)
		cmd.Env = append(os.Environ(), "HOME="+home, "XDG_CONFIG_HOME="+filepath.Join(home, ".config"))
		var o, e bytes.Buffer
		cmd.Stdout, cmd.Stderr = &o, &e
		if err := cmd.Run(); err != nil {
			exit, ok := err.(*exec.ExitError)
			require.True(t, ok, err)
			code = exit.ExitCode()
		}
		return o.String(), e.String(), code
	}

	bad, badDigest := wordingFixture(t, packWith("lane.routed.titel", "calendar.activty.other"))
	stdout, stderr, code := run("--wording", bad, "--wording-digest", badDigest)
	assert.Equal(t, 2, code, stderr)
	line := strings.TrimRight(stderr, "\n")
	assert.NotContains(t, line, "\n", "one stderr line")
	assert.Contains(t, line, `--wording: the pack carries keys the report views do not read (check the spelling): "calendar.activty.other", "lane.routed.titel"`)
	assert.NotContains(t, line, "wording wording")
	var result map[string]any
	require.NoError(t, json.Unmarshal([]byte(stdout), &result), stdout)
	assert.Equal(t, "error", result["voice"])
	assert.Equal(t, true, result["hold"])
	// The keys are the file's text: the error line names them, stdout does not.
	assert.NotContains(t, result["say"], "calendar.activty.other")
	assert.NotContains(t, stdout, "lane.routed.titel")
	assert.Contains(t, result["say"], "carries keys")
	assert.NotContains(t, result["say"], "Something in the request was not right")
	assert.Equal(t, "--wording: the pack carries keys the report views do not read (check the spelling); the keys are on the error line", result["error"])

	good, goodDigest := wordingFixture(t, wordingPackJSON)
	stdout, stderr, code = run("--wording", good, "--wording-digest", goodDigest)
	assert.Equal(t, 0, code, stderr)
	assert.JSONEq(t, `{"spec_version":"capsule-cli-result/v1","voice":"silent","wording_sha256":"`+goodDigest+`","entries":1,"checked_by":"`+wordingChecker()+`"}`, stdout)
}
