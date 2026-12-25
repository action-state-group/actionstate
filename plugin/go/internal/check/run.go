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
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// Usage is the command line the plugin is pinned with. The flags are the
// user's policy: they sit in the pin's command, which the core runs unchanged,
// and nothing in the caller's input can set them.
const Usage = "usage: <plugin> [--pack ID] [--limits PROFILE.json] [--unchecked-caps per_action,window] < check-plugin-input.json"

// Run reads one check-plugin-input/v0 object from stdin and writes one
// check-plugin-result/v0 object to stdout. It returns an error, and writes
// no answer, when the input is not a check-plugin-input/v0 object or the flags
// are wrong: the launcher then exits non-zero (the plugin host adds an error object
// of its own, which the core does not read as an answer), which the contract's
// runner records as a plugin that crashed, and refuses the action. Any other
// outcome, a refusal included, is an answer.
func Run(args []string, stdin io.Reader, stdout io.Writer) error {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	packID := fs.String("pack", "", "an embedded pack id")
	limitsFile := fs.String("limits", "", "a policy-profile/v0 file of limits the person set")
	unchecked := fs.String("unchecked-caps", "", "caps periods the person set no limit for: per_action, window, or both")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		return cli.InputError(Usage)
	}
	cfg := Config{PackID: *packID}
	if *limitsFile != "" {
		// The core runs the plugin in the caller's directory, so a relative
		// path would read whichever file of that name is there.
		if !filepath.IsAbs(*limitsFile) {
			return cli.InputError("--limits needs an absolute path")
		}
		b, err := os.ReadFile(*limitsFile)
		if err != nil {
			return cli.InputError("the limits file cannot be read")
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
		return cli.InputError("the input is over the size limit")
	}
	var in cli.CheckInput
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || dec.Decode(&struct{}{}) != io.EOF || validInput(in) != nil || exactMembers(raw) != nil {
		return cli.InputError("the input is not one check-plugin-input/v0 object")
	}
	out, err := Encode(Answer(in, cfg))
	if err != nil {
		return err
	}
	_, err = stdout.Write(out)
	return err
}

var digest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// validInput holds the contract's required members and types (capsule-cli
// deal/go/checkplugin/check-plugin-input-v0.json); unknown members are refused by the
// decoder.
func validInput(in cli.CheckInput) error {
	switch {
	case in.Schema != cli.CheckInputSchema,
		in.Action.Name == "",
		!digest.MatchString(in.Action.PayloadDigest),
		!digest.MatchString(in.Action.ArgvDigest):
		// Identity is not judged: a core-owned profile with no operator set is
		// sent with an empty one, and the check reads neither member.
		return errors.New("a required member is missing or malformed")
	}
	if c := bytes.TrimSpace(in.Context); len(c) > 0 && c[0] != '{' {
		return errors.New("context is not an object")
	}
	return nil
}

// exactMembers holds the contract's member names exactly. encoding/json
// matches names without regard to case, so `Identity` would otherwise decode
// as `identity`.
func exactMembers(raw []byte) error {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		return err
	}
	for _, c := range []struct {
		member  string
		allowed []string
		need    []string
	}{
		{"", []string{"schema", "action", "identity", "context"}, []string{"schema", "action", "identity"}},
		{"action", []string{"name", "payload_digest", "argv_digest", "payload"}, []string{"name", "payload_digest", "argv_digest"}},
		{"identity", []string{"operator", "developer"}, []string{"operator", "developer"}},
	} {
		m := top
		if c.member != "" {
			m = nil
			if err := json.Unmarshal(top[c.member], &m); err != nil {
				return err
			}
		}
		for k := range m {
			if !slices.Contains(c.allowed, k) {
				return errors.New("an unexpected member")
			}
		}
		for _, k := range c.need {
			if _, ok := m[k]; !ok {
				return errors.New("a required member is missing")
			}
		}
		if c.member == "identity" {
			// Empty strings are accepted (see validInput); null or any other type is not.
			for _, k := range c.need {
				if v := bytes.TrimSpace(m[k]); len(v) == 0 || v[0] != '"' {
					return errors.New("an identity member is not a string")
				}
			}
		}
	}
	return nil
}
