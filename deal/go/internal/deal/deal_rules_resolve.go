// SPDX-License-Identifier: Apache-2.0

// The owner's reading of a rules Result (evidencebook#1380): each claim cites
// the input record on the deal's rules book and the verdict in the owner's
// journal, and counts as supported only when both resolve. It seals nothing
// and reads no other book.

package deal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/action-state-group/actionstate/deal/go/agentact"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/action-state-group/capsule-evidence/go/artifact"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// claimUnsupported is the verdict a claim reads when a record it cites does
// not resolve, whatever the Result says.
const claimUnsupported = "unsupported"

// The two records a rules claim cites, in the order the producer cites them.
const (
	citedRulesInput = "rules_input"
	citedVerdict    = "verdict"
)

// rulesResolveStarts is a test hook: the cited records have been read and the
// deal store is closed.
var rulesResolveStarts = func() {}

type resolvedClaim struct {
	RequirementRef string          `json:"requirement_ref"`
	Verdict        string          `json:"verdict"`
	Supported      bool            `json:"supported"`
	Evidence       []citedEvidence `json:"evidence"`
}

type citedEvidence struct {
	Record   string `json:"record"`
	Digest   string `json:"digest"`
	Resolved bool   `json:"resolved"`
	Reason   string `json:"reason,omitempty"`
}

type rulesClaim struct {
	RequirementRef string `json:"requirement_ref"`
	Verdict        string `json:"verdict"`
	Evidence       []struct {
		Digest string `json:"digest"`
	} `json:"evidence"`
}

// citedRecords is what the store holds for the cited digests: the payload
// bytes of each that was read, or why it was not.
type citedRecords struct {
	inputs, verdicts map[string]citedPayload
}

type citedPayload struct {
	payload []byte
	why     string
}

// addRulesResolution adds to a rules-result answer that carries a Result how
// each claim's citations resolve, and how many claims are unsupported.
func addRulesResolution(ctx context.Context, p cli.Profile, dealID string, out map[string]any) error {
	statement, ok := out["result"].(json.RawMessage)
	if !ok {
		return nil
	}
	var result struct {
		Claims []rulesClaim `json:"claims"`
	}
	if err := json.Unmarshal(statement, &result); err != nil {
		return fmt.Errorf("%w: the Result does not read: %v", cli.ErrConflict, err)
	}
	cited, err := readCitedRecords(ctx, p, dealID, result.Claims)
	if err != nil {
		return err
	}
	rulesResolveStarts()
	claims := make([]resolvedClaim, 0, len(result.Claims))
	unsupported := 0
	// The producer's claims all cite one pair, which is held to once.
	held := map[[2]string][]citedEvidence{}
	for _, c := range result.Claims {
		resolved := cited.resolve(dealID, c, held)
		if !resolved.Supported {
			unsupported++
		}
		claims = append(claims, resolved)
	}
	out["claims"], out["unsupported"] = claims, unsupported
	return nil
}

// resolve holds one claim to the two records it cites.
func (r citedRecords) resolve(dealID string, c rulesClaim, held map[[2]string][]citedEvidence) resolvedClaim {
	out := resolvedClaim{RequirementRef: c.RequirementRef, Verdict: claimUnsupported, Evidence: []citedEvidence{}}
	if len(c.Evidence) != 2 {
		for _, e := range c.Evidence {
			out.Evidence = append(out.Evidence, citedEvidence{Digest: e.Digest, Reason: "a rules claim cites its input record and its verdict, and nothing else"})
		}
		return out
	}
	pair := [2]string{c.Evidence[0].Digest, c.Evidence[1].Digest}
	evidence, ok := held[pair]
	if !ok {
		input := citedEvidence{Record: citedRulesInput, Digest: pair[0], Reason: r.checkInput(dealID, pair[0])}
		verdict := citedEvidence{Record: citedVerdict, Digest: pair[1], Reason: r.checkVerdict(dealID, pair[1], pair[0])}
		input.Resolved, verdict.Resolved = input.Reason == "", verdict.Reason == ""
		evidence = []citedEvidence{input, verdict}
		held[pair] = evidence
	}
	out.Evidence = evidence
	if evidence[0].Resolved && evidence[1].Resolved {
		out.Supported, out.Verdict = true, c.Verdict
	}
	return out
}

// checkInput is why the cited input record does not count, or "".
func (r citedRecords) checkInput(dealID, id string) string {
	read := r.inputs[id]
	if read.why != "" {
		return read.why
	}
	in, err := agentact.DecodeRulesInput(read.payload)
	if err != nil {
		return err.Error()
	}
	if in.DealID != dealID {
		return "the input record is of another deal"
	}
	return ""
}

// checkVerdict is why the cited verdict does not count, or "".
func (r citedRecords) checkVerdict(dealID, digest, inputID string) string {
	read := r.verdicts[digest]
	if read.why != "" {
		return read.why
	}
	record, err := xdealv1.Decode(read.payload)
	if err == nil {
		err = xdealv1.Check(record)
	}
	if err != nil {
		return "the cited record does not read: " + err.Error()
	}
	body, ok := record.Body.(*xdealv1.VerdictBody)
	switch {
	case !ok:
		return "the cited record is not a verdict"
	case record.Block.DealID != dealID:
		return "the verdict is of another deal"
	case body.RulesInput != inputID:
		return "the verdict's rules_input does not name the input record this claim cites"
	}
	return ""
}

// unresolved says why a read error leaves a cited record unresolved: it is
// absent, withheld or deleted, or what is stored does not verify. Any other
// error is the read's own failure, and the command's.
func unresolved(err error) (string, bool) {
	var gone *evidencebook.UnavailableError
	if errors.As(err, &gone) || errors.Is(err, evidencebook.ErrNotFound) || errors.Is(err, evidencebook.ErrCorrupt) || errors.Is(err, artifact.ErrCorrupt) {
		return err.Error(), true
	}
	return "", false
}

// readCitedRecords reads what the claims cite and closes the store, so no
// check or payment waits while the citations are held to it.
func readCitedRecords(ctx context.Context, p cli.Profile, dealID string, claims []rulesClaim) (out citedRecords, err error) {
	out = citedRecords{inputs: map[string]citedPayload{}, verdicts: map[string]citedPayload{}}
	for _, c := range claims {
		if len(c.Evidence) == 2 {
			out.inputs[c.Evidence[0].Digest] = citedPayload{why: "the deal's rules book does not hold this input record"}
			out.verdicts[c.Evidence[1].Digest] = citedPayload{why: "the journal does not hold this record"}
		}
	}
	s, err := openDealReadFor(ctx, p, dealID)
	if err != nil {
		return out, err
	}
	defer func() { err = errors.Join(err, s.close()) }()
	if err := s.readCitedInputs(ctx, dealID, out.inputs); err != nil {
		return out, err
	}
	return out, s.readCitedVerdicts(ctx, out.verdicts)
}

func (s *dealSession) readCitedInputs(ctx context.Context, dealID string, inputs map[string]citedPayload) error {
	books, err := s.shelf.Books(ctx)
	if err != nil || !slices.Contains(books, dealRulesLogID(dealID)) {
		return err
	}
	// Opening the book verifies each of its records against its log.
	book, err := s.shelf.Open(ctx, dealRulesLogID(dealID))
	if err != nil {
		return allUnresolved(inputs, err)
	}
	for id := range inputs {
		record, err := book.Get(ctx, id)
		if err == nil && (record.Header.RecordType != agentact.RulesInputRecordType || len(record.Header.PayloadCommitments) != 1) {
			inputs[id] = citedPayload{why: "the cited record is not a rules input"}
			continue
		}
		var payload []byte
		if err == nil {
			payload, err = book.ResolvePayload(ctx, id, record.Header.PayloadCommitments[0])
		}
		if err != nil {
			why, ok := unresolved(err)
			if !ok {
				return err
			}
			inputs[id] = citedPayload{why: why}
			continue
		}
		inputs[id] = citedPayload{payload: payload}
	}
	return nil
}

func (s *dealSession) readCitedVerdicts(ctx context.Context, verdicts map[string]citedPayload) error {
	// Never JournalView, which creates a journal that is not there. Opening
	// it verifies each of its records against its log.
	journal, err := s.shelf.ExistingJournalView(ctx)
	if err != nil {
		return allUnresolved(verdicts, err)
	}
	if journal == nil {
		return nil
	}
	records, err := journal.Query(ctx, evidencebook.Filter{})
	if err != nil {
		return err
	}
	for _, r := range records {
		for _, digest := range r.Header.PayloadCommitments {
			if _, cited := verdicts[digest]; !cited {
				continue
			}
			payload, err := journal.ResolvePayload(ctx, r.RecordID, digest)
			if err != nil {
				why, ok := unresolved(err)
				if !ok {
					return err
				}
				verdicts[digest] = citedPayload{why: why}
				continue
			}
			verdicts[digest] = citedPayload{payload: payload}
		}
	}
	return nil
}

// allUnresolved marks every cited record of a book that does not open.
func allUnresolved(cited map[string]citedPayload, err error) error {
	why, ok := unresolved(err)
	if !ok {
		return err
	}
	for digest := range cited {
		cited[digest] = citedPayload{why: why}
	}
	return nil
}
