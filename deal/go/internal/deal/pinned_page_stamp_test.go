// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"testing"
	"time"
)

// Fixed-byte characterization tests for deal_v1_page_stamp.go
// (actionstate#4054 Group 6, sub-group 5).
//
// Expected bytes under testdata/pinned/group6/page_stamp.json come from
// `git archive deal/go/v0.51.0` via PINNED_GROUP6_OUT.

type pg6PageStampFixture struct {
	StampOwnChecks map[string]pg6RawJSONCase `json:"stamp_own_checks"`
}

func TestPinnedV1PageStamp(t *testing.T) {
	pg6IsolateEnv(t)
	est := time.FixedZone("EST", -5*3600)
	ranAtNonUTC := time.Date(2026, 2, 10, 7, 15, 30, 987654321, est) // 12:15:30Z
	ranAtUTC := time.Date(2026, 2, 10, 12, 0, 0, 0, time.UTC)

	out := map[string]pg6RawJSONCase{}
	run := func(name, report string, at time.Time) {
		got, err := stampOwnChecks([]byte(report), at)
		if err != nil {
			out[name] = pg6RawJSONCase{RawBytes: pgSharedRawBytesOf(got), Err: pg6ErrVal(err)}
			return
		}
		rb, jcs, dig := pgSharedRawJSON(t, got)
		out[name] = pg6RawJSONCase{RawBytes: rb, JCS: jcs, Digest: dig}
	}

	// All five stamped checks pass + witnesses stays unstamped + non-UTC timestamp converted to UTC seconds.
	run("all_five_pass_witnesses_unstamped_non_utc", `{
		"spec_version":"capsule-cli-result/v1",
		"verdict":"VALID",
		"producer_signatures":{"status":"pass","count":2},
		"interval_coverage":{"status":"pass"},
		"graph_closure":{"status":"pass"},
		"per_record_membership":{"status":"pass"},
		"checkpoint":{"status":"pass"},
		"witnesses":{"status":"pass","verified":1}
	}`, ranAtNonUTC)

	// Mixed statuses: pass and fail get stamped; withheld, not_shown, missing stay unstamped.
	run("mixed_pass_fail_withheld_not_shown_missing", `{
		"spec_version":"capsule-cli-result/v1",
		"verdict":"INVALID",
		"producer_signatures":{"status":"pass","detail":"ok"},
		"interval_coverage":{"status":"fail","detail":"gap"},
		"graph_closure":{"status":"withheld"},
		"per_record_membership":{"status":"not_shown"},
		"witnesses":{"status":"fail"}
	}`, ranAtUTC)

	// Malformed check shapes inside stampedChecks are skipped safely.
	run("malformed_check_values_skipped", `{
		"producer_signatures":"pass",
		"interval_coverage":{},
		"graph_closure":{"status":123},
		"per_record_membership":null,
		"checkpoint":{"status":"pass"}
	}`, ranAtUTC)

	// Invalid top-level JSON returns an error.
	run("err_invalid_json", `{not-json`, ranAtUTC)

	pg6Compare(t, "page_stamp.json", pg3Marshal(t, pg6PageStampFixture{StampOwnChecks: out}))
}
