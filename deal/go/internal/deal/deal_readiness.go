// SPDX-License-Identifier: Apache-2.0

package deal

// `deal report --deal ID --dispute-readiness REASON` (actionstate#3420): does this deal's
// record hold what the card rules ask for in one kind of dispute? The dispute
// readiness pack this binary carries answers from the report's own snapshot of
// your book. Nothing is written, sealed or sent. It prints lines a person reads,
// or with --json the same rows as one object, as `deal list` does.

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/actionstate/deal/go/readiness"
)

const readinessFlag = "dispute-readiness"

// readinessPack is the pack that answers; a test replaces it. No flag does, so
// nobody can put weaker rules in its place.
var readinessPack = readiness.Embedded

// readinessReasons are the kinds of dispute the pack covers, by the rules' code,
// the short name a seller would use and what each one says happened.
var readinessReasons = []struct{ code, name, words string }{
	{"10.4", "fraud", "the cardholder says they did not make the payment (card not present)"},
	{"13.1", "not-received", "the buyer says it never came"},
	{"13.3", "not-as-described", "the buyer says it is not what was described"},
	{"13.6", "credit-not-processed", "the buyer says a refund they are owed was not paid"},
	{"13.7", "cancelled", "the buyer says they cancelled and were still charged"},
}

// readinessNote is said once with every answer.
const readinessNote = "The bank decides a dispute. This only checks which records your file holds."

// readinessReadyNote is said under "ready".
const readinessReadyNote = "Your file holds every record this rule asks from your side. Nothing more is claimed."

// readinessLimits are what a reason's answer does not cover, said with it.
var readinessLimits = map[string]string{"13.3": "This version covers goods only under 13.3.",
	"13.6": "This pack does not take an accepted cancel request as proof that a credit is due; the bank may."}

func addReadinessFlag(cmd *cobra.Command) {
	cmd.Flags().String(readinessFlag, "", "Which records an x-deal-v1 deal's file holds of what the card rules ask in one kind of dispute: `REASON` is a code or a word ("+readinessNames()+"). Writes nothing")
	cmd.Flags().Bool("json", false, "With --dispute-readiness: the same rows as one JSON object, instead of lines")
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		if strings.Contains(err.Error(), "needs an argument: --"+readinessFlag) {
			return cli.InputError("--dispute-readiness needs the reason of the dispute: " + readinessList())
		}
		return cli.InputError(err.Error())
	})
}

func readinessNames() string {
	var names []string
	for _, r := range readinessReasons {
		names = append(names, r.code+" "+r.name)
	}
	return strings.Join(names, ", ")
}

func readinessList() string {
	var lines []string
	for _, r := range readinessReasons {
		lines = append(lines, r.code+" or "+r.name+": "+r.words)
	}
	return strings.Join(lines, "; ")
}

func readinessReason(given string) (code, words string, err error) {
	given = strings.ToLower(strings.TrimSpace(given))
	for _, r := range readinessReasons {
		if given == r.code || given == r.name {
			return r.code, r.words, nil
		}
	}
	return "", "", cli.InputError("--dispute-readiness takes the reason of the dispute: " + readinessList())
}

// readinessRefused are the report flags that write, share or draw something.
var readinessRefused = []string{"out", "bundle", "html", "share", "to", "email", "withheld", "judged", "judged-pack",
	"from-bundle", "directory", includeAgentClaimsFlag, includeTrackingFlag, shopAddressToldFlag, refereeAccountFlag, includeUnauthorizedFlag, "terms-pack", "ruling", "binding", "revocation", "guest-run", "witness-directory"}

func runReadiness(c *cobra.Command) (err error) {
	given, _ := c.Flags().GetString(readinessFlag)
	code, words, err := readinessReason(given)
	if err != nil {
		return err
	}
	if i := slices.IndexFunc(readinessRefused, c.Flags().Changed); i >= 0 {
		return cli.InputError("--dispute-readiness only reads: it does not take --" + readinessRefused[i])
	}
	if v1, err := v1DealOfFlag(c); err != nil {
		return err
	} else if !v1 {
		return cli.InputError("--dispute-readiness reads an x-deal-v1 deal; --deal names none of this profile")
	}
	p, err := cli.Selected(c)
	if err != nil {
		return err
	}
	dealID, _ := c.Flags().GetString("deal")
	ctx := c.Context()
	s, err := openDealReadFor(ctx, p, dealID)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, s.close()) }()
	defer func() { err = s.ownRecordStop(ctx, dealID, err) }()
	d, err := s.v1DealOf(ctx, dealID)
	if err != nil {
		return err
	}
	if d == nil {
		return cli.InputError("unknown deal: " + dealID)
	}
	if d.OwnAgreementID == "" {
		return cli.InputError("deal " + dealID + " has no agreement of yours recorded yet, so there is nothing to check: your deal book opens at your agreement (`deal agree`)")
	}
	if err := s.recordsAsSealed(ctx, d); err != nil {
		return err
	}
	nonce := make([]byte, 32)
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	prov := s.statusProvider()
	// A report's own copy carries only the records its rows rest on, and the
	// question here is what you hold: the full book is every record of yours
	// and every one of the other side's you have. Only its book is used, in
	// this process; no copy for a referee is made.
	snap, err := prov.ReportSnapshot(ctx, d.OwnLogID, xdealv1.ReportCopy{Audience: dealprofile.AudienceAdjudicator, Full: true,
		Referee: "readiness", Nonce: hex.EncodeToString(nonce), AsOf: cli.Clock().UTC().Truncate(time.Second).Format("2006-01-02T15:04:05Z")})
	if err != nil {
		failed := s.reportError(ctx, d, p, err)
		if !notCheckpointed(err) {
			return failed
		}
		// The same wait, in the same words, as the report's.
		if err := cli.Output(c, cli.Speak(map[string]any{"deal_id": dealID, "error": cli.SafeError(failed)}, p, func(w cli.Wording) cli.Narration {
			return cli.Narration{Voice: cli.VoiceError, Hold: true, Say: w.Line(notCheckpointedSay(p), nil)}
		})); err != nil {
			return errors.Join(failed, err)
		}
		return cli.HintActions(errReportNotYet{}, cli.SafeError(failed), "deal report")
	}
	book := snap.Book
	// The agreed offer's terms name the rows the facts are read against; a
	// referee's copy leaves the offer out.
	if book.Offer, err = s.sentOfferPair(ctx, d.OfferDigest); err != nil {
		return err
	}
	facts, err := readiness.FromBook(book)
	if err != nil {
		return err
	}
	pack, err := readinessPack()
	if err != nil {
		return err
	}
	side := "cardholder"
	if agreementRole(snap.Book.Agreement) == xdealv1.RoleSeller {
		side = "merchant"
	}
	answer := readiness.Evaluate(pack, facts, code, side)
	for i := range answer.Rows {
		answer.Rows[i].Get = withDealID(answer.Rows[i].Get, dealID)
	}
	if asJSON, _ := c.Flags().GetBool("json"); asJSON {
		return cli.Output(c, map[string]any{"deal_id": dealID, "dispute_readiness": answer,
			"lines": readinessLines(answer, words)})
	}
	_, err = fmt.Fprintln(c.OutOrStdout(), strings.Join(readinessLines(answer, words), "\n"))
	return err
}

var readinessStates = map[string]string{
	readiness.Ready: "ready", readiness.Missing: "missing", readiness.NotEvaluable: "not evaluable",
	readiness.DoesNotApply: "does not apply to this payment",
}

// readinessLines is the answer in plain words: the rulebook, the headline, what
// the check is and is not, then one line a row. Rows that name an answer are
// alternatives by that name.
func readinessLines(a readiness.Answer, words string) []string {
	you := "you are the buyer (the rules say cardholder)"
	if a.Side == "merchant" {
		you = "you are the seller (the rules say merchant)"
	}
	head := a.Reason + " (" + words + "), " + you + ": " + readinessStates[a.State]
	if a.Say != "" {
		head += " (" + a.Say + ")"
	}
	lines := []string{"Rules: " + a.Edition, head}
	if a.State == readiness.Ready {
		lines = append(lines, readinessReadyNote)
	}
	lines = append(lines, readinessNote)
	if limit := readinessLimits[a.Reason]; limit != "" {
		lines = append(lines, limit)
	}
	answers := map[string]bool{}
	for _, r := range a.Rows {
		if r.Answer != "" {
			answers[r.Answer] = true
		}
	}
	for _, r := range a.Rows {
		line := "rule " + r.Rule + ", " + lowerFirst(r.Statement) + ": "
		ask := ". Get: "
		switch r.Verdict {
		case readiness.Met:
			line += "in your file"
		case readiness.NotMet:
			line += "missing"
		default:
			line += "not evaluable"
			ask = ". Keep outside the record: "
		}
		switch {
		case r.Say == "":
		case r.Verdict == readiness.Met:
			// Whose record it is.
			sep := ", "
			if r.Named {
				sep = ": "
			}
			line += sep + r.Say + "."
		default:
			line += " (" + r.Say + ")"
		}
		if r.Get != "" {
			line += ask + lowerFirst(r.Get)
		}
		if r.Answer != "" && len(answers) > 1 {
			line = "[any one answer is enough: " + r.Answer + "] " + line
		}
		lines = append(lines, line)
	}
	return lines
}

// withDealID is get with this deal named in the commands that require one, so a
// command it prints runs as printed once its own placeholders are filled.
func withDealID(get, id string) string {
	for _, verb := range []string{"statement --", "perform --act", "perform --carrier"} {
		name, rest, _ := strings.Cut(verb, " ")
		get = strings.ReplaceAll(get, "`capsulectl deal "+verb, "`capsulectl deal "+name+" --deal "+id+" "+rest)
	}
	return get
}

// lowerFirst is s going on a sentence: the pack's statements and gets start
// with a capital of their own.
func lowerFirst(s string) string {
	first, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToLower(first)) + s[size:]
}
