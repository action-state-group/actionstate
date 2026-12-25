// SPDX-License-Identifier: Apache-2.0

package report

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func FuzzDecodePresentation(f *testing.F) {
	seeds := []string{
		`{"producer_display_name":"Demo Co","logo_data_url":"data:image/png;base64,AAAA","title":"Report"}`,
		`{"title":"Only"}`,
		`{}`,
		`{"logo_data_url":"https://evil.example/x.png"}`,
		`{"extra":1}`,
		`{"Title":"Case"}`,
		`{"title":"a","title":"b"}`,
		`{} {}`,
		`null`,
		"\xff\xfe",
	}
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		p1, err1 := DecodePresentation(raw)
		p2, err2 := DecodePresentation(raw)
		if (err1 == nil) != (err2 == nil) {
			t.Fatalf("nondeterministic DecodePresentation error: %v vs %v", err1, err2)
		}
		if err1 != nil {
			if !errors.Is(err1, ErrRefused) {
				t.Fatalf("DecodePresentation returned non-ErrRefused error: %v", err1)
			}
			return
		}
		if p1 != p2 || p1 == (Presentation{}) {
			t.Fatalf("invalid or nondeterministic Presentation: %+v vs %+v", p1, p2)
		}
		if p1.LogoDataURL != "" && !strings.HasPrefix(p1.LogoDataURL, "data:image/") {
			t.Fatalf("accepted non-data:image/ LogoDataURL: %q", p1.LogoDataURL)
		}
		b, err := json.Marshal(p1)
		if err != nil {
			t.Fatalf("Marshal Presentation failed: %v", err)
		}
		rt, err := DecodePresentation(b)
		if err != nil || rt != p1 {
			t.Fatalf("round-trip mismatch: err=%v %+v vs %+v", err, rt, p1)
		}
	})
}
