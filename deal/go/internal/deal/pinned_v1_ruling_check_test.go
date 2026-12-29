// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/stretchr/testify/require"
)

type pg3ReadCaseInputCase struct {
	Name       string `json:"name"`
	CopyCount  int    `json:"copy_count"`
	RecordHash string `json:"record_sha256,omitempty"`
	ErrorKind  string `json:"error_kind,omitempty"`
	Error      string `json:"error,omitempty"`
	SafeError  string `json:"safe_error,omitempty"`
}

type pg3SourcesAgreeCase struct {
	Name   string `json:"name"`
	Side   string `json:"side"`
	Result bool   `json:"result"`
}

type pg3GatherCase struct {
	Name      string `json:"name"`
	DealID    string `json:"deal_id,omitempty"`
	Row       string `json:"row,omitempty"`
	LogID     string `json:"log_id,omitempty"`
	Decision  string `json:"decision_jcs,omitempty"`
	SHA256    string `json:"decision_jcs_sha256,omitempty"`
	ErrorKind string `json:"error_kind,omitempty"`
	Error     string `json:"error,omitempty"`
	SafeError string `json:"safe_error,omitempty"`
}

type pg3SealedRulingCase struct {
	Name      string `json:"name"`
	BodyJCS   string `json:"body_jcs,omitempty"`
	SHA256    string `json:"body_jcs_sha256,omitempty"`
	ErrorKind string `json:"error_kind,omitempty"`
	Error     string `json:"error,omitempty"`
	SafeError string `json:"safe_error,omitempty"`
}

type pg3DecidedByCase struct {
	Name      string `json:"name"`
	OK        bool   `json:"ok"`
	ErrorKind string `json:"error_kind,omitempty"`
	Error     string `json:"error,omitempty"`
	SafeError string `json:"safe_error,omitempty"`
}

type pg3RulingFlagCase struct {
	Name      string `json:"name"`
	ErrorKind string `json:"error_kind,omitempty"`
	Error     string `json:"error,omitempty"`
	SafeError string `json:"safe_error,omitempty"`
}

type pg3V1RulingCheckSuite struct {
	Target          string                 `json:"target"`
	ReadCaseInputs  []pg3ReadCaseInputCase `json:"read_case_inputs"`
	SourcesAgree    []pg3SourcesAgreeCase  `json:"sources_agree"`
	GatherAndDecide []pg3GatherCase        `json:"gather_and_decide"`
	SealedRulingOf  []pg3SealedRulingCase  `json:"sealed_ruling_of"`
	CheckDecidedBy  []pg3DecidedByCase     `json:"check_decided_by"`
	FlagRefusals    []pg3RulingFlagCase    `json:"command_flag_refusals"`
}

func TestPinnedV1RulingCheck(t *testing.T) {
	ctx := t.Context()

	// 1. sourcesAgree (pure matrix across nil/non-nil, buyer/seller, own/held/fork).
	baseSources := xdealv1.RulingSources{
		Buyer: xdealv1.BuyerSources{
			Own:          xdealv1.Some("rec-b-1"),
			HeldBySeller: xdealv1.Some("rec-b-1"),
			ForkAt:       0,
		},
		Seller: xdealv1.SellerSources{
			Own:         xdealv1.Some("rec-s-1"),
			HeldByBuyer: xdealv1.Some("rec-s-1"),
			ForkAt:      0,
		},
	}
	cloneSources := func(edit func(*xdealv1.RulingSources)) *xdealv1.RulingSources {
		s := baseSources
		if edit != nil {
			edit(&s)
		}
		return &s
	}

	var sourcesCases []pg3SourcesAgreeCase
	for _, tc := range []struct {
		name string
		gSrc *xdealv1.RulingSources
		bSrc *xdealv1.RulingSources
		side string
	}{
		{"both_nil_buyer", nil, nil, xdealv1.RoleBuyer},
		{"both_nil_seller", nil, nil, xdealv1.RoleSeller},
		{"g_nil_body_non_nil", nil, cloneSources(nil), xdealv1.RoleBuyer},
		{"g_non_nil_body_nil", cloneSources(nil), nil, xdealv1.RoleSeller},
		{"buyer_exact_match", cloneSources(nil), cloneSources(nil), xdealv1.RoleBuyer},
		{"buyer_same_presence_different_ids_still_agree", cloneSources(func(s *xdealv1.RulingSources) { s.Buyer.Own = xdealv1.Some("rec-b-9") }), cloneSources(nil), xdealv1.RoleBuyer},
		{"buyer_own_null_vs_present_disagree", cloneSources(func(s *xdealv1.RulingSources) { s.Buyer.Own = xdealv1.NullOf[string]() }), cloneSources(nil), xdealv1.RoleBuyer},
		{"buyer_held_by_seller_disagree", cloneSources(func(s *xdealv1.RulingSources) { s.Buyer.HeldBySeller = xdealv1.NullOf[string]() }), cloneSources(nil), xdealv1.RoleBuyer},
		{"buyer_fork_at_disagree", cloneSources(func(s *xdealv1.RulingSources) { s.Buyer.ForkAt = 2 }), cloneSources(nil), xdealv1.RoleBuyer},
		{"buyer_ignores_seller_diff", cloneSources(func(s *xdealv1.RulingSources) { s.Seller.ForkAt = 3 }), cloneSources(nil), xdealv1.RoleBuyer},
		{"seller_exact_match", cloneSources(nil), cloneSources(nil), xdealv1.RoleSeller},
		{"seller_own_absent_vs_present_disagree", cloneSources(func(s *xdealv1.RulingSources) { s.Seller.Own = xdealv1.Null[string]{} }), cloneSources(nil), xdealv1.RoleSeller},
		{"seller_held_by_buyer_disagree", cloneSources(func(s *xdealv1.RulingSources) { s.Seller.HeldByBuyer = xdealv1.NullOf[string]() }), cloneSources(nil), xdealv1.RoleSeller},
		{"seller_fork_at_disagree", cloneSources(func(s *xdealv1.RulingSources) { s.Seller.ForkAt = 2 }), cloneSources(nil), xdealv1.RoleSeller},
		{"seller_ignores_buyer_diff", cloneSources(func(s *xdealv1.RulingSources) { s.Buyer.ForkAt = 4 }), cloneSources(nil), xdealv1.RoleSeller},
	} {
		g := xdealv1.GatheredCase{Case: xdealv1.Case{Sources: tc.gSrc}}
		body := xdealv1.RulingBody{Sources: tc.bSrc}
		sourcesCases = append(sourcesCases, pg3SourcesAgreeCase{
			Name:   tc.name,
			Side:   tc.side,
			Result: sourcesAgree(g, body, tc.side),
		})
	}

	// 2. Real 3-party deterministic adjudicated deal (buyer, seller, adjudicator).
	h := pg3MakeAgreedDeal(t, "ruling-check", true)
	dealID := h.dealID
	me := h.adj.pubHex()

	// Buyer disputes row "delivered" (owed by seller).
	h.buyer.now = h.buyer.now.Add(5 * time.Minute)
	disputeAct, err := h.buyer.session.store.Dispute(ctx, dealID, dealapi.DisputeIn{
		Row:       "delivered",
		Forum:     xdealv1.ForumAutoTwin,
		ReachedBy: "email",
	})
	require.NoError(t, err)
	disputeBytes, err := json.Marshal(v1Push{Record: disputeAct.Pair})
	require.NoError(t, err)
	disputePath := filepath.Join(h.buyer.dir, "dispute.json")
	require.NoError(t, os.WriteFile(disputePath, disputeBytes, 0o600))

	// Phase A: seller silent -> tick both -> write answers.
	h.buyer.tick(24 * time.Hour)
	h.seller.tick(24 * time.Hour)
	buyerAnsSilent := pg3WriteFullAnswer(t, h.buyer, dealID, me, "rc-buyer-1", "buyer-ans-1.json")
	sellerAnsSilent := pg3WriteFullAnswer(t, h.seller, dealID, me, "rc-seller-1", "seller-ans-1.json")

	// Phase B: seller states delivered=not_met -> tick seller -> write new answer.
	h.seller.now = h.seller.now.Add(time.Hour)
	_, err = h.seller.session.store.Statement(ctx, dealID, dealapi.StatementIn{
		Statements: []xdealv1.StatementItem{{Row: "delivered", Value: xdealv1.ValueNotMet}},
		ReachedBy:  "email",
	})
	require.NoError(t, err)
	h.seller.tick(24 * time.Hour)
	sellerAnsNotMet := pg3WriteFullAnswer(t, h.seller, dealID, me, "rc-seller-2", "seller-ans-2.json")

	// Phase C: seller later states delivered=met -> tick seller -> write later answer.
	h.seller.now = h.seller.now.Add(time.Hour)
	_, err = h.seller.session.store.Statement(ctx, dealID, dealapi.StatementIn{
		Statements: []xdealv1.StatementItem{{Row: "delivered", Value: xdealv1.ValueMet}},
	})
	require.NoError(t, err)
	h.seller.tick(24 * time.Hour)
	sellerAnsLaterMet := pg3WriteFullAnswer(t, h.seller, dealID, me, "rc-seller-3", "seller-ans-3.json")

	// 3. readCaseInputs cases.
	var readCases []pg3ReadCaseInputCase
	{
		badJSONPath := filepath.Join(h.buyer.dir, "bad-dispute.json")
		require.NoError(t, os.WriteFile(badJSONPath, []byte(`{"not_record":1}`), 0o600))
		missingDispute := filepath.Join(h.buyer.dir, "missing-dispute.json")
		missingCopy := filepath.Join(h.buyer.dir, "missing-copy.json")

		for _, tc := range []struct {
			name    string
			dispute string
			copies  []string
		}{
			{"refuse_missing_dispute_file", missingDispute, nil},
			{"refuse_not_push_file", badJSONPath, nil},
			{"valid_dispute_no_copies", disputePath, nil},
			{"refuse_missing_copy_file", disputePath, []string{missingCopy}},
		} {
			rec, cc, rErr := readCaseInputs(tc.dispute, tc.copies)
			c := pg3ReadCaseInputCase{Name: tc.name, CopyCount: len(cc)}
			if rErr != nil {
				k, txt, safe := pg3ErrInfo(rErr)
				c.ErrorKind = k
				c.Error = pg3NormPath(txt, h.buyer.dir)
				c.SafeError = pg3NormPath(safe, h.buyer.dir)
			} else {
				_, c.RecordHash = pg3RawJCS(t, rec)
			}
			readCases = append(readCases, c)
		}
	}

	// 4. gatherAnswered + xdealv1.DecideCaseOwedBy across silent / not_met / later_met / bounded-by-ruling.
	var gatherCases []pg3GatherCase
	disputeRec, _, err := readCaseInputs(disputePath, nil)
	require.NoError(t, err)

	gSilent, err := h.adj.session.gatherAnswered(disputeRec, nil, []string{buyerAnsSilent, sellerAnsSilent}, dealID, me)
	require.NoError(t, err)
	{
		d := xdealv1.DecideCaseOwedBy(gSilent, xdealv1.RoleSeller, xdealv1.Null[string]{})
		jcs, sum := pg3JCS(t, d)
		gatherCases = append(gatherCases, pg3GatherCase{
			Name: "seller_silent_needs_person", DealID: gSilent.DealID, Row: gSilent.Row, LogID: gSilent.LogID, Decision: jcs, SHA256: sum,
		})
	}

	gNotMet, err := h.adj.session.gatherAnswered(disputeRec, nil, []string{buyerAnsSilent, sellerAnsNotMet}, dealID, me)
	require.NoError(t, err)
	decNotMet := xdealv1.DecideCaseOwedBy(gNotMet, xdealv1.RoleSeller, xdealv1.Null[string]{})
	require.NotNil(t, decNotMet.Decisive)
	{
		jcs, sum := pg3JCS(t, decNotMet)
		gatherCases = append(gatherCases, pg3GatherCase{
			Name: "seller_not_met_decisive", DealID: gNotMet.DealID, Row: gNotMet.Row, LogID: gNotMet.LogID, Decision: jcs, SHA256: sum,
		})
	}

	// Seal the ruling at Phase B (when seller stated not_met).
	rulingBody := gNotMet.RulingOf(xdealv1.ValueNotMet, xdealv1.Some(xdealv1.RoleSeller), nil, true, xdealv1.ForumAutoTwin)
	h.adj.now = h.seller.now.Add(10 * time.Minute)
	sealedRuling, err := xdealv1.SealRuling(ctx, h.adj.session.shelf, gNotMet.Case, rulingBody, h.adj.now)
	require.NoError(t, err)
	rulingPush, err := json.Marshal(v1Push{Record: sealedRuling.Pair})
	require.NoError(t, err)
	rulingPath := filepath.Join(h.adj.dir, "ruling.json")
	require.NoError(t, os.WriteFile(rulingPath, rulingPush, 0o600))

	// Phase C: seller later stated met; unbounded needs_person, bounded by ruling.Read.Seller stays decisive!
	gLater, err := h.adj.session.gatherAnswered(disputeRec, nil, []string{buyerAnsSilent, sellerAnsLaterMet}, dealID, me)
	require.NoError(t, err)
	{
		dUnbounded := xdealv1.DecideCaseOwedBy(gLater, xdealv1.RoleSeller, xdealv1.Null[string]{})
		jcs, sum := pg3JCS(t, dUnbounded)
		gatherCases = append(gatherCases, pg3GatherCase{
			Name: "seller_later_met_unbounded_needs_person", DealID: gLater.DealID, Row: gLater.Row, LogID: gLater.LogID, Decision: jcs, SHA256: sum,
		})
		dBounded := xdealv1.DecideCaseOwedBy(gLater, xdealv1.RoleSeller, rulingBody.Read.Seller)
		jcs, sum = pg3JCS(t, dBounded)
		gatherCases = append(gatherCases, pg3GatherCase{
			Name: "seller_later_met_bounded_by_ruling_stays_decisive", DealID: gLater.DealID, Row: gLater.Row, LogID: gLater.LogID, Decision: jcs, SHA256: sum,
		})
	}

	// gatherAnswered refusal: wrong adjudicator key.
	{
		_, gErr := h.adj.session.gatherAnswered(disputeRec, nil, []string{buyerAnsSilent, sellerAnsSilent}, dealID, h.buyer.pubHex())
		k, txt, safe := pg3ErrInfo(gErr)
		gatherCases = append(gatherCases, pg3GatherCase{
			Name: "refuse_wrong_adjudicator_key", ErrorKind: k, Error: txt, SafeError: safe,
		})
	}
	// gatherAnswered refusal: missing answer file.
	{
		missingAns := filepath.Join(h.adj.dir, "missing-answer.json")
		_, gErr := h.adj.session.gatherAnswered(disputeRec, nil, []string{missingAns}, dealID, me)
		k, txt, safe := pg3ErrInfo(gErr)
		gatherCases = append(gatherCases, pg3GatherCase{
			Name: "refuse_missing_answer_file", ErrorKind: k, Error: pg3NormPath(txt, h.adj.dir), SafeError: pg3NormPath(safe, h.adj.dir),
		})
	}

	// 5. sealedRulingOf (valid + all 8 refusal branches).
	var sealedCases []pg3SealedRulingCase
	{
		missingRuling := filepath.Join(h.adj.dir, "missing-ruling.json")
		notPushPath := filepath.Join(h.adj.dir, "not-push.json")
		require.NoError(t, os.WriteFile(notPushPath, []byte(`{"foo":"bar"}`), 0o600))
		badSigPath := filepath.Join(h.adj.dir, "bad-sig-ruling.json")
		require.NoError(t, os.WriteFile(badSigPath, []byte(`{"record":{"header":{},"payload":"e30="}}`), 0o600))

		checkSealed := func(name, path string, g xdealv1.GatheredCase, adjKey string) {
			rb, sErr := sealedRulingOf(path, g, adjKey)
			c := pg3SealedRulingCase{Name: name}
			if sErr != nil {
				k, txt, safe := pg3ErrInfo(sErr)
				c.ErrorKind = k
				c.Error = pg3NormPath(pg3NormPath(txt, h.adj.dir), h.buyer.dir)
				c.SafeError = pg3NormPath(pg3NormPath(safe, h.adj.dir), h.buyer.dir)
			} else {
				c.BodyJCS, c.SHA256 = pg3JCS(t, rb)
			}
			sealedCases = append(sealedCases, c)
		}

		checkSealed("valid_ruling", rulingPath, gLater, me)
		checkSealed("refuse_missing_file", missingRuling, gLater, me)
		checkSealed("refuse_not_push_file", notPushPath, gLater, me)
		checkSealed("refuse_does_not_verify", badSigPath, gLater, me)
		checkSealed("refuse_non_ruling_dispute_file", disputePath, gLater, me)
		checkSealed("refuse_wrong_adjudicator_key", rulingPath, gLater, h.buyer.pubHex())
		{
			other := gLater
			other.LogID = "case/other-book"
			checkSealed("refuse_wrong_case_book_log_id", rulingPath, other, me)
		}
		{
			other := gLater
			other.DealID = pg3OtherDealID
			checkSealed("refuse_wrong_deal_id", rulingPath, other, me)
		}
		{
			other := gLater
			other.Row = "paid_as_agreed"
			checkSealed("refuse_wrong_row", rulingPath, other, me)
		}
		{
			other := gLater
			other.Keys.Buyer = pg3Hex32("other-buyer")
			checkSealed("refuse_wrong_keys", rulingPath, other, me)
		}
	}

	// 6. checkDecidedBy (pass + all 4 refusal branches).
	var decidedByCases []pg3DecidedByCase
	decID := decNotMet.Decisive.RecordID
	for _, tc := range []struct {
		name string
		g    xdealv1.GatheredCase
		f    rulingFlags
	}{
		{
			name: "valid_decided_by_passes",
			g:    gNotMet,
			f:    rulingFlags{decidedBy: decID, value: xdealv1.ValueNotMet, against: xdealv1.Some(xdealv1.RoleSeller)},
		},
		{
			name: "refuse_needs_person",
			g:    gSilent,
			f:    rulingFlags{decidedBy: decID, value: xdealv1.ValueNotMet, against: xdealv1.Some(xdealv1.RoleSeller)},
		},
		{
			name: "refuse_wrong_record_id",
			g:    gNotMet,
			f:    rulingFlags{decidedBy: "rec-wrong", value: xdealv1.ValueNotMet, against: xdealv1.Some(xdealv1.RoleSeller)},
		},
		{
			name: "refuse_wrong_value",
			g:    gNotMet,
			f:    rulingFlags{decidedBy: decID, value: xdealv1.ValueMet, against: xdealv1.Some(xdealv1.RoleSeller)},
		},
		{
			name: "refuse_wrong_against_buyer",
			g:    gNotMet,
			f:    rulingFlags{decidedBy: decID, value: xdealv1.ValueNotMet, against: xdealv1.Some(xdealv1.RoleBuyer)},
		},
		{
			name: "refuse_null_against",
			g:    gNotMet,
			f:    rulingFlags{decidedBy: decID, value: xdealv1.ValueNotMet, against: xdealv1.NullOf[string]()},
		},
	} {
		err := checkDecidedBy(tc.g, xdealv1.RoleSeller, tc.f)
		k, txt, safe := pg3ErrInfo(err)
		decidedByCases = append(decidedByCases, pg3DecidedByCase{
			Name: tc.name, OK: err == nil, ErrorKind: k, Error: txt, SafeError: safe,
		})
	}

	// 7. dealRulingCheckCommand flag validation refusals (offline, zero store).
	var flagCases []pg3RulingFlagCase
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"refuse_bad_deal_id", []string{"--deal", "not-a-deal"}},
		{"refuse_missing_row", []string{"--deal", pg3DealID}},
		{"refuse_missing_dispute", []string{"--deal", pg3DealID, "--row", "delivered"}},
		{"refuse_missing_offer", []string{"--deal", pg3DealID, "--row", "delivered", "--dispute", "d.json"}},
		{"refuse_zero_answers", []string{"--deal", pg3DealID, "--row", "delivered", "--dispute", "d.json", "--offer", "o.json"}},
		{"refuse_three_answers", []string{"--deal", pg3DealID, "--row", "delivered", "--dispute", "d.json", "--offer", "o.json", "--answer", "a1", "--answer", "a2", "--answer", "a3"}},
		{"refuse_three_copies", []string{"--deal", pg3DealID, "--row", "delivered", "--dispute", "d.json", "--offer", "o.json", "--answer", "a1", "--copy", "c1", "--copy", "c2", "--copy", "c3"}},
		{"refuse_empty_ruling_flag", []string{"--deal", pg3DealID, "--row", "delivered", "--dispute", "d.json", "--offer", "o.json", "--answer", "a1", "--ruling", ""}},
	} {
		cmd := dealRulingCheckCommand()
		cmd.SilenceErrors = true
		cmd.SilenceUsage = true
		cmd.SetArgs(tc.args)
		cErr := cmd.ExecuteContext(ctx)
		k, txt, safe := pg3ErrInfo(cErr)
		flagCases = append(flagCases, pg3RulingFlagCase{
			Name: tc.name, ErrorKind: k, Error: txt, SafeError: safe,
		})
	}

	suite := pg3V1RulingCheckSuite{
		Target:          "deal/go/internal/deal/deal_v1_ruling_check.go",
		ReadCaseInputs:  readCases,
		SourcesAgree:    sourcesCases,
		GatherAndDecide: gatherCases,
		SealedRulingOf:  sealedCases,
		CheckDecidedBy:  decidedByCases,
		FlagRefusals:    flagCases,
	}
	pg3Compare(t, "v1_ruling_check.json", pg3Marshal(t, suite))
}
