// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"

	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// CaseLogPrefix begins the log id of an adjudicator's case book.
const CaseLogPrefix = "case/"

// caseLogTag separates the case log id's hash from any other SHA-256 over
// the same inputs.
const caseLogTag = Profile + "/case-log"

// CaseLogID is the log id of the case book in which the adjudicator whose key
// id is adjudicatorKeyID seals its rulings of the deal whose agreements cite
// the offer with record digest offerDigest (PROFILE.md §4, "The case book").
// It is one book per deal and adjudicator, so both parties compute the same id
// and refuse a ruling on any other log: a second, different ruling at the same
// place is then a fork of this one log, which the status reads
// (conflicting_final_rulings). The id is CaseLogPrefix and the first 16 bytes,
// lowercase hex, of SHA-256 over the tag, the offer digest and the key id,
// each followed by a zero byte. It does not contain the deal id, and an offer
// is of one deal only (CheckAgreement), so two deals never share one.
func CaseLogID(offerDigest, adjudicatorKeyID string) string {
	h := sha256.New()
	for _, part := range []string{caseLogTag, offerDigest, adjudicatorKeyID} {
		h.Write([]byte(part))
		h.Write([]byte{0})
	}
	return CaseLogPrefix + hex.EncodeToString(h.Sum(nil)[:16])
}

// HeldRuling is the ruling of the deal dealID whose record digest is digest,
// sealed by adjudicatorKey, among the records the holder holds for that deal:
// a ruling a statement names (StatementBody.Names) is found by the digest the
// statement holds. found false means the ruling is unavailable to this
// holder: it was never received, or it was deleted under retention. A reader
// shows that as "ruling unavailable", never as no ruling.
func HeldRuling(ctx context.Context, shelf *evidencebook.Shelf, dealID, adjudicatorKey, digest string) (read BookRead, found bool, err error) {
	held, err := shelf.HeldByDeal(ctx, dealID)
	if err != nil {
		return BookRead{}, false, err
	}
	for _, h := range held {
		if h.SenderKey != adjudicatorKey || !strings.HasPrefix(h.LogID, CaseLogPrefix) {
			continue
		}
		b, err := VerifyBook(h.Record)
		if err != nil || b.Record.Block.RecordType != TypeRuling || b.Record.Block.DealID != dealID {
			continue
		}
		if d, err := Digest(b.Record); err == nil && d == digest {
			return b, true, nil
		}
	}
	return BookRead{}, false, nil
}

// HeldDispute is the dispute (kind dispute) of the deal dealID whose record
// digest is digest, as the counterparty's deal book sent it and this holder
// received it, read with CheckDispute against the agreement that book opens
// with (the first record of the same sender and log). found false means it is
// unavailable to this holder: never received, deleted under retention, its
// book's first record not held or forked, or it fails CheckDispute. The
// holder's own records are not held records, so it never finds its own
// dispute here (evidencebook#404).
func HeldDispute(ctx context.Context, shelf *evidencebook.Shelf, dealID, digest string) (body DisputeBody, found bool, err error) {
	held, err := shelf.HeldByDeal(ctx, dealID)
	if err != nil {
		return DisputeBody{}, false, err
	}
	for _, h := range held {
		b, err := VerifyBook(h.Record)
		if err != nil || b.Record.Block.RecordType != TypeDispute || b.Record.Block.DealID != dealID {
			continue
		}
		d, ok := bodyOf[DisputeBody](b.Record.Body)
		if !ok || d.Kind != KindDispute {
			continue
		}
		if got, err := Digest(b.Record); err != nil || got != digest {
			continue
		}
		genesis, err := heldGenesis(ctx, shelf, h.LogID, h.SenderKey)
		if err != nil {
			return DisputeBody{}, false, err
		}
		if genesis == nil || CheckDispute(b.Record, *genesis) != nil {
			return DisputeBody{}, false, nil
		}
		return *d, true, nil
	}
	return DisputeBody{}, false, nil
}

// heldGenesis is the first record of the book logID as senderKey sent it and
// this holder keeps it: nil when it is not held, does not verify, or is forked.
func heldGenesis(ctx context.Context, shelf *evidencebook.Shelf, logID, senderKey string) (*Record, error) {
	firsts, err := shelf.HeldFirst(ctx, logID)
	if err != nil {
		return nil, err
	}
	var genesis *Record
	for _, f := range firsts {
		if f.SenderKey != senderKey {
			continue
		}
		if genesis != nil {
			return nil, nil // a fork of the book's first record
		}
		g, err := VerifyBook(f.Record)
		if err != nil {
			return nil, nil
		}
		genesis = &g.Record
	}
	return genesis, nil
}

// HeldChallenge is a challenge as this holder received it.
type HeldChallenge struct {
	// Pair is the deal-book record as received.
	Pair []byte
	Read BookRead
}

// HeldChallenges are the challenges of the deal dealID that the holder holds
// as senderKey's deal book sent them, each bound to the agreement that book
// opens with and naming a ruling the holder holds from that agreement's
// adjudicator. The book is the one the deal's other readers use
// (ChooseCounterpartyLog, with ownSeen the holder's records' seen), so a
// second book the same key opens is not read. The holder's own records are
// not held records, so its own challenges are never among them.
func HeldChallenges(ctx context.Context, shelf *evidencebook.Shelf, dealID, senderKey, adjudicatorKey string, ownSeen []string) ([]HeldChallenge, error) {
	held, err := shelf.HeldByDeal(ctx, dealID)
	if err != nil {
		return nil, err
	}
	log := ChooseCounterpartyLog(held, senderKey, ownSeen).Log
	var out []HeldChallenge
	for _, h := range held {
		if h.SenderKey != senderKey || h.LogID != log {
			continue
		}
		b, err := VerifyBook(h.Record)
		if err != nil || b.Record.Block.RecordType != TypeDispute || b.Record.Block.DealID != dealID {
			continue
		}
		d, ok := bodyOf[DisputeBody](b.Record.Body)
		if !ok || d.Kind != KindChallenge || d.Ruling == nil {
			continue
		}
		if _, found, err := HeldRuling(ctx, shelf, dealID, adjudicatorKey, d.Ruling.Digest); err != nil {
			return nil, err
		} else if !found {
			continue
		}
		genesis, err := heldGenesis(ctx, shelf, h.LogID, h.SenderKey)
		if err != nil {
			return nil, err
		}
		if genesis == nil {
			continue
		}
		ad, err := Digest(*genesis)
		if err != nil || b.Record.Block.AgreementRef == nil || b.Record.Block.AgreementRef.Digest != ad {
			continue
		}
		out = append(out, HeldChallenge{Pair: h.Record, Read: b})
	}
	return out, nil
}

// HeldStatement is the statement of the deal dealID whose record digest is
// digest, as the counterparty sent it and this holder received it. The
// holder's own records are not held records, so it never finds its own.
func HeldStatement(ctx context.Context, shelf *evidencebook.Shelf, dealID, digest string) (body StatementBody, found bool, err error) {
	held, err := shelf.HeldByDeal(ctx, dealID)
	if err != nil {
		return StatementBody{}, false, err
	}
	for _, h := range held {
		b, err := VerifyBook(h.Record)
		if err != nil || b.Record.Block.RecordType != TypeStatement || b.Record.Block.DealID != dealID {
			continue
		}
		if got, err := Digest(b.Record); err != nil || got != digest {
			continue
		}
		if genesis, err := heldGenesis(ctx, shelf, h.LogID, h.SenderKey); err != nil {
			return StatementBody{}, false, err
		} else if genesis != nil {
			if ad, err := Digest(*genesis); err != nil || !namesAgreement(b, ad) {
				continue
			}
		}
		if st, ok := bodyOf[StatementBody](b.Record.Body); ok {
			return *st, true, nil
		}
	}
	return StatementBody{}, false, nil
}
