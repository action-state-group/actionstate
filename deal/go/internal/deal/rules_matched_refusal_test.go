package deal

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A `check --emit` checker that does not know --matched-capsule-id is run again
// as pinned (evidencebook#2726). The usage text is what the released Muse
// plugin, capsulectl-actionstate 0.0.18, prints for the flag (exit 2).
func TestACheckerThatRefusesTheMatchedFlagIsRunAsPinned(t *testing.T) {
	usage, err := filepath.Abs("testdata/muse-check-usage.txt")
	require.NoError(t, err)
	_, err = os.Stat(usage)
	require.NoError(t, err)
	refuses := func(exit string) string {
		return `case "$*" in *--matched-capsule-id*) cat '` + usage + `' >&2; exit ` + exit + ` ;; esac
`
	}
	for _, tc := range []struct {
		name, body, status, reason string
	}{
		{"Muse's usage text", refuses("2") + checkerPrints("allow", passFinding), "evaluated", ""},
		{"the check itself then fails", refuses("2") + `echo "the record has no price" >&2; exit 1`, "not_evaluated", "the record has no price"},
		{"not the usage exit", refuses("1") + checkerPrints("allow", passFinding), "not_evaluated", "usage: capsulectl actionstate"},
		{"a usage text that is not of check --emit", `case "$*" in *--matched-capsule-id*) echo "usage: capsule-engine guard check: permission denied" >&2; exit 2 ;; esac
` + checkerPrints("allow", passFinding), "not_evaluated", "permission denied"},
		{"the usage exit without a usage text", `case "$*" in *--matched-capsule-id*) echo "bad input" >&2; exit 2 ;; esac
` + checkerPrints("allow", passFinding), "not_evaluated", "bad input"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dealFixture(t)
			path := stubChecker(t, "rules-emit", tc.body)
			pinChecker(t, map[string]any{"command": []string{path, "check", "--emit", "external-check-result/v0"}, "timeout": "60s"})
			id := dealRun(t, "open", "--input", writeJSON(t, fawnOpen))["deal_id"].(string)
			got := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, fawnPay))["rules"].(map[string]any)
			assert.Equal(t, tc.status, got["status"], "%v", got)
			if tc.reason != "" {
				assert.Contains(t, got["reason"], tc.reason)
			}
		})
	}
}
