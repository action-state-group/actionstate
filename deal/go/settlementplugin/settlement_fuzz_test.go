// SPDX-License-Identifier: Apache-2.0

package settlementplugin

import (
	"encoding/json"
	"reflect"
	"testing"
)

func FuzzDecodeLegCapsule(f *testing.F) {
	seeds := []string{
		`{}`,
		`{"capsule_id":"c1","amount":9007199254740993,"nested":[true,null,"s"]}`,
		`null`,
		`[]`,
		`"str"`,
		`{"a":`,
		`{"a":1} trailing`,
	}
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		m1, err1 := DecodeLegCapsule("leg.json", raw)
		m2, err2 := DecodeLegCapsule("leg.json", raw)
		if (err1 == nil) != (err2 == nil) {
			t.Fatalf("nondeterministic DecodeLegCapsule error: %v vs %v", err1, err2)
		}
		if err1 != nil {
			return
		}
		if m1 == nil || !reflect.DeepEqual(m1, m2) {
			t.Fatalf("invalid or nondeterministic map: %#v vs %#v", m1, m2)
		}
		b, err := json.Marshal(m1)
		if err != nil {
			t.Fatalf("Marshal decoded map failed: %v", err)
		}
		rt, err := DecodeLegCapsule("leg.json", b)
		if err != nil || !reflect.DeepEqual(m1, rt) {
			t.Fatalf("round-trip failed: err=%v %#v vs %#v", err, m1, rt)
		}
	})
}
