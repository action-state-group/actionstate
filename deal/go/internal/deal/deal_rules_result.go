// SPDX-License-Identifier: Apache-2.0

// `deal rules-result`: the owner's Evidence Result over one check's rules
// (evidencebook#1379).

package deal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/action-state-group/actionstate/deal/go/agentact"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/actionstate/internal/plugin/resultplugin"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/spf13/cobra"
)

const dealRulesResultLong = `Report one check's rules as an Evidence Result: for each rule of the pack that applies to the action, whether it was
met, on what the checker read at the time.

The Result is sealed on the deal's private rules book, which no copy of the deal carries and no verb shares. Running
the command again returns the Result already sealed.

With a Result, the answer lists each claim with the two records it cites, the input on the rules book and the
verdict in your journal, and counts the claims whose records do not both resolve: such a claim reads unsupported,
never met. A check whose rules were not evaluated, to which no rule applies,
or that kept no input has no Result, and the command says which; that is not an error.

--check takes the check_id that ` + "`deal check`" + ` printed.

For x-deal-v1 deals only.`

// The statuses `deal rules-result` reports.
const (
	rulesResultSealed   = "sealed"
	rulesResultExisting = "already_sealed"
	rulesResultNone     = "no_result"
)

// rulesReplayStarts is a test hook: the replay is about to run, with the deal
// store closed.
var rulesReplayStarts = func(*agentact.RulesReplay) {}

func dealRulesResultCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "rules-result", Short: "Report one check's rules as an Evidence Result, rule by rule", Long: dealRulesResultLong, Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		dealID, _ := c.Flags().GetString("deal")
		check, _ := c.Flags().GetString("check")
		if !dealIDPattern.MatchString(dealID) {
			return cli.InputError("--deal must be " + dealIDHint + ": deal- followed by 16 hex characters")
		}
		if check == "" {
			return cli.InputError("--check is required: the check_id `deal check` printed")
		}
		p, err := cli.Selected(c)
		if err != nil {
			return err
		}
		out, err := rulesResult(c.Context(), p, dealID, check)
		if err != nil {
			return err
		}
		out["deal_id"], out["check_id"] = dealID, check
		return cli.Output(c, out)
	}}
	cmd.Flags().String("deal", "", "The deal id")
	cmd.Flags().String("check", "", "The check's check_id")
	return cmd
}

// pendingRulesResult is what the replay needs, read from the deal store.
type pendingRulesResult struct {
	replay      agentact.RulesReplay
	inputRecord string
}

// rulesResult is the check's Result, sealed now or before, with how each of
// its claims' citations resolves.
func rulesResult(ctx context.Context, p cli.Profile, dealID, check string) (map[string]any, error) {
	out, err := sealedRulesCheck(ctx, p, dealID, check)
	if err != nil {
		return nil, err
	}
	return out, addRulesResolution(ctx, p, dealID, out)
}

// sealedRulesCheck reads the check, replays it with the store closed, so no
// check or payment waits on the replay, and seals the Result.
func sealedRulesCheck(ctx context.Context, p cli.Profile, dealID, check string) (map[string]any, error) {
	var pending *pendingRulesResult
	var out map[string]any
	err := withDealSession(ctx, p, dealID, func(s *dealSession) (err error) {
		out, pending, err = s.readRulesCheck(ctx, dealID, check)
		return err
	})
	if err != nil || pending == nil {
		return out, err
	}
	rulesReplayStarts(&pending.replay)
	result, contract, err := agentact.RulesResult(pending.replay)
	if errors.Is(err, agentact.ErrNoRuleApplies) {
		return noRulesResult("no rule of the pack applies to this action"), nil
	}
	if errors.Is(err, agentact.ErrUnsupportedInvocation) || errors.Is(err, agentact.ErrUnknownPack) || errors.Is(err, agentact.ErrReplayDiffers) {
		return nil, fmt.Errorf("%w: %v", cli.ErrConflict, err)
	}
	if err != nil {
		return nil, err
	}
	if err := checkRulesResult(result, contract); err != nil {
		return nil, err
	}
	err = withDealSession(ctx, p, dealID, func(s *dealSession) error {
		book, err := s.shelf.Open(ctx, dealRulesLogID(dealID))
		if err != nil {
			return err
		}
		// Another run may have sealed one while this one replayed.
		if out, err = existingRulesResult(ctx, book, pending.replay.VerdictDigest); err != nil || out != nil {
			return err
		}
		sealed, err := book.SealResultOnce(ctx, result, contract, []evidencebook.Link{{Type: evidencebook.Cites, Target: pending.inputRecord}})
		if err != nil {
			return bookError(err)
		}
		out = sealedRulesResult(rulesResultSealed, sealed)
		return nil
	})
	return out, err
}

func withDealSession(ctx context.Context, p cli.Profile, dealID string, fn func(*dealSession) error) (err error) {
	s, err := openDealFor(ctx, p, dealID)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, s.close()) }()
	return fn(s)
}

// readRulesCheck answers from the store alone (a Result already sealed, or
// none to make), or returns what the replay needs, each record verified and
// held to the deal.
func (s *dealSession) readRulesCheck(ctx context.Context, dealID, check string) (map[string]any, *pendingRulesResult, error) {
	if v1, err := s.isV1Deal(ctx, dealID); err != nil {
		return nil, nil, err
	} else if !v1 {
		return nil, nil, cli.InputError("deal " + dealID + " is not an x-deal-v1 deal of this profile: `deal rules-result` is for x-deal-v1 deals")
	}
	events, err := s.v1StoredEvents(ctx, dealID)
	if err != nil {
		return nil, nil, err
	}
	i := slices.IndexFunc(events, func(se sealedEvent) bool { return se.CapsuleID == check && se.Event.Kind == "check" })
	if i < 0 {
		return nil, nil, cli.InputError("deal " + dealID + " has no check " + check)
	}
	verdict := events[i].Digest

	books, err := s.shelf.Books(ctx)
	if err != nil {
		return nil, nil, err
	}
	var book *evidencebook.Book
	if slices.Contains(books, dealRulesLogID(dealID)) {
		if book, err = s.shelf.Open(ctx, dealRulesLogID(dealID)); err != nil {
			return nil, nil, err
		}
		// Looked for by the verdict's digest, before the verdict is read, so
		// a Result already sealed is returned whatever became of the verdict.
		if out, err := existingRulesResult(ctx, book, verdict); err != nil || out != nil {
			return out, nil, err
		}
	}

	record, at, err := s.verdictOf(ctx, dealID, verdict)
	if err != nil {
		return nil, nil, err
	}
	body, ok := record.Body.(*xdealv1.VerdictBody)
	if !ok {
		return nil, nil, fmt.Errorf("%w: record %s is not a verdict", cli.ErrConflict, verdict)
	}
	switch {
	case body.Rules == nil || body.Rules.Status != "evaluated":
		return noRulesResult("the rules were not evaluated at this check"), nil, nil
	case body.RulesInput == "":
		return noRulesResult("this check kept no copy of what the rules checker read, so it cannot be run again"), nil, nil
	}
	missing := fmt.Errorf("%w: deal %s's rules book does not hold the input this check's verdict names", cli.ErrConflict, dealID)
	if book == nil {
		return nil, nil, missing
	}
	input, err := book.Get(ctx, body.RulesInput)
	if errors.Is(err, evidencebook.ErrNotFound) {
		return nil, nil, missing
	}
	if err != nil {
		return nil, nil, err
	}
	if input.Header.RecordType != agentact.RulesInputRecordType || len(input.Header.PayloadCommitments) != 1 {
		return nil, nil, missing
	}
	payload, err := book.ResolvePayload(ctx, input.RecordID, input.Header.PayloadCommitments[0])
	if err != nil {
		return nil, nil, err
	}
	in, err := agentact.DecodeRulesInput(payload)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %v", cli.ErrConflict, err)
	}
	if in.DealID != dealID {
		return nil, nil, fmt.Errorf("%w: the input this check's verdict names is of another deal", cli.ErrConflict)
	}
	// The sealed findings, as the record holds them.
	raw, err := json.Marshal(body.Rules.Findings)
	if err != nil {
		return nil, nil, err
	}
	replay := agentact.RulesReplay{Input: in, InputRecordID: input.RecordID, VerdictDigest: verdict, GeneratedAt: at}
	if err := json.Unmarshal(raw, &replay.Findings); err != nil {
		return nil, nil, err
	}
	replay.RulesetID, replay.DefinitionDigest = body.Rules.RulesetID, body.Rules.DefinitionDigest
	return nil, &pendingRulesResult{replay: replay, inputRecord: input.RecordID}, nil
}

// verdictOf is the journal's record with that digest, of the deal, and when
// the journal committed it.
func (s *dealSession) verdictOf(ctx context.Context, dealID, digest string) (xdealv1.Record, time.Time, error) {
	journal, records, err := s.journalRecords(ctx)
	if err != nil {
		return xdealv1.Record{}, time.Time{}, err
	}
	for _, r := range records {
		if !slices.Contains(r.Header.PayloadCommitments, digest) {
			continue
		}
		payload, err := journal.ResolvePayload(ctx, r.RecordID, digest)
		if err != nil {
			return xdealv1.Record{}, time.Time{}, err
		}
		record, err := xdealv1.Decode(payload)
		if err == nil {
			err = xdealv1.Check(record)
		}
		if err != nil {
			return xdealv1.Record{}, time.Time{}, fmt.Errorf("%w: the verdict %s does not read: %v", cli.ErrConflict, digest, err)
		}
		if record.Block.DealID != dealID {
			return xdealv1.Record{}, time.Time{}, fmt.Errorf("%w: the verdict %s is of another deal", cli.ErrConflict, digest)
		}
		at, err := time.Parse(time.RFC3339Nano, r.Header.CommittedAt)
		return record, at, err
	}
	return xdealv1.Record{}, time.Time{}, fmt.Errorf("%w: the journal does not hold the verdict %s", cli.ErrConflict, digest)
}

// resultOfVerdict reports whether the record is a Result of that verdict: an
// Evidence Result that passes the check, with a claim whose evidence is the
// verdict and the input record of this book the Result links to.
func resultOfVerdict(ctx context.Context, book *evidencebook.Book, r evidencebook.Record, verdict string) (bool, error) {
	inputs := map[string]bool{}
	for _, l := range r.Header.Links {
		if l.Type != evidencebook.Cites {
			continue
		}
		in, err := book.Get(ctx, l.Target)
		if errors.Is(err, evidencebook.ErrNotFound) {
			continue
		}
		if err != nil {
			return false, err
		}
		inputs[l.Target] = in.Header.RecordType == agentact.RulesInputRecordType
	}
	var doc struct {
		Claims []struct {
			Evidence []struct {
				Digest string `json:"digest"`
			} `json:"evidence"`
		} `json:"claims"`
	}
	if err := json.Unmarshal(r.Header.Statement, &doc); err != nil {
		return false, nil
	}
	for _, claim := range doc.Claims {
		var ofVerdict, ofInput bool
		for _, e := range claim.Evidence {
			ofVerdict = ofVerdict || e.Digest == verdict
			ofInput = ofInput || inputs[e.Digest]
		}
		if ofVerdict && ofInput {
			return checkRulesResult(r.Header.Statement, r.Header.SubjectRef) == nil, nil
		}
	}
	return false, nil
}

// checkRulesResult is the Result gate over the document, its numbers as
// written: the coverage counts compare exactly.
func checkRulesResult(result []byte, contract string) error {
	var doc map[string]any
	dec := json.NewDecoder(bytes.NewReader(result))
	dec.UseNumber()
	if err := dec.Decode(&doc); err != nil {
		return err
	}
	_, err := resultplugin.CheckResult(doc, contract, nil)
	return err
}

// existingRulesResult is the Result of the verdict already on the rules book,
// with a checkpoint cut if none covers it, or nil.
func existingRulesResult(ctx context.Context, book *evidencebook.Book, verdict string) (map[string]any, error) {
	results, err := book.QueryCommitted(ctx, evidencebook.Filter{RecordType: evidencebook.RecordTypeEvidenceResult})
	if err != nil {
		return nil, err
	}
	for _, r := range results {
		if ok, err := resultOfVerdict(ctx, book, r, verdict); err != nil {
			return nil, err
		} else if !ok {
			continue
		}
		sealed, err := book.SealResultOnce(ctx, r.Header.Statement, r.Header.SubjectRef, r.Header.Links)
		if err != nil {
			return nil, bookError(err)
		}
		return sealedRulesResult(rulesResultExisting, sealed), nil
	}
	return nil, nil
}

func sealedRulesResult(status string, record evidencebook.Record) map[string]any {
	return map[string]any{"status": status, "log_id": record.Header.BookID, "record_id": record.RecordID, "contract_ref": record.Header.SubjectRef,
		"result": json.RawMessage(record.Header.Statement)}
}

func noRulesResult(why string) map[string]any {
	return map[string]any{"status": rulesResultNone, "reason": why}
}
