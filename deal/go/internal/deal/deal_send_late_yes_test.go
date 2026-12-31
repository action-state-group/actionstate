package deal

import (
	"strings"
	"testing"
	"time"

	evidencecli "github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A check that asked counts its time from the person's yes: a late answer
// needs no second check, and the yes is good for the same time.
func TestALateYesStillSends(t *testing.T) {
	now := time.Date(2026, 9, 27, 18, 0, 0, 0, time.UTC)
	stamp := func(d time.Duration) string { return now.Add(d).Format(time.RFC3339) }
	events := func(verdict string) []sealedEvent {
		return []sealedEvent{
			{CapsuleID: "s", Digest: "ds", Event: dealEvent{Snapshot: &dealSnapshot{Action: "pay"}}},
			{CapsuleID: "c", Event: dealEvent{At: stamp(0), Check: &dealCheckResult{Snapshot: "s", Verdict: verdict, SendBy: stamp(15 * time.Minute), StaysSeconds: 900}}},
			{CapsuleID: "a", Event: dealEvent{At: stamp(20 * time.Minute), Approval: &dealApproval{Check: "c", Proceed: true}}},
		}
	}
	require.NoError(t, refuseOldCheck(events("pause"), "ds", now.Add(20*time.Minute)))
	require.NoError(t, refuseOldCheck(events("pause"), "ds", now.Add(35*time.Minute)))
	require.ErrorContains(t, refuseOldCheck(events("pause"), "ds", now.Add(36*time.Minute)), "stale")
	require.ErrorContains(t, refuseOldCheck(events("pass"), "ds", now.Add(20*time.Minute)), "stale")
	// A repeated yes and one not applied add no time.
	for _, reason := range []string{"", approvalAnswered} {
		again := append(events("pause"), sealedEvent{CapsuleID: "b", Event: dealEvent{At: stamp(34 * time.Minute), Approval: &dealApproval{Check: "c", Proceed: true, Reason: reason}}})
		require.ErrorContains(t, refuseOldCheck(again, "ds", now.Add(36*time.Minute)), "stale", reason)
	}
}

// Through the commands: a payment at a shop over the agreed total, answered after 20 minutes, is sent, asked once; 16 minutes after the yes it is refused.
func TestAYesAfterTwentyMinutesSends(t *testing.T) {
	for name, c := range map[string]struct {
		amount int
		later  time.Duration
		sends  bool
	}{
		"over the agreed total, sent at once": {9000, 0, true},
		"16 minutes of nothing":               {9000, 16 * time.Minute, false},
	} {
		t.Run(name, func(t *testing.T) {
			approvedRetail(t)
			dealID := agreedDeal(t, 6000, 6000, "card")
			out := payOver(t, dealID, "card", amounts("card", c.amount, 0))
			require.Equal(t, "pause", out["verdict"], "%v", out)
			start := evidencecli.Clock()
			clockAt(t, start.Add(20*time.Minute))
			dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", out["check_id"].(string), "--choice", "proceed", "--said", "yes", "--shown-card", writeJSON(t, out["card"].(string)))
			clockAt(t, start.Add(20*time.Minute+c.later))
			said, err := invoke(t, "", "--profile", "deal", "deal", "settle", "--deal", dealID, "--check", out["check_id"].(string), "--sent", "--payment-ref-type", "x-deal-v1.merchant_order", "--payment-ref-origin", "https://kettle.example")
			if !c.sends {
				require.Error(t, err)
				assert.Contains(t, said+err.Error(), "went stale")
				return
			}
			require.Error(t, err, said)
			// Every guard of the send passed: it reached the profile's check
			// plugin, whose stub here allows nothing.
			assert.Contains(t, err.Error(), "the check did not allow this payment")
		})
	}
}

// Over the person's limit too: the late yes sends, asked once.
func TestALateYesOverTheLimitSends(t *testing.T) {
	usePluginVerify(t)
	h := agreedBoth(t, func(key string) string {
		return strings.Replace(offerTo(key), `"currency": "USD"`, `"currency": "USD", "price_minor": 6000`, 1)
	})
	h.buyer.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"buy the lamp","max_total_minor":20000}`), "--opening", writeJSON(t, v1Opening))
	out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"pay","amount_minor":25000,"authorized_max_minor":25000,"payment_ref":"r1"}`))
	require.NotEqual(t, true, out["proceed"])
	start := evidencecli.Clock()
	clockAt(t, start.Add(20*time.Minute))
	dealRun(t, "note", "--deal", h.dealID, "--kind", "approval", "--check", out["check_id"].(string), "--choice", "proceed", "--said", "yes", "--shown-card", writeJSON(t, out["card"].(string)))
	dealRun(t, "settle", "--deal", h.dealID, "--check", out["check_id"].(string), "--sent", "--payment-ref-type", "ln.payment_hash")
}
