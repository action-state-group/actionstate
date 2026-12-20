package cmd_test

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The deal launcher links the deal commands and no package of the book module
// (evidencebook#610; the two are separate modules, evidencebook#1293). See
// report/go/cmd/launcher_boundary_test.go for the other direction.
func TestDealLauncherLinksNoBookPackage(t *testing.T) {
	const module = "github.com/action-state-group/evidencebook/deal/go/"
	out, err := exec.Command("go", "list", "-deps", module+"cmd/capsulectl-deal").CombinedOutput()
	require.NoError(t, err, string(out))
	deps := string(out)
	linked := false
	for _, line := range strings.Split(deps, "\n") {
		if line == module+"internal/deal" {
			linked = true
		}
	}
	assert.True(t, linked, "the deal launcher links the deal commands")
	assert.NotContains(t, deps, "github.com/action-state-group/evidencebook/report/go", "the deal launcher must not link the book module")
}
