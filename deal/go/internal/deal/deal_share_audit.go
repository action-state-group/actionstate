// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"net/mail"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
)

// The share gate drops an identifier shorter than four bytes, which would
// match too much as a substring (gateSecrets). An audit copy's reader is no
// party and gets no personal detail at all (evidencebook#1058), so its gate
// also reads each such short value the holder's store holds about someone,
// a name, a word of a name, a disclosed field or handle, as a whole word: "Amy" in
// "Gift for Amy" refuses the copy. A single character is no detail on its
// own and is not read.

// auditCommonWords are short words of a business name that identify no one
// on their own ("Bank of the West", "Kettle Shop Ltd").
var auditCommonWords = map[string]bool{"of": true, "the": true, "and": true, "co": true, "inc": true, "llc": true, "ltd": true, "plc": true, "llp": true, "gmbh": true}

// auditShortWords are the short identifiers of every party the events name.
func auditShortWords(events []sealedEvent) []string {
	var whos []*dealWho
	var fields, names []string
	for _, se := range events {
		e := se.Event
		if e.Open != nil {
			whos = append(whos, &e.Open.Who)
		}
		if e.Intent != nil {
			whos = append(whos, e.Intent.Who)
		}
		if m := e.AgentMove; m != nil {
			whos = append(whos, m.Who)
			for _, o := range m.Options {
				whos = append(whos, o.Who)
			}
		}
		if e.Message != nil {
			whos = append(whos, e.Message.Who)
		}
		if e.Evidence != nil {
			whos = append(whos, e.Evidence.Who)
		}
		if e.Change != nil {
			whos = append(whos, e.Change.Who)
		}
		if e.Snapshot != nil {
			whos = append(whos, e.Snapshot.Who)
		}
		if e.Disclosure != nil {
			whos = append(whos, e.Disclosure.Who)
			for _, f := range e.Disclosure.Fields {
				fields = append(fields, f.Value)
				if f.Class == "name" {
					names = append(names, f.Value)
				}
			}
		}
	}
	seen := map[string]bool{}
	var out []string
	add := func(v string) {
		v = strings.ToLower(strings.TrimSpace(foldText(v)))
		// A number this short (a house number, a unit) names no one on its
		// own, and the copy is full of them.
		if len(v) >= 2 && len(v) < 4 && !isDigits(v) && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	// A disclosed field of any class, whole; a name also word by word. The
	// words of an address or a place ("at", "on") are not read alone.
	for _, v := range fields {
		add(v)
	}
	for _, w := range whos {
		if w == nil {
			continue
		}
		for _, v := range []string{w.Name, w.Domain, w.Phone, w.Email, w.Payee, w.RelayAddress, w.ProfileID} {
			add(v)
		}
		names = append(names, w.Name)
	}
	for _, n := range names {
		for _, part := range nameWord.FindAllString(strings.ToLower(foldText(n)), -1) {
			if !auditCommonWords[part] {
				add(part)
			}
		}
	}
	return out
}

// auditShortGate refuses an audit copy that carries a short identifier of
// auditShortWords as a whole word, read as dealPageGate reads the copy.
func auditShortGate(data []byte, events []sealedEvent, allowed ...string) error {
	words := auditShortWords(events)
	if len(words) == 0 {
		return nil
	}
	text := removeAllowed([]byte(foldText(string(dealGateText(data, nil)))), allowed)
	return gateCheck(text, nil, words, nil, allowed, 0)
}

// auditHoldsOwn is whether the refund page's address or the refund sentences in
// an audit copy hold a value of the person's, their spending limit, a card number
// or a code. Both are
// read uncut, by the gate itself, against the steps that hold only what is the
// person's (personsSteps): what is the shop's own is read past afterwards, and
// must hide nothing of theirs (actionstate#4369). A word of their name is read
// in addresses alone, where the gate reads only the whole name: "Will" stands in
// many a refund sentence.
func auditHoldsOwn(events []sealedEvent, address, terms string) bool {
	address = unescapedWhole(address)
	theirs := personsSteps(events)
	text := address + "\n" + terms + "\n" + unescapedWhole(terms)
	if len(heldByThePerson(events, dealEvent{}).ownValuesIn(text)) > 0 {
		return true
	}
	secrets, words, placeWords := gateSecrets(theirs)
	words = append(words, auditShortWords(theirs)...)
	if gateCheck([]byte(text), secrets, append(words, placeWords...), nil, nil, 0) != nil ||
		dealCeilingGate([]byte(text), events, dealprofile.AudienceAudit) != nil {
		return true
	}
	addresses := strings.Join(append(termsEmail.FindAllString(terms, -1), address), "\n")
	var parts []string
	for _, f := range theirs[0].Event.Disclosure.Fields {
		if f.Class != "name" {
			continue
		}
		for _, part := range nameWord.FindAllString(strings.ToLower(foldText(f.Value)), -1) {
			if len(part) >= 2 && !isDigits(part) && !auditCommonWords[part] {
				parts = append(parts, part)
			}
		}
	}
	return gateCheck([]byte(addresses), nil, parts, nil, nil, 0) != nil
}

// personsSteps are the deal's steps cut down to what the person holds as their
// own, as heldByThePerson reads it: first one step with what they disclosed and
// the recipients of the emails held, those of a message forwarded in one too,
// then their own words.
func personsSteps(events []sealedEvent) []sealedEvent {
	own := &dealDisclosure{}
	out := []sealedEvent{{Event: dealEvent{Kind: "disclosure", Disclosure: own}}}
	for _, se := range events {
		if d := se.Event.Disclosure; d != nil {
			own.Fields = append(own.Fields, d.Fields...)
		}
	}
	held := heldByThePerson(events, dealEvent{})
	for _, se := range events {
		if se.Event.Evidence == nil || se.Event.Evidence.Email == nil {
			continue
		}
		raw := se.Event.Evidence.Email.Raw
		_, forwarded := emailShareTexts(raw)
		if msg, _ := emailText(raw); msg != nil {
			held.values = append(held.values, customerNames(msg.Header, forwarded)...)
		}
		for _, h := range forwarded {
			for _, k := range []string{"To", "Cc", "Delivered-To"} {
				if list, err := mail.ParseAddressList(h.Get(k)); err == nil {
					for _, a := range list {
						held.values = append(held.values, a.Address)
					}
				}
			}
		}
	}
	for _, v := range held.values {
		class := "name"
		if strings.Contains(v, "@") {
			class = "email"
		}
		if !slices.ContainsFunc(own.Fields, func(f dealDisclosureField) bool { return f.Value == v }) {
			own.Fields = append(own.Fields, dealDisclosureField{Class: class, Value: v})
		}
	}
	for _, w := range held.words {
		out = append(out, sealedEvent{Event: dealEvent{Kind: "message", Message: &dealMessage{From: "user", Text: w}}})
	}
	return out
}

var percentByte = regexp.MustCompile(`%[0-9A-Fa-f]{2}`)

// unescapedWhole is s with every percent escape read, however often it was
// encoded; a % that starts none stays. Each round makes it shorter.
func unescapedWhole(s string) string {
	for {
		plain := percentByte.ReplaceAllStringFunc(s, func(m string) string {
			b, _ := strconv.ParseUint(m[1:], 16, 8)
			return string([]byte{byte(b)})
		})
		if plain == s {
			return s
		}
		s = plain
	}
}
