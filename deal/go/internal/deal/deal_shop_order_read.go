// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// deal shop order without --input (actionstate#4441): the order of a check read
// again after the payment, whichever way it was placed, and its status page.
// Nothing here can place an order, change one, or give a link.

// orderPagePaths are the forms of an order's status page that are read. A GET
// can change something too, such as cancel an order, so the whole path has to
// be one of them. More are added when a shop needs one.
var orderPagePaths = []*regexp.Regexp{
	regexp.MustCompile(`^(?:/[0-9]+)?/orders/([A-Za-z0-9_-]+)(?:/authenticate)?$`),
	regexp.MustCompile(`^/checkout/order-received/([0-9]+)/$`),
}

// orderPage is a status page's address, which opens the order for whoever holds
// it: it is printed nowhere. secrets are the parts of it no output may repeat.
type orderPage struct {
	address string
	secrets []string
}

// errOrderPage says no more than that: the address is private.
var errOrderPage = cli.InputError("the address of the order's status page is not one this tool reads: ask the person to open the page")

// orderPageOf is the status page's address as the shop gave it, or an error
// that repeats nothing of it. It is on the shop itself or, at a real shop, on
// the host of its interface.
func orderPageOf(origin string, way *ucpWay, raw string) (*orderPage, error) {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Fragment != "" || u.Opaque != "" || strings.Contains(u.EscapedPath(), "%") {
		return nil, errOrderPage
	}
	hosts := []string{origin}
	if way != nil && !isTestShop(origin) {
		if at, err := ucpAddress(origin, way.Endpoint); err == nil {
			hosts = append(hosts, at.Scheme+"://"+at.Host)
		}
	}
	if at, err := shopOrigin(u.Scheme + "://" + u.Host); err != nil || !slices.Contains(hosts, at) {
		return nil, errOrderPage
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return nil, errOrderPage
	}
	p := &orderPage{address: u.String(), secrets: []string{u.String()}}
	for name, values := range q {
		if name != "key" || len(values) != 1 || values[0] == "" {
			return nil, errOrderPage
		}
		p.secrets = append(p.secrets, values[0])
	}
	for i, form := range orderPagePaths {
		if m := form.FindStringSubmatch(u.Path); m != nil {
			if i == 0 { // the order's own number in the other form is no secret
				p.secrets = append(p.secrets, m[1])
			}
			return p, nil
		}
	}
	return nil, errOrderPage
}

// What the parts of an order say together, once it exists. A part the shop does
// not give is not a difference then: a completed checkout may have its order
// only. Before the payment every part has to be the same (shopPartsSame).
const (
	partsSame      = "same"
	partsDifferent = "different"
	partsNone      = "not_compared"
)

func orderParts(parts []shopPart) string {
	said := partsNone
	for _, p := range parts {
		switch p.Result {
		case "different":
			return partsDifferent
		case "same":
			said = partsSame
		}
	}
	return said
}

// holdsPayment is whether an answer to this read may not be written anywhere:
// one with content in a payment member at any depth, or with a card number. It
// does not ask first whether the answer can be read as what was asked for.
func holdsPayment(body []byte) bool {
	text := string(body)
	return paymentWithin(body) || holdsCardData(text) || holdsCardData(stripHTML(text))
}

// paymentWithin looks through a JSON value and through a text that is itself
// JSON, as a tool's result repeats its answer.
func paymentWithin(v json.RawMessage) bool {
	var members map[string]json.RawMessage
	var items []json.RawMessage
	var text string
	switch {
	case json.Unmarshal(v, &members) == nil:
		for name, m := range members {
			if strings.EqualFold(name, "payment") && jsonSays(m, func(text string) bool { return text != "" }) || paymentWithin(m) {
				return true
			}
		}
	case json.Unmarshal(v, &items) == nil:
		return slices.ContainsFunc(items, paymentWithin)
	case json.Unmarshal(v, &text) == nil && strings.ContainsAny(text, "{["):
		return paymentWithin(json.RawMessage(text))
	}
	return false
}

// What reading an order again answers. None of them says that money moved:
// "placed" is not "paid".
const (
	readShown     = "order_shown"
	readDifferent = "different"
	readPending   = "pending"
	readNotShown  = "not_shown"
	readNoOrder   = "no_order_found"
)

// orderReading is one reading of a check's order: what came back, and what the
// deal alone says of its payment.
type orderReading struct {
	result  string
	parts   []shopPart
	number  string // printable, or ""
	settled string // the day the payment was recorded as settled, "" while it is open
	// testPaid is the one case where the shop's answer stands for the person's:
	// an order this tool placed at a test shop, whose simulated payment succeeded.
	testPaid bool
	// unsure is whether an order may exist all the same where none was found.
	unsure bool
	// checkout is whether the answer is about the checkout: it stays as it was
	// when the order is cancelled or refunded.
	checkout bool
}

// next is the step after a reading. settle is `deal settle` with the deal and
// the check named. A payment recorded as settled stays so, whatever is read.
func (r orderReading) next(settle string) string {
	if r.result == readNoOrder {
		if r.unsure {
			return "no order found for this check. This tool sent nothing that could place one. It may exist all the same: ask the person what the shop's page showed, and do not buy again for it"
		}
		return "no order found for this check. This tool sent nothing that could place one. Ask the person whether an order was placed on the shop's own pages. If so, do not buy again for it. If not, a new purchase needs a new approval from the person"
	}
	if r.settled != "" {
		return r.nextSettled()
	}
	ref := "--no-payment-ref"
	if r.number != "" && !xdealv1.CardLike(r.number) {
		if ref = "--payment-ref THE_ORDER_NUMBER"; orderNumberPattern.MatchString(r.number) {
			ref = "--payment-ref " + r.number
		}
	}
	settled := settle + " --status settled " + ref
	switch {
	case r.result == readShown && r.testPaid:
		return "run " + settled + " --rail simulated --out FILE"
	case r.result == readShown:
		said := ""
		if orderParts(r.parts) == partsNone {
			said = "the shop shows an order; its total could not be compared. "
		}
		return said + "This shows that the order was placed, not that it was paid. Ask the person whether the shop's page took the payment, for which amount and in which currency. If they name the approved amount and currency, run " + settled + " --out FILE. With any other answer, \"I don't know\" too, the payment stays open"
	case r.result == readDifferent:
		return "the shop's order is not what was approved. Tell the person both values of each different part. The payment stays open; do not buy again for it"
	case r.result == readPending:
		return r.inWork() + ". Tell the person. The payment stays open; run this command again later"
	}
	return "the shop did not show the order to this tool, which does not say that there is none. Ask the person what the shop's page showed, and wait for the shop's email (deal note --kind evidence --email). The payment stays open; do not buy again for it"
}

// inWork is what readPending means: an open checkout, or an order placed at a
// test shop's Store API.
func (r orderReading) inWork() string {
	if r.checkout {
		return "the shop has not finished taking the order"
	}
	return "the shop has the order and does not yet show it as paid"
}

func (r orderReading) nextSettled() string {
	recorded := "The payment stays recorded as settled on " + r.settled
	switch r.result {
	case readShown:
		said := "the shop still shows the order as approved. "
		if r.checkout {
			said = "the shop's answer about the checkout is still as approved. "
		}
		if orderParts(r.parts) == partsNone {
			said = "the shop shows an order; its total could not be compared. "
		}
		if r.checkout {
			said += "The answer does not say whether the order was cancelled or refunded since. Ask the person to look at the shop's page or its email for that. "
		}
		return said + recorded
	case readDifferent:
		return "recorded as settled on " + r.settled + "; the shop now shows something else. Tell the person both values of each different part. The record of the payment stays as it is"
	case readPending:
		if r.checkout {
			return r.inWork() + ". " + recorded
		}
		return r.inWork() + ". Tell the person: the record says settled on " + r.settled + ", the shop does not show the payment yet. " + recorded
	}
	return "the shop did not show the order to this tool this time. " + recorded + "; what it showed before is in the deal"
}

// orderSeen is seen-CHECK.json: what a reading of this check's order found,
// kept also when the answer itself was not. Page is private.
type orderSeen struct {
	Order bool   `json:"order,omitempty"`
	Page  string `json:"page,omitempty"`
}

func (h *shopHold) seenFile(check string) string {
	return filepath.Join(h.dir, "seen-"+check+".json")
}

func (h *shopHold) orderSeen(check string) (seen orderSeen, err error) {
	_, err = readShopState(h.seenFile(check), &seen)
	return seen, err
}

// signedHead is an answer's status line and, when it carries a signature, the
// fields UCP signs and signs with. No other field is kept, a cookie least of
// all. nil is a head over the limit of carrier headers.
func signedHead(resp *http.Response) []byte {
	head := []byte(resp.Proto + " " + resp.Status)
	if resp.Header["Signature"] != nil || resp.Header["Signature-Input"] != nil { // an empty one is one
		for _, name := range []string{"Content-Type", "Content-Digest", "Signature-Input", "Signature"} {
			for _, v := range resp.Header.Values(name) {
				head = fmt.Appendf(head, "\r\n%s: %s", name, v)
			}
		}
	}
	if len(head) > maxCarrierHeaders {
		return nil
	}
	return head
}

// drop notes that an answer came and was not kept, with no value of it.
func (h *shopHold) drop(ctx context.Context, a *shopAnswer) error {
	raw, err := json.Marshal(droppedAnswer{N: a.N, Origin: h.Origin, ReceivedAt: a.ReceivedAt, Asked: fmt.Sprintf("%s %s, HTTP %d", a.Method, a.Address, a.Status)})
	if err != nil {
		return err
	}
	return writeShopFile(ctx, filepath.Join(h.dir, strconv.Itoa(a.N)+shopDroppedExt), raw)
}

// orderReadOut is what `deal shop order` without --input prints.
type orderReadOut struct {
	Result      string        `json:"result"`
	DealID      string        `json:"deal_id"`
	Hold        string        `json:"hold"`
	TestShop    bool          `json:"test_shop"`
	Check       string        `json:"check"`
	Payment     string        `json:"payment"`
	Scope       string        `json:"scope"`
	Next        string        `json:"next"`
	OrderNumber string        `json:"order_number,omitempty"`
	Compared    []shopPart    `json:"compared,omitempty"`
	Note        string        `json:"note,omitempty"`
	Page        *orderPageOut `json:"order_page,omitempty"`
}

// orderPageOut is the status page's own read. The tool does not say what the
// page says.
type orderPageOut struct {
	Result string `json:"result"`
	Answer int    `json:"answer,omitempty"`
	Status int    `json:"status,omitempty"`
	File   string `json:"file,omitempty"`
	Note   string `json:"note"`
}

// orderPageHops is how many times the status page's read goes where the shop
// sends the reader on.
const orderPageHops = 3

// orderRead is one run of it.
type orderRead struct {
	b    *shopBuy
	u    *ucpTalk
	id   string // the paired checkout's, "" for an order at a test shop's Store API
	seen orderSeen
	last int  // the number of the answer read last
	lost bool // that answer was not kept
	hide []string
}

// orderNotShown is the class of a reading that does not show the order as
// approved. It ends the command as ErrPaused does, without that one's words.
type orderNotShown struct{}

func (orderNotShown) Error() string { return "the shop doesn't show this order as approved" }

func (orderNotShown) Unwrap() error { return cli.ErrPaused }

func noRead(why string) error { return cli.InputError("no order was read: " + why) }

// readShopOrderAgain is `deal shop order` without --input. It has no way to
// place an order, to complete a checkout or to give a link.
func readShopOrderAgain(ctx context.Context, c *cobra.Command, h *shopHold, ds *dealSession, events []sealedEvent) error {
	b := &shopBuy{s: ds, h: h, events: events}
	check, _ := c.Flags().GetString("check")
	var err error
	if b.check, err = ds.shopCheck(ctx, h.Deal, check); err != nil {
		return err
	}
	settled, err := b.paidOn(ctx)
	if err != nil {
		return err
	}
	// What an earlier run received and did not seal comes first.
	if b.events, _, err = ds.sealShopAnswers(ctx, h, b.events); err != nil {
		return err
	}
	r := &orderRead{b: b, u: &ucpTalk{s: ds, h: h, events: b.events}, hide: []string{h.Nonce}}
	for name, value := range h.Cookies {
		if name != wooItemsCookie {
			r.hide = append(r.hide, value)
		}
	}
	if r.seen, err = h.orderSeen(b.check); err != nil {
		return ucpSay(err)
	}
	h.look = func(a *shopAnswer) (bool, error) { return r.look(ctx, a) }
	defer func() { h.look = nil }()
	got, err := r.order(ctx)
	if err != nil {
		return err
	}
	got.settled = settled
	out := &orderReadOut{DealID: h.Deal, Hold: h.id, TestShop: h.test(), Check: b.check, Payment: "open", Scope: shopScope, Compared: got.parts}
	if settled != "" {
		out.Payment = "settled"
	}
	if r.lost {
		out.Note = "the shop's answer holds payment data, so it was compared and not kept"
		for i := range out.Compared {
			if holdsCardData(out.Compared[i].Shop) {
				out.Compared[i].Shop = ""
			}
		}
	}
	if r.seen.Page != "" || got.result == readShown || got.result == readDifferent {
		if out.Page, err = r.statusPage(ctx); err != nil {
			return err
		}
	}
	// A number that repeats a private value is not one to print or record.
	if slices.ContainsFunc(r.hide, func(v string) bool { return len(v) >= ucpHideFrom && strings.Contains(got.number, v) }) {
		got.number = ""
	}
	out.Result, out.OrderNumber = got.result, got.number
	out.Next = got.next("deal settle --deal " + h.Deal + " --check " + b.check)
	r.u.events, r.u.hide = b.events, r.hide
	err = r.u.print(c, out, got.result == readShown)
	if errors.Is(err, cli.ErrPaused) { // no approval is missing here
		return cli.Hint(orderNotShown{}, "do what next says")
	}
	return err
}

// paidOn is whether an order may be read for this check: its own payment was
// sent to this shop and has not failed. settled is the day it was recorded as
// settled, "" while it is open.
func (b *shopBuy) paidOn(ctx context.Context) (settled string, err error) {
	send, origin, err := b.payment(ctx, noRead)
	if err != nil {
		return "", err
	}
	switch {
	case send.Reverses != "":
		return "", noRead("this check's payment is a refund")
	case send.RefType != merchantOrderType || origin != b.h.Origin:
		return "", noRead("the payment on this check was not sent to this folder's shop, " + b.h.Origin)
	case send.Leg == "":
		return "", nil
	}
	if !slices.ContainsFunc(b.events, func(se sealedEvent) bool {
		return se.Event.N == send.N && se.Event.Act != nil && !failedAct(se.Event)
	}) {
		return "", noRead("the payment on this check was recorded as failed")
	}
	d, err := b.s.v1DealOf(ctx, b.h.Deal)
	if err != nil {
		return "", err
	}
	book, err := b.s.ownBookV1(ctx, d)
	if err != nil {
		return "", err
	}
	for _, rec := range slices.Backward(book) {
		if leg, ok := settleOf(rec); ok && leg.Leg == xdealv1.LegPayer && leg.Check != nil && leg.Check.Digest == b.check {
			at, err := time.Parse(time.RFC3339, rec.Block.At)
			if err != nil {
				return "", shopFailed("the day of the settlement in the deal cannot be read")
			}
			return at.Local().Format("2 January 2006"), nil
		}
	}
	return "", shopFailed("the settlement of this payment is not in the deal's own records")
}

// look runs before an answer is written. That the shop has an order is noted
// first, so no stop after it, and no answer that is not kept, forgets it.
func (r *orderRead) look(ctx context.Context, a *shopAnswer) (drop bool, err error) {
	now := r.seen
	if a.Type == shopTypeCheckout {
		now = r.sees(a)
	} else if a.Type == shopTypeOrder {
		d, err := readWoo(a)
		now.Order = now.Order || err == nil && a.Status == 200 && d.ID != 0
	}
	if err := r.note(ctx, now); err != nil {
		return false, err
	}
	r.last, r.lost = a.N, holdsPayment(a.body)
	return r.lost, nil
}

// sees is what is known of the order once this answer about its checkout is
// read too.
func (r *orderRead) sees(a *shopAnswer) orderSeen {
	now := r.seen
	said, _ := r.b.h.UCP.readUCP(a.Status, "", a.body)
	if d, err := readUCPCheckout(said); err == nil && d.ID == r.id && d.ordered() {
		now.Order = true
		if p, err := orderPageOf(r.b.h.Origin, r.b.h.UCP, d.Order.Page); err == nil && now.Page == "" {
			now.Page = p.address
		}
	}
	return now
}

func (r *orderRead) note(ctx context.Context, now orderSeen) error {
	if now == r.seen {
		return nil
	}
	r.seen = now
	return writeShopState(ctx, r.b.h.seenFile(r.b.check), now)
}

// ordered is whether the checkout became an order.
func (d *ucpDoc) ordered() bool { return d.Status == ucpCompleted || d.Order.ID != "" }

// order reads the order from where this check's was made.
func (r *orderRead) order(ctx context.Context) (orderReading, error) {
	h, check := r.b.h, r.b.check
	var pair ucpOpened
	if _, err := readShopState(h.pairFile(check), &pair); err != nil {
		return orderReading{}, ucpSay(err)
	}
	state, err := readShopOrder(filepath.Join(h.dir, "order-"+check+".json"))
	switch {
	case pair.ID != "" && h.UCP != nil:
		return r.checkout(ctx, pair)
	case err == nil && state.Page == nil:
		return r.placed(ctx, state.N)
	}
	// There is nothing to ask the shop for: a page's own checkout, or no order
	// request at all.
	if known := r.b.h.orderOf(r.b.check); known != orderExists {
		return orderReading{result: readNoOrder, unsure: known != orderNone}, nil
	}
	return orderReading{result: readNotShown}, nil
}

// notRead is a reading that brought no order: only where none can exist does
// it say that there is none.
func (r *orderRead) notRead() orderReading {
	if r.b.h.orderOf(r.b.check) == orderNone {
		return orderReading{result: readNoOrder}
	}
	return orderReading{result: readNotShown}
}

// checkout reads the checkout this check approved, and never another.
func (r *orderRead) checkout(ctx context.Context, pair ucpOpened) (orderReading, error) {
	_, want, err := r.b.s.shopApproved(ctx, r.b.h.Deal, r.b.check, ucpItemCondition)
	if err != nil {
		return orderReading{}, err
	}
	want.delivery = pair.Delivery
	r.id, r.hide = pair.ID, append(r.hide, pair.ID)
	r.u.way = *r.b.h.UCP
	// deal shop link may have read the order already, and the checkout be gone.
	kept, _, err := r.b.h.answers()
	if err != nil {
		return orderReading{}, err
	}
	for _, a := range kept {
		if !a.ofCheckout() {
			continue
		}
		if err := r.note(ctx, r.sees(a)); err != nil {
			return orderReading{}, err
		}
	}
	d, err := r.u.checkout(ctx, shopTypeCheckout, ucpDoGet, pair.ID, nil, "")
	r.b.events = r.u.events
	var silent ucpNoAnswer
	switch {
	case errors.As(err, &silent):
		return r.notRead(), nil
	case err != nil:
		return orderReading{}, err
	case d.Status == ucpInProgress && d.Order.ID == "":
		return orderReading{result: readPending, checkout: true}, nil
	case !d.ordered():
		return r.notRead(), nil
	}
	return r.compared(ctx, orderReading{number: d.Order.ID, parts: compareUCP(d, want), checkout: true})
}

// placed reads the order that --input placed at a test shop for this check. n
// is the number of the shop's answer to it.
func (r *orderRead) placed(ctx context.Context, n int) (orderReading, error) {
	h := r.b.h
	answer, err := h.readAnswer(n)
	if err != nil || h.storeOrder(n) != orderExists {
		return r.notRead(), nil
	}
	doc, err := readWoo(answer)
	if err != nil || doc.OrderKey == "" {
		return r.notRead(), nil
	}
	r.hide = append(r.hide, doc.OrderKey)
	if doc.Payment != nil && r.seen.Page == "" {
		if p, err := orderPageOf(h.Origin, h.UCP, doc.Payment.Page); err == nil {
			if err := r.note(ctx, orderSeen{Order: true, Page: p.address}); err != nil {
				return orderReading{}, err
			}
		}
	}
	if _, r.b.want, err = r.b.s.shopApproved(ctx, h.Deal, r.b.check, shopSKUCondition); err != nil {
		return orderReading{}, err
	}
	_, order, err := r.b.readBack(ctx, doc)
	if err != nil {
		return orderReading{}, err
	}
	if order == nil {
		return r.notRead(), nil
	}
	got := orderReading{number: r.b.numberOf(doc), parts: compareShop(order, r.b.want)}
	switch status, _ := order.Status.(string); status { // an order's is a word (wooDoc)
	case "pending", "on-hold":
		got.result = readPending
	case "processing", "completed":
		got.testPaid = doc.Payment != nil && doc.Payment.Status == "success" && shopPartsSame(got.parts)
	case "cancelled", "refunded", "failed":
		got.parts = append(got.parts, shopPart{Part: "status", Result: "different", Approved: "placed", Shop: status})
	}
	return r.compared(ctx, got)
}

// compared seals what the comparison found and says what the order is. One that
// is still in work stays so, unless a part differs.
func (r *orderRead) compared(ctx context.Context, got orderReading) (orderReading, error) {
	if err := r.b.sealComparison(ctx, r.last, got.parts); err != nil {
		return orderReading{}, err
	}
	if orderParts(got.parts) == partsDifferent {
		got.result = readDifferent
	} else if got.result == "" {
		got.result = readShown
	}
	return got, nil
}

// statusPage reads the order's status page and keeps it. Each address, the
// first and every one the shop sends the reader on to, is checked before it is
// asked.
func (r *orderRead) statusPage(ctx context.Context) (*orderPageOut, error) {
	h, address := r.b.h, r.seen.Page
	const ask = ". Ask the person to open the page"
	if address == "" {
		return &orderPageOut{Result: "not_read", Note: "the shop named no status page this tool reads" + ask}, nil
	}
	for range orderPageHops + 1 {
		p, err := orderPageOf(h.Origin, h.UCP, address)
		if err != nil {
			return &orderPageOut{Result: "not_read", Note: "the shop sends the reader on to an address this tool does not read" + ask}, nil
		}
		r.hide = append(r.hide, p.secrets...)
		a, err := h.read(ctx, p.address, shopFoundStatus, false)
		if a == nil {
			return &orderPageOut{Result: "not_read", Note: "the page gave no answer this tool can keep" + ask}, nil
		}
		if err != nil {
			return nil, err
		}
		if a.N == 0 {
			address = a.next
			continue
		}
		if r.b.events, _, err = r.b.s.sealShopAnswers(ctx, h, r.b.events); err != nil {
			return nil, err
		}
		if r.last == a.N && r.lost {
			return &orderPageOut{Result: "not_kept", Status: a.Status, Note: "the page holds what reads as payment data" + ask}, nil
		}
		file, err := h.bodyFile(ctx, a)
		if err != nil {
			return nil, err
		}
		return &orderPageOut{Result: "kept", Answer: a.N, Status: a.Status, File: file,
			Note: "the shop's page as it was at this time; this tool does not read what it says. No link on it is to be opened"}, nil
	}
	return &orderPageOut{Result: "not_read", Note: "the shop keeps sending the reader on" + ask}, nil
}
