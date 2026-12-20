package book

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func packWith(keys ...string) string {
	entries := map[string]string{}
	for _, key := range keys {
		entries[key] = "{n} sessions"
	}
	pack, _ := json.Marshal(map[string]any{"wording_pack_version": "aac.wording-pack/v0", "id": "x", "locale": "en", "entries": entries})
	return string(pack)
}

// `report check-wording` and `report build --wording` refuse a calendar.* or
// lane.* key the report views do not read, with the same words, and accept the
// keys they read and keys of other namespaces (evidencebook#1821).
func TestWordingKeysTheViewsDoNotRead(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	bundlePath := filepath.Join(presentationDir, "4-monthly-outcome", "bundle.json")
	prefix := `--wording: the pack carries keys the report views do not read (check the spelling): `
	for name, tc := range map[string]struct {
		keys []string
		want string // the named keys; empty: accepted
	}{
		"a misspelled calendar key":    {[]string{"calendar.activty.other"}, `"calendar.activty.other"`},
		"a month that does not exist":  {[]string{"calendar.month.13"}, `"calendar.month.13"`},
		"a misspelled lane title":      {[]string{"lane.routed.titel"}, `"lane.routed.titel"`},
		"an empty lane id":             {[]string{"lane..title"}, `"lane..title"`},
		"a lane id with a digit first": {[]string{"lane.1bad.title"}, `"lane.1bad.title"`},
		"a 33-character lane id":       {[]string{"lane." + strings.Repeat("a", 33) + ".title"}, `"lane.` + strings.Repeat("a", 33) + `.title"`},
		"every key named, sorted":      {[]string{"lane.routed.titel", "calendar.activty.other", "calendar.activity.other"}, `"calendar.activty.other", "lane.routed.titel"`},
		"keys the views read":          {[]string{"calendar.activity.one", "calendar.activity.other", "calendar.month.12", "lane.routed.title", "lane." + strings.Repeat("a", 32) + ".title"}, ""},
		"another namespace":            {[]string{"page.title"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			pack, digest := wordingFixture(t, packWith(tc.keys...))
			args := []string{"--wording", pack, "--wording-digest", digest}
			_, _, check := invokeSplit(t, append([]string{"report", "check-wording"}, args...)...)
			_, _, build := runReportBuild(t, bundlePath, append([]string{"--card", "outcome"}, args...)...)
			if tc.want == "" {
				require.NoError(t, check)
				require.NoError(t, build)
				return
			}
			require.ErrorIs(t, check, cli.ErrInput)
			require.ErrorIs(t, build, cli.ErrInput)
			assert.Contains(t, check.Error(), prefix+tc.want)
			assert.Equal(t, build.Error(), check.Error())
			assert.NotContains(t, check.Error(), "wording wording")
		})
	}
}

// Every calendar.* and lane.* key the committed packs declare is one the
// views read, through both commands.
func TestWordingKeysOfTheCommittedPacksAreRead(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	found := map[string]bool{}
	var walk func(any)
	walk = func(value any) {
		switch v := value.(type) {
		case map[string]any:
			for key, member := range v {
				if strings.HasPrefix(key, "calendar.") || strings.HasPrefix(key, "lane.") {
					found[key] = true
				}
				walk(member)
			}
		case []any:
			for _, member := range v {
				walk(member)
			}
		}
	}
	files, err := filepath.Glob("../../../../packs/*/compiled/*.json")
	require.NoError(t, err)
	for _, file := range files {
		if name := filepath.Base(file); name == "presentation.json" || name == "wording.en.json" {
			var value any
			require.NoError(t, json.Unmarshal(mustRead(t, file), &value), file)
			walk(value)
		}
	}
	require.Contains(t, found, "calendar.activity.other")
	require.Contains(t, found, "lane.routed.title")
	keys := make([]string, 0, len(found))
	for key := range found {
		keys = append(keys, key)
	}
	pack, digest := wordingFixture(t, packWith(keys...))
	_, _, err = invokeSplit(t, "report", "check-wording", "--wording", pack, "--wording-digest", digest)
	require.NoError(t, err)
	_, _, err = runReportBuild(t, filepath.Join(presentationDir, "4-monthly-outcome", "bundle.json"), "--card", "outcome", "--wording", pack, "--wording-digest", digest)
	require.NoError(t, err)
}
