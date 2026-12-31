// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	legs "github.com/action-state-group/actionstate/deal/go/settlement"
	"github.com/action-state-group/agent-action-capsule/go/settlement"
)

// A payer leg is sealed in two calls (xdealv1-write-path §13; Sherlock2,
// buzz 037352f4 and 44899e76). SendPayment runs before the payment is
// handed to the rail: the gate, the authorization and the caller's checks
// run on the candidate leg, then the send, its local step (which counts the
// amount from that moment) and a journal evidence record "payment sent" are
// stored, and the send is open. Settle with the check runs when the rail
// answers and seals the one payer leg, bound to the send. While a send is
// open no journal record that changes the deal's details is sealed
// (SealJournal), so the payment already sent stays authorized.

// Send is a payer leg's send (deal_v1_sends): the check it rests on, the
// step that counts it, what it bound (amount, currency, the payment_ref
// type, value and whole object, the leg a refund reverses) and the payer leg
// that closed it ("" while open).
type Send struct {
	DealID, Check string
	N             int64
	AmountMinor   int64
	Currency      string
	RefType, Ref  string
	RefJSON       json.RawMessage
	Reverses      string
	Leg           string
	// Binding is what the caller stored with the send (SendIn.Binding), "" when
	// it stored none. The store does not read it: it is the caller's own record
	// of what authorized the send, committed with it.
	Binding json.RawMessage
	// Notice is the body of the approval notice this send gives the seller
	// (SendIn.Notice), kept with the send; "" when it gives none.
	Notice json.RawMessage
	// judged is checked as the send is stored (stillAlone); nil for a payment.
	judged *judged
	// refundsSeen is checked as the send is stored (payerLeg.refundsSeen).
	refundsSeen *int
}

// SendOf is the deal's send on check; nil when there is none.
func (s *Store) SendOf(ctx context.Context, dealID, check string) (*Send, error) {
	v := Send{DealID: dealID, Check: check}
	var refJSON, binding, notice string
	err := s.cfg.DB.QueryRowContext(ctx, `SELECT event_n, amount_minor, currency, ref_type, ref_value, ref_json, reverses, leg_digest, binding, notice FROM deal_v1_sends WHERE deal_id=? AND check_digest=?`, dealID, check).
		Scan(&v.N, &v.AmountMinor, &v.Currency, &v.RefType, &v.Ref, &refJSON, &v.Reverses, &v.Leg, &binding, &notice)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	v.RefJSON = json.RawMessage(refJSON)
	if binding != "" {
		v.Binding = json.RawMessage(binding)
	}
	if notice != "" {
		v.Notice = json.RawMessage(notice)
	}
	return &v, nil
}

// CheckRecord is the body of the deal's journal check whose record digest
// is given.
func (s *Store) CheckRecord(ctx context.Context, dealID, digest string) (*xdealv1.CheckBody, error) {
	journal, err := s.DealJournal(ctx, dealID)
	if err != nil {
		return nil, err
	}
	for _, r := range journal {
		if r.Block.RecordType != xdealv1.TypeCheck {
			continue
		}
		d, err := xdealv1.Digest(r)
		if err != nil {
			return nil, err
		}
		if d != digest {
			continue
		}
		switch b := r.Body.(type) {
		case *xdealv1.CheckBody:
			return b, nil
		case xdealv1.CheckBody:
			return &b, nil
		}
	}
	return nil, fieldError("check", " "+digest+" is not a check of deal "+dealID+" in your journal")
}

// payerLeg is what both payer calls read first: the deal, the leg's body
// (payer, its check, statements, marks, remedy row and the leg it
// reverses), the check's body with the amount the leg pays, and the terms
// the leg names.
type payerLeg struct {
	a        *actDeal
	body     xdealv1.SettleBody
	marks    []string
	cb       *xdealv1.CheckBody
	amount   int64
	currency string
	termsRef string
	// AmountNotChecked is set when the check is a cancel that states a fee
	// and no accepted cancel request says the buyer cancelled: the refund's
	// amount is not held to it (actionstate#743).
	amountNotChecked bool
	// refundsSeen is, for a refund sent less a fee, how many refunds the
	// deal had sent when the cancel request was found unused.
	refundsSeen *int
}

// RefundFeeNotChecked is why a refund's amount was not checked: the cancel
// check states a cancellation fee, and no accepted cancel request says the
// buyer cancelled, so the refund owed is not known (actionstate#743).
const RefundFeeNotChecked = "the cancel check states a cancellation fee and no accepted cancel request says the buyer cancelled, so this refund's amount (the full cancelled amount its send recorded) is not checked (evidencebook#743)"

// refundFeeGuard refuses a new refund send on a cancel check that states a
// fee with no accepted cancel request (actionstate#743); a test turns it off
// to reach a send made before.
var refundFeeGuard = true

func (s *Store) loadPayerLeg(ctx context.Context, dealID, check, row, reverses string, stmts []xdealv1.StatementItem, marks []string, remedyRow string, sending bool) (*payerLeg, error) {
	a, err := s.loadActDeal(ctx, dealID)
	if err != nil {
		return nil, err
	}
	r, currency, err := a.paymentRow(row)
	if err != nil {
		return nil, err
	}
	leg, err := s.legFor(ctx, a, r, reverses)
	if err != nil {
		return nil, err
	}
	p := &payerLeg{a: a, currency: currency}
	if p.body.Statements, err = a.checkStatements(stmts); err != nil {
		return nil, err
	}
	if p.marks, err = a.checkMarks(marks); err != nil {
		return nil, err
	}
	p.body.Leg = leg
	if reverses != "" {
		rv := xdealv1.RefTo(reverses)
		p.body.Reverses = &rv
	}
	if p.body.RemedyFor, err = a.remedyFor(remedyRow); err != nil {
		return nil, err
	}
	if p.termsRef, err = s.termsRef(ctx, a.d); err != nil {
		return nil, err
	}
	if leg != xdealv1.LegPayer {
		what := "payment"
		if reverses != "" {
			what = "refund"
		}
		return nil, coded(CodeSettlePayee, "", "you do not owe row "+r.ID+" of deal "+dealID+": what you received is a payee leg, which cites no check (Store.Settle without one)", what, r.ID, dealID)
	}
	cb, err := s.CheckRecord(ctx, dealID, check)
	if err != nil {
		return nil, err
	}
	switch {
	case reverses == "" && cb.Action != "pay":
		return nil, coded(CodeCheckAction, "", "a payment rests on a pay check, and check "+check+" is a "+cb.Action+" check", "payment", check, cb.Action)
	case reverses != "" && cb.Action != "cancel":
		return nil, coded(CodeCheckAction, "", "a refund rests on a cancel check, and check "+check+" is a "+cb.Action+" check", "refund", check, cb.Action)
	}
	// A seller's cancel check records the refund as cancelled_amount_minor.
	amount := cb.AmountMinor
	if amount == nil && cb.Action == "cancel" && cb.CancelledAmountMinor != nil {
		amount = cb.CancelledAmountMinor
	}
	if reverses != "" {
		if full, net, fee := feeRefund(cb); fee {
			if sending {
				n := 0
				if err := s.cfg.DB.QueryRowContext(ctx, countRefundSends, dealID).Scan(&n); err != nil {
					return nil, err
				}
				p.refundsSeen = &n
			}
			if amount, p.amountNotChecked, err = s.refundWithFee(ctx, a, check, full, net, sending); err != nil {
				return nil, err
			}
		}
	}
	if amount == nil {
		return nil, fieldError("check", " "+check+" records no amount: a payment rests on a check of its amount")
	}
	if cb.Currency != "" {
		p.currency = cb.Currency
	}
	p.cb, p.amount = cb, *amount
	ref := xdealv1.RefTo(check)
	p.body.Check = &ref
	return p, nil
}

// payerMember is a payer leg's settlement member.
func (s *Store) payerMember(termsRef string, amount int64, currency string, ref legs.LegPaymentRef, status string, routingFee *int64) (json.RawMessage, error) {
	amt, err := legAmount(amount, currency)
	if err != nil {
		return nil, err
	}
	observed := s.nowText()
	m := legs.LegMember{Version: settlement.Version, Leg: "payer_observed", SealerRole: "payer", TermsRef: &termsRef,
		Amount: amt, PaymentRef: &ref, Status: &status, ObservedAt: &observed}
	if routingFee != nil {
		fee, err := legAmount(*routingFee, currency)
		if err != nil {
			return nil, err
		}
		m.RoutingFee = fee
	}
	return settlementMember(m)
}

// PaymentSent is what SendPayment stored: the "payment sent" evidence
// record's digest, the check, the amount and currency the send counts, and
// the first-act gate's answer and the authorization of the candidate leg.
type PaymentSent struct {
	Evidence      string
	Check         string
	AmountMinor   int64
	Currency      string
	Gate          xdealv1.ActGate
	Authorization *xdealv1.ActAuthorization
	// Test is whether the deal's offer says its payment is a test: nothing
	// is handed to a rail, and the leg names the simulated one.
	Test bool
}

// payGate is what a payment asks of the deal before it goes, on every
// payment: the other side's agreement names the holder, and the first-act
// gate lets the candidate payer leg through. SendPayment and PayRefusal both
// ask it, so a pay check and a send cannot differ.
func (s *Store) payGate(ctx context.Context, d *Deal, book []xdealv1.Record, cand xdealv1.Record) (xdealv1.ActGate, error) {
	// Every payment, not only the first: the person learns that the other
	// side's agreement does not name them before more money goes.
	refused, err := xdealv1.CounterpartyRefusal(ctx, s.cfg.Shelf, d.DealID, d.CounterpartyKey, s.keyID())
	if err != nil {
		return xdealv1.ActGate{}, err
	}
	if refused != "" {
		return xdealv1.ActGate{}, inputError(xdealv1.RefusedSentence(d.Role, refused) + " I haven't paid.")
	}
	gate, err := s.gate(ctx, d, book, cand)
	if err != nil {
		return xdealv1.ActGate{}, err
	}
	if gate.Gated && !gate.Allowed {
		why := gate.Refusal(d.DealID)
		if gate.Reason != xdealv1.GateNoProof {
			why += " I haven't paid."
		}
		return xdealv1.ActGate{}, inputError(why)
	}
	return gate, nil
}

// PayRefusal asks what SendPayment would of the two agreements, before a
// pay check answers, so a check never says to go ahead on a payment the send
// would refuse. An error refuses the check itself: the other side's
// agreement does not count. notYet is why the payment cannot go yet: the
// check runs, and does not say to proceed.
func (s *Store) PayRefusal(ctx context.Context, dealID string) (notYet string, err error) {
	d, err := s.Deal(ctx, dealID)
	if err != nil || d == nil {
		return "", err
	}
	// Said before anything else is asked: it holds with and without an
	// agreement of ours.
	refused, err := xdealv1.CounterpartyRefusal(ctx, s.cfg.Shelf, dealID, d.CounterpartyKey, s.keyID())
	if err != nil {
		return "", err
	}
	if refused != "" {
		return "", inputError(xdealv1.RefusedSentence(d.Role, refused) + " I haven't paid.")
	}
	if d.OwnAgreementID == "" {
		return "deal " + dealID + " has no agreement of yours yet: Store.Agree opens your deal book", nil
	}
	_, book, err := s.agreedDeal(ctx, dealID)
	if err != nil || len(book) == 0 {
		return "Your signed agreement on deal " + dealID + " can't be read here, so it can't be checked against the other side's. I haven't paid.", nil
	}
	cand := xdealv1.Record{Block: xdealv1.Block{Profile: xdealv1.Profile, Canonicalization: xdealv1.Canonicalization, DealID: dealID,
		RecordType: xdealv1.TypeSettle, At: s.nowText(), Seq: int64(len(book)) + 1}, Body: &xdealv1.SettleBody{Leg: xdealv1.LegPayer}}
	gate, err := s.gate(ctx, d, book, cand)
	if err != nil {
		return "", err
	}
	if !gate.Gated || gate.Allowed {
		return "", nil
	}
	if gate.Reason == xdealv1.GateNoProof {
		them := "shop"
		if d.Role != xdealv1.RoleBuyer {
			them = "buyer"
		}
		return "The " + them + "'s signed agreement hasn't arrived yet. I haven't paid.", nil
	}
	return "", inputError(gate.Refusal(dealID) + " I haven't paid.")
}

// SendIn is a payment's send: the check it rests on (a pay check, or a
// cancel check for a refund, with Reverses the leg of the holder's own book
// it refunds), the payment row (Row, or the offer's only one), the
// payment_ref the send binds (AAC's flat object; on a card checkout with no
// reference before paying, a merchant order with an empty value), and the
// leg's statements, marks and remedy row. Before is the caller's own check
// of the candidate leg. Step builds the send's local step, given the facts,
// the leg's authorization and its amount; it returns the step's local form
// and the nonce that opens the evidence record's detail commitment, which
// it draws itself when it records it ("" lets the store draw one). Nil
// stores a step with no local form.
type SendIn struct {
	Check, Row, Reverses string
	// SecondRefundAfter, on a refund, is [SettleIn.SecondRefundAfter] for the
	// one paid back. It never overrides a refund send still in flight.
	SecondRefundAfter string
	PaymentRef        json.RawMessage
	// RefFor, when set, gives the payment_ref from the check it rests on, in
	// place of PaymentRef: the check's own payment_ref is what a send binds
	// on most rails. It is called once the check and the deal's earlier legs
	// have been checked.
	RefFor     func(check *xdealv1.CheckBody) (json.RawMessage, error)
	Statements []xdealv1.StatementItem
	Marks      []string
	RemedyRow  string
	// Producer is the evidence record's producer block member (nil: none).
	Producer any
	Before   BeforeSeal
	// Binding, when set, is called once Before has returned nil (an error stops
	// the send before it is stored), and what it returns is stored in the send's own row, in the transaction that commits
	// the send: so a send and what authorized it (a check's answer) are
	// committed together or not at all. The store keeps it opaque; Send.Binding
	// gives it back.
	Binding func() (json.RawMessage, error)
	Step    func(f StepFacts, auth *xdealv1.ActAuthorization, amountMinor int64, currency string) (local json.RawMessage, sentNonce string, err error)
	// Notice gives the approval notice of this send, from the approval that
	// authorized it, to keep with it; nil for none (SendApprovalNotice).
	Notice func(auth *xdealv1.ActAuthorization, amountMinor int64, currency string) *xdealv1.ApprovalNoticeBody
}

// SendPayment opens a payer leg's send (the design's deal.settle, first
// call), before the payment is handed to the rail: the leg Settle will seal
// is checked as it will be sealed (the first-act gate, the authorization
// and rule 5's amount, and Before), so a payment they would refuse never
// reaches the rail. Then the send, its step and the journal's "payment
// sent" evidence (about the deal's intent, committing to what the send
// bound) are stored in one transaction, and the evidence is appended. A
// check authorizes one payment: a second send on it is refused.
func (s *Store) SendPayment(ctx context.Context, dealID string, in SendIn) (PaymentSent, error) {
	// Settle would refuse this leg after the rail has the money
	// (errRefundMark), so the send refuses it first.
	if in.Reverses != "" && len(in.Marks) > 0 {
		return PaymentSent{}, errRefundMark()
	}
	p, err := s.loadPayerLeg(ctx, dealID, in.Check, in.Row, in.Reverses, in.Statements, in.Marks, in.RemedyRow, true)
	if err != nil {
		return PaymentSent{}, err
	}
	if prev, err := s.SendOf(ctx, dealID, in.Check); err != nil {
		return PaymentSent{}, err
	} else if prev != nil && prev.Leg != "" {
		return PaymentSent{}, coded(CodeCheckUsed, "", "check "+in.Check+" is used: its payment was sealed as leg "+prev.Leg+", and a check authorizes one payment", in.Check, prev.Leg)
	} else if prev != nil {
		return PaymentSent{}, coded(CodeSendInFlight, "", "a payment on check "+in.Check+" is in flight ("+prev.RefType+" "+prev.Ref+"): when the rail answers, seal its leg with Store.Settle",
			in.Check, strconv.FormatInt(prev.AmountMinor, 10), prev.Currency, prev.RefType, prev.Ref, dealID, prev.Reverses)
	}
	if in.SecondRefundAfter != "" && in.Reverses == "" {
		return PaymentSent{}, fieldError("second-refund-after", " goes with a refund you pay back: it takes --reverses")
	}
	if in.Reverses != "" {
		if err := s.payerRefundTaken(ctx, p.a, in.Reverses, in.SecondRefundAfter); err != nil {
			return PaymentSent{}, err
		}
	}
	for _, r := range acts(p.a.book) {
		if b, ok := settleOf(r); ok && b.Check != nil && b.Check.Digest == in.Check {
			return PaymentSent{}, coded(CodeCheckUsed, "", "check "+in.Check+" already has a payer leg: a check authorizes one payment", in.Check, "")
		}
	}
	if again, err := s.CheckAgain(ctx, dealID, in.Check); err != nil {
		return PaymentSent{}, err
	} else if again != "" {
		return PaymentSent{}, inputError(again)
	}
	rawRef := in.PaymentRef
	if in.RefFor != nil {
		if rawRef, err = in.RefFor(p.cb); err != nil {
			return PaymentSent{}, err
		}
	}
	ref, err := checkPaymentRef(rawRef, true, false)
	if err != nil {
		return PaymentSent{}, err
	}
	rail, err := p.a.holdToTest("", ref.Type)
	if err != nil {
		return PaymentSent{}, err
	}
	member, err := s.payerMember(p.termsRef, p.amount, p.currency, ref, LegSettled, nil)
	if err != nil {
		return PaymentSent{}, err
	}
	// The candidate leg, checked as Settle will seal it.
	cand := xdealv1.Record{Block: xdealv1.Block{Profile: xdealv1.Profile, Canonicalization: xdealv1.Canonicalization, DealID: dealID,
		RecordType: xdealv1.TypeSettle, At: s.nowText(), Seq: int64(len(p.a.book)) + 1, Marks: p.marks}, Body: &p.body}
	gate, err := s.payGate(ctx, p.a.d, p.a.book, cand)
	if err != nil {
		return PaymentSent{}, err
	}
	auth, err := s.Authorize(ctx, dealID, acts(p.a.book), cand, member)
	if err != nil {
		return PaymentSent{}, err
	}
	if err := s.refuseAnsweredNo(ctx, dealID, auth); err != nil {
		return PaymentSent{}, err
	}
	if in.Before != nil {
		if err := in.Before(cand, auth); err != nil {
			return PaymentSent{}, err
		}
	}
	refJSON, err := json.Marshal(ref)
	if err != nil {
		return PaymentSent{}, err
	}
	var binding json.RawMessage
	if in.Binding != nil {
		if binding, err = in.Binding(); err != nil {
			return PaymentSent{}, err
		}
	}
	var notice json.RawMessage
	if in.Notice != nil {
		if body := in.Notice(auth, p.amount, p.currency); body != nil {
			if notice, err = json.Marshal(body); err != nil {
				return PaymentSent{}, err
			}
		}
	}
	evidence, err := s.storeSend(ctx, dealID, in.Producer, Send{DealID: dealID, Check: in.Check, AmountMinor: p.amount, Currency: p.currency, RefType: ref.Type, Ref: ref.Value, RefJSON: refJSON, Reverses: in.Reverses, Binding: binding, Notice: notice, refundsSeen: p.refundsSeen, judged: judgedRefunds(p.a.book, in.Reverses)},
		func(f StepFacts) (json.RawMessage, string, error) {
			if in.Step == nil {
				return nil, "", nil
			}
			return in.Step(f, auth, p.amount, p.currency)
		})
	if err != nil {
		return PaymentSent{}, err
	}
	return PaymentSent{Evidence: evidence, Check: in.Check, AmountMinor: p.amount, Currency: p.currency, Gate: gate, Authorization: auth, Test: rail == xdealv1.RailSimulated}, nil
}

// countRefundSends counts the refunds a deal has sent.
const countRefundSends = `SELECT COUNT(*) FROM deal_v1_sends WHERE deal_id=? AND reverses<>''`

// afterSendStoredHook lets a test stop a run as a dying process would,
// after a send is stored and before its evidence is appended.
var afterSendStoredHook func() error

// storeSend stores the send, its step and the "payment sent" evidence in
// one transaction, then appends the evidence; a failed append withdraws the
// send and its step unless the record was stored, as storeSteps does.
func (s *Store) storeSend(ctx context.Context, dealID string, producer any, v Send, step func(StepFacts) (json.RawMessage, string, error)) (string, error) {
	existing, err := s.Steps(ctx, dealID)
	if err != nil {
		return "", err
	}
	var intent string
	for _, st := range existing {
		if st.Kind == xdealv1.TypeIntent {
			intent = st.Digest
			break
		}
	}
	if intent == "" {
		return "", inputError("deal " + dealID + " has no intent yet: the payment-sent record is about the deal's intent (SealJournal with a step of kind intent)")
	}
	n, prev := int64(1), ""
	if len(existing) > 0 {
		n, prev = existing[len(existing)-1].N+1, existing[len(existing)-1].Digest
	}
	f := StepFacts{N: n, At: s.nowText(), Prev: prev}
	local, nonce, err := step(f)
	if err != nil {
		return "", err
	}
	if local == nil {
		local = json.RawMessage("null")
	}
	if nonce == "" {
		if nonce, err = s.randomHex(32); err != nil {
			return "", err
		}
	}
	text, err := json.Marshal(map[string]any{"check": v.Check, "amount_minor": v.AmountMinor, "currency": v.Currency, "ref_type": v.RefType, "ref": v.Ref})
	if err != nil {
		return "", err
	}
	commitment, err := dealprofile.CommitText(nonce, string(text))
	if err != nil {
		return "", err
	}
	ref := xdealv1.RefTo(intent)
	block := map[string]any{"profile": xdealv1.Profile, "canonicalization": xdealv1.Canonicalization, "record_type": xdealv1.TypeEvidence,
		"at": f.At, "deal_id": dealID, "commit_alg": dealprofile.CommitAlg,
		"refs": []any{map[string]any{"rel": "about", "type": ref.Type, "digest_alg": ref.DigestAlg, "digest": ref.Digest}}}
	if producer != nil {
		block["producer"] = producer
	}
	raw, err := json.Marshal(map[string]any{
		xdealv1.Profile: block,
		"body":          map[string]any{"source": "payment_sent", "verified": false, "detail_commitment": commitment},
	})
	if err != nil {
		return "", err
	}
	if err := xdealv1.CheckSealed(raw, xdealv1.SealContext{OfferExists: true}); err != nil {
		return "", inputError("the payment-sent evidence does not pass the profile's checks: " + err.Error())
	}
	payload, digest, err := xdealv1.Encode(raw)
	if err != nil {
		return "", err
	}
	tx, err := s.cfg.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO deal_v1_events (deal_id, n, kind, local, record_digest, payload, record_type) VALUES (?, ?, 'act', ?, ?, ?, ?)`, dealID, n, string(local), digest, payload, xdealv1.TypeEvidence); err != nil {
		return "", errors.Join(err, tx.Rollback())
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO deal_v1_sends (deal_id, check_digest, event_n, amount_minor, currency, ref_type, ref_value, ref_json, reverses, binding, notice) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		dealID, v.Check, n, v.AmountMinor, v.Currency, v.RefType, v.Ref, string(v.RefJSON), v.Reverses, string(v.Binding), string(v.Notice)); err != nil {
		return "", errors.Join(err, tx.Rollback())
	}
	// Judged again where no other send can come between: of two refunds of a
	// leg sent at once, the one stored second is refused.
	if v.judged != nil {
		if err := v.judged.stillAlone(ctx, tx, dealID, v.Check); err != nil {
			return "", errors.Join(err, tx.Rollback())
		}
	}
	// Another refund stored since this one's cancel request was found unused
	// may have used it: counted again where no other send can come between.
	if v.refundsSeen != nil {
		now := 0
		if err := tx.QueryRowContext(ctx, countRefundSends, dealID).Scan(&now); err != nil {
			return "", errors.Join(err, tx.Rollback())
		}
		if now != *v.refundsSeen+1 {
			return "", errors.Join(fieldError("check", " "+v.Check+": another refund was sent while this one was being judged, and it may have used the buyer's cancel request, so this one was not sent"), tx.Rollback())
		}
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	if afterSendStoredHook != nil {
		// A process that dies here leaves the send and its payload stored;
		// the next Steps appends the evidence.
		if err := afterSendStoredHook(); err != nil {
			return "", err
		}
	}
	if err := s.appendJournal(ctx, payload); err != nil {
		held, herr := s.heldSteps(ctx, dealID)
		if herr != nil || held[n] {
			return "", errors.Join(err, herr)
		}
		dtx, derr := s.cfg.DB.BeginTx(ctx, nil)
		if derr != nil {
			return "", errors.Join(err, derr)
		}
		if _, derr = dtx.ExecContext(ctx, `DELETE FROM deal_v1_sends WHERE deal_id=? AND check_digest=?`, dealID, v.Check); derr == nil {
			_, derr = dtx.ExecContext(ctx, `DELETE FROM deal_v1_events WHERE deal_id=? AND n=?`, dealID, n)
		}
		if derr != nil {
			return "", errors.Join(err, derr, dtx.Rollback())
		}
		return "", errors.Join(err, dtx.Commit())
	}
	return digest, s.stepAppended(ctx, dealID, n)
}

func errRefundInFlight(target string) error {
	return coded(CodeSettleRefunded, "", "leg "+target+" is already refunded: a later observation of that refund names it in Supersedes, and a failed refund leaves the leg free to refund again", target)
}

// judged is the book a refund send was judged against: the leg it refunds,
// that leg's chain, and every record the book held.
type judged struct {
	target       string
	chain, known map[string]bool
}

// judgedRefunds is nil for a send that reverses nothing.
func judgedRefunds(book []xdealv1.Record, target string) *judged {
	if target == "" {
		return nil
	}
	known := map[string]bool{}
	for _, r := range book {
		// A record with no digest is one no send can name.
		if d, err := xdealv1.Digest(r); err == nil {
			known[d] = true
		}
	}
	return &judged{target: target, chain: legChain(book, target), known: known}
}

// stillAlone refuses the send on own when the deal holds another refund send
// whose leg the judged book did not hold, and which refunds the same chain
// (refused as already refunded) or a leg that book did not hold either (not
// sent).
func (j *judged) stillAlone(ctx context.Context, tx *sql.Tx, dealID, own string) error {
	rows, err := tx.QueryContext(ctx, `SELECT check_digest, reverses, leg_digest FROM deal_v1_sends WHERE deal_id=? AND reverses<>''`, dealID)
	if err != nil {
		return err
	}
	same, unread := false, false
	for rows.Next() {
		var check, reverses, leg string
		if err := rows.Scan(&check, &reverses, &leg); err != nil {
			return errors.Join(err, rows.Close())
		}
		if check != own && !j.known[leg] {
			same = same || j.chain[reverses]
			unread = unread || !j.known[reverses]
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	switch {
	case same:
		return errRefundInFlight(j.target)
	case unread:
		// It may be a later observation of this payment: the book read next holds it.
		return fieldError("reverses", " "+j.target+": another refund was sent in this deal while this one was being judged, so this one was not sent")
	}
	return nil
}

// payerRefundTaken refuses a new refund send of a leg that is already being
// refunded: always while another send that reverses any leg of its chain is
// in flight, and otherwise unless after says this is another refund.
func (s *Store) payerRefundTaken(ctx context.Context, a *actDeal, target, after string) error {
	chain := legChain(a.book, target)
	rows, err := s.cfg.DB.QueryContext(ctx, `SELECT reverses, leg_digest FROM deal_v1_sends WHERE deal_id=?`, a.d.DealID)
	if err != nil {
		return err
	}
	inFlight := false
	for rows.Next() {
		var rev, l string
		if err := rows.Scan(&rev, &l); err != nil {
			return errors.Join(err, rows.Close())
		}
		inFlight = inFlight || chain[rev] && l == ""
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	if inFlight {
		return errRefundInFlight(target)
	}
	standing, err := s.standingRefunds(ctx, a, target, xdealv1.LegPayer)
	if err != nil {
		return err
	}
	return s.refundTaken(ctx, a, standing, "payer", target, after)
}

// settlePayer seals a payer leg when the rail answers (the design's
// deal.settle, second call): bound to its send, with the status the rail
// gave (settled or failed), the payment_ref the leg carries and any routing
// fee paid. Called again with the same input it returns the leg already
// sealed; a payer leg is never sealed twice for one check. A failed payment
// counts no spend: closeStep, when set, rewrites the send's local step in
// the same transaction that closes the send.
func (s *Store) settlePayer(ctx context.Context, dealID string, in SettleIn) (Acted, error) {
	p, err := s.loadPayerLeg(ctx, dealID, in.Check, in.Row, in.Reverses, in.Statements, in.Marks, in.RemedyRow, false)
	if err != nil {
		return Acted{}, err
	}
	if in.Status != LegSettled && in.Status != LegFailed {
		return Acted{}, inputError("a payer leg's status is settled or failed, when the rail answers")
	}
	send, err := s.SendOf(ctx, dealID, in.Check)
	if err != nil {
		return Acted{}, err
	}
	if send == nil {
		return Acted{}, coded(CodeNotSent, "", "no payment on check "+in.Check+" was sent: open its send with Store.SendPayment before the handoff", dealID, in.Check)
	}
	if in.Reverses != send.Reverses {
		return Acted{}, coded(CodeSentOtherwise, "", "the payment on check "+in.Check+" was sent reversing "+strconv.Quote(send.Reverses)+": the leg reverses what its send did", in.Check, send.Reverses)
	}
	if send.AmountMinor != p.amount || send.Currency != p.currency {
		return Acted{}, conflictf("the payment was sent with a different amount or currency than check %s records", in.Check)
	}
	rawRef := in.PaymentRef
	if in.LegRef != nil {
		// A copy: what was checked above is what is sealed below.
		seen := *send
		if rawRef, err = in.LegRef(p.cb, &seen); err != nil {
			return Acted{}, err
		}
	}
	ref, err := checkPaymentRef(rawRef, in.Status == LegFailed || send.RefType == xdealv1.MerchantOrderType, false)
	if err != nil {
		return Acted{}, err
	}
	// The rail is known when the rail answers: it is sealed here, not on the
	// send, which is a local event and seals no record.
	if p.body.Rail, err = p.a.holdToTest(in.Rail, ref.Type); err != nil {
		return Acted{}, err
	}
	member, err := s.payerMember(p.termsRef, send.AmountMinor, p.currency, ref, in.Status, in.RoutingFee)
	if err != nil {
		return Acted{}, err
	}
	// The payer leg of the check already in the book: the one the send
	// names, or, when a run stopped between sealing it and closing the send,
	// the one citing the check (a check authorizes one payment).
	leg := send.Leg
	if leg == "" {
		for _, r := range acts(p.a.book) {
			if b, ok := settleOf(r); ok && b.Leg == xdealv1.LegPayer && b.Check != nil && b.Check.Digest == in.Check {
				if leg, err = xdealv1.Digest(r); err != nil {
					return Acted{}, err
				}
			}
		}
	}
	if leg != "" {
		for i, r := range p.a.book {
			d, err := xdealv1.Digest(r)
			if err != nil || d != leg {
				continue
			}
			held, err := s.SettlementAt(ctx, p.a.d, i+1)
			if err != nil {
				return Acted{}, err
			}
			same, err := sameRecordInput(r, &p.body, p.marks, in.CounterpartyClass)
			if err != nil {
				return Acted{}, err
			}
			if !same || !sameButObservedAt(held, member) {
				return Acted{}, coded(CodeCheckUsed, "", "the payment on check "+in.Check+" is already sealed as leg "+leg+" with other inputs; a check authorizes one payment, and a payer leg is never sealed again", in.Check, leg)
			}
			out, err := s.again(ctx, p.a.d, i+1, r)
			if err != nil {
				return Acted{}, err
			}
			out.AmountNotChecked = p.amountNotChecked
			if send.Leg == "" {
				// A stopped run sealed the leg and did not close its send.
				return out, s.CloseSend(ctx, dealID, in.Check, leg, in.Status, in.CloseStep)
			}
			return out, nil
		}
		return Acted{}, conflictf("the payer leg %s of check %s is not in your deal book", leg, in.Check)
	}
	out, err := s.sealAct(ctx, p.a, BookRecord{Body: p.body, Marks: p.marks, Members: map[string]json.RawMessage{"settlement": member}, CounterpartyClass: in.CounterpartyClass}, member, in.Before)
	if err != nil {
		return Acted{}, err
	}
	out.AmountNotChecked = p.amountNotChecked
	if afterLegSealedHook != nil {
		if err := afterLegSealedHook(); err != nil {
			return Acted{}, err
		}
	}
	return out, s.CloseSend(ctx, dealID, in.Check, out.Digest, in.Status, in.CloseStep)
}

// afterLegSealedHook lets a test stop a run between sealing a payer leg and
// closing its send.
var afterLegSealedHook func() error

// CloseSend records the payer leg that closed a send. closeStep, when set,
// rewrites the send's local step in the same transaction once the leg is
// failed or settled: a failed payment counts no spend. A caller that finds a payer leg a stopped run sealed but
// did not record closes its send with it.
func (s *Store) CloseSend(ctx context.Context, dealID, check, leg, status string, closeStep func(json.RawMessage) (json.RawMessage, error)) error {
	send, err := s.SendOf(ctx, dealID, check)
	if err != nil || send == nil {
		return err
	}
	tx, err := s.cfg.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE deal_v1_sends SET leg_digest=? WHERE deal_id=? AND check_digest=?`, leg, dealID, check); err != nil {
		return errors.Join(err, tx.Rollback())
	}
	if (status == LegFailed || status == LegSettled) && closeStep != nil {
		var local string
		if err := tx.QueryRowContext(ctx, `SELECT local FROM deal_v1_events WHERE deal_id=? AND n=?`, dealID, send.N).Scan(&local); err != nil {
			return errors.Join(err, tx.Rollback())
		}
		next, err := closeStep(json.RawMessage(local))
		if err != nil {
			return errors.Join(err, tx.Rollback())
		}
		if _, err := tx.ExecContext(ctx, `UPDATE deal_v1_events SET local=? WHERE deal_id=? AND n=?`, string(next), dealID, send.N); err != nil {
			return errors.Join(err, tx.Rollback())
		}
	}
	return tx.Commit()
}

// noteCheckOffers keeps, for each check among prepared, the offer the deal
// names now. It is written before the check is stored, so no check is held
// without it.
func (s *Store) noteCheckOffers(ctx context.Context, dealID string, prepared []preparedStep) error {
	for _, p := range prepared {
		if p.record == nil || p.record.Block.RecordType != xdealv1.TypeCheck {
			continue
		}
		d, err := s.Deal(ctx, dealID)
		if err != nil || d == nil || d.OfferDigest == "" {
			return err
		}
		if _, err := s.cfg.DB.ExecContext(ctx, `INSERT INTO deal_v1_check_offers (check_digest, offer_digest) VALUES (?, ?) ON CONFLICT(check_digest) DO NOTHING`, p.step.Digest, d.OfferDigest); err != nil {
			return err
		}
	}
	return nil
}

// CheckAgain is what a payment on check answers when the check cannot pay:
// what its card showed, and a yes to it, stand for the offer the deal named
// when it was made. A check with no offer kept, or one whose offer cannot be
// read, pays nothing either. "" is a check of the offer the deal names now.
func (s *Store) CheckAgain(ctx context.Context, dealID, check string) (string, error) {
	var offer string
	err := s.cfg.DB.QueryRowContext(ctx, `SELECT offer_digest FROM deal_v1_check_offers WHERE check_digest=?`, check).Scan(&offer)
	if err != nil {
		return CheckUntiedSentence, nil
	}
	d, err := s.Deal(ctx, dealID)
	if err != nil || d == nil {
		return "", err
	}
	if offer != d.OfferDigest {
		return OtherOfferCheckSentence, nil
	}
	return "", nil
}

// The sentences of CheckAgain.
const (
	OtherOfferCheckSentence = "The offer agreed is not the one this check was made for. Check the payment again. I haven't paid."
	CheckUntiedSentence     = "I can't tell which offer this check was made for. Check the payment again. I haven't paid."
)
