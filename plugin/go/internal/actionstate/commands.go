// SPDX-License-Identifier: Apache-2.0

package actionstate

import (
	"github.com/action-state-group/actionstate/plugin/go/internal/check"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// Metadata is the plugin's cli-plugin/v1 handshake: its commands and the page
// module it offers.
func Metadata() cli.PluginMetadata {
	return cli.PluginMetadata{
		Name:          check.PluginName,
		Vendor:        check.Vendor,
		Subcommands:   []string{check.CommandWord, "check", "rules", "report", "doctor", "presentation"},
		Presentations: Presentations(),
		// The fifth verb: `capsulectl check` runs this plugin's check.
		Verbs: []string{"check"},
	}
}

// Commands are capsulectl-actionstate's own commands.
func Commands() []*cobra.Command {
	rules := &cobra.Command{Use: "rules", Short: "The installed rules: list them, and compare them with what an agent's platform does"}
	rules.AddCommand(rulesListCommand(), rulesCompareCommand(), rulesCommitEnvelopeCommand())
	return append(check.Commands(), rules, reportCommand(), doctorCommand(), presentationCommand())
}
