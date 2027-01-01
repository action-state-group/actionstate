// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/net/html"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// Where an address `deal shop fetch` reads came from (actionstate#4565). No
// link is recognised by its name: one that pays, confirms or cancels something
// acts for whoever opens it, so what counts is who gave the address. A read
// carries no cookie of the held cart, whatever the address.

// Where a kept page's address was found, as the deal records it.
const (
	shopFoundFront = "address of the shop's front page"
	shopFoundList  = "address of the shop's product list"
	shopFoundLink  = "address found on a page of this shop, answer "
	shopFoundOn    = "address the shop sent the reader on to"
	shopFoundWords = "address given by the person"
	// shopFoundUCP is the shop's profile and the interface it names. A product
	// link in what a search there answers is a link of this shop.
	shopFoundUCP = "address of the shop's UCP interface"
	// shopFoundStatus opens the order for whoever has it, so it is named by its
	// digest alone, and no link on that page may be read: one can cancel.
	shopFoundStatus = "address of the order's status page, as the shop gave it with the order"
	// shopFoundAsked is one that stands in a filed message. Its path may hold a
	// key, so it is named by its digest alone, as one of shopFoundOn is.
	shopFoundAsked = "address the person gave when asked about it"
	// shopFoundSaid is one read with --yes: no sealed words show that they gave it.
	shopFoundSaid = "address the assistant reports that the person gave"
	// shopFoundAskedOn is where the shop sent the reader on to from there.
	shopFoundAskedOn = shopFoundOn + " from one that was asked about"
	// shopFoundNowhere is a read before the deal. Sealing the answer settles
	// which of shopFoundWords and shopNotInWords it is.
	shopFoundNowhere = "address not found on a page of this shop"
	// shopFoundForm is a read before the deal too: no link has the address, and a
	// form of such a page does.
	shopFoundForm  = "address of a form on a page of this shop, answer "
	shopNotInWords = "address not in the person's words"
)

// shopTypes are the types of the answers deal shop keeps. deal note takes none
// of them, so an object of one is an answer and no paper someone sent.
var shopTypes = []string{shopTypePage, shopTypeCart, shopTypeOrder, shopTypeCheckout, shopTypePageTool}

const (
	shopReadHow = "read without the cart's cookies, "
	shopKeptBy  = "kept by deal shop, "
)

// shopKeptDetail is whether a step's detail, which its record commits to, is
// one deal shop alone writes. An answer sealed before there was one is read as
// any other filed object: a hit there only asks a question.
func shopKeptDetail(kind, detail string) bool {
	if kind == shopTypePage {
		return shopReadDetail.MatchString(detail)
	}
	return shopOwnDetail.MatchString(detail)
}

var (
	shopReadDetail = regexp.MustCompile(`^` + shopReadHow + `(?:` +
		strings.Join([]string{shopFoundFront, shopFoundList, shopFoundLink + "[1-9][0-9]*", shopFoundForm + "[1-9][0-9]*", shopFoundOn, shopFoundAskedOn, shopFoundWords, shopFoundUCP, shopFoundStatus, shopFoundAsked, shopFoundSaid, shopNotInWords}, "|") +
		`), sha256:[0-9a-f]{64}, answer [1-9][0-9]* as (?:no type|[^\s,]+)$`)
	shopOwnDetail = regexp.MustCompile(`^` + shopKeptBy + `answer [1-9][0-9]*$`)
)

// source is how a page was read and where its address was found, the detail of
// the answer's step: the sealed record commits to it, with the answer's number
// and the type its links are read by. The digest is of the full address, whose
// query stands nowhere in the record.
func (a *shopAnswer) source() string {
	switch {
	case a.Found == "" && a.Own:
		return fmt.Sprintf("%sanswer %d", shopKeptBy, a.N)
	case a.Found == "": // kept before this was recorded
		return ""
	}
	return fmt.Sprintf("%s%s, sha256:%s, answer %d as %s", shopReadHow, a.Found, digestBytesHex([]byte(a.Page)), a.N, cli.FirstNonEmpty(a.media(), "no type"))
}

// media is the declared type a page's links are read by.
func (a *shopAnswer) media() string {
	media, _, _ := mime.ParseMediaType(a.ContentType)
	return media
}

// shopAsked is the deal's last step when the person was to be asked about an
// address: only their words after it are an answer.
type shopAsked struct {
	N      int64  `json:"n"`
	Digest string `json:"digest"`
}

const (
	shopAskThem = " Ask the person: give them the link, which they can open themselves. If this tool should read it, they send you the address itself: record those words with `deal note --kind message`, from user, then run this again. A yes without the address doesn't count. Never read the shop's page in another way"
	// shopNoLink is why an address asks after a page was opened from a message.
	shopNoLink = "a page (%s) was opened from a message, such as an order's page, so this may belong to that order and isn't known as a link of the shop itself. If the shop's front page links it, read that page first. When you ask, name that page and say that it came from a message. Opening this address can pay, confirm, change or cancel an order."
	// shopMayBeIt is why one asks in a new folder after a message led to the shop.
	shopMayBeIt = "a message filed in deal %s links to this shop, and no page read in this folder links this address, so it may be what that message leads to, written another way. Opening it can pay, confirm, change or cancel an order. Read the shop's front page first, and follow its links. If that doesn't lead there, ask, and say that it may come from that message."
	shopNotSent = "nothing was sent to the shop: "
	shopNotOn   = "the shop sent the reader on, and nothing was sent to the address it named: "
)

// shopFound says where address was found, or refuses it. ds and events are the
// folder's deal and its verified steps, nil before there is one. An address the
// shop sent the reader on to is recorded as that, whatever else allows it; from
// is how the page that did so was found, "" for the first address.
func (s *dealSession) shopFound(ctx context.Context, h *shopHold, ds *dealSession, events []sealedEvent, address, from string) (string, error) {
	if from == "" {
		return s.shopAllowed(ctx, h, ds, events, address, shopNotSent)
	}
	found, err := s.shopAllowed(ctx, h, ds, events, address, shopNotOn)
	if address != h.Origin+"/" && (fromMessage(from) || fromMessage(found)) {
		return shopFoundAskedOn, err
	}
	return shopFoundOn, err
}

// fromMessage is whether a page found so was opened from a filed message. Its
// links are not counted as links of the shop itself.
func fromMessage(found string) bool {
	return found == shopFoundAsked || found == shopFoundSaid || found == shopFoundAskedOn
}

func (s *dealSession) shopAllowed(ctx context.Context, h *shopHold, ds *dealSession, events []sealedEvent, address, not string) (string, error) {
	kept, _, err := h.answers()
	if err != nil {
		return "", err
	}
	// Once a page was opened from a message here, such as an order's page, links
	// count on the shop's front page and in its lists alone: what else was read
	// may be that order's page again.
	strict, linked, link := "", "", "" // strict and linked name the page that came from a message
	for _, a := range kept {
		if fromMessage(a.Found) {
			strict = fmt.Sprintf("answer %d of this folder, received %s", a.N, a.ReceivedAt.Local().Format("2 January 2006"))
			if a.links(h, address) {
				linked = strict
			}
			continue
		}
		// With a deal, a page counts as the deal's step holds it.
		if ds != nil && !shopSealed(events, a) || !a.links(h, address) {
			continue
		}
		link = shopFoundLink + fmt.Sprint(a.N)
		if a.Page == h.Origin+"/" || h.test() && isProductList(a.Page, h.Origin) || a.Found == shopFoundUCP {
			return link, nil
		}
	}
	papers, err := s.shopPapers(ctx, h, address)
	if err != nil {
		return "", err
	}
	linked = cli.FirstNonEmpty(linked, papers.linked, papers.from(address))
	if link != "" && strict == "" && linked == "" {
		return link, nil
	}
	front := address == h.Origin+"/"
	switch {
	case front && (papers.known || !papers.holds()):
		return shopFoundFront, nil
	case papers.holds():
		found, err := h.askedBack(ctx, ds, events, address, not+papers.why())
		if front && err == nil { // the front page is the shop's own, and no order's
			if found = shopFoundWords; ds == nil {
				found = shopFoundFront
			}
		}
		return found, err
	case not == shopNotOn:
		if papers.from(address) != "" {
			return shopFoundAskedOn, nil
		}
		return shopFoundOn, nil // a link of this shop may lead to what such a page links too: its menu
	case linked != "" || link != "":
		return h.askedBack(ctx, ds, events, address, not+fmt.Sprintf(shopNoLink, cli.FirstNonEmpty(linked, strict)))
	case h.test() && isProductList(address, h.Origin):
		return shopFoundList, nil
	case ds == nil && papers.named != "":
		return h.askedBack(ctx, nil, nil, address, not+fmt.Sprintf(shopMayBeIt, papers.named))
	case ds == nil:
		if i := slices.IndexFunc(kept, func(a *shopAnswer) bool { return strict == "" && a.formGives(h, address) }); i >= 0 {
			return shopFoundForm + fmt.Sprint(kept[i].N), nil
		}
		return shopFoundNowhere, nil
	case h.inWords(events, address):
		return shopFoundWords, nil
	}
	return "", cli.InputError(not + "this address isn't a link on any page this tool read from this shop, and it isn't in the person's words recorded in this deal." + shopAskThem)
}

// askedBack is the answer for an address that stands in a filed paper: the
// person's words count only where they came after they were to be asked. Before
// a deal they come with the command, as no deal can hold them yet.
func (h *shopHold) askedBack(ctx context.Context, ds *dealSession, events []sealedEvent, address, why string) (string, error) {
	key := digestBytesHex([]byte(address))
	asked, ok := h.Asked[key]
	if ds == nil || len(events) == 0 {
		if ok && h.says(h.words, address) {
			return shopFoundSaid, nil
		}
		if h.Asked == nil {
			h.Asked = map[string]shopAsked{}
		}
		h.Asked[key] = shopAsked{}
		if err := h.save(ctx); err != nil {
			return "", err
		}
		return "", cli.InputError(why + " Ask the person: give them the link, which they can open themselves. If this tool should read it, they send you the address itself: run this again with --yes and those words. A yes without the address doesn't count. Never read the shop's page in another way")
	}
	if at := slices.IndexFunc(events, func(se sealedEvent) bool { return se.Event.N == asked.N && se.Digest == asked.Digest }); ok && at >= 0 {
		if h.inWords(events[at+1:], address) {
			return shopFoundAsked, nil
		}
	} else {
		last := events[len(events)-1]
		if h.Asked == nil {
			h.Asked = map[string]shopAsked{}
		}
		h.Asked[key] = shopAsked{N: last.Event.N, Digest: last.Digest}
		if err := h.save(ctx); err != nil {
			return "", err
		}
	}
	return "", cli.InputError(why + shopAskThem)
}

// settleSource says of a page read before the deal whether the person's own
// words up to the step it was tied at gave its address, and keeps that before
// the answer is sealed: a stopped run is finished with the same words.
func (s *dealSession) settleSource(ctx context.Context, h *shopHold, a *shopAnswer) error {
	if a.Found != shopFoundNowhere {
		return nil
	}
	events, err := s.decide(ctx, h.Deal)
	if err != nil {
		return err
	}
	a.Found = shopNotInWords
	if i := slices.IndexFunc(events, func(se sealedEvent) bool { return se.Event.N > h.TiedAt }); i >= 0 {
		events = events[:i]
	}
	if h.inWords(events, a.Page) {
		a.Found = shopFoundWords
	}
	return h.keep(ctx, a)
}

// readsNotGiven is how many addresses of the shop were read that stood neither
// on a page of it nor in the person's words.
func readsNotGiven(events []sealedEvent) (n int) {
	for _, se := range events {
		if e := se.Event.Evidence; se.Event.Kind == "evidence" && e != nil && e.Source == wrappedSource && strings.HasPrefix(e.Detail, shopReadHow+shopNotInWords+", sha256:") {
			n++
		}
	}
	return n
}

// inWords is whether the person's words recorded in events hold address.
func (h *shopHold) inWords(events []sealedEvent, address string) bool {
	return slices.ContainsFunc(events, func(se sealedEvent) bool {
		said := ""
		switch e := se.Event; {
		case e.Kind == "intent" && e.Intent != nil:
			said = e.Intent.Verbatim
		case e.Kind == "message" && e.Message != nil && e.Message.From == "user":
			said = e.Message.Text
		}
		return h.says(said, address)
	})
}

// says is whether the person's words hold address.
func (h *shopHold) says(words, address string) bool {
	return slices.ContainsFunc(addressesIn(words, shopHost(h.Origin), sentenceEnd), func(given string) bool {
		if !strings.Contains(given, "//") {
			given = "https://" + given
		}
		normal, err := h.readAddress(given)
		return err == nil && normal == address
	})
}

func isProductList(address, origin string) bool {
	path, _, _ := strings.Cut(address, "?")
	return path == origin+"/wp-json/wc/store/v1/products"
}

// links is whether address is a link on this page: an href, or an address of
// the shop in the page's JSON. Only a page read without the cart's cookies has
// links that count, so one of a cart or an order never does. What a page opened
// from a message links is compared as what a message holds is: a hit only asks.
func (a *shopAnswer) links(h *shopHold, address string) bool {
	if a.Type != shopTypePage || a.Found == "" || a.Found == shopFoundStatus {
		return false
	}
	base, err := url.Parse(a.Page)
	want, werr := url.Parse(address)
	if err != nil || werr != nil {
		return false
	}
	is := func(ref string) bool {
		u, err := base.Parse(strings.TrimSpace(ref))
		if err != nil {
			return false
		}
		if fromMessage(a.Found) {
			return looseAddress(u) == looseAddress(want)
		}
		normal, err := h.readAddress(u.String())
		return err == nil && normal == address
	}
	inJSON := func(raw []byte) bool {
		if !json.Valid(raw) {
			return false
		}
		// A member's name is no value: name is whether the next token is one.
		var objects []bool
		name := false
		for doc := json.NewDecoder(bytes.NewReader(raw)); ; {
			token, err := doc.Token()
			if err != nil {
				return false
			}
			if mark, ok := token.(json.Delim); ok && (mark == '{' || mark == '[') {
				name = mark == '{'
				objects = append(objects, name)
				continue
			} else if ok {
				objects = objects[:len(objects)-1]
			} else if name {
				name = false
				continue
			}
			name = len(objects) > 0 && objects[len(objects)-1]
			if s, ok := token.(string); ok && (strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "//")) && is(s) {
				return true
			}
		}
	}
	media := a.media()
	if media == "application/json" || strings.HasSuffix(media, "+json") {
		return inJSON(a.body)
	}
	if media != "text/html" && media != "application/xhtml+xml" {
		return false
	}
	page, err := html.ParseWithOptions(bytes.NewReader(a.body), html.ParseOptionEnableScripting(false))
	if err != nil {
		return false
	}
	var refs []string
	based := false
	for n := range page.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		href, has := attribute(n, "href")
		switch n.Data {
		case "base":
			if u, err := base.Parse(strings.TrimSpace(href)); has && !based && err == nil {
				base, based = u, true
			}
		case "a", "area", "link":
			if has {
				refs = append(refs, href)
			}
		case "script":
			if kind, _ := attribute(n, "type"); strings.Contains(kind, "json") && n.FirstChild != nil && inJSON([]byte(n.FirstChild.Data)) {
				return true
			}
		}
	}
	return slices.ContainsFunc(refs, is)
}

// formGives is whether a form of this page that sends by GET asks for address
// with its fields as the page fills them; only a number may be another one. It
// says where an address came from and lets none be read.
func (a *shopAnswer) formGives(h *shopHold, address string) bool {
	if a.Type != shopTypePage || a.Found == "" || a.Found == shopFoundStatus || fromMessage(a.Found) || a.media() != "text/html" {
		return false
	}
	base, err := url.Parse(a.Page)
	want, werr := url.Parse(address)
	page, perr := html.ParseWithOptions(bytes.NewReader(a.body), html.ParseOptionEnableScripting(false))
	if err != nil || werr != nil || perr != nil {
		return false
	}
	if _, err := url.ParseQuery(want.RawQuery); err != nil {
		return false // want.Query would leave that part out
	}
	based := false
	var forms []*html.Node
	for n := range page.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if href, has := attribute(n, "href"); n.Data == "base" && has && !based {
			if u, err := base.Parse(strings.TrimSpace(href)); err == nil {
				base, based = u, true
			}
		}
		_, owned := attribute(n, "form")
		_, off := attribute(n, "disabled")
		if owned || off && n.Data == "fieldset" {
			return false // a part of a form it doesn't stand in, or a group switched off that may hold the form
		}
		if method, _ := attribute(n, "method"); n.Data == "form" && (method == "" || strings.EqualFold(method, "get")) {
			forms = append(forms, n)
		}
	}
	return slices.ContainsFunc(forms, func(form *html.Node) bool {
		action, _ := attribute(form, "action")
		u, err := base.Parse(strings.TrimSpace(action))
		if strings.TrimSpace(action) == "" {
			u, err = url.Parse(a.Page)
		}
		if err != nil || !formAsks(form, want.Query()) {
			return false
		}
		u.RawQuery, u.Fragment = want.RawQuery, ""
		normal, err := h.readAddress(u.String())
		return err == nil && normal == address
	})
}

// formAsks is whether got is what form sends as the page fills it. A form with a
// choice or a text to fill in, a part switched off, or a button that sends it
// another way is none.
func formAsks(form *html.Node, got url.Values) bool {
	for n := range form.Descendants() {
		if slices.ContainsFunc(n.Attr, func(a html.Attribute) bool {
			return slices.Contains([]string{"disabled", "formmethod", "formaction"}, a.Key)
		}) {
			return false
		}
		name, _ := attribute(n, "name")
		if n.Type != html.ElementNode || name == "" {
			continue
		}
		kind, _ := attribute(n, "type")
		value, _ := attribute(n, "value")
		said := got[name]
		switch kind = strings.ToLower(kind); {
		case n.Data == "input" && kind == "hidden" && len(said) > 0 && said[0] == value:
		case n.Data == "input" && kind == "number" && len(said) > 0 && isDigits(said[0]):
		default:
			return false
		}
		if got[name] = said[1:]; len(said) == 1 {
			delete(got, name)
		}
	}
	return len(got) == 0
}

func attribute(n *html.Node, name string) (string, bool) {
	for _, a := range n.Attr {
		if a.Key == name && a.Namespace == "" {
			return a.Val, true
		}
	}
	return "", false
}

// shopPapers is what the papers filed for any deal of the profile say of an
// address.
type shopPapers struct {
	filed, unread string // the deal with such a paper, and one whose papers can't all be read
	// known is that an earlier purchase here names exactly this host as its
	// seller's website.
	known bool
	// opened are the pages opened from a message in any deal, by the digest of
	// their address, and linked is one of them that links this address. Both name
	// the page by its answer, its deal and its day.
	opened map[string]string
	linked string
	// named is the deal with a filed message that links to the shop beyond its
	// front page, or, with no such message found, with such a page of this shop.
	named string
	mail  bool // named is a message's
}

// from names the page at address, also with or without www. or a last slash,
// when it was opened from a message.
func (p shopPapers) from(address string) string {
	at, query := address, ""
	if i := strings.Index(address, "?"); i >= 0 {
		at, query = address[:i], address[i:]
	}
	scheme, rest, _ := strings.Cut(at, "://")
	rest = strings.TrimSuffix(strings.TrimPrefix(rest, "www."), "/")
	for _, www := range []string{"", "www."} {
		for _, end := range []string{"", "/"} {
			if page := p.opened[digestBytesHex([]byte(scheme+"://"+www+rest+end+query))]; page != "" {
				return page
			}
		}
	}
	return ""
}

func (p shopPapers) holds() bool { return p.filed != "" || p.unread != "" }

func (p shopPapers) why() string {
	if p.filed != "" {
		return "this address stands in a message filed in deal " + p.filed + ", and such a link can pay, confirm or cancel something."
	}
	return "the records of deal " + p.unread + " can't all be read, so this address may stand in a message filed there, and such a link can pay, confirm or cancel something."
}

func (s *dealSession) shopPapers(ctx context.Context, h *shopHold, address string) (p shopPapers, err error) {
	p.opened = map[string]string{}
	stores, err := s.profileStores(ctx)
	if err != nil {
		return p, err
	}
	for _, st := range stores {
		if err := st.papersOf(ctx, h, address, &p); err != nil {
			return p, err
		}
	}
	return p, nil
}

// read takes in one step of a deal. leads is whether a text leads to the shop
// beyond its front page.
func (p *shopPapers) read(h *shopHold, address, id string, e dealEvent, leads func(string) bool) {
	if p.filed == "" && paperHolds(e, address) {
		p.filed = id
	}
	if !p.mail && paperSays(e, true, leads) {
		p.named, p.mail = id, true
	}
	if page := pageFromMessage(e); page != nil {
		_, rest, _ := strings.Cut(e.Evidence.Detail, ", sha256:")
		digest, _, _ := strings.Cut(rest, ",")
		answer, _, _ := strings.Cut(e.Evidence.About, ":")
		_, day := shopKeptWhere(e.Evidence)
		p.opened[digest] = answer + " in deal " + id + ", received " + day
		if page.links(h, address) {
			p.linked = p.opened[digest]
		}
		origin, err := url.Parse(page.Page)
		if p.named == "" && (err != nil || bareHost(origin.Host) == bareHost(shopHost(h.Origin))) {
			p.named = id
		}
	}
	if o := e.Open; e.Kind == "open" && o != nil && id != h.Deal && o.Intent.PartyRole != dealRoleSeller {
		at, err := time.Parse(time.RFC3339, e.At)
		site, oerr := shopOrigin("https://" + strings.ToLower(o.Who.Domain))
		p.known = p.known || err == nil && !at.After(h.CreatedAt) && oerr == nil && shopHost(site) == shopHost(h.Origin)
	}
}

// papersOf reads the papers of one store's deals, each x-deal-v1 deal's held to
// its sealed records. It writes nothing.
func (s *dealSession) papersOf(ctx context.Context, h *shopHold, address string, p *shopPapers) error {
	leads := beyondFront(h.Origin)
	read := func(id string, e dealEvent) { p.read(h, address, id, e, leads) }
	older, err := s.index.steps(ctx, stepFilter{Kinds: []string{"open", "evidence", "message"}})
	if err != nil {
		return err
	}
	for _, r := range older {
		var e dealEvent
		if json.Unmarshal([]byte(r.Local), &e) != nil {
			p.unread = r.DealID
			continue
		}
		read(r.DealID, e)
	}
	ids, err := s.v1DealIDs(ctx)
	if err != nil || len(ids) == 0 {
		return err
	}
	journal, err := s.sealedJournal(ctx)
	if err != nil {
		return err
	}
	// One read of the journal serves every deal, and what verifyRead notes of
	// the last deal is not this session's.
	was, named, bad, uncompared := s.journalRead, s.namedRead, s.badRecords, s.uncompared
	defer func() { s.journalRead, s.namedRead, s.badRecords, s.uncompared = was, named, bad, uncompared }()
	s.journalRead = journal
	held := map[string]bool{}
	for _, id := range ids {
		events, _, err := s.verifyRead(ctx, id)
		if err != nil {
			p.unread = id
			continue
		}
		for _, se := range events {
			held[se.Digest] = true
			read(id, se.Event)
		}
	}
	// A paper whose step was deleted is still sealed.
	for digest, r := range journal {
		if (r.recordType == "evidence" || r.recordType == "message") && !held[digest] && p.unread == "" {
			p.unread = r.dealID
		}
	}
	return nil
}

// pageFromMessage is the page a step holds that was opened from a filed message,
// nil where it holds none. The record names the page by
// its shop and a digest, so a link written from the page's own place on is not
// known: it is read from a place so deep that it meets no address of the shop.
func pageFromMessage(e dealEvent) *shopAnswer {
	f := e.Evidence
	if f == nil || f.Wrapped == nil || !shopKeptDetail(f.Wrapped.Type, f.Detail) || !slices.ContainsFunc([]string{shopFoundAsked, shopFoundSaid, shopFoundAskedOn}, func(found string) bool { return strings.HasPrefix(f.Detail, shopReadHow+found+", ") }) {
		return nil
	}
	_, media, _ := strings.Cut(f.Detail, " as ")
	_, rest, _ := strings.Cut(f.About, ": GET ")
	origin, _, _ := strings.Cut(rest, ", HTTP ")
	return &shopAnswer{Type: f.Wrapped.Type, Found: shopFoundAsked, Page: origin + strings.Repeat("/-", 32) + "/", ContentType: media, body: f.Wrapped.Object}
}

// paperHolds is whether what the step filed from someone else holds address,
// also written another way that asks the shop for the same.
func paperHolds(e dealEvent, address string) bool {
	u, err := url.Parse(address)
	if err != nil {
		return true
	}
	want := looseAddress(u)
	return paperSays(e, false, func(text string) bool {
		return slices.ContainsFunc(addressesIn(text, u.Host, sentenceEnd+"*_"), func(given string) bool {
			if _, rest, ok := strings.Cut(given, "//"); ok {
				given = rest
			}
			got, err := url.Parse("https://" + given)
			return err == nil && looseAddress(got) == want
		})
	})
}

// beyondFront is whether a text holds the shop's host with more than its front
// page, also inside another address, as a mail's click counter writes it.
func beyondFront(origin string) func(string) bool {
	at := regexp.MustCompile(`(?:^|[^a-z0-9.-])(?:www\.)?` + regexp.QuoteMeta(bareHost(shopHost(origin))) + `\.?(?::[0-9]+)?[/?#\\][^\s<>"&]*[\p{L}\p{N}%]`)
	plain := strings.NewReplacer("%25", "%", "%3a", ":", "%2f", "/", "%3f", "?", "%23", "#")
	return func(text string) bool {
		text = strings.ToLower(text)
		for range 3 { // one counter's address can stand inside another's
			text = plain.Replace(text)
		}
		return at.MatchString(text)
	}
}

// paperSays is whether a text the step filed from someone else is one. With
// papers, an object of a type only deal shop keeps is none.
func paperSays(e dealEvent, papers bool, in func(text string) bool) bool {
	// Everything the step holds is looked at, also where its kind has no such
	// member: a hit only asks a question.
	if e.Message != nil && e.Message.From == "counterparty" && in(e.Message.Text) {
		return true
	}
	f := e.Evidence
	return f != nil && (f.Email != nil && slices.ContainsFunc(mailTexts(f.Email.Raw), in) ||
		f.Wrapped != nil && !(slices.Contains(shopTypes, f.Wrapped.Type) && (papers || shopKeptDetail(f.Wrapped.Type, f.Detail))) && slices.ContainsFunc(mailTexts(f.Wrapped.Object), in))
}

// looseAddress is one form for the ways to write an address that ask a shop
// for the same page.
func looseAddress(u *url.URL) string {
	query, err := url.QueryUnescape(u.RawQuery)
	if err != nil {
		query = u.RawQuery
	}
	return bareHost(u.Host) + strings.TrimSuffix(u.Path, "/") + "?" + query
}

func bareHost(host string) string {
	host = strings.ToLower(host)
	return strings.TrimPrefix(strings.TrimSuffix(strings.TrimSuffix(host, ":443"), ":80"), "www.")
}

// sentenceEnd is what may close a sentence after an address. In a filed message
// more is taken off, as finding an address there only asks a question.
const sentenceEnd = ".,;:!?)]}'"

// writtenAddress is an address in a text, with its scheme or without one.
var writtenAddress = regexp.MustCompile(`(?i)(?:^|[^a-z0-9.@-])((?:(?:https?:)?//)?([a-z0-9.-]+(?::[0-9]+)?)([/?#][^\s<>"]*)?)`)

// addressesIn are the addresses at host that text writes out, each as written
// and without the punctuation that closes a sentence. One with no scheme
// counts where a path follows the host.
func addressesIn(text, host, closing string) (out []string) {
	for _, m := range writtenAddress.FindAllStringSubmatch(text, -1) {
		given, at, rest := m[1], strings.TrimRight(m[2], "."), m[3]
		if bareHost(at) != bareHost(host) || rest == "" && !strings.Contains(given, "//") {
			continue
		}
		out = append(out, given)
		if cut := strings.TrimRight(given, closing); cut != given {
			out = append(out, cut)
		}
	}
	return out
}

// mailTexts are the texts a message holds where a link can stand: every part
// with its transfer encoding undone, as written and as HTML reads it, and the
// message itself. One that is no message is read as it is.
func mailTexts(raw []byte) (out []string) {
	leaf := func(b []byte) {
		text := string(b)
		out = append(out, text, stripHTML(text))
		page, err := html.ParseWithOptions(bytes.NewReader(b), html.ParseOptionEnableScripting(false))
		if err != nil {
			return
		}
		for n := range page.Descendants() {
			for _, a := range n.Attr {
				out = append(out, strings.NewReplacer("\t", "", "\n", "", "\r", "").Replace(a.Val))
			}
		}
	}
	leaf(raw)
	var walk func(header mail.Header, body io.Reader, depth int)
	walk = func(header mail.Header, body io.Reader, depth int) {
		kind, params, _ := mime.ParseMediaType(header.Get("Content-Type"))
		if strings.HasPrefix(kind, "multipart/") && depth < maxShareDepth {
			parts := multipart.NewReader(body, params["boundary"])
			for {
				part, err := parts.NextRawPart()
				if err != nil {
					return
				}
				walk(mail.Header(part.Header), part, depth+1)
			}
		}
		b := partBytes(header.Get("Content-Transfer-Encoding"), body)
		if strings.HasPrefix(kind, "message/") && depth < maxShareDepth {
			if inner, err := mail.ReadMessage(bytes.NewReader(b)); err == nil {
				walk(inner.Header, inner.Body, depth+1)
			}
		}
		leaf(b)
	}
	if msg, err := mail.ReadMessage(bytes.NewReader(raw)); err == nil {
		walk(msg.Header, msg.Body, 0)
	}
	return out
}
