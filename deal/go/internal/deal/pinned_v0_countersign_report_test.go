// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	aacbundle "github.com/action-state-group/agent-action-capsule/go/bundle"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/require"
)

// Fixed-byte characterization tests for deal_v0_countersign_report.go
// (actionstate#4054 Group 6, sub-group 2).
//
// Expected bytes under testdata/pinned/group6/v0_countersign_report.json come
// from `git archive deal/go/v0.51.0` via PINNED_GROUP6_OUT.

type pg6VerifyCountersignCLICase struct {
	HasCountersign bool          `json:"has_countersign"`
	CountersignJCS string        `json:"countersign_jcs,omitempty"`
	CountersignDig string        `json:"countersign_digest,omitempty"`
	Stdout         *string       `json:"stdout,omitempty"`
	Stderr         *string       `json:"stderr,omitempty"`
	ExitCode       int           `json:"exit_code"`
	Err            *pg6ReportErr `json:"err,omitempty"`
}

type pg6V0CountersignReportFixture struct {
	ShownDirectory map[string]string                      `json:"shown_directory"`
	LastName       map[string]string                      `json:"last_name"`
	MemberDirect   map[string]pg6ReportJSONResult         `json:"v0_countersign_member"`
	CLIVerify      map[string]pg6VerifyCountersignCLICase `json:"cli_verify_countersign"`
}

func pg6ExtractV0Countersign(t *testing.T, stdout string) (bool, map[string]any) {
	t.Helper()
	report := pg6DecodeJSON(t, []byte(stdout))
	exts, ok := report["extensions"].([]any)
	require.True(t, ok, "verify report must contain extensions array")
	for _, raw := range exts {
		entry, ok := raw.(map[string]any)
		require.True(t, ok)
		if entry["kind"] == DealProfile {
			csRaw, present := entry["countersign"]
			if !present {
				return false, nil
			}
			csMap, ok := csRaw.(map[string]any)
			require.True(t, ok, "countersign member must be an object")
			return true, csMap
		}
	}
	t.Fatalf("no %s extension entry found in verify report", DealProfile)
	return false, nil
}

func TestPinnedV0CountersignReport(t *testing.T) {
	pg6IsolateEnv(t)
	ctx := t.Context()

	// 1. shownDirectory and lastName.
	shown := map[string]string{
		"posix_abs":          shownDirectory("/home/alice/secrets/countersigners.json"),
		"posix_rel":          shownDirectory("testdata/deal-v0-report/countersigners.json"),
		"bare_name":          shownDirectory("countersigners.json"),
		"windows_path":       shownDirectory(`C:\work\alice\dir\countersigners.json`),
		"https_full_strip":   shownDirectory("https://user:pass@dir.example:8443/v1/countersigners.json?token=secret#frag"),
		"https_force_query":  shownDirectory("https://dir.example/cs.json?"),
		"http_strip":         shownDirectory("http://user@dir.example/cs.json?k=v#top"),
		"file_url_posix":     shownDirectory("file:///home/alice/private/countersigners.json?k=v"),
		"file_url_windows":   shownDirectory(`file:///C:\work\alice\cs.json`),
		"custom_scheme_path": shownDirectory("s3://user:pass@bucket.example/a/b/dir.json?x=1#y"),
		"custom_scheme_root": shownDirectory("s3://bucket.example/"),
		"custom_scheme_none": shownDirectory("s3://bucket.example"),
		"malformed_url":      shownDirectory("https://[::1]:badport/dir.json"),
	}
	lastNames := map[string]string{
		"posix":   lastName("/a/b/c.json"),
		"windows": lastName(`C:\a\b\c.json`),
		"mixed":   lastName(`C:\a/b\c.json`),
		"bare":    lastName("c.json"),
		"root":    lastName("/"),
		"empty":   lastName(""),
	}

	// 2. Direct v0CountersignMember calls.
	fixtureDir := "testdata/deal-v0-report"
	bundlePath := filepath.Join(fixtureDir, "countersigned-keep.bundle.json")
	csDirPath := filepath.Join(fixtureDir, "countersigners.json")
	bundleRaw, err := os.ReadFile(bundlePath)
	require.NoError(t, err)
	bundleVal, err := cli.DecodeBundleJSON(bundleRaw)
	require.NoError(t, err)

	prodKeyBytes, err := hex.DecodeString("a09aa5f47a6759802ff955f8dc2d2a14a5c99d23be97f864127ff9383455a4f0")
	require.NoError(t, err)
	prodKeys := []ed25519.PublicKey{ed25519.PublicKey(prodKeyBytes)}

	memberOut := map[string]pg6ReportJSONResult{}
	// Absent countersignatures -> nil.
	noCS := pg6CloneMap(t, bundleVal)
	delete(noCS, "countersignatures")
	memberOut["absent_countersignatures"] = pg6JSONRes(t, v0CountersignMember(ctx, noCS, csDirPath, prodKeys), nil)

	// Empty countersignatures slice -> nil.
	emptyCS := pg6CloneMap(t, bundleVal)
	emptyCS["countersignatures"] = []any{}
	memberOut["empty_countersignatures"] = pg6JSONRes(t, v0CountersignMember(ctx, emptyCS, csDirPath, prodKeys), nil)

	// Fixture bundle with producer key (3 entries, entry 1 not_independent).
	memberOut["fixture_with_producer_key"] = pg6JSONRes(t, v0CountersignMember(ctx, bundleVal, csDirPath, prodKeys), nil)

	// Fixture bundle without producer key (entry 1 becomes unresolved_signer).
	memberOut["fixture_without_producer_key"] = pg6JSONRes(t, v0CountersignMember(ctx, bundleVal, csDirPath, nil), nil)

	// Synthetic 2-entry bundle: 1 resolved + 1 invalid signature.
	tmp := t.TempDir()
	signer1 := pg3Ed25519Key("pg6-v0-cs-signer1")
	signer2 := pg3Ed25519Key("pg6-v0-cs-signer2")
	digest, err := aacbundle.BundleDigest(noCS)
	require.NoError(t, err)
	eValid := pg3SignCountersignEntry(t, signer1, "signer-one", digest, []cli.CountersignCheck{{Name: "signatures", Result: "pass"}})
	eInvalid := pg3SignCountersignEntry(t, signer2, "signer-two", pg3Hex32("wrong-bundle-digest"), []cli.CountersignCheck{{Name: "signatures", Result: "pass"}})
	rawEntries, err := json.Marshal([]cli.CountersignatureEntry{eValid, eInvalid})
	require.NoError(t, err)
	decEntries := json.NewDecoder(bytes.NewReader(rawEntries))
	decEntries.UseNumber()
	var genericEntries []any
	require.NoError(t, decEntries.Decode(&genericEntries))
	synthVal := pg6CloneMap(t, noCS)
	synthVal["countersignatures"] = genericEntries

	synthDirJSON, err := json.Marshal(struct {
		Countersigners []struct {
			Name          string   `json:"name"`
			KeyIDs        []string `json:"key_ids"`
			IndependentOf []string `json:"independent_of"`
		} `json:"countersigners"`
	}{
		Countersigners: []struct {
			Name          string   `json:"name"`
			KeyIDs        []string `json:"key_ids"`
			IndependentOf []string `json:"independent_of"`
		}{
			{Name: "Signer One", KeyIDs: []string{pg3PubHex(signer1)}, IndependentOf: []string{"buyer", "seller"}},
			{Name: "Signer Two", KeyIDs: []string{pg3PubHex(signer2)}, IndependentOf: []string{"buyer", "seller"}},
		},
	})
	require.NoError(t, err)
	synthDirPath := pg6WriteFile(t, tmp, "synth-countersigners.json", synthDirJSON)
	memberOut["synthetic_valid_and_invalid_entry"] = pg6JSONRes(t, v0CountersignMember(ctx, synthVal, synthDirPath, nil), nil)

	// Missing directory file -> error member (normalize temp path).
	missingDir := filepath.Join(tmp, "missing-dir.json")
	missRes := v0CountersignMember(ctx, bundleVal, missingDir, prodKeys)
	if dirStr, ok := missRes["directory"].(string); ok {
		missRes["directory"] = pg3NormPath(dirStr, tmp)
	}
	if errStr, ok := missRes["error"].(string); ok {
		missRes["error"] = pg3NormPath(errStr, tmp)
	}
	memberOut["missing_directory"] = pg6JSONRes(t, missRes, nil)

	// Malformed directory JSON -> error member.
	badDir := pg6WriteFile(t, tmp, "bad-dir.json", []byte(`{not-json`))
	badRes := v0CountersignMember(ctx, bundleVal, badDir, prodKeys)
	if dirStr, ok := badRes["directory"].(string); ok {
		badRes["directory"] = pg3NormPath(dirStr, tmp)
	}
	if errStr, ok := badRes["error"].(string); ok {
		badRes["error"] = pg3NormPath(errStr, tmp)
	}
	memberOut["malformed_directory"] = pg6JSONRes(t, badRes, nil)

	// Uncanonicalizable countersignatures (math.NaN()) -> JCS error member.
	nanVal := map[string]any{"countersignatures": []any{math.NaN()}}
	memberOut["uncanonicalizable_nan"] = pg6JSONRes(t, v0CountersignMember(ctx, nanVal, "dir.json", nil), nil)

	// 3. CLI verify --bundle --countersign-directory (pinning ONLY exit error + countersign member).
	cliOut := map[string]pg6VerifyCountersignCLICase{}
	absBundle, err := filepath.Abs(bundlePath)
	require.NoError(t, err)
	absCSDir, err := filepath.Abs(csDirPath)
	require.NoError(t, err)

	runCLICase := func(name string, args ...string) {
		stdout, stderr, runErr := pg6RunCLI(t, nil, "", args...)
		if runErr != nil {
			cliOut[name] = pg6VerifyCountersignCLICase{
				Stdout:   pgSharedStrPtr(stdout),
				Stderr:   pgSharedStrPtr(stderr),
				ExitCode: cli.ExitCode(runErr),
				Err:      pg6ErrVal(runErr),
			}
			return
		}
		hasCS, cs := pg6ExtractV0Countersign(t, stdout)
		if !hasCS {
			cliOut[name] = pg6VerifyCountersignCLICase{
				HasCountersign: false,
				Stderr:         pgSharedStrPtr(stderr),
				ExitCode:       cli.ExitCode(runErr),
			}
			return
		}
		jcs, dig := pg3JCS(t, cs)
		cliOut[name] = pg6VerifyCountersignCLICase{
			HasCountersign: true,
			CountersignJCS: jcs,
			CountersignDig: dig,
			Stderr:         pgSharedStrPtr(stderr),
			ExitCode:       cli.ExitCode(runErr),
		}
	}

	runCLICase("ok_with_producer_key", "verify", "--bundle", absBundle, "--countersign-directory", absCSDir, "--producer-key", "a09aa5f47a6759802ff955f8dc2d2a14a5c99d23be97f864127ff9383455a4f0")
	runCLICase("ok_without_producer_key", "verify", "--bundle", absBundle, "--countersign-directory", absCSDir)
	runCLICase("ok_without_directory", "verify", "--bundle", absBundle)
	runCLICase("refuse_without_bundle", "verify", "--capsule", absBundle, "--countersign-directory", absCSDir)
	runCLICase("refuse_producer_key_without_directory", "verify", "--bundle", absBundle, "--producer-key", "a09aa5f47a6759802ff955f8dc2d2a14a5c99d23be97f864127ff9383455a4f0")
	runCLICase("refuse_invalid_producer_key", "verify", "--bundle", absBundle, "--countersign-directory", absCSDir, "--producer-key", "zz")

	fix := pg6V0CountersignReportFixture{
		ShownDirectory: shown,
		LastName:       lastNames,
		MemberDirect:   memberOut,
		CLIVerify:      cliOut,
	}
	pg6Compare(t, "v0_countersign_report.json", pg3Marshal(t, fix))
}
