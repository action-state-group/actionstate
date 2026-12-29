package xdealv1_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
)

// objects are v and every object inside it.
func objects(v any) []map[string]any {
	var out []map[string]any
	switch x := v.(type) {
	case map[string]any:
		out = append(out, x)
		for _, c := range x {
			out = append(out, objects(c)...)
		}
	case []any:
		for _, c := range x {
			out = append(out, objects(c)...)
		}
	}
	return out
}

// Every record of the fixtures and vectors, with one unknown member added to
// its body, is said to hold that member and nothing else wrong: oneOf branches
// and the typed v0 bodies included.
func TestAnUnknownBodyMemberIsNamedInEveryRecordType(t *testing.T) {
	var records []map[string]any
	for _, dir := range []string{"../x-deal-v1", "../../testdata"} {
		require.NoError(t, filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || filepath.Ext(path) != ".json" {
				return err
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			var doc any
			if json.Unmarshal(raw, &doc) == nil {
				for _, o := range objects(doc) {
					if o["x-deal-v1"] != nil && o["body"] != nil && xdealv1.Check(o) == nil {
						records = append(records, o)
					}
				}
			}
			return nil
		}))
	}
	seen := map[string]bool{}
	for _, r := range records {
		kind := r["x-deal-v1"].(map[string]any)["record_type"].(string)
		body := r["body"].(map[string]any)
		body["zz_newer"] = "1"
		err := xdealv1.Check(r)
		delete(body, "zz_newer")
		var se *xdealv1.StageError
		require.True(t, errors.As(err, &se), "%s: %v", kind, err)
		assert.Equal(t, []string{"zz_newer"}, se.Unknown, "%s: %v", kind, err)
		seen[kind] = true
	}
	t.Log(len(records), seen)
	assert.GreaterOrEqual(t, len(seen), 6, "%v", seen)
}

// A refused name is taken out only where it was refused, so the same name as a
// bad value elsewhere stays a fault; and a typed v0 body names many members.
func TestAnUnknownMemberHidesNoOtherFault(t *testing.T) {
	var offer, approval map[string]any
	require.NoError(t, filepath.WalkDir("../x-deal-v1", func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".json" {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var doc any
		if json.Unmarshal(raw, &doc) == nil {
			for _, o := range objects(doc) {
				block, ok := o["x-deal-v1"].(map[string]any)
				if !ok || o["body"] == nil || xdealv1.Check(o) != nil {
					continue
				}
				body := o["body"].(map[string]any)
				if block["record_type"] == "propose" && body["terms"] != nil {
					offer = o
				}
				if block["record_type"] == "approval" {
					approval = o
				}
			}
		}
		return nil
	}))
	require.NotNil(t, offer)
	require.NotNil(t, approval)

	terms := offer["body"].(map[string]any)["terms"].(map[string]any)
	terms["zz_newer"], terms["conditions"] = 1, map[string]any{"zz_newer": 42}
	var se *xdealv1.StageError
	require.True(t, errors.As(xdealv1.Check(offer), &se))
	assert.Empty(t, se.Unknown)

	body := approval["body"].(map[string]any)
	var want []string
	for i := range 64 {
		name := fmt.Sprintf("zz_%02d", i)
		body[name], want = "1", append(want, name)
	}
	require.True(t, errors.As(xdealv1.Check(approval), &se))
	assert.Equal(t, want, se.Unknown)

	for _, name := range want {
		delete(body, name)
	}
	body["zz_newer"], body["shown_options"] = 1, map[string]any{"hold": "Hold", "zz_newer": ""}
	require.True(t, errors.As(xdealv1.Check(approval), &se))
	assert.Empty(t, se.Unknown)

	// A name that reads as the decoder's words takes nothing else with it.
	delete(body, "zz_newer")
	delete(body, "shown_options")
	body["shown_options"] = map[string]any{"hold": "Hold", "zz_bad": ""}
	approval[`unknown field "zz_bad"`] = 1
	require.True(t, errors.As(xdealv1.Check(approval), &se))
	assert.Empty(t, se.Unknown)
}
