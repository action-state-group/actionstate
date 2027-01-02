package deal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	evidencecli "github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// pinNoKey pins a check plugin with pin's other members.
func pinNoKey(t *testing.T, pin map[string]any) {
	t.Helper()
	stub := homeStub(t, "no-approver-stub", "echo '{}'")
	trustRoots(t, filepath.Dir(stub))
	pin["command"] = []string{stub}
	pinChecker(t, pin)
}

// Without a key of the person's, `deal pack approve --pack PACK` shows the card
// and the command that takes a yes in chat, and that very command approves the
// rules the card showed. Nothing tells the person of a key (actionstate#4601).
func TestPackApproveWithoutAKeyAsksForAYesInChat(t *testing.T) {
	for pinned, pin := range map[string]func(*testing.T){
		"no check pinned":           func(*testing.T) {},
		"a check without a key":     func(t *testing.T) { pinNoKey(t, map[string]any{"protocol": evidencecli.CheckProtocol}) },
		"a check in the older form": func(t *testing.T) { pinNoKey(t, map[string]any{}) },
	} {
		for rules, c := range map[string]struct {
			pack    func(*testing.T) string
			amounts []string
			flags   string
		}{
			"shopping":               {retailPackPath, nil, ""},
			"business":               {businessPackPath, nil, ""},
			"selling":                {testSellerPack, nil, " --under-missed 10 --under-no-card 1000 --under-card 10000"},
			"selling, other amounts": {testSellerPack, []string{"--under-no-card", "100"}, " --under-missed 10 --under-no-card 100 --under-card 10000"},
		} {
			t.Run(rules+", "+pinned, func(t *testing.T) {
				newV1Side(t)
				pin(t)
				pack := c.pack(t)
				ask := append([]string{"pack", "approve", "--pack", pack}, c.amounts...)
				got := dealRun(t, ask...)
				assert.Equal(t, true, got["chat_yes"])
				assert.NotContains(t, got, "check_answer")
				noted := 0
				for _, c := range checkLogCapsules(t) {
					if raw, err := json.Marshal(c.Payload); err == nil && strings.Contains(string(raw), packActionShown) {
						noted++
					}
				}
				assert.Equal(t, rules != "shopping" && rules != "business", noted == 1, "a selling card shown is noted: %d", noted)
				shown := dealRun(t, append(ask, "--show-card")...)
				assert.Equal(t, shown["card"], got["card"])
				assert.Equal(t, shown["next"], got["next"])
				for _, member := range []string{"say", "reason", "note", "next"} {
					said, _ := got[member].(string)
					assert.NotContains(t, said, "key", member)
				}

				_, command, found := strings.Cut(got["next"].(string), "run deal ")
				require.True(t, found, "%v", got["next"])
				command, yes, found := strings.Cut(command, `"THEIR WORDS"`)
				require.True(t, found)
				assert.Equal(t, c.flags, yes)
				args := append(strings.Fields(strings.Replace(command, "PACK", pack, 1)), chatWords)
				approved := dealRun(t, append(args, strings.Fields(yes)...)...)
				require.NotEmpty(t, approved["approval"])

				again := dealRun(t, ask...)
				assert.Equal(t, approved["approval"], again["approval"], "the amounts shown are those approved")
				assert.NotContains(t, again, "next")
			})
		}
	}
}

func TestPackApproveWithoutAKeyTakesNoSignedAnswer(t *testing.T) {
	newV1Side(t)
	signed := []string{"pack", "approve", "--pack", retailPackPath(t), "--approval", writeJSON(t, "{}")}
	assert.Contains(t, v1Err(t, signed...), "a yes in chat approves the rules")
	chatApprove(t)
	assert.Contains(t, v1Err(t, signed...), "a yes in chat approves the rules", "approved already")
}

// approvalWays are the ways an approval is asked for or taken without a key.
func approvalWays(selling bool) [][]string {
	yes := []string{"--chat-yes", chatWords}
	if selling {
		yes = append(yes, "--under-missed", "10", "--under-no-card", "1000", "--under-card", "10000")
	}
	return [][]string{{}, {"--show-card"}, yes}
}

// A check that can never pass a payment stops it before anything is asked.
func TestPackApproveWithoutAKeyStopsAtAPinThatCanNeverPay(t *testing.T) {
	newV1Side(t)
	stub := homeStub(t, "capsulectl-actionstate", "echo '{}'")
	trustRoots(t, filepath.Dir(stub))
	pinChecker(t, map[string]any{"command": []string{stub, "check-plugin"}, "protocol": evidencecli.CheckProtocol})
	before := len(checkLogCapsules(t))
	for pack, selling := range map[string]bool{retailPackPath(t): false, testSellerPack(t): true} {
		for _, way := range approvalWays(selling) {
			out, code := runWhole(t, append([]string{"pack", "approve", "--pack", pack}, way...)...)
			assert.Equal(t, 8, code, "%v", out)
			assert.Contains(t, out["error"], "were not approved")
			assert.NotContains(t, out, "card")
		}
	}
	assert.Len(t, checkLogCapsules(t), before)
}

// An older pin can't take a signed answer. One whose profile file lists the
// person's key all the same keeps its stop: no yes in chat stands in for it.
func TestPackApproveStopsAtAKeyAnOlderPinLists(t *testing.T) {
	newV1Side(t)
	pinNoKey(t, map[string]any{})
	dir, err := evidencecli.ProfilesDir()
	require.NoError(t, err)
	path := filepath.Join(dir, "deal.yaml")
	profile := string(mustRead(t, path))
	edited := strings.Replace(profile, "rules_checker:\n", "rules_checker:\n    approver_keys:\n        - "+pubHex(newContractKeys(t).person)+"\n", 1)
	require.NotEqual(t, profile, edited)
	require.NoError(t, os.WriteFile(path, []byte(edited), 0o600))
	for _, way := range approvalWays(true) {
		out := refusedWhole(t, evidencecli.BuiltinWording().Entries["selling.retail.refused.no_approver"], append([]string{"pack", "approve", "--pack", testSellerPack(t)}, way...)...)
		assert.NotContains(t, out, "card")
	}
}
