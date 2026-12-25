// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/action-state-group/agent-action-capsule/go/cosekey"
	"slices"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/internal/placeappend"
	"github.com/action-state-group/agent-action-capsule/go/canonical"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// An adjudicator's rules (evidencebook#779): what makes a dispute and the
// parties' adjudicator copies a case for an adjudicator, what a later
// record of that case must be, and how a ruling is sealed in the case book.
// capsulectl-deal's `deal ruling` and a hosted adjudicator both call these,
// so every adjudicator built on this library applies the same rules.

// StageCase is a dispute, copy or later record read as a case (CheckCase,
// CheckCaseRecord).
const StageCase = "case"

// CaseCopy is one party's adjudicator copy as its bundle carries it: the
// report pair (the bundle's report extension) and the x-deal-v1 extension,
// as VerifyReportBundle takes them. The bundle itself is the host's to
// verify.
type CaseCopy struct {
	Report    []byte
	Extension []byte
}

// Case is a dispute and one or both parties' adjudicator copies read as a
// case for one adjudicator: the deal, the disputed row, both sides' keys,
// what the adjudicator read of each side's book (null for a side it holds
// no copy of), the agreement the ruling is read against, the dispute's
// forum, the agreement's rules digest, and the deal's case log.
type Case struct {
	DealID      string
	Row         string
	Dispute     BookRead
	Keys        RulingKeys
	Read        RulingRead
	Agreement   Record
	OfferDigest string
	Forum       string
	RulesDigest string
	LogID       string
	// Sources is what a gathered case (GatherCase) read each side's book
	// from, nil for a case CheckCase read; RulingOf writes it in the ruling.
	Sources *RulingSources
}

// caseCopy is a verified adjudicator copy.
type caseCopy struct {
	role, key, last string
	agreement       Record
	ag              AgreeBody
}

func caseErr(format string, args ...any) error { return stageErr(StageCase, format, args...) }

// readCaseCopy reads one copy: it passes VerifyReportBundle, is an
// adjudicator copy, and its agreement names adjudicatorKey.
func readCaseCopy(c CaseCopy, adjudicatorKey string) (caseCopy, error) {
	read, err := VerifyReportBundle(c.Report, c.Extension)
	if err != nil {
		return caseCopy{}, err
	}
	if read.Report.Audience != dealprofile.AudienceAdjudicator {
		return caseCopy{}, caseErr("a %s copy is not an adjudicator copy", read.Report.Audience)
	}
	var x ReportBundle
	if err := json.Unmarshal(c.Extension, &x); err != nil {
		return caseCopy{}, caseErr("the x-deal-v1 extension: %v", err)
	}
	first, err := VerifyBook(x.Book.Agreement)
	if err != nil {
		return caseCopy{}, err
	}
	ag, ok := asAgree(first.Record.Body)
	if !ok || ag.Kind != KindAgreement {
		return caseCopy{}, caseErr("the copy carries no agreement")
	}
	if ag.Adjudicator.V == nil || ag.Adjudicator.V.KeyID != adjudicatorKey {
		return caseCopy{}, caseErr("the copy's agreement does not name this adjudicator")
	}
	if ag.Role != RoleBuyer && ag.Role != RoleSeller {
		return caseCopy{}, caseErr("the copy's agreement has role %s", ag.Role)
	}
	return caseCopy{role: ag.Role, key: first.KeyID, last: read.Report.RestsOn.Own.Last, agreement: first.Record, ag: ag}, nil
}

// namesCounterparty reports whether ag names key as its layered
// counterparty. With two copies both sides keep a deal book, so each
// agreement must name the other copy's signer: an agreement whose
// counterparty runs no layer has no second book, and a second copy beside it
// can only be forged.
func namesCounterparty(ag AgreeBody, key string) bool {
	return ag.CounterpartyLayer != nil && *ag.CounterpartyLayer && ag.CounterpartyKey.V != nil && *ag.CounterpartyKey.V == key
}

// CheckCase reads a dispute (its book pair) and one or both parties'
// adjudicator copies as a case for the adjudicator whose key id is
// adjudicatorKey:
//   - the dispute verifies and is of kind dispute, names adjudicatorKey,
//     and is signed by a party of the copies' deal;
//   - each copy passes VerifyReportBundle, is an adjudicator copy, and its
//     agreement names adjudicatorKey;
//   - the copies are of one deal and one offer, one per side, and with two,
//     each agreement names the other copy's signer as its layered
//     counterparty and both name the same adjudicator terms and forums;
//   - with one copy, the other side's key is that agreement's
//     counterparty_key, and a copy whose agreement names none is refused;
//   - the dispute is read against its own agreement (CheckDispute) when the
//     disputing side's copy is given, and otherwise its forum against the
//     agreement's forums.
func CheckCase(dispute []byte, copies []CaseCopy, adjudicatorKey string) (Case, error) {
	dread, err := VerifyBook(dispute)
	if err != nil {
		return Case{}, err
	}
	d, ok := bodyOf[DisputeBody](dread.Record.Body)
	switch {
	case !ok || d.Kind != KindDispute:
		return Case{}, caseErr("the record is not a dispute")
	case d.Adjudicator != adjudicatorKey:
		return Case{}, caseErr("the dispute goes to another adjudicator")
	case len(copies) < 1 || len(copies) > 2:
		return Case{}, caseErr("a case takes one or two adjudicator copies, not %d", len(copies))
	}
	var cs []caseCopy
	for _, c := range copies {
		cc, err := readCaseCopy(c, adjudicatorKey)
		if err != nil {
			return Case{}, err
		}
		if cc.agreement.Block.DealID != dread.Record.Block.DealID {
			return Case{}, caseErr("a copy is of deal %s, the dispute of deal %s", cc.agreement.Block.DealID, dread.Record.Block.DealID)
		}
		if len(cs) > 0 {
			o := cs[0]
			if cc.ag.Offer.Digest != o.ag.Offer.Digest {
				return Case{}, caseErr("the two copies answer different offers")
			}
			if cc.role == o.role {
				return Case{}, caseErr("both copies are the %s's: a case takes one copy per side", cc.role)
			}
			// Each side's agreement names the other's key: a copy under a key
			// the other agreement does not name is not of this deal.
			if !namesCounterparty(cc.ag, o.key) || !namesCounterparty(o.ag, cc.key) {
				return Case{}, caseErr("the two copies' agreements do not name each other's keys")
			}
			if !sameAdjudicator(cc.ag.Adjudicator, o.ag.Adjudicator) ||
				!slices.Equal(sortedCopy(cc.ag.Forums), sortedCopy(o.ag.Forums)) {
				return Case{}, caseErr("the two copies' agreements name different adjudicator terms or forums")
			}
		}
		cs = append(cs, cc)
	}
	keys := map[string]string{}
	read := RulingRead{Buyer: NullOf[string](), Seller: NullOf[string]()}
	for _, cc := range cs {
		keys[cc.role] = cc.key
		if cc.role == RoleBuyer {
			read.Buyer = Some(cc.last)
		} else {
			read.Seller = Some(cc.last)
		}
	}
	if len(cs) == 1 {
		cc := cs[0]
		other := RoleBuyer
		if cc.role == RoleBuyer {
			other = RoleSeller
		}
		if cc.ag.CounterpartyLayer == nil || !*cc.ag.CounterpartyLayer || cc.ag.CounterpartyKey.V == nil {
			return Case{}, caseErr("the copy's agreement names no counterparty key, so the other side's key is unknown: give its copy too")
		}
		keys[other] = *cc.ag.CounterpartyKey.V
	}
	if dread.KeyID != keys[RoleBuyer] && dread.KeyID != keys[RoleSeller] {
		return Case{}, caseErr("the dispute is signed by neither party of the deal")
	}
	checked := false
	for _, cc := range cs {
		if cc.key == dread.KeyID {
			if err := CheckDispute(dread.Record, cc.agreement); err != nil {
				return Case{}, err
			}
			checked = true
		}
	}
	// The ruling is read against the disputing side's agreement when its copy
	// is given; the two agreements agree on the adjudicator and forums anyway.
	first := cs[0]
	for _, cc := range cs {
		if cc.key == dread.KeyID {
			first = cc
		}
	}
	if !checked && !slices.Contains(first.ag.Forums, d.Forum) {
		return Case{}, caseErr("the dispute's forum %s is not one the agreement accepts", d.Forum)
	}
	return Case{
		DealID: dread.Record.Block.DealID, Row: d.Row, Dispute: dread,
		Keys: RulingKeys{Buyer: keys[RoleBuyer], Seller: keys[RoleSeller]}, Read: read,
		Agreement: first.agreement, OfferDigest: first.ag.Offer.Digest, Forum: d.Forum,
		RulesDigest: first.ag.Adjudicator.V.RulesDigest, LogID: CaseLogID(first.ag.Offer.Digest, adjudicatorKey),
	}, nil
}

// CheckCaseRecord reads a later record of an open case: a withdrawal or a
// challenge, which verifies, is of the case's deal, and is signed by one of
// its parties; a withdrawal is of the case's row, and a challenge names a
// ruling whose record digest is among rulings, the case book's.
func CheckCaseRecord(record []byte, c Case, rulings []string) (BookRead, error) {
	read, err := VerifyBook(record)
	if err != nil {
		return BookRead{}, err
	}
	d, ok := bodyOf[DisputeBody](read.Record.Body)
	switch {
	case !ok || (d.Kind != KindWithdrawal && d.Kind != KindChallenge):
		return BookRead{}, caseErr("the record is neither a withdrawal nor a challenge")
	case read.Record.Block.DealID != c.DealID:
		return BookRead{}, caseErr("the record is of deal %s, the case of deal %s", read.Record.Block.DealID, c.DealID)
	case read.KeyID != c.Keys.Buyer && read.KeyID != c.Keys.Seller:
		return BookRead{}, caseErr("the record is signed by neither party of the case")
	case d.Kind == KindWithdrawal && d.Row != c.Row:
		return BookRead{}, caseErr("the withdrawal is of row %s, the case of row %s", d.Row, c.Row)
	case d.Kind == KindChallenge && (d.Ruling == nil || !slices.Contains(rulings, d.Ruling.Digest)):
		return BookRead{}, caseErr("the challenge names a ruling this case book does not hold")
	}
	return read, nil
}

// RulingOf is the ruling of c with the adjudicator's decision: its value,
// against whom (null for neither), its remedy, whether it is final, and its
// forum ("" for the dispute's).
func (c Case) RulingOf(value string, against Null[string], remedy *RulingRemedy, final bool, forum string) RulingBody {
	if forum == "" {
		forum = c.Forum
	}
	return RulingBody{Row: c.Row, Keys: c.Keys, Against: against, Value: value, Remedy: remedy, Read: c.Read,
		Sources: c.Sources, Forum: forum, RulesDigest: c.RulesDigest, Final: final}
}

// SealedRuling is a ruling in the case book: its place, record id, record
// digest, record and book pair, the case book's first record id (the book
// id a stamp proof of it names), and whether it was already there.
type SealedRuling struct {
	Seq      uint64
	RecordID string
	Digest   string
	Record   Record
	Pair     []byte
	BookID   string
	Existing bool
}

// ErrRulingConflict refuses a ruling on a row the case book already holds
// a different final ruling on: the first final ruling applies, and its
// adjudicator never replaces it; a challenge of it records disagreement.
var ErrRulingConflict = errors.New("xdealv1: the case book already holds a different final ruling on this row")

// ErrAdjudicatorKey is a ruling asked of a shelf that signs its records with
// ML-DSA.
var ErrAdjudicatorKey = errors.New("xdealv1: an adjudicator signs with Ed25519, and this shelf signs its records with ML-DSA: rule from a shelf with an Ed25519 record key (no ShelfConfig.RecordIdentity)")

// SealRuling seals body in the case book of c on shelf, at time at, once: a
// ruling of the deal with the same body already there is returned as it is
// (Existing), and any other ruling on a row the book already holds a final
// ruling on is refused (ErrRulingConflict). The body must be c's: its row,
// keys, read and rules digest (Case.RulingOf builds one). The ruling is
// checked (Check, CheckRuling against c.Agreement, the case-book placement)
// before it is appended at the book's next place. A shelf that signs its
// records with ML-DSA is refused before anything is appended
// (ErrAdjudicatorKey): the adjudicator's one key signs its rulings and
// checkpoints its case books (PROFILE §4), and checkpoints are Ed25519.
func SealRuling(ctx context.Context, shelf *evidencebook.Shelf, c Case, body RulingBody, at time.Time) (SealedRuling, error) {
	if shelf.RecordKey().Alg != cosekey.AlgEdDSA {
		return SealedRuling{}, ErrAdjudicatorKey
	}
	book, err := shelf.Open(ctx, c.LogID)
	if err != nil {
		return SealedRuling{}, err
	}
	switch {
	case body.Row != c.Row:
		return SealedRuling{}, caseErr("the ruling is on row %s, the case on row %s", body.Row, c.Row)
	case body.Keys != c.Keys:
		return SealedRuling{}, caseErr("the ruling names other keys than the case's parties")
	case !sameRead(body.Read, c.Read):
		return SealedRuling{}, caseErr("the ruling's read is not what the case read")
	case body.RulesDigest != c.RulesDigest:
		return SealedRuling{}, caseErr("the ruling names other rules than the agreement's")
	case !sameSources(body.Sources, c.Sources):
		return SealedRuling{}, caseErr("the ruling's sources are not what the case read")
	case c.Sources != nil && body.Against.V != nil && !shownOf(c, *body.Against.V):
		// Steven's ruling 2 (design 861 §6): a ruling against a side turns only on
		// records that side signed, so with none of its records shown there is
		// nothing it may turn on. Records kept as fork evidence count: they
		// are the side's own, and the fork is its own equivocation. What a
		// finding turned on is the adjudicator's; this is the part the
		// library can check.
		return SealedRuling{}, caseErr("the ruling goes against the %s, none of whose records the case read", *body.Against.V)
	}
	wantBody, err := bodyBytes(body)
	if err != nil {
		return SealedRuling{}, err
	}
	var out SealedRuling
	err = placeappend.Append(ctx, book, func(size uint64) (placeappend.Try, error) {
		var rows []evidencebook.Record
		if size > 0 {
			var err error
			if rows, err = book.Query(ctx, evidencebook.Filter{FromSeq: 1, ToSeq: size}); err != nil {
				return placeappend.Try{}, err
			}
		}
		var bookID, prevID string
		for i, r := range rows {
			if i == 0 {
				bookID = r.RecordID
			}
			prevID = r.RecordID
			rec, kind, err := v1Payload(ctx, book, r)
			if err != nil {
				return placeappend.Try{}, err
			}
			if kind != payloadV1 {
				return placeappend.Try{}, fmt.Errorf("xdealv1: the case book's record %d is not readable", i+1)
			}
			rb, ok := bodyOf[RulingBody](rec.Body)
			if !ok || rec.Block.DealID != c.DealID {
				continue
			}
			got, err := bodyBytes(*rb)
			if err != nil {
				return placeappend.Try{}, err
			}
			if bytes.Equal(got, wantBody) {
				out, err = sealedAt(ctx, book, r, rec, uint64(i+1), bookID, true)
				return placeappend.Try{Skip: true}, err
			}
			if rb.Final && rb.Row == body.Row {
				return placeappend.Try{}, ErrRulingConflict
			}
		}
		block := Block{Profile: Profile, Canonicalization: Canonicalization, DealID: c.DealID,
			RecordType: TypeRuling, At: at.UTC().Format(time.RFC3339), Seq: int64(size) + 1}
		if size > 0 {
			last := rows[len(rows)-1]
			if len(last.Header.PayloadCommitments) != 1 {
				return placeappend.Try{}, fmt.Errorf("xdealv1: the case book's last record has no record digest")
			}
			prev := RefTo(last.Header.PayloadCommitments[0])
			block.Prev = &prev
		}
		rec := Record{Block: block, Body: &body}
		if err := Check(rec); err != nil {
			return placeappend.Try{}, err
		}
		if err := CheckRuling(rec, c.Agreement); err != nil {
			return placeappend.Try{}, err
		}
		entry, err := BookEntry(rec, prevID)
		if err != nil {
			return placeappend.Try{}, err
		}
		return placeappend.Try{Entry: entry, Done: func(stored evidencebook.Record) error {
			if bookID == "" {
				bookID = stored.RecordID
			}
			var err error
			out, err = sealedAt(ctx, book, stored, rec, size+1, bookID, false)
			return err
		}}, nil
	}, placeappend.Tries)
	if errors.Is(err, placeappend.ErrKeptChanging) {
		return SealedRuling{}, fmt.Errorf("%w: the case book kept changing while the ruling was sealed", evidencebook.ErrBusy)
	}
	return out, err
}

// ErrDecisionConflict refuses a decision the case book's earlier records
// rule out (PROFILE.md section 5): a second, different decision on one
// challenge, a second "replaced" of one ruling, or a replacement of a ruling
// that is not the one that applies.
var ErrDecisionConflict = errors.New("xdealv1: the case book's earlier records rule out this decision")

// Decide is the adjudicator's decision on one challenge: the party's
// challenge as received (its book pair), the outcome, and, exactly when the
// outcome is OutcomeReplaced, the new ruling (Case.RulingOf builds it).
type Decide struct {
	Challenge   []byte
	Outcome     string
	Replacement *RulingBody
}

// SealedDecision is a challenge_decision in the case book and, for a
// "replaced" one, the replacement ruling sealed just before it.
type SealedDecision struct {
	Decision    SealedRuling
	Replacement *SealedRuling
}

// caseEntry is one record of a case book as read.
type caseEntry struct {
	row    evidencebook.Record
	rec    Record
	digest string
	seq    uint64
	// untimed marks a decision with no known time, which is not made.
	untimed bool
}

// replacements is what a case book's challenge_decisions do, read in case
// book order: the first one on each challenge that holds. A decision holds
// when the challenge, where the reader holds it, names its ruling; a
// "replaced" one also needs both rulings sealed before it, both final, the new
// one sealed after the old one with its row, keys, forum and rules digest, the
// old one the ruling that applies to the row. One
// that does not hold decides nothing. One with no known time holds its
// challenge, and a "replaced" one its ruling's one replacement, but is not
// made: it is in none of decided, replaced and replaces,
// and the replacement it names is pending, no ruling until a made decision
// puts it in place. Only here is that decided; no reader tests it again.
type replacements struct {
	applied  map[string]string // row -> digest of the ruling that applies
	decided  map[string]int    // challenge digest -> its decision's entry
	replaced map[string]int    // ruling digest -> its decision's entry
	replaces map[string]int    // ruling digest -> the decision's entry that put it in place
	pending  map[string]bool   // ruling digest -> named only by a decision not made
}

// sameTerms says whether new may replace old: a final ruling on its row, with
// its keys, forum and rules digest.
func sameTerms(old, new *RulingBody) bool {
	return old.Final && new.Final && new.Row == old.Row && new.Keys == old.Keys && new.Forum == old.Forum && new.RulesDigest == old.RulesDigest
}

// replacementsOf reads entries. challenged is the ruling digest each held
// challenge names, by the challenge's record digest.
func replacementsOf(entries []caseEntry, challenged map[string]string) replacements {
	out := replacements{applied: map[string]string{}, decided: map[string]int{}, replaced: map[string]int{}, replaces: map[string]int{}, pending: map[string]bool{}}
	rulings := map[string]*RulingBody{}
	sealed := map[string]int{} // ruling digest -> its entry
	held := map[string]bool{}  // challenge digest -> it has its decision
	taken := map[string]bool{} // ruling digest -> a "replaced" decision holds for it
	for i, e := range entries {
		if rb, ok := bodyOf[RulingBody](e.rec.Body); ok {
			rulings[e.digest], sealed[e.digest] = rb, i
			if rb.Final && out.applied[rb.Row] == "" {
				out.applied[rb.Row] = e.digest
			}
			continue
		}
		d, ok := bodyOf[ChallengeDecisionBody](e.rec.Body)
		if !ok {
			continue
		}
		if held[d.Challenge.Digest] {
			continue
		}
		if named, held := challenged[d.Challenge.Digest]; held && named != d.Ruling.Digest {
			continue
		}
		if d.Outcome != OutcomeReplaced {
			held[d.Challenge.Digest] = true
			if !e.untimed {
				out.decided[d.Challenge.Digest] = i
			}
			continue
		}
		if d.Replacement == nil {
			continue
		}
		old, next := rulings[d.Ruling.Digest], rulings[d.Replacement.Digest]
		if old == nil || next == nil || sealed[d.Replacement.Digest] <= sealed[d.Ruling.Digest] || !sameTerms(old, next) {
			continue
		}
		// SealDecision's rules: only the ruling that applies is replaced, and
		// once. A decision with no known time takes that one place too, so what
		// applies never moves back when it gets its time.
		if out.applied[old.Row] != d.Ruling.Digest || taken[d.Ruling.Digest] {
			continue
		}
		held[d.Challenge.Digest], taken[d.Ruling.Digest] = true, true
		if e.untimed {
			out.pending[d.Replacement.Digest] = true
			continue
		}
		out.replaced[d.Ruling.Digest] = i
		out.replaces[d.Replacement.Digest] = i
		out.applied[old.Row] = d.Replacement.Digest
		out.decided[d.Challenge.Digest] = i
	}
	for digest := range out.replaces {
		delete(out.pending, digest)
	}
	return out
}

// SealDecision seals the adjudicator's decision on one challenge in the case
// book of c, at time at, once: the same decision again is the existing record.
// For OutcomeReplaced the new ruling is sealed just before the decision, which
// names its digest; a seal that stopped between the two is finished by a
// retry with the same Decide. Until the decision is there the replacement has
// no effect. The replacement is a final ruling on the challenged ruling's
// row, with its keys, forum and rules digest, and c's read and sources.
func SealDecision(ctx context.Context, shelf *evidencebook.Shelf, c Case, d Decide, at time.Time) (SealedDecision, error) {
	var out SealedDecision
	key := shelf.RecordKey()
	if key.Alg != cosekey.AlgEdDSA {
		return out, ErrAdjudicatorKey
	}
	// Only the agreement's adjudicator decides: a reader believes no other.
	if ag, ok := asAgree(c.Agreement.Body); !ok || ag.Adjudicator.V == nil || ag.Adjudicator.V.KeyID != hex.EncodeToString(key.Pub) {
		return out, ErrAdjudicatorKey
	}
	switch {
	case d.Outcome != OutcomeUpheld && d.Outcome != OutcomeReplaced && d.Outcome != OutcomeNotTaken:
		return out, caseErr("a decision is %s, %s or %s", OutcomeUpheld, OutcomeReplaced, OutcomeNotTaken)
	case (d.Replacement != nil) != (d.Outcome == OutcomeReplaced):
		return out, caseErr("a decision names a replacement exactly when it is %s", OutcomeReplaced)
	}
	book, err := shelf.Open(ctx, c.LogID)
	if err != nil {
		return out, err
	}
	entries, err := caseEntries(ctx, book, c.DealID)
	if err != nil {
		return out, err
	}
	var rulings []string
	for _, e := range entries {
		if _, ok := bodyOf[RulingBody](e.rec.Body); ok {
			rulings = append(rulings, e.digest)
		}
	}
	read, err := CheckCaseRecord(d.Challenge, c, rulings)
	if err != nil {
		return out, err
	}
	db, ok := bodyOf[DisputeBody](read.Record.Body)
	if !ok || db.Kind != KindChallenge {
		return out, caseErr("the record is not a challenge")
	}
	challenge, err := Digest(read.Record)
	if err != nil {
		return out, err
	}
	var challenged *RulingBody
	for _, e := range entries {
		if rb, ok := bodyOf[RulingBody](e.rec.Body); ok && e.digest == db.Ruling.Digest {
			challenged = rb
		}
	}
	if challenged.Row != c.Row {
		return out, caseErr("the challenged ruling is on row %s, the case on row %s", challenged.Row, c.Row)
	}
	body := ChallengeDecisionBody{Ruling: *db.Ruling, Challenge: RefTo(challenge), Outcome: d.Outcome}
	var wantRuling []byte
	if r := d.Replacement; r != nil {
		switch {
		case !r.Final:
			return out, caseErr("a replacement is a final ruling")
		case !challenged.Final:
			// A ruling not marked final has not decided the row: a later final
			// one does, with no decision.
			return out, caseErr("only a final ruling is replaced")
		case r.Row != challenged.Row || r.Keys != challenged.Keys || r.Forum != challenged.Forum || r.RulesDigest != challenged.RulesDigest:
			return out, caseErr("a replacement has the challenged ruling's row, keys, forum and rules digest")
		case !sameRead(r.Read, c.Read) || !sameSources(r.Sources, c.Sources):
			return out, caseErr("the replacement's read and sources are not what the case read")
		case c.Sources != nil && r.Against.V != nil && !shownOf(c, *r.Against.V):
			return out, caseErr("the ruling goes against the %s, none of whose records the case read", *r.Against.V)
		}
		if wantRuling, err = bodyBytes(*r); err != nil {
			return out, err
		}
	}

	// decided looks for a decision of this challenge already in the book, and
	// refuses what the book's earlier records rule out. replacement is the
	// digest of the replacement ruling, "" while it is not sealed.
	decided := func(entries []caseEntry) (existing *caseEntry, replacement string, err error) {
		reps := replacementsOf(entries, map[string]string{challenge: db.Ruling.Digest})
		same := map[string]bool{} // rulings whose body is the replacement asked for
		for _, e := range entries {
			if rb, ok := bodyOf[RulingBody](e.rec.Body); ok && wantRuling != nil && e.digest != db.Ruling.Digest {
				got, err := bodyBytes(*rb)
				if err != nil {
					return nil, "", err
				}
				same[e.digest] = bytes.Equal(got, wantRuling)
			}
		}
		for _, e := range entries {
			x, ok := bodyOf[ChallengeDecisionBody](e.rec.Body)
			if !ok || x.Challenge.Digest != challenge {
				continue
			}
			if x.Outcome != d.Outcome || (x.Replacement != nil && !same[x.Replacement.Digest]) {
				return nil, "", ErrDecisionConflict
			}
			if x.Replacement != nil {
				replacement = x.Replacement.Digest
			}
			e := e
			return &e, replacement, nil
		}
		// One sealed by a try that stopped before its decision: never one
		// already replaced, which stays out.
		after := false // past the challenged ruling: an earlier one cannot replace it
		for _, e := range entries {
			if _, gone := reps.replaced[e.digest]; after && same[e.digest] && !gone {
				replacement = e.digest
			}
			after = after || e.digest == db.Ruling.Digest
		}
		_, replaced := reps.replaced[db.Ruling.Digest]
		switch {
		case replaced && d.Outcome != OutcomeNotTaken:
			return nil, "", ErrDecisionConflict
		case d.Outcome == OutcomeReplaced:
			if a := reps.applied[challenged.Row]; a != "" && a != db.Ruling.Digest {
				return nil, "", ErrDecisionConflict
			}
		}
		return nil, replacement, nil
	}

	if d.Replacement != nil {
		sealed, err := appendCase(ctx, book, c, TypeRuling, d.Replacement, at, func(entries []caseEntry) (*caseEntry, error) {
			_, replacement, err := decided(entries)
			if err != nil {
				return nil, err
			}
			for i := range entries {
				if entries[i].digest == replacement {
					return &entries[i], nil
				}
			}
			return nil, nil
		}, func(rec Record) error { return CheckRuling(rec, c.Agreement) })
		if err != nil {
			return out, err
		}
		out.Replacement = &sealed
		ref := RefTo(sealed.Digest)
		body.Replacement = &ref
	}
	out.Decision, err = appendCase(ctx, book, c, TypeChallengeDecision, &body, at, func(entries []caseEntry) (*caseEntry, error) {
		existing, _, err := decided(entries)
		return existing, err
	}, nil)
	return out, err
}

// caseEntries is every record of the case book, of the deal dealID.
func caseEntries(ctx context.Context, book *evidencebook.Book, dealID string) ([]caseEntry, error) {
	size := book.Size()
	if size == 0 {
		return nil, nil
	}
	rows, err := book.Query(ctx, evidencebook.Filter{FromSeq: 1, ToSeq: size})
	if err != nil {
		return nil, err
	}
	var out []caseEntry
	for i, r := range rows {
		rec, kind, err := v1Payload(ctx, book, r)
		if err != nil {
			return nil, err
		}
		if kind != payloadV1 {
			return nil, fmt.Errorf("xdealv1: the case book's record %d is not readable", i+1)
		}
		if rec.Block.DealID != dealID {
			continue
		}
		digest, err := Digest(rec)
		if err != nil {
			return nil, err
		}
		out = append(out, caseEntry{row: r, rec: rec, digest: digest, seq: uint64(i + 1)})
	}
	return out, nil
}

// appendCase appends one record of type t to the case book at its next place,
// unless have names the record already there. have runs on every try, over
// the book as it then is.
func appendCase(ctx context.Context, book *evidencebook.Book, c Case, t string, body Body, at time.Time,
	have func([]caseEntry) (*caseEntry, error), check func(Record) error) (SealedRuling, error) {
	var out SealedRuling
	err := placeappend.Append(ctx, book, func(size uint64) (placeappend.Try, error) {
		var rows []evidencebook.Record
		if size > 0 {
			var err error
			if rows, err = book.Query(ctx, evidencebook.Filter{FromSeq: 1, ToSeq: size}); err != nil {
				return placeappend.Try{}, err
			}
		}
		entries, err := caseEntries(ctx, book, c.DealID)
		if err != nil {
			return placeappend.Try{}, err
		}
		var bookID, prevID string
		if len(rows) > 0 {
			bookID, prevID = rows[0].RecordID, rows[len(rows)-1].RecordID
		}
		old, err := have(entries)
		if err != nil {
			return placeappend.Try{}, err
		}
		if old != nil {
			out, err = sealedAt(ctx, book, old.row, old.rec, old.seq, bookID, true)
			return placeappend.Try{Skip: true}, err
		}
		block := Block{Profile: Profile, Canonicalization: Canonicalization, DealID: c.DealID,
			RecordType: t, At: at.UTC().Format(time.RFC3339), Seq: int64(size) + 1}
		if size > 0 {
			last := rows[len(rows)-1]
			if len(last.Header.PayloadCommitments) != 1 {
				return placeappend.Try{}, fmt.Errorf("xdealv1: the case book's last record has no record digest")
			}
			prev := RefTo(last.Header.PayloadCommitments[0])
			block.Prev = &prev
		}
		rec := Record{Block: block, Body: body}
		if err := Check(rec); err != nil {
			return placeappend.Try{}, err
		}
		if check != nil {
			if err := check(rec); err != nil {
				return placeappend.Try{}, err
			}
		}
		entry, err := BookEntry(rec, prevID)
		if err != nil {
			return placeappend.Try{}, err
		}
		return placeappend.Try{Entry: entry, Done: func(stored evidencebook.Record) error {
			if bookID == "" {
				bookID = stored.RecordID
			}
			var err error
			out, err = sealedAt(ctx, book, stored, rec, size+1, bookID, false)
			return err
		}}, nil
	}, placeappend.Tries)
	if errors.Is(err, placeappend.ErrKeptChanging) {
		return SealedRuling{}, fmt.Errorf("%w: the case book kept changing while the record was sealed", evidencebook.ErrBusy)
	}
	return out, err
}

// SealedRulingBody is the ruling of c's deal that the case book already holds with
// body's content, the challenge deadline aside: the first deadline an
// adjudicator sealed stays the ruling's, so a retry of a ruling resends the
// body it first sealed (SealRuling returns a ruling of the same body as it
// is, and treats another deadline as another ruling), a ruling sealed before
// the member existed included, which keeps stating none (evidencebook#2006).
// ok is false when the book holds no such ruling.
func SealedRulingBody(ctx context.Context, shelf *evidencebook.Shelf, c Case, body RulingBody) (held RulingBody, ok bool, err error) {
	book, err := shelf.Open(ctx, c.LogID)
	if err != nil {
		return RulingBody{}, false, err
	}
	size := book.Size()
	if size == 0 {
		return RulingBody{}, false, nil
	}
	rows, err := book.Query(ctx, evidencebook.Filter{FromSeq: 1, ToSeq: size})
	if err != nil {
		return RulingBody{}, false, err
	}
	without := func(b RulingBody) ([]byte, error) {
		b.ChallengeBy = ""
		return bodyBytes(b)
	}
	want, err := without(body)
	if err != nil {
		return RulingBody{}, false, err
	}
	for i, r := range rows {
		rec, kind, err := v1Payload(ctx, book, r)
		if err != nil {
			return RulingBody{}, false, err
		}
		if kind != payloadV1 {
			return RulingBody{}, false, fmt.Errorf("xdealv1: the case book's record %d is not readable", i+1)
		}
		rb, isRuling := bodyOf[RulingBody](rec.Body)
		if !isRuling || rec.Block.DealID != c.DealID {
			continue
		}
		got, err := without(*rb)
		if err != nil {
			return RulingBody{}, false, err
		}
		if bytes.Equal(got, want) {
			return *rb, true, nil
		}
	}
	return RulingBody{}, false, nil
}

// shownOf reports whether the case shows any record of role's book: one
// read, a source shown, or a fork whose branches are kept as evidence.
func shownOf(c Case, role string) bool {
	if readOf(c.Read, role).V != nil {
		return true
	}
	if role == RoleBuyer {
		b := c.Sources.Buyer
		return b.Own.V != nil || b.HeldBySeller.V != nil || b.ForkAt > 0
	}
	s := c.Sources.Seller
	return s.Own.V != nil || s.HeldByBuyer.V != nil || s.ForkAt > 0
}

// readOf is the read of role's book.
func readOf(r RulingRead, role string) Null[string] {
	if role == RoleBuyer {
		return r.Buyer
	}
	return r.Seller
}

// sameSources reports whether two sources members are the same, both absent
// included.
func sameSources(a, b *RulingSources) bool {
	if a == nil || b == nil {
		return a == b
	}
	eq := func(x, y Null[string]) bool {
		return (x.V == nil) == (y.V == nil) && (x.V == nil || *x.V == *y.V)
	}
	return eq(a.Buyer.Own, b.Buyer.Own) && eq(a.Buyer.HeldBySeller, b.Buyer.HeldBySeller) && a.Buyer.ForkAt == b.Buyer.ForkAt &&
		eq(a.Seller.Own, b.Seller.Own) && eq(a.Seller.HeldByBuyer, b.Seller.HeldByBuyer) && a.Seller.ForkAt == b.Seller.ForkAt
}

// sameRead reports whether two reads name the same records.
func sameRead(a, b RulingRead) bool {
	eq := func(x, y Null[string]) bool {
		return (x.V == nil) == (y.V == nil) && (x.V == nil || *x.V == *y.V)
	}
	return eq(a.Buyer, b.Buyer) && eq(a.Seller, b.Seller)
}

// sealedAt is the SealedRuling of a case book record.
func sealedAt(ctx context.Context, book *evidencebook.Book, r evidencebook.Record, rec Record, seq uint64, bookID string, existing bool) (SealedRuling, error) {
	payload, digest, err := Encode(rec)
	if err != nil {
		return SealedRuling{}, err
	}
	sealed, err := book.Sealed(ctx, r.RecordID)
	if err != nil {
		return SealedRuling{}, err
	}
	pair, err := BookPair(sealed, payload)
	if err != nil {
		return SealedRuling{}, err
	}
	return SealedRuling{Seq: seq, RecordID: r.RecordID, Digest: digest, Record: rec, Pair: pair, BookID: bookID, Existing: existing}, nil
}

// bodyBytes is a ruling body's canonical bytes: two rulings are the same
// when these are.
func bodyBytes(body RulingBody) ([]byte, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	// decodeJSON keeps numbers as json.Number, which JCS takes; a float64
	// (json.Unmarshal's) it refuses, so a ruling with a remedy amount or
	// sources could not be sealed.
	doc, err := decodeJSON(raw)
	if err != nil {
		return nil, err
	}
	return canonical.JCS(doc)
}
