package book

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// windowInitOnly makes a profile's store with `book window init` alone: the
// book store, with no artifact store until `store init` runs.
func windowInitOnly(t *testing.T, period string) cli.Profile {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	p, _ := bookProfile(t, "effects")
	_, err := invoke(t, "", "book", "window", "init", "--profile", p.Name, "--period", period)
	require.NoError(t, err)
	backfillPinClock(t, "2026-09-27T19:05:00Z")
	return p
}

// assertNoArtifactStore checks the refusal of a store with no artifacts
// file: the input class, the file and the fix, shown to the user as it is,
// without the profile's database path.
func assertNoArtifactStore(t *testing.T, p cli.Profile, err error) {
	t.Helper()
	require.ErrorIs(t, err, cli.ErrInput)
	shown := cli.SafeError(err)
	assert.Contains(t, shown, "profile effects has no artifact store: artifacts.jsonl is missing")
	assert.Contains(t, shown, "If this store has never held originals (for example, one made with `book window init`), run `capsulectl store init --profile effects`, which creates it and keeps the store's window")
	assert.Contains(t, shown, "restore it instead")
	assert.NotContains(t, shown, "sensitive details suppressed")
	assert.NotContains(t, shown, p.Connection.Database)
}

// storeInitKeepsWindow runs `store init` on a store `book window init` made
// and checks the window it chose is still the store's.
func storeInitKeepsWindow(t *testing.T, p cli.Profile, period string) {
	t.Helper()
	_, err := invoke(t, "", "store", "init", "--profile", p.Name)
	require.NoError(t, err)
	if period == "none" {
		windowed, err := isWindowedStore(p)
		require.NoError(t, err)
		assert.False(t, windowed, "store init leaves one book unwindowed")
		return
	}
	out, err := invoke(t, "", "book", "window", "list", "--profile", p.Name)
	require.NoError(t, err, out)
	var listed windowListResult
	require.NoError(t, json.Unmarshal([]byte(out), &listed), out)
	assert.Equal(t, evidencebook.WindowPeriod(period), listed.Period)
}

// TestWindowInitThenCaseBackfill (evidencebook#1276): a store made by `book
// window init`, with no window or with one, takes a --case-books backfill
// once `store init` has created its artifact store. Before that the
// backfill is refused before it creates the case shelf.
func TestWindowInitThenCaseBackfill(t *testing.T) {
	for _, period := range []string{"none", "week"} {
		t.Run(period, func(t *testing.T) {
			p := windowInitOnly(t, period)
			source := twoTickets(t)

			_, err := runCaseBackfillCmd(t, p, source)
			assertNoArtifactStore(t, p, err)
			exists, err := hasCaseShelf(p)
			require.NoError(t, err)
			assert.False(t, exists, "the refused pass creates no case shelf")

			storeInitKeepsWindow(t, p, period)
			result, err := runCaseBackfillCmd(t, p, source)
			require.NoError(t, err)
			assert.True(t, caseOf(t, result, caseA).Written)
			assert.True(t, caseOf(t, result, caseB).Written)
		})
	}
}

// TestWindowInitThenBackfill: the same for a plain backfill pass, which
// opens the profile's own book (one JSONL book, or the current window's).
func TestWindowInitThenBackfill(t *testing.T) {
	for _, period := range []string{"none", "week"} {
		t.Run(period, func(t *testing.T) {
			p := windowInitOnly(t, period)

			_, err := runBackfillCmd(t, p, backfillFixture)
			assertNoArtifactStore(t, p, err)

			storeInitKeepsWindow(t, p, period)
			result, err := runBackfillCmd(t, p, backfillFixture)
			require.NoError(t, err)
			assert.True(t, result.FirstPass)
			assert.Equal(t, 7, result.RowsRead)
		})
	}
}

// TestNoArtifactStoreAfterRemoval: a store whose artifacts file is gone
// after store init gets the same refusal, whose message also says to
// restore the file if it held originals; this one held none, so store init
// makes it again and the backfill runs.
func TestNoArtifactStoreAfterRemoval(t *testing.T) {
	p := backfillProfile(t)
	backfillPinClock(t, "2026-09-27T19:05:00Z")
	require.NoError(t, os.Remove(filepath.Join(p.Connection.Database, cli.JSONLArtifactFile)))
	_, err := runBackfillCmd(t, p, backfillFixture)
	assertNoArtifactStore(t, p, err)

	_, err = invoke(t, "", "store", "init", "--profile", p.Name)
	require.NoError(t, err)
	_, err = runBackfillCmd(t, p, backfillFixture)
	require.NoError(t, err)
}

// TestArtifactStoreDanglingLink: an artifacts file that is a link to a file
// that does not exist is refused with its own reason, since store init
// would take the link as the store and create nothing.
func TestArtifactStoreDanglingLink(t *testing.T) {
	p := backfillProfile(t)
	backfillPinClock(t, "2026-09-27T19:05:00Z")
	path := filepath.Join(p.Connection.Database, cli.JSONLArtifactFile)
	require.NoError(t, os.Remove(path))
	require.NoError(t, os.Symlink(filepath.Join(t.TempDir(), "gone.jsonl"), path))

	for _, run := range []func() error{
		func() error { _, err := runBackfillCmd(t, p, backfillFixture); return err },
		func() error { _, err := runCaseBackfillCmd(t, p, twoTickets(t)); return err },
	} {
		err := run()
		require.ErrorIs(t, err, cli.ErrInput)
		shown := cli.SafeError(err)
		assert.Contains(t, shown, "profile effects's artifacts.jsonl is a link to a file that does not exist: restore that file, or the volume that holds it")
		assert.NotContains(t, shown, "store init")
	}
}

// TestNoTrustedKeysRefusedFirst: a --case-books pass on a profile with a
// namespace but no producer trusted_keys and no artifacts file is refused
// for the keys, which store init needs too, not sent to store init, and
// before it creates the case shelf.
func TestNoTrustedKeysRefusedFirst(t *testing.T) {
	p := windowInitOnly(t, "none")
	p.TrustedKeys = nil
	require.NoError(t, cli.SaveProfile(p, true))
	_, err := runCaseBackfillCmd(t, p, twoTickets(t))
	require.Error(t, err)
	assert.Contains(t, cli.SafeError(err), "trusted_keys")
	assert.NotContains(t, cli.SafeError(err), "store init")
	exists, err := hasCaseShelf(p)
	require.NoError(t, err)
	assert.False(t, exists, "the refused pass creates no case shelf")
}
