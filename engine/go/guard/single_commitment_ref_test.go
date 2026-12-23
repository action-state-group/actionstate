package guard

import (
	"encoding/json"
	"os"
	"testing"
)

// The shared set of evidencebook#2716, which Python reads too: an item_ref
// alone identifies the sale. The conformance runner decides every case in
// full; this test says what single_commitment reads in each.
func TestSingleCommitmentSharedItemRefVector(t *testing.T) {
	raw, err := os.ReadFile("../../../vectors/engine/guard/v0/single-commitment-item-ref.json")
	if err != nil {
		t.Fatal(err)
	}
	var set struct {
		Cases []struct {
			Case     string `json:"case"`
			Expected struct {
				Constraints []struct {
					ID     string `json:"id"`
					Result string `json:"result"`
				} `json:"constraints"`
			} `json:"expected"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &set); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, c := range set.Cases {
		for _, k := range c.Expected.Constraints {
			if k.ID == "single_commitment" {
				got[c.Case] = k.Result
			}
		}
	}
	want := map[string]string{
		"another-item-passes":                   "pass",
		"earlier-acceptance-unreadable-refused": "n/a",
		"neither-ref-unchanged":                 "n/a",
		"same-deal-changed-price-passes":        "pass",
		"second-buyer-refused":                  "fail",
	}
	if len(got) != len(want) {
		t.Fatalf("cases: got %v", got)
	}
	for name, result := range want {
		if got[name] != result {
			t.Errorf("%s: got %q, want %q", name, got[name], result)
		}
	}
}
