// SPDX-License-Identifier: Apache-2.0

// What is said where a record lost with no trace stops a new deal
// (actionstate#4319). The reader still refuses; only the words are these.

package deal

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// lostRecordRefusal is the reader's refusal in other words: cause still
// decides the exit code and what errors.Is finds.
type lostRecordRefusal struct {
	text  string
	cause error
}

func (e *lostRecordRefusal) Error() string { return e.text }
func (e *lostRecordRefusal) Unwrap() error { return e.cause }

// lostRecordError prints as the sentence alone.
func lostRecordError(record string, cause error) error {
	return cli.Summary(&lostRecordRefusal{cause: cause, text: fmt.Sprintf("Your agent can't receive or agree to a new deal: the contents of an earlier record are missing on this computer (%s). "+
		"There may be others. There is no repair for this yet. Don't replace your records with an older copy: it could hide a payment.", record)})
}

// newDealError is err, in those words where a lost record is why.
func (s *dealSession) newDealError(ctx context.Context, err error) error {
	if !errors.Is(err, evidencebook.ErrCorrupt) {
		return err
	}
	return s.sayLostRecord(ctx, err)
}

// sayLostRecord is err in those words where the journal has a record whose
// contents are lost, and err where it has none or cannot be read.
func (s *dealSession) sayLostRecord(ctx context.Context, err error) error {
	if id := s.lostRecordID(ctx); id != "" {
		return lostRecordError(id, err)
	}
	return err
}

// lostRecordOr is the lost-record words where a lost record is why an input
// was refused, and err, the input's own refusal, where none is.
func (s *dealSession) lostRecordOr(ctx context.Context, err error) error {
	if id := s.lostRecordID(ctx); id != "" {
		return lostRecordError(id, cli.ErrInput)
	}
	return err
}

// lostRecordID is the first record the journal names whose contents are lost,
// or "" where there is none or the journal cannot be read.
func (s *dealSession) lostRecordID(ctx context.Context) string {
	journal, err := s.sealedJournal(ctx)
	if err != nil {
		return ""
	}
	for _, digest := range slices.Sorted(maps.Keys(journal)) {
		if r := journal[digest]; r.err != nil && !r.changed {
			return r.id
		}
	}
	return ""
}
