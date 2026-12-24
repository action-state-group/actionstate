package book

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/internal/plugin/recordkey"
	"github.com/action-state-group/agent-action-capsule/go/cosekey"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// `book window init --record-key ml-dsa-65` gives the new store its key
// files and prints its notice on stderr, never in the command's result on
// stdout; the same call on a store that already exists refuses first.
func TestWindowInitWithAnMLDSARecordKeyNoticesOnStderrAndRefusesAnExistingStore(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	p, _ := bookProfile(t, "pq")
	var notice strings.Builder
	noticeOut = &notice
	t.Cleanup(func() { noticeOut = os.Stderr })

	stdout, _, err := invokeSplit(t, "book", "window", "init", "--profile", p.Name, "--period", "day", "--record-key", "ml-dsa-65")
	require.NoError(t, err)
	assert.FileExists(t, filepath.Join(p.Connection.Database, recordkey.File))
	assert.FileExists(t, filepath.Join(p.Connection.Database, recordkey.SeedFile))
	assert.Contains(t, notice.String(), "signed with ML-DSA-65")
	assert.Contains(t, notice.String(), recordkey.SeedFile)
	assert.NotContains(t, stdout, "ML-DSA", "the notice is the plugin's stderr, not the command's result")
	assert.NotContains(t, stdout, recordkey.SeedFile)

	// A store that exists keeps its key: asking again, or for Ed25519, is
	// refused and changes nothing.
	before, err := os.ReadFile(filepath.Join(p.Connection.Database, recordkey.File))
	require.NoError(t, err)
	_, _, err = invokeSplit(t, "book", "window", "init", "--profile", p.Name, "--period", "day", "--record-key", "ml-dsa-65")
	require.ErrorIs(t, err, cli.ErrInput)
	_, _, err = invokeSplit(t, "book", "window", "init", "--profile", p.Name, "--period", "day", "--record-key", "ed25519")
	require.ErrorIs(t, err, cli.ErrInput)
	after, err := os.ReadFile(filepath.Join(p.Connection.Database, recordkey.File))
	require.NoError(t, err)
	assert.Equal(t, before, after)
}

// An Ed25519 store is unchanged by a request for an ML-DSA key, and the
// refusal says the key is fixed when the store is created; an unknown
// algorithm creates nothing.
func TestAnExistingEd25519StoreRefusesAnMLDSARecordKey(t *testing.T) {
	p := windowInitOnly(t, "day")
	err := BookBackend{}.InitWithRecordKey(t.Context(), p, "ml-dsa-65")
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, err.Error(), "fixed when it is created")
	assert.NoFileExists(t, filepath.Join(p.Connection.Database, recordkey.File))
	assert.NoFileExists(t, filepath.Join(p.Connection.Database, recordkey.SeedFile))

	require.NoError(t, BookBackend{}.InitWithRecordKey(t.Context(), p, "ed25519"), "Ed25519 on an Ed25519 store is the store as it is")

	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	fresh, _ := bookProfile(t, "fresh")
	err = BookBackend{}.InitWithRecordKey(t.Context(), fresh, "rsa")
	require.ErrorIs(t, err, cli.ErrInput)
	_, _, err = invokeSplit(t, "book", "window", "init", "--profile", fresh.Name, "--record-key", "rsa")
	require.ErrorIs(t, err, cli.ErrInput)
	assert.NoFileExists(t, filepath.Join(fresh.Connection.Database, recordkey.File))
}

// store init --record-key ml-dsa-65 reaches the book through
// InitWithRecordKey: the key is created before the book's files, an ML-DSA
// store refuses a request for Ed25519, and the same key asked again is kept.
func TestInitWithRecordKeyCreatesAnMLDSAStoreAndKeepsItsKey(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	p, _ := bookProfile(t, "pq")
	var notice strings.Builder
	noticeOut = &notice
	t.Cleanup(func() { noticeOut = os.Stderr })

	require.NoError(t, BookBackend{}.InitWithRecordKey(t.Context(), p, "ml-dsa-65"))
	assert.FileExists(t, filepath.Join(p.Connection.Database, recordkey.File))
	assert.Contains(t, notice.String(), "signed with ML-DSA-65")
	first, err := os.ReadFile(filepath.Join(p.Connection.Database, recordkey.File))
	require.NoError(t, err)

	require.NoError(t, BookBackend{}.InitWithRecordKey(t.Context(), p, "ml-dsa-65"))
	again, err := os.ReadFile(filepath.Join(p.Connection.Database, recordkey.File))
	require.NoError(t, err)
	assert.Equal(t, first, again)

	err = BookBackend{}.InitWithRecordKey(t.Context(), p, "ed25519")
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, err.Error(), "signs its records with ML-DSA-65")
}

// A store that fails to be created leaves its record key open: a bad --grace
// leaves no key files and no notice, and the next init may still choose.
func TestAFailedWindowInitLeavesTheRecordKeyOpen(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	p, _ := bookProfile(t, "pq")
	var notice strings.Builder
	noticeOut = &notice
	t.Cleanup(func() { noticeOut = os.Stderr })

	_, _, err := invokeSplit(t, "book", "window", "init", "--profile", p.Name, "--period", "day", "--grace", "2d", "--record-key", "ml-dsa-65")
	require.ErrorIs(t, err, cli.ErrInput)
	assert.NoFileExists(t, filepath.Join(p.Connection.Database, recordkey.File))
	assert.NoFileExists(t, filepath.Join(p.Connection.Database, recordkey.SeedFile))
	assert.Empty(t, notice.String(), "no notice for a store that was not created")

	_, _, err = invokeSplit(t, "book", "window", "init", "--profile", p.Name, "--period", "day", "--record-key", "ed25519")
	require.NoError(t, err)
}

// A store with a pre-book cll.jsonl is refused (`book migrate` first); the
// refused ML-DSA request leaves no key files, so the Ed25519 store is not
// switched to a key it never had.
func TestARefusedInitWithAnMLDSAKeyOnAnUnmigratedStoreLeavesNoKey(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	bookClock(t, day1)
	p, _ := bookProfile(t, "a")
	legacyLog(t, p, 1, 0, false)

	err := BookBackend{}.InitWithRecordKey(t.Context(), p, "ml-dsa-65")
	require.ErrorIs(t, err, cli.ErrInput)
	assert.NoFileExists(t, filepath.Join(p.Connection.Database, recordkey.File))
	assert.NoFileExists(t, filepath.Join(p.Connection.Database, recordkey.SeedFile))
}

// An init that names no key, in a directory a crashed ML-DSA init left its key
// in, says which key the store uses instead of making an ML-DSA store silently.
func TestAnInitWithoutTheFlagSaysWhichKeyAnExistingKeyFileMakesItUse(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	p, _ := bookProfile(t, "pq")
	_, err := recordkey.Create(p.Connection.Database)
	require.NoError(t, err)
	var notice strings.Builder
	noticeOut = &notice
	t.Cleanup(func() { noticeOut = os.Stderr })

	_, _, err = invokeSplit(t, "book", "window", "init", "--profile", p.Name, "--period", "day")
	require.NoError(t, err)
	assert.Contains(t, notice.String(), "signed with ML-DSA-65")
	assert.Contains(t, notice.String(), recordkey.File)
}

// An ML-DSA seed an interrupted init left is the key's: a failed init that
// reuses it does not delete it, and an Ed25519 request refuses rather than
// build a store whose key pair is incomplete.
func TestAnInterruptedInitsSeedIsKeptAndNeverMadeAnEd25519Store(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	p, _ := bookProfile(t, "pq")
	_, err := recordkey.Create(p.Connection.Database)
	require.NoError(t, err)
	require.NoError(t, os.Remove(filepath.Join(p.Connection.Database, recordkey.File)))

	err = BookBackend{}.InitWithRecordKey(t.Context(), p, "ed25519")
	require.ErrorIs(t, err, cli.ErrInput)
	assert.FileExists(t, filepath.Join(p.Connection.Database, recordkey.SeedFile))
	assert.Contains(t, err.Error(), "keep it", "the refusal never tells the holder to delete a private key")
	assert.NotContains(t, err.Error(), "remove the seed")

	_, _, err = invokeSplit(t, "book", "window", "init", "--profile", p.Name, "--period", "day", "--grace", "2d", "--record-key", "ml-dsa-65")
	require.ErrorIs(t, err, cli.ErrInput)
	assert.FileExists(t, filepath.Join(p.Connection.Database, recordkey.SeedFile), "a seed this run did not make is not removed")
}

// store init without --record-key (the core's Init) also says which key an
// existing key file gives the store.
func TestStoreInitWithoutTheFlagSaysWhichKeyAnExistingKeyFileGives(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	p, _ := bookProfile(t, "pq")
	_, err := recordkey.Create(p.Connection.Database)
	require.NoError(t, err)
	var notice strings.Builder
	noticeOut = &notice
	t.Cleanup(func() { noticeOut = os.Stderr })
	require.NoError(t, BookBackend{}.Init(t.Context(), p))
	assert.Contains(t, notice.String(), "signed with ML-DSA-65")
}

// A crash that left only the seed: an init that names no key refuses, and one
// that names ML-DSA finishes the key from that seed.
func TestAnInitOverAnOrphanSeedRefusesUntilTheKeyIsNamed(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	p, _ := bookProfile(t, "pq")
	_, err := recordkey.Create(p.Connection.Database)
	require.NoError(t, err)
	seed, err := os.ReadFile(filepath.Join(p.Connection.Database, recordkey.SeedFile))
	require.NoError(t, err)
	require.NoError(t, os.Remove(filepath.Join(p.Connection.Database, recordkey.File)))

	for _, args := range [][]string{{"store", "init"}, {"book", "window", "init"}} {
		_, _, err = invokeSplit(t, append(args, "--profile", p.Name)...)
		require.ErrorIs(t, err, cli.ErrInput, args)
		assert.Contains(t, err.Error(), "--record-key ml-dsa-65", args)
		assert.NoFileExists(t, shelfFile(p), args)
		assert.NoFileExists(t, filepath.Join(p.Connection.Database, "book", "log.jsonl"), args)
	}

	_, _, err = invokeSplit(t, "book", "window", "init", "--profile", p.Name, "--record-key", "ml-dsa-65")
	require.NoError(t, err)
	assert.FileExists(t, filepath.Join(p.Connection.Database, recordkey.File))
	kept, err := os.ReadFile(filepath.Join(p.Connection.Database, recordkey.SeedFile))
	require.NoError(t, err)
	assert.Equal(t, seed, kept)
	// The finished key is trusted like a new one, so the first write works.
	stored, err := cli.LoadProfile(p.Name)
	require.NoError(t, err)
	require.Len(t, stored.TrustedCOSEKeys, 1)
	_, err = appendOne(t, stored, "first")
	require.NoError(t, err)
}

// A store init that makes an ML-DSA key lists it in the profile, so the first
// write works, keeps what was listed, and `record-key export` writes the file
// --candidate-key-file takes. An Ed25519 store's profile is unchanged.
func TestInitTrustsTheKeyItMadeAndExportsIt(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	p, _ := bookProfile(t, "pq")
	listed := listAnotherCOSEKey(t, p)
	_, _, err := invokeSplit(t, "store", "init", "--profile", p.Name, "--record-key", "ml-dsa-65")
	require.NoError(t, err)
	stored, err := cli.LoadProfile(p.Name)
	require.NoError(t, err)
	require.Len(t, stored.TrustedCOSEKeys, 2)
	assert.Equal(t, listed, stored.TrustedCOSEKeys[0], "what was listed stays")
	_, err = appendOne(t, stored, "first")
	require.NoError(t, err)

	out := filepath.Join(t.TempDir(), "record-key.cbor")
	_, _, err = invokeSplit(t, "book", "record-key", "export", "--profile", p.Name, "--out", out)
	require.NoError(t, err)
	raw, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Equal(t, stored.TrustedCOSEKeys[1], hex.EncodeToString(raw))
	_, err = cosekey.Parse(raw)
	require.NoError(t, err)

	// A second init changes nothing.
	_, _, err = invokeSplit(t, "store", "init", "--profile", p.Name, "--record-key", "ml-dsa-65")
	require.NoError(t, err)
	again, err := cli.LoadProfile(p.Name)
	require.NoError(t, err)
	assert.Equal(t, stored.TrustedCOSEKeys, again.TrustedCOSEKeys)

	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	ed, _ := bookProfile(t, "ed")
	_, stderr, err := invokeSplit(t, "store", "init", "--profile", ed.Name)
	require.NoError(t, err)
	assert.NotContains(t, stderr, "ML-DSA")
	edStored, err := cli.LoadProfile(ed.Name)
	require.NoError(t, err)
	assert.Empty(t, edStored.TrustedCOSEKeys)
	_, _, err = invokeSplit(t, "book", "record-key", "export", "--profile", ed.Name, "--out", filepath.Join(t.TempDir(), "none"))
	require.ErrorIs(t, err, cli.ErrInput)
}

// listAnotherCOSEKey puts another store's record key in p's trusted_cose_keys
// and returns it.
func listAnotherCOSEKey(t *testing.T, p cli.Profile) string {
	t.Helper()
	dir := t.TempDir()
	_, err := recordkey.Create(dir)
	require.NoError(t, err)
	doc, err := recordKeyDoc(dir)
	require.NoError(t, err)
	p.TrustedCOSEKeys = []string{doc.COSEKey}
	require.NoError(t, cli.SaveProfile(p, true))
	return doc.COSEKey
}

// `book window init` adds its key beside what is listed, too.
func TestWindowInitKeepsTheListedKeys(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	p, _ := bookProfile(t, "pq")
	listed := listAnotherCOSEKey(t, p)
	_, _, err := invokeSplit(t, "book", "window", "init", "--profile", p.Name, "--period", "day", "--record-key", "ml-dsa-65")
	require.NoError(t, err)
	stored, err := cli.LoadProfile(p.Name)
	require.NoError(t, err)
	require.Len(t, stored.TrustedCOSEKeys, 2)
	assert.Equal(t, listed, stored.TrustedCOSEKeys[0])
}

// A record-key.json whose cose_key is not the key its public_key names is
// neither exported nor trusted.
func TestARecordKeyFileWithTwoDifferentKeysIsRefused(t *testing.T) {
	dir, other := t.TempDir(), t.TempDir()
	_, err := recordkey.Create(dir)
	require.NoError(t, err)
	_, err = recordkey.Create(other)
	require.NoError(t, err)
	doc, err := recordKeyDoc(dir)
	require.NoError(t, err)
	wrong, err := recordKeyDoc(other)
	require.NoError(t, err)
	doc.COSEKey = wrong.COSEKey
	data, err := json.Marshal(doc)
	require.NoError(t, err)
	require.NoError(t, os.Remove(filepath.Join(dir, recordkey.File)))
	require.NoError(t, os.WriteFile(filepath.Join(dir, recordkey.File), data, 0o600))
	_, err = recordKeyDoc(dir)
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, err.Error(), "cose_key is not the key")
}

// A revocation saved while an init is adding its key survives that save.
func TestInitKeepsAProfileChangeMadeWhileItAddsItsKey(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	p, _ := bookProfile(t, "pq")
	listAnotherCOSEKey(t, p)
	revoked := false
	beforeProfileRecheck = func() {
		if revoked {
			return
		}
		revoked = true
		changed, err := cli.LoadProfile(p.Name)
		require.NoError(t, err)
		changed.TrustedCOSEKeys = nil
		require.NoError(t, cli.SaveProfile(changed, true))
	}
	t.Cleanup(func() { beforeProfileRecheck = func() {} })
	_, _, err := invokeSplit(t, "store", "init", "--profile", p.Name, "--record-key", "ml-dsa-65")
	require.NoError(t, err)
	stored, err := cli.LoadProfile(p.Name)
	require.NoError(t, err)
	doc, err := recordKeyDoc(p.Connection.Database)
	require.NoError(t, err)
	assert.Equal(t, []string{doc.COSEKey}, stored.TrustedCOSEKeys, "the revoked key stays revoked")
}

// A deal profile's record key sits beside its database file.
func TestRecordKeyExportReadsBesideADealDatabase(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	p, _ := bookProfile(t, "pq")
	dir := t.TempDir()
	_, err := recordkey.Create(dir)
	require.NoError(t, err)
	p.Type, p.Connection.Database = "sqlite", filepath.Join(dir, "deal.db")
	require.NoError(t, cli.SaveProfile(p, true))
	out := filepath.Join(t.TempDir(), "record-key.cbor")
	_, _, err = invokeSplit(t, "book", "record-key", "export", "--profile", p.Name, "--out", out)
	require.NoError(t, err)
	assert.FileExists(t, out)
}
