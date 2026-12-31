package deal

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// An option that is asked for only is taken after an answer named it for the
// deal: what each command says is read for those names, and they are kept
// beside the profile (actionstate#4567).

const surfaceNamedFile = "surface-named.json"

var namedOption = regexp.MustCompile(`--([a-z][a-z0-9-]+)`)

// askedOptions are every option some command takes only when asked for.
func askedOptions() []string {
	var out []string
	for _, names := range surfaceAsked {
		out = append(out, strings.Fields(names)...)
	}
	return out
}

// nameAsked keeps, for every command under c, the asked-for options it names
// in what it writes or refuses with.
func nameAsked(c *cobra.Command) {
	for _, child := range c.Commands() {
		nameAsked(child)
	}
	run := c.RunE
	if run == nil {
		return
	}
	c.RunE = func(c *cobra.Command, args []string) error {
		out, errOut := c.OutOrStdout(), c.ErrOrStderr()
		var said bytes.Buffer
		c.SetOut(io.MultiWriter(out, &said))
		c.SetErr(io.MultiWriter(errOut, &said))
		defer func() { c.SetOut(out); c.SetErr(errOut) }()
		err := run(c, args)
		if err != nil {
			said.WriteString(cli.SafeError(err))
		}
		return errors.Join(err, keepNamed(c, said.String()))
	}
}

// onlyWhenNamed makes c refuse an asked-for option no answer named.
func onlyWhenNamed(c *cobra.Command, asked []string) {
	run := c.RunE
	c.RunE = func(c *cobra.Command, args []string) error {
		path, named, err := namedOptions(c)
		if err != nil {
			return err
		}
		id := dealOfCommand(c)
		for _, name := range asked {
			if c.Flags().Changed(name) && !slices.Contains(named[id], name) && !slices.Contains(named[""], name) {
				return cli.InputError("--" + name + " is taken only after an answer named it, and none in " + filepath.Base(path) + " has")
			}
		}
		return run(c, args)
	}
}

func dealOfCommand(c *cobra.Command) string {
	id, err := c.Flags().GetString("deal")
	if err != nil {
		return ""
	}
	return id
}

// namedOptions are the options named so far, by deal ("" where the command
// that named one had none).
func namedOptions(c *cobra.Command) (string, map[string][]string, error) {
	named := map[string][]string{}
	profile, err := c.Flags().GetString("profile")
	if err != nil || profile == "" {
		return surfaceNamedFile, named, nil
	}
	at, err := cli.ProfilePath(profile)
	if err != nil {
		return "", nil, err
	}
	path := filepath.Join(filepath.Dir(at), profile+"."+surfaceNamedFile)
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return path, named, nil
	}
	if err != nil {
		return "", nil, err
	}
	return path, named, json.Unmarshal(raw, &named)
}

func keepNamed(c *cobra.Command, said string) error {
	asked := askedOptions()
	var found []string
	for _, m := range namedOption.FindAllStringSubmatch(said, -1) {
		if slices.Contains(asked, m[1]) {
			found = append(found, m[1])
		}
	}
	if len(found) == 0 {
		return nil
	}
	path, named, err := namedOptions(c)
	if err != nil || path == surfaceNamedFile {
		return err
	}
	id := dealOfCommand(c)
	named[id] = append(named[id], found...)
	slices.Sort(named[id])
	named[id] = slices.Compact(named[id])
	raw, err := json.Marshal(named)
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o600)
}
