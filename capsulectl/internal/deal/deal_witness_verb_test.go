package deal

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// `deal witness` prints the default witness this build uses, from the same
// constants `deal init` writes into a new profile, and needs no profile
// (evidencebook#1243).
func TestDealWitnessPrintsTheDefaultWitnessDealInitWrites(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	out, err := invoke(t, "", "deal", "witness")
	require.NoError(t, err, out)
	var got map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &got), out)
	assert.Equal(t, DealDefaultWitness, got["witness_endpoint"])
	assert.Equal(t, DealDefaultWitnessKey, got["witness_public_key"])
	assert.Contains(t, got["note"], "default witness this build uses")
	assert.NotContains(t, got, "witness_seed", "a public key only")

	out, err = invoke(t, "", "deal", "init", "--profile", "w", "--dir", filepath.Join(t.TempDir(), "w"))
	require.NoError(t, err, out)
	p, err := cli.LoadProfile("w")
	require.NoError(t, err)
	assert.Equal(t, got["witness_endpoint"], p.Checkpoint.Endpoint, "what the verb prints is what deal init writes")
	assert.Equal(t, got["witness_public_key"], p.Checkpoint.PublicKey)

	_, err = invoke(t, "", "deal", "witness", "extra")
	assert.Error(t, err, "it takes no argument")
}

func TestDealWitnessIsListedInThePluginMetadata(t *testing.T) {
	assert.Contains(t, DealMetadata.Subcommands, "witness")
}
