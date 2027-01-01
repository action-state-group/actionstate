// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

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
	// Pack is the compiled pack as evaluated, kept so the pay check
	// evaluates the same pack again on the checkout (retailPackOf checks it
	// against PackDigest).
	Pack json.RawMessage `json:"pack"`
	// Approval is the check-log record of the person's approval the
	// evaluation ran under.
	Approval string `json:"approval"`
	// Intent is the digest of the deal's intent whose limit was read, ""
	// when the opening's.
	Intent       string `json:"intent,omitempty"`
	CardReceived bool   `json:"card_received"`
	// Card is what was read of the card the shop showed (deal admit --card),
	// nil when none was given.
	Card *servedCard `json:"card,omitempty"`
	// Shop is the identity keys of the shop the opening names, as the deny
	// list and the own book matched it.
	Shop []string `json:"shop"`
}

// readPackEntries reads the check log's pack records; a seam for tests.
var readPackEntries = (*dealSession).packEntries

// admissionStored runs after an admission event is stored and before its
// admit is sealed; a seam for tests, which stop a run there.
var admissionStored = func() error { return nil }

func (s *dealSession) admitPack(ctx context.Context, c *cobra.Command, dealID string, p *admission.Pack, packBytes []byte, shown cardFiles) error {
	if _, err := s.requireMigrated(ctx); err != nil {
		return err
	}
	if err := s.ensureV1Tables(ctx); err != nil {
		return err
	}
	// An agreement a stopped run left is recorded first: what is said of a
	// stop rests on whether the deal is agreed.
	if _, err := s.store.Repair(ctx, dealID); err != nil {
		return libErr(err)
	}
	d, err := s.v1DealOf(ctx, dealID)
	if err != nil {
		return libErr(err)
	}
	if d == nil {
		return notHeld(dealID)
	}
	// The retail rules are a buyer's: a sale has no limit of theirs to hold
	// it to, and approving them would not decide it (evidencebook#2780). The
	// deal's side says so even before its opening is recorded. The events are
	// read as stored, so the refusal writes nothing, not even a step a stopped
	// run left to append. An admission already under way is still finished.
	sale := d.Role == dealRoleSeller
	if !sale && isSellerPack(p) {
		return s.refusedByRules("retail.refused.buying", p.ID+" is for sales: deal "+dealID+" is a purchase (this side is the buyer), so it is not admitted under it")
	}
	if sale && !isSellerPack(p) {
		stored, err := s.v1StoredEvents(ctx, dealID)
		if err != nil {
			return err
		}
		if admittingEvent(stored) == nil {
			return s.refusedByRules(packKey(p, "retail.refused.selling"), p.ID+" is for purchases: deal "+dealID+" is a sale (this side is the seller), so it is not admitted under it")
		}
	}
	side := sideOf(sale)
	// A sale the seller agreed to is decided: no later step reads the rules
	// or their approval again, so what became of them stops nothing.
	if sale && d.OwnAgreementID != "" {
		return agreedAlready(dealID)
	}
	// A shop's file that is no History answer counts as no card: what a shop
	// showed before still holds (actionstate#4575).
	cardNotRead := false
	if !sale && shown.answer != nil && !isHistoryReply(shown.answer) {
		shown, cardNotRead = cardFiles{}, true
		// Said by every answer of this call, a repeated admission included.
		s.cardNotRead = true
	}
	checker, err := s.packChecker(ctx)
	if err != nil {
		return err
	}
	entries, err := readPackEntries(s, ctx, checker)
	if err != nil {
		return s.refusedOrder(ctx, d, packKey(p, "retail.refused.record_unreadable"), "no "+side.rules+" order is admitted: "+err.Error())
	}
	approval, terms, err := s.standingApprovalAt(ctx, checker, entries, p)
	if err != nil {
		return err
	}
	// After the record is read, so the message says whether the rules were approved only when that is known.
	if fault := payablePinFault(checker.Pin); fault != "" {
		return s.refusedOrder(ctx, d, packKey(p, "retail.refused.unpayable_pin_admit"), unpayablePinStop(fault, side, approval != ""))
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
			key := packKey(p, "retail.refused.approval_changed")
			if d.OwnAgreementID != "" {
				return s.refusedOrder(ctx, d, key, "the approval this deal's admission ran under was withdrawn, and the deal is already agreed: pay nothing, start no second deal for this order, and tell the person")
			}
			return s.refusedOrder(ctx, d, key, "the approval this deal's admission ran under was withdrawn, so its admit is not sealed: start a new deal once the person approves the "+side.rules+" rules again")
		}
		// A shop denied since the evaluation is refused too: the person's
		// latest word on the shop holds until the admit is sealed.
		if list := s.readDenyList(ctx, checker, entries); !list.held || list.denies(ev.Shop) {
			key := packKey(p, "retail.refused.denied_since")
			if d.OwnAgreementID != "" {
				return s.refusedOrder(ctx, d, key, "the "+side.party+" was put on the person's deny list after this deal was evaluated, and the deal is already agreed: pay nothing, start no second deal for this order, and tell the person")
			}
			return s.refusedOrder(ctx, d, key, "the "+side.party+" was put on the person's deny list after this deal was evaluated, so its admit is not sealed")
		}
		return s.sealAdmission(ctx, c, dealID, *ev)
	}
	if approval == "" {
		key := "retail.refused.not_approved"
		// One given before no longer stands: withdrawn, or no longer checked
		// as the person's (a changed approver key). It does not say which.
		if slices.ContainsFunc(entries, func(e packEntry) bool {
			return e.str("action_name") == packActionApprove && (e.str("decision") == "allow_by_human" || e.str("decision") == decisionChatYes) && e.str("pack_digest") == p.Digest
		}) {
			key = "retail.refused.approval_ended"
		}
		return s.refusedOrder(ctx, d, packKey(p, key), "the person has not approved "+p.ID+" (or withdrew it): run `deal pack approve --pack PACK` and have them answer it, then admit again")
	}
	// A deal agreed, or holding an admit sealed otherwise, has its one
	// admission decision: nothing is evaluated or kept for it here, so no
	// retail admission stands beside the admit it was agreed on.
	if d.OwnAgreementID != "" {
		return agreedAlready(dealID)
	}
	var held string
	if err := s.db.QueryRowContext(ctx, `SELECT admit_digest FROM deal_v1_admits WHERE deal_id=?`, dealID).Scan(&held); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	} else if held != "" {
		if payload, err := s.journalPayload(ctx, held); err != nil {
			return err
		} else if payload != nil {
			return cli.InputError("deal " + dealID + " already has an admission decision, " + held + ", and a deal has only one: to decide under the " + side.rules + " rules, start a new deal")
		}
	}
	list := s.readDenyList(ctx, checker, entries)
	if !list.held {
		return s.refusedOrder(ctx, d, packKey(p, "retail.refused.deny_unreadable"), "the person's deny list cannot be read (none is held), so no "+side.rules+" order is admitted: run `deal pack approve --pack PACK` again")
	}
	facts, err := s.retailFacts(ctx, d, events, isBusinessPack(p))
	if err != nil {
		return err
	}
	facts.sale = sale
	facts.wire.Operator.DenyListed = list.denies(facts.shop)
	own, err := s.ownHistory(ctx, dealID, facts.shop)
	if err != nil {
		if facts.wire.Operator.DenyListed {
			// Whatever the person's records say, they cannot admit this shop.
			return s.refusedOrder(ctx, d, packKey(p, "retail.refused.denied"), "the "+side.party+" is on the person's deny list, so the "+side.rules+" rules do not admit this order")
		}
		return err
	}
	facts.wire.Own = own
	var card *servedCard
	if sale && shown.answer != nil {
		// The card is judged at the time the rules judge it.
		now, perr := time.Parse(time.RFC3339, facts.wire.Now)
		if perr != nil {
			return perr
		}
		card, err = s.buyersCard(ctx, d, shown, now, terms.witnesses)
	} else {
		card, err = s.shownCard(ctx, facts, events, shown)
	}
	if err != nil {
		if cardNotRead {
			// A card shown before still holds; the caller has just tried to
			// pass one, so say which file that must be.
			return cardNotReadRefusal(err)
		}
		return err
	}
	// A card not tied to the buyer says nothing about them: a sale is decided
	// as with no card, and still names the card it received.
	untiedSale := sale && card != nil && card.State != servedCardVerified
	// Nor does it stand in for one that failed: a buyer whose card failed is
	// no more admitted on an untied one than on none.
	if untiedSale {
		// One already read as theirs on this order and not admitted, for
		// want of a trusted time too, is not replaced by one that is not.
		for _, e := range events {
			if ev := e.Event.Admission; e.Event.Kind == "admission" && ev != nil && ev.Card != nil && ev.Card.State == servedCardVerified && !showsNoHistory(ev) {
				return s.refusedByRules("retail.refused.buyer_card_missing", "the buyer showed a History card for this order that the selling rules did not pass, so it is not decided on one that is not tied to them")
			}
		}
		if failed, err := s.failedCardHeld(ctx, facts.shop, true); err != nil {
			return err
		} else if failed {
			return s.refusedByRules("retail.refused.buyer_card_before", "this buyer showed a History card before that did not pass your selling rules, so they are not admitted on one that is not tied to them")
		}
	}
	if card != nil && !untiedSale {
		facts.wire.Card = card.wire()
		// Only a selling pack reads the claims the holder raised.
		if d := facts.wire.Card.Disputes; sale && d != nil {
			d.Raised = card.disputes.Raised
		}
	}
	inputs, err := json.Marshal(facts.wire)
	if err != nil {
		return err
	}
	in, err := admission.DecodeInputs(inputs)
	if err != nil {
		return fmt.Errorf("the admission inputs this deal gives cannot be read: %w", err)
	}
	evaluated := p
	if sale {
		// At the sizes the shop set when it approved.
		if evaluated, err = withAmounts(packBytes, terms.amounts); err != nil {
			return err
		}
	}
	dec := admission.Evaluate(evaluated, in)
	if untiedSale && card.Digest != "" {
		received := true
		dec.CardReceived = &received
	}
	if card != nil && !sale {
		if rows := card.failedRows(dec.Rows); rows != "" && card.Reason != "" {
			card.Reason += "; and " + rows
		} else if rows != "" {
			card.Reason = rows
		}
	}
	ev := dealAdmission{Inputs: inputs, PackID: p.ID, PackDigest: p.Digest, Pack: packBytes, Approval: approval, Intent: facts.intent, Shop: facts.shop, Card: card}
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
		refs = &admission.AdmitRefs{Asks: []string{}, Answers: []string{}, NoCard: card == nil || card.Digest == "", Nonce: hex.EncodeToString(nonce)}
		if card != nil {
			refs.CardDigest = card.Digest
		}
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
	if !dec.AdmitsDeal && sale {
		result := admissionResult(dealID, ev, dec.Verdict, "")
		failed, raised, why := saleWhy(dec, card)
		result["rules_failed"] = failed
		if raised != nil {
			result["claims_raised"] = raised
		}
		if facts.wire.Operator.DenyListed {
			result["requirement"], result["reason"] = retailRequirement, s.orderReason(ctx, d, packKey(p, "retail.refused.denied"))
		}
		if err := cli.Output(c, result); err != nil {
			return err
		}
		return cli.Hint(cli.ErrRefused, "your selling rules do not admit this order ("+dec.Verdict+"): no admit was sealed, and the deal cannot be agreed. "+why)
	}
	if !dec.AdmitsDeal {
		result := admissionResult(dealID, ev, dec.Verdict, "")
		w, _ := cli.ActiveWording(s.p)
		again := siteWouldAdmit(evaluated, facts.wire, card)
		reason := refusedOrderReason(packWords(w, isBusinessPack(p)), dec, facts.wire, card)
		if again {
			reason += " " + w.Line("retail.refused.next.card_unreached", nil)
		}
		if railWouldAdmit(evaluated, in, isBusinessPack(p)) {
			reason += " " + w.Line("retail.refused.next.no_rail", nil)
		}
		result["requirement"], result["reason"] = retailRequirement, reason
		if again {
			result["retryable"] = true
		}
		if cardNotRead {
			result["card_not_read"] = cardNotReadLine
		}
		if err := cli.Output(c, result); err != nil {
			return err
		}
		return cli.Hint(cli.ErrRefused, "the "+rulesName(p.Digest)+" rules do not admit this order ("+dec.Verdict+"): no admit was sealed, and the deal cannot be agreed"+shownCardWhy(ev.Card))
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
	result := admissionResult(dealID, ev, out.Verdict, digest)
	if s.cardNotRead {
		result["card_not_read"] = cardNotReadLine
	}
	if ev.Card != nil && ev.Card.ClaimsRaised != nil {
		result["claims_raised"] = ev.Card.ClaimsRaised
	}
	// The point 6 sentence: said when a retail admission with no card
	// admits the deal (design section 7).
	if w, _ := cli.ActiveWording(s.p); admittedNoCard(w, &ev) != "" {
		result = cli.Speak(result, s.p, func(w cli.Wording) cli.Narration { return line(admittedNoCard(w, &ev)) })
	}
	return cli.Output(c, result)
}

// agreed is whether the holder agreed to the deal, in a run that stopped too.
// A deal this profile doesn't hold is an error.
func (s *dealSession) agreed(ctx context.Context, dealID string) (bool, error) {
	if _, err := s.requireMigrated(ctx); err != nil {
		return false, err
	}
	if err := s.ensureV1Tables(ctx); err != nil {
		return false, err
	}
	d, err := s.store.Repair(ctx, dealID)
	if err != nil {
		return false, libErr(err)
	}
	if d == nil {
		return false, notHeld(dealID)
	}
	return d.OwnAgreementID != "", nil
}

func notHeld(dealID string) error {
	return cli.InputError("deal " + dealID + " is not an x-deal-v1 deal this profile holds: make or receive its offer first")
}

func agreedAlready(dealID string) error {
	return cli.InputError("deal " + dealID + " is already agreed, and its agreement cites the admission decision it was agreed on")
}

func admissionResult(dealID string, ev dealAdmission, verdict, admit string) map[string]any {
	m := map[string]any{"deal_id": dealID, "pack_id": ev.PackID, "pack_digest": ev.PackDigest, "verdict": verdict,
		"card_received": ev.CardReceived, "decision": json.RawMessage(ev.Output)}
	if ev.Card != nil {
		m["card"] = ev.Card
		m["card_checked"] = cardChecked(ev.Card.State)
	}
	if admit != "" {
		m["admit"] = admit
	}
	return m
}

// cardChecked says what an admission checked of a History card and whose the
// counts are (actionstate#4612). Only a verified card is said to be signed by
// the party and unchanged.
func cardChecked(state string) string {
	counts := "Its counts are their own statement, not checked against any deal."
	if state == servedCardVerified {
		return "Their signature on the History card checks: they sent it and it was not changed. " + counts
	}
	return "About the History card shown: " + counts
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
// Card is absent when the shop showed none, which the pack reads as no card
// received.
type retailWire struct {
	Now        string        `json:"now"`
	Amount     string        `json:"amount"`
	Currency   string        `json:"currency"`
	Payment    retailPayment `json:"payment"`
	BuyerLimit *retailLimit  `json:"buyer_limit"`
	Own        *retailOwn    `json:"own"`
	Card       *retailCard   `json:"card,omitempty"`
	Operator   struct {
		DenyListed bool `json:"deny_listed"`
	} `json:"operator"`
	// offerListed and offerOwes are the listed total and what the offer says
	// the buyer pays, when that is less and the listed total is over the
	// limit, "" otherwise: said, never evaluated.
	offerListed, offerOwes string
}

type retailPayment struct {
	Rail       *string `json:"rail"`
	Refundable *bool   `json:"refundable"`
	// Term is the offer's payment term, sent only under a business pack
	// (actionstate#3836).
	Term *string `json:"term,omitempty"`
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

// retailCard is the part of the input form's card the retail pack reads.
type retailCard struct {
	State              string          `json:"state"`
	LatestCheckpointAt string          `json:"latest_checkpoint_at,omitempty"`
	Witness            string          `json:"witness,omitempty"`
	Disputes           *retailDisputes `json:"disputes,omitempty"`
	// Bands are the card's deals per amount band, which a history row reads.
	Bands []admission.BandCount `json:"bands,omitempty"`
}

// retailDisputes is a card's dispute tally as the input form reads it: the
// engine's own type does not write what the card's holder raised, which a
// selling pack reads.
type retailDisputes struct {
	admission.Disputes
	Raised *admission.Raised `json:"raised,omitempty"`
}

// wire is the card as the pack reads it. One that failed, or could not be
// tied to the shop, was received and is not verified, so it limits; one with
// no witnessed time has none, so card-fresh fails.
func (c servedCard) wire() *retailCard {
	if c.State != servedCardVerified {
		return &retailCard{State: admission.CardUnverifiable}
	}
	w := &retailCard{State: admission.CardVerified, Witness: c.witness, Bands: c.bands}
	if c.disputes != nil {
		w.Disputes = &retailDisputes{Disputes: *c.disputes}
	}
	if !c.witnessedTime.IsZero() {
		w.LatestCheckpointAt = c.witnessedTime.Format(time.RFC3339)
	}
	return w
}

// cardFreshRow is the pack's row on a card's age.
const cardFreshRow = "card-fresh"

// cardHistoryRow is the selling pack's recorded row on the deals a card shows.
const cardHistoryRow = "card-history"

// failedRows says, for a card that verified, which card rows it did not pass
// and why; "" when it passed them all. A card of no known time already says
// so in its reason.
func (c servedCard) failedRows(rows []admission.RowResult) string {
	if c.State != servedCardVerified {
		return ""
	}
	var why []string
	for _, r := range rows {
		if r.Result == admission.Pass || (r.Row == cardFreshRow && c.witnessedTime.IsZero()) {
			continue
		}
		switch r.Row {
		case cardFreshRow:
			why = append(why, "it was last witnessed at "+c.witnessedTime.Format(time.RFC3339)+", not within the 7 days before this order")
		case "disputes-against":
			if c.disputes == nil || c.disputes.Decided == nil {
				why = append(why, "it does not say how the disputes about the shop were decided")
			} else {
				why = append(why, fmt.Sprintf("it shows %d dispute(s) decided against the shop", c.disputes.Decided.Against))
			}
		}
	}
	return strings.Join(why, ", and ")
}

// key is a wording key as said under the pack the facts are read for.
func (f retailDealFacts) key(key string) string {
	if f.business {
		return businessKeyPrefix + key
	}
	return key
}

// cardNotReadRefusal is a refusal that also says the file passed was no card.
func cardNotReadRefusal(err error) error {
	var refusal *rulesRefusal
	if !errors.As(err, &refusal) {
		return err
	}
	return &rulesRefusal{error: cli.Hint(refusal.error, refusal.error.Error()+" "+cardNotReadLine), reason: refusal.reason + " " + cardNotReadLine}
}

// shownCardWhy is what a refusal adds about the card the shop showed, "" when
// there is nothing to say of it.
func shownCardWhy(c *servedCard) string {
	if c == nil || c.Reason == "" {
		return ""
	}
	return ". The shop's History card: " + c.Reason
}

// buyersCard reads the card a buyer showed for a sale: tied to them only by
// the agreement they signed, so one read before they agreed is not.
func (s *dealSession) buyersCard(ctx context.Context, d *v1Deal, shown cardFiles, now time.Time, approved [][2]string) (*servedCard, error) {
	holder, err := s.buyerOf(ctx, d)
	if err != nil {
		return nil, err
	}
	current, err := sellerWitnesses(s.p)
	if err != nil {
		return nil, err
	}
	// The witnesses the person approved and still trusts: one pinned since
	// widens nothing until they approve again, one dropped is dropped here.
	var trusted [][2]string
	for _, w := range approved {
		if slices.Contains(current, w) {
			trusted = append(trusted, w)
		}
	}
	card, err := readBuyerCard(shown.answer, shown.anchor, holder, trusted, now)
	if err != nil {
		return nil, err
	}
	if holder == (cardHolder{}) && card.State == servedCardUntied {
		card.Reason = cardNotTiedToBuyer + ": their agreement of this offer is not held, so nothing names their keys"
	}
	card.ReadAt = cli.Clock().UTC()
	return &card, nil
}

// buyerOf is the keys the buyer's agreement of this deal names, zero when the
// seller holds none.
func (s *dealSession) buyerOf(ctx context.Context, d *v1Deal) (cardHolder, error) {
	if d.CounterpartyAgreement == "" {
		return cardHolder{}, nil
	}
	held, err := s.shelf.HeldByDeal(ctx, d.DealID)
	if err != nil {
		return cardHolder{}, err
	}
	for _, h := range held {
		if h.SenderKey != d.CounterpartyKey {
			continue
		}
		b, err := xdealv1.VerifyBook(h.Record)
		if err != nil || b.RecordID != d.CounterpartyAgreement && b.Digest != d.CounterpartyAgreement {
			continue
		}
		if ag, ok := agreeOf(b.Record); ok && ag.Offer.Digest == d.OfferDigest {
			return cardHolder{recordKey: d.CounterpartyKey, checkpointKey: ag.CheckpointKey, shelfLogID: ag.ShelfLogID}, nil
		}
	}
	return cardHolder{}, nil
}

// failedRule is a rule a refused sale did not meet, in its words.
type failedRule struct {
	Rule  string `json:"rule"`
	Words string `json:"words"`
}

// saleWhy is why a sale was refused: the rules that failed, the claims the card
// counts, and those with why a card was not read as one sentence.
func saleWhy(dec admission.Decision, card *servedCard) (failed []failedRule, raised *admission.Raised, why string) {
	var said []string
	for _, r := range dec.Rows {
		if r.Effect != admission.LIMIT && r.Effect != admission.NO {
			continue
		}
		failed = append(failed, failedRule{Rule: r.Row, Words: sellerCardRows[r.Row]})
		said = append(said, "Not met: "+r.Row+".")
	}
	if card != nil && card.disputes != nil && card.disputes.Raised != nil {
		raised = card.disputes.Raised
		said = append(said, fmt.Sprintf("The buyer's card counts %d claim(s) they raised: %d open, %d decided against them.", raised.Of, raised.Open, raised.Against))
	}
	if card != nil && card.Reason != "" {
		said = append(said, "The buyer's History card: "+card.Reason+".")
	}
	return failed, raised, strings.Join(said, " ")
}

// cardFiles are the files of a card the shop showed: its signed answer, and
// the checkpoint and receipt that came with it. Both nil when it showed none.
type cardFiles struct{ answer, anchor []byte }

// shownCard reads the card the shop showed, nil when none was given. A shop
// whose latest card failed the rules is not admitted without one: a card that
// failed is never passed off as no card, on this deal or a later one. One that
// could not be tied to the shop is not either, on its own deal.
func (s *dealSession) shownCard(ctx context.Context, facts retailDealFacts, events []sealedEvent, shown cardFiles) (*servedCard, error) {
	if shown.answer == nil {
		// One shown on this order, whatever was read of it, is never then
		// said to be no card. The reason given is the latest card's.
		for _, e := range slices.Backward(events) {
			// For a sale only a card that was read counts as shown: one the
			// rules could not use costs no more than none.
			if ev := e.Event.Admission; e.Event.Kind == "admission" && ev != nil && ev.Card != nil && (!facts.sale || ev.Card.State == servedCardVerified && !showsNoHistory(ev)) {
				if facts.sale {
					return nil, s.refusedByRules("retail.refused.buyer_card_missing", "the buyer showed a History card for this order, so it is not decided as if there were none")
				}
				return nil, s.refusedByRules(facts.key("retail.refused.card_missing"), "the shop showed a History card for this order, so it is not decided as if there were none: pass the shop's card with --card"+shownCardWhy(ev.Card))
			}
		}
		failed, err := s.failedCardHeld(ctx, facts.shop, facts.sale)
		if err != nil {
			return nil, err
		}
		if failed {
			if facts.sale {
				return nil, s.refusedByRules("retail.refused.buyer_card_before", "this buyer showed a History card before that did not pass your selling rules, so they are not admitted as one who shows none")
			}
			return nil, s.refusedByRules(facts.key("retail.refused.card_before"), "this shop showed a History card before that did not pass your retail rules, so it is not admitted as a shop that shows none: ask it for its current card and pass it with --card")
		}
		return nil, nil
	}
	pins, err := pinnedWitnessPins(s.p)
	if err != nil {
		return nil, err
	}
	// The witness this build ships and the ones the person's own profile
	// pins, never one the shop or the agent names.
	trusted := append([][2]string{{DealDefaultWitness, DealDefaultWitnessKey}}, pins...)
	card, err := readServedCard(ctx, shown.answer, shown.anchor, facts.domain, trusted)
	if err != nil {
		return nil, err
	}
	card.ReadAt = cli.Clock().UTC()
	return &card, nil
}

// failedCardHeld is whether the latest card read from the shop, on any deal,
// failed a card row of the rules. One that could not be tied to the shop says
// nothing about it, and neither does one whose only fault is that no trusted
// receipt gives it a time: a shop on capsulectl v0.1.19 or earlier sends none
// (Sherlock2, #1715). The shop is matched as the deny list is (shopMatches).
func (s *dealSession) failedCardHeld(ctx context.Context, shop []string, sale bool) (bool, error) {
	stores, err := s.profileStores(ctx)
	if err != nil {
		return false, err
	}
	var latest time.Time
	failed := false
	for _, st := range stores {
		ids, err := st.v1DealIDs(ctx)
		if err != nil {
			return false, err
		}
		for _, id := range ids {
			events, err := st.v1StoredEvents(ctx, id)
			if err != nil {
				return false, fmt.Errorf("the cards this shop showed before cannot be read (deal %s): %w", id, err)
			}
			// A card they showed as a buyer says nothing of them as a shop,
			// nor the other way round.
			if d, err := st.v1DealOf(ctx, id); err != nil {
				return false, libErr(err)
			} else if d != nil && (d.Role == dealRoleSeller) != sale {
				continue
			}
			// The latest within the deal is its last; across deals, by the time
			// the card was read. Of two at one instant the failure stands.
			var at time.Time
			bad := false
			for _, e := range events {
				ev := e.Event.Admission
				if e.Event.Kind != "admission" || ev == nil || ev.Card == nil || ev.Card.State == servedCardUntied || ev.Card.State == servedCardUnread || !shopMatches(ev.Shop, shop) {
					continue
				}
				timeless, others, err := cardRowsFailed(ev)
				if err != nil {
					return false, fmt.Errorf("the card this shop showed on deal %s cannot be read: %w", id, err)
				}
				if timeless && !others {
					continue
				}
				at, bad = ev.Card.ReadAt, others
			}
			if at.After(latest) || (at.Equal(latest) && bad) {
				latest, failed = at, bad
			}
		}
	}
	return failed, nil
}

// showsNoHistory reports a card that passed every rule but the history one,
// which counts as no card (actionstate#3586). One that cannot be read is not
// reported as such.
func showsNoHistory(ev *dealAdmission) bool {
	timeless, others, err := cardRowsFailed(ev)
	if err != nil || timeless || others {
		return false
	}
	var out struct {
		Rows []struct {
			Row    string `json:"row"`
			Result string `json:"result"`
		} `json:"rows"`
	}
	if json.Unmarshal(ev.Output, &out) != nil {
		return false
	}
	for _, r := range out.Rows {
		if r.Row == cardHistoryRow {
			return r.Result != admission.Pass
		}
	}
	return false
}

// cardRowsFailed reads which card rows of an admission's pack did not pass:
// timeless when the age row did not because a verified card had no known time,
// others when any other did, the age row of a card of known time included.
func cardRowsFailed(ev *dealAdmission) (timeless, others bool, err error) {
	p, err := admission.Load(ev.Pack)
	if err != nil {
		return false, false, err
	}
	var in struct {
		Card *retailCard `json:"card"`
	}
	if err := json.Unmarshal(ev.Inputs, &in); err != nil {
		return false, false, err
	}
	var out struct {
		Rows []struct {
			Row    string `json:"row"`
			Result string `json:"result"`
		} `json:"rows"`
	}
	if err := json.Unmarshal(ev.Output, &out); err != nil {
		return false, false, err
	}
	noTime := ev.Card.State == servedCardVerified && in.Card != nil && in.Card.LatestCheckpointAt == ""
	for _, r := range p.Rows {
		// A recorded row decides nothing: a card that shows no history did not
		// fail the rules (actionstate#3586).
		if r.Source != admission.SourceCard || r.OnFail == admission.Record {
			continue
		}
		for _, o := range out.Rows {
			switch {
			case o.Row != r.ID || o.Result == admission.Pass:
			case r.ID == cardFreshRow && noTime:
				timeless = true
			default:
				others = true
			}
		}
	}
	return timeless, others, nil
}

type retailDealFacts struct {
	// sale is whether this side sells, so the card is the buyer's.
	sale bool
	// business is set under a business rules pack.
	business bool
	wire     retailWire
	shop     []string
	intent   string
	// domain is the shop's own website, "" when the opening names none or a
	// marketplace's.
	domain string
}

// retailFacts reads the deal's sealed facts: the offer's price and currency,
// the opening's recourse and counterparty, and the limit in force from the
// intents (the asked currency, else the opening's, each at its own scale).
func (s *dealSession) retailFacts(ctx context.Context, d *v1Deal, events []sealedEvent, business bool) (retailDealFacts, error) {
	var f retailDealFacts
	f.business = business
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
	side := sideOf(d.Role == dealRoleSeller)
	if prop.Terms.PriceMinor == nil || *prop.Terms.PriceMinor <= 0 {
		what := "the retail rules pack is for purchases"
		if d.Role == dealRoleSeller {
			what = "the selling rules read the price"
		}
		return f, s.refusedNoPrice(ctx, d, business, what+": deal "+d.DealID+"'s offer states no price (terms.price_minor absent or 0), so it is not admitted under it. "+
			"The offer is sealed, so editing the file does not change it: make a new offer whose terms carry price_minor, the item's price in the currency's smallest unit, record the intent with its opening on that new deal (deal note --kind intent --opening), then admit it")
	}
	cur := strings.ToUpper(prop.Terms.Currency)
	scale, ok := dealprofile.AssetScale(cur)
	if !ok {
		return f, cli.InputError("deal " + d.DealID + "'s offer is priced in " + strconv.Quote(prop.Terms.Currency) + ", a currency with no known scale: the " + side.rules + " rules cannot read its amount")
	}
	f.wire.Now = cli.Clock().UTC().Truncate(time.Second).Format(time.RFC3339)
	// The limit is read against the order's total, not one unit's price.
	total, ok := orderTotal(prop.Terms.PriceMinor, statedQuantity(prop.Terms.Quantity))
	if !ok {
		return f, cli.InputError("deal " + d.DealID + "'s offer totals more than any amount can hold: check its quantity and price_minor")
	}
	amount := *total
	// Nor less than what `deal agree` holds the buyer to: the amounts its rows
	// owe, or a larger deposit.
	held, _, mixed := agreedTotal(prop, xdealv1.RoleBuyer)
	if mixed {
		return f, cli.InputError("deal " + d.DealID + "'s offer states amounts in two currencies, so the rules cannot read its total: ask for an offer in one currency")
	}
	if held != nil && *held > amount {
		amount = *held
	}
	f.wire.Amount, f.wire.Currency = minorDecimal(amount, scale), cur
	if r := st.open.Recourse; r.Rail != "" {
		rail := r.Rail
		f.wire.Payment.Rail = &rail
	}
	f.wire.Payment.Refundable = st.open.Recourse.Refundable
	if term, ok := prop.Terms.Conditions["payment_term"]; ok && business {
		f.wire.Payment.Term = &term
	}
	if limit := st.intent.MaxTotalMinor; limit != nil {
		if listed, owed := listedOverLimit(prop, *limit); owed != nil {
			f.wire.offerListed, f.wire.offerOwes = spokenMoney(*listed, cur), spokenMoney(*owed, cur)
		}
	}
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
		return f, cli.InputError("deal " + d.DealID + "'s opening names the " + side.party + " by no identifier the deny list and your own records match by (a per-party identifier, or a domain that is not a marketplace's): seal the opening with the " + side.party + "'s domain, email, phone or profile id")
	}
	if slices.ContainsFunc(f.shop, func(k string) bool { return strings.HasPrefix(k, "domain:") }) {
		if f.domain, err = dealprofile.Normalize("domain", st.open.Who.Domain); err != nil {
			return f, err
		}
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
// deal of this profile whose opening names the shop (shopMatches), as
// counts. A deal counts as an exchange once agreed; it is settled when its
// report says so; it is conflicting when a row's two books disagree; and
// each ruling on its rows is a verdict, adverse when against the shop's
// role, at the ruling record's time. Nobody is shown this count, so it asks
// for no checkpoint of the earlier book (actionstate#4560). A deal whose rows
// cannot be read is an error: the book is then unknown, never empty.
func (s *dealSession) ownHistory(ctx context.Context, dealID string, shop []string) (*retailOwn, error) {
	own := &retailOwn{Verdicts: []retailVerdict{}}
	stores, err := s.profileStores(ctx)
	if err != nil {
		return nil, err
	}
	for _, st := range stores {
		ids, err := st.v1DealIDs(ctx)
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			if id == dealID {
				continue
			}
			events, err := st.v1StoredEvents(ctx, id)
			if err != nil {
				return nil, ownUnreadable(id, err)
			}
			if len(events) == 0 || events[0].Event.Kind != "open" || events[0].Event.Open == nil {
				continue
			}
			o := events[0].Event.Open
			if !shopMatches(counterpartyKeys(o.Who, o.Channel), shop) {
				continue
			}
			d, err := st.v1DealOf(ctx, id)
			if err != nil {
				return nil, libErr(err)
			}
			if d == nil || d.OwnAgreementID == "" {
				continue
			}
			own.Exchanges++
			if err := st.countDeal(ctx, d, own); err != nil {
				return nil, ownUnreadable(id, err)
			}
		}
	}
	return own, nil
}

// ownUnreadable is the refusal of an order while an earlier deal here, id,
// cannot be read, in words the person sees. Whose deal it was may be unknown.
func ownUnreadable(id string, err error) error {
	what := "Your records of an earlier deal (" + id + ") cannot be read"
	if errors.Is(err, xdealv1.ErrReceivedChanged) {
		what = "A stored record of an earlier deal (" + id + ") was changed after it was stored"
	}
	return fmt.Errorf("%w: %w", cli.Hint(cli.ErrConflict, what+", so I stopped this order and paid nothing. Try once more. If it says the same again: "+keepDealFolder), err)
}

// localReader reads one earlier deal for the count; a test's context can name
// another one under localReaderKey.
type localReader func(ctx context.Context, logID, asOf string) (xdealv1.LocalReading, error)

type localReaderKey struct{}

func (s *dealSession) countDeal(ctx context.Context, d *v1Deal, own *retailOwn) error {
	asOf := cli.Clock().UTC().Truncate(time.Second).Format(time.RFC3339)
	readLocal, ok := ctx.Value(localReaderKey{}).(localReader)
	if !ok {
		readLocal = (&xdealv1.StatusProvider{Shelf: s.shelf, OfferPair: s.sentOfferPair}).ReadLocal
	}
	read, err := readLocal(ctx, d.OwnLogID, asOf)
	if err != nil {
		return err
	}
	if read.Settled {
		own.Settled++
	}
	conflicting := false
	shopRole := otherRole(d.Role)
	for _, row := range read.Rows {
		if row.Status == rowstatus.InDisagreement {
			conflicting = true
		}
	}
	verdicts, err := reportVerdicts(read.Rows, xdealv1.ReportBook{Agreement: read.Agreement}, read.ReliedOn, shopRole)
	if err != nil {
		return err
	}
	own.Verdicts = append(own.Verdicts, verdicts...)
	if conflicting {
		own.Conflicting++
	}
	return nil
}

// reportVerdicts are the rulings on a report's rows as admission counts them,
// adverse when against shopRole. With a backup adjudicator named in the
// deal's agreement no ruling is known to count (xdealv1.BackupNamed): none is
// a verdict, final or adverse.
func reportVerdicts(rows []xdealv1.ReportRow, book xdealv1.ReportBook, reliedOn map[string]json.RawMessage, shopRole string) ([]retailVerdict, error) {
	// With no ruling there is nothing to decide, and no agreement is read.
	if !slices.ContainsFunc(rows, func(r xdealv1.ReportRow) bool { return r.Ruling != nil }) {
		return nil, nil
	}
	agreement, err := xdealv1.VerifyBook(book.Agreement)
	if err != nil {
		return nil, fmt.Errorf("the deal's agreement: %w", err)
	}
	if xdealv1.BackupNamed(agreement.Record) {
		return nil, nil
	}
	var out []retailVerdict
	for _, row := range rows {
		if row.Ruling == nil {
			continue
		}
		ruling, err := reliedOnRecord(reliedOn, row.Ruling.Record)
		if err != nil {
			return nil, err
		}
		out = append(out, retailVerdict{At: ruling.Record.Block.At, Adverse: row.Ruling.Against != nil && *row.Ruling.Against == shopRole,
			Final: row.Ruling.Final, Adjudicator: ruling.KeyID})
	}
	return out, nil
}

// reliedOnRecord is the record a report row relies on, read from the book
// pair the report's book carries for it (xdealv1.VerifyBook).
func reliedOnRecord(reliedOn map[string]json.RawMessage, id string) (xdealv1.BookRead, error) {
	raw, ok := reliedOn[id]
	if !ok {
		return xdealv1.BookRead{}, errors.New("the report names ruling " + id + " but carries no record of it")
	}
	read, err := xdealv1.VerifyBook(raw)
	if err != nil {
		return xdealv1.BookRead{}, fmt.Errorf("ruling %s: %w", id, err)
	}
	return read, nil
}

// ruleAdmissionNotCovering is the pay check's hold on a retail deal whose
// checkout the admission does not cover (design section 8): the person
// cannot approve past it, and the agent starts a new offer.
const ruleAdmissionNotCovering = "admission_not_covering"

// retailCoverage is what a pay check on a deal admitted under a retail pack
// reads: the admission, the checkout's payment and the limit the admission
// used, what the checkout changed that the rules do not admit (empty when
// the checkout is covered) and the advice that fits its cause.
type retailCoverage struct {
	ev *dealAdmission
	// skipped is what the check could not compare; noPayment is set on a check
	// that is not a payment, which says only that.
	skipped   []string
	noPayment bool
	// said is what the shop said about refunds: at this checkout, else when
	// the order was admitted.
	said *bool
	// whole is the hold's text when the missing way to pay is all it is about.
	whole      string
	rail       string
	refundable *bool
	limit      *retailLimit
	authorized bool // the amount evaluated is the authorized maximum
	changes    []string
	next       string // the wording key of what the person can do
}

// hold adds a change, and its advice when that cause ranks above the advice
// already chosen: one piece of advice, for the cause that matters most.
func (cov *retailCoverage) hold(w cli.Wording, change string, vals map[string]string, next string) {
	cov.changes = append(cov.changes, w.Line(change, vals))
	if cov.next == "" || slices.Index(retailNextRank, next) < slices.Index(retailNextRank, cov.next) {
		cov.next = next
	}
}

// retailNextRank orders the hold's advice, first the one that wins.
var retailNextRank = []string{
	"retail.next.denied", "retail.next.deny_unreadable", "retail.next.payee",
	"retail.next.limit_card", "retail.next.limit", "retail.next.currency",
	"retail.next.card", "retail.next.other",
}

// denyReader reads the person's deny list as it is now: whether it denies
// the shop, and whether it could be read at all.
type denyReader func(shop []string) (denied, read bool)

// currentDenyList is the deny list as it stands when a pay check or a send
// runs, not as the admission read it: a denial counts right up to payment.
func (s *dealSession) currentDenyList(ctx context.Context) denyReader {
	return func(shop []string) (bool, bool) {
		checker, err := s.packChecker(ctx)
		if err != nil {
			return false, false
		}
		entries, err := readPackEntries(s, ctx, checker)
		if err != nil {
			return false, false
		}
		list := s.readDenyList(ctx, checker, entries)
		if !list.held {
			return false, false
		}
		return list.denies(shop), true
	}
}

// admissionCoverage evaluates a pay check's checkout under the deal's retail
// admission, nil when there is none or the check is not a pay check. The
// pack runs again on the checkout's facts in place of the offer's and the
// opening's: the total (or the authorized maximum, when larger) and its
// currency, and the rail and refundability the checkout itself records,
// never the opening's (design section 8), with the admission's limit and
// the person's records as read then and the deny list as it is now. The
// payee must be the shop the admission read, by the stricter reading of a
// payee (sameParty), and a checkout that names none is not shown to be it.
func admissionCoverage(w cli.Wording, events []sealedEvent, snap dealSnapshot, deny denyReader) *retailCoverage {
	ev := admittingEvent(events)
	if ev == nil || !isRetailDigest(ev.PackDigest) {
		return nil
	}
	// What the business rules could not compare is said on a check that
	// passes too, whatever it is about to do.
	var skipped []string
	if isBusinessDigest(ev.PackDigest) {
		if st, err := foldDeal(events); err == nil {
			skipped = notCompared(st, snap)
		}
	}
	if snap.Action != "pay" {
		if len(skipped) == 0 {
			return nil
		}
		return &retailCoverage{ev: ev, skipped: skipped, noPayment: true}
	}
	channel := ""
	if len(events) > 0 && events[0].Event.Open != nil {
		channel = events[0].Event.Open.Channel
	}
	cov := &retailCoverage{ev: ev, skipped: skipped}
	w = packWords(w, isBusinessDigest(ev.PackDigest))
	var in retailWire
	if err := json.Unmarshal(ev.Inputs, &in); err != nil {
		cov.hold(w, "retail.change.unreadable", nil, "retail.next.other")
		return cov
	}
	cov.limit = in.BuyerLimit
	p, err := retailPackOf(ev.Pack)
	if err != nil || p.Digest != ev.PackDigest {
		cov.hold(w, "retail.change.unreadable", nil, "retail.next.other")
		return cov
	}
	switch denied, read := deny(ev.Shop); {
	case !read:
		cov.hold(w, "retail.change.deny_unreadable", nil, "retail.next.deny_unreadable")
	case denied:
		cov.hold(w, "retail.change.denied", nil, "retail.next.denied")
	}
	var keys []string
	if snap.Who != nil {
		keys = counterpartyKeys(*snap.Who, channel)
	}
	if len(keys) == 0 || !sameParty(keys, ev.Shop) || conflictingProfiles(keys, ev.Shop) {
		cov.hold(w, "retail.change.payee", nil, "retail.next.payee")
	}
	cur := ""
	if snap.Terms != nil {
		cur = strings.ToUpper(snap.Terms.Currency)
	}
	// A checkout that states no currency is in the agreed one: its amount is
	// then held to the agreed total (overAgreed) and to the pack's limit.
	if cur == "" {
		if st, err := foldDeal(events); err == nil && st.agreed.PriceMinor != nil {
			cur = strings.ToUpper(st.agreed.Currency)
		}
	}
	scale, known := dealprofile.AssetScale(cur)
	if snap.AmountMinor == nil || !known {
		cov.hold(w, "retail.change.no_total", nil, "retail.next.other")
	} else {
		// The limit binds the most the payment may be authorized for, as
		// the deal's own over_limit rule reads it (limitBound).
		bound := *snap.AmountMinor
		if m := snap.AuthorizedMaxMinor; m != nil && *m > bound {
			bound, cov.authorized = *m, true
		}
		// Nor less than the checkout's own price times its quantity.
		if t := snap.Terms; t != nil {
			if total, _ := orderTotal(t.PriceMinor, t.Quantity); total != nil && *total > bound {
				bound = *total
			}
		}
		in.Amount, in.Currency = minorDecimal(bound, scale), cur
	}
	// The checkout names no payment term: the one sealed at admission stands.
	admitted := in.Payment
	cov.said = admitted.Refundable
	in.Payment = retailPayment{Term: admitted.Term}
	if r := snap.Recourse; r != nil {
		if r.Rail != "" {
			rail := r.Rail
			in.Payment.Rail = &rail
			cov.rail = rail
		}
		in.Payment.Refundable = r.Refundable
		cov.refundable = r.Refundable
		if r.Refundable != nil {
			cov.said = r.Refundable
		} else if admitted.Rail != nil && normRail(*admitted.Rail) == normRail(r.Rail) {
			// Silent at the checkout: what was said of the same way to pay, for
			// the person to read. The rules read the checkout's own words.
			cov.refundable = admitted.Refundable
		}
	}
	if len(cov.changes) > 0 {
		return cov
	}
	// The evaluation keeps the admission's own time, with the records and the
	// card it read then: a card fresh at admission does not go stale while
	// the person checks out.
	raw, err := json.Marshal(in)
	if err != nil {
		cov.hold(w, "retail.change.unreadable", nil, "retail.next.other")
		return cov
	}
	decoded, err := admission.DecodeInputs(raw)
	if err != nil {
		cov.hold(w, "retail.change.unreadable", nil, "retail.next.other")
		return cov
	}
	if dec := admission.Evaluate(p, decoded); !dec.AdmitsDeal {
		cov.checkoutCauses(w, dec, in)
	}
	return cov
}

// checkoutCauses says why the rules do not admit the checkout, from the rows
// that decided it, each with the advice that fits it: only a total above the
// limit suggests raising the limit.
func (cov *retailCoverage) checkoutCauses(w cli.Wording, dec admission.Decision, checkout retailWire) {
	failed := map[string]bool{}
	for _, r := range dec.Rows {
		if r.Effect != "" && r.Effect != "none" {
			failed[r.Row] = true
		}
	}
	// The term sealed at admission stands, so only the rail can fail here.
	// A payment said not to be refundable is no refundable card whatever the rail.
	unpaid := checkout.Payment.Rail == nil && (cov.business() || cov.said == nil || *cov.said)
	if failed["invoice-with-term"] && !unpaid {
		cov.hold(w, "retail.change.not_invoice", nil, "retail.next.card")
	}
	card := failed["refundable-card"] && !unpaid
	if failed["buyer-limit"] {
		switch l := cov.limit; {
		case l == nil:
			cov.hold(w, "retail.change.no_limit", nil, "retail.next.limit")
		case l.Currency != checkout.Currency:
			cov.hold(w, "retail.change.currency", map[string]string{"currency": checkout.Currency, "admitted": l.Currency}, "retail.next.currency")
		default:
			key := "retail.change.total"
			if cov.authorized {
				key = "retail.change.authorized"
			}
			next := "retail.next.limit"
			if card {
				next = "retail.next.limit_card"
			}
			cov.hold(w, key, map[string]string{"amount": checkout.Amount + " " + checkout.Currency, "limit": l.Amount + " " + l.Currency}, next)
		}
	}
	if unpaid && (failed["refundable-card"] || failed["invoice-with-term"]) {
		// Nobody said how it is paid: that is missing, not another payment.
		cov.whole = "retail.hold.no_rail"
		if !cov.business() && cov.said == nil {
			cov.whole = "retail.hold.no_rail_refund" // no answer of the person's helps
		}
		cov.hold(w, "retail.change.no_rail", nil, "retail.next.other")
	}
	if card {
		// The pack admits a payment that is not a refundable card only
		// under $10 in USD and under 10,000 sat in BTC; in any other
		// currency, never (design section 3).
		switch checkout.Currency {
		case "USD":
			cov.hold(w, "retail.change.refundable_card", map[string]string{"threshold": "$10"}, "retail.next.card")
		case "BTC":
			cov.hold(w, "retail.change.refundable_card", map[string]string{"threshold": "10,000 sat"}, "retail.next.card")
		default:
			cov.hold(w, "retail.change.refundable_card_in", map[string]string{"currency": checkout.Currency}, "retail.next.card")
		}
	}
	if len(cov.changes) == 0 {
		cov.hold(w, "retail.change.rules", nil, "retail.next.other")
	}
}

// business is whether the admission ran under the business rules.
func (cov *retailCoverage) business() bool {
	return cov.ev != nil && isBusinessDigest(cov.ev.PackDigest)
}

// holdText is the hold's own text: what changed, that the checkout can't be
// paid, and the advice for its cause.
func (cov *retailCoverage) holdText(w cli.Wording) string {
	w = packWords(w, cov.business())
	if cov.whole != "" && len(cov.changes) == 1 {
		return w.Line(cov.whole, nil)
	}
	return w.Line("retail.hold", map[string]string{"changes": strings.Join(cov.changes, "; "), "next": w.Line(cov.next, nil)})
}

// conflictingProfiles is whether the checkout and the admitted shop each
// name a profile id and the two differ: two sellers sharing an email are
// still two sellers then (design section 8).
func conflictingProfiles(a, b []string) bool {
	pid := func(keys []string) string {
		for _, k := range keys {
			if strings.HasPrefix(k, "profile_id:") {
				return k
			}
		}
		return ""
	}
	pa, pb := pid(a), pid(b)
	return pa != "" && pb != "" && pa != pb
}

// retailAtSend refuses a send that the retail admission does not cover:
// the check it sends under is evaluated again against the deal's admission
// as it stands now (a check made before the admit was never evaluated
// under it), and a reference type that is not a card payment (Lightning,
// x402) is not the card the check recorded.
func (s *dealSession) retailAtSend(ctx context.Context, events []sealedEvent, check, refType string) error {
	i := slices.IndexFunc(events, func(se sealedEvent) bool { return se.Digest == check && se.Event.Snapshot != nil })
	if i < 0 {
		return nil // recheckAtSend refuses it
	}
	w, _ := cli.ActiveWording(s.p)
	cov := admissionCoverage(w, events, *events[i].Event.Snapshot, s.currentDenyList(ctx))
	if cov == nil {
		return nil
	}
	// A check made before the retail admission was never evaluated under
	// it, and the person never heard what it covers (its say lines).
	if a := slices.IndexFunc(events, func(se sealedEvent) bool { return se.Event.Admission == cov.ev }); a > i {
		return s.refusedByRules(admissionKey(cov.ev, "retail.refused.check_before"), "check "+check+" was made before this deal was admitted under the retail rules. Nothing was sent: run deal check again, and tell the person what it says")
	}
	w = packWords(w, cov.business())
	if len(cov.changes) > 0 {
		text := capitalized(w.Line("card.why.admission_not_covering", nil)) + ". " + cov.holdText(w) + " Nothing was sent."
		// The person's sentence is said only here, before the payment is
		// handed over: a later step of it can't say that it was not paid.
		return &rulesRefusal{error: cli.Hint(cli.ErrRefused, text), reason: cov.holdText(w) + " " + w.Line("retail.refused.stopped", nil)}
	}
	// Under the business rules a payment is referenced only by the seller's
	// order number: a card or Lightning reference is not an invoice.
	if ev := admittingEvent(events); ev != nil && isBusinessDigest(ev.PackDigest) && refType != merchantOrderType {
		return s.refusedByRules(admissionKey(cov.ev, "retail.refused.check_other_payment"), "check "+check+" was admitted for a payment by invoice, which is referenced only by the seller's order number, not by a "+refType+" reference. Nothing was sent")
	}
	// A card check is sent only as a card payment: under a reference type
	// a card checkout takes (an order number), never another rail's.
	if normRail(cov.rail) == "card" && !cardRefTypes[refType] {
		return s.refusedByRules(admissionKey(cov.ev, "retail.refused.check_other_payment"), "check "+check+" was admitted for a card payment, and a "+refType+" reference is not one. Nothing was sent: run deal check again with the rail the payment will run on")
	}
	return nil
}

// retailAdmissionUnderWay is the deal's admitting retail admission event,
// nil when it has none. It reads only the admission steps, so a step a
// library wrote in its own local form (one this command line cannot fold)
// does not stop a deal that was never admitted under the retail rules.
func (s *dealSession) retailAdmissionUnderWay(ctx context.Context, dealID string) (*dealAdmission, error) {
	st, err := s.dealStore(ctx)
	if err != nil {
		return nil, err
	}
	steps, err := st.StoredSteps(ctx, dealID)
	if err != nil {
		return nil, libErr(err)
	}
	for _, step := range steps {
		var kind struct {
			Kind string `json:"kind"`
		}
		if json.Unmarshal(step.Local, &kind) != nil || kind.Kind != "admission" {
			continue
		}
		var ev struct {
			Admission *dealAdmission `json:"admission"`
		}
		if err := json.Unmarshal(step.Local, &ev); err != nil {
			return nil, fmt.Errorf("deal %s's admission step cannot be read: %w", dealID, err)
		}
		if a := ev.Admission; a != nil && a.AdmitDigest != "" && isRetailDigest(a.PackDigest) {
			return a, nil
		}
	}
	return nil, nil
}

// cardRefTypes are the reference types a card checkout is paid under: the
// merchant's order number and the agentic checkouts' order ids.
var cardRefTypes = map[string]bool{merchantOrderType: true, "acp.order_id": true, "ucp.order_id": true}

// capitalized is s with its first letter in upper case.
func capitalized(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[n:]
}

// railWords is a rail as the person reads it.
func railWords(w cli.Wording, rail string) string {
	if rail == "" {
		return w.Line("retail.rail.unrecorded", nil)
	}
	return rail
}

// notCovering is the pay check's difference for a checkout the admission
// does not cover, nil when it covers it.
func (cov *retailCoverage) notCovering(w cli.Wording) *dealDifference {
	if cov == nil || len(cov.changes) == 0 {
		return nil
	}
	return &dealDifference{Question: "asked", Rule: ruleAdmissionNotCovering, Text: cov.holdText(w)}
}

// unpaid is whether the checkout of an admitted order names no way it is paid.
func (cov *retailCoverage) unpaid() bool {
	return cov != nil && !cov.noPayment && cov.rail == ""
}

// rulesLine names the rules a payment was admitted under, "" where the
// admission does not cover it.
func (cov *retailCoverage) rulesLine(w cli.Wording) string {
	if cov == nil || len(cov.changes) > 0 || cov.noPayment || cov.limit == nil {
		return ""
	}
	return resolveBitcoin(packWords(w, cov.business()).Line("retail.pay.limit", map[string]string{"limit": wireMoney(cov.limit.Amount, cov.limit.Currency)}))
}

// payLines are what a passing pay check on a retail deal tells the person
// before they pay: the payment type and whether it is refundable, the limit
// the admission used and, when no card was received, the point 6 sentence.
func (cov *retailCoverage) payLines(w cli.Wording) []string {
	if cov == nil || len(cov.changes) > 0 {
		return nil
	}
	var said []string
	for _, what := range cov.skipped {
		said = append(said, capitalized(what)+".")
	}
	if cov.noPayment {
		return said
	}
	w = packWords(w, cov.business())
	// Silence on refunds is said as that, never as a no (actionstate#4502).
	key := "retail.pay.refund_not_stated"
	switch {
	case cov.refundable == nil:
	case *cov.refundable:
		key = refundableKey(cov.rail, "retail.pay.refundable")
	default:
		key = "retail.pay.not_refundable"
	}
	refundable := w.Line(key, nil)
	lines := []string{w.Line("retail.pay.payment", map[string]string{"rail": railWords(w, cov.rail), "refundable": refundable})}
	if rules := cov.rulesLine(w); rules != "" {
		lines = append(lines, rules)
	}
	if line := admittedNoCard(w, cov.ev); line != "" {
		lines = append(lines, line)
	}
	return append(lines, said...)
}

// admittedNoCard is the point 6 sentence for an admission (design section
// 7), "" when it does not apply: derived from the event, never stored, so a
// later withdrawal changes nothing it shows.
func admittedNoCard(w cli.Wording, ev *dealAdmission) string {
	// The sentence speaks of the shop: a sale has none of it to say.
	if ev != nil && isSellerDigest(ev.PackDigest) {
		return ""
	}
	if ev == nil || ev.AdmitDigest == "" || ev.Approval == "" || ev.CardReceived || !isRetailDigest(ev.PackDigest) {
		return ""
	}
	return packWords(w, isBusinessDigest(ev.PackDigest)).Line("retail.admitted.no_card", nil)
}

// refusedNoPrice is an order whose offer states no price: the agent can put it
// right, so the sentence says what is missing and what to do.
func (s *dealSession) refusedNoPrice(ctx context.Context, d *v1Deal, business bool, msg string) error {
	w, _ := cli.ActiveWording(s.p)
	w = packWords(w, business)
	if d.Role == dealRoleSeller {
		w = prefixWords(w, sellingKeyPrefix)
	}
	return &rulesRefusal{error: cli.InputError(msg), reason: w.Line("retail.refused.no_price", map[string]string{"money": s.moneyLine(ctx, w, d, "retail.refused.nothing", "retail.refused.nothing_paid")}), requirement: "input"}
}
