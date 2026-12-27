// SPDX-License-Identifier: Apache-2.0

package receipt

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPinReceiptModuleSlotBehavior(t *testing.T) {
	t.Run("unknown kind returns exact error wording across ID, Module, and Styles", func(t *testing.T) {
		_, err := ID("bogus")
		require.EqualError(t, err, `receipt: no "bogus" receipt module`)

		_, err = Module("bogus")
		require.EqualError(t, err, `receipt: no "bogus" receipt module`)

		_, err = Styles("bogus")
		require.EqualError(t, err, `receipt: no "bogus" receipt module`)
	})

	t.Run("all Kinds return valid non-empty isolated copies", func(t *testing.T) {
		for _, kind := range Kinds {
			id, err := ID(kind)
			require.NoError(t, err)
			assert.NotEmpty(t, id)

			mod, err := Module(kind)
			require.NoError(t, err)
			assert.NotEmpty(t, mod.Code)
			assert.NotEmpty(t, mod.SHA256)
			assert.NotEmpty(t, mod.StyleSHA256)
			assert.NotEmpty(t, mod.Manifest)

			styles, err := Styles(kind)
			require.NoError(t, err)
			assert.Len(t, styles, len(mod.StyleSHA256))
		}
	})

	t.Run("empty script, nil script, and wrong-JSON-type manifest", func(t *testing.T) {
		orig := byKind[Unilateral]
		t.Cleanup(func() { byKind[Unilateral] = orig })

		empty := orig
		empty.Script = []byte{}
		byKind[Unilateral] = empty
		mod, err := Module(Unilateral)
		require.NoError(t, err)
		assert.NotNil(t, mod.Code)
		assert.Equal(t, []byte{}, mod.Code)

		nilScript := orig
		nilScript.Script = nil
		byKind[Unilateral] = nilScript
		mod, err = Module(Unilateral)
		require.NoError(t, err)
		assert.NotNil(t, mod.Code)
		assert.Equal(t, []byte{}, mod.Code)

		wrongType := orig
		wrongType.ManifestJSON = []byte(`[]`)
		byKind[Unilateral] = wrongType
		for _, call := range []func() error{
			func() error { _, err := ID(Unilateral); return err },
			func() error { _, err := Module(Unilateral); return err },
			func() error { _, err := Styles(Unilateral); return err },
		} {
			err := call()
			require.Error(t, err)
			assert.Contains(t, err.Error(), "receipt: the unilateral manifest:")
			assert.Contains(t, err.Error(), "of type moduleslot.manifest")
		}
	})
}
