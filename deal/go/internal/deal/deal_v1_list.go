package deal

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// v1 deal states in `deal list` (evidencebook#626 B4a). A deal with no own
// book passes deal_versions.state through (offered, offer_received,
// agreeing, declined, cancelled). A deal with a book is settled or open as
// the report computed now says, or not_checkpointed while the book has
// records after its last checkpoint, which a report rests on, or
// record_unmatched.
const (
	v1ListSettled         = "settled"
	v1ListOpen            = "open"
	v1ListNotCheckpointed = "not_checkpointed"
	// v1ListUnmatched is a deal with a received record that is no longer as it
	// was received: neither settled nor open can be said of it.
	v1ListUnmatched = "record_unmatched"
)

// v1DealIDs lists the store's x-deal-v1 deals in id order: none on a store
// with no deal_versions table yet.
func (s *dealSession) v1DealIDs(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT deal_id FROM deal_versions WHERE version=? ORDER BY deal_id`, dealVersionV1)
	if err != nil {
		if strings.Contains(err.Error(), "no such table") {
			return nil, nil
		}
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// v1Listings lists the store's x-deal-v1 deals, in deal id order. It
// writes nothing: a deal's own book is opened only once the shelf shows it
// holds records (Shelf.Open creates a missing log), and its status is a
// keep copy computed now and never sealed. With in set (a --since/--until
// range), only the deals with a record in it are listed, and no state is
// computed for the others. named reads each deal's recorded counterparty
// name, for --json: the plain table shows no summary.
func (s *dealSession) v1Listings(ctx context.Context, p cli.Profile, in *dealListBounds, named bool) ([]dealListing, error) {
	ids, err := s.v1DealIDs(ctx)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, nil
	}
	books, err := s.shelf.Books(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]dealListing, 0, len(ids))
	for _, id := range ids {
		l, ok, err := s.v1ListingOf(ctx, p, id, books, in, named)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, l)
		}
	}
	return out, nil
}

// v1ListingOf is one x-deal-v1 deal's listing: v0's columns (kind deal; the
// opened time is the offer's; the last record time is the own book's last
// record's, or the offer's with no book; the log id is empty with no book),
// and for --json the version, side, role, counterparty key and the offer's
// summary. books are the shelf's logs that hold records. ok is false for a
// deal with no record in in, when in is set; its state is not computed.
func (s *dealSession) v1ListingOf(ctx context.Context, p cli.Profile, dealID string, books []string, in *dealListBounds, named bool) (_ dealListing, ok bool, err error) {
	d, err := s.v1DealOf(ctx, dealID)
	if err != nil {
		return dealListing{}, false, err
	}
	l := dealListing{DealID: dealID, Kind: "deal", Version: dealVersionV1, Side: d.Side, Role: d.Role, CounterpartyKey: d.CounterpartyKey, State: d.State}
	if fp := shortKey(d.CounterpartyKey); fp != "" {
		// The plain line's counterparty column shows the counterparty's
		// key, short (Sherlock2, #733); --json carries it whole.
		l.CounterpartyFingerprint = &fp
	}
	sum := dealSummary{What: dealNotRecorded, Counterparty: dealNotRecorded, Outcome: d.State}
	unmatched := func(err error) bool {
		said := s.unmatchedSays(ctx, d, err)
		if said != "" {
			l.State, sum.Outcome = v1ListUnmatched, v1ListUnmatched
			l.RecordNote = said + " So I can't say where this deal stands."
		}
		return said != ""
	}
	readable := true
	if d.OfferDigest != "" {
		if err := s.offerAsKept(ctx, d.OfferDigest); err != nil {
			if !unmatched(err) {
				return dealListing{}, false, err
			}
			readable = false
		}
	}
	if d.OfferDigest != "" && readable {
		offer, err := s.offerByDigest(ctx, d.OfferDigest)
		if err != nil {
			return dealListing{}, false, err
		}
		if offer != nil {
			l.OpenedAt, l.LastRecordAt = offer.Record.Block.At, offer.Record.Block.At
			l.times = append(l.times, offer.Record.Block.At)
			if of, ok := proposeOf(offer.Record); ok {
				v1OfferSummary(&l, &sum, of)
			}
		}
	}
	var hasBook bool
	if d.OwnLogID != "" && slices.Contains(books, d.OwnLogID) {
		book, err := s.ownBookV1(ctx, d)
		if err == nil {
			err = s.ownAsSealed(ctx, d)
		}
		whole := err == nil
		if !whole {
			if !unmatched(err) {
				return dealListing{}, false, err
			}
			readable = false
		}
		if len(book) > 0 {
			hasBook = true
			l.LogID, l.LastRecordAt = d.OwnLogID, book[len(book)-1].Block.At
			for _, r := range book {
				l.times = append(l.times, r.Block.At)
			}
			// Of a damaged book only its dates are told, so a range still finds the deal.
			if whole {
				legs, err := s.v1OwnLegs(ctx, d, book)
				if err != nil {
					return dealListing{}, false, fmt.Errorf("deal %s: %w", dealID, err)
				}
				l.OwnLegs = &legs
			}
		}
	}
	if in != nil || named {
		if l.local, l.unread, err = s.v1ReadableSteps(ctx, dealID); err != nil {
			return dealListing{}, false, err
		}
		// A check or a disclosure may be in the deal's own steps alone.
		for _, se := range l.local {
			l.times = append(l.times, se.Event.At)
		}
	}
	if in != nil {
		if ok, err = v1InRange(l, *in); err != nil || !ok {
			return dealListing{}, false, err
		}
	}
	if hasBook && readable {
		state, asOf, report, err := s.v1ListState(ctx, d)
		if unmatched(err) {
			state, asOf = v1ListUnmatched, ""
		} else if err != nil {
			// One deal's report failure names the deal, in plain words
			// where they are known (a clock off), as deal report does.
			if plain := v1ReportError(dealID, p, err); plain != err {
				return dealListing{}, false, plain
			}
			return dealListing{}, false, fmt.Errorf("deal %s: %w", dealID, err)
		}
		l.State, sum.Outcome, l.OutcomeAsOf = state, state, asOf
		switch state {
		case v1ListOpen:
			rows := v1OpenRows(report)
			l.OpenStart, l.OpenRows = report.Start.State, &rows
		case v1ListSettled:
			l.SettledNote = v1ListSettledNote
		case v1ListNotCheckpointed:
			l.CheckpointNote = v1CheckpointNote(p)
		}
	}
	if l.State != v1ListSettled {
		if l.PaymentsSent, err = s.paymentsSent(ctx, dealID, false); err != nil {
			return dealListing{}, false, err
		}
	}
	var name string
	if named {
		if name, err = s.v1CounterpartyName(ctx, dealID); err != nil {
			return dealListing{}, false, err
		}
	}
	if name != "" {
		sum.Counterparty = name
	}
	noLayer := false
	if readable {
		if noLayer, err = s.v1NoLayer(ctx, d); err != nil {
			return dealListing{}, false, err
		}
	}
	sum.Text = v1SummaryText(sum, name, l.PaymentRows, noLayer)
	l.Summary = sum
	return l, true, nil
}

// v1CounterpartyName is the who.name this holder's own opening recorded, on
// either side, as v0's dealSummaryOf reads it; "" when there is none: no
// opening, or no local form that reads as this command line's (a program
// calling package deal writes its own, or none). The name only labels the
// listing, so no local form fails the list. It writes nothing.
func (s *dealSession) v1CounterpartyName(ctx context.Context, dealID string) (string, error) {
	st, err := s.dealStore(ctx)
	if err != nil {
		return "", err
	}
	steps, err := st.StoredSteps(ctx, dealID)
	if err != nil {
		return "", libErr(err)
	}
	for _, step := range steps {
		if step.Kind != "open" {
			continue
		}
		var ev dealEvent
		if json.Unmarshal(step.Local, &ev) == nil && ev.Open != nil {
			return strings.TrimSpace(ev.Open.Who.Name), nil
		}
	}
	return "", nil
}

// v1OfferSummary fills what the offer says: the item, and the amount only
// when the offer has exactly one payment row (xdealv1.PaymentRows), else
// payment_rows.
func v1OfferSummary(l *dealListing, sum *dealSummary, of *xdealv1.ProposeBody) {
	if item := strings.TrimSpace(of.Terms.Item); item != "" {
		sum.What = item
	}
	rows := xdealv1.PaymentRows(of.TermsRows)
	if len(rows) != 1 {
		n := len(rows)
		l.PaymentRows = &n
		return
	}
	for _, row := range of.TermsRows.Rows {
		if row.ID != rows[0] {
			continue
		}
		var owed struct {
			AmountMinor int64  `json:"amount_minor"`
			Currency    string `json:"currency"`
		}
		if json.Unmarshal(row.Owed, &owed) == nil {
			sum.Amount = &dealSummaryAmount{AmountMinor: owed.AmountMinor, Currency: strings.ToUpper(owed.Currency), Basis: "offer_terms"}
		}
	}
}

// v1ListState computes the deal's status now from a keep copy that is never
// sealed: settled or open, or not_checkpointed while the book is past its
// checkpoint. Any other failure (a corrupt book, a record timed after now)
// is an error, never a state here. It also gives the report it computed.
func (s *dealSession) v1ListState(ctx context.Context, d *v1Deal) (state, asOf string, report xdealv1.Report, _ error) {
	if err := s.recordsAsSealed(ctx, d); err != nil {
		return "", "", report, err
	}
	nonce := make([]byte, 32)
	if _, err := rand.Read(nonce); err != nil {
		return "", "", report, err
	}
	asOf = cli.Clock().UTC().Truncate(time.Second).Format("2006-01-02T15:04:05Z")
	prov := s.statusProvider()
	snap, err := v1ListSnapshot(ctx, prov, d.OwnLogID, xdealv1.ReportCopy{Audience: dealprofile.AudienceKeep, Nonce: hex.EncodeToString(nonce), AsOf: asOf})
	if err != nil {
		if strings.Contains(err.Error(), "has no checkpoint at its size") {
			return v1ListNotCheckpointed, asOf, report, nil
		}
		return "", "", report, err
	}
	if snap.Report.Settled {
		return v1ListSettled, asOf, snap.Report, nil
	}
	return v1ListOpen, asOf, snap.Report, nil
}

// v1OpenRow is one row of an open deal's report: the report's own members
// (dealprofile/xdealv1 ReportRow), with no reading of them added.
type v1OpenRow struct {
	ID         string  `json:"id"`
	Status     string  `json:"status"`
	Value      *string `json:"value"`
	Remedy     *string `json:"remedy"`
	RemedyMade bool    `json:"remedy_made"`
	Check      string  `json:"check"`
	Due        string  `json:"due"`
	WindowEnd  string  `json:"window_end"`
}

func v1OpenRows(r xdealv1.Report) []v1OpenRow {
	out := []v1OpenRow{} // listed as [] when the report has none
	for _, row := range r.Rows {
		out = append(out, v1OpenRow{ID: row.ID, Status: row.Status, Value: row.Value, Remedy: row.Remedy,
			RemedyMade: row.RemedyMade, Check: row.Check, Due: row.Due, WindowEnd: row.WindowEnd})
	}
	return out
}

// v1SummaryText is the summary's line, as dealSummaryOf writes v0's; name is
// the recorded counterparty name, "" when there is none.
func v1SummaryText(sum dealSummary, name string, paymentRows *int, noLayer bool) string {
	amount := "amount not recorded"
	switch {
	case sum.Amount != nil:
		amount = shownMoney(sum.Amount.AmountMinor, sum.Amount.Currency) + " in the offer"
	case paymentRows != nil && *paymentRows > 1:
		amount = "several payments in the offer"
	case paymentRows != nil:
		amount = "no payment row in the offer"
	}
	who := "counterparty: no name recorded (key only)"
	switch {
	case name != "" && noLayer:
		who = "counterparty: " + name + " (keeps no signed records)"
	case name != "":
		who = "counterparty: " + name
	case noLayer:
		who = "counterparty: keeps no signed records"
	}
	return strings.Join([]string{sum.What, who, amount, sum.Outcome}, " · ")
}

// v1InRange says whether any of an x-deal-v1 deal's records (its offer, its
// own book) falls in the range, Since inclusive and Until exclusive.
func v1InRange(l dealListing, b dealListBounds) (bool, error) {
	for _, at := range l.times {
		ts, err := time.Parse(time.RFC3339, at)
		if err != nil {
			return false, cli.Hint(cli.ErrConflict, "deal "+l.DealID+" holds a record whose time does not read: "+at)
		}
		if b.contains(ts) {
			return true, nil
		}
	}
	return false, nil
}

// v1RangeNote is the range object's word on x-deal-v1 deals (#626 B4a,
// actionstate#732): a historical v1 report cannot be computed, so each is
// counted with its state now. v1RangeNoteFor adds what applies to the list.
const v1RangeNote = "A deal counts if any of its records falls in this period. Its state is today's, not the one at the end of the period. Money, checks and shared details count only if they happened in the period."

// The sentences v1RangeNoteFor adds. An older-format deal where the person
// sold still has its price in the totals, so the seller sentence names the
// newer format when the list also holds older deals.
const (
	v1RangeOlder               = "Deals in the older format are shown as they stood at the end of the period."
	v1RangeSeller              = "Amounts are left out for deals where you are the seller."
	v1RangeSellerWithOlder     = "Amounts are left out for deals in the newer format where you are the seller."
	v1RangeNotCheckpointedOne  = "1 deal is counted as open, but may already be finished: its newest records aren't in a checkpoint yet. List again after the next checkpoint."
	v1RangeNotCheckpointedMany = "%d deals are counted as open, but may already be finished: their newest records aren't in a checkpoint yet. List again after the next checkpoint."
	v1RangeUnread              = "Some steps of %s can't be read on this computer, so what they record isn't counted."
)

// v1ReadableSteps are the deal's local steps that can be read and say when
// they were; unread reports that another program wrote one that cannot.
func (s *dealSession) v1ReadableSteps(ctx context.Context, dealID string) (events []sealedEvent, unread bool, _ error) {
	st, err := s.dealStore(ctx)
	if err != nil {
		return nil, false, err
	}
	steps, err := st.StoredSteps(ctx, dealID)
	if err != nil {
		return nil, false, libErr(err)
	}
	for i := range steps {
		one, err := v1EventsOf(dealID, steps[i:i+1])
		if err != nil {
			unread = true
			continue
		}
		if _, err := stepTime(one[0].Event); err != nil {
			unread = true
			continue
		}
		events = append(events, one[0])
	}
	return events, unread, nil
}

// v1Uncounted counts the listed x-deal-v1 deals a range cannot fully count.
type v1Uncounted struct {
	// SellerAmounts are the deals where the holder is the seller.
	SellerAmounts   int `json:"seller_amounts"`
	NotCheckpointed int `json:"not_checkpointed"`
	// RecordUnmatched are the deals counted neither as open nor as settled.
	RecordUnmatched int `json:"record_unmatched,omitempty"`
	// UnreadableSteps are the deals with a step that cannot be read here.
	UnreadableSteps int `json:"unreadable_steps"`
}

func v1UncountedOf(v1 []dealListing) *v1Uncounted {
	var u v1Uncounted
	for _, l := range v1 {
		if l.Role == dealRoleSeller {
			u.SellerAmounts++
		}
		if l.State == v1ListNotCheckpointed {
			u.NotCheckpointed++
		}
		if l.State == v1ListUnmatched {
			u.RecordUnmatched++
		}
		if l.unread {
			u.UnreadableSteps++
		}
	}
	if u == (v1Uncounted{}) {
		return nil
	}
	return &u
}

// v1RangeNoteFor is v1RangeNote with the sentences that apply to the listed
// v1 deals; older says the range lists older-format deals too.
func v1RangeNoteFor(v1 []dealListing, older bool) string {
	note := []string{v1RangeNote}
	if older {
		note = append(note, v1RangeOlder)
	}
	if u := v1UncountedOf(v1); u != nil {
		switch {
		case u.SellerAmounts > 0 && older:
			note = append(note, v1RangeSellerWithOlder)
		case u.SellerAmounts > 0:
			note = append(note, v1RangeSeller)
		}
		switch {
		case u.NotCheckpointed == 1:
			note = append(note, v1RangeNotCheckpointedOne)
		case u.NotCheckpointed > 1:
			note = append(note, fmt.Sprintf(v1RangeNotCheckpointedMany, u.NotCheckpointed))
		}
	}
	var unread []string
	for _, l := range v1 {
		if l.unread {
			unread = append(unread, l.DealID)
		}
	}
	if len(unread) > 0 {
		note = append(note, fmt.Sprintf(v1RangeUnread, strings.Join(unread, ", ")))
	}
	return strings.Join(note, " ")
}

// v1CalledOff reports a state in which a v1 deal ended with nothing agreed or
// sent.
func v1CalledOff(state string) bool { return state == "declined" || state == "cancelled" }

// v1ListingSay is a v1 deal's line for "show my receipts", in the words v0's
// lines use. No amount is said: the listing's is the offer's, not one paid.
func v1ListingSay(w cli.Wording, l dealListing) string {
	item := ""
	if l.Summary.What != dealNotRecorded {
		item = shortTitle(l.Summary.What)
	}
	if item == "" {
		item = w.Line("say.list.untitled", nil)
	}
	if len(l.local) > 0 && l.local[0].Event.Open != nil && l.local[0].Event.Open.Demo {
		item = w.Line("say.list.demo", cli.V{"item": item})
	}
	// A line says a date only where a record gives it. A deal called off, or
	// one whose state is not worked out yet, has no line: none of the words
	// is true of it without a date it does not record.
	key, date := "", ""
	switch {
	case l.State == v1ListSettled:
		key = "say.list.deal.bought.no_amount"
		if l.Role == dealRoleSeller {
			key = "say.list.deal.sold.no_amount"
		}
		// The latest payment that moved money: a failed one keeps its act
		// with no amount, and a refund is not the purchase.
		for _, se := range l.local {
			if a := se.Event.Act; a != nil && a.Action == "pay" && a.AmountMinor != nil && a.Reverses == "" {
				date = se.Event.At
			}
		}
	case !v1CalledOff(l.State) && l.State != v1ListNotCheckpointed && l.State != v1ListUnmatched:
		key, date = "say.list.deal.open", l.OpenedAt
	}
	if date == "" {
		return ""
	}
	return w.Line(key, cli.V{"item": item, "date": listingDate(date)})
}

// mergeListings puts v1 listings among v0's, in deal id order.
func mergeListings(v0, v1 []dealListing) []dealListing {
	out := append(append([]dealListing{}, v0...), v1...)
	slices.SortStableFunc(out, func(a, b dealListing) int { return strings.Compare(a.DealID, b.DealID) })
	return out
}

// v1ListSnapshot is the provider's ReportSnapshot, a seam for tests.
var v1ListSnapshot = func(ctx context.Context, p *xdealv1.StatusProvider, logID string, c xdealv1.ReportCopy) (xdealv1.ReportSnapshot, error) {
	return p.ReportSnapshot(ctx, logID, c)
}

// v1ListSettledNote is said beside a settled v1 deal (Sherlock2, #733, as
// #727's settled_note): settled is computed from the agent's records, which
// the person has not signed. evidencebook#729 replaces it.
const v1ListSettledNote = "settled: computed from the agent's records; no act carries the person's own signature yet (agent-action-capsule#627)"

// v1CheckpointNote explains not_checkpointed with the profile's cadence, as
// deal report's refusal does (#727).
func v1CheckpointNote(p cli.Profile) string {
	every := "about every 5m"
	if cfg, err := dealCadenceOf(p); err == nil {
		every = "about every " + ShortDuration(cfg.Interval)
	}
	return "not_checkpointed: records since the last checkpoint; the next cadence tick covers it (" + every + "), or `deal report` on that deal, which sends nothing; then list again"
}

// v1ListFooter is the plain list's footer for its v1 rows: the settled note
// when any row is settled, the checkpoint note when any is not
// checkpointed. It goes to stderr, so the tab-separated lines stay a table.
func v1ListFooter(list []dealListing) []string {
	var out []string
	for _, note := range []func(dealListing) string{
		func(l dealListing) string { return l.SettledNote },
		func(l dealListing) string { return l.CheckpointNote },
	} {
		for _, l := range list {
			if n := note(l); n != "" {
				out = append(out, n)
				break
			}
		}
	}
	return out
}

// shortKey is a key's first 16 characters, the plain list's counterparty
// column for an x-deal-v1 deal; empty while no counterparty key is known.
func shortKey(k string) string {
	if len(k) > 16 {
		return k[:16]
	}
	return k
}

// v1OwnLeg is one of the profile's own payment legs on an x-deal-v1 deal:
// which leg (payer or payee), its status (pending, settled or failed) and
// its payment reference's type, as the leg's settlement member records them.
// It carries no reference value, amount or counterparty (Sherlock2,
// evidencebook#921: the listing stays local and never enters a disclosure,
// share or bundle). A host counts its own settlements from these: the
// Goose loop node's settlement disclosure maps the type to a rail.
type v1OwnLeg struct {
	Leg            string `json:"leg"`
	Status         string `json:"status"`
	PaymentRefType string `json:"payment_ref_type"`
}

// v1OwnLegs are the latest observation of each payment the deal's own book
// (book, in sequence order) holds a leg for: a leg a later own leg
// supersedes is left out, and so are refund and remedy legs (reverses,
// remedy_for), which are not the deal's payment. It reads the book only,
// so it needs no checkpoint.
func (s *dealSession) v1OwnLegs(ctx context.Context, d *v1Deal, book []xdealv1.Record) ([]v1OwnLeg, error) {
	superseded := map[string]bool{}
	for _, r := range book {
		if b, ok := settleOf(r); ok && b.Supersedes != nil {
			superseded[b.Supersedes.Digest] = true
		}
	}
	out := []v1OwnLeg{}
	for i, r := range book {
		b, ok := settleOf(r)
		if !ok || b.Reverses != nil || b.RemedyFor != nil {
			continue
		}
		digest, err := xdealv1.Digest(r)
		if err != nil {
			return nil, err
		}
		if superseded[digest] {
			continue
		}
		raw, err := s.ownSettleMember(ctx, d, i+1)
		if err != nil {
			return nil, err
		}
		var m struct {
			Status     string `json:"status"`
			PaymentRef *struct {
				Type string `json:"type"`
			} `json:"payment_ref"`
		}
		if err := json.Unmarshal(raw, &m); err != nil {
			return nil, fmt.Errorf("%w: the leg at %d of the deal book has no settlement member that reads", cli.ErrConflict, i+1)
		}
		leg := v1OwnLeg{Leg: b.Leg, Status: m.Status}
		if m.PaymentRef != nil {
			leg.PaymentRefType = m.PaymentRef.Type
		}
		out = append(out, leg)
	}
	return out, nil
}
