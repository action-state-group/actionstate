package deal

import (
	"github.com/action-state-group/capsule-cli/cli"
	"github.com/spf13/cobra"
)

// dealWitnessCommand prints the hosted witness `deal init` points a new
// profile at, so a host reads it from this build instead of keeping a copy
// of its address and key (evidencebook#1243). It reads no profile and
// contacts no one.
func dealWitnessCommand() *cobra.Command {
	return &cobra.Command{Use: "witness", Short: "Print the default witness this build uses: its endpoint and public key (expert; reads no profile, contacts no one)", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		return cli.Output(c, DealDefaultWitnessInfo())
	}}
}

// DealDefaultWitnessInfo is dealWitnessCommand's output: the default witness
// this build uses, its endpoint and its public key (never a seed or secret).
// The witness is run by Action State, so it is not independent of the profile
// that points at it (see DealDefaultWitness).
func DealDefaultWitnessInfo() map[string]any {
	return map[string]any{
		"witness_endpoint":   DealDefaultWitness,
		"witness_public_key": DealDefaultWitnessKey,
		"note":               "The default witness this build uses when a deal profile is created without --no-witness. The key is the witness's public key.",
	}
}
