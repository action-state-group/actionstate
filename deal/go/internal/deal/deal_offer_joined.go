package deal

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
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
	// Written is set once the offer's file is written. Without it the offer is
	// sealed and the run stopped there: the offer resumes it.
	Written bool `json:"written,omitempty"`
	// Digests are of what each step was made from: a later run
	// with other ones is another order, or goes through the steps again.
	OfferedFrom   string `json:"offered_from,omitempty"`
	RequestedFrom string `json:"requested_from,omitempty"`
	AnsweredWith  string `json:"answered_with,omitempty"`
	// Requested is set once the request is sealed.
	Requested bool `json:"requested,omitempty"`
	// Admission is what the admission of the pack AdmittedWith answered, and
	// Agreeing says the agreement was begun with no file in its place: a run
	// that stops after either does not repeat them.
	Admission    map[string]any `json:"admission,omitempty"`
	AdmittedWith string         `json:"admitted_with,omitempty"`
	Agreeing     bool           `json:"agreeing,omitempty"`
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
		offered, err := offeredFrom(c)
		if err != nil {
			return err
		}
		var done joinedOffer
		raw, err := os.ReadFile(marker)
		switch {
		case err == nil:
			if err := json.Unmarshal(raw, &done); err != nil || done.DealID == "" {
				return cli.InputError(marker + " is not this command's: choose another --out")
			}
		case !errors.Is(err, fs.ErrNotExist):
			return err
		}
		if done.DealID != "" && offered != done.OfferedFrom {
			return otherOrder(out, done.DealID)
		}
		if !done.Written {
			// Kept as soon as the offer is sealed, before its file is written,
			// so a run that stops there goes on with the same offer.
			ctx := c.Context()
			c.SetContext(context.WithValue(ctx, offerSealedKey{}, func(dealID, digest string) error {
				return keepJoined(marker, joinedOffer{DealID: dealID, Offer: digest, File: out, OfferedFrom: offered})
			}))
			var written bytes.Buffer
			stdout := c.OutOrStdout()
			c.SetOut(&written)
			err = alone(c, args)
			c.SetOut(stdout)
			c.SetContext(ctx)
			if err != nil {
				// What it printed says why, and the next step.
				_, werr := stdout.Write(written.Bytes())
				return errors.Join(err, werr)
			}
			if err := json.Unmarshal(written.Bytes(), &done); err != nil {
				return err
			}
			done.OfferedFrom, done.Written = offered, true
			if err := keepJoined(marker, done); err != nil {
				return err
			}
		}
		requested, err := digestOfFiles(intent, opening)
		if err != nil {
			return err
		}
		if done.Requested && requested != done.RequestedFrom {
			return otherOrder(out, done.DealID)
		}
		return finishJoinedOffer(c, done, marker, intent, opening, requested, pack, out)
	}
}

// offerSealedKey carries what a joined offer keeps once the offer is sealed.
type offerSealedKey struct{}

func otherOrder(out, dealID string) error {
	return cli.InputError(out + " holds the order of deal " + dealID + ", made from another --input, --intent or --opening: nothing was recorded. Give the same files to go on with it, or another --out for another order")
}

// offeredFrom is one digest of the input and the flags that change the offer.
func offeredFrom(c *cobra.Command) (string, error) {
	input, _ := c.Flags().GetString("input")
	files, err := digestOfFiles(input)
	if err != nil {
		return "", err
	}
	counterTo, _ := c.Flags().GetString("counter-to")
	forums, _ := c.Flags().GetStringArray("forum")
	with, _ := c.Flags().GetString("with")
	return v1Request([]byte(files), []byte(counterTo), []byte(strings.Join(forums, "\x00")), []byte(with)), nil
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
	// Replaced whole: a run that stops never leaves half of it.
	if err := os.WriteFile(marker+".new", raw, 0o600); err != nil {
		return err
	}
	return os.Rename(marker+".new", marker)
}

func finishJoinedOffer(c *cobra.Command, done joinedOffer, marker, intent, opening, requested, pack, out string) error {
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
		// Kept before the request is sealed: a run that stops in between finds
		// the deal open, and these files are the ones that opened it.
		before := done.RequestedFrom
		done.RequestedFrom = requested
		if err := keepJoined(marker, done); err != nil {
			return err
		}
		_, err := runBeside(c, "note", nil, map[string]string{"deal": done.DealID, "kind": "intent", "input": intent, "opening": opening})
		if errors.Is(err, errDealAlreadyOpen) && before == requested {
			err = nil
		}
		if err != nil {
			if errors.Is(err, errDealAlreadyOpen) {
				done.RequestedFrom = before
				err = errors.Join(err, keepJoined(marker, done))
			}
			return stopped("the request", err)
		}
		done.Requested = true
		if err := keepJoined(marker, done); err != nil {
			return err
		}
	}
	recorded = append(recorded, "request")
	if pack != "" {
		admitted := done.Admission
		if done.AdmittedWith != answeredWith {
			var err error
			if admitted, err = runBeside(c, "admit", nil, map[string]string{"deal": done.DealID, "pack": pack}); err != nil {
				return stopped("the admission", err)
			}
			if admitted["verdict"] == "GO" {
				done.Admission, done.AdmittedWith = admitted, answeredWith
				if err := keepJoined(marker, done); err != nil {
					return err
				}
			}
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
			file := out + ".agreement"
			_, statErr := os.Lstat(file)
			if statErr != nil && !errors.Is(statErr, fs.ErrNotExist) {
				return statErr
			}
			agreed := map[string]any{"file": file}
			// The file of a run that stopped after writing it is the agreement.
			if !done.Agreeing || statErr != nil {
				done.Agreeing = statErr != nil
				if err := keepJoined(marker, done); err != nil {
					return err
				}
				if agreed, err = runBeside(c, "agree", []string{done.Offer}, map[string]string{"out": file}); err != nil {
					return stopped("the agreement", err)
				}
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
