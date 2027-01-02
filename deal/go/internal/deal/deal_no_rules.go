// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"crypto/rand"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/actionstate/engine/go/admission"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// A sale by a person who has no selling rules at all (actionstate#4589):
// `deal agree` itself decides it over an empty pack, and every copy of the
// deal's report says that no rules were run. Nothing of the agent's picks
// this way, and a selling pack in any state closes it.

// noRulesPack is that pack: no rows, one tier. Only the engine refuses a pack
// without rows, and it isn't run.
//
//go:embed assets/packs/no-selling-rules.json
var noRulesPack []byte

var noRulesDigest = digestBytesHex(noRulesPack)

const (
	noRulesPackID = "asg/no-selling-rules/1.0.0"
	noRulesTier   = "no-rules"
	// noRulesRun is the status a program reads, and noRulesSaid the sentence
	// beside it, both sealed in the report.
	noRulesRun  = "none_run"
	noRulesSaid = "No selling rules were run."

	sellerPackPrefix = "asg/admission_seller/"
	// sellerAsked begins the card of a request for a signed answer to the
	// selling rules; the request's record names no pack.
	sellerAsked = "Approve the selling rules "
	// packActionShown notes that the person was shown a selling pack's card.
	packActionShown = "deal.pack.shown"
)

// sellingRulesState is what the person's check log last says of selling rules.
type sellingRulesState int

const (
	sellingNone sellingRulesState = iota
	sellingShown
	sellingRefused
	sellingApproved
	sellingWithdrawn
)

func sellingRulesOf(entries []packEntry) sellingRulesState {
	state := sellingNone
	for _, e := range entries {
		if !e.ofSellingRules() {
			continue
		}
		switch e.str("action_name") {
		case packActionApprove:
			if state = sellingApproved; e.str("decision") == "refuse_by_human" {
				state = sellingRefused
			}
		case packActionWithdraw:
			state = sellingWithdrawn
		default: // shown, or asked for
			if state == sellingNone {
				state = sellingShown
			}
		}
	}
	return state
}

// ofSellingRules is whether an entry is about a selling pack of any version.
func (e packEntry) ofSellingRules() bool {
	if strings.HasPrefix(e.str("pack_id"), sellerPackPrefix) || isSellerDigest(e.str("pack_digest")) {
		return true
	}
	reasons, _ := e.payload["reasons"].([]any)
	for _, r := range reasons {
		reason, _ := r.(map[string]any)
		if text, _ := reason["text"].(string); strings.HasPrefix(text, sellerAsked) {
			return true
		}
	}
	return false
}

// noteShown keeps in the person's own check log, once, that a selling pack's
// card was shown.
func (s *dealSession) noteShown(ctx context.Context, checker cli.Checker, p *admission.Pack) error {
	if !isSellerPack(p) {
		return nil
	}
	entries, err := s.packEntries(ctx, checker)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(entries, func(e packEntry) bool {
		return e.str("action_name") == packActionShown && e.str("pack_digest") == p.Digest
	}) {
		return nil
	}
	_, _, err = checker.SealActionRecord(ctx, gateSHA256Hex([]byte(packActionShown+"\x00"+p.Digest)),
		map[string]any{"action_name": packActionShown, "pack_id": p.ID, "pack_digest": p.Digest})
	return err
}

// boundAdmit is the admission decision kept for the deal, sealed or not: its
// digest and record, "" and nil without one.
func (s *dealSession) boundAdmit(ctx context.Context, dealID string) (string, *xdealv1.Record, error) {
	var digest string
	var payload []byte
	err := s.db.QueryRowContext(ctx, `SELECT admit_digest, payload FROM deal_v1_admits WHERE deal_id=?`, dealID).Scan(&digest, &payload)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, nil
	} else if err != nil {
		return "", nil, err
	}
	rec, err := xdealv1.Decode(payload)
	return digest, &rec, err
}

// noRulesAdmit is rec's body when it is an admit over the empty pack.
func noRulesAdmit(rec *xdealv1.Record) *xdealv1.AdmitBody {
	if rec == nil {
		return nil
	}
	if b, ok := rec.Body.(*xdealv1.AdmitBody); ok && b.PackDigest == noRulesDigest {
		return b
	}
	return nil
}

// admitWithoutRules decides a sale to a party without records when the person
// has no selling rules, just before it is agreed. Every other deal is left to
// its own admission. admit is --admit.
func (s *dealSession) admitWithoutRules(ctx context.Context, offerDigest, admit string) error {
	offer, err := s.offerByDigest(ctx, offerDigest)
	if err != nil || offer == nil {
		return err
	}
	dealID := offer.Record.Block.DealID
	d, err := s.store.Repair(ctx, dealID)
	if err != nil {
		return libErr(err)
	}
	if d == nil || d.OwnAgreementID != "" {
		return nil
	}
	bound, rec, err := s.boundAdmit(ctx, dealID)
	if err != nil {
		return err
	}
	ours := noRulesAdmit(rec)
	if admit != "" && admit != bound {
		payload, err := s.journalPayload(ctx, admit)
		if err != nil || payload == nil {
			return err
		}
		if cited, err := xdealv1.Decode(payload); err == nil && noRulesAdmit(&cited) != nil {
			return cli.Hint(cli.ErrRefused, "the admit "+admit+" says that no selling rules were run, and `deal agree` alone makes that decision, for the deal it is made on: leave --admit out")
		}
	}
	if ours == nil {
		if admit != "" || bound != "" {
			return nil
		}
		if ev, err := s.retailAdmissionUnderWay(ctx, dealID); err != nil || ev != nil {
			return err
		}
	}
	// The decision can be bound by other means than this command, so a kept one
	// is held to the same conditions.
	// This offer decides, not the deal's row: a deal can hold more than one.
	body, ok := proposeOf(offer.Record)
	if !ok || !offer.Own || body.Role != dealRoleSeller || body.To.V != nil {
		if ours == nil {
			return nil
		}
		return cli.Hint(cli.ErrRefused, "deal "+dealID+"'s admission decision says that no selling rules were run, and only a sale to a buyer who keeps no records is decided so. A deal has one decision: make a new offer")
	}
	if owesMoney(body.TermsRows, dealRoleSeller) {
		return cli.Hint(cli.ErrRefused, "by this offer the person pays money too, and that is not agreed without selling rules")
	}
	again := ""
	if ours != nil {
		again = ". This deal was decided without rules before, and a deal has one decision: make a new offer once they have answered"
	}
	checker, err := s.packChecker(ctx)
	if err != nil {
		return err
	}
	entries, err := readPackEntries(s, ctx, checker)
	if err != nil {
		return s.refusedOrder(ctx, d, sellingKeyPrefix+"retail.refused.record_unreadable", "no sale is agreed: "+err.Error())
	}
	switch sellingRulesOf(entries) {
	case sellingShown:
		key := "retail.refused.shown"
		if ours != nil {
			key = "retail.refused.shown_before"
		}
		return s.refusedOrder(ctx, d, sellingKeyPrefix+key, "the person was shown selling rules and has not answered, so this sale is not agreed: show them the rules again with `deal pack approve --pack PACK --show-card` and ask for their answer"+again)
	case sellingRefused:
		return s.refusedOrder(ctx, d, sellingKeyPrefix+"retail.refused.answered_no", "the person said no to the selling rules, so this sale is not agreed: if they change their mind, run `deal pack approve --pack PACK` and have them answer it"+again)
	case sellingWithdrawn:
		return s.refusedOrder(ctx, d, sellingKeyPrefix+"retail.refused.approval_ended", "the person withdrew the selling rules, so this sale is not agreed: run `deal pack approve --pack PACK` and have them answer it"+again)
	case sellingApproved:
		if ours != nil {
			return s.refusedOrder(ctx, d, sellingKeyPrefix+"retail.refused.decided_before", "the person has selling rules now, and this deal was decided without rules before: make a new offer, and admit it with `deal admit --pack PACK`")
		}
		return cli.InputError("the person has approved selling rules, so the sale is decided under them: run `deal admit --deal " + dealID + " --pack PACK`, then agree")
	}
	events, err := s.v1Events(ctx, dealID)
	if err != nil {
		return err
	}
	st, err := foldDeal(events)
	if err != nil {
		return err
	}
	buyer := counterpartyKeys(st.open.Who, st.open.Channel)
	if len(buyer) == 0 {
		return cli.InputError("deal " + dealID + "'s opening names the buyer by no identifier the deny list can be compared with: seal the opening with the buyer's domain, email, phone or profile id")
	}
	if s.readDenyList(ctx, checker, entries).denies(buyer) {
		return s.refusedOrder(ctx, d, sellingKeyPrefix+"retail.refused.denied", "the buyer is on the person's deny list, so this sale is not agreed")
	}
	a, err := noRulesDecision(rec)
	if err != nil {
		return err
	}
	_, err = s.store.Admit(ctx, dealID, a)
	return admitErr(err)
}

// noRulesDecision is the decision over the empty pack, or the one a stopped run
// kept, byte for byte.
func noRulesDecision(kept *xdealv1.Record) (dealapi.Admission, error) {
	at, nonce := cli.Clock().UTC().Truncate(time.Second), ""
	if b := noRulesAdmit(kept); b != nil {
		was, err := time.Parse(time.RFC3339, kept.Block.At)
		if err != nil {
			return dealapi.Admission{}, err
		}
		at, nonce = was, b.Nonce
	} else {
		raw := make([]byte, 32)
		if _, err := rand.Read(raw); err != nil {
			return dealapi.Admission{}, err
		}
		nonce = hex.EncodeToString(raw)
	}
	out, err := json.Marshal(map[string]any{
		"verdict": "GO", "tier": noRulesTier, "rows": []any{}, "card_received": false, "admits_deal": true,
		"pack": map[string]string{"id": noRulesPackID, "digest": noRulesDigest},
		"admit": map[string]any{"outcome": "GO", "tier": noRulesTier, "rows": []any{}, "asks": []any{}, "answers": []any{},
			"pack_digest": noRulesDigest, "card_digest": nil, "nonce": nonce},
	})
	if err != nil {
		return dealapi.Admission{}, err
	}
	a, err := dealapi.ParseAdmission(out, at)
	return a, libErr(err)
}

// soldWithoutRules is whether the holder's agreement cites a decision over the
// empty pack.
func (s *dealSession) soldWithoutRules(ctx context.Context, d *v1Deal) (bool, error) {
	if d == nil {
		return false, nil
	}
	ag, err := s.ownAgreement(ctx, d)
	if err != nil || ag == nil || ag.Role != dealRoleSeller || ag.Admit == nil {
		return false, err
	}
	payload, err := s.journalPayload(ctx, ag.Admit.Digest)
	if err != nil {
		return false, err
	}
	if payload == nil {
		return false, unreadAdmit(d.DealID, "the journal doesn't hold it")
	}
	rec, err := xdealv1.Decode(payload)
	if err != nil {
		return false, unreadAdmit(d.DealID, err.Error())
	}
	return noRulesAdmit(&rec) != nil, nil
}

// unreadAdmit stops a copy that could leave the sentence out.
func unreadAdmit(dealID, why string) error {
	return cli.InputError("the admission decision that deal " + dealID + "'s agreement cites can't be read (" + why + "), so it can't be said whether selling rules were run")
}

// owesMoney is whether side owes a payment row of these terms.
func owesMoney(rows xdealv1.TermsRows, side string) bool {
	return slices.ContainsFunc(rows.Rows, func(r xdealv1.Row) bool {
		_, owed := dealapi.OwedCurrency(&r)
		return owed && r.OwedBy == side
	})
}

// noBookError is that the book of an agreed deal can't be read, or is empty. It
// says what the error it marks says.
type noBookError struct{ error }

func (e noBookError) Unwrap() error { return e.error }

// ownAgreement is the holder's agreement to this deal, nil before one; one that
// can't be read, or is another deal's, is an error.
func (s *dealSession) ownAgreement(ctx context.Context, d *v1Deal) (*xdealv1.AgreeBody, error) {
	if d.OwnAgreementID == "" {
		return nil, nil
	}
	book, err := s.ownBookV1(ctx, d)
	if err != nil {
		return nil, noBookError{err}
	}
	if len(book) == 0 {
		return nil, noBookError{unreadSide(d.DealID, "agreement")}
	}
	if book[0].Block.DealID == d.DealID {
		if ag, ok := agreeOf(book[0]); ok && ag.Kind == xdealv1.KindAgreement {
			return ag, nil
		}
	}
	return nil, unreadSide(d.DealID, "agreement")
}

// sellsOn is whether the holder sells on the deal, and whether the seller owes
// money by its terms. The agreement and the offer it cites say so, one that a
// stopped run left half recorded included; the deal's row does only before any.
func (s *dealSession) sellsOn(ctx context.Context, dealID string) (sells, owes bool, err error) {
	st, err := s.dealStore(ctx)
	if err != nil {
		return false, false, err
	}
	d, err := st.Repair(ctx, dealID)
	if err != nil || d == nil {
		return false, false, libErr(err)
	}
	digest, role := d.OfferDigest, d.Role
	ag, err := s.ownAgreement(ctx, d)
	if err != nil {
		return false, false, err
	}
	if ag != nil {
		digest, role = ag.Offer.Digest, ag.Role
	}
	if role != dealRoleSeller {
		return false, false, nil
	}
	offer, err := s.offerByDigest(ctx, digest)
	if err != nil {
		return false, false, err
	}
	if offer == nil {
		return false, false, unreadSide(dealID, "offer")
	}
	body, ok := proposeOf(offer.Record)
	if !ok {
		return false, false, unreadSide(dealID, "offer")
	}
	return true, owesMoney(body.TermsRows, dealRoleSeller), nil
}

func unreadSide(dealID, record string) error {
	return cli.InputError("the " + record + " of deal " + dealID + " can't be read, so it can't be said which side this is")
}

// saidNoRules adds the status and its sentence to what deal agree prints.
func saidNoRules(said func(map[string]any) map[string]any) func(map[string]any) map[string]any { //nolint:antislop // the signature writeAgreement takes
	return func(res map[string]any) map[string]any { //nolint:antislop // as above
		if said != nil {
			res = said(res)
		}
		res["selling_rules"], res["selling_rules_note"] = noRulesRun, noRulesSaid
		return res
	}
}

// sayNoRules puts the status into the text a copy's report seals.
func (s *dealSession) sayNoRules(ctx context.Context, d *v1Deal, rc *xdealv1.ReportCopy) error {
	none, err := s.soldWithoutRules(ctx, d)
	if none {
		rc.Text = map[string]any{"selling_rules": noRulesRun, "selling_rules_note": noRulesSaid}
	}
	return err
}

// reportSaysNoRules is whether a bundle's sealed v1 report says so. The bundle
// decides only whether: the sentence printed is this program's.
func reportSaysNoRules(bundle map[string]interface{}) bool { //nolint:antislop // the decoded bundle, as every reader here takes it
	exts, _ := bundle["extensions"].(map[string]interface{})
	x, _ := exts[DealReportExtension].(map[string]interface{})
	report, _ := x["agent_input"].(map[string]interface{})
	text, _ := report["report"].(map[string]interface{})
	return report["profile"] == xdealv1.Profile && text["selling_rules"] == noRulesRun
}

// sellingRulesField is the report member that says whether selling rules were run.
const sellingRulesField = "selling_rules"

// What is said of a report whose entry on the selling rules this version can't
// take: on a sale after the sentence for an unknown value, on a purchase in its
// place, since no update makes that entry right.
const (
	rulesNotTold     = "It can't be told whether selling rules were run."
	rulesOnAPurchase = "This copy carries a selling-rules entry that a purchase shouldn't have. Ask the sender for a new copy."
)

// unknownSellingRules is what to say of a sealed v1 report that says of the
// selling rules what this version does not know: another value, its sentence
// without a value, or either on a deal where the holder buys. Such a copy is
// never told as checked. It is "" for a report with neither member, which says
// nothing of them and is read as ever. section is the report's, which the rule
// verified.
func unknownSellingRules(report, section map[string]interface{}) string { //nolint:antislop // the decoded report and section, as their reader holds them
	text, _ := report["report"].(map[string]interface{})
	value, there := text[sellingRulesField]
	_, noted := text["selling_rules_note"]
	if !there && !noted {
		return ""
	}
	book, _ := section["book"].(map[string]interface{})
	if pair, err := json.Marshal(book["agreement"]); err == nil {
		if first, err := xdealv1.VerifyBook(pair); err == nil {
			if ag, ok := agreeOf(first.Record); ok && ag.Role != dealRoleSeller {
				return rulesOnAPurchase
			} else if ok && value == noRulesRun {
				return ""
			}
		}
	}
	if value == noRulesRun { // a value we know; the agreement that says who sells doesn't read
		return rulesNotTold
	}
	said, _ := value.(string)
	return (&xdealv1.UnknownValueError{Field: sellingRulesField, Value: said}).Note() + " " + rulesNotTold
}

// refuseSellersPay refuses to pay on a deal where the holder sells and owes no
// money by its terms: it would be a purchase that no rules looked at. An error
// that is a noBookError says that it couldn't be asked; v1PayHold holds the payment then.
func (s *dealSession) refuseSellersPay(ctx context.Context, dealID string) error {
	sells, owes, err := s.sellsOn(ctx, dealID)
	if err != nil || !sells || owes {
		return err
	}
	return cli.InputError("nothing is paid on this deal: this side sells on it. Money back to the buyer is a cancel check. What the person buys is a deal of its own, whose offer has \"role\": \"buyer\"")
}
