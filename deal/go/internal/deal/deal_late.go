package deal

import (
	"fmt"
	"strings"
	"time"
)

// A deal is closed when its point of resolution is reached, and evidence
// that arrives later is linked to it rather than holding the deal open:
// the merchant's confirmation an hour later, a shipping notice days later,
// a refund weeks later. Each is a NEW record whose Capsule chains to the
// close with the registered chain.relation `confirms` (non-terminal: it
// records an outcome of the parent, whose state stands) and whose x-deal-v0
// record commits to the close record's digest, so it cannot be reattached
// to another deal. It proves that whoever sealed it held that deal; it does
// not prove the deal expected it. `follows`, used between ordinary steps, is
// ordering only and is never used for a late record. `supersedes`, the
// registered terminal transition, is not emitted: an expiry is computed when
// a receipt is made, never sealed.
//
// When to close, by deal type (SKILL.md says the same):
//   - purchase: at delivery (a parcel), or at payment for something
//     delivered at once;
//   - booking: at confirmation or ticketing (a flight), or after the stay;
//   - rental: when the item is returned;
//   - service: when the work is done.

// dealCarried is an obligation still open when the deal closed, carried by
// the close (`deal close --carry-open-obligations`): a cancel-by date, or a
// due date.
type dealCarried struct {
	Step      int64  `json:"step"`
	CapsuleID string `json:"capsule_id"`
	CancelBy  string `json:"cancel_by,omitempty"`
	DueBy     string `json:"due_by,omitempty"`
}

// finalClose is the index of the deal's final close (a close whose outcome
// is not open), or -1 while the deal is open.
func finalClose(events []sealedEvent) int {
	for i := len(events) - 1; i >= 0; i-- {
		if c := events[i].Event.Close; events[i].Event.Kind == "close" && c != nil && c.Outcome != "open" {
			return i
		}
	}
	return -1
}

// dealFinallyClosed is whether a log has ended: a deal's final close, or a
// sale's sale_close (capsule-cli#271).
func dealFinallyClosed(events []sealedEvent) bool {
	return finalClose(events) >= 0 || saleClosed(events)
}

// saleClosed is whether a sale's log holds its sale_close.
func saleClosed(events []sealedEvent) bool {
	for _, se := range events {
		if se.Event.Kind == "sale_close" {
			return true
		}
	}
	return false
}

// dealOpenListing is an open deal, as `deal deadlines` lists it: closing is
// proposed by the system, so nobody has to remember an open deal.
type dealOpenListing struct {
	DealID        string `json:"deal_id"`
	State         string `json:"state"` // "open"
	OpenedAt      string `json:"opened_at"`
	ExpectCloseBy string `json:"expect_close_by,omitempty"`
	PastExpected  bool   `json:"past_expected"`
	AsOf          string `json:"as_of"`
	Text          string `json:"text"`
}

func openDealListing(events []sealedEvent, now time.Time) *dealOpenListing {
	if dealFinallyClosed(events) {
		return nil
	}
	o := events[0].Event.Open
	asOf := now.UTC().Format("2006-01-02T15:04:05Z")
	l := &dealOpenListing{DealID: events[0].Event.DealID, State: "open", OpenedAt: events[0].Event.At, ExpectCloseBy: o.ExpectCloseBy, AsOf: asOf}
	// An open deal with no merchant email sealed yet is waiting for the
	// merchant's receipt; one that has it is waiting only to be closed.
	l.Text = "Open: waiting for the merchant's confirmation."
	if hasMerchantEmail(events) {
		l.Text = "Open: an email is sealed; no close is sealed on this receipt yet."
	}
	switch {
	case o.ExpectCloseBy == "":
		l.Text += " No close date was expected."
	case now.UTC().Format("2006-01-02") > o.ExpectCloseBy:
		l.PastExpected = true
		l.Text += fmt.Sprintf(" It was expected to close by %s, which has passed (as of %s).", readDate(o.ExpectCloseBy), readDate(asOf))
	default:
		l.Text += fmt.Sprintf(" It is expected to close by %s.", readDate(o.ExpectCloseBy))
	}
	return l
}

// readDayLayout is a date as a reader says it.
const readDayLayout = "Jan 2, 2006"

// readDate is a date as a reader says it ("Oct 17, 2026"), from a
// YYYY-MM-DD date or an RFC 3339 time (its UTC day); anything else as
// written (capsule-cli#341: no ISO dates beside the page's local times).
func readDate(v string) string {
	if t, err := time.Parse("2006-01-02", v); err == nil {
		return t.Format(readDayLayout)
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t.UTC().Format(readDayLayout)
	}
	return v
}

// readInstant is an RFC 3339 time as a reader says it with no zone of their
// own ("Nov 4, 2026, 23:59 UTC": capsule-viewer receipt presentation R6);
// anything else as written.
func readInstant(v string) string {
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t.UTC().Format("Jan 2, 2006, 15:04 UTC")
	}
	return v
}

func hasMerchantEmail(events []sealedEvent) bool {
	for _, se := range events {
		if e := se.Event.Evidence; e != nil && e.Email != nil {
			return true
		}
	}
	return false
}

// lateReceiptLine is what a receipt says about a merchant email sealed after
// the close, set beside what the user approved: it matches, or it differs
// with both amounts. "" when there is no charge in it, or nothing approved
// to set it beside (only a limit is not an approval of an amount).
func lateReceiptLine(events []sealedEvent, i int) string {
	m := events[i].Event.Evidence.Email
	state, err := foldDeal(events[:i])
	if err != nil {
		return ""
	}
	total, totalCurrency := m.total(state.terms.Currency)
	if total == nil {
		return ""
	}
	approved, currency, _, _, limit := approvedAmount(events[:i], state)
	if approved == nil || limit {
		return ""
	}
	shop := shopAt(events, events[i])
	arrived := sentenceStart(emailNamed(m.DKIM, shop))
	if signedByShop(m.DKIM, shop) {
		arrived = "The shop's confirmation"
	}
	line := arrived + " arrived. It matches what you approved."
	sameCurrency := totalCurrency == "" || currency == "" || strings.EqualFold(totalCurrency, currency)
	if !sameCurrency || *total != *approved {
		if signedByShop(m.DKIM, shop) {
			line = fmt.Sprintf("%s arrived. It differs: you approved %s; their confirmation says %s.", arrived, spokenMoney(*approved, currency), spokenMoney(*total, totalCurrency))
		} else {
			line = fmt.Sprintf("%s gives %s. This deal says %s.", sentenceStart(emailNamed(m.DKIM, shop)), spokenMoney(*total, totalCurrency), spokenMoney(*approved, currency))
		}
	}
	return line
}

// dealLifecycle is what a receipt says about where the deal stands: open
// or closed, what was linked after the close, and that more may be linked
// after this receipt was made. It states what the deal holds, never what
// anyone did or failed to do. Anything that depends on today is computed
// when the receipt is made and says so ("as of").
type dealLifecycle struct {
	State    string `json:"state"` // "open", "cancelled" (an authorized cancel, no close yet) or "closed"
	AsOf     string `json:"as_of"`
	Text     string `json:"text"`
	ClosedAt string `json:"closed_at,omitempty"`
	// ClosedDate is the UTC day Text names; a page may swap it for the
	// day ClosedAt falls on in the viewer's zone.
	ClosedDate string           `json:"closed_date,omitempty"`
	Outcome    string           `json:"outcome,omitempty"`
	Later      []dealLateRecord `json:"later"`
	Carried    []dealDeadline   `json:"carried,omitempty"`
	MayChange  string           `json:"may_change"`
	Open       *dealOpenListing `json:"open,omitempty"`
}

// dealLateRecord is one record sealed after the close, linked to it.
type dealLateRecord struct {
	Step      int64  `json:"step"`
	CapsuleID string `json:"capsule_id"`
	At        string `json:"at"`
	Relation  string `json:"relation"` // "confirms"
	Text      string `json:"text"`
}

const dealMayChange = "Records can be linked to this receipt after it was made (a merchant's confirmation, a shipping notice, a refund). This receipt shows those sealed when it was made; to see later ones, make a new report with `capsulectl deal report`."

// authorizedCancelAt is when the latest act was an authorized cancel, or ""
// when the latest act is not one (a later pay reopens the business).
func authorizedCancelAt(events []sealedEvent) string {
	for i := len(events) - 1; i >= 0; i-- {
		if a := events[i].Event.Act; a != nil {
			if a.Action == "cancel" && !a.Unchecked {
				return events[i].Event.At
			}
			return ""
		}
	}
	return ""
}

func buildDealLifecycle(events []sealedEvent, now time.Time) dealLifecycle {
	asOf := now.UTC().Format("2006-01-02T15:04:05Z")
	l := dealLifecycle{AsOf: asOf, Later: []dealLateRecord{}, MayChange: dealMayChange}
	i := finalClose(events)
	if i < 0 {
		l.Open = openDealListing(events, now)
		if l.Open == nil {
			// A closed sale has ended with no deal close; nothing reads a
			// sale's lifecycle today, so this only keeps it from failing.
			l.State = "closed"
			return l
		}
		l.State, l.Text = "open", l.Open.Text
		// An authorized cancel ends the deal's business before any close is
		// sealed: the deal is cancelled, not open.
		if at := authorizedCancelAt(events); at != "" {
			l.State = "cancelled"
			l.Text = "Cancelled: an authorized cancel was sealed at " + at + ". No close is sealed on this receipt yet."
		}
		return l
	}
	c := events[i]
	l.State, l.ClosedAt, l.Outcome = "closed", c.Event.At, c.Event.Close.Outcome
	for j := i + 1; j < len(events); j++ {
		se := events[j]
		if se.Event.Confirms == "" {
			continue
		}
		// A dispute or a ruling is bound to the closed deal like any later record, but it does not
		// confirm the close; the receipt lists the ruling among what was done.
		if e := se.Event.Evidence; e != nil && isDisputeSource(e.Source) {
			continue
		}
		// The line says what the record is; the relation is said beside it
		// ("confirms the close"), so trailLine's own prefix is left off.
		ev := se.Event
		ev.Confirms = ""
		text := trailLine(ev)
		if e := se.Event.Evidence; e != nil && e.Email != nil {
			if line := lateReceiptLine(events, j); line != "" {
				text = line
			}
		}
		l.Later = append(l.Later, dealLateRecord{Step: se.Event.N, CapsuleID: se.CapsuleID, At: se.Event.At, Relation: "confirms", Text: text})
	}
	for _, d := range dealDeadlines(events, now, 2) {
		if d.Carried {
			l.Carried = append(l.Carried, d)
		}
	}
	l.ClosedDate = readDate(c.Event.At)
	l.Text = fmt.Sprintf("Closed on %s (%s).", l.ClosedDate, c.Event.Close.Outcome)
	switch c.Event.Close.Outcome {
	case "completed":
		// What was delivered matched what was agreed, with nothing open.
		l.Text = fmt.Sprintf("Closed on %s: matched, nothing left to match.", l.ClosedDate)
	case "not_selected":
		l.Text = fmt.Sprintf("Closed on %s: not selected; nothing was taken or delivered.", l.ClosedDate)
	case "called_off":
		l.Text = fmt.Sprintf("Closed on %s: you called off this errand; nothing was taken or delivered.", l.ClosedDate)
	}
	switch n := len(l.Later); n {
	case 0:
		l.Text += " No record has been linked to the close yet."
	case 1:
		l.Text += " 1 record sealed after the close is linked to it (it confirms the close)."
	default:
		l.Text += fmt.Sprintf(" %d records sealed after the close are linked to it (each confirms the close).", n)
	}
	if len(l.Carried) > 0 {
		what := "cancel-by date(s)"
		for _, c := range l.Carried {
			if c.DueBy != "" {
				what = "date(s)"
			}
		}
		l.Text += fmt.Sprintf(" %d %s carried at the close; see below.", len(l.Carried), what)
	}
	return l
}
