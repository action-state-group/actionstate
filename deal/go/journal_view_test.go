// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/evidencebook/deal/go/dealprofile"
	"github.com/action-state-group/evidencebook/deal/go/dealprofile/xdealv1"
)

// withholdDigest withholds the journal record whose payload commitment is
// digest.
func withholdDigest(t *testing.T, s *side, digest string) {
	t.Helper()
	ctx := t.Context()
	journal, err := s.store.cfg.Shelf.Journal(ctx)
	require.NoError(t, err)
	records, err := journal.Query(ctx, evidencebook.Filter{})
	require.NoError(t, err)
	for _, r := range records {
		for _, c := range r.Header.PayloadCommitments {
			if c == digest {
				_, err := journal.SetRetention(ctx, r.RecordID, evidencebook.Withheld, "test")
				require.NoError(t, err)
				return
			}
		}
	}
	t.Fatalf("the journal holds no record %s", digest)
}

func changeStep(changed ...string) JournalStep {
	if len(changed) == 0 {
		changed = []string{"when"}
	}
	list := make([]any, len(changed))
	for i, c := range changed {
		list[i] = c
	}
	return JournalStep{Kind: xdealv1.TypeDetailChange, Build: func(StepFacts) (StepParts, error) {
		return StepParts{Local: json.RawMessage(`{}`), Record: &JournalRecord{RecordType: xdealv1.TypeDetailChange, Body: map[string]any{"source": "user", "changed": list}}}, nil
	}}
}

// Steps that are local only (open, counterparty_profile, an act that names a
// deal-book record) and a journal record the journal holds are no gap.
func TestJournalViewOfAWholeJournalHasNoGaps(t *testing.T) {
	ctx := t.Context()
	_, seller, dealID := agreedFull(t)
	named := strings.Repeat("b", 64)
	local := func(kind, digest string) JournalStep {
		return JournalStep{Kind: kind, Build: func(StepFacts) (StepParts, error) {
			return StepParts{Local: json.RawMessage(`{"kind":"` + kind + `"}`), Digest: digest}, nil
		}}
	}
	_, err := seller.store.SealJournal(ctx, dealID, local("open", ""), local("counterparty_profile", ""), local("act", named), changeStep())
	require.NoError(t, err)
	v, err := seller.store.DealJournalView(ctx, dealID)
	require.NoError(t, err)
	assert.Len(t, v.Records, 1)
	assert.Empty(t, v.Gaps)
}

// A step stored whose append is still pending is the journal's missing
// record, and is not appended by the read.
func TestJournalViewCountsAPendingAppend(t *testing.T) {
	ctx := t.Context()
	_, seller, dealID := agreedFull(t)
	_, err := seller.store.SealJournal(ctx, dealID, changeStep())
	require.NoError(t, err)
	missing := strings.Repeat("c", 64)
	_, err = seller.db.ExecContext(ctx, `INSERT INTO deal_v1_events (deal_id, n, kind, local, record_digest, payload, record_type) VALUES (?, 2, ?, 'null', ?, ?, ?)`,
		dealID, xdealv1.TypeApproval, missing, []byte("{}"), xdealv1.TypeApproval)
	require.NoError(t, err)
	v, err := seller.store.DealJournalView(ctx, dealID)
	require.NoError(t, err)
	assert.Equal(t, []xdealv1.Gap{{State: xdealv1.GapMissing, After: 1, Kind: xdealv1.TypeApproval, RecordType: xdealv1.TypeApproval, N: 2, Digest: missing}}, v.Gaps)
	var n int
	require.NoError(t, seller.db.QueryRowContext(ctx, `SELECT count(*) FROM deal_v1_events WHERE deal_id=? AND payload IS NOT NULL`, dealID).Scan(&n))
	assert.Equal(t, 1, n, "the read wrote nothing")
}

// A step appended and cleared of its payload, whose journal payload is later
// withheld, is still the deal's known gap; a withheld record no step names
// is of unknown owner, told apart.
func TestJournalViewKnowsAClearedStepBySteps(t *testing.T) {
	ctx := t.Context()
	_, seller, dealID := agreedFull(t)
	steps, err := seller.store.SealJournal(ctx, dealID, changeStep(), optionsStep(2), changeStep("place"))
	require.NoError(t, err)
	seller.tick()
	var pending int
	require.NoError(t, seller.db.QueryRowContext(ctx, `SELECT count(*) FROM deal_v1_events WHERE deal_id=? AND payload IS NOT NULL`, dealID).Scan(&pending))
	require.Zero(t, pending, "cleared")
	withholdDigest(t, seller, steps[1].Digest)
	withholdDigest(t, seller, steps[2].Digest)
	// The third step's row is gone: nothing names its record.
	_, err = seller.db.ExecContext(ctx, `DELETE FROM deal_v1_events WHERE deal_id=? AND n=3`, dealID)
	require.NoError(t, err)
	v, err := seller.store.DealJournalView(ctx, dealID)
	require.NoError(t, err)
	assert.Len(t, v.Records, 1)
	assert.Equal(t, []xdealv1.Gap{
		{State: xdealv1.GapUnreadable, After: 1, Kind: xdealv1.TypeAgentMove, RecordType: xdealv1.TypeAgentMove, N: 2, Digest: steps[1].Digest},
		{State: xdealv1.GapUnknownOwner, After: 1, Digest: steps[2].Digest},
	}, v.Gaps)
	journal, err := seller.store.DealJournal(ctx, dealID)
	require.NoError(t, err)
	assert.Len(t, journal, 1, "DealJournal still skips what it cannot read")
}

// A step whose record stands before an earlier step's in the journal is out
// of order.
func TestJournalViewReportsAnOutOfOrderStep(t *testing.T) {
	ctx := t.Context()
	_, seller, dealID := agreedFull(t)
	steps, err := seller.store.SealJournal(ctx, dealID, changeStep(), optionsStep(2))
	require.NoError(t, err)
	_, err = seller.db.ExecContext(ctx, `UPDATE deal_v1_events SET n = n + 10 WHERE deal_id=?`, dealID)
	require.NoError(t, err)
	_, err = seller.db.ExecContext(ctx, `UPDATE deal_v1_events SET n = CASE n WHEN 11 THEN 2 ELSE 1 END WHERE deal_id=?`, dealID)
	require.NoError(t, err)
	v, err := seller.store.DealJournalView(ctx, dealID)
	require.NoError(t, err)
	require.Len(t, v.Gaps, 1)
	assert.Equal(t, xdealv1.GapMisordered, v.Gaps[0].State)
	assert.Equal(t, steps[0].Digest, v.Gaps[0].Digest)
}

// An act whose authorization rests on a list the journal can no longer read
// could not be checked: the call refuses with the reason and acts nothing.
func TestAuthorizeCouldNotCheckAMissingOptionsList(t *testing.T) {
	ctx := t.Context()
	_, seller, dealID := agreedFull(t)
	steps, err := seller.store.SealJournal(ctx, dealID, optionsStep(2), pickStep(2))
	require.NoError(t, err)
	seller.tick()
	card := nonceOf("gap card")
	checked, err := seller.store.Check(ctx, dealID, CheckIn{Check: xdealv1.CheckBody{CheckBody: dealprofile.CheckBody{Action: "commit"}}, Verdict: passVerdict(card)})
	require.NoError(t, err)
	seller.tick()
	_, err = seller.store.SealJournal(ctx, dealID, approvalStep(checked.Verdict, card, nonceOf("said")))
	require.NoError(t, err)
	seller.tick()
	withholdDigest(t, seller, steps[0].Digest)
	d0, err := seller.store.Deal(ctx, dealID)
	require.NoError(t, err)
	book, err := seller.store.OwnBook(ctx, d0)
	require.NoError(t, err)
	_, err = seller.store.Perform(ctx, dealID, PerformIn{Check: checked.Check, Act: "deliver", Observed: "carrier_scan"})
	var cnc *xdealv1.CouldNotCheckError
	require.True(t, errors.As(err, &cnc), "%v", err)
	var na *NotAuthorizedError
	assert.True(t, errors.As(err, &na))
	d, err := seller.store.Deal(ctx, dealID)
	require.NoError(t, err)
	after, err := seller.store.OwnBook(ctx, d)
	require.NoError(t, err)
	assert.Len(t, after, len(book), "no act was sealed in the book")
}

// A digest that two steps share (two identical records sealed in one second)
// is no out-of-order step, and a digest that another deal's step names too
// stays this deal's own gap.
func TestJournalViewSharedDigests(t *testing.T) {
	ctx := t.Context()
	_, seller, dealID := agreedFull(t)
	steps, err := seller.store.SealJournal(ctx, dealID, changeStep(), optionsStep(2), changeStep())
	require.NoError(t, err)
	require.Equal(t, steps[0].Digest, steps[2].Digest, "same record, same second")
	v, err := seller.store.DealJournalView(ctx, dealID)
	require.NoError(t, err)
	assert.Empty(t, v.Gaps)
	_, err = seller.db.ExecContext(ctx, `INSERT INTO deal_v1_events (deal_id, n, kind, local, record_digest, payload) VALUES ('another-deal', 1, ?, 'null', ?, NULL)`,
		xdealv1.TypeAgentMove, steps[1].Digest)
	require.NoError(t, err)
	withholdDigest(t, seller, steps[1].Digest)
	v, err = seller.store.DealJournalView(ctx, dealID)
	require.NoError(t, err)
	require.Len(t, v.Gaps, 1)
	assert.Equal(t, xdealv1.GapUnreadable, v.Gaps[0].State, "the deal's own step wins over another deal's")
}

// Of two records with one digest, the withheld one is the step it stands for.
func TestJournalViewPlacesAWithheldDuplicate(t *testing.T) {
	ctx := t.Context()
	_, seller, dealID := agreedFull(t)
	steps, err := seller.store.SealJournal(ctx, dealID, changeStep(), optionsStep(2), changeStep())
	require.NoError(t, err)
	require.Equal(t, steps[0].Digest, steps[2].Digest)
	journal, err := seller.store.cfg.Shelf.Journal(ctx)
	require.NoError(t, err)
	records, err := journal.Query(ctx, evidencebook.Filter{})
	require.NoError(t, err)
	// Withhold the last of the three records (the second copy).
	_, err = journal.SetRetention(ctx, records[len(records)-1].RecordID, evidencebook.Withheld, "test")
	require.NoError(t, err)
	v, err := seller.store.DealJournalView(ctx, dealID)
	require.NoError(t, err)
	require.Len(t, v.Gaps, 1)
	assert.Equal(t, int64(3), v.Gaps[0].N, "the third step, not the first")
	assert.Equal(t, 2, v.Gaps[0].After)
}

// A withheld claim changes no authorization.
func TestAuthorizeIgnoresAnUnreadableClaim(t *testing.T) {
	ctx := t.Context()
	_, seller, dealID := agreedFull(t)
	card := nonceOf("claim card")
	checked, err := seller.store.Check(ctx, dealID, CheckIn{Check: xdealv1.CheckBody{CheckBody: dealprofile.CheckBody{Action: "commit"}}, Verdict: passVerdict(card)})
	require.NoError(t, err)
	seller.tick()
	_, err = seller.store.SealJournal(ctx, dealID, approvalStep(checked.Verdict, card, nonceOf("said")))
	require.NoError(t, err)
	seller.tick()
	steps, err := seller.store.SealJournal(ctx, dealID, JournalStep{Kind: xdealv1.TypeClaim, Build: func(StepFacts) (StepParts, error) {
		return StepParts{Record: &JournalRecord{RecordType: xdealv1.TypeClaim, Body: map[string]any{"text": "shipped", "source": "seller"}}}, nil
	}})
	require.NoError(t, err)
	seller.tick()
	withholdDigest(t, seller, steps[0].Digest)
	_, err = seller.store.Perform(ctx, dealID, PerformIn{Check: checked.Check, Act: "deliver", Observed: "carrier_scan"})
	require.NoError(t, err, "a withheld claim leaves the authorization decidable")
}

// A step is judged by the type of the record it sealed, not by the name its
// caller gave it (here a detail_change named "claim"), and a step sealed
// before the type was kept is taken to change an authorization.
func TestAuthorizeCouldNotCheckAnUnreadableChange(t *testing.T) {
	ctx := t.Context()
	_, seller, dealID := agreedFull(t)
	card := nonceOf("change card")
	checked, err := seller.store.Check(ctx, dealID, CheckIn{Check: xdealv1.CheckBody{CheckBody: dealprofile.CheckBody{Action: "commit"}}, Verdict: passVerdict(card)})
	require.NoError(t, err)
	seller.tick()
	_, err = seller.store.SealJournal(ctx, dealID, approvalStep(checked.Verdict, card, nonceOf("said")))
	require.NoError(t, err)
	seller.tick()
	change := changeStep()
	change.Kind = "claim" // the caller's name for it says nothing of the record sealed
	steps, err := seller.store.SealJournal(ctx, dealID, change)
	require.NoError(t, err)
	seller.tick()
	withholdDigest(t, seller, steps[0].Digest)
	_, err = seller.store.Perform(ctx, dealID, PerformIn{Check: checked.Check, Act: "deliver", Observed: "carrier_scan"})
	var cnc *xdealv1.CouldNotCheckError
	assert.True(t, errors.As(err, &cnc), "%v", err)
	// A row from before the record type was kept is taken to change one too.
	_, err = seller.db.ExecContext(ctx, `UPDATE deal_v1_events SET record_type='', kind='claim' WHERE deal_id=? AND n=?`, dealID, steps[0].N)
	require.NoError(t, err)
	_, err = seller.store.Perform(ctx, dealID, PerformIn{Check: checked.Check, Act: "deliver", Observed: "carrier_scan"})
	assert.True(t, errors.As(err, &cnc), "%v", err)
}

// A details change a stopped run stored again after a check, with the record
// an earlier change sealed, still voids the check: the second change is not
// hidden by the first's record in the journal (evidencebook#1597).
func TestAnIdenticalDetailsChangeAfterACheckVoidsIt(t *testing.T) {
	ctx := t.Context()
	_, seller, dealID := agreedFull(t)
	steps, err := seller.store.SealJournal(ctx, dealID, changeStep())
	require.NoError(t, err)
	card := nonceOf("identical card")
	checked, err := seller.store.Check(ctx, dealID, CheckIn{Check: xdealv1.CheckBody{CheckBody: dealprofile.CheckBody{Action: "commit"}}, Verdict: passVerdict(card)})
	require.NoError(t, err)
	_, err = seller.store.SealJournal(ctx, dealID, approvalStep(checked.Verdict, card, nonceOf("said")))
	require.NoError(t, err)
	pendingCopy(t, seller, dealID, steps[0].Digest)

	v, err := seller.store.DealJournalView(ctx, dealID)
	require.NoError(t, err)
	require.Len(t, v.Gaps, 1)
	assert.Equal(t, xdealv1.GapMissing, v.Gaps[0].State)

	_, err = seller.store.Perform(ctx, dealID, PerformIn{Check: checked.Check, Act: "deliver", Observed: "carrier_scan"})
	var na *NotAuthorizedError
	require.ErrorAs(t, err, &na)
	assert.Contains(t, err.Error(), "changed the details after its check")
}
