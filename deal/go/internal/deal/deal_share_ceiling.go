package deal

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// The user's bounds are private from the counterparty, whichever side the
// user is on: a seller who learns the buyer's maximum (intent.max_total_minor)
// learns what to ask for, and a buyer who learns the seller's floor
// (intent.min_total_minor) learns what to offer. The floor is never sealed at
// all (only its commitment). The adjudicator's copy may carry the maximum (it
// is how "over your limit" is judged). The party role changes only the words.
//
// The bound fields are the private bounds only: intent.max_total_minor,
// intent.min_total_minor, and their openings (bounds_openings and
// commercial_bounds_opening; the maximum has no opening of its own). The
// final close's terms amount and currency openings are not bound fields:
// they travel in `disclose --share counterparty` (§2.10 Decision 3).
//
// Two rules keep them, by what can label a number as a bound (Ethan's
// decision on capsule-cli#278):
//   - Structured amount fields are governed by field rules only. The bound
//     fields are never in a counterparty copy (a record that carries one is
//     withheld), and the floor and its openings are in no shared copy.
//     Every other amount field (the close's amount and its opening, price
//     and deposit terms, snapshot and act amounts, the merchant's charged
//     total) is shared as its field's rules say, even when its value equals
//     a bound: a bare number never says that it is one. The gate still reads
//     a whole copy, so this holds because such a field is either written
//     in minor units, which the money reader does not take as a bound
//     ("200000"), or is an amount the copy shows anyway (dealShownAmounts).
//   - Free text keeps value matching, since it can label a number ("my max
//     is 250"): notes, rendered page and report text, and merchant section
//     prose. The gate refuses a copy whose text states either bound as
//     money, unless it equals an amount the copy may show anyway (the price
//     asked, an amount paid). The merchant section's "your limit" basis is
//     withheld by field: it never states an approved amount that is only
//     the limit.

// dealPrivateBoundKeys are the bound fields no counterparty copy carries.
var dealPrivateBoundKeys = map[string]bool{"max_total_minor": true, "min_total_minor": true}

// dealBasisYourLimit is the merchant section's basis when what was approved
// is only the user's spending limit.
const dealBasisYourLimit = "your limit"

// dealCeiling is a bound as the copy could write it: as money with its
// currency, and as a bare decimal amount. floor marks the user's floor
// (min_total_minor), which no shared copy may carry; the limit
// (max_total_minor) is kept from the counterparty only.
type dealCeiling struct {
	minor    int64
	currency string
	floor    bool
}

// dealFloorKeys name the floor and its openings: no shared copy, for any
// audience, carries them.
var dealFloorKeys = []string{"min_total_minor", "bounds_openings", "commercial_bounds_opening"}

// dealCurrency is the currency the deal opened in, "" when it names none.
func dealCurrency(events []sealedEvent) string {
	if len(events) > 0 && events[0].Event.Open != nil {
		return events[0].Event.Open.Terms.Currency
	}
	return ""
}

// dealAmount is an amount with the currency it is read in, upper-cased: the
// same integer in two currencies is two amounts (KRW 1500 is not KWD 1.500).
type dealAmount struct {
	currency string
	minor    int64
}

func amountIn(currency string, minor int64) dealAmount {
	return dealAmount{strings.ToUpper(currency), minor}
}

// dealCeilings are the bounds the user wrote, each in the currency its own
// step was written in: the step's asked currency, else the currency the
// user's limits were in at that point (a held change of currency changes
// nothing until confirmed, so a note after it is still read in the old one).
func dealCeilings(events []sealedEvent) []dealCeiling {
	var out []dealCeiling
	opening := dealCurrency(events)
	for i, se := range events {
		e := se.Event
		var intents []dealIntent
		if e.Open != nil {
			intents = append(intents, e.Open.Intent)
		}
		if e.Intent != nil {
			intents = append(intents, *e.Intent)
		}
		if len(intents) == 0 {
			continue
		}
		inForce := opening
		if i > 0 {
			if st, err := foldDeal(events[:i]); err == nil {
				inForce = st.boundCurrency()
			}
		}
		for _, in := range intents {
			currency := cli.FirstNonEmpty(in.Asked.Currency, inForce)
			if in.MaxTotalMinor != nil {
				out = append(out, dealCeiling{*in.MaxTotalMinor, currency, false})
			}
			if in.MinTotalMinor != nil {
				out = append(out, dealCeiling{*in.MinTotalMinor, currency, true})
			}
		}
	}
	return out
}

// dealShownAmounts are the amounts a counterparty copy may carry: what the
// seller asked and what was paid, which the seller knows already, among them
// the total the merchant's own email says it charged. Each is in its own
// currency, so an amount shown in one currency never exempts a bound of the
// same integer in another; an amount that names no currency, or a deal with
// none, is read in the deal's.
func dealShownAmounts(events []sealedEvent) map[dealAmount]bool {
	shown := map[dealAmount]bool{}
	currency := dealCurrency(events)
	add := func(c string, v int64) { shown[amountIn(cli.FirstNonEmpty(c, currency), v)] = true }
	terms := func(t *dealTerms) {
		if t == nil {
			return
		}
		for _, v := range []*int64{t.PriceMinor, t.DepositMinor} {
			if v != nil {
				add(t.Currency, *v)
			}
		}
	}
	for _, se := range events {
		e := se.Event
		if e.Open != nil {
			terms(&e.Open.Terms)
		}
		if e.Change != nil {
			terms(e.Change.Terms)
		}
		if e.Snapshot != nil {
			terms(e.Snapshot.Terms)
			snapCurrency := ""
			if e.Snapshot.Terms != nil {
				snapCurrency = e.Snapshot.Terms.Currency
			}
			if e.Snapshot.AmountMinor != nil {
				add(snapCurrency, *e.Snapshot.AmountMinor)
			}
		}
		if e.Act != nil && e.Act.AmountMinor != nil {
			add(e.Act.Currency, *e.Act.AmountMinor)
		}
		if e.Evidence != nil && e.Evidence.Email != nil {
			if total, cur := e.Evidence.Email.total(currency); total != nil {
				add(cur, *total)
			}
		}
	}
	return shown
}

// hexRun is a run of 16 or more hex digits.
var hexRun = regexp.MustCompile(`(?i)[0-9a-f]{16,}`)

// removeHexTokens blanks every whole token that is a run of 16 or more hex
// digits (a capsule id, a digest, a key, a signature): one with no letter or
// digit right before or after it.
func removeHexTokens(text []byte) []byte {
	out := append([]byte(nil), text...)
	alnum := func(i int) bool {
		if i < 0 || i >= len(text) {
			return false
		}
		b := text[i] | 0x20
		return (b >= 'a' && b <= 'z') || (text[i] >= '0' && text[i] <= '9')
	}
	for _, loc := range hexRun.FindAllIndex(text, -1) {
		if alnum(loc[0]-1) || alnum(loc[1]) {
			continue
		}
		for i := loc[0]; i < loc[1]; i++ {
			out[i] = ' '
		}
	}
	return out
}

// maskCoseIDs returns the hook dealGateText applies to a shared copy's JSON
// regions for the money checks. It turns the leading digits of the string
// value of every object member whose key is exactly "cose" and whose object
// is a "checkpoint" member's value (or the document root), as the producers
// write it (a COSE checkpoint, base64url bytes), into a letter, so the money reader does not
// read an amount at the start of a random id ("8krSil…" as 8 kr, "8gbp-…" as
// 8 GBP: issue #26). The member is found by walking the region with
// json.Decoder.Token, so its key is known by position, not by bytes: prose
// that imitates JSON, or a key such as "\"cose", is never one (issue #62). A
// "cose" key elsewhere (terms.conditions takes any lowercase name) is free
// text and is read as money.
// A value is masked only when its raw bytes are the decoded value between two
// quotes and it is still a whole mixed-case id of 16 or more [0-9A-Za-z_-]
// after the deal's own ids and the whole hex tokens are taken out, as the
// gate takes them out before it reads money.
//
// Declared residual (false positives only, never a missed bound): a cose
// value in a copy that is not valid JSON, written with escapes, or held in a
// data script that does not decode is read as money, as before #60. Any other
// base64url field is not masked; see TestNoOtherFieldHoldsAnID.
func maskCoseIDs(events []sealedEvent) func([]byte) []byte {
	return func(text []byte) []byte {
		out := append([]byte(nil), text...)
		dec := json.NewDecoder(bytes.NewReader(text))
		type frame struct {
			object, expectKey bool
			key               string
			// checkpoint: the object is a "checkpoint" member's value or the
			// document root, the only places a producer writes "cose".
			checkpoint bool
		}
		var stack []frame
		for {
			tok, err := dec.Token()
			if err != nil {
				return out
			}
			end := int(dec.InputOffset())
			switch v := tok.(type) {
			case json.Delim:
				if v == '{' || v == '[' {
					n := len(stack)
					at := n == 0 || stack[n-1].object && stack[n-1].key == "checkpoint"
					stack = append(stack, frame{object: v == '{', expectKey: v == '{', checkpoint: at})
					continue
				}
				stack = stack[:len(stack)-1]
			case string:
				n := len(stack)
				if n > 0 && stack[n-1].object && stack[n-1].expectKey {
					stack[n-1].key, stack[n-1].expectKey = v, false
					continue
				}
				if n > 0 && stack[n-1].object && stack[n-1].key == "cose" && stack[n-1].checkpoint {
					if start := end - len(v) - 1; start >= 1 && string(text[start-1:end]) == `"`+v+`"` && isWholeID(events, v) {
						for i := start; i < end-1 && text[i] >= '0' && text[i] <= '9'; i++ {
							out[i] = 'x'
						}
					}
				}
			}
			// A value ended: the enclosing object expects a key next.
			if n := len(stack); n > 0 && stack[n-1].object {
				stack[n-1].expectKey = true
			}
		}
	}
}

// isWholeID reports whether v is one random id: 16 or more of [0-9A-Za-z_-]
// with an upper-case and a lower-case letter, unchanged when the deal's own
// ids and the whole hex tokens are taken out of it.
func isWholeID(events []sealedEvent, v string) bool {
	if len(v) < 16 {
		return false
	}
	var upper, lower bool
	for _, b := range []byte(v) {
		switch {
		case b >= 'A' && b <= 'Z':
			upper = true
		case b >= 'a' && b <= 'z':
			lower = true
		case b >= '0' && b <= '9', b == '-', b == '_':
		default:
			return false
		}
	}
	w := []byte(v)
	for _, id := range dealOwnIDs(events) {
		w = removeWholeToken(w, []byte(id))
	}
	return upper && lower && bytes.Equal(removeHexTokens(w), []byte(v))
}

// dealCeilingGate refuses a shared copy that carries a bound it may not: the
// floor (by name, by its openings, or as money) in any shared copy, and the
// spending limit in the counterparty's. It reads the same plain form as the
// share gate (foldText). An amount the copy shows anyway (the price asked, an
// amount paid) is not a leak.
func dealCeilingGate(data []byte, events []sealedEvent, audience string, own ...string) error {
	if audience == dealprofile.AudienceKeep {
		return nil
	}
	// An audit copy's reader is no party: the spending limit is kept from
	// it as from the counterparty (evidencebook#1058).
	counterparty := audience == dealprofile.AudienceCounterparty || audience == dealprofile.AudienceAudit
	// data is the raw copy: dealGateText masks the cose ids in its JSON regions.
	data = dealGateText(data, maskCoseIDs(events))
	// The deal's own ids and every digest, key and signature are taken out
	// first, as the page gate takes out the ids it allows: a run of hex is
	// never prose, and one that holds "3cad8" is not 8 Canadian dollars.
	folded := []byte(foldText(string(data)))
	if len(own) == 0 {
		own = dealOwnIDs(events)
	}
	for _, id := range own {
		folded = removeWholeToken(folded, []byte(foldText(id)))
	}
	data = removeHexTokens(folded)
	text := strings.ToLower(string(data))
	refuseLimit := cli.InputError("refusing to write the shared copy: the counterparty's copy would carry your spending limit")
	if dealRole(events) == dealRoleSeller {
		refuseLimit = cli.InputError("refusing to write the shared copy: the counterparty's copy would carry the lowest price you will take, or a limit you set")
	}
	if audience == dealprofile.AudienceAudit {
		refuseLimit = cli.InputError("refusing to write the shared copy: the audit copy would carry a limit you set")
	}
	refuseFloor := cli.InputError("refusing to write the shared copy: it would carry the lowest price you will take")
	for _, k := range dealFloorKeys {
		if strings.Contains(text, k) {
			return refuseFloor
		}
	}
	if counterparty && strings.Contains(text, "max_total_minor") {
		return refuseLimit
	}
	// The bound as money in any of the ways prose writes it ("$1,700.00",
	// "1.700,00 €", "USD 1 700", "lowest I'll take is 1700"), compared by
	// value.
	money := string(data)
	switch statesBound(money, events, counterparty) {
	case "intent.min_total_minor":
		return refuseFloor
	case "intent.max_total_minor":
		return refuseLimit
	}
	shown := dealShownAmounts(events)
	for _, c := range dealCeilings(events) {
		if shown[amountIn(c.currency, c.minor)] || (!c.floor && !counterparty) {
			continue
		}
		if statesForm(money, c) {
			if c.floor {
				return refuseFloor
			}
			return refuseLimit
		}
	}
	return nil
}

// statesForm is whether text writes the bound in a form this command says it
// in: formatMoney's, its bare decimal number, or spokenMoney's, grouped or
// not. A spoken form, and any form of a currency without two decimals, is
// matched as a whole number only, so a bound of 500 KRW is not found inside
// "1,500 KRW" nor one of $5 inside "$5.50".
func statesForm(text string, c dealCeiling) bool {
	text = strings.ToLower(text)
	match := func(before, form, after string) bool {
		return regexp.MustCompile(before + regexp.QuoteMeta(strings.ToLower(form)) + after).MatchString(text)
	}
	const wholeBefore, wholeAfter = `(^|[^0-9.,]|(^|[^0-9])[.,])`, `($|[^0-9.,k]|k[a-z]|[.,]($|[^0-9]))`
	d := currencyDecimals(c.currency)
	before, after := `(^|[^0-9.])`, `([^0-9]|$)`
	if d != 2 {
		before, after = wholeBefore, wholeAfter
	}
	forms := []string{formatMoney(c.minor, c.currency)}
	// The bare number, only where it has decimals: a bare integer would be
	// found in any id.
	if d > 0 && c.minor >= 0 {
		forms = append(forms, bareMinor(c.minor, d))
	}
	for _, form := range forms {
		if match(before, form, after) {
			return true
		}
	}
	spoken := spokenMoney(c.minor, c.currency)
	for _, form := range []string{spoken, strings.ReplaceAll(spoken, ",", "")} {
		if match(wholeBefore, form, wholeAfter) {
			return true
		}
	}
	return false
}

// dealOwnIDs are the deal's own identifiers, which every shared copy carries (the
// x-deal-v0 deal_id and the log id deal/<deal_id>), and the ruling id a receipt
// shows (the first rulingShown hex characters of the ruling's digest,
// rulingLine): random hex, never a private value. An x-deal-v1 copy passes its
// deal id to dealShareGate itself, since a v1 deal with no journey record has
// no event to carry it. The gate takes them out before it checks, or a deal id
// whose hex happens to hold a Luhn-valid digit run reads as a card number and
// the deal can never be shared, and a ruling id that happens to hold a short
// private number ("ab1001cdef12" for the order ORDER-1001) refuses the copy
// (evidencebook#663).
func dealOwnIDs(events []sealedEvent) []string {
	var own []string
	if len(events) > 0 && events[0].Event.DealID != "" {
		own = append(own, events[0].Event.DealID)
	}
	for _, se := range events {
		if r, ok := rulingOfEvent(se.Event); ok {
			own = append(own, r.Digest[:rulingShown])
		}
	}
	return own
}

// dealShareableItem is the item a counterparty's copy names (evidencebook#677,
// Steven's ruling that the counterparty copy keeps item, amount and order
// number): the item the copy's counterparty dealt over (dealShareItemText),
// which they already hold. It is "" on any other copy, when the deal names no
// item, and when the item alone would trip the share gate, read against every
// private value the deal holds with no exception (its own fields included, so
// an item with a long number such as "Lot 48213" stays withheld), or the
// spending-limit gate, or holds an address, an email, a phone number or a
// condition. The gate allows no value for it: the copy carries the item as
// any other text, so nothing else on the page is taken out with it.
func dealShareableItem(events []sealedEvent, audience string) string {
	if audience != dealprofile.AudienceCounterparty {
		return ""
	}
	item := dealShareItemText(events)
	if item == "" {
		return ""
	}
	// An address, an email or a phone number in the item, in any written
	// form: the scrubber's detectors read the folded text.
	folded := foldText(item)
	if shareAddress.MatchString(folded) || scanEmail.MatchString(folded) || len(phoneLocs(folded)) > 0 {
		return ""
	}
	// A condition is withheld whatever its words, and the gate reads
	// conditions only for numbers: an item that repeats one stays withheld.
	low := strings.ToLower(folded)
	for _, c := range dealConditionValues(events) {
		if c = strings.ToLower(foldText(strings.TrimSpace(c))); len(c) >= 4 && strings.Contains(low, c) {
			return ""
		}
	}
	secrets, words, placeWords := gateSecrets(events)
	if gateCheck([]byte(item), secrets, words, placeWords, nil, 0) != nil {
		return ""
	}
	raw, err := json.Marshal(map[string]string{"item": item})
	if err != nil || dealCeilingGate(raw, events, audience) != nil {
		return ""
	}
	return item
}

// dealConditionValues are the values of every condition the deal's terms
// state, wherever they are sealed.
func dealConditionValues(events []sealedEvent) []string {
	var out []string
	add := func(t *dealTerms) {
		if t != nil {
			for _, v := range t.Conditions {
				out = append(out, v)
			}
		}
	}
	for _, se := range events {
		e := se.Event
		if e.Open != nil {
			add(&e.Open.Terms)
			add(&e.Open.Intent.Asked)
		}
		if e.Intent != nil {
			add(&e.Intent.Asked)
		}
		if e.Change != nil {
			add(e.Change.Terms)
		}
		if e.Snapshot != nil {
			add(e.Snapshot.Terms)
		}
		if e.Outcome != nil {
			add(e.Outcome.Delivered)
		}
		if e.Close != nil {
			add(e.Close.Delivered)
		}
	}
	return out
}

// dealShareGate is the last check before a shared copy is written or a share
// is put on record: the share gate, then the spending-limit gate for the
// counterparty.
func dealShareGate(data []byte, events []sealedEvent, audience string, own ...string) error {
	own = append(dealOwnIDs(events), own...)
	allowed := append(dealShareableIDs(events, audience), own...)
	if audience == dealprofile.AudienceAdjudicator || audience == dealprofile.AudienceCounterparty {
		data = withoutReceivedOperators(data)
	}
	if err := dealPageGate(data, events, allowed...); err != nil {
		return err
	}
	if audience == dealprofile.AudienceAudit {
		if err := auditShortGate(data, events, allowed...); err != nil {
			return err
		}
	}
	return dealCeilingGate(data, events, audience, own...)
}
