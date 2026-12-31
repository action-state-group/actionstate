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
	accountCue = regexp.MustCompile(`(?i)\b(?:account|acct|a/c|iban)\b(?:\s*(?:number|num|no|is|to|iban)\b\.?)*\s*[:#=]?\s*`)
	// Digits with the gaps a number is written with.
	accountDigits = regexp.MustCompile(`^\d(?:[ \-./]?\d){3,33}`)
	// What may be an IBAN, with whatever follows it: its checksum says where it ends.
	ibanWritten    = regexp.MustCompile(`(?i)^[A-Z]{2}\d{2}(?: ?[A-Z0-9]){11,30}`)
	accountAnother = regexp.MustCompile(`(?i)^\s*(?:,|/|&|\bor\b|\band\b)\s*`)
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
		if whole && ibanChecks(strings.ToUpper(strings.ReplaceAll(found, " ", ""))) {
			return found
		}
	}
	return accountDigits.FindString(text)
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

// otherAccount is the first account text names that is not paid, the
// normalized number about to be paid. A number that only ends like it is
// another account.
func otherAccount(text, paid string) string {
	for _, n := range accountsNamed(text) {
		if n != paid {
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

// mailSays is every part of a mail's text and its subject: what it says, not
// whom it was sent to.
func mailSays(raw []byte) []string {
	texts, _ := emailShareTexts(raw)
	if msg, _ := emailText(raw); msg != nil {
		subject := msg.Header.Get("Subject")
		if decoded, err := new(mime.WordDecoder).DecodeHeader(subject); err == nil {
			subject = decoded
		}
		texts = append(texts, subject)
	}
	return texts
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
			texts = mailSays(ev.Evidence.Email.Raw)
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
