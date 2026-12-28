package deal

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// Each plain form says only what the JSON holds, keeps a refusal's reason, and
// is never the JSON itself.
func TestAPlainFormSaysWhatTheResultHolds(t *testing.T) {
	assert.Equal(t, "Refused.\nFile to send the other side: r.json\nReason: coverage_unsatisfiable\n",
		dealPlain("refuse", map[string]any{"outcome": "refusal", "output": "r.json", "reason": "coverage_unsatisfiable"}))
	assert.Equal(t, "The written sentence.\nNext: run it\n",
		dealPlain("check", map[string]any{"say": "The written sentence.", "verdict": "pass", "next": "run it"}))
	assert.Equal(t, "Check: deny.\nDo not go ahead without the person's answer.\n",
		dealPlain("check", map[string]any{"verdict": "deny", "proceed": false}))
	assert.Equal(t, "Agreement written.\nDeal: deal-1\nId: a1\nFile to send the other side: a.json\n",
		dealPlain("agree", map[string]any{"deal_id": "deal-1", "agreement": "a1", "file": "a.json"}))
	assert.Equal(t, "No request is held.\n", dealPlain("held", map[string]any{"held": []any{}}))
	assert.Equal(t, "Deadlines: 1.\n2026-12-30 cancel deal-1 (open)\nDeals that could not be read: 1.\n",
		dealPlain("deadlines", map[string]any{"deals_not_read": []any{"x"}, "deadlines": []any{
			map[string]any{"cancel_by": "2026-12-30", "kind": "cancel", "deal_id": "deal-1", "marking": "open"}}}))
	assert.Equal(t, "Outcome: held.\n", dealPlain("unknown", map[string]any{"outcome": "held"}))
	for command := range dealPlainForms {
		out := dealPlain(command, map[string]any{"reason": "why"})
		assert.Contains(t, out, "why", command)
		assert.False(t, strings.HasPrefix(out, "{"), command)
	}
}
