package deal

import (
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/action-state-group/actionstate/deal/go/dealcheck"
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
	// As the check compared them: an account the order left to the offer is a
	// full number there, and its fingerprint here.
	at := *s
	snap.ComparedAccounts.applyTo(&at)
	account := strings.TrimSpace(at.checkTerms(*snap).Conditions[bankAccountCondition])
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
// check asked about it, or it is among the terms nobody named, which the card
// lists, and the card calls this ending a bank account's. Any other number
// that ends the same is no account named.
func cardNamesAccount(ck *dealCheckResult, account string) bool {
	if ck.Verdict == "pass" {
		return false
	}
	if unreadAccount(account) {
		// No card can name it, so an order's yes covers none; a payment that
		// asks about it still needs an answer to what its card says of it.
		return ck.Action == "pay" && pickPausedOn(*ck, agreedAccountField)
	}
	if slices.ContainsFunc(ck.Differences, func(d dealDifference) bool { return d.Field == agreedAccountField }) {
		return true
	}
	_, ending, _ := compareAccounts(account, account)
	listed := func(a dealcheck.MaterialityAttribute) bool { return a.Field == agreedAccountField }
	return ending != "" && (slices.ContainsFunc(ck.Picked, listed) || slices.ContainsFunc(ck.Unattributed, listed)) &&
		regexp.MustCompile(`bank account [^.,;\n]*\bending `+ending).MatchString(ck.Card)
}

// leavesAccountOpen is whether the card of an order says an account the person
// has not said yes to, so that their answer may leave it open.
func (s dealState) leavesAccountOpen(snap dealSnapshot, r dealCheckResult, card string) bool {
	account := s.checkTerms(snap).Conditions[bankAccountCondition]
	r.Card = card
	return snap.Action == "commit" && account != "" && !s.accountConfirmed(account) && cardNamesAccount(&r, account) &&
		slices.ContainsFunc(r.Options, func(o dealOption) bool { return o.ID == "proceed" })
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
	case unreadAccount(account): // a yes to the payment, and to no account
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

// asksOpenAccount says which open account the card of a payment check asks
// about, "" where it asks about none. The accounts are read as the check
// compared them, so no number stands in full.
func (s dealState) asksOpenAccount(events []sealedEvent, check string) string {
	goesTo, named := s.accountsAsked[check]
	verdict, _, _ := checkedCard(events, check)
	if !named || !s.accountOpen || verdict.Event.Check == nil || verdict.Event.Check.Action != "pay" {
		return ""
	}
	if i := slices.IndexFunc(events, func(se sealedEvent) bool { return se.CapsuleID == verdict.Event.Check.Snapshot }); i >= 0 && events[i].Event.Snapshot != nil {
		events[i].Event.Snapshot.ComparedAccounts.applyTo(&s)
	}
	return s.openAccountWords(goesTo)
}

// openAccountAsked says, for the agent, which account the person left open and
// which one a yes to this payment's card confirms; "" where it asks no such
// thing or takes no yes.
func (s dealState) openAccountAsked(snap dealSnapshot, r dealCheckResult) string {
	goesTo := s.checkTerms(snap).Conditions[bankAccountCondition]
	if !s.accountOpen || snap.Action != "pay" || !cardNamesAccount(&r, goesTo) || !slices.ContainsFunc(r.Options, func(o dealOption) bool { return o.ID == "proceed" }) {
		return ""
	}
	return s.openAccountWords(goesTo)
}

// openAccountWords sets the account left open beside the one a payment goes to.
func (s dealState) openAccountWords(goesTo string) string {
	if agreed := s.agreed.Conditions[bankAccountCondition]; unreadAccount(agreed) || unreadAccount(goesTo) {
		// No ending of a text no account is read from is said (actionstate#4513).
		return "The person left the order's bank account open. An account here isn't written as one account number, so nothing was compared. " +
			map[bool]string{true: "A yes lets this payment go and confirms no account: the account stays open, and the next payment asks again.", false: "A yes confirms the account this payment's card names."}[unreadAccount(goesTo)]
	}
	was, now := shownAccounts(s.agreed.Conditions[bankAccountCondition], goesTo)
	if sameAccountText(s.agreed.Conditions[bankAccountCondition], goesTo) {
		return "The person left the order's bank account (" + was + ") open, and this card asks about it."
	}
	if change, _, _ := compareAccounts(s.agreed.Conditions[bankAccountCondition], goesTo); change != accountOtherEnding && change != accountSameEnding {
		return "The person left the order's bank account (" + was + ") open, and it can't be told whether this payment goes to the same one: a yes confirms the one it goes to (" + now + ")."
	}
	return "The person left the order's bank account (" + was + ") open, and this payment goes to a different one (" + now + "): a yes confirms the one it goes to."
}

// judgeConfirms holds a yes to a payment that asks about an account left open
// to the agent saying that the answer covers it: a sentence given before the
// card, about paying in general, is no answer to that (actionstate#4532).
func judgeConfirms(events []sealedEvent, a *dealApproval, confirms []string) error {
	if len(confirms) > 0 && !slices.Equal(confirms, []string{bankAccountCondition}) {
		return cli.InputError("--confirms takes only bank_account")
	}
	if len(confirms) > 0 && (a.Choice != "proceed" || len(a.LeftOpen) > 0) {
		return cli.InputError("--confirms bank_account goes only with a yes that covers what the card says of the account: not with a no, and not with --left-open")
	}
	if a.Choice != "proceed" || a.Reason != "" {
		return nil
	}
	state, err := foldDeal(events)
	if err != nil {
		return err
	}
	if _, named := state.accountsAsked[a.Check]; len(confirms) > 0 && !named {
		return cli.InputError("--confirms bank_account: this check's card names no bank account to confirm")
	}
	if asks := state.asksOpenAccount(events, a.Check); len(confirms) == 0 && asks != "" {
		return refuseUnconfirmed(asks)
	}
	return nil
}

// refuseUnconfirmed is the refusal of a yes recorded without the flag, where
// asks says what the card asks of the account.
func refuseUnconfirmed(asks string) error {
	return cli.InputError(asks + " A yes counts for the account only when the person names or confirms it; a general go-ahead to pay, or anything said before they saw this card, does not. " +
		"Show the card and ask. Only when their answer to it covers what the card says of the account, record it with --confirms bank_account. Nothing was recorded")
}

// accountByPerson is whether the agreed account is the person's own word: they
// said yes to it, or named it when they asked and have not left it open since.
func (s dealState) accountByPerson() bool {
	agreed := s.agreed.Conditions[bankAccountCondition]
	return s.accountConfirmed(agreed) || !s.accountOpen && sameAccountText(agreed, s.intent.Asked.Conditions[bankAccountCondition])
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
	return s.accountYes != "" && sameAccountText(s.accountYes, account)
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
