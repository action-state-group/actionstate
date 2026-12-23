package deal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/agent-action-capsule/go/witness"
)

// The shown name of our own witness is decided by the row's key alone, and
// travels in witness_name beside witness, which keeps the row's name.
func TestOwnWitnessNameIsDecidedByTheRowsKey(t *testing.T) {
	other := strings.Repeat("a1", 32)
	for name, c := range map[string]struct {
		keys []string
		ours bool
	}{
		"our key":            {[]string{DealDefaultWitnessKey}, true},
		"our key upper case": {[]string{strings.ToUpper(DealDefaultWitnessKey)}, true},
		"another key":        {[]string{other}, false},
		"ours and another":   {[]string{DealDefaultWitnessKey, other}, false},
		"no key":             {nil, false},
	} {
		row := map[string]any{"name": "w.example", "endpoint": "https://w.example", "key_ids": c.keys, "public_keys": []string{}, "own_witness": true, "own_witness_domain": "w.example"}
		raw, err := json.Marshal(map[string]any{"witnesses": []any{row}})
		require.NoError(t, err)
		rows := decodeWitnessRows(raw)
		dir, err := witness.ParseDirectory(raw)
		require.NoError(t, err)
		members, ok := rows.rowMembers(&dir, "https://w.example")
		require.True(t, ok, name)
		assert.Equal(t, "w.example", members["witness"], name)
		assert.Equal(t, "w.example", members["own_witness_domain"], name)
		if c.ours {
			assert.Equal(t, ownWitnessName, members["witness_name"], name)
		} else {
			assert.NotContains(t, members, "witness_name", name)
		}
	}
}

// The directory written for pinned witnesses marks a row as ours only when
// every key it lists is our hosted witness's.
func TestPinnedDirectoryMarksOurWitnessByKey(t *testing.T) {
	ours, theirs := "https://ours.example:8443", "https://theirs.example"
	raw, err := directoryJSONOf([][2]string{{ours, DealDefaultWitnessKey}, {theirs, strings.Repeat("a1", 32)}})
	require.NoError(t, err)
	var got struct {
		Witnesses []map[string]any `json:"witnesses"`
	}
	require.NoError(t, json.Unmarshal(raw, &got))
	require.Len(t, got.Witnesses, 2)
	for _, row := range got.Witnesses {
		if row["endpoint"] == ours {
			assert.Equal(t, true, row["own_witness"])
			assert.Equal(t, "ours.example", row["own_witness_domain"], "the domain carries no port")
		} else {
			assert.NotContains(t, row, "own_witness")
		}
	}
}

// The page, in a browser, names our own witness by witness_name where the
// directory row's name is its host (CAPSULECTL_CHROME).
func TestV1ReportPageNamesOurWitness(t *testing.T) {
	binary := os.Getenv("CAPSULECTL_CHROME")
	if binary == "" {
		t.Skip("CAPSULECTL_CHROME is not set")
	}
	usePluginVerify(t)
	keep, err := os.ReadFile(filepath.Join(witnessedVectors, "keep.json"))
	require.NoError(t, err)
	proof, err := readStampProof(filepath.Join(witnessedVectors, "proof.json"))
	require.NoError(t, err)
	const host = "witness.agentactioncapsule.org"
	dir := filepath.Join(t.TempDir(), "witnesses.json")
	// The vectors' directory, its row named by its host.
	raw, err := os.ReadFile(filepath.Join(witnessedVectors, "witnesses.json"))
	require.NoError(t, err)
	raw = []byte(strings.Replace(string(raw), `"name":"Action State's witness"`, `"name":"`+host+`"`, 1))
	require.NoError(t, os.WriteFile(dir, raw, 0o600))
	page, err := v1ReportPage(t.Context(), keep, "capsulectl deal verify --bundle receipt.html", proof, dir, nil, false, true, nil, false, nil)
	require.NoError(t, err)
	witnessed := v1EntryOf(t, pageVerifyReport(t, page))["witnessed"].(map[string]any)
	assert.Equal(t, host, witnessed["witness"])
	assert.Equal(t, ownWitnessName, witnessed["witness_name"])

	file := filepath.Join(t.TempDir(), "receipt.html")
	require.NoError(t, os.WriteFile(file, page, 0o600))
	t.Setenv("TZ", "UTC")
	chrome := startHeadlessChrome(t, binary)
	opened := chrome.open(t, "file://"+file, presentationViews[1])
	var text string
	opened.eval(t, `document.getElementById("app").textContent`, &text)
	assert.Contains(t, text, ownWitnessName)
}
