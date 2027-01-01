package deal

import (
	"slices"
	"strings"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// One question, two approvals (actionstate#4312): a pay check that names what
// the order's seller is given is followed by a share check carrying the same
// card. One answer is recorded against each, and neither act is authorized
// unless both records hold that yes.

// paysAndTells reports whether snap is a pay check that also names contact
// details the order's seller is given.
func paysAndTells(snap dealSnapshot, told string) bool {
	return snap.Action == "pay" && told == "share_contact" && len(snap.Disclosing) > 0
}

// tellingSnapshot is the share check's snapshot, read again from the pay
// check's own input: nothing the pay check derived is carried over.
func tellingSnapshot(raw []byte) (dealSnapshot, error) {
	var in dealSnapshot
	if err := cli.DecodeJSONAs("--input", raw, &in); err != nil {
		return dealSnapshot{}, err
	}
	// No who: the telling is to the party in play, never one named here.
	return dealSnapshot{Action: "share_contact", DisclosingTo: in.DisclosingTo, Disclosing: in.Disclosing, Terms: in.Terms}, nil
}

// tellingPayCheck reports whether events[i] is a pay check that asked about a
// telling too.
func tellingPayCheck(events []sealedEvent, i int) bool {
	c := events[i].Event.Check
	return events[i].Event.Kind == "check" && c.Action == "pay" && c.Verdict != "pass" &&
		slices.ContainsFunc(events[:i], func(se sealedEvent) bool {
			return se.CapsuleID == c.Snapshot && se.Event.Snapshot != nil && paysAndTells(*se.Event.Snapshot, "share_contact")
		})
}

// payHalf is the pay check whose card the share check at i carries, or -1.
func payHalf(events []sealedEvent, i int) int {
	c := events[i].Event.Check
	if events[i].Event.Kind != "check" || c.Action != "share_contact" {
		return -1
	}
	for j := i - 1; j >= 0; j-- {
		if events[j].Event.Kind == "check" && tellingPayCheck(events, j) {
			if c.Card != "" && events[j].Event.Check.Card == c.Card {
				return j
			}
			return -1
		}
	}
	return -1
}

// tellingHalf is the share check of the pay check at i, or -1.
func tellingHalf(events []sealedEvent, i int) int {
	for j := i + 1; j < len(events); j++ {
		e := events[j].Event
		if e.Kind != "check" || e.Check.Action != "share_contact" {
			continue
		}
		if payHalf(events, j) == i {
			return j
		}
		return -1
	}
	return -1
}

// answeredYes reports whether the check at i has a standing yes.
func answeredYes(events []sealedEvent, i int) bool {
	if events[i].Event.Check.Verdict == "pass" {
		return true
	}
	if checkRefused(events, i) {
		return false
	}
	typed := dealRecordSet(dealEvent{}, events) == recordsTyped
	for _, later := range events[i+1:] {
		a := later.Event.Approval
		if later.Event.Kind != "approval" || a.Check != events[i].CapsuleID {
			continue
		}
		return a.Proceed && a.Reason == "" && (!typed || a.Approver == "user")
	}
	return false
}

// otherHalfUnanswered is why the act the check at i would authorize waits for
// the other record of the same question, or "".
func otherHalfUnanswered(events []sealedEvent, i int) string {
	other := -1
	switch {
	case tellingPayCheck(events, i):
		other = tellingHalf(events, i)
	case payHalf(events, i) >= 0:
		other = payHalf(events, i)
	default:
		return ""
	}
	if other < 0 || !answeredYes(events, other) {
		return "that card asked for the telling and the payment together, and the yes to both is not recorded"
	}
	return ""
}

// otherAnswer is the answer a as recorded against the other check of its card,
// judged, or nil when the card asked for one act.
func otherAnswer(events []sealedEvent, a dealApproval) (*dealApproval, error) {
	i := slices.IndexFunc(events, func(se sealedEvent) bool { return se.CapsuleID == a.Check && se.Event.Kind == "check" })
	if i < 0 {
		return nil, nil
	}
	other := -1
	if tellingPayCheck(events, i) {
		if other = tellingHalf(events, i); other < 0 {
			return nil, cli.InputError("the telling on this card was not recorded, so nothing on it can be answered")
		}
	} else if payHalf(events, i) >= 0 {
		// The payment's checks of a yes run on the payment's check.
		return nil, cli.InputError("this card is answered with the payment's check id")
	} else {
		return nil, nil
	}
	// Half an answer is never completed later: a second yes would record one
	// the first one's report did not. A no is always taken.
	if a.Choice == "proceed" && (answeredAtAll(events, events[i].CapsuleID) || answeredAtAll(events, events[other].CapsuleID)) {
		return nil, cli.InputError("this card was already answered; nothing more on it can be")
	}
	// A card refused after its checks were sealed takes no yes.
	if a.Choice == "proceed" && !combinable(events[i].Event.Check.Options, *events[other].Event.Check) {
		return nil, cli.InputError("this card was refused, so it takes no yes")
	}
	twin := a
	twin.Check, twin.Reason = events[other].CapsuleID, ""
	if err := judgeApproval(events, &twin); err != nil {
		return nil, err
	}
	if err := shownCardMatches(events, twin); err != nil {
		return nil, err
	}
	return &twin, nil
}

// sameQuestionRecords are the telling's snapshot and check of the pay check at
// i, or nothing.
func sameQuestionRecords(events []sealedEvent, i int) map[string]bool {
	if !tellingPayCheck(events, i) {
		return nil
	}
	j := tellingHalf(events, i)
	if j < 0 {
		return nil
	}
	return map[string]bool{events[j].CapsuleID: true, events[j].Event.Check.Snapshot: true}
}

// oneQuestionAllowed refuses, before anything is sealed, a pay check that
// cannot ask about the telling in the same question: it names nobody, so the
// party in play is paid and told, and tells them something for the first time.
// The order is the payment there: one paid later is not.
func oneQuestionAllowed(events []sealedEvent, snap dealSnapshot, given *dealWho, state dealState, memory *dealCounterpartyMemory, leg dealWho, channel string) error {
	who := state.who
	const apart = ": leave disclosing out of the pay check and check the telling on its own"
	// The card is about the party in play: a check that says anything new
	// about them, or names another, asks its two questions apart.
	if given != nil && !unchangedWho(overlayWho(state.who, *given), state.who) {
		return cli.InputError("a card for both says nothing new about the other party" + apart)
	}
	// A no to telling them before is said on the telling's own card.
	if saidNoTo(events, "share_contact") != "" {
		return cli.InputError("you said no to giving these before" + apart)
	}
	// A payment to a bank account has its own question.
	if accountsOf(state) != nil || snap.Terms != nil && snap.Terms.Conditions[bankAccountCondition] != "" {
		return cli.InputError("a payment to a bank account is asked on its own" + apart)
	}
	// An order paid later is asked on its own: a yes to it would read as a
	// yes to a payment the person has not been asked about.
	// The rail this check pays by (its own, or the deal's as last changed)
	// and the agreed one.
	rail := state.wayToPay().Rail
	if snap.Recourse != nil && snap.Recourse.Rail != "" {
		rail = snap.Recourse.Rail
	}
	if namesAnAccount(rail) || namesAnAccount(state.agreedRecourse.Rail) {
		return cli.InputError("an order paid later, by invoice or bank transfer, is asked about apart from the payment" + apart)
	}
	// The total is on the card.
	if snap.AmountMinor == nil {
		return cli.InputError("a card for both needs the total" + apart)
	}
	tell := dealSnapshot{Action: "share_contact", DisclosingTo: "counterparty", Disclosing: snap.Disclosing}
	_, keys := checkRecipient(tell, who, channel)
	// A telling is remembered under the party as first met: one that has
	// changed since is checked on its own.
	if _, met := checkRecipient(tell, leg, channel); !slices.Equal(keys, met) || !strings.EqualFold(who.Name, leg.Name) || !strings.EqualFold(who.Payee, leg.Payee) {
		return cli.InputError("the other party has changed since the deal began" + apart)
	}
	if t := memory.telling(keys, snap.Disclosing); t != nil && len(t.Repeat) > 0 {
		return cli.InputError("they already have your " + strings.Join(t.Repeat, ", ") + apart)
	}
	return nil
}

// cardValidUntil is when the check at i goes stale: a telling asked about with
// a payment goes stale with that payment's check.
func cardValidUntil(events []sealedEvent, i int) string {
	if j := payHalf(events, i); j >= 0 {
		return events[j].Event.Check.ValidUntil
	}
	return events[i].Event.Check.ValidUntil
}

// cardAmountMismatch holds the yes to an order and its telling to the order on
// the card: another total asks again, even within the authorized maximum.
func cardAmountMismatch(events []sealedEvent, i int, act dealAct) string {
	if act.Action != "pay" || act.AmountMinor == nil || !tellingPayCheck(events, i) {
		return ""
	}
	for _, se := range events[:i] {
		if se.CapsuleID == events[i].Event.Check.Snapshot && se.Event.Snapshot.AmountMinor != nil && *se.Event.Snapshot.AmountMinor != *act.AmountMinor {
			return "the amount differs from the order on the card: check again"
		}
	}
	return ""
}

// secondHalfRecord reports whether check is the telling's half of a card.
func secondHalfRecord(events []sealedEvent, check string) bool {
	i := slices.IndexFunc(events, func(se sealedEvent) bool { return se.CapsuleID == check && se.Event.Kind == "check" })
	return i >= 0 && payHalf(events, i) >= 0
}

// answeredAtAll reports whether any answer is sealed for check.
func answeredAtAll(events []sealedEvent, check string) bool {
	return slices.ContainsFunc(events, func(se sealedEvent) bool { return se.Event.Kind == "approval" && se.Event.Approval.Check == check })
}

// recordable reports whether every choice the card offers can be answered for
// the telling too, a yes among them.
func recordable(card, telling []dealOption) bool {
	has := func(id string) bool {
		return slices.ContainsFunc(telling, func(o dealOption) bool { return o.ID == id })
	}
	return has("proceed") && !slices.ContainsFunc(card, func(o dealOption) bool { return !has(o.ID) })
}

// givenWho is the other party as a check's own input states it, or nil.
func givenWho(raw []byte) *dealWho {
	var in dealSnapshot
	if cli.DecodeJSONAs("--input", raw, &in) != nil {
		return nil
	}
	return in.Who
}

// onlyAFirstTelling reports whether a telling's check has nothing to say but
// that the party hears these details for the first time. Its own card is not
// shown, so anything else it found (a warning, a rules check that did not
// run, an earlier telling without a yes) keeps the two questions apart.
func onlyAFirstTelling(r dealCheckResult) bool {
	if r.Recipient != nil && len(r.Recipient.Unapproved) > 0 {
		return false
	}
	return !slices.ContainsFunc(r.Differences, func(d dealDifference) bool { return d.Rule != "first_disclosure" })
}

// combinable reports whether the telling's check can share a card offering
// these choices: asked when the card is made and again when it is answered, so
// a card refused after sealing takes no yes.
func combinable(card []dealOption, telling dealCheckResult) bool {
	return recordable(card, telling.Options) && onlyAFirstTelling(telling)
}

// unchangedWho reports whether two hold the same facts about a party.
func unchangedWho(a, b dealWho) bool {
	x, y := a.DomainAgeDays, b.DomainAgeDays
	a.DomainAgeDays, b.DomainAgeDays = nil, nil
	return a == b && (x == nil) == (y == nil) && (x == nil || *x == *y)
}
