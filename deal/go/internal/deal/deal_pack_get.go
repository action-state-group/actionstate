// SPDX-License-Identifier: Apache-2.0

package deal

// `deal pack get` (actionstate#4231): a published rules pack is saved and shown
// for approval without a download. The pack's bytes are embedded here, copies
// of packs/ that TestEmbeddedRulesPacksAreThePublishedOnes keeps.

import (
	"bytes"
	_ "embed"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/spf13/cobra"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

var (
	//go:embed assets/packs/admission-retail.json
	retailPackBytes []byte
	//go:embed assets/packs/admission-business.json
	businessPackBytes []byte
)

var embeddedPacks = map[string][]byte{"retail": retailPackBytes, "business": businessPackBytes}

func dealPackGetCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "get retail|business",
		Short: "Save a published rules pack and show its card (approves nothing)",
		Long: `Save the retail or the business rules pack this program was released with,
and show the card the person approves. Nothing is downloaded and nothing is
approved: to approve, run ` + "`deal pack approve --pack PATH`" + `. A file already there
with other contents is left as it is.`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			raw, ok := embeddedPacks[args[0]]
			if !ok {
				return cli.InputError("the rules pack is retail or business, not " + args[0])
			}
			p, err := retailPackOf(raw)
			if err != nil {
				return err
			}
			path, _ := c.Flags().GetString("out")
			if path == "" {
				home, err := os.UserHomeDir()
				if err != nil {
					return err
				}
				path = filepath.Join(home, ".local", "share", "capsule-deal", "admission-"+args[0]+".json")
			}
			if os.IsPathSeparator(path[len(path)-1]) {
				return cli.InputError("--out names the file to write, not a directory: " + path)
			}
			if err := keepPack(path, raw); err != nil {
				return err
			}
			return cli.Output(c, map[string]any{ //nolint:antislop // the command's JSON answer, as the other pack commands print theirs
				"pack_id": p.ID, "pack_digest": p.Digest, "path": path,
				// Sherlock's words (#4231).
				"rules_pack": "Rules pack: " + p.ID + ". This is the pack this program was released with.",
				"saved":      "Saved to " + path + ".",
				"card":       retailPackCard(p),
				"next":       "Nothing is approved yet. To approve, run: capsulectl deal pack approve --pack " + shellWord(path),
			})
		},
	}
	cmd.Flags().String("out", "", "Where to save the pack (`FILE`; default ~/.local/share/capsule-deal/admission-NAME.json)")
	return cmd
}

// plainShellWord is a path a shell reads as one word as it stands.
var plainShellWord = regexp.MustCompile(`^[A-Za-z0-9_./:@%+=,-]+$`)

// shellWord is path as one word of the command the person copies.
func shellWord(path string) string {
	if plainShellWord.MatchString(path) {
		return path
	}
	return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
}

// keepPack writes raw at path, whole or not at all. A file already there is
// kept when it holds raw, and refused otherwise.
func keepPack(path string, raw []byte) error {
	held, err := os.ReadFile(path)
	switch {
	case err == nil && bytes.Equal(held, raw):
		return nil
	case err == nil:
		return cli.InputError("A different file is already at " + path + ". Nothing was written. Choose another place with --out.")
	case !errors.Is(err, fs.ErrNotExist):
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".pack-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	_, err = tmp.Write(raw)
	if err := errors.Join(err, tmp.Chmod(0o644), tmp.Close()); err != nil {
		return err
	}
	// A link, not a rename: it fails on a file that appeared meanwhile.
	return os.Link(tmp.Name(), path)
}
