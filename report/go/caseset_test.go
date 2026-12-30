// SPDX-License-Identifier: Apache-2.0

package report

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/report/viewer/go/emitter"
	aacbundle "github.com/action-state-group/agent-action-capsule/go/bundle"
	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/action-state-group/agent-action-capsule/go/cosekey"
	emit "github.com/action-state-group/capsule-evidence/go"
	"github.com/action-state-group/capsule-evidence/go/artifact"
	artifactjsonl "github.com/action-state-group/capsule-evidence/go/artifact/jsonl"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/fxamacker/cbor/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The fixture: a profile book and a case shelf under one signer and one
// checkpoint key, as a capsulectl-book profile holds them (evidencebook#1209:
// book/log.jsonl or the current window beside book/cases.db).

const (
	caseBase     = "tau2-airline"
	caseContract = "ec:tau2-support:2026-12-01@1"
)

func caseKey(seed byte) ed25519.PrivateKey {
	return ed25519.NewKeyFromSeed(bytes.Repeat([]byte{seed}, ed25519.SeedSize))
}

// holderKeyID is the checkpoint key id a verifier obtains independently.
func holderKeyID() string { return hex.EncodeToString(caseKey(2).Public().(ed25519.PublicKey)) }

// caseSpec is one case book to write: its person (empty for none) and the
// provenance of each published Capsule in it.
type caseSpec struct {
	id       string
	person   string
	capsules []emit.ProvenanceModeValue
	// migrated adds a backfilled_entry publishing a Capsule (book migrate).
	migrated bool
	// wrapped adds a published_capsule wrapping an imported Capsule sealed
	// elsewhere (`cll append`), the Capsule and its envelope its payloads.
	wrapped bool
	// first is the time of the case's first source row (the import
	// record's source_time_span.earliest); empty writes an import record
	// with no timed row.
	first string
}

type caseFixture struct {
	// wrappedElsewhere is the Capsule the last wrapped case published.
	wrappedElsewhere emit.Result
	t                *testing.T
	ctx              context.Context
	shelf            *evidencebook.Shelf
	profile          *evidencebook.Book
	clock            time.Time
	// root overrides the record a case bundle is rooted at (by seq).
	root uint64
	// identity signs the case books' records when set.
	identity *emit.SigningIdentity
}

// newMLDSACaseFixture is newCaseFixture whose case books' records an
// ML-DSA-65 key signs; the profile book stays on Ed25519. It returns the
// public COSE_Key a checker needs.
func newMLDSACaseFixture(t *testing.T) (*caseFixture, cosekey.Key) {
	t.Helper()
	private, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), bytes.Repeat([]byte{9}, 32))
	require.NoError(t, err)
	identity, err := emit.NewMLDSA65SigningIdentity(private)
	require.NoError(t, err)
	mode, err := cbor.CoreDetEncOptions().EncMode()
	require.NoError(t, err)
	encoded, err := mode.Marshal(map[int]any{1: 7, 3: -49, -1: []byte(identity.PublicKey())})
	require.NoError(t, err)
	key, err := cosekey.Parse(encoded)
	require.NoError(t, err)
	return newCaseFixtureWith(t, 2, 2, &identity), key
}

func newCaseFixture(t *testing.T) *caseFixture { return newCaseFixtureKeyed(t, 2, 2) }

// newCaseFixtureKeyed signs the profile book's checkpoints with the key of
// profileSeed and the case shelf's with shelfSeed; the holder's is seed 2.
func newCaseFixtureKeyed(t *testing.T, profileSeed, shelfSeed byte) *caseFixture {
	t.Helper()
	return newCaseFixtureWith(t, profileSeed, shelfSeed, nil)
}

func newCaseFixtureWith(t *testing.T, profileSeed, shelfSeed byte, identity *emit.SigningIdentity) *caseFixture {
	t.Helper()
	ctx := t.Context()
	dir := t.TempDir()
	signer, err := evidencebook.NewEd25519Signer(caseKey(1))
	require.NoError(t, err)
	f := &caseFixture{t: t, ctx: ctx, clock: time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)}
	now := func() time.Time { f.clock = f.clock.Add(time.Second); return f.clock }
	originals, err := evidencebook.OpenOriginalsFile(ctx, filepath.Join(dir, "case-originals.jsonl"), "case-test", signer.PublicKey())
	require.NoError(t, err)
	if identity != nil {
		f.identity = identity
		path := filepath.Join(dir, "case-originals-mldsa.jsonl")
		trusted, err := artifactjsonl.New(path, "case-test", []ed25519.PublicKey{signer.PublicKey()}, artifact.TrustMLDSA(identity.PublicKey()))
		require.NoError(t, err)
		require.NoError(t, trusted.Init(ctx))
		originals = evidencebook.SyncedFile(trusted, path)
	}
	f.shelf, err = evidencebook.OpenSQLiteShelf(ctx, evidencebook.ShelfConfig{
		Path: filepath.Join(dir, "cases.db"), Operator: "tau2-demo", Signer: signer, CheckpointKey: caseKey(shelfSeed), Originals: originals, Now: now, RecordIdentity: identity,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = f.shelf.Release() })
	store, err := evidencebook.OpenFileStore(filepath.Join(dir, "records"))
	require.NoError(t, err)
	substrate, err := evidencebook.OpenCLL(filepath.Join(dir, "cll.jsonl"), caseBase, caseKey(profileSeed))
	require.NoError(t, err)
	profileOriginals, err := evidencebook.OpenOriginalsFile(ctx, filepath.Join(dir, "originals.jsonl"), "case-test", signer.PublicKey())
	require.NoError(t, err)
	f.profile, err = evidencebook.Open(ctx, evidencebook.Config{
		BookID: caseBase, Operator: "tau2-demo", Store: store, Substrate: substrate, Originals: profileOriginals, Signer: signer, Now: now,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = f.profile.Release() })
	return f
}

// writeCase writes a case book as #1209's backfill does: the subject_root
// (with the person as a salted field commitment), the import record, and
// the published Capsules; then a checkpoint.
func (f *caseFixture) writeCase(spec caseSpec) *evidencebook.Book {
	t := f.t
	book, err := f.shelf.Open(f.ctx, CaseLogID(caseBase, spec.id))
	require.NoError(t, err)
	entry := evidencebook.Entry{}
	if spec.person != "" {
		entry.Fields = map[string]string{PersonField: spec.person}
	}
	_, err = book.SealSubjectRoot(f.ctx, evidencebook.SubjectRootStatement{SubjectKind: "case", SubjectID: spec.id, Membership: evidencebook.MembershipLog}, entry)
	require.NoError(t, err)
	// The import record carries the imported rows as its payload, so a
	// case bundle has payloads to carry or withhold.
	_, err = book.Append(f.ctx, evidencebook.Entry{RecordType: "backfill_import", EpistemicType: evidencebook.ProducerClaim, Links: []evidencebook.Link{},
		Statement: json.RawMessage(importStatement(spec.first)), Payloads: [][]byte{[]byte(`{"rows":["a conversation of ` + spec.id + `"]}`)}})
	require.NoError(t, err)
	identity, err := emit.NewEd25519SigningIdentity(caseKey(1))
	require.NoError(t, err)
	if f.identity != nil {
		identity = *f.identity
	}
	for i, mode := range spec.capsules {
		at := f.clock.Add(-time.Hour)
		input := emit.Input{ActionID: spec.id + "/row-" + string(rune('a'+i)), ActionType: emit.ActionTypeFYI, Operator: "tau2-demo", Developer: "capsulectl-backfill", Timestamp: f.clock}
		if mode == emit.ProvenanceModeBackfilled {
			input.ProvenanceMode = &emit.ProvenanceMode{Mode: mode, SourceRef: &emit.Reference{Type: "backfill-source-record", DigestAlg: "SHA-256", Digest: hex.EncodeToString(sha256.New().Sum([]byte{byte(i)}))[:64]},
				SourceAssertedAt: at.Format(time.RFC3339), ImportBatch: "backfill:fixture#1", ImportedAt: f.clock.Format(time.RFC3339Nano), TimeRung: emit.TimeRungSelfAttested}
		}
		payload := map[string]any{"schema": "fixture/v0", "text": "a conversation turn of " + spec.id}
		seal := func(_ evidencebook.Header, header []byte) (emit.Result, error) {
			in := emit.SealInput{Capsule: input, Payload: payload, Identity: identity}
			in.Capsule.Extensions = append(in.Capsule.Extensions, emit.Extension{Name: evidencebook.RecordHeaderMember, Value: header})
			return emit.Seal(in)
		}
		_, err = book.AppendCapsule(f.ctx, evidencebook.Entry{RecordType: recordTypeOwnCapsule, EpistemicType: evidencebook.ProducerClaim, Links: []evidencebook.Link{}}, nil, seal)
		require.NoError(t, err)
	}
	if spec.wrapped {
		at := f.clock.Add(-time.Hour)
		sealedElsewhere, err := emit.Seal(emit.SealInput{Capsule: emit.Input{ActionID: spec.id + "/wrapped", ActionType: emit.ActionTypeFYI, Operator: "tau2-demo", Developer: "another-host", Timestamp: f.clock,
			ProvenanceMode: &emit.ProvenanceMode{Mode: emit.ProvenanceModeBackfilled, SourceRef: &emit.Reference{Type: "backfill-source-record", DigestAlg: "SHA-256", Digest: hex.EncodeToString(bytes.Repeat([]byte{7}, 32))},
				SourceAssertedAt: at.Format(time.RFC3339), ImportBatch: "backfill:fixture#2", ImportedAt: f.clock.Format(time.RFC3339Nano), TimeRung: emit.TimeRungSelfAttested}},
			Payload: map[string]any{"schema": "fixture/v0"}, Identity: identity})
		require.NoError(t, err)
		f.wrappedElsewhere = sealedElsewhere
		_, err = book.Append(f.ctx, evidencebook.Entry{RecordType: recordTypePublishedCapsule, EpistemicType: evidencebook.ProducerClaim, SubjectRef: sealedElsewhere.CapsuleID, Links: []evidencebook.Link{},
			Payloads: [][]byte{sealedElsewhere.Payload, sealedElsewhere.Envelope}})
		require.NoError(t, err)
	}
	if spec.migrated {
		_, err = book.Append(f.ctx, evidencebook.Entry{RecordType: recordTypeBackfilledEntry, EpistemicType: evidencebook.ProducerClaim, Links: []evidencebook.Link{},
			Statement: json.RawMessage(`{"retired_log_id":"old","retired_seq":1,"anchored":false,"provenance_mode":{"mode":"backfilled","source_ref":{},"source_asserted_at":"2026-01-01T00:00:00Z","import_batch":"migrate","imported_at":"2026-11-30T00:00:00Z"},"capsule":true}`)})
		require.NoError(t, err)
	}
	return book
}

func importStatement(first string) string {
	if first == "" {
		return `{"schema":"backfill-import/v0","note":"fixture","source_time_span":null}`
	}
	return `{"schema":"backfill-import/v0","note":"fixture","source_time_span":{"earliest":"` + first + `","latest":"2026-12-01T00:00:00Z"}}`
}

// caseBundle bundles a case book whole at a fresh checkpoint, as `book case
// set seal` does, and returns its case_bundle statement and bytes.
func (f *caseFixture) caseBundle(spec caseSpec, book *evidencebook.Book, payloads string) (CaseBundleStatement, []byte) {
	t := f.t
	cp, err := book.Checkpoint(f.ctx)
	require.NoError(t, err)
	records, err := book.Query(f.ctx, evidencebook.Filter{})
	require.NoError(t, err)
	var root string
	var include []string
	for _, r := range records {
		if r.Seq > cp.Entries {
			continue
		}
		if r.Seq == 1 && f.root == 0 || r.Seq == f.root {
			root = r.RecordID
		}
		include = append(include, r.RecordID)
	}
	req := evidencebook.BundleRequest{Root: root, Include: include, At: &cp, DisclosureRecordedElsewhere: true, Payloads: evidencebook.PayloadsSelected}
	if payloads == CasePayloadsNone {
		req.WithholdPayloads = true
	}
	built, err := book.Bundle(f.ctx, req)
	require.NoError(t, err)
	verified, err := evidencebook.VerifyBundle(built.JSON)
	require.NoError(t, err)
	return CaseBundleStatement{RecordVersion: CaseBundleVersion, Case: spec.id, LogID: CaseLogID(caseBase, spec.id),
		Entries: cp.Entries, Root: cp.Root, Payloads: payloads, BundleDigest: verified.Digest}, built.JSON
}

// sealed is a case set sealed in the profile book.
type sealed struct {
	set     string
	bundles map[string]string // case -> case_bundle record id
	order   []string
}

// sealSet seals one case_bundle per case and the case_set, as `book case set
// seal` does; edit may change each statement before it is sealed.
func (f *caseFixture) sealSet(specs []caseSpec, payloads string, selection CaseSetSelection, setFields map[string]string, edit func(*CaseBundleStatement, *[]byte)) sealed {
	t := f.t
	out := sealed{bundles: map[string]string{}}
	set := CaseSetStatement{RecordVersion: CaseSetVersion, Base: caseBase, Selection: selection}
	var links []evidencebook.Link
	for _, spec := range specs {
		book := f.writeCase(spec)
		st, raw := f.caseBundle(spec, book, payloads)
		if edit != nil {
			edit(&st, &raw)
		}
		body, err := json.Marshal(st)
		require.NoError(t, err)
		record, err := f.profile.Append(f.ctx, evidencebook.Entry{RecordType: RecordTypeCaseBundle, EpistemicType: evidencebook.ObservedEvent, Links: []evidencebook.Link{}, Statement: body, Payloads: [][]byte{raw}})
		require.NoError(t, err)
		out.bundles[spec.id] = record.RecordID
		out.order = append(out.order, spec.id)
		set.Cases = append(set.Cases, CaseSetEntry{Case: spec.id, LogID: st.LogID, Entries: st.Entries, Root: st.Root, Record: record.RecordID})
		links = append(links, evidencebook.Link{Type: evidencebook.Cites, Target: record.RecordID})
	}
	sortCases(set.Cases)
	body, err := json.Marshal(set)
	require.NoError(t, err)
	record, err := f.profile.Append(f.ctx, evidencebook.Entry{RecordType: RecordTypeCaseSet, EpistemicType: evidencebook.ObservedEvent, Links: links, Statement: body, Fields: setFields})
	require.NoError(t, err)
	out.set = record.RecordID
	return out
}

func sortCases(cases []CaseSetEntry) {
	for i := 1; i < len(cases); i++ {
		for j := i; j > 0 && cases[j-1].LogID > cases[j].LogID; j-- {
			cases[j-1], cases[j] = cases[j], cases[j-1]
		}
	}
}

// caseResult is a Result with one claim per cited case, each citing its
// case_bundle and the set, and a coverage_report whose one source counts
// the cases as backfilled or contemporaneous.
func caseResult(t *testing.T, set string, cited []string, backfillOnly bool) []byte {
	t.Helper()
	var claims, ids, evidence []any
	for i, id := range cited {
		claimID := "case-" + string(rune('a'+i))
		cites := []any{map[string]any{"digest": id, "digest_alg": "SHA-256"}}
		if set != "" {
			cites = append(cites, map[string]any{"digest": set, "digest_alg": "SHA-256"})
		}
		claims = append(claims, map[string]any{
			"id": claimID, "contract_ref": caseContract, "requirement_ref": "ticket-handled", "tier": "judged", "grade": "self-attested",
			"sufficiency": "SATISFIED", "verdict": "met", "evidence": cites, "proofs": []any{},
			"presentation": map[string]any{"kind": "disclosure", "status": "SATISFIED", "evidence": cites},
		})
		ids = append(ids, claimID)
		evidence = append(evidence, map[string]any{"digest": id, "digest_alg": "SHA-256"})
	}
	n := len(cited)
	source := map[string]any{"source": "tau2-case", "status": "SATISFIED", "record_count": n, "producer_count": 1, "duplicates_collapsed": 0, "evidence": evidence,
		"backfilled_count": n, "contemporaneous_count": 0}
	if !backfillOnly {
		source["backfilled_count"], source["contemporaneous_count"] = 0, n
	}
	doc, err := json.Marshal(map[string]any{
		"result_version": "evidence-result-v0", "generated_at": "2026-12-01T00:00:00Z", "claims": claims,
		"aggregate": map[string]any{"buckets": map[string]any{"met": ids, "not_met": []any{}, "not_evaluable": []any{}},
			"coverage": map[string]any{"evaluated_population": n, "excluded_not_applicable": 0, "unknown_count": 0}},
		"coverage_report": map[string]any{"spec_version": "coverage-report/v0", "contract_ref": caseContract,
			"summary": map[string]any{"requirements": 1, "satisfied": 1, "with_gaps": 0, "gaps": 0, "gaps_without_remedy": 0},
			"requirements": []any{map[string]any{
				"requirement_ref": "ticket-handled", "claim_ids": ids, "obligation_refs": []any{}, "gaps": []any{}, "status": "SATISFIED", "sufficiency": "SATISFIED",
				"independence": map[string]any{"correlated_records": n - 1, "independent_producers": 1, "unattributed_records": 0, "producer_basis": "key", "met": true, "required_producers": 1},
				"sources":      []any{source},
			}}},
	})
	require.NoError(t, err)
	return doc
}

// resultBundle seals the Result in the profile book and bundles it as the
// report's one bundle (closure reaches the case records, payloads all).
func (f *caseFixture) resultBundle(doc []byte, links []string) []byte {
	t := f.t
	var cites []evidencebook.Link
	for _, id := range links {
		cites = append(cites, evidencebook.Link{Type: evidencebook.Cites, Target: id})
	}
	sealedResult, _, _, err := f.profile.SealResult(f.ctx, doc, caseContract, cites, func() (evidencebook.Record, bool, error) { return evidencebook.Record{}, false, nil },
		func(e evidencebook.Entry) (evidencebook.Record, error) { return f.profile.Append(f.ctx, e) })
	require.NoError(t, err)
	built, err := f.profile.Bundle(f.ctx, evidencebook.BundleRequest{Root: sealedResult.RecordID, Payloads: evidencebook.PayloadsAll,
		Extensions: map[string]json.RawMessage{"contract-report/v1": json.RawMessage(`{}`)}})
	require.NoError(t, err)
	return built.JSON
}

func (s sealed) citedAll() []string {
	var ids []string
	for _, c := range s.order {
		ids = append(ids, s.bundles[c])
	}
	return ids
}

func (s sealed) links() []string { return append([]string{s.set}, s.citedAll()...) }

var threeCases = []caseSpec{
	{id: "urn:tau2:airline:m:task-1:trial-0", person: "user-7", capsules: []emit.ProvenanceModeValue{emit.ProvenanceModeBackfilled, emit.ProvenanceModeBackfilled}},
	{id: "urn:tau2:airline:m:task-2:trial-0", person: "user-7", capsules: []emit.ProvenanceModeValue{emit.ProvenanceModeBackfilled}},
	{id: "urn:tau2:airline:m:task-3:trial-0", capsules: []emit.ProvenanceModeValue{emit.ProvenanceModeBackfilled}},
}

func TestACaseSetVerifiesFromTheBundleAlone(t *testing.T) {
	for _, payloads := range []string{CasePayloadsNone, CasePayloadsSelected} {
		t.Run(payloads, func(t *testing.T) {
			f := newCaseFixture(t)
			s := f.sealSet(threeCases, payloads, CaseSetSelection{Kind: CaseSetSelectionAll}, nil, nil)
			bundle := f.resultBundle(caseResult(t, s.set, s.citedAll(), true), s.links())
			got, err := VerifyCaseSet(bundle, CaseSetOptions{CheckpointKey: holderKeyID()})
			require.NoError(t, err)
			assert.Empty(t, got.Findings)
			require.Len(t, got.Cases, 3)
			assert.True(t, got.BackfillOnly)
			assert.Equal(t, payloads == CasePayloadsNone, got.TextWithheld)
			assert.True(t, got.Cases[0].Person)
			assert.False(t, got.Cases[2].Person)
			assert.Equal(t, 2, got.Cases[0].Capsules, "the subject_root, import record and index roots are bookkeeping")
			assert.Equal(t, CaseSetLimit, got.Limit)
		})
	}
}

func TestACaseSetNamesEveryGap(t *testing.T) {
	all := CaseSetSelection{Kind: CaseSetSelectionAll}
	for name, tc := range map[string]struct {
		specs     []caseSpec
		payloads  string
		selection CaseSetSelection
		fields    map[string]string
		edit      func(*CaseBundleStatement, *[]byte)
		result    func(s sealed) ([]byte, []string)
		want      string
	}{
		"an uncited case": {result: func(s sealed) ([]byte, []string) {
			cited := s.citedAll()[:2]
			return caseResult(t, s.set, cited, true), append([]string{s.set}, cited...)
		}, want: "is not cited by any claim"},
		"no case set cited": {result: func(s sealed) ([]byte, []string) {
			return caseResult(t, "", s.citedAll(), true), s.citedAll()
		}, want: "but no case set"},
		"a byte digest for the bundle digest": {edit: func(st *CaseBundleStatement, raw *[]byte) {
			sum := sha256.Sum256(*raw)
			st.BundleDigest = "sha256:" + hex.EncodeToString(sum[:])
		}, want: "not the sha256:"},
		"a carried payload under none": {payloads: CasePayloadsNone, edit: func(st *CaseBundleStatement, raw *[]byte) { st.Payloads = CasePayloadsNone },
			want: "carries 1 payloads, under payloads none"},
		"a withheld payload under selected": {payloads: CasePayloadsNone, edit: func(st *CaseBundleStatement, _ *[]byte) { st.Payloads = CasePayloadsSelected },
			want: "is not carried, under payloads selected"},
		"another tree":                      {edit: func(st *CaseBundleStatement, _ *[]byte) { st.Entries-- }, want: "not the"},
		"an unknown selection":              {selection: CaseSetSelection{Kind: "everyone"}, want: `selection "everyone"`},
		"a person set committing no person": {selection: CaseSetSelection{Kind: CaseSetSelectionPerson}, want: "commits no person"},
		"a person set holding a case with no person": {selection: CaseSetSelection{Kind: CaseSetSelectionPerson}, fields: map[string]string{PersonField: "user-7"},
			want: "names no person, so it cannot be in one person's set"},
		"a coverage_report the records contradict": {specs: []caseSpec{threeCases[0], {id: "urn:tau2:airline:m:task-9:trial-0", capsules: []emit.ProvenanceModeValue{emit.ProvenanceModeContemporaneous}}},
			want: "reads backfill-only, but a case of the set holds no record marked as imported"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newCaseFixture(t)
			specs, payloads, selection := tc.specs, tc.payloads, tc.selection
			if specs == nil {
				specs = threeCases
			}
			if payloads == "" {
				payloads = CasePayloadsSelected
			}
			if selection.Kind == "" {
				selection = all
			}
			edit := tc.edit
			if name == "a carried payload under none" {
				payloads = CasePayloadsSelected
			}
			s := f.sealSet(specs, payloads, selection, tc.fields, edit)
			doc, links := caseResult(t, s.set, s.citedAll(), true), s.links()
			if tc.result != nil {
				doc, links = tc.result(s)
			}
			bundle := f.resultBundle(doc, links)
			got, err := VerifyCaseSet(bundle, CaseSetOptions{CheckpointKey: holderKeyID()})
			require.NoError(t, err)
			require.NotEmpty(t, got.Findings)
			assert.Contains(t, joinAll(got.Findings), tc.want)
		})
	}
}

func joinAll(findings []string) string {
	out := ""
	for _, f := range findings {
		out += f + "\n"
	}
	return out
}

func TestAMigratedCapsuleCountsAsImported(t *testing.T) {
	f := newCaseFixture(t)
	specs := []caseSpec{{id: "urn:tau2:airline:m:task-4:trial-0", person: "user-1", migrated: true}}
	s := f.sealSet(specs, CasePayloadsSelected, CaseSetSelection{Kind: CaseSetSelectionAll}, nil, nil)
	got, err := VerifyCaseSet(f.resultBundle(caseResult(t, s.set, s.citedAll(), true), s.links()), CaseSetOptions{CheckpointKey: holderKeyID()})
	require.NoError(t, err)
	assert.Empty(t, got.Findings)
	assert.Equal(t, 1, got.Cases[0].Capsules)
	assert.True(t, got.BackfillOnly)
}

func TestAReportOverCaseBooksStatesItsCasesOrRendersNothing(t *testing.T) {
	f := newCaseFixture(t)
	s := f.sealSet(threeCases, CasePayloadsNone, CaseSetSelection{Kind: CaseSetSelectionAll}, nil, nil)
	bundle := f.resultBundle(caseResult(t, s.set, s.citedAll(), true), s.links())

	_, err := Build(bundle, View{Card: "outcome", ContractReport: true})
	require.ErrorContains(t, err, "needs the holder's checkpoint key")
	_, err = Build(bundle, View{Card: "outcome", ContractReport: true, CaseSet: &CaseSet{HolderCheckpointKey: holderKeyID()}, Coverage: &Coverage{HolderCheckpointKey: holderKeyID()}})
	require.ErrorContains(t, err, "not both")

	page, err := Build(bundle, View{Card: "outcome", ContractReport: true, CaseSet: &CaseSet{HolderCheckpointKey: holderKeyID()}})
	require.NoError(t, err)
	require.NotNil(t, page.CaseSet)
	assert.Zero(t, page.UnsupportedClaims, "every claim cites records the bundle carries")
	html := string(page.HTML)
	assert.Contains(t, html, `data-case-set="3"`)
	assert.Contains(t, html, "The conversation text the cases were judged on is not in this copy")
	assert.Contains(t, html, "<strong>Covers the 3 case books the holder's shelf held when the set was sealed.</strong>")
	assert.Contains(t, html, "The holder marks every published Capsule of every case as added later from older logs, not recorded as it happened.")
	assertNoticeAfterReport(t, html, caseSetNoticeGolden)
	_, err = page.Permalink("")
	require.ErrorContains(t, err, "no permalink")

	wrongKey := hex.EncodeToString(caseKey(9).Public().(ed25519.PublicKey))
	_, err = Build(bundle, View{Card: "outcome", ContractReport: true, CaseSet: &CaseSet{HolderCheckpointKey: wrongKey}})
	requireKeyMismatch(t, err, holderKeyID(), wrongKey)
}

// A case-set page is named by its presentation title, and that page seals and
// checks as any other (capsule-viewer#1080).
func TestASealedCaseSetPageIsNamedByItsTitle(t *testing.T) {
	f := newCaseFixture(t)
	s := f.sealSet(threeCases, CasePayloadsNone, CaseSetSelection{Kind: CaseSetSelectionAll}, nil, nil)
	bundle := f.resultBundle(caseResult(t, s.set, s.citedAll(), true), s.links())

	page, err := Build(bundle, View{Card: "outcome", ContractReport: true, CaseSet: &CaseSet{HolderCheckpointKey: holderKeyID()}, Presentation: &Presentation{Title: "Airline support outcomes"}})
	require.NoError(t, err)
	assert.Equal(t, "Airline support outcomes", documentTitle(t, page))

	book := newBook(t)
	_, err = SealPage(t.Context(), book, page.HTML)
	require.NoError(t, err)
	check, err := CheckPage(t.Context(), book, page.HTML)
	require.NoError(t, err)
	assert.Equal(t, PageMatch, check.Outcome)
	assert.Equal(t, "VALID", check.Verdict)
}

// caseSetNoticeGolden is the notice markup Build wrote for the three-case
// fixture of TestAReportOverCaseBooksStatesItsCasesOrRendersNothing at
// c4de0c80, before the notice moved: the move changes its place, not its
// markup. It is kept here rather than under testdata/, which capsulectl's CI
// reads, so a change to it does not run capsulectl's jobs.
// appElement is the shell's mount point, which the case-set notice follows.
const appElement = `<div id="app"></div>`

// The viewer words the notices; this package passes the facts.
func TestCaseSetNoticeCarriesTheSetsFacts(t *testing.T) {
	c := CaseSetCoverage{Selection: CaseSetSelectionPerson, Period: week, Limit: CaseSetLimit, SourceBackfillOnly: true, Own: 1800, Cases: []CaseLine{
		{Case: "a", Payloads: CasePayloadsNone, Line: "case a"}, {Case: "b", Payloads: CasePayloadsSelected, Line: "case b"}}}
	assert.Equal(t, &emitter.CaseSetNotice{Selection: "person", PeriodFrom: week.From, PeriodTo: week.To, SourceBackfillOnly: true, Own: 1800, Limit: CaseSetLimit,
		Cases: []emitter.CaseSetNoticeCase{{Line: "case a", TextWithheld: true}, {Line: "case b"}}}, caseSetNotice(c, nil))

	whole := CaseSetCoverage{Selection: CaseSetSelectionAll, Limit: CaseSetLimit, BackfillOnly: true, Cases: c.Cases[1:]}
	got := caseSetNotice(whole, nil)
	assert.Empty(t, got.Selection, "a set of the whole shelf")
	assert.Empty(t, got.PeriodFrom+got.PeriodTo)
	assert.True(t, got.BackfillOnly)
}

const caseSetNoticeGolden = `<div class="aac-banner" data-state="verified" data-case-set="3" data-imported="all" role="status"><strong>Covers the 3 case books the holder's shelf held when the set was sealed.</strong> Each case carries every record of its own book, from record 1 to the count its line gives, at a tree the holder signed, and the Result cites it. The conversation text the cases were judged on is not in this copy: each case carries its records' Capsules and headers, with their payloads withheld by digest. The holder marks every published Capsule of every case as added later from older logs, not recorded as it happened. The page's builder checked this from the file this page was made from, under the holder checkpoint key the builder obtained, when the page was built; the page does not check it again when opened. Each case is the holder&#39;s signed snapshot of its book at the tree listed: it does not show that the holder never signed another tree for the same case, nor that this is the case&#39;s latest state. The records&#39; field values are the holder&#39;s word. The &#34;added later&#34; mark is the holder&#39;s own word; this page does not check it. The set lists the case books the shelf held when it was sealed; no proof shows that none was left out. <details><summary>The 3 cases and what each carries</summary><ul><li>case urn:tau2:airline:m:task-1:trial-0: its own book, the records of this one conversation, holds 7 at its signed checkpoint, 2 of them published Capsules, all marked as added later from older logs; its conversation text is not in this copy. By record id, none of the 7 is counted in this file&#39;s 7.</li><li>case urn:tau2:airline:m:task-2:trial-0: its own book, the records of this one conversation, holds 6 at its signed checkpoint, 1 of them a published Capsule, all marked as added later from older logs; its conversation text is not in this copy. By record id, none of the 6 is counted in this file&#39;s 7.</li><li>case urn:tau2:airline:m:task-3:trial-0: its own book, the records of this one conversation, holds 6 at its signed checkpoint, 1 of them a published Capsule, all marked as added later from older logs; its conversation text is not in this copy. By record id, none of the 6 is counted in this file&#39;s 7.</li></ul></details></div>`

// assertNoticeAfterReport checks that the page carries exactly one case-set
// notice, that it is the element directly after the viewer's mount point, so
// it follows the whole report and nothing of it comes first
// (capsule-viewer#963, B-lite), and that its markup is byte for byte want.
func assertNoticeAfterReport(t *testing.T, html, want string) {
	t.Helper()
	require.Equal(t, 1, strings.Count(html, "data-case-set="), "one case-set notice")
	require.Equal(t, 1, strings.Count(html, appElement))
	before, after, _ := strings.Cut(html, appElement)
	assert.False(t, strings.Contains(before, "data-case-set="), "nothing of the notice before the report")
	assert.False(t, strings.Contains(before, `class="aac-banner"`), "no banner before the report")
	assert.True(t, strings.HasPrefix(after, want), "the notice, unchanged, is the element directly after #app; got %.200q", after)
}

// requireKeyMismatch checks a refusal for a holder key the bundle is not
// anchored under: it says why and names the key given, never the key the
// bundle is anchored under, which a caller could paste back (#1263).
func requireKeyMismatch(t *testing.T, err error, anchorKey, given string) {
	t.Helper()
	require.Error(t, err)
	assertKeyMismatch(t, err.Error(), anchorKey, given)
}

func assertKeyMismatch(t *testing.T, text, anchorKey, given string) {
	t.Helper()
	assert.Contains(t, text, "is not anchored under the given holder checkpoint key ("+given+")")
	assert.Contains(t, text, "obtain the holder's checkpoint key from the holder, never from the bundle")
	assert.Contains(t, text, "if this key came from the holder, the bundle is not the holder's")
	assert.NotContains(t, text, anchorKey)
}

// assertCaseKeyMismatch checks a case bundle's finding under a key the set
// is checked under: the key is the holder's there, so the finding blames the
// case bundle and sends no one for another key, never naming its anchor key.
func assertCaseKeyMismatch(t *testing.T, text, anchorKey, key string) {
	t.Helper()
	assert.Contains(t, text, "its bundle is not anchored under the holder checkpoint key the set is checked under ("+key+"); a case bundle under another key is not the holder's case")
	assert.NotContains(t, text, "obtain the holder's checkpoint key")
	assert.NotContains(t, text, anchorKey)
}

func TestACaseSetIsRefusedOnAnyOtherReport(t *testing.T) {
	raw := mustRead(t, bookFormBundle)
	_, err := Build(raw, View{Card: "outcome", CaseSet: &CaseSet{HolderCheckpointKey: holderKeyID()}})
	require.ErrorContains(t, err, "cites no case set")
}

func TestACaseSetGapFastOnAHugeStatedTree(t *testing.T) {
	f := newCaseFixture(t)
	book := f.writeCase(threeCases[0])
	st, raw := f.caseBundle(threeCases[0], book, CasePayloadsSelected)
	st.Entries = 1 << 40
	start := time.Now()
	_, findings := CheckCaseBundle(st, raw, holderKeyID())
	assert.Less(t, time.Since(start), 5*time.Second)
	require.Len(t, findings, 1)
	assert.Contains(t, findings[0], "records the set lists")
}

func TestACaseBundleRootedElsewhereIsAFinding(t *testing.T) {
	f := newCaseFixture(t)
	f.root = 2
	book := f.writeCase(threeCases[0])
	st, raw := f.caseBundle(threeCases[0], book, CasePayloadsSelected)
	_, findings := CheckCaseBundle(st, raw, holderKeyID())
	assert.Contains(t, joinAll(findings), "is not rooted at record 1")
}

func TestAWrappedCapsuleIsReadFromItsPayload(t *testing.T) {
	spec := caseSpec{id: "urn:tau2:airline:m:task-5:trial-0", person: "user-2", wrapped: true}
	f := newCaseFixture(t)
	book := f.writeCase(spec)
	st, raw := f.caseBundle(spec, book, CasePayloadsSelected)
	line, findings := CheckCaseBundle(st, raw, holderKeyID())
	assert.Empty(t, findings)
	assert.Equal(t, 1, line.Capsules)
	assert.True(t, line.BackfillOnly)
	// Withheld, the wrapped Capsule's mode cannot be read: a finding, never
	// counted as imported.
	st, raw = f.caseBundle(spec, book, CasePayloadsNone)
	line, findings = CheckCaseBundle(st, raw, holderKeyID())
	assert.Contains(t, joinAll(findings), "withheld under payloads none: seal this case with payloads selected")
	assert.False(t, line.BackfillOnly)
}

func TestAHeadersOnlyCaseBundleCarriesNoText(t *testing.T) {
	f := newCaseFixture(t)
	book := f.writeCase(threeCases[0])
	st, raw := f.caseBundle(threeCases[0], book, CasePayloadsNone)
	_, findings := CheckCaseBundle(st, raw, holderKeyID())
	require.Empty(t, findings)
	// The same records disclosed with their text are refused under none.
	_, selected := f.caseBundle(threeCases[0], book, CasePayloadsSelected)
	verified, err := evidencebook.VerifyBundle(selected)
	require.NoError(t, err)
	st.BundleDigest = verified.Digest
	_, findings = CheckCaseBundle(st, selected, holderKeyID())
	assert.Contains(t, joinAll(findings), "under payloads none")
}

func TestACaseSetUnderAnotherKeyIsNotTheHolders(t *testing.T) {
	f := newCaseFixtureKeyed(t, 9, 2)
	s := f.sealSet(threeCases, CasePayloadsSelected, CaseSetSelection{Kind: CaseSetSelectionAll}, nil, nil)
	bundle := f.resultBundle(caseResult(t, s.set, s.citedAll(), true), s.links())
	_, err := VerifyCaseSet(bundle, CaseSetOptions{CheckpointKey: holderKeyID()})
	requireKeyMismatch(t, err, hex.EncodeToString(caseKey(9).Public().(ed25519.PublicKey)), holderKeyID())
}

// A holder key typed in upper case, as capsulectl accepts it, names the same
// key (evidencebook#1278). Another key is still refused.
func TestAHolderKeyInAnyLetterCaseIsTheHolders(t *testing.T) {
	f := newCaseFixture(t)
	s := f.sealSet(threeCases, CasePayloadsSelected, CaseSetSelection{Kind: CaseSetSelectionAll}, nil, nil)
	bundle := f.resultBundle(caseResult(t, s.set, s.citedAll(), true), s.links())
	got, err := VerifyCaseSet(bundle, CaseSetOptions{CheckpointKey: strings.ToUpper(holderKeyID())})
	require.NoError(t, err)
	assert.Empty(t, got.Findings)
	assert.Len(t, got.Cases, len(threeCases))

	other := strings.ToUpper(hex.EncodeToString(caseKey(9).Public().(ed25519.PublicKey)))
	_, err = VerifyCaseSet(bundle, CaseSetOptions{CheckpointKey: other})
	require.Error(t, err)
}

// An unsigned checkpoint is refused as unsigned, under the holder's own
// key too, never as a key mismatch that sends the caller for another key.
func TestACaseSetUnderAnUnsignedCheckpointIsRefusedAsUnsigned(t *testing.T) {
	f := newCaseFixture(t)
	s := f.sealSet(threeCases, CasePayloadsSelected, CaseSetSelection{Kind: CaseSetSelectionAll}, nil, nil)
	bundle := edited(t, f.resultBundle(caseResult(t, s.set, s.citedAll(), true), s.links()), func(v map[string]interface{}) {
		delete(v["checkpoint"].(map[string]interface{}), "cose")
	})
	_, err := VerifyCaseSet(bundle, CaseSetOptions{CheckpointKey: holderKeyID()})
	require.ErrorContains(t, err, "the bundle's checkpoint is not signed")
	assert.NotContains(t, err.Error(), "obtain the holder's checkpoint key")
}

func TestACloseResultIsReadForItsCitations(t *testing.T) {
	// A close claim's gate needs the records it cites; reading a Result's
	// citations does not, so such a Result is never read as citing nothing.
	cited, err := resultEvidence(mustRead(t, "testdata/result/pos-example-org-close-agreed-result.json"))
	require.NoError(t, err)
	assert.NotEmpty(t, cited)
}

func TestAWithheldCitedHeaderIsNeverReadAsAnOrdinaryReport(t *testing.T) {
	f := newCaseFixture(t)
	s := f.sealSet(threeCases, CasePayloadsNone, CaseSetSelection{Kind: CaseSetSelectionAll}, nil, nil)
	bundle := f.resultBundle(caseResult(t, s.set, s.citedAll(), true), s.links())
	// The holder's bundle with every case record's header withheld.
	bundle = edited(t, bundle, func(v map[string]interface{}) {
		disclosures := v["disclosures"].(map[string]interface{})
		for _, id := range s.links() {
			delete(disclosures, id)
		}
	})
	_, err := Build(bundle, View{Card: "outcome", ContractReport: true})
	require.ErrorContains(t, err, "headers this bundle withholds")
}

func TestACaseBookUnderAnotherKeyIsAFinding(t *testing.T) {
	f := newCaseFixtureKeyed(t, 2, 9)
	s := f.sealSet(threeCases, CasePayloadsSelected, CaseSetSelection{Kind: CaseSetSelectionAll}, nil, nil)
	got, err := VerifyCaseSet(f.resultBundle(caseResult(t, s.set, s.citedAll(), true), s.links()), CaseSetOptions{CheckpointKey: holderKeyID()})
	require.NoError(t, err)
	assertCaseKeyMismatch(t, joinAll(got.Findings), hex.EncodeToString(caseKey(9).Public().(ed25519.PublicKey)), holderKeyID())
}

func TestACaseBundleCheckedUnderAnotherKeyDoesNotNameItsKey(t *testing.T) {
	f := newCaseFixture(t)
	book := f.writeCase(threeCases[0])
	st, raw := f.caseBundle(threeCases[0], book, CasePayloadsSelected)
	wrongKey := hex.EncodeToString(caseKey(9).Public().(ed25519.PublicKey))
	_, findings := CheckCaseBundle(st, raw, wrongKey)
	require.Len(t, findings, 1)
	assertCaseKeyMismatch(t, findings[0], holderKeyID(), wrongKey)
}

func TestAWrappedCapsuleEditedUnderItsIDIsNotImported(t *testing.T) {
	c := map[string]any{"format_version": "4", "canonicalization_id": canonical.CanonicalizationJCS, "action_id": "x", "provenance_mode": map[string]any{"mode": "contemporaneous"}}
	id, err := canonical.ComputeCapsuleID(c)
	require.NoError(t, err)
	c["capsule_id"] = id
	honest, err := json.Marshal(c)
	require.NoError(t, err)
	assert.True(t, wrappedCapsuleIs(honest, id))
	c["provenance_mode"] = map[string]any{"mode": "backfilled"}
	edited, err := json.Marshal(c)
	require.NoError(t, err)
	assert.False(t, wrappedCapsuleIs(edited, id), "the id no longer recomputes")
}

func TestAnInvalidResultIsNotReadAsACaseSet(t *testing.T) {
	f := newCaseFixture(t)
	s := f.sealSet(threeCases, CasePayloadsSelected, CaseSetSelection{Kind: CaseSetSelectionAll}, nil, nil)
	var doc map[string]any
	require.NoError(t, json.Unmarshal(caseResult(t, s.set, s.citedAll(), true), &doc))
	doc["claims"].([]any)[0].(map[string]any)["verdict"] = "maybe"
	raw, err := json.Marshal(doc)
	require.NoError(t, err)
	_, err = VerifyCaseSet(f.resultBundle(raw, s.links()), CaseSetOptions{CheckpointKey: holderKeyID()})
	require.ErrorContains(t, err, "Result gate")
}

var periodCases = []caseSpec{
	{id: "in-first", first: "2026-11-23T00:00:00Z", capsules: []emit.ProvenanceModeValue{emit.ProvenanceModeBackfilled}},
	{id: "in-last", first: "2026-11-29T23:59:59.5Z", person: "user-7", capsules: []emit.ProvenanceModeValue{emit.ProvenanceModeBackfilled}},
	{id: "out-after", first: "2026-11-30T00:00:00Z", capsules: []emit.ProvenanceModeValue{emit.ProvenanceModeBackfilled}},
	{id: "out-before", first: "2026-11-22T23:59:59Z", capsules: []emit.ProvenanceModeValue{emit.ProvenanceModeBackfilled}},
}

var week = &CasePeriod{From: "2026-11-23", To: "2026-11-29"}

func verifyPeriodSet(t *testing.T, specs []caseSpec, payloads string, period *CasePeriod) CaseSetCoverage {
	t.Helper()
	f := newCaseFixture(t)
	s := f.sealSet(specs, payloads, CaseSetSelection{Kind: CaseSetSelectionAll, Period: period}, nil, nil)
	bundle := f.resultBundle(caseResult(t, s.set, s.citedAll(), true), s.links())
	got, err := VerifyCaseSet(bundle, CaseSetOptions{CheckpointKey: holderKeyID()})
	require.NoError(t, err)
	return got
}

func TestACaseSetOfAPeriodStatesItAndChecksEachCaseAgainstIt(t *testing.T) {
	for _, payloads := range []string{CasePayloadsNone, CasePayloadsSelected} {
		t.Run(payloads, func(t *testing.T) {
			got := verifyPeriodSet(t, periodCases[:2], payloads, week)
			assert.Empty(t, got.Findings, "both ends of the period are inside it, the last to the end of its day")
			assert.Equal(t, week, got.Period)
			require.Len(t, got.Cases, 2)
			assert.Equal(t, "2026-11-23T00:00:00Z", got.Cases[0].FirstSource)
			assert.Equal(t, "2026-11-29T23:59:59.5Z", got.Cases[1].FirstSource)
		})
	}
}

func TestACaseOutsideTheSetsPeriodIsAFinding(t *testing.T) {
	for _, outside := range periodCases[2:] {
		got := verifyPeriodSet(t, []caseSpec{periodCases[0], outside}, CasePayloadsNone, week)
		require.Len(t, got.Findings, 1, outside.id)
		assert.Contains(t, got.Findings[0], "case "+outside.id+"'s first source row is "+outside.first)
		assert.Contains(t, got.Findings[0], "outside the set's period 2026-11-23 to 2026-11-29 (UTC)")
	}
}

func TestACaseWithNoTimedRowCannotBeInAPeriod(t *testing.T) {
	got := verifyPeriodSet(t, []caseSpec{periodCases[0], {id: "undated", capsules: []emit.ProvenanceModeValue{emit.ProvenanceModeBackfilled}}}, CasePayloadsNone, week)
	require.Len(t, got.Findings, 1)
	assert.Contains(t, got.Findings[0], "case undated carries no timed source row, so it cannot be placed in the period 2026-11-23 to 2026-11-29")
}

func TestASetWithoutAPeriodDoesNotCheckCaseTimes(t *testing.T) {
	got := verifyPeriodSet(t, periodCases, CasePayloadsNone, nil)
	assert.Empty(t, got.Findings)
	assert.Nil(t, got.Period)
}

func TestAnUnreadablePeriodIsAFinding(t *testing.T) {
	for name, period := range map[string]*CasePeriod{
		"backwards":  {From: "2026-11-29", To: "2026-11-23"},
		"not a date": {From: "last week", To: "2026-11-29"},
		"a time":     {From: "2026-11-23", To: "2026-11-29T10:00:00Z"},
	} {
		t.Run(name, func(t *testing.T) {
			got := verifyPeriodSet(t, periodCases[:1], CasePayloadsNone, period)
			require.Len(t, got.Findings, 1)
			assert.Contains(t, got.Findings[0], "case set states a period that cannot be read")
			assert.Nil(t, got.Period)
		})
	}
}

func TestACaseSourceStartIsTheEarliestTimedRow(t *testing.T) {
	got, ok, err := CaseSourceStart([][]byte{
		[]byte(`{"source_time_span":{"earliest":"2026-11-25T10:00:00+02:00"}}`),
		[]byte(`{"source_time_span":null}`),
		[]byte(`{"source_time_span":{"earliest":"2026-11-26T00:00:00Z"}}`),
	})
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "2026-11-25T08:00:00Z", got.Format(time.RFC3339Nano), "read in UTC")
	_, ok, err = CaseSourceStart([][]byte{[]byte(`{"source_time_span":null}`)})
	require.NoError(t, err)
	assert.False(t, ok)
	_, _, err = CaseSourceStart([][]byte{[]byte(`{"source_time_span":{"earliest":"yesterday"}}`)})
	assert.Error(t, err)
}

// The page Build writes over a sealed set carries the one-date words for a
// one-day period and the from-to words for a week.
func TestBuildOverAOneDaySetReadsAsOneDate(t *testing.T) {
	build := func(period *CasePeriod, specs []caseSpec) string {
		f := newCaseFixture(t)
		s := f.sealSet(specs, CasePayloadsNone, CaseSetSelection{Kind: CaseSetSelectionAll, Period: period}, nil, nil)
		bundle := f.resultBundle(caseResult(t, s.set, s.citedAll(), true), s.links())
		page, err := Build(bundle, View{Card: "outcome", ContractReport: true, CaseSet: &CaseSet{HolderCheckpointKey: holderKeyID()}})
		require.NoError(t, err)
		return string(page.HTML)
	}
	day := build(&CasePeriod{From: "2026-11-23", To: "2026-11-23"}, periodCases[:1])
	assert.Contains(t, day, "whose first source row is on 2026-11-23 (UTC)")
	assert.NotContains(t, day, "both days included")
	multi := build(week, periodCases[:2])
	assert.Contains(t, multi, "whose first source row is on 2026-11-23 to 2026-11-29 (UTC, both days included)")
}

// A set sealed before periods existed (or without one) is judged as it was:
// an import record whose time does not read is no finding there, and a
// finding only where a period needs it.
func TestAnUnreadableSourceTimeIsAFindingOnlyForAPeriod(t *testing.T) {
	bad := []caseSpec{{id: "bad-time", first: "yesterday", capsules: []emit.ProvenanceModeValue{emit.ProvenanceModeBackfilled}}}
	assert.Empty(t, verifyPeriodSet(t, bad, CasePayloadsNone, nil).Findings)
	got := verifyPeriodSet(t, bad, CasePayloadsNone, week)
	require.Len(t, got.Findings, 1)
	assert.Contains(t, got.Findings[0], `case bad-time: an import record's first source time "yesterday" does not read`)
}

// A case book holds the holder's own published records beside the imported
// conversations (evidencebook#1227): the Result may read backfill-only for
// the conversations, the check counts both, and the banner says what is
// imported and what is not.
func TestAResultMayReadBackfillOnlyBesideTheHoldersOwnRecords(t *testing.T) {
	specs := []caseSpec{
		{id: "urn:tau2:airline:m:task-1:trial-0", capsules: []emit.ProvenanceModeValue{emit.ProvenanceModeBackfilled, emit.ProvenanceModeContemporaneous, emit.ProvenanceModeContemporaneous}},
		{id: "urn:tau2:airline:m:task-2:trial-0", capsules: []emit.ProvenanceModeValue{emit.ProvenanceModeBackfilled}},
	}
	for _, stated := range []bool{true, false} {
		f := newCaseFixture(t)
		s := f.sealSet(specs, CasePayloadsNone, CaseSetSelection{Kind: CaseSetSelectionAll}, nil, nil)
		bundle := f.resultBundle(caseResult(t, s.set, s.citedAll(), stated), s.links())
		got, err := VerifyCaseSet(bundle, CaseSetOptions{CheckpointKey: holderKeyID()})
		require.NoError(t, err)
		assert.Empty(t, got.Findings, "stated backfill-only: %v", stated)
		assert.False(t, got.BackfillOnly)
		assert.True(t, got.SourceBackfillOnly)
		assert.Equal(t, 2, got.Own)
		require.Len(t, got.Cases, 2)
		assert.Equal(t, 1, got.Cases[0].Imported)
		assert.Equal(t, 2, got.Cases[0].Own)
		assert.Equal(t, 3, got.Cases[0].Capsules)
		assert.Contains(t, got.Cases[0].Line, "1 marked as added later from older logs, 2 not marked that way")
		assert.Equal(t, got.Cases[0].Record, s.bundles[specs[0].id])
	}
}

func TestACaseWithNoImportedRecordIsNotCoveredByABackfillOnlyResult(t *testing.T) {
	f := newCaseFixture(t)
	specs := []caseSpec{threeCases[1], {id: "urn:tau2:airline:m:task-9:trial-0", capsules: []emit.ProvenanceModeValue{emit.ProvenanceModeContemporaneous, emit.ProvenanceModeContemporaneous}}}
	s := f.sealSet(specs, CasePayloadsNone, CaseSetSelection{Kind: CaseSetSelectionAll}, nil, nil)
	bundle := f.resultBundle(caseResult(t, s.set, s.citedAll(), false), s.links())
	got, err := VerifyCaseSet(bundle, CaseSetOptions{CheckpointKey: holderKeyID()})
	require.NoError(t, err)
	assert.Empty(t, got.Findings, "a Result that does not read backfill-only is not contradicted")
	assert.False(t, got.SourceBackfillOnly)
	assert.Contains(t, got.Cases[1].Line, "none marked as added later from older logs")
}

// A page over a 2-day, 3-case set carries each case's UTC day as its page
// setting (evidencebook#1227, capsule-viewer#828): two cases on one day, one
// whose offset time crosses UTC midnight, and a case with no timed row left
// out.
func TestAPageOverACaseSetCarriesEachCasesFirstSourceDay(t *testing.T) {
	b := []emit.ProvenanceModeValue{emit.ProvenanceModeBackfilled}
	specs := []caseSpec{
		{id: "urn:t:a", first: "2026-11-23T01:00:00Z", capsules: b},
		{id: "urn:t:b", first: "2026-11-23T23:59:59Z", capsules: b},
		{id: "urn:t:c", first: "2026-11-23T20:30:00-05:00", capsules: b},
	}
	f := newCaseFixture(t)
	s := f.sealSet(specs, CasePayloadsNone, CaseSetSelection{Kind: CaseSetSelectionAll}, nil, nil)
	bundle := f.resultBundle(caseResult(t, s.set, s.citedAll(), true), s.links())
	page, err := Build(bundle, View{Card: "outcome", ContractReport: true, CaseSet: &CaseSet{HolderCheckpointKey: holderKeyID()}})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{
		s.bundles["urn:t:a"]: "2026-11-23",
		s.bundles["urn:t:b"]: "2026-11-23",
		s.bundles["urn:t:c"]: "2026-11-24",
	}, page.CaseDays, "two cases on 11-23, one crossing UTC midnight onto 11-24")
	html := string(page.HTML)
	assert.Contains(t, html, `"caseDays"`, "the page carries the setting")
	for record, day := range page.CaseDays {
		assert.Contains(t, html, `"`+record+`":"`+day+`"`)
	}
	assert.Contains(t, html, "as added later from older logs", "the case-set banner is on the same page as the setting")

	untimed := []caseSpec{specs[0], {id: "urn:t:u", capsules: b}}
	f = newCaseFixture(t)
	s = f.sealSet(untimed, CasePayloadsNone, CaseSetSelection{Kind: CaseSetSelectionAll}, nil, nil)
	bundle = f.resultBundle(caseResult(t, s.set, s.citedAll(), true), s.links())
	page, err = Build(bundle, View{Card: "outcome", ContractReport: true, CaseSet: &CaseSet{HolderCheckpointKey: holderKeyID()}})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{s.bundles["urn:t:a"]: "2026-11-23"}, page.CaseDays, "a case with no timed source row has no day")
	assert.NotContains(t, string(page.HTML), s.bundles["urn:t:u"]+`":"`)
}

// resultBundleWithholding is resultBundle with payloads selected and the
// named case_bundle records' payloads withheld by commitment, as `disclose
// --payloads selected --withhold-payload` builds it.
func (f *caseFixture) resultBundleWithholding(doc []byte, links []string, withhold ...string) []byte {
	t := f.t
	var cites []evidencebook.Link
	for _, id := range links {
		cites = append(cites, evidencebook.Link{Type: evidencebook.Cites, Target: id})
	}
	sealedResult, _, _, err := f.profile.SealResult(f.ctx, doc, caseContract, cites, func() (evidencebook.Record, bool, error) { return evidencebook.Record{}, false, nil },
		func(e evidencebook.Entry) (evidencebook.Record, error) { return f.profile.Append(f.ctx, e) })
	require.NoError(t, err)
	build := func(w []string) []byte {
		built, err := f.profile.Bundle(f.ctx, evidencebook.BundleRequest{Root: sealedResult.RecordID, Payloads: evidencebook.PayloadsSelected, Withhold: w,
			Extensions: map[string]json.RawMessage{"contract-report/v1": json.RawMessage(`{}`)}})
		require.NoError(t, err)
		return built.JSON
	}
	probe, err := evidencebook.VerifyBundle(build(nil))
	require.NoError(t, err)
	var digests []string
	for _, r := range probe.Records {
		for _, id := range withhold {
			if r.RecordID == id && r.Header != nil {
				digests = append(digests, r.Header.PayloadCommitments...)
			}
		}
	}
	require.Len(t, digests, len(withhold))
	return build(digests)
}

func TestACaseWithheldByCommitmentIsNotCarriedNotAFinding(t *testing.T) {
	f := newCaseFixture(t)
	s := f.sealSet(threeCases, CasePayloadsSelected, CaseSetSelection{Kind: CaseSetSelectionAll}, nil, nil)
	gone := s.bundles[threeCases[2].id]
	bundle := f.resultBundleWithholding(caseResult(t, s.set, s.citedAll(), true), s.links(), gone)
	got, err := VerifyCaseSet(bundle, CaseSetOptions{CheckpointKey: holderKeyID()})
	require.NoError(t, err)
	assert.Empty(t, got.Findings)
	require.Len(t, got.Cases, 3)
	assert.Equal(t, 1, got.NotCarried)
	assert.False(t, got.Cases[0].NotCarried)
	assert.True(t, got.Cases[2].NotCarried)
	assert.Equal(t, gone, got.Cases[2].Record)
	assert.Contains(t, got.Cases[2].Line, "not in this copy")
	assert.Equal(t, "case "+got.Cases[2].Case+": its own book holds 6 records at its signed checkpoint. That book is not in this copy.", got.Cases[2].Line)
	assert.Contains(t, got.NotCarriedLimit(), "fetch it by Evidence Request")
	assert.Equal(t, CaseSetLimit, got.Limit, "the page's limit is unchanged: the viewer's banner states not-carried cases")
	assert.Contains(t, got.NotCarriedLimit(), "1 of the 3 cases is not carried in this copy")
	assert.Contains(t, CaseSetCoverage{NotCarried: 2, Cases: make([]CaseLine, 3)}.NotCarriedLimit(), "2 of the 3 cases are not carried")
	assert.Empty(t, CaseSetCoverage{Cases: make([]CaseLine, 3)}.NotCarriedLimit())
	assert.True(t, got.TextWithheld)
}

func TestACaseBundleNotCarriedNeedsTheCommitmentAndNoPayload(t *testing.T) {
	f := newCaseFixture(t)
	s := f.sealSet(threeCases, CasePayloadsSelected, CaseSetSelection{Kind: CaseSetSelectionAll}, nil, nil)
	record := CaseBundleRecord{RecordID: s.bundles[threeCases[2].id], Statement: nil, Payload: nil}
	assert.False(t, CaseBundleNotCarried(record), "an absent payload with no commitment in a verified header is a gap")
	record.Commitment = "sha256:00"
	assert.True(t, CaseBundleNotCarried(record))
	record.Payload = []byte("x")
	assert.False(t, CaseBundleNotCarried(record), "a carried payload is checked, never read as withheld")
}

func TestNotCarriedCasesDoNotHideTheCarriedOnes(t *testing.T) {
	all := CaseSetSelection{Kind: CaseSetSelectionAll}
	verify := func(t *testing.T, f *caseFixture, s sealed, backfillOnly bool, gone ...string) CaseSetCoverage {
		t.Helper()
		bundle := f.resultBundleWithholding(caseResult(t, s.set, s.citedAll(), backfillOnly), s.links(), gone...)
		got, err := VerifyCaseSet(bundle, CaseSetOptions{CheckpointKey: holderKeyID()})
		require.NoError(t, err)
		return got
	}
	t.Run("a carried case that is not backfill still contradicts a backfill-only Result", func(t *testing.T) {
		f := newCaseFixture(t)
		specs := []caseSpec{threeCases[0], {id: "urn:tau2:airline:m:task-9:trial-0", capsules: []emit.ProvenanceModeValue{emit.ProvenanceModeContemporaneous}}}
		s := f.sealSet(specs, CasePayloadsSelected, all, nil, nil)
		got := verify(t, f, s, true, s.bundles[specs[0].id])
		assert.Equal(t, 1, got.NotCarried)
		assert.Contains(t, joinAll(got.Findings), "reads backfill-only, but a case of the set holds no record marked as imported")
	})
	t.Run("a person set may hold a not-carried case", func(t *testing.T) {
		f := newCaseFixture(t)
		s := f.sealSet(threeCases[:2], CasePayloadsSelected, CaseSetSelection{Kind: CaseSetSelectionPerson}, map[string]string{PersonField: "user-7"}, nil)
		got := verify(t, f, s, true, s.bundles[threeCases[0].id])
		assert.Empty(t, got.Findings)
		assert.Equal(t, 1, got.NotCarried)
		assert.False(t, got.BackfillOnly, "a set with a case not read is not claimed backfill-only")
		assert.False(t, got.SourceBackfillOnly)
		notice := caseSetNotice(got, nil)
		require.Len(t, notice.Cases, 2)
		assert.True(t, notice.Cases[0].TextWithheld, "a not-carried case's text is not in the copy, whatever mode it states")
		assert.False(t, notice.BackfillOnly)
	})
	t.Run("a page is built over a case whose book is not in the copy and states it", func(t *testing.T) {
		f := newCaseFixture(t)
		s := f.sealSet(threeCases[:2], CasePayloadsSelected, all, nil, nil)
		bundle := f.resultBundleWithholding(caseResult(t, s.set, s.citedAll(), true), s.links(), s.bundles[threeCases[0].id])
		page, err := Build(bundle, View{Card: "outcome", ContractReport: true, CaseSet: &CaseSet{HolderCheckpointKey: holderKeyID()}})
		require.NoError(t, err)
		notice := caseSetNotice(*page.CaseSet, nil)
		assert.Equal(t, 1, notice.NotCarried)
		assert.True(t, notice.Cases[0].NotCarried)
		assert.False(t, notice.Cases[1].NotCarried)
		assert.Contains(t, string(page.HTML), "The other case is not in this copy, so this page does not check its records", "the case-set banner states the uncarried case")
	})
	t.Run("a not-carried case still states a readable payloads mode", func(t *testing.T) {
		f := newCaseFixture(t)
		s := f.sealSet(threeCases[:1], CasePayloadsSelected, all, nil, func(st *CaseBundleStatement, _ *[]byte) { st.Payloads = "bogus" })
		got := verify(t, f, s, true, s.bundles[threeCases[0].id])
		assert.Contains(t, joinAll(got.Findings), `its case_bundle states payloads "bogus"`)
	})
	t.Run("a set with no carried case reads as backfill-only to no one", func(t *testing.T) {
		f := newCaseFixture(t)
		s := f.sealSet(threeCases[:2], CasePayloadsSelected, all, nil, nil)
		got := verify(t, f, s, true, s.citedAll()...)
		assert.Empty(t, got.Findings)
		assert.Equal(t, 2, got.NotCarried)
		assert.False(t, got.BackfillOnly)
		assert.False(t, got.SourceBackfillOnly)
		assert.True(t, got.TextWithheld)
	})
}

// payloadIn is the payload a bundle carries for record id.
func payloadIn(t *testing.T, bundle []byte, id string) []byte {
	t.Helper()
	verified, err := evidencebook.VerifyBundle(bundle)
	require.NoError(t, err)
	for _, r := range verified.Records {
		if r.RecordID == id && r.Header != nil && len(r.Header.PayloadCommitments) == 1 {
			payload := verified.Payloads[r.Header.PayloadCommitments[0]]
			require.NotNil(t, payload)
			return payload
		}
	}
	t.Fatalf("the bundle carries no payload for %s", id)
	return nil
}

// fetchedCase seals specs, builds the Result bundle twice (carrying every
// case, and leaving out the bundles of the cases named by gone), and returns
// both with the set.
func fetchedCase(t *testing.T, specs []caseSpec, selection CaseSetSelection, edit func(*CaseBundleStatement, *[]byte), gone ...int) (full, partial []byte, s sealed) {
	t.Helper()
	f := newCaseFixture(t)
	s = f.sealSet(specs, CasePayloadsSelected, selection, nil, edit)
	var ids []string
	for _, i := range gone {
		ids = append(ids, s.bundles[specs[i].id])
	}
	doc := caseResult(t, s.set, s.citedAll(), true)
	full = f.resultBundleWithholding(doc, s.links())
	partial = f.resultBundleWithholding(doc, s.links(), ids...)
	return full, partial, s
}

func TestAFetchedCaseIsCheckedAsACarriedOne(t *testing.T) {
	full, partial, s := fetchedCase(t, threeCases, CaseSetSelection{Kind: CaseSetSelectionAll}, nil, 2)
	gone := s.bundles[threeCases[2].id]
	want, err := VerifyCaseSet(full, CaseSetOptions{CheckpointKey: holderKeyID()})
	require.NoError(t, err)
	got, err := VerifyCaseSet(partial, CaseSetOptions{CheckpointKey: holderKeyID(), Fetched: map[string][]byte{gone: payloadIn(t, full, gone)}})
	require.NoError(t, err)
	assert.Empty(t, got.Findings)
	assert.Zero(t, got.NotCarried)
	require.Len(t, got.Cases, 3)
	assert.True(t, got.Cases[2].Fetched)
	assert.False(t, got.Cases[0].Fetched)
	assert.Equal(t, want.BackfillOnly, got.BackfillOnly, "with the case fetched, the set reads as the full copy does")
	assert.Equal(t, want.SourceBackfillOnly, got.SourceBackfillOnly)
	got.Cases[2].Fetched = false
	// The second file was built after the first, from a log that had grown:
	// only the count of the file's records differs.
	count := regexp.MustCompile(`this file's \d+`)
	for i := range got.Cases {
		got.Cases[i].Line = count.ReplaceAllString(got.Cases[i].Line, "this file's N")
		want.Cases[i].Line = count.ReplaceAllString(want.Cases[i].Line, "this file's N")
	}
	assert.Equal(t, want.Cases, got.Cases)
}

func TestAFetchedBundleMustBeTheCommittedOne(t *testing.T) {
	full, partial, s := fetchedCase(t, threeCases, CaseSetSelection{Kind: CaseSetSelectionAll}, nil, 2)
	gone, other := s.bundles[threeCases[2].id], s.bundles[threeCases[0].id]
	got, err := VerifyCaseSet(partial, CaseSetOptions{CheckpointKey: holderKeyID(), Fetched: map[string][]byte{gone: payloadIn(t, full, other)}})
	require.NoError(t, err)
	require.Len(t, got.Findings, 1)
	assert.Contains(t, got.Findings[0], "the fetched bundle is not the one its case_bundle's payload commitment names")
	assert.Equal(t, got.Findings, got.Cases[2].Findings, "the finding is the case's own")
	assert.Empty(t, got.Cases[0].Findings)
	assert.False(t, got.Cases[2].Fetched)
	assert.Equal(t, 1, got.NotCarried, "a bundle that is not the committed one leaves the case not carried")
}

func TestAFetchedCaseFailsWhatACarriedOneFails(t *testing.T) {
	t.Run("a statement whose root is not the bundle's", func(t *testing.T) {
		full, partial, s := fetchedCase(t, threeCases[:2], CaseSetSelection{Kind: CaseSetSelectionAll},
			func(st *CaseBundleStatement, _ *[]byte) { st.Root = strings.Repeat("0", len(st.Root)) }, 1)
		gone := s.bundles[threeCases[1].id]
		got, err := VerifyCaseSet(partial, CaseSetOptions{CheckpointKey: holderKeyID(), Fetched: map[string][]byte{gone: payloadIn(t, full, gone)}})
		require.NoError(t, err)
		var line CaseLine
		for _, l := range got.Cases {
			if l.Record == gone {
				line = l
			}
		}
		require.NotEmpty(t, line.Findings, "a fetched case is checked against its statement")
		assert.Contains(t, joinAll(got.Findings), "case "+threeCases[1].id)
	})
	t.Run("a case outside the set's period", func(t *testing.T) {
		specs := []caseSpec{periodCases[0], periodCases[2]}
		full, partial, s := fetchedCase(t, specs, CaseSetSelection{Kind: CaseSetSelectionAll, Period: week}, nil, 1)
		gone := s.bundles[specs[1].id]
		withheld, err := VerifyCaseSet(partial, CaseSetOptions{CheckpointKey: holderKeyID()})
		require.NoError(t, err)
		assert.Empty(t, withheld.Findings, "not carried, the case's period is not checked")
		got, err := VerifyCaseSet(partial, CaseSetOptions{CheckpointKey: holderKeyID(), Fetched: map[string][]byte{gone: payloadIn(t, full, gone)}})
		require.NoError(t, err)
		require.Len(t, got.Findings, 1)
		assert.Contains(t, got.Findings[0], "outside the set's period")
	})
}

func TestAFetchedBundleIsOnlyForACaseLeftOut(t *testing.T) {
	full, partial, s := fetchedCase(t, threeCases, CaseSetSelection{Kind: CaseSetSelectionAll}, nil, 2)
	carried := s.bundles[threeCases[0].id]
	_, err := VerifyCaseSet(partial, CaseSetOptions{CheckpointKey: holderKeyID(), Fetched: map[string][]byte{carried: payloadIn(t, full, carried)}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not a case_bundle this bundle leaves out")
	_, err = VerifyCaseSet(partial, CaseSetOptions{CheckpointKey: holderKeyID(), Fetched: map[string][]byte{"no-such-record": []byte("{}")}})
	require.Error(t, err)
}

func TestAFetchedBundleIsOnlyForACaseTheSetLists(t *testing.T) {
	f := newCaseFixture(t)
	all := CaseSetSelection{Kind: CaseSetSelectionAll}
	s := f.sealSet(threeCases[:2], CasePayloadsSelected, all, nil, nil)
	// Another set's case bundle, cited by the Result and left out by its
	// commitment, but not listed by the set the Result reads.
	other := f.sealSet(threeCases[2:], CasePayloadsSelected, all, nil, nil)
	stray := other.bundles[threeCases[2].id]
	doc := caseResult(t, s.set, append(s.citedAll(), stray), true)
	links := append(s.links(), stray)
	full := f.resultBundleWithholding(doc, links)
	partial := f.resultBundleWithholding(doc, links, stray)
	_, err := VerifyCaseSet(partial, CaseSetOptions{CheckpointKey: holderKeyID(), Fetched: map[string][]byte{stray: payloadIn(t, full, stray)}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "which the case set does not list")
}

// A case_bundle statement that disagrees with its set entry is a finding
// whatever becomes of the bundle: carried, not carried, or fetched but not
// the one the commitment names.
func TestACaseBundleStatementThatDisagreesWithItsSetEntryIsAFinding(t *testing.T) {
	entry := CaseSetEntry{Case: "case-a", LogID: "log-a", Entries: 3, Root: "root-a", Record: "rec-a"}
	st := CaseBundleStatement{RecordVersion: CaseBundleVersion, Case: "case-a", LogID: "log-a", Entries: 4, Root: "root-a", Payloads: CasePayloadsSelected}
	body, err := json.Marshal(st)
	require.NoError(t, err)
	for name, record := range map[string]CaseBundleRecord{
		"not carried":         {RecordID: "rec-a", Statement: body, Commitment: "sha256:c"},
		"fetched, wrong":      {RecordID: "rec-a", Statement: body, Commitment: "sha256:c", Payload: []byte("{}"), fetched: true, fetchMismatch: true},
		"no payload no proof": {RecordID: "rec-a", Statement: body},
	} {
		t.Run(name, func(t *testing.T) {
			_, findings := checkCaseBundleRecord(entry, record, holderKeyID(), nil)
			assert.Contains(t, joinAll(findings), "case case-a's case_bundle states log-a at 4 records, not the log-a at 3 the set lists")
		})
	}
}

// zeroedSignature rewrites the signature of one record of a case bundle (the
// last one carried) and restates its digest, as a holder who sealed such a
// bundle would. id receives that record's capsule id.
func zeroedSignature(t *testing.T, id *string) func(*CaseBundleStatement, *[]byte) {
	return func(st *CaseBundleStatement, raw *[]byte) {
		var bundle map[string]any
		decoder := json.NewDecoder(bytes.NewReader(*raw))
		decoder.UseNumber()
		require.NoError(t, decoder.Decode(&bundle))
		records := bundle["records"].([]any)
		require.Greater(t, len(records), 1)
		record := records[len(records)-1].(map[string]any)
		record["signature"] = strings.Repeat("0", len(record["signature"].(string)))
		*id = record["capsule_id"].(string)
		out, err := json.Marshal(bundle)
		require.NoError(t, err)
		digest, err := aacbundle.BundleDigest(bundle)
		require.NoError(t, err)
		*raw, st.BundleDigest = out, digest
	}
}

// The case bundles' record signatures are checked, not only their structure
// (actionstate#2213).
func TestACaseSetsRecordSignaturesAreChecked(t *testing.T) {
	specs := []caseSpec{{id: "case-a", capsules: []emit.ProvenanceModeValue{emit.ProvenanceModeBackfilled}}}
	// check also runs Build, which must refuse the page exactly when the set
	// check finds something.
	check := func(t *testing.T, f *caseFixture, edit func(*CaseBundleStatement, *[]byte), keys []cosekey.Key) CaseSetCoverage {
		set := f.sealSet(specs, CasePayloadsSelected, CaseSetSelection{Kind: CaseSetSelectionAll}, nil, edit)
		bundle := f.resultBundle(caseResult(t, set.set, set.citedAll(), true), append(set.citedAll(), set.set))
		coverage, err := VerifyCaseSet(bundle, CaseSetOptions{CheckpointKey: holderKeyID(), ProducerKeys: keys})
		require.NoError(t, err)
		_, err = Build(bundle, View{Card: "outcome", ContractReport: true, CaseSet: &CaseSet{HolderCheckpointKey: holderKeyID()}, ProducerKeys: keys})
		if len(coverage.Findings) == 0 {
			require.NoError(t, err)
		} else {
			require.ErrorContains(t, err, coverage.Findings[0])
		}
		return coverage
	}
	t.Run("invalid signature", func(t *testing.T) {
		var id string
		coverage := check(t, newCaseFixture(t), zeroedSignature(t, &id), nil)
		assert.Contains(t, joinAll(coverage.Findings), "case case-a: record "+id+"'s signature is invalid")
	})
	t.Run("a bundle over the record limit keeps that refusal", func(t *testing.T) {
		records := `"records":[null` + strings.Repeat(",null", evidencebook.MaxReplyItems) + `]}`
		for prefix, want := range map[string]string{
			`{`: "limit: records",
			// A member name of the bundle's own that reads like the refusal.
			`{"bundle record signatures: ":{"A":1,"a":2},`: "bundle record signatures: ",
		} {
			_, findings := CheckCaseBundle(CaseBundleStatement{Case: "case-a", Payloads: CasePayloadsSelected}, []byte(prefix+records), holderKeyID())
			require.Len(t, findings, 1)
			assert.Contains(t, findings[0], "case case-a: its bundle does not verify: ")
			assert.Contains(t, findings[0], want)
			assert.NotContains(t, findings[0], "signature is invalid")
			assert.NotContains(t, findings[0], "carries no signature")
		}
	})
	t.Run("ML-DSA without the key", func(t *testing.T) {
		f, _ := newMLDSACaseFixture(t)
		coverage := check(t, f, nil, nil)
		assert.Regexp(t, `case case-a: record [0-9a-f]{64}'s signature could not be checked`, joinAll(coverage.Findings))
	})
	t.Run("ML-DSA with the key", func(t *testing.T) {
		f, key := newMLDSACaseFixture(t)
		coverage := check(t, f, nil, []cosekey.Key{key})
		assert.Empty(t, coverage.Findings)
	})
}

// evidencebook#2486: the rules no carried case shows failed, or met.
func TestRulesWithoutExample(t *testing.T) {
	claims := func(triples ...string) []byte {
		var out []any
		for i := 0; i+2 < len(triples); i += 3 {
			out = append(out, map[string]any{"requirement_ref": triples[i], "verdict": triples[i+1],
				"evidence": []any{map[string]any{"digest": triples[i+2]}, map[string]any{"digest": "set"}}})
		}
		doc, err := json.Marshal(map[string]any{"claims": out})
		require.NoError(t, err)
		return doc
	}
	cases := []CaseLine{{Record: "a"}, {Record: "b", NotCarried: true}}
	failed, passed, qualified, err := rulesWithoutExample(claims(
		"kept", "met", "a", "kept", "met", "b", // a carried case shows it met
		"tone", "not_met", "b", "tone", "met", "a", // failed only in b
		"greet", "met", "b", "later", "not_evaluable", "b", "scope", "out_of_scope", "b",
		"other", "not_met", "unlisted", "", "met", "b",
	), cases)
	require.NoError(t, err)
	assert.Equal(t, []string{"tone"}, failed)
	assert.Equal(t, []string{"greet"}, passed)

	// One requirement id under two contracts: a carried example of one is not
	// an example of the other.
	two := []byte(`{"claims":[
		{"contract_ref":"a@1","requirement_ref":"r1","verdict":"met","evidence":[{"digest":"b"}]},
		{"contract_ref":"b@1","requirement_ref":"r1","verdict":"met","evidence":[{"digest":"a"}]}]}`)
	assert.False(t, qualified)
	_, passed, qualified, err = rulesWithoutExample(two, cases)
	require.NoError(t, err)
	assert.Equal(t, []string{"r1 (a@1)"}, passed)
	assert.True(t, qualified)
	notice := caseSetNotice(CaseSetCoverage{NoExamplePassed: passed, noExampleQualified: qualified},
		&Contract{Text: `{"requirements":[{"id":"r1 (a@1)","statement":"Another contract's words"}]}`})
	assert.Equal(t, passed, notice.NoExamplePassed)

	_, _, _, err = rulesWithoutExample([]byte("{"), cases)
	require.Error(t, err)
}

func TestAPageNamesTheRulesWithNoCarriedExample(t *testing.T) {
	f := newCaseFixture(t)
	s := f.sealSet(threeCases[:2], CasePayloadsSelected, CaseSetSelection{Kind: CaseSetSelectionAll}, nil, nil)
	result := caseResult(t, s.set, s.citedAll(), true)
	view := View{Card: "outcome", ContractReport: true, CaseSet: &CaseSet{HolderCheckpointKey: holderKeyID()}}

	page, err := Build(f.resultBundleWithholding(result, s.links(), s.bundles[threeCases[0].id]), view)
	require.NoError(t, err)
	assert.Empty(t, page.CaseSet.NoExamplePassed, "the carried case shows the requirement met")

	page, err = Build(f.resultBundleWithholding(result, s.links(), s.citedAll()...), view)
	require.NoError(t, err)
	assert.Equal(t, []string{"ticket-handled"}, page.CaseSet.NoExamplePassed)
	assert.Empty(t, page.CaseSet.NoExampleFailed)
	assert.Contains(t, string(page.HTML), "No case in this copy shows a pass of ticket-handled.")
	assert.Contains(t, string(page.HTML), "This page names no endpoint for fetching cases.")

	view.FetchEndpoint = "https://cases.example"
	page, err = Build(f.resultBundleWithholding(result, s.links(), s.citedAll()...), view)
	require.NoError(t, err)
	assert.Contains(t, string(page.HTML), "<nobr>--endpoint</nobr> https://cases.example <nobr>--all</nobr>")
	assert.NotContains(t, string(page.HTML), "This page names no endpoint")

	// A page that carries every case names no endpoint and no lack of one.
	page, err = Build(f.resultBundleWithholding(result, s.links()), view)
	require.NoError(t, err)
	assert.NotContains(t, string(page.HTML), "book report fetch")
}

// A claim over several cases does not say which of them failed.
func TestAFailureOverSeveralCasesIsShownOnlyWhenAllAreCarried(t *testing.T) {
	result := []byte(`{"claims":[{"contract_ref":"c","requirement_ref":"a","verdict":"not_met","evidence":[{"digest":"1"},{"digest":"2"}]},
		{"contract_ref":"c","requirement_ref":"b","verdict":"met","evidence":[{"digest":"1"},{"digest":"2"}]}]}`)
	failed, passed, _, err := rulesWithoutExample(result, []CaseLine{{Record: "1"}, {Record: "2", NotCarried: true}})
	require.NoError(t, err)
	assert.Equal(t, []string{"a"}, failed)
	assert.Empty(t, passed)
}

func TestTheNoticeNamesRulesByTheContractsStatements(t *testing.T) {
	contract := &Contract{Text: `{"requirements":[{"id":"art5.x","statement":"No manipulation"}]}`}
	notice := caseSetNotice(CaseSetCoverage{NotCarried: 1, NoExampleFailed: []string{"art5.x", "other.rule"}}, contract)
	assert.Equal(t, []string{"No manipulation", "other.rule"}, notice.NoExampleFailed)
	assert.Nil(t, notice.NoExamplePassed)
	assert.Equal(t, []string{"art5.x"}, caseSetNotice(CaseSetCoverage{NoExampleFailed: []string{"art5.x"}}, nil).NoExampleFailed)
}

// The last sentence of a case line says what the page compared
// (actionstate#3439).
func TestACaseLineSaysWhetherItsRecordsAreAlsoInTheFile(t *testing.T) {
	build := func(t *testing.T, publishToo bool) CaseLine {
		t.Helper()
		f := newCaseFixture(t)
		specs := []caseSpec{{id: "urn:tau2:airline:m:task-1:trial-0", wrapped: true}}
		s := f.sealSet(specs, CasePayloadsSelected, CaseSetSelection{Kind: CaseSetSelectionAll}, nil, nil)
		cited, links := s.citedAll(), s.links()
		if publishToo {
			c := f.wrappedElsewhere
			published, err := f.profile.Append(f.ctx, evidencebook.Entry{RecordType: recordTypePublishedCapsule, EpistemicType: evidencebook.ProducerClaim, SubjectRef: c.CapsuleID, Links: []evidencebook.Link{},
				Payloads: [][]byte{c.Payload, c.Envelope}})
			require.NoError(t, err)
			cited, links = append(cited, published.RecordID), append(links, published.RecordID)
		}
		bundle := f.resultBundleWithholding(caseResult(t, s.set, cited, true), links)
		got, err := VerifyCaseSet(bundle, CaseSetOptions{CheckpointKey: holderKeyID()})
		require.NoError(t, err)
		require.Len(t, got.Cases, 1)
		return got.Cases[0]
	}
	t.Run("none", func(t *testing.T) {
		line := build(t, false)
		assert.Regexp(t, `its own book, the records of this one conversation, holds 6 at its signed checkpoint, 1 of them a published Capsule, .*\. By record id, none of the 6 is counted in this file's \d+\.$`, line.Line)
	})
	t.Run("a Capsule published into both books", func(t *testing.T) {
		assert.Regexp(t, `older logs\.$`, build(t, true).Line, "the Capsule is found, and sealed records leave no count to state")
	})
	t.Run("the plural, and nothing when not every record was compared", func(t *testing.T) {
		file := &CaseSetFile{Records: 11, Names: map[string]bool{"a": true, "c": true}, IDs: map[string]bool{"a": true}}
		book := [][]string{{"a"}, {"b", "c"}, {"d"}}
		assert.Equal(t, " 2 of the 3 are also among this file's 11.", overlapSentence(book, 3, file))
		unread := &CaseSetFile{Records: 11, Names: file.Names, IDs: file.IDs, Unread: true}
		assert.Equal(t, " By record id, 1 of the 2 is also among this file's 11.", overlapSentence([][]string{{"a"}, {"z"}}, 2, unread))
		assert.Empty(t, overlapSentence(book, 3, unread), "a Capsule found under another record id: no count can be stated")
		assert.Equal(t, " By record id, none of the 1 is counted in this file's 11.", overlapSentence([][]string{{"z"}}, 1, unread))
		assert.Equal(t, " None of the 1 is counted in this file's 11.", overlapSentence([][]string{{"z"}}, 1, file))
		assert.Empty(t, overlapSentence(book, 4, file))
		assert.Empty(t, overlapSentence(book, 3, nil))
	})
}

func TestAMigratedEntryNamesACapsuleOnlyWhenItPublishedOne(t *testing.T) {
	for _, tc := range []struct {
		statement string
		payloads  []string
		names     int
	}{{`{"capsule":true}`, nil, 2}, {`{}`, []string{"p"}, 2}, {`{}`, nil, 1}} {
		r := evidencebook.PeerRecord{RecordID: "r", Header: &evidencebook.Header{RecordType: recordTypeBackfilledEntry, SubjectRef: "c",
			PayloadCommitments: tc.payloads, Statement: json.RawMessage(tc.statement)}}
		assert.Len(t, recordNames(r), tc.names, "%s %v", tc.statement, tc.payloads)
	}
}
