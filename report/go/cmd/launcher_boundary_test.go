package cmd_test

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The book and deal launchers share no process-global hooks: the deal build
// installs bundle extensions, the verify rule, the error phase and wording from
// an init(), and the book build must stay identical to what it was before the
// deal commands were separate. Neither launcher may link the other's package
// (evidencebook#610); since the two are separate modules (evidencebook#1293),
// the book module cannot even import the deal module's packages. A settlement
// report that carries deal receipts (evidencebook#764) opens them with
// capsule-viewer's receipt modules (capsule-viewer#383, evidencebook#869).
func TestBookLauncherLinksNoDealPackage(t *testing.T) {
	const module = "github.com/action-state-group/actionstate/report/go/"
	out, err := exec.Command("go", "list", "-deps", module+"cmd/capsulectl-book").CombinedOutput()
	require.NoError(t, err, string(out))
	deps := string(out)
	has := func(pkg string) bool {
		for _, line := range strings.Split(deps, "\n") {
			if line == pkg {
				return true
			}
		}
		return false
	}
	assert.True(t, has(module+"internal/book"), "the book launcher links the book commands")
	assert.NotContains(t, deps, "github.com/action-state-group/actionstate/deal/go", "the book launcher must not link the deal module")
	assert.True(t, has("github.com/action-state-group/actionstate/report/viewer/go/receipt"), "the book launcher carries receipts with capsule-viewer's receipt modules")
}
