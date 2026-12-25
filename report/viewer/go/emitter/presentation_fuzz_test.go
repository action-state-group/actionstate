// SPDX-License-Identifier: BSD-3-Clause
package emitter

import (
	"reflect"
	"strings"
	"testing"
)

func FuzzDecodePresentationFragment(f *testing.F) {
	valid := PresentationFragment{
		Audience:          "*",
		Presentation:      "auto",
		CoreRuntimeSHA256: strings.Repeat("a", 64),
		ModuleSHA256:      []string{},
		Bundle:            map[string]any{},
	}
	if tok, _, err := EncodePresentationFragment(valid, 0, ""); err == nil {
		f.Add(tok)
		f.Add("#" + tok)
	}
	seeds := []string{
		"",
		"#",
		"e30",
		"e30=",
		"!@#",
		strings.Repeat("a", 128),
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, token string) {
		p1, err1 := DecodePresentationFragment(token, 0)
		p2, err2 := DecodePresentationFragment(token, 0)
		if (err1 == nil) != (err2 == nil) {
			t.Fatalf("nondeterministic DecodePresentationFragment error: %v vs %v", err1, err2)
		}
		if err1 != nil {
			return
		}
		if !reflect.DeepEqual(p1, p2) {
			t.Fatalf("nondeterministic PresentationFragment: %#v vs %#v", p1, p2)
		}
		if p1.Audience == "" || p1.Presentation == "" || len(p1.CoreRuntimeSHA256) != 64 || p1.Bundle == nil {
			t.Fatalf("accepted incomplete PresentationFragment: %#v", p1)
		}
		reencoded, _, err := EncodePresentationFragment(*p1, 0, "")
		if err != nil {
			t.Fatalf("EncodePresentationFragment failed on decoded fragment: %v", err)
		}
		rt, err := DecodePresentationFragment(reencoded, 0)
		if err != nil || !reflect.DeepEqual(p1, rt) {
			t.Fatalf("round-trip failed: err=%v %#v vs %#v", err, p1, rt)
		}
	})
}
