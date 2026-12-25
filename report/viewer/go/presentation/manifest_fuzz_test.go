// SPDX-License-Identifier: BSD-3-Clause
package presentation

import (
	"encoding/json"
	"reflect"
	"testing"
)

func FuzzParseManifest(f *testing.F) {
	f.Add(manifestJSON("1", ""))
	f.Add(manifestJSON("1.0", ""))
	f.Add(manifestJSON("1", `,"zeta":1,"10":1,"2":1`))
	seeds := []string{
		`[]`,
		`{}`,
		`{"priority":9007199254740993}`,
		`{"id":1}`,
		`{} {}`,
		`null`,
	}
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		m1, err1 := ParseManifest(raw)
		m2, err2 := ParseManifest(raw)
		if (err1 == nil) != (err2 == nil) {
			t.Fatalf("nondeterministic ParseManifest error: %v vs %v", err1, err2)
		}
		if err1 != nil {
			return
		}
		if !reflect.DeepEqual(m1, m2) {
			t.Fatalf("nondeterministic Manifest: %#v vs %#v", m1, m2)
		}
		if probs := m1.Problems(); len(probs) != 0 {
			t.Fatalf("accepted Manifest with problems: %v", probs)
		}
		b, err := json.Marshal(m1)
		if err != nil {
			t.Fatalf("Marshal Manifest failed: %v", err)
		}
		rt, err := ParseManifest(b)
		if err != nil || !reflect.DeepEqual(m1, rt) {
			t.Fatalf("round-trip failed: err=%v %#v vs %#v", err, m1, rt)
		}
	})
}
