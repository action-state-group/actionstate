package deal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// dealListing is one deal in the profile's store, as `deal list` prints it:
// identifiers, timestamps and, with --json, a plain summary. A sale (`deal
// sale new`) is listed with kind "sale": its log is in the same store,
// though it is not a deal.
type dealListing struct {
	DealID       string `json:"deal_id"`
	Kind         string `json:"kind"`  // "deal" or "sale"
	State        string `json:"state"` // "open", or "closed" once a final close is indexed
	OpenedAt     string `json:"opened_at"`
	LastRecordAt string `json:"last_record_at"`
	// CounterpartyFingerprint is the payee fingerprint of the deal's latest
	// counterparty_profile step (dealprofile.ProfileKey), or null when it has
	// none; for an x-deal-v1 deal, the first 16 characters of the
	// counterparty's key (shortKey), or null before one is known.
	CounterpartyFingerprint *string `json:"counterparty_fingerprint"`
	LogID                   string  `json:"log_id"`
	// Result is a deal's result (dealResult): bought, sold, called_off,
	// not_chosen or open. A sale has none: its threads carry theirs.
	Result string `json:"result,omitempty"`
	// Summary is the deal in plain words, read from the steps the list
	// reads. It is the user's own view: what they asked, the counterparty's
	// name and the amount are private, and no shared copy carries them.
	Summary dealSummary `json:"summary"`
	// Say is the deal's line for "show my receipts", from the wording pack
	// (listingSay); only `deal list --json` fills it.
	Say string `json:"say,omitempty"`
	// Reconcile is the held-half and conflict state the deal's sealed terms
	// Results state (dealReconcileFacts), or null; only `deal list --json`
	// fills it.
	Reconcile *dealReconcileFacts `json:"reconcile"`
	// Version, Side, Role and CounterpartyKey are an x-deal-v1 deal's
	// (absent for x-deal-v0); its counterparty is known by key, not by a
	// payee fingerprint. PaymentRows is the number of payment rows of its
	// offer when that is not one (the summary's amount is then null), and
	// OutcomeAsOf the time its state was computed: now, never sealed.
	Version         string `json:"version,omitempty"`
	Side            string `json:"side,omitempty"`
	Role            string `json:"role,omitempty"`
	CounterpartyKey string `json:"counterparty_key,omitempty"`
	PaymentRows     *int   `json:"payment_rows,omitempty"`
	OutcomeAsOf     string `json:"outcome_as_of,omitempty"`
	// PaymentsSent says each payment recorded as sent on a v1 deal that is
	// not settled (actionstate#4564).
	PaymentsSent []string `json:"payments_sent,omitempty"`
	// SettledNote is said beside a settled v1 deal, and CheckpointNote
	// explains not_checkpointed (Sherlock2, #733).
	SettledNote string `json:"settled_note,omitempty"`
	// OpenStart and OpenRows are, for an open v1 deal, its report's start
	// state and rows as the report states them, so a reader does not guess
	// why it is open (evidencebook#1470).
	OpenStart      string       `json:"open_start,omitempty"`
	OpenRows       *[]v1OpenRow `json:"open_rows,omitempty"`
	CheckpointNote string       `json:"checkpoint_note,omitempty"`
	// RecordNote says which received record of a record_unmatched v1 deal is no
	// longer as it was received.
	RecordNote string `json:"record_note,omitempty"`
	// OwnLegs are an x-deal-v1 deal's own payment legs as its own book
	// holds them (v1OwnLegs), read without a checkpoint: an empty list on a
	// deal with a book and no leg, absent on a deal with no book (and on
	// x-deal-v0), so a reader tells "no leg" from a listing without it.
	OwnLegs *[]v1OwnLeg `json:"own_legs,omitempty"`
	// events are the steps the listing was read from (none for x-deal-v1).
	events []sealedEvent
	// local are an x-deal-v1 deal's own steps, which its range counts and
	// its line are read from.
	local []sealedEvent
	// unread is an x-deal-v1 deal whose steps cannot be read here (another
	// program wrote them): its checks and money are not counted.
	unread bool
	// times are an x-deal-v1 deal's record times (its offer and own book),
	// which --since and --until read.
	times []string
}

// dealSummary is a deal in plain words: what the user asked (the words
// `deal report` gives as asked), with whom, the amount and the outcome, and
// those four as one line. It is computed from the sealed steps alone: it
// seals nothing and cuts no checkpoint, unlike `deal report`.
type dealSummary struct {
	What string `json:"what"`
	// Counterparty is the name the opening step sealed as who.name, or
	// dealNotRecorded: a name is never read out of free text.
	Counterparty string `json:"counterparty"`
	// Amount is nil when no step records one.
	Amount  *dealSummaryAmount `json:"amount"`
	Outcome string             `json:"outcome"`
	Text    string             `json:"text"`
}

// dealSummaryAmount is an amount as recorded, in minor units. Basis says
// which: "offer_terms" is an x-deal-v1 offer's one payment row's owed (an
// offer with any other number of payment rows gives none); "paid" is the net of the sealed acts in the first act's currency
// (`deal report`'s money net_minor; acts in another currency are counted in
// OtherCurrencyActs, as the report counts them, never summed), and
// "opening_terms" the opening step's price when no act moved money (a later
// change of terms is not read).
type dealSummaryAmount struct {
	AmountMinor       int64  `json:"amount_minor"`
	Currency          string `json:"currency"`
	Basis             string `json:"basis"`
	OtherCurrencyActs int    `json:"other_currency_acts,omitempty"`
}

const dealNotRecorded = "not recorded"

func dealListCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "list", Short: "One line per deal in the profile's store: deal id, kind, state, opened and last-record times, the counterparty's fingerprint (v0: payee fingerprint; v1: the first 16 characters of its key), log id; --json adds a plain summary (what, with whom, amount, outcome); --since/--until pick the deals active in a range, and with --json add its totals and who was told what; an x-deal-v1 deal shows its state computed now (settled, open, not_checkpointed, or offered, offer_received, agreeing, declined, cancelled before its book opens); read-only", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) (err error) {
		since, _ := c.Flags().GetString("since")
		until, _ := c.Flags().GetString("until")
		bounds, ranged, err := listBounds(since, until)
		if err != nil {
			return err
		}
		p, err := cli.Selected(c)
		if err != nil {
			return err
		}
		s, err := openDealStoreRead(c.Context(), p)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, s.close()) }()
		asJSON, _ := c.Flags().GetBool("json")
		var in *dealListBounds
		if ranged {
			in = &bounds
		}
		// What can be read is listed, and the command still fails naming
		// what cannot: the list is never given as complete without it.
		stores, unread, err := s.readableStores(c.Context())
		if err != nil {
			return err
		}
		defer func() {
			if err == nil && len(unread) > 0 {
				err = unreadSellers(unread)
			}
		}()
		var logs []dealLog
		var v1 []dealListing
		for _, st := range stores {
			more, err := st.dealLogs(c.Context())
			var moreV1 []dealListing
			if err == nil {
				moreV1, err = st.v1Listings(c.Context(), p, in, asJSON)
			}
			if err != nil {
				if len(stores) == 1 {
					return err
				}
				name := st.label
				if name == "" {
					name = "your own records"
				}
				unread = append(unread, fmt.Sprintf("%q: %v", name, err))
				continue
			}
			logs, v1 = append(logs, more...), append(v1, moreV1...)
		}
		var list []dealListing
		if ranged {
			r, err := dealListInRange(logs, v1, bounds)
			if err != nil {
				return err
			}
			if len(v1) > 0 {
				r.Deals, r.V1Note = mergeListings(r.Deals, v1), v1RangeNoteFor(v1, len(r.Deals) > 0)
				r.V1Uncounted = v1UncountedOf(v1)
			}
			if asJSON {
				if err := s.fillReconcile(c.Context(), r.Deals, bounds.until); err != nil {
					return err
				}
				key, vals := "say.list.other", cli.V{"count": fmt.Sprint(r.Totals.Deals)}
				if r.Totals.Deals == 1 {
					key = "say.list.one"
				}
				r.Narration = cli.NarrateWith(c, func(w cli.Wording) cli.Narration {
					sayListings(w, r.Deals)
					return cli.Narration{Voice: cli.VoiceReport, Say: w.Line(key, vals)}
				})
				return json.NewEncoder(c.OutOrStdout()).Encode(r)
			}
			list = r.Deals
		} else {
			list = make([]dealListing, 0, len(logs))
			for _, l := range logs {
				list = append(list, dealListingOf(l.id, l.events))
			}
			list = mergeListings(list, v1)
			if asJSON {
				// A plain array carries no narration of its own: each
				// listing has its line, with the words the profile pins.
				if err := s.fillReconcile(c.Context(), list, time.Time{}); err != nil {
					return err
				}
				w, _ := cli.ActiveWording(p)
				sayListings(w, list)
				return json.NewEncoder(c.OutOrStdout()).Encode(list)
			}
		}
		for _, l := range list {
			if l.RecordNote != "" {
				if _, err = fmt.Fprintln(c.ErrOrStderr(), l.DealID+": "+l.RecordNote); err != nil {
					return err
				}
			}
		}
		// A payment already sent is said before the rows.
		for _, l := range list {
			for _, said := range l.PaymentsSent {
				if _, err = fmt.Fprintln(c.ErrOrStderr(), l.DealID+": "+said); err != nil {
					return err
				}
			}
		}
		for _, l := range list {
			fp := "-"
			if l.CounterpartyFingerprint != nil {
				fp = *l.CounterpartyFingerprint
			}
			if _, err = fmt.Fprintln(c.OutOrStdout(), strings.Join([]string{l.DealID, l.Kind, l.State, l.OpenedAt, l.LastRecordAt, fp, l.LogID}, "\t")); err != nil {
				return err
			}
		}
		notes := v1ListFooter(list)
		if ranged && len(v1) > 0 {
			notes = append(notes, v1RangeNoteFor(v1, len(list) > len(v1)))
		}
		for _, note := range notes {
			if _, err = fmt.Fprintln(c.ErrOrStderr(), note); err != nil {
				return err
			}
		}
		return nil
	}}
	cmd.Flags().Bool("json", false, "Emit the deals as one JSON array, each with a plain summary and its reconcile state (null until a verified sealed terms Result: then counterparty_half_held, halves_conflict, at), instead of tab-separated lines; with --since or --until, one object: the range, its deals, totals and disclosures")
	cmd.Flags().String("since", "", "List only deals with a step at or after this date (2026-10-01, UTC) or time (2026-10-01T00:00:00-07:00)")
	cmd.Flags().String("until", "", "List only deals with a step before this date or time (exclusive), each as it stood then")
	return cmd
}

// sayListings fills each listing's line, and puts under the last one whose
// word the list's payments are (actionstate#4576).
func sayListings(w cli.Wording, list []dealListing) {
	defer func() {
		// A deal whose state is not worked out has no line, and gets none.
		for i := len(list) - 1; i >= 0; i-- {
			if list[i].Say != "" {
				list[i].Say += "\n" + w.Line("say.list.whose", cli.V{})
				return
			}
		}
	}()
	for i := range list {
		if list[i].Version == dealVersionV1 {
			list[i].Say = strings.Join(append(slices.Clone(list[i].PaymentsSent), cli.FirstNonEmpty(list[i].RecordNote, v1ListingSay(w, list[i]))), " ")
			continue
		}
		list[i].Say = listingSay(w, list[i], list[i].events)
	}
}

// dealSummaryOf reads the summary from a deal's steps. Its outcome is the
// last close step's, as `deal report` reads it, or "open".
func dealSummaryOf(events []sealedEvent) dealSummary {
	sum := dealSummary{What: dealNotRecorded, Counterparty: dealNotRecorded, Outcome: "open"}
	currency := ""
	if open := events[0].Event.Open; open != nil {
		if strings.TrimSpace(open.Intent.Verbatim) != "" {
			sum.What = open.Intent.Verbatim
		}
		// The errand's counterparty is the last leg's.
		if leg := legWho(events); strings.TrimSpace(leg.Name) != "" {
			sum.Counterparty = leg.Name
		}
		currency = open.Terms.Currency
		if open.Terms.PriceMinor != nil {
			sum.Amount = &dealSummaryAmount{AmountMinor: *open.Terms.PriceMinor, Currency: strings.ToUpper(currency), Basis: "opening_terms"}
		}
	}
	if m := buildDealMoney(events, currency); m != nil && !m.payeeOnly {
		sum.Amount = &dealSummaryAmount{AmountMinor: m.NetMinor, Currency: m.Currency, Basis: "paid", OtherCurrencyActs: m.Other}
	}
	for _, se := range events {
		if se.Event.Kind == "close" && se.Event.Close != nil {
			sum.Outcome = se.Event.Close.Outcome
		}
	}
	amount := "amount not recorded"
	if a := sum.Amount; a != nil {
		amount = shownMoney(a.AmountMinor, a.Currency) + " in the opening terms"
		if a.Basis == "paid" {
			amount = "net " + shownMoney(a.AmountMinor, a.Currency) + " paid"
		}
		if a.OtherCurrencyActs > 0 {
			amount += fmt.Sprintf(", and %d act(s) in another currency", a.OtherCurrencyActs)
		}
	}
	with := "with " + sum.Counterparty
	if sum.Counterparty == dealNotRecorded {
		with = "counterparty not recorded"
	}
	sum.Text = strings.Join([]string{sum.What, with, amount, sum.Outcome}, " · ")
	return sum
}

// dealListings lists every deal in the store (dealLogs), in deal id order.
func (s *dealSession) dealListings(ctx context.Context) ([]dealListing, error) {
	logs, err := s.dealLogs(ctx)
	if err != nil {
		return nil, err
	}
	list := make([]dealListing, 0, len(logs))
	for _, l := range logs {
		list = append(list, dealListingOf(l.id, l.events))
	}
	return list, nil
}

// dealLog is one deal's steps, as dealLogs reads them.
type dealLog struct {
	id     string
	events []sealedEvent
}

// dealLogs reads every deal's steps from the store's index, in deal id
// order, and checks each row the way `load` does (one strict record whose
// deal, step number and kind are the row's, chained to the step before by
// its digest), without re-verifying the steps against the deal's log
// (`deal export` does). A last step indexed but not yet in the log (a crash
// between the two writes, which the next write command recovers) is read.
// A store with no deal yet holds none.
func (s *dealSession) dealLogs(ctx context.Context) (_ []dealLog, err error) {
	logs := []dealLog{}
	steps, err := s.index.steps(ctx, stepFilter{})
	if err != nil {
		if strings.Contains(err.Error(), "no such table") {
			return logs, nil
		}
		return nil, err
	}
	var id, prev string
	var events []sealedEvent
	flush := func() {
		if len(events) > 0 {
			logs = append(logs, dealLog{id: id, events: events})
		}
	}
	for _, st := range steps {
		rowID, n, kind, digest, local := st.DealID, st.N, st.Kind, st.Digest, st.Local
		if rowID != id {
			flush()
			id, prev, events = rowID, "", nil
		}
		var ev dealEvent
		if err = cli.DecodeJSON([]byte(local), &ev); err != nil {
			return nil, cli.ErrConflict
		}
		if ev.DealID != id || ev.N != n || n != int64(len(events)+1) || ev.Kind != kind || ev.Prev != prev {
			return nil, cli.ErrConflict
		}
		events = append(events, sealedEvent{Event: ev})
		prev = digest
	}
	flush()
	return logs, nil
}

func dealListingOf(dealID string, events []sealedEvent) dealListing {
	l := dealListing{
		DealID: dealID, Kind: "deal", State: "open",
		OpenedAt: events[0].Event.At, LastRecordAt: events[len(events)-1].Event.At,
		LogID: dealLogID(dealID), Summary: dealSummaryOf(events), events: events,
	}
	if saleIDPattern.MatchString(dealID) {
		l.Kind = "sale"
	} else {
		l.Result = dealResult(events)
	}
	if dealFinallyClosed(events) {
		l.State = "closed"
	}
	for _, se := range events {
		if cp := se.Event.CounterpartyProfile; se.Event.Kind == "counterparty_profile" && cp != nil {
			l.CounterpartyFingerprint = &cp.Payee
		}
	}
	return l
}
