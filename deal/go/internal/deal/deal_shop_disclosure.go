// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// What `deal shop order` gives the shop goes on the deal before the request, as
// the disclosure the agent noted by hand until now (actionstate#4586). The yes
// to the payment never covers it: the details have a check of their own.

// given are the details of order.json by kind, each value once. An address is
// of the kind place.
func (in *shopOrderInput) given(place string) (fields []dealDisclosureField) {
	add := func(class, sep string, a shopPostal, names ...string) {
		var parts []string
		for _, name := range names {
			if v := strings.TrimSpace(a[name]); v != "" {
				parts = append(parts, v)
			}
		}
		f := dealDisclosureField{Class: class, Value: strings.Join(parts, sep)}
		if f.Value != "" && !slices.Contains(fields, f) {
			fields = append(fields, f)
		}
	}
	for _, a := range []shopPostal{in.Billing, in.Shipping} {
		add("name", " ", a, "first_name", "last_name", "company")
		add(place, ", ", a, "address_1", "address_2", "city", "state", "postcode", "country")
		add("phone", "", a, "phone")
		add("email", "", a, "email")
	}
	return fields
}

// placeClass is the kind the latest share check gave the address: a person's
// home or any other street address.
func placeClass(events []sealedEvent) string {
	for _, se := range slices.Backward(events) {
		if snap := se.Event.Snapshot; snap != nil && snap.Action == "share_contact" {
			if slices.Contains(snap.Disclosing, "home_address") {
				return "home_address"
			}
			return "address"
		}
	}
	return "address"
}

func disclosedKinds(fields []dealDisclosureField) (kinds []string) {
	for _, f := range fields {
		if f.Class == "home_address" {
			f.Class = "address"
		}
		kinds = append(kinds, f.Class)
	}
	slices.Sort(kinds)
	return slices.Compact(kinds)
}

// toldCheckout is the Order of what `deal shop checkout` gives the shop to open
// a checkout: no order rests on that yes.
const toldCheckout = "checkout"

// onTheWeb is whether the details may be the ones a shop's website is about to
// get. A note that names a mail, a text or any other way is of details that went
// out already, so its yes is used.
func (d *dealDisclosure) onTheWeb() bool { return d.Channel == "" || d.Channel == "web" }

// notes is whether the disclosure d says just what the order gives. One this
// tool sealed has the order's own fields. A note is in the agent's own words: each
// of its fields is one of the order's details whole, and each detail of the order
// is in it. Only the state and the country of an address may be left out.
func (in *shopOrderInput) notes(d *dealDisclosure) bool {
	if d.To != "counterparty" {
		return false
	}
	if d.Order != "" {
		return slices.Equal(d.Fields, in.given("address")) || slices.Equal(d.Fields, in.given("home_address"))
	}
	// The same words in the same order; only case, commas and spaces may differ.
	plain := func(s string) string {
		return strings.Join(strings.Fields(strings.ToLower(strings.ReplaceAll(s, ",", " "))), " ")
	}
	noted := make([]bool, len(d.Fields))
	for _, a := range []shopPostal{in.Billing, in.Shipping} {
		one := shopOrderInput{Billing: a}
		for _, detail := range one.given("address") {
			spelled := []string{plain(detail.Value)}
			if detail.Class == "address" {
				for _, left := range [][]string{{"state"}, {"country"}, {"state", "country"}} {
					short := maps.Clone(a)
					for _, name := range left {
						delete(short, name)
					}
					for _, f := range (&shopOrderInput{Billing: short}).given("address") {
						if f.Class == "address" {
							spelled = append(spelled, plain(f.Value))
						}
					}
				}
			}
			found := false
			for i, f := range d.Fields {
				if disclosedKinds([]dealDisclosureField{f})[0] == detail.Class && slices.Contains(spelled, plain(f.Value)) {
					noted[i], found = true, true
				}
			}
			if !found {
				return false
			}
		}
	}
	return !slices.Contains(noted, false)
}

// orderStates are the folder's order states.
func (h *shopHold) orderStates() (states []shopOrderState, err error) {
	paths, err := filepath.Glob(filepath.Join(h.dir, "order-*.json"))
	if err != nil {
		return nil, err
	}
	for _, path := range paths {
		st, err := readShopOrder(path)
		if err != nil {
			return nil, err
		}
		states = append(states, st)
	}
	return states, nil
}

// orderAnswer is whether the evidence is a shop's answer to an order request
// this tool sent.
func orderAnswer(e *dealEvidence) bool {
	if e == nil || e.Wrapped == nil {
		return false
	}
	asked := shopAbout.FindStringSubmatch(e.About)
	return asked != nil && asked[1] == "POST" && asked[2] == wooCheckout
}

// openDisclosure is a disclosure of this order's details that no attempt used
// and whose yes still stands, or nil: the agent's own note, or one of a run
// that stopped before its order state.
func (b *shopBuy) openDisclosure() (*sealedEvent, error) {
	states, err := b.h.orderStates()
	if err != nil {
		return nil, err
	}
	opened, err := b.h.newest()
	if err != nil {
		return nil, err
	}
	used := map[string]bool{}
	from := 0 // an attempt of an older version names no disclosure: none from before it is open
	for i, se := range b.events {
		if !orderAnswer(se.Event.Evidence) {
			if e := se.Event.Evidence; e != nil && e.Gave != "" {
				used[e.Gave] = true // a checkout was opened with it
			}
			continue
		}
		if gave := se.Event.Evidence.Gave; gave != "" {
			used[gave] = true
		} else {
			from = i + 1
		}
	}
	for _, st := range states {
		if st.Gave != "" {
			used[st.Gave] = true
			continue
		}
		prefix := fmt.Sprintf("answer %d: ", st.N)
		if !slices.ContainsFunc(b.events, func(se sealedEvent) bool {
			return orderAnswer(se.Event.Evidence) && strings.HasPrefix(se.Event.Evidence.About, prefix)
		}) {
			return nil, nil // when it went out is not known
		}
	}
	for i, se := range slices.Backward(b.events) {
		d := se.Event.Disclosure
		if i < from {
			break
		}
		// A checkout may have been opened with the agent's own note and its answer
		// lost: none up to the newest checkout's is open, nor one from before this
		// folder was the deal's.
		if d != nil && d.Order == "" && se.Event.N <= max(opened.Step, b.h.TiedAt) {
			continue
		}
		if d == nil || d.Order == toldCheckout || !d.onTheWeb() || d.AuthorizedBy == "" || used[se.CapsuleID] || !b.in.notes(d) {
			continue
		}
		at, err := time.Parse(time.RFC3339, se.Event.At)
		if err != nil {
			return nil, err
		}
		// The same rules again, as if this disclosure were being sealed: what
		// came since may have ended its yes.
		others := slices.Delete(slices.Clone(b.events), i, i+1)
		if by, _, _ := authorizeAct(others, dealAct{Action: d.action()}, at); by == d.AuthorizedBy {
			return &se, nil
		}
	}
	return nil, nil
}

// disclose puts what the order gives the shop on the deal. Without a yes for
// these details nothing is sealed, and the outcome says what to ask.
func (b *shopBuy) disclose(ctx context.Context) (gave string, held *shopOutcome, err error) {
	open, err := b.openDisclosure()
	if err != nil {
		return "", nil, err
	}
	if open != nil {
		return open.CapsuleID, nil, nil
	}
	d := &dealDisclosure{To: "counterparty", Channel: "web", Fields: b.in.given(placeClass(b.events)), Order: b.check}
	if err := d.validate(); err != nil {
		return "", nil, err
	}
	pause, err := b.s.authorizeDisclosure(ctx, b.h.Deal, b.events, d)
	if err != nil {
		return "", nil, err
	}
	if pause != nil || d.AuthorizedBy == "" {
		out := b.result(shopAskDetails, "", nil)
		kinds := make([]string, 0, len(d.Fields))
		for _, f := range d.Fields {
			if !slices.Contains(kinds, f.Class) {
				kinds = append(kinds, f.Class)
			}
		}
		out.Next = `no order was sent, so this tool gave the shop none of the person's details: no yes of theirs covers them. Run deal check --deal ` + b.h.Deal +
			` with "action": "share_contact", "disclosing_to": "counterparty" and "disclosing": ["` + strings.Join(kinds, `", "`) +
			`"], show its card, and once it passes or they say yes, run this command again. Note no disclosure yourself: this command does`
		return "", out, nil
	}
	se, err := b.s.seal(ctx, b.h.Deal, b.events, dealEvent{Kind: "disclosure", Disclosure: d})
	if err != nil {
		return "", nil, err
	}
	b.events = append(b.events, se)
	shopSeamsOf(ctx).stop("details recorded")
	return se.CapsuleID, nil, nil
}
