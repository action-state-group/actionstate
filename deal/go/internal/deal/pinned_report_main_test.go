// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/cryptotest"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/action-state-group/checkpointed-local-log/go/checkpoint"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Isolated main-pinned fixed-byte tests for the two deal_report.go callee
// differences between deal/go/v0.51.0 and main (operator-approved 2026-12-29):
//
//  1. PR #4048 (013b24b87, capsulectl v0.1.32 / capsule-evidence#1468):
//     dealAssemble on a !offLog legacy CLL deal calls cutCheckpoint, which now
//     emits a current-form CLL-02 checkpoint (!rec.EarlierForm()) rather than
//     an earlier-form draft -01 checkpoint. Paired with an off-log book deal
//     counterpart whose bytes are identical on v0.51.0 and main.
//  2. PR #3980 (7b1175d75, #3953):
//     dealReportExtension with merchant email evidence now emits
//     "charge_stated_on" (only when the email body carries an explicit stated
//     charge line) and "email_dated" (from SentAt) instead of "charged_on",
//     and shared copies omit "charged_on". Covered with emails both WITH and
//     WITHOUT a stated charge line (keep and shared), plus a non-email
//     v0.51.0-side counterpart.
//
// Expected bytes under testdata/pinned/group6/report_main.json are written via
// PINNED_GROUP6_MAIN_OUT (separate from PINNED_GROUP6_OUT).

type pg6LegacyAssembleCase struct {
	CheckpointVersion     uint64 `json:"checkpoint_version"`
	CheckpointKind        string `json:"checkpoint_kind"`
	CheckpointLogID       string `json:"checkpoint_log_id"`
	CheckpointMMRSize     uint64 `json:"checkpoint_mmr_size"`
	CheckpointRoot        string `json:"checkpoint_root"`
	CheckpointKeyID       string `json:"checkpoint_key_id"`
	CheckpointAlg         int64  `json:"checkpoint_alg"`
	CheckpointEarlierForm bool   `json:"checkpoint_earlier_form"`
	BundleJCS             string `json:"bundle_jcs"`
	BundleDigest          string `json:"bundle_digest"`
	HostCadenceJCS        string `json:"host_cadence_jcs"`
}

type pg6LegacyResealCase struct {
	CheckpointVersion     uint64             `json:"checkpoint_version"`
	CheckpointKind        string             `json:"checkpoint_kind"`
	CheckpointLogID       string             `json:"checkpoint_log_id"`
	CheckpointMMRSize     uint64             `json:"checkpoint_mmr_size"`
	CheckpointKeyID       string             `json:"checkpoint_key_id"`
	CheckpointAlg         int64              `json:"checkpoint_alg"`
	CheckpointEarlierForm bool               `json:"checkpoint_earlier_form"`
	RecordCount           int                `json:"record_count"`
	DisclosedCount        int                `json:"disclosed_count"`
	PriorWithheld         bool               `json:"prior_withheld"`
	NewDisclosed          bool               `json:"new_disclosed"`
	NewReportAgentInput   string             `json:"new_report_agent_input_jcs"`
	NewReportAgentDig     string             `json:"new_report_agent_input_digest"`
	StoredReportRows      []pg6DealReportRow `json:"stored_report_rows"`
	HostCadenceJCS        string             `json:"host_cadence_jcs"`
}

type pg6ReportMainFixture struct {
	LegacyCLLAssemble       pg6LegacyAssembleCase          `json:"legacy_cll_assemble_main"`
	LegacySealAndReassemble pg6LegacyResealCase            `json:"legacy_seal_and_reassemble_main"`
	OffLogBookAssemble      pg6LegacyAssembleCase          `json:"offlog_book_assemble_v0510_counterpart"`
	MerchantExtensionsMain  map[string]pg6ReportJSONResult `json:"merchant_extensions_main"`
}

func pg6InspectAssembledBundle(t *testing.T, b, cadence map[string]any, normalizeCPTime bool, lo, hi, wantFixedCPTime time.Time) pg6LegacyAssembleCase {
	t.Helper()
	raw, err := json.Marshal(b)
	require.NoError(t, err)
	cloned := pg6DecodeJSON(t, raw)

	// Tie signed COSE checkpoint timestamp to JSON checkpoint.timestamp and completeness_certificate.timestamp.
	cpTime := pgSharedCheckBundleCheckpointTimes(t, cloned)
	cp, ok := cloned["checkpoint"].(map[string]any)
	require.True(t, ok, "checkpoint must be object")
	coseB64, ok := cp["cose"].(string)
	require.True(t, ok, "checkpoint.cose must be string")
	stmt, err := base64.RawURLEncoding.DecodeString(coseB64)
	require.NoError(t, err)
	rec, err := checkpoint.ParseRecord(stmt)
	require.NoError(t, err)

	if normalizeCPTime {
		ts, ok := cp["timestamp"].(string)
		require.True(t, ok, "checkpoint.timestamp must be string")
		pg6CheckRFC3339InWindow(t, ts, lo.Truncate(time.Millisecond), hi.Truncate(time.Millisecond))
		cp["timestamp"] = pg6WallPH
		cp["cose"] = pg6SigPH
		if cert, ok := cloned["completeness_certificate"].(map[string]any); ok {
			if cts, ok := cert["timestamp"].(string); ok {
				pg6CheckRFC3339InWindow(t, cts, lo.Truncate(time.Millisecond), hi.Truncate(time.Millisecond))
				cert["timestamp"] = pg6WallPH
			}
		}
	} else if !wantFixedCPTime.IsZero() {
		require.True(t, cpTime.Equal(wantFixedCPTime.UTC().Truncate(time.Second)),
			"checkpoint time %s must equal input time %s", cpTime, wantFixedCPTime)
	}

	bJCS, bDig := pg3JCS(t, cloned)
	cJCS, _ := pg3JCS(t, cadence)
	return pg6LegacyAssembleCase{
		CheckpointVersion:     rec.Version,
		CheckpointKind:        rec.Kind,
		CheckpointLogID:       rec.LogID,
		CheckpointMMRSize:     rec.MMRSize,
		CheckpointRoot:        rec.Root,
		CheckpointKeyID:       rec.KeyID,
		CheckpointAlg:         rec.Alg,
		CheckpointEarlierForm: rec.EarlierForm(),
		BundleJCS:             bJCS,
		BundleDigest:          bDig,
		HostCadenceJCS:        cJCS,
	}
}

func pg6StatedChargeEmail(t *testing.T) *merchantEmail {
	t.Helper()
	raw := []byte(strings.Join([]string{
		"From: Kettle Shop <orders@kettle.example>",
		"To: Buyer <buyer@mail.example>",
		"Subject: Your Kettle Shop order KS-2001 is confirmed",
		"Date: Tue, 10 Feb 2026 12:05:00 +0000",
		"Message-ID: <ks-2001@kettle.example>",
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=utf-8",
		"",
		"Thanks for your order!",
		"Order number: KS-2001",
		"Synthetic brass lamp   Qty: 1   $45.00",
		"Order total: $45.00",
		"Your card was charged $45.00 on 2026-02-10.",
		"",
	}, "\r\n"))
	parsed := parseMerchantEmail(raw)
	require.Equal(t, "2026-02-10", statedChargeDate(raw), "stated charge line must parse")
	return &merchantEmail{
		Raw:       raw,
		KeySource: "supplied",
		DKIM: merchantEmailVerdict{
			Result:     "pass",
			Merchant:   true,
			FromDomain: "kettle.example",
			Policy:     "reject",
			Signatures: []dealSignature{{Domain: "kettle.example", Result: "pass"}},
		},
		Parsed: parsed,
	}
}

func TestPinnedDealReportMainDiffs(t *testing.T) {
	pg6IsolateEnv(t)
	ctx := t.Context()

	// Diff 2 (#4048 013b24b87): legacy CLL !offLog dealAssemble cuts current-form checkpoint.
	leg := pg6NewV0LegacyDeal(t, "main-leg-assemble", "deal-6611223344558801", dealRoleBuyer, false)
	lo := time.Now()
	legB, legCad, err := leg.session.dealAssemble(ctx, leg.events, map[string]bool{})
	hi := time.Now()
	require.NoError(t, err)
	legCase := pg6InspectAssembledBundle(t, legB, legCad, true, lo, hi, time.Time{})
	assert.False(t, legCase.CheckpointEarlierForm, "PR #4048: legacy CLL cutCheckpoint must produce current-form checkpoint")

	// Point 6: dealReportBundle on a !offLog deal with sealReport=true, heldReport=""
	// seals a new in-log report onto the log and reassembles the bundle under the
	// new checkpoint (disclosing the newly sealed report while withholding the prior one).
	legReseal := pg6NewV0LegacyDeal(t, "main-leg-reseal", "deal-6611223344558806", dealRoleBuyer, false)
	legResealRep := buildDealReport(legReseal.events, cli.ProfileRulesChecker{})
	legReseal.session.reportAt = pg6BaseTime.Add(5 * time.Minute)
	priorExt, err := legReseal.session.dealReportExtension(legReseal.events, legResealRep, dealprofile.AudienceKeep, "capsulectl deal verify --bundle prior.json", dealPrivate{}, nil)
	require.NoError(t, err)
	cryptotest.SetGlobalRandom(t, pg6Seed("main-leg-reseal-prior"))
	priorRepID, err := legReseal.session.dealSealReport(ctx, legReseal.dealID, dealprofile.AudienceKeep, "", priorExt)
	require.NoError(t, err)

	legReseal.session.reportAt = pg6BaseTime.Add(10 * time.Minute)
	cryptotest.SetGlobalRandom(t, pg6Seed("main-leg-reseal-new"))
	rsLo := time.Now()
	bReseal, err := legReseal.session.dealReportBundle(ctx, legReseal.events, legResealRep, dealprofile.AudienceKeep, "capsulectl deal verify --bundle leg-reseal.json", true, "")
	rsHi := time.Now()
	require.NoError(t, err)
	legReseal.session.reportAt = time.Time{}

	rsCPTime := pgSharedCheckBundleCheckpointTimes(t, bReseal)
	pg6CheckRFC3339InWindow(t, rsCPTime.Format(time.RFC3339Nano), rsLo.Truncate(time.Millisecond), rsHi.Truncate(time.Millisecond))
	rsCPMap, ok := bReseal["checkpoint"].(map[string]any)
	require.True(t, ok)
	rsCoseB64, ok := rsCPMap["cose"].(string)
	require.True(t, ok)
	rsStmt, err := base64.RawURLEncoding.DecodeString(rsCoseB64)
	require.NoError(t, err)
	rsRec, err := checkpoint.ParseRecord(rsStmt)
	require.NoError(t, err)

	rsExts, ok := bReseal["extensions"].(map[string]any)
	require.True(t, ok)
	rsV0, ok := rsExts[dealprofile.Profile].(map[string]any)
	require.True(t, ok)
	newRepID, ok := rsV0[dealprofile.ReportPointer].(string)
	require.True(t, ok && len(newRepID) == 64)
	require.NotEqual(t, priorRepID, newRepID, "newly sealed report must have a distinct capsule id")

	rsRecs, ok := bReseal["records"].([]any)
	require.True(t, ok)
	require.Len(t, rsRecs, 3, "reassembled bundle must carry step + prior report + newly sealed report")
	foundNewRec := false
	for _, r := range rsRecs {
		rm, rmOK := r.(map[string]any)
		require.True(t, rmOK)
		if rm["capsule_id"] == newRepID {
			tsStr, tsOK := rm["timestamp"].(string)
			require.True(t, tsOK)
			pg6CheckRFC3339SecInWindow(t, tsStr, rsLo, rsHi)
			foundNewRec = true
		}
	}
	require.True(t, foundNewRec, "newly sealed report record must be present in reassembled bundle records")

	rsDiscs, ok := bReseal["disclosures"].(map[string]any)
	require.True(t, ok)
	_, priorInDisc := rsDiscs[priorRepID]
	newDiscRaw, newInDisc := rsDiscs[newRepID]
	require.False(t, priorInDisc, "prior in-log report must stay withheld")
	require.True(t, newInDisc, "newly sealed report must be disclosed in reassembled bundle")
	newDiscMap, ok := newDiscRaw.(map[string]any)
	require.True(t, ok)
	newAgentInJCS, newAgentInDig := pg3JCS(t, newDiscMap["agent_input"])
	require.Equal(t, dealPageReport(bReseal), dealReportOf(bReseal))
	require.NotNil(t, dealPageReport(bReseal), "dealPageReport must resolve the newly sealed in-log report")

	rsNormIDs := map[string]string{priorRepID: "<prior-report>", newRepID: "<new-report>"}
	rsHostCadJCS, _ := pg3JCS(t, legReseal.session.hostCadence)
	resealCase := pg6LegacyResealCase{
		CheckpointVersion:     rsRec.Version,
		CheckpointKind:        rsRec.Kind,
		CheckpointLogID:       rsRec.LogID,
		CheckpointMMRSize:     rsRec.MMRSize,
		CheckpointKeyID:       rsRec.KeyID,
		CheckpointAlg:         rsRec.Alg,
		CheckpointEarlierForm: rsRec.EarlierForm(),
		RecordCount:           len(rsRecs),
		DisclosedCount:        len(rsDiscs),
		PriorWithheld:         !priorInDisc,
		NewDisclosed:          newInDisc,
		NewReportAgentInput:   newAgentInJCS,
		NewReportAgentDig:     newAgentInDig,
		StoredReportRows:      pg6ReadDealReportsRows(t, legReseal, rsNormIDs),
		HostCadenceJCS:        rsHostCadJCS,
	}

	// v0.51.0-side counterpart: off-log book deal cuts NO checkpoint and produces unnormalized exact bytes.
	offLog := pg6NewV0BookDeal(t, "main-offlog-counterpart", "deal-6611223344558802", dealRoleBuyer, false)
	snapBefore := pg6SQLiteSnapshotHash(t, offLog.dbPath)
	offB, offCad, err := offLog.session.dealAssemble(ctx, offLog.events, map[string]bool{})
	require.NoError(t, err)
	assert.Equal(t, snapBefore, pg6SQLiteSnapshotHash(t, offLog.dbPath), "off-log book dealAssemble must cut no new checkpoint")
	offCase := pg6InspectAssembledBundle(t, offB, offCad, false, time.Time{}, time.Time{}, pg6BaseTime)
	assert.False(t, offCase.CheckpointEarlierForm)

	// Diff 3 (#3980 7b1175d75): dealReportExtension with merchant email (without stated charge,
	// with stated charge, keep and shared, plus non-email counterpart).
	merchOut := map[string]pg6ReportJSONResult{}

	// Case A: email WITHOUT stated charge line (confirmation.eml: email_dated present, charge_stated_on absent).
	emailNoCharge := pg6SuppliedConfirmationEmail(t)
	dealNoCharge := pg6NewV0BookDeal(t, "main-merch-nocharge", "deal-6611223344558803", dealRoleBuyer, false,
		dealEvent{Kind: "evidence", Evidence: &dealEvidence{About: "merchant confirmation", Source: "email", Verified: true, Email: emailNoCharge}},
	)
	repNoCharge := buildDealReport(dealNoCharge.events, cli.ProfileRulesChecker{})
	dealNoCharge.session.reportAt = pg6BaseTime.Add(10 * time.Minute)
	extNoChargeKeep, err := dealNoCharge.session.dealReportExtension(dealNoCharge.events, repNoCharge, dealprofile.AudienceKeep, "capsulectl deal verify --bundle m1.json", dealPrivate{}, nil)
	merchOut["email_without_stated_charge_keep"] = pg6JSONRes(t, extNoChargeKeep, err)

	privNC := dealPrivateValues(dealNoCharge.events)
	whNC, err := dealNoCharge.session.dealWithholdRecords(dealNoCharge.events, dealprofile.AudienceCounterparty, privNC)
	require.NoError(t, err)
	extNoChargeShared, err := dealNoCharge.session.dealReportExtension(dealNoCharge.events, repNoCharge, dealprofile.AudienceCounterparty, "capsulectl deal verify --bundle m1-cp.json", privNC, whNC)
	merchOut["email_without_stated_charge_shared"] = pg6JSONRes(t, extNoChargeShared, err)

	// Case B: email WITH stated charge line (charge_stated_on present AND email_dated present).
	emailWithCharge := pg6StatedChargeEmail(t)
	dealWithCharge := pg6NewV0BookDeal(t, "main-merch-charge", "deal-6611223344558804", dealRoleBuyer, false,
		dealEvent{Kind: "evidence", Evidence: &dealEvidence{About: "merchant confirmation", Source: "email", Verified: true, Email: emailWithCharge}},
	)
	repWithCharge := buildDealReport(dealWithCharge.events, cli.ProfileRulesChecker{})
	dealWithCharge.session.reportAt = pg6BaseTime.Add(10 * time.Minute)
	extWithChargeKeep, err := dealWithCharge.session.dealReportExtension(dealWithCharge.events, repWithCharge, dealprofile.AudienceKeep, "capsulectl deal verify --bundle m2.json", dealPrivate{}, nil)
	merchOut["email_with_stated_charge_keep"] = pg6JSONRes(t, extWithChargeKeep, err)

	privWC := dealPrivateValues(dealWithCharge.events)
	whWC, err := dealWithCharge.session.dealWithholdRecords(dealWithCharge.events, dealprofile.AudienceCounterparty, privWC)
	require.NoError(t, err)
	extWithChargeShared, err := dealWithCharge.session.dealReportExtension(dealWithCharge.events, repWithCharge, dealprofile.AudienceCounterparty, "capsulectl deal verify --bundle m2-cp.json", privWC, whWC)
	merchOut["email_with_stated_charge_shared"] = pg6JSONRes(t, extWithChargeShared, err)

	// Case C: v0.51.0-side counterpart (buyer deal with NO merchant email).
	dealNoEmail := pg6NewV0BookDeal(t, "main-noemail", "deal-6611223344558805", dealRoleBuyer, false)
	repNoEmail := buildDealReport(dealNoEmail.events, cli.ProfileRulesChecker{})
	dealNoEmail.session.reportAt = pg6BaseTime.Add(10 * time.Minute)
	extNoEmailKeep, err := dealNoEmail.session.dealReportExtension(dealNoEmail.events, repNoEmail, dealprofile.AudienceKeep, "capsulectl deal verify --bundle m0.json", dealPrivate{}, nil)
	merchOut["non_email_keep_v0510_counterpart"] = pg6JSONRes(t, extNoEmailKeep, err)

	// Ensure fixture file still exists (guards os import if needed; also checks fixture integrity).
	_, statErr := os.Stat(filepath.Join(merchantFixture, "confirmation.eml"))
	require.NoError(t, statErr)

	fix := pg6ReportMainFixture{
		LegacyCLLAssemble:       legCase,
		LegacySealAndReassemble: resealCase,
		OffLogBookAssemble:      offCase,
		MerchantExtensionsMain:  merchOut,
	}
	pg6CompareMain(t, "report_main.json", pg3Marshal(t, fix))
}
