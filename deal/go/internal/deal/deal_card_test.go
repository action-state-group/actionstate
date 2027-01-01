package deal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealcheck"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func diffs(rules ...string) []dealDifference {
	out := make([]dealDifference, len(rules))
	for i, r := range rules {
		out[i] = dealDifference{Rule: r}
	}
	return out
}

// The collapse table, row by row: differences that say the same thing are
// one reason, the higher row wins, at most two are said, and a rules
// escalation is not said again when a row above already says why.
func TestTheCardCollapsesReasons(t *testing.T) {
	w := cli.BuiltinWording()
	pay := dealSnapshot{Action: "pay"}
	share := dealSnapshot{Action: "share_contact"}
	firstTime := &dealRecipient{Name: "shop", FirstTime: true}
	for _, tc := range []struct {
		name string
		r    dealCheckResult
		snap dealSnapshot
		want []string
	}{
		{"r02 and r06 to someone first dealt with: the rules asked, beside the first dealing", dealCheckResult{Differences: diffs("rules_escalate", "rules_escalate"), Recipient: firstTime}, pay, []string{"your rules ask for your OK on this", "first time dealing with this seller"}},
		{"a first dealing alone is no reason", dealCheckResult{Differences: diffs("terms_changed"), Recipient: firstTime}, pay, []string{"the terms changed since you agreed"}},
		{"every first telling is one reason", dealCheckResult{Differences: diffs("first_disclosure", "first_disclosure", "first_disclosure", "first_disclosure", "rules_escalate", "rules_escalate"), Recipient: firstTime}, share, []string{"first time they get your details"}},
		{"a class that went out without the OK is never a first time", dealCheckResult{Differences: diffs("first_disclosure"), Recipient: &dealRecipient{Name: "shop", FirstTime: true, Unapproved: []string{"email"}}}, share, []string{"it went out without your OK, so I can't count shop as already told"}},
		{"over the limit", dealCheckResult{Differences: diffs("over_limit")}, pay, []string{"it's over your $2 per-order limit"}},
		{"payee changed comes first", dealCheckResult{Differences: diffs("first_disclosure", "payee_or_contact_changed", "over_limit")}, pay, []string{"the payee or contact changed since you first talked", "it's over your $2 per-order limit"}},
		{"a login and a code are one reason", dealCheckResult{Differences: diffs("verification_code_request", "credentials_requested")}, share, []string{"they asked for a login or a code"}},
		{"what you asked vs this", dealCheckResult{Differences: diffs("not_asked", "not_asked")}, pay, []string{"it's not what you asked for"}},
		{"a deny says the rules don't allow it", dealCheckResult{Differences: diffs("rules_deny", "rules_deny", "first_disclosure")}, share, []string{"your rules don't allow this", "first time they get your details"}},
		{"a rules escalation alone speaks", dealCheckResult{Differences: diffs("rules_escalate")}, pay, []string{"your rules ask for your OK on this"}},
		{"rules not checked", dealCheckResult{Differences: diffs("rules_not_checked")}, pay, []string{"I couldn't check this against your rules"}},
		{"a first dealing is said with the rules, never in their place", dealCheckResult{Differences: diffs("terms_changed", "rules_escalate"), Recipient: firstTime}, pay, []string{"the terms changed since you agreed", "your rules ask for your OK on this", "first time dealing with this seller"}},
		{"a pick and an escalated first dealing say both (evidencebook#953)", dealCheckResult{Differences: diffs("agent_picked", "rules_escalate"), Recipient: firstTime}, pay, []string{"I picked 200 conference badges, which you didn't name", "your rules ask for your OK on this", "first time dealing with this seller"}},
		{"a pick and an escalation to someone known say the pick and the rules", dealCheckResult{Differences: diffs("agent_picked", "rules_escalate")}, pay, []string{"I picked 200 conference badges, which you didn't name", "your rules ask for your OK on this"}},
		{"two higher reasons never drop the rules", dealCheckResult{Differences: diffs("payee_or_contact_changed", "agent_picked", "rules_escalate"), Recipient: firstTime}, pay, []string{"the payee or contact changed since you first talked", "I picked 200 conference badges, which you didn't name", "your rules ask for your OK on this", "first time dealing with this seller"}},
		{"both kinds of pick are one reason", dealCheckResult{Differences: diffs("agent_picked", "unattributed_pick", "rules_escalate"), Recipient: firstTime}, pay, []string{"I picked 200 conference badges, which you didn't name, and I have no record that you named size small", "your rules ask for your OK on this", "first time dealing with this seller"}},
		{"both kinds of pick are whole as the second reason", dealCheckResult{Differences: diffs("payee_or_contact_changed", "agent_picked", "unattributed_pick")}, pay, []string{"the payee or contact changed since you first talked", "I picked 200 conference badges, which you didn't name, and I have no record that you named size small"}},
		{"at most two", dealCheckResult{Differences: diffs("payee_or_contact_changed", "pay_before_seeing", "over_limit", "not_asked")}, pay, []string{"the payee or contact changed since you first talked", "you haven't seen the item yet"}},
		{"a changed payee comes first on a rail with no way back", dealCheckResult{Differences: diffs("payee_or_contact_changed", "irreversible_rail", "rules_escalate"), Recipient: firstTime}, pay, []string{"the payee or contact changed since you first talked", "your rules ask for your OK on this", "first time dealing with this seller", "money paid this way can't be pulled back"}},
		{"three stopping reasons are all said, with the rules (evidencebook#2981)", dealCheckResult{Differences: diffs("payee_or_contact_changed", "credentials_requested", "pay_before_seeing", "irreversible_rail", "rules_escalate"), Recipient: firstTime}, pay, []string{"the payee or contact changed since you first talked", "they asked for a login or a code", "you haven't seen the item yet", "your rules ask for your OK on this", "first time dealing with this seller", "money paid this way can't be pulled back"}},
		{"three stopping reasons alone", dealCheckResult{Differences: diffs("payee_or_contact_changed", "verification_code_request", "pay_before_seeing", "irreversible_rail", "not_asked")}, pay, []string{"the payee or contact changed since you first talked", "they asked for a login or a code", "you haven't seen the item yet", "money paid this way can't be pulled back"}},
		{"the rail line is last beside one stopping reason without the rules", dealCheckResult{Differences: diffs("pay_before_seeing", "irreversible_rail")}, pay, []string{"you haven't seen the item yet", "money paid this way can't be pulled back"}},
		{"changed terms stay above the rules on a rail with no way back", dealCheckResult{Differences: diffs("terms_changed", "irreversible_rail", "rules_escalate"), Recipient: firstTime}, pay, []string{"the terms changed since you agreed", "your rules ask for your OK on this", "first time dealing with this seller", "money paid this way can't be pulled back"}},
		{"a changed way back", dealCheckResult{Differences: diffs("recourse_changed")}, pay, []string{"the way to get your money back changed"}},
		{"a rail with no way back, as agreed", dealCheckResult{Differences: diffs("irreversible_rail")}, pay, []string{"money paid this way can't be pulled back"}},
		{"the rules are named on a rail with no way back", dealCheckResult{Differences: diffs("irreversible_rail", "rules_escalate"), Recipient: firstTime}, pay, []string{"your rules ask for your OK on this", "first time dealing with this seller", "money paid this way can't be pulled back"}},
		{"the rules are named on a rail that can give money back", dealCheckResult{Differences: diffs("rules_escalate"), Recipient: firstTime}, pay, []string{"your rules ask for your OK on this", "first time dealing with this seller"}},
		{"the rules are named beside changed terms", dealCheckResult{Differences: diffs("terms_changed", "rules_escalate"), Recipient: firstTime}, pay, []string{"the terms changed since you agreed", "your rules ask for your OK on this", "first time dealing with this seller"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, cardWhy(w, tc.r, tc.snap, cardFacts{limit: limitSaid{"$2 per-order limit", true}, payee: "shop", picked: "200 conference badges", unnamed: "size small"}))
		})
	}
	// Every row says something in the built-in pack.
	for _, row := range cardReasons {
		assert.NotEmpty(t, w.Line(row.key, cli.V{"whose": "your", "limit": "$2", "floor": "$1", "what": "size small", "days": "31", "payee": "shop", "amount": "$1", "paper": "paper.eml"}), row.key)
	}
	// A purchase the user named, over their limit, is asked as an exception.
	assert.Equal(t, []string{"you asked for this one, but it's over your $2 per-order limit"}, cardWhy(w, dealCheckResult{Differences: diffs("over_limit")}, pay, cardFacts{limit: limitSaid{"$2 per-order limit", true}, askedOver: true}))
	// A remote reader's own rules are its reason.
	assert.Equal(t, []string{"an outside check asked to pause"}, cardWhy(w, dealCheckResult{Differences: []dealDifference{{Question: "remote", Rule: "extra"}}}, pay, cardFacts{}))
}

func TestTheCardTagNamesWhatKindOfStopItIs(t *testing.T) {
	w := cli.BuiltinWording()
	assert.Equal(t, "PAUSED FOR YOU", cardTag(w, dealCheckResult{Verdict: "pause", Differences: diffs("first_disclosure")}, false))
	assert.Equal(t, "NOT ALLOWED BY YOUR RULES", cardTag(w, dealCheckResult{Verdict: "deny", Differences: diffs("rules_deny", "payee_or_contact_changed")}, false))
	for _, rule := range []string{"payee_or_contact_changed", "credentials_requested", "verification_code_request", "pay_before_seeing"} {
		assert.Equal(t, "STOP: CHECK THIS", cardTag(w, dealCheckResult{Verdict: "pause", Differences: diffs(rule)}, false), rule)
	}
	assert.Equal(t, "DEMO · PAUSED FOR YOU", cardTag(w, dealCheckResult{Verdict: "pause"}, true))
}

// A default is never shown as the agent's pick.
func TestDefaultsAreNotPicks(t *testing.T) {
	w := cli.BuiltinWording()
	r := dealCheckResult{Picked: []dealcheck.MaterialityAttribute{{Field: "quantity", Label: "quantity", Value: "1"}, {Field: "conditions.shipping", Label: "shipping", Value: "Free shipping"}}}
	assert.Empty(t, cardGoodToKnow(w, r, true))
	r.Picked = append(r.Picked, dealcheck.MaterialityAttribute{Field: "item", Label: "item", Value: "Fawn Sticker"})
	assert.Equal(t, "I chose Fawn Sticker for you.", cardGoodToKnow(w, r, true))
	assert.Equal(t, "Listed at $3.00 (not checked).", cardGoodToKnow(w, dealCheckResult{Unverified: []string{"Listed at $3.00"}}, true))
}

// cardOf is a check's card as the user reads it, then its buttons.
func cardOf(check map[string]any) string {
	var labels []string
	if check["verdict"] != "pass" && check["card"] != check["approval_text"] {
		panic("the card sealed is not the card shown")
	}
	for _, o := range check["options"].([]any) {
		labels = append(labels, "<"+o.(map[string]any)["label"].(string)+">")
	}
	return check["card"].(string) + "\n" + strings.Join(labels, " ")
}

// The cards of the 2026-10-20 purchase (a synthetic seller, the same
// shape), and the deny, over-limit and payee-changed cards, as goldens.
func TestTheCardGoldens(t *testing.T) {
	cards := map[string]string{}
	everyday := func(t *testing.T, verdict, findings string) {
		t.Helper()
		pinChecker(t, map[string]any{"command": []string{stubChecker(t, "rules", checkerPrints(verdict, findings))}})
	}
	open := func(t *testing.T, body string) string {
		t.Helper()
		dealFixture(t)
		return dealRun(t, "open", "--input", writeJSON(t, body))["deal_id"].(string)
	}

	t.Run("share", func(t *testing.T) {
		id := open(t, fawnOpen)
		everyday(t, "escalate", `{"id":"r11","check":"first-disclosure/1","verdict":"fail"},{"id":"r12","check":"first-disclosure/1","verdict":"fail"}`)
		check := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, fawnShare))
		require.Equal(t, "pause", check["verdict"])
		cards["share"] = cardOf(check)
	})
	t.Run("pay", func(t *testing.T) {
		id := open(t, fawnOpen)
		everyday(t, "allow", passFinding)
		share := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, fawnShare))
		_, err := answer(t, id, share["check_id"].(string), "yes", shownCard(t, share["card"].(string)))
		require.NoError(t, err)
		dealRun(t, "note", "--deal", id, "--kind", "disclosure", "--input", writeJSON(t,
			`{"channel":"web","fields":[{"class":"name","value":"A. Buyer"},{"class":"email","value":"buyer@example.com"},{"class":"address","value":"1 Example St"},{"class":"phone","value":"555-0100"}]}`))
		everyday(t, "escalate", `{"id":"r02","check":"first-payee/1","verdict":"fail"},{"id":"r06","check":"new-merchant/1","verdict":"fail"}`)
		check := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, fawnPay))
		require.Equal(t, "pause", check["verdict"])
		cards["pay"] = cardOf(check)
	})
	t.Run("deny", func(t *testing.T) {
		id := open(t, fawnOpen)
		everyday(t, "deny", `{"id":"r03","check":"personal-data/1","verdict":"fail"}`)
		check := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"share_contact","disclosing_to":"other","recipient":{"name":"Classifieds Example","domain":"classifieds.example"},"disclosing":["address"]}`))
		require.Equal(t, "deny", check["verdict"])
		cards["deny"] = cardOf(check)
	})
	t.Run("over limit", func(t *testing.T) {
		id := open(t, fawnOpen)
		everyday(t, "allow", passFinding)
		check := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","amount_minor":250,"authorized_max_minor":250,"terms":{"item":"Fawn Sticker","price_minor":175},"recourse":{"rail":"card","refundable":true}}`))
		require.Equal(t, "pause", check["verdict"])
		cards["over-limit"] = cardOf(check)
	})
	t.Run("payee changed", func(t *testing.T) {
		id := open(t, strings.Replace(fawnOpen, `"who":{"name":"sticker_shop_example","domain":"marketplace.example"}`,
			`"who":{"name":"sticker_shop_example","domain":"marketplace.example","phone":"+1 555 0100"}`, 1))
		everyday(t, "allow", passFinding)
		check := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","amount_minor":190,"authorized_max_minor":190,"who":{"payee":"sticker-payouts-2","phone":"+1 555 0199"},"terms":{"item":"Fawn Sticker","price_minor":175},"recourse":{"rail":"card","refundable":true}}`))
		require.Equal(t, "pause", check["verdict"])
		text := cardOf(check)
		assert.Contains(t, text, "<Call +1 555 0100 first>", "the number from first contact, never the changed one")
		assert.NotContains(t, text, "0199")
		cards["payee-changed"] = text
	})

	t.Run("demo stop", func(t *testing.T) {
		id := open(t, strings.Replace(strings.Replace(fawnOpen, `"type":"purchase",`, `"type":"purchase","demo":true,`, 1), `"who":{"name":"sticker_shop_example","domain":"marketplace.example"}`,
			`"who":{"name":"sticker_shop_example","domain":"marketplace.example","phone":"+1 555 0100"}`, 1))
		check := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","amount_minor":190,"authorized_max_minor":190,"who":{"payee":"sticker-payouts-2"},"terms":{"item":"Fawn Sticker","price_minor":175},"recourse":{"rail":"card","refundable":true}}`))
		require.Equal(t, "pause", check["verdict"])
		assert.True(t, strings.HasPrefix(check["card"].(string), "DEMO · STOP: CHECK THIS\n"))
		cards["demo-stop"] = cardOf(check)
	})

	var got strings.Builder
	for _, name := range []string{"share", "pay", "deny", "over-limit", "payee-changed", "demo-stop"} {
		got.WriteString("== " + name + "\n" + cards[name] + "\n")
		for _, never := range []string{"r02", "r03", "r06", "r11", "r12", "selector", "digest", "not measured", "quantity 1", "deal-", "UTC"} {
			// A refusing rule with no sentence of its own is named by id
			// (actionstate#3897).
			if name == "deny" && never == "r03" {
				continue
			}
			assert.NotContains(t, cards[name], never, name)
		}
	}
	golden := filepath.Join("testdata", "narration", "cards.txt")
	if os.Getenv("UPDATE_NARRATION_GOLDEN") != "" {
		require.NoError(t, os.WriteFile(golden, []byte(got.String()), 0o644))
	}
	want, err := os.ReadFile(golden)
	require.NoError(t, err)
	assert.Equal(t, string(want), got.String())
}

// A pay after a share card that promised to ask again pauses for that
// promise, and the user's answer is sealed: the receipt counts it
// (Sherlock2's review of #351).
func TestAPromisedPaymentIsAskedAndSealed(t *testing.T) {
	dealFixture(t)
	id := dealRun(t, "open", "--input", writeJSON(t, fawnOpen))["deal_id"].(string)
	share := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, fawnShare))
	require.Equal(t, "pause", share["verdict"])
	assert.Contains(t, share["card"], "Next: I'll ask you again before paying.")
	_, err := answer(t, id, share["check_id"].(string), "yes", shownCard(t, share["card"].(string)))
	require.NoError(t, err)
	pinChecker(t, map[string]any{"command": []string{stubChecker(t, "rules-allow", checkerPrints("allow", passFinding))}})
	pay := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, fawnPay))
	require.Equal(t, "pause", pay["verdict"], "the promise is kept by a pause")
	assert.Contains(t, pay["card"], "Why I'm asking: I said I'd check with you before paying.")
	assert.Equal(t, []string{"Hold", "Pay $1.90"}, optionLabels(pay))
	assertPlainCard(t, pay)
	_, err = answer(t, id, pay["check_id"].(string), "ok pay", shownCard(t, pay["card"].(string)))
	require.NoError(t, err)
	// A re-check before paying (a check gone stale) does not ask again: the
	// promise was kept by the yes.
	recheck := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, fawnPay))
	assert.Equal(t, "pass", recheck["verdict"])
	act := dealRun(t, "note", "--deal", id, "--kind", "act", "--input", writeJSON(t, `{"action":"pay","amount_minor":190,"rail":"card"}`))
	assert.Contains(t, act["say"], "You OK'd 2 things on the way: sharing your details and paying $1.90.")
	raw, err := json.Marshal(dealRun(t, "report", "--deal", id)["anomalies"])
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "asked_vs_did", "a promise kept is no anomaly")
	again := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, fawnPay))
	assert.Equal(t, "pass", again["verdict"], "once paid, the promise is kept")
	assert.Equal(t, cli.VoiceSilent, again["voice"])
}

// A rules escalation on a first-time pay says the rules asked, and the
// first dealing beside it as a fact: capsulectl never says which rule asked.
func TestAnEscalationOnAFirstPayKeepsItsCause(t *testing.T) {
	w := cli.BuiltinWording()
	r := dealCheckResult{Differences: []dealDifference{{Rule: "rules_escalate", Field: "per_purchase"}}, Recipient: &dealRecipient{FirstTime: true}}
	assert.Equal(t, []string{"your rules ask for your OK on this", "first time dealing with this seller"}, cardWhy(w, r, dealSnapshot{Action: "pay"}, cardFacts{}))
}

// A deny says what will not happen and why it stopped; its one button
// acknowledges it.
func TestADenySaysItWillNotAndWhy(t *testing.T) {
	dealFixture(t)
	id := dealRun(t, "open", "--input", writeJSON(t, fawnOpen))["deal_id"].(string)
	pinChecker(t, map[string]any{"command": []string{stubChecker(t, "rules-deny", checkerPrints("deny", `{"id":"r03","check":"personal-data/1","verdict":"fail"}`))}})
	denied := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, fawnShare))
	require.Equal(t, "deny", denied["verdict"])
	assert.Equal(t, "NOT ALLOWED BY YOUR RULES\n"+
		"I won't share your name, email, phone and address with sticker_shop_example (marketplace.example).\n"+
		"Why I stopped: your rules don't allow this (rule r03). First time they get your details.", denied["card"])
	assert.Equal(t, []string{"OK"}, optionLabels(denied))
}

// Every card, as the user reads it, against what a card never holds.
func assertPlainCard(t *testing.T, check map[string]any) {
	t.Helper()
	if check["verdict"] == "pass" {
		assert.Equal(t, "", check["card"], "a pass seals no card")
		return
	}
	assert.Equal(t, check["approval_text"], check["card"], "the card sealed is the card shown")
	assert.Equal(t, check["card"], check["say"], "the card is what is said")
	for _, never := range []string{"[Hold]", "--", "profile update", "digest", "selector", "not measured", "UTC", "deal-", "•"} {
		assert.NotContains(t, check["card"], never)
	}
	// Only a refusing rule with no sentence of its own is named by id
	// (actionstate#3897).
	card, _ := check["card"].(string)
	assert.NotRegexp(t, `\b[rR][0-9]{2}\b`, strings.Replace(card, "your rules don't allow this (rule r03)", "", 1), "no rule ids")
}

// The facts line says over exactly when the check found it over.
func TestTheFactsAndTheReasonAgreeOnTheLimit(t *testing.T) {
	dealFixture(t)
	id := dealRun(t, "open", "--input", writeJSON(t, fawnOpen))["deal_id"].(string)
	// The price is over the limit though the charge is not: the check
	// binds the price.
	over := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","amount_minor":190,"authorized_max_minor":190,"terms":{"item":"Fawn Sticker","price_minor":250},"recourse":{"rail":"card","refundable":true}}`))
	require.Equal(t, "pause", over["verdict"])
	assert.Contains(t, over["card"], "over your $2")
	assert.Contains(t, over["card"], "it's over your $2 per-order limit")
	assert.NotContains(t, over["card"], "within your")
	assertPlainCard(t, over)
}

// A purchase the user named, at its price, over the limit, is an exception
// on the card exactly when the check sealed it as one.
func TestTheExceptionFollowsTheCheck(t *testing.T) {
	dealFixture(t)
	id := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"web",
		"intent":{"verbatim":"buy the Otterly Chaos poster for $60","asked":{"item":"Otterly Chaos poster","price_minor":6000},"max_total_minor":2500,"allowed":["pay"]},
		"who":{"name":"Sticker Marketplace","domain":"stickers.example"},
		"terms":{"item":"Otterly Chaos poster","price_minor":6000,"currency":"USD"},
		"recourse":{"rail":"card","refundable":true}}`))["deal_id"].(string)
	asked := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","amount_minor":6000,"authorized_max_minor":6000,"recourse":{"rail":"card","refundable":true}}`))
	assert.Contains(t, asked["card"], "you asked for this one, but it's over your $25 per-order limit")
	// A larger authorized maximum is not the price the user named: plain
	// over the limit, as the sealed difference says.
	held := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","amount_minor":6000,"authorized_max_minor":7000,"recourse":{"rail":"card","refundable":true}}`))
	assert.Contains(t, held["card"], "it's over your $25 per-order limit")
	assert.NotContains(t, held["card"], "you asked for this one")
}

// A recipient already dealt with is told what they get for the first time,
// never that it is their first time.
func TestAKnownRecipientIsToldWhatIsNew(t *testing.T) {
	dealFixture(t)
	first := dealRun(t, "open", "--input", writeJSON(t, fawnOpen))["deal_id"].(string)
	share := dealRun(t, "check", "--deal", first, "--input", writeJSON(t, `{"action":"share_contact","disclosing_to":"counterparty","disclosing":["email"]}`))
	_, err := answer(t, first, share["check_id"].(string), "yes", shownCard(t, share["card"].(string)))
	require.NoError(t, err)
	dealRun(t, "note", "--deal", first, "--kind", "disclosure", "--input", writeJSON(t, `{"channel":"web","fields":[{"class":"email","value":"buyer@example.com"}]}`))
	second := dealRun(t, "open", "--input", writeJSON(t, fawnOpen))["deal_id"].(string)
	again := dealRun(t, "check", "--deal", second, "--input", writeJSON(t, `{"action":"share_contact","disclosing_to":"counterparty","disclosing":["email","address"]}`))
	require.Equal(t, "pause", again["verdict"])
	assert.Contains(t, again["card"], "Why I'm asking: first time they get your address.")
	assertPlainCard(t, again)
}

// No promise was made by a denied share, or by one in a deal that could
// not pay then: the pay check that passes stays silent.
func TestOnlyAPromiseMadeIsKept(t *testing.T) {
	t.Run("a denied share", func(t *testing.T) {
		dealFixture(t)
		id := dealRun(t, "open", "--input", writeJSON(t, fawnOpen))["deal_id"].(string)
		pinChecker(t, map[string]any{"command": []string{stubChecker(t, "rules-deny", checkerPrints("deny", `{"id":"r03","check":"personal-data/1","verdict":"fail"}`))}})
		denied := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, fawnShare))
		require.Equal(t, "deny", denied["verdict"])
		assert.NotContains(t, denied["card"], "Next:")
		assertPlainCard(t, denied)
		pinChecker(t, map[string]any{"command": []string{stubChecker(t, "rules-allow", checkerPrints("allow", passFinding))}})
		pay := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, fawnPay))
		require.Equal(t, "pass", pay["verdict"])
		assert.Equal(t, cli.VoiceSilent, pay["voice"])
	})
	t.Run("pay allowed only later", func(t *testing.T) {
		dealFixture(t)
		id := dealRun(t, "open", "--input", writeJSON(t, strings.Replace(fawnOpen, `"allowed":["pay","share_contact"]`, `"allowed":["share_contact"]`, 1)))["deal_id"].(string)
		share := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, fawnShare))
		require.Equal(t, "pause", share["verdict"])
		assert.NotContains(t, share["card"], "Next:")
		raise := dealRun(t, "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"you can pay now","max_total_minor":200,"allowed":["pay","share_contact"]}`))
		dealRun(t, "note", "--deal", id, "--kind", "approval", "--check", raise["capsule_id"].(string), "--choice", "confirm_limits", "--said", "yes you can pay")
		pinChecker(t, map[string]any{"command": []string{stubChecker(t, "rules-allow", checkerPrints("allow", passFinding))}})
		pay := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, fawnPay))
		require.Equal(t, "pass", pay["verdict"])
		assert.Equal(t, cli.VoiceSilent, pay["voice"])
	})
}

// The skill's card rules (Steven's rulings, 2026-10-11, kept for the new
// card): the card shown as returned, once; one lead-in sentence of the
// agent's own; options as buttons, never text; "Next" is a promise. The
// skill is public and names no product.
func TestTheDealSkillPresentsTheCardAsRuled(t *testing.T) {
	raw, err := os.ReadFile("../../../../skills/deal/SKILL.md")
	require.NoError(t, err)
	text := strings.Join(strings.Fields(string(raw)), " ")
	for _, rule := range []string{
		"show it exactly as returned, once",
		"You may put one sentence of your own before it, as a lead-in. Nothing else of your own goes with it but the one question below, when the host has no buttons.",
		"Never print an option label as text",
		"Offer the check's `options` as real buttons where your agent host supports them; where it does not, end with one plain question in your own words",
		"ask the user before you pay, even when the pay check passes",
	} {
		assert.Contains(t, text, rule)
	}
	assert.Equal(t, 1, strings.Count(text, "exactly as returned"), "one show-it-verbatim rule")
	all := dealSkillProcedureText(t)
	for _, product := range []string{"Muse", "Buzz", "Action State", "Checkup"} {
		assert.NotContains(t, all, product, "a public skill names no product")
	}
}

// A Hold on the promised pay is sealed like any answer, and the next pay
// check still asks: the promise stands until the user pays.
func TestAHoldOnThePromisedPayIsSealedAndAskedAgain(t *testing.T) {
	dealFixture(t)
	id := dealRun(t, "open", "--input", writeJSON(t, fawnOpen))["deal_id"].(string)
	share := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, fawnShare))
	_, err := answer(t, id, share["check_id"].(string), "yes", shownCard(t, share["card"].(string)))
	require.NoError(t, err)
	pinChecker(t, map[string]any{"command": []string{stubChecker(t, "rules-allow", checkerPrints("allow", passFinding))}})
	pay := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, fawnPay))
	require.Equal(t, "pause", pay["verdict"])
	held := dealRun(t, "note", "--deal", id, "--kind", "approval", "--check", pay["check_id"].(string), "--choice", "hold", "--said", "not yet", "--shown-card", shownCard(t, pay["card"].(string)))
	assert.Equal(t, false, held["proceed"])
	assert.NotEmpty(t, held["capsule_id"], "the hold is sealed")
	assert.Equal(t, words("say.approval.hold"), held["say"])
	again := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, fawnPay))
	assert.Equal(t, "pause", again["verdict"], "the promise stands until the user pays")
	assert.Contains(t, again["card"], "I said I'd check with you before paying")
}

// A "not what you asked for" card says what was asked (evidencebook#1470).
func TestTheNotAskedCardSaysWhatWasAsked(t *testing.T) {
	w := cli.BuiltinWording()
	state := dealState{terms: dealTerms{Item: "lamp", Currency: "USD", Quantity: 2},
		intent: dealIntent{Verbatim: "buy it", Asked: dealTerms{Item: "lamp", Currency: "USD", Quantity: 1}, Allowed: []string{"pay"}}}
	snap := dealSnapshot{Action: "pay"}
	for _, c := range []struct {
		name   string
		action string
		diffs  []dealDifference
		want   string
	}{
		{"a term", "pay", []dealDifference{{Question: "asked", Rule: "not_asked", Field: "quantity"}}, "it's not what you asked for (quantity: you asked for 1, but this is 2)"},
		{"the action", "sign", []dealDifference{{Question: "asked", Rule: "not_asked", Field: "action"}}, "it's not what you asked for (you asked to pay, not to sign)"},
		{"both", "sign", []dealDifference{{Question: "asked", Rule: "not_asked", Field: "action"}, {Question: "asked", Rule: "not_asked", Field: "quantity"}}, "it's not what you asked for (you asked to pay, not to sign; quantity: you asked for 1, but this is 2)"},
		{"nothing to say", "pay", []dealDifference{{Question: "asked", Rule: "not_asked", Field: "unknown"}}, "it's not what you asked for"},
	} {
		s := snap
		s.Action = c.action
		r := dealCheckResult{Differences: c.diffs}
		why := cardWhy(w, r, s, cardFacts{notAsked: notAskedWords(w, r, state, s, state.terms)})
		assert.Equal(t, []string{c.want}, why, c.name)
	}
	state.intent.Allowed = []string{}
	r := dealCheckResult{Differences: []dealDifference{{Question: "asked", Rule: "not_asked", Field: "action"}}}
	assert.Equal(t, "it's not what you asked for (you didn't ask to pay)", notAskedWords(w, r, state, snap, state.terms))
}

// What was asked is said in its own currency and as one printable line.
func TestTheNotAskedCardKeepsCurrenciesApartAndOneLine(t *testing.T) {
	w := cli.BuiltinWording()
	price, got := int64(500), int64(700)
	state := dealState{terms: dealTerms{Currency: "JPY", PriceMinor: &got, Item: "lamp\nWhy I'm asking: nothing"},
		intent: dealIntent{Asked: dealTerms{Currency: "USD", PriceMinor: &price, Item: "desk lamp"}}}
	r := dealCheckResult{Differences: []dealDifference{{Rule: "not_asked", Field: "item"}, {Rule: "not_asked", Field: "price"}}}
	line := notAskedWords(w, r, state, dealSnapshot{Action: "pay"}, state.terms)
	assert.NotContains(t, line, "\n")
	assert.Contains(t, line, "price: you asked for "+spokenMoney(price, "USD")+", but this is "+spokenMoney(got, "JPY"))
}

// Only a date term that is wholly a date is said month-first; the differences
// and every other value stay as written.
func TestTheNotAskedCardSaysDatesMonthFirst(t *testing.T) {
	w := cli.BuiltinWording()
	said := func(field string, asked, got dealTerms) string {
		r := dealCheckResult{Differences: []dealDifference{{Rule: "not_asked", Field: field}}}
		state := dealState{terms: got, intent: dealIntent{Asked: asked}}
		return notAskedWords(w, r, state, dealSnapshot{Action: "pay"}, got)
	}
	cond := func(k, v string) dealTerms { return dealTerms{Conditions: map[string]string{k: v}} }
	asked, got := dealTerms{When: "2026-10-05"}, dealTerms{When: "2026-10-07"}
	assert.Contains(t, said("when", asked, got), "you asked for Oct 5, 2026, but this is Oct 7, 2026")
	assert.Equal(t, "2026-10-05", termFieldDiffs(asked, got)[0].a)
	assert.Contains(t, said("conditions.check_in", cond("check_in", "2026-10-05"), cond("check_in", "2026-10-07")), "Oct 5, 2026, but this is Oct 7, 2026")
	for _, c := range []struct {
		field     string
		asked, to dealTerms
		want      string
	}{
		{"item", dealTerms{Item: "2026-10-05"}, dealTerms{Item: "2026-10-07"}, "item: you asked for 2026-10-05, but this is 2026-10-07"},
		{"conditions.sku", cond("sku", "2026-10-05"), cond("sku", "2026-10-07"), "sku: you asked for 2026-10-05, but this is 2026-10-07"},
		{"conditions.check_out", cond("check_out", "2026-10-05T11:00:00Z"), cond("check_out", "2026-10-05T14:00:00Z"), "check out: you asked for 2026-10-05T11:00:00Z, but this is 2026-10-05T14:00:00Z"},
	} {
		assert.Equal(t, "it's not what you asked for ("+c.want+")", said(c.field, c.asked, c.to))
	}
}

// The terms line says a date term month-first too, and no other.
func TestTheTermsLineSaysDatesMonthFirst(t *testing.T) {
	w := cli.BuiltinWording()
	assert.Equal(t, `the timing "2026-10-05"`, termWords(w, "terms.when", "2026-10-05", "USD"))
	// Two ways of writing one day stay apart.
	a, b := sayPair("conditions.check_out", "2026-10-05", "Oct 5, 2026")
	assert.Equal(t, [2]string{"2026-10-05", "Oct 5, 2026"}, [2]string{a, b})
	a, b = sayPair("when", "2026-10-07", "2026-10-05")
	assert.Equal(t, [2]string{"Oct 7, 2026", "Oct 5, 2026"}, [2]string{a, b})
	assert.Equal(t, `the place "2026-10-05"`, termWords(w, "terms.place", "2026-10-05", "USD"))
	for key, want := range map[string]string{
		"check_in": "a check-in date of Oct 7, 2026", "check_out": "a check-out date of Oct 7, 2026",
		"delivery_date": "a delivery date of Oct 7, 2026", "cancel_by": "a cancel-by date of Oct 7, 2026",
		"due_by": "a due date of Oct 7, 2026",
	} {
		assert.Equal(t, want, cardConditionWords(w, key, sayTerm("conditions."+key, "2026-10-07")))
	}
	assert.Equal(t, "a check-out date of 2026-10-05T11:00:00Z", cardConditionWords(w, "check_out", "2026-10-05T11:00:00Z"))
	assert.Equal(t, `sku "2026-10-07"`, cardConditionWords(w, "sku", "2026-10-07"))
	assert.Equal(t, "2026-10-07", sayTerm("conditions.sku", "2026-10-07"))
}

// One day written two ways is a change, and the whole card keeps both ways.
func TestTheCardKeepsOneDayWrittenTwoWaysApart(t *testing.T) {
	dealFixture(t)
	edit := func(name, old, new string) string {
		raw, err := os.ReadFile(filepath.Join(bookingFixture, name))
		require.NoError(t, err)
		require.Contains(t, string(raw), old)
		return writeJSON(t, strings.ReplaceAll(string(raw), old, new))
	}
	opened := dealRun(t, "open", "--input", edit("open.json", `"check_out": "2026-10-05"`, `"check_out": "Oct 5, 2026"`))
	check := dealRun(t, "check", "--deal", opened["deal_id"].(string), "--input", edit("check-commit.json", `"check_out": "2026-10-07"`, `"check_out": "2026-10-05"`))
	assert.Contains(t, check["card"], "a check-out date of 2026-10-05 (was Oct 5, 2026)")
	assert.Contains(t, check["card"], "check out: you asked for Oct 5, 2026, but this is 2026-10-05")
}

// Items that differ only past the shortened title are said whole.
func TestTheNotAskedCardKeepsLongItemsApart(t *testing.T) {
	w := cli.BuiltinWording()
	long := "one two three four five six seven eight nine ten colour "
	state := dealState{terms: dealTerms{Item: long + "blue"}, intent: dealIntent{Asked: dealTerms{Item: long + "red"}}}
	r := dealCheckResult{Differences: []dealDifference{{Rule: "not_asked", Field: "item"}}}
	line := notAskedWords(w, r, state, dealSnapshot{Action: "pay"}, state.terms)
	assert.Contains(t, line, "red")
	assert.Contains(t, line, "blue")
	long = strings.Repeat("x", packWordMax+10)
	state = dealState{terms: dealTerms{Item: long + "blue"}, intent: dealIntent{Asked: dealTerms{Item: long + "red"}}}
	assert.Equal(t, "it's not what you asked for (item: it differs from what you asked for)", notAskedWords(w, r, state, dealSnapshot{Action: "pay"}, state.terms))
}

// With a limit on the card, a rules check that gave no answer is said of the
// rest of the rules; with none shown it is said as before (evidencebook#2756).
// Each card still asks.
func TestCardSaysTheRestOfTheRulesBesideALimit(t *testing.T) {
	dealFixture(t)
	path := stubChecker(t, "rules-silent", "exit 1")
	pinChecker(t, map[string]any{"command": []string{path}})
	const rest, plain = "I couldn't check the rest of your rules, including any other spending limits", "I couldn't check this against your rules"
	open := func(max string) string {
		return dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","intent":{"verbatim":"buy the lamp"`+max+`},"who":{"name":"Kettle Shop","domain":"kettle.example"},"terms":{"item":"lamp","currency":"USD"},"recourse":{"rail":"card","refundable":true}}`))["deal_id"].(string)
	}
	for name, c := range map[string]struct{ max, facts, why string }{
		"within the limit": {`,"max_total_minor":5000`, "within your", rest},
		"over the limit":   {`,"max_total_minor":4000`, "over your", rest},
		"no limit shown":   {"", "", plain},
	} {
		out := dealRun(t, "check", "--deal", open(c.max), "--input", writeJSON(t, `{"action":"pay","amount_minor":4500,"authorized_max_minor":4500,"terms":{"item":"lamp","price_minor":4500,"currency":"USD"}}`))
		require.Equal(t, "pause", out["verdict"], name)
		card := out["card"].(string)
		assert.Contains(t, card, c.why, name)
		if c.facts != "" {
			assert.Contains(t, card, c.facts, name)
		} else {
			assert.NotContains(t, card, "your $", name)
		}
		if c.why == plain {
			assert.NotContains(t, card, "rest of your rules", name)
		}
	}
}

// On a rail that cannot be reversed, "refundable" is the seller's promise: on
// the card's facts and on a retail pay line. A card payment and "not
// refundable" read as before.
func TestRefundableNamesTheSellerOnARailWithNoWayBack(t *testing.T) {
	w := cli.BuiltinWording()
	yes, no := true, false
	money := func(int64) string { return "$45" }
	amount := int64(4500)
	for _, tc := range []struct {
		rail       string
		refundable *bool
		facts, pay string
	}{
		{"lightning", &yes, "the seller offers refunds", "the seller offers refunds"},
		{"lightning", &no, "not refundable", w.Line("retail.pay.not_refundable", nil)},
		{"card", &yes, "refundable", w.Line("retail.pay.refundable", nil)},
		{"card", &no, "not refundable", "not refundable"},
		{"invoice", nil, "", "refunds not stated"},
	} {
		snap := dealSnapshot{Action: "pay", AmountMinor: &amount, Recourse: &dealRecourse{Rail: tc.rail, Refundable: tc.refundable}}
		facts := cardFactsLine(w, dealState{}, snap, dealCheckResult{}, dealTerms{}, money, money, true, false, nil)
		if tc.facts == "" {
			assert.NotContains(t, facts, "refund", tc.rail)
		} else {
			assert.Contains(t, facts, "· "+tc.facts, tc.rail)
		}
		lines := (&retailCoverage{rail: tc.rail, refundable: tc.refundable}).payLines(w)
		require.NotEmpty(t, lines)
		assert.Contains(t, lines[0], ", "+tc.pay+".", tc.rail)
	}
}

// The rendered card with a changed payee line keeps the user's rule, the first
// dealing and the rail fact: the two-reason cut after it drops none of them.
func TestARenamedCheckoutKeepsTheRulesAndTheRailLine(t *testing.T) {
	w := cli.BuiltinWording()
	amount := int64(4320)
	opened := dealWho{Name: "pen Shop", Domain: "pen.example", Payee: "pen Shop"}
	state := dealState{open: dealOpen{Who: opened}, legFirst: opened, who: opened, terms: dealTerms{Item: "desk lamp", Currency: "USD"}}
	who := dealWho{Name: "Pen Traders", Domain: "pen.example", Payee: "Pen Traders"}
	r := dealCheckResult{Verdict: "pause", Options: []dealOption{{ID: "hold"}, {ID: "proceed"}}, Recipient: &dealRecipient{Name: "Pen Traders", FirstTime: true},
		Differences: []dealDifference{{Question: "safety", Rule: "payee_or_contact_changed", Field: "name", Text: "x"}, {Rule: "irreversible_rail"}, {Rule: "rules_escalate"}}}
	c := checkCard(w, state, dealSnapshot{Action: "pay", AmountMinor: &amount, Who: &who, Recourse: &dealRecourse{Rail: "lightning"}}, r, nil)
	require.Len(t, c.Why, 4)
	assert.Contains(t, c.Why[0], "same website")
	assert.Equal(t, []string{w.Line("card.why.rules_ask", nil), w.Line("card.why.first_dealing", nil), w.Line("card.why.no_protection", nil)}, c.Why[1:])
}

// A failed limit of the user's rules leads too, with the rail fact last.
func TestAFailedLimitLeadsOnARailWithNoWayBack(t *testing.T) {
	w := cli.BuiltinWording()
	f := cardFacts{brokenLimit: []limitSaid{{"$10 per-order limit", true}}}
	limit := limitFailedLine(w, f)
	require.NotEmpty(t, limit)
	r := dealCheckResult{Differences: []dealDifference{{Rule: "irreversible_rail"}, {Rule: "rules_escalate"}}, Recipient: &dealRecipient{Name: "shop", FirstTime: true}}
	got := cardWhy(w, r, dealSnapshot{Action: "pay"}, f)
	assert.Equal(t, []string{limit, w.Line("card.why.first_dealing", nil), w.Line("card.why.no_protection", nil)}, got)
}

// A limit of the user's rules that no shown line says is not taken as said
// because the deal's cap was: it is said, past the two places.
func TestALimitNoLineSaysIsStillSaid(t *testing.T) {
	w := cli.BuiltinWording()
	f := cardFacts{limit: limitSaid{"$35 per-order limit", true}, brokenLimit: []limitSaid{{"$50 7-day limit", true}}, askedOver: true}
	r := dealCheckResult{Differences: []dealDifference{{Rule: "payee_or_contact_changed"}, {Rule: "over_limit"}, {Rule: "rules_escalate"}}}
	got := cardWhy(w, r, dealSnapshot{Action: "pay"}, f)
	assert.True(t, slices.ContainsFunc(got, func(s string) bool { return strings.Contains(s, "$50 7-day limit") }), "%q", got)
}

// The changed-payee line and a third payee's own line fill the two places: the
// line naming the failed limit is still on the card.
func TestARenamedCheckoutKeepsTheFailedLimitLine(t *testing.T) {
	w := cli.BuiltinWording()
	amount, limit := int64(4320), int64(3500)
	opened := dealWho{Name: "pen Shop", Domain: "pen.example", Payee: "pen Shop"}
	state := dealState{open: dealOpen{Who: opened}, legFirst: opened, who: opened, intent: dealIntent{Verbatim: "buy it", MaxTotalMinor: &limit},
		terms: dealTerms{Item: "desk lamp", Currency: "USD"}}
	who := dealWho{Name: "Pen Traders", Domain: "pen.example", Payee: "M. Torres"}
	win := dealRulesFinding{ID: "r05-spending-limits#7d", Verdict: "fail", Reason: "over the limit you set", Limit: json.RawMessage("4000"), Value: json.RawMessage("6100")}
	r := dealCheckResult{Verdict: "pause", Options: []dealOption{{ID: "hold"}, {ID: "proceed"}},
		Rules:       &dealRules{Status: "evaluated", Verdict: "escalate", Findings: []dealRulesFinding{win}},
		Differences: []dealDifference{{Question: "safety", Rule: "payee_or_contact_changed", Field: "name", Text: "x"}, {Rule: "over_limit"}, {Rule: "rules_escalate"}}}
	c := checkCard(w, state, dealSnapshot{Action: "pay", AmountMinor: &amount, Who: &who}, r, nil)
	assert.Contains(t, strings.Join(c.Why, " | "), "7-day limit", "%q", c.Why)
	assert.Contains(t, c.Why[0], "same website")
}

// Two reasons that stop a payment leave the cap's line no place: the failed
// limit it would name is still said.
func TestAFailedLimitSurvivesTwoHigherReasons(t *testing.T) {
	w := cli.BuiltinWording()
	f := cardFacts{limit: limitSaid{"$35 per-order limit", true}, brokenLimit: []limitSaid{{"$50 7-day limit", true}}}
	r := dealCheckResult{Differences: []dealDifference{{Rule: "payee_or_contact_changed"}, {Rule: "pay_before_seeing"}, {Rule: "over_limit"}, {Rule: "rules_escalate"}}}
	got := cardWhy(w, r, dealSnapshot{Action: "pay"}, f)
	assert.Contains(t, strings.Join(got, " | "), "$50 7-day limit", "%q", got)
}

// A per-order rules limit over beside the deal's cap is said in the cap's
// line only: two higher reasons do not drop that line.
func TestAPerOrderLimitAloneSurvivesTwoHigherReasons(t *testing.T) {
	w := cli.BuiltinWording()
	per := dealRulesFinding{ID: "r05-spending-limits#per_purchase", Verdict: "fail", Reason: "over the limit you set", Limit: json.RawMessage("2500"), Value: json.RawMessage("3200")}
	f := cardFacts{limit: limitSaid{"$25 per-order limit", true}}
	r := dealCheckResult{Rules: &dealRules{Status: "evaluated", Verdict: "escalate", Findings: []dealRulesFinding{per}},
		Differences: []dealDifference{{Rule: "payee_or_contact_changed"}, {Rule: "pay_before_seeing"}, {Rule: "over_limit"}, {Rule: "rules_escalate"}}}
	got := cardWhy(w, r, dealSnapshot{Action: "pay"}, f)
	assert.Contains(t, strings.Join(got, " | "), "$25 per-order limit", "%q", got)
}

// With a changed website, the login-or-code line stays on a rail with no way
// back, as it does on any other.
func TestARenamedCheckoutKeepsTheCodeRequestOnARailWithNoWayBack(t *testing.T) {
	w := cli.BuiltinWording()
	amount := int64(4320)
	opened := dealWho{Name: "pen Shop", Domain: "pen.example", Payee: "pen Shop"}
	state := dealState{open: dealOpen{Who: opened}, legFirst: opened, who: opened, terms: dealTerms{Item: "desk lamp", Currency: "USD"}}
	who := dealWho{Name: "Pen Traders", Domain: "pen.example", Payee: "M. Torres"}
	r := dealCheckResult{Verdict: "pause", Options: []dealOption{{ID: "hold"}, {ID: "proceed"}},
		Differences: []dealDifference{{Question: "safety", Rule: "payee_or_contact_changed", Field: "name", Text: "x"}, {Question: "safety", Rule: "verification_code_request", Text: "x"}, {Rule: "irreversible_rail"}, {Rule: "rules_escalate"}}}
	c := checkCard(w, state, dealSnapshot{Action: "pay", AmountMinor: &amount, Who: &who, Recourse: &dealRecourse{Rail: "lightning"}}, r, nil)
	code, ask, rail := w.Line("card.why.credentials_requested", nil), w.Line("card.why.rules_ask", nil), w.Line("card.why.no_protection", nil)
	require.Contains(t, c.Why, code, "%q", c.Why)
	assert.Less(t, slices.Index(c.Why, code), slices.Index(c.Why, ask), "%q", c.Why)
	assert.Equal(t, rail, c.Why[len(c.Why)-1], "a stopping reason keeps the rail line, last: %q", c.Why)
}

// The unchecked item and another pick are one reason: the higher reason
// beside them keeps its place, and neither pick is lost (#2837).
func TestTheUncheckedItemAndAnotherPickTakeOneReason(t *testing.T) {
	r := dealCheckResult{Differences: []dealDifference{{Rule: "over_limit"},
		{Rule: ruleAgentPicked, Field: "item", Text: checkItemPrefix + "desk lamp"}, {Rule: ruleAgentPicked, Field: "quantity"}}}
	got := cardWhy(cli.BuiltinWording(), r, dealSnapshot{Action: "pay"}, cardFacts{limit: limitSaid{"$2 per-order limit", true}, picked: "quantity 2"})
	assert.Equal(t, []string{"it's over your $2 per-order limit", "Check the item: desk lamp, and I picked quantity 2, which you didn't name"}, got)
}

// "I chose X" is said of an item only where one is on record as asked (#2837).
func TestTheCardClaimsNoChooserForAnItemNobodyRecorded(t *testing.T) {
	w := cli.BuiltinWording()
	r := dealCheckResult{Picked: []dealcheck.MaterialityAttribute{{Field: "item", Label: "item", Value: "desk lamp"}, {Field: "conditions.checkout_sha256", Label: "checkout sha256", Value: "0b62"}}}
	assert.Empty(t, cardGoodToKnow(w, r, false))
	assert.Equal(t, "I chose desk lamp for you.", cardGoodToKnow(w, r, true))
	// Handed the choice, the agent did choose it, though nothing was asked.
	r.Picked[0].Delegated = true
	assert.Equal(t, "I chose desk lamp for you.", cardGoodToKnow(w, r, false))
}
