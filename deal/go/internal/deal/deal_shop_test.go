// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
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
	inCart      bool
	orderTotal  string
	orderStatus string
	payment     string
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

func newTestShop(t *testing.T) *testShop {
	t.Helper()
	w := &testShop{name: "lamp", sku: "LAMP-1", quantity: 1, total: "4500", currency: "USD", orderStatus: "processing", payment: "success"}
	srv := httptest.NewServer(w)
	t.Cleanup(srv.Close)
	old := shopConnect
	shopConnect = func(ctx context.Context, _, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
	}
	t.Cleanup(func() { shopConnect = old })
	return w
}

func (w *testShop) say(rw http.ResponseWriter, status int, body string) {
	w.sent = append(w.sent, []byte(body))
	rw.Header().Set("Content-Type", "application/json")
	rw.WriteHeader(status)
	_, _ = rw.Write([]byte(body))
}

func (w *testShop) lines(id int, total string) string {
	items := ""
	if w.inCart {
		items = fmt.Sprintf(`{"id":%d,"name":%q,"sku":%q,"quantity":%d,"variation":[%s],"prices":{"price":%q}}`, id, w.name, w.sku, w.quantity, w.variation, total)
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
	if r.Method == http.MethodPost && (!session || r.Header.Get("Nonce") != shopNonce) {
		w.say(rw, 401, `{"code":"woocommerce_rest_missing_nonce","data":{"status":401}}`)
		return
	}
	switch path := r.URL.Path; {
	case path == wooCart && r.Method == http.MethodGet:
		rw.Header().Set("Nonce", shopNonce)
		http.SetCookie(rw, &http.Cookie{Name: shopCookie, Value: shopSecret})
		w.say(rw, 200, "{"+w.lines(12, w.total)+"}")
	case path == wooAddItem:
		w.inCart = true
		w.say(rw, 201, "{"+w.lines(12, w.total)+"}")
	case path == wooCheckout && r.Method == http.MethodPost:
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		w.posted = append(w.posted, in)
		if w.checkout != nil {
			w.checkout(rw, r)
			return
		}
		w.say(rw, 200, fmt.Sprintf(`{"order_id":77,"status":%q,"order_key":%q,"order_number":"77","billing_address":{"email":%q},"payment_result":{"payment_status":%q}}`,
			w.orderStatus, shopKey, shopBuyerEmail, w.payment))
	case path == wooOrder+"77":
		if r.URL.Query().Get("key") != shopKey || r.URL.Query().Get("billing_email") != shopBuyerEmail {
			w.say(rw, 401, `{"code":"woocommerce_rest_invalid_order","data":{"status":401}}`)
			return
		}
		total := w.total
		if w.orderTotal != "" {
			total = w.orderTotal
		}
		// The order's line has an id of its own, not the product's.
		w.say(rw, 200, fmt.Sprintf(`{"id":77,"status":%q,%s}`, w.orderStatus, w.lines(501, total)))
	case strings.HasPrefix(path, "/product/"), path == "/refund_returns/":
		w.say(rw, 200, "<html>"+path+"</html>")
	case path == "/moved/":
		http.Redirect(rw, r, "https://elsewhere.example/x?token=1", http.StatusFound)
	default:
		w.say(rw, 404, "not found")
	}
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

func shopOpened(t *testing.T, origin string) string {
	t.Helper()
	return dealRun(t, "shop", "open", "--origin", origin)["hold"].(string)
}

// shopAgreed is a buyer's folder filled before the deal, and the deal with
// that shop agreed. The folder is not tied yet.
func shopAgreed(t *testing.T) (hold, dealID string) {
	t.Helper()
	newV1Side(t)
	hold = shopOpened(t, storeA)
	dealRun(t, "shop", "fetch", "--hold", hold, "/product/lamp/")
	dealRun(t, "shop", "cart", "--hold", hold, "--add", "12")
	offer := strings.Replace(v1OfferInput, `"owed_by": "buyer",`, `"owed_by": "buyer", "recomputed": true,`, 1)
	offer = strings.Replace(offer, `"currency": "USD"},`, shopTerms+`},`, 1)
	require.Contains(t, offer, shopTerms)
	offered := dealRun(t, "offer", "--input", writeJSON(t, offer), "--out", filepath.Join(t.TempDir(), "o.json"))
	dealID = offered["deal_id"].(string)
	opening := strings.NewReplacer("kettle.example", "store-a.localhost", `"rail": "card"`, `"rail": "simulated"`).Replace(v1Opening)
	intent := dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"buy the lamp"}`), "--opening", writeJSON(t, opening))
	dealRun(t, "agree", offered["offer"].(string), "--admit", sealAdmit(t, "GO"), "--intent", intent["intent"].(string), "--out", filepath.Join(t.TempDir(), "a.json"))
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent))
	return hold, dealID
}

// A purchase from open to settled: every answer is sealed with the digest of
// the bytes the shop sent, and one order is placed.
func TestShopPurchase(t *testing.T) {
	w := newTestShop(t)
	hold, dealID := shopAgreed(t)
	sealed := dealRun(t, "shop", "seal", "--hold", hold, "--deal", dealID)
	require.Len(t, sealed["sealed"], 3)
	check := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, shopPay))
	require.Equal(t, "pass", check["verdict"], "%v", check)
	id := check["check_id"].(string)
	assert.Equal(t, "same", dealRun(t, "shop", "cart", "--hold", hold, "--check", id)["result"])
	dealRun(t, "settle", "--deal", dealID, "--check", id, "--sent", "--payment-ref-type", merchantOrderType, "--payment-ref-origin", storeA)
	got := dealRun(t, "shop", "order", "--hold", hold, "--check", id, "--input", writeJSON(t, shopPeople))
	assert.Equal(t, shopPlaced, got["result"], "%v", got)
	assert.Equal(t, "77", got["order_number"])
	require.Equal(t, 1, w.count("POST "+wooCheckout))
	assert.Equal(t, wooTestMethod, w.posted[0]["payment_method"])
	assert.Equal(t, "4500", w.posted[0]["expected_total"])
	assert.Len(t, w.posted[0], 4)

	held := map[string]bool{}
	for _, se := range withSessionEvents(t, dealID) {
		if e := se.Event.Evidence; e != nil && e.Wrapped != nil {
			held[e.Wrapped.Digest] = true
		}
	}
	for _, body := range w.sent {
		assert.True(t, held[digestBytesHex(body)], "%s", body)
	}
	dealRun(t, "settle", "--deal", dealID, "--check", id, "--status", "settled", "--rail", "simulated", "--payment-ref", "77", "--out", filepath.Join(t.TempDir(), "leg.json"))
}

// At a real shop this tool reads, sends no cookie and changes nothing.
func TestShopRealShopReadsOnly(t *testing.T) {
	newV1Side(t)
	w := newTestShop(t)
	hold := shopOpened(t, storeA)
	// The folder is made a real shop's by hand: the stand-in speaks no TLS.
	withSession(t, func(s *dealSession) {
		h, err := s.shopHoldOf(hold)
		require.NoError(t, err)
		h.Origin, h.Cookies, h.Nonce = "http://shop.example", map[string]string{shopCookie: shopSecret}, shopNonce
		require.NoError(t, h.save())
	})
	got := dealRun(t, "shop", "fetch", "--hold", hold, "/product/lamp/")
	assert.Equal(t, false, got["test_shop"])
	assert.Equal(t, []string{""}, w.cookies)
	assert.Contains(t, v1Err(t, "shop", "cart", "--hold", hold, "--add", "12"), "not a test shop")
	for _, path := range []string{"/?add-to-cart=12", "/?wc-ajax=x", "/?p=1&other=2", "https://elsewhere.example/", "http://u:p@shop.example/", ""} {
		require.Error(t, dealRunErr(t, "shop", "fetch", "--hold", hold, path), path)
	}
	assert.Len(t, w.requests, 1)
	assert.NotContains(t, w.agents[0], "@")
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
	for _, origin := range []string{"http://shop.example", "http://localhost.example", "http://notlocalhost", "ftp://shop.example", ""} {
		_, err := shopOrigin(origin)
		require.Error(t, err, origin)
	}
}

// A redirect is not followed and shown without its query; nothing of an empty
// answer is kept.
func TestShopRedirectAndSeal(t *testing.T) {
	w := newTestShop(t)
	hold, dealID := shopAgreed(t)
	got := dealRun(t, "shop", "fetch", "--hold", hold, "/moved/")
	assert.Equal(t, "https://elsewhere.example/x", got["location"])

	// A run that stops after sealing one answer is finished by the next, and
	// two equal cart answers stay two.
	dealRun(t, "shop", "cart", "--hold", hold)
	dealRun(t, "shop", "cart", "--hold", hold)
	stopAt(t, "answer sealed", 1, func() {
		_, _ = invoke(t, "", "--profile", "deal", "deal", "shop", "seal", "--hold", hold, "--deal", dealID)
	})
	dealRun(t, "shop", "seal", "--hold", hold, "--deal", dealID)
	assert.Empty(t, dealRun(t, "shop", "seal", "--hold", hold, "--deal", dealID)["sealed"])
	n := 0
	for _, se := range withSessionEvents(t, dealID) {
		if e := se.Event.Evidence; e != nil && e.Wrapped != nil {
			n++
			assert.NotContains(t, e.About, "token")
		}
	}
	assert.Equal(t, len(w.sent)+1, n) // the redirect's own page is not in w.sent

	other := shopOpened(t, storeA)
	assert.Contains(t, v1Err(t, "shop", "seal", "--hold", other, "--deal", dealID), "one deal has one folder")
	stranger := shopOpened(t, "http://store-b.localhost")
	require.Error(t, dealRunErr(t, "shop", "seal", "--hold", stranger, "--deal", dealID))
}

// The counterparty's copy of a deal with an order in it is made, and holds
// neither the shop's secrets nor the buyer's address.
func TestShopSharedCopy(t *testing.T) {
	_, hold, dealID, check := shopSent(t)
	require.Equal(t, shopPlaced, ordered(t, hold, check)["result"])
	dealRun(t, "settle", "--deal", dealID, "--check", check, "--status", "settled", "--rail", "simulated", "--payment-ref", "77", "--out", filepath.Join(t.TempDir(), "leg.json"))
	tickCovering(t)
	shared := filepath.Join(t.TempDir(), "cp.json")
	dealRun(t, "report", "--deal", dealID, "--share", "counterparty", "--to", "Kettle Shop", "--bundle", shared)
	copied := string(mustRead(t, shared))
	for _, secret := range []string{shopSecret, shopNonce, shopKey, shopBuyerEmail, "Made Up Street", "Buyer"} {
		assert.NotContains(t, copied, secret)
	}
}

// Clean-up: a folder with no deal goes after a day, one with an open payment
// never, and one whose payment settled at once.
func TestShopCleanUp(t *testing.T) {
	_, hold, dealID, check := shopSent(t)
	start := cli.Clock()
	now := clockAt(t, start)
	loose := shopOpened(t, storeA)
	there := func(id string) (found bool) {
		withSession(t, func(s *dealSession) {
			ids, err := s.shopHolds()
			require.NoError(t, err)
			for _, have := range ids {
				found = found || have == id
			}
		})
		return found
	}
	*now = start.Add(23 * time.Hour)
	shopOpened(t, storeA)
	assert.True(t, there(loose))
	*now = start.Add(25 * time.Hour)
	shopOpened(t, storeA)
	assert.False(t, there(loose))
	*now = start.Add(366 * 24 * time.Hour)
	shopOpened(t, storeA)
	assert.True(t, there(hold), "its payment is open")
	*now = start
	dealRun(t, "settle", "--deal", dealID, "--check", check, "--status", "failed", "--rail", "simulated", "--out", filepath.Join(t.TempDir(), "leg.json"))
	*now = start.Add(29 * 24 * time.Hour)
	shopOpened(t, storeA)
	assert.True(t, there(hold), "a failed payment leaves the folder for the next check")
	*now = start.Add(31 * 24 * time.Hour)
	shopOpened(t, storeA)
	assert.False(t, there(hold))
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
