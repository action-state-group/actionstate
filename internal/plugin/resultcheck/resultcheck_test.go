package resultcheck_test

import (
	"testing"

	"github.com/action-state-group/actionstate/internal/plugin/resultcheck"
	"github.com/action-state-group/actionstate/internal/plugin/resultplugin"
	"github.com/action-state-group/agent-action-capsule/go/evidenceresult"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/require"
)

// A refusal keeps the line `result build` showed before the gate moved here,
// its input-error class and its findings, through both names (#3778).
func TestRefusalIsTheSameThroughBothNames(t *testing.T) {
	doc := map[string]interface{}{"claims": []interface{}{}}
	_, err := resultcheck.CheckResult(doc, "", nil)
	require.ErrorIs(t, err, cli.ErrInput)
	var refused *evidenceresult.Error
	require.ErrorAs(t, err, &refused)
	require.True(t, refused.Schema)
	require.Regexp(t, `the Result does not satisfy evidence-result-v0: \d+ schema finding\(s\)`, err.Error())

	_, old := resultplugin.CheckResult(doc, "", nil)
	require.EqualError(t, old, err.Error())
}
