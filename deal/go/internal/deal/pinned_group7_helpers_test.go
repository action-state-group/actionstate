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
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/action-state-group/agent-action-capsule/go/witness"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/checkpointed-local-log/go/checkpoint"
	"github.com/action-state-group/checkpointed-local-log/go/cll"
	cllwitness "github.com/action-state-group/checkpointed-local-log/go/witness"
	"github.com/fxamacker/cbor/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/veraison/go-cose"
)

// Shared deterministic helpers for actionstate#4054 Group 7 pinned-bytes tests
// (deal_terms_seal.go, deal_verifier_statement.go, deal_v0_witnessed.go,
// deal_registered_only.go, and the non-#4175 surface of deal_profile.go).
//
// Every expected file under testdata/pinned/group7/ is generated from the
// released deal/go/v0.51.0 tag (see testdata/pinned/group7/README.md).
// No network, no unpinned randomness, and no patched package functions are used.

const (
	pg7Dir          = "testdata/pinned/group7"
	pg7DealID       = "deal-7011223344556677"
	pg7OtherDealID  = "deal-7766554433221100"
	pg7WitnessURL   = "https://witness-g7.example"
	pg7WitnessURL2  = "https://witness-g7-two.example"
	pg7UnlistedURL  = "https://unlisted-g7.example"
	pg7CadenceLogID = "deal/cadence/pg7"
)

var (
	pg7BaseTime = time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC)
	pg7Producer = &dealProducer{
		Name:    "capsulectl-deal",
		Version: "0.51.0",
		Commit:  "0000000000000000000000000000000000000000",
	}
	pg7AtomicTmpRE = regexp.MustCompile(`\.capsule-[0-9]+`)
)

type pg7CounterReader struct {
	label   string
	counter uint64
	buf     []byte
}

func newPG7Reader(label string) io.Reader {
	return &pg7CounterReader{label: label}
}

func (r *pg7CounterReader) Read(p []byte) (int, error) {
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

func pg7Key(label string) ed25519.PrivateKey {
	seed := sha256.Sum256([]byte("pinned-g7-key:" + label))
	return ed25519.NewKeyFromSeed(seed[:])
}

func pg7Pub(k ed25519.PrivateKey) ed25519.PublicKey {
	pub, ok := k.Public().(ed25519.PublicKey)
	if !ok {
		panic("ed25519 key public is not ed25519.PublicKey")
	}
	return pub
}

func pg7PubHex(k ed25519.PrivateKey) string {
	return hex.EncodeToString(pg7Pub(k))
}

func pg7Secret32(label string) []byte {
	sum := sha256.Sum256([]byte("pinned-g7-secret:" + label))
	return sum[:]
}

func pg7Hex32(label string) string {
	sum := sha256.Sum256([]byte("pinned-g7-hex:" + label))
	return hex.EncodeToString(sum[:])
}

func pg7Int64(v int64) *int64 { return &v }
func pg7Bool(v bool) *bool    { return &v }

func pg7NormPath(s, dir string) string {
	if dir != "" {
		s = strings.ReplaceAll(s, dir, "<tmp>")
	}
	return pg7AtomicTmpRE.ReplaceAllString(s, ".capsule-<tmp>")
}

func pg7Marshal(t *testing.T, v any) []byte {
	t.Helper()
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	require.NoError(t, enc.Encode(v))
	return buf.Bytes()
}

func pg7RequireUniqueJSONKeys(t *testing.T, raw []byte) {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	pg7CheckJSONValueUniqueKeys(t, dec)
	_, err := dec.Token()
	require.ErrorIs(t, err, io.EOF, "unexpected trailing tokens in JSON")
}

func pg7CheckJSONValueUniqueKeys(t *testing.T, dec *json.Decoder) {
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
			pg7CheckJSONValueUniqueKeys(t, dec)
		}
		endTok, endErr := dec.Token()
		require.NoError(t, endErr)
		require.Equal(t, json.Delim('}'), endTok)
	case '[':
		for dec.More() {
			pg7CheckJSONValueUniqueKeys(t, dec)
		}
		endTok, endErr := dec.Token()
		require.NoError(t, endErr)
		require.Equal(t, json.Delim(']'), endTok)
	}
}

func pg7RawJCS(t *testing.T, raw []byte) (string, string) {
	t.Helper()
	pg7RequireUniqueJSONKeys(t, raw)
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

func pg7JCS(t *testing.T, v any) (string, string) {
	t.Helper()
	raw, err := json.Marshal(v)
	require.NoError(t, err)
	return pg7RawJCS(t, raw)
}

func pg7Compare(t *testing.T, name string, got []byte) {
	t.Helper()
	fixturePath := filepath.Join(pg7Dir, name)
	if outDir := os.Getenv("PINNED_GROUP7_OUT"); outDir != "" {
		outInfo, err := os.Stat(outDir)
		require.NoError(t, err)
		if fixInfo, err := os.Stat(pg7Dir); err == nil {
			require.False(t, os.SameFile(outInfo, fixInfo), "PINNED_GROUP7_OUT must not point to %s", pg7Dir)
		}
		require.NoError(t, os.WriteFile(filepath.Join(outDir, name), got, 0o644))
		return
	}
	want, err := os.ReadFile(fixturePath)
	require.NoError(t, err, "missing expected file %s", fixturePath)
	assert.Equal(t, string(want), string(got), name)
}

type pg7ErrRecord struct {
	Kind string `json:"kind,omitempty"`
	Text string `json:"text,omitempty"`
	Safe string `json:"safe,omitempty"`
}

func pg7ErrOf(err error, normDir string) pg7ErrRecord {
	if err == nil {
		return pg7ErrRecord{}
	}
	var kind string
	switch {
	case errors.Is(err, cli.ErrInput):
		kind = "ErrInput"
	case errors.Is(err, cli.ErrConflict):
		kind = "ErrConflict"
	case errors.Is(err, cli.ErrStatementInvalid):
		kind = "ErrStatementInvalid"
	case errors.Is(err, cli.ErrBundleInvalid):
		kind = "ErrBundleInvalid"
	case errors.Is(err, evidencebook.ErrCorrupt):
		kind = "ErrCorrupt"
	case errors.Is(err, evidencebook.ErrRefused):
		kind = "ErrRefused"
	default:
		kind = "other"
	}
	return pg7ErrRecord{
		Kind: kind,
		Text: pg7NormPath(err.Error(), normDir),
		Safe: pg7NormPath(cli.SafeError(err), normDir),
	}
}

// pg7V0Party is a deterministic local v0 deal shelf + cadence store with fixed
// keys, fixed random reader, and fixed timestamps (no network, no cli.Clock patch).
type pg7V0Party struct {
	t           *testing.T
	name        string
	dir         string
	session     *dealSession
	ownKey      ed25519.PrivateKey
	cpKey       ed25519.PrivateKey
	witnessKey  ed25519.PrivateKey
	witnessURL  string
	now         time.Time
	closed      bool
	withWitness bool
}

func newPG7V0Party(t *testing.T, label string, withWitness bool) *pg7V0Party {
	t.Helper()
	ctx := t.Context()
	dir := t.TempDir()
	ownKey := pg7Key(label + ":signing")
	cpKey := pg7Key(label + ":checkpoint")
	witnessKey := pg7Key(label + ":witness")

	ownSeedPath := filepath.Join(dir, "signing.seed")
	cpSeedPath := filepath.Join(dir, "checkpoint.seed")
	dbPath := filepath.Join(dir, "deal.db")
	require.NoError(t, os.WriteFile(ownSeedPath, []byte(hex.EncodeToString(ownKey.Seed())), 0o600))
	require.NoError(t, os.WriteFile(cpSeedPath, []byte(hex.EncodeToString(cpKey.Seed())), 0o600))

	ownPub := pg7Pub(ownKey)
	p := cli.Profile{
		Name:        label,
		Type:        "sqlite",
		Namespace:   "deal",
		Signing:     cli.Secret{File: ownSeedPath},
		TrustedKeys: []string{hex.EncodeToString(ownPub)},
	}
	p.Connection.Database = dbPath
	p.Checkpoint.Signing = cli.Secret{File: cpSeedPath}
	p.Checkpoint.TrustedKeys = []string{pg7PubHex(cpKey)}
	if withWitness {
		p.LogID = pg7CadenceLogID
		p.Checkpoint.Endpoint = pg7WitnessURL
		p.Checkpoint.PublicKey = pg7PubHex(witnessKey)
		p.Cadence.Interval = "1h"
		p.Cadence.Jitter = "0s"
		p.Cadence.PadBucket = 0
	}

	db, _, err := cli.SqliteConnection(p)
	require.NoError(t, err)
	for _, stmt := range dealIndexSchema {
		_, err = db.ExecContext(ctx, stmt)
		require.NoError(t, err)
	}
	secret := pg7Secret32(label)
	_, err = db.ExecContext(ctx, `INSERT INTO deal_store (id, secret) VALUES (1, ?)`, secret)
	require.NoError(t, err)

	originals, err := dealOriginals(p, db, []ed25519.PublicKey{ownPub})
	require.NoError(t, err)
	require.NoError(t, originals.Init(ctx))

	signer, err := evidencebook.NewEd25519Signer(ownKey)
	require.NoError(t, err)

	party := &pg7V0Party{
		t:           t,
		name:        label,
		dir:         dir,
		ownKey:      ownKey,
		cpKey:       cpKey,
		witnessKey:  witnessKey,
		witnessURL:  pg7WitnessURL,
		now:         pg7BaseTime,
		withWitness: withWitness,
	}
	clock := func() time.Time { return party.now }

	shelf, err := evidencebook.OpenSQLiteShelf(ctx, evidencebook.ShelfConfig{
		Path:          dbPath,
		LockPath:      dbPath + ".deal.lock",
		Random:        newPG7Reader("shelf:" + label),
		Operator:      label,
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
		originals: originals,
		shelf:     shelf,
		unlock:    shelf.Release,
		onBook:    true,
	}
	require.NoError(t, cli.MarkStoreOwned(ctx, db, Name, s))
	s.index = s.books()
	if withWitness {
		_, _, err := s.cadenceOf(ctx)
		require.NoError(t, err)
	}
	party.session = s

	t.Cleanup(func() {
		if !party.closed {
			party.closed = true
			assert.NoError(t, s.close())
		}
	})
	return party
}

func (p *pg7V0Party) close() {
	p.t.Helper()
	if p.closed {
		return
	}
	p.closed = true
	require.NoError(p.t, p.session.close())
}

// reopen opens a fresh dealSession against p's existing SQLite store (used
// after CLI commands that required closing the in-process lock).
func (p *pg7V0Party) reopen() {
	p.t.Helper()
	require.True(p.t, p.closed, "reopen requires closed party")
	ctx := p.t.Context()
	db, _, err := cli.SqliteConnection(p.session.p)
	require.NoError(p.t, err)
	ownPub := pg7Pub(p.ownKey)
	originals, err := dealOriginals(p.session.p, db, []ed25519.PublicKey{ownPub})
	require.NoError(p.t, err)
	signer, err := evidencebook.NewEd25519Signer(p.ownKey)
	require.NoError(p.t, err)
	clock := func() time.Time { return p.now }
	shelf, err := evidencebook.OpenSQLiteShelf(ctx, evidencebook.ShelfConfig{
		Path:          p.session.p.Connection.Database,
		LockPath:      p.session.p.Connection.Database + ".deal.lock",
		Random:        newPG7Reader("shelf-reopen:" + p.name),
		Operator:      p.name,
		Developer:     "capsulectl-deal",
		Signer:        signer,
		CheckpointKey: p.cpKey,
		Originals:     originals,
		Now:           clock,
		AuthenticatedIndexes: func(string) []evidencebook.AuthenticatedIndex {
			return []evidencebook.AuthenticatedIndex{}
		},
	})
	require.NoError(p.t, err)
	s := &dealSession{
		p:         p.session.p,
		dp:        p.session.p,
		db:        db,
		key:       p.ownKey,
		keys:      []ed25519.PublicKey{ownPub},
		secret:    pg7Secret32(p.name),
		originals: originals,
		shelf:     shelf,
		unlock:    shelf.Release,
		onBook:    true,
	}
	s.index = s.books()
	if p.withWitness {
		_, _, err := s.cadenceOf(ctx)
		require.NoError(p.t, err)
	}
	p.session = s
	p.closed = false
}

// runCLI closes p's in-process lock, writes p's profile to an isolated
// XDG_CONFIG_HOME temp dir, runs `deal <args...>`, and returns stdout/stderr/err.
func (p *pg7V0Party) runCLI(args ...string) (stdout, stderr string, err error) {
	p.t.Helper()
	p.close()
	cfgDir := p.t.TempDir()
	p.t.Setenv("XDG_CONFIG_HOME", cfgDir)
	prof := p.session.p
	require.NoError(p.t, cli.SaveProfile(prof, false))

	root := cli.NewCommandWith(dealCommands())
	var outBuf, errBuf bytes.Buffer
	root.SetOut(&outBuf)
	root.SetErr(&errBuf)
	root.SilenceErrors = true
	root.SilenceUsage = true
	fullArgs := append([]string{"--profile", prof.Name, "deal"}, args...)
	root.SetArgs(fullArgs)
	err = root.ExecuteContext(p.t.Context())
	return outBuf.String(), errBuf.String(), err
}

func pg7RunStandaloneCLI(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := cli.NewCommandWith(dealCommands())
	var outBuf, errBuf bytes.Buffer
	root.SetOut(&outBuf)
	root.SetErr(&errBuf)
	root.SilenceErrors = true
	root.SilenceUsage = true
	root.SetArgs(append([]string{"deal"}, args...))
	err = root.ExecuteContext(t.Context())
	return outBuf.String(), errBuf.String(), err
}

// sealV0Step seals ev onto dealID's v0 book deterministically at p.now without
// calling fixStep/cli.Clock.
func (p *pg7V0Party) sealV0Step(dealID string, events []sealedEvent, ev dealEvent, create bool) sealedEvent {
	p.t.Helper()
	ctx := p.t.Context()
	require.NoError(p.t, p.session.useDeal(ctx, dealID, create))

	ev.DealID = dealID
	ev.N = int64(len(events) + 1)
	ev.At = p.now.UTC().Truncate(time.Second).Format("2006-01-02T15:04:05Z")
	ev.Prev = ""
	if len(events) > 0 {
		ev.Prev = events[len(events)-1].Digest
	}
	ev.Producer = pg7Producer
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
	if ev.Nonces == nil {
		ev.Nonces = map[string]string{}
	}
	for _, name := range slices.Sorted(maps.Keys(dealTexts(ev))) {
		if ev.Nonces[name] == "" {
			ev.Nonces[name] = pg7Hex32("nonce:" + dealID + ":" + ev.Kind + ":" + ev.At + ":" + name)
		}
	}

	request, digest, err := p.session.stepRequest(events, ev, dealCapsuleCurrent)
	require.NoError(p.t, err)
	require.NoError(p.t, checkSealable(request.Payload, events, ev))
	at, entry, err := p.session.bookStepEntry(events, ev, request.Payload)
	require.NoError(p.t, err)
	// Keep only LocalField (the sole field bookStep reads) so Book.AppendCapsule's
	// map iteration over entry.Fields has a single deterministic order.
	entry.Fields = map[string]string{dealprofile.LocalField: entry.Fields[dealprofile.LocalField]}
	record, err := p.session.appendBook(ctx, at, request, entry)
	require.NoError(p.t, err)
	require.Len(p.t, record.Header.PayloadCommitments, 1)
	require.Equal(p.t, digest, record.Header.PayloadCommitments[0])
	_, err = p.session.book.CheckpointAt(ctx, at)
	require.NoError(p.t, err)
	return sealedEvent{CapsuleID: record.RecordID, Digest: digest, Sequence: record.Seq, Event: ev}
}

func (p *pg7V0Party) openV0Deal(dealID string) []sealedEvent {
	p.t.Helper()
	open := &dealOpen{
		Type:    "purchase",
		Channel: "web",
		Intent: dealIntent{
			Verbatim:      "Buy the synthetic lamp",
			MaxTotalMinor: pg7Int64(5000),
			Allowed:       []string{"pay"},
		},
		Who:   dealWho{Name: "Shop Example", Domain: "shop.example"},
		Terms: dealTerms{Item: "example lamp", PriceMinor: pg7Int64(4500), Currency: "USD"},
	}
	require.NoError(p.t, normalizeOpen(open))
	se := p.sealV0Step(dealID, nil, dealEvent{Kind: "open", Open: open}, true)
	return []sealedEvent{se}
}

// buildKeepBundle assembles a deterministic keep-audience v0 copy bundle JSON
// for dealID directly from p's book (with standalone signed report, matching
// `deal report --bundle`).
func (p *pg7V0Party) buildKeepBundle(dealID string, events []sealedEvent) []byte {
	p.t.Helper()
	ctx := p.t.Context()
	require.NoError(p.t, p.session.useDeal(ctx, dealID, false))
	report, err := p.session.dealReportFor(ctx, events)
	require.NoError(p.t, err)
	b, err := p.session.dealReportBundle(ctx, events, report, dealprofile.AudienceKeep, "", true, "")
	require.NoError(p.t, err)
	raw, err := json.Marshal(b)
	require.NoError(p.t, err)
	return raw
}

// buildSharedBundle assembles a deterministic shared-audience v0 copy bundle JSON.
func (p *pg7V0Party) buildSharedBundle(dealID string, events []sealedEvent, audience string) []byte {
	p.t.Helper()
	ctx := p.t.Context()
	require.NoError(p.t, p.session.useDeal(ctx, dealID, false))
	report, err := p.session.dealReportFor(ctx, events)
	require.NoError(p.t, err)
	b, err := p.session.dealReportBundle(ctx, events, report, audience, "", true, dealRefereeOf(audience, "counterparty.example"))
	require.NoError(p.t, err)
	raw, err := json.Marshal(b)
	require.NoError(p.t, err)
	return raw
}

// pg7MintReceipt builds a deterministic SCITT COSE_Sign1 witness receipt.
// When continues is non-empty, it attaches cll-continuity status 1 over the
// checkpoint digest; when hostedNoProof is true, it marks the hosted label
// without cll-continuity.
func pg7MintReceipt(t *testing.T, entry []byte, key ed25519.PrivateKey, iat time.Time, continues []byte, hostedNoProof bool) []byte {
	t.Helper()
	proof, err := cbor.Marshal([]any{int64(1), int64(0), [][]byte{}})
	require.NoError(t, err)
	leaf := sha256.Sum256(append([]byte{0}, entry...))
	message := cose.NewSign1Message()
	message.Headers.Protected.SetAlgorithm(cose.AlgorithmEdDSA)
	message.Headers.Protected[int64(395)] = int64(1)
	if !iat.IsZero() {
		message.Headers.Protected[int64(15)] = map[any]any{int64(6): iat.Unix()}
	}
	if len(continues) > 0 {
		message.Headers.Protected[int64(-65538)] = []any{uint64(1), pg7CheckpointDigest(t, continues)}
	}
	if hostedNoProof {
		message.Headers.Protected[int64(-65537)] = "countersigned-observed"
	}
	message.Headers.Unprotected[int64(396)] = map[any]any{int64(-1): []any{proof}}
	message.Payload = leaf[:]
	signer, err := cose.NewSigner(cose.AlgorithmEdDSA, key)
	require.NoError(t, err)
	require.NoError(t, message.Sign(newPG7Reader("cose-sign"), nil, signer))
	message.Payload = nil
	encoded, err := message.MarshalCBOR()
	require.NoError(t, err)
	return encoded
}

// pg7CheckpointDigest computes the COSE Sig_structure digest of a signed
// checkpoint statement (matching cll-continuity verification).
func pg7CheckpointDigest(t *testing.T, statement []byte) []byte {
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

// tickAndDeliver runs one cadence tick at p.now and optionally commits a
// deterministic witness receipt on the cadence log and witnesses the tick.
func (p *pg7V0Party) tickAndDeliver(advance time.Duration, deliverKey ed25519.PrivateKey, iat time.Time, continues bool, markCadence bool) uint64 {
	p.t.Helper()
	ctx := p.t.Context()
	p.now = p.now.Add(advance)
	tick, err := p.session.cadence.Tick(ctx, p.now)
	require.NoError(p.t, err)
	require.True(p.t, tick.Ticked, "cadence tick must be due")
	cpSize := tick.Tick.CheckpointSize
	if deliverKey == nil {
		return cpSize
	}
	service, err := cli.ServiceID(p.session.p)
	require.NoError(p.t, err)
	target, err := openOwnedTarget(ctx, p.session.p, cli.UseCLL, p.session)
	require.NoError(p.t, err)
	state, err := target.Log.GetWitness(ctx, service, cpSize)
	require.NoError(p.t, err)
	rec, err := checkpoint.ParseRecord(state.Checkpoint)
	require.NoError(p.t, err)
	entry, err := rec.EntryHash()
	require.NoError(p.t, err)
	var cont []byte
	if continues {
		cont = state.Checkpoint
	}
	receiptBytes := pg7MintReceipt(p.t, entry, deliverKey, iat, cont, !continues)
	leafIdx := int64(0)
	treeSize := int64(1)
	next := state
	next.Receipt = &cll.WitnessReceiptState{
		Bytes:           receiptBytes,
		EntryHash:       hex.EncodeToString(entry),
		EntryHashScheme: cllwitness.EntryHashSchemeCheckpointDigest,
		LeafIndex:       &leafIdx,
		TreeSize:        &treeSize,
	}
	require.NoError(p.t, target.Log.CommitWitness(ctx, state.Attempts, next))
	require.NoError(p.t, target.Close())
	if markCadence {
		c, cp, err := p.session.cadenceOf(ctx)
		require.NoError(p.t, err)
		require.NoError(p.t, p.session.witnessNativeTicks(ctx, c, cp))
		gotTick, gErr := c.Get(ctx, tick.Tick.N)
		require.NoError(p.t, gErr)
		if !gotTick.Witnessed {
			check, wErr := c.Witnessed(ctx, tick.Tick.N, evidencebook.WitnessReceipt{
				TSURL:     p.witnessURL,
				EntryHash: hex.EncodeToString(entry),
				Receipt:   receiptBytes,
				LeafIndex: 0,
				TreeSize:  1,
			})
			require.NoError(p.t, wErr)
			require.Equal(p.t, evidencebook.WitnessVerified, check.State, "witness check failed: %s", check.Reason)
		}
	}
	return cpSize
}

type pg7WitnessRowSpec struct {
	Name          string   `json:"name"`
	Endpoint      string   `json:"endpoint,omitempty"`
	KeyIDs        []string `json:"key_ids"`
	PublicKeyHex  string   `json:"public_key_hex,omitempty"`
	IndependentOf []string `json:"independent_of,omitempty"`
	OwnWitness    bool     `json:"own_witness,omitempty"`
}

func pg7WriteDirectory(t *testing.T, dir string, filename string, rows ...pg7WitnessRowSpec) (string, witness.Directory, witnessRows) {
	t.Helper()
	type dirDoc struct {
		Version   string              `json:"version"`
		Witnesses []pg7WitnessRowSpec `json:"witnesses"`
	}
	raw, err := json.Marshal(dirDoc{Version: "1", Witnesses: rows})
	require.NoError(t, err)
	path := filepath.Join(dir, filename)
	require.NoError(t, os.WriteFile(path, raw, 0o600))
	parsed, err := witness.ParseDirectory(raw)
	require.NoError(t, err)
	wrows := decodeWitnessRows(raw)
	return path, parsed, wrows
}

// pg7MakeDKIMEmail builds a deterministic synthetic DKIM-signed RFC 822 email
// and its sealed key records using fixed Ed25519 keys and a fixed DKIM t=
// timestamp (RFC 6376 simple/simple + RFC 8463 ed25519-sha256; zero network,
// zero wall-clock).
func pg7MakeDKIMEmail(t *testing.T, keyLabel, domain, selector, fromAddr, dateHeader, subject, body string, headerKeys []string, keySource string) *merchantEmail {
	t.Helper()
	key := pg7Key("dkim:" + keyLabel)
	pub := pg7Pub(key)
	headerLines := map[string]string{
		"From":       "From: " + fromAddr + "\r\n",
		"To":         "To: buyer@mail.example\r\n",
		"Date":       "Date: " + dateHeader + "\r\n",
		"Subject":    "Subject: " + subject + "\r\n",
		"Message-ID": "Message-ID: <" + keyLabel + "@" + domain + ">\r\n",
	}
	rawMsg := headerLines["From"] + headerLines["To"] + headerLines["Date"] + headerLines["Subject"] + headerLines["Message-ID"] + "\r\n" + body
	var fullMsg string
	if len(headerKeys) > 0 {
		bodyHash := sha256.Sum256([]byte(body))
		bh := base64.StdEncoding.EncodeToString(bodyHash[:])
		dkimPrefix := "DKIM-Signature: v=1; a=ed25519-sha256; c=simple/simple; d=" + domain +
			"; s=" + selector + "; t=1762077600; h=" + strings.Join(headerKeys, ":") +
			"; bh=" + bh + "; b="
		var signInput bytes.Buffer
		for _, hk := range headerKeys {
			line, ok := headerLines[hk]
			require.True(t, ok, "unknown DKIM header key %q", hk)
			signInput.WriteString(line)
		}
		signInput.WriteString(dkimPrefix)
		hdrHash := sha256.Sum256(signInput.Bytes())
		sig := ed25519.Sign(key, hdrHash[:])
		fullMsg = dkimPrefix + base64.StdEncoding.EncodeToString(sig) + "\r\n" + rawMsg
	} else {
		fullMsg = rawMsg
	}
	keys := []dkimKeyRecord{{
		Name: selector + "._domainkey." + domain,
		TXT:  []string{"v=DKIM1; k=ed25519; p=" + base64.StdEncoding.EncodeToString(pub)},
	}}
	e := &merchantEmail{
		Raw:       []byte(fullMsg),
		Keys:      keys,
		KeySource: keySource,
	}
	v, err := e.recheck(e.Raw)
	require.NoError(t, err)
	if len(headerKeys) > 0 {
		require.Equal(t, "pass", v.Result, "synthetic DKIM email %s must verify", keyLabel)
	}
	e.DKIM = v
	return e
}

// pg7MakeReconcileResult builds a deterministic valid ec:deal-reconcile@1
// DealReconcileResult citing the two half digests ownDigest and peerDigest.
func pg7MakeReconcileResult(dealID, peerKeyHex, ownDigest, peerDigest, generatedAt string, matched int) evidencebook.DealReconcileResult {
	_ = dealID
	evRefs := []evidencebook.EvidenceRef{
		{Digest: ownDigest, DigestAlg: "SHA-256"},
		{Digest: peerDigest, DigestAlg: "SHA-256"},
	}
	verdict := "met"
	suff := "SATISFIED"
	presStatus := "SATISFIED"
	var tallies evidencebook.ResultTallies
	tallies.Matched = matched
	if matched == 0 {
		verdict = "not_evaluable"
		suff = "GAP"
		presStatus = "INSUFFICIENT"
		tallies.Insufficient = 1
	}
	claim := func(id, req string) evidencebook.ReconcileClaim {
		return evidencebook.ReconcileClaim{
			ID:             id,
			Type:           "reconcile",
			ContractRef:    evidencebook.DealReconcileContractRef,
			RequirementRef: req,
			Tier:           "recomputed",
			Grade:          "self-attested",
			Sufficiency:    suff,
			Verdict:        verdict,
			Evidence:       evRefs,
			Proofs:         []evidencebook.EvidenceRef{},
			Presentation: evidencebook.ResultPresentation{
				Kind:     "disclosure",
				Status:   presStatus,
				Evidence: evRefs,
			},
			Reconcile: evidencebook.ReconcileBody{
				JoinKey:       "deal_id",
				Peer:          peerKeyHex,
				Period:        evidencebook.ResultPeriod{Start: "2026-11-02T10:00:00Z", End: "2026-11-02T10:05:00Z"},
				Tallies:       tallies,
				StateOfRecord: "none",
			},
		}
	}
	res := evidencebook.DealReconcileResult{
		ResultVersion: "evidence-result-v0",
		GeneratedAt:   generatedAt,
		Claims: []evidencebook.ReconcileClaim{
			claim("reconcile-amount", "amount-commitment-matched"),
			claim("reconcile-currency", "currency-commitment-matched"),
		},
	}
	res.Aggregate.Coverage.EvaluatedPopulation = 2
	if matched > 0 {
		res.Aggregate.Buckets.Met = []string{"reconcile-amount", "reconcile-currency"}
		res.Aggregate.Buckets.NotMet = []string{}
		res.Aggregate.Buckets.NotEvaluable = []string{}
	} else {
		res.Aggregate.Buckets.Met = []string{}
		res.Aggregate.Buckets.NotMet = []string{}
		res.Aggregate.Buckets.NotEvaluable = []string{"reconcile-amount", "reconcile-currency"}
	}
	return res
}

func pg7CheckRFC3339InWindow(t *testing.T, ts string, before, after time.Time) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, ts)
	require.NoError(t, err, "timestamp %q must be RFC3339", ts)
	require.False(t, parsed.Before(before), "timestamp %s before window start %s", parsed, before)
	require.False(t, parsed.After(after), "timestamp %s after window end %s", parsed, after)
	return parsed
}

func pg7UnmarshalStrict(t *testing.T, raw []byte, dst any) {
	t.Helper()
	pg7RequireUniqueJSONKeys(t, raw)
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	require.NoError(t, dec.Decode(dst))
	var trailing any
	require.ErrorIs(t, dec.Decode(&trailing), io.EOF, "unexpected trailing bytes after JSON value")
}
