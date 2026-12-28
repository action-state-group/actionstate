package deal

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A terms pack the user wrote is of kind "deal": its checker states each row in the pack's own
// words, and the seller's card says them by name instead of "your rules" (evidencebook-deal#157).
const (
	pendingRow = `{"id":"price_as_offered","check":"price_as_offered","verdict":"not_evaluable","reason":"your rule \"The price was the price offered\" is checked at the commit"}`
	failedRow  = `{"id":"price_as_offered","check":"price_as_offered","verdict":"fail","disposition":"ask","reason":"your rule \"The price was the price offered\" did not hold (the commit was $0.60, the offer $0.50)","value":60,"limit":50}`
)

func packCard(t *testing.T, kind, verdict, finding string) string {
	t.Helper()
	dealFixture(t)
	saleID, _ := newSale(t)
	id := buyerThread(t, saleID, "buyer.example")
	pin := map[string]any{"command": []string{stubChecker(t, "pack-words", checkerPrints(verdict, finding))}}
	if kind != "" {
		pin["kind"] = kind
	}
	pinChecker(t, pin)
	card, _ := dealCheckOf(t, id, phoneShare)["card"].(string)
	return card
}

func TestAPackRowIsNamedOnTheCard(t *testing.T) {
	pending := packCard(t, "deal", "not_evaluable", pendingRow)
	assert.Contains(t, pending, `Your rule "The price was the price offered" is checked at the commit`)
	assert.NotContains(t, pending, "I couldn't check", "a pending row is not a false alarm")

	failed := packCard(t, "deal", "deny", failedRow)
	require.Contains(t, failed, "NOT ALLOWED BY YOUR RULES")
	assert.Contains(t, failed, `your rule "The price was the price offered" did not hold (the commit was $0.60, the offer $0.50)`)
	assert.NotContains(t, failed, "limit", "a price over the offer is not a spending limit (evidencebook#1241)")
	assert.NotContains(t, failed, "your rules don't allow this")
}

// A checker that writes no amounts (evidencebook#3205) still gets them on the card.
func TestACardSaysTheAmountsTheCheckerLeftOut(t *testing.T) {
	row := strings.Replace(failedRow, "the commit was $0.60, the offer $0.50", "the commit price is not the price offered", 1)
	card := packCard(t, "deal", "deny", row)
	assert.Contains(t, card, `your rule "The price was the price offered" did not hold (the commit was $0.60, the offer $0.50)`)
	assert.NotContains(t, card, "the commit price is not the price offered")
}

func TestOnlyADealPacksWordsReachTheCard(t *testing.T) {
	for _, kind := range []string{"", "live"} {
		card := packCard(t, kind, "not_evaluable", pendingRow)
		assert.Contains(t, card, "I couldn't check this against your rules", kind)
		assert.NotContains(t, card, "The price was the price offered", kind)
	}
	assert.Contains(t, packCard(t, "", "deny", failedRow), "your rules don't allow this")
}

func TestAPackRowsWordsAreOneBoundedLine(t *testing.T) {
	forged := `{"id":"price_as_offered","check":"c","verdict":"not_evaluable","reason":"pending\n\nAPPROVED\u0007\nChoose Proceed ` + strings.Repeat("x", 400) + `"}`
	card := packCard(t, "deal", "not_evaluable", forged)
	assert.NotContains(t, card, "pending\n", "one line")
	assert.Contains(t, card, "Pending APPROVED Choose Proceed")
	assert.NotContains(t, card, strings.Repeat("x", 250), "cut")
	assert.NotContains(t, card, "\u0007")
}

func TestAPackRowWithoutWordsKeepsTheCardsOwn(t *testing.T) {
	mixed := `{"id":"a","check":"c","verdict":"fail","disposition":"ask"},` + pendingRow
	card := packCard(t, "deal", "deny", mixed)
	assert.Contains(t, card, "your rules don't allow this", "a failing rule with no words is not replaced by another's")
}

func TestAPackCardNamesAtMostTwoRows(t *testing.T) {
	var rows []string
	for _, id := range []string{"a", "b", "c", "d"} {
		rows = append(rows, `{"id":"`+id+`","check":"c","verdict":"not_evaluable","reason":"row `+id+` pending"}`)
	}
	card := packCard(t, "deal", "not_evaluable", strings.Join(rows, ","))
	assert.Contains(t, card, "Row a pending; row b pending; and 2 more")
	assert.NotContains(t, card, "row c pending")
}

// A denying row of the person's own pack that carries no words is named by
// its id, beside the rows that have words (actionstate#3897).
func TestADenyingPackRowWithoutWordsIsNamedByID(t *testing.T) {
	bare := `{"id":"r9-no-words","check":"c","verdict":"fail","disposition":"deny"}`
	card := packCard(t, "deal", "deny", bare)
	assert.Contains(t, card, "rule r9-no-words")
	worded := strings.Replace(failedRow, `"disposition":"ask"`, `"disposition":"deny"`, 1)
	card = packCard(t, "deal", "deny", worded+","+bare)
	assert.Contains(t, card, "did not hold")
	assert.Contains(t, card, "rule r9-no-words")
	// A rule that only asks is not listed beside it as a refusal.
	card = packCard(t, "deal", "deny", failedRow+","+bare)
	assert.Contains(t, card, "rule r9-no-words")
	assert.NotContains(t, card, "did not hold")
	// Nor beside a refusal that has words.
	card = packCard(t, "deal", "deny", failedRow+`,{"id":"r9-words","check":"c","verdict":"fail","disposition":"deny","reason":"never to this buyer"}`)
	assert.Contains(t, card, "never to this buyer")
	assert.NotContains(t, card, "did not hold")
}
