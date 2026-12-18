package deal

import (
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A sale closes once (capsule-cli#271)

// A closed sale leaves the tick once a witnessed tick covers its log; an
// open one never does. A receipt for a tick that held the sale before a
// later append does not take it out, and a bundle after it has left, which
// seals a cut on the sale, brings the sale back until the next witnessed
// tick; its thread, whose reports are off its log, stays out. Each receipt is reported in a
// fresh session (deliver), so settleEnded settles the sale.
func TestAClosedSaleLeavesTheTick(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		t.Run(map[bool]string{false: "book", true: "legacy"}[legacy], func(t *testing.T) {
			p, _, witnessKey := rc16Store(t)
			if legacy {
				legacyDeals(t)
			}
			at := time.Date(2026, 10, 19, 9, 28, 0, 0, time.UTC)
			tick := func() uint64 {
				at = at.Add(2 * time.Minute)
				cli.Clock = func() time.Time { return at }
				out := dealRun(t, "tick")
				require.Equal(t, "ticked", out["state"])
				return uint64(out["checkpoint"].(float64))
			}
			cli.Clock = func() time.Time { return at }
			dealRun(t, "tick")
			saleID, _ := newSale(t)
			log := dealLogID(saleID)
			thread := buyerThread(t, saleID, "buyer-a.example")
			dealRun(t, "close", "--deal", thread, "--input", writeJSON(t, notSelected))
			deliver(t, p, tick(), witnessKey)
			require.Contains(t, liveLogs(t, p), log, "an open sale stays in the tick")

			// A tick cut while the sale was open, whose receipt comes after
			// the close: it covers less than the closed sale holds.
			beforeClose := tick()
			dealRun(t, "sale", "close", "--sale", saleID)
			deliver(t, p, beforeClose, witnessKey)
			assert.Contains(t, liveLogs(t, p), log, "closed, and a receipt for a tick cut before the close")
			pending := tick()
			assert.Contains(t, liveLogs(t, p), log, "a pending tick keeps it")

			// The pending tick holds the closed sale; a bundle then appends
			// a cut to it before that tick's receipt comes: the receipt
			// covers less than the sale holds, so it does not take the sale
			// out. The bundle appends nothing to its thread, whose report is
			// off its log (capsule-cli#294).
			saleBundle(t, saleID)
			deliver(t, p, pending, witnessKey)
			assert.Contains(t, liveLogs(t, p), log, "a receipt for a tick cut before the append")
			deliver(t, p, tick(), witnessKey)
			assert.NotContains(t, liveLogs(t, p), log, "closed and witnessed whole: it leaves")
			assert.NotContains(t, liveLogs(t, p), dealLogID(thread), "its closed thread left too")

			// A later bundle brings the sale back until the next witnessed
			// tick; its closed thread, which the bundle no longer writes to,
			// stays out.
			_, res := saleBundle(t, saleID)
			assert.Equal(t, "VALID", res["verdict"])
			require.Contains(t, liveLogs(t, p), log, "an append brings it back")
			if legacy {
				// A legacy thread keeps its reports in its log: the copy's
				// report brings it back too.
				assert.Contains(t, liveLogs(t, p), dealLogID(thread), "a legacy thread's late report brings it back")
			} else {
				assert.NotContains(t, liveLogs(t, p), dealLogID(thread), "a copy writes nothing to the thread")
			}
			deliver(t, p, tick(), witnessKey)
			assert.NotContains(t, liveLogs(t, p), log)
			assert.NotContains(t, liveLogs(t, p), dealLogID(thread))
		})
	}
}

// A closed sale has ended with no deal close: its lifecycle reads it closed
// with nothing open, rather than failing.
func TestAClosedSalesLifecycleIsClosed(t *testing.T) {
	dealFixture(t)
	saleID, _ := newSale(t)
	dealRun(t, "sale", "close", "--sale", saleID)
	l := buildDealLifecycle(chainSteps(t, saleID), time.Now())
	assert.Equal(t, "closed", l.State)
	assert.Nil(t, l.Open)
}
