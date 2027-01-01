// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

const dealAdmitLong = `Seal your admission decision for an x-deal-v1 deal in your journal, so that
` + "`deal agree`" + ` can cite it. --input is the whole output of
` + "`capsulectl deal admission evaluate --admit FILE`" + ` for this deal's counterparty;
this command evaluates nothing of it.

It refuses a decision that does not admit the deal
("admits_deal": false: an ASK still waiting for answers, a NO, or a LIMIT
whose tier does not hold the deal), an output without an admit body, and an
admit body that is not exactly the one the evaluation prints. It cannot tell
which counterparty or amount the decision was made for: pass the output of the
run on this deal's own counterparty and amount.

Each deal has one admission decision, and ` + "`deal agree`" + ` cites it. A second
decision for the same deal is refused, and so is a deal already agreed; to
decide again, start a new deal. Running it again with the same --input prints
the same digest and seals nothing. One evaluation output is sealed for one
deal only: its admit's nonce is drawn for one record.

With --pack PACK (the compiled retail rules pack, packs/admission-retail),
this command decides itself, from what the deal already seals: the offer's
price and currency, the opening's payment recourse and shop, the limit of the
deal's intent, your own records with the shop and your deny list. The person
must have approved the pack (` + "`deal pack approve`" + `). Each evaluation is kept
with the deal, and an admit is sealed only for a decision that admits it; a
run that stopped is finished from what was kept, never decided again. An
evaluation output under the retail pack is refused with --input.

When the shop shows a History card, pass it: --card is the shop's signed
answer, and --card-anchor the file that comes beside it (its name plus
.anchor.json), with the checkpoint the card is as of and its witness receipt.
The plugin reads the shop's record keys itself, from https://DOMAIN/.well-known/ucp
at the domain the opening names. A card that does not check, or is signed by a
key the shop does not publish, does not admit the order, and the shop is not
admitted without a card until it shows one that passes. A card that cannot be
tied to the shop (no website of its own, or no key published there) does not
admit this order. When the shop's website gave no answer, the output says
"retryable": true where running the same command again later can help, when
the person says so. The
card's age is taken only from a receipt by the default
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
					return cli.InputError("--pack and --input are two ways to decide: give one. Under the retail rules pack, --pack decides and takes no evaluation output")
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
				return cli.InputError("--input is required: the output of `capsulectl deal admission evaluate --admit FILE` for this deal (or --pack PACK under the retail rules pack)")
			}
			raw, err := cli.ReadInput(path)
			if err != nil {
				return err
			}
			// A decision under a retail pack this plugin carries is made only
			// by --pack, from the deal's own sealed facts: an output the agent
			// brings could rest on any inputs.
			packs, err := outputPacks(raw)
			if err != nil {
				return err
			}
			if slices.ContainsFunc(packs, func(p namedPack) bool { return isRetailDigest(p.Digest) }) {
				prefix, rules := "", "retail"
				if slices.ContainsFunc(packs, func(n namedPack) bool { return isBusinessDigest(n.Digest) }) {
					prefix = businessKeyPrefix
				}
				if slices.ContainsFunc(packs, func(n namedPack) bool { return isSellerDigest(n.Digest) }) {
					prefix, rules = sellingKeyPrefix, "selling"
				}
				p, unselected := cli.Selected(c)
				wrong := (&dealSession{p: p}).refusedByRules(prefix+"retail.refused.wrong_command", "this output is under the "+rules+" rules pack, whose decision `deal admit` makes itself from the deal's sealed facts: run `deal admit --deal ID --pack PACK` instead")
				// That nothing was decided is said to the person only of a deal that
				// was read and is not agreed.
				if unselected != nil {
					return errors.Unwrap(wrong)
				}
				return runDeal(c, false, func(ctx context.Context, s *dealSession, _ string, _ []sealedEvent) error {
					if agreed, err := s.agreed(ctx, dealID); err != nil {
						return err
					} else if agreed {
						return agreedAlready(dealID)
					}
					return wrong
				})
			}
			for _, p := range packs {
				if p.Digest == noRulesDigest {
					return cli.InputError("--input says that no selling rules were run: `deal agree` alone makes that decision, for a sale by a person who has none")
				}
				if digest, ok := publishedAdmissionPacks[p.ID]; strings.HasPrefix(p.ID, "asg/") && (!ok || digest != p.Digest) {
					return cli.InputError("--input was decided under " + p.ID + " at digest " + p.Digest + ", which this plugin knows no published pack by: " +
						"an edited copy takes a name of its own: change its pack_id to one that does not start with asg/; a newer published pack needs a newer capsulectl-deal")
				}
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
				ev, err := s.retailAdmissionUnderWay(ctx, dealID)
				if err != nil {
					return err
				}
				if ev != nil {
					if agreed, err := s.agreed(ctx, dealID); err != nil {
						return err
					} else if agreed {
						return agreedAlready(dealID)
					}
					return cli.InputError("deal " + dealID + " was admitted under the " + rulesName(ev.PackDigest) + " rules (" + ev.AdmitDigest + "): a deal has one admission decision. Run `deal admit --deal " + dealID + " --pack PACK` to finish sealing it")
				}
				digest, err := s.store.Admit(ctx, dealID, admission)
				if err != nil {
					return admitErr(err)
				}
				out := map[string]any{"deal_id": dealID, "admit": digest}
				// Each published pack that is not its newest version is named, with the newer one.
				newer := map[string]string{}
				for _, p := range packs {
					if n := newerPublished(p.ID); publishedAdmissionPacks[p.ID] != "" && n != "" {
						newer[p.ID] = n
					}
				}
				if len(newer) > 0 {
					out["newer_packs"] = newer
				}
				return cli.Output(c, out)
			})
		},
	}
	cmd.Flags().String("deal", "", "The x-deal-v1 deal this decision is for")
	cmd.Flags().String("input", "", "The output of capsulectl deal admission evaluate --admit FILE, as a JSON `FILE`")
	cmd.Flags().String("pack", "", "The compiled retail rules `PACK` (pack-definition.json): decide under it from the deal's sealed facts, once the person approved it with deal pack approve")
	cmd.Flags().String("card", "", "With --pack: the History card the shop showed, as the signed answer it served (JSON `FILE`)")
	cmd.Flags().String("card-anchor", "", "With --card: the `FILE` that came beside the answer (its name plus .anchor.json), with the card's checkpoint and witness receipt")
	return cmd
}

// newerPublished is the newest published version of id's pack when it is
// newer than id, else "".
func newerPublished(id string) string {
	cut := strings.LastIndex(id, "/") + 1
	newest := id
	for other := range publishedAdmissionPacks {
		if strings.HasPrefix(other, id[:cut]) && newerVersion(other[cut:], newest[cut:]) {
			newest = other
		}
	}
	if newest == id {
		return ""
	}
	return newest
}

// newerVersion is whether the dotted version a comes after b, part by part as numbers.
func newerVersion(a, b string) bool {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := range min(len(as), len(bs)) {
		x, _ := strconv.Atoi(as[i])
		y, _ := strconv.Atoi(bs[i])
		if x != y {
			return x > y
		}
	}
	return len(as) > len(bs)
}

// namedPack is one pack a capsule-engine output names: the id is empty for
// the admit body, which carries the digest alone.
type namedPack struct {
	ID     string `json:"id"`
	Digest string `json:"digest"`
}

// outputPacks are the packs a capsule-engine output names: its pack, any
// composed pack and its admit body's. The members are found as
// ParseAdmission's lenient reader finds them (any spelling of their names),
// and an output whose pack members cannot be read is refused here, so no
// reading of them differs from ParseAdmission's.
func outputPacks(raw []byte) ([]namedPack, error) {
	var members map[string]json.RawMessage
	if err := json.Unmarshal(raw, &members); err != nil {
		return nil, nil // ParseAdmission refuses it
	}
	unreadable := cli.InputError("--input's pack members cannot be read: pass the output of `capsulectl deal admission evaluate` unchanged")
	var packs []namedPack
	for k, v := range members {
		switch strings.ToLower(k) {
		case "pack":
			var p *namedPack
			if json.Unmarshal(v, &p) != nil {
				return nil, unreadable
			}
			if p != nil {
				packs = append(packs, *p)
			}
		case "packs":
			var ps []namedPack
			if json.Unmarshal(v, &ps) != nil {
				return nil, unreadable
			}
			packs = append(packs, ps...)
		case "admit":
			var a *struct {
				PackDigest string `json:"pack_digest"`
			}
			if json.Unmarshal(v, &a) != nil {
				return nil, unreadable
			}
			if a != nil {
				packs = append(packs, namedPack{Digest: a.PackDigest})
			}
		}
	}
	return packs, nil
}

// reusedOutput does not say "sealed": the other decision may only be bound, by
// a run that stopped before sealing it.
const reusedOutput = "this admission evaluation output is already used by another admission decision, and an output can admit one deal only: " +
	"run `capsulectl deal admission evaluate --admit FILE` again for this deal and pass its new output"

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
