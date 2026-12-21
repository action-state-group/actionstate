package book

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/evidencebook/report/go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func runRecordAppend(t *testing.T, profile string, args ...string) (recordAppendResult, error) {
	t.Helper()
	out, err := invoke(t, "", append([]string{"record", "append", "--profile", profile}, args...)...)
	var result recordAppendResult
	if err == nil {
		require.NoError(t, json.Unmarshal([]byte(out), &result))
	}
	return result, err
}

func TestRecordAppendSealsADailyRunAndACaseRow(t *testing.T) {
	b := newResultBook(t)
	b.set(time.Date(2026, 9, 26, 12, 0, 0, 0, time.UTC))

	run, err := runRecordAppend(t, b.profile.Name, "daily-run", "--at", "2026-09-24T02:00:00Z", "--judgment", "not_met", "--pack", "p1")
	require.NoError(t, err)
	assert.Equal(t, "daily_run", run.RecordType)
	assert.False(t, run.AlreadyRecorded)
	row, err := runRecordAppend(t, b.profile.Name, "case", "--at", "2026-09-24T05:30:00-05:00", "--requirement", "art-9", "--verdict", "out_of_scope", "--case-id", "s-1", "--pack", "p1")
	require.NoError(t, err)
	assert.Equal(t, "2026-09-24T10:30:00Z", row.EventTimeClaim, "the claim is the case's own time, in UTC")

	withBook(t, b.profile, func(book *evidencebook.Book) {
		record, err := book.Get(t.Context(), run.RecordID)
		require.NoError(t, err)
		assert.Equal(t, "daily_run", record.Header.RecordType)
		assert.Equal(t, evidencebook.ProducerClaim, record.Header.EpistemicType)
		assert.Equal(t, "2026-09-24T02:00:00Z", record.Header.EventTimeClaim)
		assert.JSONEq(t, `{"judgment":"not_met","pack":"p1"}`, string(record.Header.Statement))
		assert.NotEqual(t, record.Header.EventTimeClaim, record.Header.CommittedAt, "the row is dated by event_time_claim, never committed_at")
		covered, err := book.CheckpointCovers(t.Context(), record.Seq)
		require.NoError(t, err)
		assert.True(t, covered)
		record, err = book.Get(t.Context(), row.RecordID)
		require.NoError(t, err)
		assert.Equal(t, "case", record.Header.RecordType)
		assert.JSONEq(t, `{"verdict":"out_of_scope","requirement":"art-9","case":"s-1","pack":"p1"}`, string(record.Header.Statement))
	})

	// The same content again adds nothing; another session, scope, time or
	// verdict is another row.
	again, err := runRecordAppend(t, b.profile.Name, "daily-run", "--at", "2026-09-24T02:00:00Z", "--judgment", "not_met", "--pack", "p1")
	require.NoError(t, err)
	assert.True(t, again.AlreadyRecorded)
	assert.Equal(t, run.RecordID, again.RecordID)
	for _, other := range [][]string{
		{"daily-run", "--at", "2026-09-24T02:00:00Z", "--judgment", "not_met", "--pack", "pack-b"},
		{"daily-run", "--at", "2026-09-24T03:00:00Z", "--judgment", "not_met", "--pack", "p1"},
		{"daily-run", "--at", "2026-09-24T02:00:00Z", "--pack", "p1"},
	} {
		next, err := runRecordAppend(t, b.profile.Name, other...)
		require.NoError(t, err)
		assert.False(t, next.AlreadyRecorded, "%v", other)
	}
	sameCase, err := runRecordAppend(t, b.profile.Name, "case", "--at", "2026-09-24T10:30:00Z", "--requirement", "art-9", "--verdict", "out_of_scope", "--case-id", "s-1", "--pack", "p1")
	require.NoError(t, err)
	assert.True(t, sameCase.AlreadyRecorded, "the same instant written in another zone is the same row")
	assert.Equal(t, row.RecordID, sameCase.RecordID)
	second, err := runRecordAppend(t, b.profile.Name, "case", "--at", "2026-09-24T10:30:00Z", "--requirement", "art-9", "--verdict", "out_of_scope", "--case-id", "s-2", "--pack", "p1")
	require.NoError(t, err)
	assert.False(t, second.AlreadyRecorded)
}

func TestRecordAppendRefusals(t *testing.T) {
	b := newResultBook(t)
	b.set(time.Date(2026, 9, 26, 12, 0, 0, 0, time.UTC))
	for name, args := range map[string][]string{
		"no --at":              {"daily-run", "--pack", "p1"},
		"not RFC 3339":         {"daily-run", "--at", "2026-09-24", "--pack", "p1"},
		"later than now":       {"daily-run", "--at", "2026-09-26T12:00:01Z", "--judgment", "met", "--pack", "p1"},
		"case without verdict": {"case", "--at", "2026-09-24T02:00:00Z", "--requirement", "art-9", "--pack", "p1"},
		"blank verdict":        {"case", "--at", "2026-09-24T02:00:00Z", "--requirement", "art-9", "--verdict", "  ", "--pack", "p1"},
		"another record type":  {"rating", "--at", "2026-09-24T02:00:00Z", "--pack", "p1"},
	} {
		_, err := runRecordAppend(t, b.profile.Name, args...)
		require.Error(t, err, name)
	}
	_, err := runRecordAppend(t, b.profile.Name, "daily-run", "--at", "2026-09-26T12:00:01Z", "--pack", "p1")
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, err.Error(), "later than now")
	withBook(t, b.profile, func(book *evidencebook.Book) {
		for _, recordType := range []string{"daily_run", "case"} {
			records, err := book.Query(t.Context(), evidencebook.Filter{RecordType: recordType})
			require.NoError(t, err)
			assert.Empty(t, records, "a refused append writes nothing")
		}
	})
}

// A daily_run or case row without statement.pack would make every
// pack-filtered plan over its day refuse (evidencebook#1284), so --pack is
// required: missing, empty and blank are refused and seal nothing.
func TestRecordAppendRequiresPack(t *testing.T) {
	b := newResultBook(t)
	b.set(time.Date(2026, 9, 26, 12, 0, 0, 0, time.UTC))
	kinds := map[string][]string{
		"daily-run": {"daily-run", "--at", "2026-09-24T02:00:00Z", "--judgment", "met"},
		"case":      {"case", "--at", "2026-09-24T02:00:00Z", "--verdict", "met", "--case-id", "s-1"},
	}
	for kind, args := range kinds {
		for name, pack := range map[string][]string{"no --pack": nil, "empty": {"--pack="}, "blank": {"--pack", "  "}} {
			_, err := runRecordAppend(t, b.profile.Name, append(append([]string{}, args...), pack...)...)
			require.ErrorIs(t, err, cli.ErrInput, "%s %s", kind, name)
			assert.Contains(t, err.Error(), "--pack is required: the pack the row belongs to; a pack-filtered dataset plan refuses a row without statement.pack", "%s %s", kind, name)
		}
	}
	withBook(t, b.profile, func(book *evidencebook.Book) {
		for _, recordType := range []string{"daily_run", "case"} {
			records, err := book.Query(t.Context(), evidencebook.Filter{RecordType: recordType})
			require.NoError(t, err)
			assert.Empty(t, records, "a refused append seals nothing")
		}
	})

	// With --pack each kind seals as before, and a repeat with the same
	// pack returns the row already sealed.
	for kind := range kinds {
		help, err := invoke(t, "", "record", "append", kind, "--help")
		require.NoError(t, err)
		assert.Regexp(t, `--pack string\s+The pack the \w+ belongs to \(required\)`, help, "%s --help says --pack is required", kind)
	}

	// The pack is sealed as given: blank is only what is refused, so a row
	// sealed with surrounding spaces before --pack was required still
	// repeats to itself.
	for kind, args := range kinds {
		for _, pack := range []string{"p1", " p1 "} {
			withPack := append(append([]string{}, args...), "--pack", pack)
			first, err := runRecordAppend(t, b.profile.Name, withPack...)
			require.NoError(t, err, kind)
			assert.False(t, first.AlreadyRecorded, "%s %q", kind, pack)
			again, err := runRecordAppend(t, b.profile.Name, withPack...)
			require.NoError(t, err, kind)
			assert.True(t, again.AlreadyRecorded, "%s %q", kind, pack)
			assert.Equal(t, first.RecordID, again.RecordID, "%s %q", kind, pack)
			withBook(t, b.profile, func(book *evidencebook.Book) {
				record, err := book.Get(t.Context(), first.RecordID)
				require.NoError(t, err)
				var statement map[string]any
				require.NoError(t, json.Unmarshal(record.Header.Statement, &statement))
				assert.Equal(t, pack, statement["pack"], "%s %q", kind, pack)
			})
		}
	}
}

// The charts are views over the rows `record append` writes (the lane,
// count and column ids are a pack's, not the viewer's): a calendar whose
// activity lane counts the case rows of a day and whose judgment lane counts
// the day's runs by what they judged, and a by-period table of the cases
// not met by requirement.
const (
	chartHead      = `{"$schema":"https://vega.github.io/schema/vega-lite/v5.json","data":{"name":"dataset"},"description":"rows by day",`
	byRequirement  = `"encoding":{"x":{"field":"event_time_claim","type":"temporal","timeUnit":"utcyearmonthdate"},"y":{"field":"statement.requirement","type":"nominal"},"color":{"aggregate":"count","type":"quantitative"}}}`
	calendarCharts = `{"view":"calendar","lanes":[
 {"id":"activity","chart":` + chartHead + `"mark":"bar","transform":[{"filter":{"field":"record_type","equal":"case"}}],
  "encoding":{"x":{"field":"event_time_claim","type":"temporal","timeUnit":"utcyearmonthdate"},"y":{"aggregate":"count","type":"quantitative"}}}},
 {"id":"judgment","chart":` + chartHead + `"mark":"rect","transform":[{"filter":{"field":"record_type","equal":"daily_run"}}],
  "encoding":{"x":{"field":"event_time_claim","type":"temporal","timeUnit":"utcyearmonthdate"},"y":{"field":"statement.judgment","type":"nominal"},"color":{"aggregate":"count","type":"quantitative"}}}}]}`
	byPeriodCharts = `{"view":"by-period","count":{"id":"not_met","chart":` + chartHead + `"mark":"rect","transform":[{"filter":{"field":"record_type","equal":"case"}},{"filter":{"field":"statement.verdict","equal":"not_met"}}],` + byRequirement + `},
 "columns":[]}`
)

// reportPlan is a dataset plan over the daily_run and case rows of the
// book, dated by event_time_claim, in the window from to.
func reportPlan(bookID string, through uint64, from, to string) map[string]any {
	plan := testPlan(bookID, through, map[string]any{"field": "statement.pack", "equal": "p1"})
	nodes := plan["nodes"].([]any)
	nodes[0].(map[string]any)["params"].(map[string]any)["record_types"] = []any{"daily_run", "case"}
	nodes[1].(map[string]any)["params"] = map[string]any{"field": "event_time_claim", "from": from, "to": to}
	return plan
}

// A book of rows written by `record append`, planned over a week and over
// the month so far, gives a bundle whose report fills and accepts the
// calendar, through report.Build (the code that checks every chart against
// the sealed dataset), with the counts of the rows and "not run" on the days
// no run was recorded.
func TestRecordedRowsFillAReportCalendarForAWeekAndAnOpenMonth(t *testing.T) {
	b := newResultBook(t)
	b.set(time.Date(2026, 9, 26, 12, 0, 0, 0, time.UTC))
	// A run on every day of the month so far but the 10th, and two cases
	// on the 7th and the 14th, one of them out of scope.
	for day := 1; day <= 15; day++ {
		if day == 10 {
			continue
		}
		_, err := runRecordAppend(t, b.profile.Name, "daily-run", "--at", fmt.Sprintf("2026-09-%02dT02:00:00Z", day), "--judgment", "met", "--pack", "p1")
		require.NoError(t, err)
	}
	for _, c := range []struct{ at, verdict, session string }{
		{"2026-09-07T09:00:00Z", "not_met", "s-1"}, {"2026-09-07T10:00:00Z", "not_met", "s-2"}, {"2026-09-14T09:00:00Z", "out_of_scope", "s-3"},
	} {
		_, err := runRecordAppend(t, b.profile.Name, "case", "--at", c.at, "--requirement", "art-9", "--verdict", c.verdict, "--requirement", "art-9", "--case-id", c.session, "--pack", "p1")
		require.NoError(t, err)
	}
	// A run of another pack on the day nothing of p1 ran: the plan's filter
	// leaves it out, so that day stays "not run".
	_, err := runRecordAppend(t, b.profile.Name, "daily-run", "--at", "2026-09-10T02:00:00Z", "--judgment", "met", "--pack", "p2")
	require.NoError(t, err)
	bookID, last := bookIdentity(t, b)

	for _, window := range []struct {
		name, from, to, view, kind string
		rows                       int
	}{{"week", "2026-09-07", "2026-09-13", byPeriodCharts, "by-period", 8}, {"open month", "2026-09-01", "2026-09-30", calendarCharts, "calendar", 17}} {
		t.Run(window.name, func(t *testing.T) {
			plan := writeTestJSON(t, "plan.json", reportPlan(bookID, last, window.from, window.to))
			built, _, err := runResultBuild(t, b.profile, resultDoc(testClaim("claim-1", "met", b.capsules[0])), "--plan", plan)
			require.NoError(t, err)
			require.NotNil(t, built.Rows)
			assert.Equal(t, window.rows, *built.Rows, "the plan selects the pack p1 rows of the window")
			bundle := filepath.Join(t.TempDir(), "bundle.json")
			_, err = invoke(t, "", "disclose", "--profile", b.profile.Name, "--root", built.RecordID, "--payloads", "selected", "--out", bundle)
			require.NoError(t, err)
			raw, err := os.ReadFile(bundle)
			require.NoError(t, err)
			page, err := report.Build(raw, report.View{Card: "outcome", Charts: []json.RawMessage{json.RawMessage(window.view)}})
			require.NoError(t, err)
			assert.NotNil(t, page)

			// The same through the CLI: the page is written, draws the
			// view over the sealed dataset, and says "not run" for a day
			// of no p1 run.
			charts := writeTestJSON(t, "charts.json", []json.RawMessage{json.RawMessage(window.view)})
			_, out, err := runReportBuild(t, bundle, "--card", "outcome", "--charts", charts)
			require.NoError(t, err)
			html, err := os.ReadFile(out)
			require.NoError(t, err)
			assert.Contains(t, string(html), `"view":"`+window.kind+`"`)
			if window.kind == "calendar" {
				assert.Contains(t, string(html), `"not_run":true,"x":"2026-09-10"`, "the day only another pack ran stays not run")
			}
			_, _, err = runReportBuild(t, bundle, "--card", "outcome", "--charts", charts, "--permalink")
			require.ErrorIs(t, err, cli.ErrInput)
		})
	}
	_ = strings.TrimSpace
}

func TestRecordAppendRefusesAZeroTime(t *testing.T) {
	b := newResultBook(t)
	b.set(time.Date(2026, 9, 26, 12, 0, 0, 0, time.UTC))
	_, err := runRecordAppend(t, b.profile.Name, "daily-run", "--at", "0001-01-01T00:00:00Z", "--pack", "p1")
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, err.Error(), "zero time")
	withBook(t, b.profile, func(book *evidencebook.Book) {
		records, err := book.Query(t.Context(), evidencebook.Filter{RecordType: "daily_run"})
		require.NoError(t, err)
		assert.Empty(t, records)
	})

}

// A Result sealed before its row records were cited has the same statement
// as the one a rebuild would seal; it is not reused, or its bundle would
// still withhold the rows.
func TestResultBuildDoesNotReuseAResultThatCitesLess(t *testing.T) {
	b := newResultBook(t)
	b.set(time.Date(2026, 9, 26, 12, 0, 0, 0, time.UTC))
	_, err := runRecordAppend(t, b.profile.Name, "daily-run", "--at", "2026-09-24T02:00:00Z", "--judgment", "met", "--pack", "p1")
	require.NoError(t, err)
	bookID, last := bookIdentity(t, b)
	plan := writeTestJSON(t, "plan.json", reportPlan(bookID, last, "2026-09-24", "2026-09-24"))
	doc := resultDoc(testClaim("claim-1", "met", b.capsules[0]))
	first, _, err := runResultBuild(t, b.profile, doc, "--plan", plan)
	require.NoError(t, err)
	again, _, err := runResultBuild(t, b.profile, doc, "--plan", plan)
	require.NoError(t, err)
	assert.True(t, again.AlreadyBuilt)
	assert.Equal(t, first.RecordID, again.RecordID)

	withBook(t, b.profile, func(book *evidencebook.Book) {
		held, ok, err := priorResult(t.Context(), book, first.StatementDigest, []evidencebook.Link{{Type: evidencebook.Cites, Target: "an-uncited-record"}})
		require.NoError(t, err)
		assert.False(t, ok, "a held Result that does not cite what the rebuild would is not reused")
		assert.Empty(t, held.RecordID)
	})
}

// A repeat after the store rolls to the next window finds the row in the
// window that holds it and adds nothing.
func TestRecordAppendRepeatAfterAWindowRollAddsNothing(t *testing.T) {
	b := newResultBook(t)
	b.set(time.Date(2026, 9, 26, 12, 0, 0, 0, time.UTC))
	first, err := runRecordAppend(t, b.profile.Name, "daily-run", "--at", "2026-09-24T02:00:00Z", "--judgment", "met", "--pack", "p1")
	require.NoError(t, err)
	b.set(time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC))
	again, err := runRecordAppend(t, b.profile.Name, "daily-run", "--at", "2026-09-24T02:00:00Z", "--judgment", "met", "--pack", "p1")
	require.NoError(t, err)
	assert.True(t, again.AlreadyRecorded)
	assert.Equal(t, first.RecordID, again.RecordID)
}

// A repeat after `window convert` finds the row in the JSONL book the store
// was converted from.
func TestRecordAppendRepeatAfterConversionAddsNothing(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	set := bookClock(t, time.Date(2026, 9, 24, 10, 0, 0, 0, time.UTC))
	p, _ := bookProfile(t, "b")
	_, err := invoke(t, "", "book", "window", "init", "--profile", "b", "--period", "none")
	require.NoError(t, err)
	first, err := runRecordAppend(t, "b", "daily-run", "--at", "2026-09-20T02:00:00Z", "--judgment", "met", "--pack", "p1")
	require.NoError(t, err)
	_, err = invoke(t, "", "book", "window", "convert", "--profile", "b", "--yes")
	require.NoError(t, err)
	set(time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC))
	again, err := runRecordAppend(t, "b", "daily-run", "--at", "2026-09-20T02:00:00Z", "--judgment", "met", "--pack", "p1")
	require.NoError(t, err)
	assert.True(t, again.AlreadyRecorded)
	assert.Equal(t, first.RecordID, again.RecordID)
	_ = p
}
