// SPDX-License-Identifier: Apache-2.0

package check

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/action-state-group/capsule-engine/go/guard/external"
)

// GuardUsage is the line a refused command line prints.
const GuardUsage = "usage: <plugin> guard check [--pack ID] [--limits PROFILE.json] [--unchecked-caps per_action,window] [--matched-capsule-id] < external-check-input.json"

// GuardCheck is capsule-engine's `guard check` as the launcher answers it: one
// external-check-input/v0 on stdin, one external-check-result/v0 on stdout,
// through the same guard/external.Check. A profile's rules_checker pin with no
// `protocol` runs it, and `deal check` reads it as it reads the engine's, with
// the finding figures a check-plugin/v0 answer cannot carry
// (evidencebook#1694). It takes the engine command's arguments, resolves a
// relative --limits path as the engine does (this command's caller, unlike a
// check-plugin's, states the whole policy in the pin), and returns an error
// with nothing written when it cannot answer.
//
// --matched-capsule-id is accepted and adds nothing: the pinned engine has no
// matched-record id, and `deal check` appends the flag to any `guard check`.
func GuardCheck(args []string, stdin io.Reader, stdout io.Writer) error {
	fs := flag.NewFlagSet("guard check", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	packID := fs.String("pack", "", "an embedded pack id")
	limitsFile := fs.String("limits", "", "a policy-profile/v0 file of limits the host says the person set")
	unchecked := fs.String("unchecked-caps", "", "caps periods the host says the person set no limit for")
	fs.Bool("matched-capsule-id", false, "accepted; this build names no matched record")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		return errors.New(GuardUsage)
	}
	raw, err := io.ReadAll(io.LimitReader(stdin, MaxInput+1))
	if err != nil {
		return fmt.Errorf("read stdin: %w", err)
	}
	if len(raw) > MaxInput {
		return errors.New("the input is over the size limit")
	}
	var limits []byte
	if *limitsFile != "" {
		// As the engine: the file is opened only once the input and the pack
		// are accepted. An empty profile is refused at exactly that step.
		if _, err := external.Check(raw, *packID, []byte{}, nil); !errors.Is(err, external.ErrLimitsProfile) {
			return err
		}
		if limits, err = os.ReadFile(*limitsFile); err != nil {
			return errors.New("the limits file cannot be read")
		}
	}
	var periods []string
	if *unchecked != "" {
		periods = strings.Split(*unchecked, ",")
	}
	res, err := external.Check(raw, *packID, limits, periods)
	if err != nil {
		return err
	}
	out, err := json.Marshal(res)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, string(out))
	return err
}
