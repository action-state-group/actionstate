// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"errors"
	"fmt"

	"github.com/action-state-group/evidencebook/deal/go/dealprofile"
)

// GapState says why a step of a deal's journal is not among the records a
// reader holds.
type GapState string

const (
	// GapMissing: a step of the deal's own, sealed locally, whose record the
	// journal does not hold (its append is still pending).
	GapMissing GapState = "missing"
	// GapUnreadable: a step of the deal's own, known by its local digest,
	// whose record the journal holds but whose payload is withheld or deleted.
	GapUnreadable GapState = "unreadable"
	// GapUnknownOwner: a journal record whose payload is withheld or deleted
	// and that no deal's step names, so it may be a record of this deal.
	GapUnknownOwner GapState = "unknown-owner"
	// GapMisordered: a step whose record stands in the journal before the
	// record of an earlier step of the same deal.
	GapMisordered GapState = "misordered"
)

// Gap is a record the deal's journal view lacks, placed among the records it
// returned: After is how many of them stand before it (len(journal) for one
// that is not yet in the journal). Kind, RecordType, N and Digest are the step's own
// (empty and 0 when the owner is unknown, except Digest, the record's).
type Gap struct {
	State GapState
	After int
	Kind  string
	// RecordType is the type of the record the step sealed ("" when not
	// known: a step sealed before the store kept it).
	RecordType string
	N          int64
	Digest     string
}

// CouldNotCheckError is an authorization that cannot be decided because the
// journal view lacks a record it may depend on. It is not a refusal on the
// merits: with the record held, the answer could go either way.
type CouldNotCheckError struct{ Reason string }

func (e *CouldNotCheckError) Error() string { return "could not check: " + e.Reason }

// inertTypes are the record types that can never change what an act is
// authorized by: a disclosure and a claim (the authorization walk reads
// neither, and ChangesDetails does not list them). A step whose record type
// is not known, or is another, is taken to change an authorization.
var inertTypes = map[string]bool{"disclosure": true, TypeClaim: true}

// CheckActsGaps is CheckActs over a journal view that may lack records. When
// gaps leave an authorization undecidable it returns a *CouldNotCheckError
// and reads no act: a step of the deal's own that can change an
// authorization is missing, unreadable or out of order, or a pick by place
// has a record the view lacks between the latest options step it can read
// and itself, so the list it names may be a newer one. Records of unknown
// owner count only for picks by place, as a withheld record gives no deal.
func CheckActsGaps(journal []Record, gaps []Gap, ins []ActIn) ([]ActAuthorization, error) {
	if len(ins) > 0 {
		if err := undecidable(journal, gaps); err != nil {
			return nil, err
		}
	}
	return CheckActs(journal, ins)
}

func undecidable(journal []Record, gaps []Gap) error {
	for _, g := range gaps {
		if g.State != GapUnknownOwner && !inertTypes[g.RecordType] {
			what := g.RecordType
			if what == "" {
				what = "a step of kind " + g.Kind
			}
			return &CouldNotCheckError{Reason: fmt.Sprintf("step %d of the deal (%s) is %s in the journal", g.N, what, g.State.where())}
		}
	}
	if i, err := UnverifiedPick(journal, gaps); err != nil {
		return &CouldNotCheckError{Reason: fmt.Sprintf("journal record %d picks an option by its place: %v", i+1, err)}
	}
	return nil
}

func (s GapState) where() string {
	switch s {
	case GapMissing:
		return "not held"
	case GapMisordered:
		return "out of the step order"
	}
	return "withheld or deleted"
}

// UnverifiedPick finds the first intent of journal that names an option by
// its place while a record the view lacks stands between the latest options
// step before it that the view holds (none: the journal's start) and the
// intent. The list the pick names may then be a newer one the view lacks. It
// returns that intent's index and an error, or -1 and nil.
func UnverifiedPick(journal []Record, gaps []Gap) (int, error) {
	list := -1
	for i, r := range journal {
		if r.Block.RecordType == TypeAgentMove {
			if m, _ := bodyOf[dealprofile.AgentMoveBody](r.Body); m != nil && m.Move == "options" {
				list = i
			}
			continue
		}
		if r.Block.RecordType != TypeIntent {
			continue
		}
		if b := intentV0(r.Body); b == nil || b.AskedOption == 0 {
			continue
		}
		for _, g := range gaps {
			if g.State == GapMisordered {
				continue
			}
			if g.After > list && g.After <= i {
				return i, errors.New("a record of the deal's journal is missing, withheld or deleted after the options step it can read, so the list it names may be a newer one")
			}
		}
	}
	return -1, nil
}
