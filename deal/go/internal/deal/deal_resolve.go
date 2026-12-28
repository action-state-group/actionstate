// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"errors"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// A command that names a deal works in the store that holds it (actionstate#3567).
// It opens that store here, never with openDealSession or openDealStoreRead:
// on a profile with a store per seller those open the profile's own store
// only. Closing the session returned closes the profile's with it.

// openDealFor is openDealSession for the store that holds dealID.
func openDealFor(ctx context.Context, p cli.Profile, dealID string) (*dealSession, error) {
	return resolveDeal(ctx, p, dealID, openDealSession)
}

// openDealReadFor is openDealStoreRead for the store that holds dealID.
func openDealReadFor(ctx context.Context, p cli.Profile, dealID string) (*dealSession, error) {
	return resolveDeal(ctx, p, dealID, openDealStoreRead)
}

func resolveDeal(ctx context.Context, p cli.Profile, dealID string, open func(context.Context, cli.Profile) (*dealSession, error)) (*dealSession, error) {
	root, err := open(ctx, p)
	if err != nil || dealID == "" {
		return root, err
	}
	on, err := root.sellersOn()
	if err == nil && !on {
		return root, nil
	}
	var st *dealSession
	if err == nil {
		st, err = root.storeOfDeal(ctx, dealID)
	}
	if err != nil {
		return nil, errors.Join(err, root.close())
	}
	if st != root {
		st.closesHome = true
	}
	return st, nil
}
