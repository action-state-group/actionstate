// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

// Fixed-byte characterization tests for the non-HTML data helpers in
// deal_v1_page.go (`optionJSON`, `v1CountersignedCopy`, `heldOrdersOf`,
// `withoutHeldOrders`; actionstate#4054 Group 6, sub-group 5).
//
// Expected bytes under testdata/pinned/group6/v1_page_data.json come from
// `git archive deal/go/v0.51.0` via PINNED_GROUP6_OUT.
// `selfVerifyReport` is pinned in pinned_self_verify_main_test.go; HTML page
// emission (`v1ReportPage`/`v1ReportPageJudged`) is in a separate file.

type pg6WithoutHeldCase struct {
	Held     bool             `json:"held"`
	RawBytes pgSharedRawBytes `json:"raw_bytes"`
	JCS      string           `json:"jcs,omitempty"`
	Digest   string           `json:"digest,omitempty"`
	Err      *pg6ReportErr    `json:"err,omitempty"`
}

type pg6RawJSONCase struct {
	RawBytes pgSharedRawBytes `json:"raw_bytes"`
	JCS      string           `json:"jcs,omitempty"`
	Digest   string           `json:"digest,omitempty"`
	Err      *pg6ReportErr    `json:"err,omitempty"`
}

type pg6V1PageDataFixture struct {
	OptionJSON          map[string]pg6RawJSONCase      `json:"option_json"`
	V1CountersignedCopy map[string]pg6ReportJSONResult `json:"v1_countersigned_copy"`
	HeldOrdersOf        map[string]pg6RawJSONCase      `json:"held_orders_of"`
	WithoutHeldOrders   map[string]pg6WithoutHeldCase  `json:"without_held_orders"`
}

func TestPinnedV1PageData(t *testing.T) {
	pg6IsolateEnv(t)
	// 1. optionJSON (exact raw string bytes pinned, catching any added newline/whitespace).
	optOut := map[string]pg6RawJSONCase{}
	pinOpt := func(name string, v any) {
		s, err := optionJSON(v)
		if err != nil {
			optOut[name] = pg6RawJSONCase{RawBytes: pgSharedRawBytesOf([]byte(s)), Err: pg6ErrVal(err)}
			return
		}
		rb, jcs, dig := pgSharedRawJSON(t, []byte(s))
		optOut[name] = pg6RawJSONCase{RawBytes: rb, JCS: jcs, Digest: dig}
	}
	pinOpt("string_slice", []string{"You chose A", "You chose B"})
	pinOpt("countersigner_row_struct", v1PageCountersignerRow{Name: "Notary One", KeyIDs: []string{"k1"}, IndependentOf: []string{"buyer", "seller"}})
	pinOpt("nil_value", nil)
	pinOpt("err_nan", math.NaN())

	// 2. v1CountersignedCopy.
	copyBytes := json.RawMessage(`{"spec_version":"evidence-bundle/v2","root":"aaa"}`)
	csCopyOut := map[string]pg6ReportJSONResult{
		"nil_empty_rung": pg6JSONRes(t, v1CountersignedCopy(dealGradeCountersign{
			Rung: "", copy: copyBytes, copyDigest: "dig-1",
		}), nil),
		"nil_missing_copy": pg6JSONRes(t, v1CountersignedCopy(dealGradeCountersign{
			Rung: "independent", copy: nil, copyDigest: "dig-1",
		}), nil),
		"merged_deduped_split_and_filtered": pg6JSONRes(t, v1CountersignedCopy(dealGradeCountersign{
			Rung:       "independent",
			copy:       copyBytes,
			copyDigest: "dig-1",
			Entries: []dealStoredCountersignature{
				// Resolved, matching digest: Notary A key1 (buyer, seller)
				{State: "resolved", BundleDigest: "dig-1", Signer: "Notary A", KeyID: "key-1", independentOf: []string{"buyer", "seller"}},
				// Same Signer + same independentOf + new key -> merged into row 0
				{State: "resolved", BundleDigest: "dig-1", Signer: "Notary A", KeyID: "key-2", independentOf: []string{"buyer", "seller"}},
				// Duplicate key-1 for same row -> deduplicated
				{State: "resolved", BundleDigest: "dig-1", Signer: "Notary A", KeyID: "key-1", independentOf: []string{"buyer", "seller"}},
				// Same Signer + DIFFERENT independentOf -> separate row 1
				{State: "resolved", BundleDigest: "dig-1", Signer: "Notary A", KeyID: "key-3", independentOf: []string{"buyer"}},
				// Different Signer with empty independentOf -> separate row 2
				{State: "resolved", BundleDigest: "dig-1", Signer: "Notary B", KeyID: "key-4"},
				// Non-resolved states -> skipped
				{State: "unresolved_signer", BundleDigest: "dig-1", Signer: "Notary C", KeyID: "key-5"},
				{State: "not_independent", BundleDigest: "dig-1", Signer: "Notary D", KeyID: "key-6"},
				{State: "invalid", BundleDigest: "dig-1", Signer: "Notary E", KeyID: "key-7"},
				// Wrong bundle digest -> skipped
				{State: "resolved", BundleDigest: "dig-other", Signer: "Notary F", KeyID: "key-8", independentOf: []string{"buyer", "seller"}},
			},
		}), nil),
	}

	// 3. heldOrdersOf & withoutHeldOrders.
	bundleNoHeld := `{"spec_version":"evidence-bundle/v2","seq":9007199254740991,"extensions":{"x-deal-v1":{"deal_id":"d1"}}}`
	bundleWithHeld := `{"spec_version":"evidence-bundle/v2","seq":9007199254740991,"extensions":{"x-deal-v1":{"deal_id":"d1"},"` + v1HeldOrdersExtension + `":{"held_orders":[{"reason":"price over cap","amount_minor":6400}]}}}`
	bundleExtNoField := `{"spec_version":"evidence-bundle/v2","extensions":{"` + v1HeldOrdersExtension + `":{"other":"x"}}}`
	bundleBadInner := `{"spec_version":"evidence-bundle/v2","extensions":{"` + v1HeldOrdersExtension + `":"not-an-object"}}`

	heldOut := map[string]pg6RawJSONCase{}
	for name, raw := range map[string]string{
		"absent_extension":  bundleNoHeld,
		"present_orders":    bundleWithHeld,
		"missing_field":     bundleExtNoField,
		"err_bad_outer":     `{bad`,
		"err_bad_inner_ext": bundleBadInner,
	} {
		v, err := heldOrdersOf([]byte(raw))
		if err != nil || v == nil {
			var rb pgSharedRawBytes
			if rawMsg, ok := v.(json.RawMessage); ok {
				rb = pgSharedRawBytesOf(rawMsg)
			} else if v == nil {
				rb = pgSharedRawBytesOf(nil)
			} else {
				encoded, mErr := json.Marshal(v)
				require.NoError(t, mErr)
				rb = pgSharedRawBytesOf(encoded)
			}
			heldOut[name] = pg6RawJSONCase{RawBytes: rb, Err: pg6ErrVal(err)}
			continue
		}
		rawMsg, ok := v.(json.RawMessage)
		require.True(t, ok, "%s: heldOrdersOf must return json.RawMessage", name)
		rb, jcs, dig := pgSharedRawJSON(t, rawMsg)
		heldOut[name] = pg6RawJSONCase{RawBytes: rb, JCS: jcs, Digest: dig}
	}

	withoutOut := map[string]pg6WithoutHeldCase{}
	for name, raw := range map[string]string{
		"absent_unchanged": bundleNoHeld,
		"present_removed":  bundleWithHeld,
		"err_bad_json":     `{bad`,
	} {
		got, had, err := withoutHeldOrders([]byte(raw))
		if err != nil {
			withoutOut[name] = pg6WithoutHeldCase{Held: had, RawBytes: pgSharedRawBytesOf(got), Err: pg6ErrVal(err)}
			continue
		}
		rb, jcs, dig := pgSharedRawJSON(t, got)
		withoutOut[name] = pg6WithoutHeldCase{Held: had, RawBytes: rb, JCS: jcs, Digest: dig}
	}

	pg6Compare(t, "v1_page_data.json", pg3Marshal(t, pg6V1PageDataFixture{
		OptionJSON:          optOut,
		V1CountersignedCopy: csCopyOut,
		HeldOrdersOf:        heldOut,
		WithoutHeldOrders:   withoutOut,
	}))
}
