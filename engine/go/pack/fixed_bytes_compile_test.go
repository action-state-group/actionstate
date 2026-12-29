// SPDX-License-Identifier: Apache-2.0

package pack

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// See testdata/fixed/README.md: what each source in testdata/fixed/in compiles to, as the released
// compiler wrote it.

type fixedCompile struct {
	Error  string            `json:"error,omitempty"`
	Issues []string          `json:"issues,omitempty"`
	Files  map[string]string `json:"files,omitempty"` // name to SHA-256
}

func TestCompileWritesTheFixedBytes(t *testing.T) {
	stubCapsulectl(t, cardsStub)
	inputs, err := filepath.Glob(filepath.Join("testdata", "fixed", "in", "*.yaml"))
	if err != nil || len(inputs) == 0 {
		t.Fatalf("no sources: %v", err)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	got := map[string]fixedCompile{}
	for _, path := range inputs {
		source, err := os.ReadFile(path)
		must(err)
		name := strings.TrimSuffix(filepath.Base(path), ".yaml")
		compiled, issues, err := ValidateSource(source)
		row := fixedCompile{Issues: issues}
		if err != nil {
			row.Error = err.Error()
		} else if len(issues) == 0 {
			dir := t.TempDir()
			summary, err := compiled.Write(dir, "packs/"+name+"/compiled")
			must(err)
			row.Files = map[string]string{"(summary)": fmt.Sprintf("%x", sha256.Sum256(summary.JSON()))}
			entries, err := os.ReadDir(dir)
			must(err)
			for _, e := range entries {
				data, err := os.ReadFile(filepath.Join(dir, e.Name()))
				must(err)
				row.Files[e.Name()] = fmt.Sprintf("%x", sha256.Sum256(data))
			}
		}
		got[name] = row
	}
	out, err := json.MarshalIndent(got, "", "  ")
	must(err)
	want := filepath.Join("testdata", "fixed", "want.json")
	if os.Getenv("EB_WRITE_FIXED") == "1" {
		must(os.WriteFile(want, append(out, '\n'), 0o644))
	}
	expected, err := os.ReadFile(want)
	must(err)
	if string(expected) != string(out)+"\n" {
		t.Errorf("compiled bytes differ from %s:\n%s", want, out)
	}
}
