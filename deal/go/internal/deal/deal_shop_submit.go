// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// The checkout and the order of a test shop whose page offers them as tools
// (actionstate#4376). One approval leads to two submits at most, the second
// only after the shop's review step, an unchanged checkout and a new yes from
// the person, and never after a lost or unclear answer.

const (
	pageScope = "what the page's tool returned to this tool at this time"
	// reviewYesSource is the source of the person's yes at the review step. It is
	// evidence and never an approval.
	reviewYesSource = "review_yes"
	// noOrderSource is the source of the person's word that the shop has no
	// order, which alone closes a payment whose order is not known.
	noOrderSource    = "no_order_word"
	shopDroppedExt   = ".dropped"
	shopPageFile     = "page.json"
	pageLoad         = 10 * time.Second
	watchedWait      = 5 * time.Second
	paymentDataNote  = "not kept: the page's tool returned payment data, which this tool never keeps, seals or prints"
	pageReviewHidden = "The shop's answer holds payment details, which this tool doesn't keep. So it can't record what you would be saying yes to. Please check the order and finish it on the shop's page."
	pageReviewMoved  = "The checkout changed after it was last shown. The item, article number, quantity, currency and total are the same, so something else changed, such as the delivery address. The whole answer as it is now is in %s; the one shown before %s."
	pageYesUnused    = "The yes was not used: it does not name the answer that was shown last."
	pageYesOutdated  = "The yes was not used, since it was for the answer shown before."
	reviewYesLine    = "Your agent recorded your yes after the shop's review step."
	noOrderLine      = "Your agent recorded your word that the shop has no order. That rests on your word, not on an answer of the shop."
)

// What `deal shop submit` answers, beside shopDifferent, shopUnknown and
// shopNotOrdered.
const (
	pagePlaced  = "placed"
	pageReview  = "review"
	pagePersons = "person_finishes"
)

// Why nothing is submitted at a checkout any more.
const (
	pageRecorderStopped = "the browser's recorder stopped"
	pageOtherSubmit     = "another program called " + pageSubmitTool + " in this browser"
	pageSecondTab       = "this browser had a second tab, where a submit could have been missed"
	pageNotHeard        = "the recorder did not note this tool's own read"
	pageUnclear         = "the checkout is at a step this tool cannot order from"
	pageCompleted       = "the checkout is completed"
)

// The recorder's end, as the person is told it.
const (
	recorderStopped = "The browser's recorder stopped, so this tool can no longer tell whether something else ordered at this checkout. It sends no order here and only reads."
	stoppedNoOrder  = " This tool sent no order. Look at the shop's page for an order before you try again."
	stoppedPaid     = " The payment is already recorded as sent, so it stays open until it is clear that no order was placed."
	stoppedAsked    = " This tool had already asked the shop to place the order. The payment stays open until the shop's page or the shop itself shows how it ended. Don't order again before that."
	stoppedMaybe    = " This tool may already have asked the shop to place the order. The payment stays open until the shop's page or the shop itself shows how it ended. Don't order again before that."
)

// pageState is page.json: the one checkout of this folder. ReadOnly never goes
// back to "".
type pageState struct {
	Tab      string `json:"tab"`
	Checkout string `json:"checkout"`
	Run      string `json:"run"`
	Address  string `json:"address"` // whole; never printed
	ReadOnly string `json:"read_only,omitempty"`
	// Done is that an answer showed a completed order, kept or not.
	Done bool `json:"done,omitempty"`
}

// page is the folder's checkout, nil before the first read.
func (h *shopHold) page() (*pageState, error) {
	raw, err := os.ReadFile(filepath.Join(h.dir, shopPageFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	p := &pageState{}
	if err == nil {
		err = json.Unmarshal(raw, p)
	}
	if err != nil || p.Tab == "" || p.Checkout == "" || p.Run == "" || pageOrigin(p.Address) != h.Origin {
		return nil, shopFailed("the folder's %s cannot be read, so it is not known which checkout this purchase is at", shopPageFile)
	}
	return p, nil
}

func (p *pageState) save(ctx context.Context, h *shopHold) error {
	raw, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return writeShopFile(ctx, filepath.Join(h.dir, shopPageFile), raw)
}

func (p *pageState) onlyRead(ctx context.Context, h *shopHold, why string) error {
	if p.ReadOnly != "" {
		return nil
	}
	p.ReadOnly = why
	return p.save(ctx, h)
}

// pageShop refuses any shop but a test shop, before a browser is reached.
func (h *shopHold) pageShop() error {
	if !h.test() {
		return cli.InputError(h.Origin + " is not a test shop, and this tool uses a page's tools at a test shop on this machine only. No browser was reached")
	}
	return nil
}

// shopAttemptOpen refuses a folder whose purchase has ended.
func (s *dealSession) shopAttemptOpen(ctx context.Context, h *shopHold) error {
	if h.Deal == "" {
		return nil
	}
	ds, err := s.root().storeOfDeal(ctx, h.Deal)
	if err != nil {
		return err
	}
	events, err := ds.v1Events(ctx, h.Deal)
	if err != nil {
		return err
	}
	open, closed, _, err := ds.shopPayments(ctx, h.Deal, events)
	if err != nil {
		return err
	}
	if closed && !open {
		return cli.InputError("this folder's payment is closed, and the folder with it: buying again takes a new deal, a new folder (deal shop open) and a new checkout")
	}
	return nil
}

// ucpCheckout is what is read of a page tool's answer, the open UCP checkout
// object.
type ucpCheckout struct {
	ID       string `json:"id"`
	Status   string `json:"status"`
	Currency string `json:"currency"`
	Lines    []struct {
		Item struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"item"`
		Quantity float64 `json:"quantity"`
	} `json:"line_items"`
	Totals []struct {
		Type   string      `json:"type"`
		Amount json.Number `json:"amount"`
	} `json:"totals"`
	Messages []struct {
		Type     string `json:"type"`
		Severity string `json:"severity"`
	} `json:"messages"`
	Order *struct {
		ID string `json:"id"`
	} `json:"order"`
}

// The steps a checkout can be at, as far as a submit depends on them.
const (
	stepReady  = "ready"
	stepReview = "review"
	stepPerson = "person"
	stepBusy   = "in_progress"
	stepDone   = "done"
	stepOther  = "other"
)

// step reads what the checkout asks for. A request for the person's input, or
// one that is not known, comes before a review, in any order.
func (d *ucpCheckout) step() string {
	reviews, others := 0, 0
	for _, m := range d.Messages {
		switch {
		case m.Type == "error" && m.Severity == "requires_buyer_review":
			reviews++
		case (m.Type == "info" || m.Type == "warning") && m.Severity == "":
		default:
			others++
		}
	}
	number := d.Order != nil && d.Order.ID != ""
	switch {
	case d.Status == "completed" && number:
		return stepDone
	case number:
		return stepOther
	case d.Status == "requires_escalation" && reviews > 0 && others == 0:
		return stepReview
	case d.Status == "requires_escalation":
		return stepPerson
	case d.Status == "ready_for_complete" && reviews+others == 0:
		return stepReady
	case d.Status == "ready_for_complete":
		return stepPerson
	case d.Status == "complete_in_progress":
		return stepBusy
	}
	return stepOther
}

// woo is the checkout in the fields compareShop reads. Amounts are in the
// currency's smallest unit by the protocol.
func (d *ucpCheckout) woo() *wooDoc {
	w := &wooDoc{}
	w.Totals.Currency = d.Currency
	if scale, known := dealprofile.MinorUnits(d.Currency); known {
		w.Totals.Decimals = &scale
	}
	totals := 0
	for _, t := range d.Totals {
		if t.Type == "total" {
			totals++
			w.Totals.Price = t.Amount.String()
		}
	}
	if totals != 1 {
		w.Totals.Price = ""
	}
	for _, l := range d.Lines {
		w.Items = append(w.Items, wooLine{Name: l.Item.Title, SKU: l.Item.ID, Quantity: l.Quantity})
	}
	return w
}

// holdsPaymentData is whether an answer has anything in its payment member, or
// card data anywhere, a number's own text included.
func holdsPaymentData(object json.RawMessage) bool {
	members := map[string]json.RawMessage{}
	if json.Unmarshal(object, &members) != nil {
		return true
	}
	for name, v := range members {
		if strings.EqualFold(name, "payment") && jsonSays(v, func(text string) bool { return text != "" }) {
			return true
		}
	}
	return jsonSays(object, holdsCardData)
}

// jsonSays is whether a string, a number or a truth value anywhere in v, or an
// object's name for one, is what is looked for. A number is read as written.
func jsonSays(v json.RawMessage, is func(text string) bool) bool {
	v = bytes.TrimSpace(v)
	switch {
	case len(v) == 0 || string(v) == "null":
		return false
	case v[0] == '{':
		members := map[string]json.RawMessage{}
		if json.Unmarshal(v, &members) != nil {
			return true
		}
		for name, member := range members {
			if jsonSays(member, is) || holdsCardData(name) {
				return true
			}
		}
		return false
	case v[0] == '[':
		var items []json.RawMessage
		if json.Unmarshal(v, &items) != nil {
			return true
		}
		return slices.ContainsFunc(items, func(item json.RawMessage) bool { return jsonSays(item, is) })
	case v[0] == '"':
		var text string
		return json.Unmarshal(v, &text) != nil || is(text)
	}
	return is(string(v))
}

// droppedAnswer is N.dropped: an answer that was not kept, with no digest and
// no value of it.
type droppedAnswer struct {
	N          int       `json:"n"`
	Tool       string    `json:"tool"`
	Origin     string    `json:"origin"`
	ReceivedAt time.Time `json:"received_at"`
	// Step is the check's it was compared with, 0 when there was none yet, and
	// Found how each part came out.
	Step  int64  `json:"step,omitempty"`
	Found string `json:"found,omitempty"`
	// Asked is the request of an answer to reading an order again, without a
	// private part; there is no Tool then.
	Asked string `json:"asked,omitempty"`
}

func (h *shopHold) dropped() ([]droppedAnswer, error) {
	paths, err := filepath.Glob(filepath.Join(h.dir, "*"+shopDroppedExt))
	if err != nil {
		return nil, err
	}
	var out []droppedAnswer
	for _, path := range paths {
		var d droppedAnswer
		raw, err := os.ReadFile(path)
		if err == nil {
			err = json.Unmarshal(raw, &d)
		}
		if err != nil || d.N < 1 {
			return nil, shopFailed("the folder's note of an answer that was not kept cannot be read: %s", filepath.Base(path))
		}
		out = append(out, d)
	}
	slices.SortFunc(out, func(a, b droppedAnswer) int { return a.N - b.N })
	return out, nil
}

func (d droppedAnswer) about() string {
	if d.Asked != "" {
		return fmt.Sprintf("answer %d, not kept: %s, received %s", d.N, d.Asked, d.ReceivedAt.Format(time.RFC3339))
	}
	return pageAbout(d.N, d.Tool, d.Origin, d.ReceivedAt)
}

func (d droppedAnswer) detail() string {
	if d.Asked != "" {
		return "read again after the payment and not kept: it holds payment data"
	}
	if d.Step == 0 {
		return "not compared, there was no approval yet, and not kept: it holds payment data"
	}
	return fmt.Sprintf("compared with the check of step %d and not kept: it holds payment data. %s", d.Step, d.Found)
}

func (d droppedAnswer) sealed(events []sealedEvent) bool {
	return hasEvidence(events, shopCompareSource, d.about(), "")
}

// hasEvidence is whether a step has this source and these words; detail ""
// matches any.
func hasEvidence(events []sealedEvent, source, about, detail string) bool {
	return slices.ContainsFunc(events, func(se sealedEvent) bool {
		e := se.Event.Evidence
		return e != nil && e.Source == source && e.About == about && (detail == "" || e.Detail == detail)
	})
}

// sealDropped seals a record for each answer that was not kept.
func (s *dealSession) sealDropped(ctx context.Context, h *shopHold, events []sealedEvent) ([]sealedEvent, error) {
	dropped, err := h.dropped()
	if err != nil {
		return events, err
	}
	for _, d := range dropped {
		if d.sealed(events) {
			continue
		}
		if events, err = s.sealOwnWords(ctx, h, events, shopCompareSource, d.about(), d.detail()); err != nil {
			return events, err
		}
	}
	return events, nil
}

// sealOwnWords seals a record of this tool's own, which deal note refuses.
func (s *dealSession) sealOwnWords(ctx context.Context, h *shopHold, events []sealedEvent, source, about, detail string) ([]sealedEvent, error) {
	se, err := s.seal(ctx, h.Deal, events, dealEvent{Kind: "evidence", Evidence: &dealEvidence{About: about, Source: source, Detail: detail}})
	if err != nil {
		return events, err
	}
	return append(events, se), nil
}

// withShopWords adds to the buyer's own report what the agent recorded of the
// person's words at a shop: a yes at its review step, which is no approval, and
// that it has no order.
func (v v1ConfirmationSection) withShopWords(events []sealedEvent) v1ConfirmationSection {
	for _, w := range []struct{ source, line string }{{reviewYesSource, reviewYesLine}, {noOrderSource, noOrderLine}} {
		if slices.ContainsFunc(events, func(se sealedEvent) bool {
			return se.Event.Evidence != nil && se.Event.Evidence.Source == w.source
		}) {
			v.Lines = append(slices.Clone(v.Lines), w.line)
		}
	}
	return v
}

// What this tool knows of an order when its payment is to be closed as failed.
type orderKnown int

const (
	orderNone    orderKnown = iota // no order request, or one the shop refused before it could order
	orderUnknown                   // only the person can say
	orderExists
)

// orderOf is what the folder's kept state says of the order for a check. In a
// browser others can order too, before and after anything this tool read, so
// there it is never known that the shop has none.
func (h *shopHold) orderOf(check string) orderKnown {
	p, err := h.page()
	if err != nil {
		return orderUnknown
	}
	if p != nil && p.Done {
		return orderExists
	}
	if known := h.checkoutOrder(check); known != orderNone {
		return known
	}
	known := orderUnknown
	st, err := readShopOrder(filepath.Join(h.dir, "order-"+check+".json"))
	if errors.Is(err, os.ErrNotExist) {
		known = orderNone
	} else if err == nil && st.Page == nil {
		known = h.storeOrder(st.N)
	}
	_, watched := os.Stat(filepath.Join(h.dir, shopWatchFile))
	if known == orderNone && (p != nil || !errors.Is(watched, os.ErrNotExist)) {
		return orderUnknown
	}
	return known
}

// closeFailed is what stands before a payment of an order at a test shop is
// sealed as failed: one whose order the shop has never is, and one whose order is
// not known only on the person's own word, which is sealed first. It runs when
// everything else allows the leg, and not for a leg that is sealed already.
func (s *dealSession) closeFailed(ctx context.Context, in settleIn) error {
	st, err := s.dealStore(ctx)
	if err != nil {
		return err
	}
	send, err := st.SendOf(ctx, in.dealID, in.check)
	if err != nil {
		return err
	}
	known, ours := orderUnknown, false
	if send != nil && send.Reverses == "" {
		h, err := s.shopHoldOfDeal(in.dealID)
		if ours = h != nil; ours {
			known = h.orderOf(in.check)
		} else if err != nil && send.RefType == merchantOrderType { // the folder may be the one that cannot be read
			var ref struct {
				Origin string `json:"origin"`
			}
			_, _, other := s.shopApproved(ctx, in.dealID, in.check, ucpItemCondition) // nil: a checkout of deal shop, at a real shop too
			ours = other == nil || json.Unmarshal(send.RefJSON, &ref) == nil && isTestShop(ref.Origin)
		}
	}
	switch {
	case ours && known == orderExists:
		return cli.InputError("the shop has an order for this payment, so it is not recorded as failed, whatever is said of it. The payment stays open")
	case ours && known == orderUnknown && in.noOrder == "":
		return cli.InputError("it is not known whether the shop has an order for this payment. It is recorded as failed only on the person's own word that the shop has none, given with --no-order. The payment stays open")
	case in.noOrder == "":
		return nil
	case !ours || known == orderNone:
		return cli.InputError("--no-order is only for a payment at a test shop, or one whose payment link was given, when it is not known whether the shop has its order, and that is not so here. Nothing was recorded")
	}
	ds, events, err := s.shopDeal(ctx, in.dealID)
	if err != nil {
		return err
	}
	about := fmt.Sprintf("the person's word that the shop has no order, for the payment on the check of step %d", stepOf(events, in.check))
	if hasEvidence(events, noOrderSource, about, in.noOrder) {
		return nil
	}
	_, err = ds.seal(ctx, in.dealID, events, dealEvent{Kind: "evidence", Evidence: &dealEvidence{About: about, Source: noOrderSource, Detail: in.noOrder}})
	return err
}

// pageSubmits is the part of order-CHECK.json a page's submits add. Sent is
// written before each call.
type pageSubmits struct {
	Sent  int      `json:"sent"`
	Read  string   `json:"read"`  // the browser's id of the read each submit rests on
	Calls []string `json:"calls"` // the browser's ids of our submits
	// Was is what the last submit's answer came to, "" while there is none.
	Was string `json:"was,omitempty"`
	// Review is the digest of the kept review answer the person was shown.
	Review string `json:"review,omitempty"`
	// Shown is the digest and the number of the last review answer that was
	// printed. It stays while Review is empty.
	Shown       string `json:"shown,omitempty"`
	ShownAnswer int    `json:"shown_answer,omitempty"`
}

const (
	wasReview  = "review"
	wasChanged = "review_changed" // at review, and not what was approved
	wasHidden  = "review_hidden"  // at review, and not kept
	wasOther   = "other"
)

// pageOrders are the folder's page submits, by check.
func (h *shopHold) pageOrders() (map[string]shopOrderState, error) {
	paths, err := filepath.Glob(filepath.Join(h.dir, "order-*.json"))
	if err != nil {
		return nil, err
	}
	out := map[string]shopOrderState{}
	for _, path := range paths {
		st, err := readShopOrder(path)
		if err != nil {
			return nil, err
		}
		if st.Page != nil {
			out[strings.TrimSuffix(strings.TrimPrefix(filepath.Base(path), "order-"), ".json")] = st
		}
	}
	return out, nil
}

// pageRun is one `deal shop page` or `deal shop submit`.
type pageRun struct {
	b     *shopBuy
	h     *shopHold
	ds    *dealSession // nil while the folder is tied to no deal
	state *pageState   // nil before the first read
	// order is what this checkout's submits came to, nil before the first.
	order *shopOrderState
	link  *pageLink
	// reviewed is the digest of the answer the person's yes names.
	reviewed string
	// stopped is that the recorder is gone or is another run's, and gone that
	// the browser does not answer.
	stopped, gone bool
}

// pageSeen is one answer of the page's tools, taken in.
type pageSeen struct {
	n      int
	call   string
	doc    *ucpCheckout
	step   string
	parts  []shopPart // nil without a check
	kept   *shopAnswer
	digest string
	url    string
}

// openPageRun connects to the checkout's tab. When the recorder has ended the
// run goes on for reading, and when the browser is gone too without a link.
func openPageRun(ctx context.Context, b *shopBuy, tab string) (*pageRun, error) {
	h := b.h
	if err := h.pageShop(); err != nil {
		return nil, err
	}
	r := &pageRun{b: b, h: h, ds: b.s}
	var err error
	if r.state, err = h.page(); err != nil {
		return nil, err
	}
	orders, err := h.pageOrders()
	if err != nil {
		return nil, err
	}
	for check, st := range orders { // a folder has one at most
		if b.check != check {
			return nil, cli.InputError("this folder's checkout was submitted for another check already. No order was sent now")
		}
		r.order = &st
	}
	w, werr := h.watched()
	r.stopped = werr != nil || h.free(shopWatchLock) || r.state != nil && w.run != r.state.Run
	if r.state == nil && r.stopped {
		return nil, cli.InputError("nothing was read or sent: no browser of this folder is running with its recorder, which is what deal shop browser --hold " + h.id + " does until it is closed")
	}
	if r.state != nil && r.stopped {
		if err := r.state.onlyRead(ctx, h, pageRecorderStopped); err != nil {
			return nil, err
		}
	}
	pinned := ""
	if r.state != nil {
		pinned = r.state.Tab
	}
	r.link, err = h.linkPage(ctx, tab, pinned)
	if errors.Is(err, errBrowserLost) && r.state != nil {
		r.gone, r.stopped = true, true
		return r, r.state.onlyRead(ctx, h, pageRecorderStopped)
	}
	return r, r.unknownYet(err)
}

// unknownYet puts before a stopped tab's error what the person must know first:
// that an earlier submit may have reached the shop, or that its page showed an
// order.
func (r *pageRun) unknownYet(err error) error {
	why := tabCrashed
	if errors.Is(err, errTabSilent) {
		why = tabSilent
	} else if !errors.Is(err, errTabCrashed) {
		return err
	}
	first := "it is not known whether the shop has an order"
	switch {
	case r.state != nil && r.state.Done:
		first = "the shop's page showed a completed order"
	case r.order == nil || r.order.Page.Was != "" && r.order.Page.Was != wasOther:
		return err
	}
	return shopFailed("%s, and now %s. Never order again for it. To look again, %s", first, why, tabReload)
}

func (r *pageRun) close() {
	if r.link != nil {
		r.link.close()
	}
}

// read asks the page's own tool for the checkout. A page that moves on
// meanwhile, as to the receipt after an order, is asked again: a read changes
// nothing at the shop. When that gives no answer either, the first read stays
// one without an answer.
func (r *pageRun) read(ctx context.Context) (*pageSeen, error) {
	if r.gone {
		return nil, errBrowserLost
	}
	t, err := r.link.find(pageReadTool, pageLoad)
	if err != nil {
		return nil, err
	}
	a, sent, err := r.link.invoke(t)
	if errors.Is(err, errPageLeft) {
		until := time.Now().Add(debugAnswer)
		r.link.conn.limit = until
		for errors.Is(err, errPageLeft) && time.Now().Before(until) {
			if t, err = r.link.find(pageReadTool, pageLoad); err == nil {
				a, _, err = r.link.invoke(t)
			}
		}
		r.link.conn.limit = time.Time{}
		if errors.Is(err, errBrowserLost) && !time.Now().Before(until) {
			err = errPageLeft // the wait ended here, not the connection
		}
	}
	if err != nil {
		if sent {
			err = errors.Join(err, r.unread(ctx))
		}
		return nil, err
	}
	return r.take(ctx, a, r.link.lastCall, 0)
}

// take keeps an answer under number n (0: the next one), or notes that it was
// not kept, and seals it when the folder is tied. An answer about another
// checkout is refused.
func (r *pageRun) take(ctx context.Context, a *pageAnswer, call string, n int) (*pageSeen, error) {
	w, err := a.held()
	if err != nil {
		return nil, errors.Join(err, r.unread(ctx))
	}
	got := &pageSeen{call: call, doc: &ucpCheckout{}, digest: w.Digest, url: a.URL}
	if json.Unmarshal(a.Object, got.doc) != nil || got.doc.ID == "" || got.doc.Status == "" || holdsCardData(got.doc.ID) {
		return nil, errors.Join(shopFailed("the answer of %s does not read as a checkout, and was not kept", a.Tool), r.unread(ctx))
	}
	got.step = got.doc.step()
	if err := r.pin(ctx, got.doc.ID, a.URL, r.unexpected(got.step, n > 0)); err != nil {
		return nil, err
	}
	if got.n = n; n == 0 {
		if got.n, err = r.h.nextNumber(); err != nil {
			return nil, err
		}
	}
	if r.b.check != "" {
		got.parts = compareShop(got.doc.woo(), r.b.want)
	}
	hidden := holdsPaymentData(a.Object)
	if n == 0 && r.order != nil && got.step == stepReview && (hidden || !got.same()) {
		// No later run may take a yes to this review, whatever stops this one.
		was := wasChanged
		if hidden {
			was = wasHidden
		}
		if err := r.setOrder(ctx, func(p *pageSubmits) { p.Was = was }); err != nil {
			return nil, err
		}
	}
	at := a.ReceivedAt.Truncate(time.Second)
	origin := r.h.Origin
	if hidden {
		d := droppedAnswer{N: got.n, Tool: a.Tool, Origin: origin, ReceivedAt: at}
		if got.parts != nil {
			d.Step, d.Found = r.b.step, foundWords(got.parts)
		}
		raw, err := json.Marshal(d)
		if err != nil {
			return nil, err
		}
		if err := writeShopFile(ctx, filepath.Join(r.h.dir, fmt.Sprintf("%d%s", got.n, shopDroppedExt)), raw); err != nil {
			return nil, err
		}
		for i := range got.parts {
			got.parts[i].Shop = ""
		}
		shopSeamsOf(ctx).stop("answer dropped")
	} else {
		got.kept = &shopAnswer{N: got.n, Own: true, Type: shopTypePageTool, Address: origin, ReceivedAt: at, ContentType: "application/json", Length: len(a.Object),
			SHA256: digestBytesHex(a.Object), Tool: a.Tool, Page: a.URL, body: a.Object}
		if err := r.h.keep(ctx, got.kept); err != nil {
			return nil, err
		}
		shopSeamsOf(ctx).stop("answer kept")
	}
	if r.ds != nil {
		r.b.events, _, err = r.ds.sealShopAnswers(ctx, r.h, r.b.events)
	}
	return got, err
}

// unread ends the submits at this folder's checkout after an answer that did not
// come or is none. Before the first good read there is no checkout to end.
func (r *pageRun) unread(ctx context.Context) error {
	if r.state == nil {
		return nil
	}
	return r.state.onlyRead(ctx, r.h, pageUnclear)
}

// errOtherCheckout is that the tab shows another checkout than the folder's.
var errOtherCheckout = shopFailed("the tab shows another checkout than this folder's, so this purchase's could not be read. That answer was not kept")

// unexpected is why a checkout at this step is only read from now on, "" when
// it may be submitted. Before the first submit that is a ready one, and after
// it one at the review its own answer named.
func (r *pageRun) unexpected(step string, ours bool) string {
	switch {
	case step == stepDone:
		return pageCompleted
	case r.order == nil && step == stepReady:
		return ""
	case r.order != nil && r.order.Page.Sent == 1 && step == stepReview && (ours || r.order.Page.Was != "" && r.order.Page.Was != wasOther):
		return ""
	}
	return pageUnclear
}

// setOrder changes the state of the submits and writes it.
func (r *pageRun) setOrder(ctx context.Context, change func(p *pageSubmits)) error {
	page := *r.order.Page
	change(&page)
	next := shopOrderState{N: r.order.N, Page: &page}
	raw, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if err := writeShopFile(ctx, r.orderPath(), raw); err != nil {
		return err
	}
	r.order = &next
	return nil
}

// pin fixes the tab and the checkout at the first read, and afterwards refuses
// another checkout. Another tab is good for reading alone. why, when it is not
// "", ends the submits in the same write, which also notes a completed order.
func (r *pageRun) pin(ctx context.Context, checkout, address, why string) error {
	done := why == pageCompleted
	if r.state == nil {
		w, err := r.h.watched()
		if err != nil {
			return err
		}
		r.state = &pageState{Tab: r.link.id, Checkout: checkout, Run: w.run, Address: address, ReadOnly: why, Done: done}
		return r.state.save(ctx, r.h)
	}
	if checkout != r.state.Checkout {
		return errors.Join(errOtherCheckout, r.state.onlyRead(ctx, r.h, "the tab showed another checkout"))
	}
	before := *r.state
	if r.link.id != r.state.Tab {
		r.state.Tab, why = r.link.id, cmp.Or(why, pageSecondTab)
	}
	r.state.ReadOnly = cmp.Or(r.state.ReadOnly, why)
	r.state.Done = r.state.Done || done
	r.state.Address = address
	if *r.state == before {
		return nil
	}
	return r.state.save(ctx, r.h)
}

// guard looks for every reason not to submit, and keeps the first it finds for
// good. read is the browser's id of the read a submit would rest on: once the
// recorder has noted it, it has noted all that was called in the tab before.
func (r *pageRun) guard(ctx context.Context, read string) error {
	why := r.link.tab.readOnly
	ours := []string{}
	if r.order != nil {
		ours = r.order.Page.Calls
	}
	for until := time.Now().Add(watchedWait); why == ""; {
		w, err := r.h.watched()
		if err != nil || r.h.free(shopWatchLock) || w.run != r.state.Run {
			why, r.stopped = pageRecorderStopped, true
			break
		}
		if len(w.tabs) != 1 || w.tabs[0] != r.link.id {
			why = pageSecondTab
			break
		}
		heard := false
		for _, c := range w.calls {
			heard = heard || c.Call == read
			if c.Tool != pageReadTool && !slices.Contains(ours, c.Call) {
				why = pageOtherSubmit
			}
		}
		if heard {
			break
		}
		if time.Now().After(until) {
			why = pageNotHeard
		}
		time.Sleep(20 * time.Millisecond)
	}
	if why == "" {
		return nil
	}
	if r.state.ReadOnly == pageUnclear { // this says why it is there
		r.state.ReadOnly = why
		return r.state.save(ctx, r.h)
	}
	return r.state.onlyRead(ctx, r.h, why)
}

// paymentOpen is whether a payment of the deal is recorded as sent and not
// closed.
func (r *pageRun) paymentOpen(ctx context.Context) (bool, error) {
	if r.ds == nil {
		return false, nil
	}
	open, _, _, err := r.ds.shopPayments(ctx, r.h.Deal, r.b.events)
	return open, err
}

// note is what the person is told when the recorder has ended.
func (r *pageRun) note(ctx context.Context, done bool) (string, error) {
	if !r.stopped && (r.state == nil || r.state.ReadOnly != pageRecorderStopped) {
		return "", nil
	}
	say := recorderStopped
	if !done {
		switch {
		case r.order == nil:
			say += stoppedNoOrder
			open, err := r.paymentOpen(ctx)
			if err != nil {
				return "", err
			}
			if open {
				say += stoppedPaid
			}
		case r.order.Page.Was == "":
			say += stoppedMaybe
		default:
			say += stoppedAsked
		}
	}
	if r.gone {
		say += " The browser is closed too. To read the checkout again, start deal shop browser --hold " + r.h.id + " with --chrome, and then run this command again."
	}
	return say, nil
}

// pageOutcome is what deal shop page and deal shop submit print. It holds no
// address of a page, and nothing of an answer that was not kept.
type pageOutcome struct {
	Result      string     `json:"result,omitempty"`
	DealID      string     `json:"deal_id,omitempty"`
	Hold        string     `json:"hold"`
	TestShop    bool       `json:"test_shop"`
	Check       string     `json:"check,omitempty"`
	Scope       string     `json:"scope"`
	Answer      int        `json:"answer,omitempty"`
	File        string     `json:"file,omitempty"`
	Sealed      bool       `json:"sealed"`
	Step        string     `json:"step,omitempty"`
	Items       []pageItem `json:"items,omitempty"`
	TotalMinor  string     `json:"total_minor,omitempty"`
	Currency    string     `json:"currency,omitempty"`
	OrderNumber string     `json:"order_number,omitempty"`
	Compared    []shopPart `json:"compared,omitempty"`
	PaymentData string     `json:"payment_data,omitempty"`
	ReadOnly    string     `json:"read_only,omitempty"`
	Note        string     `json:"note,omitempty"`
	Next        string     `json:"next"`
	digest      string     // the answer's
}

// pageItem is an item of a page's checkout, which has no id and no price of
// its own there.
type pageItem struct {
	SKU      string  `json:"article_number"`
	Item     string  `json:"item"`
	Quantity float64 `json:"quantity"`
}

func (r *pageRun) outcome(ctx context.Context, result string, got *pageSeen, next string) (*pageOutcome, error) {
	o := &pageOutcome{Result: result, DealID: r.h.Deal, Hold: r.h.id, TestShop: true, Check: r.b.check, Scope: pageScope, Next: next}
	if r.state != nil {
		o.ReadOnly = r.state.ReadOnly
	}
	var err error
	if o.Note, err = r.note(ctx, got != nil && got.step == stepDone); err != nil || got == nil {
		return o, err
	}
	o.Answer, o.Step, o.Compared, o.Sealed, o.digest = got.n, got.step, slices.Clone(got.parts), r.ds != nil, got.digest
	for i := range o.Compared {
		o.Compared[i].Shop = r.shown(o.Compared[i].Shop)
	}
	if got.kept == nil {
		o.PaymentData = paymentDataNote
		return o, nil
	}
	doc := got.doc.woo()
	o.TotalMinor, o.Currency = doc.Totals.Price, r.shown(doc.Totals.Currency)
	for _, l := range doc.Items {
		o.Items = append(o.Items, pageItem{SKU: r.shown(l.SKU), Item: r.shown(l.Name), Quantity: l.Quantity})
	}
	if got.doc.Order != nil {
		o.OrderNumber = r.shown(got.doc.Order.ID)
	}
	o.File, err = r.h.bodyFile(ctx, got.kept)
	return o, err
}

// shown is a value of the shop's as it may be printed: nothing when it repeats
// the page's address or a key in it.
func (r *pageRun) shown(v string) string {
	for line := range strings.Lines(string(pageHeaders(r.state.Address))) {
		_, secret, _ := strings.Cut(strings.TrimSpace(line), ": ")
		if secret != "" && strings.Contains(v, secret) {
			return ""
		}
	}
	return v
}

func foundWords(parts []shopPart) string {
	found := make([]string, len(parts))
	for i, p := range parts {
		found[i] = p.Part + " " + p.Result
	}
	return strings.Join(found, ", ")
}

// same is whether the checkout is what was approved.
func (g *pageSeen) same() bool { return g.parts != nil && shopPartsSame(g.parts) }

// orderSame is the same for a completed order, which may leave its items out.
func (g *pageSeen) orderSame() bool {
	if len(g.doc.Lines) > 0 {
		return g.same()
	}
	return !slices.ContainsFunc(g.parts, func(p shopPart) bool {
		return (p.Part == "currency" || p.Part == "total") && p.Result != "same"
	})
}

func shopPageCmd(ctx context.Context, c *cobra.Command, s *dealSession, _ []string) error {
	h, ds, events, err := shopSession(ctx, c, s)
	if err != nil {
		return err
	}
	if err := h.pageShop(); err != nil {
		return err
	}
	if err := s.shopAttemptOpen(ctx, h); err != nil {
		return err
	}
	b := &shopBuy{s: ds, h: h, events: events}
	check, _ := c.Flags().GetString("check")
	if check == "" { // after a submit the checkout is its check's
		orders, err := h.pageOrders()
		if err != nil {
			return err
		}
		for submitted := range orders {
			check = submitted
		}
	}
	if check != "" {
		if ds == nil {
			return cli.InputError("--check compares with a check of the folder's deal, and this folder is tied to none yet (deal shop seal ties it)")
		}
		if b.check, err = ds.shopCheck(ctx, h.Deal, check); err != nil {
			return err
		}
		if _, b.want, err = ds.shopApproved(ctx, h.Deal, b.check, shopSKUCondition); err != nil {
			return err
		}
		b.step = stepOf(events, b.check)
	}
	tab, _ := c.Flags().GetString("tab")
	r, err := openPageRun(ctx, b, tab)
	if r != nil {
		defer r.close()
	}
	if err != nil {
		return err
	}
	out, err := r.look(ctx)
	if err != nil {
		return err
	}
	if err := cli.Output(c, out); err != nil {
		return err
	}
	if out.Result != "" && out.Result != "same" {
		return cli.ErrPaused
	}
	return nil
}

// look is `deal shop page`: one read, and what it says of going on.
func (r *pageRun) look(ctx context.Context) (*pageOutcome, error) {
	got, err := r.read(ctx)
	if err != nil {
		if !r.gone && !errors.Is(err, errOtherCheckout) {
			return nil, r.unknownYet(err)
		}
		return r.lost(ctx, err)
	}
	if err := r.guard(ctx, got.call); err != nil {
		return nil, err
	}
	switch {
	case got.step == stepDone:
		return r.outcome(ctx, "", got, "the shop shows a completed order. After deal settle --sent, deal shop submit compares it and says how to go on; it sends no order at a completed checkout")
	case r.state.ReadOnly != "":
		return r.outcome(ctx, shopUnknown, got, "nothing is submitted at this checkout any more, only read. Tell the person")
	case r.order != nil && got.same():
		return r.outcome(ctx, "same", got, "the shop asks for a review of the order this tool submitted: deal shop submit says how to go on")
	case r.order != nil:
		return r.outcome(ctx, shopDifferent, got, "the checkout at the shop's review step is not what was approved. Tell the person which part, and not to confirm it on that page: deal shop submit says how to go on")
	case got.parts == nil && got.kept == nil:
		return r.outcome(ctx, "", got, "the checkout was read and not kept. Take item, price and article number from the shop's page")
	case got.parts == nil:
		return r.outcome(ctx, "", got, "in the offer and in the pay check, give item, quantity and currency as printed, the total as the amount, and the article number as terms.conditions."+shopSKUCondition)
	case got.same():
		return r.outcome(ctx, "same", got, "the checkout is what was approved: run deal settle --sent, then deal shop submit")
	}
	return r.outcome(ctx, shopDifferent, got, "the checkout is not what was approved. Tell the person which part")
}

func stepOf(events []sealedEvent, check string) int64 {
	i := slices.IndexFunc(events, func(se sealedEvent) bool { return se.Digest == check && se.Event.Snapshot != nil })
	if i < 0 {
		return 0
	}
	return events[i].Event.N
}

func shopSubmit(ctx context.Context, c *cobra.Command, s *dealSession, _ []string) error {
	h, ds, events, err := shopSession(ctx, c, s)
	if err != nil {
		return err
	}
	if err := h.pageShop(); err != nil {
		return err
	}
	if ds == nil {
		return cli.InputError("no order was sent: this folder is tied to no deal yet (deal shop seal ties it)")
	}
	if err := ds.refuseSalesShop(ctx, h.Deal); err != nil {
		return err
	}
	yes, _ := c.Flags().GetString("yes")
	if c.Flags().Changed("yes") && strings.TrimSpace(yes) == "" {
		return cli.InputError("--yes is the person's own words at the shop's review step")
	}
	review, _ := c.Flags().GetInt("review")
	if (yes != "") != (review > 0) {
		return cli.InputError("--yes and --review go together: the person's words, and the number of the answer they were shown")
	}
	b := &shopBuy{s: ds, h: h, events: events}
	check, _ := c.Flags().GetString("check")
	if b.check, err = ds.shopCheck(ctx, h.Deal, check); err != nil {
		return err
	}
	if err := b.mayOrder(ctx); err != nil {
		return err
	}
	if p, err := h.page(); err != nil {
		return err
	} else if p == nil {
		return cli.InputError("no order was sent: this folder has read no checkout yet (deal shop page reads it)")
	}
	if b.events, _, err = ds.sealShopAnswers(ctx, h, b.events); err != nil {
		return err
	}
	tab, _ := c.Flags().GetString("tab")
	r, err := openPageRun(ctx, b, tab)
	if r != nil {
		defer r.close()
	}
	if err != nil {
		return err
	}
	if review > 0 {
		_, r.reviewed = h.answerDigest(review)
	}
	out, err := r.submit(ctx, yes)
	if err != nil {
		return err
	}
	if out.Result != pageReview {
		err = cli.Output(c, out)
	} else if err = printPaused(c, out); err == nil {
		shopSeamsOf(ctx).stop("review printed")
		// Noted only now: a yes names the answer the person was shown.
		err = r.setOrder(ctx, func(p *pageSubmits) { p.Review, p.Shown, p.ShownAnswer = out.digest, out.digest, out.Answer })
	}
	if err != nil {
		return err
	}
	if out.Result != pagePlaced {
		return cli.ErrPaused
	}
	return nil
}

// printPaused writes the result of a command that ends with cli.ErrPaused, as
// cli.Output and the failure's fields give it together, but at once: what
// cli.Output writes is held until the command has ended, too late to know that
// the person could see it.
func printPaused(c *cobra.Command, out any) error {
	data, err := json.Marshal(out)
	if err != nil {
		return err
	}
	fields := cli.FailureResult(cli.ErrPaused)
	delete(fields, "error") // on stderr, as for every result that is printed
	fields["voice"] = "silent"
	own := map[string]json.RawMessage{}
	if err := json.Unmarshal(data, &own); err != nil {
		return err
	}
	for k, v := range own {
		fields[k] = v
	}
	w := json.NewEncoder(c.OutOrStdout())
	w.SetEscapeHTML(false)
	return w.Encode(fields)
}

func (r *pageRun) orderPath() string {
	return filepath.Join(r.h.dir, "order-"+r.b.check+".json")
}

// submit reads the checkout, submits when everything allows it, and says what
// became of it. It never makes more than one submit.
func (r *pageRun) submit(ctx context.Context, yes string) (*pageOutcome, error) {
	st, err := readShopOrder(r.orderPath())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if st.N > 0 && st.Page == nil {
		return nil, cli.InputError("no order was sent: deal shop order was used on this check already")
	}
	if r.order == nil && yes != "" {
		return nil, cli.InputError("no order was sent: --yes answers the shop's review step, and this check has none")
	}
	got, err := r.read(ctx)
	if err != nil {
		if r.order == nil && !r.gone && !errors.Is(err, errBrowserLost) && !errors.Is(err, errOtherCheckout) {
			return nil, err // nothing was sent, and the page can be read again
		}
		if errors.Is(err, errTabCrashed) && r.state.ReadOnly == "" && r.order != nil && r.order.Page.Was == wasReview {
			return nil, err // nor here: the review and the yes to it stand
		}
		return r.lost(ctx, err)
	}
	return r.decide(ctx, got, yes)
}

// lost is the outcome when the checkout could not be read.
func (r *pageRun) lost(ctx context.Context, why error) (*pageOutcome, error) {
	if err := r.state.onlyRead(ctx, r.h, "the checkout could not be read"); err != nil {
		return nil, err
	}
	next, cause := pageOpenNext, "Cause: "+cli.SafeError(why)+"."
	if errors.Is(why, errTabCrashed) {
		next, cause = pageOpenStart+"To look again, "+tabReload+": it only reads. "+noOrderNext, "The page in the browser stopped working."
	}
	if open, err := r.paymentOpen(ctx); err != nil {
		return nil, err
	} else if !open {
		next = "the checkout could not be read, and nothing is submitted at it any more. Tell the person. No payment is open: buying takes a new deal, a new folder (deal shop open) and a new checkout"
	}
	o, err := r.outcome(ctx, shopUnknown, nil, next)
	if err == nil { // the command ends as paused, so its cause is told here
		o.Note = strings.TrimSpace(o.Note + " " + cause)
	}
	return o, err
}

const (
	pageOpenStart  = "it is not known whether the shop has an order. Tell the person. The payment stays open; never order again for it. "
	pageOpenNext   = pageOpenStart + "This command can be run again: it only reads. " + noOrderNext
	pagePersonNext = "the shop asks for the person on its page. Tell them to look at the order and finish it there. The payment stays open; this command can be run again: it only reads. " + noOrderNext
	// noOrderNext is the one way to close a payment whose order is not known.
	noOrderNext = "It closes without an order only on the person's own word, after they looked at the shop, that it has none (the --no-order flag)"
)

// decide is what a fresh read allows, by what this check has submitted before.
func (r *pageRun) decide(ctx context.Context, got *pageSeen, yes string) (*pageOutcome, error) {
	if err := r.guard(ctx, got.call); err != nil {
		return nil, err
	}
	if got.step == stepDone {
		return r.finish(ctx, got)
	}
	was, blocked := "none", r.state.ReadOnly != ""
	if r.order != nil {
		was = r.order.Page.Was
	}
	settle := "deal settle --deal " + r.h.Deal + " --check " + r.b.check + " --status failed --no-order \"THEIR WORDS\" --rail simulated --out FILE once they have looked at the shop and say it has no order"
	switch {
	case was == wasHidden && got.step == stepReview:
		if err := r.state.onlyRead(ctx, r.h, "the shop's review answer holds payment data"); err != nil {
			return nil, err
		}
		o, err := r.outcome(ctx, pagePersons, got, "tell the person what note says. The payment stays open; this command can be run again: it only reads. "+noOrderNext)
		if err == nil {
			o.Note = strings.TrimSpace(pageReviewHidden + " " + o.Note)
		}
		return o, err
	case !blocked && was == "none" && got.step == stepReady && !got.same():
		return r.outcome(ctx, shopNotOrdered, got, "the checkout is not what was approved, and no order was sent. Tell the person which part. Run "+settle+", close the browser, and start over with a new deal and a new folder")
	case !blocked && was == wasChanged && got.step == stepReview && !got.same():
		return r.outcome(ctx, shopNotOrdered, got, "at its review step the checkout is not what was approved, and the shop shows no order. Tell the person which part, and not to confirm it on that page. Run "+settle+", close the browser, and start over with a new deal and a new folder")
	case !blocked && was == "none" && got.step == stepReady:
		return r.send(ctx, got, "")
	case !blocked && was == wasReview && got.step == stepReview && yes != "" && r.order.Page.Review == got.digest && r.reviewed == got.digest:
		return r.send(ctx, got, yes)
	case !blocked && was == wasReview && got.step == stepReview:
		o, err := r.askReview(ctx, got)
		if err == nil && yes != "" {
			why := pageYesUnused
			if r.order.Page.Shown != got.digest && r.reviewed == r.order.Page.Shown {
				why = pageYesOutdated
			}
			o.Note = strings.TrimSpace(o.Note + " " + why)
		}
		return o, err
	}
	if err := r.state.onlyRead(ctx, r.h, pageUnclear); err != nil {
		return nil, err
	}
	if got.step == stepPerson || got.step == stepReview {
		return r.outcome(ctx, pagePersons, got, pagePersonNext)
	}
	return r.outcome(ctx, shopUnknown, got, pageOpenNext)
}

// askReview is the review as the person is to see it. From here until it is
// printed and noted, no yes is taken, not one to an earlier review either. An
// answer that is not the one last shown says so: its compared parts are equal.
func (r *pageRun) askReview(ctx context.Context, got *pageSeen) (*pageOutcome, error) {
	if err := r.setOrder(ctx, func(p *pageSubmits) { p.Review = "" }); err != nil {
		return nil, err
	}
	o, err := r.outcome(ctx, pageReview, got, fmt.Sprintf("%s --review %d", "the shop asks the person to review the order, and has placed none. Show them compared and what note says, and ask. Only after their yes run deal shop submit --hold "+r.h.id+" --check "+r.b.check+" --yes \"THEIR WORDS\"", got.n))
	if p := r.order.Page; err == nil && p.Shown != "" && p.Shown != got.digest {
		before := "can no longer be read"
		if a, digest := r.h.answerDigest(p.ShownAnswer); digest == p.Shown {
			path, err := r.h.bodyFile(ctx, a)
			if err != nil {
				return nil, err
			}
			before = "is in " + path
		}
		o.Note = strings.TrimSpace(fmt.Sprintf(pageReviewMoved, o.File, before) + " " + o.Note)
	}
	return o, err
}

// answerDigest is a kept answer of the page's tool and its digest, "" when it
// cannot be read.
func (h *shopHold) answerDigest(n int) (*shopAnswer, string) {
	a, err := h.readAnswer(n)
	if err != nil {
		return nil, ""
	}
	w, err := a.held()
	if err != nil {
		return nil, ""
	}
	return a, w.Digest
}

// send makes one submit that rests on the read got. The state is written
// before the call, so whatever stops in between, no later run makes it again.
func (r *pageRun) send(ctx context.Context, got *pageSeen, yes string) (*pageOutcome, error) {
	if yes != "" {
		about := fmt.Sprintf("the person's yes after the shop's review step, for the check of step %d and the checkout answer with digest %s", r.b.step, r.order.Page.Review)
		if !hasEvidence(r.b.events, reviewYesSource, about, yes) {
			var err error
			if r.b.events, err = r.ds.sealOwnWords(ctx, r.h, r.b.events, reviewYesSource, about, yes); err != nil {
				return nil, err
			}
		}
		shopSeamsOf(ctx).stop("yes sealed")
	}
	t, err := r.link.find(pageSubmitTool, pageLoad)
	if err != nil {
		return nil, err
	}
	if r.link.tab.top.URL+r.link.tab.top.Fragment != got.url {
		return nil, errPageMoved
	}
	before, n := r.order, 0
	if n, err = r.h.nextNumber(); err != nil {
		return nil, err
	}
	r.order = &shopOrderState{N: n, Page: &pageSubmits{}}
	if before != nil {
		page := *before.Page
		r.order.Page = &page
	}
	if err := r.setOrder(ctx, func(p *pageSubmits) { p.Sent, p.Read, p.Was = p.Sent+1, got.call, "" }); err != nil {
		return nil, err
	}
	shopSeamsOf(ctx).stop("order state written")
	// Whatever happened in the tab until now is looked at last, right before the
	// call: what this connection heard, then the recorder's notes.
	if err := r.link.settle(); err != nil {
		err = errors.Join(err, r.unsent(ctx, before))
		if errors.Is(err, errTabCrashed) {
			return nil, err
		}
		return r.lost(ctx, err)
	}
	if err := r.guard(ctx, got.call); err != nil {
		return nil, err
	}
	if blocked := r.state.ReadOnly != ""; blocked || !r.link.tab.fresh {
		// The call was not made, and that is certain: the state goes back.
		if err := r.unsent(ctx, before); err != nil {
			return nil, err
		}
		if blocked {
			return r.outcome(ctx, shopUnknown, got, pageOpenNext)
		}
		return nil, errPageMoved
	}
	r.link.afterInvoked = func(id string) error {
		return r.setOrder(ctx, func(p *pageSubmits) { p.Calls = append(slices.Clone(p.Calls), id) })
	}
	a, _, err := r.link.invoke(t)
	r.link.afterInvoked = nil
	var answer *pageSeen
	if err == nil {
		answer, err = r.take(ctx, a, r.link.lastCall, n)
	}
	if err != nil {
		if rerr := r.state.onlyRead(ctx, r.h, "the answer to a submit was lost or unclear"); rerr != nil {
			return nil, rerr
		}
	} else {
		was := wasOther
		if answer.step == stepReview && r.order.Page.Sent == 1 {
			switch {
			case answer.kept == nil:
				was = wasHidden
			case answer.same():
				was = wasReview
			default:
				was = wasChanged
			}
		}
		if err := r.setOrder(ctx, func(p *pageSubmits) { p.Was = was }); err != nil {
			return nil, err
		}
		shopSeamsOf(ctx).stop("submit answered")
		if was == wasReview {
			if err := r.guard(ctx, answer.call); err != nil {
				return nil, err
			}
			if r.state.ReadOnly == "" {
				return r.askReview(ctx, answer)
			}
		}
	}
	// What the shop shows now decides, never the submit's own answer.
	back, err := r.read(ctx)
	if err != nil {
		return r.lost(ctx, err)
	}
	return r.decide(ctx, back, "")
}

// errPageMoved is that the page changed between the read and the submit.
var errPageMoved = shopFailed("the page moved on after the checkout was read. Nothing was sent: run this command again")

// unsent takes back the state of a submit whose call was not made.
func (r *pageRun) unsent(ctx context.Context, before *shopOrderState) error {
	if r.order = before; before == nil {
		return os.Remove(r.orderPath())
	}
	return r.setOrder(ctx, func(*pageSubmits) {})
}

// finish compares a completed order with the approval.
func (r *pageRun) finish(ctx context.Context, got *pageSeen) (*pageOutcome, error) {
	if err := r.state.onlyRead(ctx, r.h, pageCompleted); err != nil {
		return nil, err
	}
	if got.kept != nil {
		about := fmt.Sprintf("answer %d of the page's tool, compared with the check of step %d", got.n, r.b.step)
		if !hasEvidence(r.b.events, shopCompareSource, about, "") {
			var err error
			if r.b.events, err = r.ds.sealOwnWords(ctx, r.h, r.b.events, shopCompareSource, about, foundWords(got.parts)); err != nil {
				return nil, err
			}
		}
	}
	result, next := shopDifferent, "the shop has an order, and what the page's tool returned is not what was approved. Tell the person which part. The payment stays open; do not order again"
	if got.orderSame() {
		number := "" // nothing of an answer that was not kept is printed
		if got.kept != nil {
			number = r.shown(got.doc.Order.ID)
		}
		result, next = pagePlaced, r.b.result(shopPlaced, number, nil).Next
	}
	if r.order == nil {
		next = "this tool sent no order: something else completed this checkout. Tell the person. " + next
	}
	return r.outcome(ctx, result, got, next)
}
