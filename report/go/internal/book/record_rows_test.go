package book

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func runRows(t *testing.T, profile, input string, args ...string) ([]recordAppendResult, string, error) {
	t.Helper()
	out, err := invoke(t, input, append([]string{"record", "append", "rows", "--profile", profile}, args...)...)
	var result recordRowsResult
	if err == nil {
		require.NoError(t, json.Unmarshal([]byte(out), &result))
	}
	return result.Rows, out, err
}

func countRecords(t *testing.T, p cli.Profile, recordType string) int {
	t.Helper()
	n := 0
	withBook(t, p, func(book *evidencebook.Book) {
		records, err := book.Query(t.Context(), evidencebook.Filter{RecordType: recordType})
		require.NoError(t, err)
		n = len(records)
	})
	return n
}

func TestRecordAppendRowsSealsEveryTypeInOrderAndRepeatsAddNothing(t *testing.T) {
	b := newRegradeBook(t, "met")
	b.set(time.Date(2026, 9, 26, 12, 0, 0, 0, time.UTC))
	rating := b.rate(t, "r-1", "not_met", "2026-09-24T15:00:00Z")
	input := strings.Join([]string{
		`{"type":"daily-run","at":"2026-09-24T02:00:00Z","judgment":"not_met","pack":"p1"}`,
		`{"type":"case","at":"2026-09-24T05:30:00-05:00","requirement":"art-9","verdict":"out_of_scope","case_id":"s-1","pack":"p1"}`,
		`{"type":"adjudication","at":"2026-09-24T15:00:00Z","report_digest":"` + b.report + `","rating_capsule_id":"` + rating + `","pack":"p1"}`,
		"",
	}, "\r\n")
	rows, _, err := runRows(t, b.profile.Name, input)
	require.NoError(t, err)
	require.Len(t, rows, 3)
	assert.Equal(t, []string{"daily_run", "case", "adjudication"}, []string{rows[0].RecordType, rows[1].RecordType, rows[2].RecordType})
	assert.Equal(t, "2026-09-24T10:30:00Z", rows[1].EventTimeClaim)
	assert.Less(t, rows[0].Seq, rows[1].Seq)
	assert.Less(t, rows[1].Seq, rows[2].Seq)
	for _, r := range rows {
		assert.False(t, r.AlreadyRecorded)
		assert.NotEmpty(t, r.Book)
	}
	withBook(t, b.profile, func(book *evidencebook.Book) {
		covered, err := book.CheckpointCovers(t.Context(), rows[2].Seq)
		require.NoError(t, err)
		assert.True(t, covered)
		record, err := book.Get(t.Context(), rows[2].RecordID)
		require.NoError(t, err)
		assert.JSONEq(t, `{"report_digest":"`+b.report+`","rating_capsule_id":"`+rating+`","pack":"p1","agreement":"differs"}`, string(record.Header.Statement))
	})

	// The same input again adds nothing and returns the same receipts.
	again, _, err := runRows(t, b.profile.Name, input)
	require.NoError(t, err)
	require.Len(t, again, 3)
	for i, r := range again {
		assert.True(t, r.AlreadyRecorded)
		assert.Equal(t, rows[i].RecordID, r.RecordID)
	}
	assert.Equal(t, 1, countRecords(t, b.profile, "daily_run"))
	assert.Equal(t, 1, countRecords(t, b.profile, "case"))
	assert.Equal(t, 1, countRecords(t, b.profile, "adjudication"))
}

func TestRecordAppendRowsReadsAFileAndMatchesTheSingleRowVerb(t *testing.T) {
	b := newResultBook(t)
	b.set(time.Date(2026, 9, 26, 12, 0, 0, 0, time.UTC))
	single, err := runRecordAppend(t, b.profile.Name, "daily-run", "--at", "2026-09-24T02:00:00Z", "--judgment", "met", "--pack", "p1")
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "rows.jsonl")
	require.NoError(t, os.WriteFile(path, []byte(`{"pack":"p1","judgment":"met","at":"2026-09-24T02:00:00Z","type":"daily-run"}`+"\n\n"+`{"type":"daily-run","at":"2026-09-25T02:00:00Z","pack":"p1"}`+"\n"), 0o600))
	rows, _, err := runRows(t, b.profile.Name, "", "--file", path)
	require.NoError(t, err)
	require.Len(t, rows, 2)
	assert.True(t, rows[0].AlreadyRecorded, "member order does not make another row")
	assert.Equal(t, single.RecordID, rows[0].RecordID)
	assert.False(t, rows[1].AlreadyRecorded)
	withBook(t, b.profile, func(book *evidencebook.Book) {
		covered, err := book.CheckpointCovers(t.Context(), rows[1].Seq)
		require.NoError(t, err)
		assert.True(t, covered, "the run that finishes the batch checkpoints it")
	})
}

// A run that died after writing a prefix is finished by running it again:
// the held rows come back as such and the rest are appended.
func TestRecordAppendRowsRerunAfterAPartialWriteFinishesTheBatch(t *testing.T) {
	b := newResultBook(t)
	b.set(time.Date(2026, 9, 26, 12, 0, 0, 0, time.UTC))
	first, err := runRecordAppend(t, b.profile.Name, "daily-run", "--at", "2026-09-20T02:00:00Z", "--pack", "p1")
	require.NoError(t, err)
	input := `{"type":"daily-run","at":"2026-09-20T02:00:00Z","pack":"p1"}` + "\n" +
		`{"type":"daily-run","at":"2026-09-21T02:00:00Z","pack":"p1"}` + "\n" +
		`{"type":"daily-run","at":"2026-09-22T02:00:00Z","pack":"p1"}` + "\n"
	rows, _, err := runRows(t, b.profile.Name, input)
	require.NoError(t, err)
	require.Len(t, rows, 3)
	assert.True(t, rows[0].AlreadyRecorded)
	assert.Equal(t, first.RecordID, rows[0].RecordID)
	assert.False(t, rows[1].AlreadyRecorded)
	assert.False(t, rows[2].AlreadyRecorded)
	assert.Equal(t, 3, countRecords(t, b.profile, "daily_run"))
}

func TestRecordAppendRowsRefusesTheWholeBatchBeforeWritingAnything(t *testing.T) {
	b := newRegradeBook(t, "met")
	b.set(time.Date(2026, 9, 26, 12, 0, 0, 0, time.UTC))
	rating := b.rate(t, "r-1", "met", "2026-09-24T15:00:00Z")
	good := `{"type":"daily-run","at":"2026-09-24T02:00:00Z","pack":"p1"}`
	// A row the single-row verb refuses at its flags, an unknown member, a
	// member of another type, a future time, and an adjudication whose capsules
	// refuse it (the rated_at differs): each names its line and writes nothing.
	for name, c := range map[string]struct{ bad, want string }{
		"missing pack":    {`{"type":"daily-run","at":"2026-09-24T02:00:00Z"}`, "line 2: --pack is required"},
		"unknown member":  {`{"type":"daily-run","at":"2026-09-24T02:00:00Z","pack":"p1","extra":"x"}`, "line 2:"},
		"foreign member":  {`{"type":"daily-run","at":"2026-09-24T02:00:00Z","pack":"p1","verdict":"met"}`, `line 2: "verdict" is not a member of a daily-run row`},
		"unknown type":    {`{"type":"close","at":"2026-09-24T02:00:00Z","pack":"p1"}`, "line 2: type"},
		"future time":     {`{"type":"daily-run","at":"2027-01-01T00:00:00Z","pack":"p1"}`, "line 2:"},
		"no time":         {`{"type":"daily-run","pack":"p1"}`, `line 2: "at" is required`},
		"empty foreign":   {`{"type":"daily-run","at":"2026-09-24T02:00:00Z","pack":"p1","verdict":""}`, `line 2: "verdict" is not a member of a daily-run row`},
		"null member":     {`{"type":"daily-run","at":"2026-09-24T02:00:00Z","pack":"p1","judgment":null}`, `line 2: member "judgment" is not a string`},
		"not json":        {`daily-run`, "line 2:"},
		"adjudication at": {`{"type":"adjudication","at":"2026-09-24T16:00:00Z","report_digest":"` + b.report + `","rating_capsule_id":"` + rating + `","pack":"p1"}`, "line 2:"},
	} {
		t.Run(name, func(t *testing.T) {
			_, out, err := runRows(t, b.profile.Name, good+"\n"+c.bad+"\n")
			require.Error(t, err, out)
			assert.Contains(t, err.Error(), c.want)
			assert.Contains(t, err.Error(), "nothing was written")
			assert.Zero(t, countRecords(t, b.profile, "daily_run"), "the valid first row is not written")
		})
	}
	_, _, err := runRows(t, b.profile.Name, "\n \n")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no rows")
}

func TestRecordAppendRowsAdjudicationRepeatReadsNoCapsule(t *testing.T) {
	b := newRegradeBook(t, "met")
	b.set(time.Date(2026, 9, 26, 12, 0, 0, 0, time.UTC))
	rating := b.rate(t, "r-1", "met", "2026-09-24T15:00:00Z")
	input := `{"type":"adjudication","at":"2026-09-24T15:00:00Z","report_digest":"` + b.report + `","rating_capsule_id":"` + rating + `","pack":"p1"}` + "\n"
	first, _, err := runRows(t, b.profile.Name, input)
	require.NoError(t, err)
	// A rating that names capsules this profile no longer holds is refused when new,
	// and a row already sealed still comes back first.
	gone := strings.Repeat("a", 64)
	mixed := input + `{"type":"adjudication","at":"2026-09-24T15:00:00Z","report_digest":"` + b.report + `","rating_capsule_id":"` + gone + `","pack":"p1"}` + "\n"
	_, _, err = runRows(t, b.profile.Name, mixed)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "line 2:")
	assert.Equal(t, 1, countRecords(t, b.profile, "adjudication"))
	// Once both bodies are withheld a new row could not be checked, but the
	// row already sealed is still found by what the line states.
	ratingRecord, reportRecord := recordOfCapsule(t, b.profile, rating), recordOfCapsule(t, b.profile, b.report)
	withBook(t, b.profile, func(book *evidencebook.Book) {
		for _, id := range []string{ratingRecord, reportRecord} {
			_, err := book.SetRetention(t.Context(), id, evidencebook.Withheld, "requester")
			require.NoError(t, err)
		}
	})
	again, _, err := runRows(t, b.profile.Name, input)
	require.NoError(t, err)
	assert.True(t, again[0].AlreadyRecorded)
	assert.Equal(t, first[0].RecordID, again[0].RecordID)
}

func TestRecordAppendRowsDuplicateInOneBatchReusesTheFirstReceipt(t *testing.T) {
	b := newResultBook(t)
	b.set(time.Date(2026, 9, 26, 12, 0, 0, 0, time.UTC))
	input := `{"type":"case","at":"2026-09-24T10:30:00Z","verdict":"met","case_id":"s-1","pack":"p1"}` + "\n" +
		`{"pack":"p1","case_id":"s-1","verdict":"met","type":"case","at":"2026-09-24T05:30:00-05:00"}` + "\n"
	rows, _, err := runRows(t, b.profile.Name, input)
	require.NoError(t, err)
	require.Len(t, rows, 2)
	assert.False(t, rows[0].AlreadyRecorded)
	assert.True(t, rows[1].AlreadyRecorded)
	assert.Equal(t, rows[0].RecordID, rows[1].RecordID)
	assert.Equal(t, 1, countRecords(t, b.profile, "case"))
}

// A run that wrote its rows but died before the checkpoint is repaired by a
// rerun in which every row is already recorded.
func TestRecordAppendRowsRerunOfAHeldBatchRepairsAMissingCheckpoint(t *testing.T) {
	b := newResultBook(t)
	b.set(time.Date(2026, 9, 26, 12, 0, 0, 0, time.UTC))
	var seq uint64
	withBook(t, b.profile, func(book *evidencebook.Book) {
		record, err := book.Append(t.Context(), evidencebook.Entry{RecordType: "daily_run", EpistemicType: evidencebook.ProducerClaim, EventTimeClaim: time.Date(2026, 9, 24, 2, 0, 0, 0, time.UTC), Statement: json.RawMessage(`{"pack":"p1"}`)})
		require.NoError(t, err)
		seq = record.Seq
		covered, err := book.CheckpointCovers(t.Context(), seq)
		require.NoError(t, err)
		require.False(t, covered, "the fixture leaves its tail unchecked")
	})
	rows, _, err := runRows(t, b.profile.Name, `{"type":"daily-run","at":"2026-09-24T02:00:00Z","pack":"p1"}`+"\n")
	require.NoError(t, err)
	assert.True(t, rows[0].AlreadyRecorded)
	assert.Equal(t, seq, rows[0].Seq)
	assert.Equal(t, 1, countRecords(t, b.profile, "daily_run"))
	withBook(t, b.profile, func(book *evidencebook.Book) {
		covered, err := book.CheckpointCovers(t.Context(), seq)
		require.NoError(t, err)
		assert.True(t, covered)
	})
}

func TestRecordAppendRowsRefusesOverLimitInputCountingCRLF(t *testing.T) {
	b := newResultBook(t)
	b.set(time.Date(2026, 9, 26, 12, 0, 0, 0, time.UTC))
	row := `{"type":"daily-run","at":"2026-09-24T02:00:00Z","pack":"p1"}`
	// A valid row then blank CRLF lines past the 12 MiB limit: the limit is on
	// the bytes read, so the valid prefix is not taken for the whole input.
	big := row + "\r\n" + strings.Repeat("\r\n", 12<<20)
	_, _, err := runRows(t, b.profile.Name, big)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "size limit")
	path := filepath.Join(t.TempDir(), "big.jsonl")
	require.NoError(t, os.WriteFile(path, []byte(big), 0o600))
	_, _, err = runRows(t, b.profile.Name, "", "--file", path)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "size limit")
	assert.Zero(t, countRecords(t, b.profile, "daily_run"))
}

func TestRecordAppendRowsRefusesAReadOnlyOrMissingFile(t *testing.T) {
	b := newResultBook(t)
	_, _, err := runRows(t, b.profile.Name, "", "--file", filepath.Join(t.TempDir(), "absent.jsonl"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--file could not be opened")
}

// A window that ends under a long batch refuses the next append as not
// committed; the batch opens the current window's book and tries that row
// again.
func TestAppendWithRollOpensTheCurrentWindowAfterItEnds(t *testing.T) {
	b := newResultBook(t)
	b.set(time.Date(2026, 9, 26, 12, 0, 0, 0, time.UTC))
	opened, err := openBook(t.Context(), b.profile, false)
	require.NoError(t, err)
	defer func() { require.NoError(t, opened.release()) }()
	require.NotNil(t, opened.shelf, "the fixture is a windowed store")
	entry := func(day int) evidencebook.Entry {
		return evidencebook.Entry{RecordType: "daily_run", EpistemicType: evidencebook.ProducerClaim, EventTimeClaim: time.Date(2026, 9, day, 2, 0, 0, 0, time.UTC), Statement: json.RawMessage(`{"pack":"p1"}`)}
	}
	first, err := appendWithRoll(t.Context(), &opened, entry(20))
	require.NoError(t, err)
	b.set(time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC))
	_, err = opened.book.Append(t.Context(), entry(21))
	require.ErrorIs(t, err, evidencebook.ErrWindowClosed, "the stale book refuses, which is what the retry is for")
	second, err := appendWithRoll(t.Context(), &opened, entry(21))
	require.NoError(t, err)
	assert.NotEqual(t, first.Header.BookID, second.Header.BookID, "the second row is in the next window's book")
}

// A row whose append fails after others were sealed leaves a non-zero exit
// and a result that lists what was written and the line that failed.
func TestRecordAppendRowsMidBatchFailureListsWhatWasWritten(t *testing.T) {
	input := `{"type":"daily-run","at":"2026-09-24T02:00:00Z","pack":"p1"}` + "\n" +
		`{"type":"daily-run","at":"2026-09-25T02:00:00Z","pack":"p1"}` + "\n" +
		`{"type":"daily-run","at":"2026-09-26T02:00:00Z","pack":"p1"}` + "\n"
	run := func(t *testing.T, b resultBook, fail func(real func() (evidencebook.Record, error), n int) (evidencebook.Record, error)) (recordRowsFailure, string) {
		calls := 0
		rowAppend = func(ctx context.Context, opened *openedBook, entry evidencebook.Entry) (evidencebook.Record, error) {
			calls++
			return fail(func() (evidencebook.Record, error) { return appendWithRoll(ctx, opened, entry) }, calls)
		}
		t.Cleanup(func() { rowAppend = appendWithRoll })
		out, err := invoke(t, input, "record", "append", "rows", "--profile", b.profile.Name)
		require.Error(t, err)
		var failure recordRowsFailure
		require.NoError(t, json.Unmarshal([]byte(out[strings.Index(out, "{"):strings.LastIndex(out, "}")+1]), &failure), out)
		require.NotNil(t, failure.Failed)
		rowAppend = appendWithRoll
		return failure, out
	}
	covered := func(t *testing.T, b resultBook, seq uint64) (is bool) {
		withBook(t, b.profile, func(book *evidencebook.Book) {
			var err error
			is, err = book.CheckpointCovers(t.Context(), seq)
			require.NoError(t, err)
		})
		return is
	}
	finish := func(t *testing.T, b resultBook, alreadyRecorded int) {
		rows, _, err := runRows(t, b.profile.Name, input)
		require.NoError(t, err)
		require.Len(t, rows, 3)
		held := 0
		for _, r := range rows {
			if r.AlreadyRecorded {
				held++
			}
		}
		assert.Equal(t, alreadyRecorded, held)
		assert.Equal(t, 3, countRecords(t, b.profile, "daily_run"))
		assert.True(t, covered(t, b, rows[2].Seq), "the run that finishes the batch checkpoints it")
	}

	t.Run("the book lost the second row", func(t *testing.T) {
		b := newResultBook(t)
		b.set(time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC))
		failure, _ := run(t, b, func(real func() (evidencebook.Record, error), n int) (evidencebook.Record, error) {
			if n == 2 {
				return evidencebook.Record{}, errors.New("injected: not committed")
			}
			return real()
		})
		require.Len(t, failure.Rows, 1)
		assert.Equal(t, 2, failure.Failed.Line)
		assert.Equal(t, 1, countRecords(t, b.profile, "daily_run"))
		assert.False(t, covered(t, b, failure.Rows[0].Seq), "no checkpoint runs while a row's state is unknown")
		finish(t, b, 1)
	})
	t.Run("the book sealed the second row then failed a later step", func(t *testing.T) {
		b := newResultBook(t)
		b.set(time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC))
		failure, _ := run(t, b, func(real func() (evidencebook.Record, error), n int) (evidencebook.Record, error) {
			record, err := real()
			if n == 2 {
				return record, errors.New("injected: committed, then failed")
			}
			return record, err
		})
		require.Len(t, failure.Rows, 2, "the sealed row keeps its receipt")
		assert.Equal(t, 2, failure.Failed.Line)
		assert.Equal(t, 2, countRecords(t, b.profile, "daily_run"))
		assert.True(t, covered(t, b, failure.Rows[1].Seq), "what is known sealed is checkpointed")
		finish(t, b, 2)
	})
	t.Run("the first row's state is unknown", func(t *testing.T) {
		b := newResultBook(t)
		b.set(time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC))
		failure, out := run(t, b, func(real func() (evidencebook.Record, error), n int) (evidencebook.Record, error) {
			return evidencebook.Record{}, errors.New("injected: not committed")
		})
		assert.Empty(t, failure.Rows)
		assert.Contains(t, out, `"rows":[]`, "an empty receipt list is an array, not null")
		assert.Equal(t, 1, failure.Failed.Line)
		assert.NotContains(t, out, "nothing was written", "a failed append does not promise that")
		finish(t, b, 0)
	})
}
