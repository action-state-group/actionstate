// SPDX-License-Identifier: Apache-2.0

package shelfscript

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestMatchesScript keeps this helper's keys and host parameters equal to the shelf
// script's vectors, which stay in testdata/shelf with the store core.
func TestMatchesScript(t *testing.T) {
	dir, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/action-state-group/capsule-evidence/go").Output()
	require.NoError(t, err)
	raw, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(dir)), "store", "testdata", "shelf", "script.json"))
	require.NoError(t, err)
	var script struct {
		File string            `json:"file"`
		Keys map[string]string `json:"keys"`
		Host struct {
			Operator  string `json:"operator"`
			Originals struct {
				Namespace string `json:"namespace"`
			} `json:"originals"`
			Cadence struct {
				WitnessURL string `json:"witness_url"`
			} `json:"cadence"`
		} `json:"host_parameters"`
	}
	require.NoError(t, json.Unmarshal(raw, &script))
	assert.Equal(t, script.File, FileName)
	assert.Equal(t, script.Host.Operator, Operator)
	assert.Equal(t, script.Host.Originals.Namespace, Namespace)
	assert.Equal(t, script.Host.Cadence.WitnessURL, WitnessURL)
	for name, key := range map[string]ed25519.PrivateKey{"signer": SignerKey, "checkpoint": CheckpointKey, "witness": WitnessKey} {
		assert.Equal(t, script.Keys[name+"_seed"], hex.EncodeToString(key.Seed()), name)
	}
}
