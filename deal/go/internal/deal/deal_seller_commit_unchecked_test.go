// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const commitInput = `{"action":"commit","amount_minor":190000,"terms":{"item":"example bicycle","quantity":1,"price_minor":190000}}`

// sellerThreadWithPinnedChecker is a sale thread whose profile pins a rules checker that allows,
// then has its bytes swapped (an upgrade the pin does not follow).
func sellerThreadWithPinnedChecker(t *testing.T, pin func(checker string) map[string]any) (thread, checker string) {
	t.Helper()
	dealFixture(t)
	saleID, _ := newSale(t)
	thread = buyerThread(t, saleID, "buyer-b.example")
	checker = stubChecker(t, "rules", checkerPrints("allow", passFinding))
	pinChecker(t, pin(checker))
	return thread, checker
}

// A seller's commit whose rules checker changed since it was pinned is refused, not asked: the only
// option is Hold, no yes is accepted, and the failure names how to clear it (#2680). Both the older pin
// (no protocol) and a pin that names a timeout take the same path.
func TestASellersCommitWithAChangedCheckerIsRefusedAndNoYesGetsPastIt(t *testing.T) {
	for name, pin := range map[string]func(string) map[string]any{
		"older pin without a protocol": func(c string) map[string]any { return map[string]any{"command": []string{c}} },
		"pin with a timeout":           func(c string) map[string]any { return map[string]any{"command": []string{c}, "timeout": "20s"} },
	} {
		t.Run(name, func(t *testing.T) {
			thread, checker := sellerThreadWithPinnedChecker(t, pin)
			require.NoError(t, os.WriteFile(checker, []byte("#!/bin/sh\n"+checkerPrints("allow", passFinding)+"\n# updated\n"), 0o700))

			check := dealRun(t, "check", "--deal", thread, "--input", writeJSON(t, commitInput))
			require.Equal(t, "pause", check["verdict"], "%v", check)
			assert.Equal(t, []string{"Hold"}, sellerOptionLabels(t, check), "no way to say yes")
			text := approvalText(check)
			assert.Contains(t, text, "This sale can't be committed yet. Your selling rules couldn't be checked, because the rules checker changed. One of those rules stops the same item being sold twice. Nothing was committed. Re-pin the checker, then check again.")
			assert.NotContains(t, text, "deal pin --rules-checker", "the command is for the agent, not the person")
			failure, ok := check["refused"].(map[string]any)
			require.True(t, ok, "%v", check)
			assert.Equal(t, "checker_changed", failure["cause"])
			assert.Contains(t, failure["re_pin"], "deal pin --rules-checker")
			assert.Equal(t, "the person's yes", failure["re_pin_needs"])
			assert.NotContains(t, differenceTexts(check), "Your rules were not checked", "the refusal replaces the generic pause line")

			// A recorded yes does not get past it: there is no proceed to say.
			_, err := invoke(t, "", "--profile", "deal", "deal", "note", "--deal", thread, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed", "--said", "yes")
			require.Error(t, err, "a yes to a commit whose rules were not checked")
		})
	}
}

// A seller's commit whose checker cannot be run says that cause and ends with "Try again.".
func TestASellersCommitWithAnUnavailableCheckerSaysTheCauseAndTryAgain(t *testing.T) {
	thread, checker := sellerThreadWithPinnedChecker(t, func(c string) map[string]any { return map[string]any{"command": []string{c}} })
	require.NoError(t, os.Remove(checker))
	check := dealRun(t, "check", "--deal", thread, "--input", writeJSON(t, commitInput))
	require.Equal(t, "pause", check["verdict"], "%v", check)
	assert.Equal(t, []string{"Hold"}, sellerOptionLabels(t, check))
	text := approvalText(check)
	assert.Contains(t, text, "This sale can't be committed yet. Your selling rules couldn't be checked: the pinned rules checker cannot be run")
	assert.Contains(t, text, "Nothing was committed. Try again.")
	assert.NotContains(t, text, "Re-pin")
}

// Only a commit is refused: an offer on the same sale keeps today's pause with its yes, and a profile
// with no checker set up is not stopped.
func TestAnOfferWithAChangedCheckerStillPausesAndASellerWithNoCheckerIsNotStopped(t *testing.T) {
	thread, checker := sellerThreadWithPinnedChecker(t, func(c string) map[string]any { return map[string]any{"command": []string{c}} })
	require.NoError(t, os.WriteFile(checker, []byte("#!/bin/sh\n"+checkerPrints("allow", passFinding)+"\n# updated\n"), 0o700))
	offer := dealRun(t, "check", "--deal", thread, "--input", writeJSON(t, offerInput))
	require.Equal(t, "pause", offer["verdict"], "%v", offer)
	assert.Contains(t, sellerOptionLabels(t, offer), "Hold")
	assert.Greater(t, len(sellerOptionLabels(t, offer)), 1, "an offer keeps its yes")
	assert.Contains(t, differenceTexts(offer), "Your rules were not checked")
	_, refused := offer["refused"]
	assert.False(t, refused)

	dealFixture(t)
	saleID, _ := newSale(t)
	none := dealRun(t, "check", "--deal", buyerThread(t, saleID, "buyer-b.example"), "--input", writeJSON(t, commitInput))
	_, refused = none["refused"]
	assert.False(t, refused, "no checker set up: as before")
}

// The checker ran but could not evaluate the one-commitment rule: a seller's commit is refused too.
func TestASellersCommitIsRefusedWhenTheOneCommitmentRuleCouldNotBeEvaluated(t *testing.T) {
	dealFixture(t)
	saleID, _ := newSale(t)
	thread := buyerThread(t, saleID, "buyer-b.example")
	notEvaluable := `{"id":"seller/s11-one-commitment-per-sale/ab12","check":"history.one_commitment/1","verdict":"not_evaluable","reason":"no history was given"}`
	pinChecker(t, map[string]any{"command": []string{stubChecker(t, "rules-s11", checkerPrints("allow", notEvaluable))}})
	check := dealRun(t, "check", "--deal", thread, "--input", writeJSON(t, commitInput))
	require.Equal(t, "pause", check["verdict"], "%v", check)
	assert.Equal(t, []string{"Hold"}, sellerOptionLabels(t, check))
	assert.Contains(t, approvalText(check), "The rule that stops the same item being sold twice couldn't be checked. Nothing was committed. Try again.")
}
