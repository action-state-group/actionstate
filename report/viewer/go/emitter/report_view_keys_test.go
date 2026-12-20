package emitter

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUnreadReportViewKeysNamesMisspellings(t *testing.T) {
	entries := map[string]string{
		"calendar.activty.other": "x",
		"calendar.activity.one":  "x",
		"lane..title":            "x",
		"lane.routed.titel":      "x",
		"lane.routed.title":      "x",
		"groups.anything":        "x",
	}
	require.Equal(t,
		[]string{"calendar.activty.other", "lane..title", "lane.routed.titel"},
		UnreadReportViewKeys(entries))
	require.Empty(t, UnreadReportViewKeys(map[string]string{"groups.anything": "x"}))
}

func TestUnreadReportViewKeysAcceptsTheDefaultPacks(t *testing.T) {
	packs, err := filepath.Glob("../../ts/src/wording/*.en.json")
	require.NoError(t, err)
	require.NotEmpty(t, packs)
	seen := 0
	for _, path := range packs {
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		var pack struct {
			Entries map[string]string `json:"entries"`
		}
		require.NoError(t, json.Unmarshal(raw, &pack), path)
		require.Empty(t, UnreadReportViewKeys(pack.Entries), path)
		for key := range pack.Entries {
			if len(key) > 9 && key[:9] == "calendar." {
				seen++
			}
		}
	}
	require.NotZero(t, seen, "the default packs carry calendar.* keys")
}

// laneTitleKey copies chartspec's view id form (private there); this keeps
// the two from drifting.
func TestLaneTitleKeyUsesChartspecViewIDForm(t *testing.T) {
	src, err := os.ReadFile("../chartspec/view.go")
	require.NoError(t, err)
	require.Contains(t, string(src), "var viewID = regexp.MustCompile(`\\A"+viewIDForm+"\\z`)")
	for id, want := range map[string]bool{
		"judgment": true, "a": true, "a_1": true, "": false, "A": false,
		"1a": false, "a-b": false, "a.b": false,
		strings.Repeat("a", 32): true, strings.Repeat("a", 33): false,
	} {
		require.Equal(t, want, laneTitleKey.MatchString("lane."+id+".title"), "id %q", id)
	}
}

func TestReportViewKeysFileIsSortedAndUnique(t *testing.T) {
	var file struct {
		Keys []string `json:"keys"`
	}
	require.NoError(t, json.Unmarshal(reportViewKeysJSON, &file))
	for i := 1; i < len(file.Keys); i++ {
		require.Less(t, file.Keys[i-1], file.Keys[i])
	}
}
