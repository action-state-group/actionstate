package deal

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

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
	assert.True(t, with["audit"].refused, "the audit copy stays refused")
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

// The copy for the shop reads past the same address at a test shop; the copy
// for an auditor does not, and an address with a port is no exception.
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
			_, err = invoke(t, "", shareArgs(id, "audit", filepath.Join(t.TempDir(), "audit.json"))...)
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
