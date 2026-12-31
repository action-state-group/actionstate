package deal

import (
	"fmt"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The send takes the newest check of a payment, while it is current.
func TestTheSendTakesTheCurrentCheckOnly(t *testing.T) {
	usePluginVerify(t)
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	check := func(ref string, more ...string) string {
		out := dealRun(t, append([]string{"check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(
			`{"action":"pay","amount_minor":500,"authorized_max_minor":500,"payment_ref":%q}`, ref))}, more...)...)
		if out["proceed"] != true {
			dealRun(t, "note", "--deal", h.dealID, "--kind", "approval", "--check", out["check_id"].(string), "--choice", "proceed", "--said", "yes", "--shown-card", writeJSON(t, out["card"].(string)))
		}
		return out["check_id"].(string)
	}
	send := func(id string) []string {
		return []string{"settle", "--deal", h.dealID, "--check", id, "--sent", "--payment-ref-type", "ln.payment_hash"}
	}
	older := check("inv-1")
	newer := check("inv-1")
	assert.Contains(t, v1Err(t, send(older)...), "a newer check of this payment replaced this one: use check "+newer)
	// Another invoice's check replaces nothing.
	other := check("inv-2")
	stale := check("inv-3", "--stale-after", "1m")
	old := cli.Clock
	setClock(t, func() time.Time { return old().Add(2 * time.Minute) })
	assert.Contains(t, v1Err(t, send(stale)...), "went stale")
	require.NotEmpty(t, dealRun(t, send(newer)...)["sent"])
	require.NotEmpty(t, dealRun(t, send(other)...)["sent"])
	// A part payment of an invoice already paid in part takes its own check.
	require.NotEmpty(t, dealRun(t, send(check("inv-1"))...)["sent"])
}
