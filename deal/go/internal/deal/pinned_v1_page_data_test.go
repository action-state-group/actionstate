// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"math"
	"testing"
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
	Held             bool          `json:"held"`
	JCS              string        `json:"jcs,omitempty"`
	Digest           string        `json:"digest,omitempty"`
	ReturnedBytesJCS string        `json:"returned_bytes_jcs,omitempty"`
	Err              *pg6ReportErr `json:"err,omitempty"`
}

type pg6V1PageDataFixture struct {
	OptionJSON          map[string]pg6ReportJSONResult `json:"option_json"`
	V1CountersignedCopy map[string]pg6ReportJSONResult `json:"v1_countersigned_copy"`
	HeldOrdersOf        map[string]pg6ReportJSONResult `json:"held_orders_of"`
	WithoutHeldOrders   map[string]pg6WithoutHeldCase  `json:"without_held_orders"`
}

func TestPinnedV1PageData(t *testing.T) {
	pg6IsolateEnv(t)
	// 1. optionJSON.
	optOut := map[string]pg6ReportJSONResult{}
	s1, e1 := optionJSON([]string{"You chose A", "You chose B"})
	optOut["string_slice"] = pg6JSONRes(t, s1, e1)
	s2, e2 := optionJSON(v1PageCountersignerRow{Name: "Notary One", KeyIDs: []string{"k1"}, IndependentOf: []string{"buyer", "seller"}})
	optOut["countersigner_row_struct"] = pg6JSONRes(t, s2, e2)
	s3, e3 := optionJSON(nil)
	optOut["nil_value"] = pg6JSONRes(t, s3, e3)
	s4, e4 := optionJSON(math.NaN())
	optOut["err_nan"] = pg6JSONRes(t, s4, e4)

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

	heldOut := map[string]pg6ReportJSONResult{}
	for name, raw := range map[string]string{
		"absent_extension":  bundleNoHeld,
		"present_orders":    bundleWithHeld,
		"missing_field":     bundleExtNoField,
		"err_bad_outer":     `{bad`,
		"err_bad_inner_ext": bundleBadInner,
	} {
		v, err := heldOrdersOf([]byte(raw))
		heldOut[name] = pg6JSONRes(t, v, err)
	}

	withoutOut := map[string]pg6WithoutHeldCase{}
	for name, raw := range map[string]string{
		"absent_unchanged": bundleNoHeld,
		"present_removed":  bundleWithHeld,
		"err_bad_json":     `{bad`,
	} {
		got, had, err := withoutHeldOrders([]byte(raw))
		if err != nil {
			retJCS, _ := pg3JCS(t, got)
			withoutOut[name] = pg6WithoutHeldCase{Held: had, ReturnedBytesJCS: retJCS, Err: pg6ErrVal(err)}
			continue
		}
		jcs, dig := pg3RawJCS(t, got)
		withoutOut[name] = pg6WithoutHeldCase{Held: had, JCS: jcs, Digest: dig}
	}

	pg6Compare(t, "v1_page_data.json", pg3Marshal(t, pg6V1PageDataFixture{
		OptionJSON:          optOut,
		V1CountersignedCopy: csCopyOut,
		HeldOrdersOf:        heldOut,
		WithoutHeldOrders:   withoutOut,
	}))
}
