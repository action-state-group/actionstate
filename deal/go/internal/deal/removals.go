package deal

// Flags a later release removes. Each still works; a call that uses one is told
// on stderr what to do instead, so what it prints on stdout does not change.

import (
	"strings"

	"github.com/spf13/cobra"
)

// removal is a flag, or with no flag the whole command, and what to do instead.
type removal struct{ command, flag, instead string }

const packFileInstead = "pass the pack file itself with --pack and compare the digest in the answer"

var removals = []removal{
	{"admission evaluate", "digest", packFileInstead},
	{"admission evaluate", "pack-id", packFileInstead},
	{"dispute", "reached-by", "leave it out, and tell the person how you sent the file"},
	{"found-later add", "window", "leave it out: 30 minutes is used"},
	{"host init", "", "there is no replacement: each profile stamps with its own witness"},
	{"node checkpoint", "", "`deal node bundle` cuts the checkpoint it needs; listing or exporting checkpoints has no replacement"},
	{"node request", "", "for a deal's request use `deal request`, which keeps --witness-directory; a request in a node book has no replacement"},
	{"node respond", "", "for a deal's request use `deal respond`; answering from a node book has no replacement"},
	{"request", "route", "leave it out, and say the route in your own words"},
	{"rules-verdict seal", "pack-digest", "leave it out: the newest check's pack is used"},
	{"ruling", "forum", "leave it out: the dispute's forum is used"},
}

// announceRemovals has each command of root that takes a flag removals names, or is one
// removals names, say so. It is written to stderr here, not left to pflag's
// deprecation, which cobra prints to stdout, into the command's result.
func announceRemovals(root *cobra.Command) *cobra.Command {
	byCommand := map[*cobra.Command][]removal{}
	for _, r := range removals {
		c, rest, err := root.Find(strings.Fields(r.command))
		// The test holds that every row names a command that runs.
		if err == nil && len(rest) == 0 && c.RunE != nil {
			byCommand[c] = append(byCommand[c], r)
		}
	}
	for c, rows := range byCommand {
		run := c.RunE
		c.RunE = func(c *cobra.Command, args []string) error {
			for _, r := range rows {
				switch {
				case r.flag == "":
					c.PrintErrf("`deal %s` will be removed in a later release: %s\n", r.command, r.instead)
				case c.Flags().Changed(r.flag):
					c.PrintErrf("--%s of `deal %s` will be removed in a later release: %s\n", r.flag, r.command, r.instead)
				}
			}
			return run(c, args)
		}
	}
	return root
}
