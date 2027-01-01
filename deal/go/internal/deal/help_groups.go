package deal

import (
	"fmt"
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
	"admit":     "check",
	"admission": "check",
	"sample":    "check",
	"check":     "check",

	"offer":              "record", // offer cancel, offer decline: both record
	"note":               "record",
	"agree":              "record",
	"pack":               "record", // pack approve, withdraw, deny: each seals a record of the person's retail rules
	"settle":             "record",
	"shop":               "record", // each keeps, or seals in the deal, what a shop sent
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
	"email-lookup":         "expert", // the person's one answer about looking up senders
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

// dealLine is the one line `deal --help` gives a listed command, for a reader
// who does not know our words; the details are in the command's own help.
var dealLine = map[string]string{
	"check":         "Before you pay, accept or send: compares what you are about to do with what was agreed",
	"agree":         "Say yes to an offer, once, and get the record of your yes",
	"dispute":       "Contest something that did not go as agreed, or take the contest back",
	"note":          "Record what was said, shown, answered or received",
	"offer":         "Write down what is offered and keep a record of it",
	"pack":          "The person's buying rules: see, approve or withdraw them, or refuse a shop",
	"perform":       "Record what you did, such as a delivery or a return: writes the file to send",
	"receive":       "A file the other side sent",
	"settle":        "A payment: record it before you pay, and again when the bank answers",
	"shop":          "Read a web shop and keep what it sends; orders only at a test shop",
	"statement":     "Say whether each thing agreed was done",
	"request":       "Ask the other side for evidence, and record the answer",
	"respond":       "Answer a request for evidence, or refuse it",
	"list":          "All deals, one line each",
	"report":        "The record of one deal: a page for the person, or a copy to share",
	"rules-verdict": "Your own verdict on your rules, and whether a shared copy shows it",
}

// dealHidden are the commands `deal --help` does not list, by path under
// `capsulectl deal`, each with why. A hidden command runs, answers its own
// --help and is named by refusals as before (actionstate#4508). One whose
// reason is removalCandidate has none, and may be removed.
var dealHidden = map[string]string{
	"init":        setUp,
	"pin":         setUp,
	"set-version": setUp,
	"doctor":      "an operator's check of an install",
	"tick":        "scheduled work, which refusals name when it is due",
	"audit-host":  "an operator's audit of a host",
	"canary":      "an operator's self-test of an install",
	"checkpoint":  "the one way to see whether a deal's records are witnessed",

	"pack get":      setUp,
	"pack withdraw": "the person's own change of rules, which refusals name",
	"pack deny":     "the person's own change of rules, which `deal pack --help` names",
	"email-lookup":  "the filing that needs the person's answer prints the question and names it",
	"offer cancel":  "refusals name it",
	"offer decline": "refusals name it",

	"admit":     mergesInto + "check and agree",
	"admission": mergesInto + "check and agree",
	"decline":   mergesInto + "respond",
	"refuse":    mergesInto + "respond",
	"held":      mergesInto + "list",
	"deadlines": mergesInto + "list",

	"verify-email":       mergesInto + "verify",
	"verify-object":      mergesInto + "verify",
	"verify-statement":   mergesInto + "verify",
	"verifier-statement": mergesInto + "verify",
	"countersign":        mergesInto + "verify",

	"close":        oldRecords,
	"terms-result": oldRecords,
	"export":       oldRecords,
	"order-checks": "a UCP or ACP order's checks are kept for the report only with it",

	"ruling":           untested + "adjudicator's",
	"settlement":       untested + "dispute",
	"seller":           untested + "seller's",
	"terms-leg":        untested + "seller's",
	"rules-result":     untested + "seller's",
	"standard-history": untested + "seller's",
	"history":          untested + "seller's",

	"host":        announced,
	"node":        announced,
	"window":      removalCandidate,
	"witness":     removalCandidate,
	"found-later": removalCandidate,
	"disclosures": removalCandidate,
	"compose":     removalCandidate,
	"sample":      removalCandidate,
}

const (
	setUp            = "set-up, done once: the first page or a refusal names it"
	mergesInto       = "merges in a later change into "
	oldRecords       = "stored x-deal-v0 deals are read or closed only with it"
	untested         = "no run has tested the path without it: the "
	announced        = "announced for removal"
	removalCandidate = "no reason to keep it: a candidate for removal"
)

// setHelpGroups sets GroupID on deal's subcommands from dealHelpGroup,
// before NewPluginCommand groups the tree, and hides those dealHidden names.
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
	if line, ok := dealLine[path]; ok {
		cmd.Short = line
	}
	if _, ok := dealHidden[path]; ok {
		cmd.Hidden = true
	}
	for _, sub := range cmd.Commands() {
		setHelpGroup(sub, path)
	}
}

// dealVerbs is the first screen of `capsulectl deal --help`: the five verbs,
// each with the command to run first.
const dealVerbs = `Verbs:
  check   before you act                     first: capsulectl deal check
  record  what was done                      first: capsulectl deal note
  ask     for evidence, or answer a request  first: capsulectl deal request
  verify  what you get                       first: capsulectl deal verify --bundle FILE
  show    a deal                             first: capsulectl deal report

A fresh install is set up once: capsulectl --profile deal deal init --dir DIR
Before a purchase: capsulectl deal pack status
A web shop is read with: capsulectl deal shop`

// VerbsFirst makes `capsulectl deal --help` open with the verbs: one line
// saying whose help it is, the five verbs, the command groups, and only then what the core's
// plugin heading says about the core commands (actionstate#3840, ruling B).
// Subcommands keep their help.
func VerbsFirst(root *cobra.Command) *cobra.Command {
	help := root.HelpFunc()
	root.SetHelpFunc(func(c *cobra.Command, args []string) {
		if c != root {
			help(c, args)
			return
		}
		long := c.Long
		first, rest, _ := strings.Cut(long, "\n")
		// What the plugin adds to core commands is in their own help.
		rest, _, _ = strings.Cut(rest, "Added to core commands:")
		c.Long = first + "\n\n" + dealVerbs
		defer func() { c.Long = long }()
		help(c, args)
		if rest != "" {
			fmt.Fprintf(c.OutOrStdout(), "\n%s\n", strings.TrimRight(rest, "\n"))
		}
	})
	return root
}
