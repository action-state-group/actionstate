// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/require"
)

type pg4PayloadHashFixture struct {
	Target           string                    `json:"target"`
	ShortID          []pg4StringCase           `json:"short_id"`
	ListedTwiceEntry []pg4ListedTwiceEntryCase `json:"listed_twice_entry"`
	KeyTwice         []pg4KeyTwiceCase         `json:"key_twice"`
	PageBundle       []pg4PageBundleCase       `json:"page_bundle"`
	ListedTwice      []pg4KeyTwiceCase         `json:"listed_twice"`
	PayloadsEntry    []pg4PayloadsEntryCase    `json:"payloads_entry"`
}

type pg4ListedTwiceEntryCase struct {
	Name     string `json:"name"`
	EntryJCS string `json:"entry_jcs"`
	ClaimJCS string `json:"claim_jcs"`
}

type pg4KeyTwiceCase struct {
	Name  string `json:"name"`
	Found bool   `json:"found"`
	Key   string `json:"key"`
}

type pg4PageBundleCase struct {
	Name   string `json:"name"`
	Nil    bool   `json:"nil"`
	Output string `json:"output,omitempty"`
}

type pg4PayloadsEntryCase struct {
	Name        string `json:"name"`
	EntryJCS    string `json:"entry_jcs"`
	EntrySHA256 string `json:"entry_sha256"`
	ClaimsJCS   string `json:"claims_jcs"`
}

func TestPinnedPayloadHash(t *testing.T) {
	fix := pg4PayloadHashFixture{
		Target: "deal/go/internal/deal/deal_payload_hash.go",
	}

	// 1. shortID.
	dig64 := pg4Hex32("payload-sample")
	for _, tc := range []struct{ name, id string }{
		{"hex_64_truncated_to_8", dig64},
		{"short_id_unchanged", "rec-1"},
		{"empty_unchanged", ""},
		{"len_63_unchanged", dig64[:63]},
		{"len_65_unchanged", dig64 + "a"},
	} {
		fix.ShortID = append(fix.ShortID, pg4StringCase{Name: tc.name, Value: shortID(tc.id)})
	}

	// 2. listedTwiceEntry.
	for _, tc := range []struct{ name, key string }{
		{"digest_key", dig64},
		{"non_digest_extensions", "extensions"},
		{"non_digest_deal_id", "deal-1"},
		{"empty_key", ""},
		{"uppercase_64_hex_not_digest_name", strings.ToUpper(dig64)},
	} {
		entry, claim := listedTwiceEntry(tc.key)
		eJCS, _ := pg4JCS(t, entry)
		cJCS, _ := pg4JCS(t, claim)
		fix.ListedTwiceEntry = append(fix.ListedTwiceEntry, pg4ListedTwiceEntryCase{Name: tc.name, EntryJCS: eJCS, ClaimJCS: cJCS})
	}

	// 3. keyTwice.
	for _, tc := range []struct{ name, raw string }{
		{"unique_nested", `{"a":1,"b":[{"c":2,"d":3}]}`},
		{"duplicate_top_level", `{"extensions":{},"extensions":{}}`},
		{"duplicate_nested_object", `{"a":{"x":1,"x":2}}`},
		{"duplicate_in_array_object", `{"records":[{"bundle":{"extensions":{"evidencebook/payloads":{},"evidencebook/payloads":{}}}}]}`},
		{"duplicate_empty_key", `{"a":{"":1,"":2}}`},
		{"duplicate_digest_key", `{"` + dig64 + `":"e30","` + dig64 + `":"e30"}`},
		{"same_key_in_sibling_objects_ok", `{"a":{"k":1},"b":{"k":2}}`},
		{"invalid_json", `{bad`},
	} {
		k, found := keyTwice([]byte(tc.raw))
		fix.KeyTwice = append(fix.KeyTwice, pg4KeyTwiceCase{Name: tc.name, Found: found, Key: k})
	}

	// 4. pageBundle & scriptType.
	deflateB64 := func(s string) string {
		var buf bytes.Buffer
		w, err := flate.NewWriter(&buf, flate.BestCompression)
		require.NoError(t, err)
		_, err = w.Write([]byte(s))
		require.NoError(t, err)
		require.NoError(t, w.Close())
		return base64.StdEncoding.EncodeToString(buf.Bytes())
	}
	packedBody := `{"packed":true,"k":1}`
	for _, tc := range []struct{ name, html string }{
		{"plain_json_script", `<!doctype html><script type="application/json">{"a":1}</script>`},
		{"uppercase_script_type", `<!doctype html><script type="APPLICATION/JSON">{"a":2}</script>`},
		{"packed_deflate_script", `<!doctype html><script type="application/x-aac-bundle-deflate">` + deflateB64(packedBody) + `</script>`},
		{"packed_bad_base64_nil", `<!doctype html><script type="application/x-aac-bundle-deflate">!!!not-b64!!!</script>`},
		{"packed_bad_deflate_nil", `<!doctype html><script type="application/x-aac-bundle-deflate">` + base64.StdEncoding.EncodeToString([]byte("not-deflate")) + `</script>`},
		{"template_script_ignored", `<!doctype html><template><script type="application/json">{"ignored":1}</script></template><script type="application/json">{"real":1}</script>`},
		{"two_bundle_scripts_nil", `<!doctype html><script type="application/json">{"a":1}</script><script type="application/json">{"b":2}</script>`},
		{"non_bundle_ld_json_ignored", `<!doctype html><script type="application/ld+json">{"x":1,"x":2}</script><script type="application/json">{"ok":true}</script>`},
		{"plain_script_without_type_ignored", `<!doctype html><script>var x = 1;</script><script id="b" type="application/json">{"ok":2}</script>`},
		{"duplicate_type_attr_uses_first", `<!doctype html><script type="application/json" type="application/x-aac-bundle-deflate">{"first":1}</script>`},
		{"empty_script_nil", `<!doctype html><script type="application/json"></script>`},
		{"no_bundle_script_nil", `<!doctype html><p>plain page</p>`},
	} {
		got := pageBundle([]byte(tc.html))
		fix.PageBundle = append(fix.PageBundle, pg4PageBundleCase{
			Name:   tc.name,
			Nil:    got == nil,
			Output: string(got),
		})
	}

	// 5. listedTwice (files on disk: JSON, BOM+HTML plain, HTML packed, missing).
	dir := t.TempDir()
	dupJSON := `{"` + dig64 + `":"e30","` + dig64 + `":"e30"}`
	for _, tc := range []struct {
		name    string
		content []byte
		missing bool
	}{
		{"missing_file", nil, true},
		{"clean_json", []byte(`{"extensions":{"evidencebook/payloads":{"` + dig64 + `":"e30"}}}`), false},
		{"dup_digest_json", []byte(dupJSON), false},
		{"bom_html_plain_dup", append([]byte("\ufeff"), []byte(`  <!doctype html><script type="application/json">`+dupJSON+`</script>`)...), false},
		{"html_packed_dup", []byte(`<!doctype html><script type="application/x-aac-bundle-deflate">` + deflateB64(dupJSON) + `</script>`), false},
		{"html_clean_with_dup_in_ld_json", []byte(`<!doctype html><script type="application/ld+json">` + dupJSON + `</script><script type="application/json">{"ok":1}</script>`), false},
	} {
		p := filepath.Join(dir, tc.name)
		if !tc.missing {
			pg4WriteTempFile(t, dir, tc.name, tc.content)
		}
		k, found := listedTwice(p)
		fix.ListedTwice = append(fix.ListedTwice, pg4KeyTwiceCase{Name: tc.name, Found: found, Key: k})
	}

	// 6. payloadsEntry.
	p1 := []byte(`{"step":1}`)
	d1 := cli.BytesDigest(p1)
	b1 := base64.RawURLEncoding.EncodeToString(p1)

	p2 := []byte(`{"step":2}`)
	d2 := cli.BytesDigest(p2)
	b2 := base64.RawURLEncoding.EncodeToString(p2)

	pExtra := []byte(`{"extra":true}`)
	dExtra := cli.BytesDigest(pExtra)
	bExtra := base64.RawURLEncoding.EncodeToString(pExtra)

	// Two-byte payload "{}" encodes as "e30" (raw), "e30=" (padded), and "e31"
	// (non-zero trailing pad bit that non-strict RawURLEncoding decodes to "{}").
	pPad := []byte(`{}`)
	dPad := cli.BytesDigest(pPad)

	recID1 := pg4Hex32("rec-1")
	recID2 := pg4Hex32("rec-2")
	orphanRecID := pg4Hex32("rec-orphan")

	for _, tc := range []struct {
		name  string
		value map[string]any
	}{
		{
			"pass_committed_via_header",
			map[string]any{
				"records":    []any{map[string]any{"capsule_id": recID1, "evidence_record_header": map[string]any{"payload_commitments": []any{d1}}}},
				"extensions": map[string]any{evidencebook.ExtensionPayloads: map[string]any{d1: b1}},
			},
		},
		{
			"pass_committed_via_disclosure",
			map[string]any{
				"records":     []any{map[string]any{"capsule_id": recID2}},
				"disclosures": map[string]any{recID2: map[string]any{"agent_input": map[string]any{"payload_commitments": []any{d2}}}},
				"extensions":  map[string]any{evidencebook.ExtensionPayloads: map[string]any{d2: b2}},
			},
		},
		{
			"pass_withheld_payload_missing_from_extension",
			map[string]any{
				"records":    []any{map[string]any{"capsule_id": recID1, "evidence_record_header": map[string]any{"payload_commitments": []any{d1}}}},
				"extensions": map[string]any{evidencebook.ExtensionPayloads: map[string]any{}},
			},
		},
		{
			"unclaimed_when_disclosure_orphan_record_not_held",
			map[string]any{
				"records":     []any{},
				"disclosures": map[string]any{orphanRecID: map[string]any{"agent_input": map[string]any{"payload_commitments": []any{d1}}}},
				"extensions":  map[string]any{evidencebook.ExtensionPayloads: map[string]any{d1: b1}},
			},
		},
		{
			"fail_missing_payloads_extension",
			map[string]any{
				"records":    []any{},
				"extensions": map[string]any{},
			},
		},
		{
			"fail_payloads_extension_not_map",
			map[string]any{
				"records":    []any{},
				"extensions": map[string]any{evidencebook.ExtensionPayloads: "corrupt"},
			},
		},
		{
			"fail_committed_payload_tampered_bytes",
			map[string]any{
				"records":    []any{map[string]any{"capsule_id": recID1, "evidence_record_header": map[string]any{"payload_commitments": []any{d1}}}},
				"extensions": map[string]any{evidencebook.ExtensionPayloads: map[string]any{d1: b2}},
			},
		},
		{
			"fail_committed_payload_padded_base64",
			map[string]any{
				"records":    []any{map[string]any{"capsule_id": recID1, "evidence_record_header": map[string]any{"payload_commitments": []any{dPad}}}},
				"extensions": map[string]any{evidencebook.ExtensionPayloads: map[string]any{dPad: "e30="}},
			},
		},
		{
			"fail_committed_payload_nonstrict_base64",
			map[string]any{
				"records":    []any{map[string]any{"capsule_id": recID1, "evidence_record_header": map[string]any{"payload_commitments": []any{dPad}}}},
				"extensions": map[string]any{evidencebook.ExtensionPayloads: map[string]any{dPad: "e31"}},
			},
		},
		{
			"fail_committed_payload_newline_in_base64",
			map[string]any{
				"records":    []any{map[string]any{"capsule_id": recID1, "evidence_record_header": map[string]any{"payload_commitments": []any{d1}}}},
				"extensions": map[string]any{evidencebook.ExtensionPayloads: map[string]any{d1: b1 + "\n"}},
			},
		},
		{
			"fail_committed_payload_non_string",
			map[string]any{
				"records":    []any{map[string]any{"capsule_id": recID1, "evidence_record_header": map[string]any{"payload_commitments": []any{d1}}}},
				"extensions": map[string]any{evidencebook.ExtensionPayloads: map[string]any{d1: 7}},
			},
		},
		{
			"fail_uncommitted_payload_bad_hash",
			map[string]any{
				"records":    []any{},
				"extensions": map[string]any{evidencebook.ExtensionPayloads: map[string]any{d1: b2}},
			},
		},
		{
			"fail_and_unclaimed_ordering",
			map[string]any{
				"records":    []any{map[string]any{"capsule_id": recID1, "evidence_record_header": map[string]any{"payload_commitments": []any{d1}}}},
				"extensions": map[string]any{evidencebook.ExtensionPayloads: map[string]any{d1: b2, dExtra: bExtra}},
			},
		},
	} {
		entry, claims := payloadsEntry(tc.value)
		eJCS, eSum := pg4JCS(t, entry)
		cJCS, _ := pg4JCS(t, claims)
		fix.PayloadsEntry = append(fix.PayloadsEntry, pg4PayloadsEntryCase{
			Name:        tc.name,
			EntryJCS:    eJCS,
			EntrySHA256: eSum,
			ClaimsJCS:   cJCS,
		})
	}

	pg4Compare(t, "payload_hash.json", pg4Marshal(t, fix))
}
