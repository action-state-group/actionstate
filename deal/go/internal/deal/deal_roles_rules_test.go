package deal

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A second buyer the one-commitment rule refuses is told why; a rule that
// could not be checked, or another denial, is not said that way
// (actionstate#3095).
func TestTheCardSaysAnItemIsAlreadyPromised(t *testing.T) {
	const said = "you already promised this item to another buyer"
	sold := `{"id":"s11-one-commitment-per-sale","check":"one/1","verdict":"fail","reason":"this sale already has an accepted commitment"}`
	for _, tc := range []struct {
		name, verdict, findings string
		says, generic           bool
	}{
		{"the rule alone", "deny", sold, true, false},
		{"with another denial", "deny", sold + "," + denyFinding, true, true},
		{"beside a rule that only asks", "deny", sold + `,{"id":"s07-payment-rail","check":"rail/1","verdict":"fail","disposition":"ask"}`, true, false},
		{"another denial", "deny", denyFinding, false, true},
		{"not checked", "escalate", `{"id":"s11-one-commitment-per-sale","check":"one/1","verdict":"not_evaluable"}`, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, buyer, _ := newItemRefSale(t)
			w.seller.act(t)
			require.NoError(t, os.WriteFile(w.checker, []byte("#!/bin/sh\ncat >/dev/null\n"+checkerPrints(tc.verdict, tc.findings)+"\n"), 0o700))
			pinChecker(t, map[string]any{"command": []string{w.checker}})
			dealID, _, _ := w.buyerOffer(t, buyer, "lamp-1")
			w.seller.act(t)
			card := cardText(t, dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, v1SellerCommit)))
			assert.Equal(t, tc.says, strings.Contains(card, said), card)
			assert.Equal(t, tc.generic, strings.Contains(strings.ToLower(card), "your rules don't allow this") || strings.Contains(card, "over a spending limit in your rules"), card)
		})
	}
}

// deal pin says which rules it replaces and which side has none of its own.
func TestDealPinSaysWhatItReplaces(t *testing.T) {
	side := newV1Side(t)
	side.act(t)
	checker := stubChecker(t, "rules-allow", checkerPrints("allow", passFinding))
	first := dealRun(t, "pin", "--rules-checker", writePin(t, map[string]any{"command": []string{checker, "--pack", "asg/everyday/0.3.8"}}))
	assert.NotContains(t, first, "replaced_rules")
	assert.Equal(t, []any{"buyer", "seller"}, first["roles_without_own_rules"])
	second := dealRun(t, "pin", "--rules-checker", writePin(t, map[string]any{"command": []string{checker}, "definition_digest": exampleRulesDigest,
		"roles": map[string]any{"seller": map[string]any{"pack": "asg/seller/0.1.6", "definition_digest": exampleRulesDigest}}}))
	assert.Equal(t, []any{"asg/everyday/0.3.8"}, second["replaced_rules"])
	assert.Equal(t, []any{"buyer"}, second["roles_without_own_rules"])
	cleared := dealRun(t, "pin", "--rules-checker", "")
	assert.Equal(t, []any{"seller: asg/seller/0.1.6"}, cleared["replaced_rules"])
	assert.NotContains(t, cleared, "roles_without_own_rules")
}

func cardText(t *testing.T, out map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(out)
	require.NoError(t, err)
	return strings.ReplaceAll(string(raw), `\u0027`, "'")
}

// The adapter's inner pin takes each side's pack and digests by the names the
// file uses (actionstate#3095).
func TestTheAdaptersInnerPinTakesRolesWithTheirDigests(t *testing.T) {
	raw := []byte(`{"command":["/abs/checker"],"sha256":"` + strings.Repeat("0", 64) + `","roles":{"seller":{"pack":"asg/seller/0.1.6","definition_digest":"` + exampleRulesDigest + `"}}}`)
	file := filepath.Join(t.TempDir(), "inner.json")
	require.NoError(t, os.WriteFile(file, raw, 0o600))
	sum := sha256.Sum256(raw)
	pin, err := adapterInnerPin([]string{"/abs/capsulectl-deal", checkAdapterName, "--inner-pin", file, "--inner-pin-sha256", hex.EncodeToString(sum[:])})
	require.NoError(t, err)
	assert.Equal(t, cli.ProfileRulesRole{Pack: "asg/seller/0.1.6", DefinitionDigest: exampleRulesDigest}, pin.Roles[dealRoleSeller])
}
