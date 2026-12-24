// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func negotiationPack(seller string) string {
	return filepath.Join("..", "..", "..", "..", "packs", "ard-demo-negotiation-"+seller, "compiled", "pack-definition.json")
}

func negotiate(t *testing.T, args []string, stdin string) (map[string]any, int) {
	t.Helper()
	var out, errs strings.Builder
	code := run(append([]string{"negotiation"}, args...), strings.NewReader(stdin), &out, &errs)
	var got map[string]any
	if err := json.Unmarshal([]byte(out.String()), &got); err != nil {
		t.Fatalf("stdout %q (stderr %q): %v", out.String(), errs.String(), err)
	}
	return got, code
}

func TestNegotiationEvaluateDecidesFromTheSellersPack(t *testing.T) {
	pack := negotiationPack("sparrow")
	valid, code := negotiate(t, []string{"validate", "--pack", pack}, "")
	if code != 0 || valid["pack_id"] != "demo/ard_negotiation_sparrow/1.0.0" {
		t.Fatal(code, valid)
	}
	digest, _ := valid["definition_digest"].(string)
	ask := func(asked string) map[string]any {
		t.Helper()
		got, code := negotiate(t, []string{"evaluate", "--pack", pack, "--pack-id", "demo/ard_negotiation_sparrow/1.0.0", "--digest", digest},
			`{"kind":"counter","product":"laptop-x1-used","standing":{"price_msat":8490,"warranty_days":30,"battery_min_pct":85},"asked":`+
				asked+`,"card":{"state":"verified","deals":8,"bought":8,"disputes_lost":0},"mandate_ok":true}`)
		if code != 0 || got["definition_digest"] != digest {
			t.Fatal(code, got)
		}
		return got
	}
	counter := ask(`{"warranty_days":90,"battery_min_pct":90}`)
	terms, _ := counter["terms"].(map[string]any)
	if counter["action"] != "ask_owner" || counter["counter"] != true || terms["battery_min_pct"] != float64(88) || terms["warranty_days"] != float64(90) {
		t.Fatal(counter)
	}
	// Past a bound with no counter_at: declined, the standing offer, no bound said.
	for _, asked := range []string{`{"price_msat":1}`, `{"warranty_days":3650}`} {
		got := ask(asked)
		out, _ := json.Marshal(got)
		if got["action"] != "decline" || strings.Contains(string(out), "8000") || strings.Contains(string(out), ":90") {
			t.Fatal(asked, string(out))
		}
	}
	offer, code := negotiate(t, []string{"evaluate", "--pack", pack},
		`{"kind":"offer","card":{"state":"verified","deals":8,"bought":8,"disputes_lost":0},"mandate_ok":true,"sealed_digest":"`+digest+`"}`)
	perBuyer, _ := offer["per_buyer"].(map[string]any)
	if code != 0 || perBuyer["return_days"] != float64(30) || offer["needs_owner"] != true {
		t.Fatal(code, offer)
	}
}

func TestNegotiationFailsClosed(t *testing.T) {
	pack := negotiationPack("tallbrook")
	src, err := os.ReadFile(pack)
	if err != nil {
		t.Fatal(err)
	}
	broken := filepath.Join(t.TempDir(), "pack-definition.json")
	if err := os.WriteFile(broken, []byte(strings.Replace(string(src), `"max_rounds":2`, `"max_rounds":2,"surprise":1`, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	good := `{"kind":"offer","card":{"state":"unavailable"},"mandate_ok":true}`
	for name, c := range map[string]struct {
		args  []string
		stdin string
	}{
		"unknown member of the pack":  {[]string{"evaluate", "--pack", broken}, good},
		"another digest":              {[]string{"evaluate", "--pack", pack, "--pack-id", "demo/ard_negotiation_tallbrook/1.0.0", "--digest", strings.Repeat("0", 64)}, good},
		"half a pin":                  {[]string{"evaluate", "--pack", pack, "--digest", ""}, good},
		"no pack":                     {[]string{"evaluate"}, good},
		"unknown member of the input": {[]string{"evaluate", "--pack", pack}, `{"kind":"offer","card":{"state":"verified"},"surprise":1}`},
		"a negative count":            {[]string{"evaluate", "--pack", pack}, `{"kind":"offer","card":{"state":"verified","bought":-1}}`},
		"no card state":               {[]string{"evaluate", "--pack", pack}, `{"kind":"offer","card":{}}`},
		"two values":                  {[]string{"evaluate", "--pack", pack}, good + good},
	} {
		if got, code := negotiate(t, c.args, c.stdin); code != 2 || got["spec_version"] != "capsule-cli-result/v1" || got["action"] != nil {
			t.Error(name, code, got)
		}
	}
}
