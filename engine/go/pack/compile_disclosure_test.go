package pack

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// compileDisclosure compiles source and returns compiled.json and the summary's digest.
func compileDisclosure(t *testing.T, source string) (issues []string, compiled, digest string) {
	t.Helper()
	c, issues, err := ValidateSource([]byte(source))
	if err != nil || len(issues) > 0 {
		if err != nil {
			t.Fatal(err)
		}
		return issues, "", ""
	}
	dir := t.TempDir()
	summary, err := c.Write(dir, "packs/x/compiled")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "compiled.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Scope  string   `json:"scope"`
		Files  []string `json:"files"`
		Digest string   `json:"definition_digest"`
	}
	if err := json.Unmarshal(summary.JSON(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Scope != "disclosure" || !slices.Equal(doc.Files, []string{"packs/x/compiled/compiled.json"}) {
		t.Errorf("summary %s", summary.JSON())
	}
	return nil, string(data), doc.Digest
}

// The shipped disclosure packs compile to the bytes committed beside them.
func TestCompileShippedDisclosurePacks(t *testing.T) {
	for _, pack := range []string{"ard-demo-disclosure", "mesh-default-disclosure", "muse-default-disclosure"} {
		want, err := os.ReadFile(filepath.Join("../../../packs", pack, "compiled/compiled.json"))
		if err != nil {
			t.Fatal(err)
		}
		issues, got, _ := compileDisclosure(t, readPackSource(t, pack))
		if len(issues) > 0 || got != string(want) {
			t.Errorf("%s: issues %q\n%s", pack, issues, got)
		}
	}
}

// testdata/compile/disclosure.json is what compiler/disclosure_pack.py says of
// each source: its refusals, or its bytes and policy digest.
func TestCompileDisclosureAsPython(t *testing.T) {
	data, err := os.ReadFile("testdata/compile/disclosure.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name, Source, Compiled, Digest string
		Issues                         []string
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			issues, compiled, digest := compileDisclosure(t, c.Source)
			if !slices.Equal(issues, c.Issues) || compiled != c.Compiled || digest != c.Digest {
				t.Errorf("source:\n%s\ngot  %q %s\n%s\nwant %q %s\n%s", c.Source, issues, digest, compiled, c.Issues, c.Digest, c.Compiled)
			}
		})
	}
}
