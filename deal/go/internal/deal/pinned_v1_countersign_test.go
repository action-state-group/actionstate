// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	aacbundle "github.com/action-state-group/agent-action-capsule/go/bundle"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
)

type pg3WithheldCheckCase struct {
	Name  string `json:"name"`
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

type pg3WithheldFormCase struct {
	Name      string   `json:"name"`
	SHA256    string   `json:"withheld_jcs_sha256,omitempty"`
	Keys      []string `json:"top_level_keys,omitempty"`
	ErrorKind string   `json:"error_kind,omitempty"`
	Error     string   `json:"error,omitempty"`
}

type pg3V1BundleCheckCase struct {
	Name      string `json:"name"`
	Seq       int    `json:"seq,omitempty"`
	Root      string `json:"root,omitempty"`
	ErrorKind string `json:"error_kind,omitempty"`
	Error     string `json:"error,omitempty"`
	SafeError string `json:"safe_error,omitempty"`
}

type pg3StoredCountersignCase struct {
	Name      string `json:"name"`
	BookSize  int    `json:"book_size"`
	GradeJCS  string `json:"grade_jcs,omitempty"`
	SHA256    string `json:"grade_jcs_sha256,omitempty"`
	ErrorKind string `json:"error_kind,omitempty"`
	Error     string `json:"error,omitempty"`
	SafeError string `json:"safe_error,omitempty"`
}

type pg3WriteWithheldCase struct {
	Name       string `json:"name"`
	OutputJCS  string `json:"output_jcs,omitempty"`
	FileSHA256 string `json:"file_sha256,omitempty"`
	ErrorKind  string `json:"error_kind,omitempty"`
	Error      string `json:"error,omitempty"`
}

type pg3V1CountersignSuite struct {
	Target              string                     `json:"target"`
	CheckWithheldMember []pg3WithheldCheckCase     `json:"check_withheld_member"`
	WithheldForm        []pg3WithheldFormCase      `json:"withheld_form_and_v1_withheld_bundle"`
	WriteV1Withheld     pg3WriteWithheldCase       `json:"write_v1_withheld"`
	V1BundleCheck       []pg3V1BundleCheckCase     `json:"v1_bundle_check"`
	V1StoredCountersign []pg3StoredCountersignCase `json:"v1_book_size_and_stored_countersign"`
	CLICases            []pg3CountersignBundleCase `json:"run_v1_countersign_cli"`
}

func pg3MinimalValidWithheldMap() map[string]interface{} {
	return map[string]interface{}{
		"bundle_version":           "2",
		"bundle_kind":              "evidence",
		"root":                     "rec-1",
		"checkpoint":               map[string]interface{}{"cose": "AAAA"},
		"completeness":             map[string]interface{}{"payloads_mode": string(evidencebook.PayloadsSelected)},
		"completeness_certificate": map[string]interface{}{"log_id": "deal/test"},
		"verification":             map[string]interface{}{},
		"extensions":               map[string]interface{}{producerKeyExtension: map[string]interface{}{"key_id": "aa"}},
		"records": []interface{}{
			map[string]interface{}{
				"capsule_id": "rec-1",
				"model_attestation": map[string]interface{}{
					"compute_attestation": map[string]interface{}{"agent_input_digest": "bb"},
				},
			},
		},
	}
}

func TestPinnedV1Countersign(t *testing.T) {
	ctx := t.Context()

	// 1. checkWithheldMember matrix (single mutation per case -> 100% deterministic).
	var checkCases []pg3WithheldCheckCase
	runCheck := func(name string, edit func(map[string]interface{})) {
		b := pg3MinimalValidWithheldMap()
		if edit != nil {
			edit(b)
		}
		err := checkWithheldMember(b)
		c := pg3WithheldCheckCase{Name: name, OK: err == nil}
		if err != nil {
			c.Error = err.Error()
		}
		checkCases = append(checkCases, c)
	}

	runCheck("valid_plain", nil)
	runCheck("valid_with_payer_settlement_and_time_marker", func(b map[string]interface{}) {
		recs, _ := b["records"].([]interface{})
		rec, _ := recs[0].(map[string]interface{})
		rec["settlement"] = map[string]interface{}{"leg": "payer_observed"}
		rec["evidence_time_marker"] = map[string]interface{}{"rule": 1}
	})
	runCheck("valid_with_payee_settlement", func(b map[string]interface{}) {
		recs, _ := b["records"].([]interface{})
		rec, _ := recs[0].(map[string]interface{})
		rec["settlement"] = map[string]interface{}{"leg": "payee_observed"}
	})
	runCheck("refuse_extra_top_level_member", func(b map[string]interface{}) {
		b["disclosures"] = []interface{}{}
	})
	runCheck("refuse_missing_verification_member", func(b map[string]interface{}) {
		delete(b, "verification")
	})
	runCheck("refuse_missing_producer_key_extension", func(b map[string]interface{}) {
		b["extensions"] = map[string]interface{}{"other/v1": map[string]interface{}{}}
	})
	runCheck("refuse_extra_extension_beside_producer_key", func(b map[string]interface{}) {
		exts, _ := b["extensions"].(map[string]interface{})
		exts["x-deal-v1"] = map[string]interface{}{}
	})
	runCheck("refuse_checkpoint_witnesses", func(b map[string]interface{}) {
		cp, _ := b["checkpoint"].(map[string]interface{})
		cp["witnesses"] = []interface{}{}
	})
	runCheck("refuse_payloads_mode_all", func(b map[string]interface{}) {
		comp, _ := b["completeness"].(map[string]interface{})
		comp["payloads_mode"] = string(evidencebook.PayloadsAll)
	})
	runCheck("refuse_extra_record_capsule_member", func(b map[string]interface{}) {
		recs, _ := b["records"].([]interface{})
		rec, _ := recs[0].(map[string]interface{})
		rec["agent_input"] = map[string]interface{}{}
	})
	runCheck("refuse_invalid_settlement_leg", func(b map[string]interface{}) {
		recs, _ := b["records"].([]interface{})
		rec, _ := recs[0].(map[string]interface{})
		rec["settlement"] = map[string]interface{}{"leg": "third_party"}
	})
	runCheck("refuse_extra_model_attestation_member", func(b map[string]interface{}) {
		recs, _ := b["records"].([]interface{})
		rec, _ := recs[0].(map[string]interface{})
		ma, _ := rec["model_attestation"].(map[string]interface{})
		ma["extra"] = true
	})
	runCheck("refuse_missing_agent_input_digest", func(b map[string]interface{}) {
		recs, _ := b["records"].([]interface{})
		rec, _ := recs[0].(map[string]interface{})
		ma, _ := rec["model_attestation"].(map[string]interface{})
		ma["compute_attestation"] = map[string]interface{}{"other": "x"}
	})
	appendSecondRecord := func(b map[string]interface{}, second map[string]interface{}) {
		recs, _ := b["records"].([]interface{})
		b["records"] = append(recs, second)
	}
	runCheck("refuse_second_record_extra_capsule_member", func(b map[string]interface{}) {
		appendSecondRecord(b, map[string]interface{}{
			"capsule_id": "rec-2",
			"model_attestation": map[string]interface{}{
				"compute_attestation": map[string]interface{}{"agent_input_digest": "cc"},
			},
			"agent_input": map[string]interface{}{},
		})
	})
	runCheck("refuse_second_record_invalid_settlement_leg", func(b map[string]interface{}) {
		appendSecondRecord(b, map[string]interface{}{
			"capsule_id": "rec-2",
			"model_attestation": map[string]interface{}{
				"compute_attestation": map[string]interface{}{"agent_input_digest": "cc"},
			},
			"settlement": map[string]interface{}{"leg": "third_party"},
		})
	})
	runCheck("refuse_second_record_invalid_model_attestation", func(b map[string]interface{}) {
		appendSecondRecord(b, map[string]interface{}{
			"capsule_id": "rec-2",
			"model_attestation": map[string]interface{}{
				"compute_attestation": map[string]interface{}{"agent_input_digest": "cc"},
				"extra":               true,
			},
		})
	})

	// 2. Real agreed v1 deal -> v1WithheldBundle, withheldForm, v1BundleCheck, v1BookSize, v1StoredCountersign.
	h := pg3MakeAgreedDeal(t, "v1-countersign", false)
	buyer := h.buyer
	s := buyer.session
	d, err := s.v1DealOf(ctx, h.dealID)
	require.NoError(t, err)
	require.NotNil(t, d)

	// Cut checkpoint on buyer's deal book at step 1 (agreement).
	book, err := s.shelf.Open(ctx, d.OwnLogID)
	require.NoError(t, err)
	cp1, err := book.Checkpoint(ctx)
	require.NoError(t, err)
	at1 := dealprofile.Checkpoint{LogID: d.OwnLogID, Root: cp1.Root}

	// Build full book bundle and withheld bundle.
	fullRaw, err := s.v1BookBundle(ctx, d.OwnLogID, at1, map[string]json.RawMessage{"extra/v1": json.RawMessage(`{"drop":true}`)}, pg3Pub(buyer.ownKey))
	require.NoError(t, err)
	withheldRaw, err := s.v1WithheldBundle(ctx, s.p, d.OwnLogID, at1)
	require.NoError(t, err)

	var formCases []pg3WithheldFormCase
	{
		_, sum := pg3RawJCS(t, withheldRaw)
		var top map[string]json.RawMessage
		require.NoError(t, json.Unmarshal(withheldRaw, &top))
		keys := make([]string, 0, len(top))
		for k := range top {
			keys = append(keys, k)
		}
		// Sort keys for deterministic list.
		for i := 0; i < len(keys); i++ {
			for j := i + 1; j < len(keys); j++ {
				if keys[j] < keys[i] {
					keys[i], keys[j] = keys[j], keys[i]
				}
			}
		}
		formCases = append(formCases, pg3WithheldFormCase{
			Name: "v1WithheldBundle_valid", SHA256: sum, Keys: keys,
		})

		// withheldForm directly on fullRaw produces identical canonical bytes.
		wf, wErr := withheldForm(fullRaw)
		require.NoError(t, wErr)
		_, wfSum := pg3RawJCS(t, wf)
		formCases = append(formCases, pg3WithheldFormCase{
			Name: "withheldForm_reduces_full_bundle", SHA256: wfSum,
		})

		// withheldForm refusal: missing producer-key/v1.
		noPKMap, err := cli.DecodeBundleJSON(fullRaw)
		require.NoError(t, err)
		if exts, ok := noPKMap["extensions"].(map[string]interface{}); ok {
			delete(exts, producerKeyExtension)
		}
		noPKRaw, err := json.Marshal(noPKMap)
		require.NoError(t, err)
		_, wErr = withheldForm(noPKRaw)
		k, txt, _ := pg3ErrInfo(wErr)
		formCases = append(formCases, pg3WithheldFormCase{Name: "withheldForm_refuse_no_producer_key", ErrorKind: k, Error: txt})

		// withheldForm refusal: missing completeness.
		noCompMap, err := cli.DecodeBundleJSON(fullRaw)
		require.NoError(t, err)
		delete(noCompMap, "completeness")
		noCompRaw, err := json.Marshal(noCompMap)
		require.NoError(t, err)
		_, wErr = withheldForm(noCompRaw)
		k, txt, _ = pg3ErrInfo(wErr)
		formCases = append(formCases, pg3WithheldFormCase{Name: "withheldForm_refuse_no_completeness", ErrorKind: k, Error: txt})

		// withheldForm refusal: checkpoint carries witnesses.
		witMap, err := cli.DecodeBundleJSON(fullRaw)
		require.NoError(t, err)
		if cpMap, ok := witMap["checkpoint"].(map[string]interface{}); ok {
			cpMap["witnesses"] = []interface{}{}
		}
		witRaw, err := json.Marshal(witMap)
		require.NoError(t, err)
		_, wErr = withheldForm(witRaw)
		k, txt, _ = pg3ErrInfo(wErr)
		formCases = append(formCases, pg3WithheldFormCase{Name: "withheldForm_refuse_checkpoint_witnesses", ErrorKind: k, Error: txt})

		// v1WithheldBundle refusal when session has no signing key.
		noKeySession := *s
		noKeySession.key = nil
		noKeySession.p.Signing = cli.Secret{}
		_, wErr = noKeySession.v1WithheldBundle(ctx, noKeySession.p, d.OwnLogID, at1)
		k, txt, _ = pg3ErrInfo(wErr)
		formCases = append(formCases, pg3WithheldFormCase{Name: "v1WithheldBundle_refuse_no_signing_key", ErrorKind: k, Error: txt})
	}

	// 3. v1BundleCheck (valid + refusals).
	var bundleCheckCases []pg3V1BundleCheckCase
	notThis := func(why string) error {
		return cli.InputError("not this deal's bundle: " + why)
	}
	captureBC := func(name string, raw []byte) {
		b, seq, bErr := s.v1BundleCheck(ctx, raw, d, notThis)
		c := pg3V1BundleCheckCase{Name: name, Seq: seq}
		if bErr != nil {
			c.ErrorKind, c.Error, c.SafeError = pg3ErrInfo(bErr)
		} else {
			c.Root, _ = b["root"].(string)
		}
		bundleCheckCases = append(bundleCheckCases, c)
	}

	captureBC("valid_withheld_bundle_seq_1", withheldRaw)
	captureBC("refuse_not_bundle_json", []byte(`{not json`))

	// Tampered checkpoint fails verifyProducedBundle.
	tamperedMap, err := cli.DecodeBundleJSON(withheldRaw)
	require.NoError(t, err)
	if cpMap, ok := tamperedMap["checkpoint"].(map[string]interface{}); ok {
		cpMap["cose"] = "AAAA"
	}
	tamperedRaw, err := json.Marshal(tamperedMap)
	require.NoError(t, err)
	captureBC("refuse_tampered_does_not_verify", tamperedRaw)

	// Seller's withheld bundle has seller's log_id, not buyer's.
	sd, err := h.seller.session.v1DealOf(ctx, h.dealID)
	require.NoError(t, err)
	sBook, err := h.seller.session.shelf.Open(ctx, sd.OwnLogID)
	require.NoError(t, err)
	sCP, err := sBook.Checkpoint(ctx)
	require.NoError(t, err)
	sellerWithheld, err := h.seller.session.v1WithheldBundle(ctx, h.seller.session.p, sd.OwnLogID, dealprofile.Checkpoint{LogID: sd.OwnLogID, Root: sCP.Root})
	require.NoError(t, err)
	captureBC("refuse_other_party_log_id", sellerWithheld)

	// Forged valid bundle with the SAME log_id on another shelf (checkpoint not held by buyer's book).
	forger := newPG3Party(t, "forger", "v1-countersign-forge", true)
	fBook, err := forger.session.shelf.Open(ctx, d.OwnLogID)
	require.NoError(t, err)
	fRec, err := fBook.Append(ctx, evidencebook.Entry{
		RecordType:    "observation",
		EpistemicType: evidencebook.ObservedEvent,
		SubjectRef:    "forged",
		Payloads:      [][]byte{[]byte("forged")},
	})
	require.NoError(t, err)
	fCP, err := fBook.Checkpoint(ctx)
	require.NoError(t, err)
	fBundle, err := fBook.Bundle(ctx, evidencebook.BundleRequest{
		Root: fRec.RecordID, Payloads: evidencebook.PayloadsAll, At: &fCP,
		DisclosureRecordedElsewhere: true, ProducerKey: pg3Pub(forger.ownKey),
	})
	require.NoError(t, err)
	forgedWithheld, err := withheldForm(fBundle.JSON)
	require.NoError(t, err)
	captureBC("refuse_forged_checkpoint_not_in_book", forgedWithheld)

	// 4. v1BookSize & v1StoredCountersign (none, full 1/1, partial 1/2, corrupt stored bundle).
	// profileCountersignDirectory requires an absolute path or URL.
	absDir, err := filepath.Abs(pg3CountersignDirRel)
	require.NoError(t, err)
	s.p.Countersign.Directory = absDir
	var storedCases []pg3StoredCountersignCase

	captureStored := func(name string) {
		sz, sErr := s.v1BookSize(ctx, d)
		require.NoError(t, sErr)
		grade, gErr := s.v1StoredCountersign(ctx, d)
		c := pg3StoredCountersignCase{Name: name, BookSize: sz}
		if gErr != nil {
			c.ErrorKind, c.Error, c.SafeError = pg3ErrInfo(gErr)
		} else {
			if grade.Directory == absDir {
				grade.Directory = pg3CountersignDirRel
			}
			c.GradeJCS, c.SHA256 = pg3JCS(t, grade)
		}
		storedCases = append(storedCases, c)
	}

	// Empty table -> not_countersigned.
	captureStored("empty_not_countersigned")

	// Insert a deterministically countersigned withheld bundle directly into
	// deal_countersignatures with a fixed stored_at (zero clock read).
	bMap, err := cli.DecodeBundleJSON(withheldRaw)
	require.NoError(t, err)
	digest, err := aacbundle.BundleDigest(bMap)
	require.NoError(t, err)
	csKey := pg3Ed25519Key("countersigner-1")
	entry := pg3SignCountersignEntry(t, csKey, "countersign.example", digest, []cli.CountersignCheck{{Name: "range", Result: "established"}})
	require.NoError(t, cli.AttachCountersignatures(bMap, []cli.CountersignatureEntry{entry}))
	signedRaw, err := json.Marshal(bMap)
	require.NoError(t, err)
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO deal_countersignatures (deal_id, bundle_digest, bundle, stored_at) VALUES (?,?,?,?)`,
		d.DealID, digest, signedRaw, "2026-11-01T10:00:00Z",
	)
	require.NoError(t, err)

	captureStored("countersigned_covers_1_of_1")

	// Seal a 2nd record (statement) in buyer's deal book -> countersignature now covers 1 of 2!
	buyer.now = buyer.now.Add(5 * time.Minute)
	_, err = s.store.Statement(ctx, d.DealID, dealapi.StatementIn{
		Statements: []xdealv1.StatementItem{{Row: "paid_as_agreed", Value: xdealv1.ValueMet}},
	})
	require.NoError(t, err)
	captureStored("countersigned_covers_1_of_2_partial")

	// Cut checkpoint at seq 2 -> v1BundleCheck must return Seq == 2 (kills returning 1 for every record),
	// and storing its countersignature covers 2 of 2!
	cp2, err := book.Checkpoint(ctx)
	require.NoError(t, err)
	at2 := dealprofile.Checkpoint{LogID: d.OwnLogID, Root: cp2.Root}
	withheldRaw2, err := s.v1WithheldBundle(ctx, s.p, d.OwnLogID, at2)
	require.NoError(t, err)
	captureBC("valid_withheld_bundle_seq_2", withheldRaw2)

	bMap2, err := cli.DecodeBundleJSON(withheldRaw2)
	require.NoError(t, err)
	digest2, err := aacbundle.BundleDigest(bMap2)
	require.NoError(t, err)
	entry2 := pg3SignCountersignEntry(t, csKey, "countersign.example", digest2, []cli.CountersignCheck{{Name: "range", Result: "established"}})
	require.NoError(t, cli.AttachCountersignatures(bMap2, []cli.CountersignatureEntry{entry2}))
	signedRaw2, err := json.Marshal(bMap2)
	require.NoError(t, err)
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO deal_countersignatures (deal_id, bundle_digest, bundle, stored_at) VALUES (?,?,?,?)`,
		d.DealID, digest2, signedRaw2, "2026-11-01T10:05:00Z",
	)
	require.NoError(t, err)
	captureStored("countersigned_covers_2_of_2_full")

	// Replace stored bundles with a tampered copy that still carries countersignatures -> unchecked/bundle_does_not_check.
	tamperedSignedMap, err := cli.DecodeBundleJSON(signedRaw)
	require.NoError(t, err)
	if cpMap, ok := tamperedSignedMap["checkpoint"].(map[string]interface{}); ok {
		cpMap["cose"] = "AAAA"
	}
	tamperedSignedRaw, err := json.Marshal(tamperedSignedMap)
	require.NoError(t, err)
	_, err = s.db.ExecContext(ctx,
		`DELETE FROM deal_countersignatures WHERE deal_id=?`,
		d.DealID,
	)
	require.NoError(t, err)
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO deal_countersignatures (deal_id, bundle_digest, bundle, stored_at) VALUES (?,?,?,?)`,
		d.DealID, digest, tamperedSignedRaw, "2026-11-01T10:00:00Z",
	)
	require.NoError(t, err)
	captureStored("tampered_stored_bundle_unchecked")

	// 5. writeV1Withheld writes the withheld bundle file through the share gate.
	var writeCase pg3WriteWithheldCase
	{
		outPath := filepath.Join(buyer.dir, "written-withheld.json")
		c := &cobra.Command{}
		var buf, errBuf bytes.Buffer
		c.SetOut(&buf)
		c.SetErr(&errBuf)
		c.SetContext(ctx)
		c.Flags().Bool("json", true, "")
		snap := xdealv1.ReportSnapshot{
			Report: xdealv1.Report{DealCheckpoint: at1},
		}
		res := map[string]any{"deal_id": d.DealID}
		wErr := s.writeV1Withheld(c, d.DealID, d, snap, outPath, res)
		writeCase.Name = "write_v1_withheld_passes_share_gate"
		if wErr != nil {
			writeCase.ErrorKind, writeCase.Error, _ = pg3ErrInfo(wErr)
		} else {
			jcs, _ := pg3RawJCS(t, buf.Bytes())
			writeCase.OutputJCS = strings.ReplaceAll(jcs, buyer.dir, "<tmp>")
			fileBytes, rErr := os.ReadFile(outPath)
			require.NoError(t, rErr)
			_, writeCase.FileSHA256 = pg3RawJCS(t, fileBytes)
		}
	}

	// 6. runV1Countersign via `deal countersign` CLI with isolated XDG_CONFIG_HOME.
	var cliCases []pg3CountersignBundleCase
	{
		_, err = s.db.ExecContext(ctx, `DELETE FROM deal_countersignatures WHERE deal_id=?`, d.DealID)
		require.NoError(t, err)
		cliBundlePath := filepath.Join(buyer.dir, "cli-v1-withheld-seq2.json")
		require.NoError(t, os.WriteFile(cliBundlePath, withheldRaw2, 0o600))
		cliEntryPath := filepath.Join(buyer.dir, "cli-v1-entry2.json")
		entry2Raw, mErr := json.Marshal(entry2)
		require.NoError(t, mErr)
		require.NoError(t, os.WriteFile(cliEntryPath, entry2Raw, 0o600))

		readV1Stored := func() (int, string, string) {
			db, _, dbErr := cli.SqliteConnection(buyer.session.p)
			require.NoError(t, dbErr)
			defer func() { require.NoError(t, db.Close()) }()
			rows, qErr := db.QueryContext(ctx,
				`SELECT bundle_digest, bundle, stored_at FROM deal_countersignatures WHERE deal_id=? ORDER BY bundle_digest`,
				d.DealID,
			)
			require.NoError(t, qErr)
			defer func() { require.NoError(t, rows.Close()) }()
			var count int
			var dig string
			var bBytes []byte
			for rows.Next() {
				var rd, storedAt string
				var rb []byte
				require.NoError(t, rows.Scan(&rd, &rb, &storedAt))
				_, tErr := time.Parse(time.RFC3339, storedAt)
				require.NoError(t, tErr)
				count++
				dig, bBytes = rd, rb
			}
			require.NoError(t, rows.Err())
			if count == 0 {
				return 0, "", ""
			}
			_, sum := pg3RawJCS(t, bBytes)
			return count, dig, sum
		}

		// Profile with no directory and no --directory flag -> errNoCountersignDirectory.
		buyer.session.p.Countersign.Directory = ""
		{
			_, _, cErr := pg3RunCLI(t, buyer, "countersign", "--deal", d.DealID, "--bundle", cliBundlePath)
			row := pg3CountersignBundleCase{Name: "cli_v1_refuse_no_directory"}
			row.ErrorKind, row.Error, _ = pg3ErrInfo(cErr)
			row.StoredCount, row.StoredDigest, row.StoredBundleSHA256 = readV1Stored()
			cliCases = append(cliCases, row)
		}

		// Attach + verify + store seq-2 withheld bundle through runV1Countersign.
		{
			stdout, _, cErr := pg3RunCLI(t, buyer, "countersign", "--deal", d.DealID, "--bundle", cliBundlePath, "--entry", cliEntryPath, "--directory", absDir)
			require.NoError(t, cErr)
			jcs, _ := pg3RawJCS(t, []byte(stdout))
			jcs = pg3NormPath(jcs, buyer.dir)
			jcs = strings.ReplaceAll(jcs, absDir, pg3CountersignDirRel)
			diskBytes, rdErr := os.ReadFile(cliBundlePath)
			require.NoError(t, rdErr)
			_, fileSum := pg3RawJCS(t, diskBytes)
			sc, sd, sb := readV1Stored()
			cliCases = append(cliCases, pg3CountersignBundleCase{
				Name:               "cli_v1_attach_verify_and_store_seq_2",
				OutputJCS:          jcs,
				FileSHA256:         fileSum,
				StoredCount:        sc,
				StoredDigest:       sd,
				StoredBundleSHA256: sb,
			})
		}
	}

	suite := pg3V1CountersignSuite{
		Target:              "deal/go/internal/deal/deal_v1_countersign.go",
		CheckWithheldMember: checkCases,
		WithheldForm:        formCases,
		WriteV1Withheld:     writeCase,
		V1BundleCheck:       bundleCheckCases,
		V1StoredCountersign: storedCases,
		CLICases:            cliCases,
	}
	pg3Compare(t, "v1_countersign.json", pg3Marshal(t, suite))
}
