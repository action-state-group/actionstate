package dealprofile

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The shop's refund sentences pass the wording check in their one member, and
// nowhere else (actionstate#4323).
func TestTheShopsWordsPassInRefundTermsOnly(t *testing.T) {
	record := func(member, value string) map[string]any {
		return map[string]any{"terms": map[string]any{"conditions": map[string]any{member: value}}}
	}
	for name, value := range map[string]string{
		"dates and a read time": "Returns within 30 days of 2026-12-01, as read 2026-12-01T10:00:00Z.",
		"a phone number":        "Call +1 415 555 0134 to return.",
		"an e-mail address":     "Write to returns@kettle.example.",
		"a banned word":         "Refunds are refused for fraudulent orders.",
	} {
		assert.NoError(t, CheckText(record("refund_terms", value), nil), name)
	}
	require.ErrorContains(t, CheckText(record("pickup_note", "for fraudulent orders"), nil), "prohibited word")
	require.ErrorContains(t, CheckText(record("refund_terms", "write ann@example.org"), []string{"ann@example.org"}), "raw local-store identifier")
	require.ErrorContains(t, CheckText(record("refund_terms", strings.Repeat("é", 2001)), nil), "longer than 2000")
	assert.NoError(t, CheckText(record("refund_terms", strings.Repeat("é", 2000)), nil))
}
