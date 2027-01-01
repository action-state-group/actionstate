// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealcheck"
	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// The local event list of an x-deal-v1 deal (xdealv1-write-path §12) is
// package deal's step list (Store.Steps, Store.SealJournal). A v1 deal's
// journal records hold commitments of the values its checks read (the
// person's verbatim words, the bounds), so the plugin keeps each deal's plain
// events as the steps' local form, in the same dealEvent form a v0 deal
// folds, and runs the unchanged v0 note and check code over them. The store
// writes each step and the record it carries together, so a run that stops
// between the two is finished by the next read. The list never leaves this
// store: no export, bundle, share or disclosure carries it.

// v1JournalTypes maps the v0 record type a dealEvent builds to the x-deal-v1
// journal record of the same body (PROFILE §4: the journal overlay and the
// journey overlay keep v0's bodies). An event whose v0 record is none of these
// has no v1 note form.
var v1JournalTypes = map[string]bool{
	"intent": true, "check": true, "verdict": true, "approval": true,
	"message": true, "claim": true, "evidence": true, "detail_change": true, "agent_move": true,
	"disclosure": true, "counterparty_profile": true,
}

// v1NonceTypes are the journal records whose digest can leave the holder and
// so carry a fresh nonce of their own (PROFILE §5).
var v1NonceTypes = map[string]bool{"check": true, "verdict": true, "approval": true}

// v1NoteKinds are the `deal note --kind` values a v1 deal takes; the rest name
// their v1 verb (v1NoteRefusal).
var v1NoteKinds = map[string]bool{
	"intent": true, "approval": true, "message": true, "claim": true, "evidence": true, "change": true, "disclosure": true,
	"searched": true, "options": true, "recommended": true, "chose": true, "couldnt": true,
}

// v1NoteRefusal is what a note kind with no v1 form says on a v1 deal, naming
// the verb that records it, or the one that will once it exists.
func v1NoteRefusal(kind, dealID string) error {
	head := "deal " + dealID + " is an x-deal-v1 deal: `deal note --kind " + kind + "` "
	switch kind {
	case "act":
		return cli.InputError(head + "has no x-deal-v1 form; an act is recorded with `deal perform`, and a payment with `deal settle`")
	case "payment_received":
		return cli.InputError(head + "has no x-deal-v1 form; what you received is recorded with `deal settle`")
	case "delivered":
		return cli.InputError(head + "has no x-deal-v1 form; it is recorded with `deal perform`")
	case noteKindDispute:
		return cli.InputError(head + "has no x-deal-v1 form; a dispute is recorded with `deal dispute`")
	case noteKindRuling:
		return cli.InputError(head + "has no x-deal-v1 form; a ruling is the adjudicator's own record, in its case book")
	case "acceptance", "platform_approval":
		return cli.InputError(head + "has no x-deal-v1 form; on x-deal-v1 a sale is an agreed offer (`deal agree`), and the other buyers' offers are declined with `deal offer decline`")
	}
	return cli.InputError(head + "has no x-deal-v1 form and is not recorded on this deal")
}

// v1Events reads a v1 deal's local event list in order (Store.Steps, which
// first appends any record a stopped run stored but did not append).
func (s *dealSession) v1Events(ctx context.Context, dealID string) ([]sealedEvent, error) {
	if dealID == s.decides {
		return s.verifiedEvents(ctx, dealID)
	}
	st, err := s.dealStore(ctx)
	if err != nil {
		return nil, err
	}
	steps, err := st.Steps(ctx, dealID)
	if err != nil {
		return nil, libErr(err)
	}
	return v1EventsOf(dealID, steps)
}

// v1StoredEvents reads a v1 deal's local event list in order, as stored,
// writing nothing (Store.StoredSteps).
func (s *dealSession) v1StoredEvents(ctx context.Context, dealID string) ([]sealedEvent, error) {
	st, err := s.dealStore(ctx)
	if err != nil {
		return nil, err
	}
	steps, err := st.StoredSteps(ctx, dealID)
	if err != nil {
		return nil, libErr(err)
	}
	return v1EventsOf(dealID, steps)
}

// v1EventsOf reads the store's steps as this plugin's events. A step written
// without this plugin's local form (by a program that calls package deal
// directly) has none of the values the card reads, so the deal's card is
// refused rather than read short.
func v1EventsOf(dealID string, steps []dealapi.Step) ([]sealedEvent, error) {
	out := make([]sealedEvent, 0, len(steps))
	for _, st := range steps {
		if string(st.Local) == "null" {
			return nil, cli.InputError("deal " + dealID + "'s step " + strconv.FormatInt(st.N, 10) +
				" was written by a program that calls evidencebook's package deal directly, without this command line's local form: its card cannot be read here, so continue the deal with that program")
		}
		var ev dealEvent
		if err := json.Unmarshal(st.Local, &ev); err != nil {
			return nil, fmt.Errorf("%w: deal %s's local event %d: %v", evidencebook.ErrCorrupt, dealID, st.N, err)
		}
		out = append(out, sealedEvent{CapsuleID: v1EventID(dealID, st.N), Digest: st.Digest, Sequence: uint64(st.N), Event: ev})
	}
	return out, nil
}

// v1EventID is a local event's id, which the v0 record builder uses to find
// the event a later one refers to (a verdict's check, an approval's verdict).
// It is 64 lowercase hex, the form of a Capsule id, since the rules checker's
// v0-shaped record chains on it (v1CapsuleWithInput).
func v1EventID(dealID string, n int64) string {
	return digestBytesHex([]byte(fmt.Sprintf("%s/v1/%d", dealID, n)))
}

// sealV1Step is s.seal for a v1 deal: the event is fixed as v0 fixes a step,
// its v0 record is built and rewrapped as the x-deal-v1 journal record of the
// same body, and package deal's writer stores the plain event with the record
// and appends the record to the journal (with a nonce where PROFILE §5 asks
// for one, and deal_id where §3 puts it). The opening has no record: it is
// local.
func (s *dealSession) sealV1Step(ctx context.Context, dealID string, events []sealedEvent, ev dealEvent) (sealedEvent, error) {
	return s.sealV1(ctx, dealID, events, ev, false)
}

// sealV1 is sealV1Step; opening marks the intent the opening carries, which is
// sealed as a plain intent (no journey move), since it repeats the opening's
// own intent and moves nothing: v0's fold then narrows the opening's intent by
// itself, which changes nothing.
func (s *dealSession) sealV1(ctx context.Context, dealID string, events []sealedEvent, ev dealEvent, opening bool) (sealedEvent, error) {
	sealed, err := s.storeV1(ctx, dealID, s.v1Step(dealID, s.withCounterLink(ctx, dealID, events, ev), ev, opening))
	if err != nil {
		return sealedEvent{}, err
	}
	return sealed[0], nil
}

// withCounterLink is events with the refund link of the counter-offer that the
// holder's own agreement accepted beside the opening, for a payment check that
// names a link the deal was not opened on (actionstate#4369). The caller's
// steps are left alone.
func (s *dealSession) withCounterLink(ctx context.Context, dealID string, events []sealedEvent, ev dealEvent) []sealedEvent {
	if ev.Snapshot == nil || ev.Snapshot.Action != "pay" || ev.Snapshot.Terms == nil || len(events) == 0 || events[0].Event.Open == nil {
		return events
	}
	link := ev.Snapshot.Terms.Conditions[refundPolicyCondition]
	if link == "" || link == events[0].Event.Open.Terms.Conditions[refundPolicyCondition] {
		return events
	}
	agreed, _ := s.acceptedCounter(ctx, dealID)
	if agreed == nil {
		return events
	}
	open := *events[0].Event.Open
	open.counterLink = agreed.Conditions[refundPolicyCondition]
	events = slices.Clone(events)
	events[0].Event.Open = &open
	return events
}

// v1PendingStep is a step for package deal's writer and the event it fixed
// once built.
type v1PendingStep struct {
	step dealapi.JournalStep
	ev   *dealEvent
}

func (s *dealSession) v1BuildStep(dealID string, events []sealedEvent, ev dealEvent,
	prepare func(dealapi.StepFacts, *dealEvent), finish func(dealEvent, []byte) (dealapi.StepParts, error)) v1PendingStep {
	fixed := new(dealEvent)
	return v1PendingStep{ev: fixed, step: dealapi.JournalStep{Kind: ev.Kind, Build: func(f dealapi.StepFacts) (dealapi.StepParts, error) {
		e, err := s.fixStep(dealID, events, ev)
		if err != nil {
			return dealapi.StepParts{}, err
		}
		if e.N != f.N || e.Prev != f.Prev {
			return dealapi.StepParts{}, &stepsMovedError{dealID: dealID}
		}
		prepare(f, &e)
		local, err := json.Marshal(e)
		if err != nil {
			return dealapi.StepParts{}, err
		}
		*fixed = e
		return finish(e, local)
	}}}
}

// v1Step fixes ev as v0 fixes a step, at the place and time the store gives
// it, and builds its record: none for the opening or a check's
// counterparty profile, which stay local (an x-deal-v1 counterparty_profile
// record has no member for the payee's fingerprint; only the checker and the
// cross-deal memory read it).
func (s *dealSession) v1Step(dealID string, events []sealedEvent, ev dealEvent, opening bool) v1PendingStep {
	return s.v1BuildStep(dealID, events, ev, func(f dealapi.StepFacts, e *dealEvent) {
		e.At = f.At
		if opening {
			e.Journey = ""
		}
	}, func(e dealEvent, local []byte) (dealapi.StepParts, error) {
		parts := dealapi.StepParts{Local: local}
		if e.Kind != "open" && e.Kind != "counterparty_profile" {
			var err error
			if parts.Record, err = s.v1Record(events, e); err != nil {
				return dealapi.StepParts{}, err
			}
		}
		return parts, nil
	})
}

// v1LocalStep is a step that is local only and names a record sealed
// elsewhere by its digest (a deal-book act, a refund received): ev is fixed
// at the store's place and keeps the act's own time at.
func (s *dealSession) v1LocalStep(dealID string, events []sealedEvent, ev dealEvent, at, digest string) v1PendingStep {
	return s.v1BuildStep(dealID, events, ev, func(_ dealapi.StepFacts, e *dealEvent) { e.At = at },
		func(_ dealEvent, local []byte) (dealapi.StepParts, error) {
			return dealapi.StepParts{Local: local, Digest: digest}, nil
		})
}

// storeV1 stores steps in one batch through package deal's writer
// (Store.SealJournal: one transaction, then the records' appends, and a
// batch whose append failed before any record reached the journal is
// withdrawn) and returns their events.
func (s *dealSession) storeV1(ctx context.Context, dealID string, steps ...v1PendingStep) ([]sealedEvent, error) {
	st, err := s.dealStore(ctx)
	if err != nil {
		return nil, err
	}
	js := make([]dealapi.JournalStep, len(steps))
	for i, p := range steps {
		js[i] = p.step
	}
	sealed, err := st.SealJournal(ctx, dealID, js...)
	if err != nil {
		return nil, libErr(err)
	}
	out := make([]sealedEvent, len(sealed))
	for i, step := range sealed {
		out[i] = sealedEvent{CapsuleID: v1EventID(dealID, step.N), Digest: step.Digest, Sequence: uint64(step.N), Event: *steps[i].ev}
	}
	return out, nil
}

// stepsMovedError is a step refused because other records arrived while it was sealed. It says what is and is not
// recorded and gives no instruction: a rerun is not shown safe for every caller (actionstate#3151).
type stepsMovedError struct {
	dealID string
	// afterRecord: the deal-book record was sealed before the local step that failed.
	afterRecord bool
}

func (e *stepsMovedError) Error() string {
	left := "this step was not recorded."
	if e.afterRecord {
		left = "the record is in your deal book, but the local list of steps was not updated."
	}
	return fmt.Sprintf("%v: deal %s's local events moved while a step was sealed; %s The person decides what to do.", cli.ErrConflict, e.dealID, left)
}

func (e *stepsMovedError) Unwrap() error { return cli.ErrConflict }

// afterRecord is err of a local step written after its deal-book record.
func afterRecord(err error) error {
	var moved *stepsMovedError
	if errors.As(err, &moved) {
		return &stepsMovedError{dealID: moved.dealID, afterRecord: true}
	}
	return err
}

// afterRecordStep is build for a step sealed after its command's deal-book record (a payment proof, which follows
// the leg it proves).
func afterRecordStep(build func(dealapi.StepFacts) (dealapi.StepParts, error)) func(dealapi.StepFacts) (dealapi.StepParts, error) {
	return func(f dealapi.StepFacts) (dealapi.StepParts, error) {
		parts, err := build(f)
		return parts, afterRecord(err)
	}
}

// v1Record builds an event's x-deal-v1 journal record: v0's record builder
// gives the body, and the block is the v1 one.
func (s *dealSession) v1Record(events []sealedEvent, ev dealEvent) (*dealapi.JournalRecord, error) {
	// The v0 record is checked as a v0 step is, before anything is stored:
	// the profile's privacy and wording scans against the deal's local values
	// (checkSealable), so a v1 record never carries what a v0 one may not.
	v0payload, _, err := encodeDealRecord(ev, events, s.dkey)
	if err != nil {
		return nil, err
	}
	if err := checkSealable(v0payload, events, ev); err != nil {
		return nil, err
	}
	record, err := v1RecordOf(events, ev, s.dkey)
	if err != nil {
		return nil, err
	}
	record.Known = knownShopTerms(v0payload, events)
	return record, nil
}

// v1RecordOf is the record v1Record seals, built from the event alone.
func v1RecordOf(events []sealedEvent, ev dealEvent, key []byte) (*dealapi.JournalRecord, error) {
	out, err := v1RecordBody(events, ev, key)
	if err != nil {
		return nil, err
	}
	// The record's nonce, drawn here, where it always was, so a step's draws
	// keep their order.
	if v1NonceTypes[out.RecordType] {
		if out.Nonce, err = xdealv1.NewNonce(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// v1RecordBody is v1RecordOf without the nonce, which draws nothing: what a
// sealed record is compared with.
func v1RecordBody(events []sealedEvent, ev dealEvent, key []byte) (*dealapi.JournalRecord, error) {
	v0, err := buildDealRecord(ev, events, key)
	if err != nil {
		return nil, err
	}
	block, _ := v0["x-deal-v0"].(map[string]interface{})
	body, _ := v0["body"].(map[string]interface{})
	rtype, _ := block["record_type"].(string)
	if !v1JournalTypes[rtype] {
		return nil, cli.InputError("this step has no x-deal-v1 journal record (" + rtype + ")")
	}
	// The block members the record keeps from v0's builder; package deal
	// sets its profile, canonicalization, record type, time and deal_id.
	b := map[string]any{}
	for _, k := range []string{"producer", "commit_alg", "refs", "counterparty"} {
		if v, ok := block[k]; ok {
			b[k] = v
		}
	}
	// A reference to the opening (an evidence record's default `about`) is a
	// reference to the deal's first journal record, its intent: the opening
	// has no record of its own.
	if refs, ok := b["refs"].([]interface{}); ok && len(events) > 1 {
		opening, intent := events[0].Digest, events[1].Digest
		for _, r := range refs {
			if m, ok := r.(map[string]interface{}); ok && m["digest"] == opening {
				m["digest"] = intent
			}
		}
	}
	nb := make(map[string]any, len(body)+1)
	for k, v := range body {
		nb[k] = v
	}
	if rtype == "check" && ev.Snapshot != nil && ev.Snapshot.PaymentRef != "" {
		nb["payment_ref"] = ev.Snapshot.PaymentRef
	}
	// The counterparty's History the rules read, by digest (`deal check
	// --history`): v1's own member beside v0's closed body_verdict.
	if rtype == "verdict" && ev.Check != nil && ev.Check.Rules != nil && ev.Check.Rules.ReceivedHistory != nil {
		nb["received_history"] = ev.Check.Rules.ReceivedHistory
	}
	// What the rules checker read, by the id of the record that holds it
	// (evidencebook#1379): v1's own member, as received_history is.
	if rtype == "verdict" && ev.Check != nil && ev.Check.Rules != nil && ev.Check.Rules.InputID != "" {
		nb["rules_input"] = ev.Check.Rules.InputID
	}
	// The seller a buyer's opening intent names, by commitment only: v1's
	// own member beside v0's closed body_intent (evidencebook#1031).
	if rtype == "intent" && ev.Seller != nil {
		seller, err := sellerMember(ev)
		if err != nil {
			return nil, err
		}
		nb["seller"] = seller
	}
	// The limits of a confirmation are what the x-deal-v1 check tracks, and
	// it tracks no ordered representations: a seller's list stated there
	// would refuse every confirmation.
	if rtype == "approval" {
		if sets, ok := nb["limits"].(map[string]interface{}); ok {
			for _, side := range []string{"previous", "new"} {
				if set, ok := sets[side].(map[string]interface{}); ok {
					delete(set, "ordered_representations")
				}
			}
		}
	}
	return &dealapi.JournalRecord{RecordType: rtype, Block: b, Body: nb}, nil
}

// sellerMember is an opening intent's seller member: the key, and the
// commitments of the name and the domain under the step's nonces.
func sellerMember(ev dealEvent) (map[string]any, error) {
	commit := func(name, text string) (string, error) {
		nonce := ev.Nonces[name]
		if nonce == "" {
			return "", cli.InputError("missing commitment nonce for " + name)
		}
		return dealprofile.CommitText(nonce, text)
	}
	name, err := commit("seller_name", ev.Seller.Name)
	if err != nil {
		return nil, err
	}
	var key any
	if ev.Seller.Key != nil {
		key = *ev.Seller.Key
	}
	m := map[string]any{"key": key, "name_commitment": name}
	if ev.Seller.Domain != "" {
		if m["domain_commitment"], err = commit("seller_domain", ev.Seller.Domain); err != nil {
			return nil, err
		}
	}
	return m, nil
}

// v1OpeningSeller is the seller a buyer's opening intent names, from the
// opening's who: nil when the holder is the seller, or when who gives no
// name. The key is the one the buyer's agreement will name in
// counterparty_key: the offer's signer when the buyer was offered the deal,
// the offer's to when the buyer made it (nil, with no layer, for to null).
func v1OpeningSeller(role string, offer *offerHeld, prop *xdealv1.ProposeBody, who dealWho) *dealSeller {
	if role != xdealv1.RoleBuyer || who.Name == "" {
		return nil
	}
	s := &dealSeller{Name: who.Name, Domain: who.Domain}
	if !offer.Own {
		key := offer.Signer
		s.Key = &key
	} else if prop.To.V != nil {
		key := *prop.To.V
		s.Key = &key
	}
	return s
}

// v1OpeningInput is the first intent note's --opening on a v1 deal: the parts
// of v0's `deal open` input that are not the intent (--input) or the terms
// (the offer's).
type v1OpeningInput struct {
	Type     string       `json:"type"`
	Channel  string       `json:"channel,omitempty"`
	Who      dealWho      `json:"who"`
	Recourse dealRecourse `json:"recourse"`
}

// openV1 seals a v1 deal's opening from the first intent note: the synthetic
// opening, local only, and the journal intent it carries (§12 item 1). The
// party role is the deal's own side; the terms are the offer's.
func (s *dealSession) openV1(ctx context.Context, dealID string, raw, opening []byte) ([]sealedEvent, error) {
	if len(opening) == 0 {
		return nil, cli.InputError("the first intent note on an x-deal-v1 deal opens it: --opening FILE gives the deal's type, who and recourse (the terms are the offer's)")
	}
	var in v1OpeningInput
	if err := cli.DecodeJSONAs("--opening", opening, &in); err != nil {
		return nil, err
	}
	var intentIn dealIntent
	if err := cli.DecodeJSONAs("--input", raw, &intentIn); err != nil {
		return nil, err
	}
	d, err := s.v1DealOf(ctx, dealID)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, cli.InputError("deal " + dealID + " is not an x-deal-v1 deal this profile holds")
	}
	if err := s.notedAccounts(ctx, dealID, nil, &intentIn.Asked); err != nil {
		return nil, err
	}
	role := d.Role
	if intentIn.PartyRole != "" && intentIn.PartyRole != role {
		return nil, cli.InputError("intent.party_role is " + intentIn.PartyRole + ", but this profile is the " + role + " in deal " + dealID)
	}
	intentIn.PartyRole = role
	offer, err := s.offerByDigest(ctx, d.OfferDigest)
	if err != nil {
		return nil, err
	}
	if offer == nil {
		return nil, cli.InputError("deal " + dealID + "'s offer is not held here")
	}
	prop, ok := proposeOf(offer.Record)
	if !ok {
		return nil, fmt.Errorf("%w: deal %s's offer is not an x-deal-v1 offer", evidencebook.ErrCorrupt, dealID)
	}
	open := dealOpen{Type: in.Type, Channel: in.Channel, Intent: intentIn, Who: in.Who, Terms: dealTermsOf(prop.Terms), Recourse: in.Recourse}
	// How a sold item reaches the buyer is the seller's term: a buyer's
	// opening of an offer that states it leaves it to the offer.
	if intentIn.PartyRole != dealRoleSeller {
		open.Terms.Handover = ""
	}
	if err := normalizeOpen(&open); err != nil {
		return nil, err
	}
	if err := open.validate(); err != nil {
		return nil, err
	}
	predicate, err := dealcheck.PinnedMateriality(s.p)
	if err != nil {
		return nil, err
	}
	open.Materiality = predicate.Ref()
	seller := v1OpeningSeller(role, offer, prop, open.Who)
	// The opening and its intent are prepared first and stored together, so
	// a deal never holds an opening without its journal intent.
	opened := s.v1Step(dealID, nil, dealEvent{Kind: "open", Open: &open}, false)
	intent := open.Intent
	// The intent is built after the opening, on the events the opening
	// leaves: its own digest, the digest of its local form.
	var afterOpening []sealedEvent
	first := v1PendingStep{ev: new(dealEvent)}
	first.step = dealapi.JournalStep{Kind: "intent", Build: func(f dealapi.StepFacts) (dealapi.StepParts, error) {
		local, err := json.Marshal(*opened.ev)
		if err != nil {
			return dealapi.StepParts{}, err
		}
		afterOpening = []sealedEvent{{CapsuleID: v1EventID(dealID, opened.ev.N), Digest: digestBytesHex(local), Sequence: uint64(opened.ev.N), Event: *opened.ev}}
		p := s.v1Step(dealID, afterOpening, dealEvent{Kind: "intent", Intent: &intent, Seller: seller}, true)
		parts, err := p.step.Build(f)
		*first.ev = *p.ev
		return parts, err
	}}
	return s.storeV1(ctx, dealID, opened, first)
}

// dealTermsOf maps an offer's terms to the plain terms the v0 checks read.
func dealTermsOf(t dealprofile.Terms) dealTerms {
	out := dealTerms{Item: t.Item, PriceMinor: t.PriceMinor, DepositMinor: t.DepositMinor, Currency: t.Currency,
		When: t.When, Place: t.Place, Handover: t.Handover}
	if t.Quantity != nil {
		out.Quantity = *t.Quantity
	}
	if len(t.Conditions) > 0 {
		out.Conditions = make(map[string]string, len(t.Conditions))
		for k, v := range t.Conditions {
			out.Conditions[k] = v
		}
	}
	return out
}

// useV1Note readies a session for `deal note` on a v1 deal: the deal key, the
// local events, and the opening sealed by the first intent note.
func (s *dealSession) useV1Note(ctx context.Context, dealID, kind string, raw, opening []byte) (events []sealedEvent, opened bool, err error) {
	if !v1NoteKinds[kind] {
		return nil, false, v1NoteRefusal(kind, dealID)
	}
	if _, err := s.requireMigrated(ctx); err != nil {
		return nil, false, err
	}
	if err := s.ensureV1Tables(ctx); err != nil {
		return nil, false, err
	}
	s.dkey = dealprofile.DealKey(s.secret, dealID)
	s.v1 = true
	// An approval answers a check by what the steps say, so they are read
	// verified (actionstate#4319).
	if kind == xdealv1.TypeApproval {
		s.decides = dealID
	}
	if events, err = s.v1Events(ctx, dealID); err != nil {
		return nil, false, err
	}
	if len(events) > 0 {
		return s.withAgreedTotal(ctx, dealID, events), false, nil
	}
	if kind != "intent" {
		return nil, false, cli.InputError("deal " + dealID + " has no intent yet: seal the user's intent first, with `deal note --deal " + dealID + " --kind intent --input FILE`. This first note also needs --opening FILE with the deal's type, who and recourse.")
	}
	events, err = s.openV1(ctx, dealID, raw, opening)
	return events, true, err
}

// v1MemorySteps is every v1 deal's local events of kinds, in deal and step
// order, for the cross-deal counterparty memory. A store that never held a v1
// deal has no table and gives none.
func (s *dealSession) v1MemorySteps(ctx context.Context, kinds []string) ([]indexedStep, error) {
	var name string
	err := s.db.QueryRowContext(ctx, `SELECT name FROM sqlite_master WHERE type='table' AND name='deal_v1_events'`).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT deal_id, n, kind, local, record_digest FROM deal_v1_events ORDER BY deal_id, n`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []indexedStep
	for rows.Next() {
		var st indexedStep
		if err := rows.Scan(&st.DealID, &st.N, &st.Kind, &st.Local, &st.Digest); err != nil {
			return nil, err
		}
		if slices.Contains(kinds, st.Kind) {
			out = append(out, st)
		}
	}
	return out, rows.Err()
}

// unsentOfferDeal is the deal of the offer a `deal offer cancel --unsent` is
// about, or "" when this profile wrote no such offer (the cancellation then
// reports it). The declaration is refused for a deal that is more than an
// offer: one whose state moved on, or that holds an agreement of either side
// (the other side has answered, so the offer was sent).
func (s *dealSession) unsentOfferDeal(ctx context.Context, offerDigest string) (string, error) {
	var dealID, state, own, theirs string
	// An offer written before the deal_v1 table had a row per offer has none:
	// it holds no agreement.
	err := s.db.QueryRowContext(ctx,
		`SELECT s.deal_id, v.state, COALESCE(d.own_agreement_id, ''), COALESCE(d.counterparty_agreement, '') FROM deal_sent s
		 JOIN deal_versions v ON v.deal_id=s.deal_id LEFT JOIN deal_v1 d ON d.deal_id=s.deal_id
		 WHERE s.record_digest=? AND s.kind=?`, offerDigest, xdealv1.TypePropose).Scan(&dealID, &state, &own, &theirs)
	if errors.Is(err, sql.ErrNoRows) {
		// No offer of this digest: the cancellation reports it. An offer whose
		// deal has no state row cannot take the declaration, and must not
		// drop it silently.
		var n int
		if qerr := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM deal_sent WHERE record_digest=? AND kind=?`, offerDigest, xdealv1.TypePropose).Scan(&n); qerr != nil {
			return "", qerr
		}
		if n > 0 {
			return "", cli.InputError("this offer's deal has no state in this store, so --unsent cannot be recorded: cancel it without --unsent")
		}
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if (state != "offered" && state != "cancelled") || own != "" || theirs != "" {
		return "", cli.InputError("this deal is past its offer (" + state + "), so the offer was sent: cancel it without --unsent")
	}
	return dealID, nil
}

// markDealUnsent records the writer's declaration that a deal's offer never
// left the device (`deal offer cancel --unsent`), in deal_unsent, a table of
// capsulectl's own beside the deal store's (created here, so an older store
// gains it with no migration). It is the caller's statement and nothing
// checks it. It is written only after the cancellation was sealed by this
// call, so a cancellation that was already made without the declaration, or
// one this call did not make, never carries it; a run that stopped between
// the two is finished by its re-run, which returns the same cancellation. It
// counts only on a deal whose state is cancelled (v1UnsentDeals).
func (s *dealSession) markDealUnsent(ctx context.Context, dealID string) error {
	if _, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS deal_unsent (deal_id TEXT PRIMARY KEY)`); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO deal_unsent (deal_id) VALUES (?) ON CONFLICT(deal_id) DO NOTHING`, dealID)
	return err
}

// v1UnsentDeals is the set of cancelled v1 deals whose offer its writer
// declared never sent (`deal offer cancel --unsent`, deal_unsent). A marker
// counts only on a deal whose state is cancelled. A store without the table,
// or an older one, gives none: its deals keep counting as dealings.
func (s *dealSession) v1UnsentDeals(ctx context.Context) (map[string]bool, error) {
	var name string
	err := s.db.QueryRowContext(ctx, `SELECT name FROM sqlite_master WHERE type='table' AND name='deal_unsent'`).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT u.deal_id FROM deal_unsent u JOIN deal_versions v ON v.deal_id=u.deal_id WHERE v.state='cancelled'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// digestBytesHex is the SHA-256 of b, hex.
func digestBytesHex(b []byte) string { return gateSHA256Hex(b) }
