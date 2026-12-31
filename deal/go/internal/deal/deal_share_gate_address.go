package deal

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// The addresses a merchant email holds are compared only with the fields a
// party types a value into: the carrier, the
// adjudicator's rules URL and key id, a witness URL and a rail. The item, the
// conditions and the rest of a copy are not read against them: "4 TB Portable
// Hard Drive" reads like an address, and an agreed delivery address is part of
// the deal.

// gateStreetForms are the forms of each street word, the long one first.
var gateStreetForms = [][]string{
	{"street", "st"}, {"avenue", "ave", "av"}, {"road", "rd"}, {"lane", "ln"}, {"drive", "dr"},
	{"boulevard", "blvd"}, {"court", "ct"}, {"way", "wy"}, {"place", "pl"}, {"terrace", "ter", "terr"},
	{"circle", "cir"}, {"highway", "hwy"}, {"parkway", "pkwy"}, {"grove", "gr", "grv"}, {"square", "sq"},
	{"trail", "trl"},
}

// gatePOBoxForms are the ways a post office box is written before its number.
var gatePOBoxForms = []string{"po box", "p.o. box", "p.o.box", "p o box", "post office box"}

// gateAddress is a street address or a post office box wherever a text holds
// one: a house number, one to four words of the street's name and a street
// word, or "PO Box 12", all on one line. A word of the name holds a letter, so
// a number that stands before the address ("order 10423 482 Larkspur Lane") is
// not read as part of it.
var gateAddress = func() *regexp.Regexp {
	return regexp.MustCompile(`(?i)\b(?:(?:\d{1,5}/)?\d{1,5}[a-z]?[ \t]+(?:(?:[a-z][a-z0-9.'-]*|\d+(?:st|nd|rd|th))[ \t]+){1,4}?(?:` +
		strings.Join(slices.Concat(gateStreetForms...), "|") +
		`)|(?:p\.?[ \t]?o\.?|post[ \t]+office)[ \t]?box[ \t]+\d{1,8})\b`)
}()

// notStreetName are words of an ordinary sentence that stand in no street's
// name, so "739142 is on the way" is not an address.
var notStreetName = map[string]bool{
	"is": true, "are": true, "was": true, "on": true, "in": true, "to": true, "for": true, "with": true,
	"by": true, "at": true, "and": true, "or": true, "your": true, "our": true, "will": true, "be": true,
	"it": true, "you": true, "we": true, "from": true,
	// A table of an HTML email reads as one line.
	"order": true, "shipping": true, "address": true,
}

// plainApostrophes reads a curly apostrophe as a straight one.
var plainApostrophes = strings.NewReplacer("’", "'", "‘", "'", "ʼ", "'")

// gateAddresses is every address t holds, each on one line.
func gateAddresses(t string) []string {
	t = plainApostrophes.Replace(t)
	var out []string
	for _, loc := range gateAddress.FindAllStringIndex(t, -1) {
		// The end of a longer id ("AB-73914 Mr Church Road") is no house.
		if before := t[:loc[0]]; strings.HasSuffix(before, "-") || strings.HasSuffix(before, "#") || strings.HasSuffix(before, "/") {
			continue
		}
		words := strings.Fields(t[loc[0]:loc[1]])
		last := strings.ToLower(words[len(words)-1])
		sentence := slices.ContainsFunc(words[1:], func(w string) bool {
			w = strings.ToLower(w)
			// "the" and "of" stand in real names ("The Green Road"), but
			// before "way" they are a sentence's.
			return notStreetName[w] || (last == "way" && (w == "the" || w == "of"))
		})
		if !sentence {
			out = append(out, strings.Join(words, " "))
		}
	}
	return out
}

// gateAddressForms is address in each form of its street word or box.
func gateAddressForms(address string) []string {
	words := strings.Fields(address)
	name, last := strings.Join(words[:len(words)-1], " "), strings.ToLower(words[len(words)-1])
	for _, forms := range gateStreetForms {
		if slices.Contains(forms, last) {
			out := make([]string, len(forms))
			for i, f := range forms {
				out[i] = name + " " + f
			}
			return out
		}
	}
	if i := strings.Index(strings.ToLower(address), "box"); i >= 0 {
		out := []string{address}
		for _, f := range gatePOBoxForms {
			out = append(out, f+" "+last)
		}
		return out
	}
	return []string{address}
}

// emailAddresses is every address the deal's merchant emails hold, in every
// form.
func emailAddresses(events []sealedEvent) []string {
	var out []string
	for _, se := range events {
		e := se.Event.Evidence
		if e == nil || e.Email == nil {
			continue
		}
		texts, _ := emailShareTexts(e.Email.Raw)
		for _, t := range append(texts, e.Email.Parsed.Subject) {
			for _, address := range gateAddresses(gateWithoutTimestamps(foldText(t))) {
				out = append(out, gateAddressForms(address)...)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// gateTypedFields are the values data's JSON holds in a typed field: every
// "carrier", "rail", "rules_url" and "key_id", and every "url" of a witness.
// A value that is itself encoded JSON (a record's payload) is read too.
func gateTypedFields(data []byte) (fields, rails []string) {
	var walk func(x any, witness bool, depth int)
	walk = func(x any, witness bool, depth int) {
		switch t := x.(type) { //nolint:antislop // decoded JSON of any shape
		case map[string]any:
			for k, v := range t {
				if s, ok := v.(string); ok {
					switch {
					case k == "rail":
						rails = append(rails, s)
						fields = append(fields, s)
					case k == "carrier", k == "rules_url", k == "key_id", k == "url" && witness:
						fields = append(fields, s)
					}
				}
				// Conditions are the parties' own words, under any name.
				if k != "conditions" {
					walk(v, witness || k == "witnesses", depth)
				}
			}
		case []any:
			for _, v := range t {
				walk(v, witness, depth)
			}
		case string:
			if depth < 2 && gateEncoded.MatchString(t) {
				if inner, ok := gateDecode(t); ok {
					var v any
					if json.Unmarshal([]byte(inner), &v) == nil {
						walk(v, witness, depth+1)
					}
				}
			}
		}
	}
	dealGateText(data, func(value []byte) []byte {
		var v any
		if json.Unmarshal(value, &v) == nil {
			walk(v, false, 0)
		}
		return value
	})
	return fields, rails
}

// gateTypedAddresses refuses a copy whose typed field carries an address a
// merchant email holds, agreed in the offer or not.
func gateTypedAddresses(data []byte, events []sealedEvent) error {
	addresses := emailAddresses(events)
	if len(addresses) == 0 {
		return nil
	}
	refused := cli.InputError("refusing to write the shared copy: the page would carry a private value")
	fields, rails := gateTypedFields(data)
	for _, field := range fields {
		if holdsAddress(field, addresses, 0) {
			return refused
		}
	}
	if railNamesStreet(rails, addresses) {
		return refused
	}
	return nil
}

// railNamesStreet reports that a rail, one word, is a word of a street name
// among the addresses ("larkspur"). A rail the deal knows by name ("card",
// "lightning") is never read this way. Only the rail is: the same word
// elsewhere in a copy (a shop on "Market Street") refuses nothing.
func railNamesStreet(rails, addresses []string) bool {
	unknown := map[string]bool{}
	for _, rail := range rails {
		r := normRail(foldText(rail))
		if _, known := railNames[r]; !known && r != "simulated" && len(r) >= 4 && !isDigits(r) && !gateStreetWords[r] {
			unknown[r] = true
		}
	}
	if len(unknown) == 0 {
		return false
	}
	for _, address := range addresses {
		if slices.ContainsFunc(gateWord.FindAllString(strings.ToLower(address), -1), func(w string) bool { return unknown[w] }) {
			return true
		}
	}
	return false
}

// holdsAddress reports that a typed field holds one of the addresses, its
// words as written or run together, also inside base64 or hex. An address is
// read whole: none of its numbers is a needle on its own, so "20 W 26th
// Street" does not refuse a URL that names 2026.
func holdsAddress(field string, addresses []string, depth int) bool {
	text := plainApostrophes.Replace(foldText(field))
	if depth < 2 {
		for _, run := range gateEncoded.FindAllString(text, -1) {
			if inner, ok := gateDecode(run); ok && holdsAddress(inner, addresses, depth+1) {
				return true
			}
		}
	}
	words := func(v string) []string {
		return strings.FieldsFunc(strings.ToLower(v), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	}
	read := words(text)
	spaced, joined := " "+strings.Join(read, " ")+" ", strings.Join(read, "")
	for _, address := range addresses {
		w := words(address)
		if strings.Contains(spaced, " "+strings.Join(w, " ")+" ") {
			return true
		}
		// Run together ("482LarkspurLane"), not as part of a longer number.
		run := strings.Join(w, "")
		digit := func(i int) bool { return i >= 0 && i < len(joined) && joined[i] >= '0' && joined[i] <= '9' }
		for from := 0; ; {
			i := strings.Index(joined[from:], run)
			if i < 0 {
				break
			}
			i += from
			end := i + len(run)
			if !(digit(i) && digit(i-1)) && !(digit(end-1) && digit(end)) {
				return true
			}
			from = i + 1
		}
	}
	return false
}
