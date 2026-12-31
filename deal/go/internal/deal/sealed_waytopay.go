// SPDX-License-Identifier: Apache-2.0

// The way to pay is held to what was sealed of it (actionstate#4319): the
// earlier checks and what the rules checker read for them, and the opening as
// stored. Where they differ from what a check states, the stricter is used
// and the person is asked. Before a deal's first payment nothing sealed holds
// the opening's way to pay (actionstate#4320).

package deal

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/action-state-group/actionstate/deal/go/agentact"
)

const (
	ruleWayToPayChanged = "way_to_pay_changed"
	ruleRefundableBoth  = "refundable_both"
	refundableBothLine  = "Your agent recorded this payment both as refundable and as not refundable. Treat it as not refundable."
)

// waysSaid are the ways to pay the deal's records state before events ends:
// the opening's and each earlier check's. A yes to a check settles it on that
// check's, and what was said before is dropped.
func (s *dealSession) waysSaid(ctx context.Context, dealID string, events []sealedEvent) []dealRecourse {
	if len(events) == 0 || events[0].Event.Open == nil {
		return nil
	}
	var said []dealRecourse
	add := func(r dealRecourse) {
		if r.Rail != "" || r.Refundable != nil {
			said = append(said, r)
		}
	}
	add(events[0].Event.Open.Recourse)
	checked := map[string]dealRecourse{} // verdict id -> the way it was checked on
	snapshots := map[string]*dealSnapshot{}
	for _, se := range events[1:] {
		switch e := se.Event; {
		case e.Kind == "snapshot" && e.Snapshot != nil && e.Snapshot.Action == "pay":
			snapshots[se.CapsuleID] = e.Snapshot
			if r := e.Snapshot.Recourse; r != nil {
				add(*r)
			}
		case e.Kind == "check" && e.Check != nil && snapshots[e.Check.Snapshot] != nil:
			var way dealRecourse
			if r := snapshots[e.Check.Snapshot].Recourse; r != nil {
				way = *r
			}
			if e.Check.Rules != nil && e.Check.Rules.InputID != "" {
				if r, ok := s.rulesInputWay(ctx, dealID, e.Check.Rules.InputID); ok {
					add(r)
					way = overlayRecourse(r, way)
				}
			}
			checked[se.CapsuleID] = way
		case e.Kind == "approval" && e.Approval != nil && e.Approval.Proceed:
			if way, ok := checked[e.Approval.Check]; ok && way.Rail != "" {
				said = []dealRecourse{way}
			}
		}
	}
	return said
}

// rulesInputWay is the way to pay the sealed input of an earlier check's rules
// run holds, false when it cannot be read.
func (s *dealSession) rulesInputWay(ctx context.Context, dealID, recordID string) (dealRecourse, bool) {
	if s.shelf == nil {
		return dealRecourse{}, false
	}
	book, err := s.shelf.Open(ctx, dealRulesLogID(dealID))
	if err != nil {
		return dealRecourse{}, false
	}
	record, err := book.Get(ctx, recordID)
	if err != nil || len(record.Header.PayloadCommitments) != 1 {
		return dealRecourse{}, false
	}
	payload, err := book.ResolvePayload(ctx, record.RecordID, record.Header.PayloadCommitments[0])
	if err != nil {
		return dealRecourse{}, false
	}
	in, err := agentact.DecodeRulesInput(payload)
	if err != nil || in.DealID != dealID {
		return dealRecourse{}, false
	}
	var read struct {
		Record struct {
			Input struct {
				Body struct {
					Recourse dealRecourse `json:"recourse"`
				} `json:"body"`
			} `json:"agent_input"`
		} `json:"record"`
	}
	if json.Unmarshal(in.Input, &read) != nil {
		return dealRecourse{}, false
	}
	return read.Record.Input.Body.Recourse, true
}

// stricterWay is the way to pay to use for a check stating now, given what was
// said before: a rail with no way back over one with it, and not refundable
// over refundable. rail is the first rail said that differs, "" for none;
// both is that one rail was said refundable and not.
func stricterWay(said []dealRecourse, now dealRecourse) (use dealRecourse, rail string, both bool) {
	now = now.onItsRail()
	use = now
	for _, r := range said {
		a, b := normRail(r.Rail), normRail(use.Rail)
		if a == "" || b == "" || a == normRail(now.Rail) {
			continue
		}
		if rail == "" {
			rail = r.Rail
		}
		if railsWithoutRecourse[a] && !railsWithoutRecourse[b] {
			use.Rail, use.Refundable, use.refundableOn = r.Rail, r.Refundable, ""
		}
	}
	yes, no := false, false
	for _, r := range append(said[:len(said):len(said)], use) {
		if r.Refundable == nil || r.Rail != "" && normRail(r.Rail) != normRail(use.Rail) {
			continue
		}
		yes, no = yes || *r.Refundable, no || !*r.Refundable
	}
	if both = yes && no; both {
		f := false
		use.Refundable, use.refundableOn = &f, use.Rail
	}
	return use, rail, both
}

// strictSnapshot is snap with the stricter way to pay, for the rules. The
// rules read what the checkout itself states: an earlier word may make that
// stricter, and never fills in a way to pay or a refund it leaves out.
func strictSnapshot(s dealState, snap dealSnapshot) dealSnapshot {
	if snap.Action != "pay" || len(s.said) == 0 {
		return snap
	}
	now := s.wayToPay()
	if snap.Recourse != nil {
		now = overlayRecourse(now, *snap.Recourse)
	}
	use, rail, both := stricterWay(s.said, now)
	if rail == "" && !both {
		return snap
	}
	var stated dealRecourse
	if snap.Recourse != nil {
		stated = *snap.Recourse
	}
	if stated.Rail == "" && !railsWithoutRecourse[normRail(use.Rail)] {
		use.Rail = ""
	}
	if stated.Refundable == nil && use.Refundable != nil && *use.Refundable {
		use.Refundable = nil
	}
	snap.Recourse = &use
	return snap
}

// saidRails names every way to pay said before that differs from now's.
func saidRails(said []dealRecourse, now dealRecourse) string {
	var names, seen []string
	for _, r := range said {
		rail := normRail(r.Rail)
		if rail == "" || rail == normRail(now.onItsRail().Rail) || slices.Contains(seen, rail) {
			continue
		}
		seen, names = append(seen, rail), append(names, railName(r.Rail))
	}
	if n := len(names); n > 1 {
		return strings.Join(names[:n-1], ", ") + " and " + names[n-1]
	}
	return strings.Join(names, "")
}

// wayToPayAsks are the differences the stricter way to pay adds. A change the
// stored agreement already shows keeps that difference's words.
func wayToPayAsks(s dealState, snap dealSnapshot, stated dealRecourse, differences []dealDifference) []dealDifference {
	if snap.Action != "pay" || len(s.said) == 0 {
		return differences
	}
	use, rail, both := stricterWay(s.said, stated)
	agreed := s.agreedRecourse
	drop := func(field string) {
		var kept []dealDifference
		for _, d := range differences {
			if d.Rule != "recourse_changed" || d.Field != field {
				kept = append(kept, d)
			}
		}
		differences = append([]dealDifference{}, kept...)
	}
	if rail != "" && (normRail(agreed.Rail) == "" || normRail(agreed.Rail) == normRail(stated.Rail)) {
		drop("rail")
		differences = append(differences, dealDifference{Question: "recourse", Rule: ruleWayToPayChanged, Field: "rail",
			Text: fmt.Sprintf("The way to pay changed: earlier this deal said %s, now it says %s.", saidRails(s.said, stated), railName(stated.Rail))})
	}
	rawChange := agreed.Refundable != nil && stated.Refundable != nil && *agreed.Refundable != *stated.Refundable && !*stated.Refundable
	if both && use.Refundable != nil && !rawChange {
		drop("refundable")
		differences = append(differences, dealDifference{Question: "recourse", Rule: ruleRefundableBoth, Field: "refundable", Text: refundableBothLine})
	}
	return differences
}
