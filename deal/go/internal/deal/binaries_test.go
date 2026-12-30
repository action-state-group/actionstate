package deal

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/internal/plugin/testtmp"
)

// checkPluginDir is deal/go/checkplugin, the check-plugin schemas and vectors, found from this file's own path.
var checkPluginDir = sync.OnceValue(func() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		panic("runtime.Caller: no file for checkPluginDir")
	}
	return filepath.Join(filepath.Dir(file), "..", "..", "checkplugin")
})

// installed is capsulectl with the deal plugin installed, as an operator has
// it: the core binary in dir, and capsulectl-deal in
// dir/plugins, a trusted plugin root. They are built once per test binary.
var installed struct {
	once sync.Once
	dir  string
	err  error
	out  string
}

// installedCapsulectl builds the binaries once and returns the directory
// holding capsulectl. It points CAPSULECTL_PLUGIN_ROOTS at the plugins, so a
// capsulectl the test runs finds them.
func installedCapsulectl(t *testing.T) string {
	t.Helper()
	dir, err := buildInstalled()
	require.NoError(t, err, installed.out)
	t.Setenv("CAPSULECTL_PLUGIN_ROOTS", filepath.Join(dir, "plugins"))
	return dir
}

// onceAQueue builds the program name at path. go-test-queue.sh runs the package in many batch processes and names a
// folder of its own in CAPSULE_TEST_BIN_CACHE: the first process that needs a program leaves it there and the others
// copy it, instead of each linking it again (actionstate#2699). name tells apart builds with different flags.
func onceAQueue(name, path string, build func(out string) ([]byte, error)) ([]byte, error) {
	cache := os.Getenv("CAPSULE_TEST_BIN_CACHE")
	if cache == "" {
		return build(path)
	}
	shared := filepath.Join(cache, name)
	data, err := os.ReadFile(shared)
	if err != nil {
		// Built beside its name and renamed, so no process reads a half-written program.
		part := fmt.Sprintf("%s.%d", shared, os.Getpid())
		if out, err := build(part); err != nil {
			return out, err
		}
		if err := os.Rename(part, shared); err != nil {
			return nil, err
		}
		if data, err = os.ReadFile(shared); err != nil {
			return nil, err
		}
	}
	// A copy, so a test that changes its program changes no other process's.
	return nil, os.WriteFile(path, data, 0o700)
}

// buildInstalled builds the core and the deal plugin once per test run.
func buildInstalled() (string, error) {
	installed.once.Do(func() {
		installed.dir, installed.err = testtmp.MkdirTemp("capsulectl-bin-")
		if installed.err != nil {
			return
		}
		plugins := filepath.Join(installed.dir, "plugins")
		if installed.err = os.Mkdir(plugins, 0o700); installed.err != nil {
			return
		}
		for path, pkg := range map[string]string{
			filepath.Join(installed.dir, "capsulectl"): "github.com/action-state-group/capsule-evidence/capsulectl/cmd/capsulectl",
			filepath.Join(plugins, "capsulectl-deal"):  "github.com/action-state-group/actionstate/deal/go/cmd/capsulectl-deal",
			// presentation build is a plugin since capsule-cli#719.
			filepath.Join(plugins, "capsulectl-presentation"): "github.com/action-state-group/actionstate/internal/plugin/cmd/capsulectl-presentation",
		} {
			// One stamp for the core and the plugins, as a release build gives them:
			// a plugin built for another core version is warned about on every run.
			out, err := linkedOnceAQueue("installed-"+filepath.Base(path), path, func(to string) ([]byte, error) {
				return testtmp.Exec("go", "build", "-ldflags", "-X github.com/action-state-group/capsule-evidence/capsulectl/cli.CLIVersion=v0.0.0-test", "-o", to, pkg)
			})
			if err != nil {
				installed.err, installed.out = err, string(out)
				return
			}
		}
	})
	return installed.dir, installed.err
}

// linkProgram is os.Link, named so a test can make it fail as a link across file systems does.
var linkProgram = os.Link

// linkedOnceAQueue is onceAQueue for a program no test changes. Where go-test-queue.sh names a folder in
// CAPSULE_TEST_BIN_LINKS (on the RAM disk that holds the test files), one read-only copy stays there and each process
// hard-links it: a copy a process filled that disk (actionstate#4365). Without the folder, or when the link fails, the
// process gets its own copy.
func linkedOnceAQueue(name, path string, build func(out string) ([]byte, error)) (out []byte, err error) {
	links := os.Getenv("CAPSULE_TEST_BIN_LINKS")
	if links == "" {
		return onceAQueue(name, path, build)
	}
	kept := filepath.Join(links, name)
	// Held so one process at a time writes the kept copy: several at once would be the copies again.
	unlock, err := lockDealStore(kept)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, unlock()) }()
	if _, err := os.Stat(kept); err != nil {
		part := kept + ".part"
		// A process killed here left a part, read-only if it got that far: no write would replace it.
		if err := os.Remove(part); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if out, err := onceAQueue(name, part, build); err != nil {
			return out, err
		}
		// Kept under its own name only once it is read-only.
		if err := os.Chmod(part, 0o500); err != nil {
			return nil, err
		}
		if err := os.Rename(part, kept); err != nil {
			return nil, err
		}
	}
	if linkProgram(kept, path) == nil {
		return nil, nil
	}
	data, err := os.ReadFile(kept)
	if err != nil {
		return nil, err
	}
	return nil, os.WriteFile(path, data, 0o700)
}

// builtPluginVerify is selfVerifyBinary in tests: a page's verify run is the
// built plugin's, not the test binary's (which would run the tests).
func builtPluginVerify() (string, error) {
	dir, err := buildInstalled()
	if err != nil {
		return "", fmt.Errorf("%w: %s", err, installed.out)
	}
	return filepath.Join(dir, "plugins", "capsulectl-deal"), nil
}

func TestOnceAQueueBuildsOnce(t *testing.T) {
	builds := 0
	build := func(to string) ([]byte, error) {
		builds++
		return nil, os.WriteFile(to, []byte("program"), 0o700)
	}
	t.Setenv("CAPSULE_TEST_BIN_CACHE", t.TempDir())
	// Two processes of one queue, each with its own folder.
	for range 2 {
		path := filepath.Join(t.TempDir(), "prog")
		_, err := onceAQueue("prog", path, build)
		require.NoError(t, err)
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		require.Equal(t, "program", string(data))
		// Changed in place, as a tampering test would: the next process's program must not change with it.
		require.NoError(t, os.WriteFile(path, []byte("changed"), 0o700))
	}
	require.Equal(t, 1, builds)

	// A failed build is returned with its output and leaves nothing for the next process to copy.
	out, err := onceAQueue("broken", filepath.Join(t.TempDir(), "broken"), func(string) ([]byte, error) {
		return []byte("said why"), os.ErrInvalid
	})
	require.ErrorIs(t, err, os.ErrInvalid)
	require.Equal(t, "said why", string(out))
	_, err = os.Stat(filepath.Join(os.Getenv("CAPSULE_TEST_BIN_CACHE"), "broken"))
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestLinkedOnceAQueueKeepsOneReadOnlyCopy(t *testing.T) {
	builds := 0
	build := func(to string) ([]byte, error) {
		builds++
		return nil, os.WriteFile(to, []byte("program"), 0o700)
	}
	t.Setenv("CAPSULE_TEST_BIN_CACHE", t.TempDir())
	links := t.TempDir()
	// Each call is another process of the queue, with its own folder.
	install := func() (string, os.FileInfo) {
		path := filepath.Join(t.TempDir(), "prog")
		_, err := linkedOnceAQueue("prog", path, build)
		require.NoError(t, err)
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		require.Equal(t, "program", string(data))
		info, err := os.Stat(path)
		require.NoError(t, err)
		return path, info
	}

	t.Setenv("CAPSULE_TEST_BIN_LINKS", links)
	_, first := install()
	_, second := install()
	require.True(t, os.SameFile(first, second), "the two processes hold one file")
	require.Equal(t, os.FileMode(0o500), second.Mode().Perm(), "a test that writes the shared program fails")

	was := linkProgram
	linkProgram = func(string, string) error { return errors.New("cross-device link") }
	t.Cleanup(func() { linkProgram = was })
	path, copied := install()
	require.False(t, os.SameFile(first, copied))
	require.Equal(t, os.FileMode(0o700), copied.Mode().Perm())
	require.NoError(t, os.WriteFile(path, []byte("changed"), 0o700))
	data, err := os.ReadFile(filepath.Join(links, "prog"))
	require.NoError(t, err)
	require.Equal(t, "program", string(data))
	linkProgram = was

	t.Setenv("CAPSULE_TEST_BIN_LINKS", "")
	_, own := install()
	require.False(t, os.SameFile(first, own), "without the folder each process has its copy")
	require.Equal(t, 1, builds)
}

// Processes of one queue start together; a lock held per open file serialises goroutines as it does processes.
func TestLinkedOnceAQueueAtOnceAndAfterAKill(t *testing.T) {
	t.Setenv("CAPSULE_TEST_BIN_CACHE", t.TempDir())
	links := t.TempDir()
	t.Setenv("CAPSULE_TEST_BIN_LINKS", links)
	// What a process killed between chmod and rename leaves.
	require.NoError(t, os.WriteFile(filepath.Join(links, "prog.part"), []byte("half"), 0o500))

	var builds atomic.Int32
	build := func(to string) ([]byte, error) {
		builds.Add(1)
		return nil, os.WriteFile(to, []byte("program"), 0o700)
	}
	paths := make([]string, 8)
	for i := range paths {
		paths[i] = filepath.Join(t.TempDir(), "prog")
	}
	errs := make([]error, len(paths))
	var all sync.WaitGroup
	for i, path := range paths {
		all.Go(func() { _, errs[i] = linkedOnceAQueue("prog", path, build) })
	}
	all.Wait()

	require.Equal(t, int32(1), builds.Load())
	kept, err := os.Stat(filepath.Join(links, "prog"))
	require.NoError(t, err)
	for i, path := range paths {
		require.NoError(t, errs[i])
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		require.Equal(t, "program", string(data))
		info, err := os.Stat(path)
		require.NoError(t, err)
		require.True(t, os.SameFile(kept, info))
	}
}
