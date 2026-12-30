package deal

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// What each deal command tells the user (capsule-cli#345): its voice and
// the words, from the profile's wording pack, with values filled from the
// sealed steps. The table of which command speaks how is in the design note
// on #345 and in TestEveryDealCommandSpeaks.

// dealErrorPhase says, for a failed deal command, whether the user's step
// had happened yet: before it (check, intent, approval, a disclosure
// noted before it is sent), after it (it happened outside: act, payment,
// delivery, close, evidence), or neither.
func dealErrorPhase(c *cobra.Command) string {
	switch c.Name() {
	case "check":
		// `deal ruling check` only reads: there is no step of the user's to
		// speak of (evidencebook#1391).
		if c.Parent() != nil && c.Parent().Name() == "ruling" {
			return "other"
		}
		return "before"
	case "close":
		return "after"
	case "note":
		kind, _ := c.Flags().GetString("kind")
		switch kind {
		case "intent", "approval", "disclosure":
			return "before"
		case "act", "evidence", noteKindPaymentReceived, noteKindDelivered:
			return "after"
		}
	}
	return "other"
}

// silent is the narration of a step that is on the record and says nothing.
func silent(cli.Wording) cli.Narration { return cli.Narration{Voice: cli.VoiceSilent} }

// line is a narration of one or more lines.
func line(lines ...string) cli.Narration {
	return cli.Narration{Voice: cli.VoiceLine, Say: cli.Lines(resolveBitcoinLines(lines)...)}
}

// approvalReasonKeys name the line for an answer that was sealed but not
// applied, by the reason the answer carries (judgeApproval,
// judgeLimitsConfirmation).
var approvalReasonKeys = map[string]string{
	approvalAnswered:  "answered",
	approvalChanged:   "changed",
	proposalReplaced:  "replaced",
	proposalConfirmed: "confirmed",
}

// approvalNarration is the line after the user answers: what their answer
// does now, never "you OK'd" for an answer that was not applied.
func approvalNarration(w cli.Wording, a dealApproval, events []sealedEvent, state dealState) cli.Narration {
	if a.Reason != "" {
		key, ok := approvalReasonKeys[a.Reason]
		if !ok {
			key = "other"
		}
		return line(w.Line("say.approval.not_applied."+key, nil))
	}
	// Any answer but proceed takes a yes back. What already went ahead on it
	// is not said to have been stopped (actionstate#2969).
	if a.Choice != "proceed" && a.Choice != "confirm_limits" {
		switch {
		case checkActedOn(events, a.Check), actedSince(events, a.Check):
			if check, _, ok := checkedCard(events, a.Check); ok && check.Event.Check.Action == "pay" {
				return line(w.Line("say.approval.no_after_paid", nil))
			}
			return line(w.Line("say.approval.no_after_done", nil))
		case checkAllowed(events, a.Check):
			return line(w.Line("say.approval.stopped", nil))
		}
	}
	switch a.Choice {
	case "confirm_limits":
		// The limits are said in the currency each was in: the one before
		// this answer, and the one it put in force.
		before, after := state.boundCurrency(), state.boundCurrency()
		if len(events) > 0 {
			if st, err := foldDeal(events[:len(events)-1]); err == nil {
				before = st.boundCurrency()
			}
			if st, err := foldDeal(events); err == nil {
				after = st.boundCurrency()
			}
		}
		return confirmedLimitsLine(w, a.Limits, before, after)
	case "proceed":
		action, amount := "", ""
		if check, _, ok := checkedCard(events, a.Check); ok {
			action = check.Event.Check.Action
			for _, se := range events {
				if se.CapsuleID == check.Event.Check.Snapshot && se.Event.Snapshot != nil && se.Event.Snapshot.AmountMinor != nil {
					amount = spokenMoney(*se.Event.Snapshot.AmountMinor, snapshotCurrency(se.Event.Snapshot, state.terms.Currency))
				}
			}
		}
		if action == "pay" && amount == "" {
			action = "other"
		}
		// A card whose rules were not evaluated is checked again before the
		// money goes, and that run may hold it (evidencebook#2756).
		if check, _, ok := checkedCard(events, a.Check); ok && action == "pay" && check.Event.Check.Rules != nil && check.Event.Check.Rules.Status == "not_evaluated" {
			return line(w.Line("say.approval.proceed.pay.unchecked", cli.V{"amount": amount}))
		}
		if state.open.Intent.PartyRole == dealRoleSeller {
			if text := w.Line("say.approval.proceed."+action+".seller", nil); text != "" {
				return line(text)
			}
		}
		if text := w.Line("say.approval.proceed."+action, cli.V{"amount": amount}); text != "" {
			return line(text)
		}
		return line(w.Line("say.approval.proceed.other", nil))
	case "verify_contact":
		return line(w.Line("say.approval.verify_contact", nil))
	default:
		// After a payment on the record, neither line may say nothing was paid.
		if paid(events) {
			return line(w.Line("say.approval.hold.paid_before", nil))
		}
		if check, _, ok := checkedCard(events, a.Check); ok && check.Event.Check.Action == "pay" && check.Event.Check.Verdict == "pause" {
			return line(w.Line("say.approval.hold.pay", nil))
		}
		return line(w.Line("say.approval.hold", nil))
	}
}

// closingQuestion is the one sentence under a card for a host with no
// buttons (actionstate#4324). It is chosen from the card's options: with no
// "proceed" there is no yes to ask for, and "" is returned.
func closingQuestion(w cli.Wording, snap dealSnapshot, r dealCheckResult, state dealState, card cli.Ask) string {
	offers := func(id string) bool {
		return slices.ContainsFunc(r.Options, func(o dealOption) bool { return o.ID == id })
	}
	if !offers("proceed") {
		return ""
	}
	v, key := cli.V{}, "say.closing.other"
	if snap.Action == "pay" {
		key = "say.closing.pay.no_amount"
		snap = state.withDue(snap, r)
		if amount := buttonAmount(w, state, snap, r); amount != "" {
			key, v["amount"] = "say.closing.pay", amount
			// A card about a bank account asks about that account: its own
			// words are kept.
			if _, about := state.cardAccount(snap, r); about {
				asked := card.Question[strings.LastIndex(card.Question, "\n")+1:]
				if what, ok := strings.CutPrefix(asked, "Pay "); ok {
					key, v["what"] = "say.closing.pay.said", strings.TrimSuffix(what, "?")
				}
			}
		}
	}
	if offers("verify_contact") {
		key, v["phone"] = key+".call", state.legFirst.Phone
	}
	return w.Line(key, v)
}

// boundSaid is a limit or floor in the currency it is in; one whose currency
// was never named is the bare number, as no scale can be read into it.
func boundSaid(w cli.Wording, v int64, currency string) string {
	if currency == "" {
		return w.Line("card.money.unnamed", cli.V{"amount": strconv.FormatInt(v, 10)})
	}
	return spokenMoney(v, currency)
}

// boundSaidMarked is boundSaid with a Lightning amount left for resolveBitcoin.
func boundSaidMarked(w cli.Wording, v int64, currency string) string {
	if currency == "" {
		return boundSaid(w, v, currency)
	}
	return markedMoney(v, currency)
}

// snapshotCurrency is the currency a snapshot's amount is in: its own terms',
// else the deal's.
func snapshotCurrency(snap *dealSnapshot, dealCur string) string {
	if snap != nil && snap.Terms != nil && snap.Terms.Currency != "" {
		return snap.Terms.Currency
	}
	return dealCur
}

// confirmedLimitsLine says what a confirmed change of limits changed: the
// money limit and the lowest price only when they moved, and each action now
// allowed that was not (evidencebook#1068).
func confirmedLimitsLine(w cli.Wording, l *dealLimits, before, currency string) cli.Narration {
	var lines []string
	// An amount in another currency is a change whatever its integer.
	moved := !strings.EqualFold(before, currency)
	if l != nil {
		if n, p := l.New.MaxTotalMinor, l.Previous.MaxTotalMinor; n != nil && (p == nil || moved || *n != *p) {
			lines = append(lines, w.Line("say.approval.confirm_limits", cli.V{"limit": spokenMoney(*n, currency)}))
		}
		if n, p := l.New.MinTotalMinor, l.Previous.MinTotalMinor; n != nil && (p == nil || moved || *n != *p) {
			lines = append(lines, w.Line("say.approval.confirm_limits.floor", cli.V{"floor": spokenMoney(*n, currency)}))
		}
		if actions := newlyAllowed(w, l.Previous, l.New); len(actions) > 0 {
			lines = append(lines, w.Line("say.approval.confirm_limits.permission", cli.V{"action": listWords(actions, "and")}))
		}
	}
	if len(lines) == 0 {
		lines = append(lines, w.Line("say.approval.confirm_limits.other", nil))
	}
	if l != nil && l.listKept {
		lines = append(lines, w.Line("say.approval.confirm_limits.list_kept", nil))
	}
	return line(lines...)
}

// newlyAllowed are the actions after allows that before did not, in the
// card's words. A list that was absent restricted nothing.
func newlyAllowed(w cli.Wording, before, after dealLimitSet) []string {
	var actions []string
	for _, a := range after.Allowed {
		if before.Allowed != nil && !containsString(before.Allowed, a) {
			if word := w.Line("action."+a, nil); word != "" {
				actions = append(actions, word)
			} else {
				actions = append(actions, strings.ReplaceAll(a, "_", " "))
			}
		}
	}
	return actions
}

// intentAsk is the card for an intent note that asks for more than the
// limits in force: no check stands behind it and no button says yes, as
// confirm_limits takes the user's own words.
func intentAsk(w cli.Wording, inForce, proposed dealLimitSet, currency string) cli.Narration {
	// Every change the note asks for is on the card: confirming it applies
	// them all.
	var changes, asks []string
	// The limits' own currencies: the deal's is no stand-in for a limit whose
	// currency was never stated, when the proposal states one.
	from, to := inForce.Currency, proposed.Currency
	if from == "" && to == "" {
		from, to = currency, currency
	}
	if !strings.EqualFold(from, to) {
		// Another currency: each bound is said in its own, and one the note
		// did not give again is asked for, never carried over (#1872).
		// A limit whose currency was never named is said as the bare number:
		// no scale can be read into it.
		was := func(v int64) string { return boundSaidMarked(w, v, from) }
		bound := func(what string, f, p *int64) {
			switch {
			case f == nil:
			case p != nil:
				changes = append(changes, w.Line("card.change.currency", cli.V{"what": what, "from": was(*f), "to": markedMoney(*p, to)}))
			default:
				asks = append(asks, w.Line("card.change.currency_ask", cli.V{"what": what, "currency": to, "from": was(*f)}))
			}
		}
		bound("limit", inForce.MaxTotalMinor, proposed.MaxTotalMinor)
		bound("lowest price", inForce.MinTotalMinor, proposed.MinTotalMinor)
	} else {
		// The bounds are in their own currency, not the deal's.
		if p, f := proposed.MaxTotalMinor, inForce.MaxTotalMinor; p != nil && f != nil && *p > *f {
			changes = append(changes, w.Line("card.change.limit", cli.V{"from": markedMoney(*f, from), "to": markedMoney(*p, from)}))
		}
		if p, f := proposed.MinTotalMinor, inForce.MinTotalMinor; p != nil && f != nil && *p < *f {
			changes = append(changes, w.Line("card.change.floor", cli.V{"from": markedMoney(*f, from), "to": markedMoney(*p, from)}))
		}
	}
	if actions := newlyAllowed(w, inForce, proposed); len(actions) > 0 {
		changes = append(changes, w.Line("card.change.permission", cli.V{"action": listWords(actions, "and")}))
	}
	// What the buyer must be told is a permission and an obligation: each
	// one added or dropped is said (proposedLimits).
	if p, f := proposed.OrderedRepresentations, inForce.OrderedRepresentations; p != nil && f != nil {
		var added, dropped []string
		for _, c := range *p {
			if !containsString(*f, c) {
				added = append(added, classWord(c))
			}
		}
		for _, c := range *f {
			if !containsString(*p, c) {
				dropped = append(dropped, classWord(c))
			}
		}
		if len(added) > 0 {
			changes = append(changes, w.Line("card.change.tell_more", cli.V{"what": listWords(added, "and")}))
		}
		if len(dropped) > 0 {
			changes = append(changes, w.Line("card.change.tell_less", cli.V{"what": listWords(dropped, "and")}))
		}
	}
	if len(changes) == 0 && len(asks) == 0 {
		// More than the limits in force, in no way named above (what the
		// buyer is told, say).
		changes = append(changes, w.Line("card.change.other", nil))
	}
	// An amount the note did not give again is a question of its own, outside
	// the "{changes}?" sentence.
	var parts []string
	if len(changes) > 0 {
		parts = append(parts, w.Line("card.question.changes", cli.V{"changes": capitalize(listWords(changes, "and"))}))
	}
	question := resolveBitcoin(strings.Join(append(parts, asks...), " "))
	ask := cli.Ask{Tag: w.Line("card.tag.ask", nil), Question: question, Reply: "words", HoldSay: w.Line("say.approval.limit_hold", nil),
		Options: []cli.AskOption{{Label: w.Line("card.button.hold", nil), Choice: "hold"}}}
	return cli.Narration{Voice: cli.VoiceAsk, Ask: &ask, Say: cli.AskText(w, ask)}
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// receiptLines are the receipt's chat lines after a payment, a close or a
// report: what was done for how much against the limit, what the user OK'd
// on the way, and that the receipt is saved. No postmark until the page can
// show the same witness (capsule-cli#341).
func receiptLines(w cli.Wording, events []sealedEvent) []string {
	return resolveBitcoinLines(receiptLinesMarked(w, events))
}

// receiptLinesMarked is receiptLines before its Lightning amounts are said in one unit per line.
func receiptLinesMarked(w cli.Wording, events []sealedEvent) []string {
	state, err := foldDeal(events)
	if err != nil {
		return nil
	}
	var lines []string
	item := shortTitle(state.terms.Item)
	// Money as the receipt states it (buildDealMoney): the net paid in the
	// deal's currency. An act in another currency is never added to it, and
	// the limit, in the currency it was set in, is compared only with an
	// amount in that currency.
	if m := buildDealMoney(events, state.terms.Currency); m != nil && m.PaidMinor > 0 {
		amount := markedMoney(m.NetMinor, m.Currency)
		limit := state.intent.MaxTotalMinor
		// The limit is in its own currency, which the paid amount must match.
		boundCur := state.boundCurrency()
		sameCurrency := m.Other == 0 && strings.EqualFold(m.Currency, boundCur)
		switch {
		case item != "" && limit != nil && sameCurrency && m.NetMinor <= *limit:
			lines = append(lines, w.Line("say.receipt.done.within", cli.V{"item": item, "amount": amount, "limit": limitPhrase(markedMoney(*limit, m.Currency), perOrderKind)}))
		case item != "":
			lines = append(lines, w.Line("say.receipt.done", cli.V{"item": item, "amount": amount}))
		default:
			lines = append(lines, w.Line("say.receipt.done.no_item", cli.V{"amount": amount}))
		}
	}
	var what []string
	for _, se := range events {
		a := se.Event.Approval
		if se.Event.Kind != "approval" || a == nil || !a.Proceed || a.Reason != "" || a.Approver == "standing_intent" {
			continue
		}
		key, amount := "say.receipt.what.other", ""
		if check, _, ok := checkedCard(events, a.Check); ok {
			switch check.Event.Check.Action {
			case "pay":
				key = "say.receipt.what.pay"
				for _, se := range events {
					if snap := se.Event.Snapshot; se.CapsuleID == check.Event.Check.Snapshot && snap != nil && snap.AmountMinor != nil {
						amount = markedMoney(*snap.AmountMinor, snapshotCurrency(snap, state.terms.Currency))
					}
				}
				if amount == "" {
					key = "say.receipt.what.pay.no_amount"
				}
			case "share_contact", "share_credentials":
				key = "say.receipt.what.share"
			}
		}
		// Each thing OK'd is said once: two answers that read the same are
		// one phrase.
		if text := w.Line(key, cli.V{"amount": amount}); text != "" && !containsString(what, text) {
			what = append(what, text)
		}
	}
	switch len(what) {
	case 0:
	case 1:
		lines = append(lines, w.Line("say.receipt.approvals.one", cli.V{"what": what[0]}))
	default:
		lines = append(lines, w.Line("say.receipt.approvals.other", cli.V{"count": fmt.Sprint(len(what)), "what": listWords(what, "and")}))
	}
	return append(lines, w.Line("say.receipt.saved", nil))
}

// firstReceiptLines are what the first receipt adds, once: what this one
// covers next to the merchant's (a paid purchase from a merchant with a
// sealed name), and why it is worth keeping, or, for an errand called off,
// that it is a record of what was not done (actionstate-muse#208).
func firstReceiptLines(w cli.Wording, events []sealedEvent) []string {
	state, err := foldDeal(events)
	if err != nil {
		return nil
	}
	if fc := finalClose(events); fc >= 0 {
		if o := events[fc].Event.Close.Outcome; o == "called_off" || o == "not_selected" {
			return []string{w.Line("say.receipt.first.keep.called_off", nil)}
		}
	}
	if dealRole(events) == dealRoleSeller {
		return []string{w.Line("say.receipt.first.keep.sold", nil)}
	}
	var lines []string
	if m := buildDealMoney(events, state.terms.Currency); m != nil && m.PaidMinor > 0 && state.open.Type == "purchase" {
		// Only a sealed name that reads as one: never one from an email or
		// a website field, and never an id or a domain.
		if name := strings.TrimSpace(legWho(events).Name); name != "" && !idLike.MatchString(name) {
			lines = append(lines, w.Line("say.receipt.first.contrast", cli.V{"merchant": name}))
		}
	}
	return append(lines, w.Line("say.receipt.first.keep", nil))
}

// idLike is a name that is an id, a handle or a domain rather than what
// people call a merchant: "sticker_shop_example", "shop@example.com",
// "marketplace.example".
var idLike = regexp.MustCompile(`[_@/]|^[^\s]+\.[A-Za-z]{2,}$`)

// isFirstReceipt is whether the step just sealed (the last of events) is the
// profile's first receipt moment: the deal's only act or final close, and no
// other deal has a buyer's act or a close. It is read from the sealed steps
// alone; nothing records that a receipt was shown. Another deal's close
// counts even when it left the deal open, so the lines are never said twice.
// A seller's acts (an offer, accepting one) are not receipt moments, here or
// in another deal: a seller's first receipt is its thread's close.
func (s *dealSession) isFirstReceipt(ctx context.Context, dealID string, events []sealedEvent) bool {
	seller := dealRole(events) == dealRoleSeller
	if seller && events[len(events)-1].Event.Kind == "act" {
		return false
	}
	n := 0
	for _, se := range events {
		if se.Event.Kind == "act" && !seller {
			n++
		}
		if c := se.Event.Close; se.Event.Kind == "close" && c != nil {
			if _, final := closeKeys[c.Outcome]; final {
				n++
			}
		}
	}
	if n != 1 {
		return false
	}
	others, err := s.profileSteps(ctx, stepFilter{Kinds: []string{"open", "act", "close"}, ExceptDeal: dealID})
	if err != nil {
		return false
	}
	sellers := map[string]bool{}
	for _, st := range others {
		var ev dealEvent
		if st.Kind == "open" && json.Unmarshal([]byte(st.Local), &ev) == nil && ev.Open != nil && ev.Open.Intent.PartyRole == dealRoleSeller {
			sellers[st.DealID] = true
		}
	}
	for _, st := range others {
		if st.Kind == "close" || st.Kind == "act" && !sellers[st.DealID] {
			return false
		}
	}
	return true
}

// nothingDoneLine is a called-off purchase's proof line: the receipt shows
// nothing paid (and nothing shared). `deal close` refuses called_off and
// not_selected on a deal with an act, so only a disclosure can have
// happened. A seller's thread says neither: its payments are evidence
// notes, not acts.
func nothingDoneLine(w cli.Wording, events []sealedEvent) string {
	if dealRole(events) == dealRoleSeller {
		return ""
	}
	for _, se := range events {
		if se.Event.Kind == "disclosure" {
			return w.Line("say.close.nothing_paid", nil)
		}
	}
	return w.Line("say.close.nothing_done", nil)
}

// closeLines are a final close's receipt lines: the outcome, and, when the
// deal was called off, what the receipt shows was not done.
func closeLines(w cli.Wording, key string, events []sealedEvent) []string {
	lines := []string{w.Line(key, nil)}
	if key == "say.close.called_off" {
		lines = append(lines, nothingDoneLine(w, events))
	}
	return lines
}

// listingKeys name a listing's chat line by how the deal ended: its final
// close's outcome, and "open" while it has none.
var listingKeys = map[string]string{"completed": "say.list.deal.bought", "mismatch": "say.list.deal.mismatch", "called_off": "say.list.deal.called_off", "not_selected": "say.list.deal.not_chosen", "open": "say.list.deal.open"}

// listingSay is a listing's line for "show my receipts": the item as the
// deal last agreed it, how it ended, the amount paid when the deal paid it
// in one currency, and the local date it ended (or opened, while open). No
// deal id; a demo says so.
func listingSay(w cli.Wording, l dealListing, events []sealedEvent) string {
	item := ""
	if state, err := foldDeal(events); err == nil {
		item = shortTitle(state.agreed.Item)
	} else if open := events[0].Event.Open; open != nil {
		// A sale's log opens with the sale, not a deal.
		item = shortTitle(open.Terms.Item)
	}
	if item == "" && l.Summary.What != dealNotRecorded {
		item = shortTitle(l.Summary.What)
	}
	if item == "" {
		item = w.Line("say.list.untitled", nil)
	}
	if open := events[0].Event.Open; open != nil && open.Demo {
		item = w.Line("say.list.demo", cli.V{"item": item})
	}
	outcome, date := "open", l.OpenedAt
	if fc := finalClose(events); fc >= 0 {
		outcome, date = events[fc].Event.Close.Outcome, events[fc].Event.At
	}
	vals := cli.V{"item": item, "date": listingDate(date)}
	if l.Kind == "sale" {
		for _, se := range events {
			if se.Event.Kind == "sale_close" {
				vals["date"] = listingDate(se.Event.At)
				return w.Line("say.list.sale.closed", vals)
			}
		}
		return w.Line("say.list.sale", vals)
	}
	key, ok := listingKeys[outcome]
	if !ok {
		return ""
	}
	if outcome == "completed" || outcome == "mismatch" {
		if outcome == "completed" && l.Result == dealResultSold {
			key = "say.list.deal.sold"
		}
		if a := l.Summary.Amount; a != nil && a.Basis == "paid" && a.OtherCurrencyActs == 0 && a.AmountMinor > 0 {
			vals["amount"] = spokenMoney(a.AmountMinor, a.Currency)
		} else {
			key += ".no_amount"
		}
	}
	return w.Line(key, vals)
}

// listingDate is a listing's local date: "Oct 20", with the year when it is
// not this year's.
func listingDate(at string) string {
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return localDate(at)
	}
	t = t.In(time.Local)
	if t.Year() != cli.Clock().In(time.Local).Year() {
		return t.Format("Jan 2, 2006")
	}
	return t.Format("Jan 2")
}

// shortTitle shortens an item's title for a chat line: its first eight
// words, and an ellipsis when it had more.
func shortTitle(title string) string {
	words := strings.Fields(title)
	if len(words) <= 8 {
		return strings.Join(words, " ")
	}
	return strings.Join(words[:8], " ") + "…"
}

// report is a report's narration: its lines, then, when a page was written,
// "View details" and the page to send in its own message, labelled as the
// user's own copy. A narrated page is always that copy: a copy for someone
// else is silent.
func report(w cli.Wording, lines []string, htmlPath string) cli.Narration {
	n := cli.Narration{Voice: cli.VoiceReport}
	if htmlPath != "" {
		lines = append(lines, w.Line("report.view_details", nil))
		n.Attach = &cli.Attach{Path: htmlPath, MediaType: "text/html", Label: w.Line("report.private", nil)}
	}
	n.Say = cli.Lines(resolveBitcoinLines(lines)...)
	return n
}

// writeReceiptPage writes the deal's receipt page (your own copy) to
// htmlPath, as `deal report --html` does, after a step that changes it.
func (s *dealSession) writeReceiptPage(ctx context.Context, events []sealedEvent, htmlPath string) error {
	rep, err := s.dealReportFor(ctx, events)
	if err != nil {
		return err
	}
	b, err := s.dealReportBundle(ctx, events, rep, dealprofile.AudienceKeep, dealVerifyCommand(htmlPath), true, "")
	if err != nil {
		return err
	}
	page, err := dealReportHTML(withPageKeys(ctx, s.p.TrustedCOSEKeys), b, nil, nil, dealVerifyCommand(htmlPath), false)
	if err != nil {
		return err
	}
	return cli.AtomicFile(htmlPath, []byte(page), false)
}

// stepReport is a step's narration (voice: a report, or a line), with its receipt page when htmlPath is
// given. The step is already sealed: a page that fails is said in
// attach_error, never as a failed step.
func (s *dealSession) stepReport(ctx context.Context, out map[string]any, events []sealedEvent, htmlPath, voice string, lines func(cli.Wording) []string) map[string]any {
	written := ""
	if htmlPath != "" {
		if err := s.writeReceiptPage(ctx, events, htmlPath); err != nil {
			out["attach_error"] = cli.SafeError(err)
		} else {
			written = htmlPath
		}
	}
	return cli.Speak(out, s.p, func(w cli.Wording) cli.Narration {
		said := lines(w)
		if _, failed := out["attach_error"]; failed {
			said = append(said, w.Line("report.attach_failed", nil))
		}
		n := report(w, said, written)
		n.Voice = voice
		return n
	})
}

// closeKeys name a close's final-receipt line by its outcome; an open
// outcome (pending) has none: the deal goes on.
var closeKeys = map[string]string{"completed": "say.close.received", "not_selected": "say.close.called_off", "called_off": "say.close.called_off", "mismatch": "say.close.mismatch"}

// emailLines are the lines for a merchant email added to the receipt:
// whose email it is, and whether its signature checks out. A sender is named
// only when a passing signature fits it, and the shop only for a signature of
// its own domain (evidencebook#3588), read from the leg's first contact,
// which a change the agent reports does not move.
func emailLines(w cli.Wording, m *merchantEmail, state dealState, compared []comparedValue) []string {
	if m.DKIM.Result != "pass" || !m.DKIM.Merchant {
		return append([]string{
			w.Line("say.email.added", cli.V{"sender": "an unconfirmed sender"}),
			w.Line("say.verify_email.failed", cli.V{"sender": unconfirmedSender}),
		}, comparedLines(w, compared)...)
	}
	sender := ""
	if signedByShop(m.DKIM, state.legFirst) {
		sender = recipientName(state.legFirst)
	}
	if sender == "" {
		sender = m.DKIM.FromDomain
	}
	return append([]string{
		w.Line("say.email.added", cli.V{"sender": sender}),
		w.Line("say.verify_email.ok", cli.V{"sender": sender, "domain": m.DKIM.signer()}),
	}, comparedLines(w, compared)...)
}

// comparedLines say what of a confirmation was compared with the deal
// (actionstate#3816): what matched, named; each difference; a total checked
// only against the person's limit; and what was not compared. Never that
// everything matches. A duplicate charge or an early charge that was not
// found is not said.
func comparedLines(w cli.Wording, compared []comparedValue) []string {
	var matched, missing, differs []string
	limit := ""
	for _, v := range compared {
		agreed := v.What == "total" || v.What == "quantity"
		switch {
		case v.Result == "differs", v.Result == "not_compared" && v.Detail != "":
			differs = append(differs, v.Detail+".")
		case v.Result == "match":
			matched = append(matched, w.Line("say.compared."+v.What, nil))
		case v.Result == "within_limit":
			limit = w.Line("say.compared.within_limit", nil)
		case v.Result == "not_compared" && agreed:
			missing = append(missing, w.Line("say.compared."+v.What, nil))
		}
	}
	var lines []string
	if len(matched) > 0 {
		lines = append(lines, w.Line("say.compared.matches", cli.V{"what": strings.Join(matched, ", ")}))
	}
	lines = append(lines, differs...)
	if limit != "" {
		lines = append(lines, limit)
	}
	if len(missing) > 0 {
		lines = append(lines, w.Line("say.compared.not", cli.V{"what": strings.Join(missing, ", ")}))
	}
	return lines
}

// unconfirmedSender stands for a From line no passing signature fits.
const unconfirmedSender = "An unconfirmed sender"

// reportSay is `deal report`'s narration: the receipt's lines, and the page
// when one was written.
func reportSay(out map[string]any, p cli.Profile, events []sealedEvent, htmlPath string) map[string]any {
	return cli.Speak(out, p, func(w cli.Wording) cli.Narration {
		lines := receiptLines(w, events)
		for _, se := range events {
			if se.Event.Kind == "close" && se.Event.Close != nil {
				if key, final := closeKeys[se.Event.Close.Outcome]; final {
					lines = append(closeLines(w, key, events), lines...)
				}
			}
		}
		return report(w, lines, htmlPath)
	})
}

// speakFor narrates out with the selected profile's wording, or the
// built-in pack when no profile is selected.
func speakFor(c *cobra.Command, out map[string]any, build func(cli.Wording) cli.Narration) map[string]any {
	return cli.Narrate(out, cli.NarrateWith(c, build))
}

// localDate is a YYYY-MM-DD date as a chat line says it: "Nov 2".
func localDate(date string) string {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		if t, err = time.Parse(time.RFC3339, date); err != nil {
			return date
		}
		t = t.In(time.Local)
	}
	return t.Format("Jan 2")
}

// countersignerName is who countersigned, as the directory names them.
func countersignerName(v dealCountersignView) string {
	for _, e := range v.Entries {
		if e.SignerName != "" {
			return e.SignerName
		}
	}
	return ""
}

// receivedAmount is what a payee's observed leg says arrived, in the asset's
// own units ("450.00 USDC"), or "" when the leg does not say.
func receivedAmount(leg json.RawMessage) string {
	var m struct {
		Received settlementAmount `json:"received"`
	}
	if json.Unmarshal(leg, &m) != nil {
		return ""
	}
	v, ok := m.Received.units()
	if !ok {
		return ""
	}
	text, _ := m.Received.spoken(v)
	return text
}

// receivedMoney is receivedAmount said as the card says money: a USDC amount
// reads "$0.50", rounded half up to whole cents, on both sides of a payment
// (evidencebook#1686, "state money in USD"); any other amount reads as
// receivedAmount does.
func receivedMoney(leg json.RawMessage) string {
	var m struct {
		Received settlementAmount `json:"received"`
	}
	if json.Unmarshal(leg, &m) == nil {
		if v, ok := m.Received.units(); ok {
			if name, _ := m.Received.name(); name == "USDC" {
				if scale, ok := m.Received.scale(); ok {
					cents := new(big.Rat).SetFrac(new(big.Int).Mul(v, big.NewInt(100)), new(big.Int).Exp(big.NewInt(10), big.NewInt(scale), nil))
					cents.Add(cents, big.NewRat(1, 2))
					if c := new(big.Int).Div(cents.Num(), cents.Denom()); c.IsInt64() {
						return spokenMoney(c.Int64(), "USD")
					}
				}
			}
		}
	}
	return receivedAmount(leg)
}

// capitalize starts a sentence with a capital letter.
func capitalize(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	return strings.ToUpper(string(r[0])) + string(r[1:])
}

// countersignLine is a countersignature's line: by whom, when the directory
// names them.
func countersignLine(w cli.Wording, view dealCountersignView) cli.Narration {
	who := countersignerName(view)
	switch {
	case view.Rung == "countersigned" && who != "":
		return line(w.Line("say.countersign.ok", cli.V{"who": who}))
	case view.Rung == "countersigned":
		return line(w.Line("say.countersign.ok.unnamed", nil))
	case who != "":
		return line(w.Line("say.countersign.failed", cli.V{"who": who}))
	}
	return line(w.Line("say.countersign.failed.unnamed", nil))
}

// verifyEmailLine is a merchant email's recheck: whose email (the deal's
// counterparty, else the email's From domain) and whether it checks out.
func verifyEmailLine(w cli.Wording, sender, fromDomain string, ok bool, signedBy string) cli.Narration {
	if ok && signedBy != "" {
		if sender == "" {
			sender = fromDomain
		}
		return line(w.Line("say.verify_email.ok", cli.V{"sender": sender, "domain": signedBy}))
	}
	if sender == "" {
		sender = unconfirmedSender
	}
	return line(w.Line("say.verify_email.failed", cli.V{"sender": sender}))
}

// A deal's amount_minor is in its currency's ISO 4217 minor units, so how
// many decimals it has is the currency's: none for KRW, three for KWD, four
// for CLF (evidencebook#1862, #1863).

// nonTwoDecimalCodes are the currencies whose amounts do not have two
// decimals. A test holds it to dealprofile.MinorUnits.
var nonTwoDecimalCodes = []string{
	"BIF", "CLP", "DJF", "GNF", "ISK", "JPY", "KMF", "KRW", "PYG", "RWF", "UGX", "UYI", "VND", "VUV", "XAF", "XOF", "XPF",
	"BHD", "IQD", "JOD", "KWD", "LYD", "OMR", "TND",
	"CLF", "UYW",
}

// currencyDecimals is how many decimals an amount_minor of currency has: ISO
// 4217's, none for BTC (counted in millisatoshi), and two for a code with none
// known or no code.
func currencyDecimals(currency string) int {
	cur := strings.ToUpper(currency)
	if cur == msatCurrency {
		return 0
	}
	if d, ok := dealprofile.MinorUnits(cur); ok {
		return d
	}
	return 2
}

func pow10(n int) int64 {
	u := int64(1)
	for range n {
		u *= 10
	}
	return u
}

// bareMinor is a non-negative minor amount written with decimals decimals and
// no separators ("1.500").
func bareMinor(minor int64, decimals int) string {
	if decimals == 0 {
		return strconv.FormatInt(minor, 10)
	}
	u := pow10(decimals)
	return fmt.Sprintf("%d.%0*d", minor/u, decimals, minor%u)
}

// readMinor is whole and frac, the digits before and after a decimal mark, as
// minor units of currency. ok is false when they do not fit, or when frac has a
// nonzero digit past the currency's decimals: a stated amount is never changed.
func readMinor(whole, frac, currency string) (int64, bool) {
	d := currencyDecimals(currency)
	if len(frac) > d && strings.Trim(frac[d:], "0") != "" {
		return 0, false
	}
	frac = (frac + strings.Repeat("0", d))[:d]
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || w < 0 {
		return 0, false
	}
	var f int64
	if frac != "" {
		if f, err = strconv.ParseInt(frac, 10, 64); err != nil {
			return 0, false
		}
	}
	u := pow10(d)
	if w > (math.MaxInt64-f)/u {
		return 0, false
	}
	return w*u + f, true
}

// spokenMoney is an amount as a person hears it: thousands separated and
// no cents on a whole amount ("$1,700", "$1.90"). minor is in the
// currency's ISO 4217 minor units, two for a code with none known, and
// millisatoshi for BTC, said in the viewer's words (bitcoinWords). Sealed text keeps formatMoney's form.
func spokenMoney(minor int64, currency string) string {
	cur := strings.ToUpper(currency)
	if cur == msatCurrency {
		return bitcoinWords(big.NewInt(minor))
	}
	sign := ""
	if minor < 0 {
		sign, minor = "-", -minor
	}
	scale := currencyDecimals(cur)
	unit := pow10(scale)
	whole, frac := minor/unit, minor%unit
	digits := fmt.Sprint(whole)
	for i := len(digits) - 3; i > 0; i -= 3 {
		digits = digits[:i] + "," + digits[i:]
	}
	if frac != 0 {
		digits += fmt.Sprintf(".%0*d", scale, frac)
	}
	if sym, ok := currencySymbols[cur]; ok {
		return sign + sym + digits
	}
	if cur == "" {
		return sign + digits
	}
	return sign + digits + " " + cur
}
