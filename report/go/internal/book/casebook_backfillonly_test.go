package book

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBackfillOnlyResultNeedsAnImportedRecord (evidencebook#1519): a Result
// over one case book may read backfill-only only when the book holds a
// published Capsule marked backfilled, whatever else it holds; a refusal
// seals nothing.
func TestBackfillOnlyResultNeedsAnImportedRecord(t *testing.T) {
	const refusal = "holds no record whose Capsule is marked backfilled"
	for name, tc := range map[string]struct {
		caseID                 string
		imported, live, pinned bool
	}{
		"all imported":  {caseID: caseA, imported: true},
		"none imported": {caseID: caseA, live: true},
		"mixed":         {caseID: caseA, imported: true, live: true},
		// Case B's rows are digested, none retained as a Capsule.
		"rows pinned, no Capsule imported": {caseID: caseB, pinned: true, live: true},
	} {
		t.Run(name, func(t *testing.T) {
			p := backfillProfile(t)
			backfillPinClock(t, "2026-09-27T19:05:00Z")
			var cited cli.Publication
			if tc.imported {
				pass, err := runCaseBackfillCmd(t, p, twoTickets(t))
				require.NoError(t, err)
				a := caseOf(t, pass, caseA)
				cited, err = publishCase(t, p, caseA, caseConversationRequest(t, a.ImportBatch, a.ImportedAt))
				require.NoError(t, err)
			}
			if tc.pinned {
				_, err := runCaseBackfillCmd(t, p, twoTickets(t))
				require.NoError(t, err)
			}
			if tc.live {
				args := []string{}
				if !tc.imported && !tc.pinned {
					args = []string{"--person", "mia_li_3668"}
				}
				live, err := publishCase(t, p, tc.caseID, publishRequest(t, "judgment", nil), args...)
				require.NoError(t, err)
				if !tc.imported {
					cited = live
				}
			}
			logID := logIDOf(t, p, tc.caseID)
			doc := resultDoc(testClaim("claim-1", "met", cited.CapsuleID))
			doc["coverage_report"] = backfillOnlyCoverage("req-claim-1", "claim-1", cited.CapsuleID)
			size := len(caseRecords(t, p, logID))
			_, out, err := runResultBuild(t, p, doc, "--case", tc.caseID)
			derivedOut := filepath.Join(t.TempDir(), "bundle.json")
			raw, marshalErr := json.Marshal(doc)
			require.NoError(t, marshalErr)
			resultPath := filepath.Join(t.TempDir(), "evaluated.json")
			require.NoError(t, os.WriteFile(resultPath, raw, 0o600))
			// report derive checks the Result before it reads the response, so
			// a response the book does not hold shows which Results get past.
			_, deriveErr := invoke(t, "", "report", "derive", "--profile", p.Name, "--case", tc.caseID, "--response", cited.CapsuleID,
				"--pack", rawDigest("pack"), "--result", resultPath, "--out", derivedOut)
			require.Error(t, deriveErr)
			assert.NoFileExists(t, derivedOut)
			if tc.imported {
				require.NoError(t, err)
				// Past this check, the derivation looks for its response.
				assert.ErrorContains(t, deriveErr, "is not a response this book recorded")
				return
			}
			require.ErrorContains(t, err, refusal)
			require.ErrorContains(t, deriveErr, refusal)
			assert.NoFileExists(t, out)
			assert.Len(t, caseRecords(t, p, logID), size, "nothing was sealed")

			// A plan's records are not sealed ahead of the refusal either.
			plan := writeTestJSON(t, "plan.json", testPlan(logID, uint64(size)))
			_, _, err = runResultBuild(t, p, doc, "--case", tc.caseID, "--plan", plan)
			require.ErrorContains(t, err, refusal)
			assert.Len(t, caseRecords(t, p, logID), size)

			// Counted as contemporaneous, the same Result is sealed.
			source := doc["coverage_report"].(map[string]any)["requirements"].([]any)[0].(map[string]any)["sources"].([]any)[0].(map[string]any)
			source["contemporaneous_count"], source["backfilled_count"] = 1, 0
			_, _, err = runResultBuild(t, p, doc, "--case", tc.caseID)
			require.NoError(t, err)
		})
	}
}

// A Capsule the artifact store lost, of an unrelated record or of the imported
// one, does not refuse a book that holds an imported record: the book holds
// its own Capsules sealed.
func TestBackfillOnlyResultSurvivesALostOriginal(t *testing.T) {
	for name, loseCited := range map[string]bool{"an earlier record's": false, "the imported record's": true} {
		t.Run(name, func(t *testing.T) {
			p := backfillProfile(t)
			backfillPinClock(t, "2026-09-27T19:05:00Z")
			// Case B's rows are pinned and none retained, so the conversation
			// published below is the book's only Capsule marked backfilled.
			pass, err := runCaseBackfillCmd(t, p, twoTickets(t))
			require.NoError(t, err)
			c := caseOf(t, pass, caseB)
			lost, err := publishCase(t, p, caseB, publishRequest(t, "judgment", nil))
			require.NoError(t, err)
			cited, err := publishCase(t, p, caseB, caseConversationRequest(t, c.ImportBatch, c.ImportedAt))
			require.NoError(t, err)
			gone := lost.CapsuleID
			if loseCited {
				gone = cited.CapsuleID
			}
			path := filepath.Join(p.Connection.Database, cli.JSONLArtifactFile)
			kept := ""
			for _, line := range strings.SplitAfter(string(mustRead(t, path)), "\n") {
				if !strings.Contains(line, `"capsule_id":"`+gone+`"`) {
					kept += line
				}
			}
			require.NotEqual(t, string(mustRead(t, path)), kept, "the Capsule's line is gone")
			require.NoError(t, os.WriteFile(path, []byte(kept), 0o600))
			doc := resultDoc(testClaim("claim-1", "met", cited.CapsuleID))
			doc["coverage_report"] = backfillOnlyCoverage("req-claim-1", "claim-1", cited.CapsuleID)
			_, _, err = runResultBuild(t, p, doc, "--case", caseB)
			require.NoError(t, err)
		})
	}
}
