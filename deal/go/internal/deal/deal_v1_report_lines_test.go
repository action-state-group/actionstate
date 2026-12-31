// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/actionstate/deal/go/rowstatus"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The page sentences for a seller's record still pending (actionstate#713):
// just before and after the window end, and just before and after the latest
// date when the window never started.
func TestPendingRecordLines(t *testing.T) {
	w := cli.BuiltinWording()
	end, latest := "2026-12-05T00:00:00Z", "2026-12-10T00:00:00Z"
	for _, c := range []struct{ name, windowEnd, asOf, want string }{
		{"at window end", end, end, "The seller's record still says pending. This counts as failed after Dec 5, 2026, 00:00 UTC."},
		{"after window end", end, "2026-12-05T00:00:01Z", "The seller's record still said pending when the dispute window closed."},
		{"unset, at latest", xdealv1.NotSet, latest, "The seller's record still says pending."},
		{"unset, after latest", xdealv1.NotSet, "2026-12-10T00:00:01Z", "The seller's record still said pending on Dec 10, 2026, 00:00 UTC, and no record had started the dispute window by then."},
	} {
		rows := []xdealv1.ReportRow{{ID: "paid", WindowEnd: c.windowEnd}}
		payments := map[string]xdealv1.PaymentResult{"paid": {Reason: xdealv1.ReasonPendingWindow}}
		got := pendingRecordLines(w, rows, payments, map[string]string{"paid": latest}, c.asOf)["paid"]
		assert.Equal(t, c.want, got, c.name)
		assert.NotContains(t, got, "payment failed", c.name)
		assert.NotContains(t, got, "disagree", c.name)
		assert.Empty(t, pendingRecordLines(w, rows, nil, nil, c.asOf), c.name)
	}
}

// After the latest date the check reads failed, and the row, which is what a
// page's headline reads, is still only not reached: no disagreement and no
// dispute (actionstate#713).
func TestAPendingRecordAfterLatestIsNotADisagreement(t *testing.T) {
	raw, err := os.ReadFile("../../../../testdata/deal-v1/payment-window/cases.json")
	require.NoError(t, err)
	var file struct {
		Cases []struct {
			Name, At string
			Row      xdealv1.StatusRow
		}
	}
	require.NoError(t, json.Unmarshal(raw, &file))
	seen := false
	for _, c := range file.Cases {
		if c.Name != "unset, just after latest" {
			continue
		}
		seen = true
		rows, disputes, err := rowsAndDisputesFor(xdealv1.StatusValue{Rows: []xdealv1.StatusRow{c.Row}}, c.At, nil, true, true, true)
		require.NoError(t, err)
		assert.Empty(t, disputes)
		require.Len(t, rows, 1)
		assert.Equal(t, rowstatus.NotReached, rows[0].Status)
	}
	assert.True(t, seen)
}
