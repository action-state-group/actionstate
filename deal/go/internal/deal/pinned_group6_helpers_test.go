// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"testing"
	"testing/cryptotest"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/action-state-group/agent-action-capsule/go/cosekey"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	emit "github.com/action-state-group/capsule-evidence/go"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/checkpointed-local-log/go/checkpoint"
	"github.com/action-state-group/checkpointed-local-log/go/mmr"
	"github.com/fxamacker/cbor/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/veraison/go-cose"
)

// Shared helpers for Group 6 fixed-byte characterization tests (actionstate#4054):
//   - deal_report.go, deal_sealed_report.go
//   - deal_settlement_report.go, deal_v0_countersign_report.go
//   - deal_v1_report_confirmation.go
//   - deal_node_bundle.go
//   - deal_v1_page.go, deal_v1_page_stamp.go, deal_history_page.go, deal_page_openings.go
//
// Reuses pg3* helpers already on main; new helpers use the pg6 prefix so they
// cannot collide with Group 4 (pg4*) or Group 5 (pg5*) branches.
// Expected files under testdata/pinned/group6/ come from `git archive deal/go/v0.51.0`
// via PINNED_GROUP6_OUT, except the three operator-approved main-only callee-change
// files written via PINNED_GROUP6_MAIN_OUT. Normal runs only read and compare.

const (
	pg6Dir     = "testdata/pinned/group6"
	pg6DealID  = "deal-6611223344556677"
	pg6DealID2 = "deal-7766554433221166"
	pg6WallPH  = "<wall-clock-rfc3339>"
	pg6DigPH   = "<wall-clock-digest>"
	pg6SigPH   = "<wall-clock-signature>"
)

var pg6BaseTime = time.Date(2026, 2, 10, 12, 0, 0, 0, time.UTC)

func pg6Seed(label string) uint64 {
	sum := sha256.Sum256([]byte("pinned-g6-seed:" + label))
	return binary.BigEndian.Uint64(sum[:8])
}

func pg6SHA256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// pg6CanonicalDigest computes lowercase hex SHA-256 over RFC 8785 JCS directly
// via canonical.JCS, independent of package helpers under test.
func pg6CanonicalDigest(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	require.NoError(t, err)
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var generic any
	require.NoError(t, dec.Decode(&generic))
	canon, err := canonical.JCS(generic)
	require.NoError(t, err)
	return pg6SHA256Hex(canon)
}

// pg6CheckCompareEnv enforces that normal test runs never allow a leftover
// generation variable (PINNED_GROUP6_OUT or PINNED_GROUP6_MAIN_OUT) to skip
// fixture comparison. Generation requires -tags=pinned_group6_gen and refuses
// conflicting generation variables.
func pg6CheckCompareEnv(envVar string) (string, error) {
	v0510 := os.Getenv("PINNED_GROUP6_OUT")
	mainOut := os.Getenv("PINNED_GROUP6_MAIN_OUT")
	if !pg6AllowGenerate {
		if v0510 != "" {
			return "", fmt.Errorf("leftover generation variable PINNED_GROUP6_OUT=%q; normal test runs compare only (pass -tags=pinned_group6_gen to regenerate)", v0510)
		}
		if mainOut != "" {
			return "", fmt.Errorf("leftover generation variable PINNED_GROUP6_MAIN_OUT=%q; normal test runs compare only (pass -tags=pinned_group6_gen to regenerate)", mainOut)
		}
		return "", nil
	}
	switch envVar {
	case "PINNED_GROUP6_OUT":
		if mainOut != "" {
			return "", fmt.Errorf("conflicting generation variable PINNED_GROUP6_MAIN_OUT=%q set during v0.51.0 test", mainOut)
		}
		return v0510, nil
	case "PINNED_GROUP6_MAIN_OUT":
		if v0510 != "" {
			return "", fmt.Errorf("conflicting generation variable PINNED_GROUP6_OUT=%q set during main test", v0510)
		}
		return mainOut, nil
	default:
		return "", nil
	}
}

// pg6IsolateEnv clears or isolates caller environment variables that affect
// capsulectl / plugin resolution and fails fast if a leftover generation
// variable is set in a normal test run.
func pg6IsolateEnv(t *testing.T) {
	t.Helper()
	t.Setenv("CAPSULECTL_PROFILE", "")
	t.Setenv("CAPSULECTL_PLUGIN_API", "")
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(t.TempDir(), "xdg-config"))
	t.Setenv("CAPSULECTL_JSON", "")
	if !pg6AllowGenerate {
		_, err := pg6CheckCompareEnv("")
		require.NoError(t, err)
	}
}

func pg6Compare(t *testing.T, name string, got []byte) {
	t.Helper()
	pg6CompareEnv(t, "PINNED_GROUP6_OUT", name, got)
}

func pg6CompareMain(t *testing.T, name string, got []byte) {
	t.Helper()
	pg6CompareEnv(t, "PINNED_GROUP6_MAIN_OUT", name, got)
}

func pg6CompareEnv(t *testing.T, envVar, name string, got []byte) {
	t.Helper()
	outDir, envErr := pg6CheckCompareEnv(envVar)
	require.NoError(t, envErr)
	fixturePath := filepath.Join(pg6Dir, name)
	if outDir != "" {
		outInfo, err := os.Stat(outDir)
		require.NoError(t, err)
		if fixInfo, err := os.Stat(pg6Dir); err == nil {
			require.False(t, os.SameFile(outInfo, fixInfo), "%s must not point to %s", envVar, pg6Dir)
		}
		require.NoError(t, os.WriteFile(filepath.Join(outDir, name), got, 0o644))
		return
	}
	want, readErr := os.ReadFile(fixturePath)
	require.NoError(t, readErr, "missing expected file %s", fixturePath)
	assert.Equal(t, string(want), string(got), name)
}

// pg6ErrClass assigns a concrete Go error class name to every non-nil error.
// "other" is never returned.
func pg6ErrClass(err error) string {
	if err == nil {
		return ""
	}
	var syntaxErr *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	var unsupTypeErr *json.UnsupportedTypeError
	var unsupValErr *json.UnsupportedValueError
	var pathErr *os.PathError
	var urlErr *url.Error
	var timeErr *time.ParseError
	var exitErr *exec.ExitError
	var b64Err base64.CorruptInputError
	var hexErr hex.InvalidByteError
	var errno syscall.Errno
	var pluginExit *cli.PluginExit
	switch {
	case errors.Is(err, errHeldReportWitnessCoverage):
		return "ErrConflict/errHeldReportWitnessCoverage"
	case errors.Is(err, errDealKeyChanged):
		return "ErrInput/errDealKeyChanged"
	case errors.Is(err, errNotCovered):
		return "errNotCovered"
	case errors.Is(err, cli.ErrInput):
		return "ErrInput"
	case errors.Is(err, cli.ErrConflict):
		return "ErrConflict"
	case errors.Is(err, cli.ErrReadOnlyCLL):
		return "ErrReadOnlyCLL"
	case errors.Is(err, cli.ErrRefused):
		return "ErrRefused"
	case errors.Is(err, cli.ErrBundleInvalid):
		return "ErrBundleInvalid"
	case errors.Is(err, cli.ErrPartial):
		return "ErrPartial"
	case errors.Is(err, cli.ErrPending):
		return "ErrPending"
	case errors.Is(err, cli.ErrAlarm):
		return "ErrAlarm"
	case errors.Is(err, cli.ErrPaused):
		return "ErrPaused"
	case errors.Is(err, evidencebook.ErrCorrupt):
		return "evidencebook.ErrCorrupt"
	case errors.Is(err, evidencebook.ErrRefused):
		return "evidencebook.ErrRefused"
	case errors.Is(err, evidencebook.ErrNotFound):
		return "evidencebook.ErrNotFound"
	case errors.Is(err, evidencebook.ErrInvalid):
		return "evidencebook.ErrInvalid"
	case errors.Is(err, context.Canceled):
		return "context.Canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "context.DeadlineExceeded"
	case errors.Is(err, sql.ErrConnDone):
		return "sql.ErrConnDone"
	case errors.Is(err, sql.ErrNoRows):
		return "sql.ErrNoRows"
	case errors.Is(err, os.ErrExist):
		return "os.ErrExist"
	case errors.Is(err, os.ErrNotExist):
		return "os.ErrNotExist"
	case errors.As(err, &pluginExit):
		return "cli.PluginExit"
	case errors.As(err, &exitErr):
		return "exec.ExitError"
	case errors.As(err, &syntaxErr):
		return "json.SyntaxError"
	case errors.As(err, &typeErr):
		return "json.UnmarshalTypeError"
	case errors.As(err, &unsupTypeErr):
		return "json.UnsupportedTypeError"
	case errors.As(err, &unsupValErr):
		return "json.UnsupportedValueError"
	case errors.As(err, &b64Err):
		return "base64.CorruptInputError"
	case errors.As(err, &hexErr):
		return "hex.InvalidByteError"
	case errors.As(err, &timeErr):
		return "time.ParseError"
	case errors.As(err, &urlErr):
		return "url.Error"
	case errors.As(err, &pathErr):
		return "os.PathError"
	case errors.As(err, &errno):
		return "syscall.Errno"
	default:
		return "plain"
	}
}

// pg6StoreSummary captures deterministic per-table row counts from a SQLite
// store so before/after refusal states are pinned explicitly in expected JSON.
type pg6StoreSummary struct {
	TableCounts map[string]int `json:"table_counts"`
}

func pg6CaptureStore(t *testing.T, dbPath string) (pg6StoreSummary, string) {
	t.Helper()
	db, err := sql.Open("sqlite", dbPath)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	counts := map[string]int{}
	tRows, err := db.QueryContext(t.Context(), `SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	require.NoError(t, err)
	var tables []string
	for tRows.Next() {
		var name string
		require.NoError(t, tRows.Scan(&name))
		tables = append(tables, name)
	}
	require.NoError(t, tRows.Err())
	require.NoError(t, tRows.Close())

	for _, tbl := range tables {
		var n int
		q := `SELECT COUNT(*) FROM "` + strings.ReplaceAll(tbl, `"`, `""`) + `"`
		require.NoError(t, db.QueryRowContext(t.Context(), q).Scan(&n))
		counts[tbl] = n
	}
	return pg6StoreSummary{TableCounts: counts}, pg6SQLiteSnapshotHash(t, dbPath)
}

func pg6WriteFile(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(p, data, 0o600))
	return p
}

func pg6DecodeJSON(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	pg3RequireUniqueJSONKeys(t, raw)
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var generic any
	require.NoError(t, dec.Decode(&generic))
	var trailing any
	require.ErrorIs(t, dec.Decode(&trailing), io.EOF, "unexpected trailing tokens")
	m, ok := generic.(map[string]any)
	require.True(t, ok, "expected JSON object")
	return m
}

func pg6CloneMap(t *testing.T, in map[string]any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(in)
	require.NoError(t, err)
	return pg6DecodeJSON(t, raw)
}

// pg6CheckRFC3339InWindow validates that s is UTC RFC3339/RFC3339Nano within [lo, hi].
func pg6CheckRFC3339InWindow(t *testing.T, s string, lo, hi time.Time) time.Time {
	t.Helper()
	require.True(t, strings.HasSuffix(s, "Z"), "expected UTC Z timestamp, got %q", s)
	ts, err := time.Parse(time.RFC3339Nano, s)
	require.NoError(t, err, "expected RFC3339 timestamp, got %q", s)
	require.False(t, ts.Before(lo), "timestamp %s before window start %s", s, lo.UTC().Format(time.RFC3339Nano))
	require.False(t, ts.After(hi), "timestamp %s after window end %s", s, hi.UTC().Format(time.RFC3339Nano))
	return ts
}

// pg6SQLiteSnapshotHash returns a deterministic SHA-256 over the full schema
// and every row of every user table in the SQLite database at dbPath.
func pg6SQLiteSnapshotHash(t *testing.T, dbPath string) string {
	t.Helper()
	db, err := sql.Open("sqlite", dbPath)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	h := sha256.New()
	tRows, err := db.QueryContext(t.Context(), `SELECT name, sql FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	require.NoError(t, err)
	var tables []string
	for tRows.Next() {
		var name string
		var ddl sql.NullString
		require.NoError(t, tRows.Scan(&name, &ddl))
		tables = append(tables, name)
		_, _ = fmt.Fprintf(h, "TABLE:%s:%s\n", name, ddl.String)
	}
	require.NoError(t, tRows.Err())
	require.NoError(t, tRows.Close())

	for _, tbl := range tables {
		q := `SELECT * FROM "` + strings.ReplaceAll(tbl, `"`, `""`) + `"`
		rows, qErr := db.QueryContext(t.Context(), q)
		require.NoError(t, qErr)
		cols, cErr := rows.Columns()
		require.NoError(t, cErr)
		var lines []string
		for rows.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			require.NoError(t, rows.Scan(ptrs...))
			parts := make([]string, len(cols))
			for i, v := range vals {
				switch x := v.(type) {
				case nil:
					parts[i] = "<NULL>"
				case []byte:
					parts[i] = "hex:" + hex.EncodeToString(x)
				default:
					parts[i] = fmt.Sprintf("%T:%v", x, x)
				}
			}
			lines = append(lines, strings.Join(parts, "|"))
		}
		require.NoError(t, rows.Err())
		require.NoError(t, rows.Close())
		sort.Strings(lines)
		_, _ = fmt.Fprintf(h, "ROWS:%s:%d\n", tbl, len(lines))
		for _, ln := range lines {
			_, _ = fmt.Fprintf(h, "%s\n", ln)
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// pg6RunCLI runs the real CLI command tree (cli.NewCommandWith(dealCommands())
// wrapped with WithDealVerify) with full environment isolation so inherited
// profiles, plugin roots, or hooks never leak into pinned runs.
func pg6RunCLI(t *testing.T, prof *cli.Profile, stdin string, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	isoDir := t.TempDir()
	t.Setenv("HOME", isoDir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(isoDir, "config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(isoDir, "state"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(isoDir, "data"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(isoDir, "cache"))
	t.Setenv("CAPSULECTL_JSON", "1")
	t.Setenv("CAPSULECTL_PROFILE", "")
	t.Setenv("CAPSULECTL_PAGE_LINE", "")
	t.Setenv("CAPSULECTL_PLUGIN_API", "")
	t.Setenv("CAPSULECTL_PLUGIN_ROOTS", "")
	t.Setenv("CAPSULECTL_BIN", "")
	t.Setenv("CAPSULECTL_DOH", "off")
	t.Setenv("CAPSULE_DEAL_CHECK_URL", "")
	t.Setenv("CAPSULE_DEAL_CHECK_TOKEN", "")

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
	if stdin != "" {
		root.SetIn(strings.NewReader(stdin))
	}
	root.SilenceErrors = true
	root.SilenceUsage = true
	root.SetArgs(fullArgs)
	err = root.ExecuteContext(t.Context())
	return outBuf.String(), errBuf.String(), err
}

// pg6CheckpointDigest computes SHA-256 of the COSE Sig_structure for a
// checkpoint statement (for continuity claims in offline witness receipts).
func pg6CheckpointDigest(t *testing.T, statement []byte) []byte {
	t.Helper()
	var tag cbor.RawTag
	require.NoError(t, cbor.Unmarshal(statement, &tag))
	var parts []cbor.RawMessage
	require.NoError(t, cbor.Unmarshal(tag.Content, &parts))
	require.Len(t, parts, 4)
	var protected, payload []byte
	require.NoError(t, cbor.Unmarshal(parts[0], &protected))
	require.NoError(t, cbor.Unmarshal(parts[2], &payload))
	structure, err := cbor.Marshal([]any{"Signature1", protected, []byte{}, payload})
	require.NoError(t, err)
	sum := sha256.Sum256(structure)
	return sum[:]
}

// pg6MintWitnessReceipt builds a deterministic offline COSE_Sign1 witness
// receipt without network or system randomness.
func pg6MintWitnessReceipt(t *testing.T, entry []byte, key ed25519.PrivateKey, iat time.Time, continues ...[]byte) []byte {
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
	for _, stmt := range continues {
		msg.Headers.Protected[int64(-65538)] = []any{uint64(1), pg6CheckpointDigest(t, stmt)}
	}
	msg.Headers.Unprotected[int64(396)] = map[any]any{int64(-1): []any{proof}}
	msg.Payload = leaf[:]
	signer, err := cose.NewSigner(cose.AlgorithmEdDSA, key)
	require.NoError(t, err)
	require.NoError(t, msg.Sign(newPG3Reader("pg6-cose-receipt:"+hex.EncodeToString(entry)), nil, signer))
	msg.Payload = nil
	encoded, err := msg.MarshalCBOR()
	require.NoError(t, err)
	return encoded
}

// pg6WitnessReceiptEntry returns a JSON checkpoint.witnesses entry + matching
// witness directory JSON for statement signed by witnessKey.
func pg6WitnessReceiptEntry(t *testing.T, tsURL string, statement []byte, witnessKey ed25519.PrivateKey, iat time.Time) (receiptJSON, directoryJSON []byte) {
	t.Helper()
	rec, err := checkpoint.ParseRecord(statement)
	require.NoError(t, err)
	entry, err := rec.EntryHash()
	require.NoError(t, err)
	rcptBytes := pg6MintWitnessReceipt(t, entry, witnessKey, iat, statement)
	receiptJSON, err = json.Marshal(struct {
		TSURL      string `json:"ts_url"`
		EntryHash  string `json:"entry_hash"`
		ReceiptB64 string `json:"receipt_b64"`
		LeafIndex  int64  `json:"leaf_index"`
		TreeSize   int64  `json:"tree_size"`
	}{
		TSURL:      tsURL,
		EntryHash:  hex.EncodeToString(entry),
		ReceiptB64: base64.StdEncoding.EncodeToString(rcptBytes),
		LeafIndex:  0,
		TreeSize:   1,
	})
	require.NoError(t, err)
	directoryJSON, err = json.Marshal(struct {
		Witnesses []struct {
			Name     string   `json:"name"`
			Endpoint string   `json:"endpoint"`
			KeyIDs   []string `json:"key_ids"`
		} `json:"witnesses"`
	}{
		Witnesses: []struct {
			Name     string   `json:"name"`
			Endpoint string   `json:"endpoint"`
			KeyIDs   []string `json:"key_ids"`
		}{
			{
				Name:     "pg6-witness",
				Endpoint: tsURL,
				KeyIDs:   []string{pg3PubHex(witnessKey)},
			},
		},
	})
	require.NoError(t, err)
	return receiptJSON, directoryJSON
}

// pg6V0Deal holds a deterministic v0 deal session (either off-log on a SQLite
// book or legacy SQLite CLL) at fixed timestamps with zero wall-clock reads.
type pg6V0Deal struct {
	t       *testing.T
	dir     string
	dbPath  string
	dealID  string
	ownKey  ed25519.PrivateKey
	cpKey   ed25519.PrivateKey
	session *dealSession
	events  []sealedEvent
	now     time.Time
	closed  bool
}

func (d *pg6V0Deal) close() {
	d.t.Helper()
	if d.closed {
		return
	}
	d.closed = true
	require.NoError(d.t, d.session.close())
}

// pg6NewV0BookDeal constructs a deterministic x-deal-v0 deal on a SQLite shelf
// book (s.onBook=true, offLog=true while no in-log report exists), cutting a
// deterministic checkpoint at the last step's timestamp unless skipCut is true.
func pg6NewV0BookDeal(t *testing.T, label, dealID, role string, skipCut bool, extra ...dealEvent) *pg6V0Deal {
	t.Helper()
	cryptotest.SetGlobalRandom(t, pg6Seed("v0-book:"+label))
	ctx := t.Context()
	dir := t.TempDir()
	ownKey := pg3Ed25519Key("pg6-v0-own:" + label)
	cpKey := pg3Ed25519Key("pg6-v0-cp:" + label)
	ownSeed := pg6WriteFile(t, dir, "signing.seed", []byte(hex.EncodeToString(ownKey.Seed())))
	cpSeed := pg6WriteFile(t, dir, "checkpoint.seed", []byte(hex.EncodeToString(cpKey.Seed())))
	dbPath := filepath.Join(dir, "deal.db")
	ownPub := pg3Pub(ownKey)

	p := cli.Profile{
		Name:        "pg6-" + label,
		Type:        "sqlite",
		Namespace:   "deal",
		LogID:       "deal/cadence/" + label,
		Signing:     cli.Secret{File: ownSeed},
		TrustedKeys: []string{pg3PubHex(ownKey)},
	}
	p.Connection.Database = dbPath
	p.Checkpoint.Signing = cli.Secret{File: cpSeed}
	p.Checkpoint.TrustedKeys = []string{pg3PubHex(cpKey)}

	db, _, err := cli.SqliteConnection(p)
	require.NoError(t, err)
	for _, stmt := range append(dealIndexSchema, dealShelfSchema...) {
		_, err = db.ExecContext(ctx, stmt)
		require.NoError(t, err)
	}
	_, err = db.ExecContext(ctx, `INSERT OR REPLACE INTO deal_shelf (id, version, seen) VALUES (1, ?, 0)`, dealShelfVersion)
	require.NoError(t, err)
	secret := pg3Secret32("pg6-v0-secret:" + label)
	_, err = db.ExecContext(ctx, `INSERT INTO deal_store (id, secret) VALUES (1, ?)`, secret)
	require.NoError(t, err)
	dkey := dealprofile.DealKey(secret, dealID)
	_, err = db.ExecContext(ctx, `INSERT INTO deal_keys (deal_id, deal_key) VALUES (?, ?)`, dealID, dkey)
	require.NoError(t, err)

	originals, err := dealOriginals(p, db, []ed25519.PublicKey{ownPub})
	require.NoError(t, err)
	require.NoError(t, originals.Init(ctx))
	signer, err := evidencebook.NewEd25519Signer(ownKey)
	require.NoError(t, err)

	out := &pg6V0Deal{
		t:      t,
		dir:    dir,
		dbPath: dbPath,
		dealID: dealID,
		ownKey: ownKey,
		cpKey:  cpKey,
		now:    pg6BaseTime,
	}
	clock := func() time.Time { return out.now }
	shelf, err := evidencebook.OpenSQLiteShelf(ctx, evidencebook.ShelfConfig{
		Path:          dbPath,
		LockPath:      dbPath + ".deal.lock",
		Random:        newPG3Reader("pg6-v0-shelf:" + label),
		Operator:      "pg6-" + label,
		Developer:     "capsulectl-deal",
		Signer:        signer,
		CheckpointKey: cpKey,
		Originals:     originals,
		Now:           clock,
		AuthenticatedIndexes: func(string) []evidencebook.AuthenticatedIndex {
			return []evidencebook.AuthenticatedIndex{}
		},
	})
	require.NoError(t, err)

	dp := p
	dp.LogID = dealLogID(dealID)
	book, err := shelf.Open(ctx, dp.LogID)
	require.NoError(t, err)

	s := &dealSession{
		p:         p,
		dp:        dp,
		db:        db,
		key:       ownKey,
		keys:      []ed25519.PublicKey{ownPub},
		secret:    secret,
		dkey:      dkey,
		originals: originals,
		shelf:     shelf,
		book:      book,
		onBook:    true,
		unlock:    shelf.Release,
	}
	require.NoError(t, cli.MarkStoreOwned(ctx, db, Name, s))
	s.index = s.books()
	target, err := openOwnedTarget(ctx, dp, cli.UseRead, s)
	require.NoError(t, err)
	s.t = target
	out.session = s

	openEv := pg6OpenEvent(role)
	allSpecs := append([]dealEvent{openEv}, extra...)
	for i, ev := range allSpecs {
		at := pg6BaseTime.Add(time.Duration(i) * time.Minute)
		out.now = at
		fixed := pg3FixEvent(dealID, out.events, at, ev)
		req, _, rErr := s.stepRequest(out.events, fixed, dealCapsuleCurrent)
		require.NoError(t, rErr)
		ts, entry, bErr := s.bookStepEntry(out.events, fixed, req.Payload)
		require.NoError(t, bErr)
		entry.Fields = map[string]string{dealprofile.LocalField: entry.Fields[dealprofile.LocalField]}
		rec, aErr := s.appendBook(ctx, ts, req, entry)
		require.NoError(t, aErr)
		out.events = append(out.events, sealedEvent{
			CapsuleID: rec.RecordID,
			Digest:    rec.Header.PayloadCommitments[0],
			Sequence:  rec.Seq,
			Event:     fixed,
		})
	}
	if !skipCut {
		_, err = book.Checkpoint(ctx)
		require.NoError(t, err)
	}
	t.Cleanup(func() {
		if !out.closed {
			out.closed = true
			assert.NoError(t, s.close())
		}
	})
	return out
}

// pg6NewV0LegacyDeal constructs a deterministic legacy CLL x-deal-v0 deal
// (s.onBook=false, offLog=false) for testing dealSealReport / dealAssemble on
// legacy SQLite CLL logs.
func pg6NewV0LegacyDeal(t *testing.T, label, dealID, role string, cutCurrentCP bool, extra ...dealEvent) *pg6V0Deal {
	t.Helper()
	cryptotest.SetGlobalRandom(t, pg6Seed("v0-leg:"+label))
	ctx := t.Context()
	dir := t.TempDir()
	ownKey := pg3Ed25519Key("pg6-leg-own:" + label)
	cpKey := pg3Ed25519Key("pg6-leg-cp:" + label)
	ownSeed := pg6WriteFile(t, dir, "signing.seed", []byte(hex.EncodeToString(ownKey.Seed())))
	cpSeed := pg6WriteFile(t, dir, "checkpoint.seed", []byte(hex.EncodeToString(cpKey.Seed())))
	dbPath := filepath.Join(dir, "deal.db")
	ownPub := pg3Pub(ownKey)

	p := cli.Profile{
		Name:        "pg6-leg-" + label,
		Type:        "sqlite",
		Namespace:   "deal",
		LogID:       "deal/cadence/" + label,
		Signing:     cli.Secret{File: ownSeed},
		TrustedKeys: []string{pg3PubHex(ownKey)},
	}
	p.Connection.Database = dbPath
	p.Checkpoint.Signing = cli.Secret{File: cpSeed}
	p.Checkpoint.TrustedKeys = []string{pg3PubHex(cpKey)}

	db, _, err := cli.SqliteConnection(p)
	require.NoError(t, err)
	for _, stmt := range dealIndexSchema {
		_, err = db.ExecContext(ctx, stmt)
		require.NoError(t, err)
	}
	secret := pg3Secret32("pg6-leg-secret:" + label)
	_, err = db.ExecContext(ctx, `INSERT INTO deal_store (id, secret) VALUES (1, ?)`, secret)
	require.NoError(t, err)
	dkey := dealprofile.DealKey(secret, dealID)
	_, err = db.ExecContext(ctx, `INSERT INTO deal_keys (deal_id, deal_key) VALUES (?, ?)`, dealID, dkey)
	require.NoError(t, err)

	dp := p
	dp.LogID = dealLogID(dealID)
	target, err := cli.OpenTarget(ctx, dp, cli.UseInitialization)
	require.NoError(t, err)
	require.NoError(t, target.Artifacts.Init(ctx))

	s := &dealSession{
		p:      p,
		dp:     dp,
		db:     db,
		t:      target,
		key:    ownKey,
		keys:   []ed25519.PublicKey{ownPub},
		secret: secret,
		dkey:   dkey,
		index:  sqliteDealIndex{db},
		onBook: false,
	}

	out := &pg6V0Deal{
		t:       t,
		dir:     dir,
		dbPath:  dbPath,
		dealID:  dealID,
		ownKey:  ownKey,
		cpKey:   cpKey,
		session: s,
		now:     pg6BaseTime,
	}

	openEv := pg6OpenEvent(role)
	allSpecs := append([]dealEvent{openEv}, extra...)
	for i, ev := range allSpecs {
		at := pg6BaseTime.Add(time.Duration(i) * time.Minute)
		out.now = at
		fixed := pg3FixEvent(dealID, out.events, at, ev)
		req, digest, rErr := s.stepRequest(out.events, fixed, dealCapsuleCurrent)
		require.NoError(t, rErr)
		pub, pErr := s.publishRecord(ctx, target, req)
		require.NoError(t, pErr)
		localBytes, mErr := json.Marshal(fixed)
		require.NoError(t, mErr)
		_, iErr := db.ExecContext(ctx, `INSERT INTO deal_steps (deal_id, n, kind, capsule_id, record_digest, cll_sequence, local) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			dealID, fixed.N, fixed.Kind, pub.CapsuleID, digest, pub.Sequence, string(localBytes))
		require.NoError(t, iErr)
		out.events = append(out.events, sealedEvent{
			CapsuleID: pub.CapsuleID,
			Digest:    digest,
			Sequence:  pub.Sequence,
			Event:     fixed,
		})
	}
	if cutCurrentCP {
		// Cut a deterministic current-form checkpoint at out.now so inputs are
		// identical between deal/go/v0.51.0 and main.
		signer, sErr := checkpoint.NewEd25519Signer(cpKey)
		require.NoError(t, sErr)
		cfg := checkpoint.DefaultRunnerConfig(dp.LogID)
		cfg.LeafFormat = mmr.LeafFormatCLL02
		cfg.Cadence = checkpoint.Config{CadenceEntries: 1, CadenceAge: time.Second}
		runner, rErr := checkpoint.NewRunner(cfg, target.Log, signer)
		require.NoError(t, rErr)
		ran, cErr := runner.RunOnce(ctx, out.now)
		require.NoError(t, cErr)
		require.True(t, ran)
	}
	t.Cleanup(func() {
		if !out.closed {
			out.closed = true
			assert.NoError(t, s.close())
		}
	})
	return out
}

func pg6OpenEvent(role string) dealEvent {
	if role == dealRoleSeller {
		return dealEvent{
			Kind: "open",
			Open: &dealOpen{
				Type:    "sale",
				Channel: "web",
				Intent: dealIntent{
					Verbatim:      "sell one synthetic brass lamp for at least 40 USD",
					PartyRole:     dealRoleSeller,
					MinTotalMinor: pg3Int64Ptr(4000),
				},
				Who: dealWho{
					Name:   "Example Buyer",
					Domain: "buyer.example",
					Email:  "buyer@buyer.example",
					Phone:  "+1-555-010-2020",
				},
				Terms: dealTerms{
					Item:       "synthetic brass lamp",
					PriceMinor: pg3Int64Ptr(4500),
					Currency:   "USD",
				},
				Recourse: dealRecourse{
					Rail:       "card",
					Refundable: pg3BoolPtr(true),
				},
			},
		}
	}
	return dealEvent{
		Kind: "open",
		Open: &dealOpen{
			Type:    "purchase",
			Channel: "web",
			Intent: dealIntent{
				Verbatim:      "buy one synthetic brass lamp for at most 50 USD",
				PartyRole:     dealRoleBuyer,
				MaxTotalMinor: pg3Int64Ptr(5000),
				Allowed:       []string{"pay"},
			},
			Who: dealWho{
				Name:   "Kettle Shop",
				Domain: "kettle.example",
				Email:  "orders@kettle.example",
				Phone:  "+1-555-019-8877",
			},
			Terms: dealTerms{
				Item:       "synthetic brass lamp",
				PriceMinor: pg3Int64Ptr(4500),
				Currency:   "USD",
			},
			Recourse: dealRecourse{
				Rail:       "card",
				Refundable: pg3BoolPtr(true),
			},
		},
	}
}

// pg6BuildCurrentFormBundle assembles a deterministic single-record bundle with
// a current-form CLL-02 checkpoint (matching between v0.51.0 and main) for
// testing selfVerifyReport on non-earlier-form checkpoints.
func pg6BuildCurrentFormBundle(t *testing.T, label string) []byte {
	t.Helper()
	ctx := t.Context()
	dir := t.TempDir()
	ownKey := pg3Ed25519Key("pg6-cur-own:" + label)
	cpKey := pg3Ed25519Key("pg6-cur-cp:" + label)
	ownSeed := pg6WriteFile(t, dir, "signing.seed", []byte(hex.EncodeToString(ownKey.Seed())))
	cpSeed := pg6WriteFile(t, dir, "checkpoint.seed", []byte(hex.EncodeToString(cpKey.Seed())))
	dbPath := filepath.Join(dir, "cur.db")
	p := cli.Profile{
		Name:        "pg6-cur-" + label,
		Type:        "sqlite",
		Namespace:   "deal",
		LogID:       "deal/pg6-cur/" + label,
		Signing:     cli.Secret{File: ownSeed},
		TrustedKeys: []string{pg3PubHex(ownKey)},
	}
	p.Connection.Database = dbPath
	p.Checkpoint.Signing = cli.Secret{File: cpSeed}
	p.Checkpoint.TrustedKeys = []string{pg3PubHex(cpKey)}

	target, err := cli.OpenTarget(ctx, p, cli.UseInitialization)
	require.NoError(t, err)
	defer func() { _ = target.Close() }()
	require.NoError(t, target.Artifacts.Init(ctx))

	payload, err := canonical.JCS(map[string]any{"kind": "synthetic", "label": label})
	require.NoError(t, err)
	pub, err := target.Publish(ctx, cli.Request{
		Version: "capsule-seal-request/v1",
		Capsule: emit.Input{
			ActionID:   "pg6/" + label,
			ActionType: emit.ActionTypeFYI,
			Operator:   "pg6-" + label,
			Developer:  "capsulectl-deal",
			Timestamp:  pg6BaseTime,
		},
		Payload: payload,
	}, ownKey)
	require.NoError(t, err)
	signer, err := checkpoint.NewEd25519Signer(cpKey)
	require.NoError(t, err)
	cfg := checkpoint.DefaultRunnerConfig(p.LogID)
	cfg.LeafFormat = mmr.LeafFormatCLL02
	cfg.Cadence = checkpoint.Config{CadenceEntries: 1, CadenceAge: time.Second}
	runner, err := checkpoint.NewRunner(cfg, target.Log, signer)
	require.NoError(t, err)
	ran, err := runner.RunOnce(ctx, pg6BaseTime)
	require.NoError(t, err)
	require.True(t, ran)

	b, err := cli.AssembleBundle(ctx, target.Artifacts, target.Log, p.LogID, cli.BundleOptions{
		Root:           pub.CapsuleID,
		ClosureDepth:   0,
		Payloads:       "selected",
		WithDisclosure: true,
	})
	require.NoError(t, err)
	raw, err := json.Marshal(b)
	require.NoError(t, err)
	return raw
}

// pg6NewWitnessedNodeParty constructs a deterministic pg3Party whose shelf
// cadence trusts witnessKey (offline, zero network) so cadence.Witnessed
// verifies receipts minted with witnessKey.
func pg6NewWitnessedNodeParty(t *testing.T, keyPrefix, instanceLabel string, witnessKey ed25519.PrivateKey) *pg3Party {
	t.Helper()
	ctx := t.Context()
	dir := t.TempDir()
	ownKey := pg3Ed25519Key(keyPrefix + ":signing")
	cpKey := pg3Ed25519Key(keyPrefix + ":checkpoint")

	ownSeedPath := pg6WriteFile(t, dir, "signing.seed", []byte(hex.EncodeToString(ownKey.Seed())))
	cpSeedPath := pg6WriteFile(t, dir, "checkpoint.seed", []byte(hex.EncodeToString(cpKey.Seed())))
	dbPath := filepath.Join(dir, "deal.db")
	ownPub := pg3Pub(ownKey)

	p := cli.Profile{
		Name:        keyPrefix,
		Type:        "sqlite",
		Namespace:   "deal",
		LogID:       "deal/cadence/" + keyPrefix,
		Signing:     cli.Secret{File: ownSeedPath},
		TrustedKeys: []string{hex.EncodeToString(ownPub)},
	}
	p.Connection.Database = dbPath
	p.Checkpoint.Signing = cli.Secret{File: cpSeedPath}
	p.Checkpoint.TrustedKeys = []string{pg3PubHex(cpKey)}
	p.Checkpoint.Endpoint = "https://witness.example"
	p.Checkpoint.PublicKey = pg3PubHex(witnessKey)

	db, _, err := cli.SqliteConnection(p)
	require.NoError(t, err)
	for _, stmt := range append(dealIndexSchema, dealShelfSchema...) {
		_, err = db.ExecContext(ctx, stmt)
		require.NoError(t, err)
	}
	_, err = db.ExecContext(ctx, `INSERT OR REPLACE INTO deal_shelf (id, version, seen) VALUES (1, ?, 0)`, dealShelfVersion)
	require.NoError(t, err)
	secret := pg3Secret32(keyPrefix)
	_, err = db.ExecContext(ctx, `INSERT INTO deal_store (id, secret) VALUES (1, ?)`, secret)
	require.NoError(t, err)

	originals, err := dealOriginals(p, db, []ed25519.PublicKey{ownPub})
	require.NoError(t, err)
	require.NoError(t, originals.Init(ctx))
	signer, err := evidencebook.NewEd25519Signer(ownKey)
	require.NoError(t, err)

	party := &pg3Party{
		t:      t,
		name:   keyPrefix,
		dir:    dir,
		ownKey: ownKey,
		cpKey:  cpKey,
		now:    pg3BaseTime,
	}
	clock := func() time.Time { return party.now }
	shelf, err := evidencebook.OpenSQLiteShelf(ctx, evidencebook.ShelfConfig{
		Path:          dbPath,
		LockPath:      dbPath + ".deal.lock",
		Random:        newPG3Reader("shelf:" + keyPrefix + ":" + instanceLabel),
		Operator:      keyPrefix,
		Developer:     "capsulectl-deal",
		Signer:        signer,
		CheckpointKey: cpKey,
		Originals:     originals,
		Now:           clock,
		AuthenticatedIndexes: func(string) []evidencebook.AuthenticatedIndex {
			return []evidencebook.AuthenticatedIndex{}
		},
	})
	require.NoError(t, err)

	s := &dealSession{
		p:         p,
		dp:        p,
		db:        db,
		key:       ownKey,
		keys:      []ed25519.PublicKey{ownPub},
		secret:    secret,
		dkey:      dealprofile.DealKey(secret, pg6DealID),
		originals: originals,
		shelf:     shelf,
		unlock:    shelf.Release,
	}
	require.NoError(t, cli.MarkStoreOwned(ctx, db, Name, s))
	s.index = s.books()
	_, _, err = s.cadenceOf(ctx)
	require.NoError(t, err)
	party.session = s

	t.Cleanup(func() {
		if !party.closed {
			party.closed = true
			assert.NoError(t, s.close())
		}
	})
	return party
}

// pg6MarkShelf marks a pg3Party's SQLite database as migrated onto the deal
// shelf so CLI commands using openDealStoreRead / openDealSession accept it.
func pg6MarkShelf(t *testing.T, p *pg3Party) {
	t.Helper()
	ctx := t.Context()
	for _, stmt := range dealShelfSchema {
		_, err := p.session.db.ExecContext(ctx, stmt)
		require.NoError(t, err)
	}
	_, err := p.session.db.ExecContext(ctx, `INSERT OR REPLACE INTO deal_shelf (id, version, seen) VALUES (1, ?, 0)`, dealShelfVersion)
	require.NoError(t, err)
}

// pg6StoreNodeBookOfflineReceipt stores an offline witness receipt for the
// node party's latest cadence tick directly via cadence.Witnessed.
func pg6StoreNodeBookOfflineReceipt(t *testing.T, p *pg3Party, witnessKey ed25519.PrivateKey, iat time.Time) {
	t.Helper()
	ctx := t.Context()
	c, _, err := p.session.cadenceOf(ctx)
	require.NoError(t, err)
	tick, ok, err := c.Last(ctx)
	require.NoError(t, err)
	require.True(t, ok, "expected a cadence tick before witnessing")
	rec, err := checkpoint.ParseRecord(tick.Checkpoint)
	require.NoError(t, err)
	entry, err := rec.EntryHash()
	require.NoError(t, err)
	rcptBytes := pg6MintWitnessReceipt(t, entry, witnessKey, iat, tick.Checkpoint)
	chk, err := c.Witnessed(ctx, tick.N, evidencebook.WitnessReceipt{
		TSURL:     strings.TrimRight(p.session.p.Checkpoint.Endpoint, "/"),
		EntryHash: hex.EncodeToString(entry),
		Receipt:   rcptBytes,
		LeafIndex: 0,
		TreeSize:  1,
	})
	require.NoError(t, err)
	require.Equal(t, evidencebook.WitnessVerified, chk.State, "offline witness receipt must verify: %+v", chk)
}

// pg6MLDSACOSEKeyHex encodes a synthetic ML-DSA COSE_Key (kty AKP=7) as hex.
func pg6MLDSACOSEKeyHex(t *testing.T, alg int64, pub []byte) string {
	t.Helper()
	raw, err := cbor.Marshal(map[int64]any{1: int64(7), 3: alg, -1: pub})
	require.NoError(t, err)
	return hex.EncodeToString(raw)
}

// pg6FakeMLDSASigner is a deterministic minimal signing identity check helper
// only for triggering s.identity != nil refusal paths in deal_report.go /
// deal_sealed_report.go (never signs anything in those refusals).
func pg6SyntheticCOSEKey(t *testing.T, label string) (string, cosekey.Key) {
	t.Helper()
	pub := make([]byte, 1952)
	_, err := io.ReadFull(newPG3Reader("pg6-mldsa65-pub:"+label), pub)
	require.NoError(t, err)
	hexKey := pg6MLDSACOSEKeyHex(t, -49, pub)
	keys, err := cli.ParseCOSEKeys([]string{hexKey})
	require.NoError(t, err)
	require.Len(t, keys, 1)
	return hexKey, keys[0]
}

// pg6SuppliedConfirmationEmail loads the synthetic confirmation.eml vector
// with its supplied key and DMARC records (zero DNS / zero network).
func pg6SuppliedConfirmationEmail(t *testing.T) *merchantEmail {
	t.Helper()
	ev := &dealEvidence{About: "merchant confirmation", Source: "email"}
	err := attachEmail(ev,
		filepath.Join("testdata", "deal", "merchant-email", "confirmation.eml"),
		filepath.Join("testdata", "deal", "merchant-email", "key-record.txt"),
		filepath.Join("testdata", "deal", "merchant-email", "dmarc-record.txt"),
	)
	require.NoError(t, err)
	require.NotNil(t, ev.Email)
	return ev.Email
}
