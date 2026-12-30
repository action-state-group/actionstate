// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"math"
	"strings"
	"testing"
	"testing/cryptotest"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	emit "github.com/action-state-group/capsule-evidence/go"
	"github.com/action-state-group/checkpointed-local-log/go/checkpoint"
	"github.com/action-state-group/checkpointed-local-log/go/cll"
	"github.com/action-state-group/checkpointed-local-log/go/mmr"
	"github.com/action-state-group/checkpointed-local-log/go/witness"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Fixed-byte characterization tests for deal_report.go (non-HTML functions;
// actionstate#4054 Group 6, sub-group 1).
//
// Expected bytes under testdata/pinned/group6/report.json come from
// `git archive deal/go/v0.51.0` via PINNED_GROUP6_OUT.
// HTML page rendering (`dealReportHTML`) is tested in a separate file.

type pg6ReportErr = pgSharedErr

type pg6ReportJSONResult struct {
	JCS            string           `json:"jcs,omitempty"`
	Digest         string           `json:"digest,omitempty"`
	ReturnedJCS    string           `json:"returned_jcs,omitempty"`
	StoreBefore    *pg6StoreSummary `json:"store_before,omitempty"`
	StoreAfter     *pg6StoreSummary `json:"store_after,omitempty"`
	StoreUnchanged *bool            `json:"store_unchanged,omitempty"`
	Err            *pg6ReportErr    `json:"err,omitempty"`
}

type pg6BundleCase struct {
	BundleJCS          string           `json:"bundle_jcs,omitempty"`
	BundleDigest       string           `json:"bundle_digest,omitempty"`
	HostCadence        string           `json:"host_cadence_jcs,omitempty"`
	ReportAtZero       bool             `json:"report_at_zero,omitempty"`
	ReturnedBundleJCS  string           `json:"returned_bundle_jcs,omitempty"`
	ReturnedCadenceJCS string           `json:"returned_cadence_jcs,omitempty"`
	StoreBefore        *pg6StoreSummary `json:"store_before,omitempty"`
	StoreAfter         *pg6StoreSummary `json:"store_after,omitempty"`
	StoreUnchanged     *bool            `json:"store_unchanged,omitempty"`
	Err                *pg6ReportErr    `json:"err,omitempty"`
}

type pg6ReportFixture struct {
	JudgedSection     map[string]pg6ReportJSONResult `json:"judged_section"`
	DealRefereeOf     map[string]string              `json:"deal_referee_of"`
	CountersignRefuse map[string]*pg6ReportErr       `json:"page_countersign_refusal"`
	DealPageTitle     map[string]string              `json:"deal_page_title"`
	DealPageReport    map[string]pg6ReportJSONResult `json:"deal_page_report"`
	DealStepLine      map[string]string              `json:"deal_step_line"`
	BundleJSON        map[string]pg6ReportJSONResult `json:"bundle_json"`
	StringList        map[string]pg6ReportJSONResult `json:"string_list"`
	ToldItems         map[string]pg6ReportJSONResult `json:"told_items"`
	BoundsOpenings    map[string]pg6ReportJSONResult `json:"bounds_openings"`
	CardOpenings      map[string]pg6ReportJSONResult `json:"card_openings"`
	OutcomeAndCov     map[string]pg6ReportJSONResult `json:"outcome_and_coverage"`
	ReportExtension   map[string]pg6ReportJSONResult `json:"deal_report_extension"`
	ReportBundle      map[string]pg6BundleCase       `json:"deal_report_bundle"`
}

func pg6ErrVal(err error) *pg6ReportErr {
	return pgSharedErrVal(err)
}

func pg6JSONRes(t *testing.T, v any, err error) pg6ReportJSONResult {
	t.Helper()
	if err != nil {
		retJCS, _ := pg3JCS(t, v)
		return pg6ReportJSONResult{ReturnedJCS: retJCS, Err: pg6ErrVal(err)}
	}
	jcs, dig := pg3JCS(t, v)
	return pg6ReportJSONResult{JCS: jcs, Digest: dig}
}

// pg6NormalizeStandaloneBundle checks every wall-clock field of a bundle with a
// standalone x-deal-report/v0 section (verifying CheckDealStandaloneReport first,
// verifying record.timestamp within [lo, hi], verifying x-deal-v0's
// report_capsule_id matches record.capsule_id, and checking agent_input is
// untouched), then replaces only the three wall-clock-dependent record fields
// and the matching report_capsule_id pointer for deterministic pinning.
func pg6NormalizeStandaloneBundle(t *testing.T, b map[string]any, lo, hi, wantCPTime time.Time) map[string]any {
	t.Helper()
	require.NoError(t, checkProducedReport(b))
	raw, err := json.Marshal(b)
	require.NoError(t, err)
	cloned := pg6DecodeJSON(t, raw)

	gotCPTime := pgSharedCheckBundleCheckpointTimes(t, cloned)
	require.True(t, gotCPTime.Equal(wantCPTime.UTC().Truncate(time.Second)),
		"standalone bundle checkpoint time %s must equal input time %s", gotCPTime, wantCPTime)

	exts, ok := cloned["extensions"].(map[string]any)
	require.True(t, ok, "extensions must be an object")
	sr, ok := exts[dealprofile.ReportExtension].(map[string]any)
	require.True(t, ok, "expected standalone x-deal-report/v0 section")
	rec, ok := sr["record"].(map[string]any)
	require.True(t, ok, "expected standalone record object")

	ts, ok := rec["timestamp"].(string)
	require.True(t, ok, "standalone record timestamp must be string")
	pg6CheckRFC3339SecInWindow(t, ts, lo, hi)

	// Tie agent_input.report.lifecycle.as_of directly to the bound checkpoint time.
	if ai, ok := sr["agent_input"].(map[string]any); ok {
		if rep, ok := ai["report"].(map[string]any); ok {
			if lc, ok := rep["lifecycle"].(map[string]any); ok {
				if asOf, ok := lc["as_of"].(string); ok {
					require.Equal(t, gotCPTime.Format(time.RFC3339), asOf, "standalone report lifecycle.as_of must equal bound checkpoint time")
				}
			}
		}
	}

	cid, ok := rec["capsule_id"].(string)
	require.True(t, ok && len(cid) == 64, "standalone capsule_id must be 64-char hex")
	sig, ok := rec["signature"].(string)
	require.True(t, ok && len(sig) > 0, "standalone signature must be non-empty")

	v0Ext, ok := exts[dealprofile.Profile].(map[string]any)
	require.True(t, ok, "expected x-deal-v0 extension")
	ptr, ok := v0Ext[dealprofile.ReportPointer].(string)
	require.True(t, ok)
	require.Equal(t, cid, ptr, "report_capsule_id must equal standalone record.capsule_id")

	rec["timestamp"] = pg6WallPH
	rec["capsule_id"] = pg6DigPH
	rec["signature"] = pg6SigPH
	v0Ext[dealprofile.ReportPointer] = pg6DigPH
	return cloned
}

func pg6PinnedJudgedSection(t *testing.T) map[string]pg6ReportJSONResult {
	t.Helper()
	pack := []byte(`{"contract_ref":"asg/pinned-rules@0.1.0","clauses":[{"id":"c.one","label":"Clause One"},{"id":"c.two","label":"Clause Two"},{"id":"c.three","label":"Clause Three"},{"id":"c.empty","label":""}]}`)
	book := map[string]any{"deal_id": pg6DealID, "seq": json.Number("2")}
	bookDigest, err := canonical.JSONDigest(book)
	require.NoError(t, err)

	makeBundle := func(settled bool, withBook bool) map[string]any {
		exts := map[string]any{
			DealReportExtension: map[string]any{
				"agent_input": map[string]any{"settled": settled},
			},
		}
		if withBook {
			exts["x-deal-v1"] = map[string]any{"book": book}
		}
		return map[string]any{
			"records": []any{
				map[string]any{"capsule_id": "rec-a"},
				map[string]any{"capsule_id": "rec-b"},
			},
			"extensions": exts,
		}
	}

	claim := func(req, contract, tier, verdict, rationale string, evIDs []string, pinDigest, modelID, judgedBook string) map[string]any {
		evs := make([]any, len(evIDs))
		for i, id := range evIDs {
			evs[i] = map[string]any{"digest": id}
		}
		m := map[string]any{
			"requirement_ref": req,
			"contract_ref":    contract,
			"tier":            tier,
			"verdict":         verdict,
			"x-rationale":     rationale,
			"evidence":        evs,
		}
		if pinDigest != "" || modelID != "" {
			pin := map[string]any{}
			if pinDigest != "" {
				pin["pin_digest"] = pinDigest
			}
			if modelID != "" {
				pin["pin"] = map[string]any{"model_id": modelID}
			}
			m["x-judge-pin"] = pin
		}
		if judgedBook != "" {
			m["x-judged-book"] = judgedBook
		}
		return m
	}

	marshalClaims := func(claims ...map[string]any) []byte {
		raw, mErr := json.Marshal(map[string]any{"claims": claims})
		require.NoError(t, mErr)
		return raw
	}

	out := map[string]pg6ReportJSONResult{}
	run := func(name string, b map[string]any, res, pk []byte) {
		got, jErr := judgedSection(b, res, pk)
		out[name] = pg6JSONRes(t, got, jErr)
	}

	// Success paths covering model, code_check, not_judged, same_book true/false/absent, same model repeated.
	run("ok_mixed_rows_same_book_true", makeBundle(true, true), marshalClaims(
		claim("c.one", "asg/pinned-rules@0.1.0", "judged", "met", "model matched", []string{"rec-a"}, "pin-1", "synthetic-model:v1", bookDigest),
		claim("c.two", "asg/pinned-rules@0.1.0", "recomputed", "met", "recomputed in code", []string{"rec-a", "rec-b"}, "", "", bookDigest),
		claim("c.three", "asg/pinned-rules@0.1.0", "judged", "unmet", "no model pin", []string{"rec-b"}, "pin-only-no-model", "", bookDigest),
	), pack)
	run("ok_same_model_two_rows_pin_without_digest_not_judged", makeBundle(true, true), marshalClaims(
		claim("c.one", "asg/pinned-rules@0.1.0", "judged", "met", "first", []string{"rec-a"}, "pin-1", "synthetic-model:v1", bookDigest),
		claim("c.two", "asg/pinned-rules@0.1.0", "judged", "met", "second same model", []string{"rec-b"}, "pin-2", "synthetic-model:v1", bookDigest),
		claim("c.three", "asg/pinned-rules@0.1.0", "judged", "uncertain", "model without digest", []string{"rec-a"}, "", "synthetic-model:v1", bookDigest),
	), pack)
	run("ok_same_book_false_second_claim_mismatch", makeBundle(true, true), marshalClaims(
		claim("c.one", "asg/pinned-rules@0.1.0", "recomputed", "met", "matches book", []string{"rec-a"}, "", "", bookDigest),
		claim("c.two", "asg/pinned-rules@0.1.0", "recomputed", "met", "wrong book", []string{"rec-b"}, "", "", "0000"),
	), pack)
	run("ok_same_book_false_no_v1_book", makeBundle(true, false), marshalClaims(
		claim("c.one", "asg/pinned-rules@0.1.0", "recomputed", "met", "no v1 block", []string{"rec-a"}, "", "", bookDigest),
	), pack)

	// Refusals.
	run("refuse_bad_result_json", makeBundle(true, true), []byte("{bad"), pack)
	run("refuse_empty_claims", makeBundle(true, true), []byte(`{"claims":[]}`), pack)
	run("refuse_bad_pack_json", makeBundle(true, true), marshalClaims(
		claim("c.one", "asg/pinned-rules@0.1.0", "recomputed", "met", "", []string{"rec-a"}, "", "", ""),
	), []byte("{bad"))
	run("refuse_pack_missing_contract_ref", makeBundle(true, true), marshalClaims(
		claim("c.one", "asg/pinned-rules@0.1.0", "recomputed", "met", "", []string{"rec-a"}, "", "", ""),
	), []byte(`{"contract_ref":"","clauses":[{"id":"c.one","label":"One"}]}`))
	run("refuse_unsettled_false", makeBundle(false, true), marshalClaims(
		claim("c.one", "asg/pinned-rules@0.1.0", "recomputed", "met", "", []string{"rec-a"}, "", "", ""),
	), pack)
	run("refuse_unsettled_no_report_ext", map[string]any{"records": []any{map[string]any{"capsule_id": "rec-a"}}}, marshalClaims(
		claim("c.one", "asg/pinned-rules@0.1.0", "recomputed", "met", "", []string{"rec-a"}, "", "", ""),
	), pack)
	run("refuse_wrong_contract_ref", makeBundle(true, true), marshalClaims(
		claim("c.one", "asg/other-pack@0.1.0", "recomputed", "met", "", []string{"rec-a"}, "", "", ""),
	), pack)
	run("refuse_unknown_requirement", makeBundle(true, true), marshalClaims(
		claim("c.unknown", "asg/pinned-rules@0.1.0", "recomputed", "met", "", []string{"rec-a"}, "", "", ""),
	), pack)
	run("refuse_empty_clause_label", makeBundle(true, true), marshalClaims(
		claim("c.empty", "asg/pinned-rules@0.1.0", "recomputed", "met", "", []string{"rec-a"}, "", "", ""),
	), pack)
	run("refuse_empty_evidence", makeBundle(true, true), marshalClaims(
		claim("c.one", "asg/pinned-rules@0.1.0", "recomputed", "met", "", nil, "", "", ""),
	), pack)
	run("refuse_evidence_not_in_bundle_second_entry", makeBundle(true, true), marshalClaims(
		claim("c.one", "asg/pinned-rules@0.1.0", "recomputed", "met", "", []string{"rec-a", "rec-missing"}, "", "", ""),
	), pack)
	run("refuse_two_models", makeBundle(true, true), marshalClaims(
		claim("c.one", "asg/pinned-rules@0.1.0", "judged", "met", "", []string{"rec-a"}, "pin-1", "synthetic-model:a", ""),
		claim("c.two", "asg/pinned-rules@0.1.0", "judged", "met", "", []string{"rec-b"}, "pin-2", "synthetic-model:b", ""),
	), pack)

	return out
}

func pg6PinnedDealPageTitleAndReport(t *testing.T) (titles map[string]string, reports map[string]pg6ReportJSONResult) {
	t.Helper()
	inlineBundle := func(audience, text string) map[string]any {
		rep := map[string]any{"audience": audience}
		if text != "" {
			rep["asked_opening"] = map[string]any{"text": text}
		}
		return map[string]any{
			"extensions": map[string]any{dealprofile.Profile: rep},
		}
	}

	words120 := strings.Repeat("a", 120)
	words121 := strings.Repeat("é", 121)

	titles = map[string]string{
		"counterparty":             dealPageTitle(inlineBundle(dealprofile.AudienceCounterparty, "secret words"), map[string]any{"asked": true}),
		"adjudicator":              dealPageTitle(inlineBundle(dealprofile.AudienceAdjudicator, "secret words"), map[string]any{"asked": true}),
		"keep_asked_verified":      dealPageTitle(inlineBundle(dealprofile.AudienceKeep, "Buy  one\tlamp\nplease"), map[string]any{"asked": true}),
		"keep_asked_not_verified":  dealPageTitle(inlineBundle(dealprofile.AudienceKeep, "Buy one lamp"), map[string]any{"asked": false}),
		"keep_asked_empty":         dealPageTitle(inlineBundle(dealprofile.AudienceKeep, "   \t\n  "), map[string]any{"asked": true}),
		"keep_controls_and_bidi":   dealPageTitle(inlineBundle(dealprofile.AudienceKeep, "Buy\x00 \x1b\u202eone\u200b lamp"), map[string]any{"asked": true}),
		"keep_only_controls":       dealPageTitle(inlineBundle(dealprofile.AudienceKeep, "\x00\x1b\u202e"), map[string]any{"asked": true}),
		"keep_exact_120_runes":     dealPageTitle(inlineBundle(dealprofile.AudienceKeep, words120), map[string]any{"asked": true}),
		"keep_121_multibyte_runes": dealPageTitle(inlineBundle(dealprofile.AudienceKeep, words121), map[string]any{"asked": true}),
		"no_report":                dealPageTitle(map[string]any{}, map[string]any{"asked": true}),
	}

	// Standalone, in-log sealed, inline, dangling pointer, empty.
	standaloneBundle := map[string]any{
		"extensions": map[string]any{
			dealprofile.Profile: map[string]any{dealprofile.ReportPointer: "rep-1"},
			dealprofile.ReportExtension: map[string]any{
				"record":      map[string]any{"capsule_id": "rep-1"},
				"agent_input": map[string]any{"report": map[string]any{"audience": "keep", "did_line": "standalone text"}},
			},
		},
	}
	inLogBundle := map[string]any{
		"disclosures": map[string]any{
			"rep-2": map[string]any{"agent_input": map[string]any{"report": map[string]any{"audience": "counterparty", "did_line": "in-log text"}}},
		},
		"extensions": map[string]any{
			dealprofile.Profile: map[string]any{dealprofile.ReportPointer: "rep-2"},
		},
	}
	danglingBundle := map[string]any{
		"extensions": map[string]any{
			dealprofile.Profile: map[string]any{dealprofile.ReportPointer: "rep-missing"},
		},
	}

	reports = map[string]pg6ReportJSONResult{
		"standalone":       pg6JSONRes(t, dealPageReport(standaloneBundle), nil),
		"in_log":           pg6JSONRes(t, dealPageReport(inLogBundle), nil),
		"inline":           pg6JSONRes(t, dealPageReport(inlineBundle("keep", "inline words")), nil),
		"dangling_pointer": pg6JSONRes(t, dealPageReport(danglingBundle), nil),
		"empty":            pg6JSONRes(t, dealPageReport(map[string]any{}), nil),
	}
	// dealReportOf must match dealPageReport identically.
	for name, b := range map[string]map[string]any{
		"standalone": standaloneBundle, "in_log": inLogBundle, "dangling_pointer": danglingBundle,
	} {
		assert.Equal(t, dealPageReport(b), dealReportOf(b), "dealReportOf mismatch on %s", name)
	}
	return titles, reports
}

func pg6PinnedStepLinesAndHelpers(t *testing.T) (
	stepLines map[string]string,
	bundleJSONOut map[string]pg6ReportJSONResult,
	strLists map[string]pg6ReportJSONResult,
	toldOut map[string]pg6ReportJSONResult,
	boundsOut map[string]pg6ReportJSONResult,
	cardsOut map[string]pg6ReportJSONResult,
	outcomeCov map[string]pg6ReportJSONResult,
) {
	t.Helper()
	stepLines = map[string]string{
		"disclosure_authorized_counterparty": dealStepLine(dealEvent{
			Kind: "disclosure",
			Disclosure: &dealDisclosure{
				To:           "counterparty",
				AuthorizedBy: "app-1",
				Fields: []dealDisclosureField{
					{Class: "phone", Value: "+1-555-0100"},
					{Class: "home_address", Value: "123 Maple St"},
				},
			},
		}, false),
		"disclosure_unauthorized_platform": dealStepLine(dealEvent{
			Kind: "disclosure",
			Disclosure: &dealDisclosure{
				To:     "platform",
				Who:    &dealWho{Name: "Relay Market"},
				Fields: []dealDisclosureField{{Class: "email", Value: "buyer@example.com"}},
			},
		}, false),
		"open": dealStepLine(dealEvent{
			Kind: "open",
			Open: &dealOpen{Intent: dealIntent{Verbatim: "buy one brass lamp"}},
		}, false),
		"message_shown": dealStepLine(dealEvent{
			Kind:    "message",
			Message: &dealMessage{From: "counterparty", Text: "Price is 45 USD"},
		}, true),
		"message_hidden": dealStepLine(dealEvent{
			Kind:    "message",
			Message: &dealMessage{From: "counterparty", Text: "Price is 45 USD"},
		}, false),
		"snapshot_plain": dealStepLine(dealEvent{
			Kind:     "snapshot",
			Snapshot: &dealSnapshot{Action: "pay"},
		}, false),
		"snapshot_with_desc": dealStepLine(dealEvent{
			Kind:     "snapshot",
			Snapshot: &dealSnapshot{Action: "pay", Description: "45 USD to Kettle Shop"},
		}, false),
		"snapshot_representing": dealStepLine(dealEvent{
			Kind:     "snapshot",
			Snapshot: &dealSnapshot{Action: "represent", Representing: &dealRepresenting{Class: "condition", Text: "minor scratch on base"}},
		}, false),
		"check_pass": dealStepLine(dealEvent{
			Kind:  "check",
			Check: &dealCheckResult{Verdict: "pass"},
		}, false),
		"check_pause_diffs": dealStepLine(dealEvent{
			Kind: "check",
			Check: &dealCheckResult{
				Verdict: "pause",
				Differences: []dealDifference{
					{Text: "First difference"},
					{Text: ""},
					{Text: "Second difference"},
				},
			},
		}, false),
		"default_close": dealStepLine(dealEvent{
			Kind:  "close",
			Close: &dealCloseResult{Outcome: "settled", Note: "delivered"},
		}, false),
	}

	type nestedCounts struct {
		Name   string   `json:"name"`
		Count  uint64   `json:"count"`
		Flag   bool     `json:"flag"`
		Values []uint64 `json:"values"`
	}
	vOK, errOK := bundleJSON(nestedCounts{Name: "rows", Count: 3, Flag: true, Values: []uint64{0, 42}})
	vNeg, errNeg := bundleJSON(map[string]any{"bad": -1})
	vFloat, errFloat := bundleJSON(map[string]any{"nested": []any{1.5}})
	vNaN, errNaN := bundleJSON(math.NaN())
	bundleJSONOut = map[string]pg6ReportJSONResult{
		"ok_nested_counts": pg6JSONRes(t, vOK, errOK),
		"err_negative":     pg6JSONRes(t, vNeg, errNeg),
		"err_float":        pg6JSONRes(t, vFloat, errFloat),
		"err_nan":          pg6JSONRes(t, vNaN, errNaN),
	}

	strLists = map[string]pg6ReportJSONResult{
		"empty": pg6JSONRes(t, stringList(nil), nil),
		"two":   pg6JSONRes(t, stringList([]string{"capsulectl 0.51.0", "capsulectl-deal 0.51.0"}), nil),
	}

	sampleTold := []dealToldItem{
		{
			At:        "2026-02-10T12:01:00Z",
			To:        "Kettle Shop",
			ToKind:    "counterparty",
			Fields:    []dealDisclosureField{{Class: "phone", Value: "+1-555-0100"}, {Class: "home_address", Value: "123 Maple St"}},
			Authority: "approval",
			Steps:     []string{"step-1", "step-2"},
		},
		{
			At:        "2026-02-10T12:02:00Z",
			To:        "Relay Market",
			ToKind:    "platform",
			Fields:    []dealDisclosureField{{Class: "email", Value: "buyer@example.com"}},
			Authority: "none",
			Reason:    "no prior approval",
			Steps:     []string{"step-3"},
		},
		{
			At:        "2026-02-10T12:03:00Z",
			To:        "Courier Co",
			ToKind:    "other",
			Fields:    []dealDisclosureField{{Class: "pickup_location", Value: "Locker 7"}},
			Authority: "approval",
			Steps:     []string{"step-4"},
		},
	}
	toldOut = map[string]pg6ReportJSONResult{
		"with_values":    pg6JSONRes(t, toldItems(sampleTold, true), nil),
		"without_values": pg6JSONRes(t, toldItems(sampleTold, false), nil),
	}

	sellerOpenWithBounds := pg6OpenEvent(dealRoleSeller)
	sellerEvValid := sealedEvent{
		CapsuleID: "step-bounds-ok",
		Event:     pg3FixEvent(pg6DealID, nil, pg6BaseTime, sellerOpenWithBounds),
	}
	sellerEvNoNonce := sellerEvValid
	sellerEvNoNonce.CapsuleID = "step-bounds-nononce"
	sellerEvNoNonce.Event.Nonces = map[string]string{"verbatim": sellerEvValid.Event.Nonces["verbatim"]}
	buyerEvNoBounds := sealedEvent{
		CapsuleID: "step-buyer",
		Event:     pg3FixEvent(pg6DealID, nil, pg6BaseTime, pg6OpenEvent(dealRoleBuyer)),
	}
	boundsOut = map[string]pg6ReportJSONResult{
		"mixed_events": pg6JSONRes(t, boundsOpenings([]sealedEvent{buyerEvNoBounds, sellerEvNoNonce, sellerEvValid}), nil),
		"empty":        pg6JSONRes(t, boundsOpenings(nil), nil),
	}

	chk1 := sealedEvent{
		CapsuleID: "chk-1",
		Event: dealEvent{
			Kind:   "check",
			Check:  &dealCheckResult{Action: "pay", Verdict: "pause", Card: "CARD-1"},
			Nonces: map[string]string{"card": "nonce-card-1"},
		},
	}
	chk2 := sealedEvent{
		CapsuleID: "chk-2",
		Event: dealEvent{
			Kind:   "check",
			Check:  &dealCheckResult{Action: "pay", Verdict: "pause", Card: "CARD-2"},
			Nonces: map[string]string{"card": "nonce-card-2"},
		},
	}
	app1 := sealedEvent{CapsuleID: "app-1", Event: dealEvent{Kind: "approval", Approval: &dealApproval{Check: "chk-1", ShownCard: "CARD-1", Proceed: true}}}
	appNoCard := sealedEvent{CapsuleID: "app-nocard", Event: dealEvent{Kind: "approval", Approval: &dealApproval{Check: "chk-1", Proceed: true}}}
	appUnknownChk := sealedEvent{CapsuleID: "app-badchk", Event: dealEvent{Kind: "approval", Approval: &dealApproval{Check: "chk-missing", ShownCard: "CARD-X", Proceed: true}}}
	app2 := sealedEvent{CapsuleID: "app-2", Event: dealEvent{Kind: "approval", Approval: &dealApproval{Check: "chk-2", ShownCard: "CARD-2", Proceed: false}}}
	cardsOut = map[string]pg6ReportJSONResult{
		"two_cards_and_skips": pg6JSONRes(t, cardOpenings([]sealedEvent{chk1, app1, appNoCard, appUnknownChk, chk2, app2}), nil),
		"empty":               pg6JSONRes(t, cardOpenings(nil), nil),
	}

	covErr := heldReportCoverageError(pg6DealID)
	require.ErrorIs(t, covErr, cli.ErrConflict)
	require.ErrorIs(t, covErr, errHeldReportWitnessCoverage)

	bTopCov := map[string]any{
		"disclosures": map[string]any{
			"rep-top": map[string]any{"agent_input": map[string]any{"witness_coverage": "steps 1 to 2"}},
		},
	}
	bNestedCov := map[string]any{
		"disclosures": map[string]any{
			"rep-nest": map[string]any{"agent_input": map[string]any{"report": map[string]any{"witness_coverage": "steps 1 to 2"}}},
		},
	}
	bNoCov := map[string]any{
		"disclosures": map[string]any{
			"rep-clean": map[string]any{"agent_input": map[string]any{"report": map[string]any{"audience": "keep"}}},
		},
	}
	outcomeCov = map[string]pg6ReportJSONResult{
		"holds_outcome_note_false": pg6JSONRes(t, holdsOutcomeNote([]sealedEvent{buyerEvNoBounds}), nil),
		"holds_outcome_note_true":  pg6JSONRes(t, holdsOutcomeNote([]sealedEvent{buyerEvNoBounds, {Event: dealEvent{Kind: "outcome_note"}}}), nil),
		"held_coverage_err":        pg6JSONRes(t, nil, covErr),
		"carries_cov_top":          pg6JSONRes(t, sealedReportCarriesWitnessCoverage(bTopCov, "rep-top"), nil),
		"carries_cov_nested":       pg6JSONRes(t, sealedReportCarriesWitnessCoverage(bNestedCov, "rep-nest"), nil),
		"carries_cov_clean":        pg6JSONRes(t, sealedReportCarriesWitnessCoverage(bNoCov, "rep-clean"), nil),
		"carries_cov_other_id":     pg6JSONRes(t, sealedReportCarriesWitnessCoverage(bTopCov, "rep-other"), nil),
	}
	return stepLines, bundleJSONOut, strLists, toldOut, boundsOut, cardsOut, outcomeCov
}

func pg6PinnedExtensionAndBundle(t *testing.T) (extOut map[string]pg6ReportJSONResult, bundleOut map[string]pg6BundleCase) {
	t.Helper()
	ctx := t.Context()
	extOut = map[string]pg6ReportJSONResult{}
	bundleOut = map[string]pg6BundleCase{}

	// 1. Rich buyer book deal (non-email) with message, snapshot, check, approval, disclosure, act, intent restatement.
	buyer := pg6NewV0BookDeal(t, "ext-buyer", pg6DealID, dealRoleBuyer, false,
		dealEvent{Kind: "message", Message: &dealMessage{From: "counterparty", Text: "Lamp is 45 USD ready to ship"}},
		dealEvent{Kind: "message", Message: &dealMessage{From: "counterparty", Text: "Second message uncited"}},
		dealEvent{Kind: "disclosure", Disclosure: &dealDisclosure{
			To: "counterparty", Fields: []dealDisclosureField{{Class: "phone", Value: "+1-555-019-8877"}},
			Reason: "agent shared phone before approval",
		}},
		dealEvent{Kind: "act", Act: &dealAct{Action: "pay", AmountMinor: pg3Int64Ptr(4500), Currency: "USD", Unchecked: true, Reason: "no check recorded"}},
		dealEvent{Kind: "intent", Intent: &dealIntent{Verbatim: "buy one synthetic brass lamp for at most 50 USD", MaxTotalMinor: pg3Int64Ptr(6000), Allowed: []string{"pay"}}},
	)
	buyerReport := buildDealReport(buyer.events, cli.ProfileRulesChecker{})
	// Add a synthetic Authority block on a separate report copy to exercise report.Authority != nil branch.
	buyerReportWithAuth := buyerReport
	buyerReportWithAuth.Authority = []dealAuthorityBlock{
		{
			Action:  "pay 45 USD",
			Step:    buyer.events[len(buyer.events)-2].CapsuleID,
			Covered: false,
			Layers: []dealAuthorityLayer{
				{Layer: "action", At: buyer.events[len(buyer.events)-2].Event.At, Step: buyer.events[len(buyer.events)-2].CapsuleID, Text: "Done without a passing check"},
			},
		},
	}

	buyer.session.reportAt = pg6BaseTime.Add(10 * time.Minute)
	extKeep, err := buyer.session.dealReportExtension(buyer.events, buyerReport, dealprofile.AudienceKeep, "capsulectl deal verify --bundle keep.json", dealPrivate{}, nil)
	extOut["buyer_keep_fixed_time"] = pg6JSONRes(t, extKeep, err)

	extKeepAuth, err := buyer.session.dealReportExtension(buyer.events, buyerReportWithAuth, dealprofile.AudienceKeep, "capsulectl deal verify --bundle keep.json", dealPrivate{}, nil)
	extOut["buyer_keep_with_authority"] = pg6JSONRes(t, extKeepAuth, err)

	// Shared counterparty and adjudicator extensions with reportAt set vs zero.
	priv := dealPrivateValues(buyer.events)
	withhold, err := buyer.session.dealWithholdRecords(buyer.events, dealprofile.AudienceCounterparty, priv)
	require.NoError(t, err)
	extSharedCP, err := buyer.session.dealReportExtension(buyer.events, buyerReport, dealprofile.AudienceCounterparty, "capsulectl deal verify --bundle cp.json", priv, withhold)
	extOut["buyer_shared_counterparty_fixed_time"] = pg6JSONRes(t, extSharedCP, err)

	buyer.session.reportAt = time.Time{}
	loZero := time.Now()
	extSharedCPNoTime, err := buyer.session.dealReportExtension(buyer.events, buyerReport, dealprofile.AudienceCounterparty, "capsulectl deal verify --bundle cp.json", priv, withhold)
	hiZero := time.Now()
	require.NoError(t, err)
	lcNoTime, ok := extSharedCPNoTime["lifecycle"].(map[string]any)
	require.True(t, ok, "shared copy lifecycle must be an object")
	asOfNoTime, ok := lcNoTime["as_of"].(string)
	require.True(t, ok, "shared copy lifecycle.as_of must be a string")
	pg6CheckRFC3339SecInWindow(t, asOfNoTime, loZero, hiZero)
	lcNoTime["as_of"] = pg6WallPH
	extOut["buyer_shared_counterparty_zero_time"] = pg6JSONRes(t, extSharedCPNoTime, nil)

	// Seller keep copy (with bounds_openings + representations).
	seller := pg6NewV0BookDeal(t, "ext-seller", pg6DealID2, dealRoleSeller, false,
		dealEvent{Kind: "claim", Claim: &dealClaim{Text: "lamp base has one faint scratch", SourceKind: "agent", Class: "condition"}},
	)
	sellerReport := buildDealReport(seller.events, cli.ProfileRulesChecker{})
	seller.session.reportAt = pg6BaseTime.Add(10 * time.Minute)
	extSellerKeep, err := seller.session.dealReportExtension(seller.events, sellerReport, dealprofile.AudienceKeep, "capsulectl deal verify --bundle seller.json", dealPrivate{}, nil)
	extOut["seller_keep_fixed_time"] = pg6JSONRes(t, extSellerKeep, err)
	seller.session.reportAt = time.Time{}

	// Own copy carrying BOTH acceptance_openings and sale_authority_opening (closes Point 9c).
	accAndAuthEvents := append([]sealedEvent(nil), buyer.events...)
	accAndAuthEvents = append(accAndAuthEvents,
		sealedEvent{
			CapsuleID: "step-acceptance",
			Digest:    pg3Hex32("step-acceptance-dig"),
			Event: dealEvent{
				DealID:     buyer.dealID,
				Kind:       "acceptance",
				At:         pg6BaseTime.Add(8 * time.Minute).Format("2006-01-02T15:04:05Z"),
				Acceptance: &dealAcceptance{Words: "Seller agrees to 45 USD delivered"},
				Nonces:     map[string]string{"accepted_words": pg3Hex32("nonce-accepted-words")},
			},
		},
		sealedEvent{
			CapsuleID: "step-sale-auth",
			Digest:    pg3Hex32("step-sale-auth-dig"),
			Event: dealEvent{
				DealID:        buyer.dealID,
				Kind:          "task_authority",
				At:            pg6BaseTime.Add(9 * time.Minute).Format("2006-01-02T15:04:05Z"),
				SaleAuthority: pg3Hex32("sale-authority-ref"),
				Nonces:        map[string]string{"sale_authority": pg3Hex32("nonce-sale-authority")},
			},
		},
	)
	buyer.session.reportAt = pg6BaseTime.Add(10 * time.Minute)
	extAccAuth, err := buyer.session.dealReportExtension(accAndAuthEvents, buyerReport, dealprofile.AudienceKeep, "capsulectl deal verify --bundle acc-auth.json", dealPrivate{}, nil)
	require.NoError(t, err)
	require.Contains(t, extAccAuth, "acceptance_openings")
	require.Contains(t, extAccAuth, "sale_authority_opening")
	extOut["buyer_keep_acceptance_and_sale_authority"] = pg6JSONRes(t, extAccAuth, nil)
	buyer.session.reportAt = time.Time{}

	// 2. dealReportBundle / dealReportBundleAt on off-log book deals (v0.51.0-compatible).
	// Unsealed buyer keep (sealReport=false): 100% deterministic, no wall clock!
	buyer.session.reportAt = pg6BaseTime.Add(10 * time.Minute)
	bUnsealed, err := buyer.session.dealReportBundle(ctx, buyer.events, buyerReport, dealprofile.AudienceKeep, "capsulectl deal verify --bundle keep.json", false, "")
	require.NoError(t, err)
	buyer.session.reportAt = time.Time{}
	require.True(t, pgSharedCheckBundleCheckpointTimes(t, bUnsealed).Equal(buyer.now))
	jcsUnsealed, digUnsealed := pg3JCS(t, bUnsealed)
	hcUnsealed, _ := pg3JCS(t, buyer.session.hostCadence)
	bundleOut["buyer_keep_unsealed"] = pg6BundleCase{
		BundleJCS: jcsUnsealed, BundleDigest: digUnsealed, HostCadence: hcUnsealed, ReportAtZero: buyer.session.reportAt.IsZero(),
	}

	// Sealed standalone buyer keep (offLog=true, sealReport=true): wall-clock validated & normalized.
	cryptotest.SetGlobalRandom(t, pg6Seed("bundle-buyer-keep-standalone"))
	lo := time.Now()
	bSealed, err := buyer.session.dealReportBundle(ctx, buyer.events, buyerReport, dealprofile.AudienceKeep, "capsulectl deal verify --bundle keep.json", true, "")
	hi := time.Now()
	require.NoError(t, err)
	require.True(t, buyer.session.reportAt.IsZero(), "dealReportBundleAt must reset s.reportAt via defer")
	normSealed := pg6NormalizeStandaloneBundle(t, bSealed, lo, hi, buyer.now)
	jcsSealed, digSealed := pg3JCS(t, normSealed)
	hcSealed, _ := pg3JCS(t, buyer.session.hostCadence)
	bundleOut["buyer_keep_standalone_sealed"] = pg6BundleCase{
		BundleJCS: jcsSealed, BundleDigest: digSealed, HostCadence: hcSealed, ReportAtZero: buyer.session.reportAt.IsZero(),
	}

	// Sealed standalone seller keep (x-deal-seller/v0 present).
	cryptotest.SetGlobalRandom(t, pg6Seed("bundle-seller-keep-standalone"))
	lo = time.Now()
	bSeller, err := seller.session.dealReportBundle(ctx, seller.events, sellerReport, dealprofile.AudienceKeep, "capsulectl deal verify --bundle seller.json", true, "")
	hi = time.Now()
	require.NoError(t, err)
	normSeller := pg6NormalizeStandaloneBundle(t, bSeller, lo, hi, seller.now)
	jcsSeller, digSeller := pg3JCS(t, normSeller)
	hcSeller, _ := pg3JCS(t, seller.session.hostCadence)
	bundleOut["seller_keep_standalone_sealed"] = pg6BundleCase{
		BundleJCS: jcsSeller, BundleDigest: digSeller, HostCadence: hcSeller, ReportAtZero: seller.session.reportAt.IsZero(),
	}

	// Shared counterparty & adjudicator standalone copies (with referee).
	cryptotest.SetGlobalRandom(t, pg6Seed("bundle-buyer-cp-standalone"))
	lo = time.Now()
	bCP, err := buyer.session.dealReportBundle(ctx, buyer.events, buyerReport, dealprofile.AudienceCounterparty, "capsulectl deal verify --bundle cp.json", true, "")
	hi = time.Now()
	require.NoError(t, err)
	normCP := pg6NormalizeStandaloneBundle(t, bCP, lo, hi, buyer.now)
	jcsCP, digCP := pg3JCS(t, normCP)
	hcCP, _ := pg3JCS(t, buyer.session.hostCadence)
	bundleOut["buyer_counterparty_standalone"] = pg6BundleCase{
		BundleJCS: jcsCP, BundleDigest: digCP, HostCadence: hcCP, ReportAtZero: buyer.session.reportAt.IsZero(),
	}

	cryptotest.SetGlobalRandom(t, pg6Seed("bundle-buyer-adj-standalone"))
	lo = time.Now()
	bAdj, err := buyer.session.dealReportBundle(ctx, buyer.events, buyerReport, dealprofile.AudienceAdjudicator, "capsulectl deal verify --bundle adj.json", true, dealRefereeOf(dealprofile.AudienceAdjudicator, "Dispute Board"))
	hi = time.Now()
	require.NoError(t, err)
	normAdj := pg6NormalizeStandaloneBundle(t, bAdj, lo, hi, buyer.now)
	jcsAdj, digAdj := pg3JCS(t, normAdj)
	hcAdj, _ := pg3JCS(t, buyer.session.hostCadence)
	bundleOut["buyer_adjudicator_standalone"] = pg6BundleCase{
		BundleJCS: jcsAdj, BundleDigest: digAdj, HostCadence: hcAdj, ReportAtZero: buyer.session.reportAt.IsZero(),
	}

	// Held witness receipt rides in checkpoint.witnesses via dealAssembleAtCheckpoint.
	witDeal := pg6NewV0BookDeal(t, "held-wit", "deal-6611223344556688", dealRoleBuyer, true)
	witKey := pg3Ed25519Key("pg6-held-witness")
	witDeal.session.p.Checkpoint.Endpoint = "https://witness.example"
	witDeal.session.p.Checkpoint.PublicKey = pg3PubHex(witKey)
	witDeal.session.dp.Checkpoint.Endpoint = witDeal.session.p.Checkpoint.Endpoint
	witDeal.session.dp.Checkpoint.PublicKey = witDeal.session.p.Checkpoint.PublicKey
	serviceID, err := cli.ServiceID(witDeal.session.dp)
	require.NoError(t, err)
	// Cut the checkpoint via checkpoint.Runner with WitnessIDs=[serviceID] so a
	// pending witness delivery row exists for CommitWitness to attach the receipt to.
	cpSigner, err := checkpoint.NewEd25519Signer(witDeal.cpKey)
	require.NoError(t, err)
	witCfg := checkpoint.DefaultRunnerConfig(witDeal.session.dp.LogID)
	witCfg.LeafFormat = mmr.LeafFormatCLL02
	witCfg.Cadence = checkpoint.Config{CadenceEntries: 1, CadenceAge: time.Second}
	witCfg.WitnessIDs = []string{serviceID}
	witRunner, err := checkpoint.NewRunner(witCfg, witDeal.session.t.Log, cpSigner)
	require.NoError(t, err)
	ran, err := witRunner.RunOnce(ctx, pg6BaseTime)
	require.NoError(t, err)
	require.True(t, ran, "expected checkpoint runner to cut and queue witness")
	witState, err := witDeal.session.t.Log.GetWitness(ctx, serviceID, 1)
	require.NoError(t, err)
	cpRec, err := checkpoint.ParseRecord(witState.Checkpoint)
	require.NoError(t, err)
	cpEntry, err := cpRec.EntryHash()
	require.NoError(t, err)
	leafIdx := int64(0)
	treeSize := int64(1)
	nextWit := witState
	nextWit.Receipt = &cll.WitnessReceiptState{
		Bytes:           pg6MintWitnessReceipt(t, cpEntry, witKey, pg6BaseTime.Add(time.Minute), witState.Checkpoint),
		EntryHash:       hex.EncodeToString(cpEntry),
		EntryHashScheme: witness.EntryHashSchemeCheckpointDigest,
		LeafIndex:       &leafIdx,
		TreeSize:        &treeSize,
	}
	require.NoError(t, witDeal.session.t.Log.CommitWitness(ctx, witState.Attempts, nextWit))
	bWit, cadWit, err := witDeal.session.dealAssembleAtCheckpoint(ctx, witDeal.events, map[string]bool{})
	require.NoError(t, err)
	require.True(t, pgSharedCheckBundleCheckpointTimes(t, bWit).Equal(pg6BaseTime))
	jcsWit, digWit := pg3JCS(t, bWit)
	hcWit, _ := pg3JCS(t, cadWit)
	bundleOut["assemble_with_held_witness_receipt"] = pg6BundleCase{
		BundleJCS: jcsWit, BundleDigest: digWit, HostCadence: hcWit,
	}

	// discloseDeal with every record withheld omits "disclosures"; keep second returned value too (Point 4).
	withholdAll := map[string]bool{}
	for _, se := range witDeal.events {
		withholdAll[se.CapsuleID] = true
	}
	bAllWithheld, cadAllWithheld, err := witDeal.session.dealAssembleAtCheckpoint(ctx, witDeal.events, withholdAll)
	require.NoError(t, err)
	require.True(t, pgSharedCheckBundleCheckpointTimes(t, bAllWithheld).Equal(pg6BaseTime))
	jcsAllWithheld, digAllWithheld := pg3JCS(t, bAllWithheld)
	hcAllWithheld, _ := pg3JCS(t, cadAllWithheld)
	bundleOut["assemble_all_records_withheld"] = pg6BundleCase{
		BundleJCS: jcsAllWithheld, BundleDigest: digAllWithheld, HostCadence: hcAllWithheld,
	}

	// Point 9a (!offLog branch of `!offLog && !s.shared` in dealAssemble):
	// an off-log book deal with s.shared=false and NO checkpoint signing key
	// succeeds because `!offLog` skips cutCheckpoint (dropping `!offLog` fails).
	offLogNoKey := pg6NewV0BookDeal(t, "offlog-nokey", "deal-66112233445566ff", dealRoleBuyer, false)
	offLogNoKey.session.dp.Checkpoint.Signing = cli.Secret{}
	offNoKeyBefore, snapOffNoKeyBefore := pg6CaptureStore(t, offLogNoKey.dbPath)
	bOffNoKey, cadOffNoKey, err := offLogNoKey.session.dealAssemble(ctx, offLogNoKey.events, map[string]bool{})
	require.NoError(t, err)
	require.True(t, pgSharedCheckBundleCheckpointTimes(t, bOffNoKey).Equal(pg6BaseTime))
	offNoKeyAfter, snapOffNoKeyAfter := pg6CaptureStore(t, offLogNoKey.dbPath)
	offNoKeyUnchanged := snapOffNoKeyBefore == snapOffNoKeyAfter
	assert.True(t, offNoKeyUnchanged)
	jcsOffNoKey, digOffNoKey := pg3JCS(t, bOffNoKey)
	hcOffNoKey, _ := pg3JCS(t, cadOffNoKey)
	bundleOut["assemble_offlog_no_cp_key_skips_cut"] = pg6BundleCase{
		BundleJCS:      jcsOffNoKey,
		BundleDigest:   digOffNoKey,
		HostCadence:    hcOffNoKey,
		StoreBefore:    &offNoKeyBefore,
		StoreAfter:     &offNoKeyAfter,
		StoreUnchanged: &offNoKeyUnchanged,
	}

	// heldReport re-export on a book deal that holds two in-log reports, plus coverage refusal and unknown ID refusal.
	heldDeal := pg6NewV0BookDeal(t, "held-rep", "deal-6611223344556699", dealRoleBuyer, false)
	heldReport := buildDealReport(heldDeal.events, cli.ProfileRulesChecker{})
	heldDeal.session.reportAt = pg6BaseTime.Add(5 * time.Minute)
	heldExt1, err := heldDeal.session.dealReportExtension(heldDeal.events, heldReport, dealprofile.AudienceKeep, "capsulectl deal verify --bundle h1.json", dealPrivate{}, nil)
	require.NoError(t, err)
	heldExtCov := pg6CloneMap(t, heldExt1)
	heldExtCov["witness_coverage"] = "steps 1 to 1"

	// Seal both reports directly via sealBookReport at fixed timestamps so bytes are 100% deterministic!
	cryptotest.SetGlobalRandom(t, pg6Seed("held-rep-1"))
	req1, err := heldDeal.session.reportRequest(dealprofile.Report{DealID: heldDeal.dealID, Audience: dealprofile.AudienceKeep, Body: heldExt1}, pg6BaseTime.Add(6*time.Minute))
	require.NoError(t, err)
	heldDeal.now = pg6BaseTime.Add(6 * time.Minute)
	repID1, err := heldDeal.session.sealBookReport(ctx, heldDeal.now, req1)
	require.NoError(t, err)

	cryptotest.SetGlobalRandom(t, pg6Seed("held-rep-cov"))
	reqCov, err := heldDeal.session.reportRequest(dealprofile.Report{DealID: heldDeal.dealID, Audience: dealprofile.AudienceKeep, Body: heldExtCov}, pg6BaseTime.Add(7*time.Minute))
	require.NoError(t, err)
	heldDeal.now = pg6BaseTime.Add(7 * time.Minute)
	repIDCov, err := heldDeal.session.sealBookReport(ctx, heldDeal.now, reqCov)
	require.NoError(t, err)

	// Cut one deterministic checkpoint covering all 3 records (1 step + 2 sealed reports).
	heldDeal.now = pg6BaseTime.Add(8 * time.Minute)
	_, err = heldDeal.session.book.Checkpoint(ctx)
	require.NoError(t, err)
	heldDeal.session.shared = true // read-only: cuts no new checkpoint!

	snapBefore := pg6SQLiteSnapshotHash(t, heldDeal.dbPath)
	bHeld1, err := heldDeal.session.dealReportBundleAt(ctx, heldDeal.events, heldReport, dealprofile.AudienceKeep, "capsulectl deal verify --bundle h1.json", true, repID1, "")
	require.NoError(t, err)
	assert.Equal(t, snapBefore, pg6SQLiteSnapshotHash(t, heldDeal.dbPath), "heldReport re-export must store nothing")
	jcsHeld1, digHeld1 := pg3JCS(t, bHeld1)
	hcHeld1, _ := pg3JCS(t, heldDeal.session.hostCadence)
	bundleOut["held_report_reexport"] = pg6BundleCase{
		BundleJCS: jcsHeld1, BundleDigest: digHeld1, HostCadence: hcHeld1,
	}

	// Point 9b (`disclosed == nil` in discloseDeal): withhold the root step while
	// leaving the in-log sealed report undisclosed so cli.AssembleBundle emits no
	// "disclosures" map (b["disclosures"] == nil) and discloseDeal allocates it.
	withholdRootOnly := map[string]bool{heldDeal.events[0].CapsuleID: true}
	bNilDisc, cadNilDisc, err := heldDeal.session.dealAssembleAtCheckpoint(ctx, heldDeal.events, withholdRootOnly)
	require.NoError(t, err)
	jcsNilDisc, digNilDisc := pg3JCS(t, bNilDisc)
	hcNilDisc, _ := pg3JCS(t, cadNilDisc)
	bundleOut["assemble_root_withheld_discloses_inlog_report"] = pg6BundleCase{
		BundleJCS: jcsNilDisc, BundleDigest: digNilDisc, HostCadence: hcNilDisc,
	}

	pinBundleRefusal := func(name, dbPath string, fn func() (map[string]any, map[string]any, error)) {
		stBefore, snapBefore := pg6CaptureStore(t, dbPath)
		retB, retCad, rErr := fn()
		require.Error(t, rErr, name)
		stAfter, snapAfter := pg6CaptureStore(t, dbPath)
		unchanged := snapBefore == snapAfter
		retBJCS, _ := pg3JCS(t, retB)
		retCadJCS, _ := pg3JCS(t, retCad)
		bundleOut[name] = pg6BundleCase{
			ReturnedBundleJCS:  retBJCS,
			ReturnedCadenceJCS: retCadJCS,
			StoreBefore:        &stBefore,
			StoreAfter:         &stAfter,
			StoreUnchanged:     &unchanged,
			Err:                pg6ErrVal(rErr),
		}
	}

	pinBundleRefusal("refuse_held_report_witness_coverage", heldDeal.dbPath, func() (map[string]any, map[string]any, error) {
		b, rErr := heldDeal.session.dealReportBundleAt(ctx, heldDeal.events, heldReport, dealprofile.AudienceKeep, "capsulectl deal verify --bundle cov.json", true, repIDCov, "")
		return b, nil, rErr
	})

	pinBundleRefusal("refuse_held_report_unknown", heldDeal.dbPath, func() (map[string]any, map[string]any, error) {
		b, rErr := heldDeal.session.dealReportBundleAt(ctx, heldDeal.events, heldReport, dealprofile.AudienceKeep, "capsulectl deal verify --bundle unk.json", true, strings.Repeat("aa", 32), "")
		return b, nil, rErr
	})

	// Refusal: missing checkpoint signing key.
	noCPKey := pg6NewV0BookDeal(t, "nocpkey", "deal-66112233445566aa", dealRoleBuyer, false)
	noCPKey.session.dp.Checkpoint.Signing = cli.Secret{}
	pinBundleRefusal("refuse_missing_checkpoint_key", noCPKey.dbPath, func() (map[string]any, map[string]any, error) {
		b, rErr := noCPKey.session.dealReportBundle(ctx, noCPKey.events, buildDealReport(noCPKey.events, cli.ProfileRulesChecker{}), dealprofile.AudienceKeep, "verify", true, "")
		return b, nil, rErr
	})

	// Refusal: shared copy on deal holding outcome_note (while keep copy succeeds).
	noteDeal := pg6NewV0BookDeal(t, "outcome-note", "deal-66112233445566bb", dealRoleBuyer, true,
		dealEvent{Kind: "close", Close: &dealCloseResult{Outcome: "settled", Note: "closed"}},
	)
	noteDeal.now = pg6BaseTime.Add(2 * time.Minute)
	noteEv := pg3FixEvent(noteDeal.dealID, noteDeal.events, noteDeal.now, dealEvent{
		Kind:        "outcome_note",
		Confirms:    noteDeal.events[len(noteDeal.events)-1].CapsuleID,
		OutcomeNote: &dealOutcomeNote{Reason: "synthetic outcome note"},
	})
	noteReq, _, err := noteDeal.session.stepRequest(noteDeal.events, noteEv, dealCapsuleCurrent)
	require.NoError(t, err)
	noteTS, noteEntry, err := noteDeal.session.bookStepEntry(noteDeal.events, noteEv, noteReq.Payload)
	require.NoError(t, err)
	noteEntry.Fields = map[string]string{dealprofile.LocalField: noteEntry.Fields[dealprofile.LocalField]}
	noteRec, err := noteDeal.session.appendBook(ctx, noteTS, noteReq, noteEntry)
	require.NoError(t, err)
	noteDeal.events = append(noteDeal.events, sealedEvent{
		CapsuleID: noteRec.RecordID, Digest: noteRec.Header.PayloadCommitments[0], Sequence: noteRec.Seq, Event: noteEv,
	})
	_, err = noteDeal.session.book.Checkpoint(ctx)
	require.NoError(t, err)
	noteReport := buildDealReport(noteDeal.events, cli.ProfileRulesChecker{})
	pinBundleRefusal("refuse_shared_outcome_note", noteDeal.dbPath, func() (map[string]any, map[string]any, error) {
		b, rErr := noteDeal.session.dealReportBundle(ctx, noteDeal.events, noteReport, dealprofile.AudienceCounterparty, "verify", true, "")
		return b, nil, rErr
	})
	noteDeal.session.reportAt = pg6BaseTime.Add(5 * time.Minute)
	bNoteKeep, err := noteDeal.session.dealReportBundle(ctx, noteDeal.events, noteReport, dealprofile.AudienceKeep, "verify", false, "")
	require.NoError(t, err)
	jcsNoteKeep, digNoteKeep := pg3JCS(t, bNoteKeep)
	bundleOut["allow_keep_outcome_note"] = pg6BundleCase{BundleJCS: jcsNoteKeep, BundleDigest: digNoteKeep}

	// Refusal: ML-DSA record identity with sealReport=true and heldReport=""
	// on a legacy CLL deal with no checkpoint yet (must refuse BEFORE cutting a
	// checkpoint or appending a report, leaving the SQLite store untouched).
	mldsaDeal := pg6NewV0LegacyDeal(t, "mldsa-refuse", "deal-66112233445566cc", dealRoleBuyer, false)
	mldsaDeal.session.identity = &emit.SigningIdentity{}
	pinBundleRefusal("refuse_mldsa_seal_report", mldsaDeal.dbPath, func() (map[string]any, map[string]any, error) {
		b, rErr := mldsaDeal.session.dealReportBundle(ctx, mldsaDeal.events, buildDealReport(mldsaDeal.events, cli.ProfileRulesChecker{}), dealprofile.AudienceKeep, "verify", true, "")
		return b, nil, rErr
	})

	// Refusal: s.shared=true with no checkpoint -> errNotCovered (off-log book deal).
	noCP := pg6NewV0BookDeal(t, "shared-nocp", "deal-66112233445566dd", dealRoleBuyer, true)
	noCP.session.shared = true
	pinBundleRefusal("refuse_shared_no_checkpoint", noCP.dbPath, func() (map[string]any, map[string]any, error) {
		return noCP.session.dealAssemble(ctx, noCP.events, map[string]bool{})
	})

	// Point 9a (!s.shared branch of `!offLog && !s.shared` in dealAssemble):
	// legacy (!offLog) deal with s.shared=true and no checkpoint yet must refuse
	// with errNotCovered instead of calling cutCheckpoint.
	legSharedNoCP := pg6NewV0LegacyDeal(t, "leg-shared-nocp", "deal-66112233445566f0", dealRoleBuyer, false)
	legSharedNoCP.session.shared = true
	pinBundleRefusal("refuse_legacy_shared_no_checkpoint", legSharedNoCP.dbPath, func() (map[string]any, map[string]any, error) {
		return legSharedNoCP.session.dealAssemble(ctx, legSharedNoCP.events, map[string]bool{})
	})

	// Refusal: s.shared=true with checkpoint covering fewer steps than events -> errNotCovered.
	uncov := pg6NewV0BookDeal(t, "shared-uncov", "deal-66112233445566ee", dealRoleBuyer, false)
	// Append a 2nd step WITHOUT cutting a new checkpoint.
	uncov.now = pg6BaseTime.Add(3 * time.Minute)
	ev2 := pg3FixEvent(uncov.dealID, uncov.events, uncov.now, dealEvent{Kind: "message", Message: &dealMessage{From: "counterparty", Text: "after checkpoint"}})
	req2, _, err := uncov.session.stepRequest(uncov.events, ev2, dealCapsuleCurrent)
	require.NoError(t, err)
	ts2, ent2, err := uncov.session.bookStepEntry(uncov.events, ev2, req2.Payload)
	require.NoError(t, err)
	ent2.Fields = map[string]string{dealprofile.LocalField: ent2.Fields[dealprofile.LocalField]}
	rec2, err := uncov.session.appendBook(ctx, ts2, req2, ent2)
	require.NoError(t, err)
	uncov.events = append(uncov.events, sealedEvent{CapsuleID: rec2.RecordID, Digest: rec2.Header.PayloadCommitments[0], Sequence: rec2.Seq, Event: ev2})
	uncov.session.shared = true
	pinBundleRefusal("refuse_shared_uncovered_step", uncov.dbPath, func() (map[string]any, map[string]any, error) {
		return uncov.session.dealAssemble(ctx, uncov.events, map[string]bool{})
	})

	// Point 4: own report without a report time (s.reportAt.IsZero()) compares the WHOLE report,
	// normalizing only the wall-clock lifecycle.as_of and lifecycle.open.as_of after validating them in tight [lo, hi].
	buyer.session.reportAt = time.Time{}
	loKeepWall := time.Now()
	extWall, err := buyer.session.dealReportExtension(buyer.events, buyerReport, dealprofile.AudienceKeep, "capsulectl deal verify --bundle wall.json", dealPrivate{}, nil)
	hiKeepWall := time.Now()
	require.NoError(t, err)
	lcWall, ok := extWall["lifecycle"].(map[string]any)
	require.True(t, ok, "own report lifecycle must be an object")
	asOfWall, ok := lcWall["as_of"].(string)
	require.True(t, ok, "own report lifecycle.as_of must be a string")
	pg6CheckRFC3339SecInWindow(t, asOfWall, loKeepWall, hiKeepWall)
	openWall, ok := lcWall["open"].(map[string]any)
	require.True(t, ok, "own report lifecycle.open must be an object")
	openAsOf, ok := openWall["as_of"].(string)
	require.True(t, ok, "own report lifecycle.open.as_of must be a string")
	require.Equal(t, asOfWall, openAsOf, "lifecycle.open.as_of must match lifecycle.as_of")
	lcWall["as_of"] = pg6WallPH
	openWall["as_of"] = pg6WallPH
	extOut["buyer_keep_zero_time"] = pg6JSONRes(t, extWall, nil)

	// Verify signed checkpoint MMRSize on witDeal alongside timestamp binding above.
	cpMap, ok := bWit["checkpoint"].(map[string]any)
	require.True(t, ok)
	coseB64, ok := cpMap["cose"].(string)
	require.True(t, ok)
	rawStmt, err := base64.RawURLEncoding.DecodeString(coseB64)
	require.NoError(t, err)
	parsedStmt := pgSharedCheckCheckpointStatementTime(t, rawStmt, pg6BaseTime)
	assert.Equal(t, uint64(1), parsedStmt.MMRSize)

	return extOut, bundleOut
}

func TestPinnedDealReport(t *testing.T) {
	pg6IsolateEnv(t)
	csRefuse := map[string]*pg6ReportErr{}
	for name, raw := range map[string]string{
		"ok_resolved_and_not_independent": `{"extensions":[{"kind":"x-deal-v0","countersign":{"entries":[{"state":"resolved"},{"state":"not_independent"}]}}]}`,
		"ok_other_kind_error_ignored":     `{"extensions":[{"kind":"x-deal-v1","countersign":{"error":"ignored"}}]}`,
		"ok_nil_countersign":              `{"extensions":[{"kind":"x-deal-v0"}]}`,
		"err_directory_error":             `{"extensions":[{"kind":"x-deal-v0","countersign":{"directory":"d.json","error":"cannot read directory"}}]}`,
		"err_invalid_second_entry":        `{"extensions":[{"kind":"x-deal-v0","countersign":{"entries":[{"state":"resolved"},{"state":"invalid","detail":"bad signature"}]}}]}`,
		"err_invalid_json":                `{not-json`,
	} {
		csRefuse[name] = pg6ErrVal(pageCountersignRefusal([]byte(raw)))
	}

	titles, reports := pg6PinnedDealPageTitleAndReport(t)
	stepLines, bundleJSONOut, strLists, toldOut, boundsOut, cardsOut, outcomeCov := pg6PinnedStepLinesAndHelpers(t)
	extOut, bundleOut := pg6PinnedExtensionAndBundle(t)

	fix := pg6ReportFixture{
		JudgedSection: pg6PinnedJudgedSection(t),
		DealRefereeOf: map[string]string{
			"adjudicator":  dealRefereeOf(dealprofile.AudienceAdjudicator, "Arbitration Desk"),
			"counterparty": dealRefereeOf(dealprofile.AudienceCounterparty, "Kettle Shop"),
			"keep":         dealRefereeOf(dealprofile.AudienceKeep, "Self"),
			"empty":        dealRefereeOf("", "Someone"),
		},
		CountersignRefuse: csRefuse,
		DealPageTitle:     titles,
		DealPageReport:    reports,
		DealStepLine:      stepLines,
		BundleJSON:        bundleJSONOut,
		StringList:        strLists,
		ToldItems:         toldOut,
		BoundsOpenings:    boundsOut,
		CardOpenings:      cardsOut,
		OutcomeAndCov:     outcomeCov,
		ReportExtension:   extOut,
		ReportBundle:      bundleOut,
	}
	pg6Compare(t, "report.json", pg3Marshal(t, fix))
}
