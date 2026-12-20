package deal

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/action-state-group/evidencebook/deal/go/dealprofile"
	"github.com/action-state-group/evidencebook/deal/go/settlement"
	"github.com/action-state-group/evidencebook/deal/go/settlementplugin"
	"github.com/spf13/cobra"
)

// Settlement legs on a deal (draft-mih-agent-settlement-records-00). Where
// the user sells, the user is the payee, and two of the four legs are theirs
// to seal:
//
//   - payment_received: the payee-observed leg. It reads every value from the
//     rail's own confirmation (x402: wrapped by digest; Lightning: the
//     wallet's invoice and transaction, deal_settlement_lightning.go); it
//     never requests or moves money.
//   - delivered: what the seller handed over or performed (direction sent).
//     It is the seller's statement of a handoff, never proof of receipt; it
//     may resolve a deliver_by or perform_by obligation.
//
// Each is one evidence step whose Capsule carries the leg as its top-level
// settlement member. The terms leg and the payer's legs are the buyer's: a
// leg names the buyer's terms leg (--terms) and never restates it.

// Note kinds that seal a settlement leg.
const (
	noteKindPaymentReceived = "payment_received"
	noteKindDelivered       = "delivered"
)

// settlementNoteEvent builds the evidence event for a settlement note from
// the files named on the command line, before the deal is opened.
func settlementNoteEvent(c *cobra.Command, kind string) (dealEvent, error) {
	flag := func(name string) string { v, _ := c.Flags().GetString(name); return strings.TrimSpace(v) }
	if flag("input") != "" {
		return dealEvent{}, cli.InputError(kind + " is built from the rail's and the terms' files, not --input")
	}
	termsPath := flag("terms")
	if termsPath == "" {
		return dealEvent{}, cli.InputError(kind + " needs --terms: the terms leg it answers (the buyer's, as a capsule file)")
	}
	termsRef, err := termsLegIDWithKeys(c, termsPath)
	if err != nil {
		return dealEvent{}, err
	}
	observedAt := flag("observed-at")
	if observedAt == "" {
		observedAt = cli.Clock().UTC().Format(time.RFC3339)
	} else if at, err := time.Parse(time.RFC3339, observedAt); err != nil || at.UTC().Format(time.RFC3339) != observedAt || at.After(cli.Clock()) {
		return dealEvent{}, cli.InputError("--observed-at is when your system reported it, in UTC (2026-10-06T09:14:00Z), not in the future")
	}
	read := func(name string, required bool) ([]byte, error) {
		path := flag(name)
		if path == "" {
			if required {
				return nil, cli.InputError(kind + " needs --" + name)
			}
			return nil, nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, cli.InputError("cannot read --" + name + " " + path)
		}
		return data, nil
	}

	ev := dealEvent{Kind: "evidence"}
	var built settlement.Built
	switch kind {
	case noteKindPaymentReceived:
		if flag("ln-invoice") != "" || flag("ln-transaction") != "" {
			if flag("settle-response") != "" || flag("requirements") != "" || flag("receipt") != "" ||
				c.Flags().Changed("asset-scale") || c.Flags().Changed("receive-fee") {
				return dealEvent{}, cli.InputError("payment_received reads one rail: x402 (--settle-response, --requirements) or Lightning (--ln-invoice, --ln-transaction, which read the asset and the fee from the wallet), not both")
			}
			invoice, err := read("ln-invoice", true)
			if err != nil {
				return dealEvent{}, err
			}
			transaction, err := read("ln-transaction", true)
			if err != nil {
				return dealEvent{}, err
			}
			var preimage string
			if built, preimage, err = payeeObservedLightning(invoice, transaction, termsRef, observedAt); err != nil {
				return dealEvent{}, cli.InputError("payment_received: " + err.Error())
			}
			ev.Evidence = &dealEvidence{About: "payment received", Source: "lightning_wallet",
				SettlementAccounts: built.AccountIDs, ReceivedTo: built.AccountIDs[0], Preimage: preimage}
			break
		}
		in := settlement.X402Receipt{TermsRef: termsRef, ObservedAt: observedAt}
		if in.SettleResponse, err = read("settle-response", true); err != nil {
			return dealEvent{}, err
		}
		if in.Requirements, err = read("requirements", true); err != nil {
			return dealEvent{}, err
		}
		if in.Receipt, err = read("receipt", false); err != nil {
			return dealEvent{}, err
		}
		if c.Flags().Changed("asset-scale") {
			scale, _ := c.Flags().GetInt("asset-scale")
			in.AssetScale = &scale
		}
		if c.Flags().Changed("receive-fee") {
			fee := flag("receive-fee")
			in.ReceiveFee = &fee
		}
		if built, err = settlement.PayeeObservedX402(in); err != nil {
			return dealEvent{}, cli.InputError("payment_received: " + err.Error())
		}
		ev.Evidence = &dealEvidence{About: "payment received", Source: "x402_settle_response",
			SettlementAccounts: built.AccountIDs, ReceivedTo: built.AccountIDs[0]}
	case noteKindDelivered:
		in := settlement.Delivery{TermsRef: termsRef, ObservedAt: observedAt, Carrier: flag("carrier"), Status: flag("delivery-status"),
			ShippedAt: flag("shipped-at"), DeliveredAt: flag("delivered-at")}
		content, err := read("content", false)
		if err != nil {
			return dealEvent{}, err
		}
		digest := flag("content-digest")
		switch {
		case content != nil && digest != "":
			return dealEvent{}, cli.InputError("delivered takes --content or --content-digest, not both")
		case content != nil:
			sum := sha256.Sum256(content)
			in.ContentDigest = hex.EncodeToString(sum[:])
		default:
			in.ContentDigest = digest
		}
		if in.ContentDigest == "" && in.Carrier == "" {
			return dealEvent{}, cli.InputError("delivered needs what was handed over: --content FILE (its exact octets) or --content-digest HEX, or --carrier for goods shipped")
		}
		if in.Proof, err = read("proof", false); err != nil {
			return dealEvent{}, err
		}
		ev.Evidence = &dealEvidence{About: "delivered", Source: "seller_handoff"}
		if tracking := flag("tracking-number"); tracking != "" {
			// The tracking number is carried only as a salted commitment
			// (§15); its nonce stays on the device to open it to a party
			// entitled to check it.
			raw := make([]byte, 32)
			if _, err := rand.Read(raw); err != nil {
				return dealEvent{}, err
			}
			nonce := hex.EncodeToString(raw)
			if in.TrackingDigest, err = dealprofile.CommitText(nonce, tracking); err != nil {
				return dealEvent{}, err
			}
			ev.Evidence.SettlementNonces = map[string]string{"tracking": nonce}
			ev.Evidence.SettlementAccounts = []string{tracking}
		}
		if built, err = settlement.DeliveredSent(in); err != nil {
			return dealEvent{}, cli.InputError("delivered: " + err.Error())
		}
		if step, _ := c.Flags().GetInt64("resolves"); step > 0 {
			ev.Evidence.ResolvesStep = step
		}
	}
	member, err := built.JSON()
	if err != nil {
		return dealEvent{}, err
	}
	ev.Evidence.Settlement = member
	if len(built.Objects) > 0 {
		ev.Evidence.SettlementObjects = built.Objects
	}
	return ev, nil
}

// termsLegID reads the buyer's terms leg and returns its Capsule ID, after the
// verifier's own checks: a terms leg that would not verify is not answered.
//
// An ML-DSA terms leg names its key only by thumbprint, so it verifies only
// under a public COSE_Key given with --candidate-key-file (the same flag
// `settlement status` takes); without one it is refused as unresolved, never
// read as verified (evidencebook#1355). An Ed25519 leg needs none.
func termsLegID(path string) (string, error) { return termsLegIDWithKeys(nil, path) }

// termsLegIDWithKeys is termsLegID taking the command's --candidate-key-file
// keys; c is nil where the command has none.
func termsLegIDWithKeys(c *cobra.Command, path string) (string, error) {
	leg, err := settlementplugin.ReadSettlementLeg(path)
	if err != nil {
		return "", err
	}
	in := settlement.Input{Legs: []settlement.Leg{leg}}
	if c != nil {
		if in, err = settlementplugin.SettlementInput(c, in.Legs, nil); err != nil {
			return "", err
		}
	}
	if s, _ := leg.Capsule["settlement"].(map[string]any); s["leg"] != settlement.LegTerms {
		return "", cli.InputError("--terms " + path + " is not a terms leg: a leg answers the terms leg it names")
	}
	result := settlement.Verify(in)
	if !result.Conforming || len(result.Legs) != 1 {
		var codes []string
		for _, f := range result.Failures {
			codes = append(codes, f.Code)
		}
		return "", cli.InputError("--terms " + path + " is not a valid settlement leg: " + strings.Join(codes, ", "))
	}
	return result.Legs[0].CapsuleID, nil
}

// checkSettlementNote holds a settlement note to the deal it is sealed on.
func checkSettlementNote(events []sealedEvent, ev *dealEvent, kind string) error {
	if dealRole(events) != dealRoleSeller {
		return cli.InputError(kind + " is the payee's leg: it is recorded on a deal where the user sells (intent.party_role seller)")
	}
	if dealRecordSet(dealEvent{}, events) != recordsTyped {
		return cli.InputError(kind + " is recorded only in an x-deal-v0 deal opened in the typed records")
	}
	switch kind {
	case noteKindPaymentReceived:
		// The payment binds to the account this deal was first paid to, by
		// its per-deal fingerprint: a later payment to another account is
		// refused, never recorded as the same payee.
		for _, se := range events {
			if e := se.Event.Evidence; e != nil && e.ReceivedTo != "" && !sameID("payee", e.ReceivedTo, ev.Evidence.ReceivedTo) {
				return cli.InputError("refusing to seal: this payment was received to another account than the one this deal recorded at step " + fmt.Sprint(se.Event.N))
			}
		}
	case noteKindDelivered:
		// Runs after the note's resolves is read: Resolves names the step.
		if ev.Evidence.Resolves == "" {
			return nil
		}
		for _, se := range events {
			if se.CapsuleID == ev.Evidence.Resolves && se.Event.Evidence != nil && se.Event.Evidence.Obligation != nil &&
				!slices.Contains(dueKinds, se.Event.Evidence.Obligation.Kind) {
				return cli.InputError("--resolves names a " + se.Event.Evidence.Obligation.Kind + " obligation: a delivery resolves deliver_by or perform_by")
			}
		}
	}
	return nil
}

// refuseSettlementInput keeps the settlement fields out of an evidence note's
// --input: only the settlement kinds build them, from the rail's files.
func refuseSettlementInput(e *dealEvidence) error {
	if e != nil && (len(e.Settlement) > 0 || len(e.SettlementObjects) > 0 || len(e.SettlementAccounts) > 0 || len(e.SettlementNonces) > 0 || e.ReceivedTo != "" || e.Preimage != "") {
		return cli.InputError("evidence --input cannot set a settlement leg: use deal note --kind payment_received or delivered")
	}
	return nil
}

func addSettlementNoteFlags(cmd *cobra.Command) {
	f := cmd.Flags()
	f.String("terms", "", "payment_received, delivered: the terms leg answered (the buyer's settlement terms leg, as a capsule file)")
	f.StringArray("candidate-key-file", nil, "payment_received, delivered: a public COSE_Key file (CBOR) of the ML-DSA-65 or ML-DSA-87 signer of the --terms leg, so that leg can be verified (repeatable). An ML-DSA leg names its key only by thumbprint, so without this file it is refused as unresolved; an Ed25519 leg needs none. This sets no key policy: the file lets the leg be verified, it does not show the key is the buyer's")
	f.String("settle-response", "", "payment_received: the x402 settlement response, the body exactly as the facilitator returned it")
	f.String("requirements", "", "payment_received: your own x402 payment requirements for the request (the amount you were paid)")
	f.String("receipt", "", "payment_received: the x402 signed receipt you issued, if any (wrapped by digest)")
	f.Int("asset-scale", 0, "payment_received: the asset's decimals, when it is not a known asset")
	f.String("receive-fee", "", "payment_received: the fee your system reported deducted on receipt, in atomic units (any scheme but exact)")
	f.String("ln-invoice", "", "payment_received: the Lightning invoice your wallet issued for the sale, as JSON with payment_hash, payee and amount_msat (mesh-llm wallet fund-wallet prints it); its BOLT11 string is not sealed")
	f.String("ln-transaction", "", "payment_received: your wallet's inbound transaction for that invoice, as JSON (one entry of mesh-llm wallet get-transactions); its preimage, when the wallet reports one, is checked against the payment hash and sealed")
	f.String("content", "", "delivered: a file holding exactly what you handed over (only its SHA-256 is sealed)")
	f.String("content-digest", "", "delivered: the SHA-256 of what you handed over, when you hold only the digest")
	f.String("carrier", "", "delivered: the carrier, for goods shipped")
	f.String("delivery-status", "", "delivered: pending, in_transit, delivered, failed or returned, as the carrier reported it")
	f.String("shipped-at", "", "delivered: when the goods shipped, UTC RFC 3339")
	f.String("delivered-at", "", "delivered: when the carrier reported them delivered, UTC RFC 3339")
	f.String("tracking-number", "", "delivered: the carrier's tracking number (sealed only as a salted commitment)")
	f.String("proof", "", "delivered: a carrier's proof-of-delivery document (wrapped by digest, not verified)")
	f.Int64("resolves", 0, "delivered: the step holding the deliver_by or perform_by obligation this delivery resolves")
}

// dealSettlementLegs are the deal's own settlement legs as the verifier reads
// them: each step's sealed Capsule and Producer Envelope, with the octets of
// the objects it wraps.
func (s *dealSession) dealSettlementLegs(ctx context.Context, events []sealedEvent) ([]settlement.Leg, map[string][]byte, error) {
	var legs []settlement.Leg
	objects := map[string][]byte{}
	for _, se := range events {
		e := se.Event.Evidence
		if e == nil || len(e.Settlement) == 0 {
			continue
		}
		record, err := s.t.Artifacts.Get(ctx, se.CapsuleID)
		if err != nil {
			return nil, nil, err
		}
		capsule, err := settlementplugin.DecodeLegCapsule("step "+fmt.Sprint(se.Event.N), record.Capsule)
		if err != nil {
			return nil, nil, err
		}
		legs = append(legs, settlement.Leg{Label: fmt.Sprintf("step %d", se.Event.N), Capsule: capsule, Envelope: record.ProducerEnvelope})
		for digest, octets := range e.SettlementObjects {
			objects[digest] = octets
		}
	}
	return legs, objects, nil
}

// dealSettlementCommand is `deal settlement`: the deal's own legs, with the
// other side's legs the user holds, checked and read like `settlement status`.
func dealSettlementCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "settlement", Short: "Derive the payment and delivery state of a deal's settlement legs, with the other side's legs you hold; on an x-deal-v1 deal, each amount row's report_check (the report row's verdict) and payment.check (the payment check on the legs) as your records read it now, or why it did not run: no_offer_pair (this store holds the offer but not its signed copy: receive the offer file again), no_acceptor_key (your agreement names no key for the other side (it keeps no signed records of its own), so the payment check cannot run on this deal)", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		if v1, err := v1DealOfFlag(c); err != nil {
			return err
		} else if v1 {
			return runV1Settlement(c)
		}
		return runDeal(c, true, func(ctx context.Context, s *dealSession, dealID string, events []sealedEvent) error {
			own, objects, err := s.dealSettlementLegs(ctx, events)
			if err != nil {
				return err
			}
			in, err := settlementplugin.SettlementInput(c, own, objects)
			if err != nil {
				return err
			}
			return settlementplugin.WriteSettlementResult(c, settlement.Verify(in))
		})
	}}
	settlementplugin.AddSettlementStatusFlags(cmd)
	cmd.Flags().String("deal", "", dealFlagHelp)
	return cmd
}
