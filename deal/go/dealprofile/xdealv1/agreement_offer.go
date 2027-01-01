package xdealv1

import (
	"context"
	"errors"
	"slices"

	"github.com/action-state-group/actionstate/deal/go/internal/unmatched"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// offerLookup finds, on the holder's shelf, the offer an agreement cites: one
// received sent whole, or the holder's own in its journal, newest first. A
// status, which a stamp asks for while the shelf is busy, hands its journal;
// elsewhere the shelf's is read. err
// is set when the offer was not found and a journal record could not be read.
type offerLookup struct {
	ctx     context.Context
	shelf   *evidencebook.Shelf
	journal evidencebook.JournalReader
	found   map[string]*Record
	err     error
}

func shelfOffers(ctx context.Context, shelf *evidencebook.Shelf, journal evidencebook.JournalReader) *offerLookup {
	return &offerLookup{ctx: ctx, shelf: shelf, journal: journal, found: map[string]*Record{}}
}

func (l *offerLookup) of(digest string) (Record, bool) {
	if l == nil {
		return Record{}, false
	}
	r, done := l.found[digest]
	if !done {
		var err error
		if r, err = l.read(digest); err != nil {
			l.err = errors.Join(l.err, err)
			return Record{}, false
		}
		l.found[digest] = r
	}
	if r == nil {
		return Record{}, false
	}
	return *r, true
}

func (l *offerLookup) read(digest string) (*Record, error) {
	held, err := l.shelf.HeldFirst(l.ctx, SentLogPrefix+digest)
	if err != nil {
		return nil, err
	}
	for _, h := range held {
		if s, err := VerifySent(h.Record, nil); err == nil && s.Digest == digest {
			return &s.Record, nil
		}
	}
	journal := l.journal
	if journal == nil {
		view, err := l.shelf.ExistingJournalView(l.ctx)
		if errors.Is(err, evidencebook.ErrNotFound) || (err == nil && view == nil) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		journal = view
	}
	var unread error
	for n := journal.Size(); n >= 1; n-- {
		records, err := journal.Query(l.ctx, evidencebook.Filter{FromSeq: n, ToSeq: n})
		if err != nil {
			return nil, err
		}
		for _, r := range records {
			if !slices.Contains(r.Header.PayloadCommitments, digest) {
				continue // another deal's, damaged or not
			}
			rec, kind, err := v1Payload(l.ctx, journal, r)
			if err != nil {
				unread = unmatched.Own(r.RecordID, err)
				continue
			}
			if _, ok := asPropose(rec.Body); kind == payloadV1 && ok {
				if d, err := Digest(rec); err == nil && d == digest {
					return &rec, nil
				}
			}
		}
	}
	return nil, unread
}

// agreementFault is why an agreement of the other side does not count for
// holder: it does not name it (RefusedNamesAnother, RefusedNamesNoOne), or
// its rows, witnesses, adjudicator or forums are not those of the offer it
// cites (CheckAgreement, RefusedDiffersFromOffer); or "". An agreement citing
// an offer that is not held is left to the checks that need that offer.
func agreementFault(rec Record, holder string, offers *offerLookup) string {
	a, ok := asAgree(rec.Body)
	if !ok {
		return ""
	}
	if !namesCounterparty(a, holder) {
		if a.CounterpartyKey.V == nil {
			return RefusedNamesNoOne
		}
		return RefusedNamesAnother
	}
	offer, held := offers.of(a.Offer.Digest)
	if !held {
		return ""
	}
	// What the agreement saw is its own here: whether it joins the holder's
	// agreement is the start rule's to say.
	var seen string
	if s := rec.Block.Seen; s.V != nil {
		seen = *s.V
	}
	if CheckAgreement(rec, offer, seen) != nil {
		return RefusedDiffersFromOffer
	}
	return ""
}
