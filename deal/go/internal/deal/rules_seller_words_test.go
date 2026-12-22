package deal

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The engine's per-deal r02 and r06 reason is said with "seller", in the shown
// words and in a pack's card line, keeping what it looked through; the finding
// itself keeps the checker's words (evidencebook#1447).
func TestThePerDealReasonSaysSeller(t *testing.T) {
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/action-state-group/actionstate/engine/go").Output()
	require.NoError(t, err)
	in, err := os.ReadFile(filepath.Join(string(bytes.TrimSpace(out)), "guard", "testdata", "emit", "pay-history-empty-complete.json"))
	require.NoError(t, err)
	check := exec.CommandContext(t.Context(), everydayEngine(t), "guard", "check")
	check.Stdin = bytes.NewReader(in)
	raw, err := check.Output()
	require.NoError(t, err)
	var rules dealRules
	require.NoError(t, json.Unmarshal(raw, &rules))

	const said = "no earlier payment to this seller in this deal (a seller paid in an earlier deal is not recognised)"
	words := cli.BuiltinWording()
	var seen []string
	for _, f := range rules.Findings {
		if f.ID != "r02-ordinary-purchase" && f.ID != "r06-new-merchant" {
			continue
		}
		seen = append(seen, f.ID)
		require.Equal(t, "fail", f.Verdict, f.ID)
		assert.Equal(t, said, findingWords(words, &rules, f, findingMoney{}), f.ID)
		assert.Contains(t, f.Reason, "merchant", f.ID)
		pack := &dealRules{Status: "evaluated", Kind: "deal", Findings: []dealRulesFinding{f}}
		assert.Equal(t, []string{said}, packRuleWords(pack, f.Verdict), f.ID)
	}
	assert.ElementsMatch(t, []string{"r02-ordinary-purchase", "r06-new-merchant"}, seen)

	// A payment refused on its recheck says the same words.
	_, _, why := rulesChange(nil, rules)
	assert.Contains(t, why, "r02-ordinary-purchase: "+said)
	assert.Contains(t, why, "r06-new-merchant: "+said)
}

// An x-deal-v0 report's lines read the sealed differences, which keep the
// checker's words; the lines say "seller" (evidencebook#1447).
func TestTheReportLinesSaySeller(t *testing.T) {
	legacyDeals(t)
	dealFixture(t)
	pinEverydayLimits(t, 7000, 10000)
	id := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"web",
		"intent":{"verbatim":"an otter sticker for at most 5 dollars","max_total_minor":500,"allowed":["pay"]},
		"who":{"name":"Sticker Marketplace","domain":"stickers.example"},
		"terms":{"item":"otter sticker","price_minor":454,"currency":"USD"},
		"recourse":{"rail":"card","refundable":true}}`))["deal_id"].(string)
	check := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, stickerPay))
	require.Contains(t, differenceTexts(check), "no earlier payment to this merchant")

	report, err := json.Marshal(dealRun(t, "report", "--deal", id))
	require.NoError(t, err)
	assert.Contains(t, string(report), "no earlier payment to this seller")
	assert.NotContains(t, string(report), "no earlier payment to this merchant")
}
