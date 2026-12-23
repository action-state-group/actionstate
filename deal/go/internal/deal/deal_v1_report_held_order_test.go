// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	weeklyFinding    = `{"id":"r05-spending-limits#7d","check":"caps/5.1.0","verdict":"fail","disposition":"ask","reason":"over your 7-day limit","limit":2500,"value":9000}`
	uncheckedFinding = `{"id":"r09-new-seller","check":"seller/1","verdict":"not_evaluable","reason":"no history of this seller"}`
)

// heldDeal is a no-layer deal whose pay check the stub rules checker holds with findings.
func heldDeal(t *testing.T, verdict, findings string) (dealID, check, card string) {
	t.Helper()
	return holdPay(t, noLayerAgreed(t), verdict, findings)
}

// holdPay has the stub rules checker hold dealID's pay check with findings.
func holdPay(t *testing.T, dealID, verdict, findings string) (string, string, string) {
	t.Helper()
	stub := homeStub(t, "held-rules", checkerPrints(verdict, findings))
	trustRoots(t, stub)
	pinChecker(t, map[string]any{"command": []string{stub}})
	pay := `{"action":"pay","amount_minor":6000,"authorized_max_minor":6000,"terms":{"item":"lamp","price_minor":6000,"currency":"USD"},"payment_ref":"` + strings.Repeat("ab", 32) + `"}`
	check, card := pausedV1Check(t, dealID, pay)
	require.Equal(t, "ticked", dealRun(t, "tick", "--now")["state"])
	return dealID, check, card
}

func decide(t *testing.T, dealID, check, choice, card, labels string) {
	t.Helper()
	args := []string{"--profile", "deal", "deal", "note", "--deal", dealID, "--kind", "approval", "--check", check, "--choice", choice, "--said", "yes", "--shown-card", card}
	if labels != "" {
		args = append(args, "--shown-options", labels)
	}
	out, err := invoke(t, "", args...)
	require.NoError(t, err, out)
	require.Equal(t, "ticked", dealRun(t, "tick", "--now")["state"])
}

// held reads held_orders from the holder's own report, the JSON and the bundle alike.
func held(t *testing.T, dealID string) []any {
	t.Helper()
	bundle := filepath.Join(t.TempDir(), "own.json")
	got := dealRun(t, "report", "--deal", dealID, "--bundle", bundle)
	raw, err := os.ReadFile(bundle)
	require.NoError(t, err)
	var b struct {
		Extensions map[string]struct {
			HeldOrders []any `json:"held_orders"`
		} `json:"extensions"`
	}
	require.NoError(t, json.Unmarshal(raw, &b))
	list, _ := got["held_orders"].([]any)
	assert.Equal(t, list, b.Extensions[v1HeldOrdersExtension].HeldOrders, "the bundle carries what the report says")
	verified, err := invoke(t, "", "--profile", "deal", "verify", "--bundle", bundle)
	require.NoError(t, err, verified)
	assert.Contains(t, verified, `"VALID"`)
	return list
}

func TestTheOwnReportCarriesTheHeldOrderAndTheAnswer(t *testing.T) {
	dealID, check, card := heldDeal(t, "escalate", weeklyFinding+","+uncheckedFinding)

	list := held(t, dealID)
	require.Len(t, list, 1)
	o := list[0].(map[string]any)
	assert.Equal(t, check, o["check_id"])
	assert.Equal(t, "pause", o["result"])
	assert.Equal(t, "pay", o["action"])
	assert.EqualValues(t, 6000, o["amount_minor"])
	reasons := o["reasons"].([]any)
	require.Len(t, reasons, 3, "the deal's own limit, the failed rule and the unchecked one")
	assert.Equal(t, "Over your limit of $50.00 ($60.00)", reasons[0])
	assert.Contains(t, reasons[1], "7-day limit")
	assert.Contains(t, reasons[2], "(could not be checked)")
	limits := o["limits"].([]any)
	require.Len(t, limits, 1)
	limit := limits[0].(map[string]any)
	assert.Equal(t, "r05-spending-limits#7d", limit["id"])
	assert.Equal(t, "caps/5.1.0", limit["check"])
	assert.EqualValues(t, 2500, limit["limit"])
	assert.EqualValues(t, 9000, limit["value"])
	assert.Nil(t, o["answer"], "no answer yet")

	decide(t, dealID, check, "hold", card, `{"hold":"Don't buy","proceed":"Buy anyway"}`)
	assert.Equal(t, map[string]any{"choice": "hold", "label": "Don't buy"}, held(t, dealID)[0].(map[string]any)["answer"])

	// A check takes one answer: a later one is sealed and not applied.
	decide(t, dealID, check, "proceed", card, `{"hold":"Don't buy","proceed":"Buy anyway"}`)
	assert.Equal(t, map[string]any{"choice": "hold", "label": "Don't buy"}, held(t, dealID)[0].(map[string]any)["answer"], "a second answer is not applied")
}

// A rule that could not be checked is a pause of its own, and an answer the host
// gave no label for says the choice only.
func TestAnUncheckedOnlyHoldAndAnAnswerWithNoLabel(t *testing.T) {
	dealID, check, card := heldDeal(t, "allow", uncheckedFinding)
	decide(t, dealID, check, "proceed", card, "")
	list := held(t, dealID)
	require.Len(t, list, 1)
	o := list[0].(map[string]any)
	assert.NotContains(t, o, "limits")
	assert.Equal(t, map[string]any{"choice": "proceed"}, o["answer"])
	require.Len(t, o["reasons"], 2)
	assert.Equal(t, "Over your limit of $50.00 ($60.00)", o["reasons"].([]any)[0])
	assert.Contains(t, o["reasons"].([]any)[1], "(could not be checked)")
}

// No copy made for someone else, no withheld form and no page of one carries it
// (Sherlock: pause reasons and limit figures are the person's private terms).
func TestNoSharedCopyCarriesAHeldOrder(t *testing.T) {
	// The agreement names an adjudicator, so every kind of copy can be made.
	withAdjudicator := noLayerAgreedWith(t, func(o string) string {
		named := strings.Replace(o, `"adjudicator": null`, `"adjudicator": {"key_id": "adjudicator-key", "rules_digest": "`+strings.Repeat("b", 64)+`", "rules_url": "https://rules.test/r"}`, 1)
		named = strings.Replace(named, `"forums": []`, `"forums": ["auto:twin"]`, 1)
		require.NotEqual(t, o, named)
		return named
	})
	dealID, check, card := holdPay(t, withAdjudicator, "escalate", weeklyFinding)
	decide(t, dealID, check, "proceed", card, `{"hold":"Don't buy","proceed":"Buy anyway"}`)
	list := held(t, dealID)
	require.Len(t, list, 1)
	assert.Equal(t, map[string]any{"choice": "proceed", "label": "Buy anyway"}, list[0].(map[string]any)["answer"])

	for _, share := range []string{"counterparty", "adjudicator", "audit"} {
		path := filepath.Join(t.TempDir(), share+".json")
		got := dealRun(t, "report", "--deal", dealID, "--share", share, "--to", "the other side", "--bundle", path)
		assert.NotContains(t, got, "held_orders", share)
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		for _, private := range []string{"held_orders", v1HeldOrdersExtension, "over your 7-day limit", "Buy anyway"} {
			assert.NotContains(t, string(raw), private, share)
		}
	}
	path := filepath.Join(t.TempDir(), "withheld.json")
	got := dealRun(t, "report", "--deal", dealID, "--withheld", "--bundle", path)
	assert.NotContains(t, got, "held_orders")
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "held_orders")
}

// Each paused check is its own entry with its own answer: an answer that came
// after a later check is not applied and says nothing, and a per-order finding
// keeps its own id.
func TestEachHeldCheckCarriesItsOwnAnswer(t *testing.T) {
	dealID, first, firstCard := heldDeal(t, "escalate", capFinding)
	pay := `{"action":"pay","amount_minor":6000,"authorized_max_minor":6000,"terms":{"item":"lamp","price_minor":6000,"currency":"USD"},"payment_ref":"` + strings.Repeat("cd", 32) + `"}`
	second, card := pausedV1Check(t, dealID, pay)
	require.Equal(t, "ticked", dealRun(t, "tick", "--now")["state"])
	decide(t, dealID, first, "proceed", firstCard, `{"proceed":"Buy anyway"}`)
	decide(t, dealID, second, "hold", card, `{"hold":"Don't buy"}`)

	list := held(t, dealID)
	require.Len(t, list, 2)
	a, b := list[0].(map[string]any), list[1].(map[string]any)
	assert.Equal(t, first, a["check_id"])
	assert.Nil(t, a["answer"], "the first check was answered after a later one")
	assert.Equal(t, second, b["check_id"])
	assert.Equal(t, map[string]any{"choice": "hold", "label": "Don't buy"}, b["answer"])
	assert.Equal(t, "r05-spending-limits#per_purchase", b["limits"].([]any)[0].(map[string]any)["id"])
}

// A reason with no finding of its own is still said: a verdict that names no
// rule. A price that is not the one offered is a reason and no spending limit.
func TestAHoldKeepsAReasonNoFindingSays(t *testing.T) {
	dealID, _, _ := heldDeal(t, "escalate", "")
	o := held(t, dealID)[0].(map[string]any)
	reasons := o["reasons"].([]any)
	require.Len(t, reasons, 2)
	assert.Contains(t, reasons[1], "example-rules/1.0.0")
}

func TestAPriceFindingIsNoSpendingLimit(t *testing.T) {
	price := `{"id":"r02-price#per_purchase","check":"` + priceAsOfferedCheck + `","verdict":"fail","disposition":"ask","reason":"not the price offered","limit":5000,"value":6000}`
	dealID, _, _ := heldDeal(t, "escalate", price)
	o := held(t, dealID)[0].(map[string]any)
	assert.NotContains(t, o, "limits")
	assert.Len(t, o["reasons"], 2)
}

// The holder's own page carries the held order beside its bundle, for the viewer
// to draw, whatever words the host put on a button: they stay text. A page of a
// copy made for someone else carries none of it.
func TestOnlyTheOwnPageCarriesTheHeldOrder(t *testing.T) {
	usePluginVerify(t)
	dealID, check, card := heldDeal(t, "escalate", weeklyFinding)
	decide(t, dealID, check, "hold", card, `{"hold":"Don't __TITLE_SLOT__ </script><img src=x>","proceed":"Buy anyway"}`)
	file := filepath.Join(t.TempDir(), "own.html")
	dealRun(t, "report", "--deal", dealID, "--html", file)
	page := string(mustRead(t, file))
	drawn, ok := pageBundleText(page)
	require.True(t, ok, "the page carries its bundle")
	assert.NotContains(t, drawn, v1HeldOrdersExtension)
	assert.Contains(t, page, `"held_orders":[{`)
	assert.Contains(t, page, "heldOrders: capsulectlDealPage.held_orders")
	assert.Contains(t, page, `"value":9000`)
	assert.Contains(t, page, `Don't \u005f\u005fTITLE_SLOT\u005f\u005f \u003c/script\u003e\u003cimg src=x\u003e`)
	assert.NotContains(t, page, "<img src=x>")
	assert.Equal(t, "VALID", pageVerifyReport(t, []byte(page))["verdict"])

	shared := filepath.Join(t.TempDir(), "audit.json")
	dealRun(t, "report", "--deal", dealID, "--share", "audit", "--to", "an auditor", "--bundle", shared)
	copyPage := filepath.Join(t.TempDir(), "audit.html")
	dealRun(t, "report", "--copy", shared, "--html", copyPage)
	assert.NotContains(t, string(mustRead(t, copyPage)), "held_orders")
}
