// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testShop answers as a stock WooCommerce 11.4.1 shop's Store API does
// (actionstate#4340), and counts every request it gets.
type testShop struct {
	mu       sync.Mutex
	requests []string
	posted   []map[string]any
	agents   []string
	cookies  []string

	// The cart's line and total, and what the order holds instead.
	name, sku   string
	quantity    int
	total       string
	currency    string
	variation   string
	second      string // another line of the cart
	methods     string // the payment methods the shop offers, as JSON
	inCart      bool
	orderTotal  string
	orderStatus string
	payment     string
	orderNumber string
	orderID     int
	ordered     bool // the cart is empty from then on, as the shop's is
	nonces      int
	// checkout, when set, answers the order request instead.
	checkout http.HandlerFunc
	sent     [][]byte
}

const (
	shopCookie     = "wp_woocommerce_session_test"
	shopSecret     = "sessionsecret0001"
	shopNonce      = "noncesecret0002"
	shopKey        = "wc_order_keysecret0003"
	shopBuyerEmail = "pat.buyer@example.com"
)

// setShopServer has srv answer for every shop the test asks.
func setShopServer(t *testing.T, srv *httptest.Server) {
	t.Helper()
	seams := shopSeams{connect: func(ctx context.Context, _, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
	}}
	if srv.TLS != nil {
		seams.tls = srv.Client().Transport.(*http.Transport).TLSClientConfig
	}
	setTestContext(t, context.WithValue(t.Context(), shopSeamsKey{}, seams))
}

// asksAtOpen is how many requests deal shop open makes at a testShop on this
// computer: for the profile and for the cart. Neither answer is kept.
const asksAtOpen = 2

func newTestShop(t *testing.T) *testShop {
	t.Helper()
	w := &testShop{name: "lamp", sku: "LAMP-1", quantity: 1, total: "4500", currency: "USD", orderStatus: "processing", payment: "success", orderNumber: "77", orderID: 77, methods: `"cod","simulated_test"`}
	srv := httptest.NewServer(w)
	t.Cleanup(srv.Close)
	setShopServer(t, srv)
	return w
}

func (w *testShop) say(rw http.ResponseWriter, status int, body string) {
	w.sent = append(w.sent, []byte(body))
	if rw.Header().Get("Content-Type") == "" {
		rw.Header().Set("Content-Type", "application/json")
	}
	rw.WriteHeader(status)
	_, _ = rw.Write([]byte(body))
}

func (w *testShop) lines(id int, total string) string {
	items := ""
	if w.inCart && (id != 12 || !w.ordered) {
		items = fmt.Sprintf(`{"id":%d,"name":%q,"sku":%q,"quantity":%d,"variation":[%s],"prices":{"price":%q}}`, id, w.name, w.sku, w.quantity, w.variation, total) + w.second
	}
	return fmt.Sprintf(`"items":[%s],"totals":{"total_price":%q,"currency_code":%q,"currency_minor_unit":2}`, items, total, w.currency)
}

func (w *testShop) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.requests = append(w.requests, r.Method+" "+r.URL.Path)
	w.agents = append(w.agents, r.UserAgent())
	w.cookies = append(w.cookies, r.Header.Get("Cookie"))
	c, _ := r.Cookie(shopCookie)
	session := c != nil && c.Value == shopSecret
	if r.Method == http.MethodPost && (!session || r.Header.Get("Nonce") != fmt.Sprint(shopNonce, w.nonces)) {
		w.say(rw, 401, `{"code":"woocommerce_rest_missing_nonce","data":{"status":401}}`)
		return
	}
	switch path := r.URL.Path; {
	case path == wooCart && r.Method == http.MethodGet:
		w.nonces++ // the one before is no longer taken
		rw.Header().Set("Nonce", fmt.Sprint(shopNonce, w.nonces))
		http.SetCookie(rw, &http.Cookie{Name: shopCookie, Value: shopSecret})
		w.say(rw, 200, `{"payment_methods":[`+w.methods+`],`+w.lines(12, w.total)+"}")
	case path == wooAddItem:
		w.inCart = true
		w.say(rw, 201, `{"payment_methods":[`+w.methods+`],`+w.lines(12, w.total)+"}")
	case path == wooCheckout && r.Method == http.MethodPost:
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		w.posted = append(w.posted, in)
		w.ordered = true
		if w.checkout != nil {
			w.checkout(rw, r)
			return
		}
		w.say(rw, 200, fmt.Sprintf(`{"order_id":%s,"status":%q,"order_key":%q,"order_number":%q,"billing_address":{"last_name":"Buyer","address_1":"12 Made Up Street","email":%q},"payment_result":{"payment_status":%q,"redirect_url":%q}}`,
			w.placedID(), w.orderStatus, shopKey, w.orderNumber, shopBuyerEmail, w.payment, "http://"+r.Host+"/checkout/order-received/"+w.placedID()+"/?key="+shopKey))
	case strings.HasPrefix(path, wooOrder):
		if r.URL.Query().Get("key") != shopKey || r.URL.Query().Get("billing_email") != shopBuyerEmail {
			w.say(rw, 401, `{"code":"woocommerce_rest_invalid_order","data":{"status":401}}`)
			return
		}
		total := w.total
		if w.orderTotal != "" {
			total = w.orderTotal
		}
		// The order's line has an id of its own, not the product's.
		w.say(rw, 200, fmt.Sprintf(`{"id":%d,"status":%q,%s}`, w.orderID, w.orderStatus, w.lines(501, total)))
	case strings.HasPrefix(path, "/product/"), path == "/refund_returns/":
		rw.Header().Set("Content-Type", "text/html; charset=UTF-8")
		w.say(rw, 200, fmt.Sprintf(shopStockPage, r.Host+path))
	case strings.HasPrefix(path, "/checkout/order-received/"):
		rw.Header().Set("Content-Type", "text/html; charset=UTF-8")
		w.say(rw, 200, "<p>Thank you. Your order has been received.</p>")
	case path == "/moved/":
		http.Redirect(rw, r, "https://elsewhere.example/x?token=1", http.StatusFound)
	default:
		w.say(rw, 404, "not found")
	}
}

// placedID is the id the checkout gives: the order number, when that is one.
func (w *testShop) placedID() string {
	if _, err := strconv.Atoi(w.orderNumber); err != nil {
		return "77"
	}
	return w.orderNumber
}

// since is every request after the first n, in order.
func (w *testShop) since(n int) []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string{}, w.requests[n:]...)
}

func (w *testShop) count(request string) (n int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, r := range w.requests {
		if r == request {
			n++
		}
	}
	return n
}

const (
	storeA     = "http://store-a.localhost"
	shopTerms  = `"currency": "USD", "quantity": 1, "conditions": {"test_payment": "yes", "shop_sku": "LAMP-1"}`
	shopPay    = `{"action":"pay","amount_minor":4500,"authorized_max_minor":4500,"terms":{"item":"lamp","price_minor":4500,` + shopTerms + `},"payment_ref_after_payment":true,"recourse":{"rail":"simulated","refundable":true},"who":{"name":"Kettle Shop","domain":"store-a.localhost"}}`
	shopPeople = `{"billing_address":{"first_name":"Pat","last_name":"Buyer","address_1":"12 Made Up Street","city":"Springfield","state":"IL","postcode":"62701","country":"US","phone":"","email":"` + shopBuyerEmail + `"},"shipping_address":{"first_name":"Pat","last_name":"Buyer","address_1":"12 Made Up Street","city":"Springfield","state":"IL","postcode":"62701","country":"US"}}`
)

// shopStockPage lays a page out as a stock WooCommerce shop does: the numbers
// of its style, scripts, resources and pictures are the ones such a page holds.
const shopStockPage = `<!DOCTYPE html>
<html lang="en-US"><head><meta charset="UTF-8"><title>Lamp</title>
<link rel="stylesheet" href="/style.css?ver=838873"><script src="/view.js?ver=9436983528994"></script>
<style id="global-styles">:root{--wp--preset--color--black: #000000;--wp--preset--shadow: 6px 6px 9px rgba(0, 0, 0, 0.2);}
.wrap{max-width:1500px;z-index:9999;width:2000px;line-height:1.1875}</style></head>
<body class="wp-block-521362"><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M13 11.8l6.1-6.3-1.1-1-6.1 6.2"/></svg>
<p data-notice-id="0567">%s</p><a href="/refund_returns/">Refunds</a><img src="/lamp-1024x1024.png" srcset="/lamp-1200.png 1200w" width="1024" alt="Lamp">
<form><input type="hidden" name="add-to-cart" value="12"></form>
<script>var s={"expires":604800,"max":9999};</script></body></html>`

func shopOpened(t *testing.T, origin string) string {
	t.Helper()
	return dealRun(t, "shop", "open", "--origin", origin)["hold"].(string)
}

// shopAgreed is a buyer's folder filled before the deal, and the deal with
// that shop agreed. The folder is not tied yet.
func shopAgreed(t *testing.T) (hold, dealID string) {
	t.Helper()
	newV1Side(t)
	return shopDealAt(t, storeA, shopTerms, false)
}

// shopDealAt is a folder and a deal at a shop, with the offer's terms given;
// seal ties them after the intent and before the agreement, as a run does.
func shopDealAt(t *testing.T, origin, terms string, seal bool) (hold, dealID string) {
	t.Helper()
	return shopDealOffered(t, v1OfferInput, origin, terms, seal)
}

// shopDealOffered is shopDealAt with the offer made from input.
func shopDealOffered(t *testing.T, input, origin, terms string, seal bool) (hold, dealID string) {
	t.Helper()
	hold = shopOpened(t, origin)
	dealRun(t, "shop", "fetch", "--hold", hold, "/product/lamp/")
	dealRun(t, "shop", "cart", "--hold", hold, "--add", "12")
	sealed := 0
	if seal {
		sealed = 3
	}
	return hold, shopAgreeOffered(t, input, hold, origin, terms, sealed)
}

// shopAgreeAt is a deal with the folder's shop, up to its agreement. The folder
// is tied to it when it holds answers to seal, sealed of them.
func shopAgreeAt(t *testing.T, hold, origin, terms string, sealed int) (dealID string) {
	t.Helper()
	return shopAgreeOffered(t, v1OfferInput, hold, origin, terms, sealed)
}

// shopAgreeOffered is shopAgreeAt with the offer made from input.
func shopAgreeOffered(t *testing.T, input, hold, origin, terms string, sealed int) (dealID string) {
	t.Helper()
	return shopAgreeSaying(t, "buy the lamp", input, hold, origin, terms, sealed)
}

// shopAgreeSaying is shopAgreeOffered with the person's words that ask for it.
func shopAgreeSaying(t *testing.T, said, input, hold, origin, terms string, sealed int) (dealID string) {
	t.Helper()
	offer := strings.Replace(input, `"owed_by": "buyer",`, `"owed_by": "buyer", "recomputed": true,`, 1)
	offer = strings.Replace(offer, `"currency": "USD"},`, terms+`},`, 1)
	require.Contains(t, offer, terms)
	offered := dealRun(t, "offer", "--input", writeJSON(t, offer), "--out", filepath.Join(t.TempDir(), "o.json"))
	dealID = offered["deal_id"].(string)
	opening := strings.NewReplacer("kettle.example", shopHost(origin), `"rail": "card"`, `"rail": "simulated"`).Replace(v1Opening)
	intent := dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, fmt.Sprintf(`{"verbatim":%q}`, said)), "--opening", writeJSON(t, opening))
	if sealed > 0 {
		answer := dealRun(t, "shop", "seal", "--hold", hold, "--deal", dealID)
		require.Len(t, answer["sealed"], sealed)
		// The person hears before any payment that the shop signs nothing.
		assert.Equal(t, cli.VoiceLine, answer["voice"])
		assert.Equal(t, words("say.shop.unsigned"), answer["say"])
	}
	dealRun(t, "agree", offered["offer"].(string), "--admit", sealAdmit(t, "GO"), "--intent", intent["intent"].(string), "--out", filepath.Join(t.TempDir(), "a.json"))
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent))
	return dealID
}

// A purchase from open to settled: every answer is sealed with the digest of
// the bytes the shop sent, and one order is placed.
func TestShopPurchase(t *testing.T) {
	w := newTestShop(t)
	newV1Side(t)
	hold, dealID := shopDealAt(t, storeA, shopTerms, true)
	check := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, shopPay))
	require.Equal(t, "pass", check["verdict"], "%v", check)
	id := check["check_id"].(string)
	assert.Equal(t, "same", dealRun(t, "shop", "cart", "--hold", hold, "--check", id)["result"])
	dealRun(t, "settle", "--deal", dealID, "--check", id, "--sent", "--payment-ref-type", merchantOrderType, "--payment-ref-origin", storeA)
	detailsAllowed(t, dealID)
	got := dealRun(t, "shop", "order", "--hold", hold, "--check", id, "--input", writeJSON(t, shopPeople))
	assert.Equal(t, shopPlaced, got["result"], "%v", got)
	assert.Equal(t, "77", got["order_number"])
	require.Equal(t, 1, w.count("POST "+wooCheckout))
	assert.Equal(t, wooTestMethod, w.posted[0]["payment_method"])
	assert.Equal(t, "4500", w.posted[0]["expected_total"])
	assert.Len(t, w.posted[0], 4)

	var want []string
	for _, body := range w.sent[asksAtOpen:] {
		want = append(want, digestBytesHex(body))
	}
	digests, bodies := shopJournal(t, dealID)
	assert.Equal(t, want, digests, "each answer once, in the order the shop sent them")
	for _, secret := range []string{shopSecret, shopNonce, shopKey, shopBuyerEmail, "Made Up Street"} {
		assert.NotContains(t, bodies, secret)
	}
	dealRun(t, "settle", "--deal", dealID, "--check", id, "--status", "settled", "--rail", "simulated", "--payment-ref", "77", "--out", filepath.Join(t.TempDir(), "leg.json"))
}

// shopJournal is the digests of the objects the deal's journal records name, in
// order, and the text of all its records.
func shopJournal(t *testing.T, dealID string) (digests []string, bodies string) {
	t.Helper()
	withSession(t, func(s *dealSession) {
		journal, err := s.v1DealJournal(t.Context(), dealID)
		require.NoError(t, err)
		for _, r := range journal {
			raw, err := json.Marshal(r.Body)
			require.NoError(t, err)
			bodies += string(raw)
			for _, m := range regexp.MustCompile(`"digest":"([0-9a-f]{64})"[^}]*"type":"shop\.|"type":"shop\.[a-z]+"[^}]*"digest":"([0-9a-f]{64})"`).FindAllStringSubmatch(string(raw), -1) {
				digests = append(digests, m[1]+m[2])
			}
		}
	})
	return digests, bodies
}

// Two shops, two folders, two deals: neither deal's journal names an answer of
// the other shop, and a folder is not tied to a deal with another shop.
func TestShopTwoShops(t *testing.T) {
	w := newTestShop(t)
	newV1Side(t)
	holdA, dealA := shopDealAt(t, storeA, shopTerms, false)
	w.inCart, w.total = false, "4600" // the other shop's cart is its own
	holdB, dealB := shopDealAt(t, "http://store-b.localhost", shopTerms, false)
	assert.Contains(t, v1Err(t, "shop", "seal", "--hold", holdB, "--deal", dealA), "nothing was sealed")
	dealRun(t, "shop", "seal", "--hold", holdB, "--deal", dealB)
	dealRun(t, "shop", "seal", "--hold", holdA, "--deal", dealA)
	var sent []string
	for _, body := range w.sent {
		sent = append(sent, digestBytesHex(body))
	}
	inA, _ := shopJournal(t, dealA)
	inB, _ := shopJournal(t, dealB)
	const kept = asksAtOpen + 3
	assert.Equal(t, sent[asksAtOpen:kept], inA)
	assert.Equal(t, sent[kept+asksAtOpen:2*kept], inB)
	for _, d := range inA {
		assert.NotContains(t, inB, d)
	}

	// A check of the other shop's deal is none of this folder's.
	out := dealRun(t, "check", "--deal", dealB, "--input", writeJSON(t, strings.Replace(shopPay, "store-a", "store-b", 1)))
	before := len(w.requests)
	_, err := invoke(t, "", orderArgs(t, holdA, out["check_id"].(string), shopPeople)...)
	require.Error(t, err)
	assert.Empty(t, w.since(before))
}

// At a real shop this tool reads over TLS, sends no cookie and changes nothing.
func TestShopRealShopReadsOnly(t *testing.T) {
	newV1Side(t)
	w := newTestShop(t)
	srv := httptest.NewTLSServer(w)
	t.Cleanup(srv.Close)
	setShopServer(t, srv)
	hold := shopOpened(t, "https://example.com") // the test certificate's name
	for range 2 {
		assert.Equal(t, false, dealRun(t, "shop", "fetch", "--hold", hold, wooCart)["test_shop"])
	}
	assert.Equal(t, []string{"", "", ""}, w.cookies, "the cookie the shop set is not kept") // the first is deal shop open's
	assert.Contains(t, v1Err(t, "shop", "cart", "--hold", hold, "--add", "12"), "not a test shop")
	for _, path := range []string{"https://elsewhere.example/", "https://u:p@example.com/", ""} {
		require.Error(t, dealRunErr(t, "shop", "fetch", "--hold", hold, path), path)
	}
	assert.Len(t, w.requests, 3)
	assert.NotContains(t, w.agents[0], "@")

	withSession(t, func(s *dealSession) {
		h, err := s.shopHoldOf(hold)
		require.NoError(t, err)
		_, err = h.ask(testContext(t), shopTypeOrder, h.Origin+wooCheckout, map[string]any{}, 0)
		require.ErrorContains(t, err, "changes nothing", "whoever asks")
		// A folder whose address was changed by hand to plain http is not used.
		h.Origin = "http://example.com"
		require.NoError(t, h.save(testContext(t)))
	})
	require.Error(t, dealRunErr(t, "shop", "fetch", "--hold", hold, "/product/lamp/"))
	assert.Len(t, w.requests, 3)
}

// An address given with an order's key in it is refused without repeating it.
func TestShopOriginErrorHoldsNoKey(t *testing.T) {
	newV1Side(t)
	out, err := invoke(t, "", "--profile", "deal", "deal", "shop", "open", "--origin", storeA+"/order/77?key="+shopKey)
	require.Error(t, err)
	assert.NotContains(t, out+err.Error(), shopKey)
}

// The real dial: a public name that leads to this machine or a private
// network is not reached, and a test shop's name is dialled here.
func TestShopDial(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(srv.Close)
	_, port, err := net.SplitHostPort(srv.Listener.Addr().String())
	require.NoError(t, err)
	for _, host := range []string{"127.0.0.1", "10.0.0.1", "192.168.1.1", "169.254.169.254", "[::1]"} {
		c, err := shopDial(t.Context(), "https://shop.example", "tcp", host+":"+port)
		require.Error(t, err, host)
		require.Nil(t, c, host)
	}
	c, err := shopDial(t.Context(), storeA, "tcp", "store-a.localhost:"+port)
	require.NoError(t, err)
	require.NoError(t, c.Close())
	// Where that name leads is never asked: pointed elsewhere, it is this
	// computer that is dialled, and nothing else.
	for _, elsewhere := range []string{"10.0.0.1", "93.184.216.34", "[2606:4700::1111]"} {
		c, err := shopDial(t.Context(), storeA, "tcp", elsewhere+":"+port)
		require.NoError(t, err, elsewhere)
		assert.Equal(t, "127.0.0.1:"+port, c.RemoteAddr().String())
		require.NoError(t, c.Close())
	}
	for _, origin := range []string{"http://shop.example", "http://localhost.example", "http://notlocalhost", "ftp://shop.example", ""} {
		_, err := shopOrigin(origin)
		require.Error(t, err, origin)
	}
}

// A redirect to another shop is not followed and only that shop is named; nothing of an empty
// answer is kept.
func TestShopRedirectAndSeal(t *testing.T) {
	w := newTestShop(t)
	hold, dealID := shopAgreed(t)
	got := dealRun(t, "shop", "fetch", "--hold", hold, "/moved/")
	assert.Equal(t, "https://elsewhere.example", got["location"])

	// A run that stops after sealing one answer is finished by the next, and
	// two equal cart answers stay two.
	dealRun(t, "shop", "cart", "--hold", hold)
	dealRun(t, "shop", "cart", "--hold", hold)
	stopAt(t, "answer sealed", 1, func() {
		_, _ = invoke(t, "", "--profile", "deal", "deal", "shop", "seal", "--hold", hold, "--deal", dealID)
	})
	dealRun(t, "shop", "seal", "--hold", hold, "--deal", dealID)
	// Printed again, also with nothing left to seal: the first run's output may
	// never have reached the agent.
	again := dealRun(t, "shop", "seal", "--hold", hold, "--deal", dealID)
	assert.Empty(t, again["sealed"])
	assert.Equal(t, words("say.shop.unsigned"), again["say"])
	n := 0
	for _, se := range withSessionEvents(t, dealID) {
		if e := se.Event.Evidence; e != nil && e.Wrapped != nil {
			n++
			assert.NotContains(t, e.About, "token")
		}
	}
	assert.Equal(t, len(w.sent)-asksAtOpen+1, n) // the redirect's own page is not in w.sent

	other := shopOpened(t, storeA)
	assert.Contains(t, v1Err(t, "shop", "seal", "--hold", other, "--deal", dealID), "one deal has one folder")
}

// The counterparty's copy of a deal with an order in it is made, and holds
// neither the shop's secrets nor the buyer's address.
func TestShopSharedCopy(t *testing.T) {
	w, hold, dealID, check := shopSent(t)
	w.orderNumber, w.orderID = "739142", 739142 // of a real length
	require.Equal(t, shopPlaced, dealRun(t, "shop", "order", "--hold", hold, "--check", check, "--input", writeJSON(t, skuPeople))["result"])
	dealRun(t, "settle", "--deal", dealID, "--check", check, "--status", "settled", "--rail", "simulated", "--payment-ref", "739142", "--out", filepath.Join(t.TempDir(), "leg.json"))
	tickCovering(t)
	shared := filepath.Join(t.TempDir(), "cp.json")
	dealRun(t, "report", "--deal", dealID, "--share", "counterparty", "--to", "Kettle Shop", "--bundle", shared)
	copied := string(mustRead(t, shared))
	for _, secret := range []string{shopSecret, shopNonce, shopKey, shopBuyerEmail, "Made Up Street", "Larch", "Buyer"} {
		assert.NotContains(t, copied, secret)
	}
}

// shopHeld is whether a folder is still there.
func shopHeld(t *testing.T, id string) (found bool) {
	t.Helper()
	withSession(t, func(s *dealSession) {
		ids, err := s.shopHolds()
		require.NoError(t, err)
		found = slices.Contains(ids, id)
	})
	return found
}

func shopLeg(t *testing.T, dealID, check, status string) {
	t.Helper()
	args := []string{"settle", "--deal", dealID, "--check", check, "--status", status, "--rail", "simulated", "--out", filepath.Join(t.TempDir(), "leg.json")}
	if status == "settled" {
		args = append(args, "--payment-ref", "77")
	}
	dealRun(t, args...)
}

// Clean-up: a folder with no deal goes after a day, one with an open payment
// never, and one whose payment failed 30 days after its last answer.
func TestShopCleanUp(t *testing.T) {
	_, hold, dealID, check := shopSent(t)
	start := cli.Clock()
	now := clockAt(t, start)
	loose := shopOpened(t, storeA)
	at := func(d time.Duration) { *now = start.Add(d); shopOpened(t, storeA) }
	at(23 * time.Hour)
	assert.True(t, shopHeld(t, loose))
	at(25 * time.Hour)
	assert.False(t, shopHeld(t, loose))
	at(366 * 24 * time.Hour)
	assert.True(t, shopHeld(t, hold), "its payment is open")
	*now = start
	shopLeg(t, dealID, check, "failed")
	at(29 * 24 * time.Hour)
	assert.True(t, shopHeld(t, hold), "a failed payment leaves the folder for the next check")
	at(31 * 24 * time.Hour)
	assert.False(t, shopHeld(t, hold))
}

// A settled payment ends the folder after 120 days, unless another send of the
// deal is open, a refund's too. What is not a folder of ours is left alone.
func TestShopCleanUpAfterSettled(t *testing.T) {
	_, hold, dealID, check := shopSent(t)
	require.Equal(t, shopPlaced, ordered(t, hold, check)["result"])
	shopLeg(t, dealID, check, "settled")
	var stray, stopped, file, refund string
	refund = dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, `{"action":"cancel","amount_minor":4500,"terms":{"item":"lamp","price_minor":4500,"currency":"USD"}}`))["check_id"].(string)
	sends := func(query string, args ...any) {
		withSession(t, func(s *dealSession) {
			_, err := s.db.ExecContext(t.Context(), query, args...)
			require.NoError(t, err)
		})
	}
	withSession(t, func(s *dealSession) {
		stray, stopped = filepath.Join(s.shopRoot(), ".keep-me"), filepath.Join(s.shopRoot(), ".0123456789abcdef")
		require.NoError(t, os.Mkdir(stray, 0o700))
		require.NoError(t, os.Mkdir(stopped, 0o700))
		file = filepath.Join(s.shopRoot(), ".fedcba9876543210")
		require.NoError(t, os.WriteFile(file, []byte("mine"), 0o600))
		var err error
		refund, err = s.resolveV1Check(t.Context(), dealID, refund)
		require.NoError(t, err)
	})
	sends(`INSERT INTO deal_v1_sends (deal_id, check_digest, event_n, amount_minor, currency, ref_type, ref_value, ref_json, reverses) VALUES (?, ?, 99, 4500, 'USD', 'x', '', '{}', 'leg')`, dealID, refund)
	shopOpened(t, storeA)
	assert.True(t, shopHeld(t, hold), "a refund is open")
	assert.DirExists(t, stray)
	assert.FileExists(t, file)
	assert.NoDirExists(t, stopped)
	sends(`UPDATE deal_v1_sends SET leg_digest='d', amount_minor='unreadable' WHERE check_digest=?`, refund)
	out, err := invoke(t, "", "--profile", "deal", "deal", "shop", "open", "--origin", storeA)
	require.NoError(t, err, out)
	assert.Contains(t, out, "is kept: the payments of its deal "+dealID+" could not be read")
	assert.True(t, shopHeld(t, hold), "a send that cannot be read")
	sends(`UPDATE deal_v1_sends SET amount_minor=4500 WHERE check_digest=?`, refund)
	shopOpened(t, storeA)
	assert.True(t, shopHeld(t, hold), "its order can be read again")
	now := clockAt(t, cli.Clock())
	*now = now.Add(shopHoldSettled - time.Hour)
	shopOpened(t, storeA)
	assert.True(t, shopHeld(t, hold))
	*now = now.Add(2 * time.Hour)
	shopOpened(t, storeA)
	assert.False(t, shopHeld(t, hold))
}

// A deal never paid keeps its folder 30 days, and one paid after the folder is
// gone gets no order.
func TestShopCleanUpUnpaid(t *testing.T) {
	w, hold, dealID, check := shopChecked(t)
	start := cli.Clock()
	now := clockAt(t, start)
	*now = start.Add(29 * 24 * time.Hour)
	shopOpened(t, storeA)
	assert.True(t, shopHeld(t, hold))
	*now = start.Add(31 * 24 * time.Hour)
	shopOpened(t, storeA)
	assert.False(t, shopHeld(t, hold))
	*now = start
	dealRun(t, shopSentArgs(dealID, check)...)
	before := len(w.requests)
	_, err := invoke(t, "", orderArgs(t, hold, check, shopPeople)...)
	require.Error(t, err)
	assert.Len(t, w.requests, before)
}

// Nothing is sealed before the deal's intent, and a note made by hand with the
// same words and only a digest is not the kept answer.
func TestShopSealNeedsTheIntentAndTheBytes(t *testing.T) {
	newTestShop(t)
	newV1Side(t)
	hold := shopOpened(t, storeA)
	dealRun(t, "shop", "fetch", "--hold", hold, "/product/lamp/")
	offered := dealRun(t, "offer", "--input", writeJSON(t, v1OfferInput), "--out", filepath.Join(t.TempDir(), "o.json"))
	require.Error(t, dealRunErr(t, "shop", "seal", "--hold", hold, "--deal", offered["deal_id"].(string)))

	a := &shopAnswer{N: 1, Type: shopTypePage, Method: "GET", Address: storeA + "/", Status: 200, SHA256: digestBytesHex([]byte("x")), body: []byte("x")}
	note := func(w *dealWrapped) []sealedEvent {
		return []sealedEvent{{Event: dealEvent{Kind: "evidence", Evidence: &dealEvidence{About: a.about(), Source: wrappedSource, Wrapped: w}}}}
	}
	assert.False(t, shopSealed(note(&dealWrapped{Type: a.Type, Octets: wrappedAsTransmitted, Digest: a.SHA256}), a))
	assert.True(t, shopSealed(note(&dealWrapped{Type: a.Type, Octets: wrappedAsTransmitted, Digest: a.SHA256, Object: a.body}), a))
}

// With a store per seller on, an address to read is not looked up as an offer.
func TestShopFetchWithSellersOn(t *testing.T) {
	w := newTestShop(t)
	newV1Side(t)
	dealRun(t, "seller", "on")
	hold := shopOpened(t, storeA)
	assert.Equal(t, false, dealRun(t, "shop", "fetch", "--hold", hold, "/product/lamp/")["sealed"])
	assert.Equal(t, []string{"GET /product/lamp/"}, w.since(asksAtOpen))
}

// A failure at the shop or in the folder is told, not hidden behind the
// command's general sentence.
func TestShopFailuresAreShown(t *testing.T) {
	to := ""
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		rw.Header().Set("Location", to)
		rw.WriteHeader(http.StatusFound)
	}))
	setShopServer(t, srv)
	newV1Side(t)
	hold := shopOpened(t, storeA)
	shown := func(want string, args ...string) {
		t.Helper()
		_, err := invoke(t, "", append([]string{"--profile", "deal", "deal", "shop"}, args...)...)
		assert.Equal(t, "deal shop: "+want, cli.SafeError(err))
	}
	empty := "GET " + storeA + "/: the shop's answer is empty (HTTP 302) and sends the reader on to "
	to = "https://other.example/cart/lettersonly?k=" + shopSecret
	shown(empty+"another address, at https://other.example. Nothing of it was kept", "fetch", "--hold", hold, "/")
	for _, to = range []string{"/cart/" + shopSecret, "/session/lettersonly", "/cart/?session=" + shopSecret} {
		shown("GET "+storeA+": the shop keeps sending the reader on and gives no page", "fetch", "--hold", hold, "/")
	}
	srv.Close()
	shown("GET "+storeA+"/x: no answer came from the shop. Nothing of it was kept", "fetch", "--hold", hold, "/x?page=1")
	withSession(t, func(s *dealSession) {
		require.NoError(t, os.WriteFile(filepath.Join(s.shopRoot(), hold, shopStateFile), []byte("{"), 0o600))
	})
	shown("the holding folder "+hold+" cannot be read", "fetch", "--hold", hold, "/")
	withSession(t, func(s *dealSession) {
		require.NoError(t, os.Chmod(s.shopRoot(), 0o500))
		t.Cleanup(func() { _ = os.Chmod(s.shopRoot(), 0o700) })
	})
	shown("a file of the holding folder could not be written. Look at the free space and the rights of the folder shop beside the deal's store", "open", "--origin", storeA)
}
