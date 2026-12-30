// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/checkpointed-local-log/go/checkpoint"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Fixed-byte characterization tests for deal_node_bundle.go
// (actionstate#4054 Group 6, sub-group 4).
//
// Expected bytes under testdata/pinned/group6/node_bundle.json come from
// `git archive deal/go/v0.51.0` via PINNED_GROUP6_OUT.

type pg6NodeCheckpointCase struct {
	StdoutJCS    string        `json:"stdout_jcs,omitempty"`
	StatementSHA string        `json:"statement_sha256,omitempty"`
	SameIDRepeat bool          `json:"same_id_repeat,omitempty"`
	GrewNewID    bool          `json:"grew_new_id,omitempty"`
	DBUnchanged  bool          `json:"db_unchanged,omitempty"`
	Err          *pg6ReportErr `json:"err,omitempty"`
}

type pg6NodeBundleCase struct {
	StdoutJCS           string        `json:"stdout_jcs,omitempty"`
	BundleJCS           string        `json:"bundle_jcs,omitempty"`
	BundleDigest        string        `json:"bundle_digest,omitempty"`
	PayloadContents     []string      `json:"payload_contents,omitempty"`
	DisclosureRecType   string        `json:"disclosure_record_type,omitempty"`
	DisclosureRecSeq    uint64        `json:"disclosure_record_seq,omitempty"`
	DisclosureStatement string        `json:"disclosure_statement_jcs,omitempty"`
	HasCadenceChain     bool          `json:"has_cadence_chain,omitempty"`
	DBUnchanged         bool          `json:"db_unchanged,omitempty"`
	Err                 *pg6ReportErr `json:"err,omitempty"`
}

type pg6NodeBundleFixture struct {
	OpenExistingBook map[string]pg6ReportJSONResult   `json:"open_existing_node_book"`
	ListCheckpoints  map[string]pg6ReportJSONResult   `json:"list_node_checkpoints"`
	CLICheckpoint    map[string]pg6NodeCheckpointCase `json:"cli_node_checkpoint"`
	CLIBundle        map[string]pg6NodeBundleCase     `json:"cli_node_bundle"`
}

func pg6NodeListOutput(t *testing.T, p *pg3Party, bookName string) map[string]any {
	t.Helper()
	b, err := openExistingNodeBook(t.Context(), p.session, bookName)
	require.NoError(t, err)
	cmd := &cobra.Command{Use: "test"}
	var out bytes.Buffer
	cmd.SetOut(&out)
	t.Setenv("CAPSULECTL_JSON", "1")
	require.NoError(t, listNodeCheckpoints(cmd, t.Context(), p.session, b, bookName))
	return pg6DecodeJSON(t, out.Bytes())
}

func pg6ExtractBundlePayloadsSorted(t *testing.T, raw []byte) []string {
	t.Helper()
	var b struct {
		Extensions map[string]json.RawMessage `json:"extensions"`
	}
	require.NoError(t, json.Unmarshal(raw, &b))
	held, ok := b.Extensions[evidencebook.ExtensionPayloads]
	if !ok {
		return nil
	}
	var payloads map[string]string
	require.NoError(t, json.Unmarshal(held, &payloads))
	var out []string
	for _, enc := range payloads {
		dec, err := base64.RawURLEncoding.DecodeString(enc)
		require.NoError(t, err)
		out = append(out, string(dec))
	}
	// Sort by content so map iteration order never varies.
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j] < out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

func pg6HasCadenceChain(raw []byte) bool {
	return strings.Contains(string(raw), `"cadence_chain"`) || strings.Contains(string(raw), `"witness_chain"`)
}

func TestPinnedNodeBundle(t *testing.T) {
	ctx := t.Context()

	// 1. Direct openExistingNodeBook & listNodeCheckpoints (100% deterministic clock).
	witKey := pg3Ed25519Key("pg6-node-cadence-wit")
	pDirect := pg6NewWitnessedNodeParty(t, "pg6-node-dir", "direct", witKey)

	openBookOut := map[string]pg6ReportJSONResult{}
	_, err := openExistingNodeBook(ctx, pDirect.session, "goose/missing")
	openBookOut["refuse_unknown_book"] = pg6JSONRes(t, nil, err)
	booksBefore, err := pDirect.session.shelf.Books(ctx)
	require.NoError(t, err)
	assert.NotContains(t, booksBefore, "goose/missing", "openExistingNodeBook must not create unknown book")

	book, err := pDirect.session.shelf.Open(ctx, "goose/node")
	require.NoError(t, err)
	rec1, err := book.Append(ctx, evidencebook.Entry{
		RecordType:    "goose_joined",
		EpistemicType: evidencebook.ProducerClaim,
		Statement:     json.RawMessage(`{"node":"n1"}`),
	})
	require.NoError(t, err)
	openedBook, err := openExistingNodeBook(ctx, pDirect.session, "goose/node")
	require.NoError(t, err)
	openBookOut["ok_existing_book_size"] = pg6JSONRes(t, openedBook.Size(), nil)

	listOut := map[string]pg6ReportJSONResult{}
	listOut["zero_checkpoints"] = pg6JSONRes(t, pg6NodeListOutput(t, pDirect, "goose/node"), nil)

	// Cut 1st checkpoint (unwitnessed).
	pDirect.now = pDirect.now.Add(time.Minute)
	cp1, err := book.Checkpoint(ctx)
	require.NoError(t, err)
	listOut["one_unwitnessed"] = pg6JSONRes(t, pg6NodeListOutput(t, pDirect, "goose/node"), nil)

	// Advance past the 5m+1m cadence interval, tick cadence, and attach offline witness receipt
	// -> checkpoint 1 becomes cadence_witnessed: true, cadence_extent: "all".
	cad, _, err := pDirect.session.cadenceOf(ctx)
	require.NoError(t, err)
	pDirect.now = pDirect.now.Add(10 * time.Minute)
	tickRes, err := cad.Tick(ctx, pDirect.now)
	require.NoError(t, err)
	require.True(t, tickRes.Ticked, "cadence tick must fire after interval elapsed")
	pg6StoreNodeBookOfflineReceipt(t, pDirect, witKey, pDirect.now.Add(10*time.Second))
	listAll := pg6NodeListOutput(t, pDirect, "goose/node")
	allCPs, ok := listAll["checkpoints"].([]any)
	require.True(t, ok && len(allCPs) == 1)
	allCP0, ok := allCPs[0].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, true, allCP0["cadence_witnessed"], "cp1 must be cadence_witnessed")
	assert.Equal(t, "all", allCP0["cadence_extent"], "cp1 must have cadence_extent=all")
	listOut["one_witnessed_all"] = pg6JSONRes(t, listAll, nil)

	// Append 2nd record & cut 2nd checkpoint without a new witnessed tick -> cp1 "all", cp2 "part".
	pDirect.now = pDirect.now.Add(time.Minute)
	_, err = book.Append(ctx, evidencebook.Entry{
		RecordType:    "goose_joined",
		EpistemicType: evidencebook.ProducerClaim,
		Statement:     json.RawMessage(`{"node":"n2"}`),
		Links:         []evidencebook.Link{{Type: evidencebook.Cites, Target: rec1.RecordID}},
	})
	require.NoError(t, err)
	pDirect.now = pDirect.now.Add(time.Minute)
	_, err = book.Checkpoint(ctx)
	require.NoError(t, err)
	listTwo := pg6NodeListOutput(t, pDirect, "goose/node")
	twoCPs, ok := listTwo["checkpoints"].([]any)
	require.True(t, ok && len(twoCPs) == 2)
	twoCP1, ok := twoCPs[1].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, true, twoCP1["cadence_witnessed"], "cp2 must be partially covered by witnessed tick")
	assert.Equal(t, "part", twoCP1["cadence_extent"], "cp2 must have cadence_extent=part")
	listOut["two_all_and_part"] = pg6JSONRes(t, listTwo, nil)

	// 2. CLI `deal node checkpoint` (fresh un-checkpointed book -> cut -> repeat -> grow, plus deterministic pre-cut & all refusals).
	cliCPOut := map[string]pg6NodeCheckpointCase{}

	// 2a. Pre-cut deterministic book for exact unnormalized CLI `--out` and `--list`.
	pg6MarkShelf(t, pDirect)
	profDirect := pDirect.session.p
	dbDirect := profDirect.Connection.Database
	pDirect.close()

	tmp := t.TempDir()
	stmtFilePre := filepath.Join(tmp, "precut.cose")
	stdout, _, err := pg6RunCLI(t, &profDirect, "", "deal", "node", "checkpoint", "--book", "goose/node", "--out", stmtFilePre)
	require.NoError(t, err)
	outMap := pg6DecodeJSON(t, []byte(stdout))
	stmtBytes, err := os.ReadFile(stmtFilePre)
	require.NoError(t, err)
	recPreCP, err := checkpoint.ParseRecord(stmtBytes)
	require.NoError(t, err)
	assert.Equal(t, fmt.Sprintf("%s:%d", recPreCP.Root, recPreCP.MMRSize), outMap["id"], "checkpoint id matches <root>:<mmr_size>")
	outMap["statement_file"] = pg3NormPath(strOf(outMap["statement_file"]), tmp)
	jcsPre, _ := pg3JCS(t, outMap)
	cliCPOut["ok_precut_exact_with_out"] = pg6NodeCheckpointCase{
		StdoutJCS:    jcsPre,
		StatementSHA: pg6SHA256Hex(stmtBytes),
	}

	stdout, _, err = pg6RunCLI(t, &profDirect, "", "deal", "node", "checkpoint", "--book", "goose/node", "--list")
	require.NoError(t, err)
	jcsList, _ := pg3RawJCS(t, []byte(stdout))
	cliCPOut["ok_precut_list_all_and_part"] = pg6NodeCheckpointCase{StdoutJCS: jcsList}

	// 2b. Fresh book with 1 record and NO checkpoint yet (Rule 7): cut via CLI -> repeat returns same ID -> append 2nd -> new ID.
	pFresh := newPG3Party(t, "pg6-node-fresh", "fresh", true)
	bFresh, err := pFresh.session.shelf.Open(ctx, "goose/fresh")
	require.NoError(t, err)
	_, err = bFresh.Append(ctx, evidencebook.Entry{
		RecordType:    "goose_joined",
		EpistemicType: evidencebook.ProducerClaim,
		Statement:     json.RawMessage(`{"node":"fresh-1"}`),
	})
	require.NoError(t, err)
	pg6MarkShelf(t, pFresh)
	profFresh := pFresh.session.p
	pFresh.close()

	freshStmtPath := filepath.Join(tmp, "fresh.cose")
	lo := time.Now().UTC().Truncate(time.Second)
	stdout1, _, err := pg6RunCLI(t, &profFresh, "", "deal", "node", "checkpoint", "--book", "goose/fresh", "--out", freshStmtPath)
	hi := time.Now().UTC().Add(time.Second)
	require.NoError(t, err)
	m1 := pg6DecodeJSON(t, []byte(stdout1))
	freshStmtBytes, err := os.ReadFile(freshStmtPath)
	require.NoError(t, err)
	recFreshCP, err := checkpoint.ParseRecord(freshStmtBytes)
	require.NoError(t, err)
	require.NoError(t, recFreshCP.VerifySignature())
	pg6CheckRFC3339InWindow(t, recFreshCP.Timestamp.UTC().Format(time.RFC3339), lo, hi)
	assert.Equal(t, fmt.Sprintf("%s:%d", recFreshCP.Root, recFreshCP.MMRSize), m1["id"])

	// Repeat with nothing new -> exact same ID!
	stdoutRepeat, _, err := pg6RunCLI(t, &profFresh, "", "deal", "node", "checkpoint", "--book", "goose/fresh")
	require.NoError(t, err)
	mRepeat := pg6DecodeJSON(t, []byte(stdoutRepeat))
	sameRepeat := mRepeat["id"] == m1["id"]

	// Append 2nd record via CLI `deal node append` -> new checkpoint with entries=2 & different ID!
	stmt2Path := pg6WriteFile(t, tmp, "stmt2.json", []byte(`{"node":"fresh-2"}`))
	_, _, err = pg6RunCLI(t, &profFresh, "", "deal", "node", "append", "--book", "goose/fresh", "--type", "goose_joined", "--statement", stmt2Path)
	require.NoError(t, err)
	stdout2, _, err := pg6RunCLI(t, &profFresh, "", "deal", "node", "checkpoint", "--book", "goose/fresh")
	require.NoError(t, err)
	m2 := pg6DecodeJSON(t, []byte(stdout2))
	grewNew := m2["id"] != m1["id"] && m2["entries"] == json.Number("2") && m2["size"] == json.Number("2")

	m1["id"] = pg6DigPH
	m1["statement_file"] = pg3NormPath(strOf(m1["statement_file"]), tmp)
	jcsFresh, _ := pg3JCS(t, m1)
	cliCPOut["ok_fresh_cut_repeat_and_grow"] = pg6NodeCheckpointCase{
		StdoutJCS:    jcsFresh,
		SameIDRepeat: sameRepeat,
		GrewNewID:    grewNew,
	}

	// 2c. Refusals of `deal node checkpoint` (verify DB unchanged and existing files untouched!).
	existNonJSON := pg6WriteFile(t, tmp, "cp-exist-raw.txt", []byte("keep-non-json"))
	existJSON := pg6WriteFile(t, tmp, "cp-exist.json", []byte(`{"keep":true}`))
	runCPRefuse := func(name string, args ...string) {
		snap := pg6SQLiteSnapshotHash(t, dbDirect)
		_, _, rErr := pg6RunCLI(t, &profDirect, "", append([]string{"deal", "node", "checkpoint"}, args...)...)
		require.Error(t, rErr, name)
		cliCPOut[name] = pg6NodeCheckpointCase{
			DBUnchanged: snap == pg6SQLiteSnapshotHash(t, dbDirect),
			Err:         &pg6ReportErr{Kind: pg6ErrVal(rErr).Kind, Text: pg3NormPath(rErr.Error(), tmp), Safe: pg3NormPath(pg6ErrVal(rErr).Safe, tmp)},
		}
	}
	runCPRefuse("refuse_missing_book")
	runCPRefuse("refuse_reserved_deal_book", "--book", "deal/deal-0000000000000000")
	runCPRefuse("refuse_unknown_book", "--book", "goose/unknown")
	runCPRefuse("refuse_list_with_out", "--book", "goose/node", "--list", "--out", filepath.Join(tmp, "never.cose"))
	runCPRefuse("refuse_existing_out_non_json", "--book", "goose/node", "--out", existNonJSON)
	runCPRefuse("refuse_existing_out_json", "--book", "goose/node", "--out", existJSON)

	rawKeep1, err := os.ReadFile(existNonJSON)
	require.NoError(t, err)
	assert.Equal(t, "keep-non-json", string(rawKeep1), "refused --out non-JSON file must stay unchanged")
	rawKeep2, err := os.ReadFile(existJSON)
	require.NoError(t, err)
	assert.Equal(t, `{"keep":true}`, string(rawKeep2), "refused --out JSON file must stay unchanged")
	_, statNever := os.Stat(filepath.Join(tmp, "never.cose"))
	assert.True(t, os.IsNotExist(statNever))

	// 3. CLI `deal node bundle`: 3-record chain A <- B <- C with deterministic cpA (1 entry) and cpC (3 entries).
	pChain := newPG3Party(t, "pg6-node-chain", "chain", true)
	bChain, err := pChain.session.shelf.Open(ctx, "goose/chain")
	require.NoError(t, err)
	recA, err := bChain.Append(ctx, evidencebook.Entry{
		RecordType:    "step_a",
		EpistemicType: evidencebook.ProducerClaim,
		Statement:     json.RawMessage(`{"n":"a"}`),
		Payloads:      [][]byte{[]byte(`{"secret":"payload-A"}`)},
	})
	require.NoError(t, err)
	pChain.now = pChain.now.Add(time.Minute)
	cpA, err := bChain.Checkpoint(ctx)
	require.NoError(t, err)

	pChain.now = pChain.now.Add(time.Minute)
	recB, err := bChain.Append(ctx, evidencebook.Entry{
		RecordType:    "step_b",
		EpistemicType: evidencebook.ProducerClaim,
		Statement:     json.RawMessage(`{"n":"b"}`),
		Payloads:      [][]byte{[]byte(`{"secret":"payload-B"}`)},
		Links:         []evidencebook.Link{{Type: evidencebook.Cites, Target: recA.RecordID}},
	})
	require.NoError(t, err)

	pChain.now = pChain.now.Add(time.Minute)
	recC, err := bChain.Append(ctx, evidencebook.Entry{
		RecordType:    "step_c",
		EpistemicType: evidencebook.ProducerClaim,
		Statement:     json.RawMessage(`{"n":"c"}`),
		Payloads:      [][]byte{[]byte(`{"secret":"payload-C"}`)},
		Links:         []evidencebook.Link{{Type: evidencebook.Cites, Target: recB.RecordID}},
	})
	require.NoError(t, err)
	pChain.now = pChain.now.Add(time.Minute)
	cpC, err := bChain.Checkpoint(ctx)
	require.NoError(t, err)

	// Prepare offline witness receipt for cpA before closing pChain.
	nodeWitKey := pg3Ed25519Key("pg6-node-bundle-wit")
	rcptJSON, dirJSON := pg6WitnessReceiptEntry(t, "https://witness.example", cpA.Statement, nodeWitKey, pg3BaseTime.Add(90*time.Second))
	rcptPath := pg6WriteFile(t, tmp, "cpA-receipt.json", rcptJSON)
	dirPath := pg6WriteFile(t, tmp, "witness-dir.json", dirJSON)

	pg6MarkShelf(t, pChain)
	profChain := pChain.session.p
	dbChain := profChain.Connection.Database
	pChain.close()

	cliBundleOut := map[string]pg6NodeBundleCase{}

	// Helper to verify the bundle file, verify the disclosure record written to
	// the book (CommittedAt in [lo, hi], exact RecordType/Seq/Statement), and
	// normalize only the wall-clock disclosure_record ID and temp file path.
	checkNodeBundleSuccess := func(label, outPath, stdout string, loT, hiT time.Time) pg6NodeBundleCase {
		raw, rErr := os.ReadFile(outPath)
		require.NoError(t, rErr)
		ver, vErr := evidencebook.VerifyBundle(raw)
		require.NoError(t, vErr)
		assert.True(t, ver.AnchorAuthenticated)

		m := pg6DecodeJSON(t, []byte(stdout))
		discRecID, ok := m["disclosure_record"].(string)
		require.True(t, ok && len(discRecID) == 64, "%s: disclosure_record must be 64-char hex", label)

		pReopen := pg3OpenPartyAt(t, "pg6-node-chain", "reopen-"+label, pChain.dir, pChain.now)
		bReopen, oErr := openExistingNodeBook(ctx, pReopen.session, "goose/chain")
		require.NoError(t, oErr)
		discRec, gErr := bReopen.Get(ctx, discRecID)
		require.NoError(t, gErr)
		pg6CheckRFC3339InWindow(t, discRec.Header.CommittedAt, loT, hiT)
		discStmtJCS, _ := pg3RawJCS(t, discRec.Header.Statement)
		pReopen.close()

		m["file"] = pg3NormPath(strOf(m["file"]), tmp)
		m["disclosure_record"] = pg6DigPH
		outJCS, _ := pg3JCS(t, m)
		bunJCS, bunDig := pg3RawJCS(t, raw)
		return pg6NodeBundleCase{
			StdoutJCS:           outJCS,
			BundleJCS:           bunJCS,
			BundleDigest:        bunDig,
			PayloadContents:     pg6ExtractBundlePayloadsSorted(t, raw),
			DisclosureRecType:   discRec.Header.RecordType,
			DisclosureRecSeq:    discRec.Seq,
			DisclosureStatement: discStmtJCS,
			HasCadenceChain:     pg6HasCadenceChain(raw),
		}
	}

	// 3a. Plain bundle of C under newest checkpoint (cpC already cut -> bundle bytes 100% deterministic!).
	plainPath := filepath.Join(tmp, "plain-c.json")
	lo = time.Now().UTC().Truncate(time.Second)
	stdout, _, err = pg6RunCLI(t, &profChain, "", "deal", "node", "bundle", "--book", "goose/chain", "--record", recC.RecordID, "--out", plainPath)
	hi = time.Now().UTC().Add(time.Second)
	require.NoError(t, err)
	cliBundleOut["ok_plain_newest"] = checkNodeBundleSuccess("plain", plainPath, stdout, lo, hi)

	// 3b. Earlier checkpoint bundle of A under --at cpA (bundle bytes 100% deterministic!).
	earlyPath := filepath.Join(tmp, "early-a.json")
	lo = time.Now().UTC().Truncate(time.Second)
	stdout, _, err = pg6RunCLI(t, &profChain, "", "deal", "node", "bundle", "--book", "goose/chain", "--record", recA.RecordID, "--at", cpA.ID, "--out", earlyPath)
	hi = time.Now().UTC().Add(time.Second)
	require.NoError(t, err)
	cliBundleOut["ok_earlier_checkpoint"] = checkNodeBundleSuccess("early", earlyPath, stdout, lo, hi)

	// 3c. Witnessed bundle of A under --at cpA with --witness-receipt + --witness-directory.
	witPath := filepath.Join(tmp, "witnessed-a.json")
	lo = time.Now().UTC().Truncate(time.Second)
	stdout, _, err = pg6RunCLI(t, &profChain, "", "deal", "node", "bundle", "--book", "goose/chain", "--record", recA.RecordID, "--at", cpA.ID,
		"--witness-receipt", rcptPath, "--witness-directory", dirPath, "--out", witPath)
	hi = time.Now().UTC().Add(time.Second)
	require.NoError(t, err)
	cliBundleOut["ok_witnessed_at_earlier_cp"] = checkNodeBundleSuccess("witnessed", witPath, stdout, lo, hi)

	// 3d. --disclose 1-hop on C under --at cpC: reveals C & B (NOT A), writes disclosure record to book!
	disclosePath := filepath.Join(tmp, "disclose-c.json")
	lo = time.Now().UTC().Truncate(time.Second)
	stdout, _, err = pg6RunCLI(t, &profChain, "", "deal", "node", "bundle", "--book", "goose/chain", "--record", recC.RecordID, "--at", cpC.ID, "--disclose", "--out", disclosePath)
	hi = time.Now().UTC().Add(time.Second)
	require.NoError(t, err)
	cliBundleOut["ok_disclose_one_hop"] = checkNodeBundleSuccess("disclose", disclosePath, stdout, lo, hi)

	// 3e. All refusals of `deal node bundle` (DB unchanged + existing files untouched + no stray files!).
	refuseDir := t.TempDir()
	existBunRaw := pg6WriteFile(t, tmp, "bun-exist-raw.txt", []byte("keep-bundle-non-json"))
	existBunJSON := pg6WriteFile(t, tmp, "bun-exist.json", []byte(`{"existing_bundle":true}`))
	badRcptJSON := pg6WriteFile(t, tmp, "bad-rcpt.json", []byte(`{"ts_url":"https://witness.example","entry_hash":"00","receipt_b64":"AA==","leaf_index":0,"tree_size":1}`))
	notJSONRcpt := pg6WriteFile(t, tmp, "not-json.txt", []byte(`not-json`))
	badDirJSON := pg6WriteFile(t, tmp, "bad-wdir.json", []byte(`{not-json`))

	runBunRefuse := func(name string, args ...string) {
		snap := pg6SQLiteSnapshotHash(t, dbChain)
		_, _, rErr := pg6RunCLI(t, &profChain, "", append([]string{"deal", "node", "bundle"}, args...)...)
		require.Error(t, rErr, name)
		ev := pg6ErrVal(rErr)
		cliBundleOut[name] = pg6NodeBundleCase{
			DBUnchanged: snap == pg6SQLiteSnapshotHash(t, dbChain),
			Err: &pg6ReportErr{
				Kind: ev.Kind,
				Text: pg3NormPath(pg3NormPath(ev.Text, tmp), refuseDir),
				Safe: pg3NormPath(pg3NormPath(ev.Safe, tmp), refuseDir),
			},
		}
	}

	runBunRefuse("refuse_missing_book", "--record", recA.RecordID, "--out", filepath.Join(refuseDir, "r1.json"))
	runBunRefuse("refuse_reserved_book", "--book", "deal/deal-0000000000000000", "--record", recA.RecordID, "--out", filepath.Join(refuseDir, "r2.json"))
	runBunRefuse("refuse_unknown_book", "--book", "goose/unknown", "--record", recA.RecordID, "--out", filepath.Join(refuseDir, "r3.json"))
	runBunRefuse("refuse_missing_record", "--book", "goose/chain", "--out", filepath.Join(refuseDir, "r4.json"))
	runBunRefuse("refuse_missing_out", "--book", "goose/chain", "--record", recA.RecordID)
	runBunRefuse("refuse_receipt_without_directory", "--book", "goose/chain", "--record", recA.RecordID, "--at", cpA.ID, "--witness-receipt", rcptPath, "--out", filepath.Join(refuseDir, "r5.json"))
	runBunRefuse("refuse_directory_without_receipt", "--book", "goose/chain", "--record", recA.RecordID, "--at", cpA.ID, "--witness-directory", dirPath, "--out", filepath.Join(refuseDir, "r6.json"))
	runBunRefuse("refuse_receipt_without_at", "--book", "goose/chain", "--record", recA.RecordID, "--witness-receipt", rcptPath, "--witness-directory", dirPath, "--out", filepath.Join(refuseDir, "r7.json"))
	runBunRefuse("refuse_receipt_not_json", "--book", "goose/chain", "--record", recA.RecordID, "--at", cpA.ID, "--witness-receipt", notJSONRcpt, "--witness-directory", dirPath, "--out", filepath.Join(refuseDir, "r8.json"))
	runBunRefuse("refuse_bad_witness_directory", "--book", "goose/chain", "--record", recA.RecordID, "--at", cpA.ID, "--witness-receipt", rcptPath, "--witness-directory", badDirJSON, "--out", filepath.Join(refuseDir, "r9.json"))
	runBunRefuse("refuse_existing_out_non_json", "--book", "goose/chain", "--record", recA.RecordID, "--at", cpA.ID, "--out", existBunRaw)
	runBunRefuse("refuse_existing_out_json", "--book", "goose/chain", "--record", recA.RecordID, "--at", cpA.ID, "--out", existBunJSON)
	runBunRefuse("refuse_unknown_at", "--book", "goose/chain", "--record", recA.RecordID, "--at", "no-such-cp", "--out", filepath.Join(refuseDir, "r10.json"))
	runBunRefuse("refuse_unknown_record", "--book", "goose/chain", "--record", "0000", "--at", cpA.ID, "--out", filepath.Join(refuseDir, "r11.json"))
	runBunRefuse("refuse_unverified_witness_receipt", "--book", "goose/chain", "--record", recA.RecordID, "--at", cpA.ID, "--witness-receipt", badRcptJSON, "--witness-directory", dirPath, "--out", filepath.Join(refuseDir, "r12.json"))

	// Verify existing files untouched and no stray temp files left in refuseDir.
	keptRaw, err := os.ReadFile(existBunRaw)
	require.NoError(t, err)
	assert.Equal(t, "keep-bundle-non-json", string(keptRaw))
	keptJSON, err := os.ReadFile(existBunJSON)
	require.NoError(t, err)
	assert.Equal(t, `{"existing_bundle":true}`, string(keptJSON))
	leftovers, err := os.ReadDir(refuseDir)
	require.NoError(t, err)
	assert.Empty(t, leftovers, "refused deal node bundle calls must leave no files")

	// Also verify cp1 unused guard (check cp1.Entries == 1).
	assert.Equal(t, uint64(1), cp1.Entries)

	fix := pg6NodeBundleFixture{
		OpenExistingBook: openBookOut,
		ListCheckpoints:  listOut,
		CLICheckpoint:    cliCPOut,
		CLIBundle:        cliBundleOut,
	}
	pg6Compare(t, "node_bundle.json", pg3Marshal(t, fix))
}
