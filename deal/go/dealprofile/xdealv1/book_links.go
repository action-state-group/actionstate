// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"

	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// A record past seq 1 names two records of its own book: prev, the record
// digest of the one its header cites, and, in a deal book, agreement_ref, the
// record digest of the agreement the book opens with (PROFILE.md "The block").
// Every reader that has the named record holds the record to them.

// namesPrev reports whether b's prev is the record digest of p, the record
// b's header cites.
func namesPrev(p, b BookRead) bool {
	return b.Record.Block.Prev != nil && b.Record.Block.Prev.Digest == p.Digest
}

// namesAgreement reports whether b's agreement_ref is agreement, the record
// digest of its book's agreement. A case book's records carry none.
func namesAgreement(b BookRead, agreement string) bool {
	return b.Record.Block.AgreementRef == nil || b.Record.Block.AgreementRef.Digest == agreement
}

// follows reports whether b is the record after p in p's book: it cites p,
// names it as prev and names the agreement p's book opens with.
func follows(p, b BookRead) bool {
	if b.Prev != p.RecordID || !namesPrev(p, b) {
		return false
	}
	agreement := p.Digest
	if p.Seq > 1 && p.Record.Block.AgreementRef != nil {
		agreement = p.Record.Block.AgreementRef.Digest
	}
	return namesAgreement(b, agreement)
}

// dropUnlinked removes the records that are not the record after the one they
// cite, where reads holds that one, so no branch runs through them.
func dropUnlinked(reads map[string]BookRead) {
	var drop []string
	for id, b := range reads {
		if p, ok := reads[b.Prev]; ok && b.Seq > 1 && !follows(p, b) {
			drop = append(drop, id)
		}
	}
	for _, id := range drop {
		delete(reads, id)
	}
}

// verifyReliedLinks holds the records a copy carries to each other: each one
// whose book's agreement the copy shows names it (the holder's is the copy's
// own, holderAgreement; another signer's is the seq-1 record carried from the
// same book), and each one carried beside the record it cites names it as
// prev. It returns the ids of the records whose agreement the copy does not
// show.
func verifyReliedLinks(carried map[string]BookRead, sideOf map[string]string, holder, holderAgreement string) ([]string, error) {
	byID := map[string]BookRead{}
	agreements := map[[2]string][]string{}
	for _, b := range carried {
		byID[b.RecordID] = b
		if b.Seq == 1 {
			k := [2]string{b.KeyID, b.LogID}
			agreements[k] = append(agreements[k], b.Digest)
		}
	}
	var unchecked []string
	for _, id := range slices.Sorted(maps.Keys(byID)) {
		b := byID[id]
		if b.Seq <= 1 {
			continue
		}
		if p, ok := byID[b.Prev]; ok && p.KeyID == b.KeyID && p.LogID == b.LogID && !namesPrev(p, b) {
			return nil, fmt.Errorf("relied_on %s: prev is not the record digest of the record its header cites", id)
		}
		if b.Record.Block.AgreementRef == nil {
			continue
		}
		agreement, known := agreements[[2]string{b.KeyID, b.LogID}]
		if sideOf[b.KeyID] == holder {
			agreement, known = []string{holderAgreement}, true
		}
		switch {
		case !known:
			unchecked = append(unchecked, id)
		case !slices.ContainsFunc(agreement, func(d string) bool { return namesAgreement(b, d) }):
			return nil, fmt.Errorf("relied_on %s: agreement_ref is not the record digest of the agreement its book opens with", id)
		}
	}
	return unchecked, nil
}

// Why a received record of the other side's book is kept and not counted.
const (
	NotCountedPrev      = "kept, but not counted: this record does not follow the record before it in the other side's book; keep the file, and if there is a dispute, show it to the referee"
	NotCountedAgreement = "kept, but not counted: this record names a different agreement, not this deal's; keep the file, and if there is a dispute, show it to the referee"
	NotCountedAfter     = "kept, but not counted: it follows a record in the other side's book that is itself not counted; keep the file, and if there is a dispute, show it to the referee"
)

// NotCountedRecords returns, rising by record id, the held records signed by
// one of signers that are kept and not counted, each with why: it names
// another agreement than the one record held at its book's seq 1, or is not
// at prev the record it cites, where that one is held, or comes after such a
// record of its book.
func NotCountedRecords(held []evidencebook.HeldRecord, signers []string) []ReportNotCounted {
	reads := map[string]BookRead{}
	agreements := map[[2]string][]string{}
	for _, h := range held {
		if !slices.Contains(signers, h.SenderKey) {
			continue
		}
		b, err := VerifyBook(h.Record)
		if err != nil || b.RecordID != h.Digest {
			continue
		}
		reads[b.RecordID] = b
		if b.Seq == 1 {
			k := [2]string{b.KeyID, b.LogID}
			agreements[k] = append(agreements[k], b.Digest)
		}
	}
	why := map[string]string{}
	bySeq := slices.SortedFunc(maps.Values(reads), func(a, b BookRead) int { return cmp.Compare(a.Seq, b.Seq) })
	for _, b := range bySeq {
		if b.Seq <= 1 {
			continue
		}
		p, ok := reads[b.Prev]
		ok = ok && p.KeyID == b.KeyID && p.LogID == b.LogID
		a := agreements[[2]string{b.KeyID, b.LogID}]
		switch {
		case len(a) > 0 && !slices.ContainsFunc(a, func(d string) bool { return namesAgreement(b, d) }):
			why[b.RecordID] = NotCountedAgreement
		case ok && !namesPrev(p, b):
			why[b.RecordID] = NotCountedPrev
		case ok && why[p.RecordID] != "":
			why[b.RecordID] = NotCountedAfter
		}
	}
	var out []ReportNotCounted
	for _, id := range slices.Sorted(maps.Keys(why)) {
		out = append(out, ReportNotCounted{RecordID: id, Why: why[id]})
	}
	return out
}

// countable is held without the records NotCountedRecords lists, so no
// lookup reads one of them.
func countable(held []evidencebook.HeldRecord) []evidencebook.HeldRecord {
	var signers []string
	for _, h := range held {
		signers = append(signers, h.SenderKey)
	}
	out := map[string]bool{}
	for _, n := range NotCountedRecords(held, signers) {
		out[n.RecordID] = true
	}
	return slices.DeleteFunc(slices.Clone(held), func(h evidencebook.HeldRecord) bool { return out[h.Digest] })
}

// LastLinked is the last record of sender's book logID a holder's own record
// may name in seen: last, the store's counted prefix end, unless a held record
// on the way back to seq 1 is not the record after the one it cites, and then
// the record before the earliest such one.
func LastLinked(ctx context.Context, shelf *evidencebook.Shelf, dealID, sender, logID, last string) (string, error) {
	held, err := shelf.HeldByDeal(ctx, dealID)
	if err != nil {
		return "", err
	}
	reads := map[string]BookRead{}
	for _, h := range held {
		if h.SenderKey != sender || h.LogID != logID {
			continue
		}
		if b, err := VerifyBook(h.Record); err == nil && b.RecordID == h.Digest {
			reads[b.RecordID] = b
		}
	}
	out := last
	for b, ok := reads[last]; ok && b.Seq > 1; {
		p, held := reads[b.Prev]
		if !held || p.Seq != b.Seq-1 {
			break
		}
		if !follows(p, b) {
			out = p.RecordID
		}
		b = p
	}
	return out, nil
}
