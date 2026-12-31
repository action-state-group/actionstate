// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// `deal perform` and `deal statement` on an x-deal-v1 deal
// (xdealv1-write-path §13, evidencebook#626 B2). A perform is an act: it
// rests on the holder's passing commit check, the first one is gated until
// the counterparty's stamp proof covers its agreement (u610, u611), and its
// authorization (xdealv1.CheckActs) is checked on the finished record. A
// statement says how a row went; it is never gated and cites no check. Both
// are package deal's Store.Perform and Store.Statement (evidencebook#899),
// which seal one record in the holder's deal book; this file reads their
// flags and writes the file that travels to the other side.
//
// The deal book is the source of truth for acts. After the append, an act
// writes v0's act event to the deal's local list, so the next card's spend so
// far and its used approvals read it unchanged; a run that stops in between is
// repaired by reconcileV1Acts on the next command.

// parseStatementFlags reads --statement row=value[:remedy]. The value is
// met, not_met or cannot_tell (PROFILE §3.3); the rows and remedies are held
// to the offer by package deal.
func parseStatementFlags(flags []string) ([]xdealv1.StatementItem, error) {
	out := []xdealv1.StatementItem{}
	for _, f := range flags {
		row, rest, ok := strings.Cut(f, "=")
		if !ok || row == "" || rest == "" {
			return nil, cli.InputError("--statement " + f + ": write row=value, or row=value:remedy, where value is met, not_met or cannot_tell")
		}
		value, remedy, _ := strings.Cut(rest, ":")
		switch value {
		case "met", "not_met", "cannot_tell":
		default:
			return nil, cli.InputError("--statement " + f + ": the value is met, not_met or cannot_tell")
		}
		out = append(out, xdealv1.StatementItem{Row: row, Value: value, Remedy: remedy})
	}
	return out, nil
}

// v1Store readies a session for a deal-book verb: the store in the new
// layout, its tables and the plugin's own.
func (s *dealSession) v1Store(ctx context.Context) (*dealapi.Store, error) {
	if _, err := s.requireMigrated(ctx); err != nil {
		return nil, err
	}
	if err := s.ensureV1Tables(ctx); err != nil {
		return nil, err
	}
	return s.dealStore(ctx)
}

// v1ActSession is v1Store for an act: an act a stopped run appended to the
// holder's book but did not record locally is recorded first, so the act's
// authorization and the next card read every act (xdealv1-write-path §13
// item 8). It returns the deal's local events and the holder's book, both
// empty for a deal the holder has not agreed, which package deal refuses.
func (s *dealSession) v1ActSession(ctx context.Context, dealID string) (*dealapi.Store, []sealedEvent, []xdealv1.Record, error) {
	st, err := s.v1Store(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	// An act is taken on the limit and the answers as sealed, read before
	// anything a stopped run left is appended (actionstate#4319).
	if _, err := s.decide(ctx, dealID); err != nil {
		return nil, nil, nil, err
	}
	d, err := st.Repair(ctx, dealID)
	if err != nil {
		return nil, nil, nil, libErr(err)
	}
	if d == nil || d.OwnAgreementID == "" {
		return st, nil, nil, nil
	}
	book, err := st.OwnBook(ctx, d)
	if err != nil {
		return nil, nil, nil, libErr(err)
	}
	events, err := s.reconcileV1Acts(ctx, dealID, book)
	if err != nil {
		return nil, nil, nil, err
	}
	return st, events, book, nil
}

// returnWords is the record digest of the person's latest message, which a
// buyer's return with no check rests on: its words must name the condition
// (used or unused) the return records.
func returnWords(events []sealedEvent, condition string) (string, error) {
	for i := len(events) - 1; i >= 0; i-- {
		ev := events[i].Event
		if ev.Message == nil || ev.Message.From != "user" {
			continue
		}
		if !dealapi.NamesCondition(ev.Message.Text, condition) {
			return "", cli.InputError("the person's latest words are not plainly \"" + condition + "\": ask them \"Is it used or unused?\", and seal their answer as it is with `deal note --kind message`, from user (a return may also rest on a passing --check)")
		}
		return events[i].Digest, nil
	}
	return "", cli.InputError("a return with no --check rests on the person's own words: seal what they said with `deal note --kind message`, from user, first")
}

// refuseExistingOut refuses an --out that is already there for a new record:
// an old command run again must not seal a record only to fail on its file.
func refuseExistingOut(out string) error {
	if out == "" {
		return nil
	}
	// Lstat, so a dangling link at the path counts as there too.
	if _, err := os.Lstat(out); err == nil {
		return cli.InputError(out + " exists: --out names a new file, and this seals a new record")
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// v1Acts are the holder's own acts of a deal, in book order: its perform and
// settle records.
func v1Acts(book []xdealv1.Record) []xdealv1.Record {
	var out []xdealv1.Record
	for _, r := range book {
		if r.Block.RecordType == xdealv1.TypePerform || r.Block.RecordType == xdealv1.TypeSettle {
			out = append(out, r)
		}
	}
	return out
}

// authorizeV1Act runs the library's authorization (x-deal-v1 §8, with
// x-deal-v0's rule 5 on a settled amount) over the deal's journal records and
// its acts, the candidate last, and returns the candidate's.
func (s *dealSession) authorizeV1Act(ctx context.Context, dealID string, earlier []xdealv1.Record, act xdealv1.Record) (*xdealv1.ActAuthorization, error) {
	return s.authorizeV1ActWith(ctx, dealID, earlier, act, nil)
}

// authorizeV1ActWith is authorizeV1Act for an act whose Capsule carries the
// settlement member given, which rule 5 holds to the checked amount. It is
// package deal's Store.Authorize, its refusal told apart as
// notAuthorizedError.
func (s *dealSession) authorizeV1ActWith(ctx context.Context, dealID string, earlier []xdealv1.Record, act xdealv1.Record, member json.RawMessage) (*xdealv1.ActAuthorization, error) {
	st, err := s.dealStore(ctx)
	if err != nil {
		return nil, err
	}
	auth, err := st.Authorize(ctx, dealID, earlier, act, member)
	var refused *dealapi.NotAuthorizedError
	if errors.As(err, &refused) {
		return nil, notAuthorizedError{refused.Err}
	}
	return auth, err
}

// refuseStaleApproval refuses an act whose authorizing approval deal note
// marked not applied: answered after a later check or a changed detail, or a
// second answer (evidencebook#790). The library reads the sealed approval,
// which says what the user chose; the reason lives on the local event, as
// x-deal-v0's action rule reads it (Approval.Reason == "").
func refuseStaleApproval(events []sealedEvent, auth *xdealv1.ActAuthorization) error {
	if auth == nil {
		return nil
	}
	ad, err := xdealv1.Digest(auth.Approval)
	if err != nil {
		return err
	}
	for _, se := range events {
		if se.Digest == ad && se.Event.Approval != nil && se.Event.Approval.Reason != "" {
			return cli.InputError("the act is not authorized: the user's answer to this check was not applied (" + se.Event.Approval.Reason + "). Run deal check again, show its card, and seal the user's answer to the new check")
		}
	}
	return nil
}

// notAuthorizedError is the library's refusal of an act's authorization, told
// apart from a failure to read the journal.
type notAuthorizedError struct{ err error }

func (e notAuthorizedError) Error() string { return "the act is not authorized: " + e.err.Error() }
func (e notAuthorizedError) Unwrap() error { return cli.InputError(e.Error()) }

// v1EventByDigest is the local event id of the event whose record has digest.
func v1EventByDigest(events []sealedEvent, digest string) string {
	for _, se := range events {
		if se.Digest == digest {
			return se.CapsuleID
		}
	}
	return ""
}

// v1ActEvent is v0's act event for a sealed v1 act: what the next card's spend
// so far and used approvals read (xdealv1-write-path §13 item 9). A perform is
// a commit with no amount.
func v1ActEvent(rec xdealv1.Record, auth *xdealv1.ActAuthorization, events []sealedEvent) (dealEvent, error) {
	ev := dealEvent{Kind: "act"}
	switch b := rec.Body.(type) {
	case *xdealv1.PerformBody:
		ev.Act = &dealAct{Action: "commit", Description: b.Act}
	case xdealv1.PerformBody:
		ev.Act = &dealAct{Action: "commit", Description: b.Act}
	default:
		return dealEvent{}, fmt.Errorf("%w: a %s record has no local act event yet", cli.ErrConflict, rec.Block.RecordType)
	}
	if auth != nil {
		ad, err := xdealv1.Digest(auth.Approval)
		if err != nil {
			return dealEvent{}, err
		}
		ev.Act.AuthorizedBy = v1EventByDigest(events, ad)
		if ev.Act.AuthorizedBy == "" {
			return dealEvent{}, fmt.Errorf("%w: the approval %s that authorized the act has no local step", cli.ErrConflict, ad)
		}
	}
	return ev, nil
}

// storeV1Act writes a sealed act's local event, after the append: its digest
// is the deal-book record's and it has no journal payload. Its time is the
// act's own.
func (s *dealSession) storeV1Act(dealID string, events []sealedEvent, rec xdealv1.Record, digest string, auth *xdealv1.ActAuthorization) (v1PendingStep, error) {
	ev, err := v1ActEvent(rec, auth, events)
	if err != nil {
		return v1PendingStep{}, err
	}
	return s.v1LocalStep(dealID, events, ev, rec.Block.At, digest), nil
}

// reconcileV1Acts gives every act of the holder's book that has no local event
// one, in book order (xdealv1-write-path §13 item 8): a run that stopped after
// the append and before the local event is finished here, by digest, once.
// A settle record is reconciled by reconcileV1Settle.
func (s *dealSession) reconcileV1Acts(ctx context.Context, dealID string, book []xdealv1.Record) ([]sealedEvent, error) {
	events, err := s.v1Events(ctx, dealID)
	if err != nil {
		return nil, err
	}
	acts := v1Acts(book)
	for i, act := range acts {
		digest, err := xdealv1.Digest(act)
		if err != nil {
			return nil, err
		}
		if v1EventByDigest(events, digest) != "" {
			continue
		}
		if b, ok := settleOf(act); ok {
			if events, err = s.reconcileV1Settle(ctx, dealID, book, events, act, b, digest); err != nil {
				return nil, err
			}
			continue
		}
		auth, err := s.authorizeV1Act(ctx, dealID, acts[:i], act)
		var refused notAuthorizedError
		if errors.As(err, &refused) {
			return nil, fmt.Errorf("%w: deal %s's act %s, sealed by an earlier run, no longer passes its authorization: %v", cli.ErrConflict, dealID, digest, refused.err)
		}
		if err != nil {
			return nil, err
		}
		p, err := s.storeV1Act(dealID, events, act, digest, auth)
		if err != nil {
			return nil, err
		}
		stored, err := s.storeV1(ctx, dealID, p)
		if err != nil {
			return nil, afterRecord(err)
		}
		events = append(events, stored...)
	}
	return events, nil
}

// actResult is what an act or statement prints besides the record: the gate's
// answer when it ran, and the digests the person signs.
func actResult(result map[string]any, gate *xdealv1.ActGate, auth *xdealv1.ActAuthorization) {
	if gate != nil && gate.Gated {
		result["first_act_gate"] = gate
	}
	if auth == nil {
		return
	}
	var signs []string
	if auth.NeedsPersonSignature {
		signs = append(signs, auth.ApprovalDigest)
	}
	signs = append(signs, auth.LimitApprovals...)
	if auth.Intent != "" {
		signs = append(signs, auth.Intent)
	}
	if len(signs) > 0 {
		// x-deal-v1 §8: the act must not be relied on until the person's
		// signatures over these are held; AAC#627 defines where they travel.
		result["person_signs"] = signs
		result["person_signature"] = "missing"
	}
}

const performLong = `Seal a perform record in your deal book of an x-deal-v1 deal: delivery or
another act you did, with what you observed, and write the file to send to
--out. The other side counts it with deal receive.

The output lists the record digests the person must sign with their own key
(person_signature: missing). Until those signatures are held, no one should
rely on this act. The person cannot add them yet: where they travel is still
being defined (agent-action-capsule#627).

The act rests on your passing commit check (--check, from deal check; a return
or a receipt may cite none, see below): it is
sealed only when that check's verdict has its approval, that answer was
applied (deal note gave no "reason" with it: no later check or changed detail
came first), and the approval has authorized no other act. Your first act is refused
until you hold the other side's stamp proof on its agreement (deal receive
brings it); run deal perform again then. If the other side runs no stamping,
the act is sealed and the output says no stamp proof came.

--statement row=value says how a row went (met, not_met or cannot_tell, with
:remedy for a remedy the row allows); --mark names the offer's named record
this act is, so a row whose date hangs on it starts; --remedy-row makes the
act a remedy for that row.

A return is an act too: the buyer's --act return_used or return_unused, the
seller's --act return_received_used or return_received_unused, the
condition stated or found. Neither side needs --check for it. A seller's
receipt needs nothing more. A buyer's return with no --check rests on the
person's own words: seal them first with deal note --kind message, from
user. They are a plain answer to "Is it used or unused?" (like "used", "I
used it, return it" or "it's unused"); anything else is asked again. One
message covers one return. A return that
changes the shop, the address or a fee still rests on a check. Whichever side records second passes --answers
with the record_id the other side's perform printed for its return or
receipt. The two pair when the named record is the other side's return or
receipt on this deal and answers none itself, and no earlier record of this
book already names it; the History card (standard_history/6) then shows one
return recorded by both. A record that pairs with none is one side's alone.
The card's returns tally counts the returns on deals the holder bought; a
seller's card carries its receipts in the deal entries only.

Run again with the same flags, it rewrites the
same file and seals nothing new. An --out file that already exists is
refused for a new record.`

func dealPerformCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "perform",
		Short: "Seal an act you did on an x-deal-v1 deal (delivery or another act) and write the file to send",
		Long:  performLong,
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			dealID, _ := c.Flags().GetString("deal")
			check, _ := c.Flags().GetString("check")
			act, _ := c.Flags().GetString("act")
			observed, _ := c.Flags().GetString("observed")
			statements, _ := c.Flags().GetStringArray("statement")
			marks, _ := c.Flags().GetStringArray("mark")
			remedyRow, _ := c.Flags().GetString("remedy-row")
			answers, _ := c.Flags().GetString("answers")
			carrier, _ := c.Flags().GetString("carrier")
			tracking, _ := c.Flags().GetString("tracking")
			out, _ := c.Flags().GetString("out")
			if !dealIDPattern.MatchString(dealID) {
				return cli.InputError("--deal must be a deal id as printed by `deal offer`: deal- followed by 16 hex characters")
			}
			isReturn, buyers, condition := xdealv1.ReturnAct(act)
			if !(isReturn && check == "") && !cli.Hex64.MatchString(check) {
				return cli.InputError("--check is required: your passing commit check, by the check_id `deal check` printed (or its record digest)")
			}
			if strings.TrimSpace(act) == "" || strings.TrimSpace(observed) == "" {
				return cli.InputError("--act and --observed are required: what you did (deliver, ship, ...) and how it was observed (carrier_scan, ...)")
			}
			if answers != "" && !cli.Hex64.MatchString(answers) {
				return cli.InputError("--answers must be the record_id (64 hex characters) the other side's perform printed for its return or receipt")
			}
			// The output says which signatures of the person the act still
			// waits on, so the file to send goes to --out, never standard
			// output, where the push would be all that is printed.
			if out == "" {
				return cli.InputError("--out is required: the file to send, so the output can say which of the person's signatures the act still waits on")
			}
			// A tracking number can identify a person and cannot be taken out
			// of a signed record: it is said before anything is sealed.
			if confirm, _ := c.Flags().GetBool("confirm"); confirm != (tracking != "") {
				if confirm {
					return cli.InputError("--confirm goes with --tracking")
				}
				return cli.InputError(trackingNeedsConfirm)
			}
			v1ReceiveContext(c)
			return runDeal(c, false, func(ctx context.Context, s *dealSession, _ string, _ []sealedEvent) error {
				st, events, _, err := s.v1ActSession(ctx, dealID)
				if err != nil {
					return err
				}
				// A return with no check rests on the person's own words
				// (buyer) or on nothing (a seller's receipt).
				note := ""
				if isReturn && check == "" {
					if buyers {
						if note, err = returnWords(events, condition); err != nil {
							return err
						}
					}
				} else if check, err = s.resolveV1Check(ctx, dealID, check); err != nil {
					// --check may be the check_id deal check printed.
					return err
				}
				stmts, err := parseStatementFlags(statements)
				if err != nil {
					return err
				}
				before, err := s.sealCheck(ctx, dealID, func(_ xdealv1.Record, auth *xdealv1.ActAuthorization) error {
					// An old command run again must not seal a record
					// only to fail on its file.
					if err := refuseExistingOut(out); err != nil {
						return err
					}
					return refuseStaleApproval(events, auth)
				})
				if err != nil {
					return err
				}
				res, err := st.Perform(ctx, dealID, dealapi.PerformIn{
					Check: check, Act: act, Observed: observed, Statements: stmts, Marks: marks, RemedyRow: remedyRow, Answers: answers, Note: note, Carrier: carrier, Tracking: tracking,
					Before: before,
				})
				if err != nil {
					return libErr(err)
				}
				if !res.Again {
					// The act's local event, after the append: the next
					// card's spend so far and used approvals read it.
					p, err := s.storeV1Act(dealID, events, res.Record, res.Digest, res.Authorization)
					if err != nil {
						return err
					}
					if _, err := s.storeV1(ctx, dealID, p); err != nil {
						return afterRecord(err)
					}
				}
				result := map[string]any{"deal_id": dealID, "record": xdealv1.TypePerform, "digest": res.Digest, "record_id": res.RecordID, "seq": res.Seq}
				actResult(result, res.Gate, res.Authorization)
				return s.writePush(ctx, c, dealID, res.Pair, out, result)
			})
		},
	}
	cmd.Flags().String("deal", "", "The x-deal-v1 deal (required)")
	cmd.Flags().String("check", "", "Your passing commit check: the check_id deal check printed (or the check record's digest); required except for a return or a receipt")
	cmd.Flags().String("act", "", "What you did, a token such as deliver (required)")
	cmd.Flags().String("observed", "", "How it was observed, a token such as carrier_scan (required)")
	cmd.Flags().StringArray("statement", nil, "row=value[:remedy], how a row went (repeatable)")
	cmd.Flags().StringArray("mark", nil, "A named record of the offer that this act is (repeatable)")
	cmd.Flags().String("remedy-row", "", "Make the act a remedy for this row")
	cmd.Flags().String("carrier", "", "The carrier's name, as you state it; never read as the carrier's confirmation")
	cmd.Flags().String("tracking", "", "The shipment's tracking number, as you state it; needs --confirm: it stays in the record and goes along with every copy that carries the record, copies made for someone else included")
	cmd.Flags().Bool("confirm", false, "With --tracking: the person has been told where the number goes and agrees")
	cmd.Flags().String("answers", "", "On a return or a receipt: the record_id of the other side's return or receipt this one answers")
	cmd.Flags().String("out", "", "Where to write the file to send (required)")
	return cmd
}

const statementLong = `Seal a statement record in your deal book of an x-deal-v1 deal: how one or
more rows went, and write the file to send to --out (standard output with
none). The other side counts it with deal receive, and a row's status reads it.

--statement row=value is repeatable: value is met, not_met or cannot_tell,
with :remedy for a remedy the row allows. A statement can be sent at any
time: it does not wait for the other side's stamp proof, and it needs no
check. Run again with the same flags, it rewrites the same file and seals nothing new. An --out file that already
exists is refused for a new record.

--answer DISPUTE answers a dispute the other side sent: DISPUTE is the record
digest deal receive printed as "dispute" when it took the other side's file.
The statement names that dispute and states only the disputed row, your side's
own words on it. Send the file to the other side; the adjudicator reads it in
your deal book when it gathers the case. A dispute you do not hold, or one
that does not check against the other side's agreement (another adjudicator
or forum), is refused. --answer also takes a claim's digest: a statement of the
other side with a not_met row.

--reached-by says, on your own claim, the way you say you will send it to the other side;
it is your statement, not proof that it arrived.
--cancel-request is the buyer asking to cancel the placed order (run it once to
see what it would seal, then again with --confirm after the person agrees), and
--answer-cancel DIGEST=accepted or DIGEST=refused is the seller's answer to it.
Neither cancels nor refunds anything by itself.`

func dealStatementCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "statement",
		Short: "Say how rows of an x-deal-v1 deal went (met, not_met, cannot_tell) and write the file to send",
		Long:  statementLong,
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			dealID, _ := c.Flags().GetString("deal")
			statements, _ := c.Flags().GetStringArray("statement")
			out, _ := c.Flags().GetString("out")
			answer, _ := c.Flags().GetString("answer")
			reachedBy, _ := c.Flags().GetString("reached-by")
			cancel, _ := c.Flags().GetBool("cancel-request")
			answerCancel, _ := c.Flags().GetString("answer-cancel")
			if c.Flags().Changed("answer") && strings.TrimSpace(answer) == "" {
				return cli.InputError("--answer needs the record digest of the dispute or claim it answers")
			}
			cancelDigest, cancelAnswer, ok := strings.Cut(strings.TrimSpace(answerCancel), "=")
			if c.Flags().Changed("answer-cancel") && (!ok || !cli.Hex64.MatchString(cancelDigest)) {
				return cli.InputError("--answer-cancel is DIGEST=accepted or DIGEST=refused, the digest deal receive printed")
			}
			if !dealIDPattern.MatchString(dealID) {
				return cli.InputError("--deal must be a deal id as printed by `deal offer`: deal- followed by 16 hex characters")
			}
			if len(statements) == 0 && !cancel && cancelDigest == "" {
				return cli.InputError("--statement row=value is required at least once")
			}
			confirm, _ := c.Flags().GetBool("confirm")
			if confirm && !cancel {
				return cli.InputError("--confirm goes with --cancel-request")
			}
			if cancel && (len(statements) > 0 || reachedBy != "" || answer != "" || answerCancel != "") {
				return cli.InputError("--cancel-request goes on its own: no --statement, --reached-by, --answer or --answer-cancel")
			}
			if cancel && !confirm {
				return previewCancelRequest(c, dealID)
			}
			return runDeal(c, false, func(ctx context.Context, s *dealSession, _ string, _ []sealedEvent) error {
				st, err := s.v1Store(ctx)
				if err != nil {
					return err
				}
				stmts, err := parseStatementFlags(statements)
				if err != nil {
					return err
				}
				before, err := s.sealCheck(ctx, dealID, func(xdealv1.Record, *xdealv1.ActAuthorization) error { return refuseExistingOut(out) })
				if err != nil {
					return err
				}
				res, err := st.Statement(ctx, dealID, dealapi.StatementIn{Statements: stmts, Dispute: strings.TrimSpace(answer),
					ReachedBy: reachedBy, CancelRequest: cancel, AnswerCancel: cancelDigest, CancelAnswer: cancelAnswer,
					Before: before})
				if err != nil {
					return libErr(err)
				}
				result := map[string]any{"deal_id": dealID, "record": xdealv1.TypeStatement, "digest": res.Digest, "seq": res.Seq}
				if a := strings.TrimSpace(answer); a != "" {
					// The record says which of the two it answered.
					name := "answers_dispute"
					if names := statementNames(res.Record); names != nil && names.Claim != nil {
						name = "answers_claim"
					}
					result[name] = a
				}
				return s.writePush(ctx, c, dealID, res.Pair, out, result)
			})
		},
	}
	cmd.Flags().String("deal", "", "The x-deal-v1 deal (required)")
	cmd.Flags().StringArray("statement", nil, "row=value[:remedy], how a row went (repeatable; required, except with --cancel-request or --answer-cancel)")
	cmd.Flags().String("answer", "", "Answer the dispute or claim with this record digest (as deal receive printed it); an answer to a dispute states the disputed row only")
	cmd.Flags().String("reached-by", "", reachedByUsage)
	cmd.Flags().Bool("cancel-request", false, "Buyer: ask to cancel the placed order. It cancels and refunds nothing by itself; without --confirm it only shows what it would seal")
	cmd.Flags().Bool("confirm", false, "With --cancel-request: seal it, after the person has seen what it says")
	cmd.Flags().String("answer-cancel", "", "Seller: DIGEST=accepted or DIGEST=refused, answering the buyer's cancel request; it refunds nothing")
	cmd.Flags().String("out", "", "Where to write the file to send (default: standard output)")
	return cmd
}

const reachedByUsage = "On a claim: how you send it to the other side (deal_channel, email, phone_call, marketplace, web, sms, app_chat, whatsapp, telegram, signal, in_person, other)"

const cancelRequestMeans = "It records that you asked to cancel. By itself it does not cancel the order or refund anything."

// previewCancelRequest shows what a cancel request would seal and seals
// nothing: the person agrees to it, then it is run again with --confirm.
func previewCancelRequest(c *cobra.Command, dealID string) error {
	return runDeal(c, false, func(ctx context.Context, s *dealSession, _ string, _ []sealedEvent) error {
		d, err := s.v1DealOf(ctx, dealID)
		if err != nil {
			return err
		}
		if d == nil {
			return cli.InputError("unknown deal: " + dealID)
		}
		if d.Role != xdealv1.RoleBuyer {
			return cli.InputError("only the buyer asks to cancel, and you are the " + d.Role)
		}
		if d.OwnAgreementID == "" {
			return cli.InputError("deal " + dealID + " has no agreement of yours recorded yet, so there is no order to cancel")
		}
		return cli.Output(c, map[string]any{"deal_id": dealID, "record": xdealv1.TypeStatement, "sealed": false,
			"will_seal": map[string]any{"cancel_request": true}, "means": cancelRequestMeans})
	})
}

// statementNames is the record a sealed statement names, or nil.
func statementNames(r xdealv1.Record) *xdealv1.StatementNames {
	switch b := r.Body.(type) {
	case *xdealv1.StatementBody:
		return b.Names
	case xdealv1.StatementBody:
		return b.Names
	}
	return nil
}

const trackingNeedsConfirm = "Nothing was sealed. A tracking number can identify a person. It stays in the record and goes with every copy that carries the record, copies made for someone else included. Tell the person this, and if they agree run it again with --confirm."
