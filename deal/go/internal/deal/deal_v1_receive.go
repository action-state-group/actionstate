package deal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/spf13/cobra"
)

func dealReceiveCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "receive FILE",
		Short: "Take a file the other side sent: an offer, a decline, a cancellation, an agreement, a record or an approval statement, with its stamp proof",
		Long: `Take a file the other side sent and keep it in your deal store. FILE holds one
of: an offer, a decline or a cancellation (what 'deal offer' wrote), the buyer's
statement about the person's approval of a payment, a deal-book
record such as an agreement, or a push {record, stamp_proof} (what 'deal agree'
writes for the acceptor), or a stamp proof alone, or an adjudicator's signed
refusal of a dispute (kept beside the deal, not sealed), or the other side's copy
(deal report --share counterparty --bundle), whose records for the rows,
rulings included, are each taken in turn. Each record is checked on its
own before it is kept, and a stamp proof against the records you hold.

It says in plain words what it did: which records are kept, whether one is
still missing before a counted one ("counted" means every record before it is
here, so it counts toward the deal), and whether two different records came
for one place (it does not say which is right). It seals nothing and appends
nothing to a book of yours, except that a ruling of one of your deals is entered
in your deal book by a statement naming it. --out then writes that statement as
the file to send to the other side, so the other side holds it and counts your
later records.

For a ruling it also says when it was stamped (stamped_at): the earliest time a
witness your agreement names registered the adjudicator's stamp, from the
receipts the file carries, or "unknown" when none does. When the adjudicator's
key is a party's key, or both are bound to one controller at that time, it says
"independence": "not independent (shared operator)". The bindings checked are
those the file carries and those you give (--binding); revocations count only
when you give them (--revocation). It never says a ruling is independent.

Needs the deal store in the new layout (deal set-version x-deal-v1 --migrate).`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			raw, err := cli.ReadInput(args[0])
			if err != nil {
				return err
			}
			var push v1Push
			var members map[string]json.RawMessage
			if err := json.Unmarshal(raw, &members); err != nil {
				return cli.InputError("the file is not a JSON object: " + err.Error())
			}
			if members["bundle_version"] != nil && members["extensions"] != nil {
				if b, _ := c.Flags().GetStringArray("binding"); len(b) > 0 {
					return cli.InputError("--binding and --revocation go with a ruling file, not a copy")
				}
				if r, _ := c.Flags().GetStringArray("revocation"); len(r) > 0 {
					return cli.InputError("--binding and --revocation go with a ruling file, not a copy")
				}
				if out, _ := c.Flags().GetString("out"); out != "" {
					return cli.InputError("--out goes with a ruling file, not a copy: receive the ruling itself with --out to write the statement naming it")
				}
				if ref, _ := c.Flags().GetString("item-ref"); ref != "" {
					return cli.InputError("--item-ref is only for a buyer's offer to you, not for a copy of a deal")
				}
				// A copy (deal report --share ... --bundle): take the
				// records it carries for the rows, rulings included, so a
				// ruling the other side received reaches you too (PROFILE §5).
				v1ReceiveContext(c)
				return runDeal(c, false, func(ctx context.Context, s *dealSession, _ string, _ []sealedEvent) error {
					if _, err := s.requireMigrated(ctx); err != nil {
						return err
					}
					if err := s.ensureV1Tables(ctx); err != nil {
						return err
					}
					return s.receiveCopy(ctx, c, raw)
				})
			}
			if isRefusalNotice(members) {
				if err := refusalFlagRefusal(c); err != nil {
					return err
				}
				return runDeal(c, false, func(ctx context.Context, s *dealSession, _ string, _ []sealedEvent) error {
					if _, err := s.requireMigrated(ctx); err != nil {
						return err
					}
					if err := s.ensureV1Tables(ctx); err != nil {
						return err
					}
					return s.receiveRefusal(ctx, c, raw)
				})
			}
			_, hasProof := members["stamp_proof"]
			_, hasRecord := members["record"]
			bareBookPair := members["payload"] != nil && members["header"] != nil
			if !bareBookPair && (hasProof || (hasRecord && members["agent_input"] == nil)) {
				if err := cli.DecodeJSONAs("the file", raw, &push); err != nil {
					return err
				}
			} else {
				push.Record = raw
			}
			v1ReceiveContext(c)
			return runDeal(c, false, func(ctx context.Context, s *dealSession, _ string, _ []sealedEvent) error {
				if _, err := s.requireMigrated(ctx); err != nil {
					return err
				}
				if err := s.ensureV1Tables(ctx); err != nil {
					return err
				}
				keep, offered := func() error { return nil }, ""
				// Only an offer needs --with: every other file goes to the
				// store that holds its deal.
				name, _ := c.Flags().GetString("with")
				on, err := s.sellersOn()
				if err != nil {
					return err
				}
				if !on && name != "" {
					if _, _, err := s.sellerName(c); err != nil {
						return err
					}
				}
				switch {
				case on && len(push.Record) == 0 && name == "":
					// A proof with no seller named is for the profile's own
					// store, where deals opened before sellers' stores are.
				case on && len(push.Record) == 0:
					// A stamp proof names no deal: it goes to the store of
					// the seller the person named.
					st, err := s.namedSeller(ctx, name)
					if err != nil {
						return err
					}
					if st == nil {
						return cli.InputError(fmt.Sprintf("this profile keeps no seller called %s, so there is nothing of theirs for this file to prove", name))
					}
					if _, err := st.requireMigrated(ctx); err != nil {
						return err
					}
					if err := st.ensureV1Tables(ctx); err != nil {
						return err
					}
					s = st
				case on:
					info, err := s.readReceived(ctx, push.Record)
					if err != nil {
						return err
					}
					if info.sent != nil && info.kind == xdealv1.TypePropose {
						if name == "" {
							_, _, err := s.sellerName(c)
							return err
						}
						newKey, _ := c.Flags().GetBool("new-key")
						general := s.recordKeyHex()
						if s, keep, err = s.offerStore(ctx, name, info.sent.KeyID, info.dealID, newKey); err != nil {
							return err
						}
						// An offer to the profile's own key could never be
						// agreed from the seller's store (Sherlock's words).
						if prop, ok := proposeOf(info.sent.Record); ok && prop.To.V != nil && *prop.To.V != s.recordKeyHex() {
							to := "another key"
							if *prop.To.V == general {
								to = "your general key"
							}
							return cli.InputError(fmt.Sprintf("This offer is addressed to %s, not to the key made for %s. It cannot be agreed, so it was not received. Give %s the key that `deal seller add %s` prints and ask them to send the offer again to that key.", to, name, name, shellName(name)))
						}
						offered = info.sent.Digest
					} else {
						if s, err = s.storeOfDeal(ctx, info.dealID); err != nil {
							return err
						}
						if err := s.keptWithNamed(c, info.dealID); err != nil {
							return err
						}
					}
					if _, err := s.requireMigrated(ctx); err != nil {
						return err
					}
					if err := s.ensureV1Tables(ctx); err != nil {
						return err
					}
				}
				if err := s.receiveV1(ctx, c, push); err != nil {
					// An offer kept before something else failed is still
					// this seller's, so its key is too.
					if offered != "" {
						if held, herr := s.offerByDigest(ctx, offered); herr == nil && held != nil {
							return errors.Join(err, keep())
						}
					}
					return err
				}
				// The key is the seller's once their offer is kept, never
				// from an offer that was refused.
				return keep()
			})
		},
	}
	cmd.Flags().String("item-ref", "", itemRefFlagHelp)
	cmd.Flags().String("with", "", withFlagHelp)
	cmd.Flags().Bool("new-key", false, "The seller named by --with now signs with another key: the person said so")
	cmd.Flags().String("out", "", "With a ruling: write the statement your book seals to name it, the file to send to the other side")
	cmd.Flags().StringArray("binding", nil, "With a ruling: a controller-binding record to check the adjudicator's key against, such as one its operator publishes (repeatable)")
	cmd.Flags().StringArray("revocation", nil, "With a ruling: a revocation of such a binding (repeatable)")
	return cmd
}

// receivedInfo is what the plugin keeps of a record it verified before the
// store took it.
type receivedInfo struct {
	kind    string
	dealID  string
	sent    *xdealv1.Sent
	book    *xdealv1.BookRead
	payload []byte
	// raw is the file as received; for a sent record it is the pair.
	raw []byte
}

// receivedRefusal refuses a received record that does not verify. One whose
// signature verified (the schema is checked after it) and whose only fault is
// members this version does not know is most likely from a newer version, and
// is said so: the schema's words read as tampering.
func receivedRefusal(prefix string, err error) error {
	var se *dealprofile.StageError
	if !errors.As(err, &se) || len(se.Unknown) == 0 {
		return cli.InputError(prefix + err.Error())
	}
	return cli.InputError("This version can't read this file: it holds something this version doesn't know" + shownNames(se.Unknown) +
		". It was probably made with a newer version. Update capsulectl and its plugins, then receive it again. Nothing was recorded.")
}

// memberName is what a member name may be made of.
var memberName = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

// shownNames is the bracket naming members the other side chose: at most five,
// each cut at 40 characters. It is empty when any name holds another
// character, so none of their text reaches the terminal as written.
func shownNames(names []string) string {
	const maxNames, maxLen = 5, 40
	var out []string
	for i, n := range names {
		if !memberName.MatchString(n) {
			return ""
		}
		if len(n) > maxLen {
			n = n[:maxLen] + "…"
		}
		if i < maxNames {
			out = append(out, n)
		}
	}
	if more := len(names) - maxNames; more > 0 {
		out = append(out, fmt.Sprintf("and %d more", more))
	}
	return " (" + strings.Join(out, ", ") + ")"
}

// readReceived tells which form a record file is in and verifies it on its
// own: a sent journal record (an offer, a decline, a cancellation) or a
// deal-book record.
func (s *dealSession) readReceived(ctx context.Context, raw []byte) (*receivedInfo, error) {
	var members map[string]json.RawMessage
	if err := json.Unmarshal(raw, &members); err != nil {
		return nil, cli.InputError("the record is not a JSON object: " + err.Error())
	}
	switch {
	case members["agent_input"] != nil:
		first, err := xdealv1.VerifySent(raw, nil)
		if err != nil {
			return nil, receivedRefusal("the sent record does not verify: ", err)
		}
		// A decline or a cancellation is read against the offer it names when
		// the holder has it: its signer and its digest.
		if ag, ok := agreeOf(first.Record); ok {
			held, err := s.offerByDigest(ctx, ag.Offer.Digest)
			if err != nil {
				return nil, err
			}
			if held != nil {
				if first, err = xdealv1.VerifySent(raw, &xdealv1.OfferContext{Offer: held.Record, Signer: held.Signer}); err != nil {
					return nil, receivedRefusal("the sent record does not verify against the offer it answers: ", err)
				}
			}
		}
		return &receivedInfo{kind: first.Record.Block.RecordType, dealID: first.Record.Block.DealID, sent: &first, raw: raw}, nil
	case members["payload"] != nil:
		read, err := xdealv1.VerifyBook(raw)
		if err != nil {
			return nil, receivedRefusal("the deal-book record does not verify: ", err)
		}
		return &receivedInfo{kind: read.Record.Block.RecordType, dealID: read.Record.Block.DealID, book: &read}, nil
	}
	return nil, cli.InputError("the file holds no record this profile reads: expected a sent record (agent_input) or a deal-book record (payload)")
}

func (s *dealSession) receiveV1(ctx context.Context, c *cobra.Command, push v1Push) error {
	var info *receivedInfo
	if len(push.Record) > 0 {
		var err error
		if info, err = s.readReceived(ctx, push.Record); err != nil {
			return err
		}
		if err = s.refuseOwnDeal(ctx, info); err != nil {
			return err
		}
		// An offer to a counterparty with no layer (to null) stays with its
		// offerer and is never sent (PROFILE §4.7): no one can answer it.
		if info.sent != nil && info.kind == xdealv1.TypePropose {
			if prop, ok := proposeOf(info.sent.Record); ok && prop.To.V == nil {
				return cli.InputError("this offer names no key (to is null): it is an offer to a party that keeps no signed records of its own, and it stays with whoever made it, so it is not kept: ask them for an offer to your key")
			}
		}
	}
	if info == nil && push.StampProof == nil {
		return cli.InputError("the file holds neither a record nor a stamp proof")
	}
	// Refused before the file is kept.
	itemRef, _ := c.Flags().GetString("item-ref")
	if itemRef != "" && !buyersOffer(info) {
		return cli.InputError("--item-ref is only for a buyer's offer to you, when you are the seller")
	}
	if itemRef != "" {
		if err := s.refuseAnotherItemRef(ctx, info.dealID, itemRef); err != nil {
			return err
		}
	}
	res, rerr := receiveFromStore(ctx, s.shelf, push.Record, push.StampProof)
	out := map[string]any{}
	if info != nil {
		out["record_type"], out["deal_id"] = info.kind, info.dealID
		// A ruling's record digest is what a statement names it by and what
		// deal dispute --challenge takes.
		if info.book != nil && info.kind == xdealv1.TypeDispute {
			// What deal statement --answer takes.
			if d, err := xdealv1.Digest(info.book.Record); err == nil {
				out["dispute"] = d
			}
		}
		if st, ok := receivedStatement(info); ok && st.Names != nil && st.Names.Dispute != nil {
			// The other side's answer to the dispute it names.
			out["answers_dispute"] = st.Names.Dispute.Digest
		}
		if st, ok := receivedStatement(info); ok {
			// What deal statement --answer and --answer-cancel take, and
			// which of the holder's own records an answer names.
			claim := st.Names == nil && slices.ContainsFunc(st.Statements, func(it xdealv1.StatementItem) bool { return it.Value == "not_met" })
			if claim || st.CancelRequest {
				if d, err := xdealv1.Digest(info.book.Record); err == nil {
					if claim {
						out["claim"] = d
					}
					if st.CancelRequest {
						out["cancel_request"] = d
					}
				}
			}
			if st.Names != nil && st.Names.Claim != nil {
				out["answers_claim"] = st.Names.Claim.Digest
			}
			if st.Names != nil && st.Names.CancelRequest != nil {
				out["answers_cancel_request"], out["answer"] = st.Names.CancelRequest.Digest, st.Answer
			}
		}
		if info.book != nil && info.kind == xdealv1.TypeRuling {
			if d, err := xdealv1.Digest(info.book.Record); err == nil {
				out["ruling"] = d
			}
			if rb, ok := info.book.Record.Body.(*xdealv1.RulingBody); ok && rb.Sources != nil {
				out["sources"] = rulingSourcesWords(*rb.Sources)
			}
		}
	}
	if res.Record != nil {
		out["record"] = recordWords(res.Record)
		if res.Record.Stored || res.Record.Duplicate {
			if err := s.noteReceived(ctx, info); err != nil {
				return errors.Join(rerr, err)
			}
			if itemRef != "" {
				if err := s.setItemRef(ctx, info.dealID, itemRef); err != nil {
					return errors.Join(rerr, err)
				}
			}
		}
		if w, err := s.conflictWords(ctx, info, res.Record); err != nil {
			return errors.Join(rerr, err)
		} else if w != "" {
			out["record"] = w
		}
	}
	if res.Proof != nil {
		out["stamp_proof"] = proofWords(res.Proof)
	}
	if out["record"] == storeFault || out["stamp_proof"] == storeFault {
		_ = cli.Output(c, out)
		return errors.Join(rerr, fmt.Errorf("%w: %s", cli.ErrConflict, storeFault))
	}
	// The other side's record can be handed over ahead of their agreement,
	// the first record of their book, as files reconciled at once are: the
	// store admits their book only from it, so say that and not a refusal
	// that tells the person nothing (evidencebook#1470).
	if errors.Is(rerr, evidencebook.ErrRefused) && info != nil && info.book != nil && info.book.Seq > 1 {
		d, err := s.v1DealOf(ctx, info.dealID)
		if err != nil {
			return errors.Join(rerr, err)
		}
		if d != nil && d.CounterpartyAgreement == "" && d.CounterpartyKey == info.book.KeyID {
			return cli.InputError(theirAgreementMissing)
		}
	}
	// A refused approval statement says so, with why: nothing of it is kept, so
	// no page can say it later. One that names an agreement not yet here waits
	// for that file.
	if errors.Is(rerr, evidencebook.ErrRefused) && info != nil && info.sent != nil && info.kind == xdealv1.TypeApprovalNotice {
		reason := rerr.Error()
		d, err := s.v1DealOf(ctx, info.dealID)
		if err != nil {
			return errors.Join(rerr, err)
		}
		if d != nil && d.CounterpartyAgreement == "" && d.CounterpartyKey == info.sent.KeyID {
			reason = strings.TrimPrefix(theirAgreementMissing, "not kept: ")
		}
		return cli.InputError("A statement about the person's approval came in and was refused: " + reason + ".")
	}
	if rerr != nil {
		out["refused"] = rerr.Error()
		_ = cli.Output(c, out)
		return rerr
	}
	bindingPaths, _ := c.Flags().GetStringArray("binding")
	revocationPaths, _ := c.Flags().GetStringArray("revocation")
	if info != nil && info.kind == xdealv1.TypeRuling && info.book != nil {
		own, err := readJSONFiles("--binding", bindingPaths)
		if err != nil {
			return err
		}
		revocations, err := readJSONFiles("--revocation", revocationPaths)
		if err != nil {
			return err
		}
		if err := s.independence(ctx, info, push, own, revocations, out); err != nil {
			return err
		}
	} else if len(bindingPaths) > 0 || len(revocationPaths) > 0 {
		return cli.InputError("--binding and --revocation go with a ruling: they are checked against its adjudicator's key")
	}
	if path, _ := c.Flags().GetString("out"); path != "" {
		if info == nil || info.kind != xdealv1.TypeRuling {
			return cli.InputError("--out goes with a ruling: it writes the statement that names it")
		}
		if err := s.writeNaming(ctx, c, info, path, out); err != nil {
			return err
		}
	}
	// With a backup adjudicator named, the ruling received is not known to
	// count: say so, so it does not read as decided.
	if info != nil && info.book != nil && info.kind == xdealv1.TypeRuling {
		if err := s.sayRulingNotCounted(ctx, info.dealID, out); err != nil {
			return err
		}
	}
	// A replacement is read and not applied (#3279): say it, so the ruling
	// shown does not read as confirmed.
	if info != nil && info.book != nil && replaces(info.book.Record) {
		cli.Speak(out, s.p, func(w cli.Wording) cli.Narration { return line(w.Line("say.replacement_not_applied", nil)) })
	}
	return cli.Output(c, out)
}

// sayRulingNotCounted adds, to the output about a ruling of a deal whose
// agreement names a backup adjudicator, that this version cannot tell which
// ruling counts (xdealv1.BackupNamed).
func (s *dealSession) sayRulingNotCounted(ctx context.Context, dealID string, out map[string]any) error {
	d, err := s.v1DealOf(ctx, dealID)
	if err != nil || d == nil || d.OwnAgreementID == "" {
		return err
	}
	book, err := s.ownBookV1(ctx, d)
	if err != nil {
		return err
	}
	if len(book) > 0 && xdealv1.BackupNamed(book[0]) {
		cli.Speak(out, s.p, func(w cli.Wording) cli.Narration { return line(w.Line("say.ruling_not_counted", nil)) })
	}
	return nil
}

// replaces says whether r is a challenge decision of outcome "replaced".
func replaces(r xdealv1.Record) bool {
	d, ok := r.Body.(*xdealv1.ChallengeDecisionBody)
	return ok && d.Outcome == xdealv1.OutcomeReplaced
}

// writeNaming writes the statement this holder's book holds naming the
// received ruling, as the file to send to the other side: without it the
// other side holds a gap at that place and counts none of the holder's
// later records.
func (s *dealSession) writeNaming(ctx context.Context, c *cobra.Command, info *receivedInfo, path string, out map[string]any) error {
	ruling, err := xdealv1.Digest(info.book.Record)
	if err != nil {
		return err
	}
	d, err := s.v1DealOf(ctx, info.dealID)
	if err != nil {
		return err
	}
	if d == nil || d.OwnAgreementID == "" {
		return cli.InputError("deal " + info.dealID + " has no book of yours, so the ruling is entered in none")
	}
	book, err := s.ownBookV1(ctx, d)
	if err != nil {
		return err
	}
	for i := len(book) - 1; i >= 0; i-- {
		st, ok := book[i].Body.(*xdealv1.StatementBody)
		if !ok || st.Names == nil || st.Names.Ruling == nil || st.Names.Ruling.Digest != ruling {
			continue
		}
		pair, err := s.bookPairAt(ctx, d, i+1)
		if err != nil {
			return err
		}
		data, err := json.Marshal(v1Push{Record: pair})
		if err != nil {
			return err
		}
		data = append(data, '\n')
		if err := cli.AtomicFile(path, data, false); err != nil {
			prev, rerr := os.ReadFile(path)
			if rerr != nil || !bytes.Equal(prev, data) {
				return err
			}
		}
		out["naming_statement"], out["file"] = i+1, path
		return nil
	}
	return cli.InputError("your book holds no statement naming this ruling yet; run deal receive on it again")
}

// refuseOwnDeal refuses a record that claims a deal this profile made the
// offer of, from anyone but the other side's own book: an offer for a deal id
// this profile already holds is never taken over.
func (s *dealSession) refuseOwnDeal(ctx context.Context, info *receivedInfo) error {
	if info.sent == nil || info.kind != xdealv1.TypePropose {
		return nil
	}
	d, err := s.v1DealOf(ctx, info.dealID)
	if err != nil {
		return err
	}
	if d != nil {
		held, err := s.offerByDigest(ctx, info.sent.Digest)
		if err != nil {
			return err
		}
		if held == nil || held.Own {
			return cli.InputError("this profile already holds deal " + info.dealID + ": an offer for a deal id it holds is refused")
		}
	}
	return nil
}

// theirAgreementMissing is what is said of a record of the other side's book
// handed over before their agreement.
const theirAgreementMissing = "not kept: their agreement, an earlier record from the other side, has not arrived: keep their other files first, then keep this one again; ask them to send the agreement only if it is still missing after that"

// storeFault is what is said when the store returns an outcome that is none of
// the outcomes it defines: a fault, never a quiet "not kept" (Sherlock2, buzz
// 694e4902). The verb exits non-zero on it.
const storeFault = "not kept: the store returned no outcome, which is a fault; report it"

// receiveFromStore is Shelf.Receive; a test replaces it to make the store
// return an outcome with nothing set.
var receiveFromStore = func(ctx context.Context, shelf *evidencebook.Shelf, record []byte, proof *evidencebook.StampProof) (evidencebook.ReceiveResult, error) {
	return shelf.Receive(ctx, record, proof)
}

func recordWords(o *evidencebook.RecordOutcome) string {
	switch {
	case o.Refused != nil:
		return "refused: " + o.Refused.Error()
	case o.Duplicate:
		return "already kept"
	case o.Deleted:
		return "kept once, since deleted under your retention"
	case o.Stored && o.Counted:
		return "kept, and counted"
	case o.Stored && o.AskForBook:
		return "kept, but an earlier record from the other side has not arrived: keep any other files from them first, and ask them to send it again only if it is still missing after that"
	case o.Stored:
		return "kept"
	}
	return storeFault
}

// conflictWords says what recordWords cannot: that a record of the other side
// arrived for a book or a place the holder already has another record for.
// The store reports any record past the counted prefix as one that waits for
// an earlier record, which tells the holder to ask for a resend; here it is
// told that the other side signed two different things. The deal's counted
// book is the one the holder first received (Store.NoteReceived), so a
// second agreement for the offer never replaces it. "" leaves recordWords'
// words.
func (s *dealSession) conflictWords(ctx context.Context, info *receivedInfo, o *evidencebook.RecordOutcome) (string, error) {
	if info == nil || info.book == nil || o == nil || !(o.Stored || o.Duplicate) {
		return "", nil
	}
	held, err := s.shelf.HeldByDeal(ctx, info.dealID)
	if err != nil {
		return "", err
	}
	// Any signer's record, the adjudicator's included.
	for _, n := range xdealv1.NotCountedRecords(held, []string{info.book.KeyID}) {
		if n.RecordID == info.book.RecordID {
			return n.Why, nil
		}
	}
	d, err := s.v1DealOf(ctx, info.dealID)
	if err != nil || d == nil || d.CounterpartyLogID == "" || d.CounterpartyKey != info.book.KeyID {
		return "", err
	}
	// The log the holder's report reads: the same selection the report makes,
	// from the holder's whole book, so a message never says counted what the
	// report does not count (evidencebook#2240).
	own, err := s.ownBookV1(ctx, d)
	if err != nil {
		return "", err
	}
	var seen []string
	for _, r := range own {
		if r.Block.Seen.V != nil {
			seen = append(seen, *r.Block.Seen.V)
		}
	}
	choice := xdealv1.ChooseCounterpartyLog(held, info.book.KeyID, seen)
	switch {
	case choice.Log == "":
		return "", nil
	case info.book.LogID != choice.Log:
		if info.book.LogID != d.CounterpartyLogID && !slices.Contains(choice.Others, info.book.LogID) {
			return "", nil
		}
		return secondAgreementKept, nil
	case o.AskForBook:
		prefix, err := s.shelf.CountedPrefix(ctx, info.book.KeyID, info.book.LogID)
		if err != nil {
			return "", err
		}
		if prefix.ForkAt > 0 && uint64(prefix.ForkAt) == info.book.Seq {
			return conflictingRecordKept, nil
		}
		if prefix.ForkAt > 0 && uint64(prefix.ForkAt) < info.book.Seq {
			return fmt.Sprintf(afterConflictKept, prefix.ForkAt), nil
		}
	case info.book.Seq == 1 && len(choice.Others) > 0:
		return "kept, and counted; the other side has also signed a second agreement for this offer, which is kept and not counted; keep both files, and if there is a dispute, show both to the referee", nil
	}
	return "", nil
}

const (
	secondAgreementKept   = "kept, but not counted: the other side has signed a second agreement for this offer, and your report keeps reading the agreement it already counts; do not ask them for a resend; keep both files, and if there is a dispute, show both to the referee"
	afterConflictKept     = "kept, but not counted: the other side signed two different records for place %d in their book, and nothing after it is counted; do not ask them for a resend; keep both files, and if there is a dispute, show both to the referee"
	conflictingRecordKept = "kept, but not counted: the other side has signed two different records for this place in their book; do not ask them for a resend; keep both files, and if there is a dispute, show both to the referee"
)

func proofWords(o *evidencebook.ProofOutcome) string {
	switch {
	case o.Refused != nil:
		return "refused: " + o.Refused.Error()
	case o.Duplicate:
		return "already kept"
	case o.Accepted:
		return "kept"
	}
	return storeFault
}

// receiveCopy takes the records a copy's x-deal-v1 extension carries: the
// agreement and every record its rows rely on, each a book pair, in their
// books' order, each through the same receive as a single file. A ruling
// among them reaches this holder as the other side received it, so an adjudicator
// that gave each side another ruling shows as a fork (PROFILE.md §5).
func (s *dealSession) receiveCopy(ctx context.Context, c *cobra.Command, raw []byte) error {
	vb, err := evidencebook.VerifyBundle(raw)
	if err != nil {
		return cli.InputError("the copy does not verify: " + err.Error())
	}
	ext := vb.Extensions[xdealv1.Profile]
	var x xdealv1.ReportBundle
	if ext == nil || json.Unmarshal(ext, &x) != nil {
		return cli.InputError("the bundle is not an x-deal-v1 copy (deal report --share counterparty --bundle)")
	}
	type held struct {
		pair []byte
		read xdealv1.BookRead
	}
	agreement, err := xdealv1.VerifyBook(x.Book.Agreement)
	if err != nil {
		return cli.InputError("the copy's agreement does not verify: " + err.Error())
	}
	// The store that holds the deal takes its records.
	if s, err = s.storeFor(ctx, agreement.Record.Block.DealID); err != nil {
		return err
	}
	if err := s.keptWithNamed(c, agreement.Record.Block.DealID); err != nil {
		return err
	}
	// The other side's agreement first, so its book is the one recorded as
	// theirs; then the records its rows rely on, in their books' order.
	pairs := []held{{pair: x.Book.Agreement, read: agreement}}
	var rest []held
	for _, raw := range mapValues(x.Book.ReliedOn) {
		read, err := xdealv1.VerifyBook(raw)
		if err != nil {
			return cli.InputError("a record of the copy does not verify: " + err.Error())
		}
		rest = append(rest, held{pair: raw, read: read})
	}
	slices.SortFunc(rest, func(a, b held) int {
		if c := strings.Compare(a.read.LogID, b.read.LogID); c != 0 {
			return c
		}
		return int(a.read.Seq) - int(b.read.Seq)
	})
	pairs = append(pairs, rest...)
	var out []map[string]any
	var fault, refusedRuling bool
	for _, h := range pairs {
		row := map[string]any{"record_type": h.read.Record.Block.RecordType, "seq": h.read.Seq}
		res, rerr := receiveFromStore(ctx, s.shelf, h.pair, nil)
		isRuling := h.read.Record.Block.RecordType == xdealv1.TypeRuling
		switch {
		case rerr != nil:
			row["refused"] = rerr.Error()
			refusedRuling = refusedRuling || isRuling
		case res.Record != nil:
			row["record"] = recordWords(res.Record)
			fault = fault || row["record"] == storeFault
			// Only the other side's own book is noted as theirs: a ruling of
			// the case book, or a record of this holder's book, is not.
			if (res.Record.Stored || res.Record.Duplicate) && h.read.LogID == agreement.LogID {
				info := &receivedInfo{kind: h.read.Record.Block.RecordType, dealID: h.read.Record.Block.DealID, book: &h.read}
				if err := s.noteReceived(ctx, info); err != nil {
					return err
				}
			}
			if w, err := s.conflictWords(ctx, &receivedInfo{kind: h.read.Record.Block.RecordType, dealID: h.read.Record.Block.DealID, book: &h.read}, res.Record); err != nil {
				return err
			} else if w != "" {
				row["record"] = w
			}
		}
		if isRuling {
			if d, err := xdealv1.Digest(h.read.Record); err == nil {
				row["ruling"] = d
			}
		}
		out = append(out, row)
	}
	switch {
	case fault:
		_ = cli.Output(c, map[string]any{"records": out})
		return fmt.Errorf("%w: %s", cli.ErrConflict, storeFault)
	case refusedRuling:
		// A ruling the copy carries that this holder refuses is what the
		// copy is for (an adjudicator that gave each side another ruling): it is
		// not a quiet success.
		_ = cli.Output(c, map[string]any{"records": out})
		return fmt.Errorf("%w: a ruling the copy carries was refused; see its row", cli.ErrConflict)
	}
	return cli.Output(c, map[string]any{"records": out})
}

// mapValues are m's values in key order.
func mapValues(m map[string]json.RawMessage) []json.RawMessage {
	keys := slices.Sorted(maps.Keys(m))
	out := make([]json.RawMessage, len(keys))
	for i, k := range keys {
		out[i] = m[k]
	}
	return out
}

// noteReceived records what the deal store needs of a record the shelf took
// (Store.NoteReceived): the offer's payload to answer it, the deal's row, the
// other side's book and its agreement.
func (s *dealSession) noteReceived(ctx context.Context, info *receivedInfo) error {
	if info == nil {
		return nil
	}
	st, err := s.dealStore(ctx)
	if err != nil {
		return err
	}
	return libErr(st.NoteReceived(ctx, dealapi.Received{Sent: info.sent, Book: info.book, Pair: info.raw}))
}

// receivedStatement is the statement body of the record just received, when
// it is one.
func receivedStatement(info *receivedInfo) (xdealv1.StatementBody, bool) {
	if info == nil || info.book == nil {
		return xdealv1.StatementBody{}, false
	}
	switch b := info.book.Record.Body.(type) {
	case *xdealv1.StatementBody:
		return *b, true
	case xdealv1.StatementBody:
		return b, true
	}
	return xdealv1.StatementBody{}, false
}

// buyersOffer reports whether a received record is an offer to buy, which
// opens the holder's deal as the seller's.
func buyersOffer(info *receivedInfo) bool {
	if info == nil || info.sent == nil || info.kind != xdealv1.TypePropose {
		return false
	}
	prop, ok := proposeOf(info.sent.Record)
	return ok && prop.Role == xdealv1.RoleBuyer
}
