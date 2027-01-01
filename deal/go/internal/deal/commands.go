package deal

import (
	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"strings"
)

// Vendor is what both first-party plugins name in their metadata.
const Vendor = "action-state-group"

// Name is the plugin's name: the launcher capsulectl-deal, the command
// `capsulectl deal`, and the log owner a deal profile names (log: deal).
const Name = "deal"

// DealMetadata is capsulectl-deal's cli-plugin-metadata answer.
var DealMetadata = cli.PluginMetadata{Name: Name, Vendor: Vendor, Subcommands: []string{"admission", "init", "check", "note", "close", "report", "export", "list", "history", "deadlines", "disclosures", "settlement", "terms-leg", "audit-host", "found-later", "countersign", "verify-email", "email-lookup", "verify-object", "verifier-statement", "verify-statement", "tick", "checkpoint", "witness", "compose", "request", "respond", "held", "decline", "refuse", "terms-result", "rules-result", "order-checks", "canary", "sample", "standard-history", "rules-verdict", "set-version", "pin", "doctor", "offer", "admit", "pack", "agree", "receive", "dispute", "ruling", "perform", "statement", "settle", "shop", "node", "window", "host", "seller"}, Presentations: dealViewPresentations()}

// DealCommands are capsulectl-deal's own commands: `capsulectl deal ...`.
func DealCommands() []*cobra.Command {
	return announceRemovals(quoteCommandsInUsage(setHelpGroups(withCheckAdapter(withSample(dealCommands()))))).Commands()
}

// quoteCommandsInUsage writes a command a flag's help quotes in backticks with
// single quotes: pflag prints the first text in backticks as the name of the
// flag's value ("--deal deal list", evidencebook#2715). One word in backticks
// is such a name on purpose and stays.
func quoteCommandsInUsage(c *cobra.Command) *cobra.Command {
	c.LocalFlags().VisitAll(func(f *pflag.Flag) {
		if parts := strings.Split(f.Usage, "`"); len(parts) > 2 && strings.Contains(parts[1], " ") {
			f.Usage = strings.ReplaceAll(f.Usage, "`", "'")
		}
	})
	for _, sub := range c.Commands() {
		quoteCommandsInUsage(sub)
	}
	return c
}

// DealGroup is the deal commands under one `deal` command, as the core tree
// holds a plugin's: what tests run `deal ...` against.
func DealGroup() *cobra.Command {
	return announceRemovals(quoteCommandsInUsage(setHelpGroups(withCheckAdapter(withSample(dealCommands())))))
}

// dealCommands' own request, respond and compose: a deal profile's copies.
func dealEvidenceCommands() []*cobra.Command {
	notDeal := func(p cli.Profile) error {
		if p.Type != "sqlite" {
			return cli.InputError("this is not a deal profile: an evidence book's requests are `capsulectl book request` and `capsulectl book respond`")
		}
		return nil
	}
	return []*cobra.Command{onProfiles(requestCommand(), notDeal), onProfiles(respondCommand(), notDeal), dealHeldCommand(), dealDeclineCommand(), onProfiles(dealRefuseCommand(), notDeal), composeCommand()}
}

// onProfiles runs check on the selected profile before cmd's own RunE.
func onProfiles(cmd *cobra.Command, check func(cli.Profile) error) *cobra.Command {
	run := cmd.RunE
	cmd.RunE = func(c *cobra.Command, args []string) error {
		p, err := cli.Selected(c)
		if err != nil {
			return err
		}
		if err := check(p); err != nil {
			return err
		}
		return run(c, args)
	}
	return cmd
}

// InstallDealHooks gives the core tree the deal commands it reaches from its
// own: `bundle --deal`, `cll checkpoint cadence`, and the deal verbs `canary
// run` drives. Call it before the tree is built. (The x-deal-v1 report rule is
// no longer registered with the core: the plugin reads its own formats,
// deal_verify_reader.go.)
func InstallDealHooks() {
	cli.ExtendBundle(cli.BundleExtension{Flags: dealBundleFlags, Run: dealBundleExtension})
	cli.GraftCommand([]string{"cll", "checkpoint"}, cadenceCommand)
	cli.ErrorPhase = dealErrorPhase
}

// cadenceCommand is `deal tick` under the core's checkpoint verbs.
func cadenceCommand() *cobra.Command {
	cadence := dealTickCommand()
	cadence.Use = "cadence"
	return cadence
}

// includeAgentClaimsFlag is the seller's choice to show an adjudicator every
// claim their agent made; includeUnauthorizedFlag is its earlier name
// (evidencebook-deal#207), kept as an alias since the choice now covers the
// authorized claims too (evidencebook-deal#231).
const (
	includeAgentClaimsFlag  = "include-agent-claims"
	includeUnauthorizedFlag = "include-unauthorized-claims"
)

const includeAgentClaimsHelp = "With --share adjudicator: also show the adjudicator every claim your agent made, with the claim words and the sealed record of whether you authorized it, including any made without your authority (all of them, marked as shown by your choice); by default the copy withholds them and says so. Never in a counterparty copy. Also spelled --include-unauthorized-claims"

// addIncludeAgentClaimsFlag defines the choice and its earlier name.
func addIncludeAgentClaimsFlag(f *pflag.FlagSet) {
	f.Bool(includeAgentClaimsFlag, false, includeAgentClaimsHelp)
	f.Bool(includeUnauthorizedFlag, false, "Earlier name of --"+includeAgentClaimsFlag)
	_ = f.MarkHidden(includeUnauthorizedFlag)
}

// includeAgentClaimsChanged says whether either spelling was given.
func includeAgentClaimsChanged(c *cobra.Command) bool {
	return c.Flags().Changed(includeAgentClaimsFlag) || c.Flags().Changed(includeUnauthorizedFlag)
}

// shareUncheckedFlag reads --include-agent-claims and refuses it
// anywhere but an adjudicator's shared copy (evidencebook-deal#207).
func shareUncheckedFlag(c *cobra.Command, audience string) (bool, error) {
	a, _ := c.Flags().GetBool(includeAgentClaimsFlag)
	b, _ := c.Flags().GetBool(includeUnauthorizedFlag)
	on := a || b
	if on && audience != dealprofile.AudienceAdjudicator {
		return false, cli.InputError("--" + includeAgentClaimsFlag + " is a choice for an adjudicator's copy: use it with --share adjudicator; a counterparty's copy never carries these claims")
	}
	return on, nil
}

// refuseUncheckedOnABuyersDeal: only where the user sells can an agent make
// a claim to a buyer, so the choice means nothing on a buyer's deal.
func refuseUncheckedOnABuyersDeal(on bool, events []sealedEvent) error {
	if on && dealRole(events) != dealRoleSeller {
		return cli.InputError("--" + includeAgentClaimsFlag + " is the seller's choice: this deal is not one where you sell, so your agent made no claims to a buyer")
	}
	return nil
}

// dealBundleFlags defines the flags the plugin adds to bundle, disclose and
// permalink. A flag the core still defines is left to it.
func dealBundleFlags(f *pflag.FlagSet, use string) {
	if f.Lookup("deal") == nil {
		f.String("deal", "", "A deal on a deal profile: the whole deal from its own log, built as `deal report` builds it (disclose also needs --share and --to; a deal is not shared as a link)")
	}
	if f.Lookup("share") == nil {
		f.String("share", dealprofile.AudienceKeep, "With --deal: who the copy is for: keep (bundle only: your own copy), counterparty or adjudicator (disclose only: a shared copy, put on record first)")
	}
	if f.Lookup(includeAgentClaimsFlag) == nil {
		addIncludeAgentClaimsFlag(f)
	}
	if f.Lookup("to") == nil {
		f.String("to", "", "With --deal and --share: who the shared copy is for, as sealed in the disclosure record")
	}
}

// dealBundleExtension runs bundle, disclose and permalink with --deal.
func dealBundleExtension(c *cobra.Command, use string) (bool, error) {
	if deal, _ := c.Flags().GetString("deal"); deal == "" {
		if c.Flags().Changed("share") || c.Flags().Changed("to") || includeAgentClaimsChanged(c) {
			return true, cli.InputError("--share and --to go with --deal: they choose what a deal's shared copy withholds (so does --include-agent-claims)")
		}
		// On a deal profile the core refuses the store (it is the plugin's);
		// the plugin says what to pass instead.
		if p, err := cli.Selected(c); err == nil && p.LogOwner() == Name {
			if c.Flags().Changed("log-id") {
				return true, cli.InputError("a deal's logs are read with --deal DEAL_ID, which applies the deal's share rules; --log-id does not")
			}
			return true, cli.InputError("this is a deal profile: each deal is its own log; name the deal with --deal DEAL_ID")
		}
		return false, nil
	}
	if html, _ := c.Flags().GetString("html"); html != "" {
		return true, cli.InputError("a deal's page is its receipt: `deal report --deal ID --html FILE` (or `--share ... --html FILE` for someone else)")
	}
	return true, dealBundleRun(c, use)
}

// withCheckAdapter adds the hidden check-plugin/v0 adapter to the deal commands.
func withCheckAdapter(deal *cobra.Command) *cobra.Command {
	deal.AddCommand(checkAdapterCommand())
	return deal
}
