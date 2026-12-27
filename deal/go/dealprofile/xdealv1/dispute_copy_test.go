package xdealv1

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const disclosureYesVectors = "../../../../testdata/deal-v1/dispute-copy/disclosure-yes.json"

// The yes record of a dispute copy (actionstate#3542, PROFILE §10): the
// profile's example passes, and each broken rule is refused at its stage.
// The cases are written to testdata/deal-v1/dispute-copy/disclosure-yes.json
// (EB_WRITE_DEAL_V1_VECTORS=1), which the Rust and Python ports replay.
func TestDisclosureYesRecords(t *testing.T) {
	type vcase struct {
		Name   string          `json:"name"`
		Record json.RawMessage `json:"record"`
		Valid  bool            `json:"valid"`
		Stage  string          `json:"stage,omitempty"`
	}
	d := func(c string) string { return strings.Repeat(c, 64) }
	record := func(mutate func(block, body map[string]any)) json.RawMessage {
		block := map[string]any{"profile": "x-deal-v1", "canonicalization": "jcs", "deal_id": "deal-6a1f0c93b27d4e58",
			"record_type": "disclosure_yes", "at": "2026-11-01T13:00:00Z"}
		body := map[string]any{
			"agreement":       map[string]any{"type": RecordRef, "digest_alg": DigestAlg, "digest": d("a")},
			"reader":          map[string]any{"name": "Card issuer", "key": d("1")},
			"not_other_party": true, "reason": "13.1", "side": "cardholder",
			"pack":             map[string]any{"pack_id": "dispute-readiness", "pack_version": "0.1.0", "definition_digest": d("b")},
			"rulebook_edition": "24 October 2026",
			"checkpoints":      []any{map[string]any{"log_id": "deal/b0", "mmr_size": 3, "root": d("f")}},
			"manifest":         []any{map[string]any{"digest": d("a")}},
			"copy_digest":      d("2"),
		}
		if mutate != nil {
			mutate(block, body)
		}
		raw, err := json.Marshal(map[string]any{"x-deal-v1": block, "body": body})
		require.NoError(t, err)
		return raw
	}
	with := func(k string, v any) func(map[string]any, map[string]any) {
		return func(_, body map[string]any) { body[k] = v }
	}
	block := func(k string, v any) func(map[string]any, map[string]any) {
		return func(b, _ map[string]any) { b[k] = v }
	}
	cases := []vcase{
		{Name: "the reader by key and name", Record: record(nil), Valid: true},
		{Name: "the reader by name only", Record: record(with("reader", map[string]any{"name": "Card issuer"})), Valid: true},
		{Name: "a side the pack of another kind names", Record: record(with("side", "payer")), Valid: true},
		{Name: "no reader", Record: record(with("reader", map[string]any{})), Stage: StageSchema},
		{Name: "an unknown member", Record: record(with("note", "x")), Stage: StageSchema},
		{Name: "no copy digest", Record: record(func(_, b map[string]any) { delete(b, "copy_digest") }), Stage: StageSchema},
		{Name: "the reader may be the other party", Record: record(with("not_other_party", false)), Stage: StageSchema},
		{Name: "an empty manifest", Record: record(with("manifest", []any{})), Stage: StageSchema},
		{Name: "a record twice", Record: record(with("manifest", []any{map[string]any{"digest": d("a")}, map[string]any{"digest": d("a"), "content": true}})), Stage: StageRecord},
		{Name: "no deal id", Record: record(func(b, _ map[string]any) { delete(b, "deal_id") }), Stage: StageRecord},
		{Name: "a seq", Record: record(block("seq", 2)), Stage: StageRecord},
		{Name: "seen", Record: record(block("seen", nil)), Stage: StageRecord},
	}
	for _, c := range cases {
		err := Check(c.Record)
		if c.Valid {
			assert.NoError(t, err, c.Name)
			continue
		}
		var se *StageError
		if assert.True(t, errors.As(err, &se), "%s: %v", c.Name, err) {
			assert.Equal(t, c.Stage, se.Stage, "%s: %v", c.Name, err)
		}
	}
	out, err := json.MarshalIndent(cases, "", "  ")
	require.NoError(t, err)
	out = append(out, '\n')
	if os.Getenv("EB_WRITE_DEAL_V1_VECTORS") == "1" {
		require.NoError(t, os.MkdirAll("../../../../testdata/deal-v1/dispute-copy", 0o755))
		require.NoError(t, os.WriteFile(disclosureYesVectors, out, 0o644))
	}
	held, err := os.ReadFile(disclosureYesVectors)
	require.NoError(t, err)
	assert.JSONEq(t, string(held), string(out), "rewrite with EB_WRITE_DEAL_V1_VECTORS=1")
}

// The yes is not an approval: it changes no detail and authorizes nothing.
func TestDisclosureYesIsInert(t *testing.T) {
	r := Record{Block: Block{RecordType: TypeDisclosureYes}, Body: &DisclosureYesBody{}}
	assert.False(t, ChangesDetails(r))
	assert.Equal(t, PlacementJournal, PlacementOf(r))
}
