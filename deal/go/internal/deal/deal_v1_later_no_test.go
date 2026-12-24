// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
)

// held is a paused check of the buyer's: its id (for note), digest (for settle
// and perform) and card.
type heldCheck struct{ deal, id, digest, card string }

func heldOf(t *testing.T, dealID string, out map[string]any) heldCheck {
	t.Helper()
	require.Equal(t, "pause", out["verdict"], "%v", out)
	require.Equal(t, "ticked", dealRun(t, "tick", "--now")["state"])
	h := heldCheck{deal: dealID, id: out["check_id"].(string), card: out["card"].(string)}
	withSession(t, func(s *dealSession) {
		journal, err := s.v1DealJournal(t.Context(), dealID)
		require.NoError(t, err)
		h.digest = checkDigest(t, journal)
	})
	return h
}

func (h heldCheck) answer(t *testing.T, choice, said string) map[string]any {
	t.Helper()
	out := dealRun(t, "note", "--deal", h.deal, "--kind", "approval", "--check", h.id, "--choice", choice, "--said", said, "--shown-card", shownCard(t, h.card))
	require.Equal(t, "ticked", dealRun(t, "tick", "--now")["state"])
	return out
}

func (h heldCheck) send(t *testing.T) error {
	t.Helper()
	_, err := invoke(t, "", "--profile", "deal", "deal", "settle", "--deal", h.deal, "--check", h.digest, "--sent", "--payment-ref-type", "ln.payment_hash")
	return err
}

const answeredNo = "took back a yes"

// A check made before a yes was taken back does not pay, whatever it was
// answered: it may rest on that yes.
func TestACheckMadeBeforeTheNoDoesNotPay(t *testing.T) {
	h := everydayBuyer(t)
	pinEverydayLimits(t, 7000, 10000)
	first := heldOf(t, h.dealID, everydayPayCheck(t, h.dealID, 6000, v1LnHash))
	first.answer(t, "proceed", "yes, pay it")
	second := heldOf(t, h.dealID, everydayPayCheck(t, h.dealID, 6000, v1LnHash))
	second.answer(t, "proceed", "yes, pay this one")
	require.NotEqual(t, first.digest, second.digest)
	first.answer(t, "hold", "no, do not pay")
	require.ErrorContains(t, second.send(t), answeredNo)
}

// A no after a yes stops the payment, a second yes to the same check does not
// restore it, and a new check with a new yes does (actionstate#2969).
func TestALaterNoStopsThePayment(t *testing.T) {
	h := everydayBuyer(t)
	pinEverydayLimits(t, 7000, 10000)
	first := heldOf(t, h.dealID, everydayPayCheck(t, h.dealID, 6000, v1LnHash))
	first.answer(t, "proceed", "yes, pay it")
	no := first.answer(t, "hold", "no, do not pay")
	assert.Equal(t, "", no["reason"], "the no is applied")
	assert.Contains(t, no["say"], "stopped")
	require.ErrorContains(t, first.send(t), "This send was not recorded")
	require.ErrorContains(t, first.send(t), answeredNo)

	first.answer(t, "proceed", "actually yes")
	require.ErrorContains(t, first.send(t), answeredNo)

	again := heldOf(t, h.dealID, everydayPayCheck(t, h.dealID, 6000, v1LnHash))
	again.answer(t, "proceed", "yes, pay it now")
	require.NoError(t, again.send(t))
}

// Saying no to the old check again takes nothing back from a yes given since,
// and the check that follows a no asks again.
func TestANoSaidAgainLeavesTheNewYes(t *testing.T) {
	h := everydayBuyer(t)
	pinEverydayLimits(t, 7000, 10000)
	first := heldOf(t, h.dealID, everydayPayCheck(t, h.dealID, 6000, v1LnHash))
	first.answer(t, "proceed", "yes, pay it")
	first.answer(t, "hold", "no, do not pay")
	out := everydayPayCheck(t, h.dealID, 6000, v1LnHash)
	assert.Contains(t, out["card"], "You stopped an earlier request")
	second := heldOf(t, h.dealID, out)
	second.answer(t, "proceed", "yes, this time")
	first.answer(t, "hold", "no, as I said")
	require.NoError(t, second.send(t))
}

// A first no given after another check is still applied, and a card made
// before a yes was taken back is not said to be OK'd.
func TestAnOlderCardAfterANoIsNotOKd(t *testing.T) {
	h := everydayBuyer(t)
	pinEverydayLimits(t, 7000, 10000)
	first := heldOf(t, h.dealID, everydayPayCheck(t, h.dealID, 6000, v1LnHash))
	first.answer(t, "proceed", "yes to the first")
	second := heldOf(t, h.dealID, everydayPayCheck(t, h.dealID, 6000, v1LnHash))
	no := first.answer(t, "hold", "no to the first")
	assert.Equal(t, "", no["reason"])
	late := second.answer(t, "proceed", "yes to the second")
	assert.Equal(t, false, late["proceed"], "%v", late)
	require.ErrorContains(t, second.send(t), answeredNo)
}

// An evidence note between the check and its yes does not hide that yes from a
// later no.
func TestANoStillTakesBackAYesGivenAfterEvidence(t *testing.T) {
	h := everydayBuyer(t)
	pinEverydayLimits(t, 7000, 10000)
	first := heldOf(t, h.dealID, everydayPayCheck(t, h.dealID, 6000, v1LnHash))
	dealRun(t, "note", "--deal", h.dealID, "--kind", "evidence", "--input", writeJSON(t, `{"about":"the delivery","source":"agent"}`))
	require.Equal(t, "ticked", dealRun(t, "tick", "--now")["state"])
	first.answer(t, "proceed", "yes")
	second := heldOf(t, h.dealID, everydayPayCheck(t, h.dealID, 6000, v1LnHash))
	second.answer(t, "proceed", "yes to this one")
	first.answer(t, "hold", "no to the first")
	require.ErrorContains(t, second.send(t), answeredNo)
}

// A repeated yes still pays.
func TestARepeatedYesStillPays(t *testing.T) {
	h := everydayBuyer(t)
	pinEverydayLimits(t, 7000, 10000)
	check := heldOf(t, h.dealID, everydayPayCheck(t, h.dealID, 6000, v1LnHash))
	check.answer(t, "proceed", "yes, pay it")
	check.answer(t, "proceed", "yes, I said")
	require.NoError(t, check.send(t))
}

// A no after the money was sent does not say it stopped it, and the payment is
// still recorded.
func TestANoAfterThePaymentWentSaysSo(t *testing.T) {
	h := everydayBuyer(t)
	pinEverydayLimits(t, 7000, 10000)
	check := heldOf(t, h.dealID, everydayPayCheck(t, h.dealID, 6000, v1LnHash))
	check.answer(t, "proceed", "yes, pay it")
	require.NoError(t, check.send(t))
	no := check.answer(t, "hold", "no, stop")
	assert.Contains(t, no["say"], "already been sent or done")
	assert.Contains(t, no["say"], "ask the seller for a refund")
	dealRun(t, "settle", "--deal", h.dealID, "--check", check.digest, "--status", "settled", "--out", filepath.Join(t.TempDir(), "leg.json"))
}

// A no to a check that never paid, after another check of the payment did,
// does not say nothing was paid.
func TestANoToAnotherCheckAfterPayingSaysItWent(t *testing.T) {
	h := everydayBuyer(t)
	pinEverydayLimits(t, 7000, 10000)
	first := heldOf(t, h.dealID, everydayPayCheck(t, h.dealID, 6000, v1LnHash))
	second := heldOf(t, h.dealID, everydayPayCheck(t, h.dealID, 6000, v1LnHash))
	second.answer(t, "proceed", "yes")
	require.NoError(t, second.send(t))
	no := first.answer(t, "hold", "no")
	assert.Contains(t, no["say"], "already been sent or done")
}

// A no to another payment, never made, does not say that one went.
func TestANoToAnUnpaidPaymentIsNotSaidToHaveGone(t *testing.T) {
	h := everydayBuyer(t)
	pinEverydayLimits(t, 7000, 10000)
	first := heldOf(t, h.dealID, everydayPayCheck(t, h.dealID, 6000, v1LnHash))
	second := heldOf(t, h.dealID, everydayPayCheck(t, h.dealID, 4000, "1111111111111111111111111111111111111111111111111111111111111111"))
	second.answer(t, "proceed", "yes")
	require.NoError(t, second.send(t))
	no := first.answer(t, "hold", "no")
	assert.NotContains(t, no["say"], "already been sent")
}

// The card says which it was: a yes that came after the stop did not count.
func TestTheCardAfterALateYesSaysItDidNotCount(t *testing.T) {
	h := everydayBuyer(t)
	pinEverydayLimits(t, 7000, 10000)
	first := heldOf(t, h.dealID, everydayPayCheck(t, h.dealID, 6000, v1LnHash))
	first.answer(t, "proceed", "yes")
	first.answer(t, "hold", "no")
	first.answer(t, "proceed", "yes again")
	out := everydayPayCheck(t, h.dealID, 6000, v1LnHash)
	assert.Contains(t, out["card"], "Your yes came after you stopped an earlier request")
}

// The kind of no, which the card words: a call-first answer and a no after it
// had gone are not called stopped.
func TestSaidNoToTellsTheKind(t *testing.T) {
	check := func(verdict string) sealedEvent {
		return sealedEvent{CapsuleID: "c", Event: dealEvent{Kind: "check", Check: &dealCheckResult{Action: "share_contact", Verdict: verdict}}}
	}
	answer := func(id, choice string) sealedEvent {
		return sealedEvent{CapsuleID: id, Event: dealEvent{Kind: "approval",
			Approval: &dealApproval{Check: "c", Choice: choice, Proceed: choice == "proceed", Approver: "user"}}}
	}
	act := sealedEvent{CapsuleID: "a", Event: dealEvent{Kind: "act", Act: &dealAct{Action: "share_contact", AuthorizedBy: "y"}}}
	for name, c := range map[string]struct {
		want   string
		events []sealedEvent
	}{
		"hold":                {saidStopped, []sealedEvent{check("pause"), answer("n", "hold")}},
		"call first":          {saidCalled, []sealedEvent{check("pause"), answer("v", "verify_contact")}},
		"yes after a hold":    {saidLateYes, []sealedEvent{check("pause"), answer("n", "hold"), answer("y", "proceed")}},
		"yes after a call":    {saidOther, []sealedEvent{check("pause"), answer("v", "verify_contact"), answer("y", "proceed")}},
		"a denied card's OK":  {saidOther, []sealedEvent{check("deny"), answer("n", "hold")}},
		"a no that came late": {saidTooLate, []sealedEvent{check("pause"), answer("y", "proceed"), act, answer("n", "hold")}},
		"a yes":               {"", []sealedEvent{check("pause"), answer("y", "proceed")}},
		"a valid yes to another card made before the hold": {saidStopped, []sealedEvent{check("pause"),
			{CapsuleID: "d", Event: check("pause").Event}, answer("n", "hold"),
			{CapsuleID: "y", Event: dealEvent{Kind: "approval", Approval: &dealApproval{Check: "d", Choice: "proceed", Proceed: true, Approver: "user"}}}}},
	} {
		assert.Equal(t, c.want, saidNoTo(c.events, "share_contact"), name)
	}
}

// Two commits told apart by their terms only are not one step; one payment
// reference is one payment whatever its description.
func TestSameStepReadsTheTerms(t *testing.T) {
	assert.True(t, sameStep(&dealSnapshot{Action: "pay", PaymentRef: "h", Description: "a"}, &dealSnapshot{Action: "pay", PaymentRef: "h"}))
	assert.True(t, sameStep(&dealSnapshot{Action: "pay", Description: "a"}, &dealSnapshot{Action: "pay", Description: "b"}))
	assert.True(t, sameStep(&dealSnapshot{Action: "commit"}, &dealSnapshot{Action: "commit", Terms: &dealTerms{Item: "lamp"}}), "a check that leaves the terms out")
	lamp := &dealSnapshot{Action: "commit", Terms: &dealTerms{Item: "lamp"}}
	chair := &dealSnapshot{Action: "commit", Terms: &dealTerms{Item: "chair"}}
	assert.False(t, sameStep(lamp, chair))
	assert.True(t, sameStep(lamp, &dealSnapshot{Action: "commit", Terms: &dealTerms{Item: "lamp"}}))
}

// A no after a yes stops a perform and a recorded act.
func TestALaterNoStopsPerformAndAct(t *testing.T) {
	h := everydayBuyer(t)
	pinEverydayLimits(t, 7000, 10000)
	check := heldOf(t, h.dealID, dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"commit","amount_minor":6000,"terms":{"item":"lamp","price_minor":6000,"currency":"USD"}}`)))
	check.answer(t, "proceed", "yes")
	check.answer(t, "hold", "no")
	err := dealRunErr(t, "perform", "--deal", h.dealID, "--check", check.digest, "--act", xdealv1.ActReturnUsed, "--observed", "self",
		"--out", filepath.Join(t.TempDir(), "return.json"))
	require.ErrorContains(t, err, answeredNo)
}

// An act or telling noted on a thread does not rest on a yes taken back.
func TestAuthorizeActRefusesAYesTakenBack(t *testing.T) {
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	check := sealedEvent{CapsuleID: "c", Event: dealEvent{Kind: "check", Check: &dealCheckResult{Action: "share_contact", Verdict: "pause", Snapshot: "s"}}}
	snap := sealedEvent{CapsuleID: "s", Event: dealEvent{Kind: "snapshot", Snapshot: &dealSnapshot{Action: "share_contact"}}}
	answer := func(id string, proceed bool) sealedEvent {
		choice := "hold"
		if proceed {
			choice = "proceed"
		}
		return sealedEvent{CapsuleID: id, Event: dealEvent{Kind: "approval",
			Approval: &dealApproval{Check: "c", Choice: choice, Proceed: proceed, Approver: "user"}}}
	}
	for name, events := range map[string][]sealedEvent{
		"yes then no":             {snap, check, answer("y", true), answer("n", false)},
		"yes, no, then yes again": {snap, check, answer("y", true), answer("n", false), answer("y2", true)},
	} {
		approval, reason, rule := authorizeAct(events, dealAct{Action: "share_contact"}, at)
		assert.Empty(t, approval, name)
		assert.Contains(t, reason, answeredNo, name)
		assert.Equal(t, "answer_was_not_proceed", rule, name)
	}
}
