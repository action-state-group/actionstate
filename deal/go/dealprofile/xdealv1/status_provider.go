// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/action-state-group/agent-action-capsule/go/cosekey"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// StatusProvider gives a v1 deal book's profile, link value and status value
// at each stamp (design §8.1, §8.2). It is a BookStatusProvider: the shelf
// hands it the book and the journal, and it reads the received books through
// the shelf's lock-free readers only, so it never takes the shelf's lock a
// stamp holds.
type StatusProvider struct {
	// Shelf is the shelf the provider serves.
	Shelf *evidencebook.Shelf
	// OfferPair returns the sent pair of the offer whose record digest is
	// given, as the host sent or received it: the library keeps no sent
	// Capsule (SealSent hands it to the host). Nil, or a nil pair, leaves a
	// payment row's check not run.
	OfferPair func(ctx context.Context, offerDigest string) ([]byte, error)
	// NamedWereHeld is that the holder's books name only received records that
	// were held when they were sealed, as the deal tool writes them. One of them
	// that is no longer held then refuses the deal (UnmatchedError). Left false,
	// a name of a record never held reads as it always did.
	NamedWereHeld bool
}

var (
	_ evidencebook.BookStatusProvider  = (*StatusProvider)(nil)
	_ evidencebook.BeforeStampProvider = (*StatusProvider)(nil)
)

// SignerKeys is what Pair, BookPair and ReportPair need for a record shelf
// sealed: its ML-DSA record key, or nothing for an Ed25519 one, whose
// envelope carries its key.
func SignerKeys(shelf *evidencebook.Shelf) [][]byte {
	if key := shelf.RecordKey(); key.Alg != cosekey.AlgEdDSA {
		return [][]byte{key.Pub}
	}
	return nil
}

// BeforeStamp names, before each stamp, every counted ruling the holder
// holds that its deal book does not name yet (NameAllRulings): a naming a
// Receive failed, or left for a book not readable whole then, is sealed by
// the next stamp, whose status value then reads it (PROFILE §5;
// evidencebook#527).
func (p *StatusProvider) BeforeStamp(ctx context.Context, at time.Time) error {
	if p.Shelf == nil {
		return fmt.Errorf("xdealv1: the status provider has no shelf")
	}
	_, err := NameAllRulings(ctx, p.Shelf, at)
	return err
}

// Values claims no book: a shelf calls BookValues on a BookStatusProvider.
func (p *StatusProvider) Values(context.Context, string, string) (string, evidencebook.LinkValue, json.RawMessage, bool, error) {
	return "", evidencebook.LinkValue{}, nil, false, nil
}

// BookValues gives a v1 deal book's values, ok false for any other book (a
// journal-less shelf, a book not opened by a v1 agreement).
func (p *StatusProvider) BookValues(ctx context.Context, in evidencebook.StatusInput) (string, evidencebook.LinkValue, json.RawMessage, bool, error) {
	none := func(err error) (string, evidencebook.LinkValue, json.RawMessage, bool, error) {
		return "", evidencebook.LinkValue{}, nil, false, err
	}
	if p.Shelf == nil {
		return none(fmt.Errorf("xdealv1: the status provider has no shelf"))
	}
	b, link, _, _, ok, err := p.statusBooks(ctx, in)
	if err != nil || !ok {
		return none(err)
	}
	v, err := BuildStatus(b)
	if err != nil {
		return none(err)
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return none(err)
	}
	return Profile, link, raw, true, nil
}

// statusBooks is what a v1 deal book's status value is built from, read
// through in's handles and the shelf's lock-free readers, with its link value
// and the counterparty's counted prefix as a report rests on it, from the one
// prefix read the status walked, and the book pair of each record read, by
// record id (the holder's own records and every record held for the deal);
// ok false for a book that is not a v1 deal book.
func (p *StatusProvider) statusBooks(ctx context.Context, in evidencebook.StatusInput) (StatusBooks, evidencebook.LinkValue, *ReportCounterpartLog, map[string][]byte, bool, error) {
	fail := func(err error) (StatusBooks, evidencebook.LinkValue, *ReportCounterpartLog, map[string][]byte, bool, error) {
		return StatusBooks{}, evidencebook.LinkValue{}, nil, nil, false, err
	}
	own, err := p.ownBook(ctx, in)
	if err != nil || len(own) == 0 {
		return fail(err)
	}
	ag, _ := asAgree(own[0].rec.Record.Body)
	deal := own[0].rec.Record.Block.DealID
	if err := p.receivedAsKept(ctx, own); err != nil {
		return fail(err)
	}
	offer, err := p.offer(ctx, journalOf(in), ag.Offer.Digest)
	if err == nil && ag.Side == SideAcceptor && p.OfferPair != nil {
		err = p.offerPairAsKept(ctx, ag.Offer.Digest)
	}
	if missing := (errOfferNotHeld{}); errors.As(err, &missing) && ag.Side == SideAcceptor {
		err = &UnmatchedError{Records: []UnmatchedRecord{{ID: missing.digest, NotHeld: true}}}
	}
	if err != nil {
		return fail(err)
	}
	var keys []string
	for _, w := range ag.Witnesses {
		keys = append(keys, w.KeyID)
	}
	for i := range own {
		if own[i].rec.Time, err = p.ownTime(ctx, in, uint64(i+1), keys); err != nil {
			return fail(err)
		}
	}
	held, err := p.Shelf.HeldByDeal(ctx, deal)
	if err != nil {
		return fail(err)
	}
	b := StatusBooks{Offer: offer}
	for _, o := range own {
		b.Own = append(b.Own, o.rec)
	}
	link := evidencebook.LinkValue{CheckedOver: []string{}}
	var theirs []heldBookRecord
	var theirLog string
	var choice CounterpartyChoice
	var prefix evidencebook.CountedPrefix
	if ag.CounterpartyKey.V != nil {
		mine, err := VerifyBook(own[0].pair)
		if err != nil {
			return fail(err)
		}
		// A book whose agreement does not name us is not the other side's
		// book of this deal: nothing of it starts, counts or is stamped by both.
		offers := shelfOffers(ctx, p.Shelf, journalOf(in))
		held, _ = namingHolder(held, *ag.CounterpartyKey.V, mine.KeyID, seenOfRecords(b.Own), offers)
		if offers.err != nil {
			return fail(offers.err)
		}
		choice = ChooseCounterpartyLog(held, *ag.CounterpartyKey.V, seenOfRecords(b.Own))
		if lg := choice.Log; lg != "" {
			theirLog = lg
			if theirs, prefix, err = countedWith(ctx, p.Shelf, held, *ag.CounterpartyKey.V, theirLog); err != nil {
				return fail(err)
			}
			// The counterparty forked at its first record, so nothing is
			// counted: the branch the holder's own agreement names is read
			// (evidencebook#878, Sherlock2's option 2: the deal both sides
			// signed starts, and fork_at 1 stays shown). An honest offerer
			// seals its agreement after the acceptor's it saw, so its seen
			// names a branch; naming neither, nothing is read and the deal
			// reads awaiting, then not started (u217). An acceptor reads the
			// branch its later records name, none before.
			if prefix.ForkAt == 1 && len(theirs) == 0 {
				theirs = namedBranch(held, *ag.CounterpartyKey.V, theirLog, own)
			}
		}
		for i := range theirs {
			if theirs[i].rec.Time, err = p.receivedTime(ctx, in, theirLog, uint64(i+1), keys); err != nil {
				return fail(err)
			}
			b.Counterpart = append(b.Counterpart, theirs[i].rec)
		}
		if len(theirs) > 0 {
			last := theirs[len(theirs)-1]
			link.LastReceived = &evidencebook.ReceivedPosition{LogID: theirLog, Size: uint64(len(theirs)), RecordDigest: last.rec.RecordID}
			theirAg, _ := asAgree(theirs[0].rec.Record.Body)
			if b.ProofHeld, err = proofCovers(ctx, p.Shelf, *ag.CounterpartyKey.V, theirLog, theirs[0].rec.RecordID, theirAg); err != nil {
				return fail(err)
			}
		}
	}
	if a := ag.Adjudicator.V; a != nil {
		if b.CaseBook, b.ConflictingFinalRulings, b.RulingsUnnamed, b.ChallengeDecisionsUnnamed, err = caseBook(ctx, p.Shelf, held, a.KeyID, b.Own, b.Counterpart); err != nil {
			return fail(err)
		}
	}
	if b.Payments, err = p.payments(ctx, offer, ag, own, theirs); err != nil {
		return fail(err)
	}
	// Only a report row with a payment check, or with refunds none runs on,
	// reads settle legs, so without one the offer's pair is not read again.
	of, _ := asPropose(offer.Body)
	if len(b.Payments) > 0 || len(uncheckedRows(of)) > 0 {
		if b.OtherTerms, err = p.otherTerms(ctx, offer, own, theirs); err != nil {
			return fail(err)
		}
	}
	for _, r := range b.Payments {
		link.CheckedOver = append(link.CheckedOver, r.CheckedOver...)
	}
	slices.Sort(link.CheckedOver)
	link.CheckedOver = slices.Compact(link.CheckedOver)
	var cp *ReportCounterpartLog
	switch {
	case len(theirs) > 0:
		cp = &ReportCounterpartLog{LogID: theirLog, Counted: uint64(len(theirs)), Last: theirs[len(theirs)-1].rec.RecordID, ForkAt: prefix.ForkAt}
	case theirLog != "" && prefix.ForkAt > 0:
		// Nothing read of a forked book (the holder names no branch): the
		// fork is still shown, with nothing counted (u217).
		cp = &ReportCounterpartLog{LogID: theirLog, ForkAt: prefix.ForkAt}
	}
	if cp != nil && len(choice.Others) > 0 {
		cp.Conflict = conflictOf(held, *ag.CounterpartyKey.V, choice, theirs)
	}
	pairs := map[string][]byte{}
	for _, o := range own {
		pairs[o.rec.RecordID] = o.pair
	}
	for _, h := range held {
		if _, ok := pairs[h.Digest]; !ok {
			pairs[h.Digest] = h.Record
		}
	}
	return b, link, cp, pairs, true, nil
}

// ownRecord is a record of the holder's book with its sealed pair.
type ownRecord struct {
	rec  StatusRecord
	pair []byte
}

// ownBook is the holder's book read through its handle, nil when the book is
// not opened by a v1 agreement. A record whose payload is not readable now
// (withheld under retention) ends the book read here, so no later record is
// read past it.
func (p *StatusProvider) ownBook(ctx context.Context, in evidencebook.StatusInput) ([]ownRecord, error) {
	if in.Book == nil || journalOf(in) == nil {
		return nil, nil
	}
	recs, err := in.Book.Query(ctx, evidencebook.Filter{FromSeq: 1, ToSeq: in.Book.Size()})
	if err != nil {
		return nil, err
	}
	var out []ownRecord
	for i, r := range recs {
		rec, kind, err := v1Payload(ctx, in.Book, r)
		if err != nil {
			return nil, ownRecordErr(r.RecordID, err)
		}
		if kind != payloadV1 {
			if i == 0 {
				return nil, nil
			}
			break
		}
		if i == 0 {
			if a, ok := asAgree(rec.Body); !ok || a.Kind != KindAgreement {
				return nil, nil
			}
		}
		sealed, err := in.Book.Sealed(ctx, r.RecordID)
		if err != nil {
			return nil, ownRecordErr(r.RecordID, err)
		}
		payload, _, err := Encode(rec)
		if err != nil {
			return nil, err
		}
		pair, err := BookPair(sealed, payload, SignerKeys(p.Shelf)...)
		if err != nil {
			return nil, &OwnRecordError{ID: r.RecordID, Err: err}
		}
		out = append(out, ownRecord{rec: StatusRecord{Record: rec, RecordID: r.RecordID}, pair: pair})
	}
	return out, nil
}

// offer is the offer whose record digest is digest: the holder's own, in its
// journal, or the one it received sent whole.
func (p *StatusProvider) offer(ctx context.Context, journal evidencebook.JournalReader, digest string) (Record, error) {
	recs, err := journal.Query(ctx, evidencebook.Filter{FromSeq: 1, ToSeq: journal.Size()})
	if err != nil {
		return Record{}, err
	}
	for _, r := range recs {
		if !slices.Contains(r.Header.PayloadCommitments, digest) {
			continue // another deal's, damaged or not
		}
		rec, kind, err := v1Payload(ctx, journal, r)
		if err != nil {
			return Record{}, ownRecordErr(r.RecordID, err)
		}
		if _, ok := asPropose(rec.Body); kind == payloadV1 && ok {
			if d, err := Digest(rec); err == nil && d == digest {
				return rec, nil
			}
		}
	}
	held, err := p.Shelf.HeldFirst(ctx, SentLogPrefix+digest)
	if err != nil {
		return Record{}, err
	}
	for _, h := range held {
		if s, err := VerifySent(h.Record, nil); err == nil && s.Digest == digest {
			if _, r, ok := heldAsReceived(h); !ok { // held for another deal, where receivedAsKept doesn't look
				return Record{}, &UnmatchedError{Records: []UnmatchedRecord{r}}
			}
			return s.Record, nil
		}
	}
	return Record{}, errOfferNotHeld{digest}
}

// ownTime is the time of the holder's record at seq: its record time from a
// witness the agreement names, else the first stamp covering it, else this
// stamp, which is the first to (design §8.1, "Times").
func (p *StatusProvider) ownTime(ctx context.Context, in evidencebook.StatusInput, seq uint64, keys []string) (StatusTime, error) {
	if t, ok, err := p.Shelf.RecordTimeByKey(ctx, in.BookID, seq, keys); err != nil || ok {
		return KnownTime(t.UTC().Format(time.RFC3339)), err
	}
	n, ok, err := p.Shelf.RecordStamp(ctx, in.BookID, seq)
	if err != nil || ok {
		return StampTime(n), err
	}
	return StampTime(in.N), nil
}

// receivedTime is the time the holder's stamps give the counterparty's
// record at pos of logID: from a named witness, else the first stamp whose
// link value reached it, else this stamp, whose link value reaches the
// counted prefix (design §8.1; a time from the counterparty's own stamps
// waits for Q8).
func (p *StatusProvider) receivedTime(ctx context.Context, in evidencebook.StatusInput, logID string, pos uint64, keys []string) (StatusTime, error) {
	if t, ok, err := p.Shelf.ReceivedRecordTimeByKey(ctx, in.BookID, logID, pos, keys); err != nil || ok {
		return KnownTime(t.UTC().Format(time.RFC3339)), err
	}
	n, ok, err := p.Shelf.ReceivedRecordStamp(ctx, in.BookID, logID, pos)
	if err != nil || ok {
		return StampTime(n), err
	}
	return StampTime(in.N), nil
}

// heldBookRecord is a received book record, verified, with its pair.
type heldBookRecord struct {
	rec  StatusRecord
	pair []byte
}

// logsOf are the logs of sender's records held for the deal whose first
// held record is opened (first) as such a book's first record must be, in
// log id order.
func logsOf(held []evidencebook.HeldRecord, sender string, first func(Record) bool) []string {
	var out []string
	for _, h := range held {
		if h.SenderKey != sender || h.Position != 1 || strings.HasPrefix(h.LogID, SentLogPrefix) || slices.Contains(out, h.LogID) {
			continue
		}
		if b, err := VerifyBook(h.Record); err == nil && first(b.Record) {
			out = append(out, h.LogID)
		}
	}
	slices.Sort(out)
	return out
}

// AgreementLogs are the logs of sender's records held for a deal that open
// with an agreement, in log id order: one for a book, more when the sender
// signed a second agreement for the deal.
func AgreementLogs(held []evidencebook.HeldRecord, sender string) []string {
	return logsOf(held, sender, func(r Record) bool {
		a, ok := asAgree(r.Body)
		return ok && a.Kind == KindAgreement
	})
}

// The two bases of a counted agreement a conflict names (ReportConflict).
const (
	// ConflictFirstReceived: the counted agreement is the one received first.
	ConflictFirstReceived = "first_received"
	// ConflictNamed: the holder's own records name the counted agreement,
	// which is not the one received first.
	ConflictNamed = "named"
)

// CounterpartyChoice is the agreement log the holder reads as the other
// side's (Log, "" for none), the other logs of the sender that open with an
// agreement of the deal (Others, in log id order), and why Log was read
// (Basis, ConflictFirstReceived or ConflictNamed; "" when Others is empty).
type CounterpartyChoice struct {
	Log    string
	Others []string
	Basis  string
}

// Why the other side's agreement is not taken (ReportRestsOn.CounterpartyRefused).
const (
	RefusedNamesAnother = "names_another"
	RefusedNamesNoOne   = "names_no_one"
	// RefusedNotTraced: a record the holder's own records name cannot be
	// followed to the first record of its branch, and the records held do not
	// settle whether that first record names the holder.
	RefusedNotTraced = "not_traced"
	// RefusedDiffersFromOffer: the agreement's rows, witnesses, adjudicator
	// or forums are not those of the offer it cites.
	RefusedDiffersFromOffer = "differs_from_offer"
)

// RefusedSentence says why the holder, in role, takes no agreement of the
// other side that does not name it or does not match the offer (why as in
// agreementFault), and what to do: a second agreement for the same offer
// does not count, so it takes a new offer.
func RefusedSentence(role, why string) string {
	them, me := "shop", RoleBuyer
	if role == RoleSeller {
		them, me = "buyer", RoleSeller
	}
	wrong := "The " + them + "'s agreement names another " + me
	if why == RefusedNamesNoOne {
		wrong = "The " + them + "'s agreement doesn't name you as the " + me
	}
	if why == RefusedNotTraced {
		wrong = "A record needed to tell which of the " + them + "'s agreements yours names is missing here"
	}
	if why == RefusedDiffersFromOffer {
		wrong = "The " + them + "'s agreement doesn't match the offer"
	}
	return wrong + ", so it doesn't count. Ask the " + them + " for a new offer and start again."
}

// firstReason is the one of two faults that is said: a naming one before
// RefusedDiffersFromOffer, and of two alike the earlier.
func firstReason(had, next string) string {
	if had == "" || had == RefusedDiffersFromOffer && next != "" {
		return next
	}
	return had
}

// namingHolder is the agreement of sender's that counts, or why none does: it
// returns held, or held without any agreement log of sender, and why. Every
// agreement of sender's that decides must name holder as a party with
// records of its own and match the offer it cites (agreementFault). Those are the first one received (the first of the log
// received first) and the one the holder's own records name in seen (ownSeen):
// the first record of each branch they name. A later agreement that does name
// holder does not replace one that does not: the first received still stands,
// as it does for every second agreement.
func namingHolder(held []evidencebook.HeldRecord, sender, holder string, ownSeen []string, offers *offerLookup) ([]evidencebook.HeldRecord, string) {
	firstLog := ChooseCounterpartyLog(held, sender, nil).Log
	reads := map[string]map[string]BookRead{}
	opening := map[string]map[string]*Record{} // log, record digest
	// What the records name, by log, taken before any record is set aside: a
	// named record that reads no further still names its log.
	named := map[string][]string{}
	// When each log was first received, and its first records.
	type opened struct {
		log string
		at  time.Time
		rec *Record
	}
	received := map[string]time.Time{}
	var firsts []opened
	for _, h := range held {
		if h.SenderKey != sender {
			continue
		}
		if t, ok := received[h.LogID]; !ok || receivedAt(h).Before(t) {
			received[h.LogID] = receivedAt(h)
		}
		if slices.Contains(ownSeen, h.Digest) {
			named[h.LogID] = append(named[h.LogID], h.Digest)
		}
		b, err := VerifyBook(h.Record)
		if err != nil {
			continue
		}
		if b.RecordID == h.Digest {
			if reads[h.LogID] == nil {
				reads[h.LogID] = map[string]BookRead{}
			}
			reads[h.LogID][b.RecordID] = b
		}
		a, ok := asAgree(b.Record.Body)
		if !ok || a.Kind != KindAgreement || h.Position != 1 {
			continue
		}
		if opening[h.LogID] == nil {
			opening[h.LogID] = map[string]*Record{}
		}
		opening[h.LogID][b.Digest] = &b.Record
		firsts = append(firsts, opened{h.LogID, receivedAt(h), &b.Record})
	}
	// The first received decides: of each log received when the first log was
	// (receipts that read as equal all decide), its first received first
	// records. A fork's later one changes nothing, unless the holder's records
	// name its branch.
	firsts = slices.DeleteFunc(firsts, func(o opened) bool { return firstLog == "" || !received[o.log].Equal(received[firstLog]) })
	slices.SortStableFunc(firsts, func(a, b opened) int {
		switch {
		case a.log == b.log:
			return 0
		case a.log == firstLog:
			return -1
		case b.log == firstLog:
			return 1
		}
		return strings.Compare(a.log, b.log)
	})
	earliest := map[string]time.Time{}
	for _, o := range firsts {
		if t, ok := earliest[o.log]; !ok || o.at.Before(t) {
			earliest[o.log] = o.at
		}
	}
	// The first of these gives the reason shown when it does not count.
	var agreements []*Record
	for _, o := range firsts {
		if o.at.Equal(earliest[o.log]) {
			agreements = append(agreements, o.rec)
		}
	}
	unknown := false
	for _, logID := range slices.Sorted(maps.Keys(named)) {
		of := reads[logID]
		// The agreement each named record cites, read before an unlinked
		// record is set aside.
		cites := map[string]*Ref{}
		for _, seen := range named[logID] {
			cites[seen] = of[seen].Record.Block.AgreementRef
		}
		dropUnlinked(of)
		for _, seen := range named[logID] {
			branch := branchTo(of, seen)
			if branch == nil {
				// A record between is not held. The named record still cites
				// its book's agreement: a first record held with that digest
				// is the one. Otherwise which it is is not known.
				var cited *Record
				if ref := cites[seen]; ref != nil {
					cited = opening[logID][ref.Digest]
				}
				if cited != nil {
					agreements = append(agreements, cited)
				} else {
					unknown = true
				}
				continue
			}
			if _, ok := asAgree(branch[0].Record.Body); ok {
				agreements = append(agreements, &branch[0].Record)
			}
		}
	}
	why := ""
	for _, a := range agreements {
		why = firstReason(why, agreementFault(*a, holder, offers))
	}
	// What is known against one is said before what is not known.
	if why == "" && unknown {
		why = RefusedNotTraced
	}
	if why == "" {
		return held, ""
	}
	logs := AgreementLogs(held, sender)
	var out []evidencebook.HeldRecord
	for _, h := range held {
		if h.SenderKey != sender || !slices.Contains(logs, h.LogID) {
			out = append(out, h)
		}
	}
	return out, why
}

// dealSeen are the record ids the holder's own deal books of dealID name in
// seen. A record that cannot be read now names nothing.
func dealSeen(ctx context.Context, shelf *evidencebook.Shelf, dealID string) ([]string, error) {
	logs, err := shelf.Books(ctx)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, logID := range logs {
		book, err := shelf.Open(ctx, logID)
		if err != nil {
			return nil, err
		}
		recs, err := book.Query(ctx, evidencebook.Filter{FromSeq: 1, ToSeq: book.Size()})
		if err != nil {
			return nil, err
		}
		for i, r := range recs {
			rec, kind, err := v1Payload(ctx, book, r)
			if err != nil {
				return nil, err
			}
			if i == 0 {
				if a, ok := asAgree(rec.Body); kind != payloadV1 || !ok || a.Kind != KindAgreement || rec.Block.DealID != dealID {
					break
				}
			}
			if s := rec.Block.Seen; kind == payloadV1 && s.V != nil {
				out = append(out, *s.V)
			}
		}
	}
	return out, nil
}

// CounterpartyRefusedNow reports whether an agreement held for the deal book
// logID, from the counterparty its own agreement names, does not name the
// holder: a status value stored before that was checked may still count it.
func CounterpartyRefusedNow(ctx context.Context, shelf *evidencebook.Shelf, logID string) (bool, error) {
	book, err := shelf.Open(ctx, logID)
	if err != nil {
		return false, err
	}
	first, err := book.Query(ctx, evidencebook.Filter{FromSeq: 1, ToSeq: 1})
	if err != nil || len(first) != 1 {
		return false, err
	}
	rec, kind, err := v1Payload(ctx, book, first[0])
	if err != nil || kind != payloadV1 {
		return false, ownRecordErr(first[0].RecordID, err)
	}
	ag, ok := asAgree(rec.Body)
	if !ok || ag.CounterpartyKey.V == nil {
		return false, nil
	}
	sealed, err := book.Sealed(ctx, first[0].RecordID)
	if err != nil {
		return false, ownRecordErr(first[0].RecordID, err)
	}
	payload, _, err := Encode(rec)
	if err != nil {
		return false, err
	}
	pair, err := BookPair(sealed, payload, SignerKeys(shelf)...)
	if err != nil {
		return false, &OwnRecordError{ID: first[0].RecordID, Err: err}
	}
	mine, err := VerifyBook(pair)
	if err != nil {
		return false, err
	}
	why, err := CounterpartyRefusal(ctx, shelf, rec.Block.DealID, *ag.CounterpartyKey.V, mine.KeyID)
	return why != "", err
}

// CounterpartyRefusal is why the agreement held for the deal from sender does
// not count: it does not name holder (RefusedNamesAnother or
// RefusedNamesNoOne) or match the offer (RefusedDiffersFromOffer), why that
// cannot be told (RefusedNotTraced), or "".
func CounterpartyRefusal(ctx context.Context, shelf *evidencebook.Shelf, dealID, sender, holder string) (string, error) {
	held, err := shelf.HeldByDeal(ctx, dealID)
	if err != nil {
		return "", err
	}
	seen, err := dealSeen(ctx, shelf, dealID)
	if err != nil {
		return "", err
	}
	offers := shelfOffers(ctx, shelf, nil)
	_, why := namingHolder(held, sender, holder, seen, offers)
	return why, offers.err
}

// receivedAt is when h was received, to the microsecond: the receipt times
// every implementation reads alike.
func receivedAt(h evidencebook.HeldRecord) time.Time {
	return h.ReceivedAt.Truncate(time.Microsecond)
}

// ChooseCounterpartyLog is the one selection every reader of the other
// side's book uses (the status provider, the exported half, deal receive):
// among the logs of sender's records held for the deal that open with an
// agreement, the log holding a record the holder's own records name in seen
// (ownSeen); else the log whose held records were received earliest. An
// author picks its own log id, so log id order never decides; two stamps
// equal to the nanosecond, which one receive cannot give another, fall to the
// lower log id. seen is signed history, and the holder derives it from the
// log it first received.
func ChooseCounterpartyLog(held []evidencebook.HeldRecord, sender string, ownSeen []string) CounterpartyChoice {
	logs := AgreementLogs(held, sender)
	if len(logs) < 2 {
		if len(logs) == 1 {
			return CounterpartyChoice{Log: logs[0]}
		}
		return CounterpartyChoice{}
	}
	first := map[string]time.Time{}
	named := map[string]bool{}
	for _, h := range held {
		if h.SenderKey != sender || !slices.Contains(logs, h.LogID) {
			continue
		}
		if t, ok := first[h.LogID]; !ok || receivedAt(h).Before(t) {
			first[h.LogID] = receivedAt(h)
		}
		if slices.Contains(ownSeen, h.Digest) {
			named[h.LogID] = true
		}
	}
	earliest := func(only bool) string {
		pick := ""
		for _, l := range logs { // log id order: the first of equal stamps wins
			if only && !named[l] {
				continue
			}
			if pick == "" || first[l].Before(first[pick]) {
				pick = l
			}
		}
		return pick
	}
	c := CounterpartyChoice{Log: earliest(true), Basis: ConflictNamed}
	byOrder := earliest(false)
	if c.Log == "" || c.Log == byOrder {
		c.Log, c.Basis = byOrder, ConflictFirstReceived
	}
	for _, l := range logs {
		if l != c.Log {
			c.Others = append(c.Others, l)
		}
	}
	return c
}

// counterpartyAgreementLog is ChooseCounterpartyLog's log and its others.
func counterpartyAgreementLog(held []evidencebook.HeldRecord, sender string, ownSeen []string) (string, []string) {
	c := ChooseCounterpartyLog(held, sender, ownSeen)
	return c.Log, c.Others
}

// seenOfRecords are the record ids the records name in seen.
func seenOfRecords(recs []StatusRecord) []string {
	var out []string
	for _, r := range recs {
		if s := r.Record.Block.Seen; s.V != nil {
			out = append(out, *s.V)
		}
	}
	return out
}

// counted is sender's counted prefix of logID, as far as this deal's held
// records reach it: from position 1, each record the one held record that
// follows the last, up to the prefix's size and before any fork. It stops,
// never fails, at a counted record not held for the deal: one of another
// deal in the same log, one received after the held records were read, or
// one forgotten under retention. Data another party or retention controls
// must not stop the stamp.
func counted(ctx context.Context, shelf *evidencebook.Shelf, held []evidencebook.HeldRecord, sender, logID string) ([]heldBookRecord, error) {
	out, _, err := countedWith(ctx, shelf, held, sender, logID)
	return out, err
}

// namedBranch is the branch of sender's book logID, forked at its first
// record, that the holder's own book names as received: the branch
// branchNamed picks from every own record's seen (an offerer's agreement
// names the acceptor's agreement it saw; an acceptor's later records name
// the offerer's), as the adjudicator's GatherCase reads it. A book naming
// none of the held records reads the one first record held, when only one
// chains from seq 1; nil when two do, or when the book names two branches.
func namedBranch(held []evidencebook.HeldRecord, sender, logID string, own []ownRecord) []heldBookRecord {
	reads := map[string]BookRead{}
	pairs := map[string][]byte{}
	for _, h := range held {
		if h.SenderKey != sender || h.LogID != logID {
			continue
		}
		if b, err := VerifyBook(h.Record); err == nil && b.RecordID == h.Digest {
			reads[b.RecordID], pairs[b.RecordID] = b, h.Record
		}
	}
	dropUnlinked(reads)
	chained := map[string]BookRead{}
	for id, b := range reads {
		if branchTo(reads, id) != nil {
			chained[id] = b
		}
	}
	var named []string
	for _, o := range own {
		if s := o.rec.Record.Block.Seen; s.V != nil {
			named = append(named, *s.V)
		}
	}
	branch, _, _, err := branchNamed(chained, named, "")
	if err != nil {
		return nil
	}
	out := make([]heldBookRecord, len(branch))
	for i, b := range branch {
		out[i] = heldBookRecord{rec: StatusRecord{Record: b.Record, RecordID: b.RecordID}, pair: pairs[b.RecordID]}
	}
	return out
}

// countedWith is counted with the counted prefix it walked.
func countedWith(ctx context.Context, shelf *evidencebook.Shelf, held []evidencebook.HeldRecord, sender, logID string) ([]heldBookRecord, evidencebook.CountedPrefix, error) {
	prefix, err := shelf.CountedPrefix(ctx, sender, logID)
	if err != nil {
		return nil, prefix, err
	}
	limit := prefix.Size
	if prefix.ForkAt > 0 && prefix.ForkAt-1 < limit {
		limit = prefix.ForkAt - 1
	}
	next := map[string][]evidencebook.HeldRecord{} // prev -> held records that follow it
	for _, h := range held {
		if h.SenderKey == sender && h.LogID == logID {
			next[h.Prev] = append(next[h.Prev], h)
		}
	}
	var out []heldBookRecord
	var last BookRead
	prev := ""
	for pos := uint64(1); pos <= limit; pos++ {
		cands := next[prev]
		if len(cands) != 1 || cands[0].Position != pos {
			break
		}
		h := cands[0]
		b, err := VerifyBook(h.Record)
		if err != nil || pos > 1 && !follows(last, b) {
			break
		}
		last = b
		out = append(out, heldBookRecord{rec: StatusRecord{Record: b.Record, RecordID: h.Digest}, pair: h.Record})
		prev = h.Digest
	}
	return out, prefix, nil
}

// caseBook is the adjudicator's rulings and challenge decisions of the deal that either side has
// named arriving (a statement whose names.ruling cites one, in the holder's
// book or the counterparty's counted prefix), each timed by the earliest
// such naming, in case book order; and the rows whose case book forked with
// different first final rulings; and how many counted rulings neither book
// names. The side a ruling goes against cannot keep it out by not naming it
// while the other side names it (Sherlock2's twin, PR 4c-2b-2 review); a
// ruling neither side has named is not an input yet, and the receive call is
// to name it (#527). Until it does, the count says one is held, so an open
// outcome is never shown as unresolved.
func caseBook(ctx context.Context, shelf *evidencebook.Shelf, held []evidencebook.HeldRecord, adjudicator string, own, theirs []StatusRecord) ([]StatusRecord, []string, int, int, error) {
	var records []StatusRecord
	var conflicting []string
	// Every held log of the adjudicator: receive keeps a ruling only on the
	// deal's one case log (CaseLogID), and this reader stays general.
	for _, logID := range logsOf(held, adjudicator, func(r Record) bool { return r.Block.RecordType == TypeRuling }) {
		recs, err := counted(ctx, shelf, held, adjudicator, logID)
		if err != nil {
			return nil, nil, 0, 0, err
		}
		for _, r := range recs {
			if t := r.rec.Record.Block.RecordType; t == TypeRuling || t == TypeChallengeDecision {
				records = append(records, r.rec)
			}
		}
		rows, err := forkedFinals(held, adjudicator, logID)
		if err != nil {
			return nil, nil, 0, 0, err
		}
		conflicting = append(conflicting, rows...)
	}
	slices.Sort(conflicting)
	conflicting = slices.Compact(conflicting)
	out, err := namedRulings(records, own, theirs)
	if err != nil {
		return nil, nil, 0, 0, err
	}
	rulings, decisions := countTypes(records)
	namedR, namedD := countTypes(out)
	// What the decisions discard is read over every record, the unnamed ones
	// too, and left out after the counts, which it stays in.
	if out, err = withoutDiscarded(records, out, own, theirs); err != nil {
		return nil, nil, 0, 0, err
	}
	return out, conflicting, rulings - namedR, decisions - namedD, nil
}

// countTypes is how many of records are rulings and how many decisions.
func countTypes(records []StatusRecord) (rulings, decisions int) {
	for _, r := range records {
		if r.Record.Block.RecordType == TypeChallengeDecision {
			decisions++
		} else {
			rulings++
		}
	}
	return rulings, decisions
}

// withoutDiscarded is named without what the case books' decisions discard
// (decisions.never and decisions.later), read over every record of them: a
// replacement, and a decision on a challenge another one took.
func withoutDiscarded(records, named, own, theirs []StatusRecord) ([]StatusRecord, error) {
	entries := make([]caseEntry, len(records))
	for i, r := range records {
		d, err := Digest(r.Record)
		if err != nil {
			return nil, err
		}
		entries[i] = caseEntry{rec: r.Record, digest: d}
	}
	challenged, err := challengedOf(own, theirs)
	if err != nil {
		return nil, err
	}
	said := decisionsIn(entries, challenged)
	drop := map[string]bool{}
	for i, e := range entries {
		drop[e.digest] = said.never[e.digest] || said.later[i]
	}
	var out []StatusRecord
	for _, r := range named {
		d, err := Digest(r.Record)
		if err != nil {
			return nil, err
		}
		if !drop[d] {
			out = append(out, r)
		}
	}
	return out, nil
}

// namedRulings is the rulings either book names arriving, in case book
// order, each timed by the earliest naming.
func namedRulings(rulings, own, theirs []StatusRecord) ([]StatusRecord, error) {
	namedAt := map[naming]StatusTime{}
	for _, book := range [][]StatusRecord{own, theirs} {
		for _, r := range book {
			if n := namedByAdjudicator(r.Record); n.digest != "" {
				if t, seen := namedAt[n]; !seen || earlier(r.Time, t) {
					namedAt[n] = r.Time
				}
			}
		}
	}
	var out []StatusRecord
	for _, r := range rulings {
		d, err := Digest(r.Record)
		if err != nil {
			return nil, err
		}
		if t, ok := namedAt[naming{r.Record.Block.RecordType, d}]; ok {
			r.Time = t
			out = append(out, r)
		}
	}
	return out, nil
}

// earlier reports whether a is an earlier naming time than b: a known time
// before a stamp (a stamp's time is not known yet), else the earlier known
// time or the lower stamp. Every stamp here is the holder's own.
func earlier(a, b StatusTime) bool {
	switch {
	case a.Known != "" && b.Known != "":
		return a.Known < b.Known
	case a.Known != "" || b.Known != "":
		return a.Known != ""
	}
	return a.Stamp < b.Stamp
}

// forkedFinals is the rows whose first final ruling differs between two
// branches of the adjudicator's case book the holder holds (design §8, "A
// forked case book"): each branch, from position 1 to a record no other
// held record follows, unbroken (a run after a gap is no branch), applies
// its own first final ruling per row, as
// rowstatus does, and two branches conflict on a row when both have one and
// their decisions (value, against, remedy) differ.
func forkedFinals(held []evidencebook.HeldRecord, adjudicator, logID string) ([]string, error) {
	type node struct {
		prev   string
		ruling *RulingBody
	}
	nodes := map[string]node{}
	followed := map[string]bool{}
	// A record that is not the record after the one it cites is left out
	// before the branches are read, so it hides no leaf.
	reads := map[string]BookRead{}
	for _, h := range held {
		if h.SenderKey == adjudicator && h.LogID == logID {
			if b, err := VerifyBook(h.Record); err == nil {
				reads[h.Digest] = b
			}
		}
	}
	dropUnlinked(reads)
	for _, h := range held {
		if h.SenderKey != adjudicator || h.LogID != logID {
			continue
		}
		b, ok := reads[h.Digest]
		if !ok {
			continue
		}
		rb, _ := bodyOf[RulingBody](b.Record.Body)
		// A stepped_in ruling is none here: refused with no backup, and with
		// one no ruling counts.
		if rb != nil && rb.SteppedIn != "" {
			rb = nil
		}
		nodes[h.Digest] = node{prev: h.Prev, ruling: rb}
		followed[h.Prev] = true
	}
	decision := func(rb *RulingBody) string {
		raw, _ := json.Marshal(struct {
			Value   string        `json:"value"`
			Against Null[string]  `json:"against"`
			Remedy  *RulingRemedy `json:"remedy"`
		}{rb.Value, rb.Against, rb.Remedy})
		return string(raw)
	}
	firsts := map[string]map[string]bool{} // row -> the first final decisions across branches
	for leaf := range nodes {
		if followed[leaf] {
			continue
		}
		var chain []node
		whole := false
		for d := leaf; ; {
			n, ok := nodes[d]
			if !ok {
				break // a gap: this chain does not reach position 1
			}
			chain = append(chain, n)
			if n.prev == "" {
				whole = true
				break
			}
			d = n.prev
		}
		// Only a branch from position 1 applies its own first final: a run
		// after a gap (records received out of order, or forgotten) is the
		// tail of a branch whose first final it may not hold (Codex and the
		// Claude stand-in, PR 4c-2b-2 review round 2).
		if !whole {
			continue
		}
		seen := map[string]bool{}
		for k := len(chain) - 1; k >= 0; k-- {
			rb := chain[k].ruling
			if rb == nil || !rb.Final || seen[rb.Row] {
				continue
			}
			seen[rb.Row] = true
			if firsts[rb.Row] == nil {
				firsts[rb.Row] = map[string]bool{}
			}
			firsts[rb.Row][decision(rb)] = true
		}
	}
	var out []string
	for row, ds := range firsts {
		if len(ds) > 1 {
			out = append(out, row)
		}
	}
	slices.Sort(out)
	return out, nil
}

// statesLegAndStatus says a book pair's settlement member states its leg and
// status, each as text.
func statesLegAndStatus(pair []byte) bool {
	var p struct {
		Record map[string]any `json:"record"`
	}
	if json.Unmarshal(pair, &p) != nil {
		return false
	}
	member, _ := p.Record[SettlementMember].(map[string]any)
	_, leg := member["leg"].(string)
	_, status := member["status"].(string)
	return leg && status
}

// otherTerms are the record digests, sorted, of the settles held that do not
// answer the offer's terms leg (StatusBooks.OtherTerms). Without the offer's
// pair no settle can be read as answering it, so all are. Without exactly one
// payment row in the offer, so is a settle whose settlement member states no leg or
// status, which a page cannot show as a leg.
func (p *StatusProvider) otherTerms(ctx context.Context, offer Record, own []ownRecord, theirs []heldBookRecord) ([]string, error) {
	od, err := Digest(offer)
	if err != nil {
		return nil, err
	}
	var pair []byte
	if p.OfferPair != nil {
		if pair, err = p.OfferPair(ctx, od); err != nil {
			return nil, err
		}
	}
	terms, held := "", pair != nil
	if held {
		sent, err := VerifySent(pair, nil)
		if err != nil {
			return nil, err
		}
		terms = sent.CapsuleID
	}
	of, _ := asPropose(offer.Body)
	unchecked := len(PaymentRows(of.TermsRows)) != 1
	var legs [][]byte
	for _, o := range own {
		legs = append(legs, o.pair)
	}
	for _, t := range theirs {
		legs = append(legs, t.pair)
	}
	var out []string
	for _, raw := range legs {
		read, err := VerifyBook(raw)
		if err != nil {
			return nil, err
		}
		if body, ok := bodyOf[SettleBody](read.Record.Body); ok && body != nil && (!held || termsRefOf(raw) != terms || unchecked && !statesLegAndStatus(raw)) {
			out = append(out, read.Digest)
		}
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// payments runs each payment row's check over both books, when the host
// gives the offer's sent pair (design §6.3). It returns nil only when no
// check could run at all (no pair, or no payment rows), and a map, empty or
// not, otherwise, with a row left out when no acceptor key is known yet:
// paymentsNotRun tells the two apart by exactly that.
func (p *StatusProvider) payments(ctx context.Context, offer Record, ag AgreeBody, own []ownRecord, theirs []heldBookRecord) (map[string]PaymentResult, error) {
	of, _ := asPropose(offer.Body)
	rows := PaymentRows(of.TermsRows)
	if p.OfferPair == nil || len(rows) == 0 {
		return nil, nil
	}
	od, err := Digest(offer)
	if err != nil {
		return nil, err
	}
	pair, err := p.OfferPair(ctx, od)
	if err != nil || pair == nil {
		return nil, err
	}
	acceptor := ""
	if ag.Side == SideOfferer {
		if ag.CounterpartyKey.V != nil {
			acceptor = *ag.CounterpartyKey.V
		}
	} else if b, err := VerifyBook(own[0].pair); err == nil {
		acceptor = b.KeyID
	}
	var legs [][]byte
	for _, o := range own {
		legs = append(legs, o.pair)
	}
	for _, t := range theirs {
		legs = append(legs, t.pair)
	}
	out := map[string]PaymentResult{}
	for _, row := range rows {
		res, err := PaymentCheck(PaymentInput{Offer: pair, OfferDigest: od, AcceptorKey: acceptor, Row: row, Legs: legs})
		var se *StageError
		if errors.As(err, &se) && acceptor == "" {
			continue // no acceptor key known yet: not run
		}
		if err != nil {
			return nil, err
		}
		out[row] = res
	}
	return out, nil
}

// journalOf is the journal a status input hands over: read across its
// windows (Journals), or the one journal book of an input that sets only
// Journal.
func journalOf(in evidencebook.StatusInput) evidencebook.JournalReader {
	if in.Journals != nil {
		return in.Journals
	}
	if in.Journal != nil {
		return in.Journal
	}
	return nil
}

// Status is the status value of the holder's deal book logID (design §8.1)
// as it stands now: the value BookValues gives the next stamp, built from
// what the shelf holds, without a stamp. It writes nothing and needs no
// checkpoint. It refuses a book that is not a v1 deal book and a shelf with
// no journal (it never creates one), and reports ErrBusy when what it reads
// kept changing while it was read. Each shelf call takes the shelf's lock,
// so it is never called from a stamp or a Receive.
func (p *StatusProvider) Status(ctx context.Context, logID string) (StatusValue, error) {
	if p.Shelf == nil {
		return StatusValue{}, fmt.Errorf("xdealv1: the status provider has no shelf")
	}
	book, err := p.Shelf.Open(ctx, logID)
	if err != nil {
		return StatusValue{}, err
	}
	first, err := book.Query(ctx, evidencebook.Filter{FromSeq: 1, ToSeq: 1})
	if err != nil {
		return StatusValue{}, err
	}
	notV1 := fmt.Errorf("xdealv1: status: book %s is not an x-deal-v1 deal book", logID)
	if len(first) != 1 {
		return StatusValue{}, notV1
	}
	journal, err := p.Shelf.ExistingJournalView(ctx)
	if err != nil {
		return StatusValue{}, err
	}
	if journal == nil {
		return StatusValue{}, fmt.Errorf("xdealv1: status: the shelf has no journal, which holds the deal's offer")
	}
	// A read takes several shelf calls (the holder's book, what is held of
	// the deal, the counterparty's counted prefix and proofs), each under the
	// lock on its own, so a record received between two of them can make one
	// read disagree with itself. The value is the one two reads in a row
	// agree on, with the holder's book the same size throughout.
	var last []byte
	for attempt := 0; attempt < 5; attempt++ {
		size := book.Size()
		b, _, _, pairs, ok, err := p.statusBooks(ctx, evidencebook.StatusInput{BookID: first[0].RecordID, LogID: logID, Book: book, Journals: journal})
		if err != nil {
			return StatusValue{}, err
		}
		if !ok {
			return StatusValue{}, notV1
		}
		if err := p.ownOfferSigned(ctx, journal, b, pairs[b.Own[0].RecordID]); err != nil {
			return StatusValue{}, err
		}
		if book.Size() != size {
			last = nil
			continue
		}
		v, err := BuildStatus(b)
		if err != nil {
			return StatusValue{}, err
		}
		now, err := jcsJSON(v)
		if err != nil {
			return StatusValue{}, err
		}
		if bytes.Equal(now, last) {
			return v, nil
		}
		last = now
	}
	return StatusValue{}, fmt.Errorf("%w: status: book %s kept changing while it was read", evidencebook.ErrBusy, logID)
}

// conflictOf is the report's conflict member for a second agreement: why the
// counted agreement counts, its record id (left out while nothing of the
// selected book counts), and the other agreements by log and record id.
func conflictOf(held []evidencebook.HeldRecord, sender string, c CounterpartyChoice, theirs []heldBookRecord) *ReportConflict {
	cf := &ReportConflict{Basis: c.Basis}
	if len(theirs) > 0 {
		cf.Agreement = theirs[0].rec.RecordID
	}
	for _, l := range c.Others {
		cf.Others = append(cf.Others, ReportOtherAgreement{LogID: l, RecordID: agreementRecordID(held, sender, l)})
	}
	return cf
}

// agreementRecordID is the record id of the agreement that opens sender's log
// logID as held for the deal: the lowest when a fork holds two at position 1.
func agreementRecordID(held []evidencebook.HeldRecord, sender, logID string) string {
	id := ""
	for _, h := range held {
		if h.SenderKey != sender || h.LogID != logID || h.Position != 1 {
			continue
		}
		if b, err := VerifyBook(h.Record); err != nil || b.RecordID != h.Digest {
			continue
		} else if r, ok := asAgree(b.Record.Body); !ok || r.Kind != KindAgreement {
			continue
		}
		if id == "" || h.Digest < id {
			id = h.Digest
		}
	}
	return id
}
