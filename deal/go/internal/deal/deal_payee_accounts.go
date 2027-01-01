package deal

import (
	"context"
	"database/sql"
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
	// From is the domain a mail says it is from; "" when no sender is known.
	From string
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

// mailSender is whom a mail says it is from, the shown name included.
func mailSender(raw []byte) string {
	msg, _ := emailText(raw)
	if msg == nil {
		return ""
	}
	return decodedHeader(msg.Header.Get("From"))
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
// write that may be the payee's. A mail is left out only when it comes from
// another domain than all of the payee's, and neither names the payee nor is
// kept on this purchase's errand: a seller's invoices often come from a second
// domain. Words with no sender count.
func (s *dealSession) payeeAccounts(ctx context.Context, domains, names []string, errand string) (_ []paperAccount, err error) {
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
		texts, from := []string{ev.Message.Text}, ""
		if ev.Evidence != nil && ev.Evidence.Email != nil {
			from = mailDomain(ev.Evidence.Email)
			texts = mailSays(ev.Evidence.Email.Raw)
			said := append(slices.Clone(texts), mailSender(ev.Evidence.Email.Raw))
			if from != "" && len(domains) > 0 && id != errand && !underAny(from, domains) && !namesPayee(said, domains, names) {
				continue
			}
		}
		var numbers []string
		for _, text := range texts {
			for _, n := range accountsNamed(text) {
				// A mail writes one account in each of its parts.
				if !slices.Contains(numbers, n) {
					numbers = append(numbers, n)
					out = append(out, paperAccount{Errand: id, At: ev.At, Number: n, From: from})
				}
			}
		}
	}
	return out, rows.Err()
}

// underAny says domain is one of domains or under one.
func underAny(domain string, domains []string) bool {
	return slices.ContainsFunc(domains, func(d string) bool {
		return strings.EqualFold(d, domain) || strings.HasSuffix(strings.ToLower(domain), "."+strings.ToLower(d))
	})
}

// namesPayee says one of texts writes one of the payee's names or domains.
func namesPayee(texts, domains, names []string) bool {
	wanted := slices.Clone(domains)
	for _, n := range names {
		if n = strings.TrimSpace(n); n != "" {
			wanted = append(wanted, n)
		}
	}
	return slices.ContainsFunc(texts, func(text string) bool {
		text = strings.ToLower(text)
		return slices.ContainsFunc(wanted, func(w string) bool { return strings.Contains(text, strings.ToLower(w)) })
	})
}

// payeeNames are the names the deal and the check give the payee.
func payeeNames(state dealState, snap dealSnapshot) []string {
	names := []string{state.who.Name, state.who.Payee}
	if snap.Who != nil {
		names = append(names, snap.Who.Name, snap.Who.Payee)
	}
	return names
}

// accountPairTables makes the tables of kept answers, in a store only once a
// payment there names an account.
func (s *dealSession) accountPairTables(ctx context.Context) error {
	for _, ddl := range []string{
		`CREATE TABLE IF NOT EXISTS deal_account_paid (deal_id TEXT, form TEXT, pair TEXT NOT NULL, PRIMARY KEY(deal_id, form))`,
		`CREATE TABLE IF NOT EXISTS deal_account_asked (paid TEXT, other TEXT, deal_id TEXT, form TEXT NOT NULL, paid_form TEXT NOT NULL, answered INTEGER NOT NULL DEFAULT 0, PRIMARY KEY(paid, other, deal_id))`,
	} {
		if _, err := s.root().db.ExecContext(ctx, ddl); err != nil {
			return err
		}
	}
	return nil
}

// accountPair is an account under the store's own key, no deal's, under which
// an account paid and one asked about are known again.
func (s *dealSession) accountPair(ctx context.Context, number string) (string, error) {
	key, err := s.root().accountKey(ctx, "account-pairs", nil)
	if err != nil {
		return "", err
	}
	if n, ok := normalizedAccount(number); ok {
		number = n
	}
	return accountForm(key, number), nil
}

// keepAccountPaid keeps which account a check's recorded form stands for, as
// the store knows it: the number itself is not kept.
func (s *dealSession) keepAccountPaid(ctx context.Context, dealID, form, number string) error {
	if number == "" || form == "" {
		return nil
	}
	if err := s.accountPairTables(ctx); err != nil {
		return err
	}
	pair, err := s.accountPair(ctx, number)
	if err != nil {
		return err
	}
	_, err = s.root().db.ExecContext(ctx, `INSERT INTO deal_account_paid (deal_id, form, pair) VALUES (?, ?, ?) ON CONFLICT(deal_id, form) DO NOTHING`, dealID, form, pair)
	return err
}

// paidAccount is the recorded form of the account a check pays, "" for none,
// and the number itself where the deal still holds it. A check that names none
// is paid to the agreed one: the send holds --paid-account to it.
func (s *dealSession) paidAccount(ctx context.Context, dealID string, events []sealedEvent, state dealState, snap dealSnapshot) (form, number string, err error) {
	if snap.Terms != nil && snap.Terms.Conditions[bankAccountCondition] != "" {
		return snap.Terms.Conditions[bankAccountCondition], "", nil
	}
	if !accountNotCompared(state, snap) {
		return "", "", nil
	}
	agreed := &dealTerms{Conditions: map[string]string{bankAccountCondition: state.agreed.Conditions[bankAccountCondition]}}
	number = statedAccount(agreed)
	if err := s.fingerprintAccount(ctx, dealID, events, agreed); err != nil {
		return "", "", err
	}
	if _, ok := normalizedAccount(number); !ok {
		number = ""
	}
	return agreed.Conditions[bankAccountCondition], number, nil
}

// pairAnswered says the person already said yes to a check that asked about
// these two accounts.
func (s *dealSession) pairAnswered(ctx context.Context, paid, inDeal, other string) (bool, error) {
	var n int
	err := s.root().db.QueryRowContext(ctx, `SELECT COUNT(*) FROM deal_account_asked WHERE paid IN (?, ?) AND other=? AND answered=1`, paid, inDeal, other).Scan(&n)
	return n > 0, err
}

// keepAccountAnswer keeps the answer to a check that asked about accounts on
// a paper: a yes in the person's own words, until an answer takes it back.
func (s *dealSession) keepAccountAnswer(ctx context.Context, dealID string, events []sealedEvent, a dealApproval) error {
	state, err := foldDeal(events)
	if err != nil {
		return err
	}
	answered := 0
	if a.Proceed && a.Reason == "" && a.Approver == "user" {
		answered = 1
	}
	for _, se := range events {
		if se.Event.Check == nil || se.CapsuleID != a.Check {
			continue
		}
		snap := slices.IndexFunc(events, func(o sealedEvent) bool { return o.CapsuleID == se.Event.Check.Snapshot && o.Event.Snapshot != nil })
		if snap < 0 {
			continue
		}
		paid, _, err := s.paidAccount(ctx, dealID, events, state, *events[snap].Event.Snapshot)
		if err != nil {
			return err
		}
		for _, d := range se.Event.Check.Differences {
			if d.Rule != ruleOtherAccountOnPaper {
				continue
			}
			if err := s.accountPairTables(ctx); err != nil {
				return err
			}
			for _, form := range d.Seen {
				if _, err := s.root().db.ExecContext(ctx, `UPDATE deal_account_asked SET answered=? WHERE deal_id=? AND form=? AND paid_form=?`, answered, dealID, form, paid); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// ruleOtherAccountOnPaper is the difference that asks about a payment to an
// account when a paper kept outside the deal names another one.
const ruleOtherAccountOnPaper = "other_account_on_paper"

// otherPaperAccounts says of a pay whose check names an account which other
// accounts the payee's papers write, and returns each as the check records an
// account. A number that only ends like the paid one is another account.
func (s *dealSession) otherPaperAccounts(ctx context.Context, dealID string, events []sealedEvent, state dealState, snap dealSnapshot) (string, []string, error) {

	paid, number, err := s.paidAccount(ctx, dealID, events, state, snap)
	if err != nil {
		return "", nil, err
	}
	if err := s.keepAccountPaid(ctx, dealID, paid, number); err != nil {
		return "", nil, err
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
	errand, _, err := s.errandDeal(ctx, dealID)
	if err != nil {
		return "", nil, err
	}
	papers, err := s.payeeAccounts(ctx, domains, payeeNames(state, snap), errand)
	if err != nil {
		return "", nil, err
	}
	if err := s.accountPairTables(ctx); err != nil {
		return "", nil, err
	}
	var paidPair string
	err = s.root().db.QueryRowContext(ctx, `SELECT pair FROM deal_account_paid WHERE deal_id=? AND form=?`, dealID, paid).Scan(&paidPair)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", nil, err
	}
	// An agreed account whose number the deal no longer holds is known again
	// in this deal alone.
	if paidPair == "" {
		paidPair = dealID + " " + paid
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
		other, err := s.accountPair(ctx, p.Number)
		if err != nil {
			return "", nil, err
		}
		answered, err := s.pairAnswered(ctx, paidPair, dealID+" "+paid, other)
		if err != nil {
			return "", nil, err
		}
		if answered {
			continue
		}
		if _, err := s.root().db.ExecContext(ctx, `INSERT INTO deal_account_asked (paid, other, deal_id, form, paid_form) VALUES (?, ?, ?, ?, ?) ON CONFLICT(paid, other, deal_id) DO NOTHING`, paidPair, other, dealID, form, paid); err != nil {
			return "", nil, err
		}
		forms = append(forms, form)
		day, _, _ := strings.Cut(p.At, "T")
		from := "kept words, sender not known"
		if p.From != "" {
			from = "an email from " + p.From
		}
		named = append(named, "the account ending "+lastFour(p.Number)+" ("+from+", "+day+")")
	}
	if len(named) == 0 {
		return "", nil, nil
	}
	_, ending, _ := compareAccounts(paid, paid)
	return "This payment goes to the account ending " + ending + ", and a paper kept here from outside this deal names " + strings.Join(named, ", ") + ".", forms, nil
}
