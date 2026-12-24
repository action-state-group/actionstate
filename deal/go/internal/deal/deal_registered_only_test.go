package deal

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/standardhistory"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/checkpointed-local-log/go/checkpoint"
	"github.com/action-state-group/checkpointed-local-log/go/cll"
	"github.com/action-state-group/checkpointed-local-log/go/witness"
	"github.com/fxamacker/cbor/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/veraison/go-cose"
)

// A Receipt that verifies but asserts no continuity (one from before the
// hosted witness checked it, or from a witness that does not) is registered
// only everywhere it was "witnessed"; one that asserts it is witnessed
// (#2894).
func TestAReceiptWithNoContinuityIsRegisteredOnly(t *testing.T) {
	for _, c := range []struct {
		name      string
		continues bool
	}{{"asserted", true}, {"not asserted", false}} {
		t.Run(c.name, func(t *testing.T) {
			public, key, err := ed25519.GenerateKey(rand.Reader)
			require.NoError(t, err)
			endpoint, _ := countingWitness(t)
			p := cadenceFixture(t, endpoint, public, "1h", "0s", 0)
			dealID := retailDeal(t)
			tick := dealRun(t, "tick")
			require.Equal(t, "ticked", tick["state"], "%v", tick)
			size := cadenceSize(t, p)
			registeredReceipt(t, p, size, key, c.continues)

			status := dealRun(t, "checkpoint", "status", "--deal", dealID)["witness"].(map[string]any)
			report := dealRun(t, "report", "--deal", dealID)
			assurance := report["assurance"].(map[string]any)
			grade := report["grade"].(map[string]any)["witness"].(map[string]any)
			text, err := json.Marshal(assurance)
			require.NoError(t, err)
			if c.continues {
				assert.Equal(t, "witnessed", status["state"], "%v", status)
				assert.Equal(t, "not_carried", grade["state"], "the holder's own witnessing, which a copy does not carry: %v", grade)
				assert.Equal(t, "not_carried", assurance["witness_state"], "%v", assurance)
				assert.NotContains(t, string(text), "registered only")
				return
			}
			assert.Equal(t, map[string]any{"state": "registered_only", "text": registeredOnlyText}, status)
			assert.Equal(t, "registered_only", assurance["witness_state"], "%v", assurance)
			assert.Equal(t, "self_attested", assurance["rung"])
			assert.Equal(t, "registered_only", grade["state"], "%v", grade)
			assert.Contains(t, assurance["text"], "Registered only: the witness did not check that this continues the earlier log")
		})
	}
}

// registeredReceipt stores a receipt from key on the cadence checkpoint at
// size, asserting continuity or not.
func registeredReceipt(t *testing.T, p cli.Profile, size uint64, key ed25519.PrivateKey, continues bool) {
	t.Helper()
	target, err := openOwnedTarget(t.Context(), p, cli.UseCLL, &dealStoreLock{held: true})
	require.NoError(t, err)
	closed := false
	defer func() {
		if !closed {
			require.NoError(t, target.Close())
		}
	}()
	service, err := cli.ServiceID(p)
	require.NoError(t, err)
	state, err := target.Log.GetWitness(t.Context(), service, size)
	require.NoError(t, err)
	record, err := checkpoint.ParseRecord(state.Checkpoint)
	require.NoError(t, err)
	entry, err := record.EntryHash()
	require.NoError(t, err)
	var statement [][]byte
	if continues {
		statement = append(statement, state.Checkpoint)
	}
	next := state
	next.Receipt = &cll.WitnessReceiptState{Bytes: mintReceipt(t, entry, key, statement...), EntryHash: hex.EncodeToString(entry),
		EntryHashScheme: witness.EntryHashSchemeCheckpointDigest, LeafIndex: ptr(int64(0)), TreeSize: ptr(int64(1))}
	require.NoError(t, target.Log.CommitWitness(t.Context(), state.Attempts, next))
	require.NoError(t, target.Close())
	closed = true
	// The cadence records the receipt as the next deal command does: the
	// stored witnessed flag, which every reader re-reads.
	s, err := openDealSession(t.Context(), p)
	require.NoError(t, err)
	defer func() { require.NoError(t, s.close()) }()
	c, cp, err := s.cadenceOf(t.Context())
	require.NoError(t, err)
	require.NoError(t, s.witnessNativeTicks(t.Context(), c, cp))
}

// verify's as_of line and a History card's age read the claim too: a copy
// whose chain's receipt asserts no continuity is registered only, and such a
// card, read from the file served beside it (as an imported or a local one
// is), has no witnessed time.
func TestRegisteredOnlyInVerifyAndOnACard(t *testing.T) {
	for _, continues := range []bool{true, false} {
		t.Run(map[bool]string{true: "asserted", false: "not asserted"}[continues], func(t *testing.T) {
			public, key, err := ed25519.GenerateKey(rand.Reader)
			require.NoError(t, err)
			endpoint, _ := countingWitness(t)
			p := cadenceFixture(t, endpoint, public, "1h", "0s", 0)
			now := clockAt(t, time.Date(2026, 10, 4, 9, 0, 0, 0, time.UTC))
			id := retailDeal(t)
			dealRun(t, "standard-history", "declare", "--holder-kind", "node")
			*now = now.Add(3 * time.Hour)
			require.Equal(t, "ticked", dealRun(t, "tick")["state"])
			registeredReceipt(t, p, cadenceSize(t, p), key, continues)

			path := filepath.Join(t.TempDir(), "copy.json")
			dealRun(t, "report", "--deal", id, "--bundle", path)
			path = withHolderChain(t, p, id, path)
			result, err := verifyWithDirectory(t, path, writeDirectory(t, rawKeyRow(endpoint, public)))
			require.NoError(t, err)
			var asOf string
			for _, raw := range result["extensions"].([]any) {
				if e := raw.(map[string]any); e["kind"] == dealprofile.Profile {
					asOf = fmt.Sprint(e["as_of"])
				}
			}

			card := filepath.Join(t.TempDir(), "card.json")
			writeCard(t, "standard_history/1", false, card)
			extensions := readBundle(t, card)["extensions"].(map[string]any)
			statement, err := hex.DecodeString(extensions[shExtension].(map[string]any)["as_of"].(map[string]any)["checkpoint"].(string))
			require.NoError(t, err)
			raw, err := json.Marshal(extensions)
			require.NoError(t, err)
			_, at, why := cardWitnessedAt(cli.BytesDigest(statement), raw, [][2]string{{endpoint, hex.EncodeToString(public)}})

			if continues {
				assert.True(t, strings.HasSuffix(asOf, "; witnessed"), asOf)
				// The test receipt states no time, so the card still has none.
				assert.NotContains(t, why, "registered only")
				return
			}
			assert.True(t, strings.HasSuffix(asOf, "; "+registeredOnlyText), asOf)
			assert.True(t, at.IsZero())
			assert.Contains(t, why, registeredOnlyText)
		})
	}
}

// An x-deal-v1 deal's status reads its stamps' receipts the same way.
func TestV1StatusOfAStampWithNoContinuity(t *testing.T) {
	public, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	endpoint, _ := countingWitness(t)
	h := agreedBoth(t, oneForum)
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	p.Checkpoint.Endpoint, p.Checkpoint.PublicKey = endpoint, hex.EncodeToString(public)
	require.NoError(t, cli.SaveProfile(p, true))
	clockAt(t, cli.Clock().Add(time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	withSession(t, func(s *dealSession) {
		c, _, err := s.cadenceOf(t.Context())
		require.NoError(t, err)
		last, ok, err := c.Last(t.Context())
		require.NoError(t, err)
		require.True(t, ok)
		record, err := checkpoint.ParseRecord(last.Checkpoint)
		require.NoError(t, err)
		entry, err := record.EntryHash()
		require.NoError(t, err)
		check, err := c.Witnessed(t.Context(), last.N, evidencebook.WitnessReceipt{TSURL: endpoint, EntryHash: hex.EncodeToString(entry),
			Receipt: mintReceipt(t, entry, key), LeafIndex: 0, TreeSize: 1})
		require.NoError(t, err)
		require.Equal(t, evidencebook.WitnessVerified, check.State, check.Reason)
	})
	assert.Equal(t, map[string]any{"state": "registered_only", "text": registeredOnlyText},
		checkpointStatusOf(t, h.dealID)["witness"])
	// A newer stamp of the same checkpoint, still waiting, does not hide it.
	clockAt(t, cli.Clock().Add(2*time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	assert.Equal(t, "registered_only", checkpointStatusOf(t, h.dealID)["witness"].(map[string]any)["state"])
}

// hostedReceiptWithNoProof is a receipt as the hosted witness gave before it
// checked continuity: its grade label and no cll-continuity.
func hostedReceiptWithNoProof(t *testing.T, entry []byte, key ed25519.PrivateKey, iat time.Time) []byte {
	t.Helper()
	proof, err := cbor.Marshal([]any{int64(1), int64(0), [][]byte{}})
	require.NoError(t, err)
	leaf := sha256.Sum256(append([]byte{0}, entry...))
	message := cose.NewSign1Message()
	message.Headers.Protected.SetAlgorithm(cose.AlgorithmEdDSA)
	message.Headers.Protected[int64(395)] = int64(1)
	message.Headers.Protected[int64(15)] = map[any]any{int64(6): iat.Unix()}
	message.Headers.Protected[int64(-65537)] = "countersigned-observed"
	message.Headers.Unprotected[int64(396)] = map[any]any{int64(-1): []any{proof}}
	message.Payload = leaf[:]
	signer, err := cose.NewSigner(cose.AlgorithmEdDSA, key)
	require.NoError(t, err)
	require.NoError(t, message.Sign(rand.Reader, nil, signer))
	message.Payload = nil
	encoded, err := message.MarshalCBOR()
	require.NoError(t, err)
	return encoded
}

// A report copy is read as written, so its own checkpoint's receipts are
// checked under the profile's witness before the report says witnessed: a
// hosted receipt given without proof is registered only, one no pinned key
// signed is unverified, and of mixed receipts only the one that asserts
// continuity is named.
func TestACopysOwnReceiptIsCheckedBeforeItReadsWitnessed(t *testing.T) {
	public, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	_, stranger, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	endpoint, _ := countingWitness(t)
	cadenceFixture(t, endpoint, public, "1h", "0s", 0)
	id := retailDeal(t)
	path := filepath.Join(t.TempDir(), "copy.json")
	dealRun(t, "report", "--deal", id, "--bundle", path)

	cp := readBundle(t, path)["checkpoint"].(map[string]any)
	statement, err := base64.RawURLEncoding.DecodeString(cp["cose"].(string))
	require.NoError(t, err)
	record, err := checkpoint.ParseRecord(statement)
	require.NoError(t, err)
	entry, err := record.EntryHash()
	require.NoError(t, err)
	at := time.Date(2026, 10, 4, 9, 0, 0, 0, time.UTC)
	receipt := func(url string, raw []byte) map[string]any {
		return map[string]any{"ts_url": url, "entry_hash": hex.EncodeToString(entry), "receipt_b64": base64.StdEncoding.EncodeToString(raw),
			"leaf_index": "0", "tree_size": json.Number("1")}
	}
	noProof := receipt(endpoint, hostedReceiptWithNoProof(t, entry, key, at))
	asserted := receipt(endpoint, mintReceipt(t, entry, key, statement))
	forged := receipt(endpoint, mintReceipt(t, entry, stranger, statement))

	// A chain that covers an earlier checkpoint by a registration only says
	// nothing of the current one: the holder's own state stands.
	part := readBundle(t, path)
	part["extensions"] = map[string]any{DealParentWitnessExtension: map[string]any{"earlier": map[string]any{},
		"parent": map[string]any{"checkpoint": map[string]any{"cose": cp["cose"]}, "witnesses": []any{noProof}}}}
	withSession(t, func(s *dealSession) {
		producer, err := s.markCopyReceipts(part, map[string]interface{}{"state": "scheduled"})
		require.NoError(t, err)
		assert.Equal(t, "scheduled", dealAssurance(part, producer)["witness_state"])
	})

	for _, c := range []struct {
		name     string
		receipts []any
		state    string
	}{
		{"hosted, no proof", []any{noProof}, stateRegisteredOnly},
		{"not the pinned key", []any{forged}, "unverified"},
		{"mixed", []any{noProof, asserted}, "witnessed"},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := readBundle(t, path)
			b["checkpoint"].(map[string]any)["witnesses"] = c.receipts
			withSession(t, func(s *dealSession) {
				producer, err := s.markCopyReceipts(b, map[string]interface{}{"state": "not_carried"})
				require.NoError(t, err)
				assurance := dealAssurance(b, producer)
				assert.Equal(t, c.state, assurance["witness_state"], "%v", assurance)
				if c.state == "witnessed" {
					assert.Len(t, producer[copyReceiptsKey].(copyReceipts).own, 1, "only the receipt that asserts continuity")
					return
				}
				assert.Equal(t, "self_attested", assurance["rung"])
				assert.NotContains(t, assurance["text"], "Witnessed:")
			})
		})
	}
}

// A History card from another shop whose witness file holds a hosted receipt
// given without proof has no witnessed time: the order is limited.
func TestAnImportedCardWithNoContinuityHasNoAge(t *testing.T) {
	c := servedShopCard(t, standardhistory.Derivation5)
	raw, err := os.ReadFile(c.anchor)
	require.NoError(t, err)
	var file map[string]any
	require.NoError(t, json.Unmarshal(raw, &file))
	carried := file[shAnchorWitnessExtension].(map[string]any)["witnesses"].([]any)
	require.Len(t, carried, 1)
	entryOf := carried[0].(map[string]any)
	entry, err := hex.DecodeString(entryOf["entry_hash"].(string))
	require.NoError(t, err)
	entryOf["receipt_b64"] = base64.StdEncoding.EncodeToString(hostedReceiptWithNoProof(t, entry, c.witnessKey, *c.now))
	raw, err = json.Marshal(file)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(c.anchor, raw, 0o600))
	c.buyerFor(t)
	c.publishes(t, c.signer)

	res, err := admitWithCard(t, packDeal(t, 4000, 5000, v1Opening), "--card", c.answer, "--card-anchor", c.anchor)
	require.ErrorIs(t, err, cli.ErrRefused)
	assert.Equal(t, "LIMIT", res["verdict"], "%v", res)
	assert.Contains(t, res["card"].(map[string]any)["reason"], registeredOnlyText)
}

// A sealed terms Result covered by a tick whose receipt asserts no
// continuity is registered only, in the run's output and its share.
func TestASealedResultWithNoContinuityIsRegisteredOnly(t *testing.T) {
	public, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	endpoint, _ := countingWitness(t)
	p := cadenceFixture(t, endpoint, public, "1h", "0s", 0)
	id := dealRun(t, "open", "--input", writeJSON(t, crossPartyBuyerOpen))["deal_id"].(string)
	dealRun(t, "close", "--deal", id, "--input", writeJSON(t, received))
	buyer := thisDealParty(t)
	dealFixture(t)
	dealRun(t, "open", "--records", "typed", "--deal-id", id, "--input", writeJSON(t, sellerTyped))
	dealRun(t, "close", "--deal", id, "--input", writeJSON(t, received))
	seller := thisDealParty(t)
	response := recordedCopy(t, buyer, seller, id)
	party(t, seller.config)
	sellerFile := discloseTo(t, id, "the buyer")
	party(t, buyer.config)
	summary, _, _, err := runTermsResult(t, id, response, "--openings", sellerFile)
	require.NoError(t, err)
	require.Equal(t, termsPendingWitness, sealedOf(t, summary)["state"])

	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	registeredReceipt(t, p, cadenceSize(t, p), key, false)
	out, err := invoke(t, "", "--profile", "deal", "deal", "terms-result", "--deal", id, "--share", "counterparty", "--recipient", "the seller",
		"--out", filepath.Join(t.TempDir(), "share.json"))
	require.NoError(t, err, out)
	var shared map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &shared))
	assert.Equal(t, termsRegisteredOnly, shared["state"], "%v", shared)
}

// Witnessed in part by a registration only: the earlier checkpoint does not
// count, and the current one reads as it stands.
func TestARegisteredOnlyPartLeavesTheCurrentCheckpointItsOwnState(t *testing.T) {
	dealFixture(t)
	withSession(t, func(s *dealSession) {
		rest := map[string]interface{}{"state": "scheduled"}
		got, err := s.registeredOnly(context.Background(), s.p, map[string]interface{}{"state": "witnessed", "extent": "part", "rest": rest})
		require.NoError(t, err)
		assert.Equal(t, rest, got)
		state, err := s.termsStateOf(context.Background(), map[string]interface{}{"state": "witnessed", "extent": "part", "rest": rest})
		require.NoError(t, err)
		assert.Equal(t, termsPendingWitness, state)
	})
}
