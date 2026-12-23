// SPDX-License-Identifier: Apache-2.0

package report

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
	"encoding/json"
	"io"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/report/viewer/go/emitter"
	"github.com/action-state-group/actionstate/report/viewer/go/pageruntime"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The page check takes a packed page (the viewer's Pack) as it takes a plain
// one, and only its exact data type: any other script is still refused.
func TestCheckPageTakesAPackedPage(t *testing.T) {
	bundle, err := embeddedBundle(builtPage(t).HTML)
	require.NoError(t, err)
	built, err := emitter.BuildOfflineHTML(bundle, pageruntime.IIFE, emitter.OfflineOptions{Audience: "*", CoreRuntimeSHA256: pageruntime.SHA256, Pack: true})
	require.NoError(t, err)
	page := built
	require.Contains(t, page, `<script type="`+packedDataType+`">`)
	require.NoError(t, checkPage(page, nil))
	read, err := embeddedBundle([]byte(built))
	require.NoError(t, err)
	assert.Equal(t, bundle["root"], read["root"])

	other := strings.Replace(page, `type="`+packedDataType+`"`, `type="text/x-other"`, 1)
	require.NotEqual(t, page, other)
	require.ErrorIs(t, checkPage(other, nil), ErrRefused)
}

// A sealed packed page: untouched it matches its seal, and a damaged record
// signature inside the packed bundle is INVALID evidence with no seal.
func TestCheckPageJudgesAPackedPage(t *testing.T) {
	bundle, err := embeddedBundle(builtPage(t).HTML)
	require.NoError(t, err)
	built, err := emitter.BuildOfflineHTML(bundle, pageruntime.IIFE, emitter.OfflineOptions{Audience: "*", CoreRuntimeSHA256: pageruntime.SHA256, Pack: true})
	require.NoError(t, err)
	page := []byte(built)
	book := newBook(t)
	_, err = SealPage(t.Context(), book, page)
	require.NoError(t, err)
	check, err := CheckPage(t.Context(), book, page)
	require.NoError(t, err)
	assert.Equal(t, PageMatch, check.Outcome)
	assert.Equal(t, "VALID", check.Verdict)

	sig := bundle["records"].([]interface{})[0].(map[string]interface{})["signature"].(string)
	flipped := sig[:len(sig)-1] + map[bool]string{true: "1", false: "0"}[sig[len(sig)-1] == '0']
	check, err = CheckPage(t.Context(), book, editBundle(t, page, sig, flipped))
	require.NoError(t, err)
	assert.Equal(t, "INVALID", check.Verdict)
	assert.Equal(t, PageNoSeal, check.Outcome)
}

// dataElement is a page's bundle element, plain or packed: its content is
// group 2.
var dataElement = regexp.MustCompile(`(?s)(<script type="(application/json|application/x-aac-bundle-deflate)">)(.*?)</script>`)

// editBundle returns page with the first old in the bundle it embeds replaced
// by replacement, the element written back in the form the page had it.
func editBundle(t *testing.T, page []byte, old, replacement string) []byte {
	t.Helper()
	m := dataElement.FindSubmatchIndex(page)
	require.NotNil(t, m, "the page carries its bundle in a data element")
	content, packed := page[m[6]:m[7]], string(page[m[4]:m[5]]) == packedDataType
	if packed {
		raw, err := base64.StdEncoding.DecodeString(string(content))
		require.NoError(t, err)
		content, err = io.ReadAll(flate.NewReader(bytes.NewReader(raw)))
		require.NoError(t, err)
	}
	require.Contains(t, string(content), old)
	content = []byte(strings.Replace(string(content), old, replacement, 1))
	if packed {
		var out bytes.Buffer
		w, err := flate.NewWriter(&out, flate.BestCompression)
		require.NoError(t, err)
		_, err = w.Write(content)
		require.NoError(t, err)
		require.NoError(t, w.Close())
		content = []byte(base64.StdEncoding.EncodeToString(out.Bytes()))
	}
	return slices.Concat(page[:m[6]], content, page[m[7]:])
}

// A bundle over the packed page's bound is written plain, not refused.
func TestPackableStopsAtTheBound(t *testing.T) {
	bundle := map[string]interface{}{"payload": "xxxx"}
	raw, err := json.Marshal(bundle)
	require.NoError(t, err)
	assert.True(t, packable(bundle, len(raw)))
	assert.False(t, packable(bundle, len(raw)-1))
}
