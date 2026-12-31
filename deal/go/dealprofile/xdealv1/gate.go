// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"context"
	"fmt"
)

// The first-act gate (Steven; design 461 §7.2): a holder's first perform or
// payer settle of a deal is refused until the counterparty's stamp proof
// covers the counterparty's agreement (CanAct), on both sides, whether or not
// the agreement names a witness. A payee leg and a statement are never gated,
// nor is any act after the first. A deal whose counterparty runs no layer has
// no counterparty agreement or proof to wait for: its first act goes ahead,
// unguarded, and is not refused (Steven, design 461 §7.2). The receipt and the card say
// the other side sent no stamp proof, counted from the holder's receipt only;
// the status value carries that as counterparty_layer false.

// Why GateAct refused or marked an act (ActGate.Reason).
const (
	GateNoProof = "no_counterparty_proof" // no held stamp proof covers the counterparty's agreement
	// RefusedNamesAnother and RefusedNamesNoOne are reasons too: the agreement
	// received from the counterparty does not name the holder.
	GateNoLayer = "counterparty_no_layer" // the counterparty runs no layer: the act runs unguarded
)

// ActGateInput is what GateAct reads. Own is the holder's deal book before
// the act, in book order, opening with the holder's agreement. Act is the act
// to seal. CounterpartAgreement and CommitmentShelfLog are CanAct's. LeaveOut,
// read only when Act is a payer settle leg, names by payload commitment the
// records the gate may do without when they were lost outside the store: those
// certainly another deal's. Otherwise any such record refuses the act.
type ActGateInput struct {
	Own                  []Record
	Act                  Record
	CounterpartAgreement string
	CommitmentShelfLog   string
	LeaveOut             func(digest string) bool
}

// ActGate is GateAct's answer. Gated says the act is a first perform or payer
// settle. Allowed says it may be sealed. Unguarded says it is allowed only
// because the counterparty runs no layer, which the holder records. Reason
// names why an act was refused or is unguarded.
type ActGate struct {
	Gated     bool   `json:"gated"`
	Allowed   bool   `json:"allowed"`
	Unguarded bool   `json:"unguarded,omitempty"`
	Reason    string `json:"reason,omitempty"`
	// role is the holder's, when Reason says their agreement does not name it.
	role string
}

// Refusal says why the gate refused an act of the deal.
func (g ActGate) Refusal(dealID string) string {
	if g.Reason == RefusedNamesAnother || g.Reason == RefusedNamesNoOne || g.Reason == RefusedNotTraced || g.Reason == RefusedDiffersFromOffer {
		return RefusedSentence(g.role, g.Reason)
	}
	return "your first act on deal " + dealID + " waits on the other side's stamp proof: " + g.Reason
}

// GateAct applies the first-act gate (design 461 §7.2) to an act the holder is about to
// seal. It refuses input that is not the holder's book of the act's deal:
// an empty book, one that does not open with the agreement the holder has
// sealed for that deal (the counterparty's would invert counterparty_layer),
// or an act or record of another deal.
func (p *ReceiveProfile) GateAct(ctx context.Context, in ActGateInput) (ActGate, error) {
	if len(in.Own) == 0 {
		return ActGate{}, fmt.Errorf("xdealv1: gate: the holder's book is empty")
	}
	ag, ok := asAgree(in.Own[0].Body)
	if !ok || ag.Kind != KindAgreement {
		return ActGate{}, fmt.Errorf("xdealv1: gate: the holder's book does not open with its agreement")
	}
	deal := in.Own[0].Block.DealID
	// The flags read below are the holder's own agreement's: the
	// counterparty's says whether the holder runs the layer, the reverse.
	// Only a payment does without a lost record.
	if s, ok := bodyOf[SettleBody](in.Act.Body); !ok || s.Leg != LegPayer {
		in.LeaveOut = nil
	}
	o, err := p.oursLeaving(ctx, in.LeaveOut)
	if err != nil {
		return ActGate{}, err
	}
	mine, held := o.agreementRecord(deal)
	if !held {
		return ActGate{}, fmt.Errorf("xdealv1: gate: the holder has sealed no agreement of deal %q", deal)
	}
	got, err := Digest(in.Own[0])
	if err != nil {
		return ActGate{}, err
	}
	want, err := Digest(mine)
	if err != nil {
		return ActGate{}, err
	}
	if got != want {
		return ActGate{}, fmt.Errorf("xdealv1: gate: the book does not open with the holder's own agreement of deal %q", deal)
	}
	if in.Act.Block.DealID != deal {
		return ActGate{}, fmt.Errorf("xdealv1: gate: the act is of deal %q, the book of %q", in.Act.Block.DealID, deal)
	}
	acted := false
	for _, r := range in.Own[1:] {
		if r.Block.DealID != deal {
			return ActGate{}, fmt.Errorf("xdealv1: gate: a record of deal %q in the book of %q", r.Block.DealID, deal)
		}
		acted = acted || gatedAct(r)
	}
	if !gatedAct(in.Act) || acted {
		return ActGate{Allowed: true}, nil // not a first act
	}
	if ag.CounterpartyLayer == nil || !*ag.CounterpartyLayer {
		return ActGate{Gated: true, Allowed: true, Unguarded: true, Reason: GateNoLayer}, nil
	}
	covered, err := p.canAct(ctx, CanActInput{DealID: deal, CounterpartAgreement: in.CounterpartAgreement, CommitmentShelfLog: in.CommitmentShelfLog}, in.LeaveOut)
	if err != nil {
		return ActGate{}, err
	}
	if !covered {
		if ag.CounterpartyKey.V != nil {
			mine, err := p.holderKey(ctx, deal)
			if err != nil {
				return ActGate{}, err
			}
			why, err := CounterpartyRefusal(ctx, p.Shelf, deal, *ag.CounterpartyKey.V, mine)
			if err != nil {
				return ActGate{}, err
			}
			if why != "" {
				return ActGate{Gated: true, Reason: why, role: ag.Role}, nil
			}
		}
		return ActGate{Gated: true, Reason: GateNoProof}, nil
	}
	return ActGate{Gated: true, Allowed: true}, nil
}

// gatedAct reports whether r is an act the gate holds: a perform, or a
// payer leg.
func gatedAct(r Record) bool {
	if _, ok := bodyOf[PerformBody](r.Body); ok {
		return true
	}
	s, ok := bodyOf[SettleBody](r.Body)
	return ok && s.Leg == LegPayer
}
