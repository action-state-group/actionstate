// SPDX-License-Identifier: BSD-3-Clause

package admission

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// EvaluateJSON over every shared vector prints the vector's decision block, and
// the admit members only when an admit file is given.
func TestEvaluateJSONPrintsTheVectors(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(vectorDir, "cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var set vectorSet
	if err := json.Unmarshal(raw, &set); err != nil {
		t.Fatal(err)
	}
	admit := func() ([]byte, error) {
		return []byte(`{"asks":[],"answers":[],"card_digest":null}`), nil
	}
	for _, c := range set.Cases {
		src, err := os.ReadFile(filepath.Join(vectorDir, filepath.FromSlash(c.Pack)))
		if err != nil {
			t.Fatal(err)
		}
		p, err := Load(src)
		if err != nil {
			t.Fatal(err)
		}
		for _, with := range []func() ([]byte, error){nil, admit} {
			out, _, err := EvaluateJSON([]*Pack{p}, c.Input, with)
			if err != nil {
				// A refusal under --admit is the admit body's own, never a
				// failure of the evaluator's step.
				var own InternalError
				if with == nil || errors.As(err, &own) {
					t.Fatalf("%s: %v", c.Case, err)
				}
				continue
			}
			var got struct {
				BlockSHA256 string `json:"block_sha256"`
				AdmitsDeal  *bool  `json:"admits_deal"`
			}
			if err := json.Unmarshal(out, &got); err != nil {
				t.Fatal(err)
			}
			if got.BlockSHA256 != c.Expected.BlockSHA256 || (got.AdmitsDeal != nil) != (with != nil) || !strings.HasSuffix(string(out), "}\n") {
				t.Errorf("%s: printed %s", c.Case, out)
			}
		}
	}
}

func TestEvaluateJSONRefusesWhatItCannotRead(t *testing.T) {
	if _, _, err := EvaluateJSON(nil, []byte(`{`), nil); err == nil {
		t.Error("an unreadable input was read")
	}
	for _, admit := range []string{`{}`, `{"asks":[],"answers":[],"card_digest":null}]`, `{"other":1}`} {
		if _, err := ParseAdmitRefs([]byte(admit)); err == nil {
			t.Errorf("%s was read", admit)
		}
	}
}
