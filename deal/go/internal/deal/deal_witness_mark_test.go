package deal

import (
	"encoding/json"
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
