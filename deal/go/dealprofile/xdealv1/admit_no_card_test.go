package xdealv1

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// admit-no-card (evidencebook#1715, the retail rules pack design note
// section 8): an admit's card_digest is required and is a digest, or null
// when no card was received. Absent, empty and malformed digests are refused
// at the schema stage, as before. The cases are written to
// testdata/deal-v1/records/admit-no-card.json (EB_WRITE_DEAL_V1_VECTORS=1),
// which the Rust and Python tests read.
func TestAdmitNoCardVectors(t *testing.T) {
	type vcase struct {
		Name   string          `json:"name"`
		Record json.RawMessage `json:"record"`
		Valid  bool            `json:"valid"`
		Stage  string          `json:"stage,omitempty"`
	}
	base := validRecords(t)["admit"]
	cases := []struct {
		name  string
		set   func(b map[string]any)
		valid bool
	}{
		{"a card digest", func(b map[string]any) { b["card_digest"] = strings.Repeat("c", 64) }, true},
		{"null: no card was received", func(b map[string]any) { b["card_digest"] = nil }, true},
		{"absent", func(b map[string]any) { delete(b, "card_digest") }, false},
		{"empty", func(b map[string]any) { b["card_digest"] = "" }, false},
		{"not 64 lowercase hex", func(b map[string]any) { b["card_digest"] = strings.Repeat("C", 64) }, false},
		{"not a string", func(b map[string]any) { b["card_digest"] = 0 }, false},
	}
	var out []vcase
	for _, c := range cases {
		raw := edit(t, base, func(_, b map[string]any) { c.set(b) })
		err := Check(raw)
		v := vcase{Name: c.name, Record: raw, Valid: c.valid}
		if c.valid {
			require.NoError(t, err, c.name)
			// The typed body reads null as a present null and writes it back.
			rec, err := Decode(raw)
			require.NoError(t, err, c.name)
			body := rec.Body.(*AdmitBody)
			assert.True(t, body.CardDigest.Present, c.name)
			assert.Equal(t, c.name == "null: no card was received", body.CardDigest.V == nil, c.name)
		} else {
			require.Error(t, err, c.name)
			assert.Equal(t, StageSchema, stageOf(err), "%s: %v", c.name, err)
			v.Stage = StageSchema
		}
		out = append(out, v)
	}
	got, err := json.MarshalIndent(map[string]any{
		"description": "admit-no-card (evidencebook#1715): an admit's card_digest is required, a digest or null when no card was received; absent, empty and malformed digests are refused; each record passes or is refused at the stage given (Check). Written by dealprofile/xdealv1's TestAdmitNoCardVectors (EB_WRITE_DEAL_V1_VECTORS=1).",
		"cases":       out,
	}, "", "  ")
	require.NoError(t, err)
	got = append(got, '\n')
	path := filepath.Join(vectorDir, "admit-no-card.json")
	if os.Getenv("EB_WRITE_DEAL_V1_VECTORS") == "1" {
		require.NoError(t, os.WriteFile(path, got, 0o644))
		return
	}
	want, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.True(t, bytes.Equal(want, got), "admit-no-card.json differs from this build's; regenerate only for an intended change")
}
