// SPDX-License-Identifier: Apache-2.0

package receipt

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/report/viewer/go/emitter"
)

// TestGeneratedFilesAreCurrent holds the files to the writer, not the package's
// answers to the files. This holds the answers: the bytes returned are the
// files', unre-serialised (actionstate#3962). The writer's bytes themselves are
// pinned from fixed inputs in internal/writer. Nothing of a live file is
// written here, so a wording or manifest edit changes nothing.
func TestPackageReturnsTheFilesBytes(t *testing.T) {
	read := func(name string) []byte {
		b, err := os.ReadFile(name)
		require.NoError(t, err)
		return b
	}
	styleFiles := [][]byte{read("kit.css"), read("kit-dark.css"), read("receipt-page.css")}
	for _, kind := range []string{"unilateral", "seller", "bilateral", "deal", "provider"} {
		m, err := Module(kind)
		require.NoError(t, err, kind)
		assert.Equal(t, string(read("receipt_"+kind+".js")), string(m.Code), kind)
		assert.Equal(t, string(read("manifest-"+kind+".json")), string(m.Manifest), kind)
		assert.Equal(t, sum(m.Code), m.SHA256, kind)
		assert.Equal(t, []string{sum(styleFiles[0]), sum(styleFiles[1]), sum(styleFiles[2])}, m.StyleSHA256, kind)

		styles, err := Styles(kind)
		require.NoError(t, err, kind)
		assert.Equal(t, styleFiles, styles, kind)
	}

	// Kinds are exact: no case folding or trimming, and a refusal returns no
	// partial value.
	for _, kind := range []string{"Deal", "deal ", "receipt_deal"} {
		want := `receipt: no "` + kind + `" receipt module`
		id, err := ID(kind)
		assert.EqualError(t, err, want)
		assert.Empty(t, id)
		m, err := Module(kind)
		assert.EqualError(t, err, want)
		assert.Equal(t, emitter.Module{}, m)
		styles, err := Styles(kind)
		assert.EqualError(t, err, want)
		assert.Nil(t, styles)
	}
}
