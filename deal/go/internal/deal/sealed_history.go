// SPDX-License-Identifier: Apache-2.0

// What a check or a settle reads of the offer and agreement, the admission,
// earlier payments, refunds and every other deal is held to what was sealed,
// once, for every reader (actionstate#4319).
//
// A deal whose steps do not all match is unconfirmed: nothing in it is read
// as the person having dealt with a shop before. A payment is counted with
// the values its sealed "payment sent" record commits to, never the store's
// own, and one whose values cannot be shown stops a payment that a running
// total needs.

package deal

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

const paymentSentSource = "payment_sent"

// sealedPayment is a payment as its "payment sent" record commits to it.
type sealedPayment struct {
	dealID   string
	n        int64 // the act step
	recordID string
	at       time.Time
	seq      uint64 // the "payment sent" record's place in the journal

	check, action, currency, refType, ref string
	amount                                int64

	// differs is that the store's own values are not these.
	differs bool
}

func (p *sealedPayment) act(authorizedBy string) *dealAct {
	a := &dealAct{Action: p.action, Currency: p.currency, AmountMinor: &p.amount, Reference: p.ref, AuthorizedBy: authorizedBy}
	if p.action == "pay" {
		a.Direction = "out"
	}
	return a
}

// unshownPayment is a payment whose values cannot be shown from what is
// sealed. at is zero when nothing sealed says when it was made.
type unshownPayment struct {
	dealID, recordID string
	missing          bool
	at               time.Time
	// sealedChanged is that the payment's sealed record was itself changed,
	// which does not end with the total's period.
	sealedChanged bool
}

// sealedDeal is what one deal's steps are worth to a later payment.
type sealedDeal struct {
	// confirmed is that every step matches what was sealed.
	confirmed bool
	// payments are those the sealed records show, unshown those they cannot.
	payments []*sealedPayment
	unshown  []unshownPayment
	// refundAltered is a recorded refund that returns more than was received.
	refundAltered string
	// unsealed is an act step that stands on no record of its own.
	unsealed string
}

type storedSend struct {
	check, currency, refType, ref, refJSON, leg string
	n, amount                                   int64
}

func (s *dealSession) tableExists(ctx context.Context, name string) (bool, error) {
	var found string
	err := s.db.QueryRowContext(ctx, `SELECT name FROM sqlite_master WHERE type='table' AND name=?`, name).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func (s *dealSession) allSteps(ctx context.Context) (_ map[string][]storedStep, err error) {
	out := map[string][]storedStep{}
	if ok, err := s.tableExists(ctx, "deal_v1_events"); !ok {
		return out, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT deal_id, n, kind, local, record_digest, payload FROM deal_v1_events ORDER BY deal_id, n`)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var id string
		var st storedStep
		var n any
		if err := rows.Scan(&id, &n, &st.kind, &st.local, &st.digest, &st.pending); err != nil {
			return nil, err
		}
		st.n = storedInt(n)
		out[id] = append(out[id], st)
	}
	return out, rows.Err()
}

// storedInt is an integer column's value, -1 where it holds none.
func storedInt(v any) int64 {
	if n, ok := v.(int64); ok {
		return n
	}
	return -1
}

func (s *dealSession) allSends(ctx context.Context) (_ map[string][]storedSend, err error) {
	out := map[string][]storedSend{}
	if ok, err := s.tableExists(ctx, "deal_v1_sends"); !ok {
		return out, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT deal_id, check_digest, event_n, amount_minor, currency, ref_type, ref_value, ref_json, leg_digest FROM deal_v1_sends`)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var id string
		var r storedSend
		var n, amount any
		if err := rows.Scan(&id, &r.check, &n, &amount, &r.currency, &r.refType, &r.ref, &r.refJSON, &r.leg); err != nil {
			return nil, err
		}
		// A column that holds no number is its own deal's fault: the value
		// matches nothing sealed, and no other deal's read stops on it.
		r.n, r.amount = storedInt(n), storedInt(amount)
		out[id] = append(out[id], r)
	}
	return out, rows.Err()
}

type sentBody struct {
	Source     string `json:"source"`
	Commitment string `json:"detail_commitment"`
}

// paymentSentBody is the body of a "payment sent" record, false for any other.
func paymentSentBody(r sealedRecord) (sentBody, time.Time, bool) {
	var v struct {
		Block struct {
			At string `json:"at"`
		} `json:"x-deal-v1"`
		Body sentBody `json:"body"`
	}
	if r.recordType != xdealv1.TypeEvidence || json.Unmarshal(r.content, &v) != nil || v.Body.Source != paymentSentSource {
		return sentBody{}, time.Time{}, false
	}
	at, err := time.Parse(time.RFC3339, v.Block.At)
	return v.Body, at, err == nil
}

// historyRead is one read of the store: the journal, every deal's steps and
// sends, and each deal's verdict.
type historyRead struct {
	journal map[string]sealedRecord
	steps   map[string][]storedStep
	sends   map[string][]storedSend
	named   map[string]bool
}

func (s *dealSession) readHistory(ctx context.Context) (*historyRead, error) {
	h := &historyRead{named: map[string]bool{}}
	var err error
	if h.steps, err = s.allSteps(ctx); err != nil {
		return nil, err
	}
	if h.sends, err = s.allSends(ctx); err != nil {
		return nil, err
	}
	if h.journal, err = s.sealedJournal(ctx); err != nil {
		// A store of v0 deals only has no journal to read, and nothing
		// here to compare with it.
		if len(h.steps) == 0 && len(h.sends) == 0 {
			return h, nil
		}
		// A shelf that never had a journal has sealed nothing: every step
		// is then one that cannot be shown.
		if !errors.Is(err, evidencebook.ErrInvalid) {
			return nil, err
		}
		h.journal = map[string]sealedRecord{}
	}
	for _, steps := range h.steps {
		for _, st := range steps {
			h.named[st.digest] = true
		}
	}
	return h, nil
}

// withPending gives the journal the records a stopped run stored and has not
// appended, as the deal in hand is verified with them.
func (h *historyRead) withPending(dealID string) {
	steps := h.steps[dealID]
	held := func(st storedStep) bool { _, ok := h.journal[st.digest]; return ok }
	var pending []storedStep
	for i, st := range steps {
		if len(st.pending) > 0 && !held(st) && digestBytesHex(st.pending) == st.digest && !slices.ContainsFunc(steps[i+1:], held) {
			pending = append(pending, st)
		}
	}
	for _, st := range pending {
		rec := sealedRecord{id: v1EventID(dealID, st.n), content: st.pending}
		if d, err := xdealv1.Decode(st.pending); err == nil {
			rec.dealID, rec.recordType = d.Block.DealID, d.Block.RecordType
		}
		h.journal[st.digest] = rec
	}
}

// sealedDeals is every deal of the store held to the sealed records.
func (s *dealSession) sealedDeals(ctx context.Context) (map[string]*sealedDeal, error) {
	out := map[string]*sealedDeal{}
	if s.shelf == nil {
		return out, nil
	}
	h, err := s.readHistory(ctx)
	if err != nil {
		return nil, err
	}
	ids := map[string]bool{}
	for id := range h.steps {
		ids[id] = true
	}
	for id := range h.sends {
		ids[id] = true
	}
	for digest, r := range h.journal {
		if _, _, sent := paymentSentBody(r); sent && !h.named[digest] && r.dealID != "" {
			ids[r.dealID] = true
		}
	}
	for _, id := range slices.Sorted(maps.Keys(ids)) {
		d, err := s.sealedDealOf(ctx, id, h)
		if err != nil {
			return nil, err
		}
		out[id] = d
	}
	return out, nil
}

// programDeal is a deal a program calling package deal wrote: its steps have
// no local form, and no command reads them. One with a payment sent from this
// store is not one, whatever its steps have come to say.
func (h *historyRead) programDeal(dealID string) bool {
	steps := h.steps[dealID]
	return len(steps) > 0 && len(h.sends[dealID]) == 0 && !h.paymentRecorded(dealID) &&
		!slices.ContainsFunc(steps, func(st storedStep) bool { return st.local != "null" || st.kind == "open" })
}

// paymentRecorded is that the journal holds a "payment sent" record of the deal.
func (h *historyRead) paymentRecorded(dealID string) bool {
	for _, r := range h.journal {
		if _, _, sent := paymentSentBody(r); sent && r.dealID == dealID {
			return true
		}
	}
	return false
}

func (s *dealSession) sealedDealOf(ctx context.Context, dealID string, h *historyRead) (*sealedDeal, error) {
	steps := h.steps[dealID]
	d := &sealedDeal{}
	if h.programDeal(dealID) {
		return d, nil
	}
	h.withPending(dealID)
	if len(steps) >= 2 {
		intent, ok := h.journal[steps[1].digest]
		d.confirmed = ok && intent.content != nil && !slices.ContainsFunc(steps, func(st storedStep) bool { return st.local == "null" })
	}
	if d.confirmed {
		uncompared := s.uncompared
		s.uncompared = nil
		_, verr := s.verifySteps(ctx, dealID, steps, h.journal)
		d.confirmed = verr == nil && len(s.uncompared) == 0
		s.uncompared = uncompared
	}
	if err := s.sealedPayments(ctx, dealID, h, d); err != nil {
		return nil, err
	}
	for digest, r := range h.journal {
		if r.dealID == dealID && !h.named[digest] && v1JournalTypes[r.recordType] {
			d.confirmed = false
		}
	}
	d.confirmed = d.confirmed && len(d.unshown) == 0 && d.refundAltered == "" && d.unsealed == "" &&
		!slices.ContainsFunc(d.payments, func(p *sealedPayment) bool { return p.differs })
	return d, nil
}

// stepEvent is a step's local event, nil when it cannot be read.
func stepEvent(st storedStep) *dealEvent {
	var ev dealEvent
	if json.Unmarshal([]byte(st.local), &ev) != nil {
		return nil
	}
	return &ev
}

// sealedPayments fills d's payments and checks its other acts.
func (s *dealSession) sealedPayments(ctx context.Context, dealID string, h *historyRead, d *sealedDeal) error {
	steps := h.steps[dealID]
	sends := h.sends[dealID]
	events := map[string]*dealEvent{}
	digests := map[string]string{} // step id -> record digest
	for _, st := range steps {
		digests[v1EventID(dealID, st.n)] = st.digest
		if ev := stepEvent(st); ev != nil {
			events[v1EventID(dealID, st.n)] = ev
		}
	}
	sendAt := func(n int64) *storedSend {
		if i := slices.IndexFunc(sends, func(r storedSend) bool { return r.n == n }); i >= 0 {
			return &sends[i]
		}
		return nil
	}
	shown := map[string]bool{} // "payment sent" records a step names
	sentSteps := map[int64]bool{}
	var refunds []storedStep
	used := map[string]bool{} // record digests an act step has taken
	var own map[string]bool   // the deal's own acts that no send covers
	for _, st := range steps {
		ev := events[v1EventID(dealID, st.n)]
		if st.digest != "" && (st.kind == "act" || ev != nil && ev.Kind == "act") {
			// One record is one act: a step that takes it again is none.
			if used[st.digest] {
				d.unsealed = v1EventID(dealID, st.n)
				continue
			}
			used[st.digest] = true
		}
		r, held := h.journal[st.digest]
		_, at, sent := paymentSentBody(r)
		row := sendAt(st.n)
		// A removed act's record no longer says whether it was a payment.
		removed := held && r.err == nil && r.content == nil && (st.kind == "act" || ev != nil && ev.Kind == "act")
		if !sent && row == nil && !removed {
			// An act with no send: a perform, a refund received, or none.
			switch {
			case st.kind != "act" && (ev == nil || ev.Kind != "act"):
			case ev == nil || ev.Act == nil:
				d.confirmed = false
			case ev.Act.Reverses != "":
				refunds = append(refunds, st)
			case ev.Act.AmountMinor != nil:
				if own == nil {
					own = s.unsentActs(ctx, dealID)
				}
				if !own[st.digest] {
					d.unsealed = v1EventID(dealID, st.n)
				}
			}
			continue
		}
		sentSteps[st.n] = true
		u := unshownPayment{dealID: dealID, recordID: v1EventID(dealID, st.n), at: at}
		if held {
			u.recordID = r.id
			if t, err := time.Parse(time.RFC3339Nano, r.committed); err == nil {
				u.at = t
			}
		}
		switch {
		case !held:
			u.missing = true
		case r.err != nil:
			u.missing, u.sealedChanged = !r.changed, r.changed
		case r.content == nil:
			u.missing = true
		default:
			shown[st.digest] = true
			if p := provenPayment(dealID, st, ev, row, r, h.journal); p != nil {
				p.differs = p.differs || paymentDiffers(p, ev, row, events, digests)
				// A closed send's act counts no amount just where the sealed
				// record says the payment failed.
				if !p.differs && (ev.Act.AmountMinor == nil || row.leg != "") {
					p.differs = (ev.Act.AmountMinor == nil) != s.sealedFailed(ctx, dealID, p.check)
				}
				p.seq = r.seq
				d.payments = append(d.payments, p)
				continue
			}
		}
		d.unshown = append(d.unshown, u)
	}
	// A payment sent whose step is gone, or a send with neither.
	for digest, r := range h.journal {
		if _, at, sent := paymentSentBody(r); sent && r.dealID == dealID && !shown[digest] && !h.named[digest] {
			d.unshown = append(d.unshown, unshownPayment{dealID: dealID, recordID: r.id, at: at})
		}
	}
	for _, row := range sends {
		if !sentSteps[row.n] && !slices.ContainsFunc(steps, func(st storedStep) bool { return st.n == row.n }) && len(d.unshown) == 0 {
			d.unshown = append(d.unshown, unshownPayment{dealID: dealID, recordID: v1EventID(dealID, row.n), missing: true})
		}
	}
	return s.sealedRefunds(ctx, dealID, d, refunds, events)
}

// unsentActs are the record digests of the deal's own sealed acts that are no
// payment sent: a perform, and what was received.
func (s *dealSession) unsentActs(ctx context.Context, dealID string) map[string]bool {
	out := map[string]bool{}
	d, err := s.v1DealOf(ctx, dealID)
	if err != nil || d == nil {
		return out
	}
	book, err := s.ownBookV1(ctx, d)
	if err != nil {
		return out
	}
	for _, r := range v1Acts(book) {
		if b, ok := settleOf(r); ok && b.Leg == xdealv1.LegPayer && b.Check != nil {
			continue
		}
		if digest, err := xdealv1.Digest(r); err == nil {
			out[digest] = true
		}
	}
	return out
}

// provenPayment is the payment the "payment sent" record r commits to, tried
// against every value the store and the sealed records hold, or nil.
func provenPayment(dealID string, st storedStep, ev *dealEvent, row *storedSend, r sealedRecord, journal map[string]sealedRecord) *sealedPayment {
	body, at, ok := paymentSentBody(r)
	if !ok || ev == nil || ev.Act == nil || ev.Nonces["sent"] == "" {
		return nil
	}
	type checked struct {
		action, currency string
		amounts          []int64
	}
	checks := map[string]checked{}
	for digest, c := range journal {
		if c.dealID != dealID || c.recordType != xdealv1.TypeCheck {
			continue
		}
		var v struct {
			Body struct {
				Action     string `json:"action"`
				Currency   string `json:"currency"`
				Amount     *int64 `json:"amount_minor"`
				Authorized *int64 `json:"authorized_max_minor"`
			} `json:"body"`
		}
		if json.Unmarshal(c.content, &v) != nil {
			continue
		}
		got := checked{action: v.Body.Action, currency: v.Body.Currency}
		for _, a := range []*int64{v.Body.Amount, v.Body.Authorized} {
			if a != nil {
				got.amounts = append(got.amounts, *a)
			}
		}
		checks[digest] = got
	}
	var amounts []int64
	currencies := []string{ev.Act.Currency}
	refs := []string{ev.Act.Reference, ""}
	var refTypes, digests []string
	if ev.Act.AmountMinor != nil {
		amounts = append(amounts, *ev.Act.AmountMinor)
	}
	if row != nil {
		amounts = append(amounts, row.amount)
		currencies = append(currencies, row.currency)
		refs = append(refs, row.ref)
		refTypes = append(refTypes, row.refType)
		digests = append(digests, row.check)
	}
	for digest, c := range checks {
		digests = append(digests, digest)
		amounts = append(amounts, c.amounts...)
		currencies = append(currencies, c.currency)
	}
	for _, check := range distinct(digests) {
		for _, amount := range distinct(amounts) {
			for _, currency := range distinct(currencies) {
				for _, refType := range distinct(refTypes) {
					for _, ref := range distinct(refs) {
						text, err := json.Marshal(map[string]any{"check": check, "amount_minor": amount, "currency": currency, "ref_type": refType, "ref": ref})
						if err != nil {
							return nil
						}
						if c, err := dealprofile.CommitText(ev.Nonces["sent"], string(text)); err != nil || c != body.Commitment {
							continue
						}
						action := cli.FirstNonEmpty(checks[check].action, "pay")
						return &sealedPayment{dealID: dealID, n: st.n, recordID: r.id, at: at, check: check, action: action,
							currency: currency, refType: refType, ref: ref, amount: amount}
					}
				}
			}
		}
	}
	return nil
}

func distinct[T comparable](in []T) []T {
	var out []T
	for _, v := range in {
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

// paymentDiffers is that the act, the send or the approval the store holds is
// not the sealed payment's. The send's other reference members (network,
// method, debtor_agent, origin) are sealed nowhere before the rail answers
// and are not compared.
func paymentDiffers(p *sealedPayment, ev *dealEvent, row *storedSend, events map[string]*dealEvent, digests map[string]string) bool {
	a := ev.Act
	if ev.At != p.at.Format(time.RFC3339) || a.Action != p.action || a.Currency != p.currency || a.Reference != p.ref || a.Reverses != "" {
		return true
	}
	// A failed payment's act counts no amount and has no direction; the caller
	// holds that to the sealed result, which a stopped run may have sealed
	// without closing its send.
	if a.AmountMinor != nil && (*a.AmountMinor != p.amount || (p.action == "pay") != (a.Direction == "out")) {
		return true
	}
	if a.AmountMinor == nil && (a.Direction != "" || row == nil) {
		return true
	}
	if row == nil || row.check != p.check || row.amount != p.amount || row.currency != p.currency || row.refType != p.refType || row.ref != p.ref {
		return true
	}
	var ref struct {
		Type  string `json:"type"`
		Value string `json:"value"`
	}
	if json.Unmarshal([]byte(row.refJSON), &ref) != nil || ref.Type != p.refType || ref.Value != p.ref {
		return true
	}
	// The act rests on a yes to the check the payment was sent on.
	ofThisCheck := func(id string) bool {
		verdict := events[id]
		if verdict != nil && verdict.Approval != nil {
			verdict = events[verdict.Approval.Check]
		}
		return verdict != nil && verdict.Check != nil && digests[verdict.Check.Snapshot] == p.check
	}
	if a.AuthorizedBy == "" {
		// Taken out, the payment would leave the history: a yes to its
		// check says there was one to cite.
		for id, e := range events {
			if e.Approval != nil && e.Approval.Proceed && ofThisCheck(id) {
				return true
			}
		}
		return false
	}
	return !ofThisCheck(a.AuthorizedBy)
}

// sealedRefunds holds each recorded refund received to the sealed leg it
// credits: it returns at most what that leg received, and all of a payment's
// refunds together at most what was paid, as creditRefund counts them.
func (s *dealSession) sealedRefunds(ctx context.Context, dealID string, d *sealedDeal, refunds []storedStep, events map[string]*dealEvent) error {
	if len(refunds) == 0 {
		return nil
	}
	v1, err := s.v1DealOf(ctx, dealID)
	if err != nil || v1 == nil {
		return err
	}
	book, err := s.ownBookV1(ctx, v1)
	if err != nil {
		// A book that cannot be read shows no refund.
		d.refundAltered = v1EventID(dealID, refunds[0].n)
		return nil //nolint:nilerr
	}
	received := map[string]int64{}
	observed := map[string]string{} // record -> the record it supersedes
	for _, r := range book {
		b, ok := settleOf(r)
		if ok && b.Supersedes != nil {
			digest, err := xdealv1.Digest(r)
			if err != nil {
				return err
			}
			observed[digest] = b.Supersedes.Digest
		}
		if !ok || b.Leg != xdealv1.LegPayee || b.Reverses == nil {
			continue
		}
		digest, err := xdealv1.Digest(r)
		if err != nil {
			return err
		}
		member, err := s.ownSettleMember(ctx, v1, int(r.Block.Seq))
		if err != nil {
			return err
		}
		var m struct {
			Status   string `json:"status"`
			Received struct {
				Value string `json:"value"`
			} `json:"received"`
		}
		var n int64
		if json.Unmarshal(member, &m) == nil && m.Status == legSettled && json.Unmarshal([]byte(m.Received.Value), &n) == nil {
			received[digest] = n
		}
	}
	returned := map[string]int64{}
	credited := map[string]bool{} // observations of a refund already counted
	for _, st := range refunds {
		// One credit for all of a refund's observations, as creditRefund has it.
		again := false
		for digest := st.digest; digest != ""; digest = observed[digest] {
			again = again || credited[digest]
			credited[digest] = true
		}
		if again {
			d.refundAltered = v1EventID(dealID, st.n)
			continue
		}
		a := events[v1EventID(dealID, st.n)].Act
		var paid int64
		if i := slices.IndexFunc(d.payments, func(p *sealedPayment) bool { return v1EventID(dealID, p.n) == a.Reverses }); i >= 0 {
			paid = d.payments[i].amount
		}
		if a.Action != "cancel" || a.Direction != "in" || a.AmountMinor == nil || *a.AmountMinor < 0 ||
			*a.AmountMinor > min(received[st.digest], paid-returned[a.Reverses]) {
			d.refundAltered = v1EventID(dealID, st.n)
			continue
		}
		returned[a.Reverses] += *a.AmountMinor
	}
	return nil
}

// ownDealSealed holds the deal in hand's offer and agreement, admission,
// payments and refunds to what was sealed.
func (s *dealSession) ownDealSealed(ctx context.Context, dealID string) error {
	if s.shelf == nil {
		return nil
	}
	h, err := s.readHistory(ctx)
	if err != nil {
		return err
	}
	if h.programDeal(dealID) {
		return nil
	}
	h.withPending(dealID)
	d := &sealedDeal{}
	if err := s.sealedPayments(ctx, dealID, h, d); err != nil {
		return err
	}
	for _, p := range d.payments {
		if p.differs {
			return altered(dealID, p.recordID, "act")
		}
	}
	if len(d.unshown) > 0 {
		u := d.unshown[0]
		if u.missing {
			return missing(dealID, u.recordID, "act", nil)
		}
		return altered(dealID, u.recordID, "act")
	}
	for _, id := range []string{d.refundAltered, d.unsealed} {
		if id != "" {
			return altered(dealID, id, "act")
		}
	}
	agreed, err := s.offerAsSealed(ctx, dealID)
	if err != nil {
		return err
	}
	return s.admissionSealed(ctx, dealID, h, agreed)
}

// sealedAgreements are the offers and admits the holder's sealed agreements
// cite, and the offers those counter.
type sealedAgreements struct {
	offers, admits []string
}

// offerAsSealed holds the offers the deal rests on to the holder's own sealed
// agreements: each held offer makes the digest cited, and the deal's row names
// one of them.
func (s *dealSession) offerAsSealed(ctx context.Context, dealID string) (sealedAgreements, error) {
	var out sealedAgreements
	d, err := s.v1DealOf(ctx, dealID)
	if err != nil || d == nil {
		return out, err
	}
	if d.OwnAgreementID == "" {
		return out, nil
	}
	book, err := s.ownBookV1(ctx, d)
	if err != nil {
		return out, err
	}
	var cited []string
	for _, r := range book {
		if ag, ok := agreeOf(r); ok && ag.Kind == xdealv1.KindAgreement {
			cited = append(cited, ag.Offer.Digest)
			if ag.Admit != nil {
				out.admits = append(out.admits, ag.Admit.Digest)
			}
		}
	}
	for _, digest := range cited {
		for digest != "" && !slices.Contains(out.offers, digest) {
			out.offers = append(out.offers, digest)
			held, err := s.offerByDigest(ctx, digest)
			if err != nil {
				if s.offerUnreadable(ctx, digest) {
					return out, altered(dealID, digest, xdealv1.TypePropose)
				}
				return out, err
			}
			if held == nil {
				break
			}
			got, err := xdealv1.Digest(held.Record)
			if err != nil || got != digest {
				return out, altered(dealID, digest, xdealv1.TypePropose)
			}
			digest = ""
			if p, ok := proposeOf(held.Record); ok && p.CounterTo != nil {
				digest = p.CounterTo.Digest
			}
		}
	}
	if len(out.offers) > 0 && d.OfferDigest != "" && !slices.Contains(out.offers, d.OfferDigest) {
		return out, altered(dealID, d.OfferDigest, xdealv1.TypePropose)
	}
	return out, nil
}

// offerUnreadable is that the store holds a copy of the offer that no longer
// reads as a record. A store that cannot be read at all is not that.
func (s *dealSession) offerUnreadable(ctx context.Context, digest string) bool {
	for _, query := range []string{
		`SELECT payload FROM deal_sent WHERE record_digest=? AND kind='` + xdealv1.TypePropose + `'`,
		`SELECT payload FROM deal_v1_offers WHERE offer_digest=?`,
	} {
		var payload []byte
		if s.db.QueryRowContext(ctx, query, digest).Scan(&payload) == nil {
			_, err := xdealv1.Decode(payload)
			return err != nil
		}
	}
	return false
}

// admissionSealed holds the local admission steps to the sealed admit and to
// the limit in force: the pack, the decision's reference and the buyer's
// limit. The shop and the rest of the inputs are sealed nowhere.
func (s *dealSession) admissionSealed(ctx context.Context, dealID string, h *historyRead, agreed sealedAgreements) error {
	var events []sealedEvent
	named := map[string]bool{}
	for _, st := range h.steps[dealID] {
		ev := stepEvent(st)
		if ev == nil {
			continue
		}
		id := v1EventID(dealID, st.n)
		r, held := h.journal[st.digest]
		if ev.Kind == "admission" || st.kind == "admission" {
			a := ev.Admission
			if a == nil || (held && r.recordType == xdealv1.TypeAdmit) != (a.AdmitDigest != "" && held) {
				return altered(dealID, id, "admission")
			}
			if a.AdmitDigest != "" {
				at, err := time.Parse(time.RFC3339, a.AdmitAt)
				if err != nil {
					return altered(dealID, id, "admission")
				}
				digest, err := admitRecordDigest(a.Output, at)
				var out struct {
					Admit struct {
						Pack string `json:"pack_digest"`
					} `json:"admit"`
				}
				if err != nil || digest != a.AdmitDigest || st.digest != a.AdmitDigest ||
					json.Unmarshal(a.Output, &out) != nil || out.Admit.Pack != a.PackDigest {
					return altered(dealID, id, "admission")
				}
				named[a.AdmitDigest] = true
				if isRetailDigest(a.PackDigest) && !limitAsSealed(events, a.Inputs) {
					return altered(dealID, id, "admission")
				}
			}
		}
		events = append(events, sealedEvent{CapsuleID: id, Digest: st.digest, Sequence: uint64(st.n), Event: *ev})
	}
	for _, digest := range agreed.admits {
		var v struct {
			Body struct {
				Pack string `json:"pack_digest"`
			} `json:"body"`
		}
		if r, ok := h.journal[digest]; ok && json.Unmarshal(r.content, &v) == nil && isRetailDigest(v.Body.Pack) && !named[digest] {
			return altered(dealID, r.id, "admission")
		}
	}
	return nil
}

// limitAsSealed is that the admission's inputs hold the buyer's limit the
// deal's records held then.
func limitAsSealed(events []sealedEvent, inputs json.RawMessage) bool {
	var in retailWire
	st, err := foldDeal(events)
	if err != nil || json.Unmarshal(inputs, &in) != nil {
		return false
	}
	var want *retailLimit
	if limit := st.intent.MaxTotalMinor; limit != nil {
		bound := strings.ToUpper(st.boundCurrency())
		if scale, ok := dealprofile.AssetScale(bound); ok && bound != "" {
			want = &retailLimit{Amount: minorDecimal(*limit, scale), Currency: bound}
		}
	}
	if want == nil || in.BuyerLimit == nil {
		return want == nil && in.BuyerLimit == nil
	}
	return *want == *in.BuyerLimit
}

// totalsReadable stops a payment when a running total needs an earlier
// payment whose amount cannot be shown from what is sealed.
func (s *dealSession) totalsReadable(ctx context.Context) error {
	if !s.totalsRead() {
		return nil
	}
	stores, _, err := s.readableStores(ctx)
	if err != nil {
		return err
	}
	window := cli.RulesHistoryDays * 24 * time.Hour
	since := cli.Clock().Add(-window)
	for _, st := range stores {
		deals, err := st.sealedDeals(ctx)
		if err != nil {
			return err
		}
		for _, id := range slices.Sorted(maps.Keys(deals)) {
			d := deals[id]
			unshown := slices.Clone(d.unshown)
			for _, p := range d.payments {
				if !d.confirmed && st.provenHistoryRecord(ctx, p) == nil {
					unshown = append(unshown, unshownPayment{dealID: id, recordID: p.recordID, at: p.at})
				}
			}
			for _, u := range unshown {
				if !u.at.IsZero() && u.at.Before(since) {
					continue
				}
				fact := &dealapi.AlteredError{RecordID: u.recordID, Kind: dealapi.AlteredKind("act"), DealID: id, Missing: u.missing, Total: true, RecordChanged: u.sealedChanged}
				// The stop ends by itself once the payment leaves the window
				// the history covers; a plugin's own period is not known.
				if !u.at.IsZero() && s.contract == nil && !u.sealedChanged {
					fact.Until = u.at.Add(window + 24*time.Hour).Local().Format("Jan 2, 2006")
				}
				return sealedRefusal(fact)
			}
		}
	}
	return nil
}

// provenHistoryRecord is the rules history's record of a payment from an
// unconfirmed deal: its sealed values, and nothing that says who was paid, so
// it counts toward a total and is never a shop dealt with before. nil when it
// cannot be built.
func (s *dealSession) provenHistoryRecord(ctx context.Context, p *sealedPayment) (record map[string]interface{}) { //nolint:antislop // the rules checker's history entry, the untyped record its other entries are
	// A damaged step may lack any member the builder takes as present.
	defer func() {
		if recover() != nil {
			record = nil
		}
	}()
	events, err := s.v1StoredEvents(ctx, p.dealID)
	if err != nil {
		return nil
	}
	i := slices.IndexFunc(events, func(se sealedEvent) bool { return se.Event.N == p.n })
	if i < 0 || events[i].Event.Act == nil {
		return nil
	}
	events = slices.Clone(events)
	auth := cli.FirstNonEmpty(events[i].Event.Act.AuthorizedBy, events[i].CapsuleID)
	events[i].Event.Act = p.act(auth)
	events[i].Event.At = p.at.Format(time.RFC3339)
	record, _ = s.v1HistoryAct(p.dealID, events[i].CapsuleID, events)
	if record != nil {
		delete(record, "counterparty")
		delete(record, "counterparty_profile")
	}
	return record
}

// shopOfferAsSealed is that the offer a test payment is read from is the one
// the holder's sealed agreement cites.
func (s *dealSession) shopOfferAsSealed(ctx context.Context, dealID string) bool {
	agreed, err := s.offerAsSealed(ctx, dealID)
	if err != nil || len(agreed.offers) == 0 {
		return false
	}
	d, _ := s.agreedOfferOf(ctx, dealID)
	return d != nil && slices.Contains(agreed.offers, d.OfferDigest)
}
