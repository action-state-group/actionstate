package deal

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// An approval binds only to what its card showed (capsule-cli#380). A check
// card names every term the check changes from what was agreed, whatever
// the action, from the comparison material_fields_changed counts
// (materialChangedKeys2). An approval adopts a changed term into what was
// agreed only when the card it was given on named that term, with the value
// it named, a named drop included. An approval with no card shown
// (standing_intent, on a check that passed) adopts no changed term, so the
// next check carrying it still counts it. A term stated for the first time,
// or restated in other words, is no change and is adopted as before.
//
// Which terms a card named is recomputed from the check and the agreement in
// force when it was sealed, as the card was rendered from them: the card
// text is sealed with the check and committed to by the answer
// (card_commitment), so the recomputation never needs the text.
//
// The rule applies to checks sealed under rule inputs "3" on, which say so
// in their record (rule_inputs_version); an approval adopts by the rule of
// the check it answers, whenever it was sealed. A check sealed before
// rendered no list of terms and its approval adopts the checked terms
// whole, as it did: re-derived, a deal that mixes versions keeps every
// sealed record's material counts.

// adoptsNamedTermsOnly is whether a check sealed under rule inputs version
// follows the rule above: its card names the changed terms, and an
// approval of it adopts only those.
func adoptsNamedTermsOnly(version string) bool {
	switch version {
	case "", "1", "2":
		return false
	}
	return true
}

// cardChangedTerms are the material keys the check changes from what was
// agreed, in list order, and the two sides compared. who.payee is left out:
// an approval never adopts who (the question names who it goes to, and a
// changed payee has its own reason). A represent check judges no terms and
// names none.
func (s dealState) cardChangedTerms(snap dealSnapshot) (keys []string, agreed, proposed map[string]interface{}) {
	if snap.Action == representAction {
		return nil, nil, nil
	}
	agreed, proposed = s.materialSides(&snap)
	// The sealed count reads the working account where the check names none;
	// the card doesn't.
	if terms := s.checkTerms(snap); len(terms.Conditions) > 0 {
		proposed["terms.conditions"] = terms.Conditions
	}
	for _, k := range materialChangedKeys2(agreed, proposed, s.agreedRecourse) {
		if k != "who.payee" {
			keys = append(keys, k)
		}
	}
	return keys, agreed, proposed
}

// checkedTerms are what a check sealed under rule inputs "3" on evaluated:
// the proposal (the deal as it stood with the check on top), and the keys
// its card named as changing what was agreed.
type checkedTerms struct {
	terms    dealTerms
	recourse dealRecourse
	named    map[string]bool
}

// checkedOn is what the sealed check se evaluated, from its snapshot and
// the agreement in force when it was sealed, which is what its card was
// rendered from. Its card names terms only when it takes a yes (not a pass,
// which has none, nor a deny). ok is false for a check sealed before the
// rule (snapRuleInputs, its snapshot's version).
func (s dealState) checkedOn(se sealedEvent, snap *dealSnapshot, snapRuleInputs string) (checkedTerms, bool) {
	ck := se.Event.Check
	if ck == nil || snap == nil || !adoptsNamedTermsOnly(snapRuleInputs) {
		return checkedTerms{}, false
	}
	_, _, recourse := s.proposal(snap)
	c := checkedTerms{terms: s.checkTerms(*snap), recourse: recourse}
	if ck.Card != "" && ck.Verdict != "deny" {
		keys, _, _ := s.cardChangedTerms(*snap)
		c.named = make(map[string]bool, len(keys))
		for _, k := range keys {
			c.named[k] = true
		}
	}
	return c, true
}

// adoptChecked is what an approved proceed of a check sealed under rule
// inputs "3" on makes agreed. From the agreement before it, each key the
// check's proposal changes (materialChangedKeys2) takes the proposal's value
// only when the card the approval was given on named it, a named drop
// included; a standing_intent approval was given on no card. A key the
// proposal states that is no change (stated for the first time, or the same
// place refined) takes the proposal's value, as before.
func (s *dealState) adoptChecked(a dealApproval, snap *dealSnapshot) {
	c, ok := s.checked[a.Check]
	if !ok {
		// An approval of a check this fold did not see: no card named anything.
		_, _, c.recourse = s.proposal(snap)
		c.terms = s.checkTerms(*snap)
	}
	named := c.named
	if a.Approver == "standing_intent" {
		named = nil
	}
	before, beforeRecourse := s.agreed, s.agreedRecourse
	proposedRecourse := c.recourse
	was := dealFieldValues(before, &beforeRecourse, "")
	now := dealFieldValues(c.terms, &proposedRecourse, "")
	changed := materialChangedKeys2(was, now, beforeRecourse)
	out, outRecourse := before, beforeRecourse
	out.Conditions = maps.Clone(before.Conditions)
	for _, k := range materialFields {
		_, states := now[k]
		if slices.Contains(changed, k) {
			if !named[k] {
				continue
			}
		} else if !states {
			continue
		}
		switch k {
		case "terms.item":
			out.Item = c.terms.Item
		case "terms.quantity":
			out.Quantity = c.terms.Quantity
		case "terms.price_minor":
			out.PriceMinor = c.terms.PriceMinor
		case "terms.deposit_minor":
			out.DepositMinor = c.terms.DepositMinor
		case "terms.currency":
			out.Currency = c.terms.Currency
		case "terms.when":
			out.When = c.terms.When
		case "terms.place":
			out.Place = c.terms.Place
		case "terms.conditions":
			out.Conditions = maps.Clone(c.terms.Conditions)
		case "recourse.rail":
			outRecourse.Rail = c.recourse.Rail
		case "recourse.refundable":
			outRecourse.Refundable = c.recourse.Refundable
		}
	}
	s.agreed, s.agreedRecourse = out, outRecourse
}

// cardTermsLine is the card's line naming each term the check changes from
// what was agreed: what a yes agrees to beside the action itself. Empty on
// a deny (it takes no yes) and when nothing changes.
func cardTermsLine(w cli.Wording, state dealState, snap dealSnapshot, r dealCheckResult) string {
	if r.Verdict == "deny" || !adoptsNamedTermsOnly(dealRuleInputsVersion) {
		return ""
	}
	keys, agreed, proposed := state.cardChangedTerms(snap)
	if a, ok := state.cardAccount(snap, r); ok && a.first {
		// A first account is said at the head of the card (sayAccount), and
		// only there: elsewhere it is a term like any other.
		now, _ := proposed["terms.conditions"].(map[string]string)
		rest := maps.Clone(now)
		delete(rest, bankAccountCondition)
		proposed = maps.Clone(proposed)
		proposed["terms.conditions"] = rest
	}
	account, proposed := changedAccountLine(w, agreed, proposed)
	line := changedTermsLine(w, keys, agreed, proposed)
	if _, first := state.cardAccount(snap, r); first {
		// Said at the head of the card (sayAccount).
		account = ""
	}
	if account == "" || line == "" {
		return line + account
	}
	return line + "\n" + account
}

// changedAccountLine is the sentence of its own a change from one account to
// another is said in (actionstate#3827), and proposed with that account left
// as agreed, so the terms line does not say it again. With nothing to say it
// returns proposed as given: where one side gives no number, the terms line
// says both.
func changedAccountLine(w cli.Wording, agreed, proposed map[string]interface{}) (string, map[string]interface{}) {
	was, _ := agreed["terms.conditions"].(map[string]string)
	now, _ := proposed["terms.conditions"].(map[string]string)
	a, b := was[bankAccountCondition], now[bankAccountCondition]
	if a == "" || b == "" || a == b {
		return "", proposed
	}
	// A text no account is read from is not said to be another one
	// (actionstate#4513): the reason says it was not compared.
	if unreadAccount(a) || unreadAccount(b) {
		rest := maps.Clone(proposed)
		conditions := maps.Clone(now)
		conditions[bankAccountCondition] = a
		rest["terms.conditions"] = conditions
		return "", rest
	}
	var line string
	switch change, old, ending := compareAccounts(a, b); change {
	case accountSameEnding:
		line = w.Line("card.terms.account.same", cli.V{"ending": ending})
	case accountFullNumber:
		// The offer gave the last four only, so the number cannot be held to it.
		line = w.Line("card.terms.account.full", cli.V{"ending": ending})
	case accountOtherEnding:
		line = w.Line("card.terms.account.other", cli.V{"now": "ending " + ending, "was": "ending " + old})
	default:
		return "", proposed
	}
	rest := maps.Clone(proposed)
	conditions := maps.Clone(now)
	conditions[bankAccountCondition] = a
	rest["terms.conditions"] = conditions
	return line, rest
}

// changedTermsLine says the keys' values in agreed and proposed.
func changedTermsLine(w cli.Wording, keys []string, agreed, proposed map[string]interface{}) string {
	// A new value is said in the proposal's currency, an agreed one (what
	// it was, or what is dropped) in the agreed currency.
	currency, _ := proposed["terms.currency"].(string)
	agreedCurrency, _ := agreed["terms.currency"].(string)
	if currency == "" {
		currency = agreedCurrency
	}
	if agreedCurrency == "" {
		agreedCurrency = currency
	}
	// A term that had an agreed value says it; one added or dropped needs
	// no "was".
	withWas := func(phrase, was string) string {
		return phrase + " " + w.Line("card.terms.was", cli.V{"value": was})
	}
	var said []string
	for _, k := range keys {
		if k == "terms.conditions" {
			was, _ := agreed[k].(map[string]string)
			now, _ := proposed[k].(map[string]string)
			names := slices.Sorted(maps.Keys(now))
			for c := range was {
				if _, ok := now[c]; !ok {
					names = append(names, c)
				}
			}
			slices.Sort(names)
			for _, c := range names {
				v, ok := now[c]
				old, had := was[c]
				switch {
				case !ok:
					said = append(said, w.Line("card.terms.dropped", cli.V{"what": cardConditionWords(w, c, sayTerm("conditions."+c, old))}))
				case had && v != old:
					saidV, saidOld := sayPair("conditions."+c, v, old)
					said = append(said, withWas(cardConditionWords(w, c, saidV), wasSaid(saidOld)))
				case !had:
					said = append(said, cardConditionWords(w, c, sayTerm("conditions."+c, v)))
				}
			}
			continue
		}
		v, ok := proposed[k]
		old, had := agreed[k]
		if k == "terms.when" {
			now, _ := v.(string)
			was, _ := old.(string)
			v, old = sayPair("when", now, was)
		}
		switch {
		case !ok:
			said = append(said, w.Line("card.terms.dropped", cli.V{"what": termWords(w, k, old, agreedCurrency)}))
		case had:
			said = append(said, withWas(termWords(w, k, v, currency), wasValue(w, k, old, agreedCurrency)))
		default:
			said = append(said, termWords(w, k, v, currency))
		}
	}
	if len(said) == 0 {
		return ""
	}
	return w.Line("card.terms.label", cli.V{"terms": listWords(said, "and")})
}

// cardConditionWords is one condition: a date condition has its own phrase
// ("a check-out date of Oct 7, 2026"), with a value that is not a date as
// written; every other is its name (its key, spaced) and its quoted value.
// The value is already read (sayTerm).
func cardConditionWords(w cli.Wording, key, value string) string {
	if slices.Contains(dateConditions, key) {
		if !isMonthFirst.MatchString(value) {
			value = bareSaid(value)
		}
		return w.Line("card.terms.date."+key, cli.V{"value": value})
	}
	return w.Line("card.terms.condition", cli.V{"name": conditionName(key), "value": escapeSaid(value)})
}

// termValue is one term's value alone, as the card says it.
func termValue(w cli.Wording, key string, v interface{}, currency string) string {
	switch key {
	case "terms.price_minor", "terms.deposit_minor":
		n, _ := v.(int64)
		if currency == "" || isCurrencyCode.MatchString(currency) {
			return markedMoney(n, currency)
		}
		return markedMoney(n, "") + " " + quoted(strings.ToUpper(currency))
	case "terms.currency":
		if s := fmt.Sprint(v); isCurrencyCode.MatchString(s) {
			return s
		}
		return quoted(fmt.Sprint(v))
	case "recourse.rail":
		s, _ := v.(string)
		if name, ok := railNames[normRail(s)]; ok {
			return name
		}
		// An unknown rail is always quoted, so no look-alike ("wire
		// transfer" for "wire", a Cyrillic letter in "PayPal") reads as a
		// rail the rules know.
		return quoted(s)
	case "recourse.refundable":
		if b, _ := v.(bool); !b {
			return w.Line("card.terms.not_refundable", nil)
		}
		return w.Line("card.terms.refundable", nil)
	}
	return fmt.Sprint(v)
}

// termWords is one term, as the card's terms line says it.
func termWords(w cli.Wording, key string, v interface{}, currency string) string {
	value := termValue(w, key, v, currency)
	switch key {
	case "terms.item", "terms.when", "terms.place":
		value = escapeSaid(value) // said inside the template's quotes
	case "recourse.refundable":
		return value
	case "terms.price_minor", "terms.deposit_minor":
		key = strings.TrimSuffix(key, "_minor")
	case "recourse.rail":
		key = "terms.rail"
	}
	return w.Line("card."+key, cli.V{"value": value})
}

// The terms line is one sentence a yes answers, so no term's own text may
// read as another term or start a line (evidencebook#1498). Text said inside
// a template's quotes is escaped; text said bare is quoted, the same way,
// when it could be read as part of the sentence.
var (
	isCurrencyCode = regexp.MustCompile(`^[A-Za-z]{3}$`)
	isMonthFirst   = regexp.MustCompile(`^[A-Z][a-z]{2} \d{1,2}, \d{4}$`)
)

// escapeSaid is s as said inside quotes: a backslash before a quote or a
// backslash, and every unprintable character (a line break) written out.
func escapeSaid(s string) string {
	var b strings.Builder
	runes := []rune(s)
	for i, r := range runes {
		switch {
		case r == '\\' || r == '"':
			b.WriteRune('\\')
			b.WriteRune(r)
		case !isSayable(runes, i):
			q := strconv.QuoteRuneToASCII(r)
			b.WriteString(q[1 : len(q)-1])
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func quoted(s string) string { return `"` + escapeSaid(s) + `"` }

// isSayable is whether a card says runes[i] as written: a letter, mark,
// number, punctuation, symbol or any space. A line break, control or bidi
// override is not. A zero-width joiner is only between two non-ASCII runes,
// and a variation selector only next to one, where emoji and several scripts
// spell with them; anywhere else they would be an unseen difference ("PayPal"
// and "PayPal" plus a joiner).
func isSayable(runes []rune, i int) bool {
	joins := func(r rune) bool { return r > unicode.MaxASCII && unicode.IsGraphic(r) && !unicode.IsSpace(r) }
	base := func(j int) bool {
		return j >= 0 && j < len(runes) && joins(runes[j]) && !unicode.Is(unicode.Variation_Selector, runes[j])
	}
	switch r := runes[i]; {
	case r == '\u200c' || r == '\u200d':
		return i > 0 && i+1 < len(runes) && joins(runes[i-1]) && joins(runes[i+1])
	case unicode.Is(unicode.Variation_Selector, r):
		return base(i-1) || base(i+1)
	default:
		return unicode.IsGraphic(r)
	}
}

func isPrintable(s string) bool {
	runes := []rune(s)
	for i := range runes {
		if !isSayable(runes, i) {
			return false
		}
	}
	return true
}

// bareSaid is a value said with no quotes around it: as written, unless it
// holds punctuation or an "and" that the list of terms is joined with.
func bareSaid(s string) string {
	if s != "" && isPrintable(s) && !strings.ContainsAny(s, `",()\`) && !slices.Contains(strings.Fields(s), "and") {
		return s
	}
	return quoted(s)
}

// wasSaid is an old text value inside "(was …)", which only a ")" ends. One
// that holds a ")" is quoted, and ends at its closing quote instead.
func wasSaid(s string) string {
	if s != "" && isPrintable(s) && !strings.Contains(s, ")") && !strings.HasPrefix(s, `"`) {
		return s
	}
	return quoted(s)
}

// wasValue is a term's agreed value as "(was …)" says it. A free-text term
// is its own words; every other value termValue already makes safe.
func wasValue(w cli.Wording, key string, v interface{}, currency string) string {
	value := termValue(w, key, v, currency)
	switch key {
	case "terms.item", "terms.when", "terms.place":
		return wasSaid(value)
	}
	return value
}

// termOpenings are the words each term of the built-in wording says before a
// value that may be quoted, and "dropping": a condition's name that starts
// like one would read as that term.
var termOpenings = []string{
	"the item", "the place", "the timing", "paying by", "paying in", "a price of", "a deposit of",
	"a delivery date of", "a due date of", "dropping",
}

// conditionName is a condition's key, spaced. One that would read as another
// term or hold the list's "and" is quoted as written instead.
func conditionName(key string) string {
	words := strings.Split(key, "_")
	name := strings.Join(words, " ")
	opens := func(opening string) bool { return name == opening || strings.HasPrefix(name, opening+" ") }
	if !tokenPattern.MatchString(key) || slices.Contains(words, "and") || slices.ContainsFunc(termOpenings, opens) {
		return quoted(key)
	}
	return name
}

// checkTerms are the terms a check is about: the proposal, on the agreed
// account where it states that it names none. What is evaluated, said on the
// card and covered by a yes reads them here, so all three mean one account.
func (s dealState) checkTerms(snap dealSnapshot) dealTerms {
	_, terms, _ := s.proposal(&snap)
	return s.namingNoAccount(&snap, terms)
}

// namingNoAccount is proposed, with the agreed account where the snapshot
// says it names none: not the deal's working one, which a yes since may have
// left behind.
func (s dealState) namingNoAccount(snap *dealSnapshot, proposed dealTerms) dealTerms {
	agreed := s.agreed.Conditions[bankAccountCondition]
	if snap == nil || snap.Terms == nil || agreed == "" {
		return proposed
	}
	if named, stated := snap.Terms.Conditions[bankAccountCondition]; !stated || strings.TrimSpace(named) != "" {
		return proposed
	}
	proposed.Conditions = maps.Clone(proposed.Conditions)
	if proposed.Conditions == nil {
		proposed.Conditions = map[string]string{}
	}
	proposed.Conditions[bankAccountCondition] = agreed
	return proposed
}

// paymentDue is what a payment's card asks to pay: the amount it states, or
// else the order's total, never a larger authorized maximum. nil with neither.
func paymentDue(snap dealSnapshot, terms dealTerms) *int64 {
	if snap.AmountMinor != nil {
		return snap.AmountMinor
	}
	total, _ := orderTotal(terms.PriceMinor, terms.Quantity)
	return total
}

// withDue is snap with the order's total as its amount, where the account
// heads the card and the payment states none: the question, the facts and the
// button then say one figure.
func (s dealState) withDue(snap dealSnapshot, r dealCheckResult) dealSnapshot {
	if _, first := s.cardAccount(snap, r); first && snap.AmountMinor == nil {
		_, proposed, _ := s.proposal(&snap)
		snap.AmountMinor = paymentDue(snap, proposed)
	}
	return snap
}

// cardAccount is what a payment's card says of the bank account before
// anything else (actionstate#4287): the account agreed and the one this
// payment goes to differ, cannot be told apart, or none is named.
type cardAccount struct {
	change      accountChange
	none, first bool
	// unconfirmed: the agreed account, which no yes has covered.
	unconfirmed bool
	// open: the person never confirmed the account it is compared with, so no
	// line calls that one agreed. sellers: the seller signed it.
	open, sellers bool
	// leftOpen: the person said they had not decided on it.
	leftOpen bool
	// endingOnly: the order's account, left open, is a full number and the
	// payment gives only the same ending.
	endingOnly bool
	// orderUnread: the order's account, left open, is not written as one
	// account number, so this payment's is compared with nothing.
	orderUnread bool
	was, now    string
}

func (s dealState) cardAccount(snap dealSnapshot, r dealCheckResult) (cardAccount, bool) {
	a, ok := s.cardAccountOf(snap, r)
	agreed := s.agreed.Conditions[bankAccountCondition]
	a.leftOpen = s.accountOpen
	a.open = agreed != "" && !s.accountByPerson()
	a.sellers = s.sellerTerms[bankAccountCondition] == agreed
	return a, ok
}

func (s dealState) cardAccountOf(snap dealSnapshot, r dealCheckResult) (cardAccount, bool) {
	if snap.Action != "pay" {
		return cardAccount{}, false
	}
	agreed := s.agreed.Conditions[bankAccountCondition]
	// No ending of a text no account is read from is shown to check against.
	if unreadAccount(agreed) {
		named := s.checkTerms(snap).Conditions[bankAccountCondition]
		_, now, _ := compareAccounts(named, named)
		if unreadAccount(named) {
			now = ""
		}
		if !s.accountOpen {
			return cardAccount{}, false
		}
		return cardAccount{orderUnread: true, now: now}, true
	}
	if accountNotCompared(s, snap) {
		_, was, _ := compareAccounts(agreed, agreed)
		return cardAccount{none: true, was: was}, was != ""
	}
	proposed := s.checkTerms(snap)
	named := proposed.Conditions[bankAccountCondition]
	if firstAccount(s, snap, proposed) {
		_, now, _ := compareAccounts(named, named)
		return cardAccount{first: true, now: now}, now != ""
	}
	if unreadAccount(named) {
		return cardAccount{}, false
	}
	if agreed != "" && sameAccountText(agreed, named) && pickPausedOn(r, agreedAccountField) {
		_, now, _ := compareAccounts(named, named)
		return cardAccount{unconfirmed: true, now: now}, now != ""
	}
	if agreed == "" || named == "" || sameAccountText(agreed, named) {
		return cardAccount{}, false
	}
	change, was, now := compareAccounts(agreed, named)
	if s.accountOpen && change == accountsAsWritten && was != "" && was == now {
		// The same ending twice, in other words, is the account left open.
		number := accountFingerprint.MatchString(agreed)
		return cardAccount{endingOnly: number, unconfirmed: !number, was: was, now: now}, true
	}
	return cardAccount{change: change, was: was, now: now}, change != accountsAsWritten
}

// line is one sentence about the account it is compared with, in the words for
// an account the person never confirmed where that is so.
func (a cardAccount) line(w cli.Wording, name string) string {
	key := "card.account." + name
	if a.open && !a.unconfirmed {
		key = "card.account.open." + name
	}
	if a.sellers && (a.unconfirmed || a.open && name != "left_open" && !strings.HasPrefix(name, "head")) {
		key += ".seller"
	}
	return w.Line(key, cli.V{"was": a.was, "now": a.now})
}

// lines are the sentences that open the card.
func (a cardAccount) lines(w cli.Wording) []string {
	return a.withLeftOpen(w, a.accountLines(w))
}

// withLeftOpen adds, where the payment names another account or none, that the
// order's own was left open by the person.
func (a cardAccount) withLeftOpen(w cli.Wording, lines []string) []string {
	if a.leftOpen && a.open && !a.unconfirmed && !a.orderUnread {
		lines = append(lines, a.line(w, "left_open"))
	}
	return lines
}

func (a cardAccount) accountLines(w cli.Wording) []string {
	switch {
	case a.first:
		return []string{w.Line("card.account.first", cli.V{"ending": a.now})}
	case a.unconfirmed:
		if a.leftOpen {
			return []string{a.line(w, "unconfirmed.left_open")}
		}
		return []string{a.line(w, "unconfirmed")}
	case a.orderUnread && a.now == "":
		return []string{w.Line("card.account.open.unread.none", nil)}
	case a.orderUnread:
		return []string{w.Line("card.account.open.unread", cli.V{"ending": a.now})}
	case a.none:
		return []string{a.line(w, "none")}
	case a.endingOnly:
		return []string{a.line(w, "head.unknown"), w.Line("card.account.ending_only", cli.V{"ending": a.now})}
	case a.change == accountSameEnding:
		return []string{a.line(w, "head"), w.Line("card.account.same", cli.V{"ending": a.now})}
	case a.change == accountFullNumber:
		return []string{a.line(w, "head.unknown"), w.Line("card.account.full", cli.V{"ending": a.now})}
	}
	return []string{a.line(w, "head"), a.line(w, "other")}
}

// sayAccount puts the account first on a payment's card. Where a yes can be
// given the account is the question, and what is bought opens the facts;
// where none can, its lines stand before the card's own question.
func sayAccount(w cli.Wording, state dealState, snap dealSnapshot, r dealCheckResult, payee, item, amount string, ask *cli.Ask) {
	a, ok := state.cardAccount(snap, r)
	if !ok {
		return
	}
	lines := a.lines(w)
	if a.none {
		// The reason would say again what the first line says.
		same := w.Line("card.why.terms_not_compared", cli.V{"what": agreedWords(bankAccountCondition)})
		ask.Why = slices.DeleteFunc(ask.Why, func(why string) bool { return why == same })
	}
	// Where only the ending was agreed, the card cannot tell that anything
	// changed, and where the person agreed to no account, nothing they agreed to
	// did: it does not say so unless another term did.
	unknown := a.change == accountFullNumber
	if (unknown || a.open) && !slices.ContainsFunc(r.Differences, func(d dealDifference) bool {
		return d.Rule == "terms_changed" && d.Field != "conditions."+bankAccountCondition
	}) {
		changed := w.Line("card.why.terms_changed", nil)
		ask.Why = slices.DeleteFunc(ask.Why, func(why string) bool { return why == changed })
	}
	join := func(more ...string) { ask.Question = strings.Join(append(lines, more...), "\n") }
	switch {
	case !slices.ContainsFunc(r.Options, func(o dealOption) bool { return o.ID == "proceed" }):
		// No payment is offered, so no sentence speaks of paying: the call
		// is to check the account.
		if a.none {
			lines = a.withLeftOpen(w, []string{a.line(w, "none.check")})
			join(ask.Question)
		} else {
			join(w.Line("card.account.call.check", cli.V{"payee": payee}), ask.Question)
		}
		return
	case amount == "":
		join(ask.Question)
		return
	case a.orderUnread && a.now == "":
		join(w.Line("card.account.question.open", cli.V{"amount": amount}))
		ask.Facts = leadFacts(ask.Facts, payee, item)
		return
	case a.none:
		if a.open {
			join(w.Line("card.account.question", cli.V{"amount": amount, "now": a.was}))
		} else {
			join(w.Line("card.account.question.agreed", cli.V{"amount": amount, "was": a.was}))
		}
		// This question names neither, so the facts open with both.
		ask.Facts = leadFacts(ask.Facts, payee, item)
		return
	}
	question := w.Line("card.account.question", cli.V{"amount": amount, "now": a.now})
	if a.change == accountSameEnding {
		question = w.Line("card.account.question.same", cli.V{"amount": amount})
	}
	next := "card.account.replaces"
	if unknown {
		question = w.Line("card.account.question.this", cli.V{"amount": amount})
		next = "card.account.becomes.full"
	}
	if a.open && !unknown {
		next = "card.account.becomes" // nothing agreed is replaced
	}
	if a.first {
		question = w.Line("card.account.question.this", cli.V{"amount": amount})
		next = "card.account.becomes"
	}
	ask.Question = strings.Join(append(lines, w.Line("card.account.call", cli.V{"payee": payee}), question), "\n")
	ask.Facts = leadFacts(ask.Facts, item)
	if !a.unconfirmed {
		ask.Next = strings.TrimSpace(ask.Next + " " + w.Line(next, nil))
	}
}

// leadFacts is facts with what is bought, and from whom, ahead of it.
func leadFacts(facts string, lead ...string) string {
	all := append(slices.DeleteFunc(lead, func(v string) bool { return v == "" }), facts)
	return strings.TrimSuffix(strings.Join(all, " · "), " · ")
}
