// SPDX-License-Identifier: Apache-2.0

package referee

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/action-state-group/agent-action-capsule/go/canonical"
)

func TestPinRefereeDigestParityWithCanonicalJSONDigest(t *testing.T) {
	t.Run("ActionDigest matches canonical.JSONDigest across strings, integers, nested maps, and rejects floats", func(t *testing.T) {
		terms := map[string]any{
			"amount_minor": json.Number("9007199254740991"),
			"currency":     "USD",
			"note":         "café 🚀",
			"items":        []any{"a", json.Number("2")},
		}
		got, err := ActionDigest("pay", terms)
		if err != nil {
			t.Fatalf("ActionDigest: %v", err)
		}
		want, err := canonical.JSONDigest(map[string]any{"action": "pay", "terms": terms})
		if err != nil {
			t.Fatalf("canonical.JSONDigest: %v", err)
		}
		if got != want {
			t.Fatalf("ActionDigest = %s, want %s", got, want)
		}

		if _, err := ActionDigest("pay", map[string]any{"bad": 1.5}); err == nil {
			t.Fatal("expected float error from ActionDigest")
		}
	})

	t.Run("ResultDigest matches canonical.JSONDigest and rejects unpaired surrogates", func(t *testing.T) {
		doc := []byte(`{"b":1,"a":"hello","big":9007199254740991}`)
		got, err := ResultDigest(doc)
		if err != nil {
			t.Fatalf("ResultDigest: %v", err)
		}
		want, err := canonical.JSONDigest(map[string]any{
			"a":   "hello",
			"b":   json.Number("1"),
			"big": json.Number("9007199254740991"),
		})
		if err != nil {
			t.Fatalf("canonical.JSONDigest: %v", err)
		}
		if got != want {
			t.Fatalf("ResultDigest = %s, want %s", got, want)
		}

		_, err = ResultDigest([]byte(`{"a":"\uD800"}`))
		if err == nil || !strings.Contains(err.Error(), "unpaired surrogate") {
			t.Fatalf("expected unpaired surrogate error, got %v", err)
		}
	})

	t.Run("VerifyResult compares canonical digest of resultDoc and rejects mismatch or tainted doc", func(t *testing.T) {
		raw, err := os.ReadFile(vectors)
		if err != nil {
			t.Fatal(err)
		}
		var file struct{ Cases []vector }
		if err := json.Unmarshal(raw, &file); err != nil {
			t.Fatal(err)
		}
		var okCase *vector
		for i := range file.Cases {
			if file.Cases[i].Kind != "bind" && file.Cases[i].Expected.OK {
				okCase = &file.Cases[i]
				break
			}
		}
		if okCase == nil {
			t.Fatal("no passing VerifyResult vector found")
		}
		inputs := Inputs{
			BuyerHalf:   okCase.BuyerHalf,
			SellerHalf:  okCase.SellerHalf,
			BuyerTerms:  okCase.BuyerTerms,
			SellerTerms: okCase.SellerTerms,
		}
		if err := VerifyResult(okCase.Capsule, []byte(okCase.Doc), inputs); err != nil {
			t.Fatalf("VerifyResult matching doc: %v", err)
		}

		// Mutate the Result document so its digest no longer matches block["result_digest"].
		var mutated map[string]any
		if err := json.Unmarshal([]byte(okCase.Doc), &mutated); err != nil {
			t.Fatal(err)
		}
		mutated["pin_extra"] = "changed"
		mutatedBytes, err := json.Marshal(mutated)
		if err != nil {
			t.Fatal(err)
		}
		err = VerifyResult(okCase.Capsule, mutatedBytes, inputs)
		var re *Error
		if !errors.As(err, &re) || re.Code != CodeResultMismatch {
			t.Fatalf("VerifyResult mutated doc = %v, want CodeResultMismatch", err)
		}

		// Unpaired surrogate in doc fails with CodeNotAResult (docTainted).
		tainted := strings.Replace(okCase.Doc, "{", `{"taint":"\uD800",`, 1)
		err = VerifyResult(okCase.Capsule, []byte(tainted), inputs)
		if !errors.As(err, &re) || re.Code != CodeNotAResult {
			t.Fatalf("VerifyResult tainted doc = %v, want CodeNotAResult", err)
		}
	})
}
