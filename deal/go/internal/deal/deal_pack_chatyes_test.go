package deal

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	evidencecli "github.com/action-state-group/capsule-evidence/capsulectl/cli"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const chatWords = "yes, approve the retail rules, Maya's own words 7f3a"

func chatApprove(t *testing.T) map[string]any {
	t.Helper()
	return dealRun(t, "pack", "approve", "--pack", retailPackPath(t), "--chat-yes", chatWords)
}

// A yes in chat approves the retail rules where the person pinned no key of
// their own; it is recorded as the agent's record (not the person's signed
// answer), the receipt says so, and the person's words stay in the profile's own
// check log: no admission event or admit repeats them.
func TestAChatYesApprovesTheRetailRulesAndItsWordsStayOnTheOwnCopy(t *testing.T) {
	newV1Side(t)
	res := chatApprove(t)
	id, _ := res["approval"].(string)
	require.NotEmpty(t, id)
	note := res["note"].(string)
	assert.Contains(t, note, "You approved these rules in chat on ")
	assert.Contains(t, note, "and your agent recorded it. It isn't signed with a key of your own.")
	assert.NotContains(t, note, chatWords)

	// The record carries the decision and the words; it says no person signed.
	var own string
	for _, c := range checkLogCapsules(t) {
		raw, _ := json.Marshal(c.Payload)
		if strings.Contains(string(raw), chatWords) {
			own = string(raw)
			assert.Contains(t, string(raw), decisionChatYes)
			assert.NotContains(t, string(raw), `"allow_by_human"`)
			assert.NotContains(t, string(raw), "human_answer")
		}
	}
	require.NotEmpty(t, own, "the person's words are kept on the profile's own check log")

	// Standing: the same approval again seals nothing new.
	again := chatApprove(t)
	assert.Equal(t, id, again["approval"])

	// An admission under it names the record's id only, and nothing a copy of the
	// deal or its admit carries holds the words.
	dealID := packDeal(t, 4000, 5000, v1Opening)
	adm := dealRun(t, "admit", "--deal", dealID, "--pack", retailPackPath(t))
	assert.Equal(t, "GO", adm["verdict"])
	evs := admissionEvents(t, dealID)
	require.Len(t, evs, 1)
	assert.Equal(t, id, evs[0].Approval)
	shared, err := json.Marshal([]any{evs, admitOf(t, adm["admit"].(string))})
	require.NoError(t, err)
	assert.NotContains(t, string(shared), chatWords)
	assert.NotContains(t, string(shared), "Maya")
}

func TestAChatYesIsWithdrawnWithNoKeyAndThenApprovesNothing(t *testing.T) {
	newV1Side(t)
	id := chatApprove(t)["approval"]
	w := dealRun(t, "pack", "withdraw", "--pack", retailPackPath(t))
	assert.Equal(t, id, w["withdrawn"])
	dealID := packDeal(t, 4000, 5000, v1Opening)
	assert.Contains(t, v1Err(t, "admit", "--deal", dealID, "--pack", retailPackPath(t)), "has not approved")
}

// Where the person's own approver key is pinned, the chat way is refused and the
// message names the signed way.
func TestAChatYesIsRefusedWhereAnApproverKeyIsPinned(t *testing.T) {
	newV1Side(t)
	pinApprover(t)
	msg := v1Err(t, "pack", "approve", "--pack", retailPackPath(t), "--chat-yes", chatWords)
	assert.Contains(t, msg, "signed answer")
	assert.Contains(t, msg, "--approval")
	assert.Contains(t, v1Err(t, "pack", "approve", "--pack", retailPackPath(t), "--chat-yes", "yes", "--approval", "x"), "give one")
}

// A chat approval ends once the person pins their own approver key: the signed
// approval is asked for again.
func TestAChatYesEndsWhenThePersonPinsTheirOwnKey(t *testing.T) {
	newV1Side(t)
	chatApprove(t)
	dealID := packDeal(t, 4000, 5000, v1Opening)
	dealRun(t, "admit", "--deal", dealID, "--pack", retailPackPath(t))
	keys := pinApprover(t)
	other := packDeal(t, 4000, 5000, v1Opening)
	assert.Contains(t, v1Err(t, "admit", "--deal", other, "--pack", retailPackPath(t)), "has not approved")
	out, err := approveRetail(t, keys, "allow")
	require.NoError(t, err, out)
	dealRun(t, "admit", "--deal", other, "--pack", retailPackPath(t))
}

// A chat yes never takes a shop off the deny list: it creates the list at most,
// and an undeny record that rests on it removes nothing.
func TestAChatYesTakesNoShopOffTheDenyList(t *testing.T) {
	newV1Side(t)
	dealRun(t, "pack", "deny", "--domain", "shop.kettle.example")
	chatApprove(t)
	withSession(t, func(s *dealSession) {
		c, err := s.packChecker(t.Context())
		require.NoError(t, err)
		entries, err := s.packEntries(t.Context(), c)
		require.NoError(t, err)
		list := s.readDenyList(t.Context(), c, entries)
		require.True(t, list.denies([]string{"domain:kettle.example"}))
		ids := list.matching([]string{"domain:kettle.example"})
		// An undeny entry that claims a chat yes, with the digest its own removal makes.
		d, _, err := packActionDigest(packActionUndeny, map[string]any{"remove_from_deny_list": ids, "shop": []string{"domain:kettle.example"}})
		require.NoError(t, err)
		forged := packEntry{id: "x", pos: len(entries), payload: map[string]any{"action_name": packActionUndeny, "decision": decisionChatYes,
			"action_digest": d, "removes": toAny(ids), "shop": []any{"domain:kettle.example"}}}
		assert.True(t, s.readDenyList(t.Context(), c, append(entries, forged)).denies([]string{"domain:kettle.example"}))
	})
	// And the removal still asks for the person's signed answer.
	assert.Contains(t, v1Err(t, "pack", "deny", "--domain", "kettle.example", "--remove"), "approver key")
}

func toAny(in []string) []any {
	out := make([]any, len(in))
	for i, s := range in {
		out[i] = s
	}
	return out
}

func TestTheChatYesReceiptNeverSaysThePersonSigned(t *testing.T) {
	own := chatYesReceipt(true, sideOf(false), "2026-12-22")
	other := chatYesReceipt(false, sideOf(false), "2026-12-22")
	assert.Equal(t, "You approved these rules in chat on 2026-12-22, and your agent recorded it. It isn't signed with a key of your own.", own)
	assert.Equal(t, "The buyer's agent recorded that the buyer approved these rules in chat on 2026-12-22. The buyer did not sign this approval.", other)
}

// --show-card prints the card and whether a chat yes can approve here; it seals nothing.
func TestShowCardSaysWhetherAChatYesCanApproveAndSealsNothing(t *testing.T) {
	newV1Side(t)
	before := len(checkLogCapsules(t))
	out := dealRun(t, "pack", "approve", "--pack", retailPackPath(t), "--show-card")
	assert.Contains(t, out["card"], "Approve the shopping rules")
	assert.Equal(t, true, out["chat_yes"])
	assert.Equal(t, before, len(checkLogCapsules(t)), "nothing sealed")
	id := chatApprove(t)["approval"]
	out = dealRun(t, "pack", "approve", "--pack", retailPackPath(t), "--show-card")
	assert.Equal(t, id, out["approval"])
	assert.Error(t, dealRunErr(t, "pack", "approve", "--pack", retailPackPath(t), "--show-card", "--chat-yes", "yes"))
}

// The report says, beside itself, that the approval was a yes in chat the agent recorded: the own
// copy in the person's terms, a shared copy in the buyer's, neither says anyone signed, and the
// person's words are in neither.
func TestTheReportSaysTheRulesWereApprovedByAChatYes(t *testing.T) {
	newV1Side(t)
	chatApprove(t)
	dealID := packDeal(t, 4000, 5000, v1Opening)
	dealRun(t, "admit", "--deal", dealID, "--pack", retailPackPath(t))
	dealRun(t, "agree", offerOf(t, dealID), "--out", filepath.Join(t.TempDir(), "agreement.json"))
	clockAt(t, evidencecli.Clock().Add(time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	own := dealRun(t, "report", "--deal", dealID)
	note, _ := own["rules_approval_note"].(string)
	assert.Contains(t, note, "You approved these rules in chat on ")
	assert.Contains(t, note, "and your agent recorded it. It isn't signed with a key of your own.")
	other := dealRun(t, "report", "--deal", dealID, "--share", "counterparty", "--to", "the seller", "--out", filepath.Join(t.TempDir(), "copy.json"))
	note, _ = other["rules_approval_note"].(string)
	assert.Contains(t, note, "The buyer's agent recorded that the buyer approved these rules in chat on ")
	assert.Contains(t, note, "The buyer did not sign this approval.")
	raw, err := json.Marshal([]any{own, other})
	require.NoError(t, err)
	assert.NotContains(t, string(raw), chatWords)
}

// Once the person's own key has signed anything after a chat yes, that chat yes never counts again, even
// when the key is later unpinned (nothing falls back in silence); a key pinned and removed with nothing
// signed in between leaves the chat yes standing, as the doc says.
func TestAChatYesNeverCountsAgainOnceTheBookHoldsASignedAnswerAfterIt(t *testing.T) {
	t.Run("a signed approval after it", func(t *testing.T) {
		newV1Side(t)
		chatApprove(t)
		keys := pinApprover(t)
		out, err := approveRetail(t, keys, "allow")
		require.NoError(t, err, out)
		dealRun(t, "pack", "withdraw", "--pack", retailPackPath(t)) // the signed approval is withdrawn
		unpinChecker(t)                                             // the key is unpinned again
		other := packDeal(t, 4000, 5000, v1Opening)
		assert.Contains(t, v1Err(t, "admit", "--deal", other, "--pack", retailPackPath(t)), "has not approved", "the old chat yes does not come back")
	})
	t.Run("a key pinned and removed with nothing signed", func(t *testing.T) {
		newV1Side(t)
		id := chatApprove(t)["approval"]
		pinApprover(t)
		unpinChecker(t)
		assert.Equal(t, id, chatApprove(t)["approval"], "the book holds nothing signed, so the chat yes stands as it did")
	})
}

// unpinChecker removes the profile's check plugin pin, as the person (or an operator) would.
func unpinChecker(t *testing.T) {
	t.Helper()
	out, err := invoke(t, "", "--profile", "deal", "deal", "profile", "update", "--rules-checker", "")
	if err != nil {
		out, err = invoke(t, "", "--profile", "deal", "profile", "update", "--rules-checker", "")
	}
	require.NoError(t, err, out)
}

// chatYesRecord is a chat yes' own record, as the log holds it, for the two places that take a signed
// answer by file: it is the agent-signed record of an approval, never the person's answer.
func chatYesRecord(t *testing.T) string {
	t.Helper()
	var path string
	withSession(t, func(s *dealSession) {
		c, err := s.packChecker(t.Context())
		require.NoError(t, err)
		_, _, err = c.SealActionRecord(t.Context(), strings.Repeat("cd", 32), map[string]any{
			"action_name": packActionApprove, "decision": decisionChatYes, "ran": true, "check": "chat_yes",
			"chat_yes": map[string]any{"words": chatWords, "recorded_by": "agent", "signed_by_person": false}})
		require.NoError(t, err)
	})
	caps := checkLogCapsules(t)
	path = answerFile(t, caps[len(caps)-1].Record)
	return path
}

// A chat yes's record handed to the two places that take the person's signed answer by file (taking a
// shop off the deny list, releasing a held payment) is refused: the agent's own key is never an approver.
func TestAChatYesRecordIsRefusedWhereASignedAnswerIsTaken(t *testing.T) {
	t.Run("taking a shop off the deny list", func(t *testing.T) {
		newV1Side(t)
		dealRun(t, "pack", "deny", "--domain", "kettle.example")
		chatApprove(t)
		file := chatYesRecord(t)
		pinApprover(t)
		_, err := invoke(t, "", "--profile", "deal", "deal", "pack", "deny", "--domain", "kettle.example", "--remove", "--approval", file)
		require.Error(t, err)
		t.Log("undeny refusal:", err)
		withSession(t, func(s *dealSession) {
			c, err := s.packChecker(t.Context())
			require.NoError(t, err)
			entries, err := s.packEntries(t.Context(), c)
			require.NoError(t, err)
			assert.True(t, s.readDenyList(t.Context(), c, entries).denies([]string{"domain:kettle.example"}), "the shop is still on the list")
		})
	})
	t.Run("releasing a held payment", func(t *testing.T) {
		h, check, _, _ := askHuman(t)
		file := chatYesRecord(t)
		_, err := invoke(t, "", sentArgs(h, check, "--approval", file)...)
		require.Error(t, err)
		t.Log("release refusal:", err)
		noSideEffect(t, h, check)
	})
}

// Only a signed approval of the rules ends a chat yes for good: a signed removal from the deny list
// after it leaves it standing (Sherlock cfdeacae).
func TestASignedRemovalFromTheDenyListDoesNotEndAChatYes(t *testing.T) {
	entries := []packEntry{
		{id: "a", pos: 0, payload: map[string]any{"action_name": packActionApprove, "decision": decisionChatYes}},
		{id: "b", pos: 1, payload: map[string]any{"action_name": packActionUndeny, "decision": "allow_by_human"}},
	}
	assert.False(t, signedAfter(entries, 0), "a signed undeny says nothing about the rules")
	entries = append(entries, packEntry{id: "c", pos: 2, payload: map[string]any{"action_name": packActionApprove, "decision": "allow_by_human"}})
	assert.True(t, signedAfter(entries, 0), "a signed approval of the rules ends it")
}

// The evening of Dec 22 in Chicago is Dec 23 in UTC: your own copy says your day and names its zone,
// a copy for someone else says the UTC day and says it is UTC.
func TestAChatYesDayIsTheReadersDayOnTheirOwnCopyAndUTCOnOthers(t *testing.T) {
	chicago, err := time.LoadLocation("America/Chicago")
	require.NoError(t, err)
	local := time.Local
	time.Local = chicago
	t.Cleanup(func() { time.Local = local })
	at := time.Date(2026, 12, 23, 1, 30, 0, 0, time.UTC)
	assert.Equal(t, "2026-12-22 CST", chatYesDay(true, at))
	assert.Equal(t, "2026-12-23 UTC", chatYesDay(false, at))
}
