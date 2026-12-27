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

const outsideWordVectors = "../../../../testdata/deal-v1/outside-word/records.json"

// An outside party's word (actionstate#3559): the record passes with its
// members, and each broken rule is refused at its stage. The cases are
// written to testdata/deal-v1/outside-word/records.json
// (EB_WRITE_DEAL_V1_VECTORS=1), which the Rust and Python ports replay.
func TestOutsideWordRecords(t *testing.T) {
	type vcase struct {
		Name   string          `json:"name"`
		Record json.RawMessage `json:"record"`
		Valid  bool            `json:"valid"`
		Stage  string          `json:"stage,omitempty"`
		// Decodes says the record reads into the types, checks aside.
		Decodes bool `json:"decodes"`
	}
	hex := "0000000000000000000000000000000000000000000000000000000000000001"
	record := func(mutate func(block, body map[string]any)) json.RawMessage {
		block := map[string]any{"profile": "x-deal-v1", "canonicalization": "jcs", "deal_id": "deal-0123456789abcdef",
			"record_type": "evidence", "at": "2026-11-01T10:00:00Z"}
		body := map[string]any{"source": "email", "verified": false, "role": "bank", "row": "refund", "basis": "email",
			"checked": "sender_signature_checked", "tie": map[string]any{"how": "matched_by_number", "fields": []string{"amount", "reference"}},
			"detail_commitment": hex}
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
	without := func(k string) func(map[string]any, map[string]any) {
		return func(_, body map[string]any) { delete(body, k) }
	}
	cases := []vcase{
		{Name: "a bank's email", Record: record(nil), Valid: true},
		{Name: "a mandate has no row", Record: record(without("row")), Valid: true},
		{Name: "an API answer is the holder's record", Record: record(func(_, b map[string]any) { b["basis"], b["checked"] = "api", "holder_record_only" }), Valid: true},
		{Name: "an API answer read as signed by them", Record: record(func(_, b map[string]any) { b["basis"], b["checked"] = "api", "signed_by_them" }), Stage: StageRecord},
		{Name: "a signed object, signed by them", Record: record(func(_, b map[string]any) { b["basis"], b["checked"] = "signed", "signed_by_them" }), Valid: true},
		{Name: "a signed object on the holder's record only", Record: record(func(_, b map[string]any) { b["basis"], b["checked"] = "signed", "holder_record_only" }), Valid: true},
		{Name: "an email on the holder's record only", Record: record(with("checked", "holder_record_only")), Valid: true},
		{Name: "an email read as signed by them", Record: record(with("checked", "signed_by_them")), Stage: StageRecord},
		{Name: "a signed object read as a sender's signature", Record: record(with("basis", "signed")), Stage: StageRecord},
		{Name: "an API answer read as a sender's signature", Record: record(with("basis", "api")), Stage: StageRecord},
		{Name: "refs", Record: record(func(b, _ map[string]any) {
			b["refs"] = []any{map[string]any{"rel": "about", "type": RecordRef, "digest_alg": DigestAlg, "digest": hex}}
		}), Stage: StageRecord},
		{Name: "verified true", Record: record(with("verified", true)), Stage: StageSchema},
		{Name: "an unknown role", Record: record(with("role", "shop")), Stage: StageSchema},
		{Name: "no checked", Record: record(without("checked")), Stage: StageSchema},
		{Name: "no commitment", Record: record(without("detail_commitment")), Stage: StageSchema},
		{Name: "a matched value in tie", Record: record(with("tie", map[string]any{"how": "matched_by_number", "fields": []string{"R-81"}})), Stage: StageSchema},
		{Name: "v0's email member", Record: record(with("merchant_email", map[string]any{})), Stage: StageSchema},
		{Name: "a namespaced source", Record: record(with("source", "org.example.bank")), Valid: true},
		{Name: "a source over 64", Record: record(with("source", strings.Repeat("a", 65))), Stage: StageSchema},
		{Name: "a counterparty block", Record: record(func(b, _ map[string]any) {
			b["counterparty"] = map[string]any{"fp_alg": "hmac-sha256-deal-key", "ids": map[string]any{"email": hex}}
		}), Stage: StageRecord},
		{Name: "a row that is no row id", Record: record(with("row", "Refund #1")), Stage: StageSchema},
		{Name: "an empty row", Record: record(with("row", "")), Stage: StageSchema},
		{Name: "null fields", Record: record(with("tie", map[string]any{"how": "not_matched", "fields": nil})), Stage: StageSchema},
		{Name: "a null role", Record: record(with("role", nil)), Stage: StageSchema},
		{Name: "a null tie", Record: record(with("tie", nil)), Stage: StageSchema},
		{Name: "a number as basis", Record: record(with("basis", 1)), Stage: StageSchema},
		{Name: "empty refs", Record: record(func(b, _ map[string]any) { b["refs"] = []any{} }), Stage: StageRecord},
	}
	for i, c := range cases {
		_, decodeErr := Decode(c.Record)
		cases[i].Decodes = decodeErr == nil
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
		require.NoError(t, os.MkdirAll("../../../../testdata/deal-v1/outside-word", 0o755))
		require.NoError(t, os.WriteFile(outsideWordVectors, out, 0o644))
	}
	held, err := os.ReadFile(outsideWordVectors)
	require.NoError(t, err)
	assert.JSONEq(t, string(held), string(out), "rewrite with EB_WRITE_DEAL_V1_VECTORS=1")
}

// An outside party's word is not v0's evidence body: it changes a deal's
// details only when its block names a counterparty, as the ports read it.
func TestOutsideWordChangesDetails(t *testing.T) {
	r := Record{Block: Block{RecordType: TypeEvidence}, Body: &OutsideWordBody{}}
	assert.False(t, ChangesDetails(r))
	r.Block.Counterparty = &Counterparty{}
	assert.True(t, ChangesDetails(r))
}
