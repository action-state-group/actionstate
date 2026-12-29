// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The embedded packs are packs/' compiled files. EB_WRITE_PACKS=1 copies them.
func TestEmbeddedRulesPacksAreThePublishedOnes(t *testing.T) {
	for name, held := range embeddedPacks {
		want, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "packs", "admission-"+name, "compiled", "pack-definition.json"))
		require.NoError(t, err)
		if os.Getenv("EB_WRITE_PACKS") == "1" {
			require.NoError(t, os.WriteFile(filepath.Join("assets", "packs", "admission-"+name+".json"), want, 0o644))
			continue
		}
		assert.Equal(t, string(want), string(held), "%s: run EB_WRITE_PACKS=1 go test -run TestEmbeddedRulesPacks ./internal/deal", name)
	}
}

func TestPackGetSavesTheCheckedPackAndApprovesNothing(t *testing.T) {
	newV1Side(t)
	before := len(checkLogCapsules(t))
	for name, id := range map[string]string{"retail": "asg/admission_retail/1.0.0", "business": "asg/admission_business/1.0.0"} {
		path := filepath.Join(t.TempDir(), "d", name+".json")
		out := dealRun(t, "pack", "get", name, "--out", path)
		assert.Equal(t, id, out["pack_id"])
		assert.Equal(t, path, out["path"])
		assert.Equal(t, "Rules pack: "+id+". This is the pack this program was released with.", out["rules_pack"])
		assert.Equal(t, "Saved to "+path+".", out["saved"])
		assert.Equal(t, "This command approves nothing. To approve this pack, run: capsulectl deal pack approve --pack '"+path+"'", out["next"])
		assert.NotEmpty(t, out["card"])
		held, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, string(embeddedPacks[name]), string(held))
		// The saved file is the one approve takes, and a second get keeps it.
		assert.Equal(t, out["card"], dealRun(t, "pack", "approve", "--pack", path, "--show-card")["card"])
		dealRun(t, "pack", "get", name, "--out", path)
	}
	assert.Equal(t, before, len(checkLogCapsules(t)), "nothing sealed")
}

func TestPackGetKeepsAnotherFileAndRefusesAnUnknownName(t *testing.T) {
	newV1Side(t)
	path := filepath.Join(t.TempDir(), "p.json")
	require.NoError(t, os.WriteFile(path, []byte("mine"), 0o644))
	assert.ErrorContains(t, dealRunErr(t, "pack", "get", "business", "--out", path),
		"A different file is already at "+path+". Nothing was written. Choose another place with --out.")
	held, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "mine", string(held))
	assert.ErrorContains(t, dealRunErr(t, "pack", "get", "seller", "--out", path), "retail or business")
}

func TestPackGetDefaultsToTheInstallersPlace(t *testing.T) {
	newV1Side(t)
	t.Setenv("HOME", t.TempDir())
	out := dealRun(t, "pack", "get", "business")
	assert.Equal(t, filepath.Join(os.Getenv("HOME"), ".local", "share", "capsule-deal", "admission-business.json"), out["path"])
}

func TestPackGetRefusesADirectoryNameAndQuotesThePath(t *testing.T) {
	newV1Side(t)
	dir := filepath.Join(t.TempDir(), "new")
	assert.ErrorContains(t, dealRunErr(t, "pack", "get", "retail", "--out", dir+"/"), "not a directory")
	assert.ErrorContains(t, dealRunErr(t, "pack", "get", "retail", "--out", dir+"/."), "not a directory")
	assert.NoDirExists(t, dir)
	path := filepath.Join(t.TempDir(), "my packs", "r.json")
	out := dealRun(t, "pack", "get", "retail", "--out", path)
	assert.Equal(t, "This command approves nothing. To approve this pack, run: capsulectl deal pack approve --pack '"+path+"'", out["next"])
	assert.Equal(t, `'it'\''s'`, shellWord("it's"))
	assert.Equal(t, `'=ls'`, shellWord("=ls"))
}
