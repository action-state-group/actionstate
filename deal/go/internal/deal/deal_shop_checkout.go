// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// deal shop search, checkout and link (actionstate#4342): the commands over a
// shop's UCP interface. What is said to it and read from it is in
// deal_shop_ucp.go, and what may lead to a link in deal_shop_link.go.

// ucpTalk is one command's dealings with the folder's shop. s is nil while the
// folder is tied to no deal.
type ucpTalk struct {
	s      *dealSession
	h      *shopHold
	events []sealedEvent
	way    ucpWay
	last   ucpDoc   // the checkout read last
	hide   []string // further private values no output may repeat
}

// ucpNoAnswer is no answer of the shop, or one that is a refusal or cannot be
// read. Any other failure is this device's.
type ucpNoAnswer struct{ error }

func (e ucpNoAnswer) Unwrap() error { return e.error }

// ucpSay gives an error of the shop's interface the words the person is shown.
// Those errors are written here and repeat nothing of the shop's.
func ucpSay(err error) error {
	if err == nil || errors.Is(err, cli.ErrInput) || errors.Is(err, errShop) {
		return err
	}
	if errors.Is(err, ucpNoVersion) {
		return errUCPVersion
	}
	return shopFailed("%s", err)
}

// ucpTalkOf is the talk of a folder, with the interface its shop's profile
// names. The profile is read once.
func ucpTalkOf(ctx context.Context, h *shopHold, ds *dealSession, events []sealedEvent) (*ucpTalk, error) {
	u := &ucpTalk{s: ds, h: h, events: events}
	address, listed := h.Origin+ucpProfilePath, false
	for h.UCP == nil {
		a, err := u.send(ctx, shopTypePage, &ucpCall{method: "GET", address: address, shown: address})
		if errors.As(err, &shopNotFound{}) {
			return nil, errNoUCP
		}
		if err != nil {
			return nil, err
		}
		if a.Status != 200 {
			return nil, errNoUCP
		}
		way, other, err := readUCPProfile(h.Origin, a.body, listed)
		if err != nil {
			return nil, ucpSay(err)
		}
		if other != "" {
			address, listed = other, true
			continue
		}
		way.Profile = address
		h.UCP = &way
		if err := h.save(ctx); err != nil {
			return nil, err
		}
	}
	u.way = *h.UCP
	return u, nil
}

// send is the folder's send, with the answer sealed in its deal.
func (u *ucpTalk) send(ctx context.Context, kind string, c *ucpCall) (*shopAnswer, error) {
	if kind == shopTypePage {
		c.found = shopFoundUCP
	}
	c.signs = true
	a, err := u.h.send(ctx, kind, c, 0)
	if a == nil {
		return nil, ucpNoAnswer{err}
	}
	shopSeamsOf(ctx).stop("answer kept")
	if err == nil && u.s != nil {
		u.events, _, err = u.s.sealShopAnswers(ctx, u.h, u.events)
	}
	return a, err
}

// call makes one call. A write with no key given gets a new one.
func (u *ucpTalk) call(ctx context.Context, kind, do, id string, payload any, key string) ([]byte, *shopAnswer, error) {
	var err error
	if key == "" && (do == ucpDoCreate || do == ucpDoUpdate) {
		if key, err = newUCPKey(); err != nil {
			return nil, nil, err
		}
	}
	c, err := u.way.call(u.h.Origin, do, id, payload, key)
	if err != nil {
		return nil, nil, ucpSay(err)
	}
	a, err := u.send(ctx, kind, c)
	if err != nil {
		return nil, nil, err
	}
	said, err := u.way.readUCP(a.Status, a.retryAfter, a.body)
	if err != nil {
		if id != "" && strings.Contains(err.Error(), id) {
			err = errors.New("the shop refused the call, and its reason names the checkout")
		}
		return nil, a, ucpNoAnswer{ucpSay(err)}
	}
	return said, a, nil
}

// checkout is a call that answers with a checkout: with an id, that very one.
func (u *ucpTalk) checkout(ctx context.Context, kind, do, id string, payload any, key string) (*ucpDoc, error) {
	said, _, err := u.call(ctx, kind, do, id, payload, key)
	if err != nil {
		return nil, err
	}
	d, err := readUCPCheckout(said)
	if err == nil && id != "" && d.ID != id {
		err = errors.New("the shop answered with another checkout than the one asked for")
	}
	if err != nil {
		return nil, ucpNoAnswer{ucpSay(err)}
	}
	u.last = *d
	return d, nil
}

// newUCPKey is a new idempotency key, as a UUID: Shopify takes no other form.
func newUCPKey() (string, error) {
	x, err := randomHex(16)
	if err != nil {
		return "", err
	}
	return strings.Join([]string{x[:8], x[8:12], "4" + x[13:16], "a" + x[17:20], x[20:]}, "-"), nil
}

// shopWay is how an order can be placed at a shop, in the answer of deal shop
// open: an assistant that was given only the task has no other way to learn it
// (actionstate#4602).
type shopWay struct {
	Way  string `json:"way"`
	Next string `json:"next"`
}

// shopOrdering is a shopWay with how an order is paid there.
type shopOrdering struct {
	*shopWay
	Payment *shopTakes `json:"payment"`
}

// shopTakes is how an order is paid here, in the answer of deal shop open
// (actionstate#4648): the names the shop's own profile lists, or the way to the
// page that says it. A page's words are the assistant's to read.
type shopTakes struct {
	Names string `json:"names,omitempty"`
	On    string `json:"on,omitempty"`
	Next  string `json:"next"`
}

const (
	shopTakesNotRead = "no page that says how an order is paid was read yet. Read it with deal shop fetch before the offer, each page as the shop leads to it: the product's page, its checkout page, then its payment page. " +
		"A button such as \"Buy\" may lead to the checkout page by a form. Where the form names no method or GET, and its action and fields name only the page, the item and how many, read that page as you read a link's: deal shop fetch with the form's action and those fields, as in /order?sku=A1. That opens a page to read, and is not placing the order: it sends the shop no name, address, login, cart or payment. If what comes back, or an answer N listed in kept_on_the_way, in N.body beside file, says that an order was placed or a cart was opened, stop there, tell the person what it says, and read or do nothing more at this shop until they answer. Send no other form: one that confirms, pays, signs in or holds anything about a person is theirs. "
	shopTakesNotSaid = "A page on another website, or one that needs a cart or a login, is not for this tool: say that you could not read it. If the pages you read do not say it, say that. Ask then, together with what else is open. "
	shopTakesListed  = "the shop's profile lists these ways to pay, by the names it gives them. Its checkout says which of them this order can use. "
	shopTakesTheirs  = "What the shop takes is not how the person pays. If they said that already, or if your rules refuse this payment whatever they answer, don't ask. Else, if the shop takes more than one way and they named none, ask which, don't put one on the card for them. With only one way, put it on the card with the amount, as in \"Pay $60 by card?\", so that their one yes answers both"
	shopTakesTest    = "this tool places an order here with the shop's simulated payment only, and no money moves. There is no way to pay to choose: say on the card that the payment is simulated"
)

func shopTakesOf(h *shopHold, way string) *shopTakes {
	switch {
	case h.test() && (way == shopWayUCP || way == shopWayCart):
		return &shopTakes{Next: shopTakesTest}
	case h.UCP != nil && h.UCP.Pays != "":
		return &shopTakes{Names: h.UCP.Pays, On: h.UCP.Profile, Next: shopTakesListed + shopTakesTheirs}
	}
	return &shopTakes{Next: shopTakesNotRead + shopTakesNotSaid + shopTakesTheirs}
}

const (
	shopWayUCP     = "interface"
	shopWayCart    = "woocommerce_cart"
	shopWayNone    = "none"
	shopWayUnknown = "unknown"

	// shopNeedsOne is what a shop on this computer lacks when neither was found.
	shopNeedsOne = "This shop is on this computer, so this tool treats it as a test shop. To be ordered from, it needs an interface for agents (UCP " + ucpVersion + ", announced at " + ucpProfilePath + ") or WooCommerce's cart (" + wooCart + ")"
)

// noShopUCP is whether the shop answered, and announces no interface this tool
// can use.
func noShopUCP(err error) bool {
	return errors.Is(err, errNoUCP) || errors.Is(err, errUCPVersion) || errors.Is(err, errUCPAddress)
}

// shopWayOf is what deal shop open says of ordering at the shop.
func shopWayOf(ctx context.Context, h *shopHold) (*shopOrdering, error) {
	way, err := shopAsksWay(ctx, h)
	if err != nil {
		return nil, err
	}
	return &shopOrdering{way, shopTakesOf(h, way.Way)}, nil
}

// shopAsksWay asks the shop itself what it offers. An interface is named only
// when the shop's own profile announces it. No answer is no failure here: the
// folder is made.
func shopAsksWay(ctx context.Context, h *shopHold) (*shopWay, error) {
	h.probe = true
	defer func() { h.probe = false }()
	_, err := ucpTalkOf(ctx, h, nil, nil)
	silent := ucpNoAnswer{}
	switch {
	case err == nil:
		next := "this shop announces an interface for agents. Search it with deal shop search, before the offer, and open the purchase with deal shop checkout, after the disclosure check; it writes the disclosure note itself. " +
			"Order this way and not through the shop's pages: the shop's signature on an answer is kept only on this way. "
		if h.test() {
			return &shopWay{shopWayUCP, next + "deal shop link then places the order or gives the shop's payment link"}, nil
		}
		return &shopWay{shopWayUCP, next + "deal shop link then gives the payment link. The person opens it and pays there; do not pay or confirm for them"}, nil
	case errors.As(err, &silent) && errors.Is(err, errShop):
		return &shopWay{shopWayUnknown, "no answer came from the shop that says it, so it is not known how an order can be placed. deal shop search asks it again"}, nil
	case !noShopUCP(err):
		return nil, err // this device's
	case !h.test():
		return &shopWay{shopWayNone, err.Error() + ". This tool can't order here: the person buys on the shop's own page. Do not fill in or send the shop's forms for them; only reading the checkout page is yours, as payment says"}, nil
	}
	a, aerr := h.send(ctx, shopTypeCart, &ucpCall{method: "GET", address: h.Origin + wooCart, shown: h.Origin + wooCart}, 0)
	if aerr != nil && !errors.Is(aerr, errShop) {
		return nil, aerr
	}
	if aerr != nil {
		return &shopWay{shopWayUnknown, err.Error() + ". Whether it has WooCommerce's cart is not known, as no answer came. deal shop cart asks it again"}, nil
	}
	if d, derr := readWoo(a); derr == nil && a.Status == 200 && d.Totals.Currency != "" {
		return &shopWay{shopWayCart, "this shop on this computer has WooCommerce's cart: fill and read it with deal shop cart, before the offer. deal shop order then places the order, with a simulated payment"}, nil
	}
	return &shopWay{shopWayNone, err.Error() + ". It has no WooCommerce cart either. " + shopNeedsOne}, nil
}

func shopSearch(ctx context.Context, c *cobra.Command, s *dealSession, args []string) error {
	h, ds, events, err := shopSession(ctx, c, s)
	if err != nil {
		return err
	}
	u, err := ucpTalkOf(ctx, h, ds, events)
	if noShopUCP(err) && h.test() {
		return cli.InputError(err.Error() + ". deal shop cart looks for WooCommerce's cart. " + shopNeedsOne)
	}
	if err != nil {
		return err
	}
	said, a, err := u.call(ctx, shopTypePage, ucpDoSearch, "", map[string]string{"query": strings.Join(args, " ")}, "")
	if err != nil {
		return err
	}
	kept, err := shopKept(ctx, h, ds, u.events, a)
	if err != nil {
		return err
	}
	found, err := readUCPSearch(said)
	if err != nil {
		return ucpSay(err)
	}
	return cli.Output(c, struct {
		*shopKeptOut
		Items []ucpFound `json:"items"`
		Next  string     `json:"next"`
	}{kept, found, "in the offer and in the pay check, give item and currency as printed, and item_id as terms.conditions." + ucpItemCondition + ". The shop's total, with tax and delivery, comes with deal shop checkout"})
}

// ucpCheckoutOut is what deal shop checkout prints: never the checkout's id, its
// link or the address, and no path to the kept answer, which holds all three.
type ucpCheckoutOut struct {
	Hold      string            `json:"hold"`
	TestShop  bool              `json:"test_shop"`
	DealID    string            `json:"deal_id"`
	Scope     string            `json:"scope"`
	Items     []ucpLineOut      `json:"items"`
	Currency  string            `json:"currency"`
	Total     *int64            `json:"total_minor,omitempty"`
	Totals    []ucpAmount       `json:"totals"`
	Deliver   []ucpDeliveryOut  `json:"delivery_options,omitempty"`
	Links     map[string]string `json:"shop_pages,omitempty"`
	Ready     bool              `json:"ready"`
	Missing   string            `json:"missing,omitempty"`
	Disclosed int64             `json:"disclosure_step,omitempty"`
	Check     string            `json:"check,omitempty"`
	Compared  []shopPart        `json:"compared,omitempty"`
	Result    string            `json:"result,omitempty"`
	Next      string            `json:"next"`
}

type ucpLineOut struct {
	ItemID   string `json:"item_id"`
	Item     string `json:"item"`
	Quantity int64  `json:"quantity"`
}

type ucpDeliveryOut struct {
	ucpOption
	Chosen bool `json:"chosen"`
}

func (u *ucpTalk) checkoutOut(d *ucpDoc) *ucpCheckoutOut {
	out := &ucpCheckoutOut{Hold: u.h.id, TestShop: u.h.test(), DealID: u.h.Deal, Scope: shopScope, Items: []ucpLineOut{}, Currency: d.Currency, Totals: d.Totals, Links: map[string]string{}, Missing: d.notFinal(u.way)}
	for _, l := range d.Lines {
		out.Items = append(out.Items, ucpLineOut{ItemID: l.Item.ID, Item: l.Item.Title, Quantity: l.Quantity})
	}
	if n, ok := d.total(); ok {
		out.Total = &n
	}
	for _, m := range d.Fulfillment.Methods {
		for _, g := range m.Groups {
			for _, o := range g.Options {
				out.Deliver = append(out.Deliver, ucpDeliveryOut{o, o.ID == g.Selected})
			}
		}
	}
	for _, l := range d.Links {
		if ucpCodePattern.MatchString(l.Type) && !strings.Contains(l.URL, d.ID) && l.URL != d.Link {
			out.Links[l.Type] = l.URL
		}
	}
	out.Ready = out.Missing == ""
	return out
}

func shopCheckout(ctx context.Context, c *cobra.Command, s *dealSession, _ []string) error {
	h, ds, events, err := shopSession(ctx, c, s)
	if err != nil {
		return err
	}
	path, _ := c.Flags().GetString("input")
	check, _ := c.Flags().GetString("check")
	switch {
	case (path == "") == (check == ""):
		return cli.InputError("this takes one of two: --input opens a checkout, --check compares the open one with a pay check. Nothing was sent")
	case ds == nil:
		return cli.InputError("nothing was sent: this folder is tied to no deal yet (deal shop seal ties it)")
	}
	if err := ds.refuseSalesShop(ctx, h.Deal); err != nil {
		return err
	}
	if err := h.readOnly(noCheckout); err != nil {
		return err
	}
	if check != "" {
		return shopCheckoutCompare(ctx, c, h, ds, events, check)
	}
	in, err := readUCPInput(path)
	if err != nil {
		return err
	}
	// A second checkout beside an open payment would let one yes lead to two links.
	if open, _, _, err := ds.shopPayments(ctx, h.Deal, events); err != nil {
		return err
	} else if open {
		return cli.InputError("nothing was sent: a payment of this deal is open, and until it is settled or failed no other checkout is opened. Once the bank or card answers, run `deal settle --deal ID --check CHECK --status settled|failed --out FILE` for that payment, with --payment-ref (the order number) or, when settled, --no-payment-ref; a failed one with no order number takes neither.")
	}
	u, err := ucpTalkOf(ctx, h, ds, events)
	if err != nil {
		return err
	}
	if in.Delivery != "" && u.way.Transport != ucpMCP {
		return errNoDelivery
	}
	told, held, err := u.disclose(ctx, in)
	if err != nil {
		return err
	}
	if held != nil {
		return shopPrinted(c, held, false)
	}
	d, err := u.open(ctx, in, told)
	if err != nil {
		return err
	}
	out := u.checkoutOut(d)
	out.Disclosed = told.Event.N
	out.Next = "not to be paid yet: " + out.Missing + ". Correct --input, or add the delivery_option the user chose, and run this command again; it sends the address again, so it needs its own disclosure check"
	if out.Ready {
		out.Next = "tell the person the total, the chosen delivery if delivery_options names one, and the address it goes to, as you gave it in --input: it is never printed here. Then run deal check with total_minor as the amount, item, quantity and currency as printed, item_id as terms.conditions." + ucpItemCondition + ` and "payment_ref_after_payment": true, and then deal shop checkout --hold ` + h.id + " --check with its check_id"
	}
	return u.print(c, out, true)
}

// print prints out without the checkout's id and link and the person's details,
// wherever the shop repeats them in words of its own. The link deal shop link
// gives stays whole. A single word of a name or a town stays: it may be the
// item's own.
func (u *ucpTalk) print(c *cobra.Command, out any, done bool) error {
	hide := append([]string{u.last.Link, u.last.ID, u.last.Order.Page}, u.hide...)
	now, err := u.h.newest()
	if err != nil {
		return err
	}
	details := now.Sent
	for _, se := range u.events {
		if told := se.Event.Disclosure; told != nil {
			details = append(details, told.Fields...)
		}
	}
	for _, f := range details {
		hide = append(hide, f.Value)
		for part := range strings.SplitSeq(f.Value, ", ") {
			if strings.ContainsAny(part, "0123456789") {
				hide = append(hide, part)
			}
		}
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return err
	}
	var clean any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&clean); err != nil {
		return err
	}
	clean = leftOut(clean, hide)
	if o, ok := out.(*shopOutcome); ok && o.Link != "" {
		// A shopOutcome is a struct, so its JSON always decodes to an object.
		clean.(map[string]any)["payment_link"] = o.Link
	}
	if o, ok := out.(*ucpCheckoutOut); ok && o.Result == "same" {
		// Wholly this tool's words, with a command to run as it stands.
		clean.(map[string]any)["next"] = o.Next
	}
	return shopPrinted(c, clean, done)
}

// leftOut is v with hide taken out of every string in it but the ids of an item
// and of a delivery: the agent copies those.
func leftOut(v any, hide []string) any { //nolint:antislop // it walks any decoded JSON document
	switch v := v.(type) { //nolint:antislop // the kinds of a decoded JSON value
	case string:
		for _, h := range hide {
			if len(h) < ucpHideFrom || !strings.Contains(v, h) {
				continue
			}
			if !strings.ContainsFunc(v, unicode.IsSpace) {
				return "[left out]" // it may be an address in any form, and one with a hole is another address
			}
			v = strings.ReplaceAll(v, h, "[left out]")
		}
		return v
	case []any:
		for i := range v {
			v[i] = leftOut(v[i], hide)
		}
	case map[string]any:
		for name := range v {
			if name != "item_id" && name != "id" {
				v[name] = leftOut(v[name], hide)
			}
		}
	}
	return v
}

// ucpHideFrom is the shortest value left out: a shorter one stands in other
// words by chance.
const ucpHideFrom = 5

// disclose seals the note of what the checkout is about to send, by the rules
// of deal note --kind disclosure, and stops where no approval covers it: then
// nothing is sealed, and held is the answer to print.
func (u *ucpTalk) disclose(ctx context.Context, in *ucpInput) (told *sealedEvent, held map[string]any, err error) { //nolint:antislop // held is authorizeDisclosure's printed answer
	// An answer a stopped run left is sealed while the folder still says which
	// note it belongs to.
	if u.events, _, err = u.s.sealShopAnswers(ctx, u.h, u.events); err != nil {
		return nil, nil, err
	}
	d := &dealDisclosure{To: "counterparty", Fields: in.disclosed(), Order: toldCheckout}
	if told, err = u.noted(ctx, *d); err != nil || told != nil {
		return told, nil, err
	}
	if held, err = u.s.authorizeDisclosure(ctx, u.h.Deal, u.events, d); err != nil || held != nil {
		return nil, held, err
	}
	if d.AuthorizedBy == "" {
		return nil, map[string]any{"deal_id": u.h.Deal, "proceed": false, "verdict": "pause", "reason": d.Reason, "rule": d.Rule,
			"next": `nothing was sent and nothing was recorded. This command writes the disclosure note itself: write none before it. Run deal check with "disclosing" naming ` + d.classNames() + ", and run this command again only once it is approved"}, nil
	}
	se, err := u.s.seal(ctx, u.h.Deal, u.events, dealEvent{Kind: "disclosure", Disclosure: d})
	if err != nil {
		return nil, nil, err
	}
	u.events = append(u.events, se)
	shopSeamsOf(ctx).stop("details recorded")
	return &se, nil, nil
}

// noted is a note of this very telling that was written before this command and
// covers it: the deal's last step, under a yes that would cover the telling
// without it, written since this folder was tied to the deal (an earlier folder
// may have sent an older one), and no checkout here was opened with it. An
// order's own note is none. nil when there is none (actionstate#4653).
func (u *ucpTalk) noted(ctx context.Context, d dealDisclosure) (*sealedEvent, error) {
	last := u.events[len(u.events)-1]
	note, n := last.Event.Disclosure, last.Event.N
	if last.Event.Kind != "disclosure" || note == nil || note.AuthorizedBy == "" || note.To != d.To || note.Order != "" && note.Order != toldCheckout || !note.onTheWeb() || n <= u.h.TiedAt || note.Who != nil || !sameTold(note.Fields, d.Fields) {
		return nil, nil
	}
	if now, err := u.h.newest(); err != nil || now.Step == n {
		return nil, err
	}
	held, err := u.s.authorizeDisclosure(ctx, u.h.Deal, u.events[:len(u.events)-1], &d)
	if err != nil || held != nil || d.AuthorizedBy != note.AuthorizedBy {
		return nil, err
	}
	return &last, nil
}

// sameTold is whether two notes name the same details: an email exactly, any
// other word by word, whatever its capitals, commas and spacing.
func sameTold(a, b []dealDisclosureField) bool {
	words := func(f dealDisclosureField) string {
		if f.Class == "email" {
			return f.Value
		}
		return strings.ToLower(strings.Join(strings.Fields(strings.ReplaceAll(f.Value, ",", " ")), " "))
	}
	return len(a) == len(b) && !slices.ContainsFunc(b, func(want dealDisclosureField) bool {
		return !slices.ContainsFunc(a, func(f dealDisclosureField) bool { return f.Class == want.Class && words(f) == words(want) })
	})
}

// shopRefFixed refuses a check that no order can be made on. It doesn't repeat
// the reference, which may hold anything the assistant put there.
const shopRefFixed = "the check holds a payment_ref, and deal shop link gives a payment link only on a check without one"

// open opens the checkout and, when one is asked for, chooses its delivery.
// The folder forgets the checkout before it first: that one was opened with
// what an earlier note says.
func (u *ucpTalk) open(ctx context.Context, in *ucpInput, told *sealedEvent) (*ucpDoc, error) {
	n, err := u.h.nextNumber()
	if err != nil {
		return nil, err
	}
	before, err := u.h.newest()
	if err != nil {
		return nil, err
	}
	now := ucpOpened{Step: told.Event.N, N: n, Gave: told.CapsuleID, Sent: before.Sent}
	if sent := in.disclosed(); !slices.Equal(sent, told.Event.Disclosure.Fields) {
		now.Sent = append(now.Sent, sent...)
	}
	if err := writeShopState(ctx, u.h.openedFile(), now); err != nil {
		return nil, err
	}
	d, err := u.checkout(ctx, shopTypeCheckout, ucpDoCreate, "", in.payload(u.way), "")
	if err != nil {
		return nil, err
	}
	if in.Delivery != "" {
		chosen, err := in.choose(u.way, d)
		if err != nil {
			return nil, ucpSay(err)
		}
		if d, err = u.checkout(ctx, shopTypeCheckout, ucpDoUpdate, d.ID, chosen, ""); err != nil {
			return nil, err
		}
		if d.delivery() != in.Delivery {
			return nil, shopFailed("the shop did not take the delivery_option asked for. This checkout cannot be used")
		}
	}
	return d, writeShopState(ctx, u.h.openedFile(), ucpOpened{ID: d.ID, Step: now.Step, Delivery: d.delivery(), Sent: now.Sent})
}

func shopCheckoutCompare(ctx context.Context, c *cobra.Command, h *shopHold, ds *dealSession, events []sealedEvent, check string) error {
	digest, err := ds.shopCheck(ctx, h.Deal, check)
	if err != nil {
		return err
	}
	if err := h.mayHavePaid(digest, noCompare); err != nil {
		return err
	}
	cb, want, err := ds.shopApproved(ctx, h.Deal, digest, ucpItemCondition)
	if err != nil {
		return err
	}
	if cb.PaymentRef != "" {
		return noCompare(shopRefFixed + `. Run deal check again with "payment_ref_after_payment": true and no payment_ref`)
	}
	opened, err := h.opened()
	if err != nil {
		return ucpSay(err)
	}
	u, err := ucpTalkOf(ctx, h, ds, events)
	if err != nil {
		return err
	}
	d, err := u.checkout(ctx, shopTypeCheckout, ucpDoGet, opened.ID, nil, "")
	if err != nil {
		return err
	}
	out := u.checkoutOut(d)
	want.delivery = opened.Delivery
	out.Check, out.Compared = check, compareUCP(d, want)
	switch {
	case !shopPartsSame(out.Compared):
		out.Result = shopDifferent
		out.Next = "the checkout is not what was approved. Tell the person which part, and run deal check again for a new approval"
	case !out.Ready:
		out.Result = linkNotReady
		out.Next = "this checkout cannot be paid yet: " + out.Missing + ". Run deal shop checkout --input again"
	default:
		if err := h.pair(ctx, digest, stepOf(events, digest)); err != nil {
			return ucpSay(err)
		}
		out.Result, out.Next = "same", "the checkout is what was approved: run deal settle --deal "+h.Deal+" --sent --check "+check+" --payment-ref-type "+merchantOrderType+" --payment-ref-origin "+h.Origin+", and then deal shop link --hold "+h.id+" --check "+check
	}
	return u.print(c, out, out.Result == "same")
}

func shopLink(ctx context.Context, c *cobra.Command, s *dealSession, _ []string) error {
	h, ds, events, err := shopSession(ctx, c, s)
	if err != nil {
		return err
	}
	if ds == nil {
		return cli.InputError("no payment link was given: this folder is tied to no deal yet (deal shop seal ties it)")
	}
	if err := ds.refuseSalesShop(ctx, h.Deal); err != nil {
		return err
	}
	b := &shopBuy{s: ds, h: h, events: events}
	check, _ := c.Flags().GetString("check")
	if b.check, err = ds.shopCheck(ctx, h.Deal, check); err != nil {
		return err
	}
	pair, err := b.mayLink(ctx)
	if err != nil {
		return ucpSay(err)
	}
	// What an earlier run received and did not seal comes first.
	if events, _, err = ds.sealShopAnswers(ctx, h, events); err != nil {
		return err
	}
	u, err := ucpTalkOf(ctx, h, ds, events)
	if err != nil {
		return err
	}
	out, err := u.link(ctx, b, pair.ID)
	if err != nil {
		return err
	}
	return u.print(c, out, out.Result == linkReady)
}

// link reads the approved checkout once more and gives its payment link when
// it is still what was approved. link-CHECK.json is written before a link is
// printed and before a call that may make an order.
func (u *ucpTalk) link(ctx context.Context, b *shopBuy, id string) (*shopOutcome, error) {
	var state ucpLinkState
	given, err := readShopState(u.h.linkFile(b.check), &state)
	if err != nil {
		return nil, ucpSay(err)
	}
	var silent ucpNoAnswer
	d, err := u.checkout(ctx, shopTypeCheckout, ucpDoGet, id, nil, "")
	if err != nil && !errors.As(err, &silent) {
		return nil, err
	}
	known := u.h.checkoutOrder(b.check)
	result, why, parts := ucpLinkResult(u.way, d, b.want, known != orderNone)
	if known == orderExists {
		result = linkOrdered
	}
	if result == linkReady && d.Link == "" && u.h.test() && u.way.Transport == ucpREST && (!given || state.Key != "") {
		// WooCommerce gives its link only once it has an unpaid order. A link
		// given without that call is not followed by it.
		if state.Key == "" {
			if state.Key, err = newUCPKey(); err != nil {
				return nil, err
			}
			if err := writeShopState(ctx, u.h.linkFile(b.check), state); err != nil {
				return nil, err
			}
		}
		given = true
		if d, err = u.checkout(ctx, shopTypeOrder, ucpDoComplete, id, nil, state.Key); err != nil && !errors.As(err, &silent) {
			return nil, err
		}
		result, why, parts = ucpLinkResult(u.way, d, b.want, given)
	}
	out := &shopOutcome{DealID: u.h.Deal, Hold: u.h.id, TestShop: u.h.test(), Check: b.check, Scope: shopScope, Compared: parts}
	if result == linkReady {
		if out.Link, out.Host, err = d.payLink(u.h.Origin); err != nil {
			if result, why = linkNotReady, err.Error(); given || known != orderNone {
				result = shopUnknown
			}
		} else if !given {
			if err := writeShopState(ctx, u.h.linkFile(b.check), state); err != nil {
				return nil, err
			}
		}
	}
	out.Result, out.Next = result, ucpLinkNext(result, why, "deal settle --deal "+u.h.Deal+" --check "+b.check)
	return out, nil
}
