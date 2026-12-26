// SPDX-License-Identifier: BSD-3-Clause
package emitter

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/report/viewer/go/pageruntime"
)

// requireSameAsTypeScript compares Go's output with a golden TypeScript wrote. Between releases the committed page
// runtime, and so the style hash list the emitter puts in the CSP, is older than ts/ (RELEASING.md), so on a fresh
// clone a difference skips, naming the step that builds the current one. CI builds it first, and there a difference
// always fails. The skip or failure is a subtest's, so the caller's other assertions still run.
func requireSameAsTypeScript(t *testing.T, same bool, what string) {
	t.Helper()
	if same {
		return
	}
	t.Run("as TypeScript", func(t *testing.T) {
		if os.Getenv("CI") == "" && runtimeOlderThanTS() {
			t.Skipf("%s, and the committed page runtime is older than ts/: run report/viewer/scripts/pageruntime.sh --stage (needs npm; do not commit what it writes), then run the tests again", what)
		}
		t.Fatal(what)
	})
}

// runtimeOlderThanTS is false when git cannot say, so the comparison then fails as it stands.
func runtimeOlderThanTS() bool {
	tree, err := exec.Command("git", "rev-parse", "--verify", "--quiet", "HEAD:./../../ts").Output()
	return err == nil && strings.TrimSpace(string(tree)) != pageruntime.TsTree
}
