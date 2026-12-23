package pack

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// cardsStub stands in for capsulectl: it answers `book report cards`.
const cardsStub = `echo '{"cards":["attribution","human_role","obligation","outcome","process","quality","settlement"]}'`

func stubCapsulectl(t *testing.T, script string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "capsulectl")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CAPSULECTL", path)
	return path
}

func readPackSource(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "packs", name, "pack-source.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Each case of testdata/compile/refusals.json is a change to the
// inference-deals source and the issues the Python compiler reports for it;
// compiler/tests/test_compiled_bytes.py holds Python to the same file.
func TestCompileRefusals(t *testing.T) {
	raw, err := os.ReadFile("testdata/compile/refusals.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name, Append string
		Source       *string
		Edits        [][2]string
		Stub         json.RawMessage
		Prefix       bool
		Issues       []string
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	source := readPackSource(t, "inference-deals")
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			text := source
			if c.Source != nil {
				text = *c.Source
			}
			for _, e := range c.Edits {
				if !strings.Contains(text, e[0]) {
					t.Fatalf("the source no longer holds %q", e[0])
				}
				text = strings.Replace(text, e[0], e[1], 1)
			}
			binary := stubCapsulectl(t, cardsStub)
			if c.Stub != nil {
				var script *string
				if err := json.Unmarshal(c.Stub, &script); err != nil {
					t.Fatal(err)
				}
				if script == nil {
					binary = "/nonexistent/capsulectl"
					t.Setenv("CAPSULECTL", binary)
				} else {
					binary = stubCapsulectl(t, *script)
				}
			}
			_, issues, err := ValidateSource([]byte(text + c.Append))
			if err != nil {
				t.Fatal(err)
			}
			for i := range issues {
				issues[i] = strings.ReplaceAll(issues[i], binary, "{capsulectl}")
				if c.Prefix {
					issues[i], _, _ = strings.Cut(issues[i], " (")
				}
			}
			if !slices.Equal(issues, c.Issues) {
				t.Errorf("issues\n got %q\nwant %q", issues, c.Issues)
			}
		})
	}
}

// pack_source_digest is over Python's one-line sorted JSON: ", " and ": ",
// escapes for what is not ASCII, a date as its text, and no effective_from.
func TestSourceDigest(t *testing.T) {
	v, err := parseSource([]byte("b: ['é<', \"𝄞\\u007f\", 1.0, 2026-01-02, null, true, off, {}, []]\na: 1\n" +
		"checks: [{id: c, criteria: [{id: x, effective_from: '2026-01-01'}]}]\n"))
	if err != nil {
		t.Fatal(err)
	}
	// python3: sha256(json.dumps(<the value without effective_from>, sort_keys=True, default=str))
	const want = "d91ba2dd6beaafbf60b445a6c890d857a38007bd0d266e4190eed08d9271d45c"
	if got := sourceDigest(v.(*pyMap)); got != want {
		t.Errorf("digest %s, want %s", got, want)
	}
}

func TestParseSourceRefusesWhatItCannotReproduce(t *testing.T) {
	for _, text := range []string{"a: !!str 1", "1: a", "a: 1\na: 2", "a: 012", "a: 1:30", "a: 2026-01-01 10:00:00",
		"a: .inf", "a: 2026-02-30", "a: 0000-01-01", "a: 1\n---\n[", "a: &x [*x]", "<<: {a: 1}", "a: 1\n---\nb: 2"} {
		if _, err := parseSource([]byte(text)); err == nil {
			t.Errorf("%q was read", text)
		}
	}
}

// What the Python compiler fails on is refused, and what it keeps is kept.
func TestCompileWhatPythonCannotWrite(t *testing.T) {
	stubCapsulectl(t, cardsStub)
	source := readPackSource(t, "inference-deals")
	_, issues, err := ValidateSource([]byte(strings.Replace(source, "        requirement_tier: must_have\n",
		"        requirement_tier: must_have\n        judge_question: true\n", 1)))
	if err != nil || !slices.Equal(issues, []string{"checks[0].criteria[0].judge_question must be a string"}) {
		t.Errorf("issues %q, err %v", issues, err)
	}
	dated := strings.Replace(source, "source: \"", "source: 2026-01-01\nx_source: \"", 1)
	compiled, issues, err := ValidateSource([]byte(dated))
	if err != nil || len(issues) != 0 {
		t.Fatalf("issues %q, err %v", issues, err)
	}
	dir := filepath.Join(t.TempDir(), "out")
	if _, err := compiled.Write(dir, "a/out"); err == nil || !strings.Contains(err.Error(), "unquoted date") {
		t.Errorf("err %v", err)
	}
	if _, err := os.Stat(dir); err == nil {
		t.Error("a refused pack wrote its directory")
	}
}

// pack_source_digest keeps every key of a check, an empty one too.
func TestSourceDigestKeepsAnEmptyKey(t *testing.T) {
	digest := func(text string) string {
		v, err := parseSource([]byte(text))
		if err != nil {
			t.Fatal(err)
		}
		return sourceDigest(v.(*pyMap))
	}
	if digest("checks: [{'': 1, criteria: []}]") == digest("checks: [{criteria: []}]") {
		t.Error("the empty key was dropped")
	}
}

func TestResolveOutDir(t *testing.T) {
	root := t.TempDir()
	if _, rel, err := ResolveOutDir(root, "packs/x/compiled"); err != nil || rel != "packs/x/compiled" {
		t.Errorf("rel %q, err %v", rel, err)
	}
	for out, want := range map[string]string{t.TempDir(): "inside the repo root", ".": "repo root itself", "packs": "two path segments"} {
		if _, _, err := ResolveOutDir(root, out); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", out, err, want)
		}
	}
}
