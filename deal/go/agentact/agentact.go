// SPDX-License-Identifier: Apache-2.0

// Package agentact records the acts of a book owner's own agent in an
// evidence book and evaluates a capsule-engine rules pack over them, sealing
// the outcome as an Evidence Result: the book's front door (docs/GUIDE.md,
// "Start here"). It is the one place the engine meets a book, so the root
// package evidencebook imports neither capsule-engine nor any deal profile
// (evidencebook#1282).
//
// The book itself does not know the agent_act record type: RecordAct is the
// writer that refuses an act the engine cannot read, and EvaluatePack refuses
// a book holding one (an act appended through Book.Append directly) with
// evidencebook.ErrInvalid naming its record.
package agentact

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/action-state-group/actionstate/engine/go/guard"
	"github.com/action-state-group/actionstate/engine/go/pack"
	"github.com/action-state-group/agent-action-capsule/go/evidencerequest"
	"github.com/action-state-group/agent-action-capsule/go/evidenceresult"

	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// RecordType is the record type of an act of the book owner's own agent,
// sealed by RecordAct. Its statement is the act in capsule-engine's action
// form, the JSON `capsule-engine check --action` reads.
const RecordType = "agent_act"

// RecordAct seals act, one act of the book owner's agent, as the next
// record of the book. act is capsule-engine's action form (guard.Action:
// verb, operator, developer, timestamp, and the fields a pack's rules read,
// such as amount_minor, currency and target); it is refused unless
// guard.DecodeAction reads it. The record carries the act, in its canonical
// form, as its statement, so a bundle that discloses the record discloses
// every member of the act. The record is a producer claim: the book owner's
// own word, which no one else has checked.
//
// RecordAct refuses an act the engine does not read, with
// evidencebook.ErrInvalid, and appends nothing. The book does not check the
// type itself (evidencebook#1282): an agent_act appended through Book.Append
// directly is the caller's, and EvaluatePack refuses a book holding one it
// cannot read.
func RecordAct(ctx context.Context, b *evidencebook.Book, act json.RawMessage) (evidencebook.Record, error) {
	// The engine reads the canonical form, the bytes the book seals and
	// EvaluatePack reads back, so that is the form checked. The engine's
	// decoder matches member names to its action's fields without regard to
	// case, and the action has no nested struct, so only top-level names fold:
	// with no two of them differing only in case, each field is read from one
	// member whatever the order, and the act means as written what it means as
	// sealed.
	decoded, err := evidencerequest.DecodeJSON(act)
	if err != nil {
		return evidencebook.Record{}, fmt.Errorf("%w: the act is not JSON: %v", evidencebook.ErrInvalid, err)
	}
	if object, ok := decoded.(map[string]any); ok {
		names := slices.Sorted(maps.Keys(object))
		for i, name := range names {
			for _, other := range names[i+1:] {
				if strings.EqualFold(name, other) {
					return evidencebook.Record{}, fmt.Errorf("%w: the act's members %q and %q differ only in case", evidencebook.ErrInvalid, name, other)
				}
			}
		}
	}
	canonical, err := evidencerequest.EncodeJCS(decoded)
	if err != nil {
		return evidencebook.Record{}, fmt.Errorf("%w: the act has no canonical form: %v", evidencebook.ErrInvalid, err)
	}
	if _, err := guard.DecodeAction(bytes.NewReader(canonical)); err != nil {
		return evidencebook.Record{}, fmt.Errorf("%w: the act is not in capsule-engine's action form: %v", evidencebook.ErrInvalid, err)
	}
	return b.Append(ctx, evidencebook.Entry{RecordType: RecordType, EpistemicType: evidencebook.ProducerClaim, Statement: canonical})
}

// Options selects how EvaluatePack bundles the Result. Bundle names the
// anchor and witnesses as for Book.Bundle; Root, Payloads and the
// contract-report extension are the report's own.
type Options struct {
	Bundle evidencebook.BundleRequest
}

// EvaluatePack runs p, a capsule-engine rules pack, over every act
// RecordAct sealed in this book, in log order, each act against the acts
// before it, and seals the outcome in the book as an Evidence Result v0 the
// book signs.
// It returns the sealed Result and the one Evidence Bundle rooted at it, with
// every payload and the contract-report/v1 extension, which report.Build
// renders.
//
// The rules are capsule-engine's: this package decides nothing itself. Each
// act's per-rule verdicts (guard.Engine.Report) become claims as AAC
// spec/evidence-result-v0.md §1 to §4 give them: one claim per rule and act,
// whose evidence is the act's record; a rule that passed is met and one
// that failed is not_met, both SATISFIED; a rule the engine could not
// evaluate is not_evaluable with sufficiency INSUFFICIENT; a rule that does
// not apply to the act has no claim and counts in
// aggregate.coverage.excluded_not_applicable. Nothing rolls a rule up to
// one verdict. Every claim is tier recomputed and grade self-attested.
// contract_ref is the pack's id with its last "/" read as "@" (a pack
// "acme/rules/1.2.0" reports "acme/rules@1.2.0"), and generated_at is the
// last act's committed time, so calls over the same acts seal one Result.
// Rows the engine reports that are no rule of the pack (its reference check,
// its reading of the pack's action semantics) are left out.
//
// The bundle carries every act of the book in full, every member of each,
// so share it, or a page built from it, only with someone who may see all
// of them.
//
// A book with no acts, a pack whose id has no version, acts to which no
// rule of the pack applies (so there is no claim to report), and a book
// holding an agent_act record the engine cannot read (one appended through
// Book.Append directly, which does not check the type) are refused with
// evidencebook.ErrInvalid, the last naming the record; nothing is sealed.
// The acts are those the book holds when EvaluatePack reads them, a record
// an earlier failed append left pending included; an act appended while it
// runs is a later act, which the Result does not cite and the next
// EvaluatePack reads.
func EvaluatePack(ctx context.Context, b *evidencebook.Book, p pack.Pack, opts Options) (evidencebook.Report, error) {
	contract, err := packContractRef(p.ID)
	if err != nil {
		return evidencebook.Report{}, err
	}
	// A record a failed append left pending is committed in the same step
	// as the read, so an act it holds is read, and refused if unreadable,
	// before anything is sealed.
	acts, err := b.QueryCommitted(ctx, evidencebook.Filter{RecordType: RecordType})
	if err != nil {
		return evidencebook.Report{}, err
	}
	if len(acts) == 0 {
		return evidencebook.Report{}, fmt.Errorf("%w: the book holds no act sealed by RecordAct, so there is nothing to evaluate", evidencebook.ErrInvalid)
	}
	engine, err := guard.NewEngine(p)
	if err != nil {
		return evidencebook.Report{}, fmt.Errorf("%w: the rules pack %s: %v", evidencebook.ErrInvalid, p.ID, err)
	}
	rules := make(map[string]bool, len(p.Rules))
	for _, rule := range p.Rules {
		rules[rule.ID] = true
	}
	result, err := evaluateActs(engine, rules, contract, acts)
	if err != nil {
		return evidencebook.Report{}, err
	}
	doc, err := evidenceresult.Decode(result)
	if err == nil {
		_, err = evidenceresult.Check(doc, nil)
	}
	if err != nil {
		// The projection is this package's; a Result it builds that the
		// gate refuses is a bug here, never the caller's input.
		return evidencebook.Report{}, fmt.Errorf("agentact: the Result over the acts is not a valid Evidence Result v0: %w", err)
	}
	links := make([]evidencebook.Link, len(acts))
	for i, act := range acts {
		links[i] = evidencebook.Link{Type: evidencebook.Cites, Target: act.RecordID}
	}
	sealed, err := b.SealResultOnce(ctx, result, contract, links)
	if err != nil {
		return evidencebook.Report{Result: sealed}, err
	}
	request := opts.Bundle
	request.Root, request.Payloads = sealed.RecordID, evidencebook.PayloadsAll
	request.Extensions = make(map[string]json.RawMessage, len(opts.Bundle.Extensions)+1)
	for kind, block := range opts.Bundle.Extensions {
		request.Extensions[kind] = block
	}
	request.Extensions[evidencebook.ExtensionContractReport] = json.RawMessage(`{}`)
	bundle, err := b.Bundle(ctx, request)
	if err != nil {
		return evidencebook.Report{Result: sealed}, err
	}
	return evidencebook.Report{Result: sealed, Bundle: bundle}, nil
}

// packContractRef is a pack id in Evidence Result's <contract_id>@<version>
// spelling: its last "/" becomes "@". The pack keeps its one identity, and
// this is derived from it, never chosen here.
func packContractRef(id string) (string, error) {
	i := strings.LastIndex(id, "/")
	if i <= 0 || i == len(id)-1 || strings.ContainsAny(id, "@ \t\r\n") {
		return "", fmt.Errorf("%w: the rules pack id %q is not <id>/<version>, so a Result cannot name its contract", evidencebook.ErrInvalid, id)
	}
	return id[:i] + "@" + id[i+1:], nil
}

// The Evidence Result v0 document EvaluatePack seals. Field order is the
// struct order; every list is present, empty or not.
type actResult struct {
	ResultVersion string       `json:"result_version"`
	GeneratedAt   string       `json:"generated_at"`
	Claims        []actClaim   `json:"claims"`
	Aggregate     actAggregate `json:"aggregate"`
}

type actDigest struct {
	DigestAlg string `json:"digest_alg"`
	Digest    string `json:"digest"`
}

type actCarrier struct {
	Kind     string      `json:"kind"`
	Status   string      `json:"status"`
	Evidence []actDigest `json:"evidence"`
}

type actClaim struct {
	ID             string      `json:"id"`
	ContractRef    string      `json:"contract_ref"`
	RequirementRef string      `json:"requirement_ref"`
	Tier           string      `json:"tier"`
	Grade          string      `json:"grade"`
	Sufficiency    string      `json:"sufficiency"`
	Verdict        string      `json:"verdict"`
	Evidence       []actDigest `json:"evidence"`
	Proofs         []actDigest `json:"proofs"`
	Presentation   actCarrier  `json:"presentation"`
}

type actAggregate struct {
	Coverage struct {
		EvaluatedPopulation   int `json:"evaluated_population"`
		ExcludedNotApplicable int `json:"excluded_not_applicable"`
		UnknownCount          int `json:"unknown_count"`
		// RequirementsCovered is RulesResult's alone; EvaluatePack omits it.
		RequirementsCovered []requirementRef `json:"requirements_covered,omitempty"`
	} `json:"coverage"`
	Buckets struct {
		Met          []string `json:"met"`
		NotMet       []string `json:"not_met"`
		NotEvaluable []string `json:"not_evaluable"`
	} `json:"buckets"`
}

// rulesEngine is the part of capsule-engine's guard.Engine evaluateActs
// uses.
type rulesEngine interface {
	Check(guard.Action, guard.History) (guard.Decision, error)
	Report(guard.Action, guard.Decision) guard.CheckReport
}

// evaluateActs checks each act against the ones before it and projects the
// verdicts of the pack's own rules (rules, by id) into the Result document.
// The engine's report also carries rows that are no rule of the pack, such
// as its reference check and its reading of the pack's action semantics;
// they are no requirement of the pack's contract, so they are neither
// claims nor exclusions.
func evaluateActs(engine rulesEngine, rules map[string]bool, contract string, acts []evidencebook.Record) (json.RawMessage, error) {
	out := newResult()
	var history guard.MemoryHistory
	for _, record := range acts {
		action, err := guard.DecodeAction(bytes.NewReader(record.Header.Statement))
		if err != nil {
			return nil, fmt.Errorf("%w: act record %s no longer reads as an action: %v", evidencebook.ErrInvalid, record.RecordID, err)
		}
		decision, err := engine.Check(action, history)
		if err != nil {
			return nil, fmt.Errorf("agentact: the rules engine on act record %s: %w", record.RecordID, err)
		}
		cited := []actDigest{{DigestAlg: "SHA-256", Digest: record.RecordID}}
		for _, rule := range engine.Report(action, decision).Rules {
			if !rules[rule.Rule] {
				continue
			}
			if err := out.add("act-"+strconv.FormatUint(record.Seq, 10)+"/"+rule.Rule, contract, rule, cited); err != nil {
				return nil, err
			}
		}
		history = append(history, guard.RecordFor(action, decision))
	}
	last := acts[len(acts)-1]
	at, err := time.Parse(time.RFC3339Nano, last.Header.CommittedAt)
	if err != nil {
		return nil, fmt.Errorf("agentact: act record %s has no readable committed_at: %w", last.RecordID, err)
	}
	out.GeneratedAt = at.UTC().Truncate(time.Second).Format(time.RFC3339)
	if len(out.Claims) == 0 {
		return nil, errors.Join(evidencebook.ErrInvalid, fmt.Errorf("no rule of the pack applies to any of the %d acts, so there is no claim to report", len(acts)))
	}
	return json.Marshal(out)
}
