package admission

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func FuzzAdmissionLoad(f *testing.F) {
	if src, err := os.ReadFile(filepath.Join(vectorDir, "packs", "ladder.json")); err == nil {
		f.Add(src)
		f.Add(append([]byte(" "), src...))
	}
	seeds := []string{
		`{"accept":{"USD":{"band":"USD","scale":2}},"budget":{"deadline_s":60,"max_asks":0},"format":"admission-pack/v0","missing":"LIMIT","outcomes":["GO","LIMIT","NO"],"pack_id":"acme/test/0.1.0","pack_version":"0.1.0","rows":[{"check":"platform.owner_signed","from":"t0","id":"owner","on_fail":"NO","params":{},"source":"platform","statement":"s"}],"tiers":[{"id":"t0","max_decade":{"USD":2}}],"trust_roots":{"controllers":[],"judges":[],"witnesses":[]}}`,
		`{"Format":"admission-pack/v0"}`,
		`{"format":"admission-pack/v0","missing":"GO"}`,
		`{"a":1,"a":2}`,
		`null`,
		`[]`,
		`{bad`,
	}
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		p1, err1 := Load(raw)
		p2, err2 := Load(raw)
		if (err1 == nil) != (err2 == nil) {
			t.Fatalf("nondeterministic Load error: %v vs %v", err1, err2)
		}
		if err1 != nil {
			return
		}
		if p1.ID != p2.ID || p1.Version != p2.Version || p1.Digest != p2.Digest || len(p1.Rows) != len(p2.Rows) {
			t.Fatalf("nondeterministic Pack: %+v vs %+v", p1, p2)
		}
		if p1.Missing == GO {
			t.Fatalf("Load accepted missing=GO")
		}
		if len(p1.Digest) != 64 || len(p1.Tiers) == 0 || len(p1.Rows) == 0 {
			t.Fatalf("invalid loaded Pack invariants: digest=%q tiers=%d rows=%d", p1.Digest, len(p1.Tiers), len(p1.Rows))
		}
		if _, err := LoadPinned(raw, p1.ID, p1.Digest); err != nil {
			t.Fatalf("LoadPinned failed on own ID/Digest: %v", err)
		}
	})
}

func FuzzDecodeInputs(f *testing.F) {
	seeds := []string{
		`{}`,
		`{"now":"2026-01-01T00:00:00Z","amount":"100","currency":"USD","card":{"state":"ok","served":{"length_s":60,"floor":0,"periods":[{"from":"2026-01-01T00:00:00Z","to":"2026-01-01T00:01:00Z","total":1}]}}}`,
		`{"own":{"verdicts":[{"at":"2026-01-01T00:00:00Z","adverse":false,"final":null}]}}`,
		`{"now":"not-a-time"}`,
		`{"unknown":1}`,
		`{} {}`,
		`[]`,
		`null`,
	}
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		in1, err1 := DecodeInputs(raw)
		in2, err2 := DecodeInputs(raw)
		if (err1 == nil) != (err2 == nil) {
			t.Fatalf("nondeterministic DecodeInputs error: %v vs %v", err1, err2)
		}
		if err1 != nil {
			return
		}
		if !reflect.DeepEqual(in1, in2) {
			t.Fatalf("nondeterministic Inputs: %#v vs %#v", in1, in2)
		}
	})
}
