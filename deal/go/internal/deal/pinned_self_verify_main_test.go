// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"crypto/mldsa"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/cryptotest"
	"time"

	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	emit "github.com/action-state-group/capsule-evidence/go"
	"github.com/action-state-group/checkpointed-local-log/go/checkpoint"
	"github.com/action-state-group/checkpointed-local-log/go/mmr"
	"github.com/fxamacker/cbor/v2"
	"github.com/stretchr/testify/require"
)

// Isolated main-pinned fixed-byte tests for selfVerifyReport in deal_v1_page.go
// (operator-approved 2026-12-29, Diff 1):
//
// `capsulectl-deal verify --bundle` changed between deal/go/v0.51.0 and main via:
//   - PR #4213 (5df433eb3): adds "voice", "say", and "reason" /
//     " Do not rely on this file." on INVALID reports.
//   - PR #4224 (75fdd8a82): reads x-deal-report/v0 rather than returning
//     status "uninterpreted" / finding "not_read".
//   - PR #4048 (013b24b87): adds finding "checkpoint_earlier_form" when a
//     bundle's checkpoint uses the earlier draft -01 claims form.
//
// Expected bytes under testdata/pinned/group6/self_verify_main.json are written
// via PINNED_GROUP6_MAIN_OUT (separate from PINNED_GROUP6_OUT).
// Includes both an earlier-form bundle and a current-form bundle counterpart,
// an ML-DSA-65 signed bundle verified with and without withPageKeys,
// stamp-proof + witness-directory, INVALID tampered bundle, non-report error
// envelope, and canceled context.

type pg6SelfVerifyFixture struct {
	SelfVerifyReport map[string]pg6RawJSONCase `json:"self_verify_report"`
}

// pg6BuildMLDSABundle builds a deterministic single-record bundle whose record
// is signed with ML-DSA-65 so selfVerifyReport returns VALID with withPageKeys
// and INVALID without it.
func pg6BuildMLDSABundle(t *testing.T, label string) (bundleJSON []byte, coseKeyHex string) {
	t.Helper()
	ctx := t.Context()
	cryptotest.SetGlobalRandom(t, pg6Seed("pg6-mldsa-bundle:"+label))
	mKey, err := mldsa.GenerateKey(mldsa.MLDSA65())
	require.NoError(t, err)
	identity, err := emit.NewMLDSA65SigningIdentity(mKey)
	require.NoError(t, err)

	mode, err := cbor.CoreDetEncOptions().EncMode()
	require.NoError(t, err)
	coseRaw, err := mode.Marshal(map[int]any{1: 7, 3: -49, -1: mKey.PublicKey().Bytes()})
	require.NoError(t, err)
	coseKeyHex = hex.EncodeToString(coseRaw)
	coseKeys, err := cli.ParseCOSEKeys([]string{coseKeyHex})
	require.NoError(t, err)

	dir := t.TempDir()
	cpKey := pg3Ed25519Key("pg6-mldsa-cp:" + label)
	cpSeed := pg6WriteFile(t, dir, "cp.seed", []byte(hex.EncodeToString(cpKey.Seed())))
	p := cli.Profile{
		Name:            "pg6-mldsa-" + label,
		Type:            "sqlite",
		Namespace:       "deal",
		LogID:           "deal/pg6-mldsa/" + label,
		TrustedCOSEKeys: []string{coseKeyHex},
	}
	p.Connection.Database = filepath.Join(dir, "mldsa.db")
	p.Checkpoint.Signing = cli.Secret{File: cpSeed}
	p.Checkpoint.TrustedKeys = []string{pg3PubHex(cpKey)}

	target, err := cli.OpenTarget(ctx, p, cli.UseInitialization)
	require.NoError(t, err)
	defer func() { _ = target.Close() }()
	require.NoError(t, target.Artifacts.Init(ctx))

	payload, err := canonical.JCS(map[string]any{"kind": "synthetic-mldsa", "label": label})
	require.NoError(t, err)
	pub, err := target.PublishWith(ctx, cli.Request{
		Version: "capsule-seal-request/v1",
		Capsule: emit.Input{
			ActionID:   "pg6-mldsa/" + label,
			ActionType: emit.ActionTypeFYI,
			Operator:   "pg6-mldsa-" + label,
			Developer:  "capsulectl-deal",
			Timestamp:  pg6BaseTime,
		},
		Payload: payload,
	}, identity)
	require.NoError(t, err)

	cpSigner, err := checkpoint.NewEd25519Signer(cpKey)
	require.NoError(t, err)
	cfg := checkpoint.DefaultRunnerConfig(p.LogID)
	cfg.LeafFormat = mmr.LeafFormatCLL02
	cfg.Cadence = checkpoint.Config{CadenceEntries: 1, CadenceAge: time.Second}
	runner, err := checkpoint.NewRunner(cfg, target.Log, cpSigner)
	require.NoError(t, err)
	ran, err := runner.RunOnce(ctx, pg6BaseTime)
	require.NoError(t, err)
	require.True(t, ran)

	b, err := cli.AssembleBundle(ctx, target.Artifacts, target.Log, p.LogID, cli.BundleOptions{
		Root:           pub.CapsuleID,
		ClosureDepth:   0,
		Payloads:       "selected",
		WithDisclosure: true,
		CandidateKeys:  coseKeys,
	})
	require.NoError(t, err)
	bundleJSON, err = json.Marshal(b)
	require.NoError(t, err)
	return bundleJSON, coseKeyHex
}

func TestPinnedSelfVerifyMain(t *testing.T) {
	pg6IsolateEnv(t)
	ctx := t.Context()
	out := map[string]pg6RawJSONCase{}

	exePath, err := selfVerifyBinary()
	require.NoError(t, err)

	run := func(name string, callCtx context.Context, bundle []byte, proof *entryProof, dirPath string, extra []string) {
		tmpDir := t.TempDir()
		t.Setenv("TMPDIR", tmpDir)
		raw, err := selfVerifyReport(callCtx, bundle, proof, dirPath, extra)
		leftovers, rErr := os.ReadDir(tmpDir)
		require.NoError(t, rErr)
		require.Empty(t, leftovers, "%s: selfVerifyReport must remove its capsulectl-deal-page-* temp dir", name)
		if err != nil {
			ev := pg6ErrVal(err)
			if ev != nil {
				ev.Text = strings.ReplaceAll(ev.Text, exePath, "<self-verify-binary>")
				ev.Safe = strings.ReplaceAll(ev.Safe, exePath, "<self-verify-binary>")
			}
			out[name] = pg6RawJSONCase{RawBytes: pgSharedRawBytesOf(raw), Err: ev}
			return
		}
		rb, jcs, dig := pgSharedRawJSON(t, raw)
		out[name] = pg6RawJSONCase{RawBytes: rb, JCS: jcs, Digest: dig}
	}

	// 1. Earlier-form v0 bundle with countersign directory + producer key
	//    (exercises #4213 voice/say, #4224 x-deal-report/v0, #4048 checkpoint_earlier_form, and extra flags).
	v0Dir := "testdata/deal-v0-report"
	v0BundleRaw, err := os.ReadFile(filepath.Join(v0Dir, "countersigned-keep.bundle.json"))
	require.NoError(t, err)
	csDirAbs, err := filepath.Abs(filepath.Join(v0Dir, "countersigners.json"))
	require.NoError(t, err)
	run("earlier_form_v0_with_countersign", ctx, v0BundleRaw, nil, "", []string{
		"--" + countersignDirectoryFlag, csDirAbs,
		"--" + producerKeyFlag, "a09aa5f47a6759802ff955f8dc2d2a14a5c99d23be97f864127ff9383455a4f0",
	})

	// 2. Current-form bundle counterpart (NO checkpoint_earlier_form finding).
	curBundleRaw := pg6BuildCurrentFormBundle(t, "self-verify-current")
	run("current_form_bundle_counterpart", ctx, curBundleRaw, nil, "", nil)

	// 3. Tampered INVALID bundle: verify exits non-zero, selfVerifyReport still returns the INVALID JSON report
	//    including " Do not rely on this file." (#4213).
	tamperedVal := pg6DecodeJSON(t, v0BundleRaw)
	tExts, ok := tamperedVal["extensions"].(map[string]any)
	require.True(t, ok)
	tSR, ok := tExts[DealReportExtension].(map[string]any)
	require.True(t, ok)
	tAI, ok := tSR["agent_input"].(map[string]any)
	require.True(t, ok)
	tRep, ok := tAI["report"].(map[string]any)
	require.True(t, ok)
	tRep["did_line"] = "Tampered did_line for INVALID verdict."
	tamperedRaw, err := json.Marshal(tamperedVal)
	require.NoError(t, err)
	run("invalid_tampered_bundle", ctx, tamperedRaw, nil, "", nil)

	// 4. v1 witnessed bundle with proof != nil && dirPath != "" (exercises --stamp-proof & --witness-directory).
	witDir := "testdata/v1-witnessed"
	v1KeepRaw, err := os.ReadFile(filepath.Join(witDir, "keep.json"))
	require.NoError(t, err)
	v1ProofRaw, err := os.ReadFile(filepath.Join(witDir, "proof.json"))
	require.NoError(t, err)
	var proof entryProof
	require.NoError(t, json.Unmarshal(v1ProofRaw, &proof))
	witDirAbs, err := filepath.Abs(filepath.Join(witDir, "witnesses.json"))
	require.NoError(t, err)
	run("v1_with_stamp_proof_and_witness_dir", ctx, v1KeepRaw, &proof, witDirAbs, nil)
	// Point 9g (deal_v1_page.go:312 `if proof != nil && dirPath != ""`):
	// passing only proof OR only dirPath must NOT forward --stamp-proof / --witness-directory.
	run("v1_proof_without_dir_skips_stamp_flags", ctx, v1KeepRaw, &proof, "", nil)
	run("v1_dir_without_proof_skips_stamp_flags", ctx, v1KeepRaw, nil, witDirAbs, nil)

	// 5. ML-DSA-65 signed bundle: VALID with withPageKeys (--trusted-cose-key forwarded), INCOMPLETE without it.
	mldsaBundleRaw, mldsaKeyHex := pg6BuildMLDSABundle(t, "self-verify")
	run("mldsa_bundle_with_page_keys_valid", withPageKeys(ctx, []string{mldsaKeyHex}), mldsaBundleRaw, nil, "", nil)
	run("mldsa_bundle_without_page_keys_incomplete", ctx, mldsaBundleRaw, nil, "", nil)

	// 6. Refusal: non-JSON input yields error (no report) -> error.
	run("refuse_invalid_json_no_report", ctx, []byte("{not-json"), nil, "", nil)

	// 6b. Point 9g (deal_v1_page.go:345-346):
	//   - NUL byte in exec arg makes cmd.Run() return syscall.EINVAL (non-*exec.ExitError, ctx.Err()==nil)
	//     hitting line 345 true and line 346 "verify --bundle for the page: %w".
	//   - --help makes cmd.Run() exit 0 (runErr==nil) with non-JSON stdout, hitting
	//     line 345 false (`runErr != nil`) and line 348 "gave no report".
	run("refuse_exec_non_exit_error_nul_arg", ctx, curBundleRaw, nil, "", []string{"\x00"})
	run("refuse_zero_exit_non_json_help", ctx, curBundleRaw, nil, "", []string{"--help"})

	// 7. Refusal: canceled context -> "verify --bundle for the page: context canceled".
	canceledCtx, cancel := context.WithCancel(ctx)
	cancel()
	run("refuse_canceled_context", canceledCtx, curBundleRaw, nil, "", nil)

	pg6CompareMain(t, "self_verify_main.json", pg3Marshal(t, pg6SelfVerifyFixture{
		SelfVerifyReport: out,
	}))
}
