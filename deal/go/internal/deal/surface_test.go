package deal

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// surfaceCount is the runnable commands shown under c and the options they show.
func surfaceCount(c *cobra.Command) (commands, options int) {
	if c.Hidden {
		return 0, 0
	}
	if c.Runnable() {
		commands++
		c.LocalFlags().VisitAll(func(f *pflag.Flag) {
			if !f.Hidden && f.Name != "help" {
				options++
			}
		})
	}
	for _, child := range c.Commands() {
		n, o := surfaceCount(child)
		commands, options = commands+n, options+o
	}
	return commands, options
}

// TestCountTheBuyersSet prints the counts before and after the cut, per
// command (go test -run CountTheBuyersSet -v), and holds the cut to the names.
func TestCountTheBuyersSet(t *testing.T) {
	tree := func() *cobra.Command { return cli.NewPluginCommand(DealMetadata, DealCommands()...) }
	full, cut := tree(), tree()
	cutSurface(cut)
	fc, fo := surfaceCount(dealRoot(full))
	cc, co := surfaceCount(dealRoot(cut))
	fmt.Fprintf(os.Stdout, "deal: commands %d -> %d, options shown %d -> %d\n", fc, cc, fo, co)
	assert.Less(t, cc, fc)
	for name, shown := range surfaceShown {
		c := childNamed(dealRoot(cut), name)
		require.NotNil(t, c, name)
		_, before := surfaceCount(childNamed(dealRoot(full), name))
		var got []string
		c.LocalFlags().VisitAll(func(f *pflag.Flag) {
			if !f.Hidden && f.Name != "help" {
				got = append(got, f.Name)
			}
		})
		fmt.Fprintf(os.Stdout, "  %s: %d -> %d\n", name, before, len(got))
		// Every name of the set is an option the command really has.
		for _, n := range append(strings.Fields(shown), strings.Fields(surfaceAsked[name])...) {
			assert.NotNil(t, childNamed(dealRoot(full), name).Flags().Lookup(n), "%s --%s", name, n)
		}
	}
	for _, path := range surfaceDropped {
		_, _, err := dealRoot(full).Find(strings.Fields(path))
		require.NoError(t, err, path)
	}
	require.Error(t, childNamed(dealRoot(cut), "note").Flags().Parse([]string{"--opening", "x"}))
	assert.Nil(t, childNamed(dealRoot(cut), "agree"))
}
