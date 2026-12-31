// SPDX-License-Identifier: Apache-2.0

// What is wrong on one deal stops that deal, and another only where the other
// needs it (actionstate#4319).

package deal

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A changed sealed record holds another deal's payment, naming the deal and
// record and how to go on; with the record restored, that deal pays.
func TestARestoredRecordLetsTheOtherDealPay(t *testing.T) {
	h, _ := checkedStore(t)
	other := secondDeal(t, h, 4000)
	var record string
	require.NoError(t, openWritableDB(t).QueryRow(`SELECT capsule_id FROM capsule_store_artifacts`+sealedLimit).Scan(&record))
	const swap = `UPDATE capsule_store_artifacts SET content_bytes=CAST(replace(CAST(content_bytes AS TEXT),?,?) AS BLOB) WHERE name LIKE 'payload%' AND instr(CAST(content_bytes AS TEXT),?)>0`
	execStore(t, swap, `"max_total_minor":5000`, `"max_total_minor":9000`, `"max_total_minor":5000`)
	msg := dealErr(t, "check", "--deal", other, "--input", writeJSON(t, cardPay))
	assert.Contains(t, msg, "record "+record+" in another deal ("+h.dealID+")")
	assert.Contains(t, msg, "To go on, restore the deal folder from your latest backup in which this record is unchanged. "+
		"Payments made after that backup are not in it, so check your bank statement before you pay again. "+
		"Payments start again once the record matches what was sealed.")

	execStore(t, swap, `"max_total_minor":9000`, `"max_total_minor":5000`, `"max_total_minor":9000`)
	check := dealRun(t, "check", "--deal", other, "--input", writeJSON(t, cardPay))["check_id"].(string)
	dealRun(t, "settle", "--deal", other, "--check", check, "--sent", "--payment-ref-type", "x-deal-v1.merchant_order", "--payment-ref-origin", "https://kettle.example")
}

// A send row whose amount is no number is its own deal's fault: another deal
// still pays, and counts what the sealed record says.
func TestAnUnreadableSendRowStopsNoOtherDeal(t *testing.T) {
	h, second, checker, _ := sentOnce(t)
	execStore(t, `UPDATE deal_v1_sends SET amount_minor='unreadable' WHERE deal_id=?`, h.dealID)
	dealRunText(t, "list")
	dealRun(t, "check", "--deal", second, "--input", writeJSON(t, cardPay))
	paid := paymentsGiven(t, checker)
	require.Len(t, paid, 1)
	assert.Contains(t, mustJSONString(t, paid[0]), `"amount_minor":3000`)
	msg := dealErr(t, "check", "--deal", h.dealID, "--input", writeJSON(t, cardPay))
	assert.Contains(t, msg, "in deal "+h.dealID)
	assert.NotContains(t, msg, "converting")
}

// A broken copy of the first offer, which the agreed counteroffer answers, is
// said as that record of that deal, and stops nothing else.
func TestABrokenCopyOfACounteredOfferIsSaidAsItsDeals(t *testing.T) {
	seller, buyer := newV1Side(t), newV1Side(t)
	buyer.act(t)
	first := filepath.Join(t.TempDir(), "first.json")
	cheap := func(key string) string {
		return strings.Replace(offerTo(key), `"amount_minor": 6000`, `"amount_minor": 3000`, 1)
	}
	offered := dealRun(t, "offer", "--input", writeJSON(t, cheap(seller.party.signer)), "--out", first)
	original := offered["offer"].(string)
	seller.act(t)
	dealRun(t, "receive", first)
	second := filepath.Join(t.TempDir(), "counter.json")
	counter := strings.Replace(cheap(buyer.party.signer), `"role": "buyer"`, `"role": "seller"`, 1)
	countered := dealRun(t, "offer", "--input", writeJSON(t, counter), "--counter-to", original, "--out", second)
	buyer.act(t)
	dealID := dealRun(t, "receive", second)["deal_id"].(string)
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	dealID = dealRun(t, "agree", countered["offer"].(string), "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(t.TempDir(), "a.json"))["deal_id"].(string)
	execStore(t, `UPDATE deal_sent SET payload=CAST('{' AS BLOB) WHERE record_digest=?`, original)

	dealRunText(t, "list")
	msg := dealErr(t, "check", "--deal", dealID, "--input", writeJSON(t, cardPay))
	assert.Contains(t, msg, original)
	assert.Contains(t, msg, "in deal "+dealID)
}

// Restoring is advised only for the record that was changed: a refusal naming
// another one, while a changed record holds payments, does not promise that
// restoring it lets them go on.
func TestOnlyTheChangedRecordIsSaidToBeRestored(t *testing.T) {
	h, _ := checkedStore(t)
	other := secondDeal(t, h, 4000)
	execStore(t, `UPDATE capsule_store_artifacts SET content_bytes=CAST(replace(CAST(content_bytes AS TEXT),'"max_total_minor":5000','"max_total_minor":9000') AS BLOB)`+sealedLimit)
	execStore(t, `UPDATE deal_v1_events SET local=json_set(local,'$.prev','x') WHERE deal_id=? AND n=(SELECT MAX(n) FROM deal_v1_events WHERE deal_id=?)`, other, other)
	msg := dealErr(t, "check", "--deal", other, "--input", writeJSON(t, cardPay))
	assert.Contains(t, msg, "in deal "+other)
	assert.NotContains(t, msg, "restore the deal folder")
}

// A step number that is no number does not break another deal's read: where a
// running total needs that payment, the refusal names it, and where nothing is
// totalled the other deal pays.
func TestAnUnreadableStepNumberIsSaidAsItsDeals(t *testing.T) {
	h, second, _, _ := sentOnce(t)
	execStore(t, `UPDATE deal_v1_events SET n='unreadable' WHERE deal_id=? AND kind='act'`, h.dealID)
	msg := dealErr(t, "check", "--deal", second, "--input", writeJSON(t, cardPay))
	assert.Contains(t, msg, "in deal "+h.dealID)
	assert.Contains(t, msg, "your running total includes that deal")
	unpinChecker(t)
	dealRun(t, "check", "--deal", second, "--input", writeJSON(t, cardPay))
}
