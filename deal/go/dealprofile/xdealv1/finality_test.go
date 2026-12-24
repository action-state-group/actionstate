package xdealv1

import (
	"encoding/json"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/standardhistory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// RulingFinality is standard-history-v0 16.1 over the witnessed times of the
// challenges (evidencebook#2593): a challenge counts only when it was made in
// time and held as of the report's date.
func TestRulingFinality(t *testing.T) {
	const by, asOf = "2026-11-20T10:00:00Z", "2026-11-21T12:00:00Z"
	for _, c := range []struct {
		name       string
		final      bool
		by         string
		challenges []string
		asOf       string
		want       string
	}{
		{"final with no deadline", true, "", nil, asOf, "final"},
		{"final past its deadline", true, by, nil, asOf, "final"},
		{"final at its deadline", true, by, nil, by, "provisional"},
		{"final before its deadline", true, by, nil, "2026-11-19T00:00:00Z", "provisional"},
		{"challenge made in time keeps it provisional", true, by, []string{"2026-11-19T00:00:00Z"}, asOf, "provisional"},
		{"challenge made at the deadline keeps it provisional", true, by, []string{by}, asOf, "provisional"},
		{"challenge made after the deadline does not", true, by, []string{"2026-11-20T10:00:01Z"}, asOf, "final"},
		{"challenge with a deadline-less ruling does not", true, "", []string{"2026-11-19T00:00:00Z"}, asOf, "final"},
		{"a ruling not marked final is provisional", false, by, nil, asOf, "provisional"},
	} {
		var challenges []standardhistory.Challenge
		for _, at := range c.challenges {
			challenges = append(challenges, standardhistory.Challenge{At: at})
		}
		got, err := RulingFinality(c.final, c.by, challenges, c.asOf)
		require.NoError(t, err, c.name)
		assert.Equal(t, c.want, got, c.name)
	}
	_, err := RulingFinality(true, by, nil, "not a time")
	assert.Error(t, err)
	_, err = RulingFinality(true, "not a time", nil, asOf)
	assert.Error(t, err)
}

// BuildReport states the finality the card would, from the witnessed or
// first-stamp time of each challenge, never from a time a challenge states of
// itself: a challenge first stamped after challenge_by does not keep the
// ruling provisional, one witnessed before it does, and one with no time is
// left out, as the card leaves it out (evidencebook#2593).
func TestBuildReportStatesTheFinalityOfTheCard(t *testing.T) {
	const asOf = "2026-11-21T12:00:00Z"
	_, b := appendixAStatus(t)
	b = heldAt(b, asOf)
	at := -1
	for i, r := range b.CaseBook {
		if rb, ok := r.Record.Body.(*RulingBody); ok && rb.Final && at < 0 {
			at = i
		}
	}
	require.GreaterOrEqual(t, at, 0)
	books := func(deadline string, challenge *StatusTime, stamps map[uint64]string) ReportBooks {
		c := b
		c.CaseBook = append([]StatusRecord(nil), b.CaseBook...)
		body := *c.CaseBook[at].Record.Body.(*RulingBody)
		body.ChallengeBy = deadline
		c.CaseBook[at].Record.Body = &body
		if challenge != nil {
			d, err := Digest(c.CaseBook[at].Record)
			require.NoError(t, err)
			base := c.Own[len(c.Own)-1]
			rec := base
			rec.Record.Body = &DisputeBody{Kind: KindChallenge, Ruling: &Ref{Digest: d}}
			bd, err := Digest(base.Record)
			require.NoError(t, err)
			rec.Record.Block.Seq, rec.Record.Block.Prev = base.Record.Block.Seq+1, &Ref{Digest: bd}
			rec.RecordID = "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
			rec.Time = *challenge
			c.Own = append(append([]StatusRecord(nil), c.Own...), rec)
		}
		rb := reportBooks(t, c)
		rb.Stamps = stamps
		return rb
	}
	finality := func(rb ReportBooks) string {
		r, err := BuildReport(rb, keepCopy(asOf))
		require.NoError(t, err)
		row := rowByID(t, r, "as_described")
		require.NotNil(t, row.Ruling)
		return row.Ruling.Finality
	}
	const by = "2026-11-20T10:00:00Z"
	inTime, late := KnownTime("2026-11-19T00:00:00Z"), KnownTime("2026-11-20T11:00:00Z")
	assert.Equal(t, "final", finality(books("", nil, nil)), "no deadline")
	assert.Equal(t, "final", finality(books(by, nil, nil)), "deadline passed, no challenge")
	assert.Equal(t, "provisional", finality(books("2026-11-22T00:00:00Z", nil, nil)), "deadline not yet reached at as_of")
	assert.Equal(t, "provisional", finality(books(by, &inTime, nil)), "witnessed before the deadline")
	assert.Equal(t, "final", finality(books(by, &late, nil)), "witnessed after the deadline")
	assert.Equal(t, "provisional", finality(books(by, &StatusTime{Stamp: 7}, map[uint64]string{7: "2026-11-19T12:00:00Z"})), "first stamped before the deadline")
	assert.Equal(t, "final", finality(books(by, &StatusTime{Stamp: 7}, map[uint64]string{7: "2026-11-20T12:00:00Z"})), "first stamped after the deadline")
	assert.Equal(t, "final", finality(books(by, &StatusTime{Stamp: 7}, nil)), "no time known: left out, as the card leaves it out")

	// Every ruling states it: the member is on the line, in the JSON, and a
	// ruling not marked final states provisional.
	r, err := BuildReport(books(by, nil, nil), keepCopy(asOf))
	require.NoError(t, err)
	raw, err := json.Marshal(rowByID(t, r, "as_described").Ruling)
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"finality":"final"`)
	_, bb := appendixAStatus(t)
	pr, err := BuildReport(reportBooks(t, heldAt(bb, "2026-11-15T12:00:00Z")), keepCopy("2026-11-15T12:00:00Z"))
	require.NoError(t, err)
	for _, row := range pr.Rows {
		if row.Ruling != nil {
			assert.NotEmpty(t, row.Ruling.Finality, row.ID)
		}
	}
}

// VerifyReport reads ruling.finality as the producer's finding: absent (an
// older report), "provisional", or "final" on a final ruling past its
// challenge_by; another word, "final" on a ruling not marked final and
// "final" at or before challenge_by are refused. These cases stay out of the
// shared vectors (evidencebook#2593).
func TestVerifyReportRulingFinality(t *testing.T) {
	h := newHandshake(t, nil)
	verify := func(edit func(ruling map[string]any)) error {
		r := sampleReport(t, h, "appendix-a-21-nov")
		edit(rulingRow(t, r))
		_, err := VerifyReport(sealReport(t, "seller", payloadOf(t, r), ""), h.agreementPair)
		return err
	}
	require.NoError(t, verify(func(m map[string]any) {}), "as built")
	require.NoError(t, verify(func(m map[string]any) { delete(m, "finality") }), "an older report carries none")
	require.NoError(t, verify(func(m map[string]any) { m["finality"] = "provisional" }))
	require.NoError(t, verify(func(m map[string]any) { m["challenge_by"] = "2026-11-20T10:00:00Z"; m["finality"] = "final" }))
	for _, bad := range []any{"Final", "", "open", 5, true, nil} {
		assert.Error(t, verify(func(m map[string]any) { m["finality"] = bad }), "%v", bad)
	}
	assert.Error(t, verify(func(m map[string]any) { m["challenge_by"] = "2026-11-21T12:00:00Z"; m["finality"] = "final" }), "final at challenge_by")
	assert.Error(t, verify(func(m map[string]any) { m["challenge_by"] = "2026-11-22T00:00:00Z"; m["finality"] = "final" }), "final before challenge_by")
	assert.Error(t, verify(func(m map[string]any) { m["final"] = false; m["finality"] = "final" }), "final on a ruling not marked final")
	// An as_of that is no UTC time cannot pass the deadline by sorting after it as text.
	r := sampleReport(t, h, "appendix-a-21-nov")
	ruling := rulingRow(t, r)
	ruling["challenge_by"], ruling["finality"] = "2026-11-20T10:00:00Z", "final"
	r["as_of"] = "zzz"
	_, err := VerifyReport(sealReport(t, "seller", payloadOf(t, r), ""), h.agreementPair)
	assert.ErrorContains(t, err, "ruling.finality", "final past a deadline with a malformed as_of")
}
