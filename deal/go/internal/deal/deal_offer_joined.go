package deal

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// One call records and agrees an order (actionstate#4515): `deal offer` with
// --intent and --opening goes on to seal the request, and with --pack the
// admission and the agreement, each by the command that does it alone, in the
// same order. It stops at the first refusal. Run again, it goes on with the
// same deal: what it wrote is kept beside the offer's file, so no run makes a
// second offer.

const (
	intentFlag  = "intent"
	openingFlag = "opening"
)

// joinedOffer is the deal a joined offer has written, kept in --out's .deal
// file until every step is done.
type joinedOffer struct {
	DealID string `json:"deal_id"`
	Offer  string `json:"offer"`
	File   string `json:"file"`
	// Digests are of the files each finished step was made from: a later run
	// with other ones is another order, or goes through the steps again.
	OfferedFrom   string `json:"offered_from,omitempty"`
	RequestedFrom string `json:"requested_from,omitempty"`
	AnsweredWith  string `json:"answered_with,omitempty"`
	// Requested is set once the request is sealed.
	Requested bool `json:"requested,omitempty"`
	// Answer is what the run that finished printed; a later run prints it.
	Answer map[string]any `json:"answer,omitempty"`
}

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
		// Both are read before anything is sealed.
		for _, path := range []string{intent, opening} {
			if _, err := cli.ReadInput(path); err != nil {
				return err
			}
		}
		marker := out + ".deal"
		var done joinedOffer
		raw, err := os.ReadFile(marker)
		switch {
		case err == nil:
			if err := json.Unmarshal(raw, &done); err != nil || done.DealID == "" {
				return cli.InputError(marker + " is not this command's: choose another --out")
			}
		case errors.Is(err, fs.ErrNotExist):
			var written bytes.Buffer
			stdout := c.OutOrStdout()
			c.SetOut(&written)
			err = alone(c, args)
			c.SetOut(stdout)
			if err != nil {
				return err
			}
			if err := json.Unmarshal(written.Bytes(), &done); err != nil {
				return err
			}
			input, _ := c.Flags().GetString("input")
			if done.OfferedFrom, err = digestOfFiles(input); err != nil {
				return err
			}
			if err := keepJoined(marker, done); err != nil {
				return err
			}
		default:
			return err
		}
		input, _ := c.Flags().GetString("input")
		offered, err := digestOfFiles(input)
		if err != nil {
			return err
		}
		requested, err := digestOfFiles(intent, opening)
		if err != nil {
			return err
		}
		if offered != done.OfferedFrom || done.Requested && requested != done.RequestedFrom {
			return cli.InputError(out + " holds the order of deal " + done.DealID + ", made from another --input, --intent or --opening: nothing was recorded. Give the same files to go on with it, or another --out for another order")
		}
		return finishJoinedOffer(c, done, marker, intent, opening, pack, out)
	}
}

// digestOfFiles is one digest of the named files' octets; "" names no file.
func digestOfFiles(paths ...string) (string, error) {
	h := sha256.New()
	for _, path := range paths {
		var raw []byte
		if path != "" {
			var err error
			if raw, err = cli.ReadInput(path); err != nil {
				return "", err
			}
		}
		fmt.Fprintf(h, "%d:", len(raw))
		h.Write(raw)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func keepJoined(marker string, done joinedOffer) error {
	raw, err := json.Marshal(done)
	if err != nil {
		return err
	}
	return os.WriteFile(marker, raw, 0o600)
}

func finishJoinedOffer(c *cobra.Command, done joinedOffer, marker, intent, opening, pack, out string) error {
	answeredWith, err := digestOfFiles(pack)
	if err != nil {
		return err
	}
	if done.Answer != nil && done.AnsweredWith == answeredWith {
		return cli.Output(c, done.Answer)
	}
	result := map[string]any{"deal_id": done.DealID, "offer": done.Offer, "file": done.File}
	recorded := []string{"offer"}
	stopped := func(step string, err error) error {
		return fmt.Errorf("%w The offer of deal %s is written; %s is not recorded. Fix this and run the same command again: it goes on with this deal and makes no second offer.", err, done.DealID, step)
	}
	if !done.Requested {
		if _, err := runBeside(c, "note", nil, map[string]string{"deal": done.DealID, "kind": "intent", "input": intent, "opening": opening}); err != nil {
			return stopped("the request", err)
		}
		done.Requested = true
		var derr error
		if done.RequestedFrom, derr = digestOfFiles(intent, opening); derr != nil {
			return derr
		}
		if err := keepJoined(marker, done); err != nil {
			return err
		}
	}
	recorded = append(recorded, "request")
	if pack != "" {
		admitted, err := runBeside(c, "admit", nil, map[string]string{"deal": done.DealID, "pack": pack})
		if err != nil {
			return stopped("the admission", err)
		}
		if admitted["verdict"] != "GO" {
			result["recorded"], result["admission"] = recorded, admitted
			return cli.Output(c, result)
		}
		recorded, result["admission"] = append(recorded, "admission"), admitted
		var body struct {
			To *string `json:"to"`
		}
		input, _ := c.Flags().GetString("input")
		raw, err := cli.ReadInput(input)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(raw, &body); err != nil {
			return err
		}
		// With a key to send to, the other side agrees first.
		if body.To == nil {
			agreed, err := runBeside(c, "agree", []string{done.Offer}, map[string]string{"out": out + ".agreement"})
			if err != nil {
				return stopped("the agreement", err)
			}
			recorded, result["agreement"] = append(recorded, "agreement"), agreed
		} else {
			result["next"] = "send " + done.File + " to the other side; agree once their agreement arrives (`deal receive`, then `deal agree`)"
		}
	}
	result["recorded"] = recorded
	done.Answer, done.AnsweredWith = result, answeredWith
	if err := keepJoined(marker, done); err != nil {
		return err
	}
	return cli.Output(c, result)
}

// runBeside runs another deal command as typed with these flags, and returns
// what it printed.
func runBeside(c *cobra.Command, name string, args []string, flags map[string]string) (map[string]any, error) {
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
			return nil, err
		}
	}
	// The arguments as cobra holds them: the store of an offer is found by
	// its first one.
	if err := other.Flags().Parse(append([]string{"--"}, args...)); err != nil {
		return nil, err
	}
	if err := other.RunE(other, args); err != nil {
		// What it printed says why, and the next step.
		if _, werr := c.OutOrStdout().Write(out.Bytes()); werr != nil {
			return nil, errors.Join(err, werr)
		}
		return nil, err
	}
	answer := map[string]any{}
	if err := json.Unmarshal(out.Bytes(), &answer); err != nil {
		return nil, err
	}
	return answer, nil
}
