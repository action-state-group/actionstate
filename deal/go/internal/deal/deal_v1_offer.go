package deal

import (
	"context"
	"crypto/ed25519"
	"crypto/mldsa"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// `deal offer` writes the offer (a propose record) to the journal and sends
// it whole: the record is sealed twice in one call, as a journal record and
// as a standalone Capsule whose file `--out` receives (§4.2, §4.3). The
// plugin has no transport; the host sends the file. `deal offer cancel`
// withdraws an offer before the deal starts.

// offerInputExample is the minimal offer the help shows: an offer to a party
// that keeps no signed records of its own (to is null), which a person can seal
// and check alone. A test runs it through the real command, so the help cannot
// drift from what the command accepts.
const offerInputExample = `{
  "role": "buyer",
  "to": null,
  "terms": {"item": "desk lamp", "price_minor": 6000, "currency": "USD"},
  "pack_digest": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
  "agree_by": "2099-11-30T00:00:00Z",
  "terms_rows": {
    "rows": [
      {"id": "paid_as_agreed", "owed_by": "buyer", "owed": {"amount_minor": 6000, "currency": "USD"}, "recomputed": true,
       "due": {"at": "2099-12-01T00:00:00Z"}, "window_end": {"at": "2099-12-05T00:00:00Z"}}
    ],
    "named": {}
  },
  "adjudicator": null,
  "forums": [],
  "witnesses": []
}`

// offerLong is the help text of `deal offer`.
const offerLong = `Write an x-deal-v1 offer from --input, a JSON file of the offer's members,
seal it in your journal, and write the Capsule that carries it whole to --out
(standard output with none): send that file to the other side. The offer's
time is taken from the clock, never from the input. Re-running the same
command after a failure finds the offer it left and writes the file again; it
never seals the same offer twice. Once it has succeeded, running it again
writes a new offer under a new deal id.

The members of --input (a member this list does not name is refused):
  role         your side: "buyer" or "seller"
  to           the other side's key (the public_key its 'deal init' printed, or
               the one its 'deal seller add' printed for you), or null when it
               keeps no signed records
  terms        what is offered, with at least one of these members: item (text), quantity
               (a whole number, 1 or more), price_minor (the price of ONE piece, not of the
               order) and deposit_minor (both whole amounts in minor units: cents for USD), currency, when, place, conditions (an object of
               text values whose names are lower-case words such as delivery_date), handover
               ("in_person" or "shipped", a seller's term)
  pack_digest  the digest (64 lower-case hex characters) of the admission pack you ask the other
               side to meet; 'capsule-engine admission validate --pack pack-definition.json' prints it as
               definition_digest
  agree_by     the time the offer lapses, as UTC, such as "2099-11-30T00:00:00Z"
  terms_rows   what each side owes, and when: {"rows": [...], "named": {...}}. A row has an id,
               owed_by ("buyer" or "seller"), owed (a JSON object for what is owed: a payment
               is {"amount_minor": a whole amount in minor units, "currency": "USD"}; another
               row holds its own parameters, or {}), due (when it falls due) and
               window_end (when the time to contest it ends), each either {"at": a UTC time} or
               {"after": a name in named, "seconds": N}. Optional on a row: "recomputed": true on
               the row that carries a payment amount, which puts the amount in the file you send
               so the other side can check the payment against it, and remedies, a list of
               {"id": "refund", "within_seconds": N}. named records a date that hangs on an
               event, such as {"paid": {"side": "buyer", "latest": "2099-12-04T00:00:00Z"}}
  adjudicator  who referees a dispute, {"key_id": ..., "rules_digest": ..., "rules_url": ...}, or null
  forums       the forums both sides accept for a dispute: a list, empty with no adjudicator
  witnesses    witnesses to the deal: a list of {"key_id": ...}, possibly empty
Optional members: pack_url (where the pack can be read, text), ask ({"url": ..., "digest": ...}:
where to ask you for evidence), profiles (a list such as ["x-deal-v1"]) and listing_digest
(64 lower-case hex characters). A counter-offer names the offer it answers with --counter-to
(or the file's counter_to).
A counter-offer is held to the person's limit, as 'deal agree' is: one past
the most they will pay, or below the least they will take, is refused.

A minimal offer, to a party that keeps no signed records of its own. Save it as offer.json and
run it with your deal profile (create one once with 'capsulectl --profile deal deal init --dir
DIR'): 'capsulectl --profile deal deal offer --input offer.json --out offer.sent.json'. The
pack_digest below is a placeholder: the offer seals with it, but no real pack matches it, so
put in your own pack's digest before the other side relies on the offer.

` + offerInputExample + `

An offer whose to is null is to a party that keeps no signed records of its own (a
shop that runs no deal tool, say): it stays with you, there is nothing to
send, and you agree to it yourself (deal agree).

x-deal-v1 is the default. A profile set to the legacy x-deal-v0 needs
'deal set-version x-deal-v1' first, and a deal store in an older layout
needs 'deal set-version x-deal-v1 --migrate' once.`

// offerRecipient reports whether an offer's `to` names someone who could agree
// to it: an explicit null (a party that keeps no signed records), or a public
// key as `deal init` prints it. An absent member, or any other string (the
// word "null" a script writes for a missing value), is refused
// (actionstate#3094).
func offerRecipient(to xdealv1.Null[string]) bool {
	if to.V == nil {
		return to.Present
	}
	key, err := hex.DecodeString(*to.V)
	if err != nil || hex.EncodeToString(key) != *to.V {
		return false
	}
	switch len(key) {
	case ed25519.PublicKeySize, mldsa.MLDSA65PublicKeySize, mldsa.MLDSA87PublicKeySize:
		return true
	}
	return false
}

func dealOfferCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "offer",
		Short: "Write an x-deal-v1 offer and the file to send it in (--input FILE --out FILE); `offer cancel` withdraws one",
		Long:  offerLong,
		Args:  cli.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			path, _ := c.Flags().GetString("input")
			raw, err := cli.ReadInput(path)
			if err != nil {
				return err
			}
			var body xdealv1.ProposeBody
			if err = cli.DecodeJSONAs("--input", raw, &body); err != nil {
				return err
			}
			writeTermTimes(c.ErrOrStderr(), body.Terms.Conditions)
			// An offer is held to the account rule a check has (actionstate#4513).
			if v := body.Terms.Conditions[bankAccountCondition]; refuseNamedOfferAccounts && !accountFingerprint.MatchString(v) {
				if err = checkAccountInput(&dealTerms{Conditions: body.Terms.Conditions}); err != nil {
					return err
				}
			}
			if err = refuseTotalAsPrice(&body); err != nil {
				return err
			}
			if !offerRecipient(body.To) {
				return cli.InputError("to must be the other side's key, the public_key its `deal init` printed, or null when it keeps no signed records")
			}
			counterTo, _ := c.Flags().GetString("counter-to")
			forums, _ := c.Flags().GetStringArray("forum")
			for _, f := range forums {
				if !slices.Contains(body.Forums, f) {
					body.Forums = append(body.Forums, f)
				}
			}
			if counterTo != "" {
				ref := xdealv1.RefTo(counterTo)
				body.CounterTo = &ref
			}
			itemRef, _ := c.Flags().GetString("item-ref")
			if itemRef != "" && body.Role != xdealv1.RoleSeller {
				return cli.InputError("--item-ref is for an offer to sell (role seller)")
			}
			out, _ := c.Flags().GetString("out")
			// A file already at --out is refused before the offer is sealed,
			// as `deal report` does: a refused ask seals nothing.
			if out != "" {
				if _, err := os.Lstat(out); err == nil {
					return cli.InputError(out + " exists: --out names a new file")
				} else if !errors.Is(err, os.ErrNotExist) {
					return err
				}
			}
			// The request is the input and the flags that change the record.
			request := v1Request([]byte("offer"), raw, []byte(counterTo), []byte(strings.Join(forums, "\x00")))
			return runDeal(c, false, func(ctx context.Context, s *dealSession, _ string, _ []sealedEvent) error {
				keep := func() error { return nil }
				if name, on, err := s.sellerName(c); err != nil {
					return err
				} else if on && body.To.V != nil {
					// The key it is sent to is that seller's, under the same
					// refusals as a key an offer of theirs is signed with.
					newKey, _ := c.Flags().GetBool("new-key")
					if s, keep, err = s.sellerOfKey(ctx, name, *body.To.V, newKey); err != nil {
						return err
					}
				} else if on {
					home := s
					if s, err = home.namedSeller(ctx, name); err != nil {
						return err
					}
					if s == nil {
						if s, err = home.addSeller(ctx, name); err != nil {
							return err
						}
					}
				}
				// A counter-offer names the offer it answers, from the flag or
				// the input: one kept anywhere but the store it is sealed in
				// would tie the two together (actionstate#3567).
				if body.CounterTo != nil {
					holds, err := s.storeOfOffer(ctx, body.CounterTo.Digest)
					if err != nil {
						return err
					}
					if holds != s {
						if err := holds.ensureV1Tables(ctx); err != nil {
							return err
						}
						held, err := holds.offerByDigest(ctx, body.CounterTo.Digest)
						if err != nil {
							return err
						}
						switch {
						case held != nil && holds.label != "":
							return cli.InputError(fmt.Sprintf("the offer this answers is from %s: a counter-offer goes to the seller who made it, with --with %s", holds.label, shellName(holds.label)))
						case held != nil:
							return cli.InputError("the offer this answers was kept before sellers had their own stores, so a counter-offer to it would show that seller your earlier key and their own key are one buyer: send a new offer instead")
						}
					}
				}
				if _, err := s.requireV1(ctx); err != nil {
					return err
				}
				if err := s.ensureV1Tables(ctx); err != nil {
					return err
				}
				if err := s.counterWithinLimit(ctx, &body); err != nil {
					return err // runDeal says it
				}
				sent, err := s.store.Offer(ctx, body, request)
				if err != nil {
					return libErr(err)
				}
				if err := keep(); err != nil {
					return err
				}
				// Kept before the file is written: an offer that leaves this
				// device has its reference.
				if itemRef != "" {
					if err = s.setItemRef(ctx, sent.DealID, itemRef); err != nil {
						return err
					}
				}
				if err = s.writeSent(ctx, c, out, sent); err != nil {
					return err
				}
				if out == "" {
					return nil
				}
				res := map[string]any{"deal_id": sent.DealID, "offer": sent.Digest, "file": out}
				if body.To.V == nil {
					res["note"] = "this offer names no key: it is to a party that keeps no signed records of its own, so there is nothing to send. It stays with you; agree to it yourself with `deal agree` once your admission decision and intent are sealed"
					if body.Role == dealRoleSeller {
						res["role"] = dealRoleSeller
						res["note"] = "this offer names no key: it is to a buyer who keeps no signed records, so there is nothing to send. It stays with you. Once the opening intent is sealed, agree to it yourself with `deal agree`. A person who has approved selling rules needs `deal admit` before that; one who was never shown any doesn't, unless they owe money by this offer too"
					}
				} else if note := unreadPayment(body.TermsRows); note != "" {
					res["statement_note"] = note
				}
				return cli.Output(c, res)
			})
		},
	}
	cmd.Flags().String("with", "", withFlagHelp)
	cmd.Flags().Bool("new-key", false, "The seller named by --with now signs with another key: the person said so")
	cmd.Flags().String("input", "", "The offer's members, as a JSON file (see the example in this help)")
	cmd.Flags().String("counter-to", "", "Make this a counter-offer to the offer with this digest")
	cmd.Flags().StringArray("forum", nil, "A forum both sides accept for a dispute (repeatable); added to the input's forums")
	cmd.Flags().String("item-ref", "", itemRefFlagHelp)
	cmd.Flags().String("out", "", "Where to write the Capsule that carries the offer (default: standard output)")
	joinOffer(cmd)
	cmd.AddCommand(dealOfferCancelCommand(), dealOfferDeclineCommand())
	return cmd
}

func dealOfferCancelCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "cancel OFFER_DIGEST",
		Short: "Withdraw an offer you sent, before the deal starts, and write the file to send",
		Long: `Withdraw an offer you wrote (OFFER_DIGEST is the digest 'deal offer' printed):
seal a cancellation in your journal and write the Capsule that carries it whole
to --out (standard output with none). An offer is cancelled once.

--unsent is your own statement that the offer's file never left this device (the
other side never heard of it). capsulectl does not check it. It is still this same
cancellation, not a third state of the offer; it changes only this profile's memory:
this cancelled offer no longer counts as an earlier dealing with its counterparty
(a later check on that party reads as a first dealing unless another dealing with
it is remembered). Without it, the
offer counts as before, as does any offer cancelled before this flag existed. It is
refused for a deal that is past its offer (an agreement of either side, a decline).
If a run stops, repeat the same command with --unsent. Nothing prints or shares the
declaration.`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			offer := args[0]
			out, _ := c.Flags().GetString("out")
			unsent, _ := c.Flags().GetBool("unsent")
			request := v1Request([]byte("cancellation"), []byte(offer))
			return runDeal(c, false, func(ctx context.Context, s *dealSession, _ string, _ []sealedEvent) error {
				// The setting governs the offers a profile writes, not a deal it
				// already sent: only the store's layout matters here.
				if _, err := s.requireMigrated(ctx); err != nil {
					return err
				}
				if err := s.ensureV1Tables(ctx); err != nil {
					return err
				}
				var unsentDeal string
				if unsent {
					var err error
					if unsentDeal, err = s.unsentOfferDeal(ctx, offer); err != nil {
						return err
					}
				}
				sent, err := s.store.CancelOffer(ctx, offer, request)
				if err != nil {
					return libErr(err)
				}
				// Only after this call made (or resumed) the cancellation: an
				// "already cancelled" refusal above leaves no declaration.
				if unsentDeal != "" {
					if err = s.markDealUnsent(ctx, unsentDeal); err != nil {
						return err
					}
				}
				if err = s.writeSent(ctx, c, out, sent); err != nil {
					return err
				}
				if out == "" {
					return nil
				}
				return cli.Output(c, map[string]any{"deal_id": sent.DealID, "cancelled": offer, "file": out})
			})
		},
	}
	cmd.Flags().String("out", "", "Where to write the Capsule that carries the cancellation (default: standard output)")
	cmd.Flags().Bool("unsent", false, "Your statement that the offer's file never left this device; capsulectl does not check it. The cancelled offer then does not count as an earlier dealing with its counterparty")
	return cmd
}

const withFlagHelp = "The person's name for the seller: required when the profile keeps a store for each seller"

// unreadPayment is what an offer says when it asks for money that no payment
// check reads: it has an amount owed and not exactly one payment row
// (xdealv1.PaymentRows). "" when there is nothing to say.
func unreadPayment(rows xdealv1.TermsRows) string {
	if len(xdealv1.PaymentRows(rows)) == 1 {
		return ""
	}
	asks, marked := false, false
	for _, r := range rows.Rows {
		var owed map[string]json.RawMessage
		if json.Unmarshal(r.Owed, &owed) != nil || owed["amount_minor"] == nil {
			continue
		}
		asks, marked = true, marked || r.Recomputed
		if r.Recomputed && owed["currency"] != nil && len(owed) > 2 {
			return "The seller's page can't match your payment to this offer, because the price line holds more than an amount and a currency. If your agent sends the seller a statement about your approval, it will still show there, but the page will not read the payment."
		}
	}
	if !asks {
		return ""
	}
	// Marked, and unread for another reason: several marked lines, or an
	// amount or currency the page cannot read. No cause is named.
	if marked {
		return `The seller's page can't match your payment to this offer. If your agent sends the seller a statement about your approval, it will still show there, but the page will not read the payment. (The page reads a payment only when exactly one row is marked "recomputed": true and its owed is an amount_minor and a currency.)`
	}
	return `The seller's page can't match your payment to this offer, because the offer doesn't mark which line is the price. If your agent sends the seller a statement about your approval, it will still show there, but the page will not read the payment. (The page reads a payment only when exactly one row is marked "recomputed": true.)`
}
