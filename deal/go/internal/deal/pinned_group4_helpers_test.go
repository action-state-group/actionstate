// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/cryptotest"
	"time"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	emit "github.com/action-state-group/capsule-evidence/go"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/checkpointed-local-log/go/checkpoint"
	"github.com/action-state-group/checkpointed-local-log/go/cll"
	"github.com/action-state-group/checkpointed-local-log/go/witness"
	"github.com/fxamacker/cbor/v2"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/veraison/go-cose"
)

// Shared helpers for Group 4 fixed-byte characterization tests (actionstate#4054):
//   - deal_v1_settle.go, deal_v1_settlement.go
//   - deal_settlement.go, deal_settlement_amount.go, deal_settlement_lightning.go
//   - deal_cadence.go
//   - deal_v1_merchant_order.go, deal_payload_hash.go
//
// Expected files under testdata/pinned/group4/ are generated offline from
// `git archive deal/go/v0.51.0` when PINNED_GROUP4_OUT is set. Normal test runs
// only read the stored expected files and compare byte-for-byte.
//
// Helper names use the pg4 prefix so this branch can merge independently of
// PR #4168 (pg3 helpers). No network, no unseeded system randomness, and no
// patched package functions (nomonkeypatch = 0) are used. Any value that still
// comes from the wall clock (cli.Clock or dealDeliverNow) is validated for its
// exact RFC3339 format before normalization and listed in README.md and the PR.

const (
	pg4Dir             = "testdata/pinned/group4"
	pg4DealID          = "deal-1122334455667788"
	pg4OtherDealID     = "deal-8877665544332211"
	pg4PackDigest      = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	pg4WallPlaceholder = "<wall-clock-rfc3339>"

	// Synthetic dummy hex values for Lightning tests (no real payment or preimage).
	// pg4SynthPayHash is SHA-256(bytes(pg4SynthPreimage)).
	pg4SynthPreimage = "abababababababababababababababababababababababababababababababab"
	pg4SynthPayHash  = "9a2db2e23f1504cd056606553ac049c5e718e8f9ce9233876df1a7a1821af885"
	pg4SynthNodeID   = "02a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5c6d7e8f90"
	pg4SynthNodeID2  = "03cdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcd"

	// Synthetic x402 constants (RFC 2606 / dummy EVM addresses & tx hash).
	pg4X402Network = "eip155:8453"
	pg4X402Asset   = "0x833589fCD6eDb6E08f4c7C32D4f71b54bdA02913"
	pg4X402USDC    = "eip155:8453/erc20:0x833589fcd6edb6e08f4c7c32d4f71b54bda02913"
	pg4X402PayTo   = "0x1111111111111111111111111111111111111aaa"
	pg4X402Payer   = "0x2222222222222222222222222222222222222bbb"
	pg4X402Tx      = "0x5A1F00000000000000000000000000000000000000000000000000000000C3D2"
)

var (
	// pg4BaseTime is fixed in early 2026 (safely in the past relative to wall
	// clock) so --observed-at checks, offer windows, and staleness comparisons
	// produce deterministic answers without patching cli.Clock.
	pg4BaseTime    = time.Date(2026, 2, 10, 12, 0, 0, 0, time.UTC)
	pg4FutureTime  = time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC)
	pg4AtomicTmpRE = regexp.MustCompile(`\.capsule-[0-9]+`)
)

type pg4CounterReader struct {
	label   string
	counter uint64
	buf     []byte
}

func newPG4Reader(label string) io.Reader {
	return &pg4CounterReader{label: label}
}

func (r *pg4CounterReader) Read(p []byte) (int, error) {
	n := 0
	for n < len(p) {
		if len(r.buf) == 0 {
			var block [8]byte
			binary.BigEndian.PutUint64(block[:], r.counter)
			r.counter++
			h := sha256.New()
			_, _ = h.Write([]byte(r.label))
			_, _ = h.Write(block[:])
			r.buf = h.Sum(nil)
		}
		k := copy(p[n:], r.buf)
		r.buf = r.buf[k:]
		n += k
	}
	return n, nil
}

func pg4Seed(label string) uint64 {
	sum := sha256.Sum256([]byte("pinned-group4-seed:" + label))
	return binary.BigEndian.Uint64(sum[:8])
}

func pg4Ed25519Key(label string) ed25519.PrivateKey {
	seed := sha256.Sum256([]byte("pinned-group4-key:" + label))
	return ed25519.NewKeyFromSeed(seed[:])
}

func pg4Pub(k ed25519.PrivateKey) ed25519.PublicKey {
	pub, ok := k.Public().(ed25519.PublicKey)
	if !ok {
		panic("ed25519 public key type assertion failed")
	}
	return pub
}

func pg4PubHex(k ed25519.PrivateKey) string {
	return hex.EncodeToString(pg4Pub(k))
}

func pg4Secret32(label string) []byte {
	sum := sha256.Sum256([]byte("pinned-group4-secret:" + label))
	return sum[:]
}

func pg4Hex32(label string) string {
	sum := sha256.Sum256([]byte("pinned-group4-hex:" + label))
	return hex.EncodeToString(sum[:])
}

func pg4SHA256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func pg4Int64Ptr(v int64) *int64    { return &v }
func pg4IntPtr(v int) *int          { return &v }
func pg4BoolPtr(v bool) *bool       { return &v }
func pg4StringPtr(v string) *string { return &v }

func pg4Marshal(t *testing.T, v any) []byte {
	t.Helper()
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	require.NoError(t, enc.Encode(v))
	return buf.Bytes()
}

func pg4JCS(t *testing.T, v any) (string, string) {
	t.Helper()
	raw, err := json.Marshal(v)
	require.NoError(t, err)
	return pg4RawJCS(t, raw)
}

func pg4RawJCS(t *testing.T, raw []byte) (string, string) {
	t.Helper()
	pg4RequireUniqueJSONKeys(t, raw)
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var generic any
	require.NoError(t, dec.Decode(&generic))
	var extra any
	require.ErrorIs(t, dec.Decode(&extra), io.EOF, "unexpected trailing JSON after first value")
	jcs, err := canonical.JCS(generic)
	require.NoError(t, err)
	return string(jcs), cli.BytesDigest(jcs)
}

func pg4RequireUniqueJSONKeys(t *testing.T, raw []byte) {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	pg4CheckJSONValueUniqueKeys(t, dec)
	_, err := dec.Token()
	require.ErrorIs(t, err, io.EOF, "unexpected trailing tokens in JSON")
}

func pg4CheckJSONValueUniqueKeys(t *testing.T, dec *json.Decoder) {
	t.Helper()
	tok, err := dec.Token()
	require.NoError(t, err)
	delim, ok := tok.(json.Delim)
	if !ok {
		return
	}
	switch delim {
	case '{':
		seen := map[string]bool{}
		for dec.More() {
			kTok, kErr := dec.Token()
			require.NoError(t, kErr)
			key, ok := kTok.(string)
			require.True(t, ok, "expected JSON object key string")
			require.False(t, seen[key], "duplicate JSON object key %q", key)
			seen[key] = true
			pg4CheckJSONValueUniqueKeys(t, dec)
		}
		endTok, endErr := dec.Token()
		require.NoError(t, endErr)
		require.Equal(t, json.Delim('}'), endTok)
	case '[':
		for dec.More() {
			pg4CheckJSONValueUniqueKeys(t, dec)
		}
		endTok, endErr := dec.Token()
		require.NoError(t, endErr)
		require.Equal(t, json.Delim(']'), endTok)
	}
}

func pg4Compare(t *testing.T, name string, got []byte) {
	t.Helper()
	pg4CompareEnv(t, "PINNED_GROUP4_OUT", name, got)
}

func pg4CompareMain(t *testing.T, name string, got []byte) {
	t.Helper()
	pg4CompareEnv(t, "PINNED_GROUP4_MAIN_OUT", name, got)
}

func pg4CompareEnv(t *testing.T, envVar, name string, got []byte) {
	t.Helper()
	fixturePath := filepath.Join(pg4Dir, name)
	if outDir := os.Getenv(envVar); outDir != "" {
		outInfo, err := os.Stat(outDir)
		require.NoError(t, err)
		if fixInfo, err := os.Stat(pg4Dir); err == nil {
			require.False(t, os.SameFile(outInfo, fixInfo), "%s must not point to %s", envVar, pg4Dir)
		}
		require.NoError(t, os.WriteFile(filepath.Join(outDir, name), got, 0o644))
		return
	}
	want, readErr := os.ReadFile(fixturePath)
	require.NoError(t, readErr, "missing expected file %s", fixturePath)
	assert.Equal(t, string(want), string(got), name)
}

func pg4ErrInfo(err error) (kind, text, safe string) {
	if err == nil {
		return "", "", ""
	}
	var cr *codedRefusal
	switch {
	case errors.As(err, &cr):
		kind = "codedRefusal:" + cr.code
	case errors.Is(err, cli.ErrInput):
		kind = "ErrInput"
	case errors.Is(err, cli.ErrConflict):
		kind = "ErrConflict"
	case errors.Is(err, evidencebook.ErrCorrupt):
		kind = "ErrCorrupt"
	case errors.Is(err, evidencebook.ErrRefused):
		kind = "ErrRefused"
	case errors.Is(err, evidencebook.ErrNotFound):
		kind = "ErrNotFound"
	case errors.Is(err, cli.ErrBundleInvalid):
		kind = "ErrBundleInvalid"
	default:
		kind = "other"
	}
	return kind, err.Error(), cli.SafeError(err)
}

func pg4NormPath(s string, dirs ...string) string {
	for _, d := range dirs {
		if d != "" {
			s = strings.ReplaceAll(s, d, "<tmp>")
		}
	}
	return pg4AtomicTmpRE.ReplaceAllString(s, ".capsule-<tmp>")
}

// pg4CheckRFC3339UTC validates that s is a canonical UTC RFC3339 timestamp
// ("2006-01-02T15:04:05Z") and returns pg4WallPlaceholder.
func pg4CheckRFC3339UTC(t *testing.T, s string) string {
	t.Helper()
	ts, err := time.Parse(time.RFC3339, s)
	require.NoError(t, err, "expected RFC3339 wall-clock timestamp, got %q", s)
	require.Equal(t, ts.UTC().Format(time.RFC3339), s, "expected UTC RFC3339 timestamp, got %q", s)
	return pg4WallPlaceholder
}

// pg4CheckRFC3339InWindow validates that s is a canonical UTC RFC3339 timestamp
// lying within [lo, hi] (inclusive) and returns the parsed time and placeholder.
func pg4CheckRFC3339InWindow(t *testing.T, s string, lo, hi time.Time) (time.Time, string) {
	t.Helper()
	ts, err := time.Parse(time.RFC3339, s)
	require.NoError(t, err, "expected RFC3339 wall-clock timestamp, got %q", s)
	require.Equal(t, ts.UTC().Format(time.RFC3339), s, "expected UTC RFC3339 timestamp, got %q", s)
	require.False(t, ts.Before(lo), "wall-clock timestamp %s is before window start %s", s, lo.UTC().Format(time.RFC3339))
	require.False(t, ts.After(hi), "wall-clock timestamp %s is after window end %s", s, hi.UTC().Format(time.RFC3339))
	return ts, pg4WallPlaceholder
}

// pg4MaskTopWallClockWindow validates each named top-level string member of a
// JSON object as UTC RFC3339 within [lo, hi], replaces it with
// pg4WallPlaceholder, and returns canonical JCS, its SHA-256, and the parsed
// timestamps by key.
func pg4MaskTopWallClockWindow(t *testing.T, raw []byte, lo, hi time.Time, keys ...string) (string, string, map[string]time.Time) {
	t.Helper()
	pg4RequireUniqueJSONKeys(t, raw)
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var generic any
	require.NoError(t, dec.Decode(&generic))
	obj, ok := generic.(map[string]any)
	require.True(t, ok, "expected top-level JSON object")
	parsed := make(map[string]time.Time, len(keys))
	for _, k := range keys {
		val, present := obj[k]
		if !present {
			continue
		}
		str, isStr := val.(string)
		require.True(t, isStr, "expected string for wall-clock key %q", k)
		ts, ph := pg4CheckRFC3339InWindow(t, str, lo, hi)
		parsed[k] = ts
		obj[k] = ph
	}
	jcs, err := canonical.JCS(obj)
	require.NoError(t, err)
	return string(jcs), cli.BytesDigest(jcs), parsed
}

// pg4NormURL replaces a local httptest.Server URL with a deterministic
// placeholder so loopback port numbers never leak into expected bytes.
func pg4NormURL(s, srvURL string) string {
	if srvURL == "" {
		return s
	}
	return strings.ReplaceAll(s, srvURL, "https://127.0.0.1:<port>")
}

// pg4StartMockWitnessRouter starts an in-process loopback HTTPS server speaking
// the witness.Client.Submit JSON protocol across named route prefixes
// (POST /<route>/checkpoints) plus a read-only counter endpoint
// (GET /<route>/count), and writes its leaf certificate to a temporary PEM
// file suitable for SSL_CERT_FILE in a child test process. Zero external
// network and zero package-variable patching (nomonkeypatch clean).
func pg4StartMockWitnessRouter(t *testing.T, witnessKey ed25519.PrivateKey, iat time.Time, handlers map[string]func(call int, stmt []byte) (int, string)) (srvURL, certPEMPath string, callsOf func(route string) int64) {
	t.Helper()
	var mu sync.Mutex
	counts := map[string]int64{}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/count") {
			route := strings.TrimPrefix(strings.TrimSuffix(r.URL.Path, "/count"), "/")
			mu.Lock()
			c := counts[route]
			mu.Unlock()
			w.Header().Set("Content-Type", "text/plain")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(strconv.FormatInt(c, 10)))
			return
		}
		if r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, "/checkpoints") {
			http.Error(w, "unexpected route", http.StatusNotFound)
			return
		}
		route := strings.TrimPrefix(strings.TrimSuffix(r.URL.Path, "/checkpoints"), "/")
		mu.Lock()
		counts[route]++
		n := int(counts[route])
		mu.Unlock()

		stmt, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		status, errBody := http.StatusOK, ""
		if h := handlers[route]; h != nil {
			status, errBody = h(n, stmt)
		}
		if status != http.StatusOK {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(errBody))
			return
		}
		rec, err := checkpoint.ParseRecord(stmt)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		entry, err := rec.EntryHash()
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		receiptBytes, err := pg4MintReceiptAtErr(entry, witnessKey, iat, stmt)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		resp, err := json.Marshal(struct {
			ReceiptB64      string `json:"receipt_b64"`
			EntryHash       string `json:"entry_hash"`
			EntryHashScheme string `json:"entry_hash_scheme"`
			LeafIndex       int64  `json:"leaf_index"`
			TreeSize        int64  `json:"tree_size"`
		}{
			ReceiptB64:      base64.StdEncoding.EncodeToString(receiptBytes),
			EntryHash:       hex.EncodeToString(entry),
			EntryHashScheme: witness.EntryHashSchemeCheckpointDigest,
			LeafIndex:       0,
			TreeSize:        1,
		})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(resp)
	}))
	t.Cleanup(srv.Close)

	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})
	certPEMPath = pg4WriteTempFile(t, t.TempDir(), "mock-witness-ca.pem", pemBytes)
	callsOf = func(route string) int64 {
		mu.Lock()
		defer mu.Unlock()
		return counts[route]
	}
	return srv.URL, certPEMPath, callsOf
}

func pg4WriteTempFile(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(p, data, 0o600))
	return p
}

// pg4NewJSONCommand returns a cobra.Command configured for JSON output via
// cli.Output (with stdout/stderr buffers and optional stdin).
func pg4NewJSONCommand(t *testing.T, stdin string) (*cobra.Command, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	t.Setenv("CAPSULECTL_JSON", "1")
	cmd := &cobra.Command{Use: "test"}
	var outBuf, errBuf bytes.Buffer
	cmd.SetOut(&outBuf)
	cmd.SetErr(&errBuf)
	if stdin != "" {
		cmd.SetIn(strings.NewReader(stdin))
	}
	cmd.SetContext(t.Context())
	return cmd, &outBuf, &errBuf
}

// pg4Party owns an isolated synthetic profile, SQLite shelf, dealStore, and
// fixed clock without touching global cli.Clock or network.
type pg4Party struct {
	t       *testing.T
	name    string
	dir     string
	session *dealSession
	ownKey  ed25519.PrivateKey
	cpKey   ed25519.PrivateKey
	now     time.Time
	closed  bool
}

func (p *pg4Party) close() {
	p.t.Helper()
	if p.closed {
		return
	}
	p.closed = true
	require.NoError(p.t, p.session.close())
}

type pg4WitnessOpts struct {
	endpoint    string
	pubHex      string
	interval    string
	jitter      string
	pad         uint64
	skipCadence bool
}

func newPG4Party(t *testing.T, keyPrefix, instanceLabel string, migrate bool) *pg4Party {
	t.Helper()
	return newPG4PartyOpts(t, keyPrefix, instanceLabel, migrate, nil)
}

func newPG4PartyOpts(t *testing.T, keyPrefix, instanceLabel string, migrate bool, wopts *pg4WitnessOpts) *pg4Party {
	t.Helper()
	ctx := t.Context()
	dir := t.TempDir()
	ownKey := pg4Ed25519Key(keyPrefix + ":signing")
	cpKey := pg4Ed25519Key(keyPrefix + ":checkpoint")

	ownSeedPath := filepath.Join(dir, "signing.seed")
	cpSeedPath := filepath.Join(dir, "checkpoint.seed")
	dbPath := filepath.Join(dir, "deal.db")
	require.NoError(t, os.WriteFile(ownSeedPath, []byte(hex.EncodeToString(ownKey.Seed())), 0o600))
	require.NoError(t, os.WriteFile(cpSeedPath, []byte(hex.EncodeToString(cpKey.Seed())), 0o600))

	ownPub := pg4Pub(ownKey)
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
	p.Checkpoint.TrustedKeys = []string{pg4PubHex(cpKey)}
	if wopts != nil {
		p.Checkpoint.Endpoint = wopts.endpoint
		p.Checkpoint.PublicKey = wopts.pubHex
		p.Cadence.Interval = wopts.interval
		p.Cadence.Jitter = wopts.jitter
		p.Cadence.PadBucket = wopts.pad
	}

	db, _, err := cli.SqliteConnection(p)
	require.NoError(t, err)
	for _, stmt := range dealIndexSchema {
		_, err = db.ExecContext(ctx, stmt)
		require.NoError(t, err)
	}
	secret := pg4Secret32(keyPrefix)
	_, err = db.ExecContext(ctx, `INSERT INTO deal_store (id, secret) VALUES (1, ?)`, secret)
	require.NoError(t, err)

	if migrate {
		for _, stmt := range dealShelfSchema {
			_, err = db.ExecContext(ctx, stmt)
			require.NoError(t, err)
		}
		_, err = db.ExecContext(ctx, `INSERT OR IGNORE INTO deal_shelf (id, version, seen) VALUES (1, ?, 0)`, dealShelfVersion)
		require.NoError(t, err)
	}
	originals, err := dealOriginals(p, db, []ed25519.PublicKey{ownPub})
	require.NoError(t, err)
	require.NoError(t, originals.Init(ctx))

	signer, err := evidencebook.NewEd25519Signer(ownKey)
	require.NoError(t, err)

	party := &pg4Party{
		t:      t,
		name:   keyPrefix,
		dir:    dir,
		ownKey: ownKey,
		cpKey:  cpKey,
		now:    pg4BaseTime,
	}
	clock := func() time.Time { return party.now }

	v1Prof := &xdealv1.ReceiveProfile{}
	shelf, err := evidencebook.OpenSQLiteShelf(ctx, evidencebook.ShelfConfig{
		Path:          dbPath,
		LockPath:      dbPath + ".deal.lock",
		Receive:       evidencebook.ReceiveConfig{Profile: v1Prof},
		Random:        newPG4Reader("shelf:" + keyPrefix + ":" + instanceLabel),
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
	v1Prof.Shelf = shelf

	st, err := dealapi.Open(ctx, dealapi.Config{
		Shelf:          shelf,
		DB:             db,
		SigningKey:     ownPub,
		CheckpointKey:  pg4Pub(cpKey),
		ShelfLogID:     p.LogID,
		Now:            clock,
		Random:         newPG4Reader("dealstore:" + keyPrefix + ":" + instanceLabel),
		ReceiveProfile: v1Prof,
	})
	require.NoError(t, err)

	s := &dealSession{
		p:         p,
		dp:        p,
		db:        db,
		key:       ownKey,
		keys:      []ed25519.PublicKey{ownPub},
		secret:    secret,
		dkey:      dealprofile.DealKey(secret, pg4DealID),
		originals: originals,
		shelf:     shelf,
		store:     st,
		v1Profile: v1Prof,
		unlock:    shelf.Release,
		v1:        true,
	}
	require.NoError(t, cli.MarkStoreOwned(ctx, db, Name, s))
	s.index = s.books()

	// Build cadence via cadenceOf so witness directory, WitnessIDs, and
	// StatusProvider match production wiring (unless the caller opens its own
	// cadence with a custom StatusProvider or empty witness directory).
	if wopts == nil || !wopts.skipCadence {
		cadence, _, err := s.cadenceOf(ctx)
		require.NoError(t, err)
		if migrate {
			require.NoError(t, cadence.Migrate(ctx, party.now))
		}
	}

	party.session = s
	t.Cleanup(func() {
		if !party.closed {
			party.closed = true
			_ = s.close()
		}
	})
	return party
}

// pg4RunCLI closes p's in-process session lock, writes p's profile into an
// isolated XDG_CONFIG_HOME directory, and executes the real dealCommands() tree.
func pg4RunCLI(t *testing.T, p *pg4Party, stdin string, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	p.close()
	return pg4RunCLIProfile(t, p.session.p, stdin, args...)
}

func pg4RunCLIProfile(t *testing.T, prof cli.Profile, stdin string, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	cfgDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfgDir)
	t.Setenv("CAPSULECTL_JSON", "1")
	require.NoError(t, cli.SaveProfile(prof, false))

	root := cli.NewCommandWith(dealCommands())
	var outBuf, errBuf bytes.Buffer
	root.SetOut(&outBuf)
	root.SetErr(&errBuf)
	if stdin != "" {
		root.SetIn(strings.NewReader(stdin))
	}
	root.SilenceErrors = true
	root.SilenceUsage = true
	fullArgs := append([]string{"--profile", prof.Name, "deal"}, args...)
	root.SetArgs(fullArgs)
	err = root.ExecuteContext(t.Context())
	return outBuf.String(), errBuf.String(), err
}

// pg4Admit seals a synthetic GO admission record in p's store for dealID.
func pg4Admit(t *testing.T, p *pg4Party, dealID, packDigest, label string, rows []string) string {
	t.Helper()
	type admitDoc struct {
		Outcome    string   `json:"outcome"`
		Tier       string   `json:"tier"`
		Rows       []string `json:"rows"`
		Asks       []string `json:"asks"`
		PackDigest string   `json:"pack_digest"`
		CardDigest string   `json:"card_digest"`
		Answers    []string `json:"answers"`
		Nonce      string   `json:"nonce"`
	}
	type packDoc struct {
		ID     string `json:"id"`
		Digest string `json:"digest"`
	}
	type rowDoc struct {
		Row string `json:"row"`
	}
	type engineDoc struct {
		Verdict    string   `json:"verdict"`
		Tier       string   `json:"tier"`
		Rows       []rowDoc `json:"rows"`
		Pack       packDoc  `json:"pack"`
		Admit      admitDoc `json:"admit"`
		AdmitsDeal bool     `json:"admits_deal"`
	}
	rowDocs := make([]rowDoc, len(rows))
	for i, r := range rows {
		rowDocs[i] = rowDoc{Row: r}
	}
	raw, err := json.Marshal(engineDoc{
		Verdict: "GO",
		Tier:    "standard",
		Rows:    rowDocs,
		Pack:    packDoc{ID: "example-baseline", Digest: packDigest},
		Admit: admitDoc{
			Outcome:    "GO",
			Tier:       "standard",
			Rows:       rows,
			Asks:       []string{},
			PackDigest: packDigest,
			CardDigest: pg4Hex32("card:" + label),
			Answers:    []string{},
			Nonce:      pg4Hex32("admit-nonce:" + label),
		},
		AdmitsDeal: true,
	})
	require.NoError(t, err)
	adm, err := dealapi.ParseAdmission(raw, p.now)
	require.NoError(t, err)
	digest, err := p.session.store.Admit(t.Context(), dealID, adm)
	require.NoError(t, err)
	return digest
}

// pg4V1Handshake holds a deterministically constructed two-party (or no-layer)
// x-deal-v1 deal at fixed timestamps with zero wall-clock reads.
type pg4V1Handshake struct {
	buyer          *pg4Party
	seller         *pg4Party
	dealID         string
	offerPath      string
	offerPair      []byte
	offerDigest    string
	offerCapsuleID string
	buyerAgree     []byte
	sellerAgree    []byte
	buyerCheck     string
	buyerCheckID   string
}

func pg4PaymentOfferInput(toKeyHex string, amountMinor int64, currency string, recomputed bool, extraRows []xdealv1.Row, named map[string]xdealv1.Named) xdealv1.ProposeBody {
	owed, _ := json.Marshal(struct {
		AmountMinor int64  `json:"amount_minor"`
		Currency    string `json:"currency"`
	}{AmountMinor: amountMinor, Currency: currency})
	rows := []xdealv1.Row{
		{
			ID:         "paid_as_agreed",
			OwedBy:     xdealv1.RoleBuyer,
			Owed:       owed,
			Recomputed: recomputed,
			Due:        xdealv1.Date{At: "2026-02-12T23:59:59Z"},
			WindowEnd:  xdealv1.Date{At: "2026-02-15T23:59:59Z"},
		},
	}
	rows = append(rows, extraRows...)
	if named == nil {
		named = map[string]xdealv1.Named{}
	}
	toField := xdealv1.NullOf[string]()
	if toKeyHex != "" {
		toField = xdealv1.Some(toKeyHex)
	}
	return xdealv1.ProposeBody{
		Role: xdealv1.RoleBuyer,
		To:   toField,
		Terms: dealprofile.Terms{
			Item:       "lamp",
			PriceMinor: pg4Int64Ptr(amountMinor),
			Currency:   currency,
		},
		PackDigest:  pg4PackDigest,
		AgreeBy:     "2026-02-11T10:00:00Z",
		TermsRows:   xdealv1.TermsRows{Rows: rows, Named: named},
		Adjudicator: xdealv1.NullOf[xdealv1.Adjudicator](),
		Forums:      []string{},
		Witnesses:   []xdealv1.Witness{},
	}
}

// pg4SetupV1Deal creates a buyer (and optionally seller) party with an agreed
// x-deal-v1 deal (both sides agreed when noLayer is false, or buyer-only when
// noLayer is true). If skipBuyerAgree is true (only when !noLayer), only the
// seller agrees (useful for "not_started" / "no agreement of yours" tests).
func pg4SetupV1Deal(t *testing.T, label string, amountMinor int64, currency string, recomputed, noLayer, skipBuyerAgree bool, extraRows []xdealv1.Row, named map[string]xdealv1.Named) *pg4V1Handshake {
	t.Helper()
	ctx := t.Context()
	cryptotest.SetGlobalRandom(t, pg4Seed("v1deal:"+label))

	buyer := newPG4Party(t, "pg4-buyer", label, true)
	var seller *pg4Party
	toKey := ""
	if !noLayer {
		seller = newPG4Party(t, "pg4-seller", label, true)
		toKey = pg4PubHex(seller.ownKey)
	}

	body := pg4PaymentOfferInput(toKey, amountMinor, currency, recomputed, extraRows, named)
	rowIDs := make([]string, 0, len(body.TermsRows.Rows))
	for _, r := range body.TermsRows.Rows {
		rowIDs = append(rowIDs, r.ID)
	}

	offered, err := buyer.session.store.Offer(ctx, body, "offer:"+label)
	require.NoError(t, err)
	require.NoError(t, buyer.session.store.MarkWritten(ctx, offered))
	dealID := offered.DealID
	buyer.session.dkey = dealprofile.DealKey(buyer.session.secret, dealID)
	offerPath := pg4WriteTempFile(t, buyer.dir, "offer.json", offered.Pair)
	sentOffer, err := xdealv1.VerifySent(offered.Pair, nil)
	require.NoError(t, err)

	h := &pg4V1Handshake{
		buyer:          buyer,
		seller:         seller,
		dealID:         dealID,
		offerPath:      offerPath,
		offerPair:      offered.Pair,
		offerDigest:    offered.Digest,
		offerCapsuleID: sentOffer.CapsuleID,
	}

	if noLayer {
		buyer.now = buyer.now.Add(2 * time.Minute)
		bAdmit := pg4Admit(t, buyer, dealID, pg4PackDigest, label+":buyer", rowIDs)
		openingRaw := []byte(`{"type":"purchase","who":{"name":"Kettle Shop","domain":"kettle.example","payee":"Kettle Shop"},"recourse":{"rail":"card","refundable":true}}`)
		intentRaw := []byte(`{"verbatim":"buy one synthetic lamp"}`)
		openedEvs, oErr := buyer.session.openV1(ctx, dealID, intentRaw, openingRaw)
		require.NoError(t, oErr)
		require.Len(t, openedEvs, 2)
		buyer.now = buyer.now.Add(1 * time.Minute)
		agreed, aErr := buyer.session.store.Agree(ctx, buyer.session.cadence, offered.Digest, dealapi.AgreeOptions{
			Admit:  bAdmit,
			Intent: openedEvs[1].Digest,
		})
		require.NoError(t, aErr)
		h.buyerAgree = agreed.Pair
		// Add buyer limit intent after agreeing (same as noLayerAgreed).
		buyer.now = buyer.now.Add(1 * time.Minute)
		evs, eErr := buyer.session.v1Events(ctx, dealID)
		require.NoError(t, eErr)
		_, sErr := buyer.session.sealV1(ctx, dealID, evs, dealEvent{
			Kind: "intent",
			Intent: &dealIntent{
				Verbatim:      "buy one synthetic lamp up to limit",
				PartyRole:     dealRoleBuyer,
				MaxTotalMinor: pg4Int64Ptr(amountMinor * 2),
				Asked:         dealTerms{Item: "lamp", PriceMinor: pg4Int64Ptr(amountMinor), Currency: currency},
			},
		}, false)
		require.NoError(t, sErr)
		return h
	}

	seller.session.dkey = dealprofile.DealKey(seller.session.secret, dealID)
	// Seller receives offer and agrees.
	sInfo, err := seller.session.readReceived(ctx, offered.Pair)
	require.NoError(t, err)
	_, err = seller.session.shelf.Receive(ctx, offered.Pair, nil)
	require.NoError(t, err)
	require.NoError(t, seller.session.noteReceived(ctx, sInfo))

	seller.now = seller.now.Add(1 * time.Minute)
	sAdmit := pg4Admit(t, seller, dealID, pg4PackDigest, label+":seller", rowIDs)
	sellerAgreed, err := seller.session.store.Agree(ctx, seller.session.cadence, offered.Digest, dealapi.AgreeOptions{Admit: sAdmit})
	require.NoError(t, err)
	h.sellerAgree = sellerAgreed.Pair

	if skipBuyerAgree {
		return h
	}

	// Buyer receives seller's agreement (with its stamp proof) and agrees.
	buyer.now = buyer.now.Add(2 * time.Minute)
	bInfo, err := buyer.session.readReceived(ctx, sellerAgreed.Pair)
	require.NoError(t, err)
	_, err = buyer.session.shelf.Receive(ctx, sellerAgreed.Pair, &sellerAgreed.StampProof)
	require.NoError(t, err)
	require.NoError(t, buyer.session.noteReceived(ctx, bInfo))

	bAdmit := pg4Admit(t, buyer, dealID, pg4PackDigest, label+":buyer", rowIDs)
	buyerAgreed, err := buyer.session.store.Agree(ctx, buyer.session.cadence, offered.Digest, dealapi.AgreeOptions{Admit: bAdmit})
	require.NoError(t, err)
	h.buyerAgree = buyerAgreed.Pair

	// Seller receives buyer's agreement (with its stamp proof).
	seller.now = seller.now.Add(2 * time.Minute)
	sInfo2, err := seller.session.readReceived(ctx, buyerAgreed.Pair)
	require.NoError(t, err)
	_, err = seller.session.shelf.Receive(ctx, buyerAgreed.Pair, &buyerAgreed.StampProof)
	require.NoError(t, err)
	require.NoError(t, seller.session.noteReceived(ctx, sInfo2))
	return h
}

// pg4AddBuyerCheck seals a deterministic buyer intent (if absent) + passing pay
// or cancel check in h.buyer's journal using h.buyer's pinned clock and returns
// (checkRecordDigest, checkID).
func pg4AddBuyerCheck(t *testing.T, h *pg4V1Handshake, action string, amountMinor int64, currency, paymentRef string, afterPayment bool, rail string) (checkDigest, checkID string) {
	t.Helper()
	ctx := t.Context()
	s := h.buyer.session
	h.buyer.now = h.buyer.now.Add(1 * time.Minute)

	events, err := s.v1Events(ctx, h.dealID)
	require.NoError(t, err)
	if len(events) == 0 {
		openRail := "card"
		if rail != "" {
			openRail = rail
		}
		openingRaw := []byte(`{"type":"purchase","who":{"name":"Kettle Shop","domain":"kettle.example","payee":"Kettle Shop"},"recourse":{"rail":"` + openRail + `","refundable":true}}`)
		intentRaw, mErr := json.Marshal(dealIntent{
			Verbatim:      "buy one synthetic lamp",
			PartyRole:     dealRoleBuyer,
			MaxTotalMinor: pg4Int64Ptr(amountMinor * 2),
			Asked:         dealTerms{Item: "lamp", PriceMinor: pg4Int64Ptr(amountMinor), Currency: currency},
		})
		require.NoError(t, mErr)
		_, err = s.openV1(ctx, h.dealID, intentRaw, openingRaw)
		require.NoError(t, err)
		events, err = s.v1Events(ctx, h.dealID)
		require.NoError(t, err)
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
	}

	snap := dealSnapshot{
		Action:                 action,
		AmountMinor:            pg4Int64Ptr(amountMinor),
		AuthorizedMaxMinor:     pg4Int64Ptr(amountMinor),
		Terms:                  &dealTerms{Item: "lamp", PriceMinor: pg4Int64Ptr(amountMinor), Currency: currency},
		PaymentRef:             paymentRef,
		PaymentRefAfterPayment: afterPayment,
	}
	if rail != "" {
		snap.Recourse = &dealRecourse{Rail: rail, Refundable: pg4BoolPtr(rail != "lightning")}
	}
	require.NoError(t, v1CheckInput(&snap))

	state, err := foldDeal(events)
	require.NoError(t, err)
	eval := evaluateDeal(state, snap)
	require.Equal(t, "pass", eval.Verdict, "expected passing check for %s: %+v", action, eval.Differences)

	snapEv := dealEvent{Kind: "snapshot", Snapshot: &snap}
	sealedSnap, err := s.sealV1(ctx, h.dealID, events, snapEv, false)
	require.NoError(t, err)
	checkDigest = sealedSnap.Digest

	events, err = s.v1Events(ctx, h.dealID)
	require.NoError(t, err)
	h.buyer.now = h.buyer.now.Add(1 * time.Minute)

	chkEv := dealEvent{
		Kind: "check",
		Check: &dealCheckResult{
			Snapshot:    sealedSnap.CapsuleID,
			Verdict:     eval.Verdict,
			Differences: eval.Differences,
			SendBy:      "2099-01-01T00:00:00Z",
		},
	}
	sealedChk, err := s.sealV1(ctx, h.dealID, events, chkEv, false)
	require.NoError(t, err)
	events, err = s.v1Events(ctx, h.dealID)
	require.NoError(t, err)
	h.buyer.now = h.buyer.now.Add(1 * time.Minute)
	appEv := dealEvent{
		Kind: "approval",
		Approval: &dealApproval{
			Check:    sealedChk.CapsuleID,
			Choice:   "proceed",
			Approver: "standing_intent",
			Proceed:  true,
		},
	}
	_, err = s.sealV1(ctx, h.dealID, events, appEv, false)
	require.NoError(t, err)
	checkID = sealedChk.CapsuleID
	h.buyerCheck = checkDigest
	h.buyerCheckID = checkID
	return checkDigest, checkID
}

// pg4AddSellerCancelCheck seals a deterministic seller intent (if absent) +
// passing cancel check in h.seller's journal using h.seller's pinned clock and
// returns (checkRecordDigest, checkID).
func pg4AddSellerCancelCheck(t *testing.T, h *pg4V1Handshake, amountMinor int64, currency string) (checkDigest, checkID string) {
	t.Helper()
	ctx := t.Context()
	s := h.seller.session
	h.seller.now = h.seller.now.Add(1 * time.Minute)

	events, err := s.v1Events(ctx, h.dealID)
	require.NoError(t, err)
	if len(events) == 0 {
		openingRaw := []byte(`{"type":"purchase","who":{"name":"Example Buyer","domain":"buyer.example","payee":"Kettle Shop"},"recourse":{"rail":"lightning","refundable":true}}`)
		intentRaw, mErr := json.Marshal(dealIntent{
			Verbatim:      "sell one synthetic lamp",
			PartyRole:     dealRoleSeller,
			MaxTotalMinor: pg4Int64Ptr(amountMinor * 2),
			Asked:         dealTerms{Item: "lamp", PriceMinor: pg4Int64Ptr(amountMinor), Currency: currency},
		})
		require.NoError(t, mErr)
		_, err = s.openV1(ctx, h.dealID, intentRaw, openingRaw)
		require.NoError(t, err)
		events, err = s.v1Events(ctx, h.dealID)
		require.NoError(t, err)
		h.seller.now = h.seller.now.Add(1 * time.Minute)
	}

	snap := dealSnapshot{
		Action:             "cancel",
		AmountMinor:        pg4Int64Ptr(amountMinor),
		AuthorizedMaxMinor: pg4Int64Ptr(amountMinor),
		Terms:              &dealTerms{Item: "lamp", PriceMinor: pg4Int64Ptr(amountMinor), Currency: currency},
	}
	require.NoError(t, v1CheckInput(&snap))

	state, err := foldDeal(events)
	require.NoError(t, err)
	eval := evaluateDeal(state, snap)
	require.Equal(t, "pass", eval.Verdict, "expected passing seller cancel check: %+v", eval.Differences)

	snapEv := dealEvent{Kind: "snapshot", Snapshot: &snap}
	sealedSnap, err := s.sealV1(ctx, h.dealID, events, snapEv, false)
	require.NoError(t, err)
	checkDigest = sealedSnap.Digest

	events, err = s.v1Events(ctx, h.dealID)
	require.NoError(t, err)
	h.seller.now = h.seller.now.Add(1 * time.Minute)

	chkEv := dealEvent{
		Kind: "check",
		Check: &dealCheckResult{
			Snapshot:    sealedSnap.CapsuleID,
			Verdict:     eval.Verdict,
			Differences: eval.Differences,
			SendBy:      "2099-01-01T00:00:00Z",
		},
	}
	sealedChk, err := s.sealV1(ctx, h.dealID, events, chkEv, false)
	require.NoError(t, err)
	events, err = s.v1Events(ctx, h.dealID)
	require.NoError(t, err)
	h.seller.now = h.seller.now.Add(1 * time.Minute)
	appEv := dealEvent{
		Kind: "approval",
		Approval: &dealApproval{
			Check:    sealedChk.CapsuleID,
			Choice:   "proceed",
			Approver: "standing_intent",
			Proceed:  true,
		},
	}
	_, err = s.sealV1(ctx, h.dealID, events, appEv, false)
	require.NoError(t, err)
	return checkDigest, sealedChk.CapsuleID
}

// pg4CheckpointDigestErr computes the SHA-256 of the COSE Sig_structure for a
// checkpoint statement (matching cli.VerifyWitness continuity claim) without
// touching *testing.T, so it is safe on background goroutines.
func pg4CheckpointDigestErr(statement []byte) ([]byte, error) {
	var tag cbor.RawTag
	if err := cbor.Unmarshal(statement, &tag); err != nil {
		return nil, err
	}
	var parts []cbor.RawMessage
	if err := cbor.Unmarshal(tag.Content, &parts); err != nil {
		return nil, err
	}
	if len(parts) != 4 {
		return nil, fmt.Errorf("expected 4 COSE_Sign1 parts, got %d", len(parts))
	}
	var protected, payload []byte
	if err := cbor.Unmarshal(parts[0], &protected); err != nil {
		return nil, err
	}
	if err := cbor.Unmarshal(parts[2], &payload); err != nil {
		return nil, err
	}
	structure, err := cbor.Marshal([]any{"Signature1", protected, []byte{}, payload})
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(structure)
	return sum[:], nil
}

// pg4CheckpointDigest computes the SHA-256 of the COSE Sig_structure for a
// checkpoint statement (matching cli.VerifyWitness continuity claim).
func pg4CheckpointDigest(t *testing.T, statement []byte) []byte {
	t.Helper()
	got, err := pg4CheckpointDigestErr(statement)
	require.NoError(t, err)
	return got
}

// pg4MintReceiptAtErr builds a deterministic offline COSE_Sign1 witness receipt
// without network, system randomness, or *testing.T calls (safe on HTTP server
// goroutines).
func pg4MintReceiptAtErr(entry []byte, key ed25519.PrivateKey, iat time.Time, continues ...[]byte) ([]byte, error) {
	proof, err := cbor.Marshal([]any{int64(1), int64(0), [][]byte{}})
	if err != nil {
		return nil, err
	}
	leaf := sha256.Sum256(append([]byte{0}, entry...))
	msg := cose.NewSign1Message()
	msg.Headers.Protected.SetAlgorithm(cose.AlgorithmEdDSA)
	msg.Headers.Protected[int64(395)] = int64(1)
	if !iat.IsZero() {
		msg.Headers.Protected[int64(15)] = map[any]any{int64(6): iat.Unix()}
	}
	for _, stmt := range continues {
		dig, err := pg4CheckpointDigestErr(stmt)
		if err != nil {
			return nil, err
		}
		msg.Headers.Protected[int64(-65538)] = []any{uint64(1), dig}
	}
	msg.Headers.Unprotected[int64(396)] = map[any]any{int64(-1): []any{proof}}
	msg.Payload = leaf[:]
	signer, err := cose.NewSigner(cose.AlgorithmEdDSA, key)
	if err != nil {
		return nil, err
	}
	if err := msg.Sign(newPG4Reader("cose-receipt:"+hex.EncodeToString(entry)), nil, signer); err != nil {
		return nil, err
	}
	msg.Payload = nil
	return msg.MarshalCBOR()
}

// pg4MintReceiptAt builds a deterministic offline COSE_Sign1 witness receipt
// without network or system randomness.
func pg4MintReceiptAt(t *testing.T, entry []byte, key ed25519.PrivateKey, iat time.Time, continues ...[]byte) []byte {
	t.Helper()
	encoded, err := pg4MintReceiptAtErr(entry, key, iat, continues...)
	require.NoError(t, err)
	return encoded
}

// pg4DeliverOfflineReceipt stores a synthetic witness receipt for the cadence
// checkpoint at size directly in the cadence CLL log and reports it to the
// cadence, completely offline.
func pg4DeliverOfflineReceipt(t *testing.T, party *pg4Party, size uint64, witnessKey ed25519.PrivateKey, iat time.Time) {
	t.Helper()
	ctx := t.Context()
	s := party.session
	service, err := cli.ServiceID(s.p)
	require.NoError(t, err)
	target, err := openOwnedTarget(ctx, s.p, cli.UseCLL, s)
	require.NoError(t, err)
	state, err := target.Log.GetWitness(ctx, service, size)
	require.NoError(t, err)
	rec, err := checkpoint.ParseRecord(state.Checkpoint)
	require.NoError(t, err)
	entry, err := rec.EntryHash()
	require.NoError(t, err)
	next := state
	leafIdx := int64(0)
	treeSize := int64(1)
	next.Receipt = &cll.WitnessReceiptState{
		Bytes:           pg4MintReceiptAt(t, entry, witnessKey, iat, state.Checkpoint),
		EntryHash:       hex.EncodeToString(entry),
		EntryHashScheme: witness.EntryHashSchemeCheckpointDigest,
		LeafIndex:       &leafIdx,
		TreeSize:        &treeSize,
	}
	require.NoError(t, target.Log.CommitWitness(ctx, state.Attempts, next))
	require.NoError(t, target.Close())

	c, cp, err := s.cadenceOf(ctx)
	require.NoError(t, err)
	require.NoError(t, s.witnessNativeTicks(ctx, c, cp))
	last, hasLast, lErr := c.Last(ctx)
	require.NoError(t, lErr)
	require.True(t, hasLast)
	if !last.Witnessed {
		tRead, oErr := cli.OpenTarget(ctx, cp, cli.UseCLLRead)
		require.NoError(t, oErr)
		defer func() { _ = tRead.Close() }()
		stRead, gErr := tRead.Log.GetWitness(ctx, service, last.CheckpointSize)
		require.NoError(t, gErr)
		vErr := cli.VerifyWitness(cp, stRead)
		rec, ok, vrErr := verifiedReceipt(ctx, cp, tRead.Log, service, last.CheckpointSize)
		var chk evidencebook.WitnessCheck
		var wErr error
		if ok && rec != nil {
			chk, wErr = c.Witnessed(ctx, last.N, *rec)
		}
		t.Fatalf("tick %d (size=%d, wantedSize=%d) not witnessed: verifyErr=%v verifiedOK=%v vrErr=%v chk=%+v wErr=%v",
			last.N, last.CheckpointSize, size, vErr, ok, vrErr, chk, wErr)
	}
}

// pg4SealBuyerLeg builds a deterministic signed bare Capsule file for a buyer's
// settlement leg (used by deal_settlement.go tests).
func pg4SealBuyerLeg(t *testing.T, key ed25519.PrivateKey, dir, name string, member any) (path, capsuleID string) {
	t.Helper()
	value, err := json.Marshal(member)
	require.NoError(t, err)
	built, err := emit.Build(emit.Input{
		ActionID:   "buyer/" + name,
		ActionType: emit.ActionTypeFYI,
		Operator:   "buyer",
		Developer:  "buyer-agent",
		Timestamp:  pg4BaseTime,
		Extensions: []emit.Extension{{Name: "settlement", Value: value}},
	})
	require.NoError(t, err)
	identity, err := emit.NewEd25519SigningIdentity(key)
	require.NoError(t, err)
	envelope, err := emit.Sign(built, identity)
	require.NoError(t, err)
	capsule := map[string]any{}
	for k, v := range built.Value {
		capsule[k] = v
	}
	capsule["signature"] = hex.EncodeToString(envelope)
	capsule["key_id"] = pg4PubHex(key)
	data, err := json.Marshal(capsule)
	require.NoError(t, err)
	path = pg4WriteTempFile(t, dir, name+".json", data)
	return path, built.CapsuleID
}

// pg4ReceivePushFile reads a v1Push JSON file and delivers its record into p's
// shelf via receiveV1 cleanly offline.
func pg4ReceivePushFile(t *testing.T, p *pg4Party, path string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	var push v1Push
	require.NoError(t, json.Unmarshal(raw, &push))
	cmd, _, _ := pg4NewJSONCommand(t, "")
	require.NoError(t, p.session.receiveV1(t.Context(), cmd, push))
}

// pg4CheckErrFmt verifies that a non-empty error string does not contain raw
// temp paths before pinning.
func pg4AssertNoTmpLeak(t *testing.T, s string, dirs ...string) {
	t.Helper()
	for _, d := range dirs {
		if d != "" {
			require.NotContains(t, s, d, fmt.Sprintf("unnormalized temp dir %q in pinned output", d))
		}
	}
}
