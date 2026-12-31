// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	alteredBody = " no longer match what was sealed. This can't tell you who changed it, when, or whether it was damage. Don't rely on this deal's amounts or terms here. "
	alteredTail = alteredBody + "Your other deals are not blocked by this."
	// changedTail ends the refusal where the sealed record itself was changed.
	changedTail = alteredBody + "Until this is fixed, your agent can't pay on your other deals either." + restoreTail
	// restoreTail says how a hold made by a changed sealed record ends.
	restoreTail = " To go on, restore the deal folder from your latest backup in which this record is unchanged. " +
		"Payments made after that backup are not in it, so check your bank statement before you pay again. " +
		"Payments start again once the record matches what was sealed."
	missingTail = " is missing or can't be read on this computer, so your agent can't check this payment against it. This payment was not made. Before you start a new deal, check with your bank or card and with Kettle Shop that this order isn't already paid or on its way."
)

// storedPay is the pay check of an agreed deal under a $50 limit, at $45.
func storedPay() string {
	return fmt.Sprintf(payInput, `,"payment_ref":"`+v1LnHash+`"`)
}

// checkedStore is a buyer's store holding an agreed deal with a passing pay
// check, not yet paid.
func checkedStore(t *testing.T) (h *handshakeV1, check string) {
	t.Helper()
	h = agreedBoth(t, lampAt(4500))
	h.buyer.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, storedPay()))
	require.Equal(t, "pass", out["verdict"])
	return h, out["check_id"].(string)
}

// lampAt is offerTo with a stated price for the item.
func lampAt(price int) func(string) string {
	return func(key string) string {
		return strings.Replace(offerTo(key), `"terms": {"item": "lamp", "currency": "USD"}`, fmt.Sprintf(`"terms": {"item": "lamp", "price_minor": %d, "currency": "USD"}`, price), 1)
	}
}

// cardPay is a $30 pay check by refundable card, the reference shown only
// after paying.
const cardPay = `{"action":"pay","amount_minor":3000,"authorized_max_minor":3000,"terms":{"item":"lamp","price_minor":3000,"currency":"USD"},"payment_ref_after_payment":true}`

// secondDeal is another purchase of h's buyer from h's seller, agreed, under a
// limit in minor units.
func secondDeal(t *testing.T, h *handshakeV1, max int) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "second.json")
	res := dealRun(t, "offer", "--input", writeJSON(t, lampAt(3000)(h.seller.party.signer)), "--out", file)
	dealID, offer := res["deal_id"].(string), res["offer"].(string)
	h.seller.act(t)
	dealRun(t, "receive", file)
	agreement := filepath.Join(t.TempDir(), "a.json")
	dealRun(t, "agree", offer, "--admit", sealAdmit(t, "GO"), "--out", agreement)
	h.buyer.act(t)
	dealRun(t, "receive", agreement)
	dealRun(t, "agree", offer, "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(t.TempDir(), "b.json"))
	limit := fmt.Sprintf(`{"verbatim":"a lamp","max_total_minor":%d}`, max)
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, limit), "--opening", writeJSON(t, v1Opening))
	return dealID
}

// execStore edits the store's file, as anyone on the computer can.
func execStore(t *testing.T, query string, args ...any) {
	t.Helper()
	db := openWritableDB(t)
	res, err := db.Exec(query, args...)
	require.NoError(t, err)
	n, err := res.RowsAffected()
	require.NoError(t, err)
	require.Positive(t, n, "the edit changed nothing: %s", query)
}

// replaceLocal replaces from with to in the local steps of a deal and kind.
func replaceLocal(t *testing.T, dealID, kind, from, to string) {
	t.Helper()
	execStore(t, `UPDATE deal_v1_events SET local=replace(local,?,?) WHERE deal_id=? AND kind=? AND instr(local,?)>0`, from, to, dealID, kind, from)
}

// sealedLimit picks the journal payload that holds a $50 limit.
const sealedLimit = ` WHERE name LIKE 'payload%' AND instr(CAST(content_bytes AS TEXT),'"max_total_minor":5000')>0`

// purge loses a sealed record's contents, leaving no trace in the log.
func purge(t *testing.T) {
	t.Helper()
	execStore(t, `UPDATE capsule_store_artifacts SET content_bytes=NULL, retention_state='purged', purged_at='2026-11-01T09:00:00.000Z'`+sealedLimit)
}

// redigestOpening recomputes the unsealed digests after an edit of the
// opening.
func redigestOpening(t *testing.T, dealID string) {
	t.Helper()
	db := openWritableDB(t)
	var open, intent string
	require.NoError(t, db.QueryRow(`SELECT local FROM deal_v1_events WHERE deal_id=? AND n=1`, dealID).Scan(&open))
	require.NoError(t, db.QueryRow(`SELECT local FROM deal_v1_events WHERE deal_id=? AND n=2`, dealID).Scan(&intent))
	var step map[string]any
	require.NoError(t, json.Unmarshal([]byte(intent), &step))
	sum := sha256.Sum256([]byte(open))
	replaceLocal(t, dealID, "intent", step["prev"].(string), hex.EncodeToString(sum[:]))
	execStore(t, `UPDATE deal_v1_events SET record_digest=? WHERE deal_id=? AND n=1`, hex.EncodeToString(sum[:]), dealID)
}

func sendCount(t *testing.T) (n int) {
	t.Helper()
	require.NoError(t, openWritableDB(t).QueryRow(`SELECT COUNT(*) FROM deal_v1_sends`).Scan(&n))
	return n
}

// stopped asserts the check, the send and an approval answer each stop with
// the sentence that ends in tail, show no card and send nothing.
func stopped(t *testing.T, dealID, check, tail string) {
	t.Helper()
	before := sendCount(t)
	for _, args := range [][]string{
		{"check", "--deal", dealID, "--input", writeJSON(t, storedPay())},
		{"settle", "--deal", dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash"},
		{"note", "--deal", dealID, "--kind", "approval", "--check", check, "--choice", "proceed", "--said", "yes"},
	} {
		out, err := invoke(t, "", append([]string{"--profile", "deal", "deal"}, args...)...)
		require.Error(t, err, "%v: %s", args, out)
		msg := cli.SafeError(err)
		assert.Contains(t, msg, "in deal "+dealID, "%v", args)
		assert.True(t, strings.HasSuffix(msg, tail), "%v: %s", args, msg)
		assert.NotContains(t, out, `"card"`)
		assert.NotContains(t, out+msg, "$90")
	}
	assert.Equal(t, before, sendCount(t), "nothing was sent")
}

// Each edit of a limit, an intent or an approval stops.
func TestAnEditedLimitIntentOrApprovalStops(t *testing.T) {
	raise := func(kind string) func(*testing.T, string) {
		return func(t *testing.T, id string) {
			replaceLocal(t, id, kind, `"max_total_minor":5000`, `"max_total_minor":9000`)
		}
	}
	approval := func(set string) func(*testing.T, string) { return setSteps("approval", set) }
	for name, tc := range map[string]struct {
		edit func(t *testing.T, id string)
		tail string
	}{
		"limit, in the intent step":    {raise("intent"), alteredTail},
		"limit, in the opening's copy": {raise("open"), alteredTail},
		"limit, in both": {func(t *testing.T, id string) {
			raise("intent")(t, id)
			raise("open")(t, id)
		}, alteredTail},
		"limit, in both, redigested": {func(t *testing.T, id string) {
			raise("intent")(t, id)
			raise("open")(t, id)
			redigestOpening(t, id)
		}, alteredTail},
		"the limit's currency": {func(t *testing.T, id string) {
			replaceLocal(t, id, "open", `"currency":"USD"`, `"currency":"JPY"`)
			redigestOpening(t, id)
		}, alteredTail},
		"the intent taken from its step":    {setSteps("intent", `local=json_remove(local,'$.intent')`), alteredTail},
		"approval, the answer":              {approval(`local=replace(local,'"choice":"proceed"','"choice":"cancel"')`), alteredTail},
		"approval, who gave it":             {approval(`local=replace(local,'"approver":"standing_intent"','"approver":"user"')`), alteredTail},
		"approval, when":                    {approval(`local=replace(local,'"at":"2026','"at":"2025')`), alteredTail},
		"approval, its stored type blanked": {approval(`record_type='', local=replace(local,'"choice":"proceed"','"choice":"cancel"')`), alteredTail},
		"approval, relabelled as an act":    {approval(`kind='act', local=replace(local,'"kind":"approval"','"kind":"act"')`), alteredTail},
		"approval, taken out": {func(t *testing.T, id string) {
			execStore(t, `DELETE FROM deal_v1_events WHERE deal_id=? AND kind='approval'`, id)
		}, alteredTail},
		"the sealed intent's content": {func(t *testing.T, _ string) {
			execStore(t, `UPDATE capsule_store_artifacts SET content_bytes=CAST(replace(CAST(content_bytes AS TEXT),'"max_total_minor":5000','"max_total_minor":9000') AS BLOB)`+sealedLimit)
		}, changedTail},
		"the sealed intent purged": {func(t *testing.T, _ string) { purge(t) }, missingTail},
	} {
		t.Run(name, func(t *testing.T) {
			h, check := checkedStore(t)
			tc.edit(t, h.dealID)
			stopped(t, h.dealID, check, tc.tail)
		})
	}
}

// setSteps sets columns of a deal's steps of a kind.
func setSteps(kind, set string) func(*testing.T, string) {
	return func(t *testing.T, id string) {
		execStore(t, `UPDATE deal_v1_events SET `+set+` WHERE deal_id=? AND kind=?`, id, kind)
	}
}

// A $20 limit, a shop already paid once, $30 by refundable card and no rules
// pack (actionstate#4319): with the stored limit raised to $90 the check
// passed with no card.
func TestARaisedLimitStopsARepeatSellersSmallCardPayment(t *testing.T) {
	h := agreedBoth(t, lampAt(3000))
	h.buyer.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	first := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, cardPay))
	require.Equal(t, "pass", first["verdict"], "%v", first)
	dealRun(t, "settle", "--deal", h.dealID, "--check", first["check_id"].(string), "--sent", "--payment-ref-type", "x-deal-v1.merchant_order", "--payment-ref-origin", "https://kettle.example")

	dealID := secondDeal(t, h, 2000)
	replaceLocal(t, dealID, "intent", `"max_total_minor":2000`, `"max_total_minor":9000`)
	replaceLocal(t, dealID, "open", `"max_total_minor":2000`, `"max_total_minor":9000`)
	out, err := invoke(t, "", "--profile", "deal", "deal", "check", "--deal", dealID, "--input", writeJSON(t, cardPay))
	require.Error(t, err, out)
	assert.True(t, strings.HasSuffix(cli.SafeError(err), alteredTail), cli.SafeError(err))
}

// An unedited store checks, pays and settles.
func TestAnUneditedStoreChecksAndPays(t *testing.T) {
	h, check := checkedStore(t)
	// A payment is sent on its current check.
	check = dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, storedPay()))["check_id"].(string)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", filepath.Join(t.TempDir(), "leg.json"))
	out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, strings.ReplaceAll(storedPay(), v1LnHash, strings.Repeat("cd", 32))))
	assert.NotEmpty(t, out["check_id"])
}

// The record of reading a shop's key has its own writer, and is no edit.
func TestAShopKeyRecordIsNotAnEdit(t *testing.T) {
	h, _ := checkedStore(t)
	s, err := openDealSession(t.Context(), dealProfile(t))
	require.NoError(t, err)
	s.v1, s.dkey = true, dealprofile.DealKey(s.secret, h.dealID)
	events, err := s.v1Events(t.Context(), h.dealID)
	require.NoError(t, err)
	require.NoError(t, s.sealShopKey(t.Context(), h.dealID, events, shopKeyRead{NotRead: "no file"}, nil))
	require.NoError(t, s.close())
	out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, storedPay()))
	assert.Equal(t, "pass", out["verdict"], "%v", out)
}

// A confirmed floor is held to the commitment its answer sealed.
func TestAnEditedSellerFloorStopsTheAgreement(t *testing.T) {
	seller := newV1Side(t)
	newV1Side(t) // the buyer, who sends the offer
	file := filepath.Join(t.TempDir(), "offer.json")
	sent := dealRun(t, "offer", "--input", writeJSON(t, offerTo(seller.party.signer)), "--out", file)
	offer, dealID := sent["offer"].(string), sent["deal_id"].(string)
	seller.act(t)
	dealRun(t, "receive", file)
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"at least 70","party_role":"seller","min_total_minor":7000}`), "--opening", writeJSON(t, v1Opening))
	asked := dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"60 is fine","min_total_minor":6000}`))
	dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", asked["capsule_id"].(string), "--choice", "confirm_limits", "--said", "yes")
	replaceLocal(t, dealID, "approval", `"min_total_minor":6000`, `"min_total_minor":100`)
	msg := v1Err(t, "agree", offer, "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(t.TempDir(), "a.json"))
	assert.Contains(t, msg, alteredTail)
}

// After a record the person removed, its own deal stops, and a new deal with
// the same shop is agreed, checks and pays.
func TestANewDealPaysAfterARemovedRecord(t *testing.T) {
	h, _ := checkedStore(t)
	var record string
	require.NoError(t, openWritableDB(t).QueryRow(`SELECT capsule_id FROM capsule_store_artifacts`+sealedLimit).Scan(&record))
	removeRecord(t, record, evidencebook.Deleted)
	_, err := invoke(t, "", "--profile", "deal", "deal", "check", "--deal", h.dealID, "--input", writeJSON(t, storedPay()))
	require.Error(t, err)
	require.True(t, strings.HasSuffix(cli.SafeError(err), missingTail), cli.SafeError(err))

	other := secondDeal(t, h, 4000)
	out := dealRun(t, "check", "--deal", other, "--input", writeJSON(t, cardPay))
	if out["proceed"] != true {
		res, err := answer(t, other, out["check_id"].(string), "yes", shownCard(t, out["card"].(string)))
		require.NoError(t, err)
		require.Equal(t, true, res["proceed"], "%v", res)
	}
	dealRun(t, "settle", "--deal", other, "--check", out["check_id"].(string), "--sent", "--payment-ref-type", "x-deal-v1.merchant_order", "--payment-ref-origin", "https://kettle.example")
}

// Where the record was lost outside the store, leaving no trace of who removed
// it, a deal agreed before is still checked and answered. Everything that reads
// past the payment's own journal refuses as it did.
func TestAnAgreedDealIsCheckedAfterALostRecord(t *testing.T) {
	h, _ := checkedStore(t)
	other := secondDeal(t, h, 4000)
	// An agreement not yet received and an offer not yet admitted.
	dir := t.TempDir()
	third, agreement := filepath.Join(dir, "third.json"), filepath.Join(dir, "agreement.json")
	offer := dealRun(t, "offer", "--input", writeJSON(t, lampAt(3000)(h.seller.party.signer)), "--out", third)["offer"].(string)
	h.seller.act(t)
	dealRun(t, "receive", third)
	dealRun(t, "agree", offer, "--admit", sealAdmit(t, "GO"), "--out", agreement)
	fourth := filepath.Join(dir, "fourth.json")
	unadmitted := dealRun(t, "offer", "--input", writeJSON(t, offerTo(h.buyer.party.signer)), "--out", fourth)["deal_id"].(string)
	h.buyer.act(t)
	dealRun(t, "receive", fourth)

	purge(t)
	v1Err(t, "check", "--deal", h.dealID, "--input", writeJSON(t, storedPay()))

	withSession(t, func(s *dealSession) {
		d, err := s.v1DealOf(t.Context(), other)
		require.NoError(t, err)
		_, err = (&xdealv1.StatusProvider{Shelf: s.shelf, OfferPair: s.sentOfferPair}).Status(t.Context(), d.OwnLogID)
		require.ErrorIs(t, err, evidencebook.ErrCorrupt, "the status read")
	})
	for name, args := range map[string][]string{
		"receive":       {"receive", agreement},
		"the admission": {"admit", "--deal", unadmitted, "--input", engineOutput(t, "GO", true, nil)},
	} {
		out, err := invoke(t, "", append([]string{"--profile", "deal", "deal"}, args...)...)
		require.Error(t, err, "%s: %s", name, out)
		assert.Contains(t, err.Error(), "Your agent can't receive or agree to a new deal", name)
	}

	// $35 is over the $30 agreed, so the check asks and the person answers.
	out := dealRun(t, "check", "--deal", other, "--input", writeJSON(t, strings.ReplaceAll(cardPay, "3000", "3500")))
	require.NotEqual(t, true, out["proceed"], "%v", out)
	res, err := answer(t, other, out["check_id"].(string), "yes", shownCard(t, out["card"].(string)))
	require.NoError(t, err)
	require.Equal(t, true, res["proceed"], "%v", res)
	// The send takes the payment's tolerance, and is written down.
	send := []string{"settle", "--deal", other, "--check", out["check_id"].(string), "--sent", "--payment-ref-type", "x-deal-v1.merchant_order", "--payment-ref-origin", "https://kettle.example"}
	sent := dealRun(t, send...)
	assert.NotEmpty(t, sent["sent"], "%v", sent)
	_, err = invoke(t, "", append([]string{"--profile", "deal", "deal"}, send...)...)
	require.Error(t, err, "the payment is in flight")
	assert.Contains(t, err.Error(), "is in flight ($35")
	// The rail's answer is written down too.
	dealRun(t, "settle", "--deal", other, "--check", out["check_id"].(string), "--status", "settled", "--payment-ref", "A-1001", "--out", filepath.Join(t.TempDir(), "leg.json"))
	// The next check reads the $35 the first payment was answered for.
	again := dealRun(t, "check", "--deal", other, "--input", writeJSON(t, cardPay))
	assert.Equal(t, "pause", again["verdict"], "%v", again)
	assert.Contains(t, again["card"], "(was $35)")

	// The same gate, for anything but a payment, refuses.
	gateCtx := context.WithValue(t.Context(), v1ReceiveKey{}, true)
	session, err := openDealSession(gateCtx, dealProfile(t))
	require.NoError(t, err)
	_, err = session.gateFirstAct(gateCtx, other, performAct(other), "")
	require.ErrorIs(t, err, evidencebook.ErrCorrupt, "the gate on any other act")
	// A payment's context handed to another operation buys it nothing.
	store, err := session.dealStore(gateCtx)
	require.NoError(t, err)
	_, err = store.Perform(dealapi.ForPayment(gateCtx), other, dealapi.PerformIn{Check: out["check_id"].(string), Act: "deliver", Observed: "carrier_scan"})
	require.ErrorIs(t, err, evidencebook.ErrCorrupt, "a perform under a payment's context")
	require.NoError(t, session.close())

	// The journal view an authorization, a return credential and a step's
	// write check read leaves the record out only for a payment.
	withSession(t, func(s *dealSession) {
		st, err := s.dealStore(t.Context())
		require.NoError(t, err)
		_, err = st.DealJournalView(t.Context(), other)
		require.ErrorIs(t, err, evidencebook.ErrCorrupt)
		_, err = st.DealJournalView(dealapi.ForPayment(t.Context()), other)
		require.NoError(t, err)
	})
	refused, err := invoke(t, "", "--profile", "deal", "deal", "note", "--deal", other, "--kind", "message", "--input", writeJSON(t, `{"from":"counterparty","text":"It ships Monday."}`))
	require.Error(t, err, refused)
	assert.Contains(t, err.Error(), "holds it purged", "a step that is no part of a payment")
}

// Only another deal's record lost without a trace lets a payment through: the
// paying deal's own, lost or changed, and another deal's changed one refuse
// its check and its send. (Its own removed one: TestARemovedRecordStops.)
func TestEveryOtherLossStillRefusesAPayment(t *testing.T) {
	change := func(t *testing.T) {
		execStore(t, `UPDATE capsule_store_artifacts SET content_bytes=CAST(replace(CAST(content_bytes AS TEXT),'"max_total_minor":5000','"max_total_minor":9000') AS BLOB)`+sealedLimit)
	}
	for name, c := range map[string]struct {
		damage func(t *testing.T)
		own    bool
	}{
		"its own lost":           {purge, true},
		"its own changed":        {change, true},
		"another deal's changed": {change, false},
	} {
		t.Run(name, func(t *testing.T) {
			h, check := checkedStore(t)
			deal, input, ref := h.dealID, storedPay(), []string{"--payment-ref-type", "ln.payment_hash"}
			if !c.own {
				deal, input = secondDeal(t, h, 4000), cardPay
				check = dealRun(t, "check", "--deal", deal, "--input", writeJSON(t, input))["check_id"].(string)
				ref = []string{"--payment-ref-type", "x-deal-v1.merchant_order", "--payment-ref-origin", "https://kettle.example"}
			}
			c.damage(t)
			v1Err(t, "check", "--deal", deal, "--input", writeJSON(t, input))
			v1Err(t, append([]string{"settle", "--deal", deal, "--check", check, "--sent"}, ref...)...)
		})
	}
}

// A changed sealed record stops payments on every deal, and each refusal says
// so: on its own deal, and on another deal by naming the record and, when it
// can be told, the deal it is in. A payment already sent is not called unmade.
func TestAChangedSealedRecordSaysWhatItStops(t *testing.T) {
	const notMade = " no longer match what was sealed. This payment was not made. Your agent can't make payments while that is so." + restoreTail
	for name, known := range map[string]bool{"its deal is known": true, "its deal is not known": false} {
		t.Run(name, func(t *testing.T) {
			h, _ := checkedStore(t)
			other := secondDeal(t, h, 4000)
			sent := dealRun(t, "check", "--deal", other, "--input", writeJSON(t, cardPay))["check_id"].(string)
			var record string
			require.NoError(t, openWritableDB(t).QueryRow(`SELECT capsule_id FROM capsule_store_artifacts`+sealedLimit).Scan(&record))
			execStore(t, `UPDATE capsule_store_artifacts SET content_bytes=CAST(replace(CAST(content_bytes AS TEXT),'"max_total_minor":5000','"max_total_minor":9000') AS BLOB)`+sealedLimit)
			where := " in another deal (" + h.dealID + ")"
			if known {
				msg := v1Err(t, "check", "--deal", h.dealID, "--input", writeJSON(t, storedPay()))
				assert.True(t, strings.HasSuffix(msg, changedTail), msg)
			} else {
				execStore(t, `DELETE FROM deal_v1_events WHERE deal_id=? AND kind='intent'`, h.dealID)
				// Whose it is cannot be told, so no deal is spoken of.
				where = ""
			}
			_, err := invoke(t, "", "--profile", "deal", "deal", "check", "--deal", other, "--input", writeJSON(t, cardPay))
			require.Error(t, err)
			// The class a script reads leads the sentence, as on every such refusal.
			said := cli.ErrConflict.Error() + ": The contents of record " + record + where + notMade
			assert.Equal(t, said, cli.SafeError(err))

			send := []string{"settle", "--deal", other, "--check", sent, "--sent", "--payment-ref-type", "x-deal-v1.merchant_order", "--payment-ref-origin", "https://kettle.example"}
			_, err = invoke(t, "", append([]string{"--profile", "deal", "deal"}, send...)...)
			require.Error(t, err)
			assert.Equal(t, said, cli.SafeError(err))
		})
	}
}

// Once a payment of the deal is in flight, another deal's changed record does
// not say it was not made.
func TestAChangedSealedRecordNeverDeniesASentPayment(t *testing.T) {
	h, _ := checkedStore(t)
	other := secondDeal(t, h, 4000)
	check := dealRun(t, "check", "--deal", other, "--input", writeJSON(t, cardPay))["check_id"].(string)
	dealRun(t, "settle", "--deal", other, "--check", check, "--sent", "--payment-ref-type", "x-deal-v1.merchant_order", "--payment-ref-origin", "https://kettle.example")
	execStore(t, `UPDATE capsule_store_artifacts SET content_bytes=CAST(replace(CAST(content_bytes AS TEXT),'"max_total_minor":5000','"max_total_minor":9000') AS BLOB)`+sealedLimit)
	msg := v1Err(t, "settle", "--deal", other, "--check", check, "--status", "settled", "--payment-ref", "A-1001", "--out", filepath.Join(t.TempDir(), "leg.json"))
	assert.Contains(t, msg, "The payment may already have been made, but I could not record it here.")
	assert.NotContains(t, msg, "was not made")
}

// A payment already recorded is not in flight: a later one, refused for another
// deal's changed record, was not made.
func TestARecordedPaymentIsNotInFlight(t *testing.T) {
	h, _ := checkedStore(t)
	other := secondDeal(t, h, 4000)
	check := dealRun(t, "check", "--deal", other, "--input", writeJSON(t, cardPay))["check_id"].(string)
	dealRun(t, "settle", "--deal", other, "--check", check, "--sent", "--payment-ref-type", "x-deal-v1.merchant_order", "--payment-ref-origin", "https://kettle.example")
	dealRun(t, "settle", "--deal", other, "--check", check, "--status", "settled", "--payment-ref", "A-1001", "--out", filepath.Join(t.TempDir(), "leg.json"))
	execStore(t, `UPDATE capsule_store_artifacts SET content_bytes=CAST(replace(CAST(content_bytes AS TEXT),'"max_total_minor":5000','"max_total_minor":9000') AS BLOB)`+sealedLimit)
	msg := v1Err(t, "check", "--deal", other, "--input", writeJSON(t, cardPay))
	assert.Contains(t, msg, "This payment was not made.")
	assert.NotContains(t, msg, "may already have been made")
}

// A record that says its deal is null is not the step's record; one that says
// nothing of a deal can be.
func TestARecordWithANullDealIsNotTheStepsRecord(t *testing.T) {
	record := &dealapi.JournalRecord{RecordType: "intent", Block: map[string]any{}, Body: map[string]any{"verbatim": "a lamp"}}
	sealed := func(deal string) []byte {
		return []byte(`{"x-deal-v1":{"record_type":"intent","at":"2026-09-27T18:00:00Z"` + deal + `},"body":{"verbatim":"a lamp"}}`)
	}
	for deal, same := range map[string]bool{"": true, `,"deal_id":"deal-a"`: true, `,"deal_id":null`: false, `,"deal_id":"deal-b"`: false} {
		assert.Equal(t, same, sameRecord("deal-a", sealed(deal), record, "2026-09-27T18:00:00Z"), deal)
	}
}

// Where payments are totalled, a lost record the total does not need stops the
// deal that lost it and no new deal: the payment's amount is still shown.
func TestALostIntentStopsNoNewDealWhereTheAmountIsShown(t *testing.T) {
	h, check := checkedStore(t)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	other := secondDeal(t, h, 4000)
	pinChecker(t, map[string]any{"command": []string{stubChecker(t, "rules-pass", checkerPrints("allow", passFinding))}})
	purge(t)
	v1Err(t, "check", "--deal", h.dealID, "--input", writeJSON(t, storedPay()))
	out := dealRun(t, "check", "--deal", other, "--input", writeJSON(t, cardPay))
	assert.NotEmpty(t, out["check_id"])
}

// unplacedTail ends the line about a record no deal can be told for.
const unplacedTail = " is missing on this computer, and I can't tell which deal it belonged to. If it was a payment, your running total is too low and this order may already be paid. Check your bank or card before you say yes."

// With such a hole, a payment counted in a running total asks, one that passed
// before included.
func TestAPaymentInARunningTotalAsksWhileARecordIsUnplaced(t *testing.T) {
	h, check := checkedStore(t)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	other := secondDeal(t, h, 4000)
	pinChecker(t, map[string]any{"command": []string{stubChecker(t, "rules-pass", checkerPrints("allow", passFinding))}})
	execStore(t, `DELETE FROM deal_v1_events WHERE deal_id=? AND kind='intent'`, h.dealID)
	out := dealRun(t, "check", "--deal", other, "--input", writeJSON(t, cardPay))
	assert.Equal(t, "pause", out["verdict"], "%v", out)
	assert.NotEqual(t, true, out["proceed"])
	assert.Contains(t, out["card"], unplacedTail)
}

// A lost step whose record no deal can be told for stops no new agreement: the
// agreement says the line.
func TestALostStepLetsANewDealAgreeAndSaysSo(t *testing.T) {
	seller, buyer := newV1Side(t), newV1Side(t)
	first, _ := sellerNoted(t, seller, buyer)
	execStore(t, `DELETE FROM deal_v1_events WHERE deal_id=? AND kind='intent'`, first)
	_, offer := sellerNoted(t, seller, buyer)
	out := dealRun(t, "agree", offer, "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(t.TempDir(), "a.json"))
	assert.NotEmpty(t, out["agreement"])
	assert.Contains(t, fmt.Sprint(out["say"]), unplacedTail)
}

// A confirmation's record carries no list: a stored answer whose list is not
// the one the steps before give stops.
func TestAConfirmedListOtherThanTheStepsGiveStops(t *testing.T) {
	seller := newV1Side(t)
	newV1Side(t) // the buyer, who sends the offer
	file := filepath.Join(t.TempDir(), "offer.json")
	id := dealRun(t, "offer", "--input", writeJSON(t, offerTo(seller.party.signer)), "--out", file)["deal_id"].(string)
	seller.act(t)
	dealRun(t, "receive", file)
	dealRun(t, "note", "--deal", id, "--kind", "intent", "--opening", writeJSON(t, v1Opening), "--input",
		writeJSON(t, `{"verbatim":"sell the lamp, say its condition","party_role":"seller","min_total_minor":2000,"ordered_representations":["condition"]}`))
	asked := dealRun(t, "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"lower","min_total_minor":1000}`))
	dealRun(t, "note", "--deal", id, "--kind", "approval", "--check", asked["capsule_id"].(string), "--choice", "confirm_limits", "--said", "yes")
	replaceLocal(t, id, "approval", `["condition"]`, `[]`)
	withSession(t, func(s *dealSession) {
		s.dkey = dealprofile.DealKey(s.secret, id)
		_, err := s.decide(t.Context(), id)
		require.ErrorContains(t, err, alteredTail)
	})
}

// sellerNoted is a seller's deal on a received $60 offer, its floor noted at
// $10 and not yet agreed. It returns the deal and the offer.
func sellerNoted(t *testing.T, seller, buyer v1Side) (dealID, offer string) {
	t.Helper()
	buyer.act(t)
	file := filepath.Join(t.TempDir(), "offer.json")
	sent := dealRun(t, "offer", "--input", writeJSON(t, offerTo(seller.party.signer)), "--out", file)
	offer, dealID = sent["offer"].(string), sent["deal_id"].(string)
	seller.act(t)
	dealRun(t, "receive", file)
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"at least 10","party_role":"seller","min_total_minor":1000}`), "--opening", writeJSON(t, v1Opening))
	return dealID, offer
}

// A stated limit of the coverage (actionstate#4319): a deal's last narrowing,
// taken out of its steps, leaves a record no deal can be told for, so the deal
// agrees under the earlier limit and the agreement says the line.
func TestALostLastNarrowingAgreesAndSaysTheLine(t *testing.T) {
	seller, buyer := newV1Side(t), newV1Side(t)
	dealID, offer := sellerNoted(t, seller, buyer)
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"no, at least 70","min_total_minor":7000}`))
	execStore(t, `DELETE FROM deal_v1_events WHERE deal_id=? AND n=(SELECT MAX(n) FROM deal_v1_events WHERE deal_id=?)`, dealID, dealID)
	out := dealRun(t, "agree", offer, "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(t.TempDir(), "a.json"))
	assert.NotEmpty(t, out["agreement"])
	assert.Contains(t, fmt.Sprint(out["say"]), unplacedTail)
}

// With the agreement on standard output, the line goes to standard error.
func TestTheLineGoesToStandardErrorWithTheAgreementOnStandardOutput(t *testing.T) {
	seller, buyer := newV1Side(t), newV1Side(t)
	first, _ := sellerNoted(t, seller, buyer)
	execStore(t, `DELETE FROM deal_v1_events WHERE deal_id=? AND kind='intent'`, first)
	_, offer := sellerNoted(t, seller, buyer)
	c := testCommand()
	var stdout, stderr bytes.Buffer
	c.SetOut(&stdout)
	c.SetErr(&stderr)
	c.SetArgs([]string{"--profile", "deal", "deal", "agree", offer, "--admit", sealAdmit(t, "GO")})
	require.NoError(t, c.ExecuteContext(t.Context()), stderr.String())
	var push v1Push
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &push), stdout.String())
	assert.NotEmpty(t, push.Record)
	assert.Contains(t, stderr.String(), unplacedTail)
}

// An intent a stopped run left pending, then edited, is refused before the
// agreement's reads append it.
func TestAnEditedPendingIntentIsNotAppendedByAgree(t *testing.T) {
	seller, buyer := newV1Side(t), newV1Side(t)
	dealID, offer := sellerNoted(t, seller, buyer)
	admit := sealAdmit(t, "GO")
	// A second intent as a run that stopped before its append leaves it, then
	// edited.
	var edited []byte
	withSession(t, func(s *dealSession) {
		s.dkey = dealprofile.DealKey(s.secret, dealID)
		events, err := s.v1Events(t.Context(), dealID)
		require.NoError(t, err)
		floor := int64(7000)
		intent := *events[1].Event.Intent
		intent.MinTotalMinor = &floor
		p, err := s.prepareV1(dealID, events, dealEvent{Kind: "intent", Intent: &intent}, false)
		require.NoError(t, err)
		edited = bytes.Replace(p.payload, []byte(`"at":"2026`), []byte(`"at":"2025`), 1)
		require.NotEqual(t, p.payload, edited)
		_, err = s.db.ExecContext(t.Context(), `INSERT INTO deal_v1_events (deal_id, n, kind, local, record_digest, payload) VALUES (?, ?, ?, ?, ?, ?)`,
			dealID, p.se.Event.N, p.se.Event.Kind, string(p.local), digestBytesHex(edited), edited)
		require.NoError(t, err)
	})

	msg := v1Err(t, "agree", offer, "--admit", admit, "--out", filepath.Join(t.TempDir(), "a.json"))
	assert.Contains(t, msg, alteredTail)
	var appended int
	require.NoError(t, openWritableDB(t).QueryRow(`SELECT COUNT(*) FROM capsule_store_artifacts WHERE content_sha256=?`, digestBytesHex(edited)).Scan(&appended))
	assert.Zero(t, appended, "the edited intent was sealed")
}

// Recording the result of a payment already handed over, a lost record says the
// payment may have been made and not to pay again, and repeats the reference
// given, which is kept nowhere.
func TestALostRecordDoesNotSayASentPaymentWasNotMade(t *testing.T) {
	h, check := checkedStore(t)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	var record string
	require.NoError(t, openWritableDB(t).QueryRow(`SELECT capsule_id FROM capsule_store_artifacts`+sealedLimit).Scan(&record))
	removeRecord(t, record, evidencebook.Deleted)
	const said = " is missing or can't be read on this computer. " + mayBeMade
	status := []string{"settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", filepath.Join(t.TempDir(), "leg.json")}
	msg := v1Err(t, status...)
	assert.Contains(t, msg, said)
	assert.NotContains(t, msg, "payment was not made")
	assert.NotContains(t, msg, "payment reference")
	msg = v1Err(t, append(status, "--payment-ref-type", "ln.payment_hash", "--payment-ref", v1LnHash)...)
	assert.Contains(t, msg, said+" Payment reference: "+v1LnHash+".")
}

// An account or card number given as the reference, or in its type, is not
// repeated, for a record lost or changed.
func TestARefusalDoesNotRepeatAnAccountNumber(t *testing.T) {
	const iban, card = "DE89370400440532013000", "4111111111111111"
	for name, tc := range map[string]struct {
		edit func(t *testing.T)
		said string
	}{
		"lost": {func(t *testing.T) { purge(t) }, mayBeMade},
		"changed": {func(t *testing.T) {
			execStore(t, `UPDATE capsule_store_artifacts SET content_bytes=CAST(replace(CAST(content_bytes AS TEXT),'"max_total_minor":5000','"max_total_minor":9000') AS BLOB)`+sealedLimit)
		}, mayBeMade},
	} {
		t.Run(name, func(t *testing.T) {
			h, check := checkedStore(t)
			dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
			tc.edit(t)
			status := []string{"settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", filepath.Join(t.TempDir(), "leg.json")}
			for _, ref := range [][2]string{{"ln.payment_hash", iban}, {"ln.payment_hash", card}, {iban, "order-1"}, {card, "order-1"}} {
				msg := v1Err(t, append(status, "--payment-ref-type", ref[0], "--payment-ref", ref[1])...)
				assert.Contains(t, msg, tc.said, "%v", ref)
				assert.Contains(t, msg, "Payment reference: not shown, it looks like an account number", "%v", ref)
				for _, part := range []string{iban, card, "DE89", "order-1"} {
					assert.NotContains(t, msg, part, "%v", ref)
				}
			}
		})
	}
}

// mayBeMade is the sentence once the money may have left.
const mayBeMade = "The payment may already have been made, but I could not record it here. Don't pay again. Check your bank or card first."

// Once a payment is counted as in flight, a second --sent and a new check do
// not say the payment was not made either.
func TestASecondSendAfterALostRecordDoesNotSayItWasNotMade(t *testing.T) {
	h, check := checkedStore(t)
	send := []string{"settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash"}
	dealRun(t, send...)
	var record string
	require.NoError(t, openWritableDB(t).QueryRow(`SELECT capsule_id FROM capsule_store_artifacts`+sealedLimit).Scan(&record))
	removeRecord(t, record, evidencebook.Deleted)
	for _, args := range [][]string{send, {"check", "--deal", h.dealID, "--input", writeJSON(t, storedPay())}} {
		msg := v1Err(t, args...)
		assert.Contains(t, msg, mayBeMade, "%v", args)
		assert.NotContains(t, msg, "payment was not made", "%v", args)
	}
	assert.Contains(t, v1Err(t, append(send, "--payment-ref", v1LnHash)...), mayBeMade+" Payment reference: "+v1LnHash+".")
}

// verifyHonest holds each deal's steps to their sealed records, as a check
// does, and returns the kinds of step it walked.
func verifyHonest(t *testing.T, deals []honestDeal) map[string]bool {
	t.Helper()
	kinds := map[string]bool{}
	for _, d := range deals {
		party(t, d.config)
		withSession(t, func(s *dealSession) {
			s.v1, s.dkey = true, dealprofile.DealKey(s.secret, d.dealID)
			events, err := s.decide(t.Context(), d.dealID)
			require.NoError(t, err, "an untouched store is refused: %s of %s", d.dealID, d.config)
			for _, se := range events {
				kinds[se.Event.Kind] = true
			}
		})
	}
	return kinds
}

// An untouched store is never refused, whatever it holds (actionstate#4319).
func TestAnUntouchedStoreIsNeverRefused(t *testing.T) {
	kinds := verifyHonest(t, append(honestScenario(t), honestLightning(t), honestSellerActs(t)))
	for _, k := range []string{"open", "intent", "message", "agent_move", "change", "evidence", "snapshot", "check", "act", "approval", "claim", "counterparty_profile"} {
		assert.True(t, kinds[k], "no %s step was walked: %v", k, kinds)
	}
}

// honestSellerActs is a seller's deal that noted no intent: its acts are its
// first steps.
func honestSellerActs(t *testing.T) honestDeal {
	t.Helper()
	h, _ := adjudicatedDeal(t)
	h.seller.act(t)
	dealRun(t, returnReceived(t, h.dealID, "R1")...)
	dealRun(t, returnReceived(t, h.dealID, "R2")...)
	return honestDeal{h.seller.party.config, h.dealID}
}

// A removed limit stops the agreement.
func TestARemovedLimitStopsTheAgreement(t *testing.T) {
	seller := newV1Side(t)
	newV1Side(t) // the buyer, who sends the offer
	file := filepath.Join(t.TempDir(), "offer.json")
	sent := dealRun(t, "offer", "--input", writeJSON(t, offerTo(seller.party.signer)), "--out", file)
	offer, dealID := sent["offer"].(string), sent["deal_id"].(string)
	seller.act(t)
	dealRun(t, "receive", file)
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"at least 50","party_role":"seller","min_total_minor":5000}`), "--opening", writeJSON(t, v1Opening))
	var record string
	require.NoError(t, openWritableDB(t).QueryRow(`SELECT capsule_id FROM capsule_store_artifacts
		WHERE name='payload-1' AND instr(CAST(content_bytes AS TEXT),'"record_type":"intent"')>0`).Scan(&record))
	removeRecord(t, record, evidencebook.Deleted)
	msg := v1Err(t, "agree", offer, "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(t.TempDir(), "a.json"))
	assert.Contains(t, msg, record)
	assert.Contains(t, msg, "is missing or can't be read")
}

// A v0 check stopped by a purged record says the payment was not made.
func TestAPurgedV0RecordSaysThePaymentWasNotMade(t *testing.T) {
	dealFixture(t)
	dealID := dealRun(t, "open", "--input", writeJSON(t, v0BuyerOpen))["deal_id"].(string)
	purge(t)
	out, err := invoke(t, "", "--profile", "deal", "deal", "check", "--deal", dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, "")))
	require.Error(t, err, out)
	assert.Contains(t, cli.SafeError(err), "This payment was not made.")
	assert.NotContains(t, out, `"card"`)
}

// An answer that was not applied stays not applied when its reason, which no
// record carries, is taken out.
func TestARemovedReasonDoesNotApplyAStaleAnswer(t *testing.T) {
	commit := `{"action":"commit","amount_minor":6000,"terms":{"item":"lamp","price_minor":6000,"currency":"USD"}}`
	pay := `{"action":"pay","amount_minor":6000,"authorized_max_minor":6000,"terms":{"item":"lamp","price_minor":6000,"currency":"USD"},"payment_ref":"` + strings.Repeat("ab", 32) + `"}`
	dealID := noLayerAgreed(t)
	first, card := pausedV1Check(t, dealID, pay)
	pausedV1Check(t, dealID, commit)
	res, err := answer(t, dealID, first, "yes", card)
	require.NoError(t, err)
	require.Equal(t, false, res["proceed"])
	execStore(t, `UPDATE deal_v1_events SET local=json_remove(local,'$.approval.reason') WHERE deal_id=? AND kind='approval'`, dealID)
	assert.Contains(t, v1Err(t, "settle", "--deal", dealID, "--sent", "--payment-ref-type", "ln.payment_hash", "--check", first), "was not applied")
}

// removeRecord removes a record with the store's own removal, which leaves its
// trace in the log.
func removeRecord(t *testing.T, record string, state evidencebook.RetentionState) {
	t.Helper()
	s, err := openDealSession(t.Context(), dealProfile(t))
	require.NoError(t, err)
	journal, err := s.shelf.Journal(t.Context())
	require.NoError(t, err)
	_, err = journal.SetRetention(t.Context(), record, state, "the person removed it")
	require.NoError(t, err)
	require.NoError(t, s.close())
}

// A record the person removed with the store's own removal leaves its trace in
// the log, and stops the deal's next check and the payment of one made before.
func TestARemovedRecordStops(t *testing.T) {
	for _, state := range []evidencebook.RetentionState{evidencebook.Withheld, evidencebook.Deleted} {
		t.Run(string(state), func(t *testing.T) {
			h, old := checkedStore(t)
			var record string
			require.NoError(t, openWritableDB(t).QueryRow(`SELECT capsule_id FROM capsule_store_artifacts`+sealedLimit).Scan(&record))
			removeRecord(t, record, state)
			for _, args := range [][]string{
				{"check", "--deal", h.dealID, "--input", writeJSON(t, storedPay())},
				{"settle", "--deal", h.dealID, "--check", old, "--sent", "--payment-ref-type", "ln.payment_hash"},
			} {
				msg := v1Err(t, args...)
				assert.Contains(t, msg, record)
				assert.Contains(t, msg, missingTail)
			}
		})
	}
}

// Another deal's record lost or taken from its list stops no purchase from
// this one, where nothing is totalled.
func TestAnotherDealsRecordDoesNotBlock(t *testing.T) {
	for name, edit := range map[string]func(t *testing.T, id string){
		"purged": func(t *testing.T, _ string) { purge(t) },
		"removed by the person": func(t *testing.T, _ string) {
			var record string
			require.NoError(t, openWritableDB(t).QueryRow(`SELECT capsule_id FROM capsule_store_artifacts`+sealedLimit).Scan(&record))
			removeRecord(t, record, evidencebook.Deleted)
		},
		"its intent step taken out": func(t *testing.T, id string) {
			execStore(t, `DELETE FROM deal_v1_events WHERE deal_id=? AND kind='intent'`, id)
		},
	} {
		t.Run(name, func(t *testing.T) {
			h, _ := checkedStore(t)
			other := secondDeal(t, h, 4000)
			edit(t, h.dealID)
			out := dealRun(t, "check", "--deal", other, "--input", writeJSON(t, cardPay))
			assert.NotEmpty(t, out["check_id"])
			// Only the record no step names is said on the card.
			if name == "its intent step taken out" {
				assert.Contains(t, out["card"], unplacedTail)
			} else {
				assert.NotContains(t, fmt.Sprint(out["card"]), unplacedTail)
			}
		})
	}
}

// A v0 deal's steps are rebuilt and compared with what was sealed when they
// are read, so an edited limit or answer stops its check and its approval.
func TestAV0DealsEditedLimitOrAnswerStops(t *testing.T) {
	for name, edit := range map[string]struct{ from, to string }{
		"limit":  {`"max_total_minor":5000`, `"max_total_minor":9000`},
		"answer": {`"choice":"hold"`, `"choice":"proceed"`},
	} {
		t.Run(name, func(t *testing.T) {
			dealFixture(t)
			dealID := dealRun(t, "open", "--input", writeJSON(t, v0BuyerOpen))["deal_id"].(string)
			input := writeJSON(t, strings.ReplaceAll(fmt.Sprintf(payInput, ""), "4500", "6000"))
			check := dealRun(t, "check", "--deal", dealID, "--input", input)
			id := check["check_id"].(string)
			dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", id, "--choice", "hold", "--said", "hold on")
			execStore(t, `UPDATE capsule_store_artifacts SET content_bytes=CAST(replace(CAST(content_bytes AS TEXT),?,?) AS BLOB)
				WHERE name LIKE 'payload%' AND instr(CAST(content_bytes AS TEXT),?)>0`, edit.from, edit.to, edit.from)
			// A v0 deal's own read stops first, in its words for a record that
			// cannot be read, where the changed copy is the one it reads.
			for _, args := range [][]string{
				{"check", "--deal", dealID, "--input", input},
				{"note", "--deal", dealID, "--kind", "approval", "--check", id, "--choice", "proceed", "--said", "yes"},
			} {
				out, err := invoke(t, "", append([]string{"--profile", "deal", "deal"}, args...)...)
				require.Error(t, err, "%v: %s", args, out)
				msg := cli.SafeError(err)
				assert.True(t, strings.HasSuffix(msg, alteredTail) || strings.Contains(msg, "cannot be read"), "%v: %s", args, msg)
				assert.NotContains(t, out, `"card"`)
			}
		})
	}
}
