package deal

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/action-state-group/evidencebook/deal/go/dealcheck"
	"github.com/action-state-group/evidencebook/deal/go/dealprofile"
	"github.com/spf13/cobra"
)

// The x-deal-v0 sale writer as capsulectl-deal shipped it until
// evidencebook#1279 (`deal sale new`, `deal sale bundle`, `deal sale export`
// and the thread registration of `deal open --sale`), registered on the test
// tree only (testDealGroup): the suite makes x-deal-v0 sales with it, to test
// what a sale made before the removal can still do (its threads' checks and
// copies, its sale bundle's verification, `deal list`). The shipped tree has
// none of it (TestTheRemovedCommandsAreUnknown).

// testV0SaleCommands is the test tree's `deal sale`.
func testV0SaleCommands() *cobra.Command {
	sale := &cobra.Command{Use: "sale", Short: "A sale to one of several buyers (test only)"}
	sale.AddCommand(dealSaleNewCommand(), dealSaleExportCommand(), dealSaleBundleCommand(), dealSaleCloseCommand())
	return sale
}

func dealSaleNewCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "new", Short: "Seal an x-deal-v0 sale (the legacy version): what is for sale, the seller's request and its one task authority; on x-deal-v1 each buyer sends you an offer", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		if err := requireLegacyV0(c, "`deal sale new` starts a legacy x-deal-v0 sale"); err != nil {
			return err
		}
		path, _ := c.Flags().GetString("input")
		raw, err := cli.ReadInput(path)
		if err != nil {
			return err
		}
		var o dealOpen
		if err = cli.DecodeJSONAs("--input", raw, &o); err != nil {
			return err
		}
		if o.Who != (dealWho{}) || len(o.Claims) > 0 {
			return cli.InputError("a sale names no buyer and holds no claims: each buyer's thread does (deal open --sale)")
		}
		if o.Intent.PartyRole == "" {
			o.Intent.PartyRole = dealRoleSeller
		}
		if o.Intent.PartyRole != dealRoleSeller {
			return cli.InputError("a sale is made by the seller: intent.party_role is seller")
		}
		// Fixed by capsulectl, never taken from the input file.
		o.Skill, o.Materiality, o.Sale, o.SaleAuthority = nil, dealcheck.DealMateriality{}, "", ""
		o.Records = recordsTyped
		o.Who = dealWho{Name: "sale"} // validate wants a counterparty; the sale record carries none
		if err = o.validate(); err != nil {
			return err
		}
		o.Who = dealWho{}
		if err = o.requireConfirmed(); err != nil {
			return err
		}
		if o.Recourse.Rail == "" {
			return cli.InputError("recourse needs the payment rail and whether it is refundable")
		}
		if len(o.Intent.Delegated) > 0 {
			return cli.InputError("a sale delegates no choice: delegated goes on a buyer's errand")
		}
		if err = normalizeOpen(&o); err != nil {
			return err
		}
		if strings.TrimSpace(o.Terms.Item) == "" || o.Terms.Currency == "" {
			return cli.InputError("a sale names its item and currency (terms.item, terms.currency)")
		}
		item := make([]byte, 32)
		if _, err = rand.Read(item); err != nil {
			return err
		}
		o.ItemRef = hex.EncodeToString(item)
		return runDeal(c, false, func(ctx context.Context, s *dealSession, _ string, _ []sealedEvent) error {
			id := make([]byte, 8)
			if _, err := rand.Read(id); err != nil {
				return err
			}
			saleID := "sale-" + hex.EncodeToString(id)
			if err := s.useDeal(ctx, saleID, true); err != nil {
				return err
			}
			root, err := s.seal(ctx, saleID, nil, dealEvent{Kind: "sale", Open: &o})
			if err != nil {
				return err
			}
			intent := o.Intent
			authority, err := s.seal(ctx, saleID, []sealedEvent{root}, dealEvent{Kind: "task_authority", TaskAuthority: &intent})
			if err != nil {
				return err
			}
			cp, err := s.milestone(ctx)
			if err != nil {
				return err
			}
			out := map[string]any{"sale_id": saleID, "task_authority_digest": authority.Digest, "checkpoint": cp,
				"next": "open each buyer's thread with deal open --sale " + saleID + " (its input names the buyer and the terms with them)"}
			return cli.Output(c, cli.Speak(out, s.p, func(w cli.Wording) cli.Narration { return saleLine(w, o.Terms) }))
		})
	}}
	cmd.Flags().String("input", "", "Sale JSON: type, intent (the seller's request and limits), terms (item, asking price, currency), recourse")
	return cmd
}

func dealSaleExportCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "export", Short: "Write the sale's sealed records as one JSON array, in order", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		saleID, _ := c.Flags().GetString("sale")
		path, _ := c.Flags().GetString("output")
		if !saleIDPattern.MatchString(saleID) || path == "" {
			return cli.InputError("--sale (a sale id as printed by `deal sale new`) and --output are required")
		}
		return runDeal(c, false, func(ctx context.Context, s *dealSession, _ string, _ []sealedEvent) error {
			if err := s.useDeal(ctx, saleID, false); err != nil {
				return err
			}
			events, err := s.load(ctx, saleID)
			if err != nil {
				return err
			}
			records := make([]json.RawMessage, 0, len(events))
			for i, se := range events {
				payload, _, err := encodeDealRecord(se.Event, events[:i], s.dkey)
				if err != nil {
					return err
				}
				records = append(records, payload)
			}
			b, err := json.Marshal(records)
			if err != nil {
				return err
			}
			if err = cli.AtomicFile(path, b, false); err != nil {
				return err
			}
			return cli.Output(c, map[string]any{"sale_id": saleID, "records": len(records), "output": path})
		})
	}}
	cmd.Flags().String("sale", "", "Sale ID from `deal sale new`")
	cmd.Flags().String("output", "", "New file for the JSON array of records")
	return cmd
}

// underSale puts a buyer's thread under its sale: the sale's request and
// task authority, its deal type, item and currency, and the typed records a
// seller's deal is sealed in. An input that states another request, type,
// item or currency is refused rather than overridden.
func underSale(o *dealOpen, sale dealOpen, saleID, authority string) error {
	if o.Intent.Verbatim != "" && !reflect.DeepEqual(o.Intent, sale.Intent) {
		return cli.InputError("a sale's thread is under the sale's request and limits: leave intent out of its input")
	}
	if o.Type == "" {
		o.Type = sale.Type
	}
	switch {
	case o.Type != sale.Type:
		return cli.InputError("a sale's thread has the sale's deal type, " + sale.Type)
	case o.Terms.Item != "" && !strings.EqualFold(strings.TrimSpace(o.Terms.Item), strings.TrimSpace(sale.Terms.Item)):
		return cli.InputError("a sale's thread is about the sale's item, " + sale.Terms.Item)
	case o.Terms.Currency != "" && !strings.EqualFold(o.Terms.Currency, sale.Terms.Currency):
		return cli.InputError("a sale's thread is in the sale's currency, " + sale.Terms.Currency)
	}
	if o.Terms.Item == "" {
		o.Terms.Item = sale.Terms.Item
	}
	o.Terms.Currency = sale.Terms.Currency
	if o.Terms.Quantity == 0 {
		o.Terms.Quantity = sale.Terms.Quantity
	}
	if o.Recourse == (dealRecourse{}) {
		o.Recourse = sale.Recourse
	}
	o.Intent = sale.Intent
	o.Records = recordsTyped
	o.ItemRef, o.Sale, o.SaleAuthority = sale.ItemRef, saleID, authority
	return nil
}

// registerThread registers a thread on the sale's log before the thread
// opens, so no thread of a sale exists unregistered, and cuts the sale's
// checkpoint. It returns the thread's id and the registration's record
// digest. With no id given, a registration whose thread never opened (an
// open that failed after registering) is reused, not sealed again. It
// leaves the session on the sale's log.
func (s *dealSession) registerThread(ctx context.Context, saleID, threadID string) (string, string, error) {
	if err := s.useDeal(ctx, saleID, false); err != nil {
		return "", "", err
	}
	events, err := s.load(ctx, saleID)
	if err != nil {
		return "", "", err
	}
	// Here, under the store's lock and before a registration is reused,
	// not in saleOf, which every step of an open thread reads: a thread
	// already open goes on after its sale closes.
	if saleClosed(events) {
		return "", "", cli.InputError("the sale " + saleID + " is closed: no buyer's thread opens on it")
	}
	// A sold sale takes no new buyer either, though it stays open while a
	// listing is up (a takedown never follows the close): the one item is
	// gone, as soldSale reads a thread's final close.
	for _, se := range events {
		if th := se.Event.Thread; th != nil {
			sold, err := s.threadSold(ctx, th.ThreadID)
			if err != nil {
				return "", "", err
			}
			if sold {
				return "", "", cli.InputError("the sale " + saleID + "'s item is sold: no buyer's thread opens on it")
			}
		}
	}
	for _, se := range events {
		th := se.Event.Thread
		if th == nil || (threadID != "" && th.ThreadID != threadID) {
			continue
		}
		// Reused only when nothing of its thread was sealed: an open that
		// stopped before its baseline (its key row may already be written).
		// A thread with a baseline and no task authority is not reused; its
		// registration stays never opened.
		steps, _, err := s.threadSteps(ctx, th.ThreadID)
		if err != nil {
			return "", "", err
		}
		if steps == 0 {
			return th.ThreadID, se.Digest, nil
		}
		if threadID != "" {
			return "", "", cli.InputError("this sale already registered deal " + threadID)
		}
	}
	if threadID == "" {
		id := make([]byte, 8)
		if _, err := rand.Read(id); err != nil {
			return "", "", err
		}
		threadID = "deal-" + hex.EncodeToString(id)
	}
	se, err := s.seal(ctx, saleID, events, dealEvent{Kind: "thread", Thread: &dealThread{ThreadID: threadID}})
	if err != nil {
		return "", "", err
	}
	if _, err := s.milestone(ctx); err != nil {
		return "", "", err
	}
	return threadID, se.Digest, nil
}

// threadSteps is how many steps of a thread this device sealed, and whether
// one is its task authority: a thread is opened once its task authority is
// sealed, never by its key row alone (written before anything is sealed).
func (s *dealSession) threadSteps(ctx context.Context, threadID string) (int, bool, error) {
	steps, err := s.index.steps(ctx, stepFilter{DealID: threadID})
	if err != nil {
		return 0, false, err
	}
	authority := false
	for _, st := range steps {
		authority = authority || st.Kind == "task_authority"
	}
	return len(steps), authority, nil
}

// sealThreadOpened seals, on the sale's log, the evidence that the thread
// registered as registration opened with the task authority whose record
// digest is authority, unless the log already holds it, and cuts the sale's
// checkpoint. It leaves the session on the sale's log.
func (s *dealSession) sealThreadOpened(ctx context.Context, saleID, registration, authority string) error {
	if s.t != nil {
		if err := s.t.Close(); err != nil {
			return err
		}
		s.t = nil
	}
	if err := s.useDeal(ctx, saleID, false); err != nil {
		return err
	}
	events, err := s.load(ctx, saleID)
	if err != nil {
		return err
	}
	for _, se := range events {
		if o := se.Event.ThreadOpened; o != nil && o.Registration == registration {
			return nil
		}
	}
	if _, err = s.seal(ctx, saleID, events, dealEvent{Kind: "thread_opened", ThreadOpened: &dealThreadOpened{Registration: registration, TaskAuthority: authority}}); err != nil {
		return err
	}
	_, err = s.milestone(ctx)
	return err
}

// saleLine is a new sale's line: what is listed, at its price when it has
// one.
func saleLine(w cli.Wording, terms dealTerms) cli.Narration {
	if terms.PriceMinor == nil {
		return line(w.Line("say.sale.new.no_price", cli.V{"item": shortTitle(terms.Item)}))
	}
	return line(w.Line("say.sale.new", cli.V{"item": shortTitle(terms.Item), "price": spokenMoney(*terms.PriceMinor, terms.Currency)}))
}

func dealSaleBundleCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "bundle", Short: "Write your own copy of a sale: its log, every registered thread, and proof the list of threads is whole", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		saleID, _ := c.Flags().GetString("sale")
		out, _ := c.Flags().GetString("out")
		if !saleIDPattern.MatchString(saleID) || out == "" {
			return cli.InputError("--sale (a sale id as printed by `deal sale new`) and --out are required")
		}
		return runDeal(c, false, func(ctx context.Context, s *dealSession, _ string, _ []sealedEvent) error {
			b, summary, err := s.dealSaleBundle(ctx, saleID, dealVerifyCommand(out))
			if err != nil {
				return err
			}
			encoded, err := json.Marshal(b)
			if err != nil {
				return err
			}
			if err = cli.AtomicFile(out, encoded, false); err != nil {
				return err
			}
			summary["sale_id"], summary["out"] = saleID, out
			return cli.Output(c, summary)
		})
	}}
	cmd.Flags().String("sale", "", "Sale ID from `deal sale new`")
	cmd.Flags().String("out", "", "New file for the sale bundle")
	return cmd
}

// dealSaleBundle builds the user's own sale bundle: the sale log's Evidence
// Bundle through a checkpoint cut now, so its completeness certificate
// covers every registration so far; each registered thread's own copy, as
// `bundle --deal` builds it, in x-deal-sale/v0; and the openings of the
// registrations in the x-deal-v0 section's sale_threads. A sale with a thread
// opened before threads were registered says so
// (threads_predate_registration): its list of threads is not whole.
func (s *dealSession) dealSaleBundle(ctx context.Context, saleID, verify string) (map[string]interface{}, map[string]interface{}, error) {
	if err := s.useDeal(ctx, saleID, false); err != nil {
		return nil, nil, err
	}
	events, err := s.load(ctx, saleID)
	if err != nil {
		return nil, nil, err
	}
	predate, err := s.unregisteredThreads(ctx, saleID)
	if err != nil {
		return nil, nil, err
	}
	var entries []interface{}
	threads := map[string]interface{}{}
	counts := map[string]int{}
	var opened []openedThread
	for _, se := range events {
		th := se.Event.Thread
		if th == nil {
			continue
		}
		entry := map[string]interface{}{"registration": digestRef(se.Digest), "nonce": se.Event.Nonces["thread_ref"], "thread_id": th.ThreadID, "member": SaleThreadNeverOpened}
		_, isOpen, err := s.threadSteps(ctx, th.ThreadID)
		if err != nil {
			return nil, nil, err
		}
		if isOpen {
			if err := s.t.Close(); err != nil {
				return nil, nil, err
			}
			s.t = nil
			if err := s.useDeal(ctx, th.ThreadID, false); err != nil {
				return nil, nil, err
			}
			tevents, err := s.load(ctx, th.ThreadID)
			if err != nil {
				return nil, nil, err
			}
			report, err := s.dealReportFor(ctx, tevents)
			if err != nil {
				return nil, nil, err
			}
			tb, err := s.dealReportBundle(ctx, tevents, report, dealprofile.AudienceKeep, verify, true, "")
			if err != nil {
				return nil, nil, err
			}
			threads[th.ThreadID] = tb
			entry["member"] = SaleThreadPresent
			authority, err := s.threadAuthority(ctx, th.ThreadID)
			if err != nil {
				return nil, nil, err
			}
			// The head is this copy's last record on the thread's log: the
			// report just sealed in it, or, for a thread whose reports are off
			// its log (capsule-cli#294), its last step; read from the bundle
			// as a verifier reads it.
			raw, err := json.Marshal(tb)
			if err != nil {
				return nil, nil, err
			}
			decoded, err := cli.DecodeBundleJSON(raw)
			if err != nil {
				return nil, nil, err
			}
			head := LastRecordDigest(decoded)
			opened = append(opened, openedThread{entry: entry, registration: se.Digest, authority: authority, head: head})
		}
		counts[entry["member"].(string)]++
		entries = append(entries, entry)
	}
	// Every opened thread's opening is on the sale's log (a crash may have
	// come between a thread's task authority and it); then the cut, which
	// grows the sale's log, so the checkpoint below is cut now and its
	// interval covers every thread's acts up to this bundle.
	if s.t != nil {
		if err := s.t.Close(); err != nil {
			return nil, nil, err
		}
		s.t = nil
	}
	if dealSealsSaleEvidence {
		if events, err = s.sealSaleEvidence(ctx, saleID, opened); err != nil {
			return nil, nil, err
		}
	} else if err := s.useDeal(ctx, saleID, false); err != nil {
		return nil, nil, err
	}
	b, _, err := s.dealAssemble(ctx, events, nil)
	if err != nil {
		return nil, nil, err
	}
	section := map[string]interface{}{"sale_threads": entries}
	if entries == nil {
		section["sale_threads"] = []interface{}{}
	}
	if predate {
		section["threads_predate_registration"] = true
	}
	extensions := map[string]interface{}{dealprofile.Profile: section, DealSaleExtension: map[string]interface{}{"threads": threads}}
	b["extensions"] = extensions
	if err = cli.VerifyProducedBundle(b, true); err != nil {
		return nil, nil, err
	}
	raw, err := json.Marshal(b)
	if err != nil {
		return nil, nil, err
	}
	value, err := cli.DecodeBundleJSON(raw)
	if err != nil {
		return nil, nil, err
	}
	verdict, _ := dealBundleVerdict(value)
	summary := map[string]interface{}{"verdict": verdict, "threads": len(entries), "present": counts[SaleThreadPresent], "never_opened": counts[SaleThreadNeverOpened]}
	if predate {
		summary["threads_predate_registration"] = true
	}
	if saleClosed(events) {
		summary["closed"] = true
	}
	return b, summary, nil
}

// unregisteredThreads reports whether this device holds a thread of the
// sale opened before threads were registered (its task authority names no
// registration).
func (s *dealSession) unregisteredThreads(ctx context.Context, saleID string) (bool, error) {
	authorities, err := s.index.steps(ctx, stepFilter{Kinds: []string{"task_authority"}})
	if err != nil {
		return false, err
	}
	var unregistered []string
	for _, st := range authorities {
		var ev dealEvent
		if json.Unmarshal([]byte(st.Local), &ev) == nil && ev.SaleAuthority != "" && ev.SaleRegistration == "" {
			unregistered = append(unregistered, ev.DealID)
		}
	}
	for _, dealID := range unregistered {
		open, err := s.index.steps(ctx, stepFilter{DealID: dealID, N: 1})
		if err != nil {
			return false, err
		}
		if len(open) == 0 {
			return false, sql.ErrNoRows
		}
		var first dealEvent
		if json.Unmarshal([]byte(open[0].Local), &first) == nil && first.Open != nil && first.Open.Sale == saleID {
			return true, nil
		}
	}
	return false, nil
}

// threadAuthority is a thread's opening task-authority record digest, from
// this device's store.
func (s *dealSession) threadAuthority(ctx context.Context, threadID string) (string, error) {
	steps, err := s.index.steps(ctx, stepFilter{DealID: threadID, Kinds: []string{"task_authority"}})
	if err != nil {
		return "", err
	}
	if len(steps) == 0 {
		return "", sql.ErrNoRows
	}
	return steps[0].Digest, nil
}

// openedThread is an opened thread a sale bundle carries: its sale_threads
// entry, its registration's record digest, its task-authority record digest
// and its last record's digest, read after the bundle step sealed its report.
type openedThread struct {
	entry                         map[string]interface{}
	registration, authority, head string
}

// sealSaleEvidence seals, on the sale's log, each opened thread's opening
// (if a crash came between its task authority and it) and then the cut,
// naming each thread's last record, which already includes the report the
// bundle step sealed in it. The cut grows the sale's log, so the checkpoint
// cut after it is new: the order is the threads' reports, the cut, the
// checkpoint. It adds each entry's openings and returns the sale's events,
// leaving the session on the sale's log.
func (s *dealSession) sealSaleEvidence(ctx context.Context, saleID string, opened []openedThread) ([]sealedEvent, error) {
	cut := &dealSaleCut{Heads: []dealThreadHead{}}
	for _, o := range opened {
		if err := s.sealThreadOpened(ctx, saleID, o.registration, o.authority); err != nil {
			return nil, err
		}
		cut.Heads = append(cut.Heads, dealThreadHead{Registration: o.registration, Head: o.head})
	}
	if s.t == nil {
		if err := s.useDeal(ctx, saleID, false); err != nil {
			return nil, err
		}
	}
	events, err := s.load(ctx, saleID)
	if err != nil {
		return nil, err
	}
	cut.Heads = dealSaleCutHeads(cut.Heads)
	cutEvent, err := s.seal(ctx, saleID, events, dealEvent{Kind: "sale_cut", SaleCut: cut})
	if err != nil {
		return nil, err
	}
	events = append(events, cutEvent)
	for i, o := range opened {
		for _, se := range events {
			if t := se.Event.ThreadOpened; t != nil && t.Registration == o.registration {
				o.entry["opened"] = map[string]interface{}{"nonce": se.Event.Nonces["task_authority"]}
			}
		}
		o.entry["head"] = map[string]interface{}{"nonce": cutEvent.Event.Nonces[fmt.Sprintf("head_%d", i)], "record_digest": o.head}
	}
	return events, nil
}

// threadSold is whether a buyer's thread finally closed with the item handed
// over (completed, or received with differences), read from its sealed steps
// like soldSale reads its events: the latest close whose outcome is not open.
func (s *dealSession) threadSold(ctx context.Context, threadID string) (bool, error) {
	steps, err := s.index.steps(ctx, stepFilter{DealID: threadID, Kinds: []string{"close"}})
	if err != nil {
		return false, err
	}
	sold := false
	for _, st := range steps {
		var ev dealEvent
		if err := json.Unmarshal([]byte(st.Local), &ev); err != nil {
			return false, cli.ErrConflict
		}
		if c := ev.Close; c != nil && c.Outcome != "open" {
			sold = c.Outcome == "completed" || c.Outcome == "mismatch"
		}
	}
	return sold, nil
}

func dealSaleCloseCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "close", Short: "End a sale: no buyer's thread opens on it after this; a thread already open goes on", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		saleID, _ := c.Flags().GetString("sale")
		if !saleIDPattern.MatchString(saleID) {
			return cli.InputError("--sale (a sale id as printed by `deal sale new`) is required")
		}
		return runDeal(c, false, func(ctx context.Context, s *dealSession, _ string, _ []sealedEvent) error {
			se, cp, open, err := s.closeSale(ctx, saleID)
			if err != nil {
				return err
			}
			return cli.Output(c, map[string]any{"sale_id": saleID, "capsule_id": se.CapsuleID, "checkpoint": cp,
				"status": saleClosedStatus(open), "open_negotiations": open,
				"next": "deal sale bundle --sale " + saleID + " still writes the sale's copy"})
		})
	}}
	cmd.Flags().String("sale", "", "Sale ID from `deal sale new`")
	return cmd
}

// saleClosedStatus is the line `deal sale close` prints: the sale takes no
// new buyer, and how many buyers' threads are still negotiating.
func saleClosedStatus(open int) string {
	switch open {
	case 0:
		return "stops taking new buyers; no negotiations still open"
	case 1:
		return "stops taking new buyers; 1 negotiation still open"
	}
	return fmt.Sprintf("stops taking new buyers; %d negotiations still open", open)
}

// closeSale seals a sale's sale_close and cuts its checkpoint
// (capsule-cli#271), so the cadence takes the sale's log out of its live
// set once a witnessed tick covers it. Every opened thread's opening is
// sealed first (a crash may have come between a thread's task authority
// and it), so a sale_cut is the only record that ever follows the close.
// It leaves the session on the sale's log, and returns how many of the
// sale's buyers' threads are still open: opened, with no final close.
func (s *dealSession) closeSale(ctx context.Context, saleID string) (sealedEvent, interface{}, int, error) {
	if _, _, err := s.saleOf(ctx, saleID); err != nil {
		return sealedEvent{}, nil, 0, err
	}
	if err := s.useDeal(ctx, saleID, false); err != nil {
		return sealedEvent{}, nil, 0, err
	}
	events, err := s.load(ctx, saleID)
	if err != nil {
		return sealedEvent{}, nil, 0, err
	}
	if saleClosed(events) {
		return sealedEvent{}, nil, 0, cli.InputError("the sale " + saleID + " is already closed")
	}
	type registration struct{ digest, thread string }
	var registrations []registration
	for _, se := range events {
		if th := se.Event.Thread; th != nil {
			registrations = append(registrations, registration{se.Digest, th.ThreadID})
		}
	}
	open := 0
	for _, r := range registrations {
		opened, still, err := s.threadState(ctx, r.thread)
		if err != nil {
			return sealedEvent{}, nil, 0, err
		}
		if still {
			open++
		}
		if !opened {
			continue
		}
		authority, err := s.threadAuthority(ctx, r.thread)
		if err != nil {
			return sealedEvent{}, nil, 0, err
		}
		if err := s.sealThreadOpened(ctx, saleID, r.digest, authority); err != nil {
			return sealedEvent{}, nil, 0, err
		}
	}
	if events, err = s.load(ctx, saleID); err != nil {
		return sealedEvent{}, nil, 0, err
	}
	se, err := s.seal(ctx, saleID, events, dealEvent{Kind: "sale_close"})
	if err != nil {
		return sealedEvent{}, nil, 0, err
	}
	cp, err := s.milestone(ctx)
	if err != nil {
		return sealedEvent{}, nil, 0, err
	}
	return se, cp, open, nil
}

// threadState is whether a buyer's thread has opened (its task authority
// is sealed), and whether it is still open: opened, with no final close.
// Both are read from its sealed steps; "final close" is finalClose's rule
// (a close whose outcome is not open), applied to the index's steps.
func (s *dealSession) threadState(ctx context.Context, threadID string) (opened, still bool, err error) {
	steps, err := s.index.steps(ctx, stepFilter{DealID: threadID})
	if err != nil {
		return false, false, err
	}
	closed := false
	for _, st := range steps {
		switch st.Kind {
		case "task_authority":
			opened = true
		case "close":
			var ev dealEvent
			if err := json.Unmarshal([]byte(st.Local), &ev); err != nil {
				return false, false, cli.ErrConflict
			}
			closed = closed || (ev.Close != nil && ev.Close.Outcome != "open")
		}
	}
	return opened, opened && !closed, nil
}
