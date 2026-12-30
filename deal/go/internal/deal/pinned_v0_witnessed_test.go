// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/cryptotest"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/checkpointed-local-log/go/checkpoint"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Group 7 (3/5): pinned-bytes tests for deal_v0_witnessed.go, targeting the
// paths not fixed by existing tests (audit survivors VW01-VW19).
// Zero wall-clock or random dependency: all bytes are 100% deterministic.

type pg7V0WitnessedFixture struct {
	CadenceExtension []pg7CadenceExtCase      `json:"cadence_extension"`
	ReadVerifyProof  []pg7ReadVerifyProofCase `json:"read_verify_proof"`
	V0Witnessed      []pg7V0WitnessedCase     `json:"v0_witnessed"`
	ChainProofOf     []pg7V0ChainProofOfCase  `json:"chain_proof_of"`
	CheckpointCLI    []pg7V0CheckpointCLICase `json:"checkpoint_cli"`
	PageWitnessOf    []pg7V0PageWitnessOfCase `json:"page_witness_of"`
}

type pg7CadenceExtCase struct {
	Name    string `json:"name"`
	ExtName string `json:"ext_name,omitempty"`
	OK      bool   `json:"ok"`
	JCS     string `json:"jcs,omitempty"`
}

type pg7ReadVerifyProofCase struct {
	Name    string       `json:"name"`
	HasV1   bool         `json:"has_v1,omitempty"`
	HasV0   bool         `json:"has_v0,omitempty"`
	V0Kind  string       `json:"v0_kind,omitempty"`
	V0JCS   string       `json:"v0_jcs,omitempty"`
	V1LogID string       `json:"v1_log_id,omitempty"`
	Err     pg7ErrRecord `json:"err,omitempty"`
}

type pg7V0WitnessedCase struct {
	Name   string `json:"name"`
	JCS    string `json:"jcs"`
	Digest string `json:"digest"`
}

type pg7V0ChainProofOfCase struct {
	Name   string       `json:"name"`
	OK     bool         `json:"ok"`
	JCS    string       `json:"jcs,omitempty"`
	Digest string       `json:"digest,omitempty"`
	Err    pg7ErrRecord `json:"err,omitempty"`
}

type pg7V0CheckpointCLICase struct {
	Name          string       `json:"name"`
	StdoutJCS     string       `json:"stdout_jcs,omitempty"`
	Stderr        string       `json:"stderr,omitempty"`
	ProofJCS      string       `json:"proof_jcs,omitempty"`
	ProofDigest   string       `json:"proof_digest,omitempty"`
	FileUnchanged bool         `json:"file_unchanged,omitempty"`
	Err           pg7ErrRecord `json:"err,omitempty"`
}

type pg7V0PageWitnessOfCase struct {
	Name      string       `json:"name"`
	HasResult bool         `json:"has_result"`
	DirNorm   string       `json:"dir_norm,omitempty"`
	ProofJCS  string       `json:"proof_jcs,omitempty"`
	Err       pg7ErrRecord `json:"err,omitempty"`
}

func TestPinnedV0Witnessed(t *testing.T) {
	cryptotest.SetGlobalRandom(t, 7300)
	ctx := t.Context()
	tmpDir := t.TempDir()
	var out pg7V0WitnessedFixture

	// 1. cadenceExtensionEntry (closes VW01).
	for _, tc := range []struct {
		name  string
		input string
	}{
		{"witnessed_renames_cadence_to_parent", `{"state":"witnessed","extent":"all","cadence":{"checkpoint":{"cose":"AAAA"}},"leaf":{"size":1}}`},
		{"scheduled_with_cadence_object_rejected", `{"state":"scheduled","cadence":{"checkpoint":{"cose":"AAAA"}}}`},
		{"pending_with_cadence_object_rejected", `{"state":"pending","cadence":{"checkpoint":{"cose":"AAAA"}}}`},
		{"unverified_with_cadence_object_rejected", `{"state":"unverified","cadence":{"checkpoint":{"cose":"AAAA"}}}`},
		{"not_configured_rejected", `{"state":"not_configured"}`},
		{"witnessed_without_cadence_object_rejected", `{"state":"witnessed","extent":"all"}`},
	} {
		var m map[string]any
		pg7UnmarshalStrict(t, []byte(tc.input), &m)
		extName, block, gotOK := cadenceExtensionEntry(m)
		rec := pg7CadenceExtCase{Name: tc.name, ExtName: extName, OK: gotOK}
		if gotOK {
			rec.JCS, _ = pg7JCS(t, block)
		}
		out.CadenceExtension = append(out.CadenceExtension, rec)
	}

	// Build a deterministic witnessed v0 deal (all extent & part extent after step 2).
	party := newPG7V0Party(t, "pg7-v0w", true)
	events1 := party.openV0Deal(pg7DealID)
	iat1 := pg7BaseTime.Add(65 * time.Minute)
	party.tickAndDeliver(time.Hour, party.witnessKey, iat1, true, true)

	keepRaw1 := party.buildKeepBundle(pg7DealID, events1)
	var keepMap1 map[string]any
	pg7UnmarshalStrict(t, keepRaw1, &keepMap1)

	sharedRaw1 := party.buildSharedBundle(pg7DealID, events1, dealprofile.AudienceCounterparty)
	var sharedMap1 map[string]any
	pg7UnmarshalStrict(t, sharedRaw1, &sharedMap1)

	proofAll, okAll, err := party.session.v0ChainProofOf(ctx, pg7DealID, keepMap1)
	require.NoError(t, err)
	require.True(t, okAll)
	proofAllJCS, proofAllDig := pg7JCS(t, proofAll)

	// Seal step 2 without a second tick -> keep copy 2 has extent "part".
	party.now = party.now.Add(10 * time.Minute)
	se2 := party.sealV0Step(pg7DealID, events1, dealEvent{
		Kind:    "message",
		Message: &dealMessage{From: "counterparty", Channel: "web", Text: "Dispatched"},
	}, false)
	events2 := append(events1, se2)
	keepRaw2 := party.buildKeepBundle(pg7DealID, events2)
	var keepMap2 map[string]any
	pg7UnmarshalStrict(t, keepRaw2, &keepMap2)
	proofPart, okPart, err := party.session.v0ChainProofOf(ctx, pg7DealID, keepMap2)
	require.NoError(t, err)
	require.True(t, okPart)

	// Also build an unwitnessed deal on a separate witness-configured party.
	unwitParty := newPG7V0Party(t, "pg7-v0w-unwit", true)
	unwitEvents := unwitParty.openV0Deal(pg7DealID)
	unwitKeepRaw := unwitParty.buildKeepBundle(pg7DealID, unwitEvents)
	var unwitKeepMap map[string]any
	pg7UnmarshalStrict(t, unwitKeepRaw, &unwitKeepMap)

	// 2. readVerifyProof (closes VW02, VW03 + v0/v1 dispatch).
	{
		// Valid v0 proof file.
		v0File := filepath.Join(tmpDir, "v0.proof.json")
		v0Bytes, mErr := json.Marshal(proofAll)
		require.NoError(t, mErr)
		require.NoError(t, os.WriteFile(v0File, v0Bytes, 0o600))
		p1, p0, rErr := readVerifyProof(v0File)
		require.NoError(t, rErr)
		require.Nil(t, p1)
		require.NotNil(t, p0)
		jcs, _ := pg7JCS(t, p0)
		out.ReadVerifyProof = append(out.ReadVerifyProof, pg7ReadVerifyProofCase{
			Name: "valid_v0_chain_proof", HasV0: true, V0Kind: p0.Kind, V0JCS: jcs,
		})

		// Valid v1 entryProof fallback.
		v1File := filepath.Join(tmpDir, "v1.proof.json")
		v1Doc := entryProof{
			StampProof: &evidencebook.StampProof{
				Fact: []byte(`{"book":"` + dealLogID(pg7DealID) + `"}`),
			},
		}
		v1Bytes, mErr := json.Marshal(v1Doc)
		require.NoError(t, mErr)
		require.NoError(t, os.WriteFile(v1File, v1Bytes, 0o600))
		p1, p0, rErr = readVerifyProof(v1File)
		require.NoError(t, rErr)
		require.NotNil(t, p1)
		require.Nil(t, p0)
		out.ReadVerifyProof = append(out.ReadVerifyProof, pg7ReadVerifyProofCase{
			Name: "valid_v1_stamp_proof_fallback", HasV1: true, V1LogID: string(p1.StampProof.Fact),
		})

		// Refusal: unreadable file.
		missingProof := filepath.Join(tmpDir, "missing.proof.json")
		_, _, rErr = readVerifyProof(missingProof)
		require.Error(t, rErr)
		out.ReadVerifyProof = append(out.ReadVerifyProof, pg7ReadVerifyProofCase{
			Name: "refuse_unreadable_file", Err: pg7ErrOf(rErr, tmpDir),
		})

		// Refusal: v0 kind with nil parent_log_witness.
		nilChainFile := filepath.Join(tmpDir, "nil-chain.proof.json")
		require.NoError(t, os.WriteFile(nilChainFile, []byte(`{"kind":"`+v0ChainProofKind+`"}`), 0o600))
		_, _, rErr = readVerifyProof(nilChainFile)
		require.Error(t, rErr)
		out.ReadVerifyProof = append(out.ReadVerifyProof, pg7ReadVerifyProofCase{
			Name: "refuse_v0_nil_chain", Err: pg7ErrOf(rErr, tmpDir),
		})

		// Refusal: invalid JSON / neither v0 nor v1 proof.
		notProofFile := filepath.Join(tmpDir, "not-a-proof.json")
		require.NoError(t, os.WriteFile(notProofFile, []byte(`{"hello":"world"}`), 0o600))
		_, _, rErr = readVerifyProof(notProofFile)
		require.Error(t, rErr)
		out.ReadVerifyProof = append(out.ReadVerifyProof, pg7ReadVerifyProofCase{
			Name: "refuse_not_a_proof_file", Err: pg7ErrOf(rErr, tmpDir),
		})
	}

	// 3. v0Witnessed: every branch & exact reason text (closes VW04-VW12).
	{
		cp1Obj, ok := keepMap1["checkpoint"].(map[string]any)
		require.True(t, ok)
		cose1, ok := cp1Obj["cose"].(string)
		require.True(t, ok)
		dealStmt1, err := base64.RawURLEncoding.DecodeString(cose1)
		require.NoError(t, err)

		cp2Obj, ok := keepMap2["checkpoint"].(map[string]any)
		require.True(t, ok)
		cose2, ok := cp2Obj["cose"].(string)
		require.True(t, ok)
		dealStmt2, err := base64.RawURLEncoding.DecodeString(cose2)
		require.NoError(t, err)

		key2 := pg7Key("pg7-v0w-witness-2")
		indepA := pg7Hex32("indep-a")
		indepB := pg7Hex32("indep-b")
		_, dir, wrows := pg7WriteDirectory(t, tmpDir, "dir-main.json",
			pg7WitnessRowSpec{
				Name:          "Primary Witness",
				Endpoint:      pg7WitnessURL,
				KeyIDs:        []string{pg7PubHex(party.witnessKey)},
				IndependentOf: []string{indepA},
				OwnWitness:    true,
			},
			pg7WitnessRowSpec{
				Name:          "Secondary Witness",
				Endpoint:      pg7WitnessURL2,
				KeyIDs:        []string{pg7PubHex(key2)},
				IndependentOf: []string{indepB},
			},
		)

		recordW := func(name string, got any) {
			jcs, dig := pg7JCS(t, got)
			out.V0Witnessed = append(out.V0Witnessed, pg7V0WitnessedCase{Name: name, JCS: jcs, Digest: dig})
		}

		// VW04: nil directory.
		recordW("withheld_nil_directory", v0Witnessed(keepMap1, proofAll, dealStmt1, nil, witnessRows{}))
		// VW05: nil dealStatement.
		recordW("withheld_nil_deal_statement", v0Witnessed(keepMap1, proofAll, nil, &dir, wrows))
		// VW06: chain not of this copy's checkpoint (proofAll against step 2's statement).
		recordW("failed_chain_not_of_copy", v0Witnessed(keepMap2, proofAll, dealStmt2, &dir, wrows))
		// VW07: extent "part" (proofPart against step 2's statement).
		recordW("withheld_extent_part", v0Witnessed(keepMap2, proofPart, dealStmt2, &dir, wrows))

		parentObj, ok := proofAll.Chain["parent"].(map[string]any)
		require.True(t, ok)
		wList, ok := parentObj["witnesses"].([]any)
		require.True(t, ok)
		require.Len(t, wList, 1)
		origW, ok := wList[0].(map[string]any)
		require.True(t, ok)
		entryHex, ok := origW["entry_hash"].(string)
		require.True(t, ok)
		entryBytes, err := hex.DecodeString(entryHex)
		require.NoError(t, err)
		parentCP, ok := parentObj["checkpoint"].(map[string]any)
		require.True(t, ok)
		parentCose, ok := parentCP["cose"].(string)
		require.True(t, ok)
		parentStmt, err := base64.RawURLEncoding.DecodeString(parentCose)
		require.NoError(t, err)
		_, parseErr := checkpoint.ParseRecord(parentStmt)
		require.NoError(t, parseErr)

		type pg7WitnessEntry struct {
			TSURL      string      `json:"ts_url"`
			EntryHash  string      `json:"entry_hash"`
			ReceiptB64 string      `json:"receipt_b64"`
			LeafIndex  string      `json:"leaf_index"`
			TreeSize   json.Number `json:"tree_size"`
		}
		makeEntry := func(url string, receiptB64 string) pg7WitnessEntry {
			return pg7WitnessEntry{
				TSURL:      url,
				EntryHash:  entryHex,
				ReceiptB64: receiptB64,
				LeafIndex:  "0",
				TreeSize:   json.Number("1"),
			}
		}
		cloneProofWithWitnesses := func(entries []pg7WitnessEntry, includeOrig bool) *v0ChainProof {
			raw, mErr := json.Marshal(proofAll)
			require.NoError(t, mErr)
			var cp v0ChainProof
			dec := json.NewDecoder(bytes.NewReader(raw))
			dec.UseNumber()
			require.NoError(t, dec.Decode(&cp))
			parent, pOK := cp.Chain["parent"].(map[string]any)
			require.True(t, pOK)
			list := make([]any, 0, len(entries)+1)
			if includeOrig {
				list = append(list, origW)
			}
			for _, e := range entries {
				eraw, emErr := json.Marshal(e)
				require.NoError(t, emErr)
				var em map[string]any
				pg7UnmarshalStrict(t, eraw, &em)
				list = append(list, em)
			}
			parent["witnesses"] = list
			return &cp
		}

		// VW09: malformed receipt alone -> failed ("a witness receipt is malformed").
		recordW("failed_malformed_receipt", v0Witnessed(keepMap1, cloneProofWithWitnesses([]pg7WitnessEntry{
			makeEntry(pg7WitnessURL, "not-valid-base64!!!"),
		}, false), dealStmt1, &dir, wrows))

		// VW10: empty witnesses -> withheld ("no witness receipt is held for this checkpoint yet").
		recordW("withheld_empty_witnesses", v0Witnessed(keepMap1, cloneProofWithWitnesses(nil, false), dealStmt1, &dir, wrows))

		// Verified single receipt (primary witness with own_witness=true).
		recordW("verified_primary_own_witness", v0Witnessed(keepMap1, proofAll, dealStmt1, &dir, wrows))

		// Verified earliest of two witnesses (secondary at iat1-4m beats primary at iat1).
		r2Earlier := pg7MintReceipt(t, entryBytes, key2, iat1.Add(-4*time.Minute), parentStmt, false)
		recordW("verified_earliest_secondary", v0Witnessed(keepMap1, cloneProofWithWitnesses([]pg7WitnessEntry{
			makeEntry(pg7WitnessURL2, base64.StdEncoding.EncodeToString(r2Earlier)),
		}, true), dealStmt1, &dir, wrows))

		// VW11: bad receipt (decodes as base64, fails verification) -> failed + primary row.
		recordW("failed_bad_receipt_with_row", v0Witnessed(keepMap1, cloneProofWithWitnesses([]pg7WitnessEntry{
			makeEntry(pg7WitnessURL, strings.Repeat("A", 40)),
		}, false), dealStmt1, &dir, wrows))

		// VW12a: verified receipt with no iat -> withheld ("no receipt verifies under the witness directory") + row.
		rNoTime := pg7MintReceipt(t, entryBytes, party.witnessKey, time.Time{}, parentStmt, false)
		recordW("withheld_verified_without_time", v0Witnessed(keepMap1, cloneProofWithWitnesses([]pg7WitnessEntry{
			makeEntry(pg7WitnessURL, base64.StdEncoding.EncodeToString(rNoTime)),
		}, false), dealStmt1, &dir, wrows))

		// VW12b: unlisted witness URL -> withheld without row metadata.
		recordW("withheld_unlisted_witness", v0Witnessed(keepMap1, cloneProofWithWitnesses([]pg7WitnessEntry{
			makeEntry(pg7UnlistedURL, base64.StdEncoding.EncodeToString(r2Earlier)),
		}, false), dealStmt1, &dir, wrows))

		// Note: deal_v0_witnessed.go:121 (`evidencebook.ParseSignedCheckpoint(statement)` error)
		// is unreachable through v0Witnessed because cadenceChainChecked already parsed
		// statement with cli.SignedCheckpoint(statement) and returned a finding on error.
	}

	// 4. v0ChainProofOf (closes VW13).
	{
		out.ChainProofOf = append(out.ChainProofOf, pg7V0ChainProofOfCase{
			Name: "witnessed_all_ok", OK: okAll, JCS: proofAllJCS, Digest: proofAllDig,
		})

		_, gotOK, rErr := unwitParty.session.v0ChainProofOf(ctx, pg7DealID, unwitKeepMap)
		require.NoError(t, rErr)
		out.ChainProofOf = append(out.ChainProofOf, pg7V0ChainProofOfCase{
			Name: "unwitnessed_returns_false", OK: gotOK,
		})

		noCP := map[string]any{"bundle_kind": "evidence-bundle/v2"}
		_, gotOK, rErr = party.session.v0ChainProofOf(ctx, pg7DealID, noCP)
		require.Error(t, rErr)
		out.ChainProofOf = append(out.ChainProofOf, pg7V0ChainProofOfCase{
			Name: "refuse_missing_checkpoint_cose", OK: gotOK, Err: pg7ErrOf(rErr, ""),
		})

		badCP := map[string]any{"checkpoint": map[string]any{"cose": "%%%not-base64%%%"}}
		_, gotOK, rErr = party.session.v0ChainProofOf(ctx, pg7DealID, badCP)
		require.Error(t, rErr)
		out.ChainProofOf = append(out.ChainProofOf, pg7V0ChainProofOfCase{
			Name: "refuse_invalid_base64_cose", OK: gotOK, Err: pg7ErrOf(rErr, ""),
		})
	}

	// 5. v0PageWitnessOf (closes VW17, VW18, VW19 + shared refusal + valid keep).
	{
		dirPath, _, _ := pg7WriteDirectory(t, tmpDir, "page-dir.json", pg7WitnessRowSpec{
			Name:     "Primary Witness",
			Endpoint: pg7WitnessURL,
			KeyIDs:   []string{pg7PubHex(party.witnessKey)},
		})

		// Success: keep copy + valid dir + witnessed chain.
		pw, err := party.session.v0PageWitnessOf(ctx, pg7DealID, keepMap1, dirPath)
		require.NoError(t, err)
		require.NotNil(t, pw)
		pwJCS, _ := pg7JCS(t, pw.proof)
		out.PageWitnessOf = append(out.PageWitnessOf, pg7V0PageWitnessOfCase{
			Name: "keep_with_witnessed_chain", HasResult: true, DirNorm: pg7NormPath(pw.directory, tmpDir), ProofJCS: pwJCS,
		})

		// VW19: keep copy + valid dir + NO witnessed chain yet -> (nil, nil).
		pwNone, err := unwitParty.session.v0PageWitnessOf(ctx, pg7DealID, unwitKeepMap, dirPath)
		require.NoError(t, err)
		out.PageWitnessOf = append(out.PageWitnessOf, pg7V0PageWitnessOfCase{
			Name: "keep_without_chain_returns_nil", HasResult: pwNone != nil,
		})

		// Refusal: shared copy (counterparty).
		_, err = party.session.v0PageWitnessOf(ctx, pg7DealID, sharedMap1, dirPath)
		require.Error(t, err)
		out.PageWitnessOf = append(out.PageWitnessOf, pg7V0PageWitnessOfCase{
			Name: "refuse_shared_copy", Err: pg7ErrOf(err, tmpDir),
		})

		// VW17: unreadable --witness-directory.
		missingDir := filepath.Join(tmpDir, "missing-dir.json")
		_, err = party.session.v0PageWitnessOf(ctx, pg7DealID, keepMap1, missingDir)
		require.Error(t, err)
		out.PageWitnessOf = append(out.PageWitnessOf, pg7V0PageWitnessOfCase{
			Name: "refuse_unreadable_directory", Err: pg7ErrOf(err, tmpDir),
		})

		// VW18: invalid --witness-directory JSON.
		badDir := filepath.Join(tmpDir, "bad-dir.json")
		require.NoError(t, os.WriteFile(badDir, []byte(`{not-valid-directory-json`), 0o600))
		_, err = party.session.v0PageWitnessOf(ctx, pg7DealID, keepMap1, badDir)
		require.Error(t, err)
		out.PageWitnessOf = append(out.PageWitnessOf, pg7V0PageWitnessOfCase{
			Name: "refuse_invalid_directory", Err: pg7ErrOf(err, tmpDir),
		})
	}

	// 6. CLI `deal checkpoint proof` (v0CheckpointProof, closes VW14, VW15, VW16).
	{
		copy1File := filepath.Join(party.dir, "copy1.json")
		require.NoError(t, os.WriteFile(copy1File, keepRaw1, 0o600))
		copy2File := filepath.Join(party.dir, "copy2.json")
		require.NoError(t, os.WriteFile(copy2File, keepRaw2, 0o600))

		// Success A: full extent ("all", no note) through real CLI with XDG_CONFIG_HOME.
		proofOut1 := filepath.Join(party.dir, "out-all.proof.json")
		stdout, stderr, cliErr := party.runCLI("checkpoint", "proof", "--deal", pg7DealID, "--copy", copy1File, "--out", proofOut1)
		require.NoError(t, cliErr, stdout+stderr)
		outJCS, _ := pg7RawJCS(t, []byte(pg7NormPath(stdout, party.dir)))
		wrote1, rErr := os.ReadFile(proofOut1)
		require.NoError(t, rErr)
		pJCS, pDig := pg7RawJCS(t, wrote1)
		out.CheckpointCLI = append(out.CheckpointCLI, pg7V0CheckpointCLICase{
			Name: "cli_extent_all", StdoutJCS: outJCS, Stderr: pg7NormPath(stderr, party.dir), ProofJCS: pJCS, ProofDigest: pDig,
		})

		// Success B: part extent ("part" + exact note) through real CLI.
		proofOut2 := filepath.Join(party.dir, "out-part.proof.json")
		party.reopen()
		stdout, stderr, cliErr = party.runCLI("checkpoint", "proof", "--deal", pg7DealID, "--copy", copy2File, "--out", proofOut2)
		require.NoError(t, cliErr, stdout+stderr)
		outJCS2, _ := pg7RawJCS(t, []byte(pg7NormPath(stdout, party.dir)))
		wrote2, rErr := os.ReadFile(proofOut2)
		require.NoError(t, rErr)
		pJCS2, pDig2 := pg7RawJCS(t, wrote2)
		out.CheckpointCLI = append(out.CheckpointCLI, pg7V0CheckpointCLICase{
			Name: "cli_extent_part_with_note", StdoutJCS: outJCS2, Stderr: pg7NormPath(stderr, party.dir), ProofJCS: pJCS2, ProofDigest: pDig2,
		})

		// Refusal: existing non-proof --out file is refused and left unchanged.
		existingNonProof := filepath.Join(party.dir, "existing.txt")
		sentinel := []byte("not-a-proof-file-do-not-overwrite\n")
		require.NoError(t, os.WriteFile(existingNonProof, sentinel, 0o600))
		party.reopen()
		_, stderr, cliErr = party.runCLI("checkpoint", "proof", "--deal", pg7DealID, "--copy", copy1File, "--out", existingNonProof)
		require.Error(t, cliErr)
		gotExisting, rErr := os.ReadFile(existingNonProof)
		require.NoError(t, rErr)
		out.CheckpointCLI = append(out.CheckpointCLI, pg7V0CheckpointCLICase{
			Name:          "cli_refuse_existing_non_proof_file",
			Stderr:        pg7NormPath(stderr, party.dir),
			FileUnchanged: bytes.Equal(sentinel, gotExisting),
			Err:           pg7ErrOf(cliErr, party.dir),
		})

		// Refusal: copy belongs to another deal.
		party.reopen()
		party.openV0Deal(pg7OtherDealID)
		otherOut := filepath.Join(party.dir, "wrong-deal.proof.json")
		_, stderr, cliErr = party.runCLI("checkpoint", "proof", "--deal", pg7OtherDealID, "--copy", copy1File, "--out", otherOut)
		require.Error(t, cliErr)
		assert.NoFileExists(t, otherOut)
		out.CheckpointCLI = append(out.CheckpointCLI, pg7V0CheckpointCLICase{
			Name: "cli_refuse_wrong_deal_copy", Stderr: pg7NormPath(stderr, party.dir), Err: pg7ErrOf(cliErr, party.dir),
		})

		// VW14: refusal when no witnessed cadence chain is held yet (fresh deal with nothing ticked).
		unwitCopyFile := filepath.Join(unwitParty.dir, "unwit-copy.json")
		require.NoError(t, os.WriteFile(unwitCopyFile, unwitKeepRaw, 0o600))
		unwitOut := filepath.Join(unwitParty.dir, "unwit.proof.json")
		_, stderr, cliErr = unwitParty.runCLI("checkpoint", "proof", "--deal", pg7DealID, "--copy", unwitCopyFile, "--out", unwitOut)
		require.Error(t, cliErr)
		assert.NoFileExists(t, unwitOut)
		out.CheckpointCLI = append(out.CheckpointCLI, pg7V0CheckpointCLICase{
			Name: "cli_refuse_no_witnessed_chain_yet", Stderr: pg7NormPath(stderr, unwitParty.dir), Err: pg7ErrOf(cliErr, unwitParty.dir),
		})
	}

	pg7Compare(t, "v0_witnessed.json", pg7Marshal(t, out))
}
