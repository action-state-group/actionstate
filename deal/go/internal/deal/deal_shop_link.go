// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// A checkout at a shop that speaks UCP, up to the shop's own payment link
// (actionstate#4342). The person pays there; this tool never does. It leads to
// one link per approval, and once a link may have been given nothing here says
// that nothing was paid.
//
//	shop/HOLD/checkout.json        the folder's newest checkout
//	shop/HOLD/checkout-CHECK.json  the one checkout this check approves
//	shop/HOLD/link-CHECK.json      a link was given, or an order may exist
const shopTypeCheckout = "shop.checkout"

// What deal shop link answers. shopNotOrdered and linkNotReady are said only
// while no link was given.
const (
	linkReady    = "link_ready"
	linkNotReady = "not_ready"
	linkOrdered  = "ordered_already"
)

// ucpInput is checkout.json: what is bought, and who it goes to.
type ucpInput struct {
	Item     string            `json:"item_id"`
	Quantity int64             `json:"quantity"`
	Email    string            `json:"email"`
	Address  map[string]string `json:"address"`
	Delivery string            `json:"delivery_option,omitempty"`
}

// ucpAddressNames are UCP's own members of a postal address.
var ucpAddressNames = []string{"first_name", "last_name", "street_address", "extended_address", "address_locality", "address_region", "postal_code", "address_country", "phone_number"}

const ucpInputHolds = "it holds item_id, quantity, email, address and, where the shop offers a choice, delivery_option. This tool never takes a payment method or payment data"

func readUCPInput(path string) (*ucpInput, error) {
	raw, err := cli.ReadInput(path)
	if err != nil {
		return nil, err
	}
	in := &ucpInput{}
	if err := cli.DecodeJSONAs("--input", raw, in); err != nil {
		return nil, cli.Hint(cli.ErrInput, err.Error()+". "+ucpInputHolds)
	}
	switch {
	case !ucpItemPattern.MatchString(in.Item) || in.Quantity < 1:
		return nil, cli.InputError("--input needs item_id as deal shop search printed it, and a quantity of 1 or more")
	case in.Email == "" || in.Address["street_address"] == "" || in.Address["address_country"] == "":
		return nil, cli.InputError("--input needs email, and an address with at least street_address and address_country")
	case likeCard(in.Item):
		return nil, cli.InputError("the shop's item_id reads as a card number, so this purchase cannot be recorded. Nothing was sent")
	case xdealv1.CardLike(in.Email) || xdealv1.CardLike(in.Delivery):
		return nil, cli.InputError("--input holds a number that reads as a card's: " + ucpInputHolds)
	}
	for name, v := range in.Address {
		if !slices.Contains(ucpAddressNames, name) || xdealv1.CardLike(v) {
			return nil, cli.InputError("--input's address holds more than an address (" + name + "), or a number that reads as a card's: " + ucpInputHolds)
		}
	}
	return in, nil
}

// payload is a new checkout with this input. Each way takes the address in a
// place of its own: the fulfillment extension, or WooCommerce's
// shipping_address (AbstractCheckoutRoute.php, update_customer, 11.4.1).
func (in *ucpInput) payload(w ucpWay) map[string]any { //nolint:antislop // a request body whose shape is the shop interface's, one per way
	buyer := map[string]string{"email": in.Email}
	for _, name := range []string{"first_name", "last_name", "phone_number"} {
		if v := in.Address[name]; v != "" {
			buyer[name] = v
		}
	}
	out := map[string]any{"buyer": buyer, "line_items": []any{map[string]any{"item": map[string]string{"id": in.Item}, "quantity": in.Quantity}}}
	if w.Transport == ucpREST {
		out["shipping_address"] = in.Address
	} else {
		out["fulfillment"] = map[string]any{"methods": []any{map[string]any{"type": "shipping", "destinations": []any{in.Address}}}}
	}
	return out
}

var errNoDelivery = cli.InputError("this shop offers no choice of delivery here: leave delivery_option out")

// disclosed is what a checkout with this input tells the shop of the person.
func (in *ucpInput) disclosed() []dealDisclosureField {
	var where []string
	for _, name := range ucpAddressNames[2:8] {
		if v := strings.TrimSpace(in.Address[name]); v != "" {
			where = append(where, v)
		}
	}
	var out []dealDisclosureField
	for _, f := range []dealDisclosureField{
		{Class: "name", Value: strings.TrimSpace(in.Address["first_name"] + " " + in.Address["last_name"])}, {Class: "email", Value: in.Email},
		{Class: "phone", Value: strings.TrimSpace(in.Address["phone_number"])}, {Class: "address", Value: strings.Join(where, ", ")}} {
		if f.Value != "" {
			out = append(out, f)
		}
	}
	return out
}

// deliveryWords is w with an address said as the one delivered to: a checkout
// takes no other.
func deliveryWords(w cli.Wording) cli.Wording {
	w.Entries = maps.Clone(w.Entries)
	w.Entries["class.address"] = w.Entries["class.address.delivery"]
	return w
}

// askedWords is w as the question of snap names details, the deal's steps being
// events then: with a shop's interface for agents among them, a checkout asks.
func askedWords(w cli.Wording, events []sealedEvent, snap dealSnapshot) cli.Wording {
	if !namedRecipient(snap.DisclosingTo) && slices.ContainsFunc(events, func(se sealedEvent) bool {
		e := se.Event.Evidence
		if e == nil || e.Wrapped == nil {
			return false
		}
		asked := shopAbout.FindStringSubmatch(e.About)
		return asked != nil && (strings.HasSuffix(asked[2], "#"+ucpDoSearch) || strings.HasSuffix(asked[2], "#"+ucpDoCreate))
	}) {
		return deliveryWords(w)
	}
	return w
}

// choose is the update that picks the delivery of a checkout just opened with
// this input, over MCP: everything else is sent again, since Shopify's update replaces
// the whole checkout.
func (in *ucpInput) choose(w ucpWay, d *ucpDoc) (map[string]any, error) { //nolint:antislop // the payload above, with the delivery chosen
	if len(d.Lines) != 1 || len(d.Fulfillment.Methods) != 1 {
		return nil, errors.New("the shop splits this order in a way this tool cannot choose a delivery for")
	}
	m := d.Fulfillment.Methods[0]
	groups := []any{}
	for _, g := range m.Groups {
		if !slices.ContainsFunc(g.Options, func(o ucpOption) bool { return o.ID == in.Delivery }) {
			return nil, cli.InputError("the shop does not offer that delivery_option for all of this order")
		}
		groups = append(groups, map[string]any{"id": g.ID, "selected_option_id": in.Delivery})
	}
	if len(groups) == 0 {
		return nil, cli.InputError("the shop offers no choice of delivery for this order: leave delivery_option out")
	}
	out := in.payload(w)
	out["line_items"] = []any{map[string]any{"id": d.Lines[0].ID, "item": map[string]string{"id": in.Item}, "quantity": in.Quantity}}
	out["fulfillment"] = map[string]any{"methods": []any{map[string]any{"id": m.ID, "type": m.Type, "line_item_ids": m.Lines,
		"destinations": []any{in.Address}, "groups": groups}}}
	return out, nil
}

// ucpOpened is checkout.json: the folder's newest checkout, and the step of
// the note of what was sent to open it.
type ucpOpened struct {
	ID       string `json:"id"`
	Step     int64  `json:"step"`
	Delivery string `json:"delivery,omitempty"`
	// N is the number the answer to opening it gets, and Gave that note's
	// record, until the checkout is known.
	N    int    `json:"n,omitempty"`
	Gave string `json:"gave,omitempty"`
	// Sent are the details this folder sent, where their note spells them
	// otherwise: no later output repeats them either.
	Sent []dealDisclosureField `json:"sent,omitempty"`
}

func (o ucpOpened) same(now ucpOpened) bool {
	return o.ID == now.ID && o.Step == now.Step && o.Delivery == now.Delivery && o.N == now.N && o.Gave == now.Gave && slices.Equal(o.Sent, now.Sent)
}

func (h *shopHold) openedFile() string { return filepath.Join(h.dir, "checkout.json") }
func (h *shopHold) pairFile(check string) string {
	return filepath.Join(h.dir, "checkout-"+check+".json")
}
func (h *shopHold) linkFile(check string) string { return filepath.Join(h.dir, "link-"+check+".json") }

// mayHavePaid refuses, with what was not done, once the payment link was given
// for a check: from then on the person may have paid.
func (h *shopHold) mayHavePaid(check string, not func(string) error) error {
	if given, err := readShopState(h.linkFile(check), &ucpLinkState{}); err != nil {
		return ucpSay(err)
	} else if given {
		return not("the shop's payment link was given for this check, and the person may have paid there. Run deal shop link --check again to see what the shop says")
	}
	if seen, err := h.orderSeen(check); err != nil {
		return ucpSay(err)
	} else if seen.Order {
		return not("the shop showed an order for this check already")
	}
	return nil
}

// readShopState reads one of the folder's own files. held is false when there
// is none; a file that cannot be read is an error, never "none".
func readShopState(path string, into any) (held bool, err error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err == nil {
		err = json.Unmarshal(raw, into)
	}
	if err != nil {
		return false, fmt.Errorf("the state of the shop's checkout in %s cannot be read, so whether the person may have paid is not known", filepath.Base(path))
	}
	return true, nil
}

func writeShopState(ctx context.Context, path string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return writeShopFile(ctx, path, raw)
}

// newest is the folder's newest checkout, without an id when the shop's answer
// to it was lost.
func (h *shopHold) newest() (now ucpOpened, err error) {
	_, err = readShopState(h.openedFile(), &now)
	return now, err
}

// opened is the folder's newest checkout, when it has one.
func (h *shopHold) opened() (now ucpOpened, err error) {
	if now, err = h.newest(); err == nil && now.ID == "" {
		err = cli.InputError("no checkout was opened in this folder yet (deal shop checkout --input)")
	}
	return now, err
}

// pair ties a check to the newest checkout, once the two compare the same. The
// check has to be newer than the checkout: an address changed after the
// person's yes makes that yes void, at the same total too. A pair is never
// changed.
func (h *shopHold) pair(ctx context.Context, check string, checkStep int64) error {
	var held ucpOpened
	now, err := h.opened()
	if err != nil {
		return err
	}
	if ok, err := readShopState(h.pairFile(check), &held); err != nil {
		return err
	} else if ok {
		if !held.same(now) {
			return cli.InputError("this check approves an earlier checkout of this folder: the newest one needs a check of its own (deal check)")
		}
		return nil
	}
	if checkStep <= now.Step {
		return cli.InputError("this check is older than the checkout: what is sent to the shop changed after the person's approval, so the checkout needs a new check (deal check)")
	}
	return writeShopState(ctx, h.pairFile(check), now)
}

// ucpLinkState is link-CHECK.json. Key is the idempotency key of the call that
// completes a test shop's checkout: a lost answer is asked for again with it.
type ucpLinkState struct {
	Key string `json:"key,omitempty"`
}

// ofCheckout is whether the answer can say what became of a checkout: a read of
// it, or the call that completed it. A page may hold the same words.
func (a *shopAnswer) ofCheckout() bool { return a.Type == shopTypeCheckout || a.Type == shopTypeOrder }

// checkoutOrder is what the folder says of an order from the checkout a check
// approves: every kept answer is read, since an older one may come after it.
func (h *shopHold) checkoutOrder(check string) orderKnown {
	seen, serr := h.orderSeen(check)
	if seen.Order { // its answer may not have been kept
		return orderExists
	}
	var pair ucpOpened
	compared, err := readShopState(h.pairFile(check), &pair)
	given, lerr := readShopState(h.linkFile(check), &ucpLinkState{})
	known := orderNone
	if err != nil || lerr != nil || serr != nil || given { // the person may have paid there
		known = orderUnknown
	}
	kept, damaged, err := h.answers()
	if err != nil || compared && len(damaged) > 0 {
		known = orderUnknown
	}
	if !compared || h.UCP == nil {
		return known
	}
	for _, a := range kept {
		if !a.ofCheckout() {
			continue
		}
		said, _ := h.UCP.readUCP(a.Status, "", a.body)
		if d, err := readUCPCheckout(said); err != nil || d.ID != pair.ID {
			continue
		} else if d.ordered() {
			return orderExists
		} else if d.Status == ucpInProgress {
			known = orderUnknown
		}
	}
	return known
}

// ucpLinkResult is what a reading of the approved checkout means. d is nil when no
// answer came or none that can be read; given is whether link-CHECK.json is
// there. The state is read before the content, since a completed checkout may
// have other members.
func ucpLinkResult(w ucpWay, d *ucpDoc, want approvedOrder, given bool) (result, why string, parts []shopPart) {
	if d == nil {
		return shopUnknown, "", nil
	}
	if d.Status == ucpCompleted || d.Status == ucpInProgress {
		return linkOrdered, "", nil
	}
	unsaid := func(result string) string {
		if given {
			return shopUnknown
		}
		return result
	}
	if d.Status == ucpCanceled {
		return unsaid(linkNotReady), "the shop canceled the checkout", nil
	}
	if parts = compareUCP(d, want); !shopPartsSame(parts) {
		return unsaid(shopNotOrdered), "", parts
	}
	if why = d.notFinal(w); why != "" {
		return unsaid(linkNotReady), why, parts
	}
	return linkReady, "", parts
}

// ucpLinkNext is the next step after each result. settle is `deal settle` with
// the deal and the check named.
func ucpLinkNext(result, why, settle string) string {
	failed := settle + " --status failed --out FILE"
	switch result {
	case linkReady:
		return "give the person the link and its host. They look at the total there and pay on the shop's page; this tool does not see what happens there. When they have paid, run " + settle + " --status settled --payment-ref ORDER_NUMBER --out FILE, with the order number from the shop's page"
	case shopNotOrdered:
		return "the checkout is not what was approved, and no payment link was given. Tell the person which part. Run " + failed + ", then deal check for a new approval"
	case linkNotReady:
		return "no payment link was given: " + why + ". Run " + failed + ", then deal shop checkout --input again"
	case linkOrdered:
		return "the shop shows this checkout as completed or in progress. Ask the person for the order number. The payment stays open; do not buy again for it"
	}
	return "it is not known whether the person paid. Ask them. The payment stays open; do not buy again for it. This command can be run again: it orders nothing twice. " + noOrderNext
}
