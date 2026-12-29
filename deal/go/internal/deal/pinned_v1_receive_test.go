// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
)

type pg3ShownNamesCase struct {
	Name   string   `json:"name"`
	Input  []string `json:"input"`
	Output string   `json:"output"`
}

type pg3ReceivedRefusalCase struct {
	Name      string `json:"name"`
	ErrorKind string `json:"error_kind"`
	Error     string `json:"error"`
	SafeError string `json:"safe_error"`
}

type pg3WordsCase struct {
	Name   string `json:"name"`
	Output string `json:"output"`
}

type pg3BoolCase struct {
	Name   string `json:"name"`
	Result bool   `json:"result"`
}

type pg3ReadReceivedCase struct {
	Name      string `json:"name"`
	Kind      string `json:"kind,omitempty"`
	DealID    string `json:"deal_id,omitempty"`
	HasSent   bool   `json:"has_sent,omitempty"`
	HasBook   bool   `json:"has_book,omitempty"`
	ErrorKind string `json:"error_kind,omitempty"`
	Error     string `json:"error,omitempty"`
	SafeError string `json:"safe_error,omitempty"`
}

type pg3ReceiveV1Case struct {
	Name                  string `json:"name"`
	OutputJCS             string `json:"output_jcs,omitempty"`
	SHA256                string `json:"output_jcs_sha256,omitempty"`
	OutFile               string `json:"out_file_sha256,omitempty"`
	CounterpartyLogID     string `json:"counterparty_log_id,omitempty"`
	CounterpartyAgreement string `json:"counterparty_agreement,omitempty"`
	ErrorKind             string `json:"error_kind,omitempty"`
	Error                 string `json:"error,omitempty"`
	SafeError             string `json:"safe_error,omitempty"`
}

type pg3ConflictWordsCase struct {
	Name  string `json:"name"`
	Words string `json:"words"`
}

type pg3V1ReceiveSuite struct {
	Target          string                   `json:"target"`
	ShownNames      []pg3ShownNamesCase      `json:"shown_names"`
	ReceivedRefusal []pg3ReceivedRefusalCase `json:"received_refusal"`
	Replaces        []pg3BoolCase            `json:"replaces"`
	RecordWords     []pg3WordsCase           `json:"record_words"`
	ProofWords      []pg3WordsCase           `json:"proof_words"`
	MapValues       string                   `json:"map_values_jcs"`
	ReceivedStmt    []pg3BoolCase            `json:"received_statement"`
	BuyersOffer     []pg3BoolCase            `json:"buyers_offer"`
	ReadReceived    []pg3ReadReceivedCase    `json:"read_received"`
	RefuseOwnDeal   []pg3ReceivedRefusalCase `json:"refuse_own_deal"`
	ReceiveV1Cases  []pg3ReceiveV1Case       `json:"receive_v1"`
	ConflictCases   []pg3ConflictWordsCase   `json:"conflict_words"`
	ReceiveCopy     []pg3ReceiveV1Case       `json:"receive_copy"`
	CLICases        []pg3ReceiveV1Case       `json:"command_cli_cases"`
}

func newPG3ReceiveCmd(t *testing.T, flags ...string) (*cobra.Command, *bytes.Buffer) {
	t.Helper()
	cmd := dealReceiveCommand()
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.Flags().Bool("json", true, "")
	for i := 0; i < len(flags); i += 2 {
		require.NoError(t, cmd.Flags().Set(flags[i], flags[i+1]))
	}
	return cmd, &buf
}

func TestPinnedV1Receive(t *testing.T) {
	ctx := t.Context()

	// 1. shownNames
	var shownCases []pg3ShownNamesCase
	for _, tc := range []struct {
		name  string
		input []string
	}{
		{"empty_slice", nil},
		{"single_valid", []string{"new_field"}},
		{"five_valid", []string{"a", "b_1", "c-2", "d.3", "E4"}},
		{"six_valid_truncated_count", []string{"f1", "f2", "f3", "f4", "f5", "f6"}},
		{"eight_valid_truncated_count", []string{"f1", "f2", "f3", "f4", "f5", "f6", "f7", "f8"}},
		{"name_over_40_chars_truncated", []string{strings.Repeat("a", 45)}},
		{"invalid_char_space_blanks_all", []string{"ok", "bad name"}},
		{"invalid_char_on_sixth_blanks_all", []string{"f1", "f2", "f3", "f4", "f5", "bad<tag>"}},
	} {
		shownCases = append(shownCases, pg3ShownNamesCase{
			Name: tc.name, Input: tc.input, Output: shownNames(tc.input),
		})
	}

	// 2. receivedRefusal
	var refusalCases []pg3ReceivedRefusalCase
	for _, tc := range []struct {
		name   string
		prefix string
		err    error
	}{
		{"plain_error", "the sent record does not verify: ", errors.New("bad sig")},
		{"stage_error_no_unknowns", "the deal-book record does not verify: ", &dealprofile.StageError{Stage: dealprofile.StageSchema, Detail: "missing field"}},
		{"stage_error_with_unknowns", "the sent record does not verify: ", &dealprofile.StageError{Stage: dealprofile.StageSchema, Unknown: []string{"future_field", "extra_v2"}}},
		{"stage_error_with_unsafe_unknown", "the sent record does not verify: ", &dealprofile.StageError{Stage: dealprofile.StageSchema, Unknown: []string{"bad value"}}},
	} {
		e := receivedRefusal(tc.prefix, tc.err)
		k, txt, safe := pg3ErrInfo(e)
		refusalCases = append(refusalCases, pg3ReceivedRefusalCase{Name: tc.name, ErrorKind: k, Error: txt, SafeError: safe})
	}

	// 3. replaces
	replacesCases := []pg3BoolCase{
		{Name: "challenge_replaced", Result: replaces(xdealv1.Record{Body: &xdealv1.ChallengeDecisionBody{Outcome: xdealv1.OutcomeReplaced}})},
		{Name: "challenge_upheld", Result: replaces(xdealv1.Record{Body: &xdealv1.ChallengeDecisionBody{Outcome: xdealv1.OutcomeUpheld}})},
		{Name: "ruling_body", Result: replaces(xdealv1.Record{Body: &xdealv1.RulingBody{}})},
		{Name: "nil_body", Result: replaces(xdealv1.Record{})},
	}

	// 4. recordWords
	recordWordsCases := []pg3WordsCase{
		{Name: "refused", Output: recordWords(&evidencebook.RecordOutcome{Refused: errors.New("wrong key")})},
		{Name: "duplicate", Output: recordWords(&evidencebook.RecordOutcome{Duplicate: true})},
		{Name: "deleted", Output: recordWords(&evidencebook.RecordOutcome{Deleted: true})},
		{Name: "stored_and_counted", Output: recordWords(&evidencebook.RecordOutcome{Stored: true, Counted: true})},
		{Name: "stored_ask_for_book", Output: recordWords(&evidencebook.RecordOutcome{Stored: true, AskForBook: true})},
		{Name: "stored_only", Output: recordWords(&evidencebook.RecordOutcome{Stored: true})},
		{Name: "empty_outcome_store_fault", Output: recordWords(&evidencebook.RecordOutcome{})},
	}

	// 5. proofWords
	proofWordsCases := []pg3WordsCase{
		{Name: "refused", Output: proofWords(&evidencebook.ProofOutcome{Refused: errors.New("bad proof")})},
		{Name: "duplicate", Output: proofWords(&evidencebook.ProofOutcome{Duplicate: true})},
		{Name: "accepted", Output: proofWords(&evidencebook.ProofOutcome{Accepted: true})},
		{Name: "empty_outcome_store_fault", Output: proofWords(&evidencebook.ProofOutcome{})},
	}

	// 6. mapValues (deterministic key-sorted order).
	mv := mapValues(map[string]json.RawMessage{
		"c": json.RawMessage(`3`),
		"a": json.RawMessage(`1`),
		"b": json.RawMessage(`2`),
	})
	mvJCS, _ := pg3JCS(t, mv)

	// 7. receivedStatement & buyersOffer
	stmtPtr := &receivedInfo{book: &xdealv1.BookRead{Record: xdealv1.Record{Body: &xdealv1.StatementBody{Answer: "accepted"}}}}
	stmtVal := &receivedInfo{book: &xdealv1.BookRead{Record: xdealv1.Record{Body: xdealv1.StatementBody{CancelRequest: true}}}}
	stmtOther := &receivedInfo{book: &xdealv1.BookRead{Record: xdealv1.Record{Body: &xdealv1.RulingBody{}}}}
	_, okNil := receivedStatement(nil)
	_, okPtr := receivedStatement(stmtPtr)
	_, okVal := receivedStatement(stmtVal)
	_, okOther := receivedStatement(stmtOther)
	receivedStmtCases := []pg3BoolCase{
		{Name: "nil_info", Result: okNil},
		{Name: "pointer_statement", Result: okPtr},
		{Name: "value_statement", Result: okVal},
		{Name: "non_statement_ruling", Result: okOther},
	}

	buyersOfferCases := []pg3BoolCase{
		{Name: "nil_info", Result: buyersOffer(nil)},
		{Name: "non_propose", Result: buyersOffer(&receivedInfo{kind: xdealv1.TypeAgree, sent: &xdealv1.Sent{}})},
		{Name: "buyer_propose", Result: buyersOffer(&receivedInfo{kind: xdealv1.TypePropose, sent: &xdealv1.Sent{Record: xdealv1.Record{Body: &xdealv1.ProposeBody{Role: xdealv1.RoleBuyer}}}})},
		{Name: "seller_propose", Result: buyersOffer(&receivedInfo{kind: xdealv1.TypePropose, sent: &xdealv1.Sent{Record: xdealv1.Record{Body: &xdealv1.ProposeBody{Role: xdealv1.RoleSeller}}}})},
	}

	// 8. Store-backed readReceived, refuseOwnDeal, receiveV1, writeNaming, conflictWords, receiveCopy.
	buyer := newPG3Party(t, "buyer", "v1-receive", true)
	seller := newPG3Party(t, "seller", "v1-receive", true)
	adj := newPG3Party(t, "adjudicator", "v1-receive", true)

	adjInfo := &xdealv1.Adjudicator{
		KeyID:       adj.pubHex(),
		RulesDigest: pg3Hex32("adj-rules"),
		RulesURL:    "https://adjudicator.example/rules.json",
	}
	offerBody := pg3BuyerOfferBody(seller.pubHex(), adjInfo)
	offer, err := buyer.session.store.Offer(ctx, offerBody, "recv-offer-1")
	require.NoError(t, err)
	require.NoError(t, buyer.session.store.MarkWritten(ctx, offer))
	dealID := offer.DealID

	// No-layer offer (To: null) for refusal test.
	noLayerBody := pg3BuyerOfferBody(seller.pubHex(), nil)
	noLayerBody.To = xdealv1.NullOf[string]()
	noLayerOffer, err := buyer.session.store.Offer(ctx, noLayerBody, "recv-nolayer")
	require.NoError(t, err)

	// readReceived cases.
	var readRecvCases []pg3ReadReceivedCase
	captureRead := func(name string, s *dealSession, raw []byte) {
		info, rErr := s.readReceived(ctx, raw)
		c := pg3ReadReceivedCase{Name: name}
		if rErr != nil {
			c.ErrorKind, c.Error, c.SafeError = pg3ErrInfo(rErr)
		} else {
			c.Kind = info.kind
			c.DealID = info.dealID
			c.HasSent = info.sent != nil
			c.HasBook = info.book != nil
		}
		readRecvCases = append(readRecvCases, c)
	}
	captureRead("refuse_invalid_json", seller.session, []byte("{bad"))
	captureRead("refuse_unrecognized_object", seller.session, []byte(`{"hello":"world"}`))
	captureRead("valid_sent_offer", seller.session, offer.Pair)
	captureRead("refuse_tampered_sent_offer", seller.session, bytes.Replace(offer.Pair, []byte("example lamp"), []byte("tampered lamp"), 1))
	captureRead("refuse_tampered_book_record", seller.session, []byte(`{"payload":"e30=","header":{}}`))

	// refuseOwnDeal cases (buyer refuses its own offer; non-propose passes).
	var ownDealCases []pg3ReceivedRefusalCase
	{
		offerInfo, rErr := buyer.session.readReceived(ctx, offer.Pair)
		require.NoError(t, rErr)
		e := buyer.session.refuseOwnDeal(ctx, offerInfo)
		k, txt, safe := pg3ErrInfo(e)
		ownDealCases = append(ownDealCases, pg3ReceivedRefusalCase{Name: "buyer_refuses_own_offer", ErrorKind: k, Error: txt, SafeError: safe})

		nonProp := &receivedInfo{kind: xdealv1.TypeStatement}
		e = buyer.session.refuseOwnDeal(ctx, nonProp)
		k, txt, safe = pg3ErrInfo(e)
		ownDealCases = append(ownDealCases, pg3ReceivedRefusalCase{Name: "non_propose_allowed", ErrorKind: k, Error: txt, SafeError: safe})
	}

	// receiveV1 full lifecycle cases.
	var recvCases []pg3ReceiveV1Case
	runRecv := func(name string, p *pg3Party, push v1Push, flags ...string) {
		cmd, buf := newPG3ReceiveCmd(t, flags...)
		rErr := p.session.receiveV1(ctx, cmd, push)
		c := pg3ReceiveV1Case{Name: name}
		if buf.Len() > 0 {
			c.OutputJCS, c.SHA256 = pg3RawJCS(t, buf.Bytes())
		}
		if rErr != nil {
			k, txt, safe := pg3ErrInfo(rErr)
			c.ErrorKind = k
			c.Error = pg3NormPath(txt, p.dir)
			c.SafeError = pg3NormPath(safe, p.dir)
		}
		recvCases = append(recvCases, c)
	}

	runRecv("refuse_empty_push", seller, v1Push{})
	runRecv("refuse_no_layer_offer", seller, v1Push{Record: noLayerOffer.Pair})

	// Seller receives buyer's offer with --item-ref, then duplicates it, then tries different --item-ref.
	runRecv("seller_receives_offer_with_item_ref", seller, v1Push{Record: offer.Pair}, "item-ref", "SKU-LAMP-01")
	runRecv("seller_receives_duplicate_offer", seller, v1Push{Record: offer.Pair})
	runRecv("refuse_different_item_ref", seller, v1Push{Record: offer.Pair}, "item-ref", "SKU-OTHER-99")

	// Seller agrees and seals a statement (seq 2).
	seller.now = seller.now.Add(time.Minute)
	sAdmit := pg3Admit(t, seller, dealID, pg3Hex32("pack-digest"), "recv:seller", []string{"paid_as_agreed", "delivered"})
	sellerAg, err := seller.session.store.Agree(ctx, seller.session.cadence, offer.Digest, dealapi.AgreeOptions{Admit: sAdmit})
	require.NoError(t, err)

	seller.now = seller.now.Add(time.Minute)
	sStmtNotMet, err := seller.session.store.Statement(ctx, dealID, dealapi.StatementIn{
		Statements: []xdealv1.StatementItem{{Row: "delivered", Value: xdealv1.ValueNotMet}},
		ReachedBy:  "email",
	})
	require.NoError(t, err)

	// Buyer (offerer, whose deal_v1.counterparty_key is still "") receives seller's seq-2
	// statement BEFORE seller's agreement -> falls through to raw ErrRefused!
	runRecv("refuse_record_before_their_agreement_offerer", buyer, v1Push{Record: sStmtNotMet.Pair})

	// Buyer refuses --item-ref on non-buyer-offer (agreement).
	runRecv("refuse_item_ref_on_agreement", buyer, v1Push{Record: sellerAg.Pair, StampProof: &sellerAg.StampProof}, "item-ref", "SKU-1")

	// Buyer receives seller's agreement + stamp proof -> kept and counted + stamp_proof kept.
	runRecv("buyer_receives_seller_agreement_and_proof", buyer, v1Push{Record: sellerAg.Pair, StampProof: &sellerAg.StampProof})

	// Buyer refuses --out on non-ruling (duplicate agreement).
	runRecv("refuse_out_on_non_ruling", buyer, v1Push{Record: sellerAg.Pair}, "out", filepath.Join(buyer.dir, "nope.json"))
	// Buyer refuses --binding on non-ruling.
	runRecv("refuse_binding_on_non_ruling", buyer, v1Push{Record: sellerAg.Pair}, "binding", filepath.Join(buyer.dir, "nope.json"))

	// Buyer agrees.
	buyer.now = buyer.now.Add(2 * time.Minute)
	bAdmit := pg3Admit(t, buyer, dealID, pg3Hex32("pack-digest"), "recv:buyer", []string{"paid_as_agreed", "delivered"})
	buyerAg, err := buyer.session.store.Agree(ctx, buyer.session.cadence, offer.Digest, dealapi.AgreeOptions{Admit: bAdmit})
	require.NoError(t, err)
	runRecv("seller_receives_buyer_agreement_and_proof", seller, v1Push{Record: buyerAg.Pair, StampProof: &buyerAg.StampProof})

	// Buyer receives seller's not_met statement -> sets out["claim"].
	runRecv("buyer_receives_seller_claim_statement", buyer, v1Push{Record: sStmtNotMet.Pair})

	// Buyer answers seller's claim -> seller receives it -> sets out["answers_claim"].
	buyer.now = buyer.now.Add(time.Minute)
	bClaimAns, err := buyer.session.store.Statement(ctx, dealID, dealapi.StatementIn{
		Dispute:    sStmtNotMet.Digest,
		Statements: []xdealv1.StatementItem{{Row: "delivered", Value: xdealv1.ValueNotMet}},
	})
	require.NoError(t, err)
	runRecv("seller_receives_claim_answer", seller, v1Push{Record: bClaimAns.Pair})

	// Buyer seals a cancel request and seller receives it -> sets out["cancel_request"],
	// then seller answers cancel request and buyer receives it -> sets out["answers_cancel_request"] & out["answer"].
	buyer.now = buyer.now.Add(time.Minute)
	bCancel, err := buyer.session.store.Statement(ctx, dealID, dealapi.StatementIn{CancelRequest: true})
	require.NoError(t, err)

	// Fresh acceptor (seller2, whose deal_v1.counterparty_key IS buyer's key and
	// counterparty_agreement is "") receives buyer's seq-2 cancel request before
	// buyer's agreement -> hits theirAgreementMissing friendly refusal!
	{
		seller2 := newPG3Party(t, "seller", "v1-receive-before-ag", true)
		s2Info, rErr := seller2.session.readReceived(ctx, offer.Pair)
		require.NoError(t, rErr)
		_, rErr = seller2.session.shelf.Receive(ctx, offer.Pair, nil)
		require.NoError(t, rErr)
		require.NoError(t, seller2.session.noteReceived(ctx, s2Info))
		runRecv("refuse_record_before_their_agreement_acceptor", seller2, v1Push{Record: bCancel.Pair})
	}

	runRecv("seller_receives_cancel_request", seller, v1Push{Record: bCancel.Pair})

	seller.now = seller.now.Add(time.Minute)
	sCancelAns, err := seller.session.store.Statement(ctx, dealID, dealapi.StatementIn{
		AnswerCancel: bCancel.Digest,
		CancelAnswer: "refused",
	})
	require.NoError(t, err)
	runRecv("buyer_receives_cancel_answer", buyer, v1Push{Record: sCancelAns.Pair})

	// Buyer seals a dispute on "delivered", seller receives it -> sets out["dispute"].
	buyer.now = buyer.now.Add(time.Minute)
	bDispute, err := buyer.session.store.Dispute(ctx, dealID, dealapi.DisputeIn{
		Row: "delivered", Forum: xdealv1.ForumAutoTwin, ReachedBy: "email",
	})
	require.NoError(t, err)
	runRecv("seller_receives_dispute", seller, v1Push{Record: bDispute.Pair})

	// Seller answers buyer's dispute -> buyer receives it -> sets out["answers_dispute"].
	seller.now = seller.now.Add(time.Minute)
	sDisputeAns, err := seller.session.store.Statement(ctx, dealID, dealapi.StatementIn{
		Dispute:    bDispute.Digest,
		Statements: []xdealv1.StatementItem{{Row: "delivered", Value: xdealv1.ValueMet}},
	})
	require.NoError(t, err)
	runRecv("buyer_receives_dispute_answer", buyer, v1Push{Record: sDisputeAns.Pair})

	// Adjudicator gathers case and seals a ruling; buyer receives the ruling with --out -> writes naming statement!
	buyer.tick(24 * time.Hour)
	seller.tick(24 * time.Hour)
	bAns := pg3WriteFullAnswer(t, buyer, dealID, adj.pubHex(), "recv-b-ans", "b-ans.json")
	sAns := pg3WriteFullAnswer(t, seller, dealID, adj.pubHex(), "recv-s-ans", "s-ans.json")
	gCase, err := adj.session.gatherAnswered(bDispute.Pair, nil, []string{bAns, sAns}, dealID, adj.pubHex())
	require.NoError(t, err)
	adj.now = seller.now.Add(10 * time.Minute)
	rBody := gCase.RulingOf(xdealv1.ValueNotMet, xdealv1.Some(xdealv1.RoleSeller), nil, true, xdealv1.ForumAutoTwin)
	sealedRuling, err := xdealv1.SealRuling(ctx, adj.session.shelf, gCase.Case, rBody, adj.now)
	require.NoError(t, err)

	namingPath := filepath.Join(buyer.dir, "naming.json")
	{
		cmd, buf := newPG3ReceiveCmd(t, "out", namingPath)
		rErr := buyer.session.receiveV1(ctx, cmd, v1Push{Record: sealedRuling.Pair})
		require.NoError(t, rErr)
		outJCS, _ := pg3RawJCS(t, buf.Bytes())
		// Normalize temp path in output JSON before pinning and hashing.
		normOut := pg3NormPath(outJCS, buyer.dir)
		namingBytes, rErr := os.ReadFile(namingPath)
		require.NoError(t, rErr)
		require.True(t, bytes.HasSuffix(namingBytes, []byte("\n")))
		_, namingSum := pg3RawJCS(t, namingBytes)
		recvCases = append(recvCases, pg3ReceiveV1Case{
			Name:      "buyer_receives_ruling_and_writes_naming_statement",
			OutputJCS: normOut,
			SHA256:    digestBytesHex([]byte(normOut)),
			OutFile:   namingSum,
		})
	}
	// Re-running with --out to the same file holding identical bytes is idempotent.
	{
		cmd, buf := newPG3ReceiveCmd(t, "out", namingPath)
		rErr := buyer.session.receiveV1(ctx, cmd, v1Push{Record: sealedRuling.Pair})
		require.NoError(t, rErr)
		outJCS, _ := pg3RawJCS(t, buf.Bytes())
		recvCases = append(recvCases, pg3ReceiveV1Case{
			Name:      "buyer_receives_ruling_idempotent_same_out_file",
			OutputJCS: pg3NormPath(outJCS, buyer.dir),
		})
	}
	// Re-running with --out to an existing file holding DIFFERENT bytes must refuse and leave the file untouched.
	{
		const sentinel = "{\"existing\":\"sentinel\"}\n"
		diffPath := filepath.Join(buyer.dir, "existing-different.json")
		require.NoError(t, os.WriteFile(diffPath, []byte(sentinel), 0o600))
		cmd, _ := newPG3ReceiveCmd(t, "out", diffPath)
		rErr := buyer.session.receiveV1(ctx, cmd, v1Push{Record: sealedRuling.Pair})
		require.ErrorIs(t, rErr, os.ErrExist)
		afterBytes, rdErr := os.ReadFile(diffPath)
		require.NoError(t, rdErr)
		require.Equal(t, sentinel, string(afterBytes), "existing file with different bytes must not be overwritten")
		k, txt, safe := pg3ErrInfo(rErr)
		_, sentinelSum := pg3RawJCS(t, afterBytes)
		recvCases = append(recvCases, pg3ReceiveV1Case{
			Name:      "refuse_overwrite_different_naming_file",
			OutFile:   sentinelSum,
			ErrorKind: k,
			Error:     pg3NormPath(txt, buyer.dir),
			SafeError: pg3NormPath(safe, buyer.dir),
		})
	}

	// Adjudicator seals a challenge_decision with outcome "replaced" in the case book (seq 2);
	// buyer receives it via receiveV1 -> emits say.replacement_not_applied narration (deal_v1_receive.go:459).
	{
		caseBook, cbErr := adj.session.shelf.Open(ctx, gCase.LogID)
		require.NoError(t, cbErr)
		adj.now = adj.now.Add(5 * time.Minute)
		rulingRef := xdealv1.RefTo(sealedRuling.Digest)
		challengeRef := xdealv1.RefTo(pg3Hex32("challenge-rec"))
		replRef := xdealv1.RefTo(pg3Hex32("replacement-ruling"))
		cdRec := xdealv1.Record{
			Block: xdealv1.Block{
				Profile:          xdealv1.Profile,
				Canonicalization: xdealv1.Canonicalization,
				DealID:           dealID,
				RecordType:       xdealv1.TypeChallengeDecision,
				At:               adj.now.UTC().Format(time.RFC3339),
				Seq:              2,
				Prev:             &rulingRef,
			},
			Body: &xdealv1.ChallengeDecisionBody{
				Ruling:      rulingRef,
				Challenge:   challengeRef,
				Outcome:     xdealv1.OutcomeReplaced,
				Replacement: &replRef,
			},
		}
		require.NoError(t, xdealv1.Check(cdRec))
		cdEntry, eErr := xdealv1.BookEntry(cdRec, sealedRuling.RecordID)
		require.NoError(t, eErr)
		cdStoredRec, aErr := caseBook.Append(ctx, cdEntry)
		require.NoError(t, aErr)
		cdStored, sErr := caseBook.Sealed(ctx, cdStoredRec.RecordID)
		require.NoError(t, sErr)
		cdPayload, _, encErr := xdealv1.Encode(cdRec)
		require.NoError(t, encErr)
		cdPair, pErr := xdealv1.BookPair(cdStored, cdPayload)
		require.NoError(t, pErr)

		runRecv("buyer_receives_replaced_challenge_decision_speaks_notice", buyer, v1Push{Record: cdPair})
	}

	// Verify readReceived on a sent decline verified against held offer.
	offer2, err := buyer.session.store.Offer(ctx, pg3BuyerOfferBody(seller.pubHex(), nil), "recv-offer-2")
	require.NoError(t, err)
	sInfo2, err := seller.session.readReceived(ctx, offer2.Pair)
	require.NoError(t, err)
	_, err = seller.session.shelf.Receive(ctx, offer2.Pair, nil)
	require.NoError(t, err)
	require.NoError(t, seller.session.noteReceived(ctx, sInfo2))
	decline, err := seller.session.store.DeclineOffer(ctx, offer2.Digest, "other", "decline-2")
	require.NoError(t, err)
	captureRead("valid_decline_verified_against_held_offer", buyer.session, decline.Pair)

	// 9. conflictWords cases (clean record -> "", plus second agreement conflict).
	var conflictCases []pg3ConflictWordsCase
	{
		// Clean existing record -> "".
		agInfo, err := buyer.session.readReceived(ctx, sellerAg.Pair)
		require.NoError(t, err)
		w, err := buyer.session.conflictWords(ctx, agInfo, &evidencebook.RecordOutcome{Stored: true, Counted: true})
		require.NoError(t, err)
		conflictCases = append(conflictCases, pg3ConflictWordsCase{Name: "clean_agreement_empty", Words: w})

		// Nil info -> "".
		w, err = buyer.session.conflictWords(ctx, nil, &evidencebook.RecordOutcome{Stored: true})
		require.NoError(t, err)
		conflictCases = append(conflictCases, pg3ConflictWordsCase{Name: "nil_info_empty", Words: w})

		// Non-stored/non-duplicate outcome -> "".
		w, err = buyer.session.conflictWords(ctx, agInfo, &evidencebook.RecordOutcome{Deleted: true})
		require.NoError(t, err)
		conflictCases = append(conflictCases, pg3ConflictWordsCase{Name: "deleted_outcome_empty", Words: w})

		// Second agreement from the same seller key on a separate book -> secondAgreementKept
		// AND re-checking the first agreement mentions the second agreement!
		sellerTwin := newPG3Party(t, "seller", "v1-receive-second-ag", true)
		twinOfferInfo, err := sellerTwin.session.readReceived(ctx, offer.Pair)
		require.NoError(t, err)
		_, err = sellerTwin.session.shelf.Receive(ctx, offer.Pair, nil)
		require.NoError(t, err)
		require.NoError(t, sellerTwin.session.noteReceived(ctx, twinOfferInfo))
		sellerTwin.now = sellerTwin.now.Add(3 * time.Minute)
		twinAdmit := pg3Admit(t, sellerTwin, dealID, pg3Hex32("pack-digest"), "recv:seller-twin", []string{"paid_as_agreed", "delivered"})
		twinAg, err := sellerTwin.session.store.Agree(ctx, sellerTwin.session.cadence, offer.Digest, dealapi.AgreeOptions{Admit: twinAdmit})
		require.NoError(t, err)
		// Deliver the second agreement to buyer's shelf.
		_, err = buyer.session.shelf.Receive(ctx, twinAg.Pair, &twinAg.StampProof)
		require.NoError(t, err)
		twinAgInfo, err := buyer.session.readReceived(ctx, twinAg.Pair)
		require.NoError(t, err)
		w, err = buyer.session.conflictWords(ctx, twinAgInfo, &evidencebook.RecordOutcome{Stored: true, Counted: true})
		require.NoError(t, err)
		conflictCases = append(conflictCases, pg3ConflictWordsCase{Name: "second_agreement_not_counted", Words: w})

		w, err = buyer.session.conflictWords(ctx, agInfo, &evidencebook.RecordOutcome{Duplicate: true})
		require.NoError(t, err)
		conflictCases = append(conflictCases, pg3ConflictWordsCase{Name: "first_agreement_notes_second_exists", Words: w})

		// Same-book fork (two different records at seq 2 of seller's book, plus seq 3 after the fork) ->
		// exercises conflictingRecordKept (deal_v1_receive.go:627) and afterConflictKept (deal_v1_receive.go:630).
		hFork := pg3MakeAgreedDeal(t, "v1-receive-same-book-fork", false)
		forkTime := hFork.seller.now.Add(5 * time.Minute)
		hFork.seller.close()
		altDir := t.TempDir()
		pg3CopyDir(t, hFork.seller.dir, altDir)

		sellerA := pg3OpenPartyAt(t, "seller", "fork-a", hFork.seller.dir, forkTime)
		sellerB := pg3OpenPartyAt(t, "seller", "fork-b", altDir, forkTime)

		honest, fErr := sellerA.session.store.Statement(ctx, hFork.dealID, dealapi.StatementIn{
			Statements: []xdealv1.StatementItem{{Row: "paid_as_agreed", Value: xdealv1.ValueMet}},
		})
		require.NoError(t, fErr)
		sellerA.now = sellerA.now.Add(time.Minute)
		later, fErr := sellerA.session.store.Statement(ctx, hFork.dealID, dealapi.StatementIn{
			Statements: []xdealv1.StatementItem{{Row: "paid_as_agreed", Value: "cannot_tell"}},
		})
		require.NoError(t, fErr)
		conflict, fErr := sellerB.session.store.Statement(ctx, hFork.dealID, dealapi.StatementIn{
			Statements: []xdealv1.StatementItem{{Row: "delivered", Value: xdealv1.ValueNotMet}},
			ReachedBy:  "email",
		})
		require.NoError(t, fErr)

		// Deliver conflict (seq 2 counted), then honest (seq 2 -> conflictingRecordKept),
		// then later (seq 3 -> afterConflictKept with fork_at=2).
		runRecv("fork_first_seq2_counted", hFork.buyer, v1Push{Record: conflict.Pair})
		runRecv("fork_second_seq2_conflicting_record_kept", hFork.buyer, v1Push{Record: honest.Pair})
		runRecv("fork_seq3_after_conflict_kept", hFork.buyer, v1Push{Record: later.Pair})

		honestInfo, fErr := hFork.buyer.session.readReceived(ctx, honest.Pair)
		require.NoError(t, fErr)
		w, fErr = hFork.buyer.session.conflictWords(ctx, honestInfo, &evidencebook.RecordOutcome{Stored: true, AskForBook: true})
		require.NoError(t, fErr)
		conflictCases = append(conflictCases, pg3ConflictWordsCase{Name: "same_book_fork_at_seq_2", Words: w})

		laterInfo, fErr := hFork.buyer.session.readReceived(ctx, later.Pair)
		require.NoError(t, fErr)
		w, fErr = hFork.buyer.session.conflictWords(ctx, laterInfo, &evidencebook.RecordOutcome{Stored: true, AskForBook: true})
		require.NoError(t, fErr)
		conflictCases = append(conflictCases, pg3ConflictWordsCase{Name: "same_book_after_fork_at_seq_3", Words: w})
	}

	// 10. receiveCopy cases (invalid bundle, non-xdealv1 bundle, valid copy into existing seller,
	// fresh agreed seller verifying noteReceived records CounterpartyLogID/CounterpartyAgreement,
	// and unagreed seller refusing the carried ruling -> refusedRuling ErrConflict).
	var copyCases []pg3ReceiveV1Case
	runCopy := func(name string, p *pg3Party, raw []byte, recordDealState bool) {
		cmd, buf := newPG3ReceiveCmd(t)
		cErr := p.session.receiveCopy(ctx, cmd, raw)
		c := pg3ReceiveV1Case{Name: name}
		if buf.Len() > 0 {
			c.OutputJCS, c.SHA256 = pg3RawJCS(t, buf.Bytes())
		}
		if cErr != nil {
			c.ErrorKind, c.Error, c.SafeError = pg3ErrInfo(cErr)
		}
		if recordDealState {
			dAfter, dErr := p.session.v1DealOf(ctx, dealID)
			require.NoError(t, dErr)
			require.NotNil(t, dAfter)
			c.CounterpartyLogID = dAfter.CounterpartyLogID
			c.CounterpartyAgreement = dAfter.CounterpartyAgreement
		}
		copyCases = append(copyCases, c)
	}

	runCopy("refuse_invalid_bundle", seller, []byte(`{"not":"a bundle"}`), false)

	// Valid withheld bundle (not a counterparty copy -> missing x-deal-v1 extension).
	bd, err := buyer.session.v1DealOf(ctx, dealID)
	require.NoError(t, err)
	bBook, err := buyer.session.shelf.Open(ctx, bd.OwnLogID)
	require.NoError(t, err)
	bCP, err := bBook.Checkpoint(ctx)
	require.NoError(t, err)
	withheldBundle, err := buyer.session.v1WithheldBundle(ctx, buyer.session.p, bd.OwnLogID, dealprofile.Checkpoint{LogID: bd.OwnLogID, Root: bCP.Root})
	require.NoError(t, err)
	runCopy("refuse_non_xdealv1_bundle", seller, withheldBundle, false)

	// Valid counterparty copy from buyer -> seller receives agreement + relied-on records + ruling!
	cpCopy := pg3CounterpartyCopy(t, buyer, dealID, "recv-copy-1")
	runCopy("seller_receives_buyer_counterparty_copy", seller, cpCopy, true)

	// Fresh seller that has agreed to the offer (so OwnAgreementID != "" and CounterpartyAgreement == ""):
	// receiveCopy must call s.noteReceived on buyer's agreement so CounterpartyLogID & CounterpartyAgreement are populated!
	{
		sellerFresh := newPG3Party(t, "seller", "v1-receive-copy-fresh-agreed", true)
		sfInfo, rErr := sellerFresh.session.readReceived(ctx, offer.Pair)
		require.NoError(t, rErr)
		_, rErr = sellerFresh.session.shelf.Receive(ctx, offer.Pair, nil)
		require.NoError(t, rErr)
		require.NoError(t, sellerFresh.session.noteReceived(ctx, sfInfo))
		sellerFresh.now = sellerFresh.now.Add(time.Minute)
		sfAdmit := pg3Admit(t, sellerFresh, dealID, pg3Hex32("pack-digest"), "recv:seller-fresh", []string{"paid_as_agreed", "delivered"})
		_, rErr = sellerFresh.session.store.Agree(ctx, sellerFresh.session.cadence, offer.Digest, dealapi.AgreeOptions{Admit: sfAdmit})
		require.NoError(t, rErr)
		dBefore, dErr := sellerFresh.session.v1DealOf(ctx, dealID)
		require.NoError(t, dErr)
		require.Empty(t, dBefore.CounterpartyAgreement)
		runCopy("seller_fresh_agreed_receives_copy_notes_counterparty", sellerFresh, cpCopy, true)
	}

	// Fresh seller that holds ONLY the offer (has NOT agreed yet -> ReceiveProfile refuses the ruling):
	// receiveCopy must set refusedRuling = true and return ErrConflict (deal_v1_receive.go:713, 738-744).
	{
		sellerNoAg := newPG3Party(t, "seller", "v1-receive-copy-refused-ruling", true)
		snaInfo, rErr := sellerNoAg.session.readReceived(ctx, offer.Pair)
		require.NoError(t, rErr)
		_, rErr = sellerNoAg.session.shelf.Receive(ctx, offer.Pair, nil)
		require.NoError(t, rErr)
		require.NoError(t, sellerNoAg.session.noteReceived(ctx, snaInfo))
		runCopy("seller_without_own_agreement_refuses_ruling_in_copy", sellerNoAg, cpCopy, true)
	}

	// 11. dealReceiveCommand end-to-end via isolated XDG_CONFIG_HOME profiles
	// (non-JSON refusal, copy flag refusals, bare offer with --item-ref, push {record, stamp_proof}, counterparty copy).
	var cliCases []pg3ReceiveV1Case
	{
		cliDir := t.TempDir()
		notJSONPath := filepath.Join(cliDir, "not-json.txt")
		require.NoError(t, os.WriteFile(notJSONPath, []byte("not json"), 0o600))
		cpCopyPath := filepath.Join(cliDir, "cp-copy.json")
		require.NoError(t, os.WriteFile(cpCopyPath, cpCopy, 0o600))
		bareOfferPath := filepath.Join(cliDir, "bare-offer.json")
		require.NoError(t, os.WriteFile(bareOfferPath, offer.Pair, 0o600))
		pushAgBytes, mErr := json.Marshal(v1Push{Record: sellerAg.Pair, StampProof: &sellerAg.StampProof})
		require.NoError(t, mErr)
		pushAgPath := filepath.Join(cliDir, "push-seller-ag.json")
		require.NoError(t, os.WriteFile(pushAgPath, pushAgBytes, 0o600))

		runRecvCLI := func(name string, wantErr bool, p *pg3Party, args ...string) {
			stdout, _, cErr := pg3RunCLI(t, p, append([]string{"receive"}, args...)...)
			if wantErr {
				require.Error(t, cErr, name)
			} else {
				require.NoError(t, cErr, name)
			}
			c := pg3ReceiveV1Case{Name: name}
			if stdout != "" {
				jcs, _ := pg3RawJCS(t, []byte(stdout))
				jcs = pg3NormPath(pg3NormPath(jcs, p.dir), cliDir)
				c.OutputJCS = jcs
				c.SHA256 = digestBytesHex([]byte(jcs))
			}
			if cErr != nil {
				k, txt, safe := pg3ErrInfo(cErr)
				c.ErrorKind = k
				c.Error = pg3NormPath(pg3NormPath(txt, p.dir), cliDir)
				c.SafeError = pg3NormPath(pg3NormPath(safe, p.dir), cliDir)
			}
			cliCases = append(cliCases, c)
		}

		sellerCLI := newPG3Party(t, "seller", "v1-receive-cli-seller", true)
		runRecvCLI("cli_refuse_non_json_file", true, sellerCLI, notJSONPath)
		runRecvCLI("cli_refuse_copy_with_out_flag", true, sellerCLI, cpCopyPath, "--out", filepath.Join(cliDir, "x.json"))
		runRecvCLI("cli_refuse_copy_with_binding_flag", true, sellerCLI, cpCopyPath, "--binding", filepath.Join(cliDir, "b.json"))
		runRecvCLI("cli_refuse_copy_with_item_ref_flag", true, sellerCLI, cpCopyPath, "--item-ref", "SKU-1")
		runRecvCLI("cli_seller_receives_bare_offer_with_item_ref", false, sellerCLI, bareOfferPath, "--item-ref", "SKU-CLI-01")

		// Buyer CLI receives push {record, stamp_proof} for seller's agreement.
		// Reuse instanceLabel "v1-receive" so the deterministic offer has the exact same DealID/Digest.
		buyerCLI := newPG3Party(t, "buyer", "v1-receive", true)
		cliOffer, oErr := buyerCLI.session.store.Offer(ctx, offerBody, "recv-offer-1")
		require.NoError(t, oErr)
		require.NoError(t, buyerCLI.session.store.MarkWritten(ctx, cliOffer))
		require.Equal(t, dealID, cliOffer.DealID)
		runRecvCLI("cli_buyer_receives_push_agreement_and_proof", false, buyerCLI, pushAgPath)

		// Seller CLI receives counterparty copy bundle (already holds ruling, appends nothing to own book).
		runRecvCLI("cli_seller_receives_counterparty_copy", false, seller, cpCopyPath)
	}

	suite := pg3V1ReceiveSuite{
		Target:          "deal/go/internal/deal/deal_v1_receive.go",
		ShownNames:      shownCases,
		ReceivedRefusal: refusalCases,
		Replaces:        replacesCases,
		RecordWords:     recordWordsCases,
		ProofWords:      proofWordsCases,
		MapValues:       mvJCS,
		ReceivedStmt:    receivedStmtCases,
		BuyersOffer:     buyersOfferCases,
		ReadReceived:    readRecvCases,
		RefuseOwnDeal:   ownDealCases,
		ReceiveV1Cases:  recvCases,
		ConflictCases:   conflictCases,
		ReceiveCopy:     copyCases,
		CLICases:        cliCases,
	}
	pg3Compare(t, "v1_receive.json", pg3Marshal(t, suite))
}
