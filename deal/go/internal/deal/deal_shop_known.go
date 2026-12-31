// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/internal/knownterm"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// shopNumberMember is a condition that holds a number of the shop's own, the
// member of the shop's line that proves it, the numbers that can be compared,
// what it is in words, and what the deal has to hold for it.
type shopNumberMember struct {
	member string
	form   *regexp.Regexp
	words  string
	proof  string
	// unproven is said when no such answer gives the number.
	unproven string
	types    []string
}

var shopNumberConditions = map[string]shopNumberMember{
	shopSKUCondition: {"sku", skuPattern, "the article number), as deal shop cart", "no cart of the shop that shows it is its article number", "no sealed cart of the shop gives it as the article number of this item", []string{shopTypeCart}},
	ucpItemCondition: {"id", ucpItemPattern, "the shop's id of the item), as deal shop search", "no search or checkout answer of the shop that shows it is its item's id", "no sealed answer of the shop gives it as the id of this item", []string{shopTypePage, shopTypeCheckout}},
}

// shopLine is one item as the shop names it, with its number under member.
type shopLine struct {
	wooLine
	member, number string
}

// shopNumbers are the numbers a deal knows to be its shop's own, whatever
// their digits look like (actionstate#4389, #4342): the shop's sealed cart
// gives them for the one line it holds, and a shop's own interface for the
// items its search found and the one line of a checkout. The zero value knows
// none.
type shopNumbers struct {
	lines []shopLine
	// used are the known numbers the deal's terms name, by member.
	used map[string][]string
}

// shopLines are the lines of the deal's sealed answers that prove a number,
// each fetched by deal shop with success.
func shopLines(events []sealedEvent) []shopLine {
	var out []shopLine
	for _, se := range events {
		e := se.Event.Evidence
		if e == nil || !shopAnswered(e) {
			continue
		}
		switch {
		case e.Wrapped.Type == shopTypeCart:
			if d, err := readWoo(&shopAnswer{body: e.Wrapped.Object}); err == nil {
				if line, ok := d.single(); ok {
					out = append(out, shopLine{line, "sku", line.SKU})
				}
			}
		case ucpSearched(e):
			found, _ := readUCPSearch(ucpSaidIn(e.Wrapped.Object))
			for _, f := range found {
				out = append(out, shopLine{wooLine{Name: f.Item}, "id", f.ItemID})
			}
		case e.Wrapped.Type == shopTypeCheckout:
			if d, err := readUCPCheckout(ucpSaidIn(e.Wrapped.Object)); err == nil && len(d.Lines) == 1 {
				out = append(out, shopLine{wooLine{Name: d.Lines[0].Item.Title}, "id", d.Lines[0].Item.ID})
			}
		}
	}
	return out
}

// ucpSearched is whether e is the answer to a search. A search says nothing of
// the person, and neither does its answer.
func ucpSearched(e *dealEvidence) bool {
	return e.Wrapped.Type == shopTypePage && strings.Contains(e.About, "#"+ucpDoSearch+", HTTP ")
}

// ucpSaidIn is a kept answer of a shop's interface out of its envelope, nil
// when the shop refused in it.
func ucpSaidIn(object []byte) []byte {
	for _, transport := range []string{ucpMCP, ucpREST} {
		if said, err := (ucpWay{Transport: transport}).readUCP(200, "", object); err == nil {
			return said
		}
	}
	return nil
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
	return ok && !likeCard(value) && slices.ContainsFunc(k.lines, func(l shopLine) bool {
		return l.member == c.member && l.names(item) && l.number == value && c.form.MatchString(value)
	})
}

// knownShopNumbers are the numbers of a deal's shop that its terms name.
func knownShopNumbers(events []sealedEvent) shopNumbers {
	k := shopNumbers{lines: shopLines(events), used: map[string][]string{}}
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
	member := place.LastToken()
	return slices.Contains(k.used[member], raw) && (member != "id" || ucpItemPlace.MatchString(string(place)))
}

// ucpItemPlace is where an answer of a shop's interface gives an item's id or
// the address of its page: an id anywhere else is another thing's.
var ucpItemPlace = regexp.MustCompile(`^(/result/structuredContent)?(/products/[0-9]+/variants/[0-9]+/(id|url)|/line_items/[0-9]+/item/id)$`)

// inAddress are the digits of the known item ids, as a Shopify shop repeats
// them in its search: the address of an item's page names its variant.
func (k shopNumbers) inAddress(place jsontext.Pointer) (tails []string) {
	if place.LastToken() == "url" && ucpItemPlace.MatchString(string(place)) {
		for _, id := range k.used["id"] {
			if tail := id[strings.LastIndex(id, "/")+1:]; ucpDigits.MatchString(tail) {
				tails = append(tails, tail)
			}
		}
	}
	return tails
}

var ucpDigits = regexp.MustCompile(`^[0-9]+$`)

// knownShopTerms are the known numbers of a record about to be sealed, each at
// its own place in the record's terms.
func knownShopTerms(payload []byte, events []sealedEvent) knownterm.Set {
	at := map[string]string{}
	k := shopNumbers{lines: shopLines(events)}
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
	c, ok := shopNumberConditions[refusedCondition(se.Detail)]
	if ok && !slices.ContainsFunc(events, func(se sealedEvent) bool {
		e := se.Event.Evidence
		return e != nil && e.Wrapped != nil && slices.Contains(c.types, e.Wrapped.Type) && (e.Wrapped.Type != shopTypePage || ucpSearched(e))
	}) {
		return cli.InputError(refused.Error() + ". The deal holds " + c.proof + " (deal shop seal ties the shop's kept answers to the deal)")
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
