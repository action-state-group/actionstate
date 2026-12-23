package deal

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/internal/plugin/testtmp"
)

// coreDir is the capsule-cli staging folder of this repository (its schemas
// and vectors are read, never written), found from this file's own path: the
// folder holds what has not moved yet (evidencebook#1917).
var coreDir = sync.OnceValue(func() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		panic("runtime.Caller: no file for coreDir")
	}
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "capsule-cli")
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
			out, err := testtmp.Exec("go", "build", "-ldflags", "-X github.com/action-state-group/capsule-evidence/capsulectl/cli.CLIVersion=v0.0.0-test", "-o", path, pkg)
			if err != nil {
				installed.err, installed.out = err, string(out)
				return
			}
		}
	})
	return installed.dir, installed.err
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
