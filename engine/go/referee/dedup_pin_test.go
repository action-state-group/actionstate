// SPDX-License-Identifier: Apache-2.0

package referee

import (
	"encoding/json"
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
}
