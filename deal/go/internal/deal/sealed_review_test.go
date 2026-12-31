// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var kettleRef = []string{"--payment-ref-type", "x-deal-v1.merchant_order", "--payment-ref-origin", "https://kettle.example"}

// sentOnce is paidOnce with the first deal's check, for a second run of it.
func sentOnce(t *testing.T) (h *handshakeV1, second, checker, check string) {
	t.Helper()
	h = agreedBoth(t, lampAt(3000))
	h.buyer.act(t)
	checker = pinStubChecker(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	check = dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, cardPay))["check_id"].(string)
	dealRun(t, append([]string{"settle", "--deal", h.dealID, "--check", check, "--sent"}, kettleRef...)...)
	second = secondDeal(t, h, 6000)
	return h, second, checker, check
}

func dealErr(t *testing.T, args ...string) string {
	t.Helper()
	out, err := invoke(t, "", append([]string{"--profile", "deal", "deal"}, args...)...)
	require.Error(t, err, "%v: %s", args, out)
	return cli.SafeError(err)
}

// An earlier payment whose stored step was emptied stays in the totals' way.
func TestAnEmptiedEarlierPaymentStops(t *testing.T) {
	for name, edit := range map[string]func(t *testing.T, id string){
		"its payment": func(t *testing.T, id string) {
			execStore(t, `UPDATE deal_v1_events SET local='null' WHERE deal_id=? AND kind='act'`, id)
		},
		"every step": func(t *testing.T, id string) {
			execStore(t, `UPDATE deal_v1_events SET local='null', kind=CASE kind WHEN 'open' THEN 'x' ELSE kind END WHERE deal_id=?`, id)
		},
	} {
		t.Run(name, func(t *testing.T) {
			h, second, _, _ := sentOnce(t)
			edit(t, h.dealID)
			msg := dealErr(t, "check", "--deal", second, "--input", writeJSON(t, cardPay))
			assert.Contains(t, msg, totalStop)
			assert.Contains(t, msg, "in deal "+h.dealID)
		})
	}
}

// A payment made to look failed, settled or still in flight, is counted, and
// never said to have failed.
func TestASettledPaymentIsNotReadAsFailed(t *testing.T) {
	for name, settled := range map[string]bool{"settled": true, "in flight": false} {
		t.Run(name, func(t *testing.T) {
			h, second, checker, check := sentOnce(t)
			if settled {
				dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--payment-ref-type", "x-deal-v1.merchant_order",
					"--payment-ref", "A-1", "--payment-ref-origin", "https://kettle.example", "--out", filepath.Join(t.TempDir(), "s.json"))
			}
			execStore(t, `UPDATE deal_v1_events SET local=json_remove(local,'$.act.amount_minor','$.act.direction') WHERE deal_id=? AND kind='act'`, h.dealID)
			out := dealRun(t, "check", "--deal", second, "--input", writeJSON(t, cardPay))
			raw, err := json.Marshal(out)
			require.NoError(t, err)
			assert.NotContains(t, string(raw), "failed")
			paid := paymentsGiven(t, checker)
			require.Len(t, paid, 1)
			assert.Contains(t, mustJSONString(t, paid[0]), `"amount_minor":3000`)
			dealErr(t, "check", "--deal", h.dealID, "--input", writeJSON(t, cardPay))
		})
	}
}

// Run again after --sent, a payment whose step lost its opening may already
// have left, and is never said not to have been made. With no send counted as
// in flight, the record of the payment sent is what is said.
func TestASentPaymentIsNeverSaidNotMade(t *testing.T) {
	for said, edit := range map[string]func(t *testing.T, h *handshakeV1){
		"The payment may already have been made": func(t *testing.T, h *handshakeV1) {
			execStore(t, `UPDATE deal_v1_events SET local=json_remove(local,'$.nonces.sent') WHERE deal_id=? AND kind='act'`, h.dealID)
		},
		"A payment of this deal is recorded as sent. Don't pay again.": func(t *testing.T, h *handshakeV1) {
			execStore(t, `UPDATE deal_v1_events SET local=json_remove(local,'$.nonces.sent') WHERE deal_id=? AND kind='act'`, h.dealID)
			execStore(t, `DELETE FROM deal_v1_sends WHERE deal_id=?`, h.dealID)
		},
	} {
		t.Run(said, func(t *testing.T) {
			h, _, _, check := sentOnce(t)
			edit(t, h)
			msg := dealErr(t, append([]string{"settle", "--deal", h.dealID, "--check", check, "--sent"}, kettleRef...)...)
			assert.Contains(t, msg, said)
			assert.NotContains(t, msg, "was not made")
		})
	}
}

// Once the payment's result is recorded none is in flight: the payment is said
// to be recorded, and neither that it may have been made nor that it was not.
func TestARecordedPaymentIsSaidRecorded(t *testing.T) {
	h, _, _, check := sentOnce(t)
	dealRun(t, append([]string{"settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--payment-ref", "A-1001", "--out", filepath.Join(t.TempDir(), "leg.json")}, kettleRef...)...)
	execStore(t, `UPDATE deal_v1_events SET local=json_remove(local,'$.nonces.sent') WHERE deal_id=? AND kind='act'`, h.dealID)
	msg := dealErr(t, "check", "--deal", h.dealID, "--input", writeJSON(t, cardPay))
	assert.Contains(t, msg, "A payment of this deal is recorded as sent. Don't pay again. Check your bank or card first.")
	assert.NotContains(t, msg, "may already have been made")
	assert.NotContains(t, msg, "was not made")
}

// The same where it is another deal's payment that cannot be shown.
func TestASentPaymentIsNotUnsaidByAnotherDeal(t *testing.T) {
	h, second, _, _ := sentOnce(t)
	check := dealRun(t, "check", "--deal", second, "--input", writeJSON(t, cardPay))["check_id"].(string)
	send := append([]string{"settle", "--deal", second, "--check", check, "--sent"}, kettleRef...)
	dealRun(t, send...)
	execStore(t, `DELETE FROM deal_v1_events WHERE deal_id=? AND kind='act'`, h.dealID)
	out, err := invoke(t, "", append([]string{"--profile", "deal", "deal"}, send...)...)
	if err != nil {
		out = cli.SafeError(err)
	}
	assert.NotContains(t, out, "was not made")
}

// A seller taken out of the list of sellers along with its folder is still
// known by its kept key.
func TestASellerTakenOutOfTheListStopsAPayment(t *testing.T) {
	deal, root, kestrelDir := twoSellers(t)
	path := filepath.Join(root, sellersMadeFile)
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	made := map[string]string{}
	require.NoError(t, json.Unmarshal(raw, &made))
	delete(made, filepath.Base(kestrelDir))
	require.Len(t, made, 1)
	raw, err = json.Marshal(made)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, raw, 0o600))
	require.NoError(t, os.RemoveAll(kestrelDir))
	assert.Contains(t, payAgain(t, deal), "The list of your sellers (")
}
