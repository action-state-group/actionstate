package book

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/action-state-group/actionstate/engine/go/pack"
	"github.com/action-state-group/actionstate/report/go"
	"github.com/action-state-group/actionstate/report/viewer/go/emitter"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// packSourceHelp says which sources the two verbs take.
const packSourceHelp = "SOURCE is an after-the-fact pack source (a pack-source.yaml whose scope is after_the_fact)."

// packHost answers the compiler's two questions in this process, so compiling
// asks no capsulectl binary: the cards `report cards` prints, and the check
// `report check-wording` makes.
func packHost() pack.Host {
	return pack.Host{
		Cards: func() ([]string, error) { return report.Cards(), nil },
		CheckWording: func(words []byte, digest string) error {
			entries, err := emitter.CheckWordingPack(emitter.Wording{Pack: string(words), SHA256: digest})
			if err != nil {
				return fmt.Errorf("wording.en.json: %w", err)
			}
			if unread := emitter.UnreadReportViewKeys(entries); len(unread) > 0 {
				return errors.New("wording.en.json: the pack carries keys the report views do not read: " + quotedKeys(unread))
			}
			return nil
		},
	}
}

// packCommands is `pack validate SOURCE` and `pack compile SOURCE --out DIR`.
// Neither reads a profile or opens a book.
func packCommands() *cobra.Command {
	parent := &cobra.Command{Use: "pack", Short: "Check or compile a Terms Pack source"}
	validate := &cobra.Command{
		Use:   "validate SOURCE",
		Short: "Check a pack source and list every problem; writes nothing",
		Long:  "Check a pack source and list every problem; writes nothing. " + packSourceHelp,
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if _, err := validPackSource(c, args[0]); err != nil {
				return err
			}
			return cli.Output(c, json.RawMessage(pack.ValidationJSON(nil)))
		},
	}
	compile := &cobra.Command{
		Use:   "compile SOURCE --out DIR",
		Short: "Compile a pack source and write the compiled pack to DIR; writes nothing if the source has a problem",
		Long: "Compile a pack source and write the compiled pack to DIR; writes nothing if the source has a problem. " + packSourceHelp +
			" DIR must be inside the current directory, at least two path segments deep; the compiled files cite that path.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			out, _ := c.Flags().GetString("out")
			if out == "" {
				return cli.InputError("--out is required")
			}
			compiled, err := validPackSource(c, args[0])
			if err != nil {
				return err
			}
			dir, rel, err := pack.ResolveOutDir(".", out)
			if err != nil {
				return cli.InputError(err.Error())
			}
			summary, err := compiled.Write(dir, rel)
			var io *fs.PathError
			switch {
			case errors.As(err, &io):
				return err
			case err != nil:
				return refusePackSource(c, []string{err.Error()})
			}
			return cli.Output(c, json.RawMessage(summary.JSON()))
		},
	}
	compile.Flags().String("out", "", "The directory to write the compiled pack into")
	parent.AddCommand(validate, compile)
	return parent
}

// validPackSource reads and validates the source, refusing one with a problem.
func validPackSource(c *cobra.Command, path string) (pack.Compiled, error) {
	text, err := cli.ReadInput(path)
	if err != nil {
		return pack.Compiled{}, err
	}
	compiled, issues, err := pack.ValidateSourceWith(text, packHost())
	if err != nil {
		issues = []string{err.Error()}
	}
	if len(issues) > 0 {
		return pack.Compiled{}, refusePackSource(c, issues)
	}
	return compiled, nil
}

// refusePackSource is the refusal of a source with problems. Each problem can
// quote the file's text, so the list goes to the error line and the stdout
// object is the same for every refused source: the file chooses neither its
// text nor a count in it (R2 of capsule-evidence#1038), as
// refuseUnreadWordingKeys does.
func refusePackSource(c *cobra.Command, issues []string) error {
	err := cli.Hint(cli.ErrInput, fmt.Sprintf("the pack source has %d problem(s): %s", len(issues), strings.Join(issues, "; ")))
	safe := cli.Hint(cli.ErrInput, "the pack source has problems; they are on the error line: correct the source and run the command again")
	narration := cli.Narration{Voice: cli.VoiceError, Hold: true, Say: "The pack source has problems. The list is on the error line."}
	if werr := cli.Output(c, cli.Narrate(map[string]any{"error": cli.SafeError(safe)}, narration)); werr != nil {
		return errors.Join(err, werr)
	}
	return err
}
