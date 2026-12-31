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

// buildInstalled builds the core and the deal plugin once per test run. Where go-test-queue.sh names a folder in
// CAPSULE_TEST_BIN_SHARED (on the RAM disk that holds the test files), every process runs the programs there: a copy a
// process filled that disk (actionstate#4365). They run by one path, not by a link each: macOS kills a program now and
// then (9 of 3549 runs) while other hard links to its file come and go, and the core reads a symbolic link as the file
// it names, outside the process's plugin root (actionstate#4486). No test writes into the folder.
func buildInstalled() (string, error) {
	installed.once.Do(func() {
		shared := os.Getenv("CAPSULE_TEST_BIN_SHARED")
		if shared != "" {
			installed.dir = filepath.Join(shared, "installed")
		} else if installed.dir, installed.err = testtmp.MkdirTemp("capsulectl-bin-"); installed.err != nil {
			return
		}
		plugins := filepath.Join(installed.dir, "plugins")
		if installed.err = os.MkdirAll(plugins, 0o700); installed.err != nil {
			return
		}
		for path, pkg := range map[string]string{
			filepath.Join(installed.dir, "capsulectl"): "github.com/action-state-group/capsule-evidence/capsulectl/cmd/capsulectl",
			filepath.Join(plugins, "capsulectl-deal"):  "github.com/action-state-group/actionstate/deal/go/cmd/capsulectl-deal",
			// presentation build is a plugin since capsule-cli#719.
			filepath.Join(plugins, "capsulectl-presentation"): "github.com/action-state-group/actionstate/internal/plugin/cmd/capsulectl-presentation",
		} {
			name := "installed-" + filepath.Base(path)
			// One stamp for the core and the plugins, as a release build gives them:
			// a plugin built for another core version is warned about on every run.
			build := func(to string) ([]byte, error) {
				return testtmp.Exec("go", "build", "-ldflags", "-X github.com/action-state-group/capsule-evidence/capsulectl/cli.CLIVersion=v0.0.0-test", "-o", to, pkg)
			}
			var out []byte
			if shared != "" {
				out, installed.err = sharedInAQueue(filepath.Join(shared, name), path, build)
			} else {
				out, installed.err = onceAQueue(name, path, build)
			}
			if installed.err != nil {
				installed.out = string(out)
				return
			}
		}
	})
	return installed.dir, installed.err
}

// sharedInAQueue puts a program no test changes at path, read-only, unless a process of the queue already did. work
// names the lock and the unfinished file, which stand outside the plugin folder.
func sharedInAQueue(work, path string, build func(out string) ([]byte, error)) (out []byte, err error) {
	// Held so one process at a time writes the program: several at once would be the copies again.
	unlock, err := lockDealStore(work)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, unlock()) }()
	if _, err := os.Stat(path); err == nil {
		return nil, nil
	}
	part := work + ".part"
	// A process killed here left a part, read-only if it got that far: no write would replace it.
	if err := os.Remove(part); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if out, err := onceAQueue(filepath.Base(work), part, build); err != nil {
		return out, err
	}
	// Under its own name only once it is read-only.
	if err := os.Chmod(part, 0o500); err != nil {
		return nil, err
	}
	return nil, os.Rename(part, path)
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

// Processes of one queue start together; a lock held per open file serialises goroutines as it does processes.
func TestSharedInAQueueAtOnceAndAfterAKill(t *testing.T) {
	t.Setenv("CAPSULE_TEST_BIN_CACHE", t.TempDir())
	shared := t.TempDir()
	work, path := filepath.Join(shared, "prog"), filepath.Join(t.TempDir(), "prog")
	// What a process killed between chmod and rename leaves.
	require.NoError(t, os.WriteFile(work+".part", []byte("half"), 0o500))

	var builds atomic.Int32
	build := func(to string) ([]byte, error) {
		builds.Add(1)
		return nil, os.WriteFile(to, []byte("program"), 0o700)
	}
	errs := make([]error, 8)
	infos := make([]os.FileInfo, len(errs))
	var all sync.WaitGroup
	for i := range errs {
		all.Go(func() {
			if _, errs[i] = sharedInAQueue(work, path, build); errs[i] == nil {
				infos[i], errs[i] = os.Stat(path)
			}
		})
	}
	all.Wait()

	require.Equal(t, int32(1), builds.Load())
	for i := range errs {
		require.NoError(t, errs[i])
		require.True(t, os.SameFile(infos[0], infos[i]), "every process runs one file, which is never replaced")
	}
	require.Equal(t, os.FileMode(0o500), infos[0].Mode().Perm(), "a test that writes the shared program fails")
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "program", string(data))
	require.NoFileExists(t, work+".part")
}

// A build that fails leaves no program behind, and the next process builds again.
func TestSharedInAQueueAfterAFailedBuild(t *testing.T) {
	t.Setenv("CAPSULE_TEST_BIN_CACHE", t.TempDir())
	work, path := filepath.Join(t.TempDir(), "prog"), filepath.Join(t.TempDir(), "prog")
	out, err := sharedInAQueue(work, path, func(string) ([]byte, error) { return []byte("why"), errors.New("no build") })
	require.ErrorContains(t, err, "no build")
	require.Equal(t, "why", string(out))
	require.NoFileExists(t, path)
	_, err = sharedInAQueue(work, path, func(to string) ([]byte, error) { return nil, os.WriteFile(to, []byte("program"), 0o700) })
	require.NoError(t, err)
	require.FileExists(t, path)
}

// A stub checker never stands beside the built plugins, the second of one test either.
func TestStubCheckersStayOutOfTheBuiltPluginsFolder(t *testing.T) {
	plugins := filepath.Join(installedCapsulectl(t), "plugins")
	one, two := stubChecker(t, "one", ""), stubChecker(t, "two", "")
	require.NotEqual(t, plugins, filepath.Dir(one))
	require.Equal(t, filepath.Dir(one), filepath.Dir(two))
	require.Equal(t, filepath.Dir(one)+string(os.PathListSeparator)+plugins, os.Getenv("CAPSULECTL_PLUGIN_ROOTS"))
}
