package deal

import (
	"context"
	"encoding/json"
	"errors"
	"mime"
	"net/mail"
	"regexp"
	"slices"
	"strings"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// A payment is compared with what every paper the store holds of its payee
// writes, not only with the deal it is checked under (actionstate#4567): an
// invoice filed under another errand, or under none, can name the account.

// A paper names an account where a number follows the word for one, with
// nothing but the words of a label between: any other number is an order, a
// phone or a tracking number far more often than an account.
var (
	accountCue = regexp.MustCompile(`(?i)\b(?:account|acct|a/c|iban)\b(?:\s*(?:number|num|no|is|to|iban)\b\.?)*\s*(?:[:#=]|-\s)?\s*`)
	// Digits with the gaps a number is written with.
	accountDigits = regexp.MustCompile(`^\d(?:[ \-./]?\d){5,33}`)
	// What may be an IBAN, with whatever follows it: its checksum says where it ends.
	ibanWritten = regexp.MustCompile(`(?i)^[A-Z]{2}\d{2}(?: ?[A-Z0-9]){11,30}`)
	// The number a shop gives the customer is no account to pay into.
	accountOfCustomer = regexp.MustCompile(`(?i)\b(?:your|customer|client|member|membership|loyalty|rewards|user)(?:'s)?\s+$`)
	accountAnother    = regexp.MustCompile(`(?i)^\s*(?:,|/|&|\bor\b|\band\b)\s*`)
)

// paperAccount is one account a paper writes after a cue.
type paperAccount struct {
	Errand, At, Number string
}

// writtenAccount is the account text starts with: the longest IBAN whose
// checksum holds, else a number.
func writtenAccount(text string) string {
	for found := ibanWritten.FindString(text); len(found) >= 15; found = found[:len(found)-1] {
		whole := len(found) == len(text) || !isAlnum(text[len(found)])
		n := strings.ToUpper(strings.ReplaceAll(found, " ", ""))
		// A country not listed here has its checksum alone to say where it ends.
		if want, known := ibanLengths[n[:2]]; whole && (!known || len(n) == want) && ibanChecks(n) {
			return found
		}
	}
	return accountDigits.FindString(text)
}

// ibanLengths are the IBAN lengths of the countries of the SEPA area and the
// larger ones beside it (the SWIFT IBAN registry).
var ibanLengths = map[string]int{
	"AD": 24, "AE": 23, "AT": 20, "BE": 16, "BG": 22, "BR": 29, "CH": 21, "CY": 28, "CZ": 24, "DE": 22,
	"DK": 18, "EE": 20, "ES": 24, "FI": 18, "FR": 27, "GB": 22, "GI": 23, "GR": 27, "HR": 21, "HU": 28,
	"IE": 22, "IL": 23, "IS": 26, "IT": 27, "LI": 21, "LT": 20, "LU": 20, "LV": 21, "MC": 27, "MT": 31,
	"NL": 18, "NO": 15, "PL": 28, "PT": 25, "RO": 24, "SA": 24, "SE": 24, "SI": 19, "SK": 24, "SM": 27, "TR": 26,
}

func isAlnum(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'A' && b <= 'Z' || b >= 'a' && b <= 'z'
}

// ibanChecks is the IBAN checksum (ISO 13616): the number, its first four
// characters moved to the end and letters read as 10 to 35, leaves 1 mod 97.
func ibanChecks(n string) bool {
	rest := 0
	for _, c := range n[4:] + n[:4] {
		if c >= 'A' {
			rest = (rest*100 + int(c-'A') + 10) % 97
		} else {
			rest = (rest*10 + int(c-'0')) % 97
		}
	}
	return rest == 1
}

// accountsNamed are the accounts text names, normalized.
func accountsNamed(text string) []string {
	var out []string
	for _, cue := range accountCue.FindAllStringIndex(text, -1) {
		if accountOfCustomer.MatchString(text[:cue[0]]) {
			continue
		}
		rest := text[cue[1]:]
		for {
			found := writtenAccount(rest)
			if found == "" {
				break
			}
			if n, ok := normalizedAccount(found); ok {
				out = append(out, n)
			}
			rest = rest[len(found):]
			next := accountAnother.FindString(rest)
			if next == "" {
				break
			}
			rest = rest[len(next):]
		}
	}
	return out
}

// mailDomain is the domain a mail says it is from, checked or not.
func mailDomain(m *merchantEmail) string {
	if m.DKIM.FromDomain != "" {
		return m.DKIM.FromDomain
	}
	msg, _ := emailText(m.Raw)
	if msg == nil {
		return ""
	}
	from, err := mail.ParseAddress(msg.Header.Get("From"))
	if err != nil {
		return ""
	}
	_, domain, _ := strings.Cut(from.Address, "@")
	return domain
}

// decodedHeader is a header's value as a person reads it.
func decodedHeader(v string) string {
	if decoded, err := new(mime.WordDecoder).DecodeHeader(v); err == nil {
		return decoded
	}
	return v
}

// mailSays is every part of a mail's text and its subject: what it says, not
// whom it was sent to.
func mailSays(raw []byte) []string {
	texts, forwarded := emailShareTexts(raw)
	// A forwarded message's headers name people, not where to pay.
	for _, h := range forwarded {
		of := headerTexts(h)
		texts = slices.DeleteFunc(texts, func(t string) bool { return slices.Contains(of, t) })
		if subject := h.Get("Subject"); subject != "" {
			texts = append(texts, decodedHeader(subject))
		}
	}
	if msg, _ := emailText(raw); msg != nil {
		texts = append(texts, decodedHeader(msg.Header.Get("Subject")))
	}
	return texts
}

// payeeAccounts are the accounts the store's errand and unattached papers
// write that may be the payee's: a mail from another domain than all of the
// payee's is left out, and words with no sender count.
func (s *dealSession) payeeAccounts(ctx context.Context, domains []string) (_ []paperAccount, err error) {
	// Errands are written in the profile's own store, whichever store the
	// deal is in.
	rows, err := s.root().db.QueryContext(ctx, `SELECT deal_id, local FROM deal_v1_events WHERE deal_id LIKE ? ORDER BY deal_id, n`, dealapi.ErrandPrefix+"%")
	if err != nil {
		if strings.Contains(err.Error(), "no such table") {
			return nil, nil
		}
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	var out []paperAccount
	for rows.Next() {
		var id, local string
		if err := rows.Scan(&id, &local); err != nil {
			return nil, err
		}
		var ev dealEvent
		if err := json.Unmarshal([]byte(local), &ev); err != nil || ev.Message == nil {
			return nil, errors.Join(cli.ErrConflict, err)
		}
		// What the person said is not a paper.
		if ev.Message.From != "counterparty" {
			continue
		}
		texts := []string{ev.Message.Text}
		if ev.Evidence != nil && ev.Evidence.Email != nil {
			from := mailDomain(ev.Evidence.Email)
			if from != "" && len(domains) > 0 && !slices.ContainsFunc(domains, func(d string) bool {
				return strings.EqualFold(d, from) || strings.HasSuffix(strings.ToLower(from), "."+strings.ToLower(d))
			}) {
				continue
			}
			texts = mailSays(ev.Evidence.Email.Raw)
		}
		var numbers []string
		for _, text := range texts {
			for _, n := range accountsNamed(text) {
				// A mail writes one account in each of its parts.
				if !slices.Contains(numbers, n) {
					numbers = append(numbers, n)
					out = append(out, paperAccount{Errand: id, At: ev.At, Number: n})
				}
			}
		}
	}
	return out, rows.Err()
}

// ruleOtherAccountOnPaper is the difference that asks about a payment to an
// account when a paper kept outside the deal names another one.
const ruleOtherAccountOnPaper = "other_account_on_paper"

// otherPaperAccounts says of a pay whose check names an account which other
// accounts the payee's papers write, and returns each as the check records an
// account. A number that only ends like the paid one is another account.
func (s *dealSession) otherPaperAccounts(ctx context.Context, dealID string, events []sealedEvent, state dealState, snap dealSnapshot) (string, []string, error) {

	var paid string
	if snap.Terms != nil {
		paid = snap.Terms.Conditions[bankAccountCondition]
	}
	if paid == "" {
		// A check that names none is paid to the agreed one: the send holds
		// --paid-account to it.
		agreed := &dealTerms{Conditions: map[string]string{bankAccountCondition: state.agreed.Conditions[bankAccountCondition]}}
		if agreed.Conditions[bankAccountCondition] != "" {
			if err := s.fingerprintAccount(ctx, dealID, events, agreed); err != nil {
				return "", nil, err
			}
			paid = agreed.Conditions[bankAccountCondition]
		}
	}
	if paid == "" {
		return "", nil, nil
	}
	var domains []string
	for _, d := range []string{shopDomain(state, snap), state.who.Domain} {
		if d != "" {
			domains = append(domains, d)
		}
	}
	papers, err := s.payeeAccounts(ctx, domains)
	if err != nil {
		return "", nil, err
	}
	var named, forms []string
	for _, p := range papers {
		terms := &dealTerms{Conditions: map[string]string{bankAccountCondition: p.Number}}
		if err := s.fingerprintAccount(ctx, dealID, events, terms); err != nil {
			return "", nil, err
		}
		form := terms.Conditions[bankAccountCondition]
		if form == paid || slices.Contains(forms, form) {
			continue
		}
		forms = append(forms, form)
		day, _, _ := strings.Cut(p.At, "T")
		named = append(named, "the account ending "+lastFour(p.Number)+" (kept "+day+")")
	}
	if len(named) == 0 {
		return "", nil, nil
	}
	_, ending, _ := compareAccounts(paid, paid)
	return "This payment goes to the account ending " + ending + ", and a paper kept here from outside this deal names " + strings.Join(named, ", ") + ".", forms, nil
}
