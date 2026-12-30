// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	aacsettlement "github.com/action-state-group/agent-action-capsule/go/settlement"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// `deal settle` on an x-deal-v1 deal (xdealv1-write-path §13 items 3, 4, 5
// and 9; evidencebook#626 B2 part 2). A settle record is a payment leg: the
// holder's payer leg (a payment on its pay check, or a refund on its cancel
// check) or its payee leg (what it received). The leg itself travels as the
// Capsule's settlement member (draft-mih-agent-settlement-records-01), built
// here from the deal, never from free input.
//
// A payer leg is sealed in two calls (Sherlock2, buzz 037352f4 and 44899e76).
// `deal settle --sent` runs before the agent hands the payment to the rail:
// the gate, the authorization and the deal's checks run on the candidate leg,
// then a local act event that counts the amount from that moment and a
// journal evidence record "payment sent" are stored, and the send is open.
// `deal settle --status settled|failed` runs when the rail answers and seals
// the one payer leg, bound to the send. While the rail says pending, nothing
// more is sealed, and no record that changes the deal's details is sealed
// either (sealV1Step), so the payment already sent stays authorized.

// The statuses an observed leg takes here (AAC's statuses, less reversed:
// a refund is its own leg).
const (
	legPending = "pending"
	legSettled = "settled"
	legFailed  = "failed"
)

// equalRefTypes are the payment reference types whose value is fixed before
// paying and is the same identifier the payment settles under, so a payer
// leg's reference equals its check's (§13 item 4).
// lightningRefTypes are the reference types of a Lightning payment.
var lightningRefTypes = map[string]bool{"ln.payment_hash": true, "bolt12.invoice_payment_hash": true}

var equalRefTypes = map[string]bool{"ln.payment_hash": true, "bolt12.invoice_payment_hash": true, "acp.order_id": true, "ucp.order_id": true}

// paymentRefFlags reads --payment-ref-type, --payment-ref and the type's
// qualifiers into AAC's flat payment_ref (settlement-records-01: qualifiers at
// the top level, each required, exactly).
type paymentRefFlags struct {
	Type, Value, Network, Method, DebtorAgent, Origin string
	// emptyValue lets a merchant order's value be "": a send on a pay check
	// that has no reference before paying, or a checkout that failed and
	// left no order number (evidencebook#771). Only settleSent and the
	// payer leg of such a send set it.
	emptyValue bool
}

func (p paymentRefFlags) member() (map[string]any, error) {
	if p.Type == merchantOrderType {
		return p.merchantOrder()
	}
	if p.Type == xdealv1.CashType {
		if p != (paymentRefFlags{Type: p.Type}) {
			return nil, cli.InputError(xdealv1.CashType + " has no reference and no qualifiers: --payment-ref-type goes alone")
		}
		return map[string]any{"type": p.Type, "value": ""}, nil
	}
	t, ok := aacsettlement.PaymentRefTypes[p.Type]
	if !ok {
		names := make([]string, 0, len(aacsettlement.PaymentRefTypes)+1)
		for n := range aacsettlement.PaymentRefTypes {
			names = append(names, n)
		}
		names = append(names, merchantOrderType, xdealv1.CashType)
		slices.Sort(names)
		return nil, cli.InputError("--payment-ref-type must be one of " + strings.Join(names, ", "))
	}
	if p.Origin != "" {
		return nil, cli.InputError("--payment-ref-origin goes with " + merchantOrderType + " only")
	}
	if p.Value == "" {
		return nil, cli.InputError("--payment-ref is required: the payment's reference on the rail")
	}
	ref := map[string]any{"type": p.Type, "value": p.Value}
	given := map[string]string{"network": p.Network, "method": p.Method, "debtor_agent": p.DebtorAgent}
	for name, v := range given {
		wanted := slices.Contains(t.Qualifiers, name)
		switch {
		case wanted && v == "":
			return nil, cli.InputError("--payment-ref-" + strings.ReplaceAll(name, "_", "-") + " is required for " + p.Type)
		case !wanted && v != "":
			return nil, cli.InputError("--payment-ref-" + strings.ReplaceAll(name, "_", "-") + " does not go with " + p.Type)
		case wanted:
			ref[name] = v
		}
	}
	return ref, nil
}

// merchantOrder is the x-deal-v1.merchant_order payment_ref: the value (the
// order id, trimmed) and the checkout origin in normal form, nothing else.
func (p paymentRefFlags) merchantOrder() (map[string]any, error) {
	for name, v := range map[string]string{"network": p.Network, "method": p.Method, "debtor-agent": p.DebtorAgent} {
		if v != "" {
			return nil, cli.InputError("--payment-ref-" + name + " does not go with " + merchantOrderType)
		}
	}
	if p.Origin == "" {
		return nil, cli.InputError("--payment-ref-origin is required for " + merchantOrderType + ": the checkout's origin, such as https://shop.example")
	}
	origin, err := normalOrigin(p.Origin)
	if err != nil {
		return nil, err
	}
	value := strings.TrimSpace(p.Value)
	if value == "" && !p.emptyValue {
		return nil, cli.InputError("--payment-ref is required: the merchant's order number")
	}
	if err := refuseCardData("--payment-ref", value); err != nil {
		return nil, err
	}
	return map[string]any{"type": merchantOrderType, "value": value, "origin": origin}, nil
}

// settleOf is a settle record's body.
func settleOf(r xdealv1.Record) (*xdealv1.SettleBody, bool) {
	switch b := r.Body.(type) {
	case *xdealv1.SettleBody:
		return b, true
	case xdealv1.SettleBody:
		return &b, true
	}
	return nil, false
}

// settleIn is what `deal settle` reads from its flags.
type settleIn struct {
	// accounts reads a payment reference for the deal's account (nil: the
	// deal recorded none).
	accounts *accountGate
	// history is the counterparty's History a pay check read, given again
	// to --sent (readReceivedHistory), or nil.
	history                                                                               *receivedHistory
	dealID, check, status, row, reverses, supersedes, secondAfter, secondRefundAfter, out string
	sent, noRef                                                                           bool
	// paidAccount is --paid-account: the account a payment goes or went to,
	// where its check named none. Read, compared and dropped to its ending.
	paidAccount                               string
	ref                                       paymentRefFlags
	routingFee, received, receiveFee          int64
	hasRoutingFee, hasReceived, hasReceiveFee bool
	statements, marks                         []string
	remedyRow                                 string
	// noOrder is --no-order: the person's word that the shop has no order.
	noOrder string
	// rail is --rail: the rail the run used, "" when not given.
	rail string
	// preimageFile and receivedTo are --preimage-file and --received-to: the
	// proof of a Lightning payment received and the node id it was received
	// to; preimage is what the file held, read once the flags are checked.
	preimageFile, receivedTo, preimage string
	// approval is the check-plugin contract's flag (check_plugin.go): a
	// person's answer to an ask_human.
	approval string
	// finishRecord and checkRecordRequest are --finish-check-record and
	// --check-record-request (check_recovery.go).
	finishRecord       bool
	checkRecordRequest string
	// historyErr is why --history could not be read; --sent reports it after
	// the check record recovery, which needs no history.
	historyErr error
}

const settleLong = `Seal a payment leg of an x-deal-v1 deal in your deal book: what you paid, a
refund you paid, or what you received, and write the file to send to --out.
The other side counts it with deal receive. The leg (payer or payee), its terms
and its amount come from the deal and your check, never from free input.

A payment you make takes two calls. Before you hand it to the rail, run
deal settle --sent --check DIGEST (your passing pay check, or your cancel check
for a refund): your first act waits on the other side's stamp proof, and the
check's approval and your limits are checked first, so a payment they would
refuse never leaves. From then the
amount counts toward your limits, and no record that changes the deal's
details can be sealed until the payment is settled or failed. When the rail
answers, run deal settle --check DIGEST --status settled (or failed) --out FILE.
When the other side keeps records, --sent --out FILE also writes the approval
statement to send them: whether you approved this payment or had allowed it, and
"within your limit" only when your limit covers it, never the limit itself.
While the rail still says pending, run nothing more for this payment: it stays
in flight, and a second --sent on the check names it. If you no longer have the
rail's answer, look the payment up on the rail by the reference --sent printed,
then run --status. A failed payment uses up its check: to try again, run deal
check for a new one.

--payment-ref-type names the rail's reference type and --payment-ref its value.
--rail names the rail the payment ran on, taken from your run: simulated when
no money moved, or the rail's id. It is sealed on the leg when the rail
answers (not with --sent). Leave it out when you do not know it: the record
then says nothing about the rail, and nothing reads it as real money.
On ln.payment_hash, bolt12.invoice_payment_hash, acp.order_id and ucp.order_id
the payer leg's value is the check's payment_ref and may be left out. On x402
the leg carries the transaction (--payment-ref, with --payment-ref-network);
the link from the transaction to the checked nonce is the payer's claim unless
a verifier reads the transaction's AuthorizationUsed nonce on chain.

A card checkout has no rail reference: its payment is under x-deal-v1's own
x-deal-v1.merchant_order, the merchant's order number, with
--payment-ref-origin, the checkout's origin (such as https://shop.example).
When the checkout showed the order number before paying, the pay check's
payment_ref is that number and the payment is bound to it. When it did not,
the pay check said payment_ref_after_payment, --sent takes no --payment-ref,
and --status settled takes the order number (a failed checkout may leave it
out); the report then says the reference was recorded after payment. No
reference may be a card number: when the order number looks like one, or when
the shop showed none, --status settled takes --no-payment-ref and the report
says no reference was recorded.

What you received is a payee leg: --received and --receive-fee (0 when none was
taken) in minor units, --status pending, settled or failed, and the payment's
reference. A later observation of it names the earlier one with --supersedes.
Cash has no reference: give --payment-ref-type x-deal-v1.cash alone. It is your
own statement that you received it, and nothing is paid in it under a check.

For a Lightning payment you received (--status settled, --payment-ref-type
ln.payment_hash), --preimage-file names a file holding the payment's preimage,
or - for standard input (never the preimage itself as an argument: it would
reach your shell history and the process list), and --received-to the node id
the payment came to (66 lowercase hex characters). The preimage must be the
one whose SHA-256 is the payment hash, or nothing is sealed. It is sealed as an
evidence record in your own journal, the proof of payment (never the invoice),
and is not in the leg, the file written to --out (the record the counterparty
receives) or any report or countersign bundle: the records and bundles the deal
sends or shows do not carry it. No export or bundle carries the proof, so only
a copy of your deal store itself keeps it. That is a fact about those files, not
about the Lightning network, where the payer learns the preimage when it pays. If
a run stops after the leg is sealed, run it again with the same flags and it
seals the proof.

--reverses names a leg of your own book that this leg refunds. Once a refund
leg is in a book, the report no longer matches that row's payment legs against
each other, the payment's included: a refund needs its own terms, which are not
defined yet, and the report says so.

--statement row=value says how a row went; --mark and --remedy-row are as for
deal perform. Run again with the same flags, --status rewrites the same file and
seals nothing new; a second --sent on a check is refused.

On a profile that pins a check plugin, a --sent that was committed (the payment
is counted as in flight) but whose check record was not sealed exits 4; run the same --sent again, or
--finish-check-record with --deal and --check, to seal the record from the
answer the send was committed with. Neither asks the plugin again, sends again
or spends an approval again, and neither is the go to hand a payment to the rail.`

func dealSettleCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "settle",
		Short: "Seal a payment leg of an x-deal-v1 deal (a payment, a refund or what you received) and write the file to send",
		Long:  settleLong,
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			var in settleIn
			f := c.Flags()
			// First, before a file is read or a refusal repeats a value: no
			// other value typed carries the paid account, whatever the deal
			// recorded. A reference, a rail and a path are written or said.
			account, _ := f.GetString("paid-account")
			account = strings.TrimSpace(account)
			var written bool
			f.Visit(func(flag *pflag.Flag) {
				written = written || (flag.Name != "paid-account" && writesAccount(flag.Value.String(), account))
			})
			if written {
				return cli.InputError("another value typed holds the account of --paid-account, which is never sealed or written")
			}
			in.dealID, _ = f.GetString("deal")
			in.check, _ = f.GetString("check")
			in.status, _ = f.GetString("status")
			in.row, _ = f.GetString("row")
			in.reverses, _ = f.GetString("reverses")
			in.supersedes, _ = f.GetString("supersedes")
			in.secondAfter, _ = f.GetString("second-payment-after")
			in.secondRefundAfter, _ = f.GetString("second-refund-after")
			in.out, _ = f.GetString("out")
			in.sent, _ = f.GetBool("sent")
			in.noRef, _ = f.GetBool("no-payment-ref")
			in.ref.Type, _ = f.GetString("payment-ref-type")
			in.ref.Value, _ = f.GetString("payment-ref")
			in.ref.Network, _ = f.GetString("payment-ref-network")
			in.ref.Method, _ = f.GetString("payment-ref-method")
			in.ref.DebtorAgent, _ = f.GetString("payment-ref-debtor-agent")
			in.ref.Origin, _ = f.GetString("payment-ref-origin")
			// A reference is taken as shown, trimmed (evidencebook#771).
			in.ref.Value = strings.TrimSpace(in.ref.Value)
			in.routingFee, _ = f.GetInt64("routing-fee")
			in.received, _ = f.GetInt64("received")
			in.receiveFee, _ = f.GetInt64("receive-fee")
			in.hasRoutingFee, in.hasReceived, in.hasReceiveFee = f.Changed("routing-fee"), f.Changed("received"), f.Changed("receive-fee")
			in.statements, _ = f.GetStringArray("statement")
			in.marks, _ = f.GetStringArray("mark")
			in.remedyRow, _ = f.GetString("remedy-row")
			in.paidAccount, _ = f.GetString("paid-account")
			in.rail, _ = f.GetString("rail")
			in.preimageFile, _ = f.GetString("preimage-file")
			in.receivedTo, _ = f.GetString("received-to")
			if err := readPreimageFlags(c, &in); err != nil {
				return err
			}
			in.approval, _ = f.GetString("approval")
			in.finishRecord, _ = f.GetBool("finish-check-record")
			in.checkRecordRequest, _ = f.GetString("check-record-request")
			in.noOrder, _ = f.GetString("no-order")
			if in.noOrder = strings.TrimSpace(in.noOrder); f.Changed("no-order") && (in.noOrder == "" || in.check == "" || in.status != legFailed) {
				return cli.InputError("--no-order is the person's own words that the shop has no order, and goes only with --check and --status failed")
			}
			if in.rail != "" && !xdealv1.ValidRail(in.rail) {
				return cli.InputError("--rail is a lowercase token: simulated, or the id of the rail the payment ran on (such as lightning)")
			}
			if !dealIDPattern.MatchString(in.dealID) {
				return cli.InputError("--deal must be a deal id as printed by `deal offer`: deal- followed by 16 hex characters")
			}
			for name, v := range map[string]string{"--check": in.check, "--reverses": in.reverses, "--supersedes": in.supersedes, "--second-refund-after": in.secondRefundAfter} {
				if v != "" && !cli.Hex64.MatchString(v) {
					what := "a record digest"
					if name == "--check" {
						what = "the check_id deal check printed, or the check record's digest"
					}
					return cli.InputError(name + " must be " + what + ": 64 lowercase hex characters")
				}
			}
			payer := in.check != ""
			switch {
			case in.finishRecord && (!payer || in.sent || in.status != "" || in.out != "" || in.approval != ""):
				return cli.InputError("--finish-check-record goes with --deal and --check alone: it seals the check record of a committed --sent")
			case in.checkRecordRequest != "" && !in.finishRecord:
				return cli.InputError("--check-record-request goes with --finish-check-record")
			case in.sent && !payer:
				return cli.InputError("--sent goes with --check: the check the payment rests on")
			case in.ref.Type == xdealv1.CashType && (payer || in.sent):
				return cli.InputError(xdealv1.CashType + " goes only on what you received: not with --check or --sent")
			case in.noRef && (!payer || in.sent):
				return cli.InputError("--no-payment-ref goes only with --status settled on a card checkout that showed no order number before paying")
			case in.approval != "" && !in.sent:
				return cli.InputError("--approval goes with --sent, on a profile that pins a check plugin")
			case in.sent && in.rail != "":
				return cli.InputError("--rail is sealed on the leg: give it with --status, when the rail answers")
			case in.sent && in.status != "":
				return cli.InputError("--sent seals no leg: run it before the handoff, then --status when the rail answers")
			case payer && !in.sent && !in.finishRecord && in.status != legSettled && in.status != legFailed:
				return cli.InputError("--status settled or failed, when the rail answers (run --sent before the handoff); while the rail says pending, run nothing more")
			case payer && !in.sent && in.secondRefundAfter != "":
				return cli.InputError("--second-refund-after goes with --sent on a refund you pay back, or with what you received: not with --status on a --check")
			case payer && (in.hasReceived || in.hasReceiveFee || in.supersedes != "" || in.secondAfter != ""):
				return cli.InputError("--received, --receive-fee, --supersedes and --second-payment-after go with what you received, which cites no --check")
			case !payer && in.hasRoutingFee:
				return cli.InputError("--routing-fee goes with a payment you make (--check)")
			case !payer && !slices.Contains([]string{legPending, legSettled, legFailed}, in.status):
				return cli.InputError("--status is pending, settled or failed")
			case !payer && (!in.hasReceived || !in.hasReceiveFee):
				return cli.InputError("--received and --receive-fee are required on what you received, in minor units (--receive-fee 0 when none was taken)")
			case !in.sent && !in.finishRecord && in.out == "":
				return cli.InputError("--out is required: the file to send")
			}
			// --sent reports an unreadable history after the check record
			// recovery, which needs none (settleSent).
			if in.history, in.historyErr = readReceivedHistory(c); in.historyErr != nil && !in.sent {
				return in.historyErr
			}
			if in.history != nil && !in.sent {
				return cli.InputError("--history goes with --sent: the payment is checked again there against the History its check read")
			}
			v1ReceiveContext(c)
			return runDealFor(c, false, in.sent, func(ctx context.Context, s *dealSession, _ string, _ []sealedEvent) error {
				return s.settle(ctx, c, in)
			})
		},
	}
	f := cmd.Flags()
	f.String("deal", "", "The x-deal-v1 deal (required)")
	f.String("check", "", "Your passing pay check (or cancel check, for a refund) that a payment rests on: the check_id deal check printed (or the check record's digest)")
	f.Bool("sent", false, "Before the handoff: check the payment and count it as in flight; seals no leg. With --out, writes the approval statement for a seller that keeps records")
	f.StringArray("history", nil, "With --sent, when the pay check read the counterparty's History (deal check --history): the same stapled history_card/2 file, verified again, so the payment is checked against what the check read")
	f.StringSlice("counterparty-key", nil, "With --history: the same counterparty key the check used, from your deployment policy")
	f.StringSlice("checkpoint-key", nil, "With a stapled history_card/2 in --history: the same checkpoint key the check used (its verdict binds it: any other is refused)")
	f.String("approval", "", "With --sent, on a profile that pins a check plugin: the person's answer file (`capsulectl record answer --out`) to the check's ask_human, accepted once and only from a pinned approver key")
	f.Bool("finish-check-record", false, "With --deal and --check, on a profile that pins a check plugin: seal the check record of a committed --sent whose record was not sealed (the run exited 4), from the answer the send was committed with; changes nothing when it is sealed, and never sends or checks again")
	f.String("check-record-request", "", "With --finish-check-record: a request file (such as a copy of the one the send was committed with), checked against it: a different record refuses the recovery")
	f.String("status", "", "settled or failed for a payment when the rail answers; pending, settled or failed for what you received")
	f.String("row", "", "The payment row (default: the offer's only one)")
	f.String("reverses", "", "A leg of your own book that this leg refunds")
	f.String("supersedes", "", "An earlier leg of what you received that this observation replaces")
	f.String("second-refund-after", "", "Only after the person says this is another refund of the same payment: the value the answer that did not record it gave")
	f.String("second-payment-after", "", "Cash only, after the person says this is another payment: the second_payment_after value the answer that recorded nothing gave")
	f.String("payment-ref-type", "", "The rail's reference type, such as ln.payment_hash or x402.transaction; "+xdealv1.CashType+" for cash you received")
	f.String("payment-ref", "", "The payment's reference on the rail")
	f.String("payment-ref-network", "", "The network, for x402.transaction")
	f.Bool("no-payment-ref", false, "With --status settled on a card checkout that showed no order number before paying: record the payment with no reference (the shop showed no order number, or one that looks like a card number)")
	f.String("payment-ref-origin", "", "The checkout's origin (scheme and host, such as https://shop.example), for "+merchantOrderType+", the merchant's order number on a card checkout")
	f.String("payment-ref-method", "", "The method, for mpp.reference")
	f.String("payment-ref-debtor-agent", "", "The debtor agent, for iso20022.end_to_end_id")
	f.Int64("routing-fee", 0, "A routing fee you paid, in minor units")
	f.Int64("received", 0, "What you received, in minor units, net of any receive fee")
	f.Int64("receive-fee", 0, "A fee taken from what you received, in minor units (0 when none)")
	f.String("preimage-file", "", "For a Lightning payment you received: a file holding its preimage (- for standard input), sealed in your own journal as proof of payment; with --received-to")
	f.String("received-to", "", "With --preimage-file: the node id the payment was received to (66 lowercase hex characters), sealed only as its per-deal fingerprint")
	f.String("rail", "", "The rail this payment ran on, from the run itself: simulated (no money moved) or the rail's id, such as lightning. Sealed on the leg; leave it out when you do not know it, and the record says nothing about the rail")
	f.StringArray("statement", nil, "row=value[:remedy], how a row went (repeatable)")
	f.StringArray("mark", nil, "A named record of the offer that this leg is (repeatable)")
	f.String("paid-account", "", "For a payment whose check named no bank account: the account you pay (with --sent) or paid (with --status); only its ending is kept")
	f.String("no-order", "", "With --status failed, for an order at a test shop when it is not known whether the shop has it: the person's own words that the shop has none, after they looked. Sealed in your own journal; refused when the shop has the order")
	f.String("remedy-row", "", "Make the leg a remedy for this row")
	f.String("out", "", "Where to write the file to send (required with --status; with --sent, the approval statement)")
	return cmd
}

// sayOutcome sets on fact what is known of the payment whose result is being
// recorded: in flight, recorded as sent or failed, or none.
func (s *dealSession) sayOutcome(ctx context.Context, dealID string, fact *dealapi.AlteredError) error {
	inFlight, err := s.paymentInFlight(ctx, dealID)
	if err != nil {
		return err
	}
	fact.Recording, fact.Recorded, fact.Failed, fact.Unsent = inFlight, false, false, false
	if inFlight {
		return nil
	}
	err = s.sayPaid(ctx, dealID, fact)
	fact.Unsent = !fact.Recording && !fact.Recorded && !fact.Failed
	return err
}

// sayPaid sets on fact what is known of dealID's payments once none is in
// flight, nothing where none was ever counted as sent. One is said to be
// recorded as sent only where a readable "payment sent" record shows it and no
// failure is recorded of it; where only the store's own count says one left,
// it is said that it may have been made.
func (s *dealSession) sayPaid(ctx context.Context, dealID string, fact *dealapi.AlteredError) error {
	left, err := s.paymentLeft(ctx, dealID)
	if err != nil || !left {
		return err
	}
	sent := 0
	if s.shelf != nil {
		h, err := s.readHistory(ctx)
		if err != nil {
			return err
		}
		for _, r := range h.journal {
			if _, _, ok := paymentSentBody(r); ok && r.dealID == dealID && r.err == nil && !r.changed {
				sent++
			}
		}
	}
	failed, known := s.failedSends(ctx, dealID)
	switch {
	// With the book unreadable, a failure may be recorded that cannot be seen.
	case !known:
		fact.Recording = true
	case sent > failed:
		fact.Recorded = true
	case failed > 0:
		fact.Failed = true
	default:
		fact.Recording = true
	}
	return nil
}

// failedSends is how many of dealID's payments its sealed book records as
// failed; known is false where the book cannot be read, or the store names
// none: a payment was sent, so there is one.
func (s *dealSession) failedSends(ctx context.Context, dealID string) (n int, known bool) {
	d, err := s.v1DealOf(ctx, dealID)
	if err != nil || d == nil || d.OwnLogID == "" {
		return 0, false
	}
	book, err := s.ownBookV1(ctx, d)
	if err != nil {
		return 0, false
	}
	failed := map[string]bool{}
	for _, r := range book {
		b, ok := settleOf(r)
		if !ok || b.Leg != xdealv1.LegPayer || b.Check == nil {
			continue
		}
		f, err := s.sealedFailure(ctx, dealID, b.Check.Digest)
		if err != nil {
			return 0, false
		}
		if f {
			failed[b.Check.Digest] = true
		}
	}
	return len(failed), true
}

func (s *dealSession) settle(ctx context.Context, c *cobra.Command, in settleIn) error {
	// A leg that cites a check is the payment of one.
	if in.check != "" {
		ctx = dealapi.ForPayment(ctx)
	}
	// The limit, the intent and the approvals are not used before they match
	// what was sealed (actionstate#4319).
	s.handedOver = !in.sent
	if _, err := s.decide(ctx, in.dealID); err != nil {
		// A payment counted as in flight may have left (Recording), and one
		// recorded as sent is said to be; without --sent, one that is neither
		// is not said to be either. The
		// reference given here is kept nowhere if refused: it is repeated, a
		// preimage never, and an account or card number is not.
		var refusal *alteredRefusal
		if errors.As(err, &refusal) && (!in.sent || refusal.fact.Recording) {
			if !in.sent {
				if err := s.sayOutcome(ctx, in.dealID, refusal.fact); err != nil {
					return err
				}
				// A leg that cites no check is money received: a seller's
				// payment, or a buyer's refund.
				refusal.fact.Receiving = in.check == ""
			}
			if v := in.ref.Value; v != "" && v != in.preimage {
				refusal.fact.Reference = s.shownReference(ctx, in.dealID, in.ref.Type, v)
			}
			return sealedRefusal(refusal.fact)
		}
		return err
	}
	// The reference is sealed beside the leg's record, so it is read for the
	// deal's account before anything is sealed (actionstate#3827): every
	// value typed, an amount included, and where the check or the send gives
	// a reference.
	accounts, err := s.sendGate(ctx, in.dealID)
	if err != nil {
		return err
	}
	in.accounts = accounts
	var typed []string
	// The payment reference is recorded as given; --paid-account is the
	// account itself, asked for, and is never sealed.
	c.Flags().Visit(func(f *pflag.Flag) {
		if f.Name != "payment-ref" && f.Name != "paid-account" {
			typed = append(typed, f.Value.String())
		}
	})
	raw, err := json.Marshal(typed)
	if err != nil {
		return err
	}
	if err := accounts.check(raw); err != nil {
		return err
	}
	if err := s.refuseAccountReference(ctx, in.dealID, in.ref.Value, nil); err != nil {
		return err
	}
	if in.check == "" {
		return s.settlePayee(ctx, c, in)
	}
	st, events, _, err := s.v1ActSession(ctx, in.dealID)
	if err != nil {
		return err
	}
	// After the deal is known to be v1 and its tables exist: --check may be
	// the check_id deal check printed.
	if in.check, err = s.resolveV1Check(ctx, in.dealID, in.check); err != nil {
		return err
	}
	stmts, err := parseStatementFlags(in.statements)
	if err != nil {
		return err
	}
	if in.finishRecord {
		return s.finishCheckRecord(ctx, c, st, in)
	}
	if in.sent {
		return s.settleSent(ctx, c, st, events, in, stmts)
	}
	return s.settleAnswered(ctx, c, st, in, stmts)
}

// sendRef is the payment reference a send binds: the check's on an equal type,
// else the flags'.
func sendRef(in settleIn, cb *xdealv1.CheckBody) (paymentRefFlags, error) {
	p := in.ref
	if cb.Action != "pay" {
		// A refund rests on a cancel check, which records no payment_ref: its
		// reference is the refund's own.
		return p, nil
	}
	if cb.PaymentRef == "" {
		// A pay check with no reference before paying (a card checkout,
		// evidencebook#771): only the merchant's order number, given when the
		// rail answers.
		switch {
		case p.Type != merchantOrderType:
			return p, cli.InputError("check " + in.check + " records no payment_ref (the checkout showed no reference before paying), so the payment is sent as " + merchantOrderType + ": give --payment-ref-type " + merchantOrderType + " --payment-ref-origin ORIGIN")
		case p.Value != "":
			return p, cli.InputError("check " + in.check + " records no payment_ref, so the order number comes when the rail answers: leave out --payment-ref here and give it with --status")
		}
		p.emptyValue = true
		return p, nil
	}
	if equalRefTypes[p.Type] || p.Type == merchantOrderType {
		if p.Value == "" {
			p.Value = cb.PaymentRef
		}
		if p.Value != cb.PaymentRef {
			return p, cli.InputError("on " + p.Type + " the payment's reference is the check's payment_ref (" + cb.PaymentRef + "), and --payment-ref differs")
		}
	}
	if p.Value == "" {
		// On x402 and the other types the send binds the reference known
		// before paying, the check's (the x402 authorization nonce).
		p.Value = cb.PaymentRef
	}
	return p, nil
}

// settleSent is `deal settle --sent`: package deal's Store.SendPayment, with
// the reference the flags and the check give, the plugin's own checks of the
// candidate leg (an approval deal note marked not applied, and the pay
// check's evaluation run again), and the send's local act event, which
// counts the amount from the send on.
func (s *dealSession) settleSent(ctx context.Context, c *cobra.Command, st *dealapi.Store, events []sealedEvent, in settleIn, stmts []xdealv1.StatementItem) error {
	var cb *xdealv1.CheckBody
	var p paymentRefFlags
	var gate *sendGate
	var noticeErr error
	if in.approval != "" && s.contract == nil {
		return cli.InputError("--approval answers an ask_human check, and this profile pins no check plugin")
	}
	// A send already committed whose check record is not sealed is completed
	// first, before the checker, an approval, any file of this run or the
	// store's own refusal of a second send (check_recovery.go).
	if done, err := s.recoverAfterRerun(ctx, c, st, in); done {
		return err
	}
	// A later --sent --out on a check already sent writes the kept notice
	// again and nothing else.
	// A statement whose file was lost is said on every run of the check.
	send, err := st.SendOf(ctx, in.dealID, in.check)
	if err != nil {
		return err
	}
	lost := lostStatement(ctx, st, send)
	if lost != "" && in.out != "" {
		return cli.Output(c, map[string]any{"deal_id": in.dealID, "check": in.check, "statement_note": lost, "note": askBeforePaying})
	}
	if in.out != "" {
		result := map[string]any{"deal_id": in.dealID, "check": in.check, "statement": in.out,
			"note": "this send was recorded earlier and nothing was sent again: only the approval statement was written. Send that file to the seller; do not make the payment again for this run"}
		if made, err := s.writeKeptNotice(ctx, c, st, in, result); err != nil {
			return err
		} else if made {
			return cli.Output(c, result)
		}
	}
	if in.historyErr != nil {
		return in.historyErr
	}
	// Asked before anything is counted: a wrong account can still be stopped
	// (actionstate#4301).
	paid, err := s.paidTo(ctx, events, in)
	if err != nil {
		return err
	}
	switch {
	case !paid.asked:
	case paid.kind == paidNotSaid:
		return cli.InputError("This payment's check named no bank account. Which account will you pay? Give it with --paid-account; only its ending is kept.")
	case paid.kind == paidOther || paid.kind == paidSameEnding:
		return cli.InputError("That is not the agreed account. The person's yes covered the agreed account only. Nothing was recorded as sent.")
	}
	before, err := s.sealCheck(ctx, in.dealID, func(cand xdealv1.Record, auth *xdealv1.ActAuthorization) error {
		if err := refuseStaleApproval(events, auth); err != nil {
			return err
		}
		if cb.Action == "pay" {
			if err := refuseOldCheck(events, in.check, cli.Clock().UTC()); err != nil {
				return err
			}
			if err := s.recheckAtSend(ctx, in.dealID, events, in.check, in.history); err != nil {
				return err
			}
			if err := s.retailAtSend(ctx, events, in.check, p.Type); err != nil {
				return err
			}
		}
		if s.contract != nil {
			// The contract's gate runs last, after every business refusal.
			var err error
			gate, err = s.contractGate(ctx, c, in.dealID, events, in, cb, cand)
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	res, err := st.SendPayment(ctx, in.dealID, dealapi.SendIn{
		Check: in.check, Row: in.row, Reverses: in.reverses, SecondRefundAfter: in.secondRefundAfter, Statements: stmts, Marks: in.marks, RemedyRow: in.remedyRow,
		Producer: currentProducer(),
		Binding: func() (json.RawMessage, error) {
			if gate == nil {
				return nil, nil
			}
			return gate.freeze()
		},
		RefFor: func(check *xdealv1.CheckBody) (json.RawMessage, error) {
			cb = check
			var err error
			// A check sealed before the check refused such a reference. Read
			// first: the refusals below may name the check's reference.
			if err := s.refuseAccountReference(ctx, in.dealID, check.PaymentRef, nil); errors.Is(err, errAccountReference) {
				return nil, cli.InputError("the check's payment_ref is an account number, not the payment's own reference: run deal check again with the payment's own reference, and put the account in terms.conditions.bank_account")
			} else if err != nil {
				return nil, err
			}
			if p, err = sendRef(in, check); err != nil {
				return nil, err
			}
			if err := refuseRealMoneyOnSimulated(events, in.check, p.Type); err != nil {
				return nil, err
			}
			m, err := p.member()
			if err != nil {
				return nil, err
			}
			raw, err := json.Marshal(m)
			if err != nil {
				return nil, err
			}
			// What the send keeps is read as it will be kept.
			return raw, in.accounts.checkMember(raw)
		},
		Before: before,
		Notice: func(auth *xdealv1.ActAuthorization, amount int64, currency string) *xdealv1.ApprovalNoticeBody {
			if cb.Action != "pay" {
				return nil
			}
			var body *xdealv1.ApprovalNoticeBody
			body, noticeErr = s.approvalNotice(ctx, st, events, in, auth, amount, currency)
			return body
		},
		// The local act event counts the amount from the send on; its record
		// is the journal's "payment sent" evidence, whose detail commitment
		// its "sent" nonce opens.
		Step: func(f dealapi.StepFacts, auth *xdealv1.ActAuthorization, amount int64, currency string) (json.RawMessage, string, error) {
			act := dealAct{Action: cb.Action, AmountMinor: &amount, Currency: currency, Reference: p.Value}
			if cb.Action == "pay" {
				act.Direction = "out"
			}
			if auth != nil {
				ad, err := xdealv1.Digest(auth.Approval)
				if err != nil {
					return nil, "", err
				}
				if act.AuthorizedBy = v1EventByDigest(events, ad); act.AuthorizedBy == "" {
					return nil, "", fmt.Errorf("%w: the approval %s that authorized the payment has no local step", cli.ErrConflict, ad)
				}
			}
			ev, err := s.fixStep(in.dealID, events, dealEvent{Kind: "act", Act: &act})
			if err != nil {
				return nil, "", err
			}
			if ev.N != f.N || ev.Prev != f.Prev {
				return nil, "", &stepsMovedError{dealID: in.dealID}
			}
			ev.At = f.At
			nonce, err := xdealv1.NewNonce()
			if err != nil {
				return nil, "", err
			}
			if ev.Nonces == nil {
				ev.Nonces = map[string]string{}
			}
			ev.Nonces["sent"] = nonce
			local, err := json.Marshal(ev)
			return local, nonce, err
		},
	})
	if err != nil && gate == nil && in.approval != "" {
		err = s.replayedApproval(ctx, c, st, in, err)
	}
	err = s.finishGate(ctx, c, st, gate, in, err)
	if errors.Is(err, cli.ErrPending) {
		s.sayNoNotice(ctx, c.ErrOrStderr(), st, in)
	}
	if errors.Is(err, dealapi.ErrAnsweredNo) {
		// No record can yet say a payment went without a yes (actionstate#2969).
		return cli.InputError(libErr(err).Error() + ". This send was not recorded. If the money has already gone out, the deal's record does not show it: check your payment account, and if it left, ask the seller for a refund.")
	}
	if err != nil && lost != "" {
		return fmt.Errorf("%w. %s %s", libErr(err), lost, askBeforePaying)
	}
	if err != nil {
		return libErr(s.shopInFlight(ctx, in.dealID, in.check, events, err))
	}
	if in.reverses == "" {
		s.markShopGo(ctx, in.dealID, in.check, c.ErrOrStderr())
	}
	result := map[string]any{"deal_id": in.dealID, "sent": res.Evidence, "check": in.check, "amount_minor": res.AmountMinor, "currency": res.Currency,
		"next": "hand the payment to the rail; when it answers, run " + statusHint(in.dealID, in.check, in.reverses, p.Type)}
	if res.Test {
		result["next"] = "a test payment: call no payment tool. Run " + statusHint(in.dealID, in.check, in.reverses, p.Type)
		if in.reverses == "" && p.Value == "" {
			if next := s.shopNext(ctx, in.dealID, in.check, events); next != "" {
				result["next"] = next
			}
		}
	}
	if paid.asked {
		h := statusHint(in.dealID, in.check, in.reverses, p.Type) + " --paid-account THE_ACCOUNT_YOU_PAID"
		result["next"] = strings.Replace(fmt.Sprint(result["next"]), statusHint(in.dealID, in.check, in.reverses, p.Type), h, 1) + ". " + paidQuestion
	}
	actResult(result, &res.Gate, res.Authorization)
	// The payment is admitted by here: a notice that cannot be made or written
	// is said, and never stops it.
	made, err := false, noticeErr
	if err == nil {
		made, err = s.writeKeptNotice(ctx, c, st, in, result)
	}
	switch {
	case err != nil:
		result["statement_error"] = err.Error()
		if made {
			result["statement_note"] = "the statement is kept: run deal settle --sent on this check again with another --out to write it"
		}
	case made && in.out != "":
		result["statement"] = in.out
		// result["next"] is the string this command put there above.
		result["next"] = "send " + in.out + " to the seller, then " + result["next"].(string)
	}
	return cli.Output(c, result)
}

// refuseRealMoneyOnSimulated refuses to send a Lightning payment on a check
// whose card said it was simulated, that no money moves (evidencebook#1864).
// The rail is the card's (cardFactsLine): the check's own over the agreed way
// to pay.
func refuseRealMoneyOnSimulated(events []sealedEvent, check, refType string) error {
	if !lightningRefTypes[refType] {
		return nil
	}
	i := slices.IndexFunc(events, func(se sealedEvent) bool { return se.Digest == check && se.Event.Snapshot != nil })
	if i < 0 {
		return fmt.Errorf("%w: check %s has no local step", cli.ErrConflict, check)
	}
	state, err := foldDeal(events[:i])
	if err != nil {
		return err
	}
	recourse := state.wayToPay()
	if r := events[i].Event.Snapshot.Recourse; r != nil {
		recourse = overlayRecourse(recourse, *r)
	}
	if normRail(recourse.Rail) != xdealv1.RailSimulated {
		return nil
	}
	return cli.InputError("check " + check + " is for a simulated payment (no money moves), and a " + refType + " reference is a Lightning payment. Nothing was sent: run deal check again with the rail the payment will run on")
}

// statusHint is the command that seals a sent payment's leg when the rail
// answers, with the flags it needs.
func statusHint(dealID, check, reverses, refType string) string {
	h := "deal settle --deal " + dealID + " --check " + check
	if reverses != "" {
		h += " --reverses " + reverses
	}
	h += " --status settled|failed --out FILE"
	switch {
	case equalRefTypes[refType]:
	case refType == merchantOrderType:
		h += " [--payment-ref THE_ORDER_NUMBER, when the check recorded none]"
	case reverses == "" || refType == "x402.transaction":
		h += " --payment-ref THE_RAILS_REFERENCE"
	default:
		h += " [--payment-ref THE_RAILS_REFERENCE]"
	}
	if refType == "x402.transaction" {
		h += " (on x402, the transaction)"
	}
	return h
}

// settleAnswered is `deal settle --status`: package deal's Store.Settle
// with the check, binding the payer leg to its send, with the reference the
// flags and the send give, and a failed payment's act event rewritten to
// count no spend.
func (s *dealSession) settleAnswered(ctx context.Context, c *cobra.Command, st *dealapi.Store, in settleIn, stmts []xdealv1.StatementItem) error {
	var routing *int64
	if in.hasRoutingFee {
		routing = &in.routingFee
	}
	// After the money has gone the payment is always recorded, and the person
	// is told which account the agent says it paid (actionstate#4301).
	events, err := s.accountSteps(ctx, in.dealID)
	if err != nil {
		return err
	}
	paid, err := s.paidTo(ctx, events, in)
	if err != nil {
		return err
	}
	before, err := s.sealCheck(ctx, in.dealID, func(xdealv1.Record, *xdealv1.ActAuthorization) error {
		if err := refuseExistingOut(in.out); err != nil || in.status != legFailed {
			return err
		}
		return s.closeFailed(ctx, in)
	})
	if err != nil {
		return err
	}
	recorded, err := s.recordedAccounts(ctx, in.dealID)
	if err != nil {
		return err
	}
	// What the send's own local step is rewritten to when the rail answers.
	var closeStep func(json.RawMessage) (json.RawMessage, error)
	var note string
	words, _ := cli.ActiveWording(s.p)
	switch {
	case in.status == legFailed:
		closeStep = failedActStep
	case in.status == legSettled && paid.asked:
		closeStep = paidActStep(words, paid, &note)
	}
	res, err := st.Settle(ctx, in.dealID, dealapi.SettleIn{
		Check: in.check, Row: in.row, Reverses: in.reverses, Status: in.status, RoutingFee: routing,
		Statements: stmts, Marks: in.marks, RemedyRow: in.remedyRow, Rail: in.rail,
		LegRef: func(cb *xdealv1.CheckBody, send *dealapi.Send) (json.RawMessage, error) {
			ref, err := answeredRef(in, cb, send)
			// A payment already sent under an account still settles, under
			// what it was sent with; no refusal repeats it.
			if err != nil && send != nil && send.Ref != "" && strings.Contains(err.Error(), send.Ref) &&
				(isIBAN(send.Ref) || slices.ContainsFunc(recorded, func(v string) bool { return writesAccount(send.Ref, v) }) || in.accounts.checkReference(send.Ref) != nil) {
				if in.ref.Value != "" && strings.Contains(err.Error(), "--payment-ref differs") {
					return nil, cli.InputError("the payment was sent under a reference that is an account number: leave --payment-ref out")
				}
				// What else is wrong or missing is said, without the number.
				return nil, cli.InputError(strings.ReplaceAll(err.Error(), send.Ref, "an account number"))
			}
			if err != nil {
				return nil, err
			}
			raw, err := json.Marshal(ref)
			if err != nil {
				return nil, err
			}
			return raw, in.accounts.checkMember(raw)
		},
		Before:    before,
		CloseStep: closeStep,
	})
	if err != nil {
		return libErr(err)
	}
	if res.AmountNotChecked {
		// A refund sent before evidencebook#743's rule, or written again,
		// with the amount its send recorded: that amount is not checked.
		if _, err := fmt.Fprintln(c.ErrOrStderr(), "note: --check "+in.check+" states a cancellation fee and the record does not say who bears it, so this refund's amount (the full cancelled amount its send recorded) is not checked (evidencebook#743)"); err != nil {
			return err
		}
	}
	s.cleanShopBrowser(ctx, in.dealID, c.ErrOrStderr()) // the payment is closed: what fails here is only said
	result := map[string]any{"deal_id": in.dealID, "record": xdealv1.TypeSettle, "leg": xdealv1.LegPayer, "status": in.status, "digest": res.Digest, "seq": res.Seq}
	if !res.Again {
		actResult(result, res.Gate, res.Authorization)
	}
	// A settlement reported again closed its send already: what it says now
	// about the account is kept, or what is on record said back.
	if paid.asked && in.status == legSettled && note == "" {
		if err := st.CloseSend(ctx, in.dealID, in.check, res.Digest, in.status, closeStep); err != nil {
			return libErr(err)
		}
	}
	if note != "" {
		result["say"], result["voice"] = note, "line"
	}
	if paid.asked && in.status == legSettled && paid.kind == paidNotSaid {
		result["next"] = paidQuestion
	}
	if paid.unreadable && note != "" {
		words, _ := cli.ActiveWording(s.p)
		if note == (paidAccount{kind: paidNotSaid}).say(words) {
			result["next"] = paidUnreadable
		} else {
			result["next"] = paidUnreadableKept
		}
	}
	return s.writePush(ctx, c, in.dealID, res.Pair, in.out, result)
}

// paidQuestion asks the agent, once the money has gone.
const paidQuestion = "This payment's check named no bank account. Which account did you pay? Give it with --paid-account; only its ending is kept."

// paidUnreadable answers a settlement whose --paid-account was no account.
const paidUnreadable = "The value of --paid-account could not be read as an account, so the payment is recorded with no account. Report it again: the same command with --paid-account and the account number, or \"ending\" and its last four digits."

// paidUnreadableKept answers it where an earlier report's account is on record.
const paidUnreadableKept = "The value of --paid-account could not be read as an account, so the record keeps what an earlier report said."

// paidKind is how the account a payment went to reads against the agreed one.
type paidKind int

const (
	paidNotSaid paidKind = iota
	paidAgreed
	// paidEndingOnly: the endings match and one side gave only its ending.
	paidEndingOnly
	paidSameEnding
	paidOther
)

// paidAccount is what a payment on a check that named no account was said to
// go to. asked is false for every other check.
type paidAccount struct {
	asked          bool
	kind           paidKind
	ending, agreed string
	// unreadable: a value was given at settlement that is no account.
	unreadable bool
}

func (p paidAccount) say(w cli.Wording) string {
	key := map[paidKind]string{paidNotSaid: "settle.paid.not_said", paidAgreed: "settle.paid.agreed", paidEndingOnly: "settle.paid.ending_only",
		paidSameEnding: "settle.paid.same_ending", paidOther: "settle.paid.other"}[p.kind]
	return w.Line(key, cli.V{"ending": p.ending, "agreed": p.agreed})
}

// paidTo reads --paid-account against the check the payment rests on. The full
// number is compared as its deal fingerprint and never kept.
func (s *dealSession) paidTo(ctx context.Context, events []sealedEvent, in settleIn) (paidAccount, error) {
	var out paidAccount
	i := slices.IndexFunc(events, func(se sealedEvent) bool { return se.Digest == in.check && se.Event.Snapshot != nil })
	if i < 0 {
		return out, nil
	}
	state, err := foldDeal(events[:i])
	if err != nil {
		return out, err
	}
	if !accountNotCompared(state, *events[i].Event.Snapshot) {
		if in.paidAccount != "" {
			return out, cli.InputError("--paid-account goes only with a payment whose check named no bank account")
		}
		return out, nil
	}
	if err := s.fingerprintState(ctx, in.dealID, events, &state); err != nil {
		return out, err
	}
	agreed := state.agreed.Conditions[bankAccountCondition]
	_, was, _ := compareAccounts(agreed, agreed)
	// An agreed value with no ending is no account to compare with.
	if was == "" {
		return paidAccount{}, nil
	}
	out = paidAccount{asked: true, agreed: was, ending: was}
	value := strings.TrimSpace(in.paidAccount)
	if value == "" {
		return out, nil
	}
	terms := &dealTerms{Conditions: map[string]string{bankAccountCondition: value}}
	// A value that is no account stops a send. After the money has gone it
	// stops nothing: the payment is recorded, the account as not said.
	bad := cli.InputError("--paid-account takes the account number alone, or only \"ending\" and its last four digits")
	if !in.sent {
		bad = nil
	}
	if checkAccountInput(terms) != nil {
		out.unreadable = true
		return out, bad
	}
	if err := s.fingerprintAccount(ctx, in.dealID, events, terms); err != nil {
		return out, err
	}
	to := terms.Conditions[bankAccountCondition]
	if !accountFingerprint.MatchString(to) && !accountEnding.MatchString(to) {
		out.unreadable = true
		return out, bad
	}
	change, _, ending := compareAccounts(agreed, to)
	out.ending = ending
	switch {
	case accountFingerprint.MatchString(to) && strings.EqualFold(agreed, to):
		out.kind = paidAgreed
	case change == accountOtherEnding:
		out.kind = paidOther
	case change == accountSameEnding:
		out.kind = paidSameEnding
	default:
		out.kind = paidEndingOnly
	}
	return out, nil
}

// failedActStep is a failed payment's act event: its approval stays used and
// it counts no spend (§13 item 9).
func failedActStep(local json.RawMessage) (json.RawMessage, error) {
	var ev dealEvent
	if err := json.Unmarshal(local, &ev); err != nil || ev.Act == nil {
		return nil, fmt.Errorf("%w: a send's local event is not an act", evidencebook.ErrCorrupt)
	}
	ev.Act.AmountMinor, ev.Act.Direction = nil, ""
	return json.Marshal(ev)
}

// paidActStep keeps on the send's local step which account the agent says it
// paid, and gives back what is kept. A settlement reported again does not take
// an account off the record; only a warning replaces one.
func paidActStep(w cli.Wording, paid paidAccount, kept *string) func(json.RawMessage) (json.RawMessage, error) {
	return func(local json.RawMessage) (json.RawMessage, error) {
		var ev dealEvent
		if err := json.Unmarshal(local, &ev); err != nil || ev.Act == nil {
			return nil, fmt.Errorf("%w: a send's local event is not an act", evidencebook.ErrCorrupt)
		}
		said := func(kind paidKind) string { return paidAccount{kind: kind, ending: paid.agreed}.say(w) }
		warns := paid.kind == paidOther || paid.kind == paidSameEnding
		switch ev.Act.Description {
		case "", said(paidNotSaid):
			ev.Act.Description = paid.say(w)
		case said(paidAgreed), said(paidEndingOnly):
			if warns {
				ev.Act.Description = paid.say(w)
			}
		}
		*kept = ev.Act.Description
		return json.Marshal(ev)
	}
}

// answeredRef is the payer leg's payment_ref when the rail answers: the send's
// whole reference, with its type and qualifiers unchanged. Its value is the
// send's on an equal type and on a refund (whose send bound the refund's own
// reference); on x402 and the other types of a payment, where the send bound
// the reference known before paying, the leg carries the rail's own
// (--payment-ref), so it joins the payee leg.
func answeredRef(in settleIn, cb *xdealv1.CheckBody, send *dealapi.Send) (map[string]any, error) {
	var bound map[string]any
	if err := json.Unmarshal(send.RefJSON, &bound); err != nil {
		return nil, fmt.Errorf("%w: the send of check %s: %v", evidencebook.ErrCorrupt, send.Check, err)
	}
	if in.ref.Type != "" && in.ref.Type != send.RefType {
		return nil, cli.InputError("the payment was sent under " + send.RefType + ", and --payment-ref-type is " + in.ref.Type)
	}
	if in.noRef && (cb.Action != "pay" || send.RefType != merchantOrderType || send.Ref != "" || in.ref.Value != "" || in.status != legSettled) {
		return nil, cli.InputError("--no-payment-ref goes only with --status settled on a card checkout that showed no order number before paying (" + merchantOrderType + "), and without --payment-ref")
	}
	for name, flag := range map[string]string{"network": in.ref.Network, "method": in.ref.Method, "debtor_agent": in.ref.DebtorAgent, "origin": in.ref.Origin} {
		if name == "origin" && flag != "" {
			if send.RefType != merchantOrderType {
				return nil, cli.InputError("--payment-ref-origin goes with " + merchantOrderType + " only, and this payment was sent under " + send.RefType)
			}
			n, err := normalOrigin(flag)
			if err != nil {
				return nil, err
			}
			flag = n
		}
		if flag != "" && flag != bound[name] {
			return nil, cli.InputError("the payment was sent with " + name + " " + fmt.Sprint(bound[name]) + ", and --payment-ref-" + strings.ReplaceAll(name, "_", "-") + " differs")
		}
	}
	// On an equal type the value is fixed before paying. On the other types
	// the rail's own reference comes back with its answer: a payment, whose
	// send bound the check's pre-payment reference, must give it; a refund,
	// whose send bound what the refunder knew then, may.
	equal := equalRefTypes[send.RefType] || (send.RefType == merchantOrderType && send.Ref != "")
	switch {
	case equal && in.ref.Value != "" && in.ref.Value != send.Ref:
		return nil, cli.InputError("on " + send.RefType + " the leg's reference is the one the payment was sent under (" + send.Ref + "), and --payment-ref differs")
	case equal:
	case in.noRef:
		// No reference at all: the order number looks like a card number
		// (Sherlock2, evidencebook#771), or the shop showed none
		// (actionstate#4441); the report says so.
	case send.RefType == merchantOrderType && in.ref.Value != "":
		// The order number recorded after paying (evidencebook#771).
		if err := refuseCardData("--payment-ref", in.ref.Value); err != nil {
			return nil, err
		}
		bound["value"] = in.ref.Value
	case send.RefType == merchantOrderType && in.status == legFailed:
		// A checkout that failed may leave no order number: the leg carries "".
	case send.RefType == merchantOrderType:
		return nil, cli.InputError("--payment-ref is required: the merchant's order number, as the checkout shows it once paid (a failed checkout may leave it out with --status failed; one the shop does not show, or that looks like a card number, is left out with --no-payment-ref)")
	case in.ref.Value != "":
		bound["value"] = in.ref.Value
	case cb.Action == "pay" || send.RefType == "x402.transaction":
		return nil, cli.InputError("--payment-ref is required: on " + send.RefType + " the leg carries the rail's own reference (the transaction on x402), which comes back with the rail's answer, not the " + send.Ref + " known before paying")
	}
	return bound, nil
}

// settlePayee seals what the holder received, a payee leg, through package
// deal (Store.Settle): the leg cites no check. A settled refund received of
// the holder's own payment is then counted as money returned (creditRefund).
func (s *dealSession) settlePayee(ctx context.Context, c *cobra.Command, in settleIn) error {
	st, events, book, err := s.v1ActSession(ctx, in.dealID)
	if err != nil {
		return err
	}
	stmts, err := parseStatementFlags(in.statements)
	if err != nil {
		return err
	}
	refMember, err := in.ref.member()
	if err != nil {
		return err
	}
	ref, err := json.Marshal(refMember)
	if err != nil {
		return err
	}
	if err := in.accounts.checkMember(ref); err != nil {
		return err
	}
	var proof *dealapi.PaymentProof
	if in.preimage != "" {
		// The proof is a journal step that follows the deal's earlier ones: a
		// side that has noted nothing has none to follow (actionstate#4258).
		// With no agreement the book is empty too, and Settle says that.
		if len(book) > 0 && len(events) == 0 {
			return cli.InputError("not recorded: you have noted nothing on deal " + in.dealID + " yet, so the proof has no step to follow. The missing step is your own intent for the sale (`deal note --deal " + in.dealID + " --kind intent --input FILE --opening FILE`)")
		}
		// The node id's fingerprint is checked before anything is sealed: a
		// leg is never sealed whose proof then cannot be.
		if _, err := dealprofile.Fingerprint(s.dkey, "payee", in.receivedTo); err != nil {
			return cli.InputError("--received-to cannot be recorded: it does not normalize")
		}
		ev := dealEvent{Kind: "evidence", Evidence: &dealEvidence{About: "payment received", Source: "lightning_wallet", ReceivedTo: in.receivedTo, Preimage: in.preimage}}
		proof = &dealapi.PaymentProof{Preimage: in.preimage, Step: afterRecordStep(s.v1Step(in.dealID, events, ev, false).step.Build)}
	}
	before, err := s.sealCheck(ctx, in.dealID, func(xdealv1.Record, *xdealv1.ActAuthorization) error { return refuseExistingOut(in.out) })
	if err != nil {
		return err
	}
	res, err := st.Settle(ctx, in.dealID, dealapi.SettleIn{
		Proof: proof,
		Row:   in.row, Reverses: in.reverses, Supersedes: in.supersedes, SecondAfter: in.secondAfter, SecondRefundAfter: in.secondRefundAfter, Status: in.status,
		Received: in.received, ReceiveFee: in.receiveFee, PaymentRef: ref,
		Statements: stmts, Marks: in.marks, RemedyRow: in.remedyRow, Rail: in.rail,
		Before: before,
	})
	var refused *dealapi.InputError
	if errors.As(err, &refused) {
		switch {
		case refused.Code == dealapi.CodeCashStatement:
			return s.cashRefused(c, in, cli.InputError("Not recorded: this cash is already on the deal. Your statement about it was not added. If you want it added, say so. Once they say so, `deal statement` adds it."),
				"say.cash_refused.statement", nil)
		case refused.Code == dealapi.CodeCashCorrected:
			return s.cashRefused(c, in, libErr(err), "say.cash_refused.corrected", nil)
		case refused.Code == dealapi.CodeCashMark && len(refused.Args) == 4:
			held, added, digest, currency := refused.Args[0], refused.Args[1], refused.Args[2], refused.Args[3]
			key, v := "say.cash_refused.no_mark", cli.V{"new": added, "amount": spokenMoney(in.received, currency)}
			if held != "" {
				key, v["mark"] = "say.cash_refused.mark", strings.Join(strings.Split(held, "\x00"), `", "`)
			}
			return s.cashRefused(c, in, cli.InputError(cashMarkRefusal(in, held, added, digest, currency)), key, v)
		}
	}
	if err != nil {
		return libErr(err)
	}
	if res.CashRecorded != nil {
		return s.cashNotRecorded(ctx, c, st, in, res)
	}
	// A settled leg says what arrived; a re-run says it again.
	var received legAmount
	if !res.Again || in.status == legSettled {
		if received, err = s.legReceived(ctx, st, in.dealID, int(res.Seq)); err != nil {
			return err
		}
	}
	if !res.Again {
		if _, err := s.creditRefund(ctx, in.dealID, book, events, res.Record, res.Digest, in.status, in.received, received.AssetCode); err != nil {
			return err
		}
	}
	result := map[string]any{"deal_id": in.dealID, "record": xdealv1.TypeSettle, "leg": xdealv1.LegPayee, "status": in.status, "digest": res.Digest, "seq": res.Seq}
	if res.RefundAfter != "" {
		result["second_refund_after"] = res.RefundAfter
	}
	if in.status == legSettled {
		amount, ok, err := received.said()
		if err != nil {
			return fmt.Errorf("%w: the settlement member of record %d: %v", evidencebook.ErrCorrupt, res.Seq, err)
		}
		// The rail is the sealed record's, never the flag's.
		key := "say.payment_received.amount"
		if b, ok := settleOf(res.Record); ok && b.Rail == xdealv1.RailSimulated {
			key = "say.payment_received.amount.simulated"
		}
		if ok {
			cli.Speak(result, s.p, func(w cli.Wording) cli.Narration { return line(w.Line(key, cli.V{"amount": amount})) })
		}
	}
	return s.writePush(ctx, c, in.dealID, res.Pair, in.out, result)
}

// legAmount is what a leg's settlement member seals: atomic units of the
// asset, at the scale it names.
type legAmount struct {
	Value      string `json:"value"`
	AssetCode  string `json:"assetCode"`
	AssetScale *int   `json:"assetScale"`
}

// said is the amount as a person hears it. ok is false where the sealed
// assetScale is not the one an amount of the currency has, so that no number
// is said at a wrong scale.
func (a legAmount) said() (amount string, ok bool, err error) {
	if scale, known := dealprofile.AssetScale(a.AssetCode); !known || a.AssetScale == nil || *a.AssetScale != scale {
		return "", false, nil
	}
	minor, err := strconv.ParseInt(a.Value, 10, 64)
	if err != nil {
		return "", false, err
	}
	return spokenMoney(minor, a.AssetCode), true, nil
}

// cashMarkRefusal words a repeated cash receipt that carries a new mark, and
// gives the call that changes the mark on the recorded payment: the same
// call superseding it, which records no second payment.
func cashMarkRefusal(in settleIn, held, added, digest, currency string) string {
	cmd := []string{"deal settle --deal", in.dealID}
	if in.row != "" {
		cmd = append(cmd, "--row", in.row)
	}
	cmd = append(cmd, "--payment-ref-type", xdealv1.CashType, "--received", strconv.FormatInt(in.received, 10),
		"--receive-fee", strconv.FormatInt(in.receiveFee, 10), "--status", in.status)
	if in.remedyRow != "" {
		cmd = append(cmd, "--remedy-row", in.remedyRow)
	}
	for _, st := range in.statements {
		cmd = append(cmd, "--statement", st)
	}
	for _, m := range in.marks {
		cmd = append(cmd, "--mark", m)
	}
	cmd = append(cmd, "--supersedes", digest, "--out NEW-FILE")
	amount := spokenMoney(in.received, currency)
	said := "with no mark. The mark \"" + added + "\" was not added. If you want it added, or this is another " + amount + " payment, say so."
	if held != "" {
		said = "marked \"" + strings.Join(strings.Split(held, "\x00"), `", "`) + "\". The mark was not changed to \"" + added + "\". If you want the mark changed, or this is another " + amount + " payment, say so."
	}
	return "Not recorded: this cash is already on the deal, " + said + " To change the mark on the recorded payment, correct it with `" + strings.Join(cmd, " ") + "`."
}

// cashRefused prints a refused cash receipt with the person's own sentence:
// nothing broke and the agent does not retry, so it is not spoken as a failed
// step. err keeps the whole text, commands and ids included, for the agent.
func (s *dealSession) cashRefused(c *cobra.Command, in settleIn, err error, key string, v cli.V) error {
	out := cli.Speak(map[string]any{"deal_id": in.dealID, "recorded": false, "error": cli.SafeError(err)}, s.p,
		func(w cli.Wording) cli.Narration {
			return cli.Narration{Voice: cli.VoiceError, Hold: true, Say: w.Line(key, v)}
		})
	if oerr := cli.Output(c, out); oerr != nil {
		return errors.Join(err, oerr)
	}
	return err
}

// cashWhen says when a cash receipt was recorded: the time alone when it was
// today, on this computer's clock, else with the full date.
func cashWhen(w cli.Wording, at, now time.Time) string {
	local := at.In(time.Local)
	if local.Format(time.DateOnly) == now.In(time.Local).Format(time.DateOnly) {
		return w.Line("say.cash_when.today", cli.V{"time": local.Format("15:04")})
	}
	return w.Line("say.cash_when.date", cli.V{"date": local.Format("Jan 2, 2006"), "time": local.Format("15:04")})
}

// cashNotRecorded answers a cash receipt the book already holds: nothing was
// sealed. The recorded leg's file is written again, so a call that stopped
// before writing it still gets it.
func (s *dealSession) cashNotRecorded(ctx context.Context, c *cobra.Command, st *dealapi.Store, in settleIn, res dealapi.Acted) error {
	got, err := s.legReceived(ctx, st, in.dealID, int(res.Seq))
	if err != nil {
		return err
	}
	amount, ok, err := got.said()
	if err != nil {
		return fmt.Errorf("%w: the settlement member of record %d: %v", evidencebook.ErrCorrupt, res.Seq, err)
	}
	at, err := time.Parse(time.RFC3339, res.CashRecorded.ObservedAt)
	if err != nil {
		return fmt.Errorf("%w: the observed time of record %d: %v", evidencebook.ErrCorrupt, res.Seq, err)
	}
	result := map[string]any{"deal_id": in.dealID, "record": xdealv1.TypeSettle, "leg": xdealv1.LegPayee, "recorded": false,
		"second_payment_after": res.CashRecorded.Digest, "digest": res.Digest, "seq": res.Seq}
	if ok {
		cli.Speak(result, s.p, func(w cli.Wording) cli.Narration {
			when := cashWhen(w, at, cli.Clock())
			v := cli.V{"amount": amount, "when": when}
			switch n := res.CashRecorded.Count; n {
			case 1:
				return line(w.Line("say.cash_not_recorded", v))
			case 2:
				v["times"] = w.Line("say.cash_times.twice", nil)
			default:
				v["times"] = w.Line("say.cash_times.many", cli.V{"count": strconv.Itoa(n)})
			}
			return line(w.Line("say.cash_not_recorded.times", v))
		})
	}
	return s.writePush(ctx, c, in.dealID, res.Pair, in.out, result)
}

// legReceived is what the leg at seq of the holder's book received: its
// settlement member's amount.
func (s *dealSession) legReceived(ctx context.Context, st *dealapi.Store, dealID string, seq int) (legAmount, error) {
	d, err := st.Deal(ctx, dealID)
	if err != nil || d == nil {
		return legAmount{}, err
	}
	member, err := st.SettlementAt(ctx, d, seq)
	if err != nil {
		return legAmount{}, libErr(err)
	}
	var m struct {
		Received legAmount `json:"received"`
	}
	if err := json.Unmarshal(member, &m); err != nil {
		return legAmount{}, fmt.Errorf("%w: the settlement member of record %d: %v", evidencebook.ErrCorrupt, seq, err)
	}
	return m.Received, nil
}

// ownSettleMember is the settlement member of the record at seq of the
// holder's book: the Capsule carries it, the record does not.
func (s *dealSession) ownSettleMember(ctx context.Context, d *v1Deal, seq int) (json.RawMessage, error) {
	book, err := s.shelf.Open(ctx, d.OwnLogID)
	if err != nil {
		return nil, err
	}
	rows, err := book.Query(ctx, evidencebook.Filter{FromSeq: uint64(seq), ToSeq: uint64(seq)})
	if err != nil {
		return nil, err
	}
	if len(rows) != 1 {
		return nil, fmt.Errorf("%w: the deal book has no record %d", cli.ErrConflict, seq)
	}
	sealed, err := book.Sealed(ctx, rows[0].RecordID)
	if err != nil {
		return nil, err
	}
	var members map[string]json.RawMessage
	if err := json.Unmarshal(sealed.Capsule, &members); err != nil {
		return nil, err
	}
	return members["settlement"], nil
}

// creditRefund writes the buyer's refund received as money returned (§13 item
// 9): a payee leg that reverses the holder's own payer leg, once it is
// settled, once per refund (a later observation of a credited refund is not
// credited again), as v0's act event with Action cancel,
// Direction in and Reverses the reversed payment's act event. The amount is
// what was received (net of the receive fee, which the buyer did not get
// back), and all of one payment's refunds together at most what the payment
// counted. It writes nothing for any other leg, for a pending or failed one,
// or once the payment is returned whole. ok says whether it wrote.
func (s *dealSession) creditRefund(ctx context.Context, dealID string, book []xdealv1.Record, events []sealedEvent, rec xdealv1.Record, digest, status string, amount int64, currency string) (bool, error) {
	b, ok := settleOf(rec)
	if !ok || b.Leg != xdealv1.LegPayee || b.Reverses == nil || status != legSettled {
		return false, nil
	}
	// This refund's earlier observations: one credit for all of them.
	observed := map[string]string{} // record -> the record it supersedes
	for _, r := range book {
		if rb, ok := settleOf(r); ok && rb.Supersedes != nil {
			d, err := xdealv1.Digest(r)
			if err != nil {
				return false, err
			}
			observed[d] = rb.Supersedes.Digest
		}
	}
	// The book may be the one read before this record was sealed.
	if b.Supersedes != nil {
		observed[digest] = b.Supersedes.Digest
	}
	for d := digest; d != ""; d = observed[d] {
		if v1EventByDigest(events, d) != "" {
			return false, nil
		}
	}
	var reversedCheck string
	for _, r := range book {
		if rb, ok := settleOf(r); ok && rb.Leg == xdealv1.LegPayer && rb.Check != nil {
			if d, err := xdealv1.Digest(r); err == nil && d == b.Reverses.Digest {
				reversedCheck = rb.Check.Digest
			}
		}
	}
	if reversedCheck == "" {
		return false, nil
	}
	st, err := s.dealStore(ctx)
	if err != nil {
		return false, err
	}
	send, err := st.SendOf(ctx, dealID, reversedCheck)
	if err != nil || send == nil {
		return false, libErr(err)
	}
	payAct := v1EventID(dealID, send.N)
	var paid *int64
	var returned int64
	for _, se := range events {
		if se.Event.Act != nil && se.Event.Act.Reverses == payAct && se.Event.Act.AmountMinor != nil {
			returned += *se.Event.Act.AmountMinor
		}
		if se.CapsuleID == payAct && se.Event.Act != nil {
			paid = se.Event.Act.AmountMinor
		}
	}
	// A payment that moved no money (failed) returns none, and a refund
	// returns at most what was paid.
	if paid == nil || returned >= *paid {
		return false, nil
	}
	amount = min(amount, *paid-returned)
	_, err = s.storeV1(ctx, dealID, s.v1LocalStep(dealID, events, dealEvent{Kind: "act", Act: &dealAct{Action: "cancel", AmountMinor: &amount, Currency: currency, Direction: "in", Reverses: payAct}}, rec.Block.At, digest))
	return err == nil, afterRecord(err)
}

// reconcileV1Settle finishes a settle record a stopped run sealed but did not
// record locally: a payer leg closes its send (its act event was written at
// the send), and a settled refund received is credited once. A record with
// nothing left to do returns before its Capsule is read.
func (s *dealSession) reconcileV1Settle(ctx context.Context, dealID string, book []xdealv1.Record, events []sealedEvent, rec xdealv1.Record, b *xdealv1.SettleBody, digest string) ([]sealedEvent, error) {
	st, err := s.dealStore(ctx)
	if err != nil {
		return nil, err
	}
	var send *dealapi.Send
	switch {
	case b.Leg == xdealv1.LegPayer && b.Check != nil:
		if send, err = st.SendOf(ctx, dealID, b.Check.Digest); err != nil {
			return nil, libErr(err)
		}
		if send == nil {
			return nil, fmt.Errorf("%w: deal %s's payer leg %s has no send recorded", cli.ErrConflict, dealID, digest)
		}
		if send.Leg != "" {
			return events, nil
		}
	case b.Leg == xdealv1.LegPayee && b.Reverses != nil:
		if v1EventByDigest(events, digest) != "" {
			return events, nil
		}
	default:
		return events, nil
	}
	d, err := s.v1DealOf(ctx, dealID)
	if err != nil || d == nil {
		return events, err
	}
	member, err := s.ownSettleMember(ctx, d, int(rec.Block.Seq))
	if err != nil {
		return nil, err
	}
	var m struct {
		Status   string `json:"status"`
		Received struct {
			Value     string `json:"value"`
			AssetCode string `json:"assetCode"`
		} `json:"received"`
	}
	if err := json.Unmarshal(member, &m); err != nil {
		return nil, fmt.Errorf("%w: the settlement member of record %d: %v", evidencebook.ErrCorrupt, rec.Block.Seq, err)
	}
	if send != nil {
		var closeStep func(json.RawMessage) (json.RawMessage, error)
		if m.Status == legFailed {
			closeStep = failedActStep
		}
		if err := st.CloseSend(ctx, dealID, b.Check.Digest, digest, m.Status, closeStep); err != nil {
			return nil, libErr(err)
		}
		return s.v1Events(ctx, dealID)
	}
	received, err := strconv.ParseInt(m.Received.Value, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("%w: the received amount of record %d: %v", evidencebook.ErrCorrupt, rec.Block.Seq, err)
	}
	wrote, err := s.creditRefund(ctx, dealID, book, events, rec, digest, m.Status, received, m.Received.AssetCode)
	if err != nil || !wrote {
		return events, err
	}
	return s.v1Events(ctx, dealID)
}

// resolveV1Check is the record digest --check names: the check id `deal
// check` printed (the local id of its check step), or the check record's
// digest itself. The check step names its snapshot step, whose record is the
// journal check record, so the id is followed to that record's digest. A
// person copies the id the check printed, so both are taken; any other value
// passes through, and "" stays "".
func (s *dealSession) resolveV1Check(ctx context.Context, dealID, ref string) (string, error) {
	if ref == "" {
		return "", nil
	}
	events, err := s.v1Events(ctx, dealID)
	if err != nil {
		return "", err
	}
	if v, _, ok := checkedCard(events, ref); ok {
		for _, se := range events {
			if se.CapsuleID == v.Event.Check.Snapshot && se.Digest != "" {
				return se.Digest, nil
			}
		}
	}
	return ref, nil
}

// readPreimageFlags checks --preimage-file and --received-to and reads the
// preimage: from the file, or from standard input for "-". The preimage's
// match with the payment hash is Store.Settle's check, not this one's.
func readPreimageFlags(c *cobra.Command, in *settleIn) error {
	if in.preimageFile == "" && in.receivedTo == "" {
		return nil
	}
	switch {
	case in.preimageFile == "" || in.receivedTo == "":
		return cli.InputError("--preimage-file and --received-to go together: the proof of a Lightning payment you received, and the node id it came to")
	case in.check != "":
		return cli.InputError("--preimage-file goes with what you received, which cites no --check")
	case in.reverses != "":
		return cli.InputError("--preimage-file goes with a payment you received, not a refund (--reverses)")
	case in.status != legSettled || in.ref.Type != "ln.payment_hash":
		return cli.InputError("--preimage-file goes with --status settled and --payment-ref-type ln.payment_hash: the preimage is the proof of payment")
	case !nodeIDPattern.MatchString(in.receivedTo):
		return cli.InputError("--received-to is the node id the payment came to: 66 lowercase hex characters")
	}
	var raw []byte
	var err error
	if in.preimageFile == "-" {
		raw, err = io.ReadAll(c.InOrStdin())
	} else {
		raw, err = os.ReadFile(in.preimageFile)
	}
	if err != nil {
		return cli.InputError("cannot read the preimage from --preimage-file " + in.preimageFile)
	}
	in.preimage = strings.TrimSpace(string(raw))
	if !paymentHashPattern.MatchString(in.preimage) {
		return cli.InputError("--preimage-file holds the preimage: 64 lowercase hex characters")
	}
	return nil
}
