package deal

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Only our check-adapter's hold over the rules is answered in chat: another
// plugin reusing its reason codes is not taken for it (actionstate#3037).
func TestOurRulesHoldIsToldByThePinsCommand(t *testing.T) {
	dir := t.TempDir()
	self, other := filepath.Join(dir, "capsulectl-deal-renamed"), filepath.Join(dir, "capsulectl-deal")
	require.NoError(t, os.WriteFile(self, []byte("ours"), 0o700))
	require.NoError(t, os.WriteFile(other, []byte("ours"), 0o700))
	was := adapterSelf
	t.Cleanup(func() { adapterSelf = was })
	adapterSelf = func() (string, error) { return self, nil }

	ours := []string{self, checkAdapterName, "--inner-pin", "/p/x"}
	rules := []string{"rules_escalate: rules: escalate", "not_evaluable: rules: not_evaluable"}
	assert.True(t, ourRulesHold(ours, rules))
	assert.False(t, ourRulesHold([]string{other, checkAdapterName}, rules), "another file, whatever its name and bytes")
	assert.False(t, ourRulesHold([]string{self, "something"}, rules))
	assert.False(t, ourRulesHold(ours, append(rules, "needs_manager: ask")))
	assert.False(t, ourRulesHold(ours, nil))
}

// recheckAndAgree takes a new card and the person's yes to it, and returns
// that check's id.
func recheckAndAgree(t *testing.T, h *handshakeV1) string {
	t.Helper()
	c := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+strings.Repeat("ab", 32)+`"`)))
	card, _ := c["card"].(string)
	_, err := answerCheck(t, h.dealID, c["check_id"].(string), "yes", card)
	require.NoError(t, err)
	var d string
	withSession(t, func(s *dealSession) {
		journal, err := s.v1DealJournal(t.Context(), h.dealID)
		require.NoError(t, err)
		d = checkDigest(t, journal)
	})
	return d
}

// Our adapter's hold asks for a new card and a yes, which it then allows,
// with no signed answer (actionstate#3037).
func TestOurHoldIsSettledByANewCardAndAYes(t *testing.T) {
	for name, later := range map[string]string{
		"escalate":      checkerPrints("escalate", newFinding),
		"not evaluable": checkerPrints("not_evaluable", `{"id":"per-purchase","check":"caps/1","verdict":"not_evaluable"}`),
	} {
		t.Run(name, func(t *testing.T) {
			h, check, _ := contractChecked(t, checkerPrints("allow", passFinding), later, nil)
			out, err := invoke(t, "", sentArgs(h, check)...)
			require.ErrorIs(t, err, cli.ErrPaused)
			assert.Contains(t, out, "run `deal check` again now")
			assert.NotContains(t, out, "--approval")
			assert.NotContains(t, out, "signed")
			out, err = invoke(t, "", sentArgs(h, recheckAndAgree(t, h))...)
			require.NoError(t, err, out)
		})
	}
}

// A check that still asks after the person's yes takes the signed path: they
// are not asked for a second plain yes, and nothing is sent without their
// signature.
func TestAHoldAfterAnAnswerTakesTheSignedPath(t *testing.T) {
	// The runner runs a verified copy of the stub, so the count has its own path.
	n := filepath.Join(t.TempDir(), "n")
	count := `m=$(cat "` + n + `" 2>/dev/null || echo 0); m=$((m+1)); echo $m > "` + n + `"; `
	// Every run finds something new, so the adapter keeps asking.
	later := count + `printf '{"schema":"external-check-result/v0","ruleset_id":"example-rules/1.0.0","definition_digest":"` + exampleRulesDigest +
		`","verdict":"escalate","findings":[{"id":"new-%s","check":"caps/1","verdict":"fail"}]}' "$m"`
	h, check, _ := contractChecked(t, checkerPrints("allow", passFinding), later, nil)
	_, err := invoke(t, "", sentArgs(h, check)...)
	require.ErrorIs(t, err, cli.ErrPaused)
	again := recheckAndAgree(t, h)
	out, err := invoke(t, "", sentArgs(h, again)...)
	require.ErrorIs(t, err, cli.ErrPaused, out)
	assert.Contains(t, out, "signed with your own key, and a yes in chat doesn't count")
	assert.Contains(t, out, "--approval")
	noSideEffect(t, h, again)
}

// A check that passed on its own is approved by the standing intent: the
// person was not asked, so a later hold is still answered in chat.
func TestAnAutomaticApprovalIsNotThePersonsAnswer(t *testing.T) {
	h, check, _ := contractChecked(t, checkerPrints("allow", passFinding), checkerPrints("escalate", newFinding), nil)
	_, err := invoke(t, "", sentArgs(h, check)...)
	require.ErrorIs(t, err, cli.ErrPaused)
	// checkLogCapsules opens its own session, so it is read first.
	var action string
	for _, c := range checkLogCapsules(t) {
		if name, ok := c.Payload["action_name"].(string); ok {
			action = name
		}
	}
	require.NotEmpty(t, action)
	withSession(t, func(s *dealSession) {
		events := []sealedEvent{
			{Digest: check}, // what the held send names
			{CapsuleID: "c1", Event: dealEvent{Check: &dealCheckResult{}}},
			{Digest: "now"}, // what the send being judged names
			{CapsuleID: "c2", Event: dealEvent{Check: &dealCheckResult{}}},
			{Event: dealEvent{Approval: &dealApproval{Check: "c2", Proceed: true, Approver: "standing_intent"}}},
		}
		s.contract = &checkContract{}
		checker, err := s.checker(t.Context())
		require.NoError(t, err)
		answered := func() bool { return heldAfterAnAnswer(t.Context(), checker.Log, events, h.dealID, action, "now") }
		assert.False(t, answered())
		events[4].Event.Approval.Approver = "user"
		assert.True(t, answered())
		events[4].Event.Approval.Check = "c1"
		assert.False(t, answered(), "a yes to an earlier card")
	})
}
