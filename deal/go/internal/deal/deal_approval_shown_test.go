// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const approvalShownPay = `{"action":"pay","amount_minor":6000,"authorized_max_minor":6000,"terms":{"item":"lamp","price_minor":6000,"currency":"USD"},"payment_ref":"%s"}`

func approvalShownPayInput() string {
	return strings.Replace(approvalShownPay, "%s", strings.Repeat("ab", 32), 1)
}

// `deal check --summary` prints the card and what is needed to answer it,
// without the long evaluation blocks; the default output keeps them
// (evidencebook#1701).
func TestCheckSummaryKeepsTheCardAndDropsTheRuleBlocks(t *testing.T) {
	dealID := noLayerAgreed(t)
	input := writeJSON(t, approvalShownPayInput())
	full := dealRun(t, "check", "--deal", dealID, "--input", input)
	require.Equal(t, "pause", full["verdict"], "%v", full)
	for _, k := range checkSummaryOmitted {
		if k == "picked_unattributed" || k == "check_response" {
			continue
		}
		assert.Contains(t, full, k, "the default output keeps %s", k)
	}

	short := dealRun(t, "check", "--deal", dealID, "--input", input, "--summary")
	for _, k := range checkSummaryOmitted {
		assert.NotContains(t, short, k)
	}
	for _, k := range []string{"verdict", "proceed", "card", "approval_text", "options", "check_id", "checked_at", "stale_after_minutes"} {
		assert.Contains(t, short, k)
	}
	assert.Equal(t, "pause", short["verdict"])
	assert.Equal(t, short["card"], short["approval_text"], "the question is shown whole, once, as the card")
	assert.Equal(t, 1, strings.Count(short["approval_text"].(string), "PAUSED FOR YOU"))
}

// An answer given to a card a later check replaced authorizes nothing, says
// so in words that claim nothing else, and never pays; the answer to the new
// card pays once (evidencebook#1702).
func TestAnAnswerToAReplacedCardAuthorizesNothing(t *testing.T) {
	dealID := noLayerAgreed(t)
	input := approvalShownPayInput()
	first, firstCard := pausedV1Check(t, dealID, input)
	second, secondCard := pausedV1Check(t, dealID, input)

	res, err := answer(t, dealID, first, "yes, pay the 50 cents", firstCard)
	require.NoError(t, err)
	assert.Equal(t, false, res["proceed"])
	say, _ := res["say"].(string)
	assert.Equal(t, "Something changed after I asked, so your answer didn't authorize anything. I'll check again before going on.", say)
	assert.NotContains(t, say, "paid")
	sent := []string{"settle", "--deal", dealID, "--sent", "--payment-ref-type", "ln.payment_hash", "--check"}
	assert.Contains(t, v1Err(t, append(sent, first)...), "was not applied")

	// The same words typed again to the new card apply, once.
	res, err = answer(t, dealID, second, "yes, pay the 50 cents", secondCard)
	require.NoError(t, err)
	require.Equal(t, true, res["proceed"], "%v", res)
	dealRun(t, append(sent, second)...)

	// A later yes to the paid card pays at most once: the settle is not sent twice.
	assert.Contains(t, v1Err(t, append(sent, second)...), "is in flight")

	// A second submission to the answered card says it was already answered.
	res, err = answer(t, dealID, second, "yes", secondCard)
	require.NoError(t, err)
	assert.Equal(t, false, res["proceed"])
	assert.Equal(t, "That question was already answered, so your new answer didn't authorize anything.", res["say"])
}

// The skill tells the agent to run the check with --summary, show the card
// alone first, and discard an answer typed before the card was shown.
func TestTheSkillShowsTheCardFirstAndDiscardsAnEarlyAnswer(t *testing.T) {
	skill, err := os.ReadFile("../../../../skills/deal/SKILL.md")
	require.NoError(t, err)
	purchase, err := os.ReadFile("../../../../skills/deal/references/purchase.md")
	require.NoError(t, err)
	for name, text := range map[string]string{"SKILL.md": string(skill), "purchase.md": string(purchase)} {
		assert.Contains(t, text, "--summary", name)
		assert.Contains(t, text, "An answer belongs to the card it was given to", name)
	}
	assert.Contains(t, string(skill), "it didn't count. Nothing has been paid for it.")
	assert.Contains(t, string(skill), "after the current card was shown")
	assert.Contains(t, string(skill), "seal that answer against the old")
	assert.Contains(t, string(skill), "a clear yes is the proceed")
	assert.Contains(t, string(skill), "the check's `closing_question`, exactly as given")
	assert.Contains(t, string(skill), "That order was held, so your yes\n  didn't pay anything. I'll check again and ask you once more.")
}

// On a typed deal the check response carries a finding per difference; the
// summary leaves it out and the default output keeps it.
func TestCheckSummaryOmitsTheTypedCheckResponse(t *testing.T) {
	id := stickerDeal(t, "card", true)
	pinChecker(t, map[string]any{"command": []string{stubChecker(t, "rules-deny", checkerPrints("deny", denyFinding))}})
	input := writeJSON(t, payCheck("card", 454, 480))
	assert.Contains(t, dealRun(t, "check", "--deal", id, "--input", input), "check_response")
	assert.NotContains(t, dealRun(t, "check", "--deal", id, "--input", input, "--summary"), "check_response")
}

// A yes after a sealed hold answers no open card: it is marked already
// answered, authorizes nothing and pays nothing; the fresh check's card is
// the one a yes pays, once (evidencebook#1702).
func TestAYesAfterAHoldPaysNothingAndTheFreshCardPaysOnce(t *testing.T) {
	dealID := noLayerAgreed(t)
	input := approvalShownPayInput()
	first, firstCard := pausedV1Check(t, dealID, input)
	hold := []string{"--profile", "deal", "deal", "note", "--deal", dealID, "--kind", "approval", "--check", first, "--choice", "hold", "--said", "no", "--shown-card", firstCard}
	_, err := invoke(t, "", hold...)
	require.NoError(t, err)

	res, err := answer(t, dealID, first, "yes", firstCard)
	require.NoError(t, err)
	assert.Equal(t, false, res["proceed"])
	assert.Equal(t, "That question was already answered, so your new answer didn't authorize anything.", res["say"])
	sent := []string{"settle", "--deal", dealID, "--sent", "--payment-ref-type", "ln.payment_hash", "--check"}
	assert.Contains(t, v1Err(t, append(sent, first)...), "not authorized")

	second, secondCard := pausedV1Check(t, dealID, input)
	res, err = answer(t, dealID, second, "yes", secondCard)
	require.NoError(t, err)
	require.Equal(t, true, res["proceed"], "%v", res)
	dealRun(t, append(sent, second)...)
	assert.Contains(t, v1Err(t, append(sent, second)...), "is in flight")
}
