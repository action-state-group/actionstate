package deal

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A date noted on an x-deal-v1 deal is listed, served for --deal and put in the
// calendar file with where it was read; one on a resolved, closed or cancelled
// deal is not open (#1028).
func TestAnXDealV1DateIsListedAndPutInTheCalendar(t *testing.T) {
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	seal := func(id, source string) map[string]any {
		return dealRun(t, "note", "--deal", id, "--kind", "evidence", "--input", writeJSON(t,
			`{"about":"the booking","source":"`+source+`","obligation":{"kind":"cancel_window","cancel_by":"2099-10-30"}}`))
	}
	noted := func(source string) (string, string, map[string]any) {
		offer := dealRun(t, "offer", "--input", writeJSON(t, v1OfferInput), "--out", filepath.Join(t.TempDir(), "offer.json"))
		id := offer["deal_id"].(string)
		dealRun(t, "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, v1Intent), "--opening", writeJSON(t, v1Opening))
		return id, offer["offer"].(string), seal(id, source)
	}
	open, _, _ := noted("page_snapshot")
	resolved, _, first := noted("agent")
	dealRun(t, "note", "--deal", resolved, "--kind", "evidence", "--input", writeJSON(t,
		`{"about":"the booking","source":"agent","resolves":"`+first["capsule_id"].(string)+`"}`))
	cancelled, offer, _ := noted("agent")
	dealRun(t, "offer", "cancel", offer, "--out", filepath.Join(t.TempDir(), "cancel.json"))
	// The agreed deal, which its report calls settled: an x-deal-v1 deal has no close.
	closed := h.dealID
	dealRun(t, "note", "--deal", closed, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	seal(closed, "agent")
	orig := v1ListSnapshot
	t.Cleanup(func() { v1ListSnapshot = orig })
	v1ListSnapshot = func(context.Context, *xdealv1.StatusProvider, string, xdealv1.ReportCopy) (xdealv1.ReportSnapshot, error) {
		return xdealv1.ReportSnapshot{Report: xdealv1.Report{Settled: true}}, nil
	}

	statuses := func(args ...string) map[string]string {
		out := map[string]string{}
		for _, raw := range dealRun(t, append([]string{"deadlines"}, args...)...)["deadlines"].([]any) {
			d := raw.(map[string]any)
			out[d["deal_id"].(string)] = d["status"].(string)
		}
		return out
	}
	ics := filepath.Join(t.TempDir(), "deadlines.ics")
	assert.Equal(t, map[string]string{open: "open"}, statuses("--ics", ics))
	cal, err := os.ReadFile(ics)
	require.NoError(t, err)
	assert.Contains(t, string(cal), "SUMMARY:Last day to cancel ("+open+")")
	assert.Contains(t, string(cal), "DTSTART;VALUE=DATE:20991030")
	assert.Contains(t, string(cal), "From the seller's page")
	assert.NotContains(t, string(cal), closed)
	assert.NotContains(t, string(cal), resolved)
	assert.NotContains(t, string(cal), cancelled)

	assert.Equal(t, map[string]string{open: "open"}, statuses("--deal", open))
	assert.Empty(t, statuses("--deal", closed))
	assert.Equal(t, map[string]string{open: "open", closed: "closed", resolved: "resolved", cancelled: "cancelled"}, statuses("--all"))
}
