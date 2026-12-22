// SPDX-License-Identifier: Apache-2.0

package agentact

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/engine/go/guard"
	"github.com/action-state-group/actionstate/engine/go/pack"
	"github.com/action-state-group/agent-action-capsule/go/evidenceresult"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// purchase is an act in capsule-engine's action form: a payment of amount
// minor units to target, at minute past noon.
func purchase(target string, amount, minute int) json.RawMessage {
	return json.RawMessage(fmt.Sprintf(`{"verb":"pay","operator":"alice","developer":"alice-agent","timestamp":"2026-10-27T12:%02d:00Z","amount_minor":%d,"currency":"USD","target":%q,"action_class":"money.purchase"}`, minute, amount, target))
}

func everyday(t *testing.T) pack.Pack {
	t.Helper()
	p, err := pack.LoadEveryday038()
	require.NoError(t, err)
	return p
}

type resultDoc struct {
	ResultVersion string     `json:"result_version"`
	GeneratedAt   string     `json:"generated_at"`
	Claims        []actClaim `json:"claims"`
	Aggregate     struct {
		Coverage struct {
			EvaluatedPopulation   int `json:"evaluated_population"`
			ExcludedNotApplicable int `json:"excluded_not_applicable"`
			UnknownCount          int `json:"unknown_count"`
		} `json:"coverage"`
		Buckets map[string][]string `json:"buckets"`
	} `json:"aggregate"`
}

func decodeResult(t *testing.T, statement json.RawMessage) resultDoc {
	t.Helper()
	var doc resultDoc
	require.NoError(t, json.Unmarshal(statement, &doc))
	return doc
}

// Every claim is the engine's own verdict for one rule on one act, a rule
// that does not apply has no claim and is counted as excluded, and the
// Result passes the Evidence Result v0 gate.
func TestEvaluatePackProjectsEachRuleOnEachAct(t *testing.T) {
	ctx := context.Background()
	book := openBook(t, "alice", 1)
	p := everyday(t)
	inputs := []json.RawMessage{purchase("shop-a", 500, 0), purchase("shop-a", 700, 1), purchase("shop-b", 900000, 2)}
	var acts []evidencebook.Record
	for _, in := range inputs {
		act, err := RecordAct(ctx, book, in)
		require.NoError(t, err)
		assert.Equal(t, RecordType, act.Header.RecordType)
		assert.Equal(t, evidencebook.ProducerClaim, act.Header.EpistemicType)
		acts = append(acts, act)
	}

	rep, err := EvaluatePack(ctx, book, p, Options{})
	require.NoError(t, err)
	assert.Equal(t, evidencebook.RecordTypeEvidenceResult, rep.Result.Header.RecordType)
	assert.Equal(t, "asg/everyday@0.3.8", rep.Result.Header.SubjectRef)
	for _, act := range acts {
		assert.Contains(t, rep.Result.Header.LinksTo(evidencebook.Cites), act.RecordID)
	}
	raw, err := evidenceresult.Decode(rep.Result.Header.Statement)
	require.NoError(t, err)
	_, err = evidenceresult.Check(raw, nil)
	require.NoError(t, err)

	// The expected claims, from the engine run independently here.
	engine, err := guard.NewEngine(p)
	require.NoError(t, err)
	packRules := map[string]bool{}
	for _, r := range p.Rules {
		packRules[r.ID] = true
	}
	want := map[string]string{}
	excluded := 0
	var history guard.MemoryHistory
	for i, in := range inputs {
		a, err := guard.DecodeAction(bytes.NewReader(in))
		require.NoError(t, err)
		d, err := engine.Check(a, history)
		require.NoError(t, err)
		for _, r := range engine.Report(a, d).Rules {
			if !packRules[r.Rule] {
				continue // the engine's own rows are no rule of the pack
			}
			id := fmt.Sprintf("act-%d/%s", acts[i].Seq, r.Rule)
			switch r.Verdict {
			case guard.VerdictNotApplicable:
				excluded++
			case guard.VerdictPass:
				want[id] = "met"
			case guard.VerdictFail:
				want[id] = "not_met"
			default:
				want[id] = "not_evaluable"
			}
		}
		history = append(history, guard.RecordFor(a, d))
	}

	doc := decodeResult(t, rep.Result.Header.Statement)
	assert.Equal(t, "evidence-result-v0", doc.ResultVersion)
	committed, err := time.Parse(time.RFC3339Nano, acts[len(acts)-1].Header.CommittedAt)
	require.NoError(t, err)
	assert.Equal(t, committed.UTC().Truncate(time.Second).Format(time.RFC3339), doc.GeneratedAt)
	got := map[string]string{}
	verdicts := map[string]int{}
	for _, c := range doc.Claims {
		got[c.ID] = c.Verdict
		verdicts[c.Verdict]++
		assert.Equal(t, "asg/everyday@0.3.8", c.ContractRef)
		assert.Equal(t, "recomputed", c.Tier)
		assert.Equal(t, "self-attested", c.Grade)
		assert.Len(t, c.Evidence, 1)
		assert.Equal(t, c.Evidence, c.Presentation.Evidence)
		if c.Verdict == "not_evaluable" {
			assert.Equal(t, "INSUFFICIENT", c.Sufficiency)
		} else {
			assert.Equal(t, "SATISFIED", c.Sufficiency)
		}
		assert.Contains(t, doc.Aggregate.Buckets[c.Verdict], c.ID)
		assert.True(t, packRules[c.RequirementRef], "claim %s names %s, no rule of the pack", c.ID, c.RequirementRef)
	}
	assert.Equal(t, want, got)
	// The fixture exercises all three verdicts and the exclusion.
	assert.Positive(t, verdicts["met"])
	assert.Positive(t, verdicts["not_met"])
	assert.Positive(t, verdicts["not_evaluable"])
	assert.Positive(t, excluded)
	assert.Equal(t, excluded, doc.Aggregate.Coverage.ExcludedNotApplicable)
	assert.Equal(t, len(doc.Claims), doc.Aggregate.Coverage.EvaluatedPopulation)
	assert.Zero(t, doc.Aggregate.Coverage.UnknownCount)

	// The bundle is rooted at the Result, carries the contract report, and
	// verifies.
	_, err = evidencebook.VerifyBundle(rep.Bundle.JSON)
	require.NoError(t, err)
	assert.Contains(t, string(rep.Bundle.JSON), evidencebook.ExtensionContractReport)
}

// Running the pack again over the same acts finds the Result it sealed,
// though the first run's bundle added records to the book; a new act gives a
// new Result.
func TestEvaluatePackSealsOneResultPerSetOfActs(t *testing.T) {
	ctx := context.Background()
	book := openBook(t, "alice", 1)
	p := everyday(t)
	_, err := RecordAct(ctx, book, purchase("shop-a", 500, 0))
	require.NoError(t, err)

	first, err := EvaluatePack(ctx, book, p, Options{})
	require.NoError(t, err)
	again, err := EvaluatePack(ctx, book, p, Options{})
	require.NoError(t, err)
	assert.Equal(t, first.Result.RecordID, again.Result.RecordID)

	_, err = RecordAct(ctx, book, purchase("shop-a", 700, 1))
	require.NoError(t, err)
	later, err := EvaluatePack(ctx, book, p, Options{})
	require.NoError(t, err)
	assert.NotEqual(t, first.Result.RecordID, later.Result.RecordID)
}

func TestRecordActRefusesWhatTheEngineCannotRead(t *testing.T) {
	ctx := context.Background()
	book := openBook(t, "alice", 1)
	for name, act := range map[string]string{
		"not json":     `{"verb":`,
		"no timestamp": `{"verb":"pay","operator":"alice","developer":"alice-agent"}`,
		"unknown key":  `{"verb":"pay","operator":"alice","developer":"alice-agent","timestamp":"2026-10-27T12:00:00Z","colour":"red"}`,
		"not an act":   `{"note":"not an act"}`,
		"no statement": ``,
		// Read as written, the last of the two verbs wins and the act reads;
		// in the canonical form the book seals, "Verb" sorts first and the
		// empty verb wins, so the sealed act would not read.
		"verbs that differ in case": `{"verb":"","Verb":"pay","operator":"alice","developer":"alice-agent","timestamp":"2026-10-27T12:00:00Z"}`,
		// The reverse: the engine refuses it as written and reads it in
		// canonical order.
		"verbs that differ in case, reversed": `{"verb":"pay","Verb":"","operator":"alice","developer":"alice-agent","timestamp":"2026-10-27T12:00:00Z"}`,
		// Both forms read, but differently.
		"verbs that differ in case, both read": `{"verb":"pay","Verb":"buy","operator":"alice","developer":"alice-agent","timestamp":"2026-10-27T12:00:00Z"}`,
		// An empty list and null, which the engine's rule evidence tells apart.
		"lists that differ in case, empty and null": `{"verb":"pay","operator":"alice","developer":"alice-agent","timestamp":"2026-10-27T12:00:00Z","listing_classes":[],"Listing_Classes":null}`,
	} {
		_, err := RecordAct(ctx, book, json.RawMessage(act))
		assert.ErrorIs(t, err, evidencebook.ErrInvalid, name)
	}
	assert.Zero(t, book.Size(), "a refused act seals nothing")
}

func TestEvaluatePackRefusals(t *testing.T) {
	ctx := context.Background()
	book := openBook(t, "alice", 1)
	_, err := EvaluatePack(ctx, book, everyday(t), Options{})
	assert.ErrorIs(t, err, evidencebook.ErrInvalid, "a book with no act")

	_, err = RecordAct(ctx, book, purchase("shop-a", 500, 0))
	require.NoError(t, err)
	unversioned := everyday(t)
	unversioned.ID = "everyday"
	_, err = EvaluatePack(ctx, book, unversioned, Options{})
	assert.ErrorIs(t, err, evidencebook.ErrInvalid, "a pack id with no version")
}

func TestPackContractRef(t *testing.T) {
	for id, want := range map[string]string{
		"asg/everyday/0.3.8": "asg/everyday@0.3.8",
		"acme/rules/1.2.0":   "acme/rules@1.2.0",
		"rules/1":            "rules@1",
	} {
		got, err := packContractRef(id)
		require.NoError(t, err, id)
		assert.Equal(t, want, got)
	}
	for _, id := range []string{"", "rules", "/1", "rules/", "a@b/1", "a b/1"} {
		_, err := packContractRef(id)
		assert.ErrorIs(t, err, evidencebook.ErrInvalid, id)
	}
}

// The engine reports rows that are no rule of the pack (its reference check,
// its reading of the pack's action semantics). They are neither claims nor
// exclusions of the pack's contract, even when one fails, as the
// action-semantics row does on a purchase.make act with no currency.
func TestEvaluatePackLeavesOutTheEnginesOwnRows(t *testing.T) {
	ctx := context.Background()
	book := openBook(t, "alice", 1)
	p := everyday(t)
	act := json.RawMessage(`{"verb":"purchase.make","operator":"alice","developer":"alice-agent","timestamp":"2026-10-27T12:00:00Z","amount_minor":500,"target":"shop-a","action_class":"money.purchase"}`)
	_, err := RecordAct(ctx, book, act)
	require.NoError(t, err)

	engine, err := guard.NewEngine(p)
	require.NoError(t, err)
	a, err := guard.DecodeAction(bytes.NewReader(act))
	require.NoError(t, err)
	d, err := engine.Check(a, nil)
	require.NoError(t, err)
	packRules := map[string]bool{}
	for _, r := range p.Rules {
		packRules[r.ID] = true
	}
	engineOnly, excluded := 0, 0
	for _, r := range engine.Report(a, d).Rules {
		switch {
		case !packRules[r.Rule]:
			engineOnly++
		case r.Verdict == guard.VerdictNotApplicable:
			excluded++
		}
	}
	require.Positive(t, engineOnly, "the fixture must exercise the engine's own rows")

	rep, err := EvaluatePack(ctx, book, p, Options{})
	require.NoError(t, err)
	doc := decodeResult(t, rep.Result.Header.Statement)
	for _, c := range doc.Claims {
		assert.True(t, packRules[c.RequirementRef], c.RequirementRef)
	}
	assert.Equal(t, excluded, doc.Aggregate.Coverage.ExcludedNotApplicable)
}

// RecordAct seals only an act the engine reads: anything else is refused
// with ErrInvalid and nothing is appended.
// The book does not know the agent_act type (evidencebook#1282), so an act
// appended through Book.Append directly is not checked; EvaluatePack then
// refuses the book with ErrInvalid naming that record, and seals nothing.
func TestEvaluatePackRefusesABookHoldingAnUnreadableAct(t *testing.T) {
	ctx := context.Background()
	book := openBook(t, "alice", 1)
	_, err := RecordAct(ctx, book, purchase("shop-a", 500, 0))
	require.NoError(t, err)
	bad, err := book.Append(ctx, evidencebook.Entry{RecordType: RecordType, EpistemicType: evidencebook.ProducerClaim, Statement: json.RawMessage(`{"note":"not an act"}`)})
	require.NoError(t, err, "the book appends an agent_act it cannot read")
	size := book.Size()

	_, err = EvaluatePack(ctx, book, everyday(t), Options{})
	assert.ErrorIs(t, err, evidencebook.ErrInvalid)
	assert.ErrorContains(t, err, bad.RecordID)
	assert.Equal(t, size, book.Size(), "no Result is sealed")
	results, err := book.Query(ctx, evidencebook.Filter{RecordType: evidencebook.RecordTypeEvidenceResult})
	require.NoError(t, err)
	assert.Empty(t, results)
}

// Members the engine keeps as raw JSON, written with other spacing and
// member order than their canonical form, still read alike, so the act is
// recorded, and sealed in canonical form.
func TestRecordActTakesRawMembersInAnyFormatting(t *testing.T) {
	ctx := context.Background()
	book := openBook(t, "alice", 1)
	act := `{"verb":"pay","operator":"alice","developer":"alice-agent","timestamp":"2026-10-27T12:00:00Z","action":{"kind": "pay", "b": 1, "a": 2}}`
	rec, err := RecordAct(ctx, book, json.RawMessage(act))
	require.NoError(t, err)
	assert.Contains(t, string(rec.Header.Statement), `"action":{"a":2,"b":1,"kind":"pay"}`)
}

// Member names that differ only in case inside a map the engine reads as
// written (counterparty_ids) read alike in either order, so the act is
// recorded.
func TestRecordActTakesCaseSensitiveMapKeys(t *testing.T) {
	ctx := context.Background()
	book := openBook(t, "alice", 1)
	act := `{"verb":"pay","operator":"alice","developer":"alice-agent","timestamp":"2026-10-27T12:00:00Z","counterparty_ids":{"domain":"fp-a","DOMAIN":"fp-b"}}`
	rec, err := RecordAct(ctx, book, json.RawMessage(act))
	require.NoError(t, err)
	assert.Contains(t, string(rec.Header.Statement), `"DOMAIN":"fp-b"`)
}

// flakySubstrate fails its next failures appends, as a substrate that lost
// its connection would.
type flakySubstrate struct {
	evidencebook.Substrate
	failures int
}

func (f *flakySubstrate) Append(ctx context.Context, recordID string, at time.Time) (uint64, error) {
	if f.failures > 0 {
		f.failures--
		return 0, errors.New("substrate unavailable")
	}
	return f.Substrate.Append(ctx, recordID, at)
}

// An unreadable act a failed append left pending is committed and read
// before anything is sealed, so EvaluatePack refuses the book rather than
// sealing a Result over the acts before it.
func TestEvaluatePackRefusesAnUnreadableActLeftPending(t *testing.T) {
	ctx := context.Background()
	var flaky *flakySubstrate
	book := openBookWith(t, "alice", 1, func(s evidencebook.Substrate) evidencebook.Substrate {
		flaky = &flakySubstrate{Substrate: s}
		return flaky
	})
	_, err := RecordAct(ctx, book, purchase("shop-a", 500, 0))
	require.NoError(t, err)
	flaky.failures = 1
	_, err = book.Append(ctx, evidencebook.Entry{RecordType: RecordType, EpistemicType: evidencebook.ProducerClaim, Statement: json.RawMessage(`{"note":"not an act"}`)})
	require.Error(t, err, "the act is stored, its commit left pending")

	_, err = EvaluatePack(ctx, book, everyday(t), Options{})
	assert.ErrorIs(t, err, evidencebook.ErrInvalid)
	acts, err := book.Query(ctx, evidencebook.Filter{RecordType: RecordType})
	require.NoError(t, err)
	require.Len(t, acts, 2, "the pending act is committed")
	results, err := book.Query(ctx, evidencebook.Filter{RecordType: evidencebook.RecordTypeEvidenceResult})
	require.NoError(t, err)
	assert.Empty(t, results, "no Result is sealed")
}

func TestEvaluatePackRefusesAPackTheEngineRefuses(t *testing.T) {
	ctx := context.Background()
	book := openBook(t, "alice", 1)
	_, err := RecordAct(ctx, book, purchase("shop-a", 500, 0))
	require.NoError(t, err)
	_, err = EvaluatePack(ctx, book, pack.Pack{ID: "acme/empty/1"}, Options{})
	assert.ErrorIs(t, err, evidencebook.ErrInvalid)
}

// stubEngine reports fixed rows for every act.
type stubEngine struct{ rows []guard.RuleResult }

func (s stubEngine) Check(guard.Action, guard.History) (guard.Decision, error) {
	return guard.Decision{}, nil
}

func (s stubEngine) Report(guard.Action, guard.Decision) guard.CheckReport {
	return guard.CheckReport{Rules: s.rows}
}

func TestEvaluateActsRefusals(t *testing.T) {
	ctx := context.Background()
	book := openBook(t, "alice", 1)
	act, err := RecordAct(ctx, book, purchase("shop-a", 500, 0))
	require.NoError(t, err)
	rules := map[string]bool{"r1": true}

	_, err = evaluateActs(stubEngine{rows: []guard.RuleResult{{Rule: "r1", Verdict: guard.VerdictNotApplicable}}}, rules, "acme/rules@1", []evidencebook.Record{act})
	assert.ErrorIs(t, err, evidencebook.ErrInvalid, "no rule applies to any act")

	_, err = evaluateActs(stubEngine{rows: []guard.RuleResult{{Rule: "r1", Verdict: "maybe"}}}, rules, "acme/rules@1", []evidencebook.Record{act})
	assert.ErrorContains(t, err, `the verdict "maybe"`)

	unreadable := act
	unreadable.Header.Statement = json.RawMessage(`{"note":"not an act"}`)
	_, err = evaluateActs(stubEngine{}, rules, "acme/rules@1", []evidencebook.Record{unreadable})
	assert.ErrorIs(t, err, evidencebook.ErrInvalid, "an act record that no longer reads")
}
