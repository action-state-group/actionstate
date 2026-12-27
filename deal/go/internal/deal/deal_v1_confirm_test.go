package deal

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A seller's deal holds an ordered_representations list, empty when the user
// orders nothing: confirming a lower floor still records.
func TestASellerConfirmsALowerFloor(t *testing.T) {
	seller, buyer := newV1Side(t), newV1Side(t)
	file := filepath.Join(t.TempDir(), "offer.json")
	id := dealRun(t, "offer", "--input", writeJSON(t, offerTo(seller.party.signer)), "--out", file)["deal_id"].(string)
	buyer.act(t)
	seller.act(t)
	dealRun(t, "receive", file)
	note := func(input string, more ...string) map[string]any {
		return dealRun(t, append([]string{"note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, input)}, more...)...)
	}
	note(`{"verbatim":"sell the lamp, not under 80","party_role":"seller","min_total_minor":8000}`, "--opening", writeJSON(t, v1Opening))
	asked := note(`{"verbatim":"70 is fine too","min_total_minor":7000}`)
	require.NotNil(t, asked["ask"], "a lower floor is a proposal: %v", asked)
	confirmed := dealRun(t, "note", "--deal", id, "--kind", "approval", "--check", asked["capsule_id"].(string), "--choice", "confirm_limits", "--said", "yes, 70")
	assert.NotEmpty(t, confirmed["capsule_id"])
}

// The list of what a seller's agent must tell the buyer is fixed once an
// x-deal-v1 deal opens (actionstate#3546): another list is refused with why.
func TestASellersListIsFixedOnceTheDealOpens(t *testing.T) {
	seller, buyer := newV1Side(t), newV1Side(t)
	file := filepath.Join(t.TempDir(), "offer.json")
	id := dealRun(t, "offer", "--input", writeJSON(t, offerTo(seller.party.signer)), "--out", file)["deal_id"].(string)
	buyer.act(t)
	seller.act(t)
	dealRun(t, "receive", file)
	dealRun(t, "note", "--deal", id, "--kind", "intent", "--opening", writeJSON(t, v1Opening), "--input",
		writeJSON(t, `{"verbatim":"sell the lamp, say its condition","party_role":"seller","min_total_minor":2000,"ordered_representations":["condition"]}`))
	for _, list := range []string{`["condition","warranty"]`, `[]`} {
		out, err := invoke(t, "", "--profile", "deal", "deal", "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"change it","ordered_representations":`+list+`}`))
		require.Error(t, err, list)
		assert.Contains(t, out, `"say":"The list of what your agent must tell the buyer is set when a deal opens and cannot change during it. One more statement can be approved by itself for this deal; nothing can be taken off the list. A new list applies to deals you open later."`, list)
	}

	// A change an earlier release noted and nobody has confirmed yet: the yes
	// takes its new floor and leaves the list.
	refusesListChange = false
	t.Cleanup(func() { refusesListChange = true })
	asked := dealRun(t, "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"lower, and add warranty","min_total_minor":1000,"ordered_representations":["condition","warranty"]}`))
	answer := dealRun(t, "note", "--deal", id, "--kind", "approval", "--check", asked["capsule_id"].(string), "--choice", "confirm_limits", "--said", "yes")
	assert.Contains(t, answer["say"], "The list of what your agent must tell the buyer was not changed: it is set when a deal opens.")
	assert.Contains(t, answer["say"], "$10")
	withSession(t, func(s *dealSession) {
		events, err := s.v1Events(t.Context(), id)
		require.NoError(t, err)
		state, err := foldDeal(events)
		require.NoError(t, err)
		assert.Equal(t, []string{"condition"}, *state.limits().OrderedRepresentations)
	})

	// One that changes only the list: the yes is refused with the same words.
	only := dealRun(t, "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"add warranty","ordered_representations":["condition","warranty"]}`))
	out, err := invoke(t, "", "--profile", "deal", "deal", "note", "--deal", id, "--kind", "approval", "--check", only["capsule_id"].(string), "--choice", "confirm_limits", "--said", "yes, add it")
	require.Error(t, err)
	assert.Contains(t, out, "cannot change during it")

	// A late yes to one a later note replaced is kept, and changes nothing.
	dealRun(t, "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"never mind","min_total_minor":1500}`))
	dealRun(t, "note", "--deal", id, "--kind", "approval", "--check", only["capsule_id"].(string), "--choice", "confirm_limits", "--said", "oh, add it")
}
