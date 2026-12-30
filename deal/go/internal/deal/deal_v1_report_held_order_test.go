// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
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
	// No --shown-options: the label is the one the recorded check offered (#3087).
	assert.Equal(t, map[string]any{"choice": "proceed", "label": "Pay $60 anyway"}, o["answer"])
	require.Len(t, o["reasons"], 2)
	assert.Equal(t, "Over your limit of $50.00 ($60.00)", o["reasons"].([]any)[0])
	assert.Contains(t, o["reasons"].([]any)[1], "(could not be checked)")
}

// A host that named only the other button leaves this one as the card read
// (#3087).
func TestAHostLabelForAnotherButtonLeavesTheCardsOwn(t *testing.T) {
	dealID, check, card := heldDeal(t, "allow", uncheckedFinding)
	decide(t, dealID, check, "proceed", card, `{"hold":"Not yet"}`)
	list := held(t, dealID)
	require.Len(t, list, 1)
	assert.Equal(t, map[string]any{"choice": "proceed", "label": "Pay $60 anyway"}, list[0].(map[string]any)["answer"])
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
	assert.Contains(t, page, `"heldOrders":[{`)
	assert.Contains(t, page, `"value":9000`)
	assert.Contains(t, page, `Don't \u005f\u005fTITLE_SLOT\u005f\u005f \u003c/script\u003e\u003cimg src=x\u003e`)
	assert.NotContains(t, page, "<img src=x>")
	assert.Equal(t, "VALID", pageVerifyReport(t, []byte(page))["verdict"])

	shared := filepath.Join(t.TempDir(), "audit.json")
	dealRun(t, "report", "--deal", dealID, "--share", "audit", "--to", "an auditor", "--bundle", shared)
	copyPage := filepath.Join(t.TempDir(), "audit.html")
	dealRun(t, "report", "--copy", shared, "--html", copyPage)
	assert.NotContains(t, string(mustRead(t, copyPage)), `"heldOrders":`)
}

// The page's report is of the bundle the page carries (#2844): a page of a
// deal that had a held order otherwise reads as a record that can't be trusted.
func TestThePageOfAHeldDealReportsTheBundleItCarries(t *testing.T) {
	usePluginVerify(t)
	dealID, check, card := heldDeal(t, "escalate", "")
	decide(t, dealID, check, "hold", card, `{"hold":"Don't buy","proceed":"Buy anyway"}`)
	dir := t.TempDir()
	reportsItsBundle := func(page []byte) {
		t.Helper()
		drawn, ok := pageBundleText(string(page))
		require.True(t, ok, "the page carries its bundle")
		of, err := selfVerifyReport(t.Context(), []byte(drawn), nil, "", nil)
		require.NoError(t, err)
		var got map[string]any
		require.NoError(t, json.Unmarshal(of, &got))
		assert.Equal(t, got["bundle_digest"], pageVerifyReport(t, page)["bundle_digest"])
	}

	own := filepath.Join(dir, "own.html")
	dealRun(t, "report", "--deal", dealID, "--html", own)
	reportsItsBundle(mustRead(t, own))

	shared := filepath.Join(dir, "shared.json")
	dealRun(t, "report", "--deal", dealID, "--share", "counterparty", "--to", "the shop", "--bundle", shared)
	copyPage := filepath.Join(dir, "shared.html")
	dealRun(t, "report", "--copy", shared, "--html", copyPage)
	reportsItsBundle(mustRead(t, copyPage))

	// A report handed in for a bundle that still holds the orders is not used.
	keep := filepath.Join(dir, "keep.json")
	dealRun(t, "report", "--deal", dealID, "--bundle", keep)
	raw := mustRead(t, keep)
	require.Contains(t, string(raw), v1HeldOrdersExtension)
	made, err := selfVerifyReport(t.Context(), raw, nil, "", nil)
	require.NoError(t, err)
	page, err := v1ReportPage(t.Context(), raw, "capsulectl deal verify --bundle keep.json", nil, "", nil, false, true, nil, false, nil, made)
	require.NoError(t, err)
	reportsItsBundle(page)
}

// Taking the held orders out writes the bundle again, with <, > and & escaped
// (#2844). Readers parse the JSON and hash its canonical form, so a deal whose
// text has these signs keeps its digest and verdict.
func TestTakingTheHeldOrdersOutKeepsTheDigestOfTextWithAngleBrackets(t *testing.T) {
	usePluginVerify(t)
	// The signs are in the offer's item, which the bundle carries outside the held orders.
	const item = `lamp <b> & </script>`
	quoted, err := json.Marshal(item)
	require.NoError(t, err)
	dealID := noLayerAgreedWith(t, func(o string) string {
		return strings.Replace(o, `"item": "lamp"`, `"item": `+string(quoted), 1)
	})
	stub := homeStub(t, "held-rules", checkerPrints("escalate", ""))
	trustRoots(t, stub)
	pinChecker(t, map[string]any{"command": []string{stub}})
	pay, err := json.Marshal(map[string]any{"action": "pay", "amount_minor": 6000, "authorized_max_minor": 6000,
		"terms": map[string]any{"item": item, "price_minor": 6000, "currency": "USD"}, "payment_ref": strings.Repeat("ab", 32)})
	require.NoError(t, err)
	check, card := pausedV1Check(t, dealID, string(pay))
	require.Equal(t, "ticked", dealRun(t, "tick", "--now")["state"])
	decide(t, dealID, check, "hold", card, `{"hold":"Don't buy","proceed":"Buy anyway"}`)

	keep := filepath.Join(t.TempDir(), "keep.json")
	dealRun(t, "report", "--deal", dealID, "--bundle", keep)
	raw := mustRead(t, keep)
	require.Contains(t, string(raw), "<b>")
	out, held, err := withoutHeldOrders(raw)
	require.NoError(t, err)
	require.True(t, held)
	require.NotContains(t, string(out), "<b>")

	// The same bundle without the member, written with the signs left as they are.
	var b map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	require.NoError(t, dec.Decode(&b))
	delete(b["extensions"].(map[string]any), v1HeldOrdersExtension)
	var plain bytes.Buffer
	enc := json.NewEncoder(&plain)
	enc.SetEscapeHTML(false)
	require.NoError(t, enc.Encode(b))

	report := func(bundle []byte) map[string]any {
		got, err := selfVerifyReport(t.Context(), bundle, nil, "", nil)
		require.NoError(t, err)
		var r map[string]any
		require.NoError(t, json.Unmarshal(got, &r))
		return r
	}
	left, escaped := report(plain.Bytes()), report(out)
	assert.Equal(t, "VALID", escaped["verdict"])
	assert.Equal(t, left["verdict"], escaped["verdict"])
	assert.Equal(t, left["bundle_digest"], escaped["bundle_digest"])

	page, err := v1ReportPage(t.Context(), raw, "capsulectl deal verify --bundle keep.json", nil, "", nil, false, true, nil, false, nil)
	require.NoError(t, err)
	assert.Equal(t, left["bundle_digest"], pageVerifyReport(t, page)["bundle_digest"])

	// The bundle the page embeds, read back and verified again: the text is unchanged.
	drawn, ok := pageBundleText(string(page))
	require.True(t, ok, "the page carries its bundle")
	again := report([]byte(drawn))
	assert.Equal(t, "VALID", again["verdict"])
	assert.Equal(t, left["bundle_digest"], again["bundle_digest"])
	var carried any
	require.NoError(t, json.Unmarshal([]byte(drawn), &carried))
	var texts bytes.Buffer
	reencoded := json.NewEncoder(&texts)
	reencoded.SetEscapeHTML(false)
	require.NoError(t, reencoded.Encode(carried))
	assert.Contains(t, texts.String(), item)
}

// actionstate#4300: a payment paused over the bank account says how the account
// stood, by the difference's rule and field, with last four digits only, on the
// holder's own report and on no copy made for someone else.
func TestAHeldPaymentSaysHowTheBankAccountChanged(t *testing.T) {
	const agreed = "GB29NWBK60161331926819"
	for name, tc := range map[string]struct {
		now  string
		want map[string]any
	}{
		"another ending":            {"GB94BARC10201530093459", map[string]any{"change": "other", "was": "6819", "now": "3459"}},
		"the same ending":           {"GB94BARC10201533336819", map[string]any{"change": "same_ending", "was": "6819", "now": "6819"}},
		"only the ending given":     {"ending 6819", map[string]any{"change": "unknown"}},
		"only another ending given": {"ending 6820", map[string]any{"change": "unknown"}},
	} {
		t.Run(name, func(t *testing.T) {
			h := placeDealOffering(t, offerWithConditions(`{"bank_account": "`+agreed+`"}`))
			dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"pay","amount_minor":1000,"authorized_max_minor":1000,"payment_ref":"order-4300","terms":{"conditions":{"bank_account":"`+tc.now+`"}}}`))
			list := held(t, h.dealID)
			require.Len(t, list, 1)
			assert.Equal(t, tc.want, list[0].(map[string]any)["account"])

			// An agreement that names the account is shared with nobody: the
			// copy gate refuses it (actionstate#3827), so no copy carries the
			// member. TestNoSharedCopyCarriesAHeldOrder covers the copies made.
			shared := filepath.Join(t.TempDir(), "shared.json")
			out, err := invoke(t, "", "--profile", "deal", "deal", "report", "--deal", h.dealID, "--share", "counterparty", "--to", "Kettle Shop", "--bundle", shared)
			require.ErrorContains(t, err, "terms.conditions.bank_account", out)
			assert.NoFileExists(t, shared)
		})
	}
}

// A pay check that states no terms compares the account of an earlier change,
// and "was" is the agreement's account, never the request's.
func TestAHeldPaymentReadsTheAccountOfAnEarlierChange(t *testing.T) {
	h := placeDealOffering(t, offerWithConditions(`{"bank_account": "GB29NWBK60161331926819"}`))
	dealRun(t, "note", "--deal", h.dealID, "--kind", "change", "--input", writeJSON(t, `{"source":"the shop","terms":{"conditions":{"bank_account":"GB94BARC10201530093459"}}}`))
	dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"pay","amount_minor":1000,"authorized_max_minor":1000,"payment_ref":"order-4300"}`))
	list := held(t, h.dealID)
	require.Len(t, list, 1)
	assert.Equal(t, map[string]any{"change": "other", "was": "6819", "now": "3459"}, list[0].(map[string]any)["account"])
}

func TestTheHeldAccountIsComparedWithTheAgreement(t *testing.T) {
	account := func(v string) map[string]string { return map[string]string{bankAccountCondition: v} }
	const asked, agreed = "GB29NWBK60161331920001", "GB29NWBK60161331926819"
	state := dealState{}
	state.intent.Asked.Conditions = account(asked)
	ck := &dealCheckResult{Action: "pay", Differences: []dealDifference{{Rule: "not_asked", Field: "conditions." + bankAccountCondition}}}
	paying := dealSnapshot{Terms: &dealTerms{Conditions: account(agreed)}}
	assert.Equal(t, &v1HeldAccount{Change: "unknown"}, v1HeldAccountOf(ck, state, paying), "nothing agreed")
	state.agreed.Conditions = account(agreed)
	assert.Equal(t, &v1HeldAccount{Change: "unknown"}, v1HeldAccountOf(ck, state, paying), "the agreed account, another than asked")
}
