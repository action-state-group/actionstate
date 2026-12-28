// SPDX-License-Identifier: BSD-3-Clause

package deal

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/action-state-group/actionstate/engine/go/admission"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// dealAdmissionCommand is `deal admission evaluate`: the engine's `admission
// evaluate` for a person who has the deal plugin and no capsule-engine command
// (actionstate#3882). It reads no store and prints the engine's own bytes.
func dealAdmissionCommand() *cobra.Command {
	group := &cobra.Command{Use: "admission", Short: "Decide whether to admit the other side of a deal"}
	cmd := &cobra.Command{Use: "evaluate", Short: "Run an admission pack on the other side and print the decision", Long: "Runs an admission pack over what you know about the other side and prints the decision, one JSON line. " +
		"Give --admit to seal it: the line then holds the admit body, which `deal admit --input` reads. It reads no store and writes nothing.", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		packPaths, _ := c.Flags().GetStringArray("pack")
		packID, _ := c.Flags().GetString("pack-id")
		digest, _ := c.Flags().GetString("digest")
		inputPath, _ := c.Flags().GetString("input")
		admitPath, _ := c.Flags().GetString("admit")
		packs, err := admissionPacks(c, packPaths, packID, digest, admitPath)
		if err != nil {
			return err
		}
		var input []byte
		if inputPath == "" || inputPath == "-" {
			// A failed read of standard input is a failed operation, not a
			// refused input.
			if input, err = io.ReadAll(c.InOrStdin()); err != nil {
				return fmt.Errorf("reading standard input: %w", err)
			}
		} else if input, err = os.ReadFile(inputPath); err != nil {
			return cli.InputError("--input: " + err.Error())
		}
		var admit func() ([]byte, error)
		if admitPath != "" {
			admit = func() ([]byte, error) { return os.ReadFile(admitPath) }
		}
		out, d, err := admission.EvaluateJSON(packs, input, admit)
		if err != nil {
			var own admission.InternalError
			if errors.As(err, &own) {
				return err
			}
			return cli.InputError(err.Error())
		}
		for _, line := range admission.PlaceholderWarnings(packs, d) {
			fmt.Fprintln(c.ErrOrStderr(), "capsulectl deal: "+line)
		}
		_, err = c.OutOrStdout().Write(out)
		return err
	}}
	cmd.Flags().StringArray("pack", nil, "The admission `PACK` (pack-definition.json); twice composes two packs, baseline first")
	cmd.Flags().String("pack-id", "", "The pack_id the pack must have (with --digest)")
	cmd.Flags().String("digest", "", "The definition_digest the pack must have (with --pack-id)")
	cmd.Flags().String("input", "", "The inputs as a JSON `FILE`; standard input when empty or -")
	cmd.Flags().String("admit", "", "Your admit refs as a JSON `FILE`; the decision then holds the admit body")
	group.AddCommand(cmd)
	return group
}

// admissionPacks loads the packs named, with the refusals capsule-engine makes.
func admissionPacks(c *cobra.Command, paths []string, packID, digest, admitPath string) ([]*admission.Pack, error) {
	// A pin flag given with an empty value is refused, not read as no pin.
	for _, name := range []string{"pack-id", "digest"} {
		if f := c.Flags().Lookup(name); f.Changed && f.Value.String() == "" {
			return nil, cli.InputError("--" + name + " is empty")
		}
	}
	switch {
	case len(paths) == 0:
		return nil, cli.InputError("--pack is required")
	case (packID == "") != (digest == ""):
		return nil, cli.InputError("--pack-id and --digest go together")
	case len(paths) > 1 && packID != "":
		return nil, cli.InputError("--pack-id and --digest pin one pack; give one --pack")
	case len(paths) > 1 && admitPath != "":
		return nil, cli.InputError("--admit seals one pack's decision; give one --pack")
	}
	var packs []*admission.Pack
	for _, path := range paths {
		src, err := os.ReadFile(path)
		if err != nil {
			return nil, cli.InputError("--pack: " + err.Error())
		}
		var p *admission.Pack
		if packID != "" {
			p, err = admission.LoadPinned(src, packID, digest)
		} else {
			p, err = admission.Load(src)
		}
		if err != nil {
			return nil, cli.InputError(err.Error())
		}
		packs = append(packs, p)
	}
	if err := admission.Composable(packs); err != nil {
		return nil, cli.InputError(err.Error())
	}
	return packs, nil
}
