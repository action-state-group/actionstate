// SPDX-License-Identifier: Apache-2.0

// The payments a deal sent, held to their sealed "payment sent" records
// before anything counts them.

package deal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

const paymentSentSource = "payment_sent"

// copyIsSilent follows the named record when a copy for someone else is
// written: nothing in the file says it.
const copyIsSilent = " This copy does not say so."

// sentCommitment is the detail commitment of a "payment sent" record, "" for
// any other record.
func sentCommitment(r sealedRecord) string {
	var v struct {
		Body struct {
			Source     string `json:"source"`
			Commitment string `json:"detail_commitment"`
		} `json:"body"`
	}
	if r.recordType != xdealv1.TypeEvidence || json.Unmarshal(r.content, &v) != nil || v.Body.Source != paymentSentSource {
		return ""
	}
	return v.Body.Commitment
}

// sentAltered refuses for a payment whose stored state is not what was sealed,
// naming its record. Nothing can repair it.
func sentAltered(dealID, recordID string) error {
	return sealedRefusal(&dealapi.AlteredError{RecordID: recordID, Kind: dealapi.AlteredKind("act"), DealID: dealID, NoRepair: true})
}

type sentRow struct {
	n, amount                               int64
	check, currency, refType, ref, reverses string
}

func (s *dealSession) sentRows(ctx context.Context, dealID string) (_ []sentRow, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT event_n, check_digest, amount_minor, currency, ref_type, ref_value, reverses FROM deal_v1_sends WHERE deal_id=?`, dealID)
	if err != nil {
		if strings.Contains(err.Error(), "no such table") {
			return nil, nil
		}
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	var out []sentRow
	for rows.Next() {
		var r sentRow
		if err := rows.Scan(&r.n, &r.check, &r.amount, &r.currency, &r.refType, &r.ref, &r.reverses); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ownNote is that the step is a person's own evidence note, which may name any
// source and say anything: its detail is what record committed to, and is not
// the text a send commits to. A send's step rewritten as a note is neither.
func ownNote(ev dealEvent, record sealedRecord) bool {
	if ev.Kind != xdealv1.TypeEvidence || ev.Evidence == nil || ev.Evidence.Detail == "" {
		return false
	}
	// A send commits to exactly these five members (storeSend), compact and with
	// the keys in order. Other bytes, a person's own layout of the same five or
	// what a send printed, are not that text.
	var send map[string]json.RawMessage
	if json.Unmarshal([]byte(ev.Evidence.Detail), &send) == nil && len(send) == 5 &&
		send["check"] != nil && send["amount_minor"] != nil && send["currency"] != nil && send["ref_type"] != nil && send["ref"] != nil {
		if text, err := json.Marshal(send); err != nil || string(text) == ev.Evidence.Detail {
			return false
		}
	}
	commitment, err := dealprofile.CommitText(ev.Nonces["detail"], ev.Evidence.Detail)
	return err == nil && commitment == sentCommitment(record)
}

// sentAsSealed refuses unless every send of the deal has its act step, that
// step's record is the "payment sent" record committing to the send, and the
// act says the same. events are the verified steps, one for each of steps.
func (s *dealSession) sentAsSealed(ctx context.Context, dealID string, steps []storedStep, events []sealedEvent, journal map[string]sealedRecord) error {
	sends, err := s.sentRows(ctx, dealID)
	if err != nil {
		return err
	}
	// A step holding a "payment sent" record has its send: with the send gone,
	// nothing would hold the step's figures to the record.
	for i, st := range steps {
		if sentCommitment(journal[st.digest]) != "" && !slices.ContainsFunc(sends, func(r sentRow) bool { return r.n == st.n }) &&
			(i >= len(events) || !ownNote(events[i].Event, journal[st.digest])) {
			return sentAltered(dealID, cli.FirstNonEmpty(journal[st.digest].id, v1EventID(dealID, st.n)))
		}
	}
	for _, row := range sends {
		i := slices.IndexFunc(steps, func(st storedStep) bool { return st.n == row.n })
		if i < 0 || i >= len(events) {
			return sentAltered(dealID, v1EventID(dealID, row.n))
		}
		bad := sentAltered(dealID, cli.FirstNonEmpty(journal[steps[i].digest].id, v1EventID(dealID, row.n)))
		ev := events[i].Event
		text, err := json.Marshal(map[string]any{"check": row.check, "amount_minor": row.amount, "currency": row.currency, "ref_type": row.refType, "ref": row.ref})
		if err != nil {
			return err
		}
		commitment, err := dealprofile.CommitText(ev.Nonces["sent"], string(text))
		if err != nil || ev.Act == nil || commitment != sentCommitment(journal[steps[i].digest]) {
			return bad
		}
		ci := slices.IndexFunc(events, func(se sealedEvent) bool { return se.Digest == row.check && se.Event.Snapshot != nil })
		if ci < 0 {
			return bad
		}
		a, action := ev.Act, events[ci].Event.Snapshot.Action
		if a.Action != action || a.Currency != row.currency || a.Reference != row.ref || action == "pay" && (a.Reverses != "" || row.reverses != "") {
			return bad
		}
		switch {
		case a.AmountMinor != nil:
			if *a.AmountMinor != row.amount || action == "pay" && a.Direction != "out" {
				return bad
			}
		case a.Direction != "":
			return bad
		default:
			// An act counts no amount only where the sealed record says the
			// payment failed.
			failed, err := s.sealedFailure(ctx, dealID, row.check)
			if err != nil {
				return err
			}
			if !failed {
				return bad
			}
		}
	}
	return nil
}

// holdsAsSeller is that the deal's own agreement says its holder sells: false
// when none says so.
func (s *dealSession) holdsAsSeller(ctx context.Context, dealID string) bool {
	d, err := s.v1DealOf(ctx, dealID)
	if err != nil || d == nil {
		return false
	}
	book, err := s.ownBookV1(ctx, d)
	if err != nil || len(book) == 0 {
		return false
	}
	ag, ok := agreeOf(book[0])
	return ok && ag.Role == xdealv1.RoleSeller
}

// sentMismatch names the record of a payment of dealID that does not match what
// was sealed, for a command that only reads the deal: "" when none does. It
// writes nothing and stops nothing.
func (s *dealSession) sentMismatch(ctx context.Context, dealID string) string {
	bad, uncompared, secret := s.badRecords, s.uncompared, s.secret
	defer func() { s.badRecords, s.uncompared, s.secret = bad, uncompared, secret }()
	// A read-only session has not loaded the store's secret, which the
	// comparison of each step with its record needs.
	if len(s.secret) == 0 {
		if err := s.db.QueryRowContext(ctx, `SELECT secret FROM deal_store WHERE id=1`).Scan(&s.secret); err != nil {
			return ""
		}
	}
	_, _, err := s.verifyRead(ctx, dealID)
	var refusal *alteredRefusal
	if !errors.As(err, &refusal) || !refusal.fact.NoRepair {
		return ""
	}
	return fmt.Sprintf("The contents of record %s (%s) in deal %s no longer match what was sealed.",
		refusal.fact.RecordID, refusal.fact.Kind, dealID)
}

// sealedFailure is that the latest payer leg of check in the deal's own book
// says the payment failed.
func (s *dealSession) sealedFailure(ctx context.Context, dealID, check string) (bool, error) {
	d, err := s.v1DealOf(ctx, dealID)
	if err != nil || d == nil {
		return false, err
	}
	book, err := s.ownBookV1(ctx, d)
	if err != nil {
		return false, err
	}
	failed := false
	for _, r := range book {
		b, ok := settleOf(r)
		if !ok || b.Leg != xdealv1.LegPayer || b.Check == nil || b.Check.Digest != check {
			continue
		}
		member, err := s.ownSettleMember(ctx, d, int(r.Block.Seq))
		if err != nil {
			return false, err
		}
		var m struct {
			Status string `json:"status"`
		}
		if err := json.Unmarshal(member, &m); err != nil {
			return false, err
		}
		failed = m.Status == legFailed
	}
	return failed, nil
}

// sentSince is whether a payment of snap's amount and currency was sealed as
// sent after the record verdict, by the journal's order.
func (s *dealSession) sentSince(ctx context.Context, events []sealedEvent, verdict string, snap dealSnapshot) (bool, error) {
	if snap.AmountMinor == nil {
		return false, nil
	}
	journal, err := s.sealedJournal(ctx)
	if err != nil {
		return false, err
	}
	checked, currency := journal[verdict].seq, paidCurrency(events, &snap)
	return slices.ContainsFunc(events, func(se sealedEvent) bool {
		a := se.Event.Act
		if a == nil || a.Action != "pay" || a.AmountMinor == nil || *a.AmountMinor != *snap.AmountMinor || !strings.EqualFold(a.Currency, currency) {
			return false
		}
		// A record not yet appended has no place: it counts as later.
		seq := journal[se.Digest].seq
		return sentCommitment(journal[se.Digest]) != "" && (seq == 0 || seq > checked)
	}), nil
}
