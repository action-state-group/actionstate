// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"slices"
	"strings"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/internal/knownterm"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// shopNumberMember is a condition that holds a number of the shop's own, and
// the member of a Store API line that proves it.
type shopNumberMember struct {
	member string
	of     func(wooLine) string
}

var shopNumberConditions = map[string]shopNumberMember{
	shopSKUCondition: {"sku", func(l wooLine) string { return l.SKU }},
}

// shopNumbers are the numbers a deal knows to be its shop's own, whatever
// their digits look like (actionstate#4389): the shop's sealed cart gives them
// for the one line it holds. The zero value knows none.
type shopNumbers struct {
	lines []wooLine
	// used are the known numbers the deal's terms name, by member.
	used map[string][]string
}

// shopCartLines are the single lines of the deal's sealed carts that deal
// shop fetched with success.
func shopCartLines(events []sealedEvent) []wooLine {
	var out []wooLine
	for _, se := range events {
		e := se.Event.Evidence
		if e == nil || e.Wrapped == nil || e.Wrapped.Type != shopTypeCart || !shopAnswered(e) {
			continue
		}
		if d, err := readWoo(&shopAnswer{body: e.Wrapped.Object}); err == nil {
			if line, ok := d.single(); ok {
				out = append(out, line)
			}
		}
	}
	return out
}

// shopAnswered is whether the evidence is an answer deal shop kept whole, and
// the shop sent it with success (an added item is answered with 201).
func shopAnswered(e *dealEvidence) bool {
	return e.Source == wrappedSource && e.Wrapped != nil && e.Wrapped.held() == wrappedHeldOctets &&
		shopAbout.MatchString(e.About) && strings.Contains(e.About, ", HTTP 2")
}

// likeCard is whether a copy with this number in it would be refused as one
// with a card number.
func likeCard(value string) bool {
	return gateCardNumber([]byte(strings.ToLower(foldText(value))))
}

// term is whether value, the condition name of terms about item, is the
// number the shop gives that very item. One that reads as a card number never
// is.
func (k shopNumbers) term(item, name, value string) bool {
	c, ok := shopNumberConditions[name]
	return ok && !likeCard(value) && slices.ContainsFunc(k.lines, func(l wooLine) bool {
		return l.names(item) && sameNumber(c.of(l), value)
	})
}

// knownShopNumbers are the numbers of a deal's shop that its terms name.
func knownShopNumbers(events []sealedEvent) shopNumbers {
	k := shopNumbers{lines: shopCartLines(events), used: map[string][]string{}}
	if len(k.lines) == 0 {
		return k
	}
	for _, se := range events {
		for _, t := range eventTerms(se.Event) {
			for name, v := range t.Conditions {
				if k.term(t.Item, name, v) {
					member := shopNumberConditions[name].member
					k.used[member] = append(k.used[member], v)
				}
			}
		}
	}
	return k
}

// in is k for the text of e: none, unless e is an answer deal shop kept.
func (k shopNumbers) in(e *dealEvidence) []shopNumbers {
	if len(k.used) == 0 || !shopAnswered(e) {
		return nil
	}
	return []shopNumbers{k}
}

// at is whether raw, the value at a place in a shop's answer, is a known
// number in its own member.
func (k shopNumbers) at(place jsontext.Pointer, raw string) bool {
	return slices.Contains(k.used[place.LastToken()], raw)
}

// knownShopTerms are the known numbers of a record about to be sealed, each at
// its own place in the record's terms.
func knownShopTerms(payload []byte, events []sealedEvent) knownterm.Set {
	at := map[string]string{}
	k := shopNumbers{lines: shopCartLines(events)}
	if len(k.lines) == 0 {
		return knownterm.Set{}
	}
	for slot, t := range recordTerms(payload) {
		for name, v := range t.Conditions {
			if k.term(t.Item, name, v) {
				at["$.body."+slot+".conditions."+name] = v
			}
		}
	}
	return knownterm.Of(at)
}

type recordTermsSlot struct {
	Item       string            `json:"item"`
	Conditions map[string]string `json:"conditions"`
}

// recordTerms are the terms a record states, by the member they stand in.
func recordTerms(payload []byte) map[string]recordTermsSlot {
	var record struct {
		Body map[string]json.RawMessage `json:"body"`
	}
	if json.Unmarshal(payload, &record) != nil {
		return nil
	}
	out := map[string]recordTermsSlot{}
	for _, slot := range itemSlots {
		var t recordTermsSlot
		if raw, ok := record.Body[slot]; ok && json.Unmarshal(raw, &t) == nil {
			out[slot] = t
		}
	}
	return out
}

// shopCardNumber is the refusal of a shop's number that reads as a card
// number.
type shopCardNumber struct{ error }

func (r *shopCardNumber) Unwrap() error { return r.error }

// shopNumberLikeCard refuses a record whose terms give a shop's number that
// reads as a card number: before any payment, since no copy could carry it.
func shopNumberLikeCard(payload []byte) error {
	for _, t := range recordTerms(payload) {
		for name := range shopNumberConditions {
			if likeCard(t.Conditions[name]) {
				return &shopCardNumber{cli.InputError("refusing to seal: terms.conditions." + name + " looks like a card number, so this purchase cannot be recorded")}
			}
		}
	}
	return nil
}

// shopNumberRefusal is refused, with what is missing added for a shop's number
// that reads as a phone number while the deal holds no cart.
func shopNumberRefusal(refused error, se *dealprofile.StageError, events []sealedEvent) error {
	if se == nil || !strings.HasPrefix(se.Detail, "raw phone number") {
		return refused
	}
	_, ok := shopNumberConditions[refusedCondition(se.Detail)]
	if ok && !slices.ContainsFunc(events, func(se sealedEvent) bool {
		e := se.Event.Evidence
		return e != nil && e.Wrapped != nil && e.Wrapped.Type == shopTypeCart
	}) {
		return cli.InputError(refused.Error() + ". The deal holds no cart of the shop that shows it is its article number (deal shop seal ties the shop's kept answers to the deal)")
	}
	return refused
}

// sayShopNumberRefusal tells the person why a shop's number stopped the
// purchase. Any other error is returned as it is.
func sayShopNumberRefusal(c *cobra.Command, p cli.Profile, err error) error {
	var r *shopCardNumber
	if !errors.As(err, &r) {
		return err
	}
	out := cli.Speak(map[string]any{"error": cli.SafeError(err)}, p, func(w cli.Wording) cli.Narration {
		return cli.Narration{Voice: cli.VoiceError, Hold: true, Say: w.Line("say.shop.card_number", nil)}
	})
	return errors.Join(err, cli.Output(c, out))
}
