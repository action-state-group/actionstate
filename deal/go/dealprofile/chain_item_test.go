package dealprofile

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// An intent that states the item by a shown option's place or by a commitment
// (evidencebook#1573) declares its move, and a place is one the latest options
// step shows.
func TestAnIntentStatingTheItemByPlaceOrCommitmentIsHeldToTheChain(t *testing.T) {
	const hex = "aa00000000000000000000000000000000000000000000000000000000000001"
	intent := func(t *testing.T, path, op string, value any) error {
		t.Helper()
		var docs []any
		docs = mutated(t, chainCase{Chain: "positive", Index: 4, Path: []any{"body", path}, Op: op, Value: value})
		return CheckChain(docs)
	}
	t.Run("a commitment without its move", func(t *testing.T) {
		err := intent(t, "asked_item_commitment", "set", hex)
		require.Error(t, err)
		assert.True(t, strings.Contains(err.Error(), "carries its move"), err.Error())
	})
	t.Run("a place with no options step shown", func(t *testing.T) {
		docs := mutated(t, chainCase{Chain: "positive", Index: 4, Path: []any{"body", "asked_option"}, Op: "set", Value: 1})
		docs[4].(map[string]any)["body"].(map[string]any)["move"] = "picked"
		err := CheckChain(docs[:5])
		require.Error(t, err)
		assert.Contains(t, err.Error(), "asked_option names no option of the latest options step")
	})
	t.Run("a place and a commitment together", func(t *testing.T) {
		docs := mutated(t, chainCase{Chain: "positive", Index: 4, Path: []any{"body", "asked_option"}, Op: "set", Value: 1})
		docs[4].(map[string]any)["body"].(map[string]any)["asked_item_commitment"] = hex
		err := Check(docs[4], nil)
		require.Error(t, err)
	})
	t.Run("a commitment with the item delegated", func(t *testing.T) {
		docs := mutated(t, chainCase{Chain: "positive", Index: 4, Path: []any{"body", "asked_item_commitment"}, Op: "set", Value: hex})
		body := docs[4].(map[string]any)["body"].(map[string]any)
		body["delegated"] = []any{"item"}
		body["delegated_commitment"] = hex
		require.Error(t, Check(docs[4], nil))
	})
	t.Run("a commitment beside the item in the clear", func(t *testing.T) {
		docs := mutated(t, chainCase{Chain: "positive", Index: 4, Path: []any{"body", "asked_item_commitment"}, Op: "set", Value: hex})
		docs[4].(map[string]any)["body"].(map[string]any)["asked"] = map[string]any{"item": "a sticker"}
		err := Check(docs[4], nil)
		require.Error(t, err)
	})
}

// The typed body reads and writes both fields back unchanged, and says the item is named.
func TestIntentBodyCarriesTheItemsPlaceAndCommitment(t *testing.T) {
	const hex = "aa00000000000000000000000000000000000000000000000000000000000001"
	for name, in := range map[string]string{
		"place":      `{"verbatim_commitment":"` + hex + `","asked_option":2,"move":"picked"}`,
		"commitment": `{"verbatim_commitment":"` + hex + `","asked_item_commitment":"` + hex + `","move":"picked"}`,
	} {
		t.Run(name, func(t *testing.T) {
			var b IntentBody
			dec := json.NewDecoder(strings.NewReader(in))
			dec.DisallowUnknownFields()
			require.NoError(t, dec.Decode(&b))
			assert.True(t, b.NamesItem())
			out, err := json.Marshal(b)
			require.NoError(t, err)
			assert.JSONEq(t, in, string(out))
		})
	}
	assert.False(t, (&IntentBody{VerbatimCommitment: hex}).NamesItem())
}

// An approval's shown_options are the host's labels by option id; the typed
// body reads and writes them back (evidencebook#1569).
func TestApprovalBodyCarriesTheLabelsTheHostShowed(t *testing.T) {
	const hex = "aa00000000000000000000000000000000000000000000000000000000000001"
	in := `{"choice":"proceed","proceed":true,"approver":"user","said_commitment":"` + hex + `","shown_options":{"hold":"Don't buy","proceed":"Buy anyway"}}`
	var b ApprovalBody
	dec := json.NewDecoder(strings.NewReader(in))
	dec.DisallowUnknownFields()
	require.NoError(t, dec.Decode(&b))
	assert.Equal(t, map[string]string{"hold": "Don't buy", "proceed": "Buy anyway"}, b.ShownOptions)
	out, err := json.Marshal(b)
	require.NoError(t, err)
	assert.JSONEq(t, in, string(out))
}

// The schema takes shown_options on an answer to a check's card, by option id
// only, and never on confirm_limits.
func TestShownOptionsAreTheSchemasToTake(t *testing.T) {
	approval := func(t *testing.T, fixture string, shown any) error {
		t.Helper()
		var f struct {
			Record map[string]any `json:"record"`
		}
		readJSON(t, filepath.Join("x-deal-v0", "fixtures", "positive", fixture), &f)
		f.Record["body"].(map[string]any)["shown_options"] = shown
		return Check(f.Record, nil)
	}
	assert.NoError(t, approval(t, "15-approval-hold.json", map[string]any{"hold": "Don't buy", "proceed": "Buy anyway"}))
	assert.Error(t, approval(t, "15-approval-hold.json", map[string]any{"buy": "Buy anyway"}), "an id the card has no option for")
	assert.Error(t, approval(t, "15-approval-hold.json", map[string]any{}), "no label")
	assert.Error(t, approval(t, "15-approval-hold.json", map[string]any{"hold": ""}), "an empty label")
	assert.Error(t, approval(t, "06-approval-confirm-limits.json", map[string]any{"proceed": "Yes"}), "not on confirm_limits")
	assert.NoError(t, approval(t, "15-approval-hold.json", map[string]any{"hold": strings.Repeat("é", 80)}), "80 characters, not bytes")
	assert.Error(t, approval(t, "15-approval-hold.json", map[string]any{"hold": strings.Repeat("é", 81)}), "81 characters")
	assert.Error(t, approval(t, "09-approval-standing.json", map[string]any{"proceed": "Buy anyway"}), "a standing intent's approval shows no button")
}

// A card answered with a tap and none of the person's words is an agent_card
// approval; it still carries the labels the host showed.
func TestAnAgentCardApprovalCarriesShownOptions(t *testing.T) {
	var f struct {
		Record map[string]any `json:"record"`
	}
	readJSON(t, filepath.Join("x-deal-v0", "fixtures", "positive", "15-approval-hold.json"), &f)
	body := f.Record["body"].(map[string]any)
	body["approver"] = "agent_card"
	delete(body, "said_commitment")
	body["shown_options"] = map[string]any{"hold": "Don't buy"}
	assert.NoError(t, Check(f.Record, nil))
}
