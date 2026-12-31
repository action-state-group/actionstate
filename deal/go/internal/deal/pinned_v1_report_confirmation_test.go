// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/require"
)

// Fixed-byte characterization tests for deal_v1_report_confirmation.go
// (actionstate#4054 Group 6, sub-group 3).
//
// Expected bytes under testdata/pinned/group6/v1_report_confirmation.json come
// from `git archive deal/go/v0.51.0` via PINNED_GROUP6_OUT.

type pg6ConfirmationCLICase struct {
	HasConfirmation bool             `json:"has_confirmation"`
	ConfirmationJCS string           `json:"confirmation_jcs,omitempty"`
	ConfirmationDig string           `json:"confirmation_digest,omitempty"`
	Stdout          *string          `json:"stdout,omitempty"`
	Stderr          *string          `json:"stderr,omitempty"`
	ExitCode        int              `json:"exit_code"`
	FilesWritten    []string         `json:"files_written,omitempty"`
	StoreBefore     *pg6StoreSummary `json:"store_before,omitempty"`
	StoreAfter      *pg6StoreSummary `json:"store_after,omitempty"`
	StoreUnchanged  *bool            `json:"store_unchanged,omitempty"`
	Err             *pg6ReportErr    `json:"err,omitempty"`
}

type pg6V1ConfirmationFixture struct {
	V1ConfirmationOf    map[string]pg6ReportJSONResult    `json:"v1_confirmation_of"`
	WithoutOtherEmails  map[string]pg6ReportJSONResult    `json:"without_other_emails"`
	WithoutChargeDate   map[string]pg6ReportJSONResult    `json:"without_charge_date"`
	EveryDifference     map[string]pg6ReportJSONResult    `json:"every_difference"`
	V1ConfirmationLines map[string]pg6ReportJSONResult    `json:"v1_confirmation_lines"`
	CLIDealReport       map[string]pg6ConfirmationCLICase `json:"cli_deal_report_confirmation"`
}

func pg6BuildConfirmationEvent(id string, n int64, fromDomain string, signed, merchant bool, parsed merchantEmailParsed, raw []byte) sealedEvent {
	dkim := merchantEmailVerdict{
		Result:     "none",
		Merchant:   false,
		FromDomain: fromDomain,
		Policy:     "reject",
	}
	if signed {
		dkim.Result = "pass"
		dkim.Merchant = merchant
		dkim.Signatures = []dealSignature{{Domain: fromDomain, Result: "pass"}}
	}
	return sealedEvent{
		CapsuleID: id,
		Event: dealEvent{
			DealID: pg6DealID,
			N:      n,
			Kind:   "evidence",
			At:     pg6BaseTime.Add(time.Duration(n) * time.Minute).Format("2006-01-02T15:04:05Z"),
			Evidence: &dealEvidence{
				About:    "merchant confirmation",
				Source:   "email",
				Verified: signed && merchant,
				Email: &merchantEmail{
					Raw:       raw,
					KeySource: "supplied",
					DKIM:      dkim,
					Parsed:    parsed,
				},
			},
		},
	}
}

func pg6SyntheticBuyerOpen(shopDomain string, priceMinor, maxTotalMinor *int64, qty int64) sealedEvent {
	return sealedEvent{
		CapsuleID: "step-open",
		Event: dealEvent{
			DealID: pg6DealID,
			N:      1,
			Kind:   "open",
			At:     pg6BaseTime.Format("2006-01-02T15:04:05Z"),
			Open: &dealOpen{
				Type: "purchase",
				Intent: dealIntent{
					Verbatim:      "buy synthetic brass lamp",
					PartyRole:     dealRoleBuyer,
					MaxTotalMinor: maxTotalMinor,
					Allowed:       []string{"pay"},
				},
				Who: dealWho{
					Name:   "Shop Example",
					Domain: shopDomain,
				},
				Terms: dealTerms{
					Item:       "synthetic brass lamp",
					PriceMinor: priceMinor,
					Currency:   "USD",
					Quantity:   qty,
				},
				Recourse: dealRecourse{Rail: "card"},
			},
		},
	}
}

func pg6ExtractConfirmationMember(t *testing.T, stdout string) (bool, map[string]any) {
	t.Helper()
	out := pg6DecodeJSON(t, []byte(stdout))
	raw, ok := out["confirmation"]
	if !ok {
		return false, nil
	}
	m, ok := raw.(map[string]any)
	require.True(t, ok, "confirmation member must be an object")
	return true, m
}

func TestPinnedV1ReportConfirmation(t *testing.T) {
	pg6IsolateEnv(t)
	ctx := t.Context()

	// 1. v1ConfirmationOf / v1Confirmations across all states.
	confOut := map[string]pg6ReportJSONResult{}
	openMatch := pg6SyntheticBuyerOpen("shop.example", pg3Int64Ptr(4500), pg3Int64Ptr(5000), 1)

	confOut["nil_events"] = pg6JSONRes(t, v1ConfirmationOf(nil), nil)
	confOut["only_open_no_emails"] = pg6JSONRes(t, v1ConfirmationOf([]sealedEvent{openMatch}), nil)

	// Quote, cancellation, and empty-kind emails confirm nothing.
	nonConf := []sealedEvent{
		openMatch,
		pg6BuildConfirmationEvent("ev-quote", 2, "shop.example", true, true, merchantEmailParsed{Kind: "quote", TotalMinor: pg3Int64Ptr(4500), Currency: "USD"}, nil),
		pg6BuildConfirmationEvent("ev-cancel", 3, "shop.example", true, true, merchantEmailParsed{Kind: "cancellation"}, nil),
		pg6BuildConfirmationEvent("ev-other", 4, "shop.example", true, true, merchantEmailParsed{Kind: ""}, nil),
	}
	confOut["non_confirmation_emails_ignored"] = pg6JSONRes(t, v1ConfirmationOf(nonConf), nil)

	// Shop-signed match on total & quantity, with early charge date stripped by withoutChargeDate.
	earlyRaw := []byte(strings.Join([]string{
		"From: Shop Example <orders@shop.example>",
		"Subject: Your order ORD-100 is confirmed",
		"Date: Tue, 10 Feb 2026 12:02:00 +0000",
		"",
		"Order number: ORD-100",
		"Synthetic brass lamp   Qty: 1   $45.00",
		"Order total: $45.00",
		"Free trial: cancel by 2026-02-20 to avoid being charged.",
		"Your card was charged $45.00 on 2026-02-10.",
		"",
	}, "\r\n"))
	shopMatch := pg6BuildConfirmationEvent("ev-match", 2, "shop.example", true, true, merchantEmailParsed{
		Kind:                "confirmation",
		OrderID:             "ORD-100",
		TotalMinor:          pg3Int64Ptr(4500),
		Currency:            "USD",
		CancelBy:            "2026-02-20",
		ChargeAfterCancelBy: true,
		SentAt:              "2026-02-10T12:02:00Z",
		Items:               []merchantEmailItem{{Text: "Synthetic brass lamp", Quantity: 1}},
	}, earlyRaw)
	confOut["shop_signed_match_charge_date_uncompared"] = pg6JSONRes(t, v1ConfirmationOf([]sealedEvent{openMatch, shopMatch}), nil)

	// Unsigned confirmation (From empty, SignedByShop false).
	unsignedEv := pg6BuildConfirmationEvent("ev-unsigned", 2, "shop.example", false, false, merchantEmailParsed{
		Kind:       "confirmation",
		OrderID:    "ORD-101",
		TotalMinor: pg3Int64Ptr(4500),
		Currency:   "USD",
		Items:      []merchantEmailItem{{Text: "Synthetic brass lamp", Quantity: 1}},
	}, nil)
	confOut["unsigned_email"] = pg6JSONRes(t, v1ConfirmationOf([]sealedEvent{openMatch, unsignedEv}), nil)

	// Third-party signed confirmation (From = other.example, SignedByShop false).
	otherSignedEv := pg6BuildConfirmationEvent("ev-other-signed", 2, "other.example", true, true, merchantEmailParsed{
		Kind:       "confirmation",
		OrderID:    "ORD-102",
		TotalMinor: pg3Int64Ptr(4500),
		Currency:   "USD",
		Items:      []merchantEmailItem{{Text: "Synthetic brass lamp", Quantity: 1}},
	}, nil)
	confOut["other_domain_signed"] = pg6JSONRes(t, v1ConfirmationOf([]sealedEvent{openMatch, otherSignedEv}), nil)

	// Limit-only deal (no agreed price): shop-signed confirmation is within_limit.
	openLimitOnly := pg6SyntheticBuyerOpen("shop.example", nil, pg3Int64Ptr(5000), 1)
	confOut["shop_signed_within_limit"] = pg6JSONRes(t, v1ConfirmationOf([]sealedEvent{openLimitOnly, shopMatch}), nil)

	// Differing total and differing quantity (both sentences preserved).
	diffEv := pg6BuildConfirmationEvent("ev-diff", 2, "shop.example", true, true, merchantEmailParsed{
		Kind:       "confirmation",
		OrderID:    "ORD-103",
		TotalMinor: pg3Int64Ptr(6400),
		Currency:   "USD",
		Items:      []merchantEmailItem{{Text: "Synthetic brass lamp", Quantity: 2}},
	}, nil)
	confOut["shop_signed_differs_total_and_qty"] = pg6JSONRes(t, v1ConfirmationOf([]sealedEvent{openMatch, diffEv}), nil)

	// Three confirmation emails of same amount -> 3rd gets 2 separate duplicate_charge entries!
	// Also place a quote email (valid RFC 822 with the same $45.00 total) before them to verify
	// withoutOtherEmails leaves it out (otherwise dup1 would flag duplicate_charge against it) and does not mutate.
	dupRaw := func(ord string) []byte {
		return []byte("From: Shop Example <orders@shop.example>\r\nSubject: Order " + ord + " confirmed\r\n\r\nOrder number: " + ord + "\r\nOrder total: $45.00\r\nLamp qty 1\r\n")
	}
	quoteBefore := pg6BuildConfirmationEvent("ev-quote-pre", 2, "shop.example", true, true, merchantEmailParsed{
		Kind: "quote", OrderID: "Q-1", TotalMinor: pg3Int64Ptr(4500), Currency: "USD",
	}, dupRaw("Q-1"))
	dup1 := pg6BuildConfirmationEvent("ev-dup-1", 3, "shop.example", true, true, merchantEmailParsed{
		Kind: "confirmation", OrderID: "DUP-1", TotalMinor: pg3Int64Ptr(4500), Currency: "USD",
		Items: []merchantEmailItem{{Text: "Lamp", Quantity: 1}},
	}, dupRaw("DUP-1"))
	dup2 := pg6BuildConfirmationEvent("ev-dup-2", 4, "shop.example", true, true, merchantEmailParsed{
		Kind: "confirmation", OrderID: "DUP-2", TotalMinor: pg3Int64Ptr(4500), Currency: "USD",
		Items: []merchantEmailItem{{Text: "Lamp", Quantity: 1}},
	}, dupRaw("DUP-2"))
	dup3 := pg6BuildConfirmationEvent("ev-dup-3", 5, "shop.example", true, true, merchantEmailParsed{
		Kind: "confirmation", OrderID: "DUP-3", TotalMinor: pg3Int64Ptr(4500), Currency: "USD",
		Items: []merchantEmailItem{{Text: "Lamp", Quantity: 1}},
	}, dupRaw("DUP-3"))
	dupEvents := []sealedEvent{openMatch, quoteBefore, dup1, dup2, dup3}
	dupBeforeJSON, err := json.Marshal(dupEvents)
	require.NoError(t, err)
	confOut["three_duplicate_charges_with_quote"] = pg6JSONRes(t, v1ConfirmationOf(dupEvents), nil)
	dupAfterJSON, err := json.Marshal(dupEvents)
	require.NoError(t, err)
	require.Equal(t, string(dupBeforeJSON), string(dupAfterJSON), "v1ConfirmationOf must not mutate caller's events or nested fields")

	// Unfoldable events (no opening event -> foldDeal fails -> Compared is nil).
	orphanConf := pg6BuildConfirmationEvent("ev-orphan", 1, "shop.example", true, true, merchantEmailParsed{
		Kind: "confirmation", OrderID: "ORPHAN-1", TotalMinor: pg3Int64Ptr(4500), Currency: "USD",
	}, nil)
	confOut["unfoldable_orphan_confirmation"] = pg6JSONRes(t, v1ConfirmationOf([]sealedEvent{orphanConf}), nil)

	// 2. Direct withoutOtherEmails tests (including non-mutation check).
	woeIn := []sealedEvent{
		openMatch,
		pg6BuildConfirmationEvent("q1", 2, "shop.example", false, false, merchantEmailParsed{Kind: "quote"}, nil),
		pg6BuildConfirmationEvent("c1", 3, "shop.example", false, false, merchantEmailParsed{Kind: "confirmation"}, nil),
		pg6BuildConfirmationEvent("x1", 4, "shop.example", false, false, merchantEmailParsed{Kind: "cancellation"}, nil),
		pg6BuildConfirmationEvent("e1", 5, "shop.example", false, false, merchantEmailParsed{Kind: ""}, nil),
	}
	woeBeforeJSON, err := json.Marshal(woeIn)
	require.NoError(t, err)
	woeGot := withoutOtherEmails(woeIn)
	woeAfterJSON, err := json.Marshal(woeIn)
	require.NoError(t, err)
	require.Equal(t, string(woeBeforeJSON), string(woeAfterJSON), "withoutOtherEmails must not mutate input slice or nested fields")
	woeIDs := make([]string, len(woeGot))
	for i, se := range woeGot {
		woeIDs[i] = se.CapsuleID
	}
	withoutOtherOut := map[string]pg6ReportJSONResult{
		"keeps_open_and_confirmation": pg6JSONRes(t, woeIDs, nil),
		"nil_input":                   pg6JSONRes(t, withoutOtherEmails(nil), nil),
	}

	// 3. Direct withoutChargeDate tests.
	wcdIn := []comparedValue{
		{What: "total", Result: "match", Recorded: "$45.00", Confirmed: "$45.00"},
		{What: "charged_before_cancel_by", Result: "differs", Detail: "Charged on 2026-02-10 before 2026-02-20"},
		{What: "duplicate_charge", Result: "none_found"},
	}
	withoutChargeOut := map[string]pg6ReportJSONResult{
		"strips_charge_date_detail": pg6JSONRes(t, withoutChargeDate(slices.Clone(wcdIn)), nil),
		"nil_input":                 pg6JSONRes(t, withoutChargeDate(nil), nil),
	}

	// 4. Direct everyDifference tests (nil, fold error, fallback !found, non-dup preserved, expanded dup).
	expandedDup := everyDifference(
		[]comparedValue{{What: "duplicate_charge", Result: "differs", Detail: "joined"}},
		[]sealedEvent{openMatch, dup1, dup2, dup3}, "ev-dup-3",
	)
	require.Len(t, expandedDup, 2, "third duplicate charge must expand to 2 separate entries")
	everyDiffOut := map[string]pg6ReportJSONResult{
		"nil_compared": pg6JSONRes(t, everyDifference(nil, dupEvents, "ev-dup-3"), nil),
		// Point 9e (line 73 `||`): foldDeal fails (no opening event), while
		// merchantReport on {dup1, dup2} would flag duplicate_charge on ev-dup-2
		// if `compared == nil || err != nil` were weakened to `&&`.
		"fold_error_unchanged": pg6JSONRes(t, everyDifference(
			[]comparedValue{{What: "duplicate_charge", Result: "differs", Detail: "kept"}},
			[]sealedEvent{dup1, dup2}, "ev-dup-2",
		), nil),
		// Point 9e (line 79 `||`): What=="duplicate_charge" with Result!="differs"
		// must stay untouched (weakening `||` to `&&` expands it into 2 entries).
		"duplicate_non_differs_preserved": pg6JSONRes(t, everyDifference(
			[]comparedValue{{What: "duplicate_charge", Result: "none_found"}},
			[]sealedEvent{openMatch, dup1, dup2, dup3}, "ev-dup-3",
		), nil),
		"fallback_not_found_keeps_entry": pg6JSONRes(t, everyDifference(
			[]comparedValue{{What: "duplicate_charge", Result: "differs", Detail: "unmatched anomaly detail"}},
			[]sealedEvent{openMatch, dup1}, "ev-dup-1",
		), nil),
		"non_duplicate_total_preserved": pg6JSONRes(t, everyDifference(
			[]comparedValue{{What: "total", Result: "differs", Detail: "custom total sentence"}},
			[]sealedEvent{openMatch, diffEv}, "ev-diff",
		), nil),
		"duplicate_expanded_to_two": pg6JSONRes(t, expandedDup, nil),
	}

	// 5. Direct v1ConfirmationLines covering every arm, unknown What, trailing period trimming, single vs multi.
	linesOut := map[string]pg6ReportJSONResult{
		"empty": pg6JSONRes(t, v1ConfirmationLines(nil), nil),
		"single_shop_all_arms_and_unknown_what": pg6JSONRes(t, v1ConfirmationLines([]v1Confirmation{
			{
				Step:         "s1",
				From:         "shop.example",
				SignedByShop: true,
				Compared: []comparedValue{
					{What: "total", Result: "differs", Detail: "Price was $45.00; email says $64.00."},
					{What: "quantity", Result: "within_limit"},
					{What: "duplicate_charge", Result: "none_found"},
					{What: "charged_before_cancel_by", Result: "not_compared"},
					{What: "custom_field", Result: "match"},
					{What: "other_unknown", Result: "unrecognized_result"},
				},
			},
		}), nil),
		"multi_three_who_variants_and_empty_compared": pg6JSONRes(t, v1ConfirmationLines([]v1Confirmation{
			{Step: "s1", SignedByShop: true, Compared: []comparedValue{{What: "total", Result: "match"}}},
			{Step: "s2", SignedByShop: false, From: "", Compared: []comparedValue{{What: "total", Result: "not_compared"}}},
			{Step: "s3", SignedByShop: false, From: "mailer.example", Compared: nil},
		}), nil),
	}

	// 6. CLI `deal report --deal ID` end-to-end starting from a deal with NOTHING noted on it (Rule 7),
	// then after noting a confirmation email, plus seller / withheld / shared counterparty.
	cliOut := map[string]pg6ConfirmationCLICase{}

	hs := pg3MakeAgreedDeal(t, "pg6-v1-conf-cli", false)
	pg6MarkShelf(t, hs.buyer)
	pg6MarkShelf(t, hs.seller)
	buyerProf := hs.buyer.session.p
	sellerProf := hs.seller.session.p

	// Close in-process sessions before running CLI against the SQLite DBs.
	hs.buyer.close()
	hs.seller.close()

	// Case A: fresh buyer deal with NOTHING noted on it -> recorded=false, v1NoConfirmation.
	stdout, stderr, err := pg6RunCLI(t, &buyerProf, "", "deal", "report", "--deal", hs.dealID)
	require.NoError(t, err)
	hasConf, confMap := pg6ExtractConfirmationMember(t, stdout)
	jcs, dig := pg3JCS(t, confMap)
	cliOut["buyer_nothing_noted"] = pg6ConfirmationCLICase{
		HasConfirmation: hasConf, ConfirmationJCS: jcs, ConfirmationDig: dig, Stderr: pgSharedStrPtr(stderr), ExitCode: cli.ExitCode(err),
	}

	// Case B: seller's own deal report -> confirmation absent.
	stdout, stderr, err = pg6RunCLI(t, &sellerProf, "", "deal", "report", "--deal", hs.dealID)
	require.NoError(t, err)
	hasConf, _ = pg6ExtractConfirmationMember(t, stdout)
	cliOut["seller_own_report_no_confirmation"] = pg6ConfirmationCLICase{
		HasConfirmation: hasConf, Stderr: pgSharedStrPtr(stderr), ExitCode: cli.ExitCode(err),
	}

	// Now note confirmation.eml on a second fresh buyer deal (using pg3DeterministicStep + supplied key records, zero DNS!).
	hs2 := pg3MakeAgreedDeal(t, "pg6-v1-conf-noted", false)
	evEmail := pg6SuppliedConfirmationEmail(t)
	hs2.buyer.now = hs2.buyer.now.Add(5 * time.Minute)
	// Seed opening + evidence step in buyer's deal journal deterministically via storeV1.
	openEv := pg3BuyerOpenEvent()
	openEv.Open.Who.Domain = "shop.example"
	stepOpen := pg3DeterministicStep(t, hs2.buyer.session, hs2.dealID, nil, hs2.buyer.now, openEv, true, true)
	existingEvents, err := hs2.buyer.session.storeV1(ctx, hs2.dealID, stepOpen)
	require.NoError(t, err)

	hs2.buyer.now = hs2.buyer.now.Add(time.Minute)
	evNote := dealEvent{
		Kind: "evidence",
		Evidence: &dealEvidence{
			About:    "merchant confirmation",
			Source:   "email",
			Verified: true,
			Email:    evEmail,
		},
	}
	stepEmail := pg3DeterministicStep(t, hs2.buyer.session, hs2.dealID, existingEvents, hs2.buyer.now, evNote, false, true)
	_, err = hs2.buyer.session.storeV1(ctx, hs2.dealID, stepEmail)
	require.NoError(t, err)
	pg6MarkShelf(t, hs2.buyer)
	buyer2Prof := hs2.buyer.session.p
	hs2.buyer.close()
	hs2.seller.close()

	// Case C: buyer deal report after noting confirmation email -> recorded=true with exact emails & lines.
	stdout, stderr, err = pg6RunCLI(t, &buyer2Prof, "", "deal", "report", "--deal", hs2.dealID)
	require.NoError(t, err)
	hasConf, confMap = pg6ExtractConfirmationMember(t, stdout)
	jcs, dig = pg3JCS(t, confMap)
	cliOut["buyer_with_confirmation_email"] = pg6ConfirmationCLICase{
		HasConfirmation: hasConf, ConfirmationJCS: jcs, ConfirmationDig: dig, Stderr: pgSharedStrPtr(stderr), ExitCode: cli.ExitCode(err),
	}

	// Case D: buyer --withheld bundle -> confirmation absent.
	withheldOut := filepath.Join(t.TempDir(), "withheld.json")
	stdout, stderr, err = pg6RunCLI(t, &buyer2Prof, "", "deal", "report", "--deal", hs2.dealID, "--bundle", withheldOut, "--withheld")
	require.NoError(t, err)
	hasConf, _ = pg6ExtractConfirmationMember(t, stdout)
	cliOut["buyer_withheld_no_confirmation"] = pg6ConfirmationCLICase{
		HasConfirmation: hasConf, Stderr: pgSharedStrPtr(stderr), ExitCode: cli.ExitCode(err),
	}

	// Case E: buyer --share counterparty -> confirmation absent.
	sharedOut := filepath.Join(t.TempDir(), "shared.json")
	stdout, stderr, err = pg6RunCLI(t, &buyer2Prof, "", "deal", "report", "--deal", hs2.dealID, "--bundle", sharedOut, "--share", "counterparty", "--to", "Shop Example")
	require.NoError(t, err)
	hasConf, _ = pg6ExtractConfirmationMember(t, stdout)
	cliOut["buyer_shared_counterparty_no_confirmation"] = pg6ConfirmationCLICase{
		HasConfirmation: hasConf, Stderr: pgSharedStrPtr(stderr), ExitCode: cli.ExitCode(err),
	}

	// Refusal: deal report for unknown deal (records stdout, stderr, exit code, files written, store before/after, and named error class).
	unkDir := t.TempDir()
	unkDirSnap := pgSharedDirSnapshot(t, unkDir)
	unkBefore, snapUnkBefore := pg6CaptureStore(t, buyer2Prof.Connection.Database)
	rStdout, rStderr, err := pg6RunCLI(t, &buyer2Prof, "", "deal", "report", "--deal", "deal-0000000000000000", "--bundle", filepath.Join(unkDir, "never.json"))
	require.Error(t, err)
	unkAfter, snapUnkAfter := pg6CaptureStore(t, buyer2Prof.Connection.Database)
	unkUnchanged := snapUnkBefore == snapUnkAfter
	cliOut["refuse_unknown_deal"] = pg6ConfirmationCLICase{
		Stdout:         pgSharedStrPtr(pgSharedNormPath(rStdout, unkDir)),
		Stderr:         pgSharedStrPtr(pgSharedNormPath(rStderr, unkDir)),
		ExitCode:       cli.ExitCode(err),
		FilesWritten:   pgSharedDirChanges(t, unkDir, unkDirSnap),
		StoreBefore:    &unkBefore,
		StoreAfter:     &unkAfter,
		StoreUnchanged: &unkUnchanged,
		Err:            pg6ErrVal(err),
	}

	fix := pg6V1ConfirmationFixture{
		V1ConfirmationOf:    confOut,
		WithoutOtherEmails:  withoutOtherOut,
		WithoutChargeDate:   withoutChargeOut,
		EveryDifference:     everyDiffOut,
		V1ConfirmationLines: linesOut,
		CLIDealReport:       cliOut,
	}
	pg6Compare(t, "v1_report_confirmation.json", pg3Marshal(t, fix))
}
