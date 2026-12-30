// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"math"
	"testing"
	"testing/cryptotest"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	aacbundle "github.com/action-state-group/agent-action-capsule/go/bundle"
	"github.com/action-state-group/agent-action-capsule/go/cosekey"
	"github.com/action-state-group/agent-action-capsule/go/disclosure"
	"github.com/action-state-group/agent-action-capsule/go/witness"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	emit "github.com/action-state-group/capsule-evidence/go"
	"github.com/action-state-group/checkpointed-local-log/go/mmr"
	"github.com/stretchr/testify/require"
)

type pg5VerifySaleFixture struct {
	Target           string                 `json:"target"`
	JCS              []pg5JCSResultCase     `json:"jcs"`
	RecordSeq        []pg5FloatCase         `json:"record_seq"`
	SaleOpensTo      []pg5BoolCase          `json:"sale_opens_to"`
	SealedOrInline   []pg5JCSResultCase     `json:"sealed_or_inline_report"`
	LastRecordDigest []pg5TextCase          `json:"last_record_digest"`
	ThreadBinding    []pg5ThreadBindingCase `json:"thread_binding"`
	SaleBundleEntry  []pg5SaleEntryCase     `json:"sale_bundle_entry"`
	CLIVerify        []pg5SaleCLICase       `json:"cli_verify"`
}

type pg5JCSResultCase struct {
	Name   string `json:"name"`
	JCS    string `json:"jcs,omitempty"`
	Digest string `json:"digest,omitempty"`
	Error  string `json:"error,omitempty"`
}

type pg5FloatCase struct {
	Name  string  `json:"name"`
	Value float64 `json:"value"`
}

type pg5ThreadBindingCase struct {
	Name      string `json:"name"`
	Why       string `json:"why"`
	Authority string `json:"authority"`
	Last      string `json:"last"`
}

type pg5SaleEntryCase struct {
	Name        string `json:"name"`
	EntryJCS    string `json:"entry_jcs"`
	EntrySHA256 string `json:"entry_sha256"`
	ClaimJCS    string `json:"claim_jcs"`
	ClaimSHA256 string `json:"claim_sha256"`
}

type pg5SaleCLICase struct {
	Name         string `json:"name"`
	ExitCode     int    `json:"exit_code"`
	ErrorText    string `json:"error_text,omitempty"`
	SaleEntryJCS string `json:"sale_entry_jcs,omitempty"`
	SaleEntrySum string `json:"sale_entry_sha256,omitempty"`
}

func TestPinnedVerifySale(t *testing.T) {
	cryptotest.SetGlobalRandom(t, pg5Seed("TestPinnedVerifySale"))

	fix := pg5VerifySaleFixture{
		Target: "deal/go/internal/deal/deal_verify_sale.go",
	}

	// 1. JCSOf & JCSDigest.
	for _, tc := range []struct {
		name string
		v    any
	}{
		{"sorted_object_with_numbers", map[string]any{"b": json.Number("2"), "a": "hello<>&"}},
		{"nested_array", []any{map[string]any{"z": 1, "a": true}, nil}},
		{"nan_error", map[string]any{"bad": math.NaN()}},
	} {
		raw, err := JCSOf(tc.v)
		row := pg5JCSResultCase{Name: tc.name, Digest: JCSDigest(tc.v)}
		if err != nil {
			row.Error = err.Error()
		} else {
			row.JCS = string(raw)
		}
		fix.JCS = append(fix.JCS, row)
	}

	// 2. RecordSeq.
	for _, tc := range []struct {
		name string
		blk  map[string]any
	}{
		{"json_number", map[string]any{"seq": json.Number("7")}},
		{"float64", map[string]any{"seq": float64(3)}},
		{"missing", map[string]any{}},
		{"string_returns_zero", map[string]any{"seq": "7"}},
	} {
		fix.RecordSeq = append(fix.RecordSeq, pg5FloatCase{Name: tc.name, Value: RecordSeq(tc.blk)})
	}

	// 3. SaleOpensTo (empty_text_false passes the commitment to "" so ONLY text != "" rejects it).
	nonce1 := pg3Hex32("sale-open-nonce-1")
	comm1, err := dealprofile.CommitText(nonce1, "target-text")
	require.NoError(t, err)
	commEmpty, err := dealprofile.CommitText(nonce1, "")
	require.NoError(t, err)
	for _, tc := range []struct {
		name       string
		opening    map[string]any
		text, comm string
	}{
		{"valid_opening", map[string]any{"nonce": nonce1}, "target-text", comm1},
		{"wrong_text", map[string]any{"nonce": nonce1}, "other-text", comm1},
		{"wrong_nonce", map[string]any{"nonce": pg3Hex32("other-nonce")}, "target-text", comm1},
		{"empty_text_false", map[string]any{"nonce": nonce1}, "", commEmpty},
		{"wrong_commitment", map[string]any{"nonce": nonce1}, "target-text", pg3Hex32("wrong-comm")},
		{"missing_nonce", map[string]any{}, "target-text", comm1},
	} {
		fix.SaleOpensTo = append(fix.SaleOpensTo, pg5BoolCase{
			Name:  tc.name,
			Value: SaleOpensTo(tc.opening, tc.text, tc.comm),
		})
	}

	// 4. sealedOrInlineReport (no extension, inline section, in-log sealed pointer, standalone pointer).
	repCapID := pg3Hex32("sealed-report-cap")
	for _, tc := range []struct {
		name string
		b    map[string]any
	}{
		{"no_extension", map[string]any{}},
		{"inline_v0_section", map[string]any{"extensions": map[string]any{"x-deal-v0": map[string]any{"audience": "keep", "deal_id": pg5DealA}}}},
		{"in_log_sealed_report_pointer", map[string]any{
			"extensions":  map[string]any{"x-deal-v0": map[string]any{"report_record": repCapID}},
			"disclosures": map[string]any{repCapID: map[string]any{"agent_input": map[string]any{"audience": "keep", "deal_id": pg5DealA, "sealed": true}}},
		}},
		{"standalone_report_pointer", map[string]any{
			"extensions": map[string]any{
				"x-deal-v0":        map[string]any{"report_record": repCapID},
				"x-deal-report/v0": map[string]any{"record": map[string]any{"capsule_id": repCapID}, "agent_input": map[string]any{"audience": "counterparty", "deal_id": pg5DealA, "standalone": true}},
			},
		}},
	} {
		got := sealedOrInlineReport(tc.b)
		jcs, dig := pg3JCS(t, got)
		fix.SealedOrInline = append(fix.SealedOrInline, pg5JCSResultCase{Name: tc.name, JCS: jcs, Digest: dig})
	}

	// 5. LastRecordDigest (highest membership seq placed FIRST in records, not last).
	c1, c2, c3 := pg3Hex32("lrd-c1"), pg3Hex32("lrd-c2"), pg3Hex32("lrd-c3")
	d1, d2, d3 := pg3Hex32("lrd-d1"), pg3Hex32("lrd-d2"), pg3Hex32("lrd-d3")
	makeRec := func(cid, dig string) map[string]any {
		return map[string]any{
			"capsule_id": cid,
			"model_attestation": map[string]any{
				"compute_attestation": map[string]any{"agent_input_digest": dig},
			},
		}
	}
	lrdValid := map[string]any{
		"completeness_certificate": map[string]any{
			"memberships": map[string]any{
				c1: map[string]any{"log_coordinates": map[string]any{"seq": json.Number("1")}},
				c3: map[string]any{"log_coordinates": map[string]any{"seq": json.Number("3")}},
				c2: map[string]any{"log_coordinates": map[string]any{"seq": json.Number("2")}},
			},
		},
		"records": []any{makeRec(c3, d3), makeRec(c1, d1), makeRec(c2, d2)},
	}
	for _, tc := range []struct {
		name string
		b    map[string]any
	}{
		{"highest_seq_out_of_order", lrdValid},
		{"no_memberships", map[string]any{"records": []any{makeRec(c1, d1)}}},
		{"last_capsule_missing_from_records", map[string]any{
			"completeness_certificate": map[string]any{"memberships": map[string]any{c3: map[string]any{"log_coordinates": map[string]any{"seq": json.Number("3")}}}},
			"records":                  []any{makeRec(c1, d1)},
		}},
	} {
		fix.LastRecordDigest = append(fix.LastRecordDigest, pg5TextCase{Name: tc.name, Value: LastRecordDigest(tc.b)})
	}

	// Build deterministic seller key, checkpoint key, witness key, and ML-DSA key.
	sellerKey := pg3Ed25519Key("vs-seller")
	sellerID := pg5Ed25519Identity(t, sellerKey)
	cpKey := pg3Ed25519Key("vs-cp")
	witKey := pg3Ed25519Key("vs-wit")
	strangerWit := pg3Ed25519Key("vs-stranger-wit")
	dirTrusted, _ := pg5WitnessDirectory(t, pg5WitnessRow{Name: "w1", Endpoint: pg5WitnessURL, Key: witKey})
	dirWrong, _ := pg5WitnessDirectory(t, pg5WitnessRow{Name: "w1", Endpoint: pg5WitnessURL, Key: strangerWit})
	_, mldsaID, _, mldsaKey := pg5MLDSA65Key(t, "vs-mldsa")

	// Sale records: sale + task_authority (gives saleKey) + 3 thread registrations (A, B, C).
	// Commitments and digests are computed via pg5CanonicalDigest and explicit wire
	// string literals (independent of deal_verify_sale.go).
	saleOpenPayload := map[string]any{
		"x-deal-v0": map[string]any{"record_type": "sale", "seq": json.Number("1")},
		"body":      map[string]any{"item": "synthetic bicycle", "currency": "USD"},
	}
	saleTAPayload := map[string]any{
		"type":     "task-authority/v0",
		"chain_id": pg5SaleID,
		"body":     map[string]any{"role": dealRoleSeller, "min_minor": json.Number("10000")},
	}
	saleKey := pg5CanonicalDigest(t, saleTAPayload)

	// Registration nonces & commitments for threads A, B, C.
	regNonceA := pg3Hex32("reg-nonce-A")
	regNonceB := pg3Hex32("reg-nonce-B")
	regNonceC := pg3Hex32("reg-nonce-C")
	regCommA, err := dealprofile.CommitText(regNonceA, pg5DealA)
	require.NoError(t, err)
	regCommB, err := dealprofile.CommitText(regNonceB, pg5DealB)
	require.NoError(t, err)
	regCommC, err := dealprofile.CommitText(regNonceC, pg5DealC)
	require.NoError(t, err)

	regPayloadA := map[string]any{
		"x-deal-v0": map[string]any{"record_type": "thread", "seq": json.Number("3")},
		"body":      map[string]any{"thread_ref_commitment": regCommA},
	}
	regPayloadB := map[string]any{
		"x-deal-v0": map[string]any{"record_type": "thread", "seq": json.Number("4")},
		"body":      map[string]any{"thread_ref_commitment": regCommB},
	}
	regPayloadC := map[string]any{
		"x-deal-v0": map[string]any{"record_type": "thread", "seq": json.Number("5")},
		"body":      map[string]any{"thread_ref_commitment": regCommC},
	}
	regDigA := pg5CanonicalDigest(t, regPayloadA)
	regDigB := pg5CanonicalDigest(t, regPayloadB)
	regDigC := pg5CanonicalDigest(t, regPayloadC)

	// Build carried buyer thread bundles A and B (and an ML-DSA thread bundle variant for key-drop test).
	buildThread := func(lbl, threadID, regDig string, id emit.SigningIdentity, edPub []byte, keys []cosekey.Key, extraStep bool) (tb map[string]any, cpStmt []byte, taDig, lastDig string) {
		saNonce := pg3Hex32("sa-nonce:" + threadID)
		saComm, cErr := dealprofile.CommitText(saNonce, saleKey)
		require.NoError(t, cErr)
		taPayload := map[string]any{
			"type":     "task-authority/v0",
			"chain_id": threadID,
			"refs":     []any{map[string]any{"rel": "registration", "digest": regDig}},
			"body":     map[string]any{"sale_authority_commitment": saComm},
		}
		taDig = pg5CanonicalDigest(t, taPayload)
		specs := []pg5LogRecordSpec{
			{ActionID: "thread-ta", Payload: taPayload, Timestamp: pg5BaseTime},
			{ActionID: "thread-offer", Payload: map[string]any{"type": "offer", "price_minor": json.Number("15000")}, Timestamp: pg5BaseTime.Add(1 * time.Minute)},
		}
		if extraStep {
			specs = append(specs, pg5LogRecordSpec{ActionID: "thread-msg", Payload: map[string]any{"type": "message", "text": "deliver friday"}, Timestamp: pg5BaseTime.Add(2 * time.Minute)})
		}
		var capIDs []string
		tb, cpStmt, capIDs, _ = pg5AssembleDeterministicBundle(
			t, "sale-th-"+lbl, dealLogID(threadID), id, edPub, keys, cpKey, specs, pg5BaseTime.Add(3*time.Minute), nil, "all",
		)
		exts, ok := tb["extensions"].(map[string]any)
		if !ok || exts == nil {
			exts = map[string]any{}
			tb["extensions"] = exts
		}
		exts["x-deal-v0"] = map[string]any{
			"audience": "keep",
			"deal_id":  threadID,
			"sale_authority_opening": map[string]any{
				"nonce":         saNonce,
				"text":          saleKey,
				"record_digest": taDig,
			},
		}
		tb = pg5CloneMap(t, tb)
		lastDig = pg5LastSealedDigest(t, tb, capIDs)
		return tb, cpStmt, taDig, lastDig
	}

	tbAShort, _, _, lastAShort := buildThread("A-short", pg5DealA, regDigA, sellerID, pg3Pub(sellerKey), nil, false)
	tbA, stmtA, taDigA, lastA := buildThread("A-full", pg5DealA, regDigA, sellerID, pg3Pub(sellerKey), nil, true)
	tbB, _, taDigB, lastB := buildThread("B-full", pg5DealB, regDigB, sellerID, pg3Pub(sellerKey), nil, true)
	tbAMLDSA, _, taDigAMLDSA, lastAMLDSA := buildThread("A-mldsa", pg5DealA, regDigA, mldsaID, nil, []cosekey.Key{mldsaKey}, false)

	// 6. threadBinding direct tests (valid A/B, non-sale TA filtering, and every isolated refusal predicate).
	tbNoTA := pg5CloneMap(t, tbA)
	tbNoTA["disclosures"] = map[string]any{}

	tbTANoSAComm := pg5CloneMap(t, tbA)
	tbTANoSAComm["disclosures"] = map[string]any{
		pg3Hex32("ta-no-sa"): map[string]any{
			"agent_input": map[string]any{
				"type":     "task-authority/v0",
				"chain_id": pg5DealA,
				"refs":     []any{map[string]any{"rel": "registration", "digest": regDigA}},
				"body":     map[string]any{"other": "no-commitment"},
			},
		},
	}

	tbExtraNonSaleTA := pg5CloneMap(t, tbA)
	extraDisc, ok := tbExtraNonSaleTA["disclosures"].(map[string]any)
	require.True(t, ok)
	extraDisc[pg3Hex32("zz-extra-ta-no-sa")] = map[string]any{
		"agent_input": map[string]any{
			"type":     "task-authority/v0",
			"chain_id": pg5DealA,
			"refs":     []any{map[string]any{"rel": "registration", "digest": regDigA}},
			"body":     map[string]any{"other": "ignored-because-no-sale-commitment"},
		},
	}

	tbWrongRel := pg5CloneMap(t, tbA)
	wrDisc, ok := tbWrongRel["disclosures"].(map[string]any)
	require.True(t, ok)
	for _, rawD := range wrDisc {
		dm, ok := rawD.(map[string]any)
		require.True(t, ok)
		in, ok := dm["agent_input"].(map[string]any)
		if ok && in["type"] == "task-authority/v0" {
			in["refs"] = []any{map[string]any{"rel": "other", "digest": regDigA}}
		}
	}

	tbBadOpening := pg5CloneMap(t, tbA)
	badExts, ok := tbBadOpening["extensions"].(map[string]any)
	require.True(t, ok)
	badSec, ok := badExts["x-deal-v0"].(map[string]any)
	require.True(t, ok)
	badOpen, ok := badSec["sale_authority_opening"].(map[string]any)
	require.True(t, ok)
	badOpen["nonce"] = pg3Hex32("wrong-sa-nonce")

	tbWrongOpenRecDig := pg5CloneMap(t, tbA)
	wdExts, ok := tbWrongOpenRecDig["extensions"].(map[string]any)
	require.True(t, ok)
	wdSec, ok := wdExts["x-deal-v0"].(map[string]any)
	require.True(t, ok)
	wdOpen, ok := wdSec["sale_authority_opening"].(map[string]any)
	require.True(t, ok)
	wdOpen["record_digest"] = pg3Hex32("wrong-ta-record-digest")

	for _, tc := range []struct {
		name, threadID, regDig, sKey string
		tb                           map[string]any
	}{
		{"valid_thread_a", pg5DealA, regDigA, saleKey, tbA},
		{"valid_thread_b", pg5DealB, regDigB, saleKey, tbB},
		{"valid_ignores_second_ta_without_sale_commitment", pg5DealA, regDigA, saleKey, tbExtraNonSaleTA},
		{"no_task_authority", pg5DealA, regDigA, saleKey, tbNoTA},
		{"ta_without_sale_authority_commitment", pg5DealA, regDigA, saleKey, tbTANoSAComm},
		{"wrong_chain_id", pg5DealB, regDigA, saleKey, tbA},
		{"wrong_registration_digest", pg5DealA, regDigB, saleKey, tbA},
		{"wrong_ref_rel_same_digest", pg5DealA, regDigA, saleKey, tbWrongRel},
		{"bad_sale_authority_opening", pg5DealA, regDigA, saleKey, tbBadOpening},
		{"wrong_opening_record_digest", pg5DealA, regDigA, saleKey, tbWrongOpenRecDig},
		{"wrong_sale_key", pg5DealA, regDigA, pg3Hex32("other-sale-key"), tbA},
	} {
		why, auth, last := threadBinding(tc.tb, tc.threadID, tc.regDig, tc.sKey)
		fix.ThreadBinding = append(fix.ThreadBinding, pg5ThreadBindingCase{
			Name: tc.name, Why: why, Authority: auth, Last: last,
		})
	}

	// Build thread_opened and TWO sale_cut records (cut1 at seq 8 with old head for A; cut2 at seq 9 with final heads for A & B).
	openNonceA := pg3Hex32("open-nonce-A")
	openNonceB := pg3Hex32("open-nonce-B")
	openCommA, err := dealprofile.CommitText(openNonceA, taDigA)
	require.NoError(t, err)
	openCommB, err := dealprofile.CommitText(openNonceB, taDigB)
	require.NoError(t, err)

	headNonceA1 := pg3Hex32("head-nonce-A1")
	headNonceA2 := pg3Hex32("head-nonce-A2")
	headNonceB2 := pg3Hex32("head-nonce-B2")
	headCommA1, err := dealprofile.CommitText(headNonceA1, lastAShort)
	require.NoError(t, err)
	headCommA2, err := dealprofile.CommitText(headNonceA2, lastA)
	require.NoError(t, err)
	headCommB2, err := dealprofile.CommitText(headNonceB2, lastB)
	require.NoError(t, err)

	threadOpenedA := map[string]any{
		"x-deal-v0": map[string]any{"record_type": "thread_opened", "seq": json.Number("6"), "refs": []any{map[string]any{"digest": regDigA}}},
		"body":      map[string]any{"task_authority_commitment": openCommA},
	}
	threadOpenedB := map[string]any{
		"x-deal-v0": map[string]any{"record_type": "thread_opened", "seq": json.Number("7"), "refs": []any{map[string]any{"digest": regDigB}}},
		"body":      map[string]any{"task_authority_commitment": openCommB},
	}
	saleCut1 := map[string]any{
		"x-deal-v0": map[string]any{"record_type": "sale_cut", "seq": json.Number("8")},
		"body": map[string]any{"thread_heads": []any{
			map[string]any{"registration": map[string]any{"digest": regDigA}, "head_commitment": headCommA1},
		}},
	}
	saleCut2 := map[string]any{
		"x-deal-v0": map[string]any{"record_type": "sale_cut", "seq": json.Number("9")},
		"body": map[string]any{"thread_heads": []any{
			map[string]any{"registration": map[string]any{"digest": regDigA}, "head_commitment": headCommA2},
			map[string]any{"registration": map[string]any{"digest": regDigB}, "head_commitment": headCommB2},
		}},
	}

	makeSaleBundle := func(
		lbl string,
		specs []pg5LogRecordSpec,
		withhold map[int]bool,
		saleThreads any,
		predate bool,
		carried map[string]any,
	) (map[string]any, aacbundle.VerificationResult) {
		b, _, _, _ := pg5AssembleDeterministicBundle(
			t, "sale-"+lbl, dealLogID(pg5SaleID), sellerID, pg3Pub(sellerKey), nil, cpKey,
			specs, pg5BaseTime.Add(15*time.Minute), withhold, "",
		)
		sec := map[string]any{}
		if saleThreads != nil {
			sec["sale_threads"] = saleThreads
		}
		if predate {
			sec["threads_predate_registration"] = true
		}
		exts, ok := b["extensions"].(map[string]any)
		if !ok || exts == nil {
			exts = map[string]any{}
			b["extensions"] = exts
		}
		exts["x-deal-v0"] = sec
		exts["x-deal-sale/v0"] = map[string]any{"threads": carried}
		b = pg5CloneMap(t, b)
		res := aacbundle.VerifyStrict(b, aacbundle.StrictOptions{})
		return b, res.VerificationResult
	}

	baseSpecs := []pg5LogRecordSpec{
		{ActionID: "sale-1", Payload: saleOpenPayload, Timestamp: pg5BaseTime},
		{ActionID: "sale-2", Payload: saleTAPayload, Timestamp: pg5BaseTime.Add(1 * time.Minute)},
		{ActionID: "sale-3", Payload: regPayloadA, Timestamp: pg5BaseTime.Add(2 * time.Minute)},
		{ActionID: "sale-4", Payload: regPayloadB, Timestamp: pg5BaseTime.Add(3 * time.Minute)},
		{ActionID: "sale-5", Payload: regPayloadC, Timestamp: pg5BaseTime.Add(4 * time.Minute)},
		{ActionID: "sale-6", Payload: threadOpenedA, Timestamp: pg5BaseTime.Add(5 * time.Minute)},
		{ActionID: "sale-7", Payload: threadOpenedB, Timestamp: pg5BaseTime.Add(6 * time.Minute)},
		{ActionID: "sale-8", Payload: saleCut1, Timestamp: pg5BaseTime.Add(7 * time.Minute)},
		{ActionID: "sale-9", Payload: saleCut2, Timestamp: pg5BaseTime.Add(8 * time.Minute)},
	}
	baseSaleThreads := []any{
		map[string]any{
			"registration": map[string]any{"digest": regDigA}, "nonce": regNonceA, "thread_id": pg5DealA, "member": "present",
			"opened": map[string]any{"nonce": openNonceA}, "head": map[string]any{"nonce": headNonceA2, "record_digest": lastA},
		},
		map[string]any{
			"registration": map[string]any{"digest": regDigB}, "nonce": regNonceB, "thread_id": pg5DealB, "member": "present",
			"opened": map[string]any{"nonce": openNonceB}, "head": map[string]any{"nonce": headNonceB2, "record_digest": lastB},
		},
		map[string]any{
			"registration": map[string]any{"digest": regDigC}, "nonce": regNonceC, "thread_id": pg5DealC, "member": "never_opened",
		},
	}
	baseCarried := map[string]any{pg5DealA: tbA, pg5DealB: tbB}

	validSale, validSaleRes := makeSaleBundle("valid-3threads", baseSpecs, nil, baseSaleThreads, false, baseCarried)

	runSaleCase := func(name, wantStatus string, val map[string]any, res aacbundle.VerificationResult, dir *witness.Directory, keys ...cosekey.Key) {
		entry, claim := saleBundleEntry(val, res, dir, keys...)
		if wantStatus != "" {
			require.Equal(t, wantStatus, entry["status"], "%s: findings=%v", name, entry["findings"])
		}
		eJCS, eSum := pg3JCS(t, entry)
		cJCS, cSum := pg3JCS(t, claim)
		fix.SaleBundleEntry = append(fix.SaleBundleEntry, pg5SaleEntryCase{
			Name: name, EntryJCS: eJCS, EntrySHA256: eSum, ClaimJCS: cJCS, ClaimSHA256: cSum,
		})
	}

	// 7. saleBundleEntry success + input-sensitivity + every isolated refusal/incomplete check.
	runSaleCase("valid_three_registrations_two_cuts", "pass", validSale, validSaleRes, nil)

	// Reversed records order in the sale bundle -> registrations must be sorted by seq.
	reversedSale := pg5CloneMap(t, validSale)
	revRecs, ok := reversedSale["records"].([]any)
	require.True(t, ok)
	for i, j := 0, len(revRecs)-1; i < j; i, j = i+1, j-1 {
		revRecs[i], revRecs[j] = revRecs[j], revRecs[i]
	}
	runSaleCase("valid_registrations_out_of_order_in_records_sorted_by_seq", "pass", reversedSale, validSaleRes, nil)

	// Two sale_cut records tied at seq 8: first carries valid heads for A & B, second carries stale head ->
	// seq > cutSeq keeps the first cut (seq >= cutSeq would overwrite with the stale cut).
	saleCut8Valid := map[string]any{
		"x-deal-v0": map[string]any{"record_type": "sale_cut", "seq": json.Number("8")},
		"body": map[string]any{"thread_heads": []any{
			map[string]any{"registration": map[string]any{"digest": regDigA}, "head_commitment": headCommA2},
			map[string]any{"registration": map[string]any{"digest": regDigB}, "head_commitment": headCommB2},
		}},
	}
	saleCut8Stale := map[string]any{
		"x-deal-v0": map[string]any{"record_type": "sale_cut", "seq": json.Number("8")},
		"body": map[string]any{"thread_heads": []any{
			map[string]any{"registration": map[string]any{"digest": regDigA}, "head_commitment": headCommA1},
		}},
	}
	tiedCutSpecs := append([]pg5LogRecordSpec(nil), baseSpecs[:7]...)
	tiedCutSpecs = append(tiedCutSpecs,
		pg5LogRecordSpec{ActionID: "sale-8-first", Payload: saleCut8Valid, Timestamp: pg5BaseTime.Add(7 * time.Minute)},
		pg5LogRecordSpec{ActionID: "sale-8-tie", Payload: saleCut8Stale, Timestamp: pg5BaseTime.Add(8 * time.Minute)},
	)
	tiedCutSale, tiedCutRes := makeSaleBundle("tied-cut", tiedCutSpecs, nil, baseSaleThreads, false, baseCarried)
	runSaleCase("valid_tied_sale_cut_keeps_first", "pass", tiedCutSale, tiedCutRes, nil)

	// Carried thread with cadence chain -> trusted dir passes, wrong dir fails.
	tbAWithCad := pg5CloneMap(t, tbA)
	cadForSale := pg5BuildCadenceChain(
		t, "sale-cad", stmtA, nil, nil, cpKey, cpKey, witKey, pg5WitnessURL,
		"deal-cadence/sale", mmr.LeafFormatCLL02, false, 0, pg5BaseTime.Add(4*time.Minute),
	)
	taExts, ok := tbAWithCad["extensions"].(map[string]any)
	require.True(t, ok)
	taExts["parent-log-witness/v1"] = pg5ParentWitnessBlock(t, cadForSale.Chain)
	saleWithCad := pg5CloneMap(t, validSale)
	pg5SaleCarried(t, saleWithCad)[pg5DealA] = tbAWithCad
	runSaleCase("valid_thread_cadence_trusted_dir", "pass", saleWithCad, validSaleRes, &dirTrusted)
	runSaleCase("valid_thread_cadence_nil_dir", "pass", saleWithCad, validSaleRes, nil)
	runSaleCase("fail_thread_cadence_wrong_dir", "fail", saleWithCad, validSaleRes, &dirWrong)

	// Carried thread signed with ML-DSA-65 -> keys input matters (pass with key, incomplete without key).
	openNonceAML := pg3Hex32("open-nonce-AML")
	openCommAML, err := dealprofile.CommitText(openNonceAML, taDigAMLDSA)
	require.NoError(t, err)
	headNonceAML := pg3Hex32("head-nonce-AML")
	headCommAML, err := dealprofile.CommitText(headNonceAML, lastAMLDSA)
	require.NoError(t, err)
	mlSpecs := []pg5LogRecordSpec{
		{ActionID: "sale-1", Payload: saleOpenPayload, Timestamp: pg5BaseTime},
		{ActionID: "sale-2", Payload: saleTAPayload, Timestamp: pg5BaseTime.Add(1 * time.Minute)},
		{ActionID: "sale-3", Payload: regPayloadA, Timestamp: pg5BaseTime.Add(2 * time.Minute)},
		{ActionID: "sale-4", Payload: map[string]any{"x-deal-v0": map[string]any{"record_type": "thread_opened", "seq": json.Number("4"), "refs": []any{map[string]any{"digest": regDigA}}}, "body": map[string]any{"task_authority_commitment": openCommAML}}, Timestamp: pg5BaseTime.Add(3 * time.Minute)},
		{ActionID: "sale-5", Payload: map[string]any{"x-deal-v0": map[string]any{"record_type": "sale_cut", "seq": json.Number("5")}, "body": map[string]any{"thread_heads": []any{map[string]any{"registration": map[string]any{"digest": regDigA}, "head_commitment": headCommAML}}}}, Timestamp: pg5BaseTime.Add(4 * time.Minute)},
	}
	mlThreads := []any{
		map[string]any{"registration": map[string]any{"digest": regDigA}, "nonce": regNonceA, "thread_id": pg5DealA, "member": "present", "opened": map[string]any{"nonce": openNonceAML}, "head": map[string]any{"nonce": headNonceAML, "record_digest": lastAMLDSA}},
	}
	saleML, resML := makeSaleBundle("mldsa-thread", mlSpecs, nil, mlThreads, false, map[string]any{pg5DealA: tbAMLDSA})
	runSaleCase("valid_mldsa_thread_with_key", "pass", saleML, resML, nil, mldsaKey)
	runSaleCase("incomplete_mldsa_thread_without_key", "incomplete", saleML, resML, nil)

	// Unmatched disclosure: sale_cut disclosure is present (in != nil) but result.Disclosures marks
	// its status as Mismatch (!matched[id]) -> cut is ignored and bundle reports no_sale_cut.
	unmatchedCutRes := validSaleRes
	unmatchedCutRes.Disclosures = append([]aacbundle.DisclosureResult(nil), validSaleRes.Disclosures...)
	cutRecs, ok := validSale["records"].([]any)
	require.True(t, ok)
	cutRec8, ok := cutRecs[7].(map[string]any)
	require.True(t, ok)
	cutRec9, ok := cutRecs[8].(map[string]any)
	require.True(t, ok)
	cutID8, _ := cutRec8["capsule_id"].(string)
	cutID9, _ := cutRec9["capsule_id"].(string)
	for i := range unmatchedCutRes.Disclosures {
		if unmatchedCutRes.Disclosures[i].CapsuleID == cutID8 || unmatchedCutRes.Disclosures[i].CapsuleID == cutID9 {
			unmatchedCutRes.Disclosures[i].Status = disclosure.Mismatch
		}
	}
	runSaleCase("incomplete_unmatched_sale_cut_disclosure", "incomplete", validSale, unmatchedCutRes, nil)

	// not_a_sale_bundle: (a) no sale record, (b) sale record without task_authority (isolates saleKey == ""),
	// (c) sale record with non-sale task_authority chain_id (isolates saleIDPattern).
	notSale, notSaleRes := makeSaleBundle("not-sale", baseSpecs[1:2], nil, []any{}, false, map[string]any{})
	runSaleCase("fail_not_a_sale_bundle", "fail", notSale, notSaleRes, nil)

	saleNoTA, saleNoTARes := makeSaleBundle("sale-no-ta", baseSpecs[0:1], nil, []any{}, false, map[string]any{})
	runSaleCase("fail_sale_without_task_authority", "fail", saleNoTA, saleNoTARes, nil)

	nonSaleTA := map[string]any{
		"type":     "task-authority/v0",
		"chain_id": pg5DealA,
		"body":     map[string]any{"role": dealRoleSeller, "min_minor": json.Number("10000")},
	}
	saleNonSaleTA, saleNonSaleTARes := makeSaleBundle("sale-non-sale-ta", []pg5LogRecordSpec{
		baseSpecs[0],
		{ActionID: "sale-2-bad-chain", Payload: nonSaleTA, Timestamp: pg5BaseTime.Add(1 * time.Minute)},
	}, nil, []any{}, false, map[string]any{})
	runSaleCase("fail_task_authority_non_sale_chain_id", "fail", saleNonSaleTA, saleNonSaleTARes, nil)

	// thread_opened with 2 refs -> ignored by len(refs) == 1 (opened_not_evidenced).
	specsTwoRefsOpen := append([]pg5LogRecordSpec(nil), baseSpecs...)
	specsTwoRefsOpen[5] = pg5LogRecordSpec{
		ActionID: "sale-6-two-refs",
		Payload: map[string]any{
			"x-deal-v0": map[string]any{
				"record_type": "thread_opened",
				"seq":         json.Number("6"),
				"refs":        []any{map[string]any{"digest": regDigA}, map[string]any{"digest": regDigB}},
			},
			"body": map[string]any{"task_authority_commitment": openCommA},
		},
		Timestamp: pg5BaseTime.Add(5 * time.Minute),
	}
	twoRefsSale, twoRefsRes := makeSaleBundle("two-refs-open", specsTwoRefsOpen, nil, baseSaleThreads, false, baseCarried)
	runSaleCase("incomplete_thread_opened_with_two_refs_ignored", "incomplete", twoRefsSale, twoRefsRes, nil)

	// threads_predate_registration -> incomplete / not_shown.
	predateSale, predateRes := makeSaleBundle("predate", baseSpecs, nil, baseSaleThreads, true, baseCarried)
	runSaleCase("incomplete_threads_predate_registration", "incomplete", predateSale, predateRes, nil)

	// no_sale_threads -> fail + no_sale_threads.
	noThreadsSale, noThreadsRes := makeSaleBundle("no-sale-threads", baseSpecs, nil, nil, false, map[string]any{})
	runSaleCase("fail_no_sale_threads", "fail", noThreadsSale, noThreadsRes, nil)

	// sale_threads_do_not_match_the_registrations: (a) swapped order, (b) longer than registrations.
	swappedOrder := pg5CloneMap(t, validSale)
	stList := pg5SaleThreads(t, swappedOrder)
	stList[0], stList[1] = stList[1], stList[0]
	runSaleCase("fail_swapped_registration_order", "fail", swappedOrder, validSaleRes, nil)

	longerThreads := pg5CloneMap(t, validSale)
	ltExts, ok := longerThreads["extensions"].(map[string]any)
	require.True(t, ok)
	ltSec, ok := ltExts["x-deal-v0"].(map[string]any)
	require.True(t, ok)
	ltSec["sale_threads"] = append(pg5SaleThreads(t, longerThreads), map[string]any{
		"registration": map[string]any{"digest": pg3Hex32("extra-reg")}, "member": "missing",
	})
	runSaleCase("fail_sale_threads_longer_than_registrations", "fail", longerThreads, validSaleRes, nil)

	// thread_not_shown (member: missing) -> incomplete / not_shown.
	missingMember := pg5CloneMap(t, validSale)
	stM := pg5SaleThreads(t, missingMember)
	stM[1] = map[string]any{"registration": map[string]any{"digest": regDigB}, "member": "missing"}
	delete(pg5SaleCarried(t, missingMember), pg5DealB)
	runSaleCase("incomplete_thread_missing", "incomplete", missingMember, validSaleRes, nil)

	// registration_opening_does_not_match: (a) wrong nonce, (b) valid commitment to non-deal-ID pattern.
	badRegOpen := pg5CloneMap(t, validSale)
	stR := pg5SaleThreads(t, badRegOpen)
	stR0, ok := stR[0].(map[string]any)
	require.True(t, ok)
	stR0["nonce"] = pg3Hex32("wrong-reg-nonce")
	delete(pg5SaleCarried(t, badRegOpen), pg5DealA)
	runSaleCase("fail_registration_opening_mismatch", "fail", badRegOpen, validSaleRes, nil)

	badPatternNonce := pg3Hex32("reg-nonce-bad-pattern")
	badPatternComm, err := dealprofile.CommitText(badPatternNonce, "not-a-deal-id")
	require.NoError(t, err)
	badPatternReg := map[string]any{
		"x-deal-v0": map[string]any{"record_type": "thread", "seq": json.Number("5")},
		"body":      map[string]any{"thread_ref_commitment": badPatternComm},
	}
	badPatternDig := pg5CanonicalDigest(t, badPatternReg)
	specsBadPat := append([]pg5LogRecordSpec(nil), baseSpecs...)
	specsBadPat[4] = pg5LogRecordSpec{ActionID: "sale-5-bad-pat", Payload: badPatternReg, Timestamp: pg5BaseTime.Add(4 * time.Minute)}
	threadsBadPat := []any{
		baseSaleThreads[0],
		baseSaleThreads[1],
		map[string]any{"registration": map[string]any{"digest": badPatternDig}, "nonce": badPatternNonce, "thread_id": "not-a-deal-id", "member": "never_opened"},
	}
	badPatSale, badPatRes := makeSaleBundle("bad-thread-id-pattern", specsBadPat, nil, threadsBadPat, false, baseCarried)
	runSaleCase("fail_registration_thread_id_bad_pattern", "fail", badPatSale, badPatRes, nil)

	// never_opened_but_opened (mark B as never_opened even though threadOpenedB is on sale log).
	neverOpenedButOpened := pg5CloneMap(t, validSale)
	stNO := pg5SaleThreads(t, neverOpenedButOpened)
	stNO[1] = map[string]any{"registration": map[string]any{"digest": regDigB}, "nonce": regNonceB, "thread_id": pg5DealB, "member": "never_opened"}
	delete(pg5SaleCarried(t, neverOpenedButOpened), pg5DealB)
	runSaleCase("fail_never_opened_but_opened", "fail", neverOpenedButOpened, validSaleRes, nil)

	// never_opened_but_in_the_cut (C has no thread_opened, but appears in sale_cut.thread_heads).
	headCommC, err := dealprofile.CommitText(pg3Hex32("hc"), pg3Hex32("hc-dig"))
	require.NoError(t, err)
	specsCutHasC := append([]pg5LogRecordSpec(nil), baseSpecs[:8]...)
	specsCutHasC = append(specsCutHasC, pg5LogRecordSpec{
		ActionID: "sale-9-c",
		Payload: map[string]any{
			"x-deal-v0": map[string]any{"record_type": "sale_cut", "seq": json.Number("9")},
			"body": map[string]any{"thread_heads": []any{
				map[string]any{"registration": map[string]any{"digest": regDigA}, "head_commitment": headCommA2},
				map[string]any{"registration": map[string]any{"digest": regDigB}, "head_commitment": headCommB2},
				map[string]any{"registration": map[string]any{"digest": regDigC}, "head_commitment": headCommC},
			}},
		},
		Timestamp: pg5BaseTime.Add(8 * time.Minute),
	})
	cutHasC, cutHasCRes := makeSaleBundle("never-opened-in-cut", specsCutHasC, nil, baseSaleThreads, false, baseCarried)
	runSaleCase("fail_never_opened_but_in_the_cut", "fail", cutHasC, cutHasCRes, nil)

	// never_opened_unprovable (withhold an earlier benign record BEFORE the cut so cutRead stays true while undisclosed is true).
	specsWithNoteBeforeCut := []pg5LogRecordSpec{
		baseSpecs[0], baseSpecs[1], baseSpecs[2], baseSpecs[3], baseSpecs[4],
		{ActionID: "sale-note-hidden", Payload: map[string]any{"type": "note", "text": "private"}, Timestamp: pg5BaseTime.Add(4*time.Minute + 30*time.Second)},
		baseSpecs[5], baseSpecs[6], baseSpecs[7], baseSpecs[8],
	}
	unprovSale, unprovRes := makeSaleBundle("never-opened-unprovable", specsWithNoteBeforeCut, map[int]bool{5: true}, baseSaleThreads, false, baseCarried)
	runSaleCase("incomplete_never_opened_unprovable", "incomplete", unprovSale, unprovRes, nil)

	// unknown_thread_state.
	unkState := pg5CloneMap(t, validSale)
	stU := pg5SaleThreads(t, unkState)
	stU[2] = map[string]any{"registration": map[string]any{"digest": regDigC}, "member": "bogus_state"}
	runSaleCase("fail_unknown_thread_state", "fail", unkState, validSaleRes, nil)

	// carried_threads_are_not_the_present_ones: (a) extra thread, (b) same count with wrong key,
	// (c) thread declared present and not carried (len(carried) < len(present)).
	extraCarried := pg5CloneMap(t, validSale)
	pg5SaleCarried(t, extraCarried)[pg5DealC] = tbA
	runSaleCase("fail_carried_threads_extra", "fail", extraCarried, validSaleRes, nil)

	sameCountWrongCarried := pg5CloneMap(t, validSale)
	scCarried := pg5SaleCarried(t, sameCountWrongCarried)
	delete(scCarried, pg5DealB)
	scCarried[pg5DealC] = tbB
	runSaleCase("fail_carried_threads_same_count_wrong_id", "fail", sameCountWrongCarried, validSaleRes, nil)

	presentNotCarried := pg5CloneMap(t, validSale)
	delete(pg5SaleCarried(t, presentNotCarried), pg5DealB)
	runSaleCase("fail_carried_threads_present_not_carried", "fail", presentNotCarried, validSaleRes, nil)

	// thread_invalid (tamper action_id on carried thread A).
	tampThread := pg5CloneMap(t, validSale)
	tampA, ok := pg5SaleCarried(t, tampThread)[pg5DealA].(map[string]any)
	require.True(t, ok)
	tampRecs, ok := tampA["records"].([]any)
	require.True(t, ok)
	tampR0, ok := tampRecs[0].(map[string]any)
	require.True(t, ok)
	tampR0["action_id"] = "tampered-thread-action"
	runSaleCase("fail_thread_invalid", "fail", tampThread, validSaleRes, nil)

	// thread_not_whole_at_the_cut: (a) swap tbA with earlier tbAShort (digest != last),
	// (b) tbA intact (digest == lastA) with wrong head nonce (isolates !SaleOpensTo on head).
	cutShort := pg5CloneMap(t, validSale)
	pg5SaleCarried(t, cutShort)[pg5DealA] = tbAShort
	runSaleCase("fail_thread_not_whole_at_the_cut", "fail", cutShort, validSaleRes, nil)

	badHeadNonce := pg5CloneMap(t, validSale)
	stH := pg5SaleThreads(t, badHeadNonce)
	stH0, ok := stH[0].(map[string]any)
	require.True(t, ok)
	stH0["head"] = map[string]any{"nonce": pg3Hex32("wrong-head-nonce"), "record_digest": lastA}
	runSaleCase("fail_head_opening_nonce_mismatch", "fail", badHeadNonce, validSaleRes, nil)

	// opening_does_not_match_the_thread (bad opened nonce for A).
	badOpenedNonce := pg5CloneMap(t, validSale)
	stO := pg5SaleThreads(t, badOpenedNonce)
	stO0, ok := stO[0].(map[string]any)
	require.True(t, ok)
	stO0["opened"] = map[string]any{"nonce": pg3Hex32("bad-open-nonce")}
	runSaleCase("fail_opening_does_not_match_thread", "fail", badOpenedNonce, validSaleRes, nil)

	// opened_not_evidenced (omit threadOpenedB from sale log) + thread_not_in_the_cut (only cut1 which omits B).
	specsNoOpenBNoCut2 := []pg5LogRecordSpec{
		baseSpecs[0], baseSpecs[1], baseSpecs[2], baseSpecs[3], baseSpecs[4],
		baseSpecs[5],
		baseSpecs[7],
	}
	threadsOnlyCut1 := []any{
		map[string]any{
			"registration": map[string]any{"digest": regDigA}, "nonce": regNonceA, "thread_id": pg5DealA, "member": "present",
			"opened": map[string]any{"nonce": openNonceA}, "head": map[string]any{"nonce": headNonceA1, "record_digest": lastAShort},
		},
		map[string]any{
			"registration": map[string]any{"digest": regDigB}, "nonce": regNonceB, "thread_id": pg5DealB, "member": "present",
			"opened": map[string]any{"nonce": openNonceB}, "head": map[string]any{"nonce": headNonceB2, "record_digest": lastB},
		},
		map[string]any{
			"registration": map[string]any{"digest": regDigC}, "nonce": regNonceC, "thread_id": pg5DealC, "member": "never_opened",
		},
	}
	noOpenB, noOpenBRes := makeSaleBundle("no-open-b-not-in-cut", specsNoOpenBNoCut2, nil, threadsOnlyCut1, false, map[string]any{pg5DealA: tbAShort, pg5DealB: tbB})
	runSaleCase("incomplete_opened_not_evidenced_and_not_in_cut", "incomplete", noOpenB, noOpenBRes, nil)

	// no_sale_cut (a: sale log has no sale_cut at all).
	specsNoCut := []pg5LogRecordSpec{baseSpecs[0], baseSpecs[1], baseSpecs[2], baseSpecs[3], baseSpecs[4], baseSpecs[5], baseSpecs[6]}
	noCutSale, noCutRes := makeSaleBundle("no-sale-cut", specsNoCut, nil, baseSaleThreads, false, baseCarried)
	runSaleCase("incomplete_no_sale_cut", "incomplete", noCutSale, noCutRes, nil)

	// no_sale_cut (b: unread record AFTER the latest sale_cut -> lastUnread > cutAt invalidates the cut).
	specsUnreadAfterCut := append([]pg5LogRecordSpec(nil), baseSpecs...)
	specsUnreadAfterCut = append(specsUnreadAfterCut, pg5LogRecordSpec{
		ActionID: "sale-10-unread", Payload: map[string]any{"type": "note", "text": "after cut"}, Timestamp: pg5BaseTime.Add(9 * time.Minute),
	})
	unreadAfterCut, unreadAfterRes := makeSaleBundle("unread-after-cut", specsUnreadAfterCut, map[int]bool{9: true}, baseSaleThreads, false, baseCarried)
	runSaleCase("incomplete_unread_record_after_cut_invalidates_cut", "incomplete", unreadAfterCut, unreadAfterRes, nil)

	// 8. Real CLI `deal verify --bundle` pinning exit code, refusal text, and x-deal-sale/v0 entry.
	cliDir := t.TempDir()
	validSalePath := pg5WriteFile(t, cliDir, "sale-valid.json", pg3Marshal(t, validSale))
	cutShortPath := pg5WriteFile(t, cliDir, "sale-cut-short.json", pg3Marshal(t, cutShort))

	for _, tc := range []struct {
		name       string
		path       string
		wantExit   int
		wantStatus string
	}{
		{"cli_verify_valid_sale", validSalePath, 0, "pass"},
		{"cli_verify_cut_short_sale_fails", cutShortPath, 1, "fail"},
	} {
		out, _, runErr := pg5RunVerifyCLI(t, nil, "verify", "--bundle", tc.path)
		exitCode := cli.ExitCode(runErr)
		require.Equal(t, tc.wantExit, exitCode, tc.name+": %v", runErr)
		rep := pg5DecodeJSON(t, []byte(out))
		sExt := pg5ExtractExtension(t, rep, "x-deal-sale/v0")
		require.Equal(t, tc.wantStatus, sExt["status"], tc.name)
		sJCS, sSum := pg3JCS(t, sExt)
		row := pg5SaleCLICase{
			Name:         tc.name,
			ExitCode:     exitCode,
			SaleEntryJCS: sJCS,
			SaleEntrySum: sSum,
		}
		if runErr != nil {
			row.ErrorText = pg3NormPath(runErr.Error(), cliDir)
		}
		fix.CLIVerify = append(fix.CLIVerify, row)
	}

	pg5Compare(t, "verify_sale.json", pg3Marshal(t, fix))
}

func pg5SaleThreads(t *testing.T, b map[string]any) []any {
	t.Helper()
	exts, ok := b["extensions"].(map[string]any)
	require.True(t, ok)
	sec, ok := exts["x-deal-v0"].(map[string]any)
	require.True(t, ok)
	list, ok := sec["sale_threads"].([]any)
	require.True(t, ok)
	return list
}

func pg5SaleCarried(t *testing.T, b map[string]any) map[string]any {
	t.Helper()
	exts, ok := b["extensions"].(map[string]any)
	require.True(t, ok)
	carrier, ok := exts["x-deal-sale/v0"].(map[string]any)
	require.True(t, ok)
	carried, ok := carrier["threads"].(map[string]any)
	require.True(t, ok)
	return carried
}
