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

// overOwnCheckpoint runs a report and, where only a checkpoint is missing and
// the profile has nobody to send it to, makes it and runs the report again.
// Nothing leaves this computer, so nobody is asked (actionstate#4560). Where
// the checkpoint can't be made, the second run refuses as it always did.
func overOwnCheckpoint(c *cobra.Command, run func(c *cobra.Command, mayCheckpoint bool) error) error {
	readOnly, _ := c.Flags().GetBool("read-only")
	err := run(c, !readOnly)
	var need *ownCheckpoint
	if !errors.As(err, &need) {
		return err
	}
	_ = need.make(c)
	return run(c, false)
}

// ownCheckpointFor is what the book logID needs, nil where its checkpoint could
// be sent to someone.
func (s *dealSession) ownCheckpointFor(logID string) *ownCheckpoint {
	if !s.sendsToNoOne() {
		return nil
	}
	need := &ownCheckpoint{store: s.p, operator: s.operatorName, logID: logID}
	if s.contract != nil {
		need.store.RulesChecker = s.contract.pin // as written, for the session that opens it
	}
	return need
}

// sendsToNoOne is whether neither the profile nor the seller's store that holds
// the deal has a witness, and no host is joined. A running schedule doesn't
// count: it can stop at any time.
func (s *dealSession) sendsToNoOne() bool {
	service, err := cli.ServiceID(s.p)
	if err != nil || service != "" || s.home != nil && !s.home.sendsToNoOne() {
		return false
	}
	host, err := joinedHost(s.p)
	return err == nil && host == ""
}

// make makes the checkpoint under the store's writer lock. It opens that store
// alone, so no other seller's is touched, cuts no tick and reads no email
// again. The profile is read once more under the lock: a witness or a host it
// got since the report was refused stops it. A book that has its checkpoint by
// now gets no second one (Book.Checkpoint).
func (need *ownCheckpoint) make(c *cobra.Command) (err error) {
	ctx := c.Context()
	s, err := openDealSessionAs(ctx, need.store, need.operator)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, s.close()) }()
	now, err := cli.Selected(c)
	if err != nil || !(&dealSession{p: now}).sendsToNoOne() {
		return err
	}
	book, err := s.shelf.Open(ctx, need.logID)
	if err != nil {
		return err
	}
	_, err = book.Checkpoint(ctx)
	return err
}
