// SPDX-License-Identifier: Apache-2.0

package actionstate

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"

	"github.com/action-state-group/capsule-cli/cli"
	"github.com/action-state-group/capsule-emit/go/artifact"
)

// limitsActivationKind is the record kind an earlier plugin sealed when a
// person set their own spending limit. This plugin has no limits verbs and does
// not read such a record, so it never states the starting limits as theirs.
const limitsActivationKind = "actionstate.limits_activation/v0"

const scanPage = 500

// holdsLimits says whether the profile's log holds a limits activation: a
// record whose retained original names that kind.
func holdsLimits(ctx context.Context, p cli.Profile) (bool, error) {
	t, err := cli.OpenTarget(ctx, p, cli.UseRead)
	if err != nil {
		return false, err
	}
	defer t.Close()
	if t.Log == nil || t.Artifacts == nil {
		return false, nil
	}
	needle := []byte(limitsActivationKind)
	var after uint64
	for {
		entries, err := t.Log.ScanEntries(ctx, after, scanPage)
		if err != nil {
			return false, err
		}
		for _, e := range entries {
			after = e.Seq
			rec, err := t.Artifacts.Get(ctx, hex.EncodeToString(e.Value))
			if errors.Is(err, artifact.ErrNotFound) {
				continue // a capsule with no stored original cannot name the kind
			}
			if err != nil {
				return false, err
			}
			if bytes.Contains(rec.Capsule, needle) {
				return true, nil
			}
			for _, a := range rec.Artifacts {
				if bytes.Contains(a.Content, needle) {
					return true, nil
				}
			}
		}
		if len(entries) < scanPage {
			return false, nil
		}
	}
}
