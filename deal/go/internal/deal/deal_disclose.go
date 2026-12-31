// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"slices"
	"strings"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// authorizeDisclosure says in d what covers the telling, before it is sealed.
// held is the answer to print when the telling must wait for the user:
// nothing is sealed then.
func (s *dealSession) authorizeDisclosure(ctx context.Context, dealID string, events []sealedEvent, d *dealDisclosure) (held map[string]any, err error) { //nolint:antislop // held is a command's printed answer, a document like every other one here
	// Covered by the same rules as an action: a check of
	// share_contact (or share_credentials) answered with proceed,
	// and no approval covers two steps.
	open := events[0].Event.Open
	if !slices.Contains(dealPointsOfNoReturn[open.Type], d.action()) {
		return nil, cli.InputError("this deal type has no " + d.action() + " point of no return")
	}
	d.AuthorizedBy, d.Reason, d.Rule = authorizeAct(events, dealAct{Action: d.action()}, cli.Clock().UTC())
	// The representation gate, before first tellings: a telling it
	// holds is authorized by nothing.
	if hold := representationHold(events, d.action()); d.AuthorizedBy != "" && hold != "" {
		d.AuthorizedBy, d.Reason, d.Rule = "", hold, ruleRepresentationMissing
	}
	// A seller gives out where the item is only for an offer the
	// other party accepted, as a commit is.
	if d.AuthorizedBy != "" && d.addressed() && dealRole(events) == dealRoleSeller && dealRecordSet(dealEvent{}, events) == recordsTyped {
		if d.Accepted, d.Reason, d.Rule = offerAccepted(events); d.Rule != "" {
			d.AuthorizedBy = ""
		}
	}
	// An approval covers a telling only to the party its check was
	// about: approving the address for the seller is not approving
	// it for a courier.
	if d.AuthorizedBy != "" && !sameRecipient(events, d.AuthorizedBy, *d, *open) {
		d.AuthorizedBy, d.Reason, d.Rule = "", "that approval was for a telling to someone else", "approval_for_another_party"
	}
	// Noting runs when the form is filled, before it is sent: a
	// class going to this recipient for the first time that no
	// approved check named is held, and nothing is sealed. Leaving
	// a class out of the check is no way around its first telling.
	memory, err := s.counterpartyMemory(ctx, dealID)
	if err != nil {
		return nil, err
	}
	leg := legWho(events)
	keys := disclosureRecipientKeys(*d, leg, open.Channel)
	if first := firstTellings(events, d.AuthorizedBy, d.Fields, memory, keys); len(first) > 0 {
		name := recipientName(leg)
		if d.Who != nil && namedRecipient(d.To) {
			name = recipientName(*d.Who)
		}
		words := make([]string, len(first))
		// leaked and fresh are held; told and named (new, named by
		// the approved check) are given beside them.
		var leaked, fresh, told, named []string
		for i, c := range first {
			words[i] = classWord(c)
			if memory.leakedBefore(keys, c) {
				leaked = append(leaked, c)
			} else {
				fresh = append(fresh, c)
			}
		}
		// A class outside first was named by the approved check or
		// told already: one they have (told, or gone before without
		// the user's OK) is "which they already have", any other
		// "which would be new to them".
		for _, f := range d.Fields {
			if slices.Contains(first, f.Class) || slices.Contains(told, f.Class) || slices.Contains(named, f.Class) {
				continue
			}
			if memory.toldBefore(keys, f.Class) != "" || memory.leakedBefore(keys, f.Class) {
				told = append(told, f.Class)
			} else {
				named = append(named, f.Class)
			}
		}
		// Never "first time" for a class that went to them before
		// without the user's OK; the note names every class the
		// telling gives, as the card does.
		// In every branch the note names each class the telling gives.
		w, _ := cli.ActiveWording(s.p)
		reason := "First time telling " + name + " your " + strings.Join(words, ", ") + ", and no check the user approved named it"
		others := alsoShares(w, told, named)
		if others != "" {
			reason += "."
		}
		if len(leaked) > 0 {
			reason = w.Line("disclosure.held.unapproved", cli.V{"name": name, "what": disclosureWords(w, leaked)})
			others = alsoShares(w, told, append(slices.Clone(fresh), named...))
		}
		if others != "" {
			reason += " " + w.Line("disclosure.held.also", cli.V{"others": others})
		}
		return map[string]any{
			"deal_id": dealID, "proceed": false, "verdict": "pause", "held": first,
			"reason": reason,
			"next":   `do not send it; run deal check with "disclosing" naming ` + d.classNames() + `, show its card, and run this again only once the user approves`,
		}, nil
	}
	if class := uncheckedClass(events, d.AuthorizedBy, d.Fields); d.AuthorizedBy != "" && class != "" {
		d.AuthorizedBy, d.Reason, d.Rule = "", "the check did not name your "+classWord(class), "class_not_checked"
	}
	return nil, nil
}

// classNames names every class of a telling as deal check takes it: a check that
// left out one the recipient has already would not cover the telling.
func (d dealDisclosure) classNames() string {
	var names []string
	for _, f := range d.Fields {
		names = append(names, f.Class)
	}
	return strings.Join(sortedClasses(names), ", ")
}
