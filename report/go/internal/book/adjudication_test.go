package book

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/evidencebook/report/go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// regradeBook is a result book that also publishes one judged report and
// human-rating/v1 ratings of it, as evidencebook-skills' weekly run seals
// them (scripts/human_rating.py): the capsules an adjudication row indexes.
type regradeBook struct {
	resultBook
	report string
}

// clauseReportBody is a judged report's body: the verdict an adjudication
// row compares the rating's label with.
func clauseReportBody(caseID, verdict string) string {
	return fmt.Sprintf(`{"record_type":"clause-report/v1","case_id":%q,"verdict":%q}`, caseID, verdict)
}

// humanRatingBody is a human-rating/v1 record rating report.
func humanRatingBody(id, report, label, ratedAt string) string {
	return fmt.Sprintf(`{"record_version":"human-rating/v1","record_id":%q,"epistemic_type":"human_report","rated_at":%q,"blind":true,"rater_ref":"rater:opaque-1","case":{"type":"clause-report/v1","digest_alg":"SHA-256","digest":%q,"citation_purpose":"rated_case"},"label":%q}`, id, ratedAt, report, label)
}

func newRegradeBook(t *testing.T, verdict string) regradeBook {
	t.Helper()
	b := regradeBook{resultBook: newResultBook(t)}
	b.report = publishCapsuleWith(t, b.profile, b.key, "report-c-1", clauseReportBody("c-1", verdict))
	return b
}

// rate publishes a rating of the book's report.
func (b regradeBook) rate(t *testing.T, id, label, ratedAt string) string {
	t.Helper()
	return publishCapsuleWith(t, b.profile, b.key, "rating-"+id, humanRatingBody("urn:test:rating:"+id, b.report, label, ratedAt))
}

func appendAdjudication(t *testing.T, b regradeBook, at, rating string, extra ...string) (recordAppendResult, error) {
	t.Helper()
	return runRecordAppend(t, b.profile.Name, append([]string{"adjudication", "--at", at, "--report-digest", b.report, "--rating-capsule-id", rating, "--pack", "p1"}, extra...)...)
}

func TestRecordAppendSealsAnAdjudicationRow(t *testing.T) {
	b := newRegradeBook(t, "met")
	concurs := b.rate(t, "r-1", "met", "2026-09-24T15:00:00Z")
	differs := b.rate(t, "r-2", "not_met", "2026-09-24T10:00:00-05:00")
	b.set(time.Date(2026, 9, 26, 12, 0, 0, 0, time.UTC))

	first, err := appendAdjudication(t, b, "2026-09-24T15:00:00Z", concurs)
	require.NoError(t, err)
	assert.Equal(t, "adjudication", first.RecordType)
	assert.False(t, first.AlreadyRecorded)
	// A second rating of the same report at the same instant (written in
	// another zone) and pack is a second row: the rating tells them apart.
	second, err := appendAdjudication(t, b, "2026-09-24T15:00:00Z", differs)
	require.NoError(t, err)
	assert.False(t, second.AlreadyRecorded)
	assert.NotEqual(t, first.RecordID, second.RecordID)

	withBook(t, b.profile, func(book *evidencebook.Book) {
		for _, c := range []struct{ id, at, rating, agreement string }{
			{first.RecordID, "2026-09-24T15:00:00Z", concurs, "concur"},
			{second.RecordID, "2026-09-24T15:00:00Z", differs, "differs"},
		} {
			record, err := book.Get(t.Context(), c.id)
			require.NoError(t, err)
			assert.Equal(t, "adjudication", record.Header.RecordType)
			assert.Equal(t, evidencebook.ProducerClaim, record.Header.EpistemicType)
			assert.Equal(t, c.at, record.Header.EventTimeClaim, "the row is dated by the rating's rated_at, the re-grade day")
			assert.Empty(t, record.Header.Links, "the row cites nothing, so a Result's closure through it reaches no earlier Result")
			assert.JSONEq(t, fmt.Sprintf(`{"report_digest":%q,"rating_capsule_id":%q,"agreement":%q,"pack":"p1"}`, b.report, c.rating, c.agreement), string(record.Header.Statement),
				"no rater, label or verdict is sealed")
			covered, err := book.CheckpointCovers(t.Context(), record.Seq)
			require.NoError(t, err)
			assert.True(t, covered)
		}
	})

	// The same row again adds nothing, also after the store rolls to the
	// next window.
	before := bookSize(t, b.profile)
	again, err := appendAdjudication(t, b, "2026-09-24T15:00:00Z", concurs)
	require.NoError(t, err)
	assert.True(t, again.AlreadyRecorded)
	assert.Equal(t, first.RecordID, again.RecordID)
	assert.Equal(t, before, bookSize(t, b.profile))
	b.set(time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC))
	rolled, err := appendAdjudication(t, b, "2026-09-24T15:00:00Z", concurs)
	require.NoError(t, err)
	assert.True(t, rolled.AlreadyRecorded)
	assert.Equal(t, first.RecordID, rolled.RecordID)
}

func TestRecordAppendAdjudicationRefusals(t *testing.T) {
	b := newRegradeBook(t, "met")
	rating := b.rate(t, "r-1", "met", "2026-09-24T15:00:00Z")
	otherReport := publishCapsuleWith(t, b.profile, b.key, "report-c-2", clauseReportBody("c-2", "met"))
	ofOther := publishCapsuleWith(t, b.profile, b.key, "rating-r-2", humanRatingBody("urn:test:rating:r-2", otherReport, "met", "2026-09-24T15:00:00Z"))
	notARating := publishCapsuleWith(t, b.profile, b.key, "not-a-rating", `{"record_version":"sample-manifest/v1","rated_at":"2026-09-24T15:00:00Z"}`)
	missingReport := publishCapsuleWith(t, b.profile, b.key, "rating-r-6", humanRatingBody("urn:test:rating:r-6", strings.Repeat("ab", 32), "met", "2026-09-24T15:00:00Z"))
	notBlind := publishCapsuleWith(t, b.profile, b.key, "rating-r-7", strings.Replace(humanRatingBody("urn:test:rating:r-7", b.report, "met", "2026-09-24T15:00:00Z"), `"blind":true`, `"blind":false`, 1))
	noRater := publishCapsuleWith(t, b.profile, b.key, "rating-r-8", strings.Replace(humanRatingBody("urn:test:rating:r-8", b.report, "met", "2026-09-24T15:00:00Z"), `"rater_ref":"rater:opaque-1",`, "", 1))
	notRatedCase := publishCapsuleWith(t, b.profile, b.key, "rating-r-9", strings.Replace(humanRatingBody("urn:test:rating:r-9", b.report, "met", "2026-09-24T15:00:00Z"), `"rated_case"`, `"sampling_policy"`, 1))
	otherAlg := publishCapsuleWith(t, b.profile, b.key, "rating-r-10", strings.Replace(humanRatingBody("urn:test:rating:r-10", b.report, "met", "2026-09-24T15:00:00Z"), `"digest_alg":"SHA-256"`, `"digest_alg":"SHA3-256"`, 1))
	notEvaluable := publishCapsuleWith(t, b.profile, b.key, "rating-r-11", humanRatingBody("urn:test:rating:r-11", b.report, "not_evaluable", "2026-09-24T15:00:00Z"))
	openReport := publishCapsuleWith(t, b.profile, b.key, "report-c-4", clauseReportBody("c-4", "not_evaluable"))
	bothOpen := publishCapsuleWith(t, b.profile, b.key, "rating-r-12", humanRatingBody("urn:test:rating:r-12", openReport, "not_evaluable", "2026-09-24T15:00:00Z"))
	unlabelled := publishCapsuleWith(t, b.profile, b.key, "rating-r-3", strings.Replace(humanRatingBody("urn:test:rating:r-3", b.report, "", "2026-09-24T15:00:00Z"), `,"label":""`, "", 1))
	noVerdict := publishCapsuleWith(t, b.profile, b.key, "report-c-3", `{"record_type":"clause-report/v1","case_id":"c-3"}`)
	ofNoVerdict := publishCapsuleWith(t, b.profile, b.key, "rating-r-4", humanRatingBody("urn:test:rating:r-4", noVerdict, "met", "2026-09-24T15:00:00Z"))
	withheld := b.rate(t, "r-5", "met", "2026-09-24T15:00:00Z")
	withBook(t, b.profile, func(book *evidencebook.Book) {
		_, err := book.SetRetention(t.Context(), withheld, evidencebook.Withheld, "requester")
		require.NoError(t, err)
	})
	b.set(time.Date(2026, 9, 26, 12, 0, 0, 0, time.UTC))
	at := "2026-09-24T15:00:00Z"
	absent := strings.Repeat("ab", 32)
	flags := func(report, rating string, extra ...string) []string {
		return append([]string{"adjudication", "--at", at, "--report-digest", report, "--rating-capsule-id", rating, "--pack", "p1"}, extra...)
	}
	without := func(args []string, flag string) []string {
		i := slices.Index(args, flag)
		return append(slices.Clone(args[:i]), args[i+2:]...)
	}
	before := bookSize(t, b.profile)
	for _, c := range []struct {
		name string
		args []string
		says string
	}{
		{"no --report-digest", without(flags(b.report, rating), "--report-digest"), "--report-digest is required"},
		{"short --report-digest", flags(b.report[:63], rating), "--report-digest"},
		{"non-hex --report-digest", flags(strings.Repeat("g", 64), rating), "--report-digest"},
		{"uppercase --report-digest", flags(strings.ToUpper(b.report), rating), "--report-digest"},
		{"no --rating-capsule-id", without(flags(b.report, rating), "--rating-capsule-id"), "--rating-capsule-id is required"},
		{"short --rating-capsule-id", flags(b.report, rating[:63]), "--rating-capsule-id"},
		{"non-hex --rating-capsule-id", flags(b.report, strings.Repeat("z", 64)), "--rating-capsule-id"},
		{"uppercase --rating-capsule-id", flags(b.report, strings.ToUpper(rating)), "--rating-capsule-id"},
		{"no --pack", without(flags(b.report, rating), "--pack"), "--pack is required"},
		{"no --at", without(flags(b.report, rating), "--at"), "--at is required"},
		{"a rating not in the book", flags(b.report, absent), "is not published in this profile"},
		{"a report not in the book", flags(absent, missingReport), "the judged report " + absent + " is not published"},
		{"not a human rating", flags(b.report, notARating), "has record_version sample-manifest/v1"},
		{"a rating of another report", flags(b.report, ofOther), "rates " + otherReport},
		{"another rated_at", append(flags(b.report, rating)[:1], append([]string{"--at", "2026-09-24T15:00:01Z"}, flags(b.report, rating)[3:]...)...), "is not the rating's rated_at"},
		{"a rating with no label", flags(b.report, unlabelled), "states no label"},
		{"a rating that is not blind", flags(b.report, notBlind), "is not blind"},
		{"a rating with no rater_ref", flags(b.report, noRater), "names no rater_ref"},
		{"a rating whose case is not its rated_case", flags(b.report, notRatedCase), "not rated_case"},
		{"a rating citing the report under another algorithm", flags(b.report, otherAlg), "digest_alg SHA3-256"},
		{"a report with no verdict", flags(noVerdict, ofNoVerdict), "states no verdict"},
		{"a withheld rating", flags(b.report, withheld), "retains no body"},
		{"a not_evaluable re-grade of a met report", flags(b.report, notEvaluable), "are not both met or not_met"},
		{"a not_evaluable re-grade of a not_evaluable report", flags(openReport, bothOpen), "are not both met or not_met"},
	} {
		_, err := runRecordAppend(t, b.profile.Name, c.args...)
		require.ErrorIs(t, err, cli.ErrInput, c.name)
		assert.Contains(t, err.Error(), c.says, c.name)
	}
	// The caller never states the agreement: the append works it out.
	_, err := runRecordAppend(t, b.profile.Name, flags(b.report, rating, "--agreement", "concur")...)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--agreement is not a flag: the append works the agreement out")
	assert.Equal(t, before, bookSize(t, b.profile), "a refused append writes nothing")
	withBook(t, b.profile, func(book *evidencebook.Book) {
		records, err := book.Query(t.Context(), evidencebook.Filter{RecordType: "adjudication"})
		require.NoError(t, err)
		assert.Empty(t, records)
	})
}

// The calendar lanes evidencebook-skills scripts/chart_views.py declares for
// a pack (_TERMS_CALENDAR): activity and judgment over the case rows, and
// the adjudication lane over the adjudication rows keyed on
// statement.agreement, concur good and differs bad.
const regradeCalendar = `{"view":"calendar","lanes":[
 {"id":"activity","role":"activity","chart":` + chartHead + `"mark":"bar","transform":[{"filter":{"field":"record_type","equal":"case"}}],
  "encoding":{"x":{"field":"event_time_claim","type":"temporal","timeUnit":"utcyearmonthdate"},"y":{"aggregate":"count","type":"quantitative"}}}},
 {"id":"judgment","role":"judgment","classes":{"met":"good","not_met":"bad","not_evaluable":"open"},"chart":` + chartHead + `"mark":"rect","transform":[{"filter":{"field":"record_type","equal":"case"}}],
  "encoding":{"x":{"field":"event_time_claim","type":"temporal","timeUnit":"utcyearmonthdate"},"y":{"field":"statement.verdict","type":"nominal"},"color":{"aggregate":"count","type":"quantitative"}}}},
 {"id":"adjudications","role":"adjudication","classes":{"concur":"good","differs":"bad"},"chart":` + chartHead + `"mark":"rect","transform":[{"filter":{"field":"record_type","equal":"adjudication"}}],
  "encoding":{"x":{"field":"event_time_claim","type":"temporal","timeUnit":"utcyearmonthdate"},"y":{"field":"statement.agreement","type":"nominal"},"color":{"aggregate":"count","type":"quantitative"}}}}]}`

// regradePlan is reportPlan over the three record types `record append`
// writes.
func regradePlan(bookID string, through uint64, from, to string) map[string]any {
	plan := reportPlan(bookID, through, from, to)
	plan["nodes"].([]any)[0].(map[string]any)["params"].(map[string]any)["record_types"] = []any{"daily_run", "case", "adjudication"}
	return plan
}

// The date boundaries, with a real pack and window filter. Runs and case
// rows on the 7th and 8th; re-grades on the 9th (inside the window, a day with no run or
// case), on the 8th of pack p2, and on the 20th (outside the window).
func TestResultBuildPlanCollectsAdjudicationRows(t *testing.T) {
	b := newRegradeBook(t, "met")
	inside := b.rate(t, "inside", "not_met", "2026-09-09T15:00:00Z")
	concurs := b.rate(t, "concurs", "met", "2026-09-08T11:00:00Z")
	differs := b.rate(t, "differs", "not_met", "2026-09-07T12:00:00Z")
	otherPack := b.rate(t, "other-pack", "met", "2026-09-08T12:00:00Z")
	outside := b.rate(t, "outside", "met", "2026-09-20T09:00:00Z")
	b.set(time.Date(2026, 9, 26, 12, 0, 0, 0, time.UTC))
	for _, c := range []struct{ at, verdict, id string }{{"2026-09-07T09:00:00Z", "met", "s-1"}, {"2026-09-08T09:00:00Z", "not_met", "s-2"}} {
		_, err := runRecordAppend(t, b.profile.Name, "daily-run", "--at", c.at, "--judgment", c.verdict, "--pack", "p1")
		require.NoError(t, err)
		_, err = runRecordAppend(t, b.profile.Name, "case", "--at", c.at, "--verdict", c.verdict, "--case-id", c.id, "--pack", "p1")
		require.NoError(t, err)
	}
	insideRow, err := appendAdjudication(t, b, "2026-09-09T15:00:00Z", inside)
	require.NoError(t, err)
	concurRow, err := appendAdjudication(t, b, "2026-09-08T11:00:00Z", concurs)
	require.NoError(t, err)
	differsRow, err := appendAdjudication(t, b, "2026-09-07T12:00:00Z", differs)
	require.NoError(t, err)
	otherPackRow, err := runRecordAppend(t, b.profile.Name, "adjudication", "--at", "2026-09-08T12:00:00Z", "--report-digest", b.report, "--rating-capsule-id", otherPack, "--pack", "p2")
	require.NoError(t, err)
	outsideRow, err := appendAdjudication(t, b, "2026-09-20T09:00:00Z", outside)
	require.NoError(t, err)
	bookID, last := bookIdentity(t, b.resultBook)

	plan := writeTestJSON(t, "plan.json", regradePlan(bookID, last, "2026-09-07", "2026-09-13"))
	built, _, err := runResultBuild(t, b.profile, resultDoc(testClaim("claim-1", "met", b.capsules[0])), "--plan", plan)
	require.NoError(t, err)
	require.NotNil(t, built.Rows)
	assert.Equal(t, 7, *built.Rows, "two runs, two case rows and the three pack p1 re-grades inside the window")
	assert.Contains(t, built.Cites, insideRow.RecordID, "a re-grade inside the window on a day with no run is cited")
	assert.Contains(t, built.Cites, concurRow.RecordID)
	assert.Contains(t, built.Cites, differsRow.RecordID)
	assert.NotContains(t, built.Cites, outsideRow.RecordID, "a re-grade outside the window is in none of the Result's calendar-row citations")
	assert.NotContains(t, built.Cites, otherPackRow.RecordID, "another pack's re-grade is not cited")

	withBook(t, b.profile, func(book *evidencebook.Book) {
		sealed, err := book.Get(t.Context(), built.RecordID)
		require.NoError(t, err)
		cites := sealed.Header.LinksTo(evidencebook.Cites)
		assert.NotContains(t, cites, outsideRow.RecordID)
		dataset, err := book.Get(t.Context(), cites[2])
		require.NoError(t, err)
		require.Equal(t, datasetRecordType, dataset.Header.RecordType)
		var statement struct {
			Rows []struct {
				Seq uint64 `json:"seq"`
			} `json:"rows"`
		}
		require.NoError(t, json.Unmarshal(dataset.Header.Statement, &statement))
		var seqs []uint64
		for _, row := range statement.Rows {
			seqs = append(seqs, row.Seq)
		}
		assert.Contains(t, seqs, insideRow.Seq, "the re-grade inside the window enters the dataset")
		assert.NotContains(t, seqs, outsideRow.Seq, "the re-grade outside the window does not")
	})

	// Disclosed from the Result root: the bundle verifies and carries the
	// signed row with its time, pack and both ids.
	bundle := filepath.Join(t.TempDir(), "bundle.json")
	_, err = invoke(t, "", "disclose", "--profile", b.profile.Name, "--root", built.RecordID, "--payloads", "selected", "--out", bundle)
	require.NoError(t, err)
	_, verified := verifyTestBundleFile(t, bundle)
	var found bool
	for _, record := range verified.Records {
		if record.RecordID != insideRow.RecordID {
			continue
		}
		found = true
		require.NotNil(t, record.Header)
		assert.True(t, record.HeaderVerified)
		assert.Equal(t, "adjudication", record.Header.RecordType)
		assert.Equal(t, "2026-09-09T15:00:00Z", record.Header.EventTimeClaim)
		assert.JSONEq(t, fmt.Sprintf(`{"report_digest":%q,"rating_capsule_id":%q,"agreement":"differs","pack":"p1"}`, b.report, inside), string(record.Header.Statement))
	}
	assert.True(t, found, "the bundle discloses the re-grade row")

	// The calendar chart_views.py declares accepts the rows: the
	// adjudication lane counts one differs on the 7th and one concur on the
	// 8th. The 9th had no run, so the re-grade that day is not in a cell
	// (the viewer counts it as unplaced, capsule-viewer report-view.ts).
	raw, err := os.ReadFile(bundle)
	require.NoError(t, err)
	page, err := report.Build(raw, report.View{Card: "outcome", Charts: []json.RawMessage{json.RawMessage(regradeCalendar)}})
	require.NoError(t, err)
	html := string(page.HTML)
	for _, value := range []string{
		`{"color":1,"x":"2026-09-07","y":"differs"}`, `{"color":0,"x":"2026-09-07","y":"concur"}`,
		`{"color":1,"x":"2026-09-08","y":"concur"}`, `{"color":0,"x":"2026-09-08","y":"differs"}`,
		`{"not_run":true,"x":"2026-09-09","y":"differs"}`,
	} {
		assert.Contains(t, html, value)
	}
}

// A rating sealed before the store rolled to the next window is found in
// its window on the first append after the roll.
func TestRecordAppendAdjudicationAfterAWindowRoll(t *testing.T) {
	b := newRegradeBook(t, "met")
	rating := b.rate(t, "r-1", "met", "2026-09-24T15:00:00Z")
	b.set(time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC))
	row, err := appendAdjudication(t, b, "2026-09-24T15:00:00Z", rating)
	require.NoError(t, err)
	assert.False(t, row.AlreadyRecorded)
	withBook(t, b.profile, func(book *evidencebook.Book) {
		record, err := book.Get(t.Context(), row.RecordID)
		require.NoError(t, err)
		assert.Contains(t, string(record.Header.Statement), `"agreement":"concur"`)
	})
}

// In a case set the judged report is published into its case book and the
// rating into the profile's own book (evidencebook-skills run_case_set.py and
// run_weekly.py): the append reads the report from the case book.
func TestRecordAppendAdjudicationReadsAReportInACaseBook(t *testing.T) {
	p := caseSetProfile(t)
	request := func(action, payload string) string {
		return writeTestJSON(t, action+".json", map[string]any{
			"spec_version": "capsule-seal-request/v1",
			"capsule":      map[string]any{"ActionID": action, "ActionType": "fyi", "Operator": "effects-operator", "Developer": "judge", "Timestamp": "2026-09-27T12:00:00Z"},
			"payload":      json.RawMessage(payload),
		})
	}
	out, err := invoke(t, "", "case", "publish", "--profile", p.Name, "--case", caseA, "--request", request("urn:judge:"+caseA, clauseReportBody(caseA, "not_met")))
	require.NoError(t, err, out)
	var report publishedOut
	require.NoError(t, json.Unmarshal([]byte(out), &report))
	rating := publishFile(t, p.Name, request("urn:rating:1", humanRatingBody("urn:test:rating:1", report.CapsuleID, "not_met", "2026-09-27T12:00:00Z")))

	row, err := runRecordAppend(t, p.Name, "adjudication", "--at", "2026-09-27T12:00:00Z", "--report-digest", report.CapsuleID, "--rating-capsule-id", rating.CapsuleID, "--pack", "p1")
	require.NoError(t, err)
	withBook(t, p, func(book *evidencebook.Book) {
		record, err := book.Get(t.Context(), row.RecordID)
		require.NoError(t, err)
		assert.Contains(t, string(record.Header.Statement), `"agreement":"concur"`)
	})
}
