// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"errors"
	"fmt"
	"regexp"
	"slices"

	"github.com/action-state-group/checkpointed-local-log/go/mmr"
)

// A report can be sound and hold a value of a versioned or enumerated field
// that this version does not know (actionstate#3787). That is not a failed
// check: the report is neither passed nor failed. A reader notes the value,
// runs every other check, and reports it only when nothing else failed, so a
// broken report stays broken.

// The fields a later version may give a new value.
const (
	fieldRowsState    = "rows_state"
	fieldWhy          = "not_counted.why"
	fieldBasis        = "conflict.basis"
	fieldIndependence = "ruling.independence"
	fieldFinality     = "ruling.finality"
	fieldAgainst      = "ruling.against"
	fieldLeaf         = "words.inclusion.leaf"
)

// knownValues are the values this version reads in each of them.
var knownValues = map[string][]string{
	fieldRowsState:    {RowsListed, RowsNotStarted, RowsWithheld},
	fieldWhy:          {NotCountedPrev, NotCountedAgreement, NotCountedAfter},
	fieldBasis:        {ConflictFirstReceived, ConflictNamed},
	fieldIndependence: {IndependenceSharedOperator},
	fieldFinality:     {FinalityFinal, FinalityProvisional},
	fieldAgainst:      {RoleBuyer, RoleSeller},
	fieldLeaf:         {string(mmr.LeafFormatCLL02), string(mmr.LeafFormatMMR01)},
}

// printable is what a value taken from a file may be to appear in a message.
var printable = regexp.MustCompile(`\A[A-Za-z0-9_.:/-]{1,64}\z`)

// UnknownValueError is the error of a report that holds a value this version
// does not know and fails no other check. Error and Unwrap are the refusal a
// reader gives that does not tell the two apart, which the shared vectors
// state; Note is what a person is told.
type UnknownValueError struct {
	Field, Value string
	Refusal      error
}

// Error implements error.
func (e *UnknownValueError) Error() string { return e.Refusal.Error() }

// Unwrap is the refusal.
func (e *UnknownValueError) Unwrap() error { return e.Refusal }

// Note is the sentence for a person. The value is the file's, so it is printed
// only when it is short and plain, and left out otherwise.
func (e *UnknownValueError) Note() string {
	named := e.Field
	if printable.MatchString(e.Value) {
		named += `: "` + e.Value + `"`
	}
	return fmt.Sprintf("this copy's report holds a value this version does not know (%s), so this version cannot check the report; it has neither passed nor failed. "+
		"It was probably made with a newer version: update capsulectl and its plugins, then verify again.", named)
}

// unknownValues collects the first unknown value a reading met.
type unknownValues struct{ first *UnknownValueError }

// unknown is whether value is one a later version may have added to field,
// which it then notes with refusal. An empty value is not: it is a malformed
// report.
func (u *unknownValues) unknown(field, value string, refusal error) bool {
	if value == "" || slices.Contains(knownValues[field], value) {
		return false
	}
	if u.first == nil {
		u.first = &UnknownValueError{Field: field, Value: value, Refusal: refusal}
	}
	return true
}

// passes is err, or nil when err only says a part of the file holds an unknown
// value, which it then keeps while the reading goes on.
func (u *unknownValues) passes(err error) error {
	var unknown *UnknownValueError
	if !errors.As(err, &unknown) {
		return err
	}
	if u.first == nil {
		u.first = unknown
	}
	return nil
}

// verdict is what a reading returns once it has run its checks: failed when
// one of them failed, else the unknown value it noted, else nil.
func (u *unknownValues) verdict(failed error) error {
	if failed != nil || u.first == nil {
		return failed
	}
	return u.first
}
