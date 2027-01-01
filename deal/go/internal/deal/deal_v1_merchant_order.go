package deal

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// merchantOrderType is x-deal-v1's one private payment-ref type
// (xdealv1.MerchantOrderType, PROFILE §5): a merchant's order number on a
// card checkout, whose rail has no reference of its own (evidencebook#771).
const merchantOrderType = xdealv1.MerchantOrderType

// normalOrigin is a checkout origin in normal form (xdealv1.NormalOrigin),
// refused in the flag's terms.
func normalOrigin(raw string) (string, error) {
	origin, err := xdealv1.NormalOrigin(raw)
	if err != nil {
		return "", cli.InputError("--payment-ref-origin " + err.Error() + " (give the scheme and host only, such as https://shop.example)")
	}
	return origin, nil
}

// cardLike reports whether a reference is a card number (xdealv1.CardLike).
func cardLike(ref string) bool { return xdealv1.CardLike(ref) }

// refuseCardData refuses a payment reference that is a card number.
func refuseCardData(what, ref string) error {
	if cardLike(ref) {
		return cli.InputError(what + " looks like a card number (a card network's prefix and the card checksum): no card data goes in a payment reference. Give the rail's own reference; or, when the merchant's order number is what looks like a card, record the payment with no reference: the pay check says \"payment_ref_after_payment\": true, and deal settle --status settled takes --no-payment-ref")
	}
	return nil
}

// The row notes a card checkout's payment row carries (Sherlock2,
// evidencebook#771): plugin output beside the report, never in it.
const (
	noteRefAfterPayment = "payment reference recorded after payment: the checkout showed no reference before paying, so the merchant's order number was recorded once paid, and the payment was not bound to it beforehand"
	noteOneSided        = "the other side keeps no signed records of its own, so this record is one-sided: it holds your side only"
	notePrivateType     = "the payment's reference is the merchant's order number, in a type private to x-deal-v1 (" + merchantOrderType + "), which a generic verifier does not join, so the two sides' legs are not matched against each other"
	noteNoRef           = "no payment reference recorded, so this payment is not tied to an order number"
)

// v1PaymentRowNotes are the notes for a deal's payment rows, by row id:
// one-sided when the other side runs no layer; recorded after payment when a
// settled payment under the merchant order type rested on a pay check with
// no payment_ref, or no reference when it settled with none; the private type when the payment check read its legs
// unjoined under that type. It reads the deal's own sends and events and
// writes nothing.
func (s *dealSession) v1PaymentRowNotes(ctx context.Context, d *v1Deal, rows []string, payments map[string]xdealv1.PaymentResult) (map[string][]string, error) {
	var notes []string
	noLayer, err := s.v1NoLayer(ctx, d)
	if err != nil {
		return nil, err
	}
	if noLayer {
		notes = append(notes, noteOneSided)
	}
	q, err := s.db.QueryContext(ctx, `SELECT s.ref_type, s.ref_value, e.local FROM deal_v1_sends s JOIN deal_v1_events e ON e.deal_id=s.deal_id AND e.n=s.event_n WHERE s.deal_id=? AND s.leg_digest<>'' AND s.reverses=''`, d.DealID)
	if err != nil {
		if strings.Contains(err.Error(), "no such table") {
			q = nil
		} else {
			return nil, err
		}
	}
	merchant, after := false, false
	if q != nil {
		defer q.Close()
		for q.Next() {
			var refType, ref, local string
			if err := q.Scan(&refType, &ref, &local); err != nil {
				return nil, err
			}
			if refType != merchantOrderType {
				continue
			}
			merchant = true
			var ev dealEvent
			if err := json.Unmarshal([]byte(local), &ev); err != nil {
				return nil, fmt.Errorf("%w: deal %s's send event: %v", evidencebook.ErrCorrupt, d.DealID, err)
			}
			// A send whose leg settled keeps its amount (closeSend clears a
			// failed one's); one with no reference at send had none before
			// paying, and --status settled required the order number, or
			// --no-payment-ref for a shop that showed none.
			if ref == "" && ev.Act != nil && ev.Act.AmountMinor != nil {
				after = true
			}
		}
		if err := q.Err(); err != nil {
			return nil, err
		}
	}
	// Either side's own legs say whether the payment is under the merchant
	// order: a payee writes no send, so its payee leg is read (#772 review).
	// A settled leg under it with no value was recorded with --no-payment-ref.
	noRef := false
	book, err := s.ownBookV1(ctx, d)
	if err != nil {
		return nil, err
	}
	for i, r := range book {
		if _, ok := settleOf(r); !ok {
			continue
		}
		raw, err := s.ownSettleMember(ctx, d, i+1)
		if err != nil {
			return nil, err
		}
		var m struct {
			Status     string `json:"status"`
			PaymentRef struct {
				Type  string `json:"type"`
				Value string `json:"value"`
			} `json:"payment_ref"`
		}
		if json.Unmarshal(raw, &m) == nil && m.PaymentRef.Type == merchantOrderType {
			merchant = true
			if m.Status == legSettled && m.PaymentRef.Value == "" {
				noRef = true
			}
		}
	}
	switch {
	case noRef:
		notes = append(notes, noteNoRef)
	case after:
		notes = append(notes, noteRefAfterPayment)
	}
	out := map[string][]string{}
	for _, id := range rows {
		row := append([]string(nil), notes...)
		if res, ok := payments[id]; ok && merchant && res.Reason == xdealv1.ReasonUnjoined {
			row = append(row, notePrivateType)
		}
		if len(row) > 0 {
			out[id] = row
		}
	}
	return out, nil
}

// v1GateScrubbed is the share gate for an x-deal-v1 copy that carries the
// legs' payment references whole: the gate reads the copy with every
// reference blanked (scrubPaymentRefs), then reads each reference's own text
// against the deal's private values a checkout order number does not repeat
// (gateSecretsFor), so a held email or phone typed as the order number
// refuses the copy as it would anywhere else on the page (evidencebook#1123).
func v1GateScrubbed(data []byte, events []sealedEvent, audience string, own ...string) error {
	if err := v1ShareGate(scrubPaymentRefs(data), events, audience, own...); err != nil {
		return err
	}
	own = append(dealOwnIDs(events), own...)
	allowed := append(dealShareableIDs(events, audience), own...)
	secrets, words, placeWords := gateSecretsFor(events, true)
	if err := gateTypedAddresses(data, events); err != nil {
		return err
	}
	for _, ref := range paymentRefValues(data) {
		text := removeAllowed([]byte(foldText(ref)), allowed)
		if err := gateCheck(text, secrets, words, placeWords, allowed, 0); err != nil {
			return refRefusal(err, events, ref, text, allowed, slices.Concat(secrets, words, placeWords))
		}
		// An audit copy also refuses the short identifiers (a first name)
		// the generic check leaves alone, in a reference as on the page.
		if audience == dealprofile.AudienceAudit {
			if words := auditShortWords(events); len(words) > 0 {
				if err := gateCheck(text, nil, words, nil, allowed, 0); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// refRefusal is a payment reference's refusal with the steps that repeat the
// reference named by number and kind, never by value, so an agent can write
// its next note without it (actionstate#4255). held is what the whole deal
// keeps private: one step read alone loses the deal's exemptions (an amount
// stated in the clear elsewhere), so only needles in held count. When no step
// alone repeats it,
// or the reference holds card data, err is returned as it is.
func refRefusal(err error, events []sealedEvent, ref string, text []byte, allowed, held []string) error {
	if holdsCardData(ref) {
		return err
	}
	var steps []string
	for _, se := range events {
		secrets, words, placeWords := gateSecretsFor([]sealedEvent{se}, true)
		exempt := func(v string) bool { return !slices.Contains(held, v) }
		secrets, words, placeWords = slices.DeleteFunc(secrets, exempt), slices.DeleteFunc(words, exempt), slices.DeleteFunc(placeWords, exempt)
		if gateCheck(text, secrets, words, placeWords, allowed, 0) != nil {
			steps = append(steps, fmt.Sprintf("step %d (%s)", se.Event.N, se.Event.Kind))
		}
	}
	if len(steps) == 0 {
		return err
	}
	return cli.InputError("refusing to write the shared copy: the page would carry a private value: a payment's reference repeats one held in " +
		strings.Join(steps, ", ") + ". A sealed step cannot be changed")
}

// paymentRefValues are the non-empty payment_ref values of data, found by the
// same structure scrubPaymentRefs blanks; a card number is left to the gate's
// own check.
func paymentRefValues(data []byte) []string {
	var v any
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if dec.Decode(&v) != nil {
		return nil
	}
	var out []string
	var walk func(any)
	walk = func(x any) {
		switch t := x.(type) {
		case map[string]any:
			if ref, ok := t["payment_ref"].(map[string]any); ok {
				if s, ok := ref["value"].(string); ok && s != "" && !cardLike(s) {
					out = append(out, s)
				}
				// The origin is the merchant's own domain, a held value by
				// design, so it is read for card data only.
				if s, ok := ref["origin"].(string); ok && holdsCardData(s) {
					out = append(out, s)
				}
			}
			for _, v := range t {
				walk(v)
			}
		case []any:
			for _, v := range t {
				walk(v)
			}
		}
	}
	walk(v)
	return out
}

// holdsCardData reports whether the gate's generic patterns (a card number,
// a code word and number) find card data in a reference, labelled or not.
//
// The reference is read as plain text, never as a page, so markup in it (a
// <style> block) hides nothing from the check.
func holdsCardData(ref string) bool {
	return gateCheck([]byte(foldText(ref)), nil, nil, nil, nil, 0) != nil
}

// scrubPaymentRefs is the copy the share gate scans: data with the value and
// the origin of every payment_ref object blanked, by structure (evidencebook
// #771). A leg is sealed and sent whole, so its reference cannot be withheld
// from a shared copy; blanking it in the scanned text removes exactly the
// leg's own reference and nothing else, where cutting the value out as text
// would also cut it out of a private value elsewhere ("1234" out of a phone).
// A value that is a card number, or holds one the gate's own generic check
// finds ("visa-4111..."), is left for that check to refuse.
// Data that is not JSON, or holds no payment_ref, is returned as it is;
// numbers keep their text and nothing is HTML-escaped.
func scrubPaymentRefs(data []byte) []byte {
	var v any
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if dec.Decode(&v) != nil {
		return data
	}
	changed := false
	var walk func(any)
	walk = func(x any) {
		switch t := x.(type) {
		case map[string]any:
			if ref, ok := t["payment_ref"].(map[string]any); ok {
				if s, ok := ref["value"].(string); ok && !cardLike(s) && !holdsCardData(s) {
					ref["value"], changed = "", true
				}
				if _, ok := ref["origin"].(string); ok {
					ref["origin"], changed = "", true
				}
			}
			for _, v := range t {
				walk(v)
			}
		case []any:
			for _, v := range t {
				walk(v)
			}
		}
	}
	walk(v)
	if !changed {
		return data
	}
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	if enc.Encode(v) != nil {
		return data
	}
	return bytes.TrimRight(out.Bytes(), "\n")
}
