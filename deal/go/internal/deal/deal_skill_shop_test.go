// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The skill leads an agent to the shop page before it reads a shop, never past
// the order of a test payment, and not into a stop on an answer with a result.
func TestSkillLeadsToTheShopPage(t *testing.T) {
	flat := func(file string) string { return strings.Join(strings.Fields(readSkillText(t, file)), " ") }
	purchase, skill, shop := flat("references/purchase.md"), flat("SKILL.md"), flat("references/shop.md")

	first := strings.Index(purchase, "](shop.md)")
	require.Positive(t, first, "purchase.md names shop.md")
	assert.Less(t, first, strings.Index(purchase, "2. **The offer.**"))
	assert.NotContains(t, purchase, "go straight to `--status settled`")
	for _, does := range []string{"place the order when it names `deal shop order`", "stop when it says to order nothing", "run `--status settled` only when it tells you to"} {
		assert.Contains(t, purchase, does)
	}
	offer := strings.Index(shop, "Offer what the cart printed")
	stop := strings.Index(shop, "make no offer: tell the user that you can't place this order, and stop")
	require.Positive(t, stop, "a cart the tool cannot compare stops the purchase")
	assert.Less(t, stop, offer)

	for _, rule := range []string{"the step could not be recorded.", "every other command that exits non-zero hold, as above"} {
		_, after, ok := strings.Cut(skill, rule)
		require.True(t, ok, rule)
		assert.Contains(t, after[:120], "`deal shop` output with a `result`", rule)
		assert.Contains(t, after[:220], "`deal settle --sent` at a test shop refused as sent already, with a `Next:`", rule)
	}
	// What each answer tells the agent to do, or not to do.
	for _, row := range []struct{ result, does string }{
		{shopPlaced, "record it as `next` says. Only this means that the approved order is placed"},
		{shopNotOrdered, "First `--status failed`"},
		{shopAskDetails, "run the same command again"},
		{shopRefused, "the shop got the address. First `--status failed`"},
		{shopNotPaid + "`, `" + shopUnknown, "never sends a second one"},
		{shopDifferent + "`, from `shop cart", "a new check cannot help. Tell the user which part, and stop"},
		{shopDifferent + "`, from `shop order", "the order exists at the shop. Don't order again."},
	} {
		_, after, ok := strings.Cut(shop, "| `"+row.result+"`")
		require.True(t, ok, "the page says what to do on %s", row.result)
		cell, _, _ := strings.Cut(strings.TrimPrefix(after, " |"), " |")
		assert.Contains(t, cell, row.does, row.result)
	}

	assert.Contains(t, shop, "the payment is recorded as sent already: do what its `Next:` says, and nothing else")
	assert.Contains(t, shop, "go on only after the user said yes to the new amount, even when the check passes by itself")
	assert.Contains(t, purchase, "a test payment (`simulated`)")
	assert.Contains(t, shop, "Say its `say`, once for each deal")

	// The order of the steps: nothing leaves before the payment is recorded
	// as sent, and the refund page is read again before the check.
	at := -1
	for _, step := range []string{"deal shop open --origin", "deal shop fetch --hold", "deal shop seal --hold HOLD --deal ID", "Before every pay check, fetch the refund page once more",
		"ask whether they still want it", "never fill or send that form", "Note no disclosure yourself", "**Check and answer**", "deal shop cart --hold HOLD --check CHECK_ID", "`deal settle --sent`", "deal shop order --hold HOLD --check CHECK_ID"} {
		next := strings.Index(shop[at+1:], step)
		require.GreaterOrEqual(t, next, 0, "in this order: %s", step)
		at += 1 + next
	}
}
