package deal

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const shopRefundPage = "https://kettle.example/refunds"

// paidRefundDeal is an agreed deal whose offer names the shop's refund page,
// paid under a check that repeats the link or leaves it out.
func paidRefundDeal(t *testing.T, repeat bool) (dealID string, check map[string]any) {
	t.Helper()
	return paidLinkDeal(t, refundPolicyCondition, repeat)
}

// paidLinkDeal is paidRefundDeal with the page stated under member.
func paidLinkDeal(t *testing.T, member string, repeat bool) (dealID string, check map[string]any) {
	t.Helper()
	usePluginVerify(t)
	id := noLayerAgreedWith(t, func(o string) string {
		return strings.Replace(withRefundURL(o, shopRefundPage), refundPolicyCondition, member, 1)
	})
	conditions := ""
	if repeat {
		conditions = fmt.Sprintf(`,"conditions":{%q:%q}`, member, shopRefundPage)
	}
	check = dealRun(t, "check", "--deal", id, "--input", writeJSON(t,
		`{"action":"pay","amount_minor":4500,"authorized_max_minor":4500,"terms":{"item":"lamp","price_minor":4500,"currency":"USD"`+conditions+`},"payment_ref":"`+v1LnHash+`"}`))
	require.Equal(t, "pass", check["verdict"], "%v", check)
	checkID := check["check_id"].(string)
	dealRun(t, "settle", "--deal", id, "--check", checkID, "--sent", "--payment-ref-type", "ln.payment_hash")
	dealRun(t, "settle", "--deal", id, "--check", checkID, "--status", "settled", "--out", filepath.Join(t.TempDir(), "paid.json"))
	dealRun(t, "tick", "--now")
	return id, check
}

// A payment check that repeats the signed link to the shop's own refund page
// passes, and the first payment goes through (actionstate#4369).
func TestAPayCheckNamingTheShopsRefundPagePasses(t *testing.T) {
	paidRefundDeal(t, true)
}

var refundEncodedRun = regexp.MustCompile(`[A-Za-z0-9+/_-]{24,}`)

// addressShown counts the shop's refund address in data, its base64 runs read
// too.
func addressShown(data string) int {
	n := strings.Count(data, "kettle.example/refunds")
	for _, run := range refundEncodedRun.FindAllString(data, -1) {
		for _, enc := range []*base64.Encoding{base64.RawURLEncoding, base64.RawStdEncoding} {
			if raw, err := enc.DecodeString(strings.TrimRight(run, "=")); err == nil {
				n += addressShown(string(raw))
				break
			}
		}
	}
	return n
}

// No copy, page or History shows the address anywhere it did not before the
// check could repeat it, and what was refused stays refused.
func TestRepeatingTheLinkShowsItNowhereNew(t *testing.T) {
	for _, member := range []string{refundPolicyCondition, "returns_page"} {
		t.Run(member, func(t *testing.T) { repeatingShowsNothingNew(t, member) })
	}
}

func repeatingShowsNothingNew(t *testing.T, member string) {
	t.Helper()
	type shown struct {
		refused bool
		count   int
	}
	read := func(repeat bool) map[string]shown {
		id, _ := paidLinkDeal(t, member, repeat)
		dir := t.TempDir()
		got := map[string]shown{}
		record := func(name string, args []string, files ...string) {
			out, err := invoke(t, "", args...)
			s := shown{refused: err != nil, count: addressShown(out)}
			for _, f := range files {
				raw, readErr := os.ReadFile(f)
				if err == nil {
					require.NoError(t, readErr, name)
				}
				s.count += addressShown(string(raw))
			}
			got[name] = s
		}
		for _, share := range []string{"audit", "counterparty", "adjudicator"} {
			bundle := filepath.Join(dir, share+".json")
			record(share, shareArgs(id, share, bundle), bundle)
			page := filepath.Join(dir, share+".html")
			record(share+" page", []string{"--profile", "deal", "deal", "report", "--copy", bundle, "--html", page}, page)
		}
		history, historyPage := filepath.Join(dir, "history.json"), filepath.Join(dir, "history.html")
		record("history", []string{"--profile", "deal", "deal", "history", "--deal", id, "--to", "a buyer", "--with-payments", "--out", history, "--html", historyPage}, history, historyPage)
		return got
	}
	without, with := read(false), read(true)
	assert.Equal(t, without, with)
	assert.True(t, with["audit"].refused, "the audit copy waits until the person was told")
	// Another page's link stops the other side's copy, repeated or not.
	assert.Equal(t, member != refundPolicyCondition, with["counterparty"].refused)
	assert.Equal(t, member != refundPolicyCondition, with["counterparty page"].refused)
	assert.False(t, with["history"].refused)
}

// Only the very link the deal was opened on, on the shop's own https origin,
// in that one member of a payment check, is read past.
func TestOnlyThatMemberOfAPayCheckIsReadPast(t *testing.T) {
	record := func(action, member, link string) []byte {
		return []byte(fmt.Sprintf(`{"body":{"action":%q,"terms":{"conditions":{%q:%q}}}}`, action, member, link))
	}
	opened := func(link string) []sealedEvent {
		return []sealedEvent{{Event: dealEvent{Kind: "open", Open: &dealOpen{Who: dealWho{Domain: "kettle.example"},
			Terms: dealTerms{Conditions: map[string]string{refundPolicyCondition: link}}}}}}
	}
	own := "https://Kettle.example:443/refunds?from=kettle.example"
	cut, changed, err := withoutOwnLinkOrigins(record("pay", refundPolicyCondition, own), opened(own), dealEvent{})
	require.NoError(t, err)
	require.True(t, changed)
	assert.Equal(t, 1, strings.Count(strings.ToLower(string(cut)), "kettle.example"), "the rest of the link is read: %s", cut)
	for name, link := range map[string]string{
		"prefix":    "https://kettle.example.evil.test/refunds",
		"userinfo":  "https://someone@kettle.example/refunds",
		"port":      "https://kettle.example:8443/refunds",
		"not https": "http://kettle.example/refunds",
	} {
		_, changed, err := withoutOwnLinkOrigins(record("pay", refundPolicyCondition, link), opened(link), dealEvent{})
		require.NoError(t, err)
		assert.False(t, changed, name)
	}
	for name, c := range map[string]struct {
		payload []byte
		events  []sealedEvent
	}{
		"another path than opened": {record("pay", refundPolicyCondition, shopRefundPage+"/other"), opened(shopRefundPage)},
		"opened with no link":      {record("pay", refundPolicyCondition, shopRefundPage), opened("")},
		"other member":             {record("pay", "pickup_note", shopRefundPage), opened(shopRefundPage)},
		"not a payment":            {record("cancel", refundPolicyCondition, shopRefundPage), opened(shopRefundPage)},
	} {
		_, changed, err := withoutOwnLinkOrigins(c.payload, c.events, dealEvent{})
		require.NoError(t, err)
		assert.False(t, changed, name)
	}
}

// A test shop answers over plain http under a name reserved for this machine:
// its refund page may be repeated at the pay check too (actionstate#4341).
// Any other plain http address is still refused.
func TestAPayCheckNamingATestShopsRefundPagePasses(t *testing.T) {
	for _, tc := range []struct {
		stated, repeated string
		refused          string // "" where it passes
	}{
		{storeA + "/refunds/", storeA + "/refunds/", ""},
		{storeA + "/refunds/", storeA + "/other/", "the link in terms.conditions.refund_policy_url is not the one in the offer. Leave that condition out"},
		{storeA + ":8471/refunds/", storeA + ":8471/refunds/", "text kept only on this device"},
	} {
		t.Run(tc.repeated, func(t *testing.T) {
			newV1Side(t)
			newTestShop(t)
			with := func(link string) string {
				return strings.Replace(shopTerms, `"conditions": {`, `"conditions": {"refund_policy_url": "`+link+`", `, 1)
			}
			_, id := shopDealAt(t, storeA, with(tc.stated), true)
			pay := strings.Replace(shopPay, shopTerms, with(tc.repeated), 1)
			require.Contains(t, pay, tc.repeated)
			out, err := invoke(t, "", "--profile", "deal", "deal", "check", "--deal", id, "--input", writeJSON(t, pay))
			if tc.refused == "" {
				require.NoError(t, err, out)
				assert.Contains(t, out, `"verdict":"pass"`)
				return
			}
			require.ErrorContains(t, err, tc.refused)
		})
	}
}

// The copy for the shop reads past the same address at a test shop, the copy
// for an auditor once the person was told; an address with a port is no
// exception.
func TestATestShopsRefundPageInTheCopies(t *testing.T) {
	for link, written := range map[string]bool{
		storeA + "/refunds/":                          true,
		storeA + ":8471/refunds/":                     false,
		"http://store-b.localhost/store-a.localhost/": false,
	} {
		t.Run(link, func(t *testing.T) {
			newV1Side(t)
			newTestShop(t)
			_, id := shopDealAt(t, storeA, strings.Replace(shopTerms, `"conditions": {`, `"conditions": {"refund_policy_url": "`+link+`", `, 1), true)
			require.Equal(t, "pass", dealRun(t, "check", "--deal", id, "--input", writeJSON(t, shopPay))["verdict"])
			_, err := invoke(t, "", shareArgs(id, "counterparty", filepath.Join(t.TempDir(), "shop.json"))...)
			if written {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, "would carry a private value")
			}
			if written {
				auditCopyOnceTold(t, id, link)
				return
			}
			_, err = invoke(t, "", append(shareArgs(id, "audit", filepath.Join(t.TempDir(), "audit.json")), "--shop-address-told", link)...)
			require.ErrorContains(t, err, "refusing to write the audit copy")
		})
	}
}

// Which own refund addresses the pay check and the copy for the shop read past
// (both ask ownOrigin): https on the shop's domain, and plain http only at a
// name reserved for this machine.
func TestOnlyAShopsOwnRefundOriginIsReadPast(t *testing.T) {
	for _, tc := range []struct {
		domain, link string
		past         bool
	}{
		{"kettle.example", "https://kettle.example/refunds", true},
		{"store-a.localhost", "http://store-a.localhost/refunds", true},
		{"kettle.example", "http://kettle.example/refunds", false},
		{"store.localhost.example.com", "http://store.localhost.example.com/refunds", false},
		{"notlocalhost", "http://notlocalhost/refunds", false},
		{"store-a.localhost", "http://store-b.localhost/refunds", false},
		{"store-a.localhost", "http://u@store-a.localhost/refunds", false},
		{"store-a.localhost", "http://store-a.localhost:8471/refunds", false},
	} {
		assert.Equal(t, tc.past, ownOrigin(tc.link, tc.domain) != "", "%s at %s", tc.link, tc.domain)
		terms := dealTerms{Conditions: map[string]string{refundPolicyCondition: tc.link}}
		events := []sealedEvent{{Event: dealEvent{Open: &dealOpen{Who: dealWho{Domain: tc.domain}, Terms: terms}}}}
		for action, past := range map[string]bool{"pay": tc.past, "share_contact": false} {
			payload := fmt.Sprintf(`{"body":{"action":%q,"terms":{"conditions":{"refund_policy_url":%q}}}}`, action, tc.link)
			_, cut, err := withoutOwnLinkOrigins([]byte(payload), events, dealEvent{})
			require.NoError(t, err)
			assert.Equal(t, past, cut, "%s at %s, %s", tc.link, tc.domain, action)
		}
	}
}

// auditCopyOnceTold is the audit copy of a deal whose offer names address: a
// pause that writes nothing, and once the person was told that very address,
// the copy with the address and every one of also in it, as they were signed.
func auditCopyOnceTold(t *testing.T, id, address string, also ...string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "audit.json")
	recorded := func() (n int) {
		withSession(t, func(s *dealSession) {
			require.NoError(t, s.db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM deal_disclosures WHERE deal_id=?`, id).Scan(&n))
		})
		return n
	}
	before := recorded()
	out, err := invoke(t, "", shareArgs(id, "audit", path)...)
	require.ErrorIs(t, err, cli.ErrPaused, out)
	var paused map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &paused))
	assert.Equal(t, false, paused["proceed"])
	assert.Equal(t, address, paused["shop_address"])
	assert.Contains(t, paused["next"], "stop there until they answer", "the person can object before the copy is made")
	assert.Equal(t, "This copy shows the reader the web address of the shop's refund page, "+address+". That tells them where you bought.", paused["say"])
	_, err = invoke(t, "", append(shareArgs(id, "audit", path), "--shop-address-told", address+"x")...)
	require.ErrorContains(t, err, "names another address than the one this copy shows")
	assert.NoFileExists(t, path)
	assert.Equal(t, before, recorded(), "nothing is put on record")

	written := dealRun(t, append(shareArgs(id, "audit", path)[3:], "--shop-address-told", address)...)
	assert.Equal(t, address, written["shop_address"])
	for _, whole := range append(also, address) {
		assert.Contains(t, string(mustRead(t, path)), whole)
	}
	assert.Equal(t, before+1, recorded())
	page := filepath.Join(t.TempDir(), "audit.html")
	dealRun(t, "report", "--copy", path, "--html", page)
	assert.NotEmpty(t, mustRead(t, page))
}

// The audit copy of a deal whose offer names the shop's own refund page, with
// the link repeated in the payment check and without it.
func TestTheAuditCopyWaitsUntilThePersonWasTold(t *testing.T) {
	for _, repeat := range []bool{false, true} {
		id, _ := paidRefundDeal(t, repeat)
		auditCopyOnceTold(t, id, shopRefundPage)
		// The report alone carries no offer: no pause, and nothing to tell.
		alone := []string{"report", "--deal", id, "--share", "audit", "--to", "the reader", "--out"}
		dealRun(t, append(alone, filepath.Join(t.TempDir(), "report.json"))...)
		assert.Contains(t, v1Err(t, append(alone, filepath.Join(t.TempDir(), "told.json"), "--shop-address-told", shopRefundPage)...),
			"shows its reader no address")
	}
}

// Every refund page the copy shows is told, also one on another site and one of
// a deal that holds no address of the shop's; an offer that names an ask is not
// in the copy, so there is nothing to tell.
func TestTheAuditCopyTellsEveryRefundPageItShows(t *testing.T) {
	const elsewhere = "https://policies.example.net/refunds"
	auditCopyOnceTold(t, refundURLDeal(t, elsewhere), elsewhere)

	h := agreedBoth(t, func(key string) string { return withRefundURL(offerTo(key), shopRefundPage) })
	h.buyer.act(t)
	auditCopyOnceTold(t, h.dealID, shopRefundPage)

	h = agreedBoth(t, func(key string) string {
		return strings.Replace(withRefundURL(offerTo(key), shopRefundPage), `"adjudicator": null,`, `"adjudicator": null, "ask": {"url": "https://ask.example.net/a", "digest": "`+strings.Repeat("a", 64)+`"},`, 1)
	})
	h.buyer.act(t)
	path := filepath.Join(t.TempDir(), "audit.json")
	dealRun(t, shareArgs(h.dealID, "audit", path)[3:]...)
	assert.Zero(t, addressShown(string(mustRead(t, path))))
}

// What else an address or an offer holds refuses the audit copy, told or not.
func TestTheAuditCopyIsStillRefused(t *testing.T) {
	for name, address := range map[string]string{
		"another host":         "https://kettle.example.evil.test/refunds",
		"another port":         "https://kettle.example:8443/refunds",
		"a user":               "https://someone@kettle.example/refunds",
		"an email":             "https://kettle.example/refunds?for=ann@mail.example",
		"an encoded email":     "https://kettle.example/refunds?for=ann%40mail.example",
		"encoded twice":        "https://kettle.example/refunds?for=ann%2540mail.example",
		"the domain once more": "https://kettle.example/go?to=kettle.example",
		"their phone number":   "https://kettle.example/refunds?call=+14155550134",
	} {
		t.Run(name, func(t *testing.T) {
			id := refundURLDeal(t, address)
			path := filepath.Join(t.TempDir(), "audit.json")
			for _, told := range [][]string{nil, {"--shop-address-told", address}} {
				_, err := invoke(t, "", append(shareArgs(id, "audit", path), told...)...)
				require.ErrorContains(t, err, "refusing to write the audit copy")
				assert.NoFileExists(t, path)
			}
		})
	}
	// A name of theirs, or a word of it, that the address repeats.
	for _, name := range []string{"Kettle", "Ann Kettle"} {
		id := refundURLDeal(t, shopRefundPage)
		tell(t, id, "name", name)
		dealRun(t, "tick", "--now")
		_, err := invoke(t, "", append(shareArgs(id, "audit", filepath.Join(t.TempDir(), "a.json")), "--shop-address-told", shopRefundPage)...)
		require.ErrorContains(t, err, "refusing to write the audit copy", name)
	}
	// No opening, so the gate holds no address of anybody's.
	const encoded = "https://kettle.example/refunds?for=ann%40mail.example"
	h := agreedBoth(t, func(key string) string { return withRefundURL(offerTo(key), encoded) })
	h.buyer.act(t)
	_, err := invoke(t, "", append(shareArgs(h.dealID, "audit", filepath.Join(t.TempDir(), "a.json")), "--shop-address-told", encoded)...)
	require.ErrorContains(t, err, "refusing to write the audit copy")
	id := refundURLDeal(t, shopRefundPage)
	for _, share := range []string{"counterparty", "adjudicator", "keep"} {
		assert.Contains(t, v1Err(t, append(shareArgs(id, share, filepath.Join(t.TempDir(), "copy.json"))[3:], "--shop-address-told", shopRefundPage)...),
			"goes with --share audit", share)
	}
}

// What the address and the refund sentences may not hold, read uncut: every
// value of the person's the gate knows, in every form it reads.
func TestWhatAnAuditCopysRefundPartMayNotHold(t *testing.T) {
	disclosed := func(class, value string) sealedEvent {
		return sealedEvent{Event: dealEvent{Disclosure: &dealDisclosure{Fields: []dealDisclosureField{{Class: class, Value: value}}}}}
	}
	said := func(text string) sealedEvent {
		return sealedEvent{Event: dealEvent{Message: &dealMessage{From: "user", Text: text}}}
	}
	forwarded := sealedEvent{Event: dealEvent{Evidence: &dealEvidence{Email: &merchantEmail{Raw: []byte(emailOfParts("mixed", emailPart("text/plain", "See below."),
		emailPart("message/rfc822", "From: Shop Example <orders@shop.example>\r\nTo: Quillon Marbury <qm@mail.example>\r\nContent-Type: text/plain\r\n\r\nThanks.")))}}}}
	limit := int64(5000)
	limited := sealedEvent{Event: dealEvent{Kind: "open", Open: &dealOpen{Intent: dealIntent{MaxTotalMinor: &limit, Asked: dealTerms{Currency: "USD"}}}}}
	const page = "https://kettle.example/refunds"
	for name, c := range map[string]struct {
		held           sealedEvent
		address, terms string
		holds          bool
	}{
		"a short name":                   {disclosed("name", "Bo"), "https://bo.example/refunds", "", true},
		"a short word of a name":         {disclosed("name", "Bo Lee"), "https://bo.example/refunds", "", true},
		"a word of a name":               {disclosed("name", "Ann Quarry"), "https://quarry.example/refunds", "", true},
		"a whole name, a common word":    {disclosed("name", "Co"), "https://co.example/refunds", "", true},
		"a common word of a name":        {disclosed("name", "Lee and Co"), "https://co.example/refunds", "", false},
		"another name":                   {disclosed("name", "Bobby"), "https://bo.example/refunds", "", false},
		"a name that is a word":          {disclosed("name", "Will Lee"), page, "We will refund you in 30 days.", false},
		"a street":                       {disclosed("home_address", "12 Larkspur Lane"), "https://larkspur.example/refunds", "", true},
		"a street in the sentences":      {disclosed("home_address", "12 Larkspur Lane"), page, "Send it to Larkspur.", true},
		"a name in the shop's address":   {disclosed("name", "Ann Quarry"), page, "Write to quarry@kettle.example.", true},
		"a code in the shop's address":   {disclosed("verification_code", "739142"), page, "Write to 739142@kettle.example.", true},
		"a code they said":               {said("the door code is 739142"), page, "Write to 739142@kettle.example.", true},
		"their number, spaced otherwise": {disclosed("phone", "+1 212 555 0199"), page, "Call 212-555-0199.", true},
		"their email, encoded":           {disclosed("email", "ann@mail.example"), page + "?for=ann%2540mail.example", "", true},
		"their name, encoded":            {disclosed("name", "Quarry"), page + "?for=%51uarry", "", true},
		"a code of the shop's":           {said("buy the lamp"), page, "Refund code: 212-555-0199.", true},
		"a forwarded customer's name":    {forwarded, page, "Quillon Marbury takes returns in 30 days.", true},
		"a forwarded customer's email":   {forwarded, page, "Write to qm@mail.example.", true},
		"their limit":                    {limited, page, "Write to returns+50.00@kettle.example.", true},
		"another amount":                 {limited, page, "Returns cost $12.00.", false},
		"the shop's own values":          {said("buy the lamp from Kettle Shop"), page, "Kettle Shop: returns@kettle.example or 212 555 0199.", false},
	} {
		assert.Equal(t, c.holds, auditHoldsOwn([]sealedEvent{c.held}, c.address, c.terms), name)
	}
	for in, plain := range map[string]string{
		"ann%2525252540mail":                "ann@mail",
		"ann%25%34%30mail":                  "ann@mail",
		"discount=100%25&for=ann%252540m.x": "discount=100%&for=ann@m.x",
		"100%":                              "100%",
	} {
		assert.Equal(t, plain, unescapedWhole(in))
	}
}

// A payment check may name the refund link of a counter-offer the holder
// accepted (actionstate#4369), and no other.
func TestAPayCheckNamesTheAcceptedCounterOffersRefundPage(t *testing.T) {
	const first = "https://kettle.example/old-refunds"
	events := []sealedEvent{{Event: dealEvent{Kind: "open", Open: &dealOpen{Who: dealWho{Domain: "kettle.example"},
		Terms: dealTerms{Conditions: map[string]string{refundPolicyCondition: first}}, counterLink: shopRefundPage}}}}
	for link, past := range map[string]bool{shopRefundPage: true, first: true, "https://kettle.example/other": false} {
		_, cut, err := withoutOwnLinkOrigins([]byte(fmt.Sprintf(`{"body":{"action":"pay","terms":{"conditions":{"refund_policy_url":%q}}}}`, link)), events, dealEvent{})
		require.NoError(t, err)
		assert.Equal(t, past, cut, link)
	}
}

// The same end to end: the offer named no refund page, the shop's
// counter-offer does, and the buyer agreed to that one.
func TestAPayCheckAfterACounterOfferNamesItsRefundPage(t *testing.T) {
	for name, tc := range map[string]struct {
		accept bool
		link   string
		passes bool
	}{
		"the accepted one's":  {true, shopRefundPage, true},
		"another page":        {true, "https://kettle.example/other", false},
		"one nobody accepted": {false, shopRefundPage, false},
	} {
		t.Run(name, func(t *testing.T) {
			usePluginVerify(t)
			seller, buyer := newV1Side(t), newV1Side(t)
			buyer.act(t)
			first, second := filepath.Join(t.TempDir(), "first.json"), filepath.Join(t.TempDir(), "counter.json")
			offered := dealRun(t, "offer", "--input", writeJSON(t, paymentOffer(seller.party.signer)), "--out", first)
			seller.act(t)
			dealRun(t, "receive", first)
			counter := withRefundURL(strings.Replace(paymentOffer(buyer.party.signer), `"role": "buyer"`, `"role": "seller"`, 1), shopRefundPage)
			countered := dealRun(t, "offer", "--input", writeJSON(t, counter), "--counter-to", offered["offer"].(string), "--out", second)
			buyer.act(t)
			dealRun(t, "receive", second)
			id := offered["deal_id"].(string)
			if tc.accept {
				agreed := dealRun(t, "agree", countered["offer"].(string), "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(t.TempDir(), "agreement.json"))
				id = agreed["deal_id"].(string)
			}
			dealRun(t, "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
			out, err := invoke(t, "", "--profile", "deal", "deal", "check", "--deal", id, "--input", writeJSON(t,
				`{"action":"pay","amount_minor":4500,"authorized_max_minor":4500,"terms":{"item":"lamp","price_minor":4500,"currency":"USD","conditions":{"refund_policy_url":"`+tc.link+`"}},"payment_ref":"`+v1LnHash+`"}`))
			if tc.passes {
				require.True(t, err == nil || errors.Is(err, cli.ErrPaused), "%v %s", err, out)
				assert.Contains(t, out, `"check_id"`)
				dealRun(t, "tick", "--now")
				auditCopyOnceTold(t, id, shopRefundPage)
				return
			}
			require.ErrorContains(t, err, "the link in terms.conditions.refund_policy_url is not the one in the offer", out)
		})
	}
}
