package deal

import (
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/spf13/cobra"
	"strings"
)

// requestCommand is `capsulectl deal request` on a deal profile: ask the
// other party for its copy of a deal both hold, record what came back, or
// record that nothing came back (deal_evidence.go). The flags and their
// checks are the core's (cli.EvidenceRequestCommand), which
// `capsulectl book request` shares.
func requestCommand() *cobra.Command {
	cmd := cli.EvidenceRequestCommand(func(c *cobra.Command, p cli.Profile, in cli.EvidenceRequestInput) error {
		responder := evidencebook.ResponderKeys{Signer: in.ResponderSigner, Checkpoint: in.ResponderCheckpoint}
		// Witness receipts a deal copy carries are checked against its anchor
		// under this directory, the requester's own; without one, a copy
		// carrying any receipt is recorded as failed.
		if in.WitnessDirectory != "" {
			raw, e := cli.ReadInput(in.WitnessDirectory)
			if e != nil {
				return e
			}
			if responder.Witnesses, e = evidencebook.ParseWitnessDirectory(raw); e != nil {
				return cli.Hint(cli.ErrInput, "--witness-directory "+in.WitnessDirectory+": "+e.Error())
			}
		}
		return dealRequest(c, p, in.Request, in.Response, in.For, in.WindowEnd, responder)
	})
	if strings.TrimSpace(cmd.Long) == "" {
		cmd.Long = cmd.Short
	}
	cmd.Long += "\n\nTo ask the other party for their History card, give --request a file such as {\"subject\":{\"full_history\":null},\"coverage\":{\"min_freshness\":1}}, with --responder and --output. Send them the file written; read their answer with `deal admit --card`. Nothing is recorded."
	return cmd
}

// respondCommand is `capsulectl deal respond`: answer the other party's
// request for a deal's copy with the counterparty copy, and record it.
func respondCommand() *cobra.Command {
	cmd := cli.EvidenceRespondCommand(func(c *cobra.Command, p cli.Profile, in cli.EvidenceRespondInput) error {
		if in.PolicyPath != "" {
			return cli.InputError("--policy is the evidence book's share policy; a deal profile serves the counterparty copy, so it does not apply")
		}
		return dealRespond(c, p, in.Request, in.Requester, in.Output)
	})
	if cmd.Short == "" {
		cmd.Short = "Answer a request: the History card, the counterparty copy of a deal, or an adjudicator's copy (--request FILE --requester ID --output FILE)"
	}
	cmd.Flags().String(refereeAccountFlag, "", refereeAccountUsage)
	cmd.Flags().Bool(includeTrackingFlag, false, "On an adjudicator's copy: the person agrees that it may carry the tracking numbers its records hold, which can identify a person")
	// The core's words describe an evidence store, where the flag is optional; on a deal it is required
	// and names who gets the copy (dealRespond).
	cmd.Flags().Lookup("requester").Usage = "Who the copy, or the History card, is shared with (required): the requester's identity, as you authenticated it on the channel the request came over. Your record of the answer names it"
	// The help opens with the summary line, not blank lines.
	if strings.TrimSpace(cmd.Long) == "" {
		cmd.Long = cmd.Short
	}
	cmd.Long += `

A request for the History card names derivation standard_history/5 (your
x-deal-v1 deals, over the full_history subject), standard_history/6 (the same
deals, also counted by row kind, with returns and deliveries; SH §15),
standard_history/7 (as /6, with each dispute's ruling counted as provisional or
final as of the card's time; SH §16), standard_history/8 (as /7, with the
disputes received on your sales still unanswered as of the card's time and your
sales by the forum classes their agreements name; SH §17; needs status value
version 3) or standard_history/1 (which counts x-deal-v0 deals), and is answered with the card as a signed reply, as of your
newest checkpoint: a request pinned to an older one is refused with
coverage_unsatisfiable. Your declaration (deal standard-history declare)
decides who is answered. With a witness configured, the answer waits until every
configured witness has registered that checkpoint and the earlier ones: the refusal then says to ask again
after the next deal tick (the note in the output). The first answer at the
newest checkpoint is kept; while that checkpoint is the newest and your
declaration and policy are unchanged, every later request for it is answered
with the same card; after you change either, requests are refused with
coverage_unsatisfiable until the next deal tick.

A request with derivation history_card/2 (over the checkpoints or the
full_history subject) asks for a sample of your signed checkpoints, with their
receipts and proofs and no deal counts: the card your staple carries (deal
standard-history staple). It is answered with that card, as of the checkpoint
its coverage names, when your declaration answers History card requests;
otherwise it is held for you, as any other derivation is (deal held). A
request already held stays held after you change the declaration, until you
decline it (deal decline); a new request is answered.

An x-deal-v1 deal's adjudicator asks for the deal with derivation
deal_adjudicator_copy/1 (subject: the deal id as correlation). Its answer is
the whole: your deal book, the copy of the other side's book you hold, and
your book's stamps, in one file to send to the adjudicator, recorded in your
journal. There is no part-answer, and the private floor and the agent's claims
are never in it. --requester is the adjudicator's key id the agreement names;
a request from anyone else is refused. The request is the evidence request
draft's form, for example {"coverage":{"min_freshness":"<RFC 3339 time>"},
"derivation":"deal_adjudicator_copy/1","nonce":"<hex>","subject":
{"correlation":"<deal id>"}}; min_freshness is a bare time or size, and an
expected_pin cannot be met.`
	return cmd
}
