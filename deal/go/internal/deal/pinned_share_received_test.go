// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

type pg3ShareReceivedCase struct {
	Name         string `json:"name"`
	Output       string `json:"output"`
	OutputSHA256 string `json:"output_sha256"`
	Changed      bool   `json:"changed"`
}

type pg3ShareReceivedSuite struct {
	Target string                 `json:"target"`
	Cases  []pg3ShareReceivedCase `json:"cases"`
}

func TestPinnedShareReceived(t *testing.T) {
	inputs := []struct {
		name string
		data string
	}{
		{
			name: "non_json_html_unchanged",
			data: `<!doctype html><html><body>"operator":"ard-tallbrook"</body></html>`,
		},
		{
			name: "empty_json_object_unchanged",
			data: `{}`,
		},
		{
			name: "received_operator_blanked_own_record_preserved",
			data: `{"records":[{"operator":"ard-tallbrook","capsule_id":"own-1"}],"extensions":{"x-deal-v1":{"book":{"received":{"records":{"rec-1":{"record":{"operator":"ard-tallbrook","capsule_id":"peer-1","action_type":"perform"}}}},"note":"ard-tallbrook"}}}}`,
		},
		{
			name: "received_other_multiple_books_blanked",
			data: `{"extensions":{"x-deal-v1":{"book":{"received":{"records":{"r1":{"record":{"operator":"shop-primary","seq":1}}}},"received_other":[{"records":{"r2":{"record":{"operator":"shop-fork-a","seq":1}}}},{"records":{"r3":{"record":{"operator":"shop-fork-b","seq":2}}}}]}}}}`,
		},
		{
			name: "wrapped_adjudicator_bundle_blanked",
			data: `{"request":{"derivation":"deal_adjudicator_copy/1"},"bundle":{"extensions":{"x-deal-v1":{"book":{"received":{"records":{"r1":{"record":{"operator":"ard-tallbrook","seq":1}}}}}}}}}`,
		},
		{
			name: "escaped_json_string_operator_blanked",
			data: `{"extensions":{"x-deal-v1":{"book":{"received":{"records":{"r1":{"record":{"operator":"shop \"A\"\nline2","seq":1}}}}}}}}`,
		},
		{
			name: "record_without_operator_unchanged",
			data: `{"extensions":{"x-deal-v1":{"book":{"received":{"records":{"r1":{"record":{"capsule_id":"peer-1","seq":1}}}}}}}}`,
		},
		{
			name: "pretty_printed_space_after_colon_not_blanked",
			data: `{"extensions":{"x-deal-v1":{"book":{"received":{"records":{"r1":{"record":{"operator": "ard-tallbrook", "seq": 1}}}}}}}}`,
		},
		{
			name: "identical_record_bytes_outside_received_also_blanked",
			data: `{"echo":{"operator":"ard-tallbrook","seq":1},"extensions":{"x-deal-v1":{"book":{"received":{"records":{"r1":{"record":{"operator":"ard-tallbrook","seq":1}}}}}}}}`,
		},
		{
			name: "nested_same_operator_value_inside_record_also_blanked",
			data: `{"extensions":{"x-deal-v1":{"book":{"received":{"records":{"r1":{"record":{"operator":"ard-tallbrook","nested":{"operator":"ard-tallbrook"}}}}}}}}}`,
		},
	}

	cases := make([]pg3ShareReceivedCase, 0, len(inputs))
	for _, tc := range inputs {
		got := withoutReceivedOperators([]byte(tc.data))
		cases = append(cases, pg3ShareReceivedCase{
			Name:         tc.name,
			Output:       string(got),
			OutputSHA256: cli.BytesDigest(got),
			Changed:      string(got) != tc.data,
		})
	}

	suite := pg3ShareReceivedSuite{
		Target: "deal/go/internal/deal/deal_share_received.go",
		Cases:  cases,
	}
	pg3Compare(t, "share_received.json", pg3Marshal(t, suite))
}
