// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// BeforeSeal is the caller's own check of a deal-book record, run on the
// finished record after the call's own checks of it (for an act: the
// first-act gate and its authorization, which auth then holds; nil for a
// record that is no act), before the profile's record checks and before
// anything is stored. An error refuses the record and is returned as it is.
// It runs only for a record about to be sealed, never for one an earlier
// call already sealed.
type BeforeSeal func(rec xdealv1.Record, auth *xdealv1.ActAuthorization) error

// Acted is a deal-book record a call sealed, or found already sealed by an
// earlier call with the same input (Again; nothing new is sealed then). Gate
// is the first-act gate's answer when it ran (a perform sealed now), and
// Authorization a perform's authorization (sealed now or found); both are
// nil for a record that rests on no check (a statement, a dispute, a payee
// leg).
type Acted struct {
	Sealed
	Again         bool
	Gate          *xdealv1.ActGate
	Authorization *xdealv1.ActAuthorization
	// AmountNotChecked says a refund's amount was not held to its cancel
	// check (RefundFeeNotChecked); a caller shows it.
	AmountNotChecked bool
	// CashRecorded, when set, says nothing was sealed: the call is cash the
	// book already records, and Sealed is the latest of those legs.
	CashRecorded *CashRecorded
	// RefundAfter is set when the call repeated a refund the book records:
	// the value [SettleIn.SecondRefundAfter] names once the person says it is
	// another refund.
	RefundAfter string
}

// CashRecorded is the cash legs a call is the same money as: how many stand,
// when the latest of them was recorded, and the payload digest
// [SettleIn.SecondAfter] names once the person says this is another payment.
type CashRecorded struct {
	Count      int
	ObservedAt string
	Digest     string
}

// actDeal is what a call on an agreed deal reads first: the deal, the
// holder's book (its agreement first) and the offer's body.
type actDeal struct {
	d     *Deal
	book  []xdealv1.Record
	offer *xdealv1.ProposeBody
}

// agreedDeal reads a deal the holder has agreed, repairing an agreement a
// stopped run appended but did not record.
func (s *Store) agreedDeal(ctx context.Context, dealID string) (*Deal, []xdealv1.Record, error) {
	d, err := s.Deal(ctx, dealID)
	if err != nil {
		return nil, nil, err
	}
	if d == nil {
		return nil, nil, inputError("deal " + dealID + " is not an x-deal-v1 deal this profile holds")
	}
	if d.OwnLogID != "" {
		if err := s.repairIfStopped(ctx, d); err != nil {
			return nil, nil, err
		}
	}
	if d.OwnAgreementID == "" {
		return nil, nil, coded(CodeNoAgreement, "", "deal "+dealID+" has no agreement of yours yet: Store.Agree opens your deal book", dealID)
	}
	book, err := s.OwnBook(ctx, d)
	if err != nil {
		return nil, nil, err
	}
	return d, book, nil
}

func (s *Store) loadActDeal(ctx context.Context, dealID string) (*actDeal, error) {
	d, book, err := s.agreedDeal(ctx, dealID)
	if err != nil {
		return nil, err
	}
	held, err := s.HeldOffer(ctx, d.OfferDigest)
	if err != nil {
		return nil, err
	}
	if held == nil {
		return nil, inputError("this profile no longer holds the offer of deal " + dealID)
	}
	prop, ok := proposeOf(held.Record)
	if !ok {
		return nil, conflictf("the offer of deal %s is not an offer", dealID)
	}
	return &actDeal{d: d, book: book, offer: prop}, nil
}

func (a *actDeal) row(id string) (*xdealv1.Row, error) {
	for i := range a.offer.TermsRows.Rows {
		if a.offer.TermsRows.Rows[i].ID == id {
			return &a.offer.TermsRows.Rows[i], nil
		}
	}
	return nil, inputError("deal " + a.d.DealID + " has no row " + id + ": the rows are the ones its offer names")
}

// checkStatements holds statements to the offer's rows (PROFILE §3.3): the
// value is met, not_met or cannot_tell, a remedy is one the row allows, and
// a row is stated once in a record.
func (a *actDeal) checkStatements(items []xdealv1.StatementItem) ([]xdealv1.StatementItem, error) {
	out := []xdealv1.StatementItem{}
	seen := map[string]bool{}
	for _, it := range items {
		name := it.Row + "=" + it.Value
		if it.Remedy != "" {
			name += ":" + it.Remedy
		}
		switch it.Value {
		case "met", "not_met", "cannot_tell":
		default:
			return nil, fieldError("statement", " "+name+": the value is met, not_met or cannot_tell")
		}
		r, err := a.row(it.Row)
		if err != nil {
			return nil, err
		}
		if it.Remedy != "" && !slices.ContainsFunc(r.Remedies, func(rr xdealv1.RowRemedy) bool { return rr.ID == it.Remedy }) {
			return nil, fieldError("statement", " "+name+": row "+it.Row+" allows no remedy "+it.Remedy)
		}
		if seen[it.Row] {
			return nil, fieldError("statement", " names row "+it.Row+" twice: one statement per row in a record")
		}
		seen[it.Row] = true
		out = append(out, xdealv1.StatementItem{Row: it.Row, Value: it.Value, Remedy: it.Remedy})
	}
	return out, nil
}

// checkMarks holds marks to the offer's named records: a record marks only
// a name the holder's own party writes (the named record's side).
func (a *actDeal) checkMarks(marks []string) ([]string, error) {
	var out []string
	for _, m := range marks {
		n, ok := a.offer.TermsRows.Named[m]
		if !ok {
			return nil, fieldError("mark", " "+m+": the offer of deal "+a.d.DealID+" names no record "+m)
		}
		if n.Side != a.d.Role {
			return nil, fieldError("mark", " "+m+": the offer says the "+n.Side+" writes it, and you are the "+a.d.Role)
		}
		if slices.Contains(out, m) {
			return nil, fieldError("mark", " names "+m+" twice")
		}
		out = append(out, m)
	}
	return out, nil
}

// remedyFor is the remedy_for member of an act that is a remedy for row, nil
// for none.
func (a *actDeal) remedyFor(row string) (*xdealv1.RemedyFor, error) {
	if row == "" {
		return nil, nil
	}
	if _, err := a.row(row); err != nil {
		return nil, err
	}
	return &xdealv1.RemedyFor{Row: row}, nil
}

// sealedLike finds the record of the holder's book an earlier call with the
// same input already sealed: one of the same type whose body and marks are
// the call's, byte for byte. Its place (seq) is 0 when there is none. With
// restated, a match counts only when no later record of the book states any
// of the same rows: a row reads the side's latest statement, so repeating an
// older one after another is a new statement. A perform needs no such rule:
// its check's approval authorizes one act only.
func sealedLike(book []xdealv1.Record, recordType string, body xdealv1.Body, marks []string, restated []xdealv1.StatementItem) (int, error) {
	want, err := json.Marshal(body)
	if err != nil {
		return 0, err
	}
	for i, r := range book {
		if r.Block.RecordType != recordType || !slices.Equal(r.Block.Marks, marks) || statedAfter(book, i, restated) {
			continue
		}
		got, err := json.Marshal(r.Body)
		if err != nil {
			return 0, err
		}
		if bytes.Equal(got, want) {
			return i + 1, nil
		}
	}
	return 0, nil
}

// statedAfter says a record of the book after place i states any of the rows.
func statedAfter(book []xdealv1.Record, i int, items []xdealv1.StatementItem) bool {
	rows := map[string]bool{}
	for _, it := range items {
		rows[it.Row] = true
	}
	if len(rows) == 0 {
		return false
	}
	for _, r := range book[i+1:] {
		for _, it := range statementsOf(r) {
			if rows[it.Row] {
				return true
			}
		}
	}
	return false
}

// statementsOf are the statements a record of the holder's book carries.
func statementsOf(r xdealv1.Record) []xdealv1.StatementItem {
	switch b := r.Body.(type) {
	case *xdealv1.StatementBody:
		return b.Statements
	case xdealv1.StatementBody:
		return b.Statements
	case *xdealv1.PerformBody:
		return b.Statements
	case xdealv1.PerformBody:
		return b.Statements
	case *xdealv1.SettleBody:
		return b.Statements
	case xdealv1.SettleBody:
		return b.Statements
	}
	return nil
}

// acts are the holder's own acts of a deal, in book order: its perform and
// settle records.
func acts(book []xdealv1.Record) []xdealv1.Record {
	var out []xdealv1.Record
	for _, r := range book {
		if r.Block.RecordType == xdealv1.TypePerform || r.Block.RecordType == xdealv1.TypeSettle {
			out = append(out, r)
		}
	}
	return out
}

// NotAuthorizedError is an act that x-deal-v1's authorization (PROFILE §8,
// with x-deal-v0's rule 5 on a settled amount) refuses over the deal's
// journal. It is an [InputError] too, so a caller that only tells input
// errors apart needs nothing more.
type NotAuthorizedError struct{ Err error }

func (e *NotAuthorizedError) Error() string { return "the act is not authorized: " + e.Err.Error() }

// Unwrap gives the refusal as an InputError, and the authorization's own
// error.
func (e *NotAuthorizedError) Unwrap() []error {
	return []error{&InputError{Reason: e.Error()}, e.Err}
}

// Authorize runs x-deal-v1's authorization over the deal's journal
// (DealJournal) and its acts, act last, and returns act's: the check,
// verdict and approval it rests on and the digests the person signs. earlier
// are the holder's acts before it, in book order; settlement is the act's
// settlement member, which rule 5 holds to the checked amount (nil for
// none). A record a stopped run stored in the deal's step list and did not
// append is appended first. A refusal is a [NotAuthorizedError]; when the
// journal lacks a record the authorization may rest on, it wraps a
// [xdealv1.CouldNotCheckError] (DealJournalView).
func (s *Store) Authorize(ctx context.Context, dealID string, earlier []xdealv1.Record, act xdealv1.Record, settlement json.RawMessage) (*xdealv1.ActAuthorization, error) {
	// A record a stopped run stored and did not append (a details change,
	// say) is appended first, so the authorization reads it.
	if _, err := s.Steps(ctx, dealID); err != nil {
		return nil, err
	}
	view, err := s.DealJournalView(ctx, dealID)
	if err != nil {
		return nil, err
	}
	ins := make([]xdealv1.ActIn, 0, len(earlier)+1)
	for _, r := range earlier {
		ins = append(ins, xdealv1.ActIn{Record: r})
	}
	lessFee, err := s.lessFee(ctx, dealID, act)
	if err != nil {
		return nil, err
	}
	ins = append(ins, xdealv1.ActIn{Record: act, Settlement: settlement, LessFee: lessFee})
	auths, err := xdealv1.CheckActsGaps(view.Records, view.Gaps, ins)
	if err != nil {
		return nil, &NotAuthorizedError{Err: err}
	}
	for i := range auths {
		if auths[i].Act.Block.Seq == act.Block.Seq {
			return &auths[i], nil
		}
	}
	return nil, nil
}

// ErrAnsweredNo is wrapped by the refusal of a payment or a perform whose
// check the person answered no after the yes it rests on.
var ErrAnsweredNo = errors.New("the person took back a yes this check rests on, so it no longer authorizes anything: do not pay or act on it. Only if they ask to go ahead, run deal check again and ask them; only a yes to the new check counts")

// refuseAnsweredNo refuses to start the act auth authorizes when a later
// answer to the same check does not proceed (actionstate#2969). The
// authorization itself reads the check's first answer (PROFILE §8), so a
// later no is read here, before anything is sent. It is not asked of a record
// of what already happened.
func (s *Store) refuseAnsweredNo(ctx context.Context, dealID string, auth *xdealv1.ActAuthorization) error {
	if auth == nil {
		return nil
	}
	journal, err := s.DealJournal(ctx, dealID)
	if err != nil {
		return err
	}
	check, err := xdealv1.Digest(auth.Check)
	if err != nil {
		return err
	}
	own, err := xdealv1.Digest(auth.Verdict)
	if err != nil {
		return err
	}
	// Nothing rests on a check answered no, nor on a check made while a yes,
	// since taken back, was in force (it may rest on the terms that yes
	// adopted).
	after, allowed, refused := false, map[string]bool{}, map[string]bool{}
	for _, r := range journal {
		d, err := xdealv1.Digest(r)
		if err != nil {
			return err
		}
		if d == check {
			after = true
		}
		if r.Block.RecordType != xdealv1.TypeApproval {
			continue
		}
		proceed, limits, err := xdealv1.ApprovalAnswer(r)
		if err != nil {
			return err
		}
		if limits {
			continue // a limits confirmation answers a note, never a check
		}
		for _, ref := range r.Block.Refs {
			switch {
			case ref.Rel != "approves":
			case proceed:
				// Any yes on record counts, applied or not: refusing costs a
				// new question, and passing could move money.
				allowed[ref.Digest] = true
			case ref.Digest == own:
				return &NotAuthorizedError{Err: ErrAnsweredNo}
			case !refused[ref.Digest]:
				// Only the first no takes the yes back.
				refused[ref.Digest] = true
				if after && allowed[ref.Digest] {
					return &NotAuthorizedError{Err: ErrAnsweredNo}
				}
			}
		}
	}
	return nil
}

// gate runs the first-act gate on a candidate act (u610, u611): the holder's
// first act waits until the counterparty's stamp proof covers its
// agreement. The counterparty's published evidence commitment is not held
// here, so its shelf log is "" and the gate skips that comparison.
func (s *Store) gate(ctx context.Context, d *Deal, book []xdealv1.Record, act xdealv1.Record) (xdealv1.ActGate, error) {
	if s.cfg.ReceiveProfile == nil {
		return xdealv1.ActGate{}, errors.New("deal: an act needs Config.ReceiveProfile, the shelf's x-deal-v1 receive profile, for its first-act gate")
	}
	act.Block.DealID = d.DealID
	in := xdealv1.ActGateInput{Own: book, Act: act, CounterpartAgreement: d.CounterpartyAgreement}
	if IsForPayment(ctx) {
		var err error
		if in.LeaveOut, err = s.certainlyOthers(ctx, d.DealID); err != nil {
			return xdealv1.ActGate{}, err
		}
	}
	return s.cfg.ReceiveProfile.GateAct(ctx, in)
}

// errBookMoved refuses a record whose place another write took after the
// call read the book: everything the call decided from the book (whether the
// same record is already sealed, whether a leg is already refunded or
// superseded, an approval already used) is decided again by the same call
// made again.
func errBookMoved() error {
	return codedConflict(CodeRecordRetry, "the deal book kept changing, so this record was not written; make the same call again")
}

// sealAct seals an act through the deal-book writer: the first-act gate,
// the authorization over the earlier acts and the caller's check run on the
// finished record, at the place after the book the call read.
func (s *Store) sealAct(ctx context.Context, a *actDeal, in BookRecord, settlement json.RawMessage, before BeforeSeal) (Acted, error) {
	earlier := acts(a.book)
	var out Acted
	in.Validate = func(rec xdealv1.Record) error {
		if rec.Block.Seq != int64(len(a.book))+1 {
			return errBookMoved()
		}
		g, err := s.gate(ctx, a.d, a.book, rec)
		if err != nil {
			return err
		}
		if g.Gated && !g.Allowed {
			return inputError(g.Refusal(a.d.DealID))
		}
		auth, err := s.Authorize(ctx, a.d.DealID, earlier, rec, settlement)
		if err != nil {
			return err
		}
		if before != nil {
			if err := before(rec, auth); err != nil {
				return err
			}
		}
		out.Gate, out.Authorization = &g, auth
		return nil
	}
	sealed, err := s.SealInBook(ctx, a.d.DealID, in)
	if err != nil {
		return Acted{}, err
	}
	out.Sealed = sealed
	return out, nil
}

// sealRecord seals a deal-book record that rests on no check at the place
// after the book the call read (book), its size: the caller's check runs on
// the finished record.
func (s *Store) sealRecord(ctx context.Context, dealID string, book []xdealv1.Record, in BookRecord, before BeforeSeal) (Acted, error) {
	validate := in.Validate
	in.Validate = func(rec xdealv1.Record) error {
		if rec.Block.Seq != int64(len(book))+1 {
			return errBookMoved()
		}
		if validate != nil {
			if err := validate(rec); err != nil {
				return err
			}
		}
		if before != nil {
			return before(rec, nil)
		}
		return nil
	}
	sealed, err := s.SealInBook(ctx, dealID, in)
	if err != nil {
		return Acted{}, err
	}
	return Acted{Sealed: sealed}, nil
}

// sealedAt is the record at place seq of the holder's book as an earlier
// call sealed it: its record id, digest and the pair that travels.
func (s *Store) sealedAt(ctx context.Context, d *Deal, seq int, rec xdealv1.Record) (Sealed, error) {
	book, err := s.cfg.Shelf.Open(ctx, d.OwnLogID)
	if err != nil {
		return Sealed{}, err
	}
	rows, err := book.Query(ctx, evidencebook.Filter{FromSeq: uint64(seq), ToSeq: uint64(seq)})
	if err != nil {
		return Sealed{}, err
	}
	if len(rows) != 1 || len(rows[0].Header.PayloadCommitments) != 1 {
		return Sealed{}, inputError("the deal book has no record at that place")
	}
	stored, err := book.Sealed(ctx, rows[0].RecordID)
	if err != nil {
		return Sealed{}, err
	}
	payload, err := book.ResolvePayload(ctx, rows[0].RecordID, rows[0].Header.PayloadCommitments[0])
	if err != nil {
		return Sealed{}, err
	}
	pair, err := xdealv1.BookPair(stored, payload, s.signerKeys()...)
	if err != nil {
		return Sealed{}, err
	}
	digest, err := xdealv1.Digest(rec)
	if err != nil {
		return Sealed{}, err
	}
	return Sealed{Seq: uint64(seq), RecordID: rows[0].RecordID, Digest: digest, Record: rec, Pair: pair}, nil
}

// again is Acted for a record an earlier call sealed.
func (s *Store) again(ctx context.Context, d *Deal, seq int, rec xdealv1.Record) (Acted, error) {
	sealed, err := s.sealedAt(ctx, d, seq, rec)
	if err != nil {
		return Acted{}, err
	}
	return Acted{Sealed: sealed, Again: true}, nil
}

// PerformIn is a perform record's input: delivery or another act the holder
// did. Check is the digest of the holder's passing commit check the act
// rests on; Act and Observed are tokens (deliver, carrier_scan, ...).
// Statements say how rows went; Marks name the offer's named records this
// act is; RemedyRow makes the act a remedy for that row.
type PerformIn struct {
	Check         string
	Act, Observed string
	Statements    []xdealv1.StatementItem
	Marks         []string
	RemedyRow     string
	// Answers is, on a return or a receipt only, the record id of the
	// other side's return or receipt this act answers, which pairs them
	// (x-deal-v1 PROFILE "A return"); empty when it answers none.
	Answers string
	// Carrier and Tracking are the carrier's name and the tracking number, as
	// this side states them; never the carrier's confirmation.
	Carrier, Tracking string
	// Note is the record digest of the message record holding the person's own
	// words, which a buyer's return with no Check rests on (PROFILE "A
	// return"). The caller checks that the words name the condition: the
	// record holds only their commitment.
	Note string
	// Before is the caller's own check of the act (nil: none).
	Before BeforeSeal
}

// Perform seals a perform record in the holder's deal book of dealID
// (xdealv1-write-path §13): an act, which rests on the holder's passing
// commit check. It is sealed only when x-deal-v1's authorization accepts it
// over the deal's journal (the check's verdict has its approval, and the
// approval authorized no other act), and the holder's first act only once
// the counterparty's stamp proof covers its agreement (u610, u611); a
// counterparty that runs no stamping gates nothing. Called again with the
// same input, it seals nothing and returns the record already sealed.
//
// A return or receipt may cite no check (PROFILE §8). A receipt then needs
// nothing more; a buyer's return rests on Note instead, the person's words.
//
// The result's Authorization says which of the person's signatures the act
// still waits on (x-deal-v1 §8): no one should rely on the act until they
// are held.
func (s *Store) Perform(ctx context.Context, dealID string, in PerformIn) (Acted, error) {
	a, err := s.loadActDeal(ctx, dealID)
	if err != nil {
		return Acted{}, err
	}
	stmts, err := a.checkStatements(in.Statements)
	if err != nil {
		return Acted{}, err
	}
	marks, err := a.checkMarks(in.Marks)
	if err != nil {
		return Acted{}, err
	}
	body := xdealv1.PerformBody{Act: in.Act, Observed: in.Observed, Statements: stmts, Carrier: in.Carrier, Tracking: in.Tracking}
	isReturn, buyers, _ := xdealv1.ReturnAct(in.Act)
	if in.Check != "" || !isReturn {
		ref := xdealv1.RefTo(in.Check)
		body.Check = &ref
	}
	if body.RemedyFor, err = a.remedyFor(in.RemedyRow); err != nil {
		return Acted{}, err
	}
	// PROFILE "A return": only the buyer seals a return, only the seller a
	// receipt, and only either carries answers.
	if isReturn && buyers != (a.d.Role == xdealv1.RoleBuyer) {
		what := "a return (" + in.Act + "): only the buyer"
		if !buyers {
			what = "a receipt (" + in.Act + "): only the seller"
		}
		return Acted{}, inputError(what + " records it, and you are the " + a.d.Role)
	}
	if in.Answers != "" {
		if !isReturn {
			return Acted{}, inputError("only a return or a receipt answers a record: act " + in.Act + " is neither")
		}
		body.Answers = in.Answers
	}
	if in.Note != "" && (body.Check != nil || !buyers) {
		return Acted{}, inputError("only a buyer's return with no check rests on the person's words")
	}
	var note *xdealv1.Record
	if body.Check == nil && buyers {
		if note, body.DetailCommitment, err = s.returnNote(ctx, a, in.Note); err != nil {
			return Acted{}, err
		}
	}
	if seq, err := sealedLike(a.book, xdealv1.TypePerform, body, marks, nil); err != nil {
		return Acted{}, err
	} else if seq > 0 {
		rec := a.book[seq-1]
		var before []xdealv1.Record
		for _, r := range acts(a.book) {
			if r.Block.Seq < rec.Block.Seq {
				before = append(before, r)
			}
		}
		auth, err := s.Authorize(ctx, dealID, before, rec, nil)
		if err != nil {
			return Acted{}, err
		}
		out, err := s.again(ctx, a.d, seq, rec)
		out.Authorization = auth
		return out, err
	}
	// One note covers one return: checked after the same call run again has
	// found its own record.
	if note != nil {
		for _, r := range acts(a.book) {
			if p, ok := performOf(r); ok && p.DetailCommitment == body.DetailCommitment {
				return Acted{}, inputError("the person's words were already used by an earlier return: a new return needs them to say so again")
			}
		}
	}
	return s.sealAct(ctx, a, BookRecord{Body: body, Marks: marks}, nil, func(rec xdealv1.Record, auth *xdealv1.ActAuthorization) error {
		if err := s.refuseAnsweredNo(ctx, dealID, auth); err != nil {
			return err
		}
		if in.Before == nil {
			return nil
		}
		return in.Before(rec, auth)
	})
}

// returnNote is the message a return rests on in place of a check, and the
// commitment to its words: a message of the person's in this deal's journal,
// sealed after the agreement.
func (s *Store) returnNote(ctx context.Context, a *actDeal, digest string) (*xdealv1.Record, string, error) {
	if digest == "" {
		return nil, "", inputError("a return with no check rests on the person's own words: seal what they said as their message first")
	}
	journal, err := s.DealJournal(ctx, a.d.DealID)
	if err != nil {
		return nil, "", err
	}
	var agreedAt string
	for _, r := range a.book {
		if r.Block.RecordType == xdealv1.TypeAgree {
			agreedAt = r.Block.At
		}
	}
	for i := range journal {
		r := journal[i]
		d, err := xdealv1.Digest(r)
		if err != nil {
			return nil, "", err
		}
		if d != digest {
			continue
		}
		body, ok := messageOf(r)
		switch {
		case !ok || body.From != "user" || body.ContentCommitment == "":
			return nil, "", inputError("that record is not a message of the person's: their own words are what a return rests on")
		// Times are whole seconds, and nothing else orders the journal
		// against the agreement: words of its own second are not after it.
		case agreedAt == "" || r.Block.At <= agreedAt:
			return nil, "", inputError("those words were not said after the deal was agreed, so they ask for no return of it: ask again")
		}
		return &r, body.ContentCommitment, nil
	}
	return nil, "", inputError("those words are not about deal " + a.d.DealID)
}

// returnWords is a plain answer to "Is it used or unused?", asking for the
// return or not: "used", "I used it, return it", "it's unused". Free text is
// not read for its meaning (a negation, an item named "Used ..."), so anything
// else is asked again.
var returnWords = regexp.MustCompile(`^(?:please )?(?:(?:return|send) it(?: back)?[,.;:]? )?` +
	`(?:(?:it is |it's |i have |i've |i )?(used|unused)(?: it)?)` +
	`(?:[,.;:]? (?:and )?(?:i )?(?:please )?(?:return|send) it(?: back)?)?[.!]?$`)

// NamesCondition reports whether words are plainly the person's answer that
// the item is condition (used or unused).
func NamesCondition(words, condition string) bool {
	s := strings.ToLower(strings.Join(strings.Fields(strings.ReplaceAll(words, "\u2019", "'")), " "))
	m := returnWords.FindStringSubmatch(s)
	return m != nil && m[1] == condition
}

func performOf(r xdealv1.Record) (*xdealv1.PerformBody, bool) {
	switch b := r.Body.(type) {
	case *xdealv1.PerformBody:
		return b, b != nil
	case xdealv1.PerformBody:
		return &b, true
	}
	return nil, false
}

func messageOf(r xdealv1.Record) (*dealprofile.MessageBody, bool) {
	switch b := r.Body.(type) {
	case *dealprofile.MessageBody:
		return b, b != nil
	case dealprofile.MessageBody:
		return &b, true
	}
	return nil, false
}

// StatementIn is a statement record's input: how one or more rows went.
type StatementIn struct {
	Statements []xdealv1.StatementItem
	// Dispute, when set, is the record digest of a dispute the other side
	// sent and this holder received: the statement is the answer to it. It
	// states the holder's own words on the disputed row and nothing else
	// (evidencebook#404).
	Dispute string
	// ReachedBy, on a claim (a not_met row that answers nothing), is how the
	// other side was reached (PROFILE "A claim and its answer").
	ReachedBy string
	// CancelRequest asks to cancel the placed order: the buyer's only.
	CancelRequest bool
	// AnswerCancel is the record digest of the buyer's cancel request this
	// holder received, and CancelAnswer "accepted" or "refused": the
	// seller's only.
	AnswerCancel, CancelAnswer string
	// Before is the caller's own check of the record (nil: none).
	Before BeforeSeal
}

// Statement seals a statement record in the holder's deal book of dealID:
// how rows went, which a row's status reads. A statement is never gated and
// rests on no check. Called again with the same input, it seals nothing and
// returns the record already sealed, unless a later record states one of
// the same rows: then the statement is new.
func (s *Store) Statement(ctx context.Context, dealID string, in StatementIn) (Acted, error) {
	a, err := s.loadActDeal(ctx, dealID)
	if err != nil {
		return Acted{}, err
	}
	stmts, err := a.checkStatements(in.Statements)
	if err != nil {
		return Acted{}, err
	}
	cancels := in.CancelRequest || in.AnswerCancel != ""
	if len(stmts) == 0 && !cancels {
		return Acted{}, fieldError("statement", " is required at least once: a statement says how a row went")
	}
	if in.CancelRequest && (in.AnswerCancel != "" || in.Dispute != "") {
		return Acted{}, inputError("a cancel request answers nothing: seal it on its own")
	}
	if in.AnswerCancel != "" && in.Dispute != "" {
		return Acted{}, inputError("a statement answers one record")
	}
	if in.ReachedBy != "" && (in.Dispute != "" || in.AnswerCancel != "" ||
		!slices.ContainsFunc(stmts, func(it xdealv1.StatementItem) bool { return it.Value == "not_met" })) {
		return Acted{}, inputError("how the other side was reached goes on a claim: a statement with a not_met row that answers nothing")
	}
	body := xdealv1.StatementBody{Statements: stmts, ReachedBy: in.ReachedBy, CancelRequest: in.CancelRequest}
	if body.Statements == nil {
		body.Statements = []xdealv1.StatementItem{}
	}
	if in.CancelRequest && a.d.Role != xdealv1.RoleBuyer {
		return Acted{}, inputError("only the buyer asks to cancel, and you are the " + a.d.Role)
	}
	if in.AnswerCancel != "" {
		if a.d.Role != xdealv1.RoleSeller {
			return Acted{}, inputError("only the seller answers a cancel request, and you are the " + a.d.Role)
		}
		if in.CancelAnswer != "accepted" && in.CancelAnswer != "refused" {
			return Acted{}, inputError("a cancel request is answered accepted or refused")
		}
		req, found, err := xdealv1.HeldStatement(ctx, s.cfg.Shelf, dealID, in.AnswerCancel)
		if err != nil {
			return Acted{}, err
		}
		if !found || !req.CancelRequest {
			return Acted{}, notHeld("cancel request", in.AnswerCancel, dealID)
		}
		ref := xdealv1.RefTo(in.AnswerCancel)
		body.Names, body.Answer = &xdealv1.StatementNames{CancelRequest: &ref}, in.CancelAnswer
	}
	if in.Dispute != "" {
		disp, found, err := xdealv1.HeldDispute(ctx, s.cfg.Shelf, dealID, in.Dispute)
		if err != nil {
			return Acted{}, err
		}
		ref := xdealv1.RefTo(in.Dispute)
		if found {
			for _, it := range stmts {
				if it.Row != disp.Row {
					return Acted{}, fieldError("statement", " "+it.Row+": an answer to a dispute states only the disputed row "+disp.Row)
				}
			}
			body.Names = &xdealv1.StatementNames{Dispute: &ref}
		} else {
			claim, held, err := xdealv1.HeldStatement(ctx, s.cfg.Shelf, dealID, in.Dispute)
			if err != nil {
				return Acted{}, err
			}
			if !held || !isClaim(claim) {
				return Acted{}, notHeld("dispute or claim", in.Dispute, dealID)
			}
			body.Names = &xdealv1.StatementNames{Claim: &ref}
		}
	}
	if seq, err := sealedLike(a.book, xdealv1.TypeStatement, body, nil, stmts); err != nil {
		return Acted{}, err
	} else if seq > 0 {
		return s.again(ctx, a.d, seq, a.book[seq-1])
	}
	return s.sealRecord(ctx, dealID, a.book, BookRecord{Body: body}, in.Before)
}

// isClaim says a statement is a claim: a not_met row that answers nothing.
func isClaim(b xdealv1.StatementBody) bool {
	return b.Names == nil && slices.ContainsFunc(b.Statements, func(it xdealv1.StatementItem) bool { return it.Value == "not_met" })
}

func notHeld(what, digest, dealID string) error {
	return inputError(what + " " + digest + " is unavailable: this profile holds no such " + what + " of deal " + dealID +
		" from the other side; receive the other side's record (deal receive) first")
}
