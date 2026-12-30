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
	usePluginVerify(t)
	id := noLayerAgreedWith(t, func(o string) string { return withRefundURL(o, shopRefundPage) })
	conditions := ""
	if repeat {
		conditions = fmt.Sprintf(`,"conditions":{"refund_policy_url":%q}`, shopRefundPage)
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
	type shown struct {
		refused bool
		count   int
	}
	read := func(repeat bool) map[string]shown {
		id, _ := paidRefundDeal(t, repeat)
		dir := t.TempDir()
		got := map[string]shown{}
		record := func(name string, args []string, files ...string) {
			out, err := invoke(t, "", args...)
			s := shown{refused: err != nil, count: addressShown(out)}
			for _, f := range files {
				if raw, readErr := os.ReadFile(f); readErr == nil {
					s.count += addressShown(string(raw))
				}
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
	assert.False(t, with["counterparty"].refused)
	assert.False(t, with["history"].refused)
}

// Only the shop's own https origin, in that one member of a payment check, is
// read past.
func TestOnlyThatMemberOfAPayCheckIsReadPast(t *testing.T) {
	record := func(action, member, link string) []byte {
		return []byte(fmt.Sprintf(`{"body":{"action":%q,"terms":{"conditions":{%q:%q}}}}`, action, member, link))
	}
	cut, err := withoutOwnRefundOrigin(record("pay", refundPolicyCondition, "https://Kettle.example:443/refunds?from=kettle.example"), "kettle.example")
	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(strings.ToLower(string(cut)), "kettle.example"), "the rest of the link is read: %s", cut)
	for name, payload := range map[string][]byte{
		"prefix":        record("pay", refundPolicyCondition, "https://kettle.example.evil.test/refunds"),
		"userinfo":      record("pay", refundPolicyCondition, "https://someone@kettle.example/refunds"),
		"port":          record("pay", refundPolicyCondition, "https://kettle.example:8443/refunds"),
		"not https":     record("pay", refundPolicyCondition, "http://kettle.example/refunds"),
		"other member":  record("pay", "pickup_note", shopRefundPage),
		"not a payment": record("cancel", refundPolicyCondition, shopRefundPage),
	} {
		got, err := withoutOwnRefundOrigin(payload, "kettle.example")
		require.NoError(t, err)
		assert.Equal(t, string(payload), string(got), name)
	}
	got, err := withoutOwnRefundOrigin(record("pay", refundPolicyCondition, shopRefundPage), "")
	require.NoError(t, err)
	assert.Contains(t, string(got), shopRefundPage, "no one domain, nothing read past")
}
