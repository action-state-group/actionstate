package deal

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"syscall"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/actionstate/deal/go/internal/v1body"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// The buyer's side of the approval notice (#4283, PROFILE section 5):
// `deal settle --sent --out` writes what the person's approval of the payment
// was, for the seller, without the limit.

// noticeSays is what a notice says of a payment authorized by an approval of
// approver: "within the limit" only when the person's most-to-pay, in the
// payment's currency, covers what the check held against it and the amount.
func noticeSays(approver string, limit *int64, limitCur string, bound *int64, amount int64, currency string) string {
	if limit == nil || bound == nil || !strings.EqualFold(limitCur, currency) || *bound > *limit || amount > *limit {
		return xdealv1.SaysApprovedOrAllowed
	}
	switch approver {
	case "user", "agent_card":
		return xdealv1.SaysApprovedWithinLimit
	case "standing_intent":
		return xdealv1.SaysAllowedWithinLimit
	}
	return xdealv1.SaysApprovedOrAllowed
}

// approvalNotice is the notice of a payment about to be admitted, to keep with
// its send; nil when there is none to give: the seller keeps no records, or
// the payment rests on no approval.
func (s *dealSession) approvalNotice(ctx context.Context, st *dealapi.Store, events []sealedEvent, in settleIn, auth *xdealv1.ActAuthorization, amount int64, currency string) (*xdealv1.ApprovalNoticeBody, error) {
	if auth == nil {
		return nil, nil
	}
	d, err := st.Deal(ctx, in.dealID)
	if err != nil || d == nil || d.CounterpartyKey == "" || d.OwnAgreementID == "" {
		return nil, err
	}
	own, err := s.ownBookV1(ctx, d)
	if err != nil {
		return nil, err
	}
	var agreement string
	for _, r := range own {
		if ag, ok := agreeOf(r); ok && ag.Kind == xdealv1.KindAgreement && ag.Role == xdealv1.RoleBuyer {
			if agreement, err = xdealv1.Digest(r); err != nil {
				return nil, err
			}
		}
	}
	approval, ok := v1body.As[xdealv1.ApprovalBody](auth.Approval)
	if agreement == "" || !ok {
		return nil, nil
	}
	digest, err := xdealv1.Digest(auth.Approval)
	if err != nil {
		return nil, err
	}
	// The limit in force now, when the payment is authorized, not when the
	// check ran.
	state, err := foldDeal(events)
	if err != nil {
		return nil, err
	}
	var bound *int64
	for _, se := range events {
		if se.Digest == in.check && se.Event.Snapshot != nil {
			proposed := state.terms
			if t := se.Event.Snapshot.Terms; t != nil {
				proposed = overlayTerms(proposed, *t)
			}
			bound, _ = limitBound(proposed, *se.Event.Snapshot)
		}
	}
	limits := state.limits()
	return &xdealv1.ApprovalNoticeBody{
		Agreement: xdealv1.RefTo(agreement), Check: xdealv1.RefTo(in.check), Approval: xdealv1.RefTo(digest),
		AmountMinor: amount, Currency: currency,
		Says: noticeSays(approval.Approver, limits.MaxTotalMinor, cli.FirstNonEmpty(limits.Currency, state.open.Terms.Currency), bound, amount, currency),
	}, nil
}

// writeKeptNotice signs the notice kept with the send on in.check, once, and
// writes it to --out when given: the same bytes every time. It is false when
// the send keeps none.
func (s *dealSession) writeKeptNotice(ctx context.Context, c *cobra.Command, st *dealapi.Store, in settleIn, result map[string]any) (bool, error) { //nolint:antislop // the command's JSON answer, as settle builds it
	sent, ok, err := st.SendApprovalNotice(ctx, in.dealID, in.check)
	if err != nil || !ok {
		return false, libErr(err)
	}
	if in.out == "" {
		return true, nil
	}
	data := append(bytes.Clone(sent.Pair), '\n')
	if !sameFile(in.out, data) {
		if err := cli.AtomicFile(in.out, data, false); err != nil {
			return true, fmt.Errorf("the statement could not be written to %s: %w", in.out, err)
		}
	}
	addStatementNotice(c, result)
	return true, st.MarkWritten(ctx, sent)
}

// lostStatement is what a person is told when the statement of send can never
// be written: a run stopped between sealing it and keeping its file, and the
// sealed record cannot be made into the file again. "" when it was not lost.
// Asking signs a statement not yet signed, which changes nothing of what is
// said of it.
func lostStatement(ctx context.Context, st *dealapi.Store, send *dealapi.Send) string {
	if send == nil || send.Notice == nil {
		return ""
	}
	_, _, err := st.SendApprovalNotice(ctx, send.DealID, send.Check)
	var conflict *dealapi.ConflictError
	if !errors.As(err, &conflict) || conflict.Code != dealapi.CodeRecordNotRebuilt {
		return ""
	}
	return lostStatementText
}

// lostStatementText is what a person is told of a lost statement.
const lostStatementText = "The statement for the seller is lost: a run stopped while making it, and it can't be made again for this payment. That changes nothing about your approval or your limits. Whether the payment went out is a separate question: check your payment account or ask the shop before you pay again."

// askBeforePaying is what the agent is told beside it.
const askBeforePaying = "Do not retry the payment yourself: ask the person first."

// noNoticeYet is what a run that only sealed a check record says of the
// statement kept with that send; "" when it keeps none.
func noNoticeYet(ctx context.Context, st *dealapi.Store, send *dealapi.Send) (string, bool) {
	if send == nil || send.Notice == nil {
		return "", false
	}
	if lost := lostStatement(ctx, st, send); lost != "" {
		return lost, true
	}
	return "no approval statement was written here; run deal settle --deal " + send.DealID + " --check " + send.Check + " --sent --out FILE to write it: it sends nothing again", false
}

// sayNoNotice says it on a send that ended pending.
func (s *dealSession) sayNoNotice(ctx context.Context, w io.Writer, st *dealapi.Store, in settleIn) {
	if send, err := st.SendOf(ctx, in.dealID, in.check); err == nil {
		if note, _ := noNoticeYet(ctx, st, send); note != "" {
			if note == lostStatementText {
				note += " " + askBeforePaying
			}
			_, _ = fmt.Fprintln(w, note)
		}
	}
}

// sameFile says path is a regular file that already holds data. It never
// waits: a pipe nobody writes to would hold the payment, so the file is
// opened without blocking, and no more than data is read.
func sameFile(path string, data []byte) bool {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() {
		return false
	}
	prev, err := io.ReadAll(io.LimitReader(f, int64(len(data))+1))
	return err == nil && bytes.Equal(prev, data)
}

// addStatementNotice is the older reader notice of the statement's own file:
// a seller whose version does not know the record refuses the file and keeps
// the deal. Said on stderr and in the answer.
func addStatementNotice(c *cobra.Command, result map[string]any) { //nolint:antislop // the command's JSON answer, as settle builds it
	const notice = "A seller running a version that does not know this statement refuses the file and keeps the deal. Send it all the same: the payment does not wait on it."
	_, _ = fmt.Fprintln(c.ErrOrStderr(), notice)
	result["reader_notice"] = notice
}

// raisedFor is the person's limit before they raised it over the amount of n,
// and what they raised it to, read from the deal as it stood at each step
// before the payment was sent; ok is false when the record does not show that
// send, when no earlier limit in the payment's currency was below the amount,
// or when what they last raised it to is not the limit the payment was sent
// under. The buyer's own page says so beside the statement, which is
// about the limit in force when the payment was authorized (PROFILE section 5,
// #4675).
func raisedFor(n xdealv1.ApprovalNoticeBody, events []sealedEvent) (from, to int64, ok bool, err error) {
	approval := v1EventByDigest(events, n.Approval.Digest)
	sent := slices.IndexFunc(events, func(se sealedEvent) bool {
		a := se.Event.Act
		return a != nil && approval != "" && a.AuthorizedBy == approval && a.AmountMinor != nil && *a.AmountMinor == n.AmountMinor
	})
	if sent < 0 {
		return 0, 0, false, nil
	}
	events = events[:sent]
	var was, is dealLimitSet
	for i := range events {
		state, err := foldDeal(events[:i+1])
		if err != nil {
			return 0, 0, false, err
		}
		was, is = is, state.limits()
		if was.MaxTotalMinor == nil || is.MaxTotalMinor == nil || *is.MaxTotalMinor <= *was.MaxTotalMinor ||
			!strings.EqualFold(was.Currency, n.Currency) || !strings.EqualFold(is.Currency, n.Currency) {
			continue
		}
		if !ok && n.AmountMinor > *was.MaxTotalMinor {
			from, ok = *was.MaxTotalMinor, true
		}
		to = *is.MaxTotalMinor
	}
	if !ok || is.MaxTotalMinor == nil || *is.MaxTotalMinor != to || to < n.AmountMinor || !strings.EqualFold(is.Currency, n.Currency) {
		return 0, 0, false, nil
	}
	return from, to, true, nil
}

// preparedNoticeLines are what the buyer's own page says was prepared for the
// seller. It says nothing of delivery.
func (s *dealSession) preparedNoticeLines(ctx context.Context, d *v1Deal) ([]string, error) {
	if d.CounterpartyKey == "" {
		return nil, nil
	}
	st, err := s.dealStore(ctx)
	if err != nil {
		return nil, err
	}
	notices, err := st.ApprovalNotices(ctx, d.DealID)
	if err != nil {
		return nil, err
	}
	w, _ := cli.ActiveWording(s.p)
	if len(notices) == 0 {
		return []string{w.Line("report.approval_notice.prepared.none", nil)}, nil
	}
	events, err := s.v1StoredEventsReadable(ctx, d.DealID)
	if err != nil {
		return nil, err
	}
	var lines []string
	for _, n := range notices {
		lines = append(lines, w.Line("report.approval_notice.prepared."+n.Says, cli.V{"amount": formatMoney(n.AmountMinor, n.Currency)}))
		// Only a statement that speaks of a limit needs saying which one.
		from, to, raised, err := raisedFor(n, events)
		if err != nil {
			return nil, err
		}
		if raised && n.Says != xdealv1.SaysApprovedOrAllowed {
			lines = append(lines, w.Line("report.approval_notice.raised_limit", cli.V{"limit": formatMoney(from, n.Currency), "raised": formatMoney(to, n.Currency)}))
		}
	}
	return lines, nil
}
