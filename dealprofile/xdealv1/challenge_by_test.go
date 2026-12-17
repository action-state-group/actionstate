// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testdata/deal-v1/records/challenge-by.json: a ruling's challenge_by is RFC
// 3339 UTC to the second with Z and later than the ruling's at
// (PROFILE.md section 5, evidencebook#2006). The frozen Rust and Python
// ports read the same file with their own expectations.
func TestChallengeByRecords(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/deal-v1/records/challenge-by.json")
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
	for _, bad := range []any{"2026-11-20 10:00:00", "2026-11-20T10:00:00+00:00", "2026-11-20T10:00:00.5Z", "2026-02-30T10:00:00Z", "", 5, true} {
		assert.Error(t, verify(func(m map[string]any) { m["challenge_by"] = bad }), "%v", bad)
		assert.Error(t, verify(func(m map[string]any) { m["against"] = nil; m["challenge_by"] = bad }), "against null, %v", bad)
	}
}
