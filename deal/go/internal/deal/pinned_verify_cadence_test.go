// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"testing"
	"testing/cryptotest"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/agent-action-capsule/go/witness"
	"github.com/action-state-group/checkpointed-local-log/go/mmr"
	"github.com/stretchr/testify/require"
)

type pg5VerifyCadenceFixture struct {
	Target               string                `json:"target"`
	DecodeCheckpointCOSE []pg5BytesCase        `json:"decode_checkpoint_cose"`
	ChainLeafFormat      []pg5LeafFormatCase   `json:"chain_leaf_format"`
	JSONUint             []pg5UintCase         `json:"json_uint"`
	DecodeHexList        []pg5HexListCase      `json:"decode_hex_list"`
	ParseProofJSON       []pg5ParsedProofCase  `json:"parse_proof_json"`
	ParseConsistencyJSON []pg5ParsedProofCase  `json:"parse_consistency_json"`
	CadenceChainChecked  []pg5ChainCheckedCase `json:"cadence_chain_checked"`
	CadenceClaim         []pg5CadenceClaimCase `json:"cadence_claim"`
	CLIVerify            []pg5CadenceCLICase   `json:"cli_verify"`
}

type pg5BytesCase struct {
	Name  string `json:"name"`
	Hex   string `json:"hex,omitempty"`
	Error string `json:"error,omitempty"`
}

type pg5LeafFormatCase struct {
	Name   string `json:"name"`
	Format string `json:"format,omitempty"`
	Known  bool   `json:"known"`
}

type pg5UintCase struct {
	Name  string `json:"name"`
	Value uint64 `json:"value,omitempty"`
	Error string `json:"error,omitempty"`
}

type pg5HexListCase struct {
	Name  string   `json:"name"`
	Items []string `json:"items,omitempty"`
	Error string   `json:"error,omitempty"`
}

type pg5ParsedProofCase struct {
	Name   string `json:"name"`
	JCS    string `json:"jcs,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
	Error  string `json:"error,omitempty"`
}

type pg5ChainCheckedCase struct {
	Name            string `json:"name"`
	Finding         string `json:"finding"`
	HasStatement    bool   `json:"has_statement"`
	StatementSHA256 string `json:"statement_sha256,omitempty"`
	WitnessesJCS    string `json:"witnesses_jcs,omitempty"`
}

type pg5CadenceClaimCase struct {
	Name           string `json:"name"`
	Present        bool   `json:"present"`
	ClaimJCS       string `json:"claim_jcs,omitempty"`
	ClaimSHA256    string `json:"claim_sha256,omitempty"`
	ReceiptsJCS    string `json:"receipts_jcs,omitempty"`
	ReceiptsSHA256 string `json:"receipts_sha256,omitempty"`
}

type pg5CadenceCLICase struct {
	Name               string `json:"name"`
	ExitError          bool   `json:"exit_error"`
	ErrorText          string `json:"error_text,omitempty"`
	ReaderWitnessesJCS string `json:"reader_witnesses_jcs,omitempty"`
	ReaderWitnessesSum string `json:"reader_witnesses_sha256,omitempty"`
}

func TestPinnedVerifyCadence(t *testing.T) {
	cryptotest.SetGlobalRandom(t, pg5Seed("TestPinnedVerifyCadence"))

	fix := pg5VerifyCadenceFixture{
		Target: "deal/go/internal/deal/deal_verify_cadence.go",
	}

	// 1. decodeCheckpointCOSE.
	goodB64 := base64.RawURLEncoding.EncodeToString([]byte("signed-checkpoint-sample"))
	for _, tc := range []struct{ name, in string }{
		{"valid_strict_rawurl", goodB64},
		{"empty_ok", ""},
		{"wrapped_lf_refused", goodB64[:4] + "\n" + goodB64[4:]},
		{"wrapped_cr_refused", goodB64 + "\r"},
		{"padded_refused", goodB64 + "=="},
		{"non_canonical_trailing_bits", "QR"},
		{"bad_alphabet_char", "!!!!"},
	} {
		got, err := decodeCheckpointCOSE(tc.in)
		row := pg5BytesCase{Name: tc.name}
		if err != nil {
			row.Error = err.Error()
		} else {
			row.Hex = hex.EncodeToString(got)
		}
		fix.DecodeCheckpointCOSE = append(fix.DecodeCheckpointCOSE, row)
	}

	// 2. chainLeafFormat.
	for _, tc := range []struct {
		name  string
		inner map[string]any
	}{
		{"absent_defaults_cll02", map[string]any{}},
		{"explicit_cll02", map[string]any{"leaf": "cll-02"}},
		{"explicit_mmr01", map[string]any{"leaf": "mmr-profile-01"}},
		{"unknown_name", map[string]any{"leaf": "mmr-profile-99"}},
		{"empty_string", map[string]any{"leaf": ""}},
		{"null_value", map[string]any{"leaf": nil}},
		{"number_value", map[string]any{"leaf": json.Number("1")}},
	} {
		f, ok := chainLeafFormat(tc.inner)
		fix.ChainLeafFormat = append(fix.ChainLeafFormat, pg5LeafFormatCase{Name: tc.name, Format: string(f), Known: ok})
	}

	// 3. JSONUint.
	for _, tc := range []struct {
		name string
		in   any
	}{
		{"json_number_zero", json.Number("0")},
		{"json_number_42", json.Number("42")},
		{"json_number_negative", json.Number("-1")},
		{"json_number_float", json.Number("1.5")},
		{"json_number_non_digit", json.Number("abc")},
		{"float64_zero", float64(0)},
		{"float64_42", float64(42)},
		{"float64_negative", float64(-1)},
		{"float64_fraction", float64(1.25)},
		{"string_refused", "42"},
		{"nil_refused", nil},
	} {
		v, err := JSONUint(tc.in)
		row := pg5UintCase{Name: tc.name}
		if err != nil {
			row.Error = err.Error()
		} else {
			row.Value = v
		}
		fix.JSONUint = append(fix.JSONUint, row)
	}

	// 4. decodeHexList.
	for _, tc := range []struct {
		name string
		in   any
	}{
		{"empty_slice", []any{}},
		{"two_hex_items", []any{"deadbeef", "00112233"}},
		{"nil_returns_empty", nil},
		{"non_string_item_decodes_empty", []any{123}},
		{"bad_hex_error", []any{"deadbeef", "zz"}},
	} {
		got, err := decodeHexList(tc.in)
		row := pg5HexListCase{Name: tc.name}
		if err != nil {
			row.Error = err.Error()
		} else {
			items := make([]string, len(got))
			for i, b := range got {
				items[i] = hex.EncodeToString(b)
			}
			row.Items = items
		}
		fix.DecodeHexList = append(fix.DecodeHexList, row)
	}

	// 5. parseProofJSON.
	for _, tc := range []struct {
		name string
		in   any
	}{
		{
			"valid_multi_item",
			map[string]any{
				"kind": "inclusion", "v": json.Number("1"), "size": json.Number("3"), "leaf_index": json.Number("1"),
				"witness": []any{"aa11", "bb22"}, "peaks_left": []any{"cc33"}, "peaks_right": []any{"dd44"},
			},
		},
		{"not_a_map", "bad"},
		{"bad_v", map[string]any{"v": "x"}},
		{"bad_size", map[string]any{"v": json.Number("1"), "size": "x"}},
		{"bad_leaf_index", map[string]any{"v": json.Number("1"), "size": json.Number("1"), "leaf_index": "x"}},
		{"bad_witness_hex", map[string]any{"v": json.Number("1"), "size": json.Number("1"), "leaf_index": json.Number("0"), "witness": []any{"zz"}}},
		{"bad_peaks_left_hex", map[string]any{"v": json.Number("1"), "size": json.Number("1"), "leaf_index": json.Number("0"), "peaks_left": []any{"zz"}}},
		{"bad_peaks_right_hex", map[string]any{"v": json.Number("1"), "size": json.Number("1"), "leaf_index": json.Number("0"), "peaks_right": []any{"zz"}}},
	} {
		p, err := parseProofJSON(tc.in)
		row := pg5ParsedProofCase{Name: tc.name}
		if err != nil {
			row.Error = err.Error()
		} else {
			row.JCS, row.SHA256 = pg3JCS(t, p)
		}
		fix.ParseProofJSON = append(fix.ParseProofJSON, row)
	}

	// 6. parseConsistencyJSON.
	for _, tc := range []struct {
		name string
		in   any
	}{
		{
			"valid_multi_step",
			map[string]any{
				"kind": "consistency", "v": json.Number("1"), "old_size": json.Number("1"), "new_size": json.Number("3"),
				"old_peaks": []any{"aa11"}, "new_peaks": []any{"bb22"},
				"witness": []any{[]any{"cc33"}, []any{"dd44", "ee55"}},
			},
		},
		{"not_a_map", 99},
		{"bad_v", map[string]any{"v": "x"}},
		{"bad_old_size", map[string]any{"v": json.Number("1"), "old_size": "x"}},
		{"bad_new_size", map[string]any{"v": json.Number("1"), "old_size": json.Number("1"), "new_size": "x"}},
		{"bad_old_peaks_hex", map[string]any{"v": json.Number("1"), "old_size": json.Number("1"), "new_size": json.Number("3"), "old_peaks": []any{"zz"}}},
		{"bad_new_peaks_hex", map[string]any{"v": json.Number("1"), "old_size": json.Number("1"), "new_size": json.Number("3"), "new_peaks": []any{"zz"}}},
		{"bad_witness_step_hex", map[string]any{"v": json.Number("1"), "old_size": json.Number("1"), "new_size": json.Number("3"), "witness": []any{[]any{"aa"}, []any{"zz"}}}},
	} {
		p, err := parseConsistencyJSON(tc.in)
		row := pg5ParsedProofCase{Name: tc.name}
		if err != nil {
			row.Error = err.Error()
		} else {
			row.JCS, row.SHA256 = pg3JCS(t, p)
		}
		fix.ParseConsistencyJSON = append(fix.ParseConsistencyJSON, row)
	}

	// 7. cadenceChainChecked (valid all/part/mmr01/legacy deal_log_id + every single refusal code).
	dealKey := pg3Ed25519Key("vc-deal-key")
	otherKey := pg3Ed25519Key("vc-other-key")
	witKey := pg3Ed25519Key("vc-wit-key")
	strangerWit := pg3Ed25519Key("vc-stranger-wit")

	dealLog := dealLogID(pg5DealA)
	otherLog := dealLogID(pg5DealB)
	cadLog := "deal-cadence/vc-main"

	dealLeaf1 := []byte("vc-deal-leaf-1")
	dealLeaf2 := []byte("vc-deal-leaf-2")
	priorStmt, _, priorSize := pg5SignedCheckpoint(t, dealLog, dealKey, [][]byte{dealLeaf1}, mmr.LeafFormatCLL02, pg5BaseTime)
	curStmt, curTree, curSize := pg5SignedCheckpoint(t, dealLog, dealKey, [][]byte{dealLeaf1, dealLeaf2}, mmr.LeafFormatCLL02, pg5BaseTime.Add(5*time.Minute))
	consProof, err := curTree.ConsistencyProof(priorSize, curSize)
	require.NoError(t, err)

	otherKeyPrior, _, _ := pg5SignedCheckpoint(t, dealLog, otherKey, [][]byte{dealLeaf1}, mmr.LeafFormatCLL02, pg5BaseTime)
	otherLogPrior, _, _ := pg5SignedCheckpoint(t, otherLog, dealKey, [][]byte{dealLeaf1}, mmr.LeafFormatCLL02, pg5BaseTime)

	allCLL02 := pg5BuildCadenceChain(t, "all-cll02", curStmt, nil, nil, dealKey, dealKey, witKey, pg5WitnessURL, cadLog, mmr.LeafFormatCLL02, false, 0, pg5BaseTime.Add(6*time.Minute))
	allMMR01 := pg5BuildCadenceChain(t, "all-mmr01", curStmt, nil, nil, dealKey, dealKey, witKey, pg5WitnessURL, cadLog, mmr.LeafFormatMMR01, true, 3, pg5BaseTime.Add(6*time.Minute))
	partCLL02 := pg5BuildCadenceChain(t, "part-cll02", curStmt, priorStmt, &consProof, dealKey, dealKey, witKey, pg5WitnessURL, cadLog, mmr.LeafFormatCLL02, false, 1, pg5BaseTime.Add(6*time.Minute))
	diffSigner := pg5BuildCadenceChain(t, "diff-signer", curStmt, nil, nil, dealKey, otherKey, witKey, pg5WitnessURL, cadLog, mmr.LeafFormatCLL02, false, 0, pg5BaseTime.Add(6*time.Minute))

	// Helper to build mutated clones cleanly.
	mutChain := func(base map[string]any, fn func(m map[string]any)) map[string]any {
		m := pg5CloneMap(t, base)
		fn(m)
		return m
	}
	tamperCOSE := func(encoded string) string {
		b, dErr := base64.RawURLEncoding.DecodeString(encoded)
		require.NoError(t, dErr)
		b[len(b)-1] ^= 0xff
		return base64.RawURLEncoding.EncodeToString(b)
	}

	legacyDealLogID := mutChain(allCLL02.Chain, func(m map[string]any) {
		m["deal_log_id"] = m["log_id"]
		delete(m, "log_id")
	})
	partBadCOSE := mutChain(partCLL02.Chain, func(m map[string]any) {
		e, ok := m["earlier"].(map[string]any)
		require.True(t, ok)
		cp, ok := e["checkpoint"].(map[string]any)
		require.True(t, ok)
		coseStr, ok := cp["cose"].(string)
		require.True(t, ok)
		cp["cose"] = coseStr[:4] + "\n" + coseStr[4:]
	})
	partBadSig := mutChain(partCLL02.Chain, func(m map[string]any) {
		e, ok := m["earlier"].(map[string]any)
		require.True(t, ok)
		cp, ok := e["checkpoint"].(map[string]any)
		require.True(t, ok)
		coseStr, ok := cp["cose"].(string)
		require.True(t, ok)
		cp["cose"] = tamperCOSE(coseStr)
	})
	partDiffKey := mutChain(partCLL02.Chain, func(m map[string]any) {
		e, ok := m["earlier"].(map[string]any)
		require.True(t, ok)
		cp, ok := e["checkpoint"].(map[string]any)
		require.True(t, ok)
		cp["cose"] = base64.RawURLEncoding.EncodeToString(otherKeyPrior)
	})
	partDiffLog := mutChain(partCLL02.Chain, func(m map[string]any) {
		e, ok := m["earlier"].(map[string]any)
		require.True(t, ok)
		cp, ok := e["checkpoint"].(map[string]any)
		require.True(t, ok)
		cp["cose"] = base64.RawURLEncoding.EncodeToString(otherLogPrior)
	})
	partSameSize := mutChain(partCLL02.Chain, func(m map[string]any) {
		e, ok := m["earlier"].(map[string]any)
		require.True(t, ok)
		cp, ok := e["checkpoint"].(map[string]any)
		require.True(t, ok)
		cp["cose"] = base64.RawURLEncoding.EncodeToString(curStmt)
	})
	partBadProof := mutChain(partCLL02.Chain, func(m map[string]any) {
		e, ok := m["earlier"].(map[string]any)
		require.True(t, ok)
		pr, ok := e["consistency_proof"].(map[string]any)
		require.True(t, ok)
		pr["old_size"] = json.Number("99")
	})
	wrongLogID := mutChain(allCLL02.Chain, func(m map[string]any) { m["log_id"] = otherLog })
	wrongSize := mutChain(allCLL02.Chain, func(m map[string]any) { m["size"] = json.Number("999") })
	indexOutOfRange := mutChain(allCLL02.Chain, func(m map[string]any) { m["index"] = json.Number(pg5UintStr(1 << DealCadenceDepth)) })
	emptySalt := mutChain(allCLL02.Chain, func(m map[string]any) { m["salt"] = "" })
	shortPath := mutChain(allCLL02.Chain, func(m map[string]any) {
		p, ok := m["path"].([]any)
		require.True(t, ok)
		m["path"] = p[:len(p)-1]
	})
	badHexPath := mutChain(allCLL02.Chain, func(m map[string]any) {
		p, ok := m["path"].([]any)
		require.True(t, ok)
		p[0] = "not-32-bytes"
	})
	cadBadCOSE := mutChain(allCLL02.Chain, func(m map[string]any) {
		in, ok := m["cadence"].(map[string]any)
		require.True(t, ok)
		cp, ok := in["checkpoint"].(map[string]any)
		require.True(t, ok)
		cp["cose"] = "bad\ncose"
	})
	cadBadSig := mutChain(allCLL02.Chain, func(m map[string]any) {
		in, ok := m["cadence"].(map[string]any)
		require.True(t, ok)
		cp, ok := in["checkpoint"].(map[string]any)
		require.True(t, ok)
		coseStr, ok := cp["cose"].(string)
		require.True(t, ok)
		cp["cose"] = tamperCOSE(coseStr)
	})
	cadLogMismatch := mutChain(allCLL02.Chain, func(m map[string]any) {
		in, ok := m["cadence"].(map[string]any)
		require.True(t, ok)
		in["log_id"] = "deal-cadence/wrong"
	})
	tamperedPath := mutChain(allCLL02.Chain, func(m map[string]any) {
		p, ok := m["path"].([]any)
		require.True(t, ok)
		p[0] = pg3Hex32("tampered-sibling")
	})
	unknownLeafFmt := mutChain(allCLL02.Chain, func(m map[string]any) {
		in, ok := m["cadence"].(map[string]any)
		require.True(t, ok)
		in["leaf"] = "mmr-profile-99"
	})
	wrongEntryIdx := mutChain(allMMR01.Chain, func(m map[string]any) {
		in, ok := m["cadence"].(map[string]any)
		require.True(t, ok)
		in["entry_index"] = json.Number("0")
	})

	for _, tc := range []struct {
		name  string
		chain map[string]any
		stmt  []byte
	}{
		{"valid_all_cll02", allCLL02.Chain, curStmt},
		{"valid_all_mmr01_entry_index_1", allMMR01.Chain, curStmt},
		{"valid_all_legacy_deal_log_id", legacyDealLogID, curStmt},
		{"valid_part_cll02_consistency", partCLL02.Chain, curStmt},
		{"fail_deal_checkpoint_malformed", allCLL02.Chain, []byte("corrupt-deal-stmt")},
		{"fail_earlier_checkpoint_malformed", partBadCOSE, curStmt},
		{"fail_earlier_checkpoint_signature_invalid", partBadSig, curStmt},
		{"fail_earlier_not_this_deal_diff_key", partDiffKey, curStmt},
		{"fail_earlier_not_this_deal_diff_log", partDiffLog, curStmt},
		{"fail_earlier_not_this_deal_same_size", partSameSize, curStmt},
		{"fail_earlier_not_a_prefix", partBadProof, curStmt},
		{"fail_leaf_wrong_log_id", wrongLogID, curStmt},
		{"fail_leaf_wrong_size", wrongSize, curStmt},
		{"fail_leaf_index_out_of_range", indexOutOfRange, curStmt},
		{"fail_leaf_empty_salt", emptySalt, curStmt},
		{"fail_path_wrong_length", shortPath, curStmt},
		{"fail_path_bad_hex", badHexPath, curStmt},
		{"fail_cadence_checkpoint_malformed", cadBadCOSE, curStmt},
		{"fail_cadence_checkpoint_signature_invalid", cadBadSig, curStmt},
		{"fail_cadence_signer_differs", diffSigner.Chain, curStmt},
		{"fail_cadence_log_id_mismatch", cadLogMismatch, curStmt},
		{"fail_entry_not_included_tampered_path", tamperedPath, curStmt},
		{"fail_entry_not_included_unknown_leaf_format", unknownLeafFmt, curStmt},
		{"fail_entry_not_included_wrong_entry_index", wrongEntryIdx, curStmt},
	} {
		wits, cStmt, finding := cadenceChainChecked(tc.chain, tc.stmt)
		row := pg5ChainCheckedCase{
			Name:         tc.name,
			Finding:      finding,
			HasStatement: cStmt != nil,
		}
		if cStmt != nil {
			row.StatementSHA256 = pg3Hex32("stmt:" + hex.EncodeToString(cStmt))
			// Pin exact SHA-256 of the raw COSE statement bytes.
			jcs, _ := pg3JCS(t, base64.RawURLEncoding.EncodeToString(cStmt))
			_, row.StatementSHA256 = pg3RawJCS(t, []byte(jcs))
		}
		if wits != nil {
			row.WitnessesJCS, _ = pg3JCS(t, wits)
		}
		fix.CadenceChainChecked = append(fix.CadenceChainChecked, row)
	}

	// 8. cadenceClaim (present=false, dealStatement=nil, chain fail, pass/withheld/fail receipts with via="cadence").
	dirTrusted, dirBytes := pg5WitnessDirectory(t, pg5WitnessRow{Name: "w1", Endpoint: pg5WitnessURL, Key: witKey})
	dirWrongKey, _ := pg5WitnessDirectory(t, pg5WitnessRow{Name: "w1", Endpoint: pg5WitnessURL, Key: strangerWit})
	wrapParentExt := func(ch map[string]any) map[string]any {
		return map[string]any{"extensions": map[string]any{DealParentWitnessExtension: pg5ParentWitnessBlock(t, ch)}}
	}
	wrapLegacyExt := func(ch map[string]any) map[string]any {
		return map[string]any{"extensions": map[string]any{DealCadenceExtension: ch}}
	}

	for _, tc := range []struct {
		name        string
		value       map[string]any
		stmt        []byte
		dir         *witness.Directory
		wantPresent bool
		wantStatus  string
	}{
		{"absent_no_extension", map[string]any{}, curStmt, &dirTrusted, false, ""},
		{"absent_legacy_state_pending", wrapLegacyExt(map[string]any{"state": "pending"}), curStmt, &dirTrusted, false, ""},
		{"withheld_nil_deal_statement", wrapParentExt(allCLL02.Chain), nil, &dirTrusted, true, "withheld"},
		{"fail_broken_chain", wrapParentExt(tamperedPath), curStmt, &dirTrusted, true, "fail"},
		{"pass_all_trusted_directory", wrapParentExt(allCLL02.Chain), curStmt, &dirTrusted, true, "pass"},
		{"pass_part_trusted_directory", wrapParentExt(partCLL02.Chain), curStmt, &dirTrusted, true, "pass"},
		{"pass_legacy_cadence_extension", wrapLegacyExt(allCLL02.Chain), curStmt, &dirTrusted, true, "pass"},
		{"withheld_all_nil_directory", wrapParentExt(allCLL02.Chain), curStmt, nil, true, "withheld"},
		{"fail_all_wrong_witness_key", wrapParentExt(allCLL02.Chain), curStmt, &dirWrongKey, true, "fail"},
	} {
		claim, receipts, present := cadenceClaim(tc.value, tc.stmt, tc.dir)
		require.Equal(t, tc.wantPresent, present, tc.name)
		row := pg5CadenceClaimCase{Name: tc.name, Present: present}
		if present {
			require.Equal(t, tc.wantStatus, claim.Status, tc.name+": %v", claim.Findings)
			row.ClaimJCS, row.ClaimSHA256 = pg3JCS(t, claim)
			row.ReceiptsJCS, row.ReceiptsSHA256 = pg3JCS(t, receipts)
		}
		fix.CadenceClaim = append(fix.CadenceClaim, row)
	}

	// 9. Real CLI `deal verify --bundle` pinning ONLY exit, refusal text, and
	// reader_witnesses (cadenceClaim output) — NOT the whole report!
	signerKey := pg3Ed25519Key("vc-cli-signer")
	cliBundle, cliDealStmt, _ := pg5V0BundleForAudience(
		t, "vc-cli", pg5DealA, dealRoleBuyer, dealprofile.AudienceKeep,
		pg5Ed25519Identity(t, signerKey), pg3Pub(signerKey), nil, dealKey, pg5BaseTime,
	)
	cliChain := pg5BuildCadenceChain(
		t, "vc-cli-cad", cliDealStmt, nil, nil, dealKey, dealKey, witKey, pg5WitnessURL,
		cadLog, mmr.LeafFormatCLL02, false, 0, pg5BaseTime.Add(4*time.Minute),
	)
	cliValid := pg5CloneMap(t, cliBundle)
	vExts, ok := cliValid["extensions"].(map[string]any)
	require.True(t, ok)
	vExts[DealParentWitnessExtension] = pg5ParentWitnessBlock(t, cliChain.Chain)

	cliTampered := pg5CloneMap(t, cliValid)
	tExts, ok := cliTampered["extensions"].(map[string]any)
	require.True(t, ok)
	tChain, ok := tExts[DealParentWitnessExtension].(map[string]any)
	require.True(t, ok)
	tPath, ok := tChain["path"].([]any)
	require.True(t, ok)
	tPath[0] = pg3Hex32("cli-tampered-sibling")

	tmpDir := t.TempDir()
	validPath := pg5WriteFile(t, tmpDir, "cadence-valid.json", pg3Marshal(t, cliValid))
	tamperedPathFile := pg5WriteFile(t, tmpDir, "cadence-tampered.json", pg3Marshal(t, cliTampered))
	dirFile := pg5WriteDirFile(t, dirBytes)

	for _, tc := range []struct {
		name       string
		args       []string
		wantErr    bool
		wantStatus string
	}{
		{"cli_valid_with_directory", []string{"verify", "--bundle", validPath, "--witness-directory", dirFile}, false, "pass"},
		{"cli_valid_without_directory", []string{"verify", "--bundle", validPath}, false, "withheld"},
		{"cli_tampered_chain_fails", []string{"verify", "--bundle", tamperedPathFile, "--witness-directory", dirFile}, true, "fail"},
	} {
		out, _, runErr := pg5RunVerifyCLI(t, nil, tc.args...)
		require.Equal(t, tc.wantErr, runErr != nil, tc.name+": %v", runErr)
		report := pg5DecodeJSON(t, []byte(out))
		rw := pg5ExtractClaim(report, "reader_witnesses")
		require.NotNil(t, rw, tc.name+": expected reader_witnesses")
		require.Equal(t, tc.wantStatus, rw["status"], tc.name)
		rwJCS, rwSum := pg3JCS(t, rw)
		row := pg5CadenceCLICase{
			Name:               tc.name,
			ExitError:          runErr != nil,
			ReaderWitnessesJCS: rwJCS,
			ReaderWitnessesSum: rwSum,
		}
		if runErr != nil {
			row.ErrorText = pg3NormPath(runErr.Error(), tmpDir)
		}
		fix.CLIVerify = append(fix.CLIVerify, row)
	}

	pg5Compare(t, "verify_cadence.json", pg3Marshal(t, fix))
}
