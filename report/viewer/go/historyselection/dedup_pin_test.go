// SPDX-License-Identifier: Apache-2.0

package historyselection

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPinHistorySelectionModuleSlotEdgeCases(t *testing.T) {
	orig := asset
	t.Cleanup(func() { asset = orig })

	t.Run("empty script yields empty non-nil Code", func(t *testing.T) {
		a := orig
		a.Script = []byte{}
		asset = a
		mod, err := Module()
		require.NoError(t, err)
		assert.NotNil(t, mod.Code)
		assert.Equal(t, []byte{}, mod.Code)
	})

	t.Run("nil script yields empty non-nil Code", func(t *testing.T) {
		a := orig
		a.Script = nil
		asset = a
		mod, err := Module()
		require.NoError(t, err)
		assert.NotNil(t, mod.Code)
		assert.Equal(t, []byte{}, mod.Code)
	})

	t.Run("wrong JSON type manifest names moduleslot.manifest", func(t *testing.T) {
		a := orig
		a.ManifestJSON = []byte(`[]`)
		asset = a
		_, err := ID()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "historyselection: the manifest:")
		assert.Contains(t, err.Error(), "of type moduleslot.manifest")

		_, err = Module()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "historyselection: the manifest:")
		assert.Contains(t, err.Error(), "of type moduleslot.manifest")
	})
}
