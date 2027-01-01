package deal

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The commands `deal --help` lists, and every hidden one still answering its
// own help.
func TestTheHelpListsTheCommandsAnAgentNeeds(t *testing.T) {
	plugin := func() *cobra.Command {
		return VerbsFirst(WithDealVerify(cli.NewPluginCommand(DealMetadata, DealCommands()...)))
	}
	var listed []string
	for _, c := range plugin().Commands() {
		if !c.Hidden && c.Name() != "help" {
			listed = append(listed, c.Name())
		}
	}
	slices.Sort(listed)
	assert.Equal(t, []string{"agree", "check", "dispute", "list", "note", "offer", "pack", "perform", "receive", "report",
		"request", "respond", "rules-verdict", "settle", "shop", "statement"}, listed)
	for _, name := range listed {
		assert.NotEmpty(t, dealLine[name], name)
		assert.LessOrEqual(t, len(dealLine[name]), 90, name)
	}
	for path, why := range dealHidden {
		assert.NotEmpty(t, why, path)
		root := plugin()
		c, rest, err := root.Find(strings.Fields(path))
		require.NoError(t, err, path)
		require.Empty(t, rest, path)
		assert.True(t, c.Hidden, path)
		var out bytes.Buffer
		root.SetOut(&out)
		root.SetArgs(append(strings.Fields(path), "--help"))
		require.NoError(t, root.Execute(), path)
		assert.Contains(t, out.String(), "Usage:", path)
		assert.Contains(t, out.String(), path, path)
	}
}
