// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// `deal shop` (actionstate#4340): this tool itself reads an ordinary web shop,
// keeps what the shop sent exactly as received, seals it in the buyer's deal,
// and at a test shop fills the cart and places one simulated order. Nothing
// here says what a person saw: a read at a real shop carries no cookies, so
// they may have been shown another price or language.

// shopScope is what a kept answer is, beside every output.
const shopScope = "what the shop sent to this tool at this time"

const shopLong = `Read one ordinary web shop, keep what it sent to this tool exactly as received,
and seal it in your deal.

  deal shop open --origin https://shop.example   a private folder for this shop;
                                                 order says how to order there
  deal shop fetch --hold HOLD /                  read a page and keep it
  deal shop cart --hold HOLD --add 12            fill the cart (test shop only)
  deal shop seal --hold HOLD --deal DEAL         after the first deal note --kind intent
  deal shop order --hold HOLD --check CHECK --input order.json   after deal settle --sent (test shop only)
  deal shop order --hold HOLD --check CHECK      read the order and its status page again (any shop)

At a test shop whose page offers its checkout as tools to an agent (WebMCP):

  deal shop browser --hold HOLD --chrome PATH    start a browser with its recorder, and leave it running
  deal shop page --hold HOLD                     read the checkout through the page's tool and keep it
  deal shop submit --hold HOLD --check CHECK     after deal settle --sent: submit the checkout
  deal shop submit ... --review N --yes "WORDS"  after the shop's review step and the person's yes

A shop that offers an interface for agents (UCP) can also be bought at. The
person pays on the shop's own page; this tool never pays:

  deal shop search --hold HOLD WORDS             search the shop
  deal shop checkout --hold HOLD --input checkout.json   after the disclosure check; it writes that note
  deal shop checkout --hold HOLD --check CHECK   compare it with the pay check
  deal shop link --hold HOLD --check CHECK       after deal settle --sent: the payment link

At a real shop this tool reads pages and opens such a checkout, and nothing
else. It fills a cart and places an order only at a test shop: one whose host is
localhost or ends in .localhost, on this machine, with a simulated payment. It
never takes a payment method or payment data.

A read carries no cookie of the held cart. deal shop fetch reads the shop's
front page, a link of a page it read here, also where the shop then sends the
reader on in the same shop, at a test shop its product list, and an address the
person gave. Any other address is read only before a deal, and the deal then
says that it was not in the person's words. An address that stands in a message
filed in a deal is read only when a page read here links it, or when the person
gives it again after they were asked, which takes a deal; the front page of a
seller you have an earlier deal with is read all the same. What the tool refuses
is not to be read in another way.

The deal keeps an answer of the shop's own interface for agents (UCP) with what
its signature is checked with; deal report says whether the shop signed it.

A folder with no deal is deleted after a day. One whose payment settled loses its
session at once, only reads from then on, and is deleted after 120 days. Any
other one tied to a deal is deleted 30 days after its last answer; never while a
payment is open or its browser runs. A browser's profile is deleted as soon as
the payment is closed and the browser is shut.`

func dealShopCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "shop", Short: "Keep what an ordinary web shop sends to this tool, seal it in your deal, and order at a test shop", Long: shopLong}
	leaf := func(use, short string, args cobra.PositionalArgs, run func(context.Context, *cobra.Command, *dealSession, []string) error) *cobra.Command {
		sub := &cobra.Command{Use: use, Short: short, Args: args, RunE: func(c *cobra.Command, args []string) error {
			return runDeal(c, false, func(ctx context.Context, s *dealSession, _ string, _ []sealedEvent) error {
				s = s.root()
				s.cleanShopHolds(ctx, c.ErrOrStderr())
				return run(ctx, c, s, args)
			})
		}}
		if use != "open" {
			sub.Flags().String("hold", "", "The folder's id, as deal shop open printed it (required)")
		}
		cmd.AddCommand(sub)
		return sub
	}
	open := leaf("open", "Make a private folder for one shop, and ask the shop how an order can be placed there", cli.NoArgs, shopOpen)
	open.Flags().String("origin", "", "The shop's scheme and host, such as https://shop.example (required)")
	fetch := leaf("fetch PATH", "Read one address of the shop and keep the answer", cobra.ExactArgs(1), shopFetch)
	fetch.Flags().String("yes", "", "Before a deal, after this command asked about the address: the person's own words, with the address in them")
	leaf("search WORDS...", "Search a shop that offers an interface for agents, and keep the answer", cobra.MinimumNArgs(1), shopSearch)
	checkout := leaf("checkout", "Open a checkout at such a shop with the user's address, or compare the open one with a check", cli.NoArgs, shopCheckout)
	checkout.Flags().String("input", "", "JSON with item_id, quantity, email, address and, where the shop offers a choice, delivery_option: open a checkout. address holds "+strings.Join(ucpAddressNames, ", ")+"; street_address and address_country (US) are needed")
	checkout.Flags().String("check", "", "Compare the open checkout with this pay check: the check_id deal check printed")
	link := leaf("link", "Give the approved checkout's payment link, after deal settle --sent", cli.NoArgs, shopLink)
	link.Flags().String("check", "", "The pay check the payment was sent on: the check_id deal check printed (required)")
	cart := leaf("cart", "Test shop only: add an item, read the cart, and compare it with a check", cli.NoArgs, shopCart)
	cart.Flags().Int64("add", 0, "The shop's id of a product to add first")
	cart.Flags().Int64("quantity", 1, "With --add: how many")
	cart.Flags().String("check", "", "Compare the cart with this pay check: the check_id deal check printed")
	seal := leaf("seal", "Tie the folder to a deal and seal every kept answer in it", cli.NoArgs, shopSeal)
	seal.Flags().String("deal", "", dealFlagHelp)
	order := leaf("order", "After deal settle --sent: read the order of a check, or, with --input at a test shop, place it once", cli.NoArgs, shopOrder)
	order.Flags().String("check", "", "The pay check the payment was sent on: the check_id deal check printed (required)")
	order.Flags().String("input", "", "JSON with billing_address and shipping_address, as the shop's Store API names them: place the order, at a test shop only. Without it the order is only read, at any shop, and none is placed")
	page := leaf("page", "Test shop only: read the checkout through the page's own tool and keep the answer", cli.NoArgs, shopPageCmd)
	page.Flags().String("check", "", "Compare the checkout with this pay check: the check_id deal check printed")
	submit := leaf("submit", "Test shop only: submit the approved checkout through the page's own tool, after deal settle --sent", cli.NoArgs, shopSubmit)
	submit.Flags().String("check", "", "The pay check the payment was sent on: the check_id deal check printed (required)")
	submit.Flags().Int("review", 0, "With --yes: the number of the review answer the person was shown (answer in what deal shop submit printed)")
	submit.Flags().String("yes", "", "At the shop's review step: the person's own words after they saw the comparison")
	for _, sub := range []*cobra.Command{page, submit} {
		sub.Flags().String("tab", "", "The tab's id, when more than one shows the shop")
	}
	browser := &cobra.Command{Use: "browser", Short: "Test shop only: start a browser for one purchase and record its tabs and submits until it closes", Long: shopBrowserLong, Args: cli.NoArgs, RunE: shopBrowse}
	browser.Flags().String("hold", "", "The folder's id, as deal shop open printed it (required)")
	browser.Flags().String("chrome", "", "The path of Chrome or Chromium (required)")
	browser.Flags().Bool("headless", false, "Show no window")
	browser.Flags().Int("shop-port", 80, "The port on this machine where the test shop listens")
	cmd.AddCommand(browser)
	return cmd
}

func shopOpen(ctx context.Context, c *cobra.Command, s *dealSession, _ []string) error {
	raw, _ := c.Flags().GetString("origin")
	origin, err := shopOrigin(raw)
	if err != nil {
		return err
	}
	h, err := s.newShopHold(ctx, origin)
	if err != nil {
		return err
	}
	way, err := shopWayOf(ctx, h)
	if err != nil {
		return err
	}
	return cli.Output(c, map[string]any{"hold": h.id, "origin": origin, "test_shop": h.test(), "order": way,
		"note": "a private folder on this device for this one shop. With no deal it is deleted after a day"})
}

// errShop is the class of a failure at the shop or in its folder.
var errShop = errors.New("deal shop")

// shopFailed says what failed in words the person is shown: the command prints
// no other error's text.
func shopFailed(format string, args ...any) error {
	return cli.Hint(errShop, fmt.Sprintf(format, args...))
}

// shopSession is the folder a command names and, once it is tied to a deal,
// the session of the store that holds the deal, with the deal's steps.
func shopSession(ctx context.Context, c *cobra.Command, s *dealSession) (h *shopHold, ds *dealSession, events []sealedEvent, err error) {
	id, _ := c.Flags().GetString("hold")
	if h, err = s.shopHoldOf(id); err != nil || h.Deal == "" {
		return h, nil, nil, err
	}
	ds, events, err = s.shopDeal(ctx, h.Deal)
	return h, ds, events, err
}

func (s *dealSession) shopDeal(ctx context.Context, dealID string) (*dealSession, []sealedEvent, error) {
	ds, err := s.storeOfDeal(ctx, dealID)
	if err != nil {
		return nil, nil, err
	}
	if v1, err := ds.isV1Deal(ctx, dealID); err != nil {
		return nil, nil, err
	} else if !v1 {
		return nil, nil, cli.InputError("deal " + dealID + " is not an x-deal-v1 deal this profile holds")
	}
	events, _, err := ds.useV1Note(ctx, dealID, "evidence", nil, nil)
	return ds, events, err
}

// refuseSalesShop refuses a shop's folder or order on a deal where the person
// sells. Reading and closing what such a deal already has goes on.
func (s *dealSession) refuseSalesShop(ctx context.Context, dealID string) error {
	sells, _, err := s.sellsOn(ctx, dealID)
	if err != nil || !sells {
		return err
	}
	return cli.InputError("deal " + dealID + " is a sale: this side sells on it, and a shop's order belongs to a deal where the person buys, whose offer has \"role\": \"buyer\"")
}

// sameShopHost is whether a party's website is the folder's shop; www. is not
// another shop.
func sameShopHost(domain, origin string) bool {
	d := strings.ToLower(strings.TrimSpace(domain))
	d = strings.TrimPrefix(strings.TrimPrefix(d, "https://"), "http://")
	named, err := shopOrigin("https://" + d)
	return d != "" && err == nil && strings.TrimPrefix(shopHost(named), "www.") == strings.TrimPrefix(shopHost(origin), "www.")
}

// shopSealed is whether a step of the deal holds this answer: the same words,
// type, rule and digest, and the bytes themselves. A note made by hand with
// only a digest is not that.
func shopSealed(events []sealedEvent, a *shopAnswer) bool {
	w, err := a.held()
	return err == nil && slices.ContainsFunc(events, func(se sealedEvent) bool {
		return holdsAnswer(se, a, w) && (w.Headers == nil || bytes.Equal(w.Headers, se.Event.Evidence.Wrapped.Headers))
	})
}

// holdsAnswer is whether the step holds this answer, whatever headers it holds.
func holdsAnswer(se sealedEvent, a *shopAnswer, w *dealWrapped) bool {
	e := se.Event.Evidence
	return e != nil && e.Wrapped != nil && e.About == a.about() && e.Detail == a.source() && e.Wrapped.Type == w.Type && e.Wrapped.Octets == w.Octets &&
		e.Wrapped.Digest == w.Digest && e.Wrapped.held() == wrappedHeldOctets
}

// held is the answer as the object the deal holds: a shop's bytes as received,
// or what a page's tool returned.
func (a *shopAnswer) held() (*dealWrapped, error) {
	if a.Tool != "" {
		return (&pageAnswer{pageCall: pageCall{Tool: a.Tool, Origin: a.Address, URL: a.Page}, Object: a.body}).held()
	}
	w := &dealWrapped{Type: a.Type, Octets: wrappedAsTransmitted, Object: a.body, Media: a.ContentType, Headers: a.Head}
	return w, w.fix()
}

// sealShopAnswers seals, in order, every kept answer the deal does not hold.
// What is sealed is read from the deal, never from the folder, so a run that
// stopped anywhere is finished by the next.
func (s *dealSession) sealShopAnswers(ctx context.Context, h *shopHold, events []sealedEvent) ([]sealedEvent, []int, error) {
	kept, damaged, err := h.answers()
	if err != nil {
		return events, nil, err
	}
	states, err := h.orderStates()
	if err != nil {
		return events, nil, err
	}
	checkout, err := h.newest()
	if err != nil {
		return events, nil, err
	}
	for _, a := range kept {
		if err := s.settleSource(ctx, h, a); err != nil {
			return events, damaged, err
		}
		if shopSealed(events, a) {
			continue
		}
		w, err := a.held()
		if err != nil {
			return events, damaged, err
		}
		// A page the deal holds under this number, and not as the folder has it,
		// is no new answer, whatever the folder now calls it.
		if slices.ContainsFunc(events, func(se sealedEvent) bool {
			e := se.Event.Evidence
			return e != nil && e.Wrapped != nil && !holdsAnswer(se, a, w) && (strings.HasPrefix(e.Detail, shopReadHow) && strings.Contains(e.Detail, fmt.Sprintf(", answer %d as ", a.N)) ||
				(a.Type == shopTypePage || e.Wrapped.Type == shopTypePage) && strings.HasPrefix(e.About, fmt.Sprintf("answer %d: ", a.N)))
		}) {
			damaged = append(damaged, a.N)
			continue
		}
		ev := dealEvent{Kind: "evidence", Evidence: &dealEvidence{About: a.about(), Detail: a.source(), Source: wrappedSource, Wrapped: w}}
		if err := checkEvidenceNote(s, events, &ev); err != nil {
			return events, damaged, err
		}
		if i := slices.IndexFunc(states, func(st shopOrderState) bool { return st.N == a.N }); i >= 0 && orderAnswer(ev.Evidence) {
			ev.Evidence.Gave = states[i].Gave
		} else if checkout.N == a.N && strings.HasSuffix(a.Address, "#"+ucpDoCreate) {
			// Not the number alone: a request without an answer leaves it free.
			ev.Evidence.Gave = checkout.Gave
		}
		se, err := s.seal(ctx, h.Deal, events, ev)
		if err != nil {
			return events, damaged, err
		}
		events = append(events, se)
		shopSeamsOf(ctx).stop("answer sealed")
	}
	events, err = s.sealDropped(ctx, h, events)
	return events, damaged, err
}

// shopPrinted prints out, and ends the command as a pause unless it is done.
func shopPrinted(c *cobra.Command, out any, done bool) error {
	if err := cli.Output(c, out); err != nil || done {
		return err
	}
	return cli.ErrPaused
}

// shopKeptOut is what a command prints of a kept answer.
type shopKeptOut struct {
	Hold        string    `json:"hold"`
	TestShop    bool      `json:"test_shop"`
	Answer      int       `json:"answer"`
	Status      int       `json:"status"`
	ContentType string    `json:"content_type"`
	Digest      string    `json:"digest"`
	ReceivedAt  time.Time `json:"received_at"`
	File        string    `json:"file"`
	Scope       string    `json:"scope"`
	Sealed      bool      `json:"sealed"`
	Before      []int     `json:"kept_on_the_way,omitempty"`
	Location    string    `json:"location,omitempty"`
	Note        string    `json:"note,omitempty"`
	DealID      string    `json:"deal_id,omitempty"`
	Damaged     []int     `json:"damaged,omitempty"`
}

// shopCartOut is what deal shop cart prints.
type shopCartOut struct {
	*shopKeptOut
	Items      []shopCartLine `json:"items"`
	TotalMinor int64          `json:"total_minor"`
	Currency   string         `json:"currency"`
	Check      string         `json:"check,omitempty"`
	Compared   []shopPart     `json:"compared,omitempty"`
	Result     string         `json:"result,omitempty"`
	Next       string         `json:"next"`
}

type shopCartLine struct {
	SKU      string  `json:"article_number"`
	ID       int64   `json:"id"`
	Item     string  `json:"item"`
	Price    string  `json:"price_minor"`
	Quantity float64 `json:"quantity"`
}

// shopKept keeps an answer's body for the reader, sealing the answer first when
// the folder is tied to a deal.
func shopKept(ctx context.Context, h *shopHold, ds *dealSession, events []sealedEvent, r *shopAnswer) (*shopKeptOut, error) {
	file, err := h.bodyFile(ctx, r)
	if err != nil {
		return nil, err
	}
	out := &shopKeptOut{Hold: h.id, TestShop: h.test(), Answer: r.N, Status: r.Status, ContentType: r.ContentType, Digest: r.SHA256,
		ReceivedAt: r.ReceivedAt, File: file, Scope: shopScope, Sealed: ds != nil, Location: r.location}
	switch {
	case r.next != "":
		out.Location, out.Note = "", "the shop keeps sending the reader on, and this tool stopped following"
	case r.location != "":
		out.Note = "the shop sends the reader on to location; this tool does not follow there"
	}
	if ds != nil {
		out.DealID = h.Deal
		_, out.Damaged, err = ds.sealShopAnswers(ctx, h, events)
	}
	return out, err
}

func shopFetch(ctx context.Context, c *cobra.Command, s *dealSession, args []string) error {
	h, ds, events, err := shopSession(ctx, c, s)
	if err != nil {
		return err
	}
	address, err := h.readAddress(args[0])
	if err != nil {
		return err
	}
	if h.words, _ = c.Flags().GetString("yes"); ds != nil && c.Flags().Changed("yes") {
		return cli.InputError("--yes is for a folder tied to no deal: with a deal, record the person's words with `deal note --kind message`, from user, and run this again without it. Nothing was sent to the shop")
	}
	// Whether an address may be read rests on what the deal's steps say, so
	// they are read held to the sealed records, once a stopped run's answers
	// are among them.
	var steps []sealedEvent
	if ds != nil {
		if events, _, err = ds.sealShopAnswers(ctx, h, events); err != nil {
			return err
		}
		if steps, err = ds.decide(ctx, h.Deal); err != nil {
			return err
		}
	}
	r, before, err := s.follow(ctx, h, ds, steps, address)
	if err != nil {
		if ds != nil && len(before) > 0 { // what the shop sent on the way is kept, so it is sealed
			_, _, serr := ds.sealShopAnswers(ctx, h, events)
			err = errors.Join(err, serr)
		}
		return err
	}
	out, err := shopKept(ctx, h, ds, events, r)
	if err != nil {
		return err
	}
	out.Before = before
	return cli.Output(c, out)
}

// shopFollows is how many times a read goes where the shop sends the reader on.
const shopFollows = 5

// follow reads address, and where the shop sends the reader on in the shop, the
// address it names, each as a read of its own. before are the answers kept on
// the way.
func (s *dealSession) follow(ctx context.Context, h *shopHold, ds *dealSession, steps []sealedEvent, address string) (last *shopAnswer, before []int, err error) {
	found := ""
	for n := 0; ; n++ {
		found, err = s.shopFound(ctx, h, ds, steps, address, found)
		if err != nil {
			return nil, before, err
		}
		r, err := h.read(ctx, address, found)
		switch {
		case err != nil:
			return nil, before, err
		case r.next == "" || n == shopFollows && r.N != 0:
			return r, before, nil
		case n == shopFollows:
			return nil, before, shopFailed("GET %s: the shop keeps sending the reader on and gives no page", h.Origin)
		case r.N != 0:
			before = append(before, r.N)
			if _, err := h.bodyFile(ctx, r); err != nil { // it may say what the last page doesn't
				return nil, before, err
			}
		}
		address = r.next
	}
}

func shopCart(ctx context.Context, c *cobra.Command, s *dealSession, _ []string) error {
	h, ds, events, err := shopSession(ctx, c, s)
	if err != nil {
		return err
	}
	add, _ := c.Flags().GetInt64("add")
	quantity, _ := c.Flags().GetInt64("quantity")
	check, _ := c.Flags().GetString("check")
	switch {
	case !h.test():
		return cli.InputError(h.Origin + " is not a test shop: at a real shop this tool reads pages and fills no cart. deal shop search looks for its interface for agents. Nothing was sent to the shop")
	case add < 0 || quantity < 1 || c.Flags().Changed("add") && add == 0 || c.Flags().Changed("quantity") && add == 0:
		return cli.InputError("a product's id in the shop and its quantity are 1 or more, and a quantity goes with an id")
	case check != "" && ds == nil:
		return cli.InputError("--check compares with a check of the folder's deal, and this folder is tied to none yet (deal shop seal ties it)")
	}
	if add != 0 {
		if err := h.readOnly(noOrder); err != nil {
			return err
		}
	}
	var want approvedOrder
	if check != "" {
		digest, err := ds.shopCheck(ctx, h.Deal, check)
		if err != nil {
			return err
		}
		if err := h.mayHavePaid(digest, noCompare); err != nil {
			return err
		}
		if _, want, err = ds.shopApproved(ctx, h.Deal, digest, shopSKUCondition); err != nil {
			return err
		}
	}
	// The cart is read first: it gives the nonce every POST needs.
	noCart := func(status int) error {
		return shopFailed("no WooCommerce cart was found at this shop (HTTP %d). deal shop search looks for its interface for agents. %s", status, shopNeedsOne)
	}
	r, err := h.ask(ctx, shopTypeCart, h.Origin+wooCart, nil, 0)
	if errors.As(err, &shopNotFound{}) {
		return noCart(http.StatusNotFound)
	}
	if err != nil {
		return err
	}
	if r.Status == 200 && add != 0 {
		if r, err = h.ask(ctx, shopTypeCart, h.Origin+wooAddItem, map[string]any{"id": add, "quantity": quantity}, 0); err != nil {
			if ds != nil { // the cart read above is kept, so it is sealed
				_, _, serr := ds.sealShopAnswers(ctx, h, events)
				err = errors.Join(err, serr)
			}
			return err
		}
	}
	kept, err := shopKept(ctx, h, ds, events, r)
	if err != nil {
		return err
	}
	doc, err := readWoo(r)
	if r.Method == http.MethodGet && !shopBusy(r.Status) && (err != nil || r.Status == http.StatusNotFound || r.Status == 200 && doc.Totals.Currency == "") {
		return noCart(r.Status)
	}
	if err != nil && !shopBusy(r.Status) {
		return err
	}
	if r.Status/100 != 2 {
		return shopFailed("the shop did not give its cart (HTTP %d); its answer is kept as answer %d", r.Status, r.N)
	}
	total, terr := strconv.ParseInt(doc.Totals.Price, 10, 64)
	if terr != nil || !doc.inUnit() {
		return shopFailed("the cart's total is not in the smallest unit of its currency, so it cannot be compared with an approval; the answer is kept as answer %d", r.N)
	}
	out := shopCartOut{shopKeptOut: kept, Items: make([]shopCartLine, len(doc.Items)), TotalMinor: total, Currency: doc.Totals.Currency}
	for i, l := range doc.Items {
		out.Items[i] = shopCartLine{ID: l.ID, Item: html.UnescapeString(l.Name), SKU: l.SKU, Quantity: l.Quantity, Price: l.Prices.Price}
	}
	if len(doc.Items) > 0 && !doc.testPayment() {
		out.Result, out.Check = shopDifferent, check
		out.Next = "this shop doesn't offer the simulated payment " + wooTestMethod + " for this cart, and this tool only places orders with a simulated payment. Nothing was ordered or paid. Make no offer, tell the person that you can't place this order and that this is why, and stop"
		if err := cli.Output(c, out); err != nil {
			return err
		}
		return cli.ErrPaused
	}
	if check == "" {
		out.Next = "in the offer and in the pay check, give item, quantity and currency as printed, the total as the amount, and the article number as terms.conditions." + shopSKUCondition
		return cli.Output(c, out)
	}
	out.Compared, out.Check = compareShop(doc, want), check
	if shopPartsSame(out.Compared) {
		out.Result, out.Next = "same", "the cart is what was approved: run deal settle --sent"
		return cli.Output(c, out)
	}
	out.Result = shopDifferent
	out.Next = "the cart is not what was approved. Nothing was ordered or paid. Tell the person which part, and run deal check again for a new approval"
	return shopPrinted(c, out, false)
}

// shopApproved is a pay check of the deal, by its journal digest, and what the
// person approved in it.
func (s *dealSession) shopApproved(ctx context.Context, dealID, digest, condition string) (*xdealv1.CheckBody, approvedOrder, error) {
	st, err := s.dealStore(ctx)
	if err != nil {
		return nil, approvedOrder{}, err
	}
	cb, err := st.CheckRecord(ctx, dealID, digest)
	if err != nil {
		return nil, approvedOrder{}, libErr(err)
	}
	if cb.Action != "pay" {
		return nil, approvedOrder{}, cli.InputError("--check is not a pay check. Give the check_id of this deal's `deal check` with action pay.")
	}
	want, err := approvedIn(cb, condition)
	return cb, want, err
}

func (s *dealSession) shopCheck(ctx context.Context, dealID, check string) (string, error) {
	if !cli.Hex64.MatchString(check) {
		return "", cli.InputError("--check is the check_id deal check printed: 64 lowercase hex characters")
	}
	return s.resolveV1Check(ctx, dealID, check)
}

func shopSeal(ctx context.Context, c *cobra.Command, s *dealSession, _ []string) error {
	id, _ := c.Flags().GetString("hold")
	h, err := s.shopHoldOf(id)
	if err != nil {
		return err
	}
	dealID, _ := c.Flags().GetString("deal")
	if !dealIDPattern.MatchString(dealID) {
		return cli.InputError("--deal must be " + dealIDHint + ": deal- followed by 16 hex characters")
	}
	if h.Deal != "" && h.Deal != dealID {
		return cli.InputError("this folder belongs to deal " + h.Deal + ": one folder is for one deal")
	}
	ds, events, err := s.shopDeal(ctx, dealID)
	if err != nil {
		return err
	}
	if h.Deal == "" {
		if err := ds.refuseSalesShop(ctx, dealID); err != nil {
			return err
		}
		other, err := s.shopHoldOfDeal(dealID)
		if err != nil {
			return err
		}
		if other != nil && other.SettledAt.IsZero() {
			return cli.InputError("deal " + dealID + " already has the holding folder " + other.id + ": one deal has one folder")
		}
		if err := checkWrappedNote(ds, events); err != nil {
			return err
		}
		if who := events[0].Event.Open.Who.Domain; !sameShopHost(who, h.Origin) {
			return cli.InputError(fmt.Sprintf("deal %s is with %q, and this folder holds what %s sent: nothing was sealed", dealID, who, shopHost(h.Origin)))
		}
		h.Deal, h.TiedAt = dealID, events[len(events)-1].Event.N
		if err := h.save(ctx); err != nil {
			return err
		}
	}
	before := len(events)
	events, damaged, err := ds.sealShopAnswers(ctx, h, events)
	if err != nil {
		return err
	}
	sealed := []map[string]any{}
	for _, se := range events[before:] {
		line := map[string]any{"step": se.Event.N, "about": se.Event.Evidence.About}
		if w := se.Event.Evidence.Wrapped; w != nil {
			line["type"], line["digest"] = w.Type, w.Digest
			if how := se.Event.Evidence.Detail; how != "" {
				line["how"] = how
			}
		} else {
			line["not_kept"] = se.Event.Evidence.Detail
		}
		sealed = append(sealed, line)
	}
	out := map[string]any{"hold": h.id, "deal_id": dealID, "sealed": sealed, "scope": shopScope,
		"note": "from here on every answer of this shop is sealed in the deal as it comes"}
	if p, err := h.page(); err != nil {
		return err
	} else if p != nil {
		out["scope"] = pageScope
		out["note"] = "from here on every answer of the page's tools is sealed in the deal as it comes. One that holds payment data is not kept, and the deal says so"
	}
	if len(damaged) > 0 {
		out["damaged"] = damaged
		out["note"] = "the kept files of the damaged answers are not what the shop sent, and were not sealed: read those pages again"
	}
	// Said here, so that the person knows it before any payment. Every run prints
	// it, so that a stopped one cannot lose it; the skill has the agent say it once.
	cli.Speak(out, s.p, func(w cli.Wording) cli.Narration { return line(w.Line(shopSealSays(events), nil)) })
	return cli.Output(c, out)
}

// shopSealSays is the line on what the shop signs: its signature on an answer is
// not one on the purchase, and nothing here checked it.
func shopSealSays(events []sealedEvent) string {
	signed, all := 0, 0
	for _, se := range events {
		if !shopKeptAnswer(se, "") {
			continue
		}
		all++
		if shopSigned(string(se.Event.Evidence.Wrapped.Headers)) {
			signed++
		}
	}
	if signed == 0 {
		return "say.shop.unsigned"
	}
	key := "say.shop.signed_some"
	if signed == all {
		key = "say.shop.signed_answers"
	}
	if e, _ := shopReported(events); e != nil && shopSigned(string(e.Wrapped.Headers)) {
		key += "_reported"
	}
	return key
}

func shopOrder(ctx context.Context, c *cobra.Command, s *dealSession, _ []string) error {
	h, ds, events, err := shopSession(ctx, c, s)
	if err != nil {
		return err
	}
	if ds == nil {
		return cli.InputError("no order was sent or read: this folder is tied to no deal yet (deal shop seal ties it)")
	}
	if !c.Flags().Changed("input") {
		return readShopOrderAgain(ctx, c, h, ds, events)
	}
	if err := ds.refuseSalesShop(ctx, h.Deal); err != nil {
		return err
	}
	if err := h.readOnly(noOrder); err != nil {
		return err
	}
	if p, err := h.page(); err != nil {
		return err
	} else if p != nil {
		return cli.InputError("no order was sent: this folder's checkout is a page's, and deal shop submit orders there")
	}
	path, _ := c.Flags().GetString("input")
	b := &shopBuy{s: ds, h: h, events: events}
	if b.in, err = readShopOrderInput(path); err != nil {
		return err
	}
	check, _ := c.Flags().GetString("check")
	if b.check, err = ds.shopCheck(ctx, h.Deal, check); err != nil {
		return err
	}
	if err := b.mayOrder(ctx); err != nil {
		return err
	}
	// What an earlier run received and did not seal comes first.
	if b.events, _, err = ds.sealShopAnswers(ctx, h, b.events); err != nil {
		return err
	}
	out, err := b.run(ctx)
	if err != nil {
		return err
	}
	return shopPrinted(c, out, out.Result == shopPlaced)
}
