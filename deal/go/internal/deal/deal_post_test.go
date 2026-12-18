package deal

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// Helpers for the x-deal-v0 sale tests: a listing's posting input, and the
// profile checker (check_profile.py) run on exports.

const listingText = "Example bicycle, ridden twice, no scratches. Asking $1,900."

func postingJSON(text, platform string, classes ...string) string {
	raw, _ := json.Marshal(map[string]any{"text": text, "classes": append([]string{}, classes...), "platform": platform})
	return string(raw)
}

// runProfileChecker runs the profile checker on the given exports.
func runProfileChecker(t *testing.T, paths ...string) (string, error) {
	t.Helper()
	python := profilePython(t)
	if python == "" {
		t.Skip("python3 not available")
	}
	out, err := exec.Command(python, append([]string{dealProfileDir + "/check_profile.py"}, paths...)...).CombinedOutput()
	return string(out), err
}

func writeRecords(t *testing.T, recs []map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(recs)
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "records.json")
	require.NoError(t, os.WriteFile(path, raw, 0o600))
	return path
}
