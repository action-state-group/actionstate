// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var v1LnHash = strings.Repeat("ab", 32)

// buyerChecked is a deal both sides agreed to, with the buyer's intent and its
// passing pay check of 4500 USD under paymentRef; the buyer is acting.
func buyerChecked(t *testing.T, paymentRef string) (*handshakeV1, string) {
	t.Helper()
	return buyerCheckedOn(t, offerTo, paymentRef)
}

// buyerCheckedOn is buyerChecked on the offer made from the seller's key by
// offer.
func buyerCheckedOn(t *testing.T, offer func(key string) string, paymentRef string) (*handshakeV1, string) {
	t.Helper()
	h := agreedBoth(t, offer)
	h.buyer.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+paymentRef+`"`)))
	require.Equal(t, "pass", out["verdict"], "%v", out)
	var check string
	withSession(t, func(s *dealSession) {
		journal, err := s.v1DealJournal(t.Context(), h.dealID)
		require.NoError(t, err)
		check = checkDigest(t, journal)
	})
	return h, check
}

// settlementOf is the settlement member a pushed leg's Capsule carries.
func settlementOf(t *testing.T, file string) map[string]any {
	t.Helper()
	var pair struct {
		Record map[string]json.RawMessage `json:"record"`
	}
	require.NoError(t, json.Unmarshal(readPush(t, file).Record, &pair))
	var m map[string]any
	require.NoError(t, json.Unmarshal(pair.Record["settlement"], &m))
	return m
}

func sendRow(t *testing.T, dealID, check string) *dealapi.Send {
	t.Helper()
	var v *dealapi.Send
	withSession(t, func(s *dealSession) {
		st, err := s.dealStore(t.Context())
		require.NoError(t, err)
		v, err = st.SendOf(t.Context(), dealID, check)
		require.NoError(t, err)
	})
	return v
}

// A payment is sent, then settled: --sent counts the amount from the send and
// seals the "payment sent" evidence; --status seals the one payer leg with its
// AAC member, the send closes, and the seller counts the leg.
func TestAPaymentIsSentThenSettled(t *testing.T) {
	h, check := buyerChecked(t, v1LnHash)
	sent := dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	require.NotEmpty(t, sent["sent"], "%v", sent)
	acts := v1ActEvents(t, h.dealID)
	require.Len(t, acts, 1)
	assert.Equal(t, sent["sent"], acts[0].Digest, "the act event's record is the payment-sent evidence")
	assert.Equal(t, "pay", acts[0].Event.Act.Action)
	assert.Equal(t, "out", acts[0].Event.Act.Direction)
	require.NotNil(t, acts[0].Event.Act.AmountMinor)
	assert.Equal(t, int64(4500), *acts[0].Event.Act.AmountMinor, "counted from the send")
	assert.NotEmpty(t, acts[0].Event.Act.AuthorizedBy)
	send := sendRow(t, h.dealID, check)
	require.NotNil(t, send)
	assert.Empty(t, send.Leg, "open")

	file := filepath.Join(t.TempDir(), "leg.json")
	out := dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", file)
	assert.Equal(t, "settled", out["status"])
	read, err := xdealv1.VerifyBook(readPush(t, file).Record)
	require.NoError(t, err)
	body, ok := settleOf(read.Record)
	require.True(t, ok)
	assert.Equal(t, xdealv1.LegPayer, body.Leg)
	require.NotNil(t, body.Check)
	assert.Equal(t, check, body.Check.Digest)
	m := settlementOf(t, file)
	assert.Equal(t, "payer_observed", m["leg"])
	assert.Equal(t, "settled", m["status"])
	assert.Equal(t, map[string]any{"value": "4500", "assetCode": "USD", "assetScale": float64(2)}, m["amount"])
	assert.Equal(t, map[string]any{"type": "ln.payment_hash", "value": v1LnHash}, m["payment_ref"])
	assert.Equal(t, out["digest"], sendRow(t, h.dealID, check).Leg, "closed by the leg")
	assert.Len(t, v1ActEvents(t, h.dealID), 1, "the send's act event is the act")

	again := dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", file)
	assert.Equal(t, out["digest"], again["digest"], "a re-run rewrites the same file")

	h.seller.act(t)
	assert.Equal(t, "kept, and counted", dealRun(t, "receive", file)["record"])
}

// The two calls hold their order and their binding.
func TestAPaymentsTwoCallsAreRefusedOutOfOrder(t *testing.T) {
	h, check := buyerChecked(t, v1LnHash)
	out := filepath.Join(t.TempDir(), "leg.json")
	assert.Contains(t, v1Err(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--payment-ref-type", "ln.payment_hash", "--out", out), "--sent before the handoff")
	assert.Contains(t, v1Err(t, "settle", "--deal", h.dealID, "--check", check, "--status", "pending", "--out", out), "settled or failed")
	assert.Contains(t, v1Err(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash", "--payment-ref", strings.Repeat("cd", 32)), "check's payment_ref")
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	assert.Contains(t, v1Err(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash"), "is in flight")
	assert.Contains(t, v1Err(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--payment-ref-type", "acp.order_id", "--out", out), "was sent under ln.payment_hash")
}

// A failed payment keeps its approval used and counts no spend.
func TestAFailedPaymentCountsNoSpend(t *testing.T) {
	h, check := buyerChecked(t, v1LnHash)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	file := filepath.Join(t.TempDir(), "leg.json")
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "failed", "--out", file)
	assert.Equal(t, "failed", settlementOf(t, file)["status"])
	acts := v1ActEvents(t, h.dealID)
	require.Len(t, acts, 1)
	assert.Nil(t, acts[0].Event.Act.AmountMinor, "no spend")
	assert.NotEmpty(t, acts[0].Event.Act.AuthorizedBy, "the approval stays used")
}

// While a payment is in flight, a record that changes the deal's details is
// refused; once it is settled, it is sealed.
func TestADetailChangeWaitsWhileAPaymentIsInFlight(t *testing.T) {
	h, check := buyerChecked(t, v1LnHash)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	change := []string{"note", "--deal", h.dealID, "--kind", "change", "--input", writeJSON(t, `{"source":"checkout page","who":{"domain":"kettle.example","payee":"Kettle Shop Two"}}`)}
	assert.Contains(t, v1Err(t, change...), "is in flight")
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", filepath.Join(t.TempDir(), "leg.json"))
	dealRun(t, change...)
}

// On x402 the send binds the check's nonce, and the leg carries the
// transaction with its network; a Lightning leg whose value differs from its
// check's is refused.
func TestAnX402PaymentCarriesItsTransaction(t *testing.T) {
	nonce := strings.Repeat("0f", 32)
	h, check := buyerChecked(t, nonce)
	assert.Contains(t, v1Err(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "x402.transaction"), "--payment-ref-network is required")
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "x402.transaction", "--payment-ref-network", "base")
	assert.Equal(t, nonce, sendRow(t, h.dealID, check).Ref, "the send binds the nonce known before paying")
	file := filepath.Join(t.TempDir(), "leg.json")
	tx := "0x" + strings.Repeat("9a", 32)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--payment-ref", tx, "--payment-ref-network", "base", "--out", file)
	assert.Equal(t, map[string]any{"type": "x402.transaction", "value": tx, "network": "base"}, settlementOf(t, file)["payment_ref"])
}

// What the seller received is a payee leg with its receive fee; with no fee it
// is refused; a later observation supersedes an earlier one; a re-run seals
// nothing.
func TestAPayeeLegRecordsWhatWasReceived(t *testing.T) {
	h := agreedBoth(t, offerTo)
	h.seller.act(t)
	base := []string{"settle", "--deal", h.dealID, "--payment-ref-type", "ln.payment_hash", "--payment-ref", v1LnHash, "--received", "4470"}
	assert.Contains(t, v1Err(t, append(base, "--status", "settled", "--out", filepath.Join(t.TempDir(), "x.json"))...), "--receive-fee are required")
	pending := filepath.Join(t.TempDir(), "pending.json")
	first := dealRun(t, append(base, "--receive-fee", "30", "--status", "pending", "--out", pending)...)
	m := settlementOf(t, pending)
	assert.Equal(t, "payee_observed", m["leg"])
	assert.Equal(t, map[string]any{"value": "30", "assetCode": "USD", "assetScale": float64(2)}, m["receive_fee"])
	again := dealRun(t, append(base, "--receive-fee", "30", "--status", "pending", "--out", pending)...)
	assert.Equal(t, first["digest"], again["digest"])

	settled := filepath.Join(t.TempDir(), "settled.json")
	dealRun(t, append(base, "--receive-fee", "30", "--status", "settled", "--supersedes", first["digest"].(string), "--out", settled)...)
	read, err := xdealv1.VerifyBook(readPush(t, settled).Record)
	require.NoError(t, err)
	body, _ := settleOf(read.Record)
	require.NotNil(t, body.Supersedes)
	assert.Equal(t, first["digest"], body.Supersedes.Digest)
	assert.Empty(t, v1ActEvents(t, h.dealID), "what was received is not an act")
	assert.Contains(t, v1Err(t, "settle", "--deal", h.dealID, "--check", strings.Repeat("ee", 32), "--sent"), "you do not owe")
}

// The rules history counts an x-deal-v1 payment from its send, read as the
// v0-shaped record of its own deal; a failed one stays in it with no amount.
func TestTheRulesHistoryCountsAV1Payment(t *testing.T) {
	h, check := buyerChecked(t, v1LnHash)
	history := func() []interface{} {
		var got []interface{}
		withSession(t, func(s *dealSession) {
			var err error
			got, _, err = s.rulesHistory(t.Context())
			require.NoError(t, err)
		})
		return got
	}
	assert.Empty(t, history(), "nothing acted yet")
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	got := history()
	require.Len(t, got, 1, "counted from the send")
	raw, err := json.Marshal(got[0])
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"amount_minor":4500`)
}

// A refund: the seller refunds the payment it received with a payer leg on its
// cancel check that reverses its own payee leg; the buyer's refund received
// reverses its own payer leg and returns the money once, when settled.
func TestARefundOnBothSides(t *testing.T) {
	h, check := buyerChecked(t, v1LnHash)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	paid := dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", filepath.Join(t.TempDir(), "paid.json"))

	h.seller.act(t)
	received := dealRun(t, "settle", "--deal", h.dealID, "--payment-ref-type", "ln.payment_hash", "--payment-ref", v1LnHash,
		"--received", "4500", "--receive-fee", "0", "--status", "settled", "--out", filepath.Join(t.TempDir(), "received.json"))
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1Intent), "--opening", writeJSON(t, v1Opening))
	out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"cancel","amount_minor":4500,"terms":{"item":"lamp","price_minor":4500,"currency":"USD"}}`))
	require.Equal(t, "pass", out["verdict"], "%v", out)
	// The refund rests on the cancel check by the check_id deal check printed.
	cancel := out["check_id"].(string)
	refundRef := strings.Repeat("71", 32)
	assert.Contains(t, v1Err(t, "settle", "--deal", h.dealID, "--check", cancel, "--sent", "--payment-ref-type", "ln.payment_hash", "--payment-ref", refundRef), "you do not owe",
		"without --reverses the seller does not owe the row")
	dealRun(t, "settle", "--deal", h.dealID, "--check", cancel, "--reverses", received["digest"].(string), "--sent", "--payment-ref-type", "ln.payment_hash", "--payment-ref", refundRef)
	refundFile := filepath.Join(t.TempDir(), "refund.json")
	dealRun(t, "settle", "--deal", h.dealID, "--check", cancel, "--reverses", received["digest"].(string), "--status", "settled", "--out", refundFile)
	out = dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"cancel","amount_minor":4500,"terms":{"item":"lamp","price_minor":4500,"currency":"USD"}}`))
	require.Equal(t, "pass", out["verdict"], "%v", out)
	again := v1Err(t, "settle", "--deal", h.dealID, "--check", out["check_id"].(string), "--reverses", received["digest"].(string), "--sent", "--payment-ref-type", "ln.payment_hash", "--payment-ref", strings.Repeat("72", 32))
	assert.Contains(t, again, "do not send it again")
	assert.Contains(t, again, "ask: 'Is this another refund of the same payment?' Record it only if they say yes")
	assert.NotContains(t, again, "--supersedes")
	assert.Contains(t, again, "observed "+settlementOf(t, refundFile)["observed_at"].(string)+".")
	assert.Regexp(t, `The refund on record: \$45,`, again)
	read, err := xdealv1.VerifyBook(readPush(t, refundFile).Record)
	require.NoError(t, err)
	body, _ := settleOf(read.Record)
	assert.Equal(t, xdealv1.LegPayer, body.Leg, "the seller refunding is the payer")
	acts := v1ActEvents(t, h.dealID)
	require.Len(t, acts, 1)
	assert.Equal(t, "cancel", acts[0].Event.Act.Action)
	assert.Empty(t, acts[0].Event.Act.Direction, "a seller's refund counts toward no buyer cap")

	h.buyer.act(t)
	base := []string{"settle", "--deal", h.dealID, "--reverses", paid["digest"].(string), "--payment-ref-type", "ln.payment_hash", "--payment-ref", refundRef, "--received", "4500", "--receive-fee", "0"}
	pending := dealRun(t, append(base, "--status", "pending", "--out", filepath.Join(t.TempDir(), "rp.json"))...)
	credits := func() int {
		n := 0
		for _, se := range v1ActEvents(t, h.dealID) {
			if se.Event.Act.Direction == "in" {
				n++
			}
		}
		return n
	}
	assert.Equal(t, 0, credits(), "a pending refund returns nothing yet")
	rs := dealRun(t, append(base, "--status", "settled", "--supersedes", pending["digest"].(string), "--out", filepath.Join(t.TempDir(), "rs.json"))...)
	assert.Equal(t, "Payment received: $45.", rs["say"], "a refund received is a payee leg too")
	assert.Equal(t, 1, credits(), "settled: the money comes back once")
	assert.Contains(t, v1Err(t, append(base, "--status", "settled", "--out", filepath.Join(t.TempDir(), "r2.json"))...), "already has a refund on record")
}

// The credit write fails after the refund leg is sealed: the same settle run
// again credits the refund once (actionstate#3174).
func TestARefundCreditSurvivesARerun(t *testing.T) {
	h, check := buyerChecked(t, v1LnHash)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	paid := dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", filepath.Join(t.TempDir(), "paid.json"))

	h.seller.act(t)
	received := dealRun(t, "settle", "--deal", h.dealID, "--payment-ref-type", "ln.payment_hash", "--payment-ref", v1LnHash,
		"--received", "4500", "--receive-fee", "0", "--status", "settled", "--out", filepath.Join(t.TempDir(), "received.json"))
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1Intent), "--opening", writeJSON(t, v1Opening))
	out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"cancel","amount_minor":4500,"terms":{"item":"lamp","price_minor":4500,"currency":"USD"}}`))
	require.Equal(t, "pass", out["verdict"], "%v", out)
	// The refund rests on the cancel check by the check_id deal check printed.
	cancel := out["check_id"].(string)
	refundRef := strings.Repeat("71", 32)
	assert.Contains(t, v1Err(t, "settle", "--deal", h.dealID, "--check", cancel, "--sent", "--payment-ref-type", "ln.payment_hash", "--payment-ref", refundRef), "you do not owe",
		"without --reverses the seller does not owe the row")
	dealRun(t, "settle", "--deal", h.dealID, "--check", cancel, "--reverses", received["digest"].(string), "--sent", "--payment-ref-type", "ln.payment_hash", "--payment-ref", refundRef)
	refundFile := filepath.Join(t.TempDir(), "refund.json")
	dealRun(t, "settle", "--deal", h.dealID, "--check", cancel, "--reverses", received["digest"].(string), "--status", "settled", "--out", refundFile)
	read, err := xdealv1.VerifyBook(readPush(t, refundFile).Record)
	require.NoError(t, err)
	body, _ := settleOf(read.Record)
	assert.Equal(t, xdealv1.LegPayer, body.Leg, "the seller refunding is the payer")
	acts := v1ActEvents(t, h.dealID)
	require.Len(t, acts, 1)
	assert.Equal(t, "cancel", acts[0].Event.Act.Action)
	assert.Empty(t, acts[0].Event.Act.Direction, "a seller's refund counts toward no buyer cap")

	h.buyer.act(t)
	base := []string{"settle", "--deal", h.dealID, "--reverses", paid["digest"].(string), "--payment-ref-type", "ln.payment_hash", "--payment-ref", refundRef, "--received", "4500", "--receive-fee", "0"}
	credits := func() int {
		n := 0
		for _, se := range v1ActEvents(t, h.dealID) {
			if se.Event.Act.Direction == "in" {
				n++
			}
		}
		return n
	}
	size := func() (n int) {
		withSession(t, func(s *dealSession) {
			d, err := s.v1DealOf(t.Context(), h.dealID)
			require.NoError(t, err)
			book, err := s.ownBookV1(t.Context(), d)
			require.NoError(t, err)
			n = len(book)
		})
		return n
	}
	before := size()
	p := dealProfile(t)
	db, _, err := cli.SqliteConnection(p)
	require.NoError(t, err)
	defer db.Close()
	// The step after the leg (the credit) fails.
	_, err = db.Exec(`CREATE TRIGGER no_credit BEFORE INSERT ON deal_v1_events WHEN NEW.kind = 'act' BEGIN SELECT RAISE(ABORT, 'crash before the credit'); END`)
	require.NoError(t, err)
	args := append(base, "--status", "settled", "--out", filepath.Join(t.TempDir(), "rs.json"))
	first := v1Err(t, args...)
	require.Contains(t, first, "crash before the credit")
	require.Equal(t, 0, credits())
	require.Equal(t, before+1, size(), "the leg is in the book, only its credit is missing")
	_, err = db.Exec(`DROP TRIGGER no_credit`)
	require.NoError(t, err)
	out2, err := invoke(t, "", append([]string{"--profile", "deal", "deal"}, args...)...)
	require.NoError(t, err, out2)
	assert.Equal(t, 1, credits(), "the rerun credits the refund")
	assert.Equal(t, before+1, size(), "and no second leg")
}

// buyerCheckedFor is buyerChecked on an offer of the deal's choosing, paying
// amount under paymentRef with an intent that allows it.
func buyerCheckedFor(t *testing.T, offer func(string) string, amount int, paymentRef string) (*handshakeV1, string) {
	t.Helper()
	h := agreedBoth(t, offer)
	h.buyer.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"buy the lamp, at most 70 dollars","max_total_minor":7000}`), "--opening", writeJSON(t, v1Opening))
	in := fmt.Sprintf(`{"action":"pay","amount_minor":%d,"authorized_max_minor":%d,"terms":{"item":"lamp","price_minor":%d,"currency":"USD"},"payment_ref":%q}`, amount, amount, amount, paymentRef)
	out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, in))
	require.Equal(t, "pass", out["verdict"], "%v", out)
	var check string
	withSession(t, func(s *dealSession) {
		journal, err := s.v1DealJournal(t.Context(), h.dealID)
		require.NoError(t, err)
		check = checkDigest(t, journal)
	})
	return h, check
}

// The legs both sides seal with deal settle join in the library's payment
// check under the offer's terms leg and pass.
func TestBothSidesLegsPassThePaymentCheck(t *testing.T) {
	h, check := buyerCheckedFor(t, paymentOffer, 6000, v1LnHash)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	payer := filepath.Join(t.TempDir(), "payer.json")
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--statement", "paid_as_agreed=met", "--out", payer)
	h.seller.act(t)
	dealRun(t, "receive", payer)
	payee := filepath.Join(t.TempDir(), "payee.json")
	dealRun(t, "settle", "--deal", h.dealID, "--payment-ref-type", "ln.payment_hash", "--payment-ref", v1LnHash,
		"--received", "6000", "--receive-fee", "0", "--status", "settled", "--statement", "paid_as_agreed=met", "--out", payee)
	offer, err := os.ReadFile(h.offerFile)
	require.NoError(t, err)
	res, err := xdealv1.PaymentCheck(xdealv1.PaymentInput{Offer: offer, OfferDigest: h.offer, AcceptorKey: h.seller.party.signer, Row: "paid_as_agreed",
		Legs: [][]byte{readPush(t, payer).Record, readPush(t, payee).Record}})
	require.NoError(t, err)
	assert.Equal(t, xdealv1.PaymentPass, res.Check, "%+v", res)
}

// On x402 the leg carries the rail's transaction: --status without it is
// refused rather than sealing the check's nonce as the transaction; a re-run
// with other inputs, another network or another --reverses is refused.
func TestAnAnsweredPaymentIsBoundToItsSend(t *testing.T) {
	nonce := strings.Repeat("0f", 32)
	h, check := buyerChecked(t, nonce)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "x402.transaction", "--payment-ref-network", "base")
	file := filepath.Join(t.TempDir(), "leg.json")
	assert.Contains(t, v1Err(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", file), "--payment-ref is required")
	tx := "0x" + strings.Repeat("9a", 32)
	assert.Contains(t, v1Err(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--payment-ref", tx, "--payment-ref-network", "ethereum", "--out", file), "sent with network base")
	assert.Contains(t, v1Err(t, "settle", "--deal", h.dealID, "--check", check, "--reverses", strings.Repeat("aa", 32), "--status", "settled", "--payment-ref", tx, "--out", file), "--reverses must name")
	args := []string{"settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--payment-ref", tx, "--out", file}
	first := dealRun(t, args...)
	assert.Equal(t, first["digest"], dealRun(t, args...)["digest"], "the same inputs rewrite the file")
	assert.Contains(t, v1Err(t, "settle", "--deal", h.dealID, "--check", check, "--status", "failed", "--payment-ref", tx, "--out", file), "already sealed")
	assert.Contains(t, v1Err(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "x402.transaction", "--payment-ref-network", "base"), "is used")
}

// A send the authorization refuses (a paused check with no approval) seals
// nothing and counts nothing.
func TestARefusedSendSealsNothing(t *testing.T) {
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"pay","amount_minor":9000,"authorized_max_minor":9000,"terms":{"item":"lamp","price_minor":9000,"currency":"USD"},"payment_ref":"`+v1LnHash+`"}`))
	require.NotEqual(t, "pass", out["verdict"], "over the intent's cap: %v", out)
	var check string
	withSession(t, func(s *dealSession) {
		journal, err := s.v1DealJournal(t.Context(), h.dealID)
		require.NoError(t, err)
		check = checkDigest(t, journal)
	})
	assert.Contains(t, v1Err(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash"), "not authorized")
	assert.Nil(t, sendRow(t, h.dealID, check))
	assert.Empty(t, v1ActEvents(t, h.dealID))
}

// A run stopped after the payer leg is sealed and before its send is closed is
// finished by the next command, and the same --status rewrites the leg.
func TestALegSealedBeforeItsSendClosedIsFinished(t *testing.T) {
	h, check := buyerChecked(t, v1LnHash)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	file := filepath.Join(t.TempDir(), "leg.json")
	args := []string{"settle", "--deal", h.dealID, "--check", check, "--status", "failed", "--out", file}
	first := dealRun(t, args...)
	// The state a run leaves that stopped between sealing the leg and closing
	// its send (package deal's writer is where the stop happens; its own
	// test, TestAPayerLegSealedBeforeAStopIsFinished, stops it there).
	stopBeforeClosing(t, h.dealID, check)
	require.Empty(t, sendRow(t, h.dealID, check).Leg, "the run stopped before closing")
	out := dealRun(t, args...)
	assert.Equal(t, first["digest"], out["digest"], "the same leg")
	assert.Equal(t, out["digest"], sendRow(t, h.dealID, check).Leg, "closed by reconciliation")
	acts := v1ActEvents(t, h.dealID)
	require.Len(t, acts, 1)
	assert.Nil(t, acts[0].Event.Act.AmountMinor, "the failed payment counts no spend")
}

// stopBeforeClosing puts a closed send back as a run leaves it that stopped
// after sealing its payer leg: open, its act event still counting the
// amount.
func stopBeforeClosing(t *testing.T, dealID, check string) {
	t.Helper()
	send := sendRow(t, dealID, check)
	withSession(t, func(s *dealSession) {
		var local string
		require.NoError(t, s.db.QueryRowContext(t.Context(), `SELECT local FROM deal_v1_events WHERE deal_id=? AND n=?`, dealID, send.N).Scan(&local))
		var ev dealEvent
		require.NoError(t, json.Unmarshal([]byte(local), &ev))
		amount := send.AmountMinor
		ev.Act.AmountMinor, ev.Act.Direction = &amount, "out"
		b, err := json.Marshal(ev)
		require.NoError(t, err)
		_, err = s.db.ExecContext(t.Context(), `UPDATE deal_v1_events SET local=? WHERE deal_id=? AND n=?`, string(b), dealID, send.N)
		require.NoError(t, err)
		_, err = s.db.ExecContext(t.Context(), `UPDATE deal_v1_sends SET leg_digest='' WHERE deal_id=? AND check_digest=?`, dealID, check)
		require.NoError(t, err)
	})
}

// Refund edges: a failed payment cannot be refunded; a failed refund leaves
// the leg free for a new one; two refunds of one leg cannot be in flight at
// once; the money returned is what was received, net of the fee.
func TestRefundEdges(t *testing.T) {
	h, check := buyerChecked(t, v1LnHash)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	paid := dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", filepath.Join(t.TempDir(), "paid.json"))

	h.seller.act(t)
	received := dealRun(t, "settle", "--deal", h.dealID, "--payment-ref-type", "ln.payment_hash", "--payment-ref", v1LnHash,
		"--received", "4500", "--receive-fee", "0", "--status", "settled", "--out", filepath.Join(t.TempDir(), "received.json"))["digest"].(string)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1Intent), "--opening", writeJSON(t, v1Opening))
	cancelCheck := func() string {
		out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"cancel","amount_minor":4500,"terms":{"item":"lamp","price_minor":4500,"currency":"USD"}}`))
		require.Equal(t, "pass", out["verdict"], "%v", out)
		var d string
		withSession(t, func(s *dealSession) {
			journal, err := s.v1DealJournal(t.Context(), h.dealID)
			require.NoError(t, err)
			d = checkDigest(t, journal)
		})
		return d
	}
	refund := func(check, ref string) []string {
		return []string{"settle", "--deal", h.dealID, "--check", check, "--reverses", received, "--payment-ref-type", "ln.payment_hash", "--payment-ref", ref}
	}
	first := cancelCheck()
	dealRun(t, append(refund(first, strings.Repeat("71", 32)), "--sent")...)
	second := cancelCheck()
	assert.Contains(t, v1Err(t, append(refund(second, strings.Repeat("72", 32)), "--sent")...), "already refunded", "one refund of a leg in flight at a time")
	failedFile := filepath.Join(t.TempDir(), "rf.json")
	dealRun(t, "settle", "--deal", h.dealID, "--check", first, "--reverses", received, "--status", "failed", "--out", failedFile)
	again := dealRun(t, "settle", "--deal", h.dealID, "--check", first, "--reverses", received, "--status", "failed", "--out", failedFile)
	assert.NotEmpty(t, again["digest"], "a refund's re-run rewrites its file")
	dealRun(t, append(refund(second, strings.Repeat("72", 32)), "--sent")...)

	h.buyer.act(t)
	base := []string{"settle", "--deal", h.dealID, "--reverses", paid["digest"].(string), "--payment-ref-type", "ln.payment_hash", "--payment-ref", strings.Repeat("72", 32), "--received", "4470", "--receive-fee", "30", "--status", "settled"}
	rf := filepath.Join(t.TempDir(), "rr.json")
	dealRun(t, append(base, "--out", rf)...)
	dealRun(t, append(base, "--out", rf)...)
	var credit *int64
	n := 0
	for _, se := range v1ActEvents(t, h.dealID) {
		if se.Event.Act.Direction == "in" {
			credit, n = se.Event.Act.AmountMinor, n+1
		}
	}
	require.Equal(t, 1, n, "a re-run credits nothing more")
	assert.Equal(t, int64(4470), *credit, "what came back, net of the fee")
}

// A failed payment moved no money: it cannot be refunded.
func TestAFailedPaymentCannotBeRefunded(t *testing.T) {
	h, check := buyerChecked(t, v1LnHash)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	failed := dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "failed", "--out", filepath.Join(t.TempDir(), "f.json"))
	assert.Contains(t, v1Err(t, "settle", "--deal", h.dealID, "--reverses", failed["digest"].(string), "--payment-ref-type", "ln.payment_hash", "--payment-ref", v1LnHash,
		"--received", "4500", "--receive-fee", "0", "--status", "settled", "--out", filepath.Join(t.TempDir(), "r.json")), "nothing to refund")
}

// sellerCancelChecks is the seller acting on h's deal with its intent, and a
// way to seal a passing cancel check of 4500 USD.
func sellerCancelChecks(t *testing.T, h *handshakeV1) func() string {
	t.Helper()
	h.seller.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1Intent), "--opening", writeJSON(t, v1Opening))
	return func() string {
		out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"cancel","amount_minor":4500,"terms":{"item":"lamp","price_minor":4500,"currency":"USD"}}`))
		require.Equal(t, "pass", out["verdict"], "%v", out)
		var d string
		withSession(t, func(s *dealSession) {
			journal, err := s.v1DealJournal(t.Context(), h.dealID)
			require.NoError(t, err)
			d = checkDigest(t, journal)
		})
		return d
	}
}

func payeeLeg(t *testing.T, h *handshakeV1, status string, extra ...string) string {
	t.Helper()
	args := append([]string{"settle", "--deal", h.dealID, "--payment-ref-type", "ln.payment_hash", "--payment-ref", v1LnHash,
		"--received", "4500", "--receive-fee", "0", "--status", status, "--out", filepath.Join(t.TempDir(), status+".json")}, extra...)
	return dealRun(t, args...)["digest"].(string)
}

// A payee leg is one payment's observations: a refund reads the latest one,
// and a refund of any observation counts for the whole payment.
func TestARefundReadsTheLatestObservation(t *testing.T) {
	h := agreedBoth(t, offerTo)
	cancel := sellerCancelChecks(t, h)
	pending := payeeLeg(t, h, "pending")
	payeeLeg(t, h, "failed", "--supersedes", pending)
	refund := func(check, target, ref string) []string {
		return []string{"settle", "--deal", h.dealID, "--check", check, "--reverses", target, "--payment-ref-type", "ln.payment_hash", "--payment-ref", ref, "--sent"}
	}
	assert.Contains(t, v1Err(t, refund(cancel(), pending, strings.Repeat("71", 32))...), "nothing to refund", "the payment failed at its latest observation")

	h2 := agreedBoth(t, offerTo)
	cancel2 := sellerCancelChecks(t, h2)
	p2 := payeeLeg(t, h2, "pending")
	s2 := payeeLeg(t, h2, "settled", "--supersedes", p2)
	h = h2
	dealRun(t, refund(cancel2(), s2, strings.Repeat("71", 32))...)
	assert.Contains(t, v1Err(t, refund(cancel2(), p2, strings.Repeat("72", 32))...), "already refunded", "one payment, one refund")
}

// The buyer's refund received that failed at its latest observation leaves the
// payment free for the next refund received.
func TestAFailedRefundReceivedFreesThePayment(t *testing.T) {
	h, check := buyerChecked(t, v1LnHash)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	paid := dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", filepath.Join(t.TempDir(), "paid.json"))["digest"].(string)
	base := []string{"settle", "--deal", h.dealID, "--reverses", paid, "--payment-ref-type", "ln.payment_hash", "--payment-ref", strings.Repeat("71", 32), "--received", "4500", "--receive-fee", "0"}
	p := dealRun(t, append(base, "--status", "pending", "--out", filepath.Join(t.TempDir(), "p.json"))...)["digest"].(string)
	dealRun(t, append(base, "--status", "failed", "--supersedes", p, "--out", filepath.Join(t.TempDir(), "f.json"))...)
	again := []string{"settle", "--deal", h.dealID, "--reverses", paid, "--payment-ref-type", "ln.payment_hash", "--payment-ref", strings.Repeat("72", 32), "--received", "4500", "--receive-fee", "0", "--status", "settled", "--out", filepath.Join(t.TempDir(), "s.json")}
	dealRun(t, again...)
}

// A qualifier flag the send did not bind is refused even when its value is
// another qualifier's; an x402 refund records the rail's transaction when it
// answers.
func TestQualifiersAndAnX402Refund(t *testing.T) {
	nonce := strings.Repeat("0f", 32)
	h, check := buyerChecked(t, nonce)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "x402.transaction", "--payment-ref-network", "base")
	tx := "0x" + strings.Repeat("9a", 32)
	assert.Contains(t, v1Err(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--payment-ref", tx, "--payment-ref-network", "base", "--payment-ref-method", "base", "--out", filepath.Join(t.TempDir(), "x.json")), "sent with method")
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--payment-ref", tx, "--out", filepath.Join(t.TempDir(), "paid.json"))

	cancel := sellerCancelChecks(t, h)
	received := dealRun(t, "settle", "--deal", h.dealID, "--payment-ref-type", "x402.transaction", "--payment-ref", tx, "--payment-ref-network", "base",
		"--received", "4500", "--receive-fee", "0", "--status", "settled", "--out", filepath.Join(t.TempDir(), "rcv.json"))["digest"].(string)
	c := cancel()
	dealRun(t, "settle", "--deal", h.dealID, "--check", c, "--reverses", received, "--payment-ref-type", "x402.transaction", "--payment-ref", "pending-authorization", "--payment-ref-network", "base", "--sent")
	file := filepath.Join(t.TempDir(), "refund.json")
	assert.Contains(t, v1Err(t, "settle", "--deal", h.dealID, "--check", c, "--reverses", received, "--status", "settled", "--out", file), "--payment-ref is required",
		"an x402 refund's transaction comes back with the rail's answer")
	refundTx := "0x" + strings.Repeat("5b", 32)
	dealRun(t, "settle", "--deal", h.dealID, "--check", c, "--reverses", received, "--status", "settled", "--payment-ref", refundTx, "--out", file)
	assert.Equal(t, map[string]any{"type": "x402.transaction", "value": refundTx, "network": "base"}, settlementOf(t, file)["payment_ref"])
}

// The rules history reconciles every v1 deal first: a failed leg sealed before
// its send closed stops counting, and a deal that cannot be reconciled marks
// the history incomplete instead of failing it.
func TestTheRulesHistoryReconcilesEveryDeal(t *testing.T) {
	h, check := buyerChecked(t, v1LnHash)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "failed", "--out", filepath.Join(t.TempDir(), "f.json"))
	stopBeforeClosing(t, h.dealID, check)
	withSession(t, func(s *dealSession) {
		history, scope, err := s.rulesHistory(t.Context())
		require.NoError(t, err)
		assert.True(t, scope.Complete)
		raw, err := json.Marshal(history)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), `"amount_minor":4500`, "the failed payment no longer counts")
		_, err = s.db.ExecContext(t.Context(), `DELETE FROM deal_v1_sends WHERE deal_id=?`, h.dealID)
		require.NoError(t, err)
		_, scope, err = s.rulesHistory(t.Context())
		require.NoError(t, err, "one broken deal does not fail the history")
		assert.False(t, scope.Complete)
	})
}

// A later observation names the latest one of its payment: a fork is refused,
// and a payment whose latest observations include one that did not fail
// stays taken.
func TestAPayeeChainDoesNotFork(t *testing.T) {
	h := agreedBoth(t, offerTo)
	cancel := sellerCancelChecks(t, h)
	p := payeeLeg(t, h, "pending")
	sFile := filepath.Join(t.TempDir(), "s.json")
	sArgs := []string{"settle", "--deal", h.dealID, "--payment-ref-type", "ln.payment_hash", "--payment-ref", v1LnHash,
		"--received", "4500", "--receive-fee", "0", "--status", "settled", "--supersedes", p, "--out", sFile}
	s := dealRun(t, sArgs...)["digest"].(string)
	assert.Equal(t, s, dealRun(t, sArgs...)["digest"], "a later observation's re-run rewrites its file")
	assert.Contains(t, v1Err(t, "settle", "--deal", h.dealID, "--payment-ref-type", "ln.payment_hash", "--payment-ref", v1LnHash,
		"--received", "4500", "--receive-fee", "0", "--status", "failed", "--supersedes", p, "--out", filepath.Join(t.TempDir(), "fork.json")), "already superseded")
	dealRun(t, "settle", "--deal", h.dealID, "--check", cancel(), "--reverses", s, "--payment-ref-type", "ln.payment_hash", "--payment-ref", strings.Repeat("71", 32), "--sent")
}

// A deal whose local events cannot be read is left out of the rules history,
// which is then incomplete, and another deal's check still runs.
func TestACorruptDealDoesNotStopTheHistory(t *testing.T) {
	h, check := buyerChecked(t, v1LnHash)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	withSession(t, func(s *dealSession) {
		_, err := s.db.ExecContext(t.Context(), `UPDATE deal_v1_events SET local='{' WHERE deal_id=? AND n=1`, h.dealID)
		require.NoError(t, err)
		_, scope, err := s.rulesHistory(t.Context())
		require.NoError(t, err)
		assert.False(t, scope.Complete)
	})
}

// A seller's cancel that states a cancellation fee does not say who bears
// it, so no refund amount is picked for it: deal settle refuses, and says
// why (Sherlock2 on #742; #743).
func TestARefundOnACancelWithAFeeIsNotBuilt(t *testing.T) {
	h, check := buyerChecked(t, v1LnHash)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", filepath.Join(t.TempDir(), "paid.json"))

	h.seller.act(t)
	received := dealRun(t, "settle", "--deal", h.dealID, "--payment-ref-type", "ln.payment_hash", "--payment-ref", v1LnHash,
		"--received", "4500", "--receive-fee", "0", "--status", "settled", "--out", filepath.Join(t.TempDir(), "received.json"))
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1Intent), "--opening", writeJSON(t, v1Opening))
	out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"cancel","amount_minor":4500,"fee_minor":500,"terms":{"item":"lamp","price_minor":4500,"currency":"USD"}}`))
	require.Equal(t, "pass", out["verdict"], "%v", out)
	var cancel string
	withSession(t, func(s *dealSession) {
		journal, err := s.v1DealJournal(t.Context(), h.dealID)
		require.NoError(t, err)
		cancel = checkDigest(t, journal)
		st, err := s.dealStore(t.Context())
		require.NoError(t, err)
		cb, err := st.CheckRecord(t.Context(), h.dealID, cancel)
		require.NoError(t, err)
		require.Nil(t, cb.AmountMinor, "a seller's cancel records its amount as cancelled_amount_minor")
		require.NotNil(t, cb.FeeMinor)
	})
	msg := v1Err(t, "settle", "--deal", h.dealID, "--check", cancel, "--reverses", received["digest"].(string), "--sent", "--payment-ref-type", "ln.payment_hash", "--payment-ref", strings.Repeat("71", 32))
	assert.Contains(t, msg, "does not say who bears it")
	assert.Contains(t, msg, "evidencebook#743")

	// A refund sent before the rule still completes, with the amount its
	// send recorded, and the user is told that amount is not checked. The
	// guard is package deal's since #899 phase 3, so the send that predates
	// it is stored here as such a run left it: open, on the fee-bearing
	// check, reversing the leg received.
	withSession(t, func(s *dealSession) {
		var n int64
		require.NoError(t, s.db.QueryRowContext(t.Context(), `SELECT max(n) FROM deal_v1_events WHERE deal_id=?`, h.dealID).Scan(&n))
		ref := strings.Repeat("71", 32)
		_, err := s.db.ExecContext(t.Context(), `INSERT INTO deal_v1_sends (deal_id, check_digest, event_n, amount_minor, currency, ref_type, ref_value, ref_json, reverses) VALUES (?, ?, ?, 4500, 'USD', 'ln.payment_hash', ?, ?, ?)`,
			h.dealID, cancel, n, ref, `{"type":"ln.payment_hash","value":"`+ref+`"}`, received["digest"].(string))
		require.NoError(t, err)
	})
	refundFile := filepath.Join(t.TempDir(), "refund.json")
	args := []string{"--profile", "deal", "deal", "settle", "--deal", h.dealID, "--check", cancel, "--reverses", received["digest"].(string), "--status", "settled", "--out", refundFile}
	stdout, stderr := invokeSplit(t, args...)
	assert.Contains(t, stdout, "settled")
	assert.Contains(t, stderr, "is not checked (evidencebook#743)")
	_, err := os.Stat(refundFile)
	require.NoError(t, err, "the in-flight refund completed")
	again, _ := invokeSplit(t, args...)
	var first, second map[string]any
	require.NoError(t, json.Unmarshal([]byte(stdout), &first))
	require.NoError(t, json.Unmarshal([]byte(again), &second))
	assert.Equal(t, first["digest"], second["digest"], "the same refund leg, written again")
}

// A person copies the check_id `deal check` printed: deal settle takes it,
// as it takes the check's record digest, and both name the same check.
func TestSettleTakesTheCheckIDDealCheckPrinted(t *testing.T) {
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+v1LnHash+`"`)))
	require.Equal(t, "pass", out["verdict"], "%v", out)
	checkID := out["check_id"].(string)
	var digest string
	withSession(t, func(s *dealSession) {
		journal, err := s.v1DealJournal(t.Context(), h.dealID)
		require.NoError(t, err)
		digest = checkDigest(t, journal)
		resolved, err := s.resolveV1Check(t.Context(), h.dealID, checkID)
		require.NoError(t, err)
		assert.Equal(t, digest, resolved, "the check id resolves to the check's record digest")
	})
	require.NotEqual(t, digest, checkID, "the printed id is not the digest, which is why it must be resolved")
	sent := dealRun(t, "settle", "--deal", h.dealID, "--check", checkID, "--sent", "--payment-ref-type", "ln.payment_hash")
	assert.Equal(t, digest, sent["check"], "the printed id was resolved to the check's digest")
	settled := dealRun(t, "settle", "--deal", h.dealID, "--check", digest, "--status", "settled", "--out", filepath.Join(t.TempDir(), "paid.json"))
	assert.Equal(t, "settled", settled["status"], "the digest and the id name the same send")
}

// Each check id names its own check: with two checks on a deal, each resolves
// to its own record; another deal's check id, or any other value, passes
// through and is refused as no check of this deal, with nothing sent.
func TestACheckIDNamesItsOwnCheckOnly(t *testing.T) {
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	first := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+v1LnHash+`"`)))["check_id"].(string)
	second := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+strings.Repeat("cd", 32)+`"`)))["check_id"].(string)
	withSession(t, func(s *dealSession) {
		a, err := s.resolveV1Check(t.Context(), h.dealID, first)
		require.NoError(t, err)
		b, err := s.resolveV1Check(t.Context(), h.dealID, second)
		require.NoError(t, err)
		assert.NotEqual(t, a, b)
		for _, d := range []string{a, b} {
			_, err := s.checkRecord(t.Context(), h.dealID, d)
			require.NoError(t, err, "each resolves to a check record of the deal")
		}
	})

	other := agreedBoth(t, offerTo)
	other.buyer.act(t)
	dealRun(t, "note", "--deal", other.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	foreign := dealRun(t, "check", "--deal", other.dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+v1LnHash+`"`)))["check_id"].(string)
	h.buyer.act(t)
	assert.Contains(t, v1Err(t, "settle", "--deal", h.dealID, "--check", foreign, "--sent", "--payment-ref-type", "ln.payment_hash"), "is not a check of deal "+h.dealID)
	var n int
	require.NoError(t, v1DB(t).QueryRow(`SELECT COUNT(*) FROM deal_v1_sends WHERE deal_id=?`, h.dealID).Scan(&n))
	assert.Zero(t, n, "nothing sent")
}

// On a store that holds no x-deal-v1 deal, --check names a v0 deal's check:
// the refusal is the input error it was, not a missing table.
func TestACheckIDOnAV0DealIsRefusedAsBefore(t *testing.T) {
	dealFixture(t)
	id := retailDeal(t)
	msg := v1Err(t, "settle", "--deal", id, "--check", strings.Repeat("ab", 32), "--sent", "--payment-ref-type", "ln.payment_hash")
	assert.NotContains(t, msg, "no such table")
	assert.Contains(t, msg, "x-deal-v1")
}

// legBody is the settle record body a pushed leg carries, as written.
func legBody(t *testing.T, file string) map[string]any {
	t.Helper()
	read, err := xdealv1.VerifyBook(readPush(t, file).Record)
	require.NoError(t, err)
	raw, err := json.Marshal(read.Record.Body)
	require.NoError(t, err)
	var body map[string]any
	require.NoError(t, json.Unmarshal(raw, &body))
	return body
}

// --rail seals the rail the run used on the signed settle record (#1185): on a
// payer leg when the rail answers, never on the send; a payer leg given none
// seals none; the other side counts the leg with its rail.
func TestAPaymentSealsItsRail(t *testing.T) {
	h, check := buyerChecked(t, v1LnHash)
	assert.Contains(t, v1Err(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash", "--rail", "simulated"),
		"--rail is sealed on the leg: give it with --status")
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")

	file := filepath.Join(t.TempDir(), "leg.json")
	for _, bad := range []string{"Simulated", "test money", "1ln"} {
		assert.Contains(t, v1Err(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--rail", bad, "--out", file),
			"--rail is a lowercase token", bad)
	}
	out := dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--rail", "simulated", "--out", file)
	body := legBody(t, file)
	assert.Equal(t, "simulated", body["rail"])
	assert.Equal(t, "payer", body["leg"])
	assert.Equal(t, out["digest"], dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--rail", "simulated", "--out", file)["digest"])
	assert.Contains(t, v1Err(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", filepath.Join(t.TempDir(), "other.json")),
		"already sealed as leg", "a payment sealed under a rail is not sealed again under none")

	h.seller.act(t)
	assert.Equal(t, "kept, and counted", dealRun(t, "receive", file)["record"])
}

// A leg given no --rail says nothing about one, and a real rail id is kept as
// given on what the seller received.
func TestALegWithNoRailSaysNothingAndARealRailIsKept(t *testing.T) {
	h, check := buyerChecked(t, v1LnHash)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	file := filepath.Join(t.TempDir(), "leg.json")
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", file)
	assert.NotContains(t, legBody(t, file), "rail", "an unknown rail is absent, not empty")

	h2 := agreedBoth(t, offerTo)
	h2.seller.act(t)
	pending := filepath.Join(t.TempDir(), "pending.json")
	dealRun(t, "settle", "--deal", h2.dealID, "--payment-ref-type", "ln.payment_hash", "--payment-ref", v1LnHash,
		"--received", "4470", "--receive-fee", "30", "--status", "pending", "--rail", "lightning", "--out", pending)
	assert.Equal(t, "lightning", legBody(t, pending)["rail"])
}

// The rail rides the signed settle record into the deal's report bundle: a
// bundle from `deal report --bundle` on a payment made on the simulated rail
// carries the settle record's payload with its body's `rail` "simulated", and
// one on a payment whose run gave no rail carries none (#1185).
func TestTheRailIsInTheReportBundle(t *testing.T) {
	payerRail := func(rail ...string) (string, bool) {
		h, check := buyerChecked(t, v1LnHash)
		dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
		args := append([]string{"settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", filepath.Join(t.TempDir(), "leg.json")}, rail...)
		dealRun(t, args...)
		clockAt(t, cli.Clock().Add(72*time.Hour))
		require.Equal(t, "ticked", dealRun(t, "tick")["state"])
		file := filepath.Join(t.TempDir(), "bundle.json")
		dealRun(t, "report", "--deal", h.dealID, "--bundle", file)
		value := v1BundleOf(t, file)
		payloads, _ := value["extensions"].(map[string]interface{})["evidencebook/payloads"].(map[string]interface{})
		for _, enc := range payloads {
			raw, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(enc.(string), "="))
			require.NoError(t, err)
			var p struct {
				Body map[string]any `json:"body"`
			}
			require.NoError(t, json.Unmarshal(raw, &p))
			if p.Body["leg"] == "payer" {
				got, ok := p.Body["rail"].(string)
				return got, ok
			}
		}
		t.Fatal("the bundle carries no payer settle record")
		return "", false
	}
	got, ok := payerRail("--rail", "simulated")
	assert.True(t, ok)
	assert.Equal(t, "simulated", got)
	_, ok = payerRail()
	assert.False(t, ok, "a leg given no rail carries none")
}

// syntheticLightning is a made-up Lightning payment received: the preimage
// (drawn from a label, written to a file at run time, never in this
// repository), the hash it opens and a node id.
func syntheticLightning(t *testing.T, label string) (preimage, hash, node, file string) {
	t.Helper()
	seed := sha256.Sum256([]byte("eb-1347 synthetic preimage " + label))
	h := sha256.Sum256(seed[:])
	preimage, hash = hex.EncodeToString(seed[:]), hex.EncodeToString(h[:])
	node = "02" + strings.Repeat("ab", 32)
	file = filepath.Join(t.TempDir(), "preimage")
	require.NoError(t, os.WriteFile(file, []byte(preimage+"\n"), 0o600))
	return preimage, hash, node, file
}

func lnReceived(h *handshakeV1, hash string, extra ...string) []string {
	return append([]string{"settle", "--deal", h.dealID, "--payment-ref-type", "ln.payment_hash", "--payment-ref", hash,
		"--received", "4470", "--receive-fee", "30", "--status", "settled", "--rail", "lightning"}, extra...)
}

// evidenceWith counts the seller's journal evidence records that carry preimage.
func evidenceWith(t *testing.T, dealID, preimage string) int {
	t.Helper()
	n := 0
	withSession(t, func(s *dealSession) {
		journal, err := s.v1DealJournal(t.Context(), dealID)
		require.NoError(t, err)
		for _, r := range journal {
			if e, ok := r.Body.(*dealprofile.EvidenceBody); ok && e.Preimage == preimage {
				n++
				assert.Equal(t, "lightning_wallet", e.Source)
				require.NotNil(t, e.ReceivedTo)
				assert.NotContains(t, e.ReceivedTo.Payee, "abab", "only the per-deal fingerprint of the node id is sealed")
			}
		}
	})
	return n
}

// The payee's Lightning settle seals the preimage as evidence in the
// holder's journal and nowhere that travels: not the file written to --out,
// not the command's own output, not the report bundle, not the withheld
// bundle a countersigner is given. The counterparty still counts the leg.
func TestAV1PayeeLightningSettleSealsThePreimageInTheJournalOnly(t *testing.T) {
	h := agreedBoth(t, offerTo)
	h.seller.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1Intent), "--opening", writeJSON(t, v1Opening))
	preimage, hash, node, pfile := syntheticLightning(t, "sale")
	leg := filepath.Join(t.TempDir(), "leg.json")
	stdout, err := invoke(t, "", append([]string{"--profile", "deal", "deal"}, lnReceived(h, hash, "--preimage-file", pfile, "--received-to", node, "--out", leg)...)...)
	require.NoError(t, err, stdout)

	assert.Equal(t, 1, evidenceWith(t, h.dealID, preimage), "the proof is sealed in the holder's journal")
	assert.NotContains(t, stdout, preimage, "the command's own output")
	assert.NotContains(t, string(mustRead(t, leg)), preimage, "the file written to --out")

	// The same flags seal nothing new.
	again := dealRun(t, lnReceived(h, hash, "--preimage-file", pfile, "--received-to", node, "--out", leg)...)
	assert.Equal(t, 1, evidenceWith(t, h.dealID, preimage))
	assert.NotEmpty(t, again["digest"])

	// The other side accepts the shared leg.
	h.buyer.act(t)
	assert.Equal(t, "kept, and counted", dealRun(t, "receive", leg)["record"])

	// No bundle the seller makes carries it: the report bundle and the
	// withheld one a countersigner takes.
	h.seller.act(t)
	clockAt(t, cli.Clock().Add(72*time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	for name, extra := range map[string][]string{"report bundle": nil, "withheld bundle": {"--withheld"}} {
		file := filepath.Join(t.TempDir(), "bundle.json")
		dealRun(t, append([]string{"report", "--deal", h.dealID, "--bundle", file}, extra...)...)
		assert.NotContains(t, string(mustRead(t, file)), preimage, name)
		decoded := payloadsDecoded(t, file)
		if name == "report bundle" {
			// The check has something to look at: the bundle carries the
			// settle record's payload, and it holds no preimage.
			require.NotEmpty(t, decoded)
			assert.True(t, slices.ContainsFunc(decoded, func(p string) bool { return strings.Contains(p, `"leg":"payee"`) }), "the payee leg is in the report bundle")
		} else {
			assert.Empty(t, decoded, "the withheld form carries no payloads")
		}
		for _, p := range decoded {
			assert.NotContains(t, p, preimage, name+"'s payloads, decoded")
		}
	}
}

// payloadsDecoded is a bundle's record payloads, base64url decoded; none when
// the bundle carries no payloads extension (the withheld form).
func payloadsDecoded(t *testing.T, file string) []string {
	t.Helper()
	var value map[string]interface{}
	require.NoError(t, json.Unmarshal(mustRead(t, file), &value))
	extensions, _ := value["extensions"].(map[string]interface{})
	payloads, _ := extensions["evidencebook/payloads"].(map[string]interface{})
	var out []string
	for _, enc := range payloads {
		raw, err := base64.RawURLEncoding.DecodeString(enc.(string))
		require.NoError(t, err)
		out = append(out, string(raw))
	}
	return out
}

func TestAV1PayeeLightningSettleWithAWrongPreimageSealsNothing(t *testing.T) {
	h := agreedBoth(t, offerTo)
	h.seller.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1Intent), "--opening", writeJSON(t, v1Opening))
	_, hash, node, _ := syntheticLightning(t, "paid")
	wrong, _, _, wrongFile := syntheticLightning(t, "someone else's")
	leg := filepath.Join(t.TempDir(), "leg.json")
	msg := v1Err(t, lnReceived(h, hash, "--preimage-file", wrongFile, "--received-to", node, "--out", leg)...)
	assert.Contains(t, msg, "is not this payment's")
	assert.NoFileExists(t, leg, "no file to send")
	assert.Zero(t, evidenceWith(t, h.dealID, wrong), "no evidence record")
	assert.Equal(t, 1, dealBookLen(t, h.dealID), "no leg was sealed: the book holds the agreement only")

	// Nothing was sealed, so the right proof seals the leg as a new one.
	_, _, _, rightFile := syntheticLightning(t, "paid")
	out := dealRun(t, lnReceived(h, hash, "--preimage-file", rightFile, "--received-to", node, "--out", leg)...)
	assert.EqualValues(t, 2, out["seq"])
	assert.Equal(t, 2, dealBookLen(t, h.dealID))
}

// dealBookLen is the number of records in the acting holder's deal book.
func dealBookLen(t *testing.T, dealID string) int {
	t.Helper()
	n := 0
	withSession(t, func(s *dealSession) {
		_, _, book, err := s.v1ActSession(t.Context(), dealID)
		require.NoError(t, err)
		n = len(book)
	})
	return n
}

func TestAV1SettleRefusesAPreimageWhereItDoesNotGo(t *testing.T) {
	h := agreedBoth(t, offerTo)
	h.seller.act(t)
	_, hash, node, pfile := syntheticLightning(t, "refusals")
	leg := filepath.Join(t.TempDir(), "leg.json")
	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"no node id", lnReceived(h, hash, "--preimage-file", pfile, "--out", leg), "go together"},
		{"a malformed node id", lnReceived(h, hash, "--preimage-file", pfile, "--received-to", "abc", "--out", leg), "66 lowercase hex"},
		{"a pending leg", append(lnReceived(h, hash, "--preimage-file", pfile, "--received-to", node, "--out", leg), "--status", "pending"), "--status settled"},
		{"a leg of another reference type", []string{"settle", "--deal", h.dealID, "--payment-ref-type", "x402.transaction", "--payment-ref", hash, "--payment-ref-network", "base",
			"--received", "4470", "--receive-fee", "30", "--status", "settled", "--preimage-file", pfile, "--received-to", node, "--out", leg}, "ln.payment_hash"},
		{"a payer leg", []string{"settle", "--deal", h.dealID, "--check", hash, "--status", "settled", "--preimage-file", pfile, "--received-to", node, "--out", leg}, "cites no --check"},
		{"a missing file", lnReceived(h, hash, "--preimage-file", filepath.Join(t.TempDir(), "none"), "--received-to", node, "--out", leg), "cannot read the preimage"},
	} {
		assert.Contains(t, v1Err(t, c.args...), c.want, c.name)
		assert.NoFileExists(t, leg, c.name)
	}
	empty := filepath.Join(t.TempDir(), "empty")
	require.NoError(t, os.WriteFile(empty, []byte("not hex\n"), 0o600))
	assert.Contains(t, v1Err(t, lnReceived(h, hash, "--preimage-file", empty, "--received-to", node, "--out", leg)...), "64 lowercase hex")
}

// The preimage may come on standard input, so it need not appear in the
// shell's history or the process list.
func TestAV1PayeeLightningSettleReadsThePreimageFromStandardInput(t *testing.T) {
	h := agreedBoth(t, offerTo)
	h.seller.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1Intent), "--opening", writeJSON(t, v1Opening))
	preimage, hash, node, _ := syntheticLightning(t, "stdin")
	leg := filepath.Join(t.TempDir(), "leg.json")
	out, err := invoke(t, preimage+"\n", append([]string{"--profile", "deal", "deal"}, lnReceived(h, hash, "--preimage-file", "-", "--received-to", node, "--out", leg)...)...)
	require.NoError(t, err, out)
	assert.Equal(t, 1, evidenceWith(t, h.dealID, preimage))
}

// A settled payee leg says what arrived, in the card's form; on the sealed
// simulated rail it says no money moved, and another or a missing rail says
// nothing about money (evidencebook#1861). Pending and failed stay silent,
// and a re-run says the same line.
func TestASettledPayeeLegSaysWhatWasReceived(t *testing.T) {
	for rail, want := range map[string]string{
		"":          "Payment received: $0.50.",
		"lightning": "Payment received: $0.50.",
		"simulated": "Payment received: $0.50 (a simulated payment: no money moved).",
	} {
		t.Run("rail="+rail, func(t *testing.T) {
			h := agreedBoth(t, offerTo)
			h.seller.act(t)
			args := []string{"settle", "--deal", h.dealID, "--payment-ref-type", "ln.payment_hash", "--payment-ref", v1LnHash,
				"--received", "50", "--receive-fee", "0"}
			if rail != "" {
				args = append(args, "--rail", rail)
			}
			silent := func(out map[string]any) {
				assert.Equal(t, cli.VoiceSilent, out["voice"])
				assert.NotContains(t, out, "say")
			}
			pending := dealRun(t, append(args, "--status", "pending", "--out", filepath.Join(t.TempDir(), "p.json"))...)
			silent(pending)
			failed := dealRun(t, append(args, "--status", "failed", "--supersedes", pending["digest"].(string), "--out", filepath.Join(t.TempDir(), "f.json"))...)
			silent(failed)
			settled := append(args, "--status", "settled", "--supersedes", failed["digest"].(string), "--out", filepath.Join(t.TempDir(), "s.json"))
			first := dealRun(t, settled...)
			assert.Equal(t, cli.VoiceLine, first["voice"])
			assert.Equal(t, want, first["say"])
			again := dealRun(t, settled...)
			assert.Equal(t, first["digest"], again["digest"])
			assert.Equal(t, want, again["say"])
		})
	}
}

// A check whose card said "a simulated payment: no money moves" sends no
// Lightning payment (evidencebook#1864), whether the check says the rail or
// only the agreed way to pay does, and whether or not the user approved it.
// Another reference type still sends.
func TestNoLightningPaymentLeavesOnASimulatedCheck(t *testing.T) {
	const simulated = `,"recourse":{"rail":"simulated","refundable":true}`
	checked := func(t *testing.T, openingRail, checkRecourse string, approve bool) (*handshakeV1, string) {
		t.Helper()
		h := agreedBoth(t, offerTo)
		h.buyer.act(t)
		opening := strings.Replace(v1Opening, `"card"`, `"`+openingRail+`"`, 1)
		dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, opening))
		out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+v1LnHash+`"`+checkRecourse)))
		if approve {
			require.Equal(t, "pause", out["verdict"], "%v", out)
			dealRun(t, "note", "--deal", h.dealID, "--kind", "approval", "--check", out["capsule_id"].(string), "--choice", "proceed", "--shown-card", shownCard(t, out["card"].(string)))
		} else {
			require.Equal(t, "pass", out["verdict"], "%v", out)
		}
		var check string
		withSession(t, func(s *dealSession) {
			journal, err := s.v1DealJournal(t.Context(), h.dealID)
			require.NoError(t, err)
			check = checkDigest(t, journal)
		})
		return h, check
	}
	for name, c := range map[string]struct {
		openingRail, checkRecourse string
		approve                    bool
	}{
		"the agreed way to pay says it":     {openingRail: "simulated"},
		"the check says it and is approved": {openingRail: "lightning", checkRecourse: simulated, approve: true},
	} {
		t.Run(name, func(t *testing.T) {
			h, check := checked(t, c.openingRail, c.checkRecourse, c.approve)
			for _, refType := range []string{"ln.payment_hash", "bolt12.invoice_payment_hash"} {
				assert.Contains(t, v1Err(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", refType),
					"is for a simulated payment (no money moves)", refType)
				assert.Nil(t, sendRow(t, h.dealID, check), refType)
			}
			assert.Empty(t, v1ActEvents(t, h.dealID))
			dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "x402.transaction", "--payment-ref-network", "base")
			assert.NotNil(t, sendRow(t, h.dealID, check))
		})
	}
}

// The seller is told a number only at the scale the leg sealed: a leg at
// another scale than its currency's says none.
func TestAReceivedAmountIsSaidOnlyAtItsSealedScale(t *testing.T) {
	at := func(scale int) *int { return &scale }
	for _, c := range []struct {
		leg  legAmount
		want string
	}{
		{legAmount{Value: "50", AssetCode: "USD", AssetScale: at(2)}, "$0.50"},
		{legAmount{Value: "1500", AssetCode: "KRW", AssetScale: at(0)}, "1,500 KRW"},
		{legAmount{Value: "50", AssetCode: "BTC", AssetScale: at(11)}, "50 msat"},
		{legAmount{Value: "500000", AssetCode: "USD", AssetScale: at(6)}, ""},
		{legAmount{Value: "500000", AssetCode: "USDC", AssetScale: at(6)}, ""},
		{legAmount{Value: "50", AssetCode: "BTC", AssetScale: at(8)}, ""},
		{legAmount{Value: "50", AssetCode: "USD"}, ""},
	} {
		got, ok, err := c.leg.said()
		require.NoError(t, err)
		assert.Equal(t, c.want, got, "%+v", c.leg)
		assert.Equal(t, c.want != "", ok, "%+v", c.leg)
	}
	_, _, err := (legAmount{Value: "many", AssetCode: "USD", AssetScale: at(2)}).said()
	assert.Error(t, err)
}

// A send in flight names its amount as a person reads it, never its minor
// units beside a currency code (actionstate#3946).
func TestASendInFlightSaysTheAmount(t *testing.T) {
	say := cliRefusals[dealapi.CodeSendInFlight].text
	for _, c := range []struct{ minor, currency, want string }{
		{"4500", "USD", "($45.00, "},
		{"1500", "BTC", "(1,500 msat, "},
		{"4500", "JPY", "(¥4500, "},
	} {
		got := say([]string{"c", c.minor, c.currency, "ln.payment_hash", "ab", "deal-x", ""})
		assert.Contains(t, got, c.want, c.currency)
		assert.NotContains(t, got, c.minor+" "+c.currency)
	}
}

// A repeat of an observation that was since replaced is not answered as a
// receipt, whatever its reference; one nothing replaced is answered as before
// (actionstate#3530).
func TestARepeatOfAReplacedObservationIsNotAReceipt(t *testing.T) {
	for name, ref := range map[string][]string{
		"lightning":      {"--payment-ref-type", "ln.payment_hash", "--payment-ref", v1LnHash},
		"merchant order": {"--payment-ref-type", merchantOrderType, "--payment-ref", "A-1001", "--payment-ref-origin", "https://kettle.example"},
		"cash":           {"--payment-ref-type", xdealv1.CashType},
	} {
		t.Run(name, func(t *testing.T) {
			h := agreedBoth(t, offerTo)
			seen := func(status, supersedes string) []string {
				args := append([]string{"settle", "--deal", h.dealID}, ref...)
				args = append(args, "--received", "4500", "--receive-fee", "0", "--status", status, "--out", filepath.Join(t.TempDir(), status+".json"))
				if supersedes != "" {
					args = append(args, "--supersedes", supersedes)
				}
				return args
			}
			a := dealRun(t, seen("pending", "")...)["digest"].(string)
			bArgs := seen("settled", a)
			b := dealRun(t, bArgs...)["digest"].(string)
			assert.Equal(t, b, dealRun(t, bArgs...)["digest"], "nothing replaced it yet")
			cArgs := seen("failed", b)
			c := dealRun(t, cArgs...)["digest"].(string)
			before := dealBookLen(t, h.dealID)
			for _, again := range [][]string{bArgs, seen("pending", "")} {
				msg := v1Err(t, again...)
				assert.Contains(t, msg, "since been replaced")
				assert.Contains(t, msg, "latest one says failed")
			}
			assert.Equal(t, before, dealBookLen(t, h.dealID), "nothing is sealed")
			assert.Equal(t, c, dealRun(t, cArgs...)["digest"], "the latest one is answered as before")
		})
	}
}

// The same holds where the observation that replaced it states the same row,
// and where a first cash receipt was corrected.
func TestAReplacedReceiptIsNotSealedAnew(t *testing.T) {
	for name, c := range map[string]struct{ ref, first, then []string }{
		"restated row": {[]string{"--payment-ref-type", "ln.payment_hash", "--payment-ref", v1LnHash},
			[]string{"--statement", "paid_as_agreed=met"}, []string{"--statement", "paid_as_agreed=not_met"}},
		"corrected cash": {ref: []string{"--payment-ref-type", xdealv1.CashType}},
	} {
		t.Run(name, func(t *testing.T) {
			h := agreedBoth(t, offerTo)
			seen := func(status string, extra ...string) []string {
				args := append([]string{"settle", "--deal", h.dealID}, c.ref...)
				args = append(args, "--received", "4500", "--receive-fee", "0", "--status", status, "--out", filepath.Join(t.TempDir(), status+".json"))
				return append(args, extra...)
			}
			first := seen("settled", c.first...)
			a := dealRun(t, first...)["digest"].(string)
			dealRun(t, seen("failed", append([]string{"--supersedes", a}, c.then...)...)...)
			before := dealBookLen(t, h.dealID)
			// The same call, to a file of its own.
			msg := v1Err(t, seen("settled", c.first...)...)
			assert.Regexp(t, "since been replaced|later corrected", msg)
			assert.Equal(t, before, dealBookLen(t, h.dealID), "nothing is sealed")
			if name == "corrected cash" {
				// The person's word that it is another payment records it.
				after := msg[strings.LastIndex(msg, "--second-payment-after ")+len("--second-payment-after "):]
				dealRun(t, seen("settled", "--second-payment-after", after[:64])...)
				assert.Greater(t, dealBookLen(t, h.dealID), before)
			}
		})
	}
}
