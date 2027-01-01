// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"errors"
	"path/filepath"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// sayAlteredRefusal prints the result object of a refusal nothing can repair:
// the core's sentences for a conflict, then what to do before money goes again.
// Any other error is returned as it is.
func sayAlteredRefusal(c *cobra.Command, p cli.Profile, err error) error {
	var r *alteredRefusal
	if !errors.As(err, &r) || !r.fact.NoRepair {
		return err
	}
	result := cli.FailureResult(err)
	delete(result, "spec_version") // cli.Output sets it
	if command := p.RulesChecker.Command; len(command) > 0 {
		result["policy"] = map[string]string{"name": filepath.Base(command[0])}
	}
	out := cli.Speak(result, p, func(w cli.Wording) cli.Narration {
		return cli.Narration{Voice: cli.VoiceError, Hold: true, Say: cli.Lines(w.Line("say.error."+cli.ErrorPhase(c), nil),
			w.Line("say.error.cause.conflict", nil), dealapi.CheckFirst(r.fact.HeldBySeller))}
	})
	if oerr := cli.Output(c, out); oerr != nil {
		return errors.Join(err, oerr)
	}
	return err
}
