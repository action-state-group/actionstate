// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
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
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	emit "github.com/action-state-group/capsule-evidence/go"
	"github.com/action-state-group/capsule-evidence/go/artifact"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Fixed-byte tests for the three store-reading functions in deal_halves.go:
// ownDealHalf, peerCopy, and closeOpenings (actionstate#4054, group 1).
//
// Every expected file under testdata/pinned/halves/ was produced from the
// released deal/go/v0.51.0 tag (see testdata/pinned/halves/README.md).
// No network, no wall clock, no system randomness, and no patched package
// functions are used: every key, secret, nonce, and timestamp is fixed.

const pinnedHalvesDir = "testdata/pinned/halves"

var (
	pinnedHalvesBaseTime = time.Date(2026, 10, 19, 10, 0, 0, 0, time.UTC)
	pinnedHalvesProducer = &dealProducer{
		Name:    "capsulectl-deal",
		Version: "0.51.0",
		Commit:  "0000000000000000000000000000000000000000",
	}
)

const (
	pinnedDealID      = "deal-0123456789abcdef"
	pinnedOtherDealID = "deal-fedcba9876543210"
)

// pinnedCounterReader is a deterministic io.Reader backed by SHA-256 over a
// fixed label and a 64-bit counter, passed to evidencebook.ShelfConfig.Random.
type pinnedCounterReader struct {
	label   string
	counter uint64
	buf     []byte
}

func newPinnedReader(label string) io.Reader {
	return &pinnedCounterReader{label: label}
}

func (r *pinnedCounterReader) Read(p []byte) (int, error) {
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

func pinnedEd25519Key(label string) ed25519.PrivateKey {
	seed := sha256.Sum256([]byte("pinned-halves-key:" + label))
	return ed25519.NewKeyFromSeed(seed[:])
}

func pinnedPubHex(k ed25519.PrivateKey) string {
	pub, ok := k.Public().(ed25519.PublicKey)
	if !ok {
		panic("ed25519 private key public key is not ed25519.PublicKey")
	}
	return hex.EncodeToString(pub)
}

func pinnedSecret32(label string) []byte {
	sum := sha256.Sum256([]byte("pinned-halves-secret:" + label))
	return sum[:]
}

func pinnedHex32(label string) string {
	sum := sha256.Sum256([]byte("pinned-halves-nonce:" + label))
	return hex.EncodeToString(sum[:])
}

func pinnedInt64Ptr(v int64) *int64 { return &v }
func pinnedBoolPtr(v bool) *bool    { return &v }

func pinnedCompare(t *testing.T, name string, got []byte) {
	t.Helper()
	fixturePath := filepath.Join(pinnedHalvesDir, name)
	want, readErr := os.ReadFile(fixturePath)
	if outDir := os.Getenv("PINNED_HALVES_OUT"); outDir != "" {
		outInfo, err := os.Stat(outDir)
		require.NoError(t, err)
		if fixInfo, err := os.Stat(pinnedHalvesDir); err == nil {
			require.False(t, os.SameFile(outInfo, fixInfo), "PINNED_HALVES_OUT must not point to %s", pinnedHalvesDir)
		}
		require.NoError(t, os.WriteFile(filepath.Join(outDir, name), got, 0o644))
	}
	require.NoError(t, readErr, "missing expected file %s", fixturePath)
	assert.Equal(t, string(want), string(got), name)
}

func pinnedMarshal(t *testing.T, v any) []byte {
	t.Helper()
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	require.NoError(t, enc.Encode(v))
	return buf.Bytes()
}

func pinnedErrInfo(err error) (kind, text, safe string) {
	if err == nil {
		return "", "", ""
	}
	switch {
	case errors.Is(err, cli.ErrInput):
		kind = "ErrInput"
	case errors.Is(err, cli.ErrConflict):
		kind = "ErrConflict"
	case errors.Is(err, cli.ErrReadOnlyCLL):
		kind = "ErrReadOnlyCLL"
	default:
		kind = "other"
	}
	return kind, err.Error(), cli.SafeError(err)
}

// pinnedHalvesStore holds a deterministic SQLite deal store and session with
// fixed keys, fixed secret, fixed shelf clock, and fixed shelf random source.
type pinnedHalvesStore struct {
	t         *testing.T
	caseLabel string
	dbPath    string
	session   *dealSession
	ownKey    ed25519.PrivateKey
	cpKey     ed25519.PrivateKey
	peerKey   ed25519.PrivateKey
	altKey    ed25519.PrivateKey
	dealID    string
	events    []sealedEvent
}

func newPinnedHalvesStore(t *testing.T, caseLabel, dealID string, extraTrusted ...ed25519.PrivateKey) *pinnedHalvesStore {
	t.Helper()
	ctx := t.Context()
	dir := t.TempDir()
	ownKey := pinnedEd25519Key("own-signing")
	cpKey := pinnedEd25519Key("own-checkpoint")
	peerKey := pinnedEd25519Key("peer-signing")
	altKey := pinnedEd25519Key("alt-signing")

	ownSeedPath := filepath.Join(dir, "signing.seed")
	cpSeedPath := filepath.Join(dir, "checkpoint.seed")
	dbPath := filepath.Join(dir, "deal.db")
	require.NoError(t, os.WriteFile(ownSeedPath, []byte(hex.EncodeToString(ownKey.Seed())), 0o600))
	require.NoError(t, os.WriteFile(cpSeedPath, []byte(hex.EncodeToString(cpKey.Seed())), 0o600))

	ownPub, ok := ownKey.Public().(ed25519.PublicKey)
	require.True(t, ok)
	trustedHex := []string{pinnedPubHex(ownKey)}
	trustedPubs := []ed25519.PublicKey{ownPub}
	for _, k := range extraTrusted {
		trustedHex = append(trustedHex, pinnedPubHex(k))
		pub, ok := k.Public().(ed25519.PublicKey)
		require.True(t, ok)
		trustedPubs = append(trustedPubs, pub)
	}

	p := cli.Profile{
		Name:        "deal",
		Type:        "sqlite",
		Namespace:   "deal",
		LogID:       dealLogID(dealID),
		Signing:     cli.Secret{File: ownSeedPath},
		TrustedKeys: trustedHex,
	}
	p.Connection.Database = dbPath
	p.Checkpoint.Signing = cli.Secret{File: cpSeedPath}
	p.Checkpoint.TrustedKeys = []string{pinnedPubHex(cpKey)}

	db, _, err := cli.SqliteConnection(p)
	require.NoError(t, err)

	for _, stmt := range dealIndexSchema {
		_, err = db.ExecContext(ctx, stmt)
		require.NoError(t, err)
	}
	secret := pinnedSecret32("store")
	dkey := dealprofile.DealKey(secret, dealID)
	_, err = db.ExecContext(ctx, `INSERT INTO deal_store (id, secret) VALUES (1, ?)`, secret)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO deal_keys (deal_id, deal_key) VALUES (?, ?)`, dealID, dkey)
	require.NoError(t, err)

	originals, err := dealOriginals(p, db, trustedPubs)
	require.NoError(t, err)
	require.NoError(t, originals.Init(ctx))

	s := &dealSession{
		p:         p,
		dp:        p,
		db:        db,
		key:       ownKey,
		keys:      trustedPubs,
		secret:    secret,
		dkey:      dkey,
		originals: originals,
		onBook:    true,
	}

	ps := &pinnedHalvesStore{
		t:         t,
		caseLabel: caseLabel,
		dbPath:    dbPath,
		session:   s,
		ownKey:    ownKey,
		cpKey:     cpKey,
		peerKey:   peerKey,
		altKey:    altKey,
		dealID:    dealID,
	}
	ps.reopenBook(nil)

	t.Cleanup(func() {
		assert.NoError(t, s.close())
	})
	return ps
}

// reopenBook releases any open shelf/target handle on ps.session, reopens the
// shelf and book (validating and committing any newly staged book_records into
// CLL via Book.Open), and optionally cuts a signed checkpoint at checkpointAt.
func (ps *pinnedHalvesStore) reopenBook(checkpointAt *time.Time) {
	ps.t.Helper()
	ctx := ps.t.Context()
	s := ps.session
	if s.t != nil {
		require.NoError(ps.t, s.t.Close())
		s.t = nil
	}
	if s.unlock != nil {
		require.NoError(ps.t, s.unlock())
		s.unlock = nil
		s.shelf = nil
		s.book = nil
	}

	signer, err := evidencebook.NewEd25519Signer(ps.ownKey)
	require.NoError(ps.t, err)

	shelf, err := evidencebook.OpenSQLiteShelf(ctx, evidencebook.ShelfConfig{
		Path:          ps.dbPath,
		LockPath:      ps.dbPath + ".deal.lock",
		Random:        newPinnedReader("shelf:" + ps.caseLabel),
		Operator:      s.operator(),
		Developer:     "capsulectl-deal",
		Signer:        signer,
		CheckpointKey: ps.cpKey,
		Originals:     s.originals,
		Now: func() time.Time {
			if !s.inFlight.IsZero() {
				return s.inFlight
			}
			return pinnedHalvesBaseTime
		},
		AuthenticatedIndexes: func(string) []evidencebook.AuthenticatedIndex {
			return []evidencebook.AuthenticatedIndex{}
		},
	})
	require.NoError(ps.t, err)
	s.shelf = shelf
	s.unlock = shelf.Release

	require.NoError(ps.t, cli.MarkStoreOwned(ctx, s.db, Name, s))
	s.index = s.books()

	book, err := shelf.Open(ctx, dealLogID(ps.dealID))
	require.NoError(ps.t, err)
	s.book = book

	if checkpointAt != nil {
		_, err = book.CheckpointAt(ctx, checkpointAt.UTC())
		require.NoError(ps.t, err)
	}

	target, err := openOwnedTarget(ctx, s.dp, cli.UseRead, s)
	require.NoError(ps.t, err)
	s.t = target
}

// fixEvent populates deterministic metadata and nonces without reading
// cli.Clock or crypto/rand.
func (ps *pinnedHalvesStore) fixEvent(at time.Time, ev dealEvent) dealEvent {
	ev.DealID = ps.dealID
	ev.N = int64(len(ps.events) + 1)
	ev.At = at.UTC().Truncate(time.Second).Format("2006-01-02T15:04:05Z")
	ev.Prev = ""
	if len(ps.events) > 0 {
		ev.Prev = ps.events[len(ps.events)-1].Digest
	}
	ev.Producer = pinnedHalvesProducer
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
		ev.Nonces[name] = pinnedHex32(ps.dealID + ":" + strconv.FormatInt(ev.N, 10) + ":" + name)
	}
	shareCheckedNonces(ps.events, &ev)
	return ev
}

// appendStep seals one step onto the book deterministically without reading
// crypto/rand or the wall clock. evidencebook's Book.AppendCapsule draws field
// commitment nonces from crypto/rand in Go map order (store/commitment.go), so
// this helper builds the identical header and field openings with fixed nonces,
// writes them into originals and book_records, and reopens the book through
// evidencebook.Shelf.Open (which verifies every record and commits it to CLL).
func (ps *pinnedHalvesStore) appendStep(at time.Time, ev dealEvent, checkpoint bool) sealedEvent {
	ps.t.Helper()
	return ps.appendStepWithEntryEdit(at, ev, checkpoint, nil)
}

func (ps *pinnedHalvesStore) appendStepWithEntryEdit(at time.Time, ev dealEvent, checkpoint bool, editEntry func(*evidencebook.Entry)) sealedEvent {
	ps.t.Helper()
	return ps.appendStepWithEdits(at, ev, checkpoint, editEntry, nil)
}

func (ps *pinnedHalvesStore) appendStepWithEdits(at time.Time, ev dealEvent, checkpoint bool, editEntry func(*evidencebook.Entry), editOriginals func([]artifact.Artifact) []artifact.Artifact) sealedEvent {
	ps.t.Helper()
	ctx := ps.t.Context()
	s := ps.session
	ev = ps.fixEvent(at, ev)
	req, digest, err := s.stepRequest(ps.events, ev, dealCapsuleCurrent)
	require.NoError(ps.t, err)
	require.NoError(ps.t, checkSealable(req.Payload, ps.events, ev))
	stepAt, entry, err := s.bookStepEntry(ps.events, ev, req.Payload)
	require.NoError(ps.t, err)
	if editEntry != nil {
		editEntry(&entry)
	}

	plain, err := cli.Seal(req, ps.ownKey)
	require.NoError(ps.t, err)
	require.Empty(ps.t, cli.MissingBindings(plain))

	seq := uint64(len(ps.events) + 1)
	fieldOpenings := make([]artifact.Artifact, 0, len(entry.Fields))
	fieldCommitments := make(map[string]string, len(entry.Fields))
	for _, field := range slices.Sorted(maps.Keys(entry.Fields)) {
		opening := evidencebook.Opening{
			Nonce: pinnedHex32(ps.caseLabel + ":seq" + strconv.FormatUint(seq, 10) + ":field:" + field),
			Text:  entry.Fields[field],
		}
		oRaw, mErr := json.Marshal(opening)
		require.NoError(ps.t, mErr)
		oGeneric, dErr := cli.DecodeBundleJSON(oRaw)
		require.NoError(ps.t, dErr)
		oBytes, jErr := canonical.JCS(oGeneric)
		require.NoError(ps.t, jErr)
		fieldOpenings = append(fieldOpenings, artifact.Artifact{
			Name:    dealOpeningPrefix + field,
			State:   artifact.Present,
			Content: oBytes,
		})
		fieldCommitments[field] = cli.BytesDigest(oBytes)
	}

	header := evidencebook.Header{
		Version:            evidencebook.HeaderVersion,
		BookID:             dealLogID(ps.dealID),
		Seq:                seq,
		RecordType:         entry.RecordType,
		EpistemicType:      entry.EpistemicType,
		CommittedAt:        stepAt.UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano),
		Links:              append([]evidencebook.Link{}, entry.Links...),
		SubjectRef:         entry.SubjectRef,
		PayloadCommitments: []string{digest},
		FieldCommitments:   fieldCommitments,
		CommitAlg:          evidencebook.CommitAlgNonce256,
		RetentionState:     evidencebook.Available,
	}
	if entry.Correlation != (evidencebook.Correlation{}) {
		corr := entry.Correlation
		header.Correlation = &corr
	}
	headerRaw, err := json.Marshal(header)
	require.NoError(ps.t, err)
	headerGeneric, err := cli.DecodeBundleJSON(headerRaw)
	require.NoError(ps.t, err)
	headerBytes, err := canonical.JCS(headerGeneric)
	require.NoError(ps.t, err)

	identity, err := emit.NewEd25519SigningIdentity(ps.ownKey)
	require.NoError(ps.t, err)
	sealInput := emit.SealInput{Capsule: req.Capsule, Identity: identity, Payload: req.Payload}
	sealInput.Capsule.Extensions = append(
		append([]emit.Extension(nil), req.Capsule.Extensions...),
		emit.Extension{Name: evidencebook.RecordHeaderMember, Value: headerBytes},
	)
	sealed, err := emit.Seal(sealInput)
	require.NoError(ps.t, err)

	allOriginals := append(append([]artifact.Artifact(nil), plain.Artifacts...), fieldOpenings...)
	if editOriginals != nil {
		allOriginals = editOriginals(allOriginals)
	}
	held := artifact.Record{
		CapsuleID:        sealed.CapsuleID,
		Capsule:          sealed.Payload,
		ProducerEnvelope: sealed.Envelope,
		Artifacts:        allOriginals,
	}
	require.NoError(ps.t, s.originals.Put(ctx, held))

	_, err = s.db.ExecContext(
		ctx,
		`INSERT INTO book_records (book_id, seq, record_id, header, capsule, envelope) VALUES (?,?,?,?,?,?)`,
		dealLogID(ps.dealID), seq, sealed.CapsuleID, headerBytes, sealed.Payload, sealed.Envelope,
	)
	require.NoError(ps.t, err)
	_, err = s.db.ExecContext(
		ctx,
		`INSERT OR IGNORE INTO shelf_logs (log_id, kind) VALUES (?, 'book')`,
		dealLogID(ps.dealID),
	)
	require.NoError(ps.t, err)

	var cpTime *time.Time
	if checkpoint {
		cpTime = &stepAt
	}
	ps.reopenBook(cpTime)

	se := sealedEvent{CapsuleID: sealed.CapsuleID, Digest: digest, Sequence: seq, Event: ev}
	ps.events = append(ps.events, se)
	return se
}

func pinnedBuyerOpenEvent() dealEvent {
	return dealEvent{
		Kind: "open",
		Open: &dealOpen{
			Type:    "purchase",
			Channel: "web",
			Intent: dealIntent{
				Verbatim:      "buy me the example bicycle for at most 1900",
				MaxTotalMinor: pinnedInt64Ptr(190000),
				Allowed:       []string{"pay"},
			},
			Who: dealWho{
				Name:   "Example Seller",
				Domain: "seller.example",
			},
			Terms: dealTerms{
				Item:       "example bicycle",
				PriceMinor: pinnedInt64Ptr(190000),
				Currency:   "USD",
			},
			Recourse: dealRecourse{
				Rail:       "card",
				Refundable: pinnedBoolPtr(false),
			},
		},
	}
}

func pinnedTypedSellerOpenEvent() dealEvent {
	return dealEvent{
		Kind: "open",
		Open: &dealOpen{
			Type:    "purchase",
			Demo:    true,
			Channel: "web",
			Records: recordsTyped,
			Intent: dealIntent{
				Verbatim:  "Sell my example bicycle; ask 1900",
				PartyRole: dealRoleSeller,
				Asked:     dealTerms{Item: "example bicycle", Quantity: 1},
				Allowed:   []string{"offer", "commit", "share_contact"},
			},
			Who: dealWho{
				Name:   "Example Buyer",
				Domain: "buyer.example",
			},
			Terms: dealTerms{
				Item:       "example bicycle",
				Quantity:   1,
				PriceMinor: pinnedInt64Ptr(190000),
				Currency:   "USD",
			},
			Recourse: dealRecourse{
				Rail:       "card",
				Refundable: pinnedBoolPtr(false),
			},
		},
	}
}

func pinnedReceivedCloseEvent(delivered *dealTerms, outcome string) dealEvent {
	return dealEvent{
		Kind: "close",
		Close: &dealCloseResult{
			dealCloseInput: dealCloseInput{
				Status:    "received",
				Delivered: delivered,
			},
			Outcome:     outcome,
			Differences: []dealDifference{},
		},
	}
}

func pinnedNotReceivedCloseEvent() dealEvent {
	return dealEvent{
		Kind: "close",
		Close: &dealCloseResult{
			dealCloseInput: dealCloseInput{
				Status: "not_received",
				Reason: "not_delivered",
			},
			Outcome:     "mismatch",
			Differences: []dealDifference{},
		},
	}
}

func pinnedLateEvidenceEvent(closeCapsuleID string) dealEvent {
	return dealEvent{
		Kind:     "evidence",
		Confirms: closeCapsuleID,
		Evidence: &dealEvidence{
			About:  "the parcel arrived",
			Source: "agent",
		},
	}
}

func pinnedRecordBundleJSON(t *testing.T, ps *pinnedHalvesStore) []byte {
	t.Helper()
	ctx := t.Context()
	records := make([]interface{}, 0, len(ps.events))
	for _, se := range ps.events {
		capObj, err := cli.GetCapsuleWithKeys(ctx, ps.session.t.Artifacts, se.CapsuleID, ps.session.coseKeys)
		require.NoError(t, err)
		records = append(records, capObj)
	}
	raw, err := json.Marshal(struct {
		BundleKind string        `json:"bundle_kind"`
		Records    []interface{} `json:"records"`
	}{
		BundleKind: "evidence-bundle/v2",
		Records:    records,
	})
	require.NoError(t, err)
	return raw
}

// --- Expected-output schemas (named structs) ---

type pinnedOwnHalfCase struct {
	Name       string                          `json:"name"`
	HasHalf    bool                            `json:"has_half"`
	RecordID   string                          `json:"record_id,omitempty"`
	Book       string                          `json:"book,omitempty"`
	Digest     string                          `json:"digest,omitempty"`
	Octets     string                          `json:"octets,omitempty"`
	OctetsHash string                          `json:"octets_sha256,omitempty"`
	RecordedAt string                          `json:"recorded_at,omitempty"`
	HeaderJCS  string                          `json:"header_jcs,omitempty"`
	Openings   map[string]evidencebook.Opening `json:"openings,omitempty"`
	ErrorKind  string                          `json:"error_kind,omitempty"`
	Error      string                          `json:"error,omitempty"`
	SafeError  string                          `json:"safe_error,omitempty"`
}

type pinnedOwnHalfSuite struct {
	Target string              `json:"target"`
	Cases  []pinnedOwnHalfCase `json:"cases"`
}

type pinnedPeerCopyCase struct {
	Name         string `json:"name"`
	Pinned       string `json:"pinned,omitempty"`
	BundleJCS    string `json:"bundle_jcs,omitempty"`
	BundleSHA256 string `json:"bundle_jcs_sha256,omitempty"`
	ErrorKind    string `json:"error_kind,omitempty"`
	Error        string `json:"error,omitempty"`
	SafeError    string `json:"safe_error,omitempty"`
}

type pinnedPeerCopySuite struct {
	Target string               `json:"target"`
	Cases  []pinnedPeerCopyCase `json:"cases"`
}

type pinnedCloseOpeningsCase struct {
	Name           string `json:"name"`
	HasOpenings    bool   `json:"has_openings"`
	Why            string `json:"why,omitempty"`
	OpeningsJCS    string `json:"openings_jcs,omitempty"`
	OpeningsSHA256 string `json:"openings_jcs_sha256,omitempty"`
	ErrorKind      string `json:"error_kind,omitempty"`
	Error          string `json:"error,omitempty"`
	SafeError      string `json:"safe_error,omitempty"`
}

type pinnedCloseOpeningsSuite struct {
	Target string                    `json:"target"`
	Cases  []pinnedCloseOpeningsCase `json:"cases"`
}

func captureOwnHalfCase(t *testing.T, name string, s *dealSession, dealID string) pinnedOwnHalfCase {
	t.Helper()
	half, openings, err := s.ownDealHalf(t.Context(), dealID)
	out := pinnedOwnHalfCase{Name: name}
	if err != nil {
		out.ErrorKind, out.Error, out.SafeError = pinnedErrInfo(err)
		return out
	}
	if half == nil {
		return out
	}
	out.HasHalf = true
	out.RecordID = half.recordID
	out.Book = half.book
	out.Digest = half.digest
	out.Octets = string(half.octets)
	out.OctetsHash = cli.BytesDigest(half.octets)
	out.RecordedAt = half.recordedAt.UTC().Format(time.RFC3339)

	headerRaw, err := json.Marshal(half.header)
	require.NoError(t, err)
	headerGeneric, err := cli.DecodeBundleJSON(headerRaw)
	require.NoError(t, err)
	headerJCS, err := canonical.JCS(headerGeneric)
	require.NoError(t, err)
	out.HeaderJCS = string(headerJCS)
	out.Openings = openings
	return out
}

func TestPinnedHalvesOwnDealHalf(t *testing.T) {
	t0 := pinnedHalvesBaseTime
	t1 := t0.Add(10 * time.Second)
	t2 := t0.Add(20 * time.Second)
	t3 := t0.Add(30 * time.Second)

	var cases []pinnedOwnHalfCase

	// 1. Received close using agreed terms (x-deal-v0).
	{
		ps := newPinnedHalvesStore(t, "own-received-agreed", pinnedDealID)
		ps.appendStep(t0, pinnedBuyerOpenEvent(), true)
		ps.appendStep(t1, pinnedReceivedCloseEvent(nil, "completed"), true)
		cases = append(cases, captureOwnHalfCase(t, "received_agreed_terms", ps.session, pinnedDealID))
	}

	// 2. Received close overriding delivered price/currency, followed by later
	// confirming evidence step.
	{
		ps := newPinnedHalvesStore(t, "own-received-delivered-late", pinnedDealID)
		ps.appendStep(t0, pinnedBuyerOpenEvent(), true)
		closed := ps.appendStep(t1, pinnedReceivedCloseEvent(&dealTerms{
			PriceMinor: pinnedInt64Ptr(185000),
			Currency:   "EUR",
		}, "mismatch"), true)
		ps.appendStep(t2, pinnedLateEvidenceEvent(closed.CapsuleID), true)
		cases = append(cases, captureOwnHalfCase(t, "received_delivered_override_with_later_evidence", ps.session, pinnedDealID))
	}

	// 3. Typed-records seller deal (open + task_authority + outcome + close).
	{
		ps := newPinnedHalvesStore(t, "own-typed-seller", pinnedDealID)
		openEv := pinnedTypedSellerOpenEvent()
		ps.appendStep(t0, openEv, true)
		ps.appendStep(t1, dealEvent{
			Kind:          "task_authority",
			TaskAuthority: &openEv.Open.Intent,
		}, true)
		closeEv := pinnedReceivedCloseEvent(nil, "completed")
		ps.appendStep(t2, dealEvent{
			Kind:    "outcome",
			Outcome: closeEv.Close,
		}, true)
		ps.appendStep(t3, closeEv, true)
		cases = append(cases, captureOwnHalfCase(t, "received_typed_records", ps.session, pinnedDealID))
	}

	// 4. Final close with status not_received: valid half with empty text openings.
	{
		ps := newPinnedHalvesStore(t, "own-not-received", pinnedDealID)
		ps.appendStep(t0, pinnedBuyerOpenEvent(), true)
		ps.appendStep(t1, pinnedNotReceivedCloseEvent(), true)
		cases = append(cases, captureOwnHalfCase(t, "not_received_empty_openings", ps.session, pinnedDealID))
	}

	// 5. Open deal (no close step): nil half, nil openings, nil error.
	{
		ps := newPinnedHalvesStore(t, "own-no-close", pinnedDealID)
		ps.appendStep(t0, pinnedBuyerOpenEvent(), true)
		cases = append(cases, captureOwnHalfCase(t, "open_deal_no_final_close", ps.session, pinnedDealID))
	}

	// 6. Non-final close (outcome == "open"): finalClose returns -1 -> nil, nil, nil.
	{
		ps := newPinnedHalvesStore(t, "own-non-final-close", pinnedDealID)
		ps.appendStep(t0, pinnedBuyerOpenEvent(), true)
		ps.appendStep(t1, pinnedReceivedCloseEvent(nil, "open"), true)
		cases = append(cases, captureOwnHalfCase(t, "non_final_close_outcome_open", ps.session, pinnedDealID))
	}

	// 7. Refusal: legacy deal (!s.onBook).
	{
		ps := newPinnedHalvesStore(t, "own-legacy", pinnedDealID)
		ps.session.onBook = false
		cases = append(cases, captureOwnHalfCase(t, "refuse_legacy_deal", ps.session, pinnedDealID))
	}

	// 8. Refusal: read-only session (s.book == nil).
	{
		ps := newPinnedHalvesStore(t, "own-nil-book", pinnedDealID)
		ps.session.book = nil
		cases = append(cases, captureOwnHalfCase(t, "refuse_read_only_nil_book", ps.session, pinnedDealID))
	}

	// 9. Refusal: unknown deal on book.
	{
		ps := newPinnedHalvesStore(t, "own-unknown", pinnedDealID)
		cases = append(cases, captureOwnHalfCase(t, "refuse_unknown_deal", ps.session, pinnedOtherDealID))
	}

	// 10. Refusal: final close not covered by a checkpoint (checkpoint covers step 1 only).
	{
		ps := newPinnedHalvesStore(t, "own-uncovered", pinnedDealID)
		ps.appendStep(t0, pinnedBuyerOpenEvent(), true)
		ps.appendStep(t1, pinnedReceivedCloseEvent(nil, "completed"), false)
		cases = append(cases, captureOwnHalfCase(t, "refuse_uncovered_by_checkpoint", ps.session, pinnedDealID))
	}

	// 11. Refusal: close capsule not signed under this profile's current signing key.
	{
		altKey := pinnedEd25519Key("alt-signing")
		ps := newPinnedHalvesStore(t, "own-wrong-key", pinnedDealID, altKey)
		ps.appendStep(t0, pinnedBuyerOpenEvent(), true)
		ps.appendStep(t1, pinnedReceivedCloseEvent(nil, "completed"), true)
		// Rotate session active key to altKey while keeping ownKey in s.keys so
		// loadBook and GetCapsuleWithKeys succeed and signedBy catches the mismatch.
		ps.session.key = altKey
		cases = append(cases, captureOwnHalfCase(t, "refuse_wrong_signing_key", ps.session, pinnedDealID))
	}

	// 12. Refusal: missing amount opening in artifact store.
	{
		ps := newPinnedHalvesStore(t, "own-missing-opening", pinnedDealID)
		ps.appendStep(t0, pinnedBuyerOpenEvent(), true)
		closed := ps.appendStep(t1, pinnedReceivedCloseEvent(nil, "completed"), true)
		res, err := ps.session.db.ExecContext(
			t.Context(),
			`DELETE FROM capsule_store_artifacts WHERE capsule_id = ? AND name = ?`,
			closed.CapsuleID,
			dealOpeningPrefix+dealprofile.AmountField,
		)
		require.NoError(t, err)
		n, err := res.RowsAffected()
		require.NoError(t, err)
		require.Equal(t, int64(1), n)
		cases = append(cases, captureOwnHalfCase(t, "refuse_missing_amount_opening", ps.session, pinnedDealID))
	}

	// 13. Refusal: tampered amount opening in artifact store (commitment mismatch).
	{
		ps := newPinnedHalvesStore(t, "own-tampered-opening", pinnedDealID)
		ps.appendStep(t0, pinnedBuyerOpenEvent(), true)
		closed := ps.appendStep(t1, pinnedReceivedCloseEvent(nil, "completed"), true)
		badOpening, err := json.Marshal(evidencebook.Opening{
			Text:  "999999",
			Nonce: strings.Repeat("aa", 32),
		})
		require.NoError(t, err)
		res, err := ps.session.db.ExecContext(
			t.Context(),
			`UPDATE capsule_store_artifacts SET content_bytes = ?, content_sha256 = ? WHERE capsule_id = ? AND name = ?`,
			badOpening,
			cli.BytesDigest(badOpening),
			closed.CapsuleID,
			dealOpeningPrefix+dealprofile.AmountField,
		)
		require.NoError(t, err)
		n, err := res.RowsAffected()
		require.NoError(t, err)
		require.Equal(t, int64(1), n)
		cases = append(cases, captureOwnHalfCase(t, "refuse_tampered_amount_opening", ps.session, pinnedDealID))
	}

	// 14. Refusal: record header commits no amount field (openingOf ErrConflict).
	{
		ps := newPinnedHalvesStore(t, "own-no-amount-commit", pinnedDealID)
		ps.appendStep(t0, pinnedBuyerOpenEvent(), true)
		ps.appendStepWithEntryEdit(t1, pinnedReceivedCloseEvent(nil, "completed"), true, func(e *evidencebook.Entry) {
			delete(e.Fields, dealprofile.AmountField)
		})
		cases = append(cases, captureOwnHalfCase(t, "refuse_record_commits_no_amount_field", ps.session, pinnedDealID))
	}

	// 15. Refusal: valid artifact checksum, but amount opening bytes do not open
	// the header's commitment (openingOf ErrConflict).
	{
		ps := newPinnedHalvesStore(t, "own-bad-opening-commit", pinnedDealID)
		ps.appendStep(t0, pinnedBuyerOpenEvent(), true)
		badOpening, err := json.Marshal(evidencebook.Opening{
			Text:  "999999",
			Nonce: strings.Repeat("aa", 32),
		})
		require.NoError(t, err)
		ps.appendStepWithEdits(t1, pinnedReceivedCloseEvent(nil, "completed"), true, nil, func(arts []artifact.Artifact) []artifact.Artifact {
			for i := range arts {
				if arts[i].Name == dealOpeningPrefix+dealprofile.AmountField {
					arts[i].Content = badOpening
				}
			}
			return arts
		})
		cases = append(cases, captureOwnHalfCase(t, "refuse_opening_fails_commitment_check", ps.session, pinnedDealID))
	}

	// 16. Refusal: valid artifact checksum, but opening.amount artifact absent
	// from stored originals (openingOf ErrConflict).
	{
		ps := newPinnedHalvesStore(t, "own-absent-opening", pinnedDealID)
		ps.appendStep(t0, pinnedBuyerOpenEvent(), true)
		ps.appendStepWithEdits(t1, pinnedReceivedCloseEvent(nil, "completed"), true, nil, func(arts []artifact.Artifact) []artifact.Artifact {
			return slices.DeleteFunc(arts, func(a artifact.Artifact) bool {
				return a.Name == dealOpeningPrefix+dealprofile.AmountField
			})
		})
		cases = append(cases, captureOwnHalfCase(t, "refuse_opening_artifact_absent", ps.session, pinnedDealID))
	}

	// 17. Refusal: step record correlated to another deal.
	{
		ps := newPinnedHalvesStore(t, "own-other-correlation", pinnedDealID)
		ps.appendStep(t0, pinnedBuyerOpenEvent(), true)
		ps.appendStepWithEntryEdit(t1, pinnedReceivedCloseEvent(nil, "completed"), true, func(e *evidencebook.Entry) {
			e.Correlation = evidencebook.Correlation{ExchangeID: pinnedOtherDealID}
		})
		cases = append(cases, captureOwnHalfCase(t, "refuse_step_correlated_to_other_deal", ps.session, pinnedDealID))
	}

	suite := pinnedOwnHalfSuite{
		Target: "deal/go/internal/deal.(*dealSession).ownDealHalf",
		Cases:  cases,
	}
	pinnedCompare(t, "own_deal_half.json", pinnedMarshal(t, suite))
}

// --- peerCopy helpers and test ---

type pinnedExchangeRecord struct {
	Type           string `json:"type"`
	DealID         string `json:"deal_id"`
	At             string `json:"at"`
	Outcome        any    `json:"outcome,omitempty"`
	KeyID          any    `json:"key_id,omitempty"`
	ResponseDigest string `json:"response_digest,omitempty"`
}

func insertExchangeRow(t *testing.T, ps *pinnedHalvesStore, dealID string, n int64, kind, recordDigest, cites string, seq uint64, record pinnedExchangeRecord) {
	t.Helper()
	raw, err := json.Marshal(record)
	require.NoError(t, err)
	_, err = ps.session.db.ExecContext(
		t.Context(),
		`INSERT INTO deal_requests (deal_id, n, kind, record_digest, cites, cll_sequence, record) VALUES (?,?,?,?,?,?,?)`,
		dealID, n, kind, recordDigest, cites, seq, string(raw),
	)
	require.NoError(t, err)
}

func pinnedSignedArtifactResponse(t *testing.T, peerKey ed25519.PrivateKey, reqDigest, anchor string, bundleRaw []byte, issuedAt string) []byte {
	t.Helper()
	a := dealArtifactResponse{
		RequestDigest:  reqDigest,
		Anchor:         anchor,
		ArtifactKind:   dealArtifactBundle,
		Artifact:       json.RawMessage(bundleRaw),
		ArtifactDigest: cli.BytesDigest(bundleRaw),
		IssuedAt:       issuedAt,
		KeyID:          pinnedPubHex(peerKey),
	}
	body, err := a.SigningBody()
	require.NoError(t, err)
	a.Sig = hex.EncodeToString(ed25519.Sign(peerKey, body))
	require.NoError(t, a.Verify())
	raw, err := json.Marshal(dealResponse{Artifact: &a})
	require.NoError(t, err)
	return raw
}

func capturePeerCopyCase(t *testing.T, name string, s *dealSession, dealID, response string) pinnedPeerCopyCase {
	t.Helper()
	got, err := s.peerCopy(t.Context(), dealID, response)
	out := pinnedPeerCopyCase{Name: name}
	if err != nil {
		out.ErrorKind, out.Error, out.SafeError = pinnedErrInfo(err)
		return out
	}
	out.Pinned = got.pinned
	jcs, err := canonical.JCS(got.bundle)
	require.NoError(t, err)
	out.BundleJCS = string(jcs)
	out.BundleSHA256 = cli.BytesDigest(jcs)
	return out
}

func TestPinnedHalvesPeerCopy(t *testing.T) {
	atStr := pinnedHalvesBaseTime.Format(time.RFC3339Nano)
	reqDigest := pinnedHex32("peer-request-digest")
	anchor := pinnedHex32("peer-anchor-root") + ":3"

	// Synthetic evidence-bundle/v2 artifact JSON with unicode, safe max integer
	// (tests json.Number preservation in DecodeBundleJSON), and nested members.
	syntheticBundle := []byte(`{"z_extra":"Zürich ✓ <&>","bundle_kind":"evidence-bundle/v2","checkpoint":{"mmr_size":3,"timestamp":"2026-10-19T10:00:10Z"},"records":[{"capsule_id":"` + pinnedHex32("peer-cap-1") + `","seq":1,"amount_minor":9007199254740891}],"disclosures":{}}`)

	var cases []pinnedPeerCopyCase

	// 1. Valid recorded artifact copy with kept reply.
	{
		ps := newPinnedHalvesStore(t, "peer-valid", pinnedDealID)
		replyRaw := pinnedSignedArtifactResponse(t, ps.peerKey, reqDigest, anchor, syntheticBundle, "2026-10-19T10:00:15Z")
		respID := pinnedHex32("peer-resp-valid")
		insertExchangeRow(t, ps, pinnedDealID, 1, dealExchangeResponse, respID, pinnedHex32("req-row-1"), 1, pinnedExchangeRecord{
			Type:           dealExchangeResponse,
			DealID:         pinnedDealID,
			At:             atStr,
			Outcome:        evidencebook.OutcomeArtifact,
			KeyID:          pinnedPubHex(ps.peerKey),
			ResponseDigest: cli.BytesDigest(replyRaw),
		})
		require.NoError(t, ps.session.keepReply(t.Context(), respID, replyRaw))
		cases = append(cases, capturePeerCopyCase(t, "valid_artifact_copy", ps.session, pinnedDealID, respID))
	}

	// 2. Valid artifact copy where response JSON carries unknown extra members
	// (json.Unmarshal ignores them) and bundle has unsorted keys.
	{
		ps := newPinnedHalvesStore(t, "peer-unknown-members", pinnedDealID)
		replyRaw := []byte(`{"extra_top":true,"artifact":{"extra_inner":42,"artifact":{"b":2,"a":1,"bundle_kind":"evidence-bundle/v2"}}}`)
		respID := pinnedHex32("peer-resp-extra")
		insertExchangeRow(t, ps, pinnedDealID, 1, dealExchangeResponse, respID, pinnedHex32("req-row-2"), 1, pinnedExchangeRecord{
			Type:           dealExchangeResponse,
			DealID:         pinnedDealID,
			At:             atStr,
			Outcome:        evidencebook.OutcomeArtifact,
			KeyID:          pinnedPubHex(ps.peerKey),
			ResponseDigest: cli.BytesDigest(replyRaw),
		})
		require.NoError(t, ps.session.keepReply(t.Context(), respID, replyRaw))
		cases = append(cases, capturePeerCopyCase(t, "valid_artifact_copy_unknown_response_members", ps.session, pinnedDealID, respID))
	}

	// 3. Valid artifact copy with missing key_id in deal_requests row -> fmtAny(nil) == "".
	{
		ps := newPinnedHalvesStore(t, "peer-missing-key-id", pinnedDealID)
		replyRaw := pinnedSignedArtifactResponse(t, ps.peerKey, reqDigest, anchor, syntheticBundle, "2026-10-19T10:00:15Z")
		respID := pinnedHex32("peer-resp-no-key")
		insertExchangeRow(t, ps, pinnedDealID, 1, dealExchangeResponse, respID, pinnedHex32("req-row-3"), 1, pinnedExchangeRecord{
			Type:           dealExchangeResponse,
			DealID:         pinnedDealID,
			At:             atStr,
			Outcome:        evidencebook.OutcomeArtifact,
			ResponseDigest: cli.BytesDigest(replyRaw),
		})
		require.NoError(t, ps.session.keepReply(t.Context(), respID, replyRaw))
		cases = append(cases, capturePeerCopyCase(t, "valid_artifact_copy_missing_key_id", ps.session, pinnedDealID, respID))
	}

	// 4. Valid artifact copy with numeric key_id -> fmtAny(json.Number("12345")) == "12345".
	{
		ps := newPinnedHalvesStore(t, "peer-numeric-key-id", pinnedDealID)
		replyRaw := pinnedSignedArtifactResponse(t, ps.peerKey, reqDigest, anchor, syntheticBundle, "2026-10-19T10:00:15Z")
		respID := pinnedHex32("peer-resp-num-key")
		insertExchangeRow(t, ps, pinnedDealID, 1, dealExchangeResponse, respID, pinnedHex32("req-row-4"), 1, pinnedExchangeRecord{
			Type:           dealExchangeResponse,
			DealID:         pinnedDealID,
			At:             atStr,
			Outcome:        evidencebook.OutcomeArtifact,
			KeyID:          12345,
			ResponseDigest: cli.BytesDigest(replyRaw),
		})
		require.NoError(t, ps.session.keepReply(t.Context(), respID, replyRaw))
		cases = append(cases, capturePeerCopyCase(t, "valid_artifact_copy_numeric_key_id", ps.session, pinnedDealID, respID))
	}

	// 5. Refusal: unknown response digest.
	{
		ps := newPinnedHalvesStore(t, "peer-unknown", pinnedDealID)
		cases = append(cases, capturePeerCopyCase(t, "refuse_unknown_response", ps.session, pinnedDealID, pinnedHex32("no-such-resp")))
	}

	// 6. Refusal: response recorded under a different deal_id.
	{
		ps := newPinnedHalvesStore(t, "peer-wrong-deal", pinnedDealID)
		respID := pinnedHex32("peer-resp-wrong-deal")
		insertExchangeRow(t, ps, pinnedOtherDealID, 1, dealExchangeResponse, respID, pinnedHex32("req-row-6"), 1, pinnedExchangeRecord{
			Type:    dealExchangeResponse,
			DealID:  pinnedOtherDealID,
			At:      atStr,
			Outcome: evidencebook.OutcomeArtifact,
			KeyID:   pinnedPubHex(ps.peerKey),
		})
		cases = append(cases, capturePeerCopyCase(t, "refuse_wrong_deal_id", ps.session, pinnedDealID, respID))
	}

	// 7. Refusal: unlogged response row (cll_sequence == 0).
	{
		ps := newPinnedHalvesStore(t, "peer-seq-zero", pinnedDealID)
		respID := pinnedHex32("peer-resp-seq-zero")
		insertExchangeRow(t, ps, pinnedDealID, 1, dealExchangeResponse, respID, pinnedHex32("req-row-7"), 0, pinnedExchangeRecord{
			Type:    dealExchangeResponse,
			DealID:  pinnedDealID,
			At:      atStr,
			Outcome: evidencebook.OutcomeArtifact,
			KeyID:   pinnedPubHex(ps.peerKey),
		})
		cases = append(cases, capturePeerCopyCase(t, "refuse_unlogged_cll_sequence_zero", ps.session, pinnedDealID, respID))
	}

	// 8. Refusal: row has kind == evidence_request instead of evidence_response.
	{
		ps := newPinnedHalvesStore(t, "peer-wrong-kind", pinnedDealID)
		respID := pinnedHex32("peer-resp-wrong-kind")
		insertExchangeRow(t, ps, pinnedDealID, 1, dealExchangeRequest, respID, "", 1, pinnedExchangeRecord{
			Type:    dealExchangeRequest,
			DealID:  pinnedDealID,
			At:      atStr,
			Outcome: evidencebook.OutcomeArtifact,
		})
		cases = append(cases, capturePeerCopyCase(t, "refuse_wrong_kind_request", ps.session, pinnedDealID, respID))
	}

	// 9. Refusal: duplicate rows sharing record_digest (len(rows) == 2 != 1).
	{
		ps := newPinnedHalvesStore(t, "peer-dup-rows", pinnedDealID)
		respID := pinnedHex32("peer-resp-dup")
		rec := pinnedExchangeRecord{
			Type:    dealExchangeResponse,
			DealID:  pinnedDealID,
			At:      atStr,
			Outcome: evidencebook.OutcomeArtifact,
			KeyID:   pinnedPubHex(ps.peerKey),
		}
		insertExchangeRow(t, ps, pinnedDealID, 1, dealExchangeResponse, respID, pinnedHex32("req-row-9a"), 1, rec)
		insertExchangeRow(t, ps, pinnedDealID, 2, dealExchangeResponse, respID, pinnedHex32("req-row-9b"), 2, rec)
		cases = append(cases, capturePeerCopyCase(t, "refuse_duplicate_response_rows", ps.session, pinnedDealID, respID))
	}

	// 10. Refusal: outcome is refusal.
	{
		ps := newPinnedHalvesStore(t, "peer-outcome-refusal", pinnedDealID)
		respID := pinnedHex32("peer-resp-refusal")
		insertExchangeRow(t, ps, pinnedDealID, 1, dealExchangeResponse, respID, pinnedHex32("req-row-10"), 1, pinnedExchangeRecord{
			Type:    dealExchangeResponse,
			DealID:  pinnedDealID,
			At:      atStr,
			Outcome: evidencebook.OutcomeRefusal,
			KeyID:   pinnedPubHex(ps.peerKey),
		})
		cases = append(cases, capturePeerCopyCase(t, "refuse_outcome_refusal", ps.session, pinnedDealID, respID))
	}

	// 11. Refusal: outcome is artifact_failed_verification.
	{
		ps := newPinnedHalvesStore(t, "peer-outcome-failed", pinnedDealID)
		respID := pinnedHex32("peer-resp-failed")
		insertExchangeRow(t, ps, pinnedDealID, 1, dealExchangeResponse, respID, pinnedHex32("req-row-11"), 1, pinnedExchangeRecord{
			Type:    dealExchangeResponse,
			DealID:  pinnedDealID,
			At:      atStr,
			Outcome: dealOutcomeArtifactFailed,
			KeyID:   pinnedPubHex(ps.peerKey),
		})
		cases = append(cases, capturePeerCopyCase(t, "refuse_outcome_artifact_failed", ps.session, pinnedDealID, respID))
	}

	// 12. Refusal: outcome member missing (nil -> fmtAny(nil) == "").
	{
		ps := newPinnedHalvesStore(t, "peer-outcome-missing", pinnedDealID)
		respID := pinnedHex32("peer-resp-no-outcome")
		insertExchangeRow(t, ps, pinnedDealID, 1, dealExchangeResponse, respID, pinnedHex32("req-row-12"), 1, pinnedExchangeRecord{
			Type:   dealExchangeResponse,
			DealID: pinnedDealID,
			At:     atStr,
			KeyID:  pinnedPubHex(ps.peerKey),
		})
		cases = append(cases, capturePeerCopyCase(t, "refuse_outcome_missing", ps.session, pinnedDealID, respID))
	}

	// 13. Refusal: outcome member numeric (42 -> fmtAny == "42").
	{
		ps := newPinnedHalvesStore(t, "peer-outcome-numeric", pinnedDealID)
		respID := pinnedHex32("peer-resp-num-outcome")
		insertExchangeRow(t, ps, pinnedDealID, 1, dealExchangeResponse, respID, pinnedHex32("req-row-13"), 1, pinnedExchangeRecord{
			Type:    dealExchangeResponse,
			DealID:  pinnedDealID,
			At:      atStr,
			Outcome: 42,
			KeyID:   pinnedPubHex(ps.peerKey),
		})
		cases = append(cases, capturePeerCopyCase(t, "refuse_outcome_numeric", ps.session, pinnedDealID, respID))
	}

	// 14. Refusal: reply octets not in artifact store (!held).
	{
		ps := newPinnedHalvesStore(t, "peer-reply-not-held", pinnedDealID)
		respID := pinnedHex32("peer-resp-not-held")
		insertExchangeRow(t, ps, pinnedDealID, 1, dealExchangeResponse, respID, pinnedHex32("req-row-14"), 1, pinnedExchangeRecord{
			Type:           dealExchangeResponse,
			DealID:         pinnedDealID,
			At:             atStr,
			Outcome:        evidencebook.OutcomeArtifact,
			KeyID:          pinnedPubHex(ps.peerKey),
			ResponseDigest: pinnedHex32("unheld-reply-digest"),
		})
		cases = append(cases, capturePeerCopyCase(t, "refuse_reply_not_in_artifact_store", ps.session, pinnedDealID, respID))
	}

	// 15. Refusal: reply capsule exists, but stored reply octets do not match response_digest.
	{
		ps := newPinnedHalvesStore(t, "peer-reply-digest-mismatch", pinnedDealID)
		replyRaw := pinnedSignedArtifactResponse(t, ps.peerKey, reqDigest, anchor, syntheticBundle, "2026-10-19T10:00:15Z")
		respID := pinnedHex32("peer-resp-mismatch")
		insertExchangeRow(t, ps, pinnedDealID, 1, dealExchangeResponse, respID, pinnedHex32("req-row-15"), 1, pinnedExchangeRecord{
			Type:           dealExchangeResponse,
			DealID:         pinnedDealID,
			At:             atStr,
			Outcome:        evidencebook.OutcomeArtifact,
			KeyID:          pinnedPubHex(ps.peerKey),
			ResponseDigest: cli.BytesDigest(replyRaw),
		})
		require.NoError(t, ps.session.keepReply(t.Context(), respID, replyRaw))
		tamperedReply := []byte(`{"tampered":true}`)
		res, err := ps.session.db.ExecContext(
			t.Context(),
			`UPDATE capsule_store_artifacts SET content_bytes = ?, content_sha256 = ? WHERE name = 'reply'`,
			tamperedReply,
			cli.BytesDigest(tamperedReply),
		)
		require.NoError(t, err)
		n, err := res.RowsAffected()
		require.NoError(t, err)
		require.Equal(t, int64(1), n)
		cases = append(cases, capturePeerCopyCase(t, "refuse_reply_octets_digest_mismatch", ps.session, pinnedDealID, respID))
	}

	// 16. Refusal: reply capsule is stored (valid checksum), but carries no
	// reply artifact matching response_digest (keptReply ErrConflict).
	{
		ps := newPinnedHalvesStore(t, "peer-reply-capsule-no-octets", pinnedDealID)
		respID := pinnedHex32("peer-resp-capsule-no-octets")
		insertExchangeRow(t, ps, pinnedDealID, 1, dealExchangeResponse, respID, pinnedHex32("req-row-15b"), 1, pinnedExchangeRecord{
			Type:           dealExchangeResponse,
			DealID:         pinnedDealID,
			At:             atStr,
			Outcome:        evidencebook.OutcomeArtifact,
			KeyID:          pinnedPubHex(ps.peerKey),
			ResponseDigest: pinnedHex32("expected-reply-digest"),
		})
		require.NoError(t, ps.session.keepReply(t.Context(), respID, nil))
		cases = append(cases, capturePeerCopyCase(t, "refuse_reply_capsule_without_reply_octets", ps.session, pinnedDealID, respID))
	}

	// 17. Refusal: kept reply octets are not valid JSON.
	{
		ps := newPinnedHalvesStore(t, "peer-reply-bad-json", pinnedDealID)
		badRaw := []byte("not-json")
		respID := pinnedHex32("peer-resp-bad-json")
		insertExchangeRow(t, ps, pinnedDealID, 1, dealExchangeResponse, respID, pinnedHex32("req-row-16"), 1, pinnedExchangeRecord{
			Type:           dealExchangeResponse,
			DealID:         pinnedDealID,
			At:             atStr,
			Outcome:        evidencebook.OutcomeArtifact,
			KeyID:          pinnedPubHex(ps.peerKey),
			ResponseDigest: cli.BytesDigest(badRaw),
		})
		require.NoError(t, ps.session.keepReply(t.Context(), respID, badRaw))
		cases = append(cases, capturePeerCopyCase(t, "refuse_reply_invalid_json", ps.session, pinnedDealID, respID))
	}

	// 18. Refusal: kept reply JSON has nil Artifact (e.g., refusal body under outcome=artifact).
	{
		ps := newPinnedHalvesStore(t, "peer-reply-nil-artifact", pinnedDealID)
		refusalBody := []byte(`{"refusal":{"reason":"withheld"}}`)
		respID := pinnedHex32("peer-resp-nil-artifact")
		insertExchangeRow(t, ps, pinnedDealID, 1, dealExchangeResponse, respID, pinnedHex32("req-row-17"), 1, pinnedExchangeRecord{
			Type:           dealExchangeResponse,
			DealID:         pinnedDealID,
			At:             atStr,
			Outcome:        evidencebook.OutcomeArtifact,
			KeyID:          pinnedPubHex(ps.peerKey),
			ResponseDigest: cli.BytesDigest(refusalBody),
		})
		require.NoError(t, ps.session.keepReply(t.Context(), respID, refusalBody))
		cases = append(cases, capturePeerCopyCase(t, "refuse_reply_nil_artifact", ps.session, pinnedDealID, respID))
	}

	// 19. Refusal: kept reply artifact payload is not a JSON object (DecodeBundleJSON fails).
	{
		ps := newPinnedHalvesStore(t, "peer-reply-non-object-bundle", pinnedDealID)
		nonObj := []byte(`{"artifact":{"artifact":[1,2,3]}}`)
		respID := pinnedHex32("peer-resp-non-obj")
		insertExchangeRow(t, ps, pinnedDealID, 1, dealExchangeResponse, respID, pinnedHex32("req-row-18"), 1, pinnedExchangeRecord{
			Type:           dealExchangeResponse,
			DealID:         pinnedDealID,
			At:             atStr,
			Outcome:        evidencebook.OutcomeArtifact,
			KeyID:          pinnedPubHex(ps.peerKey),
			ResponseDigest: cli.BytesDigest(nonObj),
		})
		require.NoError(t, ps.session.keepReply(t.Context(), respID, nonObj))
		cases = append(cases, capturePeerCopyCase(t, "refuse_reply_bundle_not_object", ps.session, pinnedDealID, respID))
	}

	suite := pinnedPeerCopySuite{
		Target: "deal/go/internal/deal.(*dealSession).peerCopy",
		Cases:  cases,
	}
	pinnedCompare(t, "peer_copy.json", pinnedMarshal(t, suite))
}

// --- closeOpenings test ---

func captureCloseOpeningsCase(t *testing.T, name string, s *dealSession, dealID string, bundleJSON []byte) pinnedCloseOpeningsCase {
	t.Helper()
	var b map[string]interface{}
	if bundleJSON != nil {
		var err error
		b, err = cli.DecodeBundleJSON(bundleJSON)
		require.NoError(t, err)
	}
	openings, why, err := s.closeOpenings(t.Context(), dealID, b)
	out := pinnedCloseOpeningsCase{Name: name, Why: why}
	if err != nil {
		out.ErrorKind, out.Error, out.SafeError = pinnedErrInfo(err)
		return out
	}
	if openings == nil {
		return out
	}
	out.HasOpenings = true
	raw, err := json.Marshal(openings)
	require.NoError(t, err)
	generic, err := cli.DecodeBundleJSON(raw)
	require.NoError(t, err)
	jcs, err := canonical.JCS(generic)
	require.NoError(t, err)
	out.OpeningsJCS = string(jcs)
	out.OpeningsSHA256 = cli.BytesDigest(jcs)
	return out
}

func TestPinnedHalvesCloseOpenings(t *testing.T) {
	t0 := pinnedHalvesBaseTime
	t1 := t0.Add(10 * time.Second)
	t2 := t0.Add(20 * time.Second)

	var cases []pinnedCloseOpeningsCase

	// 1. Carried: valid final close with matching bundle record.
	{
		ps := newPinnedHalvesStore(t, "close-carried", pinnedDealID)
		ps.appendStep(t0, pinnedBuyerOpenEvent(), true)
		ps.appendStep(t1, pinnedReceivedCloseEvent(nil, "completed"), true)
		cases = append(cases, captureCloseOpeningsCase(t, "carried_matching_bundle", ps.session, pinnedDealID, pinnedRecordBundleJSON(t, ps)))
	}

	// 2. Carried: valid final close with bundle record decoded from non-JCS JSON
	// (whitespace and different member order -> canonical JCS digest still matches).
	{
		ps := newPinnedHalvesStore(t, "close-carried", pinnedDealID)
		ps.appendStep(t0, pinnedBuyerOpenEvent(), true)
		closed := ps.appendStep(t1, pinnedReceivedCloseEvent(nil, "completed"), true)
		capObj, err := cli.GetCapsuleWithKeys(t.Context(), ps.session.t.Artifacts, closed.CapsuleID, ps.session.coseKeys)
		require.NoError(t, err)
		keys := slices.Sorted(maps.Keys(capObj))
		slices.Reverse(keys)
		var buf strings.Builder
		buf.WriteString("{\n  \"records\": [{\n")
		for i, k := range keys {
			valRaw, mErr := json.Marshal(capObj[k])
			require.NoError(t, mErr)
			if i > 0 {
				buf.WriteString(",\n")
			}
			buf.WriteString("    " + strconv.Quote(k) + " : " + string(valRaw))
		}
		buf.WriteString("\n  }]\n}")
		cases = append(cases, captureCloseOpeningsCase(t, "carried_non_jcs_reordered_bundle", ps.session, pinnedDealID, []byte(buf.String())))
	}

	// 3. Carried: delivered override with later confirming evidence step in bundle.
	{
		ps := newPinnedHalvesStore(t, "close-delivered-late", pinnedDealID)
		ps.appendStep(t0, pinnedBuyerOpenEvent(), true)
		closed := ps.appendStep(t1, pinnedReceivedCloseEvent(&dealTerms{
			PriceMinor: pinnedInt64Ptr(185000),
			Currency:   "EUR",
		}, "mismatch"), true)
		ps.appendStep(t2, pinnedLateEvidenceEvent(closed.CapsuleID), true)
		cases = append(cases, captureCloseOpeningsCase(t, "carried_delivered_override_with_later_evidence", ps.session, pinnedDealID, pinnedRecordBundleJSON(t, ps)))
	}

	// 4. None: legacy deal (!s.onBook).
	{
		ps := newPinnedHalvesStore(t, "close-legacy", pinnedDealID)
		ps.session.onBook = false
		cases = append(cases, captureCloseOpeningsCase(t, "none_legacy_deal", ps.session, pinnedDealID, nil))
	}

	// 5. None: open deal with no final close.
	{
		ps := newPinnedHalvesStore(t, "close-open-deal", pinnedDealID)
		ps.appendStep(t0, pinnedBuyerOpenEvent(), true)
		cases = append(cases, captureCloseOpeningsCase(t, "none_no_final_close", ps.session, pinnedDealID, nil))
	}

	// 6. None: final close uncovered by checkpoint (ErrInput from ownDealHalf -> why).
	{
		ps := newPinnedHalvesStore(t, "close-uncovered", pinnedDealID)
		ps.appendStep(t0, pinnedBuyerOpenEvent(), true)
		ps.appendStep(t1, pinnedReceivedCloseEvent(nil, "completed"), false)
		cases = append(cases, captureCloseOpeningsCase(t, "none_uncovered_by_checkpoint", ps.session, pinnedDealID, nil))
	}

	// 7. None: unknown deal (ErrInput from ownDealHalf -> why).
	{
		ps := newPinnedHalvesStore(t, "close-unknown", pinnedDealID)
		cases = append(cases, captureCloseOpeningsCase(t, "none_unknown_deal", ps.session, pinnedOtherDealID, nil))
	}

	// 8. None: not_received final close commits empty money terms.
	{
		ps := newPinnedHalvesStore(t, "close-not-received", pinnedDealID)
		ps.appendStep(t0, pinnedBuyerOpenEvent(), true)
		ps.appendStep(t1, pinnedNotReceivedCloseEvent(), true)
		cases = append(cases, captureCloseOpeningsCase(t, "none_not_received_empty_money", ps.session, pinnedDealID, pinnedRecordBundleJSON(t, ps)))
	}

	// 9. Refusal: read-only session (s.book == nil -> ErrReadOnlyCLL propagated).
	{
		ps := newPinnedHalvesStore(t, "close-nil-book", pinnedDealID)
		ps.session.book = nil
		cases = append(cases, captureCloseOpeningsCase(t, "refuse_read_only_nil_book", ps.session, pinnedDealID, nil))
	}

	// 10. Refusal: missing opening artifact in SQLite (artifact.ErrIntegrity propagated).
	{
		ps := newPinnedHalvesStore(t, "close-missing-opening", pinnedDealID)
		ps.appendStep(t0, pinnedBuyerOpenEvent(), true)
		closed := ps.appendStep(t1, pinnedReceivedCloseEvent(nil, "completed"), true)
		res, err := ps.session.db.ExecContext(
			t.Context(),
			`DELETE FROM capsule_store_artifacts WHERE capsule_id = ? AND name = ?`,
			closed.CapsuleID,
			dealOpeningPrefix+dealprofile.AmountField,
		)
		require.NoError(t, err)
		n, err := res.RowsAffected()
		require.NoError(t, err)
		require.Equal(t, int64(1), n)
		cases = append(cases, captureCloseOpeningsCase(t, "refuse_missing_opening", ps.session, pinnedDealID, nil))
	}

	// 11. Refusal: valid artifact checksum, but opening.amount absent (ErrConflict propagated).
	{
		ps := newPinnedHalvesStore(t, "close-absent-opening", pinnedDealID)
		ps.appendStep(t0, pinnedBuyerOpenEvent(), true)
		ps.appendStepWithEdits(t1, pinnedReceivedCloseEvent(nil, "completed"), true, nil, func(arts []artifact.Artifact) []artifact.Artifact {
			return slices.DeleteFunc(arts, func(a artifact.Artifact) bool {
				return a.Name == dealOpeningPrefix+dealprofile.AmountField
			})
		})
		cases = append(cases, captureCloseOpeningsCase(t, "refuse_opening_artifact_absent", ps.session, pinnedDealID, nil))
	}

	// 12. Refusal: committed amount opening is non-integer text ("1900.50").
	{
		ps := newPinnedHalvesStore(t, "close-non-int-amount", pinnedDealID)
		ps.appendStep(t0, pinnedBuyerOpenEvent(), true)
		ps.appendStepWithEntryEdit(t1, pinnedReceivedCloseEvent(nil, "completed"), true, func(e *evidencebook.Entry) {
			e.Fields[dealprofile.AmountField] = "1900.50"
		})
		cases = append(cases, captureCloseOpeningsCase(t, "refuse_non_integer_amount", ps.session, pinnedDealID, pinnedRecordBundleJSON(t, ps)))
	}

	// 13. Refusal: bundle has empty records slice (copyRecord returns nil).
	{
		ps := newPinnedHalvesStore(t, "close-missing-record", pinnedDealID)
		ps.appendStep(t0, pinnedBuyerOpenEvent(), true)
		ps.appendStep(t1, pinnedReceivedCloseEvent(nil, "completed"), true)
		cases = append(cases, captureCloseOpeningsCase(t, "refuse_bundle_missing_record", ps.session, pinnedDealID, []byte(`{"records":[]}`)))
	}

	// 14. Refusal: nil bundle map (copyRecord returns nil).
	{
		ps := newPinnedHalvesStore(t, "close-nil-bundle", pinnedDealID)
		ps.appendStep(t0, pinnedBuyerOpenEvent(), true)
		ps.appendStep(t1, pinnedReceivedCloseEvent(nil, "completed"), true)
		cases = append(cases, captureCloseOpeningsCase(t, "refuse_bundle_nil", ps.session, pinnedDealID, nil))
	}

	// 15. Refusal: matching record in bundle has no evidence_book header (halfOf fails).
	{
		ps := newPinnedHalvesStore(t, "close-no-header", pinnedDealID)
		ps.appendStep(t0, pinnedBuyerOpenEvent(), true)
		closed := ps.appendStep(t1, pinnedReceivedCloseEvent(nil, "completed"), true)
		b, err := cli.DecodeBundleJSON(pinnedRecordBundleJSON(t, ps))
		require.NoError(t, err)
		rec := copyRecord(b, closed.CapsuleID)
		require.NotNil(t, rec)
		delete(rec, evidencebook.RecordHeaderMember)
		mutRaw, err := json.Marshal(b)
		require.NoError(t, err)
		cases = append(cases, captureCloseOpeningsCase(t, "refuse_bundle_record_no_header", ps.session, pinnedDealID, mutRaw))
	}

	// 16. Refusal: matching record in bundle has invalid committed_at (halfOf fails).
	{
		ps := newPinnedHalvesStore(t, "close-bad-committed-at", pinnedDealID)
		ps.appendStep(t0, pinnedBuyerOpenEvent(), true)
		closed := ps.appendStep(t1, pinnedReceivedCloseEvent(nil, "completed"), true)
		b, err := cli.DecodeBundleJSON(pinnedRecordBundleJSON(t, ps))
		require.NoError(t, err)
		rec := copyRecord(b, closed.CapsuleID)
		require.NotNil(t, rec)
		hdr, ok := rec[evidencebook.RecordHeaderMember].(map[string]interface{})
		require.True(t, ok)
		hdr["committed_at"] = "not-a-timestamp"
		mutRaw, err := json.Marshal(b)
		require.NoError(t, err)
		cases = append(cases, captureCloseOpeningsCase(t, "refuse_bundle_record_bad_committed_at", ps.session, pinnedDealID, mutRaw))
	}

	// 17. Refusal: matching record in bundle has a tampered member (digest mismatch).
	{
		ps := newPinnedHalvesStore(t, "close-digest-mismatch", pinnedDealID)
		ps.appendStep(t0, pinnedBuyerOpenEvent(), true)
		closed := ps.appendStep(t1, pinnedReceivedCloseEvent(nil, "completed"), true)
		b, err := cli.DecodeBundleJSON(pinnedRecordBundleJSON(t, ps))
		require.NoError(t, err)
		rec := copyRecord(b, closed.CapsuleID)
		require.NotNil(t, rec)
		rec["tampered"] = true
		mutRaw, err := json.Marshal(b)
		require.NoError(t, err)
		cases = append(cases, captureCloseOpeningsCase(t, "refuse_bundle_record_digest_mismatch", ps.session, pinnedDealID, mutRaw))
	}

	suite := pinnedCloseOpeningsSuite{
		Target: "deal/go/internal/deal.(*dealSession).closeOpenings",
		Cases:  cases,
	}
	pinnedCompare(t, "close_openings.json", pinnedMarshal(t, suite))
}
