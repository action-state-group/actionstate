// A caller resuming after a stopped run tells "already sealed" and "in flight" from any other refusal by the
// result's code, not by its text (actionstate#2693).

package deal

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// refusedCode runs a deal command that is refused and returns the code its result object states.
func refusedCode(t *testing.T, args ...string) string {
	t.Helper()
	out, err := invoke(t, "", append([]string{"--profile", "deal", "deal"}, args...)...)
	require.Error(t, err, out)
	if out == "" { // an uncoded refusal prints no result of its own: the core's carries none either
		return ""
	}
	var result map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &result), out)
	code, _ := result["code"].(string)
	return code
}

func TestASecondPaymentOnACheckIsRefusedWithACode(t *testing.T) {
	h, check := buyerChecked(t, v1LnHash)
	sent := []string{"settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash"}
	dealRun(t, sent...)
	assert.Equal(t, "send_in_flight", refusedCode(t, sent...))

	file := filepath.Join(t.TempDir(), "leg.json")
	settled := []string{"settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", file}
	first := dealRun(t, settled...)
	assert.Equal(t, "check_used", refusedCode(t, sent...), "sent again after its leg")
	assert.Equal(t, "check_used", refusedCode(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled",
		"--rail", "simulated", "--out", filepath.Join(t.TempDir(), "other.json")), "sealed again with other inputs")
	assert.Equal(t, first["digest"], dealRun(t, settled...)["digest"], "the same inputs again still succeed")
	assert.Empty(t, refusedCode(t, "settle", "--deal", h.dealID, "--check", strings.Repeat("ab", 32), "--sent",
		"--payment-ref-type", "ln.payment_hash"), "another refusal has no code")
}
