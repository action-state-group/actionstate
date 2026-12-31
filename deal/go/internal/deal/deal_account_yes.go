package deal

import (
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// An order that fits the person's limit goes through without a question about
// the seller's terms (actionstate#4532), so the account it names may reach the
// payment with no yes. This file keeps that account for the payment, and knows
// which account a yes covered.

const agreedAccountField = "conditions." + bankAccountCondition

// noteAccount reads one check for the account it was about: accountsAsked
// holds, by check, the account the check asked the person about, and an order
// that passed leaves its account for the payment to be compared with.
func (s *dealState) noteAccount(se sealedEvent, snap *dealSnapshot) {
	ck := se.Event.Check
	if ck == nil || snap == nil {
		return
	}
	_, terms, _ := s.proposal(snap)
	account := terms.Conditions[bankAccountCondition]
	if snap.Terms != nil {
		if named, stated := snap.Terms.Conditions[bankAccountCondition]; stated && strings.TrimSpace(named) == "" {
			account = "" // it names none, whatever the deal's working terms hold
		}
	}
	if strings.TrimSpace(account) == "" {
		// The yes is then for the agreed one, in the form it was compared in.
		if account = s.agreed.Conditions[bankAccountCondition]; snap.ComparedAccounts != nil && snap.ComparedAccounts.Agreed != "" {
			account = snap.ComparedAccounts.Agreed
		}
	}
	if account == "" {
		return
	}
	if slices.ContainsFunc(ck.Differences, func(d dealDifference) bool { return d.Field == agreedAccountField }) {
		if s.accountsAsked == nil {
			s.accountsAsked = map[string]string{}
		}
		s.accountsAsked[se.CapsuleID] = account
	}
	if ck.Verdict == "pass" && snap.Action == "commit" {
		s.orderAccount = account
	}
}

// holdOrderAccount makes the account of an order that passed the agreed one,
// where the deal agreed none: a payment that names another, or none, is then
// compared with it.
func (s *dealState) holdOrderAccount() {
	if s.orderAccount == "" || strings.TrimSpace(s.agreed.Conditions[bankAccountCondition]) != "" {
		return
	}
	s.agreed.Conditions = maps.Clone(s.agreed.Conditions)
	if s.agreed.Conditions == nil {
		s.agreed.Conditions = map[string]string{}
	}
	s.agreed.Conditions[bankAccountCondition] = s.orderAccount
}

// accountConfirmed is whether a yes of the person's covered this account. A
// yes to an ending covers that ending, never a full number given later.
func (s dealState) accountConfirmed(account string) bool {
	return s.accountYes != "" && strings.EqualFold(s.accountYes, account)
}

// holdAccountAsIn holds the order's account only where the check of snap did:
// one sealed before these rules was compared with no such account, and its
// payment still goes out.
func (s *dealState) holdAccountAsIn(snap dealSnapshot) {
	if snap.ComparedAccounts != nil && snap.ComparedAccounts.Agreed != "" {
		s.holdOrderAccount()
	}
}

// asChecked reads the state as the check now run again read it: a check sealed
// before these rules asked about no agreed account.
func (s *dealState) asChecked(orig *dealCheckResult, snap dealSnapshot) {
	s.holdAccountAsIn(snap)
	if !pickPausedOn(*orig, agreedAccountField) {
		s.accountYes = s.agreed.Conditions[bankAccountCondition]
	}
}

// laterTerm is a whole payment term that gives time after the invoice or the
// delivery, and says nothing else: "net 30", "30 days from invoice date", "due
// within 2 weeks of delivery". Zero days is no time.
var laterTerm = regexp.MustCompile(`(?i)^(payment )?(is )?(due |payable )?(within |in )?(net[ -]?)?0*[1-9][0-9]*([ -]?(calendar |working |business )?(day|week|month)s?)?( net)?` +
	`( (from|after|of) (the )?((date of (the )?)?invoice( date)?|(receipt|date) of (the )?invoice|delivery))?\.?$`)

// paidLater is whether an order is paid only after it: by invoice, on a term
// that gives time, with no deposit. Any other term keeps the order's question,
// since no later one would come (actionstate#4532).
func paidLater(terms dealTerms, rail string) bool {
	term := strings.TrimSpace(terms.Conditions["payment_term"])
	return normRail(rail) == "invoice" && (terms.DepositMinor == nil || *terms.DepositMinor == 0) &&
		laterTerm.MatchString(term) && strings.ContainsFunc(term, unicode.IsLetter)
}
