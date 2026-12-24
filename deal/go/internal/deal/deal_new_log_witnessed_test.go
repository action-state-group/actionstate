package deal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A copy whose deal log and cadence log are both in the mmr-profile-01 leaf
// format, as a later release writes them, verifies with its witness. The chain
// is checked in the format it names: without the name, or under a name this
// verifier does not know, its cadence entry is not shown to be included.
func TestAWitnessedCopyOverNewLogsVerifies(t *testing.T) {
	const dir = "testdata/new-log-witnessed/"
	result, err := verifyWithDirectory(t, dir+"bundle.json", dir+"directory.json")
	require.NoError(t, err)
	assert.Equal(t, "VALID", result["verdict"])
	status, findings := bundleWitnesses(result)
	assert.Equal(t, "pass", status, findings)

	for name, edit := range map[string]func(parent map[string]any){
		"no name":         func(parent map[string]any) { delete(parent, "leaf") },
		"the older name":  func(parent map[string]any) { parent["leaf"] = "cll-02" },
		"an unknown name": func(parent map[string]any) { parent["leaf"] = "mmr-profile-02" },
	} {
		t.Run(name, func(t *testing.T) {
			var bundle map[string]any
			require.NoError(t, json.Unmarshal(mustRead(t, dir+"bundle.json"), &bundle))
			parent := bundle["extensions"].(map[string]any)[DealParentWitnessExtension].(map[string]any)["parent"].(map[string]any)
			require.Equal(t, "mmr-profile-01", parent["leaf"])
			edit(parent)
			raw, err := json.Marshal(bundle)
			require.NoError(t, err)
			path := filepath.Join(t.TempDir(), "edited.json")
			require.NoError(t, os.WriteFile(path, raw, 0o600))
			result, _ := verifyWithDirectory(t, path, dir+"directory.json")
			status, findings := bundleWitnesses(result)
			assert.Equal(t, "fail", status)
			assert.Contains(t, findings, "cadence_entry_not_included")
		})
	}
}
