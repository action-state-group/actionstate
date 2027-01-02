// SPDX-License-Identifier: Apache-2.0

// Package unmatched holds what the deal packages tell each other of a stored
// record that is no longer as it was received or sealed. A host outside this
// module sees only xdealv1.ErrReceivedChanged.
package unmatched

import (
	"errors"
	"strings"

	"github.com/action-state-group/capsule-evidence/go/artifact"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// ErrReceivedChanged is xdealv1.ErrReceivedChanged.
var ErrReceivedChanged = errors.New("xdealv1: a received record is not held as it was received")

// Record is a received record of a deal that isn't held as it was received, or
// isn't held at all.
type Record struct {
	// ID is the record id it is held under. For an agreed offer, a ruling or a
	// challenge decision that isn't held it is the record digest, all that the
	// holder's own book names of it; "" where only its place is known.
	ID string
	// From is its signer's key id: as its content says while that verifies, else
	// as it is held, or as the holder's book implies.
	From    string
	NotHeld bool
}

// Error is a deal whose received records are not all as they were received:
// nothing is concluded of it. It is an ErrReceivedChanged.
type Error struct{ Records []Record }

func (e *Error) Error() string {
	var ids []string
	for _, r := range e.Records {
		ids = append(ids, r.ID)
	}
	return ErrReceivedChanged.Error() + ": " + strings.Join(ids, ", ")
}

// Is makes every Error an ErrReceivedChanged.
func (e *Error) Is(target error) bool { return target == ErrReceivedChanged }

// OwnError is a sealed record of the holder's own, of this deal, that can't be
// read as it was sealed, for the reason Err.
type OwnError struct {
	ID  string
	Err error
}

func (e *OwnError) Error() string { return "xdealv1: own record " + e.ID + ": " + e.Err.Error() }

func (e *OwnError) Unwrap() error { return e.Err }

// Own is err, as the OwnError of record id where it says that what is stored is
// not what was sealed, and not where the read itself failed.
func Own(id string, err error) error {
	if errors.Is(err, evidencebook.ErrCorrupt) || errors.Is(err, artifact.ErrCorrupt) || errors.Is(err, artifact.ErrDigestMismatch) {
		return &OwnError{ID: id, Err: err}
	}
	return err
}
