// SPDX-License-Identifier: Apache-2.0

package actionstate

import (
	"context"
	"encoding/hex"
	"encoding/json"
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
// record one of whose JSON string values is that kind. A log whose records
// cannot be read is an error, never "none".
func holdsLimits(ctx context.Context, p cli.Profile) (bool, error) {
	return scanRecords(ctx, p, func(rec artifact.Record) bool { return recordHasString(rec, limitsActivationKind) })
}

// recordNames says whether the record capsuleID of the profile's log carries
// the string s as a JSON value.
func recordNames(ctx context.Context, p cli.Profile, capsuleID, s string) (bool, error) {
	return scanRecords(ctx, p, func(rec artifact.Record) bool {
		return rec.CapsuleID == capsuleID && recordHasString(rec, s)
	})
}

func scanRecords(ctx context.Context, p cli.Profile, match func(artifact.Record) bool) (bool, error) {
	t, err := cli.OpenTarget(ctx, p, cli.UseRead)
	if err != nil {
		return false, err
	}
	defer t.Close()
	if t.Log == nil || t.Artifacts == nil {
		return false, errors.New("the profile's records cannot be read")
	}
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
			if match(rec) {
				return true, nil
			}
		}
		if len(entries) < scanPage {
			return false, nil
		}
	}
}

func recordHasString(rec artifact.Record, s string) bool {
	if jsonHasString(rec.Capsule, s) {
		return true
	}
	for _, a := range rec.Artifacts {
		if jsonHasString(a.Content, s) {
			return true
		}
	}
	return false
}

// jsonHasString says whether raw is JSON with a string value (not a key) equal to s.
func jsonHasString(raw []byte, s string) bool {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return false
	}
	var walk func(any) bool
	walk = func(v any) bool {
		switch x := v.(type) {
		case string:
			return x == s
		case map[string]any:
			for _, e := range x {
				if walk(e) {
					return true
				}
			}
		case []any:
			for _, e := range x {
				if walk(e) {
					return true
				}
			}
		}
		return false
	}
	return walk(v)
}
