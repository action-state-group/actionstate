// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/deal/go/standardhistory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// deal verify reads the History card's own block (#4132): what disagrees with
// the card fails, and what nothing in the bundle confirms is named.
func TestDealVerifyReadsAV0CardBlock(t *testing.T) {
	dealFixture(t)
	now := clockAt(t, time.Date(2026, 10, 4, 18, 24, 0, 0, time.UTC))
	retailDeal(t)
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	*now = now.Add(2 * time.Minute)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	readsTheCardBlock(t, standardhistory.Derivation)
}

func TestDealVerifyReadsAV6CardBlock(t *testing.T) {
	h := bothAgreed(t)
	h.seller.act(t)
	at := time.Date(2026, 11, 1, 9, 30, 0, 0, time.UTC)
	clockAt(t, at)
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	clockAt(t, at.Add(time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	readsTheCardBlock(t, standardhistory.Derivation6)
}

func readsTheCardBlock(t *testing.T, derivation string) {
	t.Helper()
	{
		dir := t.TempDir()
		own := filepath.Join(dir, "own.json")
		dealRun(t, "standard-history", "card", "--derivation", derivation, "--out", own)
		shared := filepath.Join(dir, "shared.json")
		dealRun(t, "standard-history", "card", "--derivation", derivation, "--out", shared, "--shared")

		check := func(path string, change func(block map[string]any)) (map[string]any, map[string]any, error) {
			value := readBundle(t, path)
			if change != nil {
				change(shBlock(t, value))
				raw, err := json.Marshal(value)
				require.NoError(t, err)
				path = filepath.Join(dir, "changed.json")
				require.NoError(t, os.WriteFile(path, raw, 0o600))
			}
			out, err := invoke(t, "", "verify", "--bundle", path)
			var result map[string]any
			require.NoError(t, json.NewDecoder(strings.NewReader(out)).Decode(&result), out)
			for _, raw := range result["extensions"].([]any) {
				if entry := raw.(map[string]any); entry["kind"] == shExtension {
					return result, entry, err
				}
			}
			t.Fatalf("no card entry: %s", out)
			return nil, nil, nil
		}

		result, entry, err := check(own, nil)
		require.NoError(t, err, derivation)
		assert.Equal(t, "VALID", result["verdict"], derivation)
		assert.Equal(t, "uninterpreted", entry["status"], derivation)
		assert.Contains(t, result["say"], "Checked on the History card: its checkpoint is the one it names")
		assert.Contains(t, result["say"], "the counts add up from the deal entries in this copy.")
		assert.Contains(t, result["say"], "Only the holder states: that those deal entries match their records; when their records began")
		assert.NotContains(t, result["say"], shExtension)

		result, _, err = check(shared, nil)
		require.NoError(t, err, derivation)
		assert.Contains(t, result["say"], "Not checked: the counts against the deals behind them")

		for finding, change := range map[string]func(map[string]any){
			"card_anchor_mismatch":          func(b map[string]any) { b["as_of"].(map[string]any)["anchor"] = strings.Repeat("0", 64) },
			"card_block_window_from_policy": func(b map[string]any) { b["policy"].(map[string]any)["digest"] = strings.Repeat("0", 64) },
			"card_block_counts_recompute":   func(b map[string]any) { b["deals"] = []any{} },
		} {
			result, entry, err = check(own, change)
			require.Error(t, err, finding)
			assert.Equal(t, "INVALID", result["verdict"], finding)
			assert.Equal(t, "fail", entry["status"], finding)
			assert.Equal(t, []any{finding}, entry["findings"], derivation)
		}

		result, _, err = check(own, func(b map[string]any) {
			delete(b, "as_of")
			b["deals"] = []any{}
		})
		require.NoError(t, err)
		assert.NotContains(t, result["say"], "the counts add up")
		assert.Contains(t, result["say"], "Not checked: the counts against the deal entries in this copy")

		result, _, err = check(own, func(b map[string]any) { b["added"] = true })
		require.NoError(t, err)
		assert.Contains(t, result["say"], "Not read: added.")

		// A count changed on the card itself: the file no longer matches its seal.
		value := readBundle(t, own)
		disclosed := value["disclosures"].(map[string]any)[value["root"].(string)].(map[string]any)
		disclosed["agent_input"].(map[string]any)["deals"] = 99
		raw, err := json.Marshal(value)
		require.NoError(t, err)
		path := filepath.Join(dir, "count.json")
		require.NoError(t, os.WriteFile(path, raw, 0o600))
		out, err := invoke(t, "", "verify", "--bundle", path)
		require.Error(t, err, out)
		require.NoError(t, json.NewDecoder(strings.NewReader(out)).Decode(&result), out)
		assert.Equal(t, "INVALID", result["verdict"])
	}
}

// A card the released program made (actionstate v0.51.0, no witness, no
// deal): its result stays VALID, and say names what was and was not checked.
func TestDealVerifyReadsAReleasedCard(t *testing.T) {
	dealFixture(t)
	out, err := invoke(t, "", "verify", "--bundle", filepath.Join("testdata", "card-v0.51.0.json"))
	require.NoError(t, err, out)
	var result map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &result), out)
	assert.Equal(t, "VALID", result["verdict"])
	assert.Contains(t, result["say"], "Checked on the History card: its checkpoint is the one it names and was signed by the key that signed this file")
	assert.Contains(t, result["say"], "Only the holder states: ")
	assert.Contains(t, result["say"], "when their records began")
	assert.NotContains(t, result["say"], shExtension)
}

// The repository's signed cards, written by other producers and without a
// checkpoint: a true card never reads "fail".
func TestDealVerifyNeverFailsATrueCard(t *testing.T) {
	dealFixture(t)
	dir := filepath.Join("..", "..", "..", "..", "report", "viewer", "tests", "testdata", "standard-history")
	paths, err := filepath.Glob(filepath.Join(dir, "*.bundle.json"))
	require.NoError(t, err)
	require.NotEmpty(t, paths)
	for _, path := range paths {
		if strings.HasPrefix(filepath.Base(path), "neg-") {
			continue
		}
		out, _ := invoke(t, "", "verify", "--bundle", path)
		var result map[string]any
		require.NoError(t, json.NewDecoder(strings.NewReader(out)).Decode(&result), out)
		assert.Equal(t, "VALID", result["verdict"], "%s: %s", filepath.Base(path), out)
	}
}
