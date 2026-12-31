// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"errors"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// errOwnCheckpoint stops a report whose book is past its last checkpoint and
// can get one on this computer: it is never shown.
var errOwnCheckpoint = errors.New("the deal's book needs a checkpoint first")

// overOwnCheckpoint runs a report and, where only a checkpoint is missing and
// the profile has nobody to send it to, makes it and runs the report again.
// Nothing leaves this computer, so nobody is asked (actionstate#4560). Where
// the checkpoint can't be made, the second run refuses as it always did.
func overOwnCheckpoint(c *cobra.Command, run func(c *cobra.Command, mayCheckpoint bool) error) error {
	readOnly, _ := c.Flags().GetBool("read-only")
	err := run(c, !readOnly)
	if !errors.Is(err, errOwnCheckpoint) {
		return err
	}
	_ = checkpointOwnBook(c)
	return run(c, false)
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

// checkpointOwnBook makes the checkpoint of the one deal's book the command
// names, and touches no other: no tick is cut and no email is read again.
func checkpointOwnBook(c *cobra.Command) (err error) {
	p, err := cli.Selected(c)
	if err != nil {
		return err
	}
	ctx := c.Context()
	dealID, _ := c.Flags().GetString("deal")
	s, err := openDealFor(ctx, p, dealID)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, s.close()) }()
	d, err := s.v1DealOf(ctx, dealID)
	if err != nil || d == nil || d.OwnLogID == "" {
		return err
	}
	book, err := s.shelf.Open(ctx, d.OwnLogID)
	if err != nil {
		return err
	}
	_, err = book.Checkpoint(ctx)
	return err
}
