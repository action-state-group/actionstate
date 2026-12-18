package deal

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// settingsFiles reads the two files a policy change writes.
func settingsFiles(t *testing.T) (settings, policy []byte) {
	t.Helper()
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	dir, err := shDir(p)
	require.NoError(t, err)
	settings, err = os.ReadFile(filepath.Join(dir, shSettingsFile))
	require.NoError(t, err)
	policy, err = os.ReadFile(filepath.Join(dir, shPolicyFile))
	if err != nil {
		require.ErrorIs(t, err, os.ErrNotExist)
	}
	return settings, policy
}

// invokeUntil runs the deal command tree with a deadline, as a command that
// waits behind a lock would be cancelled.
func invokeUntil(t *testing.T, d time.Duration, args ...string) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), d)
	defer cancel()
	c := testCommand()
	c.SetOut(&strings.Builder{})
	c.SetErr(&strings.Builder{})
	c.SetArgs(append([]string{"--profile", "deal", "deal"}, args...))
	return c.ExecuteContext(ctx)
}

// Every writer of the standard-history settings waits for the deal store's
// writer lock, the one `tick`, `respond` and `card` hold in a session
// (evidencebook#1602): while a session holds it, none of them changes a file,
// and once it is released each does.
func TestStandardHistorySettingsWritersWaitForTheStoreLock(t *testing.T) {
	dealFixture(t)
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	dealRun(t, "standard-history", "policy", "--months", "6")
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	settings0, policy0 := settingsFiles(t)

	writers := map[string][]string{
		"policy":          {"standard-history", "policy", "--months", "9"},
		"declare":         {"standard-history", "declare", "--holder-kind", "node", "--no-answer"},
		"rules-verdict":   {"rules-verdict", "policy", "--share"},
		"policy (--all)":  {"standard-history", "policy", "--all"},
		"declare (again)": {"standard-history", "declare", "--holder-kind", "node", "--answer"},
	}
	s, err := openDealSession(t.Context(), p)
	require.NoError(t, err)
	for name, args := range writers {
		err := invokeUntil(t, 150*time.Millisecond, args...)
		require.ErrorIs(t, err, context.DeadlineExceeded, name)
		settings, policy := settingsFiles(t)
		assert.Equal(t, settings0, settings, name+": the settings are untouched under the lock")
		assert.Equal(t, policy0, policy, name+": the policy is untouched under the lock")
	}
	require.NoError(t, s.close())

	out := dealRun(t, "standard-history", "policy", "--months", "9")
	assert.NotNil(t, out["window"])
	// (The test clock is fixed, so the change time itself reads the same.)
	_, policy := settingsFiles(t)
	assert.NotEqual(t, policy0, policy, "the policy changed once the lock was free")
	dealRun(t, "rules-verdict", "policy", "--share")
}

// The change time and the policy are one critical section: a tick cannot
// take the lock between the two writes.
func TestPolicyKeepsTheLockBetweenItsTwoWrites(t *testing.T) {
	dealFixture(t)
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	dealRun(t, "standard-history", "policy", "--months", "3")
	_, before := settingsFiles(t)
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	var ran bool
	var midPolicy []byte
	var tryErr error
	shBetweenPolicyWrites = func() {
		ran = true
		_, midPolicy = settingsFiles(t)
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()
		dbPath, err := filepath.Abs(p.Connection.Database)
		require.NoError(t, err)
		unlock, err := lockDealStoreCtx(ctx, dbPath)
		if err == nil {
			_ = unlock()
		}
		tryErr = err
	}
	t.Cleanup(func() { shBetweenPolicyWrites = nil })
	dealRun(t, "standard-history", "policy", "--months", "7")
	require.True(t, ran, "the hook ran between the two writes")
	assert.Equal(t, before, midPolicy, "between the two writes the window is still the old one")
	_, after := settingsFiles(t)
	assert.NotEqual(t, before, after)
	assert.ErrorIs(t, tryErr, context.DeadlineExceeded, "the store lock was free between the change-time write and the policy write")
}

// A command whose context has ended takes no lock even when it is free.
func TestStoreLockWaitTakesNoLockOnceCancelled(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "deal.db")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := lockDealStoreCtx(ctx, dbPath)
	require.ErrorIs(t, err, context.Canceled)
	unlock, err := lockDealStoreCtx(t.Context(), dbPath)
	require.NoError(t, err, "the cancelled attempt left no lock behind")
	require.NoError(t, unlock())
}
