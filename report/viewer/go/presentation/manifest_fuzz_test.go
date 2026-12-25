// SPDX-License-Identifier: BSD-3-Clause
package presentation

import (
	"bytes"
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
		`{"spec_version":"aac.presentation-manifest/v0","id":"00000000000.00000000/v0","presentation_api":"aac.presentation-api/v0","runtime_min":"0.0.0","trust_class":"trusted-executable","requires":{"bundle_kind":"00000000000000000","profiles":[]},"audiences":["a"],"formats":["html"],"fallback":false,"priority":1,"executable":{}}`,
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
		if err != nil {
			t.Fatalf("round-trip ParseManifest failed: %v", err)
		}
		b2, err := json.Marshal(rt)
		if err != nil {
			t.Fatalf("Marshal round-trip Manifest failed: %v", err)
		}
		if !bytes.Equal(b, b2) {
			t.Fatalf("round-trip JSON diverged: %s vs %s", b, b2)
		}
	})
}
