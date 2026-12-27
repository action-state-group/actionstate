package deal

import (
	"strings"

	"github.com/spf13/cobra"
)

// dealHelpGroup is the one place a deal command's `--help` group is set,
// keyed by its path under `capsulectl deal`. capsule-cli's NewPluginCommand
// adds the headings (Check, Record, Ask, Verify, Show, then Expert) for the
// groups that have a visible member and puts any other subcommand of a
// grouped parent under Expert; grouping only orders `--help` and hides
// nothing (capsule-cli docs/PLUGINS.md, "Help groups"; capsule-cli#712).
//
// The verbs follow the skill's verb table (skills/deal/SKILL.md, "The five
// verbs") and the per-command table of capsule-cli#713. A command whose
// subcommands serve one verb takes that verb and keeps a plain list; one whose
// subcommands serve several is Expert, and its own help is grouped by the
// rows under it. `ruling` is the one exception: the command itself seals the
// adjudicator's ruling (a record), and its subcommands only read and check one.
// `standard-history` only prints its help, so it is a parent of several verbs.
// `tick` is set here on the top-level command only: the `cll checkpoint
// cadence` the core grafts is built separately and keeps the core's plain list.
// `verify` is the core's command, which WithDealVerify extends in place, so it
// keeps the core's Verify.
var dealHelpGroup = map[string]string{
	"admit":  "check",
	"sample": "check",
	"check":  "check",

	"offer":              "record", // offer cancel, offer decline: both record
	"note":               "record",
	"agree":              "record",
	"pack":               "record", // pack approve, withdraw, deny: each seals a record of the person's retail rules
	"settle":             "record",
	"perform":            "record",
	"statement":          "record",
	"dispute":            "record",
	"receive":            "record",
	"close":              "record",
	"terms-leg":          "record",
	"terms-result":       "record",
	"rules-result":       "record",
	"order-checks":       "record",
	"verifier-statement": "record",

	"request": "ask",
	"respond": "ask",
	"held":    "ask",
	"decline": "ask",
	"refuse":  "ask",

	"settlement": "verify",
	// The core's `countersign`, which this leaf replaces, is Expert.
	"countersign":      "verify",
	"verify-email":     "verify",
	"verify-object":    "verify",
	"verify-statement": "verify",

	"report":      "show",
	"list":        "show",
	"export":      "show",
	"history":     "show",
	"deadlines":   "show",
	"disclosures": "show",
	"compose":     "show",

	"init":                 "expert",
	"audit-host":           "expert",
	"found-later":          "expert",
	"tick":                 "expert",
	"set-version":          "expert",
	"pin":                  "expert", // the user's policy pins: materiality, legacy checker
	"doctor":               "expert",
	"rules-verdict":        "expert",
	"rules-verdict seal":   "record",
	"rules-verdict policy": "expert", // chooses the setting, or shows it
	"canary":               "expert", // run, watch: both expert
	"host":                 "expert", // init, join: both expert

	"ruling":         "record",
	"ruling entries": "show",
	"ruling check":   "expert",

	"standard-history":         "expert",
	"standard-history card":    "show",
	"standard-history staple":  "show",
	"standard-history show":    "show",
	"standard-history declare": "expert",
	"standard-history policy":  "expert",

	"checkpoint":        "expert",
	"checkpoint proof":  "verify",
	"checkpoint status": "expert",
	"witness":           "expert",

	"node":                 "expert",
	"node append":          "record",
	"node seal-model-call": "record",
	"node request":         "ask",
	"node respond":         "ask",
	"node reply-check":     "verify",
	"node bundle":          "show",
	"node records":         "show",
	"node checkpoint":      "expert",

	"window":         "expert",
	"window respond": "ask",
	"window chain":   "expert",
	"window list":    "expert",
	"window roll":    "expert",
}

// setHelpGroups sets GroupID on deal's subcommands from dealHelpGroup,
// before NewPluginCommand groups the tree.
func setHelpGroups(deal *cobra.Command) *cobra.Command {
	for _, cmd := range deal.Commands() {
		setHelpGroup(cmd, "")
	}
	return deal
}

func setHelpGroup(cmd *cobra.Command, parent string) {
	path := strings.TrimSpace(parent + " " + cmd.Name())
	if group, ok := dealHelpGroup[path]; ok {
		cmd.GroupID = group
	}
	for _, sub := range cmd.Commands() {
		setHelpGroup(sub, path)
	}
}
