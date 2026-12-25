// SPDX-License-Identifier: Apache-2.0

package standardhistoryhost

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/agent-action-capsule/go/evidencerequest"
	store "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/internal/plugin/standardhistory"
)

// The host's side of the neutral Standard History seams (standard_history_host.go):
// a derivation registered through Config.CardDerivations serves the host's own
// card bytes; the staple checker refuses
// what the store's built-in check refused and accepts what it accepted; the
// verify-side checker answers by SH §6; and a handed bundle is recounted.

var hostPolicy = standardhistory.Policy{Digest: strings.Repeat("ab", 32), Window: standardhistory.Window{Months: 3}}

// hostDeals is the host's deal entries over a record log, one per "deal_terms"
// record, as the store's own tests read them.
func hostDeals(records []Record) []standardhistory.Deal {
	deals := []standardhistory.Deal{}
	for _, r := range records {
		if r.Header.RecordType != "deal_terms" {
			continue
		}
		var d standardhistory.Deal
		if err := json.Unmarshal(r.Header.Statement, &d); err != nil {
			panic(err)
		}
		d.Deal, d.AgreedAt = r.RecordID, r.Header.CommittedAt
		deals = append(deals, d)
	}
	return deals
}

func openHostBook(t *testing.T, cfg func(*Config)) (*Book, ResponderKeys) {
	t.Helper()
	ctx := context.Background()
	dir := t.TempDir()
	key := func(b byte) ed25519.PrivateKey {
		seed := make([]byte, ed25519.SeedSize)
		for i := range seed {
			seed[i] = b + byte(i)
		}
		return ed25519.NewKeyFromSeed(seed)
	}
	recordKey, checkpointKey := key(9), key(109)
	store, err := OpenFileStore(filepath.Join(dir, "records"))
	require.NoError(t, err)
	substrate, err := OpenCLL(filepath.Join(dir, "cll.jsonl"), "book-sh-log", checkpointKey)
	require.NoError(t, err)
	signer, err := NewEd25519Signer(recordKey)
	require.NoError(t, err)
	originals, err := OpenOriginalsFile(ctx, filepath.Join(dir, "originals.jsonl"), "book-sh", signer.PublicKey())
	require.NoError(t, err)
	now := time.Date(2026, 10, 27, 12, 0, 0, 0, time.UTC)
	c := Config{BookID: "book-sh", Operator: "book-sh-operator", Store: store, Substrate: substrate, Originals: originals, Signer: signer,
		Now: func() time.Time { now = now.Add(time.Second); return now }}
	cfg(&c)
	book, err := Open(ctx, c)
	require.NoError(t, err)
	t.Cleanup(func() { _ = book.Release() })
	for _, statement := range []string{
		`{"role":"provided","amount":{"value":"2500","assetCode":"USD","assetScale":2},"outcome":"held","happened":"stamped_by_both","disputes":[]}`,
		`{"role":"bought","amount":{"value":"999","assetCode":"USD","assetScale":2},"outcome":"undecided","happened":"receipt_only","disputes":[{"side":"raised","outcome":"open","forum":"rail"}]}`,
	} {
		_, err := book.Append(ctx, Entry{RecordType: "deal_terms", EpistemicType: ProducerClaim, CounterpartyRef: "carol", Statement: json.RawMessage(statement)})
		require.NoError(t, err)
	}
	return book, ResponderKeys{Signer: KeyID(signer), Checkpoint: hex.EncodeToString(checkpointKey.Public().(ed25519.PublicKey))}
}

func hostSource() StandardHistorySource {
	return StandardHistorySource{HolderKind: "person", Inputs: func(_ context.Context, in store.DeriveInput) (standardhistory.Policy, []standardhistory.Deal, error) {
		return hostPolicy, hostDeals(in.Records), nil
	}}
}

func askHostBook(t *testing.T, book *Book, derivation string) Reply {
	t.Helper()
	cp, err := book.Checkpoint(context.Background())
	require.NoError(t, err)
	return askHostBookAt(t, book, derivation, cp)
}

// askHostBookAt asks for the card pinned at the checkpoint cp.
func askHostBookAt(t *testing.T, book *Book, derivation string, cp Checkpoint) Reply {
	t.Helper()
	octets, err := EncodeRequest(EvidenceRequest{Profile: ProfileID, Subject: Subject{Kind: SubjectFullHistory}, Derivation: derivation, Coverage: Coverage{ExpectedPin: anchorOf(cp)}}, MediaTypeJSON)
	require.NoError(t, err)
	policy := DefaultSharePolicy()
	policy.HistorySegments = "counterparties"
	reply, _, err := book.Respond(context.Background(), Message{Octets: octets, MediaType: MediaTypeJSON}, RespondOptions{AuthenticatedRequester: "carol", Policy: policy})
	require.NoError(t, err)
	return reply
}

// anchorOf is the SHA-256 of the checkpoint's signed statement, the pin a
// request names.
func anchorOf(cp Checkpoint) string {
	sum := sha256.Sum256(cp.Statement)
	return hex.EncodeToString(sum[:])
}

func TestRegisteredDerivationServesTheHostCardBytes(t *testing.T) {
	derivations, err := hostSource().CardDerivations()
	require.NoError(t, err)
	registered, _ := openHostBook(t, func(c *Config) { c.CardDerivations = derivations })
	ctx := context.Background()
	cp, err := registered.Checkpoint(ctx)
	require.NoError(t, err)
	got := askHostBookAt(t, registered, DerivationStandardHistory, cp)
	require.NotNil(t, got.Envelope)

	// The registered derivation serves the very octets DeriveStandardHistory
	// makes of the same anchor and the same records.
	records, err := registered.Query(ctx, Filter{})
	require.NoError(t, err)
	asOf := standardhistory.AsOf{Anchor: anchorOf(cp), AnchorTime: evidencerequest.ProfileTime(cp.IssuedAt), FirstCheckpointTime: evidencerequest.ProfileTime(cp.IssuedAt)}
	want, err := DeriveStandardHistory("person", asOf, hostPolicy, hostDeals(records[:cp.Entries]))
	require.NoError(t, err)
	assert.Equal(t, string(want), string(got.Envelope.Artifact))

	// The card it serves is a standard card, checked under the company package.
	properties, err := standardhistory.Check(got.Envelope.Artifact, &hostPolicy, nil, nil)
	require.NoError(t, err)
	assert.True(t, standardhistory.IsStandard(properties), "%v", properties)
}

func TestCardDerivationsRefuseAnUnusableSource(t *testing.T) {
	_, err := StandardHistorySource{HolderKind: "robot", Inputs: hostSource().Inputs}.CardDerivations()
	assert.ErrorIs(t, err, ErrInvalid)
	_, err = StandardHistorySource{HolderKind: "person"}.CardDerivations()
	assert.ErrorIs(t, err, ErrInvalid)
}

// The vectors' standard cards are the JCS octets of the card DeriveStandardHistory
// makes of the same inputs: the host's encoding is pinned by the vectors, not by
// another implementation.
func TestDeriveStandardHistoryMakesTheVectorCardsByteForByte(t *testing.T) {
	var corpus struct {
		Cases []struct {
			ID     string `json:"id"`
			Inputs struct {
				Card   json.RawMessage         `json:"card"`
				Policy *standardhistory.Policy `json:"policy"`
				AsOf   *standardhistory.AsOf   `json:"as_of"`
				Deals  []standardhistory.Deal  `json:"deals"`
			} `json:"inputs"`
			Expected struct {
				Standard bool `json:"standard"`
			} `json:"expected"`
		} `json:"cases"`
	}
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "standard-history-v0", "vectors.json"))
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(data, &corpus))
	compared := 0
	for _, c := range corpus.Cases {
		// A case with no deals states a card its counts are not recomputed from.
		if !c.Expected.Standard || c.Inputs.Policy == nil || c.Inputs.AsOf == nil || c.Inputs.Deals == nil {
			continue
		}
		var held struct {
			HolderKind string `json:"holder_kind"`
		}
		require.NoError(t, json.Unmarshal(c.Inputs.Card, &held))
		got, err := DeriveStandardHistory(held.HolderKind, *c.Inputs.AsOf, *c.Inputs.Policy, c.Inputs.Deals)
		require.NoError(t, err)
		decoded, err := evidencerequest.DecodeJSON(c.Inputs.Card)
		require.NoError(t, err)
		want, err := evidencerequest.EncodeJCS(decoded)
		require.NoError(t, err)
		assert.Equal(t, string(want), string(got), c.ID)
		compared++
	}
	assert.Positive(t, compared)
	_, err = DeriveStandardHistory("robot", standardhistory.AsOf{}, standardhistory.Policy{}, nil)
	assert.ErrorIs(t, err, ErrInvalid)
}

type stapleVector struct {
	Name        string `json:"name"`
	Holder      string `json:"holder"`
	Request     string `json:"request"`
	Reply       string `json:"reply"`
	Pass        bool   `json:"pass"`
	Nonce       string `json:"nonce"`
	Anchor      string `json:"anchor"`
	MembersOnly bool   `json:"members_only"`
}

func readStapleVectors(t *testing.T, name string) []stapleVector {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "staple", name))
	require.NoError(t, err)
	var vs []stapleVector
	require.NoError(t, json.Unmarshal(data, &vs))
	return vs
}

// Every shared /1 and /3 staple vector gets the verdict it had under the
// store's built-in check, and a refused card says which property failed.
func TestCheckStapleKeepsTheSharedVectorVerdicts(t *testing.T) {
	refusedWithRows := 0
	for _, file := range []string{"staples.json", "staple-3.json"} {
		for _, v := range readStapleVectors(t, file) {
			s := Staple{Request: Message{Octets: []byte(v.Request), MediaType: MediaTypeJSON},
				Reply: Reply{Message: Message{Octets: []byte(v.Reply), MediaType: MediaTypeJSON}}}
			got, err := CheckStaple(s, v.Holder)
			assert.Equal(t, v.Pass, err == nil, "%s: %v", v.Name, err)
			if err == nil {
				assert.Equal(t, v.Nonce, got.Nonce, v.Name)
				assert.Equal(t, v.Anchor, got.Anchor, v.Name)
				continue
			}
			var refused *store.CardCheckError
			if errors.As(err, &refused) {
				assert.ErrorIs(t, err, ErrInvalid, v.Name)
				assert.NotEmpty(t, refused.Properties, v.Name)
				refusedWithRows++
			}
		}
	}
	assert.GreaterOrEqual(t, refusedWithRows, 3, "malformed /1 and /3 cards are refused by the checker, with its rows")
}

func TestStapleCardCheckerStates(t *testing.T) {
	var card []byte
	for _, v := range readStapleVectors(t, "staples.json") {
		if v.Name == "standard_history/1" {
			reply, err := ParseReply(Message{Octets: []byte(v.Reply), MediaType: MediaTypeJSON})
			require.NoError(t, err)
			card = reply.Envelope.Artifact
		}
	}
	require.NotEmpty(t, card)

	verdict, err := StapleCardChecker(DerivationStandardHistory, card)
	require.NoError(t, err)
	assert.Equal(t, store.CardAccept, verdict.State)

	// Another token is a card this checker does not know: not checked, never accepted.
	verdict, err = StapleCardChecker("standard_history/2", card)
	require.NoError(t, err)
	assert.Equal(t, store.CardNotChecked, verdict.State)

	// A card that is not JSON fails its form.
	verdict, err = StapleCardChecker(DerivationStandardHistory, []byte("not json"))
	require.NoError(t, err)
	assert.Equal(t, store.CardRefuse, verdict.State)
	assert.NotEmpty(t, verdict.Properties)

	// No checker never succeeds (the store's CheckStapleWith).
	for _, v := range readStapleVectors(t, "staples.json") {
		if v.Name == "standard_history/1" {
			_, err := store.CheckStapleWith(Staple{Request: Message{Octets: []byte(v.Request), MediaType: MediaTypeJSON},
				Reply: Reply{Message: Message{Octets: []byte(v.Reply), MediaType: MediaTypeJSON}}}, v.Holder, nil)
			assert.ErrorIs(t, err, store.ErrNoCardChecker)
			_, err = store.CheckStapleWith(Staple{Request: Message{Octets: []byte(v.Request), MediaType: MediaTypeJSON},
				Reply: Reply{Message: Message{Octets: []byte(v.Reply), MediaType: MediaTypeJSON}}}, v.Holder, func(string, []byte) (store.CardVerdict, error) {
				return store.CardVerdict{State: store.CardNotChecked}, nil
			})
			assert.ErrorIs(t, err, store.ErrCardNotChecked)
		}
	}
}

// The checker `verify history` asks of the book plugin answers by SH §6 on
// every card of the shared vectors: accept exactly when IsStandard.
func TestCardCheckerAnswersBySHSection6(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "standard-history-v0", "vectors.json"))
	require.NoError(t, err)
	var corpus struct {
		Cases []struct {
			ID     string `json:"id"`
			Inputs struct {
				Card json.RawMessage `json:"card"`
			} `json:"inputs"`
		} `json:"cases"`
	}
	require.NoError(t, json.Unmarshal(data, &corpus))
	accepted, refused := 0, 0
	for _, c := range corpus.Cases {
		properties, err := standardhistory.CheckAs(DerivationStandardHistory, c.Inputs.Card, nil, nil, nil)
		require.NoError(t, err, c.ID)
		verdict, err := CardChecker(DerivationStandardHistory, c.Inputs.Card)
		require.NoError(t, err, c.ID)
		if standardhistory.IsStandard(properties) {
			assert.Equal(t, store.CardAccept, verdict.State, c.ID)
			accepted++
		} else {
			assert.Equal(t, store.CardRefuse, verdict.State, c.ID)
			refused++
		}
		assert.Len(t, verdict.Properties, len(standardhistory.Properties), c.ID)
	}
	assert.Positive(t, accepted)
	assert.Positive(t, refused)
	verdict, err := CardChecker("standard_history/2", []byte("{}"))
	require.NoError(t, err)
	assert.Equal(t, store.CardNotChecked, verdict.State)
	assert.NotContains(t, StandardHistoryCardTokens, "standard_history/2")
	assert.Contains(t, StandardHistoryCardTokens, "standard_history/6")
}

// A /6 card is checked, not only declared: both checkers accept a standard one
// and refuse a bad denominator and a /5 card asked as /6.
func TestCardCheckersCheckAStandardHistory6Card(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "standard-history-v0", "vectors-6.json"))
	require.NoError(t, err)
	var corpus struct {
		Cases []struct {
			ID     string `json:"id"`
			Inputs struct {
				Card json.RawMessage `json:"card"`
			} `json:"inputs"`
		} `json:"cases"`
	}
	require.NoError(t, json.Unmarshal(data, &corpus))
	want := map[string]store.CardState{
		"counts-by-kind-card-only": store.CardAccept,
		"returns-not-partitioned":  store.CardRefuse,
		"v5-card-for-v6-request":   store.CardRefuse,
	}
	checked := 0
	for _, c := range corpus.Cases {
		state, ok := want[c.ID]
		if !ok {
			continue
		}
		for name, check := range map[string]func(string, []byte) (store.CardVerdict, error){"staple": StapleCardChecker, "verify": CardChecker} {
			verdict, err := check("standard_history/6", c.Inputs.Card)
			require.NoError(t, err, c.ID)
			assert.Equal(t, state, verdict.State, "%s %s", c.ID, name)
		}
		checked++
	}
	assert.Equal(t, len(want), checked)
}

// The card copied from agent-action-capsule is the recorded bytes, and both checkers accept it.
func TestCountsByKindCardCopy(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "standard-history-card", "counts-by-kind-card.json"))
	require.NoError(t, err)
	sum := sha256.Sum256(data)
	assert.Equal(t, "f520078708a949b36839b0738e70e12fcd2ff1def25bce7391b06841f0b9fa47", hex.EncodeToString(sum[:]))
	for name, check := range map[string]func(string, []byte) (store.CardVerdict, error){"staple": StapleCardChecker, "verify": CardChecker} {
		verdict, err := check("standard_history/6", data)
		require.NoError(t, err, name)
		assert.Equal(t, store.CardAccept, verdict.State, name)
	}
}

func TestDoctorStandardHistoryCompare(t *testing.T) {
	held, err := DefaultDisclosurePolicy("person")
	require.NoError(t, err)
	held.Window = "3"
	digest, err := held.Digest()
	require.NoError(t, err)
	canonical, err := json.Marshal(held)
	require.NoError(t, err)
	asOf := standardhistory.AsOf{Anchor: strings.Repeat("cd", 32), AnchorTime: "2026-10-27T12:00:00Z", FirstCheckpointTime: "2026-10-01T00:00:00Z"}
	build := func(policy standardhistory.Policy) []byte {
		card, err := DeriveStandardHistory("person", asOf, policy, nil)
		require.NoError(t, err)
		return card
	}
	agreeing := build(standardhistory.Policy{Digest: digest, Window: standardhistory.Window{Months: 3}})

	result, err := DoctorStandardHistoryCompare("person", agreeing, canonical)
	require.NoError(t, err)
	assert.Equal(t, store.CompareResult{Window: "3 months", Counted: 0}, result)

	// No policy in force: the card is summarised, never reported as a mismatch.
	result, err = DoctorStandardHistoryCompare("person", agreeing, nil)
	require.NoError(t, err)
	assert.Equal(t, store.CompareResult{Window: "3 months"}, result)

	result, err = DoctorStandardHistoryCompare("node", agreeing, canonical)
	require.NoError(t, err)
	assert.Contains(t, result.Mismatch, "for a node, but the policy in force is a person's")

	result, err = DoctorStandardHistoryCompare("person", build(standardhistory.Policy{Digest: strings.Repeat("ee", 32), Window: standardhistory.Window{Months: 3}}), canonical)
	require.NoError(t, err)
	assert.Contains(t, result.Mismatch, "names a policy other than the one in force")

	result, err = DoctorStandardHistoryCompare("person", build(standardhistory.Policy{Digest: digest, Window: standardhistory.Window{Months: 12}}), canonical)
	require.NoError(t, err)
	assert.Contains(t, result.Mismatch, "counts a window other than the one the policy sets")

	result, err = DoctorStandardHistoryCompare("person", []byte("nope"), canonical)
	require.NoError(t, err)
	assert.Contains(t, result.Mismatch, "cannot be read")

	_, err = DoctorStandardHistoryCompare("person", agreeing, []byte("nope"))
	assert.Error(t, err, "an unreadable policy is not checked, never a match")
}

// Doctor reports the registered derivation's card, and a mismatch with the
// policy in force through the registered Compare.
func TestDoctorUsesTheRegisteredCompare(t *testing.T) {
	derivations, err := hostSource().CardDerivations()
	require.NoError(t, err)
	book, _ := openHostBook(t, func(c *Config) { c.CardDerivations = derivations })
	ctx := context.Background()
	_, err = book.Checkpoint(ctx)
	require.NoError(t, err)
	cardFinding := func() DoctorFinding {
		findings, err := book.Doctor(ctx, DoctorOptions{Policy: DefaultSharePolicy(), Probe: func(ctx context.Context, m Message) (Message, error) {
			reply, _, err := book.Respond(ctx, m, RespondOptions{})
			return reply.Message, err
		}})
		require.NoError(t, err)
		for _, f := range findings {
			if f.Check == DoctorProbeStandardCard {
				return f
			}
		}
		require.Fail(t, "no standard card finding")
		return DoctorFinding{}
	}
	f := cardFinding()
	assert.Equal(t, DoctorStateMatch, f.State, f.Detail)
	assert.Contains(t, f.Detail, "window 3 months, 2 deals counted")

	// A policy in force that the card does not name is a mismatch, found by Compare.
	_, _, err = book.AdoptPolicy(ctx, "person")
	require.NoError(t, err)
	f = cardFinding()
	assert.NotEqual(t, DoctorStateMatch, f.State)
	assert.Contains(t, f.Detail, "names a policy other than the one in force")
}

// A handed bundle is verified by the store and recounted here: the card's
// counts pass over complete coverage, and a card whose counts differ fails.
func TestCheckStandardHistoryMaterialRecountsHandedBundles(t *testing.T) {
	derivations, err := hostSource().CardDerivations()
	require.NoError(t, err)
	book, keys := openHostBook(t, func(c *Config) { c.CardDerivations = derivations })
	ctx := context.Background()
	cp, err := book.Checkpoint(ctx)
	require.NoError(t, err)
	records, err := book.Query(ctx, Filter{})
	require.NoError(t, err)
	var all []Record
	for _, r := range records[:cp.Entries] {
		all = append(all, r)
	}
	asOf := standardhistory.AsOf{Anchor: anchorOf(cp), AnchorTime: evidencerequest.ProfileTime(cp.IssuedAt), FirstCheckpointTime: evidencerequest.ProfileTime(cp.IssuedAt)}
	card, err := DeriveStandardHistory("person", asOf, hostPolicy, hostDeals(all))
	require.NoError(t, err)
	bundle, err := book.StandardHistoryBundle(ctx, cp, StandardHistoryBundleRequest{})
	require.NoError(t, err)

	mapping := func(records []MaterialRecord) ([]standardhistory.Deal, error) {
		deals := []standardhistory.Deal{}
		for _, r := range records {
			if r.Header == nil || !r.HeaderVerified {
				return nil, ErrMaterialWithheld
			}
			if r.Header.RecordType != "deal_terms" {
				continue
			}
			var d standardhistory.Deal
			if err := json.Unmarshal(r.Header.Statement, &d); err != nil {
				return nil, err
			}
			d.Deal, d.AgreedAt = r.RecordID, r.Header.CommittedAt
			deals = append(deals, d)
		}
		return deals, nil
	}
	material := func(card []byte) StandardHistoryMaterial {
		policy := hostPolicy
		return StandardHistoryMaterial{Card: card, AsOf: asOf, Policy: &policy,
			Keys:      keys,
			Committed: map[string]store.CommittedLog{cp.LogID: {Checkpoint: anchorOf(cp), Leaves: cp.Entries}},
			Bundles:   [][]byte{bundle.JSON}, Deals: mapping}
	}

	check, err := CheckStandardHistoryMaterial(material(card))
	require.NoError(t, err)
	assert.Equal(t, standardhistory.Pass, check.Properties["counts_recompute"], check.Why)
	assert.Empty(t, check.Why)

	// A card that counts fewer deals than the bundles show fails over shown coverage.
	short, err := DeriveStandardHistory("person", asOf, hostPolicy, hostDeals(all)[:1])
	require.NoError(t, err)
	check, err = CheckStandardHistoryMaterial(material(short))
	require.NoError(t, err)
	assert.Equal(t, standardhistory.Fail, check.Properties["counts_recompute"])

	// A card of another window is recounted over its own window, with the real policy's property apart.
	other := hostPolicy
	other.Window = standardhistory.Window{Months: 12}
	wide, err := DeriveStandardHistory("person", asOf, other, hostDeals(all))
	require.NoError(t, err)
	check, err = CheckStandardHistoryMaterial(material(wide))
	require.NoError(t, err)
	assert.Equal(t, standardhistory.Pass, check.Properties["counts_recompute"])
	assert.Equal(t, standardhistory.Fail, check.Properties["window_from_policy"])

	// No bundles shown, no mapping, an empty mapping and a withheld one are not checked, never FAIL.
	m := material(card)
	m.Bundles = nil
	check, err = CheckStandardHistoryMaterial(m)
	require.NoError(t, err)
	assert.Equal(t, standardhistory.NotChecked, check.Properties["counts_recompute"])
	assert.NotEmpty(t, check.Why)

	m = material(card)
	m.Deals = nil
	check, err = CheckStandardHistoryMaterial(m)
	require.NoError(t, err)
	assert.Contains(t, check.Why, "no deal-entry mapping")

	m = material(card)
	m.Deals = func([]MaterialRecord) ([]standardhistory.Deal, error) { return nil, ErrMaterialWithheld }
	check, err = CheckStandardHistoryMaterial(m)
	require.NoError(t, err)
	assert.Equal(t, standardhistory.NotChecked, check.Properties["counts_recompute"])

	m = material(card)
	m.Deals = func([]MaterialRecord) ([]standardhistory.Deal, error) { return nil, nil }
	check, err = CheckStandardHistoryMaterial(m)
	require.NoError(t, err)
	assert.Equal(t, standardhistory.Fail, check.Properties["counts_recompute"], "a mapping that finds no deal recounts to zero over shown coverage")

	m = material([]byte("not json"))
	check, err = CheckStandardHistoryMaterial(m)
	require.NoError(t, err)
	assert.Contains(t, check.Why, "is not PASS")
}
