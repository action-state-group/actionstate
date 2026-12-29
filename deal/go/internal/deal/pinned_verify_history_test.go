// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"crypto/ed25519"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"testing/cryptotest"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	aacbundle "github.com/action-state-group/agent-action-capsule/go/bundle"
	"github.com/action-state-group/agent-action-capsule/go/cosekey"
	"github.com/action-state-group/agent-action-capsule/go/witness"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	emit "github.com/action-state-group/capsule-evidence/go"
	"github.com/action-state-group/checkpointed-local-log/go/mmr"
	"github.com/stretchr/testify/require"
)

type pg5VerifyHistoryFixture struct {
	Target           string                `json:"target"`
	StepCount        []pg5StepCountCase    `json:"step_count"`
	RecordKeys       []pg5RecordKeysCase   `json:"record_keys"`
	PayloadDisclosed []pg5BoolCase         `json:"payload_disclosed"`
	IsStoreHeader    []pg5BoolCase         `json:"is_store_header"`
	V1BookFindings   []pg5FindingsCase     `json:"v1_book_findings"`
	HistoryEntry     []pg5HistoryEntryCase `json:"history_entry"`
	CLIEndToEnd      []pg5HistoryCLICase   `json:"cli_end_to_end"`
}

type pg5StepCountCase struct {
	Name  string `json:"name"`
	Count int64  `json:"count"`
	OK    bool   `json:"ok"`
}

type pg5RecordKeysCase struct {
	Name     string   `json:"name"`
	Keys     []string `json:"keys"`
	Unsigned bool     `json:"unsigned"`
}

type pg5FindingsCase struct {
	Name     string   `json:"name"`
	Findings []string `json:"findings"`
}

type pg5HistoryEntryCase struct {
	Name        string `json:"name"`
	EntryJCS    string `json:"entry_jcs"`
	EntrySHA256 string `json:"entry_sha256"`
	ClaimJCS    string `json:"claim_jcs"`
	ClaimSHA256 string `json:"claim_sha256"`
}

type pg5HistoryCLICase struct {
	Name              string `json:"name"`
	ExitError         bool   `json:"exit_error"`
	ErrorText         string `json:"error_text,omitempty"`
	HistoryEntryJCS   string `json:"history_entry_jcs,omitempty"`
	HistoryEntrySum   string `json:"history_entry_sha256,omitempty"`
	DisclosureRowCnt  int    `json:"disclosure_row_count,omitempty"`
	ExistingUnchanged bool   `json:"existing_unchanged,omitempty"`
}

func TestPinnedVerifyHistory(t *testing.T) {
	ctx := t.Context()
	cryptotest.SetGlobalRandom(t, pg5Seed("TestPinnedVerifyHistory"))

	fix := pg5VerifyHistoryFixture{
		Target: "deal/go/internal/deal/deal_verify_history.go",
	}

	// 1. stepCount.
	for _, tc := range []struct {
		name string
		n    json.Number
	}{
		{"zero", json.Number("0")},
		{"positive", json.Number("5")},
		{"negative", json.Number("-1")},
		{"float", json.Number("1.5")},
		{"empty", json.Number("")},
	} {
		cnt, ok := stepCount(tc.n)
		fix.StepCount = append(fix.StepCount, pg5StepCountCase{Name: tc.name, Count: cnt, OK: ok})
	}

	// 2. recordKeys.
	for _, tc := range []struct {
		name string
		b    map[string]any
	}{
		{"empty_records", map[string]any{"records": []any{}}},
		{"single_signed", map[string]any{"records": []any{map[string]any{"key_id": "k1"}}}},
		{"two_keys_sorted_and_deduped", map[string]any{"records": []any{map[string]any{"key_id": "k-b"}, map[string]any{"key_id": "k-a"}, map[string]any{"key_id": "k-b"}}}},
		{"signed_and_unsigned", map[string]any{"records": []any{map[string]any{"key_id": "k1"}, map[string]any{"capsule_id": "c2"}}}},
		{"all_unsigned", map[string]any{"records": []any{map[string]any{"capsule_id": "c1"}}}},
	} {
		ks, uns := recordKeys(tc.b)
		fix.RecordKeys = append(fix.RecordKeys, pg5RecordKeysCase{Name: tc.name, Keys: ks, Unsigned: uns})
	}

	// 3. PayloadDisclosed.
	for _, tc := range []struct {
		name string
		b    map[string]any
	}{
		{"no_disclosures_member", map[string]any{}},
		{"empty_disclosures_map", map[string]any{"disclosures": map[string]any{}}},
		{"empty_entry_object", map[string]any{"disclosures": map[string]any{"c1": map[string]any{}}}},
		{"agent_input_disclosed", map[string]any{"disclosures": map[string]any{"c1": map[string]any{"agent_input": map[string]any{"a": 1}}}}},
	} {
		fix.PayloadDisclosed = append(fix.PayloadDisclosed, pg5BoolCase{Name: tc.name, Value: PayloadDisclosed(tc.b)})
	}

	// 4. isStoreHeader.
	baseHdr := map[string]any{
		"v":              json.Number("1"),
		"seq":            json.Number("1"),
		"book_id":        "deal/00112233445566778899aabbccddeeff",
		"record_type":    "agreement",
		"epistemic_type": "commitment",
		"committed_at":   "2026-11-10T12:00:00Z",
		"links":          []any{},
		"subject_ref":    pg5DealA,
	}
	mutHdr := func(fn func(m map[string]any)) map[string]any {
		m := pg5CloneMap(t, baseHdr)
		fn(m)
		return m
	}
	for _, tc := range []struct {
		name string
		h    map[string]any
	}{
		{"valid_header", baseHdr},
		{"wrong_v", mutHdr(func(m map[string]any) { m["v"] = json.Number("2") })},
		{"wrong_seq", mutHdr(func(m map[string]any) { m["seq"] = json.Number("2") })},
		{"empty_book_id", mutHdr(func(m map[string]any) { m["book_id"] = "" })},
		{"empty_record_type", mutHdr(func(m map[string]any) { m["record_type"] = "" })},
		{"empty_epistemic_type", mutHdr(func(m map[string]any) { m["epistemic_type"] = "" })},
		{"empty_committed_at", mutHdr(func(m map[string]any) { m["committed_at"] = "" })},
		{"missing_links", mutHdr(func(m map[string]any) { delete(m, "links") })},
	} {
		fix.IsStoreHeader = append(fix.IsStoreHeader, pg5BoolCase{Name: tc.name, Value: isStoreHeader(tc.h)})
	}

	// 5. v1BookFindings (direct unit tests including out-of-order locator lookup).
	v1LogID := "deal/00112233445566778899aabbccddeeff"
	hdrDigest := JCSDigest(baseHdr)
	cap1ID := pg3Hex32("v1book-cap1")
	cap2ID := pg3Hex32("v1book-cap2")
	validBookObj := map[string]any{"log_id": v1LogID, "agreement_header": baseHdr}
	makeV1Rec := func(cid, aid, dig string) map[string]any {
		return map[string]any{
			"capsule_id": cid,
			"action_id":  aid,
			"model_attestation": map[string]any{
				"compute_attestation": map[string]any{"agent_input_digest": dig},
			},
		}
	}
	validV1TB := map[string]any{
		"completeness_certificate": map[string]any{
			"first_seq":    json.Number("1"),
			"log_id":       v1LogID,
			"body_digests": []any{cap1ID, cap2ID},
		},
		"records": []any{
			makeV1Rec(cap1ID, v1LogID+"#1", hdrDigest),
			makeV1Rec(cap2ID, v1LogID+"#2", pg3Hex32("second-hdr")),
		},
	}
	reorderedV1TB := pg5CloneMap(t, validV1TB)
	reorderedV1TB["records"] = []any{
		makeV1Rec(cap2ID, v1LogID+"#2", pg3Hex32("second-hdr")),
		makeV1Rec(cap1ID, v1LogID+"#1", hdrDigest),
	}
	mutV1TB := func(fn func(m map[string]any)) map[string]any {
		m := pg5CloneMap(t, validV1TB)
		fn(m)
		return m
	}
	mutV1Book := func(fn func(m map[string]any)) map[string]any {
		m := pg5CloneMap(t, validBookObj)
		fn(m)
		return m
	}

	// Build a mutated header whose digest matches the capsule's agent_input_digest
	// so ONLY header["subject_ref"] != id triggers deal_book_header_mismatch!
	wrongSubjHdr := mutHdr(func(m map[string]any) { m["subject_ref"] = pg5DealB })
	wrongSubjBook := map[string]any{"log_id": v1LogID, "agreement_header": wrongSubjHdr}
	wrongSubjTB := mutV1TB(func(m map[string]any) {
		m["records"] = []any{
			makeV1Rec(cap1ID, v1LogID+"#1", JCSDigest(wrongSubjHdr)),
			makeV1Rec(cap2ID, v1LogID+"#2", pg3Hex32("second-hdr")),
		}
	})

	for _, tc := range []struct {
		name string
		book map[string]any
		tb   map[string]any
	}{
		{"valid_in_order", validBookObj, validV1TB},
		{"valid_seq1_at_second_record_slot", validBookObj, reorderedV1TB},
		{"first_seq_not_1", validBookObj, mutV1TB(func(m map[string]any) {
			c, ok := m["completeness_certificate"].(map[string]any)
			require.True(t, ok)
			c["first_seq"] = json.Number("2")
		})},
		{"empty_body_digests", validBookObj, mutV1TB(func(m map[string]any) {
			c, ok := m["completeness_certificate"].(map[string]any)
			require.True(t, ok)
			c["body_digests"] = []any{}
		})},
		{"cert_log_id_mismatch", validBookObj, mutV1TB(func(m map[string]any) {
			c, ok := m["completeness_certificate"].(map[string]any)
			require.True(t, ok)
			c["log_id"] = "deal/ffffffffffffffffffffffffffffffff"
		})},
		{"duplicate_seq1_locator", validBookObj, mutV1TB(func(m map[string]any) {
			m["records"] = []any{
				makeV1Rec(cap1ID, v1LogID+"#1", hdrDigest),
				makeV1Rec(cap1ID, v1LogID+"#1", hdrDigest),
			}
		})},
		{"seq1_capsule_not_first_body", validBookObj, mutV1TB(func(m map[string]any) {
			c, ok := m["completeness_certificate"].(map[string]any)
			require.True(t, ok)
			c["body_digests"] = []any{cap2ID, cap1ID}
		})},
		{"header_not_store_header", mutV1Book(func(m map[string]any) {
			h, ok := m["agreement_header"].(map[string]any)
			require.True(t, ok)
			h["seq"] = json.Number("2")
		}), validV1TB},
		{"header_subject_ref_mismatch", wrongSubjBook, wrongSubjTB},
		{"header_digest_mismatch", validBookObj, mutV1TB(func(m map[string]any) {
			m["records"] = []any{makeV1Rec(cap1ID, v1LogID+"#1", pg3Hex32("wrong-hdr-digest"))}
		})},
	} {
		f := v1BookFindings(pg5DealA, tc.book, tc.tb)
		fix.V1BookFindings = append(fix.V1BookFindings, pg5FindingsCase{Name: tc.name, Findings: nonNilStrings(f)})
	}

	// 6. historyEntry end-to-end deterministic bundles.
	holderKey := pg3Ed25519Key("vhist-holder")
	otherKey := pg3Ed25519Key("vhist-other")
	cpKey := pg3Ed25519Key("vhist-cp")
	witKey := pg3Ed25519Key("vhist-wit")
	strangerWit := pg3Ed25519Key("vhist-stranger-wit")
	dirTrusted, _ := pg5WitnessDirectory(t, pg5WitnessRow{Name: "w1", Endpoint: pg5WitnessURL, Key: witKey})
	dirWrong, _ := pg5WitnessDirectory(t, pg5WitnessRow{Name: "w1", Endpoint: pg5WitnessURL, Key: strangerWit})

	holderID := pg5Ed25519Identity(t, holderKey)
	otherID := pg5Ed25519Identity(t, otherKey)

	// Build two v0 history deals signed by holderKey: one buyer, one seller!
	v0BuyerHist, v0BuyerStmt, _ := pg5V0BundleForAudience(
		t, "hist-v0-buyer", pg5DealA, dealRoleBuyer, DealAudienceHistory,
		holderID, pg3Pub(holderKey), nil, cpKey, pg5BaseTime,
	)
	v0SellerHist, _, _ := pg5V0BundleForAudience(
		t, "hist-v0-seller", pg5DealB, dealRoleSeller, DealAudienceHistory,
		holderID, pg3Pub(holderKey), nil, cpKey, pg5BaseTime.Add(5*time.Minute),
	)
	// Build a v0 keep deal (payloads disclosed) for keep-audience History test.
	v0BuyerKeep, _, _ := pg5V0BundleForAudience(
		t, "hist-v0-keep", pg5DealA, dealRoleBuyer, dealprofile.AudienceKeep,
		holderID, pg3Pub(holderKey), nil, cpKey, pg5BaseTime.Add(10*time.Minute),
	)
	// Build a v0 deal signed by otherKey for deal_signed_by_other_key + deal_signers_differ.
	v0OtherSigner, _, _ := pg5V0BundleForAudience(
		t, "hist-v0-other-signer", pg5DealC, dealRoleBuyer, DealAudienceHistory,
		otherID, pg3Pub(otherKey), nil, cpKey, pg5BaseTime.Add(15*time.Minute),
	)

	// Helper to assemble a real History bundle around selection & carried deals.
	buildHistory := func(
		lbl string,
		signID emit.SigningIdentity,
		edPub ed25519.PublicKey,
		coseKeys []cosekey.Key,
		audience string,
		recipient string,
		selection []any,
		carried map[string]any,
	) (map[string]any, aacbundle.VerificationResult, map[string]string) {
		nonce := pg3Hex32("hist-nonce:" + lbl)
		payload := map[string]any{
			"type":      "history_selection",
			"profile":   HistorySelectionExtension,
			"audience":  audience,
			"nonce":     nonce,
			"selection": selection,
		}
		if recipient != "" {
			payload["recipient"] = recipient
		}
		b, _, ids, _ := pg5AssembleDeterministicBundle(
			t, "hist-wrap-"+lbl, HistoryLogPrefix+nonce, signID, edPub, coseKeys, cpKey,
			[]pg5LogRecordSpec{{ActionID: HistoryActionID, Payload: payload, Timestamp: pg5BaseTime.Add(20 * time.Minute)}},
			pg5BaseTime.Add(21*time.Minute), nil, "all",
		)
		exts, ok := b["extensions"].(map[string]any)
		if !ok || exts == nil {
			exts = map[string]any{}
			b["extensions"] = exts
		}
		exts[HistorySelectionExtension] = map[string]any{
			"selection_record": ids[0],
			"selection":        selection,
			"deals":            carried,
		}
		b = pg5CloneMap(t, b)
		res := aacbundle.VerifyStrict(b, aacbundle.StrictOptions{Options: aacbundle.Options{CandidateKeys: coseKeys}})
		sigs := map[string]string{}
		for _, r := range res.Records {
			sigs[r.CapsuleID] = r.Signature
		}
		return b, res.VerificationResult, sigs
	}

	// Build valid 2-deal (buyer + seller) v0 History bundle.
	selTwoV0 := []any{
		map[string]any{"deal_id": pg5DealA, "bundle_digest": JCSDigest(v0BuyerHist), "steps_after_checkpoint": json.Number("0")},
		map[string]any{"deal_id": pg5DealB, "bundle_digest": JCSDigest(v0SellerHist), "steps_after_checkpoint": json.Number("2")},
	}
	carriedTwoV0 := map[string]any{pg5DealA: v0BuyerHist, pg5DealB: v0SellerHist}
	histTwoV0, resTwoV0, sigsTwoV0 := buildHistory("two-v0", holderID, pg3Pub(holderKey), nil, DealAudienceHistory, "Auditor Example", selTwoV0, carriedTwoV0)

	// Valid keep-audience v0 History bundle.
	selKeep := []any{
		map[string]any{"deal_id": pg5DealA, "bundle_digest": JCSDigest(v0BuyerKeep), "steps_after_checkpoint": json.Number("0")},
	}
	histKeep, resKeep, sigsKeep := buildHistory("keep-v0", holderID, pg3Pub(holderKey), nil, dealprofile.AudienceKeep, "", selKeep, map[string]any{pg5DealA: v0BuyerKeep})

	// Build valid v1 History bundles for BOTH buyer and seller sides (2 real v1 deals via pg3MakeAgreedDeal!).
	hV1A := pg3MakeAgreedDeal(t, "hist-v1-a", false)
	hV1B := pg3MakeAgreedDeal(t, "hist-v1-b", false)
	// Give hV1B's buyer the same signing key as hV1A's buyer? No — pg3MakeAgreedDeal uses
	// keyPrefix = label+"-buyer". Let's use ONE buyer party with TWO agreed v1 deals AND
	// ONE seller party with ONE agreed v1 deal so we verify BOTH buyer and seller v1 Histories!
	v1BuyerMemberA, v1BuyerBookA, _, _, err := hV1A.buyer.session.dealHistoryV1Member(ctx, hV1A.dealID, DealAudienceHistory)
	require.NoError(t, err)
	v1SellerMemberA, v1SellerBookA, _, _, err := hV1A.seller.session.dealHistoryV1Member(ctx, hV1A.dealID, DealAudienceHistory)
	require.NoError(t, err)
	v1BuyerMemberB, _, _, _, err := hV1B.buyer.session.dealHistoryV1Member(ctx, hV1B.dealID, DealAudienceHistory)
	require.NoError(t, err)

	// Buyer v1 History (valid).
	selV1Buyer := []any{
		map[string]any{
			"deal_id": hV1A.dealID, "bundle_digest": JCSDigest(v1BuyerMemberA), "steps_after_checkpoint": json.Number("0"),
			"profile": historyProfileV1, "book": v1BuyerBookA,
		},
	}
	histV1Buyer, resV1Buyer, sigsV1Buyer := buildHistory(
		"v1-buyer", pg5Ed25519Identity(t, hV1A.buyer.ownKey), pg3Pub(hV1A.buyer.ownKey), nil,
		DealAudienceHistory, "Buyer Auditor", selV1Buyer, map[string]any{hV1A.dealID: v1BuyerMemberA},
	)
	// Seller v1 History (valid — covers seller side!).
	selV1Seller := []any{
		map[string]any{
			"deal_id": hV1A.dealID, "bundle_digest": JCSDigest(v1SellerMemberA), "steps_after_checkpoint": json.Number("0"),
			"profile": historyProfileV1, "book": v1SellerBookA,
		},
	}
	histV1Seller, resV1Seller, sigsV1Seller := buildHistory(
		"v1-seller", pg5Ed25519Identity(t, hV1A.seller.ownKey), pg3Pub(hV1A.seller.ownKey), nil,
		DealAudienceHistory, "Seller Auditor", selV1Seller, map[string]any{hV1A.dealID: v1SellerMemberA},
	)

	// Nested v0 deal with cadence chain -> proves directory input matters!
	v0WithCad := pg5CloneMap(t, v0BuyerHist)
	cadForHist := pg5BuildCadenceChain(
		t, "hist-cad", v0BuyerStmt, nil, nil, cpKey, cpKey, witKey, pg5WitnessURL,
		"deal-cadence/hist", mmr.LeafFormatCLL02, false, 0, pg5BaseTime.Add(4*time.Minute),
	)
	cExts, ok := v0WithCad["extensions"].(map[string]any)
	require.True(t, ok)
	cExts[DealParentWitnessExtension] = pg5ParentWitnessBlock(t, cadForHist.Chain)
	selCad := []any{
		map[string]any{"deal_id": pg5DealA, "bundle_digest": JCSDigest(v0WithCad), "steps_after_checkpoint": json.Number("0")},
	}
	histWithCad, resWithCad, sigsWithCad := buildHistory("with-cad", holderID, pg3Pub(holderKey), nil, DealAudienceHistory, "Auditor Example", selCad, map[string]any{pg5DealA: v0WithCad})

	// Nested ML-DSA-65 deal -> proves keys input matters!
	_, mldsaID, _, mldsaKey := pg5MLDSA65Key(t, "hist-mldsa")
	mldsaDeal, _, _ := pg5V0BundleForAudience(
		t, "hist-mldsa-deal", pg5DealA, dealRoleBuyer, DealAudienceHistory,
		mldsaID, nil, []cosekey.Key{mldsaKey}, cpKey, pg5BaseTime,
	)
	selMLDSA := []any{
		map[string]any{"deal_id": pg5DealA, "bundle_digest": JCSDigest(mldsaDeal), "steps_after_checkpoint": json.Number("0")},
	}
	histMLDSA, resMLDSA, sigsMLDSA := buildHistory("mldsa", mldsaID, nil, []cosekey.Key{mldsaKey}, DealAudienceHistory, "Auditor Example", selMLDSA, map[string]any{pg5DealA: mldsaDeal})

	// Record helper for historyEntry cases with mandatory expected-status check.
	runHistCase := func(name, wantStatus string, val map[string]any, res aacbundle.VerificationResult, sigs map[string]string, dir *witness.Directory, keys ...cosekey.Key) {
		entry, claim := historyEntry(val, res, sigs, dir, keys...)
		if wantStatus != "" {
			require.Equal(t, wantStatus, entry["status"], "%s: findings=%v", name, entry["findings"])
		}
		eJCS, eSum := pg3JCS(t, entry)
		cJCS, cSum := pg3JCS(t, claim)
		fix.HistoryEntry = append(fix.HistoryEntry, pg5HistoryEntryCase{
			Name: name, EntryJCS: eJCS, EntrySHA256: eSum, ClaimJCS: cJCS, ClaimSHA256: cSum,
		})
	}

	// Success & input-sensitivity cases.
	runHistCase("valid_two_v0_buyer_and_seller", "pass", histTwoV0, resTwoV0, sigsTwoV0, nil)
	runHistCase("valid_keep_v0_disclosed", "pass", histKeep, resKeep, sigsKeep, nil)
	runHistCase("valid_v1_buyer", "pass", histV1Buyer, resV1Buyer, sigsV1Buyer, nil)
	runHistCase("valid_v1_seller", "pass", histV1Seller, resV1Seller, sigsV1Seller, nil)
	runHistCase("valid_cadence_with_trusted_dir", "pass", histWithCad, resWithCad, sigsWithCad, &dirTrusted)
	runHistCase("cadence_without_dir_still_valid_withheld_witness", "pass", histWithCad, resWithCad, sigsWithCad, nil)
	runHistCase("cadence_with_wrong_dir_invalid", "fail", histWithCad, resWithCad, sigsWithCad, &dirWrong)
	runHistCase("valid_mldsa_with_key", "pass", histMLDSA, resMLDSA, sigsMLDSA, nil, mldsaKey)
	runHistCase("incomplete_mldsa_without_key", "incomplete", histMLDSA, resMLDSA, sigsMLDSA, nil)

	// Refusal cases covering every single finding in deal_verify_history.go!
	// a) selection_record_unverified (no matching disclosures in res).
	runHistCase("fail_selection_record_unverified", "fail", histTwoV0, aacbundle.VerificationResult{}, sigsTwoV0, nil)
	// b) selection_record_unsigned (empty sigs map).
	runHistCase("fail_selection_record_unsigned", "fail", histTwoV0, resTwoV0, map[string]string{}, nil)
	// c) selection_record_not_root.
	notRoot := pg5CloneMap(t, histTwoV0)
	notRoot["root"] = pg3Hex32("other-root")
	runHistCase("fail_selection_record_not_root", "fail", notRoot, resTwoV0, sigsTwoV0, nil)
	// d) not_a_history_log.
	badLog := pg5CloneMap(t, histTwoV0)
	cc, ok := badLog["completeness_certificate"].(map[string]any)
	require.True(t, ok)
	cc["log_id"] = "deal/not-a-history-log"
	runHistCase("fail_not_a_history_log", "fail", badLog, resTwoV0, sigsTwoV0, nil)
	// e) selection_not_sealed.
	notSealed := pg5CloneMap(t, histTwoV0)
	nsExt := pg5HistoryExt(t, notSealed)
	nsExt["selection"] = []any{selTwoV0[0]}
	runHistCase("fail_selection_not_sealed", "fail", notSealed, resTwoV0, sigsTwoV0, nil)
	// f) selection_recipient_missing.
	histNoRecip, resNoRecip, sigsNoRecip := buildHistory("no-recip", holderID, pg3Pub(holderKey), nil, DealAudienceHistory, "   ", selTwoV0, carriedTwoV0)
	runHistCase("fail_selection_recipient_missing", "fail", histNoRecip, resNoRecip, sigsNoRecip, nil)
	// g) selection_audience_not_history.
	histBadAud, resBadAud, sigsBadAud := buildHistory("bad-aud", holderID, pg3Pub(holderKey), nil, dealprofile.AudienceCounterparty, "Peer", selTwoV0, carriedTwoV0)
	runHistCase("fail_selection_audience_not_history", "fail", histBadAud, resBadAud, sigsBadAud, nil)
	// h) selection_missing.
	histEmptySel, resEmptySel, sigsEmptySel := buildHistory("empty-sel", holderID, pg3Pub(holderKey), nil, DealAudienceHistory, "Auditor", []any{}, map[string]any{})
	runHistCase("fail_selection_missing", "fail", histEmptySel, resEmptySel, sigsEmptySel, nil)
	// i) selection_entry_malformed (negative steps, duplicate deal, bad v1 book).
	malformedSel := []any{
		map[string]any{"deal_id": pg5DealA, "bundle_digest": JCSDigest(v0BuyerHist), "steps_after_checkpoint": json.Number("-1")},
		map[string]any{"deal_id": pg5DealB, "bundle_digest": JCSDigest(v0SellerHist), "steps_after_checkpoint": json.Number("0")},
		map[string]any{"deal_id": pg5DealB, "bundle_digest": JCSDigest(v0SellerHist), "steps_after_checkpoint": json.Number("0")},
		map[string]any{"deal_id": pg5DealC, "bundle_digest": JCSDigest(v0OtherSigner), "steps_after_checkpoint": json.Number("0"), "profile": "wrong-profile", "book": map[string]any{"log_id": "bad"}},
	}
	histMalf, resMalf, sigsMalf := buildHistory("malformed-entry", holderID, pg3Pub(holderKey), nil, DealAudienceHistory, "Auditor", malformedSel, map[string]any{pg5DealB: v0SellerHist})
	runHistCase("fail_selection_entry_malformed", "fail", histMalf, resMalf, sigsMalf, nil)
	// j) deal_book_repeated (two v1 entries naming same book log_id).
	selDupBook := []any{
		map[string]any{"deal_id": hV1A.dealID, "bundle_digest": JCSDigest(v1BuyerMemberA), "steps_after_checkpoint": json.Number("0"), "profile": historyProfileV1, "book": v1BuyerBookA},
		map[string]any{"deal_id": hV1B.dealID, "bundle_digest": JCSDigest(v1BuyerMemberB), "steps_after_checkpoint": json.Number("0"), "profile": historyProfileV1, "book": v1BuyerBookA},
	}
	histDupBook, resDupBook, sigsDupBook := buildHistory(
		"dup-book", pg5Ed25519Identity(t, hV1A.buyer.ownKey), pg3Pub(hV1A.buyer.ownKey), nil,
		DealAudienceHistory, "Auditor", selDupBook, map[string]any{hV1A.dealID: v1BuyerMemberA, hV1B.dealID: v1BuyerMemberB},
	)
	runHistCase("fail_deal_book_repeated", "fail", histDupBook, resDupBook, sigsDupBook, nil)
	// k) deal_not_in_selection (extra carried deal).
	extraDeal := pg5CloneMap(t, histTwoV0)
	edCarried := pg5HistoryCarried(t, extraDeal)
	edCarried[pg5DealC] = v0OtherSigner
	runHistCase("fail_deal_not_in_selection", "fail", extraDeal, resTwoV0, sigsTwoV0, nil)
	// l) deal_missing.
	missingDeal := pg5CloneMap(t, histTwoV0)
	delete(pg5HistoryCarried(t, missingDeal), pg5DealB)
	runHistCase("fail_deal_missing", "fail", missingDeal, resTwoV0, sigsTwoV0, nil)
	// m) deal_not_a_bundle.
	notABundle := pg5CloneMap(t, histTwoV0)
	pg5HistoryCarried(t, notABundle)[pg5DealB] = map[string]any{"bundle_kind": "wrong"}
	runHistCase("fail_deal_not_a_bundle", "fail", notABundle, resTwoV0, sigsTwoV0, nil)
	// n) deal_bundle_not_the_selected_one (digest mismatch).
	wrongDig := pg5CloneMap(t, histTwoV0)
	pg5HistoryCarried(t, wrongDig)[pg5DealB] = pg5CloneMap(t, v0BuyerHist)
	runHistCase("fail_deal_bundle_digest_and_log_mismatch", "fail", wrongDig, resTwoV0, sigsTwoV0, nil)
	// o) deal_log_unbound (checkpoint deleted from nested bundle).
	noCP := pg5CloneMap(t, v0BuyerHist)
	delete(noCP, "checkpoint")
	selNoCP := []any{map[string]any{"deal_id": pg5DealA, "bundle_digest": JCSDigest(noCP), "steps_after_checkpoint": json.Number("0")}}
	histNoCP, resNoCP, sigsNoCP := buildHistory("no-cp", holderID, pg3Pub(holderKey), nil, DealAudienceHistory, "Auditor", selNoCP, map[string]any{pg5DealA: noCP})
	runHistCase("fail_deal_log_unbound", "fail", histNoCP, resNoCP, sigsNoCP, nil)
	// p) deal_not_withheld_form (v1 deal carrying extra non-withheld member).
	badWithheld := pg5CloneMap(t, v1BuyerMemberA)
	badWithheld["extra_forbidden"] = true
	selBadW := []any{map[string]any{"deal_id": hV1A.dealID, "bundle_digest": JCSDigest(badWithheld), "steps_after_checkpoint": json.Number("0"), "profile": historyProfileV1, "book": v1BuyerBookA}}
	histBadW, resBadW, sigsBadW := buildHistory("bad-withheld", pg5Ed25519Identity(t, hV1A.buyer.ownKey), pg3Pub(hV1A.buyer.ownKey), nil, DealAudienceHistory, "Auditor", selBadW, map[string]any{hV1A.dealID: badWithheld})
	runHistCase("fail_deal_not_withheld_form", "fail", histBadW, resBadW, sigsBadW, nil)
	// q) deal_audience_not_selected & deal_payload_disclosed (keep bundle inside history selection).
	selKeepInHist := []any{map[string]any{"deal_id": pg5DealA, "bundle_digest": JCSDigest(v0BuyerKeep), "steps_after_checkpoint": json.Number("0")}}
	histKeepInHist, resKeepInHist, sigsKeepInHist := buildHistory("keep-in-hist", holderID, pg3Pub(holderKey), nil, DealAudienceHistory, "Auditor", selKeepInHist, map[string]any{pg5DealA: v0BuyerKeep})
	runHistCase("fail_deal_audience_and_payload_disclosed", "fail", histKeepInHist, resKeepInHist, sigsKeepInHist, nil)
	// r) deal_record_unsigned.
	unsDeal := pg5CloneMap(t, v0BuyerHist)
	uRecs, ok := unsDeal["records"].([]any)
	require.True(t, ok)
	uRec0, ok := uRecs[0].(map[string]any)
	require.True(t, ok)
	delete(uRec0, "key_id")
	selUns := []any{map[string]any{"deal_id": pg5DealA, "bundle_digest": JCSDigest(unsDeal), "steps_after_checkpoint": json.Number("0")}}
	histUns, resUns, sigsUns := buildHistory("unsigned-rec", holderID, pg3Pub(holderKey), nil, DealAudienceHistory, "Auditor", selUns, map[string]any{pg5DealA: unsDeal})
	runHistCase("fail_deal_record_unsigned", "fail", histUns, resUns, sigsUns, nil)
	// s) deal_signed_by_other_key + deal_signers_differ (buyer deal signed by holderKey + second deal signed by otherKey).
	selMixed := []any{
		map[string]any{"deal_id": pg5DealA, "bundle_digest": JCSDigest(v0BuyerHist), "steps_after_checkpoint": json.Number("0")},
		map[string]any{"deal_id": pg5DealC, "bundle_digest": JCSDigest(v0OtherSigner), "steps_after_checkpoint": json.Number("0")},
	}
	histMixed, resMixed, sigsMixed := buildHistory("mixed-signers", holderID, pg3Pub(holderKey), nil, DealAudienceHistory, "Auditor", selMixed, map[string]any{pg5DealA: v0BuyerHist, pg5DealC: v0OtherSigner})
	runHistCase("fail_deal_signed_by_other_key_and_signers_differ", "fail", histMixed, resMixed, sigsMixed, nil)

	// 7. Real CLI `deal history` + `deal verify --bundle` end-to-end against temp profile (XDG_CONFIG_HOME).
	{
		cliDir := t.TempDir()
		histOutPath := filepath.Join(cliDir, "cli-history.json")
		existingPath := pg5WriteFile(t, cliDir, "occupied-history.json", []byte("do-not-overwrite-history"))

		// Existing --out refused before sealing, leaving file and DB untouched.
		hCLI := pg3MakeAgreedDeal(t, "hist-cli", false)
		hCLI.buyer.close()
		prof := hCLI.buyer.session.p

		dbBefore, _, dErr := cli.SqliteConnection(prof)
		require.NoError(t, dErr)
		var discBefore int
		require.NoError(t, dbBefore.QueryRowContext(ctx, `SELECT COUNT(*) FROM deal_disclosures`).Scan(&discBefore))
		require.NoError(t, dbBefore.Close())

		_, _, occErr := pg5RunVerifyCLI(t, &prof, "deal", "history", "--deal", hCLI.dealID, "--to", "Auditor Example", "--out", existingPath)
		require.Error(t, occErr)
		occBytes, rErr := os.ReadFile(existingPath)
		require.NoError(t, rErr)
		require.Equal(t, "do-not-overwrite-history", string(occBytes))

		dbAfterRef, _, dErr := cli.SqliteConnection(prof)
		require.NoError(t, dErr)
		var discAfterRef int
		require.NoError(t, dbAfterRef.QueryRowContext(ctx, `SELECT COUNT(*) FROM deal_disclosures`).Scan(&discAfterRef))
		require.NoError(t, dbAfterRef.Close())
		require.Equal(t, discBefore, discAfterRef, "refused deal history must store no disclosure row")

		fix.CLIEndToEnd = append(fix.CLIEndToEnd, pg5HistoryCLICase{
			Name:              "cli_history_existing_out_refused",
			ExitError:         true,
			ErrorText:         pg3NormPath(occErr.Error(), cliDir),
			DisclosureRowCnt:  discAfterRef,
			ExistingUnchanged: string(occBytes) == "do-not-overwrite-history",
		})

		// Real `deal history` writes file & records disclosure row.
		_, _, hErr := pg5RunVerifyCLI(t, &prof, "deal", "history", "--deal", hCLI.dealID, "--to", "Auditor Example", "--out", histOutPath)
		require.NoError(t, hErr)
		histRaw, rErr := os.ReadFile(histOutPath)
		require.NoError(t, rErr)
		pg3RequireUniqueJSONKeys(t, histRaw)

		dbAfterOK, _, dErr := cli.SqliteConnection(prof)
		require.NoError(t, dErr)
		var discAfterOK int
		require.NoError(t, dbAfterOK.QueryRowContext(ctx, `SELECT COUNT(*) FROM deal_disclosures`).Scan(&discAfterOK))
		require.NoError(t, dbAfterOK.Close())
		require.Greater(t, discAfterOK, discBefore, "deal history must record disclosure row in DB")

		// Verify the deterministic `histTwoV0` bundle via `deal verify --bundle` (zero wall clock!)
		// and pin ONLY exit, refusal text, and the `x-history-selection/v0` entry.
		detHistPath := pg5WriteFile(t, cliDir, "det-history-valid.json", pg3Marshal(t, histTwoV0))
		vOut, _, vErr := pg5RunVerifyCLI(t, nil, "verify", "--bundle", detHistPath)
		vRep := pg5DecodeJSON(t, []byte(vOut))
		hExt := pg5ExtractExtension(t, vRep, HistorySelectionExtension)
		hExtJCS, hExtSum := pg3JCS(t, hExt)
		fix.CLIEndToEnd = append(fix.CLIEndToEnd, pg5HistoryCLICase{
			Name:             "cli_verify_valid_history_extension",
			ExitError:        vErr != nil,
			HistoryEntryJCS:  hExtJCS,
			HistoryEntrySum:  hExtSum,
			DisclosureRowCnt: discAfterOK,
		})

		// Also verify the CLI-produced History file succeeds with exit 0!
		cliVOut, _, cliVErr := pg5RunVerifyCLI(t, nil, "verify", "--bundle", histOutPath)
		require.NoError(t, cliVErr, cliVOut)
		cliVRep := pg5DecodeJSON(t, []byte(cliVOut))
		cliHExt := pg5ExtractExtension(t, cliVRep, HistorySelectionExtension)
		require.Equal(t, "pass", cliHExt["status"])

		// Tampered History bundle via `deal verify --bundle` -> non-zero exit + selection_not_sealed.
		detTamperedPath := pg5WriteFile(t, cliDir, "det-history-tampered.json", pg3Marshal(t, notSealed))
		tOut, _, tErr := pg5RunVerifyCLI(t, nil, "verify", "--bundle", detTamperedPath)
		tRep := pg5DecodeJSON(t, []byte(tOut))
		tExt := pg5ExtractExtension(t, tRep, HistorySelectionExtension)
		tExtJCS, tExtSum := pg3JCS(t, tExt)
		tRow := pg5HistoryCLICase{
			Name:            "cli_verify_tampered_history_fails",
			ExitError:       tErr != nil,
			HistoryEntryJCS: tExtJCS,
			HistoryEntrySum: tExtSum,
		}
		if tErr != nil {
			tRow.ErrorText = pg3NormPath(tErr.Error(), cliDir)
		}
		fix.CLIEndToEnd = append(fix.CLIEndToEnd, tRow)
	}

	pg5Compare(t, "verify_history.json", pg3Marshal(t, fix))
}

func pg5HistoryExt(t *testing.T, b map[string]any) map[string]any {
	t.Helper()
	exts, ok := b["extensions"].(map[string]any)
	require.True(t, ok)
	ext, ok := exts[HistorySelectionExtension].(map[string]any)
	require.True(t, ok)
	return ext
}

func pg5HistoryCarried(t *testing.T, b map[string]any) map[string]any {
	t.Helper()
	ext := pg5HistoryExt(t, b)
	carried, ok := ext["deals"].(map[string]any)
	require.True(t, ok)
	return carried
}
