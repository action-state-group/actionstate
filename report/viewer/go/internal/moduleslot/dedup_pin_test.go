// SPDX-License-Identifier: Apache-2.0

package moduleslot

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPinModuleSlotEmptyNilScriptAndWrongManifestType(t *testing.T) {
	validManifest := []byte(`{"id":"sample/v0","executable":{"script_sha256":"abc","style_sha256":["def"]}}`)

	t.Run("empty script yields empty non-nil Code", func(t *testing.T) {
		a := Asset{Name: "sample", Script: []byte{}, ManifestJSON: validManifest}
		mod, err := a.Module()
		require.NoError(t, err)
		assert.NotNil(t, mod.Code)
		assert.Equal(t, []byte{}, mod.Code)
	})

	t.Run("nil script yields empty non-nil Code", func(t *testing.T) {
		a := Asset{Name: "sample", Script: nil, ManifestJSON: validManifest}
		mod, err := a.Module()
		require.NoError(t, err)
		assert.NotNil(t, mod.Code)
		assert.Equal(t, []byte{}, mod.Code)
	})

	t.Run("wrong JSON type manifest names moduleslot.manifest", func(t *testing.T) {
		a := Asset{Name: "sample", ManifestJSON: []byte(`[]`)}
		_, err := a.ID()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "sample: the manifest:")
		assert.Contains(t, err.Error(), "of type moduleslot.manifest")

		_, err = a.Module()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "sample: the manifest:")
		assert.Contains(t, err.Error(), "of type moduleslot.manifest")

		labeled := Asset{Name: "receipt", ManifestLabel: "the unilateral manifest", ManifestJSON: []byte(`[]`)}
		_, err = labeled.ID()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "receipt: the unilateral manifest:")
		assert.Contains(t, err.Error(), "of type moduleslot.manifest")
	})
}
