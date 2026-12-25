// SPDX-License-Identifier: Apache-2.0

package rowstatus

import (
	"reflect"
	"testing"
)

func FuzzRowStatusParseInput(f *testing.F) {
	seeds := []string{
		`{"at":"2026-11-02T00:00:00Z","parties":["buyer","seller"],"row":{"id":"r1","owed_by":"buyer","due":{"at":"2026-11-01T00:00:00Z"},"window_end":{"at":"2026-11-03T00:00:00Z"}}}`,
		`{"at":"2026-11-02T00:00:00Z","at":"2026-11-02T00:00:00Z"}`,
		`{"At":"2026-11-02T00:00:00Z"}`,
		"{\"at\":\"\\uD800\"}",
		"\xff\xfe",
		`{"unknown":1}`,
		`{} {}`,
		`null`,
	}
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	knownStatuses := map[string]bool{
		NotReached:     true,
		NotDue:         true,
		NoStatement:    true,
		Waiting:        true,
		Uncontested:    true,
		AgreedSoFar:    true,
		Agreed:         true,
		InDisagreement: true,
		InDispute:      true,
		Ruled:          true,
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		in1, err1 := ParseInput(raw)
		in2, err2 := ParseInput(raw)
		if (err1 == nil) != (err2 == nil) {
			t.Fatalf("nondeterministic ParseInput error: %v vs %v", err1, err2)
		}
		if err1 != nil {
			return
		}
		if !reflect.DeepEqual(in1, in2) {
			t.Fatalf("nondeterministic ParseInput output")
		}
		res1, cerr1 := Compute(in1)
		res2, cerr2 := Compute(in2)
		if (cerr1 == nil) != (cerr2 == nil) || !reflect.DeepEqual(res1, res2) {
			t.Fatalf("nondeterministic Compute: (%+v,%v) vs (%+v,%v)", res1, cerr1, res2, cerr2)
		}
		_, lerr := ComputeLate(in1)
		if (cerr1 == nil) != (lerr == nil) {
			t.Fatalf("Compute vs ComputeLate error-nilness mismatch: %v vs %v", cerr1, lerr)
		}
		if cerr1 == nil && !knownStatuses[res1.Status] {
			t.Fatalf("unknown row status %q", res1.Status)
		}
	})
}
