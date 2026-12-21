package book

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// evidencebook#1325: a case's records are committed at its stated time.

// runPlacedBackfillCmd is runCaseBackfillCmd with --place-at-stated-time.
func runPlacedBackfillCmd(t *testing.T, p cli.Profile, source string) (caseBackfillResult, error) {
	t.Helper()
	out, err := invoke(t, "", "backfill", "run", "--profile", p.Name, "--source", source, "--case-books", "--place-at-stated-time")
	var result caseBackfillResult
	if strings.HasPrefix(out, "{") {
		require.NoError(t, json.Unmarshal([]byte(out), &result), out)
	}
	return result, err
}

func withCaseBook(t *testing.T, p cli.Profile, logID string, fn func(book *evidencebook.Book)) {
	t.Helper()
	opened, err := openBook(t.Context(), caseProfile(p, logID), false)
	require.NoError(t, err)
	defer func() { require.NoError(t, opened.release()) }()
	fn(opened.book)
}

func caseRecords(t *testing.T, p cli.Profile, logID string) (records []evidencebook.Record) {
	t.Helper()
	withCaseBook(t, p, logID, func(book *evidencebook.Book) {
		var err error
		records, err = book.Query(t.Context(), evidencebook.Filter{})
		require.NoError(t, err)
	})
	return records
}

func recordIDs(records []evidencebook.Record) (ids []string) {
	for _, r := range records {
		ids = append(ids, r.RecordID)
	}
	return ids
}

// placedCaseA backfills the two tickets with the wall clock far after their
// day, and returns the profile and case A's result.
func placedCaseA(t *testing.T) (cli.Profile, caseImport) {
	t.Helper()
	p := backfillProfile(t)
	backfillPinClock(t, "2026-09-30T19:05:00Z")
	pass, err := runPlacedBackfillCmd(t, p, twoTickets(t))
	require.NoError(t, err)
	return p, caseOf(t, pass, caseA)
}

// requestWith is the conversation request with its provenance_mode members
// changed (a nil value removes one).
func requestWith(t *testing.T, a caseImport, changes map[string]any) string {
	t.Helper()
	path := caseConversationRequest(t, a.ImportBatch, a.ImportedAt)
	var doc map[string]any
	require.NoError(t, json.Unmarshal(mustRead(t, path), &doc))
	mode := doc["provenance_mode"].(map[string]any)
	for k, v := range changes {
		if v == nil {
			delete(mode, k)
		} else {
			mode[k] = v
		}
	}
	raw, err := json.Marshal(doc)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, raw, 0o600))
	return path
}

func closeCaseDay(t *testing.T, p cli.Profile, caseID, date string) (closeResult, error) {
	t.Helper()
	out, err := invoke(t, "", "close", "--profile", p.Name, "--case", caseID, "--period", "day", "--date", date, "--counterparty", "peer")
	var result closeResult
	if strings.HasPrefix(out, "{") {
		require.NoError(t, json.Unmarshal([]byte(out), &result), out)
	}
	return result, err
}

// Conditions 1 to 4 of the bar "a backdated record time never reads as
// observed on that day": the stated time is the record's committed_at, the
// marking is in the record, the commit time is recoverable and the rung stays
// self_attested; the pass book and the Close keep the wall clock.
func TestPlacedCaseRecordsSayTheyAreBackdated(t *testing.T) {
	p, a := placedCaseA(t)
	stated := time.Date(2026, 9, 27, 17, 0, 30, 0, time.UTC) // case A's latest row

	records := caseRecords(t, p, a.LogID)
	require.GreaterOrEqual(t, len(records), 2)
	for _, r := range records {
		require.NotNil(t, r.Header.Placement, "%s: the marking is in the committed record", r.Header.RecordType)
		assert.Equal(t, stated.Format(time.RFC3339Nano), r.Header.CommittedAt)
		assert.Equal(t, evidencebook.PlacementRungSelfAttested, r.Header.Placement.TimeRung, "the stated time stays self_attested")
		actual, err := time.Parse(time.RFC3339Nano, r.Header.Placement.ActualCommitAt)
		require.NoError(t, err)
		assert.True(t, actual.After(stated), "the commit time is recoverable and later than the stated one")
		assert.WithinDuration(t, time.Now(), actual, time.Hour, "it is the book's own clock")
	}
	// The marking is also on each record's Capsule, which a withheld bundle
	// always shows (evidencebook#1330), exactly as the book states it.
	withCaseBook(t, p, a.LogID, func(book *evidencebook.Book) {
		for _, r := range records {
			sealed, err := book.Sealed(t.Context(), r.RecordID)
			require.NoError(t, err)
			marker, err := evidencebook.ReadTimeMarker(sealed.Capsule)
			require.NoError(t, err)
			assert.Equal(t, evidencebook.TimeMarker{Known: true, Placed: true}, marker, "%s: the Capsule says it is placed", r.Header.RecordType)
		}
	})
	var imported backfillImport
	for _, r := range records {
		if r.Header.RecordType == recordTypeBackfillImport {
			require.NoError(t, json.Unmarshal(r.Header.Statement, &imported))
		}
	}
	require.NotNil(t, imported.TimePlacement, "the import record says its case is placed")
	assert.Equal(t, "self_attested", imported.TimePlacement.TimeRung)
	assert.Equal(t, stated.Format(time.RFC3339Nano), imported.TimePlacement.StatedAt)

	// The pass book is not a case's: its records are committed live.
	withCaseBook(t, p, passLogID(p), func(book *evidencebook.Book) {
		pass, err := book.Query(t.Context(), evidencebook.Filter{})
		require.NoError(t, err)
		for _, r := range pass {
			assert.Nil(t, r.Header.Placement)
		}
	})
}

// A Close of the past day covers exactly the case's records; the Close itself
// is committed at the real time and counts them as placed; a day that has not
// ended is still refused.
func TestCloseOfAPlacedDayCoversExactlyTheCaseRecords(t *testing.T) {
	p, a := placedCaseA(t)
	want := recordIDs(caseRecords(t, p, a.LogID))

	closed, err := closeCaseDay(t, p, caseA, "2026-09-27")
	require.NoError(t, err)
	assert.Equal(t, len(want), closed.PlacedRecords)
	var statement evidencebook.CloseStatement
	require.NoError(t, json.Unmarshal(closed.Close, &statement))
	total := 0
	for _, n := range statement.CountsByKind {
		total += n
	}
	assert.Equal(t, len(want), total, "the window holds exactly the case's records: %v", statement.CountsByKind)
	assert.Equal(t, want[len(want)-1], statement.Head.Digest, "its head is the case's last record")

	withCaseBook(t, p, a.LogID, func(book *evidencebook.Book) {
		record, err := book.Get(t.Context(), closed.RecordID)
		require.NoError(t, err)
		assert.Nil(t, record.Header.Placement, "a Close is never placed")
		at, err := time.Parse(time.RFC3339Nano, record.Header.CommittedAt)
		require.NoError(t, err)
		assert.True(t, at.After(time.Date(2026, 9, 28, 0, 0, 0, 0, time.UTC)), "the Close of a past day is committed at the real time")
	})

	today := time.Now().UTC().Format("2006-01-02")
	_, err = closeCaseDay(t, p, caseA, today)
	require.ErrorContains(t, err, "has not ended")
}

// backfill run and case publish are separate invocations; each retries
// cleanly, and a case's records stay in one non-decreasing order.
func TestPlacedPublishIsAnotherInvocationAndRetries(t *testing.T) {
	p, a := placedCaseA(t)
	request := caseConversationRequest(t, a.ImportBatch, a.ImportedAt)
	publish := func(args ...string) (cli.Publication, error) {
		out, err := invoke(t, "", append([]string{"case", "publish", "--profile", p.Name, "--case", caseA, "--request", request}, args...)...)
		var pub cli.Publication
		if strings.HasPrefix(out, "{") {
			require.NoError(t, json.Unmarshal([]byte(out), &pub), out)
		}
		return pub, err
	}
	before := len(caseRecords(t, p, a.LogID))

	first, err := publish("--backfilled")
	require.NoError(t, err)
	again, err := publish("--backfilled")
	require.NoError(t, err)
	assert.Equal(t, first.CapsuleID, again.CapsuleID, "a retry returns the record already published")
	records := caseRecords(t, p, a.LogID)
	require.Len(t, records, before+1)
	last := records[len(records)-1]
	require.NotNil(t, last.Header.Placement)
	assert.Equal(t, "2026-09-27T17:00:30Z", last.Header.CommittedAt, "the case's stated time, not the request's own")
	var previous time.Time
	for _, r := range records {
		at, err := time.Parse(time.RFC3339Nano, r.Header.CommittedAt)
		require.NoError(t, err)
		assert.False(t, at.Before(previous), "times are non-decreasing in the book")
		previous = at
	}

	// The day's Close, at the real time, then a retry of the publish: the
	// existing record comes back and nothing is appended.
	closed, err := closeCaseDay(t, p, caseA, "2026-09-27")
	require.NoError(t, err)
	assert.Equal(t, before+1, closed.PlacedRecords)
	afterClose := len(caseRecords(t, p, a.LogID))
	again, err = publish("--backfilled")
	require.NoError(t, err)
	assert.Equal(t, first.CapsuleID, again.CapsuleID)
	assert.Len(t, caseRecords(t, p, a.LogID), afterClose, "the retry added nothing")

	// A new record after the Close would follow a live one: refused.
	other := requestWith(t, a, map[string]any{"source_asserted_at": "2026-09-27T17:00:10Z"})
	var doc map[string]any
	require.NoError(t, json.Unmarshal(mustRead(t, other), &doc))
	doc["payload"] = map[string]any{"case": "task-1-b"}
	raw, err := json.Marshal(doc)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(other, raw, 0o600))
	out, err := invoke(t, "", "case", "publish", "--profile", p.Name, "--case", caseA, "--request", other, "--backfilled")
	require.Error(t, err, out)
	assert.Contains(t, out+err.Error(), "never follows a live one")
	assert.Len(t, caseRecords(t, p, a.LogID), afterClose)
}

// Without --backfilled a request's own provenance changes nothing: the record
// is committed at the book's clock, unmarked.
func TestOrdinaryPublishCannotBackdate(t *testing.T) {
	p, a := placedCaseA(t)
	before := len(caseRecords(t, p, a.LogID))
	out, err := invoke(t, "", "case", "publish", "--profile", p.Name, "--case", caseA, "--request", caseConversationRequest(t, a.ImportBatch, a.ImportedAt))
	require.NoError(t, err, out)
	records := caseRecords(t, p, a.LogID)
	require.Len(t, records, before+1)
	last := records[len(records)-1]
	assert.Nil(t, last.Header.Placement)
	assert.NotEqual(t, "2026-09-27T17:00:30Z", last.Header.CommittedAt)
	at, err := time.Parse(time.RFC3339Nano, last.Header.CommittedAt)
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now(), at, time.Hour, "the wall clock")
}

// --backfilled places only a self-attested request of this book's own import.
func TestBackfilledPublishRefusals(t *testing.T) {
	p, a := placedCaseA(t)
	for name, tc := range map[string]struct {
		change map[string]any
		want   string
	}{
		"a request that is not a backfill": {map[string]any{"mode": "contemporaneous", "import_batch": nil, "imported_at": nil, "source_asserted_at": nil, "time_rung": nil, "source_ref": nil}, "provenance_mode is backfilled"},
		"another import batch":             {map[string]any{"import_batch": "backfill:other#9"}, "holds no import record of batch"},
		"a witnessed time":                 {map[string]any{"time_rung": "witnessed"}, "time_rung"},
		"another import time":              {map[string]any{"imported_at": "2026-09-30T19:06:00Z"}, "holds no import record of batch"},
	} {
		t.Run(name, func(t *testing.T) {
			path := requestWith(t, a, tc.change)
			before := len(caseRecords(t, p, a.LogID))
			out, err := invoke(t, "", "case", "publish", "--profile", p.Name, "--case", caseA, "--request", path, "--backfilled")
			require.Error(t, err, out)
			assert.Contains(t, out+err.Error(), tc.want)
			assert.Len(t, caseRecords(t, p, a.LogID), before, "nothing written")
		})
	}
}

// A later pass for a case whose tail is newer than the time it states is
// refused, never appended backwards.
func TestAnOlderAppendToAnExistingCaseIsRefused(t *testing.T) {
	p, a := placedCaseA(t)
	before := len(caseRecords(t, p, a.LogID))
	older := writeSource(t,
		caseLine(caseA, "mia_li_3668"),
		caseRow(caseA, "call-a0", 3, "2026-09-27T16:00:00Z", false),
		caseHorizon(3, "2026-09-27T16:00:00Z"),
	)
	backfillPinClock(t, "2026-10-01T00:00:00Z")
	out, err := invoke(t, "", "backfill", "run", "--profile", p.Name, "--source", older, "--case-books", "--place-at-stated-time")
	require.Error(t, err, out)
	assert.Contains(t, out+err.Error(), "only move forward")
	assert.Len(t, caseRecords(t, p, a.LogID), before, "nothing written")

	// A later row of the same day is a forward append, placed at its time.
	newer := writeSource(t,
		caseLine(caseA, "mia_li_3668"),
		caseRow(caseA, "call-a3", 3, "2026-09-27T20:00:00Z", false),
		caseHorizon(3, "2026-09-27T20:00:00Z"),
	)
	out, err = invoke(t, "", "backfill", "run", "--profile", p.Name, "--source", newer, "--case-books", "--place-at-stated-time")
	require.NoError(t, err, out)
	records := caseRecords(t, p, a.LogID)
	require.Greater(t, len(records), before)
	assert.Equal(t, "2026-09-27T20:00:00Z", records[len(records)-1].Header.CommittedAt)
}

// A case whose rows span two UTC days, or lie in the future, is refused.
func TestCasePlacementRefusals(t *testing.T) {
	p, a := placedCaseA(t)
	now := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	withCaseBook(t, p, a.LogID, func(book *evidencebook.Book) {
		span := func(from, to string) *backfillSpan { return &backfillSpan{Earliest: from, Latest: to} }
		_, err := casePlacement(t.Context(), book, caseA, span("2026-09-27T20:00:00Z", "2026-09-28T01:00:00Z"), now)
		assert.ErrorContains(t, err, "more than one UTC day")
		_, err = casePlacement(t.Context(), book, caseA, span("2026-09-28T20:00:00Z", "2026-09-28T21:00:00Z"), now)
		assert.ErrorContains(t, err, "a case stays on one UTC day")
		_, err = casePlacement(t.Context(), book, caseA, span("2026-09-27T20:00:00Z", "2026-09-27T21:00:00Z"), time.Date(2026, 9, 27, 20, 30, 0, 0, time.UTC))
		assert.ErrorContains(t, err, "a placement is a past time")
		at, err := casePlacement(t.Context(), book, caseA, span("2026-09-27T20:00:00Z", "2026-09-27T20:00:00.123456789Z"), now)
		require.NoError(t, err)
		assert.Equal(t, "2026-09-27T20:00:00.123456Z", at.Format(time.RFC3339Nano), "the book's own precision")
		tail, ok, err := tailPlacement(t.Context(), book)
		require.NoError(t, err)
		assert.True(t, ok)
		assert.Equal(t, "2026-09-27T17:00:30Z", tail.Format(time.RFC3339))
	})
}

// Live case-shelf commits keep the wall clock and still refuse
// SOURCE_DATE_EPOCH; a placed case's Close and checkpoint use real time.
func TestLiveCaseShelfCommitsKeepTheWallClock(t *testing.T) {
	p, a := placedCaseA(t)
	t.Setenv(SourceDateEpochEnv, "1790000000")
	out, err := invoke(t, "", "case", "publish", "--profile", p.Name, "--case", caseA, "--request", caseConversationRequest(t, a.ImportBatch, a.ImportedAt))
	require.Error(t, err, out)
	assert.Contains(t, out+err.Error(), "only a JSONL book is reproduced")
	require.NoError(t, os.Unsetenv(SourceDateEpochEnv))

	out, err = invoke(t, "", "case", "checkpoint", "--profile", p.Name, "--case", caseA)
	require.NoError(t, err, out)
	records := caseRecords(t, p, a.LogID)
	for _, r := range records {
		if r.Header.RecordType != recordTypeBackfillImport && r.Header.Placement == nil {
			at, err := time.Parse(time.RFC3339Nano, r.Header.CommittedAt)
			require.NoError(t, err)
			assert.WithinDuration(t, time.Now(), at, time.Hour, "%s is committed at the real time", r.Header.RecordType)
		}
	}
}

// The Capsule's own rule still fails a witnessed time with no corroboration
// for a record of the case shelf.
func TestATimeRungOverclaimStillFailsOnTheCaseShelf(t *testing.T) {
	p, a := placedCaseA(t)
	path := requestWith(t, a, map[string]any{"time_rung": "witnessed"})
	before := len(caseRecords(t, p, a.LogID))
	for _, args := range [][]string{{}, {"--backfilled"}} {
		out, err := invoke(t, "", append([]string{"case", "publish", "--profile", p.Name, "--case", caseA, "--request", path}, args...)...)
		require.Error(t, err, out)
		assert.Contains(t, out+err.Error(), "witnessed")
	}
	assert.Len(t, caseRecords(t, p, a.LogID), before)
}

// A pass repeated on the same source writes nothing more; a pass with one
// case spanning two days is refused before any case is written.
func TestPlacedBackfillRetryAndPreflight(t *testing.T) {
	p, a := placedCaseA(t)
	before := len(caseRecords(t, p, a.LogID))
	out, err := invoke(t, "", "backfill", "run", "--profile", p.Name, "--source", twoTickets(t), "--case-books", "--place-at-stated-time")
	require.NoError(t, err, out)
	assert.Len(t, caseRecords(t, p, a.LogID), before, "a retry of the same pass adds nothing")

	fresh := backfillProfile(t)
	backfillPinClock(t, "2026-09-30T19:05:00Z")
	spanning := writeSource(t,
		caseLine(caseA, ""),
		caseLine(caseB, ""),
		caseRow(caseB, "call-b1", 0, "2026-09-27T18:00:00Z", false),
		caseRow(caseA, "call-a1", 1, "2026-09-27T23:00:00Z", false),
		caseRow(caseA, "call-a2", 2, "2026-09-28T01:00:00Z", false),
		caseHorizon(0, "2026-09-27T18:00:00Z"),
	)
	out, err = invoke(t, "", "backfill", "run", "--profile", fresh.Name, "--source", spanning, "--case-books", "--place-at-stated-time")
	require.Error(t, err, out)
	assert.Contains(t, out+err.Error(), "more than one UTC day")
	assert.Empty(t, caseList(t, fresh), "no case of the pass was written")
}

// The request must be the case's own conversation Capsule, and cite nothing
// that corroborates the source time (the verifier would derive witnessed).
func TestBackfilledPublishBindsTheRequestToTheCase(t *testing.T) {
	p, a := placedCaseA(t)
	before := len(caseRecords(t, p, a.LogID))
	publish := func(mutate func(doc map[string]any)) (string, error) {
		path := requestWith(t, a, nil)
		var doc map[string]any
		require.NoError(t, json.Unmarshal(mustRead(t, path), &doc))
		mutate(doc)
		raw, err := json.Marshal(doc)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(path, raw, 0o600))
		out, err := invoke(t, "", "case", "publish", "--profile", p.Name, "--case", caseA, "--request", path, "--backfilled")
		if err != nil {
			out += err.Error()
		}
		return out, err
	}
	out, err := publish(func(doc map[string]any) { doc["capsule"].(map[string]any)["ActionID"] = caseB })
	require.Error(t, err, out)
	assert.Contains(t, out, "not the case")
	out, err = publish(func(doc map[string]any) {
		doc["capsule"].(map[string]any)["References"] = []any{map[string]any{"Type": "witness", "DigestAlg": "SHA-256", "Digest": rawDigest("w"), "CitationPurpose": "corroborates_source_time"}}
	})
	require.Error(t, err, out)
	assert.Contains(t, out, "corroborates the source time", "refused by the placement check, not the request decoder")
	assert.Len(t, caseRecords(t, p, a.LogID), before, "nothing written")
}

// A request first published at the book's clock cannot be placed afterwards:
// --backfilled does not report success for a record the day's Close misses.
func TestBackfilledAfterAnOrdinaryPublishIsRefused(t *testing.T) {
	p, a := placedCaseA(t)
	request := caseConversationRequest(t, a.ImportBatch, a.ImportedAt)
	out, err := invoke(t, "", "case", "publish", "--profile", p.Name, "--case", caseA, "--request", request)
	require.NoError(t, err, out)
	out, err = invoke(t, "", "case", "publish", "--profile", p.Name, "--case", caseA, "--request", request, "--backfilled")
	require.Error(t, err, out)
	assert.Contains(t, out+err.Error(), "cannot place it afterwards")
}

// One refused case writes nothing of the pass, and a case with no row taken
// has no book, so its first pass with a row can still place it.
func TestPlacedBackfillIsAllOrNothingAndCreatesCasesWithRows(t *testing.T) {
	p, a := placedCaseA(t)
	sizeA := len(caseRecords(t, p, a.LogID))
	// Case B is new and valid; case A's new row is on another UTC day than A's root.
	backfillPinClock(t, "2026-10-02T00:00:00Z")
	source := writeSource(t,
		caseLine(caseB, ""), caseLine(caseA, "mia_li_3668"),
		caseRow(caseB, "call-b9", 3, "2026-09-27T21:00:00Z", false),
		caseRow(caseA, "call-a9", 4, "2026-09-28T09:00:00Z", false),
		caseHorizon(3, "2026-09-27T21:00:00Z"),
	)
	out, err := invoke(t, "", "backfill", "run", "--profile", p.Name, "--source", source, "--case-books", "--place-at-stated-time")
	require.Error(t, err, out)
	assert.Contains(t, out+err.Error(), "a case stays on one UTC day")
	assert.Len(t, caseRecords(t, p, a.LogID), sizeA)
	passes := 0
	withCaseBook(t, p, passLogID(p), func(book *evidencebook.Book) {
		imports, err := backfillImports(t.Context(), book)
		require.NoError(t, err)
		passes = len(imports)
	})
	assert.Equal(t, 1, passes, "the pass record was not written")

	// A case whose only row is refused has no book, then is placed later.
	fresh := backfillProfile(t)
	backfillPinClock(t, "2026-09-30T19:05:00Z")
	result, err := runPlacedBackfillCmd(t, fresh, writeSource(t,
		caseLine(caseA, ""), caseLine(caseB, ""),
		caseRow(caseA, "call-x", 0, "2026-09-27T17:00:00Z", false),
		caseRow(caseB, "call-x", 0, "2026-09-27T17:00:00Z", false)))
	require.ErrorIs(t, err, cli.ErrPartial)
	assert.Empty(t, caseOf(t, result, caseB).LogID, "case B has no book yet")
	next := writeSource(t, caseLine(caseB, ""), caseRow(caseB, "call-y", 1, "2026-09-27T18:00:00Z", false))
	out, err = invoke(t, "", "backfill", "run", "--profile", fresh.Name, "--source", next, "--case-books", "--place-at-stated-time")
	require.NoError(t, err, out)
	logID, err := caseLogID(fresh, caseB)
	require.NoError(t, err)
	for _, r := range caseRecords(t, fresh, logID) {
		assert.NotNil(t, r.Header.Placement)
	}
}

// A pass whose case is placed earlier than its book's tail, or whose book
// already ends in a Close, is refused before any case of the pass is written.
func TestPlacedBackfillPreflightsTheTailOfExistingCases(t *testing.T) {
	p, a := placedCaseA(t)
	bLog, err := caseLogID(p, caseB)
	require.NoError(t, err)
	b := caseImport{LogID: bLog}
	sizeA := len(caseRecords(t, p, a.LogID))
	_, err = closeCaseDay(t, p, caseB, "2026-09-27") // B now ends in a Close
	require.NoError(t, err)
	sizeB := len(caseRecords(t, p, b.LogID))
	passes := func() (n int) {
		withCaseBook(t, p, passLogID(p), func(book *evidencebook.Book) {
			imports, err := backfillImports(t.Context(), book)
			require.NoError(t, err)
			n = len(imports)
		})
		return n
	}
	before := passes()

	backfillPinClock(t, "2026-10-02T00:00:00Z")
	source := writeSource(t,
		caseLine(caseA, "mia_li_3668"), caseLine(caseB, ""),
		caseRow(caseA, "call-a9", 3, "2026-09-27T18:00:00Z", false),
		caseRow(caseB, "call-b9", 4, "2026-09-27T19:00:00Z", false),
		caseHorizon(3, "2026-09-27T18:00:00Z"),
	)
	out, err := invoke(t, "", "backfill", "run", "--profile", p.Name, "--source", source, "--case-books", "--place-at-stated-time")
	require.Error(t, err, out)
	assert.Contains(t, out+err.Error(), "never follows a live one")
	assert.Len(t, caseRecords(t, p, a.LogID), sizeA, "case A, valid alone, was not written")
	assert.Len(t, caseRecords(t, p, b.LogID), sizeB)
	assert.Equal(t, before, passes(), "the pass record was not written")

	// An earlier time than A's tail on the same day.
	older := writeSource(t,
		caseLine(caseA, "mia_li_3668"),
		caseRow(caseA, "call-a8", 3, "2026-09-27T16:00:00Z", false),
		caseHorizon(3, "2026-09-27T16:00:00Z"),
	)
	out, err = invoke(t, "", "backfill", "run", "--profile", p.Name, "--source", older, "--case-books", "--place-at-stated-time")
	require.Error(t, err, out)
	assert.Contains(t, out+err.Error(), "only move forward")
}

// A pass repeated on an already imported case after its Close is a no-op, not
// a refusal; one that would append (a gap) is refused rather than written live.
func TestPlacedBackfillAfterTheDaysClose(t *testing.T) {
	p, a := placedCaseA(t)
	_, err := closeCaseDay(t, p, caseA, "2026-09-27")
	require.NoError(t, err)
	size := len(caseRecords(t, p, a.LogID))
	out, err := invoke(t, "", "backfill", "run", "--profile", p.Name, "--source", twoTickets(t), "--case-books", "--place-at-stated-time")
	require.NoError(t, err, out)
	assert.Len(t, caseRecords(t, p, a.LogID), size, "the same file again writes nothing")

	gap := writeSource(t,
		caseLine(caseA, "mia_li_3668"),
		caseRow(caseA, "call-a7", 5, "2026-09-27T17:00:00Z", false),
		caseHorizon(5, "2026-09-27T17:00:00Z"),
	)
	out, err = invoke(t, "", "backfill", "run", "--profile", p.Name, "--source", gap, "--case-books", "--place-at-stated-time")
	require.Error(t, err, out)
	assert.Len(t, caseRecords(t, p, a.LogID), size)
}

// A case book begun live (before placement existed) keeps taking its records
// at the book's clock, unmarked, and does not block the rest of the pass.
func TestALiveRootedCaseBookKeepsItsClock(t *testing.T) {
	p := backfillProfile(t)
	backfillPinClock(t, "2026-09-30T19:05:00Z")
	logID, err := caseLogID(p, caseA)
	require.NoError(t, err)
	// Seed a live root the way a build without placement wrote it.
	opened, err := openBook(t.Context(), caseProfile(p, passLogID(p)), true)
	require.NoError(t, err)
	book, err := opened.caseBook(t.Context(), logID)
	require.NoError(t, err)
	require.NoError(t, placeCase(t.Context(), book, caseA, backfillSourceRecord{Person: "mia_li_3668"}, time.Time{}))
	require.NoError(t, opened.release())

	result, err := runPlacedBackfillCmd(t, p, twoTickets(t))
	require.NoError(t, err)
	records := caseRecords(t, p, logID)
	require.Greater(t, len(records), 1)
	for _, r := range records {
		assert.Nil(t, r.Header.Placement, "%s: unmarked, at the clock", r.Header.RecordType)
	}
	// Case B, begun in the same pass, is placed.
	for _, r := range caseRecords(t, p, caseOf(t, result, caseB).LogID) {
		assert.NotNil(t, r.Header.Placement)
	}
}

// Placement is explicit opt-in: without --place-at-stated-time a case-books
// pass commits everything at the book's clock, unmarked, as before #1325; the
// flag needs --case-books.
func TestPlacementNeedsTheFlag(t *testing.T) {
	p := backfillProfile(t)
	backfillPinClock(t, "2026-09-30T19:05:00Z")
	result, err := runCaseBackfillCmd(t, p, twoTickets(t))
	require.NoError(t, err)
	a := caseOf(t, result, caseA)
	records := caseRecords(t, p, a.LogID)
	require.Greater(t, len(records), 1)
	for _, r := range records {
		assert.Nil(t, r.Header.Placement, "%s: no flag, no placement", r.Header.RecordType)
		at, err := time.Parse(time.RFC3339Nano, r.Header.CommittedAt)
		require.NoError(t, err)
		assert.WithinDuration(t, time.Now(), at, time.Hour, "committed at the clock")
	}
	// Nothing for --backfilled to place after, either.
	out, err := invoke(t, "", "case", "publish", "--profile", p.Name, "--case", caseA, "--request", caseConversationRequest(t, a.ImportBatch, a.ImportedAt), "--backfilled")
	require.Error(t, err, out)

	out, err = invoke(t, "", "backfill", "run", "--profile", p.Name, "--source", backfillFixture, "--place-at-stated-time")
	require.Error(t, err, out)
	assert.Contains(t, out+err.Error(), "--place-at-stated-time needs --case-books")
}
