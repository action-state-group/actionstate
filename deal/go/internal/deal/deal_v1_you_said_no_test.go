package deal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// youSaidNoOption is the page bootstrap's own use of the option.
const youSaidNoOption = "youSaidNo: capsulectlDealPage.you_said_no"

func personAnswer(check, choice string) sealedEvent {
	return sealedEvent{Event: dealEvent{Kind: "approval", Approval: &dealApproval{Check: check, Choice: choice, Approver: "user"}}}
}

// The person's latest answer is a no (hold, by the person) and nothing is sealed: said. A later yes
// ends it, an act sealed ends it, and an answer the agent's card or a standing intent gave is not
// the person's.
func TestV1YouSaidNoIsTheLatestPersonAnswerWithNothingSealed(t *testing.T) {
	act := sealedEvent{Event: dealEvent{Kind: "act", Act: &dealAct{Action: "pay"}}}
	standing := sealedEvent{Event: dealEvent{Kind: "approval", Approval: &dealApproval{Check: "c", Choice: "hold", Approver: "standing_intent"}}}
	stale := sealedEvent{Event: dealEvent{Kind: "approval", Approval: &dealApproval{Check: "c", Choice: "hold", Approver: "user", Reason: "stale"}}}
	assert.False(t, v1YouSaidNo(nil))
	assert.True(t, v1YouSaidNo([]sealedEvent{personAnswer("c", "hold")}))
	assert.False(t, v1YouSaidNo([]sealedEvent{personAnswer("c", "hold"), personAnswer("c2", "proceed")}), "a later yes removes it")
	assert.True(t, v1YouSaidNo([]sealedEvent{personAnswer("c", "proceed"), personAnswer("c2", "hold")}), "the latest answer counts")
	assert.False(t, v1YouSaidNo([]sealedEvent{personAnswer("c", "hold"), act}), "an act is sealed")
	assert.False(t, v1YouSaidNo([]sealedEvent{standing}), "not the person's answer")
	assert.True(t, v1YouSaidNo([]sealedEvent{personAnswer("c", "hold"), stale}), "an answer that was not applied is not an answer")

	// The "you chose Hold" line is replaced by the sentence, never both.
	held := personAnswer("c", "hold")
	held.Event.Approval.ShownOptions = map[string]string{"hold": "Don't buy"}
	assert.Equal(t, []string{"you chose Don't buy"}, v1YouChose([]sealedEvent{held}, false))
	assert.Empty(t, v1YouChose([]sealedEvent{held}, true))
}

// The own page carries youSaidNo and the report you_said_no for a no with nothing sealed; a shared
// copy never carries it; a later yes removes it.
func TestV1OwnPageSaysYouSaidNoOnlyForANoAndOnlyOnOwnCopy(t *testing.T) {
	usePluginVerify(t)
	pay := `{"action":"pay","amount_minor":6000,"authorized_max_minor":6000,"terms":{"item":"lamp","price_minor":6000,"currency":"USD"},"payment_ref":"` + strings.Repeat("ab", 32) + `"}`
	dealID := noLayerAgreed(t)
	check, card := pausedV1Check(t, dealID, pay)
	out, err := invoke(t, "", "--profile", "deal", "deal", "note", "--deal", dealID, "--kind", "approval", "--check", check,
		"--choice", "hold", "--said", "no", "--shown-card", card, "--shown-options", `{"hold":"Don't buy","proceed":"Buy anyway"}`)
	require.NoError(t, err, out)
	require.Equal(t, "ticked", dealRun(t, "tick", "--now")["state"])

	report := dealRun(t, "report", "--deal", dealID)
	assert.Equal(t, true, report["you_said_no"])
	assert.NotContains(t, report, "you_chose", "the sentence replaces the line")
	own := filepath.Join(t.TempDir(), "own.html")
	dealRun(t, "report", "--deal", dealID, "--html", own)
	page, err := os.ReadFile(own)
	require.NoError(t, err)
	assert.Contains(t, withoutViewerRuntime(page), youSaidNoOption)

	shared := dealRun(t, "report", "--deal", dealID, "--share", "counterparty", "--to", "the other side", "--bundle", filepath.Join(t.TempDir(), "shared.json"))
	assert.NotContains(t, shared, "you_said_no", "no shared copy says it")
	// A page for someone else is refused outright, so its input never carries the option.
	_, err = invoke(t, "", "--profile", "deal", "deal", "report", "--deal", dealID, "--share", "counterparty", "--to", "the other side", "--html", filepath.Join(t.TempDir(), "x.html"))
	require.Error(t, err)

	// A later yes removes it.
	pay2 := `{"action":"pay","amount_minor":6100,"authorized_max_minor":6100,"terms":{"item":"lamp","price_minor":6100,"currency":"USD"},"payment_ref":"` + strings.Repeat("cd", 32) + `"}`
	check2, card2 := pausedV1Check(t, dealID, pay2)
	out, err = invoke(t, "", "--profile", "deal", "deal", "note", "--deal", dealID, "--kind", "approval", "--check", check2,
		"--choice", "proceed", "--said", "yes", "--shown-card", card2, "--shown-options", `{"hold":"Don't buy","proceed":"Buy anyway"}`)
	require.NoError(t, err, out)
	require.Equal(t, "ticked", dealRun(t, "tick", "--now")["state"])
	assert.NotContains(t, dealRun(t, "report", "--deal", dealID), "you_said_no")
}
