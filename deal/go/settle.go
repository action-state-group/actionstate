// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/agent-action-capsule/go/settlement"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// The statuses an observed leg takes (AAC's statuses, less reversed: a
// refund is its own leg).
const (
	LegPending = "pending"
	LegSettled = "settled"
	LegFailed  = "failed"
)

// settleOf is a settle record's body.
func settleOf(r xdealv1.Record) (*xdealv1.SettleBody, bool) {
	switch b := r.Body.(type) {
	case *xdealv1.SettleBody:
		return b, true
	case xdealv1.SettleBody:
		return &b, true
	}
	return nil, false
}

// errRefundMark refuses a mark on a refund: a marked refund would be read as
// the named record the terms' dates hang on (actionstate#3483).
func errRefundMark() error {
	return fieldError("mark", " does not go with a refund: a refund is not a record the terms name")
}

// refundTakesNoMark holds errRefundMark on an encoded record.
func refundTakesNoMark(payload []byte) error {
	rec, err := xdealv1.Decode(payload)
	if err != nil {
		return err
	}
	if b, ok := settleOf(rec); ok && b.Reverses != nil && len(rec.Block.Marks) > 0 {
		return errRefundMark()
	}
	return nil
}

// owedCurrency is the currency of a row whose owed carries an amount.
func owedCurrency(r *xdealv1.Row) (string, bool) {
	var owed struct {
		AmountMinor *int64 `json:"amount_minor"`
		Currency    string `json:"currency"`
	}
	if json.Unmarshal(r.Owed, &owed) != nil || owed.AmountMinor == nil || owed.Currency == "" {
		return "", false
	}
	return owed.Currency, true
}

// paymentRow is the row a leg settles: the one named, or the offer's one
// payment row (a row whose owed carries an amount).
func (a *actDeal) paymentRow(id string) (*xdealv1.Row, string, error) {
	if id != "" {
		r, err := a.row(id)
		if err != nil {
			return nil, "", err
		}
		cur, ok := owedCurrency(r)
		if !ok {
			return nil, "", inputError("row " + id + " owes no amount: a leg settles a payment row")
		}
		return r, cur, nil
	}
	var found *xdealv1.Row
	var cur string
	for i := range a.offer.TermsRows.Rows {
		r := &a.offer.TermsRows.Rows[i]
		if c, ok := owedCurrency(r); ok {
			if found != nil {
				return nil, "", coded(CodeSettleWhichRow, "", "the offer has more than one payment row: name it in the call's Row")
			}
			found, cur = r, c
		}
	}
	if found == nil {
		return nil, "", inputError("the offer of deal " + a.d.DealID + " has no payment row")
	}
	return found, cur, nil
}

// legFor is the leg the holder seals (§13 item 3): payer when its party owes
// the row; with reverses, the mirror of the leg it reverses, which must be a
// settle record of the holder's own book that did not fail.
func (s *Store) legFor(ctx context.Context, a *actDeal, row *xdealv1.Row, reverses string) (string, error) {
	if reverses == "" {
		if row.OwedBy == a.d.Role {
			return xdealv1.LegPayer, nil
		}
		return xdealv1.LegPayee, nil
	}
	var target *xdealv1.SettleBody
	for _, r := range a.book {
		b, ok := settleOf(r)
		if !ok {
			continue
		}
		d, err := xdealv1.Digest(r)
		if err != nil {
			return "", err
		}
		if d == reverses {
			target = b
		}
	}
	if target == nil {
		return "", fieldError("reverses", " must name a settle record of your own deal book: "+reverses+" is not one")
	}
	// A payee leg may be superseded by a later observation of the same
	// payment: the latest ones say whether money moved.
	failed, err := s.chainFailed(ctx, a.d, a.book, reverses)
	if err != nil {
		return "", err
	}
	if failed {
		return "", inputError("leg " + reverses + " failed: no money moved, so there is nothing to refund")
	}
	if target.Leg == xdealv1.LegPayer {
		return xdealv1.LegPayee, nil
	}
	return xdealv1.LegPayer, nil
}

// legChain is the set of digests of the settle records linked to digest by
// supersedes, in either direction: one payment's observations.
func legChain(book []xdealv1.Record, digest string) map[string]bool {
	links := map[string]string{} // record -> the record it supersedes
	for _, r := range book {
		if b, ok := settleOf(r); ok && b.Supersedes != nil {
			if d, err := xdealv1.Digest(r); err == nil {
				links[d] = b.Supersedes.Digest
			}
		}
	}
	chain := map[string]bool{digest: true}
	for changed := true; changed; {
		changed = false
		for from, to := range links {
			if chain[from] != chain[to] {
				chain[from], chain[to], changed = true, true, true
			}
		}
	}
	return chain
}

// chainTips are the places (seq) of the settle records of digest's chain
// that no record supersedes: its latest observations. A chain normally has
// one; a fork (two records superseding one) has several, each still
// standing.
func chainTips(book []xdealv1.Record, digest string) []int {
	chain := legChain(book, digest)
	superseded := map[string]bool{}
	for _, r := range book {
		if b, ok := settleOf(r); ok && b.Supersedes != nil {
			superseded[b.Supersedes.Digest] = true
		}
	}
	var tips []int
	for i, r := range book {
		if d, err := xdealv1.Digest(r); err == nil && chain[d] && !superseded[d] {
			tips = append(tips, i+1)
		}
	}
	return tips
}

// chainFailed says every latest observation of digest's chain failed.
func (s *Store) chainFailed(ctx context.Context, d *Deal, book []xdealv1.Record, digest string) (bool, error) {
	tips := chainTips(book, digest)
	for _, seq := range tips {
		st, err := s.legStatusAt(ctx, d, seq)
		if err != nil {
			return false, err
		}
		if st != LegFailed {
			return false, nil
		}
	}
	return len(tips) > 0, nil
}

// legStatusAt is the status of the settle record at seq of the holder's
// book, from its Capsule's settlement member.
func (s *Store) legStatusAt(ctx context.Context, d *Deal, seq int) (string, error) {
	member, err := s.SettlementAt(ctx, d, seq)
	if err != nil {
		return "", err
	}
	var m struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(member, &m); err != nil {
		return "", errors.Join(evidencebook.ErrCorrupt, errors.New("the settlement member of record "+strconv.Itoa(seq)+": "+err.Error()))
	}
	return m.Status, nil
}

// SettlementAt is the settlement member of the record at place seq of the
// holder's deal book of d: the Capsule carries it, the record does not. Nil
// for a record that carries none.
func (s *Store) SettlementAt(ctx context.Context, d *Deal, seq int) (json.RawMessage, error) {
	book, err := s.cfg.Shelf.Open(ctx, d.OwnLogID)
	if err != nil {
		return nil, err
	}
	rows, err := book.Query(ctx, evidencebook.Filter{FromSeq: uint64(seq), ToSeq: uint64(seq)})
	if err != nil {
		return nil, err
	}
	if len(rows) != 1 {
		return nil, conflictf("the deal book has no record %d", seq)
	}
	stored, err := book.Sealed(ctx, rows[0].RecordID)
	if err != nil {
		return nil, err
	}
	var members map[string]json.RawMessage
	if err := json.Unmarshal(stored.Capsule, &members); err != nil {
		return nil, err
	}
	return members["settlement"], nil
}

// termsRef is the Capsule id of the deal's offer as sent, which carries the
// terms leg every observed leg names (§13 item 3).
func (s *Store) termsRef(ctx context.Context, d *Deal) (string, error) {
	pair, err := s.OfferPair(ctx, d.OfferDigest)
	if err != nil {
		return "", err
	}
	if len(pair) == 0 {
		return "", inputError("this profile does not hold the offer of deal " + d.DealID + " as sent, which a leg names as its terms")
	}
	sent, err := xdealv1.VerifySent(pair, nil)
	if err != nil {
		return "", err
	}
	return sent.CapsuleID, nil
}

// legAmount is minor units of a currency as an AAC amount.
func legAmount(minor int64, currency string) (map[string]any, error) {
	scale, ok := dealprofile.AssetScale(currency)
	if !ok {
		return nil, inputError("currency " + currency + " has no known minor units")
	}
	if minor < 0 {
		return nil, coded(CodeSettleNegative, "", "a leg's amounts are in minor units and are never negative")
	}
	return map[string]any{"value": strconv.FormatInt(minor, 10), "assetCode": currency, "assetScale": scale}, nil
}

// settlementMember builds a leg's settlement member and refuses one AAC's
// structure check fails.
func settlementMember(m map[string]any) (json.RawMessage, error) {
	raw, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	var generic any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&generic); err != nil {
		return nil, err
	}
	if f := settlement.StructureFailures(generic); len(f) > 0 {
		return nil, inputError("the settlement leg fails AAC's structure check: " + strings.Join(f, ", "))
	}
	return raw, nil
}

// sameRecordInput says a book record has the body, marks and counterparty
// class given.
func sameRecordInput(r xdealv1.Record, body xdealv1.Body, marks []string, class string) (bool, error) {
	want, err := json.Marshal(body)
	if err != nil {
		return false, err
	}
	got, err := json.Marshal(r.Body)
	if err != nil {
		return false, err
	}
	return bytes.Equal(got, want) && slices.Equal(r.Block.Marks, marks) && r.CounterpartyClass == class, nil
}

// sameButObservedAt says two settlement members are equal but for their
// observed time.
func sameButObservedAt(a, b json.RawMessage) bool {
	var ma, mb map[string]any
	if json.Unmarshal(a, &ma) != nil || json.Unmarshal(b, &mb) != nil {
		return false
	}
	delete(ma, "observed_at")
	delete(mb, "observed_at")
	ja, _ := json.Marshal(ma)
	jb, _ := json.Marshal(mb)
	return bytes.Equal(ja, jb)
}

// checkPaymentRef holds a payment_ref object to settlement-records-01's
// flat form: a registered type with its value and exactly the qualifiers the
// type names, or x-deal-v1's own merchant order (xdealv1.MerchantOrderType)
// with its order number and the checkout origin in normal form. No value may
// be a card number (evidencebook#771). A payee leg may also name cash
// (xdealv1.CashType), with the value "" and nothing else.
func checkPaymentRef(raw json.RawMessage, emptyOrder, payee bool) (map[string]any, error) {
	bad := func(why string) (map[string]any, error) { return nil, fieldError("payment_ref", " "+why) }
	var ref map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&ref); err != nil || ref == nil {
		return bad("is not a JSON object")
	}
	if dec.Decode(&struct{}{}) != io.EOF {
		return bad("is not one JSON object: something follows it")
	}
	text := func(name string) (string, bool) {
		v, ok := ref[name].(string)
		return v, ok
	}
	typ, _ := text("type")
	value, ok := text("value")
	if typ == xdealv1.CashType {
		switch {
		case !payee:
			return bad("type " + typ + " goes only on what you received")
		case !ok || value != "" || len(ref) != 2:
			return bad("type " + typ + ` has the value "" and no other member`)
		}
		return ref, nil
	}
	// A merchant order may have no order number yet (a pay check made before
	// the checkout showed one) or none at all (a checkout that failed), where
	// the caller says so; every other reference has a value.
	if !ok || (strings.TrimSpace(value) == "" && !(emptyOrder && typ == xdealv1.MerchantOrderType && ok && value == "")) {
		return bad("has no value: the payment's reference")
	}
	if value != strings.TrimSpace(value) {
		return bad("value has spaces around it: give the reference as shown, trimmed")
	}
	if xdealv1.CardLike(value) {
		return bad("value looks like a card number: no card data goes in a payment reference")
	}
	allowed := map[string]bool{"type": true, "value": true}
	if typ == xdealv1.MerchantOrderType {
		origin, _ := text("origin")
		normal, err := xdealv1.NormalOrigin(origin)
		if err != nil {
			return bad("origin " + err.Error())
		}
		if origin != normal {
			return bad("origin " + origin + " is not in normal form: " + normal)
		}
		allowed["origin"] = true
	} else {
		t, ok := settlement.PaymentRefTypes[typ]
		if !ok {
			return bad("type " + typ + " is neither a registered payment_ref type nor " + xdealv1.MerchantOrderType + " (a receipt may also name " + xdealv1.CashType + ")")
		}
		for _, q := range t.Qualifiers {
			if v, ok := text(q); !ok || v == "" {
				return bad("needs " + q + " for " + typ)
			}
			allowed[q] = true
		}
	}
	for name := range ref {
		if !allowed[name] {
			return bad("member " + name + " does not go with " + typ)
		}
	}
	return ref, nil
}

// SettleIn is a leg's input. With Check, it is a payer leg, sealed when
// the rail answers (Status settled or failed), bound to the send
// SendPayment opened on that check: PaymentRef is the reference the leg
// carries, RoutingFee a routing fee paid (nil: none), and CloseStep rewrites
// the send's local step when the payment failed (nil: left as it is).
// Without Check, it is a payee leg:  what the holder received on a payment
// row (Row, or the offer's only payment row), net of any receive fee, and
// the fee taken (both in minor units), the leg's Status (LegPending,
// LegSettled or LegFailed) and its PaymentRef, AAC's flat payment_ref
// object (settlement-records-01). Reverses names a leg of the holder's own
// book this leg refunds; Supersedes an earlier observation of the same
// payment this one replaces. Statements, Marks and RemedyRow are as for
// [PerformIn].
type SettleIn struct {
	Check      string
	RoutingFee *int64
	CloseStep  func(json.RawMessage) (json.RawMessage, error)
	// LegRef, when set on a payer leg, gives the leg's payment_ref from its
	// check and its send, in place of PaymentRef: on most rails the leg
	// carries the reference its send bound. It is called once the send has
	// been found and its amount checked.
	LegRef                    func(check *xdealv1.CheckBody, send *Send) (json.RawMessage, error)
	Row, Reverses, Supersedes string
	// SecondAfter, on cash received, is the payload digest of the recorded
	// leg this payment follows: the person said it is another payment. A
	// repeat of that call returns the leg it sealed. Cash carries no
	// reference, so without it the same money is not recorded again
	// (actionstate#3522).
	SecondAfter string
	// SecondRefundAfter, on a refund received, is the payload digest of the
	// latest refund of the same leg that did not fail: the person said this
	// is another refund of the payment, not that one again. A repeat of that
	// call returns the leg it sealed (actionstate#3591).
	SecondRefundAfter    string
	Status               string
	Received, ReceiveFee int64
	PaymentRef           json.RawMessage
	Statements           []xdealv1.StatementItem
	Marks                []string
	RemedyRow            string
	// Rail is the rail the payment ran on (xdealv1.RailSimulated or a real
	// rail id), sealed on the leg's record; "" leaves it out, as a producer
	// that did not know the rail does (evidencebook#1185).
	Rail string
	// CounterpartyClass is SH §7's counterparty_class, sealed as a top-level
	// member of the buyer's payer leg of a payment: person_agent,
	// business_agent or shop_preauth, the payer's own statement of what kind
	// of party it paid. "" leaves it out, as a producer that cannot tell
	// does, and the deal then reads as lacking it. It goes on no payee leg,
	// refund, remedy or superseding leg, and a deal's records carry it once:
	// a second is refused (evidencebook#1349).
	CounterpartyClass string
	// Before is the caller's own check of the leg (nil: none).
	Before BeforeSeal
	// Proof, on a payee leg of a Lightning payment received, is the
	// payment's preimage with the step that seals it (nil: none). See
	// [PaymentProof].
	Proof *PaymentProof
}

// PaymentProof is the proof of a Lightning payment the holder received: its
// preimage, sealed as a journey evidence record in the holder's journal,
// never on the leg (Steven: "seal the preimage, not the BOLT11", Buzz
// 79b46dfb item 5). The record is journal-only: the leg's Capsule, the pair
// that travels and every bundle are built without it, so the records and
// bundles the deal sends or shows do not carry the preimage. That is a fact
// about those files, not a secrecy claim about the Lightning network, where
// the payer learns the preimage when it pays.
//
// Settle checks the preimage before it seals anything: the leg is a payee
// leg of status settled, not a refund, whose payment_ref is ln.payment_hash,
// and [dealprofile.PreimageMatches] holds. Step builds the evidence step
// (the caller's local form and its journal record, body_evidence with
// received_to and this preimage) once the leg is sealed; Settle refuses a
// record that does not carry the preimage. Run again with the same
// preimage, Settle seals the step only if the journal holds none with it, so
// a run that stopped after the leg finishes the proof.
type PaymentProof struct {
	Preimage string
	Step     func(StepFacts) (StepParts, error)
}

// checkProof refuses a proof the leg cannot carry.
func checkProof(p *PaymentProof, in SettleIn, ref map[string]any) error {
	switch {
	case p.Step == nil:
		return inputError("a payment proof needs the step that seals it")
	case in.Check != "" || in.Reverses != "":
		return fieldError("preimage", " goes with what you received for a payment, not a payment you make or a refund")
	case in.Status != LegSettled:
		return fieldError("preimage", " goes with a settled payment: the preimage whose SHA-256 is the payment hash is the proof of payment, which the payer also holds once it has paid")
	case ref["type"] != "ln.payment_hash":
		return fieldError("preimage", " goes with a payment_ref of type ln.payment_hash")
	}
	if hash, _ := ref["value"].(string); !dealprofile.PreimageMatches(p.Preimage, hash) {
		return fieldError("preimage", " is not this payment's: its SHA-256 is not the payment_ref value")
	}
	return nil
}

// sealProof seals p's evidence step unless the journal already holds one
// with its preimage.
func (s *Store) sealProof(ctx context.Context, dealID string, p *PaymentProof) error {
	// Steps first: it appends a step a stopped run stored and did not append,
	// so the journal below holds a proof such a run began.
	if _, err := s.Steps(ctx, dealID); err != nil {
		return err
	}
	journal, err := s.DealJournal(ctx, dealID)
	if err != nil {
		return err
	}
	for _, r := range journal {
		if e, ok := r.Body.(*dealprofile.EvidenceBody); ok && e.Preimage == p.Preimage {
			return nil
		}
	}
	_, err = s.SealJournal(ctx, dealID, JournalStep{Kind: "evidence", Build: func(f StepFacts) (StepParts, error) {
		parts, err := p.Step(f)
		if err != nil {
			return StepParts{}, err
		}
		if parts.Record == nil || parts.Record.RecordType != xdealv1.TypeEvidence || parts.Record.Body["preimage"] != p.Preimage {
			return StepParts{}, inputError("the proof's step is not an evidence record carrying the preimage")
		}
		return parts, nil
	}})
	return err
}

// Settle seals a payee leg in the holder's deal book of dealID: what it
// received, as a settle record whose Capsule carries the leg as its
// settlement member (draft-mih-agent-settlement-records-01), built from the
// deal and the input: the terms it names are the deal's offer as sent. A
// payee leg rests on no check and is not gated. Called again with the same input, it seals nothing and returns the
// leg already sealed. A leg the holder owes (a payment or a refund it
// makes) is a payer leg: it cites its check (SettleIn.Check) and is sealed
// after SendPayment opened its send (settlePayer).
func (s *Store) Settle(ctx context.Context, dealID string, in SettleIn) (Acted, error) {
	if in.Rail != "" && !xdealv1.ValidRail(in.Rail) {
		return Acted{}, fieldError("rail", " is a lowercase token: simulated, or the id of the rail the payment ran on")
	}
	// SealInBook holds this on every writer; here it refuses before a payer
	// leg's send or check is read.
	if in.Reverses != "" && len(in.Marks) > 0 {
		return Acted{}, errRefundMark()
	}
	if in.CounterpartyClass != "" {
		if !xdealv1.ValidCounterpartyClass(in.CounterpartyClass) {
			return Acted{}, fieldError("counterparty_class", " is person_agent, business_agent or shop_preauth")
		}
		if in.Check == "" || in.Reverses != "" || in.Supersedes != "" || in.RemedyRow != "" {
			return Acted{}, fieldError("counterparty_class", " goes only on the payer leg of a payment: not on what you received, a refund, a remedy or a superseding leg")
		}
	}
	if in.Check != "" {
		if in.Proof != nil {
			return Acted{}, checkProof(in.Proof, in, nil)
		}
		return s.settlePayer(ctx, dealID, in)
	}
	acted, err := s.settlePayee(ctx, dealID, in)
	if err != nil || in.Proof == nil {
		return acted, err
	}
	return acted, s.sealProof(ctx, dealID, in.Proof)
}

// settlePayee is Settle for a payee leg, before its proof.
func (s *Store) settlePayee(ctx context.Context, dealID string, in SettleIn) (Acted, error) {
	a, err := s.loadActDeal(ctx, dealID)
	if err != nil {
		return Acted{}, err
	}
	row, currency, err := a.paymentRow(in.Row)
	if err != nil {
		return Acted{}, err
	}
	leg, err := s.legFor(ctx, a, row, in.Reverses)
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
	body := xdealv1.SettleBody{Leg: leg, Statements: stmts, Rail: in.Rail}
	if in.Reverses != "" {
		r := xdealv1.RefTo(in.Reverses)
		body.Reverses = &r
	}
	if body.RemedyFor, err = a.remedyFor(in.RemedyRow); err != nil {
		return Acted{}, err
	}
	termsRef, err := s.termsRef(ctx, a.d)
	if err != nil {
		return Acted{}, err
	}
	if leg != xdealv1.LegPayee {
		what := "payment"
		if in.Reverses != "" {
			what = "refund"
		}
		return Acted{}, coded(CodeSettlePayer, "", "you owe this "+what+": it is a payer leg, which rests on your check, and this call seals only what you received", what)
	}
	switch in.Status {
	case LegPending, LegSettled, LegFailed:
	default:
		return Acted{}, inputError("a payee leg's status is pending, settled or failed")
	}
	if in.Supersedes != "" {
		ok := false
		for _, r := range a.book {
			if b, isSettle := settleOf(r); isSettle && b.Leg == xdealv1.LegPayee {
				if d, err := xdealv1.Digest(r); err == nil && d == in.Supersedes {
					ok = (b.Reverses == nil) == (body.Reverses == nil) && (b.Reverses == nil || b.Reverses.Digest == body.Reverses.Digest)
				}
			}
		}
		if !ok {
			return Acted{}, fieldError("supersedes", " must name an earlier leg of what you received in your own book, of the same payment")
		}
		r := xdealv1.RefTo(in.Supersedes)
		body.Supersedes = &r
	}
	ref, err := checkPaymentRef(in.PaymentRef, false, true)
	if err != nil {
		return Acted{}, err
	}
	if ref["type"] == xdealv1.CashType && in.Rail != "" {
		return Acted{}, fieldError("rail", " is left out for cash, which runs on no rail and is never simulated")
	}
	if in.Proof != nil {
		if err := checkProof(in.Proof, in, ref); err != nil {
			return Acted{}, err
		}
	}
	received, err := legAmount(in.Received, currency)
	if err != nil {
		return Acted{}, err
	}
	fee, err := legAmount(in.ReceiveFee, currency)
	if err != nil {
		return Acted{}, err
	}
	member, err := settlementMember(map[string]any{"version": settlement.Version, "leg": "payee_observed", "sealer_role": "payee", "terms_ref": termsRef,
		"received": received, "receive_fee": fee, "payment_ref": ref, "status": in.Status, "observed_at": s.nowText()})
	if err != nil {
		return Acted{}, err
	}
	// A settled receipt of new money is the only cash call that needs the
	// person's yes to be repeated: a pending or failed one, a later
	// observation and a refund are retried as any leg is.
	if ref["type"] == xdealv1.CashType && in.Status == LegSettled && in.Supersedes == "" && in.Reverses == "" {
		acted, done, err := s.cashAlready(ctx, a, body, marks, member, in.SecondAfter)
		if err != nil || done {
			return acted, err
		}
	} else if in.SecondAfter != "" {
		return Acted{}, fieldError("second-payment-after", " goes with a settled cash receipt: another payment type's reference tells its payments apart")
	} else if in.SecondRefundAfter == "" {
		if seq, err := s.sealedPayeeLike(ctx, a, body, marks, member); err != nil {
			return Acted{}, err
		} else if seq > 0 {
			if err := s.refuseReplaced(ctx, a, seq); err != nil {
				return Acted{}, err
			}
			acted, err := s.again(ctx, a.d, seq, a.book[seq-1])
			if err == nil && in.Reverses != "" {
				err = s.nameStandingRefund(ctx, a, in.Reverses, &acted)
			}
			return acted, err
		}
	}
	if in.SecondRefundAfter != "" && (in.Reverses == "" || in.Supersedes != "") {
		return Acted{}, fieldError("second-refund-after", " goes with a refund you received that is a new one: it takes --reverses and no --supersedes")
	}
	if in.Reverses != "" && in.Supersedes == "" {
		if in.SecondRefundAfter != "" {
			seq, err := s.refundRecordedAfter(ctx, a, body, marks, member, in.SecondRefundAfter)
			if err != nil {
				return Acted{}, err
			}
			if seq > 0 {
				if err := s.refuseReplaced(ctx, a, seq); err != nil {
					return Acted{}, err
				}
				return s.again(ctx, a.d, seq, a.book[seq-1])
			}
		}
		if err := s.payeeRefundTaken(ctx, a, in.Reverses, in.SecondRefundAfter); err != nil {
			return Acted{}, err
		}
	}
	// A new observation names the latest one of its payment: a leg already
	// superseded is not superseded again (asked only after a re-run of the
	// same observation has been found).
	if in.Supersedes != "" {
		for _, r := range a.book {
			if b, isSettle := settleOf(r); isSettle && b.Supersedes != nil && b.Supersedes.Digest == in.Supersedes {
				return Acted{}, inputError("leg " + in.Supersedes + " is already superseded: a later observation names the latest one of its payment")
			}
		}
	}
	// What the holder received rests on no check: no gate and no
	// authorization hold it.
	return s.sealRecord(ctx, dealID, a.book, BookRecord{Body: body, Marks: marks, Members: map[string]json.RawMessage{"settlement": member}}, in.Before)
}

// sealedPayeeLike is the place of a payee leg an earlier call already
// sealed: the same body and marks, a member equal but for its observed
// time, and no later record stating the same rows. Every candidate is
// compared, not only the first with the same body.
func (s *Store) sealedPayeeLike(ctx context.Context, a *actDeal, body xdealv1.SettleBody, marks []string, member json.RawMessage) (int, error) {
	// A leg nothing replaced answers first. A replaced one is found whatever
	// was stated since, so that its repeat is not sealed anew.
	replaced := 0
	for i, r := range a.book {
		if r.Block.RecordType != xdealv1.TypeSettle {
			continue
		}
		same, err := sameRecordInput(r, body, marks, "")
		if err != nil {
			return 0, err
		}
		if !same {
			continue
		}
		d, err := xdealv1.Digest(r)
		if err != nil {
			return 0, err
		}
		gone := superseder(a.book, d) >= 0
		if !gone && statedAfter(a.book, i, body.Statements) {
			continue
		}
		held, err := s.SettlementAt(ctx, a.d, i+1)
		if err != nil {
			return 0, err
		}
		if !sameButObservedAt(held, member) {
			continue
		}
		if !gone {
			// Two equal refunds are told apart only by the word that named
			// the second: without it the call is the earlier one's repeat.
			if replaced > 0 && body.Reverses != nil {
				return replaced, nil
			}
			return i + 1, nil
		}
		// Of equal refunds the earlier one's repeat is the plain call.
		if replaced == 0 || body.Reverses == nil {
			replaced = i + 1
		}
	}
	return replaced, nil
}

// superseder is the place of the leg that supersedes the record of digest d,
// -1 where none does.
func superseder(book []xdealv1.Record, d string) int {
	return slices.IndexFunc(book, func(r xdealv1.Record) bool {
		b, ok := settleOf(r)
		return ok && b.Supersedes != nil && b.Supersedes.Digest == d
	})
}

// CodeLegReplaced: a repeated observation of a payment was later replaced,
// so it is not answered as a receipt. Args: the status of the latest
// observation of that payment.
const CodeLegReplaced Code = "leg-replaced"

// refuseReplaced refuses a repeat of the payee leg at seq once another leg
// supersedes it, saying what the latest of its chain says.
func (s *Store) refuseReplaced(ctx context.Context, a *actDeal, seq int) error {
	latest := seq
	for {
		d, err := xdealv1.Digest(a.book[latest-1])
		if err != nil {
			return err
		}
		i := superseder(a.book, d)
		if i < 0 {
			break
		}
		latest = i + 1
	}
	if latest == seq {
		return nil
	}
	held, err := s.SettlementAt(ctx, a.d, latest)
	if err != nil {
		return err
	}
	var at struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(held, &at); err != nil {
		return err
	}
	return coded(CodeLegReplaced, "", "Not recorded again: this observation of the payment was already recorded and has since been replaced. The latest one says "+at.Status+".", at.Status)
}

// CodeCashStatement: a repeated cash receipt states something the recorded
// leg does not carry. No Args.
const CodeCashStatement Code = "cash-statement"

// CodeCashCorrected: a confirmed cash receipt is repeated after what it
// recorded was corrected. No Args.
const CodeCashCorrected Code = "cash-corrected"

// CodeCashMark: a repeated cash receipt carries a mark the recorded leg does
// not. Args: the recorded leg's marks joined by NUL ("" for none), the mark
// it lacks, the leg's digest, its currency.
const CodeCashMark Code = "cash-mark"

func quotedMarks(marks []string) string { return `"` + strings.Join(marks, `", "`) + `"` }

// cashAlready decides a settled cash receipt against the same money already
// in the book: a receipt, not a refund, for the same remedy, with an equal
// settlement member but for its observed time. The person is asked about the
// ones no later leg replaced; a call that names the leg it follows is matched
// against all of them, so its repeat finds what it sealed even after that was
// replaced. Statements and marks do not tell two receipts apart. done is false
// when the call seals a new leg.
func (s *Store) cashAlready(ctx context.Context, a *actDeal, body xdealv1.SettleBody, marks []string, member json.RawMessage, after string) (Acted, bool, error) {
	replaced := map[string]bool{}
	for _, r := range a.book {
		if b, isSettle := settleOf(r); isSettle && b.Supersedes != nil {
			replaced[b.Supersedes.Digest] = true
		}
	}
	var seqs []int
	var digests []string
	var times []string
	var live []int // places in the slices above of the legs not replaced
	for i, r := range a.book {
		b, isSettle := settleOf(r)
		if !isSettle || b.Reverses != nil || !reflect.DeepEqual(b.RemedyFor, body.RemedyFor) {
			continue
		}
		held, err := s.SettlementAt(ctx, a.d, i+1)
		if err != nil {
			return Acted{}, false, err
		}
		if !sameButObservedAt(held, member) {
			continue
		}
		d, err := xdealv1.Digest(r)
		if err != nil {
			return Acted{}, false, err
		}
		var at struct {
			ObservedAt string `json:"observed_at"`
		}
		if err := json.Unmarshal(held, &at); err != nil {
			return Acted{}, false, err
		}
		if !replaced[d] {
			live = append(live, len(seqs))
		}
		seqs, digests, times = append(seqs, i+1), append(digests, d), append(times, at.ObservedAt)
	}
	// found is the recorded leg the call answers with: the first after the
	// one it names, else the latest not replaced.
	found := -1
	if len(live) > 0 {
		found = live[len(live)-1]
	}
	if after != "" {
		n := slices.Index(digests, after)
		if n < 0 {
			return Acted{}, false, fieldError("second-payment-after", " names no cash receipt of this amount in your own book")
		}
		if n == len(seqs)-1 {
			return Acted{}, false, nil
		}
		found = n + 1
		if !slices.Contains(live, found) {
			// What that call recorded no longer stands, so its repeat is not
			// answered as a receipt.
			return Acted{}, false, coded(CodeCashCorrected, "", "Not recorded: you already recorded this cash, and that record was later corrected. If this is another payment, say so.")
		}
	}
	if found < 0 {
		// Every record of this cash was replaced: the same call again is not
		// a new receipt.
		if len(seqs) > 0 && after == "" {
			return Acted{}, false, coded(CodeCashCorrected, "", "Not recorded: you already recorded this cash, and that record was later corrected. If this is another payment, say so; it is then recorded with --second-payment-after "+digests[len(digests)-1]+".")
		}
		return Acted{}, false, nil
	}
	rec := a.book[seqs[found]-1]
	// Nothing the call says is dropped: what the recorded leg does not carry
	// is refused, not silently left out.
	held, _ := settleOf(rec)
	for _, st := range body.Statements {
		if !slices.ContainsFunc(held.Statements, func(h xdealv1.StatementItem) bool { return reflect.DeepEqual(h, st) }) {
			return Acted{}, false, coded(CodeCashStatement, "", "Not recorded: this cash is already on the deal. Your statement about it was not added. If you want it added, say so. Say how the row went with Store.Statement.")
		}
	}
	if i := slices.IndexFunc(marks, func(m string) bool { return !slices.Contains(rec.Block.Marks, m) }); i >= 0 {
		d, err := xdealv1.Digest(rec)
		if err != nil {
			return Acted{}, false, err
		}
		var got struct {
			Received struct {
				AssetCode string `json:"assetCode"`
			} `json:"received"`
		}
		if err := json.Unmarshal(member, &got); err != nil {
			return Acted{}, false, err
		}
		said := "with no mark. The mark " + quotedMarks(marks[i:i+1]) + " was not added. If you want it added, or this is another payment, say so."
		if len(rec.Block.Marks) > 0 {
			said = "marked " + quotedMarks(rec.Block.Marks) + ". The mark was not changed to " + quotedMarks(marks[i:i+1]) + ". If you want the mark changed, or this is another payment, say so."
		}
		return Acted{}, false, coded(CodeCashMark, "", "Not recorded: this cash is already on the deal, "+said+" To change the mark, record the payment again superseding "+d+".",
			strings.Join(rec.Block.Marks, "\x00"), marks[i], d, got.Received.AssetCode)
	}
	acted, err := s.again(ctx, a.d, seqs[found], rec)
	if err == nil && after == "" {
		// The yes names the last leg of this money, replaced or not: the call
		// that follows it seals a new one.
		acted.CashRecorded = &CashRecorded{Count: len(live), ObservedAt: times[found], Digest: digests[len(digests)-1]}
	}
	return acted, true, err
}

// refundLeg is one refund of a leg: the place of its first observation and
// the digest of its latest one.
type refundLeg struct {
	at     int
	latest string
	seen   int // the book index of latest
}

// standingRefunds is the refunds of target's payment, in the holder's book,
// that did not fail at their latest observation, in the order first recorded.
// side is the leg the holder's refunds are: payee for one received, payer for
// one paid back.
func (s *Store) standingRefunds(ctx context.Context, a *actDeal, target, side string) ([]refundLeg, error) {
	chain := legChain(a.book, target)
	var out []refundLeg
	for i, r := range a.book {
		b, ok := settleOf(r)
		if !ok || b.Leg != side || b.Reverses == nil || b.Supersedes != nil || !chain[b.Reverses.Digest] {
			continue
		}
		d, err := xdealv1.Digest(r)
		if err != nil {
			return nil, err
		}
		if failed, err := s.chainFailed(ctx, a.d, a.book, d); err != nil {
			return nil, err
		} else if failed {
			continue
		}
		latest, seen := d, i
		for j := i + 1; j < len(a.book); j++ {
			if b, ok := settleOf(a.book[j]); ok && b.Supersedes != nil && b.Supersedes.Digest == latest {
				if latest, err = xdealv1.Digest(a.book[j]); err != nil {
					return nil, err
				}
				seen = j
			}
		}
		out = append(out, refundLeg{at: i, latest: latest, seen: seen})
	}
	return out, nil
}

// CodeSettleSecondRefund: a refund of a leg that a sealed refund already
// stands for. Args: the leg's digest; that refund's latest observation,
// which [SettleIn.SecondRefundAfter] names once the person says this is
// another one; and, for telling the person which refund is recorded, its
// amount in minor units, its currency and when it was observed; and the side
// refused, "payee" for a refund received and "payer" for one paid back.
const CodeSettleSecondRefund Code = "settle-second-refund"

// refundTaken refuses a second refund of a leg unless after names the latest
// refund of it that stands: the person's word that this is another one.
func (s *Store) refundTaken(ctx context.Context, a *actDeal, standing []refundLeg, side, target, after string) error {
	if len(standing) == 0 {
		if after != "" {
			return fieldError("second-refund-after", " names no refund of this leg that stands")
		}
		return nil
	}
	last := standing[len(standing)-1].latest
	if after == last {
		return nil
	}
	held, err := s.SettlementAt(ctx, a.d, standing[len(standing)-1].seen+1)
	if err != nil {
		return err
	}
	type amount struct {
		Value     string `json:"value"`
		AssetCode string `json:"assetCode"`
	}
	var on struct {
		Received   *amount `json:"received"`
		Amount     *amount `json:"amount"`
		ObservedAt string  `json:"observed_at"`
	}
	if err := json.Unmarshal(held, &on); err != nil {
		return err
	}
	sum := on.Received
	if sum == nil {
		sum = on.Amount
	}
	if sum == nil {
		sum = &amount{}
	}
	same := "a later observation of that refund names it in Supersedes"
	if side == "payer" {
		same = "that refund is already recorded, so do not send it again"
	}
	return coded(CodeSettleSecondRefund, "", "leg "+target+" is already refunded: "+same+", and a failed refund leaves the leg free to refund again. Another refund of it names "+last+" in SecondRefundAfter", target, last, sum.Value, sum.AssetCode, on.ObservedAt, side)
}

// payeeRefundTaken refuses a refund received of a leg that is already being
// refunded, unless after says this is another one. A later observation of a
// refund names it with Supersedes instead.
func (s *Store) payeeRefundTaken(ctx context.Context, a *actDeal, target, after string) error {
	standing, err := s.standingRefunds(ctx, a, target, xdealv1.LegPayee)
	if err != nil {
		return err
	}
	return s.refundTaken(ctx, a, standing, "payee", target, after)
}

// refundRecordedAfter is the place of the refund an earlier call with the
// same after sealed: a refund stating what this call states, recorded when
// after was the latest refund that stood. That is read from the book as it
// was before the record, so what was replaced or failed since changes
// nothing. 0 when there is none.
func (s *Store) refundRecordedAfter(ctx context.Context, a *actDeal, body xdealv1.SettleBody, marks []string, member json.RawMessage, after string) (int, error) {
	if body.Reverses == nil {
		return 0, nil
	}
	chain := legChain(a.book, body.Reverses.Digest)
	for i, r := range a.book {
		b, ok := settleOf(r)
		if !ok || b.Leg != xdealv1.LegPayee || b.Supersedes != nil || b.Reverses == nil || !chain[b.Reverses.Digest] {
			continue
		}
		same, err := sameRecordInput(r, body, marks, "")
		if err != nil {
			return 0, err
		}
		if !same {
			continue
		}
		held, err := s.SettlementAt(ctx, a.d, i+1)
		if err != nil {
			return 0, err
		}
		if !sameButObservedAt(held, member) {
			continue
		}
		then := *a
		then.book = a.book[:i]
		standing, err := s.standingRefunds(ctx, &then, body.Reverses.Digest, xdealv1.LegPayee)
		if err != nil {
			return 0, err
		}
		if len(standing) > 0 && standing[len(standing)-1].latest == after {
			return i + 1, nil
		}
	}
	return 0, nil
}

// nameStandingRefund sets on an answer that repeats a recorded refund the
// value a call names to record another one.
func (s *Store) nameStandingRefund(ctx context.Context, a *actDeal, target string, acted *Acted) error {
	standing, err := s.standingRefunds(ctx, a, target, xdealv1.LegPayee)
	if err != nil || len(standing) == 0 {
		return err
	}
	acted.RefundAfter = standing[len(standing)-1].latest
	return nil
}
