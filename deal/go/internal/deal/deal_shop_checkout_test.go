// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealcheck"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ucpShop answers as a shop that speaks UCP does, over MCP as Shopify's public
// pages show it or over REST as stock WooCommerce 11.4.1 did, and keeps every
// call it gets.
type ucpShop struct {
	mu        sync.Mutex
	transport string
	item      string // the id its search gives
	calls     []string
	bodies    []string
	keys      []string
	opened    int
	edits     []string // old, new: changes every checkout answer
	silent    bool     // no answer to a call on a checkout
	placed    bool     // complete was called
	raw       string   // answers a call on a checkout instead
	status    int
	fast      bool // it takes the delivery it is asked for
	chosen    bool // that delivery is set
	// sign adds the fields of a signed answer, and page answers for the order's
	// status page.
	sign  func(h http.Header, body string)
	page  http.HandlerFunc
	lists string // the members of its profile that list its keys
	moved string // its profile's answer sends the reader on to here
}

const (
	ucpItem     = "gid://shopify/ProductVariant/48213375901234"
	ucpSecret   = "checkoutsecret"
	ucpStreet   = "12 Quillfeather Row"
	ucpPeople   = `{"item_id":"` + ucpItem + `","quantity":1,"email":"` + shopBuyerEmail + `","address":{"first_name":"Pat","last_name":"Winterbourne","street_address":"` + ucpStreet + `","address_locality":"Springfield","address_region":"IL","postal_code":"62701","address_country":"US"}}`
	ucpRealShop = "https://example.com" // the test certificate's name
)

func newUCPShop(t *testing.T, transport string, tls bool) *ucpShop {
	t.Helper()
	w := &ucpShop{transport: transport, item: ucpItem}
	srv := httptest.NewUnstartedServer(w)
	if tls {
		srv.StartTLS()
	} else {
		srv.Start()
	}
	t.Cleanup(srv.Close)
	setShopServer(t, srv)
	return w
}

func (w *ucpShop) origin(r *http.Request) string {
	if r.TLS != nil {
		return "https://" + r.Host
	}
	return "http://" + r.Host
}

func (w *ucpShop) checkout(r *http.Request, id string) string {
	status, link, delivery := ucpReady, `,"continue_url":"`+w.origin(r)+`/pay/`+id+`?key=`+ucpSecret+`"`, ""
	if w.transport == ucpMCP {
		delivery = `,"fulfillment":{"methods":[{"id":"m1","type":"shipping","line_item_ids":["l1"],"destinations":[{"street_address":"` + ucpStreet + `"}],"groups":[{"id":"g1","line_item_ids":["l1"],"selected_option_id":"std","options":[{"id":"std","title":"Standard","totals":[{"type":"total","amount":500}]},{"id":"fast","title":"Fast"}]}]}]}`
	} else if !w.placed {
		link = ""
	} else {
		status = ucpEscalation
	}
	if w.chosen = w.chosen || w.fast && strings.Contains(w.bodies[len(w.bodies)-1], `"selected_option_id":"fast"`); w.chosen {
		delivery = strings.Replace(delivery, `"selected_option_id":"std"`, `"selected_option_id":"fast"`, 1)
	}
	s := `{"ucp":{"version":"` + ucpVersion + `"},"id":"` + id + `","status":"` + status + `","currency":"USD","buyer":{"email":"` + shopBuyerEmail + `"},` +
		`"line_items":[{"id":"l1","item":{"id":"` + w.item + `","title":"lamp","price":4000},"quantity":1}],"totals":[{"type":"subtotal","amount":4000},{"type":"total","amount":4500}],` +
		`"links":[{"type":"refund_policy","url":"` + w.origin(r) + `/refunds/"},{"type":"status","url":"` + w.origin(r) + `/see/` + id + `"}],"messages":[]` + link + delivery + `}`
	for i := 0; i < len(w.edits); i += 2 {
		s = strings.Replace(s, w.edits[i], w.edits[i+1], 1)
	}
	return s
}

func (w *ucpShop) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	w.mu.Lock()
	defer w.mu.Unlock()
	body, _ := io.ReadAll(r.Body)
	say := func(said string) {
		if w.transport == ucpMCP && r.Method == http.MethodPost {
			again, _ := json.Marshal(said)
			said = `{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":` + string(again) + `}],"structuredContent":` + said + `}}`
		}
		rw.Header().Set("Content-Type", "application/json")
		if w.sign != nil {
			w.sign(rw.Header(), said)
		}
		_, _ = io.WriteString(rw, said)
	}
	if w.page != nil && strings.HasPrefix(r.URL.Path, "/orders/") {
		w.calls = append(w.calls, "page")
		w.page(rw, r)
		return
	}
	if r.URL.Path == ucpProfilePath {
		w.calls = append(w.calls, "profile")
		if w.moved != "" {
			rw.Header().Set("Location", w.moved)
			rw.WriteHeader(http.StatusFound)
		}
		say(strings.Replace(string(ucpProfileOf(ucpVersion, ucpServiceOf(ucpVersion, w.transport, w.origin(r)+"/ucp"), ucpBothCaps, "")), "{", "{"+w.lists, 1))
		return
	}
	if strings.HasPrefix(r.URL.Path, "/products/") {
		rw.Header().Set("Content-Type", "text/html; charset=UTF-8")
		_, _ = fmt.Fprintf(rw, shopStockPage, r.Host+r.URL.Path)
		return
	}
	do, id, key := "", "", r.Header.Get("Idempotency-Key")
	if w.transport == ucpMCP {
		var in struct {
			Params struct {
				Name      string `json:"name"`
				Arguments struct {
					ID   string `json:"id"`
					Meta struct {
						Key string `json:"idempotency-key"`
					} `json:"meta"`
				} `json:"arguments"`
			} `json:"params"`
		}
		_ = json.Unmarshal(body, &in)
		do, id, key = in.Params.Name, in.Params.Arguments.ID, in.Params.Arguments.Meta.Key
	} else {
		rest, isOne := strings.CutPrefix(r.URL.Path, "/ucp/checkout-sessions/")
		switch {
		case r.URL.Path == "/ucp/catalog/search":
			do = ucpDoSearch
		case r.URL.Path == "/ucp/checkout-sessions":
			do = ucpDoCreate
		case isOne && strings.HasSuffix(rest, "/complete"):
			do, id = ucpDoComplete, strings.TrimSuffix(rest, "/complete")
		case isOne:
			do, id = ucpDoGet, rest
		}
	}
	w.calls, w.bodies, w.keys = append(w.calls, do), append(w.bodies, string(body)), append(w.keys, key)
	switch do {
	case ucpDoSearch:
		n := w.item[strings.LastIndex(w.item, "/")+1:]
		say(`{"ucp":{"version":"` + ucpVersion + `"},"products":[{"id":"p1","title":"lamp","variants":[{"id":"` + w.item + `","title":"lamp","price":{"amount":4500,"currency":"USD"},` +
			`"url":"` + w.origin(r) + `/products/lamp?variant=` + n + `&utm_source=x"}]}]}`)
		return
	case ucpDoCreate:
		w.opened++
		id = fmt.Sprint(ucpSecret, w.opened)
	case ucpDoComplete:
		w.placed = true
	}
	switch {
	case w.silent:
		panic(http.ErrAbortHandler)
	case w.status != 0:
		rw.Header().Set("Location", "/see/"+id)
		rw.WriteHeader(w.status)
		_, _ = io.WriteString(rw, w.raw)
	case w.raw != "":
		_, _ = io.WriteString(rw, w.raw)
	default:
		say(w.checkout(r, id))
	}
}

func (w *ucpShop) count(do string) (n int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, c := range w.calls {
		if c == do {
			n++
		}
	}
	return n
}

// ucpBuy is a purchase at such a shop, step by step.
type ucpBuy struct {
	t                         *testing.T
	w                         *ucpShop
	origin, item              string
	hold, dealID, check, said string // said is all that was printed
	test                      bool   // the offer says that its payment is a test
}

// run runs a command and keeps what it printed, its error too.
func (b *ucpBuy) run(args ...string) (map[string]any, error) {
	b.t.Helper()
	settle := func() { // what the test and the shop wrote is seen by the other
		b.w.mu.Lock()
		defer b.w.mu.Unlock()
	}
	settle()
	out, err := invoke(b.t, "", append([]string{"--profile", "deal", "deal"}, args...)...)
	settle()
	b.said += out
	if err != nil {
		b.said += err.Error()
	}
	var got map[string]any
	_ = json.Unmarshal([]byte(out), &got)
	return got, err
}

func (b *ucpBuy) must(args ...string) map[string]any {
	b.t.Helper()
	got, err := b.run(args...)
	require.NoError(b.t, err, "%v", args)
	return got
}

func (b *ucpBuy) terms() string {
	test := ""
	if b.test {
		test = `"test_payment": "yes", `
	}
	return `"currency": "USD", "quantity": 1, "conditions": {` + test + `"shop_item_id": "` + b.item + `"}`
}

func (b *ucpBuy) rail() string {
	if b.origin == storeA {
		return "simulated"
	}
	return "card"
}

// A profile's answer that sends the reader on is not followed, whatever its
// body says: no shop can lead this tool to an address on this computer.
func TestUCPProfileIsNotFollowed(t *testing.T) {
	for _, origin := range []string{ucpRealShop, storeA} {
		for _, to := range []string{storeA + ucpProfilePath, "http://localhost" + ucpProfilePath, origin + "/other"} {
			w := newUCPShop(t, ucpMCP, origin == ucpRealShop)
			w.moved = to
			newV1Side(t)
			b := &ucpBuy{t: t, w: w, origin: origin}
			hold := b.must("shop", "open", "--origin", origin)["hold"].(string)
			if asked := []string{"profile"}; origin == ucpRealShop {
				assert.Equal(t, asked, w.calls, "deal shop open asks too, and no further")
			}
			assert.Equal(t, 1, w.count("profile"))
			w.calls = nil
			_, err := b.run("shop", "search", "--hold", hold, "a", "lamp")
			require.ErrorContains(t, err, "no interface this tool can use", to)
			assert.Equal(t, []string{"profile"}, w.calls, to)
		}
	}
}

// ucpAgreed is a purchase up to the agreement.
func ucpAgreed(t *testing.T, w *ucpShop, origin string) *ucpBuy {
	t.Helper()
	b := &ucpBuy{t: t, w: w, origin: origin, item: w.item, test: origin == storeA}
	newV1Side(t)
	b.deal()
	return b
}

func (b *ucpBuy) deal() {
	b.t.Helper()
	t := b.t
	b.hold = b.must("shop", "open", "--origin", b.origin)["hold"].(string)
	found := b.must("shop", "search", "--hold", b.hold, "a", "lamp")["items"].([]any)
	require.Len(t, found, 1)
	require.Equal(t, b.item, found[0].(map[string]any)["item_id"])
	page := found[0].(map[string]any)["page"].(string)
	require.Regexp(t, `/products/lamp\?variant=[0-9]+&utm_source=x$`, page)
	b.must("shop", "fetch", "--hold", b.hold, page)
	offer := strings.Replace(v1OfferInput, `"owed_by": "buyer",`, `"owed_by": "buyer", "recomputed": true,`, 1)
	offer = strings.Replace(offer, `"currency": "USD"},`, b.terms()+`},`, 1)
	offered := b.must("offer", "--input", writeJSON(t, offer), "--out", filepath.Join(t.TempDir(), "o.json"))
	b.dealID = offered["deal_id"].(string)
	opening := strings.NewReplacer("kettle.example", shopHost(b.origin), `"rail": "card"`, `"rail": "`+b.rail()+`"`).Replace(v1Opening)
	intent := b.must("note", "--deal", b.dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"buy the lamp"}`), "--opening", writeJSON(t, opening))
	b.must("shop", "seal", "--hold", b.hold, "--deal", b.dealID)
	require.Zero(t, readsNotGiven(withSessionEvents(t, b.dealID)), "the page is one the shop's search named")
	b.must("agree", offered["offer"].(string), "--admit", sealAdmit(t, "GO"), "--intent", intent["intent"].(string), "--out", filepath.Join(t.TempDir(), "a.json"))
	b.must("note", "--deal", b.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent))
}

// yes is the person's yes to a check that asks for one.
func (b *ucpBuy) yes(check map[string]any) {
	b.t.Helper()
	if check["verdict"] == "pass" {
		return
	}
	card := filepath.Join(b.t.TempDir(), "card.txt")
	require.NoError(b.t, os.WriteFile(card, []byte(check["card"].(string)), 0o600))
	b.must("note", "--deal", b.dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed", "--said", "yes", "--shown-card", card)
}

// tell is the person's yes to what the shop is told.
func (b *ucpBuy) tell() {
	b.t.Helper()
	got, _ := b.run("check", "--deal", b.dealID, "--input", writeJSON(b.t, `{"action":"share_contact","disclosing_to":"counterparty","disclosing":["name","email","address"]}`))
	require.NotNil(b.t, got["check_id"], "%v", got)
	b.yes(got)
}

func (b *ucpBuy) open(people string) (map[string]any, error) {
	b.t.Helper()
	return b.run("shop", "checkout", "--hold", b.hold, "--input", writeJSON(b.t, people))
}

func (b *ucpBuy) pay() {
	b.t.Helper()
	got, err := b.run("check", "--deal", b.dealID, "--input", writeJSON(b.t, `{"action":"pay","amount_minor":4500,"authorized_max_minor":4500,"terms":{"item":"lamp","price_minor":4500,`+
		b.terms()+`},"payment_ref_after_payment":true,"recourse":{"rail":"`+b.rail()+`","refundable":true},"who":{"name":"Kettle Shop","domain":"`+shopHost(b.origin)+`"}}`))
	require.NotNil(b.t, got["check_id"], "%v %v", got, err)
	b.check = got["check_id"].(string)
	b.yes(got)
}

func (b *ucpBuy) compare() (map[string]any, error) {
	b.t.Helper()
	return b.run("shop", "checkout", "--hold", b.hold, "--check", b.check)
}

func (b *ucpBuy) send() map[string]any {
	b.t.Helper()
	return b.must("settle", "--deal", b.dealID, "--check", b.check, "--sent", "--payment-ref-type", merchantOrderType, "--payment-ref-origin", b.origin)
}

func (b *ucpBuy) link() (map[string]any, error) {
	b.t.Helper()
	return b.run("shop", "link", "--hold", b.hold, "--check", b.check)
}

// approved is a purchase up to the compared checkout.
func (b *ucpBuy) approved() *ucpBuy {
	b.t.Helper()
	b.tell()
	_, err := b.open(ucpPeople)
	require.NoError(b.t, err)
	b.pay()
	got, err := b.compare()
	require.NoError(b.t, err)
	require.Equal(b.t, "same", got["result"], "%v", got)
	return b
}

func (b *ucpBuy) hides(also ...string) {
	b.t.Helper()
	for _, secret := range append(also, ucpSecret, ucpStreet, shopBuyerEmail) {
		assert.NotContains(b.t, b.said, secret)
	}
}

// ucpShops are the ways to buy: both ways of calling at a test shop, and MCP
// at a real one.
var ucpShops = map[string]struct {
	transport, origin string
}{"mcp": {ucpMCP, storeA}, "rest": {ucpREST, storeA}, "a real shop": {ucpMCP, ucpRealShop}}

// The whole purchase. Only deal shop link prints the link, and no output, no
// about and no copy for another holds the checkout's id or the address.
func TestUCPPurchase(t *testing.T) {
	for name, way := range ucpShops {
		t.Run(name, func(t *testing.T) {
			w := newUCPShop(t, way.transport, way.origin == ucpRealShop)
			b := ucpAgreed(t, w, way.origin).approved()
			assert.Contains(t, b.send()["next"], "deal shop link --hold "+b.hold)
			b.hides()
			before := b.said
			got, err := b.link()
			require.NoError(t, err)
			assert.Equal(t, linkReady, got["result"])
			assert.Equal(t, way.origin+"/pay/"+ucpSecret+"1?key="+ucpSecret, got["payment_link"])
			assert.Equal(t, shopHost(way.origin), got["payment_link_host"])
			again, err := b.link()
			require.NoError(t, err)
			assert.Equal(t, got["payment_link"], again["payment_link"])
			if way.transport == ucpREST {
				assert.Equal(t, 1, w.count(ucpDoComplete))
			} else {
				assert.Zero(t, w.count(ucpDoComplete))
			}
			assert.Equal(t, 1, w.count("profile"), "read once")
			b.said = strings.ReplaceAll(strings.TrimPrefix(b.said, before), got["payment_link"].(string), "")
			b.hides()

			_, bodies := shopJournal(t, b.dealID)
			assert.NotContains(t, bodies, ucpSecret)
			withSession(t, func(s *dealSession) {
				_, events, err := s.shopDeal(testContext(t), b.dealID)
				require.NoError(t, err)
				kinds := map[string]int{}
				for _, se := range events {
					if e := se.Event.Evidence; e != nil {
						assert.NotContains(t, e.About, ucpSecret)
						kinds[e.Wrapped.Type]++
					}
				}
				assert.Equal(t, 3, kinds[shopTypePage])
				assert.GreaterOrEqual(t, kinds[shopTypeCheckout], 3)
			})

			dealRun(t, "settle", "--deal", b.dealID, "--check", b.check, "--status", "settled", "--rail", b.rail(), "--payment-ref", "739142", "--out", filepath.Join(t.TempDir(), "leg.json"))
			skuTick(t, 72*time.Hour)
			for _, audience := range skuCopies[:2] { // no adjudicator is named
				copied, err := skuCopy(t, b.dealID, audience)
				require.NoError(t, err, audience)
				for _, secret := range []string{ucpSecret, ucpStreet, shopBuyerEmail, "Winterbourne"} {
					assert.NotContains(t, copied, secret, audience)
				}
			}
			theirs, err := skuCopy(t, b.dealID, "counterparty")
			require.NoError(t, err)
			assert.Contains(t, theirs, ucpItem)
		})
	}
}

// No approved telling, no call: nothing is sent and nothing noted, for a class
// the shop was told before as well.
func TestUCPCheckoutNeedsTheYes(t *testing.T) {
	w := newUCPShop(t, ucpMCP, false)
	b := ucpAgreed(t, w, storeA)
	for range 2 {
		got, err := b.open(ucpPeople)
		require.Error(t, err)
		assert.Equal(t, false, got["proceed"], "%v", got)
		assert.Zero(t, w.count(ucpDoCreate))
		b.hides()
		if b.w.opened == 0 && got["held"] != nil {
			b.tell()
			_, err = b.open(ucpPeople)
			require.NoError(t, err)
			w.calls = nil // the second round: told before, and no approval left
		}
	}
	require.Equal(t, 1, w.opened)
	// One with a new address sends it whole, after a yes of its own.
	b.tell()
	_, err := b.open(strings.Replace(ucpPeople, ucpStreet, "7 Other Road", 1))
	require.NoError(t, err)
	last := w.bodies[len(w.bodies)-1]
	assert.Contains(t, last, "7 Other Road")
	assert.NotContains(t, last, ucpStreet)
	withSession(t, func(s *dealSession) {
		_, events, err := s.shopDeal(testContext(t), b.dealID)
		require.NoError(t, err)
		var told []string
		for _, se := range events {
			if d := se.Event.Disclosure; d != nil {
				told = append(told, d.Fields[2].Value)
				assert.NotEmpty(t, d.AuthorizedBy)
			}
		}
		assert.Equal(t, []string{ucpStreet + ", Springfield, IL, 62701, US", "7 Other Road, Springfield, IL, 62701, US"}, told)
	})
}

// One yes leads to one checkout, whatever changes at the same total.
func TestUCPOneYesOneCheckout(t *testing.T) {
	other := strings.Replace(ucpPeople, ucpStreet, "7 Other Road", 1)
	t.Run("a new address after the yes", func(t *testing.T) {
		b := ucpAgreed(t, newUCPShop(t, ucpMCP, false), storeA)
		b.tell()
		_, err := b.open(ucpPeople)
		require.NoError(t, err)
		b.pay()
		b.tell()
		_, err = b.open(other)
		require.NoError(t, err)
		_, err = b.compare()
		assert.ErrorContains(t, err, "older than the checkout")
	})
	t.Run("the new checkout's answer was lost", func(t *testing.T) {
		w := newUCPShop(t, ucpMCP, false)
		b := ucpAgreed(t, w, storeA)
		b.tell()
		_, err := b.open(ucpPeople)
		require.NoError(t, err)
		b.tell()
		w.silent = true
		_, err = b.open(other)
		require.Error(t, err)
		w.silent = false
		b.pay()
		_, err = b.compare()
		assert.ErrorContains(t, err, "no checkout was opened")
	})
	t.Run("a new checkout before the payment is sent", func(t *testing.T) {
		w := newUCPShop(t, ucpMCP, false)
		b := ucpAgreed(t, w, storeA).approved()
		b.tell()
		_, err := b.open(other)
		require.NoError(t, err)
		assert.Contains(t, b.send()["next"], "that approval is void")
		n := len(w.calls)
		_, err = b.link()
		require.ErrorContains(t, err, "that approval is void")
		assert.Len(t, w.calls, n)
	})
	t.Run("while the payment is open", func(t *testing.T) {
		w := newUCPShop(t, ucpMCP, false)
		b := ucpAgreed(t, w, storeA).approved()
		b.tell()
		b.send()
		_, err := b.open(other)
		assert.ErrorContains(t, err, "a payment of this deal is open")
		assert.Equal(t, 1, w.opened)
	})
}

// Without the right to the link no request is made.
func TestUCPLinkRefusedMakesNoRequest(t *testing.T) {
	refused := func(t *testing.T, b *ucpBuy, want string) {
		t.Helper()
		n := len(b.w.calls)
		_, err := b.link()
		require.ErrorContains(t, err, want)
		assert.Len(t, b.w.calls, n)
		b.hides()
	}
	t.Run("not sent", func(t *testing.T) {
		refused(t, ucpAgreed(t, newUCPShop(t, ucpMCP, false), storeA).approved(), "not recorded as sent yet")
	})
	t.Run("not compared", func(t *testing.T) {
		b := ucpAgreed(t, newUCPShop(t, ucpMCP, false), storeA)
		b.tell()
		_, err := b.open(ucpPeople)
		require.NoError(t, err)
		b.pay()
		assert.Contains(t, b.send()["next"], "Order nothing")
		refused(t, b, "not compared with the shop's checkout yet")
	})
	t.Run("no go", func(t *testing.T) {
		b := ucpAgreed(t, newUCPShop(t, ucpMCP, false), storeA).approved()
		b.send()
		mark, _ := shopGoOf(t, b.hold, b.dealID, b.check)
		require.NoError(t, os.Remove(mark))
		refused(t, b, "did not give the go")
	})
	t.Run("closed", func(t *testing.T) {
		b := ucpAgreed(t, newUCPShop(t, ucpMCP, false), storeA).approved()
		b.send()
		shopLeg(t, b.dealID, b.check, "failed")
		refused(t, b, "closed already")
	})
	t.Run("an order may exist", func(t *testing.T) {
		b := ucpAgreed(t, newUCPShop(t, ucpMCP, false), storeA).approved()
		b.send()
		_, digest := shopGoOf(t, b.hold, b.dealID, b.check)
		withSession(t, func(s *dealSession) {
			h, err := s.shopHoldOf(b.hold)
			require.NoError(t, err)
			require.NoError(t, writeShopState(testContext(t), filepath.Join(h.dir, "order-"+digest+".json"), shopOrderState{N: 99}))
		})
		refused(t, b, "an order may exist")
	})
	t.Run("and no order after a link", func(t *testing.T) {
		b := ucpAgreed(t, newUCPShop(t, ucpMCP, false), storeA).approved()
		b.send()
		_, err := b.link()
		require.NoError(t, err)
		n := len(b.w.calls)
		for _, args := range [][]string{{"order", "--input", writeJSON(t, shopPeople)}, {"submit"}} {
			_, err = b.run(append([]string{"shop", args[0], "--hold", b.hold, "--check", b.check}, args[1:]...)...)
			require.ErrorContains(t, err, "payment link was given")
		}
		assert.Len(t, b.w.calls, n)
	})
}

// What the shop says at the last look, with no link given yet and after one.
// Once a link was given nothing proposes to record the payment as failed.
func TestUCPLinkResults(t *testing.T) {
	for name, c := range map[string]struct {
		change        func(*ucpShop)
		before, after string
	}{
		"another total": {func(w *ucpShop) { w.edits = []string{`"amount":4500`, `"amount":4600`} }, shopNotOrdered, shopUnknown},
		"incomplete":    {func(w *ucpShop) { w.edits = []string{ucpReady, ucpIncomplete} }, linkNotReady, shopUnknown},
		"completed":     {func(w *ucpShop) { w.edits = []string{ucpReady, ucpCompleted} }, linkOrdered, linkOrdered},
		"a bad link":    {func(w *ucpShop) { w.edits = []string{`"continue_url":"http://`, `"continue_url":"ftp://`} }, linkNotReady, shopUnknown},
		"other words": {func(w *ucpShop) {
			w.edits = []string{`"title":"lamp"`, `"title":"lamp for ` + ucpStreet + ` ` + ucpSecret + `1"`}
		}, shopNotOrdered, shopUnknown},
		"another one":  {func(w *ucpShop) { w.edits = []string{`"id":"` + ucpSecret + `1"`, `"id":"` + ucpSecret + `9"`} }, shopUnknown, shopUnknown},
		"no answer":    {func(w *ucpShop) { w.silent = true }, shopUnknown, shopUnknown},
		"a broken one": {func(w *ucpShop) { w.raw = `{"result":` }, shopUnknown, shopUnknown},
		"a redirect":   {func(w *ucpShop) { w.status = 302 }, shopUnknown, shopUnknown},
		"wait":         {func(w *ucpShop) { w.status, w.raw = 429, `{}` }, shopUnknown, shopUnknown},
	} {
		t.Run(name, func(t *testing.T) {
			w := newUCPShop(t, ucpMCP, false)
			b := ucpAgreed(t, w, storeA).approved()
			b.send()
			for i, want := range []string{c.before, c.after} {
				c.change(w)
				got, err := b.link()
				require.Error(t, err)
				require.Equal(t, want, got["result"], "%v", got)
				assert.NotContains(t, got, "payment_link")
				failed := want == shopNotOrdered || want == linkNotReady
				assert.Equal(t, failed, strings.Contains(got["next"].(string), "--status failed"), got["next"])
				b.hides()
				if i == 0 {
					w.edits, w.silent, w.raw, w.status = nil, false, "", 0
					said := b.said
					_, err := b.link()
					assert.Equal(t, want == linkOrdered, err != nil, "%v", err) // no link again once the shop showed it completed
					b.said = said
				}
			}
		})
	}
}

// A payment is closed as failed without a word while no link was given. After
// one it needs the person's own word that the shop has no order, at a real shop
// too, and no word closes it once the shop showed the checkout as completed.
func TestUCPClosedAsFailed(t *testing.T) {
	for name, origin := range map[string]string{"test": storeA, "real": ucpRealShop} {
		t.Run(name, func(t *testing.T) {
			failed := func(b *ucpBuy, more ...string) error {
				_, err := b.run(append([]string{"settle", "--deal", b.dealID, "--check", b.check, "--status", "failed", "--rail", b.rail(), "--out", filepath.Join(t.TempDir(), "leg.json")}, more...)...)
				return err
			}
			w := newUCPShop(t, ucpMCP, origin == ucpRealShop)
			b := ucpAgreed(t, w, origin).approved()
			b.send()
			w.edits = []string{`"amount":4500`, `"amount":4600`}
			got, _ := b.link()
			require.Equal(t, shopNotOrdered, got["result"])
			require.NoError(t, failed(b))

			b = ucpAgreed(t, newUCPShop(t, ucpMCP, origin == ucpRealShop), origin).approved()
			b.send()
			_, err := b.link()
			require.NoError(t, err)
			require.ErrorContains(t, failed(b), "--no-order")
			require.NoError(t, failed(b, "--no-order", "I did not pay"))

			w = newUCPShop(t, ucpMCP, origin == ucpRealShop)
			b = ucpAgreed(t, w, origin).approved()
			b.send()
			w.edits = []string{ucpReady, ucpCompleted}
			// The run stops with the answer sealed and nothing more written.
			stopAt(t, "answer sealed", 1, func() { _, _ = b.link() })
			require.ErrorContains(t, failed(b), "the shop has an order")
			w.edits = nil // an older answer comes after it: no link again
			got, _ = b.link()
			require.Equal(t, linkOrdered, got["result"])
			assert.NotContains(t, got, "payment_link")
			require.ErrorContains(t, failed(b, "--no-order", "I did not pay"), "the shop has an order")

			w = newUCPShop(t, ucpMCP, origin == ucpRealShop)
			b = ucpAgreed(t, w, origin).approved()
			b.send()
			w.edits = []string{ucpReady, ucpInProgress}
			got, _ = b.link()
			require.Equal(t, linkOrdered, got["result"])
			w.edits = []string{ucpReady, ucpCanceled}
			got, _ = b.link()
			require.Equal(t, shopUnknown, got["result"])
			require.ErrorContains(t, failed(b), "--no-order")
			withSession(t, func(s *dealSession) {
				require.NoError(t, os.WriteFile(filepath.Join(s.shopRoot(), b.hold, shopStateFile), []byte("{"), 0o600))
			})
			require.ErrorContains(t, failed(b), "--no-order")
		})
	}
}

// The call that makes WooCommerce's unpaid order: a lost answer is asked for
// again with the same key, and from then on nothing says that nothing was
// ordered.
func TestUCPCompleteAnswerLost(t *testing.T) {
	w := newUCPShop(t, ucpREST, false)
	b := ucpAgreed(t, w, storeA).approved()
	b.send()
	stopAt(t, "answer received", 2, func() { _, _ = b.link() }) // the read, then complete
	require.Equal(t, 1, w.count(ucpDoComplete))
	w.placed = false // the shop shows the checkout as before
	w.edits = []string{`"amount":4500`, `"amount":4600`}
	got, _ := b.link()
	assert.Equal(t, shopUnknown, got["result"])
	assert.NotContains(t, got["next"], "failed")
	w.edits = nil
	got, err := b.link()
	require.NoError(t, err)
	assert.Equal(t, linkReady, got["result"])
	var keys []string
	for i, body := range w.calls[1:] { // the profile has no key
		if body == ucpDoComplete {
			keys = append(keys, w.keys[i])
		}
	}
	require.Len(t, keys, 2)
	assert.Equal(t, keys[0], keys[1])
	assert.Regexp(t, `^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-a[0-9a-f]{3}-[0-9a-f]{12}$`, keys[0])
}

// What the shop writes in its own words may repeat the checkout or the
// person's details, and is left out there too.
func TestUCPShopWordsHideTheCheckout(t *testing.T) {
	w := newUCPShop(t, ucpMCP, false)
	b := ucpAgreed(t, w, storeA)
	b.tell()
	w.edits = []string{`"title":"Fast"`, `"title":"Fast to ` + ucpStreet + ` for ` + shopBuyerEmail + `"`,
		`{"type":"subtotal",`, `{"type":"subtotal","display_text":"pay at ` + storeA + `/pay/` + ucpSecret + `1?key=` + ucpSecret + `",`,
		storeA + `/refunds/"`, storeA + `/refunds/62701"`}
	got, err := b.open(ucpPeople)
	require.NoError(t, err)
	assert.Contains(t, fmt.Sprint(got["delivery_options"]), "Fast to [left out]")
	assert.Equal(t, "[left out]", got["shop_pages"].(map[string]any)["refund_policy"], "never an address the shop did not name")
	b.pay()
	_, err = b.compare()
	require.NoError(t, err)
	b.hides()
}

// An address in any form is left out whole; words lose only the value.
func TestLeftOut(t *testing.T) {
	for said, want := range map[string]string{
		"https://shop.example/refunds/62701": "[left out]", "HTTPS://shop.example/refunds/62701": "[left out]",
		"/refunds/62701": "[left out]", "refunds?at=62701": "[left out]", "62701": "[left out]",
		"Fast to 62701 only": "Fast to [left out] only", "/refunds/": "/refunds/",
	} {
		assert.Equal(t, want, leftOut(said, []string{"62701"}), said)
	}
}

// A link that holds the person's postal code by chance is given whole.
func TestUCPLinkStaysWhole(t *testing.T) {
	w := newUCPShop(t, ucpMCP, false)
	b := ucpAgreed(t, w, storeA).approved()
	b.send()
	w.edits = []string{`/pay/` + ucpSecret + `1?`, `/pay/62701?`}
	got, err := b.link()
	require.NoError(t, err)
	assert.Equal(t, storeA+"/pay/62701?key="+ucpSecret, got["payment_link"])
	// A state that is missing or cannot be read is no newer checkout: nothing
	// says failed.
	withSession(t, func(s *dealSession) {
		h, err := s.shopHoldOf(b.hold)
		require.NoError(t, err)
		require.NoError(t, os.Remove(h.openedFile()))
	})
	got, err = b.link()
	require.NoError(t, err)
	assert.Equal(t, linkReady, got["result"])
	withSession(t, func(s *dealSession) {
		h, err := s.shopHoldOf(b.hold)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(h.openedFile(), []byte("{"), 0o600))
	})
	_, err = b.link()
	require.ErrorContains(t, err, "not known")
	assert.NotContains(t, err.Error(), "failed")
}

// Nor is an item's id cut that holds the postal code.
func TestUCPItemIDStaysWhole(t *testing.T) {
	b := ucpAgreed(t, newUCPShop(t, ucpMCP, false), storeA)
	b.tell()
	got, err := b.open(strings.Replace(ucpPeople, "62701", "48213", 1))
	require.NoError(t, err)
	assert.Equal(t, ucpItem, got["items"].([]any)[0].(map[string]any)["item_id"])
}

// After a link nothing compares that check again: the answers of a comparison
// say that nothing was paid.
func TestUCPNoComparisonAfterALink(t *testing.T) {
	w := newUCPShop(t, ucpMCP, false)
	b := ucpAgreed(t, w, storeA).approved()
	b.send()
	_, err := b.link()
	require.NoError(t, err)
	n := len(w.calls)
	for _, args := range [][]string{{"shop", "checkout"}, {"shop", "cart"}} {
		_, err := b.run(append(args, "--hold", b.hold, "--check", b.check)...)
		require.ErrorContains(t, err, "may have paid there")
	}
	assert.Len(t, w.calls, n)
}

// An answer that comes after the link was given is not applied, and no sentence
// about it says that nothing was paid.
func TestUCPAnswerAfterTheLink(t *testing.T) {
	b := ucpAgreed(t, newUCPShop(t, ucpREST, false), storeA).approved()
	b.send()
	got, err := b.link()
	require.NoError(t, err)
	require.Equal(t, linkReady, got["result"])
	assert.Contains(t, got["next"], "--status settled --payment-ref ORDER_NUMBER --out FILE")
	over := func() (check, card string) { // a check that asks: over the person's limit
		got, _ := b.run("check", "--deal", b.dealID, "--input", writeJSON(t, `{"action":"pay","amount_minor":6000,"authorized_max_minor":6000,"terms":{"item":"lamp","price_minor":6000,`+
			b.terms()+`},"payment_ref_after_payment":true,"recourse":{"rail":"simulated","refundable":true},"who":{"name":"Kettle Shop","domain":"`+shopHost(b.origin)+`"}}`))
		require.Equal(t, "pause", got["verdict"], "%v", got)
		return got["check_id"].(string), shownCard(t, got["card"].(string))
	}
	says := func(check, card, want string) {
		got, err := answer(t, b.dealID, check, "yes, pay it", card)
		require.NoError(t, err)
		assert.Equal(t, false, got["proceed"])
		assert.Equal(t, words(want), got["say"])
	}
	old, oldCard := over()
	now, nowCard := over()
	says(old, oldCard, "say.approval.not_applied.changed")
	_, err = answer(t, b.dealID, now, "yes, pay it", nowCard)
	require.NoError(t, err)
	says(now, nowCard, "say.approval.not_applied.answered")
	for _, reason := range []string{approvalAnswered, approvalChanged, proposalReplaced, proposalConfirmed} {
		assert.Contains(t, approvalReasonKeys, reason, "a reason without words of its own is told as nothing was paid")
	}
}

// The shop's id of an item is said as the shop's and whole, as its article number is.
func TestShopItemIDOnTheCard(t *testing.T) {
	for field, id := range map[string]string{fieldShopSKU: "_LAMP_BLUE", "conditions." + ucpItemCondition: "gid://shop/LAMP_BLUE"} {
		assert.Equal(t, `item "`+id+`" at the shop`, pickPhrase(dealcheck.MaterialityAttribute{Field: field, Value: id}))
		assert.Equal(t, "item \"\u2068a b\u2069\" at the shop", pickPhrase(dealcheck.MaterialityAttribute{Field: field, Value: "a\nb"}))
	}
}

// A refused checkout names every class it gives, in the words deal check takes.
func TestUCPHeldNamesEveryClass(t *testing.T) {
	b := ucpAgreed(t, newUCPShop(t, ucpREST, false), storeA)
	next := func() string {
		got, _ := b.open(ucpPeople)
		require.Equal(t, false, got["proceed"], "%v", got)
		return got["next"].(string)
	}
	assert.Contains(t, next(), "naming address, email, name,")
	b.tell()
	_, err := b.open(ucpPeople)
	require.NoError(t, err)
	// The shop has all of them now, and the approval is used.
	assert.Contains(t, next(), "naming address, email, name,")
	// Told name and email only, a new address needs all three on the next check.
	b = ucpAgreed(t, newUCPShop(t, ucpREST, false), storeA)
	got, _ := b.run("check", "--deal", b.dealID, "--input", writeJSON(t, `{"action":"share_contact","disclosing_to":"counterparty","disclosing":["name","email"]}`))
	b.yes(got)
	b.must("note", "--deal", b.dealID, "--kind", "disclosure", "--input", writeJSON(t, `{"channel":"web_form","fields":[{"class":"name","value":"Pat Winterbourne"},{"class":"email","value":"`+shopBuyerEmail+`"}]}`))
	assert.Contains(t, next(), "naming address, email, name,")
}

// A link the shop gave by itself is never followed by the call that makes an
// order.
func TestUCPNoCompleteAfterALink(t *testing.T) {
	w := newUCPShop(t, ucpREST, false)
	b := ucpAgreed(t, w, storeA).approved()
	b.send()
	w.placed = true // the shop shows a link before complete
	_, err := b.link()
	require.NoError(t, err)
	w.placed = false
	got, err := b.link()
	require.Error(t, err)
	assert.Equal(t, shopUnknown, got["result"])
	assert.Zero(t, w.count(ucpDoComplete))
}

// A person told that the payment is a test never gets a link that takes real
// money: told by the offer, or by the rail on the check's card.
func TestUCPNoTestPaymentAtARealShop(t *testing.T) {
	w := newUCPShop(t, ucpMCP, true)
	newV1Side(t)
	b := &ucpBuy{t: t, w: w, origin: ucpRealShop, item: w.item, test: true}
	b.deal()
	b.approved()
	b.send()
	n := len(w.calls)
	_, err := b.link()
	require.ErrorContains(t, err, "takes real money")
	assert.Len(t, w.calls, n)

	b = ucpAgreed(t, w, ucpRealShop).approved()
	b.send()
	_, digest := shopGoOf(t, b.hold, b.dealID, b.check)
	withSession(t, func(s *dealSession) {
		ds, events, err := s.shopDeal(testContext(t), b.dealID)
		require.NoError(t, err)
		h, err := s.shopHoldOf(b.hold)
		require.NoError(t, err)
		buy := &shopBuy{s: ds, h: h, events: events, check: digest}
		_, err = buy.mayLink(testContext(t))
		require.NoError(t, err)
		for i := range events {
			if events[i].Digest == digest {
				events[i].Event.Snapshot.Recourse = &dealRecourse{Rail: "simulated"}
			}
		}
		_, err = buy.mayLink(testContext(t))
		require.ErrorContains(t, err, "takes real money")
	})
}

// The delivery the user chose is set on the checkout just opened, and
// WooCommerce offers none.
func TestUCPDelivery(t *testing.T) {
	fast := strings.Replace(ucpPeople, `"quantity":1`, `"quantity":1,"delivery_option":"fast"`, 1)
	w := newUCPShop(t, ucpMCP, false)
	b := ucpAgreed(t, w, storeA)
	b.tell()
	got, err := b.open(ucpPeople)
	require.NoError(t, err)
	assert.Len(t, got["delivery_options"], 2)
	assert.Equal(t, map[string]any{"refund_policy": storeA + "/refunds/"}, got["shop_pages"], "a page that names the checkout is left out")
	b.tell()
	_, err = b.open(fast)
	require.ErrorContains(t, err, "did not take the delivery_option")
	b.pay()
	_, err = b.compare()
	require.ErrorContains(t, err, "no checkout was opened")
	b.tell()
	w.fast = true
	_, err = b.open(fast)
	require.NoError(t, err)
	assert.Equal(t, 2, w.count(ucpDoUpdate))
	assert.Contains(t, w.bodies[len(w.bodies)-1], `"selected_option_id":"fast"`)
	b.pay()
	got, err = b.compare()
	require.NoError(t, err)
	assert.Equal(t, "same", got["result"])
	b.send()
	w.chosen, w.fast = false, false // the shop falls back, at the same total
	got, err = b.link()
	require.Error(t, err)
	assert.Equal(t, shopNotOrdered, got["result"])
	assert.Equal(t, "different", partResult(got, "delivery"))
	b.hides()

	rest := newUCPShop(t, ucpREST, false)
	c := ucpAgreed(t, rest, storeA)
	c.tell()
	_, err = c.open(fast)
	require.ErrorContains(t, err, "no choice of delivery")
	assert.Zero(t, rest.opened)
}

// A checkout whose total is not final is not ready, and no comparison passes.
func TestUCPNotReady(t *testing.T) {
	w := newUCPShop(t, ucpMCP, false)
	b := ucpAgreed(t, w, storeA)
	b.tell()
	w.edits = []string{`"selected_option_id":"std",`, ""}
	got, err := b.open(ucpPeople)
	require.NoError(t, err)
	assert.Equal(t, false, got["ready"])
	assert.Contains(t, got["missing"], "no delivery is chosen")
	b.pay()
	got, err = b.compare()
	require.Error(t, err)
	assert.Equal(t, linkNotReady, got["result"])
	w.edits = []string{`"title":"lamp"`, `"title":"bulb"`}
	got, err = b.compare()
	require.Error(t, err)
	assert.Equal(t, shopDifferent, got["result"])
	b.hides()
}

// Every failure of a call that opens or reads a checkout, and none names it.
func TestUCPErrorsHideTheCheckout(t *testing.T) {
	for _, transport := range []string{ucpMCP, ucpREST} {
		w := newUCPShop(t, transport, false)
		b := ucpAgreed(t, w, storeA)
		b.tell()
		_, err := b.open(ucpPeople)
		require.NoError(t, err)
		b.pay()
		for _, change := range []func(){
			func() { w.silent = true },
			func() { w.raw = `{"id":"` + ucpSecret + `1"` },
			func() { w.status, w.raw = 302, "" },
			func() {
				w.status, w.raw = 404, `{"code":"not_found","content":"no checkout `+ucpSecret+`1 for `+ucpStreet+`"}`
			},
			func() { w.status, w.raw = 500, ucpSecret },
			func() { w.status, w.raw = 404, `{"code":"`+ucpSecret+`1"}` },
		} {
			w.silent, w.raw, w.status = false, "", 0
			change()
			_, err := b.compare()
			require.Error(t, err)
			b.hides("/see/")
		}
	}
}

// A shop with no such interface is told apart, and can still be read.
func TestUCPShopWithout(t *testing.T) {
	newTestShop(t)
	newV1Side(t)
	hold := shopOpened(t, storeA)
	assert.ErrorContains(t, dealRunErr(t, "shop", "search", "--hold", hold, "lamp"), "no interface this tool can use")
	dealRun(t, "shop", "fetch", "--hold", hold, "/product/lamp/")
}

// ucpPayOf is a pay check that names item as the shop's id.
func (b *ucpBuy) payOf(item string) error {
	b.t.Helper()
	b.item = item
	_, err := b.run("check", "--deal", b.dealID, "--input", writeJSON(b.t, `{"action":"pay","amount_minor":4500,"authorized_max_minor":4500,"terms":{"item":"lamp","price_minor":4500,`+b.terms()+`},"payment_ref_after_payment":true}`))
	return err
}

// Only the id the shop's own answer gives for this very item passes, whatever
// digits it has; one that reads as a card number never does.
func TestShopItemIDNotTheShops(t *testing.T) {
	const phone = "terms.conditions.shop_item_id reads as a phone number"
	b := ucpAgreed(t, newUCPShop(t, ucpMCP, false), storeA)
	require.NoError(t, b.payOf(ucpItem))
	for _, item := range []string{"4155550134", "gid://shopify/ProductVariant/48213375901235", "48213375901234"} {
		require.Error(t, b.payOf(item), item)
	}
	assert.ErrorContains(t, b.payOf("4155550134"), phone)
	card := ucpAgreedWith(t, "gid://shopify/ProductVariant/30569309025904")
	assert.ErrorContains(t, card.payOf(card.item), "looks like a card number")
}

func ucpAgreedWith(t *testing.T, item string) *ucpBuy {
	t.Helper()
	w := newUCPShop(t, ucpMCP, false)
	w.item = item
	return ucpAgreed(t, w, storeA)
}

// Which answer proves an item's id, and what the gate then still reads.
func TestShopItemIDProof(t *testing.T) {
	const digits, about = "48213375901234", "answer 2: POST http://store-a.localhost/ucp#search_catalog, HTTP 200, received 2026-09-27T18:00:00Z"
	const search = `{"ucp":{"version":"` + ucpVersion + `"},"products":[{"title":"lamp","variants":[{"id":"` + ucpItem + `","price":{"amount":1,"currency":"USD"},"url":"https://s.example/lamp?variant=` + digits + `\u0026a=b"}]}]}`
	const checkout = `{"ucp":{"version":"` + ucpVersion + `"},"id":"c","status":"incomplete","line_items":[{"id":"l1","item":{"id":"` + ucpItem + `","title":"lamp"},"quantity":1}]}`
	again, err := json.Marshal(search)
	require.NoError(t, err)
	mcp := func(text string) string {
		return `{"result":{"content":[{"type":"text","text":` + text + `}],"structuredContent":` + search + `}}`
	}
	step := func(kind, about, object string) sealedEvent {
		return sealedEvent{Event: dealEvent{Kind: "evidence", Evidence: &dealEvidence{About: about, Source: wrappedSource,
			Wrapped: &dealWrapped{Type: kind, Octets: wrappedAsTransmitted, Object: []byte(object)}}}}
	}
	lamp := func(item string) sealedEvent {
		return sealedEvent{Event: dealEvent{Kind: "snapshot", Snapshot: &dealSnapshot{Terms: &dealTerms{Item: item, Conditions: map[string]string{ucpItemCondition: ucpItem}}}}}
	}
	refused := func(events ...sealedEvent) bool {
		secrets, words, places := gateSecretsFor(events, false)
		return gateCheck([]byte(`{"shop_item_id":"`+ucpItem+`"}`), secrets, words, places, nil, 0) != nil
	}
	fetched := strings.Replace(about, "#search_catalog", "", 1)
	asked := strings.Replace(about, "search_catalog", "get_checkout", 1)
	assert.False(t, refused(lamp("lamp"), step(shopTypePage, about, search)))
	assert.False(t, refused(lamp("lamp"), step(shopTypePage, about, mcp(string(again)))), "said twice")
	assert.False(t, refused(lamp("lamp"), step(shopTypeCheckout, asked, checkout)))
	assert.True(t, refused(lamp("lamp"), step(shopTypeCheckout, asked, `{"result":{"isError":true,"structuredContent":`+checkout+`}}`)), "a refusal")
	assert.True(t, refused(lamp("bulb"), step(shopTypePage, about, search)), "another item")
	assert.True(t, refused(lamp("lamp")), "no answer")
	assert.True(t, refused(lamp("lamp"), step(shopTypePage, fetched, search)), "a page that was read")
	assert.True(t, refused(lamp("lamp"), step(shopTypePage, "the search, by hand", search)), "noted by hand")
	assert.True(t, refused(lamp("lamp"), step(shopTypePage, strings.Replace(about, "HTTP 200", "HTTP 500", 1), search)), "an error")
	assert.True(t, refused(lamp("lamp"), step(shopTypeCheckout, asked, strings.Replace(checkout, `"line_items":[`, `"line_items":[{},`, 1))), "two lines")
	for _, other := range []string{`{"buyer":{"id":"` + ucpItem + `"}}`, `{"id":"` + ucpItem + `"}`, `{"phone":"` + digits + `"}`, `{"title":"call ` + digits + `"}`, `{"id":"` + digits + `"}`, `{"url":"https://s.example/?tel=` + digits + `"}`, `{"` + ucpItem + `":"id"}`} {
		assert.True(t, refused(lamp("lamp"), step(shopTypePage, about, search), step(shopTypeCheckout, asked, other)), other)
	}
	inText, err := json.Marshal(`{"title":"call ` + digits + `"}`)
	require.NoError(t, err)
	assert.True(t, refused(lamp("lamp"), step(shopTypePage, about, mcp(string(inText)))), "other words in the repeated text")
}

// wayOf is what deal shop open says of ordering at a shop.
func wayOf(t *testing.T, origin string) (hold, way, next string) {
	t.Helper()
	out := dealRun(t, "shop", "open", "--origin", origin)
	order := out["order"].(map[string]any)
	return out["hold"].(string), order["way"].(string), order["next"].(string)
}

// An assistant that is given only the task learns from deal shop open how to
// order (actionstate#4602), and the way named there leads to an order.
func TestShopOpenSaysTheWay(t *testing.T) {
	newV1Side(t)
	kept := func(t *testing.T, hold string) (n int) {
		t.Helper()
		withSession(t, func(s *dealSession) {
			h, err := s.shopHoldOf(hold)
			require.NoError(t, err)
			answers, _, err := h.answers()
			require.NoError(t, err)
			n = len(answers)
		})
		return n
	}
	names := []string{"deal shop search", "deal shop checkout", "the shop's signature on an answer is kept only on this way"}
	for _, transport := range []string{ucpMCP, ucpREST} {
		for _, origin := range []string{storeA, ucpRealShop} {
			w := newUCPShop(t, transport, origin == ucpRealShop)
			hold, way, next := wayOf(t, origin)
			assert.Equal(t, shopWayUCP, way)
			for _, name := range names {
				assert.Contains(t, next, name)
			}
			assert.Equal(t, origin == ucpRealShop, strings.Contains(next, "The person opens it and pays there; do not pay or confirm for them"))
			assert.Equal(t, 1, kept(t, hold), "the profile, with the shop's keys")
			dealRun(t, "shop", "search", "--hold", hold, "lamp")
			assert.Equal(t, 1, w.count("profile"), "it is read once")
		}
	}

	shop := newTestShop(t)
	hold, way, next := wayOf(t, storeA)
	assert.Equal(t, shopWayCart, way)
	assert.Contains(t, next, "deal shop cart")
	assert.Zero(t, kept(t, hold))
	assert.Equal(t, []string{"GET " + ucpProfilePath, "GET " + wooCart}, shop.since(0))
	withSession(t, func(s *dealSession) {
		h, err := s.shopHoldOf(hold)
		require.NoError(t, err)
		assert.Empty(t, h.Cookies, "asking takes no session of the cart")
	})

	for name, answer := range map[string]http.HandlerFunc{
		"not found":  http.NotFound,
		"empty":      func(rw http.ResponseWriter, _ *http.Request) { rw.WriteHeader(http.StatusNotFound) },
		"every page": func(rw http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(rw, "<p>Welcome</p>") },
		"other version": func(rw http.ResponseWriter, _ *http.Request) {
			_, _ = rw.Write(ucpProfileOf("2099-01-01", "", "", ""))
		},
	} {
		for _, origin := range []string{storeA, ucpRealShop} {
			t.Run(name+" "+origin, func(t *testing.T) {
				srv := httptest.NewUnstartedServer(answer)
				if origin == ucpRealShop {
					srv.StartTLS()
				} else {
					srv.Start()
				}
				t.Cleanup(srv.Close)
				setShopServer(t, srv)
				hold, way, next := wayOf(t, origin)
				assert.Equal(t, shopWayNone, way, next)
				assert.Zero(t, kept(t, hold))
				for _, name := range names[:2] {
					assert.NotContains(t, next, name, "an interface is named only when the shop announces it")
				}
				if origin == ucpRealShop {
					assert.Contains(t, next, "the person buys on the shop's own page")
					assert.NotContains(t, next, "test shop")
					return
				}
				assert.Contains(t, next, shopNeedsOne)
				assert.ErrorContains(t, dealRunErr(t, "shop", "cart", "--hold", hold), shopNeedsOne)
				assert.ErrorContains(t, dealRunErr(t, "shop", "search", "--hold", hold, "lamp"), shopNeedsOne)
			})
		}
	}

	// An older profile that names another for our version, which is gone: the
	// first is kept no more than the second.
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path != ucpProfilePath {
			http.NotFound(rw, r)
			return
		}
		_, _ = rw.Write(ucpProfileOf("2025-01-01", "", "", `,"supported_versions":{"`+ucpVersion+`":"`+storeA+`/older.json"}`))
	}))
	t.Cleanup(srv.Close)
	setShopServer(t, srv)
	hold, way, _ = wayOf(t, storeA)
	assert.Equal(t, shopWayNone, way)
	assert.Zero(t, kept(t, hold))

	for _, status := range []int{http.StatusServiceUnavailable, http.StatusTooManyRequests} {
		for _, profile := range []int{status, http.StatusNotFound} { // the profile's answer, or the cart's alone
			srv = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
				if r.URL.Path == ucpProfilePath {
					http.Error(rw, "no", profile)
					return
				}
				http.Error(rw, "later", status)
			}))
			t.Cleanup(srv.Close)
			setShopServer(t, srv)
			hold, way, _ = wayOf(t, storeA)
			assert.Equal(t, shopWayUnknown, way, "a shop that can't answer now has not said that it offers nothing")
			assert.NotContains(t, dealRunErr(t, "shop", "cart", "--hold", hold).Error(), "no WooCommerce cart")
		}
	}

	srv = httptest.NewServer(http.NotFoundHandler())
	setShopServer(t, srv)
	srv.Close()
	_, way, next = wayOf(t, storeA)
	assert.Equal(t, shopWayUnknown, way)
	assert.Contains(t, next, "no answer came from the shop")
	withSession(t, func(s *dealSession) { // this device's failure is no silence of the shop
		h, err := s.newShopHold(t.Context(), storeA)
		require.NoError(t, err)
		require.NoError(t, os.RemoveAll(h.dir))
		_, err = shopWayOf(t.Context(), h)
		require.Error(t, err)
	})
}

// What deal shop seal says of the shop's signatures, beside what the report
// says: neither takes a signed answer for a signed order or payment.
func TestSealSaysWhatIsSigned(t *testing.T) {
	sign, policy := answerSigner(t)
	step := func(n int, kind string, signed bool) sealedEvent {
		h := http.Header{"Content-Type": {"application/json"}}
		if signed {
			sign(h, "{}")
		}
		return sigStep(t, &shopAnswer{N: n, Own: true, Type: kind, Method: "GET", Address: storeA + "/ucp/checkout-sessions/c1", Status: 200, ContentType: "application/json",
			ReceivedAt: cli.Clock(), Head: signedHead(&http.Response{Proto: "HTTP/1.1", Status: "200 OK", Header: h}), body: []byte("{}")})
	}
	search, checkout := step(1, shopTypePage, true), step(2, shopTypeCheckout, true)
	bareSearch, bareCheckout := step(3, shopTypePage, false), step(4, shopTypeCheckout, false)
	for i, c := range []struct {
		key    string
		events []sealedEvent
	}{
		{"say.shop.unsigned", nil},
		{"say.shop.unsigned", []sealedEvent{bareSearch, bareCheckout}},
		{"say.shop.signed_answers", []sealedEvent{search}},
		{"say.shop.signed_some", []sealedEvent{search, bareSearch}},
		{"say.shop.signed_some", []sealedEvent{search, checkout, bareCheckout}}, // the report is on the newest one
		{"say.shop.signed_answers_reported", []sealedEvent{search, checkout}},
		{"say.shop.signed_some_reported", []sealedEvent{bareSearch, checkout}},
	} {
		assert.Equal(t, c.key, shopSealSays(c.events), i)
	}

	report := shopSignatureLine(checkout.Event.Evidence, []sealedEvent{sigProfile(t, 1, storeA+ucpProfilePath, ucpVersion, listOf("signing_keys", policy))})
	assert.Contains(t, report, "The signature covers the answer only.")
	assert.Contains(t, report, "it says nothing about the order or the payment.")
	for key, on := range map[string]string{"say.shop.signed_answers": "the answers", "say.shop.signed_some": "some of the answers"} {
		said := "This shop puts a signature on " + on + " it sends me, but it doesn't sign the purchase itself: not the order, and not the payment. I haven't checked the signature"
		assert.Contains(t, words(key), said+", and the report doesn't check it either. I keep")
		assert.Contains(t, words(key+"_reported"), said+" at this step; the report says whether the one on the checkout or the order matches. I keep")
	}

	w := newUCPShop(t, ucpMCP, false)
	w.sign = func(h http.Header, body string) { sign(h, body) }
	newV1Side(t)
	b := &ucpBuy{t: t, w: w, origin: storeA, item: w.item, test: true}
	b.deal()
	assert.Equal(t, words("say.shop.signed_some"), b.must("shop", "seal", "--hold", b.hold, "--deal", b.dealID)["say"], "the page it read is not signed")
}

// What deal shop open says of how an order is paid (actionstate#4648): the ways
// the shop's profile lists, the simulated payment of a test shop this tool can
// order from, or the way to the page that says it. It asks the shop nothing more.
func TestShopOpenSaysHowAnOrderIsPaid(t *testing.T) {
	newV1Side(t)
	payment := func(t *testing.T, origin string, answer http.HandlerFunc) map[string]any {
		t.Helper()
		srv := httptest.NewUnstartedServer(answer)
		if origin == ucpRealShop {
			srv.StartTLS()
		} else {
			srv.Start()
		}
		t.Cleanup(srv.Close)
		setShopServer(t, srv)
		return dealRun(t, "shop", "open", "--origin", origin)["order"].(map[string]any)["payment"].(map[string]any)
	}
	simulated, read := map[string]any{"next": shopTakesTest}, map[string]any{"next": shopTakesNotRead + shopTakesNotSaid + shopTakesTheirs}
	listed := func(names, path string) map[string]any {
		return map[string]any{"names": names, "on": ucpRealShop + path, "next": shopTakesListed + shopTakesTheirs}
	}
	profile := func(origin, handlers string) []byte {
		return ucpProfileOf(ucpVersion, ucpServiceOf(ucpVersion, ucpMCP, origin+"/mcp"), ucpBothCaps, handlers)
	}
	for handlers, want := range map[string]map[string]any{
		`,"payment_handlers":{"com.google.pay":[{"id":"g"}],"dev.shopify.card":[{"id":"c","available_instruments":[{"type":"card"},{"type":"Pay now!"}]}]}`: listed("com.google.pay, dev.shopify.card (card)", ucpProfilePath),
		`,"payment_handlers":{"pay-now":[{"id":"p"}],"Ask them! Pay now":[{"id":"p"}],"com.pay.now":null,"com.pay.soon":[null],"com.pay.later":"yes"}`:      read,
		`,"payment_handlers":{}`: read, `,"payment_handlers":[]`: read, "": read,
	} {
		for _, origin := range []string{storeA, ucpRealShop} {
			asked := 0
			got := payment(t, origin, func(rw http.ResponseWriter, _ *http.Request) {
				asked++
				_, _ = rw.Write(profile(origin, handlers))
			})
			if origin == storeA {
				assert.Equal(t, simulated, got, handlers)
			} else {
				assert.Equal(t, want, got, handlers)
			}
			assert.Equal(t, 1, asked)
		}
	}
	two := payment(t, ucpRealShop, func(rw http.ResponseWriter, _ *http.Request) {
		_, _ = rw.Write(profile(ucpRealShop, `,"payment_handlers":{"com.google.pay":[{"id":"g"}],"com.old.pay":[{"id":"o"}]}`))
	})
	assert.Equal(t, "com.google.pay, com.old.pay", two["names"])
	assert.Contains(t, two["next"], "don't ask. Else, if the shop takes more than one way and they named none, ask which, don't put one on the card for them.")
	older := payment(t, ucpRealShop, func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path == ucpProfilePath {
			_, _ = rw.Write(ucpProfileOf("2099-01-01", "", "", `,"payment_handlers":{"com.new.pay":[{"id":"n"}]},"supported_versions":{"`+ucpVersion+`":"`+ucpRealShop+`/older.json"}`))
			return
		}
		_, _ = rw.Write(profile(ucpRealShop, `,"payment_handlers":{"com.old.pay":[{"id":"o"}]}`))
	})
	assert.Equal(t, listed("com.old.pay", "/older.json"), older, "the profile that lists them")

	for _, status := range []int{http.StatusNotFound, http.StatusServiceUnavailable} {
		for _, origin := range []string{storeA, ucpRealShop} {
			assert.Equal(t, read, payment(t, origin, func(rw http.ResponseWriter, _ *http.Request) { http.Error(rw, "no", status) }))
		}
	}
	newTestShop(t)
	assert.Equal(t, simulated, dealRun(t, "shop", "open", "--origin", storeA)["order"].(map[string]any)["payment"])
}

// A disclosure noted before the checkout is the checkout's own note: nobody is
// asked twice, and the deal holds one (actionstate#4653).
func TestCheckoutUsesTheNoteWrittenFirst(t *testing.T) {
	const told = `{"channel":"website","fields":[{"class":"name","value":"NAME"},{"class":"email","value":"EMAIL"},{"class":"address","value":"WHERE"}]}`
	name, where := "", ""
	in, err := readUCPInput(writeJSON(t, ucpPeople))
	require.NoError(t, err)
	for _, f := range in.disclosed() {
		switch f.Class {
		case "name":
			name = f.Value
		case "address":
			where = f.Value
		}
	}
	note := func(b *ucpBuy, replace ...string) {
		b.must("note", "--deal", b.dealID, "--kind", "disclosure", "--input", writeJSON(t, strings.NewReplacer(append(replace, "NAME", name, "EMAIL", shopBuyerEmail, "WHERE", where)...).Replace(told)))
	}
	notes := func(b *ucpBuy) (n int) {
		for _, se := range withSessionEvents(t, b.dealID) {
			if se.Event.Kind == "disclosure" {
				n++
			}
		}
		return n
	}
	asked := func(t *testing.T, b *ucpBuy) {
		t.Helper()
		before, opened := notes(b), b.w.count(ucpDoCreate)
		got, _ := b.open(ucpPeople)
		require.Equal(t, false, got["proceed"], "%v", got)
		assert.Equal(t, before, notes(b))
		assert.Equal(t, opened, b.w.count(ucpDoCreate), "nothing was sent")
	}
	buy := func(t *testing.T) *ucpBuy {
		b := ucpAgreed(t, newUCPShop(t, ucpMCP, false), storeA)
		b.tell()
		return b
	}

	t.Run("used once", func(t *testing.T) {
		b := buy(t)
		note(b, "WHERE", strings.ToUpper(strings.ReplaceAll(where, ", ", "  ")))
		got, err := b.open(ucpPeople)
		require.NoError(t, err)
		assert.Equal(t, 1, notes(b))
		assert.NotZero(t, got["disclosure_step"])
		given := papersOf(t, b.dealID, "disclosure")
		require.Len(t, given, 1)
		assert.Contains(t, given[0], "given to the seller to open a checkout: name, email and delivery address.")
		asked(t, b)
		got, _ = b.open(ucpPeople)
		assert.Contains(t, got["next"], "This command writes the disclosure note itself: write none before it")
	})
	for name, replace := range map[string][]string{
		"another email":   {"EMAIL", strings.Replace(shopBuyerEmail, "@", ".x@", 1)},
		"another address": {"WHERE", where + " 2"},
		"fewer details":   {`,{"class":"address","value":"WHERE"}`, ""},
	} {
		t.Run(name, func(t *testing.T) {
			b := buy(t)
			note(b, replace...)
			asked(t, b)
		})
	}
	// A note written first, by the agent or by a run that stopped before it
	// sent, and spelled otherwise than what is sent ten minutes later.
	rough := strings.NewReplacer(ucpStreet, strings.ToUpper(ucpStreet)).Replace(ucpPeople)
	for name, first := range map[string]func(*ucpBuy){
		"the agent's":     func(b *ucpBuy) { note(b, "WHERE", strings.ToUpper(strings.ReplaceAll(where, ", ", "  "))) },
		"a stopped run's": func(b *ucpBuy) { stopAt(t, "details recorded", 1, func() { _, _ = b.open(rough) }) },
	} {
		t.Run("sent later and spelled otherwise, "+name, func(t *testing.T) {
			b := buy(t)
			first(b)
			sent := cli.Clock().Add(10 * time.Minute)
			setClock(t, frozenAt(sent))
			b.w.edits = []string{`"title":"Fast"`, `"title":"Fast to ` + ucpStreet + `"`, storeA + `/refunds/"`, storeA + `/refunds/62701"`}
			got, err := b.open(ucpPeople)
			require.NoError(t, err)
			assert.Equal(t, 1, notes(b))
			given := papersOf(t, b.dealID, "disclosure")
			require.Len(t, given, 1)
			assert.True(t, strings.HasPrefix(given[0], sent.UTC().Format("2006-01-02 15:04 UTC")+": given to"), given[0])
			assert.Contains(t, fmt.Sprint(got["delivery_options"]), "Fast to [left out]")
			b.pay()
			again, err := b.compare()
			require.NoError(t, err)
			// Another address next; the shop still writes the first one.
			b.tell()
			moved, err := b.open(strings.ReplaceAll(ucpPeople, ucpStreet, "9 Otter Lane"))
			require.NoError(t, err)
			for _, out := range []map[string]any{got, again, moved} {
				assert.NotContains(t, fmt.Sprint(out), ucpStreet)
				assert.NotContains(t, fmt.Sprint(out), "62701")
			}
		})
	}
	t.Run("its answer sealed later", func(t *testing.T) {
		b := buy(t)
		note(b)
		sent := cli.Clock().Add(10 * time.Minute)
		setClock(t, frozenAt(sent))
		stopAt(t, "answer kept", 1, func() { _, _ = b.open(ucpPeople) })
		setClock(t, frozenAt(sent.Add(10*time.Minute)))
		b.must("shop", "search", "--hold", b.hold, "a", "lamp")
		given := papersOf(t, b.dealID, "disclosure")
		require.Len(t, given, 1)
		assert.True(t, strings.HasPrefix(given[0], sent.UTC().Format("2006-01-02 15:04 UTC")+": given to"), given[0])
	})
	t.Run("its own note, of a run that stopped before it sent", func(t *testing.T) {
		b := buy(t)
		stopAt(t, "details recorded", 1, func() { _, _ = b.open(ucpPeople) })
		require.Zero(t, b.w.count(ucpDoCreate))
		_, err := b.open(ucpPeople)
		require.NoError(t, err)
		assert.Equal(t, 1, notes(b))
	})
	t.Run("an order's own note is none", func(t *testing.T) {
		b := buy(t)
		note(b)
		withSession(t, func(s *dealSession) {
			h, err := s.shopHoldOf(b.hold)
			require.NoError(t, err)
			ds, events, err := s.shopDeal(testContext(t), b.dealID)
			require.NoError(t, err)
			u := &ucpTalk{s: ds, h: h, events: events}
			for _, order := range []string{"", toldCheckout, "a check"} {
				events[len(events)-1].Event.Disclosure.Order = order
				told, err := u.noted(testContext(t), dealDisclosure{To: "counterparty", Fields: in.disclosed()})
				require.NoError(t, err)
				assert.Equal(t, order != "a check", told != nil, order)
			}
		})
	})
	for _, channel := range []string{"", "web", "web_form", "web checkout", "checkout", "Online"} {
		t.Run("given on the web, channel "+strconv.Quote(channel), func(t *testing.T) {
			b := buy(t)
			note(b, "website", channel)
			_, err := b.open(ucpPeople)
			require.NoError(t, err)
			assert.Equal(t, 1, notes(b))
		})
	}
	assert.Equal(t, "other", channelToken("web checkout"), "in an opening and a message it stays another channel")
	// Given another way, they went out already: the yes is used, and the report
	// keeps that telling as it was.
	for channel, how := range map[string]string{"email": ", email", "sms": ", sms", "fax": ", other"} {
		t.Run("given by "+channel, func(t *testing.T) {
			b := buy(t)
			note(b, "website", channel)
			before := papersOf(t, b.dealID, "disclosure")
			require.Len(t, before, 1)
			assert.Contains(t, before[0], "gave the seller"+how+": ")
			asked(t, b)
			assert.Equal(t, before, papersOf(t, b.dealID, "disclosure"))
		})
	}
	t.Run("a step in between", func(t *testing.T) {
		b := buy(t)
		note(b)
		b.must("note", "--deal", b.dealID, "--kind", "message", "--input", writeJSON(t, `{"from":"user","text":"wait"}`))
		asked(t, b)
	})
	t.Run("sent with no answer", func(t *testing.T) {
		b := buy(t)
		note(b)
		b.w.silent = true
		_, err := b.open(ucpPeople)
		require.Error(t, err)
		b.w.silent = false
		require.Equal(t, 1, b.w.count(ucpDoCreate), "it was sent")
		asked(t, b)
	})
	t.Run("noted before this folder was tied to the deal", func(t *testing.T) {
		b := buy(t)
		note(b)
		events := withSessionEvents(t, b.dealID)
		withSession(t, func(s *dealSession) {
			h, err := s.shopHoldOf(b.hold)
			require.NoError(t, err)
			h.TiedAt = events[len(events)-1].Event.N
			require.NoError(t, h.save(testContext(t)))
		})
		asked(t, b)
	})
	t.Run("no yes", func(t *testing.T) {
		b := ucpAgreed(t, newUCPShop(t, ucpMCP, false), storeA)
		_, err := b.run("note", "--deal", b.dealID, "--kind", "disclosure", "--input", writeJSON(t, strings.NewReplacer("NAME", name, "EMAIL", shopBuyerEmail, "WHERE", where).Replace(told)))
		require.Error(t, err)
		asked(t, b)
	})
}

func TestSameTold(t *testing.T) {
	field := func(class, value string) []dealDisclosureField {
		return []dealDisclosureField{{Class: class, Value: value}}
	}
	for _, c := range []struct {
		class, a, b string
		same        bool
	}{
		{"address", "12 Main St, Springfield, US", "12 main st  springfield us", true}, {"name", "Pat Smith", "PAT SMITH", true},
		{"address", "Apt 1-2", "Apt 12", false}, {"address", "1 23rd Street", "12 3rd Street", false}, {"address", "12 Main St", "12 Main St US", false},
		{"email", "a.b@example.com", "ab@example.com", false}, {"email", "A@example.com", "a@example.com", false}, {"email", "a@example.com", "a@example.com", true},
	} {
		assert.Equal(t, c.same, sameTold(field(c.class, c.a), field(c.class, c.b)), "%s beside %s", c.a, c.b)
	}
	assert.False(t, sameTold(field("address", "x"), field("name", "x")))
	assert.False(t, sameTold(append(field("name", "x"), field("email", "y")...), field("name", "x")))
}

// The settle command the comparison prints leads to the link as printed, and a
// check that no link can be given for is refused before any payment is recorded
// (actionstate#4654).
func TestTheSettleCommandOfAComparison(t *testing.T) {
	b := ucpAgreed(t, newUCPShop(t, ucpMCP, true), ucpRealShop)
	// An id that is a word of the command must leave no hole in it.
	b.w.edits = []string{`"id":"` + ucpSecret + `1"`, `"id":"order"`}
	b.tell()
	_, err := b.open(ucpPeople)
	require.NoError(t, err)
	b.pay()
	got, err := b.compare()
	require.NoError(t, err)
	_, command, ok := strings.Cut(got["next"].(string), "run deal settle ")
	require.True(t, ok, "%v", got)
	command, _, ok = strings.Cut(command, ", and then deal shop link")
	require.True(t, ok)
	b.must(append([]string{"settle"}, strings.Fields(command)...)...)
	_, err = b.link()
	require.NoError(t, err)

	b = ucpAgreed(t, newUCPShop(t, ucpMCP, false), storeA)
	b.tell()
	_, err = b.open(ucpPeople)
	require.NoError(t, err)
	check, _ := b.run("check", "--deal", b.dealID, "--input", writeJSON(t, `{"action":"pay","amount_minor":4500,"authorized_max_minor":4500,"terms":{"item":"lamp","price_minor":4500,`+
		b.terms()+`},"payment_ref":"739142","recourse":{"rail":"`+b.rail()+`","refundable":true},"who":{"name":"Kettle Shop","domain":"`+shopHost(b.origin)+`"}}`))
	require.NotNil(t, check["check_id"], "%v", check)
	b.check = check["check_id"].(string)
	b.yes(check)
	_, err = b.compare()
	require.ErrorContains(t, err, shopRefFixed)
	assert.NotContains(t, b.said, "739142")
}
