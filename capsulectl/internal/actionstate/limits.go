// SPDX-License-Identifier: Apache-2.0

package actionstate

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"reflect"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/action-state-group/capsule-evidence/go/artifact"
)

// limitsActivationKind is the record kind an earlier plugin sealed when a
// person set their own spending limit. This plugin has no limits verbs and does
// not read such a record, so it never states the starting limits as theirs.
const limitsActivationKind = "actionstate.limits_activation/v0"

const scanPage = 500

// holdsLimits says whether the profile's log holds a limits activation: a
// record whose payload is of that kind. A log whose records cannot be read is
// an error, never "none"; a capsule with no stored original cannot name a kind
// and is skipped.
func holdsLimits(ctx context.Context, p cli.Profile) (bool, error) {
	return scanRecords(ctx, p, func(rec artifact.Record) bool {
		doc := payloadOf(rec)
		return doc != nil && doc["spec_version"] == limitsActivationKind
	})
}

// recordHolds says whether the record capsuleID of the profile's log is a
// rules comparison whose payload is exactly cmpRaw with the record kind.
func recordHolds(ctx context.Context, p cli.Profile, capsuleID string, cmpRaw []byte) (bool, error) {
	want := decodeObject(cmpRaw)
	if want == nil {
		return false, nil
	}
	want["spec_version"] = recordKind
	return scanRecords(ctx, p, func(rec artifact.Record) bool {
		return rec.CapsuleID == capsuleID && reflect.DeepEqual(payloadOf(rec), want)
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
				continue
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

// payloadOf is the JSON object of the record's artifact named "payload", or nil.
func payloadOf(rec artifact.Record) map[string]any {
	for _, a := range rec.Artifacts {
		if a.Name == "payload" {
			return decodeObject(a.Content)
		}
	}
	return nil
}

func decodeObject(raw []byte) map[string]any {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var v map[string]any
	if d.Decode(&v) != nil {
		return nil
	}
	return v
}
