// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"testing"
	"testing/cryptotest"
	"time"

	"github.com/action-state-group/agent-action-capsule/go/witness"
	"github.com/action-state-group/checkpointed-local-log/go/checkpoint"
	"github.com/action-state-group/checkpointed-local-log/go/mmr"
	"github.com/stretchr/testify/require"
)

// TestPinnedVerifyHelpersEarlierFormMain pins the one known, intended post-v0.51.0
// difference in deal_verify_helpers.go (PR #4048, commit 013b24b87):
// receiptsClaim now reads checkpoints in the earlier claims form of draft -01
// via evidencebook.ParseSignedCheckpoint and appends "checkpoint_earlier_form"
// to findings when the claim passes.
//
// Controlled by PINNED_GROUP5_MAIN_OUT so regenerating v0.51.0 fixtures via
// PINNED_GROUP5_OUT never overwrites it.
type pg5EarlierFormFixture struct {
	Target string                 `json:"target"`
	Cases  []pg5ReceiptsClaimCase `json:"cases"`
}

func TestPinnedVerifyHelpersEarlierFormMain(t *testing.T) {
	cryptotest.SetGlobalRandom(t, pg5Seed("TestPinnedVerifyHelpersEarlierFormMain"))

	fix := pg5EarlierFormFixture{
		Target: "deal/go/internal/deal/deal_verify_helpers.go (main-pinned earlier-form receiptsClaim: PR #4048)",
	}

	cpKey := pg3Ed25519Key("vh-ef-cp")
	witKey := pg3Ed25519Key("vh-ef-wit")
	strangerKey := pg3Ed25519Key("vh-ef-stranger")

	currentStmt, _, _ := pg5SignedCheckpoint(t, "deal/vh-ef-log", cpKey, [][]byte{[]byte("ef-leaf-1")}, mmr.LeafFormatCLL02, pg5BaseTime)
	curRec, err := checkpoint.ParseRecord(currentStmt)
	require.NoError(t, err)
	require.False(t, curRec.EarlierForm(), "current checkpoint must not be earlier form")

	// Sign the exact same payload in the earlier claims form via SignCheckpointLegacy.
	payload, err := curRec.Payload().CanonicalJSON()
	require.NoError(t, err)
	signer, err := checkpoint.NewEd25519Signer(cpKey)
	require.NoError(t, err)
	earlierStmt, err := signer.SignCheckpointLegacy(t.Context(), payload, curRec.NewPeaks, curRec.PrevPeaks, curRec.ConsistencyProof)
	require.NoError(t, err)
	efRec, err := checkpoint.ParseRecord(earlierStmt)
	require.NoError(t, err)
	require.True(t, efRec.EarlierForm(), "legacy checkpoint must be earlier form")

	dir, _ := pg5WitnessDirectory(t, pg5WitnessRow{Name: "w1", Endpoint: pg5WitnessURL, Key: witKey})

	efTrusted := pg5ReceiptEntry(t, "ef-trusted", pg5WitnessURL, earlierStmt, witKey, pg5BaseTime.Add(1*time.Minute), true)
	efStranger := pg5ReceiptEntry(t, "ef-stranger", pg5WitnessURL, earlierStmt, strangerKey, pg5BaseTime.Add(1*time.Minute), true)
	curTrusted := pg5ReceiptEntry(t, "cur-trusted", pg5WitnessURL, currentStmt, witKey, pg5BaseTime.Add(1*time.Minute), true)

	for _, tc := range []struct {
		name      string
		entries   any
		statement []byte
		trusted   *witness.Directory
		via       string
	}{
		{"earlier_form_pass_no_via", []any{efTrusted}, earlierStmt, &dir, ""},
		{"earlier_form_pass_via_cadence", []any{efTrusted}, earlierStmt, &dir, "cadence"},
		{"earlier_form_fail_stranger_no_finding", []any{efStranger}, earlierStmt, &dir, ""},
		{"earlier_form_withheld_nil_dir_no_finding", []any{efTrusted}, earlierStmt, nil, ""},
		{"current_form_pass_no_earlier_finding", []any{curTrusted}, currentStmt, &dir, ""},
	} {
		claim, receipts := receiptsClaim(tc.entries, tc.statement, tc.trusted, tc.via)
		cJCS, cSum := pg3JCS(t, claim)
		rJCS, rSum := pg3JCS(t, receipts)
		fix.Cases = append(fix.Cases, pg5ReceiptsClaimCase{
			Name:           tc.name,
			ClaimJCS:       cJCS,
			ClaimSHA256:    cSum,
			ReceiptsJCS:    rJCS,
			ReceiptsSHA256: rSum,
		})
	}

	pg5CompareMain(t, "verify_helpers_earlier_form_main.json", pg3Marshal(t, fix))
}
