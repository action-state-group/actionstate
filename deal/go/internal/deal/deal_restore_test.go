package deal

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/action-state-group/checkpointed-local-log/go/checkpoint"
	"github.com/action-state-group/checkpointed-local-log/go/cll"
	"github.com/action-state-group/checkpointed-local-log/go/witness"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// chainWitness models the hosted witness's chain-continuity rule: it keeps
// the last checkpoint it accepted, answers the same statement again with a
// receipt (idempotent), and refuses any other statement that does not grow
// past it (HTTP 409 in the hosted service).
type chainWitness struct {
	key      ed25519.PrivateKey
	last     []byte
	lastSize uint64
	refused  int
}

func (w *chainWitness) deliver(t *testing.T, commit bool) func(context.Context, cli.Profile, cll.WitnessStateStore, string, uint64, time.Time) (cll.WitnessState, error) {
	return func(_ context.Context, _ cli.Profile, store cll.WitnessStateStore, service string, size uint64, _ time.Time) (cll.WitnessState, error) {
		// The row is read from the log at the moment the witness answers: the cut and its pending delivery are already committed.
		state, err := store.GetWitness(t.Context(), service, size)
		require.NoError(t, err)
		if w.last != nil && !bytes.Equal(w.last, state.Checkpoint) && size <= w.lastSize {
			w.refused++
			return state, errors.New("witness returned HTTP 409")
		}
		w.last, w.lastSize = state.Checkpoint, size
		if !commit {
			// The witness accepted; the process dies before the receipt lands.
			return state, errors.New("killed after the witness accepted")
		}
		record, err := checkpoint.ParseRecord(state.Checkpoint)
		require.NoError(t, err)
		entry, err := record.EntryHash()
		require.NoError(t, err)
		next := state
		next.Attempts++
		next.Receipt = &cll.WitnessReceiptState{Bytes: mintReceipt(t, entry, w.key, state.Checkpoint), EntryHash: hex.EncodeToString(entry), EntryHashScheme: witness.EntryHashSchemeCheckpointDigest, LeafIndex: ptr(int64(0)), TreeSize: ptr(int64(1))}
		require.NoError(t, store.CommitWitness(t.Context(), state.Attempts, next))
		return next, nil
	}
}

// A process killed after the witness accepted a checkpoint, before its
// receipt was stored, leaves the checkpoint recorded as due (the cadence
// cuts and records it before delivery): the next tick sends the same
// statement again and the witness answers it.
func TestKilledAfterTheWitnessAcceptedContinuesTheChain(t *testing.T) {
	public, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	cadenceFixture(t, "https://127.0.0.1:1", public, "1h", "0s", 0)
	retailDeal(t)
	w := &chainWitness{key: key}
	old := dealDeliverWitness
	t.Cleanup(func() { dealDeliverWitness = old })
	now := clockAt(t, time.Date(2026, 9, 27, 18, 0, 0, 0, time.UTC))

	dealDeliverWitness = w.deliver(t, false)
	first := dealRun(t, "tick", "--deliver-for", "0")
	require.Equal(t, "ticked", first["state"])
	require.NotEmpty(t, first["pending"])
	require.NotNil(t, w.last, "the witness accepted the checkpoint")

	dealDeliverWitness = w.deliver(t, true)
	*now = now.Add(2 * time.Hour)
	second := dealRun(t, "tick", "--deliver-for", "0")
	assert.Zero(t, w.refused)
	assert.Empty(t, second["pending"])
	assert.Contains(t, second["delivered"], first["checkpoint"])
}

// The limit no write order inside the book can remove: a book restored to a
// state from before the cut of a checkpoint the witness accepted has lost the
// checkpoint itself (a host that persists the book only after the request), so
// the witness refuses the book's next one. A host avoids it by persisting the
// book between the cut and the send (see the next test).
func TestRestoredToBeforeAnAcceptedCheckpointIsRefusedByTheWitness(t *testing.T) {
	public, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	p := cadenceFixture(t, "https://127.0.0.1:1", public, "1h", "0s", 0)
	retailDeal(t)
	w := &chainWitness{key: key}
	old := dealDeliverWitness
	t.Cleanup(func() { dealDeliverWitness = old })
	dealDeliverWitness = w.deliver(t, true)
	now := clockAt(t, time.Date(2026, 9, 27, 18, 0, 0, 0, time.UTC))

	snapshot := t.TempDir()
	store := filepath.Dir(p.Connection.Database)
	copyTree(t, store, snapshot)
	first := dealRun(t, "tick", "--deliver-for", "0")
	require.Equal(t, "ticked", first["state"])
	require.Empty(t, first["pending"])

	require.NoError(t, os.RemoveAll(store))
	copyTree(t, snapshot, store)
	*now = now.Add(2 * time.Hour)
	second := dealRun(t, "tick", "--deliver-for", "0")
	assert.Equal(t, 1, w.refused)
	assert.NotEmpty(t, second["pending"])
}

// A host that persists the book after the request can still keep the chain:
// a run with --deliver-for below the delivery floor cuts and records the
// checkpoint and sends nothing, the host persists the book then, and the next
// run delivers. Any --deliver-for under 2s (deliverFloor) sends nothing, not
// a race against a timer; 0 means no limit and sends (TestDealTickDeliverForZeroIsNoLimit). A book restored to that persisted state resends the same
// checkpoint, which the witness answers.
func TestRestoredToACutNotYetSentCheckpointContinuesTheChain(t *testing.T) {
	public, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	p := cadenceFixture(t, "https://127.0.0.1:1", public, "1h", "0s", 0)
	retailDeal(t)
	w := &chainWitness{key: key}
	old := dealDeliverWitness
	t.Cleanup(func() { dealDeliverWitness = old })
	dealDeliverWitness = w.deliver(t, true)
	now := clockAt(t, time.Date(2026, 9, 27, 18, 0, 0, 0, time.UTC))

	cut := dealRun(t, "tick", "--deliver-for", "1ms")
	require.Equal(t, "ticked", cut["state"])
	require.Nil(t, w.last, "nothing was sent")
	store := filepath.Dir(p.Connection.Database)
	snapshot := t.TempDir()
	copyTree(t, store, snapshot)

	*now = now.Add(time.Minute)
	sent := dealRun(t, "tick", "--deliver-for", "0")
	require.Empty(t, sent["pending"])
	require.NotNil(t, w.last)

	require.NoError(t, os.RemoveAll(store))
	copyTree(t, snapshot, store)
	*now = now.Add(2 * time.Hour)
	again := dealRun(t, "tick", "--deliver-for", "0")
	assert.Zero(t, w.refused)
	assert.Empty(t, again["pending"])
	assert.Contains(t, again["delivered"], cut["checkpoint"])
}
