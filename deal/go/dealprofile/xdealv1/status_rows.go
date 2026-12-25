// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"fmt"
	"slices"

	"github.com/action-state-group/actionstate/deal/go/rowstatus"
)

// TimedRecord is a record of a deal book or case book as the holder holds
// it, with its record time (design §4.3): the earliest time a witness the
// agreement names gave a checkpoint covering it, or nil for none yet.
type TimedRecord struct {
	Record   Record  `json:"record"`
	RecordID string  `json:"record_id"`
	Time     *string `json:"time"`
}

// RowBooks is what the row inputs are built from (design §6.1): the offer
// whose terms_rows the deal agreed, the holder's deal book, the counted
// prefix of the counterparty's, and the case book of the adjudicator the
// agreement names, each in book order. ConflictingFinalRulings are the rows
// for which the holder holds two forks of that case book with different
// first final rulings. Checks are the recomputed rows' check results by row
// id: a payment row's PaymentCheck Check ("pass", "fail", or "" for not
// run).
type RowBooks struct {
	Offer                   Record            `json:"offer"`
	Own                     []TimedRecord     `json:"own"`
	Counterpart             []TimedRecord     `json:"counterpart"`
	CaseBook                []TimedRecord     `json:"case_book"`
	ConflictingFinalRulings []string          `json:"conflicting_final_rulings,omitempty"`
	Checks                  map[string]string `json:"checks,omitempty"`
}

// RowInputs projects the two books onto one rowstatus.Input per agreed row,
// as of at (design §4.2, §4.4, §6.1). Only the records given count, so the
// caller passes the counterparty's counted prefix only.
//
// A recomputed row's check is the caller's, from b.Checks (a payment row's
// PaymentCheck, §6.3); a recomputed row it holds none for is not run, and a
// check given for a row that is not recomputed, or not in the terms, is refused. A remedy that is
// a payment (§6.1) is not counted: it needs its own terms leg, which the
// profile does not define yet. A non-payment remedy counts when its act is
// the effective ruling's remedy kind.
func RowInputs(b RowBooks, at string) ([]rowstatus.Input, error) {
	ins, srcs, err := rowInputs(b, at)
	if err != nil {
		return nil, err
	}
	for i := range ins {
		ins[i], _ = rulingsAt(ins[i], srcs[i], timesOf(b), at)
	}
	return ins, nil
}

// recRef names a record rowInputs read: its book (bookOwn, bookCounterpart,
// bookCase) and its index there.
type recRef struct {
	book byte
	i    int
}

const (
	bookOwn         byte = 'o'
	bookCounterpart byte = 'c'
	bookCase        byte = 'k'
)

// rowSources are, for one row's input, the record each element came from, in
// the input's order, so a status value can give each its own time encoding
// (design §8.1). named maps a name to the first marked record, when one is.
type rowSources struct {
	statements, disputes, withdrawals, rulings, remedies []recRef
	named                                                map[string]recRef
	// rulingChallengeBy is each ruling's challenge_by ("" for none) and
	// rulingChallenges the challenge records that name it by record digest,
	// both in the order of rulings (SH §16.1).
	rulingChallengeBy []string
	rulingChallenges  [][]recRef
	// disputeAnswers are, for each of disputes in the same order, the records
	// that answer it (SH §17.1): see answersTo.
	disputeAnswers [][]recRef
	// The adjudicator's challenge_decisions (PROFILE.md section 5), in the
	// order of rulings: decided holds, for each of a ruling's challenges, the
	// decision on it (nil while undecided); replaced is the decision that
	// replaced the ruling and replaces the one that put it in place, each nil
	// for none.
	decided            [][]*recRef
	replaced, replaces []*recRef
	// remedyFor is, in the order of remedies, the indexes in rulings of the
	// rulings each performs the remedy of; nil on a row no decision replaces a
	// ruling of, whose remedies are all of the one ruling that applies.
	remedyFor [][]int
}

func rowInputs(b RowBooks, at string) ([]rowstatus.Input, []rowSources, error) {
	of, ok := asPropose(b.Offer.Body)
	if !ok {
		return nil, nil, fmt.Errorf("xdealv1: row inputs: the offer is a %s record", b.Offer.Block.RecordType)
	}
	if len(b.Own) == 0 {
		return nil, nil, fmt.Errorf("xdealv1: row inputs: the holder's book is empty")
	}
	own, ok := asAgree(b.Own[0].Record.Body)
	if !ok || own.Kind != KindAgreement {
		return nil, nil, fmt.Errorf("xdealv1: row inputs: the holder's book does not open with its agreement")
	}
	ownRole, otherRole := own.Role, RoleBuyer
	if ownRole == RoleBuyer {
		otherRole = RoleSeller
	}
	books := map[string][]TimedRecord{ownRole: b.Own, otherRole: b.Counterpart}
	bookOf := map[string]byte{ownRole: bookOwn, otherRole: bookCounterpart}
	tr := of.TermsRows

	// Named records (§4.4): the first record of the named side's book that
	// carries the mark.
	named := map[string]rowstatus.Named{}
	namedSrc := map[string]recRef{}
	for name, n := range tr.Named {
		var t rowstatus.Time
		for i, r := range books[n.Side] {
			if slices.Contains(r.Record.Block.Marks, name) {
				t = r.Time
				namedSrc[name] = recRef{bookOf[n.Side], i}
				break
			}
		}
		named[name] = rowstatus.Named{Time: t, Latest: n.Latest}
	}

	// The effective ruling (§8.1): the adjudicator's first final ruling, or
	// none when its case book forked.
	var rulings []TimedRecord
	var rulingAt []int
	if adj := own.Adjudicator; adj.V != nil {
		for i, r := range b.CaseBook {
			if r.Record.Block.RecordType == TypeRuling && r.Record.Block.DealID == b.Offer.Block.DealID {
				rulings = append(rulings, r)
				rulingAt = append(rulingAt, i)
			}
		}
	}

	for id := range b.Checks {
		if !slices.ContainsFunc(tr.Rows, func(r Row) bool { return r.ID == id }) {
			return nil, nil, fmt.Errorf("xdealv1: row inputs: a check given for row %q, which the terms do not have", id)
		}
	}
	decisions, err := decisionsOf(b.CaseBook, b.Offer.Block.DealID, books)
	if err != nil {
		return nil, nil, err
	}
	var out []rowstatus.Input
	var srcs []rowSources
	for _, row := range tr.Rows {
		src := rowSources{named: namedSrc}
		in := rowstatus.Input{At: at, Parties: []string{RoleBuyer, RoleSeller}, Named: named,
			Row:                     rowstatus.Row{ID: row.ID, OwedBy: row.OwedBy, Due: projectDate(row.Due), WindowEnd: projectDate(row.WindowEnd), Recomputed: row.Recomputed},
			ConflictingFinalRulings: slices.Contains(b.ConflictingFinalRulings, row.ID)}
		if c, given := b.Checks[row.ID]; given {
			if !row.Recomputed {
				return nil, nil, fmt.Errorf("xdealv1: row inputs: a check given for row %q, which is not recomputed", row.ID)
			}
			in.Check = c
		}
		for _, side := range []string{RoleBuyer, RoleSeller} {
			for i, r := range books[side] {
				ref := recRef{bookOf[side], i}
				for _, it := range statementItems(r.Record) {
					if it.Row == row.ID {
						in.Statements = append(in.Statements, rowstatus.Statement{Side: side, Value: it.Value, Time: r.Time})
						src.statements = append(src.statements, ref)
					}
				}
				if d, ok := bodyOf[DisputeBody](r.Record.Body); ok && d.Row == row.ID {
					switch d.Kind {
					case KindDispute:
						in.Disputes = append(in.Disputes, rowstatus.Dispute{Side: side, Time: r.Time})
						src.disputes = append(src.disputes, ref)
						dd, err := Digest(r.Record)
						if err != nil {
							return nil, nil, fmt.Errorf("xdealv1: row inputs: the dispute's digest: %w", err)
						}
						src.disputeAnswers = append(src.disputeAnswers, answersTo(dd, row.ID, side, books, bookOf))
					case KindWithdrawal:
						in.Withdrawals = append(in.Withdrawals, rowstatus.Withdrawal{Side: side, Time: r.Time})
						src.withdrawals = append(src.withdrawals, ref)
					}
				}
			}
		}
		var effective *RulingBody
		var bodies []*RulingBody // of in.Rulings
		for k, r := range rulings {
			rb, _ := bodyOf[RulingBody](r.Record.Body)
			if rb == nil || rb.Row != row.ID {
				continue
			}
			// A challenge names its ruling by the record's digest (SH §16.1).
			rd, err := Digest(r.Record)
			if err != nil {
				return nil, nil, fmt.Errorf("xdealv1: row inputs: the ruling's digest: %w", err)
			}
			if decisions.pending[rd] {
				continue
			}
			ru := rowstatus.Ruling{Final: rb.Final, Value: rb.Value, Time: r.Time}
			if rb.Remedy != nil {
				due := rb.Remedy.Due
				ru.RemedyDue = &due
			}
			in.Rulings = append(in.Rulings, ru)
			bodies = append(bodies, rb)
			src.rulings = append(src.rulings, recRef{bookCase, rulingAt[k]})
			src.rulingChallengeBy = append(src.rulingChallengeBy, rb.ChallengeBy)
			challenges := challengesTo(rd, books, bookOf)
			src.rulingChallenges = append(src.rulingChallenges, challenges)
			var decided []*recRef
			for _, ref := range challenges {
				if len(decisions.byChallenge) == 0 {
					decided = append(decided, nil)
					continue
				}
				cd, err := Digest(books[sideOf(bookOf, ref.book)][ref.i].Record)
				if err != nil {
					return nil, nil, fmt.Errorf("xdealv1: row inputs: the challenge's digest: %w", err)
				}
				decided = append(decided, decisions.of(cd, rd))
			}
			src.decided = append(src.decided, decided)
			src.replaced = append(src.replaced, decisions.replaced[rd])
			src.replaces = append(src.replaces, decisions.replaces[rd])
			// The ruling that applies: the first final one, moved on by each
			// replacement.
			if rb.Final && !in.ConflictingFinalRulings && decisions.replaced[rd] == nil && (effective == nil || decisions.replaces[rd] != nil) {
				effective = rb
			}
		}
		if slices.ContainsFunc(src.replaced, func(r *recRef) bool { return r != nil }) {
			effective = nil
			bodies = dropStray(&in, &src, bodies)
			addRemedies(&in, &src, bodies, books, bookOf)
		}
		if effective != nil && effective.Against.V != nil && effective.Remedy != nil {
			for i, r := range books[*effective.Against.V] {
				if p, ok := bodyOf[PerformBody](r.Record.Body); ok && p.RemedyFor != nil && p.RemedyFor.Row == row.ID && p.Act == effective.Remedy.Kind {
					in.Remedies = append(in.Remedies, rowstatus.Remedy{Time: r.Time})
					src.remedies = append(src.remedies, recRef{bookOf[*effective.Against.V], i})
				}
			}
		}
		if err := seenInTime(&in, books, row.ID); err != nil {
			return nil, nil, err
		}
		out = append(out, in)
		srcs = append(srcs, src)
	}
	return out, srcs, nil
}

// dropStray leaves out of a row with a replaced ruling every final ruling
// that is neither the first one nor a replacement: one sealed for a decision
// that was never sealed would otherwise apply once the first one is replaced.
func dropStray(in *rowstatus.Input, src *rowSources, bodies []*RulingBody) []*RulingBody {
	rulings, was := in.Rulings, *src
	in.Rulings, src.rulings, src.rulingChallengeBy, src.rulingChallenges, src.decided, src.replaced, src.replaces = nil, nil, nil, nil, nil, nil, nil
	var kept []*RulingBody
	first := true
	for k, ru := range rulings {
		if ru.Final && !first && was.replaces[k] == nil {
			continue
		}
		first = first && !ru.Final
		in.Rulings, kept = append(in.Rulings, ru), append(kept, bodies[k])
		src.rulings = append(src.rulings, was.rulings[k])
		src.rulingChallengeBy = append(src.rulingChallengeBy, was.rulingChallengeBy[k])
		src.rulingChallenges = append(src.rulingChallenges, was.rulingChallenges[k])
		src.decided = append(src.decided, was.decided[k])
		src.replaced = append(src.replaced, was.replaced[k])
		src.replaces = append(src.replaces, was.replaces[k])
	}
	return kept
}

// addRemedies adds, for a row with a replaced ruling, the performances of the
// remedy of any of its final rulings, each with the rulings it performs:
// which one stands depends on the time (rulingsAt).
func addRemedies(in *rowstatus.Input, src *rowSources, bodies []*RulingBody, books map[string][]TimedRecord, bookOf map[string]byte) {
	for _, side := range []string{RoleBuyer, RoleSeller} {
		for i, r := range books[side] {
			p, ok := bodyOf[PerformBody](r.Record.Body)
			if !ok || p.RemedyFor == nil || p.RemedyFor.Row != in.Row.ID {
				continue
			}
			var of []int
			for k, rb := range bodies {
				if rb.Final && rb.Against.V != nil && *rb.Against.V == side && rb.Remedy != nil && p.Act == rb.Remedy.Kind {
					of = append(of, k)
				}
			}
			if len(of) > 0 {
				in.Remedies = append(in.Remedies, rowstatus.Remedy{Time: r.Time})
				src.remedies = append(src.remedies, recRef{bookOf[side], i})
				src.remedyFor = append(src.remedyFor, of)
			}
		}
	}
}

// standing is the index of the first final ruling among those kept, -1 for
// none: the one whose remedies count.
func standing(kept []int, final func(int) bool) int {
	for _, k := range kept {
		if final(k) {
			return k
		}
	}
	return -1
}

// caseDecisions are a case book's challenge_decisions of one deal: by
// challenge digest, and by the digest of the ruling each "replaced" one
// replaced or put in place.
type caseDecisions struct {
	byChallenge map[string]caseDecision
	replaced    map[string]*recRef
	replaces    map[string]*recRef
	pending     map[string]bool // rulings only a decision not made names
}

type caseDecision struct {
	ruling string
	ref    recRef
}

// of is the decision on the challenge with record digest challenge of the
// ruling with record digest ruling, nil while undecided.
func (d caseDecisions) of(challenge, ruling string) *recRef {
	if x, ok := d.byChallenge[challenge]; ok && x.ruling == ruling {
		return &x.ref
	}
	return nil
}

// decisionsOf reads them in case book order, as replacementsOf says which
// count.
func decisionsOf(caseBook []TimedRecord, dealID string, books map[string][]TimedRecord) (caseDecisions, error) {
	out := caseDecisions{byChallenge: map[string]caseDecision{}, replaced: map[string]*recRef{}, replaces: map[string]*recRef{}}
	var entries []caseEntry
	var at []int // entries[i] is the case book's record at[i]
	decisions := false
	for i, r := range caseBook {
		if r.Record.Block.DealID != dealID {
			continue
		}
		digest, err := Digest(r.Record)
		if err != nil {
			return out, fmt.Errorf("xdealv1: row inputs: a case record's digest: %w", err)
		}
		entries, at = append(entries, caseEntry{rec: r.Record, digest: digest, untimed: r.Time == nil}), append(at, i)
		if _, ok := bodyOf[ChallengeDecisionBody](r.Record.Body); ok {
			decisions = true
		}
	}
	if !decisions {
		return out, nil
	}
	challenged := map[string]string{}
	for _, book := range books {
		for _, r := range book {
			if d, ok := bodyOf[DisputeBody](r.Record.Body); ok && d.Kind == KindChallenge && d.Ruling != nil {
				digest, err := Digest(r.Record)
				if err != nil {
					return out, fmt.Errorf("xdealv1: row inputs: the challenge's digest: %w", err)
				}
				challenged[digest] = d.Ruling.Digest
			}
		}
	}
	reps := replacementsOf(entries, challenged)
	out.pending = reps.pending
	for challenge, i := range reps.decided {
		d, _ := bodyOf[ChallengeDecisionBody](entries[i].rec.Body)
		out.byChallenge[challenge] = caseDecision{ruling: d.Ruling.Digest, ref: recRef{bookCase, at[i]}}
	}
	for ruling, i := range reps.replaced {
		out.replaced[ruling] = &recRef{bookCase, at[i]}
	}
	for ruling, i := range reps.replaces {
		out.replaces[ruling] = &recRef{bookCase, at[i]}
	}
	return out, nil
}

// sideOf is the side whose book bookOf names book.
func sideOf(bookOf map[string]byte, book byte) string {
	if bookOf[RoleBuyer] == book {
		return RoleBuyer
	}
	return RoleSeller
}

// timesOf is the record time of a record rowInputs read from b.
func timesOf(b RowBooks) func(recRef) rowstatus.Time {
	return func(r recRef) rowstatus.Time {
		switch r.book {
		case bookOwn:
			return b.Own[r.i].Time
		case bookCounterpart:
			return b.Counterpart[r.i].Time
		}
		return b.CaseBook[r.i].Time
	}
}

// rulingsAt is in and src with the rulings that do not stand at at left out:
// one a decision made by then replaced, and a replacement whose decision is
// not made by then. A decision with no time yet is not made (PROFILE.md
// section 5).
func rulingsAt(in rowstatus.Input, src rowSources, time func(recRef) rowstatus.Time, at string) (rowstatus.Input, rowSources) {
	made := func(r *recRef) bool {
		if r == nil {
			return false
		}
		t := time(*r)
		return t != nil && *t <= at
	}
	rulings, out := in.Rulings, src
	var kept []int
	in.Rulings, out.rulings, out.rulingChallengeBy, out.rulingChallenges, out.decided, out.replaced, out.replaces = nil, nil, nil, nil, nil, nil, nil
	for k, ru := range rulings {
		if made(src.replaced[k]) || (src.replaces[k] != nil && !made(src.replaces[k])) {
			continue
		}
		kept = append(kept, k)
		in.Rulings = append(in.Rulings, ru)
		out.rulings = append(out.rulings, src.rulings[k])
		out.rulingChallengeBy = append(out.rulingChallengeBy, src.rulingChallengeBy[k])
		out.rulingChallenges = append(out.rulingChallenges, src.rulingChallenges[k])
		out.decided = append(out.decided, src.decided[k])
		out.replaced = append(out.replaced, src.replaced[k])
		out.replaces = append(out.replaces, src.replaces[k])
	}
	if src.remedyFor != nil {
		by := standing(kept, func(k int) bool { return rulings[k].Final })
		remedies := in.Remedies
		in.Remedies, out.remedies, out.remedyFor = nil, nil, nil
		for i, m := range remedies {
			if slices.Contains(src.remedyFor[i], by) {
				in.Remedies, out.remedies = append(in.Remedies, m), append(out.remedies, src.remedies[i])
			}
		}
	}
	return in, out
}

// challengesTo is the challenge records, in the order of the buyer's book then
// the seller's, each in book order, that name the ruling with record digest id
// (SH §16.1; a challenge is a dispute record of a party's book).
func challengesTo(id string, books map[string][]TimedRecord, bookOf map[string]byte) []recRef {
	var out []recRef
	for _, side := range []string{RoleBuyer, RoleSeller} {
		for i, r := range books[side] {
			if d, ok := bodyOf[DisputeBody](r.Record.Body); ok && d.Kind == KindChallenge && d.Ruling != nil && d.Ruling.Digest == id {
				out = append(out, recRef{bookOf[side], i})
			}
		}
	}
	return out
}

// answersTo is the records that are a valid answer to the dispute of side with
// record digest id on row (SH §17.1): a statement record of the other side
// whose names.dispute is id, with at least one statement, each on row. They
// come in the buyer's book then the seller's, each in book order. A dispute
// is matched by its record digest, so two disputes on one row never share an
// answer.
func answersTo(id, row, side string, books map[string][]TimedRecord, bookOf map[string]byte) []recRef {
	var out []recRef
	for _, other := range []string{RoleBuyer, RoleSeller} {
		if other == side {
			continue
		}
		for i, r := range books[other] {
			b, ok := bodyOf[StatementBody](r.Record.Body)
			if !ok || b.Names == nil || b.Names.Dispute == nil || b.Names.Dispute.Digest != id || len(b.Statements) == 0 {
				continue
			}
			if slices.ContainsFunc(b.Statements, func(it StatementItem) bool { return it.Row != row }) {
				continue
			}
			out = append(out, recRef{bookOf[other], i})
		}
	}
	return out
}

func projectDate(d Date) rowstatus.Date {
	out := rowstatus.Date{After: d.After}
	if d.At != "" {
		at := d.At
		out.At = &at
	}
	if d.Seconds != nil {
		out.Seconds = *d.Seconds
	}
	return out
}

// statementItems are the statement items a record carries, its body held as
// a value or a pointer.
func statementItems(r Record) []StatementItem {
	if b, ok := bodyOf[PerformBody](r.Body); ok {
		return b.Statements
	}
	if b, ok := bodyOf[SettleBody](r.Body); ok {
		return b.Statements
	}
	if b, ok := bodyOf[StatementBody](r.Body); ok {
		return b.Statements
	}
	return nil
}

// seenInTime sets each dispute's seen_in_time (design §6.2): a record of the
// claimant's own book, timed not after the row's window end, whose seen
// reaches the record of the statement the dispute did not contest: the other
// side's standing statement, its latest statement on the row rowstatus does
// not hold late (timed not after the window end, or untimed with no earlier
// statement of its side timed after it; rowstatus.go:449-467).
func seenInTime(in *rowstatus.Input, books map[string][]TimedRecord, rowID string) error {
	if len(in.Disputes) == 0 {
		return nil
	}
	plain := *in
	plain.Disputes, plain.Withdrawals, plain.Rulings, plain.Remedies = nil, nil, nil, nil
	res, err := rowstatus.Compute(plain)
	if err != nil {
		return err
	}
	if res.WindowEnd == "" {
		return nil
	}
	for i, d := range in.Disputes {
		other := RoleBuyer
		if d.Side == RoleBuyer {
			other = RoleSeller
		}
		standing := -1
		var floor *string
		for j, r := range books[other] {
			if len(rowItems(r.Record, rowID)) == 0 {
				continue
			}
			late := (r.Time != nil && *r.Time > res.WindowEnd) || (r.Time == nil && floor != nil && *floor > res.WindowEnd)
			if !late {
				standing = j
			}
			if r.Time != nil && (floor == nil || *r.Time > *floor) {
				floor = r.Time
			}
		}
		if standing < 0 {
			continue
		}
		ids := map[string]int{}
		for j, r := range books[other] {
			ids[r.RecordID] = j
		}
		for _, r := range books[d.Side] {
			s := r.Record.Block.Seen
			if s.V == nil || r.Time == nil || *r.Time > res.WindowEnd {
				continue
			}
			if j, ok := ids[*s.V]; ok && j >= standing {
				in.Disputes[i].SeenInTime = true
				break
			}
		}
	}
	return nil
}

// rowItems are a record's statement items on one row.
func rowItems(r Record, rowID string) []StatementItem {
	var out []StatementItem
	for _, it := range statementItems(r) {
		if it.Row == rowID {
			out = append(out, it)
		}
	}
	return out
}
