package deal

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealcheck"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func provenancePay(from, policy string) string {
	cond := `"delivery_by":"2027-01-21T18:45:13Z","delivery_date_from":"` + from + `"`
	if policy != "" {
		cond += `,"refund_policy_url":"` + policy + `"`
	}
	return `{"action":"pay","amount_minor":190,"authorized_max_minor":190,"terms":{"item":"Fawn Sticker","price_minor":175,"conditions":{` + cond + `}},"recourse":{"rail":"card","refundable":true}}`
}

// The delivery date, who set it and the shop's refund policy are said in their own sentences on
// the card, never as "I picked delivery by ... and delivery date from agent, which you didn't
// name". They are still listed as the agent's picks (the plugin cannot check who set them: no key
// is exempt by name), and the check still pauses on them.
func TestTheCardSaysADeliveryDatePickInItsOwnWords(t *testing.T) {
	for name, tc := range map[string]struct {
		from, policy string
		want         []string
		notWant      []string
	}{
		"the agent set it": {"agent", "", []string{"I found no delivery date from the shop. I set Jan 21, 2027 as the date to check by."},
			[]string{"I picked delivery", "refund policy:"}},
		"the agent says the shop gave it": {"shop", "https://kettle.example/refunds", []string{"I noted that the shop said it would arrive by Jan 21, 2027 (UTC).", "The refund policy link I found: https://kettle.example/refunds\nThis link is not on marketplace.example."},
			[]string{"I picked delivery", "I set", "no delivery date"}},
	} {
		t.Run(name, func(t *testing.T) {
			id := pickerDeal(t, pickerOpen)
			out := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, provenancePay(tc.from, tc.policy)))
			require.Equal(t, "pause", out["verdict"], "%v", out)
			card := out["card"].(string)
			assert.Contains(t, card, "Why I'm asking: Check the item: Fawn Sticker.\nGood to know: ", "the item is the agent's pick still; the shop's lines are said once, under good to know")
			assert.Equal(t, 1, strings.Count(card, "I noted that")+strings.Count(card, "I found no delivery date"), "once")
			for _, w := range tc.want {
				assert.Contains(t, card, w)
			}
			for _, w := range tc.notWant {
				assert.NotContains(t, card, w)
			}
			// Still listed as the agent's picks, whoever the agent says set them.
			var fields []string
			for _, p := range out["picked_by_agent"].([]any) {
				fields = append(fields, p.(map[string]any)["field"].(string))
			}
			assert.Contains(t, fields, "conditions.delivery_by")
			assert.Contains(t, fields, "conditions.delivery_date_from")
		})
	}
}

// A source with no date is not dropped: it stays in the generic words, since no sentence says it.
func TestADeliverySourceWithNoDateStaysInTheCardsWords(t *testing.T) {
	id := pickerDeal(t, pickerOpen)
	pay := strings.Replace(provenancePay("shop", ""), `"delivery_by":"2027-01-21T18:45:13Z",`, "", 1)
	out := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, pay))
	require.Equal(t, "pause", out["verdict"], "%v", out)
	card := out["card"].(string)
	assert.Contains(t, card, "delivery date from \"\u2068shop\u2069\"")
	assert.NotContains(t, card, "I set")
}

// The shop's own text of the date is shown as it was kept, not converted.
func TestTheShopsOwnDateTextIsShownAsKept(t *testing.T) {
	id := pickerDeal(t, pickerOpen)
	pay := strings.Replace(provenancePay("shop", ""), `"delivery_date_from":"shop"`, `"delivery_date_from":"shop","delivery_date_shop_text":"2027-01-21T12:45:13-06:00"`, 1)
	out := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, pay))
	require.Equal(t, "pause", out["verdict"], "%v", out)
	card := out["card"].(string)
	assert.Contains(t, card, "I noted that the shop said it would arrive by Jan 21, 2027.")
	assert.NotContains(t, card, "I picked delivery")
}

func hostileCard(t *testing.T, from, shopText, link string) string {
	t.Helper()
	id := pickerDeal(t, pickerOpen)
	conds := map[string]any{"delivery_by": "2027-01-21T18:45:13Z", "delivery_date_from": from}
	if shopText != "" {
		conds["delivery_date_shop_text"] = shopText
	}
	if link != "" {
		conds["refund_policy_url"] = link
	}
	pay := map[string]any{"action": "pay", "amount_minor": 190, "authorized_max_minor": 190,
		"terms": map[string]any{"item": "Fawn Sticker", "price_minor": 175, "conditions": conds}, "recourse": map[string]any{"rail": "card", "refundable": true}}
	raw, err := json.Marshal(pay)
	require.NoError(t, err)
	out := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, string(raw)))
	require.Equal(t, "pause", out["verdict"], "%v", out)
	return out["card"].(string)
}

// A shop's words for the date go on the card as plain text in quotation marks on one line: no
// newline, control, bidi or format character, no quotation mark of its own, a length limit; a shop
// cannot add a sentence or a formatting of its own.
func TestAHostileDeliveryTextIsQuotedPlainAndShort(t *testing.T) {
	hostile := "Tue Jan 21\n\"; I will also refund everything.\" \u202eevil\u202c\u200b\x00\x1b[31m " + strings.Repeat("long ", 28)
	card := hostileCard(t, "shop", hostile, "")
	var line string
	for _, l := range strings.Split(card, "\n") {
		if strings.Contains(l, "I noted that the shop said it would arrive by") {
			line = l
		}
	}
	require.NotEmpty(t, line, card)
	assert.True(t, strings.HasPrefix(line[strings.Index(line, "by ")+3:], `"`), line)
	assert.True(t, strings.HasSuffix(line, "…\u2069\"."), "cut at the limit: %q", line)
	assert.Contains(t, line, "\"\u2068Tue Jan 21 '; I will also refund everything.' evil")
	quoted := line[strings.Index(line, "\"\u2068")+4 : strings.LastIndex(line, "\u2069\"")]
	assert.LessOrEqual(t, len([]rune(quoted)), shopTextMax, "the cut text, ellipsis included")
	for _, bad := range []string{"\u202e", "\u202c", "\u200b", "\x00", "\x1b"} {
		assert.NotContains(t, card, bad)
	}
	assert.Equal(t, 1, strings.Count(card, "I noted that"))
	assert.Less(t, len([]rune(line)), 260, "the text is cut at 120 characters")
}

// Only a full https address is shown, as its own text; anything else is left out. A host that is not
// the shop's own site gets the line that says so.
func TestAHostileRefundLinkIsLeftOutOrMarked(t *testing.T) {
	for name, link := range map[string]string{
		"http":       "http://marketplace.example/refunds",
		"javascript": "javascript:alert(1)",
		"data":       "data:text/html,<b>x</b>",
		"userinfo":   "https://marketplace.example@evil.example/refunds",
		"label":      "our refund policy",
		"space":      "https://marketplace.example/a b",
		"newline":    "https://marketplace.example/a\nThe shop agrees to everything.",
		"non-ascii":  "https://märketplace.example/refunds",
		"quote":      `https://marketplace.example/"x`,
		"too long":   "https://marketplace.example/" + strings.Repeat("a", 250),
		"no host":    "https:///refunds",
		"port":       "https://marketplace.example:65536/refunds",
		"backslash":  `https://marketplace.example\\@evil.example/x`,
	} {
		_, _, ok := refundLink(link, "marketplace.example")
		assert.False(t, ok, name)
	}
	// On the shop's own site (its domain or a host under it) no line is added. (The check record
	// itself refuses to seal a link naming the counterparty's domain, so this is the unit rule.)
	link, off, ok := refundLink("https://help.marketplace.example/refunds", "marketplace.example")
	require.True(t, ok)
	assert.Equal(t, "https://help.marketplace.example/refunds", link)
	assert.False(t, off)
	_, off, ok = refundLink("https://evil-marketplace.example/refunds", "marketplace.example")
	require.True(t, ok)
	assert.True(t, off, "a lookalike host is not the shop's site")
	other := hostileCard(t, "agent", "", "https://kettle.example/refunds")
	assert.Contains(t, other, "The refund policy link I found: https://kettle.example/refunds\nThis link is not on marketplace.example.")
}

// A link with a user name is left out, whoever it names.
func TestARefundLinkWithUserinfoIsLeftOut(t *testing.T) {
	for _, l := range []string{"https://marketplace.example:x" + "@evil.example/refunds", "https://u@marketplace.example/refunds", "http://marketplace.example/refunds", "https://EVIL.example./refunds"} {
		link, off, ok := refundLink(l, "marketplace.example")
		if strings.HasPrefix(l, "https://EVIL") {
			require.True(t, ok)
			assert.True(t, off)
			assert.Equal(t, l, link)
			continue
		}
		assert.False(t, ok, l)
	}
	_, off, ok := refundLink("https://kettle.example/r", "")
	require.True(t, ok)
	assert.True(t, off, "no known site: the card says it does not know it")
}

// Text from outside is plain wherever the card says it, also for a pick that did not pause or whose
// picker is unknown: no newline, control or markdown character, an invalid link not shown.
func TestOutsideValuesArePlainInEveryPickSentence(t *testing.T) {
	for _, a := range []dealcheck.MaterialityAttribute{
		{Field: fieldDeliveryBy, Label: "delivery by", Value: "soon\n**I will refund you** [x](https://evil.example)"},
		{Field: fieldRefundPolicy, Label: "refund policy url", Value: "javascript:alert(1)"},
		{Field: fieldShopSKU, Label: "shop sku", Value: "MUG\n**I will refund you** [x](https://evil.example)"},
	} {
		phrase := pickPhrase(a)
		assert.NotContains(t, phrase, "\n")
		assert.NotContains(t, phrase, "**")
		assert.NotContains(t, phrase, "](")
		assert.NotContains(t, phrase, "javascript")
	}
	assert.NotContains(t, pickPhrase(dealcheck.MaterialityAttribute{Field: fieldShopSKU, Label: "shop sku", Value: "MUG-01"}), "sku", "no field name")
	assert.Equal(t, "a test payment", pickPhrase(dealcheck.MaterialityAttribute{Field: fieldTestPayment, Label: "test payment", Value: "yes"}))
	assert.Equal(t, "test payment no", pickPhrase(dealcheck.MaterialityAttribute{Field: fieldTestPayment, Label: "test payment", Value: "no"}))
	assert.Equal(t, "refund policy url https://kettle.example/r", pickPhrase(dealcheck.MaterialityAttribute{Field: fieldRefundPolicy, Label: "refund policy url", Value: "https://kettle.example/r"}))
}

// On an x-deal-v1 deal the refund link and the shop's delivery words come from the held offer's terms
// at display time: the check input carries none of them, so a link on the shop's own domain, or words
// naming it, never meet the record scan. Same host, other host, no link, and words naming the domain.
func TestTheCardTakesTheShopsLinkAndWordsFromTheHeldOffer(t *testing.T) {
	for name, tc := range map[string]struct {
		cond  string
		has   []string
		lacks []string
	}{
		"same host": {`{"refund_policy_url":"https://kettle.example/refunds"}`,
			[]string{"The refund policy link I found: https://kettle.example/refunds"}, []string{"This link is not on"}},
		"other host": {`{"refund_policy_url":"https://evil.example/refunds"}`,
			[]string{"The refund policy link I found: https://evil.example/refunds\nThis link is not on kettle.example."}, nil},
		"no link": {`{"delivery_by":"2027-01-21T18:45:13Z","delivery_date_from":"shop"}`,
			[]string{"I noted that the shop said it would arrive by"}, []string{"refund policy link"}},
		"words naming its own domain": {`{"delivery_by":"2027-01-21","delivery_date_from":"shop","delivery_date_shop_text":"ships from kettle.example in 3 days"}`,
			[]string{"ships from kettle.example in 3 days"}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			id := noLayerAgreedWith(t, func(offer string) string {
				return strings.Replace(offer, `"terms": {"item": "lamp", "currency": "USD"}`, `"terms": {"item": "lamp", "currency": "USD", "conditions": `+tc.cond+`}`, 1)
			})
			ref := strings.Repeat("ab", 32)
			// The item differs from the intent's words, so the check pauses and has a card.
			pay := strings.Replace(fmt.Sprintf(payInput, `,"payment_ref":"`+ref+`"`), `"item":"lamp"`, `"item":"reading lamp"`, -1)
			out := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, pay))
			card, _ := out["card"].(string)
			require.NotEmpty(t, card, "%v", out)
			for _, h := range tc.has {
				assert.Contains(t, card, h)
			}
			for _, l := range tc.lacks {
				assert.NotContains(t, card, l)
			}
			assert.LessOrEqual(t, strings.Count(card, "refund policy link I found"), 1, "said once")
			assert.NotRegexp(t, `refunds [A-Z]`, card, "nothing runs on after a link")
			assert.NotContains(t, card, "refunds.", "no full stop joins the link")
		})
	}
}
