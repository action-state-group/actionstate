// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/rowstatus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const statusDir = "../../../../testdata/deal-v1/status"

// resolve is ResolveRow, failing the test on an error.
func resolve(t *testing.T, row StatusRow, at string, stamps map[uint64]string) rowstatus.Input {
	t.Helper()
	in, err := ResolveRow(row, at, stamps)
	require.NoError(t, err)
	return in
}

// lowerBoundBooks is carry-forward-lower-bound (design §8.1, REQUIRED): past
// the as_described window end, with the buyer met and the seller not_met in
// time, the seller states cannot_tell with a time, then met with no time
// yet (first covered by stamp 9).
func lowerBoundBooks(t *testing.T) StatusBooks {
	t.Helper()
	a := buildAppendixA(t)
	own := statusBooksOf(t, a, "appendix-a/buyer-book", nil)[:3]
	their := statusBooksOf(t, a, "appendix-a/seller-book", nil)[:3]
	stmt := func(seq int64, at string, value string) Record {
		r := stmtRecord(seq, "", item("as_described", value))
		r.Block.At = at
		return r
	}
	own = append(own, StatusRecord{Record: stmt(4, "2026-11-10T09:00:00Z", ValueMet), RecordID: label("buyer met"), Time: KnownTime("2026-11-10T09:00:00Z")})
	their = append(their,
		StatusRecord{Record: stmt(4, "2026-11-11T09:00:00Z", ValueNotMet), RecordID: label("seller not met"), Time: KnownTime("2026-11-11T09:00:00Z")},
		StatusRecord{Record: stmt(5, "2026-11-20T09:00:00Z", "cannot_tell"), RecordID: label("seller cannot tell"), Time: KnownTime("2026-11-20T09:00:00Z")},
		StatusRecord{Record: stmt(6, "2026-11-21T09:00:00Z", ValueMet), RecordID: label("seller met late"), Time: StampTime(9)})
	return StatusBooks{Offer: a.record("appendix-a/buyer-journal/05-offer.json"), Own: own, Counterpart: their, ProofHeld: true}
}

// The status vectors (design §8.1): each case's books, the status value they
// build, and for each row the result a reader computes from the fact at the
// times given, which must equal the result over the full books.
func TestStatusVectors(t *testing.T) {
	type vcase struct {
		Name   string            `json:"name"`
		Books  StatusBooks       `json:"books"`
		Status StatusValue       `json:"status"`
		At     string            `json:"at"`
		Stamps map[uint64]string `json:"stamps,omitempty"`
		Rows   map[string]string `json:"rows"`
		// Stands is, per row with one, the ruling that stands as the reader
		// resolves it: its value and time.
		Stands map[string]string `json:"stands,omitempty"`
	}
	a, base := appendixAStatus(t)
	var cases []vcase
	add := func(name string, b StatusBooks, at string, stamps map[uint64]string) {
		t.Helper()
		v, err := BuildStatus(b)
		require.NoError(t, err, name)
		// What the full books give, every untimed record timed as stamps say.
		full := b
		retime := func(rs []StatusRecord) []TimedRecord {
			out := make([]TimedRecord, len(rs))
			for i, r := range rs {
				out[i] = TimedRecord{Record: r.Record, RecordID: r.RecordID, Time: r.Time.known()}
				// A decision's stamp is never resolved.
				if r.Time.Stamp != 0 && r.Record.Block.RecordType != TypeChallengeDecision {
					if s, ok := stamps[r.Time.Stamp]; ok {
						out[i].Time = &s
					}
				}
			}
			return out
		}
		ins, err := RowInputs(RowBooks{Offer: full.Offer, Own: retime(full.Own), Counterpart: retime(full.Counterpart), CaseBook: retime(full.CaseBook),
			ConflictingFinalRulings: full.ConflictingFinalRulings, Checks: paymentChecks(full.Payments)}, at)
		require.NoError(t, err, name)
		rows, stands := map[string]string{}, map[string]string{}
		for i, row := range v.Rows {
			want, err := rowstatus.Compute(ins[i])
			require.NoError(t, err, name)
			got, err := rowstatus.Compute(resolve(t, row, at, stamps))
			// The same from the value's wire form.
			wire, err := json.Marshal(row)
			require.NoError(t, err, name)
			var read StatusRow
			require.NoError(t, json.Unmarshal(wire, &read), name)
			assert.Equal(t, resolve(t, row, at, stamps), resolve(t, read, at, stamps), name)
			require.NoError(t, err, name)
			require.Equal(t, want, got, "%s, row %s: the fact's input resolves to the full books' result", name, row.ID)
			rows[row.ID] = got.Status
			if s := standsIn(resolve(t, row, at, stamps)); s != "" {
				stands[row.ID] = s
			}
		}
		cases = append(cases, vcase{Name: name, Books: b, Status: v, At: at, Stamps: stamps, Rows: rows, Stands: stands})
	}

	add("appendix-a", base, "2026-11-26T12:00:00Z", nil)

	// Challenges (SH §16.1, status value version 2): each ruling carries its
	// challenge_by and the times of the challenges that name it by record
	// digest. The buyer's challenge names the first ruling (not final), a
	// timed one and an untimed one the second; a challenge to a record that is
	// no ruling of the row is not carried.
	chal := base
	chal.CaseBook = append([]StatusRecord(nil), base.CaseBook...)
	var rulingIDs []string
	for i, r := range chal.CaseBook {
		if rb, ok := bodyOf[RulingBody](r.Record.Body); ok && r.Record.Block.RecordType == TypeRuling {
			nb := *rb
			nb.ChallengeBy = []string{"2026-11-20T10:00:00Z", "2026-11-28T10:00:00Z"}[len(rulingIDs)%2]
			chal.CaseBook[i].Record.Body = &nb
			rd, err := Digest(chal.CaseBook[i].Record)
			require.NoError(t, err)
			rulingIDs = append(rulingIDs, rd)
		}
	}
	require.Len(t, rulingIDs, 2)
	challenge := func(seq int64, at, ruling string) Record {
		b := journalBlock(TypeDispute, at, true)
		b.Seq = seq
		ref := RefTo(ruling)
		return Record{Block: b, Body: &DisputeBody{Kind: KindChallenge, Ruling: &ref, GroundsCommitment: "grounds"}}
	}
	chal.Own = append(append([]StatusRecord(nil), base.Own...),
		StatusRecord{Record: challenge(int64(len(base.Own))+1, "2026-11-22T09:00:00Z", rulingIDs[1]), RecordID: label("seller challenge, untimed"), Time: NoTime},
		StatusRecord{Record: challenge(int64(len(base.Own))+2, "2026-11-22T10:00:00Z", rulingIDs[1]), RecordID: label("seller challenge, stamped"), Time: StampTime(12)})
	chal.Counterpart = append(append([]StatusRecord(nil), base.Counterpart...),
		StatusRecord{Record: challenge(int64(len(base.Counterpart))+1, "2026-11-14T09:00:00Z", rulingIDs[0]), RecordID: label("buyer challenge"), Time: KnownTime("2026-11-14T09:00:00Z")},
		StatusRecord{Record: challenge(int64(len(base.Counterpart))+2, "2026-11-15T09:00:00Z", label("no such ruling")), RecordID: label("buyer challenge of nothing"), Time: KnownTime("2026-11-15T09:00:00Z")})
	add("challenges", chal, "2026-11-26T12:00:00Z", map[uint64]string{12: "2026-11-22T10:00:00Z"})
	ch := cases[len(cases)-1].Status
	for _, r := range ch.Rows {
		if r.ID != "as_described" {
			continue
		}
		require.Len(t, r.Input.Rulings, 2)
		assert.Equal(t, "2026-11-20T10:00:00Z", r.Input.Rulings[0].ChallengeBy)
		assert.Equal(t, []StatusTime{KnownTime("2026-11-14T09:00:00Z")}, r.Input.Rulings[0].Challenges)
		assert.Equal(t, "2026-11-28T10:00:00Z", r.Input.Rulings[1].ChallengeBy)
		assert.Equal(t, []StatusTime{NoTime, StampTime(12)}, r.Input.Rulings[1].Challenges, "the seller's book, in book order; times as the fact states them")
	}
	for _, c := range cases[:1] {
		for _, r := range c.Status.Rows {
			for _, ru := range r.Input.Rulings {
				assert.Empty(t, ru.Challenges, "no challenge made")
			}
		}
	}

	// Challenge decisions (PROFILE.md section 5, status value version 4): the
	// timed challenge of the final ruling is decided "replaced", so the
	// replacement takes its place from the decision's time; the untimed one
	// stays undecided, and the challenge of the other ruling is decided
	// "upheld" at a time not yet known.
	dec := chal
	dec.CaseBook = append([]StatusRecord(nil), chal.CaseBook...)
	var challenged []string
	for _, r := range chal.CaseBook {
		if r.Record.Block.RecordType == TypeRuling {
			d, err := Digest(r.Record)
			require.NoError(t, err)
			challenged = append(challenged, d)
		}
	}
	first := chal.CaseBook[1].Record
	rb, _ := bodyOf[RulingBody](first.Body)
	nb := *rb
	nb.Final, nb.Value, nb.ChallengeBy = true, ValueMet, ""
	replacement := Record{Block: first.Block, Body: &nb}
	replacement.Block.Seq = int64(len(dec.CaseBook)) + 1
	repl, err := Digest(replacement)
	require.NoError(t, err)
	digestOf := func(r Record) string {
		d, err := Digest(r)
		require.NoError(t, err)
		return d
	}
	decision := func(at, ruling, challenge, outcome string, replacement *Ref) Record {
		b := journalBlock(TypeChallengeDecision, at, true)
		b.Seq = int64(len(dec.CaseBook)) + 1
		return Record{Block: b, Body: &ChallengeDecisionBody{Ruling: RefTo(ruling), Challenge: RefTo(challenge), Outcome: outcome, Replacement: replacement}}
	}
	replRef := RefTo(repl)
	dec.CaseBook = append(dec.CaseBook,
		StatusRecord{Record: replacement, RecordID: label("replacement ruling"), Time: KnownTime("2026-11-23T09:00:00Z")})
	dec.CaseBook = append(dec.CaseBook,
		StatusRecord{Record: decision("2026-11-23T09:00:00Z", challenged[1], digestOf(chal.Own[len(base.Own)+1].Record), OutcomeReplaced, &replRef),
			RecordID: label("decision replaced"), Time: KnownTime("2026-11-23T09:00:00Z")})
	dec.CaseBook = append(dec.CaseBook,
		StatusRecord{Record: decision("2026-11-24T09:00:00Z", challenged[0], digestOf(chal.Counterpart[len(base.Counterpart)].Record), OutcomeUpheld, nil),
			RecordID: label("decision upheld"), Time: StampTime(13)})
	dec.ChallengeDecisionsUnnamed = 1
	add("decisions", dec, "2026-11-26T12:00:00Z", map[uint64]string{12: "2026-11-22T10:00:00Z", 13: "2026-11-24T09:00:00Z"})
	decStatus := cases[len(cases)-1].Status
	// The class of a decision with no known time (status, disputes and rows):
	// a replacement decided only at a stamp is not made; a challenge's first
	// decision holds even while untimed, so a later timed replacement of it
	// changes nothing.
	stamped := dec
	stamped.CaseBook = append([]StatusRecord(nil), dec.CaseBook...)
	at := len(chal.CaseBook) + 1 // the decision replaced
	stamped.CaseBook[at].Time = StampTime(14)
	add("decision-replaced-only-stamped", stamped, "2026-11-26T12:00:00Z", map[uint64]string{12: "2026-11-22T10:00:00Z", 13: "2026-11-24T09:00:00Z"})
	early := dec
	early.CaseBook = append([]StatusRecord(nil), dec.CaseBook[:at]...)
	early.CaseBook = append(early.CaseBook,
		StatusRecord{Record: decision("2026-11-23T08:00:00Z", challenged[1], digestOf(chal.Own[len(base.Own)+1].Record), OutcomeUpheld, nil),
			RecordID: label("decision upheld first"), Time: StampTime(14)})
	early.CaseBook = append(early.CaseBook, dec.CaseBook[at:]...)
	add("decision-first-only-stamped", early, "2026-11-26T12:00:00Z", map[uint64]string{12: "2026-11-22T10:00:00Z", 13: "2026-11-24T09:00:00Z"})
	// The same with no time at all.
	untimed := dec
	untimed.CaseBook = append([]StatusRecord(nil), dec.CaseBook...)
	untimed.CaseBook[at].Time = NoTime
	add("decision-replaced-without-time", untimed, "2026-11-26T12:00:00Z", map[uint64]string{12: "2026-11-22T10:00:00Z", 13: "2026-11-24T09:00:00Z"})
	// A stamped decision that would replace the replacement (B) with the
	// ruling sealed before it (A): the ruling that applies stays.
	reverse := dec
	reverse.CaseBook = append([]StatusRecord(nil), dec.CaseBook[:at]...)
	aRef := RefTo(challenged[1])
	reverse.CaseBook = append(reverse.CaseBook,
		StatusRecord{Record: decision("2026-11-23T09:00:00Z", repl, repl, OutcomeReplaced, &aRef),
			RecordID: label("decision reverse"), Time: StampTime(14)})
	add("decision-reverse-only-stamped", reverse, "2026-11-26T12:00:00Z", map[uint64]string{12: "2026-11-22T10:00:00Z", 13: "2026-11-24T09:00:00Z"})
	// A replacement sealed before the ruling it would replace holds nothing:
	// the first final ruling stays.
	before := dec
	before.CaseBook = append([]StatusRecord{dec.CaseBook[0], dec.CaseBook[at-1]}, dec.CaseBook[1:at-1]...)
	before.CaseBook = append(before.CaseBook, dec.CaseBook[at])
	add("decision-replacement-sealed-first", before, "2026-11-26T12:00:00Z", map[uint64]string{12: "2026-11-22T10:00:00Z", 13: "2026-11-24T09:00:00Z"})
	// The table of a row's states against each event (PROFILE.md section 5).
	// Rulings are sealed in the order A, X, B; A and X say not_met, B says
	// met. Each cell is a case: the ruling that stands, and when B took
	// effect.
	rulingOf := func(seq int64, value, by string) Record {
		body := *rb
		body.Final, body.Value, body.ChallengeBy = true, value, by
		rec := Record{Block: first.Block, Body: &body}
		rec.Block.Seq = seq
		return rec
	}
	tableA, x, bee := chal.CaseBook[1].Record, rulingOf(21, ValueNotMet, "2026-11-29T10:00:00Z"), rulingOf(22, ValueMet, "")
	ad, xd, bd := digestOf(tableA), digestOf(x), digestOf(bee)
	at1, at2 := "2026-11-22T09:00:00Z", "2026-11-24T09:00:00Z"
	// Challenges no book holds, so each decision's own links decide.
	c1, c2 := digestOf(rulingOf(31, ValueMet, "")), digestOf(rulingOf(32, ValueMet, ""))
	decide := func(seq int64, at string, time StatusTime, old, challenge, outcome, next string) StatusRecord {
		r := decision(at, old, challenge, outcome, nil)
		r.Block.Seq = seq
		if next != "" {
			ref := RefTo(next)
			r.Body.(*ChallengeDecisionBody).Replacement = &ref
		}
		return StatusRecord{Record: r, RecordID: label(fmt.Sprintf("table decision %d %s", seq, at)), Time: time}
	}
	// A, X and B differ by time, so the one that stands is told apart.
	ruled := func(r Record, name string) StatusRecord {
		hour := map[string]string{"table ruling x": "11", "table ruling b": "12"}[name]
		return StatusRecord{Record: r, RecordID: label(name), Time: KnownTime("2026-11-21T" + hour + ":00:00Z")}
	}
	type cell struct {
		event string
		add   []StatusRecord
		// stands is the value of the ruling that stands, "" for none.
		stands string
		// from is B's effective_from, "" when B was not put in place.
		from string
	}
	replace := func(seq int64, at string, old, challenge, next string) StatusRecord {
		return decide(seq, at, KnownTime(at), old, challenge, OutcomeReplaced, next)
	}
	for _, state := range []struct {
		name  string
		book  []StatusRecord
		cells []cell
	}{
		{"no-ruling", []StatusRecord{chal.CaseBook[0]}, []cell{
			{"a-to-b", []StatusRecord{replace(41, at2, ad, c2, bd)}, "", ""},
			{"b-to-a", []StatusRecord{replace(42, at2, bd, c2, ad)}, "", ""},
			{"x-to-b", []StatusRecord{replace(43, at2, xd, c2, bd)}, "", ""},
			{"duplicate", []StatusRecord{replace(44, at1, ad, c1, bd), replace(45, at2, ad, c1, bd)}, "", ""},
			{"not-made", []StatusRecord{decide(46, at2, StampTime(21), ad, c2, OutcomeReplaced, bd)}, "", ""},
			{"without-a-time", []StatusRecord{decide(47, at2, NoTime, ad, c2, OutcomeReplaced, bd)}, "", ""},
		}},
		{"a-applies", []StatusRecord{chal.CaseBook[0], chal.CaseBook[1], ruled(x, "table ruling x"), ruled(bee, "table ruling b")}, []cell{
			{"a-to-b", []StatusRecord{replace(51, at2, ad, c2, bd)}, ValueMet, at2},
			{"b-to-a", []StatusRecord{replace(52, at2, bd, c2, ad)}, ValueNotMet, ""},
			{"x-to-b", []StatusRecord{replace(53, at2, xd, c2, bd)}, ValueNotMet, ""},
			{"duplicate", []StatusRecord{decide(54, at1, KnownTime(at1), ad, c1, OutcomeUpheld, ""), replace(55, at2, ad, c1, bd)}, ValueNotMet, ""},
			{"not-made", []StatusRecord{decide(56, at2, StampTime(21), ad, c2, OutcomeReplaced, bd)}, ValueNotMet, ""},
			{"without-a-time", []StatusRecord{decide(57, at2, NoTime, ad, c2, OutcomeReplaced, bd)}, ValueNotMet, ""},
		}},
		{"b-applies", []StatusRecord{chal.CaseBook[0], chal.CaseBook[1], ruled(x, "table ruling x"), ruled(bee, "table ruling b"), replace(60, at1, ad, c1, bd)}, []cell{
			{"a-to-b", []StatusRecord{replace(61, at2, ad, c2, bd)}, ValueMet, at1},
			{"b-to-a", []StatusRecord{replace(62, at2, bd, c2, ad)}, ValueMet, at1},
			{"x-to-b", []StatusRecord{replace(63, at2, xd, c2, bd)}, ValueMet, at1},
			{"duplicate", []StatusRecord{replace(64, at2, xd, c1, bd)}, ValueMet, at1},
			{"not-made", []StatusRecord{decide(66, at2, StampTime(21), ad, c2, OutcomeReplaced, bd)}, ValueMet, at1},
			{"without-a-time", []StatusRecord{decide(67, at2, NoTime, ad, c2, OutcomeReplaced, bd)}, ValueMet, at1},
			{"a-to-x", []StatusRecord{replace(68, at2, ad, c2, xd)}, ValueMet, at1},
		}},
		// A to B decided with no time yet: it already takes A's one
		// replacement, so no later one moves the row before B does (the
		// b-applies cells are the same book once it has its time).
		{"a-held", []StatusRecord{chal.CaseBook[0], chal.CaseBook[1], ruled(x, "table ruling x"), ruled(bee, "table ruling b"), decide(80, at1, NoTime, ad, c1, OutcomeReplaced, bd)}, []cell{
			{"a-to-x", []StatusRecord{replace(81, at2, ad, c2, xd)}, ValueNotMet, ""},
			{"a-to-b", []StatusRecord{replace(82, at2, ad, c2, bd)}, ValueNotMet, ""},
			{"x-to-b", []StatusRecord{replace(83, at2, xd, c2, bd)}, ValueNotMet, ""},
		}},
		{"x-applies", []StatusRecord{chal.CaseBook[0], chal.CaseBook[1], ruled(x, "table ruling x"), ruled(bee, "table ruling b"), replace(70, at1, ad, c1, xd)}, []cell{
			{"x-to-b", []StatusRecord{replace(71, at2, xd, c2, bd)}, ValueMet, at2},
			{"a-to-b", []StatusRecord{replace(72, at2, ad, c2, bd)}, ValueNotMet, ""},
		}},
	} {
		for _, c := range state.cells {
			name := "table-" + state.name + "-" + c.event
			books := dec
			books.ChallengeDecisionsUnnamed = 0
			books.CaseBook = append(append([]StatusRecord(nil), state.book...), c.add...)
			add(name, books, "2026-11-26T12:00:00Z", nil)
			for _, r := range cases[len(cases)-1].Status.Rows {
				if r.ID != "as_described" {
					continue
				}
				in, err := ResolveRow(r, "2026-11-26T12:00:00Z", nil)
				require.NoError(t, err, name)
				stands, from := "", ""
				if i := slices.IndexFunc(in.Rulings, func(r rowstatus.Ruling) bool { return r.Final }); i >= 0 {
					stands = in.Rulings[i].Value
				}
				for _, ru := range r.Input.Rulings {
					if ru.Value == ValueMet && ru.EffectiveFrom != nil { // B
						from = *ru.EffectiveFrom
					}
				}
				assert.Equal(t, c.stands, stands, name)
				assert.Equal(t, c.from, from, name)
				effective := effectiveRuling(books, r.ID, false)
				if c.stands == "" {
					assert.Nil(t, effective, name)
				} else if assert.NotNil(t, effective, name) {
					assert.Equal(t, c.stands, effective.Value, name)
				}
			}
		}
	}
	// A and X both say not_met; their times tell them apart.
	for _, c := range cases {
		if c.Name == "table-a-held-a-to-x" {
			assert.Equal(t, "not_met@2026-11-21T10:00:00Z", c.Stands["as_described"])
		}
	}
	for _, c := range cases {
		if c.Name != "table-x-applies-x-to-b" {
			continue
		}
		for _, r := range c.Status.Rows {
			if r.ID != "as_described" {
				continue
			}
			for at, want := range map[string]string{"2026-11-23T09:00:00Z": "not_met@2026-11-21T11:00:00Z", "2026-11-26T12:00:00Z": "met@2026-11-21T12:00:00Z"} {
				in, err := ResolveRow(r, at, nil)
				require.NoError(t, err)
				assert.Equal(t, want, standsIn(in), at)
			}
		}
	}
	assert.Equal(t, 1, decStatus.ChallengeDecisionsUnnamed)
	for _, r := range decStatus.Rows {
		if r.ID != "as_described" {
			continue
		}
		require.Len(t, r.Input.Rulings, 3)
		decided := "2026-11-23T09:00:00Z"
		assert.Nil(t, r.Input.Rulings[0].ChallengesDecided, "a stamped decision is not made")
		assert.Equal(t, &decided, r.Input.Rulings[1].ReplacedAt)
		assert.Equal(t, []*string{nil, &decided}, r.Input.Rulings[1].ChallengesDecided)
		assert.Equal(t, &decided, r.Input.Rulings[2].EffectiveFrom)
		for at, want := range map[string]int{"2026-11-22T00:00:00Z": 2, "2026-11-26T12:00:00Z": 2} {
			in, err := ResolveRow(r, at, map[uint64]string{13: "2026-11-24T09:00:00Z"})
			require.NoError(t, err)
			assert.Len(t, in.Rulings, want, at)
		}
	}

	// Answers (SH §17.1, status value version 3): each dispute carries the
	// times of the valid answers held to it, matched by the dispute's record
	// digest, so two disputes on one row never share an answer; the agreement's
	// forum classes are the status value's.
	ans := base
	ans.Own = statusBooksOf(t, a, "appendix-a/buyer-book", nil)[:3]
	ans.Counterpart = statusBooksOf(t, a, "appendix-a/seller-book", nil)[:3]
	ans.CaseBook = nil
	mkDispute := func(seq int64, at string) Record {
		db := journalBlock(TypeDispute, at, true)
		db.Seq = seq
		return Record{Block: db, Body: &DisputeBody{Kind: KindDispute, Row: "as_described", Forum: fxForum}}
	}
	d1, d2 := mkDispute(4, "2026-11-12T09:00:00Z"), mkDispute(5, "2026-11-13T09:00:00Z")
	dg1, err := Digest(d1)
	require.NoError(t, err)
	dg2, err := Digest(d2)
	require.NoError(t, err)
	answer := func(seq int64, at, dispute string, items ...StatementItem) Record {
		r := stmtRecord(seq, "", items...)
		r.Block.At = at
		ref := RefTo(dispute)
		r.Body.(*StatementBody).Names = &StatementNames{Dispute: &ref}
		return r
	}
	ans.Own = append(ans.Own,
		StatusRecord{Record: d1, RecordID: label("buyer dispute 1"), Time: KnownTime("2026-11-12T09:00:00Z")},
		StatusRecord{Record: d2, RecordID: label("buyer dispute 2"), Time: KnownTime("2026-11-13T09:00:00Z")},
		// The disputing side's own statement naming its dispute is no answer.
		StatusRecord{Record: answer(6, "2026-11-13T10:00:00Z", dg1, item("as_described", ValueNotMet)), RecordID: label("buyer names own dispute"), Time: KnownTime("2026-11-13T10:00:00Z")})
	ans.Counterpart = append(ans.Counterpart,
		StatusRecord{Record: answer(4, "2026-11-12T10:00:00Z", dg1, item("as_described", ValueMet)), RecordID: label("seller answers 1"), Time: KnownTime("2026-11-12T10:00:00Z")},
		StatusRecord{Record: answer(5, "2026-11-12T11:00:00Z", dg1, item("delivered", ValueMet)), RecordID: label("seller answer, wrong row"), Time: KnownTime("2026-11-12T11:00:00Z")},
		StatusRecord{Record: answer(6, "2026-11-12T12:00:00Z", dg1, item("as_described", ValueMet), item("delivered", ValueMet)), RecordID: label("seller answer, one item off the row"), Time: KnownTime("2026-11-12T12:00:00Z")},
		StatusRecord{Record: answer(7, "2026-11-12T13:00:00Z", dg1), RecordID: label("seller answer, no statement"), Time: KnownTime("2026-11-12T13:00:00Z")},
		StatusRecord{Record: answer(8, "2026-11-20T09:00:00Z", dg2, item("as_described", ValueMet)), RecordID: label("seller answers 2, untimed"), Time: NoTime},
		StatusRecord{Record: answer(9, "2026-11-21T09:00:00Z", dg2, item("as_described", ValueMet)), RecordID: label("seller answers 2, stamped"), Time: StampTime(14)})
	add("answers", ans, "2026-11-26T12:00:00Z", map[uint64]string{14: "2026-11-21T09:00:00Z"})
	ansCase := cases[len(cases)-1].Status
	require.Equal(t, 4, StatusVersion)
	assert.Equal(t, []string{"auto"}, ansCase.Forums)
	for _, r := range ansCase.Rows {
		if r.ID != "as_described" {
			continue
		}
		require.Len(t, r.Input.Disputes, 2)
		assert.Equal(t, []StatusTime{KnownTime("2026-11-12T10:00:00Z")}, r.Input.Disputes[0].Answers, "only the other side's valid answer by digest")
		assert.Equal(t, []StatusTime{NoTime, StampTime(14)}, r.Input.Disputes[1].Answers)
	}

	// counterparty_class (AAC standard-history §7, evidencebook#1349): the
	// buyer's payer settle record states the class; the status value's
	// counterparty_kind is that record's value, read from the buyer's book
	// only (the holder's own when it is the buyer, the counterparty's counted
	// prefix when it is the seller), null when no record there states it and
	// when two different records do. A record the seller signs is not read.
	withClass := func(b StatusBooks, own bool, i int, class string) StatusBooks {
		nb := b
		nb.Own = append([]StatusRecord(nil), b.Own...)
		nb.Counterpart = append([]StatusRecord(nil), b.Counterpart...)
		rs := nb.Counterpart
		if own {
			rs = nb.Own
		}
		rs[i].Record.CounterpartyClass = class
		return nb
	}
	swapped := func(b StatusBooks) StatusBooks {
		nb := b
		nb.Own, nb.Counterpart = b.Counterpart, b.Own
		return nb
	}
	add("class-absent", base, "2026-11-26T12:00:00Z", nil)
	stated := withClass(base, true, 1, ClassShopPreauth)
	add("class-stated", stated, "2026-11-26T12:00:00Z", nil)
	// The seller holds the buyer's payer record in its counterpart book.
	add("class-stated-in-the-counterpart-book", swapped(stated), "2026-11-26T12:00:00Z", nil)
	// Two different payer records of the buyer's book state it, even the same
	// value: the deal reads as lacking it (SH §7).
	twice := stated
	twice.Own = append([]StatusRecord(nil), stated.Own...)
	second := stated.Own[1]
	second.Record.Block.At, second.Record.Block.Seq = "2026-11-05T10:00:00Z", int64(len(stated.Own))+1
	second.RecordID = label("the buyer's second payer record")
	twice.Own = append(twice.Own, second)
	add("class-stated-twice", twice, "2026-11-26T12:00:00Z", nil)
	// A record the seller signs states it: not read, from either side.
	bySeller := withClass(base, false, 6, ClassShopPreauth)
	// A payer leg of a payment signed by the seller, which passes the record
	// check on its own: only the signer's role keeps it from being read.
	bySeller.Counterpart[6].Record.Body = &SettleBody{Leg: LegPayer, Statements: []StatementItem{}, Check: ref('1')}
	add("class-stated-by-the-seller", bySeller, "2026-11-26T12:00:00Z", nil)
	add("class-stated-by-the-seller-held-by-the-seller", swapped(bySeller), "2026-11-26T12:00:00Z", nil)
	byName := func(name string) *string {
		for _, c := range cases {
			if c.Name == name {
				return c.Status.CounterpartyKind
			}
		}
		t.Fatalf("no case %s", name)
		return nil
	}
	shop := ClassShopPreauth
	assert.Nil(t, byName("class-absent"))
	assert.Equal(t, &shop, byName("class-stated"))
	assert.Equal(t, &shop, byName("class-stated-in-the-counterpart-book"))
	assert.Nil(t, byName("class-stated-twice"))
	assert.Nil(t, byName("class-stated-by-the-seller"))
	assert.Nil(t, byName("class-stated-by-the-seller-held-by-the-seller"))

	// payment-refund-not-checked: the payment row's check passed over the
	// payment's own legs, with one refund leg it did not read
	// (evidencebook#722); the row says how many, never which.
	paid := base
	paid.Payments = map[string]PaymentResult{"paid_as_agreed": {Check: PaymentPass, CheckedOver: []string{label("offer")}, NotChecked: []string{label("refund")}}}
	add("payment-refund-not-checked", paid, "2026-11-26T12:00:00Z", nil)

	// times-three-cases: a known time, a record first covered by stamp 4
	// (resolved to its time), and a named record not yet written (its row's
	// dates stay unset).
	three := base
	three.Own = statusBooksOf(t, a, "appendix-a/buyer-book", map[int]StatusTime{1: StampTime(4)})[:2]
	three.Counterpart = statusBooksOf(t, a, "appendix-a/seller-book", nil)[:2]
	three.CaseBook = nil
	add("times-three-cases", three, "2026-11-05T12:00:00Z", map[uint64]string{4: "2026-11-01T10:15:00Z"})

	// unwitnessed-then-witnessed: the same record first covered at stamp 1,
	// whose checkpoint got no named receipt; the fact of stamp 2 names it
	// stamp 1 still, and a reader resolves it from stamp 2's receipt.
	unw := three
	unw.Own = statusBooksOf(t, a, "appendix-a/buyer-book", map[int]StatusTime{1: StampTime(1)})[:2]
	add("unwitnessed-then-witnessed", unw, "2026-11-05T12:00:00Z", map[uint64]string{1: "2026-11-01T11:00:00Z"})

	// carry-forward: a statement whose time is not yet known stays carried
	// until it is known.
	cf := base
	cf.Counterpart = statusBooksOf(t, a, "appendix-a/seller-book", map[int]StatusTime{3: StampTime(7)})
	add("carry-forward", cf, "2026-11-26T12:00:00Z", map[uint64]string{7: "2026-11-10T00:00:00Z"})

	// seen-in-time-resolves (Codex, PR 4c-2b-2 review): the seller states
	// met again in time; the buyer names that standing statement in a
	// record first covered by stamp 5, then
	// disputes in one first covered by stamp 6. Resolved, the naming is in
	// time and the dispute late, so seen_in_time is true over the full
	// books though the fact could not know it.
	sit := base
	sit.Own = statusBooksOf(t, a, "appendix-a/buyer-book", nil)[:3]
	sit.Counterpart = statusBooksOf(t, a, "appendix-a/seller-book", nil)[:3]
	sit.CaseBook = nil
	again := stmtRecord(4, "", item("as_described", ValueMet))
	again.Block.At = "2026-11-12T09:00:00Z"
	sit.Counterpart = append(sit.Counterpart, StatusRecord{Record: again, RecordID: label("seller met again"), Time: KnownTime("2026-11-12T09:00:00Z")})
	standing := label("seller met again")
	naming := stmtRecord(4, standing, item("delivered", ValueMet))
	naming.Block.At = "2026-11-13T09:00:00Z"
	db := journalBlock(TypeDispute, "2026-11-20T09:00:00Z", true)
	db.Seq, db.Seen = 5, Some(standing)
	sit.Own = append(sit.Own,
		StatusRecord{Record: naming, RecordID: label("buyer names delivery"), Time: StampTime(5)},
		StatusRecord{Record: Record{Block: db, Body: &DisputeBody{Kind: KindDispute, Row: "as_described", Forum: fxForum}}, RecordID: label("buyer late dispute"), Time: StampTime(6)})
	add("seen-in-time-resolves", sit, "2026-11-26T12:00:00Z", map[uint64]string{5: "2026-11-13T09:00:00Z", 6: "2026-11-20T09:00:00Z"})
	sitCase := cases[len(cases)-1]
	for _, r := range sitCase.Status.Rows {
		if r.ID == "as_described" {
			require.Len(t, r.Input.Disputes, 1)
			assert.False(t, r.Input.Disputes[0].SeenInTime, "the fact cannot know it")
			in := resolve(t, r, sitCase.At, sitCase.Stamps)
			assert.True(t, in.Disputes[0].SeenInTime, "the reader recomputes it from the resolved times")
		}
	}

	// carry-forward-lower-bound (REQUIRED).
	lb := lowerBoundBooks(t)
	add("carry-forward-lower-bound", lb, "2026-11-26T12:00:00Z", nil)
	lbCase := cases[len(cases)-1]
	assert.Equal(t, rowstatus.InDisagreement, lbCase.Rows["as_described"], "in_disagreement over the full books")
	var asDescribed StatusRow
	for _, r := range lbCase.Status.Rows {
		if r.ID == "as_described" {
			asDescribed = r
		}
	}
	values := []string{}
	for _, s := range asDescribed.Input.Statements {
		values = append(values, s.Side+":"+s.Value)
	}
	assert.Contains(t, values, "seller:cannot_tell", "the earlier timed statement is carried: rowstatus reads it as the untimed one's lower bound")
	res, err := rowstatus.Compute(resolve(t, asDescribed, lbCase.At, nil))
	require.NoError(t, err)
	assert.False(t, res.Local, "local false, as over the full input")

	// A counterparty with no layer (#575): the status value carries the
	// holder's first act, so a reader computes Start from the fact. Before
	// the act it is null; after it, its time is known, first covered by a
	// stamp, or none yet.
	noLayer := func(upto int, at StatusTime) StatusBooks {
		nb := base
		nb.Own = append([]StatusRecord(nil), base.Own[:upto]...)
		ag := *nb.Own[0].Record.Body.(*AgreeBody)
		f := false
		ag.CounterpartyLayer = &f
		nb.Own[0].Record.Body = &ag
		if at != (StatusTime{}) || upto > 1 {
			nb.Own[upto-1].Time = at
		}
		nb.Counterpart, nb.CaseBook = nil, nil
		return nb
	}
	firstAct := func(name string) *StatusFirstAct {
		for _, c := range cases {
			if c.Name == name {
				return c.Status.Start.FirstAct
			}
		}
		return nil
	}
	add("no-layer-before-act", noLayer(1, StatusTime{}), "2026-11-05T12:00:00Z", nil)
	add("no-layer-timed-act", noLayer(2, KnownTime("2026-11-01T10:15:00Z")), "2026-11-05T12:00:00Z", nil)
	add("no-layer-stamped-act", noLayer(2, StampTime(5)), "2026-11-05T12:00:00Z", map[uint64]string{5: "2026-11-01T10:20:00Z"})
	add("no-layer-untimed-act", noLayer(2, NoTime), "2026-11-05T12:00:00Z", nil)
	assert.Nil(t, firstAct("no-layer-before-act"))
	assert.Equal(t, &StatusFirstAct{Time: KnownTime("2026-11-01T10:15:00Z")}, firstAct("no-layer-timed-act"))
	assert.Equal(t, &StatusFirstAct{Time: StampTime(5)}, firstAct("no-layer-stamped-act"))
	assert.Equal(t, &StatusFirstAct{Time: NoTime}, firstAct("no-layer-untimed-act"))
	assert.Nil(t, firstAct("appendix-a"), "a counterparty with the layer has no first act")

	// row-kinds-and-returns (AAC standard-history §15.1, PROFILE "A
	// return"): the offer's rows carry kinds, one left without. The buyer
	// returns an item the seller never receives (A, unused), then another
	// (B, used), whose receipt names it by record id; a second receipt names
	// B too and, B taken, has no partner. The seller records a receipt that
	// names nothing (neither side names the other: one side's alone each).
	// Chain: the seller's receipt R1 names the buyer's return C, then the
	// buyer's return D names R1; R1 answers, so D cannot claim it: C pairs
	// with R1 and D is the buyer's alone. The seller's receipt E comes first
	// and the buyer's return F names it: they pair. Nothing pairs by position.
	kinded := base
	offer := *base.Offer.Body.(*ProposeBody)
	offer.TermsRows.Rows = append([]Row(nil), offer.TermsRows.Rows...)
	for i, k := range []string{RowKindPayment, RowKindDelivery} {
		if i < len(offer.TermsRows.Rows) {
			offer.TermsRows.Rows[i].Kind = k
		}
	}
	kinded.Offer.Body = &offer
	// Both agreements cite the changed offer and its rows digest.
	offerDigest, err := Digest(kinded.Offer)
	require.NoError(t, err)
	rowsDigest, err := RowsDigest(offer.TermsRows)
	require.NoError(t, err)
	cite := func(book []StatusRecord) []StatusRecord {
		out := append([]StatusRecord(nil), book...)
		if len(out) > 0 {
			ag := *out[0].Record.Body.(*AgreeBody)
			ag.Offer, ag.RowsDigest = RefTo(offerDigest), rowsDigest
			out[0].Record.Body = &ag
		}
		return out
	}
	perform := func(seq int64, at, act, answers string) Record {
		b := journalBlock(TypePerform, at, true)
		b.Seq = seq
		return Record{Block: b, Body: &PerformBody{Act: act, Observed: "self", Statements: []StatementItem{}, Check: ref('1'), Answers: answers}}
	}
	kinded.Own, kinded.Counterpart = cite(base.Own), cite(base.Counterpart)
	// The return records follow the base books' records.
	ownBase, otherBase := len(kinded.Own), len(kinded.Counterpart)
	own := func(at, act, name, answers string, tm StatusTime) {
		kinded.Own = append(kinded.Own, StatusRecord{Record: perform(int64(len(kinded.Own))+1, at, act, answers), RecordID: label(name), Time: tm})
	}
	other := func(at, act, name, answers string, tm StatusTime) {
		kinded.Counterpart = append(kinded.Counterpart, StatusRecord{Record: perform(int64(len(kinded.Counterpart))+1, at, act, answers), RecordID: label(name), Time: tm})
	}
	own("2026-11-15T09:00:00Z", ActReturnUnused, "buyer return A", "", KnownTime("2026-11-15T09:00:00Z"))
	own("2026-11-16T09:00:00Z", ActReturnUsed, "buyer return B", "", StampTime(8))
	other("2026-11-18T09:00:00Z", ActReturnReceivedUsed, "seller receipt of B", label("buyer return B"), KnownTime("2026-11-18T09:00:00Z"))
	other("2026-11-18T10:00:00Z", ActReturnReceivedUsed, "seller second receipt of B", label("buyer return B"), KnownTime("2026-11-18T10:00:00Z"))
	other("2026-11-19T09:00:00Z", ActReturnReceivedUnused, "seller receipt naming nothing", "", NoTime)
	own("2026-11-20T09:00:00Z", ActReturnUnused, "buyer return C", "", KnownTime("2026-11-20T09:00:00Z"))
	other("2026-11-21T09:00:00Z", ActReturnReceivedUnused, "seller receipt R1 of C", label("buyer return C"), KnownTime("2026-11-21T09:00:00Z"))
	own("2026-11-22T09:00:00Z", ActReturnUnused, "buyer return D naming R1", label("seller receipt R1 of C"), KnownTime("2026-11-22T09:00:00Z"))
	// The seller records first: receipt E, then the buyer's return F names it.
	other("2026-11-23T09:00:00Z", ActReturnReceivedUsed, "seller receipt E", "", KnownTime("2026-11-23T09:00:00Z"))
	own("2026-11-24T09:00:00Z", ActReturnUsed, "buyer return F naming E", label("seller receipt E"), KnownTime("2026-11-24T09:00:00Z"))
	add("row-kinds-and-returns", kinded, "2026-11-26T12:00:00Z", map[uint64]string{8: "2026-11-16T09:00:00Z"})
	rk := cases[len(cases)-1].Status
	kindsOf := map[string]string{}
	for _, r := range rk.Rows {
		kindsOf[r.ID] = r.Kind
	}
	for _, r := range offer.TermsRows.Rows {
		assert.Equal(t, r.Kind, kindsOf[r.ID], r.ID)
	}
	// Each record by its label and its place among the return records of
	// its book: buyer records are the own book's, seller records the
	// counterpart's, after the base books' records.
	side := func(cond string, tm StatusTime, index int, answers ...int) *StatusReturnSide {
		x := &StatusReturnSide{Condition: cond, Time: tm, Index: index}
		if len(answers) == 1 {
			x.Answers = &answers[0]
		}
		return x
	}
	retA := side("unused", KnownTime("2026-11-15T09:00:00Z"), ownBase+0)
	retB := side("used", StampTime(8), ownBase+1)
	recB := side("used", KnownTime("2026-11-18T09:00:00Z"), otherBase+0, ownBase+1)
	recB2 := side("used", KnownTime("2026-11-18T10:00:00Z"), otherBase+1, ownBase+1)
	recN := side("unused", NoTime, otherBase+2)
	retC := side("unused", KnownTime("2026-11-20T09:00:00Z"), ownBase+2)
	recR1 := side("unused", KnownTime("2026-11-21T09:00:00Z"), otherBase+3, ownBase+2)
	retD := side("unused", KnownTime("2026-11-22T09:00:00Z"), ownBase+3, otherBase+3)
	recE := side("used", KnownTime("2026-11-23T09:00:00Z"), otherBase+4)
	retF := side("used", KnownTime("2026-11-24T09:00:00Z"), ownBase+4, otherBase+4)
	// The holder is the buyer: its returns in its book's order, each with
	// its partner, then the seller's receipts with none.
	assert.Equal(t, []StatusReturn{
		{Buyer: retA}, {Buyer: retB, Seller: recB}, {Buyer: retC, Seller: recR1}, {Buyer: retD}, {Buyer: retF, Seller: recE},
		{Seller: recB2}, {Seller: recN},
	}, rk.Returns)
	// The holder is the seller: the same pairs, in the seller's book's order,
	// then the buyer's returns with no partner (standard-history §15.2).
	add("row-kinds-and-returns-held-by-the-seller", swapped(kinded), "2026-11-26T12:00:00Z", map[uint64]string{8: "2026-11-16T09:00:00Z"})
	assert.Equal(t, []StatusReturn{
		{Buyer: retB, Seller: recB}, {Seller: recB2}, {Seller: recN}, {Buyer: retC, Seller: recR1}, {Buyer: retF, Seller: recE},
		{Buyer: retA}, {Buyer: retD},
	}, cases[len(cases)-1].Status.Returns)
	// Read again with every record held, ReturnsAsOf gives the status
	// value's returns for either holder.
	all := func(StatusTime) bool { return true }
	// No shared identifier (design §8.1): no return record's id is in either
	// holder's status value.
	for _, c := range cases[len(cases)-2:] {
		raw, err := json.Marshal(c.Status)
		require.NoError(t, err)
		for _, rs := range [][]StatusRecord{kinded.Own, kinded.Counterpart} {
			for _, r := range rs {
				assert.NotContains(t, string(raw), r.RecordID)
			}
		}
	}
	assert.Equal(t, rk.Returns, ReturnsAsOf(rk.Returns, RoleBuyer, all))
	assert.Equal(t, cases[len(cases)-1].Status.Returns, ReturnsAsOf(cases[len(cases)-1].Status.Returns, RoleSeller, all))

	got, err := json.MarshalIndent(map[string]any{
		"description": "x-deal-v1 status values (evidencebook#461, docs/design/461-deal-profile.md §8.1): BuildStatus(books) must give status; for each row, rowstatus over the status row's input, with each {\"stamp\": n} resolved as stamps gives (untimed otherwise) at at, gives rows. Written by dealprofile/xdealv1's TestStatusVectors (EB_WRITE_DEAL_V1_VECTORS=1).",
		"cases":       cases,
	}, "", "  ")
	require.NoError(t, err)
	got = append(got, '\n')
	path := filepath.Join(statusDir, "vectors.json")
	if os.Getenv("EB_WRITE_DEAL_V1_VECTORS") == "1" {
		require.NoError(t, os.MkdirAll(statusDir, 0o755))
		require.NoError(t, os.WriteFile(path, got, 0o644))
		return
	}
	want, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.True(t, bytes.Equal(want, got), "status/vectors.json differs from this build's; regenerate only for an intended change")
}

// The vectors replay from the file alone: BuildStatus over each case's books
// gives its status, byte for byte.
func TestStatusVectorsReplay(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(statusDir, "vectors.json"))
	require.NoError(t, err)
	var v struct {
		Cases []struct {
			Name   string          `json:"name"`
			Books  json.RawMessage `json:"books"`
			Status json.RawMessage `json:"status"`
		} `json:"cases"`
	}
	require.NoError(t, json.Unmarshal(raw, &v))
	require.NotEmpty(t, v.Cases)
	for _, c := range v.Cases {
		var b StatusBooks
		require.NoError(t, json.Unmarshal(c.Books, &b), c.Name)
		got, err := BuildStatus(b)
		require.NoError(t, err, c.Name)
		g, err := json.Marshal(got)
		require.NoError(t, err)
		assert.JSONEq(t, string(c.Status), string(g), c.Name)
	}
}

// ReturnsAsOf pairs only the records that exist as of the reader's time
// (standard-history §15.2): two receipts name the buyer's return A, the
// first dated after T and the second untimed. The status value pairs A with
// the first; as of T it does not exist, so A pairs with the second, and a
// return none of whose records exist yet is no result.
func TestReturnsAsOfPairsOnlyHeldRecords(t *testing.T) {
	const at = "2026-11-20T00:00:00Z"
	held := func(tm StatusTime) bool { return tm.Known == "" || tm.Known <= at }
	a := 3
	retA := &StatusReturnSide{Condition: "used", Time: KnownTime("2026-11-10T00:00:00Z"), Index: a}
	recLate := &StatusReturnSide{Condition: "used", Time: KnownTime("2026-11-25T00:00:00Z"), Index: 4, Answers: &a}
	recUntimed := &StatusReturnSide{Condition: "unused", Time: NoTime, Index: 5, Answers: &a}
	retLate := &StatusReturnSide{Condition: "unused", Time: KnownTime("2026-11-26T00:00:00Z"), Index: 6}
	returns := []StatusReturn{{Buyer: retA, Seller: recLate}, {Buyer: retLate}, {Seller: recUntimed}}

	assert.Equal(t, []StatusReturn{{Buyer: retA, Seller: recUntimed}}, ReturnsAsOf(returns, RoleBuyer, held))
	assert.Equal(t, []StatusReturn{{Buyer: retA, Seller: recUntimed}}, ReturnsAsOf(returns, RoleSeller, held))
	assert.Empty(t, ReturnsAsOf(nil, RoleBuyer, held))
}

// TestReturnsFollowTheHoldersBook is the two seller's-card examples of the
// ruling on standard-history §15.2's order (Sherlock2, 2026-12-16): results
// with a record of the holder's side at that record's place in the holder's
// book, then the other side's lone records in that side's book's order.
func TestReturnsFollowTheHoldersBook(t *testing.T) {
	all := func(StatusTime) bool { return true }
	at := func(s string) StatusTime { return KnownTime("2026-11-" + s + "T09:00:00Z") }
	ptr := func(i int) *int { return &i }

	// The buyer returns A then B; the seller receipts R1, answering A, then
	// R2, answering nothing.
	a := &StatusReturnSide{Condition: "used", Time: at("10"), Index: 0}
	b := &StatusReturnSide{Condition: "used", Time: at("11"), Index: 1}
	r1 := &StatusReturnSide{Condition: "used", Time: at("12"), Index: 0, Answers: ptr(0)}
	r2 := &StatusReturnSide{Condition: "unused", Time: at("13"), Index: 1}
	returns := []StatusReturn{{Buyer: a, Seller: r1}, {Buyer: b}, {Seller: r2}}
	assert.Equal(t, []StatusReturn{{Buyer: a, Seller: r1}, {Seller: r2}, {Buyer: b}}, ReturnsAsOf(returns, RoleSeller, all))
	assert.Equal(t, []StatusReturn{{Buyer: a, Seller: r1}, {Buyer: b}, {Seller: r2}}, ReturnsAsOf(returns, RoleBuyer, all))

	// Crossed receipts: the buyer returns A then B; the seller receipts B
	// first, then A. The seller's card lists B's pair first.
	rb := &StatusReturnSide{Condition: "used", Time: at("12"), Index: 0, Answers: ptr(1)}
	ra := &StatusReturnSide{Condition: "used", Time: at("13"), Index: 1, Answers: ptr(0)}
	crossed := []StatusReturn{{Buyer: a, Seller: ra}, {Buyer: b, Seller: rb}}
	assert.Equal(t, []StatusReturn{{Buyer: b, Seller: rb}, {Buyer: a, Seller: ra}}, ReturnsAsOf(crossed, RoleSeller, all))
	assert.Equal(t, []StatusReturn{{Buyer: a, Seller: ra}, {Buyer: b, Seller: rb}}, ReturnsAsOf(crossed, RoleBuyer, all))
}

// standsIn is the value and time of the ruling that stands in in, "" for none.
func standsIn(in rowstatus.Input) string {
	for _, r := range in.Rulings {
		if r.Final && r.Time != nil {
			return r.Value + "@" + *r.Time
		}
	}
	return ""
}
