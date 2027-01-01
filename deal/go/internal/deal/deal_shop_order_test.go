// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The requests an order run makes, in this order.
const (
	askCart  = "GET " + wooCart
	askOrder = "POST " + wooCheckout
	askBack  = "GET " + wooOrder + "77"
)

// shopChecked is a purchase up to its passed pay check, before --sent.
func shopChecked(t *testing.T) (w *testShop, hold, dealID, check string) {
	t.Helper()
	w = newTestShop(t)
	hold, dealID = shopAgreed(t)
	dealRun(t, "shop", "seal", "--hold", hold, "--deal", dealID)
	detailsAllowed(t, dealID)
	out := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, shopPay))
	require.Equal(t, "pass", out["verdict"], "%v", out)
	return w, hold, dealID, out["check_id"].(string)
}

// shopDetails is the check of the details an order gives the shop.
const shopDetails = `{"action":"share_contact","disclosing_to":"counterparty","description":"your details for the order","disclosing":["name","address","email"]}`

// detailsAllowed is the person's yes to what the order gives the shop.
func detailsAllowed(t *testing.T, dealID string) {
	t.Helper()
	approveCheck(t, dealID, dealCheckOf(t, dealID, shopDetails))
}

func shopSentArgs(dealID, check string) []string {
	return []string{"settle", "--deal", dealID, "--check", check, "--sent", "--payment-ref-type", merchantOrderType, "--payment-ref-origin", storeA}
}

func shopSent(t *testing.T) (w *testShop, hold, dealID, check string) {
	t.Helper()
	w, hold, dealID, check = shopChecked(t)
	dealRun(t, shopSentArgs(dealID, check)...)
	return w, hold, dealID, check
}

func orderArgs(t *testing.T, hold, check, people string) []string {
	return []string{"--profile", "deal", "deal", "shop", "order", "--hold", hold, "--check", check, "--input", writeJSON(t, people)}
}

// shopGoOf is the path of a check's go mark, and the check's journal digest,
// which the mark and the send are under.
func shopGoOf(t *testing.T, hold, dealID, check string) (mark, digest string) {
	t.Helper()
	withSession(t, func(s *dealSession) {
		h, err := s.shopHoldOf(hold)
		require.NoError(t, err)
		digest, err = s.resolveV1Check(t.Context(), dealID, check)
		require.NoError(t, err)
		mark = h.goFile(digest)
	})
	return mark, digest
}

// ordered runs `deal shop order` and returns its result; every one but
// placed_and_paid exits as a pause.
func ordered(t *testing.T, hold, check string) map[string]any {
	t.Helper()
	out, err := invoke(t, "", orderArgs(t, hold, check, shopPeople)...)
	got := decodeOut(t, out)
	if got["result"] == shopPlaced {
		require.NoError(t, err)
	} else {
		require.ErrorIs(t, err, cli.ErrPaused)
	}
	assert.NotContains(t, out, shopSecret)
	assert.NotContains(t, out, shopNonce)
	assert.NotContains(t, out, shopKey)
	return got
}

func partResult(got map[string]any, part string) any {
	parts, _ := got["compared"].([]any)
	for _, p := range parts {
		if m := p.(map[string]any); m["part"] == part {
			return m["result"]
		}
	}
	return nil
}

// stopAt ends the next run the nth time it comes to a named point, as a killed
// process would end.
func stopAt(t *testing.T, point string, nth int, run func()) {
	t.Helper()
	seams := shopSeamsOf(testContext(t))
	seams.stop = func(p string) {
		if p == point {
			nth--
		}
		if p == point && nth == 0 {
			panic("stopped at " + p)
		}
	}
	defer setTestContext(t, context.WithValue(testContext(t), shopSeamsKey{}, seams))()
	require.PanicsWithValue(t, "stopped at "+point, run)
}

// Without the right to order, no request at all is made.
func TestShopOrderRefusedMakesNoRequest(t *testing.T) {
	w, hold, dealID, check := shopChecked(t)
	refused := func(people, why string) {
		t.Helper()
		before := len(w.requests)
		out, err := invoke(t, "", orderArgs(t, hold, check, people)...)
		require.Error(t, err, out)
		assert.Contains(t, err.Error(), why)
		assert.Len(t, w.requests, before)
	}
	refused(shopPeople, "not recorded as sent")
	refused(strings.Replace(shopPeople, `{"billing`, `{"payment_method":"cod","billing`, 1), "payment")
	refused(strings.Replace(shopPeople, `{"billing`, `{"payment_data":[],"billing`, 1), "payment")
	// A check that names an order already cannot make a new one.
	sent := check
	check = dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, strings.Replace(shopPay, `"payment_ref_after_payment":true`, `"payment_ref":"T-77"`, 1)))["check_id"].(string)
	refused(shopPeople, "names an order that exists already")
	// That newer check replaced the earlier one: the payment is checked again.
	check = dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, shopPay))["check_id"].(string)
	require.NotEqual(t, sent, check)
	refused(strings.Replace(shopPeople, `"phone":""`, `"phone":"4111 1111 1111 1111"`, 1), "payment data")

	// The send stands without the go: as after a run that only recovered a record.
	dealRun(t, shopSentArgs(dealID, check)...)
	mark, _ := shopGoOf(t, hold, dealID, check)
	require.NoError(t, os.Remove(mark))
	refused(shopPeople, "did not give the go")
}

// A deal whose offer does not call its payment a test gets no order.
func TestShopOrderNeedsATestPayment(t *testing.T) {
	w := newTestShop(t)
	newV1Side(t)
	terms := strings.Replace(shopTerms, `"test_payment": "yes", `, "", 1)
	hold, dealID := shopDealAt(t, storeA, terms, true)
	out := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, strings.Replace(shopPay, `"test_payment": "yes", `, "", 1)))
	before := len(w.requests)
	_, err := invoke(t, "", orderArgs(t, hold, out["check_id"].(string), shopPeople)...)
	require.ErrorContains(t, err, "does not say its payment is a test")
	assert.Empty(t, w.since(before))
}

// A go mark that cannot be written leaves the send as it is, with a warning,
// and no order follows.
func TestShopGoMarkNotWritten(t *testing.T) {
	w, hold, dealID, check := shopChecked(t)
	mark, digest := shopGoOf(t, hold, dealID, check)
	require.NoError(t, os.MkdirAll(filepath.Join(mark, "in-the-way"), 0o700))
	out, err := invoke(t, "", append([]string{"--profile", "deal", "deal"}, shopSentArgs(dealID, check)...)...)
	require.NoError(t, err, out)
	assert.Contains(t, out, "warning: the payment is recorded as sent")
	assert.Contains(t, out, "Order nothing, do not record this payment as settled")
	assert.NotContains(t, out, "--status settled")
	require.NotNil(t, sendRow(t, dealID, digest))
	before := len(w.requests)
	_, err = invoke(t, "", orderArgs(t, hold, check, shopPeople)...)
	require.Error(t, err)
	assert.Len(t, w.requests, before)
}

// The next step of a test payment at a test shop is the order, with a command
// that works as printed, and nothing where deal shop order would refuse it.
func TestShopSentNamesTheOrder(t *testing.T) {
	order := regexp.MustCompile(`deal shop order --hold (\S+) --check (\S+) --input`)

	w, hold, dealID, check := shopChecked(t)
	next := dealRun(t, shopSentArgs(dealID, check)...)["next"].(string)
	named := order.FindStringSubmatch(next)
	require.NotNil(t, named, next)
	assert.Equal(t, hold, named[1])
	assert.NotContains(t, next, "--status settled")
	// The output was lost: a second --sent is refused and names the order too.
	again := v1Err(t, shopSentArgs(dealID, check)...)
	assert.Contains(t, again, "nothing was sent again")
	assert.Equal(t, named[0], order.FindString(again))
	assert.NotContains(t, again, "--status settled")
	assert.Equal(t, "send_in_flight", refusedCode(t, shopSentArgs(dealID, check)...))
	assert.Equal(t, shopPlaced, ordered(t, named[1], named[2])["result"])
	// The order's answer was lost: the same command finds what became of it.
	assert.Equal(t, named[0], order.FindString(v1Err(t, shopSentArgs(dealID, check)...)))
	assert.Equal(t, 1, w.count(askOrder))

	t.Run("a folder that cannot be read", func(t *testing.T) {
		_, hold, dealID, check := shopChecked(t)
		withSession(t, func(s *dealSession) {
			require.NoError(t, os.WriteFile(filepath.Join(s.shopRoot(), hold, "shop.json"), []byte("{"), 0o600))
		})
		next := dealRun(t, shopSentArgs(dealID, check)...)["next"].(string)
		again := v1Err(t, shopSentArgs(dealID, check)...)
		for _, said := range []string{next, again} {
			assert.Contains(t, said, "cannot be read")
			assert.Contains(t, said, "Order nothing, do not record this payment as settled")
			assert.NotContains(t, said, "--status settled")
		}
	})

	// The order exists already, so the payment is recorded next.
	t.Run("order number known", func(t *testing.T) {
		_, _, dealID, _ := shopChecked(t)
		check := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, strings.Replace(shopPay, `"payment_ref_after_payment":true`, `"payment_ref":"T-77"`, 1)))["check_id"].(string)
		assert.Contains(t, dealRun(t, shopSentArgs(dealID, check)...)["next"], "--status settled")
	})
	t.Run("no folder", func(t *testing.T) {
		newTestShop(t)
		_, dealID := shopAgreed(t)
		check := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, shopPay))["check_id"].(string)
		assert.Contains(t, dealRun(t, shopSentArgs(dealID, check)...)["next"], "--status settled")
	})
}

// A cart that is not what was approved leads to no order request.
func TestShopCartChangedAfterSent(t *testing.T) {
	w, hold, _, check := shopSent(t)
	for part, change := range map[string]func(){
		"total":          func() { w.total = "4600" },
		"currency":       func() { w.currency = "EUR" },
		"quantity":       func() { w.quantity = 2 },
		"item":           func() { w.name = "other lamp" },
		"article_number": func() { w.sku = "LAMP-2" },
	} {
		w.name, w.sku, w.quantity, w.total, w.currency = "lamp", "LAMP-1", 1, "4500", "USD"
		change()
		before := len(w.requests)
		got := ordered(t, hold, check)
		assert.Equal(t, []string{askCart}, w.since(before), part)
		assert.Equal(t, shopNotOrdered, got["result"], part)
		assert.Equal(t, "different", partResult(got, part), part)
	}
	w.name, w.sku, w.quantity, w.total, w.currency, w.variation = "lamp", "LAMP-1", 1, "4500", "USD", `{"attribute":"Size"}`
	before := len(w.requests)
	assert.Equal(t, shopNotOrdered, ordered(t, hold, check)["result"])
	assert.Equal(t, []string{askCart}, w.since(before))
	// Two lines, the first of them the approved one.
	w.variation, w.second = "", `,{"id":13,"name":"bulb","sku":"BULB-1","quantity":1,"variation":[],"prices":{"price":"0"}}`
	before = len(w.requests)
	assert.Equal(t, shopNotOrdered, ordered(t, hold, check)["result"])
	assert.Equal(t, []string{askCart}, w.since(before))
	assert.Zero(t, w.count("POST "+wooCheckout))
}

// What the shop answers to the one order request, and what follows.
func TestShopOrderResults(t *testing.T) {
	refuse := func(status int, body string) func(w *testShop) {
		return func(w *testShop) {
			w.checkout = func(rw http.ResponseWriter, _ *http.Request) { w.say(rw, status, body) }
		}
	}
	for name, c := range map[string]struct {
		set  func(w *testShop)
		want string
	}{
		"lower total":   {func(w *testShop) { w.orderTotal = "4400" }, shopDifferent},
		"other item":    {func(w *testShop) { w.checkout = w.changed(func() { w.name = "other lamp" }) }, shopDifferent},
		"other number":  {func(w *testShop) { w.checkout = w.changed(func() { w.sku = "LAMP-2" }) }, shopDifferent},
		"other money":   {func(w *testShop) { w.checkout = w.changed(func() { w.currency = "EUR" }) }, shopDifferent},
		"another order": {func(w *testShop) { w.orderID = 78 }, shopUnknown},
		"lost": {func(w *testShop) {
			w.checkout = func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }
		}, shopUnknown},
		"on hold":       {func(w *testShop) { w.orderStatus = "on-hold" }, shopNotPaid},
		"higher total":  {refuse(409, `{"code":"woocommerce_rest_checkout_total_mismatch","data":{"status":409}}`), shopRefused},
		"bad parameter": {refuse(400, `{"code":"rest_invalid_param","data":{"status":400}}`), shopRefused},
		"other 4xx":     {refuse(400, `{"code":"woocommerce_rest_payment_error","data":{"status":400}}`), shopUnknown},
		"server error":  {refuse(500, `oops`), shopUnknown},
		"no key":        {refuse(200, `{"order_id":77,"status":"processing"}`), shopUnknown},
		"empty":         {refuse(200, ``), shopUnknown},
		"too large":     {refuse(200, strings.Repeat("x", maxWrappedObject+1)), shopUnknown},
	} {
		t.Run(name, func(t *testing.T) {
			w, hold, dealID, check := shopSent(t)
			c.set(w)
			first := []string{askCart, askOrder}
			again := []string{}
			if c.want == shopDifferent || c.want == shopNotPaid || name == "another order" {
				first, again = append(first, askBack), []string{askBack}
			}
			before := len(w.requests)
			got := ordered(t, hold, check)
			assert.Equal(t, c.want, got["result"], "%v", got)
			assert.Equal(t, first, w.since(before))
			// Run again, it says the same and orders nothing.
			before = len(w.requests)
			assert.Equal(t, c.want, ordered(t, hold, check)["result"])
			assert.Equal(t, again, w.since(before))

			// The payment is not closed as failed while the shop has an order, and
			// one that is not known only on the person's word.
			failed := []string{"settle", "--deal", dealID, "--check", check, "--status", "failed", "--rail", "simulated", "--out", filepath.Join(t.TempDir(), "leg.json")}
			word := append(slices.Clone(failed), "--no-order", "the shop has none")
			switch {
			case c.want == shopRefused:
				assert.Contains(t, v1Err(t, word...), "that is not so here")
				dealRun(t, failed...)
			case c.want == shopUnknown && name != "no key" && name != "another order":
				assert.Contains(t, got["next"], "--no-order")
				assert.Contains(t, v1Err(t, failed...), "it is not known whether the shop has an order")
				dealRun(t, word...)
			default:
				assert.NotContains(t, got["next"], "not known whether")
				assert.NotContains(t, got["next"], "--no-order")
				assert.Contains(t, v1Err(t, failed...), "the shop has an order")
				assert.Contains(t, v1Err(t, word...), "the shop has an order")
			}
		})
	}
}

// Wherever a run stops, all runs together send one order request at most.
func TestShopOrderStopped(t *testing.T) {
	for name, c := range map[string]struct {
		point  string
		nth    int
		result string
		posts  int
		first  []string // what the stopped run asked for
		again  []string // and the next
	}{
		"after the cart's answer":    {"answer received", 1, shopPlaced, 1, []string{askCart}, []string{askCart, askOrder, askBack}},
		"writing the order's answer": {"before rename 5.answer", 1, shopUnknown, 1, []string{askCart, askOrder}, []string{}},
		"after the cart is sealed":   {"answer sealed", 1, shopPlaced, 1, []string{askCart}, []string{askCart, askOrder, askBack}},
		"before the request":         {"order state written", 1, shopUnknown, 0, []string{askCart}, []string{}},
		"after the order's answer":   {"answer received", 2, shopUnknown, 1, []string{askCart, askOrder}, []string{}},
		"after the order is sealed":  {"answer sealed", 2, shopPlaced, 1, []string{askCart, askOrder}, []string{askBack}},
		"after it is read back":      {"answer received", 3, shopPlaced, 1, []string{askCart, askOrder, askBack}, []string{askBack}},
	} {
		t.Run(name, func(t *testing.T) {
			w, hold, _, check := shopSent(t)
			start := len(w.requests)
			stopAt(t, c.point, c.nth, func() { _, _ = invoke(t, "", orderArgs(t, hold, check, shopPeople)...) })
			assert.Equal(t, c.first, w.since(start))
			// Another answer kept in between never passes for the order's.
			dealRun(t, "shop", "fetch", "--hold", hold, "/refund_returns/")
			before := len(w.requests)
			assert.Equal(t, c.result, ordered(t, hold, check)["result"])
			assert.Equal(t, c.again, w.since(before))
			assert.Equal(t, c.posts, w.count("POST "+wooCheckout))
		})
	}
}

// The cart's name goes through WordPress's typography and the order's does
// not: each sign it changes reads as the plain one, and nothing else does.
func TestShopNamesFolded(t *testing.T) {
	for raw, shown := range map[string]string{
		`Bob's Mug`:      `Bob&#8217;s Mug`,
		`"Big" mug`:      `&#8220;Big&#8221; mug`,
		"``Big'' mug":    `&#8220;Big&#8221; mug`,
		`6' 2" pole`:     `6&#8242; 2&#8243; pole`,
		`Tea... now`:     `Tea&#8230; now`,
		`Tea -- green`:   `Tea &#8212; green`,
		`Tea---green`:    `Tea&#8212;green`,
		`Tea--green`:     `Tea&#8211;green`,
		`Tea - green`:    `Tea &#8211; green`,
		`Mug (tm)`:       `Mug &#8482;`,
		`Frame 12x8`:     `Frame 12&#215;8`,
		`Salt & pepper`:  `Salt &amp; pepper`,
		`  Lamp   shade`: `Lamp shade`,
	} {
		assert.Equal(t, plainName(raw), plainName(shown), raw)
	}
	assert.NotEqual(t, plainName("Lamp"), plainName("lamp"))
	assert.NotEqual(t, plainName("Lamp 1"), plainName("Lamp 2"))
}

// An article number that cannot be compared exactly, a tag in a name and an
// amount in another unit are never the same.
func TestShopCompareRefuses(t *testing.T) {
	two, three := 2, 3
	doc := func(name, sku string, decimals *int) *wooDoc {
		d := &wooDoc{Items: []wooLine{{Name: name, SKU: sku, Quantity: 1}}}
		d.Totals.Price, d.Totals.Currency, d.Totals.Decimals = "4500", "USD", decimals
		return d
	}
	want := func(name, sku string) approvedOrder {
		return approvedOrder{currency: "USD", item: name, sku: sku, amount: 4500, quantity: 1}
	}
	assert.True(t, shopPartsSame(compareShop(doc("lamp", "A-1", &two), want("lamp", "A-1"))))
	assert.False(t, shopPartsSame(compareShop(doc("lamp", "a-1", &two), want("lamp", "A-1"))), "case counts")
	assert.False(t, shopPartsSame(compareShop(doc("lamp", "A&#8211;1", &two), want("lamp", "A\u20131"))), "a changed sign")
	assert.False(t, shopPartsSame(compareShop(doc("lamp", "A&#45;1", &two), want("lamp", "A-1"))), "compared as sent")
	assert.False(t, shopPartsSame(compareShop(doc("lamp", "", &two), want("lamp", "A-1"))), "no article number")
	assert.False(t, shopPartsSame(compareShop(doc("<b>lamp</b>", "A-1", &two), want("<b>lamp</b>", "A-1"))), "a tag")
	assert.False(t, shopPartsSame(compareShop(doc("lamp", "A-1", &three), want("lamp", "A-1"))), "another unit")
	assert.False(t, shopPartsSame(compareShop(doc("lamp", "A-1", nil), want("lamp", "A-1"))), "no unit")
}

// A check that names no article number gets no order.
func TestShopCheckWithoutArticleNumber(t *testing.T) {
	amount, one := int64(4500), int64(1)
	cb := &xdealv1.CheckBody{AmountMinor: &amount, Terms: &dealprofile.Terms{Item: "lamp", Currency: "USD", Quantity: &one, Conditions: map[string]string{shopSKUCondition: "LAMP-1"}}}
	_, err := approvedIn(cb, shopSKUCondition)
	require.NoError(t, err)
	cb.Terms.Conditions = map[string]string{"test_payment": "yes"}
	_, err = approvedIn(cb, shopSKUCondition)
	require.ErrorContains(t, err, "article number")
}

// Two runs at once send one order request between them.
func TestShopOrderTwoAtOnce(t *testing.T) {
	w, hold, _, check := shopSent(t)
	args := orderArgs(t, hold, check, shopPeople)
	done := make(chan error, 2)
	for range 2 {
		go func() {
			c := testCommand()
			c.SetOut(io.Discard)
			c.SetErr(io.Discard)
			c.SetArgs(args)
			done <- c.ExecuteContext(testContext(t))
		}()
	}
	require.NoError(t, <-done)
	require.NoError(t, <-done)
	assert.Equal(t, 1, w.count("POST "+wooCheckout))
	assert.Equal(t, shopPlaced, ordered(t, hold, check)["result"])
}

// changed answers the order request as usual, after the shop changed something.
func (w *testShop) changed(change func()) http.HandlerFunc {
	return func(rw http.ResponseWriter, _ *http.Request) {
		change()
		w.say(rw, 200, fmt.Sprintf(`{"order_id":77,"order_key":%q,"order_number":"77","billing_address":{"email":%q},"payment_result":{"payment_status":"success"}}`, shopKey, shopBuyerEmail))
	}
}

// A run that only finishes an earlier send's check record gives no go, by a
// second --sent and by --finish-check-record.
func TestShopOrderAfterRecoveryOnly(t *testing.T) {
	for name, again := range map[string]func(dealID, check string) []string{
		"sent again": shopSentArgs,
		"finish": func(dealID, check string) []string {
			return []string{"settle", "--deal", dealID, "--check", check, "--finish-check-record"}
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newTestShop(t)
			hold, dealID := shopAgreed(t)
			dealRun(t, "shop", "seal", "--hold", hold, "--deal", dealID)
			pinAdapter(t, checkerPrints("allow", passFinding), checkerPrints("allow", passFinding), nil)
			out := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, shopPay))
			require.Equal(t, "pass", out["verdict"], "%v", out)
			check := out["check_id"].(string)
			failPublish(t, "check-action-record/v0")
			require.ErrorIs(t, dealRunErr(t, shopSentArgs(dealID, check)...), cli.ErrPending)
			assert.Equal(t, true, dealRun(t, again(dealID, check)...)["recovered"])
			before := len(w.requests)
			_, err := invoke(t, "", orderArgs(t, hold, check, shopPeople)...)
			require.ErrorContains(t, err, "did not give the go")
			assert.Len(t, w.requests, before)
		})
	}
}

// The warning and the order read the go mark the same way: where the mark is
// readable the go stands and nothing is said, whatever the disk's sync said.
func TestShopGoMarkNotSynced(t *testing.T) {
	w, hold, dealID, check := shopChecked(t)
	mark, _ := shopGoOf(t, hold, dealID, check)
	// A folder that cannot be listed takes the file and refuses the sync.
	require.NoError(t, os.Chmod(filepath.Dir(mark), 0o300))
	require.Error(t, syncDir(filepath.Dir(mark)))
	out, err := invoke(t, "", append([]string{"--profile", "deal", "deal"}, shopSentArgs(dealID, check)...)...)
	require.NoError(t, err, out)
	assert.NotContains(t, out, "warning: the payment is recorded as sent")
	require.NoError(t, os.Chmod(filepath.Dir(mark), 0o700))
	assert.Equal(t, shopPlaced, ordered(t, hold, check)["result"])
	assert.Equal(t, 1, w.count(askOrder))
}

// The comparison's source is this tool's own: no note made by hand carries it.
func TestShopCompareSourceReserved(t *testing.T) {
	_, _, dealID, _ := shopChecked(t)
	assert.Contains(t, v1Err(t, "note", "--deal", dealID, "--kind", "evidence", "--input", writeJSON(t, `{"about":"the order","source":"order_compare"}`)), "sealed only by deal shop")
}

// An order number that repeats the order's key is not printed.
func TestShopOrderNumberHoldsNoSecret(t *testing.T) {
	w, hold, _, check := shopSent(t)
	w.orderNumber = "n-" + shopKey
	assert.Equal(t, "77", ordered(t, hold, check)["order_number"])
	// A shop's flag cookie is no secret: the number stays the shop's own.
	b := &shopBuy{h: &shopHold{shopState: shopState{Cookies: map[string]string{wooItemsCookie: "1", "session": "s77"}, Nonce: "n1"}}}
	assert.Equal(t, "WEB-1234", b.printable("WEB-1234", shopKey))
	assert.Empty(t, b.printable("A-s77", shopKey))
	assert.Empty(t, b.printable("A-n1", shopKey))
	assert.Empty(t, b.printable("WEB-abc123", "abc123"), "a short key")
}

// A payment reference may repeat the order number of the shop's own answers. The
// same digits held by another step or as another order's, or anything else in
// the reference, still refuse, and on the page itself nothing changes.
func TestShopOrderNumberAtTheGate(t *testing.T) {
	step := func(kind, about, object string) sealedEvent {
		return sealedEvent{Event: dealEvent{Kind: "evidence", Evidence: &dealEvidence{About: about, Source: wrappedSource,
			Wrapped: &dealWrapped{Type: kind, Octets: wrappedAsTransmitted, Object: []byte(object)}}}}
	}
	placed := step(shopTypeOrder, "answer 5: POST http://store-a.localhost"+wooCheckout+", HTTP 200, received 2026-09-27T18:00:00Z", `{"id":9001,"order_id":739142,"order_number":"739142","billing_address":{"phone":"5550188","last4":"8301"},"payment_result":{"redirect_url":"/order-received/739142/"}}`)
	back := step(shopTypeOrder, "answer 6: GET http://store-a.localhost"+wooOrder+"739142, HTTP 200, received 2026-09-27T18:00:00Z", `{"id":739142,"order_number":"6417","status":"processing"}`)
	own := []sealedEvent{placed, back}
	refused := func(events []sealedEvent, forRef bool, text string) bool {
		secrets, words, places := gateSecretsFor(events, forRef)
		return gateCheck([]byte(text), secrets, words, places, nil, 0) != nil
	}
	assert.False(t, refused(own, true, "739142"))
	assert.True(t, refused(own, false, `{"note":"739142"}`), "elsewhere on the page")
	assert.True(t, refused(own, true, "739142 8301"), "more than the number")
	assert.True(t, refused(own, true, "5550188"))
	assert.True(t, refused(own, true, "9001"), "an id at the checkout is not the order's")
	assert.True(t, refused(own, true, "6417"), "a read-back's own order is the one asked for")
	assert.True(t, refused([]sealedEvent{step(shopTypeOrder, "answer 6: GET http://store-a.localhost"+wooOrder+"77, HTTP 200, received 2026-09-27T18:00:00Z", `{"id":739142}`)}, true, "739142"), "another order than the one asked for")
	assert.True(t, refused([]sealedEvent{placed, back, step(shopTypePage, "answer 1: GET /", `{"account":"739142"}`)}, true, "739142"), "another step")
	assert.True(t, refused([]sealedEvent{placed, back, step(shopTypeOrder, "answer 7: GET http://store-a.localhost"+wooOrder+"900001, HTTP 200, received 2026-09-27T18:00:00Z", `{"id":900001,"previous":"739142"}`)}, true, "739142"), "another order")
	assert.True(t, refused([]sealedEvent{step(shopTypeOrder, "my copy of POST http://store-a.localhost"+wooCheckout+", HTTP 200", `{"order_id":739142}`)}, true, "739142"), "a note in one's own words")
}

// deal note cannot write a note in the words deal shop gives a kept answer.
func TestShopAnswerWordsReserved(t *testing.T) {
	_, _, dealID, _ := shopChecked(t)
	a := &shopAnswer{N: 9, Method: "POST", Address: storeA + wooCheckout, Status: 200, ReceivedAt: cli.Clock().UTC()}
	require.Regexp(t, shopAbout, a.about())
	about, err := json.Marshal(map[string]string{"about": a.about()})
	require.NoError(t, err)
	for kind, why := range map[string]string{"my-copy": "how deal shop names an answer", shopTypeOrder: "for the answers deal shop keeps itself"} {
		assert.Contains(t, v1Err(t, "note", "--deal", dealID, "--kind", "evidence", "--input", writeJSON(t, string(about)),
			"--object", writeJSON(t, `{"order_id":739142}`), "--object-type", kind, "--octets", wrappedAsTransmitted), why)
	}
	for _, kind := range shopTypes {
		for _, object := range [][]string{{"--object", writeJSON(t, `{}`)}, {"--object-digest", strings.Repeat("ab", 32)}} {
			assert.Contains(t, v1Err(t, append([]string{"note", "--deal", dealID, "--kind", "evidence", "--object-type", kind, "--octets", wrappedAsTransmitted}, object...)...), "for the answers deal shop keeps itself")
		}
	}
}

// Of a held web page the share gate reads what a person sees or a form or a
// link holds, not the page's layout. Anything that is not a whole page, and any
// other held object, is read in full.
func TestShopPageAtTheGate(t *testing.T) {
	media := "text/html; charset=UTF-8"
	held := func(kind, object string) sealedEvent {
		return sealedEvent{Event: dealEvent{Kind: "evidence", Evidence: &dealEvidence{About: "answer", Source: wrappedSource,
			Wrapped: &dealWrapped{Type: kind, Octets: wrappedAsTransmitted, Object: []byte(object), Media: media}}}}
	}
	page := func(body string) string { return fmt.Sprintf(shopStockPage, body) }
	refused := func(text string, events ...sealedEvent) bool {
		secrets, words, places := gateSecretsFor(events, false)
		return gateCheck([]byte(text), secrets, words, places, nil, 0) != nil
	}
	const phone = "2175550188"
	copied := `{"note":"` + phone + `"}`

	// Every number of the stock page that still counts.
	secrets, _, _ := gateSecretsFor([]sealedEvent{held(shopTypePage, page("Lamp"))}, false)
	assert.ElementsMatch(t, []string{"0567", "1024", "1200", "1024x1024", "1200w"}, secrets, "a notice's id and the pictures' sizes")
	for _, layout := range []string{"000000", "1500", "2000", "9999", "838873", "521362", "604800"} {
		assert.False(t, refused(layout, held(shopTypePage, page("Lamp"))), layout)
		assert.True(t, refused(layout, held(shopTypeCart, page("Lamp"))), "%s in another held object", layout)
	}

	for name, body := range map[string]string{
		"seen":               "Call " + phone,
		"split by markup":    "Call <b>217</b>555<i>0188</i>",
		"beside another":     "<td>" + phone + "</td><td>42</td>",
		"spaced, in a cell":  "<td>217 555 01 88</td><td>42</td>",
		"before a number":    "Call " + phone + " 2 times",
		"written as codes":   "&#50;175550188",
		"hidden field":       `<input type="hidden" name="phone" value="` + phone + `">`,
		"typed field":        `<input name="phone" value="(217) 555-0188">`,
		"text area":          "<textarea>" + phone + "</textarea>",
		"select":             `<select><option value="` + phone + `" selected>home</option></select>`,
		"a link's query":     `<a href="/account/?phone=` + phone + `">x</a>`,
		"an encoded query":   `<a href="/account/?phone=%32175550188">x</a>`,
		"a phone link":       `<a href="tel:` + phone + `">x</a>`,
		"a picture's name":   `<img src="/customer/` + phone + `.png">`,
		"a spaced query":     `<img src="/photo?name=Pat Buyer&amp;phone=` + phone + `">`,
		"a picture's query":  `<img src="/p.gif?phone=` + phone + `">`,
		"in its candidates":  `<img srcset="/p.gif 1x, /p.gif?phone=` + phone + ` 2x">`,
		"a frame's address":  `<iframe src="/customer/` + phone + `/receipt"></iframe>`,
		"a page's own link":  `<link rel="canonical" href="/account?phone=` + phone + `">`,
		"another attribute":  `<p data-phone="` + phone + `">x</p>`,
		"a comment":          "<!-- " + phone + " -->",
		"a closed style":     "<svg><style/></svg><p>call " + phone + "</p><style>x</style>",
		"a closed script":    "<svg><script/></svg><p>call " + phone + "</p><script>x</script>",
		"style in a drawing": "<svg><style><p>call " + phone + "</p></style></svg>",
		"a closed drawing":   "<svg><![CDATA[ > </svg> ]]><style><p>call " + phone + "</p></style></svg>",
		"a noscript's end":   "<noscript><style></noscript><p>call " + phone + "</p><style>x</style>",
		"style in a formula": "<math><mi></mi><style><p>call " + phone + "</p></style></math>",
	} {
		assert.True(t, refused(copied, held(shopTypePage, page(body))), name)
	}

	// Not caught: a number that only a script holds. One the deal knows is
	// caught as ever, and so is any number of a page that does not end.
	script := held(shopTypePage, page("<script>var phone="+phone+"</script>"))
	assert.False(t, refused(copied, script))
	told := sealedEvent{Event: dealEvent{Kind: "message", Message: &dealMessage{Text: "my phone is " + phone}}}
	assert.True(t, refused(copied, script, told))
	for name, object := range map[string]string{
		"open script": "<html><script>var phone=" + phone,
		"open tag":    `<html><p class="` + phone,
		"no page":     `{"style":"<style>` + phone + `</style>"}`,
	} {
		assert.True(t, refused(copied, held(shopTypePage, object)), name)
	}
	// What the shop did not declare a page, or nobody did, is read in full.
	for _, media = range []string{"text/plain", "application/json", ""} {
		assert.True(t, refused(copied, held(shopTypePage, page("<style>"+phone+"</style>"))), media)
	}
}

// A refused order request says nothing of a browser that ran in the same folder.
func TestShopFailedAfterABrowser(t *testing.T) {
	for name, set := range map[string]func(w *testShop){
		"refused": func(w *testShop) {
			w.checkout = func(rw http.ResponseWriter, _ *http.Request) {
				w.say(rw, 400, `{"code":"rest_invalid_param","data":{"status":400}}`)
			}
		},
		"another cart": func(w *testShop) { w.sku = "LAMP-2" },
	} {
		t.Run(name, func(t *testing.T) {
			w, hold, dealID, check := shopSent(t)
			set(w)
			withSession(t, func(s *dealSession) {
				require.NoError(t, os.WriteFile(filepath.Join(s.shopRoot(), hold, shopWatchFile), nil, 0o600))
			})
			got := ordered(t, hold, check)
			require.Contains(t, []any{shopRefused, shopNotOrdered}, got["result"], "%v", got)
			assert.Contains(t, got["next"], `--status failed --no-order "THEIR WORDS" --rail simulated --out FILE once they have looked`)
			failed := []string{"settle", "--deal", dealID, "--check", check, "--status", "failed", "--rail", "simulated", "--out", filepath.Join(t.TempDir(), "leg.json")}
			assert.Contains(t, v1Err(t, failed...), "it is not known whether")
			dealRun(t, append(failed, "--no-order", "the shop has none")...)
		})
	}
}

// A folder that cannot be read holds up only a payment to a test shop, whose
// folder it may be.
func TestShopFailedBesideADamagedFolder(t *testing.T) {
	for origin, asks := range map[string]bool{storeA: true, "https://shop.example": false} {
		t.Run(origin, func(t *testing.T) {
			_, hold, dealID, check := shopSent(t)
			withSession(t, func(s *dealSession) {
				require.NoError(t, os.WriteFile(filepath.Join(s.shopRoot(), hold, shopStateFile), []byte("{"), 0o600))
				_, err := s.db.ExecContext(t.Context(), `UPDATE deal_v1_sends SET ref_json=replace(ref_json, ?, ?)`, storeA, origin)
				require.NoError(t, err)
			})
			if asks {
				assert.Contains(t, v1Err(t, "settle", "--deal", dealID, "--check", check, "--status", "failed", "--rail", "simulated", "--out", filepath.Join(t.TempDir(), "leg.json")), "it is not known whether")
				return
			}
			shopLeg(t, dealID, check, "failed")
		})
	}
}
