// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// listedBuy is a buyer's agreed deal whose offer lists these payments, in cents.
type listedBuy struct {
	t      *testing.T
	dealID string
	n      int
}

func listedDeal(t *testing.T, amounts ...int) *listedBuy {
	t.Helper()
	return listedDealOf(t, v1OfferInput, amounts...)
}

func listedDealOf(t *testing.T, offer string, amounts ...int) *listedBuy {
	t.Helper()
	newV1Side(t)
	var rows []string
	total := 0
	for i, a := range amounts {
		total += a
		rows = append(rows, fmt.Sprintf(`{"id":"part_%d","owed_by":"buyer","owed":{"amount_minor":%d,"currency":"USD"},"due":{"at":"2026-11-01T23:59:59Z"},"window_end":{"at":"2026-11-04T23:59:59Z"}}`, i+1, a))
	}
	i, j := strings.Index(offer, `"rows": [`)+len(`"rows": [`), strings.Index(offer, `],`)
	offered := dealRun(t, "offer", "--input", writeJSON(t, offer[:i]+strings.Join(rows, ",")+offer[j:]), "--out", filepath.Join(t.TempDir(), "o.json"))
	b := &listedBuy{t: t, dealID: offered["deal_id"].(string)}
	intent := dealRun(t, "note", "--deal", b.dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"buy the lamp, at most 500 dollars","max_total_minor":50000,"asked":{"item":"lamp"}}`), "--opening", writeJSON(t, v1Opening))
	dealRun(t, "agree", offered["offer"].(string), "--admit", sealAdmit(t, "GO"), "--intent", intent["intent"].(string), "--out", filepath.Join(t.TempDir(), "a.json"))
	return b
}

func (b *listedBuy) check(amount int) map[string]any {
	b.t.Helper()
	b.n++
	return dealRun(b.t, "check", "--deal", b.dealID, "--input", writeJSON(b.t, fmt.Sprintf(`{"action":"pay","amount_minor":%d,"authorized_max_minor":%d,"terms":{"item":"lamp","price_minor":%d,"currency":"USD"},"payment_ref":"%064x"}`, amount, amount, amount, b.n)))
}

func (b *listedBuy) settle(check map[string]any, extra ...string) error {
	b.t.Helper()
	_, err := invoke(b.t, "", append([]string{"--profile", "deal", "deal", "settle", "--deal", b.dealID, "--row", "part_1", "--check", check["check_id"].(string)}, extra...)...)
	return err
}

func (b *listedBuy) yes(check map[string]any) {
	b.t.Helper()
	if check["verdict"] == "pause" {
		got, err := answer(b.t, b.dealID, check["check_id"].(string), "Yes, pay it", shownCard(b.t, check["card"].(string)))
		require.NoError(b.t, err)
		require.Equal(b.t, true, got["proceed"], "%v", got)
	}
}

// pay checks and sends a payment of this amount, and closes it with status
// unless that is "".
func (b *listedBuy) pay(amount int, status string) map[string]any {
	b.t.Helper()
	check := b.check(amount)
	b.yes(check)
	require.NoError(b.t, b.settle(check, "--sent", "--payment-ref-type", "ln.payment_hash"))
	if status != "" {
		require.NoError(b.t, b.settle(check, "--status", status, "--out", filepath.Join(b.t.TempDir(), "leg.json")))
	}
	return check
}

// says asserts what the check of a payment tells the person.
func (b *listedBuy) says(check map[string]any, want string) {
	b.t.Helper()
	assert.Contains(b.t, check["approval_text"], want)
	assert.NotContains(b.t, fmt.Sprint(check["differences"]), ruleListedPaymentNone)
}

// stops asserts that the check stops the payment, with no yes to give.
func (b *listedBuy) stops(check map[string]any, want string) {
	b.t.Helper()
	assert.Equal(b.t, "pause", check["verdict"])
	assert.Contains(b.t, check["card"], want)
	assert.NotContains(b.t, fmt.Sprint(check["options"]), "proceed")
	_, err := answer(b.t, b.dealID, check["check_id"].(string), "Yes, pay it", shownCard(b.t, check["card"].(string)))
	assert.ErrorContains(b.t, err, "not one of the options")
	assert.Error(b.t, b.settle(check, "--sent", "--payment-ref-type", "ln.payment_hash"))
}

const (
	twoPaid  = "I won't pay: this offer lists 2 payments of $40 and both are paid."
	unknown1 = "An earlier $40 payment was started and I don't know yet whether it went through."
)

// $40 and $40: each is said as what it is, and a third is stopped.
func TestTwoListedPaymentsOfOneAmount(t *testing.T) {
	b := listedDeal(t, 4000, 4000)
	first := b.pay(4000, "settled")
	b.says(first, "Payment 1 of 2, $40. $40 is left after this.")
	b.says(b.pay(4000, "settled"), "Balance, $40. This is the last payment.")
	b.stops(b.check(4000), twoPaid)
	b.stops(b.check(4100), "I won't pay: this offer lists no payment of $41. It lists $40 and $40.")
}

// A payment counts from the moment it was handed off, and only a failed one frees
// its place. An approval alone, never sent, counts for nothing.
func TestListedPaymentsCountWhatWasSent(t *testing.T) {
	t.Run("sent, result not known", func(t *testing.T) {
		b := listedDeal(t, 4000, 4000)
		b.pay(4000, "")
		b.says(b.pay(4000, ""), "Balance, $40. "+unknown1)
		b.stops(b.check(4000), "I won't pay: this offer lists 2 payments of $40. Paid: 0. Started, and I don't know yet whether it went through: 2.")
	})
	t.Run("one paid, one not known", func(t *testing.T) {
		b := listedDeal(t, 4000, 4000)
		b.pay(4000, "settled")
		b.pay(4000, "")
		b.stops(b.check(4000), "Paid: 1. Started, and I don't know yet whether it went through: 1.")
	})
	t.Run("failed", func(t *testing.T) {
		b := listedDeal(t, 4000, 4000)
		b.pay(4000, "failed")
		b.says(b.check(4000), "Payment 1 of 2, $40. $40 is left after this.")
	})
	t.Run("approved and never sent", func(t *testing.T) {
		b := listedDeal(t, 4000, 4000)
		b.yes(b.check(4000))
		b.says(b.check(4000), "Payment 1 of 2, $40.")
	})
	for status, want := range map[string]string{"settled": "Balance, $40. This is the last payment.", "failed": "Payment 1 of 2, $40. $40 is left after this."} {
		t.Run("a run stopped before its send was closed, "+status, func(t *testing.T) {
			b := listedDeal(t, 4000, 4000)
			b.pay(4000, status)
			withSession(t, func(s *dealSession) {
				_, err := s.db.ExecContext(t.Context(), `UPDATE deal_v1_sends SET leg_digest='' WHERE deal_id=?`, b.dealID)
				require.NoError(t, err)
				events, err := s.v1Events(t.Context(), b.dealID)
				require.NoError(t, err)
				amount := int64(4000)
				s.v1 = true
				said, stop, err := s.listedPayment(t.Context(), b.dealID, events, dealSnapshot{Action: "pay", AmountMinor: &amount}, "")
				require.NoError(t, err)
				assert.Empty(t, stop)
				require.NotNil(t, said)
				assert.Equal(t, want, *said)
			})
		})
	}
}

// A refund frees no place, and a payment made as a remedy takes one like any
// other.
func TestListedPaymentsRefundAndRemedy(t *testing.T) {
	const balance = "Balance, $40. This is the last payment."
	t.Run("refunded", func(t *testing.T) {
		b := listedDeal(t, 4000, 4000)
		check := b.pay(4000, "")
		leg := dealRun(t, "settle", "--deal", b.dealID, "--row", "part_1", "--check", check["check_id"].(string), "--status", "settled", "--out", filepath.Join(t.TempDir(), "leg.json"))
		dealRun(t, "settle", "--deal", b.dealID, "--row", "part_1", "--reverses", leg["digest"].(string), "--payment-ref-type", "ln.payment_hash", "--payment-ref", strings.Repeat("71", 32),
			"--received", "4000", "--receive-fee", "0", "--status", "settled", "--out", filepath.Join(t.TempDir(), "refund.json"))
		b.says(b.check(4000), balance)
	})
	t.Run("a remedy", func(t *testing.T) {
		b := listedDeal(t, 4000, 4000)
		check := b.pay(4000, "")
		require.NoError(t, b.settle(check, "--remedy-row", "part_1", "--status", "settled", "--out", filepath.Join(t.TempDir(), "leg.json")))
		b.says(b.check(4000), balance)
	})
}

// Two checks approved before either payment: the second was approved as payment 1,
// so its yes does not cover the balance.
func TestListedPaymentCountedAgainAtSend(t *testing.T) {
	b := listedDeal(t, 4000, 4000, 2000)
	sent := []string{"--sent", "--payment-ref-type", "ln.payment_hash"}
	one, two := b.check(4000), b.check(4000)
	b.says(two, "Payment 1 of 2, $40. $60 is left after this.")
	b.yes(one)
	b.yes(two)
	require.NoError(t, b.settle(two, sent...))
	err := b.settle(one, sent...)
	assert.ErrorContains(t, err, "the payments of this deal changed since")
	assert.ErrorContains(t, err, "Payment 2 of 2, $40. "+unknown1+" $20 is left after this.")
	require.NoError(t, b.settle(two, "--status", "settled", "--out", filepath.Join(t.TempDir(), "leg.json")))
	// The $20 is paid between the approval of the second $40 and its send.
	second := b.check(4000)
	b.says(second, "Payment 2 of 2, $40. $20 is left after this.")
	b.yes(second)
	b.pay(2000, "settled")
	assert.ErrorContains(t, b.settle(second, sent...), "Balance, $40. This is the last payment.")
	b.says(b.pay(4000, "settled"), "Balance, $40. This is the last payment.")
	b.stops(b.check(2000), "I won't pay: this offer lists one payment of $20 and it is paid.")
}

// An offer that lists no payment twice is as it was.
func TestOtherOffersSayNothingOfListedPayments(t *testing.T) {
	for name, amounts := range map[string][]int{"one row": {4000}, "two amounts": {4000, 2000}} {
		t.Run(name, func(t *testing.T) {
			b := listedDeal(t, amounts...)
			for _, amount := range []int{4000, 4000, 4100} {
				check := b.pay(amount, "settled")
				assert.NotContains(t, fmt.Sprint(check), "listed_payment")
				assert.NotContains(t, check["approval_text"], "Payment 1")
			}
		})
	}
}

// A check that names no currency is of the one the deal opened with, as it is
// sealed and sent, also when the accepted offer is in another.
func TestListedPaymentCurrency(t *testing.T) {
	events := []sealedEvent{{Event: dealEvent{Open: &dealOpen{Terms: dealTerms{Currency: "USD"}}}}}
	assert.Equal(t, "USD", paidCurrency(events, &dealSnapshot{}))
	assert.Equal(t, "GBP", paidCurrency(events, &dealSnapshot{Terms: &dealTerms{Currency: "GBP"}}))
	assert.Empty(t, paidCurrency(nil, &dealSnapshot{}))

	eur := listedDue{4000, "EUR", false, false}
	w, _ := cli.ActiveWording(cli.Profile{})
	_, stop := sayListed(w, []listedDue{eur, eur}, 4000, "USD")
	assert.Contains(t, stop, "lists no payment of $40")
	assert.False(t, listsTwice([]listedDue{{4000, "USD", false, false}, {4000, "usd", false, false}}, 4000, "USD"), "the engine compares the code as written")
}

// A check made before the agreement could not say which listed payment it is
// for, so its yes does not send one.
func TestListedPaymentCheckedBeforeTheAgreement(t *testing.T) {
	newV1Side(t)
	clockAt(t, time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC))
	i, j := strings.Index(v1OfferInput, `"rows": [`)+len(`"rows": [`), strings.Index(v1OfferInput, `],`)
	row := strings.Replace(v1OfferInput[i:j], "6000", "4000", 1)
	offered := dealRun(t, "offer", "--input", writeJSON(t, v1OfferInput[:i]+row+","+strings.Replace(row, "paid_as_agreed", "part_1", 1)+v1OfferInput[j:]), "--out", filepath.Join(t.TempDir(), "o.json"))
	b := &listedBuy{t: t, dealID: offered["deal_id"].(string)}
	intent := dealRun(t, "note", "--deal", b.dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"buy the lamp, at most 100 dollars","max_total_minor":10000,"asked":{"item":"lamp"}}`), "--opening", writeJSON(t, v1Opening))
	early := b.check(4000)
	assert.NotContains(t, early["approval_text"], "Payment 1 of 2")
	b.yes(early)
	dealRun(t, "agree", offered["offer"].(string), "--admit", sealAdmit(t, "GO"), "--intent", intent["intent"].(string), "--out", filepath.Join(t.TempDir(), "a.json"))
	assert.ErrorContains(t, b.settle(early, "--sent", "--payment-ref-type", "ln.payment_hash"), "It is now: Payment 1 of 2, $40. $40 is left after this.")
	b.says(b.pay(4000, "settled"), "Payment 1 of 2, $40.")
	withSession(t, func(s *dealSession) {
		assert.True(t, s.checkedBeforeAgreed(t.Context(), b.dealID, "2026-11-01T08:59:59Z"))
		assert.False(t, s.checkedBeforeAgreed(t.Context(), b.dealID, "2026-11-01T09:00:01Z"))
	})
}

// A check made while the holder's agreement could not be read is held, and its
// yes sends nothing: not while it cannot be read, and not once it can, since
// its card could not say which listed payment it is.
func TestListedPaymentCheckedWhileTheAgreementCannotBeRead(t *testing.T) {
	b := listedDeal(t, 4000, 4000)
	setLog := func(logID string) (was string) {
		withSession(t, func(s *dealSession) {
			require.NoError(t, s.db.QueryRowContext(t.Context(), `SELECT own_log_id FROM deal_versions WHERE deal_id=?`, b.dealID).Scan(&was))
			_, err := s.db.ExecContext(t.Context(), `UPDATE deal_versions SET own_log_id=? WHERE deal_id=?`, logID, b.dealID)
			require.NoError(t, err)
		})
		return was
	}
	// The same second as the agreement counts as before it: check later.
	time.Sleep(1100 * time.Millisecond)
	own := setLog("deal/" + strings.Repeat("0", 32))
	// Another item than the agreed one, so the check asks as well as holds.
	b.n++
	held := dealRun(t, "check", "--deal", b.dealID, "--input", writeJSON(t, fmt.Sprintf(`{"action":"pay","amount_minor":4000,"authorized_max_minor":4000,"terms":{"item":"another lamp","price_minor":4000,"currency":"USD"},"payment_ref":"%064x"}`, b.n)))
	require.Equal(t, "pause", held["verdict"], "%v", held)
	assert.Equal(t, false, held["proceed"], "%v", held)
	why := "Your signed agreement on deal " + b.dealID + " can't be read here, so it can't be checked against the other side's. I haven't paid."
	assert.Equal(t, why, held["hold_notice"])
	assert.Equal(t, held["card"].(string)+"\n\n"+why, held["approval_text"])
	assert.Equal(t, held["approval_text"], held["say"])
	said, err := answer(t, b.dealID, held["check_id"].(string), "Yes, pay it", shownCard(t, held["card"].(string)))
	require.NoError(t, err)
	assert.Equal(t, false, said["proceed"], "%v", said)
	assert.Error(t, b.settle(held, "--sent", "--payment-ref-type", "ln.payment_hash"))
	// Only the check answers with the empty statement: at the send it stays an
	// error, or the two empty ones would match and the payment go uncounted.
	withSession(t, func(s *dealSession) {
		s.v1 = true
		events, err := s.v1Events(t.Context(), b.dealID)
		require.NoError(t, err)
		amount := int64(4000)
		snap := dealSnapshot{Action: "pay", AmountMinor: &amount}
		said, stop, err := s.listedPayment(t.Context(), b.dealID, events, snap, "")
		require.NoError(t, err)
		require.NotNil(t, said)
		assert.Empty(t, *said+stop)
		_, _, err = s.listedPayment(t.Context(), b.dealID, events, snap, strings.Repeat("a", 64))
		assert.ErrorContains(t, err, "its payments cannot be counted")
	})
	setLog(own)
	assert.ErrorContains(t, b.settle(held, "--sent", "--payment-ref-type", "ln.payment_hash"), "It is now: Payment 1 of 2, $40. $40 is left after this.")
}

// Why a payment is held is said to the person before they answer
// (actionstate#4620): in the line of a check that passes, and where the payment
// and the person's details are asked about in one check.
func TestAHeldPaymentSaysWhyBeforeTheAnswer(t *testing.T) {
	b := listedDeal(t, 4000, 4000)
	withSession(t, func(s *dealSession) {
		_, err := s.db.ExecContext(t.Context(), `UPDATE deal_versions SET own_log_id=? WHERE deal_id=?`, "deal/"+strings.Repeat("0", 32), b.dealID)
		require.NoError(t, err)
	})
	why := "Your signed agreement on deal " + b.dealID + " can't be read here, so it can't be checked against the other side's. I haven't paid."
	pay := func(terms, more string) string {
		return writeJSON(t, `{"action":"pay","amount_minor":4000,"authorized_max_minor":4000,"terms":{"item":"lamp","price_minor":4000,"currency":"USD"`+terms+`},"payment_ref":"`+strings.Repeat("ab", 32)+`"`+more+`}`)
	}
	for _, more := range [][]string{nil, {"--summary"}} {
		passed := dealRun(t, append([]string{"check", "--deal", b.dealID, "--input", pay("", "")}, more...)...)
		require.Equal(t, "pass", passed["verdict"], "%v", passed)
		assert.Equal(t, false, passed["proceed"])
		assert.Equal(t, why, passed["hold_notice"])
		assert.Contains(t, passed["say"], why)
	}
	// Said first also where such a check is refused for another reason.
	for _, terms := range []string{"", `,"conditions":{"bank_account":"ending 3000"}`} {
		_, err := invoke(t, "", "--profile", "deal", "deal", "check", "--deal", b.dealID, "--input", pay(terms, `,"disclosing_to":"counterparty","disclosing":["email"]`))
		assert.ErrorContains(t, err, why+" nothing can be paid on this yet", terms)
	}
}

// The payment listed once says that an earlier one has no known result, and is
// checked again once it has.
func TestListedOnceBesideAnUnknownPayment(t *testing.T) {
	b := listedDeal(t, 4000, 4000, 2000)
	first := b.pay(4000, "")
	single := b.check(2000)
	b.says(single, unknown1)
	assert.NotContains(t, single["approval_text"], "Payment 1 of 1")
	b.yes(single)
	require.NoError(t, b.settle(first, "--status", "settled", "--out", filepath.Join(t.TempDir(), "leg.json")))
	assert.ErrorContains(t, b.settle(single, "--sent", "--payment-ref-type", "ln.payment_hash"), "the payments of this deal changed since")
	b.pay(2000, "settled")
}

// With no currency on the check, the opening or the offer's terms a listed payment is not guessed:
// the check asks for it, and takes it once it is there.
func TestListedPaymentNeedsACurrency(t *testing.T) {
	b := listedDealOf(t, strings.Replace(v1OfferInput, `"item": "lamp", "currency": "USD"`, `"item": "lamp"`, 1), 4000, 4000)
	in := `{"action":"pay","amount_minor":4000,"authorized_max_minor":4000,"terms":{"item":"lamp","price_minor":4000%s},"payment_ref":"` + strings.Repeat("ab", 32) + `"}`
	checker := pinCapture(t)
	assert.Contains(t, v1Err(t, "check", "--deal", b.dealID, "--input", writeJSON(t, fmt.Sprintf(in, ""))), "The check says it in terms.currency")
	assert.NoFileExists(t, checker+".input", "refused before the rules checker runs")
	b.says(dealRun(t, "check", "--deal", b.dealID, "--input", writeJSON(t, fmt.Sprintf(in, `,"currency":"USD"`))), "Payment 1 of 2, $40.")
}

// What is said, over the rows and what they hold.
func TestSayListed(t *testing.T) {
	w, _ := cli.ActiveWording(cli.Profile{})
	usd := func(amount int64, taken, unknown bool) listedDue { return listedDue{amount, "USD", taken, unknown} }
	free, paid, open := usd(4000, false, false), usd(4000, true, false), usd(4000, true, true)
	for name, c := range map[string]struct {
		rows       []listedDue
		said, stop string
	}{
		"three, none paid":       {[]listedDue{free, free, free}, "Payment 1 of 3, $40. $80 is left after this.", ""},
		"three, one not known":   {[]listedDue{open, free, free}, "Payment 2 of 3, $40. " + unknown1 + " $40 is left after this.", ""},
		"three paid":             {[]listedDue{paid, paid, paid}, "", "I won't pay: this offer lists 3 payments of $40 and all are paid."},
		"another currency left":  {[]listedDue{paid, free, {2000, "EUR", false, false}}, "Payment 2 of 2, $40.", ""},
		"another one not known":  {[]listedDue{paid, free, usd(2000, true, true)}, "Balance, $40. An earlier $20 payment was started and I don't know yet whether it went through.", ""},
		"three, two not known":   {[]listedDue{open, open, free}, "Balance, $40. 2 earlier $40 payments were started and I don't know yet whether they went through.", ""},
		"the same in lower case": {[]listedDue{{4000, "usd", true, false}, free}, "Balance, $40. This is the last payment.", ""},
	} {
		said, stop := sayListed(w, c.rows, 4000, "USD")
		assert.Equal(t, c.said, said, name)
		assert.Equal(t, c.stop, stop, name)
	}
}
