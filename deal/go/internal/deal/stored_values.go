// SPDX-License-Identifier: Apache-2.0

// What a check, an approval answer, an agreement, an act or a settle reads of
// a deal's local steps is held to what was sealed, before any of it is used
// (actionstate#4319). The store is a file on the computer the agent runs on
// and the local steps in it are unsealed, so an edit there would otherwise be
// read as the person's own limit, intent or approval. A v0 deal's steps are
// already rebuilt and compared by load.

package deal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/action-state-group/capsule-evidence/go/artifact"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// alteredRefusal is the refusal of an altered record: its sentence, shown
// whole, with the conflict class a script reads.
type alteredRefusal struct {
	hint error
	fact *dealapi.AlteredError
}

func (e *alteredRefusal) Error() string   { return e.fact.Error() }
func (e *alteredRefusal) Unwrap() []error { return []error{e.hint, e.fact} }

func altered(dealID, recordID, recordType string) error {
	return sealedRefusal(&dealapi.AlteredError{RecordID: recordID, Kind: dealapi.AlteredKind(recordType), DealID: dealID})
}

// ruleRecordUnplaced is the difference that asks about a record no deal can be
// told for.
const ruleRecordUnplaced = "record_unplaced"

// missing is the refusal of a record that is not there to compare with and
// whose removal left no trace. opening, nil when it was not read, names the
// other side.
func missing(dealID, recordID, recordType string, opening *dealOpen) error {
	fact := &dealapi.AlteredError{RecordID: recordID, Kind: dealapi.AlteredKind(recordType), DealID: dealID, Missing: true}
	if opening != nil {
		fact.Seller = opening.Who.Name
	}
	return sealedRefusal(fact)
}

func sealedRefusal(fact *dealapi.AlteredError) error {
	return &alteredRefusal{hint: cli.Hint(cli.ErrConflict, fact.Error()), fact: fact}
}

// sealedRecord is a journal record as sealed. err is why it cannot be used:
// changed is that the store holds something else than what was sealed, and
// otherwise it holds nothing. content and err are both nil when it was
// withheld or deleted with its trace in the log.
type sealedRecord struct {
	id, dealID, recordType string
	content                []byte
	// committed is the log's own time of the record.
	committed string
	// seq is the record's place in the journal, 0 for one not yet appended.
	seq     uint64
	changed bool
	err     error
}

// sealedJournal is the journal's records by payload digest.
func (s *dealSession) sealedJournal(ctx context.Context) (map[string]sealedRecord, error) {
	if s.journalRead != nil {
		return maps.Clone(s.journalRead), nil
	}
	out := map[string]sealedRecord{}
	if s.shelf == nil {
		return out, nil
	}
	j, records, err := s.journalRecords(ctx)
	if err != nil {
		return nil, err
	}
	for _, r := range records {
		for _, c := range r.Header.PayloadCommitments {
			rec := sealedRecord{id: r.RecordID, seq: r.Seq, committed: r.Header.CommittedAt}
			payload, err := j.ResolvePayload(ctx, r.RecordID, c)
			var gone *evidencebook.UnavailableError
			switch {
			case errors.As(err, &gone):
			case errors.Is(err, artifact.ErrCorrupt) || errors.Is(err, artifact.ErrDigestMismatch):
				rec.changed, rec.err = true, err
			case errors.Is(err, evidencebook.ErrCorrupt):
				rec.err = err
			case err == nil && digestBytesHex(payload) != c:
				rec.changed, rec.err = true, cli.ErrConflict
			case err != nil:
				return nil, err
			default:
				rec.content = payload
				if d, err := xdealv1.Decode(payload); err == nil {
					rec.dealID, rec.recordType = d.Block.DealID, d.Block.RecordType
				}
			}
			// Two identical records share a digest: one that can be read
			// answers for both.
			if old, ok := out[c]; !ok || old.content == nil {
				out[c] = rec
			}
		}
	}
	return out, nil
}

type storedStep struct {
	n                   int64
	kind, local, digest string
	// pending is the payload a step holds until its journal append is done.
	pending []byte
}

// storedSteps reads a deal's steps as they stand, with none of the store's
// own columns that say what a step is: the sealed record says that.
func (s *dealSession) storedSteps(ctx context.Context, dealID string) (_ []storedStep, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT n, kind, local, record_digest, payload FROM deal_v1_events WHERE deal_id=? ORDER BY n`, dealID)
	if err != nil {
		if strings.Contains(err.Error(), "no such table") {
			return nil, nil
		}
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	var out []storedStep
	for rows.Next() {
		var st storedStep
		if err := rows.Scan(&st.n, &st.kind, &st.local, &st.digest, &st.pending); err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

// namedRecords are the record digests every deal's steps name, each with a
// deal that names it.
func (s *dealSession) namedRecords(ctx context.Context) (_ map[string]string, err error) {
	if s.namedRead != nil {
		return s.namedRead, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT record_digest, deal_id FROM deal_v1_events ORDER BY deal_id`)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	out := map[string]string{}
	for rows.Next() {
		var digest, dealID string
		if err := rows.Scan(&digest, &dealID); err != nil {
			return nil, err
		}
		out[digest] = dealID
	}
	return out, rows.Err()
}

// totalsRead is that payments are totalled: the rules checker is given the
// earlier ones.
func (s *dealSession) totalsRead() bool {
	return len(s.p.RulesChecker.Command) > 0 || s.contract != nil
}

// decide readies dealID for a payment decision: from here on every read of its
// steps in this session (v1Events) returns only verified ones, so no reader
// takes a value the verification did not see.
func (s *dealSession) decide(ctx context.Context, dealID string) ([]sealedEvent, error) {
	s.decides = dealID
	return s.v1Events(ctx, dealID)
}

// changedInTotal is the running total's refusal of a payment, where it needs a
// record that was changed. It is nil where money may already have left (the
// refusal says the payment was not made) and where no payment is being made.
func (s *dealSession) changedInTotal(ctx context.Context, dealID string) error {
	if !dealapi.IsForPayment(ctx) || s.handedOver {
		return nil
	}
	if sent, err := s.paymentInFlight(ctx, dealID); err != nil || sent {
		return err
	}
	err := s.totalsReadable(ctx)
	var refusal *alteredRefusal
	if errors.As(err, &refusal) && refusal.fact.Total {
		// The changed record stops every payment, not only this total's.
		refusal.fact.SealedChanged, refusal.fact.Until = true, ""
		return sealedRefusal(refusal.fact)
	}
	return err
}

// verifiedEvents is dealID's steps, held to the sealed records. Where a
// running total covers a payment that cannot be shown, a refusal about a
// payment is said in the total's words.
func (s *dealSession) verifiedEvents(ctx context.Context, dealID string) ([]sealedEvent, error) {
	events, err := s.appendedEvents(ctx, dealID)
	var fact *dealapi.AlteredError
	if errors.As(err, &fact) && !fact.Total && !fact.Recording && !fact.Recorded && !fact.Failed && fact.Kind == dealapi.AlteredKind("act") {
		total := s.totalsReadable(ctx)
		if total != nil {
			return nil, total
		}
	}
	return events, err
}

// appendedEvents reads the steps verified. A step a stopped run stored is
// verified as it stands before it is appended, and the whole again after.
func (s *dealSession) appendedEvents(ctx context.Context, dealID string) ([]sealedEvent, error) {
	for appended := false; ; appended = true {
		events, unappended, err := s.verifyRead(ctx, dealID)
		// While a payment of the deal is in flight, the money may have left: no
		// refusal says it was not paid. A payment record that no longer matches,
		// with none in flight, is of a payment made where one is recorded.
		var refusal *alteredRefusal
		act := errors.As(err, &refusal) && refusal.fact.Kind == dealapi.AlteredKind("act")
		if errors.As(err, &refusal) && (refusal.fact.Missing || refusal.fact.Elsewhere || act) {
			sent, serr := s.paymentInFlight(ctx, dealID)
			if serr != nil {
				return nil, serr
			}
			if sent {
				refusal.fact.Recording = true
				return nil, sealedRefusal(refusal.fact)
			}
			if act {
				if perr := s.sayPaid(ctx, dealID, refusal.fact); perr != nil {
					return nil, perr
				}
				if refusal.fact.Recorded || refusal.fact.Failed || refusal.fact.Recording {
					return nil, sealedRefusal(refusal.fact)
				}
			}
		}
		if err != nil || !unappended {
			return events, err
		}
		if appended {
			return nil, cli.ErrConflict
		}
		st, err := s.dealStore(ctx)
		if err != nil {
			return nil, err
		}
		if _, err := st.Steps(ctx, dealID); err != nil {
			return nil, libErr(err)
		}
		// A read kept for many deals was made before the append: read again.
		if s.journalRead != nil {
			s.journalRead = nil
			if s.journalRead, err = s.sealedJournal(ctx); err != nil {
				return nil, err
			}
		}
	}
}

// paymentLeft is that a payment of dealID was ever counted as sent, by the
// store's own count or by its sealed record.
func (s *dealSession) paymentLeft(ctx context.Context, dealID string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM deal_v1_sends WHERE deal_id=?`, dealID).Scan(&n)
	if err != nil && !strings.Contains(err.Error(), "no such table") {
		return false, err
	}
	if n > 0 || s.shelf == nil {
		return n > 0, nil
	}
	h, err := s.readHistory(ctx)
	if err != nil {
		return false, err
	}
	return h.paymentRecorded(dealID), nil
}

// paymentInFlight is that a payment of dealID was sent (--sent) and its result
// is not recorded yet.
func (s *dealSession) paymentInFlight(ctx context.Context, dealID string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM deal_v1_sends WHERE deal_id=? AND leg_digest=''`, dealID).Scan(&n)
	if err != nil && strings.Contains(err.Error(), "no such table") {
		return false, nil
	}
	return n > 0, err
}

// verifyRead reads dealID's steps once and returns them as events once each
// matches its sealed record; unappended is that a record is still to be
// appended. A step that does not match or whose record is missing, and a
// sealed check or approval of this deal that no step names, refuses. Another
// deal's changed record refuses; one only lost stops nothing here, except where
// a total needs it (totalsReadable). A step whose record was removed refuses,
// its trace in the log notwithstanding. A removed record no step names, and an intent or approval
// that belongs to no deal that can be told, are left in s.uncompared: they stop
// no deal, and the check's card and the agreement name them. It writes nothing.
func (s *dealSession) verifyRead(ctx context.Context, dealID string) (_ []sealedEvent, unappended bool, err error) {
	s.badRecords, s.uncompared = map[string]bool{}, nil
	steps, err := s.storedSteps(ctx, dealID)
	if err != nil || len(steps) == 0 {
		return nil, false, err
	}
	journal, err := s.sealedJournal(ctx)
	if err != nil {
		return nil, false, err
	}
	// A changed sealed record stops payments on every deal, so this deal's own
	// refusal does not say the others go on.
	if slices.ContainsFunc(slices.Collect(maps.Values(journal)), func(r sealedRecord) bool { return r.changed }) {
		defer func() {
			var refusal *alteredRefusal
			if errors.As(err, &refusal) && !refusal.fact.Elsewhere {
				refusal.fact.SealedChanged = true
				for _, r := range journal {
					refusal.fact.RecordChanged = refusal.fact.RecordChanged || r.changed && r.id == refusal.fact.RecordID
				}
				err = sealedRefusal(refusal.fact)
			}
		}()
	}
	held := func(st storedStep) bool { _, ok := journal[st.digest]; return ok }
	var pending []storedStep
	for i, st := range steps {
		if len(st.pending) == 0 || held(st) || digestBytesHex(st.pending) != st.digest {
			continue
		}
		// One that a later record has overtaken was not left by a stopped run.
		if slices.ContainsFunc(steps[i+1:], held) {
			return nil, false, altered(dealID, v1EventID(dealID, st.n), st.kind)
		}
		pending = append(pending, st)
	}
	for _, st := range pending {
		rec := sealedRecord{id: v1EventID(dealID, st.n), content: st.pending}
		if d, err := xdealv1.Decode(st.pending); err == nil {
			rec.dealID, rec.recordType = d.Block.DealID, d.Block.RecordType
		}
		journal[st.digest] = rec
	}
	events, err := s.verifySteps(ctx, dealID, steps, journal)
	if err != nil {
		return nil, false, err
	}
	named, err := s.namedRecords(ctx)
	if err != nil {
		return nil, false, err
	}
	var unlisted []string
	for _, digest := range slices.Sorted(maps.Keys(journal)) {
		r := journal[digest]
		of, isNamed := named[digest]
		// A changed one is not this deal's here: verifySteps refused those.
		if r.changed {
			// Where a running total needs it, it is said in the total's words.
			if isNamed {
				if err := s.changedInTotal(ctx, dealID); err != nil {
					return nil, false, err
				}
			}
			return nil, false, sealedRefusal(&dealapi.AlteredError{RecordID: r.id, DealID: of, Elsewhere: true})
		}
		if r.err != nil {
			// Whose it is cannot be told: it refuses as the read does.
			// Whether a total needs a named one is totalsReadable's to say.
			if !isNamed {
				return nil, false, r.err
			}
			s.badRecords[r.id] = true
		}
		switch {
		case isNamed || r.err != nil:
		case r.content == nil:
			s.uncompared = append(s.uncompared, r.id)
		case r.dealID == dealID && (r.recordType == xdealv1.TypeCheck || r.recordType == "verdict" || r.recordType == xdealv1.TypeApproval):
			return nil, false, altered(dealID, r.id, r.recordType)
		case r.dealID == "" && (r.recordType == xdealv1.TypeIntent || r.recordType == xdealv1.TypeApproval):
			// An intent names no deal, so whose it is cannot be told: it
			// is named to the person, and stops nobody.
			unlisted = append(unlisted, r.id)
		}
	}
	// While one is unlisted, a step waiting to be appended could be standing in
	// for it, and is not sealed.
	for _, st := range pending {
		if len(unlisted) > 0 && (st.kind == "intent" || st.kind == "approval") {
			return nil, false, altered(dealID, v1EventID(dealID, st.n), st.kind)
		}
	}
	s.uncompared = append(s.uncompared, unlisted...)
	if err := s.ownDealSealed(ctx, dealID); err != nil {
		return nil, false, err
	}
	return events, len(pending) > 0, nil
}

// verifySteps holds each step to its sealed record and returns them as events.
// The sealed record, never a stored column, says what a step is.
func (s *dealSession) verifySteps(ctx context.Context, dealID string, steps []storedStep, journal map[string]sealedRecord) ([]sealedEvent, error) {
	var events []sealedEvent
	var opening *dealOpen
	var openingID string
	key := dealprofile.DealKey(s.secret, dealID)
	paying, err := s.opensAsPaying(ctx, dealID, steps)
	if err != nil {
		return nil, err
	}
	for i, st := range steps {
		if st.local == "null" {
			// A program calling package deal wrote it: it has no local form,
			// and is refused as every reader refuses it.
			_, err := v1EventsOf(dealID, []dealapi.Step{{N: st.n, Local: json.RawMessage(st.local)}})
			return nil, err
		}
		r, held := journal[st.digest]
		id := v1EventID(dealID, st.n)
		if held {
			id = r.id
		}
		kind := cli.FirstNonEmpty(r.recordType, st.kind)
		bad := func() ([]sealedEvent, error) { return nil, altered(dealID, id, kind) }
		var ev dealEvent
		prev := ""
		if len(events) > 0 {
			prev = events[len(events)-1].Digest
		}
		if json.Unmarshal([]byte(st.local), &ev) != nil || ev.DealID != dealID || ev.N != st.n || ev.Kind != st.kind || ev.Prev != prev ||
			paying && ((i == 0) != (ev.Kind == "open" && ev.Open != nil) || i == 1 && ev.Kind != "intent") || r.changed {
			return bad()
		}
		if r.err != nil || held && r.content == nil {
			return nil, missing(dealID, id, kind, opening)
		}
		switch ev.Kind {
		case "open", "counterparty_profile":
			// Local only: no record was sealed for it.
			if held || digestBytesHex([]byte(st.local)) != st.digest {
				return bad()
			}
			if ev.Kind == "open" {
				opening, openingID = ev.Open, id
			}
		case "act", "admission":
			// What an act paid and what an admission covers are not compared
			// here; neither may stand where another record was sealed.
			if v1JournalTypes[r.recordType] && !(ev.Kind == "act" && r.recordType == xdealv1.TypeEvidence) {
				return bad()
			}
		default:
			switch {
			case !held:
				return nil, missing(dealID, id, kind, opening)
			case ev.Kind == shopKeyStep:
				if !shopKeyAsSealed(r, ev) {
					return bad()
				}
			default:
				if !sealedAsStep(dealID, r.content, events, ev, key) {
					return bad()
				}
			}
		}
		if !approvalAsSealed(events, ev) {
			return bad()
		}
		// The seller's list is fixed on an x-deal-v1 deal and a confirmation's
		// record does not carry it, so one that is not what the steps before
		// give refuses.
		if a := ev.Approval; a != nil && a.Limits != nil {
			state, err := foldDeal(events)
			if err != nil {
				return bad()
			}
			list := state.limits().OrderedRepresentations
			if !sameList(a.Limits.Previous.OrderedRepresentations, list) || !sameList(a.Limits.New.OrderedRepresentations, list) {
				return bad()
			}
		}
		// The opening keeps its own copy of the intent, which the check reads:
		// it is the one the first intent step holds, which is sealed.
		if paying && i == 1 && !opening.matchedIntent(ev) {
			return nil, altered(dealID, openingID, "open")
		}
		events = append(events, sealedEvent{CapsuleID: v1EventID(dealID, st.n), Digest: st.digest, Sequence: uint64(st.n), Event: ev})
	}
	if opening != nil {
		if err := s.currencyAsOffered(ctx, dealID, openingID, opening); err != nil {
			return nil, err
		}
	}
	return events, nil
}

// opensAsPaying is that the deal's steps start with an opening and its intent:
// every deal's, except that of a seller who noted neither. Such a deal holds no
// opening and no intent step, its first step is an act sealed in the deal's own
// book, and that book's agreement states the seller's role.
func (s *dealSession) opensAsPaying(ctx context.Context, dealID string, steps []storedStep) (bool, error) {
	if len(steps) == 0 || steps[0].kind != "act" ||
		slices.ContainsFunc(steps, func(st storedStep) bool { return st.kind == "open" || st.kind == "intent" }) {
		return true, nil
	}
	d, err := s.v1DealOf(ctx, dealID)
	if err != nil || d == nil || d.OwnAgreementID == "" {
		return true, err
	}
	book, err := s.ownBookV1(ctx, d)
	if err != nil || len(book) == 0 {
		return true, err
	}
	ag, ok := agreeOf(book[0])
	if !ok || ag.Role != xdealv1.RoleSeller || book[0].Block.DealID != dealID {
		return true, nil
	}
	for _, r := range v1Acts(book[1:]) {
		digest, err := xdealv1.Digest(r)
		if err != nil {
			return true, err
		}
		if digest == steps[0].digest {
			return false, nil
		}
	}
	return true, nil
}

// sameList is that two optional lists are both absent or hold the same.
func sameList(a, b *[]string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return slices.Equal(*a, *b)
}

// approvalAsSealed holds the parts of an answer that no record carries to
// what the steps before it give: a confirmed floor to its commitment, which
// the record does carry, and an answer that was not applied to being not
// applied. It sets that reason on ev.
func approvalAsSealed(earlier []sealedEvent, ev dealEvent) bool {
	a := ev.Approval
	if a == nil {
		return true
	}
	if a.Limits != nil {
		for _, l := range []dealLimitSet{a.Limits.Previous, a.Limits.New} {
			if (l.MinTotalMinor == nil) != (l.BoundsCommitment == "") {
				return false
			}
			if l.MinTotalMinor != nil && !slices.ContainsFunc(earlier, func(se sealedEvent) bool {
				got, err := dealprofile.CommitText(se.Event.Nonces["bounds"], commercialBoundsText(*l.MinTotalMinor))
				return err == nil && got == l.BoundsCommitment
			}) {
				return false
			}
		}
	}
	if a.Reason == "" && a.Approver != "standing_intent" {
		again := *a
		again.Proceed, again.Limits = false, nil
		if judgeApproval(earlier, &again) == nil {
			a.Reason = again.Reason
		}
	}
	return true
}

// rebuiltRecord is the record a local step builds, and false for a step that
// builds none, one with a member missing included.
func rebuiltRecord(events []sealedEvent, ev dealEvent, key []byte) (record *dealapi.JournalRecord, ok bool) {
	// The builder takes a sealed step's members as present; an edited step
	// may have lost any of them.
	defer func() {
		if recover() != nil {
			record, ok = nil, false
		}
	}()
	record, err := v1RecordBody(events, ev, key)
	return record, err == nil
}

// sealedAsStep is that the sealed record is the one the local step builds under
// the deal key. A payment received's proof is sealed by `deal settle` with no
// deal key loaded, so its receiving account is fingerprinted under an empty one,
// and that record is as sealed too.
func sealedAsStep(dealID string, payload []byte, events []sealedEvent, ev dealEvent, key []byte) bool {
	same := func(key []byte) bool {
		record, ok := rebuiltRecord(events, ev, key)
		return ok && sameRecord(dealID, payload, record, ev.At)
	}
	return same(key) || ev.Evidence != nil && ev.Evidence.Preimage != "" && same(nil)
}

// shopKeyAsSealed is that a shop key step stands on the record its own writer
// seals (sealShopKey), which no other step builds.
func shopKeyAsSealed(r sealedRecord, ev dealEvent) bool {
	var record struct {
		Block struct {
			At string `json:"at"`
		} `json:"x-deal-v1"`
		Body struct {
			Source string `json:"source"`
		} `json:"body"`
	}
	return r.recordType == xdealv1.TypeEvidence && json.Unmarshal(r.content, &record) == nil && record.Block.At == ev.At &&
		(record.Body.Source == wrappedSource || record.Body.Source == shopKeyNotReadSource)
}

// matchedIntent is that the opening's copy of the intent is the one the first
// intent step holds.
func (o *dealOpen) matchedIntent(ev dealEvent) bool {
	a, errA := json.Marshal(o.Intent)
	b, errB := json.Marshal(ev.Intent)
	return errA == nil && errB == nil && bytes.Equal(a, b)
}

// currencyAsOffered holds the opening's currency, which a limit is counted in,
// to the offer's.
func (s *dealSession) currencyAsOffered(ctx context.Context, dealID, openingID string, open *dealOpen) error {
	d, err := s.v1DealOf(ctx, dealID)
	if err != nil || d == nil {
		return err
	}
	offer, err := s.offerByDigest(ctx, d.OfferDigest)
	if err != nil || offer == nil {
		return err
	}
	digest, err := xdealv1.Digest(offer.Record)
	prop, ok := proposeOf(offer.Record)
	if err != nil || digest != d.OfferDigest || !ok || !strings.EqualFold(open.Terms.Currency, dealTermsOf(prop.Terms).Currency) {
		return altered(dealID, openingID, "open")
	}
	return nil
}

// sameRecord is that the sealed record is the one the local step builds, at
// the step's time: every body member but the nonce, which is the record's own,
// and every block member but the ones the store sets.
func sameRecord(dealID string, payload []byte, record *dealapi.JournalRecord, at string) bool {
	type parts struct {
		Block map[string]json.RawMessage `json:"x-deal-v1"`
		Body  map[string]json.RawMessage `json:"body"`
	}
	var sealed, built parts
	raw, err := json.Marshal(map[string]any{xdealv1.Profile: record.Block, "body": record.Body})
	if err != nil || json.Unmarshal(raw, &built) != nil || json.Unmarshal(payload, &sealed) != nil {
		return false
	}
	// says is that the sealed block's member of that exact name is the string
	// want: a null one says nothing.
	says := func(name, want string) bool {
		var got *string
		return json.Unmarshal(sealed.Block[name], &got) == nil && got != nil && *got == want
	}
	if !says("record_type", record.RecordType) || !says("at", at) {
		return false
	}
	// A record may name no deal at all; one that has the member names this one.
	if _, has := sealed.Block["deal_id"]; has && !says("deal_id", dealID) {
		return false
	}
	for _, k := range []string{"profile", "canonicalization", "record_type", "at", "deal_id"} {
		delete(sealed.Block, k)
		delete(built.Block, k)
	}
	delete(sealed.Body, "nonce")
	delete(built.Body, "nonce")
	// A check result names the record of what the rules checker read, which no
	// step holds (dealRulesResult.InputID), so there is nothing to compare.
	if record.RecordType == "verdict" {
		delete(sealed.Body, "rules_input")
		delete(built.Body, "rules_input")
	}
	// Compared in canonical form, so the order of members says nothing.
	canon := func(p parts) ([]byte, error) {
		encoded, err := json.Marshal(p)
		if err != nil {
			return nil, err
		}
		d := json.NewDecoder(bytes.NewReader(encoded))
		d.UseNumber()
		var value any
		if err := d.Decode(&value); err != nil {
			return nil, err
		}
		return canonical.JCS(value)
	}
	a, errA := canon(sealed)
	b, errB := canon(built)
	return errA == nil && errB == nil && bytes.Equal(a, b)
}
