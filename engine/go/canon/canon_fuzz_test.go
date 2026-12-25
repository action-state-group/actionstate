package canon_test

import (
	"testing"

	"github.com/action-state-group/actionstate/engine/go/canon"
	"gopkg.in/yaml.v3"
)

func FuzzFromJSON(f *testing.F) {
	seeds := []string{
		`{}`,
		`[]`,
		`{"b":1,"a":[true,false,null,"x"]}`,
		`{"k":9007199254740992}`,
		`{"a":1,"a":2}`,
		`{"f":1.5}`,
		`{} {}`,
		`{bad`,
		``,
	}
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		v1, err1 := canon.FromJSON(raw)
		v2, err2 := canon.FromJSON(raw)
		if (err1 == nil) != (err2 == nil) {
			t.Fatalf("nondeterministic error: %v vs %v", err1, err2)
		}
		if err1 != nil {
			return
		}
		s1, jerr1 := canon.JCS(v1)
		s2, jerr2 := canon.JCS(v2)
		if (jerr1 == nil) != (jerr2 == nil) || s1 != s2 {
			t.Fatalf("nondeterministic JCS: (%q,%v) vs (%q,%v)", s1, jerr1, s2, jerr2)
		}
		if jerr1 != nil {
			return
		}
		d1, derr1 := canon.Digest(v1)
		if derr1 != nil || len(d1) != 64 {
			t.Fatalf("unexpected Digest result: d=%q err=%v", d1, derr1)
		}
		rt, err := canon.FromJSON([]byte(s1))
		if err != nil {
			t.Fatalf("round-trip FromJSON(JCS) failed: %v", err)
		}
		sRT, err := canon.JCS(rt)
		if err != nil || sRT != s1 {
			t.Fatalf("round-trip JCS mismatch: got (%q,%v) want %q", sRT, err, s1)
		}
		dRT, err := canon.Digest(rt)
		if err != nil || dRT != d1 {
			t.Fatalf("round-trip Digest mismatch: got (%q,%v) want %q", dRT, err, d1)
		}
	})
}

func FuzzFromYAML(f *testing.F) {
	seeds := []string{
		"a: 1\nb: [true, null, \"hi\"]\n",
		"a: &x [1, 2]\nb: *x\n",
		"a: &x [*x]\n",
		"f: 1.5\n",
		"1: key\n",
		"---\n1\n---\n2\n",
		"",
		"[unclosed",
	}
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		fileErr := canon.CheckFile(raw)
		var doc yaml.Node
		if err := yaml.Unmarshal(raw, &doc); err != nil {
			return
		}
		expErr := canon.CheckExpansion(&doc)
		if (fileErr == nil) != (expErr == nil) {
			t.Fatalf("CheckFile vs CheckExpansion mismatch: %v vs %v", fileErr, expErr)
		}
		if expErr != nil {
			return
		}
		v1, err1 := canon.FromYAML(&doc)
		v2, err2 := canon.FromYAML(&doc)
		if (err1 == nil) != (err2 == nil) {
			t.Fatalf("nondeterministic FromYAML error: %v vs %v", err1, err2)
		}
		if err1 != nil {
			return
		}
		s1, jerr1 := canon.JCS(v1)
		s2, jerr2 := canon.JCS(v2)
		if (jerr1 == nil) != (jerr2 == nil) || s1 != s2 {
			t.Fatalf("nondeterministic JCS: (%q,%v) vs (%q,%v)", s1, jerr1, s2, jerr2)
		}
		if jerr1 != nil {
			return
		}
		d1, derr := canon.Digest(v1)
		if derr != nil || len(d1) != 64 {
			t.Fatalf("Digest failed after JCS: d=%q err=%v", d1, derr)
		}
		rt, err := canon.FromJSON([]byte(s1))
		if err != nil {
			t.Fatalf("FromJSON(JCS(FromYAML)) failed: %v", err)
		}
		sRT, err := canon.JCS(rt)
		if err != nil || sRT != s1 {
			t.Fatalf("JCS round-trip mismatch: (%q,%v) vs %q", sRT, err, s1)
		}
	})
}
