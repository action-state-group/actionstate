// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/cryptotest"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	aacbundle "github.com/action-state-group/agent-action-capsule/go/bundle"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
)

type pg3ShortCase struct {
	Input  string `json:"input"`
	Output string `json:"output"`
}

type pg3CountersignLineCase struct {
	Name string `json:"name"`
	Line string `json:"line"`
}

type pg3DecodeEntriesCase struct {
	Name       string `json:"name"`
	Count      int    `json:"count"`
	EntriesJCS string `json:"entries_jcs,omitempty"`
	ErrorKind  string `json:"error_kind,omitempty"`
	Error      string `json:"error,omitempty"`
	SafeError  string `json:"safe_error,omitempty"`
}

type pg3CountersignVerifyCase struct {
	Name      string `json:"name"`
	ViewJCS   string `json:"view_jcs,omitempty"`
	SHA256    string `json:"view_jcs_sha256,omitempty"`
	ErrorKind string `json:"error_kind,omitempty"`
	Error     string `json:"error,omitempty"`
	SafeError string `json:"safe_error,omitempty"`
}

type pg3DealBundleCase struct {
	Name      string `json:"name"`
	Root      string `json:"root,omitempty"`
	SHA256    string `json:"bundle_jcs_sha256,omitempty"`
	ErrorKind string `json:"error_kind,omitempty"`
	Error     string `json:"error,omitempty"`
	SafeError string `json:"safe_error,omitempty"`
}

type pg3CountersignBundleCase struct {
	Name               string `json:"name"`
	OutputJCS          string `json:"output_jcs,omitempty"`
	FileSHA256         string `json:"file_sha256,omitempty"`
	StoredCount        int    `json:"stored_count"`
	StoredDigest       string `json:"stored_digest,omitempty"`
	StoredBundleSHA256 string `json:"stored_bundle_sha256,omitempty"`
	ErrorKind          string `json:"error_kind,omitempty"`
	Error              string `json:"error,omitempty"`
}

type pg3CountersignSuite struct {
	Target          string                     `json:"target"`
	NotCountersign  string                     `json:"deal_not_countersigned_jcs"`
	ShortCases      []pg3ShortCase             `json:"short"`
	LineCases       []pg3CountersignLineCase   `json:"deal_countersign_line"`
	DecodeEntries   []pg3DecodeEntriesCase     `json:"decode_countersign_entries"`
	VerifyCases     []pg3CountersignVerifyCase `json:"deal_countersign_verify"`
	DealBundleCases []pg3DealBundleCase        `json:"deal_bundle_of_and_check"`
	BundleCmdCases  []pg3CountersignBundleCase `json:"countersign_bundle"`
	CLICases        []pg3CountersignBundleCase `json:"command_cli_cases"`
	CommandRefusal  pg3RulingFlagCase          `json:"command_missing_bundle_refusal"`
}

// pg3BuildV0ReportBundle builds a deterministic, verified v0 deal report bundle
// (with standalone x-deal-report/v0 and x-deal-v0 extension) using fixed keys,
// fixed clock, fixed nonces, and zero crypto/rand reads.
func pg3BuildV0ReportBundle(t *testing.T, p *pg3Party, dealID string) ([]byte, []sealedEvent) {
	t.Helper()
	ctx := t.Context()
	s := p.session
	s.dkey = dealprofile.DealKey(s.secret, dealID)
	s.v1 = false
	s.dp.LogID = "deal/" + dealID
	_, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO deal_keys (deal_id, deal_key) VALUES (?, ?)`, dealID, s.dkey)
	require.NoError(t, err)

	openEv := pg3FixEvent(dealID, nil, p.now, pg3BuyerOpenEvent())
	req, digest, err := s.stepRequest(nil, openEv, dealCapsuleCurrent)
	require.NoError(t, err)
	book, err := s.shelf.Open(ctx, s.dp.LogID)
	require.NoError(t, err)

	// Append the real v0 step Capsule via appendTo using bookStepEntry so
	// shelfDealIndex.bookSteps (and `deal countersign` CLI) reads it cleanly.
	// Keep only LocalField (the sole field bookStep reads) so Book.AppendCapsule's
	// map iteration over entry.Fields has a single deterministic order.
	at, stepEntry, err := s.bookStepEntry(nil, openEv, req.Payload)
	require.NoError(t, err)
	stepEntry.Fields = map[string]string{dealprofile.LocalField: stepEntry.Fields[dealprofile.LocalField]}
	rec, err := s.appendTo(ctx, book, at, req, stepEntry)
	require.NoError(t, err)
	cp, err := book.Checkpoint(ctx)
	require.NoError(t, err)

	events := []sealedEvent{{
		CapsuleID: rec.RecordID,
		Digest:    digest,
		Sequence:  rec.Seq,
		Event:     openEv,
	}}

	bundleRes, err := book.Bundle(ctx, evidencebook.BundleRequest{
		Root:                        rec.RecordID,
		Include:                     []string{rec.RecordID},
		Payloads:                    evidencebook.PayloadsAll,
		At:                          &cp,
		DisclosureRecordedElsewhere: true,
		ProducerKey:                 pg3Pub(p.ownKey),
	})
	require.NoError(t, err)
	b, err := cli.DecodeBundleJSON(bundleRes.JSON)
	require.NoError(t, err)

	// Attach deterministic standalone x-deal-report/v0 + x-deal-v0 pointer.
	bound, err := dealBoundCheckpoint(b)
	require.NoError(t, err)
	cpMap, ok := b["checkpoint"].(map[string]interface{})
	require.True(t, ok)
	extBody := map[string]interface{}{
		"deal_id":   dealID,
		"audience":  dealprofile.AudienceKeep,
		"type":      "purchase",
		"lifecycle": map[string]interface{}{"as_of": cpMap["timestamp"]},
	}
	rep := dealprofile.Report{
		DealID:     dealID,
		Audience:   dealprofile.AudienceKeep,
		Body:       extBody,
		Checkpoint: bound,
		Nonce:      pg3Hex32("v0-report-nonce:" + dealID),
	}
	repPayload, err := dealprofile.ReportPayload(rep)
	require.NoError(t, err)
	repCap, err := dealprofile.ReportCapsule(s.operator(), "capsulectl-deal", p.now)
	require.NoError(t, err)
	repRecord, err := cli.Seal(cli.Request{Version: "capsule-seal-request/v1", Capsule: repCap, Payload: repPayload}, s.key)
	require.NoError(t, err)
	capObj, err := cli.DecodeBundleJSON(repRecord.Capsule)
	require.NoError(t, err)
	capObj["signature"] = hex.EncodeToString(repRecord.ProducerEnvelope)
	capObj["key_id"] = p.pubHex()
	inputObj, err := cli.DecodeBundleJSON(repPayload)
	require.NoError(t, err)

	exts, ok := b["extensions"].(map[string]interface{})
	require.True(t, ok)
	exts[dealprofile.ReportExtension] = map[string]interface{}{"record": capObj, "agent_input": inputObj}
	exts[DealProfile] = map[string]interface{}{DealReportPointer: repRecord.CapsuleID}

	out, err := json.Marshal(b)
	require.NoError(t, err)
	return out, events
}

func TestPinnedCountersign(t *testing.T) {
	ctx := t.Context()
	cryptotest.SetGlobalRandom(t, 405431)

	notCSJCS, _ := pg3JCS(t, dealNotCountersigned())

	// 1. short
	var shortCases []pg3ShortCase
	for _, in := range []string{"", "0123456789abcdef", "0123456789abcdef0", pg3Hex32("key")} {
		shortCases = append(shortCases, pg3ShortCase{Input: in, Output: short(in)})
	}

	// 2. dealCountersignLine (all states × receipt variants).
	var lineCases []pg3CountersignLineCase
	keyID := pg3Hex32("unknown-signer")
	for _, tc := range []struct {
		name string
		r    cli.CountersignatureReport
	}{
		{
			name: "resolved_no_checks_verified_receipt",
			r:    cli.CountersignatureReport{State: "resolved", SignerName: "Example Signer", Receipt: "verified"},
		},
		{
			name: "resolved_with_checks_absent_receipt",
			r: cli.CountersignatureReport{
				State: "resolved", SignerName: "Example Signer", Receipt: "absent",
				Checks: []cli.CountersignCheck{{Name: "range membership", Result: "established"}, {Name: "closure", Result: "pass"}},
			},
		},
		{
			name: "resolved_unverified_receipt",
			r:    cli.CountersignatureReport{State: "resolved", SignerName: "Example Signer", Receipt: "unverified"},
		},
		{
			name: "not_independent",
			r:    cli.CountersignatureReport{State: "not_independent", SignerName: "Ignored", Receipt: "verified"},
		},
		{
			name: "unresolved_signer_absent_receipt",
			r:    cli.CountersignatureReport{State: "unresolved_signer", Signer: cli.CountersignSigner{KeyID: keyID}, Receipt: "absent"},
		},
		{
			name: "unresolved_signer_no_receipt_field",
			r:    cli.CountersignatureReport{State: "unresolved_signer", Signer: cli.CountersignSigner{KeyID: "shortkey"}},
		},
		{
			name: "unknown_state_default",
			r:    cli.CountersignatureReport{State: "unverified", Receipt: "verified"},
		},
	} {
		lineCases = append(lineCases, pg3CountersignLineCase{
			Name: tc.name,
			Line: dealCountersignLine(tc.r),
		})
	}

	// 3. decodeCountersignEntries (single object, array, empty array, bad JSON, missing file).
	dir := t.TempDir()
	csKey := pg3Ed25519Key("countersigner-1")
	sampleEntry := pg3SignCountersignEntry(t, csKey, "countersign.example", pg3Hex32("sample-bundle"), []cli.CountersignCheck{{Name: "range", Result: "established"}})

	singlePath := filepath.Join(dir, "single.json")
	singleRaw, err := json.Marshal(sampleEntry)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(singlePath, singleRaw, 0o600))

	arrayPath := filepath.Join(dir, "array.json")
	arrayRaw, err := json.Marshal([]cli.CountersignatureEntry{sampleEntry})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(arrayPath, arrayRaw, 0o600))

	emptyArrPath := filepath.Join(dir, "empty-array.json")
	require.NoError(t, os.WriteFile(emptyArrPath, []byte("  []\n"), 0o600))

	badPath := filepath.Join(dir, "bad.json")
	require.NoError(t, os.WriteFile(badPath, []byte("{not json"), 0o600))

	missingPath := filepath.Join(dir, "missing.json")

	var decodeCases []pg3DecodeEntriesCase
	for _, tc := range []struct {
		name string
		path string
	}{
		{"single_object", singlePath},
		{"array_of_one", arrayPath},
		{"refuse_empty_array", emptyArrPath},
		{"refuse_bad_json", badPath},
		{"refuse_missing_file", missingPath},
	} {
		entries, dErr := decodeCountersignEntries(tc.path)
		c := pg3DecodeEntriesCase{Name: tc.name, Count: len(entries)}
		if dErr != nil {
			k, txt, safe := pg3ErrInfo(dErr)
			c.ErrorKind = k
			c.Error = pg3NormPath(txt, dir)
			c.SafeError = pg3NormPath(safe, dir)
		} else {
			c.EntriesJCS, _ = pg3JCS(t, entries)
		}
		decodeCases = append(decodeCases, c)
	}

	// 4. Deterministic v0 deal report bundle -> dealCountersignVerify + dealBundleOf / dealBundleCheck.
	v0Party := newPG3Party(t, "v0", "countersign", true)
	bundleRaw, events := pg3BuildV0ReportBundle(t, v0Party, pg3DealID)

	decodeBundle := func(raw []byte) map[string]interface{} {
		b, dErr := cli.DecodeBundleJSON(raw)
		require.NoError(t, dErr)
		return b
	}
	bundleDigest, err := aacbundle.BundleDigest(decodeBundle(bundleRaw))
	require.NoError(t, err)

	var verifyCases []pg3CountersignVerifyCase
	captureVerify := func(name string, b map[string]interface{}, directory string) {
		view, vErr := dealCountersignVerify(ctx, b, directory, v0Party.session.p)
		c := pg3CountersignVerifyCase{Name: name}
		if vErr != nil {
			c.ErrorKind, c.Error, c.SafeError = pg3ErrInfo(vErr)
		} else {
			c.ViewJCS, c.SHA256 = pg3JCS(t, view)
		}
		verifyCases = append(verifyCases, c)
	}

	// No countersignatures -> dealNotCountersigned.
	captureVerify("no_countersignatures", decodeBundle(bundleRaw), pg3CountersignDirRel)

	// Countersignature present, empty directory -> ErrInput refusal.
	{
		b := decodeBundle(bundleRaw)
		e := pg3SignCountersignEntry(t, csKey, "countersign.example", bundleDigest, nil)
		require.NoError(t, cli.AttachCountersignatures(b, []cli.CountersignatureEntry{e}))
		captureVerify("refuse_empty_directory", b, "")
	}

	// Invalid signature (signed over wrong digest) -> refusal.
	{
		b := decodeBundle(bundleRaw)
		bad := pg3SignCountersignEntry(t, csKey, "countersign.example", pg3Hex32("other-bundle"), nil)
		require.NoError(t, cli.AttachCountersignatures(b, []cli.CountersignatureEntry{bad}))
		captureVerify("refuse_wrong_digest_signature", b, pg3CountersignDirRel)
	}

	// Valid independent countersignature listed in directory -> Rung "countersigned".
	{
		b := decodeBundle(bundleRaw)
		good := pg3SignCountersignEntry(t, csKey, "countersign.example", bundleDigest, []cli.CountersignCheck{{Name: "range membership", Result: "established"}})
		require.NoError(t, cli.AttachCountersignatures(b, []cli.CountersignatureEntry{good}))
		captureVerify("valid_resolved_countersigner", b, pg3CountersignDirRel)
	}

	// Self-countersignature by producer's own key (even though listed in directory!) -> self_countersigned.
	{
		b := decodeBundle(bundleRaw)
		self := pg3SignCountersignEntry(t, v0Party.ownKey, "self.example", bundleDigest, []cli.CountersignCheck{{Name: "everything", Result: "established"}})
		require.NoError(t, cli.AttachCountersignatures(b, []cli.CountersignatureEntry{self}))
		captureVerify("self_countersigned_not_independent", b, pg3CountersignDirRel)
	}

	// Valid countersignature by key NOT in directory -> unresolved_signer.
	{
		b := decodeBundle(bundleRaw)
		unlistedKey := pg3Ed25519Key("unlisted-countersigner")
		unlisted := pg3SignCountersignEntry(t, unlistedKey, "unlisted.example", bundleDigest, nil)
		require.NoError(t, cli.AttachCountersignatures(b, []cli.CountersignatureEntry{unlisted}))
		captureVerify("unresolved_signer", b, pg3CountersignDirRel)
	}

	// 5. dealBundleOf & dealBundleCheck (valid + all refusal branches).
	var bundleCases []pg3DealBundleCase
	bundleFile := filepath.Join(dir, "v0-bundle.json")
	require.NoError(t, os.WriteFile(bundleFile, bundleRaw, 0o600))

	captureBundle := func(name string, got map[string]interface{}, bErr error) {
		c := pg3DealBundleCase{Name: name}
		if bErr != nil {
			k, txt, safe := pg3ErrInfo(bErr)
			c.ErrorKind = k
			c.Error = pg3NormPath(txt, dir)
			c.SafeError = pg3NormPath(safe, dir)
		} else {
			c.Root, _ = got["root"].(string)
			_, c.SHA256 = pg3JCS(t, got)
		}
		bundleCases = append(bundleCases, c)
	}

	// Valid dealBundleOf and dealBundleCheck.
	gotOf, err := v0Party.session.dealBundleOf(bundleFile, pg3DealID, events)
	captureBundle("dealBundleOf_valid", gotOf, err)
	gotCheck, err := v0Party.session.dealBundleCheck(bundleRaw, pg3DealID, events)
	captureBundle("dealBundleCheck_valid", gotCheck, err)

	// dealBundleCheck refusal: wrong deal_id in extension.
	gotWrongDeal, err := v0Party.session.dealBundleCheck(bundleRaw, pg3OtherDealID, events)
	captureBundle("dealBundleCheck_refuse_other_deal_id", gotWrongDeal, err)

	// dealBundleCheck refusal: root not in events.
	gotNoRoot, err := v0Party.session.dealBundleCheck(bundleRaw, pg3DealID, nil)
	captureBundle("dealBundleCheck_refuse_root_not_in_events", gotNoRoot, err)

	// dealBundleCheck refusal: tampered bundle fails verifyProducedBundle.
	tampered := bytes.Replace(bundleRaw, []byte(`"bundle_version":"2"`), []byte(`"bundle_version":"9"`), 1)
	gotTampered, err := v0Party.session.dealBundleCheck(tampered, pg3DealID, events)
	captureBundle("dealBundleCheck_refuse_tampered", gotTampered, err)

	// dealBundleCheck refusal: bundle from another shelf/profile (wrong log_id).
	otherParty := newPG3Party(t, "other-v0", "countersign-other", true)
	otherBundleRaw, _ := pg3BuildV0ReportBundle(t, otherParty, pg3OtherDealID)
	gotOtherLog, err := v0Party.session.dealBundleCheck(otherBundleRaw, pg3DealID, events)
	captureBundle("dealBundleCheck_refuse_other_log", gotOtherLog, err)

	// dealBundleCheck refusal: same log_id, signed by another profile's checkpoint key.
	wrongCPParty := newPG3Party(t, "wrong-cp", "countersign-wrong-cp", true)
	wrongCPBundleRaw, _ := pg3BuildV0ReportBundle(t, wrongCPParty, pg3DealID)
	gotWrongCP, err := v0Party.session.dealBundleCheck(wrongCPBundleRaw, pg3DealID, events)
	captureBundle("dealBundleCheck_refuse_wrong_checkpoint_key", gotWrongCP, err)

	// dealBundleOf refusal: missing file.
	gotMissing, err := v0Party.session.dealBundleOf(missingPath, pg3DealID, events)
	captureBundle("dealBundleOf_refuse_missing_file", gotMissing, err)

	// 5b. countersignBundle (not_countersigned stores nothing, attach valid entry stores row,
	// verify already-attached read-only preserves stored row).
	readStoredCountersign := func(p *pg3Party, dealID string) (int, string, string) {
		db, _, dbErr := cli.SqliteConnection(p.session.p)
		require.NoError(t, dbErr)
		defer func() { require.NoError(t, db.Close()) }()
		rows, qErr := db.QueryContext(ctx,
			`SELECT bundle_digest, bundle, stored_at FROM deal_countersignatures WHERE deal_id=? ORDER BY bundle_digest`,
			dealID,
		)
		require.NoError(t, qErr)
		defer func() { require.NoError(t, rows.Close()) }()
		var count int
		var digest string
		var bundleBytes []byte
		for rows.Next() {
			var d, storedAt string
			var b []byte
			require.NoError(t, rows.Scan(&d, &b, &storedAt))
			// storeCountersigned writes cli.Clock() to stored_at; validate RFC3339 format only.
			_, tErr := time.Parse(time.RFC3339, storedAt)
			require.NoError(t, tErr)
			count++
			digest, bundleBytes = d, b
		}
		require.NoError(t, rows.Err())
		if count == 0 {
			return 0, "", ""
		}
		_, sum := pg3RawJCS(t, bundleBytes)
		return count, digest, sum
	}

	var bundleCmdCases []pg3CountersignBundleCase
	{
		csBundlePath := filepath.Join(dir, "cs-target-bundle.json")
		require.NoError(t, os.WriteFile(csBundlePath, bundleRaw, 0o600))
		goodEntry := pg3SignCountersignEntry(t, csKey, "countersign.example", bundleDigest, []cli.CountersignCheck{{Name: "range membership", Result: "established"}})
		goodEntryPath := filepath.Join(dir, "good-entry.json")
		goodEntryRaw, mErr := json.Marshal(goodEntry)
		require.NoError(t, mErr)
		require.NoError(t, os.WriteFile(goodEntryPath, goodEntryRaw, 0o600))

		runCSBundle := func(name string, raw []byte, entryPath string) {
			b, dErr := cli.DecodeBundleJSON(raw)
			require.NoError(t, dErr)
			c := &cobra.Command{}
			var buf, errBuf bytes.Buffer
			c.SetOut(&buf)
			c.SetErr(&errBuf)
			c.SetContext(ctx)
			c.Flags().Bool("json", true, "")
			rErr := v0Party.session.countersignBundle(c, pg3DealID, b, csBundlePath, entryPath, pg3CountersignDirRel)
			row := pg3CountersignBundleCase{Name: name}
			if rErr != nil {
				row.ErrorKind, row.Error, _ = pg3ErrInfo(rErr)
				row.Error = pg3NormPath(row.Error, dir)
			} else {
				jcs, _ := pg3RawJCS(t, buf.Bytes())
				row.OutputJCS = pg3NormPath(jcs, dir)
				diskBytes, rdErr := os.ReadFile(csBundlePath)
				require.NoError(t, rdErr)
				_, row.FileSHA256 = pg3RawJCS(t, diskBytes)
			}
			row.StoredCount, row.StoredDigest, row.StoredBundleSHA256 = readStoredCountersign(v0Party, pg3DealID)
			bundleCmdCases = append(bundleCmdCases, row)
		}

		// Before any entry is attached, view.Finding == "not_countersigned" so nothing is stored.
		runCSBundle("verify_not_countersigned_stores_nothing", bundleRaw, "")
		runCSBundle("attach_valid_entry", bundleRaw, goodEntryPath)
		attachedRaw, rdErr := os.ReadFile(csBundlePath)
		require.NoError(t, rdErr)
		runCSBundle("verify_attached_without_entry", attachedRaw, "")
	}

	// 5c. dealCountersignCommand end-to-end on a v0 deal via isolated XDG_CONFIG_HOME profile.
	var cliCases []pg3CountersignBundleCase
	{
		cliParty := newPG3Party(t, "v0-cli", "countersign-cli", true)
		cliBundleRaw, _ := pg3BuildV0ReportBundle(t, cliParty, pg3DealID)
		cliBundlePath := filepath.Join(cliParty.dir, "cli-v0-bundle.json")
		require.NoError(t, os.WriteFile(cliBundlePath, cliBundleRaw, 0o600))
		cliDigest, dErr := aacbundle.BundleDigest(decodeBundle(cliBundleRaw))
		require.NoError(t, dErr)
		cliEntry := pg3SignCountersignEntry(t, csKey, "countersign.example", cliDigest, []cli.CountersignCheck{{Name: "range membership", Result: "established"}})
		cliEntryPath := filepath.Join(cliParty.dir, "cli-entry.json")
		cliEntryRaw, mErr := json.Marshal(cliEntry)
		require.NoError(t, mErr)
		require.NoError(t, os.WriteFile(cliEntryPath, cliEntryRaw, 0o600))
		absDir, aErr := filepath.Abs(pg3CountersignDirRel)
		require.NoError(t, aErr)

		// Missing --directory (and none on profile) -> errNoCountersignDirectory.
		{
			_, _, cErr := pg3RunCLI(t, cliParty, "countersign", "--deal", pg3DealID, "--bundle", cliBundlePath)
			row := pg3CountersignBundleCase{Name: "cli_v0_refuse_no_directory"}
			row.ErrorKind, row.Error, _ = pg3ErrInfo(cErr)
			row.StoredCount, row.StoredDigest, row.StoredBundleSHA256 = readStoredCountersign(cliParty, pg3DealID)
			cliCases = append(cliCases, row)
		}

		// Attach + verify + store via CLI with --directory.
		{
			stdout, _, cErr := pg3RunCLI(t, cliParty, "countersign", "--deal", pg3DealID, "--bundle", cliBundlePath, "--entry", cliEntryPath, "--directory", absDir)
			require.NoError(t, cErr)
			jcs, _ := pg3RawJCS(t, []byte(stdout))
			jcs = pg3NormPath(jcs, cliParty.dir)
			jcs = strings.ReplaceAll(jcs, absDir, pg3CountersignDirRel)
			diskBytes, rdErr := os.ReadFile(cliBundlePath)
			require.NoError(t, rdErr)
			_, fileSum := pg3RawJCS(t, diskBytes)
			sc, sd, sb := readStoredCountersign(cliParty, pg3DealID)
			cliCases = append(cliCases, pg3CountersignBundleCase{
				Name:               "cli_v0_attach_verify_and_store",
				OutputJCS:          jcs,
				FileSHA256:         fileSum,
				StoredCount:        sc,
				StoredDigest:       sd,
				StoredBundleSHA256: sb,
			})
		}
	}

	// 6. dealCountersignCommand missing --bundle refusal.
	cmd := dealCountersignCommand()
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	cmd.SetArgs([]string{"--deal", pg3DealID})
	cmdErr := cmd.ExecuteContext(ctx)
	ck, ctxt, csafe := pg3ErrInfo(cmdErr)

	suite := pg3CountersignSuite{
		Target:          "deal/go/internal/deal/deal_countersign.go",
		NotCountersign:  notCSJCS,
		ShortCases:      shortCases,
		LineCases:       lineCases,
		DecodeEntries:   decodeCases,
		VerifyCases:     verifyCases,
		DealBundleCases: bundleCases,
		BundleCmdCases:  bundleCmdCases,
		CLICases:        cliCases,
		CommandRefusal:  pg3RulingFlagCase{Name: "refuse_missing_bundle_flag", ErrorKind: ck, Error: ctxt, SafeError: csafe},
	}
	pg3Compare(t, "countersign.json", pg3Marshal(t, suite))
}
