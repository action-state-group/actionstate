// SPDX-License-Identifier: Apache-2.0

package pack

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestPinPackDuplicateHelpers(t *testing.T) {
	t.Run("unknownKeys and EU precondition unknown-key validation sort unknown keys and return nil when clean", func(t *testing.T) {
		m := newMap("z", 1, "a", 2, "m", 3)
		if got, want := unknownKeys(m, []string{"a"}), []string{"m", "z"}; !reflect.DeepEqual(got, want) {
			t.Fatalf("unknownKeys = %v, want %v", got, want)
		}
		if got := unknownKeys(m, []string{"a", "m", "z"}); got != nil {
			t.Fatalf("unknownKeys clean = %#v, want nil", got)
		}
		if got := unknownKeys(newMap(), []string{"a"}); got != nil {
			t.Fatalf("unknownKeys empty = %#v, want nil", got)
		}

		var issues issueList
		validatePrecondition(newMap("precondition", newMap(
			"intended_purpose", "test",
			"classification", "high_risk",
			"basis", "annex-iii",
			"changes_if", "scope changes",
			"declared_by", "alice",
			"declared_at", "2026-10-04",
			"zeta", "bad",
			"alpha", "bad",
		)), &issues)
		wantIssues := issueList{
			"precondition.alpha is not a precondition member",
			"precondition.zeta is not a precondition member",
		}
		if !reflect.DeepEqual(issues, wantIssues) {
			t.Fatalf("precondition issues = %v, want %v", issues, wantIssues)
		}

		var findingClean issueList
		validateFinding(newMap(
			"id", "f-1",
			"observed", "missing log",
			"owner_due", "provide log",
		), "checks[0].criteria[0]", &findingClean)
		if len(findingClean) != 0 {
			t.Fatalf("clean finding issues = %v, want empty", findingClean)
		}

		var findingIssues issueList
		validateFinding(newMap(
			"id", "f-1",
			"observed", "missing log",
			"owner_due", "provide log",
			"zeta", "bad",
			"alpha", "bad",
		), "checks[0].criteria[0]", &findingIssues)
		wantFindingIssues := issueList{
			"checks[0].criteria[0].finding.alpha is not a finding member (allowed: id, observed, owner_due)",
			"checks[0].criteria[0].finding.zeta is not a finding member (allowed: id, observed, owner_due)",
		}
		if !reflect.DeepEqual(findingIssues, wantFindingIssues) {
			t.Fatalf("finding issues = %v, want %v", findingIssues, wantFindingIssues)
		}
	})

	t.Run("digestHex matches admission Write definition_digest and Write emits expected files", func(t *testing.T) {
		for _, in := range [][]byte{nil, {}, []byte("hello"), []byte("café")} {
			sum := sha256.Sum256(in)
			if got, want := digestHex(in), hex.EncodeToString(sum[:]); got != want {
				t.Fatalf("digestHex(%q) = %s, want %s", in, got, want)
			}
		}

		compiled, issues, err := ValidateSource([]byte(readPackSource(t, "admission-baseline")))
		if err != nil || len(issues) > 0 {
			t.Fatalf("ValidateSource admission-baseline: err=%v issues=%v", err, issues)
		}
		dir := t.TempDir()
		summary, err := compiled.Write(dir, "packs/admission-baseline/compiled")
		if err != nil {
			t.Fatalf("Write admission-baseline: %v", err)
		}

		pinned, err := os.ReadFile(filepath.Join(dir, "pack-definition.json"))
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]any
		if err := json.Unmarshal(summary.JSON(), &doc); err != nil {
			t.Fatal(err)
		}
		if got, want := doc["definition_digest"], digestHex(pinned); got != want {
			t.Fatalf("definition_digest = %v, want %v", got, want)
		}
		wantFiles := []any{
			"packs/admission-baseline/compiled/contract.json",
			"packs/admission-baseline/compiled/pack-definition.json",
		}
		if !reflect.DeepEqual(doc["files"], wantFiles) {
			t.Fatalf("admission files = %v, want %v", doc["files"], wantFiles)
		}

		compiledDeal, dealIssues, err := ValidateSource([]byte(readPackSource(t, "coffee-beans-sale")))
		if err != nil || len(dealIssues) > 0 {
			t.Fatalf("ValidateSource coffee-beans-sale: err=%v issues=%v", err, dealIssues)
		}
		dealDir := t.TempDir()
		dealSummary, err := compiledDeal.Write(dealDir, "packs/coffee-beans-sale/compiled")
		if err != nil {
			t.Fatalf("Write coffee-beans-sale: %v", err)
		}
		var dealDoc map[string]any
		if err := json.Unmarshal(dealSummary.JSON(), &dealDoc); err != nil {
			t.Fatal(err)
		}
		wantDealFiles := []any{
			"packs/coffee-beans-sale/compiled/compiled.json",
			"packs/coffee-beans-sale/compiled/contract.json",
			"packs/coffee-beans-sale/compiled/receipt-obligations.json",
			"packs/coffee-beans-sale/compiled/history-frame.json",
		}
		if !reflect.DeepEqual(dealDoc["files"], wantDealFiles) {
			t.Fatalf("deal files = %v, want %v", dealDoc["files"], wantDealFiles)
		}
	})
}
