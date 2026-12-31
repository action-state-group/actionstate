package deal

import (
	"bytes"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Every announced flag is still there, a call that uses it reaches the command
// as before, and the notice is on stderr only.
func TestEveryAnnouncedFlagStillWorks(t *testing.T) {
	for _, r := range removals {
		root := DealGroup()
		c, rest, err := root.Find(strings.Fields(r.command))
		require.NoError(t, err, r.command)
		require.Empty(t, rest, r.command)
		require.NotNil(t, c.RunE, r.command)
		if r.flag != "" {
			require.NotNil(t, c.Flags().Lookup(r.flag), "%s --%s", r.command, r.flag)
		}
	}

	ran := 0
	root := &cobra.Command{Use: "deal"}
	child := &cobra.Command{Use: "ruling", RunE: func(c *cobra.Command, _ []string) error {
		ran++
		c.Print("result")
		return nil
	}}
	child.Flags().String("forum", "", "")
	root.AddCommand(child)
	announceRemovals(root)
	for _, args := range [][]string{{"ruling"}, {"ruling", "--forum", "x"}} {
		var out, said bytes.Buffer
		root.SetOut(&out)
		root.SetErr(&said)
		root.SetArgs(args)
		require.NoError(t, root.Execute())
		assert.Equal(t, "result", out.String())
		assert.Equal(t, len(args) > 1, strings.Contains(said.String(), "--forum of `deal ruling` will be removed"), "%v: %q", args, said.String())
	}
	assert.Equal(t, 2, ran)
}

// A command that goes as a whole says so on every run, and its replacement is a
// command that stays.
func TestAWholeCommandsRemovalIsSaid(t *testing.T) {
	root := &cobra.Command{Use: "deal"}
	node := &cobra.Command{Use: "node"}
	node.AddCommand(&cobra.Command{Use: "respond", RunE: func(c *cobra.Command, _ []string) error {
		c.Print("result")
		return nil
	}})
	root.AddCommand(node)
	announceRemovals(root)
	var out, said bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&said)
	root.SetArgs([]string{"node", "respond"})
	require.NoError(t, root.Execute())
	assert.Equal(t, "result", out.String())
	assert.Equal(t, "`deal node respond` will be removed in a later release: for a deal's request use `deal respond`; answering from a node book has no replacement\n", said.String())
	_, rest, err := DealGroup().Find([]string{"respond"})
	require.NoError(t, err)
	assert.Empty(t, rest)
}
