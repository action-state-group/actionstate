package deal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// pinRulesAt writes an adapter inner pin whose buyer role names the embedded
// pack id at its own digest (or at digest, when given), and returns the
// adapter pin's command.
func pinRulesAt(t *testing.T, dir, id, digest string) []string {
	t.Helper()
	if digest == "" {
		p, _, found, err := embeddedRules(id)
		require.NoError(t, err)
		require.True(t, found, id)
		digest = p.DefinitionDigest
	}
	file := filepath.Join(dir, "rules-check.json")
	raw, err := json.Marshal(map[string]any{
		"command": []string{"/x/checker"}, "sha256": strings.Repeat("a", 64), "definition_digest": digest,
		"roles": map[string]any{dealRoleBuyer: map[string]any{"pack": id, "definition_digest": digest}},
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(file, raw, 0o600))
	return []string{"/x/capsulectl-deal", checkAdapterName, "--inner-pin", file, "--inner-pin-sha256", fileSHA(t, file)}
}

func TestANewerRuleVersionIsOfferedOnceAndNeverTaken(t *testing.T) {
	w, _ := cli.ActiveWording(cli.Profile{})
	_, newest, _, err := embeddedRules("asg/everyday/0.3.13")
	require.NoError(t, err)
	dir := t.TempDir()
	command := pinRulesAt(t, dir, "asg/everyday/0.3.13", "")
	before, err := os.ReadFile(command[3])
	require.NoError(t, err)

	offer, err := pendingRulesOffer(w, command, dealRoleBuyer)
	require.NoError(t, err)
	require.NotNil(t, offer)
	_, to := packName(newest.ID)
	assert.Equal(t, "0.3.13", offer.From)
	assert.Equal(t, to, offer.To)
	assert.Contains(t, offer.Say, "A newer version of your shopping rules is out: "+to+". You approved 0.3.13.")
	assert.Contains(t, offer.Say, "- Flags a money transfer or a purchase sent over a watched rail")
	assert.NotContains(t, offer.Say, "{")
	assert.Equal(t, newest.ID, offer.RePin.Pack)
	assert.Equal(t, newest.DefinitionDigest, offer.RePin.DefinitionDigest)
	assert.Equal(t, "the person's yes", offer.RePin.Needs)

	// Keeping: no step, and the same version is not offered again.
	again, err := pendingRulesOffer(w, command, dealRoleBuyer)
	require.NoError(t, err)
	assert.Nil(t, again)
	after, err := os.ReadFile(command[3])
	require.NoError(t, err)
	assert.Equal(t, before, after, "an offer moves no pin")

	// Taking: the person's re-pin, after which there is nothing to offer.
	taken, err := pendingRulesOffer(w, pinRulesAt(t, dir, newest.ID, ""), dealRoleBuyer)
	require.NoError(t, err)
	assert.Nil(t, taken)
}

func TestAStillNewerRuleVersionIsOfferedAgain(t *testing.T) {
	w, _ := cli.ActiveWording(cli.Profile{})
	dir := t.TempDir()
	command := pinRulesAt(t, dir, "asg/everyday/0.3.13", "")
	require.NoError(t, writeRulesOffers(command[3], map[string]rulesOffered{dealRoleBuyer: {Offered: "asg/everyday/0.3.13"}}))
	offer, err := pendingRulesOffer(w, command, dealRoleBuyer)
	require.NoError(t, err)
	require.NotNil(t, offer)
}

func TestNoRuleOffer(t *testing.T) {
	w, _ := cli.ActiveWording(cli.Profile{})
	for name, command := range map[string][]string{
		"not the adapter":            {"/x/plugin", "check"},
		"a digest not of that pack":  pinRulesAt(t, t.TempDir(), "asg/everyday/0.3.13", strings.Repeat("b", 64)),
		"a pack not embedded":        pinRulesAt(t, t.TempDir(), "acme/own/1.0.0", strings.Repeat("b", 64)),
		"a side with no pinned pack": pinRulesAt(t, t.TempDir(), "asg/everyday/0.3.13", ""),
	} {
		role := dealRoleBuyer
		if name == "a side with no pinned pack" {
			role = dealRoleSeller
		}
		offer, err := pendingRulesOffer(w, command, role)
		require.NoError(t, err, name)
		assert.Nil(t, offer, name)
	}
}

func TestARuleOfferThatCannotBeReadSaysSo(t *testing.T) {
	w, _ := cli.ActiveWording(cli.Profile{})
	command := pinRulesAt(t, t.TempDir(), "asg/everyday/0.3.13", "")
	require.NoError(t, os.WriteFile(filepath.Join(filepath.Dir(command[3]), rulesOfferFile), []byte("{"), 0o600))
	offer := offeredRules(w, &checkContract{pin: cli.ProfileRulesChecker{Command: command}}, dealRoleBuyer)
	require.NotNil(t, offer)
	assert.NotEmpty(t, offer.Unavailable)
	assert.Empty(t, offer.Say)
}

func TestRulesThatDifferOfEverydayVersions(t *testing.T) {
	old, next, _, err := embeddedRules("asg/everyday/0.3.13")
	require.NoError(t, err)
	got := rulesThatDiffer(old, next, func(s string) string { return "gone: " + s })
	t.Log(next.ID, len(got), strings.Join(got, "\n"))
	assert.NotEmpty(t, got)
	assert.Less(t, len(got), len(next.Rules))
}
