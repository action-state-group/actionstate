package deal

// Layered `--help` for note, settle and report (actionstate#4508): a short
// first page, a page per note kind, and every argument on `--help all`.

import (
	"embed"
	"fmt"
	"io/fs"
	"strings"

	"github.com/spf13/cobra"
)

//go:embed assets/help/*.md
var helpPages embed.FS

// helpAll is the word after `--help` that asks for every argument. It is a
// plain argument, so no flag is added and `--help` accepts what it did.
const helpAll = "all"

// oldDealKinds are the note kinds only an x-deal-v0 deal takes: they are on
// note's page of all arguments.
var oldDealKinds = map[string]bool{
	"act": true, "platform_approval": true, "acceptance": true,
	"payment_received": true, "delivered": true, "dispute": true, "ruling": true,
}

// LayeredHelp replaces the `--help` of note, settle and report with the pages
// in assets/help. `--help all` prints the command's page of other arguments and
// then the help it had before, which lists every one.
func LayeredHelp(root *cobra.Command) *cobra.Command {
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		for _, child := range c.Commands() {
			walk(child)
		}
		_, path, ok := strings.Cut(c.CommandPath(), " deal ")
		if !ok || (path != "note" && path != "settle" && path != "report") {
			return
		}
		full := c.HelpFunc()
		c.SetHelpFunc(func(cmd *cobra.Command, args []string) {
			if words := cmd.Flags().Args(); len(words) == 1 && words[0] == helpAll {
				fmt.Fprintf(cmd.OutOrStdout(), "%s\n## Every argument\n\n", helpPage(path+"."+helpAll))
				full(cmd, args)
				return
			}
			page := helpPage(path)
			if path == "note" {
				kind, _ := cmd.Flags().GetString("kind")
				switch kindPage := helpPage(path + "." + kind); {
				case kind == helpAll || oldDealKinds[kind]:
					page = helpPage(path + "." + helpAll)
				case kindPage != "":
					page = kindPage
				}
			}
			fmt.Fprint(cmd.OutOrStdout(), page)
		})
	}
	walk(root)
	return root
}

// helpPage is the page of that name, "" when there is none.
func helpPage(name string) string {
	page, err := fs.ReadFile(helpPages, "assets/help/"+name+".md")
	if err != nil {
		return ""
	}
	return string(page)
}
