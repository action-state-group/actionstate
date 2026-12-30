package deal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/spf13/cobra"
)

// "Found later" (evidencebook#2712): an action the host's own list shows that
// was never agreed through a deal. This file holds which rows of an audit-host
// input may be recorded so, and the words a person reads. The wording is the
// issue's agreed text.

// The sources a row can come from.
const (
	foundSourceMuse  = "muse_stripe_link"
	foundSourceGoose = "goose_activity"
)

// The record kind: an ordinary book record of its own type, in a log of its
// own. The log's name matches no deal or sale id, so no deal reader takes it
// for a deal, and `deal node` refuses every "deal/" book, so only these verbs
// write it. It is the user's own: no History, copy or export carries it.
const (
	foundLaterLogID      = "deal/found-later"
	foundLaterRecordType = "found_later"
	foundLaterSchema     = "found-later/v0"
)

// foundRecord is the statement of a found_later record (found-later/v0): what
// one row of the host's list said, when it was found, and an earlier deal
// check that may have been for it. There is no member for an item, a refund,
// an offer, a seller or an approval by the person.
type foundRecord struct {
	Schema          string             `json:"schema"`
	Source          string             `json:"source"`
	SourceID        string             `json:"source_id"`
	SourceAt        string             `json:"source_at"`
	FoundAt         string             `json:"found_at"`
	MerchantDomain  string             `json:"merchant_domain,omitempty"`
	AmountMinor     *int64             `json:"amount_minor,omitempty"`
	AmountKind      string             `json:"amount_kind,omitempty"`
	Currency        string             `json:"currency,omitempty"`
	Status          string             `json:"status"`
	Observed        string             `json:"observed"`
	ReferenceSHA256 string             `json:"reference_sha256,omitempty"`
	EarlierCheck    *foundEarlierCheck `json:"earlier_check,omitempty"`
}

type foundEarlierCheck struct {
	DealID string `json:"deal_id"`
	Step   int64  `json:"step"`
	At     string `json:"at"`
}

// validate is what a verifier checks of the statement, on write and on read.
func (r foundRecord) validate() error {
	if r.Schema != foundLaterSchema {
		return fmt.Errorf("schema is not %s", foundLaterSchema)
	}
	if r.Source != foundSourceMuse && r.Source != foundSourceGoose {
		return errors.New("unknown source")
	}
	if r.SourceID == "" {
		return errors.New("source_id is required")
	}
	if err := cli.GuardMetadata(map[string]string{"id": r.SourceID, "merchant_domain": r.MerchantDomain}, "merchant_domain"); err != nil {
		return err
	}
	for _, at := range []string{r.SourceAt, r.FoundAt} {
		if _, err := time.Parse(time.RFC3339, at); err != nil {
			return errors.New("source_at and found_at must be RFC 3339 times")
		}
	}
	if !slices.Contains([]string{"succeeded", "failed", "declined", "expired", "unknown"}, r.Status) {
		return errors.New("unknown status")
	}
	if r.Observed != "action" && r.Observed != "approval" {
		return errors.New("observed must be action or approval")
	}
	switch {
	case r.AmountMinor == nil:
		if r.AmountKind != "" || r.Currency != "" {
			return errors.New("an amount kind or currency with no amount")
		}
	case *r.AmountMinor < 0:
		return errors.New("a negative amount")
	case r.AmountKind != "charged" && r.AmountKind != "ceiling" && r.AmountKind != "listed":
		return errors.New("amount_kind must be charged, listed or ceiling")
	case r.AmountKind == "charged" && r.kind() != foundPurchase:
		return errors.New("only a purchase has a charged amount")
	case !cli.IsCurrencyCode(r.Currency):
		return errors.New("an amount needs a 3-letter currency")
	}
	if r.Source == foundSourceMuse && (r.Observed != "approval" || r.AmountMinor != nil && r.AmountKind != "ceiling") {
		return errors.New("a Muse row is an approval, and its amount a ceiling")
	}
	if r.ReferenceSHA256 != "" && !execReferenceSHA256.MatchString(r.ReferenceSHA256) {
		return errors.New("reference_sha256 must be 64 lowercase hex digits")
	}
	if c := r.EarlierCheck; c != nil {
		at, err := time.Parse(time.RFC3339, c.At)
		// validate has parsed source_at above.
		source, _ := time.Parse(time.RFC3339, r.SourceAt)
		if err != nil || at.After(source) || !dealIDPattern.MatchString(c.DealID) || c.Step < 1 {
			return errors.New("earlier_check is not a deal step")
		}
	}
	return nil
}

func decodeFoundRecord(statement []byte) (foundRecord, error) {
	var r foundRecord
	if err := cli.DecodeJSONAs("found-later record", statement, &r); err != nil {
		return foundRecord{}, err
	}
	// The struct decoder matches names whatever their case and reads null as
	// absent: what was sealed must be exactly what was read.
	again, err := json.Marshal(r)
	if err != nil {
		return foundRecord{}, err
	}
	if !sameJSON(statement, again) {
		return foundRecord{}, errors.New("a member is misspelled, repeated, empty or null")
	}
	return r, r.validate()
}

// sameJSON compares two documents as values, numbers as written.
func sameJSON(a, b []byte) bool {
	var x, y any
	if decodeKeepingNumbers(a, &x) != nil || decodeKeepingNumbers(b, &y) != nil {
		return false
	}
	return reflect.DeepEqual(x, y)
}

// foundRecordOf is the record of one host row. An amount with no currency is
// left out: it is not known what it is.
func foundRecordOf(row dealExecutionRecord, source string, foundAt time.Time, earlier *dealCoverStep) foundRecord {
	r := foundRecord{Schema: foundLaterSchema, Source: source, SourceID: row.ID, SourceAt: row.at.Format(time.RFC3339Nano),
		FoundAt: foundAt.UTC().Format(time.RFC3339), MerchantDomain: normalDomain(row.MerchantDomain),
		Status: row.Status, Observed: "action", ReferenceSHA256: row.ReferenceSHA256}
	if row.Observed == "approval" {
		r.Observed = "approval"
	}
	if row.AmountMinor != nil && row.Currency != "" {
		r.AmountMinor, r.Currency = row.AmountMinor, strings.ToUpper(row.Currency)
		switch {
		case row.AmountKind == "ceiling":
			r.AmountKind = "ceiling"
		case r.kind() == foundPurchase:
			r.AmountKind = "charged"
		default:
			r.AmountKind = "listed"
		}
	}
	if earlier != nil {
		r.EarlierCheck = &foundEarlierCheck{DealID: earlier.dealID, Step: earlier.n, At: earlier.at.Format(time.RFC3339)}
	}
	return r
}

// The kinds of card: what the source shows.
const (
	foundPurchase = "purchase"
	foundApproval = "approval"
	foundAttempt  = "attempt"
)

// kind is "purchase" only for a Goose action the source says succeeded: what
// `succeeded` means in Muse's list is not known (actionstate-muse#432).
// "approval" is an approval the source shows as given; anything else is an
// attempt.
func (r foundRecord) kind() string {
	switch {
	case r.Status != "succeeded":
		return foundAttempt
	case r.Observed == "approval":
		return foundApproval
	case r.Source == foundSourceGoose:
		return foundPurchase
	}
	return foundAttempt
}

type foundCard struct {
	Title   string   `json:"title"`
	Lines   []string `json:"lines"`
	Details []string `json:"details"`
}

// card is what a person reads. The words are Sherlock's (#2712).
func (r foundRecord) card() foundCard {
	host, list := "Muse", "Muse's Stripe Link list"
	if r.Source == foundSourceGoose {
		host, list = "Goose", "Goose's activity list"
	}
	kind := r.kind()
	only := "This only records what " + host + "'s list shows."
	unchecked := " without the deal check, so it wasn't checked against your rules"
	title, standing := "Purchase attempt found later", host+"'s list shows this purchase attempt"+unchecked+". "+only
	switch kind {
	case foundPurchase:
		title = "Purchase found later"
		standing = host + "'s list shows this purchase" + unchecked + " before you bought. " + only
	case foundApproval:
		title = "Approval found later"
		standing = host + "'s list shows this approval" + unchecked + ". " + only
	}
	const day = "Jan 2, 2006"
	date := func(at string) string {
		// validate has parsed it.
		t, _ := time.Parse(time.RFC3339, at)
		return t.UTC().Format(day)
	}
	if c := r.EarlierCheck; c != nil {
		standing = "An earlier deal check, on " + date(c.At) + ", may have been for this purchase. I can't tell. " + only
	}
	// What a status or a date says of the payment is the list's word, and
	// named as such.
	named := host + "'s list"
	if r.Source == foundSourceMuse {
		named = list
	}
	says := named + " says: "
	var status string
	switch {
	case kind == foundPurchase:
		status = says + "paid"
	case kind == foundApproval:
		status = "Approval seen, payment not confirmed"
	case r.Status == "declined" || r.Status == "expired":
		status = says + "not paid (" + r.Status + ")"
	case r.Status == "failed":
		status = says + "failed. Payment not confirmed."
	default:
		status = "Outcome not known"
	}
	shop := r.MerchantDomain
	if shop == "" {
		shop = "not known"
	}
	amount := "Amount not known"
	if r.AmountMinor != nil {
		money := shownMoney(*r.AmountMinor, r.Currency)
		switch {
		case r.AmountKind == "charged":
			amount = "Charged " + money + ", from " + list
		case r.AmountKind == "listed":
			amount = "Amount listed: " + money
			// The page never shows a charge. A declined or expired row
			// already says it was not paid.
			if r.Status != "declined" && r.Status != "expired" {
				amount += " · amount charged not known"
			}
		case kind == foundApproval:
			amount = "Approved up to " + money + " · amount charged not known"
		case r.Status == "declined" || r.Status == "expired":
			amount = "Up to " + money
		default:
			amount = "Up to " + money + " · amount charged not known"
		}
	}
	dated := named + " gives the date "
	if kind == foundApproval {
		dated = "Approved "
	}
	// That it was not checked, or the earlier check, comes first.
	lines := []string{standing, "Shop: " + shop, amount, status}
	// Where the charge is not known, say how to find it out.
	switch {
	case r.Status == "declined" || r.Status == "expired", r.AmountKind == "charged" && r.AmountMinor != nil:
	case kind == foundPurchase:
		lines = append(lines, "To see how much you were charged, check the account you pay from.")
	case r.Source == foundSourceMuse:
		lines = append(lines, "To see if you were charged, check your card statement or your Link account.")
	default:
		lines = append(lines, "To see if you were charged, check the account you pay from.")
	}
	// A declined or expired one already says it was not paid.
	if r.Status != "declined" && r.Status != "expired" {
		lines = append(lines, "Whether the order went through: not known")
	}
	return foundCard{
		Title: title,
		Lines: append(lines,
			"Item: not known",
			dated+date(r.SourceAt)+" · found "+date(r.FoundAt),
			"Seen in "+list,
			"Refundable: not known"),
		Details: []string{host + "'s id: " + r.SourceID},
	}
}

// standing is where the card says the payment stands.
func (r foundRecord) standing() string {
	switch kind := r.kind(); {
	case kind == foundPurchase:
		return "paid"
	case kind == foundApproval:
		return "approval seen"
	case r.Status == "unknown":
		return "outcome not known"
	}
	return r.Status
}

// foundRefusedKeys are the wording entries that tell the person each reason
// mayUpdate gives, by how the reason ends.
var foundRefusedKeys = map[string]string{
	"which is final":                                "found.refused.final",
	"only a new outcome is recorded":                "found.refused.same",
	"a known outcome does not go back to not known": "found.refused.unknown_again",
	"the shop differs":                              "found.refused.shop",
	"the currency differs":                          "found.refused.currency",
}

// refusedUpdate is a row that may not update its record: the error as printed,
// an input error so that its text reaches the agent, and the sentence for the
// person.
func (s *dealSession) refusedUpdate(sourceID, why string) error {
	w, _ := cli.ActiveWording(s.p)
	key := foundRefusedKeys[why]
	if strings.HasSuffix(why, "which is final") {
		key = foundRefusedKeys["which is final"]
	}
	return &rulesRefusal{error: cli.InputError("row " + sourceID + " is already recorded as found later with other content: " + why),
		reason: w.Line(key, nil), requirement: "input"}
}

// mayUpdate says why next may not be sealed after r for the same row, "" when
// it may: only a row that was not final changes, to another standing, never
// back to not known, at the same shop and in the same currency. The amount may
// change.
func (r foundRecord) mayUpdate(next foundRecord) string {
	from, to := r.standing(), next.standing()
	switch {
	case from != "outcome not known" && from != "approval seen":
		return "it was recorded as " + from + ", which is final"
	case to == from:
		return "only a new outcome is recorded"
	case to == "outcome not known":
		return "a known outcome does not go back to not known"
	case next.MerchantDomain != r.MerchantDomain:
		return "the shop differs"
	case r.Currency != "" && next.Currency != r.Currency:
		return "the currency differs"
	}
	return ""
}

// foundEntry is what one row of a host's list has been recorded as: the first
// record and the latest, which counts.
type foundEntry struct {
	first, latest foundRecord
	recordID      string // of latest
	earlierID     string // of the record latest updated, "" when none
}

// card is the latest record's card; once updated it says so after the status.
func (e foundEntry) card() foundCard {
	card := e.latest.card()
	if e.first.standing() == e.latest.standing() {
		return card
	}
	// validate has parsed both.
	day := func(at string) string {
		t, _ := time.Parse(time.RFC3339, at)
		return t.UTC().Format("Jan 2, 2006")
	}
	line := "Updated " + day(e.latest.FoundAt) + ". First recorded " + day(e.first.FoundAt) + " as " + e.first.standing() + "."
	card.Lines = slices.Insert(card.Lines, 4, line)
	return card
}

// foundEntries folds the log's records, oldest first, into one entry a row, in
// the order the rows were first recorded. A later record that may not follow
// the one before it is an error.
func foundEntries(records []foundRecord, sealed []evidencebook.Record) ([]foundEntry, error) {
	entries := []foundEntry{}
	at := map[[2]string]int{}
	for i, r := range records {
		key := [2]string{r.Source, r.SourceID}
		n, ok := at[key]
		if !ok {
			at[key] = len(entries)
			entries = append(entries, foundEntry{first: r, latest: r, recordID: sealed[i].RecordID})
			continue
		}
		if why := entries[n].latest.mayUpdate(r); why != "" {
			return nil, fmt.Errorf("%w: record %s of %s may not follow the one before it: %s", cli.ErrConflict, sealed[i].RecordID, foundLaterLogID, why)
		}
		entries[n].latest, entries[n].earlierID, entries[n].recordID = r, entries[n].recordID, sealed[i].RecordID
	}
	return entries, nil
}

// foundCountLine counts each kind, a zero count left out; "" when there is
// nothing.
func foundCountLine(records []foundRecord) string {
	n := map[string]int{}
	for _, r := range records {
		n[r.kind()]++
	}
	var parts []string
	for _, kind := range []string{foundPurchase, foundApproval, foundAttempt} {
		switch n[kind] {
		case 0:
		case 1:
			parts = append(parts, "1 "+kind)
		default:
			parts = append(parts, fmt.Sprintf("%d %ss", n[kind], kind))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	if last := len(parts) - 1; last > 0 {
		parts = append(parts[:last-1], parts[last-1]+" and "+parts[last])
	}
	return strings.Join(parts, ", ") + " found later"
}

// foundLaterRow picks the row id of an audit-host input that may be recorded
// as found later: a payment inside the period that the audit matches to no
// deal step. It returns too the latest earlier check of the same action, shop
// and amount, however long before: it cannot be told whether it was for this
// purchase, so the record names it and the card says so.
func foundLaterRow(records []dealExecutionRecord, approvals []dealHostApproval, steps []*dealCoverStep, from, to time.Time, window time.Duration, id string) (dealExecutionRecord, *dealCoverStep, error) {
	fail := func(msg string) (dealExecutionRecord, *dealCoverStep, error) {
		return dealExecutionRecord{}, nil, cli.InputError(msg)
	}
	var target *dealExecutionRecord
	seen := map[string]bool{}
	for i := range records {
		if seen[records[i].ID] {
			return fail("the executions file has two rows with id " + records[i].ID)
		}
		seen[records[i].ID] = true
		if records[i].ID == id {
			r := records[i]
			target = &r
		}
	}
	switch {
	case target == nil:
		return fail("the executions file has no row with id " + id)
	case target.Action != "pay":
		return fail("only a payment row can be recorded as found later")
	case target.at.Before(from) || !target.at.Before(to):
		return fail("row " + id + " is outside the period: give --from and --to as the audit that listed it did")
	}
	// The audit matches no step to a failed, declined or expired row. Here
	// one is matched by the audit's own rule, used by another row or not: the
	// card would say there was no deal check.
	if target.didNotHappen() {
		for _, s := range steps {
			unused := *s
			unused.used = false
			if unused.covers(*target, window) {
				return fail(fmt.Sprintf("row %s already has a deal record: %s, step %d (see `deal report`)", id, s.dealID, s.n))
			}
		}
	}
	var earlier *dealCoverStep
	for _, s := range steps {
		// An earlier check is named only for the same shop, both sides giving one.
		if s.kind == "check" && !s.at.After(target.at) && s.matchesFacts(*target) && target.MerchantDomain != "" && s.domain != "" &&
			(target.DealID == "" || target.DealID == s.dealID) && (earlier == nil || s.at.After(earlier.at)) {
			earlier = s
		}
	}
	// auditHostActions sorts its records and marks steps used: give it copies.
	copies := make([]*dealCoverStep, len(steps))
	for i, s := range steps {
		c := *s
		copies[i] = &c
	}
	result := auditHostActions(slices.Clone(records), approvals, copies, from, to, window)
	for _, key := range []string{"unrecorded", "failed_attempts"} {
		rows, ok := result[key].([]map[string]any)
		if !ok {
			return dealExecutionRecord{}, nil, errors.New("audit result has no " + key)
		}
		for _, row := range rows {
			if row["id"] == id {
				return *target, earlier, nil
			}
		}
	}
	return fail("row " + id + " already has a deal record (see `deal audit-host`)")
}

// foundRecordsOf reads the found-later log, verified as the shelf opens it. A
// record there of another type, or one the decoder refuses, is an error,
// never skipped. A store that has none holds no log: it is not created.
func (s *dealSession) foundRecordsOf(ctx context.Context) ([]foundEntry, error) {
	books, err := s.shelf.Books(ctx)
	if err != nil || !slices.Contains(books, foundLaterLogID) {
		return []foundEntry{}, err
	}
	book, err := s.shelf.Open(ctx, foundLaterLogID)
	if err != nil {
		return nil, err
	}
	stored, err := book.Query(ctx, evidencebook.Filter{})
	if err != nil {
		return nil, err
	}
	sort.Slice(stored, func(i, j int) bool { return stored[i].Seq < stored[j].Seq })
	records, sealed := []foundRecord{}, []evidencebook.Record{}
	for _, st := range stored {
		if st.Header.RecordType == evidencebook.RecordTypeIndexRoot {
			continue
		}
		if st.Header.RecordType != foundLaterRecordType || st.Header.EpistemicType != evidencebook.ProducerClaim {
			return nil, fmt.Errorf("%w: record %s of %s is not a %s record", cli.ErrConflict, st.RecordID, foundLaterLogID, foundLaterRecordType)
		}
		r, err := decodeFoundRecord(st.Header.Statement)
		if err != nil {
			return nil, fmt.Errorf("%w: record %s of %s: %v", cli.ErrConflict, st.RecordID, foundLaterLogID, err)
		}
		records, sealed = append(records, r), append(sealed, st)
	}
	// Nothing is shown that no checkpoint covers: an append that was
	// interrupted is covered here.
	if n := len(sealed); n > 0 {
		covered, err := book.CheckpointCovers(ctx, sealed[n-1].Seq)
		if err != nil {
			return nil, err
		}
		if !covered {
			if _, err = book.Checkpoint(ctx); err != nil {
				return nil, err
			}
		}
	}
	return foundEntries(records, sealed)
}

// sameFound reports whether two records say the same of a row, whenever each
// was found.
func sameFound(a, b foundRecord) bool {
	a.FoundAt, b.FoundAt = "", ""
	x, errX := json.Marshal(a)
	y, errY := json.Marshal(b)
	return errX == nil && errY == nil && string(x) == string(y)
}

// sealFoundRecord seals r under a checkpoint: the row's first record, or an
// update of it (mayUpdate). The same content again seals nothing, and a run
// that was interrupted after the append is completed by running it again.
func (s *dealSession) sealFoundRecord(ctx context.Context, r foundRecord) (_ foundEntry, existing bool, _ error) {
	fail := func(err error) (foundEntry, bool, error) { return foundEntry{}, false, err }
	if err := r.validate(); err != nil {
		return fail(cli.InputError("this row cannot be recorded as found later: " + err.Error()))
	}
	entries, err := s.foundRecordsOf(ctx)
	if err != nil {
		return fail(err)
	}
	// foundRecordsOf has covered whatever was appended before.
	entry := foundEntry{first: r, latest: r}
	for _, have := range entries {
		if have.latest.Source != r.Source || have.latest.SourceID != r.SourceID {
			continue
		}
		// The same row again keeps the earlier check noted before. An update
		// names the one that matches what it now says.
		again := r
		again.EarlierCheck = have.latest.EarlierCheck
		if sameFound(have.latest, again) {
			return have, true, nil
		}
		if why := have.latest.mayUpdate(r); why != "" {
			return fail(s.refusedUpdate(r.SourceID, why))
		}
		entry = foundEntry{first: have.first, latest: r, earlierID: have.recordID}
		break
	}
	book, err := s.shelf.Open(ctx, foundLaterLogID)
	if err != nil {
		return fail(err)
	}
	statement, err := json.Marshal(entry.latest)
	if err != nil {
		return fail(err)
	}
	record, err := book.Append(ctx, evidencebook.Entry{RecordType: foundLaterRecordType, EpistemicType: evidencebook.ProducerClaim, Statement: statement})
	if err != nil {
		return fail(err)
	}
	if _, err = book.Checkpoint(ctx); err != nil {
		return fail(err)
	}
	entry.recordID = record.RecordID
	return entry, false, nil
}

func foundOutput(e foundEntry) map[string]any {
	out := map[string]any{"record_id": e.recordID, "record": e.latest, "card": e.card()}
	if e.earlierID != "" {
		out["earlier_record_id"] = e.earlierID
	}
	return out
}

func dealFoundLaterCommand() *cobra.Command {
	group := &cobra.Command{Use: "found-later", Short: "Purchases, approvals and attempts in the host's own list that match no deal, recorded afterwards", Args: cli.NoArgs}
	group.AddCommand(dealFoundLaterAddCommand(), dealFoundLaterListCommand(), dealFoundLaterShowCommand())
	return group
}

func dealFoundLaterAddCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "add", Short: "Record one pay row of the host's list as found later (signs)", Long: `Record one pay row of the host's list as found later.

--executions is the file deal audit-host reads (skills/deal/AUDIT-HOST.md), and
--id one of its rows. Only a payment can be recorded, and only one audit-host
matches to no deal step: --from, --to and --window are audit-host's, with its
defaults. Give the period the audit that listed the row used: which row a deal
step accounts for depends on it. The record claims no offer, agreement,
seller or approval of yours, and is kept in your own store only.

A row recorded as outcome not known or approval seen is updated by adding it
again once the list shows another outcome, at the same shop and in the same
currency: the earlier record stays, and the card says when it changed.`, Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		path, _ := c.Flags().GetString("executions")
		id, _ := c.Flags().GetString("id")
		source, _ := c.Flags().GetString("source")
		window, _ := c.Flags().GetDuration("window")
		if source != foundSourceMuse && source != foundSourceGoose {
			return cli.InputError("--source must be " + foundSourceMuse + " or " + foundSourceGoose)
		}
		if id == "" {
			return cli.InputError("--id is required: a row's id in the executions file")
		}
		if window <= 0 {
			return cli.InputError("--window must be positive")
		}
		from, to, err := auditPeriod(c)
		if err != nil {
			return err
		}
		records, err := jsonlExecutionReader{path: path}.Read(c.Context())
		if err != nil {
			return err
		}
		return runDeal(c, false, func(ctx context.Context, s *dealSession, _ string, _ []sealedEvent) error {
			steps, err := s.allCoverSteps(ctx)
			if err != nil {
				return err
			}
			row, earlier, err := foundLaterRow(records, nil, steps, from, to, window, id)
			if err != nil {
				return err
			}
			entry, existing, err := s.sealFoundRecord(ctx, foundRecordOf(row, source, cli.Clock(), earlier))
			if err != nil {
				return err
			}
			out := foundOutput(entry)
			out["existing"] = existing
			return cli.Output(c, out)
		})
	}}
	cmd.Flags().String("executions", "", "deal-execution-record/v0 JSONL file of the agent host's executed tool calls (see skills/deal/AUDIT-HOST.md)")
	cmd.Flags().String("id", "", "The row's id in that file (required)")
	cmd.Flags().String("source", "", "Whose list the file came from: muse_stripe_link or goose_activity (required)")
	cmd.Flags().String("from", "", "Start of the period, RFC 3339 (default: 24 hours before --to)")
	cmd.Flags().String("to", "", "End of the period, RFC 3339, exclusive (default: now)")
	cmd.Flags().Duration("window", 30*time.Minute, "How far apart an action and its deal step may be when the record names no deal")
	return cmd
}

func dealFoundLaterListCommand() *cobra.Command {
	return &cobra.Command{Use: "list", Short: "Every purchase, approval and attempt recorded as found later, with how many of each", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		return runDeal(c, false, func(ctx context.Context, s *dealSession, _ string, _ []sealedEvent) error {
			entries, err := s.foundRecordsOf(ctx)
			if err != nil {
				return err
			}
			found, latest := []map[string]any{}, []foundRecord{}
			for _, e := range entries {
				found, latest = append(found, foundOutput(e)), append(latest, e.latest)
			}
			return cli.Output(c, map[string]any{"found": found, "say": foundCountLine(latest)})
		})
	}}
}

func dealFoundLaterShowCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "show", Short: "One record found later, and its page", Long: `One record found later.

--html writes its card as a page to a new file: one local file of your own,
with no script and no request to anywhere. It is not a receipt, since the
audit matched this payment to no deal step, and there is no copy of it for
anyone else.`, Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		source, _ := c.Flags().GetString("source")
		id, _ := c.Flags().GetString("id")
		if source == "" || id == "" {
			return cli.InputError("--source and --id are required")
		}
		html, _ := c.Flags().GetString("html")
		if c.Flags().Changed("html") {
			if html == "" {
				return cli.InputError("--html needs the name of a new file")
			}
			if _, err := os.Lstat(html); err == nil {
				return cli.InputError("--html " + html + " already exists: it names a new file")
			}
		}
		return runDeal(c, false, func(ctx context.Context, s *dealSession, _ string, _ []sealedEvent) error {
			entries, err := s.foundRecordsOf(ctx)
			if err != nil {
				return err
			}
			for _, e := range entries {
				if e.latest.Source != source || e.latest.SourceID != id {
					continue
				}
				out := foundOutput(e)
				if html == "" {
					return cli.Output(c, out)
				}
				// The page is drawn from the card this output carries.
				page, err := foundPageHTML(out["card"].(foundCard))
				if err != nil {
					return err
				}
				if err := cli.AtomicFile(html, page, false); err != nil {
					return err
				}
				out["html"] = html
				return cli.Output(c, cli.Speak(out, s.p, func(w cli.Wording) cli.Narration { return report(w, nil, html) }))
			}
			return cli.InputError("nothing is recorded as found later for " + source + " " + id)
		})
	}}
	cmd.Flags().String("source", "", "Whose list: muse_stripe_link or goose_activity")
	cmd.Flags().String("id", "", "The row's id in that list")
	cmd.Flags().String("html", "", "Also write the record's page to this new file (your own copy)")
	return cmd
}
