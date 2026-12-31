package deal

import (
	"bytes"
	"encoding/json"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// The yes to a card may come with the call that goes on from it
// (actionstate#4515): `deal settle --sent` for the yes to the payment, and
// `deal check` for the yes to the card before it. It is recorded first, by
// `deal note --kind approval` itself, so every rule of an answer holds, and
// only an answer that goes ahead lets the call go on.

const (
	saidFlag      = "said"
	shownCardFlag = "shown-card"
	approveFlag   = "approve"
)

// approveFirst records the person's yes to the card of check. goOn is false
// where the answer as recorded does not go ahead; it is then printed, and the
// call does nothing more. given is false where no answer came with the call.
func approveFirst(c *cobra.Command, check string) (given, goOn bool, err error) {
	said, _ := c.Flags().GetString(saidFlag)
	card, _ := c.Flags().GetString(shownCardFlag)
	if said == "" && card == "" && check == "" {
		return false, true, nil
	}
	if said == "" || card == "" || check == "" {
		return false, false, cli.InputError("the person's yes comes with its words and its card: give --said with what they said and --shown-card with a file of the card they answered, for the check it was given on")
	}
	var note *cobra.Command
	for _, sibling := range c.Parent().Commands() {
		if sibling.Name() == "note" {
			note = sibling
		}
	}
	deal, _ := c.Flags().GetString("deal")
	var out bytes.Buffer
	note.SetContext(c.Context())
	note.SetOut(&out)
	note.SetErr(c.ErrOrStderr())
	note.InheritedFlags()
	for name, value := range map[string]string{"deal": deal, "kind": "approval", "check": check, "choice": "proceed", saidFlag: said, shownCardFlag: card} {
		if err := note.Flags().Set(name, value); err != nil {
			return false, false, err
		}
	}
	if err := note.RunE(note, nil); err != nil {
		return true, false, err
	}
	var answer struct {
		Proceed bool `json:"proceed"`
	}
	if err := json.Unmarshal(out.Bytes(), &answer); err != nil {
		return true, false, err
	}
	if !answer.Proceed {
		_, err = c.OutOrStdout().Write(out.Bytes())
		return true, false, err
	}
	return true, true, nil
}

// afterYes says that the yes was recorded though the call it came with was
// refused.
func afterYes(given bool, err error) error {
	if !given || err == nil {
		return err
	}
	return cli.InputError(err.Error() + " The person's yes is recorded and stays usable for that check: fix this and run the command again without --said and --shown-card. Nothing may be paid yet.")
}
