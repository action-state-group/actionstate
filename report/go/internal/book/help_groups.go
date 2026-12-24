package book

import (
	"strings"

	"github.com/spf13/cobra"
)

// bookHelpGroup is the one place a book command's `--help` group is set,
// keyed by its path under `capsulectl book`. capsule-cli's NewPluginCommand
// adds the headings (Check, Record, Ask, Verify, Show, then Expert) for the
// groups that have a visible member and puts any other subcommand of a
// grouped parent under Expert; grouping only orders `--help` and hides
// nothing (capsule-cli docs/PLUGINS.md, "Help groups"; capsule-cli#712).
//
// The verbs follow the deal skill's verb table (skills/deal/SKILL.md, "The
// five verbs") and the per-command table of capsule-cli#713. A command whose
// subcommands serve one verb takes that verb and keeps a plain list; one whose
// subcommands serve several is Expert, and its own help is grouped by the
// rows under it.
var bookHelpGroup = map[string]string{
	"close":       "record",
	"acknowledge": "record",
	"rebut":       "record",
	"record":      "record", // record append adjudication, case, daily-run
	"request":     "ask",
	"respond":     "ask",
	"serve":       "ask",
	"reconcile":   "verify",
	"holder-page": "show",

	// The skill says to stop and ask a human before `remote request`
	// (skills/deal/SKILL.md:49-50), so `remote` is not under Ask.
	"remote":      "expert", // remote get, head, list, request
	"migrate":     "expert",
	"doctor":      "expert",
	"bundle-diff": "expert",
	"backfill":    "expert", // run, status: both expert
	"policy":      "expert", // adopt, change, show: all expert
	"window":      "expert", // chain, convert, init, list, publish, roll: all expert
	"record-key":  "expert", // export
	// The deprecated `list`, `get` and `head`, now `remote list|get|head`;
	// `get` would otherwise take the core `get`'s Show, the command it
	// replaces in this tree.
	"list": "expert",
	"get":  "expert",
	"head": "expert",

	"result":                "expert",
	"result build":          "record",
	"result open":           "show",
	"result derived-inputs": "expert",

	"pack": "expert", // validate, compile

	"report":               "expert",
	"report derive":        "record",
	"report check":         "verify",
	"report fetch":         "verify",
	"report check-wording": "verify",
	"report coverage":      "verify",
	"report build":         "show",
	"report cards":         "expert",

	"card":          "expert",
	"card check":    "verify",
	"card register": "expert",

	"case":            "expert",
	"case publish":    "record",
	"case set":        "record", // case set seal
	"case list":       "show",
	"case checkpoint": "expert",
}

// setHelpGroups sets GroupID on cmds and their subcommands from
// bookHelpGroup, before NewPluginCommand groups the tree.
func setHelpGroups(cmds []*cobra.Command) []*cobra.Command {
	for _, cmd := range cmds {
		setHelpGroup(cmd, "")
	}
	return cmds
}

func setHelpGroup(cmd *cobra.Command, parent string) {
	path := strings.TrimSpace(parent + " " + cmd.Name())
	if group, ok := bookHelpGroup[path]; ok {
		cmd.GroupID = group
	}
	for _, sub := range cmd.Commands() {
		setHelpGroup(sub, path)
	}
}
