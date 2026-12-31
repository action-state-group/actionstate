// SPDX-License-Identifier: Apache-2.0

package deal

// An errand is what a person asked for before there is any offer: their words,
// sealed as messages in the journal under an errand id (actionstate#4567). It
// is not a deal, and no command that takes a deal id takes it.

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/actionstate/engine/go/admission"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

var errandIDPattern = regexp.MustCompile(`^errand-[0-9a-f]{16}$`)

const (
	errandState = "no_offer"
	// errandOffered is an errand whose offer is a deal of its own.
	errandOffered = "offer_recorded"
	// unattachedID keeps the shop's papers that belong to no errand. It is
	// not an errand: --deal never takes it.
	unattachedID    = dealapi.ErrandPrefix + "unattached"
	unattachedState = "unattached"
)

type errandNote struct {
	At    string `json:"at"`
	From  string `json:"from"`
	Words string `json:"words,omitempty"`
	// Email is set on an email: the domain it says it is from, and whether
	// its sender could be checked.
	Email *errandEmail `json:"email,omitempty"`
}

type errandEmail struct {
	FromDomain    string `json:"from_domain,omitempty"`
	SenderChecked bool   `json:"sender_checked"`
}

// errandFiled is where a paper was put and on what ground. A matching name,
// item, amount or sender is never a ground (actionstate#4567).
type errandFiled struct {
	In     string `json:"in"`
	Ground string `json:"ground"`
	Hint   string `json:"hint,omitempty"`
}

type errandAnswer struct {
	dealListing
	Filed *errandFiled `json:"filed,omitempty"`
	// Deal is the offer the program wrote from what the shop stated, and
	// Held why it wrote none.
	Deal string `json:"offer_deal_id,omitempty"`
	Held string `json:"held,omitempty"`
}

// noteErrand is `deal note --from`: it begins an errand, or adds to the one
// --deal names.
func noteErrand(c *cobra.Command) (err error) {
	var other []string
	c.Flags().Visit(func(f *pflag.Flag) {
		if c.LocalNonPersistentFlags().Lookup(f.Name) != nil && !slices.Contains([]string{"from", "words", "input", "deal", "email", "key-record", "dmarc-record"}, f.Name) {
			other = append(other, "--"+f.Name)
		}
	})
	if len(other) > 0 {
		return cli.InputError("--from goes with --words, --input or --email, and --deal, not " + strings.Join(other, ", "))
	}
	from, _ := c.Flags().GetString("from")
	words, _ := c.Flags().GetString("words")
	emailPath, _ := c.Flags().GetString("email")
	keyPath, _ := c.Flags().GetString("key-record")
	dmarcPath, _ := c.Flags().GetString("dmarc-record")
	said := strings.TrimSpace(words)
	inputPath, _ := c.Flags().GetString("input")
	var stated *statedOffer
	if inputPath != "" {
		if from != "shop" || words != "" || emailPath != "" || keyPath != "" || dmarcPath != "" {
			return cli.InputError("--input is what the shop stated, alone: it goes with --from shop and --deal")
		}
		if id, _ := c.Flags().GetString("deal"); id == "" {
			return cli.InputError("--input records the shop's offer for an errand, and no errand is named")
		}
		raw, err := cli.ReadInput(inputPath)
		if err != nil {
			return err
		}
		if stated, err = readStatedOffer(raw); err != nil {
			return err
		}
		words = string(raw)
		said = words
	}
	switch {
	case from != "person" && from != "shop":
		return cli.InputError("--from must be person or shop")
	case emailPath != "" && from != "shop":
		return cli.InputError("--email goes with --from shop")
	case emailPath == "" && (keyPath != "" || dmarcPath != ""):
		return cli.InputError("--key-record and --dmarc-record go with --email")
	case emailPath != "" && words != "":
		return cli.InputError("--words and --email are two things, and a call records one")
	case emailPath == "" && (said == "" || said == wordsPlaceholder):
		return cli.InputError("--from " + from + " needs what was said: --words, or for the shop --email")
	}
	// The sender is checked before the store is locked, as `note --kind
	// evidence --email` does.
	ev := dealEvent{Kind: "message", Message: &dealMessage{From: "user", Text: words}}
	paper := words
	if from == "shop" {
		ev.Message.From = "counterparty"
	}
	if emailPath != "" {
		var deferred *keysUnreachableError
		ev.Evidence = &dealEvidence{About: "a paper from the shop", Source: "merchant_email"}
		if err := attachEmail(ev.Evidence, emailPath, keyPath, dmarcPath); err != nil && !errors.As(err, &deferred) {
			return err
		}
		if deferred != nil {
			// The keys could not be read: the mail is kept as it was read,
			// its sender unchecked.
			ev.Evidence.Email = &merchantEmail{Raw: deferred.raw}
		}
		// A commitment is over text: the mail's exact bytes, in base64url, so
		// one that is not UTF-8 is bound as it came.
		paper = base64.RawURLEncoding.EncodeToString(ev.Evidence.Email.Raw)
	}
	id, _ := c.Flags().GetString("deal")
	if id != "" && !errandIDPattern.MatchString(id) {
		return cli.InputError("--from adds to an errand: --deal is its errand- id, or left out to begin one")
	}
	p, err := cli.Selected(c)
	if err != nil {
		return err
	}
	ctx := c.Context()
	s, err := openDealSession(ctx, p)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, s.close()) }()
	if _, err := s.requireV1(ctx); err != nil {
		return err
	}
	st, err := s.dealStore(ctx)
	if err != nil {
		return err
	}
	before, err := s.errandListings(ctx, nil)
	if err != nil {
		return err
	}
	var filed *errandFiled
	switch {
	case id != "":
		if !slices.ContainsFunc(before, func(l dealListing) bool { return l.DealID == id }) {
			return cli.InputError("unknown errand: " + id)
		}
		if from == "shop" {
			filed = &errandFiled{In: id, Ground: "you named it"}
		}
	case from == "person":
		raw := make([]byte, 8)
		if _, err = rand.Read(raw); err != nil {
			return err
		}
		id = dealapi.ErrandPrefix + hex.EncodeToString(raw)
	default:
		filed = filePaper(before, ev.Evidence)
		id = filed.In
	}
	nonce := make([]byte, 32)
	if _, err = rand.Read(nonce); err != nil {
		return err
	}
	commitment, err := dealprofile.CommitText(hex.EncodeToString(nonce), paper)
	if err != nil {
		return err
	}
	producer := currentProducer()
	steps, err := st.SealJournal(ctx, id, dealapi.JournalStep{Kind: "message", Build: func(f dealapi.StepFacts) (dealapi.StepParts, error) {
		e := ev
		e.N, e.At, e.Prev, e.DealID = f.N, f.At, f.Prev, id
		e.Nonces = map[string]string{"content": hex.EncodeToString(nonce)}
		local, err := json.Marshal(e)
		if err != nil {
			return dealapi.StepParts{}, err
		}
		return dealapi.StepParts{Local: local, Record: &dealapi.JournalRecord{
			RecordType: xdealv1.TypeMessage,
			Block: map[string]any{"commit_alg": dealprofile.CommitAlg,
				"producer": map[string]any{"name": producer.Name, "version": producer.Version, "commit": producer.Commit}},
			Body: map[string]any{"from": e.Message.From, "content_commitment": commitment},
		}}, nil
	}})
	if err != nil {
		return libErr(err)
	}
	listings, err := s.errandListings(ctx, nil)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(listings, func(l dealListing) bool { return l.DealID == id })
	if i < 0 || len(steps) != 1 {
		return cli.ErrConflict
	}
	answer := errandAnswer{dealListing: listings[i], Filed: filed}
	if stated != nil {
		if answer.Deal, answer.Held, err = s.offerFromStatement(c, id, stated); err != nil {
			return err
		}
		if answer.Deal != "" {
			answer.State, answer.Offer = errandOffered, answer.Deal
		}
	}
	return json.NewEncoder(c.OutOrStdout()).Encode(answer)
}

// errandListings are the store's errands, oldest first; with in, those with
// something said in the range, holding nothing said at or after its end.
func (s *dealSession) errandListings(ctx context.Context, in *dealListBounds) (_ []dealListing, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT deal_id, local FROM deal_v1_events WHERE deal_id LIKE ? ORDER BY deal_id, n`, dealapi.ErrandPrefix+"%")
	if err != nil {
		if strings.Contains(err.Error(), "no such table") {
			return nil, nil
		}
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	var out []dealListing
	within := map[string]bool{}
	for rows.Next() {
		var id, local string
		if err := rows.Scan(&id, &local); err != nil {
			return nil, err
		}
		var ev dealEvent
		if err := json.Unmarshal([]byte(local), &ev); err != nil || ev.Message == nil {
			return nil, errors.Join(cli.ErrConflict, err)
		}
		at, err := time.Parse(time.RFC3339, ev.At)
		if err != nil {
			return nil, errors.Join(cli.ErrConflict, err)
		}
		if in != nil && !in.until.IsZero() && !at.Before(in.until) {
			continue
		}
		if len(out) == 0 || out[len(out)-1].DealID != id {
			l := dealListing{DealID: id, Kind: "errand", State: errandState, OpenedAt: ev.At}
			if id == unattachedID {
				l.Kind, l.State = "paper", unattachedState
			}
			out = append(out, l)
		}
		l := &out[len(out)-1]
		l.LastRecordAt = ev.At
		note := errandNote{At: ev.At, From: "person", Words: ev.Message.Text}
		if ev.Message.From == "counterparty" {
			note.From = "shop"
		}
		if ev.Evidence != nil && ev.Evidence.Email != nil {
			note.Email = &errandEmail{FromDomain: ev.Evidence.Email.DKIM.FromDomain, SenderChecked: senderChecked(ev.Evidence)}
		}
		l.Noted = append(l.Noted, note)
		if in != nil && in.contains(at) {
			within[id] = true
		}
	}
	if in != nil {
		out = slices.DeleteFunc(out, func(l dealListing) bool { return !within[l.DealID] })
	}
	slices.SortStableFunc(out, func(a, b dealListing) int { return strings.Compare(a.OpenedAt, b.OpenedAt) })
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		var offer, madeAt string
		err := s.db.QueryRowContext(ctx, `SELECT deal_id, made_at FROM deal_errand_deals WHERE errand_id=? AND deal_id<>''`, out[i].DealID).Scan(&offer, &madeAt)
		switch {
		case err == nil:
			at, err := time.Parse(time.RFC3339, madeAt)
			if err != nil {
				return nil, err
			}
			// A past list names only what was there then.
			if in == nil || in.until.IsZero() || at.Before(in.until) {
				out[i].Offer, out[i].State = offer, errandOffered
			}
		case errors.Is(err, sql.ErrNoRows), strings.Contains(err.Error(), "no such table"):
		default:
			return nil, err
		}
	}
	return out, nil
}

// senderChecked is that the mail's own domain signed it, under a key read
// from DNS and not one handed in.
func senderChecked(ev *dealEvidence) bool {
	return ev.Verified && ev.Email.KeySource == "dns"
}

// filePaper is a shop's paper with no errand named. An errand holds no
// identifier a shop knows until it has an offer, so it is filed under none; a
// checked sender is said and files nothing.
func filePaper(errands []dealListing, ev *dealEvidence) *errandFiled {
	out := &errandFiled{In: unattachedID, Ground: "no errand was named"}
	if ev == nil || !senderChecked(ev) {
		return out
	}
	for _, l := range errands {
		if l.DealID != unattachedID && slices.ContainsFunc(l.Noted, func(n errandNote) bool {
			return n.Email != nil && n.Email.SenderChecked && n.Email.FromDomain == ev.Email.DKIM.FromDomain
		}) {
			out.Hint = "same checked sender as " + l.DealID + "; that alone does not file it there"
			break
		}
	}
	return out
}

// statedOffer is what a shop stated of its offer, as the assistant read it
// there: nothing in it is worked out. pay_by is a date the shop gave.
type statedOffer struct {
	Item       string `json:"item"`
	PriceMinor int64  `json:"price_minor"`
	Currency   string `json:"currency"`
	Quantity   *int64 `json:"quantity,omitempty"`
	PaidBy     string `json:"paid_by,omitempty"`
	PayBy      string `json:"pay_by,omitempty"`
	// PaymentTerm is the payment term the shop stated, on an invoice.
	PaymentTerm string `json:"payment_term,omitempty"`
}

func readStatedOffer(raw []byte) (*statedOffer, error) {
	var o statedOffer
	if err := cli.DecodeJSONAs("--input", raw, &o); err != nil {
		return nil, err
	}
	if strings.TrimSpace(o.Item) == "" || o.PriceMinor <= 0 || o.Currency == "" {
		return nil, cli.InputError("an offer the shop stated has its item, price_minor and currency")
	}
	if o.PayBy != "" {
		at, err := time.Parse(time.RFC3339, o.PayBy)
		if err != nil {
			return nil, cli.InputError("pay_by is a time with its offset (2026-10-01T00:00:00Z)")
		}
		o.PayBy = at.UTC().Truncate(time.Second).Format(time.RFC3339)
	}
	return &o, nil
}

const (
	agreeWithin   = 24 * time.Hour
	disputeWindow = 72 * time.Hour
	// maxSafeAmount is the largest integer every reader of a record holds exactly.
	maxSafeAmount = 1<<53 - 1
	// datesNotStated is the condition of the offer that names the dates the
	// shop did not state, so none of them reads as its word.
	datesNotStated = "dates_not_stated_by_seller"
)

// offerFromStatement writes the offer a shop with no records stated, as the
// buyer's record to no key, under the rules the person approved. It seals no
// agreement: that takes the person's yes. It returns the errand's deal, or why
// there is none yet.
func (s *dealSession) offerFromStatement(c *cobra.Command, errand string, o *statedOffer) (dealID, held string, err error) {
	ctx := c.Context()
	// The offer is kept here before it is sealed, so a run that stopped makes
	// the same one again, whatever has changed since.
	if _, err = s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS deal_errand_deals (errand_id TEXT PRIMARY KEY, deal_id TEXT NOT NULL, statement TEXT NOT NULL, body BLOB NOT NULL, made_at TEXT NOT NULL)`); err != nil {
		return "", "", err
	}
	statement, err := json.Marshal(o)
	if err != nil {
		return "", "", err
	}
	var was string
	var body []byte
	err = s.db.QueryRowContext(ctx, `SELECT deal_id, statement, body FROM deal_errand_deals WHERE errand_id=?`, errand).Scan(&dealID, &was, &body)
	stopped := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", "", err
	}
	if stopped && was != string(statement) {
		held = "this errand already has an offer from an earlier statement; the shop's new statement is kept beside it"
	}
	if dealID != "" {
		if held == "" {
			held = "this errand already has an offer"
		}
		return dealID, held, nil
	}
	if on, err := s.sellersOn(); err != nil || on {
		return "", "this profile keeps a store for each seller, and an errand does not choose one yet", err
	}
	now := cli.Clock().UTC().Truncate(time.Second)
	if !stopped {
		if body, held, err = s.statedOfferBody(ctx, o, now); err != nil || held != "" {
			return "", held, err
		}
	}
	var propose xdealv1.ProposeBody
	if err = cli.DecodeJSONAs("the offer", body, &propose); err != nil {
		return "", "", err
	}
	if err = s.ensureV1Tables(ctx); err != nil {
		return "", "", err
	}
	if !stopped {
		if err = s.counterWithinLimit(ctx, &propose); err != nil {
			return "", "", sayRulesRefusal(c, s.p, err)
		}
		if _, err = s.db.ExecContext(ctx, `INSERT INTO deal_errand_deals (errand_id, deal_id, statement, body, made_at) VALUES (?, '', ?, ?, ?)`, errand, string(statement), body, now.Format(time.RFC3339)); err != nil {
			return "", "", err
		}
	}
	request := v1Request([]byte("errand-offer"), []byte(errand))
	sent, err := s.store.Offer(ctx, propose, request)
	if err != nil {
		// Where the library kept nothing, the next statement starts afresh.
		_, derr := s.db.ExecContext(ctx, `DELETE FROM deal_errand_deals WHERE errand_id=? AND deal_id='' AND NOT EXISTS (SELECT 1 FROM deal_sent WHERE request_digest=?)`, errand, request)
		return "", "", errors.Join(libErr(err), derr)
	}
	// When it was offered is the record's time, not this run's.
	rec, err := s.offerByDigest(ctx, sent.Digest)
	if err != nil || rec == nil {
		return "", "", errors.Join(err, fmt.Errorf("the offer %s was sealed and is not held", sent.Digest))
	}
	_, err = s.db.ExecContext(ctx, `UPDATE deal_errand_deals SET deal_id=?, made_at=? WHERE errand_id=?`, sent.DealID, rec.Record.Block.At, errand)
	return sent.DealID, held, err
}

// statedOfferBody is the offer for what the shop stated, under the rules the
// person approved, or why there is none yet.
func (s *dealSession) statedOfferBody(ctx context.Context, o *statedOffer, now time.Time) (_ []byte, held string, err error) {
	digest, held, err := s.approvedRules(ctx, o.PaidBy)
	if err != nil || held != "" {
		return nil, held, err
	}
	agreeBy := now.Add(agreeWithin)
	due, unstated := agreeBy, []string{"agree_by", "due", "window_end"}
	if o.PayBy != "" {
		if due, err = time.Parse(time.RFC3339, o.PayBy); err != nil {
			return nil, "", err
		}
		unstated = []string{"agree_by", "window_end"}
		if !due.After(now) {
			return nil, "the date the shop gave for paying has passed", nil
		}
		// No yes is taken after the date to pay by.
		if due.Before(agreeBy) {
			agreeBy = due
		}
	}
	amount, ok := orderTotal(&o.PriceMinor, statedQuantity(o.Quantity))
	if !ok || *amount > maxSafeAmount {
		return nil, "", cli.InputError("price_minor times quantity is no amount that can be held")
	}
	conditions := map[string]string{datesNotStated: strings.Join(unstated, ", ")}
	if o.PaymentTerm != "" {
		conditions["payment_term"] = o.PaymentTerm
	}
	body, err := json.Marshal(map[string]any{
		"role": "buyer", "to": nil,
		"terms":       map[string]any{"item": o.Item, "price_minor": o.PriceMinor, "currency": o.Currency, "quantity": o.Quantity, "conditions": conditions},
		"pack_digest": digest,
		"agree_by":    agreeBy.Format(time.RFC3339),
		"terms_rows": map[string]any{"named": map[string]any{}, "rows": []any{map[string]any{
			"id": "paid_as_agreed", "owed_by": "buyer", "recomputed": true,
			"owed": map[string]any{"amount_minor": *amount, "currency": o.Currency},
			"due":  map[string]any{"at": due.Format(time.RFC3339)}, "window_end": map[string]any{"at": due.Add(disputeWindow).Format(time.RFC3339)},
		}}},
		"adjudicator": nil, "forums": []string{}, "witnesses": []any{},
	})
	if err != nil {
		return nil, "", err
	}
	if o.Quantity == nil {
		body = bytes.Replace(body, []byte(`,"quantity":null`), nil, 1)
	}
	return body, "", nil
}

// approvedRules is the digest of the rules pack this order is under, as
// `deal pack status` reads it, or why there is none to write an offer under.
func (s *dealSession) approvedRules(ctx context.Context, paidBy string) (digest, held string, err error) {
	checker, err := s.packChecker(ctx)
	if err != nil {
		return "", "", err
	}
	entries, err := s.packEntries(ctx, checker)
	if err != nil {
		return "", "", err
	}
	standing := func(p *admission.Pack) (packStanding, error) { return s.packStanding(ctx, checker, entries, p) }
	retail, err := packState("retail", standing)
	if err != nil {
		return "", "", err
	}
	business, err := packState("business", standing)
	if err != nil {
		return "", "", err
	}
	switch a := choosePack(retail, business, paidBy); {
	case a.state == packNeedsRail:
		return "", "how the order is paid decides which rules it is under, and it was not stated", nil
	case a.state == packApproved && a.stop == "":
		return a.digest, "", nil
	}
	return "", "the person has approved no rules that an order paid this way can be offered under", nil
}
