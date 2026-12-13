// SPDX-License-Identifier: Apache-2.0

package check

import (
	"github.com/action-state-group/capsule-cli/cli"
	"github.com/spf13/cobra"
)

// PluginName is the capsulectl plugin's name: `capsulectl actionstate ...`.
const PluginName = "actionstate"

// Vendor names the plugin's publisher in its handshake.
const Vendor = "action-state-group"

// CommandWord is the word a profile's rules_checker pin puts after the
// launcher's path to run the contract mode.
const CommandWord = "check-plugin"

// Metadata is the cli-plugin/v1 handshake. The public `check` verb is a later
// addition; today the plugin answers the check-plugin/v0 contract.
var Metadata = cli.PluginMetadata{Name: PluginName, Vendor: Vendor, Subcommands: []string{CommandWord}}

// Commands are capsulectl-actionstate's own commands.
func Commands() []*cobra.Command {
	return []*cobra.Command{pluginCommand()}
}

// pluginCommand is the check-plugin/v0 mode: one check-plugin-input/v0 object
// on stdin, one check-plugin-result/v0 object on stdout. A profile's
// rules_checker pin runs it (`capsulectl profile update --rules-checker`); it
// is not run by hand, so it is hidden. Its flags are the pin's policy
// (Usage), which is why they are parsed by Run and not by cobra.
func pluginCommand() *cobra.Command {
	return &cobra.Command{
		Use:                CommandWord,
		Hidden:             true,
		Short:              "Answer check-plugin/v0 with the published rules check (pinned by `profile update --rules-checker`, not run by hand)",
		DisableFlagParsing: true,
		RunE: func(c *cobra.Command, args []string) error {
			return Run(args, c.InOrStdin(), c.OutOrStdout())
		},
	}
}
