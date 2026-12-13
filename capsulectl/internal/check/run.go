// SPDX-License-Identifier: Apache-2.0

package check

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/action-state-group/capsule-cli/cli"
)

// Usage is the command line the plugin is pinned with. The flags are the
// user's policy: they sit in the pin's command, which the core runs unchanged,
// and nothing in the caller's input can set them.
const Usage = "usage: <plugin> [--pack ID] [--limits PROFILE.json] [--unchecked-caps per_action,window] < check-plugin-input.json"

// Run reads one check-plugin-input/v0 object from stdin and writes one
// check-plugin-result/v0 object to stdout. It returns an error, and writes
// nothing, when the input is not a check-plugin-input/v0 object or the flags
// are wrong: the contract's runner records a non-zero exit as a plugin that
// crashed, and refuses the action. Any other outcome, a refusal included, is
// an answer.
func Run(args []string, stdin io.Reader, stdout io.Writer) error {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	packID := fs.String("pack", "", "an embedded pack id")
	limitsFile := fs.String("limits", "", "a policy-profile/v0 file of limits the person set")
	unchecked := fs.String("unchecked-caps", "", "caps periods the person set no limit for: per_action, window, or both")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		return errors.New(Usage)
	}
	cfg := Config{PackID: *packID}
	if *limitsFile != "" {
		b, err := os.ReadFile(*limitsFile)
		if err != nil {
			return errors.New("the limits file cannot be read")
		}
		cfg.Limits = b
	}
	if *unchecked != "" {
		cfg.UncheckedCaps = strings.Split(*unchecked, ",")
	}
	raw, err := io.ReadAll(io.LimitReader(stdin, MaxInput+1))
	if err != nil {
		return fmt.Errorf("read stdin: %w", err)
	}
	if len(raw) > MaxInput {
		return errors.New("the input is over the size limit")
	}
	var in cli.CheckInput
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || dec.More() || in.Schema != cli.CheckInputSchema {
		return errors.New("the input is not one check-plugin-input/v0 object")
	}
	out, err := Encode(Answer(in, cfg))
	if err != nil {
		return err
	}
	_, err = stdout.Write(out)
	return err
}
