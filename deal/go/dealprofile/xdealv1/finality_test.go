package xdealv1

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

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
		got, err := RulingFinality(c.final, c.by, c.challenges, c.asOf)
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

// The cases of standard-history-v0's finality-7.json, each run through a real
// report: a case book with the ruling, a challenge record per challenge and a
// challenge_decision record per decision, read by BuildReport
// (evidencebook#2441). The file's October times are moved two months on, to after
// the Appendix A ruling.
func TestFinality7CasesThroughTheReport(t *testing.T) {
	raw, err := os.ReadFile("../../../../testdata/standard-history-v0/finality-7.json")
	require.NoError(t, err)
	var set struct {
		Cases []struct {
			ID     string
			Inputs struct {
				Ruling struct {
					Final       bool
					ChallengeBy *string `json:"challenge_by"`
					Challenges  []struct {
						At        string
						DecidedAt *string `json:"decided_at"`
					}
				}
				At string
			}
			Expected string
		}
	}
	require.NoError(t, json.Unmarshal(raw, &set))
	later := func(s string) string {
		at, err := time.Parse(time.RFC3339, s)
		require.NoError(t, err)
		return at.AddDate(0, 2, 0).UTC().Format(time.RFC3339)
	}

	_, b := appendixAStatus(t)
	at := -1
	for i, r := range b.CaseBook {
		if rb, ok := r.Record.Body.(*RulingBody); ok && rb.Final && at < 0 {
			at = i
		}
	}
	require.GreaterOrEqual(t, at, 0)

	ran, decided := 0, 0
	for _, c := range set.Cases {
		if !c.Inputs.Ruling.Final {
			continue // the appendix's ruling is final; TestRulingFinality has the other
		}
		asOf := later(c.Inputs.At)
		book := heldAt(b, asOf)
		require.Greater(t, len(book.CaseBook), at, "%s: the ruling is held at %s", c.ID, asOf)
		book.CaseBook = append([]StatusRecord(nil), book.CaseBook...)
		book.Own = append([]StatusRecord(nil), book.Own...)
		body := *book.CaseBook[at].Record.Body.(*RulingBody)
		body.ChallengeBy = ""
		if by := c.Inputs.Ruling.ChallengeBy; by != nil {
			body.ChallengeBy = later(*by)
		}
		book.CaseBook[at].Record.Body = &body
		ruling, err := Digest(book.CaseBook[at].Record)
		require.NoError(t, err)

		for i, ch := range c.Inputs.Ruling.Challenges {
			prev := book.Own[len(book.Own)-1]
			pd, err := Digest(prev.Record)
			require.NoError(t, err)
			rec := prev
			rec.Record.Body = &DisputeBody{Kind: KindChallenge, Ruling: &Ref{Digest: ruling}}
			rec.Record.Block.Seq, rec.Record.Block.Prev = prev.Record.Block.Seq+1, &Ref{Digest: pd}
			rec.Record.Block.RecordType = TypeDispute
			rec.RecordID = strings.Repeat(strconv.Itoa(i+1), 64)
			rec.Time = KnownTime(later(ch.At))
			book.Own = append(book.Own, rec)
			if ch.DecidedAt == nil {
				continue
			}
			challenge, err := Digest(rec.Record)
			require.NoError(t, err)
			dec := book.CaseBook[at]
			dec.Record.Body = &ChallengeDecisionBody{Ruling: Ref{Digest: ruling}, Challenge: Ref{Digest: challenge}, Outcome: "upheld"}
			dec.Record.Block.RecordType = TypeChallengeDecision
			dec.RecordID = strings.Repeat(string(rune('a'+i)), 64)
			dec.Time = KnownTime(later(*ch.DecidedAt))
			book.CaseBook = append(book.CaseBook, dec)
			decided++
		}

		// A decision after the report's date does not exist yet: a report refuses
		// the record, and is built from the book as it was held then.
		if last := book.CaseBook[len(book.CaseBook)-1]; last.Time.Known > asOf {
			_, err := BuildReport(reportBooks(t, book), keepCopy(asOf))
			assert.ErrorContains(t, err, "after as_of", c.ID)
			book.CaseBook = book.CaseBook[:len(book.CaseBook)-1]
		}
		r, err := BuildReport(reportBooks(t, book), keepCopy(asOf))
		require.NoError(t, err, c.ID)
		row := rowByID(t, r, "as_described")
		require.NotNil(t, row.Ruling, c.ID)
		assert.Equal(t, c.Expected, row.Ruling.Finality, c.ID)
		ran++
	}
	assert.Equal(t, 13, ran)
	assert.Positive(t, decided)
}
