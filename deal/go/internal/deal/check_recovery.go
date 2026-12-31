// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	emit "github.com/action-state-group/capsule-evidence/go"
	emitartifact "github.com/action-state-group/capsule-evidence/go/artifact"
	"github.com/spf13/cobra"
)

// Recovery of a send's check-action-record/v0 (evidencebook#1365).
//
// The gate seals the check's answer, then the store commits the send, then the
// action record is sealed. A process that dies between the commit and the seal
// leaves a committed send with no action record. So the gate freezes the record's
// seal request once, after the answer is sealed, and the store commits that
// request in the send's own row, in the transaction that commits the send
// (SendIn.Binding). The request names the answer the gate used, so the send and
// its answer are one fact of the store. Every seal of the record, the first
// one and each recovery, publishes exactly that stored request: never a record
// the current run's gate builds, never a file a caller gives. One send
// therefore has one record capsule, whoever seals it and however often.
//
// The stored binding is trusted as store state. Whoever can write the store's
// file can already forge the send it describes, so recovery authenticates
// nothing beyond what the store holds; it only refuses a recovery input that
// disagrees with it.

// nothingToRecover says why a send has no record left to seal. The automatic
// path treats it as "not a recovery" and goes on; the manual path reports it.
type nothingToRecover struct{ reason string }

func (e *nothingToRecover) Error() string { return e.reason }

// freeze builds the action record's seal request for the send the gate
// allowed: the record is the gate's, as a send that ran. The request is built
// once; its bytes are what the store keeps with the send and what finishGate
// later compares with the stored binding to tell this attempt's commit from
// another's.
func (g *sendGate) freeze() (json.RawMessage, error) {
	rec := maps.Clone(g.record)
	rec["decision"], rec["ran"] = g.decision, true
	req, err := g.checker.ActionRecordRequest(g.actionDigest, rec)
	if err != nil {
		return nil, err
	}
	if g.frozen, err = json.Marshal(req); err != nil {
		return nil, err
	}
	return g.frozen, nil
}

// storedRecord is the frozen request a send's stored binding holds and the
// fields of its record that recovery checks.
type storedRecord struct {
	req                       cli.Request
	payload                   map[string]any
	digest, answer, humanAnsw string
}

func readBinding(raw json.RawMessage) (*storedRecord, error) {
	if len(raw) == 0 {
		return nil, &nothingToRecover{"this send carries no check binding (its profile pinned no check plugin when it was sent, or it was sent before the binding was stored), so there is no check record to recover"}
	}
	r := &storedRecord{}
	if err := json.Unmarshal(raw, &r.req); err != nil {
		return nil, fmt.Errorf("%w: the send's stored check binding is not a seal request: %v", cli.ErrConflict, err)
	}
	if err := json.Unmarshal(r.req.Payload, &r.payload); err != nil {
		return nil, fmt.Errorf("%w: the send's stored check binding holds no record: %v", cli.ErrConflict, err)
	}
	r.digest, _ = r.payload["action_digest"].(string)
	r.answer, _ = r.payload["answer_capsule_id"].(string)
	r.humanAnsw, _ = r.payload["human_answer_capsule_id"].(string)
	if r.payload["kind"] != "check-action-record/v0" || r.digest == "" || r.answer == "" || r.payload["ran"] != true {
		return nil, fmt.Errorf("%w: the send's stored check binding is not a check-action-record/v0 of a send that ran, bound to an answer", cli.ErrConflict)
	}
	return r, nil
}

// recovered is what a recovery found or did.
type recovered struct {
	// RecordID is the action record's capsule id; Already says it was sealed
	// before this call, so nothing was written.
	RecordID string
	Already  bool
}

// recoverCheckRecord seals the action record of the send on check from its
// stored binding, unless it is already sealed. It never runs the checker,
// never claims or spends an approval and never writes to the send. supplied,
// when not nil, is a request file the caller holds: it is only
// compared with the stored binding, and any field that differs refuses the
// recovery before anything is sealed.
func (s *dealSession) recoverCheckRecord(ctx context.Context, st *dealapi.Store, dealID, check string, supplied *cli.Request) (recovered, error) {
	send, err := st.SendOf(ctx, dealID, check)
	if err != nil {
		return recovered{}, err
	}
	if send == nil {
		return recovered{}, &nothingToRecover{"check " + check + " has no committed send on deal " + dealID + ", so there is nothing to recover: nothing was sent"}
	}
	bound, err := readBinding(send.Binding)
	if err != nil {
		return recovered{}, err
	}
	if s.contract == nil {
		return recovered{}, &nothingToRecover{"this profile pins no check plugin, so there is no check record to recover"}
	}
	checker, err := s.checker(ctx)
	if err != nil {
		return recovered{}, err
	}
	if err := checkBoundAnswer(ctx, checker, bound); err != nil {
		return recovered{}, err
	}
	if supplied != nil {
		if err := matchSupplied(supplied, bound); err != nil {
			return recovered{}, err
		}
	}
	if id, found, err := checker.FindActionRecord(ctx, bound.answer, bound.humanAnsw); err != nil {
		return recovered{}, err
	} else if found {
		return recovered{RecordID: id, Already: true}, nil
	}
	// FindActionRecord cannot see a record whose payload was purged, and the
	// original store refuses a capsule it holds: look for the frozen request's
	// own capsule, whose signed action id is unique to it.
	if id, found, err := findByActionID(ctx, checker, bound.req.Capsule.ActionID); err != nil {
		return recovered{}, err
	} else if found {
		return recovered{RecordID: id, Already: true}, nil
	}
	pub, err := checker.PublishFrozen(ctx, bound.req)
	if err != nil {
		return recovered{}, err
	}
	return recovered{RecordID: pub.CapsuleID}, nil
}

// findByActionID is the capsule of the log whose action id is actionID.
func findByActionID(ctx context.Context, checker cli.Checker, actionID string) (id string, found bool, err error) {
	err = checker.Log.Entries(ctx, func(rid string, rec emitartifact.Record) bool {
		capsule, derr := emit.DecodePayload(rec.Capsule)
		if derr != nil {
			return false
		}
		if aid, _ := capsule["action_id"].(string); aid == actionID {
			id, found = rid, true
			return true
		}
		return false
	})
	return id, found, err
}

// checkBoundAnswer is that the check log holds the answer the binding names,
// for the action digest the binding names.
func checkBoundAnswer(ctx context.Context, checker cli.Checker, bound *storedRecord) error {
	rec, err := checker.Log.Get(ctx, bound.answer)
	if err != nil {
		return fmt.Errorf("%w: the check log holds no answer %s, which the send was bound to", cli.ErrConflict, bound.answer)
	}
	var p map[string]any
	for _, a := range rec.Artifacts {
		if a.Name == "payload" && a.State == emitartifact.Present {
			_ = json.Unmarshal(a.Content, &p)
		}
	}
	if p != nil && p["action_digest"] != bound.digest {
		return fmt.Errorf("%w: the answer %s the send was bound to answers another action than the one the binding names", cli.ErrConflict, bound.answer)
	}
	return nil
}

// matchSupplied refuses a frozen request whose record differs from the one
// the send's stored binding holds, naming the fields that differ.
func matchSupplied(req *cli.Request, bound *storedRecord) error {
	var got map[string]any
	if err := json.Unmarshal(req.Payload, &got); err != nil {
		return cli.InputError("--check-record-request holds no check record: its payload is not a JSON object")
	}
	var differ []string
	for k, want := range bound.payload {
		if g, ok := got[k]; !ok || !reflect.DeepEqual(g, want) {
			differ = append(differ, k)
		}
	}
	for k := range got {
		if _, ok := bound.payload[k]; !ok {
			differ = append(differ, k)
		}
	}
	if len(differ) == 0 {
		return nil
	}
	slices.Sort(differ)
	return cli.InputError("--check-record-request names another record than the one this send was bound to when it was committed (" + strings.Join(differ, ", ") + " differ): refused, nothing was sealed and the send is unchanged")
}

// sealOwn seals the action record of the send this attempt committed, from the
// stored binding. It is for finishGate only, which has established that the
// stored binding is this attempt's.
func sealOwn(ctx context.Context, checker cli.Checker, send *dealapi.Send) (cli.Publication, error) {
	bound, err := readBinding(send.Binding)
	if err != nil {
		return cli.Publication{}, err
	}
	return checker.PublishFrozen(ctx, bound.req)
}

// ownsSend is whether the send's stored binding is the request this attempt
// froze: the request is unique to the attempt (its own answer id and
// timestamp), so a send committed by another attempt, or by a version that
// stored none, is never this attempt's.
func (g *sendGate) ownsSend(send *dealapi.Send) bool {
	return len(g.frozen) > 0 && bytes.Equal(send.Binding, g.frozen)
}

// finishCheckRecord is `deal settle --finish-check-record`: the manual way to
// seal the action record of a send whose record was not sealed.
func (s *dealSession) finishCheckRecord(ctx context.Context, c *cobra.Command, st *dealapi.Store, in settleIn) error {
	var supplied *cli.Request
	if in.checkRecordRequest != "" {
		raw, err := cli.ReadInput(in.checkRecordRequest)
		if err != nil {
			return err
		}
		var req cli.Request
		if err := cli.DecodeJSONAs("--check-record-request", raw, &req); err != nil {
			return err
		}
		supplied = &req
	}
	rec, err := s.recoverCheckRecord(ctx, st, in.dealID, in.check, supplied)
	if err != nil {
		var n *nothingToRecover
		if errors.As(err, &n) {
			return cli.InputError(n.reason)
		}
		return recoveryErr(c, err)
	}
	result := map[string]any{"deal_id": in.dealID, "check": in.check, "record_capsule_id": rec.RecordID, "recovered": !rec.Already, "already_sealed": rec.Already}
	send, err := st.SendOf(ctx, in.dealID, in.check)
	if err != nil {
		return err
	}
	if note, lost := noNoticeYet(ctx, st, send); note != "" {
		result["statement_note"] = note
		if lost {
			result["note"] = askBeforePaying
		}
	}
	return cli.Output(c, result)
}

// recoverAfterRerun is the automatic way: the same `deal settle --sent` run
// again completes a committed send whose record is not sealed. It runs before
// anything else of the send, so the checker is not run and nothing is sent
// again, whatever state the send is in. It reports false when there is nothing
// to recover (no binding, or the record is already sealed) and the command
// goes on as it would have.
func (s *dealSession) recoverAfterRerun(ctx context.Context, c *cobra.Command, st *dealapi.Store, in settleIn) (bool, error) {
	if s.contract == nil {
		return false, nil
	}
	rec, err := s.recoverCheckRecord(ctx, st, in.dealID, in.check, nil)
	var n *nothingToRecover
	switch {
	case errors.As(err, &n):
		return false, nil
	case err != nil:
		return true, recoveryErr(c, err)
	case rec.Already:
		return false, nil
	}
	send, err := st.SendOf(ctx, in.dealID, in.check)
	if err != nil || send == nil {
		return true, err
	}
	// Not the result of a send: it carries no `sent` and no hand-off line, so
	// it is never read as the go to hand a payment to the rail.
	result := map[string]any{"deal_id": in.dealID, "check": in.check, "recovered": true, "record_capsule_id": rec.RecordID,
		"amount_minor": send.AmountMinor, "currency": send.Currency, "payment_ref_type": send.RefType, "payment_ref": send.Ref,
		"note": "this send was committed earlier and nothing was sent again: only its check record was sealed now. Look the payment up on the rail by its reference; if the rail does not have it, do not hand it over on your own: tell the user it is counted as in flight but was not made, and ask how to go on"}
	if note, lost := noNoticeYet(ctx, st, send); lost {
		result["statement_note"] = note
	} else if in.out != "" {
		if made, err := s.writeKeptNotice(ctx, c, st, in, result); err != nil {
			result["statement_error"] = err.Error()
		} else if made {
			result["statement"] = in.out
		}
	} else if note != "" {
		result["statement_note"] = note
	}
	return true, cli.Output(c, result)
}

// recoveryErr is a recovery that could not seal: pending (exit 4), as the
// send's own run reports it, with the way to try again.
func recoveryErr(c *cobra.Command, err error) error {
	if errors.Is(err, cli.ErrConflict) || errors.Is(err, cli.ErrPending) {
		return err
	}
	fmt.Fprintln(c.ErrOrStderr(), "the check record is still not sealed (exit 4; nothing is sent again): run the same command again, or `deal settle --deal DEAL --check CHECK --finish-check-record`")
	return errors.Join(cli.ErrPending, err)
}
