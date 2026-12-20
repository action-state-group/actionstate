package deal

import (
	"github.com/action-state-group/evidencebook/deal/go/dealprofile"
)

// The authority line is what a buyer's agent renders back before a typed deal
// that allows pay opens (Everyday Rule 26: bounded task authority the user
// confirmed, rendered back before reliance). The user's yes to it is
// intent.confirmed; the task authority records the line as shown and a
// commitment to the yes in its asked member, so it is the user's reading that
// is sealed, never the agent's. Sherlock2's wording (evidencebook#839): the
// amount, not the seller, is in the authorized clause until the engine's rule
// 26 compares the seller; moving the seller in is the change that makes it do so.

// unconstrainedSeller is asked.seller when the user named no seller: nothing
// is filled in from an admission pack or the agent's pick.
const unconstrainedSeller = "unconstrained"

// authorityItem is the item the user asked for, as the baseline records it.
func (o dealOpen) authorityItem() string {
	if o.Intent.Asked.Item != "" {
		return o.Intent.Asked.Item
	}
	return o.Terms.Item
}

// confirmedAsked is the asked member of a task authority opened on the
// user's yes: the item and the seller the user picked as the baseline holds
// them (a keyed fingerprint, or unconstrained when none was named), the line
// as the user was shown it and the user's answer, each as a commitment.
func confirmedAsked(ta *dealIntent, open *dealOpen, key []byte, commit func(string) (string, error)) (map[string]interface{}, error) {
	asked := map[string]interface{}{"seller": unconstrainedSeller}
	if item := open.authorityItem(); item != "" {
		asked["item"] = item
	}
	if open.Who != (dealWho{}) {
		first := open.Who
		if first.Payee == "" {
			first.Payee = first.Name
		}
		if ids := counterpartyIDs(key, first); len(ids) > 0 {
			asked["seller"] = map[string]interface{}{"fp_alg": dealprofile.TypedFPAlg, "ids": ids}
		}
	}
	var err error
	if asked["said_commitment"], err = commit("confirmed"); err != nil {
		return nil, err
	}
	if ta.Rendered != "" {
		if asked["rendered_commitment"], err = commit("rendered"); err != nil {
			return nil, err
		}
	}
	return asked, nil
}
