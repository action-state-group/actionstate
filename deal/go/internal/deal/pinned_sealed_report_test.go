// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"testing/cryptotest"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	emit "github.com/action-state-group/capsule-evidence/go"
	"github.com/action-state-group/capsule-evidence/go/artifact"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/checkpointed-local-log/go/cll"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Fixed-byte characterization tests for deal_sealed_report.go
// (actionstate#4054 Group 6, sub-group 1).
//
// Expected bytes under testdata/pinned/group6/sealed_report.json come from
// `git archive deal/go/v0.51.0` via PINNED_GROUP6_OUT.

type pg6ReportRequestCase struct {
	RequestJCS string            `json:"request_jcs,omitempty"`
	PayloadRaw *pgSharedRawBytes `json:"payload_raw,omitempty"`
	PayloadJCS string            `json:"payload_jcs,omitempty"`
	PayloadDig string            `json:"payload_digest,omitempty"`
	Err        *pg6ReportErr     `json:"err,omitempty"`
}

type pg6DealReportRow struct {
	DealID      string `json:"deal_id"`
	CapsuleID   string `json:"capsule_id"`
	Audience    string `json:"audience"`
	CLLSequence int64  `json:"cll_sequence"`
}

type pg6SealReportCase struct {
	ReturnedID      *string            `json:"returned_id,omitempty"`
	StoredRows      []pg6DealReportRow `json:"stored_rows,omitempty"`
	ReportIDs       map[string]bool    `json:"report_ids,omitempty"`
	StoredBodyRaw   *pgSharedRawBytes  `json:"stored_body_raw,omitempty"`
	StoredBodyJCS   string             `json:"stored_body_jcs,omitempty"`
	StoredBodyDig   string             `json:"stored_body_digest,omitempty"`
	BookHeaderJCS   string             `json:"book_header_jcs,omitempty"`
	BookRecordSeq   uint64             `json:"book_record_seq,omitempty"`
	LegacyRecordJCS string             `json:"legacy_record_jcs,omitempty"`
	StepsInAfter    uint64             `json:"steps_in_after,omitempty"`
	HoldsReturned   bool               `json:"holds_returned,omitempty"`
	HoldsOther      bool               `json:"holds_other,omitempty"`
	StoreBefore     *pg6StoreSummary   `json:"store_before,omitempty"`
	StoreAfter      *pg6StoreSummary   `json:"store_after,omitempty"`
	StoreUnchanged  *bool              `json:"store_unchanged,omitempty"`
	Err             *pg6ReportErr      `json:"err,omitempty"`
}

type pg6StandaloneCase struct {
	ReturnedID         *string          `json:"returned_id,omitempty"`
	ReturnedSectionJCS string           `json:"returned_section_jcs,omitempty"`
	AgentInputJCS      string           `json:"agent_input_jcs,omitempty"`
	AgentInputDig      string           `json:"agent_input_digest,omitempty"`
	RecordJCS          string           `json:"record_jcs,omitempty"`
	StoreBefore        *pg6StoreSummary `json:"store_before,omitempty"`
	StoreAfter         *pg6StoreSummary `json:"store_after,omitempty"`
	StoreUnchanged     bool             `json:"store_unchanged"`
	Err                *pg6ReportErr    `json:"err,omitempty"`
}

type pg6SealedReportFixture struct {
	ReportRequest        map[string]pg6ReportRequestCase `json:"report_request"`
	SealReport           map[string]pg6SealReportCase    `json:"deal_seal_report"`
	StepsInAndHolds      map[string]pg6ReportJSONResult  `json:"steps_in_and_holds"`
	StandaloneReport     map[string]pg6StandaloneCase    `json:"deal_standalone_report"`
	CheckProducedReport  map[string]*pg6ReportErr        `json:"check_produced_report"`
	DealBoundCheckpoint  map[string]pg6ReportJSONResult  `json:"deal_bound_checkpoint"`
	BundleCheckpointTime map[string]pg6ReportJSONResult  `json:"bundle_checkpoint_time"`
}

func pg6ReadDealReportsRows(t *testing.T, d *pg6V0Deal, normIDs map[string]string) []pg6DealReportRow {
	t.Helper()
	rows, err := d.session.db.QueryContext(t.Context(),
		`SELECT deal_id, capsule_id, audience, cll_sequence FROM deal_reports WHERE deal_id = ? ORDER BY rowid`, d.dealID)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var out []pg6DealReportRow
	for rows.Next() {
		var r pg6DealReportRow
		require.NoError(t, rows.Scan(&r.DealID, &r.CapsuleID, &r.Audience, &r.CLLSequence))
		if ph, ok := normIDs[r.CapsuleID]; ok {
			r.CapsuleID = ph
		}
		out = append(out, r)
	}
	require.NoError(t, rows.Err())
	return out
}

func pg6NormIDMap(ids map[string]bool, norm map[string]string) map[string]bool {
	out := make(map[string]bool, len(ids))
	for id, v := range ids {
		if ph, ok := norm[id]; ok {
			out[ph] = v
		} else {
			out[id] = v
		}
	}
	return out
}

func pg6PinLegacyStoredRecord(t *testing.T, d *pg6V0Deal, capsuleID string, lo, hi time.Time) (bodyRaw pgSharedRawBytes, bodyJCS, bodyDig, recJCS string) {
	t.Helper()
	ctx := t.Context()
	artRec, err := d.session.t.Artifacts.Get(ctx, capsuleID)
	require.NoError(t, err)
	require.Equal(t, capsuleID, artRec.CapsuleID)
	checks, err := artifact.Verify(artRec, d.session.keys, d.session.verifyOptions()...)
	require.NoError(t, err)
	require.True(t, checks["payload"].Verified, "legacy report payload binding must verify")

	verifiedBody, err := d.session.verifiedPayload(ctx, capsuleID)
	require.NoError(t, err)
	bodyRaw, bodyJCS, bodyDig = pgSharedRawJSON(t, verifiedBody)

	capMap := pg6DecodeJSON(t, artRec.Capsule)
	ts, ok := capMap["timestamp"].(string)
	require.True(t, ok, "legacy report capsule timestamp must be string")
	pg6CheckRFC3339SecInWindow(t, ts, lo, hi)
	require.Equal(t, capsuleID, capMap["capsule_id"], "legacy capsule_id must match returned id")
	capMap["timestamp"] = pg6WallPH
	capMap["capsule_id"] = pg6DigPH
	if sig, hasSig := capMap["signature"].(string); hasSig && sig != "" {
		capMap["signature"] = pg6SigPH
	}

	type artSummary struct {
		Name    string `json:"name"`
		Binding string `json:"binding"`
		State   string `json:"state"`
		Digest  string `json:"digest"`
		Size    int    `json:"size"`
	}
	arts := make([]artSummary, 0, len(artRec.Artifacts))
	for _, a := range artRec.Artifacts {
		arts = append(arts, artSummary{
			Name:    a.Name,
			Binding: string(a.Binding),
			State:   string(a.State),
			Digest:  pg6SHA256Hex(a.Content),
			Size:    len(a.Content),
		})
	}
	capCanon, err := canonical.JCS(capMap)
	require.NoError(t, err)
	recordDoc := struct {
		Capsule         json.RawMessage `json:"capsule"`
		EnvelopePresent bool            `json:"envelope_present"`
		EnvelopeLen     int             `json:"envelope_len"`
		Artifacts       []artSummary    `json:"artifacts"`
	}{
		Capsule:         json.RawMessage(capCanon),
		EnvelopePresent: len(artRec.ProducerEnvelope) > 0,
		EnvelopeLen:     len(artRec.ProducerEnvelope),
		Artifacts:       arts,
	}
	recJCS, _ = pg3JCS(t, recordDoc)
	return bodyRaw, bodyJCS, bodyDig, recJCS
}

// pg6CheckBookReportCapsuleTS reads the sealed Capsule stored for a book
// report and checks its timestamp lies strictly inside [lo, hi] (zero padding).
func pg6CheckBookReportCapsuleTS(t *testing.T, d *pg6V0Deal, capsuleID string, lo, hi time.Time) {
	t.Helper()
	artRec, err := d.session.t.Artifacts.Get(t.Context(), capsuleID)
	require.NoError(t, err)
	capMap := pg6DecodeJSON(t, artRec.Capsule)
	ts, ok := capMap["timestamp"].(string)
	require.True(t, ok, "book report capsule timestamp must be string")
	pg6CheckRFC3339SecInWindow(t, ts, lo, hi)
}

// pg6ExpectedPreparedReportIDs independently derives the exact candidate
// CapsuleID(s) that dealSealReport seals for each integer second in
// [lo.Truncate(Second), hi.Truncate(Second)] under seedLabel, without calling
// reportRequest or dealSealReport.
func pg6ExpectedPreparedReportIDs(t *testing.T, d *pg6V0Deal, seedLabel, audience, referee string, body map[string]any, lo, hi time.Time) []string {
	t.Helper()
	start := lo.UTC().Truncate(time.Second)
	end := hi.UTC().Truncate(time.Second)
	var ids []string
	for sec := start; !sec.After(end); sec = sec.Add(time.Second) {
		cryptotest.SetGlobalRandom(t, pg6Seed(seedLabel))
		nonce := make([]byte, 32)
		_, err := rand.Read(nonce)
		require.NoError(t, err)
		payload, err := dealprofile.ReportPayload(dealprofile.Report{
			DealID:   d.dealID,
			Audience: audience,
			Body:     body,
			Referee:  referee,
			Nonce:    hex.EncodeToString(nonce),
		})
		require.NoError(t, err)
		capsule, err := dealprofile.ReportCapsule(d.session.operator(), "capsulectl-deal", sec)
		require.NoError(t, err)
		rec, err := cli.Seal(cli.Request{
			Version: "capsule-seal-request/v1",
			Capsule: capsule,
			Payload: payload,
		}, d.ownKey)
		require.NoError(t, err)
		ids = append(ids, rec.CapsuleID)
	}
	return ids
}

func TestPinnedDealSealedReport(t *testing.T) {
	pg6IsolateEnv(t)
	ctx := t.Context()

	// 1. reportRequest: pin every field of cli.Request with cryptotest.SetGlobalRandom + fixed at.
	reqBook := pg6NewV0BookDeal(t, "req-book", pg6DealID, dealRoleBuyer, false)
	reqCases := map[string]pg6ReportRequestCase{}
	runReq := func(name string, rep dealprofile.Report, at time.Time) {
		cryptotest.SetGlobalRandom(t, pg6Seed("report-req:"+name))
		req, err := reqBook.session.reportRequest(rep, at)
		reqJCS, _ := pg3JCS(t, req)
		if err != nil {
			rb := pgSharedRawBytesOf(req.Payload)
			reqCases[name] = pg6ReportRequestCase{RequestJCS: reqJCS, PayloadRaw: &rb, Err: pg6ErrVal(err)}
			return
		}
		payRaw, payJCS, payDig := pgSharedRawJSON(t, req.Payload)
		reqCases[name] = pg6ReportRequestCase{
			RequestJCS: reqJCS, PayloadRaw: &payRaw, PayloadJCS: payJCS, PayloadDig: payDig,
		}
	}
	bodyKeep := map[string]any{"deal_id": pg6DealID, "audience": dealprofile.AudienceKeep, "did_line": "Paid 45 USD."}
	bodyAdj := map[string]any{"deal_id": pg6DealID, "audience": dealprofile.AudienceAdjudicator, "did_line": "Shared with adjudicator."}
	cpBound := &dealprofile.Checkpoint{LogID: dealLogID(pg6DealID), MMRSize: 3, Root: pg3Hex32("bound-root")}
	runReq("keep_no_checkpoint", dealprofile.Report{DealID: pg6DealID, Audience: dealprofile.AudienceKeep, Body: bodyKeep}, pg6BaseTime)
	runReq("keep_later_time", dealprofile.Report{DealID: pg6DealID, Audience: dealprofile.AudienceKeep, Body: bodyKeep}, pg6BaseTime.Add(5*time.Minute))
	runReq("counterparty_with_checkpoint", dealprofile.Report{DealID: pg6DealID, Audience: dealprofile.AudienceCounterparty, Body: bodyKeep, Checkpoint: cpBound}, pg6BaseTime)
	runReq("adjudicator_with_referee", dealprofile.Report{DealID: pg6DealID, Audience: dealprofile.AudienceAdjudicator, Body: bodyAdj, Checkpoint: cpBound, Referee: "Dispute Panel"}, pg6BaseTime)

	// 2. dealSealReport on book deal (onBook=true): nil book refusal, then 1st & 2nd sealed report.
	sealCases := map[string]pg6SealReportCase{}

	nilBookDeal := pg6NewV0BookDeal(t, "seal-nilbook", "deal-6611223344557701", dealRoleBuyer, false)
	savedBook := nilBookDeal.session.book
	nilBookDeal.session.book = nil
	nilBefore, snapBeforeNil := pg6CaptureStore(t, nilBookDeal.dbPath)
	retNilID, err := nilBookDeal.session.dealSealReport(ctx, nilBookDeal.dealID, dealprofile.AudienceKeep, "", bodyKeep)
	nilAfter, snapAfterNil := pg6CaptureStore(t, nilBookDeal.dbPath)
	nilUnchanged := snapBeforeNil == snapAfterNil
	assert.True(t, nilUnchanged, "nil book refusal must store nothing")
	sealCases["book_refuse_nil_book"] = pg6SealReportCase{
		ReturnedID:     pgSharedStrPtr(retNilID),
		StoreBefore:    &nilBefore,
		StoreAfter:     &nilAfter,
		StoreUnchanged: &nilUnchanged,
		Err:            pg6ErrVal(err),
	}
	nilBookDeal.session.book = savedBook

	bookDeal := pg6NewV0BookDeal(t, "seal-book", "deal-6611223344557702", dealRoleBuyer, false)
	cryptotest.SetGlobalRandom(t, pg6Seed("seal-book-1"))
	b1Lo := time.Now()
	idBook1, err := bookDeal.session.dealSealReport(ctx, bookDeal.dealID, dealprofile.AudienceKeep, "", bodyKeep)
	b1Hi := time.Now()
	require.NoError(t, err)
	require.Len(t, idBook1, 64)
	pg6CheckBookReportCapsuleTS(t, bookDeal, idBook1, b1Lo, b1Hi)
	recs, err := bookDeal.session.book.Query(ctx, evidencebook.Filter{})
	require.NoError(t, err)
	require.Len(t, recs, 2)
	assert.Equal(t, idBook1, recs[1].RecordID, "sealed report record must be on book")
	assert.Equal(t, pg6BaseTime.Format(time.RFC3339), recs[1].Header.CommittedAt, "book CommittedAt comes from shelf clock")
	bookBody1, err := bookDeal.session.verifiedPayload(ctx, idBook1)
	require.NoError(t, err)
	bookBody1Raw, bookBody1JCS, bookBody1Dig := pgSharedRawJSON(t, bookBody1)
	hdr1JCS, _ := pg3JCS(t, recs[1].Header)
	ids1, err := bookDeal.session.reportIDs(ctx, bookDeal.dealID)
	require.NoError(t, err)
	require.True(t, ids1[idBook1])
	stepsAfter1, err := bookDeal.session.stepsIn(ctx, bookDeal.dealID, 2)
	require.NoError(t, err)
	norm1 := map[string]string{idBook1: "<report-1>"}
	sealCases["book_first_report"] = pg6SealReportCase{
		StoredRows:    pg6ReadDealReportsRows(t, bookDeal, norm1),
		ReportIDs:     pg6NormIDMap(ids1, norm1),
		StoredBodyRaw: &bookBody1Raw,
		StoredBodyJCS: bookBody1JCS,
		StoredBodyDig: bookBody1Dig,
		BookHeaderJCS: hdr1JCS,
		BookRecordSeq: recs[1].Seq,
		StepsInAfter:  stepsAfter1,
	}

	// Second sealed report on same book deal (counterparty).
	cryptotest.SetGlobalRandom(t, pg6Seed("seal-book-2"))
	b2Lo := time.Now()
	idBook2, err := bookDeal.session.dealSealReport(ctx, bookDeal.dealID, dealprofile.AudienceCounterparty, "", bodyAdj)
	b2Hi := time.Now()
	require.NoError(t, err)
	require.NotEqual(t, idBook1, idBook2)
	pg6CheckBookReportCapsuleTS(t, bookDeal, idBook2, b2Lo, b2Hi)
	ids2, err := bookDeal.session.reportIDs(ctx, bookDeal.dealID)
	require.NoError(t, err)
	require.True(t, ids2[idBook1] && ids2[idBook2])
	stepsAfter2, err := bookDeal.session.stepsIn(ctx, bookDeal.dealID, 3)
	require.NoError(t, err)
	recs2, err := bookDeal.session.book.Query(ctx, evidencebook.Filter{})
	require.NoError(t, err)
	require.Len(t, recs2, 3)
	assert.Equal(t, idBook2, recs2[2].RecordID)
	bookBody2, err := bookDeal.session.verifiedPayload(ctx, idBook2)
	require.NoError(t, err)
	bookBody2Raw, bookBody2JCS, bookBody2Dig := pgSharedRawJSON(t, bookBody2)
	hdr2JCS, _ := pg3JCS(t, recs2[2].Header)
	norm2 := map[string]string{idBook1: "<report-1>", idBook2: "<report-2>"}
	sealCases["book_second_report"] = pg6SealReportCase{
		StoredRows:    pg6ReadDealReportsRows(t, bookDeal, norm2),
		ReportIDs:     pg6NormIDMap(ids2, norm2),
		StoredBodyRaw: &bookBody2Raw,
		StoredBodyJCS: bookBody2JCS,
		StoredBodyDig: bookBody2Dig,
		BookHeaderJCS: hdr2JCS,
		BookRecordSeq: recs2[2].Seq,
		StepsInAfter:  stepsAfter2,
	}

	// 3. dealSealReport on legacy CLL deal (onBook=false): success + full stored body & signed record + rollback on publish error.
	legDeal := pg6NewV0LegacyDeal(t, "seal-leg", "deal-6611223344557703", dealRoleBuyer, true)
	cryptotest.SetGlobalRandom(t, pg6Seed("seal-leg-1"))
	legLo := time.Now()
	idLeg1, err := legDeal.session.dealSealReport(ctx, legDeal.dealID, dealprofile.AudienceKeep, "", bodyKeep)
	legHi := time.Now()
	require.NoError(t, err)
	require.Len(t, idLeg1, 64)
	legBodyRaw, legBodyJCS, legBodyDig, legRecJCS := pg6PinLegacyStoredRecord(t, legDeal, idLeg1, legLo, legHi)
	legEntries, err := legDeal.session.logEntries(ctx)
	require.NoError(t, err)
	legIDs, err := legDeal.session.reportIDs(ctx, legDeal.dealID)
	require.NoError(t, err)
	require.True(t, legIDs[idLeg1])
	legSteps, err := legDeal.session.stepsIn(ctx, legDeal.dealID, 2)
	require.NoError(t, err)
	normLeg := map[string]string{idLeg1: "<legacy-report-1>"}
	sealCases["legacy_first_report"] = pg6SealReportCase{
		StoredRows:      pg6ReadDealReportsRows(t, legDeal, normLeg),
		ReportIDs:       pg6NormIDMap(legIDs, normLeg),
		StoredBodyRaw:   &legBodyRaw,
		StoredBodyJCS:   legBodyJCS,
		StoredBodyDig:   legBodyDig,
		LegacyRecordJCS: legRecJCS,
		StepsInAfter:    legSteps,
		HoldsReturned:   holdsEntry(legEntries, idLeg1),
		HoldsOther:      holdsEntry(legEntries, strings.Repeat("ff", 32)),
	}

	// Rollback test 1: force publishRecord to fail before touching the log while logEntries succeeds
	// -> prepared deal_reports row MUST be withdrawn; record the REAL error and its class.
	rollbackDeal := pg6NewV0LegacyDeal(t, "seal-rollback", "deal-6611223344557704", dealRoleBuyer, false)
	rollbackDeal.session.identity = &emit.SigningIdentity{}
	rbBefore, snapRBBefore := pg6CaptureStore(t, rollbackDeal.dbPath)
	cryptotest.SetGlobalRandom(t, pg6Seed("seal-leg-rollback"))
	retRBID, rbErr := rollbackDeal.session.dealSealReport(ctx, rollbackDeal.dealID, dealprofile.AudienceKeep, "", bodyKeep)
	require.Error(t, rbErr)
	rbAfter, snapRBAfter := pg6CaptureStore(t, rollbackDeal.dbPath)
	rbUnchanged := snapRBBefore == snapRBAfter
	rowsAfterRB := pg6ReadDealReportsRows(t, rollbackDeal, nil)
	assert.Empty(t, rowsAfterRB, "failed legacy publish with readable log must withdraw prepared deal_reports row")
	rbErrVal := pg6ErrVal(rbErr)
	rbErrVal.Text = pg3NormPath(rbErrVal.Text, rollbackDeal.dir)
	rbErrVal.Safe = pg3NormPath(rbErrVal.Safe, rollbackDeal.dir)
	sealCases["legacy_publish_error_withdraws_row"] = pg6SealReportCase{
		ReturnedID:     pgSharedStrPtr(retRBID),
		StoredRows:     rowsAfterRB,
		StoreBefore:    &rbBefore,
		StoreAfter:     &rbAfter,
		StoreUnchanged: &rbUnchanged,
		Err:            rbErrVal,
	}

	// Rollback test 2: close the legacy CLL backend so both publish and logEntries fail
	// -> prepared deal_reports row is conservatively kept; record the REAL error and its class.
	// Point 4: independently compute the expected CapsuleID for [clLo, clHi] and
	// replace rowsAfterClosed[0].CapsuleID ONLY when it matches that exact expected ID.
	closedDeal := pg6NewV0LegacyDeal(t, "seal-closed", "deal-6611223344557706", dealRoleBuyer, false)
	require.NoError(t, closedDeal.session.t.Close())
	clBefore, snapCLBefore := pg6CaptureStore(t, closedDeal.dbPath)
	cryptotest.SetGlobalRandom(t, pg6Seed("seal-leg-closed"))
	clLo := time.Now()
	retClosedID, closedErr := closedDeal.session.dealSealReport(ctx, closedDeal.dealID, dealprofile.AudienceKeep, "", bodyKeep)
	clHi := time.Now()
	require.Error(t, closedErr)
	clAfter, snapCLAfter := pg6CaptureStore(t, closedDeal.dbPath)
	clUnchanged := snapCLBefore == snapCLAfter
	rowsAfterClosed := pg6ReadDealReportsRows(t, closedDeal, nil)
	require.Len(t, rowsAfterClosed, 1, "failed publish with unreadable log must keep prepared deal_reports row")
	expectedClosedIDs := pg6ExpectedPreparedReportIDs(t, closedDeal, "seal-leg-closed", dealprofile.AudienceKeep, "", bodyKeep, clLo, clHi)
	require.Contains(t, expectedClosedIDs, rowsAfterClosed[0].CapsuleID,
		"prepared deal_reports row capsule_id must equal the expected sealed report CapsuleID")
	rowsAfterClosed[0].CapsuleID = "<expected-prepared-report>"
	closedErrVal := pg6ErrVal(closedErr)
	closedErrVal.Text = pg3NormPath(closedErrVal.Text, closedDeal.dir)
	closedErrVal.Safe = pg3NormPath(closedErrVal.Safe, closedDeal.dir)
	sealCases["legacy_publish_error_unreadable_log_keeps_row"] = pg6SealReportCase{
		ReturnedID:     pgSharedStrPtr(retClosedID),
		StoredRows:     rowsAfterClosed,
		StoreBefore:    &clBefore,
		StoreAfter:     &clAfter,
		StoreUnchanged: &clUnchanged,
		Err:            closedErrVal,
	}

	// 4. stepsIn and holdsEntry direct edge cases.
	stepsHolds := map[string]pg6ReportJSONResult{}
	// Insert two report rows at cll_sequence=1 so reportsThrough(dealID, 1) == 2 > leaves (1) -> ErrConflict.
	for _, cid := range []string{strings.Repeat("ab", 32), strings.Repeat("cd", 32)} {
		_, err = legDeal.session.db.ExecContext(ctx,
			`INSERT INTO deal_reports (deal_id, capsule_id, audience, cll_sequence) VALUES (?, ?, ?, ?)`,
			legDeal.dealID, cid, dealprofile.AudienceCounterparty, 1)
		require.NoError(t, err)
	}
	stBefore, snapStBefore := pg6CaptureStore(t, legDeal.dbPath)
	stBad, stErr := legDeal.session.stepsIn(ctx, legDeal.dealID, 1)
	require.ErrorIs(t, stErr, cli.ErrConflict, "reports > leaves must return ErrConflict")
	stAfter, snapStAfter := pg6CaptureStore(t, legDeal.dbPath)
	stUnchanged := snapStBefore == snapStAfter
	stRes := pg6JSONRes(t, stBad, stErr)
	stRes.StoreBefore = &stBefore
	stRes.StoreAfter = &stAfter
	stRes.StoreUnchanged = &stUnchanged
	stepsHolds["steps_in_reports_gt_leaves"] = stRes
	stOK, stOKErr := legDeal.session.stepsIn(ctx, legDeal.dealID, 4)
	require.NoError(t, stOKErr)
	stepsHolds["steps_in_valid_after_three_reports"] = pg6JSONRes(t, stOK, stOKErr)

	e1, err := hex.DecodeString("01020304")
	require.NoError(t, err)
	e2, err := hex.DecodeString("0a0b0c0d")
	require.NoError(t, err)
	sampleEntries := []cll.Entry{{Value: e1}, {Value: e2}}
	stepsHolds["holds_entry_first"] = pg6JSONRes(t, holdsEntry(sampleEntries, "01020304"), nil)
	stepsHolds["holds_entry_second"] = pg6JSONRes(t, holdsEntry(sampleEntries, "0a0b0c0d"), nil)
	stepsHolds["holds_entry_absent"] = pg6JSONRes(t, holdsEntry(sampleEntries, "deadbeef"), nil)
	stepsHolds["holds_entry_empty"] = pg6JSONRes(t, holdsEntry(nil, "01020304"), nil)

	// 5. dealStandaloneReport: buyer keep, adjudicator with referee, and all refusals.
	saDeal := pg6NewV0BookDeal(t, "standalone", "deal-6611223344557705", dealRoleBuyer, false)
	saBundleBase, _, err := saDeal.session.dealAssembleAtCheckpoint(ctx, saDeal.events, map[string]bool{})
	require.NoError(t, err)
	saReport := buildDealReport(saDeal.events, cli.ProfileRulesChecker{})
	saDeal.session.reportAt, err = bundleCheckpointTime(saBundleBase)
	require.NoError(t, err)
	saExt, err := saDeal.session.dealReportExtension(saDeal.events, saReport, dealprofile.AudienceKeep, "capsulectl deal verify --bundle sa.json", dealPrivate{}, nil)
	require.NoError(t, err)
	saPriv := dealPrivateValues(saDeal.events)
	saWh, err := saDeal.session.dealWithholdRecords(saDeal.events, dealprofile.AudienceAdjudicator, saPriv)
	require.NoError(t, err)
	saExtAdj, err := saDeal.session.dealReportExtension(saDeal.events, saReport, dealprofile.AudienceAdjudicator, "capsulectl deal verify --bundle sa-adj.json", saPriv, saWh)
	require.NoError(t, err)
	saBundleAdj, _, err := saDeal.session.dealAssembleAtCheckpoint(ctx, saDeal.events, saWh)
	require.NoError(t, err)
	saDeal.session.reportAt = time.Time{}

	standaloneCases := map[string]pg6StandaloneCase{}
	runStandalone := func(name string, s *dealSession, audience, referee string, ext, b map[string]any) {
		saBefore, snapBefore := pg6CaptureStore(t, saDeal.dbPath)
		cryptotest.SetGlobalRandom(t, pg6Seed("standalone:"+name))
		tLo := time.Now()
		id, section, saErr := s.dealStandaloneReport(saDeal.dealID, audience, referee, ext, b)
		tHi := time.Now()
		saAfter, snapAfter := pg6CaptureStore(t, saDeal.dbPath)
		unchanged := snapBefore == snapAfter
		if saErr != nil {
			secJCS, _ := pg3JCS(t, section)
			standaloneCases[name] = pg6StandaloneCase{
				ReturnedID:         pgSharedStrPtr(id),
				ReturnedSectionJCS: secJCS,
				StoreBefore:        &saBefore,
				StoreAfter:         &saAfter,
				StoreUnchanged:     unchanged,
				Err:                pg6ErrVal(saErr),
			}
			return
		}
		require.Len(t, id, 64)
		// Verify standalone section passes CheckDealStandaloneReport on a cloned bundle.
		checkB := pg6CloneMap(t, b)
		checkB["extensions"] = map[string]any{
			dealprofile.Profile:         map[string]any{dealprofile.ReportPointer: id},
			dealprofile.ReportExtension: section,
		}
		require.NoError(t, checkProducedReport(checkB))
		cpTime := pgSharedCheckBundleCheckpointTimes(t, checkB)
		require.True(t, cpTime.Equal(pg6BaseTime), "bundle checkpoint time must equal input time")

		recMap, ok := section["record"].(map[string]any)
		require.True(t, ok)
		ts, ok := recMap["timestamp"].(string)
		require.True(t, ok)
		pg6CheckRFC3339SecInWindow(t, ts, tLo, tHi)
		recCID, ok := recMap["capsule_id"].(string)
		require.True(t, ok)
		require.Equal(t, id, recCID)
		recSig, ok := recMap["signature"].(string)
		require.True(t, ok && len(recSig) > 0)

		normRec := pg6CloneMap(t, recMap)
		normRec["timestamp"] = pg6WallPH
		normRec["capsule_id"] = pg6DigPH
		normRec["signature"] = pg6SigPH

		inJCS, inDig := pg3JCS(t, section["agent_input"])
		recJCS, _ := pg3JCS(t, normRec)
		standaloneCases[name] = pg6StandaloneCase{
			AgentInputJCS:  inJCS,
			AgentInputDig:  inDig,
			RecordJCS:      recJCS,
			StoreBefore:    &saBefore,
			StoreAfter:     &saAfter,
			StoreUnchanged: unchanged,
		}
	}

	runStandalone("ok_buyer_keep", saDeal.session, dealprofile.AudienceKeep, "", saExt, saBundleBase)
	runStandalone("ok_adjudicator_with_referee", saDeal.session, dealprofile.AudienceAdjudicator, dealprofile.NormalizeReferee("Panel Alpha"), saExtAdj, saBundleAdj)

	// Refusal: ML-DSA identity.
	mldsaSess := *saDeal.session
	mldsaSess.identity = &emit.SigningIdentity{}
	runStandalone("refuse_mldsa_identity", &mldsaSess, dealprofile.AudienceKeep, "", saExt, saBundleBase)

	// Refusal: missing checkpoint / completeness_certificate.
	noCPBundle := pg6CloneMap(t, saBundleBase)
	delete(noCPBundle, "checkpoint")
	runStandalone("refuse_missing_checkpoint", saDeal.session, dealprofile.AudienceKeep, "", saExt, noCPBundle)

	// Refusal: unverified last step (corrupt record signature so DealLastStepKey returns "").
	badLastBundle := pg6CloneMap(t, saBundleBase)
	badRecs, ok := badLastBundle["records"].([]any)
	require.True(t, ok && len(badRecs) > 0)
	badRec0, ok := badRecs[0].(map[string]any)
	require.True(t, ok)
	badRec0["signature"] = strings.Repeat("00", 64)
	runStandalone("refuse_unverified_last_step", saDeal.session, dealprofile.AudienceKeep, "", saExt, badLastBundle)

	// Refusal: wrong signing key (errDealKeyChanged).
	wrongKeySess := *saDeal.session
	wrongKeySess.key = pg3Ed25519Key("pg6-different-signing-key")
	runStandalone("refuse_key_changed", &wrongKeySess, dealprofile.AudienceKeep, "", saExt, saBundleBase)

	// 6. checkProducedReport: no standalone, valid standalone, tampered standalone.
	cryptotest.SetGlobalRandom(t, pg6Seed("check-produced-ok"))
	okID, okSec, err := saDeal.session.dealStandaloneReport(saDeal.dealID, dealprofile.AudienceKeep, "", saExt, saBundleBase)
	require.NoError(t, err)
	validB := pg6CloneMap(t, saBundleBase)
	validB["extensions"] = map[string]any{
		dealprofile.Profile:         map[string]any{dealprofile.ReportPointer: okID},
		dealprofile.ReportExtension: okSec,
	}
	tamperedB := pg6CloneMap(t, validB)
	tExts, ok := tamperedB["extensions"].(map[string]any)
	require.True(t, ok)
	tSR, ok := tExts[dealprofile.ReportExtension].(map[string]any)
	require.True(t, ok)
	tAI, ok := tSR["agent_input"].(map[string]any)
	require.True(t, ok)
	tAI["audience"] = dealprofile.AudienceCounterparty

	noStandaloneB := pg6CloneMap(t, saBundleBase)
	noStandaloneB["extensions"] = map[string]any{dealprofile.Profile: saExt}

	checkProd := map[string]*pg6ReportErr{}
	for name, b := range map[string]map[string]any{
		"ok_no_standalone":        noStandaloneB,
		"ok_valid_standalone":     validB,
		"err_tampered_standalone": tamperedB,
	} {
		checkProd[name] = pg6ErrVal(checkProducedReport(b))
	}

	// 7. dealBoundCheckpoint: valid + every refusal case.
	boundCases := map[string]pg6ReportJSONResult{}
	runBound := func(name string, b map[string]any) {
		got, bErr := dealBoundCheckpoint(b)
		boundCases[name] = pg6JSONRes(t, got, bErr)
	}
	runBound("ok", map[string]any{
		"checkpoint":               map[string]any{"mmr_size": json.Number("7"), "root": pg3Hex32("cp-root")},
		"completeness_certificate": map[string]any{"log_id": dealLogID(pg6DealID)},
	})
	runBound("err_missing_checkpoint", map[string]any{
		"completeness_certificate": map[string]any{"log_id": dealLogID(pg6DealID)},
	})
	runBound("err_missing_cert", map[string]any{
		"checkpoint": map[string]any{"mmr_size": json.Number("7"), "root": pg3Hex32("cp-root")},
	})
	runBound("err_empty_log_id", map[string]any{
		"checkpoint":               map[string]any{"mmr_size": json.Number("7"), "root": pg3Hex32("cp-root")},
		"completeness_certificate": map[string]any{"log_id": ""},
	})
	runBound("err_empty_root", map[string]any{
		"checkpoint":               map[string]any{"mmr_size": json.Number("7"), "root": ""},
		"completeness_certificate": map[string]any{"log_id": dealLogID(pg6DealID)},
	})
	runBound("err_negative_mmr_size", map[string]any{
		"checkpoint":               map[string]any{"mmr_size": json.Number("-1"), "root": pg3Hex32("cp-root")},
		"completeness_certificate": map[string]any{"log_id": dealLogID(pg6DealID)},
	})
	runBound("err_string_mmr_size", map[string]any{
		"checkpoint":               map[string]any{"mmr_size": "seven", "root": pg3Hex32("cp-root")},
		"completeness_certificate": map[string]any{"log_id": dealLogID(pg6DealID)},
	})

	// 8. bundleCheckpointTime: UTC RFC3339, offset RFC3339Nano -> UTC, missing/invalid.
	timeCases := map[string]pg6ReportJSONResult{}
	runTime := func(name string, b map[string]any) {
		got, tErr := bundleCheckpointTime(b)
		if tErr != nil {
			timeCases[name] = pg6JSONRes(t, got.Format(time.RFC3339Nano), tErr)
			return
		}
		timeCases[name] = pg6JSONRes(t, got.Format(time.RFC3339Nano), nil)
	}
	runTime("ok_utc_seconds", map[string]any{"checkpoint": map[string]any{"timestamp": "2026-02-10T12:00:00Z"}})
	runTime("ok_offset_nanos_to_utc", map[string]any{"checkpoint": map[string]any{"timestamp": "2026-02-10T14:00:00.123456789+02:00"}})
	runTime("err_missing_checkpoint", map[string]any{})
	runTime("err_bad_timestamp", map[string]any{"checkpoint": map[string]any{"timestamp": "not-a-time"}})

	fix := pg6SealedReportFixture{
		ReportRequest:        reqCases,
		SealReport:           sealCases,
		StepsInAndHolds:      stepsHolds,
		StandaloneReport:     standaloneCases,
		CheckProducedReport:  checkProd,
		DealBoundCheckpoint:  boundCases,
		BundleCheckpointTime: timeCases,
	}
	pg6Compare(t, "sealed_report.json", pg3Marshal(t, fix))
}
