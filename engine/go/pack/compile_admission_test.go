package pack

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func compileTo(t *testing.T, text []byte) string {
	t.Helper()
	compiled, issues, err := ValidateSource(text)
	if err != nil || len(issues) > 0 {
		t.Fatal(err, issues)
	}
	dir := t.TempDir()
	if _, err := compiled.Write(dir, "o/c"); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestAdmissionPacksCompileToTheCommittedBytes(t *testing.T) {
	for _, name := range []string{"admission-baseline", "admission-muse-buyer", "admission-node-baseline", "admission-retail",
		"airline-support-admission", "ard-demo-buyer", "ard-demo-seller", "mesh-admission-base"} {
		t.Run(name, func(t *testing.T) {
			dir := compileTo(t, []byte(readPackSource(t, name)))
			for _, file := range []string{"contract.json", "pack-definition.json"} {
				want, err := os.ReadFile(filepath.Join("..", "..", "..", "packs", name, "compiled", file))
				if err != nil {
					t.Fatal(err)
				}
				got, err := os.ReadFile(filepath.Join(dir, file))
				if err != nil || !bytes.Equal(got, want) {
					t.Errorf("%s differs from the committed file: %v", file, err)
				}
			}
		})
	}
}

// What no committed pack has: a rail, adjudicators and words outside ASCII. The
// hashes are of what compiler/admission_pack.py writes for the same source.
func TestAdmissionVariantCompilesAsPythonDoes(t *testing.T) {
	text, err := os.ReadFile("testdata/compile/admission_variant.yaml")
	if err != nil {
		t.Fatal(err)
	}
	dir := compileTo(t, text)
	for name, want := range map[string]string{
		"contract.json":        "d85353eeee9da446632f091522e6ffe33903d6b6c42cd1b3b3ce3a966d5d1677",
		"pack-definition.json": "ed6007244b32f8e350019a8441899df1377528b7bb4d0d6d2b448ece7cdd1997",
	} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if got := digestHex(data); got != want {
			t.Errorf("%s: %s, want %s", name, got, want)
		}
	}
}

func TestAdmissionSourceWithAnAliasIntoItselfIsRefused(t *testing.T) {
	text := []byte("scope: {kind: admission}\nrows: &r [*r]\n")
	_, issues, err := ValidateSource(text)
	if err != nil || len(issues) == 0 {
		t.Errorf("issues %v, err %v", issues, err)
	}
}
