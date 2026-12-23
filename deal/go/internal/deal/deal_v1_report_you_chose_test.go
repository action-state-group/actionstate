package deal

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The x-deal-v1 report says what the person chose, in the labels the host
// showed (evidencebook#1590), as the x-deal-v0 report does: in the holder's
// own copy only, and an answer given without the host's labels falls back to
// the check's own option label.
func TestTheV1ReportSaysWhatThePersonChose(t *testing.T) {
	pay := `{"action":"pay","amount_minor":6000,"authorized_max_minor":6000,"terms":{"item":"lamp","price_minor":6000,"currency":"USD"},"payment_ref":"` + strings.Repeat("ab", 32) + `"}`
	dealID := noLayerAgreed(t)
	check, card := pausedV1Check(t, dealID, pay)
	out, err := invoke(t, "", "--profile", "deal", "deal", "note", "--deal", dealID, "--kind", "approval", "--check", check,
		"--choice", "proceed", "--said", "yes", "--shown-card", card, "--shown-options", `{"hold":"Don't buy","proceed":"Buy anyway"}`)
	require.NoError(t, err, out)
	require.Equal(t, "ticked", dealRun(t, "tick", "--now")["state"])

	keep := dealRun(t, "report", "--deal", dealID)
	assert.Equal(t, []any{"you chose Buy anyway"}, keep["you_chose"])

	shared := dealRun(t, "report", "--deal", dealID, "--share", "counterparty", "--to", "the other side", "--bundle", filepath.Join(t.TempDir(), "shared.json"))
	assert.NotContains(t, shared, "you_chose", "no shared copy says what you chose")
}

// With no labels from the host, the report says nothing of what was chosen: the check's own option
// label may never have been on the person's screen. (Sherlock, a Muse rehearsal: a missing
// shown_options does not prove that no button was shown, so the line is left out, not reworded.)
func TestTheV1ReportSaysNothingOfAChoiceWithNoShownLabel(t *testing.T) {
	pay := `{"action":"pay","amount_minor":6000,"authorized_max_minor":6000,"terms":{"item":"lamp","price_minor":6000,"currency":"USD"},"payment_ref":"` + strings.Repeat("ab", 32) + `"}`
	dealID := noLayerAgreed(t)
	check, card := pausedV1Check(t, dealID, pay)
	_, err := answer(t, dealID, check, "yes", card)
	require.NoError(t, err)
	require.Equal(t, "ticked", dealRun(t, "tick", "--now")["state"])
	got, _ := dealRun(t, "report", "--deal", dealID)["you_chose"].([]any)
	assert.Empty(t, got, "no label the host showed: no 'you chose' line")
}

// The --bundle help says what an adjudicator's copy carries (evidencebook#1591,
// Sherlock2's ruling): the offer is not in it, and is sent beside it.
func TestTheBundleHelpSaysTheAdjudicatorCopyCarriesNoOffer(t *testing.T) {
	help, err := invoke(t, "", "--profile", "deal", "deal", "report", "--help")
	require.NoError(t, err)
	flat := strings.Join(strings.Fields(help), " ")
	assert.Contains(t, flat, "an adjudicator's copy carries no offer record: send the signed offer beside it")
	assert.NotContains(t, flat, "an adjudicator sees all of it")
}

// The respond help names the /5 card and says what waits and what is refused
// (Sherlock2's wording of the two conditions).
func TestRespondHelpNamesTheHistoryCardConditions(t *testing.T) {
	help, err := invoke(t, "", "--profile", "deal", "deal", "respond", "--help")
	require.NoError(t, err)
	flat := strings.Join(strings.Fields(help), " ")
	assert.True(t, strings.HasPrefix(help, "Answer a"), "the help opens with its summary line, not blank lines")
	assert.Contains(t, flat, "standard_history/5")
	assert.Contains(t, flat, "waits until every configured witness has registered that checkpoint and the earlier ones")
	assert.Contains(t, flat, "every later request for it is answered with the same card; after you change either, requests are refused with coverage_unsatisfiable until the next deal tick.")
}

// --requester says on a deal who gets the copy, and that it is needed: the core's words are about an
// evidence store, where the flag is optional (#2657). The refusal without it is the same fact.
func TestRespondHelpSaysWhoTheCopyIsSharedWith(t *testing.T) {
	help, err := invoke(t, "", "--profile", "deal", "deal", "respond", "--help")
	require.NoError(t, err)
	flat := strings.Join(strings.Fields(help), " ")
	assert.Contains(t, flat, "--requester string Who the copy, or the History card, is shared with (required): the requester's identity, as you authenticated it")
	assert.NotContains(t, flat, "without it only public subjects")
	assert.ErrorContains(t, dealRespond(respondCommand(), cli.Profile{}, []byte("{}"), "", ""), "--requester is required on a deal profile")
}

// Only the person's own, applied answer to a check has a line, and never an
// internal option id: a standing intent's answer, an agent card's, one not
// applied, and one with no label to name have none.
func TestV1YouChoseSkipsWhatThePersonDidNotChoose(t *testing.T) {
	ev := func(a dealApproval) sealedEvent { return sealedEvent{Event: dealEvent{Kind: "approval", Approval: &a}} }
	events := []sealedEvent{
		ev(dealApproval{Check: "c", Choice: "proceed", Approver: "user", ShownOptions: map[string]string{"proceed": "Buy anyway"}}),
		ev(dealApproval{Check: "c", Choice: "proceed", Approver: "standing_intent"}),
		ev(dealApproval{Check: "c", Choice: "proceed", Approver: "agent_card", ShownOptions: map[string]string{"proceed": "Go"}}),
		ev(dealApproval{Check: "c", Choice: "proceed", Approver: "user", Reason: "stale", ShownOptions: map[string]string{"proceed": "Late"}}),
		ev(dealApproval{Check: "none", Choice: "confirm_limits", Approver: "user"}),
	}
	assert.Equal(t, []string{"you chose Buy anyway"}, v1YouChose(events, false))
}
