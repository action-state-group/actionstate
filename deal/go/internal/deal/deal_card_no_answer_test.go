package deal

import (
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/standardhistory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A shop's file that is no History answer is decided as no card, says which
// file to ask for, and keeps nothing about the file (actionstate#4575).
func TestAShopsFileThatIsNoAnswerIsNoCard(t *testing.T) {
	c := servedShopCard(t, standardhistory.Derivation5)
	c.buyerFor(t)
	without := dealRun(t, "admit", "--deal", packDeal(t, 900, 5000, v1Opening), "--pack", retailPackPath(t))
	for name, content := range map[string]string{"another file": `{"a":1}`, "a page": "<html></html>", "nothing": ""} {
		t.Run(name, func(t *testing.T) {
			dealID := packDeal(t, 900, 5000, v1Opening)
			res, err := admitWithCard(t, dealID, "--card", writeJSON(t, content))
			require.NoError(t, err, "%v", res)
			assert.Equal(t, without["verdict"], res["verdict"])
			assert.Equal(t, without["card_received"], res["card_received"])
			assert.Empty(t, cardStateOf(res))
			assert.Contains(t, res["card_not_read"], "Ask the shop for the signed answer")
			assert.Contains(t, res["card_not_read"], "`deal respond`")
		})
	}
}

// Admitting an admitted order again with a file that is no answer still says so.
func TestAnAdmittedOrderSaysItsLaterFileIsNoCard(t *testing.T) {
	c := servedShopCard(t, standardhistory.Derivation5)
	c.buyerFor(t)
	dealID := packDeal(t, 900, 5000, v1Opening)
	for range 2 {
		res, err := admitWithCard(t, dealID, "--card", writeJSON(t, `{"a":1}`))
		require.NoError(t, err, "%v", res)
		assert.Contains(t, res["card_not_read"], "Ask the shop for the signed answer", "%v", res)
	}
}

// A file that is no answer does not stand in for a card shown before: one that
// could not be tied still holds its own order.
func TestAFileThatIsNoAnswerDoesNotReplaceACard(t *testing.T) {
	c := servedShopCard(t, standardhistory.Derivation5)
	c.buyerFor(t)
	dealID := packDeal(t, 900, 5000, `{"type": "purchase", "who": {"name": "Kettle", "domain": "etsy.com", "profile_id": "etsy:kettle"}, "recourse": {"rail": "card", "refundable": true}}`)
	res, err := admitWithCard(t, dealID, "--card", c.answer, "--card-anchor", c.anchor)
	require.Error(t, err)
	require.Equal(t, servedCardUntied, cardStateOf(res))
	_, err = admitWithCard(t, dealID, "--card", writeJSON(t, `{"a":1}`))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "showed a History card for this order")
	assert.Contains(t, err.Error(), "Ask the shop for the signed answer")
}

// The owner's texts name both cards, and none calls the second "full history".
func TestTheHistorySettingNamesBothCards(t *testing.T) {
	declare, show := shDeclareCommand(), shShowCommand()
	for name, text := range map[string]string{
		"declare": declare.Short, "answer": declare.Flags().Lookup("answer").Usage,
		"no-answer": declare.Flags().Lookup("no-answer").Usage, "setup": shSetupNotes, "show": show.Short,
	} {
		assert.Contains(t, text, "counts", name)
		assert.Contains(t, text, "signed checkpoints", name)
		assert.NotContains(t, strings.ToLower(text), "full history", name)
	}
	card := shCardCommand()
	for name, text := range map[string]string{"short": card.Short, "long": card.Long, "answer": cardFileFor} {
		assert.Contains(t, text, "deal respond", name)
	}
}
