package book

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/internal/plugin/recordkey"
	report "github.com/action-state-group/actionstate/report/go"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// caseSetProfile is a profile whose two tickets (caseA names its person,
// caseB names none) each hold their imported rows and their conversation
// Capsule, all backfilled.
func caseSetProfile(t *testing.T) cli.Profile {
	t.Helper()
	return caseSetProfileKeyed(t, "")
}

// caseSetProfileKeyed is caseSetProfile with its store's record key chosen
// ("" keeps the default).
func caseSetProfileKeyed(t *testing.T, recordKey string) cli.Profile {
	t.Helper()
	var p cli.Profile
	if recordKey == "" {
		p = backfillProfile(t)
	} else {
		// The key is chosen when the store is created, before anything else.
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		p, _ = bookProfile(t, "effects")
		out, err := invoke(t, "", "store", "init", "--profile", p.Name, "--record-key", recordKey)
		require.NoError(t, err, out)
		raw, err := os.ReadFile(filepath.Join(p.Connection.Database, recordkey.File))
		require.NoError(t, err)
		var key struct {
			COSEKey string `json:"cose_key"`
		}
		require.NoError(t, json.Unmarshal(raw, &key))
		out, err = invoke(t, "", "profile", "update", "--profile", p.Name, "--trusted-cose-key", key.COSEKey)
		require.NoError(t, err, out)
		p, err = cli.LoadProfile(p.Name)
		require.NoError(t, err)
	}
	backfillPinClock(t, "2026-09-27T19:05:00Z")
	pass, err := runCaseBackfillCmd(t, p, twoTickets(t))
	require.NoError(t, err)
	for _, caseID := range []string{caseA, caseB} {
		c := caseOf(t, pass, caseID)
		out, err := invoke(t, "", "case", "publish", "--profile", p.Name, "--case", caseID, "--request", caseConversationRequest(t, c.ImportBatch, c.ImportedAt))
		require.NoError(t, err, out)
	}
	return p
}

func sealSet(t *testing.T, p cli.Profile, args ...string) (caseSetSealResult, error) {
	t.Helper()
	out, err := invoke(t, "", append([]string{"case", "set", "seal", "--profile", p.Name}, args...)...)
	var result caseSetSealResult
	if strings.HasPrefix(out, "{") {
		require.NoError(t, json.Unmarshal([]byte(out), &result), out)
	}
	return result, err
}

// caseSetResult is a Result with one claim per case, each citing its
// case_bundle record and the set, and a coverage_report counting the cases
// as backfilled (or, with contemporaneous, not).
func caseSetResult(t *testing.T, sealed caseSetSealResult, cases []caseSetSealed, contemporaneous bool) map[string]any {
	t.Helper()
	var claims []map[string]any
	var digests []string
	var ids []any
	for i, c := range cases {
		id := []string{"claim-1", "claim-2", "claim-3"}[i]
		claim := testClaim(id, "met", c.Record, sealed.Set)
		claim["requirement_ref"] = "req-claim-1"
		claims = append(claims, claim)
		digests = append(digests, c.Record)
		ids = append(ids, id)
	}
	doc := resultDoc(claims...)
	coverage := backfillOnlyCoverage("req-claim-1", "claim-1", digests[0])
	requirement := coverage["requirements"].([]any)[0].(map[string]any)
	requirement["claim_ids"] = ids
	source := requirement["sources"].([]any)[0].(map[string]any)
	source["record_count"], source["backfilled_count"], source["evidence"] = len(digests), len(digests), digestRefs(digests...)
	if contemporaneous {
		source["backfilled_count"], source["contemporaneous_count"] = 0, len(digests)
	}
	requirement["independence"].(map[string]any)["unattributed_records"] = len(digests)
	doc["coverage_report"] = coverage
	return doc
}

// TestACaseSetResultIsOneBundleAndOnePage: the shelf's case books are sealed
// into a set in the profile's own book; a Result citing each case's
// case_bundle and the set is checked and sealed there; its one bundle
// verifies; and the page states the set, says the conversation text is not
// in this copy, and draws the Imported stamp (headless Chrome,
// EVIDENCEBOOK_CHROME).
func TestACaseSetResultIsOneBundleAndOnePage(t *testing.T) {
	p := caseSetProfile(t)
	sealed, err := sealSet(t, p)
	require.NoError(t, err)
	require.Len(t, sealed.Cases, 2)
	assert.Equal(t, report.CaseSetSelectionAll, sealed.Selection)
	assert.Equal(t, report.CasePayloadsNone, sealed.Payloads)

	again, err := sealSet(t, p)
	require.NoError(t, err)
	assert.Equal(t, sealed.Set, again.Set, "a repeat over unchanged books seals nothing new")
	assert.True(t, again.Reused)

	built, _, err := runResultBuild(t, p, caseSetResult(t, sealed, sealed.Cases, false))
	require.NoError(t, err)
	assert.Contains(t, built.Cites, sealed.Set)

	bundlePath := filepath.Join(t.TempDir(), "bundle.json")
	out, err := invoke(t, "", "disclose", "--profile", p.Name, "--root", built.RecordID, "--payloads", "all", "--out", bundlePath)
	require.NoError(t, err, out)
	verified, err := verifyBundleOutput(t, bundlePath)
	require.NoError(t, err)
	require.Equal(t, "VALID", verified["verdict"], "the one bundle verifies as any book bundle does")
	raw, err := os.ReadFile(bundlePath)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "mia_li_3668", "the person never travels in clear")

	holderKey, err := holderCheckpointKey(p)
	require.NoError(t, err)
	_, _, err = runReportBuild(t, bundlePath, "--card", "outcome")
	require.ErrorContains(t, err, "--holder-checkpoint-key is required")

	result, page, err := runReportBuild(t, bundlePath, "--card", "outcome", "--holder-checkpoint-key", holderKey)
	require.NoError(t, err)
	assert.Equal(t, "written", result.Page)
	assert.Zero(t, result.UnsupportedClaims, "every citation is a record of the one bundle")
	html, err := os.ReadFile(page)
	require.NoError(t, err)
	assert.Contains(t, string(html), "Covers the 2 case books the holder")
	assert.Contains(t, string(html), "The conversation text the cases were judged on is not in this copy")
	// The case-set notice is the one element right after the report's #app,
	// not above it (evidencebook#1300, #1301).
	assert.Equal(t, 1, strings.Count(string(html), "data-case-set="), "one case-set notice")
	assert.Contains(t, string(html), `<div id="app"></div><div class="aac-banner" data-state="verified" data-case-set=`, "the notice follows #app")
	text := reasonPageText(t, html)
	assert.Contains(t, text, "Imported: the records behind this result were all backfilled", "the page draws the Imported stamp")
}

// A conversation's text is the payload of its Capsule; these are the fixtures
// the disclosure test looks for in the final copy.
const (
	leakEmail = "jane.doe@example.com"
	leakName  = "Jane Doe"
)

// leakNameOf and leakEmailOf are one case's own fixtures.
func leakNameOf(caseID string) string { return "Jane Doe of " + caseID }
func leakEmailOf(caseID string) string {
	return "jane.doe." + strings.ToLower(strings.NewReplacer(":", "-", "/", "-").Replace(caseID)) + "@example.com"
}

// payloadBlobs returns raw and every blob reachable from it by decoding to a
// fixed point: a JSON string that parses as JSON, a string that is base64 of
// something, at any nesting level, as an embedded bundle carries its payloads.
func payloadBlobs(raw []byte) [][]byte {
	seen := map[string]bool{}
	var out [][]byte
	// No depth limit: every blob is visited once, and each decoding step
	// yields a strictly smaller blob, so the walk ends.
	var visit func(b []byte)
	var walk func(v any)
	visit = func(b []byte) {
		if seen[string(b)] {
			return
		}
		seen[string(b)] = true
		out = append(out, b)
		var v any
		if json.Unmarshal(b, &v) == nil {
			walk(v)
		}
	}
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, e := range x {
				walk(k) // a key can carry an encoded value too
				walk(e)
			}
		case []any:
			for _, e := range x {
				walk(e)
			}
		case string:
			visit([]byte(x))
			for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
				if d, err := enc.DecodeString(x); err == nil && len(d) > 0 {
					visit(d)
				}
			}
		}
	}
	visit(raw)
	return out
}

// TestCopyHoldsFindsAFixtureAtAnyDepth: the decoder behind the disclosure
// test finds a fixture buried 40 levels deep in alternating base64 and JSON
// strings, and in a key, and does not find one that is absent.
func TestCopyHoldsFindsAFixtureAtAnyDepth(t *testing.T) {
	blob := []byte(leakEmail)
	for i := 0; i < 40; i++ {
		if i%2 == 0 {
			blob = []byte(base64.StdEncoding.EncodeToString(blob))
		} else {
			wrapped, err := json.Marshal(map[string]any{"payload": string(blob)})
			require.NoError(t, err)
			blob = wrapped
		}
	}
	assert.True(t, copyHolds(blob, leakEmail))
	keyed, err := json.Marshal(map[string]any{base64.StdEncoding.EncodeToString([]byte(leakName)): 1})
	require.NoError(t, err)
	assert.True(t, copyHolds(keyed, leakName))
	assert.False(t, copyHolds(blob, "nobody@example.org"))
}

func copyHolds(raw []byte, needle string) bool {
	for _, b := range payloadBlobs(raw) {
		if bytes.Contains(b, []byte(needle)) {
			return true
		}
	}
	return false
}

// TestAFinalCopyHonoursItsPayloadsMode: the copy a case set builds (seal,
// Result, `disclose --payloads all --closure-depth 2`, which is what
// judge/run_case_set.py exports) holds no email address or name of a
// conversation under --payloads none, at any nesting level, and holds the
// conversation text under selected, so a copy that says it leaves a thing
// out does (evidencebook#2416 section A). The selected half keeps the
// search from passing on an empty copy.
func TestAFinalCopyHonoursItsPayloadsMode(t *testing.T) {
	for _, mode := range []string{report.CasePayloadsNone, report.CasePayloadsSelected} {
		t.Run(mode, func(t *testing.T) {
			p := backfillProfile(t)
			backfillPinClock(t, "2026-09-27T19:05:00Z")
			pass, err := runCaseBackfillCmd(t, p, twoTickets(t))
			require.NoError(t, err)
			for _, caseID := range []string{caseA, caseB} {
				c := caseOf(t, pass, caseID)
				name, email := leakNameOf(caseID), leakEmailOf(caseID)
				request := writeTestJSON(t, "conversation.json", map[string]any{
					"spec_version": "capsule-seal-request/v1",
					"capsule":      map[string]any{"ActionID": caseID, "ActionType": "fyi", "Operator": "effects-operator", "Developer": "tau2-reader", "Timestamp": c.ImportedAt},
					"payload": map[string]any{"case": "task-1", "agent_interaction": map[string]any{
						"messages": []any{map[string]any{"role": "user", "content": "I am " + name + ", write to " + email}},
					}},
					"provenance_mode": map[string]any{
						"mode":               "backfilled",
						"source_ref":         map[string]any{"type": "tau2-simulation", "digest_alg": "SHA-256", "digest": rawDigest("sim-1")},
						"source_asserted_at": "2026-09-27T17:00:00Z", "import_batch": c.ImportBatch, "imported_at": c.ImportedAt, "time_rung": "self_attested",
					},
				})
				out, err := invoke(t, "", "case", "publish", "--profile", p.Name, "--case", caseID, "--request", request)
				require.NoError(t, err, out)
			}
			sealed, err := sealSet(t, p, "--payloads", mode)
			require.NoError(t, err)
			require.Equal(t, mode, sealed.Payloads)
			built, _, err := runResultBuild(t, p, caseSetResult(t, sealed, sealed.Cases, false))
			require.NoError(t, err)
			bundlePath := filepath.Join(t.TempDir(), "bundle.json")
			out, err := invoke(t, "", "disclose", "--profile", p.Name, "--root", built.RecordID, "--payloads", "all", "--closure-depth", "2", "--out", bundlePath)
			require.NoError(t, err, out)
			raw, err := os.ReadFile(bundlePath)
			require.NoError(t, err)
			// Each case has its own fixtures, so every case's text is checked,
			// not one case's standing in for the rest.
			for _, caseID := range []string{caseA, caseB} {
				for _, fixture := range []string{leakNameOf(caseID), leakEmailOf(caseID)} {
					assert.Equal(t, mode == report.CasePayloadsSelected, copyHolds(raw, fixture),
						"payloads %s: the copy holding %q must be %v", mode, fixture, mode == report.CasePayloadsSelected)
				}
			}
		})
	}
}

// TestASealedCaseSetPageIsNamedByItsTitle: `report build --seal` names a
// case-set page by its presentation title in <title>, which the browser tab
// shows, and `report check` matches that page (capsule-viewer#1080).
func TestASealedCaseSetPageIsNamedByItsTitle(t *testing.T) {
	p := caseSetProfile(t)
	sealed, err := sealSet(t, p)
	require.NoError(t, err)
	built, _, err := runResultBuild(t, p, caseSetResult(t, sealed, sealed.Cases, false))
	require.NoError(t, err)
	bundlePath := filepath.Join(t.TempDir(), "bundle.json")
	out, err := invoke(t, "", "disclose", "--profile", p.Name, "--root", built.RecordID, "--payloads", "all", "--out", bundlePath)
	require.NoError(t, err, out)
	holderKey, err := holderCheckpointKey(p)
	require.NoError(t, err)

	presentationFile := writeTestJSON(t, "presentation.json", map[string]any{"title": "Airline support outcomes"})
	result, page, err := runReportBuild(t, bundlePath, "--card", "outcome", "--holder-checkpoint-key", holderKey,
		"--presentation", presentationFile, "--profile", p.Name, "--seal")
	require.NoError(t, err)
	require.NotNil(t, result.PageSeal)
	html := string(mustRead(t, page))
	assert.Equal(t, 1, strings.Count(html, "<title>"))
	assert.Contains(t, html, "<title>Airline support outcomes</title>")

	check, err := checkPageFile(t, p, page)
	require.NoError(t, err)
	assert.Equal(t, report.PageMatch, check.Page)
	assert.Equal(t, "VALID", check.Verification)
}

// TestACaseSetResultCoversItsSet: result build refuses a Result over case
// books that leaves a case uncited, cites a case book's own record, or
// reads backfill-only over records that are not.
func TestACaseSetResultCoversItsSet(t *testing.T) {
	p := caseSetProfile(t)
	sealed, err := sealSet(t, p)
	require.NoError(t, err)

	_, _, err = runResultBuild(t, p, caseSetResult(t, sealed, sealed.Cases[:1], false))
	require.ErrorContains(t, err, "is not cited by any claim")

	_, _, err = runResultBuild(t, p, caseSetResult(t, sealed, sealed.Cases, true))
	require.ErrorContains(t, err, "every record of the case set was imported, but the Result's coverage_report does not read backfill-only")

	// A record of the case book itself, cited directly.
	opened, err := openBook(t.Context(), caseProfile(p, sealed.Cases[0].LogID), false)
	require.NoError(t, err)
	first, err := opened.book.Query(t.Context(), evidencebook.Filter{FromSeq: 1, ToSeq: 1})
	require.NoError(t, err)
	require.NoError(t, opened.release())
	doc := resultDoc(testClaim("claim-1", "met", first[0].RecordID))
	_, _, err = runResultBuild(t, p, doc)
	require.ErrorContains(t, err, "case "+sealed.Cases[0].Case+"'s record "+first[0].RecordID+": cite its case_bundle record "+sealed.Cases[0].Record)
}

// TestACaseSetOfOnePerson: --cases person=<id> takes that person's case
// books only and commits the person, never in clear; a person with none is
// refused.
func TestACaseSetOfOnePerson(t *testing.T) {
	p := caseSetProfile(t)
	sealed, err := sealSet(t, p, "--cases", "person=mia_li_3668")
	require.NoError(t, err)
	require.Len(t, sealed.Cases, 1)
	assert.Equal(t, caseA, sealed.Cases[0].Case)
	assert.Equal(t, report.CaseSetSelectionPerson, sealed.Selection)

	opened, err := openBook(t.Context(), p, false)
	require.NoError(t, err)
	set, err := opened.book.Get(t.Context(), sealed.Set)
	require.NoError(t, err)
	assert.Contains(t, set.Header.FieldCommitments, report.PersonField)
	assert.NotContains(t, string(set.Header.Statement), "mia_li_3668")
	require.NoError(t, opened.release())

	again, err := sealSet(t, p, "--cases", "person=mia_li_3668")
	require.NoError(t, err)
	assert.Equal(t, sealed.Set, again.Set)

	_, err = sealSet(t, p, "--cases", "person=someone_else")
	require.ErrorContains(t, err, "no case book's source names that person")
	_, err = sealSet(t, p, "--cases", "everyone")
	require.ErrorContains(t, err, "--cases is")
}

// TestACaseSetSealsAgainForAnotherModeOrAGrownBook: a case_bundle is reused
// only for the same tree and payloads mode.
func TestACaseSetSealsAgainForAnotherModeOrAGrownBook(t *testing.T) {
	p := caseSetProfile(t)
	none, err := sealSet(t, p)
	require.NoError(t, err)
	selected, err := sealSet(t, p, "--payloads", "selected")
	require.NoError(t, err)
	assert.NotEqual(t, none.Set, selected.Set)
	for i := range none.Cases {
		assert.NotEqual(t, none.Cases[i].Record, selected.Cases[i].Record, "a bundle of the other mode is never reused")
		assert.False(t, selected.Cases[i].Reused)
	}
	back, err := sealSet(t, p)
	require.NoError(t, err)
	assert.True(t, back.Reused, "back to none finds the none set")
	assert.Equal(t, none.Set, back.Set)
}

// TestReportCoveragePrintsACaseSet: `report coverage` checks a report over
// case books as a case set and prints each case's line.
func TestReportCoveragePrintsACaseSet(t *testing.T) {
	p := caseSetProfile(t)
	sealed, err := sealSet(t, p)
	require.NoError(t, err)
	built, _, err := runResultBuild(t, p, caseSetResult(t, sealed, sealed.Cases, false))
	require.NoError(t, err)
	bundlePath := filepath.Join(t.TempDir(), "bundle.json")
	out, err := invoke(t, "", "disclose", "--profile", p.Name, "--root", built.RecordID, "--payloads", "all", "--out", bundlePath)
	require.NoError(t, err, out)
	holderKey, err := holderCheckpointKey(p)
	require.NoError(t, err)
	out, err = invoke(t, "", "report", "coverage", "--bundle", bundlePath, "--holder-checkpoint-key", holderKey)
	require.NoError(t, err, out)
	var printed caseSetCoverageResult
	require.NoError(t, json.Unmarshal([]byte(out), &printed), out)
	assert.True(t, printed.Covered)
	var fields map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(out), &fields), out)
	assert.JSONEq(t, `"all"`, string(fields["selection"]))
	assert.NotContains(t, fields, "period", "a set sealed without a period prints none")
	assert.True(t, printed.BackfillOnly)
	assert.True(t, printed.TextWithheld)
	require.Len(t, printed.Cases, 2)
	assert.Contains(t, printed.Cases[0], "its conversation text is not in this copy")
	assert.Equal(t, []string{report.CaseSetLimit}, printed.Limits)

	// The same key in upper case is the holder's, in both commands
	// (evidencebook#1278).
	upper, err := invoke(t, "", "report", "coverage", "--bundle", bundlePath, "--holder-checkpoint-key", strings.ToUpper(holderKey))
	require.NoError(t, err, upper)
	_, _, err = runReportBuild(t, bundlePath, "--card", "outcome", "--holder-checkpoint-key", strings.ToUpper(holderKey))
	require.NoError(t, err)

	// A wrong key is refused without naming the key the bundle is anchored
	// under, which a caller could paste back (evidencebook#1263).
	wrongKey := strings.Repeat("ab", 32)
	_, err = invoke(t, "", "report", "coverage", "--bundle", bundlePath, "--holder-checkpoint-key", wrongKey)
	require.ErrorContains(t, err, "not the holder's")
	assert.ErrorContains(t, err, "obtain the holder's checkpoint key from the holder, never from the bundle")
	assert.ErrorContains(t, err, wrongKey)
	assert.NotContains(t, err.Error(), holderKey, "the refusal never names the bundle's anchor key")
}

// TestACaseSetKeepsAConductRecordOut: a case book's private conduct Result
// never rides in a case bundle, as no disclosure carries one.
func TestACaseSetKeepsAConductRecordOut(t *testing.T) {
	p := caseSetProfile(t)
	withBook(t, caseProfile(p, "effects/case/"+caseA), func(book *evidencebook.Book) {
		_, err := book.Append(t.Context(), evidencebook.Entry{RecordType: resultRecordType, EpistemicType: evidencebook.DerivedMetric, SubjectRef: conductPack + "@1",
			Links: []evidencebook.Link{}, Statement: json.RawMessage(`{"claims":[]}`)})
		require.NoError(t, err)
	})
	writeConductPacks(t, p, conductPack+"\n")
	_, err := sealSet(t, p)
	require.ErrorContains(t, err, "conduct pack "+conductPack)
}

// TestACaseSetSealsAgainForAGrownBook: a case book that grew gets a new
// case_bundle, the others are reused, and the set is new.
func TestACaseSetSealsAgainForAGrownBook(t *testing.T) {
	p := caseSetProfile(t)
	first, err := sealSet(t, p)
	require.NoError(t, err)
	out, err := invoke(t, "", "case", "publish", "--profile", p.Name, "--case", caseB, "--request", publishRequest(t, "again", nil))
	require.NoError(t, err, out)
	grown, err := sealSet(t, p)
	require.NoError(t, err)
	assert.NotEqual(t, first.Set, grown.Set)
	for i, c := range grown.Cases {
		if c.Case == caseB {
			assert.False(t, c.Reused)
			assert.Greater(t, c.Entries, first.Cases[i].Entries)
		} else {
			assert.True(t, c.Reused)
			assert.Equal(t, first.Cases[i].Record, c.Record)
		}
	}
}

// TestACaseSetNeverReusesABundleRetentionRemoved: a case_bundle whose
// bundle was deleted is sealed again, never listed unreadable.
func TestACaseSetNeverReusesABundleRetentionRemoved(t *testing.T) {
	p := caseSetProfile(t)
	first, err := sealSet(t, p)
	require.NoError(t, err)
	withBook(t, p, func(book *evidencebook.Book) {
		_, err := book.SetRetention(t.Context(), first.Cases[0].Record, evidencebook.Deleted, "test")
		require.NoError(t, err)
	})
	again, err := sealSet(t, p)
	require.NoError(t, err)
	assert.False(t, again.Cases[0].Reused)
	assert.NotEqual(t, first.Cases[0].Record, again.Cases[0].Record)
	assert.True(t, again.Cases[1].Reused)
	assert.NotEqual(t, first.Set, again.Set)
}

// TestACaseSetsSizeIsCheckedBeforeAndAfter: over the limit the seal writes
// nothing; a set that passes its precheck but makes a Result bundle over
// the limit is refused where the bundle is written, and no file is left.
func TestACaseSetsSizeIsCheckedBeforeAndAfter(t *testing.T) {
	p := caseSetProfile(t)
	limit := caseSetSizeLimit
	t.Cleanup(func() { caseSetSizeLimit = limit })
	caseSetSizeLimit = 10
	_, err := sealSet(t, p)
	require.ErrorContains(t, err, "Nothing was sealed")
	require.ErrorContains(t, err, "too many cases: 2 cases take ")
	require.ErrorContains(t, err, "at that size about 0 cases fit")
	withBook(t, p, func(book *evidencebook.Book) {
		held, err := book.Query(t.Context(), evidencebook.Filter{RecordType: report.RecordTypeCaseBundle})
		require.NoError(t, err)
		assert.Empty(t, held)
	})

	caseSetSizeLimit = limit
	sealed, err := sealSet(t, p)
	require.NoError(t, err)
	built, _, err := runResultBuild(t, p, caseSetResult(t, sealed, sealed.Cases, false))
	require.NoError(t, err)
	caseSetSizeLimit = sealed.Size.CaseBundles + 1
	bundlePath := filepath.Join(t.TempDir(), "bundle.json")
	_, err = invoke(t, "", "disclose", "--profile", p.Name, "--root", built.RecordID, "--payloads", "all", "--out", bundlePath)
	require.ErrorContains(t, err, "its cases already carry headers only")
	require.ErrorContains(t, err, "too many cases: 2 cases take ")
	assert.NoFileExists(t, bundlePath)
}

// TestTooManyCasesNamesHowManyFit: a refusal states the cases, their average
// size and the count that fits the limit, from the sizes seen (evidencebook#1224).
func TestTooManyCasesNamesHowManyFit(t *testing.T) {
	assert.Equal(t, 40, casesThatFit(50, 10<<20, 8<<20))
	assert.Equal(t, 0, casesThatFit(0, 10, 100))
	assert.Equal(t, 0, casesThatFit(3, 0, 100))
	assert.Equal(t, "too many cases: 50 cases take 10.0 MiB (about 0.2 MiB each), and a reader verifies at most 8.0 MiB; at that size about 40 cases fit", tooManyCases(50, 10<<20, 8<<20))
	// not a whole division: the estimate rounds down, and it is only an estimate
	assert.Equal(t, 32, casesThatFit(7, 3<<20, 14<<20))
	assert.Equal(t, 0, casesThatFit(7, 3<<20, 0))
}

// TestACaseBundleOverTheRecordLimitIsRefusedBeforeAnythingIsSealed: the
// reader's bundle limit is larger than what one case_bundle record holds, so
// a case bundle over the record's bound refuses the whole seal before any case
// is written, never leaving some cases sealed (evidencebook#1224).
func TestACaseBundleOverTheRecordLimitIsRefusedBeforeAnythingIsSealed(t *testing.T) {
	p := caseSetProfile(t)
	over := caseBundleOverRecordLimit
	t.Cleanup(func() { caseBundleOverRecordLimit = over })
	// The first case's bundle fits, the second's does not.
	calls := 0
	caseBundleOverRecordLimit = func([]byte) bool { calls++; return calls == 2 }
	_, err := sealSet(t, p)
	require.ErrorContains(t, err, "one case_bundle record holds at most")
	require.ErrorContains(t, err, "Nothing was sealed")
	assert.Equal(t, 2, calls, "the second case was the one refused, after the first passed")
	withBook(t, p, func(book *evidencebook.Book) {
		held, err := book.Query(t.Context(), evidencebook.Filter{RecordType: report.RecordTypeCaseBundle})
		require.NoError(t, err)
		assert.Empty(t, held)
	})
}

// TestACaseBookResultCitingNothingKnownDoesNotWait: on a case book (--case)
// the shelf is the caller's own; a citation it does not hold is refused at
// once, never waiting on that lock.
func TestACaseBookResultCitingNothingKnownDoesNotWait(t *testing.T) {
	p := caseSetProfile(t)
	done := make(chan error, 1)
	go func() {
		_, _, err := runResultBuild(t, p, resultDoc(testClaim("claim-1", "met", strings.Repeat("ab", 32))), "--case", caseA)
		done <- err
	}()
	select {
	case err := <-done:
		require.ErrorContains(t, err, "not in this book")
	case <-time.After(60 * time.Second):
		t.Fatal("result build --case waited on its own case shelf lock")
	}
}

// TestAPersonsSetRefusesWhenAnOpeningIsGone: a case whose person's opening
// retention removed cannot be shown in or out of a person's set.
func TestAPersonsSetRefusesWhenAnOpeningIsGone(t *testing.T) {
	p := caseSetProfile(t)
	withBook(t, caseProfile(p, "effects/case/"+caseA), func(book *evidencebook.Book) {
		first, err := book.Query(t.Context(), evidencebook.Filter{FromSeq: 1, ToSeq: 1})
		require.NoError(t, err)
		_, err = book.SetRetention(t.Context(), first[0].RecordID, evidencebook.Deleted, "test")
		require.NoError(t, err)
	})
	_, err := sealSet(t, p, "--cases", "person=mia_li_3668")
	require.ErrorContains(t, err, "whose opening retention removed")
}

// periodProfile is a profile whose case A starts on 2026-09-27 (17:00:00Z)
// and case B on 2026-09-28 (00:00:00Z, the first instant of its day).
func periodProfile(t *testing.T) cli.Profile {
	t.Helper()
	p := backfillProfile(t)
	backfillPinClock(t, "2026-10-01T00:00:00Z")
	source := writeSource(t,
		caseLine(caseA, "mia_li_3668"),
		caseLine(caseB, ""),
		caseRow(caseA, "call-a1", 0, "2026-09-27T17:00:00Z", false),
		caseRow(caseA, "call-a2", 1, "2026-09-27T23:30:00Z", false),
		caseRow(caseB, "call-b1", 2, "2026-09-28T00:00:00Z", false),
		caseHorizon(0, "2026-09-27T17:00:00Z"),
	)
	_, err := runCaseBackfillCmd(t, p, source)
	require.NoError(t, err)
	return p
}

func sealedCases(r caseSetSealResult) []string {
	var out []string
	for _, c := range r.Cases {
		out = append(out, c.Case)
	}
	return out
}

func caseSetCount(t *testing.T, p cli.Profile) (n int) {
	t.Helper()
	withBook(t, p, func(book *evidencebook.Book) {
		records, err := book.Query(t.Context(), evidencebook.Filter{RecordType: report.RecordTypeCaseSet})
		require.NoError(t, err)
		n = len(records)
	})
	return n
}

// TestACaseSetOfAPeriodKeepsTheCasesWhoseFirstRowIsInIt: a case is in the UTC
// day its first source row is on (a case's rows share one UTC day, as its
// placed records need, evidencebook#1325), so two
// periods side by side never both take a case; the period is in the sealed
// set and a repeat of it reuses the set.
func TestACaseSetOfAPeriodKeepsTheCasesWhoseFirstRowIsInIt(t *testing.T) {
	p := periodProfile(t)
	for name, tc := range map[string]struct {
		from, to string
		want     []string
	}{
		"the day of A, whose later row is on the same day": {"2026-09-27", "2026-09-27", []string{caseA}},
		"B's first instant is inside its own day":          {"2026-09-28", "2026-09-28", []string{caseB}},
		"both days":      {"2026-09-27", "2026-09-28", []string{caseA, caseB}},
		"a wider period": {"2026-09-01", "2026-09-30", []string{caseA, caseB}},
		"a day with no case's first row takes no case": {"2026-09-29", "2026-09-29", nil},
	} {
		t.Run(name, func(t *testing.T) {
			sealed, err := sealSet(t, p, "--from", tc.from, "--to", tc.to)
			if tc.want == nil {
				require.ErrorContains(t, err, "no case book's first source row is on "+tc.from+" to "+tc.to+" (UTC): nothing was sealed")
				return
			}
			require.NoError(t, err)
			assert.ElementsMatch(t, tc.want, sealedCases(sealed))
			assert.Equal(t, &report.CasePeriod{From: tc.from, To: tc.to}, sealed.Period)
			again, err := sealSet(t, p, "--from", tc.from, "--to", tc.to)
			require.NoError(t, err)
			assert.True(t, again.Reused)
			assert.Equal(t, sealed.Set, again.Set)
		})
	}

	sealed, err := sealSet(t, p, "--from", "2026-09-27", "--to", "2026-09-27")
	require.NoError(t, err)
	withBook(t, p, func(book *evidencebook.Book) {
		set, err := book.Get(t.Context(), sealed.Set)
		require.NoError(t, err)
		assert.Contains(t, string(set.Header.Statement), `"selection":{"kind":"all","period":{"from":"2026-09-27","to":"2026-09-27"}}`)
	})

	whole, err := sealSet(t, p)
	require.NoError(t, err)
	assert.Nil(t, whole.Period)
	assert.NotEqual(t, sealed.Set, whole.Set, "the set of no period is its own set")
	assert.Len(t, whole.Cases, 2)
}

// TestReportCoveragePrintsTheSetsPeriod (evidencebook#1268): `report
// coverage` over a set sealed with --from/--to prints its period beside the
// selection, the same object `case set seal` prints.
func TestReportCoveragePrintsTheSetsPeriod(t *testing.T) {
	p := periodProfile(t)
	// The two ends differ, so a swapped or repeated end would show; case A
	// alone starts in them.
	sealed, err := sealSet(t, p, "--from", "2026-09-26", "--to", "2026-09-27")
	require.NoError(t, err)
	assert.Equal(t, []string{caseA}, sealedCases(sealed))
	built, _, err := runResultBuild(t, p, caseSetResult(t, sealed, sealed.Cases, true))
	require.NoError(t, err)
	bundlePath := filepath.Join(t.TempDir(), "bundle.json")
	out, err := invoke(t, "", "disclose", "--profile", p.Name, "--root", built.RecordID, "--payloads", "all", "--out", bundlePath)
	require.NoError(t, err, out)
	holderKey, err := holderCheckpointKey(p)
	require.NoError(t, err)
	out, err = invoke(t, "", "report", "coverage", "--bundle", bundlePath, "--holder-checkpoint-key", holderKey)
	require.NoError(t, err, out)
	var fields map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(out), &fields), out)
	assert.JSONEq(t, `true`, string(fields["covered"]))
	assert.JSONEq(t, `"all"`, string(fields["selection"]))
	assert.JSONEq(t, `{"from":"2026-09-26","to":"2026-09-27"}`, string(fields["period"]))

	// Once retention withholds case A's bundle, a new copy carries only its
	// payload commitment: the set still covers (the commitment binds the
	// case), the check counts the case as not carried and its line says the
	// book is not in this copy (evidencebook#2102).
	withBook(t, p, func(book *evidencebook.Book) {
		_, err := book.SetRetention(t.Context(), sealed.Cases[0].Record, evidencebook.Withheld, "test")
		require.NoError(t, err)
	})
	withheldPath := filepath.Join(t.TempDir(), "withheld.json")
	out, err = invoke(t, "", "disclose", "--profile", p.Name, "--root", built.RecordID, "--payloads", "selected", "--out", withheldPath)
	require.NoError(t, err, out)
	out, err = invoke(t, "", "report", "coverage", "--bundle", withheldPath, "--holder-checkpoint-key", holderKey)
	require.NoError(t, err, out)
	fields = nil
	require.NoError(t, json.Unmarshal([]byte(out), &fields), out)
	assert.JSONEq(t, `true`, string(fields["covered"]))
	assert.JSONEq(t, `1`, string(fields["not_carried"]))
	assert.Contains(t, string(fields["limits"]), "is not carried in this copy")
	assert.Contains(t, string(fields["cases"]), "That book is not in this copy.")
	assert.Equal(t, 1, strings.Count(string(fields["cases"]), "not in this copy"))
	assert.JSONEq(t, `{"from":"2026-09-26","to":"2026-09-27"}`, string(fields["period"]))
}

// TestAnEmptyPeriodSealsNothing: a period no case starts in is refused, and
// the book gains no set.
func TestAnEmptyPeriodSealsNothing(t *testing.T) {
	p := periodProfile(t)
	_, err := sealSet(t, p, "--from", "2026-01-01", "--to", "2026-01-31")
	require.ErrorContains(t, err, "no case book's first source row is on 2026-01-01 to 2026-01-31 (UTC): nothing was sealed")
	assert.Zero(t, caseSetCount(t, p))
}

// TestAPeriodComposesWithAPerson: the period narrows one person's cases.
func TestAPeriodComposesWithAPerson(t *testing.T) {
	p := periodProfile(t)
	sealed, err := sealSet(t, p, "--cases", "person=mia_li_3668", "--from", "2026-09-27", "--to", "2026-09-28")
	require.NoError(t, err)
	assert.Equal(t, []string{caseA}, sealedCases(sealed))
	assert.Equal(t, report.CaseSetSelectionPerson, sealed.Selection)
	_, err = sealSet(t, p, "--cases", "person=mia_li_3668", "--from", "2026-09-28", "--to", "2026-09-28")
	require.ErrorContains(t, err, "no case book's first source row is on 2026-09-28 to 2026-09-28")
}

func TestAPeriodNeedsBothDates(t *testing.T) {
	p := periodProfile(t)
	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"only from":    {[]string{"--from", "2026-09-27"}, "--from and --to are given together"},
		"only to":      {[]string{"--to", "2026-09-27"}, "--from and --to are given together"},
		"backwards":    {[]string{"--from", "2026-09-28", "--to", "2026-09-27"}, "period from 2026-09-28 is after its to 2026-09-27"},
		"not a date":   {[]string{"--from", "last week", "--to", "2026-09-27"}, `period from "last week" is not a UTC date`},
		"a time":       {[]string{"--from", "2026-09-27", "--to", "2026-09-27T10:00:00Z"}, "is not a UTC date"},
		"only a blank": {[]string{"--from", "2026-09-27", "--to", ""}, "--from and --to are given together"},
		"both blank":   {[]string{"--from", "", "--to", ""}, "--from and --to are given together"},
		"from blank":   {[]string{"--from", ""}, "--from and --to are given together"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := sealSet(t, p, tc.args...)
			require.ErrorContains(t, err, tc.want)
		})
	}
	assert.Zero(t, caseSetCount(t, p))
}

// TestACaseWithNoTimedRowRefusesAPeriod: a case that cannot be placed would
// be left out of a set that then read as complete, so the seal refuses and
// names it; the set of no period still takes it.
func TestACaseWithNoTimedRowRefusesAPeriod(t *testing.T) {
	p := periodProfile(t)
	profile, err := openBook(t.Context(), p, false)
	require.NoError(t, err)
	shelf, err := openBookWith(t.Context(), caseProfile(p, passLogID(p)), false, profile.originals)
	require.NoError(t, err)
	book, err := shelf.caseBook(t.Context(), "effects/case/undated")
	require.NoError(t, err)
	_, err = book.SealSubjectRoot(t.Context(), evidencebook.SubjectRootStatement{SubjectKind: caseSubjectKind, SubjectID: "undated", Membership: evidencebook.MembershipLog}, evidencebook.Entry{})
	require.NoError(t, err)
	_, err = book.Append(t.Context(), evidencebook.Entry{RecordType: recordTypeBackfillImport, EpistemicType: evidencebook.ProducerClaim, Statement: json.RawMessage(`{"source_time_span":null}`)})
	require.NoError(t, err)
	require.NoError(t, shelf.release())
	require.NoError(t, profile.release())
	_, err = sealSet(t, p, "--from", "2026-09-01", "--to", "2026-09-30")
	require.ErrorContains(t, err, "case undated has no timed source row")
	assert.Zero(t, caseSetCount(t, p))
	whole, err := sealSet(t, p)
	require.NoError(t, err)
	assert.Len(t, whole.Cases, 3)
}

// TestAResultOverAPeriodSetIsCheckedAgainstTheSetsPeriod: result build runs
// the reader's check, which reads each case's first source row from the
// bundle and finds a set that lists a case outside its own period.
func TestAResultOverAPeriodSetIsCheckedAgainstTheSetsPeriod(t *testing.T) {
	p := periodProfile(t)
	sealed, err := sealSet(t, p, "--from", "2026-09-27", "--to", "2026-09-27")
	require.NoError(t, err)
	_, _, err = runResultBuild(t, p, caseSetResult(t, sealed, sealed.Cases, true))
	require.NoError(t, err)
}

// TestACaseSetResultReadsBackfillOnlyBesideTheHoldersOwnJudgment
// (evidencebook#1227): a judgment published into a case book is the
// holder's own record, no provenance mode. result build still seals a Result
// that reads backfill-only for the conversations, and the page draws the
// Imported stamp and says what the other records are (headless Chrome,
// EVIDENCEBOOK_CHROME).
func TestACaseSetResultReadsBackfillOnlyBesideTheHoldersOwnJudgment(t *testing.T) {
	p := caseSetProfile(t)
	judgment := writeTestJSON(t, "judgment.json", map[string]any{
		"spec_version": "capsule-seal-request/v1",
		"capsule":      map[string]any{"ActionID": "urn:judge:" + caseA, "ActionType": "fyi", "Operator": "effects-operator", "Developer": "judge", "Timestamp": "2026-09-27T23:59:59Z"},
		"payload":      map[string]any{"clause": "c1", "verdict": "met"},
	})
	out, err := invoke(t, "", "case", "publish", "--profile", p.Name, "--case", caseA, "--request", judgment)
	require.NoError(t, err, out)
	sealed, err := sealSet(t, p)
	require.NoError(t, err)

	built, _, err := runResultBuild(t, p, caseSetResult(t, sealed, sealed.Cases, false))
	require.NoError(t, err, "the Result reads backfill-only and every case holds an imported conversation")

	bundlePath := filepath.Join(t.TempDir(), "bundle.json")
	out, err = invoke(t, "", "disclose", "--profile", p.Name, "--root", built.RecordID, "--payloads", "all", "--out", bundlePath)
	require.NoError(t, err, out)
	holderKey, err := holderCheckpointKey(p)
	require.NoError(t, err)
	_, page, err := runReportBuild(t, bundlePath, "--card", "outcome", "--holder-checkpoint-key", holderKey)
	require.NoError(t, err)
	html, err := os.ReadFile(page)
	require.NoError(t, err)
	assert.Contains(t, string(html), "The 1 other published Capsule is not marked that way")
	// Both cases' first source records fall on 2026-09-27 (twoTickets).
	want := map[string]string{}
	for _, c := range sealed.Cases {
		want[c.Record] = "2026-09-27"
	}
	m := regexp.MustCompile(`"caseDays":(\{[^}]*\})`).FindSubmatch(html)
	require.NotNil(t, m, "the CLI-built page carries caseDays")
	var got map[string]string
	require.NoError(t, json.Unmarshal(m[1], &got))
	assert.Equal(t, want, got, "each case's first-source UTC day, keyed by its case_bundle record")
	assert.Contains(t, reasonPageText(t, html), "Imported: the records behind this result were all backfilled")
}

// The help says --payloads none withholds every payload, the judge reports
// included, not only the conversation text (evidencebook#1260).
func TestCaseSetSealHelpSaysNoneWithholdsEveryPayload(t *testing.T) {
	help, err := invoke(t, "", "case", "set", "seal", "--help")
	require.NoError(t, err)
	assert.Contains(t, help, "withholds every record's payload by digest: the judge reports and the conversation text alike")
	assert.Contains(t, help, "--payloads selected carries every payload.")
	assert.Contains(t, help, "none: every record's Capsule and header, every payload withheld by digest (judge reports and conversation text alike); selected: every payload too")
	assert.NotContains(t, help, "the payloads, the conversation text")
	assert.NotContains(t, help, "the payloads (the conversation text) too")
}
