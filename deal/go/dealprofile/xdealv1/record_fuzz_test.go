// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"bytes"
	"encoding/json"
	"testing"
)

func FuzzXDealV1Decode(f *testing.F) {
	if valid, err := json.Marshal(record(blk(TypePropose), offerBody())); err == nil {
		f.Add(valid)
	}
	seeds := []string{
		`{"x-deal-v1":{"profile":"x-deal-v1","canonicalization":"jcs","record_type":"propose","at":"2026-11-01T10:00:00Z","counterparty_class":"person_agent"}}`,
		`{"x-deal-v1":{"profile":"x-deal-v1","canonicalization":"jcs","record_type":"propose","at":"2026-11-01T10:00:00Z","counterparty_class":"bad"}}`,
		`{"a":1,"a":2}`,
		"{\"x\":\"\\uD800\"}",
		"\xff\xfe",
		`{"X-Deal-V1":{}}`,
		`{} {}`,
		`null`,
	}
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		r1, err1 := Decode(raw)
		r2, err2 := Decode(raw)
		if (err1 == nil) != (err2 == nil) {
			t.Fatalf("nondeterministic Decode error: %v vs %v", err1, err2)
		}
		if err1 != nil {
			return
		}
		if r1.CounterpartyClass != "" && !ValidCounterpartyClass(r1.CounterpartyClass) {
			t.Fatalf("Decode accepted invalid counterparty_class %q", r1.CounterpartyClass)
		}
		b1, err := json.Marshal(r1)
		if err != nil {
			t.Fatalf("Marshal decoded Record failed: %v", err)
		}
		b2Det, err := json.Marshal(r2)
		if err != nil || !bytes.Equal(b1, b2Det) {
			t.Fatalf("nondeterministic Decode output: err=%v", err)
		}
		rt, err := Decode(b1)
		if err != nil {
			t.Fatalf("round-trip Decode failed: %v", err)
		}
		b2, err := json.Marshal(rt)
		if err != nil || !bytes.Equal(b1, b2) {
			t.Fatalf("round-trip mismatch: err=%v\n%s\nvs\n%s", err, b1, b2)
		}
	})
}
