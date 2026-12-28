// SPDX-License-Identifier: BSD-3-Clause

package deal

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// An admit body's nonce is fresh on every run.
var admitNonce = regexp.MustCompile(`(nonce\\?":\\?")[0-9a-f]{64}`)

// `deal admission evaluate` prints what `capsule-engine admission evaluate`
// prints, byte for byte, for every shared admission vector, with and without
// an admit file, and refuses what it refuses.
func TestDealAdmissionEvaluateIsCapsuleEnginesEvaluate(t *testing.T) {
	engine := filepath.Join(t.TempDir(), "capsule-engine")
	built, err := exec.Command("go", "build", "-o", engine, "github.com/action-state-group/actionstate/engine/go/cmd/capsule-engine").CombinedOutput()
	require.NoError(t, err, "%s", built)

	vectors := filepath.Join("..", "..", "..", "..", "vectors", "engine", "admission", "v0")
	raw, err := os.ReadFile(filepath.Join(vectors, "cases.json"))
	require.NoError(t, err)
	var set struct {
		Cases []struct {
			Case  string          `json:"case"`
			Pack  string          `json:"pack"`
			Input json.RawMessage `json:"input"`
		} `json:"cases"`
	}
	require.NoError(t, json.Unmarshal(raw, &set))
	require.NotEmpty(t, set.Cases)

	dir := t.TempDir()
	admit := filepath.Join(dir, "admit.json")
	require.NoError(t, os.WriteFile(admit, []byte(`{"asks":[],"answers":[],"card_digest":null}`), 0o600))
	printed := 0
	for _, c := range set.Cases {
		input := filepath.Join(dir, "input.json")
		require.NoError(t, os.WriteFile(input, c.Input, 0o600))
		args := []string{"--pack", filepath.Join(vectors, filepath.FromSlash(c.Pack)), "--input", input}
		for _, extra := range [][]string{nil, {"--admit", admit}} {
			all := append(append([]string{}, args...), extra...)
			want, wantErr := exec.Command(engine, append([]string{"admission", "evaluate"}, all...)...).Output()
			var got bytes.Buffer
			cmd := dealAdmissionCommand()
			cmd.SetArgs(append([]string{"evaluate"}, all...))
			cmd.SetOut(&got)
			cmd.SetErr(&bytes.Buffer{})
			cmd.SilenceUsage, cmd.SilenceErrors = true, true
			err := cmd.Execute()
			if wantErr != nil {
				assert.Error(t, err, c.Case)
				assert.Empty(t, got.String(), c.Case)
				continue
			}
			require.NoError(t, err, c.Case)
			printed++
			assert.Equal(t, admitNonce.ReplaceAllString(string(want), "${1}N"), admitNonce.ReplaceAllString(got.String(), "${1}N"), c.Case)
		}
	}
	assert.Greater(t, printed, len(set.Cases), "most cases print, with and without the admit file")
}

func TestDealAdmissionEvaluateRefusesWhatItCannotRead(t *testing.T) {
	pack := filepath.Join("..", "..", "..", "..", "vectors", "engine", "admission", "v0", "admission-baseline-1.0.0", "pack-definition.json")
	for want, args := range map[string][]string{
		"--pack is required":                 nil,
		"--pack-id and --digest go together": {"--pack", pack, "--pack-id", "x"},
		"--digest is empty":                  {"--pack", pack, "--digest", ""},
		"--pack: open":                       {"--pack", filepath.Join(t.TempDir(), "none.json")},
		"--admit seals one pack's decision":  {"--pack", pack, "--pack", pack, "--admit", "a.json"},
	} {
		cmd := dealAdmissionCommand()
		cmd.SetArgs(append([]string{"evaluate"}, args...))
		cmd.SetOut(&bytes.Buffer{})
		cmd.SetErr(&bytes.Buffer{})
		cmd.SilenceUsage, cmd.SilenceErrors = true, true
		assert.ErrorContains(t, cmd.Execute(), want)
	}
}

type closedInput struct{}

func (closedInput) Read([]byte) (int, error) { return 0, os.ErrClosed }

func TestDealAdmissionEvaluateDoesNotBlameTheInputForAFailedRead(t *testing.T) {
	pack := filepath.Join("..", "..", "..", "..", "vectors", "engine", "admission", "v0", "admission-baseline-1.0.0", "pack-definition.json")
	cmd := dealAdmissionCommand()
	cmd.SetArgs([]string{"evaluate", "--pack", pack})
	cmd.SetIn(closedInput{})
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	err := cmd.Execute()
	assert.ErrorIs(t, err, os.ErrClosed)
	assert.NotErrorIs(t, err, cli.ErrInput)
}
