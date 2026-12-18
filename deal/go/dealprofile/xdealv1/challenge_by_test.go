// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testdata/deal-v1/records/challenge-by.json: a ruling's challenge_by is RFC
// 3339 UTC to the second with Z and later than the ruling's at
// (PROFILE.md section 5, evidencebook#2006). The frozen Rust and Python
// ports read the same file with their own expectations.
func TestChallengeByRecords(t *testing.T) {
	raw, err := os.ReadFile("../../../../testdata/deal-v1/records/challenge-by.json")
	require.NoError(t, err)
	var v struct {
		Cases []struct {
			Name   string          `json:"name"`
			Record json.RawMessage `json:"record"`
			Go     struct {
				Valid    bool   `json:"valid"`
				Stage    string `json:"stage"`
				Contains string `json:"contains"`
			} `json:"go"`
		} `json:"cases"`
	}
	require.NoError(t, json.Unmarshal(raw, &v))
	require.NotEmpty(t, v.Cases)
	for _, c := range v.Cases {
		t.Run(c.Name, func(t *testing.T) {
			err := Check(c.Record)
			if c.Go.Valid {
				require.NoError(t, err)
				return
			}
			var se *StageError
			require.True(t, errors.As(err, &se), "%v", err)
			assert.Equal(t, c.Go.Stage, se.Stage)
			assert.Contains(t, se.Detail, c.Go.Contains)
		})
	}
}

// The report copies challenge_by from the effective ruling, and a ruling
// without one leaves the member out (evidencebook#2006).
func TestBuildReportCopiesChallengeBy(t *testing.T) {
	_, b := appendixAStatus(t)
	b = heldAt(b, "2026-11-21T12:00:00Z")
	build := func(books StatusBooks) ReportRuling {
		r, err := BuildReport(reportBooks(t, books), keepCopy("2026-11-21T12:00:00Z"))
		require.NoError(t, err)
		row := rowByID(t, r, "as_described")
		require.NotNil(t, row.Ruling)
		return *row.Ruling
	}
	assert.Empty(t, build(b).ChallengeBy, "a ruling that carries none states none")
	raw, err := json.Marshal(build(b))
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "challenge_by")

	// The effective ruling is the first final one: a later final ruling's
	// deadline is not the report's.
	withDeadline := func(i int, deadline string) StatusBooks {
		c := b
		c.CaseBook = append([]StatusRecord(nil), b.CaseBook...)
		body := *c.CaseBook[i].Record.Body.(*RulingBody)
		body.ChallengeBy = deadline
		c.CaseBook[i].Record.Body = &body
		return c
	}
	final := -1
	for i, r := range b.CaseBook {
		if rb, ok := r.Record.Body.(*RulingBody); ok && rb.Final && final < 0 {
			final = i
		}
	}
	require.GreaterOrEqual(t, final, 0)
	assert.Equal(t, "2026-11-20T10:00:00Z", build(withDeadline(final, "2026-11-20T10:00:00Z")).ChallengeBy)
}

// VerifyReport accepts a report whose ruling carries challenge_by and refuses
// one that is not RFC 3339 UTC to the second with Z, also when the ruling is
// against no one; these cases stay out of the shared vectors the frozen
// ports replay (evidencebook#782).
func TestVerifyReportRulingChallengeBy(t *testing.T) {
	h := newHandshake(t, nil)
	verify := func(edit func(ruling map[string]any)) error {
		r := sampleReport(t, h, "appendix-a-21-nov")
		edit(rulingRow(t, r))
		_, err := VerifyReport(sealReport(t, "seller", payloadOf(t, r), ""), h.agreementPair)
		return err
	}
	require.NoError(t, verify(func(m map[string]any) {}))
	require.NoError(t, verify(func(m map[string]any) { m["challenge_by"] = "2026-11-20T10:00:00Z" }))
	// Year 0 is a time Go's calendar holds; the Python port reads it the same way.
	require.NoError(t, verify(func(m map[string]any) { m["challenge_by"] = "0000-02-29T00:00:00Z" }))
	for _, bad := range []any{"2026-11-20 10:00:00", "2026-11-20T10:00:00+00:00", "2026-11-20T10:00:00.5Z", "2026-02-30T10:00:00Z", "", 5, true} {
		assert.Error(t, verify(func(m map[string]any) { m["challenge_by"] = bad }), "%v", bad)
		assert.Error(t, verify(func(m map[string]any) { m["against"] = nil; m["challenge_by"] = bad }), "against null, %v", bad)
	}
}

// SealedRulingBody finds the ruling the case book holds with a body's content
// whatever its deadline, so a retry resends what was first sealed: a deadline
// first sealed is kept, a ruling sealed without one keeps stating none, and a
// ruling of other content is not found (evidencebook#2006).
func TestSealedRulingBodyKeepsTheFirstDeadline(t *testing.T) {
	ctx := context.Background()
	_, adjudicator, dispute, buyerCopy := caseFixture(t)
	c, err := CheckCase(dispute, []CaseCopy{buyerCopy}, adjudicator.key())
	require.NoError(t, err)
	at := time.Date(2026, 11, 3, 10, 0, 0, 0, time.UTC)
	body := c.RulingOf(ValueNotMet, Some(RoleSeller), nil, false, "")

	_, found, err := SealedRulingBody(ctx, adjudicator.shelf, c, body)
	require.NoError(t, err)
	assert.False(t, found, "an empty case book holds none")

	first := body
	first.ChallengeBy = at.Add(7 * 24 * time.Hour).Format(time.RFC3339)
	sealed, err := SealRuling(ctx, adjudicator.shelf, c, first, at)
	require.NoError(t, err)
	assert.Equal(t, "2026-11-10T10:00:00Z", first.ChallengeBy)

	// A retry an hour later would compute another deadline; the first one is
	// the ruling's, and sealing it again returns the same ruling.
	held, found, err := SealedRulingBody(ctx, adjudicator.shelf, c, body)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, first.ChallengeBy, held.ChallengeBy)
	again, err := SealRuling(ctx, adjudicator.shelf, c, held, at.Add(time.Hour))
	require.NoError(t, err)
	assert.True(t, again.Existing)
	assert.Equal(t, sealed.Digest, again.Digest)

	recomputed := body
	recomputed.ChallengeBy = at.Add(time.Hour + 7*24*time.Hour).Format(time.RFC3339)
	_, err = SealRuling(ctx, adjudicator.shelf, c, recomputed, at.Add(time.Hour))
	assert.NoError(t, err, "a non-final ruling of another body is another ruling")
	_, found, err = SealedRulingBody(ctx, adjudicator.shelf, c, c.RulingOf(ValueMet, NullOf[string](), nil, false, ""))
	require.NoError(t, err)
	assert.False(t, found, "other content is no retry")
}

// A ruling sealed before the member existed keeps stating no deadline on a
// retry: the held body has none, and it is the body sent again.
func TestSealedRulingBodyOfALegacyRuling(t *testing.T) {
	ctx := context.Background()
	_, adjudicator, dispute, buyerCopy := caseFixture(t)
	c, err := CheckCase(dispute, []CaseCopy{buyerCopy}, adjudicator.key())
	require.NoError(t, err)
	at := time.Date(2026, 11, 3, 10, 0, 0, 0, time.UTC)
	body := c.RulingOf(ValueNotMet, Some(RoleSeller), nil, true, "")
	sealed, err := SealRuling(ctx, adjudicator.shelf, c, body, at)
	require.NoError(t, err)

	retry := body
	retry.ChallengeBy = "2026-11-10T11:00:00Z" // what a retry would compute
	held, found, err := SealedRulingBody(ctx, adjudicator.shelf, c, retry)
	require.NoError(t, err)
	require.True(t, found)
	assert.Empty(t, held.ChallengeBy)
	again, err := SealRuling(ctx, adjudicator.shelf, c, held, at.Add(time.Hour))
	require.NoError(t, err)
	assert.True(t, again.Existing)
	assert.Equal(t, sealed.Digest, again.Digest)
}
