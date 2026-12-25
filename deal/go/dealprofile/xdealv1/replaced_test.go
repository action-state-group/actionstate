// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"testing"

	"github.com/action-state-group/actionstate/deal/go/rowstatus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A replaced ruling stands until the decision's time, and its replacement has
// no effect before it (PROFILE.md section 5); an untimed decision is not made.
func TestRulingsAt(t *testing.T) {
	early, late := "2026-11-02T00:00:00Z", "2026-11-05T00:00:00Z"
	decision := recRef{bookCase, 2}
	in := rowstatus.Input{Rulings: []rowstatus.Ruling{{Final: true, Value: ValueNotMet}, {Final: true, Value: ValueMet}}}
	src := rowSources{rulings: []recRef{{bookCase, 0}, {bookCase, 1}}, rulingChallengeBy: []string{"", ""},
		rulingChallenges: [][]recRef{nil, nil}, decided: [][]*recRef{nil, nil},
		replaced: []*recRef{&decision, nil}, replaces: []*recRef{nil, &decision}}
	for _, c := range []struct {
		name     string
		decided  rowstatus.Time
		at, want string
	}{
		{"before the decision", &late, early, ValueNotMet},
		{"at the decision", &late, late, ValueMet},
		{"untimed decision", nil, late, ValueNotMet},
	} {
		got, _ := rulingsAt(in, src, func(recRef) rowstatus.Time { return c.decided }, c.at)
		if assert.Len(t, got.Rulings, 1, c.name) {
			assert.Equal(t, c.want, got.Rulings[0].Value, c.name)
		}
	}

	row := StatusRow{Input: StatusRowInput{Rulings: []StatusRuling{
		{Final: true, Value: ValueNotMet, Time: KnownTime(early), ReplacedAt: &StatusTime{Known: late}},
		{Final: true, Value: ValueMet, Time: KnownTime(early), EffectiveFrom: &StatusTime{Known: late}},
	}}}
	for at, want := range map[string]string{early: ValueNotMet, late: ValueMet} {
		got, err := ResolveRow(row, at, nil)
		assert.NoError(t, err)
		if assert.Len(t, got.Rulings, 1, at) {
			assert.Equal(t, want, got.Rulings[0].Value, at)
		}
	}
}

// A replacement is believed only when it is a final ruling with the old one's
// row and terms, the decided challenge (where held) names the old one, and
// neither ruling was replaced before.
func TestReplacementsOf(t *testing.T) {
	ruling := func(digest, row, forum string, final bool) caseEntry {
		return caseEntry{digest: digest, rec: Record{Body: &RulingBody{Row: row, Forum: forum, Final: final}}}
	}
	decision := func(old, challenge, next string) caseEntry {
		ref := RefTo(next)
		return caseEntry{rec: Record{Body: &ChallengeDecisionBody{Ruling: RefTo(old), Challenge: RefTo(challenge), Outcome: OutcomeReplaced, Replacement: &ref}}}
	}
	a, b := ruling("a", "r", "f", true), ruling("b", "r", "f", true)
	for _, c := range []struct {
		name       string
		entries    []caseEntry
		challenged map[string]string
		want       string
	}{
		{"replaced", []caseEntry{a, b, decision("a", "c", "b")}, map[string]string{"c": "a"}, "b"},
		{"challenge not held", []caseEntry{a, b, decision("a", "c", "b")}, nil, "b"},
		{"challenge names another ruling", []caseEntry{a, b, decision("a", "c", "b")}, map[string]string{"c": "z"}, "a"},
		{"another row", []caseEntry{a, ruling("b", "s", "f", true), decision("a", "c", "b")}, nil, "a"},
		{"another forum", []caseEntry{a, ruling("b", "r", "g", true), decision("a", "c", "b")}, nil, "a"},
		{"not final", []caseEntry{a, ruling("b", "r", "f", false), decision("a", "c", "b")}, nil, "a"},
		{"back to a replaced one", []caseEntry{a, b, decision("a", "c", "b"), decision("b", "d", "a")}, nil, "b"},
	} {
		assert.Equal(t, c.want, replacementsOf(c.entries, c.challenged).applied["r"], c.name)
	}
}

// A remedy performed counts for the ruling standing at the time asked about,
// and a replacement whose decision has only a stamp is not made: the value's
// disputes were computed without it.
func TestResolveRowRemediesAndStampedDecision(t *testing.T) {
	early, late := "2026-11-02T00:00:00Z", "2026-11-05T00:00:00Z"
	row := StatusRow{Input: StatusRowInput{
		Rulings: []StatusRuling{
			{Final: true, Value: ValueNotMet, Time: KnownTime(early), ReplacedAt: &StatusTime{Known: late}},
			{Final: true, Value: ValueMet, Time: KnownTime(early), EffectiveFrom: &StatusTime{Known: late}},
		},
		Remedies: []StatusTimeOnly{{Time: KnownTime(early), Rulings: []int{0}}},
	}}
	before, err := ResolveRow(row, early, nil)
	assert.NoError(t, err)
	assert.Len(t, before.Remedies, 1)
	after, err := ResolveRow(row, late, nil)
	assert.NoError(t, err)
	assert.Empty(t, after.Remedies)

	stamped := StampTime(3)
	row.Input.Rulings[0].ReplacedAt, row.Input.Rulings[1].EffectiveFrom = &stamped, &stamped
	got, err := ResolveRow(row, late, map[uint64]string{3: early})
	assert.NoError(t, err)
	if assert.Len(t, got.Rulings, 1) {
		assert.Equal(t, ValueNotMet, got.Rulings[0].Value)
	}
}

// A decision that does not hold decides nothing: the challenge stays
// undecided, and a later one of it that holds counts. A second decision of a
// challenge never does.
func TestReplacementsOfDecided(t *testing.T) {
	ruling := func(digest, row string, final bool) caseEntry {
		return caseEntry{digest: digest, rec: Record{Body: &RulingBody{Row: row, Final: final}}}
	}
	decision := func(old, challenge, outcome, next string) caseEntry {
		body := &ChallengeDecisionBody{Ruling: RefTo(old), Challenge: RefTo(challenge), Outcome: outcome}
		if next != "" {
			ref := RefTo(next)
			body.Replacement = &ref
		}
		return caseEntry{rec: Record{Body: body}}
	}
	got := replacementsOf([]caseEntry{ruling("a", "r", true), ruling("b", "s", true),
		decision("a", "c", OutcomeReplaced, "b")}, nil)
	assert.Empty(t, got.decided, "a replacement on another row")
	got = replacementsOf([]caseEntry{ruling("a", "r", false), ruling("b", "r", true),
		decision("a", "c", OutcomeReplaced, "b")}, nil)
	assert.Empty(t, got.replaced, "a ruling not marked final is not replaced")
	got = replacementsOf([]caseEntry{ruling("a", "r", true), ruling("b", "r", true),
		decision("a", "c", OutcomeUpheld, ""), decision("a", "c", OutcomeReplaced, "b")}, nil)
	assert.Empty(t, got.replaced, "a second decision of one challenge")
	assert.Equal(t, map[string]int{"c": 2}, got.decided)
}

// The disputes' ruling is chosen as the rows choose it: a challenge's first
// decision counts even while untimed, so a later timed replacement of the same
// challenge changes nothing.
func TestEffectiveRulingKeepsTheFirstDecision(t *testing.T) {
	_, books := appendixAStatus(t)
	var ruling StatusRecord
	for _, r := range books.CaseBook {
		if rb, ok := r.Record.Body.(*RulingBody); ok && rb.Final && ruling.Record.Body == nil {
			ruling = r
		}
	}
	require.NotNil(t, ruling.Record.Body)
	body := *ruling.Record.Body.(*RulingBody)
	other := body
	other.Value = ValueMet
	if body.Value == ValueMet {
		other.Value = ValueNotMet
	}
	a, b := ruling, ruling
	a.Record.Body, b.Record.Body = &body, &other
	digestOf := func(r Record) string {
		d, err := Digest(r)
		require.NoError(t, err)
		return d
	}
	ref := RefTo(digestOf(b.Record))
	decision := func(outcome string, replacement *Ref, at StatusTime) StatusRecord {
		block := journalBlock(TypeChallengeDecision, "2026-11-23T09:00:00Z", true)
		block.DealID, block.Seq = ruling.Record.Block.DealID, ruling.Record.Block.Seq+1
		return StatusRecord{Record: Record{Block: block, Body: &ChallengeDecisionBody{Ruling: RefTo(digestOf(a.Record)),
			Challenge: RefTo(digestOf(a.Record)), Outcome: outcome, Replacement: replacement}}, Time: at}
	}
	books.CaseBook = []StatusRecord{a, decision(OutcomeUpheld, nil, StampTime(3)), b,
		decision(OutcomeReplaced, &ref, KnownTime("2026-11-23T09:00:00Z"))}
	got := effectiveRuling(books, body.Row, false)
	require.NotNil(t, got)
	assert.Equal(t, body.Value, got.Value)
	books.CaseBook = []StatusRecord{a, b, books.CaseBook[3]}
	assert.Equal(t, other.Value, effectiveRuling(books, body.Row, false).Value, "without the first decision")
}

// An untimed replacement alone is not made for the disputes' ruling either.
func TestEffectiveRulingUntimedReplacement(t *testing.T) {
	books := statusVectorBooks(t, "decisions")
	before := effectiveRuling(books, "as_described", false)
	require.NotNil(t, before)
	assert.Equal(t, ValueMet, before.Value, "timed: the replacement")
	for i, r := range books.CaseBook {
		if d, ok := bodyOf[ChallengeDecisionBody](r.Record.Body); ok && d.Outcome == OutcomeReplaced {
			books.CaseBook[i].Time = StampTime(15)
		}
	}
	after := effectiveRuling(books, "as_described", false)
	require.NotNil(t, after)
	assert.Equal(t, ValueNotMet, after.Value)
}
