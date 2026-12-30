// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/cryptotest"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Group 7 (1/5): pinned-bytes tests for deal_terms_seal.go, targeting the
// paths not fixed by existing tests (audit survivors TS02-TS05, TS08-TS10,
// TS12-TS15, TS18-TS19, TS21-TS26, TS28).
//
// Wall-clock note: sealTermsResult (deal_terms_seal.go:214) reads cli.Clock()
// for the sealed Capsule timestamp (affecting record_id / checkpoint size).
// Tests verify the timestamp parses as UTC RFC3339 seconds inside the exact
// zero-padding [before, after] window, tie book CommittedAt and signed
// checkpoint time to the shelf clock and generated_at to the case input, and
// pin exact raw bytes, Capsule metadata, seal struct fields, witness state
// maps, and complete CLI refusal/success states against deal/go/v0.51.0.

type pg7TermsSealFixture struct {
	PayloadAndResult []pg7TermsPayloadCase    `json:"payload_and_result"`
	SealResults      []pg7SealTermsCase       `json:"seal_results"`
	LogWitnessStates []pg7LogWitnessStateCase `json:"log_witness_states"`
	ShareCLI         []pg7ShareTermsCLICase   `json:"share_cli"`
}

type pg7TermsPayloadCase struct {
	Name        string            `json:"name"`
	RawBytes    *pgSharedRawBytes `json:"raw_bytes,omitempty"`
	JCS         string            `json:"jcs,omitempty"`
	Digest      string            `json:"digest,omitempty"`
	ReturnedNil *bool             `json:"returned_nil,omitempty"`
	ReturnedJCS string            `json:"returned_jcs,omitempty"`
	Err         *pg7ErrRecord     `json:"err,omitempty"`
}

type pg7SealTermsCase struct {
	Name                string                `json:"name"`
	Seq                 uint64                `json:"seq,omitempty"`
	LogID               string                `json:"log_id,omitempty"`
	Retry               bool                  `json:"retry,omitempty"`
	Checkpoint          uint64                `json:"checkpoint,omitempty"`
	State               string                `json:"state,omitempty"`
	ResultsBook         pgSharedBookState     `json:"results_book"`
	ActionID            string                `json:"action_id,omitempty"`
	Developer           string                `json:"developer,omitempty"`
	Operator            string                `json:"operator,omitempty"`
	SubjectRef          string                `json:"subject_ref,omitempty"`
	HeaderStatementNone bool                  `json:"header_statement_none,omitempty"`
	CommittedAt         string                `json:"committed_at,omitempty"`
	PayloadRaw          *pgSharedRawBytes     `json:"payload_raw,omitempty"`
	PayloadJCS          string                `json:"payload_jcs,omitempty"`
	PayloadDigest       string                `json:"payload_digest,omitempty"`
	ResultGeneratedAt   string                `json:"result_generated_at,omitempty"`
	ReturnedSealJCS     string                `json:"returned_seal_jcs,omitempty"`
	StoreBefore         *pgSharedStoreSummary `json:"store_before,omitempty"`
	StoreAfter          *pgSharedStoreSummary `json:"store_after,omitempty"`
	StoreUnchanged      *bool                 `json:"store_unchanged,omitempty"`
	Err                 *pg7ErrRecord         `json:"err,omitempty"`
}

type pg7LogWitnessStateCase struct {
	Name   string        `json:"name"`
	JCS    string        `json:"jcs,omitempty"`
	Digest string        `json:"digest,omitempty"`
	Err    *pg7ErrRecord `json:"err,omitempty"`
}

type pg7ShareTermsCLICase struct {
	Name               string                `json:"name"`
	StdoutRaw          *pgSharedRawBytes     `json:"stdout_raw,omitempty"`
	StdoutJCS          string                `json:"stdout_jcs,omitempty"`
	Stderr             *string               `json:"stderr,omitempty"`
	ExitCode           int                   `json:"exit_code"`
	FilesWritten       []string              `json:"files_written,omitempty"`
	ResultsBook        *pgSharedBookState    `json:"results_book,omitempty"`
	DisclosedCount     int                   `json:"disclosed_count,omitempty"`
	RecordCount        int                   `json:"record_count,omitempty"`
	BundleCompactMatch bool                  `json:"bundle_compact_match,omitempty"`
	DisclosedPayload   string                `json:"disclosed_payload_jcs,omitempty"`
	DisclosuresCount   int                   `json:"disclosures_count"`
	RecordedShareMatch bool                  `json:"recorded_share_match,omitempty"`
	FileUnchanged      bool                  `json:"file_unchanged,omitempty"`
	StoreBefore        *pgSharedStoreSummary `json:"store_before,omitempty"`
	StoreAfter         *pgSharedStoreSummary `json:"store_after,omitempty"`
	StoreUnchanged     *bool                 `json:"store_unchanged,omitempty"`
	Err                *pg7ErrRecord         `json:"err,omitempty"`
}

func TestPinnedTermsSeal(t *testing.T) {
	pg7IsolateEnv(t)
	cryptotest.SetGlobalRandom(t, 7100)
	ctx := t.Context()
	ownDig := pg7Hex32("own-half")
	peerDig := pg7Hex32("peer-half")
	peerPub := pg7PubHex(pg7Key("terms-peer"))
	baseRes := pg7MakeReconcileResult(pg7DealID, peerPub, ownDig, peerDig, "2026-11-02T10:10:00Z", 1)

	var out pg7TermsSealFixture

	// 1. termsPayload, termsPayloadResult, resultDocumentOf, withoutGeneratedAt.
	doc, err := resultDocumentOf(baseRes)
	require.NoError(t, err)
	docJCS, docDig := pg7JCS(t, doc)
	out.PayloadAndResult = append(out.PayloadAndResult, pg7TermsPayloadCase{
		Name: "result_document_of", JCS: docJCS, Digest: docDig,
	})

	stripped, err := withoutGeneratedAt(doc)
	require.NoError(t, err)
	stripRaw, stripJCS, stripDig := pgSharedRawJSON(t, stripped)
	out.PayloadAndResult = append(out.PayloadAndResult, pg7TermsPayloadCase{
		Name: "without_generated_at", RawBytes: &stripRaw, JCS: stripJCS, Digest: stripDig,
	})

	cryptotest.SetGlobalRandom(t, 7101)
	payload, err := termsPayload(pg7DealID, doc)
	require.NoError(t, err)
	payRaw, payJCS, payDig := pgSharedRawJSON(t, payload)
	out.PayloadAndResult = append(out.PayloadAndResult, pg7TermsPayloadCase{
		Name: "terms_payload_deterministic", RawBytes: &payRaw, JCS: payJCS, Digest: payDig,
	})

	roundDoc, err := termsPayloadResult(payload)
	require.NoError(t, err)
	roundJCS, roundDig := pg7JCS(t, roundDoc)
	out.PayloadAndResult = append(out.PayloadAndResult, pg7TermsPayloadCase{
		Name: "terms_payload_result_ok", JCS: roundJCS, Digest: roundDig,
	})

	for _, bad := range []struct {
		name string
		raw  string
	}{
		{"terms_payload_result_wrong_type", `{"type":"other_kind","result":{"result_version":"0"}}`},
		{"terms_payload_result_missing_result", `{"type":"deal_terms_result"}`},
		{"terms_payload_result_non_object_result", `{"type":"deal_terms_result","result":"not-an-object"}`},
		{"terms_payload_result_bad_json", `{not-json`},
	} {
		retMap, rErr := termsPayloadResult([]byte(bad.raw))
		require.Error(t, rErr, bad.name)
		isNil := retMap == nil
		retJCS, _ := pg7JCS(t, retMap)
		out.PayloadAndResult = append(out.PayloadAndResult, pg7TermsPayloadCase{
			Name: bad.name, ReturnedNil: &isNil, ReturnedJCS: retJCS, Err: pg7ErrOf(rErr, ""),
		})
	}

	// 2. sealTermsResult: resolver refusals (all 3 slices: Evidence,
	// Presentation.Evidence, Proofs), CheckResult refusal, success + stored
	// capsule/payload + retry + second distinct issuance.
	{
		party := newPG7V0Party(t, "pg7-terms-seal", false)
		party.openV0Deal(pg7DealID)
		halves := map[string]bool{ownDig: true, peerDig: true}
		strangerDig := pg7Hex32("stranger-half")
		dbPath := party.session.p.Connection.Database

		resultsBookState := func() pgSharedBookState {
			return pgSharedResultsBookState(t, party.session.shelf, dealResultsLogID(pg7DealID))
		}
		recordSealRefusal := func(name string, res *evidencebook.DealReconcileResult) {
			stBefore, snapBefore := pgSharedCaptureStore(t, dbPath)
			retSeal, rErr := party.session.sealTermsResult(ctx, pg7DealID, res, halves)
			require.Error(t, rErr, name)
			stAfter, snapAfter := pgSharedCaptureStore(t, dbPath)
			unchanged := snapBefore == snapAfter
			retSealJCS, _ := pg7JCS(t, retSeal)
			out.SealResults = append(out.SealResults, pg7SealTermsCase{
				Name:            name,
				ResultsBook:     resultsBookState(),
				ReturnedSealJCS: retSealJCS,
				StoreBefore:     &stBefore,
				StoreAfter:      &stAfter,
				StoreUnchanged:  &unchanged,
				Err:             pg7ErrOf(rErr, party.dir),
			})
		}

		// Refusal 1: claim.Evidence cites unadmitted half.
		badEv := pg7MakeReconcileResult(pg7DealID, peerPub, ownDig, strangerDig, "2026-11-02T10:10:00Z", 1)
		badEv.Claims[0].Presentation.Evidence = []evidencebook.EvidenceRef{{Digest: ownDig, DigestAlg: "SHA-256"}}
		recordSealRefusal("refuse_unadmitted_claim_evidence", &badEv)

		// Refusal 2: claim.Presentation.Evidence cites unadmitted half while claim.Evidence is valid.
		badPres := pg7MakeReconcileResult(pg7DealID, peerPub, ownDig, peerDig, "2026-11-02T10:10:00Z", 1)
		badPres.Claims[0].Presentation.Evidence = append(badPres.Claims[0].Presentation.Evidence, evidencebook.EvidenceRef{Digest: strangerDig, DigestAlg: "SHA-256"})
		recordSealRefusal("refuse_unadmitted_presentation_evidence", &badPres)

		// Refusal 3: claim.Proofs cites unadmitted half while Evidence & Presentation are valid.
		badProof := pg7MakeReconcileResult(pg7DealID, peerPub, ownDig, peerDig, "2026-11-02T10:10:00Z", 1)
		badProof.Claims[1].Proofs = []evidencebook.EvidenceRef{{Digest: strangerDig, DigestAlg: "SHA-256"}}
		recordSealRefusal("refuse_unadmitted_claim_proofs", &badProof)

		// Refusal 4: CheckResult rejects malformed Result schema (invalid result_version).
		badSchema := pg7MakeReconcileResult(pg7DealID, peerPub, ownDig, peerDig, "2026-11-02T10:10:00Z", 1)
		badSchema.ResultVersion = "999"
		recordSealRefusal("refuse_invalid_result_schema", &badSchema)

		// Success 1: first seal on results book (no witness -> state "sealed").
		res1 := pg7MakeReconcileResult(pg7DealID, peerPub, ownDig, peerDig, "2026-11-02T10:10:00Z", 1)
		before := time.Now()
		cryptotest.SetGlobalRandom(t, 7102)
		seal1, sErr := party.session.sealTermsResult(ctx, pg7DealID, &res1, halves)
		after := time.Now()
		require.NoError(t, sErr)
		require.NotEmpty(t, seal1.RecordID)

		book, oErr := party.session.shelf.Open(ctx, dealResultsLogID(pg7DealID))
		require.NoError(t, oErr)
		recs, qErr := book.Query(ctx, evidencebook.Filter{RecordType: evidencebook.RecordTypeEvidenceResult})
		require.NoError(t, qErr)
		require.Len(t, recs, 1)
		require.Equal(t, seal1.RecordID, recs[0].RecordID)
		require.Equal(t, seal1.Seq, recs[0].Seq)
		require.Equal(t, pg7BaseTime.Format(time.RFC3339), recs[0].Header.CommittedAt)

		vp1, vErr := party.session.verifiedPayload(ctx, recs[0].RecordID)
		require.NoError(t, vErr)
		vp1Raw, vp1JCS, vp1Dig := pgSharedRawJSON(t, vp1)
		vp1Doc, dErr := termsPayloadResult(vp1)
		require.NoError(t, dErr)
		require.Equal(t, res1.GeneratedAt, vp1Doc["generated_at"], "stored payload generated_at must equal case input")

		rb1, _, rbErr := party.session.resultsBundle(ctx, pg7DealID, seal1.RecordID, nil)
		require.NoError(t, rbErr)
		require.True(t, pgSharedCheckBundleCheckpointTimes(t, rb1).Equal(pg7BaseTime),
			"results bundle signed checkpoint time must equal shelf clock and JSON time")
		rawRecs, ok := rb1["records"].([]interface{})
		require.True(t, ok)
		require.Len(t, rawRecs, 1)
		cap1, ok := rawRecs[0].(map[string]interface{})
		require.True(t, ok)
		capActionID, _ := cap1["action_id"].(string)
		capDev, _ := cap1["developer"].(string)
		capOp, _ := cap1["operator"].(string)
		capTS, _ := cap1["timestamp"].(string)
		pg7CheckRFC3339InWindow(t, capTS, before, after)

		out.SealResults = append(out.SealResults, pg7SealTermsCase{
			Name:                "seal_first_success",
			Seq:                 seal1.Seq,
			LogID:               seal1.LogID,
			Retry:               seal1.Retry,
			Checkpoint:          seal1.Checkpoint,
			State:               seal1.State,
			ResultsBook:         resultsBookState(),
			ActionID:            capActionID,
			Developer:           capDev,
			Operator:            capOp,
			SubjectRef:          recs[0].Header.SubjectRef,
			HeaderStatementNone: len(recs[0].Header.Statement) == 0,
			CommittedAt:         recs[0].Header.CommittedAt,
			PayloadRaw:          &vp1Raw,
			PayloadJCS:          vp1JCS,
			PayloadDigest:       vp1Dig,
			ResultGeneratedAt:   res1.GeneratedAt,
		})

		// Success 2: retry with a different GeneratedAt matches newest and reuses it.
		resRetry := pg7MakeReconcileResult(pg7DealID, peerPub, ownDig, peerDig, "2026-11-02T10:55:00Z", 1)
		sealRetry, sErr := party.session.sealTermsResult(ctx, pg7DealID, &resRetry, halves)
		require.NoError(t, sErr)
		require.Equal(t, seal1.RecordID, sealRetry.RecordID)
		out.SealResults = append(out.SealResults, pg7SealTermsCase{
			Name:              "seal_retry_reuses_newest",
			Seq:               sealRetry.Seq,
			LogID:             sealRetry.LogID,
			Retry:             sealRetry.Retry,
			Checkpoint:        sealRetry.Checkpoint,
			State:             sealRetry.State,
			ResultsBook:       resultsBookState(),
			ResultGeneratedAt: resRetry.GeneratedAt,
		})

		// Success 3: second distinct issuance (matched=0) seals seq 2.
		res2 := pg7MakeReconcileResult(pg7DealID, peerPub, ownDig, peerDig, "2026-11-02T10:20:00Z", 0)
		before2 := time.Now()
		cryptotest.SetGlobalRandom(t, 7103)
		seal2, sErr := party.session.sealTermsResult(ctx, pg7DealID, &res2, halves)
		after2 := time.Now()
		require.NoError(t, sErr)
		require.NotEqual(t, seal1.RecordID, seal2.RecordID)
		vp2, vErr := party.session.verifiedPayload(ctx, seal2.RecordID)
		require.NoError(t, vErr)
		vp2Raw, vp2JCS, vp2Dig := pgSharedRawJSON(t, vp2)
		vp2Doc, dErr := termsPayloadResult(vp2)
		require.NoError(t, dErr)
		require.Equal(t, res2.GeneratedAt, vp2Doc["generated_at"], "stored 2nd payload generated_at must equal case input")
		rb2, _, rbErr := party.session.resultsBundle(ctx, pg7DealID, seal2.RecordID, nil)
		require.NoError(t, rbErr)
		require.True(t, pgSharedCheckBundleCheckpointTimes(t, rb2).Equal(pg7BaseTime))
		rawRecs2, ok := rb2["records"].([]interface{})
		require.True(t, ok && len(rawRecs2) == 2)
		cap2, ok := rawRecs2[1].(map[string]interface{})
		require.True(t, ok)
		cap2TS, _ := cap2["timestamp"].(string)
		pg7CheckRFC3339InWindow(t, cap2TS, before2, after2)
		out.SealResults = append(out.SealResults, pg7SealTermsCase{
			Name:              "seal_second_distinct_issuance",
			Seq:               seal2.Seq,
			LogID:             seal2.LogID,
			Retry:             seal2.Retry,
			Checkpoint:        seal2.Checkpoint,
			State:             seal2.State,
			ResultsBook:       resultsBookState(),
			PayloadRaw:        &vp2Raw,
			PayloadJCS:        vp2JCS,
			PayloadDigest:     vp2Dig,
			ResultGeneratedAt: res2.GeneratedAt,
		})
	}

	// 3. logWitnessState & tickPending: not_configured, scheduled (no ticks,
	// with tick due), pending (tickPending exact fields), unverified (bad receipt),
	// witnessed (extent all), and witnessed part with scheduled/pending/unverified rest.
	{
		latestCP := func(b *evidencebook.Book) evidencebook.Checkpoint {
			cps, cErr := b.Checkpoints(ctx)
			require.NoError(t, cErr)
			require.NotEmpty(t, cps)
			return cps[len(cps)-1]
		}

		// 3a: not_configured (no witness on profile).
		noWit := newPG7V0Party(t, "pg7-lws-nowit", false)
		noWit.openV0Deal(pg7DealID)
		book, oErr := noWit.session.shelf.Open(ctx, dealLogID(pg7DealID))
		require.NoError(t, oErr)
		cp := latestCP(book)
		st, lErr := noWit.session.logWitnessState(ctx, dealLogID(pg7DealID), cp.Statement)
		require.NoError(t, lErr)
		jcs, dig := pg7JCS(t, st)
		out.LogWitnessStates = append(out.LogWitnessStates, pg7LogWitnessStateCase{
			Name: "not_configured", JCS: jcs, Digest: dig,
		})

		// 3b: witness configured — walk through scheduled (no ticks), pending,
		// unverified (bad receipt via tickPending), witnessed (all), then a
		// later step -> part + scheduled (with due), then tick -> part + pending,
		// then bad receipt -> part + unverified.
		wit := newPG7V0Party(t, "pg7-lws-wit", true)
		events := wit.openV0Deal(pg7DealID)
		book, oErr = wit.session.shelf.Open(ctx, dealLogID(pg7DealID))
		require.NoError(t, oErr)
		cp1 := latestCP(book)

		// Scheduled before any tick (no "due").
		stSched0, lErr := wit.session.logWitnessState(ctx, dealLogID(pg7DealID), cp1.Statement)
		require.NoError(t, lErr)
		jcs, dig = pg7JCS(t, stSched0)
		out.LogWitnessStates = append(out.LogWitnessStates, pg7LogWitnessStateCase{
			Name: "scheduled_no_ticks", JCS: jcs, Digest: dig,
		})

		// Tick 1 without delivery -> pending (exercises tickPending all fields!).
		wit.tickAndDeliver(time.Hour, nil, time.Time{}, false, false)
		stPending, lErr := wit.session.logWitnessState(ctx, dealLogID(pg7DealID), cp1.Statement)
		require.NoError(t, lErr)
		jcs, dig = pg7JCS(t, stPending)
		out.LogWitnessStates = append(out.LogWitnessStates, pg7LogWitnessStateCase{
			Name: "pending_after_tick", JCS: jcs, Digest: dig,
		})

		// Deliver a receipt signed by the wrong key -> tickPending returns witnessUnverified().
		strangerKey := pg7Key("pg7-lws-stranger")
		witBad := newPG7V0Party(t, "pg7-lws-bad", true)
		witBad.openV0Deal(pg7DealID)
		bookBad, oErr := witBad.session.shelf.Open(ctx, dealLogID(pg7DealID))
		require.NoError(t, oErr)
		cpBad := latestCP(bookBad)
		witBad.tickAndDeliver(time.Hour, strangerKey, witBad.now.Add(5*time.Minute), true, false)
		stBad, lErr := witBad.session.logWitnessState(ctx, dealLogID(pg7DealID), cpBad.Statement)
		require.NoError(t, lErr)
		jcs, dig = pg7JCS(t, stBad)
		out.LogWitnessStates = append(out.LogWitnessStates, pg7LogWitnessStateCase{
			Name: "unverified_bad_receipt_in_tick_pending", JCS: jcs, Digest: dig,
		})

		// Deliver a valid receipt on tick 1 -> witnessed (extent "all").
		// Re-use a fresh party so tick 1 receives the valid witness key cleanly.
		witGood := newPG7V0Party(t, "pg7-lws-good", true)
		eventsGood := witGood.openV0Deal(pg7DealID)
		bookGood, oErr := witGood.session.shelf.Open(ctx, dealLogID(pg7DealID))
		require.NoError(t, oErr)
		cpGood1 := latestCP(bookGood)
		witGood.tickAndDeliver(time.Hour, witGood.witnessKey, pg7BaseTime.Add(65*time.Minute), true, true)
		stAll, lErr := witGood.session.logWitnessState(ctx, dealLogID(pg7DealID), cpGood1.Statement)
		require.NoError(t, lErr)
		jcs, dig = pg7JCS(t, stAll)
		out.LogWitnessStates = append(out.LogWitnessStates, pg7LogWitnessStateCase{
			Name: "witnessed_all", JCS: jcs, Digest: dig,
		})

		// Seal step 2 after tick 1 -> extent "part" with rest="scheduled" (carrying "due"!).
		witGood.now = witGood.now.Add(10 * time.Minute)
		_ = witGood.sealV0Step(pg7DealID, eventsGood, dealEvent{
			Kind:    "message",
			Message: &dealMessage{From: "counterparty", Channel: "web", Text: "Order shipped"},
		}, false)
		cpGood2 := latestCP(bookGood)
		stPartSched, lErr := witGood.session.logWitnessState(ctx, dealLogID(pg7DealID), cpGood2.Statement)
		require.NoError(t, lErr)
		jcs, dig = pg7JCS(t, stPartSched)
		out.LogWitnessStates = append(out.LogWitnessStates, pg7LogWitnessStateCase{
			Name: "witnessed_part_rest_scheduled_with_due", JCS: jcs, Digest: dig,
		})

		// Tick 2 without delivery -> extent "part" with rest="pending"!
		witGood.tickAndDeliver(time.Hour, nil, time.Time{}, false, false)
		stPartPending, lErr := witGood.session.logWitnessState(ctx, dealLogID(pg7DealID), cpGood2.Statement)
		require.NoError(t, lErr)
		jcs, dig = pg7JCS(t, stPartPending)
		out.LogWitnessStates = append(out.LogWitnessStates, pg7LogWitnessStateCase{
			Name: "witnessed_part_rest_pending", JCS: jcs, Digest: dig,
		})

		// Point 11: Tick 2 with a bad receipt signed by strangerKey -> extent "part" with rest="unverified"!
		witPartBad := newPG7V0Party(t, "pg7-lws-part-bad", true)
		eventsPartBad := witPartBad.openV0Deal(pg7DealID)
		bookPartBad, oErr := witPartBad.session.shelf.Open(ctx, dealLogID(pg7DealID))
		require.NoError(t, oErr)
		witPartBad.tickAndDeliver(time.Hour, witPartBad.witnessKey, pg7BaseTime.Add(65*time.Minute), true, true)
		witPartBad.now = witPartBad.now.Add(10 * time.Minute)
		_ = witPartBad.sealV0Step(pg7DealID, eventsPartBad, dealEvent{
			Kind:    "message",
			Message: &dealMessage{From: "counterparty", Channel: "web", Text: "Order shipped"},
		}, false)
		cpPartBad2 := latestCP(bookPartBad)
		witPartBad.tickAndDeliver(time.Hour, strangerKey, witPartBad.now.Add(5*time.Minute), true, false)
		stPartUnver, lErr := witPartBad.session.logWitnessState(ctx, dealLogID(pg7DealID), cpPartBad2.Statement)
		require.NoError(t, lErr)
		jcs, dig = pg7JCS(t, stPartUnver)
		out.LogWitnessStates = append(out.LogWitnessStates, pg7LogWitnessStateCase{
			Name: "witnessed_part_rest_unverified", JCS: jcs, Digest: dig,
		})
		_ = events
	}

	// 4. shareTermsResult via real CLI (`deal terms-result --share counterparty`)
	// with isolated XDG_CONFIG_HOME: refusals (legacy deal, no results book,
	// empty results book, unknown --record, existing file refused & untouched)
	// and success paths (default picks newest of 2, explicit --record picks 1st).
	{
		// 4a: legacy deal (!s.onBook) refusal via direct method call.
		legParty := newPG7V0Party(t, "pg7-share-legacy", false)
		legEvents := legParty.openV0Deal(pg7DealID)
		legDB := legParty.session.p.Connection.Database
		legDirSnap := pgSharedDirSnapshot(t, legParty.dir)
		legBefore, snapLegBefore := pgSharedCaptureStore(t, legDB)
		legParty.session.onBook = false
		cmd := dealTermsResultCommand()
		var legOutBuf, legErrBuf bytes.Buffer
		cmd.SetOut(&legOutBuf)
		cmd.SetErr(&legErrBuf)
		cmd.SetContext(ctx)
		lErr := legParty.session.shareTermsResult(cmd, pg7DealID, legEvents, "", "the seller", filepath.Join(legParty.dir, "leg.json"))
		require.Error(t, lErr)
		legParty.session.onBook = true
		legAfter, snapLegAfter := pgSharedCaptureStore(t, legDB)
		legUnchanged := snapLegBefore == snapLegAfter
		legOutRaw := pgSharedRawBytesOf(legOutBuf.Bytes())
		out.ShareCLI = append(out.ShareCLI, pg7ShareTermsCLICase{
			Name:           "refuse_legacy_deal",
			StdoutRaw:      &legOutRaw,
			Stderr:         pgSharedStrPtr(pg7NormPath(legErrBuf.String(), legParty.dir)),
			ExitCode:       cli.ExitCode(lErr),
			FilesWritten:   pgSharedDirChanges(t, legParty.dir, legDirSnap),
			StoreBefore:    &legBefore,
			StoreAfter:     &legAfter,
			StoreUnchanged: &legUnchanged,
			Err:            pg7ErrOf(lErr, legParty.dir),
		})

		// 4b: CLI on a fresh deal with no results book yet (starts from a deal with nothing noted).
		pShare := newPG7V0Party(t, "pg7-share-cli", false)
		pShare.openV0Deal(pg7DealID)
		shareDB := pShare.session.p.Connection.Database
		noBookState := pgSharedResultsBookState(t, pShare.session.shelf, dealResultsLogID(pg7DealID))
		require.False(t, noBookState.Exists, "fresh deal must have no results book")
		noBookOut := filepath.Join(pShare.dir, "no-book.json")
		noBookSnap := pgSharedDirSnapshot(t, pShare.dir)
		nbBefore, snapNBBefore := pgSharedCaptureStore(t, shareDB)
		stdout, stderr, cliErr := pShare.runCLI("terms-result", "--deal", pg7DealID, "--share", "counterparty", "--recipient", "the seller", "--out", noBookOut)
		require.Error(t, cliErr)
		assert.NoFileExists(t, noBookOut)
		nbAfter, snapNBAfter := pgSharedCaptureStore(t, shareDB)
		nbUnchanged := snapNBBefore == snapNBAfter
		nbOutRaw := pgSharedRawBytesOf([]byte(pg7NormPath(stdout, pShare.dir)))
		out.ShareCLI = append(out.ShareCLI, pg7ShareTermsCLICase{
			Name:           "cli_refuse_no_results_book",
			StdoutRaw:      &nbOutRaw,
			Stderr:         pgSharedStrPtr(pg7NormPath(stderr, pShare.dir)),
			ExitCode:       cli.ExitCode(cliErr),
			FilesWritten:   pgSharedDirChanges(t, pShare.dir, noBookSnap),
			ResultsBook:    &noBookState,
			StoreBefore:    &nbBefore,
			StoreAfter:     &nbAfter,
			StoreUnchanged: &nbUnchanged,
			Err:            pg7ErrOf(cliErr, pShare.dir),
		})

		// 4b2 (Points 2 & 11): CLI on a deal whose results book EXISTS in
		// shelf.Books (holding a non-result observation record) but has 0
		// EvidenceResult records, exercising deal_terms_seal.go:424 and
		// proving no-book (`exists: false`) and empty-of-results book
		// (`exists: true, records: 0`) read distinctly.
		pEmptyBook := newPG7V0Party(t, "pg7-share-empty-book", false)
		pEmptyBook.openV0Deal(pg7DealID)
		emptyBook, openEmptyErr := pEmptyBook.session.shelf.Open(ctx, dealResultsLogID(pg7DealID))
		require.NoError(t, openEmptyErr)
		_, appendEmptyErr := emptyBook.Append(ctx, evidencebook.Entry{
			RecordType:    "observation",
			EpistemicType: evidencebook.ObservedEvent,
		})
		require.NoError(t, appendEmptyErr)
		emptyBookState := pgSharedResultsBookState(t, pEmptyBook.session.shelf, dealResultsLogID(pg7DealID))
		require.True(t, emptyBookState.Exists && emptyBookState.Records == 0, "empty results book must exist with 0 EvidenceResult records")
		emptyBookDB := pEmptyBook.session.p.Connection.Database
		emptyBookOut := filepath.Join(pEmptyBook.dir, "empty-book.json")
		emptySnap := pgSharedDirSnapshot(t, pEmptyBook.dir)
		ebBefore, snapEBBefore := pgSharedCaptureStore(t, emptyBookDB)
		stdout, stderr, cliErr = pEmptyBook.runCLI("terms-result", "--deal", pg7DealID, "--share", "counterparty", "--recipient", "the seller", "--out", emptyBookOut)
		require.Error(t, cliErr)
		assert.NoFileExists(t, emptyBookOut)
		ebAfter, snapEBAfter := pgSharedCaptureStore(t, emptyBookDB)
		ebUnchanged := snapEBBefore == snapEBAfter
		ebOutRaw := pgSharedRawBytesOf([]byte(pg7NormPath(stdout, pEmptyBook.dir)))
		out.ShareCLI = append(out.ShareCLI, pg7ShareTermsCLICase{
			Name:           "cli_refuse_empty_results_book",
			StdoutRaw:      &ebOutRaw,
			Stderr:         pgSharedStrPtr(pg7NormPath(stderr, pEmptyBook.dir)),
			ExitCode:       cli.ExitCode(cliErr),
			FilesWritten:   pgSharedDirChanges(t, pEmptyBook.dir, emptySnap),
			ResultsBook:    &emptyBookState,
			StoreBefore:    &ebBefore,
			StoreAfter:     &ebAfter,
			StoreUnchanged: &ebUnchanged,
			Err:            pg7ErrOf(cliErr, pEmptyBook.dir),
		})

		// 4c: Seal 2 distinct results (seq 1 matched=1, seq 2 matched=0) then run CLI.
		pShare.reopen()
		require.NoError(t, pShare.session.useDeal(ctx, pg7DealID, false))
		halves := map[string]bool{ownDig: true, peerDig: true}
		r1 := pg7MakeReconcileResult(pg7DealID, peerPub, ownDig, peerDig, "2026-11-02T10:10:00Z", 1)
		cryptotest.SetGlobalRandom(t, 7104)
		s1, err := pShare.session.sealTermsResult(ctx, pg7DealID, &r1, halves)
		require.NoError(t, err)
		vp1, err := pShare.session.verifiedPayload(ctx, s1.RecordID)
		require.NoError(t, err)
		vp1JCS, _ := pg7RawJCS(t, vp1)

		r2 := pg7MakeReconcileResult(pg7DealID, peerPub, ownDig, peerDig, "2026-11-02T10:20:00Z", 0)
		cryptotest.SetGlobalRandom(t, 7105)
		s2, err := pShare.session.sealTermsResult(ctx, pg7DealID, &r2, halves)
		require.NoError(t, err)
		vp2, err := pShare.session.verifiedPayload(ctx, s2.RecordID)
		require.NoError(t, err)
		vp2JCS, _ := pg7RawJCS(t, vp2)
		twoRecsState := pgSharedResultsBookState(t, pShare.session.shelf, dealResultsLogID(pg7DealID))

		// Refusal: unknown --record.
		badRecOut := filepath.Join(pShare.dir, "bad-rec.json")
		badRecSnap := pgSharedDirSnapshot(t, pShare.dir)
		brBefore, snapBRBefore := pgSharedCaptureStore(t, shareDB)
		stdout, stderr, cliErr = pShare.runCLI("terms-result", "--deal", pg7DealID, "--share", "counterparty", "--recipient", "the seller", "--record", "rec-does-not-exist", "--out", badRecOut)
		require.Error(t, cliErr)
		assert.NoFileExists(t, badRecOut)
		brAfter, snapBRAfter := pgSharedCaptureStore(t, shareDB)
		brUnchanged := snapBRBefore == snapBRAfter
		brOutRaw := pgSharedRawBytesOf([]byte(pg7NormPath(stdout, pShare.dir)))
		out.ShareCLI = append(out.ShareCLI, pg7ShareTermsCLICase{
			Name:           "cli_refuse_unknown_record",
			StdoutRaw:      &brOutRaw,
			Stderr:         pgSharedStrPtr(pg7NormPath(stderr, pShare.dir)),
			ExitCode:       cli.ExitCode(cliErr),
			FilesWritten:   pgSharedDirChanges(t, pShare.dir, badRecSnap),
			ResultsBook:    &twoRecsState,
			StoreBefore:    &brBefore,
			StoreAfter:     &brAfter,
			StoreUnchanged: &brUnchanged,
			Err:            pg7ErrOf(cliErr, pShare.dir),
		})

		// Refusal: existing output file with different content is refused and untouched.
		existingOut := filepath.Join(pShare.dir, "existing.json")
		sentinel := []byte("preexisting-content-must-not-change\n")
		require.NoError(t, os.WriteFile(existingOut, sentinel, 0o600))
		pShare.reopen()
		exSnap := pgSharedDirSnapshot(t, pShare.dir)
		exBefore, snapExBefore := pgSharedCaptureStore(t, shareDB)
		stdout, stderr, cliErr = pShare.runCLI("terms-result", "--deal", pg7DealID, "--share", "counterparty", "--recipient", "the seller", "--out", existingOut)
		require.Error(t, cliErr)
		gotExisting, rErr := os.ReadFile(existingOut)
		require.NoError(t, rErr)
		exAfter, snapExAfter := pgSharedCaptureStore(t, shareDB)
		exUnchanged := snapExBefore == snapExAfter
		exOutRaw := pgSharedRawBytesOf([]byte(pg7NormPath(stdout, pShare.dir)))
		pShare.reopen()
		var discAfterRefusal int
		require.NoError(t, pShare.session.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM deal_disclosures WHERE deal_id=?`, pg7DealID).Scan(&discAfterRefusal))
		out.ShareCLI = append(out.ShareCLI, pg7ShareTermsCLICase{
			Name:             "cli_refuse_existing_file",
			StdoutRaw:        &exOutRaw,
			Stderr:           pgSharedStrPtr(pg7NormPath(stderr, pShare.dir)),
			ExitCode:         cli.ExitCode(cliErr),
			FilesWritten:     pgSharedDirChanges(t, pShare.dir, exSnap),
			ResultsBook:      &twoRecsState,
			FileUnchanged:    bytes.Equal(sentinel, gotExisting),
			DisclosuresCount: discAfterRefusal,
			StoreBefore:      &exBefore,
			StoreAfter:       &exAfter,
			StoreUnchanged:   &exUnchanged,
			Err:              pg7ErrOf(cliErr, pShare.dir),
		})

		// Success A: default (no --record) selects newest (s2), writes bundle,
		// discloses only s2's payload, and records share in disclosures log.
		shareNewest := filepath.Join(pShare.dir, "share-newest.json")
		stdout, stderr, cliErr = pShare.runCLI("terms-result", "--deal", pg7DealID, "--share", "counterparty", "--recipient", "the seller", "--out", shareNewest)
		require.NoError(t, cliErr, stdout+stderr)
		var outMap map[string]any
		pg7UnmarshalStrict(t, []byte(stdout), &outMap)
		require.Equal(t, s2.RecordID, outMap["record_id"], "default --share must select newest sealed Result")
		shareObj, ok := outMap["share"].(map[string]any)
		require.True(t, ok, "share must be an object")
		shareDigest, ok := shareObj["disclosure_record"].(string)
		require.True(t, ok)
		require.Len(t, shareDigest, 64)

		bundleBytes, rErr := os.ReadFile(shareNewest)
		require.NoError(t, rErr)
		var bMap map[string]any
		pg7UnmarshalStrict(t, bundleBytes, &bMap)
		require.True(t, pgSharedCheckBundleCheckpointTimes(t, bMap).Equal(pg7BaseTime))
		compactBundle, cErr := json.Marshal(bMap)
		require.NoError(t, cErr)
		bundleCompactMatch := bytes.Equal(compactBundle, bundleBytes)
		require.True(t, bundleCompactMatch, "written bundle bytes must match exact compact json.Marshal output (no trailing newline/whitespace)")

		discs, ok := bMap["disclosures"].(map[string]any)
		require.True(t, ok)
		recsList, ok := bMap["records"].([]any)
		require.True(t, ok)
		dEntry, ok := discs[s2.RecordID].(map[string]any)
		require.True(t, ok, "newest record must be disclosed")
		_, hasSibling := discs[s1.RecordID]
		require.False(t, hasSibling, "earlier record must be withheld")
		disclosedJCS, _ := pg7JCS(t, dEntry["agent_input"])
		require.Equal(t, vp2JCS, disclosedJCS)

		pShare.reopen()
		recorded, recErr := pShare.session.recordedCounterpartyShare(ctx, pg7DealID, digestBytesHex(bundleBytes))
		require.NoError(t, recErr)
		require.True(t, recorded)
		var storedDigest string
		var discCount1 int
		require.NoError(t, pShare.session.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM deal_disclosures WHERE deal_id=?`, pg7DealID).Scan(&discCount1))
		require.NoError(t, pShare.session.db.QueryRowContext(ctx, `SELECT record_digest FROM deal_disclosures WHERE deal_id=? ORDER BY n DESC LIMIT 1`, pg7DealID).Scan(&storedDigest))
		require.Equal(t, storedDigest, shareDigest, "printed disclosure_record must equal stored row")

		// Normalize only the wall-clock-derived record_id & disclosure_record after asserting exact identity.
		normOut := strings.ReplaceAll(stdout, s2.RecordID, "<newest-record-id>")
		normOut = strings.ReplaceAll(normOut, shareDigest, "<disclosure-digest>")
		normOut = pg7NormPath(normOut, pShare.dir)
		normRaw, normJCS, _ := pgSharedRawJSON(t, []byte(normOut))
		out.ShareCLI = append(out.ShareCLI, pg7ShareTermsCLICase{
			Name:               "cli_share_default_picks_newest",
			StdoutRaw:          &normRaw,
			StdoutJCS:          normJCS,
			Stderr:             pgSharedStrPtr(pg7NormPath(stderr, pShare.dir)),
			ExitCode:           0,
			ResultsBook:        &twoRecsState,
			DisclosedCount:     len(discs),
			RecordCount:        len(recsList),
			BundleCompactMatch: bundleCompactMatch,
			DisclosedPayload:   disclosedJCS,
			DisclosuresCount:   discCount1,
			RecordedShareMatch: recorded,
		})

		// Success B: explicit --record selects first (s1), withholding s2.
		shareFirst := filepath.Join(pShare.dir, "share-first.json")
		stdout, stderr, cliErr = pShare.runCLI("terms-result", "--deal", pg7DealID, "--share", "counterparty", "--recipient", "the seller", "--record", s1.RecordID, "--out", shareFirst)
		require.NoError(t, cliErr, stdout+stderr)
		var outMap1 map[string]any
		pg7UnmarshalStrict(t, []byte(stdout), &outMap1)
		require.Equal(t, s1.RecordID, outMap1["record_id"])
		shareObj1, ok := outMap1["share"].(map[string]any)
		require.True(t, ok, "share must be an object")
		shareDigest1, ok := shareObj1["disclosure_record"].(string)
		require.True(t, ok)
		require.Len(t, shareDigest1, 64)

		bundleBytes1, rErr := os.ReadFile(shareFirst)
		require.NoError(t, rErr)
		var bMap1 map[string]any
		pg7UnmarshalStrict(t, bundleBytes1, &bMap1)
		require.True(t, pgSharedCheckBundleCheckpointTimes(t, bMap1).Equal(pg7BaseTime))
		compactBundle1, cErr := json.Marshal(bMap1)
		require.NoError(t, cErr)
		bundleCompactMatch1 := bytes.Equal(compactBundle1, bundleBytes1)
		require.True(t, bundleCompactMatch1, "written bundle bytes must match exact compact json.Marshal output")

		discs1, ok := bMap1["disclosures"].(map[string]any)
		require.True(t, ok)
		recsList1, ok := bMap1["records"].([]any)
		require.True(t, ok)
		dEntry1, ok := discs1[s1.RecordID].(map[string]any)
		require.True(t, ok)
		_, hasSibling2 := discs1[s2.RecordID]
		require.False(t, hasSibling2)
		disclosedJCS1, _ := pg7JCS(t, dEntry1["agent_input"])
		require.Equal(t, vp1JCS, disclosedJCS1)

		pShare.reopen()
		recorded1, recErr := pShare.session.recordedCounterpartyShare(ctx, pg7DealID, digestBytesHex(bundleBytes1))
		require.NoError(t, recErr)
		require.True(t, recorded1)
		var storedDigest1 string
		var discCount2 int
		require.NoError(t, pShare.session.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM deal_disclosures WHERE deal_id=?`, pg7DealID).Scan(&discCount2))
		require.NoError(t, pShare.session.db.QueryRowContext(ctx, `SELECT record_digest FROM deal_disclosures WHERE deal_id=? ORDER BY n DESC LIMIT 1`, pg7DealID).Scan(&storedDigest1))
		require.Equal(t, storedDigest1, shareDigest1, "printed disclosure_record must equal stored row")
		pShare.close()

		normOut1 := strings.ReplaceAll(stdout, s1.RecordID, "<first-record-id>")
		normOut1 = strings.ReplaceAll(normOut1, shareDigest1, "<disclosure-digest>")
		normOut1 = pg7NormPath(normOut1, pShare.dir)
		normRaw1, normJCS1, _ := pgSharedRawJSON(t, []byte(normOut1))
		out.ShareCLI = append(out.ShareCLI, pg7ShareTermsCLICase{
			Name:               "cli_share_explicit_record_first",
			StdoutRaw:          &normRaw1,
			StdoutJCS:          normJCS1,
			Stderr:             pgSharedStrPtr(pg7NormPath(stderr, pShare.dir)),
			ExitCode:           0,
			ResultsBook:        &twoRecsState,
			DisclosedCount:     len(discs1),
			RecordCount:        len(recsList1),
			BundleCompactMatch: bundleCompactMatch1,
			DisclosedPayload:   disclosedJCS1,
			DisclosuresCount:   discCount2,
			RecordedShareMatch: recorded1,
		})
	}

	pg7Compare(t, "terms_seal.json", pg7Marshal(t, out))
}
