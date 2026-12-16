package deal

import (
	"bytes"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// `deal open` (with --sale) and the `deal sale` group are removed
// (evidencebook#1279): the tree the plugin runs has no such command, alias or
// hidden one, its metadata names none, and `deal --help` lists none.
func TestTheRemovedCommandsAreUnknown(t *testing.T) {
	assert.NotContains(t, DealMetadata.Subcommands, "open")
	assert.NotContains(t, DealMetadata.Subcommands, "sale")

	plugin := cli.NewPluginCommand(DealMetadata, DealCommands()...)
	group := DealGroup()
	for _, c := range append(plugin.Commands(), group.Commands()...) {
		assert.NotEqual(t, "open", c.Name())
		assert.NotEqual(t, "sale", c.Name())
		assert.NotContains(t, c.Aliases, "open", c.Name())
		assert.NotContains(t, c.Aliases, "sale", c.Name())
	}

	dealFixture(t)
	// The binary capsulectl-deal runs its commands at its root, as
	// `capsulectl deal open` reaches it: each removed form is unknown there,
	// with or without the flags it took.
	for _, args := range [][]string{
		{"open"}, {"sale"}, {"sale", "new"}, {"sale", "export"}, {"sale", "bundle"}, {"sale", "unpost"}, {"sale", "close"},
		{"open", "--input", "x.json"},
		{"open", "--sale", "sale-0000000000000000", "--input", "x.json"},
		{"sale", "close", "--sale", "sale-0000000000000000"},
	} {
		root := WithDealVerify(cli.NewPluginCommand(DealMetadata, DealCommands()...))
		var out bytes.Buffer
		root.SetOut(&out)
		root.SetErr(&out)
		root.SetArgs(append([]string{"--profile", "deal"}, args...))
		err := root.Execute()
		require.Error(t, err, args)
		assert.Contains(t, err.Error(), `unknown command "`+args[0]+`"`, args)
	}

	help, err := invokeShipped(t, "deal", "--help")
	require.NoError(t, err)
	for _, word := range []string{"\n  open ", "\n  sale ", "deal open", "deal sale"} {
		assert.NotContains(t, help, word)
	}
	assert.Contains(t, help, "\n  offer ")
}

// invokeShipped runs args on the command tree the plugin ships, without the
// test-only x-deal-v0 writers testCommand adds.
func invokeShipped(t *testing.T, args ...string) (string, error) {
	t.Helper()
	root := WithDealVerify(cli.NewCommandWith(DealGroup()))
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(args)
	err := root.Execute()
	return out.String(), err
}

// No kept command's help, nor any of its flags' help, points to a removed
// command.
func TestNoKeptHelpNamesARemovedCommand(t *testing.T) {
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		texts := []string{c.Short, c.Long, c.Example}
		c.Flags().VisitAll(func(f *pflag.Flag) { texts = append(texts, f.Usage) })
		for _, text := range texts {
			for _, removed := range []string{"deal open", "deal sale", "--sale", "sale new", "sale close", "sale unpost", "sale bundle", "sale export"} {
				assert.NotContains(t, text, removed, c.CommandPath())
			}
		}
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(DealGroup())
}
