package deal

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/action-state-group/capsule-evidence/go/store/adapter"
	"github.com/action-state-group/capsule-evidence/go/store/adapter/ucp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOrderPageAddress(t *testing.T) {
	const shop, test = "https://shop.example", "http://store-a.localhost"
	way := &ucpWay{Transport: ucpMCP, Endpoint: "https://shop.myshopify.example/api/ucp/mcp"}
	for address, secrets := range map[string][]string{
		"https://shop.example/orders/tok_EN-1":                       {"tok_EN-1"},
		"https://shop.example/70/orders/token1/authenticate?key=k-9": {"k-9", "token1"},
		"https://shop.myshopify.example/70/orders/token1":            {"token1"},
		"https://shop.example/checkout/order-received/77/?key=k-9":   {"k-9"},
	} {
		p, err := orderPageOf(shop, way, address)
		require.NoError(t, err, address)
		assert.Equal(t, address, p.address)
		assert.Equal(t, append([]string{address}, secrets...), p.secrets)
	}
	p, err := orderPageOf(test, nil, test+"/checkout/order-received/77/?key=k-9")
	require.NoError(t, err)
	assert.NotContains(t, p.secrets, "77", "the order's own number is no secret")

	for name, address := range map[string]string{
		"nothing":                     "",
		"no host":                     "/orders/token1",
		"http at a real shop":         "http://shop.example/orders/token1",
		"another host":                "https://other.example/orders/token1",
		"another port":                "https://shop.example:8443/orders/token1",
		"a user":                      "https://me@shop.example/orders/token1",
		"a fragment":                  "https://shop.example/orders/token1#x",
		"a query that cancels":        "https://shop.example/checkout/order-received/77/?key=k&cancel_order=true",
		"a query that adds":           "https://shop.example/orders/token1?add-to-cart=9",
		"two keys":                    "https://shop.example/orders/token1?key=a&key=b",
		"an unknown path":             "https://shop.example/account/orders",
		"something before a form":     "https://shop.example/cancel/orders/token1",
		"something after a form":      "https://shop.example/orders/token1/cancel",
		"an escaped slash":            "https://shop.example/orders/token1%2Fcancel",
		"a line's end after the form": "https://shop.example/orders/token1%0A",
		"a form with dots":            "https://shop.example/orders/../cancel",
		"this machine":                "http://store-a.localhost/orders/token1",
	} {
		p, err := orderPageOf(shop, way, address)
		assert.Nil(t, p, name)
		assert.Equal(t, errOrderPage, err, name)
	}
	_, err = orderPageOf(test, way, "https://shop.myshopify.example/orders/token1")
	assert.Error(t, err, "a test shop's page is on that shop")
}

func TestOrderParts(t *testing.T) {
	part := func(results ...string) (out []shopPart) {
		for _, r := range results {
			out = append(out, shopPart{Result: r})
		}
		return out
	}
	assert.Equal(t, partsSame, orderParts(part("missing", "same", "missing")))
	assert.Equal(t, partsDifferent, orderParts(part("same", "different", "missing")))
	assert.Equal(t, partsNone, orderParts(part("missing", "missing")), "never the same")
	assert.Equal(t, partsNone, orderParts(nil))
}

func TestHoldsPayment(t *testing.T) {
	const card = "4111 1111 1111 1111"
	const paid = `,"payment":{"instruments":[{"id":"pi_1"}]}`
	checkout := func(member string) string { return `{"id":"c1","status":"completed"` + member + `}` }
	inTool := func(s string) string {
		return `{"jsonrpc":"2.0","id":1,"result":{"structuredContent":` + s + `}}`
	}
	inText := func(s string) string {
		text, err := json.Marshal(s)
		require.NoError(t, err)
		return `{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":` + string(text) + `}]}}`
	}
	for name, c := range map[string]struct {
		body string
		want bool
	}{
		"a checkout":                     {checkout(""), false},
		"its empty payment":              {checkout(`,"payment":{"instruments":[]}`), false},
		"its payment":                    {checkout(paid), true},
		"another case":                   {checkout(`,"Payment":"pi_1"`), true},
		"a tool's result":                {inTool(checkout("")), false},
		"a payment in it":                {inTool(checkout(paid)), true},
		"a tool's text":                  {inText(checkout("")), false},
		"a payment in it, text only":     {inText(checkout(paid)), true},
		"a payment inside the order":     {checkout(`,"order":{"id":"77"` + paid + `}`), true},
		"the names of the ways to pay":   {checkout(`,"payment_handlers":[{"id":"card"}]`), false},
		"a card number beside it":        {checkout(`,"note":"` + card + `"`), true},
		"a page":                         {"<html><body><h1>Order 77</h1><p>Thank you. Total $64.00, 31 December 2026</p></body></html>", false},
		"a page with the last four":      {"<p>Paid with the card ending in 1111</p>", false},
		"a page with a card number":      {"<p>" + card + "</p>", true},
		"a card number between tags":     {"<p>4111<span> 1111</span><b> 1111</b> 1111</p>", true},
		"a card number in a page's code": {"<script>var c='4111111111111111'</script><p>Thank you</p>", true},
	} {
		assert.Equal(t, c.want, holdsPayment([]byte(c.body)), name)
	}
}

func TestOrderReadingNext(t *testing.T) {
	const settle = "deal settle --deal D --check C"
	same, missing := []shopPart{{Result: "same"}}, []shopPart{{Result: "missing"}}
	for name, c := range map[string]struct {
		r         orderReading
		has, hasn []string
	}{
		"shown":                      {orderReading{result: readShown, parts: same, number: "1042"}, []string{"placed, not that it was paid", "Ask the person", settle + " --status settled --payment-ref 1042 --out FILE", "stays open"}, []string{"simulated"}},
		"shown without a total":      {orderReading{result: readShown, parts: missing}, []string{"its total could not be compared", "Ask the person", "--no-payment-ref"}, nil},
		"a number like a card's":     {orderReading{result: readShown, parts: same, number: "4111111111111111"}, []string{"--no-payment-ref"}, []string{"4111"}},
		"a number not for a command": {orderReading{result: readShown, parts: same, number: "1042; rm"}, []string{"--payment-ref THE_ORDER_NUMBER"}, []string{"rm"}},
		"a test order, paid":         {orderReading{result: readShown, parts: same, number: "77", testPaid: true}, []string{"--payment-ref 77 --rail simulated"}, []string{"Ask the person"}},
		"settled, not compared":      {orderReading{result: readShown, parts: missing, checkout: true, settled: "31 December 2026"}, []string{"its total could not be compared", "cancelled or refunded since", "stays recorded"}, []string{"as approved"}},
		"settled at the Store API":   {orderReading{result: readShown, parts: same, settled: "31 December 2026"}, []string{"still shows the order as approved", "stays recorded"}, []string{"refunded"}},
		"different":                  {orderReading{result: readDifferent, parts: same, number: "77"}, []string{"both values", "stays open", "do not buy again for it"}, []string{"--status"}},
		"a checkout in work":         {orderReading{result: readPending, checkout: true}, []string{"has not finished taking the order. Tell the person", "stays open", "again later"}, []string{"--status"}},
		"settled, not paid there":    {orderReading{result: readPending, settled: "31 December 2026"}, []string{"does not yet show it as paid. Tell the person: the record says settled on 31 December 2026", "stays recorded"}, []string{"--status"}},
		"pending":                    {orderReading{result: readPending}, []string{"stays open", "again later"}, []string{"--status"}},
		"not shown":                  {orderReading{result: readNotShown}, []string{"does not say that there is none", "email", "stays open"}, []string{"--status", "failed"}},
		"no order":                   {orderReading{result: readNoOrder}, []string{"no order found for this check. This tool sent nothing", "Ask the person whether an order was placed on the shop's own pages. If so, do not buy again for it. If not, a new purchase needs a new approval from the person"}, []string{"--status", "stays"}},
	} {
		got := c.r.next(settle)
		for _, want := range c.has {
			assert.Contains(t, got, want, name)
		}
		for _, not := range c.hasn {
			assert.NotContains(t, got, not, name)
		}
	}
	// Settled stays settled, and nothing speaks of an open payment.
	for _, result := range []string{readShown, readDifferent, readPending, readNotShown} {
		for _, parts := range [][]shopPart{same, missing} {
			got := orderReading{result: result, parts: parts, number: "77", settled: "31 December 2026"}.next(settle)
			assert.Contains(t, got, "settled on 31 December 2026", result)
			for _, not := range []string{"open", "deal settle", "Ask the person", "failed"} {
				assert.NotContains(t, got, not, result)
			}
		}
	}
}

const (
	statusToken = "tokensecret0009"
	statusKey   = "pagesecret0009"
)

// ordersIt makes the checkout an order, whose status page is on the shop.
func (w *ucpShop) ordersIt(origin string, more ...string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.edits = append([]string{`"status":"` + ucpReady + `"`, `"status":"` + ucpCompleted + `"`, `"status":"` + ucpEscalation + `"`, `"status":"` + ucpCompleted + `"`,
		`"messages":[]`, `"messages":[],"order":{"id":"1001","permalink_url":"` + origin + `/orders/` + statusToken + `/authenticate?key=` + statusKey + `"}`}, more...)
	if w.page == nil {
		w.page = func(rw http.ResponseWriter, _ *http.Request) {
			rw.Header().Set("Content-Type", "text/html; charset=UTF-8")
			_, _ = io.WriteString(rw, "<p>Order #1001 is confirmed.</p>")
		}
	}
}

func (b *ucpBuy) read() (map[string]any, error) {
	b.t.Helper()
	return b.run("shop", "order", "--hold", b.hold, "--check", b.check)
}

func (b *ucpBuy) settled() {
	b.t.Helper()
	b.must("settle", "--deal", b.dealID, "--check", b.check, "--status", "settled", "--rail", b.rail(), "--payment-ref", "1001", "--out", filepath.Join(b.t.TempDir(), "leg.json"))
}

// folderHolds is whether a file of the folder holds text.
func folderHolds(t *testing.T, hold, text string) (held bool) {
	t.Helper()
	withSession(t, func(s *dealSession) {
		require.NoError(t, filepath.WalkDir(filepath.Join(s.shopRoot(), hold), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			raw, err := os.ReadFile(path)
			held = held || bytes.Contains(raw, []byte(text))
			return err
		}))
	})
	return held
}

func orderPageResult(got map[string]any) any {
	page, _ := got["order_page"].(map[string]any)
	return page["result"]
}

// An order at a shop over UCP, read after the person was given the link, again
// once the payment settled, and again when the shop changed it.
func TestUCPOrderReadAgain(t *testing.T) {
	for name, c := range map[string]struct{ transport, origin string }{
		"test shop, mcp": {ucpMCP, storeA}, "test shop, rest": {ucpREST, storeA}, "real shop": {ucpMCP, ucpRealShop},
	} {
		t.Run(name, func(t *testing.T) {
			w := newUCPShop(t, c.transport, c.origin == ucpRealShop)
			b := ucpAgreed(t, w, c.origin).approved()
			_, err := b.read()
			require.ErrorContains(t, err, "not recorded as sent")
			b.send()
			_, err = b.link()
			require.NoError(t, err)
			b.said = "" // the link is given on purpose; no reading gives it

			got, err := b.read()
			require.ErrorIs(t, err, cli.ErrPaused)
			require.Equal(t, readNotShown, got["result"], "the person may have paid: %v", got)
			require.Contains(t, got["next"], "do not buy again for it")

			w.ordersIt(c.origin)
			writes := w.count(ucpDoCreate) + w.count(ucpDoUpdate) + w.count(ucpDoComplete)
			got, err = b.read()
			require.NoError(t, err)
			assert.Equal(t, readShown, got["result"], "%v", got)
			assert.Equal(t, "open", got["payment"])
			assert.Equal(t, "1001", got["order_number"])
			assert.Contains(t, got["next"], "not that it was paid")
			assert.Equal(t, "kept", orderPageResult(got))
			_, err = b.compare()
			require.Error(t, err, "an order is there")

			b.settled()
			got, err = b.read()
			require.NoError(t, err)
			assert.Equal(t, "settled", got["payment"])
			assert.Contains(t, got["next"], "The answer does not say whether the order was cancelled or refunded since. Ask the person to look at the shop's page or its email for that. The payment stays recorded as settled on")

			w.ordersIt(c.origin, `"type":"total","amount":4500`, `"type":"total","amount":0`)
			got, err = b.read()
			require.ErrorIs(t, err, cli.ErrPaused)
			assert.Equal(t, readDifferent, got["result"])
			assert.Equal(t, "different", partResult(got, "total"))
			assert.Equal(t, "settled", got["payment"])
			assert.Contains(t, got["next"], "The record of the payment stays as it is")

			b.hides(statusToken, statusKey)
			assert.Equal(t, writes, w.count(ucpDoCreate)+w.count(ucpDoUpdate)+w.count(ucpDoComplete), "reading placed or changed nothing")
			for _, se := range withSessionEvents(t, b.dealID) {
				if e := se.Event.Evidence; e != nil {
					assert.NotContains(t, e.About+e.Detail, statusToken)
					assert.NotContains(t, e.About+e.Detail, statusKey)
				}
			}
			for _, audience := range skuCopies[:2] { // no adjudicator is named
				copied, err := skuCopy(t, b.dealID, audience)
				require.NoError(t, err, audience)
				for _, own := range []string{"carrier_headers", shopTypeCheckout, "HTTP/1.1"} {
					assert.NotContains(t, copied, own, audience)
				}
			}
		})
	}
}

// Without --input nothing can place an order, also where none is found.
func TestShopOrderReadPlacesNone(t *testing.T) {
	w := newUCPShop(t, ucpREST, false)
	b := ucpAgreed(t, w, storeA).approved()
	b.send()
	for range 2 {
		got, err := b.read()
		require.ErrorIs(t, err, cli.ErrPaused)
		assert.Equal(t, "the shop doesn't show this order as approved: do what next says", cli.SafeError(err), "no approval is missing")
		assert.Equal(t, readNoOrder, got["result"])
		assert.Contains(t, got["next"], "no order found for this check")
	}
	assert.Zero(t, w.count(ucpDoComplete))
	assert.Equal(t, 1, w.count(ucpDoCreate))

	s, hold, _, check := shopSent(t)
	from := len(s.requests)
	got, err := dealRunOut(t, "shop", "order", "--hold", hold, "--check", check)
	require.ErrorIs(t, err, cli.ErrPaused)
	assert.Equal(t, readNoOrder, got["result"])
	assert.Empty(t, s.since(from), "nothing to ask the shop for")
	assert.Empty(t, s.posted)
	_, err = dealRunOut(t, "shop", "order", "--hold", hold, "--check", check, "--input", "")
	require.Error(t, err, "an empty --input is no reading")
	require.NotContains(t, err.Error(), readNoOrder)
}

func dealRunOut(t *testing.T, args ...string) (map[string]any, error) {
	t.Helper()
	out, err := invoke(t, "", append([]string{"--profile", "deal", "deal"}, args...)...)
	var got map[string]any
	_ = json.Unmarshal([]byte(out), &got)
	return got, err
}

// A payment reference may repeat the number a checkout and the order's page give
// that order, and no other value of the two.
func TestUCPOrderNumberAtTheGate(t *testing.T) {
	const at = ", HTTP 200, received 2026-09-27T18:00:00Z"
	step := func(kind, about, detail, object string) sealedEvent {
		return sealedEvent{Event: dealEvent{Kind: "evidence", Evidence: &dealEvidence{About: about, Detail: detail, Source: wrappedSource,
			Wrapped: &dealWrapped{Type: kind, Octets: wrappedAsTransmitted, Object: []byte(object)}}}}
	}
	order := step(shopTypeCheckout, "answer 7: GET "+storeA+"/ucp/checkout-sessions/c"+at, shopKeptBy+"answer 7",
		`{"ucp":{"version":"`+ucpVersion+`"},"id":"c","status":"completed","order":{"id":"739142"},"buyer":{"phone":"5550188"}}`)
	page := step(shopTypePage, "answer 8: GET "+storeA+at, shopReadHow+shopFoundStatus+", sha256:"+strings.Repeat("a", 64)+", answer 8 as text/html", "<p>Order 739142, call 5550199</p>")
	other := step(shopTypePage, "answer 9: GET "+storeA+"/product/x/"+at, shopReadHow+shopFoundWords+", sha256:"+strings.Repeat("a", 64)+", answer 9 as text/html", "<p>739142</p>")
	refused := func(text string, forRef bool, events ...sealedEvent) bool {
		secrets, words, places := gateSecretsFor(events, forRef)
		return gateCheck([]byte(text), secrets, words, places, nil, 0) != nil
	}
	assert.False(t, refused("739142", true, order, page))
	assert.True(t, refused("5550188", true, order, page))
	assert.True(t, refused("5550199", true, order, page))
	assert.True(t, refused("739142", true, page), "the page alone does not say which number is the order's")
	assert.True(t, refused("739142", true, order, page, other), "another page")
	const said = `{"ucp":{"version":"` + ucpVersion + `"},"id":"c","status":"completed","order":{"id":"739142"}}`
	for name, o := range map[string]sealedEvent{
		"another type":        step(shopTypePage, "answer 7: GET "+storeA+"/ucp/x"+at, "", said),
		"no success":          step(shopTypeCheckout, "answer 7: GET "+storeA+"/ucp/checkout-sessions/c, HTTP 404, received 2026-09-27T18:00:00Z", "", said),
		"a note made by hand": step(shopTypeCheckout, "the shop's checkout", "", said),
	} {
		assert.Empty(t, wooOrderIDs(o.Event.Evidence), name)
		assert.True(t, refused("739142", true, o, page), name)
	}
	assert.True(t, refused(`{"note":"739142"}`, false, order, page), "elsewhere in the copy")
}

// An answer with payment data is written nowhere. That the order exists stays
// known to the next process.
func TestUCPOrderReadDropsPayment(t *testing.T) {
	const instrument = "pi_instrument0042"
	for _, transport := range []string{ucpMCP, ucpREST} {
		t.Run(transport, func(t *testing.T) {
			w := newUCPShop(t, transport, false)
			b := ucpAgreed(t, w, storeA).approved()
			b.send()
			w.ordersIt(storeA, `"links":[`, `"payment":{"instruments":[{"id":"`+instrument+`"}]},"links":[`)
			got, err := b.read()
			require.NoError(t, err)
			assert.Equal(t, readShown, got["result"])
			assert.Contains(t, got["note"], "not kept")
			assert.NotContains(t, b.said, instrument)
			assert.False(t, folderHolds(t, b.hold, instrument))
			dropped := 0
			for _, se := range withSessionEvents(t, b.dealID) {
				raw, err := json.Marshal(se.Event)
				require.NoError(t, err)
				assert.NotContains(t, string(raw), instrument)
				if e := se.Event.Evidence; e != nil && strings.Contains(e.Detail, "it holds payment data") {
					dropped++
				}
			}
			assert.Equal(t, 1, dropped)
			_, err = b.run("settle", "--deal", b.dealID, "--check", b.check, "--status", "failed", "--rail", "simulated", "--out", filepath.Join(t.TempDir(), "leg.json"))
			require.ErrorContains(t, err, "the shop has an order")
			writes := func() int { return w.count(ucpDoCreate) + w.count(ucpDoUpdate) + w.count(ucpDoComplete) }
			before := writes()
			_, err = b.run("shop", "order", "--hold", b.hold, "--check", b.check, "--input", writeJSON(t, shopPeople))
			require.Error(t, err)
			require.NotErrorIs(t, err, cli.ErrPaused)
			_, err = b.run("shop", "submit", "--hold", b.hold, "--check", b.check)
			require.Error(t, err)
			require.NotErrorIs(t, err, cli.ErrPaused)
			_, err = b.compare()
			require.ErrorContains(t, err, "the shop showed an order for this check already")
			linked, err := b.link()
			require.ErrorIs(t, err, cli.ErrPaused)
			assert.Equal(t, linkOrdered, linked["result"])
			assert.NotContains(t, linked, "payment_link")
			assert.Equal(t, before, writes())
			w.mu.Lock()
			w.edits = nil
			w.mu.Unlock()
			got, _ = b.read()
			assert.Equal(t, readNotShown, got["result"], "an order was seen")
		})
	}
}

// The link's own reading saw the order, and the checkout is gone at the shop
// since: its status page is read all the same.
func TestUCPOrderPageAfterTheCheckoutIsGone(t *testing.T) {
	w := newUCPShop(t, ucpMCP, false)
	b := ucpAgreed(t, w, storeA).approved()
	b.send()
	w.ordersIt(storeA)
	_, _ = b.link()
	require.Zero(t, w.count("page"))
	w.mu.Lock()
	w.status, w.raw = http.StatusNotFound, `{"messages":[]}`
	w.mu.Unlock()
	got, err := b.read()
	require.ErrorIs(t, err, cli.ErrPaused)
	assert.Equal(t, readNotShown, got["result"])
	assert.Equal(t, "kept", orderPageResult(got), "%v", got)
}

// Only an answer about the checkout says that it became an order, the one to
// the completing call too, and not a page whose words look like one.
func TestUCPOrderNotOutOfAPage(t *testing.T) {
	for kind, want := range map[string]string{shopTypePage: readNoOrder, shopTypeOrder: readNotShown, shopTypeCheckout: readNotShown} {
		t.Run(kind, func(t *testing.T) {
			w := newUCPShop(t, ucpMCP, false)
			b := ucpAgreed(t, w, storeA).approved()
			b.send()
			withSession(t, func(s *dealSession) {
				h, err := s.shopHoldOf(b.hold)
				require.NoError(t, err)
				kept, _, err := h.answers()
				require.NoError(t, err)
				var like *shopAnswer
				for _, a := range kept {
					if a.Type == shopTypeCheckout {
						like = a
					}
				}
				require.NotNil(t, like)
				n, err := h.nextNumber()
				require.NoError(t, err)
				body := bytes.ReplaceAll(like.body, []byte(ucpReady), []byte(ucpCompleted))
				require.NotEqual(t, like.body, body)
				require.NoError(t, h.keep(t.Context(), &shopAnswer{N: n, Own: true, Type: kind, Method: "GET", Address: storeA + "/like-one", Status: 200, ContentType: "application/json",
					ReceivedAt: like.ReceivedAt, Length: len(body), SHA256: digestBytesHex(body), body: body}))
			})
			got, err := b.read()
			require.ErrorIs(t, err, cli.ErrPaused)
			assert.Equal(t, want, got["result"], "%v", got)
		})
	}
}

// An order still in work is an order, before any reading of it too: its payment
// is never closed as failed, not on the person's word either.
func TestUCPOrderInWorkNeverFailed(t *testing.T) {
	w := newUCPShop(t, ucpMCP, false)
	b := ucpAgreed(t, w, storeA).approved()
	b.send()
	w.ordersIt(storeA, `"status":"`+ucpCompleted+`"`, `"status":"`+ucpInProgress+`"`)
	linked, err := b.link()
	require.ErrorIs(t, err, cli.ErrPaused)
	require.Equal(t, linkOrdered, linked["result"])
	_, err = b.run("settle", "--deal", b.dealID, "--check", b.check, "--status", "failed", "--rail", "simulated", "--no-order", "the shop has none", "--out", filepath.Join(t.TempDir(), "leg.json"))
	require.ErrorContains(t, err, "the shop has an order")
}

// That the shop showed an order could not be written down: this is no silence of
// the shop, and never "no order".
func TestUCPOrderSeenNotWritten(t *testing.T) {
	w := newUCPShop(t, ucpMCP, false)
	b := ucpAgreed(t, w, storeA).approved()
	b.send()
	w.ordersIt(storeA)
	var seen string
	withSession(t, func(s *dealSession) {
		check, err := s.resolveV1Check(t.Context(), b.dealID, b.check)
		require.NoError(t, err)
		seen = filepath.Join(s.shopRoot(), b.hold, "seen-"+check+".json")
	})
	w.sign = func(http.Header, string) { _ = os.Mkdir(seen, 0o700) }
	got, err := b.read()
	require.ErrorContains(t, err, "a file of the holding folder could not be written")
	assert.NotContains(t, got, "result")
}

// A page's own checkout cannot be asked for: no order is found, and nothing says
// that there is none. Its settled folder refuses another purchase.
func TestWebShopOrderReadAgain(t *testing.T) {
	p := webSent(t, "")
	read := func() map[string]any {
		t.Helper()
		submits := p.submits()
		got := p.run("order", "--check", p.check)
		assert.Equal(t, submits, p.submits())
		return got
	}
	got := read()
	assert.Equal(t, readNoOrder, got["result"])
	assert.Contains(t, got["next"], "no order found for this check")
	assert.Contains(t, got["next"], "It may exist all the same")
	p.settle("settled", "--no-payment-ref")
	p.quit()
	got = read()
	assert.Equal(t, readNoOrder, got["result"])
	assert.Equal(t, "settled", got["payment"])
	for _, args := range [][]string{{"page"}, {"submit", "--check", p.check}} {
		_, err := p.try(args...)
		require.ErrorContains(t, err, "deal shop open", args[0])
	}
	assert.Zero(t, p.submits())
}

func TestOrderStatusPageRedirects(t *testing.T) {
	to := func(address string) http.HandlerFunc {
		return func(rw http.ResponseWriter, r *http.Request) { http.Redirect(rw, r, address, http.StatusFound) }
	}
	for name, c := range map[string]struct {
		page   func(origin string) http.HandlerFunc
		result string
		asked  int
	}{
		"one step on": {func(origin string) http.HandlerFunc {
			return func(rw http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/authenticate") {
					to(origin+"/orders/"+statusToken)(rw, r)
					return
				}
				_, _ = io.WriteString(rw, "<p>confirmed</p>")
			}
		}, "kept", 2},
		"another shop":  {func(string) http.HandlerFunc { return to("https://elsewhere.example/orders/" + statusToken) }, "not_read", 1},
		"a cancel link": {func(o string) http.HandlerFunc { return to(o + "/orders/" + statusToken + "?cancel_order=true") }, "not_read", 1},
		"round and round": {func(o string) http.HandlerFunc {
			return to(o + "/orders/" + statusToken + "/authenticate?key=" + statusKey)
		}, "not_read", orderPageHops + 1},
		"a card number": {func(string) http.HandlerFunc {
			return func(rw http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(rw, "<p>4111 <b>1111</b> 1111 1111</p>")
			}
		}, "not_kept", 1},
		"no answer": {func(string) http.HandlerFunc { return func(http.ResponseWriter, *http.Request) {} }, "not_read", 1},
	} {
		t.Run(name, func(t *testing.T) {
			w := newUCPShop(t, ucpMCP, false)
			b := ucpAgreed(t, w, storeA).approved()
			b.send()
			w.page = c.page(storeA)
			w.ordersIt(storeA)
			got, err := b.read()
			require.NoError(t, err, "the page's read does not stop the order's")
			assert.Equal(t, readShown, got["result"])
			assert.Equal(t, c.result, orderPageResult(got), "%v", got)
			assert.Equal(t, c.asked, w.count("page"))
			assert.NotContains(t, b.said, statusToken)
			assert.NotContains(t, b.said, statusKey)
			assert.False(t, folderHolds(t, b.hold, "<b>1111</b>"))
		})
	}
}

// The order placed at a test shop's Store API, read again while its payment is
// open and after it settled, when the folder has no session and only reads.
func TestShopStoreOrderReadAgain(t *testing.T) {
	w, hold, dealID, check := shopSent(t)
	require.Equal(t, shopPlaced, ordered(t, hold, check)["result"])
	read := func() map[string]any {
		t.Helper()
		got, err := dealRunOut(t, "shop", "order", "--hold", hold, "--check", check)
		if err != nil {
			require.ErrorIs(t, err, cli.ErrPaused)
		}
		raw, _ := json.Marshal(got)
		for _, secret := range []string{shopKey, shopSecret, shopBuyerEmail} {
			assert.NotContains(t, string(raw), secret)
		}
		return got
	}
	got := read()
	require.Equal(t, readShown, got["result"], "%v", got)
	assert.Contains(t, got["next"], "--rail simulated --out FILE")
	assert.Equal(t, "kept", orderPageResult(got))
	w.orderStatus = "on-hold"
	assert.Equal(t, readPending, read()["result"])
	w.orderStatus = "processing"

	dealRun(t, "settle", "--deal", dealID, "--check", check, "--status", "settled", "--rail", "simulated", "--payment-ref", w.orderNumber, "--out", filepath.Join(t.TempDir(), "leg.json"))
	assert.False(t, folderHolds(t, hold, shopSecret), "the session is deleted")
	from := len(w.requests)
	w.orderStatus = "refunded"
	got = read()
	assert.Equal(t, readDifferent, got["result"])
	assert.Equal(t, "different", partResult(got, "status"))
	assert.Equal(t, "settled", got["payment"])
	dealRun(t, "shop", "cart", "--hold", hold)
	dealRun(t, "note", "--deal", dealID, "--kind", "message", "--input", writeJSON(t, `{"from":"user","text":"read `+storeA+`/product/lamp/ again"}`))
	dealRun(t, "shop", "fetch", "--hold", hold, storeA+"/product/lamp/")
	for _, cookie := range w.cookies[from:] {
		assert.NotContains(t, cookie, shopSecret, "no session is sent")
	}
	assert.False(t, folderHolds(t, hold, shopSecret), "nor stored")

	from = len(w.requests)
	for _, args := range [][]string{
		{"cart", "--hold", hold, "--add", "12"},
		{"order", "--hold", hold, "--check", check, "--input", writeJSON(t, shopPeople)},
		{"checkout", "--hold", hold, "--input", writeJSON(t, ucpPeople)},
		{"browser", "--hold", hold, "--chrome", "/nowhere"},
	} {
		_, err := dealRunOut(t, append([]string{"shop"}, args...)...)
		require.ErrorContains(t, err, "deal shop open", args[0])
	}
	assert.Empty(t, w.since(from))

	skuTick(t, shopHoldSettled-time.Hour)
	dealRun(t, "shop", "open", "--origin", storeA)
	read()
	skuTick(t, 2*time.Hour)
	dealRun(t, "shop", "open", "--origin", storeA)
	_, err := dealRunOut(t, "shop", "order", "--hold", hold, "--check", check)
	require.Error(t, err)
	require.NotErrorIs(t, err, cli.ErrPaused, "the folder is deleted")
}

// A nonce alone is a session too.
func TestShopNonceGoneOnceSettled(t *testing.T) {
	w, hold, dealID, check := shopSent(t)
	require.Equal(t, shopPlaced, ordered(t, hold, check)["result"])
	const nonce = "lonenonce0009"
	withSession(t, func(s *dealSession) {
		h, err := s.shopHoldOf(hold)
		require.NoError(t, err)
		h.Cookies, h.Nonce = nil, nonce
		require.NoError(t, h.save(t.Context()))
	})
	require.True(t, folderHolds(t, hold, nonce))
	dealRun(t, "settle", "--deal", dealID, "--check", check, "--status", "settled", "--rail", "simulated", "--payment-ref", w.orderNumber, "--out", filepath.Join(t.TempDir(), "leg.json"))
	assert.False(t, folderHolds(t, hold, nonce))
}

// answerSigner signs a shop's answers as UCP says (RFC 9421), and policy is the
// reader's, with its key.
func answerSigner(t *testing.T) (sign func(http.Header, string), policy adapter.TrustPolicy) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	b64 := base64.StdEncoding.EncodeToString
	sign = func(h http.Header, body string) {
		sum := sha256.Sum256([]byte(body))
		digest := "sha-256=:" + b64(sum[:]) + ":"
		params := `("@status" "content-digest" "content-type");created=1760702400;keyid="shop-1"`
		over := sha256.Sum256([]byte("\"@status\": 200\n\"content-digest\": " + digest + "\n\"content-type\": application/json\n\"@signature-params\": " + params))
		r, s, err := ecdsa.Sign(rand.Reader, key, over[:])
		if !assert.NoError(t, err) {
			return
		}
		sig := make([]byte, 64)
		r.FillBytes(sig[:32])
		s.FillBytes(sig[32:])
		h.Set("Content-Digest", digest)
		h.Set("Signature-Input", "sig1="+params)
		h.Set("Signature", "sig1=:"+b64(sig)+":")
		h.Set("Set-Cookie", "sid=cookiesecret0009")
		h.Set("X-Trace", "tracesecret0009")
	}
	pub, err := key.PublicKey.Bytes()
	require.NoError(t, err)
	raw := base64.RawURLEncoding.EncodeToString
	set := `{"keys":[{"kid":"shop-1","kty":"EC","crv":"P-256","x":"` + raw(pub[1:33]) + `","y":"` + raw(pub[33:]) + `","use":"sig","alg":"ES256"}]}`
	return sign, adapter.TrustPolicy{Pins: map[string]string{ucp.PinKeysOrigin: storeA, ucp.PinKeysRetainedAt: "2026-10-17T12:00:00Z"},
		Keys: map[string][]string{ucp.KeyBusinessOrigin: {storeA}}, KeySets: map[string]json.RawMessage{ucp.KeySetName: json.RawMessage(set)}}
}

// A signed answer is kept with what its signature is checked with and passes
// the reader later; an unsigned one with its status line only.
func TestUCPAnswerKeepsItsSignature(t *testing.T) {
	for _, transport := range []string{ucpMCP, ucpREST} {
		t.Run(transport, func(t *testing.T) {
			w := newUCPShop(t, transport, false)
			sign, policy := answerSigner(t)
			w.sign = sign
			b := ucpAgreed(t, w, storeA).approved()
			b.send()
			w.sign = nil
			w.ordersIt(storeA)
			_, err := b.read()
			require.NoError(t, err)

			signed, unsigned := 0, 0
			for _, se := range withSessionEvents(t, b.dealID) {
				e := se.Event.Evidence
				if e == nil || e.Wrapped == nil || len(e.Wrapped.Headers) == 0 {
					continue
				}
				head := string(e.Wrapped.Headers)
				assert.NotContains(t, head, "secret0009")
				if head == "HTTP/1.1 200 OK" {
					unsigned++
					continue
				}
				signed++
				status := func(object []byte) adapter.Status {
					got, ok := adapter.FindCheck(ucp.Adapter{}.Check(append([]byte(head+"\r\n\r\n"), object...), policy), ucp.PropResponseSignature)
					require.True(t, ok)
					return got.Status
				}
				assert.Equal(t, adapter.Pass, status(e.Wrapped.Object), head)
				changed := bytes.Clone(e.Wrapped.Object)
				changed[len(changed)/2] ^= 1
				assert.Equal(t, adapter.Fail, status(changed))
			}
			assert.GreaterOrEqual(t, signed, 3, "the profile, the search and the checkout")
			assert.Equal(t, 1, unsigned)
			assert.False(t, folderHolds(t, b.hold, "tracesecret0009"))
			for _, audience := range skuCopies[:2] { // no adjudicator is named
				copied, err := skuCopy(t, b.dealID, audience)
				require.NoError(t, err, audience)
				assert.NotContains(t, copied, "keyid", audience)
			}
			assert.Error(t, dealShareGate([]byte(`<p>sid cookiesecret0009 keyid shop-1 of `+ucpSecret+`1</p>`), withSessionEvents(t, b.dealID), dealprofile.AudienceCounterparty))
		})
	}
}

// A run that stopped, or a deal sealed by a version without headers, holds the
// answer without the kept ones: the next run seals it again, once.
func TestUCPAnswerSealedAgainWithItsHeaders(t *testing.T) {
	w := newUCPShop(t, ucpREST, false)
	b := ucpAgreed(t, w, storeA).approved()
	about := ""
	withSession(t, func(s *dealSession) {
		h, err := s.shopHoldOf(b.hold)
		require.NoError(t, err)
		kept, damaged, err := h.answers()
		require.NoError(t, err)
		require.Empty(t, damaged)
		a := kept[len(kept)-1]
		about = a.about()
		a.Head = append(a.Head, "\r\nSignature: sig1=:AA==:"...)
		require.NoError(t, h.keep(t.Context(), a))
	})
	for range 2 {
		b.must("shop", "seal", "--hold", b.hold, "--deal", b.dealID)
	}
	held := 0
	for _, se := range withSessionEvents(t, b.dealID) {
		if e := se.Event.Evidence; e != nil && e.About == about {
			held++
		}
	}
	assert.Equal(t, 2, held, "as it was, and once more with the kept headers")
}

func TestSignedHead(t *testing.T) {
	answer := func(fields ...string) *http.Response {
		r := &http.Response{Proto: "HTTP/2.0", Status: "200 OK", Header: http.Header{"Content-Type": {"application/json"}, "Set-Cookie": {"sid=1"}, "Location": {"/x"}}}
		for i := 0; i < len(fields); i += 2 {
			r.Header.Add(fields[i], fields[i+1])
		}
		return r
	}
	const line = "HTTP/2.0 200 OK"
	assert.Equal(t, line, string(signedHead(answer())))
	assert.Equal(t, line+"\r\nContent-Type: application/json\r\nSignature: s", string(signedHead(answer("Signature", "s"))))
	assert.Equal(t, line+"\r\nContent-Type: application/json\r\nSignature-Input: i", string(signedHead(answer("Signature-Input", "i"))))
	assert.Equal(t, line+"\r\nContent-Type: application/json\r\nContent-Digest: d\r\nSignature: a\r\nSignature: b", string(signedHead(answer("Signature", "a", "Content-Digest", "d", "Signature", "b"))))
	assert.Equal(t, line+"\r\nContent-Type: application/json\r\nSignature: ", string(signedHead(answer("Signature", ""))), "an empty field is not none")
	assert.Equal(t, line+"\r\nContent-Type: application/json\r\nSignature: \r\nSignature: b", string(signedHead(answer("Signature", "", "Signature", "b"))))
	rest := len(signedHead(answer("Signature", "s"))) - 1
	assert.Len(t, signedHead(answer("Signature", strings.Repeat("s", maxCarrierHeaders-rest))), maxCarrierHeaders)
	assert.Nil(t, signedHead(answer("Signature", strings.Repeat("s", maxCarrierHeaders-rest+1))))
}

// An answer the deal holds without the kept headers, or with others, is sealed
// again once; one kept before headers were is held as it is.
func TestShopSealedComparesHeaders(t *testing.T) {
	a := &shopAnswer{N: 3, Type: shopTypeCheckout, Method: "GET", Address: storeA, Status: 200, body: []byte(`{"id":"c"}`), Head: []byte("HTTP/1.1 200 OK")}
	step := func(head []byte) []sealedEvent {
		w := *a
		w.Head = head
		held, err := w.held()
		require.NoError(t, err)
		return []sealedEvent{{Event: dealEvent{Kind: "evidence", Evidence: &dealEvidence{About: a.about(), Detail: a.source(), Wrapped: held}}}}
	}
	assert.True(t, shopSealed(step(a.Head), a))
	assert.False(t, shopSealed(step(nil), a))
	assert.False(t, shopSealed(step([]byte("HTTP/1.1 201 Created")), a))
	assert.True(t, shopSealed(append(step(nil), step(a.Head)...), a), "not a third time")
	old := *a
	old.Head = nil
	assert.True(t, shopSealed(step(nil), &old))
	assert.True(t, shopSealed(step(a.Head), &old))
}
