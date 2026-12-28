package book

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	report "github.com/action-state-group/actionstate/report/go"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPinBookPathExistsHelpers(t *testing.T) {
	dir := t.TempDir()
	var p cli.Profile
	p.Connection.Database = dir

	// Missing files return (false, nil).
	ok, err := pathExists(filepath.Join(dir, "nope"))
	require.NoError(t, err)
	assert.False(t, ok)

	ok, err = hasCaseShelf(p)
	require.NoError(t, err)
	assert.False(t, ok)

	ok, err = isWindowedStore(p)
	require.NoError(t, err)
	assert.False(t, ok)

	// Existing files return (true, nil).
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "book"), 0o700))
	require.NoError(t, os.WriteFile(casesFile(p), []byte("x"), 0o600))
	require.NoError(t, os.WriteFile(shelfFile(p), []byte("x"), 0o600))

	ok, err = pathExists(casesFile(p))
	require.NoError(t, err)
	assert.True(t, ok)

	ok, err = hasCaseShelf(p)
	require.NoError(t, err)
	assert.True(t, ok)

	ok, err = isWindowedStore(p)
	require.NoError(t, err)
	assert.True(t, ok)

	// Non-ErrNotExist stat failure (regular file as parent directory -> ENOTDIR) returns (false, err).
	badDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(badDir, "book"), []byte("not-a-dir"), 0o600))
	var badProfile cli.Profile
	badProfile.Connection.Database = badDir

	ok, err = pathExists(casesFile(badProfile))
	assert.False(t, ok)
	require.Error(t, err)
	assert.NotErrorIs(t, err, os.ErrNotExist)

	ok, err = hasCaseShelf(badProfile)
	assert.False(t, ok)
	require.Error(t, err)
	assert.NotErrorIs(t, err, os.ErrNotExist)

	ok, err = isWindowedStore(badProfile)
	assert.False(t, ok)
	require.Error(t, err)
	assert.NotErrorIs(t, err, os.ErrNotExist)
}

func TestPinBookWindowedShelfHelpers(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	bookClock(t, time.Date(2026, 9, 24, 10, 0, 0, 0, time.UTC))
	p, _ := bookProfile(t, "pinwin")
	out, err := invoke(t, "", "book", "window", "init", "--profile", "pinwin", "--period", "month")
	require.NoError(t, err, out)
	appendHalves(t, p, half{"x1", "r1", "p1"})

	// windowedShelfForReading opens the profile's existing shelf and reads records.
	shelf, err := windowedShelfForReading(t.Context(), p)
	require.NoError(t, err)
	recs, err := shelf.Records(t.Context(), "pinwin/2026-09")
	require.NoError(t, err)
	require.NoError(t, shelf.Release())
	assert.NotEmpty(t, recs.Records)

	// windowedShelfAt opens a new shelf at an explicit path with the same policy.
	policy, err := evidencebook.ReadShelfWindow(t.Context(), shelfFile(p))
	require.NoError(t, err)
	altPath := filepath.Join(t.TempDir(), "alt-shelf.db")
	altShelf, err := windowedShelfAt(t.Context(), p, policy, altPath)
	require.NoError(t, err)
	require.NoError(t, altShelf.Release())

	// Missing shelf returns error from windowedShelfForReading.
	missingProfile := cli.Profile{Name: "missing"}
	missingProfile.Connection.Database = t.TempDir()
	_, err = windowedShelfForReading(t.Context(), missingProfile)
	require.Error(t, err)

	// Corrupt shelf returns error from windowedShelfForReading.
	corruptDir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(corruptDir, "book"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(corruptDir, "book", "shelf.db"), []byte("not-sqlite"), 0o600))
	corruptProfile := cli.Profile{Name: "corrupt"}
	corruptProfile.Connection.Database = corruptDir
	_, err = windowedShelfForReading(t.Context(), corruptProfile)
	require.Error(t, err)
}

func TestPinBookHeldCaseBundlesHelpers(t *testing.T) {
	// Empty book returns empty non-nil maps from both helpers.
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	emptyProf, _ := bookProfile(t, "emptycases")
	emptyOpened, err := openBook(t.Context(), emptyProf, true)
	require.NoError(t, err)
	defer emptyOpened.release()

	byKey, err := heldCaseBundles(t.Context(), emptyOpened.book)
	require.NoError(t, err)
	assert.NotNil(t, byKey)
	assert.Empty(t, byKey)

	byLog, err := heldCaseBundlesByLog(t.Context(), emptyOpened.book)
	require.NoError(t, err)
	assert.NotNil(t, byLog)
	assert.Empty(t, byLog)

	// Real case set with two sealed case_bundle records plus an invalid-JSON
	// statement record skipped by both helpers.
	p := caseSetProfile(t)
	sealed, err := sealSet(t, p)
	require.NoError(t, err)
	require.Len(t, sealed.Cases, 2)

	opened, err := openBook(t.Context(), p, false)
	require.NoError(t, err)
	defer opened.release()

	// Append a malformed case_bundle statement record to confirm both skip it.
	_, err = opened.book.Append(t.Context(), evidencebook.Entry{
		RecordType:    report.RecordTypeCaseBundle,
		EpistemicType: evidencebook.ProducerClaim,
		Statement:     json.RawMessage(`"not-an-object"`),
	})
	require.NoError(t, err)

	byKey, err = heldCaseBundles(t.Context(), opened.book)
	require.NoError(t, err)
	assert.Len(t, byKey, 2)

	byLog, err = heldCaseBundlesByLog(t.Context(), opened.book)
	require.NoError(t, err)
	assert.Len(t, byLog, 2)

	// Append a newer case_bundle record for one of the logs and confirm
	// heldCaseBundlesByLog maps that log to the newest record ID while
	// heldCaseBundles holds both distinct statements.
	var firstLog string
	for logID := range byLog {
		firstLog = logID
		break
	}
	newerStmt, err := json.Marshal(report.CaseBundleStatement{
		RecordVersion: report.CaseBundleVersion,
		Case:          "pin-case",
		LogID:         firstLog,
		Entries:       999,
		Root:          "0000000000000000000000000000000000000000000000000000000000000000",
		Payloads:      report.CasePayloadsNone,
		BundleDigest:  "0000000000000000000000000000000000000000000000000000000000000000",
	})
	require.NoError(t, err)
	newerRec, err := opened.book.Append(t.Context(), evidencebook.Entry{
		RecordType:    report.RecordTypeCaseBundle,
		EpistemicType: evidencebook.ProducerClaim,
		Statement:     newerStmt,
	})
	require.NoError(t, err)

	byKey2, err := heldCaseBundles(t.Context(), opened.book)
	require.NoError(t, err)
	assert.Len(t, byKey2, 3)

	byLog2, err := heldCaseBundlesByLog(t.Context(), opened.book)
	require.NoError(t, err)
	assert.Len(t, byLog2, 2)
	assert.Equal(t, newerRec.RecordID, byLog2[firstLog])
}
