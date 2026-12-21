package book

import (
	"encoding/json"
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

// publishRequest is a live (not backfilled) capsule-seal-request.
func publishRequest(t *testing.T, action string, extra map[string]any) string {
	t.Helper()
	doc := map[string]any{
		"spec_version": "capsule-seal-request/v1",
		"capsule":      map[string]any{"ActionID": action, "ActionType": "fyi", "Operator": "effects-operator", "Developer": "tau2-reader", "Timestamp": "2026-09-27T19:00:00Z"},
		"payload":      map[string]any{"case": action},
	}
	for k, v := range extra {
		doc[k] = v
	}
	return writeTestJSON(t, "publish.json", doc)
}

func publishCase(t *testing.T, p cli.Profile, caseID, request string, args ...string) (cli.Publication, error) {
	t.Helper()
	out, err := invoke(t, "", append([]string{"case", "publish", "--profile", p.Name, "--case", caseID, "--request", request}, args...)...)
	var pub cli.Publication
	if strings.HasPrefix(out, "{") {
		require.NoError(t, json.Unmarshal([]byte(out), &pub), out)
	}
	return pub, err
}

// freshProfile is a book profile with no case shelf.
func freshProfile(t *testing.T) cli.Profile {
	t.Helper()
	p := backfillProfile(t)
	backfillPinClock(t, "2026-09-27T19:05:00Z")
	return p
}

func requireNoCaseShelf(t *testing.T, p cli.Profile) {
	t.Helper()
	exists, err := hasCaseShelf(p)
	require.NoError(t, err)
	assert.False(t, exists, "nothing was written")
}

func logIDOf(t *testing.T, p cli.Profile, caseID string) string {
	t.Helper()
	logID, err := caseLogID(p, caseID)
	require.NoError(t, err)
	return logID
}

// TestPublishPersonCreatesTheCaseBook (evidencebook#1514): from a profile
// with no case shelf, publish --person writes the root backfill writes and
// the Capsule, `case list --person` finds the case, a rerun writes nothing
// more and a later publish needs no flag.
func TestPublishPersonCreatesTheCaseBook(t *testing.T) {
	p := freshProfile(t)
	request := publishRequest(t, caseA, nil)
	first, err := publishCase(t, p, caseA, request, "--person", "mia_li_3668")
	require.NoError(t, err)
	assert.Equal(t, logIDOf(t, p, caseA), first.LogID)

	listed := caseList(t, p, "--person", "mia_li_3668")
	require.Len(t, listed, 1)
	assert.Equal(t, caseA, listed[0].Case)
	assert.Equal(t, casePerson{Named: true, ID: "mia_li_3668"}, *listed[0].Person)

	records := caseRecords(t, p, first.LogID)
	require.Len(t, records, 2)
	assert.Equal(t, evidencebook.RecordTypeSubjectRoot, records[0].Header.RecordType)
	assert.Contains(t, records[0].Header.FieldCommitments, caseCounterpartyField)
	for _, r := range records {
		assert.Nil(t, r.Header.Placement, "a publish-created book is never placed")
	}

	again, err := publishCase(t, p, caseA, request, "--person", "mia_li_3668")
	require.NoError(t, err)
	assert.Equal(t, first.CapsuleID, again.CapsuleID)
	assert.Len(t, caseRecords(t, p, first.LogID), 2, "the rerun wrote no second root or Capsule")

	_, err = publishCase(t, p, caseA, publishRequest(t, "second", nil))
	require.NoError(t, err)
	assert.Len(t, caseRecords(t, p, first.LogID), 3)

	_, err = publishCase(t, p, caseA, publishRequest(t, "third", nil), "--person", "someone_else")
	require.ErrorContains(t, err, "names another person")
	assert.Len(t, caseRecords(t, p, first.LogID), 3)
}

// TestPublishWithoutPersonCreatesNothing: a missing book without --person
// is refused, the refusal names both ways to create it, and nothing is
// written, with or without a case shelf.
func TestPublishWithoutPersonCreatesNothing(t *testing.T) {
	p := freshProfile(t)
	_, err := publishCase(t, p, caseA, publishRequest(t, caseA, nil))
	require.ErrorContains(t, err, "no case book")
	assert.Contains(t, err.Error(), "--person")
	assert.Contains(t, err.Error(), "backfill run --case-books")
	requireNoCaseShelf(t, p)

	_, err = publishCase(t, p, caseA, publishRequest(t, caseA, nil), "--person", "mia_li_3668")
	require.NoError(t, err)
	_, err = publishCase(t, p, caseB, publishRequest(t, caseB, nil))
	require.ErrorContains(t, err, "no case book")
	assert.Len(t, caseList(t, p), 1)
}

// TestPublishRefusesBeforeAnythingIsWritten: a root is fixed once written, so
// everything refusable is refused before the case shelf exists.
func TestPublishRefusesBeforeAnythingIsWritten(t *testing.T) {
	p := freshProfile(t)
	good := publishRequest(t, caseA, nil)
	for name, tc := range map[string]struct {
		request string
		args    []string
		message string
	}{
		"empty person":      {good, []string{"--person", ""}, "source's id for the person"},
		"person with space": {good, []string{"--person", "Mia Li"}, "source's id for the person"},
		"case holds person": {good, []string{"--person", "gpt-4.1"}, "carries the person's id"},
		"unsealable": {publishRequest(t, caseA, map[string]any{"capsule": map[string]any{"ActionID": caseA, "ActionType": "not-a-type", "Operator": "effects-operator", "Developer": "d", "Timestamp": "2026-09-27T19:00:00Z"}}),
			[]string{"--person", "mia_li_3668"}, "action type must be"},
		"backfilled": {good, []string{"--person", "mia_li_3668", "--backfilled"}, "--backfilled, which never creates a book"},
		"artifact twice": {publishRequest(t, caseA, map[string]any{"artifacts": []any{
			map[string]any{"name": "note", "state": "present", "content": "aGk="}, map[string]any{"name": "note", "state": "present", "content": "aGk="}}}),
			[]string{"--person", "mia_li_3668"}, "more than once"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := publishCase(t, p, caseA, tc.request, tc.args...)
			require.ErrorContains(t, err, tc.message)
			requireNoCaseShelf(t, p)
		})
	}

	untrusted := p
	untrusted.Checkpoint.TrustedKeys = []string{strings.Repeat("0", 64)}
	require.NoError(t, cli.SaveProfile(untrusted, true))
	_, err := publishCase(t, p, caseA, good, "--person", "mia_li_3668")
	require.ErrorContains(t, err, "trusted_keys")
	requireNoCaseShelf(t, p)
}

// A rerun after a publish that stopped past the root appends the Capsule to
// that root; a conflicting person appends nothing.
func TestPublishRetriesOverARootAlreadyWritten(t *testing.T) {
	p := freshProfile(t)
	_, err := publishCase(t, p, caseB, publishRequest(t, caseB, nil), "--person", "other")
	require.NoError(t, err)
	opened, err := openBookWith(t.Context(), caseProfile(p, passLogID(p)), false, nil)
	require.NoError(t, err)
	book, err := opened.caseBook(t.Context(), logIDOf(t, p, caseA))
	require.NoError(t, err)
	require.NoError(t, placeCase(t.Context(), book, caseA, backfillSourceRecord{Case: caseA, Person: "mia_li_3668"}, time.Time{}))
	// The case shelf has one writer: a publish waits while it is held, so
	// two first publishes cannot each set a person.
	request := publishRequest(t, caseA, nil)
	done := make(chan error, 1)
	go func() {
		_, err := invoke(t, "", "case", "publish", "--profile", p.Name, "--case", caseA, "--request", request, "--person", "someone_else")
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("published while the case shelf was held: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	require.NoError(t, opened.release())
	require.ErrorContains(t, <-done, "names another person")
	assert.Len(t, caseRecords(t, p, logIDOf(t, p, caseA)), 1)

	_, err = publishCase(t, p, caseA, request, "--person", "mia_li_3668")
	require.NoError(t, err)
	assert.Len(t, caseRecords(t, p, logIDOf(t, p, caseA)), 2)
}

// A later backfill of a publish-created case appends when it names the same
// person, at the book's clock even with --place-at-stated-time, and is
// refused when it names another or none.
func TestBackfillIntoAPublishCreatedCaseBook(t *testing.T) {
	for name, tc := range map[string]struct{ person, message string }{
		"same":    {"mia_li_3668", ""},
		"another": {"someone_else", "names another person"},
		"none":    {"", "now names no person"},
	} {
		t.Run(name, func(t *testing.T) {
			p := freshProfile(t)
			pub, err := publishCase(t, p, caseA, publishRequest(t, caseA, nil), "--person", "mia_li_3668")
			require.NoError(t, err)
			source := writeSource(t, caseLine(caseA, tc.person), caseRow(caseA, "call-a1", 0, "2026-09-27T17:00:00Z", true))
			out, err := invoke(t, "", "backfill", "run", "--profile", p.Name, "--source", source, "--case-books", "--place-at-stated-time")
			if tc.message != "" {
				require.ErrorContains(t, err, tc.message, out)
				assert.Len(t, caseRecords(t, p, pub.LogID), 2)
				return
			}
			require.NoError(t, err, out)
			records := caseRecords(t, p, pub.LogID)
			assert.Greater(t, len(records), 2)
			for _, r := range records {
				assert.Nil(t, r.Header.Placement)
			}
		})
	}
}

// A request that says it is backfilled never creates a case book, nor goes
// into one that holds no import record: nothing was imported.
func TestPublishRefusesABackfilledClaimWithNoImport(t *testing.T) {
	p := freshProfile(t)
	claim := publishRequest(t, caseA, map[string]any{"provenance_mode": map[string]any{
		"mode": "backfilled", "source_ref": map[string]any{"type": "tau2-simulation", "digest_alg": "SHA-256", "digest": rawDigest("sim-1")},
		"source_asserted_at": "2026-09-27T17:00:00Z", "import_batch": "none", "imported_at": "2026-09-27T19:00:00Z", "time_rung": "self_attested",
	}})
	_, err := publishCase(t, p, caseA, claim, "--person", "mia_li_3668")
	require.ErrorContains(t, err, "that imported rows")
	requireNoCaseShelf(t, p)

	pub, err := publishCase(t, p, caseA, publishRequest(t, caseA, nil), "--person", "mia_li_3668")
	require.NoError(t, err)
	_, err = publishCase(t, p, caseA, claim)
	require.ErrorContains(t, err, "that imported rows")
	assert.Len(t, caseRecords(t, p, pub.LogID), 2)

	// A pass that declares the case and brings it no row records an import,
	// and imports nothing.
	pass, err := runCaseBackfillCmd(t, p, writeSource(t, caseLine(caseA, "mia_li_3668"), caseLine(caseB, ""), caseRow(caseB, "call-b1", 0, "2026-09-27T18:00:00Z", false)))
	require.NoError(t, err)
	size := len(caseRecords(t, p, pub.LogID))
	assert.Greater(t, size, 2, "the pass wrote the case an import record")
	empty := caseOf(t, pass, caseA)
	require.NotEmpty(t, empty.ImportBatch)
	_, err = publishCase(t, p, caseA, caseConversationRequest(t, empty.ImportBatch, empty.ImportedAt))
	require.ErrorContains(t, err, "that imported rows")
	assert.Len(t, caseRecords(t, p, pub.LogID), size)
	// --backfilled asks the same of the batch.
	raw, err := os.ReadFile(caseConversationRequest(t, empty.ImportBatch, empty.ImportedAt))
	require.NoError(t, err)
	r, err := cli.ParseRequest(raw)
	require.NoError(t, err)
	withCaseBook(t, p, pub.LogID, func(book *evidencebook.Book) {
		_, err := publishPlacer(r, caseA)(t.Context(), book)
		require.ErrorContains(t, err, "that imported rows")
	})
}

// A request that says it is backfilled, published without --backfilled,
// names the batch and time of an import record of the case book that imported
// rows (evidencebook#1517); the record keeps the book's clock.
func TestPublishBackfilledClaimNamesAnImportedBatch(t *testing.T) {
	p := backfillProfile(t)
	backfillPinClock(t, "2026-09-27T19:05:00Z")
	pass, err := runCaseBackfillCmd(t, p, twoTickets(t))
	require.NoError(t, err)
	a := caseOf(t, pass, caseA)
	size := len(caseRecords(t, p, a.LogID))

	for name, claim := range map[string]struct{ batch, at string }{
		"another batch": {"backfill:again#2", a.ImportedAt},
		"another time":  {a.ImportBatch, "2026-09-27T19:06:00Z"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := publishCase(t, p, caseA, caseConversationRequest(t, claim.batch, claim.at))
			require.ErrorContains(t, err, "that imported rows")
			assert.Contains(t, err.Error(), claim.batch, "the refusal names the batch it could not match")
			assert.Len(t, caseRecords(t, p, a.LogID), size)
		})
	}

	request := caseConversationRequest(t, a.ImportBatch, a.ImportedAt)
	pub, err := publishCase(t, p, caseA, request)
	require.NoError(t, err)
	records := caseRecords(t, p, a.LogID)
	require.Len(t, records, size+1)
	assert.Nil(t, records[size].Header.Placement, "committed at the book's clock")
	again, err := publishCase(t, p, caseA, request)
	require.NoError(t, err)
	assert.Equal(t, pub.CapsuleID, again.CapsuleID)
	assert.Len(t, caseRecords(t, p, a.LogID), size+1)
}

// A case set over a publish-created book: a Result that reads backfill-only
// is refused, so its page draws no Imported stamp over publish-sealed records
// (alone, or beside an imported case); and with no source row, a set of one
// period holding it is refused.
func TestCaseSetOverAPublishCreatedCaseBookIsNotBackfillOnly(t *testing.T) {
	for name, mixed := range map[string]bool{"publish only": false, "beside an imported case": true} {
		t.Run(name, func(t *testing.T) {
			p := freshProfile(t)
			if mixed {
				_, err := runCaseBackfillCmd(t, p, writeSource(t, caseLine(caseB, ""), caseRow(caseB, "call-b1", 0, "2026-09-27T18:00:00Z", false)))
				require.NoError(t, err)
			}
			_, err := publishCase(t, p, caseA, publishRequest(t, caseA, nil), "--person", "mia_li_3668")
			require.NoError(t, err)

			_, err = sealSet(t, p, "--from", "2026-09-01", "--to", "2026-09-30")
			require.ErrorContains(t, err, "has no timed source row")
			assert.Contains(t, err.Error(), "seal without --from/--to")

			sealed, err := sealSet(t, p)
			require.NoError(t, err)
			_, _, err = runResultBuild(t, p, caseSetResult(t, sealed, sealed.Cases, false))
			require.ErrorContains(t, err, "holds no record marked as imported")
			built, _, err := runResultBuild(t, p, caseSetResult(t, sealed, sealed.Cases, true))
			require.NoError(t, err)

			if mixed {
				return // one rendered page is enough
			}
			// The page drawn from it (headless Chrome, EVIDENCEBOOK_CHROME).
			bundlePath := filepath.Join(t.TempDir(), "bundle.json")
			out, err := invoke(t, "", "disclose", "--profile", p.Name, "--root", built.RecordID, "--payloads", "all", "--out", bundlePath)
			require.NoError(t, err, out)
			holderKey, err := holderCheckpointKey(p)
			require.NoError(t, err)
			_, page, err := runReportBuild(t, bundlePath, "--card", "outcome", "--holder-checkpoint-key", holderKey)
			require.NoError(t, err)
			html, err := os.ReadFile(page)
			require.NoError(t, err)
			text := reasonPageText(t, html)
			assert.Contains(t, text, "Covers the", "the page drew")
			assert.NotContains(t, text, "Imported: the records behind this result were all backfilled")
		})
	}
}
