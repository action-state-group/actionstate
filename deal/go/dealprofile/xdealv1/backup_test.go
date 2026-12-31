// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"encoding/hex"
	"encoding/json"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/rowstatus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// withBackup is b with its offer and both agreements naming a backup
// adjudicator.
func withBackup(t *testing.T, b StatusBooks) StatusBooks {
	t.Helper()
	backup := Some(Adjudicator{KeyID: strings.Repeat("b", 64)})
	of, ok := asPropose(b.Offer.Body)
	require.True(t, ok)
	of.BackupAdjudicator, of.AdjudicatorStatement, of.BackupAdjudicatorStatement = backup, stated(), stated()
	b.Offer.Body = &of
	od, err := Digest(b.Offer)
	require.NoError(t, err)
	for _, book := range []*[]StatusRecord{&b.Own, &b.Counterpart} {
		ag, ok := asAgree((*book)[0].Record.Body)
		require.True(t, ok)
		ag.BackupAdjudicator, ag.AdjudicatorStatement, ag.BackupAdjudicatorStatement = backup, stated(), stated()
		ag.Offer.Digest = od
		*book = slices.Clone(*book)
		(*book)[0].Record.Body = &ag
	}
	return b
}

// finalRulingBooks is Appendix A at as, its ruling with a challenge_by that
// has passed by then.
func finalRulingBooks(t *testing.T, as string) StatusBooks {
	t.Helper()
	_, full := appendixAStatus(t)
	b := heldAt(full, as)
	b.CaseBook = slices.Clone(b.CaseBook)
	for i, r := range b.CaseBook {
		if rb, ok := bodyOf[RulingBody](r.Record.Body); ok {
			body := *rb
			body.ChallengeBy = "2026-11-22T00:00:00Z"
			b.CaseBook[i].Record.Body = &body
		}
	}
	return b
}

// With a backup named no ruling counts: rows, remedies and disputes read as
// with no ruling, and the report still shows the ruling with its own mark
// (actionstate#4452).
func TestABackupNamedRulingDoesNotCount(t *testing.T) {
	const as = "2026-11-28T12:00:00Z"
	named := withBackup(t, finalRulingBooks(t, as))
	named.ConflictingFinalRulings = []string{"as_described"}
	unruled := named
	unruled.CaseBook = nil

	r, err := BuildReport(reportBooks(t, named), keepCopy(as))
	require.NoError(t, err)
	want, err := BuildReport(reportBooks(t, unruled), keepCopy(as))
	require.NoError(t, err)
	row, plain := rowByID(t, r, "as_described"), rowByID(t, want, "as_described")
	assert.Equal(t, rowstatus.InDispute, row.Status)
	assert.Equal(t, plain.Status, row.Status)
	assert.Equal(t, plain.Value, row.Value)
	assert.Equal(t, plain.Remedy, row.Remedy, "a ruling that orders a remedy leaves none due")
	assert.Equal(t, want.Settled, r.Settled)
	assert.Equal(t, want.Disputes, r.Disputes)
	require.NotNil(t, row.Ruling)
	assert.True(t, row.Ruling.Final, "its own mark")
	assert.Equal(t, "2026-11-22T00:00:00Z", row.Ruling.ChallengeBy, "passed")
	assert.Equal(t, FinalityProvisional, row.Ruling.Finality)

	// The status value, which the Standard History derivation recomputes from.
	v, err := BuildStatus(named)
	require.NoError(t, err)
	for _, sr := range v.Rows {
		assert.False(t, sr.Input.ConflictingFinalRulings, sr.ID)
		assert.Nil(t, sr.RulingAgainst, sr.ID)
		for _, ru := range sr.Input.Rulings {
			assert.False(t, ru.Final, sr.ID)
		}
	}
	require.Len(t, v.Disputes, 1)
	assert.Equal(t, OutcomeOpen, v.Disputes[0].Outcome)
}

// With no backup named a ruling marked stepped_in is refused: the row reads as
// with no ruling.
func TestASteppedInRulingWithNoBackupIsNoRuling(t *testing.T) {
	const as = "2026-11-28T12:00:00Z"
	stepped := finalRulingBooks(t, as)
	for i, r := range stepped.CaseBook {
		if rb, ok := bodyOf[RulingBody](r.Record.Body); ok {
			body := *rb
			body.SteppedIn = "refusal"
			stepped.CaseBook[i].Record.Body = &body
		}
	}
	unruled := stepped
	unruled.CaseBook = nil
	r, err := BuildReport(reportBooks(t, stepped), keepCopy(as))
	require.NoError(t, err)
	want, err := BuildReport(reportBooks(t, unruled), keepCopy(as))
	require.NoError(t, err)
	row, plain := rowByID(t, r, "as_described"), rowByID(t, want, "as_described")
	assert.Equal(t, rowstatus.InDispute, row.Status)
	assert.Equal(t, plain.Status, row.Status)
	assert.Equal(t, plain.Value, row.Value)
	assert.Nil(t, row.Ruling)
	v, err := BuildStatus(stepped)
	require.NoError(t, err)
	for _, sr := range v.Rows {
		assert.Empty(t, sr.Input.Rulings, sr.ID)
		assert.Nil(t, sr.RulingAgainst, sr.ID)
	}
}

// A withdrawn dispute on a backup deal reads as withdrawn, ruled on or not.
func TestABackupNamedRulingLeavesAWithdrawalStanding(t *testing.T) {
	const as = "2026-11-28T12:00:00Z"
	named := withBackup(t, finalRulingBooks(t, as))
	for _, book := range []*[]StatusRecord{&named.Own, &named.Counterpart} {
		for _, r := range *book {
			d, ok := bodyOf[DisputeBody](r.Record.Body)
			if !ok || d.Kind != KindDispute {
				continue
			}
			last := (*book)[len(*book)-1]
			prev, err := Digest(last.Record)
			require.NoError(t, err)
			ref := RefTo(prev)
			w := r
			w.Record.Block.Seq, w.Record.Block.Prev = last.Record.Block.Seq+1, &ref
			w.Record.Body = &DisputeBody{Kind: KindWithdrawal, Row: d.Row}
			w.RecordID, w.Time = strings.Repeat("d", 64), KnownTime("2026-11-27T10:00:00Z")
			*book = append(slices.Clone(*book), w)
			break
		}
	}
	unruled := named
	unruled.CaseBook = nil
	r, err := BuildReport(reportBooks(t, named), keepCopy(as))
	require.NoError(t, err)
	want, err := BuildReport(reportBooks(t, unruled), keepCopy(as))
	require.NoError(t, err)
	row, plain := rowByID(t, r, "as_described"), rowByID(t, want, "as_described")
	assert.NotEqual(t, rowstatus.InDispute, row.Status)
	assert.Equal(t, plain.Status, row.Status)
	assert.Equal(t, plain.Remedy, row.Remedy)
	require.Len(t, r.Disputes, 1)
	assert.Equal(t, OutcomeWithdrawn, r.Disputes[0].Outcome)
}

// notReached is b with its as_described row hanging on a record no book
// marks, so the row is not reached.
func notReached(t *testing.T, b StatusBooks) StatusBooks {
	t.Helper()
	of, ok := asPropose(b.Offer.Body)
	require.True(t, ok)
	of.TermsRows.Rows = slices.Clone(of.TermsRows.Rows)
	for i := range of.TermsRows.Rows {
		if of.TermsRows.Rows[i].ID == "as_described" {
			of.TermsRows.Rows[i].Due = Date{After: "never"}
		}
	}
	of.TermsRows.Named = maps.Clone(of.TermsRows.Named)
	of.TermsRows.Named["never"] = Named{Side: RoleSeller, Latest: "2026-11-02T00:00:00Z"}
	b.Offer.Body = &of
	od, err := Digest(b.Offer)
	require.NoError(t, err)
	for _, book := range []*[]StatusRecord{&b.Own, &b.Counterpart} {
		ag, ok := asAgree((*book)[0].Record.Body)
		require.True(t, ok)
		ag.Offer.Digest = od
		*book = slices.Clone(*book)
		(*book)[0].Record.Body = &ag
	}
	return b
}

// A row not reached keeps that status with a backup named, and the report
// still shows its ruling; with no backup it shows none, as before.
func TestABackupNamedRulingShowsOnARowNotReached(t *testing.T) {
	const as = "2026-11-28T12:00:00Z"
	b := notReached(t, finalRulingBooks(t, as))
	plain, err := BuildReport(reportBooks(t, b), keepCopy(as))
	require.NoError(t, err)
	require.Equal(t, rowstatus.NotReached, rowByID(t, plain, "as_described").Status)
	assert.Nil(t, rowByID(t, plain, "as_described").Ruling)

	r, err := BuildReport(reportBooks(t, withBackup(t, b)), keepCopy(as))
	require.NoError(t, err)
	row := rowByID(t, r, "as_described")
	assert.Equal(t, rowstatus.NotReached, row.Status)
	assert.Nil(t, row.Remedy)
	require.NotNil(t, row.Ruling)
	assert.True(t, row.Ruling.Final)
	assert.Equal(t, FinalityProvisional, row.Ruling.Finality)
}

const reportBackupVectors = "../../../../testdata/deal-v1/report-verify/backup.json"

func backupVerifyCases(t *testing.T) []verifyCase {
	t.Helper()
	named := newHandshake(t, func(a *AgreeBody) {
		a.BackupAdjudicator = Some(Adjudicator{KeyID: strings.Repeat("b", 64), RulesDigest: a.Adjudicator.V.RulesDigest, RulesURL: a.Adjudicator.V.RulesURL})
		a.AdjudicatorStatement, a.BackupAdjudicatorStatement = stated(), stated()
		a.OwnTies = &OwnTies{Adjudicator: "none", BackupAdjudicator: Some("none")}
	})
	unnamed := newHandshake(t, nil)
	var cases []verifyCase
	add := func(name string, h *handshake, edit func(row, ruling map[string]any), stage, fragment string) {
		r := sampleReport(t, h, "appendix-a-21-nov")
		ru := rulingRow(t, r)
		for _, row := range r["rows"].([]any) {
			if m := row.(map[string]any); m["ruling"] != nil {
				edit(m, ru)
			}
		}
		c := verifyCase{Name: name, Report: hex.EncodeToString(sealReport(t, "seller", payloadOf(t, r), "")), First: hex.EncodeToString(h.agreementPair)}
		c.Want.Stage, c.Want.Error = stage, fragment
		if stage == "" {
			c.Want.KeyID = h.seller.key()
		}
		cases = append(cases, c)
	}
	// The lawful case: the ruling keeps its mark on a row left in dispute.
	lawful := func(row, ru map[string]any) {
		row["status"], row["remedy"], ru["finality"] = rowstatus.InDispute, nil, FinalityProvisional
	}
	add("backup-final-mark-not-counted", named, lawful, "", "")
	add("backup-ruling-not-marked-final", named, func(row, ru map[string]any) { lawful(row, ru); ru["final"] = false }, "", "")
	add("backup-finality-final", named, func(row, ru map[string]any) { lawful(row, ru); ru["finality"] = FinalityFinal }, StageReport, "this version cannot tell which ruling counts")
	add("backup-finality-absent", named, func(row, ru map[string]any) { lawful(row, ru); delete(ru, "finality") }, StageReport, "this version cannot tell which ruling counts")
	add("backup-ruled-row", named, func(_, ru map[string]any) { ru["finality"] = FinalityProvisional }, StageReport, "this version cannot tell which ruling counts")
	add("backup-ruled-row-without-ruling", named, func(row, _ map[string]any) { row["ruling"] = nil }, StageReport, "this version cannot tell which ruling counts")
	add("backup-ruling-on-a-row-not-reached", named, func(row, ru map[string]any) { lawful(row, ru); row["status"] = rowstatus.NotReached }, "", "")
	add("no-backup-final-on-a-row-not-ruled", unnamed, lawful, StageReport, "a final ruling on a row whose status is")
	return cases
}

// TestReportVerifyBackupVectors writes and checks
// testdata/deal-v1/report-verify/backup.json (EB_WRITE_DEAL_V1_VECTORS=1),
// which the Rust and Python ports replay, and holds VerifyReport to it.
func TestReportVerifyBackupVectors(t *testing.T) {
	cases := backupVerifyCases(t)
	for _, c := range cases {
		report, err := hex.DecodeString(c.Report)
		require.NoError(t, err)
		first, err := hex.DecodeString(c.First)
		require.NoError(t, err)
		_, err = VerifyReport(report, first)
		if c.Want.Stage == "" {
			assert.NoError(t, err, c.Name)
		} else {
			assert.ErrorContains(t, err, c.Want.Error, c.Name)
		}
	}
	b, err := json.MarshalIndent(map[string]any{
		"description": "VerifyReport on a deal whose agreement names a backup adjudicator, where no ruling is known to count (actionstate#4452), in the form of vectors.json. Written by dealprofile/xdealv1 TestReportVerifyBackupVectors (EB_WRITE_DEAL_V1_VECTORS=1).",
		"cases":       cases,
	}, "", "  ")
	require.NoError(t, err)
	b = append(b, '\n')
	if os.Getenv("EB_WRITE_DEAL_V1_VECTORS") == "1" {
		require.NoError(t, os.WriteFile(reportBackupVectors, b, 0o644))
	}
	want, err := os.ReadFile(reportBackupVectors)
	require.NoError(t, err)
	require.Equal(t, string(want), string(b), "rerun with EB_WRITE_DEAL_V1_VECTORS=1")
}
