package book

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Each plugin binary answers the handshake with the name its launcher's
// filename carries, and names its commands as an operator reaches them,
// `capsulectl deal history`, never by the launcher's own name.
func TestThePluginBinariesNameThemselves(t *testing.T) {
	for _, tc := range []struct {
		meta    cli.PluginMetadata
		cmds    []string
		command string
	}{
		{BookMetadata, []string{"close"}, "capsulectl book close"},
	} {
		var root = cli.NewPluginCommand(tc.meta, BookCommands()...)
		var out bytes.Buffer
		root.SetOut(&out)
		root.SetArgs([]string{"cli-plugin-metadata"})
		require.NoError(t, root.Execute())
		var meta map[string]any
		require.NoError(t, json.Unmarshal(out.Bytes(), &meta))
		assert.Equal(t, tc.meta.Name, meta["name"], "the launcher is capsulectl-%s", tc.meta.Name)
		assert.Equal(t, "cli-plugin/v1", meta["plugin_api"])

		found, _, err := root.Find(tc.cmds)
		require.NoError(t, err)
		assert.Equal(t, tc.command, found.CommandPath())
	}
}

// `capsulectl book --help` lists the record verb with the rows it puts in a
// book; the re-grade's rater is whoever the user designates, so the line calls
// it a blind re-grade and never a human one (evidencebook#1315).
func TestBookHelpNamesTheRecordVerbsReGradeBlind(t *testing.T) {
	root := cli.NewPluginCommand(BookMetadata, append(BookCommands(), BookAliases()...)...)
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetArgs([]string{"--help"})
	require.NoError(t, root.Execute())

	var line string
	for _, l := range strings.Split(out.String(), "\n") {
		if f := strings.Fields(l); len(f) > 0 && f[0] == "record" {
			line = l
			break
		}
	}
	require.NotEmpty(t, line, "the help lists the record verb:\n%s", out.String())
	assert.Contains(t, line, "a blind re-grade")
	assert.NotContains(t, strings.ToLower(line), "human")
}

// One level down the same tree, `book record append --help` and the
// adjudication command's own help call the row's re-grade blind too, and name
// no person or human rater; human-rating/v1 is the rating's schema id and
// stays (evidencebook#1315).
func TestRecordAppendAdjudicationHelpNamesTheReGradeBlind(t *testing.T) {
	help := func(args ...string) string {
		root := cli.NewPluginCommand(BookMetadata, append(BookCommands(), BookAliases()...)...)
		var out bytes.Buffer
		root.SetOut(&out)
		root.SetArgs(append(args, "--help"))
		require.NoError(t, root.Execute())
		return out.String()
	}

	var line string
	appendHelp := help("record", "append")
	for _, l := range strings.Split(appendHelp, "\n") {
		if f := strings.Fields(l); len(f) > 0 && f[0] == "adjudication" {
			line = l
			break
		}
	}
	require.NotEmpty(t, line, "the help lists the adjudication command:\n%s", appendHelp)
	assert.Contains(t, line, "was blind re-graded")

	own := help("record", "append", "adjudication")
	assert.Contains(t, own, "one blind re-grade")
	assert.Contains(t, own, "so the report puts the row on the re-grade day, not the day the case was judged")
	words := strings.ToLower(strings.ReplaceAll(own, "human-rating/v1", ""))
	assert.NotContains(t, words, "human")
	assert.NotContains(t, words, "person")
}
