package deal

// Flags a later release removes. Each still works; a call that uses one is told
// on stderr what to do instead, so what it prints on stdout does not change.

import (
	"strings"

	"github.com/spf13/cobra"
)

type removal struct{ command, flag, instead string }

const (
	noReplacement   = "there is no replacement"
	packFileInstead = "pass the pack file itself with --pack and compare the digest in the answer"
)

var removals = []removal{
	{"admission evaluate", "digest", packFileInstead},
	{"admission evaluate", "pack-id", packFileInstead},
	{"dispute", "reached-by", "leave it out, and tell the person how you sent the file"},
	{"found-later add", "window", "leave it out: 30 minutes is used"},
	{"host init", "interval", noReplacement},
	{"host init", "jitter", noReplacement},
	{"host init", "token-file", noReplacement},
	{"node checkpoint", "list", "`deal node bundle` cuts the checkpoint it needs"},
	{"node request", "witness-directory", noReplacement},
	{"node respond", "requester", noReplacement},
	{"request", "route", "leave it out, and say the route in your own words"},
	{"rules-verdict seal", "pack-digest", "leave it out: the newest check's pack is used"},
	{"ruling", "forum", "leave it out: the dispute's forum is used"},
}

// announceRemovals has each command of root that takes a flag removals names say
// so when the flag is used. It is written to stderr here, not left to pflag's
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
				if c.Flags().Changed(r.flag) {
					c.PrintErrf("--%s of `deal %s` will be removed in a later release: %s\n", r.flag, r.command, r.instead)
				}
			}
			return run(c, args)
		}
	}
	return root
}
