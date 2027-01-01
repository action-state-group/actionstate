package deal

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/spf13/cobra"
)

// `deal agree` seals the holder's agreement, which opens its deal book, and
// `deal receive` takes what the other side sent (docs/design/
// xdealv1-write-path.md §4.3, §5, slice 2). The plugin has no transport:
// what leaves is a file, and what comes in is a file.

// v1Push is the file a stamped record travels in: the book record as a pair
// and the stamp proof that covers it (design §7.2). Either part may be absent.
type v1Push struct {
	Record     json.RawMessage          `json:"record,omitempty"`
	StampProof *evidencebook.StampProof `json:"stamp_proof,omitempty"`
	// A ruling's push also carries the adjudicator's witness receipts for
	// the stamp's shelf checkpoint, which time the ruling, and the
	// controller bindings it delivers (#780, #819). Never revocations: those
	// come only from the party that receives it.
	WitnessReceipts []evidencebook.WitnessReceipt `json:"witness_receipts,omitempty"`
	Bindings        []json.RawMessage             `json:"bindings,omitempty"`
}

func dealAgreeCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "agree OFFER_DIGEST",
		Short: "Agree to an offer: seal your agreement, which opens your deal book, and write the file to send",
		Long: `Agree to an offer you sent or received (OFFER_DIGEST is the offer's record
digest): seal your agreement as the first record of your deal book and write
it to --out (standard output with none). --admit is the digest of your own
admission decision in your journal, which an agreement cites: a GO, or a
LIMIT whose tier holds the deal; an ASK or a NO is refused. ` + "`deal admit`" + `
seals capsule-engine's decision for the deal, and with no --admit the
agreement cites that one. --admit naming an admit ` + "`deal admit`" + ` sealed for
another deal is refused, and so is one other than the deal's own when it has
one. A sale to a party that keeps no signed records, by a person who was never
shown any selling rules, needs no admission decision: this command records that
no selling rules were run, and every copy of the deal's report says so.
--intent is the
digest of your journal's intent for the task; with none, the agreement cites
the deal's opening intent (deal note --kind intent --opening) when it is
sealed, which on a buyer's deal names the seller by commitment, so seal the
opening before you agree. The
agreement takes the offer's rows, witnesses, adjudicator and forums as they
are.

Each side stamps right after its agreement and the file carries its stamp
proof: neither side's first act is sealed until it holds the other's. The
offerer agrees only once it holds the acceptor's agreement (deal receive),
and you can agree to a received offer only when it names your key.

An offer of yours whose to is null is to a party that keeps no signed records of
its own (a shop, say): you agree to it alone, at once, and your first act
goes ahead without a stamp proof from them, marked so.
Needs the deal store in the new layout (deal set-version x-deal-v1
--migrate).`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			offerDigest := args[0]
			admit, _ := c.Flags().GetString("admit")
			intent, _ := c.Flags().GetString("intent")
			out, _ := c.Flags().GetString("out")
			v1ReceiveContext(c)
			return runDeal(c, false, func(ctx context.Context, s *dealSession, _ string, _ []sealedEvent) error {
				cad, err := s.requireMigrated(ctx)
				if err != nil {
					return err
				}
				if err := s.ensureV1Tables(ctx); err != nil {
					return err
				}
				// The deal's steps are verified before anything below reads
				// them: a read appends what a stopped run left pending, and an
				// edited one is not to be sealed (actionstate#4319).
				offer, err := s.offerByDigest(ctx, offerDigest)
				if err != nil {
					return err
				}
				if offer != nil {
					if _, err := s.decide(ctx, offer.Record.Block.DealID); err != nil {
						return err
					}
				}
				if err := s.admitWithoutRules(ctx, offerDigest, admit); err != nil {
					return sayRulesRefusal(c, s.p, err)
				}
				given := intent
				if intent, err = s.retailAgreement(ctx, offerDigest, admit, intent); err != nil {
					return err
				}
				if intent == "" && given == "" {
					if intent, err = s.openingIntent(ctx, offerDigest); err != nil {
						return err
					}
				}
				if err := s.agreementWithinLimits(ctx, offerDigest); err != nil {
					return sayRulesRefusal(c, s.p, err)
				}
				s.sealShopKeyRead(ctx, c.ErrOrStderr(), offerDigest)
				ag, err := s.store.Agree(ctx, cad, offerDigest, dealapi.AgreeOptions{Admit: admit, Intent: intent})
				if err != nil {
					return libErr(err)
				}
				said, err := s.agreementSaid(ctx, offerDigest)
				if err != nil {
					return err
				}
				notes := s.unplacedLines()
				if d, err := s.v1DealOf(ctx, ag.DealID); err != nil {
					return err
				} else if none, err := s.soldWithoutRules(ctx, d); err != nil {
					return err
				} else if none {
					notes, said = append(notes, noRulesSaid), saidNoRules(said)
				}
				return writeAgreement(c, ag, out, said, notes)
			})
		},
	}
	cmd.Flags().String("admit", "", "The digest of your journal's admission decision for this deal (default: the one `deal admit` sealed for it)")
	cmd.Flags().String("intent", "", "The digest of your journal's intent for the task (default: the deal's opening intent, when sealed)")
	cmd.Flags().String("out", "", "Where to write the file to send (default: standard output)")
	return cmd
}

// openingIntent is the record digest of the opening intent of the deal the
// offer is of, "" when none is sealed yet: the intent an agreement cites by
// default, which names the seller on a buyer's deal (evidencebook#1031). An
// opening sealed after the agreement is not cited, since an agreement is
// sealed once.
// retailAgreement checks an agreement that cites an admit under a retail
// rules pack, and returns the intent it cites. The admit cited (the journal
// admit --admit names, else the deal's own) must be the one this deal's own
// admission event sealed, so the pay check finds the evaluation it re-runs;
// and the intent must be the one whose limit that evaluation read (the
// opening's when it read the opening's), cited by default. intent is the
// --intent given, "" for none; for an admit under no retail pack it is
// returned as given.
func (s *dealSession) retailAgreement(ctx context.Context, offerDigest, admit, intent string) (string, error) {
	offer, err := s.offerByDigest(ctx, offerDigest)
	if err != nil || offer == nil {
		return intent, err // Agree says what is wrong with the offer
	}
	dealID := offer.Record.Block.DealID
	// An agreement already sealed is written again as it was (Store.Agree),
	// whatever the approval is now: a withdrawal stops deals not yet agreed.
	// Repair first finds one a stopped run appended but did not record.
	if d, err := s.store.Repair(ctx, dealID); err != nil {
		return intent, libErr(err)
	} else if d != nil && d.OwnAgreementID != "" {
		return intent, nil
	}
	var payload []byte
	cited := admit
	if admit != "" {
		// Whatever sealed it: an admit can be sealed in the journal other
		// than by deal admit, and Agree cites it as named.
		if payload, err = s.journalPayload(ctx, admit); err != nil {
			return intent, err
		}
	} else {
		err = s.db.QueryRowContext(ctx, `SELECT admit_digest, payload FROM deal_v1_admits WHERE deal_id=?`, dealID).Scan(&cited, &payload)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return intent, err
		}
	}
	if payload == nil {
		return intent, nil // Agree says there is no such admit
	}
	rec, err := xdealv1.Decode(payload)
	if err != nil {
		return intent, nil // not an admit: Agree refuses it
	}
	body, ok := rec.Body.(*xdealv1.AdmitBody)
	if !ok {
		return intent, nil // not an admit: Agree refuses it
	}
	if !isRetailDigest(body.PackDigest) {
		// A retail admission under way names the admit this deal is agreed
		// on: another decision cited in its place is refused, so the pay
		// check never holds the deal to rules it was not agreed under.
		if ev, err := s.retailAdmissionUnderWay(ctx, dealID); err != nil {
			return intent, err
		} else if ev != nil {
			return intent, cli.Hint(cli.ErrRefused, "deal "+dealID+" was admitted under the "+rulesName(ev.PackDigest)+" rules ("+ev.AdmitDigest+"), and the admit "+cited+" is another decision: a deal has one admission decision. Run `deal admit --deal "+dealID+" --pack PACK` to finish sealing it, then agree")
		}
		return intent, nil
	}
	rules := rulesName(body.PackDigest)
	events, err := s.v1Events(ctx, dealID)
	if err != nil {
		return intent, err
	}
	ev := admittingEvent(events)
	if ev == nil || ev.AdmitDigest != cited {
		return intent, cli.Hint(cli.ErrRefused, "the admit "+cited+" is under the "+rules+" rules pack but is not the one `deal admit --pack` sealed for deal "+dealID+
			": its admit is cited only on the deal it was evaluated for, so the pay check can evaluate the checkout again")
	}
	// The approval the evaluation ran under must still stand: a withdrawal
	// stops a deal not yet agreed (design section 6).
	p, err := retailPackOf(ev.Pack)
	if err != nil {
		return intent, cli.Hint(cli.ErrRefused, "deal "+dealID+"'s "+rules+" admission cannot be read again: "+err.Error())
	}
	checker, err := s.packChecker(ctx)
	if err != nil {
		return intent, err
	}
	entries, err := readPackEntries(s, ctx, checker)
	if err != nil {
		return intent, cli.Hint(cli.ErrRefused, "no agreement under the "+rules+" rules is sealed: "+err.Error())
	}
	if standing, err := s.standingApproval(ctx, checker, entries, p); err != nil {
		return intent, err
	} else if standing == "" || standing != ev.Approval {
		return intent, cli.Hint(cli.ErrRefused, "the person withdrew the "+rules+" rules this deal was admitted under, so it is not agreed: stop and tell the person")
	}
	evaluated := ev.Intent
	if evaluated == "" {
		if evaluated, err = s.openingIntent(ctx, offerDigest); err != nil {
			return intent, err
		}
	}
	if intent != "" && intent != evaluated {
		return intent, cli.Hint(cli.ErrRefused, "--intent "+intent+" is not the intent whose limit the "+rules+" rules read for this deal ("+evaluated+
			"): leave --intent out, and the agreement cites that one")
	}
	return evaluated, nil
}

// journalPayload is the payload the journal holds under digest, nil when it
// holds none.
func (s *dealSession) journalPayload(ctx context.Context, digest string) ([]byte, error) {
	j, records, err := s.journalRecords(ctx)
	if err != nil {
		return nil, err
	}
	for _, r := range records {
		if slices.Contains(r.Header.PayloadCommitments, digest) {
			return j.ResolvePayload(ctx, r.RecordID, digest)
		}
	}
	return nil, nil
}

func (s *dealSession) openingIntent(ctx context.Context, offerDigest string) (string, error) {
	offer, err := s.offerByDigest(ctx, offerDigest)
	if err != nil || offer == nil {
		// Store.Agree names an offer it does not hold.
		return "", err
	}
	// The recovering read: an opening a stopped run stored but did not
	// append to the journal is appended here, so the digest cited is held.
	events, err := s.v1Events(ctx, offer.Record.Block.DealID)
	if err != nil {
		return "", err
	}
	if len(events) < 2 || events[0].Event.Kind != "open" || events[1].Event.Kind != "intent" {
		return "", nil
	}
	return events[1].Digest, nil
}

// writeAgreement writes the holder's agreement as the file to send, with its
// stamp proof, taken right after the agreement (design §7.2). With the file on
// standard output, what the person must be told (unplaced) goes to standard
// error.
func writeAgreement(c *cobra.Command, ag dealapi.Agreement, out string, said func(map[string]any) map[string]any, unplaced []string) error {
	proof := ag.StampProof
	push := v1Push{Record: ag.Pair, StampProof: &proof}
	if ag.NotWitnessed {
		push.StampProof = nil
	}
	data, err := json.Marshal(push)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if out == "" {
		for _, l := range unplaced {
			if _, err := fmt.Fprintln(c.ErrOrStderr(), l); err != nil {
				return err
			}
		}
		_, err = c.OutOrStdout().Write(data)
		return err
	}
	if err := cli.AtomicFile(out, data, false); err != nil {
		// A file already there is the earlier run's only if it holds the same record.
		prev, rerr := os.ReadFile(out)
		var was v1Push
		switch {
		case rerr != nil && !errors.Is(err, os.ErrExist):
			return err
		case rerr != nil:
			return cli.InputError("--out " + out + " already exists and cannot be read to compare it with what is to be written; ask again with a new file name")
		case json.Unmarshal(prev, &was) != nil || string(was.Record) != string(ag.Pair):
			return cli.InputError("--out " + out + " already exists with other contents; the record is sealed, so ask again with a new file name")
		}
		// An earlier version wrote the offerer's file with no stamp proof: the
		// same record with no proof is completed with it, so the file the
		// output describes is the file on disk.
		if was.StampProof == nil && push.StampProof != nil {
			if err := cli.AtomicFile(out, data, true); err != nil {
				return err
			}
		}
	}
	res := map[string]any{"deal_id": ag.DealID, "agreement": ag.Digest, "side": ag.Side, "file": out, "stamp_proof": push.StampProof != nil}
	if ag.NoLayer {
		res["note"] = "the other side keeps no signed records of its own: your agreement opens your deal book, the file written is your own copy with no one to send it to, and your first act goes ahead without their stamp proof, marked so"
	}
	if said != nil {
		res = said(res)
	}
	return cli.Output(c, res)
}
