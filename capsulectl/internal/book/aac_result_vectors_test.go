// SPDX-License-Identifier: Apache-2.0

package book

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/agent-action-capsule/go/evidenceresult"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// capsulectl (the book and the deal plugins, whose gate is capsule-cli resultplugin.CheckResult over
// evidenceresult) reads every Result through agent-action-capsule's evidenceresult at the version
// go.mod pins. This runs that version over the Result vectors of agent-action-capsule's default
// branch head (AAC_DIR, a checkout: ci.yml's aac-vectors job sets it), so a head vector the pinned
// version reads differently shows red here before a bump finds it (evidencebook#1295). Every
// pos- vector must pass Check and every neg- vector must be refused. Without AAC_DIR the test
// skips, which is why ci.yml and scripts/pre-push.sh also check that it ran.
func TestAACHeadResultVectors(t *testing.T) {
	aac := os.Getenv("AAC_DIR")
	if aac == "" {
		t.Skip("AAC_DIR is not set: ci.yml's aac-vectors job runs this against agent-action-capsule's head")
	}
	dir := filepath.Join(aac, "vectors", "evidence-result")
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	positives, negatives := 0, 0
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".json") || strings.HasSuffix(name, ".records.json") {
			continue
		}
		base := strings.TrimSuffix(name, ".json")
		raw, err := os.ReadFile(filepath.Join(dir, name))
		require.NoError(t, err)
		doc, err := evidenceresult.Decode(raw)
		var records []map[string]interface{}
		rawRecords, rerr := os.ReadFile(filepath.Join(dir, base+".records.json"))
		if rerr == nil {
			records, rerr = evidenceresult.DecodeRecords(rawRecords)
			require.NoError(t, rerr, base)
		} else {
			// Only an absent sidecar is no records: an unreadable one would make a negative fail
			// for the wrong reason.
			require.ErrorIs(t, rerr, os.ErrNotExist, base)
		}
		if err == nil {
			_, err = evidenceresult.Check(doc, records)
		}
		switch {
		case strings.HasPrefix(base, "pos-"):
			positives++
			assert.NoError(t, err, "%s: the pinned evidenceresult refuses an AAC head positive", base)
		case strings.HasPrefix(base, "neg-"):
			negatives++
			assert.Error(t, err, "%s: the pinned evidenceresult accepts an AAC head negative", base)
		default:
			t.Errorf("%s is neither pos- nor neg-", base)
		}
	}
	require.NotZero(t, positives)
	require.NotZero(t, negatives)
	t.Logf("%d positives and %d negatives of agent-action-capsule's head", positives, negatives)
}
