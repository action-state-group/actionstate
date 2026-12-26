// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
)

func cashArgs(dealID, amount, out string, extra ...string) []string {
	return append([]string{"settle", "--deal", dealID, "--row", "paid_as_agreed", "--payment-ref-type", xdealv1.CashType,
		"--received", amount, "--receive-fee", "0", "--status", "settled", "--out", out}, extra...)
}

// Cash received is a payee leg with no reference (actionstate#3418): two
// receipts of different amounts are two legs, and a re-run adds none.
func TestCashReceivedIsRecordedWithNoReference(t *testing.T) {
	h := agreedBoth(t, paymentOffer)
	dir := t.TempDir()
	first, second := filepath.Join(dir, "1.json"), filepath.Join(dir, "2.json")
	a := dealRun(t, cashArgs(h.dealID, "2000", first)...)
	b := dealRun(t, cashArgs(h.dealID, "4000", second)...)
	assert.NotEqual(t, a["digest"], b["digest"], "two amounts, two records")
	assert.Contains(t, v1Err(t, cashArgs(h.dealID, "100", filepath.Join(dir, "rail.json"), "--rail", "lightning")...), "runs on no rail")
	assert.Contains(t, v1Err(t, cashArgs(h.dealID, "100", filepath.Join(dir, "rail.json"), "--rail", xdealv1.RailSimulated)...), "never simulated")
	again := dealRun(t, cashArgs(h.dealID, "4000", filepath.Join(dir, "3.json"))...)
	assert.Equal(t, b["digest"], again["digest"])
	for _, file := range []string{first, second} {
		assert.Equal(t, map[string]any{"type": xdealv1.CashType, "value": ""}, legRef(t, file))
	}
}

// Cash takes no reference and no qualifier, is never paid under a check, and
// an empty value stays refused on a rail's type.
func TestCashIsRefusedAnywhereButABareReceipt(t *testing.T) {
	h, check := buyerChecked(t, v1LnHash)
	out := filepath.Join(t.TempDir(), "x.json")
	for _, extra := range [][]string{{"--payment-ref", "receipt 7"}, {"--payment-ref-network", "base"}, {"--payment-ref-method", "m"}, {"--payment-ref-debtor-agent", "d"}, {"--payment-ref-origin", shop}} {
		assert.Contains(t, v1Err(t, cashArgs(h.dealID, "100", out, extra...)...), "--payment-ref-type goes alone", "%v", extra)
	}
	assert.Contains(t, v1Err(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", xdealv1.CashType), "only on what you received")
	assert.Contains(t, v1Err(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--payment-ref-type", xdealv1.CashType, "--out", out), "only on what you received")
	assert.Contains(t, v1Err(t, "settle", "--deal", h.dealID, "--payment-ref-type", "ln.payment_hash",
		"--received", "100", "--receive-fee", "0", "--status", "settled", "--out", out), "--payment-ref is required")
	require.NoFileExists(t, out)
}

// One side's cash leg is a payment with one leg, not a pair a verifier could
// not join.
func TestASingleCashLegDoesNotReadUnjoined(t *testing.T) {
	h := agreedBoth(t, paymentOffer)
	payee := filepath.Join(t.TempDir(), "payee.json")
	dealRun(t, cashArgs(h.dealID, "6000", payee)...)
	offer, err := os.ReadFile(h.offerFile)
	require.NoError(t, err)
	res, err := xdealv1.PaymentCheck(xdealv1.PaymentInput{Offer: offer, OfferDigest: h.offer, AcceptorKey: h.seller.party.signer, Row: "paid_as_agreed",
		Legs: [][]byte{readPush(t, payee).Record}})
	require.NoError(t, err)
	assert.Empty(t, res.Excluded)
	assert.Equal(t, xdealv1.ReasonNotAgreed, res.Reason, "%+v", res)
}
