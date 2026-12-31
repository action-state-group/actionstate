package deal

import (
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// An order that fits the person's limit goes through without a question about
// the seller's terms (actionstate#4532), so the account it names may reach the
// payment with no yes. This file keeps that account for the payment, and knows
// which account a yes covered.

const agreedAccountField = "conditions." + bankAccountCondition

// noteAccount reads one check for the account it was about: accountsAsked
// holds, by check, the account its card named to the person, and an order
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
	if cardNamesAccount(ck, account) {
		if s.accountsAsked == nil {
			s.accountsAsked = map[string]string{}
		}
		s.accountsAsked[se.CapsuleID] = account
	}
	if ck.Verdict == "pass" && snap.Action == "commit" {
		s.orderAccount = account
	}
}

// cardNamesAccount is whether a yes to the check's card covers account: the
// check asked about it, or its card says the ending.
func cardNamesAccount(ck *dealCheckResult, account string) bool {
	_, ending, _ := compareAccounts(account, account)
	return ck.Verdict != "pass" && (slices.ContainsFunc(ck.Differences, func(d dealDifference) bool { return d.Field == agreedAccountField }) ||
		ending != "" && strings.Contains(ck.Card, "ending "+ending))
}

// noteAccountYes reads a yes: it covers the account its card named, unless the
// person left that open. The account is then only what a payment is compared
// with.
func (s *dealState) noteAccountYes(a dealApproval) {
	account, named := s.accountsAsked[a.Check]
	switch {
	case !named || !a.Proceed || a.Reason != "":
	case slices.Contains(a.LeftOpen, bankAccountCondition):
		s.accountYes, s.accountOpen, s.orderAccount = "", true, account
	default:
		s.accountYes, s.accountOpen = account, false
	}
}

// judgeLeftOpen holds an answer that leaves the account open to a yes to an
// order whose card names one. A payment goes to an account, so it is never
// left open there.
func judgeLeftOpen(events []sealedEvent, a *dealApproval) error {
	if len(a.LeftOpen) == 0 {
		return nil
	}
	if a.Choice != "proceed" {
		return cli.InputError("--left-open goes only with --choice proceed: a no agrees to nothing")
	}
	state, err := foldDeal(events)
	if err != nil {
		return err
	}
	verdict, _, _ := checkedCard(events, a.Check)
	i := slices.IndexFunc(events, func(se sealedEvent) bool {
		return verdict.Event.Check != nil && se.CapsuleID == verdict.Event.Check.Snapshot && se.Event.Snapshot != nil
	})
	if i < 0 || events[i].Event.Snapshot.Action != "commit" {
		return cli.InputError("--left-open goes only with a yes to an order. A payment goes to the account its card names: if the person hasn't decided on that account, record --choice hold")
	}
	if _, named := state.accountsAsked[a.Check]; !named {
		return cli.InputError("--left-open bank_account: this check's card names no bank account, so its yes covers none")
	}
	return nil
}

// accountByPerson is whether the agreed account is the person's own word: they
// said yes to it, or named it when they asked.
func (s dealState) accountByPerson() bool {
	agreed := s.agreed.Conditions[bankAccountCondition]
	return s.accountConfirmed(agreed) || strings.EqualFold(agreed, s.intent.Asked.Conditions[bankAccountCondition])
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
		s.accountYes, s.accountOpen = s.agreed.Conditions[bankAccountCondition], false
	}
}

// laterTerm is a whole payment term that gives time after the invoice or the
// delivery, its number with a unit or "net", and says nothing else: "net 30",
// "30 days from invoice date", "due within 2 weeks of delivery". Zero days is
// no time.
var laterTerm = regexp.MustCompile(`(?i)^(payment )?(is )?(due |payable )?(within |in )?(net[ -]?0*[1-9][0-9]*|(net[ -]?)?0*[1-9][0-9]*[ -]?(calendar |working |business )?(day|week|month)s?( net)?)` +
	`( (from|after|of) (the )?((date of (the )?)?invoice( date)?|(receipt|date) of (the )?invoice|delivery))?\.?$`)

// paidLater is whether an order is paid only after it: by invoice, on a term
// that gives time, with no deposit. Any other term keeps the order's question,
// since no later one would come (actionstate#4532).
func paidLater(terms dealTerms, rail string) bool {
	term := strings.TrimSpace(terms.Conditions["payment_term"])
	return normRail(rail) == "invoice" && (terms.DepositMinor == nil || *terms.DepositMinor == 0) &&
		laterTerm.MatchString(term)
}
