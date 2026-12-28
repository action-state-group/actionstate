// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// A seller's item reference on x-deal-v1 (evidencebook#2654): `--item-ref` on
// `deal offer` or `deal receive` says which single item a sale is of. It is
// kept only here, on the seller's device, as its SHA-256, and reaches the
// pinned rules checker alone, as the item_ref of a commit check and of the
// history's acts, so that one item is not accepted by two buyers. No record,
// offer file or receipt carries it.
const dealItemRefsSchema = `CREATE TABLE IF NOT EXISTS deal_item_refs (deal_id TEXT PRIMARY KEY, ref TEXT NOT NULL)`

const itemRefFlagHelp = "Selling: your own name for the single item this sale is of, so you don't commit it to two buyers. Kept on this device only; use the same name only for the same single item"

// dealItemRefDigest is what is stored and sent for a reference.
func dealItemRefDigest(ref string) string {
	sum := sha256.Sum256([]byte(ref))
	return hex.EncodeToString(sum[:])
}

// The two kinds of reference are hashed apart, so no name the seller gives
// can match the one standing for a deal with none.
func itemRefDigest(ref string) string { return dealItemRefDigest("given/" + ref) }

// noItemRefDigest stands for the item of a deal with no reference in a history
// sent beside a reference: it matches no reference and no other deal, so that
// deal's acceptance is neither this item's nor unknown.
func noItemRefDigest(dealID string) string {
	return dealItemRefDigest("none/" + dealID)
}

// setItemRef keeps a deal's reference. It is set once: the same one again is
// accepted, another is refused, since an acceptance already given stands for
// the item named first.
func (s *dealSession) setItemRef(ctx context.Context, dealID, ref string) error {
	if err := s.refuseAnotherItemRef(ctx, dealID, ref); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO deal_item_refs (deal_id, ref) VALUES (?, ?) ON CONFLICT(deal_id) DO NOTHING`, dealID, itemRefDigest(ref))
	return err
}

// refuseAnotherItemRef refuses a reference for a deal that has another one.
func (s *dealSession) refuseAnotherItemRef(ctx context.Context, dealID, ref string) error {
	held, ok, err := s.itemRefOf(ctx, dealID)
	if err == nil && ok && held != itemRefDigest(ref) {
		return cli.InputError("deal " + dealID + " already has another item reference, which cannot be changed")
	}
	return err
}

// itemRefOf is one deal's stored reference, and whether it has one.
func (s *dealSession) itemRefOf(ctx context.Context, dealID string) (string, bool, error) {
	if _, err := s.db.ExecContext(ctx, dealItemRefsSchema); err != nil {
		return "", false, err
	}
	var ref string
	err := s.db.QueryRowContext(ctx, `SELECT ref FROM deal_item_refs WHERE deal_id=?`, dealID).Scan(&ref)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return ref, true, readableItemRef(dealID, ref)
}

func readableItemRef(dealID, ref string) error {
	if b, err := hex.DecodeString(ref); err != nil || len(b) != sha256.Size {
		return cli.InputError("the item reference of deal " + dealID + " cannot be read, so whether this item is already sold is not known")
	}
	return nil
}

// itemRefs is every stored reference by deal id. One that cannot be read
// refuses the check: the rule would otherwise pass without it.
func (s *dealSession) itemRefs(ctx context.Context) (_ map[string]string, err error) {
	if _, err := s.db.ExecContext(ctx, dealItemRefsSchema); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT deal_id, ref FROM deal_item_refs`)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	refs := map[string]string{}
	for rows.Next() {
		var deal, ref string
		if err := rows.Scan(&deal, &ref); err != nil {
			return nil, err
		}
		if err := readableItemRef(deal, ref); err != nil {
			return nil, err
		}
		refs[deal] = ref
	}
	return refs, rows.Err()
}

// itemRefFreed reports whether a deal's offer ended with no agreement
// (cancelled or declined): x-deal-v1 ends only an offer not yet agreed to, so
// no payment rests on it and its item may be sold in another deal.
func (s *dealSession) itemRefFreed(ctx context.Context, dealID string) (bool, error) {
	var state string
	err := s.db.QueryRowContext(ctx, `SELECT state FROM deal_versions WHERE deal_id=?`, dealID).Scan(&state)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return state == "cancelled" || state == "declined", err
}

// counterChain is the deals of the offers this deal's offer counters, back to
// the first: a renegotiation with the same party. Each x-deal-v1 offer has its
// own deal id, so the offer's counter_to is what ties them.
func (s *dealSession) counterChain(ctx context.Context, dealID string) (map[string]bool, error) {
	chain := map[string]bool{}
	d, err := s.v1DealOf(ctx, dealID)
	if err != nil || d == nil {
		return chain, err
	}
	held, err := s.offerByDigest(ctx, d.OfferDigest)
	if err != nil || held == nil {
		return chain, err
	}
	parties := offerParties(held.Signer, held.Record)
	for seen := map[string]bool{}; held != nil; {
		prop, ok := held.Record.Body.(*xdealv1.ProposeBody)
		if !ok {
			return nil, fmt.Errorf("the held offer of deal %s is not an offer", held.Record.Block.DealID)
		}
		if prop.CounterTo == nil || seen[prop.CounterTo.Digest] {
			break
		}
		seen[prop.CounterTo.Digest] = true
		if held, err = s.offerByDigest(ctx, prop.CounterTo.Digest); err != nil {
			return nil, err
		}
		// An offer to or from someone else is not this renegotiation.
		if held != nil && offerParties(held.Signer, held.Record) == parties {
			chain[held.Record.Block.DealID] = true
		}
	}
	delete(chain, dealID)
	return chain, nil
}

// offerParties is the two keys of an offer, in a fixed order.
func offerParties(signer string, r xdealv1.Record) [2]string {
	to := ""
	if prop, ok := r.Body.(*xdealv1.ProposeBody); ok && prop.To.V != nil {
		to = *prop.To.V
	}
	if to < signer {
		return [2]string{to, signer}
	}
	return [2]string{signer, to}
}

// setCheckItemRef adds the current deal's reference to a seller's commit
// check, and to each history act the reference of its deal: its own, or one
// that matches nothing when it has none, when its offer ended unagreed, or
// when it is an earlier offer this one counters. A deal with no reference
// sends nothing, as before there were references.
func (s *dealSession) setCheckItemRef(ctx context.Context, dealID string, input map[string]interface{}, history []interface{}, sent map[string]sentAct) error {
	// With none for this deal the check is as it was, whatever else is stored.
	ref, ok, err := s.itemRefOf(ctx, dealID)
	if err != nil || !ok {
		return err
	}
	stores, err := s.profileStores(ctx)
	if err != nil {
		return err
	}
	// Every store's deals with a reference, and the store each is in.
	refs, in := map[string]string{}, map[string]*dealSession{}
	for _, st := range stores {
		more, err := st.itemRefs(ctx)
		if err != nil {
			return err
		}
		for deal, item := range more {
			refs[deal], in[deal] = item, st
		}
	}
	chain, err := s.counterChain(ctx, dealID)
	if err != nil {
		return err
	}
	// The deals of the same item whose acceptance still holds it.
	holding := map[string]bool{}
	for deal, item := range refs {
		if item != ref || deal == dealID || chain[deal] {
			continue
		}
		freed, err := in[deal].itemRefFreed(ctx, deal)
		if err != nil {
			return err
		}
		if !freed {
			holding[deal] = true
		}
	}
	for _, h := range history {
		record, ok := h.(map[string]interface{})
		if !ok {
			continue
		}
		if _, has := record["item_ref"]; has {
			continue
		}
		id, _ := record["capsule_id"].(string)
		act, known := sent[id]
		if !known {
			return errors.New("a history act has no deal, so whether this item is already sold is not known")
		}
		item, has := refs[act.deal]
		if !has || act.deal != dealID && item == ref && !holding[act.deal] {
			item = noItemRefDigest(act.deal)
		}
		record["item_ref"] = item
	}
	// A commit the seller approved holds the item from then on, before
	// anything is done on it and after its acts leave the history: it is
	// given as an act.
	for _, deal := range slices.Sorted(maps.Keys(holding)) {
		record, err := in[deal].acceptedCommitRecord(ctx, deal)
		if err != nil {
			return err
		}
		if record != nil {
			// As the history's own rewrite: from another seller's store it
			// goes under this deal's operator, with no signature (which holds
			// that store's key) and no payee keyed under that store's secret.
			if in[deal] != s {
				record["operator"] = s.operator()
				delete(record, "signature")
				delete(record, "counterparty_profile")
			}
			record["item_ref"] = ref
			history = append(history, record)
		}
	}
	input["history"] = history
	input["item_ref"] = ref
	return nil
}

// acceptedCommitRecord is the history record of a deal's approved commit,
// whether or not an act has used it: the acts age out of the history, and the
// item stays held. nil when it has none. A deal that cannot be read
// refuses the check.
func (s *dealSession) acceptedCommitRecord(ctx context.Context, dealID string) (map[string]interface{}, error) {
	events, err := s.v1StoredEvents(ctx, dealID)
	if err != nil {
		return nil, err
	}
	commits := map[string]bool{} // verdicts of commit checks
	snapshots := map[string]bool{}
	approval := -1
	for i, se := range events {
		switch e := se.Event; {
		case e.Snapshot != nil && e.Snapshot.Action == "commit":
			snapshots[se.CapsuleID] = true
		case e.Check != nil && snapshots[e.Check.Snapshot]:
			commits[se.CapsuleID] = true
		case e.Approval != nil && e.Approval.Proceed && e.Approval.Reason == "" && commits[e.Approval.Check]:
			approval = i
		}
	}
	if approval < 0 {
		return nil, nil
	}
	amount := int64(0)
	act, err := s.fixStep(dealID, events, dealEvent{Kind: "act", Act: &dealAct{Action: "commit", AmountMinor: &amount, AuthorizedBy: events[approval].CapsuleID}})
	if err != nil {
		return nil, err
	}
	// Accepted when the seller approved it, not when the history is read.
	act.At = events[approval].Event.At
	id := v1EventID(dealID, act.N)
	events = append(events, sealedEvent{CapsuleID: id, Sequence: uint64(act.N), Event: act})
	record, complete := s.v1HistoryAct(dealID, id, events)
	if record == nil || !complete {
		return nil, fmt.Errorf("the accepted commitment of deal %s cannot be read, so whether this item is already sold is not known", dealID)
	}
	return record, nil
}

// checkedCommitDeal is the deal of the checked step when it is a seller's
// x-deal-v1 commit, else "".
func (s *dealSession) checkedCommitDeal(checked string, events []sealedEvent) string {
	if !s.v1 || dealRole(events) != dealRoleSeller {
		return ""
	}
	for _, se := range events {
		if se.CapsuleID == checked && se.Event.Snapshot != nil && se.Event.Snapshot.Action == "commit" {
			return se.Event.DealID
		}
	}
	return ""
}
