package pack

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestDealPacksCompileToTheCommittedBytes(t *testing.T) {
	for _, name := range []string{"ard-demo-deal-terms", "coffee-beans-sale", "sticker-sale"} {
		t.Run(name, func(t *testing.T) {
			compiled, issues, err := ValidateSource([]byte(readPackSource(t, name)))
			if err != nil || len(issues) > 0 {
				t.Fatal(err, issues)
			}
			dir := t.TempDir()
			summary, err := compiled.Write(dir, "packs/"+name+"/compiled")
			if err != nil {
				t.Fatal(err)
			}
			committed := filepath.Join("..", "..", "..", "packs", name, "compiled")
			entries, err := os.ReadDir(committed)
			if err != nil {
				t.Fatal(err)
			}
			written, err := os.ReadDir(dir)
			if err != nil || len(written) != len(entries) {
				t.Fatalf("wrote %d files, committed %d: %v", len(written), len(entries), err)
			}
			for _, e := range entries {
				want, err := os.ReadFile(filepath.Join(committed, e.Name()))
				if err != nil {
					t.Fatal(err)
				}
				got, err := os.ReadFile(filepath.Join(dir, e.Name()))
				if err != nil || !bytes.Equal(got, want) {
					t.Errorf("%s differs from the committed file: %v", e.Name(), err)
				}
			}
			for _, k := range []string{`"definition_digest"`, `"contract_digest"`} {
				if !bytes.Contains(summary.JSON(), []byte(k)) {
					t.Errorf("the summary has no %s", k)
				}
			}
		})
	}
}

// The hashes are of what compiler/deal_pack.py wrote for testdata/compile/deal_judged.yaml.
func TestJudgedDealPackCompilesAsPythonDid(t *testing.T) {
	text, err := os.ReadFile("testdata/compile/deal_judged.yaml")
	if err != nil {
		t.Fatal(err)
	}
	compiled, issues, err := ValidateSource(text)
	if err != nil || len(issues) > 0 {
		t.Fatal(err, issues)
	}
	dir := t.TempDir()
	if _, err := compiled.Write(dir, "o/c"); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"compiled.json":            "e01ef58d7566c2015edaa498ad8039d2c41c1a56b0b0628a80022ca717e387ed",
		"contract.json":            "aff74ea45da05900b16cf51b02e18f8a234827eb1fe376488c564b7fe1fdc402",
		"receipt-obligations.json": "d2162b0151b2925852d2ef2fbebe830481bde0d482ebda49423091319c868cae",
		"history-frame.json":       "1b4824b2391cda35e4357c09c3ef09fb5b90d709135f63cfd533fcef893e8b53",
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

func TestDealPackWithAnIntegerNoDigestHoldsIsRefused(t *testing.T) {
	text, err := os.ReadFile("testdata/compile/deal_judged.yaml")
	if err != nil {
		t.Fatal(err)
	}
	compiled, issues, err := ValidateSource(bytes.Replace(text, []byte("sales: 3"), []byte("sales: 9007199254740992"), 1))
	if err != nil || len(issues) > 0 {
		t.Fatal(err, issues)
	}
	dir := filepath.Join(t.TempDir(), "c")
	_, err = compiled.Write(dir, "o/c")
	var refusal Refusal
	if !errors.As(err, &refusal) || refusal != "9007199254740992 exceeds safe integer domain for JSON floats" {
		t.Errorf("got %v", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Error("a refused pack wrote files")
	}
}

func TestESNumber(t *testing.T) {
	for f, want := range map[float64]string{0: "0", 1: "1", 0.5: "0.5", 1e-6: "0.000001", 1e-7: "1e-7", 1.5e21: "1.5e+21"} {
		if got := esNumber(f); got != want {
			t.Errorf("esNumber(%v) = %s, want %s", f, got, want)
		}
	}
}
