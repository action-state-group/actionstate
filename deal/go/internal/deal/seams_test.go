// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"errors"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/actionstate/deal/go/rowstatus"
	"github.com/action-state-group/actionstate/deal/go/standardhistory"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// Shorter forms of calls the package makes, kept for its tests.

// gateFirstAct applies Steven's first-act gate (u610, u611; evidencebook
// GateAct) to an act the holder is about to seal in its deal book: a first
// perform or payer settle is refused until the counterparty's stamp proof
// covers its agreement, on both sides; a counterparty with no layer is not
// refused, and the answer says so (Unguarded), for the receipt to state. A
// payee leg, a statement and every later act are never gated. The act is the
// record the writer will seal, with its body and type; commitmentShelfLog is
// the shelf log the counterparty's published evidence commitment names, passed
// whenever the holder holds that commitment and "" when it holds none.
func (s *dealSession) gateFirstAct(ctx context.Context, dealID string, act xdealv1.Record, commitmentShelfLog string) (xdealv1.ActGate, error) {
	if s.v1Profile == nil {
		return xdealv1.ActGate{}, errors.New("the first-act gate needs the shelf opened for x-deal-v1 records (v1ReceiveContext)")
	}
	d, err := s.v1DealOf(ctx, dealID)
	if err != nil {
		return xdealv1.ActGate{}, err
	}
	if d == nil || d.OwnAgreementID == "" {
		return xdealv1.ActGate{}, cli.InputError("deal " + dealID + " has no agreement of yours yet: `deal agree` opens your deal book")
	}
	own, err := s.ownBookV1(ctx, d)
	if err != nil {
		return xdealv1.ActGate{}, err
	}
	act.Block.DealID = dealID
	return s.v1Profile.GateAct(ctx, xdealv1.ActGateInput{Own: own, Act: act, CounterpartAgreement: d.CounterpartyAgreement, CommitmentShelfLog: commitmentShelfLog})
}

// dealAssess is `verify --bundle`'s verdict, page verdict and report for a
// deal copy, with the plugin's reader. A reader bug is returned as an error.
func dealAssess(value map[string]interface{}) (verdict, pageVerdict string, report map[string]any, err error) {
	return cli.AssessBundle(value, nil, newDealReader)
}

// standardHistory3 derives the /3 card as of tick n, or the newest finished
// tick when n is 0. The tick must be a stamp's: Handover refuses another.
func (s *dealSession) standardHistory3(ctx context.Context, tick uint64) (standardHistoryCard, error) {
	return s.standardHistoryV1(ctx, tick, standardhistory.Derivation3)
}

// rowsAndDisputes3 is a deal's row results and its disputes as of at (SH
// §11.1 "One card, one time"): both read the same records, each row's input
// resolved once with the stamps' times (xdealv1.ResolveRow), so a record
// whose time is after at exists for neither.
func rowsAndDisputes3(v xdealv1.StatusValue, at string, stamps map[uint64]string, six bool) ([]standardhistory.Row, []standardhistory.Dispute, error) {
	return rowsAndDisputes(v, at, stamps, six, false)
}

// rowsAndDisputes is rowsAndDisputes3 that also fills each dispute's finality
// when seven (a /7 card, SH §16).
func rowsAndDisputes(v xdealv1.StatusValue, at string, stamps map[uint64]string, six, seven bool) ([]standardhistory.Row, []standardhistory.Dispute, error) {
	return rowsAndDisputesFor(v, at, stamps, six, seven, false)
}

// disputesAsOf is the status value's disputes as they stand at at, from the
// rows' inputs resolved as of at (SH §11.1 "One card, one time"). The status
// value is written with its fact, before any anchor, so its disputes read
// every record the books held then; the card reads only those that exist as
// of at, by rowstatus's test: a record whose time is after at does not yet
// exist, and one with no time exists.
//
// The status value builds its disputes and each row's input.disputes in one
// loop and one order (per row, the buyer's book then the seller's, each in
// book order), so the k-th dispute of a row is its k-th input dispute, which
// carries the record's time; any other shape is a corrupt status value.
//
// A dispute whose time is after at is no entry. It is withdrawn as of at
// when a withdrawal of its claimant on the row exists by then and is not
// earlier than the dispute, read from the held records alone, never from the
// status value's outcome, which may rest on a withdrawal made after at. A
// book's times never decrease, so a withdrawal after the dispute in its book
// is never missed. The time cannot order a withdrawal and a dispute of the
// same time, or one with no time, so such a held withdrawal reads as
// withdrawing the dispute even where it came first in the book; that is how
// the row rule reads every held withdrawal of the claimant (rowstatus
// withdraws all its disputes on the row), so the tally and the row agree.
// Otherwise it is resolved by the ruling rowstatus's rule 1
// reads, the row's first final ruling held as of at, none while the case
// book forked: against whom is the row's ruling_against, the profile keeping
// one final ruling per row in an unforked case book (xdealv1.SealRuling);
// with none held, the dispute is open.
func disputesAsOf(v xdealv1.StatusValue, inputs []rowstatus.Input, at string) ([]xdealv1.StatusDispute, error) {
	out, _, err := disputesAsOfRefs(v, inputs, at)
	return out, err
}

// recordSHCut keeps the cut time of the tick just made (the newest only: a
// card as of an older tick falls back to that tick's coarsened time).
func recordSHCut(p cli.Profile, n uint64, at time.Time) error {
	return recordSHCutUnstated(p, n, at, nil)
}
