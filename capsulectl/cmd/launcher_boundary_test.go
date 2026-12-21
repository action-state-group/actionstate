package cmd_test

import (
	"errors"
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The check launcher links neither of the other two launchers' modules: it
// answers check-plugin/v0 and nothing else (evidencebook#1298).
func TestActionstateLauncherLinksNeitherBookNorDeal(t *testing.T) {
	const module = "github.com/action-state-group/evidencebook/capsulectl/"
	out, err := exec.Command("go", "list", "-deps", module+"cmd/capsulectl-actionstate").CombinedOutput()
	require.NoError(t, err, string(out))
	deps := string(out)
	assert.Contains(t, deps, module+"internal/check")
	// The book and deal plugins are their own modules (report/go, deal/go): this
	// module requires neither, so nothing of either can be linked.
	assert.NotContains(t, deps, "github.com/action-state-group/evidencebook/report/go")
	assert.NotContains(t, deps, "github.com/action-state-group/evidencebook/deal/go")
}

// A pin that breaks the contract (here a relative limits path) makes the
// launcher exit non-zero, which the core records as a crash and refuses; it
// never prints an answer.
func TestActionstateLauncherExitsNonZeroOnABadPin(t *testing.T) {
	bin := t.TempDir() + "/capsulectl-actionstate"
	out, err := exec.Command("go", "build", "-o", bin, "github.com/action-state-group/evidencebook/capsulectl/cmd/capsulectl-actionstate").CombinedOutput()
	require.NoError(t, err, string(out))
	cmd := exec.Command(bin, "check-plugin", "--limits", "relative.json")
	cmd.Stdin = strings.NewReader(`{"schema":"check-plugin-input/v0"}`)
	got, err := cmd.Output()
	var exit *exec.ExitError
	require.ErrorAs(t, err, &exit)
	assert.NotContains(t, string(got), `"decision"`)
}

// R4.1 (evidencebook#2452): the failure-object check's own checker rejects two
// objects, none, an old-style failure and non-JSON, and accepts one valid object.
// The script skips (exit 77) when python's jsonschema or the published schema is
// not available here; the launcher-failure-check workflow runs it in full.
func TestFailureObjectCheckerSelfTest(t *testing.T) {
	out, err := exec.Command("../scripts/check-failure-objects.sh", "--self-test").CombinedOutput()
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 77 {
		t.Skip(strings.TrimSpace(string(out)))
	}
	require.NoError(t, err, string(out))
}
