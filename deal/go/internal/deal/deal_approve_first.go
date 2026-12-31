package deal

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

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
	// Blank words are no yes: a note would record them as the agent's card.
	if strings.TrimSpace(said) == "" || card == "" || check == "" {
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

// afterYes says that the yes was recorded though the call it came with did
// not finish, and that it is run again without the answer's flags: an answered
// check takes no second yes, which would stop the run before it recovers a
// committed send. The error keeps its kind.
func afterYes(given bool, err error) error {
	if !given || err == nil {
		return err
	}
	rest := " Nothing may be paid yet."
	if errors.Is(err, cli.ErrPending) {
		rest = ""
	}
	return fmt.Errorf("%w The person's yes is recorded and stays usable for that check: run the command again without --approve, --said and --shown-card.%s", err, rest)
}
