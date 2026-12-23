package book

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Two tau2-style tickets: case A names its person and has a handoff, so its
// rows around the handoff are retained; case B's source names no person.
const (
	caseA = "urn:tau2:airline:gpt-4.1:task-1:trial-0"
	caseB = "urn:tau2:airline:gpt-4.1:task-7:trial-0"
)

func caseLine(caseID, person string) string {
	if person == "" {
		return fmt.Sprintf(`{"kind":"case","case":"%s","no_person":"the task names no user"}`, caseID)
	}
	return fmt.Sprintf(`{"kind":"case","case":"%s","person":"%s"}`, caseID, person)
}

// caseRow is a tool call of a case; handoff marks it with the handoff signal.
func caseRow(caseID, id string, cursor int, at string, handoff bool) string {
	signals := ""
	if handoff {
		signals = `,"signals":["handoff"]`
	}
	return fmt.Sprintf(`{"kind":"row","source":"tau2.airline.gpt-4.1","cursor":%d,"id":"%s","at":"%s","record_kind":"tool_call","task":"%s","tool":"get_reservation","status":"ok","raw_digest":"%s","case":"%s"%s}`,
		cursor, id, at, caseID, rawDigest(id), caseID, signals)
}

func caseHorizon(cursor int, at string) string {
	return fmt.Sprintf(`{"kind":"horizon","source":"tau2.airline.gpt-4.1","cursor":%d,"at":"%s"}`, cursor, at)
}

func twoTickets(t *testing.T) string {
	return writeSource(t,
		caseLine(caseA, "mia_li_3668"),
		caseLine(caseB, ""),
		caseRow(caseA, "call-a1", 0, "2026-09-27T17:00:00Z", false),
		caseRow(caseA, "call-a2", 1, "2026-09-27T17:00:30Z", true),
		caseRow(caseB, "call-b1", 2, "2026-09-27T18:00:00Z", false),
		caseHorizon(0, "2026-09-27T17:00:00Z"),
	)
}

func runCaseBackfillCmd(t *testing.T, p cli.Profile, source string) (caseBackfillResult, error) {
	t.Helper()
	out, err := invoke(t, "", "backfill", "run", "--profile", p.Name, "--source", source, "--case-books")
	var result caseBackfillResult
	if strings.HasPrefix(out, "{") {
		require.NoError(t, json.Unmarshal([]byte(out), &result), out)
	}
	return result, err
}

func caseOf(t *testing.T, r caseBackfillResult, caseID string) caseImport {
	t.Helper()
	for _, c := range r.Cases {
		if c.Case == caseID {
			return c
		}
	}
	t.Fatalf("no case %s in %+v", caseID, r.Cases)
	return caseImport{}
}

func caseList(t *testing.T, p cli.Profile, args ...string) []caseEntry {
	t.Helper()
	out, err := invoke(t, "", append([]string{"case", "list", "--profile", p.Name}, args...)...)
	require.NoError(t, err, out)
	var listed struct {
		Cases []caseEntry `json:"cases"`
	}
	require.NoError(t, json.Unmarshal([]byte(out), &listed), out)
	return listed.Cases
}

// TestCaseBooksPlaceEachCase: each case of a --case-books pass gets its own
// book, rooted on its case and committing its person, with its own import
// record (its rows only, its window); the pass record in the pass book holds
// every row; the profile's own book takes nothing.
func TestCaseBooksPlaceEachCase(t *testing.T) {
	p := backfillProfile(t)
	backfillPinClock(t, "2026-09-27T19:05:00Z")
	result, err := runCaseBackfillCmd(t, p, twoTickets(t))
	require.NoError(t, err)

	assert.Equal(t, "effects/case-import", result.PassLogID)
	assert.Len(t, result.TierA, 3, "the pass record digests every row of every case")
	assert.Empty(t, result.Retained, "Tier B lives in the case books")
	a, b := caseOf(t, result, caseA), caseOf(t, result, caseB)
	assert.Equal(t, "effects/case/"+caseA, a.LogID)
	assert.True(t, a.Written)
	assert.True(t, a.PersonNamed)
	assert.False(t, b.PersonNamed)
	assert.Len(t, a.TierA, 2)
	assert.Len(t, b.TierA, 1)
	one, two := int64(1), int64(2)
	assert.Equal(t, map[string]backfillCursor{"tau2.airline.gpt-4.1": {Through: &one}}, a.Window, "a case's window is its own rows' cursor range")
	assert.Equal(t, map[string]backfillCursor{"tau2.airline.gpt-4.1": {Through: &two}}, b.Window)
	assert.Len(t, a.Retained, 2, "both of A's rows are within promote_around of its handoff")
	// The pass's line never says none were retained beside a case that
	// retained some (evidencebook#1273).
	assert.NotContains(t, result.Summary, "retained 0")
	assert.Contains(t, result.Summary, "Backfilled Capsules (Tier B) are kept in each case's own book")
	assert.Contains(t, a.Summary, "retained 2 as backfilled Capsules")
	assert.Empty(t, b.Retained)
	assert.Contains(t, strings.Join(b.Notes, "\n"), "the source names no person for this case: the task names no user")
	assert.Contains(t, strings.Join(a.Notes, "\n"), "commits the id")
	assert.NotContains(t, strings.Join(a.Notes, "\n"), "mia_li_3668", "the person is never written in clear")

	// The case book: its root names the case and commits the person.
	opened, err := openBook(t.Context(), caseProfile(p, a.LogID), false)
	require.NoError(t, err)
	first, err := opened.book.Query(t.Context(), evidencebook.Filter{FromSeq: 1, ToSeq: 1})
	require.NoError(t, err)
	require.Len(t, first, 1)
	assert.Equal(t, evidencebook.RecordTypeSubjectRoot, first[0].Header.RecordType)
	assert.JSONEq(t, `{"subject_kind":"case","subject_id":"`+caseA+`","membership":"log"}`, string(first[0].Header.Statement))
	assert.Contains(t, first[0].Header.FieldCommitments, caseCounterpartyField)
	assert.NotContains(t, string(first[0].Header.Statement), "mia_li_3668")
	require.NoError(t, opened.release())

	// The profile's own book took nothing.
	out, err := invoke(t, "", "backfill", "status", "--profile", p.Name)
	require.NoError(t, err, out)
	assert.Contains(t, out, `"passes":0`)
	out, err = invoke(t, "", "backfill", "status", "--profile", p.Name, "--case-books")
	require.NoError(t, err, out)
	assert.Contains(t, out, `"passes":1`)
	out, err = invoke(t, "", "backfill", "status", "--profile", p.Name, "--case", caseA)
	require.NoError(t, err, out)
	assert.Contains(t, out, `"passes":1`)

	// Listing reads the holder's own openings.
	listed := caseList(t, p)
	require.Len(t, listed, 2)
	byPerson := caseList(t, p, "--person", "mia_li_3668")
	require.Len(t, byPerson, 1)
	assert.Equal(t, caseA, byPerson[0].Case)
	assert.Equal(t, &casePerson{Named: true, ID: "mia_li_3668"}, byPerson[0].Person)
	assert.Empty(t, caseList(t, p, "--person", "someone_else"))
}

// TestCaseBooksSamePersonManyBooks: one person may have many case books
// (Ethan, 2026-12-01: "there can be same person books on the shelf").
func TestCaseBooksSamePersonManyBooks(t *testing.T) {
	p := backfillProfile(t)
	backfillPinClock(t, "2026-09-27T19:05:00Z")
	_, err := runCaseBackfillCmd(t, p, writeSource(t,
		caseLine(caseA, "mia_li_3668"), caseLine(caseB, "mia_li_3668"),
		caseRow(caseA, "call-a1", 0, "2026-09-27T17:00:00Z", false),
		caseRow(caseB, "call-b1", 1, "2026-09-27T18:00:00Z", false)))
	require.NoError(t, err)
	listed := caseList(t, p, "--person", "mia_li_3668")
	require.Len(t, listed, 2)
	assert.ElementsMatch(t, []string{caseA, caseB}, []string{listed[0].Case, listed[1].Case})
}

// TestCaseBooksRepeatAndRecovery: a pass read again (as after a crash
// before its pass record) writes no second import record in a case book
// whose rows it already pins, and the watermark comes from the pass book:
// a later pass with a gap past it declares the gap there.
func TestCaseBooksRepeatAndRecovery(t *testing.T) {
	p := backfillProfile(t)
	backfillPinClock(t, "2026-09-27T19:05:00Z")
	source := twoTickets(t)
	first, err := runCaseBackfillCmd(t, p, source)
	require.NoError(t, err)

	backfillPinClock(t, "2026-09-27T19:10:00Z")
	again, err := runCaseBackfillCmd(t, p, source)
	require.NoError(t, err)
	for _, id := range []string{caseA, caseB} {
		c := caseOf(t, again, id)
		assert.False(t, c.Written, "nothing new for %s", id)
		assert.Equal(t, caseOf(t, first, id).ImportRecordID, c.ImportRecordID, "its earlier import record stands")
	}
	assert.Empty(t, again.TierA, "the pass record digests nothing twice")
	assert.NotContains(t, again.Summary, "retained 0 as backfilled", "the pass counts no Tier B of its own")
	assert.Equal(t, 3, again.RereadVerified)

	// The next pass's oldest row is cursor 5: cursors 3..4 were lost
	// before any pass read them, whichever case they were.
	backfillPinClock(t, "2026-09-27T20:00:00Z")
	later, err := runCaseBackfillCmd(t, p, writeSource(t,
		caseLine(caseA, "mia_li_3668"),
		caseRow(caseA, "call-a3", 5, "2026-09-27T19:30:00Z", false),
		caseHorizon(5, "2026-09-27T19:30:00Z")))
	require.ErrorIs(t, err, cli.ErrPartial, "a gap is declared")
	require.Len(t, later.Gaps, 1)
	three, four := int64(3), int64(4)
	assert.Equal(t, backfillGap{Source: "tau2.airline.gpt-4.1", FromCursor: &three, ToCursor: &four, Reason: later.Gaps[0].Reason}, later.Gaps[0])
	a := caseOf(t, later, caseA)
	assert.True(t, a.Written)
	assert.Len(t, a.TierA, 1)
}

// TestCaseBooksRowStaysInItsCase: a row a case digested is never placed in
// another case, in a later pass.
func TestCaseBooksRowStaysInItsCase(t *testing.T) {
	p := backfillProfile(t)
	backfillPinClock(t, "2026-09-27T19:05:00Z")
	_, err := runCaseBackfillCmd(t, p, twoTickets(t))
	require.NoError(t, err)
	backfillPinClock(t, "2026-09-27T19:10:00Z")
	moved, err := runCaseBackfillCmd(t, p, writeSource(t,
		caseLine(caseB, ""),
		caseRow(caseB, "call-a1", 0, "2026-09-27T17:00:00Z", false)))
	require.ErrorIs(t, err, cli.ErrPartial)
	require.Len(t, moved.Refused, 1)
	assert.Contains(t, moved.Refused[0].Reason, "belongs to case "+caseA)
	assert.False(t, caseOf(t, moved, caseB).Written, "case B took nothing new")
}

// TestCaseBooksPersonIsFixed: a later pass may not change a case's person,
// add one, or drop one.
func TestCaseBooksPersonIsFixed(t *testing.T) {
	p := backfillProfile(t)
	backfillPinClock(t, "2026-09-27T19:05:00Z")
	_, err := runCaseBackfillCmd(t, p, twoTickets(t))
	require.NoError(t, err)
	backfillPinClock(t, "2026-09-27T19:10:00Z")
	for name, line := range map[string]string{
		"another person": caseLine(caseA, "olivia_gonzalez_2305"),
		"person dropped": caseLine(caseA, ""),
		"person added":   caseLine(caseB, "mia_li_3668"),
	} {
		_, err := runCaseBackfillCmd(t, p, writeSource(t, line))
		require.ErrorIs(t, err, cli.ErrInput, name)
		assert.Contains(t, err.Error(), "fixed once written", name)
	}
}

// TestCaseBooksSourceFormat: the case line and a row's case are checked as
// strictly as every other line, and a file is either a case-books file or a
// plain one.
func TestCaseBooksSourceFormat(t *testing.T) {
	p := backfillProfile(t)
	backfillPinClock(t, "2026-09-27T19:05:00Z")
	row := caseRow(caseA, "call-a1", 0, "2026-09-27T17:00:00Z", false)
	for name, lines := range map[string][]string{
		"declared twice":    {caseLine(caseA, "x"), caseLine(caseA, "x"), row},
		"both members":      {`{"kind":"case","case":"` + caseA + `","person":"x","no_person":"none"}`, row},
		"neither member":    {`{"kind":"case","case":"` + caseA + `"}`, row},
		"undeclared case":   {caseLine(caseB, "x"), row},
		"row without case":  {caseLine(caseA, "x"), toolRow("tc-1", 1, "2026-09-27T18:00:00Z", "succeeded")},
		"case with a slash": {`{"kind":"case","case":"a/b","person":"x"}`},
		"case with a field": {`{"kind":"case","case":"` + caseA + `","person":"x","cursor":1}`},
		"person on a row":   {caseLine(caseA, "x"), strings.Replace(row, `"case":`, `"person":"x","case":`, 1)},
		"unknown member":    {`{"kind":"case","case":"` + caseA + `","person":"x","email":"a@b.example"}`},
		"email as reason":   {`{"kind":"case","case":"` + caseA + `","no_person":"ask a@b.example"}`},
		"person in case id": {`{"kind":"case","case":"jsmith:ticket-12","person":"JSmith"}`, strings.ReplaceAll(row, caseA, "jsmith:ticket-12")},
	} {
		_, err := runCaseBackfillCmd(t, p, writeSource(t, lines...))
		require.ErrorIs(t, err, cli.ErrInput, name)
	}
	// A case-books file without the flag, and the flag without one.
	_, err := runBackfillCmd(t, p, twoTickets(t))
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, err.Error(), "--case-books")
	_, err = runCaseBackfillCmd(t, p, backfillFixture)
	require.ErrorIs(t, err, cli.ErrInput)
	// Nothing was placed by any refused file.
	exists, err := hasCaseShelf(p)
	require.NoError(t, err)
	assert.False(t, exists)
}

// TestCaseBooksReadNeverCreates: --case on a reading verb names an existing
// case book; an unknown case is an input error and places nothing.
func TestCaseBooksReadNeverCreates(t *testing.T) {
	p := backfillProfile(t)
	backfillPinClock(t, "2026-09-27T19:05:00Z")
	out, err := invoke(t, "", "backfill", "status", "--profile", p.Name, "--case", caseA)
	require.ErrorIs(t, err, cli.ErrInput, out)
	_, err = runCaseBackfillCmd(t, p, twoTickets(t))
	require.NoError(t, err)
	out, err = invoke(t, "", "backfill", "status", "--profile", p.Name, "--case", "urn:tau2:airline:gpt-4.1:task-99:trial-0")
	require.ErrorIs(t, err, cli.ErrInput, out)
	assert.Contains(t, err.Error(), "no case book")
	assert.Len(t, caseList(t, p), 2)
}

// TestCaseBooksOnAWindowedProfile: a windowed profile's store is untouched
// by its case books, and its own backfill still goes to its window.
func TestCaseBooksOnAWindowedProfile(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	p, _ := bookProfile(t, "windowed")
	out, err := invoke(t, "", "window", "init", "--profile", p.Name)
	require.NoError(t, err, out)
	// A record first, as the windowed store's other tests do: it creates
	// the profile's artifact store, which a first write through the core's
	// target needs.
	appendHalves(t, p, half{"x1", "r1", "p1"})
	backfillPinClock(t, "2026-09-27T19:05:00Z")
	plain, err := runBackfillCmd(t, p, backfillFixture)
	require.NoError(t, err)
	result, err := runCaseBackfillCmd(t, p, twoTickets(t))
	require.NoError(t, err)
	assert.Len(t, result.Cases, 2)
	out, err = invoke(t, "", "backfill", "status", "--profile", p.Name)
	require.NoError(t, err, out)
	assert.Contains(t, out, `"passes":1`, "the window book holds its own pass only")
	assert.True(t, plain.FirstPass, "the profile's own backfill is unchanged beside its case books")
}

// caseConversationRequest is a ticket's conversation Capsule as the tau2
// reader writes it: backfilled, imported at the pass that committed its rows.
func caseConversationRequest(t *testing.T, importBatch, importedAt string) string {
	t.Helper()
	return writeTestJSON(t, "conversation.json", map[string]any{
		"spec_version": "capsule-seal-request/v1",
		"capsule":      map[string]any{"ActionID": caseA, "ActionType": "fyi", "Operator": "effects-operator", "Developer": "tau2-reader", "Timestamp": importedAt},
		"payload":      map[string]any{"case": "task-1"},
		"provenance_mode": map[string]any{
			"mode":               "backfilled",
			"source_ref":         map[string]any{"type": "tau2-simulation", "digest_alg": "SHA-256", "digest": rawDigest("sim-1")},
			"source_asserted_at": "2026-09-27T17:00:00Z", "import_batch": importBatch, "imported_at": importedAt, "time_rung": "self_attested",
		},
	})
}

// backfillOnlyCoverage is a coverage_report whose one source is all
// backfilled records: what capsule-viewer reads as "imported"
// (core-strip.ts backfillOnly, capsule-viewer#303).
func backfillOnlyCoverage(requirement, claimID, digest string) map[string]any {
	return map[string]any{
		"spec_version": "coverage-report/v0", "contract_ref": testContract,
		"requirements": []any{map[string]any{
			"requirement_ref": requirement, "obligation_refs": []any{}, "status": "UNKNOWN", "sufficiency": "UNKNOWN", "claim_ids": []any{claimID},
			"sources": []any{map[string]any{
				"source": "tau2-conversations", "status": "SATISFIED", "record_count": 1, "contemporaneous_count": 0, "backfilled_count": 1,
				"duplicates_collapsed": 0, "producer_count": 0, "evidence": digestRefs(digest),
			}},
			"independence": map[string]any{"required_producers": 1, "independent_producers": 0, "correlated_records": 0, "unattributed_records": 1, "producer_basis": "none", "met": false},
			"gaps":         []any{},
		}},
		"summary": map[string]any{"requirements": 1, "satisfied": 0, "with_gaps": 0, "gaps": 0, "gaps_without_remedy": 0},
	}
}

// TestCaseBookResultReadsBackfillOnly: the one-book verbs act on one case
// book through --case: its conversation Capsule is published into it, a
// Result over it is sealed there, checkpointed and disclosed from it, and
// the report page built from that bundle reads as backfill-only and draws
// the Imported stamp (headless Chrome, EVIDENCEBOOK_CHROME). The profile's
// own book takes none of it.
func TestCaseBookResultReadsBackfillOnly(t *testing.T) {
	p := backfillProfile(t)
	backfillPinClock(t, "2026-09-27T19:05:00Z")
	pass, err := runCaseBackfillCmd(t, p, twoTickets(t))
	require.NoError(t, err)
	a := caseOf(t, pass, caseA)

	out, err := invoke(t, "", "case", "publish", "--profile", p.Name, "--case", caseA, "--request", caseConversationRequest(t, a.ImportBatch, a.ImportedAt))
	require.NoError(t, err, out)
	var published cli.Publication
	require.NoError(t, json.Unmarshal([]byte(out), &published), out)
	assert.Equal(t, a.LogID, published.LogID, "the Capsule went to the case's book")

	claim := testClaim("claim-1", "met", published.CapsuleID)
	doc := resultDoc(claim)
	doc["coverage_report"] = backfillOnlyCoverage("req-claim-1", "claim-1", published.CapsuleID)
	built, _, err := runResultBuild(t, p, doc, "--case", caseA)
	require.NoError(t, err)
	_, _, err = runResultBuild(t, p, doc)
	require.Error(t, err, "the profile's own book does not hold the case's Capsule")

	out, err = invoke(t, "", "case", "checkpoint", "--profile", p.Name, "--case", caseA)
	require.NoError(t, err, out)
	assert.Contains(t, out, `"log_id":"`+a.LogID+`"`)
	bundlePath := filepath.Join(t.TempDir(), "bundle.json")
	out, err = invoke(t, "", "disclose", "--profile", p.Name, "--case", caseA, "--root", built.RecordID, "--payloads", "selected", "--out", bundlePath)
	require.NoError(t, err, out)
	verified, err := verifyBundleOutput(t, bundlePath)
	require.NoError(t, err)
	require.Equal(t, "VALID", verified["verdict"])
	value := readBundle(t, bundlePath)
	assert.NotContains(t, string(mustJSON(t, value)), "mia_li_3668", "a disclosed copy never carries the person in clear")

	// disclose --case honors --withhold-payload: the named record's originals
	// stay out and the bundle still verifies; an id outside the closure is refused.
	withheldPath := filepath.Join(t.TempDir(), "withheld.json")
	out, err = invoke(t, "", "disclose", "--profile", p.Name, "--case", caseA, "--root", built.RecordID, "--payloads", "selected", "--withhold-payload", published.CapsuleID, "--out", withheldPath)
	require.NoError(t, err, out)
	verifiedWithheld, err := verifyBundleOutput(t, withheldPath)
	require.NoError(t, err)
	require.Equal(t, "VALID", verifiedWithheld["verdict"])
	whole, err := evidencebook.VerifyBundle(mustJSON(t, value))
	require.NoError(t, err)
	partial, err := evidencebook.VerifyBundle(mustJSON(t, readBundle(t, withheldPath)))
	require.NoError(t, err)
	storedOriginals := map[string]bool{}
	for _, d := range whole.Records {
		if d.RecordID == published.CapsuleID {
			for _, digest := range d.Header.PayloadCommitments {
				storedOriginals[digest] = true
			}
		}
	}
	require.NotEmpty(t, storedOriginals, "the withheld record commits originals the whole bundle carries")
	for digest := range whole.Payloads {
		_, carried := partial.Payloads[digest]
		assert.Equal(t, !storedOriginals[digest], carried, "exactly the named record's originals are left out (%s)", digest)
	}
	_, err = invoke(t, "", "disclose", "--profile", p.Name, "--case", caseA, "--root", built.RecordID, "--payloads", "selected", "--withhold-payload", strings.Repeat("ab", 32))
	assert.ErrorIs(t, err, cli.ErrInput)

	result, page, err := runReportBuild(t, bundlePath, "--card", "outcome")
	require.NoError(t, err)
	assert.Equal(t, "written", result.Page)
	assert.Equal(t, "VALID", result.Verdict)
	raw, err := os.ReadFile(page)
	require.NoError(t, err)
	assert.Regexp(t, `backfilled_count\\*":1`, jcs(t, reportEmbeddedBundle(t, string(raw))), "the page embeds the Result's backfill-only coverage")
	text := reasonPageText(t, raw)
	assert.Contains(t, text, "Imported: the records behind this result were all backfilled", "the page draws the Imported stamp")
}

// TestCaseFlagOnEveryOneBookVerb: --case is on every verb that opens the
// profile's one book, and on none that reads the whole store, another
// party's book or no profile at all.
func TestCaseFlagOnEveryOneBookVerb(t *testing.T) {
	var with []string
	var walk func(c *cobra.Command, path string)
	walk = func(c *cobra.Command, path string) {
		for _, sub := range c.Commands() {
			walk(sub, path+" "+sub.Name())
		}
		if !c.HasSubCommands() && c.Flags().Lookup(caseFlag) != nil {
			with = append(with, path)
		}
	}
	for _, c := range BookCommands() {
		walk(c, c.Name())
	}
	assert.ElementsMatch(t, []string{
		"close", "acknowledge", "rebut", "reconcile", "request", "respond", "serve",
		"result build", "result derived-inputs", "report build", "report check", "report derive", "holder-page",
		"backfill status", "policy adopt", "policy change", "policy show", "card register",
		"case checkpoint", "case publish",
	}, with)
}

// TestCaseBooksKeepTheirOwnWitnessState: two case books' checkpoints of the
// same size are due to the witness separately, apart from the profile's
// own book's: the core keys delivery state by (witness, size) alone.
func TestCaseBooksKeepTheirOwnWitnessState(t *testing.T) {
	p := backfillProfile(t)
	backfillPinClock(t, "2026-09-27T19:05:00Z")
	_, err := runCaseBackfillCmd(t, p, writeSource(t,
		caseLine(caseA, "mia_li_3668"), caseLine(caseB, ""),
		caseRow(caseA, "call-a1", 0, "2026-09-27T17:00:00Z", false),
		caseRow(caseB, "call-b1", 1, "2026-09-27T18:00:00Z", false)))
	require.NoError(t, err)
	sizes := map[string]any{}
	for _, id := range []string{caseA, caseB} {
		logID, err := caseLogID(p, id)
		require.NoError(t, err)
		view := caseProfile(p, logID)
		opened, err := openBook(t.Context(), view, false)
		require.NoError(t, err)
		result, err := checkpointBook(t.Context(), view, opened.book, "witness-1")
		require.NoError(t, err)
		require.NoError(t, opened.release())
		sizes[id] = result["checkpoint"]
		states, err := caseWitnessStore(view).load()
		require.NoError(t, err)
		require.Len(t, states, 1, "case %s's checkpoint is due in its own state", id)
		assert.Equal(t, "witness-1", states[0].WitnessID)
	}
	assert.Equal(t, sizes[caseA], sizes[caseB], "the two checkpoints have the same size")
	assert.NotEqual(t, caseWitnessStore(caseProfile(p, "effects/case/"+caseA)).path, caseWitnessStore(caseProfile(p, "effects/case/"+caseB)).path)
	own, err := newBookWitnessStore(p).load()
	require.NoError(t, err)
	assert.Empty(t, own, "the profile's own book's witness state is untouched")
	_, isCase := BookBackend{}.WitnessStore(caseProfile(p, "effects/case/"+caseA)).(bookWitnessStore)
	assert.True(t, isCase)
	assert.True(t, BookBackend{}.OwnsLogID(p, "effects/case/"+caseA), "the core accepts a case book's checkpoints")
	assert.True(t, BookBackend{}.OwnsLogID(p, "effects/case-import"))
	assert.False(t, BookBackend{}.OwnsLogID(p, "effects/case/a/b"))
}

// editCaseShelf edits the case shelf as a crash would have left it.
func editCaseShelf(t *testing.T, p cli.Profile, statements ...string) {
	t.Helper()
	db, err := sql.Open("sqlite", casesFile(p))
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	for _, s := range statements {
		_, err = db.Exec(s)
		require.NoError(t, err, s)
	}
}

// TestCaseBooksOwnershipSurvivesAPendingImport: an import record stored but
// not yet in its book's log (a crash between the two) still claims its
// rows: the pass recovers it before reading who owns what.
func TestCaseBooksOwnershipSurvivesAPendingImport(t *testing.T) {
	p := backfillProfile(t)
	backfillPinClock(t, "2026-09-27T19:05:00Z")
	_, err := runCaseBackfillCmd(t, p, writeSource(t, caseLine(caseA, "mia_li_3668"), caseRow(caseA, "call-a1", 0, "2026-09-27T17:00:00Z", false)))
	require.NoError(t, err)
	logID := "effects/case/" + caseA
	editCaseShelf(t, p, `DELETE FROM cll_entries WHERE log_id = '`+logID+`' AND seq = (SELECT MAX(seq) FROM cll_entries WHERE log_id = '`+logID+`')`)

	backfillPinClock(t, "2026-09-27T19:10:00Z")
	moved, err := runCaseBackfillCmd(t, p, writeSource(t, caseLine(caseB, ""), caseRow(caseB, "call-a1", 0, "2026-09-27T17:00:00Z", false)))
	require.ErrorIs(t, err, cli.ErrPartial)
	require.Len(t, moved.Refused, 1)
	assert.Contains(t, moved.Refused[0].Reason, "belongs to case "+caseA)
}

// TestCaseBooksRowInTwoCasesOfOneFile: a file placing one row in two cases
// places it in the first only.
func TestCaseBooksRowInTwoCasesOfOneFile(t *testing.T) {
	p := backfillProfile(t)
	backfillPinClock(t, "2026-09-27T19:05:00Z")
	result, err := runCaseBackfillCmd(t, p, writeSource(t,
		caseLine(caseA, "mia_li_3668"), caseLine(caseB, ""),
		caseRow(caseA, "call-x", 0, "2026-09-27T17:00:00Z", false),
		caseRow(caseB, "call-x", 0, "2026-09-27T17:00:00Z", false)))
	require.ErrorIs(t, err, cli.ErrPartial)
	require.Len(t, result.Refused, 1)
	assert.Contains(t, result.Refused[0].Reason, "places the same row in case "+caseA+" first")
	assert.Len(t, caseOf(t, result, caseA).TierA, 1)
	assert.Empty(t, caseOf(t, result, caseB).TierA)
}

// TestCaseBooksListACapsuleAnInterruptedPassSealed: a Tier B Capsule sealed
// by a pass that stopped before its case's import record is listed by the
// next pass's record, not counted as already retained and left unlisted;
// and a clean pass after a partial one exits clean.
func TestCaseBooksListACapsuleAnInterruptedPassSealed(t *testing.T) {
	p := backfillProfile(t)
	backfillPinClock(t, "2026-09-27T19:05:00Z")
	source := writeSource(t, caseLine(caseA, "mia_li_3668"),
		caseRow(caseA, "call-a1", 0, "2026-09-27T17:00:00Z", false),
		caseRow(caseA, "call-a2", 1, "2026-09-27T17:00:30Z", true))
	first, err := runCaseBackfillCmd(t, p, source)
	require.NoError(t, err)
	a := caseOf(t, first, caseA)
	require.Len(t, a.Retained, 2)
	// The pass stopped after the Capsules: neither its case import record nor
	// its pass record was written.
	logID := "effects/case/" + caseA
	editCaseShelf(t, p,
		`DELETE FROM book_records WHERE record_id = '`+a.ImportRecordID+`'`,
		`DELETE FROM cll_entries WHERE log_id = '`+logID+`' AND seq = (SELECT MAX(seq) FROM cll_entries WHERE log_id = '`+logID+`')`,
		`DELETE FROM book_records WHERE record_id = '`+first.ImportRecordID+`'`,
		`DELETE FROM cll_entries WHERE log_id = 'effects/case-import'`)

	backfillPinClock(t, "2026-09-27T19:10:00Z")
	again, err := runCaseBackfillCmd(t, p, source)
	require.NoError(t, err)
	retry := caseOf(t, again, caseA)
	assert.True(t, retry.Written)
	assert.Len(t, retry.Retained, 2, "the Capsules sealed before the stop are listed now")
	assert.Zero(t, retry.AlreadyRetained)
	for i, r := range retry.Retained {
		assert.Equal(t, a.Retained[i].CapsuleID, r.CapsuleID, "no Capsule is sealed twice")
		assert.Equal(t, a.ImportBatch, r.PinnedBy, "listed under the batch the Capsule names")
		_, payload := storedCapsule(t, p, r.CapsuleID)
		assert.Equal(t, a.ImportBatch, payload["pinned_by"])
	}
	assert.Contains(t, strings.Join(retry.Notes, "\n"), "was sealed by pass "+a.ImportBatch+", which stopped before its import record")
}

// TestCaseBooksCleanPassAfterAGap: a pass that finds nothing new for a case
// reports what it found now, so a clean read after a pass with a gap exits
// clean.
func TestCaseBooksCleanPassAfterAGap(t *testing.T) {
	p := backfillProfile(t)
	backfillPinClock(t, "2026-09-27T19:05:00Z")
	gap := `{"kind":"gap","source":"tau2.airline.gpt-4.1","reason":"one results file could not be read"}`
	row := caseRow(caseA, "call-a1", 0, "2026-09-27T17:00:00Z", false)
	first, err := runCaseBackfillCmd(t, p, writeSource(t, caseLine(caseA, "mia_li_3668"), row, gap))
	require.ErrorIs(t, err, cli.ErrPartial)
	backfillPinClock(t, "2026-09-27T19:10:00Z")
	clean, err := runCaseBackfillCmd(t, p, writeSource(t, caseLine(caseA, "mia_li_3668"), row))
	require.NoError(t, err, "nothing this pass found is partial")
	a, earlier := caseOf(t, clean, caseA), caseOf(t, first, caseA)
	assert.False(t, a.Written)
	require.NotNil(t, a.ThisPass)
	assert.Empty(t, a.ThisPass.Gaps)
	// The record it names is the earlier one, batch and all: what a
	// conversation Capsule cites.
	assert.Equal(t, earlier.ImportRecordID, a.ImportRecordID)
	assert.Equal(t, earlier.ImportBatch, a.ImportBatch)
	assert.Equal(t, earlier.ImportedAt, a.ImportedAt)
}

// TestCaseBooksReadOnlyProfileCreatesNothing: a read-only profile is refused
// before the case shelf is created.
func TestCaseBooksReadOnlyProfileCreatesNothing(t *testing.T) {
	p := backfillProfile(t)
	p.ReadOnly = true
	require.NoError(t, cli.SaveProfile(p, true))
	_, err := runCaseBackfillCmd(t, p, twoTickets(t))
	require.ErrorIs(t, err, cli.ErrReadOnlyCLL)
	exists, err := hasCaseShelf(p)
	require.NoError(t, err)
	assert.False(t, exists)
}

// TestCaseShapedLogIDIsTheProfilesOwnBook: a profile whose own log id holds
// "/case/" (the core allows it) keeps its own book: a case book is told by
// how its view was made, never by its log id's shape.
func TestCaseShapedLogIDIsTheProfilesOwnBook(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	p, _ := bookProfile(t, "acme")
	p.LogID = "acme/case/main"
	require.NoError(t, cli.SaveProfile(p, true))
	_, err := invoke(t, "", "store", "init", "--profile", p.Name)
	require.NoError(t, err)
	backfillPinClock(t, "2026-09-27T19:05:00Z")
	result, err := runBackfillCmd(t, p, backfillFixture)
	require.NoError(t, err)
	assert.True(t, result.FirstPass)
	out, err := invoke(t, "", "backfill", "status", "--profile", p.Name)
	require.NoError(t, err, out)
	assert.Contains(t, out, `"passes":1`)
	_, err = runCaseBackfillCmd(t, p, twoTickets(t))
	require.ErrorIs(t, err, cli.ErrInput, "its case books could not be told apart from it")
}

// TestCaseBooksRequestAndRespondUseTheCaseBook: the core's request and
// respond hand the plugin their own selection; --case views it on the case
// book, so the record lands there.
func TestCaseBooksRequestAndRespondUseTheCaseBook(t *testing.T) {
	p := backfillProfile(t)
	backfillPinClock(t, "2026-09-27T19:05:00Z")
	_, err := runCaseBackfillCmd(t, p, twoTickets(t))
	require.NoError(t, err)
	logID := "effects/case/" + caseA
	view := caseProfile(p, logID)
	before := caseBookSize(t, view)
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "testdata", "live16-ask", "checkpoints.json"))
	require.NoError(t, err)
	var fixture struct {
		Request json.RawMessage `json:"request"`
	}
	require.NoError(t, json.Unmarshal(raw, &fixture))
	request := filepath.Join(t.TempDir(), "request.json")
	require.NoError(t, os.WriteFile(request, fixture.Request, 0o600))
	out, err := invoke(t, "", "request", "--profile", p.Name, "--case", caseA, "--request", request, "--sent", "--responder", "stevenmih-1", "--output", filepath.Join(t.TempDir(), "sent"))
	require.NoError(t, err, out)
	afterRequest := caseBookSize(t, view)
	assert.Greater(t, afterRequest, before, "the request is recorded in the case's book")

	// Another party asks; the case book answers it, and records the answer.
	asker, _ := bookProfile(t, "asker")
	_, err = invoke(t, "", "store", "init", "--profile", asker.Name)
	require.NoError(t, err)
	dir := t.TempDir()
	body := writeTestJSON(t, "ask.json", map[string]any{"subject": map[string]any{"checkpoints": nil}, "coverage": map[string]any{"min_freshness": 1}})
	_, err = invoke(t, "", "request", "--profile", asker.Name, "--request", body, "--responder", "effects", "--output", filepath.Join(dir, "ask.sent"))
	require.NoError(t, err)
	out, err = invoke(t, "", "case", "checkpoint", "--profile", p.Name, "--case", caseA)
	require.NoError(t, err, out)
	ownBefore := caseBookSize(t, p)
	afterCheckpoint := caseBookSize(t, view)
	out, err = invoke(t, "", "respond", "--profile", p.Name, "--case", caseA, "--request", filepath.Join(dir, "ask.sent"), "--requester", asker.Name, "--output", filepath.Join(dir, "ask.response"))
	require.NoError(t, err, out)
	assert.Greater(t, caseBookSize(t, view), afterCheckpoint, "the answer is recorded in the case's book")
	assert.Equal(t, ownBefore, caseBookSize(t, p), "the profile's own book takes nothing")
	response, err := os.ReadFile(filepath.Join(dir, "ask.response"))
	require.NoError(t, err)
	var answer struct {
		Artifact string `json:"artifact"`
	}
	require.NoError(t, json.Unmarshal(response, &answer))
	artifact, err := base64.RawURLEncoding.DecodeString(answer.Artifact)
	require.NoError(t, err)
	assert.Contains(t, string(artifact), `"evidence_stream":"`+logID+`"`, "the answer is the case book's")
}

func caseBookSize(t *testing.T, view cli.Profile) uint64 {
	t.Helper()
	opened, err := openBook(t.Context(), view, false)
	require.NoError(t, err)
	defer func() { require.NoError(t, opened.release()) }()
	return opened.book.Size()
}

// TestCaseBooksStatusAndDeriveRefusals: backfill status --case-books on a
// profile with no case shelf is an input error (not a crash), and report
// derive refuses --case with --chain.
func TestCaseBooksStatusAndDeriveRefusals(t *testing.T) {
	p := backfillProfile(t)
	out, err := invoke(t, "", "backfill", "status", "--profile", p.Name, "--case-books")
	require.ErrorIs(t, err, cli.ErrInput, out)
	assert.Contains(t, err.Error(), "no case books yet")
	out, err = invoke(t, "", "report", "derive", "--profile", p.Name, "--case", caseA, "--chain", writeTestJSON(t, "chain.json", map[string]any{}),
		"--response", "r", "--pack", writeTestJSON(t, "pack.json", map[string]any{}), "--result", writeTestJSON(t, "result.json", map[string]any{}), "--out", filepath.Join(t.TempDir(), "b.json"))
	require.ErrorIs(t, err, cli.ErrInput, out)
	assert.Contains(t, err.Error(), "--case with --chain")
}

// TestCaseBooksListARetrospectiveCapsuleUnderItsPin: a row pinned by one
// pass and promoted by a later pass that stopped before its record is
// listed under the pass that pinned it (the Capsule's pinned_by), and the
// note names the pass that sealed it.
func TestCaseBooksListARetrospectiveCapsuleUnderItsPin(t *testing.T) {
	p := backfillProfile(t)
	backfillPinClock(t, "2026-09-27T19:05:00Z")
	first, err := runCaseBackfillCmd(t, p, writeSource(t, caseLine(caseA, "mia_li_3668"),
		caseRow(caseA, "call-a1", 0, "2026-09-27T17:00:00Z", false)))
	require.NoError(t, err)
	pinned := caseOf(t, first, caseA).ImportBatch
	require.Empty(t, caseOf(t, first, caseA).Retained)

	backfillPinClock(t, "2026-09-27T19:10:00Z")
	source := writeSource(t, caseLine(caseA, "mia_li_3668"),
		caseRow(caseA, "call-a1", 0, "2026-09-27T17:00:00Z", false),
		caseRow(caseA, "call-a2", 1, "2026-09-27T17:20:00Z", true))
	second, err := runCaseBackfillCmd(t, p, source)
	require.NoError(t, err)
	b := caseOf(t, second, caseA)
	require.Len(t, b.Retained, 2)
	logID := "effects/case/" + caseA
	editCaseShelf(t, p,
		`DELETE FROM book_records WHERE record_id = '`+b.ImportRecordID+`'`,
		`DELETE FROM cll_entries WHERE log_id = '`+logID+`' AND seq = (SELECT MAX(seq) FROM cll_entries WHERE log_id = '`+logID+`')`,
		`DELETE FROM book_records WHERE record_id = '`+second.ImportRecordID+`'`,
		`DELETE FROM cll_entries WHERE log_id = 'effects/case-import' AND seq = (SELECT MAX(seq) FROM cll_entries WHERE log_id = 'effects/case-import')`)

	backfillPinClock(t, "2026-09-27T19:15:00Z")
	retry, err := runCaseBackfillCmd(t, p, source)
	require.NoError(t, err)
	r := caseOf(t, retry, caseA)
	require.Len(t, r.Retained, 2)
	pins := map[string]string{}
	for _, listed := range r.Retained {
		pins[listed.ActionID] = listed.PinnedBy
		_, payload := storedCapsule(t, p, listed.CapsuleID)
		assert.Equal(t, payload["pinned_by"], listed.PinnedBy, "listed as its Capsule says")
	}
	assert.Equal(t, pinned, pins["tau2.airline.gpt-4.1/call-a1"], "the promoted row stays under the pass that pinned it")
	assert.Equal(t, b.ImportBatch, pins["tau2.airline.gpt-4.1/call-a2"])
	assert.Contains(t, strings.Join(r.Notes, "\n"), "was sealed by pass "+b.ImportBatch+", which stopped before its import record")
}
