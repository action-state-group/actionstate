package deal

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// credited is what the buyer's book counts as returned, in order.
func credited(t *testing.T, h *handshakeV1) []int64 {
	t.Helper()
	var out []int64
	for _, se := range v1ActEvents(t, h.dealID) {
		if se.Event.Act.Direction == "in" {
			out = append(out, *se.Event.Act.AmountMinor)
		}
	}
	return out
}

// A second real refund of one payment is recorded only on the person's word,
// named by the latest refund that stands, and all refunds together return at
// most what was paid (actionstate#3591).
func TestASecondRefundReceived(t *testing.T) {
	h, check := buyerChecked(t, v1LnHash)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	paid := dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", filepath.Join(t.TempDir(), "paid.json"))["digest"].(string)

	refund := func(ref, status string, extra ...string) []string {
		return append([]string{"settle", "--deal", h.dealID, "--reverses", paid, "--payment-ref-type", "ln.payment_hash", "--payment-ref", strings.Repeat(ref, 32),
			"--received", "2000", "--receive-fee", "0", "--status", status, "--out", filepath.Join(t.TempDir(), "r.json")}, extra...)
	}
	first := dealRun(t, refund("71", "settled")...)["digest"].(string)
	assert.Equal(t, []int64{2000}, credited(t, h))

	// The same call again is that refund, and says what names another one.
	again := dealRun(t, refund("71", "settled")...)
	assert.Equal(t, first, again["digest"])
	assert.Equal(t, first, again["second_refund_after"])

	asked := v1Err(t, refund("72", "settled")...)
	assert.Contains(t, asked, "already has a refund on record")
	assert.Regexp(t, `The refund on record: \$20, observed 20\d\d-`, asked)
	assert.Contains(t, asked, "name it with --supersedes")
	assert.Contains(t, asked, "--second-refund-after "+first)

	// Only a refund of this payment confirms: the payment's own digest does
	// not repeat the first refund.
	assert.Contains(t, v1Err(t, refund("71", "settled", "--second-refund-after", paid)...), "--second-refund-after "+first)

	second := dealRun(t, refund("72", "settled", "--second-refund-after", first)...)["digest"].(string)
	assert.NotEqual(t, first, second)
	assert.Equal(t, []int64{2000, 2000}, credited(t, h))
	assert.Equal(t, second, dealRun(t, refund("72", "settled", "--second-refund-after", first)...)["digest"], "a repeat seals nothing")
	assert.Equal(t, []int64{2000, 2000}, credited(t, h))

	// An old confirmation does not record another amount.
	assert.Contains(t, v1Err(t, refund("73", "settled", "--second-refund-after", first)...), "--second-refund-after "+second)

	// A third, pending and then settled, is credited once, up to what was paid.
	pending := dealRun(t, refund("73", "pending", "--second-refund-after", second)...)["digest"].(string)
	dealRun(t, refund("73", "settled", "--supersedes", pending)...)
	assert.Equal(t, []int64{2000, 2000, 500}, credited(t, h))
	// The pending observation was replaced: its repeat, with or without the
	// word that named it, is not answered as received (#3530).
	before := dealBookLen(t, h.dealID)
	for _, again := range [][]string{refund("73", "pending", "--second-refund-after", second), refund("73", "pending")} {
		assert.Contains(t, v1Err(t, again...), "since been replaced")
	}
	assert.Equal(t, before, dealBookLen(t, h.dealID))
}

// The same amount twice with one reference is two refunds only on the
// person's word, and a repeat of that word adds nothing.
func TestAnEqualSecondRefund(t *testing.T) {
	h, check := buyerChecked(t, v1LnHash)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	paid := dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", filepath.Join(t.TempDir(), "paid.json"))["digest"].(string)
	refund := func(extra ...string) []string {
		return append([]string{"settle", "--deal", h.dealID, "--reverses", paid, "--payment-ref-type", "ln.payment_hash", "--payment-ref", strings.Repeat("71", 32),
			"--received", "2000", "--receive-fee", "0", "--status", "settled", "--out", filepath.Join(t.TempDir(), "r.json")}, extra...)
	}
	first := dealRun(t, refund()...)["digest"].(string)
	second := dealRun(t, refund("--second-refund-after", first)...)["digest"].(string)
	require.NotEqual(t, first, second)
	assert.Equal(t, second, dealRun(t, refund("--second-refund-after", first)...)["digest"])
	assert.Equal(t, []int64{2000, 2000}, credited(t, h))
}

// A seller pays back in parts: each part on its own cancel check, the second
// only on the person's word, and never while a refund send is in flight.
func TestASecondRefundPaidBack(t *testing.T) {
	h := agreedBoth(t, offerTo)
	cancel := sellerCancelChecks(t, h)
	paid := payeeLeg(t, h, "settled")
	send := func(check, ref string, extra ...string) []string {
		return append([]string{"settle", "--deal", h.dealID, "--check", check, "--reverses", paid, "--payment-ref-type", "ln.payment_hash", "--payment-ref", strings.Repeat(ref, 32), "--sent"}, extra...)
	}
	result := func(check string) []string {
		return []string{"settle", "--deal", h.dealID, "--check", check, "--reverses", paid, "--status", "settled", "--out", filepath.Join(t.TempDir(), "r.json")}
	}
	one, two := cancel(), cancel()
	dealRun(t, send(one, "71")...)
	inFlight := v1Err(t, send(two, "72")...)
	assert.Contains(t, inFlight, "already refunded")
	assert.NotContains(t, inFlight, "--second-refund-after", "a refund in flight is not overridden")
	first := dealRun(t, result(one)...)["digest"].(string)

	assert.Contains(t, v1Err(t, send(two, "72")...), "--second-refund-after "+first)
	assert.Contains(t, v1Err(t, append(result(two), "--second-refund-after", first)...), "goes with --sent")
	dealRun(t, send(two, "72", "--second-refund-after", first)...)
	second := dealRun(t, result(two)...)["digest"]
	assert.NotEqual(t, first, second)
}

// A refund observed again is credited once, and a confirmation naming an
// observation already replaced does not repeat a later refund.
func TestASecondRefundAfterAReplacedObservation(t *testing.T) {
	h, check := buyerChecked(t, v1LnHash)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	paid := dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", filepath.Join(t.TempDir(), "paid.json"))["digest"].(string)
	refund := func(ref string, extra ...string) []string {
		return append([]string{"settle", "--deal", h.dealID, "--reverses", paid, "--payment-ref-type", "ln.payment_hash", "--payment-ref", strings.Repeat(ref, 32),
			"--received", "2000", "--receive-fee", "0", "--status", "settled", "--out", filepath.Join(t.TempDir(), "r.json")}, extra...)
	}
	first := dealRun(t, refund("71")...)["digest"].(string)
	// Observed a minute later, so the two observations differ in time.
	before := cli.Clock()
	cli.Clock = func() time.Time { return before.Add(time.Minute) }
	latest := filepath.Join(t.TempDir(), "latest.json")
	replaced := dealRun(t, refund("71", "--supersedes", first, "--out", latest)...)["digest"].(string)
	require.NotEqual(t, first, replaced)
	assert.Equal(t, []int64{2000}, credited(t, h), "one refund, observed twice")
	assert.Contains(t, v1Err(t, refund("72")...), "observed "+settlementOf(t, latest)["observed_at"].(string)+".", "the latest observation's time")

	dealRun(t, refund("72", "--second-refund-after", replaced)...)
	assert.Contains(t, v1Err(t, refund("72", "--second-refund-after", first)...), "--second-refund-after")
	assert.Equal(t, []int64{2000, 2000}, credited(t, h))
}

// A confirmation is judged as the book stood when the refund it sealed was
// recorded: a refund that failed since does not make an older one confirm it.
func TestAConfirmationIsNotRevivedByALaterFailure(t *testing.T) {
	h, check := buyerChecked(t, v1LnHash)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	paid := dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", filepath.Join(t.TempDir(), "paid.json"))["digest"].(string)
	refund := func(ref, status string, extra ...string) []string {
		return append([]string{"settle", "--deal", h.dealID, "--reverses", paid, "--payment-ref-type", "ln.payment_hash", "--payment-ref", strings.Repeat(ref, 32),
			"--received", "1000", "--receive-fee", "0", "--status", status, "--out", filepath.Join(t.TempDir(), "r.json")}, extra...)
	}
	a := dealRun(t, refund("71", "settled")...)["digest"].(string)
	b := dealRun(t, refund("72", "pending", "--second-refund-after", a)...)["digest"].(string)
	c := dealRun(t, refund("73", "settled", "--second-refund-after", b)...)["digest"]
	dealRun(t, refund("72", "failed", "--supersedes", b)...)
	assert.Equal(t, c, dealRun(t, refund("73", "settled", "--second-refund-after", b)...)["digest"], "the same call stays a repeat")
	assert.Contains(t, v1Err(t, refund("73", "settled", "--second-refund-after", a)...), "--second-refund-after")
}

// Two equal refunds: once the first is replaced, its repeat is not answered
// with the second (#3530).
func TestARepeatOfAReplacedEqualRefundIsNotAReceipt(t *testing.T) {
	h, check := buyerChecked(t, v1LnHash)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	paid := dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", filepath.Join(t.TempDir(), "paid.json"))["digest"].(string)
	refund := func(status string, extra ...string) []string {
		return append([]string{"settle", "--deal", h.dealID, "--reverses", paid, "--payment-ref-type", "ln.payment_hash", "--payment-ref", strings.Repeat("71", 32),
			"--received", "2000", "--receive-fee", "0", "--status", status, "--out", filepath.Join(t.TempDir(), "r.json")}, extra...)
	}
	first := dealRun(t, refund("settled")...)["digest"].(string)
	second := dealRun(t, refund("settled", "--second-refund-after", first)...)["digest"].(string)
	dealRun(t, refund("failed", "--supersedes", first)...)
	assert.Contains(t, v1Err(t, refund("settled")...), "since been replaced")
	assert.Equal(t, second, dealRun(t, refund("settled", "--second-refund-after", first)...)["digest"])
	// Both replaced: the plain call is still the first one's repeat.
	dealRun(t, refund("pending", "--supersedes", second)...)
	assert.Contains(t, v1Err(t, refund("settled")...), "latest one says failed")
}
