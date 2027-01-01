// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/action-state-group/actionstate/deal/go/internal/unmatched"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// ErrReceivedChanged is a received record that is no longer as it was received.
var ErrReceivedChanged = unmatched.ErrReceivedChanged

// receivedAsKept refuses (unmatched.Error) a deal with a record held for it that
// is not the signed record it was checked as when it was received, held where
// that places it, whoever it is held as sent by; and one with a record missing
// that the store's count of the sender's book or, where namedWereHeld, the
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
	var changed, missing []unmatched.Record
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
		return &unmatched.Error{Records: changed}
	}
	var other, referee string
	if k := ag.CounterpartyKey.V; k != nil {
		other = *k
	}
	if a := ag.Adjudicator.V; a != nil {
		referee = a.KeyID
	}
	if p.namedWereHeld {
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
	slices.SortFunc(missing, func(a, b unmatched.Record) int { return strings.Compare(a.ID, b.ID) })
	return &unmatched.Error{Records: slices.Compact(missing)}
}

// heldAsReceived is whether a held record is the signed record it was checked as
// when it was received, held where that places it; if not, what is known of it.
func heldAsReceived(h evidencebook.HeldRecord) (read, unmatched.Record, bool) {
	rd, err := readPair(h.Record)
	if err != nil {
		return rd, unmatched.Record{ID: h.Digest, From: h.SenderKey}, false
	}
	placed := rd.placed()
	placed.Offer = h.Offer // the store takes the mark off an answered offer
	return rd, unmatched.Record{ID: h.Digest, From: placed.SenderKey}, placed == h.ReceivedRecord
}

// ownOfferSigned refuses (unmatched.OwnError) a deal whose agreed offer, in the
// holder's own journal, is no longer under the signature of the key that signed
// the holder's agreement, pair, or of two keys the holder trusts
// (unmatched.SignersTrusted): no other reading of a report checks that one. A checkpoint's status doesn't either, since it is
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
		by := signerOf(signed)
		if by != signer && (p.signersTrusted == nil || !p.signersTrusted(by) || !p.signersTrusted(signer)) {
			return &unmatched.OwnError{ID: r.RecordID, Err: errors.New("it is signed with another key than the agreement")}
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
func (p *StatusProvider) namedNotHeld(ctx context.Context, own []ownRecord, byID map[string]BookRead, digests map[string]bool, other, referee string) ([]unmatched.Record, error) {
	var out []unmatched.Record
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
					out = append(out, unmatched.Record{ID: id, From: other, NotHeld: true})
				}
			}
		}
		st, ok := bodyOf[StatementBody](rec.Body)
		if !ok || st.Names == nil {
			continue
		}
		for _, ref := range []*Ref{st.Names.Ruling, st.Names.ChallengeDecision} {
			if ref != nil && !digests[ref.Digest] {
				out = append(out, unmatched.Record{ID: ref.Digest, From: referee, NotHeld: true})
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

// offerPairAsKept refuses (unmatched.Error) where the host's own copy of a
// received offer is another than the one the agreement cites. None kept is fine.
func (p *StatusProvider) offerPairAsKept(ctx context.Context, digest string) error {
	pair, err := p.OfferPair(ctx, digest)
	if err != nil || pair == nil {
		return err
	}
	sent, err := VerifySent(pair, nil)
	if err != nil || sent.Digest != digest {
		return &unmatched.Error{Records: []unmatched.Record{{ID: digest}}}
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
	return &unmatched.Error{Records: []unmatched.Record{{ID: digest}}}
}

// placesNotHeld are the places the store counts in the other side's books of
// the deal, or in its referee's case book, that hold no record of the deal.
func (p *StatusProvider) placesNotHeld(ctx context.Context, deal string, held []evidencebook.HeldRecord, other, referee, caseLog string) ([]unmatched.Record, error) {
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
	var out []unmatched.Record
	for _, l := range logs {
		for pos := uint64(1); pos <= counted[l]; pos++ {
			if !at[place{l, pos}] {
				out = append(out, unmatched.Record{From: l.sender, NotHeld: true})
			}
		}
	}
	return out, nil
}
