// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// shShowCommand reads the declaration `declare` made and writes nothing, so a
// caller can say whether a History card request is answered without declaring
// again, which would leave `card` refusing until the next checkpoint
// (actionstate#3702). With no declaration, no request is answered and there is
// no holder_kind to give.
func shShowCommand() *cobra.Command {
	return &cobra.Command{Use: "show", Short: "Show whether this profile is declared a person's or a node's, and whether `deal respond` answers a request for your History cards (the one with the counts of your deals, and the one with a sample of signed checkpoints and no counts); changes nothing", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		p, err := cli.Selected(c)
		if err != nil {
			return err
		}
		s, declared, err := readSHSettings(p)
		if err != nil {
			return err
		}
		result := map[string]any{"declared": declared, "answers": s.answers()}
		if declared {
			result["holder_kind"] = s.HolderKind
		}
		return cli.Output(c, result)
	}}
}
