// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// The cart and the order of a stock WooCommerce shop, through its public Store
// API, and the comparison of both with the check the person approved
// (actionstate#4340). This file holds everything that is WooCommerce's. There
// is no general POST: a POST goes to one of the two addresses below, at a test
// shop only.
const (
	wooCart     = "/wp-json/wc/store/v1/cart"
	wooAddItem  = wooCart + "/add-item"
	wooCheckout = "/wp-json/wc/store/v1/checkout"
	wooOrder    = "/wp-json/wc/store/v1/order/"
	// wooItemsCookie says only that the cart is not empty.
	wooItemsCookie = "woocommerce_items_in_cart"
	// wooTestMethod is the one payment method this tool ever names: only a
	// test shop that moves no money offers it.
	wooTestMethod = "simulated_test"
	// shopCompareSource is the source of our own comparison: this tool
	// compared, not the shop.
	shopCompareSource = "order_compare"
	shopSKUCondition  = "shop_sku"
)

// What `deal shop order` answers. shopNotOrdered and shopAskDetails are said
// only when no order request was sent.
const (
	shopPlaced     = "placed_and_paid"
	shopDifferent  = "different"
	shopNotPaid    = "not_paid_yet"
	shopRefused    = "refused_by_shop"
	shopUnknown    = "unknown"
	shopNotOrdered = "not_ordered"
	shopAskDetails = "details_need_a_yes"
)

// wooDoc is what is read of a Store API cart, checkout answer, order or error.
type wooDoc struct {
	Code   string    `json:"code"`
	ID     int64     `json:"id"`
	Items  []wooLine `json:"items"`
	Status any       `json:"status"` // an order's is a word, an error has none
	Totals struct {
		Price    string `json:"total_price"`
		Currency string `json:"currency_code"`
		Decimals *int   `json:"currency_minor_unit"`
	} `json:"totals"`
	// PaymentMethods are the ones the shop offers for this cart.
	PaymentMethods []string `json:"payment_methods"`
	OrderID        int64    `json:"order_id"`
	OrderKey       string   `json:"order_key"`
	OrderNumber    string   `json:"order_number"`
	Billing        struct {
		Email string `json:"email"`
	} `json:"billing_address"`
	Payment *struct {
		Status string `json:"payment_status"`
		// Page is where the shop sends the buyer after the order.
		Page string `json:"redirect_url"`
	} `json:"payment_result"`
}

type wooLine struct {
	ID        int64             `json:"id"`
	Name      string            `json:"name"`
	SKU       string            `json:"sku"`
	Quantity  float64           `json:"quantity"`
	Variation []json.RawMessage `json:"variation"`
	Prices    struct {
		Price string `json:"price"`
	} `json:"prices"`
}

// testPayment is whether the shop offers the one payment method this tool names.
func (d *wooDoc) testPayment() bool { return slices.Contains(d.PaymentMethods, wooTestMethod) }

func readWoo(a *shopAnswer) (*wooDoc, error) {
	d := &wooDoc{}
	if err := json.Unmarshal(a.body, d); err != nil {
		return nil, shopFailed("answer %d of the shop cannot be read as its Store API's", a.N)
	}
	return d, nil
}

// shopOrderTypes are the types an answer to a call on a checkout or an order is
// sealed under.
var shopOrderTypes = []string{shopTypeOrder, shopTypePageTool, shopTypeCheckout}

// wooOrderIDs are the numbers an order answer gives its own order: order_number
// and order_id at the checkout, and id when that order was asked for by it. A
// page's tool gives one on a completed checkout, and so does an answer over UCP.
func wooOrderIDs(e *dealEvidence) []string {
	asked := shopAbout.FindStringSubmatch(e.About)
	if asked == nil || !slices.Contains(shopOrderTypes, e.Wrapped.Type) { // not an answer deal shop kept to a call on an order
		return nil
	}
	if e.Wrapped.Type == shopTypePageTool {
		d := &ucpCheckout{}
		if json.Unmarshal(e.Wrapped.Object, d) != nil || d.step() != stepDone {
			return nil
		}
		return []string{d.Order.ID}
	}
	for _, transport := range []string{ucpMCP, ucpREST} {
		said, _ := (&ucpWay{Transport: transport}).readUCP(http.StatusOK, "", e.Wrapped.Object)
		if d, err := readUCPCheckout(said); err == nil && d.Order.ID != "" && strings.Contains(e.About, ", HTTP 2") {
			return []string{d.Order.ID}
		}
	}
	d, err := readWoo(&shopAnswer{body: e.Wrapped.Object})
	if err != nil {
		return nil
	}
	switch id := strconv.FormatInt(d.ID, 10); {
	case asked[1] == "GET" && asked[2] == wooOrder+id:
		return []string{id}
	case asked[1] == "POST" && asked[2] == wooCheckout && d.OrderID != 0:
		return []string{d.OrderNumber, strconv.FormatInt(d.OrderID, 10)}
	}
	return nil
}

// inUnit is whether the amounts are in the smallest unit of their currency.
func (d *wooDoc) inUnit() bool {
	scale, known := dealprofile.MinorUnits(d.Totals.Currency)
	return known && d.Totals.Decimals != nil && *d.Totals.Decimals == scale
}

// approvedOrder is what the person approved, read from the sealed check.
type approvedOrder struct {
	currency, item, sku string
	delivery            string // the shop's id of it, "" when there is no choice
	amount, quantity    int64
}

func approvedIn(cb *xdealv1.CheckBody, condition string) (approvedOrder, error) {
	var a approvedOrder
	if cb.AmountMinor != nil {
		a.amount = *cb.AmountMinor
	}
	if a.currency = cb.Currency; cb.Terms != nil {
		a.currency = cli.FirstNonEmpty(a.currency, cb.Terms.Currency)
		a.item, a.sku = cb.Terms.Item, cb.Terms.Conditions[condition]
		if cb.Terms.Quantity != nil {
			a.quantity = *cb.Terms.Quantity
		}
	}
	if cb.AmountMinor == nil || a.currency == "" || a.item == "" || a.sku == "" || a.quantity == 0 {
		return a, cli.InputError("this check does not say enough to compare an order with: it needs the amount, and in its terms the currency, item, quantity and conditions." + condition + " (" + shopNumberConditions[condition].words + " printed them. No order can rest on it")
	}
	return a, nil
}

// shopPart is one compared part: same, different or missing.
type shopPart struct {
	Part     string `json:"part"`
	Result   string `json:"result"`
	Approved string `json:"approved"`
	Shop     string `json:"shop"`
}

// partOf is one part: same is asked only of what the shop does say.
func partOf(name, approved, shop string, same bool) shopPart {
	p := shopPart{Part: name, Result: "different", Approved: approved, Shop: shop}
	if shop == "" {
		p.Result = "missing"
	} else if same {
		p.Result = "same"
	}
	return p
}

func shopPartsSame(parts []shopPart) bool {
	return !slices.ContainsFunc(parts, func(p shopPart) bool { return p.Result != "same" })
}

// skuPattern is the article numbers that can be compared, exactly as sent. The Store API sends
// them through WordPress's typography, which turns `--` or `12x8` into a sign
// outside this set, so two numbers it made alike are both refused.
var skuPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// plainSigns undoes what WordPress's typography (wptexturize) does to a name:
// the cart's name went through it and the order's did not. Both sides are
// folded, so it does not matter which one did.
var plainSigns = strings.NewReplacer(
	"\u2018", "'", "\u2019", "'", "\u2032", "'", "\u201c", `"`, "\u201d", `"`, "\u2033", `"`, "``", `"`, "''", `"`,
	"\u2026", "...", "\u2122", "(tm)", "\u00d7", "x",
	"\u2014", "-", "\u2013", "-", "---", "-", "--", "-", "\u00a0", " ")

func plainName(s string) string {
	return strings.Join(strings.Fields(plainSigns.Replace(html.UnescapeString(s))), " ")
}

// single is the only line of a cart or an order, when that line is a product
// without a choice of its own.
func (d *wooDoc) single() (wooLine, bool) {
	if len(d.Items) != 1 || len(d.Items[0].Variation) != 0 {
		return wooLine{}, false
	}
	return d.Items[0], true
}

// names is whether the line is of item, by its plain name.
func (l wooLine) names(item string) bool {
	return plainName(l.Name) == plainName(item) && !strings.ContainsAny(html.UnescapeString(l.Name), "<>")
}

// sameNumber is whether the shop's article number is the approved one.
func sameNumber(shop, approved string) bool {
	return shop == approved && skuPattern.MatchString(shop)
}

// compareShop compares a cart or an order with the approval, in five parts.
func compareShop(d *wooDoc, want approvedOrder) []shopPart {
	line, single := d.single()
	name, sku := html.UnescapeString(line.Name), line.SKU
	quantity := ""
	if line.Quantity != 0 {
		quantity = strconv.FormatFloat(line.Quantity, 'f', -1, 64)
	}
	total := d.Totals.Price
	parts := []shopPart{
		partOf("currency", want.currency, d.Totals.Currency, d.Totals.Currency == want.currency),
		partOf("total", strconv.FormatInt(want.amount, 10), total, d.inUnit() && total == strconv.FormatInt(want.amount, 10)),
		partOf("item", want.item, name, line.names(want.item)),
		partOf("article_number", want.sku, sku, sameNumber(sku, want.sku)),
		partOf("quantity", strconv.FormatInt(want.quantity, 10), quantity, quantity == strconv.FormatInt(want.quantity, 10)),
	}
	if len(d.Items) > 0 && !single {
		for i := range parts[2:] {
			parts[2+i].Result, parts[2+i].Shop = "different", fmt.Sprintf("%d lines, or a product with a choice of its own", len(d.Items))
		}
	}
	return parts
}

// shopOrderState is order-CHECK.json, written before the order request goes
// out: from then on this check sends no other. N is the number its answer gets.
type shopOrderState struct {
	N int `json:"n"`
	// Gave is the disclosure of what the request gives the shop.
	Gave string `json:"gave,omitempty"`
	// Page is there when the submits went through a page's tools.
	Page *pageSubmits `json:"page,omitempty"`
}

func readShopOrder(path string) (st shopOrderState, err error) {
	raw, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(raw, &st)
	}
	if err == nil && st.N < 1 {
		err = shopFailed("no answer number")
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		err = shopFailed("the state of the order in %s cannot be read, so whether an order went out is not known", filepath.Base(path))
	}
	return st, err
}

// shopOrderInput is order.json: who the order is for, and nothing about how it
// is paid.
type shopOrderInput struct {
	Billing  shopPostal `json:"billing_address"`
	Shipping shopPostal `json:"shipping_address"`
}

type shopPostal map[string]string

// shopAddressNames are the Store API's own address members. An email goes with
// the billing address only.
var shopAddressNames = []string{"first_name", "last_name", "company", "address_1", "address_2", "city", "state", "postcode", "country", "phone", "email"}

func readShopOrderInput(path string) (*shopOrderInput, error) {
	if path == "" {
		return nil, cli.InputError("--input is required: a file with billing_address and shipping_address, as the shop's Store API names them")
	}
	raw, err := cli.ReadInput(path)
	if err != nil {
		return nil, err
	}
	in := &shopOrderInput{}
	if err := cli.DecodeJSONAs("--input", raw, in); err != nil {
		return nil, cli.Hint(cli.ErrInput, err.Error()+". It holds billing_address and shipping_address only: this tool never takes a payment method or payment data")
	}
	if in.Billing["email"] == "" || len(in.Shipping) == 0 || in.Shipping["email"] != "" {
		return nil, cli.InputError("--input needs billing_address, with the email the order is under, and shipping_address, which has none")
	}
	for _, a := range []shopPostal{in.Billing, in.Shipping} {
		for name, v := range a {
			if !slices.Contains(shopAddressNames, name) || xdealv1.CardLike(v) {
				return nil, cli.InputError("--input holds more than an address (" + name + "): this tool never takes a payment method or payment data")
			}
		}
	}
	return in, nil
}

// shopBuy is one `deal shop order` run: the folder, its deal and the check.
type shopBuy struct {
	s      *dealSession
	h      *shopHold
	events []sealedEvent
	check  string
	step   int64 // the check's
	want   approvedOrder
	in     *shopOrderInput
}

// mayOrder is whether this check may have an order: everything here is read on
// this device, and no request is made.
func (b *shopBuy) mayOrder(ctx context.Context) error {
	if !b.h.test() {
		return noOrder(b.h.Origin + " is not a test shop, and this tool orders at a test shop on this machine only")
	}
	if err := b.h.mayHavePaid(b.check, noOrder); err != nil {
		return err
	}
	if test, err := b.testPayment(ctx, noOrder); err != nil {
		return err
	} else if !test {
		return noOrder(notATest)
	}
	return b.sent(ctx, shopSKUCondition, noOrder)
}

func noCompare(why string) error  { return cli.InputError("nothing was compared: " + why) }
func noOrder(why string) error    { return cli.InputError("no order was sent: " + why) }
func noCheckout(why string) error { return cli.InputError("nothing was sent: " + why) }
func noLink(why string) error     { return cli.InputError("no payment link was given: " + why) }

// mayLink is whether this check may have the shop's payment link, and the
// checkout it approves. It makes no request either. At a real shop a deal that
// says its payment is a test has none: that link takes real money.
func (b *shopBuy) mayLink(ctx context.Context) (pair ucpOpened, err error) {
	if _, err := os.Stat(filepath.Join(b.h.dir, "order-"+b.check+".json")); !errors.Is(err, os.ErrNotExist) {
		return pair, noLink("deal shop order was run for this check, so an order may exist")
	}
	test, err := b.testPayment(ctx, noLink)
	switch {
	case err != nil:
		return pair, err
	case b.h.test() && !test:
		return pair, noLink(notATest)
	}
	if err := b.sent(ctx, ucpItemCondition, noLink); err != nil {
		return pair, err
	}
	simulated, err := onSimulated(b.events, b.check)
	if err != nil {
		return pair, err
	}
	if !b.h.test() && (test || simulated) {
		return pair, noLink("the person was told this payment is a test, and " + b.h.Origin + " takes real money")
	}
	if ok, err := readShopState(b.h.pairFile(b.check), &pair); err != nil {
		return pair, err
	} else if !ok || pair.ID == "" {
		return pair, noLink("this check was not compared with the shop's checkout yet (deal shop checkout --hold " + b.h.id + " --check " + b.check + ")")
	}
	b.want.delivery = pair.Delivery
	if now, err := b.h.newest(); err != nil {
		return pair, err
	} else if now.Step > pair.Step { // one that is missing says nothing
		return pair, noLink("another checkout was opened after the one this check approves, so that approval is void. Run deal settle --status failed, and then deal check for the newest checkout")
	}
	return pair, nil
}

const notATest = "the deal's offer does not say its payment is a test (terms.conditions.test_payment: yes)"

// testPayment is whether the deal's offer says its payment is a test.
func (b *shopBuy) testPayment(ctx context.Context, no func(string) error) (bool, error) {
	d, err := b.s.v1DealOf(ctx, b.h.Deal)
	if err != nil {
		return false, err
	}
	if d == nil {
		return false, no("deal " + b.h.Deal + " is not here")
	}
	offer, err := b.s.offerByDigest(ctx, d.OfferDigest)
	if err != nil {
		return false, err
	}
	if offer == nil {
		return false, no("the deal's offer is not held here")
	}
	prop, ok := proposeOf(offer.Record)
	if !ok {
		return false, no("the deal's offer cannot be read")
	}
	return dealapi.IsTestPayment(prop), nil
}

// sent is whether the payment on this check stands as sent to this shop, with
// the go given and nothing after it, whichever way it is bought.
func (b *shopBuy) sent(ctx context.Context, condition string, no func(string) error) error {
	if err := b.h.readOnly(no); err != nil {
		return err
	}
	cb, want, err := b.s.shopApproved(ctx, b.h.Deal, b.check, condition)
	if err != nil {
		return err
	}
	b.want = want
	if cb.PaymentRef != "" {
		return no("the check names an order that exists already (" + cb.PaymentRef + "), and an approval for it cannot make a new one")
	}
	send, origin, err := b.payment(ctx, no)
	if err != nil {
		return err
	}
	switch {
	case send.Leg != "":
		return no("this check's payment is closed already: a new order needs a new check")
	case send.Reverses != "":
		return no("this check's payment is a refund")
	case send.RefType != merchantOrderType || send.Ref != "" || origin != b.h.Origin:
		return no("the payment was not sent as " + merchantOrderType + " with --payment-ref-origin " + b.h.Origin + " and no order number")
	case send.AmountMinor != b.want.amount || send.Currency != b.want.currency:
		return no("the payment sent is not the amount of the check")
	}
	if !b.h.goGiven(b.check) {
		return no("deal settle --sent did not give the go for it (it only finished an earlier record, or could not mark this folder). The payment counts as in flight: tell the person, and ask how to go on")
	}
	return nil
}

// payment is the send on the check, and the shop it names. The check has to be
// one for this folder's shop.
func (b *shopBuy) payment(ctx context.Context, no func(string) error) (send *dealapi.Send, origin string, err error) {
	i := slices.IndexFunc(b.events, func(se sealedEvent) bool { return se.Digest == b.check && se.Event.Snapshot != nil })
	if i < 0 || b.events[i].Event.Snapshot.Who == nil || !sameShopHost(b.events[i].Event.Snapshot.Who.Domain, b.h.Origin) {
		return nil, "", no("the check's who.domain is not this folder's shop, " + shopHost(b.h.Origin))
	}
	b.step = b.events[i].Event.N
	st, err := b.s.dealStore(ctx)
	if err != nil {
		return nil, "", err
	}
	if send, err = st.SendOf(ctx, b.h.Deal, b.check); err != nil {
		return nil, "", err
	}
	if send == nil {
		return nil, "", no("the payment is not recorded as sent yet (deal settle --sent records it)")
	}
	var ref struct {
		Origin string `json:"origin"`
	}
	_ = json.Unmarshal(send.RefJSON, &ref)
	return send, ref.Origin, nil
}

// shopNext is what `deal settle --sent` names as the next step of a test
// payment at a test shop whose folder is tied to the deal: the order itself,
// or, when deal shop order would refuse it or a folder cannot be read, nothing.
// "" without such a folder.
func (s *dealSession) shopNext(ctx context.Context, dealID, check string, events []sealedEvent) string {
	if next := s.linkNext(ctx, dealID, check, events); next != "" {
		return next
	}
	h, err := s.shopHoldOfDeal(dealID)
	if err != nil {
		return "a folder of deal shop on this device cannot be read, so it is not known whether this payment is for an order of its shop" + shopHoldOn
	}
	if h == nil || !h.test() {
		return ""
	}
	if err := (&shopBuy{s: s, h: h, events: events, check: check}).mayOrder(ctx); err != nil {
		return err.Error() + shopHoldOn
	}
	if p, err := h.page(); err != nil {
		return err.Error() + shopHoldOn
	} else if p != nil {
		return "a test payment: call no payment tool, and place the order now. Run deal shop submit --hold " + h.id + " --check " + check + ", and do what its next says"
	}
	return "a test payment: call no payment tool, and place the order now. Run deal shop order --hold " + h.id + " --check " + check + " --input order.json (billing_address and shipping_address), and do what its next says"
}

// shopHoldOn is what the agent does when the next step would be refused.
const shopHoldOn = ". Order nothing, do not record this payment as settled, and tell the person"

// linkNext is the next step after deal settle --sent when the payment is for a
// checkout of the shop's own interface: its payment link. "" for any other.
func (s *dealSession) linkNext(ctx context.Context, dealID, check string, events []sealedEvent) string {
	h, err := s.shopHoldOfDeal(dealID)
	if err != nil || h == nil {
		return ""
	}
	if _, _, err := s.shopApproved(ctx, dealID, check, ucpItemCondition); err != nil {
		return ""
	}
	if _, err := (&shopBuy{s: s, h: h, events: events, check: check}).mayLink(ctx); err != nil {
		return ucpSay(err).Error() + shopHoldOn
	}
	return "call no payment tool: the person pays on the shop's own page. Run deal shop link --hold " + h.id + " --check " + check + ", and do what its next says"
}

// shopInFlight is the refusal of a second --sent on a payment that waits for
// its order at a test shop: no rail will answer it, so the refusal names the
// order. Any other refusal is returned as it is.
func (s *dealSession) shopInFlight(ctx context.Context, dealID, check string, events []sealedEvent, refused error) error {
	var in *dealapi.InputError
	if !errors.As(refused, &in) || in.Code != dealapi.CodeSendInFlight {
		return refused
	}
	st, err := s.dealStore(ctx)
	if err != nil {
		return refused
	}
	send, err := st.SendOf(ctx, dealID, check)
	if err != nil || send == nil || send.Ref != "" || send.Reverses != "" || !s.testPaymentDeal(ctx, dealID) {
		return refused
	}
	if next := s.shopNext(ctx, dealID, check, events); next != "" {
		return &codedRefusal{error: cli.InputError("the payment on this check is recorded as sent already, and nothing was sent again. Next: " + next), code: printedCodes[in.Code]}
	}
	return refused
}

// testPaymentDeal is whether the deal's offer says its payment is a test.
func (s *dealSession) testPaymentDeal(ctx context.Context, dealID string) bool {
	d, err := s.v1DealOf(ctx, dealID)
	if err != nil || d == nil {
		return false
	}
	offer, err := s.offerByDigest(ctx, d.OfferDigest)
	if err != nil || offer == nil {
		return false
	}
	prop, ok := proposeOf(offer.Record)
	return ok && dealapi.IsTestPayment(prop)
}

// run places the order once and says what became of it. A check leads to one
// order request at most, whatever stops in between: the state file is written
// before the request, and its presence alone ends the right to send one.
func (b *shopBuy) run(ctx context.Context) (*shopOutcome, error) {
	statePath := filepath.Join(b.h.dir, "order-"+b.check+".json")
	state, err := readShopOrder(statePath)
	if errors.Is(err, os.ErrNotExist) {
		cart, err := b.ask(ctx, shopTypeCart, wooCart, nil, 0)
		if err != nil {
			return nil, err
		}
		doc, err := readWoo(cart)
		if err != nil {
			return nil, err
		}
		if cart.Status != 200 {
			return nil, shopFailed("the shop did not give its cart (HTTP %d): no order was sent", cart.Status)
		}
		parts := compareShop(doc, b.want)
		if !shopPartsSame(parts) {
			return b.result(shopNotOrdered, "", parts), nil
		}
		// Asked again here: the address goes out with the order.
		if !doc.testPayment() {
			return b.result(shopNotOrdered, "", append(parts, shopPart{Part: "payment_method", Result: "missing", Approved: wooTestMethod})), nil
		}
		gave, held, err := b.disclose(ctx)
		if err != nil || held != nil {
			return held, err
		}
		state.Gave = gave
		if state.N, err = b.h.nextNumber(); err != nil {
			return nil, err
		}
		raw, err := json.Marshal(state)
		if err != nil {
			return nil, err
		}
		if err := writeShopFile(ctx, statePath, raw); err != nil {
			return nil, err
		}
		shopSeamsOf(ctx).stop("order state written")
		body := map[string]any{"billing_address": b.in.Billing, "shipping_address": b.in.Shipping,
			"payment_method": wooTestMethod, "expected_total": strconv.FormatInt(b.want.amount, 10)}
		// A lost or refused answer is `unknown` below, as on any later run.
		if r, err := b.ask(ctx, shopTypeOrder, wooCheckout, body, state.N); r != nil && err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	placed, err := b.h.readAnswer(state.N)
	if err != nil || placed.Method != "POST" || placed.Address != b.h.Origin+wooCheckout {
		return b.result(shopUnknown, "", nil), nil
	}
	return b.follow(ctx, placed)
}

// storeOrder is what the kept answer to the order request says of the order.
func (h *shopHold) storeOrder(n int) orderKnown {
	placed, err := h.readAnswer(n)
	if err != nil || placed.Method != "POST" || placed.Address != h.Origin+wooCheckout {
		return orderUnknown
	}
	doc, err := readWoo(placed)
	switch {
	case err != nil:
		return orderUnknown
	case doc.refused(placed.Status):
		return orderNone
	case placed.Status/100 == 2 && doc.OrderID != 0: // also one that cannot be read back
		return orderExists
	}
	return orderUnknown
}

// refused is one of the only refusals that come before the shop could have made
// an order.
func (d *wooDoc) refused(status int) bool {
	return status == 409 && d.Code == "woocommerce_rest_checkout_total_mismatch" ||
		status == 400 && (d.Code == "rest_missing_callback_param" || d.Code == "rest_invalid_param")
}

// follow reads the order back and compares it: what became of the payment, and
// whether the order is the one approved.
func (b *shopBuy) follow(ctx context.Context, placed *shopAnswer) (*shopOutcome, error) {
	doc, err := readWoo(placed)
	if err != nil {
		return b.result(shopUnknown, "", nil), nil
	}
	if doc.refused(placed.Status) {
		return b.result(shopRefused, "", nil), nil
	}
	if placed.Status/100 != 2 || doc.OrderID == 0 || doc.OrderKey == "" {
		return b.result(shopUnknown, "", nil), nil
	}
	number := b.numberOf(doc)
	if !strings.EqualFold(doc.Billing.Email, b.in.Billing["email"]) {
		return nil, cli.InputError("--input names another email than the one the order was placed under: give the same file again")
	}
	back, order, err := b.readBack(ctx, doc)
	if err != nil {
		return nil, err
	}
	if order == nil {
		return b.result(shopUnknown, number, nil), nil
	}
	parts := compareShop(order, b.want)
	if err := b.sealComparison(ctx, back.N, parts); err != nil {
		return nil, err
	}
	switch {
	case !shopPartsSame(parts):
		return b.result(shopDifferent, number, parts), nil
	case doc.Payment != nil && doc.Payment.Status == "success" && (order.Status == "processing" || order.Status == "completed"):
		return b.result(shopPlaced, number, parts), nil
	}
	return b.result(shopNotPaid, number, parts), nil
}

// readBack reads the order of a kept placement answer. order is nil when the
// shop did not show that very one.
func (b *shopBuy) readBack(ctx context.Context, placed *wooDoc) (back *shopAnswer, order *wooDoc, err error) {
	q := url.Values{"key": {placed.OrderKey}, "billing_email": {placed.Billing.Email}}
	back, err = b.ask(ctx, shopTypeOrder, wooOrder+strconv.FormatInt(placed.OrderID, 10)+"?"+q.Encode(), nil, 0)
	if back == nil {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	if order, err = readWoo(back); err != nil || back.Status != 200 || order.ID != placed.OrderID {
		return back, nil, nil
	}
	return back, order, nil
}

// numberOf is the order's number as the placement answer gives it, printable.
func (b *shopBuy) numberOf(placed *wooDoc) string {
	return cli.FirstNonEmpty(b.printable(placed.OrderNumber, placed.OrderKey), b.printable(strconv.FormatInt(placed.OrderID, 10), placed.OrderKey))
}

// printable is an order's number, or "" when it repeats the order's key, the
// nonce or a cookie. wooItemsCookie is a flag ("1"), not a secret.
func (b *shopBuy) printable(number, key string) string {
	secrets := []string{key, b.h.Nonce}
	for name, value := range b.h.Cookies {
		if name != wooItemsCookie {
			secrets = append(secrets, value)
		}
	}
	for _, secret := range secrets {
		if secret != "" && strings.Contains(number, secret) {
			return ""
		}
	}
	return number
}

// ask is the folder's ask, with the answer sealed in the deal.
func (b *shopBuy) ask(ctx context.Context, kind, path string, body any, n int) (*shopAnswer, error) {
	r, err := b.h.ask(ctx, kind, b.h.Origin+path, body, n)
	if err != nil {
		return nil, err
	}
	b.events, _, err = b.s.sealShopAnswers(ctx, b.h, b.events)
	return r, err
}

// sealComparison seals what this tool compared, once for the same finding. It
// says how each part came out and no value or order number: they stand in the check and in
// the shop's answer, and digits here would be read as private ones by the share
// gate, which would then refuse the deal's every copy.
func (b *shopBuy) sealComparison(ctx context.Context, answer int, parts []shopPart) error {
	about := fmt.Sprintf("the order as the shop sent it to this tool, compared with the check of step %d", b.step)
	detail := foundWords(parts)
	if slices.ContainsFunc(b.events, func(se sealedEvent) bool {
		e := se.Event.Evidence
		return e != nil && e.Source == shopCompareSource && e.About == about && strings.HasSuffix(e.Detail, ": "+detail)
	}) {
		return nil
	}
	se, err := b.s.seal(ctx, b.h.Deal, b.events, dealEvent{Kind: "evidence", Evidence: &dealEvidence{About: about, Source: shopCompareSource,
		Detail: fmt.Sprintf("answer %d: %s", answer, detail)}})
	b.events = append(b.events, se)
	return err
}

// orderNumberPattern is an order number that can stand in a command.
var orderNumberPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._#-]{0,63}$`)

// shopOutcome is what deal shop order and deal shop link print. Only deal shop
// link prints a link.
type shopOutcome struct {
	Result      string     `json:"result"`
	DealID      string     `json:"deal_id"`
	Hold        string     `json:"hold"`
	TestShop    bool       `json:"test_shop"`
	Check       string     `json:"check"`
	Scope       string     `json:"scope"`
	Next        string     `json:"next"`
	OrderNumber string     `json:"order_number,omitempty"`
	Link        string     `json:"payment_link,omitempty"`
	Host        string     `json:"payment_link_host,omitempty"`
	Compared    []shopPart `json:"compared,omitempty"`
}

func (b *shopBuy) result(result, number string, parts []shopPart) *shopOutcome {
	settle := "deal settle --deal " + b.h.Deal + " --check " + b.check + " --status "
	word, once := "", ""
	if b.h.orderOf(b.check) == orderUnknown { // as in a folder that had a browser
		word, once = "--no-order \"THEIR WORDS\" ", " once they have looked at the shop and say it has no order"
	}
	failed := settle + "failed " + word + "--rail simulated --out FILE" + once + ", then run deal check for a new approval"
	ref := "--payment-ref " + number
	if xdealv1.CardLike(number) {
		ref = "--no-payment-ref"
	} else if !orderNumberPattern.MatchString(number) {
		ref = "--payment-ref THE_ORDER_NUMBER"
	}
	next := map[string]string{
		shopPlaced:     "run " + settle + "settled --rail simulated " + ref + " --out FILE",
		shopDifferent:  "the shop has an order, and what it sent to this tool is not what was approved. Tell the person which part. The payment stays open; do not order again",
		shopNotPaid:    "the shop has the order and does not show it as paid. Tell the person. The payment stays open; run this command again later to read the order again",
		shopRefused:    "the shop refused the request before making an order. Run " + failed,
		shopUnknown:    "it is not known whether the shop has an order. Tell the person. The payment stays open; never order again for it. This command can be run again: it sends no second order",
		shopNotOrdered: "the cart is not what was approved, and no order was sent. Tell the person which part. Run " + failed,
	}[result]
	if result == shopUnknown {
		if b.h.orderOf(b.check) == orderExists {
			next = "the shop's answer names an order, and this tool could not check it. Tell the person to look at it at the shop. The payment stays open; never order again for it. This command can be run again: it sends no second order"
		} else {
			next += ". " + noOrderNext
		}
	}
	return &shopOutcome{Result: result, DealID: b.h.Deal, Hold: b.h.id, TestShop: true, Check: b.check, Scope: shopScope, Next: next, OrderNumber: number, Compared: parts}
}
