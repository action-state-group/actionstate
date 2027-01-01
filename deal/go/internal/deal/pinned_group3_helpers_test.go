// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/action-state-group/agent-action-capsule/go/evidencerequest"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Shared deterministic fixtures for actionstate#4054 Group 3 pinned-bytes tests
// (deal_v1_check.go, deal_v1_ruling_check.go, deal_countersign.go,
// deal_v1_countersign.go, deal_v1_receive.go, deal_share_received.go).
//
// Every expected file under testdata/pinned/group3/ was generated from the
// released deal/go/v0.51.0 tag (see testdata/pinned/group3/README.md).
// No network, no system randomness, and no patched package functions are used.
// Wall-clock values are never pinned or compared: storeCountersigned writes
// cli.Clock() to deal_countersignatures.stored_at, which tests validate for
// RFC3339 format while pinning bundle_digest and the stored bundle's canonical
// JSON hash (rejecting trailing tokens and duplicate object keys).

const (
	pg3Dir               = "testdata/pinned/group3"
	pg3CountersignDirRel = "testdata/pinned/group3/countersign_directory.json"
	pg3DealID            = "deal-1122334455667788"
	pg3OtherDealID       = "deal-8877665544332211"
)

var (
	pg3BaseTime = time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)
	pg3Producer = &dealProducer{
		Name:    "capsulectl-deal",
		Version: "0.51.0",
		Commit:  "0000000000000000000000000000000000000000",
	}
)

type pg3CounterReader struct {
	label   string
	counter uint64
	buf     []byte
}

func newPG3Reader(label string) io.Reader {
	return &pg3CounterReader{label: label}
}

func (r *pg3CounterReader) Read(p []byte) (int, error) {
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

func pg3Ed25519Key(label string) ed25519.PrivateKey {
	seed := sha256.Sum256([]byte("pinned-g3-key:" + label))
	return ed25519.NewKeyFromSeed(seed[:])
}

func pg3Pub(k ed25519.PrivateKey) ed25519.PublicKey {
	pub, ok := k.Public().(ed25519.PublicKey)
	if !ok {
		panic("ed25519 key public is not ed25519.PublicKey")
	}
	return pub
}

func pg3PubHex(k ed25519.PrivateKey) string {
	return hex.EncodeToString(pg3Pub(k))
}

func pg3Secret32(label string) []byte {
	sum := sha256.Sum256([]byte("pinned-g3-secret:" + label))
	return sum[:]
}

func pg3Hex32(label string) string {
	sum := sha256.Sum256([]byte("pinned-g3-hex:" + label))
	return hex.EncodeToString(sum[:])
}

func pg3Int64Ptr(v int64) *int64    { return &v }
func pg3BoolPtr(v bool) *bool       { return &v }
func pg3StringPtr(v string) *string { return &v }

var pg3AtomicTmpRE = regexp.MustCompile(`\.capsule-[0-9]+`)

func pg3NormPath(s, dir string) string {
	if dir != "" {
		s = strings.ReplaceAll(s, dir, "<tmp>")
	}
	return pg3AtomicTmpRE.ReplaceAllString(s, ".capsule-<tmp>")
}

func pg3BuyerOfferBody(sellerPubHex string, adj *xdealv1.Adjudicator) xdealv1.ProposeBody {
	adjField := xdealv1.NullOf[xdealv1.Adjudicator]()
	forums := []string{}
	if adj != nil {
		adjField = xdealv1.Some(*adj)
		forums = []string{xdealv1.ForumAutoTwin}
	}
	return xdealv1.ProposeBody{
		Role: xdealv1.RoleBuyer,
		To:   xdealv1.Some(sellerPubHex),
		Terms: dealprofile.Terms{
			Item:       "example lamp",
			PriceMinor: pg3Int64Ptr(4500),
			Currency:   "USD",
		},
		PackDigest: pg3Hex32("pack-digest"),
		AgreeBy:    "2026-11-02T10:00:00Z",
		TermsRows: xdealv1.TermsRows{
			Rows: []xdealv1.Row{
				{
					ID:        "paid_as_agreed",
					OwedBy:    xdealv1.RoleBuyer,
					Owed:      json.RawMessage(`{"amount_minor":4500,"currency":"USD"}`),
					Due:       xdealv1.Date{At: "2026-11-02T23:59:59Z"},
					WindowEnd: xdealv1.Date{At: "2026-11-04T23:59:59Z"},
				},
				{
					ID:        "delivered",
					OwedBy:    xdealv1.RoleSeller,
					Owed:      json.RawMessage(`{"item":"example lamp"}`),
					Due:       xdealv1.Date{At: "2026-11-05T23:59:59Z"},
					WindowEnd: xdealv1.Date{At: "2026-11-08T23:59:59Z"},
				},
			},
			Named: map[string]xdealv1.Named{},
		},
		Adjudicator: adjField,
		Forums:      forums,
		Witnesses:   []xdealv1.Witness{},
	}
}

func pg3Marshal(t *testing.T, v any) []byte {
	t.Helper()
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	require.NoError(t, enc.Encode(v))
	return buf.Bytes()
}

func pg3JCS(t *testing.T, v any) (string, string) {
	t.Helper()
	raw, err := json.Marshal(v)
	require.NoError(t, err)
	return pg3RawJCS(t, raw)
}

func pg3RawJCS(t *testing.T, raw []byte) (string, string) {
	t.Helper()
	pg3RequireUniqueJSONKeys(t, raw)
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var generic any
	require.NoError(t, dec.Decode(&generic))
	var trailing any
	require.ErrorIs(t, dec.Decode(&trailing), io.EOF, "unexpected trailing bytes after JSON value")
	jcs, err := canonical.JCS(generic)
	require.NoError(t, err)
	return string(jcs), cli.BytesDigest(jcs)
}

func pg3RequireUniqueJSONKeys(t *testing.T, raw []byte) {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	pg3CheckJSONValueUniqueKeys(t, dec)
	_, err := dec.Token()
	require.ErrorIs(t, err, io.EOF, "unexpected trailing tokens in JSON")
}

func pg3CheckJSONValueUniqueKeys(t *testing.T, dec *json.Decoder) {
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
			pg3CheckJSONValueUniqueKeys(t, dec)
		}
		endTok, endErr := dec.Token()
		require.NoError(t, endErr)
		require.Equal(t, json.Delim('}'), endTok)
	case '[':
		for dec.More() {
			pg3CheckJSONValueUniqueKeys(t, dec)
		}
		endTok, endErr := dec.Token()
		require.NoError(t, endErr)
		require.Equal(t, json.Delim(']'), endTok)
	}
}

func pg3Compare(t *testing.T, name string, got []byte) {
	t.Helper()
	fixturePath := filepath.Join(pg3Dir, name)
	if outDir := os.Getenv("PINNED_GROUP3_OUT"); outDir != "" {
		outInfo, err := os.Stat(outDir)
		require.NoError(t, err)
		if fixInfo, err := os.Stat(pg3Dir); err == nil {
			require.False(t, os.SameFile(outInfo, fixInfo), "PINNED_GROUP3_OUT must not point to %s", pg3Dir)
		}
		require.NoError(t, os.WriteFile(filepath.Join(outDir, name), got, 0o644))
		return
	}
	want, readErr := os.ReadFile(fixturePath)
	require.NoError(t, readErr, "missing expected file %s", fixturePath)
	assert.Equal(t, string(want), string(got), name)
}

func pg3ErrInfo(err error) (kind, text, safe string) {
	if err == nil {
		return "", "", ""
	}
	switch {
	case errors.Is(err, cli.ErrInput):
		kind = "ErrInput"
	case errors.Is(err, cli.ErrConflict):
		kind = "ErrConflict"
	case errors.Is(err, evidencebook.ErrCorrupt):
		kind = "ErrCorrupt"
	case errors.Is(err, evidencebook.ErrRefused):
		kind = "ErrRefused"
	case errors.Is(err, cli.ErrBundleInvalid):
		kind = "ErrBundleInvalid"
	default:
		kind = "other"
	}
	return kind, err.Error(), cli.SafeError(err)
}

type pg3Party struct {
	t       *testing.T
	name    string
	dir     string
	session *dealSession
	ownKey  ed25519.PrivateKey
	cpKey   ed25519.PrivateKey
	now     time.Time
	closed  bool
}

func (p *pg3Party) close() {
	p.t.Helper()
	if p.closed {
		return
	}
	p.closed = true
	require.NoError(p.t, p.session.close())
}

// pg3RunCLI closes p's in-process session lock, writes p's profile to an
// isolated XDG_CONFIG_HOME temp directory, and runs `capsulectl --profile ...
// --json deal <args...>` through the real dealCommands() tree.
func pg3RunCLI(t *testing.T, p *pg3Party, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	p.close()
	cfgDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfgDir)
	prof := p.session.p
	require.NoError(t, cli.SaveProfile(prof, false))

	root := cli.NewCommandWith(dealCommands())
	var outBuf, errBuf bytes.Buffer
	root.SetOut(&outBuf)
	root.SetErr(&errBuf)
	root.SilenceErrors = true
	root.SilenceUsage = true
	fullArgs := append([]string{"--profile", prof.Name, "deal"}, args...)
	root.SetArgs(fullArgs)
	err = root.ExecuteContext(t.Context())
	return outBuf.String(), errBuf.String(), err
}

// pg3CopyDir recursively copies regular files from srcDir to dstDir (for
// deterministic same-book fork fixtures).
func pg3CopyDir(t *testing.T, srcDir, dstDir string) {
	t.Helper()
	entries, err := os.ReadDir(srcDir)
	require.NoError(t, err)
	for _, e := range entries {
		if e.IsDir() || strings.HasSuffix(e.Name(), ".lock") {
			continue
		}
		raw, rErr := os.ReadFile(filepath.Join(srcDir, e.Name()))
		require.NoError(t, rErr)
		require.NoError(t, os.WriteFile(filepath.Join(dstDir, e.Name()), raw, 0o600))
	}
}

func newPG3Party(t *testing.T, keyPrefix, instanceLabel string, migrate bool) *pg3Party {
	t.Helper()
	ctx := t.Context()
	dir := t.TempDir()
	ownKey := pg3Ed25519Key(keyPrefix + ":signing")
	cpKey := pg3Ed25519Key(keyPrefix + ":checkpoint")

	ownSeedPath := filepath.Join(dir, "signing.seed")
	cpSeedPath := filepath.Join(dir, "checkpoint.seed")
	dbPath := filepath.Join(dir, "deal.db")
	require.NoError(t, os.WriteFile(ownSeedPath, []byte(hex.EncodeToString(ownKey.Seed())), 0o600))
	require.NoError(t, os.WriteFile(cpSeedPath, []byte(hex.EncodeToString(cpKey.Seed())), 0o600))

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

	db, _, err := cli.SqliteConnection(p)
	require.NoError(t, err)
	for _, stmt := range dealIndexSchema {
		_, err = db.ExecContext(ctx, stmt)
		require.NoError(t, err)
	}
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

	v1Prof := &xdealv1.ReceiveProfile{}
	shelf, err := evidencebook.OpenSQLiteShelf(ctx, evidencebook.ShelfConfig{
		Path:          dbPath,
		LockPath:      dbPath + ".deal.lock",
		Receive:       evidencebook.ReceiveConfig{Profile: v1Prof},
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
	v1Prof.Shelf = shelf

	cadence, err := shelf.Cadence(ctx, evidencebook.CadenceConfig{
		LogID: p.LogID,
		Ended: func(context.Context, string) (bool, error) { return false, nil },
	})
	require.NoError(t, err)
	if migrate {
		require.NoError(t, cadence.Migrate(ctx, party.now))
	}

	st, err := dealapi.Open(ctx, dealapi.Config{
		Shelf:          shelf,
		DB:             db,
		SigningKey:     ownPub,
		CheckpointKey:  pg3Pub(cpKey),
		ShelfLogID:     p.LogID,
		Now:            clock,
		Random:         newPG3Reader("dealstore:" + keyPrefix + ":" + instanceLabel),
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
		dkey:      dealprofile.DealKey(secret, pg3DealID),
		originals: originals,
		shelf:     shelf,
		cadence:   cadence,
		store:     st,
		v1Profile: v1Prof,
		unlock:    shelf.Release,
		v1:        true,
	}
	require.NoError(t, cli.MarkStoreOwned(ctx, db, Name, s))
	s.index = s.books()
	party.session = s

	t.Cleanup(func() {
		if !party.closed {
			party.closed = true
			assert.NoError(t, s.close())
		}
	})
	return party
}

// pg3OpenPartyAt opens a deterministic pg3Party over an existing DB directory
// (copied from another pg3Party after agreement, to produce a same-book fork).
func pg3OpenPartyAt(t *testing.T, keyPrefix, instanceLabel, dir string, now time.Time) *pg3Party {
	t.Helper()
	ctx := t.Context()
	ownKey := pg3Ed25519Key(keyPrefix + ":signing")
	cpKey := pg3Ed25519Key(keyPrefix + ":checkpoint")
	ownSeedPath := filepath.Join(dir, "signing.seed")
	cpSeedPath := filepath.Join(dir, "checkpoint.seed")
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

	db, _, err := cli.SqliteConnection(p)
	require.NoError(t, err)
	originals, err := dealOriginals(p, db, []ed25519.PublicKey{ownPub})
	require.NoError(t, err)
	signer, err := evidencebook.NewEd25519Signer(ownKey)
	require.NoError(t, err)

	party := &pg3Party{
		t:      t,
		name:   keyPrefix,
		dir:    dir,
		ownKey: ownKey,
		cpKey:  cpKey,
		now:    now,
	}
	clock := func() time.Time { return party.now }
	v1Prof := &xdealv1.ReceiveProfile{}
	shelf, err := evidencebook.OpenSQLiteShelf(ctx, evidencebook.ShelfConfig{
		Path:          dbPath,
		LockPath:      dbPath + ".deal.lock",
		Receive:       evidencebook.ReceiveConfig{Profile: v1Prof},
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
	v1Prof.Shelf = shelf

	cadence, err := shelf.Cadence(ctx, evidencebook.CadenceConfig{
		LogID: p.LogID,
		Ended: func(context.Context, string) (bool, error) { return false, nil },
	})
	require.NoError(t, err)
	st, err := dealapi.Open(ctx, dealapi.Config{
		Shelf:          shelf,
		DB:             db,
		SigningKey:     ownPub,
		CheckpointKey:  pg3Pub(cpKey),
		ShelfLogID:     p.LogID,
		Now:            clock,
		Random:         newPG3Reader("dealstore:" + keyPrefix + ":" + instanceLabel),
		ReceiveProfile: v1Prof,
	})
	require.NoError(t, err)

	secret := pg3Secret32(keyPrefix)
	s := &dealSession{
		p:         p,
		dp:        p,
		db:        db,
		key:       ownKey,
		keys:      []ed25519.PublicKey{ownPub},
		secret:    secret,
		dkey:      dealprofile.DealKey(secret, pg3DealID),
		originals: originals,
		shelf:     shelf,
		cadence:   cadence,
		store:     st,
		v1Profile: v1Prof,
		unlock:    shelf.Release,
		v1:        true,
	}
	s.index = s.books()
	party.session = s

	t.Cleanup(func() {
		if !party.closed {
			party.closed = true
			assert.NoError(t, s.close())
		}
	})
	return party
}

func (p *pg3Party) pubHex() string {
	return pg3PubHex(p.ownKey)
}

func (p *pg3Party) tick(advance time.Duration) {
	p.t.Helper()
	p.now = p.now.Add(advance)
	_, err := p.session.cadence.Tick(p.t.Context(), p.now)
	require.NoError(p.t, err)
}

func pg3Admit(t *testing.T, p *pg3Party, dealID, packDigest, label string, rows []string) string {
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
			CardDigest: pg3Hex32("card:" + label),
			Answers:    []string{},
			Nonce:      pg3Hex32("admit-nonce:" + label),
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

type pg3Handshake struct {
	buyer     *pg3Party
	seller    *pg3Party
	adj       *pg3Party
	dealID    string
	offer     dealapi.Sent
	sellerAg  dealapi.Agreement
	buyerAg   dealapi.Agreement
	offerPath string
}

func pg3MakeAgreedDeal(t *testing.T, label string, withAdj bool) *pg3Handshake {
	t.Helper()
	ctx := t.Context()
	buyer := newPG3Party(t, "buyer", label, true)
	seller := newPG3Party(t, "seller", label, true)
	var adj *pg3Party
	adjField := xdealv1.NullOf[xdealv1.Adjudicator]()
	forums := []string{}
	if withAdj {
		adj = newPG3Party(t, "adjudicator", label, true)
		adjField = xdealv1.Some(xdealv1.Adjudicator{
			KeyID:       adj.pubHex(),
			RulesDigest: pg3Hex32("adj-rules"),
			RulesURL:    "https://adjudicator.example/rules.json",
		})
		forums = []string{xdealv1.ForumAutoTwin}
	}

	packDigest := pg3Hex32("pack-digest")
	rows := []string{"paid_as_agreed", "delivered"}
	body := xdealv1.ProposeBody{
		Role: xdealv1.RoleBuyer,
		To:   xdealv1.Some(seller.pubHex()),
		Terms: dealprofile.Terms{
			Item:       "example lamp",
			PriceMinor: pg3Int64Ptr(4500),
			Currency:   "USD",
		},
		PackDigest: packDigest,
		AgreeBy:    "2026-11-02T10:00:00Z",
		TermsRows: xdealv1.TermsRows{
			Rows: []xdealv1.Row{
				{
					ID:        "paid_as_agreed",
					OwedBy:    xdealv1.RoleBuyer,
					Owed:      json.RawMessage(`{"amount_minor":4500,"currency":"USD"}`),
					Due:       xdealv1.Date{At: "2026-11-02T23:59:59Z"},
					WindowEnd: xdealv1.Date{At: "2026-11-04T23:59:59Z"},
				},
				{
					ID:        "delivered",
					OwedBy:    xdealv1.RoleSeller,
					Owed:      json.RawMessage(`{"item":"example lamp"}`),
					Due:       xdealv1.Date{At: "2026-11-05T23:59:59Z"},
					WindowEnd: xdealv1.Date{At: "2026-11-08T23:59:59Z"},
				},
			},
			Named: map[string]xdealv1.Named{},
		},
		Adjudicator: adjField,
		Forums:      forums,
		Witnesses:   []xdealv1.Witness{},
	}

	offer, err := buyer.session.store.Offer(ctx, body, "offer:"+label)
	require.NoError(t, err)
	require.NoError(t, buyer.session.store.MarkWritten(ctx, offer))
	buyer.session.dkey = dealprofile.DealKey(buyer.session.secret, offer.DealID)
	seller.session.dkey = dealprofile.DealKey(seller.session.secret, offer.DealID)

	// Seller receives buyer's offer and agrees.
	sInfo, err := seller.session.readReceived(ctx, offer.Pair)
	require.NoError(t, err)
	_, err = seller.session.shelf.Receive(ctx, offer.Pair, nil)
	require.NoError(t, err)
	require.NoError(t, seller.session.noteReceived(ctx, sInfo))

	seller.now = seller.now.Add(time.Minute)
	sAdmit := pg3Admit(t, seller, offer.DealID, packDigest, label+":seller", rows)
	sellerAg, err := seller.session.store.Agree(ctx, seller.session.cadence, offer.Digest, dealapi.AgreeOptions{Admit: sAdmit})
	require.NoError(t, err)

	// Buyer receives seller's agreement + stamp proof and agrees.
	bInfo, err := buyer.session.readReceived(ctx, sellerAg.Pair)
	require.NoError(t, err)
	_, err = buyer.session.shelf.Receive(ctx, sellerAg.Pair, &sellerAg.StampProof)
	require.NoError(t, err)
	require.NoError(t, buyer.session.noteReceived(ctx, bInfo))

	buyer.now = buyer.now.Add(2 * time.Minute)
	bAdmit := pg3Admit(t, buyer, offer.DealID, packDigest, label+":buyer", rows)
	buyerAg, err := buyer.session.store.Agree(ctx, buyer.session.cadence, offer.Digest, dealapi.AgreeOptions{Admit: bAdmit})
	require.NoError(t, err)

	// Seller receives buyer's agreement + stamp proof.
	sAgInfo, err := seller.session.readReceived(ctx, buyerAg.Pair)
	require.NoError(t, err)
	_, err = seller.session.shelf.Receive(ctx, buyerAg.Pair, &buyerAg.StampProof)
	require.NoError(t, err)
	require.NoError(t, seller.session.noteReceived(ctx, sAgInfo))

	offerPath := filepath.Join(buyer.dir, "offer.json")
	require.NoError(t, os.WriteFile(offerPath, offer.Pair, 0o600))

	return &pg3Handshake{
		buyer:     buyer,
		seller:    seller,
		adj:       adj,
		dealID:    offer.DealID,
		offer:     offer,
		sellerAg:  sellerAg,
		buyerAg:   buyerAg,
		offerPath: offerPath,
	}
}

func pg3AdjudicatorRequestBytes(t *testing.T, dealID string) []byte {
	t.Helper()
	v, err := evidencerequest.Request{
		Subject:    evidencerequest.Subject{Kind: evidencerequest.SubjectCorrelation, Correlation: dealID},
		Coverage:   evidencerequest.Coverage{MinFreshness: &evidencerequest.Freshness{Time: "2020-01-01T00:00:00Z"}},
		Derivation: xdealv1.DerivationAdjudicatorCopy,
		Nonce:      "6e6f6e63652d6f662d7468652d72657175657374",
	}.Value()
	require.NoError(t, err)
	raw, err := json.Marshal(v)
	require.NoError(t, err)
	return raw
}

// pg3WriteFullAnswer builds a deterministic v1Answer file (request + full
// adjudicator copy bundle + trimmed BookEvidence) using fixed clock and nonce.
func pg3WriteFullAnswer(t *testing.T, p *pg3Party, dealID, adjKey, nonceLabel, fileName string) string {
	t.Helper()
	ctx := t.Context()
	d, err := p.session.v1DealOf(ctx, dealID)
	require.NoError(t, err)
	require.NotNil(t, d)

	at := p.now.UTC().Truncate(time.Second)
	prov := &xdealv1.StatusProvider{Shelf: p.session.shelf, OfferPair: p.session.sentOfferPair}
	rc := xdealv1.ReportCopy{
		Audience: dealprofile.AudienceAdjudicator,
		Referee:  adjKey,
		Nonce:    pg3Hex32("report-nonce:" + nonceLabel),
		AsOf:     at.Format("2006-01-02T15:04:05Z"),
		Full:     true,
	}
	snap, err := prov.ReportSnapshot(ctx, d.OwnLogID, rc)
	require.NoError(t, err)
	pair, digest, err := p.session.sealV1Report(p.session.p, snap.Report, at)
	require.NoError(t, err)
	bundle, err := p.session.v1ReportBundle(ctx, d.OwnLogID, snap, pair, digest, nil, nil, false, nil)
	require.NoError(t, err)
	cc, err := caseCopyOfBundle(bundle)
	require.NoError(t, err)
	_, full, err := xdealv1.VerifyFullCopy(cc.Report, cc.Extension)
	require.NoError(t, err)
	ev, err := p.session.cadence.BookEvidence(ctx, d.OwnAgreementID, 0)
	require.NoError(t, err)
	facts, err := json.Marshal(xdealv1.TrimBookEvidence(ev, full))
	require.NoError(t, err)

	req := pg3AdjudicatorRequestBytes(t, dealID)
	file := []byte(`{"request":`)
	file = append(append(file, bytes.TrimSpace(req)...), `,"bundle":`...)
	file = append(append(file, bundle...), `,"facts":`...)
	file = append(append(file, facts...), "}\n"...)

	outPath := filepath.Join(p.dir, fileName)
	require.NoError(t, os.WriteFile(outPath, file, 0o600))
	return outPath
}

// pg3WriteAdjudicatorCopy builds a deterministic case-opening adjudicator copy
// bundle (`deal report --share adjudicator --bundle`, Full: false).
func pg3WriteAdjudicatorCopy(t *testing.T, p *pg3Party, dealID, adjKey, nonceLabel, fileName string) string {
	t.Helper()
	ctx := t.Context()
	d, err := p.session.v1DealOf(ctx, dealID)
	require.NoError(t, err)
	require.NotNil(t, d)

	at := p.now.UTC().Truncate(time.Second)
	prov := &xdealv1.StatusProvider{Shelf: p.session.shelf, OfferPair: p.session.sentOfferPair}
	rc := xdealv1.ReportCopy{
		Audience: dealprofile.AudienceAdjudicator,
		Referee:  adjKey,
		Nonce:    pg3Hex32("adj-copy-nonce:" + nonceLabel),
		AsOf:     at.Format("2006-01-02T15:04:05Z"),
		Full:     false,
	}
	snap, err := prov.ReportSnapshot(ctx, d.OwnLogID, rc)
	require.NoError(t, err)
	pair, digest, err := p.session.sealV1Report(p.session.p, snap.Report, at)
	require.NoError(t, err)
	bundle, err := p.session.v1ReportBundle(ctx, d.OwnLogID, snap, pair, digest, nil, nil, false, nil)
	require.NoError(t, err)

	outPath := filepath.Join(p.dir, fileName)
	require.NoError(t, os.WriteFile(outPath, bundle, 0o600))
	return outPath
}

// pg3CounterpartyCopy builds a deterministic counterparty share copy bundle.
func pg3CounterpartyCopy(t *testing.T, p *pg3Party, dealID, nonceLabel string) []byte {
	t.Helper()
	ctx := t.Context()
	d, err := p.session.v1DealOf(ctx, dealID)
	require.NoError(t, err)
	require.NotNil(t, d)

	at := p.now.UTC().Truncate(time.Second)
	prov := &xdealv1.StatusProvider{Shelf: p.session.shelf, OfferPair: p.session.sentOfferPair}
	rc := xdealv1.ReportCopy{
		Audience: dealprofile.AudienceCounterparty,
		Nonce:    pg3Hex32("cp-copy-nonce:" + nonceLabel),
		AsOf:     at.Format("2006-01-02T15:04:05Z"),
	}
	snap, err := prov.ReportSnapshot(ctx, d.OwnLogID, rc)
	require.NoError(t, err)
	pair, digest, err := p.session.sealV1Report(p.session.p, snap.Report, at)
	require.NoError(t, err)
	bundle, err := p.session.v1ReportBundle(ctx, d.OwnLogID, snap, pair, digest, nil, nil, false, nil)
	require.NoError(t, err)
	return bundle
}

// pg3SignCountersignEntry signs a countersign/v1 entry deterministically using key.
func pg3SignCountersignEntry(t *testing.T, key ed25519.PrivateKey, signerID, digest string, checks []cli.CountersignCheck) cli.CountersignatureEntry {
	t.Helper()
	entry := cli.CountersignatureEntry{
		Type:   cli.CountersignAPI,
		Over:   digest,
		Signer: cli.CountersignSigner{ID: signerID, KeyID: pg3PubHex(key)},
		Statement: cli.CountersignStatement{
			Checks:       checks,
			RecomputedAt: "2026-11-01T10:00:00Z",
			Scope:        cli.CountersignScope{LedgerID: "deal-log", ClosureDepth: json.Number("2")},
		},
	}
	statement, err := cli.JSONValue(entry.Statement)
	require.NoError(t, err)
	signer, err := cli.JSONValue(entry.Signer)
	require.NoError(t, err)
	msg, err := cli.CountersignSigningInput(entry.Over, signer, statement, entry.Type)
	require.NoError(t, err)
	entry.Signature = hex.EncodeToString(ed25519.Sign(key, msg))
	return entry
}

func pg3FixEvent(dealID string, events []sealedEvent, at time.Time, ev dealEvent) dealEvent {
	ev.DealID = dealID
	ev.N = int64(len(events) + 1)
	ev.At = at.UTC().Truncate(time.Second).Format("2006-01-02T15:04:05Z")
	ev.Prev = ""
	if len(events) > 0 {
		ev.Prev = events[len(events)-1].Digest
	}
	ev.Producer = pg3Producer
	ev.TaxonomyVersion = dealTaxonomyVersion
	ev.CommitAlg = dealprofile.CommitAlg
	ev.RuleInputs = dealRuleInputsVersion
	ev.ClaimCommit = dealClaimCommitVersion
	ev.ReversesRef = dealReversesRefVersion
	ev.ThreadRegistration = dealThreadRegistrationVersion
	ev.ActEffects = dealActEffectsVersion
	ev.ActCounterparty = dealActCounterpartyVersion
	ev.ThreadCounterparty = dealThreadCounterpartyVersion
	ev.OfferClass = dealOfferClassVersion
	ev.Journey = dealJourneyVersion
	ev.Nonces = map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(dealTexts(ev))) {
		ev.Nonces[name] = pg3Hex32(dealID + ":step" + strconv.FormatInt(ev.N, 10) + ":" + name)
	}
	shareCheckedNonces(events, &ev)
	return ev
}

func pg3BuyerOpenEvent() dealEvent {
	return dealEvent{
		Kind: "open",
		Open: &dealOpen{
			Type:    "purchase",
			Channel: "web",
			Intent: dealIntent{
				Verbatim:      "buy the example lamp for at most 50 USD",
				PartyRole:     dealRoleBuyer,
				MaxTotalMinor: pg3Int64Ptr(5000),
				Allowed:       []string{"pay"},
			},
			Who: dealWho{
				Name:   "Example Seller",
				Domain: "seller.example",
			},
			Terms: dealTerms{
				Item:       "example lamp",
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

func pg3DeterministicStep(t *testing.T, s *dealSession, dealID string, events []sealedEvent, at time.Time, ev dealEvent, opening bool, localOnly bool) v1PendingStep {
	t.Helper()
	fixed := new(dealEvent)
	return v1PendingStep{
		ev: fixed,
		step: dealapi.JournalStep{
			Kind: ev.Kind,
			Build: func(f dealapi.StepFacts) (dealapi.StepParts, error) {
				e := pg3FixEvent(dealID, events, at, ev)
				if e.N != f.N || e.Prev != f.Prev {
					return dealapi.StepParts{}, &stepsMovedError{dealID: dealID}
				}
				e.At = f.At
				if opening {
					e.Journey = ""
				}
				local, err := json.Marshal(e)
				if err != nil {
					return dealapi.StepParts{}, err
				}
				*fixed = e
				parts := dealapi.StepParts{Local: local}
				if !localOnly {
					parts.Record, err = s.v1Record(events, e)
					if err != nil {
						return dealapi.StepParts{}, err
					}
				}
				return parts, nil
			},
		},
	}
}
