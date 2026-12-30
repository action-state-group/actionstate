// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"testing"
	"testing/cryptotest"
	"time"

	"github.com/action-state-group/checkpointed-local-log/go/checkpoint"
	"github.com/stretchr/testify/require"
)

// Group 7 (4/5): pinned-bytes tests for deal_registered_only.go, targeting the
// paths not fixed by existing tests (audit survivors RO01, RO03, RO04, RO07, RO08).
// Zero wall-clock or random dependency: all bytes are 100% deterministic.

type pg7RegisteredOnlyFixture struct {
	ReceiptsAssertContinuity []pg7BoolCase            `json:"receipts_assert_continuity"`
	ChainAssertsContinuity   []pg7BoolCase            `json:"chain_asserts_continuity"`
	RegisteredOnly           []pg7RegisteredOnlyCase  `json:"registered_only"`
	MarkCopyReceipts         []pg7MarkCopyReceiptsRow `json:"mark_copy_receipts"`
	UnmarshalUseNumber       []pg7UseNumberCase       `json:"unmarshal_use_number"`
}

type pg7BoolCase struct {
	Name string `json:"name"`
	Got  bool   `json:"got"`
}

type pg7RegisteredOnlyCase struct {
	Name   string        `json:"name"`
	JCS    string        `json:"jcs,omitempty"`
	Digest string        `json:"digest,omitempty"`
	Err    *pg7ErrRecord `json:"err,omitempty"`
}

type pg7MarkCopyReceiptsRow struct {
	Name              string        `json:"name"`
	Marked            bool          `json:"marked"`
	State             string        `json:"state,omitempty"`
	ChainCount        int           `json:"chain_count"`
	OwnCount          int           `json:"own_count"`
	ChainEntriesJCS   string        `json:"chain_entries_jcs,omitempty"`
	OwnEntriesJCS     string        `json:"own_entries_jcs,omitempty"`
	ProducerExtrasJCS string        `json:"producer_extras_jcs,omitempty"`
	Err               *pg7ErrRecord `json:"err,omitempty"`
}

type pg7UseNumberCase struct {
	Name        string        `json:"name"`
	IsNumber    bool          `json:"is_number"`
	NumString   string        `json:"num_string,omitempty"`
	ReturnedNil *bool         `json:"returned_nil,omitempty"`
	ReturnedJCS string        `json:"returned_jcs,omitempty"`
	Err         *pg7ErrRecord `json:"err,omitempty"`
}

type pg7ROReceiptEntry struct {
	TSURL      string      `json:"ts_url"`
	EntryHash  string      `json:"entry_hash"`
	ReceiptB64 string      `json:"receipt_b64"`
	LeafIndex  string      `json:"leaf_index"`
	TreeSize   json.Number `json:"tree_size"`
}

func TestPinnedRegisteredOnly(t *testing.T) {
	pg7IsolateEnv(t)
	cryptotest.SetGlobalRandom(t, 7400)
	ctx := t.Context()
	var out pg7RegisteredOnlyFixture

	party := newPG7V0Party(t, "pg7-ro", true)
	events := party.openV0Deal(pg7DealID)
	keepRaw := party.buildKeepBundle(pg7DealID, events)
	var keepMap map[string]any
	pg7UnmarshalStrict(t, keepRaw, &keepMap)
	require.True(t, pgSharedCheckBundleCheckpointTimes(t, keepMap).Equal(pg7BaseTime))

	cpObj, ok := keepMap["checkpoint"].(map[string]any)
	require.True(t, ok)
	coseB64, ok := cpObj["cose"].(string)
	require.True(t, ok)
	stmt, err := base64.RawURLEncoding.DecodeString(coseB64)
	require.NoError(t, err)
	rec, err := checkpoint.ParseRecord(stmt)
	require.NoError(t, err)
	entry, err := rec.EntryHash()
	require.NoError(t, err)

	strangerKey := pg7Key("pg7-ro-stranger")
	at := pg7BaseTime.Add(15 * time.Minute)
	dir, err := pinnedWitnessDirectory(party.session.p)
	require.NoError(t, err)

	makeReceiptEntry := func(receiptBytes []byte) pg7ROReceiptEntry {
		return pg7ROReceiptEntry{
			TSURL:      pg7WitnessURL,
			EntryHash:  hex.EncodeToString(entry),
			ReceiptB64: base64.StdEncoding.EncodeToString(receiptBytes),
			LeafIndex:  "0",
			TreeSize:   json.Number("1"),
		}
	}
	toAnySlice := func(entries []pg7ROReceiptEntry) []any {
		raw, mErr := json.Marshal(entries)
		require.NoError(t, mErr)
		var list []any
		pg7UnmarshalStrict(t, raw, &list)
		return list
	}

	assertedEntry := makeReceiptEntry(pg7MintReceipt(t, entry, party.witnessKey, at, stmt, false))
	noContinuityEntry := makeReceiptEntry(pg7MintReceipt(t, entry, party.witnessKey, at, nil, true))
	forgedEntry := makeReceiptEntry(pg7MintReceipt(t, entry, strangerKey, at, stmt, false))

	// 1. receiptsAssertContinuity (closes RO01: StatusFail must return false even though Continuity != ContinuityNotAsserted).
	out.ReceiptsAssertContinuity = append(out.ReceiptsAssertContinuity,
		pg7BoolCase{Name: "pass_with_continuity", Got: receiptsAssertContinuity(toAnySlice([]pg7ROReceiptEntry{assertedEntry}), stmt, dir)},
		pg7BoolCase{Name: "pass_without_continuity", Got: receiptsAssertContinuity(toAnySlice([]pg7ROReceiptEntry{noContinuityEntry}), stmt, dir)},
		pg7BoolCase{Name: "fail_stranger_key", Got: receiptsAssertContinuity(toAnySlice([]pg7ROReceiptEntry{forgedEntry}), stmt, dir)},
		pg7BoolCase{Name: "mixed_fail_and_pass_with_continuity", Got: receiptsAssertContinuity(toAnySlice([]pg7ROReceiptEntry{forgedEntry, assertedEntry}), stmt, dir)},
		pg7BoolCase{Name: "bad_statement_bytes", Got: receiptsAssertContinuity(toAnySlice([]pg7ROReceiptEntry{assertedEntry}), []byte("not-cose"), dir)},
		pg7BoolCase{Name: "empty_entries", Got: receiptsAssertContinuity([]any{}, stmt, dir)},
	)

	// 2. chainAssertsContinuity (exercises unmarshalUseNumber & error branches, closes RO03).
	type pg7ROChainCP struct {
		Cose string `json:"cose"`
	}
	type pg7ROChainInner struct {
		Checkpoint pg7ROChainCP        `json:"checkpoint"`
		Witnesses  []pg7ROReceiptEntry `json:"witnesses,omitempty"`
	}
	type pg7ROChainRest struct {
		State   string `json:"state"`
		Cadence string `json:"cadence"`
	}
	type pg7ROChainDoc struct {
		State   string          `json:"state"`
		Extent  string          `json:"extent"`
		Cadence pg7ROChainInner `json:"cadence"`
		Rest    *pg7ROChainRest `json:"rest,omitempty"`
	}
	chainJSON := func(cose string, entries []pg7ROReceiptEntry, extent string, rest *pg7ROChainRest) []byte {
		raw, mErr := json.Marshal(pg7ROChainDoc{
			State:   "witnessed",
			Extent:  extent,
			Cadence: pg7ROChainInner{Checkpoint: pg7ROChainCP{Cose: cose}, Witnesses: entries},
			Rest:    rest,
		})
		require.NoError(t, mErr)
		return raw
	}
	runChainAssert := func(name string, raw []byte) {
		var m map[string]any
		pg7UnmarshalStrict(t, raw, &m)
		out.ChainAssertsContinuity = append(out.ChainAssertsContinuity, pg7BoolCase{
			Name: name, Got: chainAssertsContinuity(m, dir),
		})
	}
	runChainAssert("chain_asserted", chainJSON(coseB64, []pg7ROReceiptEntry{assertedEntry}, "all", nil))
	runChainAssert("chain_no_continuity", chainJSON(coseB64, []pg7ROReceiptEntry{noContinuityEntry}, "all", nil))
	runChainAssert("chain_forged", chainJSON(coseB64, []pg7ROReceiptEntry{forgedEntry}, "all", nil))
	runChainAssert("chain_bad_cose_base64", chainJSON("%%%bad%%%", []pg7ROReceiptEntry{assertedEntry}, "all", nil))
	runChainAssert("chain_missing_witnesses", chainJSON(coseB64, nil, "all", nil))

	// 3. registeredOnly: non-witnessed passthrough WITHOUT a witness configured
	// (closes RO04 — proves early state != "witnessed" skips pinnedWitnessDirectory!).
	noWitParty := newPG7V0Party(t, "pg7-ro-nowit", false)
	for _, st := range []string{"scheduled", "pending", "unverified", "not_configured"} {
		in := map[string]any{"state": st, "extra": "kept"}
		got, rErr := noWitParty.session.registeredOnly(ctx, noWitParty.session.p, in)
		require.NoError(t, rErr)
		jcs, dig := pg7JCS(t, got)
		out.RegisteredOnly = append(out.RegisteredOnly, pg7RegisteredOnlyCase{
			Name: "passthrough_" + st + "_without_witness_profile", JCS: jcs, Digest: dig,
		})
	}

	for _, tc := range []struct {
		name string
		raw  []byte
	}{
		{"witnessed_asserted_unchanged", chainJSON(coseB64, []pg7ROReceiptEntry{assertedEntry}, "all", nil)},
		{"witnessed_no_continuity_all", chainJSON(coseB64, []pg7ROReceiptEntry{noContinuityEntry}, "all", nil)},
		{"witnessed_no_continuity_part_returns_rest", chainJSON(coseB64, []pg7ROReceiptEntry{noContinuityEntry}, "part", &pg7ROChainRest{State: "scheduled", Cadence: "hourly"})},
	} {
		var in map[string]any
		pg7UnmarshalStrict(t, tc.raw, &in)
		got, rErr := party.session.registeredOnly(ctx, party.session.p, in)
		require.NoError(t, rErr, tc.name)
		jcs, dig := pg7JCS(t, got)
		out.RegisteredOnly = append(out.RegisteredOnly, pg7RegisteredOnlyCase{
			Name: tc.name, JCS: jcs, Digest: dig,
		})
	}

	// 4. markCopyReceipts (closes RO07: chain vs own separation; closes RO08: all-valid returns unmarked producer).
	runMark := func(name string, ownReceipts []pg7ROReceiptEntry, chainReceipts []pg7ROReceiptEntry, chainExtentPart bool) {
		var b map[string]any
		pg7UnmarshalStrict(t, keepRaw, &b)
		cp, cpOK := b["checkpoint"].(map[string]any)
		require.True(t, cpOK)
		if ownReceipts != nil {
			cp["witnesses"] = toAnySlice(ownReceipts)
		}
		if chainReceipts != nil {
			chainBlock := map[string]any{
				"parent": map[string]any{
					"checkpoint": map[string]any{"cose": coseB64},
					"witnesses":  toAnySlice(chainReceipts),
				},
			}
			if chainExtentPart {
				chainBlock["earlier"] = map[string]any{}
			}
			b["extensions"] = map[string]any{DealParentWitnessExtension: chainBlock}
		}
		producer := map[string]any{"state": "scheduled", "tag": "keep-me"}
		got, mErr := party.session.markCopyReceipts(b, producer)
		if mErr != nil {
			out.MarkCopyReceipts = append(out.MarkCopyReceipts, pg7MarkCopyReceiptsRow{
				Name: name, Err: pg7ErrOf(mErr, ""),
			})
			return
		}
		rawMark, hasMark := got[copyReceiptsKey]
		row := pg7MarkCopyReceiptsRow{Name: name, Marked: hasMark}
		extras := map[string]any{}
		for k, v := range got {
			if k != copyReceiptsKey {
				extras[k] = v
			}
		}
		row.ProducerExtrasJCS, _ = pg7JCS(t, extras)
		if hasMark {
			cr, crOK := rawMark.(copyReceipts)
			require.True(t, crOK)
			row.State = cr.state
			row.ChainCount = len(cr.chain)
			row.OwnCount = len(cr.own)
			if len(cr.chain) > 0 {
				row.ChainEntriesJCS, _ = pg7JCS(t, cr.chain)
			}
			if len(cr.own) > 0 {
				row.OwnEntriesJCS, _ = pg7JCS(t, cr.own)
			}
		}
		out.MarkCopyReceipts = append(out.MarkCopyReceipts, row)
	}

	runMark("no_receipts_returns_unmarked", nil, nil, false)
	// RO08: both chain and own receipts assert continuity -> returns producer unmarked.
	runMark("all_valid_chain_and_own_returns_unmarked", []pg7ROReceiptEntry{assertedEntry}, []pg7ROReceiptEntry{assertedEntry}, false)
	// RO07: valid chain receipt + no-continuity own receipt -> mark.chain has 1, mark.own has 0!
	runMark("mixed_valid_chain_and_no_continuity_own", []pg7ROReceiptEntry{noContinuityEntry}, []pg7ROReceiptEntry{assertedEntry}, false)
	// Own mixed (no-continuity + valid) -> mark.own has 1, mark.chain has 0!
	runMark("mixed_own_no_continuity_and_valid", []pg7ROReceiptEntry{noContinuityEntry, assertedEntry}, nil, false)
	// Only no-continuity own -> marked with state registered_only.
	runMark("own_only_no_continuity", []pg7ROReceiptEntry{noContinuityEntry}, nil, false)
	// Only forged own -> marked with state unverified.
	runMark("own_only_forged", []pg7ROReceiptEntry{forgedEntry}, nil, false)
	// Earlier-only chain with no continuity -> marked with state "" (leaves producer's state standing).
	runMark("earlier_part_chain_no_continuity", nil, []pg7ROReceiptEntry{noContinuityEntry}, true)

	// 5. unmarshalUseNumber directly pins json.Number preservation (closes RO03).
	{
		var obj map[string]any
		err := unmarshalUseNumber([]byte(`{"big":9007199254740993}`), &obj)
		require.NoError(t, err)
		num, isNum := obj["big"].(json.Number)
		out.UnmarshalUseNumber = append(out.UnmarshalUseNumber, pg7UseNumberCase{
			Name: "preserves_64bit_int_as_json_number", IsNumber: isNum, NumString: num.String(),
		})

		var bad any
		err = unmarshalUseNumber([]byte(`{invalid`), &bad)
		require.Error(t, err)
		badNil := bad == nil
		badJCS, _ := pg7JCS(t, bad)
		out.UnmarshalUseNumber = append(out.UnmarshalUseNumber, pg7UseNumberCase{
			Name: "invalid_json_error", ReturnedNil: &badNil, ReturnedJCS: badJCS, Err: pg7ErrOf(err, ""),
		})
	}

	pg7Compare(t, "registered_only.json", pg7Marshal(t, out))
}
