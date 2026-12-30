package deal

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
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
	termsLink  = regexp.MustCompile(`https?://[^\s"<>]+`)
	termsEmail = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]*[A-Za-z0-9]`)
	termsPhone = regexp.MustCompile(`\+?\(?\d[\d\s().-]{6,}\d`)
	termsDate  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}`)
)

// ownWords are the person's own values and words, from every place a deal holds
// them: what they said, what they told anyone, and who an email was sent to.
func ownWords(events []sealedEvent, ev dealEvent) []string {
	var out []string
	add := func(e dealEvent) {
		for name, text := range dealTexts(e) {
			switch name {
			case "verbatim", "said":
				out = append(out, text)
			case "carrier_headers":
				for line := range strings.SplitSeq(text, "\n") {
					if h := strings.ToLower(line); strings.HasPrefix(h, "to:") || strings.HasPrefix(h, "delivered-to:") {
						out = append(out, line)
					}
				}
			}
		}
		if e.Message != nil && e.Message.From == "user" {
			out = append(out, e.Message.Text)
		}
		if e.Disclosure != nil {
			for _, f := range e.Disclosure.Fields {
				out = append(out, f.Value)
			}
		}
	}
	for _, se := range events {
		add(se.Event)
	}
	add(ev)
	return out
}

func digitsOf(s string) string {
	return strings.Map(func(r rune) rune {
		if r < '0' || r > '9' {
			return -1
		}
		return r
	}, s)
}

// isOwn is whether value is one the person also holds as their own. A phone
// number is compared by its last nine digits, so a country code does not hide it.
func isOwn(value string, own []string, phone bool) bool {
	v := strings.ToLower(strings.TrimSpace(value))
	d := digitsOf(value)
	if phone && len(d) > 9 {
		d = d[len(d)-9:]
	}
	for _, o := range own {
		if phone && len(d) >= 7 && strings.Contains(digitsOf(o), d) || !phone && v != "" && strings.Contains(strings.ToLower(o), v) {
			return true
		}
	}
	return false
}

// ownValuesInTerms are the email addresses and phone numbers of text that are
// the person's own, however short the words that hold them.
func ownValuesInTerms(text string, own []string) []string {
	var out []string
	for _, m := range termsEmail.FindAllString(text, -1) {
		if isOwn(m, own, false) {
			out = append(out, m)
		}
	}
	for _, m := range termsPhone.FindAllString(text, -1) {
		if !termsDate.MatchString(m) && isOwn(m, own, true) {
			out = append(out, m)
		}
	}
	return out
}

// cutWhole replaces value in text where it stands whole: no letter, digit or
// hyphen touches it, and no dot joins it to more of a name.
func cutWhole(text, value string) string {
	if value == "" {
		return text
	}
	re := regexp.MustCompile(`(?i)(^|[^\p{L}\p{N}@.-])` + regexp.QuoteMeta(value) + `($|[^\p{L}\p{N}.-]|\.(?:$|[^\p{L}\p{N}]))`)
	return re.ReplaceAllString(text, "${1}-${2}")
}

// cutShopValues is text without the shop's own values.
func cutShopValues(text, domain string, who dealWho, own []string) string {
	text = termsEmail.ReplaceAllStringFunc(text, func(m string) string {
		_, host, _ := strings.Cut(m, "@")
		if strings.EqualFold(host, domain) && !isOwn(m, own, false) {
			return "-"
		}
		return m
	})
	text = termsLink.ReplaceAllStringFunc(text, func(m string) string {
		if origin := ownOrigin(m, domain); origin != "" {
			return "-" + m[len(origin):]
		}
		return m
	})
	text = cutWhole(text, domain)
	if who.Name != "" && !isOwn(who.Name, own, false) {
		text = cutWhole(text, who.Name)
	}
	if who.Phone != "" && !isOwn(who.Phone, own, true) {
		text = strings.ReplaceAll(text, who.Phone, "-")
	}
	return text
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
	words := ownWords(events, ev)
	own = ownValuesInTerms(text, words)
	if len(events) == 0 || events[0].Event.Open == nil {
		return payload, false, own, nil
	}
	open := events[0].Event.Open
	domain := onlyDomain(events)
	if ownOrigin(open.Terms.Conditions[refundPolicyCondition], domain) == "" {
		return payload, false, own, nil
	}
	rest := cutShopValues(text, domain, open.Who, words)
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

// checkOwnValues refuses a record whose refund sentences hold the person's own
// values.
func checkOwnValues(payload []byte, events []sealedEvent, own []string) error {
	if len(own) == 0 {
		return nil
	}
	return dealprofile.CheckKnown(json.RawMessage(payload), own, knownShopTerms(payload, events))
}
