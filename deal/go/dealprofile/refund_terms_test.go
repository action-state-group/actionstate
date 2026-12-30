package dealprofile

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The shop's refund sentences pass the wording check in their one member, and
// nowhere else (actionstate#4323).
func TestTheShopsWordsPassInRefundTermsOnly(t *testing.T) {
	record := func(member, value string) map[string]any {
		return map[string]any{"body": map[string]any{"terms": map[string]any{"conditions": map[string]any{member: value}}}}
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

// The schema lets terms.conditions.refund_terms run to 2000 characters, and
// keeps every other condition, and the terms asked for, at 200.
func TestOnlyTheRefundTermsMemberIsLonger(t *testing.T) {
	schema, err := profileSchema()
	require.NoError(t, err)
	valid := func(body map[string]any) bool {
		raw, err := os.ReadFile("x-deal-v0/fixtures/positive/07-check-share-contact.json")
		require.NoError(t, err)
		var fixture struct {
			Record map[string]any `json:"record"`
		}
		require.NoError(t, json.Unmarshal(raw, &fixture))
		record := fixture.Record
		for k, v := range body {
			record["body"].(map[string]any)[k] = v
		}
		return schema.Validate(record) == nil
	}
	terms := func(member string, n int) map[string]any {
		return map[string]any{"item": "lamp", "conditions": map[string]any{member: strings.Repeat("a", n)}}
	}
	assert.True(t, valid(map[string]any{"terms": terms("refund_terms", 2000)}))
	assert.False(t, valid(map[string]any{"terms": terms("refund_terms", 2001)}))
	assert.False(t, valid(map[string]any{"terms": terms("pickup_note", 201)}))
}
