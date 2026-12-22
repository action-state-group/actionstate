// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

const dealAdmitLong = `Seal your admission decision for an x-deal-v1 deal in your journal, so that
` + "`deal agree`" + ` can cite it. --input is the whole output of
` + "`capsule-engine admission evaluate --admit FILE`" + ` for this deal's counterparty;
the decision is capsule-engine's, and this command evaluates nothing.

It refuses a decision capsule-engine says does not admit the deal
("admits_deal": false: an ASK still waiting for answers, a NO, or a LIMIT
whose tier does not hold the deal), an output without an admit body, and an
admit body that is not exactly the one capsule-engine prints. It cannot tell
which counterparty or amount the decision was made for: pass the output of the
run on this deal's own counterparty and amount.

Each deal has one admission decision, and ` + "`deal agree`" + ` cites it. A second
decision for the same deal is refused, and so is a deal already agreed; to
decide again, start a new deal. Running it again with the same --input prints
the same digest and seals nothing. One capsule-engine output is sealed for one
deal only: its admit's nonce is drawn for one record.

With --pack PACK (the compiled retail rules pack, packs/admission-retail),
this command decides itself, from what the deal already seals: the offer's
price and currency, the opening's payment recourse and shop, the limit of the
deal's intent, your own records with the shop and your deny list. The person
must have approved the pack (` + "`deal pack approve`" + `). Each evaluation is kept
with the deal, and an admit is sealed only for a decision that admits it; a
run that stopped is finished from what was kept, never decided again. An
output of capsule-engine under the retail pack is refused with --input.

When the shop shows a History card, pass it: --card is the shop's signed
answer, and --card-anchor the file that comes beside it (its name plus
.anchor.json), with the checkpoint the card is as of and its witness receipt.
The plugin reads the shop's record keys itself, from https://DOMAIN/.well-known/ucp
at the domain the opening names. A card that does not check, or is signed by a
key the shop does not publish, does not admit the order, and the shop is not
admitted without a card until it shows one that passes. A card that cannot be
tied to the shop (no website of its own, or no key published there) does not
admit this order. The card's age is taken only from a receipt by the default
witness (deal witness) or one your profile pins: with none, the order is not
admitted.

The admit record stays in your journal; only its digest leaves you, in your
agreement. Needs a profile on x-deal-v1 (deal set-version x-deal-v1 --migrate)
and the deal's offer (one you made, or one ` + "`deal receive`" + ` took).`

func dealAdmitCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "admit",
		Short: "Seal the admission decision for an x-deal-v1 deal, for `deal agree` to cite (--deal ID --input FILE | --pack PACK)",
		Long:  dealAdmitLong,
		Args:  cli.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			dealID, _ := c.Flags().GetString("deal")
			if !dealIDPattern.MatchString(dealID) {
				return cli.InputError("--deal must be a deal id as printed by `deal offer` or `deal receive`: deal- followed by 16 hex characters")
			}
			path, _ := c.Flags().GetString("input")
			packPath, _ := c.Flags().GetString("pack")
			cardPath, _ := c.Flags().GetString("card")
			anchorPath, _ := c.Flags().GetString("card-anchor")
			switch {
			case c.Flags().Changed("card") && (cardPath == "" || packPath == ""):
				return cli.InputError("--card is the file of the History card the shop showed, for a decision under --pack")
			case anchorPath != "" && cardPath == "":
				return cli.InputError("--card-anchor is the second file of the card --card names: give both")
			}
			if packPath != "" {
				if path != "" {
					return cli.InputError("--pack and --input are two ways to decide: give one. Under the retail rules pack, --pack decides and takes no capsule-engine output")
				}
				p, raw, err := loadRetailPackBytes(packPath)
				if err != nil {
					return err
				}
				var shown cardFiles
				if cardPath != "" {
					if shown.answer, err = cli.ReadInput(cardPath); err != nil {
						return err
					}
				}
				if anchorPath != "" {
					if shown.anchor, err = cli.ReadInput(anchorPath); err != nil {
						return err
					}
				}
				return runDeal(c, false, func(ctx context.Context, s *dealSession, _ string, _ []sealedEvent) error {
					return s.admitPack(ctx, c, dealID, p, raw, shown)
				})
			}
			if path == "" {
				return cli.InputError("--input is required: the output of `capsule-engine admission evaluate --admit FILE` for this deal (or --pack PACK under the retail rules pack)")
			}
			raw, err := cli.ReadInput(path)
			if err != nil {
				return err
			}
			// A decision under a retail pack this plugin carries is made only
			// by --pack, from the deal's own sealed facts: an output the agent
			// brings could rest on any inputs.
			if retail, err := outputUnderRetail(raw); err != nil {
				return err
			} else if retail {
				// With no profile selected, the built-in words are used.
				p, _ := cli.Selected(c)
				s := &dealSession{p: p}
				return sayRulesRefusal(c, p, s.refusedByRules("retail.refused.wrong_command", "this capsule-engine output is under the retail rules pack, whose decision `deal admit` makes itself from the deal's sealed facts: run `deal admit --deal ID --pack PACK` instead"))
			}
			// The decision is read before the store is opened, at the deal
			// clock's time: a refusal of the input comes first.
			admission, err := dealapi.ParseAdmission(raw, cli.Clock())
			if err != nil {
				return libErr(err)
			}
			return runDeal(c, false, func(ctx context.Context, s *dealSession, _ string, _ []sealedEvent) error {
				if _, err := s.requireMigrated(ctx); err != nil {
					return err
				}
				if err := s.ensureV1Tables(ctx); err != nil {
					return err
				}
				// A retail admission under way names the admit to seal: no
				// other decision takes its place (deal admit --pack finishes it).
				if ev, err := s.retailAdmissionUnderWay(ctx, dealID); err != nil {
					return err
				} else if ev != nil {
					return cli.InputError("deal " + dealID + " was admitted under the retail rules (" + ev.AdmitDigest + "): a deal has one admission decision. Run `deal admit --deal " + dealID + " --pack PACK` to finish sealing it")
				}
				digest, err := s.store.Admit(ctx, dealID, admission)
				if err != nil {
					return admitErr(err)
				}
				return cli.Output(c, map[string]any{"deal_id": dealID, "admit": digest})
			})
		},
	}
	cmd.Flags().String("deal", "", "The x-deal-v1 deal this decision is for")
	cmd.Flags().String("input", "", "The output of capsule-engine admission evaluate --admit FILE, as a JSON `FILE`")
	cmd.Flags().String("pack", "", "The compiled retail rules `PACK` (pack-definition.json): decide under it from the deal's sealed facts, once the person approved it with deal pack approve")
	cmd.Flags().String("card", "", "With --pack: the History card the shop showed, as the signed answer it served (JSON `FILE`)")
	cmd.Flags().String("card-anchor", "", "With --card: the `FILE` that came beside the answer (its name plus .anchor.json), with the card's checkpoint and witness receipt")
	return cmd
}

// outputUnderRetail is whether a capsule-engine output names a retail pack
// this plugin carries, in its pack, any composed pack or its admit body. The
// members are found as ParseAdmission's lenient reader finds them (any
// spelling of their names), and an output whose pack members cannot be read
// is refused here, so no reading of them differs from ParseAdmission's.
func outputUnderRetail(raw []byte) (bool, error) {
	var members map[string]json.RawMessage
	if err := json.Unmarshal(raw, &members); err != nil {
		return false, nil // ParseAdmission refuses it
	}
	unreadable := cli.InputError("--input's pack members cannot be read: pass capsule-engine's output unchanged")
	for k, v := range members {
		var digests []string
		switch strings.ToLower(k) {
		case "pack":
			var p *struct {
				Digest string `json:"digest"`
			}
			if json.Unmarshal(v, &p) != nil {
				return false, unreadable
			}
			if p != nil {
				digests = append(digests, p.Digest)
			}
		case "packs":
			var ps []struct {
				Digest string `json:"digest"`
			}
			if json.Unmarshal(v, &ps) != nil {
				return false, unreadable
			}
			for _, p := range ps {
				digests = append(digests, p.Digest)
			}
		case "admit":
			var a *struct {
				PackDigest string `json:"pack_digest"`
			}
			if json.Unmarshal(v, &a) != nil {
				return false, unreadable
			}
			if a != nil {
				digests = append(digests, a.PackDigest)
			}
		}
		if slices.ContainsFunc(digests, isRetailDigest) {
			return true, nil
		}
	}
	return false, nil
}

// reusedOutput does not say "sealed": the other decision may only be bound, by
// a run that stopped before sealing it.
const reusedOutput = "this capsule-engine output is already used by another admission decision, and an output can admit one deal only: " +
	"run `capsule-engine admission evaluate --admit FILE` again for this deal and pass its new output"

// admitErr is libErr, except that the two refusals of an admission decision
// say why: capsule-cli prints only the class of a conflict that is not a Hint.
func admitErr(err error) error {
	var conflict *dealapi.ConflictError
	if errors.As(err, &conflict) {
		switch {
		case conflict.Code == dealapi.CodeAdmitAgain:
			return cli.Hint(cli.ErrConflict, cliReason(conflict.Code, conflict.Args, conflict.Reason))
		case conflict.Code == dealapi.CodeAdmitOutputReused:
			return cli.Hint(cli.ErrConflict, reusedOutput)
		}
	}
	return libErr(err)
}
