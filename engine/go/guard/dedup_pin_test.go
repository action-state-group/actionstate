package guard

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPinGuardActionClassListHelpers(t *testing.T) {
	t.Run("listingClassesOf", func(t *testing.T) {
		cases := []struct {
			name    string
			raw     json.RawMessage
			wantNil bool
			want    []string
		}{
			{"nil", nil, true, nil},
			{"invalid json", json.RawMessage(`{bad`), true, nil},
			{"non-array object", json.RawMessage(`{"a":1}`), true, nil},
			{"non-array string", json.RawMessage(`"a.b"`), true, nil},
			{"empty array returns non-nil empty slice", json.RawMessage(`[]`), false, []string{}},
			{"dedup and sort valid tokens", json.RawMessage(`["z_b","a_b","z_b","m_c","a_b"]`), false, []string{"a_b", "m_c", "z_b"}},
			{"invalid token drops whole value", json.RawMessage(`["a_b","BAD"]`), true, nil},
			{"non-string element drops whole value", json.RawMessage(`["a_b",123]`), true, nil},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				got := listingClassesOf(tc.raw)
				if tc.wantNil {
					if got != nil {
						t.Fatalf("got %#v, want nil", got)
					}
					return
				}
				if got == nil {
					t.Fatalf("got nil, want non-nil %#v", tc.want)
				}
				if len(got) != len(tc.want) {
					t.Fatalf("got %#v, want %#v", got, tc.want)
				}
				for i := range got {
					if got[i] != tc.want[i] {
						t.Fatalf("got %#v, want %#v", got, tc.want)
					}
				}
			})
		}
	})

	t.Run("repeatDisclosuresOf", func(t *testing.T) {
		if len(DisclosedClassNames) < 2 {
			t.Fatalf("expected at least 2 DisclosedClassNames, got %v", DisclosedClassNames)
		}
		first, second := DisclosedClassNames[0], DisclosedClassNames[1]
		if first > second {
			first, second = second, first
		}
		validMixed, err := json.Marshal([]any{second, first, second, first})
		if err != nil {
			t.Fatal(err)
		}
		invalidMixed, err := json.Marshal([]any{second, "not.a.disclosed.class", first})
		if err != nil {
			t.Fatal(err)
		}
		nonStringMixed, err := json.Marshal([]any{first, 99})
		if err != nil {
			t.Fatal(err)
		}
		cases := []struct {
			name    string
			raw     json.RawMessage
			wantNil bool
			want    []string
		}{
			{"nil", nil, true, nil},
			{"invalid json", json.RawMessage(`[bad`), true, nil},
			{"non-array", json.RawMessage(`"x"`), true, nil},
			{"empty array returns non-nil empty slice", json.RawMessage(`[]`), false, []string{}},
			{"dedup and sort valid DisclosedClassNames", validMixed, false, []string{first, second}},
			{"unknown class drops whole value", invalidMixed, true, nil},
			{"non-string element drops whole value", nonStringMixed, true, nil},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				got := repeatDisclosuresOf(tc.raw)
				if tc.wantNil {
					if got != nil {
						t.Fatalf("got %#v, want nil", got)
					}
					return
				}
				if got == nil {
					t.Fatalf("got nil, want non-nil %#v", tc.want)
				}
				if len(got) != len(tc.want) {
					t.Fatalf("got %#v, want %#v", got, tc.want)
				}
				for i := range got {
					if got[i] != tc.want[i] {
						t.Fatalf("got %#v, want %#v", got, tc.want)
					}
				}
			})
		}
	})
}

func TestPinGuardSortedKeyHelpers(t *testing.T) {
	t.Run("sortedKeys preserves non-nil empty slice and order", func(t *testing.T) {
		if got := sortedKeys(nil); got == nil || len(got) != 0 {
			t.Fatalf("sortedKeys(nil) = %#v, want non-nil empty slice", got)
		}
		if got := sortedKeys(map[string]int64{}); got == nil || len(got) != 0 {
			t.Fatalf("sortedKeys(empty) = %#v, want non-nil empty slice", got)
		}
		got := sortedKeys(map[string]int64{"z.class": 1, "a.class": 2, "m.class": 3})
		want := []string{"a.class", "m.class", "z.class"}
		if len(got) != len(want) {
			t.Fatalf("got %v, want %v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("got %v, want %v", got, want)
			}
		}
	})

	t.Run("loadTaxonomy checks class aliases in sorted class-name order", func(t *testing.T) {
		raw := []byte(`{"taxonomy_version": "t", "actions": [
			{"name": "z.class", "trigger_class": "COMMIT", "consequential": true, "fail_open_allowed": false, "approver_role": null, "legacy_aliases": ["shared.alias"]},
			{"name": "a.class", "trigger_class": "COMMIT", "consequential": true, "fail_open_allowed": false, "approver_role": null, "legacy_aliases": ["shared.alias"]}
		]}`)
		// Sorted order visits "a.class" first, registering "shared.alias", so
		// "z.class" deterministically triggers the collision error every time.
		for range 20 {
			_, err := loadTaxonomy(raw)
			if err == nil {
				t.Fatal("expected duplicate alias collision error")
			}
			want := `legacy alias "shared.alias" on "z.class" collides with another name`
			if !strings.Contains(err.Error(), want) {
				t.Fatalf("got error %q, want substring %q", err.Error(), want)
			}
		}
	})
}
