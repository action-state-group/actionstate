package deal

import (
	"encoding/json"
	"fmt"
	"math/big"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/action-state-group/actionstate/deal/go/dealcheck"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// The check card (capsule-cli#344): one tag, one question, the facts, two
// reasons (more only for reasons that stop the payment and lines of the
// user's own rule), at most one thing good to know, what comes next, and the
// buttons. Its text (cardText) is what the user answers and what an answer
// is sealed against (card_commitment). Rule ids, selector names, the ruleset,
// unmeasured rules, defaults and ids never reach it: they stay in the sealed
// check (differences, rules, picked_by_agent) and the receipt's proof detail.
// The one exception is the user's own terms pack (a check whose pin is of kind
// "deal"): the words its checker gives for a failing or pending row are the
// reason, bounded as packRuleWords says (evidencebook-deal#157).

// stopRules are the scam-shaped signals that tag a card STOP: CHECK THIS.
var stopRules = map[string]bool{
	"payee_or_contact_changed":  true,
	"credentials_requested":     true,
	"verification_code_request": true,
	"pay_before_seeing":         true,
	// The yes clears the paper, so the card names it every time.
	rulePaperDiffers: true,
}

// cardReason is one row of the collapse table: the differences (by rule)
// that say the same thing to the user, and the one reason that says it.
type cardReason struct {
	key   string
	rules []string
	// questions are difference questions the row covers whatever their
	// rule (a remote reader's own rules).
	questions []string
	// when, if set, also decides whether the row applies.
	when func(dealCheckResult, dealSnapshot, cardFacts) bool
}

// cardFacts are the values the reasons are said with.
type cardFacts struct {
	floor, picked string
	// denial names the rule that refused (denialSentence); "" keeps "your
	// rules don't allow this".
	denial string
	// denialFigure is the amount denial states ("" for none): no other line of
	// the refusal states it again.
	denialFigure string
	// alsoStop counts the rules refusing besides the old acceptance.
	alsoStop string
	// paidHere is that this deal already sent this party a payment: the card
	// claims no first dealing with them.
	paidHere bool
	// repeatHere says this deal already sent them this amount, or "".
	repeatHere string
	// amountActedHere: this deal already holds such an act to this party (actedInThisDeal).
	amountActedHere bool
	// seller is whether the signer sells in this deal: the card names the other side a buyer.
	seller bool
	// limit is the per-order limit that binds when the deal has one.
	limit limitSaid
	// withinCap is the amount the person gave for this purchase ("$50") when the total is within it and a
	// lower per-order limit is the one over (withinCap function); "" otherwise.
	withinCap string
	// limitShown is that the card's facts say "within your" or "over your" a limit (limitShown).
	limitShown bool
	// notAsked says what the user asked for beside what this is, or "" when
	// the check found no such difference.
	notAsked string
	// brokenLimit is the limits of the checker's rules that failed, each said
	// with its kind and whose it is.
	brokenLimit []limitSaid
	// told are the details given for the first time, as a sentence lists
	// them.
	told string
	// payee is who the card names, for a reason that says them.
	payee string
	// askedOver is an over-limit purchase the user named themselves, item
	// and price: the rule still asks, as an exception.
	askedOver bool
	// acceptanceOld is a seller's share to the buyer of a thread whose
	// acceptance is older than the history the rules checker is given: the
	// checker sees none, though the thread holds one.
	acceptanceOld bool
	// acceptanceRefused is acceptanceOld with the acceptance rule's own
	// finding a fail, so a deny can be put down to it; a not_evaluable s13
	// beside another rule's deny says nothing about why that rule denied.
	acceptanceRefused bool
	// soldOnce is the one-commitment-per-sale rule failing; soldOnceAlone,
	// that no other measured rule failed beside it.
	soldOnce, soldOnceAlone bool
	unnamed                 string
	// owed, when set, receives the lines of the user's own rule that cardWhy said on a payment.
	owed *[]string
}

// cardReasons is the collapse table, in priority order: a card shows the
// first two rows that apply. Rules that say the same thing collapse to one
// reason (r02 and r06 to "I can't find a payment to this seller in the last N
// days" (or, keyed by deal only, "I can't tell whether you've paid this seller
// before"), a first dealing and every first telling to "first time this seller
// gets your details"),
// and a rules escalation is not said again when a row above already says
// why. Tested row by row (TestTheCardCollapsesReasons).
var cardReasons = []cardReason{
	{key: "card.why.said_no", when: func(r dealCheckResult, _ dealSnapshot, _ cardFacts) bool {
		return slices.ContainsFunc(r.Differences, func(d dealDifference) bool { return d.Field == saidOther })
	}},
	{key: "card.why.said_no.called", when: func(r dealCheckResult, _ dealSnapshot, _ cardFacts) bool {
		return slices.ContainsFunc(r.Differences, func(d dealDifference) bool { return d.Field == saidCalled })
	}},
	{key: "card.why.said_no.late_yes", when: func(r dealCheckResult, _ dealSnapshot, _ cardFacts) bool {
		return slices.ContainsFunc(r.Differences, func(d dealDifference) bool { return d.Field == saidLateYes })
	}},
	{key: "card.why.said_no.stopped", when: func(r dealCheckResult, _ dealSnapshot, _ cardFacts) bool {
		return slices.ContainsFunc(r.Differences, func(d dealDifference) bool { return d.Field == saidStopped })
	}},
	{key: "card.why.said_no.too_late", when: func(r dealCheckResult, _ dealSnapshot, _ cardFacts) bool {
		return slices.ContainsFunc(r.Differences, func(d dealDifference) bool { return d.Field == saidTooLate })
	}},
	{key: "card.why.payee_changed", rules: []string{"payee_or_contact_changed"}},
	{key: "card.why.held_site", rules: []string{ruleSwitchedSite}},
	{key: "card.why.credentials_requested", rules: []string{"credentials_requested", "verification_code_request"}},
	{key: "card.why.pay_before_seeing", rules: []string{"pay_before_seeing"}},
	{key: "card.why.acceptance_called_off", rules: []string{"acceptance_called_off"}},
	// Why the user's rules found no acceptance: capsulectl holds the whole
	// thread, the checker only its window. Under a deny it is the deny's
	// own reason; where the rules could not be fully checked it stands
	// alone. An escalation is the rules asking for something else.
	{key: "card.why.rules_deny.acceptance_too_old", when: func(r dealCheckResult, _ dealSnapshot, f cardFacts) bool {
		return f.acceptanceRefused && hasRule(r, "rules_deny")
	}},
	// The one-buyer rule failed: it is said as what it means. A rule that
	// could not be checked is never said this way (actionstate#3095).
	{key: "card.why.sold_once", when: func(r dealCheckResult, _ dealSnapshot, f cardFacts) bool {
		return f.soldOnce && hasRule(r, "rules_deny")
	}},
	{key: "card.why.rules_deny", when: func(r dealCheckResult, _ dealSnapshot, f cardFacts) bool {
		return hasRule(r, "rules_deny") && !f.acceptanceRefused && !f.soldOnceAlone
	}},
	{key: "card.why.acceptance_too_old", when: func(r dealCheckResult, _ dealSnapshot, f cardFacts) bool {
		return f.acceptanceOld && !hasRule(r, "rules_deny") && hasRule(r, "rules_not_evaluable")
	}},
	{key: "card.why.paper_differs", rules: []string{rulePaperDiffers}},
	// A PDF nobody read is said, so that the card never reads as if it agreed.
	{key: "card.why.paper_pdf", when: func(r dealCheckResult, _ dealSnapshot, _ cardFacts) bool { return unreadPDF(r, "file") }},
	{key: "card.why.paper_pdf_mail", when: func(r dealCheckResult, _ dealSnapshot, _ cardFacts) bool { return unreadPDF(r, "mail") }},
	{key: "card.why.over_limit_asked", when: func(r dealCheckResult, _ dealSnapshot, f cardFacts) bool {
		return f.askedOver && hasRule(r, "over_limit")
	}},
	{key: "card.why.over_limit", when: func(r dealCheckResult, _ dealSnapshot, f cardFacts) bool {
		return !f.askedOver && hasRule(r, "over_limit")
	}},
	// A limit in the user's rules failed (the checker's finding carries the
	// limit and the value). The deal's own per-order cap, over_limit above,
	// is not said again: brokenLimit then holds only the other limits, such as
	// a 7-day total.
	{key: "card.why.limit_failed", when: func(r dealCheckResult, _ dealSnapshot, f cardFacts) bool {
		// Beside the deal's own cap, the other limits are said in that
		// reason (limitWords), not in a second one, which would push another
		// reason off a two-reason card; but a cap the person asked to go
		// over has its own reason, so the others get theirs.
		return len(f.brokenLimit) > 0 && (!hasRule(r, "over_limit") || f.askedOver)
	}},
	{key: "card.why.under_floor", rules: []string{"under_floor"}},
	// Ahead of what the agent picked: it is why the rules asked, and what the
	// person can answer (Sherlock, evidencebook#2716).
	{key: "card.why.repeat", when: func(r dealCheckResult, _ dealSnapshot, f cardFacts) bool {
		// The same-amount finding names no deal: with no such act in
		// this one, it is another deal's (actionstate#4019).
		return hasRule(r, "rules_escalate") && !hasRule(r, "rules_deny") && (repeatInAnotherDeal(r) || repeatsSameAmount(r) && !f.amountActedHere)
	}},
	{key: "card.why.repeat_here", when: func(r dealCheckResult, _ dealSnapshot, f cardFacts) bool {
		// A payment the offer lists twice says which of them it is (Listed).
		return hasRule(r, "rules_escalate") && !hasRule(r, "rules_deny") && f.repeatHere != "" && (r.Listed == nil || *r.Listed == "")
	}},
	{key: "card.why.representation_missing", rules: []string{ruleRepresentationMissing}},
	{key: "card.why.admission_not_covering", rules: []string{ruleAdmissionNotCovering}},
	{key: "card.why.listed_payment_none", rules: []string{ruleListedPaymentNone}},
	{key: "card.why.attributed_claim", rules: []string{ruleAttributedClaim}},
	{key: "card.why.representation_outside", rules: []string{ruleRepresentationOutside}},
	// To someone dealt with before, only what is new to them.
	{key: "card.why.first_disclosure", when: func(r dealCheckResult, _ dealSnapshot, f cardFacts) bool {
		// Never "first time" for a class that went before without the
		// user's OK (Recipient.Unapproved): only a true first telling.
		return hasRule(r, "first_disclosure") && (r.Recipient == nil ||
			(len(r.Recipient.Unapproved) == 0 && (r.Recipient.FirstTime || f.told == "")))
	}},
	{key: "card.why.first_disclosure.some", when: func(r dealCheckResult, _ dealSnapshot, f cardFacts) bool {
		return hasRule(r, "first_disclosure") && r.Recipient != nil && (!r.Recipient.FirstTime || len(r.Recipient.Unapproved) > 0) && f.told != ""
	}},
	// Only classes that went before without the user's OK: why it asks
	// although it went out.
	{key: "card.why.unapproved_before", when: func(r dealCheckResult, _ dealSnapshot, _ cardFacts) bool {
		return hasRule(r, "first_disclosure") && r.Recipient != nil && len(r.Recipient.Unapproved) > 0 && len(r.Recipient.First) == 0
	}},
	{key: "card.why.not_asked", rules: []string{"not_asked"}},
	{key: "card.why.check_item", when: func(r dealCheckResult, _ dealSnapshot, _ cardFacts) bool { return uncheckedItem(r) != "" }},
	{key: "card.why.agent_picked", rules: []string{ruleAgentPicked}},
	{key: "card.why.unattributed_pick", rules: []string{ruleUnattributedPick}},
	{key: "card.why.account_unread", when: func(r dealCheckResult, _ dealSnapshot, _ cardFacts) bool { return accountUnread(r) }},
	{key: "card.why.asked_account_unread", when: func(r dealCheckResult, _ dealSnapshot, _ cardFacts) bool { return askedAccountUnread(r) }},
	{key: "card.why.terms_not_compared", when: func(r dealCheckResult, _ dealSnapshot, _ cardFacts) bool { return notComparedWords(r) != "" }},
	{key: "card.why.terms_changed", rules: []string{"terms_changed"}},
	{key: "card.why.no_way_back", rules: []string{"recourse_changed"}},
	{key: "card.why.no_protection", rules: []string{"irreversible_rail"}},
	{key: "card.why.off_platform", rules: []string{"off_platform_early"}},
	{key: "card.why.new_site", rules: []string{"domain_recent"}},
	{key: "card.why.materiality_changed", rules: []string{"materiality_changed"}},
	{key: "card.why.remote", rules: []string{"remote_pause"}, questions: []string{"remote"}},
	{key: "card.why.refund_unknown", when: func(r dealCheckResult, _ dealSnapshot, _ cardFacts) bool { return refundUnknown(r) }},
	{key: "card.why.rules_not_checked", rules: []string{"rules_not_checked", "rules_not_evaluable"}},
	{key: "card.why.rules_ask", rules: []string{"rules_escalate"}},
	// A first dealing is said beside a rules escalation on a pay, as a fact
	// next to the cause: capsulectl reads no ruleset's rule ids, so it never
	// says which rule asked (capsule-cli#344 review).
	{key: "card.why.first_dealing", when: func(r dealCheckResult, snap dealSnapshot, f cardFacts) bool {
		return snap.Action == "pay" && !f.paidHere && r.Recipient != nil && (r.Recipient.FirstTime || firstPayeeFailed(r)) && (hasRule(r, "rules_escalate") || len(f.brokenLimit) > 0)
	}},
	{key: "card.why.promised", when: func(r dealCheckResult, _ dealSnapshot, _ cardFacts) bool {
		return slices.ContainsFunc(r.Differences, func(d dealDifference) bool { return d.Rule == "promised_ask" && !isSaidNo(d.Field) })
	}},
}

// refundUnknown reports whether the check asks because nothing says whether
// the money can be got back (actionstate#2875).
func refundUnknown(r dealCheckResult) bool {
	return r.Rules != nil && slices.ContainsFunc(r.Rules.Findings, isRefundUnknown)
}

func isRefundUnknown(f dealRulesFinding) bool {
	return strings.HasPrefix(f.Check, "refundability/1.") && f.Verdict == "not_evaluable" && f.Disposition == "ask"
}

// refundUnknownAlone reports whether that is the only thing the rules ask
// about or could not check.
func refundUnknownAlone(r dealCheckResult) bool {
	return refundUnknown(r) && !slices.ContainsFunc(r.Rules.Findings, func(f dealRulesFinding) bool {
		return !isDeclaredRule(f) && !isRefundUnknown(f) && !recordedOnly(r.Rules, f) && (f.Verdict == "fail" || f.Verdict == "not_evaluable")
	})
}

// cardWhy are the card's reasons: the first two rows of the collapse table
// that apply, each said once, plus the repeat line when it applies, which
// takes neither place (Sherlock, evidencebook#2726): a repeat never removes a
// reason the card would show without it. A rules escalation only speaks when
// nothing above it does. A reason that stops the payment (stopRules) is never
// dropped, by the two places or by a later cut (evidencebook#2981).
func cardWhy(w cli.Wording, r dealCheckResult, snap dealSnapshot, f cardFacts) []string {
	// A limit the refusing rule's sentence states is not stated a second time.
	limitStated := false
	if f.denialFigure != "" && hasRule(r, "rules_deny") {
		left := figureSaid(f.brokenLimit, f.denialFigure)
		limitStated = len(left) == 0 && len(f.brokenLimit) > 0
		f.brokenLimit = left
	}
	rules, questions := map[string]bool{}, map[string]bool{}
	for _, d := range r.Differences {
		rules[d.Rule], questions[d.Question] = true, true
	}
	var why []string
	pickSaid, capSaid, ruleAdded := false, false, false
	ruleSaid := false
	var stops []string // the reasons of stopRules that why says
	// A rule of the user's own that holds a payment is always named, with the
	// first dealing beside it: another reason taking a place or ranking higher
	// never drops it. A limit of theirs that failed already names it.
	held := snap.Action == "pay" && rules["rules_escalate"] && !rules["rules_deny"]
	places := 0  // of the two usual reasons; the repeat line counts in neither
	itemAt := -1 // where why says the unchecked item
	for _, row := range cardReasons {
		applies := row.when != nil && row.when(r, snap, f)
		for _, rule := range row.rules {
			applies = applies || rules[rule]
		}
		for _, q := range row.questions {
			applies = applies || questions[q]
		}
		repeat := row.key == "card.why.repeat" || row.key == "card.why.repeat_here"
		isPickRow := row.key == "card.why.agent_picked" || row.key == "card.why.unattributed_pick"
		skip := (places >= 2 && !repeat && !(itemAt >= 0 && isPickRow)) || (row.key == "card.why.rules_ask" && places > 0)
		// The deal's cap with the rules' first-payee finding is already the rules'
		// reason in their words (evidencebook#1857): nothing is added to it.
		// A failed limit counts as said only if a line shown says its figure.
		unsaid := slices.ContainsFunc(f.brokenLimit, func(l limitSaid) bool {
			return !slices.ContainsFunc(why, func(s string) bool { return strings.Contains(s, l.phrase) })
		})
		limitSaidAlready := len(f.brokenLimit) > 0 && !unsaid ||
			len(f.brokenLimit) == 0 && capSaid && (ruleLimitFailed(r) || firstPayeeFailed(r))
		stop := slices.ContainsFunc(row.rules, func(rule string) bool { return stopRules[rule] })
		// Beside a reason that stops the payment, what a rail with no way back
		// cannot do is always said (Sherlock on evidencebook#2981).
		owed := stop || row.key == "card.why.no_protection" && len(stops) > 0 || held && (row.key == "card.why.rules_ask" && !limitSaidAlready || (row.key == "card.why.limit_failed" || strings.HasPrefix(row.key, "card.why.over_limit")) && unsaid || strings.HasPrefix(row.key, "card.why.over_limit") && ruleLimitFailed(r) || row.key == "card.why.first_dealing")
		// An unknown refund is always said on a card that asks (Sherlock, #2875).
		owed = owed || row.key == "card.why.refund_unknown" || row.key == "card.why.terms_not_compared" || row.key == "card.why.account_unread" || row.key == "card.why.asked_account_unread"
		if !applies || (skip && !owed) {
			continue
		}
		// An unknown refundability alone is said in its own words, not as the rules' too.
		if (row.key == "card.why.rules_not_checked" || row.key == "card.why.rules_ask") && refundUnknownAlone(r) {
			continue
		}
		// A row said only because it is owed takes no place, so no other reason
		// is displaced or newly let in by it.
		extra := owed && (skip || row.key == "card.why.first_dealing" && ruleAdded && !pickSaid)
		// A first dealing is said only beside the rules' own reason, never
		// in its place; or beside the agent's pick when the rules asked too,
		// whose reason the pick takes the place of (evidencebook#953).
		// The deal's own cap (over_limit) is a limit said too when the rules' first-payee finding failed:
		// the ARD demo's per-order limit is that cap (evidencebook#1857).
		if row.key == "card.why.first_dealing" && !(pickSaid && rules["rules_escalate"]) && !slices.Contains(why, w.Line("card.why.rules_ask", nil)) && !slices.Contains(why, limitFailedLine(w, f)) && !(capSaid && firstPayeeFailed(r)) {
			continue
		}
		what := f.picked
		if row.key == "card.why.check_item" {
			what = uncheckedItem(r)
		}
		if row.key == "card.why.terms_not_compared" {
			what = notComparedWords(r)
		}
		if row.key == "card.why.unattributed_pick" {
			what = f.unnamed
		}
		if row.key == "card.why.first_disclosure.some" {
			what = f.told
		}
		var text string
		if words := packRuleWords(r.Rules, packWordsVerdict[row.key]); len(words) > 0 {
			// The user's own terms pack: its rows are said in the pack's
			// words, by name, not as "your rules" (evidencebook-deal#157).
			text = strings.Join(words, "; ")
		} else if row.key == "card.why.rules_deny.acceptance_too_old" {
			text = oldAcceptance(w, f)
		} else if row.key == "card.why.rules_deny" && f.denial != "" {
			text = f.denial
		} else {
			v := limitValues(limitsOf(row.key, f))
			v["floor"], v["what"], v["days"], v["payee"] = f.floor, what, strconv.Itoa(cli.RulesHistoryDays), f.payee
			v["paper"] = listWords(differingPapers(r), "and")
			key := row.key
			if key == "card.why.limit_failed" {
				key, v = limitFailedKey(f)
			}
			// Beside a limit the card shows, "your rules" means the rest of them (Sherlock on
			// evidencebook#2756).
			if key == "card.why.rules_not_checked" && f.limitShown && hasRule(r, "rules_not_checked") {
				key = "card.why.rules_not_checked.rest"
			}

			// Said from the rules' finding alone, for a seller the deal memory knows, it claims no more than the
			// finding proves (#1857, Sherlock2's words): a profile-wide finding found no payment in the history
			// window; a per-deal one (r02 and r06 keyed by deal) cannot tell whether an earlier deal was paid.
			if key == "card.why.first_dealing" && !r.Recipient.FirstTime {
				key = "card.why.first_payment.unknown"
				if firstPaymentFromProfile(r) {
					key = "card.why.first_payment"
				}
			}
			if f.seller {
				// The side that sells deals with a buyer: "this seller" would name the signer.
				if seller := w.Line(key+".seller", v); seller != "" {
					text = seller
				} else {
					text = w.Line(key, v)
				}
			} else {
				text = w.Line(key, v)
			}
		}
		if row.key == "card.why.repeat_here" {
			text = f.repeatHere
		}
		if row.key == "card.why.not_asked" && f.notAsked != "" {
			text = f.notAsked
		}
		limitRow := strings.HasPrefix(row.key, "card.why.limit_failed") || strings.HasPrefix(row.key, "card.why.over_limit") || strings.Contains(row.key, "floor")
		if f.denialFigure != "" && hasRule(r, "rules_deny") && limitRow && (limitStated && len(f.brokenLimit) == 0 && strings.HasPrefix(row.key, "card.why.limit_failed") || strings.Contains(text+" ", f.denialFigure+" ")) {
			continue
		}
		if row.key == "card.why.agent_picked" && f.picked == "" && len(packRuleWords(r.Rules, packWordsVerdict[row.key])) == 0 {
			// Every pick was said under good to know (the shop's date or link): nothing is left to
			// say here, and the sentence would read "I picked , which you didn't name."
			continue
		}
		// The two kinds of pick are one reason, assembled whole before the
		// cap is counted: neither takes the other reasons' place.
		if row.key == "card.why.unattributed_pick" && (f.unnamed == "" || (pickSaid && f.picked != "")) {
			continue
		}
		if row.key == "card.why.agent_picked" && rules[ruleUnattributedPick] && f.unnamed != "" && text != "" {
			text += ", and " + w.Line("card.why.unattributed_pick", cli.V{"what": f.unnamed})
		}
		// The unchecked item and the other picks are one reason, so that neither
		// takes the other reasons' place.
		isPick := row.key == "card.why.agent_picked" || row.key == "card.why.unattributed_pick"
		if isPick && itemAt >= 0 && text != "" {
			why[itemAt] = strings.TrimSuffix(why[itemAt], ".") + ", and " + text
			continue
		}
		switch {
		case text != "" && !slices.Contains(why, text):
			why = append(why, text)
			if !repeat && !extra {
				places++
			}
			ruleAdded = ruleAdded || row.key == "card.why.rules_ask" && extra
			// A failed limit of the user's rules, or the first payment their rules
			// found beside the deal's cap, is their rule, named.
			limitNamed := held && (text == limitFailedLine(w, f) || row.key == "card.why.first_dealing" && capSaid && firstPayeeFailed(r))
			ruleSaid = ruleSaid || row.key == "card.why.rules_ask" || limitNamed
			// A held payment's line about a limit is the rules' too: no later cut
			// drops it.
			if stop {
				stops = append(stops, text)
			}
			// A repeat is never cut for a line put ahead of it (actionstate#4019).
			if f.owed != nil && (owed || repeat || held && (row.key == "card.why.limit_failed" || strings.HasPrefix(row.key, "card.why.over_limit"))) {
				*f.owed = append(*f.owed, text)
			}
			capSaid = capSaid || row.key == "card.why.over_limit" || row.key == "card.why.over_limit_asked"
			pickSaid = pickSaid || row.key == "card.why.check_item" || row.key == "card.why.agent_picked" || row.key == "card.why.unattributed_pick"
		}
		if row.key == "card.why.check_item" && text != "" {
			itemAt = slices.Index(why, text)
		}
		// A refusal for an acceptance past the window ends on what to do:
		// nothing is said after it.
		if row.key == "card.why.rules_deny.acceptance_too_old" && text != "" {
			break
		}
	}
	// On a rail with no way back, beside the user's rule that holds the payment
	// or a reason that stops it, what the rail cannot do is said last and every
	// other reason keeps its place, so nothing stands above a reason that stops
	// the payment (Sherlock on evidencebook#2959, #2981). The rail line survives
	// a later cut.
	if rail := w.Line("card.why.no_protection", nil); (ruleSaid || len(stops) > 0) && slices.Contains(why, rail) {
		why = append(slices.DeleteFunc(why, func(s string) bool { return s == rail }), rail)
		if f.owed != nil {
			*f.owed = append(*f.owed, rail)
		}
	}
	// This deal's own repeat stands first (actionstate#3898).
	why = firstReason(why, f.repeatHere)
	// The refusal for an old acceptance is always said: it takes the
	// second place when two reasons above it apply.
	if f.acceptanceRefused && hasRule(r, "rules_deny") {
		refusal := oldAcceptance(w, f)
		if refusal != "" && !slices.Contains(why, refusal) {
			if len(why) == 2 && !slices.Contains(stops, why[1]) {
				why = why[:1]
			}
			why = append(why, refusal)
		}
	}
	return why
}

// notAskedWords says, for a check with not_asked differences, what the user
// asked for beside what this is (evidencebook#1470): the term fields that
// differ, from the same comparison that raised them, or the action beside the
// actions they asked for; at most two.
func notAskedWords(w cli.Wording, r dealCheckResult, state dealState, snap dealSnapshot, proposed dealTerms) string {
	fields := map[string]bool{}
	for _, d := range r.Differences {
		if d.Rule == "not_asked" {
			fields[d.Field] = true
		}
	}
	var changes []string
	if fields["action"] {
		var asked []string
		for _, a := range state.intent.Allowed {
			if name := actionToDo[a]; name != "" {
				asked = append(asked, name)
			}
		}
		key := "card.why.not_asked.action"
		if len(asked) == 0 {
			key = "card.why.not_asked.action.none"
		}
		if line := w.Line(key, cli.V{"action": actionToDo[snap.Action], "asked": listWords(asked, "or")}); line != "" {
			changes = append(changes, line)
		}
	}
	// A counter the holder's side accepted that differs from the request the same way is said as accepted.
	accepted := map[string]string{}
	if state.accepted != nil {
		for _, d := range termFieldDiffs(state.intent.Asked, *state.accepted) {
			accepted[d.key] = d.b
		}
	}
	for _, d := range termFieldDiffs(state.intent.Asked, proposed) {
		if !fields[d.key] {
			continue
		}
		asked, this := d.a, d.b
		asked, this = sayPair(d.key, asked, this)
		switch d.key {
		case "item":
			// Shortened only while the two still read apart.
			if a, b := shortTitle(asked), shortTitle(this); a != b {
				asked, this = a, b
			}
		case "price", "deposit":
			// Each side in its own currency: the comparison words both in the
			// proposal's.
			ref, got := state.intent.Asked.PriceMinor, proposed.PriceMinor
			if d.key == "deposit" {
				ref, got = state.intent.Asked.DepositMinor, proposed.DepositMinor
			}
			own := state.intent.Asked.Currency
			if own == "" {
				own = proposed.Currency
			}
			if ref != nil && got != nil {
				asked, this = markedMoney(*ref, own), markedMoney(*got, cli.FirstNonEmpty(proposed.Currency, own))
			}
		}
		// Terms are outside text: each is one bounded printable line.
		asked, this = checkerLine(asked, packWordMax), checkerLine(this, packWordMax)
		label := checkerLine(strings.ReplaceAll(strings.ToLower(d.label), "_", " "), packWordMax)
		// A condition the wording names is said by that name (actionstate#3660).
		if name, ok := strings.CutPrefix(d.key, "conditions."); ok {
			label = cli.FirstNonEmpty(w.Line("card.why.not_asked.label."+name, nil), label)
		}
		v := cli.V{"label": label, "asked": asked, "this": this}
		key := "card.why.not_asked.change"
		if said, ok := accepted[d.key]; ok && (strings.EqualFold(strings.TrimSpace(said), strings.TrimSpace(d.b)) || d.key == "place" && samePlace(said, d.b)) {
			key = "card.why.not_asked.accepted." + state.acceptedFrom
			if d.key == "place" {
				// The counter's own words, not the payment's longer form of the place.
				v["this"] = checkerLine(said, packWordMax)
			}
		}
		if asked == this {
			// Cut to the same text: say it differs rather than show it twice.
			key = "card.why.not_asked.change.long"
		}
		if line := w.Line(key, v); line != "" {
			changes = append(changes, line)
		}
	}
	if len(changes) == 0 {
		return ""
	}
	return w.Line("card.why.not_asked.what", cli.V{"changes": strings.Join(changes[:min(len(changes), 2)], "; ")})
}

// dateConditions are the conditions that name a date. Each has its own phrase
// on the terms line (card.terms.date.<name>).
var dateConditions = []string{"check_in", "check_out", "delivery_date", "cancel_by", "due_by"}

// sayTerm is a term's value as a card says it: a date term month-first,
// every other term as written. The key is "when" or "conditions.<name>".
func sayTerm(key, v string) string {
	name, isCondition := strings.CutPrefix(key, "conditions.")
	if key == "when" || isCondition && slices.Contains(dateConditions, name) {
		return readDay(v)
	}
	// An account is said by its last four, never its digest (#3827).
	if key == "conditions."+bankAccountCondition && accountFingerprint.MatchString(v) {
		return v[:len("ending 0000")]
	}
	return v
}

// sayPair is a changed term's two values as a card says them: as written
// when the month-first forms would read the same, so a change stays visible.
func sayPair(key, a, b string) (string, string) {
	// Two accounts stay two on the card when their last four read the same.
	if key == "conditions."+bankAccountCondition && a != b && (accountFingerprint.MatchString(a) || accountFingerprint.MatchString(b)) {
		was, now := shownAccounts(b, a)
		return now, was
	}
	if x, y := sayTerm(key, a), sayTerm(key, b); x != y || a == b {
		return x, y
	}
	return a, b
}

// readDay is readDate for a value that is wholly a YYYY-MM-DD date; any
// other text, a time included, stays as written.
func readDay(v string) string {
	t, err := time.Parse("2006-01-02", v)
	if err != nil {
		return v
	}
	return t.Format(readDayLayout)
}

// actionToDo is each action as "you asked to ..." says it.
var actionToDo = map[string]string{
	"pay": "to pay", "commit": "to confirm a commitment", "sign": "to sign", "cancel": "to cancel",
	"share_contact": "to share your contact details", "share_credentials": "to share a login or code",
	"offer": "to make an offer", representAction: "to tell the buyer something about the sale",
}

// packWordsVerdict is the finding verdict whose words a collapse row says
// when the check's pack is the user's own: a deny speaks for the rules that
// failed, "not checked" for the ones that could not be.
var packWordsVerdict = map[string]string{
	"card.why.rules_deny":        "fail",
	"card.why.rules_not_checked": "not_evaluable",
}

// packWordRows is how many findings' words one card row says.
const packWordRows = 2

// packWordMax bounds one finding's words on the card.
const packWordMax = 200

// packRuleWords are the words a terms pack's checker gave for its findings
// of one verdict, for a check whose pinned pack is of the deal kind: the
// user's own terms, written in their words. They are the checker's text, so
// each is flattened to one line of printable characters and cut to
// packWordMax. When any such finding has no words the card keeps its own, so
// a rule is never left unsaid beside one that is named. Another kind of
// ruleset says nothing here.
func packRuleWords(r *dealRules, verdict string) []string {
	if verdict == "" || r == nil || r.Status != "evaluated" || r.Kind != "deal" {
		return nil
	}
	// A row that refused and says nothing is named by its id, and then only
	// refusing rows are listed: a rule that only asks is never read as one
	// that refused (actionstate#3897).
	denies := map[string]bool{}
	bare := false
	for _, f := range denyingFindings(r) {
		denies[f.ID] = true
		bare = bare || verdict == "fail" && checkerLine(shownReason(f.Reason), packWordMax) == ""
	}
	var words []string
	for _, f := range r.Findings {
		// Beside a rule that refused, one that only asks is not listed as a
		// refusal (actionstate#3937).
		if isDeclaredRule(f) || f.Verdict != verdict || bare && !denies[f.ID] || verdict == "fail" && len(denies) > 0 && f.Disposition == "ask" {
			continue
		}
		reason := checkerLine(shownReason(f.Reason), packWordMax)
		if reason == "" && denies[f.ID] {
			// A row that refused and says nothing is named by its id
			// (actionstate#3897).
			id, _, _ := strings.Cut(f.ID, "#")
			reason = "rule " + checkerLine(id, packWordMax)
		}
		if reason == "" {
			return nil
		}
		words = append(words, reason)
	}
	if len(words) > packWordRows {
		words = append(words[:packWordRows], fmt.Sprintf("and %d more", len(words)-packWordRows))
	}
	return words
}

// checkerLine is a checker's text made safe to print: one line of printable
// characters, cut to max runes with an ellipsis.
func checkerLine(text string, max int) string {
	line := strings.Join(strings.FieldsFunc(text, func(c rune) bool { return !unicode.IsPrint(c) || unicode.IsSpace(c) }), " ")
	if rs := []rune(line); len(rs) > max {
		line = string(rs[:max-1]) + "…"
	}
	return line
}

// withinCap is the amount the person gave for this purchase (max_total_minor) when the total is within it
// and the one limit that is over is a lower per-order limit (Sherlock's ruling a27e33ba): the card says
// both, whoever set that limit. "" when no amount was given, the total is over it, the check found the
// amount itself over (over_limit), or the limit over is of another kind or one of several.
func withinCap(state dealState, snap dealSnapshot, r dealCheckResult, sameCur bool, broken []limitSaid, limitMoney func(int64) string) string {
	m := state.intent.MaxTotalMinor
	if m == nil || snap.AmountMinor == nil || !sameCur || r.Verdict != "pause" || hasRule(r, "over_limit") || len(broken) != 1 || !strings.Contains(broken[0].phrase, perOrderKind) || *snap.AmountMinor > *m {
		return ""
	}
	return limitMoney(*m)
}

// limitFailedKey is the wording key and values of the reason a failed limit is said with: with the
// person's own amount first when the total is within it (withinCap).
func limitFailedKey(f cardFacts) (string, cli.V) {
	v := limitValues(f.brokenLimit)
	if f.withinCap == "" {
		return "card.why.limit_failed", v
	}
	v["cap"] = f.withinCap
	if len(f.brokenLimit) == 1 && f.brokenLimit[0].mine {
		return "card.why.limit_failed_within_mine", v
	}
	return "card.why.limit_failed_within", v
}

// limitFailedLine is that reason, said.
func limitFailedLine(w cli.Wording, f cardFacts) string {
	key, v := limitFailedKey(f)
	return w.Line(key, v)
}

// limitsOf are the limits the reason of row key names.
func limitsOf(key string, f cardFacts) []limitSaid {
	switch {
	case key == "card.why.limit_failed":
		return f.brokenLimit
	case key == "card.why.over_limit":
		return append([]limitSaid{f.limit}, f.brokenLimit...)
	}
	return []limitSaid{f.limit}
}

// limitSaid is one limit on the card: its phrase ("$25 per-order limit") and
// whether the person set it. A pack's own default is never said as theirs
// (evidencebook#1491).
type limitSaid struct {
	phrase string
	mine   bool
}

func (l limitSaid) whose() string {
	if l.mine {
		return "your"
	}
	return "the default"
}

// personSet reports whether a finding's limit is one the person set: the
// checker ends the reason of such a limit with " you set"
// (capsule-engine guard/external).
func personSet(f dealRulesFinding) bool { return strings.HasSuffix(f.Reason, " you set") }

// limitValues are the {whose} and {limit} of a line that names limits: the
// first limit's owner, then the phrases, each later one with its own owner.
func limitValues(limits []limitSaid) cli.V {
	v := cli.V{"whose": "", "limit": ""}
	for i, l := range limits {
		if i == 0 {
			v["whose"], v["limit"] = l.whose(), l.phrase
			continue
		}
		v["limit"] += " and " + l.whose() + " " + l.phrase
	}
	return v
}

// perOrderKind is how the card says the deal's own cap and a rules finding
// of the per-purchase limit: the person's word for it ("per-order limit"),
// the one the ARD demo's limit-setting dialog and held-order card use
// (evidencebook-skills demo/ard/screens.py). The deal's own cap is the
// intent's max_total_minor: the demo seals the person's per-order limit
// there (buyer.draft_deal) and none when she set only a 7-day limit, where the
// card then says no "within" line; a deal typed "up to $8" is her own cap.
const perOrderKind = "per-order"

// limitPhrase is a limit said as the person set it: its figure, the kind
// when one is known ("per-order", "7-day"), then "limit". A limit of no
// known kind is the plain "{figure} limit", never a guessed kind.
func limitPhrase(amount, kind string) string {
	if kind == "" {
		return amount + " limit"
	}
	return amount + " " + kind + " limit"
}

// brokenLimit is, for a check against the user's rules that asked or denied,
// the spending limits that were exceeded: each failed finding of a cap
// (exceededLimit) whose limit and value are both whole numbers with the value
// over the limit, read as minor units of the deal's currency, in the
// checker's order. The profile defines no unit or direction for a finding's
// limit and value, so this is the interim contract (evidencebook-deal#203): a
// cap's finding carries them in minor units; any other finding's numbers,
// such as a price row's, are not a limit, and then the card keeps "your rules
// ask for your OK". Each is
// said with the kind of limit its finding's id names (limitKind), so a
// per-order limit and a total over a period are never mixed up; the card
// joins several as "A limit and your B limit". skipPerOrder leaves out the
// per-order findings, for a card that already says the per-order limit (the
// deal's own cap, or the lower finding, lowerPerOrder) so one kind of limit is
// not said twice. ok reports a broken limit.
func brokenLimit(r *dealRules, money func(int64) string, skipPerOrder bool) (limits []limitSaid, ok bool) {
	if r == nil || r.Status != "evaluated" || (r.Verdict != "escalate" && r.Verdict != "deny") {
		return nil, false
	}
	for _, f := range r.Findings {
		limit, _, kind, over := exceededLimit(f)
		if !over {
			continue
		}
		if skipPerOrder && kind == perOrderKind {
			continue
		}
		said := limitSaid{limitPhrase(money(limit), kind), personSet(f)}
		if !slices.Contains(limits, said) {
			limits = append(limits, said)
		}
	}
	return limits, len(limits) > 0
}

// lowerPerOrder is the per-order limit that binds when the deal's own cap is
// over: the cap, which the person set, or a failed per-order finding's limit
// when that is lower, theirs only when the checker says so.
func lowerPerOrder(r *dealRules, dealCap int64) (limit int64, mine bool) {
	mine = true
	if r == nil || r.Status != "evaluated" || (r.Verdict != "escalate" && r.Verdict != "deny") {
		return dealCap, mine
	}
	for _, f := range r.Findings {
		if l, _, kind, over := exceededLimit(f); over && kind == perOrderKind && l < dealCap {
			dealCap, mine = l, personSet(f)
		}
	}
	return dealCap, mine
}

// exceededLimit reads one finding as a spending limit that was exceeded: a
// failed finding of a cap, known by its id (limitKind names a per-order or an
// N-day limit), whose limit and value are both whole minor amounts with the
// value over the limit (the interim contract brokenLimit describes), and the
// value and the kind of limit. A finding is a cap by its id, never by its
// numbers, and a price row (priceAsOfferedCheck) is never one whatever its
// id: its value over its limit is a commit over the offer, not a spending
// limit (Sherlock2 on evidencebook#1241). The card and a
// finding's words (findingWords) read a finding with this one test, so they
// never differ.
func exceededLimit(f dealRulesFinding) (limit, value int64, kind string, over bool) {
	kind = limitKind(f.ID)
	if f.Verdict != "fail" || kind == "" || f.Check == priceAsOfferedCheck {
		return 0, 0, "", false
	}
	limit, lok := minorAmount(f.Limit)
	value, vok := minorAmount(f.Value)
	if !lok || !vok || value <= limit {
		return 0, 0, "", false
	}
	return limit, value, kind, true
}

// minorAmount reads a finding's number as a whole amount of minor units.
func minorAmount(raw json.RawMessage) (int64, bool) {
	v, ok := signedMinorAmount(raw)
	return v, ok && v >= 0
}

// limitKind says which limit a finding is of, from the suffix of its id after
// the last "#": the engine's caps check ids its per-purchase finding
// "<rule>#per_purchase" and its window finding "<rule>#<N>d", "7d" for a
// rolling seven days (capsule-engine go/cmd/capsule-engine/guard_check.go,
// capsFindings). "per_purchase" is the person's per-order limit and "<N>d" an
// "<N>-day" limit. Any other id, or a window not in days, says no kind: the
// card never names a kind it did not read, and such a finding is not read as
// a limit (exceededLimit).
func limitKind(id string) string {
	i := strings.LastIndex(id, "#")
	if i < 0 {
		return ""
	}
	suffix := id[i+1:]
	if suffix == "per_purchase" {
		return perOrderKind
	}
	if n, ok := strings.CutSuffix(suffix, "d"); ok && n != "" && strings.Trim(n, "0123456789") == "" && len(n) <= 4 {
		return n + "-day"
	}
	return ""
}

// cardTag is the card's tag: not allowed on a deny, stop on a scam-shaped
// signal, paused otherwise.
func cardTag(w cli.Wording, r dealCheckResult, demo bool) string {
	key := "card.tag.ask"
	switch {
	case r.Verdict == "deny":
		key = "card.tag.deny"
	case slices.ContainsFunc(r.Differences, func(d dealDifference) bool { return stopRules[d.Rule] }):
		key = "card.tag.stop"
	}
	tag := w.Line(key, nil)
	if demo {
		tag = w.Line("card.tag.demo", cli.V{"tag": tag})
	}
	return tag
}

// shopDomain is the payee's own domain on a check: the one the check names, else the deal's.
func shopDomain(state dealState, snap dealSnapshot) string {
	if snap.Who != nil && snap.Who.Domain != "" {
		return snap.Who.Domain
	}
	return state.who.Domain
}

// siteMove says how a check's website differs from the one the deal holds (#2690): what the new
// site's checkout names, which the card says beside the reason for the stop.
type siteMove struct {
	// kind is "nothing" (no name or payee), "other" (a different name or payee) or "same" (the deal's
	// shop's own name or payee, which a copied checkout would also give).
	kind                                string
	oldName, oldDomain, name, newDomain string
	// otherPayee is set when the payee is a new one the move's line does not name (a renamed shop
	// with a third payee, or the old name kept on a new website): the payee switch is said too.
	otherPayee bool
	// newPayee is that payee where the card's question names the website in its place.
	newPayee string
}

// foldedName is a name compared ignoring case and extra spaces.
func foldedName(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

// cardWho is who the action goes to: the payee (or name) the check saw,
// and the site in brackets. moved is set when the check's site is not the one the deal holds: what
// the deal stored about the shop is then never said of the new site. With no name or payee, or a
// name or payee that is the stored shop's own (a copy), the card names the new site alone; only a
// different name or payee is said beside it.
func cardWho(state dealState, snap dealSnapshot) (payee, where string, moved *siteMove) {
	who := state.who
	// Whether this pays an x402 receiving address, which is not a name.
	toAddress := receiving(state, snap) != nil
	// The shop the order is with is the one the current leg began with, as the identity rules compare
	// it: the shop the user switched to after a switch. A website a later change or evidence step
	// moved the deal's own who to is the new site, never the one ordered from.
	held := state.legFirst
	if held.Domain == "" {
		held = state.who
	}
	newDomain := state.who.Domain
	// Only the checkout's own words are its claim: the names the deal holds, an earlier change's
	// included, do not say what this website calls itself.
	var given dealWho
	if snap.Who != nil {
		if snap.Who.Domain != "" {
			newDomain = snap.Who.Domain
		}
		if snap.Who.Name != "" {
			given.Name = snap.Who.Name
		}
		// A check that names the payee has the deal's own payee filled in beside it (the call copies
		// it onto the snapshot), so a payee equal to the opening's says nothing the checkout said.
		// The call copies the deal's current payee, which an earlier change may have replaced.
		copied := slices.ContainsFunc([]string{held.Payee, held.Name, state.who.Payee, state.who.Name}, func(k string) bool {
			return foldedName(k) == foldedName(snap.Who.Payee)
		})
		if snap.Who.Payee != "" && !copied && !(toAddress && isReceivingAddress(snap.Who.Payee)) {
			given.Payee = snap.Who.Payee
		}
	}
	// A share that names its recipient asks about that recipient, not the deal's website.
	disclosing := namedRecipient(snap.DisclosingTo) && snap.Recipient != nil
	if !disclosing && held.Domain != "" && newDomain != "" && !sameSite(newDomain, held.Domain) {
		m := &siteMove{oldName: cli.FirstNonEmpty(held.Name, held.Payee, "the shop"), oldDomain: held.Domain, newDomain: newDomain}
		for _, g := range []string{given.Name, given.Payee} {
			for _, k := range []string{held.Name, held.Payee} {
				if foldedName(g) != "" && foldedName(g) == foldedName(k) {
					m.kind, m.name = "same", k
				}
			}
		}
		switch {
		case m.kind == "same":
		case given.Name == "" && given.Payee == "":
			m.kind = "nothing"
		default:
			m.kind = "other"
		}
		// A new payee the move's line does not name is said too (#3061), also one an earlier record
		// already put on the deal, which given leaves out as copied.
		// "New" is what the rules compare: the leg's first payee, or its name where it has none.
		if p := boundPayee(snap); p != "" && !toAddress && !sameID("payee", p, cli.FirstNonEmpty(held.Payee, held.Name)) && (m.kind != "other" || !sameID("payee", p, cli.FirstNonEmpty(given.Payee, given.Name))) {
			m.otherPayee, m.newPayee = true, p
		}
		if m.kind != "other" {
			return newDomain, "", m
		}
		who = dealWho{Domain: newDomain, Name: given.Name, Payee: given.Payee}
		m.name = cli.FirstNonEmpty(given.Payee, given.Name)
		moved = m
	}
	if moved == nil {
		who.Name = recordedName(state, shopDomain(state, snap))
	}
	if snap.Who != nil && moved == nil {
		if snap.Who.Name != "" {
			who.Name = snap.Who.Name
		}
		if snap.Who.Domain != "" {
			who.Domain = snap.Who.Domain
		}
		if snap.Who.Payee != "" {
			who.Payee = snap.Who.Payee
		}
	}
	if namedRecipient(snap.DisclosingTo) && snap.Recipient != nil {
		who = *snap.Recipient
	}
	payee = who.Payee
	// An x402 receiving address has its own line; the card keeps the shop's name.
	if toAddress && isReceivingAddress(payee) {
		payee, who.Payee = "", ""
	}
	if payee == "" {
		payee = who.Name
	}
	if payee == "" {
		payee = recipientName(who)
	}
	if who.Domain != "" {
		where = " (" + who.Domain + ")"
	}
	return payee, where, moved
}

// renamedShop is the same website giving another name than the shop the order is with (#2732): the
// card asks for a yes to that name, never to the stored one. The shop is the current leg's first
// contact, as in cardWho. Nil unless the rules found the name changed, and nil without a website
// both share.
func renamedShop(state dealState, snap dealSnapshot, r dealCheckResult) *siteMove {
	held := state.legFirst
	disclosing := namedRecipient(snap.DisclosingTo) && snap.Recipient != nil
	if state.open.Intent.PartyRole == dealRoleSeller || disclosing || held.Domain == "" || !slices.ContainsFunc(r.Differences, nameChanged) {
		return nil
	}
	now, n := siteName(state, snap.Who)
	if !sameSite(now.Domain, held.Domain) || !newName(held, n) {
		return nil
	}
	return &siteMove{kind: "renamed", oldName: cli.FirstNonEmpty(held.Name, held.Payee), name: n, newDomain: now.Domain,
		otherPayee: !(receiving(state, snap) != nil && isReceivingAddress(now.Payee)) && newName(held, now.Payee) && !sameID("payee", now.Payee, n)}
}

// nameFromElsewhere is the name difference a record of another website made: the card says which
// name, which website, and who this payment is to, instead of only that something changed (#2732).
func nameFromElsewhere(state dealState, snap dealSnapshot, r dealCheckResult, payee string) *siteMove {
	site := shopDomain(state, snap)
	n := state.who.Name
	if snap.Action != "pay" || (snap.Who != nil && snap.Who.Name != "") || site == "" || state.nameSite == "" || sameSite(state.nameSite, site) ||
		!newName(state.legFirst, n) || !slices.ContainsFunc(r.Differences, nameChanged) {
		return nil
	}
	return &siteMove{kind: "elsewhere", name: n, newDomain: state.nameSite, otherPayee: newName(state.legFirst, payee)}
}

// sameSite compares two websites as the identity rules do (case, a trailing dot).
func sameSite(a, b string) bool { return sameID("domain", a, b) }

// recordedName is the shop's name the deal holds for a website: the latest one, when its record was
// of that website or named none; else the first contact's on its own website; else "". A name
// recorded with another website is never said of this one.
func recordedName(state dealState, domain string) string {
	switch {
	case domain == "" || state.nameSite == "" || sameSite(state.nameSite, domain):
		return state.who.Name
	case sameSite(state.legFirst.Domain, domain):
		return state.legFirst.Name
	}
	return ""
}

// ownWho is the deal's who as it stands for one website: a payee recorded with another website is
// not this one's (#2779), so the first contact's stands in on its own website and none elsewhere.
func ownWho(state dealState, site string) dealWho {
	now := state.who
	if site == "" || state.payeeSite == "" || sameSite(state.payeeSite, site) {
		return now
	}
	now.Payee = ""
	if sameSite(state.legFirst.Domain, site) {
		now.Payee = state.legFirst.Payee
	}
	return now
}

// siteName is who a check is about, over what the deal holds, and the shop's name for that website:
// the check's own, else the recorded one.
func siteName(state dealState, who *dealWho) (dealWho, string) {
	now := ownWho(state, shopDomain(state, dealSnapshot{Who: who}))
	if who != nil {
		now = overlayWho(now, *who)
	}
	if who != nil && who.Name != "" {
		return now, who.Name
	}
	return now, recordedName(state, now.Domain)
}

// newName is a name that is neither the shop's name nor its payee, compared as the rules compare
// identities, so a company suffix, case or spaces make no new name.
func newName(held dealWho, n string) bool {
	return foldedName(n) != "" && !sameID("payee", n, held.Name) && !sameID("payee", n, held.Payee)
}

// renamedCheckout is the new name an order's own website gives the shop, on this check or in an
// earlier change, when the check is about paying that name (#2732); "" when the name is not new or
// the payee is a third one.
func renamedCheckout(state dealState, who *dealWho) string {
	held := state.legFirst
	now, n := siteName(state, who)
	if state.open.Intent.PartyRole == dealRoleSeller || held.Domain == "" || !newName(held, n) ||
		!sameSite(now.Domain, held.Domain) ||
		(newName(held, now.Payee) && !sameID("payee", now.Payee, n)) {
		return ""
	}
	return n
}

// nameChanged and contactChanged split the payee-or-contact difference by what changed.
func nameChanged(d dealDifference) bool {
	return d.Rule == "payee_or_contact_changed" && (d.Field == "payee" || d.Field == "name")
}

func contactChanged(d dealDifference) bool {
	return d.Rule == "payee_or_contact_changed" && !nameChanged(d)
}

// checkCard builds the card a paused or denied check shows.
func checkCard(w cli.Wording, state dealState, snap dealSnapshot, r dealCheckResult, events []sealedEvent) cli.Ask {
	// Under the business rules their words stand in for the retail ones.
	ev := admittingEvent(events)
	w = askedWords(packWords(w, ev != nil && isBusinessDigest(ev.PackDigest)), events, snap)
	ask := markedCheckCard(w, state, snap, r, events)
	// The question takes the facts line's unit: the amount reads as the
	// limit beside it does (#2868).
	ask.Question = resolveBitcoinBeside(ask.Question, ask.Facts)
	return maskAccountAsk(accountMask(w, state, snap, events), resolveBitcoinAsk(ask))
}

// markedCheckCard is checkCard with its Lightning amounts still marked.
func markedCheckCard(w cli.Wording, state dealState, snap dealSnapshot, r dealCheckResult, events []sealedEvent) cli.Ask {
	terms := state.checkTerms(snap)
	if snap.Terms != nil {
		// A price carried over from another currency is not this one's: no
		// breakdown is claimed from it.
		if t := snap.Terms; t.PriceMinor == nil && snap.AmountMinor != nil && t.Currency != "" && !strings.EqualFold(t.Currency, state.terms.Currency) {
			terms.PriceMinor = nil
		}
	}
	// The proposal's currency: the snapshot's, else the deal's, else the one
	// the user asked in, as evaluateDeal reads it.
	r.Rules = pricedRules(w, r.Rules, state, snap, events)
	snap = state.withDue(snap, r)
	// The account heads the card: it is the invoice's, not the agent's pick
	// (actionstate#4289).
	// Nor is an account already agreed the agent's pick (actionstate#4286).
	agreedAccount := snap.Action == "pay" && state.agreed.Conditions[bankAccountCondition] != "" && !pickPausedOn(r, agreedAccountField)
	if _, first := state.cardAccount(snap, r); first || agreedAccount {
		isAccount := func(a dealcheck.MaterialityAttribute) bool { return strings.Contains(a.Field, bankAccountCondition) }
		r.Picked = slices.DeleteFunc(slices.Clone(r.Picked), isAccount)
		r.Unattributed = slices.DeleteFunc(slices.Clone(r.Unattributed), isAccount)
	}
	sealedPicks := r // before the seller's terms are taken out
	sellerLines, sellerPaused := cardSellerTerms(w, state, terms, events, &r)
	currency := checkCurrency(state, snap)
	money := func(v int64) string { return markedMoney(v, currency) }
	// The user's limit and floor are in their intent's currency (the one they
	// asked in, else the deal's opening one), not the snapshot's: a proposal in
	// another currency is said in its own and never compared by its integer
	// (#1865).
	limitCur := cli.FirstNonEmpty(state.intent.Asked.Currency, state.open.Terms.Currency, currency)
	limitMoney := func(v int64) string { return markedMoney(v, limitCur) }
	sameCur := strings.EqualFold(limitCur, currency)
	payee, where, siteMoved := cardWho(state, snap)
	if siteMoved == nil {
		if m := renamedShop(state, snap, r); m != nil {
			siteMoved = m
			if !m.otherPayee {
				payee, where = m.name, " ("+m.newDomain+")"
			}
		}
	}

	item := shortTitle(terms.Item)
	amount := ""
	if snap.AmountMinor != nil {
		amount = money(*snap.AmountMinor)
	}
	floor := ""
	limit := limitSaid{mine: true}
	// The deal's own cap is the per-order limit; when the check found it over
	// and a rules finding of the per-order limit is lower, that lower one is
	// the one that binds and the only one said (never two per-order limits). When the total is within
	// the cap and only a lower per-order limit is over, the card says both (withinCap).
	overCap := hasRule(r, "over_limit") && state.intent.MaxTotalMinor != nil
	if overCap {
		bound, mine := lowerPerOrder(r.Rules, *state.intent.MaxTotalMinor)
		state.intent.MaxTotalMinor, limit.mine = &bound, mine
	}
	if m := state.intent.MaxTotalMinor; m != nil {
		limit.phrase = limitPhrase(limitMoney(*m), perOrderKind)
	}
	if m := state.intent.MinTotalMinor; m != nil {
		floor = limitMoney(*m)
	}

	ask := cli.Ask{Tag: cardTag(w, r, state.open.Demo)}
	vals := cli.V{"amount": amount, "payee": payee, "where": where, "item": item,
		"what": disclosureWords(w, snap.Disclosing), "description": snap.Description}
	seller := state.open.Intent.PartyRole == dealRoleSeller
	ask.Question = cardQuestion(w, snap, vals, seller)
	// A seller's cancel on a sale's thread with a live acceptance records
	// that the buyer backed out: the user confirms that, not a cancellation
	// with a merchant.
	if snap.Action == "cancel" && state.saleThread() && state.buyerAccepted && !state.calledOff {
		ask.Question = w.Line("card.question.cancel.acceptance", vals)
	}
	// The order's pay check that also tells the seller something asks both in
	// one question (actionstate#4312).
	if paysAndTells(snap, "share_contact") && vals["amount"] != "" {
		key := "card.question.pay.telling"
		if item == "" {
			key += ".no_item"
		}
		ask.Question = w.Line(key, vals)
	}
	// A class that went to them before without the user's OK is said as
	// that, never as a first time.
	if q := unapprovedQuestion(w, r, snap, payee, where); q != "" {
		ask.Question = q
	}
	if r.Verdict == "deny" {
		// A deny takes no yes: it says what will not happen, and why it
		// stopped (u245: "will not do it and will not ask").
		ask.Question, ask.WhyKey = cardDenial(w, snap, vals, seller), "card.why.label_stopped"
	}
	broken, _ := brokenLimit(r.Rules, money, overCap)
	ask.Facts = cardFactsLine(w, state, snap, r, terms, money, limitMoney, sameCur, limit.mine, broken)
	if notes := comparisonNotes(r); len(notes) > 0 {
		ask.Facts = strings.TrimPrefix(ask.Facts+" · "+strings.Join(notes, " · "), " · ")
	}
	if to := r.Receiving; to != nil {
		ask.Facts = strings.TrimPrefix(ask.Facts+"\n"+receivingLine(w, to), "\n")
	}
	if n := state.shopReads; n > 0 {
		key := "card.facts.shop_reads"
		if n == 1 {
			key += ".one"
		}
		ask.Facts = strings.TrimPrefix(ask.Facts+"\n"+w.Line(key, cli.V{"n": strconv.Itoa(n)}), "\n")
	}
	ask.Terms = cardTermsLine(w, state, snap, r)
	askedOver := false
	if total, field := limitBound(terms, snap); total != nil {
		askedOver = askedException(state.intent.Asked, terms, *total, field)
	}
	var told []string
	if r.Recipient != nil {
		told = r.Recipient.First
	}
	// A share to the thread's buyer of something the acceptance releases
	// (a platform's or anyone else's is not its to release, and the public
	// pickup area needs none).
	acceptanceOld := isShare(snap.Action) && snap.DisclosingTo == "counterparty" && slices.ContainsFunc(snap.Disclosing, func(c string) bool { return c != "pickup_area" }) &&
		state.saleThread() && state.acceptanceOutsideHistory(state.historySince) && acceptanceRuleVerdict(r.Rules) != ""
	var ruleLines []string
	soldOnce, soldOnceAlone := oneBuyerVerdict(r.Rules)
	way := state.wayToPay()
	if snap.Recourse != nil {
		way = overlayRecourse(way, *snap.Recourse)
	}
	acceptanceRefused := acceptanceOld && acceptanceRuleVerdict(r.Rules) == "fail"
	// A rule the card already states in its own row is not said again.
	saidElsewhere := func(f dealRulesFinding) bool {
		check, _, _ := strings.Cut(f.Check, "/")
		return soldOnce && f.ID == oneCommitmentRule || acceptanceRefused && strings.HasSuffix(check, "release_on_acceptance")
	}
	denial := denialSentence(w, r.Rules, way.onItsRail().Rail, floor, money, saidElsewhere)
	stops := ""
	if acceptanceRefused {
		others := slices.DeleteFunc(denyingFindings(r.Rules), func(f dealRulesFinding) bool {
			check, _, _ := strings.Cut(f.Check, "/")
			// Nothing is said after the old acceptance, so every other
			// refusing rule is counted, the one-commitment rule too.
			return strings.HasSuffix(check, "release_on_acceptance")
		})
		stops = alsoStops(w, len(others))
	}
	paidHere, sameAt := paidInThisDeal(state, snap, currency, events)
	repeatHere := ""
	if sameAt != "" && repeatsSameAmount(r) {
		repeatHere = repeatHereLine(w, money(*snap.AmountMinor), sameAt)
	}
	ask.Why = cardWhy(w, r, snap, cardFacts{paidHere: paidHere, repeatHere: repeatHere, amountActedHere: actedInThisDeal(state, snap, currency, events), alsoStop: stops, denial: denial, denialFigure: denialFigure(r.Rules, floor, money, saidElsewhere), soldOnce: soldOnce, soldOnceAlone: soldOnceAlone, owed: &ruleLines, notAsked: notAskedWords(w, r, state, snap, terms), limitShown: limitShown(state, snap, r, terms, sameCur, broken), brokenLimit: broken, withinCap: withinCap(state, snap, r, sameCur, broken, limitMoney), limit: limit, floor: floor, picked: pickedWords(r, withoutTestPick(state, r.Picked), true), unnamed: pickedWords(r, withoutTestPick(state, r.Unattributed), false), told: disclosureWords(w, told), payee: payee, seller: seller, askedOver: askedOver, acceptanceOld: acceptanceOld, acceptanceRefused: acceptanceRefused})
	if len(ask.Why) == 0 && state.shopSaysTest && pickPausedOn(r, fieldTestPayment) {
		// Nothing else paused the check: the shop's word is then the reason too.
		ask.Why = []string{capitalized(w.Line("card.facts.test_payment", nil)) + "."}
	}
	// What the shop gave (a delivery date, a refund policy link) is on the card whether or not it paused
	// the check: beside the reasons when it is one, else as the good-to-know line.
	ask.GoodToKnow = cardGoodToKnow(w, r, strings.TrimSpace(state.intent.Asked.Item) != "")
	// What a business check could not compare comes first: it is never
	// dropped for another line. No other deal's card changes for it.
	if line := notComparedLine(w, r); state.business && line != "" {
		ask.GoodToKnow = line
	}
	// Said once, under good to know, never in the reasons. A line that ends in a link is followed by a
	// line break, not a period (a period would read as part of the link).
	extra := pickNoteList(w, r, withOfferValues(r.Picked, state), shopDomain(state, snap), false)
	if len(extra) > 0 {
		sep := " "
		if last := extra[len(extra)-1]; strings.HasPrefix(last, w.Line("card.pick.refund_policy", cli.V{"link": ""})) && !strings.Contains(last, "\n") {
			sep = "\n"
		}
		ask.GoodToKnow = strings.TrimSpace(strings.Join(extra, " ") + sep + ask.GoodToKnow)
	}
	if siteMoved == nil {
		siteMoved = nameFromElsewhere(state, snap, r, payee)
	}
	if siteMoved != nil {
		// What matters most is that this is not the website they ordered from: said with the reason
		// for the stop, ahead of the others (Sherlock, #2690).
		key := "card.who.moved." + siteMoved.kind
		if siteMoved.kind == "renamed" || siteMoved.kind == "elsewhere" {
			key = "card.who." + siteMoved.kind
		}
		moved := w.Line(key, cli.V{"old": siteMoved.oldName, "old_domain": siteMoved.oldDomain, "domain": siteMoved.newDomain, "name": siteMoved.name, "payee": payee})
		if moved != "" {
			// The line says the payee changed, so the plain line for that gives its place to the next
			// reason: a checkout the rules did not admit keeps saying so.
			changed := w.Line("card.why.payee_changed", nil)
			if siteMoved.otherPayee || (siteMoved.kind == "renamed" || siteMoved.kind == "elsewhere") && slices.ContainsFunc(r.Differences, contactChanged) {
				// A contact or a third payee changed too: the plain line stays for it.
				changed = ""
			}
			rest := slices.DeleteFunc(slices.Clone(ask.Why), func(why string) bool { return why == changed })
			if changed == "" && slices.ContainsFunc(r.Differences, func(d dealDifference) bool { return stopRules[d.Rule] && d.Rule != "payee_or_contact_changed" }) {
				// The line above already says the shop differs: a scam warning comes before the
				// plain line, which stays among the reasons that stop the payment.
				plain := w.Line("card.why.payee_changed", nil)
				if i := slices.Index(rest, plain); i >= 0 {
					rest = slices.Delete(rest, i, i+1)
					after := len(rest) - 1
					for j, why := range rest {
						if why == w.Line("card.why.credentials_requested", nil) || why == w.Line("card.why.pay_before_seeing", nil) {
							after = j
						}
					}
					rest = slices.Insert(rest, after+1, plain)
				}
			}
			ask.Why = append([]string{moved}, rest...)
			if len(ask.Why) > 2 {
				// The line about the site takes a place; the rules' own lines
				// are never the ones cut.
				kept := ask.Why[:2:2]
				for _, why := range ask.Why[2:] {
					if slices.Contains(ruleLines, why) {
						kept = append(kept, why)
					}
				}
				ask.Why = kept
			}
		}
	}
	// A line about the website or the new name already says who is paid, unless a third payee is.
	said := payee
	if siteMoved != nil && siteMoved.newPayee != "" {
		said = siteMoved.newPayee
	}
	sayWhatChanged(w, state, r, said, siteMoved != nil && !siteMoved.otherPayee, &ask)
	// An amount over the agreed total leads, with both figures; the general
	// line says it again unless another term changed.
	if line := overAgreedLine(r); line != "" {
		if !slices.ContainsFunc(r.Differences, func(d dealDifference) bool {
			return d.Rule == "terms_changed" && d.Field != "amount_minor" && d.Field != "authorized_max_minor"
		}) {
			changed := w.Line("card.why.terms_changed", nil)
			ask.Why = slices.DeleteFunc(ask.Why, func(why string) bool { return why == changed })
		}
		ask.Why = append([]string{line}, ask.Why...)
	}
	// A share before a payment is the first of two stops; the charge is not
	// known yet, so the line names none.
	if r.Verdict != "deny" && isShare(snap.Action) && slices.Contains(state.intent.Allowed, "pay") && !paid(events) {
		ask.Next = w.Line("card.next.pay", nil)
	}
	// What changed is the hold's own text: the card says it, and --summary
	// keeps the card (design section 8).
	for _, d := range r.Differences {
		if d.Rule == ruleAdmissionNotCovering || d.Rule == ruleSellerCommitUnchecked || d.Rule == ruleListedPaymentNone {
			ask.Next = d.Text
		}
	}
	// A card that takes no yes adopts no changed terms: it does not say a
	// yes would (#3091).
	if !slices.ContainsFunc(r.Options, func(o dealOption) bool { return o.ID == "proceed" }) {
		ask.Terms = ""
	}
	if heldOffSite(state, r) {
		key := "card.next.switch_site"
		if slices.ContainsFunc(r.Differences, func(d dealDifference) bool { return d.Rule == ruleAdmissionNotCovering }) {
			key = "card.next.new_order_site"
		}
		if snap.Action != "pay" {
			key += "_commit"
		}
		// After the rules' own advice when they hold it too: the switch is the way to a new offer.
		ask.Next = strings.TrimSpace(ask.Next + " " + w.Line(key, cli.V{"domain": shopDomain(state, snap)}))
	}
	// A changed receiving address is always said: a renamed shop's line does not stand for it.
	if to := r.Receiving; to != nil && to.Was != "" {
		if line := receivingChanged(w, to); !slices.Contains(ask.Why, line) {
			ask.Why = append([]string{line}, ask.Why...)
		}
	}
	// The warnings prepended above do not take its place.
	ask.Why = firstReason(ask.Why, repeatHere)
	// A payment that states no amount still names the order's.
	sayAccount(w, state, snap, r, payee, item, amount, &ask)
	saySellerTerms(sellerLines, sellerPaused, &ask)
	if state.leavesAccountOpen(snap, sealedPicks, strings.Join(append(slices.Clone(ask.Why), ask.Terms, ask.GoodToKnow), "\n")) {
		ask.Next = strings.TrimSpace(ask.Next + " " + w.Line("card.next.account_open", nil))
	}
	for _, o := range r.Options {
		ask.Options = append(ask.Options, cli.AskOption{Label: o.Label, Choice: o.ID})
	}
	return ask
}

// receivingLine is the address an x402 payment goes to, in full, on its own line.
func receivingLine(w cli.Wording, to *dealReceiving) string {
	key := "card.facts.receiving_address"
	if to.FirstTime {
		key += ".first"
	}
	return w.Line(key, cli.V{"address": to.Address})
}

func receivingChanged(w cli.Wording, to *dealReceiving) string {
	return w.Line("card.why.receiving_address_changed", cli.V{"shop": to.Shop, "was": to.Was, "now": to.Address})
}

// sayWhatChanged puts what changed in the place of the plain payee-or-contact line (#2805): the old
// and new payee, that the contact details changed, or both. With no old payee to name, or neither to
// say, the plain line stays.
func sayWhatChanged(w cli.Wording, state dealState, r dealCheckResult, payee string, payeeSaid bool, ask *cli.Ask) {
	i := slices.Index(ask.Why, w.Line("card.why.payee_changed", nil))
	// A share asks about who receives, which is not a change of payee.
	if i < 0 || isShare(r.Action) {
		return
	}
	old := cli.FirstNonEmpty(state.legFirst.Payee, state.legFirst.Name)
	var lines []string
	if to := r.Receiving; to != nil && to.Was != "" {
		lines = append(lines, receivingChanged(w, to))
		if slices.ContainsFunc(r.Differences, func(d dealDifference) bool { return d.Field == "name" && nameChanged(d) }) {
			lines = append(lines, w.Line("card.why.payee_was", cli.V{"old": state.legFirst.Name, "new": payee}))
		}
	} else if payeeSaid {
		// Only the contact details are left to say.
	} else if old != "" && payee != "" && !sameID("payee", old, payee) && slices.ContainsFunc(r.Differences, nameChanged) {
		lines = append(lines, w.Line("card.why.payee_was", cli.V{"old": old, "new": payee}))
	} else if slices.ContainsFunc(r.Differences, nameChanged) {
		return
	}
	if slices.ContainsFunc(r.Differences, contactChanged) {
		lines = append(lines, w.Line("card.why.contact_changed", nil))
	}
	if len(lines) == 0 {
		return
	}
	// The second line never takes another reason's place.
	if len(lines) == 2 && len(ask.Why) > 1 {
		lines = lines[:1]
	}
	// One line for one, or two for the only one: nothing is trimmed.
	ask.Why = slices.Replace(ask.Why, i, i+1, lines...)
}

// unapprovedQuestion is a share's question when a class in it went to the
// recipient before without the user's OK, or "". A yes shares every class
// the check names, so it names them all: the leaked ones, then those they
// already have and those new to them, each clause only when it has a class.
func unapprovedQuestion(w cli.Wording, r dealCheckResult, snap dealSnapshot, payee, where string) string {
	rc := r.Recipient
	if rc == nil || len(rc.Unapproved) == 0 || !isShare(snap.Action) {
		return ""
	}
	v := cli.V{"what": disclosureWords(w, rc.Unapproved), "payee": payee, "where": where}
	key := "card.question.share.unapproved_before"
	switch others := alsoShares(w, rc.Repeat, rc.First); {
	case others != "":
		key = "card.question.share.unapproved_also"
		if len(rc.Unapproved)+len(rc.Repeat)+len(rc.First) > 2 {
			key += ".all"
		}
		v["others"] = others
	case len(rc.Unapproved) > 1:
		key += ".several"
	}
	return w.Line(key, v)
}

// alsoShares names, beside classes that went without the user's OK, the
// other classes a telling gives: those they already have, then those new to
// them, each clause only when it has a class; "" when there are none.
func alsoShares(w cli.Wording, told, fresh []string) string {
	var others []string
	if len(told) > 0 {
		others = append(others, w.Line("card.question.share.also_told", cli.V{"told": disclosureWords(w, told)}))
	}
	if len(fresh) > 0 {
		others = append(others, w.Line("card.question.share.also_new", cli.V{"new": disclosureWords(w, fresh)}))
	}
	return strings.Join(others, ", and ")
}

func isShare(action string) bool { return action == "share_contact" || action == "share_credentials" }

func paid(events []sealedEvent) bool {
	return slices.ContainsFunc(events, func(se sealedEvent) bool {
		return se.Event.Kind == "act" && se.Event.Act != nil && se.Event.Act.Action == "pay"
	})
}

// sellerVariants puts, ahead of each key, its seller's wording ("<key>.seller"): the same action
// reads differently from the side that sells ("Accept the order from X", not "Confirm your order
// with X"). The side is the signer's role in the deal (the opening's party_role), never the profile.
func sellerVariants(keys []string, seller bool) []string {
	if !seller {
		return keys
	}
	out := make([]string, 0, 2*len(keys))
	for _, k := range keys {
		out = append(out, k+".seller")
	}
	return append(out, keys...)
}

// cardQuestion is the headline as a question: verb, what, to whom, why. seller is whether the
// signer sells in this deal.
func cardQuestion(w cli.Wording, snap dealSnapshot, v cli.V, seller bool) string {
	if rp := snap.Representing; snap.Action == representAction && rp != nil {
		key := "card.question.represent"
		if rp.AttributedTo == attributedToUser {
			key = "card.question.represent.attributed"
		}
		return w.Line(key, cli.V{"buyer": strings.TrimSpace(v["payee"]), "class": classWord(rp.Class), "text": rp.Text})
	}
	base := "card.question." + snap.Action
	var keys []string
	switch {
	case (snap.Action == "pay" || snap.Action == offerAction) && v["amount"] == "":
		keys = append(keys, base+".no_amount")
	case snap.Action == "share_contact" && v["what"] == "":
		keys = append(keys, base+".details")
	}
	if v["item"] == "" {
		keys = append(keys, base+".no_item")
	}
	for _, key := range sellerVariants(append(keys, base), seller) {
		if _, ok := w.Entries[key]; ok {
			return w.Line(key, v)
		}
	}
	return w.Line("card.question.other", v)
}

// disclosureWords are the classes a share gives, as a sentence lists them.
func disclosureWords(w cli.Wording, classes []string) string {
	words := make([]string, 0, len(classes))
	sorted := slices.Clone(classes)
	slices.SortStableFunc(sorted, func(a, b string) int { return classRank(a) - classRank(b) })
	for _, c := range slices.Compact(sorted) {
		if word := w.Line("class."+c, nil); word != "" {
			words = append(words, word)
		} else {
			words = append(words, classWord(c))
		}
	}
	return listWords(words, "and")
}

// amountWithParts is the amount with what it is made of (actionstate#3854):
// for one item, the price and the rest as tax and fees; for more, the
// quantity and unit price when quantity x price fits within the amount, else
// the amount alone, as it is when no quantity is stated.
func amountWithParts(w cli.Wording, amount int64, terms dealTerms, money func(int64) string) string {
	p, q := terms.PriceMinor, terms.Quantity
	switch {
	case p == nil:
	case q == 1 && amount > *p:
		return w.Line("card.facts.breakdown", cli.V{"base": money(*p), "extra": money(amount - *p)})
	case q > 1 && *p > 0 && *p <= amount/q:
		v := cli.V{"quantity": fmt.Sprint(q), "unit": money(*p), "total": money(amount)}
		if extra := amount - *p*q; extra > 0 {
			v["extra"] = money(extra)
			return w.Line("card.facts.units_extra", v)
		}
		return w.Line("card.facts.units", v)
	}
	return money(amount)
}

// notComparedWords names the agreed conditions this payment does not give.
func notComparedWords(r dealCheckResult) string {
	var names []string
	for _, d := range r.Differences {
		if d.Rule == ruleTermsNotCompared && d.Text != accountUnreadText && d.Text != askedAccountUnreadText {
			names = append(names, agreedWords(strings.TrimPrefix(d.Field, "conditions.")))
		}
	}
	return listWords(names, "and")
}

// cardFactsLine is the money line: the amount (with what it adds to the price),
// the rail, whether it comes back, and whether it is within the limit.
func cardFactsLine(w cli.Wording, state dealState, snap dealSnapshot, r dealCheckResult, terms dealTerms, money, limitMoney func(int64) string, sameCur, capMine bool, broken []limitSaid) string {
	amount := snap.AmountMinor
	if amount == nil && (snap.Action == "commit" || snap.Action == "pay") {
		// A commitment says its price.
		amount = terms.PriceMinor
	}
	if amount == nil {
		return ""
	}
	listedSaid := false
	parts := []string{amountWithParts(w, *amount, terms, money)}
	// What may be taken, when more than the charge: it is what a limit binds.
	if m := snap.AuthorizedMaxMinor; m != nil && *m > *amount && (state.intent.MaxTotalMinor == nil || !sameCur || *m != *state.intent.MaxTotalMinor) {
		// Said only when it is not the limit itself, said next.
		parts[0] = w.Line("card.facts.up_to", cli.V{"amount": parts[0], "max": money(*m)})
	}
	recourse := state.wayToPay()
	if snap.Recourse != nil {
		recourse = overlayRecourse(recourse, *snap.Recourse)
	}
	recourse = recourse.onItsRail()
	// Said as the shop's word, beside the rail the rules read: this device
	// cannot know it, and records no other payment (dealapi's holdToTest).
	if state.shopSaysTest {
		parts = append(parts, w.Line("card.facts.test_payment", nil))
	}
	// A sealed rail "simulated" says so in plain words: no money moves
	// (evidencebook#1686; u260, u321). x402 is named with what it is. A
	// missing rail says nothing, so it never reads as a real rail.
	// A test names no rail either: "no real money moves" is what matters.
	switch rail := normRail(recourse.Rail); {
	case rail == "", state.shopSaysTest:
	case rail == "simulated":
		parts = append(parts, w.Line("card.facts.simulated", nil))
	case rail == "x402":
		parts = append(parts, w.Line("card.facts.by.x402", nil))
	default:
		parts = append(parts, w.Line("card.facts.by", cli.V{"rail": railName(recourse.Rail)}))
	}
	// An agreed "refundable" the check did not restate is not said beside "I couldn't find out".
	if recourse.Refundable != nil && !(*recourse.Refundable && refundUnknown(r)) {
		key := "card.facts.not_refundable"
		if *recourse.Refundable {
			key = refundableKey(recourse.Rail, "card.facts.refundable")
		}
		parts = append(parts, w.Line(key, nil))
	}
	if m := state.intent.MaxTotalMinor; m != nil {
		// Over exactly when the check found it over (its over_limit
		// difference), so the facts and the reason never disagree. "Within"
		// is never said when a limit of the user's rules failed: the deal's
		// own cap is not the limit that asked.
		switch {
		case hasRule(r, "over_limit"):
			over := append([]limitSaid{{limitPhrase(limitMoney(*m), perOrderKind), capMine}}, broken...)
			key, values := "card.facts.over", limitValues(over)
			// A payment within the limit for an order whose listed total is over
			// it says which figure is over, or the sum reads as wrong.
			if total, _ := orderTotal(terms.PriceMinor, terms.Quantity); total != nil && *total > *m && *amount <= *m &&
				(snap.AuthorizedMaxMinor == nil || *snap.AuthorizedMaxMinor <= *m) {
				key, values["total"] = "card.facts.listed_over", money(*total)
				listedSaid = true
			}
			parts = append(parts, w.Line(key, values))
		case len(broken) > 0:
			parts = append(parts, w.Line("card.facts.over", limitValues(broken)))
		case !sameCur:
			// Not comparable by integer: neither within nor over is said.
		default:
			parts = append(parts, w.Line("card.facts.within", cli.V{"limit": limitPhrase(limitMoney(*m), perOrderKind)}))
		}
	} else if len(broken) > 0 {
		parts = append(parts, w.Line("card.facts.over", limitValues(broken)))
	}
	for _, d := range r.Differences {
		if d.Field == offerOwesField {
			text := d.Text
			// Not twice: the listed total is already said beside the limit.
			if _, owes, ok := strings.Cut(text, offerFactsSep); ok && listedSaid {
				text = owes
			}
			parts = append(parts, text)
		}
	}
	if r.Listed != nil {
		parts = append(parts, *r.Listed)
	}
	return strings.Join(slices.DeleteFunc(parts, func(s string) bool { return s == "" }), " · ")
}

// limitShown is whether cardFactsLine says the total is within or over a limit.
func limitShown(state dealState, snap dealSnapshot, r dealCheckResult, terms dealTerms, sameCur bool, broken []limitSaid) bool {
	if snap.AmountMinor == nil && (terms.PriceMinor == nil || snap.Action != "commit" && snap.Action != "pay") {
		return false // no facts line
	}
	return len(broken) > 0 || state.intent.MaxTotalMinor != nil && (sameCur || hasRule(r, "over_limit"))
}

// pickPausedOn reports whether the check paused on the pick of field.
func pickPausedOn(r dealCheckResult, field string) bool {
	return slices.ContainsFunc(r.Differences, func(d dealDifference) bool { return isPickRule(d.Rule) && d.Field == field })
}

// checkItemPrefix starts the difference of a paused item pick where nothing
// records what item was asked for (evidencebook#2837).
const checkItemPrefix = "Check the item: "

// uncheckedItem is that item, or "" when the check holds no such difference.
func uncheckedItem(r dealCheckResult) string {
	for _, d := range r.Differences {
		if isPickRule(d.Rule) && d.Field == "item" {
			if item, ok := strings.CutPrefix(d.Text, checkItemPrefix); ok {
				return item
			}
		}
	}
	return ""
}

// pickedWords are the agent's paused picks, as one phrase.
// A default (quantity 1, free shipping) is named only when it is the one
// pick the check paused on.
func pickedWords(r dealCheckResult, picks []dealcheck.MaterialityAttribute, provenance bool) string {
	var said, defaults []string
	for _, a := range picks {
		if !pickPausedOn(r, a.Field) || (a.Field == "item" && uncheckedItem(r) != "") || (provenance && provenanceSaid(picks, a.Field)) {
			continue
		}
		if isDefaultPick(a) {
			defaults = append(defaults, pickPhrase(a))
		} else {
			said = append(said, pickPhrase(a))
		}
	}
	if len(said) == 0 {
		said = defaults
	}
	return listWords(said, "and")
}

// The picks about a delivery date's source and the shop's refund policy are said in their own
// sentences, never as "I picked ..., which you didn't name": attributeProvenance still lists
// them (the plugin cannot check who set them, so no key is exempt by name), and whether they
// pause is the materiality predicate's, unchanged.
const (
	fieldDeliveryBy       = "conditions.delivery_by"
	fieldDeliveryDateFrom = "conditions.delivery_date_from"
	fieldDeliveryShopText = "conditions.delivery_date_shop_text"
	fieldRefundPolicy     = "conditions.refund_policy_url"
	fieldShopSKU          = "conditions." + shopSKUCondition
)

// provenanceSaid is whether pickNoteLines says the pick of field in its own sentence, so that the
// generic "I picked ..." leaves it out: the source of a delivery date is said only beside the date,
// and a source without a date stays in the generic words.
func provenanceSaid(picks []dealcheck.MaterialityAttribute, field string) bool {
	has := func(f string) bool {
		return slices.ContainsFunc(picks, func(a dealcheck.MaterialityAttribute) bool { return a.Field == f })
	}
	switch field {
	case fieldDeliveryBy, fieldRefundPolicy:
		return true
	case fieldDeliveryDateFrom, fieldDeliveryShopText:
		return has(fieldDeliveryBy)
	}
	return false
}

// shopTextMax is the most a text from outside (a shop's words for a date) can say on a card.
const shopTextMax = 120

// quotedShopText makes text that came from outside (a shop's or an agent's own words) safe to quote
// on a card: plain text on one line, with no control, format or bidi character, no newline, no
// quotation mark or markdown character of its own, at most shopTextMax characters including the
// ellipsis that marks a cut, set apart as an isolate so its direction cannot reorder the words around
// it. It is returned in quotation marks; "" when nothing is left.
func quotedShopText(raw string) string {
	var out []rune
	space := false
	for _, r := range raw {
		switch {
		case unicode.IsSpace(r):
			space = len(out) > 0
			continue
		case unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Zl, r) || unicode.Is(unicode.Zp, r):
			continue
		case strings.ContainsRune("\"\u201c\u201d\u201e\u201f\u2033\u00ab\u00bb\u2039\u203a", r):
			r = '\''
		case strings.ContainsRune("`*_[]<>\\|~#", r):
			continue
		}
		if space {
			out = append(out, ' ')
			space = false
		}
		out = append(out, r)
	}
	if len(out) > shopTextMax {
		out = append(out[:shopTextMax-1], '…')
	}
	if len(out) == 0 {
		return ""
	}
	return "\"\u2068" + string(out) + "\u2069\""
}

// readableDate says a delivery date for a person: month first, in UTC; a value that is not a time is
// quoted as plain text (quotedShopText).
// shopSaidDate is the shop's date or words as the card says them (Sherlock's ruling, 99cd758c): a full
// valid time stamp is its date as the stamp wrote it, without quotation marks and without conversion
// ("Jan 5, 2027" for an offset or no zone, "Jan 6, 2027 (UTC)" for a stamp ending in Z); the raw stamp
// stays in the record. Anything that is not a full time stamp is quoted as written.
func shopSaidDate(v string) string {
	v = strings.TrimSpace(v)
	if m := stampPattern.FindStringSubmatch(v); m != nil {
		layout := "2006-01-02T15:04:05"
		if m[1] != "" { // a zone: Z, or an offset of at most 23:59
			layout = time.RFC3339
			if m[2] != "Z" && m[2] != "z" {
				if h, _ := strconv.Atoi(m[2][1:3]); h > 23 {
					return quotedShopText(v)
				}
				if mi, _ := strconv.Atoi(m[2][4:6]); mi > 59 {
					return quotedShopText(v)
				}
			}
		}
		if t, err := time.Parse(layout, v); err == nil {
			if m[2] == "Z" {
				return t.Format("Jan 2, 2006") + " (UTC)"
			}
			return t.Format("Jan 2, 2006")
		}
	}
	return quotedShopText(v)
}

// stampPattern is a full time stamp as RFC 3339 writes it (two-digit fields, a capital T), with a zone
// or without one; the parser then checks the values. Go's own parser also takes one-digit hours and
// an offset of +24:00, which are no valid stamp.
var stampPattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?((Z|[+-]\d{2}:\d{2}))?$`)

func readableDate(v string) string {
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(v))
	if err != nil {
		return quotedShopText(v)
	}
	return t.UTC().Format("Jan 2, 2006")
}

// refundLink is a shop's refund policy link as the card shows it, and ok false when it is left out.
// Only an https address with a host, no user name, a valid port and plain ASCII, at most 200
// characters and no space, control or format character, is shown, in full and never as a label.
// offSite is whether its host is not the shop's own site (the payee's domain or one under it).
func refundLink(raw, shopSite string) (link string, offSite, ok bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 200 {
		return "", false, false
	}
	for _, r := range raw {
		if r > unicode.MaxASCII || unicode.IsSpace(r) || unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || strings.ContainsRune("\"<>`\\", r) {
			return "", false, false
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Opaque != "" {
		return "", false, false
	}
	if p := u.Port(); p != "" {
		if n, err := strconv.Atoi(p); err != nil || n < 1 || n > 65535 {
			return "", false, false
		}
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	return raw, !onShopSite(host, shopSite), true
}

// onShopSite is whether host is the shop's own site: its domain, or a host under it (case
// insensitive, a trailing dot ignored); the page uses the same rule.
func onShopSite(host, shopSite string) bool {
	site := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(shopSite)), ".")
	if site == "" {
		return false
	}
	return host == site || strings.HasSuffix(host, "."+site)
}

// withOfferValues adds, to picks, the shop's delivery date, its words for it and its refund policy link
// from the deal's own offer terms, when the check's picks do not carry them: the card shows them at
// display time from this device's values, and the check input need not (and a link naming the shop's
// own domain may not) carry them, because the record scan refuses a counterparty identifier.
func withOfferValues(picks []dealcheck.MaterialityAttribute, state dealState) []dealcheck.MaterialityAttribute {
	out := slices.Clone(picks)
	// The checker merges the offer's terms into the picks: when the check input names a different
	// delivery date than the offer, the offer's words for its own, older date are not the shop's words
	// for this one and are dropped.
	if offerBy := state.offerConditions["delivery_by"]; offerBy != "" {
		if i := slices.IndexFunc(out, func(a dealcheck.MaterialityAttribute) bool { return a.Field == fieldDeliveryBy }); i >= 0 && out[i].Value != offerBy {
			out = slices.DeleteFunc(out, func(a dealcheck.MaterialityAttribute) bool {
				return a.Field == fieldDeliveryShopText && a.Value == state.offerConditions["delivery_date_shop_text"]
			})
		}
	}
	checkNamesDate := slices.ContainsFunc(picks, func(a dealcheck.MaterialityAttribute) bool { return a.Field == fieldDeliveryBy })
	for _, f := range []string{fieldDeliveryBy, fieldDeliveryDateFrom, fieldDeliveryShopText, fieldRefundPolicy} {
		if slices.ContainsFunc(out, func(a dealcheck.MaterialityAttribute) bool { return a.Field == f }) {
			continue
		}
		key := strings.TrimPrefix(f, "conditions.")
		// The date and the shop's words for it come from one source: a date in the check input is
		// newer than the offer's, so the offer's words and source for an older date are not said.
		if (f == fieldDeliveryDateFrom || f == fieldDeliveryShopText) && checkNamesDate {
			continue
		}
		if f == fieldDeliveryBy && state.terms.Conditions["delivery_date_from"] == "" && state.offerConditions["delivery_date_from"] == "" {
			continue // an offer's date with no stated source is not said
		}
		v := state.terms.Conditions[key]
		if v == "" {
			v = state.offerConditions[key]
		}
		if v != "" {
			out = append(out, dealcheck.MaterialityAttribute{Field: f, Label: strings.ReplaceAll(key, "_", " "), Value: v})
		}
	}
	return out
}

// pickNoteLines say, from picks, the delivery date and the refund policy that paused the check (or
// that it names beside another pause), in words that claim nothing about the shop the plugin cannot
// see (the shop signs nothing, so who set delivery_date_from is the agent's word): "I noted that the
// shop said it would arrive by <the shop's text>." when the agent says the date is the shop's, "I
// found no delivery date from the shop. I set <date> as the date to check by." otherwise, and
// "The refund policy link I found: <link>" (Sherlock, Muse 3f003bb5, until they give final words),
// one note to an element.
func pickNoteList(w cli.Wording, r dealCheckResult, picks []dealcheck.MaterialityAttribute, shopSite string, onlyPaused bool) []string {
	var by, from, shopText, policy string
	var paused, policyPaused bool
	for _, a := range picks {
		switch a.Field {
		case fieldDeliveryBy:
			by, paused = a.Value, paused || pickPausedOn(r, a.Field)
		case fieldDeliveryDateFrom:
			from, paused = strings.ToLower(strings.TrimSpace(a.Value)), paused || pickPausedOn(r, a.Field)
		case fieldDeliveryShopText:
			shopText, paused = strings.TrimSpace(a.Value), paused || pickPausedOn(r, a.Field)
		case fieldRefundPolicy:
			policy, policyPaused = a.Value, pickPausedOn(r, a.Field)
		}
	}
	if !onlyPaused { // said beside the card whatever paused it: the person should read what the shop gave
		paused, policyPaused = true, true
	}
	var lines []string
	if by != "" && paused {
		if from == "shop" {
			// As the shop wrote it: its own text when the record keeps it, else the value as given.
			if said := cli.FirstNonEmpty(shopSaidDate(shopText), shopSaidDate(by)); said != "" {
				lines = append(lines, w.Line("card.pick.delivery_shop", cli.V{"date": said}))
			}
		} else if date := readableDate(by); date != "" {
			lines = append(lines, w.Line("card.pick.delivery_agent", cli.V{"date": date}))
		}
	}
	if link, off, ok := refundLink(policy, shopSite); ok && policyPaused {
		line := w.Line("card.pick.refund_policy", cli.V{"link": link})
		switch {
		case off && strings.TrimSpace(shopSite) != "":
			line += "\n" + w.Line("card.pick.link_off_site", cli.V{"site": strings.TrimSpace(shopSite)})
		case off:
			line += "\n" + w.Line("card.pick.site_unknown", nil)
		}
		lines = append(lines, line)
	}
	return slices.DeleteFunc(lines, func(s string) bool { return s == "" })
}

// pickPhrase names a pick for a person: its value, with the label that gives
// it meaning ("size small"), but never the generic "item" (evidencebook#953).
func pickPhrase(a dealcheck.MaterialityAttribute) string {
	switch {
	case a.Field == "item":
		return a.Value
	case a.Field == fieldShopSKU || a.Field == "conditions."+ucpItemCondition:
		return "item " + outsideValue(a) + " at the shop"
	case a.Field == fieldTestPayment && a.Value == "yes":
		return "a test payment"
	}
	return a.Label + " " + outsideValue(a)
}

// outsideValue is a pick's value for a sentence: a delivery text or a link comes from outside, so it is
// shown as plain quoted text, and a link that would not be shown on its own is left out.
func outsideValue(a dealcheck.MaterialityAttribute) string {
	switch a.Field {
	case fieldDeliveryBy, fieldDeliveryDateFrom, fieldDeliveryShopText, fieldShopSKU, "conditions." + ucpItemCondition:
		// An id is shown whole: a sign left out would name another item.
		if a.Field == fieldShopSKU && skuPattern.MatchString(a.Value) || a.Field == "conditions."+ucpItemCondition && ucpItemPattern.MatchString(a.Value) {
			return `"` + a.Value + `"`
		}
		if v := quotedShopText(a.Value); v != "" {
			return v
		}
		return "(not shown)"
	case fieldRefundPolicy:
		if link, _, ok := refundLink(a.Value, ""); ok {
			return link
		}
		return "(not shown)"
	}
	return a.Value
}

// notComparedLine names everything a check could not compare, "" when there
// is nothing.
func notComparedLine(w cli.Wording, r dealCheckResult) string {
	skipped := slices.DeleteFunc(slices.Clone(r.Unverified), func(u string) bool { return !isNotCompared(u) })
	if len(skipped) == 0 {
		return ""
	}
	return w.Line("card.good_to_know.unverified", cli.V{"claim": strings.Join(skipped, "; ")})
}

// cardGoodToKnow is at most one line: a choice the agent made that did not
// pause (never a default: quantity 1, free shipping), or else a claim the
// decision rests on that nobody checked.
func cardGoodToKnow(w cli.Wording, r dealCheckResult, itemAsked bool) string {
said:
	for i, picks := range [][]dealcheck.MaterialityAttribute{r.Picked, r.Unattributed} {
		key := []string{"card.good_to_know.picked", "card.good_to_know.unattributed"}[i]
		for _, a := range picks {
			if isDefaultPick(a) || pickPausedOn(r, a.Field) || (i == 0 && provenanceSaid(picks, a.Field)) {
				continue
			}
			// Where nothing records an item as asked, the card cannot say who
			// chose it, unless the user handed the agent the choice: the line is
			// dropped, not moved to the next pick (#2837).
			if a.Field == "item" && !itemAsked && !a.Delegated {
				break said
			}
			return w.Line(key, cli.V{"what": pickPhrase(a)})
		}
	}
	if len(r.Unverified) > 0 {
		return w.Line("card.good_to_know.unverified", cli.V{"claim": r.Unverified[0]})
	}
	return ""
}

// isDefaultPick is a pick nobody would call a choice: one of the item, or a
// free shipping or delivery option. Only those fields: "free shipping" in
// any other value (a size, an item) is still a pick.
func isDefaultPick(a dealcheck.MaterialityAttribute) bool {
	v := strings.ToLower(strings.TrimSpace(a.Value))
	switch a.Field {
	case "quantity":
		return v == "1"
	case "shipping", "conditions.shipping", "conditions.delivery":
		return strings.HasPrefix(v, "free")
	}
	return false
}

// labelOptions gives the check's options their button labels from the
// pack, before the check is sealed: verb and amount, "anyway" only when a
// limit or rule the user set is broken, and Hold.
func labelOptions(w cli.Wording, r *dealCheckResult, snap dealSnapshot, state dealState) {
	snap = state.withDue(snap, *r)
	amount := cardAmount(snap, state)
	// The button takes the unit of the card's facts line, which says the
	// amount beside the limit it is held against (#2868).
	if snap.AmountMinor != nil && strings.EqualFold(checkCurrency(state, snap), msatCurrency) &&
		marksNeedMsat(markedCheckCard(w, state, snap, *r, nil).Facts) {
		amount = bitcoinWordsInMsat(big.NewInt(*snap.AmountMinor))
	}
	violation := slices.ContainsFunc(r.Differences, func(d dealDifference) bool { return violationRules[d.Rule] })
	if _, ok := brokenLimit(r.Rules, func(v int64) string { return strconv.FormatInt(v, 10) }, false); ok {
		violation = true
	}
	for i, o := range r.Options {
		var label string
		switch o.ID {
		case "hold":
			label = w.Line("card.button.hold", nil)
			if r.Verdict == "deny" {
				// The one button of a deny acknowledges it.
				label = w.Line("card.button.ok", nil)
			}
		case "verify_contact":
			// The number from the leg's first contact, never the changed one.
			label = w.Line("card.button.verify_contact", cli.V{"phone": state.legFirst.Phone})
		case "proceed":
			key := "card.button." + snap.Action
			if snap.Action == "pay" && amount == "" {
				key += ".no_amount"
			}
			if violation {
				key += ".anyway"
			}
			label = w.Line(key, cli.V{"amount": amount})
			// Never a bare "Pay {amount}" to an account that is not the agreed one.
			if a, ok := state.cardAccount(snap, *r); ok && amount != "" {
				switch {
				case a.none:
					label = w.Line("card.button.pay.account", cli.V{"amount": amount, "now": a.was})
				case a.change == accountOtherEnding, a.unconfirmed:
					label = w.Line("card.button.pay.account", cli.V{"amount": amount, "now": a.now})
				default:
					label = w.Line("card.button.pay.account.this", cli.V{"amount": amount})
				}
			}
			if state.open.Intent.PartyRole == dealRoleSeller {
				if seller := w.Line(key+".seller", cli.V{"amount": amount}); seller != "" {
					label = seller
				}
			}
		}
		if label == "" {
			label = o.ID
		}
		r.Options[i].Label = label
	}
}

// promisedPay is, on a pay check, whether an earlier card said the user
// would be asked again before paying (a share that was step 1 of 2) and no
// pay has happened since: the pay is then asked even when its check passes.
func promisedPay(events []sealedEvent, state dealState, snap dealSnapshot) bool {
	if snap.Action != "pay" || paid(events) || !slices.Contains(state.intent.Allowed, "pay") {
		return false
	}
	return promiseOwed(events)
}

// promiseOwed is whether a share card promised to ask again before paying and
// no yes has kept that promise.
func promiseOwed(events []sealedEvent) bool {
	// A promise is kept once the user answered its pause with a yes; a Hold
	// leaves it standing. That yes keeps the promises made before its check:
	// a share card that promises after it is owed a new ask (actionstate#4318).
	// In typed records only the user's own answer is a yes to an ask.
	typed := dealRecordSet(dealEvent{}, events) == recordsTyped
	promisedChecks, kept := map[string]int{}, -1
	for i, se := range events {
		// Any pay check that paused asked before paying, whatever its reason.
		if c := se.Event.Check; se.Event.Kind == "check" && c != nil && c.Action == "pay" && c.Verdict == "pause" {
			promisedChecks[se.CapsuleID] = i
		}
		if a := se.Event.Approval; a != nil && a.Proceed && a.Reason == "" && (!typed || a.Approver == "user") {
			if at, ok := promisedChecks[a.Check]; ok {
				if _, no := laterNo(events, a.Check); !no {
					kept = max(kept, at)
				}
			}
		}
	}
	return promisedAfter(events, kept)
}

// promiseUnasked is whether the pay check at step ci cannot stand for a
// promised ask: a share card promised one after it, or one was already owed
// when it was made and it did not ask (a check sealed by an older build).
func promiseUnasked(events []sealedEvent, ci int) bool {
	if promisedAfter(events, ci) {
		return true
	}
	// Owed then as promisedPay has it: nothing paid, and paying still asked for.
	before := events[:ci]
	// A check that paused asks before paying itself.
	if paid(before) || !promiseOwed(before) || events[ci].Event.Check.Verdict == "pause" {
		return false
	}
	then, err := foldDeal(before)
	return err != nil || slices.Contains(then.intent.Allowed, "pay")
}

// promisedAfter is whether a share card after step `after` promised to ask
// again before paying: a check older than such a card cannot have asked it,
// whatever was answered since.
func promisedAfter(events []sealedEvent, after int) bool {
	// The promise is the one a share card made: paused (a deny makes none),
	// with nothing paid yet, in a deal that then allowed paying.
	for i, se := range events {
		c := se.Event.Check
		if i <= after || se.Event.Kind != "check" || c == nil || !isShare(c.Action) || c.Verdict != "pause" || paid(events[:i]) || payHalf(events, i) >= 0 {
			continue
		}
		if then, err := foldDeal(events[:i+1]); err == nil && slices.Contains(then.intent.Allowed, "pay") {
			return true
		}
	}
	return false
}

// cardAmount is the amount a check is about, in the deal's currency.
func cardAmount(snap dealSnapshot, state dealState) string {
	if snap.AmountMinor == nil {
		return ""
	}
	return spokenMoney(*snap.AmountMinor, checkCurrency(state, snap))
}

// listWords joins words as a sentence does: "a", "a and b", "a, b and c".
func listWords(words []string, conj string) string {
	if len(words) < 2 {
		return strings.Join(words, "")
	}
	return strings.Join(words[:len(words)-1], ", ") + " " + conj + " " + words[len(words)-1]
}

// spokenClassOrder is the order a sentence lists what is shared in: who you
// are, how to reach you, where you are, then the rest.
var spokenClassOrder = []string{"name", "email", "phone", "home_address", "address", "pickup_location", "pickup_area", "other_contact", "credential", "verification_code", "payment_card", "id_document"}

func classRank(c string) int {
	if i := slices.Index(spokenClassOrder, c); i >= 0 {
		return i
	}
	return len(spokenClassOrder)
}

// firstPayeeFailed reports the rules' own finding that this is a first payment to the payee (the
// counterparty_seen_before check failed: "no earlier payment to this merchant from this profile", r02 and r06 of the
// everyday rules). The card says it as a first dealing even when the deal memory already knows the seller, as a deal
// agreed with nothing paid yet (evidencebook#1857, Run 14 of the ARD demo).
func firstPayeeFailed(r dealCheckResult) bool {
	return r.Rules != nil && slices.ContainsFunc(r.Rules.Findings, func(f dealRulesFinding) bool {
		return strings.HasPrefix(f.Check, "counterparty_seen_before/") && f.Verdict == "fail"
	})
}

// firstPaymentFromProfile is whether the failed counterparty_seen_before finding looked for the merchant across
// the whole profile ("from this profile", engine/go/guard/report.go profileMerchant) and not only in this deal.
func firstPaymentFromProfile(r dealCheckResult) bool {
	return r.Rules != nil && slices.ContainsFunc(r.Rules.Findings, func(f dealRulesFinding) bool {
		return strings.HasPrefix(f.Check, "counterparty_seen_before/") && f.Verdict == "fail" && strings.HasSuffix(f.Reason, "from this profile")
	})
}

// repeatInAnotherDeal is whether a dedupe finding failed on an act of another
// deal, in the reason capsule-engine gives only then (engine/go/guard/external
// shortReason). It compares the kind of step and the amount spent, never the
// item or the price of a sale, so the card says only that it can't tell.
// The other act may have gone through without the person being asked.
func repeatInAnotherDeal(r dealCheckResult) bool {
	return r.Rules != nil && slices.ContainsFunc(r.Rules.Findings, func(f dealRulesFinding) bool {
		return strings.HasPrefix(f.Check, "dedupe/") && f.Verdict == "fail" && strings.Contains(f.Reason, "in another deal")
	})
}

func hasRule(r dealCheckResult, rule string) bool {
	return slices.ContainsFunc(r.Differences, func(d dealDifference) bool { return d.Rule == rule })
}

// cardDenial is what a deny says will not happen.
func cardDenial(w cli.Wording, snap dealSnapshot, v cli.V, seller bool) string {
	if rp := snap.Representing; snap.Action == representAction && rp != nil {
		return w.Line("card.deny.represent", cli.V{"buyer": strings.TrimSpace(v["payee"])})
	}
	base := "card.deny." + snap.Action
	var keys []string
	switch {
	case snap.Action == "pay" && v["amount"] == "":
		keys = append(keys, base+".no_amount")
	case snap.Action == "share_contact" && v["what"] == "":
		keys = append(keys, base+".details")
	}
	for _, key := range sellerVariants(append(keys, base), seller) {
		if _, ok := w.Entries[key]; ok {
			return w.Line(key, v)
		}
	}
	return w.Line("card.deny.other", v)
}

// refundableKey is the line that says a payment is refundable: on a rail that
// cannot be reversed it can only be the seller's promise, and says so
// (Sherlock on evidencebook#2959).
func refundableKey(rail, plain string) string {
	if railsWithoutRecourse[normRail(rail)] {
		return "card.facts.refundable.seller"
	}
	return plain
}

// ruleLimitFailed is whether a spending limit of the user's rules was exceeded:
// beside the deal's cap, the line that says it has then named their rule.
func ruleLimitFailed(r dealCheckResult) bool {
	return r.Rules != nil && slices.ContainsFunc(r.Rules.Findings, func(f dealRulesFinding) bool {
		_, _, _, over := exceededLimit(f)
		return over
	})
}

// packDefaultLimit reports whether a finding is the engine's caps check on a
// limit the person never set: the engine's reason, without the " you set" it
// ends a person's limit with (guard/external). Any other wording cannot tell.
func packDefaultLimit(f dealRulesFinding) bool {
	if personSet(f) {
		return false
	}
	return f.Reason == "the amount is over the per-purchase limit" || f.Reason == "the authorised maximum is over the per-purchase limit" ||
		strings.HasPrefix(f.Reason, "the ") && strings.HasSuffix(f.Reason, " limit") && strings.Contains(f.Reason, " total with this purchase is over the ")
}

// denialKeys are the sentences of the checks that can refuse, by the check a
// finding names (actionstate#3897). A check not listed is named by its
// rule's id.
var denialKeys = map[string]string{
	"dedupe": "repeat", "counterparty_list": "list", "credential_pattern": "secret", "promise_never": "statement",
	"rate_cap": "rate", "release_on_acceptance": "release", "single_commitment": "one_sale", "verify_before_dispatch": "mandate",
	"caps": "limit", "price_floor": "floor", "task_authority": "not_asked", "destination_rail": "rail",
	"counterparty_identity_change": "account", "refundability": "refund", "counterparty_seen_before": "unseen", "recipient_seen_before": "unseen",
}

// denyingFindings are the findings that refused, one per rule, as
// rulesDifferences marks them: a rule that only asks or could not be checked
// is never one.
func denyingFindings(r *dealRules) []dealRulesFinding {
	if r == nil || r.Status != "evaluated" || r.Verdict != "deny" {
		return nil
	}
	failing := 0
	for _, f := range r.Findings {
		if !isDeclaredRule(f) && !recordedOnly(r, f) && f.Verdict == "fail" {
			failing++
		}
	}
	var out []dealRulesFinding
	seen := map[string]bool{}
	for _, f := range r.Findings {
		if isDeclaredRule(f) || recordedOnly(r, f) || f.Verdict != "fail" ||
			!(f.Disposition == "deny" || f.Disposition == "" && failing == 1) {
			continue
		}
		if id, _, _ := strings.Cut(f.ID, "#"); !seen[id] {
			seen[id], out = true, append(out, f)
		}
	}
	return out
}

// denialSentence says which rule refused, "" when none is marked as having
// done so, or for the person's own terms pack, whose rows are said in the
// pack's words.
// alsoStops counts the further refusing rules, "" for none.
func alsoStops(w cli.Wording, more int) string {
	switch {
	case more <= 0:
		return ""
	case more == 1:
		return w.Line("card.why.rules_deny.one_more", nil)
	}
	n := strconv.Itoa(more)
	if words := []string{"Two", "Three", "Four", "Five"}; more-2 < len(words) {
		n = words[more-2]
	}
	return w.Line("card.why.rules_deny.more", cli.V{"count": n})
}

// oldAcceptance is the old-acceptance refusal, with the count of the other
// rules that refuse too, so clearing it is not read as enough.
func oldAcceptance(w cli.Wording, f cardFacts) string {
	line := w.Line("card.why.rules_deny.acceptance_too_old", cli.V{"days": strconv.Itoa(cli.RulesHistoryDays)})
	if line != "" && f.alsoStop != "" {
		line += ". " + f.alsoStop
	}
	return line
}

// figureSaid drops the limits whose amount the refusing rule's own sentence
// states.
func figureSaid(limits []limitSaid, figure string) []limitSaid {
	if figure == "" {
		return limits
	}
	return slices.DeleteFunc(slices.Clone(limits), func(l limitSaid) bool { return strings.HasPrefix(l.phrase, figure+" ") })
}

// denialFigure is the amount denialSentence states, "" for none.
func denialFigure(r *dealRules, floor string, money func(int64) string, saidElsewhere func(dealRulesFinding) bool) string {
	denying := slices.DeleteFunc(denyingFindings(r), saidElsewhere)
	if len(denying) == 0 || r.Kind == "deal" {
		return ""
	}
	switch check, _, _ := strings.Cut(denying[0].Check, "/"); denialKeys[check] {
	case "floor":
		return floor
	case "limit":
		var limit int64
		if _, period, _ := strings.Cut(denying[0].ID, "#"); period != "" && json.Unmarshal(denying[0].Limit, &limit) == nil {
			return money(limit)
		}
	}
	return ""
}

func denialSentence(w cli.Wording, r *dealRules, rail, floor string, money func(int64) string, saidElsewhere func(dealRulesFinding) bool) string {
	denying := slices.DeleteFunc(denyingFindings(r), saidElsewhere)
	if len(denying) == 0 || r.Kind == "deal" {
		return ""
	}
	f := denying[0]
	check, _, _ := strings.Cut(f.Check, "/")
	name, v := denialKeys[check], cli.V{}
	switch name {
	case "":
		id, _, _ := strings.Cut(f.ID, "#")
		name, v["rule"] = "rule", checkerLine(id, packWordMax)
	case "limit":
		var limit int64
		_, period, _ := strings.Cut(f.ID, "#")
		if json.Unmarshal(f.Limit, &limit) != nil {
			break
		}
		v["limit"] = money(limit)
		switch days, ok := strings.CutSuffix(period, "d"); {
		case period == "per_purchase":
			name = "limit_purchase"
		case period == "7d":
			name = "limit_week"
		case period == "1d":
			name = "limit_day"
		case ok:
			name, v["days"] = "limit_days", days
		}
		if name != "limit" && packDefaultLimit(f) {
			name += "_default"
		}
	case "floor":
		if floor != "" {
			name, v["floor"] = "floor_at", floor
		}
	case "rail":
		if rail != "" {
			name, v["rail"] = "rail_by", railName(rail)
		}
	case "release":
		switch {
		case strings.Contains(f.Reason, "is never shared"):
			name = "release_never"
		case strings.Contains(f.Reason, "names no class of data"):
			name = "release_unnamed"
		}
	case "unseen":
		if strings.Contains(f.Reason, "names no target") || strings.Contains(f.Reason, "no payee named") || strings.Contains(f.Reason, "no recipient named") {
			name = "unnamed"
		}
	}
	said := w.Line("card.why.rules_deny."+name, v)
	more := alsoStops(w, len(denying)-1)
	if said == "" || more == "" {
		return said
	}
	return said + ". " + more
}
