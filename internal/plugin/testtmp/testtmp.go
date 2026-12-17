// Package testtmp removes the temp folder a test binary makes. Tests of this
// module build binaries and stores under $TMPDIR; a package's TestMain runs
// its tests through Run, which points TMPDIR at one folder of its own, so every
// folder the tests make (t.TempDir included) is inside it, and removes that
// folder when the tests end, fail, or are interrupted by SIGINT or SIGTERM. It
// never removes a folder it did not create.
//
// What it cannot cover: the -timeout panic, a panic in a test's own goroutine
// and SIGKILL end the process without running any Go code.
package testtmp

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"sync"
	"syscall"
)

// KeepEnv, when set to a non-empty value, keeps the folder and prints its path
// to stderr.
const KeepEnv = "CAPSULECTL_TEST_KEEP_TMP"

var (
	mu      sync.Mutex
	root    string
	rootErr error
	cleaned bool
	// done closes when the first Cleanup has finished removing, so a second
	// caller (the signal handler and the end of the run can race) returns
	// only once the folder is gone.
	done = make(chan struct{})
	// hooks run before the folder is removed, for a process that writes into
	// it and that Exec does not run (a browser in its own process group).
	hooks    = map[int]func(){}
	nextHook int
	// running holds the commands Exec started, so Cleanup waits for them to
	// exit before it removes the folder they write into.
	running   sync.WaitGroup
	ctx, stop = context.WithCancel(context.Background())
)

// tempRoot makes the folder once and points TMPDIR at it, so a later
// os.MkdirTemp, t.TempDir or child process puts its folders there.
func tempRoot() (string, error) {
	mu.Lock()
	defer mu.Unlock()
	if cleaned {
		return "", fmt.Errorf("testtmp: the test run is over")
	}
	if root == "" && rootErr == nil {
		root, rootErr = os.MkdirTemp("", "capsulectl-test-")
		if rootErr == nil {
			rootErr = os.Setenv("TMPDIR", root)
		}
	}
	return root, rootErr
}

// MkdirTemp is os.MkdirTemp inside the folder Cleanup removes.
func MkdirTemp(pattern string) (string, error) {
	dir, err := tempRoot()
	if err != nil {
		return "", err
	}
	return os.MkdirTemp(dir, pattern)
}

// Exec runs the command and returns its combined output. Cleanup kills it
// and waits for it before removing the folder.
func Exec(name string, args ...string) ([]byte, error) {
	mu.Lock()
	if cleaned {
		mu.Unlock()
		return nil, fmt.Errorf("testtmp: %s: the test run is over", name)
	}
	running.Add(1)
	mu.Unlock()
	defer running.Done()
	return exec.CommandContext(ctx, name, args...).CombinedOutput()
}

// OnCleanup registers f to run, once, before Cleanup removes the folder, after
// the commands Exec started have been stopped. It returns a function that
// withdraws f: call it once f's subject has been stopped by other means, so f
// never acts on a process id that has been reused. After Cleanup has begun,
// f is not run.
func OnCleanup(f func()) (withdraw func()) {
	mu.Lock()
	defer mu.Unlock()
	if cleaned {
		return func() {}
	}
	id := nextHook
	nextHook++
	hooks[id] = f
	return func() {
		mu.Lock()
		defer mu.Unlock()
		delete(hooks, id)
	}
}

// Cleanup removes the folder, once; later calls wait for that removal.
func Cleanup() {
	mu.Lock()
	if cleaned {
		mu.Unlock()
		<-done
		return
	}
	cleaned = true
	made := root
	before := hooks
	hooks = nil
	mu.Unlock()
	defer close(done)
	stop()
	running.Wait()
	for _, f := range before {
		f()
	}
	if made == "" {
		return
	}
	if os.Getenv(KeepEnv) != "" {
		fmt.Fprintf(os.Stderr, "testtmp: kept %s\n", made)
		return
	}
	_ = os.RemoveAll(made)
}

// Main is what testing.M offers.
type Main interface{ Run() int }

// Run makes the folder, runs the tests, then Cleanup, and returns the exit
// code for os.Exit. A SIGINT or SIGTERM during the run cleans up and exits 130
// or 143.
func Run(m Main) int {
	if _, err := tempRoot(); err != nil {
		panic(err)
	}
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)
	go func() {
		sig := <-sigs
		Cleanup()
		if sig == os.Interrupt {
			os.Exit(130)
		}
		os.Exit(143)
	}()
	code := m.Run()
	Cleanup()
	return code
}
