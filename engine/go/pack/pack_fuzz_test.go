package pack

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"testing"

	"github.com/action-state-group/actionstate/engine/go/packs"
)

func FuzzLoadSource(f *testing.F) {
	if src, err := fs.ReadFile(packs.Everyday0311, path.Join(packs.Everyday0311Dir, "pack-source.yaml")); err == nil {
		f.Add(src)
	}
	seeds := []string{
		"scope:\n  kind: live\npack_id: test/fuzz/0.1.0\npack_version: \"0.1.0\"\n",
		"scope:\n  kind: admission\npack_id: test/fuzz/0.1.0\npack_version: \"0.1.0\"\n",
		"unknown_field: 1\n",
		"a: &a [1, 2]\nb: *a\n",
		"a: &a [*a]\n",
		"",
		"[unclosed",
	}
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		p1, err1 := LoadSource(raw, packs.Everyday0311, packs.Everyday0311Dir)
		p2, err2 := LoadSource(raw, packs.Everyday0311, packs.Everyday0311Dir)
		if (err1 == nil) != (err2 == nil) {
			t.Fatalf("nondeterministic LoadSource error: %v vs %v", err1, err2)
		}
		if err1 != nil {
			return
		}
		if p1.ID != p2.ID || p1.DefinitionDigest != p2.DefinitionDigest || len(p1.Rules) != len(p2.Rules) {
			t.Fatalf("nondeterministic Pack: %+v vs %+v", identityOf(p1), identityOf(p2))
		}
		if len(p1.DefinitionDigest) != 64 || len(p1.Rules) == 0 || p1.ID == "" {
			t.Fatalf("invalid loaded Pack invariants: id=%q digest=%q rules=%d", p1.ID, p1.DefinitionDigest, len(p1.Rules))
		}
		for _, r := range p1.Rules {
			if _, ok := p1.Rule(r.ID); !ok {
				t.Fatalf("Rule(%q) not found in loaded Pack", r.ID)
			}
			if r.Implementation() == Enforced && r.ForwardVerdict != ForwardDeterministic {
				t.Fatalf("rule %q is Enforced with non-deterministic ForwardVerdict %q", r.ID, r.ForwardVerdict)
			}
		}
	})
}

func FuzzLoad(f *testing.F) {
	if raw, err := os.ReadFile(filepath.Join(fixtureDir, "pack.yaml")); err == nil {
		f.Add(raw)
	}
	seeds := []string{
		"pack_id: test/fuzz/0.1.0\npack_version: \"0.1.0\"\n",
		"pack_id: test/fuzz/0.1.0\nobligations: []\n",
		"a: &a [*a]\n",
		"",
		"[unclosed",
	}
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		p1, err1 := Load(raw, packs.Everyday038, packs.Everyday038Dir)
		p2, err2 := Load(raw, packs.Everyday038, packs.Everyday038Dir)
		if (err1 == nil) != (err2 == nil) {
			t.Fatalf("nondeterministic Load error: %v vs %v", err1, err2)
		}
		if err1 != nil {
			return
		}
		if p1.ID != p2.ID || p1.DefinitionDigest != p2.DefinitionDigest || len(p1.Rules) != len(p2.Rules) {
			t.Fatalf("nondeterministic Pack: %+v vs %+v", identityOf(p1), identityOf(p2))
		}
		if len(p1.DefinitionDigest) != 64 || len(p1.Rules) == 0 || p1.ID == "" {
			t.Fatalf("invalid loaded Pack invariants: id=%q digest=%q rules=%d", p1.ID, p1.DefinitionDigest, len(p1.Rules))
		}
	})
}
