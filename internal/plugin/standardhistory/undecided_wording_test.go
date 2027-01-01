// SPDX-License-Identifier: Apache-2.0

package standardhistory_test

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/internal/plugin/standardhistory"
)

// Every row status that can leave a deal undecided has its reason in the
// card's sentence about unsettled deals, so a new status cannot slip in
// unexplained (actionstate#2645).
func TestEveryUndecidedRowStatusHasItsReasonOnTheCard(t *testing.T) {
	raw, err := os.ReadFile("../../../report/viewer/src/capsule_viewer/standard_history/wording-consumer-en.json")
	require.NoError(t, err)
	var pack struct {
		Entries map[string]string `json:"entries"`
	}
	require.NoError(t, json.Unmarshal(raw, &pack))
	legend := pack.Entries["undecided.legend"]

	// The reason said for each status, "" for one that never leaves a deal undecided.
	reasons := map[string]string{
		"not_reached":     "too early to say",
		"not_due":         "too early to say",
		"waiting":         "too early to say",
		"agreed_so_far":   "the result can still be contested",
		"no_statement":    "nobody recorded a result",
		"in_disagreement": "the two sides' records differ",
		"in_dispute":      "a dispute is open",
		"uncontested":     "",
		"agreed":          "",
		"ruled":           "",
	}

	file, err := parser.ParseFile(token.NewFileSet(), "../../../deal/go/rowstatus/rowstatus.go", nil, 0)
	require.NoError(t, err)
	statuses := 0
	for _, decl := range file.Decls {
		group, ok := decl.(*ast.GenDecl)
		if !ok || group.Tok != token.CONST || group.Specs[0].(*ast.ValueSpec).Names[0].Name != "NotReached" {
			continue
		}
		for _, spec := range group.Specs {
			status, err := strconv.Unquote(spec.(*ast.ValueSpec).Values[0].(*ast.BasicLit).Value)
			require.NoError(t, err)
			statuses++
			reason, listed := reasons[status]
			require.True(t, listed, "status %q has no entry here: say on the card why it is not settled", status)
			outcome, _ := standardhistory.Outcome([]standardhistory.Row{{OwedBy: "holder", Status: status, Value: "met"}})
			if outcome == "undecided" {
				require.NotEmpty(t, reason, "status %q leaves a deal undecided", status)
				assert.Contains(t, legend, reason, status)
			} else {
				assert.Empty(t, reason, "status %q no longer leaves a deal undecided", status)
			}
		}
	}
	assert.Equal(t, len(reasons), statuses)
}
