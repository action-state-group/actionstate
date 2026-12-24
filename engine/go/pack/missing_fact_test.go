package pack

import (
	"os"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/engine/go/packs"
)

// A rule that refuses never only records a missing fact, and
// record_when_missing names one field each (actionstate#2875).
func TestRecordOnlyIsRefusedOnARefusingRule(t *testing.T) {
	raw, err := packs.Everyday0311.ReadFile(packs.Everyday0311Dir + "/pack-source.yaml")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.CopyFS(dir, packs.Everyday0311); err != nil {
		t.Fatal(err)
	}
	for name, edit := range map[string][2]string{
		"a NEVER rule":    {"    check: credential_pattern\n", "    check: credential_pattern\n    missing_fact: record\n"},
		"dedupe":          {"    check: dedupe\n", "    check: dedupe\n    missing_fact: record\n"},
		"rate_cap":        {"    check: recurring_charge\n", "    check: rate_cap\n"},
		"a declared rule": {"    measurability: declared_not_measured\n", "    measurability: declared_not_measured\n    missing_fact: ask\n"},
		"a comma field":   {"record_when_missing: [offer_fields_changed]", `record_when_missing: ["offer_fields_changed,offer_fields_basis"]`},
		"an empty field":  {"record_when_missing: [offer_fields_changed]", `record_when_missing: [""]`},
	} {
		changed := strings.Replace(string(raw), edit[0], edit[1], 1)
		if changed == string(raw) {
			t.Fatalf("%s: nothing to change", name)
		}
		if err := os.WriteFile(dir+"/"+packs.Everyday0311Dir+"/pack-source.yaml", []byte(changed), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := LoadFrom(os.DirFS(dir), packs.Everyday0311Dir)
		if err == nil || !strings.Contains(err.Error(), "record") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
