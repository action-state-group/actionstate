// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/actionstate/deal/go/rowstatus"
	"github.com/action-state-group/actionstate/engine/go/admission"
	"github.com/action-state-group/actionstate/engine/go/canon"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// `deal admit --pack` (docs/design/retail-rules-pack.md section 5): the
// plugin evaluates the retail pack itself, from facts already sealed in the
// deal and from the person's own records, and takes no verdict from the
// agent. Each evaluation is kept as a local `admission` event of the deal,
// written before the admit it names is sealed, so a run that stops between
// the two finishes with the same bytes and never evaluates again.

// dealAdmission is an admission event: one evaluation under a retail pack.
type dealAdmission struct {
	// Output is the decision in the form `capsule-engine admission
	// evaluate --admit` prints it, admit body included when it has one.
	Output json.RawMessage `json:"output"`
	// Inputs are what the pack was evaluated on, in capsule-engine's input
	// form (admission.DecodeInputs reads them back).
	Inputs json.RawMessage `json:"inputs"`
	// AdmitAt and AdmitDigest are the admit record's time and digest: set
	// only when the decision admits the deal. The admit sealed is the record
	// these make, and no other.
	AdmitAt     string `json:"admit_at,omitempty"`
	AdmitDigest string `json:"admit_digest,omitempty"`
	PackID      string `json:"pack_id"`
	PackDigest  string `json:"pack_digest"`
	// Approval is the check-log record of the person's approval the
	// evaluation ran under.
	Approval string `json:"approval"`
	// Intent is the digest of the deal's intent whose limit was read, ""
	// when the opening's.
	Intent       string `json:"intent,omitempty"`
	CardReceived bool   `json:"card_received"`
	// Shop is the identity keys of the shop the opening names, as the deny
	// list and the own book matched it.
	Shop []string `json:"shop"`
}

// retailAdmitDisabled is 3a's refusal in `deal agree`: no retail admit is
// cited until the pay check re-evaluates the checkout (the
// admission_not_covering hold), so none can reach a payment.
const retailAdmitDisabled = "this deal's admission decision is under the retail rules pack, and an agreement on a retail admission is not enabled yet: " +
	"it needs the pay check that holds a checkout the admission does not cover, which ships in a later capsulectl-deal. Stop and tell the person"

// cardNotSupported is the refusal of --card until served cards are verified.
const cardNotSupported = "--card is not supported yet: this capsulectl-deal cannot verify a shop's served History card. Run `deal admit --pack` without --card; a shop's card is read by a later capsulectl-deal"

// readPackEntries reads the check log's pack records; a seam for tests.
var readPackEntries = (*dealSession).packEntries

// admissionStored runs after an admission event is stored and before its
// admit is sealed; a seam for tests, which stop a run there.
var admissionStored = func() error { return nil }

func (s *dealSession) admitPack(ctx context.Context, c *cobra.Command, dealID string, p *admission.Pack) error {
	if _, err := s.requireMigrated(ctx); err != nil {
		return err
	}
	if err := s.ensureV1Tables(ctx); err != nil {
		return err
	}
	d, err := s.v1DealOf(ctx, dealID)
	if err != nil {
		return libErr(err)
	}
	if d == nil {
		return cli.InputError("deal " + dealID + " is not an x-deal-v1 deal this profile holds: make or receive its offer first")
	}
	checker, err := s.packChecker(ctx)
	if err != nil {
		return err
	}
	entries, err := readPackEntries(s, ctx, checker)
	if err != nil {
		return cli.Hint(cli.ErrRefused, "no retail order is admitted: "+err.Error())
	}
	approval, err := s.standingApproval(ctx, checker, entries, p)
	if err != nil {
		return err
	}
	events, err := s.v1Events(ctx, dealID)
	if err != nil {
		return err
	}
	// A run that stopped after its admission event finishes it: the admit
	// the event names is sealed from the stored bytes, never evaluated
	// again, and only while the approval it ran under still stands.
	if ev := admittingEvent(events); ev != nil {
		if ev.PackDigest != p.Digest {
			return cli.InputError("deal " + dealID + " was already admitted under " + ev.PackID + " at digest " + ev.PackDigest + ": a deal has one admission decision")
		}
		if approval == "" || approval != ev.Approval {
			return cli.Hint(cli.ErrRefused, "the approval this deal's admission ran under was withdrawn, so its admit is not sealed: start a new deal once the person approves the retail rules again")
		}
		// A shop denied since the evaluation is refused too: the person's
		// latest word on the shop holds until the admit is sealed.
		if list := s.readDenyList(ctx, checker, entries); !list.held || list.denies(ev.Shop) {
			return cli.Hint(cli.ErrRefused, "the shop was put on the person's deny list after this deal was evaluated, so its admit is not sealed")
		}
		return s.sealAdmission(ctx, c, dealID, *ev)
	}
	if approval == "" {
		return cli.Hint(cli.ErrRefused, "the person has not approved "+p.ID+" (or withdrew it): run `deal pack approve --pack PACK` and have them answer it, then admit again")
	}
	list := s.readDenyList(ctx, checker, entries)
	if !list.held {
		return cli.Hint(cli.ErrRefused, "the person's deny list cannot be read (none is held), so no retail order is admitted: run `deal pack approve --pack PACK` again")
	}
	facts, err := s.retailFacts(ctx, d, events)
	if err != nil {
		return err
	}
	facts.wire.Operator.DenyListed = list.denies(facts.shop)
	own, err := s.ownHistory(ctx, dealID, facts.shop)
	if err != nil {
		return err
	}
	facts.wire.Own = own
	inputs, err := json.Marshal(facts.wire)
	if err != nil {
		return err
	}
	in, err := admission.DecodeInputs(inputs)
	if err != nil {
		return fmt.Errorf("the admission inputs this deal gives cannot be read: %w", err)
	}
	dec := admission.Evaluate(p, in)
	ev := dealAdmission{Inputs: inputs, PackID: p.ID, PackDigest: p.Digest, Approval: approval, Intent: facts.intent, Shop: facts.shop}
	if dec.CardReceived != nil {
		ev.CardReceived = *dec.CardReceived
	}
	at := cli.Clock().UTC().Truncate(time.Second)
	var refs *admission.AdmitRefs
	if dec.AdmitsDeal {
		nonce := make([]byte, 32)
		if _, err := rand.Read(nonce); err != nil {
			return err
		}
		refs = &admission.AdmitRefs{Asks: []string{}, Answers: []string{}, NoCard: true, Nonce: hex.EncodeToString(nonce)}
	}
	out, err := retailEngineOutput(dec, refs)
	if err != nil {
		return err
	}
	ev.Output = out
	digest := blockDigest(dec)
	if dec.AdmitsDeal {
		ev.AdmitAt = at.Format(time.RFC3339)
		if ev.AdmitDigest, err = admitRecordDigest(out, at); err != nil {
			return err
		}
		digest = ev.AdmitDigest
	}
	if _, err := s.storeV1(ctx, dealID, s.v1LocalStep(dealID, events, dealEvent{Kind: "admission", Admission: &ev}, at.Format(time.RFC3339), digest)); err != nil {
		return err
	}
	if err := admissionStored(); err != nil {
		return err
	}
	if !dec.AdmitsDeal {
		if err := cli.Output(c, admissionResult(dealID, ev, dec.Verdict, "")); err != nil {
			return err
		}
		return cli.Hint(cli.ErrRefused, "the retail rules do not admit this order ("+dec.Verdict+"): no admit was sealed, and the deal cannot be agreed")
	}
	return s.sealAdmission(ctx, c, dealID, ev)
}

// sealAdmission seals the admit an admission event names, from its stored
// bytes, through the existing binding (Store.Admit), and checks the digest
// sealed is the event's.
func (s *dealSession) sealAdmission(ctx context.Context, c *cobra.Command, dealID string, ev dealAdmission) error {
	at, err := time.Parse(time.RFC3339, ev.AdmitAt)
	if err != nil {
		return fmt.Errorf("deal %s's admission event has no readable admit time: %w", dealID, err)
	}
	if d, err := admitRecordDigest(ev.Output, at); err != nil || d != ev.AdmitDigest {
		return fmt.Errorf("deal %s's admission event does not make the admit it names (%s): %v", dealID, ev.AdmitDigest, err)
	}
	a, err := dealapi.ParseAdmission(ev.Output, at)
	if err != nil {
		return libErr(err)
	}
	digest, err := s.store.Admit(ctx, dealID, a)
	if err != nil {
		return admitErr(err)
	}
	if digest != ev.AdmitDigest {
		return fmt.Errorf("deal %s: the admit sealed (%s) is not the one its admission event names (%s)", dealID, digest, ev.AdmitDigest)
	}
	var out struct {
		Verdict string `json:"verdict"`
	}
	_ = json.Unmarshal(ev.Output, &out) // the output was parsed above
	return cli.Output(c, admissionResult(dealID, ev, out.Verdict, digest))
}

func admissionResult(dealID string, ev dealAdmission, verdict, admit string) map[string]any {
	m := map[string]any{"deal_id": dealID, "pack_id": ev.PackID, "pack_digest": ev.PackDigest, "verdict": verdict,
		"card_received": ev.CardReceived, "decision": json.RawMessage(ev.Output)}
	if admit != "" {
		m["admit"] = admit
	}
	return m
}

// admittingEvent is the deal's admission event that names an admit, nil when
// none does.
func admittingEvent(events []sealedEvent) *dealAdmission {
	for _, e := range events {
		if e.Event.Kind == "admission" && e.Event.Admission != nil && e.Event.Admission.AdmitDigest != "" {
			return e.Event.Admission
		}
	}
	return nil
}

// admitRecordDigest is the digest of the x-deal-v1 admit record the output's
// admit body makes at at, as ParseAdmission builds it.
func admitRecordDigest(output []byte, at time.Time) (string, error) {
	var out struct {
		Admit json.RawMessage `json:"admit"`
	}
	if err := json.Unmarshal(output, &out); err != nil {
		return "", err
	}
	doc := []byte(`{"x-deal-v1":{"profile":"` + xdealv1.Profile + `","canonicalization":"` + xdealv1.Canonicalization + `","record_type":"` + xdealv1.TypeAdmit + `","at":"` + at.UTC().Format(time.RFC3339) + `"},"body":`)
	doc = append(append(doc, out.Admit...), '}')
	_, digest, err := xdealv1.Encode(json.RawMessage(doc))
	return digest, err
}

// retailEngineOutput is the decision as `capsule-engine admission evaluate
// --admit` prints it (engine/go/cmd/capsule-engine/main.go, encode): the
// members ParseAdmission reads and the decision block. refs is nil for a
// decision that does not admit the deal: it has no admit body.
func retailEngineOutput(d admission.Decision, refs *admission.AdmitRefs) ([]byte, error) {
	block, err := canon.JCS(d.Block())
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256([]byte(block))
	type row struct {
		Row         string `json:"row"`
		Result      string `json:"result"`
		Effect      string `json:"effect"`
		Count       *int64 `json:"count,omitempty"`
		Denominator *int64 `json:"denominator,omitempty"`
		Reason      string `json:"reason,omitempty"`
	}
	o := map[string]any{"verdict": d.Verdict, "source": d.Source, "tier": nil, "band": nil,
		"pack": map[string]string{"id": d.Pack.ID, "digest": d.Pack.Digest}, "block": block, "block_sha256": hex.EncodeToString(sum[:]),
		"asks": []any{}}
	if d.Tier != "" {
		o["tier"] = d.Tier
	}
	if d.Band != nil {
		o["band"] = map[string]any{"currency": d.Band.Currency, "decade": d.Band.Decade}
	}
	if d.CardReceived != nil {
		o["card_received"] = *d.CardReceived
	}
	rows := []row{}
	for _, r := range d.Rows {
		rows = append(rows, row{Row: r.Row, Result: r.Result, Effect: r.Effect, Count: r.Count, Denominator: r.Denominator, Reason: r.Reason})
	}
	o["rows"] = rows
	for _, a := range d.Asks {
		o["asks"] = append(o["asks"].([]any), map[string]any{"row": a.Row, "derivation": a.Derivation, "deadline_s": a.DeadlineS})
	}
	if refs != nil {
		o["admits_deal"] = d.AdmitsDeal
		body, err := d.Admit(*refs)
		if err != nil {
			return nil, err
		}
		s, err := canon.JCS(body)
		if err != nil {
			return nil, err
		}
		o["admit"] = json.RawMessage(s)
	}
	return json.Marshal(o)
}

func blockDigest(d admission.Decision) string {
	block, err := canon.JCS(d.Block())
	if err != nil {
		return ""
	}
	sum := sha256.Sum256([]byte(block))
	return hex.EncodeToString(sum[:])
}

// retailWire is the part of capsule-engine's input form the plugin fills:
// the deal's own facts, the person's book with the shop and their deny list.
// No card member: a card is not read yet, which the pack reads as no card
// received.
type retailWire struct {
	Now        string        `json:"now"`
	Amount     string        `json:"amount"`
	Currency   string        `json:"currency"`
	Payment    retailPayment `json:"payment"`
	BuyerLimit *retailLimit  `json:"buyer_limit"`
	Own        *retailOwn    `json:"own"`
	Operator   struct {
		DenyListed bool `json:"deny_listed"`
	} `json:"operator"`
}

type retailPayment struct {
	Rail       *string `json:"rail"`
	Refundable *bool   `json:"refundable"`
}

type retailLimit struct {
	Amount   string `json:"amount"`
	Currency string `json:"currency"`
}

type retailOwn struct {
	Exchanges   int64           `json:"exchanges"`
	Settled     int64           `json:"settled"`
	HeldHalves  int64           `json:"held_halves"`
	Conflicting int64           `json:"conflicting"`
	Verdicts    []retailVerdict `json:"verdicts"`
}

type retailVerdict struct {
	At          string `json:"at"`
	Adverse     bool   `json:"adverse"`
	Final       bool   `json:"final"`
	Adjudicator string `json:"adjudicator"`
}

type retailDealFacts struct {
	wire   retailWire
	shop   []string
	intent string
}

// retailFacts reads the deal's sealed facts: the offer's price and currency,
// the opening's recourse and counterparty, and the limit in force from the
// intents (the asked currency, else the opening's, each at its own scale).
func (s *dealSession) retailFacts(ctx context.Context, d *v1Deal, events []sealedEvent) (retailDealFacts, error) {
	var f retailDealFacts
	st, err := foldDeal(events)
	if err != nil {
		return f, err
	}
	if d.OfferDigest == "" {
		return f, cli.InputError("deal " + d.DealID + " has no offer: make or receive its offer first")
	}
	offer, err := s.offerByDigest(ctx, d.OfferDigest)
	if err != nil {
		return f, libErr(err)
	}
	if offer == nil {
		return f, cli.InputError("deal " + d.DealID + "'s offer is not held")
	}
	prop, ok := proposeOf(offer.Record)
	if !ok {
		return f, cli.InputError("deal " + d.DealID + "'s offer is not an x-deal-v1 propose record")
	}
	if prop.Terms.PriceMinor == nil || *prop.Terms.PriceMinor <= 0 {
		return f, cli.InputError("the retail rules pack is for purchases: deal " + d.DealID + "'s offer states no price (terms.price_minor absent or 0), so it is not admitted under it")
	}
	cur := strings.ToUpper(prop.Terms.Currency)
	scale, ok := dealprofile.AssetScale(cur)
	if !ok {
		return f, cli.InputError("deal " + d.DealID + "'s offer is priced in " + strconv.Quote(prop.Terms.Currency) + ", a currency with no known scale: the retail rules cannot read its amount")
	}
	f.wire.Now = cli.Clock().UTC().Truncate(time.Second).Format(time.RFC3339)
	f.wire.Amount, f.wire.Currency = minorDecimal(*prop.Terms.PriceMinor, scale), cur
	if r := st.open.Recourse; r.Rail != "" {
		rail := r.Rail
		f.wire.Payment.Rail = &rail
	}
	f.wire.Payment.Refundable = st.open.Recourse.Refundable
	if st.intent.MaxTotalMinor != nil {
		bound := strings.ToUpper(st.boundCurrency())
		if bs, ok := dealprofile.AssetScale(bound); ok && bound != "" {
			f.wire.BuyerLimit = &retailLimit{Amount: minorDecimal(*st.intent.MaxTotalMinor, bs), Currency: bound}
		}
	}
	if f.intent, err = limitSource(events); err != nil {
		return f, err
	}
	f.shop = counterpartyKeys(st.open.Who, st.open.Channel)
	if len(f.shop) == 0 {
		return f, cli.InputError("deal " + d.DealID + "'s opening names the shop by no identifier the deny list and your own records match by (a per-party identifier, or a domain that is not a marketplace's): seal the opening with the shop's domain, email, phone or profile id")
	}
	return f, nil
}

// limitSource is the digest of the step whose limit is in force: the event
// after which foldDeal's limit and its currency last changed, "" when that is
// the opening (or no limit is stated). A proposed change still waiting for
// the person's yes leaves the limit as it was, so it is not the source.
func limitSource(events []sealedEvent) (string, error) {
	type limit struct {
		max *int64
		cur string
	}
	same := func(a, b limit) bool {
		return a.cur == b.cur && (a.max == nil) == (b.max == nil) && (a.max == nil || *a.max == *b.max)
	}
	var prev limit
	source := ""
	for k := range events {
		st, err := foldDeal(events[:k+1])
		if err != nil {
			return "", err
		}
		cur := limit{st.intent.MaxTotalMinor, st.boundCurrency()}
		if k > 0 && !same(cur, prev) {
			source = events[k].Digest
			if e := events[k].Event; e.Kind == "approval" && e.Approval != nil {
				// A confirmed change: the intent that proposed it, which an
				// agreement can cite, and not the person's yes.
				source = ""
				for _, se := range events[:k] {
					if se.CapsuleID == e.Approval.Check && se.Event.Kind == "intent" {
						source = se.Digest
					}
				}
				if source == "" {
					return "", errors.New("the limit confirmed at step " + events[k].Digest + " names no intent of this deal")
				}
			}
		}
		prev = cur
	}
	return source, nil
}

// minorDecimal writes v minor units at scale as a plain decimal.
func minorDecimal(v int64, scale int) string {
	s := strconv.FormatInt(v, 10)
	if scale <= 0 {
		return s
	}
	if len(s) <= scale {
		s = strings.Repeat("0", scale-len(s)+1) + s
	}
	return s[:len(s)-scale] + "." + s[len(s)-scale:]
}

// ownHistory is the person's own book with the shop: every other x-deal-v1
// deal of this profile whose opening names the same party (sameParty), as
// counts. A deal counts as an exchange once agreed; it is settled when its
// report says so; it is conflicting when a row's two books disagree; and
// each ruling on its rows is a verdict, adverse when against the shop's
// role, at the ruling record's time. A deal whose report cannot be computed
// is an error: the book is then unknown, never empty.
func (s *dealSession) ownHistory(ctx context.Context, dealID string, shop []string) (*retailOwn, error) {
	own := &retailOwn{Verdicts: []retailVerdict{}}
	ids, err := s.v1DealIDs(ctx)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		if id == dealID {
			continue
		}
		events, err := s.v1StoredEvents(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("your own records with this shop cannot be read (deal %s): %w", id, err)
		}
		if len(events) == 0 || events[0].Event.Kind != "open" || events[0].Event.Open == nil {
			continue
		}
		o := events[0].Event.Open
		if !sameParty(counterpartyKeys(o.Who, o.Channel), shop) {
			continue
		}
		d, err := s.v1DealOf(ctx, id)
		if err != nil {
			return nil, libErr(err)
		}
		if d == nil || d.OwnAgreementID == "" {
			continue
		}
		own.Exchanges++
		if err := s.countDeal(ctx, d, own); err != nil {
			return nil, fmt.Errorf("your own records with this shop cannot be read (deal %s): %w", id, err)
		}
	}
	return own, nil
}

func (s *dealSession) countDeal(ctx context.Context, d *v1Deal, own *retailOwn) error {
	nonce := make([]byte, 32)
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	asOf := cli.Clock().UTC().Truncate(time.Second).Format(time.RFC3339)
	prov := &xdealv1.StatusProvider{Shelf: s.shelf, OfferPair: s.sentOfferPair}
	snap, err := v1ListSnapshot(ctx, prov, d.OwnLogID, xdealv1.ReportCopy{Audience: dealprofile.AudienceKeep, Nonce: hex.EncodeToString(nonce), AsOf: asOf})
	if err != nil {
		if strings.Contains(err.Error(), "has no checkpoint at its size") {
			return fmt.Errorf("its book is not checkpointed at its latest record yet, so its status is unknown: run `deal tick` and admit again (%w)", err)
		}
		return err
	}
	if snap.Report.Settled {
		own.Settled++
	}
	conflicting := false
	shopRole := otherRole(d.Role)
	for _, row := range snap.Report.Rows {
		if row.Status == rowstatus.InDisagreement {
			conflicting = true
		}
		if row.Ruling == nil {
			continue
		}
		ruling, err := reliedOnRecord(snap.Book, row.Ruling.Record)
		if err != nil {
			return err
		}
		own.Verdicts = append(own.Verdicts, retailVerdict{At: ruling.Record.Block.At, Adverse: row.Ruling.Against != nil && *row.Ruling.Against == shopRole,
			Final: row.Ruling.Final, Adjudicator: ruling.KeyID})
	}
	if conflicting {
		own.Conflicting++
	}
	return nil
}

// reliedOnRecord is the record a report row relies on, read from the book
// pair the report's book carries for it (xdealv1.VerifyBook).
func reliedOnRecord(b xdealv1.ReportBook, id string) (xdealv1.BookRead, error) {
	raw, ok := b.ReliedOn[id]
	if !ok {
		return xdealv1.BookRead{}, errors.New("the report names ruling " + id + " but carries no record of it")
	}
	read, err := xdealv1.VerifyBook(raw)
	if err != nil {
		return xdealv1.BookRead{}, fmt.Errorf("ruling %s: %w", id, err)
	}
	return read, nil
}
