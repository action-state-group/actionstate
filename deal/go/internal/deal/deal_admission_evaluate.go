// SPDX-License-Identifier: BSD-3-Clause

package deal

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/actionstate/engine/go/admission"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// dealAdmissionCommand is `deal admission evaluate`: the engine's `admission
// evaluate` for a person who has the deal plugin and no capsule-engine command
// (actionstate#3882). It reads no store and prints the engine's own bytes.
func dealAdmissionCommand() *cobra.Command {
	group := &cobra.Command{Use: "admission", Short: "Decide whether to admit the other side of a deal"}
	cmd := &cobra.Command{Use: "evaluate", Short: "Run an admission pack on the other side and print the decision", Long: "Runs an admission pack over what you know about the other side and prints the decision, one JSON line. " +
		"Give --admit to seal it: the line then holds the admit body, which `deal admit --input` reads. It reads no store and writes nothing.", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		packPaths, _ := c.Flags().GetStringArray("pack")
		packID, _ := c.Flags().GetString("pack-id")
		digest, _ := c.Flags().GetString("digest")
		inputPath, _ := c.Flags().GetString("input")
		admitPath, _ := c.Flags().GetString("admit")
		packs, err := admissionPacks(c, packPaths, packID, digest, admitPath)
		if err != nil {
			return err
		}
		var input []byte
		if inputPath == "" || inputPath == "-" {
			// A failed read of standard input is a failed operation, not a
			// refused input.
			if input, err = io.ReadAll(c.InOrStdin()); err != nil {
				return fmt.Errorf("reading standard input: %w", err)
			}
		} else if input, err = os.ReadFile(inputPath); err != nil {
			return cli.InputError("--input: " + err.Error())
		}
		var admit func() ([]byte, error)
		if admitPath != "" {
			admit = func() ([]byte, error) { return os.ReadFile(admitPath) }
		}
		out, d, err := admission.EvaluateJSON(packs, input, admit)
		if err != nil {
			var own admission.InternalError
			if errors.As(err, &own) {
				return err
			}
			return cli.InputError(err.Error())
		}
		for _, line := range admission.PlaceholderWarnings(packs, d) {
			fmt.Fprintln(c.ErrOrStderr(), "capsulectl deal: "+line)
		}
		_, err = c.OutOrStdout().Write(out)
		return err
	}}
	cmd.Flags().StringArray("pack", nil, "The admission `PACK` (pack-definition.json); twice composes two packs, baseline first")
	cmd.Flags().String("pack-id", "", "The pack_id the pack must have (with --digest)")
	cmd.Flags().String("digest", "", "The definition_digest the pack must have (with --pack-id)")
	cmd.Flags().String("input", "", "The inputs as a JSON `FILE`; standard input when empty or -")
	cmd.Flags().String("admit", "", "Your admit refs as a JSON `FILE`; the decision then holds the admit body")
	group.AddCommand(cmd, dealCheckCardCommand())
	return group
}

// admissionPacks loads the packs named, with the refusals capsule-engine makes.
func admissionPacks(c *cobra.Command, paths []string, packID, digest, admitPath string) ([]*admission.Pack, error) {
	// A pin flag given with an empty value is refused, not read as no pin.
	for _, name := range []string{"pack-id", "digest"} {
		if f := c.Flags().Lookup(name); f.Changed && f.Value.String() == "" {
			return nil, cli.InputError("--" + name + " is empty")
		}
	}
	switch {
	case len(paths) == 0:
		return nil, cli.InputError("--pack is required")
	case (packID == "") != (digest == ""):
		return nil, cli.InputError("--pack-id and --digest go together")
	case len(paths) > 1 && packID != "":
		return nil, cli.InputError("--pack-id and --digest pin one pack; give one --pack")
	case len(paths) > 1 && admitPath != "":
		return nil, cli.InputError("--admit seals one pack's decision; give one --pack")
	}
	var packs []*admission.Pack
	for _, path := range paths {
		src, err := os.ReadFile(path)
		if err != nil {
			return nil, cli.InputError("--pack: " + err.Error())
		}
		var p *admission.Pack
		if packID != "" {
			p, err = admission.LoadPinned(src, packID, digest)
		} else {
			p, err = admission.Load(src)
		}
		if err != nil {
			return nil, cli.InputError(err.Error())
		}
		packs = append(packs, p)
	}
	if err := admission.Composable(packs); err != nil {
		return nil, cli.InputError(err.Error())
	}
	return packs, nil
}

// checkCardNotRead are the selling pack's rows a check with no deal book
// cannot read: they rest on the seller's own records.
var checkCardNotRead = []string{"deny-list", "adverse-adjudication", "no-conflicting-deal"}

// dealCheckCardCommand runs a selling pack's card rows for a seller with no
// agent: no store, no approval, nothing sealed and nothing fetched
// (actionstate#3586). The same files, amount and --at give the same answer.
func dealCheckCardCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "check-card", Short: "Run the selling rules on a buyer's History card, without an agent or a deal book", Long: "Runs the published selling rules on the History card a buyer showed and prints the answer, one JSON line: " +
		"verdict, the rules not met, the claims the card counts, and the rules it could not check because they rest on your own records. " +
		"It reads only the files named, seals nothing and asks no one. Its card.read_at is the time the check judged at (--at), not when the file was read. Exit 0: admitted; 7: limited; 8: refused.", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		flag := func(name string) string { v, _ := c.Flags().GetString(name); return v }
		p, packBytes, err := loadRetailPackBytes(flag("pack"))
		if err != nil {
			return err
		}
		if !isSellerPack(p) {
			return cli.InputError("--pack is " + p.ID + ", not a selling pack")
		}
		if flag("card-anchor") != "" && flag("card") == "" {
			return cli.InputError("--card-anchor is the second file of the card --card names: give both")
		}
		at := cli.Clock().UTC().Truncate(time.Second)
		if given := flag("at"); given != "" {
			if at, err = time.Parse(time.RFC3339, given); err != nil {
				return cli.InputError("--at is not an RFC 3339 time: " + err.Error())
			}
			at = at.UTC()
		}
		currency := strings.ToUpper(flag("currency"))
		wire := retailWire{Now: at.Format(time.RFC3339), Amount: flag("amount"), Currency: currency, Own: &retailOwn{Verdicts: []retailVerdict{}}}
		var card *servedCard
		if path := flag("card"); path != "" {
			var holder cardHolder
			if agreement := flag("buyer-agreement"); agreement != "" {
				if holder, err = buyerInFile(agreement); err != nil {
					return err
				}
			}
			answer, err := cli.ReadInput(path)
			if err != nil {
				return err
			}
			var anchor []byte
			if path := flag("card-anchor"); path != "" {
				if anchor, err = cli.ReadInput(path); err != nil {
					return err
				}
			}
			// The witness this build ships and the ones the person's own
			// profile pins, when there is one.
			trusted := [][2]string{{DealDefaultWitness, DealDefaultWitnessKey}}
			if profile, err := cli.Selected(c); err == nil {
				pins, err := pinnedWitnessPins(profile)
				if err != nil {
					return err
				}
				trusted = append(trusted, pins...)
			}
			read, err := readBuyerCard(answer, anchor, holder, trusted, at)
			if err != nil {
				return err
			}
			// The card is read at the time it is judged, so a run at a given
			// time prints the same answer again.
			read.ReadAt = at
			card = &read
			if read.State == servedCardVerified {
				wire.Card = read.wire()
				if d := wire.Card.Disputes; d != nil {
					d.Raised = read.disputes.Raised
				}
			}
		}
		inputs, err := json.Marshal(wire)
		if err != nil {
			return err
		}
		in, err := admission.DecodeInputs(inputs)
		if err != nil {
			return cli.InputError("--amount and --currency: " + err.Error())
		}
		amounts, _, err := sellerAmountsOf(c)
		if err != nil {
			return err
		}
		evaluated, err := withAmounts(packBytes, amounts)
		if err != nil {
			return err
		}
		dec := admission.Evaluate(evaluated, in)
		out := map[string]any{"pack_id": p.ID, "pack_digest": p.Digest, "verdict": dec.Verdict, "at": wire.Now, "amount": wire.Amount, "currency": currency}
		failed, raised, why := saleWhy(dec, card)
		out["rules_failed"] = failed
		if raised != nil {
			out["claims_raised"] = raised
		}
		if card != nil {
			out["card"] = card
		}
		var unread []map[string]string
		for _, id := range checkCardNotRead {
			unread = append(unread, map[string]string{"rule": id, "words": sellerCardRows[id]})
		}
		out["not_checked"] = unread
		if err := cli.Output(c, out); err != nil {
			return err
		}
		switch dec.Verdict {
		case "GO":
			return nil
		case "NO":
			return cli.Hint(cli.ErrRefused, "these selling rules refuse this order. "+why)
		}
		return cli.Hint(cli.ErrPaused, "these selling rules limit this order: it is not admitted at this amount. "+why)
	}}
	cmd.Flags().String("pack", "", "The published selling rules `PACK` (packs/admission-seller/compiled/pack-definition.json)")
	cmd.Flags().String("card", "", "The History card the buyer showed, as the signed answer it served (JSON `FILE`)")
	cmd.Flags().String("card-anchor", "", "With --card: the `FILE` that came beside the answer (its name plus .anchor.json)")
	cmd.Flags().String("buyer-agreement", "", "The buyer's agreement `FILE` of this order: without it the card cannot be tied to them")
	cmd.Flags().String("amount", "", "The order's total, as a decimal `NUMBER` in the currency's main unit")
	cmd.Flags().String("currency", "USD", "The order's currency `CODE`")
	cmd.Flags().String("at", "", "Decide as of this RFC 3339 `TIME` instead of now")
	addSellerAmountFlags(cmd)
	return cmd
}

// buyerInFile is the keys a buyer's agreement file names, once the agreement
// verifies as the buyer's own.
func buyerInFile(path string) (cardHolder, error) {
	raw, err := cli.ReadInput(path)
	if err != nil {
		return cardHolder{}, err
	}
	var push v1Push
	if json.Unmarshal(raw, &push) == nil {
		if b, err := xdealv1.VerifyBook(push.Record); err == nil {
			if ag, ok := agreeOf(b.Record); ok && ag.Role == xdealv1.RoleBuyer {
				return cardHolder{recordKey: b.KeyID, checkpointKey: ag.CheckpointKey, shelfLogID: ag.ShelfLogID}, nil
			}
		}
	}
	return cardHolder{}, cli.InputError("--buyer-agreement is not a buyer's signed agreement file")
}
