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
const GuardUsage = "usage: capsulectl-actionstate guard check [--pack ID] [--limits PROFILE.json] [--unchecked-caps per_action,window] [--matched-capsule-id] < external-check-input.json"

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
// --matched-capsule-id adds matched_capsule_id to dedupe's finding for a
// repeat in another deal, as the engine's flag does (evidencebook#1698); the
// member is the person's own display and is never sealed or sent on.
func GuardCheck(args []string, stdin io.Reader, stdout io.Writer) error {
	fs := flag.NewFlagSet("guard check", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	packID := fs.String("pack", "", "an embedded pack id")
	limitsFile := fs.String("limits", "", "a policy-profile/v0 file of limits the host says the person set")
	unchecked := fs.String("unchecked-caps", "", "caps periods the host says the person set no limit for")
	matchedID := fs.Bool("matched-capsule-id", false, "add the matched record's capsule id to dedupe's repeat in another deal (local only)")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		return errors.New(GuardUsage)
	}
	// Unbounded, as the engine reads it: the caller is the deal check, which
	// sends the input it built.
	raw, err := io.ReadAll(stdin)
	if err != nil {
		return fmt.Errorf("read stdin: %w", err)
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
	var opts []external.Option
	if *matchedID {
		opts = append(opts, external.WithMatchedCapsuleID())
	}
	res, err := external.Check(raw, *packID, limits, periods, opts...)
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

// OneLine is msg as capsule-engine's command writes a refusal: a line break
// (with a carriage return before it, if any) reads "; ", and any other control
// character, C0, DEL, C1 or a Unicode line or paragraph separator, is escaped
// as \uXXXX. An error can carry member names the input chose.
func OneLine(msg string) string {
	msg = strings.ReplaceAll(msg, "\r\n", "\n")
	var b strings.Builder
	for _, r := range msg {
		switch {
		case r == '\n':
			b.WriteString("; ")
		case r < 0x20 || (r >= 0x7f && r <= 0x9f) || r == '\u2028' || r == '\u2029':
			fmt.Fprintf(&b, "\\u%04x", r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// EmitResultV0 is the one --emit value `check` answers.
const EmitResultV0 = "external-check-result/v0"

// CheckUsage is the line a refused `check` command line prints.
const CheckUsage = "usage: capsulectl-actionstate check --emit " + EmitResultV0 + " [--pack ID] [--limits PROFILE.json] [--unchecked-caps per_action,window] [--matched-capsule-id] < external-check-input.json"

// Check is the command a profile's rules_checker pin runs as
// `check --emit external-check-result/v0`: GuardCheck under the name the
// install page pins. The pin states the whole policy, so the arguments after
// --emit are GuardCheck's. Any other --emit value, or none, is refused with
// nothing written.
func Check(args []string, stdin io.Reader, stdout io.Writer) error {
	if len(args) < 2 || args[0] != "--emit" || args[1] != EmitResultV0 {
		return errors.New(CheckUsage)
	}
	return GuardCheck(args[2:], stdin, stdout)
}
