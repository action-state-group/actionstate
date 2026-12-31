package deal

import (
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// The buyer's set of actionstate#4567: what a build for measuring it shows.
// The errand_surface build tag turns it on; a released build is unchanged.

// surfaceDropped are the commands under `deal` that build does not have.
var surfaceDropped = []string{"offer", "admit", "pack get", "pack status", "agree", "verify-email", "deadlines", "disclosures"}

// surfaceShown are the options that build shows, of the commands it cuts, and
// surfaceAsked those it accepts and shows in no help.
var (
	surfaceShown = map[string]string{
		"note":    "deal from words input email html check choice said shown-card shown-options",
		"settle":  "deal check sent status payment-ref-type payment-ref out",
		"perform": "deal act check observed out",
		"report":  "deal html share to bundle",
	}
	surfaceAsked = map[string]string{
		"settle": "payment-ref-origin row history checkpoint-key counterparty-key reverses received receive-fee rail " +
			"payment-ref-network payment-ref-method payment-ref-debtor-agent preimage-file received-to routing-fee paid-account " +
			"no-payment-ref no-order approval check-record-request finish-check-record second-payment-after second-refund-after " +
			"statement mark remedy-row supersedes",
		"perform": "answers carrier tracking confirm statement remedy-row mark",
	}
)

// cutSurface makes the tree under root the buyer's set.
func cutSurface(root *cobra.Command) {
	deal := dealRoot(root)
	for _, path := range surfaceDropped {
		parent, names := deal, strings.Fields(path)
		for _, name := range names[:len(names)-1] {
			parent = childNamed(parent, name)
		}
		if parent == nil {
			continue
		}
		if child := childNamed(parent, names[len(names)-1]); child != nil {
			parent.RemoveCommand(child)
		}
	}
	nameAsked(deal)
	for name, shown := range surfaceShown {
		if c := childNamed(deal, name); c != nil {
			cutFlags(c, strings.Fields(shown), strings.Fields(surfaceAsked[name]))
		}
	}
}

// dealRoot is the command the deal commands are under: the plugin's root is
// that command itself.
func dealRoot(root *cobra.Command) *cobra.Command {
	if c := childNamed(root, "deal"); c != nil {
		return c
	}
	return root
}

func childNamed(c *cobra.Command, name string) *cobra.Command {
	if c == nil {
		return nil
	}
	for _, child := range c.Commands() {
		if child.Name() == name {
			return child
		}
	}
	return nil
}

// cutFlags leaves c the options shown and asked, the latter out of its help.
func cutFlags(c *cobra.Command, shown, asked []string) {
	var kept []*pflag.Flag
	c.LocalFlags().VisitAll(func(f *pflag.Flag) {
		switch {
		case slices.Contains(shown, f.Name) || f.Name == "help":
			kept = append(kept, f)
		case slices.Contains(asked, f.Name):
			f.Hidden = true
			kept = append(kept, f)
		}
	})
	c.ResetFlags()
	for _, f := range kept {
		c.Flags().AddFlag(f)
	}
	if len(asked) > 0 {
		onlyWhenNamed(c, asked)
	}
}
