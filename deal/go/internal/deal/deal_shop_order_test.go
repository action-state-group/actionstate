// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// shopChecked is a purchase up to its passed pay check, before --sent.
func shopChecked(t *testing.T) (w *testShop, hold, dealID, check string) {
	t.Helper()
	w = newTestShop(t)
	hold, dealID = shopAgreed(t)
	dealRun(t, "shop", "seal", "--hold", hold, "--deal", dealID)
	out := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, shopPay))
	require.Equal(t, "pass", out["verdict"], "%v", out)
	return w, hold, dealID, out["check_id"].(string)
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
	shopStop = func(p string) {
		if p == point {
			nth--
		}
		if p == point && nth == 0 {
			shopStop = func(string) {}
			panic("stopped at " + p)
		}
	}
	t.Cleanup(func() { shopStop = func(string) {} })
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
	refused(strings.Replace(shopPeople, `"phone":""`, `"phone":"4111 1111 1111 1111"`, 1), "payment data")

	// The send stands without the go: as after a run that only recovered a record.
	dealRun(t, shopSentArgs(dealID, check)...)
	mark, _ := shopGoOf(t, hold, dealID, check)
	require.NoError(t, os.Remove(mark))
	refused(shopPeople, "did not give the go")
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
	require.NotNil(t, sendRow(t, dealID, digest))
	before := len(w.requests)
	_, err = invoke(t, "", orderArgs(t, hold, check, shopPeople)...)
	require.Error(t, err)
	assert.Len(t, w.requests, before)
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
		got := ordered(t, hold, check)
		assert.Equal(t, shopNotOrdered, got["result"], part)
		assert.Equal(t, "different", partResult(got, part), part)
	}
	w.name, w.sku, w.quantity, w.total, w.currency, w.variation = "lamp", "LAMP-1", 1, "4500", "USD", `{"attribute":"Size"}`
	assert.Equal(t, shopNotOrdered, ordered(t, hold, check)["result"])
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
		"on hold":       {func(w *testShop) { w.orderStatus = "on-hold" }, shopNotPaid},
		"higher total":  {refuse(409, `{"code":"woocommerce_rest_checkout_total_mismatch","data":{"status":409}}`), shopRefused},
		"bad parameter": {refuse(400, `{"code":"rest_invalid_param","data":{"status":400}}`), shopRefused},
		"other 4xx":     {refuse(400, `{"code":"woocommerce_rest_payment_error","data":{"status":400}}`), shopUnknown},
		"server error":  {refuse(500, `oops`), shopUnknown},
		"empty":         {refuse(200, ``), shopUnknown},
		"too large":     {refuse(200, strings.Repeat("x", maxWrappedObject+1)), shopUnknown},
	} {
		t.Run(name, func(t *testing.T) {
			w, hold, _, check := shopSent(t)
			c.set(w)
			got := ordered(t, hold, check)
			assert.Equal(t, c.want, got["result"], "%v", got)
			// Run again, it says the same and orders nothing.
			assert.Equal(t, c.want, ordered(t, hold, check)["result"])
			assert.Equal(t, 1, w.count("POST "+wooCheckout))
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
	}{
		"after the cart's answer":   {"answer received", 1, shopPlaced, 1},
		"after the cart is sealed":  {"answer sealed", 1, shopPlaced, 1},
		"before the request":        {"order state written", 1, shopUnknown, 0},
		"after the order's answer":  {"answer received", 2, shopUnknown, 1},
		"after the order is sealed": {"answer sealed", 2, shopPlaced, 1},
		"after it is read back":     {"answer received", 3, shopPlaced, 1},
	} {
		t.Run(name, func(t *testing.T) {
			w, hold, _, check := shopSent(t)
			stopAt(t, c.point, c.nth, func() { _, _ = invoke(t, "", orderArgs(t, hold, check, shopPeople)...) })
			assert.Equal(t, c.result, ordered(t, hold, check)["result"])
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
	assert.False(t, shopPartsSame(compareShop(doc("lamp", "", &two), want("lamp", "A-1"))), "no article number")
	assert.False(t, shopPartsSame(compareShop(doc("<b>lamp</b>", "A-1", &two), want("<b>lamp</b>", "A-1"))), "a tag")
	assert.False(t, shopPartsSame(compareShop(doc("lamp", "A-1", &three), want("lamp", "A-1"))), "another unit")
	assert.False(t, shopPartsSame(compareShop(doc("lamp", "A-1", nil), want("lamp", "A-1"))), "no unit")
}

// A check that names no article number gets no order.
func TestShopCheckWithoutArticleNumber(t *testing.T) {
	_, err := approvedIn(&xdealv1.CheckBody{})
	require.ErrorContains(t, err, "article number")
}

// Two runs at once send one order request between them.
func TestShopOrderTwoAtOnce(t *testing.T) {
	w, hold, _, check := shopSent(t)
	args := orderArgs(t, hold, check, shopPeople)
	done := make(chan struct{}, 2)
	for range 2 {
		go func() {
			c := testCommand()
			c.SetOut(io.Discard)
			c.SetErr(io.Discard)
			c.SetArgs(args)
			_ = c.ExecuteContext(t.Context())
			done <- struct{}{}
		}()
	}
	<-done
	<-done
	assert.Equal(t, 1, w.count("POST "+wooCheckout))
	assert.Equal(t, shopPlaced, ordered(t, hold, check)["result"])
}
