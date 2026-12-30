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
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/cryptotest"
	"time"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealcheck"
	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Fixed-byte characterization tests for deal/go/internal/deal/deal_v1_events.go
// (actionstate#4054, group 2).
//
// Every expected file under testdata/pinned/v1_events/ was generated from the
// released deal/go/v0.51.0 tag (see testdata/pinned/v1_events/README.md).
// No network, no wall clock, no unseeded system randomness, and no patched
// package functions are used: every key, secret, nonce, and timestamp is fixed,
// and tests that exercise crypto/rand (xdealv1.NewNonce and fixStep per-text
// nonces) seed it deterministically via testing/cryptotest.SetGlobalRandom.

const pv1Dir = "testdata/pinned/v1_events"

var (
	pv1BaseTime = time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)
	pv1Producer = &dealProducer{
		Name:    "capsulectl-deal",
		Version: "0.51.0",
		Commit:  "0000000000000000000000000000000000000000",
	}
)

const (
	pv1DealID      = "deal-1122334455667788"
	pv1OtherDealID = "deal-8877665544332211"
)

type pv1CounterReader struct {
	label   string
	counter uint64
	buf     []byte
}

func newPV1Reader(label string) io.Reader {
	return &pv1CounterReader{label: label}
}

func (r *pv1CounterReader) Read(p []byte) (int, error) {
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

func pv1Ed25519Key(label string) ed25519.PrivateKey {
	seed := sha256.Sum256([]byte("pinned-v1-events-key:" + label))
	return ed25519.NewKeyFromSeed(seed[:])
}

func pv1Pub(k ed25519.PrivateKey) ed25519.PublicKey {
	pub, ok := k.Public().(ed25519.PublicKey)
	if !ok {
		panic("ed25519 private key public key is not ed25519.PublicKey")
	}
	return pub
}

func pv1PubHex(k ed25519.PrivateKey) string {
	return hex.EncodeToString(pv1Pub(k))
}

func pv1Secret32(label string) []byte {
	sum := sha256.Sum256([]byte("pinned-v1-events-secret:" + label))
	return sum[:]
}

func pv1Hex32(label string) string {
	sum := sha256.Sum256([]byte("pinned-v1-events-hex:" + label))
	return hex.EncodeToString(sum[:])
}

func pv1Int64Ptr(v int64) *int64    { return &v }
func pv1BoolPtr(v bool) *bool       { return &v }
func pv1StringPtr(v string) *string { return &v }

func pv1ProfileFP(t *testing.T, secret []byte, kind, raw string) string {
	t.Helper()
	fp, err := dealprofile.Fingerprint(dealprofile.ProfileKey(secret), kind, raw)
	require.NoError(t, err)
	return fp
}

func pv1Marshal(t *testing.T, v any) []byte {
	t.Helper()
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	require.NoError(t, enc.Encode(v))
	return buf.Bytes()
}

func pv1JCS(t *testing.T, v any) (string, string) {
	t.Helper()
	raw, err := json.Marshal(v)
	require.NoError(t, err)
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var generic any
	require.NoError(t, dec.Decode(&generic))
	jcs, err := canonical.JCS(generic)
	require.NoError(t, err)
	return string(jcs), cli.BytesDigest(jcs)
}

func pv1Compare(t *testing.T, name string, got []byte) {
	t.Helper()
	fixturePath := filepath.Join(pv1Dir, name)
	if outDir := os.Getenv("PINNED_V1_EVENTS_OUT"); outDir != "" {
		outInfo, err := os.Stat(outDir)
		require.NoError(t, err)
		if fixInfo, err := os.Stat(pv1Dir); err == nil {
			require.False(t, os.SameFile(outInfo, fixInfo), "PINNED_V1_EVENTS_OUT must not point to %s", pv1Dir)
		}
		require.NoError(t, os.WriteFile(filepath.Join(outDir, name), got, 0o644))
		return
	}
	want, readErr := os.ReadFile(fixturePath)
	require.NoError(t, readErr, "missing expected file %s", fixturePath)
	assert.Equal(t, string(want), string(got), name)
}

func pv1ErrInfo(err error) (kind, text, safe string) {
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
	default:
		kind = "other"
	}
	return kind, err.Error(), cli.SafeError(err)
}

func pv1IsLowerHex64(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

// --- Pure & deterministic functions suite ---

type pv1NoteRefusalRow struct {
	Kind      string `json:"kind"`
	DealID    string `json:"deal_id"`
	ErrorKind string `json:"error_kind"`
	Error     string `json:"error"`
	SafeError string `json:"safe_error"`
}

type pv1EventIDRow struct {
	DealID string `json:"deal_id"`
	N      int64  `json:"n"`
	ID     string `json:"id"`
}

type pv1DigestRow struct {
	Name   string `json:"name"`
	Digest string `json:"digest"`
}

type pv1EventsOfCase struct {
	Name      string `json:"name"`
	EventsJCS string `json:"events_jcs,omitempty"`
	SHA256    string `json:"events_jcs_sha256,omitempty"`
	ErrorKind string `json:"error_kind,omitempty"`
	Error     string `json:"error,omitempty"`
	SafeError string `json:"safe_error,omitempty"`
}

type pv1StepsMovedCase struct {
	Name        string `json:"name"`
	ErrorKind   string `json:"error_kind,omitempty"`
	IsConflict  bool   `json:"is_conflict"`
	AfterRecord bool   `json:"after_record"`
	Error       string `json:"error,omitempty"`
	SafeError   string `json:"safe_error,omitempty"`
}

type pv1SellerMemberCase struct {
	Name      string `json:"name"`
	MemberJCS string `json:"member_jcs,omitempty"`
	SHA256    string `json:"member_jcs_sha256,omitempty"`
	ErrorKind string `json:"error_kind,omitempty"`
	Error     string `json:"error,omitempty"`
	SafeError string `json:"safe_error,omitempty"`
}

type pv1OpeningSellerCase struct {
	Name      string `json:"name"`
	IsNil     bool   `json:"is_nil"`
	SellerJCS string `json:"seller_jcs,omitempty"`
}

type pv1DealTermsCase struct {
	Name     string `json:"name"`
	TermsJCS string `json:"terms_jcs"`
	SHA256   string `json:"terms_jcs_sha256"`
}

type pv1PureSuite struct {
	Target          string                 `json:"target"`
	NoteRefusals    []pv1NoteRefusalRow    `json:"v1_note_refusal"`
	EventIDs        []pv1EventIDRow        `json:"v1_event_id"`
	Digests         []pv1DigestRow         `json:"digest_bytes_hex"`
	EventsOf        []pv1EventsOfCase      `json:"v1_events_of"`
	StepsMoved      []pv1StepsMovedCase    `json:"steps_moved_error"`
	SellerMembers   []pv1SellerMemberCase  `json:"seller_member"`
	OpeningSellers  []pv1OpeningSellerCase `json:"v1_opening_seller"`
	DealTermsOfRows []pv1DealTermsCase     `json:"deal_terms_of"`
}

type pv1SealedEventSummary struct {
	CapsuleID string    `json:"capsule_id"`
	Digest    string    `json:"digest"`
	Sequence  uint64    `json:"sequence"`
	Event     dealEvent `json:"event"`
}

func summarizeSealedEvents(events []sealedEvent) []pv1SealedEventSummary {
	out := make([]pv1SealedEventSummary, len(events))
	for i, se := range events {
		out[i] = pv1SealedEventSummary{
			CapsuleID: se.CapsuleID,
			Digest:    se.Digest,
			Sequence:  se.Sequence,
			Event:     se.Event,
		}
	}
	return out
}

func TestPinnedV1EventsPure(t *testing.T) {
	// 1. v1NoteRefusal
	var refusals []pv1NoteRefusalRow
	for _, kind := range []string{
		"act", "payment_received", "delivered", noteKindDispute, noteKindRuling,
		"acceptance", "platform_approval", "close", "",
	} {
		err := v1NoteRefusal(kind, pv1DealID)
		k, txt, safe := pv1ErrInfo(err)
		refusals = append(refusals, pv1NoteRefusalRow{
			Kind: kind, DealID: pv1DealID, ErrorKind: k, Error: txt, SafeError: safe,
		})
	}

	// 2. v1EventID
	var eventIDs []pv1EventIDRow
	for _, tc := range []struct {
		dealID string
		n      int64
	}{
		{pv1DealID, 0},
		{pv1DealID, 1},
		{pv1DealID, 2},
		{pv1DealID, 10},
		{pv1DealID, -1},
		{pv1OtherDealID, 1},
	} {
		eventIDs = append(eventIDs, pv1EventIDRow{
			DealID: tc.dealID, N: tc.n, ID: v1EventID(tc.dealID, tc.n),
		})
	}

	// 3. digestBytesHex
	var digests []pv1DigestRow
	for _, tc := range []struct {
		name string
		in   []byte
	}{
		{"nil", nil},
		{"empty", []byte{}},
		{"ascii", []byte("hello deal v1")},
		{"utf8", []byte("Zürich ✓ <&>")},
		{"binary", []byte{0x00, 0x7f, 0x80, 0xff}},
	} {
		digests = append(digests, pv1DigestRow{Name: tc.name, Digest: digestBytesHex(tc.in)})
	}

	// 4. v1EventsOf
	ev1Local, err := json.Marshal(dealEvent{
		DealID: pv1DealID, N: 1, Kind: "open", At: "2026-11-01T09:00:00Z",
		Producer: pv1Producer,
		Open: &dealOpen{
			Type: "purchase", Channel: "web",
			Intent:   dealIntent{Verbatim: "buy lamp", Allowed: []string{"pay"}},
			Who:      dealWho{Name: "Example Seller", Domain: "seller.example"},
			Terms:    dealTerms{Item: "lamp", PriceMinor: pv1Int64Ptr(4500), Currency: "USD"},
			Recourse: dealRecourse{Rail: "card", Refundable: pv1BoolPtr(true)},
		},
	})
	require.NoError(t, err)
	ev2Local, err := json.Marshal(dealEvent{
		DealID: pv1DealID, N: 2, Kind: "message", Prev: pv1Hex32("step-1-digest"), At: "2026-11-01T09:01:00Z",
		Producer: pv1Producer,
		Message:  &dealMessage{From: "counterparty", Text: "ships today"},
	})
	require.NoError(t, err)

	var eventsOfCases []pv1EventsOfCase
	for _, tc := range []struct {
		name  string
		steps []dealapi.Step
	}{
		{"empty_nil", nil},
		{"multi_step", []dealapi.Step{
			{N: 1, Kind: "open", Digest: pv1Hex32("step-1-digest"), Local: ev1Local},
			{N: 2, Kind: "message", Digest: pv1Hex32("step-2-digest"), Local: ev2Local},
		}},
		{"extra_unknown_member_dropped", []dealapi.Step{
			{N: 1, Kind: "message", Digest: pv1Hex32("step-extra"), Local: json.RawMessage(`{"deal_id":"` + pv1DealID + `","n":1,"kind":"message","at":"2026-11-01T09:02:00Z","unknown_extra":99}`)},
		}},
		{"refuse_null_local_form", []dealapi.Step{
			{N: 2, Kind: "intent", Digest: pv1Hex32("step-null"), Local: json.RawMessage(`null`)},
		}},
		{"refuse_corrupt_json", []dealapi.Step{
			{N: 3, Kind: "message", Digest: pv1Hex32("step-bad"), Local: json.RawMessage(`{not-json`)},
		}},
		{"refuse_wrong_json_type_array", []dealapi.Step{
			{N: 4, Kind: "message", Digest: pv1Hex32("step-arr"), Local: json.RawMessage(`[1,2,3]`)},
		}},
	} {
		got, gotErr := v1EventsOf(pv1DealID, tc.steps)
		c := pv1EventsOfCase{Name: tc.name}
		if gotErr != nil {
			c.ErrorKind, c.Error, c.SafeError = pv1ErrInfo(gotErr)
		} else {
			c.EventsJCS, c.SHA256 = pv1JCS(t, summarizeSealedEvents(got))
		}
		eventsOfCases = append(eventsOfCases, c)
	}

	// 5. stepsMovedError, afterRecord, afterRecordStep
	var stepsMovedCases []pv1StepsMovedCase
	recordMoved := func(name string, err error) {
		k, txt, safe := pv1ErrInfo(err)
		var moved *stepsMovedError
		isMoved := errors.As(err, &moved)
		afterFlag := false
		if isMoved {
			afterFlag = moved.afterRecord
		}
		stepsMovedCases = append(stepsMovedCases, pv1StepsMovedCase{
			Name:        name,
			ErrorKind:   k,
			IsConflict:  errors.Is(err, cli.ErrConflict),
			AfterRecord: afterFlag,
			Error:       txt,
			SafeError:   safe,
		})
	}
	recordMoved("direct_before_record", &stepsMovedError{dealID: pv1DealID})
	recordMoved("direct_after_record", &stepsMovedError{dealID: pv1DealID, afterRecord: true})
	recordMoved("afterRecord_rewrites_moved", afterRecord(&stepsMovedError{dealID: pv1DealID}))
	recordMoved("afterRecord_rewrites_wrapped_moved", afterRecord(fmt.Errorf("outer: %w", &stepsMovedError{dealID: pv1DealID})))
	recordMoved("afterRecord_preserves_other_error", afterRecord(cli.InputError("other failure")))
	recordMoved("afterRecord_nil", afterRecord(nil))

	stepOK := afterRecordStep(func(f dealapi.StepFacts) (dealapi.StepParts, error) {
		return dealapi.StepParts{Local: json.RawMessage(`{"n":1}`), Digest: pv1Hex32("ok")}, nil
	})
	partsOK, errOK := stepOK(dealapi.StepFacts{N: 1})
	require.NoError(t, errOK)
	require.Equal(t, pv1Hex32("ok"), partsOK.Digest)
	recordMoved("afterRecordStep_pass", errOK)

	stepMoved := afterRecordStep(func(dealapi.StepFacts) (dealapi.StepParts, error) {
		return dealapi.StepParts{}, &stepsMovedError{dealID: pv1DealID}
	})
	_, errMoved := stepMoved(dealapi.StepFacts{N: 2})
	recordMoved("afterRecordStep_rewrites_moved", errMoved)

	stepOther := afterRecordStep(func(dealapi.StepFacts) (dealapi.StepParts, error) {
		return dealapi.StepParts{}, cli.InputError("step failed")
	})
	_, errOther := stepOther(dealapi.StepFacts{N: 3})
	recordMoved("afterRecordStep_preserves_other", errOther)

	// 6. sellerMember
	sellerKeyHex := pv1PubHex(pv1Ed25519Key("seller"))
	var sellerMemberCases []pv1SellerMemberCase
	for _, tc := range []struct {
		name string
		ev   dealEvent
	}{
		{
			name: "with_key_and_domain",
			ev: dealEvent{
				Seller: &dealSeller{Key: pv1StringPtr(sellerKeyHex), Name: "Example Seller", Domain: "seller.example"},
				Nonces: map[string]string{
					"seller_name":   pv1Hex32("sn-1"),
					"seller_domain": pv1Hex32("sd-1"),
				},
			},
		},
		{
			name: "nil_key_no_domain",
			ev: dealEvent{
				Seller: &dealSeller{Key: nil, Name: "Corner Shop"},
				Nonces: map[string]string{
					"seller_name": pv1Hex32("sn-2"),
				},
			},
		},
		{
			name: "nil_key_with_unicode_name_and_domain",
			ev: dealEvent{
				Seller: &dealSeller{Key: nil, Name: "Zürich Café ✓", Domain: "shop.example"},
				Nonces: map[string]string{
					"seller_name":   pv1Hex32("sn-3"),
					"seller_domain": pv1Hex32("sd-3"),
				},
			},
		},
		{
			name: "refuse_missing_seller_name_nonce",
			ev: dealEvent{
				Seller: &dealSeller{Key: pv1StringPtr(sellerKeyHex), Name: "Example Seller", Domain: "seller.example"},
				Nonces: map[string]string{"seller_domain": pv1Hex32("sd-4")},
			},
		},
		{
			name: "refuse_missing_seller_domain_nonce",
			ev: dealEvent{
				Seller: &dealSeller{Key: pv1StringPtr(sellerKeyHex), Name: "Example Seller", Domain: "seller.example"},
				Nonces: map[string]string{"seller_name": pv1Hex32("sn-5")},
			},
		},
	} {
		m, mErr := sellerMember(tc.ev)
		c := pv1SellerMemberCase{Name: tc.name}
		if mErr != nil {
			c.ErrorKind, c.Error, c.SafeError = pv1ErrInfo(mErr)
		} else {
			c.MemberJCS, c.SHA256 = pv1JCS(t, m)
		}
		sellerMemberCases = append(sellerMemberCases, c)
	}

	// 7. v1OpeningSeller
	var openingSellerCases []pv1OpeningSellerCase
	for _, tc := range []struct {
		name  string
		role  string
		offer *offerHeld
		prop  *xdealv1.ProposeBody
		who   dealWho
	}{
		{
			name:  "seller_role_returns_nil",
			role:  xdealv1.RoleSeller,
			offer: &offerHeld{Own: true},
			prop:  &xdealv1.ProposeBody{To: xdealv1.Some(sellerKeyHex)},
			who:   dealWho{Name: "Example Buyer", Domain: "buyer.example"},
		},
		{
			name:  "buyer_empty_who_name_returns_nil",
			role:  xdealv1.RoleBuyer,
			offer: &offerHeld{Own: false, Signer: sellerKeyHex},
			prop:  &xdealv1.ProposeBody{},
			who:   dealWho{Domain: "seller.example"},
		},
		{
			name:  "buyer_received_offer_uses_offer_signer",
			role:  xdealv1.RoleBuyer,
			offer: &offerHeld{Own: false, Signer: sellerKeyHex},
			prop:  &xdealv1.ProposeBody{To: xdealv1.Some(pv1PubHex(pv1Ed25519Key("buyer")))},
			who:   dealWho{Name: "Example Seller", Domain: "seller.example"},
		},
		{
			name:  "buyer_own_offer_uses_prop_to",
			role:  xdealv1.RoleBuyer,
			offer: &offerHeld{Own: true, Signer: pv1PubHex(pv1Ed25519Key("buyer"))},
			prop:  &xdealv1.ProposeBody{To: xdealv1.Some(sellerKeyHex)},
			who:   dealWho{Name: "Example Seller", Domain: "seller.example"},
		},
		{
			name:  "buyer_own_offer_null_to_leaves_key_nil",
			role:  xdealv1.RoleBuyer,
			offer: &offerHeld{Own: true, Signer: pv1PubHex(pv1Ed25519Key("buyer"))},
			prop:  &xdealv1.ProposeBody{To: xdealv1.NullOf[string]()},
			who:   dealWho{Name: "Example Shop", Domain: "shop.example"},
		},
	} {
		got := v1OpeningSeller(tc.role, tc.offer, tc.prop, tc.who)
		c := pv1OpeningSellerCase{Name: tc.name, IsNil: got == nil}
		if got != nil {
			c.SellerJCS, _ = pv1JCS(t, got)
		}
		openingSellerCases = append(openingSellerCases, c)
	}

	// 8. dealTermsOf
	var termsCases []pv1DealTermsCase
	for _, tc := range []struct {
		name string
		in   dealprofile.Terms
	}{
		{
			name: "full_terms",
			in: dealprofile.Terms{
				Item:         "example lamp",
				Quantity:     pv1Int64Ptr(2),
				PriceMinor:   pv1Int64Ptr(4500),
				DepositMinor: pv1Int64Ptr(500),
				Currency:     "USD",
				When:         "2026-11-05",
				Place:        "Example Depot",
				Handover:     "shipped",
				Conditions:   map[string]string{"warranty": "30d", "packaging": "boxed"},
			},
		},
		{
			name: "zero_terms",
			in:   dealprofile.Terms{},
		},
		{
			name: "empty_conditions_map_omitted",
			in: dealprofile.Terms{
				Item:       "lamp",
				Conditions: map[string]string{},
			},
		},
	} {
		jcs, sum := pv1JCS(t, dealTermsOf(tc.in))
		termsCases = append(termsCases, pv1DealTermsCase{
			Name: tc.name, TermsJCS: jcs, SHA256: sum,
		})
	}

	suite := pv1PureSuite{
		Target:          "deal/go/internal/deal/deal_v1_events.go (pure functions)",
		NoteRefusals:    refusals,
		EventIDs:        eventIDs,
		Digests:         digests,
		EventsOf:        eventsOfCases,
		StepsMoved:      stepsMovedCases,
		SellerMembers:   sellerMemberCases,
		OpeningSellers:  openingSellerCases,
		DealTermsOfRows: termsCases,
	}
	pv1Compare(t, "pure.json", pv1Marshal(t, suite))
}

// --- v1Record suite ---

type pv1RecordCase struct {
	Name          string `json:"name"`
	RecordType    string `json:"record_type,omitempty"`
	BlockJCS      string `json:"block_jcs,omitempty"`
	BodyJCS       string `json:"body_jcs,omitempty"`
	CombinedHash  string `json:"combined_jcs_sha256,omitempty"`
	NonceEmpty    bool   `json:"nonce_empty,omitempty"`
	NonceLen      int    `json:"nonce_len,omitempty"`
	NonceLowerHex bool   `json:"nonce_lower_hex,omitempty"`
	ErrorKind     string `json:"error_kind,omitempty"`
	Error         string `json:"error,omitempty"`
	SafeError     string `json:"safe_error,omitempty"`
}

type pv1RecordSuite struct {
	Target string          `json:"target"`
	Cases  []pv1RecordCase `json:"cases"`
}

func pv1FixEvent(dealID string, events []sealedEvent, at time.Time, ev dealEvent) dealEvent {
	ev.DealID = dealID
	ev.N = int64(len(events) + 1)
	ev.At = at.UTC().Truncate(time.Second).Format("2006-01-02T15:04:05Z")
	ev.Prev = ""
	if len(events) > 0 {
		ev.Prev = events[len(events)-1].Digest
	}
	ev.Producer = pv1Producer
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
		ev.Nonces[name] = pv1Hex32(dealID + ":step" + strconv.FormatInt(ev.N, 10) + ":" + name)
	}
	shareCheckedNonces(events, &ev)
	return ev
}

func pv1BuyerOpenEvent() dealEvent {
	return dealEvent{
		Kind: "open",
		Open: &dealOpen{
			Type:    "purchase",
			Channel: "web",
			Intent: dealIntent{
				Verbatim:      "buy the example lamp for at most 50 USD",
				PartyRole:     dealRoleBuyer,
				MaxTotalMinor: pv1Int64Ptr(5000),
				Allowed:       []string{"pay"},
			},
			Who: dealWho{
				Name:   "Example Seller",
				Domain: "seller.example",
			},
			Terms: dealTerms{
				Item:       "example lamp",
				PriceMinor: pv1Int64Ptr(4500),
				Currency:   "USD",
			},
			Recourse: dealRecourse{
				Rail:       "card",
				Refundable: pv1BoolPtr(true),
			},
		},
	}
}

func pv1SellerOpenEvent() dealEvent {
	ordered := []string{"condition"}
	return dealEvent{
		Kind: "open",
		Open: &dealOpen{
			Type:    "purchase",
			Channel: "web",
			Intent: dealIntent{
				Verbatim:               "sell the example lamp for at least 40 USD",
				PartyRole:              dealRoleSeller,
				MinTotalMinor:          pv1Int64Ptr(4000),
				Allowed:                []string{"offer", "commit"},
				OrderedRepresentations: &ordered,
			},
			Who: dealWho{
				Name:   "Example Buyer",
				Domain: "buyer.example",
			},
			Terms: dealTerms{
				Item:       "example lamp",
				PriceMinor: pv1Int64Ptr(4500),
				Currency:   "USD",
			},
			Recourse: dealRecourse{
				Rail:       "card",
				Refundable: pv1BoolPtr(true),
			},
		},
	}
}

func captureV1RecordCase(t *testing.T, name string, s *dealSession, events []sealedEvent, ev dealEvent) pv1RecordCase {
	t.Helper()
	rec, err := s.v1Record(events, ev)
	c := pv1RecordCase{Name: name}
	if err != nil {
		c.ErrorKind, c.Error, c.SafeError = pv1ErrInfo(err)
		return c
	}
	c.RecordType = rec.RecordType
	c.BlockJCS, _ = pv1JCS(t, rec.Block)
	c.BodyJCS, _ = pv1JCS(t, rec.Body)
	_, c.CombinedHash = pv1JCS(t, struct {
		RecordType string          `json:"record_type"`
		Block      json.RawMessage `json:"block"`
		Body       json.RawMessage `json:"body"`
	}{
		RecordType: rec.RecordType,
		Block:      json.RawMessage(c.BlockJCS),
		Body:       json.RawMessage(c.BodyJCS),
	})
	if rec.Nonce == "" {
		c.NonceEmpty = true
	} else {
		// For check/verdict/approval, deal_v1_events.go:357 draws Nonce from
		// xdealv1.NewNonce() (crypto/rand.Read), so only its length/format is
		// asserted here; Block and Body remain fully pinned byte-for-byte.
		c.NonceLen = len(rec.Nonce)
		c.NonceLowerHex = pv1IsLowerHex64(rec.Nonce)
	}
	return c
}

func TestPinnedV1EventsRecord(t *testing.T) {
	dkey := dealprofile.DealKey(pv1Secret32("v1record"), pv1DealID)
	s := &dealSession{dkey: dkey, secret: pv1Secret32("v1record")}
	sellerKeyHex := pv1PubHex(pv1Ed25519Key("seller"))

	t0 := pv1BaseTime
	t1 := t0.Add(time.Minute)
	t2 := t0.Add(2 * time.Minute)
	t3 := t0.Add(3 * time.Minute)
	t4 := t0.Add(4 * time.Minute)

	// Base buyer event history: step 1 = open, step 2 = opening intent.
	openEv := pv1FixEvent(pv1DealID, nil, t0, pv1BuyerOpenEvent())
	openRaw, err := json.Marshal(openEv)
	require.NoError(t, err)
	openSealed := sealedEvent{
		CapsuleID: v1EventID(pv1DealID, 1),
		Digest:    digestBytesHex(openRaw),
		Sequence:  1,
		Event:     openEv,
	}

	intentOpenEv := pv1FixEvent(pv1DealID, []sealedEvent{openSealed}, t1, dealEvent{
		Kind:   "intent",
		Intent: &openEv.Open.Intent,
		Seller: &dealSeller{Key: pv1StringPtr(sellerKeyHex), Name: "Example Seller", Domain: "seller.example"},
	})
	intentOpenEv.Journey = "" // opening intent clears Journey
	intentDigest := pv1Hex32("opening-intent-digest")
	intentSealed := sealedEvent{
		CapsuleID: v1EventID(pv1DealID, 2),
		Digest:    intentDigest,
		Sequence:  2,
		Event:     intentOpenEv,
	}
	baseEvents := []sealedEvent{openSealed, intentSealed}

	var cases []pv1RecordCase

	// 1. Opening intent with seller key + domain.
	cases = append(cases, captureV1RecordCase(t, "intent_opening_with_seller_key_and_domain", s, []sealedEvent{openSealed}, intentOpenEv))

	// 2. Opening intent with no-layer seller (key == nil, no domain).
	{
		ev := pv1FixEvent(pv1DealID, []sealedEvent{openSealed}, t1, dealEvent{
			Kind:   "intent",
			Intent: &openEv.Open.Intent,
			Seller: &dealSeller{Key: nil, Name: "Corner Shop"},
		})
		ev.Journey = ""
		cases = append(cases, captureV1RecordCase(t, "intent_opening_with_seller_no_layer", s, []sealedEvent{openSealed}, ev))
	}

	// 3. Follow-up intent note (with journey move).
	{
		ev := pv1FixEvent(pv1DealID, baseEvents, t2, dealEvent{
			Kind: "intent",
			Intent: &dealIntent{
				Verbatim:      "raise my limit to 60 USD",
				PartyRole:     dealRoleBuyer,
				MaxTotalMinor: pv1Int64Ptr(6000),
				Allowed:       []string{"pay", "cancel"},
			},
		})
		cases = append(cases, captureV1RecordCase(t, "intent_followup_journey", s, baseEvents, ev))
	}

	// 4. Message note with SentAt.
	{
		ev := pv1FixEvent(pv1DealID, baseEvents, t2, dealEvent{
			Kind: "message",
			Message: &dealMessage{
				From:    "counterparty",
				Channel: "web",
				Text:    "yes, ships tomorrow",
				SentAt:  "2026-11-01T09:01:30Z",
			},
		})
		cases = append(cases, captureV1RecordCase(t, "message_with_sent_at", s, baseEvents, ev))
	}

	// 5. Claim note (committed text + source_kind).
	{
		ev := pv1FixEvent(pv1DealID, baseEvents, t2, dealEvent{
			Kind: "claim",
			Claim: &dealClaim{
				Text:       "in stock at warehouse",
				Source:     "listing",
				SourceKind: "merchant",
			},
		})
		cases = append(cases, captureV1RecordCase(t, "claim_committed", s, baseEvents, ev))
	}

	// 6. Evidence note with len(events) > 1: ref to events[0].Digest is rewritten to events[1].Digest.
	{
		ev := pv1FixEvent(pv1DealID, baseEvents, t2, dealEvent{
			Kind: "evidence",
			Evidence: &dealEvidence{
				About:  "seller website verified",
				Source: "agent",
				Detail: "TLS certificate matched",
			},
		})
		cases = append(cases, captureV1RecordCase(t, "evidence_rewrites_opening_ref_to_intent", s, baseEvents, ev))
	}

	// 7. Evidence note with len(events) == 1: rewrite guard len(events) > 1 is false, opening ref stays.
	{
		ev := pv1FixEvent(pv1DealID, []sealedEvent{openSealed}, t1, dealEvent{
			Kind: "evidence",
			Evidence: &dealEvidence{
				About:  "early observation",
				Source: "agent",
			},
		})
		cases = append(cases, captureV1RecordCase(t, "evidence_single_event_keeps_opening_ref", s, []sealedEvent{openSealed}, ev))
	}

	// 8. Detail change note.
	{
		ev := pv1FixEvent(pv1DealID, baseEvents, t2, dealEvent{
			Kind: "change",
			Change: &dealChange{
				Source: "checkout_page",
				Terms: &dealTerms{
					Item:       "example lamp",
					PriceMinor: pv1Int64Ptr(4600),
					Currency:   "USD",
					When:       "2026-11-05",
				},
			},
		})
		cases = append(cases, captureV1RecordCase(t, "detail_change", s, baseEvents, ev))
	}

	// 9. Agent move (searched).
	{
		ev := pv1FixEvent(pv1DealID, baseEvents, t2, dealEvent{
			Kind: "agent_move",
			AgentMove: &dealAgentMove{
				Move:    moveSearched,
				Where:   "catalog index",
				Results: pv1Int64Ptr(3),
			},
		})
		cases = append(cases, captureV1RecordCase(t, "agent_move_searched", s, baseEvents, ev))
	}

	// 10. Disclosure note.
	{
		ev := pv1FixEvent(pv1DealID, baseEvents, t2, dealEvent{
			Kind: "disclosure",
			Disclosure: &dealDisclosure{
				To:      "counterparty",
				Channel: "web",
				Fields:  []dealDisclosureField{{Class: "email", Value: "buyer-contact@buyer.example"}},
			},
		})
		cases = append(cases, captureV1RecordCase(t, "disclosure", s, baseEvents, ev))
	}

	// 11. Counterparty profile record (after a snapshot/check).
	snapEv := pv1FixEvent(pv1DealID, baseEvents, t2, dealEvent{
		Kind: "snapshot",
		Snapshot: &dealSnapshot{
			Action:      "pay",
			AmountMinor: pv1Int64Ptr(4500),
			PaymentRef:  pv1Hex32("ln-payment-hash"),
			Terms:       &dealTerms{Item: "example lamp", PriceMinor: pv1Int64Ptr(4500), Currency: "USD"},
			Recourse:    &dealRecourse{Rail: "card", Refundable: pv1BoolPtr(true)},
		},
	})
	snapSealed := sealedEvent{
		CapsuleID: v1EventID(pv1DealID, 3),
		Digest:    pv1Hex32("snap-3-digest"),
		Sequence:  3,
		Event:     snapEv,
	}
	eventsWithSnap := append(slices.Clone(baseEvents), snapSealed)

	// 12. Check (snapshot) with PaymentRef -> copies nb["payment_ref"] and draws Nonce.
	cases = append(cases, captureV1RecordCase(t, "check_with_payment_ref", s, baseEvents, snapEv))

	// 13. Verdict (check) with ReceivedHistory and Rules.InputID -> copies received_history & rules_input.
	verdictEv := pv1FixEvent(pv1DealID, eventsWithSnap, t3, dealEvent{
		Kind: "check",
		Check: &dealCheckResult{
			Action:      "pay",
			Snapshot:    snapSealed.CapsuleID,
			Verdict:     "pause",
			Differences: []dealDifference{{Question: "safety", Rule: "rules_escalate"}},
			Unverified:  []string{},
			Notes:       []string{},
			Card:        "Pay $45 to Example Seller?",
			Options:     []dealOption{{ID: "hold", Label: "Hold"}, {ID: "proceed", Label: "Pay $45"}},
			Remote:      dealRemoteResult{Status: "not_configured"},
			Rules: &dealRules{
				Status:           "evaluated",
				RulesetID:        "example-pack",
				DefinitionDigest: pv1Hex32("pack-def"),
				CheckerSHA256:    pv1Hex32("checker-bin"),
				Verdict:          "escalate",
				History:          &dealRulesHistory{Days: 30, Acts: 0, Complete: true},
				ReceivedHistory: &xdealv1.ReceivedHistoryDigests{
					HistorySHA256: []string{pv1Hex32("hist-doc-1")},
					InputSHA256:   pv1Hex32("hist-input"),
					AloneDeny:     true,
				},
				InputID: pv1Hex32("rules-input-rec"),
			},
		},
	})
	verdictSealed := sealedEvent{
		CapsuleID: v1EventID(pv1DealID, 4),
		Digest:    pv1Hex32("verdict-4-digest"),
		Sequence:  4,
		Event:     verdictEv,
	}
	cases = append(cases, captureV1RecordCase(t, "verdict_with_received_history_and_rules_input", s, eventsWithSnap, verdictEv))

	// 14. Counterparty profile referencing check step.
	{
		eventsWithVerdict := append(slices.Clone(eventsWithSnap), verdictSealed)
		cpEv := pv1FixEvent(pv1DealID, eventsWithVerdict, t4, dealEvent{
			Kind: "counterparty_profile",
			CounterpartyProfile: &dealCounterpartyProfile{
				Check: verdictSealed.CapsuleID,
				Payee: pv1ProfileFP(t, pv1Secret32("v1record"), "payee", "example seller"),
			},
		})
		cases = append(cases, captureV1RecordCase(t, "counterparty_profile", s, eventsWithVerdict, cpEv))
	}

	// 15. Approval (confirm_limits on a seller deal) strips ordered_representations from previous and new.
	{
		sOpen := pv1FixEvent(pv1DealID, nil, t0, pv1SellerOpenEvent())
		sOpenRaw, mErr := json.Marshal(sOpen)
		require.NoError(t, mErr)
		sOpenSealed := sealedEvent{
			CapsuleID: v1EventID(pv1DealID, 1),
			Digest:    digestBytesHex(sOpenRaw),
			Sequence:  1,
			Event:     sOpen,
		}
		sIntent := pv1FixEvent(pv1DealID, []sealedEvent{sOpenSealed}, t1, dealEvent{
			Kind:   "intent",
			Intent: &sOpen.Open.Intent,
		})
		sIntent.Journey = ""
		sIntentSealed := sealedEvent{
			CapsuleID: v1EventID(pv1DealID, 2),
			Digest:    pv1Hex32("seller-intent-digest"),
			Sequence:  2,
			Event:     sIntent,
		}
		prevOrd := []string{"condition"}
		newOrd := []string{"condition", "authenticity"}
		sProp := pv1FixEvent(pv1DealID, []sealedEvent{sOpenSealed, sIntentSealed}, t2, dealEvent{
			Kind: "intent",
			Intent: &dealIntent{
				Verbatim:               "allow share_contact and also state authenticity",
				PartyRole:              dealRoleSeller,
				Allowed:                []string{"offer", "commit", "share_contact"},
				OrderedRepresentations: &newOrd,
			},
		})
		sPropSealed := sealedEvent{
			CapsuleID: v1EventID(pv1DealID, 3),
			Digest:    pv1Hex32("seller-prop-digest"),
			Sequence:  3,
			Event:     sProp,
		}
		sellerEvents := []sealedEvent{sOpenSealed, sIntentSealed, sPropSealed}
		appEv := pv1FixEvent(pv1DealID, sellerEvents, t3, dealEvent{
			Kind: "approval",
			Approval: &dealApproval{
				Check:    sPropSealed.CapsuleID,
				Choice:   "confirm_limits",
				Approver: "user",
				Said:     "yes, update the limits",
				Proceed:  true,
				Limits: &dealLimits{
					Previous: dealLimitSet{
						Allowed:                []string{"offer", "commit"},
						OrderedRepresentations: &prevOrd,
					},
					New: dealLimitSet{
						Allowed:                []string{"offer", "commit", "share_contact"},
						OrderedRepresentations: &newOrd,
					},
				},
			},
		})
		cases = append(cases, captureV1RecordCase(t, "approval_confirm_limits_strips_ordered_representations", s, sellerEvents, appEv))
	}

	// 16. Refusal: unsupported record type (baseline / open).
	cases = append(cases, captureV1RecordCase(t, "refuse_unsupported_type_baseline", s, nil, openEv))

	// 17. Refusal: unsupported record type (close).
	{
		closeEv := pv1FixEvent(pv1DealID, baseEvents, t2, dealEvent{
			Kind: "close",
			Close: &dealCloseResult{
				dealCloseInput: dealCloseInput{Status: "received"},
				Outcome:        "completed",
				Differences:    []dealDifference{},
			},
		})
		cases = append(cases, captureV1RecordCase(t, "refuse_unsupported_type_close", s, baseEvents, closeEv))
	}

	// 18. Refusal: checkSealable fails on schema violation (space in detail_change source).
	{
		badEv := pv1FixEvent(pv1DealID, baseEvents, t2, dealEvent{
			Kind: "change",
			Change: &dealChange{
				Source: "invalid source",
				Terms:  &dealTerms{Item: "example lamp"},
			},
		})
		cases = append(cases, captureV1RecordCase(t, "refuse_check_sealable_schema", s, baseEvents, badEv))
	}

	// 19. Refusal: checkSealable fails on local value leak (counterparty name in non-committed place).
	{
		leakEv := pv1FixEvent(pv1DealID, baseEvents, t2, dealEvent{
			Kind: "change",
			Change: &dealChange{
				Source: "checkout_page",
				Terms:  &dealTerms{Place: "Example Seller"},
			},
		})
		cases = append(cases, captureV1RecordCase(t, "refuse_check_sealable_local_value_leak", s, baseEvents, leakEv))
	}

	// 19. Refusal: opening intent with Seller missing seller_name nonce.
	{
		badSeller := intentOpenEv
		badSeller.Nonces = map[string]string{"verbatim": intentOpenEv.Nonces["verbatim"]}
		cases = append(cases, captureV1RecordCase(t, "refuse_seller_missing_nonce", s, []sealedEvent{openSealed}, badSeller))
	}

	suite := pv1RecordSuite{
		Target: "deal/go/internal/deal.(*dealSession).v1Record",
		Cases:  cases,
	}
	pv1Compare(t, "v1_record.json", pv1Marshal(t, suite))
}

// --- Store-backed functions suite ---

type pv1StoreFixture struct {
	t       *testing.T
	session *dealSession
	ownKey  ed25519.PrivateKey
	cpKey   ed25519.PrivateKey
	peerKey ed25519.PrivateKey
	now     time.Time
}

func newPV1StoreFixture(t *testing.T, label string, migrate bool) *pv1StoreFixture {
	t.Helper()
	return newPV1StoreFixtureWithKeys(
		t,
		label,
		migrate,
		pv1Ed25519Key("own-signing"),
		pv1Ed25519Key("own-checkpoint"),
		pv1Ed25519Key("peer-signing"),
	)
}

func newPV1StoreFixtureWithKeys(t *testing.T, label string, migrate bool, ownKey, cpKey, peerKey ed25519.PrivateKey) *pv1StoreFixture {
	t.Helper()
	ctx := t.Context()
	dir := t.TempDir()

	ownSeedPath := filepath.Join(dir, "signing.seed")
	cpSeedPath := filepath.Join(dir, "checkpoint.seed")
	dbPath := filepath.Join(dir, "deal.db")
	require.NoError(t, os.WriteFile(ownSeedPath, []byte(hex.EncodeToString(ownKey.Seed())), 0o600))
	require.NoError(t, os.WriteFile(cpSeedPath, []byte(hex.EncodeToString(cpKey.Seed())), 0o600))

	ownPub := pv1Pub(ownKey)
	p := cli.Profile{
		Name:        "deal",
		Type:        "sqlite",
		Namespace:   "deal",
		LogID:       "deal/cadence",
		Signing:     cli.Secret{File: ownSeedPath},
		TrustedKeys: []string{hex.EncodeToString(ownPub)},
	}
	p.Connection.Database = dbPath
	p.Checkpoint.Signing = cli.Secret{File: cpSeedPath}
	p.Checkpoint.TrustedKeys = []string{pv1PubHex(cpKey)}

	db, _, err := cli.SqliteConnection(p)
	require.NoError(t, err)
	for _, stmt := range dealIndexSchema {
		_, err = db.ExecContext(ctx, stmt)
		require.NoError(t, err)
	}
	secret := pv1Secret32("store")
	_, err = db.ExecContext(ctx, `INSERT INTO deal_store (id, secret) VALUES (1, ?)`, secret)
	require.NoError(t, err)

	originals, err := dealOriginals(p, db, []ed25519.PublicKey{ownPub})
	require.NoError(t, err)
	require.NoError(t, originals.Init(ctx))

	signer, err := evidencebook.NewEd25519Signer(ownKey)
	require.NoError(t, err)

	f := &pv1StoreFixture{
		t:       t,
		ownKey:  ownKey,
		cpKey:   cpKey,
		peerKey: peerKey,
		now:     pv1BaseTime,
	}
	clock := func() time.Time { return f.now }

	shelf, err := evidencebook.OpenSQLiteShelf(ctx, evidencebook.ShelfConfig{
		Path:          dbPath,
		LockPath:      dbPath + ".deal.lock",
		Random:        newPV1Reader("shelf:" + label),
		Operator:      "deal",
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

	cadence, err := shelf.Cadence(ctx, evidencebook.CadenceConfig{
		LogID: p.LogID,
		Ended: func(context.Context, string) (bool, error) { return false, nil },
	})
	require.NoError(t, err)
	if migrate {
		require.NoError(t, cadence.Migrate(ctx, f.now))
	}

	st, err := dealapi.Open(ctx, dealapi.Config{
		Shelf:         shelf,
		DB:            db,
		SigningKey:    ownPub,
		CheckpointKey: pv1Pub(cpKey),
		ShelfLogID:    p.LogID,
		Now:           clock,
		Random:        newPV1Reader("dealstore:" + label),
	})
	require.NoError(t, err)

	s := &dealSession{
		p:         p,
		dp:        p,
		db:        db,
		key:       ownKey,
		keys:      []ed25519.PublicKey{ownPub},
		secret:    secret,
		dkey:      dealprofile.DealKey(secret, pv1DealID),
		originals: originals,
		shelf:     shelf,
		cadence:   cadence,
		store:     st,
		unlock:    shelf.Release,
		v1:        true,
	}
	require.NoError(t, cli.MarkStoreOwned(ctx, db, Name, s))
	s.index = s.books()
	f.session = s

	t.Cleanup(func() {
		assert.NoError(t, s.close())
	})
	return f
}

func (f *pv1StoreFixture) offerBuyerDeal(label string) dealapi.Sent {
	f.t.Helper()
	return f.offerDeal(
		xdealv1.RoleBuyer,
		xdealv1.Some(pv1PubHex(f.peerKey)),
		dealprofile.Terms{
			Item:       "example lamp",
			PriceMinor: pv1Int64Ptr(4500),
			Currency:   "USD",
		},
		label,
	)
}

func (f *pv1StoreFixture) offerDeal(role string, to xdealv1.Null[string], terms dealprofile.Terms, label string) dealapi.Sent {
	f.t.Helper()
	body := xdealv1.ProposeBody{
		Role:       role,
		To:         to,
		Terms:      terms,
		PackDigest: pv1Hex32("pack-digest"),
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
			},
			Named: map[string]xdealv1.Named{},
		},
		Adjudicator: xdealv1.NullOf[xdealv1.Adjudicator](),
		Forums:      []string{},
		Witnesses:   []xdealv1.Witness{},
	}
	offer, err := f.session.store.Offer(f.t.Context(), body, label)
	require.NoError(f.t, err)
	return offer
}

func pv1DeterministicStep(t *testing.T, s *dealSession, dealID string, events []sealedEvent, at time.Time, ev dealEvent, opening bool, localOnly bool) v1PendingStep {
	t.Helper()
	fixed := new(dealEvent)
	return v1PendingStep{
		ev: fixed,
		step: dealapi.JournalStep{
			Kind: ev.Kind,
			Build: func(f dealapi.StepFacts) (dealapi.StepParts, error) {
				e := pv1FixEvent(dealID, events, at, ev)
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

type pv1StepBuildCase struct {
	Name      string `json:"name"`
	LocalJCS  string `json:"local_jcs,omitempty"`
	Digest    string `json:"digest,omitempty"`
	RecordJCS string `json:"record_jcs,omitempty"`
	SHA256    string `json:"combined_sha256,omitempty"`
	ErrorKind string `json:"error_kind,omitempty"`
	Error     string `json:"error,omitempty"`
	SafeError string `json:"safe_error,omitempty"`
}

type pv1RoundTripResult struct {
	DealID          string `json:"deal_id"`
	StoreV1JCS      string `json:"store_v1_jcs"`
	StoreV1SHA256   string `json:"store_v1_sha256"`
	StoredEventsJCS string `json:"v1_stored_events_jcs"`
	EventsJCS       string `json:"v1_events_jcs"`
	JournalJCS      string `json:"journal_records_jcs"`
	JournalSHA256   string `json:"journal_records_sha256"`
}

type pv1UseNoteCase struct {
	Name      string `json:"name"`
	Opened    bool   `json:"opened"`
	Count     int    `json:"event_count"`
	EventsJCS string `json:"events_jcs,omitempty"`
	ErrorKind string `json:"error_kind,omitempty"`
	Error     string `json:"error,omitempty"`
	SafeError string `json:"safe_error,omitempty"`
}

type pv1OpenV1Case struct {
	Name      string `json:"name"`
	ErrorKind string `json:"error_kind,omitempty"`
	Error     string `json:"error,omitempty"`
	SafeError string `json:"safe_error,omitempty"`
}

type pv1MemoryCase struct {
	Name     string `json:"name"`
	IsNil    bool   `json:"is_nil"`
	StepsJCS string `json:"steps_jcs,omitempty"`
	SHA256   string `json:"steps_jcs_sha256,omitempty"`
}

type pv1UnsentOfferCase struct {
	Name      string `json:"name"`
	DealID    string `json:"deal_id,omitempty"`
	ErrorKind string `json:"error_kind,omitempty"`
	Error     string `json:"error,omitempty"`
	SafeError string `json:"safe_error,omitempty"`
}

type pv1UnsentDealsCase struct {
	Name   string `json:"name"`
	IsNil  bool   `json:"is_nil"`
	MapJCS string `json:"map_jcs,omitempty"`
	Count  int    `json:"count"`
	Error  string `json:"error,omitempty"`
}

type pv1StoreOpsSuite struct {
	Target          string               `json:"target"`
	StepBuilds      []pv1StepBuildCase   `json:"v1_step_and_local_step"`
	RoundTrip       pv1RoundTripResult   `json:"store_v1_and_read_round_trip"`
	ReadErrors      []pv1EventsOfCase    `json:"v1_events_store_errors"`
	UseV1NoteCases  []pv1UseNoteCase     `json:"use_v1_note"`
	OpenV1Refusals  []pv1OpenV1Case      `json:"open_v1_refusals"`
	MemorySteps     []pv1MemoryCase      `json:"v1_memory_steps"`
	UnsentOffers    []pv1UnsentOfferCase `json:"unsent_offer_deal"`
	UnsentDealsRows []pv1UnsentDealsCase `json:"mark_and_v1_unsent_deals"`
}

func TestPinnedV1EventsStoreOps(t *testing.T) {
	ctx := t.Context()

	// 1. v1Step & v1LocalStep on textless events (0 crypto/rand calls in fixStep;
	// At is overwritten by StepFacts.At / explicit at, so 0 clock dependence).
	var stepBuildCases []pv1StepBuildCase
	{
		f := newPV1StoreFixture(t, "step-builds", true)
		s := f.session
		openEv := pv1FixEvent(pv1DealID, nil, pv1BaseTime, pv1BuyerOpenEvent())
		openRaw, err := json.Marshal(openEv)
		require.NoError(t, err)
		openSealed := sealedEvent{
			CapsuleID: v1EventID(pv1DealID, 1),
			Digest:    digestBytesHex(openRaw),
			Sequence:  1,
			Event:     openEv,
		}
		intentEv := pv1FixEvent(pv1DealID, []sealedEvent{openSealed}, pv1BaseTime.Add(time.Minute), dealEvent{
			Kind:   "intent",
			Intent: &openEv.Open.Intent,
		})
		intentEv.Journey = ""
		intentSealed := sealedEvent{
			CapsuleID: v1EventID(pv1DealID, 2),
			Digest:    pv1Hex32("step-build-intent"),
			Sequence:  2,
			Event:     intentEv,
		}
		base := []sealedEvent{openSealed, intentSealed}

		captureStepBuild := func(name string, p v1PendingStep, facts dealapi.StepFacts) error {
			parts, bErr := p.step.Build(facts)
			c := pv1StepBuildCase{Name: name}
			if bErr != nil {
				c.ErrorKind, c.Error, c.SafeError = pv1ErrInfo(bErr)
			} else {
				c.Digest = parts.Digest
				var localDoc any
				require.NoError(t, json.Unmarshal(parts.Local, &localDoc))
				c.LocalJCS, _ = pv1JCS(t, localDoc)
				if parts.Record != nil {
					blockJCS, _ := pv1JCS(t, parts.Record.Block)
					bodyJCS, _ := pv1JCS(t, parts.Record.Body)
					c.RecordJCS, _ = pv1JCS(t, struct {
						RecordType string          `json:"record_type"`
						Block      json.RawMessage `json:"block"`
						Body       json.RawMessage `json:"body"`
						Nonce      string          `json:"nonce,omitempty"`
					}{
						RecordType: parts.Record.RecordType,
						Block:      json.RawMessage(blockJCS),
						Body:       json.RawMessage(bodyJCS),
						Nonce:      parts.Record.Nonce,
					})
				}
				_, c.SHA256 = pv1JCS(t, struct {
					Local  string `json:"local"`
					Digest string `json:"digest"`
					Record string `json:"record"`
				}{Local: c.LocalJCS, Digest: c.Digest, Record: c.RecordJCS})
			}
			stepBuildCases = append(stepBuildCases, c)
			return bErr
		}

		// Textless detail_change step through v1Step (builds JournalRecord).
		captureStepBuild("v1Step_change_builds_record", s.v1Step(pv1DealID, base, dealEvent{
			Kind: "change",
			Change: &dealChange{
				Source: "checkout_page",
				Terms:  &dealTerms{Item: "example lamp", PriceMinor: pv1Int64Ptr(4600), Currency: "USD"},
			},
		}, false), dealapi.StepFacts{N: 3, Prev: intentSealed.Digest, At: "2026-11-01T09:05:00Z"})

		// Textless detail_change step through v1Step with opening=true (clears Journey).
		captureStepBuild("v1Step_opening_true_clears_journey", s.v1Step(pv1DealID, base, dealEvent{
			Kind: "change",
			Change: &dealChange{
				Source: "checkout_page",
				Terms:  &dealTerms{Item: "example lamp", PriceMinor: pv1Int64Ptr(4600), Currency: "USD"},
			},
		}, true), dealapi.StepFacts{N: 3, Prev: intentSealed.Digest, At: "2026-11-01T09:05:00Z"})

		// Textless detail_change step through v1Step where v1Record refuses (invalid source).
		captureStepBuild("v1Step_record_error_propagates", s.v1Step(pv1DealID, base, dealEvent{
			Kind: "change",
			Change: &dealChange{
				Source: "invalid source",
				Terms:  &dealTerms{Item: "example lamp"},
			},
		}, false), dealapi.StepFacts{N: 3, Prev: intentSealed.Digest, At: "2026-11-01T09:05:00Z"})

		// Textless counterparty_profile step through v1Step (stays local only, Record == nil).
		captureStepBuild("v1Step_counterparty_profile_local_only", s.v1Step(pv1DealID, base, dealEvent{
			Kind: "counterparty_profile",
			CounterpartyProfile: &dealCounterpartyProfile{
				Check: v1EventID(pv1DealID, 2),
				Payee: pv1ProfileFP(t, s.secret, "payee", "example seller"),
			},
		}, false), dealapi.StepFacts{N: 3, Prev: intentSealed.Digest, At: "2026-11-01T09:05:00Z"})

		// Textless evidence step through v1Step (rewrites opening ref to intent).
		captureStepBuild("v1Step_evidence_textless_builds_record", s.v1Step(pv1DealID, base, dealEvent{
			Kind:     "evidence",
			Evidence: &dealEvidence{About: "carrier scan confirmed", Source: "agent"},
		}, false), dealapi.StepFacts{N: 3, Prev: intentSealed.Digest, At: "2026-11-01T09:06:00Z"})

		// v1Step drift on N -> stepsMovedError.
		driftNErr := captureStepBuild("v1Step_drift_n_returns_stepsMovedError", s.v1Step(pv1DealID, base, dealEvent{
			Kind:     "evidence",
			Evidence: &dealEvidence{About: "drift", Source: "agent"},
		}, false), dealapi.StepFacts{N: 99, Prev: intentSealed.Digest, At: "2026-11-01T09:06:00Z"})
		var movedN *stepsMovedError
		require.ErrorAs(t, driftNErr, &movedN)
		assert.Equal(t, pv1DealID, movedN.dealID)
		assert.False(t, movedN.afterRecord)

		// v1LocalStep for textless act -> keeps caller at and digest, Record == nil.
		captureStepBuild("v1LocalStep_act_keeps_at_and_digest", s.v1LocalStep(pv1DealID, base, dealEvent{
			Kind: "act",
			Act:  &dealAct{Action: "pay", AmountMinor: pv1Int64Ptr(4500), Currency: "USD"},
		}, "2026-11-01T09:07:00Z", pv1Hex32("book-act-digest")), dealapi.StepFacts{N: 3, Prev: intentSealed.Digest, At: "2026-11-01T09:99:00Z"})

		// v1LocalStep drift on Prev -> stepsMovedError.
		driftPrevErr := captureStepBuild("v1LocalStep_drift_prev_returns_stepsMovedError", s.v1LocalStep(pv1DealID, base, dealEvent{
			Kind: "act",
			Act:  &dealAct{Action: "pay"},
		}, "2026-11-01T09:07:00Z", pv1Hex32("book-act-digest")), dealapi.StepFacts{N: 3, Prev: pv1Hex32("wrong-prev"), At: "2026-11-01T09:07:00Z"})
		var movedPrev *stepsMovedError
		require.ErrorAs(t, driftPrevErr, &movedPrev)
		assert.Equal(t, pv1DealID, movedPrev.dealID)
		assert.False(t, movedPrev.afterRecord)
	}

	// 2. Full storeV1 + sealV1Step + sealV1 + v1Events + v1StoredEvents round-trip
	// through a real dealapi.Store with fixed clock, keys, and random stream.
	var roundTrip pv1RoundTripResult
	var readErrors []pv1EventsOfCase
	{
		f := newPV1StoreFixture(t, "round-trip", true)
		offer := f.offerBuyerDeal("offer-rt")
		dealID := offer.DealID
		s := f.session
		s.dkey = dealprofile.DealKey(s.secret, dealID)

		// Step 1 (open, local) + Step 2 (opening intent, journal) via storeV1.
		openEv := pv1BuyerOpenEvent()
		p1 := pv1DeterministicStep(t, s, dealID, nil, f.now, openEv, false, true)
		p2 := v1PendingStep{ev: new(dealEvent)}
		p2.step = dealapi.JournalStep{
			Kind: "intent",
			Build: func(sf dealapi.StepFacts) (dealapi.StepParts, error) {
				local1, err := json.Marshal(*p1.ev)
				if err != nil {
					return dealapi.StepParts{}, err
				}
				after1 := []sealedEvent{{
					CapsuleID: v1EventID(dealID, p1.ev.N),
					Digest:    digestBytesHex(local1),
					Sequence:  uint64(p1.ev.N),
					Event:     *p1.ev,
				}}
				inner := pv1DeterministicStep(t, s, dealID, after1, f.now, dealEvent{
					Kind:   "intent",
					Intent: &openEv.Open.Intent,
					Seller: &dealSeller{
						Key:    pv1StringPtr(pv1PubHex(f.peerKey)),
						Name:   "Example Seller",
						Domain: "seller.example",
					},
				}, true, false)
				parts, err := inner.step.Build(sf)
				*p2.ev = *inner.ev
				return parts, err
			},
		}
		batch1, err := s.storeV1(ctx, dealID, p1, p2)
		require.NoError(t, err)
		require.Len(t, batch1, 2)

		// Step 3: textless detail_change via sealV1Step (exercises sealV1Step -> sealV1 -> storeV1 -> v1Step).
		f.now = f.now.Add(time.Minute)
		se3, err := s.sealV1Step(ctx, dealID, batch1, dealEvent{
			Kind: "change",
			Change: &dealChange{
				Source: "checkout_page",
				Terms:  &dealTerms{Item: "example lamp", PriceMinor: pv1Int64Ptr(4600), Currency: "USD"},
			},
		})
		require.NoError(t, err)
		allEvs := append(slices.Clone(batch1), se3)

		// Step 4: textless counterparty_profile via sealV1 (local-only journal step).
		f.now = f.now.Add(time.Minute)
		se4, err := s.sealV1(ctx, dealID, allEvs, dealEvent{
			Kind: "counterparty_profile",
			CounterpartyProfile: &dealCounterpartyProfile{
				Check: se3.CapsuleID,
				Payee: pv1ProfileFP(t, s.secret, "payee", "example seller"),
			},
		}, false)
		require.NoError(t, err)
		allEvs = append(allEvs, se4)

		// Step 5: textless local act via storeV1 + v1LocalStep.
		f.now = f.now.Add(time.Minute)
		batch5, err := s.storeV1(ctx, dealID, s.v1LocalStep(dealID, allEvs, dealEvent{
			Kind: "act",
			Act:  &dealAct{Action: "pay", AmountMinor: pv1Int64Ptr(4600), Currency: "USD"},
		}, "2026-11-01T09:03:00Z", pv1Hex32("rt-act-digest")))
		require.NoError(t, err)
		require.Len(t, batch5, 1)
		allEvs = append(allEvs, batch5[0])

		storedEvs, err := s.v1StoredEvents(ctx, dealID)
		require.NoError(t, err)
		liveEvs, err := s.v1Events(ctx, dealID)
		require.NoError(t, err)
		journal, err := s.store.DealJournal(ctx, dealID)
		require.NoError(t, err)

		roundTrip.DealID = dealID
		roundTrip.StoreV1JCS, roundTrip.StoreV1SHA256 = pv1JCS(t, summarizeSealedEvents(allEvs))
		roundTrip.StoredEventsJCS, _ = pv1JCS(t, summarizeSealedEvents(storedEvs))
		roundTrip.EventsJCS, _ = pv1JCS(t, summarizeSealedEvents(liveEvs))
		roundTrip.JournalJCS, roundTrip.JournalSHA256 = pv1JCS(t, journal)

		// Also test v1Events and v1StoredEvents when deal_v1_events holds a null local step.
		_, err = s.db.ExecContext(ctx,
			`INSERT INTO deal_v1_events (deal_id, n, kind, local, record_digest, payload, record_type) VALUES (?,?,?,?,?,?,?)`,
			pv1OtherDealID, 1, "intent", "null", pv1Hex32("null-step"), nil, "intent",
		)
		require.NoError(t, err)
		for _, tc := range []struct {
			name string
			fn   func() ([]sealedEvent, error)
		}{
			{"v1Events_null_local", func() ([]sealedEvent, error) { return s.v1Events(ctx, pv1OtherDealID) }},
			{"v1StoredEvents_null_local", func() ([]sealedEvent, error) { return s.v1StoredEvents(ctx, pv1OtherDealID) }},
		} {
			_, rErr := tc.fn()
			k, txt, safe := pv1ErrInfo(rErr)
			readErrors = append(readErrors, pv1EventsOfCase{Name: tc.name, ErrorKind: k, Error: txt, SafeError: safe})
		}
	}

	// 3. useV1Note cases (disallowed kinds, unmigrated store, empty deal non-intent, already-opened deal).
	var useNoteCases []pv1UseNoteCase
	{
		// Unmigrated store refusal.
		fUnmig := newPV1StoreFixture(t, "use-unmigrated", false)
		_, opened, err := fUnmig.session.useV1Note(ctx, pv1DealID, "message", nil, nil)
		k, txt, safe := pv1ErrInfo(err)
		useNoteCases = append(useNoteCases, pv1UseNoteCase{
			Name: "refuse_unmigrated_store", Opened: opened, ErrorKind: k, Error: txt, SafeError: safe,
		})

		// Migrated store tests.
		f := newPV1StoreFixture(t, "use-migrated", true)
		s := f.session
		for _, badKind := range []string{"act", "payment_received", "delivered", "close"} {
			_, opened, err := s.useV1Note(ctx, pv1DealID, badKind, nil, nil)
			k, txt, safe := pv1ErrInfo(err)
			useNoteCases = append(useNoteCases, pv1UseNoteCase{
				Name: "refuse_kind_" + badKind, Opened: opened, ErrorKind: k, Error: txt, SafeError: safe,
			})
		}

		// Empty deal with kind != "intent".
		_, opened, err = s.useV1Note(ctx, pv1DealID, "message", nil, nil)
		k, txt, safe = pv1ErrInfo(err)
		useNoteCases = append(useNoteCases, pv1UseNoteCase{
			Name: "refuse_no_intent_yet", Opened: opened, ErrorKind: k, Error: txt, SafeError: safe,
		})

		// Empty deal with kind == "intent" delegates to openV1 (returns opened=true even when openV1 refuses).
		_, opened, err = s.useV1Note(ctx, pv1DealID, "intent", []byte(`{"verbatim":"x"}`), nil)
		k, txt, safe = pv1ErrInfo(err)
		useNoteCases = append(useNoteCases, pv1UseNoteCase{
			Name: "intent_delegates_to_openV1_refusal", Opened: opened, ErrorKind: k, Error: txt, SafeError: safe,
		})

		// Already-opened deal returns existing events with opened=false.
		offer := f.offerBuyerDeal("offer-usenote")
		s.dkey = dealprofile.DealKey(s.secret, offer.DealID)
		p1 := pv1DeterministicStep(t, s, offer.DealID, nil, f.now, pv1BuyerOpenEvent(), false, true)
		_, err = s.storeV1(ctx, offer.DealID, p1)
		require.NoError(t, err)
		evs, opened, err := s.useV1Note(ctx, offer.DealID, "message", nil, nil)
		require.NoError(t, err)
		evsJCS, _ := pv1JCS(t, summarizeSealedEvents(evs))
		useNoteCases = append(useNoteCases, pv1UseNoteCase{
			Name: "existing_deal_returns_events", Opened: opened, Count: len(evs), EventsJCS: evsJCS,
		})
	}

	// 4. openV1 refusal paths (every validation branch before fixStep).
	var openV1Refusals []pv1OpenV1Case
	{
		f := newPV1StoreFixture(t, "open-v1-refusals", true)
		s := f.session
		offer := f.offerBuyerDeal("offer-openv1")
		validOpening := []byte(`{"type":"purchase","channel":"web","who":{"name":"Example Seller","domain":"seller.example"},"recourse":{"rail":"card","refundable":true}}`)
		validIntent := []byte(`{"verbatim":"buy the example lamp","max_total_minor":5000,"allowed":["pay"]}`)

		addOpenCase := func(name, dealID string, raw, opening []byte) {
			_, err := s.openV1(ctx, dealID, raw, opening)
			k, txt, safe := pv1ErrInfo(err)
			openV1Refusals = append(openV1Refusals, pv1OpenV1Case{
				Name: name, ErrorKind: k, Error: txt, SafeError: safe,
			})
		}

		addOpenCase("refuse_empty_opening", offer.DealID, validIntent, nil)
		addOpenCase("refuse_unknown_field_in_opening", offer.DealID, validIntent, []byte(`{"type":"purchase","extra":1}`))
		addOpenCase("refuse_unknown_field_in_input", offer.DealID, []byte(`{"verbatim":"x","extra":1}`), validOpening)
		addOpenCase("refuse_unknown_deal", pv1OtherDealID, validIntent, validOpening)
		addOpenCase("refuse_mismatched_party_role", offer.DealID, []byte(`{"verbatim":"sell lamp","party_role":"seller","allowed":["offer"]}`), validOpening)
		addOpenCase("refuse_invalid_deal_type", offer.DealID, validIntent, []byte(`{"type":"invalid_type","who":{"name":"Example Seller","domain":"seller.example"},"recourse":{"rail":"card","refundable":true}}`))

		// Missing offer in store (deal_v1 row exists pointing to unknown offer_digest).
		_, err := s.db.ExecContext(ctx,
			`INSERT INTO deal_v1 (deal_id, side, role, offer_digest, counterparty_key, counterparty_agreement, own_agreement_id, own_agreement_digest) VALUES (?,?,?,?,?,?,?,?)`,
			pv1OtherDealID, "buyer", "buyer", pv1Hex32("missing-offer"), pv1PubHex(f.peerKey), "", "", "",
		)
		require.NoError(t, err)
		_, err = s.db.ExecContext(ctx,
			`INSERT INTO deal_versions (deal_id, version, own_log_id, counterparty_log_id, state) VALUES (?,?,?,?,?)`,
			pv1OtherDealID, "x-deal-v1", "deal/"+pv1OtherDealID, "", "offered",
		)
		require.NoError(t, err)
		addOpenCase("refuse_missing_offer", pv1OtherDealID, validIntent, validOpening)
	}

	// 5. v1MemorySteps
	var memoryCases []pv1MemoryCase
	{
		// Store without deal_v1_events table (before dealapi.Open creates it).
		dbPath := filepath.Join(t.TempDir(), "no-v1-table.db")
		p := cli.Profile{Name: "deal", Type: "sqlite"}
		p.Connection.Database = dbPath
		bareDB, _, err := cli.SqliteConnection(p)
		require.NoError(t, err)
		t.Cleanup(func() { assert.NoError(t, bareDB.Close()) })
		bareSession := &dealSession{db: bareDB}
		got, err := bareSession.v1MemorySteps(ctx, []string{"intent"})
		require.NoError(t, err)
		memoryCases = append(memoryCases, pv1MemoryCase{Name: "no_table_returns_nil", IsNil: got == nil})

		// Populated deal_v1_events across two deals (inserted out of deal_id/n order to pin ORDER BY deal_id, n).
		f := newPV1StoreFixture(t, "memory-steps", true)
		for _, row := range []struct {
			dealID string
			n      int64
			kind   string
			local  string
			digest string
		}{
			{pv1OtherDealID, 2, "act", `{"kind":"act","n":2}`, pv1Hex32("mem-b-2")},
			{pv1DealID, 2, "intent", `{"kind":"intent","n":2}`, pv1Hex32("mem-a-2")},
			{pv1DealID, 1, "open", `{"kind":"open","n":1}`, pv1Hex32("mem-a-1")},
			{pv1OtherDealID, 1, "intent", `{"kind":"intent","n":1}`, pv1Hex32("mem-b-1")},
			{pv1DealID, 3, "message", `{"kind":"message","n":3}`, pv1Hex32("mem-a-3")},
		} {
			_, err := f.session.db.ExecContext(ctx,
				`INSERT INTO deal_v1_events (deal_id, n, kind, local, record_digest, payload, record_type) VALUES (?,?,?,?,?,?,?)`,
				row.dealID, row.n, row.kind, row.local, row.digest, nil, "",
			)
			require.NoError(t, err)
		}
		for _, tc := range []struct {
			name  string
			kinds []string
		}{
			{"filter_intent_and_act_ordered", []string{"intent", "act"}},
			{"filter_empty_kinds", []string{}},
			{"filter_unmatched_kind", []string{"disclosure"}},
		} {
			steps, err := f.session.v1MemorySteps(ctx, tc.kinds)
			require.NoError(t, err)
			c := pv1MemoryCase{Name: tc.name, IsNil: steps == nil}
			if steps != nil {
				c.StepsJCS, c.SHA256 = pv1JCS(t, steps)
			}
			memoryCases = append(memoryCases, c)
		}
	}

	// 6. unsentOfferDeal (all 10 branches)
	var unsentOfferCases []pv1UnsentOfferCase
	{
		f := newPV1StoreFixture(t, "unsent-offer", true)
		db := f.session.db
		insertSent := func(digest, dealID, kind string) {
			_, err := db.ExecContext(ctx,
				`INSERT INTO deal_sent (record_digest, request_digest, deal_id, kind, payload, state) VALUES (?,?,?,?,?,?)`,
				digest, pv1Hex32("req:"+digest), dealID, kind, []byte(`{}`), "sent",
			)
			require.NoError(t, err)
		}
		insertVer := func(dealID, state string) {
			_, err := db.ExecContext(ctx,
				`INSERT INTO deal_versions (deal_id, version, own_log_id, counterparty_log_id, state) VALUES (?,?,?,?,?)`,
				dealID, "x-deal-v1", "deal/"+dealID, "", state,
			)
			require.NoError(t, err)
		}
		insertV1 := func(dealID, ownAg, peerAg string) {
			_, err := db.ExecContext(ctx,
				`INSERT INTO deal_v1 (deal_id, side, role, offer_digest, counterparty_key, counterparty_agreement, own_agreement_id, own_agreement_digest) VALUES (?,?,?,?,?,?,?,?)`,
				dealID, "buyer", "buyer", pv1Hex32("od:"+dealID), pv1PubHex(f.peerKey), peerAg, ownAg, "",
			)
			require.NoError(t, err)
		}

		checkUnsent := func(name, digest string) {
			id, err := f.session.unsentOfferDeal(ctx, digest)
			c := pv1UnsentOfferCase{Name: name, DealID: id}
			if err != nil {
				c.ErrorKind, c.Error, c.SafeError = pv1ErrInfo(err)
			}
			unsentOfferCases = append(unsentOfferCases, c)
		}

		// 1. Unknown digest.
		checkUnsent("unknown_digest", pv1Hex32("no-such-offer"))

		// 2. Non-propose kind in deal_sent.
		dNonProp := pv1Hex32("sent-agree")
		insertSent(dNonProp, "deal-0000000000000002", xdealv1.TypeAgree)
		insertVer("deal-0000000000000002", "offered")
		checkUnsent("non_propose_kind", dNonProp)

		// 3. Propose in deal_sent with no deal_versions row.
		dNoVer := pv1Hex32("sent-no-ver")
		insertSent(dNoVer, "deal-0000000000000003", xdealv1.TypePropose)
		checkUnsent("refuse_no_deal_versions_row", dNoVer)

		// 4. Offered with no deal_v1 row (LEFT JOIN yields empty own/theirs).
		dOfferedNoV1 := pv1Hex32("sent-offered-no-v1")
		insertSent(dOfferedNoV1, "deal-0000000000000004", xdealv1.TypePropose)
		insertVer("deal-0000000000000004", "offered")
		checkUnsent("offered_without_deal_v1_row", dOfferedNoV1)

		// 5. Offered with deal_v1 row and empty agreements.
		dOfferedV1 := pv1Hex32("sent-offered-v1")
		insertSent(dOfferedV1, "deal-0000000000000005", xdealv1.TypePropose)
		insertVer("deal-0000000000000005", "offered")
		insertV1("deal-0000000000000005", "", "")
		checkUnsent("offered_with_empty_agreements", dOfferedV1)

		// 6. Cancelled with empty agreements.
		dCancelled := pv1Hex32("sent-cancelled")
		insertSent(dCancelled, "deal-0000000000000006", xdealv1.TypePropose)
		insertVer("deal-0000000000000006", "cancelled")
		insertV1("deal-0000000000000006", "", "")
		checkUnsent("cancelled_with_empty_agreements", dCancelled)

		// 7. Agreed state.
		dAgreed := pv1Hex32("sent-agreed")
		insertSent(dAgreed, "deal-0000000000000007", xdealv1.TypePropose)
		insertVer("deal-0000000000000007", "agreed")
		checkUnsent("refuse_state_agreed", dAgreed)

		// 8. Declined state.
		dDeclined := pv1Hex32("sent-declined")
		insertSent(dDeclined, "deal-0000000000000008", xdealv1.TypePropose)
		insertVer("deal-0000000000000008", "declined")
		checkUnsent("refuse_state_declined", dDeclined)

		// 9. Offered state with own_agreement_id set.
		dOwnAg := pv1Hex32("sent-own-ag")
		insertSent(dOwnAg, "deal-0000000000000009", xdealv1.TypePropose)
		insertVer("deal-0000000000000009", "offered")
		insertV1("deal-0000000000000009", pv1Hex32("own-ag-id"), "")
		checkUnsent("refuse_own_agreement_present", dOwnAg)

		// 10. Offered state with counterparty_agreement set.
		dPeerAg := pv1Hex32("sent-peer-ag")
		insertSent(dPeerAg, "deal-000000000000000a", xdealv1.TypePropose)
		insertVer("deal-000000000000000a", "offered")
		insertV1("deal-000000000000000a", "", pv1Hex32("peer-ag-id"))
		checkUnsent("refuse_counterparty_agreement_present", dPeerAg)
	}

	// 7. markDealUnsent & v1UnsentDeals
	var unsentDealsRows []pv1UnsentDealsCase
	{
		f := newPV1StoreFixture(t, "unsent-deals", true)
		s := f.session

		// Before deal_unsent table exists -> nil, nil.
		before, err := s.v1UnsentDeals(ctx)
		require.NoError(t, err)
		unsentDealsRows = append(unsentDealsRows, pv1UnsentDealsCase{
			Name: "before_table_created", IsNil: before == nil, Count: len(before),
		})

		// Seed mixed deal_versions states and mark four deals unsent (including duplicate mark).
		for _, row := range []struct {
			id, state string
		}{
			{"deal-aaaa000000000001", "cancelled"},
			{"deal-aaaa000000000002", "offered"},
			{"deal-aaaa000000000003", "agreed"},
			{"deal-aaaa000000000005", "cancelled"}, // not marked unsent
		} {
			_, err := s.db.ExecContext(ctx,
				`INSERT INTO deal_versions (deal_id, version, own_log_id, counterparty_log_id, state) VALUES (?,?,?,?,?)`,
				row.id, "x-deal-v1", "deal/"+row.id, "", row.state,
			)
			require.NoError(t, err)
		}
		require.NoError(t, s.markDealUnsent(ctx, "deal-aaaa000000000001"))
		require.NoError(t, s.markDealUnsent(ctx, "deal-aaaa000000000001")) // idempotent repeat
		require.NoError(t, s.markDealUnsent(ctx, "deal-aaaa000000000002"))
		require.NoError(t, s.markDealUnsent(ctx, "deal-aaaa000000000003"))
		require.NoError(t, s.markDealUnsent(ctx, "deal-aaaa000000000004")) // no deal_versions row

		after, err := s.v1UnsentDeals(ctx)
		require.NoError(t, err)
		mapJCS, _ := pv1JCS(t, after)
		unsentDealsRows = append(unsentDealsRows, pv1UnsentDealsCase{
			Name: "only_marked_cancelled_deals_counted", IsNil: after == nil, MapJCS: mapJCS, Count: len(after),
		})
	}

	suite := pv1StoreOpsSuite{
		Target:          "deal/go/internal/deal/deal_v1_events.go (store operations)",
		StepBuilds:      stepBuildCases,
		RoundTrip:       roundTrip,
		ReadErrors:      readErrors,
		UseV1NoteCases:  useNoteCases,
		OpenV1Refusals:  openV1Refusals,
		MemorySteps:     memoryCases,
		UnsentOffers:    unsentOfferCases,
		UnsentDealsRows: unsentDealsRows,
	}
	pv1Compare(t, "store_ops.json", pv1Marshal(t, suite))
}

// --- Seeded crypto/rand suite: v1Record Nonce bytes ---

type pv1RecordNonceCase struct {
	Name         string `json:"name"`
	RecordType   string `json:"record_type"`
	Nonce        string `json:"nonce"`
	BlockJCS     string `json:"block_jcs"`
	BodyJCS      string `json:"body_jcs"`
	CombinedHash string `json:"combined_jcs_sha256"`
}

type pv1RecordNonceSuite struct {
	Target string               `json:"target"`
	Seed   uint64               `json:"cryptotest_seed"`
	Cases  []pv1RecordNonceCase `json:"cases"`
}

func TestPinnedV1EventsRecordNonces(t *testing.T) {
	const seed uint64 = 405401
	cryptotest.SetGlobalRandom(t, seed)

	dkey := dealprofile.DealKey(pv1Secret32("v1record"), pv1DealID)
	s := &dealSession{dkey: dkey, secret: pv1Secret32("v1record")}
	sellerKeyHex := pv1PubHex(pv1Ed25519Key("seller"))

	t0 := pv1BaseTime
	t1 := t0.Add(time.Minute)
	t2 := t0.Add(2 * time.Minute)
	t3 := t0.Add(3 * time.Minute)

	openEv := pv1FixEvent(pv1DealID, nil, t0, pv1BuyerOpenEvent())
	openRaw, err := json.Marshal(openEv)
	require.NoError(t, err)
	openSealed := sealedEvent{
		CapsuleID: v1EventID(pv1DealID, 1),
		Digest:    digestBytesHex(openRaw),
		Sequence:  1,
		Event:     openEv,
	}
	intentOpenEv := pv1FixEvent(pv1DealID, []sealedEvent{openSealed}, t1, dealEvent{
		Kind:   "intent",
		Intent: &openEv.Open.Intent,
		Seller: &dealSeller{Key: pv1StringPtr(sellerKeyHex), Name: "Example Seller", Domain: "seller.example"},
	})
	intentOpenEv.Journey = ""
	intentSealed := sealedEvent{
		CapsuleID: v1EventID(pv1DealID, 2),
		Digest:    pv1Hex32("opening-intent-digest"),
		Sequence:  2,
		Event:     intentOpenEv,
	}
	baseEvents := []sealedEvent{openSealed, intentSealed}

	snapEv := pv1FixEvent(pv1DealID, baseEvents, t2, dealEvent{
		Kind: "snapshot",
		Snapshot: &dealSnapshot{
			Action:      "pay",
			AmountMinor: pv1Int64Ptr(4500),
			PaymentRef:  pv1Hex32("ln-payment-hash"),
			Terms:       &dealTerms{Item: "example lamp", PriceMinor: pv1Int64Ptr(4500), Currency: "USD"},
			Recourse:    &dealRecourse{Rail: "card", Refundable: pv1BoolPtr(true)},
		},
	})
	snapSealed := sealedEvent{
		CapsuleID: v1EventID(pv1DealID, 3),
		Digest:    pv1Hex32("snap-3-digest"),
		Sequence:  3,
		Event:     snapEv,
	}
	eventsWithSnap := append(slices.Clone(baseEvents), snapSealed)

	verdictEv := pv1FixEvent(pv1DealID, eventsWithSnap, t3, dealEvent{
		Kind: "check",
		Check: &dealCheckResult{
			Action:      "pay",
			Snapshot:    snapSealed.CapsuleID,
			Verdict:     "pause",
			Differences: []dealDifference{{Question: "safety", Rule: "rules_escalate"}},
			Unverified:  []string{},
			Notes:       []string{},
			Card:        "Pay $45 to Example Seller?",
			Options:     []dealOption{{ID: "hold", Label: "Hold"}, {ID: "proceed", Label: "Pay $45"}},
			Remote:      dealRemoteResult{Status: "not_configured"},
			Rules: &dealRules{
				Status:           "evaluated",
				RulesetID:        "example-pack",
				DefinitionDigest: pv1Hex32("pack-def"),
				CheckerSHA256:    pv1Hex32("checker-bin"),
				Verdict:          "escalate",
				History:          &dealRulesHistory{Days: 30, Acts: 0, Complete: true},
				ReceivedHistory: &xdealv1.ReceivedHistoryDigests{
					HistorySHA256: []string{pv1Hex32("hist-doc-1")},
					InputSHA256:   pv1Hex32("hist-input"),
					AloneDeny:     true,
				},
				InputID: pv1Hex32("rules-input-rec"),
			},
		},
	})

	sOpen := pv1FixEvent(pv1DealID, nil, t0, pv1SellerOpenEvent())
	sOpenRaw, err := json.Marshal(sOpen)
	require.NoError(t, err)
	sOpenSealed := sealedEvent{
		CapsuleID: v1EventID(pv1DealID, 1),
		Digest:    digestBytesHex(sOpenRaw),
		Sequence:  1,
		Event:     sOpen,
	}
	sIntent := pv1FixEvent(pv1DealID, []sealedEvent{sOpenSealed}, t1, dealEvent{
		Kind:   "intent",
		Intent: &sOpen.Open.Intent,
	})
	sIntent.Journey = ""
	sIntentSealed := sealedEvent{
		CapsuleID: v1EventID(pv1DealID, 2),
		Digest:    pv1Hex32("seller-intent-digest"),
		Sequence:  2,
		Event:     sIntent,
	}
	prevOrd := []string{"condition"}
	newOrd := []string{"condition", "authenticity"}
	sProp := pv1FixEvent(pv1DealID, []sealedEvent{sOpenSealed, sIntentSealed}, t2, dealEvent{
		Kind: "intent",
		Intent: &dealIntent{
			Verbatim:               "allow share_contact and also state authenticity",
			PartyRole:              dealRoleSeller,
			Allowed:                []string{"offer", "commit", "share_contact"},
			OrderedRepresentations: &newOrd,
		},
	})
	sPropSealed := sealedEvent{
		CapsuleID: v1EventID(pv1DealID, 3),
		Digest:    pv1Hex32("seller-prop-digest"),
		Sequence:  3,
		Event:     sProp,
	}
	sellerEvents := []sealedEvent{sOpenSealed, sIntentSealed, sPropSealed}
	appEv := pv1FixEvent(pv1DealID, sellerEvents, t3, dealEvent{
		Kind: "approval",
		Approval: &dealApproval{
			Check:    sPropSealed.CapsuleID,
			Choice:   "confirm_limits",
			Approver: "user",
			Said:     "yes, update the limits",
			Proceed:  true,
			Limits: &dealLimits{
				Previous: dealLimitSet{
					Allowed:                []string{"offer", "commit"},
					OrderedRepresentations: &prevOrd,
				},
				New: dealLimitSet{
					Allowed:                []string{"offer", "commit", "share_contact"},
					OrderedRepresentations: &newOrd,
				},
			},
		},
	})

	capture := func(name string, events []sealedEvent, ev dealEvent) pv1RecordNonceCase {
		rec, recErr := s.v1Record(events, ev)
		require.NoError(t, recErr, name)
		blockJCS, _ := pv1JCS(t, rec.Block)
		bodyJCS, _ := pv1JCS(t, rec.Body)
		_, sum := pv1JCS(t, struct {
			RecordType string          `json:"record_type"`
			Nonce      string          `json:"nonce"`
			Block      json.RawMessage `json:"block"`
			Body       json.RawMessage `json:"body"`
		}{
			RecordType: rec.RecordType,
			Nonce:      rec.Nonce,
			Block:      json.RawMessage(blockJCS),
			Body:       json.RawMessage(bodyJCS),
		})
		return pv1RecordNonceCase{
			Name:         name,
			RecordType:   rec.RecordType,
			Nonce:        rec.Nonce,
			BlockJCS:     blockJCS,
			BodyJCS:      bodyJCS,
			CombinedHash: sum,
		}
	}

	cases := []pv1RecordNonceCase{
		capture("check_with_payment_ref", baseEvents, snapEv),
		capture("verdict_with_received_history_and_rules_input", eventsWithSnap, verdictEv),
		capture("approval_confirm_limits_strips_ordered_representations", sellerEvents, appEv),
		capture("intent_no_nonce", []sealedEvent{openSealed}, intentOpenEv),
	}

	suite := pv1RecordNonceSuite{
		Target: "deal/go/internal/deal.(*dealSession).v1Record (seeded Nonce bytes)",
		Seed:   seed,
		Cases:  cases,
	}
	pv1Compare(t, "v1_record_nonces.json", pv1Marshal(t, suite))
}

// --- Seeded crypto/rand suite: openV1 success paths & useV1Note("intent") ---

type pv1OpenV1SuccessCase struct {
	Name                string `json:"name"`
	Seed                uint64 `json:"cryptotest_seed"`
	DealID              string `json:"deal_id"`
	Opened              *bool  `json:"opened,omitempty"`
	EventsJCS           string `json:"events_jcs,omitempty"`
	EventsSHA256        string `json:"events_jcs_sha256,omitempty"`
	StoredEventsJCS     string `json:"stored_events_jcs,omitempty"`
	LiveEventsJCS       string `json:"live_events_jcs,omitempty"`
	JournalJCS          string `json:"journal_records_jcs,omitempty"`
	JournalSHA256       string `json:"journal_records_sha256,omitempty"`
	SecondCallOpened    *bool  `json:"second_call_opened,omitempty"`
	SecondCallEventsJCS string `json:"second_call_events_jcs,omitempty"`
	ErrorKind           string `json:"error_kind,omitempty"`
	Error               string `json:"error,omitempty"`
	SafeError           string `json:"safe_error,omitempty"`
}

type pv1OpenV1Suite struct {
	Target string                 `json:"target"`
	Cases  []pv1OpenV1SuccessCase `json:"cases"`
}

func TestPinnedV1EventsOpenV1(t *testing.T) {
	ctx := t.Context()

	buyerTermsWithHandover := dealprofile.Terms{
		Item:         "example lamp",
		Quantity:     pv1Int64Ptr(2),
		PriceMinor:   pv1Int64Ptr(4500),
		DepositMinor: pv1Int64Ptr(500),
		Currency:     "USD",
		When:         "2026-11-05",
		Place:        "Example Depot",
		Handover:     "shipped",
		Conditions:   map[string]string{"warranty": "30d"},
	}
	buyerOpening := []byte(`{"type":"purchase","channel":"web","who":{"name":"Example Seller","domain":"seller.example"},"recourse":{"rail":"card","refundable":true}}`)
	buyerOpeningNoDomain := []byte(`{"type":"purchase","channel":"web","who":{"name":"Corner Shop"},"recourse":{"rail":"card","refundable":true}}`)
	buyerIntent := []byte(`{"verbatim":"buy the example lamp for at most 50 USD","max_total_minor":5000,"allowed":["pay"]}`)

	sellerOpening := []byte(`{"type":"purchase","channel":"web","who":{"name":"Example Buyer","domain":"buyer.example"},"recourse":{"rail":"card","refundable":true}}`)
	sellerIntent := []byte(`{"verbatim":"sell the example lamp for at least 40 USD","min_total_minor":4000,"allowed":["offer","commit"]}`)

	var cases []pv1OpenV1SuccessCase

	recordSuccess := func(name string, seed uint64, s *dealSession, dealID string, opened *bool, evs []sealedEvent, secondOpened *bool, secondEvs []sealedEvent) {
		stored, err := s.v1StoredEvents(ctx, dealID)
		require.NoError(t, err, name)
		live, err := s.v1Events(ctx, dealID)
		require.NoError(t, err, name)
		journal, err := s.store.DealJournal(ctx, dealID)
		require.NoError(t, err, name)

		evsJCS, evsSum := pv1JCS(t, summarizeSealedEvents(evs))
		storedJCS, _ := pv1JCS(t, summarizeSealedEvents(stored))
		liveJCS, _ := pv1JCS(t, summarizeSealedEvents(live))
		journalJCS, journalSum := pv1JCS(t, journal)

		c := pv1OpenV1SuccessCase{
			Name:            name,
			Seed:            seed,
			DealID:          dealID,
			Opened:          opened,
			EventsJCS:       evsJCS,
			EventsSHA256:    evsSum,
			StoredEventsJCS: storedJCS,
			LiveEventsJCS:   liveJCS,
			JournalJCS:      journalJCS,
			JournalSHA256:   journalSum,
		}
		if secondOpened != nil {
			c.SecondCallOpened = secondOpened
			c.SecondCallEventsJCS, _ = pv1JCS(t, summarizeSealedEvents(secondEvs))
		}
		cases = append(cases, c)
	}

	recordRefusal := func(name string, seed uint64, dealID string, err error) {
		require.Error(t, err, name)
		k, txt, safe := pv1ErrInfo(err)
		cases = append(cases, pv1OpenV1SuccessCase{
			Name:      name,
			Seed:      seed,
			DealID:    dealID,
			ErrorKind: k,
			Error:     txt,
			SafeError: safe,
		})
	}

	// 1. Buyer own offer with non-empty Handover ("shipped"), To: Some(peerKey), default materiality ("none").
	// Covers: buyer Handover reset, default Materiality Ref(), v1OpeningSeller(own, To: Some), opening digest -> step 2 Prev.
	{
		const seed uint64 = 405411
		f := newPV1StoreFixture(t, "openv1-buyer-default", true)
		offer := f.offerDeal(xdealv1.RoleBuyer, xdealv1.Some(pv1PubHex(f.peerKey)), buyerTermsWithHandover, "offer-openv1-buyer-default")
		s := f.session
		s.dkey = dealprofile.DealKey(s.secret, offer.DealID)

		cryptotest.SetGlobalRandom(t, seed)
		evs, err := s.openV1(ctx, offer.DealID, buyerIntent, buyerOpening)
		require.NoError(t, err)
		require.Len(t, evs, 2)
		recordSuccess("openV1_buyer_clears_handover_default_materiality", seed, s, offer.DealID, nil, evs, nil, nil)
	}

	// 2. Buyer own offer with To: null, Handover: "in_person", pinned built-in materiality ("builtin:neutral").
	// Covers: dealcheck.PinnedMateriality non-nil predicate Ref(), v1OpeningSeller(own, To: null) -> Seller.Key == nil, no domain.
	{
		const seed uint64 = 405412
		f := newPV1StoreFixture(t, "openv1-buyer-pinned-mat", true)
		terms := buyerTermsWithHandover
		terms.Handover = "in_person"
		offer := f.offerDeal(xdealv1.RoleBuyer, xdealv1.NullOf[string](), terms, "offer-openv1-buyer-pinned-mat")
		s := f.session
		s.dkey = dealprofile.DealKey(s.secret, offer.DealID)
		require.NoError(t, dealcheck.PinMateriality(&s.p, "builtin:neutral"))

		cryptotest.SetGlobalRandom(t, seed)
		evs, err := s.openV1(ctx, offer.DealID, buyerIntent, buyerOpeningNoDomain)
		require.NoError(t, err)
		require.Len(t, evs, 2)
		recordSuccess("openV1_buyer_pinned_materiality_null_to", seed, s, offer.DealID, nil, evs, nil, nil)
	}

	// 3. Buyer received offer from seller (Own == false, Handover == "shipped").
	// Covers: v1OpeningSeller(received offer) -> Seller.Key == offer.Signer, buyer Handover reset.
	{
		const seed uint64 = 405413
		sellerKey := pv1Ed25519Key("openv1-seller-signing")
		sellerCP := pv1Ed25519Key("openv1-seller-checkpoint")
		buyerKey := pv1Ed25519Key("openv1-buyer-signing")
		buyerCP := pv1Ed25519Key("openv1-buyer-checkpoint")

		sellerFix := newPV1StoreFixtureWithKeys(t, "openv1-received-seller", true, sellerKey, sellerCP, buyerKey)
		buyerFix := newPV1StoreFixtureWithKeys(t, "openv1-received-buyer", true, buyerKey, buyerCP, sellerKey)

		offer := sellerFix.offerDeal(xdealv1.RoleSeller, xdealv1.Some(pv1PubHex(buyerKey)), buyerTermsWithHandover, "offer-openv1-from-seller")
		sent, err := xdealv1.VerifySent(offer.Pair, nil)
		require.NoError(t, err)
		require.NoError(t, buyerFix.session.store.NoteReceived(ctx, dealapi.Received{Sent: &sent, Pair: offer.Pair}))

		s := buyerFix.session
		s.dkey = dealprofile.DealKey(s.secret, offer.DealID)

		cryptotest.SetGlobalRandom(t, seed)
		evs, err := s.openV1(ctx, offer.DealID, buyerIntent, buyerOpening)
		require.NoError(t, err)
		require.Len(t, evs, 2)
		recordSuccess("openV1_buyer_received_offer_uses_signer_key", seed, s, offer.DealID, nil, evs, nil, nil)
	}

	// 4. Seller own offer with non-empty Handover ("shipped").
	// Covers: Handover preserved when role == seller, normalizeOpen sets OrderedRepresentations = [], Seller == nil.
	{
		const seed uint64 = 405414
		f := newPV1StoreFixture(t, "openv1-seller-handover", true)
		offer := f.offerDeal(xdealv1.RoleSeller, xdealv1.Some(pv1PubHex(f.peerKey)), buyerTermsWithHandover, "offer-openv1-seller")
		s := f.session
		s.dkey = dealprofile.DealKey(s.secret, offer.DealID)

		cryptotest.SetGlobalRandom(t, seed)
		evs, err := s.openV1(ctx, offer.DealID, sellerIntent, sellerOpening)
		require.NoError(t, err)
		require.Len(t, evs, 2)
		recordSuccess("openV1_seller_preserves_handover_nil_seller", seed, s, offer.DealID, nil, evs, nil, nil)
	}

	// 5. Real useV1Note with kind == "intent" opening an empty v1 deal, then a follow-up useV1Note read.
	{
		const seed uint64 = 405415
		f := newPV1StoreFixture(t, "use-v1-note-open", true)
		offer := f.offerDeal(xdealv1.RoleBuyer, xdealv1.Some(pv1PubHex(f.peerKey)), buyerTermsWithHandover, "offer-use-v1-note-open")
		s := f.session
		s.dkey = nil
		s.v1 = false

		cryptotest.SetGlobalRandom(t, seed)
		evs, opened, err := s.useV1Note(ctx, offer.DealID, "intent", buyerIntent, buyerOpening)
		require.NoError(t, err)
		require.True(t, opened)
		require.Len(t, evs, 2)

		evs2, opened2, err := s.useV1Note(ctx, offer.DealID, "message", nil, nil)
		require.NoError(t, err)
		require.False(t, opened2)
		require.Len(t, evs2, 2)

		recordSuccess("useV1Note_intent_opens_deal_and_subsequent_read", seed, s, offer.DealID, pv1BoolPtr(opened), evs, pv1BoolPtr(opened2), evs2)
	}

	// 6. Refusal: corrupt offer record in deal_sent (valid agree record stored under kind = propose).
	{
		const seed uint64 = 405416
		f := newPV1StoreFixture(t, "openv1-corrupt-offer", true)
		offer := f.offerBuyerDeal("offer-openv1-corrupt")
		cancel, err := f.session.store.CancelOffer(ctx, offer.Digest, "cancel-for-corrupt-payload")
		require.NoError(t, err)

		var cancelPayload []byte
		require.NoError(t, f.session.db.QueryRowContext(ctx,
			`SELECT payload FROM deal_sent WHERE record_digest=?`, cancel.Digest,
		).Scan(&cancelPayload))
		_, err = f.session.db.ExecContext(ctx,
			`UPDATE deal_sent SET payload=? WHERE record_digest=? AND kind=?`,
			cancelPayload, offer.Digest, xdealv1.TypePropose,
		)
		require.NoError(t, err)

		cryptotest.SetGlobalRandom(t, seed)
		_, openErr := f.session.openV1(ctx, offer.DealID, buyerIntent, buyerOpening)
		recordRefusal("openV1_refuse_corrupt_offer", seed, offer.DealID, openErr)
	}

	// 7. Refusal: profile materiality predicate set without pinned digest.
	{
		const seed uint64 = 405417
		f := newPV1StoreFixture(t, "openv1-unpinned-mat", true)
		offer := f.offerBuyerDeal("offer-openv1-unpinned-mat")
		f.session.p.Materiality.Predicate = "builtin:neutral"
		f.session.p.Materiality.Digest = ""

		cryptotest.SetGlobalRandom(t, seed)
		_, openErr := f.session.openV1(ctx, offer.DealID, buyerIntent, buyerOpening)
		recordRefusal("openV1_refuse_unpinned_materiality", seed, offer.DealID, openErr)
	}

	// 8. Refusal: intent.asked bank_account carries a fingerprint instead of the account number (notedAccounts).
	{
		const seed uint64 = 405418
		f := newPV1StoreFixture(t, "openv1-noted-accounts", true)
		offer := f.offerBuyerDeal("offer-openv1-noted-accounts")
		fp := "ending 0000 sha256-" + strings.Repeat("0", 64)
		badAskedIntent := []byte(`{"verbatim":"buy the example lamp","allowed":["pay"],"asked":{"conditions":{"bank_account":"` + fp + `"}}}`)

		cryptotest.SetGlobalRandom(t, seed)
		_, openErr := f.session.openV1(ctx, offer.DealID, badAskedIntent, buyerOpening)
		recordRefusal("openV1_refuse_noted_accounts_fingerprint", seed, offer.DealID, openErr)
	}

	// 9. Refusal: normalizeOpen refuses buyer intent with ordered_representations.
	{
		const seed uint64 = 405419
		f := newPV1StoreFixture(t, "openv1-normalize-refuse", true)
		offer := f.offerBuyerDeal("offer-openv1-normalize-refuse")
		badOrderedIntent := []byte(`{"verbatim":"buy the example lamp","allowed":["pay"],"ordered_representations":["condition"]}`)

		cryptotest.SetGlobalRandom(t, seed)
		_, openErr := f.session.openV1(ctx, offer.DealID, badOrderedIntent, buyerOpening)
		recordRefusal("openV1_refuse_buyer_ordered_representations", seed, offer.DealID, openErr)
	}

	suite := pv1OpenV1Suite{
		Target: "deal/go/internal/deal.(*dealSession).openV1 and useV1Note (seeded success & remaining refusals)",
		Cases:  cases,
	}
	pv1Compare(t, "open_v1.json", pv1Marshal(t, suite))
}
