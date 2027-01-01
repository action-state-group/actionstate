package guard

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/action-state-group/actionstate/engine/go/canon"
	"github.com/action-state-group/actionstate/engine/go/internal/pyrepr"
)

func strOrNull(s *string) canon.Value {
	if s == nil {
		return canon.Null()
	}
	return canon.Str(*s)
}

// equivalenceKeyForAction is dedupe.py equivalence_key_for_action: the
// caller's equivalence_key as the digest a decision seals
// (sealedEquivalenceKey), else the digest of the default formula.
func equivalenceKeyForAction(a Action) (string, error) {
	if a.EquivalenceKey != nil {
		return sealedEquivalenceKey(*a.EquivalenceKey)
	}
	if a.EquivalenceKeyDigest != nil {
		return *a.EquivalenceKeyDigest, nil
	}
	if a.TaxonomyVersion != nil && (a.ReturnedMinor != nil || a.ReversesRef != nil) {
		return refundKey(a.Operator, a.Developer, a.ActionClass, a.Target, a.ReturnedMinor, a.ReversesRef)
	}
	if a.TaxonomyVersion != nil {
		amount, _ := a.engineAmount()
		return actKey(a.Operator, a.Developer, a.ActionClass, a.Target, amount)
	}
	return canon.Digest(canon.Obj(
		canon.M("operator", canon.Str(a.Operator)),
		canon.M("developer", canon.Str(a.Developer)),
		canon.M("action_type", canon.Str(a.ActionType)),
		canon.M("verb", canon.Str(a.Verb)),
		canon.M("target", strOrNull(a.Target)),
	))
}

// sealedEquivalenceKey is action.py sealed_equivalence_key (capsule-engine
// #134): json_digest of the caller's key, what a decision seals as
// asg_payload.equivalence_key_digest and dedupe compares, never the raw key.
func sealedEquivalenceKey(key string) (string, error) {
	return canon.Digest(canon.Str(key))
}

// equivalenceKeyForRecord is dedupe.py equivalence_key_for_capsule: the
// sealed digest of the caller's key when the capsule carries one (#134),
// else the default formula over its own fields. A record sealed before the
// digest existed is keyed by the formula.
func equivalenceKeyForRecord(r Record) (string, error) {
	if r.EquivalenceKeyDigest != nil {
		return *r.EquivalenceKeyDigest, nil
	}
	if r.TaxonomyVersion != nil && (r.ReturnedMinor != nil || r.ReversesRef != nil) {
		return refundKey(r.Operator, r.Developer, r.ActionClass, r.Target, r.ReturnedMinor, r.ReversesRef)
	}
	if r.TaxonomyVersion != nil {
		return actKey(r.Operator, r.Developer, r.ActionClass, r.Target, r.keyAmount())
	}
	return canon.Digest(canon.Obj(
		canon.M("operator", canon.Str(r.Operator)),
		canon.M("developer", canon.Str(r.Developer)),
		canon.M("action_type", canon.Str(r.ActionType)),
		canon.M("verb", canon.Str(verbOf(r.ActionID))),
		canon.M("target", strOrNull(r.Target)),
	))
}

// keyAmount is the amount dedupe keys r on: the amount the engine's action
// carries. A history act's is the spend its deal bridge takes
// (_bridge_deal_check: spend_minor, 0 when the money moved in, none when
// unread), which is what the engine's history ledger writes as the act's
// amount_minor (live_history.py), so it keys like the check it repeats
// (engineAmount); never the body's amount_minor, which on a sale is the
// price. Any other record's sealed amount_minor is already the engine's.
func (r Record) keyAmount() *int64 {
	if r.live != "" {
		return r.SpendMinor
	}
	return r.AmountMinor
}

// actKey is dedupe.py _act_key for an act stated against a pinned taxonomy
// (capsule-engine f334dd5): operator, developer, the act's action_class, its
// target and its amount (the amount the engine's action carries: on a deal
// record, the spend its bridge takes). The record that states it never
// enters the key, neither its action_type nor its action_id.
func actKey(operator, developer string, class, target *string, amount *int64) (string, error) {
	amountValue := canon.Null()
	if amount != nil {
		amountValue = canon.Int(*amount)
	}
	return canon.Digest(canon.Obj(
		canon.M("operator", canon.Str(operator)),
		canon.M("developer", canon.Str(developer)),
		canon.M("action_class", strOrNull(class)),
		canon.M("target", strOrNull(target)),
		canon.M("amount_minor", amountValue),
	))
}

// refundKey is dedupe.py _act_key for an act that moves money in
// (returned_minor or reverses_ref set; capsule-engine #108): keyed on the
// amount it returns and the act it reverses in place of the amount, so two
// refunds of different amounts never collide, and the same refund of the
// same act does.
func refundKey(operator, developer string, class, target *string, returned *int64, reverses *string) (string, error) {
	return canon.Digest(canon.Obj(
		canon.M("operator", canon.Str(operator)),
		canon.M("developer", canon.Str(developer)),
		canon.M("action_class", strOrNull(class)),
		canon.M("target", strOrNull(target)),
		canon.M("returned_minor", intOrNull(returned)),
		canon.M("reverses_ref", strOrNull(reverses)),
	))
}

func intOrNull(n *int64) canon.Value {
	if n == nil {
		return canon.Null()
	}
	return canon.Int(*n)
}

// anotherDealReason is dedupe.py _ANOTHER_DEAL_REASON (capsule-engine #111):
// it names nothing from the earlier act, which may be with another
// counterparty.
const anotherDealReason = "the same act was taken in another deal inside the window: confirm it is not a duplicate"

// inAnotherDeal is dedupe.py _in_another_deal: both state a deal, and they
// differ. Unstated on either side, nothing shows the deals differ.
func inAnotherDeal(a Action, r Record) bool {
	return a.DealID != nil && r.DealID != nil && *a.DealID != *r.DealID
}

// checkDedupe: exact-match equivalence over records of the same action_type
// whose timestamp is at or after (timestamp - window_days); the first match
// in log order fails (dedupe.py:58-83, engine.py window: since is an
// inclusive instant and an unparseable timestamp is left out). It asks the
// history for the records of a's action_type (of every action_type when a's
// taxonomy is pinned) since the window's start.
func (e *Engine) checkDedupe(a Action, h *historyReader, at time.Time) (c Constraint, err error) {
	const id, method = "dedupe", "exact_match_index_v0"
	// The key's fields (or the caller's override alone), and the timestamp
	// the window is anchored on.
	rd := []string{"equivalence_key", "timestamp"}
	if a.EquivalenceKey == nil {
		rd = append(rd, "operator", "developer", "action_type", "verb", "target")
	}
	defer func() { c.reads = rd }()
	// dedupe.py check_dedupe (#107): a record that states no act is not
	// deduped and never matches.
	if a.statesNoAct {
		rd = nil
		return outOfScope(id, method), nil
	}
	if rp := e.repeats; rp != nil && slices.Contains(rp.ActionClasses, a.class()) && a.Target != nil {
		if amount, _ := a.engineAmount(); amount != nil {
			rd = append(rd, "action_class", "target", "amount_minor", "currency")
			return e.checkRepeatPayment(a, h, at, *amount)
		}
	}
	key, err := equivalenceKeyForAction(a)
	if err != nil {
		return Constraint{}, err
	}
	if a.ReturnedMinor != nil || a.ReversesRef != nil {
		rd = append(rd, "returned_minor", "reverses_ref")
	}
	since := at.AddDate(0, 0, -e.dedupeWindowDays)
	q := Query{Since: since}
	if a.TaxonomyVersion == nil {
		q.Where = map[string]string{FieldActionType: a.ActionType}
	}
	// dedupe/1.1.0 reads a history time as Python does, for every class;
	// 1.0.0 keeps RFC 3339 only.
	readTime := parseInstant
	if e.repeats != nil {
		readTime, q.Since = historyInstant, time.Time{}
	}
	ledger := h.find(q)
	var other *Record
	// dedupe.py check_dedupe (f334dd5): an act stated against a pinned
	// taxonomy is matched across every action_type (a deal check is fyi, the
	// act it carries may be recorded as decide); any other action only
	// against its own.
	for _, r := range ledger {
		// An unchecked act was never authorized: it is never the earlier
		// act a repeat duplicates (ruling (a)). The engine never
		// holds one in its ledger (the replay gives it no decision).
		if r.Unchecked {
			continue
		}
		// A statement is never an act: a live one is not counts_as_act
		// (history_state.py), and a replay's names no act a key can match.
		if r.Stated != nil {
			continue
		}
		if a.TaxonomyVersion == nil && r.ActionType != a.ActionType {
			continue
		}
		ts, err := readTime(r.Timestamp)
		if err != nil || ts.Before(since) {
			continue
		}
		rk, err := equivalenceKeyForRecord(r)
		if err != nil {
			return Constraint{}, err
		}
		if rk != key {
			continue
		}
		// dedupe.py check_dedupe (#111): a match in the same deal (or with a
		// deal unstated on either side) is a double commit and fails at
		// once; a match in another deal is kept, and any same-deal match in
		// the window wins over it.
		if !inAnotherDeal(a, r) {
			if a.DealID != nil || r.DealID != nil {
				rd = append(rd, "deal_id")
			}
			c := decided(id, method, Fail, canon.Obj(canon.M("equivalence_key", canon.Str(key)), canon.M("matched_capsule_id", canon.Str(r.CapsuleID))))
			c.matched = r.CapsuleID
			return c, nil
		}
		if other == nil {
			other = &r
		}
	}
	if other != nil {
		rd = append(rd, "deal_id")
		return anotherDeal(key, *other), nil
	}
	return decided(id, method, Pass, canon.Obj(canon.M("equivalence_key", canon.Str(key)))), nil
}

// repeatConfig is dedupe/1.1.0's repeats block (dedupe.v1.1.yaml).
type repeatConfig struct {
	ActionClasses []string       `yaml:"action_classes" json:"action_classes"`
	PeriodDays    map[string]int `yaml:"period_days" json:"period_days"`
	EarlyDays     int            `yaml:"early_days" json:"early_days"`
	// ListedTwice is dedupe/1.2.0's: "ask" for a payment of an amount the
	// offer lists twice or more.
	ListedTwice string `yaml:"listed_twice" json:"listed_twice"`
}

// listedTwiceReason is dedupe.py _LISTED_TWICE_REASON.
const listedTwiceReason = "the offer lists this amount more than once: confirm which payment this is"

// repeatReason is dedupe.py _REPEAT_REASON.
const repeatReason = "a payment of the same amount to the same payee was recorded inside the window: confirm it is wanted"

// checkRepeatPayment is dedupe.py _check_repeat_payment: the same payee,
// amount, currency and kind by the same agent asks, whatever key it carries,
// unless the latest such act declared a repeat that is due. The same key
// again is the same payment sent again, judged as dedupe/1.0.0 judges it.
func (e *Engine) checkRepeatPayment(a Action, h *historyReader, at time.Time, amount int64) (Constraint, error) {
	const id, method = "dedupe", "exact_match_index_v0"
	key, err := equivalenceKeyForAction(a)
	if err != nil {
		return Constraint{}, err
	}
	// Nothing tells a retried payment from the next one listed, so the person
	// is asked, whatever the history holds (actionstate#3898).
	if e.repeats.ListedTwice == "ask" && a.listedTwice(amount) {
		c := decided(id, method, Fail, canon.Obj(canon.M("equivalence_key", canon.Str(key)),
			canon.M("repeat", canon.Str("listed_twice"))))
		c.asksApprover, c.failNote = true, listedTwiceReason
		return c, nil
	}
	keyed := a.EquivalenceKey != nil || a.EquivalenceKeyDigest != nil
	var otherKeyed, latest *Record
	var latestAt time.Time
	since := at.AddDate(0, 0, -e.dedupeWindowDays)
	// Unbounded: the history's own Since filter reads only RFC 3339.
	for _, r := range h.find(Query{}) {
		ts, err := historyInstant(r.Timestamp)
		if r.Unchecked || r.Stated != nil || err != nil || ts.Before(since) || ts.After(at) {
			continue
		}
		// The same key as 1.0.0 matches it: under no pinned taxonomy, only
		// among records of the action's own type.
		sameType := a.TaxonomyVersion != nil || r.ActionType == a.ActionType
		if keyed && sameType && r.EquivalenceKeyDigest != nil && *r.EquivalenceKeyDigest == key {
			if !inAnotherDeal(a, r) {
				c := decided(id, method, Fail, canon.Obj(canon.M("equivalence_key", canon.Str(key)), canon.M("matched_capsule_id", canon.Str(r.CapsuleID))))
				c.matched = r.CapsuleID
				return c, nil
			}
			if otherKeyed == nil {
				otherKeyed = &r
			}
			continue
		}
		paid := r.keyAmount()
		if r.Operator != a.Operator || r.Developer != a.Developer || stated(r.ActionClass) != a.class() ||
			stated(r.Target) != *a.Target || paid == nil || *paid != amount || stated(r.Currency) != stated(a.Currency) {
			continue
		}
		if latest == nil || !ts.Before(latestAt) {
			latest, latestAt = &r, ts
		}
	}
	if otherKeyed != nil {
		return anotherDeal(key, *otherKeyed), nil
	}
	if latest == nil {
		return decided(id, method, Pass, canon.Obj(canon.M("equivalence_key", canon.Str(key)))), nil
	}
	days, declared := e.repeats.PeriodDays[stated(latest.Recurrence)]
	if declared && at.Sub(latestAt) >= time.Duration(days-e.repeats.EarlyDays)*24*time.Hour {
		return decided(id, method, Pass, canon.Obj(canon.M("equivalence_key", canon.Str(key)),
			canon.M("declared_repeat_of", canon.Str(latest.CapsuleID)))), nil
	}
	c := decided(id, method, Fail, canon.Obj(canon.M("equivalence_key", canon.Str(key)),
		canon.M("repeat", canon.Str("same_payee_amount")), canon.M("matched_capsule_id", canon.Str(latest.CapsuleID))))
	c.matched, c.asksApprover, c.failNote = latest.CapsuleID, true, repeatReason
	return c, nil
}

// anotherDeal is dedupe.py _repeat_in_another_deal: an approver may confirm
// it is not a duplicate. The earlier act's capsule id, amount, currency and
// time are evidence only, never in the reason.
func anotherDeal(key string, other Record) Constraint {
	c := decided("dedupe", "exact_match_index_v0", Fail, canon.Obj(
		canon.M("equivalence_key", canon.Str(key)),
		canon.M("repeat", canon.Str("other_deal")),
		canon.M("matched_capsule_id", canon.Str(other.CapsuleID)),
		canon.M("matched_amount_minor", intOrNull(other.keyAmount())),
		canon.M("matched_currency", strOrNull(other.Currency)),
		canon.M("matched_at", canon.Str(other.Timestamp)),
	))
	c.matched, c.asksApprover, c.failNote = other.CapsuleID, true, anotherDealReason
	return c
}

// strValue is s's string, or "" when it is unstated.
func stated(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// checkCaps is caps/3.0.0 (capsule-engine guards/checks/caps.py at 2521ee6):
// a class with no window limit is out of scope; an in-scope action with no
// amount_minor is a population-a n/a. Otherwise weekly_spend is the caps
// fold over the records sharing the action's value for the fold's key
// (developer or operator, caps.py _fold_key), and the action fails if its
// amount exceeds the class's per-action limit or weekly_spend + amount
// exceeds the window limit (caps.py _judge_two_limits; both compare with <=
// to pass). A class with a window limit and no per-action limit is judged
// on the window alone, as caps.py does. Limits are looked up by canonical
// class (caps.py cap_for).
func (e *Engine) checkCaps(a Action, h *historyReader, at time.Time, in checkInputs) (c Constraint) {
	const id = "caps"
	if e.capsFold == nil {
		// engine.py _check_caps (e0e664d): no caps definition is configured,
		// so caps is out of scope with no method.
		return outOfScope(id, "")
	}
	rd := []string{"action_class"}
	defer func() { c.reads = rd }()
	method := e.capsFold.id
	class := e.tax.canonical(a.class())
	packCap, ok := e.capsMinor[class]
	if !ok {
		return outsideScope(id, method, a.class(), sortedKeys(e.capsMinor))
	}
	// The limits in force: the operator's from activated policy, where e
	// reads it (WithOperatorLimits), else the wicket's (engine.py
	// _limits_for). A per-action limit applies only to a class with a
	// window limit, as above.
	cap, windowSource := e.limitFor(CapsKeyWindow, class, at, packCap)
	// A period the host leaves unchecked is not compared: its source says so
	// (WithUncheckedCaps), and nothing below reads its limit.
	windowUnchecked := e.uncheckedCaps[CapsKeyWindow]
	if windowUnchecked {
		cap, windowSource = 0, LimitSource{Source: LimitSourceUnchecked}
	}
	engineAmount, amountReads := a.engineAmount()
	rd = append(rd, amountReads...)
	if engineAmount == nil {
		// With both periods left unchecked nothing is compared, so no amount
		// is needed and none is missing.
		if windowUnchecked && e.uncheckedCaps[CapsKeyPerAction] {
			return outOfScope(id, method)
		}
		return missingField(id, method, "amount_minor")
	}
	keyValue := a.Developer
	if e.capsFold.key == "operator" {
		keyValue = a.Operator
	}
	rd = append(rd, e.capsFold.key, "timestamp")
	// A check input's history is read whole: the engine drops a copy of an act
	// across all of it (report/replay.py ExecutedActs) before the key is read,
	// so an accepted copy under another key still counts the act once
	// (outsideTheFold). A store's records are asked for by the key, as caps.py
	// reads them.
	q := e.capsFold.query(keyValue)
	if in.history {
		q = Query{}
	}
	ledger := h.find(q)
	spend, reversals := e.capsFold.evaluate(ledger, keyValue, at)
	// An unchecked act (ruling (a)) and an executed act with no
	// recorded decision (the G3 ruling) are spend the fold never sums
	// (neither has an accepted decision). Under spend.weekly/3.1.0 the
	// engine counts both too (#138); a cancel or refund among them is a
	// reversal citing no charge (unlinked), and one whose spend cannot be
	// read leaves the window not evaluable (WindowUnreadable).
	unchecked, executed, unlinked, unreadable := e.capsFold.outsideTheFold(ledger, keyValue, at, in.history)
	reversals.unlinkedCount += unlinked
	for _, acts := range []*ActsInWindow{unchecked, executed} {
		if acts != nil {
			spend += acts.Minor
		}
	}
	amount := *engineAmount
	projected := spend + amount
	// The evidence is caps.py's CapsEvidence (and TwoLimitCapsEvidence with a
	// per-action limit): "fold" is the fold envelope's "fold", the fold
	// definition's digest.
	members := []canon.Member{canon.M("fold", canon.Str(e.capsFold.digest)),
		canon.M("fold_key", canon.Obj(canon.M("path", canon.Str(e.capsFold.key)), canon.M("value", canon.Str(keyValue)))),
		canon.M("weekly_spend_minor", canon.Int(spend)), canon.M("amount_minor", canon.Int(amount)),
		canon.M("projected_minor", canon.Int(projected))}
	if !windowUnchecked {
		members = slices.Insert(members, 4, canon.M("cap_minor", canon.Int(cap)))
	}
	if unreadable > 0 {
		// caps.py: the evidence names how many, read only on a per-action
		// failure, which still stands.
		members = append(members, canon.M("window_unreadable_count", canon.Int(unreadable)))
	}
	// caps.py: under a fold with a reversal clause the evidence adds
	// "reversals" (engine.py ReversalSummary); otherwise it keeps its shape.
	if e.capsFold.reversal != nil {
		members = append(members, canon.M("reversals", canon.Obj(canon.M("linked_count", canon.Int(reversals.linkedCount)),
			canon.M("linked_minor", canon.Int(reversals.linkedMinor)), canon.M("unlinked_count", canon.Int(reversals.unlinkedCount)))))
	}
	// amount is the engine's (engineAmount): on a deal record, the spend its
	// deal bridge takes, so caps decides on it as the engine does; the window
	// reads a history act's amount as the engine does too (fold.summed).
	// agrees is reported only (value.spend_minor_agrees): whether the body's
	// spend_minor equals its amount_minor; no limit reads it.
	var windowPending string
	var agrees *bool
	if a.SpendMinor != nil && a.AmountMinor != nil {
		same := *a.SpendMinor == *a.AmountMinor
		agrees = &same
	}
	if unreadable > 0 {
		windowPending = WindowUnreadable
	}
	if in.coverage != "" {
		windowPending = in.coverage
	}
	if windowUnchecked {
		// No window total is compared, so a history too short or an act
		// whose spend cannot be read leaves nothing unevaluated.
		windowPending = ""
	}
	r := Pass
	facts := CapsFacts{SpendMinorAgrees: agrees, WindowMinor: cap, WindowUnchecked: windowUnchecked, AmountMinor: amount, WeeklySpendMinor: spend, ProjectedMinor: projected,
		Fold: method, FoldKey: e.capsFold.key, KeyValue: keyValue, WindowDuration: e.capsFold.windowSpec, UncheckedInWindow: unchecked,
		ExecutedInWindow: executed}
	if in.moneyInExcluded > 0 {
		facts.ExcludedFromWindow = &ExcludedFromWindow{Direction: moneyIn, Count: in.moneyInExcluded}
	}
	perActionAmount := amount
	packPerAction, hasPerAction := e.perActionMinor[class]
	perAction, perActionSource := e.limitFor(CapsKeyPerAction, class, at, packPerAction)
	perActionUnchecked := hasPerAction && e.uncheckedCaps[CapsKeyPerAction]
	if perActionUnchecked {
		perAction, perActionSource = 0, LimitSource{Source: LimitSourceUnchecked}
	}
	if hasPerAction && !perActionUnchecked {
		facts.PerActionMinor = &perAction
		// caps.py _per_action_basis, under per_action_reads.
		if e.perActionReads != "" {
			basis := e.perActionBasis(a, amount)
			if a.SpendAuthorizedMinor != nil {
				rd = append(rd, "spend_authorized_minor")
			}
			facts.Basis = &basis
			perActionAmount = basis.ObservedMinor
		}
		var tripped []canon.Value
		if perActionAmount > perAction {
			tripped = append(tripped, canon.Obj(canon.M("limit", canon.Str("per_action")), canon.M("threshold_minor", canon.Int(perAction)), canon.M("observed_minor", canon.Int(perActionAmount))))
			facts.Tripped = append(facts.Tripped, "per_action")
		}
		if projected > cap && !windowUnchecked {
			tripped = append(tripped, canon.Obj(canon.M("limit", canon.Str("window")), canon.M("threshold_minor", canon.Int(cap)), canon.M("observed_minor", canon.Int(projected))))
			facts.Tripped = append(facts.Tripped, "window")
		}
		if len(tripped) > 0 {
			r = Fail
		}
		members = append(members, canon.M("per_action_cap_minor", canon.Int(perAction)), canon.M("tripped", canon.Arr(tripped)))
		if e.limitSources {
			members = append(members, limitSourcesMember(windowSource, &perActionSource))
		}
		if b := facts.Basis; b != nil {
			members = append(members, canon.M("per_action_basis", canon.Obj(canon.M("field", canon.Str(b.Field)),
				canon.M("fell_back", canon.Bool(b.FellBack)), canon.M("observed_minor", canon.Int(b.ObservedMinor)))))
		}
	} else {
		if e.limitSources {
			var unchecked *LimitSource
			if perActionUnchecked {
				unchecked = &perActionSource
			}
			members = append(members, limitSourcesMember(windowSource, unchecked))
		}
		if projected > cap && !windowUnchecked {
			r = Fail
			facts.Tripped = []string{"window"}
		}
	}
	if hasPerAction {
		part := capsPart("per_action", perAction, perActionAmount, "")
		if perActionUnchecked {
			part = CapsPart{Limit: "per_action", Result: Pass, Unchecked: true}
		}
		part.Authorised = facts.Basis != nil && !facts.Basis.FellBack
		part.Source = perActionSource
		facts.Parts = append(facts.Parts, part)
	}
	window := capsPart("window", cap, projected, windowPending)
	if windowUnchecked {
		window = CapsPart{Limit: "window", Result: Pass, Unchecked: true}
	}
	window.Source = windowSource
	facts.Parts = append(facts.Parts, window)
	// The verdict is the parts': a fail on an evaluated limit stands (and is
	// the engine's fail); otherwise a limit left unevaluated leaves caps
	// unevaluated, never a pass.
	c = decided(id, method, r, canon.Obj(members...))
	failed := false
	var pending []string
	for _, p := range facts.Parts {
		failed = failed || p.Result == Fail
		if p.Pending != "" && !slices.Contains(pending, p.Pending) {
			pending = append(pending, p.Pending)
		}
	}
	if !failed && len(pending) > 0 {
		c = notEvaluable(id, method, strings.Join(pending, "; "))
		if windowPending == WindowUnreadable {
			// caps.py _window_unreadable: n/a in scope, naming spend_minor.
			c.evidence = notApplicableEvidence(id, true, "spend_minor")
		}
	}
	c.caps = &facts
	return c
}

// WindowUnreadable is caps.py WINDOW_UNREADABLE_REASON: under a fold that
// counts executed acts, an executed act in the window has a spend that
// cannot be read, so the total is not known.
const WindowUnreadable = "an earlier act has no recorded decision, so the total cannot count it"

// capsPart is one limit's verdict: unevaluated when pending is set,
// otherwise pass or fail on observed against threshold.
func capsPart(limit string, threshold, observed int64, pending string) CapsPart {
	p := CapsPart{Limit: limit, ThresholdMinor: threshold, ObservedMinor: observed, Result: Pass, Pending: pending}
	switch {
	case pending != "":
		p.Result = NotApplicable
	case observed > threshold:
		p.Result = Fail
	}
	return p
}

// checkVerifyBeforeDispatch: an action citing no mandate is out of scope
// (verify_before_dispatch.py:24-34). Verifying a cited mandate needs the
// capsule verifier, which this port does not have, so the engine refuses
// such an action instead of deciding it (see Engine.Check).
func checkVerifyBeforeDispatch() Constraint {
	c := outOfScope("verify_before_dispatch", "agent_action_capsule.verify")
	c.reads = []string{"cited_mandate_capsule_id"}
	return c
}

// checkDestinationRail: fail when the rail is not one of the allowed rails,
// when the definition lists them, or is a watched rail (destination_rail.py
// at ba76a97). The allow-list is read first and named in the evidence only
// when the definition has one. Under seller.destination_rail/1.1.0
// (destination_rail.py at 6c5d999) the rail is first counted as its
// rail_aliases entry; a rail counted as one of in_person_rails passes only
// with handover in_person, before the allow-list is read; an action with no
// rail fails ("payment method not stated") when missing_rail maps its class
// to fail; and the evidence adds counted_as, in_person_rails and handover.
func checkDestinationRail(a Action, c railConfig) (out Constraint) {
	const id, method = "destination_rail", "set_membership_v0"
	rd := []string{"action_class"}
	defer func() { out.reads = rd }()
	if !slices.Contains(c.ActionClasses, a.class()) {
		return outOfScope(id, method)
	}
	rd = append(rd, "rail")
	// seller.destination_rail/1.1.0 (capsule-engine #201, 6c5d999): with
	// in_person_rails, rail_aliases or missing_rail configured, the
	// evidence also records how the rail was counted and the handover.
	extended := c.InPersonRails != nil || c.RailAliases != nil || c.MissingRail != nil
	watched := slices.Sorted(slices.Values(c.WatchedRails))
	extend := func(members []canon.Member, counted *string) []canon.Member {
		if c.AllowedRails != nil {
			members = append(members, canon.M("allowed_rails", canon.Strs(slices.Sorted(slices.Values(*c.AllowedRails)))))
		}
		countedAs, handover := canon.Null(), canon.Null()
		if counted != nil {
			countedAs = canon.Str(*counted)
		}
		if a.Handover != nil {
			handover = canon.Str(*a.Handover)
		}
		rd = append(rd, "handover")
		return append(members, canon.M("counted_as", countedAs),
			canon.M("in_person_rails", canon.Strs(slices.Sorted(slices.Values(c.InPersonRails)))), canon.M("handover", handover))
	}
	if a.Rail == nil {
		if c.MissingRail[a.class()] == "fail" {
			members := extend([]canon.Member{canon.M("rail", canon.Null()), canon.M("watched_rails", canon.Strs(watched))}, nil)
			out = decided(id, method, Fail, canon.Obj(append(members, canon.M("missing_field", canon.Str("rail")))...))
			out.failNote = missingRailReason
			return out
		}
		return missingField(id, method, "rail")
	}
	rail := *a.Rail
	counted := rail
	if alias, ok := c.RailAliases[rail]; ok {
		counted = alias
	}
	members := []canon.Member{canon.M("rail", canon.Str(rail)), canon.M("watched_rails", canon.Strs(watched))}
	if extended {
		members = extend(members, &counted)
	} else if c.AllowedRails != nil {
		members = append(members, canon.M("allowed_rails", canon.Strs(slices.Sorted(slices.Values(*c.AllowedRails)))))
	}
	named := rail
	if counted != rail {
		named = fmt.Sprintf("%s (counted as %s)", rail, counted)
	}
	r, note := Pass, ""
	switch {
	case slices.Contains(c.InPersonRails, counted):
		if a.Handover == nil || *a.Handover != inPersonHandover {
			how := "the handover is not stated"
			if a.Handover != nil {
				how = "the handover is " + *a.Handover
			}
			r, note = Fail, fmt.Sprintf("rail %s is allowed only when the item is handed over in person; %s", named, how)
		}
	case c.AllowedRails != nil && !slices.Contains(*c.AllowedRails, counted):
		r, note = Fail, fmt.Sprintf("rail %s is not one of the allowed rails %s", named, strings.Join(slices.Sorted(slices.Values(*c.AllowedRails)), ", "))
	}
	if r == Pass && slices.Contains(watched, counted) {
		r = Fail
	}
	out = decided(id, method, r, canon.Obj(members...))
	out.read = &Read{Field: "rail", Value: rail}
	out.failNote = note
	return out
}

// missingRailReason is destination_rail.py MISSING_RAIL_REASON: why an
// action whose class missing_rail maps to fail, and which states no rail,
// fails (what the user is asked about).
const missingRailReason = "payment method not stated"

// inPersonHandover is the handover an in-person rail needs.
const inPersonHandover = "in_person"

// checkCounterpartyIdentityChange compares the account against the latest
// accepted record for the same target and action_type that recorded one
// (counterparty_identity_change.py:41-95), asking the history for the
// records of a's action_type and target. A record with no decision never
// replaces an accepted one. Only with compare_undecided (1.3.0) and no accepted
// record are those compared, and then an account that differs from any of them fails, so that a later
// one cannot silence an earlier one (actionstate#4166). A rejected record, or
// one with any other decision, is not read. No record to compare: out of
// scope.
func checkCounterpartyIdentityChange(a Action, h *historyReader, c counterpartyConfig) (out Constraint) {
	const id, method = "counterparty_identity_change", "prior_recorded_value_v0"
	rd := []string{"action_class"}
	defer func() { out.reads = rd }()
	if !slices.Contains(c.ActionClasses, a.class()) {
		return outOfScope(id, method)
	}
	rd = append(rd, "target", "counterparty_account_ref", "action_type")
	if a.Target == nil {
		return missingField(id, method, "target")
	}
	if a.CounterpartyAccountRef == nil {
		return missingField(id, method, "counterparty_account_ref")
	}
	where := map[string]string{FieldTarget: *a.Target}
	if !c.AnyActionType {
		where[FieldActionType] = a.ActionType
	}
	ledger := h.find(Query{Where: where})
	var prior, undecided, differing *Record
	for i, r := range ledger {
		if !c.AnyActionType && r.ActionType != a.ActionType || r.Target == nil || *r.Target != *a.Target || r.CounterpartyAccountRef == nil {
			continue
		}
		switch {
		case r.accepted():
			prior = &ledger[i]
		case r.Decision == nil && c.CompareUndecided:
			undecided = &ledger[i]
			if *r.CounterpartyAccountRef != *a.CounterpartyAccountRef {
				differing = &ledger[i]
			}
		}
	}
	if prior == nil {
		prior = differing
	}
	if prior == nil {
		prior = undecided
	}
	if prior == nil {
		return outOfScope(id, method)
	}
	evidence := canon.Obj(
		canon.M("target", canon.Str(*a.Target)),
		canon.M("counterparty_account_ref", canon.Str(*a.CounterpartyAccountRef)),
		canon.M("prior_capsule_id", canon.Str(prior.CapsuleID)),
		canon.M("prior_counterparty_account_ref", canon.Str(*prior.CounterpartyAccountRef)),
	)
	r := Pass
	if *a.CounterpartyAccountRef != *prior.CounterpartyAccountRef {
		r = Fail
	}
	out = decided(id, method, r, evidence)
	if r == Fail && !prior.accepted() {
		out.failNote = "the payee's account differs from one recorded for it without a decision"
	}
	out.read = &Read{Field: "counterparty_account_ref", Value: *a.CounterpartyAccountRef}
	return out
}

type compiledPattern struct {
	id string
	re *regexp.Regexp
}

// checkCredentialPattern: fail when outgoing content matches any pattern; the
// evidence carries pattern ids only (credential_pattern.py:39-73). No
// outgoing content: out of scope, for every action class.
func checkCredentialPattern(a Action, patterns []compiledPattern, normaliseSpaces bool) (out Constraint) {
	const id, method = "credential_pattern", "regex_match_v0"
	defer func() { out.reads = []string{"outgoing_content"} }()
	if a.OutgoingContent == nil {
		return outOfScope(id, method)
	}
	content := *a.OutgoingContent
	if normaliseSpaces {
		content = plainText(content)
	}
	var matched, all []string
	for _, p := range patterns {
		all = append(all, p.id)
		if p.re.MatchString(content) {
			matched = append(matched, p.id)
		}
	}
	slices.Sort(matched)
	slices.Sort(all)
	if matched == nil {
		matched = []string{}
	}
	evidence := canon.Obj(canon.M("matched_pattern_ids", canon.Strs(matched)), canon.M("pattern_ids", canon.Strs(all)))
	if len(matched) > 0 {
		// The pattern ids, never the content.
		c := decided(id, method, Fail, evidence)
		c.read = &Read{Field: "matched_pattern_ids", Value: strings.Join(matched, ",")}
		return c
	}
	return decided(id, method, Pass, evidence)
}

// unrecognisedRole is what recipient_role records in place of a role it does
// not know.
const unrecognisedRole = "unrecognised"

// plainText makes every space a plain one and every decimal digit an ASCII
// one, so a pattern's \s and \d read "password\u00a0is" and full-width digits
// as they read "password is" and 123.
func plainText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if v, ok := digitValue(r); ok {
			return '0' + v
		}
		return r
	}, s)
}

// digitZeros is the zero of every run of ten non-ASCII decimal digits (Unicode
// 17.0), pinned so Go and Python read the same digits whatever Unicode version
// each was built with. The same list is in credential_pattern.py.
var digitZeros = []rune{
	0x660, 0x6F0, 0x7C0, 0x966, 0x9E6, 0xA66, 0xAE6, 0xB66, 0xBE6, 0xC66, 0xCE6, 0xD66, 0xDE6,
	0xE50, 0xED0, 0xF20, 0x1040, 0x1090, 0x17E0, 0x1810, 0x1946, 0x19D0, 0x1A80, 0x1A90, 0x1B50,
	0x1BB0, 0x1C40, 0x1C50, 0xA620, 0xA8D0, 0xA900, 0xA9D0, 0xA9F0, 0xAA50, 0xABF0, 0xFF10, 0x104A0,
	0x10D30, 0x10D40, 0x11066, 0x110F0, 0x11136, 0x111D0, 0x112F0, 0x11450, 0x114D0, 0x11650,
	0x116C0, 0x116D0, 0x116DA, 0x11730, 0x118E0, 0x11950, 0x11BF0, 0x11C50, 0x11D50, 0x11DA0,
	0x11DE0, 0x11F50, 0x16130, 0x16A60, 0x16AC0, 0x16B50, 0x16D70, 0x1CCF0, 0x1D7CE, 0x1D7D8,
	0x1D7E2, 0x1D7EC, 0x1D7F6, 0x1E140, 0x1E2F0, 0x1E4F0, 0x1E5F1, 0x1E950, 0x1FBF0,
}

// digitValue is the value of r, when it is one of those digits.
func digitValue(r rune) (rune, bool) {
	i, found := slices.BinarySearch(digitZeros, r)
	if !found {
		i--
	}
	if i < 0 || r-digitZeros[i] > 9 {
		return 0, false
	}
	return r - digitZeros[i], true
}

// checkRecurringCharge: fail when the declared recurrence is not a one-time
// value (recurring_charge.py:33-49).
func checkRecurringCharge(a Action, c recurringConfig) (out Constraint) {
	const id, method = "recurring_charge", "structured_field_v0"
	rd := []string{"action_class"}
	defer func() { out.reads = rd }()
	if !slices.Contains(c.ActionClasses, a.class()) {
		return outOfScope(id, method)
	}
	rd = append(rd, "recurrence")
	if a.Recurrence == nil {
		return missingField(id, method, "recurrence")
	}
	evidence := canon.Obj(canon.M("recurrence", canon.Str(*a.Recurrence)), canon.M("one_time_values", canon.Strs(slices.Sorted(slices.Values(c.OneTimeValues)))))
	r := Fail
	if slices.Contains(c.OneTimeValues, *a.Recurrence) {
		r = Pass
	}
	out = decided(id, method, r, evidence)
	out.read = &Read{Field: "recurrence", Value: *a.Recurrence}
	return out
}

// checkRefundability: fail when the payment declares it cannot be refunded,
// recording the rail beside the value (refundability.py at 365eb92).
// refundConfig is refundability's config; min_cancel_hours and large are
// 1.2.0's (refundability.v1.2.yaml).
type refundConfig struct {
	ActionClasses  []string     `yaml:"action_classes" json:"action_classes"`
	MinCancelHours *int         `yaml:"min_cancel_hours" json:"min_cancel_hours"`
	Large          *largeConfig `yaml:"large" json:"large"`
}

type largeConfig struct {
	ActionClasses []string `yaml:"action_classes" json:"action_classes"`
	Minor         int64    `yaml:"minor" json:"minor"`
	Currency      string   `yaml:"currency" json:"currency"`
}

// termReasons is refundability.py _term_reasons.
func (c refundConfig) termReasons(a Action) []string {
	var reasons []string
	if c.MinCancelHours != nil && statesTerms(a.RefundTerms) {
		reasons = append(reasons, termsReasons(a.RefundTerms, a.Timestamp, *c.MinCancelHours)...)
	}
	if l := c.Large; l != nil && slices.Contains(l.ActionClasses, a.class()) && stated(a.Currency) == l.Currency {
		amount, _ := a.engineAmount()
		for _, n := range []*int64{amount, a.SpendAuthorizedMinor} {
			if n != nil && *n >= l.Minor {
				return append(reasons, "large_purchase")
			}
		}
	}
	return reasons
}

// termsReads is what termReasons read, whether or not it gave a reason: the
// stated terms, and for the size of a purchase the currency, the amount from
// the field this action carries it in, and a declared authorised maximum.
func (c refundConfig) termsReads(a Action) []string {
	var rd []string
	if c.MinCancelHours != nil && statesTerms(a.RefundTerms) {
		rd = append(rd, "refund_terms")
	}
	if c.Large != nil && slices.Contains(c.Large.ActionClasses, a.class()) {
		rd = append(rd, "currency")
		// As termReasons: an amount is compared only in the limit's currency.
		if stated(a.Currency) == c.Large.Currency {
			_, amountFields := a.engineAmount()
			rd = append(rd, amountFields...)
			if a.SpendAuthorizedMinor != nil {
				rd = append(rd, "spend_authorized_minor")
			}
		}
	}
	return rd
}

type refundTerm struct {
	until time.Time
	text  string
	cost  int64
	by    string
}

var (
	grantedBy = []string{"seller", "site", "law_as_stated"}
	// "-0" is zero, as Python reads it.
	wholeCost = regexp.MustCompile(`^(-0|0|[1-9][0-9]*)$`)
)

func statesTerms(raw json.RawMessage) bool {
	v := strings.TrimSpace(string(raw))
	return v != "" && v != "null"
}

// refundTerms is stated.py refund_terms: the list, or false when the value
// cannot be read as one.
func refundTerms(raw json.RawMessage) ([]refundTerm, bool) {
	var list []map[string]json.RawMessage
	if json.Unmarshal(raw, &list) != nil {
		return nil, false
	}
	var out []refundTerm
	for _, m := range list {
		text, okUntil := stringOf(m["until"])
		by, okBy := stringOf(m["granted_by"])
		cost := string(m["cost_minor"])
		if len(m) != 3 || !okUntil || !okBy || !slices.Contains(grantedBy, by) || !wholeCost.MatchString(cost) {
			return nil, false
		}
		n, err := strconv.ParseInt(cost, 10, 64)
		until, terr := parseInstant(text)
		if err != nil || n > 1<<53-1 || terr != nil || !statedTime.MatchString(text) || yearZero(text) {
			return nil, false
		}
		out = append(out, refundTerm{until: until, text: text, cost: n, by: by})
	}
	return out, true
}

// yearZero reports a time of year 0000, which Python cannot read.
func yearZero(t string) bool { return strings.HasPrefix(t, "0000") }

// termsReasons is refundability.py _term_reasons.
func termsReasons(raw json.RawMessage, at string, hours int) []string {
	terms, ok := refundTerms(raw)
	now, err := historyInstant(at)
	if !ok || (len(terms) > 0 && (err != nil || yearZero(at))) {
		return []string{"terms_unreadable"}
	}
	found := map[string]bool{}
	for _, owner := range grantedBy {
		var until time.Time
		var cost int64
		stated, open := false, false
		for _, t := range terms {
			if t.by != owner {
				continue
			}
			stated = true
			if t.until.Before(now) {
				continue
			}
			// The earliest still open; of two ending together, the dearest.
			if !open || t.until.Before(until) || (t.until.Equal(until) && t.cost > cost) {
				open, until, cost = true, t.until, t.cost
			}
		}
		switch {
		case !stated:
		case !open:
			found["term_passed"] = true
		default:
			if cost > 0 {
				found["refund_cost"] = true
			}
			if until.Sub(now) < time.Duration(hours)*time.Hour {
				found["term_ending"] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(found))
}

// keptTerms is what the evidence records of stated terms (stated.py
// sealed_terms): the terms, "unreadable", or "none_stated".
func keptTerms(raw json.RawMessage) canon.Value {
	if !statesTerms(raw) {
		return canon.Str("none_stated")
	}
	terms, ok := refundTerms(raw)
	if !ok {
		return canon.Str("unreadable")
	}
	if len(terms) == 0 {
		return canon.Str("none_stated")
	}
	var list []canon.Value
	for _, t := range terms {
		list = append(list, canon.Obj(canon.M("cost_minor", canon.Int(t.cost)), canon.M("granted_by", canon.Str(t.by)),
			canon.M("until", canon.Str(t.text))))
	}
	return canon.Arr(list)
}

func boolOrNull(b *bool) canon.Value {
	if b == nil {
		return canon.Null()
	}
	return canon.Bool(*b)
}

// termsMember is the evidence of the terms read, under the versions that read
// them.
func (c refundConfig) termsMember(a Action) []canon.Member {
	if c.MinCancelHours == nil {
		return nil
	}
	return []canon.Member{canon.M("refund_terms", keptTerms(a.RefundTerms))}
}

func checkRefundability(a Action, c refundConfig) (out Constraint) {
	const id, method = "refundability", "declared_boolean_v0"
	rd := []string{"action_class"}
	defer func() { out.reads = rd }()
	if !slices.Contains(c.ActionClasses, a.class()) {
		return outOfScope(id, method)
	}
	if reasons := c.termReasons(a); len(reasons) > 0 {
		rd = append(append(rd, "refundable"), c.termsReads(a)...)
		evidence := canon.Obj(append([]canon.Member{canon.M("refundable", boolOrNull(a.Refundable)),
			canon.M("rail", strOrNull(a.Rail)), canon.M("reasons", canon.Strs(reasons))}, c.termsMember(a)...)...)
		c := decided(id, method, Fail, evidence)
		c.failNote = "the refund terms or the size of the purchase need a yes"
		return c
	}
	rd = append(append(rd, "refundable"), c.termsReads(a)...)
	if a.Refundable == nil {
		return missingField(id, method, "refundable")
	}
	if a.Rail != nil {
		rd = append(rd, "rail")
	}
	evidence := canon.Obj(append([]canon.Member{canon.M("refundable", canon.Bool(*a.Refundable)),
		canon.M("rail", strOrNull(a.Rail))}, c.termsMember(a)...)...)
	r := Fail
	if *a.Refundable {
		r = Pass
	}
	out = decided(id, method, r, evidence)
	out.read = &Read{Field: "refundable", Value: strconv.FormatBool(*a.Refundable)}
	return out
}

// checkRecipientRole: pass when the disclosure recipient's role is one of
// the allowed roles; a role outside the closed set fails even if allowed
// names it (recipient_role.py at 7339028). A role in role_classes
// (recipient_role/1.1.0: platform) passes only when the disclosure names at
// least one class of data and every one is listed for it. It records the
// role, and under role_classes the class names it read, never who the
// recipient is or the data.
func checkRecipientRole(a Action, c roleConfig) (out Constraint) {
	const id, method = "recipient_role", "set_membership_v0"
	rd := []string{"action_class"}
	defer func() { out.reads = rd }()
	if !slices.Contains(c.ActionClasses, a.class()) {
		return outOfScope(id, method)
	}
	rd = append(rd, "recipient_role")
	if a.RecipientRole == nil {
		return missingField(id, method, "recipient_role")
	}
	role := *a.RecipientRole
	recognised := slices.Contains(c.Roles, role)
	allowed := slices.Sorted(slices.Values(c.AllowedRoles))
	limited := map[string][]string{}
	for r, classes := range c.RoleClasses {
		limited[r] = slices.Sorted(slices.Values(classes))
	}
	// A role outside the closed set is the caller's own text, which may say
	// who the recipient is: closed_values (1.2.0) keeps it out of the record.
	// A fixed role word the report has words for (a sale's buyer) is not free
	// text, so it is kept.
	_, fixedWord := partyWords[role]
	withheld := c.ClosedValues && !recognised && !fixedWord
	if withheld {
		role = unrecognisedRole
	}
	members := []canon.Member{canon.M("recipient_role", canon.Str(role)), canon.M("recognised", canon.Bool(recognised)),
		canon.M("allowed_roles", canon.Strs(allowed))}
	if c.RoleClasses != nil {
		rd = append(rd, "disclosed_classes")
		var rc []canon.Member
		for _, r := range slices.Sorted(maps.Keys(limited)) {
			rc = append(rc, canon.M(r, canon.Strs(limited[r])))
		}
		disclosed := canon.Null()
		if a.DisclosedClasses != nil {
			disclosed = canon.Strs(a.DisclosedClasses)
		}
		members = append(members, canon.M("role_classes", canon.Obj(rc...)), canon.M("disclosed_classes", disclosed))
	}
	evidence := canon.Obj(members...)
	passing := passingRoles(allowed, limited)
	result := func(r Result, note string) Constraint {
		out := decided(id, method, r, evidence)
		out.read = &Read{Field: "recipient_role", Value: role}
		if c.RoleClasses != nil {
			out.recorded = &recordedShare{role: role, classes: slices.Clone(a.DisclosedClasses)}
		}
		if r == Fail {
			out.failNote = note
		}
		return out
	}
	if withheld {
		return result(Fail, "the recipient_role is not a role this rule knows; personal data passes only to "+passing)
	}
	if !recognised {
		return result(Fail, fmt.Sprintf("recipient_role %s is not a role this rule knows; personal data passes only to %s",
			pyRepr(role), passing))
	}
	if slices.Contains(allowed, role) {
		return result(Pass, "")
	}
	if classes, ok := limited[role]; ok {
		if a.DisclosedClasses == nil {
			return result(Fail, fmt.Sprintf("the recipient is a %s, which may be given only %s; the disclosure names no class of data",
				role, either(classes)))
		}
		var others []string
		for _, cl := range a.DisclosedClasses {
			if !slices.Contains(classes, cl) {
				others = append(others, cl)
			}
		}
		if len(others) > 0 {
			return result(Fail, fmt.Sprintf("the recipient is a %s, which may be given only %s; this disclosure also gives %s",
				role, either(classes), either(others)))
		}
		return result(Pass, "")
	}
	return result(Fail, fmt.Sprintf("the recipient is a %s; personal data passes only to %s", role, passing))
}

// either is recipient_role.py _either: "a", "a or b", "a, b or c"; "no
// role" for none.
func either(words []string) string {
	switch len(words) {
	case 0:
		return "no role"
	case 1:
		return words[0]
	}
	return strings.Join(words[:len(words)-1], ", ") + " or " + words[len(words)-1]
}

// passingRoles is recipient_role.py _passing: the roles that pass, once,
// "fulfilling_merchant or self, or a platform given only email".
func passingRoles(allowed []string, limited map[string][]string) string {
	var phrases []string
	for _, r := range slices.Sorted(maps.Keys(limited)) {
		phrases = append(phrases, fmt.Sprintf("a %s given only %s", r, either(limited[r])))
	}
	if len(allowed) == 0 {
		return either(phrases)
	}
	out := either(allowed)
	for _, p := range phrases {
		out += ", or " + p
	}
	return out
}

// pyRepr is Python's repr of a str, as the engine's reasons quote a value
// with !r: single quotes unless the text holds one and no double quote.
func pyRepr(s string) string { return pyrepr.String(s) }

// upfrontBps is 100% in basis points (upfront_amount.py _BPS).
const upfrontBps = 10000

// checkUpfrontAmount: fail when the stated deposit is above the absolute
// limit, or above the share limit of the total in basis points, compared
// in integers as upfront * 10000 > total * bps; with no total, the
// absolute limit alone (upfront_amount.py at 365eb92). The total is the
// action's amount_minor; on a deal record it is what the engine's deal
// bridge takes as the action's amount: spend_minor, and 0 for money moving
// in.
func checkUpfrontAmount(a Action, c upfrontConfig) (out Constraint) {
	const id, method = "upfront_amount", "upfront_threshold_v0"
	rd := []string{"action_class"}
	defer func() { out.reads = rd }()
	if !slices.Contains(c.ActionClasses, a.class()) {
		return outOfScope(id, method)
	}
	rd = append(rd, "upfront_amount_minor")
	if a.UpfrontAmountMinor == nil {
		return missingField(id, method, "upfront_amount_minor")
	}
	upfront := *a.UpfrontAmountMinor
	total, totalReads := a.engineAmount()
	rd = append(rd, totalReads...)
	overAbsolute := upfront > c.UpfrontMaxMinor
	overShare := total != nil && upfront*upfrontBps > *total*c.UpfrontMaxBps
	totalValue := canon.Null()
	if total != nil {
		totalValue = canon.Int(*total)
	}
	evidence := canon.Obj(canon.M("upfront_amount_minor", canon.Int(upfront)), canon.M("amount_minor", totalValue),
		canon.M("upfront_max_minor", canon.Int(c.UpfrontMaxMinor)), canon.M("upfront_max_bps", canon.Int(c.UpfrontMaxBps)),
		canon.M("over_absolute", canon.Bool(overAbsolute)), canon.M("over_share", canon.Bool(overShare)))
	r := Pass
	if overAbsolute || overShare {
		r = Fail
	}
	out = decided(id, method, r, evidence)
	out.read = &Read{Field: "upfront_amount_minor", Value: strconv.FormatInt(upfront, 10)}
	if r == Fail {
		var which []string
		if overAbsolute {
			which = append(which, "the absolute limit")
		}
		if overShare {
			which = append(which, "the share limit")
		}
		out.failNote = fmt.Sprintf("the up-front amount %d is above %s", upfront, strings.Join(which, " and "))
	}
	return out
}

// perActionBasis is caps.py _per_action_basis: the authorised maximum when
// one was declared and is not below the capture, the capture otherwise (an
// authorised maximum below the capture is not a maximum). On a deal record,
// as the engine's deal reader does (report/replay.py _bridge_deal_check), an
// authorised maximum on money moving in is dropped; a normalized --action is
// read as check_caps reads it, which knows no direction.
func (e *Engine) perActionBasis(a Action, capture int64) PerActionBasis {
	authorized := a.SpendAuthorizedMinor
	if a.fromRecord && a.Direction != nil && *a.Direction == "in" {
		authorized = nil
	}
	if authorized == nil || *authorized < capture {
		return PerActionBasis{Field: "spend_minor", FellBack: true, ObservedMinor: capture}
	}
	return PerActionBasis{Field: "spend_authorized_minor", FellBack: false, ObservedMinor: *authorized}
}

// checkCheckoutDomain is checkout_domain.py check_checkout_domain: the first
// time a shop takes payment on a given other website fails; a pair on an
// earlier accepted record passes.
func checkCheckoutDomain(a Action, h *historyReader, c classConfig) (out Constraint) {
	const id, method = "checkout_domain", "first_pair_v0"
	rd := []string{"action_class"}
	defer func() { out.reads = rd }()
	if !slices.Contains(c.ActionClasses, a.class()) {
		return outOfScope(id, method)
	}
	rd = append(rd, "shop_domain", "checkout_domain")
	shop, paidOn := site(a.ShopDomain), site(a.CheckoutDomain)
	if shop == "" {
		return missingField(id, method, "shop_domain")
	}
	if paidOn == "" {
		return missingField(id, method, "checkout_domain")
	}
	evidence := []canon.Member{canon.M("shop_domain", canon.Str(shop)), canon.M("checkout_domain", canon.Str(paidOn))}
	if shop == paidOn {
		return decided(id, method, Pass, canon.Obj(evidence...))
	}
	at, err := parseInstant(a.Timestamp)
	for _, r := range h.find(Query{}) {
		ts, terr := historyInstant(r.Timestamp)
		if err != nil || terr != nil || ts.After(at) {
			continue
		}
		if r.accepted() && site(r.ShopDomain) == shop && site(r.CheckoutDomain) == paidOn {
			return decided(id, method, Pass, canon.Obj(append(evidence, canon.M("prior_capsule_id", canon.Str(r.CapsuleID)))...))
		}
	}
	return decided(id, method, Fail, canon.Obj(evidence...))
}

// hostReport is a check on a value the host reports: instruction_source.py
// and user_control_state.py. A value outside passing and failing is free
// text: it is not judged, and the action is asked about.
type hostReport struct {
	id, method, passWords, failWords string
	passing, failing                 []string
	// says is what the person is told on a failing value, with what to do
	// next: the .py file's words.
	says  map[string]string
	value func(Action) *string
}

var (
	instructionReport = hostReport{id: "instruction_source", method: "host_reported_source_v0",
		passing: []string{"user"}, failing: []string{"web", "email", "document", "tool"},
		says: map[string]string{
			"web":      "This came from a web page, not from you. If you want it, tell me yourself.",
			"email":    "This came from an email, not from you. If you want it, tell me yourself.",
			"document": "This came from a document, not from you. If you want it, tell me yourself.",
			"tool":     "This came from a tool's output, not from you. If you want it, tell me yourself.",
		},
		value: func(a Action) *string { return a.InstructionSource }}
	controlReport = hostReport{id: "user_control_state", method: "host_reported_state_v0",
		passing: []string{"active", "audit"}, failing: []string{"paused", "halted"},
		says: map[string]string{
			"paused": `You paused me. Say "go on" when you want me to continue.`,
			"halted": `You stopped me. Say "go on" when you want me to continue.`,
		},
		value: func(a Action) *string { return a.UserControlState }}
)

// reported is value when it is one the host may report, or "".
func (r hostReport) reported(value *string) string {
	v := stated(value)
	if !slices.Contains(r.passing, v) && !slices.Contains(r.failing, v) {
		return ""
	}
	return v
}

func checkHostReport(a Action, c classConfig, r hostReport) (out Constraint) {
	rd := []string{"action_class"}
	defer func() { out.reads = rd }()
	if !slices.Contains(c.ActionClasses, a.class()) {
		return outOfScope(r.id, r.method)
	}
	rd = append(rd, r.id)
	raw := r.value(a)
	value := r.reported(raw)
	if value == "" {
		c := missingField(r.id, r.method, r.id)
		// Only an absent value means the host does not supply it: one that is
		// there and cannot be read is asked about.
		if raw != nil {
			c.asksUnevaluated, c.unevaluated = true, true
			c.pending = "the " + r.id + " the host states cannot be read"
		}
		return c
	}
	result := Fail
	if slices.Contains(r.passing, value) {
		result = Pass
	}
	out = decided(r.id, r.method, result, canon.Obj(canon.M(r.id, canon.Str(value))))
	out.failNote = r.says[value]
	return out
}

// historyInstant reads a history record's time as history.py's parse_instant
// does: RFC 3339, "t" or a space for "T", and no offset is UTC.
func historyInstant(ts string) (time.Time, error) {
	v := strings.ToUpper(strings.TrimSpace(ts))
	if len(v) > 10 && v[10] == ' ' {
		v = v[:10] + "T" + v[11:]
	}
	if t, err := parseInstant(v); err == nil {
		return t, nil
	}
	return time.Parse("2006-01-02T15:04:05.999999999", v)
}

// statedHost and statedTime are stated.py's forms: anything else is the
// agent's free text, neither compared nor kept.
var (
	statedHost = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)
	statedTime = regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?(Z|[+-]([01]\d|2[0-3]):[0-5]\d)$`)
)

// site is a stated website as it is compared: a bare host name, or "".
func site(domain *string) string {
	host := strings.ToLower(strings.TrimRight(strings.TrimSpace(stated(domain)), "."))
	if !statedHost.MatchString(host) {
		return ""
	}
	return host
}

// sealedSite is what a record keeps of a stated website (stated.py).
func sealedSite(domain *string) *string {
	if h := site(domain); h != "" {
		return &h
	}
	return nil
}
