// SPDX-License-Identifier: BSD-3-Clause
package emitter

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
	"encoding/json"
	"errors"
	"testing"
)

func FuzzExtractBundle(f *testing.F) {
	var deflated bytes.Buffer
	if w, err := flate.NewWriter(&deflated, flate.DefaultCompression); err == nil {
		_, _ = w.Write([]byte(`{"ok":true}`))
		_ = w.Close()
	}
	packedB64 := base64.StdEncoding.EncodeToString(deflated.Bytes())

	seeds := []string{
		`<!doctype html><html><body><script type="application/json">{"n":9007199254740993}</script><script>` + bundleLoaderBody + `</script></body></html>`,
		`<!doctype html><html><body><script type="application/x-aac-bundle-deflate">` + packedB64 + `</script><script>` + packedLoaderBody + `</script></body></html>`,
		`<!doctype html><script>` + legacyPrefix + `{};</script>`,
		`<!doctype html><template><script type="application/json">{}</script><script>` + bundleLoaderBody + `</script></template>`,
		`<script type="application/json">{}</script><script>` + bundleLoaderBody + `</script>`,
		`<!doctype html><html></html>`,
		``,
	}
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, page []byte) {
		b1, err1 := ExtractBundle(page)
		b2, err2 := ExtractBundle(page)
		if (err1 == nil) != (err2 == nil) {
			t.Fatalf("nondeterministic ExtractBundle error: %v vs %v", err1, err2)
		}
		if err1 != nil {
			if !errors.Is(err1, ErrNoBundle) {
				t.Fatalf("ExtractBundle returned non-ErrNoBundle error: %v", err1)
			}
			return
		}
		if !bytes.Equal(b1, b2) {
			t.Fatalf("nondeterministic ExtractBundle bytes")
		}
		if !json.Valid(b1) {
			t.Fatalf("ExtractBundle returned invalid JSON: %q", b1)
		}
	})
}
