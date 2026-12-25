// SPDX-License-Identifier: Apache-2.0

package dealprofile

import (
	"bytes"
	"encoding/json"
	"testing"
)

func FuzzDealProfileDecode(f *testing.F) {
	seeds := []string{
		`{"x-deal-v0":{"profile":"x-deal-v0","canonicalization":"jcs","deal_id":"deal-0123456789abcdef","record_type":"close","seq":1,"at":"2026-11-01T10:00:00Z"},"body":{"outcome":"held","unchecked_actions":0}}`,
		`{"x-deal-v0":{"record_type":"unknown"}}`,
		`{"Body":{}}`,
		"{\"x\":\"\\uD800\"}",
		"\xff\xfe",
		`{} {}`,
		`null`,
	}
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		var r1, r2 Record
		err1 := Decode(raw, &r1)
		err2 := Decode(raw, &r2)
		if (err1 == nil) != (err2 == nil) {
			t.Fatalf("nondeterministic Decode error: %v vs %v", err1, err2)
		}
		if err1 != nil {
			return
		}
		b1, err := json.Marshal(r1)
		if err != nil {
			t.Fatalf("Marshal decoded Record failed: %v", err)
		}
		var rt Record
		if err := Decode(b1, &rt); err != nil {
			t.Fatalf("round-trip Decode failed: %v", err)
		}
		b2, err := json.Marshal(rt)
		if err != nil || !bytes.Equal(b1, b2) {
			t.Fatalf("round-trip mismatch: err=%v\n%s\nvs\n%s", err, b1, b2)
		}
	})
}
