package deal

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// One call records and agrees an order (actionstate#4515): `deal offer` with
// --intent and --opening goes on to seal the request, and with --pack the
// admission and the agreement, each by the command that does it alone, in the
// same order. It stops at the first refusal and names the commands left: the
// deal's records say where it is, and nothing else is kept to resume from.

const (
	intentFlag  = "intent"
	openingFlag = "opening"
)

func joinOffer(cmd *cobra.Command) {
	alone := cmd.RunE
	cmd.Flags().String(intentFlag, "", "With --opening: the request's JSON file, sealed right after the offer as `deal note --kind intent` does")
	cmd.Flags().String(openingFlag, "", "With --intent: the opening's JSON file")
	cmd.Flags().String("pack", "", "With --intent: the approved pack, to seal the admission and, when the offer names no key, the agreement too")
	cmd.RunE = func(c *cobra.Command, args []string) error {
		intent, _ := c.Flags().GetString(intentFlag)
		opening, _ := c.Flags().GetString(openingFlag)
		pack, _ := c.Flags().GetString("pack")
		if intent == "" && opening == "" && pack == "" {
			return alone(c, args)
		}
		out, _ := c.Flags().GetString("out")
		if intent == "" || opening == "" || out == "" {
			return cli.InputError("to record the order in one call give --intent and --opening together, and --out for the offer's file (--pack adds the admission and agreement)")
		}
		// All are read before anything is sealed.
		for _, path := range []string{intent, opening, pack} {
			if path == "" {
				continue
			}
			if _, err := cli.ReadInput(path); err != nil {
				return err
			}
		}
		// The agreement's file is refused before anything is sealed, as --out
		// is: found later, the agreement would be sealed and not written.
		if file := out + ".agreement"; pack != "" {
			if _, err := os.Lstat(file); err == nil {
				return cli.InputError(file + " exists: --out names a new file, and the agreement is written beside it")
			} else if !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
		var written bytes.Buffer
		stdout := c.OutOrStdout()
		c.SetOut(&written)
		err := alone(c, args)
		c.SetOut(stdout)
		if err != nil {
			// What it printed says why, and the next step.
			_, werr := stdout.Write(written.Bytes())
			return errors.Join(err, werr)
		}
		var offer struct {
			DealID string `json:"deal_id"`
			Offer  string `json:"offer"`
			File   string `json:"file"`
			Note   string `json:"note"`
			Unread string `json:"statement_note"`
		}
		if err := json.Unmarshal(written.Bytes(), &offer); err != nil {
			return err
		}
		input, _ := c.Flags().GetString("input")
		raw, err := cli.ReadInput(input)
		if err != nil {
			return err
		}
		var body struct {
			To *string `json:"to"`
		}
		if err := json.Unmarshal(raw, &body); err != nil {
			return err
		}
		request := fmt.Sprintf("deal note --deal %s --kind intent --input %s --opening %s", offer.DealID, shellName(intent), shellName(opening))
		admission := fmt.Sprintf("deal admit --deal %s --pack %s", offer.DealID, shellName(pack))
		agreement := fmt.Sprintf("deal agree %s --out %s", offer.Offer, shellName(out+".agreement"))
		var left []string
		if pack != "" {
			left = []string{request, admission}
			// With a key to send to, the other side agrees first.
			if body.To == nil {
				left = append(left, agreement)
			}
		} else {
			left = []string{request}
		}
		stopped := func(step string, err error) error {
			return fmt.Errorf("%w The offer of deal %s is written; %s is not recorded. Fix this and go on with: `%s`.", err, offer.DealID, step, strings.Join(left, "`, then `"))
		}
		result := joinedResult{DealID: offer.DealID, Offer: offer.Offer, File: offer.File, Note: offer.Note, StatementNote: offer.Unread}
		recorded := []string{"offer"}
		if _, err := runBeside(c, "note", nil, map[string]string{"deal": offer.DealID, "kind": "intent", "input": intent, "opening": opening}); err != nil {
			return stopped("the request", err)
		}
		recorded, left = append(recorded, "request"), left[1:]
		if pack != "" {
			admitted, err := runBeside(c, "admit", nil, map[string]string{"deal": offer.DealID, "pack": pack})
			if err != nil {
				return stopped("the admission", err)
			}
			result.Admission = admitted.raw
			if admitted.Verdict == "GO" {
				recorded, left = append(recorded, "admission"), left[1:]
				if body.To == nil {
					agreed, err := runBeside(c, "agree", []string{offer.Offer}, map[string]string{"out": out + ".agreement"})
					if err != nil {
						return stopped("the agreement", err)
					}
					recorded, result.Agreement = append(recorded, "agreement"), agreed.raw
					result.Note = "this offer names no key, so there is nothing to send: it is agreed and stays with you"
				} else {
					result.Next = "send " + offer.File + " to the other side; agree once their agreement arrives (`deal receive`, then `deal agree`)"
				}
			}
		}
		result.Recorded = recorded
		return cli.Output(c, result)
	}
}

// joinedResult is what a joined order prints.
type joinedResult struct {
	DealID    string          `json:"deal_id"`
	Offer     string          `json:"offer"`
	File      string          `json:"file"`
	Recorded  []string        `json:"recorded"`
	Admission json.RawMessage `json:"admission,omitempty"`
	Agreement json.RawMessage `json:"agreement,omitempty"`
	Next      string          `json:"next,omitempty"`
	// Note is the offer's own: set when it names no key, so is not sent.
	Note string `json:"note,omitempty"`
	// StatementNote is the offer's warning about a payment it does not read.
	StatementNote string `json:"statement_note,omitempty"`
}

// besideAnswer is what a command run beside another printed, and its verdict
// where it gives one.
type besideAnswer struct {
	Verdict string `json:"verdict"`
	raw     json.RawMessage
}

// runBeside runs another deal command as typed with these flags, and returns
// what it printed.
func runBeside(c *cobra.Command, name string, args []string, flags map[string]string) (besideAnswer, error) {
	var other *cobra.Command
	for _, sibling := range c.Parent().Commands() {
		if sibling.Name() == name {
			other = sibling
		}
	}
	var out bytes.Buffer
	other.SetContext(c.Context())
	other.SetOut(&out)
	other.SetErr(c.ErrOrStderr())
	other.InheritedFlags()
	for flag, value := range flags {
		if err := other.Flags().Set(flag, value); err != nil {
			return besideAnswer{}, err
		}
	}
	// The arguments as cobra holds them: the store of an offer is found by
	// its first one.
	if err := other.Flags().Parse(append([]string{"--"}, args...)); err != nil {
		return besideAnswer{}, err
	}
	if err := other.RunE(other, args); err != nil {
		// What it printed says why, and the next step.
		if _, werr := c.OutOrStdout().Write(out.Bytes()); werr != nil {
			return besideAnswer{}, errors.Join(err, werr)
		}
		return besideAnswer{}, err
	}
	answer := besideAnswer{raw: out.Bytes()}
	if err := json.Unmarshal(answer.raw, &answer); err != nil {
		return besideAnswer{}, err
	}
	return answer, nil
}
