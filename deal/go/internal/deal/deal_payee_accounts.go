package deal

import (
	"context"
	"encoding/json"
	"errors"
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
	accountCue = regexp.MustCompile(`(?i)\b(?:account|acct|a/c|iban)\b(?:\s*(?:number|num|no|is|to|iban)\b\.?)*\s*[:#=\-]?\s*`)
	// An IBAN, spaced or not, or digits with the gaps a number is written with.
	accountWritten = regexp.MustCompile(`^(?:[A-Z]{2}\d{2}(?: ?[A-Z0-9]{4}){2,7}(?: ?[A-Z0-9]{1,3})?\b|\d(?:[ \-./]?\d){3,33})`)
	accountAnother = regexp.MustCompile(`(?i)^\s*(?:,|/|&|\bor\b|\band\b)\s*`)
)

// paperAccount is one account a paper writes after a cue.
type paperAccount struct {
	Errand, At, Number string
}

// accountsNamed are the accounts text names, normalized.
func accountsNamed(text string) []string {
	var out []string
	for _, cue := range accountCue.FindAllStringIndex(text, -1) {
		rest := text[cue[1]:]
		for {
			found := accountWritten.FindString(rest)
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

// otherAccount is the first account text names that is not paid, the
// normalized number about to be paid. An IBAN that ends with paid writes the
// same account in full.
func otherAccount(text, paid string) string {
	for _, n := range accountsNamed(text) {
		iban := n[0] >= 'A' && len(paid) >= 8 && strings.HasSuffix(n, paid)
		if n != paid && !iban {
			return n
		}
	}
	return ""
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

// payeeAccounts are the accounts other than paid that the store's errand and
// unattached papers write and that may be the payee's: a mail from another
// domain than all of the payee's is left out, and words with no sender count.
func (s *dealSession) payeeAccounts(ctx context.Context, domains []string, paid string) (_ []paperAccount, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT deal_id, local FROM deal_v1_events WHERE deal_id LIKE ? ORDER BY deal_id, n`, dealapi.ErrandPrefix+"%")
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
			// What the mail says, not whom it was sent to.
			msg, body := emailText(ev.Evidence.Email.Raw)
			texts = []string{body}
			if msg != nil {
				texts = append(texts, msg.Header.Get("Subject"))
			}
		}
		for _, text := range texts {
			if n := otherAccount(text, paid); n != "" {
				out = append(out, paperAccount{Errand: id, At: ev.At, Number: n})
				break
			}
		}
	}
	return out, rows.Err()
}
