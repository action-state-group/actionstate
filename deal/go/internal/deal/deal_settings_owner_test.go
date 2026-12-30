package deal

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// sharedDirProfile saves a second profile, "other", whose database is another
// file in the directory of the profile "deal" (what a hand-made profile over
// capsule-cli's profile command can do; deal init never does), and returns it.
func sharedDirProfile(t *testing.T, dir, file string) cli.Profile {
	t.Helper()
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	p.Name = "other"
	p.Connection.Database = filepath.Join(dir, file)
	require.NoError(t, os.WriteFile(p.Connection.Database, nil, 0o600))
	require.NoError(t, cli.SaveProfile(p, false))
	return p
}

func dirBytes(t *testing.T, dir string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	out := map[string]string{}
	for _, e := range entries {
		if e.Type().IsRegular() && e.Name() != "deal.db" && e.Name() != "other.db" {
			b, err := os.ReadFile(filepath.Join(dir, e.Name()))
			require.NoError(t, err)
			out[e.Name()] = string(b)
		}
	}
	return out
}

// A second database in a directory whose History card settings another
// database owns is refused on every entry point, with a message naming the
// directory and the owner, and the settings are left as they were
// (evidencebook#1608).
func TestASecondDatabaseInASettingsDirectoryIsRefused(t *testing.T) {
	dir := dealFixture(t)
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	dealRun(t, "standard-history", "policy", "--months", "6")
	sharedDirProfile(t, dir, "other.db")
	before := dirBytes(t, dir)
	require.Contains(t, before, shOwnerFile)

	for name, args := range map[string][]string{
		"declare":       {"standard-history", "declare", "--holder-kind", "person"},
		"policy":        {"standard-history", "policy", "--months", "9"},
		"policy --all":  {"standard-history", "policy", "--all"},
		"rules-verdict": {"rules-verdict", "policy", "--share"},
		"read policy":   {"standard-history", "policy"},
		"card":          {"standard-history", "card", "--out", filepath.Join(t.TempDir(), "card")},
	} {
		_, err := invoke(t, "", append([]string{"--profile", "other", "deal"}, args...)...)
		require.Error(t, err, name)
		assert.ErrorIs(t, err, cli.ErrInput, name)
		assert.Contains(t, err.Error(), dir, name)
		assert.Contains(t, err.Error(), filepath.Join(dir, "deal.db"), name)
		assert.NotContains(t, err.Error(), "remove", name)
	}
	p, err := cli.LoadProfile("other")
	require.NoError(t, err)
	_, err = openDealSession(t.Context(), p)
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Equal(t, before, dirBytes(t, dir), "a refusal changes no settings file")

	// The owner still works, and is not asked anything new.
	dealRun(t, "standard-history", "policy", "--months", "7")
}

// One database per directory is unchanged: its first settings write claims the
// directory, a store from before the owner file works until then, and a
// database with another file name is the owner of its own directory.
func TestOneDatabasePerSettingsDirectoryIsUnchanged(t *testing.T) {
	dir := dealFixture(t)
	// A store from before the owner file: settings, no owner (deal init claims
	// its directory now, so the claim is taken away).
	require.NoError(t, os.Remove(filepath.Join(dir, shOwnerFile)))
	require.NoError(t, os.WriteFile(filepath.Join(dir, shSettingsFile), []byte(`{"holder_kind":"node"}`), 0o600))
	_, err := os.Lstat(filepath.Join(dir, shOwnerFile))
	require.ErrorIs(t, err, os.ErrNotExist)
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	s, declared, err := readSHSettings(p)
	require.NoError(t, err)
	assert.True(t, declared)
	assert.Equal(t, "node", s.HolderKind)
	require.NoError(t, checkSHOwner(p))
	_, err = os.Lstat(filepath.Join(dir, shOwnerFile))
	require.ErrorIs(t, err, os.ErrNotExist, "a read claims nothing")

	dealRun(t, "standard-history", "policy", "--months", "5")
	owner, err := os.ReadFile(filepath.Join(dir, shOwnerFile))
	require.NoError(t, err)
	assert.Equal(t, "deal.db\n", string(owner))
	dealRun(t, "standard-history", "policy", "--months", "4")

	// A database with another file name, alone in its directory.
	solo := t.TempDir()
	var q cli.Profile
	q.Connection.Database = filepath.Join(solo, "orders.sqlite")
	_, err = shOwnerDir(q, true)
	require.NoError(t, err)
	_, err = shOwnerDir(q, true)
	require.NoError(t, err, "the owner claims again")
}

// Claims race: the same database claiming twice at once publishes one owner
// and both continue; two databases claiming at once leave one owner and one
// refusal.
func TestConcurrentClaimsOfASettingsDirectory(t *testing.T) {
	run := func(files ...string) []error {
		dir := t.TempDir()
		errs := make([]error, len(files))
		var wg sync.WaitGroup
		for i, f := range files {
			require.NoError(t, os.WriteFile(filepath.Join(dir, f), nil, 0o600))
			wg.Add(1)
			go func() {
				defer wg.Done()
				var p cli.Profile
				p.Connection.Database = filepath.Join(dir, f)
				_, errs[i] = shOwnerDir(p, true)
			}()
		}
		wg.Wait()
		return errs
	}
	for range 20 {
		for _, err := range run("a.db", "a.db", "a.db") {
			require.NoError(t, err)
		}
		errs := run("a.db", "b.db")
		assert.True(t, (errs[0] == nil) != (errs[1] == nil), "one claims, the other is refused: %v", errs)
	}
}

// An owner file that is there but does not open for a moment (seen on HFS+
// disks, actionstate#4433) is read again, and never claimed twice.
func TestAnOwnerFileThatDoesNotOpenAtOnceIsReadAgain(t *testing.T) {
	for name, tc := range map[string]struct {
		held    string // the owner already there, "" for none
		claim   bool
		missing int   // how many reads say "does not exist"
		fail    error // what every read says instead
		reads   int
		refused string
		after   string // the owner file afterwards
	}{
		"a free directory":            {claim: true, missing: 1, reads: 2, after: "a.db\n"},
		"a free one, slow to open":    {claim: true, missing: 5, reads: 6, after: "a.db\n"},
		"the same owner":              {held: "a.db", claim: true, missing: 3, reads: 4, after: "a.db\n"},
		"another owner":               {held: "b.db", claim: true, missing: 3, reads: 4, refused: "belong to another deal database", after: "b.db\n"},
		"never opens":                 {held: "a.db", claim: true, missing: 99, reads: 6, refused: "(unreadable)", after: "a.db\n"},
		"a read that claims nothing":  {missing: 99, reads: 1},
		"another error, returned now": {held: "a.db", claim: true, fail: os.ErrPermission, reads: 1, refused: "permission denied", after: "a.db\n"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			for _, db := range []string{"a.db", "b.db"} {
				require.NoError(t, os.WriteFile(filepath.Join(dir, db), nil, 0o600))
			}
			path := filepath.Join(dir, shOwnerFile)
			if tc.held != "" {
				require.NoError(t, os.WriteFile(path, []byte(tc.held+"\n"), 0o600))
			}
			var p cli.Profile
			p.Connection.Database = filepath.Join(dir, "a.db")
			reads, claims, began := 0, 0, time.Now()
			_, err := shOwnerDirWith(p, tc.claim, func(path string) ([]byte, error) {
				reads++
				if tc.fail != nil {
					return nil, tc.fail
				}
				if reads <= tc.missing {
					return nil, os.ErrNotExist
				}
				return readSetting(path)
			}, func(path, db string) error {
				claims++
				return cli.AtomicFile(path, []byte(db+"\n"), false)
			})
			took := time.Since(began)
			if tc.refused == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, tc.refused)
			}
			assert.Equal(t, tc.reads, reads)
			var waits time.Duration
			for _, wait := range ownerRereads[:reads-1] {
				waits += wait
			}
			assert.GreaterOrEqual(t, took, waits, "the reads did not wait for one another")
			assert.Equal(t, tc.claim && tc.fail == nil, claims == 1, "claimed %d times", claims)
			assert.LessOrEqual(t, claims, 1)
			after, err := os.ReadFile(path)
			if tc.after == "" {
				require.ErrorIs(t, err, os.ErrNotExist)
			}
			assert.Equal(t, tc.after, string(after))
		})
	}
}

// deal init refuses a directory whose settings another database owns before it
// writes a seed, a profile or a database.
func TestDealInitRefusesADirectoryWhoseSettingsAnotherDatabaseOwns(t *testing.T) {
	dealTestEnv(t, t.TempDir())
	dir := filepath.Join(t.TempDir(), "deal")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, shOwnerFile), []byte("elsewhere.db\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "elsewhere.db"), nil, 0o600))
	before := dirBytes(t, dir)
	out, err := invoke(t, "", "deal", "init", "--profile", "deal", "--dir", dir, "--no-witness")
	require.Error(t, err, out)
	assert.Contains(t, err.Error(), "elsewhere.db")
	assert.Equal(t, before, dirBytes(t, dir))
	_, err = os.Lstat(filepath.Join(dir, "deal.db"))
	require.ErrorIs(t, err, os.ErrNotExist)
	_, err = cli.LoadProfile("deal")
	require.Error(t, err, "no profile was saved")
}

// The owner survives a move of the directory, and a directory whose owner
// database is gone passes to the next writer; a read refuses nothing then.
func TestASettingsDirectoryFollowsItsOwnerAcrossAMove(t *testing.T) {
	dir := dealFixture(t)
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	moved := filepath.Join(t.TempDir(), "moved")
	require.NoError(t, os.Rename(dir, moved))
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	p.Connection.Database = filepath.Join(moved, "deal.db")
	require.NoError(t, cli.SaveProfile(p, true))
	dealRun(t, "standard-history", "policy", "--months", "5")

	// The owner's database is gone: another database takes the directory.
	other := sharedDirProfile(t, moved, "other.db")
	require.NoError(t, os.Remove(filepath.Join(moved, "deal.db")))
	require.NoError(t, checkSHOwner(other), "a read refuses nothing while the owner is gone")
	_, err = invoke(t, "", "--profile", "other", "deal", "standard-history", "policy", "--months", "8")
	require.NoError(t, err)
	owner, err := os.ReadFile(filepath.Join(moved, shOwnerFile))
	require.NoError(t, err)
	assert.Equal(t, "other.db\n", string(owner))
}

// Databases taking over a directory whose owner is gone at once: one takes it,
// the others are refused or find it taken by themselves.
func TestConcurrentTakeoversOfASettingsDirectory(t *testing.T) {
	for range 20 {
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, shOwnerFile), []byte("gone.db\n"), 0o600))
		names := []string{"b.db", "c.db", "d.db"}
		errs := make([]error, len(names))
		var wg sync.WaitGroup
		for i, f := range names {
			require.NoError(t, os.WriteFile(filepath.Join(dir, f), nil, 0o600))
			wg.Add(1)
			go func() {
				defer wg.Done()
				var p cli.Profile
				p.Connection.Database = filepath.Join(dir, f)
				_, errs[i] = shOwnerDir(p, true)
			}()
		}
		wg.Wait()
		ok := 0
		for _, err := range errs {
			if err == nil {
				ok++
			}
		}
		assert.Equal(t, 1, ok, "exactly one database takes the directory: %v", errs)
	}
}

// A name with surrounding spaces is the owner it is: the owner file is not trimmed.
func TestAnOwnerNameWithSpacesIsKept(t *testing.T) {
	dir := t.TempDir()
	var a, b cli.Profile
	a.Connection.Database = filepath.Join(dir, " a.db")
	b.Connection.Database = filepath.Join(dir, "b.db")
	require.NoError(t, os.WriteFile(a.Connection.Database, nil, 0o600))
	require.NoError(t, os.WriteFile(b.Connection.Database, nil, 0o600))
	_, err := shOwnerDir(a, true)
	require.NoError(t, err)
	_, err = shOwnerDir(b, true)
	require.ErrorIs(t, err, cli.ErrInput)
}

// A read-only open (deal list) refuses a database that does not own the directory.
func TestAReadOnlyOpenRefusesANonOwner(t *testing.T) {
	dir := dealFixture(t)
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	other := sharedDirProfile(t, dir, "other.db")
	_, err := openDealStoreRead(t.Context(), other)
	require.ErrorIs(t, err, cli.ErrInput)
}

// A database named like the owner file keeps working: it has no owner record;
// a profile pointed at the owner file itself is refused.
func TestADatabaseNamedLikeTheOwnerFileKeepsWorking(t *testing.T) {
	var p cli.Profile
	p.Connection.Database = filepath.Join(t.TempDir(), shOwnerFile)
	require.NoError(t, os.WriteFile(p.Connection.Database, []byte("SQLite format 3\x00"), 0o600))
	require.NoError(t, checkSHOwner(p))
	_, err := shOwnerDir(p, true)
	require.NoError(t, err)

	dir := dealFixture(t)
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	var marker cli.Profile
	marker.Connection.Database = filepath.Join(dir, shOwnerFile)
	require.Error(t, checkSHOwner(marker), "the owner file is not a database")
}

// deal init owns its directory from the start.
func TestDealInitClaimsItsDirectory(t *testing.T) {
	dir := dealFixture(t)
	owner, err := os.ReadFile(filepath.Join(dir, shOwnerFile))
	require.NoError(t, err)
	assert.Equal(t, "deal.db\n", string(owner))
}
