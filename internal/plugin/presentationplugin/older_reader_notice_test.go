package presentationplugin

import (
	"encoding/base64"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const newerFormatNotice = "Readers older than capsulectl v0.1.27 or actionstate v0.47.0 will call this file invalid. It is not: they need to update."

func TestOlderReaderNoticeAsksEveryBundleInside(t *testing.T) {
	stated := func(leaf string) map[string]any {
		return map[string]any{"completeness_certificate": map[string]any{"leaf": leaf}}
	}
	inside := func(leaf string) map[string]any {
		raw, err := json.Marshal(stated(leaf))
		require.NoError(t, err)
		b := stated("cll-02")
		b["extensions"] = map[string]any{"deals": []any{base64.StdEncoding.EncodeToString(raw)}}
		return b
	}
	assert.Equal(t, newerFormatNotice, olderReaderNotice(stated("mmr-profile-01")))
	assert.Equal(t, newerFormatNotice, olderReaderNotice(inside("mmr-profile-01")))
	assert.Empty(t, olderReaderNotice(inside("cll-02")))
}

func TestPresentationBuildWarnsAboutOlderReaders(t *testing.T) {
	for bundle, want := range map[string]bool{presentationBuildBundle: false, "../../../report/go/testdata/derived-report/bundle.json": true} {
		out, err := invoke(t, "", "presentation", "build", "--bundle", bundle, "--out", filepath.Join(t.TempDir(), "page.html"))
		require.NoError(t, err, out)
		times := map[bool]int{true: 2}[want] // on stderr and in the result
		assert.Equal(t, times, strings.Count(out, newerFormatNotice), bundle)
	}
}
