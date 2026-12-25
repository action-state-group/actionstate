package guard

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func FuzzDecodeAction(f *testing.F) {
	seeds := []string{
		`{"verb":"pay","operator":"op","developer":"dev","timestamp":"2026-01-01T00:00:00Z"}`,
		`{"verb":"pay","operator":"op","developer":"dev","timestamp":"2026-01-01T00:00:00Z","statement_attributed_to":"user"}`,
		`{"verb":"pay","operator":"op","developer":"dev","timestamp":"2026-01-01T00:00:00Z","statement_attributed_to":"other"}`,
		`{"verb":"pay","operator":"op","developer":"dev","timestamp":"2026-01-01T00:00:00Z","counterparty_ids":{"payee":"ab"},"counterparty_fp_alg":"hmac-sha256-deal-key"}`,
		`{"verb":"pay","operator":"op","developer":"dev","timestamp":"2026-01-01T00:00:00Z","equivalence_key":"a","equivalence_key_digest":"b"}`,
		`{"verb":"pay","operator":"op","developer":"dev","timestamp":"2026-01-01T00:00:00Z","disclosed_classes":["phone","email"]}`,
		`{"unknown":1}`,
		`{"verb":"pay","timestamp":"bad"}`,
		`{}`,
		``,
	}
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		a1, err1 := DecodeAction(bytes.NewReader(raw))
		a2, err2 := DecodeAction(bytes.NewReader(raw))
		if (err1 == nil) != (err2 == nil) {
			t.Fatalf("nondeterministic DecodeAction error: %v vs %v", err1, err2)
		}
		if err1 != nil {
			return
		}
		if !reflect.DeepEqual(a1, a2) {
			t.Fatalf("nondeterministic Action: %#v vs %#v", a1, a2)
		}
		if a1.Verb == "" || a1.Operator == "" || a1.Developer == "" || a1.ActionType == "" {
			t.Fatalf("accepted Action missing required fields: %#v", a1)
		}
		if a1.EquivalenceKey != nil && a1.EquivalenceKeyDigest != nil {
			t.Fatalf("accepted both EquivalenceKey and EquivalenceKeyDigest")
		}
		if a1.StatementAttributedTo != nil && *a1.StatementAttributedTo != "user" {
			t.Fatalf("unexpected StatementAttributedTo: %q", *a1.StatementAttributedTo)
		}
	})
}

func FuzzDecodeCheckInput(f *testing.F) {
	if raw, err := os.ReadFile(filepath.Join("testdata", "emit", "pay-second-in-week.json")); err == nil {
		f.Add(raw)
	}
	seeds := []string{
		`{}`,
		`{"history":null}`,
		`{"proposal_at":123}`,
		`{"counterparty_profile":"bad"}`,
		`[]`,
		`{bad`,
	}
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		a1, h1, err1 := DecodeCheckInput(raw)
		a2, h2, err2 := DecodeCheckInput(raw)
		if (err1 == nil) != (err2 == nil) {
			t.Fatalf("nondeterministic DecodeCheckInput error: %v vs %v", err1, err2)
		}
		if err1 != nil {
			return
		}
		if !reflect.DeepEqual(a1, a2) || !reflect.DeepEqual(h1, h2) {
			t.Fatalf("nondeterministic DecodeCheckInput output")
		}
		if !a1.fromRecord {
			t.Fatalf("DecodeCheckInput produced action with fromRecord=false")
		}
	})
}

func FuzzDecodeRecord(f *testing.F) {
	f.Add([]byte(`{}`), "")
	f.Add([]byte(`{"operator":"op","developer":"dev","timestamp":"2026-01-01T00:00:00Z"}`), "")
	f.Add([]byte(`{"capsules":[]}`), "cap-1")
	f.Add([]byte(`not-json`), "x")
	f.Fuzz(func(t *testing.T, raw []byte, capsuleID string) {
		a1, err1 := DecodeRecord(raw, capsuleID)
		a2, err2 := DecodeRecord(raw, capsuleID)
		if (err1 == nil) != (err2 == nil) {
			t.Fatalf("nondeterministic DecodeRecord error: %v vs %v", err1, err2)
		}
		if err1 != nil {
			return
		}
		if !reflect.DeepEqual(a1, a2) {
			t.Fatalf("nondeterministic DecodeRecord output")
		}
		if !a1.fromRecord || a1.Verb == "" || a1.Operator == "" || a1.Developer == "" {
			t.Fatalf("DecodeRecord accepted incomplete action: %#v", a1)
		}
	})
}

func FuzzDecodeProfile(f *testing.F) {
	seeds := []string{
		`{"format":"policy-profile/v0","packs":[]}`,
		`{"format":"policy-profile/v0","packs":[{"pack":"asg/everyday","parameters":{"rate_cap":{"max_input_msat_per_million":1000},"counterparty_list":{"mode":"deny","entries":[{"kind":"target","value":"t1"}]}}}]}`,
		`{"format":"policy-profile/v0","packs":[{"pack":"asg/everyday","parameters":{"rate_cap":{"max_input_msat_per_million":"10"}}}]}`,
		`{"format":"policy-profile/v0","packs":[{"pack":"asg/everyday","parameters":{"rate_cap":{"max_input_msat_per_million":9007199254740992}}}]}`,
		`{"format":"policy-profile/v0","packs":[]} {}`,
		`null`,
		`{bad`,
	}
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		p1, err1 := DecodeProfile(raw)
		p2, err2 := DecodeProfile(raw)
		if (err1 == nil) != (err2 == nil) {
			t.Fatalf("nondeterministic DecodeProfile error: %v vs %v", err1, err2)
		}
		if err1 != nil {
			return
		}
		if p1.Digest != p2.Digest || !reflect.DeepEqual(p1, p2) {
			t.Fatalf("nondeterministic Profile: %#v vs %#v", p1, p2)
		}
		if len(p1.Digest) != 64 {
			t.Fatalf("unexpected Profile.Digest length: %q", p1.Digest)
		}
	})
}
