// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// withRefundURL adds a refund policy address to an offer; v1Opening's
// counterparty is at kettle.example.
func withRefundURL(offer, url string) string {
	return strings.Replace(offer, `"terms": {`, `"terms": {"conditions": {"refund_policy_url": "`+url+`"},`, 1)
}

// refundURLDeal is a shop order under the protocol's order id: one whose shop
// keeps no records, or (two sides) one both signed.
func refundURLDeal(t *testing.T, url string) string {
	t.Helper()
	h := placeDealOffering(t, func(key string) string { return withRefundURL(offerTo(key), url) })
	return h.dealID
}

// orderDeal is a signed order paid under the protocol's order id, its terms
// naming the refund page url.
func orderDeal(t *testing.T, refType, url string) string {
	t.Helper()
	usePluginVerify(t)
	h := agreedBoth(t, func(key string) string { return withRefundURL(paymentOffer(key), url) })
	raw, err := os.ReadFile(h.offerFile)
	require.NoError(t, err)
	sent, err := xdealv1.VerifySent(raw, nil)
	require.NoError(t, err)
	clockAt(t, time.Date(2026, 11, 1, 10, 20, 0, 0, time.UTC))
	h.buyer.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	withSession(t, func(s *dealSession) {
		settleLeg(t, s, h.dealID, &xdealv1.SettleBody{Leg: xdealv1.LegPayer,
			Statements: []xdealv1.StatementItem{{Row: "paid_as_agreed", Value: xdealv1.ValueMet}}, Check: refOf(strings.Repeat("1", 64))},
			map[string]any{"version": "0", "leg": "payer_observed", "sealer_role": "payer", "terms_ref": sent.CapsuleID,
				"amount":      map[string]any{"value": "6000", "assetCode": "USD", "assetScale": 2},
				"payment_ref": map[string]any{"type": refType, "value": "order-0001"}, "status": "settled", "observed_at": "2026-11-01T10:15:00Z"})
	})
	clockAt(t, time.Date(2026, 11, 4, 10, 20, 0, 0, time.UTC))
	require.Equal(t, "ticked", dealRun(t, "tick", "--now")["state"])
	return h.dealID
}

// The counterparty's copy of an order whose agreed terms name the shop's own
// refund page is written and drawn, for a UCP and an ACP order and for one with a
// shop that keeps no records (actionstate#3731).
func TestTheShopsOwnRefundAddressDoesNotRefuseItsCopy(t *testing.T) {
	const own = "https://Kettle.example/refunds"
	const ownPort = "https://kettle.example:443/refunds"
	for name, deal := range map[string]func(t *testing.T) string{
		"ucp order":    func(t *testing.T) string { return orderDeal(t, "ucp.order_id", own) },
		"acp order":    func(t *testing.T) string { return orderDeal(t, "acp.order_id", own) },
		"default port": func(t *testing.T) string { return refundURLDeal(t, ownPort) },
		"shop keeps no records": func(t *testing.T) string {
			usePluginVerify(t)
			id := noLayerAgreedWith(t, func(o string) string { return withRefundURL(o, own) })
			require.Equal(t, "ticked", dealRun(t, "tick", "--now")["state"])
			return id
		},
	} {
		t.Run(name, func(t *testing.T) {
			id := deal(t)
			dir := t.TempDir()
			copyPath, page := filepath.Join(dir, "copy.json"), filepath.Join(dir, "copy.html")
			dealRun(t, "report", "--deal", id, "--share", "counterparty", "--to", "the shop", "--bundle", copyPath)
			assert.Contains(t, string(mustRead(t, copyPath)), "/refunds", "the file holds the offer whole")
			dealRun(t, "report", "--copy", copyPath, "--html", page)
			assert.NotEmpty(t, mustRead(t, page))

			_, err := invoke(t, "", shareArgs(id, "audit", filepath.Join(dir, "audit.json"))...)
			assert.ErrorIs(t, err, cli.ErrPaused, "the person has not been told")
		})
	}
}

// A host that only holds the counterparty's domain is not theirs, and their
// domain in the path, or in another member, is still read.
func TestOnlyTheShopsOwnOriginIsReadPast(t *testing.T) {
	for name, url := range map[string]string{
		"prefix":            "https://kettle.example.evil.test/refunds",
		"suffix":            "https://not-kettle.example/refunds",
		"userinfo":          "https://kettle.example@evil.test/refunds",
		"userinfo own host": "https://someone@kettle.example/refunds",
		"port":              "https://kettle.example:8443/refunds",
		"not https":         "http://kettle.example/refunds",
		"in the path":       "https://kettle.example/go?to=kettle.example",
	} {
		t.Run(name, func(t *testing.T) {
			id := refundURLDeal(t, url)
			out, err := invoke(t, "", shareArgs(id, "counterparty", filepath.Join(t.TempDir(), "copy.json"))...)
			assert.True(t, err != nil && isPrivateValueRefusal(err), "%v %v", err, out)
		})
	}
	// With two counterparty domains in the deal, neither's address is read
	// past, the first one's or the last one's.
	for name, url := range map[string]string{
		"two counterparties, the first's": "https://kettle.example/refunds",
		"two counterparties, the last's":  "https://other.example/refunds",
	} {
		t.Run(name, func(t *testing.T) {
			h := placeDealOffering(t, func(key string) string { return withRefundURL(offerTo(key), url) })
			dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"or buy it from the other shop","who":{"name":"Other Shop","domain":"other.example"}}`))
			require.Equal(t, "ticked", dealRun(t, "tick", "--now")["state"])
			out, err := invoke(t, "", shareArgs(h.dealID, "counterparty", filepath.Join(t.TempDir(), "copy.json"))...)
			assert.True(t, err != nil && isPrivateValueRefusal(err), "%v %v", err, out)
		})
	}
	t.Run("another member", func(t *testing.T) {
		h := placeDealOffering(t, func(key string) string {
			return strings.Replace(offerTo(key), `"terms": {`, `"terms": {"conditions": {"pickup_note": "https://kettle.example/refunds"},`, 1)
		})
		out, err := invoke(t, "", shareArgs(h.dealID, "counterparty", filepath.Join(t.TempDir(), "copy.json"))...)
		assert.True(t, err != nil && isPrivateValueRefusal(err), "%v %v", err, out)
	})
}
