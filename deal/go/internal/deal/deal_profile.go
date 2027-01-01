package deal

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/action-state-group/actionstate/deal/go/dealcheck"
	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"golang.org/x/text/cases"
)

// boundsText adds an intent's commercial-bounds/v0 document to the texts its
// step commits to, when it states a floor.
func boundsText(t map[string]string, i dealIntent) {
	if i.MinTotalMinor != nil {
		t["bounds"] = commercialBoundsText(*i.MinTotalMinor)
	}
}

// The texts a step commits to, by nonce name. Each gets its own nonce.
func dealTexts(ev dealEvent) map[string]string {
	t := map[string]string{}
	switch {
	case ev.Open != nil:
		t["verbatim"] = ev.Open.Intent.Verbatim
		boundsText(t, ev.Open.Intent)
		intentTexts(t, ev.Open.Intent)
		if ev.Kind == "sale" {
			t["item_ref"] = ev.Open.ItemRef
		}
		// A step sealed before claims were committed carries them in the
		// clear, so they are no committed text of it.
		if ev.ClaimCommit != "" {
			for i, c := range ev.Open.Claims {
				claimTexts(t, c, fmt.Sprintf("claim_text_%d", i), fmt.Sprintf("claim_source_%d", i))
			}
		}
	case ev.Claim != nil:
		if ev.ClaimCommit != "" {
			claimTexts(t, *ev.Claim, "claim_text", "claim_source")
		}
	case ev.Intent != nil:
		t["verbatim"] = ev.Intent.Verbatim
		boundsText(t, *ev.Intent)
		intentTexts(t, *ev.Intent)
		if ev.Seller != nil {
			t["seller_name"] = ev.Seller.Name
			if ev.Seller.Domain != "" {
				t["seller_domain"] = ev.Seller.Domain
			}
		}
	case ev.AgentMove != nil:
		agentMoveTexts(t, *ev.AgentMove)
	case ev.Message != nil:
		t["content"] = ev.Message.Text
	case ev.Evidence != nil:
		if ev.Evidence.Detail != "" {
			t["detail"] = ev.Evidence.Detail
		}
		if ev.Evidence.Email != nil && ev.Evidence.Email.Parsed.OrderID != "" {
			t["order_id"] = ev.Evidence.Email.Parsed.OrderID
		}
		if ev.Evidence.Obligation != nil && ev.Evidence.Obligation.Terms != "" {
			t["terms"] = ev.Evidence.Obligation.Terms
		}
		if w := ev.Evidence.Wrapped; w != nil && w.Headers != nil {
			t["carrier_headers"] = headersText(w.Headers)
		}
	case ev.Snapshot != nil && (ev.Snapshot.Description != "" || ev.Snapshot.ItemRef != "" || ev.Snapshot.Representing != nil || ev.Snapshot.Posting != nil):
		if ev.Snapshot.Description != "" {
			t["description"] = ev.Snapshot.Description
		}
		if ev.Snapshot.ItemRef != "" {
			t["item_ref"] = ev.Snapshot.ItemRef
		}
		if rp := ev.Snapshot.Representing; rp != nil {
			t["representing_text"] = rp.Text
			if rp.Source != "" {
				t["representing_source"] = rp.Source
			}
		}
		if p := ev.Snapshot.Posting; p != nil {
			t["posting_text"] = p.Text
		}
	case ev.Check != nil && ev.Check.Card != "":
		t["card"] = ev.Check.Card
	case ev.Approval != nil && ev.Approval.Approver == "user":
		t["said"] = ev.Approval.Said
	case ev.Thread != nil:
		t["thread_ref"] = ev.Thread.ThreadID
	case ev.ThreadOpened != nil:
		t["task_authority"] = ev.ThreadOpened.TaskAuthority
	case ev.SaleCut != nil:
		for i, h := range ev.SaleCut.Heads {
			t[fmt.Sprintf("head_%d", i)] = h.Head
		}
	case ev.TaskAuthority != nil:
		t["verbatim"] = ev.TaskAuthority.Verbatim
		boundsText(t, *ev.TaskAuthority)
		if ev.TaskAuthority.Confirmed != "" {
			t["confirmed"] = ev.TaskAuthority.Confirmed
		}
		if ev.TaskAuthority.Rendered != "" {
			t["rendered"] = ev.TaskAuthority.Rendered
		}
		if ev.SaleAuthority != "" {
			t["sale_authority"] = ev.SaleAuthority
		}
	case ev.Acceptance != nil:
		t["accepted_words"] = ev.Acceptance.Words
	case ev.Platform != nil:
		t["displayed_text"] = ev.Platform.DisplayedText
		if ev.Platform.UserText != "" {
			t["returned_user_text"] = ev.Platform.UserText
		}
	case ev.Act != nil:
		if ev.Act.Reference != "" {
			t["reference"] = ev.Act.Reference
		}
		if ev.Act.Description != "" {
			t["description"] = ev.Act.Description
		}
	case ev.Outcome != nil && ev.Outcome.Note != "":
		t["note"] = ev.Outcome.Note
	case ev.Disclosure != nil:
		// Each disclosed value is committed, never recorded.
		for i, f := range ev.Disclosure.Fields {
			t[fmt.Sprintf("value_%d", i)] = f.Value
		}
	}
	// A materiality predicate's name and version describe the user's own
	// policy: committed, never recorded; the digest alone says which applied.
	var m dealcheck.DealMateriality
	if ev.Open != nil {
		m = ev.Open.Materiality
	} else if ev.Check != nil {
		m = ev.Check.Materiality
	}
	if m.Name != "" {
		t["materiality"] = materialityLabelText(m)
	}
	return t
}

// dealLocalValues are the raw values the pre-seal scan must never find in a
// record: every identifier seen in the deal and every committed text long
// enough not to collide with a token.
func dealLocalValues(events []sealedEvent, ev dealEvent) []string {
	return localValuesBut(events, ev, "")
}

// localValuesBut is dealLocalValues without item as a name an agent move
// committed to (an option, or the item it chose), in any letter case, as the
// scan reads it. The same text held for any other reason is still listed.
func localValuesBut(events []sealedEvent, ev dealEvent, item string) []string {
	var out []string
	add := func(e dealEvent) {
		var whos []dealWho
		switch {
		case e.Open != nil:
			whos = append(whos, e.Open.Who)
		case e.Message != nil && e.Message.Who != nil:
			whos = append(whos, *e.Message.Who)
		case e.Evidence != nil && (e.Evidence.Who != nil || len(e.Evidence.SettlementAccounts) > 0):
			if e.Evidence.Who != nil {
				whos = append(whos, *e.Evidence.Who)
			}
			out = append(out, e.Evidence.SettlementAccounts...)
		case e.Change != nil && e.Change.Who != nil:
			whos = append(whos, *e.Change.Who)
		case e.Snapshot != nil && e.Snapshot.Who != nil:
			whos = append(whos, *e.Snapshot.Who)
		case e.Act != nil && e.Act.Payee != "":
			whos = append(whos, dealWho{Payee: e.Act.Payee})
		case e.Intent != nil && e.Intent.Who != nil:
			whos = append(whos, *e.Intent.Who)
		case e.AgentMove != nil:
			if e.AgentMove.Who != nil {
				whos = append(whos, *e.AgentMove.Who)
			}
			for _, o := range e.AgentMove.Options {
				if o.Who != nil {
					whos = append(whos, *o.Who)
				}
			}
		case e.Disclosure != nil:
			if e.Disclosure.Who != nil {
				whos = append(whos, *e.Disclosure.Who)
			}
			// A disclosed value never reaches a record, however short.
			for _, f := range e.Disclosure.Fields {
				if len(strings.TrimSpace(f.Value)) >= 5 {
					out = append(out, strings.TrimSpace(f.Value))
				}
			}
		}
		for _, w := range whos {
			for _, f := range whoFields(w) {
				if f.value != "" {
					out = append(out, f.value)
				}
			}
		}
		for name, text := range dealTexts(e) {
			if item != "" && sameItemName(text, item) && agentItemName(e, name) {
				continue
			}
			// A tapped button's label is the person's words, and this approval's record
			// states that label in the clear in shown_options: only this step's own
			// words, only where they equal the sealed label; every other copy of them
			// stays a local value.
			if e.Approval != nil && e.Approval == ev.Approval && name == "said" && e.Approval.ShownOptions[e.Approval.Choice] != "" && sameItemName(text, e.Approval.ShownOptions[e.Approval.Choice]) {
				continue
			}
			if len(text) >= 24 {
				out = append(out, text)
				// Spaces round a name do not hide it where it is copied.
				if trimmed := strings.TrimSpace(text); trimmed != text && len(trimmed) >= 24 {
					out = append(out, trimmed)
				}
			}
		}
	}
	for _, se := range events {
		add(se.Event)
	}
	add(ev)
	return out
}

// itemFold is full Unicode case folding, as the record scan compares a local
// value with a record's text (Straße and STRASSE are one name).
var itemFold = cases.Fold()

// agentItemName reports whether the committed text called name is an item
// name of an agent move.
func agentItemName(e dealEvent, name string) bool {
	// The user's own words that are only the item's name: it is the selection's
	// name, which a later record states in the clear (evidencebook#1067).
	if e.Intent != nil && e.Intent.AskedItemCommitted || e.Intent != nil && e.Intent.AskedOption > 0 {
		return name == "verbatim" || name == "asked_item"
	}
	if e.Open != nil && (e.Open.Intent.AskedItemCommitted || e.Open.Intent.AskedOption > 0) {
		return name == "verbatim" || name == "asked_item"
	}
	if e.AgentMove == nil {
		return false
	}
	return e.AgentMove.Move == moveChose && name == "item" ||
		e.AgentMove.Move == moveOptions && strings.HasPrefix(name, "option_")
}

// scanPastToldPlace is scanPastOwnLinks, except that the place in a
// check's own terms may hold an address noted as given to the counterparty
// (actionstate#4288). A check states that place in the clear with or without
// the disclosure note, so the note alone does not refuse it. Only that member
// and only those values are read past: every other private value is still
// looked for in the place, and every value in the rest of the record.
func scanPastToldPlace(payload []byte, events []sealedEvent, ev dealEvent) error {
	if ev.Snapshot == nil || ev.Snapshot.Terms == nil {
		return scanPastOwnLinks(payload, events, ev)
	}
	place := ev.Snapshot.Terms.Place
	told := toldPlaces(events, place)
	if len(told) == 0 {
		return scanPastOwnLinks(payload, events, ev)
	}
	rest, err := withPlaceBlank(payload)
	if err != nil {
		return err
	}
	if err := dealprofile.CheckKnown(json.RawMessage(payload), nil, knownShopTerms(payload, events)); err != nil {
		return err
	}
	others := slices.Clone(events)
	for i, se := range others {
		if se.Event.Disclosure == nil {
			continue
		}
		// A disclosed value is looked for here, however short, though a short
		// one only as words of its own ("Al" is not in "Calder"): the address
		// no longer refuses the place they are in.
		d := *se.Event.Disclosure
		var long []dealDisclosureField // the scan below looks for these as well
		for _, f := range d.Fields {
			v := strings.TrimSpace(f.Value)
			if placeClasses[f.Class] && told[itemFold.String(v)] {
				continue
			}
			if v != "" && holdsWords(place, v) {
				return &dealprofile.StageError{Stage: dealprofile.StagePersonalData, Detail: "raw local-store identifier at $.body.terms.place"}
			}
			if utf8.RuneCountInString(v) >= 5 {
				long = append(long, f)
			}
		}
		d.Fields = long
		others[i].Event.Disclosure = &d
	}
	alone := map[string]any{"body": map[string]any{"terms": map[string]any{"place": place}}}
	if err := dealprofile.CheckText(alone, dealLocalValues(others, ev)); err != nil {
		return err
	}
	return scanPastOwnLinks(rest, events, ev)
}

// holdsWords reports whether text holds value in any letter case; a value of
// fewer than five letters only where no letter or digit adjoins it.
func holdsWords(text, value string) bool {
	long := utf8.RuneCountInString(value) >= 5 // before folding, which can add letters
	text, value = itemFold.String(text), itemFold.String(value)
	if long {
		return strings.Contains(text, value)
	}
	word := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) }
	for at := 0; ; {
		i := strings.Index(text[at:], value)
		if i < 0 {
			return false
		}
		start, end := at+i, at+i+len(value)
		before, _ := utf8.DecodeLastRuneInString(text[:start])
		after, _ := utf8.DecodeRuneInString(text[end:])
		if !word(before) && !word(after) {
			return true
		}
		_, size := utf8.DecodeRuneInString(text[start:])
		at = start + size
	}
}

// placeClasses are the classes of a disclosed value that is a place.
var placeClasses = map[string]bool{"home_address": true, "address": true, "pickup_location": true, "pickup_area": true}

// toldPlaces are the addresses noted as given to the counterparty that place
// holds, case folded, as the scan compares them.
func toldPlaces(events []sealedEvent, place string) map[string]bool {
	place = itemFold.String(place)
	told := map[string]bool{}
	for _, se := range events {
		d := se.Event.Disclosure
		if d == nil || d.To != "" && d.To != "counterparty" {
			continue
		}
		for _, f := range d.Fields {
			if v := itemFold.String(strings.TrimSpace(f.Value)); placeClasses[f.Class] && v != "" && strings.Contains(place, v) {
				told[v] = true
			}
		}
	}
	return told
}

// withPlaceBlank is a check's record with "-" for the place in its terms, so
// that the terms stay valid.
func withPlaceBlank(payload []byte) ([]byte, error) {
	var record map[string]any
	dec := json.NewDecoder(bytes.NewReader(payload))
	dec.UseNumber()
	if err := dec.Decode(&record); err != nil {
		return nil, err
	}
	body, _ := record["body"].(map[string]any)
	if terms, _ := body["terms"].(map[string]any); terms["place"] != nil {
		terms["place"] = "-"
	}
	raw, err := json.Marshal(record)
	if err != nil {
		return nil, err
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	return canonical.JCS(doc)
}

// itemSlots are the body members under which the record builder writes an item
// in the clear (termsBody): the terms of a check, an opening or a changed
// detail, what a close says was delivered, and what a user's intent asks for.
// Each states it as its member "item"; nothing else does, so a condition the
// caller names "item" is not a slot.
var itemSlots = []string{"terms", "delivered", "asked"}

// scanPastOwnLinks is scanLocalValues, except that a check repeating a link
// the deal was opened on, or the refund link of the counter-offer the holder
// accepted, has the shop's own origin in it read past
// (withoutOwnLinkOrigins). Every other check, the schema's included,
// reads the record as it is sealed.
func scanPastOwnLinks(payload []byte, events []sealedEvent, ev dealEvent) error {
	cut, changed, err := withoutOwnLinkOrigins(payload, events, ev)
	if err != nil {
		return err
	}
	cut, terms, own, err := shopRefundTerms(cut, events, ev)
	if err != nil {
		return err
	}
	if err := checkOwnValues(payload, events, own); err != nil {
		return err
	}
	if !changed && !terms {
		return scanLocalValues(payload, events, ev)
	}
	if err := dealprofile.CheckKnown(json.RawMessage(payload), nil, knownShopTerms(payload, events)); err != nil {
		return err
	}
	var se *dealprofile.StageError
	if err := scanLocalValues(cut, events, ev); err != nil && !(errors.As(err, &se) && se.Stage == dealprofile.StageSchema) {
		return err
	}
	return nil
}

// ownOrigin is how a link to the shop's own published page starts, as the link
// writes it: https on its one domain, or plain http at a test shop on this
// machine, which has no https. "" when the link is anything else. The origin is
// compared parsed, so a host that only holds the domain (as a prefix, a suffix
// or userinfo) is not the shop's.
func ownOrigin(link, domain string) string {
	u, err := url.Parse(link)
	if domain == "" || err != nil || u.User != nil || !strings.EqualFold(u.Hostname(), domain) {
		return ""
	}
	origin := u.Scheme + "://" + u.Host
	https := u.Scheme == "https" && (u.Port() == "" || u.Port() == "443")
	local := u.Scheme == "http" && u.Port() == "" && isTestShop(strings.ToLower(origin))
	if !https && !local || len(link) < len(origin) || !strings.EqualFold(link[:len(origin)], origin) {
		return ""
	}
	return link[:len(origin)]
}

// withoutOwnLinkOrigins is a check's record as its local values are read: a
// condition that is one link, the very one the deal's opening terms or the
// accepted counter-offer (withCounterLink) state in the same member and on the
// shop's own origin (ownOrigin), is the shop's
// published page, so that origin, and nothing else, is cut from that one member
// (actionstate#4369, #4560). The rest of the address is still read, and a link
// that holds a private value reaching past the origin isn't cut at all. The
// shop's refund sentences have a rule of their own (shopRefundTerms).
func withoutOwnLinkOrigins(payload []byte, events []sealedEvent, ev dealEvent) ([]byte, bool, error) {
	var record map[string]interface{}
	dec := json.NewDecoder(bytes.NewReader(payload))
	dec.UseNumber()
	if err := dec.Decode(&record); err != nil {
		return nil, false, err
	}
	body, _ := record["body"].(map[string]interface{})
	terms, _ := body["terms"].(map[string]interface{})
	conditions, _ := terms["conditions"].(map[string]interface{})
	if action := body["action"]; action != "pay" && action != "commit" || len(events) == 0 || events[0].Event.Open == nil {
		return payload, false, nil
	}
	domain, changed := onlyDomain(events), false
	var private []string
	for name, value := range conditions {
		link, _ := value.(string)
		if name == refundTermsCondition || link == "" || !events[0].Event.Open.statesLink(name, link) || strings.ContainsFunc(link, unicode.IsSpace) {
			continue
		}
		origin := ownOrigin(link, domain)
		if origin == "" {
			continue
		}
		if private == nil {
			private = dealLocalValues(events, ev)
		}
		whole, own := itemFold.String(link), itemFold.String(origin)
		if slices.ContainsFunc(private, func(v string) bool {
			v = itemFold.String(v)
			return strings.Contains(whole, v) && !strings.Contains(own, v)
		}) {
			continue
		}
		conditions[name], changed = link[len(origin):], true
	}
	if !changed {
		return payload, false, nil
	}
	raw, err := json.Marshal(record)
	if err != nil {
		return nil, false, err
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, false, err
	}
	cut, err := canonical.JCS(doc)
	return cut, true, err
}

// scanLocalValues runs the profile's record checks against the deal's local
// values, with one exemption (evidencebook#1067): an item slot whose whole
// value is the deal's current selection (the item chosen or picked last, this
// step's own pick included), compared in any letter case, may hold it, so a
// long name the agent picked stops nothing about that thing. It is checked as
// two reads of the record: the whole record against every other value, then the
// record without those slots' item against every value. A log whose state
// cannot be read, such as a sale's, gets no exemption.
func scanLocalValues(payload []byte, events []sealedEvent, ev dealEvent) error {
	all, known := dealLocalValues(events, ev), knownShopTerms(payload, events)
	full := func() error { return dealprofile.CheckKnown(json.RawMessage(payload), all, known) }
	var record map[string]interface{}
	dec := json.NewDecoder(bytes.NewReader(payload))
	dec.UseNumber()
	if err := dec.Decode(&record); err != nil {
		return err
	}
	body, _ := record["body"].(map[string]interface{})
	selected := currentSelection(events, ev)
	if selected == "" {
		return full()
	}
	found := false
	for _, slot := range itemSlots {
		m, _ := body[slot].(map[string]interface{})
		if item, ok := m["item"].(string); ok && sameItemName(item, selected) {
			delete(m, "item")
			found = true
		}
	}
	if !found {
		return full()
	}
	if err := dealprofile.CheckKnown(json.RawMessage(payload), localValuesBut(events, ev, selected), known); err != nil {
		return err
	}
	raw, err := json.Marshal(record)
	if err != nil {
		return err
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	rest, err := canonical.JCS(doc)
	if err != nil {
		return err
	}
	// The schema was checked on the record as sealed, above.
	var se *dealprofile.StageError
	if err := dealprofile.CheckKnown(json.RawMessage(rest), all, known); err != nil && !(errors.As(err, &se) && se.Stage == dealprofile.StageSchema) {
		return err
	}
	return nil
}

// currentSelection is the item chosen or picked last, with ev's own pick when
// ev is the user's intent; "" when there is none or the log's state cannot be
// read (it does not start with a deal's opening).
func currentSelection(events []sealedEvent, ev dealEvent) string {
	if ev.Kind == "intent" {
		events = append(slices.Clone(events), sealedEvent{Event: ev})
	}
	if len(events) == 0 || events[0].Event.Open == nil {
		return ""
	}
	state, err := foldDeal(events)
	if err != nil {
		return ""
	}
	return state.agreed.Item
}

// counterpartyProfileBlock is the sealed shape of a payee's profile-scoped
// fingerprint, the same in a counterparty_profile record and in a rules
// checker's input.
func counterpartyProfileBlock(payee string) map[string]interface{} {
	return map[string]interface{}{"fp_alg": dealprofile.ProfileFPAlg, "ids": map[string]interface{}{"payee": payee}}
}

func digestRef(d string) map[string]interface{} {
	return map[string]interface{}{"type": dealprofile.RecordRef, "digest_alg": "SHA-256", "digest": d}
}

func relRef(rel, d string) map[string]interface{} {
	r := digestRef(d)
	r["rel"] = rel
	return r
}

// snapshotCounterpartyIDs is the counterparty a check (snapshot) step seals:
// the one it names, or, on a sale's thread opened for one buyer, that buyer,
// with exactly the keyed fingerprints the thread's opening sealed (first
// contact, its payee read as its name when it names none). Empty when it is
// about no one.
func snapshotCounterpartyIDs(key []byte, events []sealedEvent, ev dealEvent) map[string]interface{} {
	if sn := ev.Snapshot; sn != nil && sn.Who != nil {
		return counterpartyIDs(key, *sn.Who)
	}
	if len(events) == 0 {
		return nil
	}
	if open := events[0].Event.Open; ev.ThreadCounterparty != "" && open != nil && open.Sale != "" {
		first := open.Who
		if first.Payee == "" {
			first.Payee = first.Name
		}
		return counterpartyIDs(key, first)
	}
	return nil
}

// actSnapshot is the check (snapshot) step an act rests on: the verdict it
// is authorized by, directly or through the approval of that verdict, and
// the snapshot the verdict checks.
func actSnapshot(events []sealedEvent, authorizedBy string) (sealedEvent, bool) {
	verdict := authorizedBy
	for _, se := range events {
		if a := se.Event.Approval; se.CapsuleID == authorizedBy && a != nil {
			verdict = a.Check
		}
	}
	var snapshot string
	for _, se := range events {
		if c := se.Event.Check; se.CapsuleID == verdict && c != nil {
			snapshot = c.Snapshot
		}
	}
	for _, se := range events {
		if se.CapsuleID == snapshot && se.Event.Kind == "snapshot" && se.Event.Snapshot != nil {
			return se, true
		}
	}
	return sealedEvent{}, false
}

// counterpartyIDs fingerprints every identifier that can be normalized. One
// that cannot is not recorded; it stays local.
func counterpartyIDs(key []byte, w dealWho) map[string]interface{} {
	ids := map[string]interface{}{}
	for _, f := range whoFields(w) {
		if f.value == "" {
			continue
		}
		if fp, err := dealprofile.Fingerprint(key, f.key, f.value); err == nil {
			ids[f.key] = fp
		}
	}
	return ids
}

func termsBody(t dealTerms) map[string]interface{} {
	m := map[string]interface{}{}
	set := func(k, v string) {
		if v != "" {
			m[k] = v
		}
	}
	set("item", t.Item)
	set("currency", t.Currency)
	set("when", t.When)
	set("place", t.Place)
	set("handover", t.Handover)
	if t.Quantity != 0 {
		m["quantity"] = t.Quantity
	}
	if t.PriceMinor != nil {
		m["price_minor"] = *t.PriceMinor
	}
	if t.DepositMinor != nil {
		m["deposit_minor"] = *t.DepositMinor
	}
	if len(t.Conditions) > 0 {
		m["conditions"] = t.Conditions
	}
	return m
}

func recourseBody(r dealRecourse) map[string]interface{} {
	m := map[string]interface{}{}
	if r.Rail != "" {
		m["rail"] = normRail(r.Rail)
	}
	if r.Refundable != nil {
		m["refundable"] = *r.Refundable
	}
	return m
}

var tokenPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

// asToken makes a rule id, note or source a profile token.
func asToken(s, fallback string) string {
	t := strings.Trim(nonToken.ReplaceAllString(strings.ToLower(strings.TrimSpace(s)), "_"), "_")
	if tokenPattern.MatchString(t) {
		return t
	}
	return fallback
}

var nonToken = regexp.MustCompile(`[^a-z0-9]+`)

func differencesBody(ds []dealDifference) []interface{} {
	out := make([]interface{}, 0, len(ds))
	for _, d := range ds {
		q := d.Question
		if q == "remote" {
			q = "safety"
		}
		m := map[string]interface{}{"question": q, "rule": asToken(d.Rule, "remote_pause")}
		if d.Field != "" {
			m["field"] = d.Field
		}
		out = append(out, m)
	}
	return out
}

func actionBody(a dealAct, currency string, commit func(string) (string, error)) (map[string]interface{}, error) {
	m := map[string]interface{}{"action": a.Action}
	if a.AmountMinor != nil {
		m["amount_minor"] = *a.AmountMinor
		cur := a.Currency
		if cur == "" {
			cur = currency
		}
		if cur != "" {
			m["currency"] = cur
		}
	}
	if a.Rail != "" {
		m["rail"] = normRail(a.Rail)
	}
	if a.Direction != "" {
		m["direction"] = a.Direction
	}
	if a.FeeMinor != nil {
		m["fee_minor"] = *a.FeeMinor
	}
	for name, field := range map[string]string{"reference": "reference_commitment", "description": "description_commitment"} {
		if (name == "reference" && a.Reference == "") || (name == "description" && a.Description == "") {
			continue
		}
		c, err := commit(name)
		if err != nil {
			return nil, err
		}
		m[field] = c
	}
	return m, nil
}

// limitSetBody is a version of the user's limits as a record carries it:
// allowed absent means no restriction, present and empty means nothing is
// allowed yet.
func limitSetBody(l dealLimitSet) map[string]interface{} {
	m := map[string]interface{}{}
	if l.MaxTotalMinor != nil {
		m["max_total_minor"] = *l.MaxTotalMinor
	}
	if l.BoundsCommitment != "" {
		m["bounds_commitment"] = l.BoundsCommitment
	}
	if l.Allowed != nil {
		m["allowed"] = l.Allowed
	}
	if l.OrderedRepresentations != nil {
		m["ordered_representations"] = *l.OrderedRepresentations
	}
	if len(l.Delegated) > 0 {
		m["delegated"] = l.Delegated
	}
	return m
}

// rulesBody is what a verdict record carries about the profile's rules.
func rulesBody(r dealRules) (map[string]interface{}, error) {
	// No words the checker wrote are sealed in the clear: why it was not
	// evaluated is a token, and a finding is its id, verdict, limit and
	// value. The card the user saw, with every reason, is committed to.
	m := map[string]interface{}{"status": r.Status}
	for k, v := range map[string]string{"cause": r.Cause, "ruleset_id": r.RulesetID, "kind": r.Kind, "definition_digest": r.DefinitionDigest,
		"checker_sha256": r.CheckerSHA256, "verdict": r.Verdict} {
		if v != "" {
			m[k] = v
		}
	}
	if r.Status == "evaluated" {
		findings := make([]interface{}, len(r.Findings))
		for i, f := range r.Findings {
			fm := map[string]interface{}{"id": f.ID, "verdict": f.Verdict}
			if f.Check != "" {
				fm["check"] = f.Check
			}
			if f.Disposition != "" {
				fm["disposition"] = f.Disposition
			}
			for k, raw := range map[string]json.RawMessage{"limit": f.Limit, "value": f.Value} {
				if len(raw) == 0 {
					continue
				}
				decoder := json.NewDecoder(bytes.NewReader(raw))
				decoder.UseNumber()
				var v interface{}
				if err := decoder.Decode(&v); err != nil {
					return nil, err
				}
				fm[k] = v
			}
			findings[i] = fm
		}
		m["findings"] = findings
		if h := r.History; h != nil {
			m["history"] = map[string]interface{}{"days": h.Days, "acts": h.Acts, "complete": h.Complete}
		}
		// The tier as the checker reported it; "not_stated" when it did not
		// say, which reads as judged.
		m["tier"] = r.Tier
		if r.Tier == "" {
			m["tier"] = "not_stated"
		}
		if r.Grade != "" {
			m["grade"] = r.Grade
		}
	}
	return m, nil
}

// materialityBody is a materiality predicate as a record carries it: its
// digest, and a commitment to its name and version when there is one. A
// verdict sealed before the name and version were committed (with no nonce
// for them) carries them in the clear, and re-derives so.
func materialityBody(m dealcheck.DealMateriality, nonces map[string]string, commit func(string) (string, error)) (map[string]interface{}, error) {
	mb := map[string]interface{}{"digest": m.Digest}
	switch {
	case m.Name == "":
	case nonces["materiality"] != "":
		c, err := commit("materiality")
		if err != nil {
			return nil, err
		}
		mb["label_commitment"] = c
	default:
		mb["name"], mb["version"] = m.Name, m.Version
	}
	return mb, nil
}

// materialityLabelText is the text a materiality label commitment binds: the
// JCS bytes of the predicate's name and version.
func materialityLabelText(m dealcheck.DealMateriality) string {
	b, err := canonical.JCS(map[string]interface{}{"name": m.Name, "version": m.Version})
	if err != nil {
		return ""
	}
	return string(b)
}

func intentBody(i dealIntent, commit func(string) (string, error)) (map[string]interface{}, error) {
	c, err := commit("verbatim")
	if err != nil {
		return nil, err
	}
	m := map[string]interface{}{"verbatim_commitment": c}
	if i.PartyRole != "" {
		m["party_role"] = i.PartyRole
	}
	asked := termsBody(i.Asked)
	if i.AskedOption > 0 || i.AskedItemCommitted {
		// The item's name is the user's own committed words: the record
		// carries the shown option's place, or a commitment to the name where
		// no shown option names it, never the words in the clear.
		delete(asked, "item")
		if i.AskedOption > 0 {
			m["asked_option"] = i.AskedOption
		} else if m["asked_item_commitment"], err = commit("asked_item"); err != nil {
			return nil, err
		}
	}
	if len(asked) > 0 {
		m["asked"] = asked
	}
	if i.MaxTotalMinor != nil {
		m["max_total_minor"] = *i.MaxTotalMinor
	}
	if i.MinTotalMinor != nil {
		// The floor itself stays on this device: only its commitment.
		if m["bounds_commitment"], err = commit("bounds"); err != nil {
			return nil, err
		}
	}
	if i.Allowed != nil { // present and empty: nothing is allowed yet
		m["allowed"] = i.Allowed
	}
	if i.OrderedRepresentations != nil { // present and empty: nothing ordered
		m["ordered_representations"] = *i.OrderedRepresentations
	}
	if len(i.Delegated) > 0 {
		m["delegated"] = i.Delegated
		if m["delegated_commitment"], err = commit("delegated"); err != nil {
			return nil, err
		}
	}
	return m, nil
}

// merchantEmailBody is what a record says about a sealed merchant email: the
// digest of the exact bytes, the digest of the key records it was checked
// against and where they came from, the DKIM result, and the parsed amounts.
// The message itself, its addresses and its order id stay on the device.
func merchantEmailBody(m *merchantEmail, first dealWho, commit func(string) (string, error)) (map[string]interface{}, error) {
	keys, err := keyRecordsDigest(m.Keys)
	if err != nil {
		return nil, err
	}
	out := map[string]interface{}{
		"message_digest": emailDigest(m.Raw), "key_records_digest": keys, "key_source": m.KeySource,
		"dkim": m.DKIM.Result, "merchant_signed": m.DKIM.Merchant, "dmarc_policy": m.DKIM.Policy,
	}
	if m.Resolver != "" {
		// How the records were read; the endpoint URL stays on the device.
		out["key_resolver"], out["key_dnssec"] = m.Resolver, m.DNSSEC
	}
	if d, err := m.DMARC.digest(); err != nil {
		return nil, err
	} else if d != "" {
		out["dmarc_record_digest"] = d
		out["dmarc_source"] = m.DMARC.Source
	}
	if same, known := signerMatchesBaseline(m.DKIM, first); known {
		out["signer_matches_baseline"] = same
	}
	parsed := map[string]interface{}{"method": "heuristic"}
	p := m.Parsed
	if p.TotalMinor != nil {
		parsed["total_minor"] = *p.TotalMinor
	}
	if p.Currency != "" {
		parsed["currency"] = p.Currency
	}
	if p.CancelBy != "" {
		parsed["cancel_by"] = p.CancelBy
	}
	if p.SentAt != "" {
		parsed["sent_at"] = p.SentAt
	}
	if len(p.Items) > 0 {
		parsed["item_count"] = int64(len(p.Items))
	}
	if p.Kind != "" {
		parsed["kind"] = p.Kind
	}
	if p.OrderID != "" {
		if parsed["order_id_commitment"], err = commit("order_id"); err != nil {
			return nil, err
		}
	}
	out["parsed"] = parsed
	return out, nil
}

// signerMatchesBaseline compares the domain behind a passing signature with
// the counterparty's domain (or email domain) from first contact. known is
// false when first contact named neither, or nothing passed.
func signerMatchesBaseline(v merchantEmailVerdict, first dealWho) (same, known bool) {
	signer := v.signer()
	if signer == "" {
		return false, false
	}
	for _, raw := range []string{first.Domain, first.Email} {
		if raw == "" {
			continue
		}
		d, err := dealprofile.Normalize("domain", raw)
		if err != nil {
			continue
		}
		known = true
		if d == signer || strings.HasSuffix(d, "."+signer) || strings.HasSuffix(signer, "."+d) {
			return true, true
		}
	}
	return false, known
}

// buildDealRecord derives the x-deal-v0 record for ev, which follows events.
func buildDealRecord(ev dealEvent, events []sealedEvent, key []byte) (map[string]interface{}, error) {
	digestOf := func(capsuleID string) string {
		for _, se := range events {
			if se.CapsuleID == capsuleID {
				return se.Digest
			}
		}
		return ""
	}
	commit := func(name string) (string, error) {
		nonce := ev.Nonces[name]
		if nonce == "" {
			return "", cli.InputError("missing commitment nonce for " + name)
		}
		return dealprofile.CommitText(nonce, dealTexts(ev)[name])
	}
	block := map[string]interface{}{
		"profile": dealprofile.Profile, "canonicalization": "jcs", "deal_id": ev.DealID, "seq": ev.N, "at": ev.At,
	}
	if ev.N > 1 {
		block["prev"] = digestRef(events[len(events)-1].Digest)
		block["baseline_ref"] = digestRef(events[0].Digest)
	}
	// A step sealed before producers were recorded has none and re-derives
	// without one.
	if ev.Producer != nil {
		block["producer"] = map[string]interface{}{"name": ev.Producer.Name, "version": ev.Producer.Version, "commit": ev.Producer.Commit}
	}
	// The construction of the record's *_commitment values; absent, like
	// producer, on a step sealed before it was declared.
	if ev.CommitAlg != "" {
		block["commit_alg"] = ev.CommitAlg
	}
	var currency, dealType string
	if len(events) > 0 {
		currency = events[0].Event.Open.Terms.Currency
		dealType = events[0].Event.Open.Type
	}
	// classify seals the action's taxonomy class beside it, and the amount a
	// spend cap evaluates (dealSpendMinor), for a step that carries a
	// taxonomy version (dealActionClass).
	classify := func(m map[string]interface{}, action, direction string, amount *int64) {
		if ev.TaxonomyVersion == "" {
			return
		}
		// The role is fixed when the deal opens, and a seller's deal is
		// sealed by this build or later: no step sealed before keeps
		// different bytes.
		role := dealRole(events)
		m["action_class"] = dealRoleActionClass(role, dealType, action, direction)
		if action == offerAction && ev.OfferClass != "" {
			m["action_class"] = classMarketplaceOffer
		}
		m["taxonomy_version"] = ev.TaxonomyVersion
		if spend, ok := dealRoleSpendMinor(role, action, direction, amount); ok {
			m["spend_minor"] = spend
		}
		if action == "cancel" {
			sealCancelAmount(m, direction)
		}
	}
	setIDs := func(ids map[string]interface{}) {
		if len(ids) > 0 {
			block["counterparty"] = map[string]interface{}{"fp_alg": dealprofile.FPAlg, "ids": ids}
		}
	}
	body := map[string]interface{}{}
	var rtype string
	var err error
	switch ev.Kind {
	case "sale":
		// A sale's root: what is for sale and the seller's request, before
		// any buyer. No counterparty and no channel yet; the item reference
		// only as a commitment. The sale's one task authority follows it.
		o := ev.Open
		rtype = "sale"
		body["deal_type"] = o.Type
		if o.Demo {
			body["demo"] = true
		}
		if body["intent"], err = intentBody(o.Intent, commit); err != nil {
			return nil, err
		}
		body["terms"] = termsBody(o.Terms)
		body["recourse"] = recourseBody(o.Recourse)
		if body["item_ref_commitment"], err = commit("item_ref"); err != nil {
			return nil, err
		}
	case "thread":
		// A sale's registration of one thread, on the sale's own log: the
		// thread's deal id as a commitment, nothing else.
		rtype = "thread"
		if body["thread_ref_commitment"], err = commit("thread_ref"); err != nil {
			return nil, err
		}
	case "thread_opened":
		// The evidence a registered thread opened: its registration (a
		// record of this log) and its task-authority digest as a commitment.
		rtype = "thread_opened"
		block["refs"] = []interface{}{relRef("registration", ev.ThreadOpened.Registration)}
		if body["task_authority_commitment"], err = commit("task_authority"); err != nil {
			return nil, err
		}
	case "sale_cut":
		// The cut a sale bundle is made at: each opened thread's last record
		// then, as a commitment, by its registration.
		rtype = "sale_cut"
		heads := make([]interface{}, len(ev.SaleCut.Heads))
		for i, h := range ev.SaleCut.Heads {
			c, err := commit(fmt.Sprintf("head_%d", i))
			if err != nil {
				return nil, err
			}
			heads[i] = map[string]interface{}{"registration": digestRef(h.Registration), "head_commitment": c}
		}
		body["thread_heads"] = heads
	case "sale_unpost":
		// A listing taken down, on the sale's own log: the platform, and the
		// live post act it takes down, as the one unposts ref.
		rtype = "sale_unpost"
		block["refs"] = []interface{}{relRef("unposts", ev.SaleUnpost.Post)}
		body["platform"] = ev.SaleUnpost.Platform
	case "sale_close":
		// The end of a sale, on its own log: nothing but its place in the
		// chain. Which buyer bought, if any, is in that thread's close.
		rtype = "sale_close"
	case "open":
		o := ev.Open
		rtype = "baseline"
		block["channel"] = o.Channel
		// Opened at the first ask, the errand may have no counterparty yet:
		// its first leg starts later (deal_journey.go).
		if o.Who != (dealWho{}) {
			first := o.Who
			if first.Payee == "" {
				first.Payee = first.Name
			}
			ids := counterpartyIDs(key, first)
			if len(ids) == 0 {
				return nil, cli.InputError("who has no identifier that can be recorded (check the phone, email, domain or name)")
			}
			setIDs(ids)
		}
		body["deal_type"] = o.Type
		if o.Materiality.Digest != "" {
			if body["materiality"], err = materialityBody(o.Materiality, ev.Nonces, commit); err != nil {
				return nil, err
			}
		}
		if o.Demo {
			body["demo"] = true
		}
		if body["intent"], err = intentBody(o.Intent, commit); err != nil {
			return nil, err
		}
		body["terms"] = termsBody(o.Terms)
		// Opened at the first ask, the way to pay may not be known yet.
		if r := recourseBody(o.Recourse); len(r) > 0 || ev.Journey == "" {
			body["recourse"] = r
		}
		if o.Skill != nil {
			body["skill"] = map[string]interface{}{"skill_md_digest": o.Skill.Digest, "other_copies": o.Skill.OtherCopies}
		}
		if len(o.Claims) > 0 {
			claims := make([]interface{}, len(o.Claims))
			for i, c := range o.Claims {
				if ev.ClaimCommit == "" {
					claims[i] = map[string]interface{}{"text": c.Text, "source": c.Source}
					continue
				}
				if claims[i], err = claimBody(c, fmt.Sprintf("claim_text_%d", i), fmt.Sprintf("claim_source_%d", i), commit); err != nil {
					return nil, err
				}
			}
			body["claims"] = claims
		}
		if o.Who.DomainAgeDays != nil {
			body["counterparty_facts"] = map[string]interface{}{"domain_age_days": *o.Who.DomainAgeDays}
		}
		if o.ExpectCloseBy != "" {
			body["expect_close_by"] = o.ExpectCloseBy
		}
	case "intent":
		rtype = "intent"
		if body, err = intentBody(*ev.Intent, commit); err != nil {
			return nil, err
		}
		if ev.Journey != "" {
			if err = journeyIntentBody(body, events, gatedNote(*ev.Intent, ev.Journey), commit); err != nil {
				return nil, err
			}
			if ev.Intent.Who != nil {
				setIDs(counterpartyIDs(key, legFirstContact(*ev.Intent.Who)))
			}
		}
	case "agent_move":
		rtype = "agent_move"
		if body, err = agentMoveBody(*ev.AgentMove, commit); err != nil {
			return nil, err
		}
		if m := ev.AgentMove; m.Move == moveChose && m.Who != nil {
			setIDs(counterpartyIDs(key, legFirstContact(*m.Who)))
		}
	case "message":
		rtype = "message"
		block["channel"] = ev.Message.Channel
		if ev.Message.Who != nil {
			setIDs(counterpartyIDs(key, *ev.Message.Who))
		}
		body["from"] = ev.Message.From
		if body["content_commitment"], err = commit("content"); err != nil {
			return nil, err
		}
		if ev.Message.SentAt != "" {
			body["sent_at"] = ev.Message.SentAt
		}
	case "claim":
		rtype = "claim"
		if ev.ClaimCommit == "" {
			body = map[string]interface{}{"text": ev.Claim.Text, "source": ev.Claim.Source}
		} else if body, err = claimBody(*ev.Claim, "claim_text", "claim_source", commit); err != nil {
			return nil, err
		}
		// A seller's representation under the representation rules carries
		// what authorized it, in the check contract's shape (the evaluation
		// and every authority layer), or that nothing did.
		// A claim sealed in the new shape (ClaimShape) carries none of it: its
		// claim_authority step does.
		if cl := ev.Claim; ev.ClaimShape == "" {
			if cl.AuthorizedBy != "" {
				if err = addAuthority(body, events, cl.AuthorizedBy, nil); err != nil {
					return nil, err
				}
				block["refs"] = []interface{}{relRef("authorized_by", digestOf(cl.AuthorizedBy))}
			} else if cl.Unchecked {
				body["unchecked"] = true
				body["rule"] = cl.Rule
			}
		}
	case "claim_authority":
		rtype = dealprofile.TypeClaimAuthority
		if body, err = claimAuthorityBody(ev, events, block, digestOf); err != nil {
			return nil, err
		}
	case "evidence":
		rtype = "evidence"
		about := events[0].Digest
		for _, se := range events {
			if se.Event.Kind == "claim" && strings.EqualFold(se.Event.Claim.Text, ev.Evidence.About) {
				about = se.Digest
			}
		}
		refs := []interface{}{relRef("about", about)}
		if ev.Confirms != "" {
			// Committed to the closed deal's digest, not only its id: this
			// record cannot be reattached to another deal.
			refs = append(refs, relRef("confirms", digestOf(ev.Confirms)))
		}
		block["refs"] = refs
		if ev.Evidence.Resolves != "" {
			body["resolves_obligation"] = digestRef(digestOf(ev.Evidence.Resolves))
		}
		body["source"] = ev.Evidence.Source
		body["verified"] = ev.Evidence.Verified
		if ev.Evidence.Detail != "" {
			if body["detail_commitment"], err = commit("detail"); err != nil {
				return nil, err
			}
		}
		if m := ev.Evidence.Email; m != nil {
			if body["merchant_email"], err = merchantEmailBody(m, legWho(events), commit); err != nil {
				return nil, err
			}
		}
		if w := ev.Evidence.Wrapped; w != nil {
			if err = wrappedBody(body, w, commit); err != nil {
				return nil, err
			}
		}
		if o := ev.Evidence.Obligation; o != nil {
			ob := map[string]interface{}{"kind": o.Kind}
			if o.due() {
				ob["due_by"] = o.DueBy
			} else {
				ob["cancel_by"] = o.CancelBy
			}
			if o.TakesEffect != "" {
				ob["takes_effect"] = o.TakesEffect
			}
			if o.AmountMinor != nil {
				ob["amount_minor"] = *o.AmountMinor
				cur := o.Currency
				if cur == "" {
					cur = currency
				}
				if cur != "" {
					ob["currency"] = cur
				}
			}
			if o.Period != "" {
				ob["period"] = o.Period
			}
			if o.Terms != "" {
				if ob["terms_commitment"], err = commit("terms"); err != nil {
					return nil, err
				}
			}
			body["obligation"] = ob
		}
		if to := ev.Evidence.ReceivedTo; to != "" {
			// Where the user was paid, keyed per deal like every identifier
			// a record carries: not a counterparty id (it is the user's own
			// account), so it never reads as a change of the other party.
			fp, err := dealprofile.Fingerprint(key, "payee", to)
			if err != nil {
				return nil, cli.InputError("the account the payment was received to cannot be recorded: it does not normalize")
			}
			body["received_to"] = map[string]interface{}{"fp_alg": dealprofile.FPAlg, "payee": fp}
		}
		if ev.Evidence.Preimage != "" {
			body["preimage"] = ev.Evidence.Preimage
		}
		if ev.Evidence.Who != nil {
			setIDs(counterpartyIDs(key, *ev.Evidence.Who))
			if ev.Evidence.Who.DomainAgeDays != nil {
				body["counterparty_facts"] = map[string]interface{}{"domain_age_days": *ev.Evidence.Who.DomainAgeDays}
			}
		}
	case "change":
		rtype = "detail_change"
		ch := ev.Change
		var changed []interface{}
		if ch.Who != nil {
			ids := counterpartyIDs(key, *ch.Who)
			setIDs(ids)
			for _, f := range whoFields(*ch.Who) {
				if _, ok := ids[f.key]; ok {
					changed = append(changed, f.key)
				}
			}
		}
		if ch.Terms != nil {
			t := termsBody(*ch.Terms)
			for _, k := range []string{"item", "quantity", "price_minor", "deposit_minor", "currency", "when", "place", "conditions"} {
				if _, ok := t[k]; ok {
					changed = append(changed, strings.TrimSuffix(k, "_minor"))
				}
			}
			if len(t) > 0 {
				body["terms"] = t
			}
		}
		if ch.Recourse != nil {
			r := recourseBody(*ch.Recourse)
			for _, k := range []string{"rail", "refundable"} {
				if _, ok := r[k]; ok {
					changed = append(changed, k)
				}
			}
			if len(r) > 0 {
				body["recourse"] = r
			}
		}
		body["source"] = ch.Source
		body["changed"] = changed
	case "snapshot":
		rtype = "check"
		sn := ev.Snapshot
		if sn.Action == offerAction {
			// A later offer supersedes the one before it (the registered
			// relation): only the latest offer can be accepted.
			for i := len(events) - 1; i >= 0; i-- {
				if p := events[i].Event.Snapshot; events[i].Event.Kind == "snapshot" && p != nil && p.Action == offerAction {
					block["refs"] = []interface{}{relRef("supersedes", events[i].Digest)}
					break
				}
			}
		}
		// The counterparty's message the offer answers (deal_proposal.go).
		if sn.Answering != "" {
			refs, _ := block["refs"].([]interface{})
			block["refs"] = append(refs, relRef("source", digestOf(sn.Answering)))
		}
		setIDs(snapshotCounterpartyIDs(key, events, ev))
		body["action"] = sn.Action
		// On a sale's thread, the item it is about, salted per check: equal
		// across a sale's threads only to whoever holds the openings.
		if sn.ItemRef != "" {
			if body["item_ref_commitment"], err = commit("item_ref"); err != nil {
				return nil, err
			}
		}
		var snapCurrency string
		if sn.AmountMinor != nil {
			body["amount_minor"] = *sn.AmountMinor
			cur := currency
			if sn.Terms != nil && sn.Terms.Currency != "" {
				cur = sn.Terms.Currency
			}
			if cur != "" {
				body["currency"] = cur
			}
			snapCurrency = cur
		}
		// The checked action's direction, as its act would be sealed with: a
		// cancel that returns a sealed payment is a refund.
		direction, reversed := actDirection(events, dealAct{Action: sn.Action, AmountMinor: sn.AmountMinor, Currency: snapCurrency}, currency)
		if sn.FeeMinor != nil {
			body["fee_minor"] = *sn.FeeMinor
		}
		classify(body, sn.Action, direction, sn.AmountMinor)
		// A refund's check names the pay it reverses, as its act will: on a
		// step that seals the refund's direction (classify).
		if ev.ReversesRef != "" && ev.TaxonomyVersion != "" && reversed != "" {
			body["reverses_ref"] = typedRef(digestOf(reversed))
		}
		// The most the payment may take, beside the expected charge: what a
		// limit binds, and (beside spend_minor) what a per-action cap reads.
		if sn.AuthorizedMaxMinor != nil {
			body["authorized_max_minor"] = *sn.AuthorizedMaxMinor
			if _, classed := body["spend_minor"]; classed {
				body["spend_authorized_minor"] = *sn.AuthorizedMaxMinor
			}
		}
		if sn.SeenItem != nil {
			body["seen_item"] = *sn.SeenItem
		}
		if len(sn.Disclosing) > 0 {
			classes := make([]interface{}, len(sn.Disclosing))
			for i, c := range sn.Disclosing {
				classes[i] = c
			}
			body["disclosing"] = classes
		}
		if sn.DisclosingTo != "" {
			body["disclosing_to"] = sn.DisclosingTo
		}
		// What the agent is about to tell the buyer: its class in the clear,
		// its words (and where they will be said) by commitment.
		if rp := sn.Representing; rp != nil {
			r := map[string]interface{}{"class": rp.Class}
			if r["text_commitment"], err = commit("representing_text"); err != nil {
				return nil, err
			}
			if rp.Source != "" {
				if r["source_ref_commitment"], err = commit("representing_source"); err != nil {
					return nil, err
				}
			}
			if rp.AttributedTo != "" {
				r["attributed_to"] = rp.AttributedTo
			}
			body["representing"] = r
		}
		// A sale's listing about to be posted: its words by commitment, the
		// classes it states and its platform in the clear.
		if p := sn.Posting; p != nil {
			classes := make([]interface{}, len(p.Classes))
			for i, c := range p.Classes {
				classes[i] = c
			}
			posting := map[string]interface{}{"classes": classes, "platform": p.Platform}
			if posting["text_commitment"], err = commit("posting_text"); err != nil {
				return nil, err
			}
			body["posting"] = posting
		}
		// The rule input listing_classes: on a sale's thread, the classes
		// every live listing states when the check was made.
		if lc := sn.ListingClasses; lc != nil {
			classes := make([]interface{}, len(*lc))
			for i, c := range *lc {
				classes[i] = c
			}
			body["listing_classes"] = classes
		}
		if sn.Terms != nil {
			if t := termsBody(*sn.Terms); len(t) > 0 {
				body["terms"] = t
			}
		}
		if sn.Recourse != nil {
			if r := recourseBody(*sn.Recourse); len(r) > 0 {
				body["recourse"] = r
			}
		}
		if sn.Description != "" {
			if body["description_commitment"], err = commit("description"); err != nil {
				return nil, err
			}
		}
		// A sale's post is no thread's step: no thread rule input applies.
		if ev.RuleInputs != "" && sn.Action != postAction {
			sealRuleInputs(body, events, sn, ev.RuleInputs)
		}
		// An offer that answers no proposal: decided by `deal check` from
		// the whole log and kept with the step, so it re-derives as sealed.
		if sn.NoProposal {
			body["no_proposal"] = true
		}
	case "outcome_note":
		// TEMPORARY (evidencebook#462): the holder's own note that the deal did not
		// hold, sealed once after the final close, which it confirms.
		rtype = "outcome_note"
		if ev.Confirms == "" {
			return nil, cli.InputError("an outcome note is sealed after the deal's final close")
		}
		block["refs"] = []interface{}{relRef("confirms", digestOf(ev.Confirms))}
		body["outcome"], body["reason"] = "did_not_hold", ev.OutcomeNote.Reason
	case "rules_verdict":
		// The party's own overall rules word, sealed once after the final
		// close, which it confirms as late evidence does.
		rtype = "rules_verdict"
		rv := ev.RulesVerdict
		if ev.Confirms == "" {
			return nil, cli.InputError("a rules verdict is sealed after the deal's final close")
		}
		block["refs"] = []interface{}{relRef("confirms", digestOf(ev.Confirms))}
		body["word"], body["pack_digest"] = rv.Word, rv.PackDigest
	case "counterparty_profile":
		// A companion of the check it is about: only the payee's
		// profile-scoped fingerprint, never in a shared copy.
		rtype = "counterparty_profile"
		cp := ev.CounterpartyProfile
		block["refs"] = []interface{}{relRef("about", digestOf(cp.Check))}
		block["counterparty_profile"] = counterpartyProfileBlock(cp.Payee)
	case "check":
		rtype = "verdict"
		ck := ev.Check
		block["refs"] = []interface{}{relRef("checks", digestOf(ck.Snapshot))}
		body["result"] = ck.Verdict
		body["differences"] = differencesBody(ck.Differences)
		// Which materiality predicate decided the pauses on the agent's
		// picks: a verifier knows what applied ("none": every pick paused).
		if m := ck.Materiality; m.Digest != "" {
			if body["materiality"], err = materialityBody(m, ev.Nonces, commit); err != nil {
				return nil, err
			}
		}
		// What the profile's rules said, as data: the ruleset the pinned
		// checker reported (by id and definition digest), its verdict and
		// findings; or that they were not evaluated, and why; or that no
		// checker is configured.
		if ck.Rules != nil {
			if body["rules"], err = rulesBody(*ck.Rules); err != nil {
				return nil, err
			}
		}
		options := make([]interface{}, len(ck.Options))
		for i, o := range ck.Options {
			options[i] = o.ID
		}
		body["options"] = options
		if len(ck.Unverified) > 0 {
			if ev.ClaimCommit == "" {
				body["unverified"] = ck.Unverified
			} else if refs := unverifiedClaimRefs(events, ck.Unverified); len(refs) > 0 {
				// The unverified claims by reference: their words are
				// commitments in their own records.
				body["unverified_claims"] = refs
			}
		}
		var notes []interface{}
		for _, n := range ck.Notes {
			notes = append(notes, asToken(n, "note"))
		}
		// What the counterparty memory found, as tokens: never the name.
		if rc := ck.Recipient; rc != nil {
			if rc.FirstTime {
				notes = append(notes, "first_time_counterparty")
			}
			if len(rc.Repeat) > 0 {
				notes = append(notes, "repeat_disclosure")
			}
			if rc.NewProfile && ck.Verdict == "pause" {
				notes = append(notes, "new_profile")
			}
		}
		if len(notes) > 0 {
			body["notes"] = notes
		}
		if ck.Card != "" {
			// The rendering commitment to the card (renderingCommitment, the
			// one mechanism for what a person was shown).
			if body["card_commitment"], err = renderingCommitment(ev.Nonces["card"], ck.Card); err != nil {
				return nil, err
			}
		}
		judge := map[string]interface{}{"kind": "rules"}
		switch ck.Remote.Status {
		case "used":
			judge = map[string]interface{}{"kind": "remote", "status": "used", "response_digest": ck.Remote.ResponseSHA256}
		case "unavailable":
			judge["status"] = "remote_unavailable"
		}
		body["judge"] = judge
	case "approval":
		rtype = "approval"
		a := ev.Approval
		block["refs"] = []interface{}{relRef("approves", digestOf(a.Check))}
		body = map[string]interface{}{"choice": a.Choice, "proceed": a.Proceed, "approver": a.Approver}
		if a.Limits != nil {
			body["limits"] = map[string]interface{}{"previous": limitSetBody(a.Limits.Previous), "new": limitSetBody(a.Limits.New)}
		}
		if a.Approver == "user" {
			if body["said_commitment"], err = commit("said"); err != nil {
				return nil, err
			}
		}
		if len(a.ShownOptions) > 0 && a.Approver != "standing_intent" {
			shown := map[string]interface{}{}
			for id, label := range a.ShownOptions {
				shown[id] = label
			}
			body["shown_options"] = shown
		}
		if a.ShownCard != "" {
			// Under the check's own card nonce: equal commitments mean the
			// card shown is the card checked, recomputable without the text.
			if body["card_commitment"], err = shownCommitment(events, a.Check, a.ShownCard); err != nil {
				return nil, err
			}
		}
	case "act":
		act, err := actionBody(*ev.Act, currency, commit)
		if err != nil {
			return nil, err
		}
		if ev.Act.Unchecked {
			// Not authorized: sealed as an outcome, never as an action. A
			// cancel's amount still never reads as money paid out.
			if ev.TaxonomyVersion != "" && ev.Act.Action == "cancel" {
				sealCancelAmount(act, ev.Act.Direction)
			}
			rtype = "outcome"
			body = map[string]interface{}{
				"status": "unchecked_action", "outcome": "mismatch", "unchecked": act,
				"differences": []interface{}{map[string]interface{}{"question": "asked", "rule": ev.Act.Rule}},
			}
		} else {
			rtype = "action"
			refs := []interface{}{relRef("authorized_by", digestOf(ev.Act.AuthorizedBy))}
			if ev.Act.Reverses != "" {
				refs = append(refs, relRef("reverses", digestOf(ev.Act.Reverses)))
			}
			// A seller's commit cites the acceptance it rests on.
			if ev.Act.Accepted != "" {
				refs = append(refs, relRef("source", digestOf(ev.Act.Accepted)))
			}
			block["refs"] = refs
			if ev.Act.Payee != "" {
				setIDs(counterpartyIDs(key, dealWho{Payee: ev.Act.Payee}))
			} else if _, acted := dealActEffectTypes[ev.Act.Action]; acted && ev.ActCounterparty != "" {
				// An offer, commit, sign or cancel names no payee: it is with
				// whoever the check it rests on is about, with exactly the
				// keyed fingerprints that check sealed.
				if snap, ok := actSnapshot(events, ev.Act.AuthorizedBy); ok {
					setIDs(snapshotCounterpartyIDs(key, events, snap.Event))
				}
			}
			classify(act, ev.Act.Action, ev.Act.Direction, ev.Act.AmountMinor)
			body = act
		}
	case "outcome":
		rtype = "outcome"
		oc := ev.Outcome
		body = map[string]interface{}{"status": oc.Status, "outcome": oc.Outcome, "differences": differencesBody(oc.Differences)}
		closeActorReasonBody(body, oc.dealCloseInput)
		if oc.Delivered != nil {
			if t := termsBody(*oc.Delivered); len(t) > 0 {
				body["delivered"] = t
			}
		}
		if oc.Note != "" {
			if body["note_commitment"], err = commit("note"); err != nil {
				return nil, err
			}
		}
	case "disclosure":
		rtype = "disclosure"
		d := ev.Disclosure
		if d.Channel != "" {
			block["channel"] = d.Channel
		}
		if d.Who != nil {
			setIDs(counterpartyIDs(key, *d.Who))
		}
		fields := make([]interface{}, len(d.Fields))
		for i, f := range d.Fields {
			c, err := commit(fmt.Sprintf("value_%d", i))
			if err != nil {
				return nil, err
			}
			fields[i] = map[string]interface{}{"class": f.Class, "value_commitment": c}
		}
		body = map[string]interface{}{"to": d.To, "fields": fields, "authority": "approval"}
		classify(body, d.action(), "", nil)
		if d.AuthorizedBy != "" {
			block["refs"] = []interface{}{relRef("authorized_by", digestOf(d.AuthorizedBy))}
			if d.Accepted != "" {
				block["refs"] = append(block["refs"].([]interface{}), relRef("source", digestOf(d.Accepted)))
			}
		} else {
			body["authority"] = "none"
			body["rule"] = asToken(d.Rule, "no_check")
		}
	case "close":
		rtype = "close"
		cl := ev.Close
		for i := len(events) - 1; i >= 0; i-- {
			e := events[i].Event
			if e.Kind == "outcome" || (e.Kind == "act" && e.Act.Unchecked) {
				block["refs"] = []interface{}{relRef("outcome", events[i].Digest)}
				break
			}
		}
		body = map[string]interface{}{"outcome": cl.Outcome, "unchecked_actions": cl.UncheckedActions}
		closeActorReasonBody(body, cl.dealCloseInput)
		if len(cl.Differences) > 0 {
			body["differences"] = differencesBody(cl.Differences)
		}
		if len(cl.Carried) > 0 {
			carried := make([]interface{}, len(cl.Carried))
			for i, c := range cl.Carried {
				item := map[string]interface{}{"obligation": digestRef(digestOf(c.CapsuleID))}
				if c.DueBy != "" {
					item["due_by"] = c.DueBy
				} else {
					item["cancel_by"] = c.CancelBy
				}
				carried[i] = item
			}
			body["carried_obligations"] = carried
		}
	case "task_authority":
		return taskAuthorityRecord(ev, events, commit, block, key)
	case "platform_approval":
		return platformApprovalRecord(ev, events, commit, block, currency)
	case "acceptance":
		return acceptanceRecord(ev, events, commit, block)
	default:
		return nil, cli.InputError("unknown step kind " + ev.Kind)
	}
	block["record_type"] = rtype
	record := map[string]interface{}{"x-deal-v0": block, "body": body}
	// The pay check's own statement of what kind of party the user pays
	// (SH §7); the profile carries it on that record only, so a deal sealed
	// in the typed action records, whose steps are other records, refuses it.
	if ev.Kind == "snapshot" && ev.Snapshot.CounterpartyClass != "" {
		if dealRecordSet(ev, events) == recordsTyped {
			return nil, cli.InputError(`"counterparty_class" cannot be sealed on a deal in the typed action records: the profile carries it on an x-deal-v0 pay check`)
		}
		record["counterparty_class"] = ev.Snapshot.CounterpartyClass
	}
	// A deal sealed in the typed action records carries the typed record of
	// each step of a consequential action; its evidence steps stay x-deal-v0.
	if dealRecordSet(ev, events) == recordsTyped {
		typed, err := typedRecord(ev, events, record)
		if err != nil {
			return nil, err
		}
		if typed != nil {
			return typed, nil
		}
	}
	return record, nil
}

// encodeDealRecord returns a step's record payload (its JCS bytes) and its
// record digest (dealprofile.Digest), re-derived from the local step. It
// runs no seal check: a sealed step is re-derived to compare with the bytes
// it was sealed with, which an earlier release's checks admitted, so a later
// check must not make it unreadable. A new step passes checkSealable first.
func encodeDealRecord(ev dealEvent, events []sealedEvent, key []byte) ([]byte, string, error) {
	record, err := buildDealRecord(ev, events, key)
	if err != nil {
		return nil, "", err
	}
	raw, err := json.Marshal(record)
	if err != nil {
		return nil, "", err
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, "", err
	}
	payload, err := canonical.JCS(doc)
	if err != nil {
		return nil, "", err
	}
	digest, err := dealprofile.Digest(json.RawMessage(payload))
	return payload, digest, err
}

// shownLabelPath is where an approval record states, in the clear, the label
// a host says it showed for an option.
var shownLabelPath = regexp.MustCompile(`at \$\.body\.shown_options(?:\.|\[")([^".\]]+)`)

// refusedLabel is the option whose shown label the privacy scan refused, or "".
func refusedLabel(se *dealprofile.StageError) string {
	if se == nil || se.Stage != dealprofile.StagePersonalData {
		return ""
	}
	if m := shownLabelPath.FindStringSubmatch(se.Detail); m != nil {
		return m[1]
	}
	return ""
}

// labelRefusal names the label and the way out without repeating its text
// (actionstate#4288). The record states only a label the person saw.
func labelRefusal(id string) error {
	return cli.InputError(`refusing to seal: the label of option "` + printableTerm(id) + `" in --shown-options holds text a record may not carry (text kept only on this device, a phone number or an email address). If the person saw the card's own labels, leave --shown-options out. If they saw yours, show the card again with labels without that text, take a new answer, and record that one`)
}

// refusedOwnLink is the condition of a check that the privacy scan refused
// although it is a link to the shop's own page, or "".
func refusedOwnLink(se *dealprofile.StageError, events []sealedEvent, ev dealEvent) string {
	if se == nil || !strings.HasPrefix(se.Detail, "raw local-store") || ev.Snapshot == nil || ev.Snapshot.Terms == nil {
		return ""
	}
	name := refusedCondition(se.Detail)
	if name == refundTermsCondition || ownOrigin(ev.Snapshot.Terms.Conditions[name], onlyDomain(events)) == "" {
		return ""
	}
	return name
}

// checkSealable refuses a new step whose record payload fails the profile's
// record-level checks (dealprofile.Check: canonicalization, the privacy and
// wording scans, the schema). Such a step is not sealed.
func checkSealable(payload []byte, events []sealedEvent, ev dealEvent) error {
	if err := shopNumberLikeCard(payload); err != nil {
		return err
	}
	err := scanPastToldPlace(payload, events, ev)
	if err == nil {
		return nil
	}
	var se *dealprofile.StageError
	if !errors.As(err, &se) || se.Stage != dealprofile.StageSchema {
		if id := refusedLabel(se); id != "" {
			return labelRefusal(id)
		}
		if name := refusedOwnLink(se, events, ev); name != "" {
			cause := "holds something kept only on this device"
			if o := events[0].Event.Open; o == nil || !o.statesLink(name, ev.Snapshot.Terms.Conditions[name]) {
				cause = "is not the one in the offer"
			}
			return cli.InputError("refusing to seal: the link in terms.conditions." + printableTerm(name) + " " + cause + ". Leave that condition out of this check: the deal keeps the offer as it is")
		}
		return shopNumberRefusal(sealError(err), se, events)
	}
	// A schema refusal is worded as capsulectl words one (cli.FirstSchemaError).
	profile := "the x-deal-v0 profile"
	schema, serr := dealprofile.ProfileSchemaAt("")
	var typed struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(payload, &typed) == nil && typed.Type != "" {
		profile = "the " + typed.Type + " record schema"
		schema, serr = dealprofile.RecordSchema(typed.Type)
	}
	why := se.Detail
	if doc, derr := jsonschema.UnmarshalJSON(bytes.NewReader(payload)); serr == nil && derr == nil {
		if verr := schema.Validate(doc); verr != nil {
			why = cli.FirstSchemaError(verr)
		}
	}
	return cli.InputError("refusing to seal: the step does not fit " + profile + ": " + why)
}

// Inputs are normalized to the profile's tokens before anything is sealed, so
// the local step and its record agree.

var seededChannels = map[string]bool{
	"marketplace": true, "web": true, "sms": true, "phone_call": true, "email": true, "app_chat": true,
	"whatsapp": true, "telegram": true, "signal": true, "in_person": true, "other": true,
}

var channelAliases = map[string]string{
	"messenger": "app_chat", "facebook_messenger": "app_chat", "chat": "app_chat", "dm": "app_chat", "instagram": "app_chat",
	"facebook_marketplace": "marketplace", "craigslist": "marketplace", "listing": "marketplace",
	"text": "sms", "text_message": "sms", "imessage": "sms", "phone": "phone_call", "call": "phone_call",
	"gmail": "email", "mail": "email", "website": "web", "site": "web", "in_person_meeting": "in_person",
}

// webCheckout are words assistants write for a web checkout in the note of the
// details it takes. In an opening or a message they stay another channel: there
// they would make the shop's email read as a move off its website.
var webCheckout = regexp.MustCompile(`(?i)^\s*(web[ _-]?form|web[ _-]?checkout|checkout|online)\s*$`)

var namespacedToken = regexp.MustCompile(`^[a-z0-9-]+(\.[a-z0-9-]+)+\.[a-z][a-z0-9_]{0,63}$`)

// channelToken maps a free-text channel to a profile channel token.
func channelToken(s string) string {
	low := strings.ToLower(strings.TrimSpace(s))
	if low == "" {
		return ""
	}
	if namespacedToken.MatchString(low) {
		return low
	}
	t := strings.Trim(nonToken.ReplaceAllString(low, "_"), "_")
	if seededChannels[t] {
		return t
	}
	if a, ok := channelAliases[t]; ok {
		return a
	}
	return "other"
}

func sourceToken(s string) (string, error) {
	low := strings.ToLower(strings.TrimSpace(s))
	if namespacedToken.MatchString(low) {
		return low, nil
	}
	if t := asToken(low, ""); t != "" {
		return t, nil
	}
	return "", cli.InputError("source must be a short word, like seller_message or listing_photo")
}

func normalizeTerms(t *dealTerms) error {
	if t == nil {
		return nil
	}
	t.Currency = strings.ToUpper(strings.TrimSpace(t.Currency))
	t.Handover = strings.ToLower(strings.TrimSpace(t.Handover))
	if t.Handover != "" && !slices.Contains(dealHandovers, t.Handover) {
		return cli.InputError("terms.handover must be in_person or shipped")
	}
	for k := range t.Conditions {
		if !tokenPattern.MatchString(k) {
			return cli.InputError("condition names must be lowercase words joined by _: " + k)
		}
	}
	return nil
}

func normalizeOpen(o *dealOpen) error {
	markNamedItem(&o.Intent, nil)
	o.Channel = channelToken(o.Channel)
	if o.Channel == "" {
		o.Channel = "other"
	}
	for i := range o.Claims {
		// What authorizes a claim is found when it is noted, never read
		// from an input file.
		c := o.Claims[i]
		o.Claims[i] = dealClaim{Text: c.Text, Source: c.Source, SourceKind: c.SourceKind, Verified: c.Verified, Class: c.Class}
		if err := normalizeClaim(&o.Claims[i]); err != nil {
			return err
		}
	}
	// A seller's deal or sale opened from here on records what the user
	// orders the agent to tell the buyer, empty when nothing: that is what
	// puts it under the representation rules (deal_representations.go). A
	// sale's thread carries its sale's intent as it is.
	if o.Intent.PartyRole == dealRoleSeller && o.Sale == "" && o.Intent.OrderedRepresentations == nil {
		o.Intent.OrderedRepresentations = &[]string{}
	}
	if o.Intent.OrderedRepresentations != nil && o.Intent.PartyRole != dealRoleSeller {
		return cli.InputError("ordered_representations go with a deal where the user sells (intent.party_role seller)")
	}
	if err := normalizeOrdered(o.Intent.OrderedRepresentations); err != nil {
		return err
	}
	if err := railByRefused(&o.Recourse); err != nil {
		return err
	}
	o.Recourse.Rail = normRail(o.Recourse.Rail)
	if err := normalizeTerms(&o.Terms); err != nil {
		return err
	}
	if err := normalizeTerms(&o.Intent.Asked); err != nil {
		return err
	}
	// The opening's terms may state the handover where the user sells; what
	// the user asked for never does.
	if err := sellersHandover(o.Intent.PartyRole, true, &o.Terms); err != nil {
		return err
	}
	return sellersHandover(o.Intent.PartyRole, false, &o.Intent.Asked)
}

func normalizeNote(ev *dealEvent) error {
	var err error
	switch {
	case ev.Disclosure != nil:
		d := ev.Disclosure
		if d.To == "" {
			d.To = "counterparty"
		}
		given := d.Channel
		if d.Channel = channelToken(d.Channel); webCheckout.MatchString(given) {
			d.Channel = "web"
		}
		for i := range d.Fields {
			d.Fields[i].Class = strings.ToLower(strings.TrimSpace(d.Fields[i].Class))
		}
		err = d.validate()
	case ev.Message != nil:
		ev.Message.Channel = channelToken(ev.Message.Channel)
		if ev.Message.SentAt, err = messageSentAt(ev.Message.SentAt); err != nil {
			return err
		}
	case ev.Claim != nil:
		err = normalizeClaim(ev.Claim)
	case ev.Evidence != nil:
		if ev.Evidence.Obligation != nil {
			if err = ev.Evidence.Obligation.normalize(); err != nil {
				return err
			}
		}
		ev.Evidence.Source, err = sourceToken(ev.Evidence.Source)
	case ev.Change != nil:
		if ev.Change.Who != nil && ev.Change.Who.DomainAgeDays != nil {
			return cli.InputError("record the website's age as evidence, not as a change")
		}
		if ev.Change.Source, err = sourceToken(ev.Change.Source); err != nil {
			return err
		}
		if err := railByRefused(ev.Change.Recourse); err != nil {
			return err
		}
		if ev.Change.Recourse != nil {
			ev.Change.Recourse.Rail = normRail(ev.Change.Recourse.Rail)
		}
		err = normalizeTerms(ev.Change.Terms)
	case ev.Intent != nil:
		if strings.TrimSpace(ev.Intent.Verbatim) == "" {
			return cli.InputError("intent.verbatim (the user's own words) is required")
		}
		if err = validPartyRole(ev.Intent.PartyRole); err != nil {
			return err
		}
		if err = ev.Intent.validBounds(); err != nil {
			return err
		}
		err = normalizeTerms(&ev.Intent.Asked)
	}
	return err
}
