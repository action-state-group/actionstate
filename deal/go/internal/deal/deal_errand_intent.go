package deal

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// The records today's assistant writes before it asks, written by the program
// from what the errand holds (actionstate#4567).

// errandRequest is what the person asked for, as data: read from their words,
// as an intent note is. Every member is optional and none is invented.
type errandRequest struct {
	Item          string `json:"item,omitempty"`
	Quantity      *int64 `json:"quantity,omitempty"`
	MaxTotalMinor *int64 `json:"max_total_minor,omitempty"`
	Currency      string `json:"currency,omitempty"`
}

func readErrandRequest(raw []byte) (*errandRequest, error) {
	var r errandRequest
	if err := cli.DecodeJSONAs("--input", raw, &r); err != nil {
		return nil, err
	}
	if r.MaxTotalMinor != nil && (*r.MaxTotalMinor <= 0 || r.Currency == "") {
		return nil, cli.InputError("max_total_minor is a positive amount in minor units, with its currency")
	}
	return &r, nil
}

// errandAsked is the person's words in errand, and what was read from them as
// data, each member as last said. "" words: the person asked for nothing here.
func (s *dealSession) errandAsked(ctx context.Context, errand string) (words string, asked errandRequest, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT local FROM deal_v1_events WHERE deal_id=? ORDER BY n`, errand)
	if err != nil {
		return "", asked, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var local string
		if err := rows.Scan(&local); err != nil {
			return "", asked, err
		}
		var ev dealEvent
		if err := json.Unmarshal([]byte(local), &ev); err != nil || ev.Message == nil {
			return "", asked, errors.Join(cli.ErrConflict, err)
		}
		if ev.Message.From != "user" {
			continue
		}
		words = strings.TrimSpace(words + "\n" + strings.TrimSpace(ev.Message.Text))
		// A later note changes only what it says.
		if a := ev.Message.Asked; a != nil {
			if a.Item != "" {
				asked.Item = a.Item
			}
			if a.Quantity != nil {
				asked.Quantity = a.Quantity
			}
			if a.MaxTotalMinor != nil {
				asked.MaxTotalMinor, asked.Currency = a.MaxTotalMinor, a.Currency
			} else if a.Currency != "" && asked.MaxTotalMinor == nil {
				asked.Currency = a.Currency
			}
		}
	}
	return words, asked, rows.Err()
}

// errandPrepare seals, for a deal the program wrote for an errand, what an
// assistant seals before it asks: the intent with its opening, and the
// admission decision under the offer's rules. Any other deal is left alone,
// and so is a record already sealed.
func errandPrepare(c *cobra.Command, dealID string, snap dealSnapshot) (err error) {
	p, err := cli.Selected(c)
	if err != nil {
		return err
	}
	ctx := c.Context()
	s, err := openDealFor(ctx, p, dealID)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, s.close()) }()
	errand, _, err := s.errandDeal(ctx, dealID)
	if err != nil || errand == "" {
		return err
	}
	if err := s.ensureV1Tables(ctx); err != nil {
		return err
	}
	events, err := s.v1Events(ctx, dealID)
	if err != nil {
		return err
	}
	if len(events) == 0 {
		// The opening is sealed once: one that names nobody could never be paid.
		if snap.Who == nil || len(counterpartyKeys(*snap.Who, "")) == 0 {
			return cli.InputError("an errand's first check says who it is with: \"who\" holds the shop's domain, email, phone or profile id. Nothing was recorded")
		}
		// The opening keeps no way to pay: it is sealed once, and the rules
		// read the one of the payment check the person's card shows.
		opened := snap
		opened.Recourse = nil
		if err := s.errandIntent(c, dealID, errand, opened); err != nil {
			return err
		}
		if events, err = s.v1Events(ctx, dealID); err != nil {
			return err
		}
	}
	// The admission is sealed once, at a payment check: the rules read how it
	// is paid, which the check of anything else does not state.
	if snap.Action != "pay" {
		return nil
	}
	// An admission event with no sealed admit is a run that stopped between
	// the two: errandAdmit finishes it.
	if admittingEvent(events) != nil {
		var held string
		err := s.db.QueryRowContext(ctx, `SELECT admit_digest FROM deal_v1_admits WHERE deal_id=?`, dealID).Scan(&held)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if held != "" {
			payload, err := s.journalPayload(ctx, held)
			if err != nil {
				return err
			}
			if payload != nil {
				return nil
			}
		}
	}
	s.payRecourse = snap.Recourse
	return s.errandAdmit(c, dealID)
}

// errandIntent is the intent and opening from what the errand holds.
func (s *dealSession) errandIntent(c *cobra.Command, dealID, errand string, snap dealSnapshot) error {
	ctx := c.Context()
	words, asked, err := s.errandAsked(ctx, errand)
	if err != nil {
		return err
	}
	if words == "" {
		return errors.Join(cli.ErrConflict, errors.New("the errand of this offer holds nothing the person asked for"))
	}
	intent := map[string]any{"verbatim": words}
	if asked.MaxTotalMinor != nil {
		intent["max_total_minor"] = *asked.MaxTotalMinor
	}
	said := map[string]any{}
	if asked.Item != "" {
		said["item"] = asked.Item
	}
	if asked.Quantity != nil {
		said["quantity"] = *asked.Quantity
	}
	if asked.Currency != "" {
		said["currency"] = asked.Currency
	}
	if len(said) > 0 {
		intent["asked"] = said
	}
	raw, err := json.Marshal(intent)
	if err != nil {
		return err
	}
	opening, err := json.Marshal(map[string]any{"type": "purchase", "who": snap.Who, "recourse": snap.Recourse})
	if err != nil {
		return err
	}
	if err := intentCurrency(s.p, raw); err != nil {
		return sayRulesRefusal(c, s.p, err)
	}
	_, _, err = s.useV1Note(ctx, dealID, "intent", raw, opening)
	return err
}

// errandDeal is the errand the program wrote dealID's offer for and that
// offer as it was made; "" for any other deal.
func (s *dealSession) errandDeal(ctx context.Context, dealID string) (errand string, offer []byte, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT errand_id, body FROM deal_errand_deals WHERE deal_id=?`, dealID).Scan(&errand, &offer)
	if errors.Is(err, sql.ErrNoRows) || err != nil && strings.Contains(err.Error(), "no such table") {
		return "", nil, nil
	}
	return errand, offer, err
}

// dateNotNamedNote says a date of the offer has passed that the shop never
// named: it is nobody's breach of the shop's word.
const dateNotNamedNote = "this date was set by you or your assistant, the seller never named it; no breach is claimed against the seller on it"

// passedDateNote is dateNotNamedNote once a due date or a dispute window the
// shop did not state has passed, else "".
func (s *dealSession) passedDateNote(ctx context.Context, dealID string, now time.Time) (string, error) {
	_, raw, err := s.errandDeal(ctx, dealID)
	if err != nil || raw == nil {
		return "", err
	}
	var offer struct {
		Terms struct {
			Conditions map[string]string `json:"conditions"`
		} `json:"terms"`
		Rows struct {
			Rows []map[string]json.RawMessage `json:"rows"`
		} `json:"terms_rows"`
	}
	if err := json.Unmarshal(raw, &offer); err != nil {
		return "", errors.Join(cli.ErrConflict, err)
	}
	unstated := strings.Split(offer.Terms.Conditions[datesNotStated], ", ")
	for _, row := range offer.Rows.Rows {
		for _, name := range []string{"due", "window_end"} {
			var date struct {
				At string `json:"at"`
			}
			if !slices.Contains(unstated, name) || json.Unmarshal(row[name], &date) != nil {
				continue
			}
			if at, err := time.Parse(time.RFC3339, date.At); err == nil && now.After(at) {
				return dateNotNamedNote, nil
			}
		}
	}
	return "", nil
}

// agreeByPassed says the errand offer of dealID can no longer be agreed.
func (s *dealSession) agreeByPassed(ctx context.Context, dealID string, now time.Time) (bool, error) {
	_, raw, err := s.errandDeal(ctx, dealID)
	if err != nil || raw == nil {
		return false, err
	}
	var offer struct {
		AgreeBy time.Time `json:"agree_by"`
	}
	if err := json.Unmarshal(raw, &offer); err != nil {
		return false, errors.Join(cli.ErrConflict, err)
	}
	return now.After(offer.AgreeBy), nil
}

// ruleAgreementNeeded is the difference that asks before an errand's first
// payment: the yes agrees the shop's stated offer as well as paying.
const ruleAgreementNeeded = "agreement_needed"

// errandUnagreed says dealID is an errand's offer nobody agreed yet.
func (s *dealSession) errandUnagreed(ctx context.Context, dealID string) (bool, error) {
	errand, _, err := s.errandDeal(ctx, dealID)
	if err != nil || errand == "" {
		return false, err
	}
	d, err := s.v1DealOf(ctx, dealID)
	if err != nil {
		return false, err
	}
	return d == nil || d.OwnAgreementID == "", nil
}

// errandAgree seals an errand's agreement before its send, on the person's yes
// to the check, under the same conditions as `deal agree`. With no yes it seals nothing, and the send is refused as one
// with no agreement.
func errandAgree(c *cobra.Command, dealID, check string, history *receivedHistory) (err error) {
	p, err := cli.Selected(c)
	if err != nil {
		return err
	}
	ctx := c.Context()
	s, err := openDealFor(ctx, p, dealID)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, s.close()) }()
	unagreed, err := s.errandUnagreed(ctx, dealID)
	if err != nil || !unagreed {
		return err
	}
	cad, err := s.requireMigrated(ctx)
	if err != nil {
		return err
	}
	if err := s.ensureV1Tables(ctx); err != nil {
		return err
	}
	// The yes is read as it was sealed.
	s.decides = dealID
	events, err := s.decide(ctx, dealID)
	if err != nil {
		return err
	}
	// --check may be the check_id `deal check` printed.
	if check, err = s.resolveV1Check(ctx, dealID, check); err != nil {
		return err
	}
	if !errandYes(events, check) {
		return nil
	}
	// Everything the send holds the check to is held before the agreement is
	// sealed: a check that will not send agrees nothing.
	if err := refuseOldCheck(events, check, cli.Clock().UTC()); err != nil {
		return err
	}
	if err := s.recheckAtSend(ctx, dealID, events, check, history); err != nil {
		return err
	}
	// An offer whose time to agree, which the shop never named, has run out
	// is not agreed: the refusal says whose date that was.
	if late, err := s.agreeByPassed(ctx, dealID, cli.Clock().UTC()); err != nil || late {
		return errors.Join(err, cli.InputError("the time to agree to this offer has passed: "+dateNotNamedNote+". Begin the purchase again with the person's words (`deal note --from person`) and note the shop's statement in it."))
	}
	d, err := s.v1DealOf(ctx, dealID)
	if err != nil || d == nil {
		return errors.Join(cli.ErrConflict, err)
	}
	// What the record says is not this command's answer.
	out := c.OutOrStdout()
	c.SetOut(io.Discard)
	defer c.SetOut(out)
	_, err = s.agreeOffer(ctx, c, cad, d.OfferDigest, "", "")
	return err
}

// errandAdmit seals the admission decision under the pack the offer names, as
// `deal admit --pack` does. A pack this program does not carry seals none, and
// the agreement then meets the same refusal as by hand.
func (s *dealSession) errandAdmit(c *cobra.Command, dealID string) error {
	ctx := c.Context()
	_, body, err := s.errandDeal(ctx, dealID)
	if err != nil {
		return err
	}
	var offer xdealv1.ProposeBody
	if err := cli.DecodeJSONAs("the offer", body, &offer); err != nil {
		return err
	}
	for _, raw := range embeddedPacks {
		pack, err := retailPackOf(raw)
		if err != nil {
			return err
		}
		if pack.Digest != offer.PackDigest {
			continue
		}
		out := c.OutOrStdout()
		c.SetOut(io.Discard)
		defer c.SetOut(out)
		return s.admitPack(ctx, c, dealID, pack, raw, cardFiles{})
	}
	return nil
}

// errandYes says the person's own words said yes to the payment check, the
// last one of its payment, and nothing has taken it back.
func errandYes(events []sealedEvent, checkDigest string) bool {
	si := slices.IndexFunc(events, func(se sealedEvent) bool { return se.Digest == checkDigest && se.Event.Snapshot != nil })
	if si < 0 || events[si].Event.Snapshot.Action != "pay" {
		return false
	}
	// A later payment check replaces this one.
	if slices.ContainsFunc(events[si+1:], func(se sealedEvent) bool { return se.Event.Snapshot != nil && se.Event.Snapshot.Action == "pay" }) {
		return false
	}
	asked := checkStep(events, checkDigest)
	ci := slices.IndexFunc(events, func(se sealedEvent) bool { return se.CapsuleID == asked })
	if ci < 0 || checkRefused(events, ci) {
		return false
	}
	var last *dealApproval
	for _, se := range events[ci+1:] {
		if a := se.Event.Approval; a != nil && a.Check == asked {
			last = a
		}
	}
	return last != nil && last.Proceed && last.Reason == "" && last.Approver == "user"
}

// ruleErrandLimit is the difference that asks about a payment over the top
// amount the person has said for the errand since, or before, its intent.
const ruleErrandLimit = "errand_limit"

// errandOverLimit says a payment of dealID, or the most it may take, is over
// the errand's top amount, or is in a currency that amount does not compare in.
func (s *dealSession) errandOverLimit(ctx context.Context, dealID string, state dealState, snap dealSnapshot) (string, error) {
	errand, _, err := s.errandDeal(ctx, dealID)
	if err != nil || errand == "" {
		return "", err
	}
	_, asked, err := s.errandAsked(ctx, errand)
	if err != nil || asked.MaxTotalMinor == nil {
		return "", err
	}
	limit := formatMoney(*asked.MaxTotalMinor, strings.ToUpper(asked.Currency))
	// The terms the payment is on, as the limit rule reads them: what the
	// check leaves out is the agreed offer's.
	_, proposed, _ := state.proposal(&snap)
	currency := strings.ToUpper(cli.FirstNonEmpty(proposed.Currency, state.open.Terms.Currency))
	if currency != "" && !strings.EqualFold(currency, asked.Currency) {
		return "You said at most " + limit + " for this, and this payment is in " + currency + ".", nil
	}
	total, _ := limitBound(proposed, snap)
	if total == nil || *total <= *asked.MaxTotalMinor {
		return "", nil
	}
	return "This payment may take " + formatMoney(*total, strings.ToUpper(asked.Currency)) + ", more than the " + limit + " you said for this.", nil
}
