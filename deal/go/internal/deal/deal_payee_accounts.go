package deal

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// A payment is compared with what every paper the store holds of its payee
// writes, not only with the deal it is checked under (actionstate#4567): an
// invoice filed under another errand, or under none, can name the account.

// accountCue is where a paper starts naming an account. A number with no cue
// is an order, a phone or a tracking number far more often than an account.
var accountCue = regexp.MustCompile(`(?i)\b(account|acct|a/c|iban)\b`)

// accountCueReach is how far after its cue an account is read.
const accountCueReach = 60

// writtenIBAN is an IBAN, spaced or not: its bank letters are a group with no
// digit, which accountNumbersIn reads as the number's end.
var writtenIBAN = regexp.MustCompile(`\b[A-Z]{2}\d{2}(?: ?[A-Z0-9]{4}){2,7}(?: ?\d{1,3})?\b`)

// paperAccount is one account a paper writes after a cue.
type paperAccount struct {
	Errand, At, Number string
}

// otherAccount is the account text writes after a cue when none of what
// follows that cue is paid, the normalized number about to be paid.
func otherAccount(text, paid string) string {
	for _, loc := range accountCue.FindAllStringIndex(text, -1) {
		window := text[loc[1]:min(len(text), loc[1]+accountCueReach)]
		// The next cue names its own account.
		if next := accountCue.FindStringIndex(window); next != nil {
			window = window[:next[0]]
		}
		spans := accountNumbersIn(window)
		if iban := writtenIBAN.FindString(window); iban != "" {
			// The whole of it is the account, not the digits inside.
			spans = []string{strings.ReplaceAll(iban, " ", "")}
		}
		if len(spans) == 0 || slices.Contains(spans, paid) || (paid != "" && lastFourStated(window, paid)) {
			continue
		}
		return slices.MaxFunc(spans, func(a, b string) int { return len(a) - len(b) })
	}
	return ""
}

// lastFourStated reports a window that writes paid with other characters
// around its digits, as an IBAN next to its domestic number does.
func lastFourStated(window, paid string) bool {
	return slices.ContainsFunc(accountNumbersIn(window), func(n string) bool {
		return strings.Contains(n, paid) || strings.Contains(paid, n)
	})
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
			from := ev.Evidence.Email.DKIM.FromDomain
			if from != "" && len(domains) > 0 && !slices.ContainsFunc(domains, func(d string) bool {
				return strings.EqualFold(d, from) || strings.HasSuffix(strings.ToLower(from), "."+strings.ToLower(d))
			}) {
				continue
			}
			texts = merchantEmailTexts(ev.Evidence.Email)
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
