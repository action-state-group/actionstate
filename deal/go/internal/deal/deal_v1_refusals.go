// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"fmt"
	"strconv"
	"strings"

	dealapi "github.com/action-state-group/actionstate/deal/go"
)

// cliRefusal is how this command line words a coded refusal of package deal:
// the library names its own calls (Store.Admit), the CLI its commands
// (`deal admit`). args is the number of Args the code carries.
type cliRefusal struct {
	args int
	text func(a []string) string
}

// cliRefusals words each coded refusal the way capsulectl-deal always has
// (testdata/deal-open-golden.json, TestTheCodedRefusalsKeepTheirCLIText). A
// refusal is worded from Reason, the library's own text, when its code is
// not here (a code a later library adds) or its Args do not fit.
var cliRefusals = map[dealapi.Code]cliRefusal{
	dealapi.CodeCancelAgain: {0, func([]string) string {
		return "this offer is already cancelled: `deal offer cancel` writes one cancellation per offer"
	}},
	dealapi.CodeDeclineUnknownOffer: {1, func(a []string) string {
		return "this profile holds no offer with the digest " + a[0] + ": receive it first (`deal receive`)"
	}},
	dealapi.CodeDeclineOwnOffer: {0, func([]string) string {
		return "you wrote this offer: withdraw it with `deal offer cancel`"
	}},
	dealapi.CodeDeclineAgain: {0, func([]string) string {
		return "this offer is already declined: `deal offer decline` writes one decline per offer"
	}},
	dealapi.CodeAdmitNotAdmitted: {1, func(a []string) string {
		return fmt.Sprintf("this admission decision (%s) does not admit the deal: an agreement cites only one that does. If it asks for answers, answer them and run `capsulectl deal admission evaluate --admit FILE` again with them; then run `deal admit` with the new output. A LIMIT whose tier does not hold the deal admits a smaller deal only", a[0])
	}},
	dealapi.CodeAdmitUnknownDeal: {1, func(a []string) string {
		return "deal " + a[0] + " is not an x-deal-v1 deal this profile holds: make or receive its offer first (`deal offer`, `deal receive`)"
	}},
	dealapi.CodeAdmitAgain: {2, func(a []string) string {
		return fmt.Sprintf("deal %s already has an admission decision, %s, and a deal has only one; `deal agree` uses that one. To decide again, start a new deal", a[0], a[1])
	}},
	dealapi.CodeAgreeUnknownOffer: {1, func(a []string) string {
		return "this profile holds no offer with the digest " + a[0] + ": `deal receive FILE` takes one"
	}},
	dealapi.CodeAgreeDeclineUnfinished: {0, func([]string) string {
		return "you began to decline this offer and it did not finish: run `deal offer decline` again to finish it. A declined offer has no deal to agree to."
	}},
	dealapi.CodeAgreeBeforeReceive: {0, func([]string) string {
		return "the acceptor's agreement has not been received: `deal receive FILE` takes it, and you agree after"
	}},
	dealapi.CodeAgreeNoAdmit: {1, func(a []string) string {
		return "deal " + a[0] + " has no admission decision: run `capsulectl deal admission evaluate --admit FILE` and seal its output with `deal admit --deal " + a[0] + " --input FILE`, which an agreement cites"
	}},
	dealapi.CodeAgreeOtherOffer: {3, func(a []string) string {
		return "deal " + a[0] + " is already agreed, on the offer " + a[1] + ", not on the offer " + a[2]
	}},
	dealapi.CodeAgreeAdmitNotOwn: {3, func(a []string) string {
		return " " + a[0] + " is not this deal's admission decision: `deal admit` sealed " + a[1] + " for deal " + a[2] + ", and the agreement cites that one"
	}},
	dealapi.CodeAgreeAdmitOtherDeal: {3, func(a []string) string {
		return " " + a[0] + " is the admission decision `deal admit` sealed for deal " + a[1] + ", not for deal " + a[2] + ". Run `deal admit` for this deal first, then `deal agree`."
	}},
	dealapi.CodeAgreeFirst: {1, func(a []string) string {
		return "deal " + a[0] + " has no deal book yet: it opens at your agreement (`deal agree`)"
	}},
	dealapi.CodeRecordRetry: {0, func([]string) string {
		return "the deal book kept changing, so this record was not written; run the command again"
	}},
	dealapi.CodeNoAgreement: {1, func(a []string) string {
		return "deal " + a[0] + " has no agreement of yours yet: `deal agree` opens your deal book"
	}},
	dealapi.CodeDisputeOpen: {2, func(a []string) string {
		return "you already have an open dispute on row " + a[0] + " in forum " + a[1] + ": take it back with --withdraw first"
	}},
	dealapi.CodeChallengeUnknownRuling: {2, func(a []string) string {
		return "ruling " + a[0] + " is unavailable: this profile holds no such ruling of deal " + a[1] +
			" from its adjudicator; take the adjudicator's file with deal receive first"
	}},
	dealapi.CodeSettleWhichRow: {0, func([]string) string {
		return "the offer has more than one payment row: name it with --row"
	}},
	dealapi.CodeSettlePayer: {1, func(a []string) string {
		if a[0] == "refund" {
			return "a refund you make is a payer leg: it rests on your cancel check (--check), sent with --sent first"
		}
		return "you owe this row: a payment you make rests on your pay check (--check), sent with --sent first"
	}},
	dealapi.CodeSettleRefunded: {1, func(a []string) string {
		return "leg " + a[0] + " is already refunded: a later observation of that refund names it with --supersedes, and a failed refund leaves the leg free to refund again"
	}},
	dealapi.CodeSettleSecondRefund: {6, func(a []string) string {
		onRecord := ""
		if minor, err := strconv.ParseInt(a[2], 10, 64); err == nil {
			onRecord = " The refund on record: " + spokenMoney(minor, a[3]) + ", observed " + a[4] + "."
		}
		same := "If this is the same refund seen again, name it with --supersedes."
		if a[5] == "payer" {
			same = "If this is the same refund, it is already recorded: do not send it again."
		}
		return "This payment (leg " + a[0] + ") already has a refund on record. " + same + " If it may be another refund, tell the person which refund is already recorded and ask: 'Is this another refund of the same payment?' Record it only if they say yes, with --second-refund-after " + a[1] + "." + onRecord
	}},
	dealapi.CodeSettleNegative: {0, func([]string) string {
		return "--received, --receive-fee and --routing-fee are amounts in minor units and are never negative"
	}},
	dealapi.CodeNotSent: {2, func(a []string) string {
		return "no payment on check " + a[1] + " was sent: run deal settle --deal " + a[0] + " --check " + a[1] + " --sent before the handoff"
	}},
	dealapi.CodeSendInFlight: {7, func(a []string) string {
		// Args: check, amount, currency, ref type, ref value, deal id, reverses.
		ref := a[3] + " " + a[4]
		if a[4] == "" {
			ref = a[3] + ", the order number to come with --status"
		}
		// The args carry minor units; a person reads the amount (actionstate#3946).
		amount := ""
		if minor, err := strconv.ParseInt(a[1], 10, 64); err == nil {
			amount = shownMoney(minor, a[2]) + ", "
		}
		return "a payment on check " + a[0] + " is in flight (" + amount + ref + "): when the rail answers, run " + statusHint(a[5], a[0], a[6], a[3])
	}},
	dealapi.CodeInFlight: {5, func(a []string) string {
		// Args: deal id, check, reverses, ref type, record type.
		return "a payment of deal " + a[0] + " is in flight (check " + a[1] + "): a " + a[4] +
			" record that changes the deal's details would void its authorization, so it waits until the payment is settled or failed (`" + statusHint(a[0], a[1], a[2], a[3]) + "`)"
	}},
	dealapi.CodeSettlePayee: {3, func(a []string) string {
		if a[0] == "refund" {
			return "a refund you receive is a payee leg, which cites no --check: give --received, --receive-fee and --status"
		}
		return "you do not owe row " + a[1] + " of deal " + a[2] + ": what you received is a payee leg, which cites no --check. To record money you received, leave out --check and --sent and give --received, --receive-fee, --status, --out and --payment-ref-type with the reference that type takes."
	}},
	dealapi.CodeCheckAction: {3, func(a []string) string {
		if a[0] == "refund" {
			return "a refund rests on a cancel check, and --check " + a[1] + " is a " + a[2] + " check"
		}
		return "a payment rests on a pay check, and --check " + a[1] + " is a " + a[2] + " check. Run `deal check` with action pay and give its check_id."
	}},
	dealapi.CodeSentOtherwise: {2, func(a []string) string {
		if a[1] == "" {
			return "the payment on check " + a[0] + " was sent as a payment, not a refund: leave out --reverses"
		}
		return "the refund on check " + a[0] + " was sent as reversing leg " + a[1] + ": give --reverses " + a[1]
	}},
	dealapi.CodeRecordNotRebuilt: {1, func(a []string) string {
		return fmt.Sprintf("the record %s was sealed but its file was not made, and the library cannot rebuild it: for an offer, cancel it with `deal offer cancel`", a[0])
	}},
}

// cliReason is a refusal's text in this command line's terms: the CLI's
// wording of a coded refusal, else the library's Reason.
func cliReason(code dealapi.Code, args []string, reason string) string {
	if r, ok := cliRefusals[code]; ok && len(args) == r.args {
		return r.text(args)
	}
	return inThisProgramsWords.Replace(reason)
}

// inThisProgramsWords words a library reason for a person who holds this
// plugin and may have no capsule-engine command (actionstate#3882): the
// library names the engine's command, this program its own.
var inThisProgramsWords = strings.NewReplacer(
	"`capsule-engine admission evaluate", "`capsulectl deal admission evaluate",
	"pass capsule-engine's output unchanged", "pass the output of `capsulectl deal admission evaluate` unchanged",
	"capsule-engine's decision has no tier", "the admission decision has no tier",
	"this capsule-engine output is already used", "this admission evaluation output is already used",
)
