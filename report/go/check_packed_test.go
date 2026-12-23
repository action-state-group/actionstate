// SPDX-License-Identifier: Apache-2.0

package report

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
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
