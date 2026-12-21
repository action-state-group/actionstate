// SPDX-License-Identifier: BSD-3-Clause
package emitter

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestEmitPagesForBrowser is the Go half of ts/test/emitter-csp-browser.test.ts
// (capsule-viewer#946). That test cannot call Go, so it runs this one with
// CV_GO_PAGES_DIR set: the directory holds the runtime to emit with
// (runtime.js), the style hash list that goes with it (style-hashes.txt) and
// the pages to emit (<name>.in.json: {"bundle": ..., "bootstrap": "...", "pack": false}); each
// page is written beside its input as <name>.out.html, with the CSP the Go
// emitter builds from that list, for the browser to load and report any
// violation. Without the variable the test is skipped.
func TestEmitPagesForBrowser(t *testing.T) {
	dir := os.Getenv("CV_GO_PAGES_DIR")
	if dir == "" {
		t.Skip("CV_GO_PAGES_DIR is not set: this test is run by ts/test/emitter-csp-browser.test.ts")
	}
	runtime, err := os.ReadFile(filepath.Join(dir, "runtime.js"))
	require.NoError(t, err)
	hashes, err := os.ReadFile(filepath.Join(dir, "style-hashes.txt"))
	require.NoError(t, err)
	saved := runtimeStyleHashes
	runtimeStyleHashes = string(hashes)
	t.Cleanup(func() { runtimeStyleHashes = saved })

	inputs, err := filepath.Glob(filepath.Join(dir, "*.in.json"))
	require.NoError(t, err)
	require.NotEmpty(t, inputs)
	for _, input := range inputs {
		text, err := os.ReadFile(input)
		require.NoError(t, err)
		var page struct {
			Bundle    map[string]interface{} `json:"bundle"`
			Bootstrap string                 `json:"bootstrap"`
			Pack      bool                   `json:"pack"`
		}
		// UseNumber: the emitter's JCS serialization refuses a float64.
		decoder := json.NewDecoder(bytes.NewReader(text))
		decoder.UseNumber()
		require.NoError(t, decoder.Decode(&page))
		html, err := EmitEvidenceGraphHTMLWithOptions(page.Bundle, runtime, Options{Bootstrap: page.Bootstrap, Pack: page.Pack})
		require.NoError(t, err)
		out := strings.TrimSuffix(input, ".in.json") + ".out.html"
		require.NoError(t, os.WriteFile(out, []byte(html), 0o600))
	}
}
