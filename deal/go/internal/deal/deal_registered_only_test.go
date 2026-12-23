package deal

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/checkpointed-local-log/go/checkpoint"
	"github.com/action-state-group/checkpointed-local-log/go/cll"
	"github.com/action-state-group/checkpointed-local-log/go/witness"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
}
