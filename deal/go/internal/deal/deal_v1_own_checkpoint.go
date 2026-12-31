// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"errors"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// ownCheckpoint stops a report whose book is past its last checkpoint and can
// get one on this computer. It names the one store and book that need it and
// is never shown.
type ownCheckpoint struct {
	store    cli.Profile
	operator string
	logID    string
}

func (*ownCheckpoint) Error() string { return "the deal's book needs a checkpoint first" }

// checkpointing is what a report may do, or has done, about a missing
// checkpoint.
type checkpointing int

const (
	noCheckpoint   checkpointing = iota // none is made: the report refuses
	mayCheckpoint                       // the report stops with an ownCheckpoint
	checkpointMade                      // this command has made it
)

// overOwnCheckpoint runs a report and, where only a checkpoint is missing,
// makes it and runs the report again. The checkpoint is made on this computer
// and sent to no one, whatever the profile has set up, so nobody is asked and
// a running schedule keeps its sends (actionstate#4585, #2033). Where it can't
// be made, the second run refuses as it always did.
func overOwnCheckpoint(c *cobra.Command, run func(c *cobra.Command, cp checkpointing) error) error {
	if readOnly, _ := c.Flags().GetBool("read-only"); readOnly {
		return run(c, noCheckpoint)
	}
	err := run(c, mayCheckpoint)
	var need *ownCheckpoint
	if !errors.As(err, &need) {
		return err
	}
	if made, err := need.make(c); err == nil && made {
		return run(c, checkpointMade)
	}
	return run(c, noCheckpoint)
}

// ownCheckpointFor is what the book logID needs.
func (s *dealSession) ownCheckpointFor(logID string) *ownCheckpoint {
	need := &ownCheckpoint{store: s.p, operator: s.operatorName, logID: logID}
	if s.contract != nil {
		need.store.RulesChecker = s.contract.pin // as written, for the session that opens it
	}
	return need
}

// make makes the checkpoint under the store's writer lock and says whether it
// did: a tick may have made it since the report was refused, and a book that
// has its checkpoint gets no second one (Book.Checkpoint). It opens that store
// alone, so no other seller's is touched, cuts no tick and reads no email
// again.
func (need *ownCheckpoint) make(c *cobra.Command) (made bool, err error) {
	ctx := c.Context()
	s, err := openDealSessionAs(ctx, need.store, need.operator)
	if err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, s.close()) }()
	book, err := s.shelf.Open(ctx, need.logID)
	if err != nil {
		return false, err
	}
	before, err := book.Checkpoints(ctx)
	if err != nil {
		return false, err
	}
	if _, err = book.Checkpoint(ctx); err != nil {
		return false, err
	}
	after, err := book.Checkpoints(ctx)
	return len(after) > len(before), err
}
