// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// A shop that speaks UCP (actionstate#4342): which of its interfaces this tool
// uses, the calls it makes there, and how it reads the answers. This file
// makes no request itself. The checkout object is the same over MCP and REST;
// only the envelope differs.
const (
	// ucpVersion is the one UCP version this tool speaks, and ucpAgent the
	// published profile that states it: a profile names one version.
	ucpVersion = "2026-04-08"
	ucpAgent   = "https://actionstate.ai/ucp/agent-" + ucpVersion + ".json"

	ucpProfilePath = "/.well-known/ucp"
	ucpService     = "dev.ucp.shopping"
	ucpSearch      = "dev.ucp.shopping.catalog.search"
	ucpCheckouts   = "dev.ucp.shopping.checkout"

	ucpMCP  = "mcp"
	ucpREST = "rest"

	// ucpItemCondition is the term that holds the shop's id of the item: a
	// checkout names no article number.
	ucpItemCondition = "shop_item_id"
)

// ucpWay is the interface of a shop that this tool uses, as its profile names
// it.
type ucpWay struct {
	Transport string `json:"transport"`
	Endpoint  string `json:"endpoint"`
	// Profile is the address of the profile, and Pays the ways to pay it lists.
	Profile string `json:"profile,omitempty"`
	Pays    string `json:"pays,omitempty"`
}

// A way to pay is named as a domain read backwards, and its kind in one word.
var (
	ucpPayName = regexp.MustCompile(`^[a-z0-9-]{1,40}(\.[a-z0-9_-]{1,40}){1,5}$`)
	ucpPayKind = regexp.MustCompile(`^[a-z0-9_]{1,40}$`)
)

type ucpShopProfile struct {
	UCP struct {
		Version      string                     `json:"version"`
		Supported    map[string]string          `json:"supported_versions"`
		Capabilities map[string]json.RawMessage `json:"capabilities"`
		Handlers     json.RawMessage            `json:"payment_handlers"`
		Services     map[string][]struct {
			Version   string `json:"version"`
			Transport string `json:"transport"`
			Endpoint  string `json:"endpoint"`
		} `json:"services"`
	} `json:"ucp"`
}

var errNoUCP = cli.InputError("this shop offers no interface this tool can use. Its pages can still be read (deal shop fetch)")

var errUCPAddress = cli.InputError("the shop's profile names an address this tool does not call: it must be https, without a user, a query or a fragment, and a test shop's must be on that shop")

// ucpPays names the ways to pay a profile lists, each with the kinds it takes.
// A name that isn't one in form is the shop's text and is left out.
func ucpPays(raw json.RawMessage) string {
	var handlers map[string]json.RawMessage
	if json.Unmarshal(raw, &handlers) != nil {
		return "" // the interface can be used all the same
	}
	var pays []string
	for _, name := range slices.Sorted(maps.Keys(handlers)) {
		var listed []struct {
			ID    string `json:"id"`
			Takes []struct {
				Type string `json:"type"`
			} `json:"available_instruments"`
		}
		if json.Unmarshal(handlers[name], &listed) != nil || len(listed) == 0 || listed[0].ID == "" || !ucpPayName.MatchString(name) {
			continue
		}
		var kinds []string
		for _, l := range listed {
			for _, i := range l.Takes {
				if ucpPayKind.MatchString(i.Type) && !slices.Contains(kinds, i.Type) {
					kinds = append(kinds, i.Type)
				}
			}
		}
		if kinds != nil {
			name += " (" + strings.Join(kinds, ", ") + ")"
		}
		pays = append(pays, name)
	}
	return strings.Join(pays, ", ")
}

// readUCPProfile reads a shop's profile. other is the address of the profile
// for our version, when this one is for another and names it; a profile found
// that way is read with listed, and has to state our version itself.
func readUCPProfile(origin string, body []byte, listed bool) (way ucpWay, other string, err error) {
	var p ucpShopProfile
	if json.Unmarshal(body, &p) != nil || p.UCP.Version == "" {
		return way, "", errNoUCP
	}
	if p.UCP.Version != ucpVersion {
		if other = p.UCP.Supported[ucpVersion]; other == "" || listed {
			return way, "", ucpNoVersion
		}
		if _, err := ucpAddress(origin, other); err != nil {
			return way, "", err
		}
		return way, other, nil
	}
	for _, name := range []string{ucpSearch, ucpCheckouts} {
		if _, ok := p.UCP.Capabilities[name]; !ok {
			return way, "", errNoUCP
		}
	}
	for _, transport := range []string{ucpMCP, ucpREST} {
		for _, s := range p.UCP.Services[ucpService] {
			if s.Transport != transport || s.Version != ucpVersion {
				continue
			}
			u, err := ucpAddress(origin, s.Endpoint)
			if err != nil {
				return way, "", err
			}
			way = ucpWay{Transport: transport, Endpoint: u.String()}
			way.Pays = ucpPays(p.UCP.Handlers)
			if transport == ucpREST { // paths are added to it; an MCP endpoint is called as it stands
				way.Endpoint = strings.TrimSuffix(way.Endpoint, "/")
			}
			return way, "", nil
		}
	}
	return way, "", errNoUCP
}

// ucpAddress is an address a shop's profile names. A test shop's is on that
// shop itself; a real one's may be on another host, over https (a Shopify
// shop names a myshopify.com one), and never one of this machine. That it is
// public is checked when it is dialled.
func ucpAddress(origin, raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, errUCPAddress
	}
	at := u.Scheme + "://" + u.Host
	if isTestShop(origin) {
		if at != origin {
			return nil, errUCPAddress
		}
		return u, nil
	}
	if normal, err := shopOrigin(at); err != nil || u.Scheme != "https" || isTestShop(normal) {
		return nil, errUCPAddress
	}
	return u, nil
}

// The calls this tool makes. There is none that completes a checkout over MCP:
// that one can take a payment.
const (
	ucpDoSearch   = "search_catalog"
	ucpDoCreate   = "create_checkout"
	ucpDoGet      = "get_checkout"
	ucpDoUpdate   = "update_checkout"
	ucpDoComplete = "complete_checkout"
)

// ucpCall is one request. A checkout's id opens it, and over REST it stands in
// the address, so shown is what is printed and kept in the address's place.
type ucpCall struct {
	method, address, shown string
	header                 map[string]string
	body                   any // nil: a GET
	// session is whether a test shop's cookies go with it; no call here has one.
	session bool
	// found is where a page's address was found, "" for any other answer.
	found string
	// follows is whether the reader wants to be told where in this shop it is
	// sent on to, with an empty answer too.
	follows bool
	// first is whether nothing was asked of the shop before it in this run.
	first bool
	// signs is whether the answer is one a shop may sign.
	signs bool
}

// call is the request for do. id is the checkout's (none for a search or a new
// checkout), payload the search or the checkout, key a write's idempotency key.
func (w ucpWay) call(origin, do, id string, payload any, key string) (*ucpCall, error) {
	reads := do == ucpDoSearch || do == ucpDoGet
	if (id == "") != (do == ucpDoSearch || do == ucpDoCreate) || (key == "") != reads {
		return nil, errors.New("a call to the shop is put together wrongly: nothing was sent")
	}
	c := &ucpCall{method: "POST", address: w.Endpoint, shown: w.Endpoint + "#" + do, header: map[string]string{}}
	if strings.Count(w.Endpoint, "/") == 2 { // no path: shopAbout reads one
		c.shown = w.Endpoint + "/#" + do
	}
	if w.Transport == ucpMCP {
		if do == ucpDoComplete {
			return nil, errors.New("this tool never completes a checkout over MCP: nothing was sent")
		}
		meta := map[string]any{"ucp-agent": map[string]string{"profile": ucpAgent}}
		args := map[string]any{"meta": meta}
		if key != "" {
			meta["idempotency-key"] = key
		}
		if id != "" {
			args["id"] = id
		}
		if do == ucpDoSearch {
			args["catalog"] = payload
		} else if payload != nil {
			args["checkout"] = payload
		}
		c.header["Accept"] = "application/json, text/event-stream"
		c.body = map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": do, "arguments": args}}
		return c, nil
	}
	c.header["UCP-Agent"] = `profile="` + ucpAgent + `"`
	if key != "" {
		c.header["Idempotency-Key"] = key
	}
	c.body = payload
	one := w.Endpoint + "/checkout-sessions/" + url.PathEscape(id)
	switch do {
	case ucpDoSearch:
		c.address = w.Endpoint + "/catalog/search"
	case ucpDoCreate:
		c.address = w.Endpoint + "/checkout-sessions"
	case ucpDoGet:
		c.method, c.address, c.body = "GET", one, nil
	case ucpDoComplete:
		if !isTestShop(origin) {
			return nil, errors.New("this tool completes a checkout at a test shop only: nothing was sent")
		}
		c.address, c.body = one+"/complete", map[string]any{}
	default:
		return nil, errors.New("this tool changes a checkout over MCP only: nothing was sent")
	}
	return c, nil
}

// ucpRefusal is a shop's error, with its code when that is a plain token.
type ucpRefusal struct{ code, say string }

func (e *ucpRefusal) Error() string { return e.say }

var ucpNoVersion = &ucpRefusal{"version_unsupported", "this shop and this tool share no version of UCP. Its pages can still be read (deal shop fetch)"}

// errUCPVersion is ucpNoVersion as the person is shown it.
var errUCPVersion = shopFailed("%s", ucpNoVersion)

// ucpRefused puts a shop's error code into words. The shop's own text is not
// repeated: it is the shop's to write.
func ucpRefused(m ucpMessage) *ucpRefusal {
	code := m.Code
	if m.plain() == "" {
		return &ucpRefusal{"", "the shop refused the call and gave no reason this tool can read"}
	}
	switch code {
	case ucpNoVersion.code:
		return ucpNoVersion
	case "capabilities_incompatible":
		return &ucpRefusal{code, "this shop does not offer what this tool needs"}
	case "profile_unreachable", "profile_malformed", "invalid_profile_url":
		return &ucpRefusal{code, "the shop could not use this tool's own profile at " + ucpAgent + " (" + code + "). The fault is this tool's, not the shop's"}
	}
	return &ucpRefusal{code, "the shop refused the call: " + m.plain()}
}

var ucpSeconds = regexp.MustCompile(`^[0-9]{1,6}$`)

// readUCP is what the shop said, out of its envelope. retryAfter is the
// answer's header of that name.
func (w ucpWay) readUCP(status int, retryAfter string, body []byte) (json.RawMessage, error) {
	var env struct {
		ucpSaid
		Result *struct {
			IsError bool            `json:"isError"`
			Content json.RawMessage `json:"structuredContent"`
		} `json:"result"`
		Error *struct {
			Data struct {
				Code       string          `json:"code"`
				RetryAfter json.RawMessage `json:"retry_after"`
			} `json:"data"`
		} `json:"error"`
	}
	uerr := json.Unmarshal(body, &env)
	if env.Error != nil && len(env.Error.Data.RetryAfter) > 0 {
		retryAfter = strings.Trim(string(env.Error.Data.RetryAfter), `"`)
	}
	switch {
	case status == 429 || env.Error != nil && len(env.Error.Data.RetryAfter) > 0:
		when := "later"
		if ucpSeconds.MatchString(retryAfter) {
			when = "after " + retryAfter + " seconds"
		}
		return nil, &ucpRefusal{"rate_limited", "the shop asks this tool to wait: try again " + when}
	case env.Error != nil:
		return nil, ucpRefused(ucpMessage{Code: env.Error.Data.Code})
	case status/100 != 2:
		if m := env.first(); m.plain() != "" {
			return nil, ucpRefused(m)
		}
		return nil, &ucpRefusal{"", fmt.Sprintf("the shop refused the call (HTTP %d)", status)}
	case uerr != nil:
		return nil, errors.New("the shop's answer cannot be read as UCP")
	}
	said := json.RawMessage(body)
	if w.Transport == ucpMCP {
		if env.Result == nil || len(env.Result.Content) == 0 {
			return nil, errors.New("the shop's answer cannot be read as UCP")
		}
		said = env.Result.Content
	}
	var head ucpSaid
	if json.Unmarshal(said, &head) != nil {
		return nil, errors.New("the shop's answer cannot be read as UCP")
	}
	if head.UCP.Status == "error" || env.Result != nil && env.Result.IsError {
		return nil, ucpRefused(head.first())
	}
	if head.UCP.Version != ucpVersion {
		return nil, errors.New("the shop answered in another version of UCP than this tool asked for")
	}
	return said, nil
}

// ucpSaid is the head of every answer, and an error's own form over REST.
type ucpSaid struct {
	Code string `json:"code"`
	UCP  struct {
		Version string `json:"version"`
		Status  string `json:"status"`
	} `json:"ucp"`
	Messages []ucpMessage `json:"messages"`
}

// first is the error an answer names first.
func (s ucpSaid) first() ucpMessage {
	if i := slices.IndexFunc(s.Messages, func(m ucpMessage) bool { return m.Type == "error" }); i >= 0 {
		return s.Messages[i]
	}
	return ucpMessage{Code: s.Code}
}

type ucpMessage struct {
	Type     string `json:"type"`
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Path     string `json:"path"`
}

var (
	ucpCodePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,63}$`)
	ucpPathPattern = regexp.MustCompile(`^\$[A-Za-z0-9_.\[\]]{1,80}$`)
)

// plain is the message's code and the member it is about, "" when the code is
// not a plain word. The shop's sentence is never repeated.
func (m ucpMessage) plain() string {
	if !ucpCodePattern.MatchString(m.Code) {
		return ""
	}
	if ucpPathPattern.MatchString(m.Path) {
		return m.Code + " (" + m.Path + ")"
	}
	return m.Code
}

// ucpFound is one line of a search: one variant, by the id a checkout takes.
type ucpFound struct {
	ItemID    string `json:"item_id"`
	Item      string `json:"item"`
	Variant   string `json:"variant,omitempty"`
	Price     int64  `json:"price_minor"`
	Currency  string `json:"currency"`
	SKU       string `json:"article_number,omitempty"`
	Page      string `json:"page,omitempty"`
	Available bool   `json:"available"`
}

// readUCPSearch are the variants a search found. One without an id or a price
// cannot be bought with this tool and is left out.
func readUCPSearch(said []byte) ([]ucpFound, error) {
	var doc struct {
		Products []struct {
			Title    string `json:"title"`
			URL      string `json:"url"`
			Variants []struct {
				ID    string `json:"id"`
				URL   string `json:"url"`
				SKU   string `json:"sku"`
				Title string `json:"title"`
				Price *struct {
					Amount   int64  `json:"amount"`
					Currency string `json:"currency"`
				} `json:"price"`
				Availability *struct {
					Available *bool `json:"available"`
				} `json:"availability"`
			} `json:"variants"`
		} `json:"products"`
	}
	if json.Unmarshal(said, &doc) != nil {
		return nil, errors.New("the shop's search answer cannot be read")
	}
	found := []ucpFound{}
	for _, p := range doc.Products {
		for _, v := range p.Variants {
			if v.ID == "" || v.Price == nil || v.Price.Currency == "" {
				continue
			}
			// The address stays whole: a read of it is one the shop named only then.
			f := ucpFound{ItemID: v.ID, Item: html.UnescapeString(p.Title), Price: v.Price.Amount, Currency: v.Price.Currency, SKU: v.SKU, Page: cli.FirstNonEmpty(v.URL, p.URL),
				Available: v.Availability == nil || v.Availability.Available == nil || *v.Availability.Available}
			if v.Title != p.Title {
				f.Variant = html.UnescapeString(v.Title)
			}
			found = append(found, f)
		}
	}
	return found, nil
}

// The states of a checkout.
const (
	ucpIncomplete = "incomplete"
	ucpEscalation = "requires_escalation"
	ucpReady      = "ready_for_complete"
	ucpInProgress = "complete_in_progress"
	ucpCompleted  = "completed"
	ucpCanceled   = "canceled"
)

type ucpAmount struct {
	Type   string `json:"type"`
	Text   string `json:"display_text,omitempty"`
	Amount *int64 `json:"amount"`
}

type ucpOption struct {
	ID     string      `json:"id"`
	Title  string      `json:"title"`
	Totals []ucpAmount `json:"totals"`
}

type ucpGroup struct {
	ID       string      `json:"id"`
	Lines    []string    `json:"line_item_ids"`
	Selected string      `json:"selected_option_id"`
	Options  []ucpOption `json:"options"`
}

type ucpMethod struct {
	ID     string     `json:"id"`
	Type   string     `json:"type"`
	Lines  []string   `json:"line_item_ids"`
	Groups []ucpGroup `json:"groups"`
}

// ucpDoc is what is read of a checkout. ID, Link and the address in it are
// never printed, except the link by deal shop link.
type ucpDoc struct {
	ID       string `json:"id"`
	Status   string `json:"status"`
	Currency string `json:"currency"`
	Lines    []struct {
		ID   string `json:"id"`
		Item struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"item"`
		Quantity int64 `json:"quantity"`
	} `json:"line_items"`
	Totals      []ucpAmount  `json:"totals"`
	Messages    []ucpMessage `json:"messages"`
	Link        string       `json:"continue_url"`
	Fulfillment struct {
		Methods []ucpMethod `json:"methods"`
	} `json:"fulfillment"`
	// Order is there once the checkout became one. Page opens it for whoever
	// has the address.
	Order struct {
		ID   string `json:"id"`
		Page string `json:"permalink_url"`
	} `json:"order"`
	Links []struct {
		Type string `json:"type"`
		URL  string `json:"url"`
	} `json:"links"`
}

func readUCPCheckout(said []byte) (*ucpDoc, error) {
	d := &ucpDoc{}
	if json.Unmarshal(said, d) != nil || d.ID == "" || d.Status == "" {
		return nil, errors.New("the shop's checkout cannot be read")
	}
	return d, nil
}

// total is the checkout's grand total; UCP has exactly one.
func (d *ucpDoc) total() (int64, bool) {
	var found []ucpAmount
	for _, t := range d.Totals {
		if t.Type == "total" {
			found = append(found, t)
		}
	}
	if len(found) != 1 || found[0].Amount == nil {
		return 0, false
	}
	return *found[0].Amount, true
}

// delivery is the delivery chosen, by the shop's id of it.
func (d *ucpDoc) delivery() string {
	var ids []string
	for _, m := range d.Fulfillment.Methods {
		for _, g := range m.Groups {
			ids = append(ids, g.Selected)
		}
	}
	return strings.Join(slices.Compact(ids), ", ")
}

// notFinal is why the total cannot be approved yet, "" when it can. A total
// alone does not show it: WooCommerce counts delivery it has not worked out as
// nothing, and says so only by its status (CheckoutMapper.php, 11.4.1), since
// it lists no delivery. Over MCP the delivery itself has to be there.
func (d *ucpDoc) notFinal(w ucpWay) string {
	if _, ok := d.total(); !ok {
		return "the shop gives no single total"
	}
	switch d.Status {
	case ucpEscalation, ucpReady:
	case ucpIncomplete:
		return "the shop still needs something before this checkout is complete" + d.codes()
	default:
		return "the checkout is no longer open"
	}
	if slices.ContainsFunc(d.Messages, func(m ucpMessage) bool { return m.Severity == "recoverable" }) {
		return "the shop asks for a correction first" + d.codes()
	}
	if w.Transport == ucpMCP && len(d.Fulfillment.Methods) == 0 {
		return "the shop does not say how it delivers, so its total may still change"
	}
	for _, m := range d.Fulfillment.Methods {
		if len(m.Groups) == 0 {
			return "the shop has not worked out the delivery yet"
		}
		for _, g := range m.Groups {
			chosen := slices.ContainsFunc(g.Options, func(o ucpOption) bool { return o.ID == g.Selected })
			if len(g.Options) > 0 && !chosen || len(g.Options) == 0 && g.Selected == "" {
				return "no delivery is chosen yet"
			}
		}
	}
	return ""
}

// codes are the shop's own codes of what is missing, when they are plain.
func (d *ucpDoc) codes() string {
	var out []string
	for _, m := range d.Messages {
		if p := m.plain(); m.Type == "error" && p != "" && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return ""
	}
	return ": " + strings.Join(out, ", ")
}

// ucpItemPattern is the item ids that can be compared, exactly as sent, such
// as 10 or gid://shopify/ProductVariant/12345678901.
var ucpItemPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]{0,127}$`)

// compareUCP compares a checkout with the approval, in the five parts of
// compareShop and the delivery, with the item's id in the article number's place. want.sku is
// the approved id.
func compareUCP(d *ucpDoc, want approvedOrder) []shopPart {
	amount, quantity := strconv.FormatInt(want.amount, 10), strconv.FormatInt(want.quantity, 10)
	total := ""
	if n, ok := d.total(); ok {
		total = strconv.FormatInt(n, 10)
	}
	parts := []shopPart{partOf("currency", want.currency, d.Currency, d.Currency == want.currency), partOf("total", amount, total, total == amount)}
	if now := d.delivery(); want.delivery != "" {
		parts = append(parts, partOf("delivery", want.delivery, now, now == want.delivery))
	}
	if len(d.Lines) != 1 {
		lines := ""
		if len(d.Lines) > 0 {
			lines = fmt.Sprintf("%d lines", len(d.Lines))
		}
		return append(parts, partOf("item", want.item, lines, false), partOf("item_id", want.sku, lines, false), partOf("quantity", quantity, lines, false))
	}
	l := d.Lines[0]
	name, count := html.UnescapeString(l.Item.Title), ""
	if l.Quantity != 0 {
		count = strconv.FormatInt(l.Quantity, 10)
	}
	return append(parts,
		partOf("item", want.item, name, plainName(name) == plainName(want.item) && !strings.ContainsAny(name, "<>")),
		partOf("item_id", want.sku, l.Item.ID, l.Item.ID == want.sku && ucpItemPattern.MatchString(l.Item.ID)),
		partOf("quantity", quantity, count, count == quantity))
}

// payLink is the shop's payment link and its host, which may be another than
// the shop's: https, or at a test shop on that shop, and no user in it.
func (d *ucpDoc) payLink(origin string) (link, host string, err error) {
	u, perr := url.Parse(d.Link)
	if d.Link == "" || perr != nil || u.Host == "" || u.User != nil {
		return "", "", errors.New("the shop gave no payment link this tool can hand over")
	}
	at := u.Scheme + "://" + u.Host
	if isTestShop(origin) && at != origin || !isTestShop(origin) && (u.Scheme != "https" || isTestShop(at)) {
		return "", "", errors.New("the shop gave no payment link this tool can hand over")
	}
	return d.Link, u.Host, nil
}
