// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/action-state-group/capsule-evidence/go/artifact"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// ErrReceivedChanged is a received record that is no longer as it was received.
var ErrReceivedChanged = errors.New("xdealv1: a received record is not held as it was received")

// UnmatchedRecord is a received record of a deal that isn't held as it was
// received, or isn't held at all.
type UnmatchedRecord struct {
	// ID is the record id it is held under. For an agreed offer, a ruling or a
	// challenge decision that isn't held it is the record digest, all that the
	// holder's own book names of it; "" where only its place is known.
	ID string
	// From is its signer's key id: as its content says while that verifies, else
	// as it is held, or as the holder's book implies.
	From    string
	NotHeld bool
}

// UnmatchedError is a deal whose received records are not all as they were
// received: nothing is concluded of it. It is an ErrReceivedChanged.
type UnmatchedError struct{ Records []UnmatchedRecord }

func (e *UnmatchedError) Error() string {
	var ids []string
	for _, r := range e.Records {
		ids = append(ids, r.ID)
	}
	return ErrReceivedChanged.Error() + ": " + strings.Join(ids, ", ")
}

// Is makes every UnmatchedError an ErrReceivedChanged.
func (e *UnmatchedError) Is(target error) bool { return target == ErrReceivedChanged }

// OwnRecordError is a sealed record of the holder's own, of this deal, that
// can't be read as it was sealed, for the reason Err.
type OwnRecordError struct {
	ID  string
	Err error
}

func (e *OwnRecordError) Error() string { return "xdealv1: own record " + e.ID + ": " + e.Err.Error() }

func (e *OwnRecordError) Unwrap() error { return e.Err }

// ownRecordErr is err, as the OwnRecordError of record id where it says that
// what is stored is not what was sealed, and not where the read itself failed.
func ownRecordErr(id string, err error) error {
	if errors.Is(err, evidencebook.ErrCorrupt) || errors.Is(err, artifact.ErrCorrupt) || errors.Is(err, artifact.ErrDigestMismatch) {
		return &OwnRecordError{ID: id, Err: err}
	}
	return err
}

// OwnAsSealed reads each record of the holder's deal book logID and its
// signature, and names the first that is no longer as it was sealed
// (OwnRecordError). Reading for a conclusion finds the same, though not always
// with the record's name; this is for saying which one it was.
func (p *StatusProvider) OwnAsSealed(ctx context.Context, logID string) error {
	book, err := p.Shelf.Open(ctx, logID)
	if err != nil {
		return err
	}
	journal, err := p.Shelf.ExistingJournalView(ctx)
	if err != nil {
		return err
	}
	_, err = p.ownBook(ctx, evidencebook.StatusInput{LogID: logID, Book: book, Journals: journal})
	return err
}

// receivedAsKept refuses (UnmatchedError) a deal with a record held for it that
// is not the signed record it was checked as when it was received, held where
// that places it, whoever it is held as sent by; and one with a record missing
// that the store's count of the sender's book or, where NamedWereHeld, the
// holder's own book shows.
// own are the holder's records of the deal, the agreement first.
func (p *StatusProvider) receivedAsKept(ctx context.Context, own []ownRecord) error {
	first := own[0].rec.Record
	ag, _ := asAgree(first.Body)
	deal := first.Block.DealID
	held, err := p.Shelf.HeldByDeal(ctx, deal)
	if err != nil {
		return err
	}
	var changed, missing []UnmatchedRecord
	byID, digests := map[string]BookRead{}, map[string]bool{}
	for _, h := range held {
		rd, r, ok := heldAsReceived(h)
		if !ok {
			changed = append(changed, r)
			continue
		}
		if rd.book != nil {
			byID[h.Digest], digests[rd.book.Digest] = *rd.book, true
		}
	}
	if len(changed) > 0 { // one of them may be the one that seems to be missing
		return &UnmatchedError{Records: changed}
	}
	var other, referee string
	if k := ag.CounterpartyKey.V; k != nil {
		other = *k
	}
	if a := ag.Adjudicator.V; a != nil {
		referee = a.KeyID
	}
	if p.NamedWereHeld {
		if missing, err = p.namedNotHeld(ctx, own, byID, digests, other, referee); err != nil {
			return err
		}
	}
	if len(missing) == 0 {
		if missing, err = p.placesNotHeld(ctx, deal, held, other, referee, CaseLogID(ag.Offer.Digest, referee)); err != nil {
			return err
		}
	}
	if len(missing) == 0 {
		return nil
	}
	slices.SortFunc(missing, func(a, b UnmatchedRecord) int { return strings.Compare(a.ID, b.ID) })
	return &UnmatchedError{Records: slices.Compact(missing)}
}

// heldAsReceived is whether a held record is the signed record it was checked as
// when it was received, held where that places it; if not, what is known of it.
func heldAsReceived(h evidencebook.HeldRecord) (read, UnmatchedRecord, bool) {
	rd, err := readPair(h.Record)
	if err != nil {
		return rd, UnmatchedRecord{ID: h.Digest, From: h.SenderKey}, false
	}
	placed := rd.placed()
	placed.Offer = h.Offer // the store takes the mark off an answered offer
	return rd, UnmatchedRecord{ID: h.Digest, From: placed.SenderKey}, placed == h.ReceivedRecord
}

// ownOfferSigned refuses (OwnRecordError) a deal whose agreed offer, in the
// holder's own journal, is no longer under the signature of the key that signed
// the holder's agreement, pair: no other reading of a report checks that one. A checkpoint's status doesn't either, since it is
// worked out under the shelf's lock, which the journal's sealed records need.
func (p *StatusProvider) ownOfferSigned(ctx context.Context, journal evidencebook.JournalReader, b StatusBooks, pair []byte) error {
	if ag, ok := asAgree(b.Own[0].Record.Body); !ok || ag.Side != SideOfferer {
		return nil
	}
	digest, err := Digest(b.Offer)
	if err != nil {
		return err
	}
	var agreement struct {
		Record json.RawMessage `json:"record"`
	}
	if err := json.Unmarshal(pair, &agreement); err != nil {
		return err
	}
	signer := signerOf(agreement.Record)
	recs, err := journal.Query(ctx, evidencebook.Filter{FromSeq: 1, ToSeq: journal.Size()})
	if err != nil {
		return err
	}
	for _, r := range recs {
		if !slices.Contains(r.Header.PayloadCommitments, digest) {
			continue
		}
		signed, _, err := journalCapsule(ctx, p.Shelf, r)
		if err != nil {
			return err
		}
		if signerOf(signed) != signer {
			return &OwnRecordError{ID: r.RecordID, Err: errors.New("it is signed with another key than the agreement")}
		}
	}
	return nil
}

// signerOf is the key_id of a signed Capsule (signedCapsule), "" when it has none.
func signerOf(signed []byte) string {
	var c struct {
		KeyID string `json:"key_id"`
	}
	_ = json.Unmarshal(signed, &c)
	return c.KeyID
}

// namedNotHeld are the records the holder's own book names that aren't held:
// each one named in seen and every record before it in its book, and each
// ruling or challenge decision a statement names. byID are the records held for
// the deal, digests their record digests.
func (p *StatusProvider) namedNotHeld(ctx context.Context, own []ownRecord, byID map[string]BookRead, digests map[string]bool, other, referee string) ([]UnmatchedRecord, error) {
	var out []UnmatchedRecord
	for _, o := range own {
		rec := o.rec.Record
		if seen := rec.Block.Seen.V; seen != nil {
			id := *seen
			for b, ok := byID[id]; ok && id != ""; b, ok = byID[id] {
				id = b.Prev
			}
			if id != "" {
				gone, err := p.notHeld(ctx, id)
				if err != nil {
					return nil, err
				}
				if gone {
					out = append(out, UnmatchedRecord{ID: id, From: other, NotHeld: true})
				}
			}
		}
		st, ok := bodyOf[StatementBody](rec.Body)
		if !ok || st.Names == nil {
			continue
		}
		for _, ref := range []*Ref{st.Names.Ruling, st.Names.ChallengeDecision} {
			if ref != nil && !digests[ref.Digest] {
				out = append(out, UnmatchedRecord{ID: ref.Digest, From: referee, NotHeld: true})
			}
		}
	}
	return out, nil
}

// notHeld is whether the record id names nothing the store holds: not one it
// deleted on purpose, nor one held whole for another deal.
func (p *StatusProvider) notHeld(ctx context.Context, id string) (bool, error) {
	h, err := p.Shelf.ReceivedRecordOf(ctx, id)
	switch {
	case errors.Is(err, evidencebook.ErrDeleted):
		return false, nil
	case errors.Is(err, evidencebook.ErrNotFound):
		return true, nil
	case err != nil:
		return false, err
	}
	rd, err := readPair(h.Record)
	return err != nil || rd.placed().DealID != h.DealID, nil
}

// errOfferNotHeld is an agreed offer neither in the holder's journal nor among
// what it received.
type errOfferNotHeld struct{ digest string }

func (e errOfferNotHeld) Error() string {
	return "xdealv1: status: the deal's offer " + e.digest + " is not held"
}

// offerPairAsKept refuses (UnmatchedError) where the host's own copy of a
// received offer is another than the one the agreement cites. None kept is fine.
func (p *StatusProvider) offerPairAsKept(ctx context.Context, digest string) error {
	pair, err := p.OfferPair(ctx, digest)
	if err != nil || pair == nil {
		return err
	}
	sent, err := VerifySent(pair, nil)
	if err != nil || sent.Digest != digest {
		return &UnmatchedError{Records: []UnmatchedRecord{{ID: digest}}}
	}
	// The same terms sealed again are another Capsule, which no payment cites.
	held, err := p.Shelf.HeldFirst(ctx, SentLogPrefix+digest)
	if err != nil {
		return err
	}
	for _, h := range held {
		if s, err := VerifySent(h.Record, nil); err == nil && s.CapsuleID == sent.CapsuleID && s.KeyID == sent.KeyID {
			return nil
		}
	}
	return &UnmatchedError{Records: []UnmatchedRecord{{ID: digest}}}
}

// placesNotHeld are the places the store counts in the other side's books of
// the deal, or in its referee's case book, that hold no record of the deal.
func (p *StatusProvider) placesNotHeld(ctx context.Context, deal string, held []evidencebook.HeldRecord, other, referee, caseLog string) ([]UnmatchedRecord, error) {
	type log struct{ sender, id string }
	type place struct {
		log
		pos uint64
	}
	var logs []log
	if referee != "" {
		logs = append(logs, log{referee, caseLog})
	}
	for _, h := range held {
		if l := (log{h.SenderKey, h.LogID}); h.SenderKey == other && !strings.HasPrefix(h.LogID, SentLogPrefix) && !slices.Contains(logs, l) {
			logs = append(logs, l)
		}
	}
	counted := map[log]uint64{}
	for _, l := range logs {
		prefix, err := p.Shelf.CountedPrefix(ctx, l.sender, l.id)
		if err != nil {
			return nil, err
		}
		counted[l] = prefix.Size
	}
	// Read after the count: a record received between the two is in this one.
	held, err := p.Shelf.HeldByDeal(ctx, deal)
	if err != nil {
		return nil, err
	}
	at := map[place]bool{}
	for _, h := range held {
		at[place{log{h.SenderKey, h.LogID}, h.Position}] = true
	}
	var out []UnmatchedRecord
	for _, l := range logs {
		for pos := uint64(1); pos <= counted[l]; pos++ {
			if !at[place{l, pos}] {
				out = append(out, UnmatchedRecord{From: l.sender, NotHeld: true})
			}
		}
	}
	return out, nil
}
