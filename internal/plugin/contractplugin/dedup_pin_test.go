package contractplugin

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPinContractAndMapSharedValidationErrors(t *testing.T) {
	dir := t.TempDir()
	missingInput := filepath.Join(dir, "missing.json")
	badJSON := filepath.Join(dir, "bad.json")
	require.NoError(t, os.WriteFile(badJSON, []byte("{not-json"), 0o600))
	missingSchema := filepath.Join(dir, "missing-schema.json")
	discoverPath := writeDiscoverEffects(t, []effectBoundary{})

	t.Run("missing input file", func(t *testing.T) {
		_, errC := invoke(t, "", "contract", "validate", missingInput, "--schema", testSchema)
		_, errM := invoke(t, "", "map", missingInput, "--schema", testSchema, "--discover", discoverPath)
		require.Error(t, errC)
		require.Error(t, errM)
		assert.Equal(t, cli.ExitCode(errC), cli.ExitCode(errM))
		assert.Equal(t, errC.Error(), errM.Error())
	})

	t.Run("malformed JSON input", func(t *testing.T) {
		_, errC := invoke(t, "", "contract", "validate", badJSON, "--schema", testSchema)
		_, errM := invoke(t, "", "map", badJSON, "--schema", testSchema, "--discover", discoverPath)
		require.Error(t, errC)
		require.Error(t, errM)
		assert.Equal(t, 2, cli.ExitCode(errC))
		assert.Equal(t, 2, cli.ExitCode(errM))
		assert.Contains(t, errC.Error(), "malformed JSON in "+badJSON)
		assert.Equal(t, errC.Error(), errM.Error())
	})

	t.Run("missing schema file", func(t *testing.T) {
		_, errC := invoke(t, "", "contract", "validate", dogfoodChangeControlFixture, "--schema", missingSchema)
		_, errM := invoke(t, "", "map", dogfoodChangeControlFixture, "--schema", missingSchema, "--discover", discoverPath)
		require.Error(t, errC)
		require.Error(t, errM)
		assert.Equal(t, cli.ExitCode(errC), cli.ExitCode(errM))
		assert.Equal(t, errC.Error(), errM.Error())
	})

	t.Run("invalid contract fails with ErrSchemaInvalid", func(t *testing.T) {
		badContract := "testdata/contract/negative/malformed-clause.json"
		_, errC := invoke(t, "", "contract", "validate", badContract, "--schema", testSchema)
		_, errM := invoke(t, "", "map", badContract, "--schema", testSchema, "--discover", discoverPath)
		require.ErrorIs(t, errC, ErrSchemaInvalid)
		require.ErrorIs(t, errM, ErrSchemaInvalid)
		assert.Equal(t, 1, cli.ExitCode(errC))
		assert.Equal(t, 1, cli.ExitCode(errM))
	})
}
