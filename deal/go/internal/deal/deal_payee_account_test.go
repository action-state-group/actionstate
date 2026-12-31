// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// anotherPurchase opens and agrees one more purchase in the current store,
// from the payee who describes.
func anotherPurchase(t *testing.T, who string) string {
	t.Helper()
	return anotherPurchaseAgreeing(t, who, "")
}

// anotherPurchaseAgreeing is anotherPurchase with account agreed in the offer
// ("" agrees none).
func anotherPurchaseAgreeing(t *testing.T, who, account string) string {
	t.Helper()
	conditions := ""
	if account != "" {
		conditions = `"bank_account": "` + account + `"`
	}
	return anotherPurchaseOn(t, who, conditions)
}

// anotherPurchaseOn is anotherPurchase with the offer's conditions.
func anotherPurchaseOn(t *testing.T, who, conditions string) string {
	t.Helper()
	offer := strings.Replace(v1OfferInput, `"owed_by": "buyer",`, `"owed_by": "buyer", "recomputed": true,`, 1)
	if conditions != "" {
		offer = strings.Replace(offer, `"currency": "USD"}`, `"currency": "USD", "conditions": {`+conditions+`}}`, 1)
		require.Contains(t, offer, conditions)
	}
	offered := dealRun(t, "offer", "--input", writeJSON(t, offer), "--out", filepath.Join(t.TempDir(), "o.json"))
	dealID := offered["deal_id"].(string)
	opening := `{"type": "purchase", "who": ` + who + `, "recourse": {"rail": "card", "refundable": true}}`
	intent := dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"buy the lamp"}`), "--opening", writeJSON(t, opening))
	dealRun(t, "agree", offered["offer"].(string), "--admit", sealAdmit(t, "GO"), "--intent", intent["intent"].(string), "--out", filepath.Join(t.TempDir(), "a.json"))
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent))
	return dealID
}

// accountCheck is a pay check of dealID that states account ("" states none).
func accountCheck(t *testing.T, dealID, account string) map[string]any {
	t.Helper()
	input := approvalShownPayInput()
	if account != "" {
		value, err := json.Marshal(account)
		require.NoError(t, err)
		input = strings.Replace(input, `"terms":{`, `"terms":{"conditions":{"bank_account":`+string(value)+`},`, 1)
	}
	return dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, input))
}

// payTo pays dealID's checked payment, up to the status given ("" sends only).
func payTo(t *testing.T, dealID string, check map[string]any, status string) {
	t.Helper()
	id := check["check_id"].(string)
	if check["proceed"] != true {
		res, err := answer(t, dealID, id, "yes, pay it", shownCard(t, check["card"].(string)))
		require.NoError(t, err)
		require.Equal(t, true, res["proceed"], "%v", res)
	}
	dealRun(t, "settle", "--deal", dealID, "--check", id, "--sent", "--payment-ref-type", "ln.payment_hash")
	if status != "" {
		args := []string{"settle", "--deal", dealID, "--check", id, "--status", status, "--out", filepath.Join(t.TempDir(), "leg.json")}
		if status == legSettled {
			args = append(args, "--payment-ref", strings.Repeat("ab", 32))
		}
		dealRun(t, args...)
	}
}

const (
	kettle    = `{"name": "Kettle Shop", "domain": "kettle.example"}`
	firstIBAN = "GB29 NWBK 6016 1331 9268 19"
	otherIBAN = "DE89 3704 0044 0532 0130 00"
)

const neverPaid = "You have paid Kettle Shop before, but never to this account (ending %s). Check it with them, using contact details you already had."

// A pay check says, after the card, that the seller was never paid at this
// account; any account a settled payment went to is known (actionstate#4090).
func TestAPayCheckSaysAnAccountNeverPaid(t *testing.T) {
	newV1Side(t)
	first := anotherPurchase(t, kettle)
	check := accountCheck(t, first, firstIBAN)
	assert.NotContains(t, check, "account_notice", "nothing paid yet")
	payTo(t, first, check, legSettled)

	for _, same := range []string{firstIBAN, "gb29nwbk60161331926819"} {
		known := accountCheck(t, anotherPurchase(t, kettle), same)
		assert.NotContains(t, known, "account_notice", "%s", same)
	}

	// A renamed seller at the same domain is the same seller.
	second := anotherPurchase(t, `{"name": "Kettle Store", "domain": "kettle.example"}`)
	changed := accountCheck(t, second, otherIBAN)
	notice := strings.Replace(fmt.Sprintf(neverPaid, "3000"), "Kettle Shop", "Kettle Store", 1)
	assert.Equal(t, notice, changed["account_notice"])
	// It is in the text the agent shows, after the card, and not in the card.
	assert.Equal(t, changed["card"].(string)+"\n\n"+notice, changed["approval_text"])
	assert.Equal(t, changed["approval_text"], changed["say"])
	assert.NotContains(t, changed["card"], "never to this account")
	payTo(t, second, changed, legSettled)

	// Two accounts already paid: either is known, a third is said.
	for _, known := range []string{firstIBAN, otherIBAN} {
		assert.NotContains(t, accountCheck(t, anotherPurchase(t, kettle), known), "account_notice", "%s", known)
	}
	// Another account with a paid one's ending is another account.
	third := accountCheck(t, anotherPurchase(t, kettle), "FR14 2004 1010 0505 0001 3000 6819")
	assert.Equal(t, fmt.Sprintf(neverPaid, "6819"), third["account_notice"])
	// An ending alone, or no account, is compared with nothing.
	for _, account := range []string{"ending 1111", " ending 1111 ", ""} {
		assert.NotContains(t, accountCheck(t, anotherPurchase(t, kettle), account), "account_notice", "%q", account)
	}
	other := accountCheck(t, anotherPurchase(t, `{"name": "Lamp House", "domain": "lamps.example"}`), firstIBAN)
	assert.NotContains(t, other, "account_notice", "another seller")
}

// Nothing is said when "never paid to this account" is not known: the payment
// did not settle, or the earlier account cannot be compared (given as an ending
// only, or its deal's account key is lost).
func TestNoAccountNoticeWithoutAReadablePaidAccount(t *testing.T) {
	for name, c := range map[string]struct{ account, status string }{
		"sent only":           {firstIBAN, ""},
		"failed":              {firstIBAN, legFailed},
		"ending only":         {"ending 6819", legSettled},
		"ending with a space": {"ending 6819 ", legSettled},
		"key lost":            {firstIBAN, legSettled},
		"offer lost":          {firstIBAN, legSettled},
	} {
		t.Run(name, func(t *testing.T) {
			newV1Side(t)
			first := anotherPurchase(t, kettle)
			payTo(t, first, accountCheck(t, first, c.account), c.status)
			if name == "key lost" {
				res, err := openWritableDB(t).Exec(`DELETE FROM deal_account_keys WHERE deal_id = ?`, first)
				require.NoError(t, err)
				n, err := res.RowsAffected()
				require.NoError(t, err)
				require.EqualValues(t, 1, n)
			}
			if name == "offer lost" {
				res, err := openWritableDB(t).Exec(`DELETE FROM deal_sent WHERE record_digest = (SELECT offer_digest FROM deal_v1 WHERE deal_id = ?)`, first)
				require.NoError(t, err)
				n, err := res.RowsAffected()
				require.NoError(t, err)
				require.EqualValues(t, 1, n)
			}
			next := accountCheck(t, anotherPurchase(t, kettle), otherIBAN)
			assert.NotContains(t, next, "account_notice")
			assert.NotContains(t, next["approval_text"], "this account (ending")
		})
	}
}

// The notice reads only records that verify (actionstate#4496).
func TestTheAccountNoticeReadsOnlyRecordsThatVerify(t *testing.T) {
	newV1Side(t)
	first := anotherPurchase(t, kettle)
	payTo(t, first, accountCheck(t, first, firstIBAN), legSettled)
	var sealed string
	withSession(t, func(s *dealSession) {
		events, err := s.v1Events(t.Context(), first)
		require.NoError(t, err)
		for _, se := range events {
			if snap := se.Event.Snapshot; snap != nil && snap.Terms != nil {
				sealed = snap.Terms.Conditions[bankAccountCondition]
			}
		}
	})
	require.True(t, accountFingerprint.MatchString(sealed), "%q", sealed)
	last := "0"
	if strings.HasSuffix(sealed, last) {
		last = "1"
	}
	execStore(t, `UPDATE deal_v1_events SET local=replace(local,?,?) WHERE deal_id=? AND instr(local,?)>0`,
		sealed, sealed[:len(sealed)-1]+last, first, sealed)
	for _, account := range []string{firstIBAN, otherIBAN} {
		next := accountCheck(t, anotherPurchase(t, kettle), account)
		assert.NotContains(t, next, "account_notice", "%s", account)
	}
}

// A payment is not read as none because a value kept beside it says so: an
// account paid to is never said never paid (actionstate#4319).
func TestAPaidAccountIsNeverSaidNeverPaid(t *testing.T) {
	for name, edit := range map[string]func(t *testing.T, paid string){
		"a test payment's offer": func(t *testing.T, paid string) {
			marked := anotherPurchaseOn(t, kettle, `"test_payment": "yes"`)
			execStore(t, `UPDATE deal_v1 SET side='acceptor', offer_digest=(SELECT offer_digest FROM deal_v1 WHERE deal_id=?) WHERE deal_id=?`, marked, paid)
		},
		"no deal book": func(t *testing.T, paid string) {
			execStore(t, `UPDATE deal_versions SET own_log_id='' WHERE deal_id=?`, paid)
		},
	} {
		t.Run(name, func(t *testing.T) {
			newV1Side(t)
			first := anotherPurchase(t, kettle)
			payTo(t, first, accountCheck(t, first, firstIBAN), legSettled)
			second := anotherPurchase(t, kettle)
			payTo(t, second, accountCheck(t, second, otherIBAN), legSettled)
			edit(t, second)
			assert.NotContains(t, accountCheck(t, anotherPurchase(t, kettle), otherIBAN), "account_notice")
		})
	}
}

// With a history holding another account the check decides as it does with an
// empty one: no account agreed still pauses on account_not_agreed, with the
// sentence beside the card, and an agreed account never paid adds no pause.
func TestTheAccountNoticeAddsNoPause(t *testing.T) {
	next := func(paidBefore bool, agreed string) map[string]any {
		newV1Side(t)
		if paidBefore {
			first := anotherPurchase(t, kettle)
			payTo(t, first, accountCheck(t, first, firstIBAN), legSettled)
		}
		return accountCheck(t, anotherPurchaseAgreeing(t, kettle, agreed), otherIBAN)
	}
	for name, agreed := range map[string]string{"none agreed": "", "agreed": otherIBAN} {
		t.Run(name, func(t *testing.T) {
			with, without := next(true, agreed), next(false, agreed)
			assert.Equal(t, fmt.Sprintf(neverPaid, "3000"), with["account_notice"])
			assert.NotContains(t, without, "account_notice")
			assert.Equal(t, with["card"].(string)+"\n\n"+with["account_notice"].(string), with["approval_text"])
			for _, part := range []string{"verdict", "proceed", "card", "differences", "unverified", "options"} {
				assert.Equal(t, without[part], with[part], part)
			}
			if agreed == "" {
				assert.Equal(t, "pause", with["verdict"])
				assert.Contains(t, fmt.Sprint(with["differences"]), "account_not_agreed")
			} else {
				assert.NotContains(t, fmt.Sprint(with["differences"]), "bank_account")
			}
		})
	}
}

// A test payment moved no money: its account is not one the seller was paid at.
func TestATestPaymentMakesNoAccountKnown(t *testing.T) {
	for value, paid := range map[string]bool{"yes": false, "no": true} {
		t.Run("test_payment "+value, func(t *testing.T) {
			h := agreedBoth(t, testPaymentOffer(value))
			h.buyer.act(t)
			dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
			input := strings.Replace(fmt.Sprintf(payInput, `,"payment_ref":"T-1001"`), `"currency":"USD"`, `"currency":"USD","conditions":{"bank_account":"`+firstIBAN+`"}`, 1)
			require.Contains(t, input, firstIBAN)
			check := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, input))
			id := check["check_id"].(string)
			if check["proceed"] != true {
				res, err := answer(t, h.dealID, id, "yes, pay it", shownCard(t, check["card"].(string)))
				require.NoError(t, err)
				require.Equal(t, true, res["proceed"], "%v", res)
			}
			dealRun(t, "settle", "--deal", h.dealID, "--check", id, "--sent", "--payment-ref-type", "ucp.order_id")
			dealRun(t, "settle", "--deal", h.dealID, "--check", id, "--status", "settled", "--out", filepath.Join(t.TempDir(), "leg.json"))

			next := accountCheck(t, anotherPurchase(t, kettle), otherIBAN)
			if paid {
				assert.Contains(t, next, "account_notice")
			} else {
				assert.NotContains(t, next, "account_notice")
			}
		})
	}
}
