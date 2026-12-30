// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"path/filepath"
	"strings"
	"testing"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	saidFailedSend = "A payment on this deal is recorded as failed, but the money may still have gone out. Check your bank or card before you pay again."
	saidReceiving  = "I could not record this result. Check whether the money arrived before you record it again."
)

// A payment recorded as failed is not said to be recorded as sent.
func TestAFailedPaymentIsNotSaidRecordedAsSent(t *testing.T) {
	h, _, _, check := sentOnce(t)
	dealRun(t, append([]string{"settle", "--deal", h.dealID, "--check", check, "--status", "failed", "--payment-ref", "A-1001", "--out", filepath.Join(t.TempDir(), "leg.json")}, kettleRef...)...)
	execStore(t, `UPDATE deal_v1_events SET local=json_remove(local,'$.nonces.sent') WHERE deal_id=? AND kind='act'`, h.dealID)
	msg := dealErr(t, "check", "--deal", h.dealID, "--input", writeJSON(t, cardPay))
	assert.Contains(t, msg, saidFailedSend)
	assert.NotContains(t, msg, "recorded as sent")
}

// A seller recording money received is asked whether it arrived, and never
// told not to pay again, whatever the deal's own payments say.
func TestASellerRecordingMoneyReceivedIsAskedWhetherItArrived(t *testing.T) {
	for name, sent := range map[string]bool{"nothing sent": false, "a refund in flight": true} {
		t.Run(name, func(t *testing.T) {
			seller := newV1Side(t)
			newV1Side(t) // the buyer, who sends the offer
			file := filepath.Join(t.TempDir(), "offer.json")
			dealID := dealRun(t, "offer", "--input", writeJSON(t, offerTo(seller.party.signer)), "--out", file)["deal_id"].(string)
			seller.act(t)
			dealRun(t, "receive", file)
			dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"at least 50","party_role":"seller","min_total_minor":5000}`), "--opening", writeJSON(t, v1Opening))
			if sent {
				execStore(t, `INSERT INTO deal_v1_sends (deal_id, check_digest, event_n, amount_minor, currency, ref_type, ref_value, ref_json) VALUES (?, 'refund', 1, 100, 'USD', 'ln.payment_hash', 'x', '{}')`, dealID)
			}
			var record string
			require.NoError(t, openWritableDB(t).QueryRow(`SELECT capsule_id FROM capsule_store_artifacts
				WHERE name='payload-1' AND instr(CAST(content_bytes AS TEXT),'"record_type":"intent"')>0`).Scan(&record))
			removeRecord(t, record, evidencebook.Deleted)
			msg := v1Err(t, "settle", "--deal", dealID, "--row", "paid_as_agreed", "--status", "settled", "--received", "4500", "--receive-fee", "0",
				"--payment-ref-type", "ln.payment_hash", "--payment-ref", strings.Repeat("ab", 32), "--out", filepath.Join(t.TempDir(), "got.json"))
			assert.Contains(t, msg, saidReceiving)
			assert.NotContains(t, msg, "pay again")
		})
	}
}

// Every form of the refusal ends the same way for a seller receiving.
func TestAReceivingSellerIsNeverToldNotToPayAgain(t *testing.T) {
	for _, e := range []dealapi.AlteredError{{Recording: true}, {Recorded: true}, {Failed: true}, {Unsent: true}} {
		for _, form := range []dealapi.AlteredError{{}, {Missing: true}, {Elsewhere: true}} {
			e.Missing, e.Elsewhere, e.Receiving = form.Missing, form.Elsewhere, true
			assert.Contains(t, e.Error(), saidReceiving)
			assert.NotContains(t, e.Error(), "pay again")
		}
	}
}

// With no readable record of the payment sent, one the store counts is said
// to be one that may have been made, never recorded.
func TestAPaymentOnlyTheStoreCountsIsNotSaidRecorded(t *testing.T) {
	h, check := checkedStore(t)
	execStore(t, `INSERT INTO deal_v1_sends (deal_id, check_digest, event_n, amount_minor, currency, ref_type, ref_value, ref_json, leg_digest) VALUES (?, ?, 99, 100, 'USD', 'ln.payment_hash', 'x', '{}', 'leg')`, h.dealID, check)
	withSession(t, func(s *dealSession) {
		s.v1 = true
		var fact dealapi.AlteredError
		assert.NoError(t, s.sayOutcome(t.Context(), h.dealID, &fact))
		assert.True(t, fact.Recording)
		assert.False(t, fact.Recorded || fact.Failed || fact.Unsent)
	})
}
