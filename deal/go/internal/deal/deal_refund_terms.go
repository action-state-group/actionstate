package deal

import (
	"bytes"
	"encoding/json"
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/agent-action-capsule/go/canonical"
)

// The shop's own values inside terms.conditions.refund_terms of a payment check
// (actionstate#4323). A shop whose opening refund_policy_url is on its own
// origin (ownOrigin, the rule of actionstate#4369) may state, in that one
// member, its domain, links on it, any email address at it, its name and the
// phone number the deal was opened with. They are cut before the local values
// are read, so every other value kept here is still refused. The person's own
// values are never cut, whoever typed them as the shop's.

const refundTermsCondition = "refund_terms"

var (
	termsLink         = regexp.MustCompile(`(?i)https?://[^\s\p{Z}"<>]+`)
	termsEmail        = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]*[A-Za-z0-9]`)
	termsPhone        = regexp.MustCompile(`\+?\(?\d[\d\s().-]{6,}\d`)
	termsCountryPhone = regexp.MustCompile(`\+\d[\d ()-]{8,20}\d`)
	// Ten digits grouped 3-3-4, the way most US shops write a number.
	termsUSPhone = regexp.MustCompile(`(?:\+?1[ .-]?)?(?:\([2-9][0-9]{2}\)[ .-]?|[2-9][0-9]{2}[ .-])[2-9][0-9]{2}[ .-][0-9]{4}`)
	termsDate    = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}`)
)

// recipientLines are the values of every To, Cc and Delivered-To line of a
// message or a header block, its folded lines joined. A first line that is no
// header, such as a request's, is read past.
func recipientLines(raw []byte) []string {
	var lines []string
	for line := range strings.SplitSeq(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		switch {
		case line == "" && len(lines) > 0:
			return recipientValues(lines)
		case line != "" && (line[0] == ' ' || line[0] == '\t') && len(lines) > 0:
			lines[len(lines)-1] += line
		case line != "":
			lines = append(lines, line)
		}
	}
	return recipientValues(lines)
}

func recipientValues(lines []string) []string {
	var out []string
	for _, line := range lines {
		name, value, ok := strings.Cut(line, ":")
		switch strings.ToLower(name) {
		case "to", "cc", "delivered-to":
			if ok {
				out = append(out, strings.TrimSpace(value))
			}
		}
	}
	return out
}

// personHeld is what the person holds as their own, from every place a deal
// keeps it: what they disclosed, what they said, and the recipients of the
// emails the deal holds.
type personHeld struct {
	// values are disclosed values and recipients, each the person's own.
	values []string
	// words are the person's sentences.
	words []string
}

func heldByThePerson(events []sealedEvent, ev dealEvent) personHeld {
	var h personHeld
	recipients := func(headers []byte) {
		for _, line := range recipientLines(headers) {
			list, err := mail.ParseAddressList(line)
			if err != nil {
				h.values = append(h.values, line)
				continue
			}
			for _, a := range list {
				h.values = append(h.values, a.Address, a.Name)
			}
		}
	}
	add := func(e dealEvent) {
		for name, text := range dealTexts(e) {
			if name == "verbatim" || name == "said" {
				h.words = append(h.words, text)
			}
		}
		if e.Message != nil && e.Message.From == "user" {
			h.words = append(h.words, e.Message.Text)
		}
		if e.Disclosure != nil {
			for _, f := range e.Disclosure.Fields {
				h.values = append(h.values, f.Value)
			}
		}
		if e.Evidence == nil {
			return
		}
		if m := e.Evidence.Email; m != nil {
			recipients(m.Raw)
		}
		if w := e.Evidence.Wrapped; w != nil {
			recipients(w.Headers)
		}
	}
	for _, se := range events {
		add(se.Event)
	}
	add(ev)
	return h
}

// digitsOf are the ASCII digits of s, folded as the share check folds them.
func digitsOf(s string) string {
	return strings.Map(func(r rune) rune {
		if r < '0' || r > '9' {
			return -1
		}
		return r
	}, foldText(s))
}

// wholeAt are the places value stands whole in text, in any letter case: no
// letter, digit, hyphen or address sign joins it to more of a name, a link or
// an address. A dot or a colon joins it only when more of the name follows.
func wholeAt(text, value string) [][]int {
	if value == "" {
		return nil
	}
	joins := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '@' }
	var out [][]int
	for _, loc := range regexp.MustCompile(`(?i)`+regexp.QuoteMeta(value)).FindAllStringIndex(text, -1) {
		before, n := utf8.DecodeLastRuneInString(text[:loc[0]])
		if n > 0 && (joins(before) || before == '.' || before == '/') {
			continue
		}
		rest := text[loc[1]:]
		after, n := utf8.DecodeRuneInString(rest)
		if n > 0 && joins(after) {
			continue
		}
		if after == '.' || after == ':' {
			if next, m := utf8.DecodeRuneInString(rest[n:]); m > 0 && joins(next) {
				continue
			}
		}
		out = append(out, loc)
	}
	return out
}

func cutWhole(text, value string) string {
	at := wholeAt(text, value)
	for i := len(at) - 1; i >= 0; i-- {
		text = text[:at[i][0]] + "-" + text[at[i][1]:]
	}
	return text
}

// standsWhole is whether value stands in text with no letter or digit against
// it, both folded as the record scan folds them. An email address is read as
// one, so an address that only ends as theirs does is another.
func standsWhole(text, value string) bool {
	text, value = itemFold.String(text), itemFold.String(strings.TrimSpace(value))
	if value == "" {
		return false
	}
	if termsEmail.FindString(value) == value {
		return slices.Contains(termsEmail.FindAllString(text, -1), value)
	}
	// A name inside an address is part of that address, not a word of its own.
	text = termsEmail.ReplaceAllString(text, " ")
	part := `[^\p{L}\p{N}]`
	return regexp.MustCompile(`(^|` + part + `)` + regexp.QuoteMeta(value) + `($|` + part + `)`).MatchString(text)
}

// holdsNumberOf is whether run, which may join a number to digits after it,
// holds the last nine digits of a number written in own.
func holdsNumberOf(run, own string) bool {
	all := digitsOf(run)
	// The whole of own, however its digits are set apart, and each number in it.
	return slices.ContainsFunc(append(termsPhone.FindAllString(own, -1), own), func(m string) bool {
		d := digitsOf(m)
		if len(d) > 15 {
			return false
		}
		if len(d) > 9 {
			d = d[len(d)-9:]
		}
		return len(d) >= 7 && strings.Contains(all, d)
	})
}

// isOwn is whether value is one the person also holds as their own. A phone
// number is compared by its last nine digits, so a country code does not hide
// it, and an email address or a name whole.
func (h personHeld) isOwn(value string, phone bool) bool {
	d := digitsOf(value)
	if len(d) > 9 {
		d = d[len(d)-9:]
	}
	for _, o := range slices.Concat(h.values, h.words) {
		if phone && len(d) >= 7 && (strings.Contains(digitsOf(o), d) || holdsNumberOf(value, o)) || !phone && standsWhole(o, value) {
			return true
		}
	}
	return false
}

// gaveOrReceives is whether value is one the person disclosed, or a recipient
// of their emails. A shop's name is compared with these alone: a person names
// the shop in their own sentences without the name becoming theirs.
func (h personHeld) gaveOrReceives(value string) bool {
	return slices.ContainsFunc(h.values, func(v string) bool { return standsWhole(v, value) })
}

// ownValuesIn are what of text is the person's own: email addresses, phone
// numbers, a disclosed value, or a whole sentence of theirs.
func (h personHeld) ownValuesIn(text string) []string {
	var out []string
	for _, m := range termsEmail.FindAllString(text, -1) {
		if h.isOwn(m, false) {
			out = append(out, m)
		}
	}
	for _, m := range termsPhone.FindAllString(text, -1) {
		if !termsDate.MatchString(m) && h.isOwn(m, true) {
			out = append(out, m)
		}
	}
	for _, v := range h.values {
		if v = strings.TrimSpace(v); len(v) >= 3 && standsWhole(text, v) {
			out = append(out, v)
		}
	}
	// A sentence of theirs the record scan keeps is found as the scan finds it.
	for _, w := range h.words {
		// Both forms the scan keeps, each counted by its own length
		// (localValuesBut).
		for _, form := range []string{w, strings.TrimSpace(w)} {
			if len(form) >= 24 && strings.Contains(itemFold.String(text), itemFold.String(form)) {
				out = append(out, form)
			}
		}
	}
	return out
}

// cutShopValues is text without the shop's own values. A link is read as a
// whole: one on the shop's own origin loses that origin, and any other stays as
// it is, so nothing inside it is taken for the shop's.
func cutShopValues(text, domain string, who dealWho, held personHeld) string {
	rest := func(s string) string {
		s = termsEmail.ReplaceAllStringFunc(s, func(m string) string {
			_, host, _ := strings.Cut(m, "@")
			if strings.EqualFold(host, domain) && !held.isOwn(m, false) {
				return "-"
			}
			return m
		})
		s = cutWhole(s, domain)
		if who.Name != "" && !held.gaveOrReceives(who.Name) {
			s = cutWhole(s, who.Name)
		}
		if who.Phone != "" && !held.isOwn(who.Phone, true) {
			s = strings.ReplaceAll(s, who.Phone, "-")
		}
		return s
	}
	var out strings.Builder
	from := 0
	for _, loc := range termsLink.FindAllStringIndex(text, -1) {
		out.WriteString(rest(text[from:loc[0]]))
		link := text[loc[0]:loc[1]]
		// A sentence's punctuation is no part of the link it ends.
		bare := strings.TrimRightFunc(link, func(r rune) bool { return r != '/' && (unicode.IsPunct(r) || unicode.IsSpace(r)) })
		if origin := ownOrigin(bare, domain); origin != "" {
			link = "-" + link[len(origin):]
		}
		out.WriteString(link)
		from = loc[1]
	}
	out.WriteString(rest(text[from:]))
	return out.String()
}

// shopRefundTerms reads a payment check's refund sentences: cut is the record
// as its local values are read, and own are the person's values found in those
// sentences, which are refused.
func shopRefundTerms(payload []byte, events []sealedEvent, ev dealEvent) (cut []byte, changed bool, own []string, err error) {
	var record map[string]any
	dec := json.NewDecoder(bytes.NewReader(payload))
	dec.UseNumber()
	if err := dec.Decode(&record); err != nil {
		return nil, false, nil, err
	}
	body, _ := record["body"].(map[string]any)
	terms, _ := body["terms"].(map[string]any)
	conditions, _ := terms["conditions"].(map[string]any)
	text, _ := conditions[refundTermsCondition].(string)
	if body["action"] != "pay" || text == "" {
		return payload, false, nil, nil
	}
	held := heldByThePerson(events, ev)
	own = held.ownValuesIn(text)
	if len(events) == 0 || events[0].Event.Open == nil {
		return payload, false, own, nil
	}
	open := events[0].Event.Open
	domain := onlyDomain(events)
	if ownOrigin(open.Terms.Conditions[refundPolicyCondition], domain) == "" {
		return payload, false, own, nil
	}
	rest := cutShopValues(text, domain, legWho(events), held)
	if rest == text {
		return payload, false, own, nil
	}
	conditions[refundTermsCondition] = rest
	raw, err := json.Marshal(record)
	if err != nil {
		return nil, false, nil, err
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, false, nil, err
	}
	cut, err = canonical.JCS(doc)
	return cut, true, own, err
}

// cutPhones is text without the phone numbers in the two forms that are
// unmistakable: written with a country code, or ten digits grouped 3-3-4.
// The copy's gate refuses any phone number, so only those are cut: digits
// written another way may be a code or a card number. Each number is checked
// again as it is cut, so the person's own stays.
func cutPhones(text string, held personHeld) string {
	cut := func(text string, form *regexp.Regexp) string {
		var out strings.Builder
		from := 0
		for _, loc := range form.FindAllStringIndex(text, -1) {
			m := text[loc[0]:loc[1]]
			if n := len(digitsOf(m)); n < 10 || n > 15 || partOfLongerNumber(text, loc) || gateCardNumber([]byte(m)) || held.isOwn(m, true) {
				continue
			}
			out.WriteString(text[from:loc[0]])
			out.WriteString("-")
			from = loc[1]
		}
		out.WriteString(text[from:])
		return out.String()
	}
	// A card number anywhere in the sentences, however it is spaced, and
	// nothing is cut.
	if gateCardNumber([]byte(foldText(text))) {
		return text
	}
	return cut(cut(text, termsCountryPhone), termsUSPhone)
}

// partOfLongerNumber is whether more digits join the number at loc, directly
// or across one separator.
func partOfLongerNumber(text string, loc []int) bool {
	digit := func(i int) bool { return i >= 0 && i < len(text) && text[i] >= '0' && text[i] <= '9' }
	sep := func(i int) bool { return i >= 0 && i < len(text) && strings.IndexByte(" .-", text[i]) >= 0 }
	// A + or a bracket starts a number; only bare digits may continue one.
	before := digit(loc[0]) && (digit(loc[0]-1) || sep(loc[0]-1) && digit(loc[0]-2))
	return before || digit(loc[1]) || sep(loc[1]) && digit(loc[1]+1)
}

// v1WithoutShopTerms is the counterparty's copy as the share gate reads it:
// the shop's own values are cut from the agreed offer's refund sentences, as
// in a payment check. Where those sentences hold one of the person's own,
// nothing is cut. The file written is the copy as it is.
func v1WithoutShopTerms(data []byte, book xdealv1.ReportBook, events []sealedEvent) []byte {
	prop, ok := v1AgreedOffer(book)
	domain := onlyDomain(events)
	if !ok || ownOrigin(prop.Terms.Conditions[refundPolicyCondition], domain) == "" {
		return data
	}
	text := prop.Terms.Conditions[refundTermsCondition]
	held := heldByThePerson(events, dealEvent{})
	if text == "" || len(held.ownValuesIn(text)) > 0 {
		return data
	}
	return v1EditOfferTerms(data, func(terms map[string]any) bool { //nolint:antislop // v1EditOfferTerms edits the signed offer as a document
		conditions, _ := terms["conditions"].(map[string]any)
		if v, _ := conditions[refundTermsCondition].(string); v != text {
			return false
		}
		conditions[refundTermsCondition] = cutPhones(cutShopValues(text, domain, legWho(events), held), held)
		return true
	})
}

// checkOwnValues refuses a record whose refund sentences hold the person's own
// values.
func checkOwnValues(payload []byte, events []sealedEvent, own []string) error {
	if len(own) == 0 {
		return nil
	}
	return dealprofile.CheckKnown(json.RawMessage(payload), own, knownShopTerms(payload, events))
}
