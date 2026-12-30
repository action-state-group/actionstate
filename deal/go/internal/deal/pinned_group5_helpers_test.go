// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/action-state-group/agent-action-capsule/go/cosekey"
	"github.com/action-state-group/agent-action-capsule/go/witness"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	emit "github.com/action-state-group/capsule-evidence/go"
	"github.com/action-state-group/checkpointed-local-log/go/checkpoint"
	"github.com/action-state-group/checkpointed-local-log/go/mmr"
	"github.com/fxamacker/cbor/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/veraison/go-cose"
)

// Shared deterministic fixtures for actionstate#4054 Group 5 pinned-bytes tests
// (deal_verify_helpers.go, deal_verify_cadence.go, deal_verify_history.go,
// deal_verify_sale.go, deal_page_keys.go).
//
// Reuses pg3* helpers from pinned_group3_helpers_test.go (already on main);
// new helpers use the pg5* prefix so they cannot collide with Group 4 (pg4*).

const (
	pg5Dir        = "testdata/pinned/group5"
	pg5WitnessURL = "https://witness-g5.example"
	pg5Witness2   = "https://witness-g5-b.example"
	pg5DealA      = "deal-1111222233334444"
	pg5DealB      = "deal-5555666677778888"
	pg5DealC      = "deal-9999aaaabbbbcccc"
	pg5SaleID     = "sale-1234567890abcdef"
)

var pg5BaseTime = time.Date(2026, 2, 10, 12, 0, 0, 0, time.UTC)

func pg5Seed(label string) uint64 {
	sum := sha256.Sum256([]byte("pinned-g5-seed:" + label))
	var v uint64
	for i := 0; i < 8; i++ {
		v = (v << 8) | uint64(sum[i])
	}
	return v
}

func pg5Compare(t *testing.T, name string, got []byte) {
	t.Helper()
	fixturePath := filepath.Join(pg5Dir, name)
	if outDir := os.Getenv("PINNED_GROUP5_OUT"); outDir != "" {
		outInfo, err := os.Stat(outDir)
		require.NoError(t, err)
		if fixInfo, err := os.Stat(pg5Dir); err == nil {
			require.False(t, os.SameFile(outInfo, fixInfo), "PINNED_GROUP5_OUT must not point to %s", pg5Dir)
		}
		require.NoError(t, os.WriteFile(filepath.Join(outDir, name), got, 0o644))
		return
	}
	want, readErr := os.ReadFile(fixturePath)
	require.NoError(t, readErr, "missing expected file %s", fixturePath)
	assert.Equal(t, string(want), string(got), name)
}

func pg5CompareMain(t *testing.T, name string, got []byte) {
	t.Helper()
	fixturePath := filepath.Join(pg5Dir, name)
	if outDir := os.Getenv("PINNED_GROUP5_MAIN_OUT"); outDir != "" {
		outInfo, err := os.Stat(outDir)
		require.NoError(t, err)
		if fixInfo, err := os.Stat(pg5Dir); err == nil {
			require.False(t, os.SameFile(outInfo, fixInfo), "PINNED_GROUP5_MAIN_OUT must not point to %s", pg5Dir)
		}
		require.NoError(t, os.WriteFile(filepath.Join(outDir, name), got, 0o644))
		return
	}
	want, readErr := os.ReadFile(fixturePath)
	require.NoError(t, readErr, "missing expected main-pinned file %s", fixturePath)
	assert.Equal(t, string(want), string(got), name)
}

func pg5WriteFile(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(p, data, 0o600))
	return p
}

// pg5DecodeJSON validates unique object keys & no trailing tokens before
// decoding into map[string]any with json.Number preserved.
func pg5DecodeJSON(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	pg3RequireUniqueJSONKeys(t, raw)
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var m map[string]any
	require.NoError(t, dec.Decode(&m))
	var trailing any
	require.ErrorIs(t, dec.Decode(&trailing), io.EOF, "unexpected trailing data")
	return m
}

// pg5CloneMap deep-clones a JSON object preserving json.Number.
func pg5CloneMap(t *testing.T, m map[string]any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(m)
	require.NoError(t, err)
	return pg5DecodeJSON(t, raw)
}

// pg5CheckpointDigest computes the COSE Sig_structure digest of a signed
// checkpoint statement (matches corehelpers_test.go checkpointDigest).
func pg5CheckpointDigest(t *testing.T, statement []byte) []byte {
	t.Helper()
	var msg cose.Sign1Message
	require.NoError(t, msg.UnmarshalCBOR(statement))
	prot, err := msg.Headers.MarshalProtected()
	require.NoError(t, err)
	sigStruct, err := cbor.Marshal([]any{"Signature1", prot, []byte{}, msg.Payload})
	require.NoError(t, err)
	sum := sha256.Sum256(sigStruct)
	return sum[:]
}

// pg5MintReceipt mints a deterministic offline SCITT COSE receipt over entry
// signed by key. When iat is non-zero it sets protected header 15 (CWT claims
// with iat=6). When continues is non-nil it sets the cll-continuity header
// (-65538). Uses a deterministic reader so bytes never vary.
func pg5MintReceipt(t *testing.T, label string, entry []byte, key ed25519.PrivateKey, iat time.Time, continues []byte) []byte {
	t.Helper()
	proof, err := cbor.Marshal([]any{int64(1), int64(0), [][]byte{}})
	require.NoError(t, err)
	leaf := sha256.Sum256(append([]byte{0}, entry...))
	msg := cose.NewSign1Message()
	msg.Headers.Protected.SetAlgorithm(cose.AlgorithmEdDSA)
	msg.Headers.Protected[int64(395)] = int64(1)
	if !iat.IsZero() {
		msg.Headers.Protected[int64(15)] = map[any]any{int64(6): iat.Unix()}
	}
	if continues != nil {
		msg.Headers.Protected[int64(-65538)] = []any{uint64(1), pg5CheckpointDigest(t, continues)}
	}
	msg.Headers.Unprotected[int64(396)] = map[any]any{int64(-1): []any{proof}}
	msg.Payload = leaf[:]
	signer, err := cose.NewSigner(cose.AlgorithmEdDSA, key)
	require.NoError(t, err)
	require.NoError(t, msg.Sign(newPG3Reader("receipt:"+label), nil, signer))
	msg.Payload = nil
	encoded, err := msg.MarshalCBOR()
	require.NoError(t, err)
	return encoded
}

// pg5ReceiptEntry builds one checkpoint.witnesses entry for statement signed by
// witnessKey at iat.
func pg5ReceiptEntry(t *testing.T, label, tsURL string, statement []byte, witnessKey ed25519.PrivateKey, iat time.Time, withContinuity bool) map[string]any {
	t.Helper()
	rec, err := checkpoint.ParseRecord(statement)
	require.NoError(t, err)
	entry, err := rec.EntryHash()
	require.NoError(t, err)
	var cont []byte
	if withContinuity {
		cont = statement
	}
	rcpt := pg5MintReceipt(t, label, entry, witnessKey, iat, cont)
	return map[string]any{
		"ts_url":      tsURL,
		"entry_hash":  hex.EncodeToString(entry),
		"leaf_index":  "0",
		"tree_size":   json.Number("1"),
		"receipt_b64": base64.StdEncoding.EncodeToString(rcpt),
	}
}

type pg5WitnessRow struct {
	Name     string
	Endpoint string
	Key      ed25519.PrivateKey
}

func pg5WitnessDirectory(t *testing.T, rows ...pg5WitnessRow) (witness.Directory, []byte) {
	t.Helper()
	rawRows := make([]any, 0, len(rows))
	for _, r := range rows {
		rawRows = append(rawRows, map[string]any{
			"name":     r.Name,
			"endpoint": r.Endpoint,
			"since":    "2026-01-01",
			"key_ids":  []any{pg3PubHex(r.Key)},
		})
	}
	doc := map[string]any{"witnesses": rawRows}
	b, err := json.Marshal(doc)
	require.NoError(t, err)
	dir, err := witness.ParseDirectory(b)
	require.NoError(t, err)
	return dir, b
}

// pg5CanonicalDigest computes lowercase-hex SHA-256 of v's RFC 8785 canonical
// JSON directly via canonical.JCS, independent of JCSOf/JCSDigest under test.
func pg5CanonicalDigest(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	require.NoError(t, err)
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var generic any
	require.NoError(t, dec.Decode(&generic))
	jcs, err := canonical.JCS(generic)
	require.NoError(t, err)
	sum := sha256.Sum256(jcs)
	return hex.EncodeToString(sum[:])
}

// pg5CadenceLeaf computes the cadence leaf hash directly via canonical.JCS +
// SHA-256, independent of CadenceLeaf/cadenceFold in the package under test.
func pg5CadenceLeaf(t *testing.T, logID string, size uint64, checkpointSHA256, salt string) []byte {
	t.Helper()
	jcs, err := canonical.JCS(map[string]any{
		"checkpoint_sha256": checkpointSHA256,
		"log_id":            logID,
		"salt":              salt,
		"size":              cli.Integer(size),
	})
	require.NoError(t, err)
	h := sha256.Sum256(append([]byte{0x00}, jcs...))
	return h[:]
}

// pg5CadenceFold folds a cadence leaf up path at index directly via SHA-256,
// independent of cadenceFold/CadenceNode in the package under test.
func pg5CadenceFold(leaf []byte, index uint64, path [][]byte) []byte {
	h := append([]byte(nil), leaf...)
	for level, sibling := range path {
		sum := sha256.New()
		sum.Write([]byte{0x01})
		if (index>>level)&1 == 0 {
			sum.Write(h)
			sum.Write(sibling)
		} else {
			sum.Write(sibling)
			sum.Write(h)
		}
		h = sum.Sum(nil)
	}
	return h
}

// pg5LastSealedDigest reads agent_input_digest from the record matching the
// last capsule ID in capsuleIDs, independent of LastRecordDigest under test.
func pg5LastSealedDigest(t *testing.T, tb map[string]any, capsuleIDs []string) string {
	t.Helper()
	require.NotEmpty(t, capsuleIDs)
	wantID := capsuleIDs[len(capsuleIDs)-1]
	recs, ok := tb["records"].([]any)
	require.True(t, ok)
	for _, raw := range recs {
		r, ok := raw.(map[string]any)
		if !ok || r["capsule_id"] != wantID {
			continue
		}
		ma, ok := r["model_attestation"].(map[string]any)
		require.True(t, ok)
		ca, ok := ma["compute_attestation"].(map[string]any)
		require.True(t, ok)
		dig, ok := ca["agent_input_digest"].(string)
		require.True(t, ok)
		require.NotEmpty(t, dig)
		return dig
	}
	t.Fatalf("last capsule %s not found in bundle records", wantID)
	return ""
}

// pg5StripRecordKeys removes the core-emitted record-keys/v1 extension from a
// bundle clone so ML-DSA signature verification requires caller-supplied keys
// (matching bundles emitted by `deal report --bundle`).
func pg5StripRecordKeys(t *testing.T, b map[string]any) map[string]any {
	t.Helper()
	out := pg5CloneMap(t, b)
	if exts, ok := out["extensions"].(map[string]any); ok {
		delete(exts, "record-keys/v1")
	}
	return out
}

// pg5ExtractBootstrapOptions parses the offline HTML viewer bootstrap options
// JSON object embedded in a generated deal page.
func pg5ExtractBootstrapOptions(t *testing.T, page string) map[string]any {
	t.Helper()
	const start = `renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, `
	at := strings.LastIndex(page, start)
	require.GreaterOrEqual(t, at, 0, "expected viewer bootstrap options marker in generated HTML page")
	dec := json.NewDecoder(strings.NewReader(page[at+len(start):]))
	dec.UseNumber()
	var opts map[string]any
	require.NoError(t, dec.Decode(&opts))
	return opts
}

// pg5SignedCheckpoint builds a real deterministic MMR tree from leaves under
// format and signs a current-form CLL checkpoint statement at at.
func pg5SignedCheckpoint(t *testing.T, logID string, key ed25519.PrivateKey, leaves [][]byte, format mmr.LeafFormat, at time.Time) ([]byte, *mmr.Tree, uint64) {
	t.Helper()
	tree, err := mmr.NewWithLeafFormat(nil, format)
	require.NoError(t, err)
	for _, l := range leaves {
		val := l
		if len(val) != sha256.Size {
			sum := sha256.Sum256(val)
			val = sum[:]
		}
		_, err = tree.Append(val)
		require.NoError(t, err)
	}
	size := tree.Size()
	root, err := tree.Root()
	require.NoError(t, err)
	peaks, err := tree.PeakHashesAt(size)
	require.NoError(t, err)
	signer, err := checkpoint.NewEd25519Signer(key)
	require.NoError(t, err)
	payload, err := (checkpoint.Payload{
		LogID:     logID,
		KeyID:     signer.KeyID(),
		MMRSize:   size,
		Root:      hex.EncodeToString(root),
		Timestamp: at.UTC(),
	}).CanonicalJSON()
	require.NoError(t, err)
	stmt, err := signer.SignCheckpoint(t.Context(), payload, peaks, nil, nil)
	require.NoError(t, err)
	return stmt, tree, size
}

func pg5InclusionProofMap(p mmr.InclusionProof) map[string]any {
	hexList := func(bs [][]byte) []any {
		out := make([]any, len(bs))
		for i, b := range bs {
			out[i] = hex.EncodeToString(b)
		}
		return out
	}
	return map[string]any{
		"kind":        p.Kind,
		"v":           json.Number(pg5UintStr(p.V)),
		"size":        json.Number(pg5UintStr(p.Size)),
		"leaf_index":  json.Number(pg5UintStr(p.LeafIndex)),
		"witness":     hexList(p.Witness),
		"peaks_left":  hexList(p.PeaksLeft),
		"peaks_right": hexList(p.PeaksRight),
	}
}

func pg5ConsistencyProofMap(p mmr.ConsistencyProof) map[string]any {
	hexList := func(bs [][]byte) []any {
		out := make([]any, len(bs))
		for i, b := range bs {
			out[i] = hex.EncodeToString(b)
		}
		return out
	}
	steps := make([]any, len(p.Witness))
	for i, s := range p.Witness {
		steps[i] = hexList(s)
	}
	return map[string]any{
		"kind":      p.Kind,
		"v":         json.Number(pg5UintStr(p.V)),
		"old_size":  json.Number(pg5UintStr(p.OldSize)),
		"new_size":  json.Number(pg5UintStr(p.NewSize)),
		"old_peaks": hexList(p.OldPeaks),
		"new_peaks": hexList(p.NewPeaks),
		"witness":   steps,
	}
}

func pg5UintStr(v uint64) string {
	return strconv.FormatUint(v, 10)
}

// pg5CadenceFixture holds a deterministic valid cadence chain (both extent=all
// and extent=part when priorStmt is non-nil).
type pg5CadenceFixture struct {
	Chain        map[string]any
	DealStmt     []byte
	CadenceStmt  []byte
	WitnessEntry map[string]any
}

func pg5BuildCadenceChain(
	t *testing.T,
	label string,
	dealStmt []byte,
	priorStmt []byte,
	consProof *mmr.ConsistencyProof,
	dealKey ed25519.PrivateKey,
	cadenceKey ed25519.PrivateKey,
	witnessKey ed25519.PrivateKey,
	witnessURL string,
	cadenceLogID string,
	leafFormat mmr.LeafFormat,
	prependDummy bool,
	dealPos uint64,
	at time.Time,
) pg5CadenceFixture {
	t.Helper()
	targetStmt := dealStmt
	if priorStmt != nil {
		targetStmt = priorStmt
	}
	targetRec, err := checkpoint.ParseRecord(targetStmt)
	require.NoError(t, err)

	salt := pg3Hex32("cadence-salt:" + label)
	cpSum := sha256.Sum256(targetStmt)
	leaf := pg5CadenceLeaf(t, targetRec.LogID, targetRec.MMRSize, hex.EncodeToString(cpSum[:]), salt)

	pathHex := make([]any, DealCadenceDepth)
	pathBytes := make([][]byte, DealCadenceDepth)
	for i := 0; i < DealCadenceDepth; i++ {
		h := sha256.Sum256([]byte("cadence-sibling:" + label + ":" + pg5UintStr(uint64(i))))
		pathBytes[i] = h[:]
		pathHex[i] = hex.EncodeToString(h[:])
	}
	foldedRoot := pg5CadenceFold(leaf, dealPos, pathBytes)

	var cadLeaves [][]byte
	entryIdx := uint64(0)
	if prependDummy {
		dummy := sha256.Sum256([]byte("cadence-dummy-entry:" + label))
		cadLeaves = append(cadLeaves, dummy[:])
		entryIdx = 1
	}
	cadLeaves = append(cadLeaves, foldedRoot)

	cadStmt, cadTree, cadSize := pg5SignedCheckpoint(t, cadenceLogID, cadenceKey, cadLeaves, leafFormat, at)
	incProof, err := cadTree.InclusionProof(entryIdx, cadSize)
	require.NoError(t, err)

	rcptEntry := pg5ReceiptEntry(t, "cad:"+label, witnessURL, cadStmt, witnessKey, at.Add(30*time.Second), true)
	inner := map[string]any{
		"log_id":          cadenceLogID,
		"entry_index":     json.Number(pg5UintStr(entryIdx)),
		"inclusion_proof": pg5InclusionProofMap(incProof),
		"checkpoint":      map[string]any{"cose": base64.RawURLEncoding.EncodeToString(cadStmt)},
		"witnesses":       []any{rcptEntry},
	}
	if leafFormat != mmr.LeafFormatCLL02 {
		inner["leaf"] = string(leafFormat)
	}

	chain := map[string]any{
		"state":   "witnessed",
		"extent":  "all",
		"log_id":  targetRec.LogID,
		"size":    json.Number(pg5UintStr(targetRec.MMRSize)),
		"index":   json.Number(pg5UintStr(dealPos)),
		"salt":    salt,
		"path":    pathHex,
		"cadence": inner,
	}
	if priorStmt != nil && consProof != nil {
		chain["extent"] = "part"
		chain["earlier"] = map[string]any{
			"checkpoint":        map[string]any{"cose": base64.RawURLEncoding.EncodeToString(priorStmt)},
			"consistency_proof": pg5ConsistencyProofMap(*consProof),
		}
	}

	return pg5CadenceFixture{
		Chain:        chain,
		DealStmt:     dealStmt,
		CadenceStmt:  cadStmt,
		WitnessEntry: rcptEntry,
	}
}

// pg5ParentWitnessBlock converts a cadenceChainChecked-shaped map ("cadence")
// into the wire parent-log-witness/v1 extension block ("parent", no state/extent)
// that CadenceChainOf reads back into a witnessed cadence chain.
func pg5ParentWitnessBlock(t *testing.T, chain map[string]any) map[string]any {
	t.Helper()
	m := pg5CloneMap(t, chain)
	m["parent"] = m["cadence"]
	delete(m, "cadence")
	delete(m, "state")
	delete(m, "extent")
	return m
}

func pg5MLDSA65Key(t *testing.T, label string) (*mldsa.PrivateKey, emit.SigningIdentity, string, cosekey.Key) {
	t.Helper()
	seed := sha256.Sum256([]byte("pinned-g5-mldsa65:" + label))
	priv, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), seed[:])
	require.NoError(t, err)
	id, err := emit.NewMLDSA65SigningIdentity(priv)
	require.NoError(t, err)
	coseHex := pg5MLDSACOSEKeyHex(t, -49, priv.PublicKey().Bytes())
	keys, err := cli.ParseCOSEKeys([]string{coseHex})
	require.NoError(t, err)
	require.Len(t, keys, 1)
	return priv, id, coseHex, keys[0]
}

func pg5MLDSA87Key(t *testing.T, label string) (*mldsa.PrivateKey, emit.SigningIdentity, string, cosekey.Key) {
	t.Helper()
	seed := sha256.Sum256([]byte("pinned-g5-mldsa87:" + label))
	priv, err := mldsa.NewPrivateKey(mldsa.MLDSA87(), seed[:])
	require.NoError(t, err)
	id, err := emit.NewMLDSA87SigningIdentity(priv)
	require.NoError(t, err)
	coseHex := pg5MLDSACOSEKeyHex(t, -50, priv.PublicKey().Bytes())
	keys, err := cli.ParseCOSEKeys([]string{coseHex})
	require.NoError(t, err)
	require.Len(t, keys, 1)
	return priv, id, coseHex, keys[0]
}

func pg5MLDSACOSEKeyHex(t *testing.T, alg int, pubBytes []byte) string {
	t.Helper()
	mode, err := cbor.CoreDetEncOptions().EncMode()
	require.NoError(t, err)
	encoded, err := mode.Marshal(map[int]any{1: 7, 3: alg, -1: pubBytes})
	require.NoError(t, err)
	return hex.EncodeToString(encoded)
}

// pg5RunVerifyCLI executes `capsulectl [--profile ...] <args...>` through
// WithDealVerify(cli.NewCommandWith(dealCommands())) with isolated config,
// state, home, and plugin/profile environment variables.
func pg5RunVerifyCLI(t *testing.T, prof *cli.Profile, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	cfgDir := t.TempDir()
	t.Setenv("HOME", cfgDir)
	t.Setenv("XDG_CONFIG_HOME", cfgDir)
	t.Setenv("XDG_STATE_HOME", filepath.Join(cfgDir, "state"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(cfgDir, "data"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(cfgDir, "cache"))
	t.Setenv("CAPSULECTL_JSON", "1")
	t.Setenv("CAPSULECTL_PROFILE", "")
	t.Setenv("CAPSULECTL_PAGE_LINE", "")
	t.Setenv("CAPSULECTL_PLUGIN_API", "")
	t.Setenv("CAPSULECTL_PLUGIN_ROOTS", "")
	t.Setenv("CAPSULECTL_BIN", "")
	t.Setenv("CAPSULE_DEAL_CHECK_URL", "")
	t.Setenv("CAPSULE_DEAL_CHECK_TOKEN", "")
	t.Setenv("CAPSULECTL_DOH", "off")
	var fullArgs []string
	if prof != nil {
		require.NoError(t, cli.SaveProfile(*prof, false))
		fullArgs = append(fullArgs, "--profile", prof.Name)
	}
	fullArgs = append(fullArgs, args...)
	root := WithDealVerify(cli.NewCommandWith(dealCommands()))
	var outBuf, errBuf bytes.Buffer
	root.SetOut(&outBuf)
	root.SetErr(&errBuf)
	root.SilenceErrors = true
	root.SilenceUsage = true
	root.SetArgs(fullArgs)
	err = root.ExecuteContext(t.Context())
	return outBuf.String(), errBuf.String(), err
}

// pg5LogRecordSpec describes one record sealed into a deterministic local CLL
// log via pg5AssembleDeterministicBundle.
type pg5LogRecordSpec struct {
	ActionID   string
	ActionType emit.ActionType
	Payload    any
	Timestamp  time.Time
}

// pg5AssembleDeterministicBundle seals specs onto an isolated SQLite CLL log
// under logID using identity (Ed25519 or ML-DSA) and cpKey, cuts a current-form
// checkpoint at cpAt via checkpoint.NewRunner with mmr.LeafFormatCLL02 (zero
// wall clock, identical across deal/go/v0.51.0 and main), and returns the
// decoded Evidence Bundle plus the raw checkpoint statement and per-record
// capsule IDs.
func pg5AssembleDeterministicBundle(
	t *testing.T,
	label string,
	logID string,
	identity emit.SigningIdentity,
	edPub ed25519.PublicKey,
	coseKeys []cosekey.Key,
	cpKey ed25519.PrivateKey,
	specs []pg5LogRecordSpec,
	cpAt time.Time,
	withholdIndices map[int]bool,
	payloadsMode string,
) (bundle map[string]any, cpStmt []byte, capsuleIDs []string, payloads []map[string]any) {
	t.Helper()
	ctx := t.Context()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "bundle.db")
	cpSeedPath := filepath.Join(dir, "cp.seed")
	require.NoError(t, os.WriteFile(cpSeedPath, []byte(hex.EncodeToString(cpKey.Seed())), 0o600))

	p := cli.Profile{
		Name:      "pg5-" + label,
		Type:      "sqlite",
		LogID:     logID,
		Namespace: "deal",
		Operator:  "pg5-operator",
		Log:       cli.LogCLL,
	}
	p.Connection.Database = dbPath
	p.Checkpoint.Signing = cli.Secret{File: cpSeedPath}
	p.Checkpoint.TrustedKeys = []string{pg3PubHex(cpKey)}
	if len(edPub) > 0 {
		p.TrustedKeys = []string{hex.EncodeToString(edPub)}
	}
	for _, ck := range coseKeys {
		p.TrustedCOSEKeys = append(p.TrustedCOSEKeys, pg5MLDSACOSEKeyHex(t, int(ck.Alg), ck.Pub))
	}

	target, err := cli.OpenTarget(ctx, p, cli.UseInitialization)
	require.NoError(t, err)
	defer func() { assert.NoError(t, target.Close()) }()

	withhold := map[string]bool{}
	var prevID string
	for i, sp := range specs {
		rawPayload, mErr := json.Marshal(sp.Payload)
		require.NoError(t, mErr)
		var decoded map[string]any
		require.NoError(t, json.Unmarshal(rawPayload, &decoded))
		payloads = append(payloads, decoded)

		aType := sp.ActionType
		if aType == "" {
			aType = emit.ActionTypeFYI
		}
		var chain *emit.Chain
		if prevID != "" {
			chain = &emit.Chain{ParentCapsuleID: prevID, Relation: emit.ChainConfirms}
		}
		req := cli.Request{
			Version: "capsule-seal-request/v1",
			Capsule: emit.Input{
				ActionID:   sp.ActionID,
				ActionType: aType,
				Operator:   "pg5-operator",
				Developer:  "capsulectl-deal",
				Timestamp:  sp.Timestamp.UTC(),
				Chain:      chain,
			},
			Payload: rawPayload,
		}
		pub, pErr := target.PublishWith(ctx, req, identity)
		require.NoError(t, pErr)
		capsuleIDs = append(capsuleIDs, pub.CapsuleID)
		if withholdIndices[i] {
			withhold[pub.CapsuleID] = true
		}
		prevID = pub.CapsuleID
	}

	// Cut a current-form checkpoint at exact cpAt using checkpoint.NewEd25519Signer
	// directly so the input bundle bytes are identical across deal/go/v0.51.0 and main.
	cpCfg := checkpoint.DefaultRunnerConfig(logID)
	cpCfg.Cadence.CadenceEntries = 1
	cpCfg.Cadence.CadenceAge = time.Second
	cpCfg.LeafFormat = mmr.LeafFormatCLL02
	cpSigner, err := checkpoint.NewEd25519Signer(cpKey)
	require.NoError(t, err)
	runner, err := checkpoint.NewRunner(cpCfg, target.Log, cpSigner)
	require.NoError(t, err)
	_, err = runner.RunOnce(ctx, cpAt.UTC())
	require.NoError(t, err)
	cllState, err := target.Log.LoadCLL(ctx)
	require.NoError(t, err)
	require.NotNil(t, cllState.Checkpoint)
	cpStmt = cllState.Checkpoint.Bytes

	if payloadsMode == "" {
		payloadsMode = "all"
		if len(withhold) > 0 {
			payloadsMode = "selected"
		}
	}
	opts := cli.BundleOptions{
		Root:           prevID,
		ClosureDepth:   len(specs) + 4,
		Payloads:       payloadsMode,
		Withhold:       withhold,
		WithDisclosure: payloadsMode != "none",
		ProducerKey:    edPub,
		CandidateKeys:  coseKeys,
	}
	rawBundle, err := cli.AssembleBundle(ctx, target.Artifacts, target.Log, logID, opts)
	require.NoError(t, err)
	encoded, err := json.Marshal(rawBundle)
	require.NoError(t, err)
	return pg5DecodeJSON(t, encoded), cpStmt, capsuleIDs, payloads
}

func pg5Ed25519Identity(t *testing.T, key ed25519.PrivateKey) emit.SigningIdentity {
	t.Helper()
	id, err := emit.NewEd25519SigningIdentity(key)
	require.NoError(t, err)
	return id
}

// pg5ExtractExtension finds the first extension entry with kind in a verify report.
func pg5ExtractExtension(t *testing.T, report map[string]any, kind string) map[string]any {
	t.Helper()
	exts, ok := report["extensions"].([]any)
	require.True(t, ok, "expected extensions slice in report")
	for _, raw := range exts {
		m, ok := raw.(map[string]any)
		if ok && m["kind"] == kind {
			return m
		}
	}
	t.Fatalf("extension %q not found in report", kind)
	return nil
}

// pg5ExtractClaim finds a named top-level claim (e.g. reader_witnesses) in a
// verify report, returning nil if absent.
func pg5ExtractClaim(report map[string]any, key string) map[string]any {
	m, ok := report[key].(map[string]any)
	if !ok {
		return nil
	}
	return m
}

// pg5WriteDirFile writes dirBytes to a temp file and returns its path.
func pg5WriteDirFile(t *testing.T, dirBytes []byte) string {
	t.Helper()
	return pg5WriteFile(t, t.TempDir(), "witnesses.json", dirBytes)
}

// pg5V0BundleForAudience builds a complete deterministic v0 deal bundle
// (role = buyer or seller, audience = history or keep) with zero wall-clock
// fields inside the bundle.
func pg5V0BundleForAudience(
	t *testing.T,
	label string,
	dealID string,
	role string,
	audience string,
	identity emit.SigningIdentity,
	edPub ed25519.PublicKey,
	coseKeys []cosekey.Key,
	cpKey ed25519.PrivateKey,
	at time.Time,
) (map[string]any, []byte, []string) {
	t.Helper()
	openPayload := map[string]any{
		"type":     "deal_open",
		"role":     role,
		"deal_id":  dealID,
		"currency": "USD",
		"item":     "synthetic lamp",
	}
	actPayload := map[string]any{
		"type":    "deal_act",
		"role":    role,
		"deal_id": dealID,
		"action":  "confirm",
	}
	specs := []pg5LogRecordSpec{
		{ActionID: "deal-open-1", Payload: openPayload, Timestamp: at},
		{ActionID: "deal-act-2", Payload: actPayload, Timestamp: at.Add(1 * time.Minute)},
	}
	withhold := map[int]bool{}
	mode := "all"
	if audience == DealAudienceHistory {
		withhold[0] = true
		withhold[1] = true
		mode = "none"
	}
	b, cpStmt, ids, _ := pg5AssembleDeterministicBundle(
		t, label, dealLogID(dealID), identity, edPub, coseKeys, cpKey, specs, at.Add(2*time.Minute), withhold, mode,
	)
	exts, ok := b["extensions"].(map[string]any)
	if !ok || exts == nil {
		exts = map[string]any{}
		b["extensions"] = exts
	}
	exts["x-deal-v0"] = map[string]any{
		"audience": audience,
		"role":     role,
		"deal_id":  dealID,
	}
	return pg5CloneMap(t, b), cpStmt, ids
}
