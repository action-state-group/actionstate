package deal

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/action-state-group/agent-action-capsule/go/witness"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/checkpointed-local-log/go/checkpoint"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// hostProofOfTheVector is the proof `deal checkpoint proof` would write for the
// vector's copy if its shelf checkpoint had been stamped through a host: the
// same stamp proof, and a receipt over the host's checkpoint with the chain
// from the shelf checkpoint into it. It returns the proof's and the witness
// directory's paths, and the registration time the receipt carries.
func hostProofOfTheVector(t *testing.T, edit func(r *evidencebook.WitnessReceipt)) (proofPath, dirPath string, at time.Time) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(witnessedVectors, "proof.json"))
	require.NoError(t, err)
	var vector entryProof
	require.NoError(t, json.Unmarshal(raw, &vector))
	record, err := checkpoint.ParseRecord(vector.StampProof.ShelfCheckpoint)
	require.NoError(t, err)

	wpub, wkey, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	dirText := `{"witnesses":[{"name":"A host's witness","endpoint":"` + hostTestWitness + `","key_ids":["` + hex.EncodeToString(wpub) + `"]}]}`
	dir, err := witness.ParseDirectory([]byte(dirText))
	require.NoError(t, err)
	_, hostKey, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	ctx := t.Context()
	h, err := evidencebook.OpenStampHost(ctx, evidencebook.StampHostConfig{
		Path: filepath.Join(t.TempDir(), "host.db"), LogID: "host-stamp/0123456789abcdef", Key: hostKey, Witnesses: dir,
	})
	require.NoError(t, err)
	defer func() { require.NoError(t, h.Close()) }()
	now := time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC)
	require.NoError(t, h.Join(ctx, record.KeyID, record.LogID))
	require.NoError(t, h.Hand(ctx, vector.StampProof.ShelfCheckpoint, nil))
	_, err = h.Tick(ctx, now, true)
	require.NoError(t, err)
	req, ok, err := h.Request(ctx, now, true)
	require.NoError(t, err)
	require.True(t, ok)
	hostRecord, err := checkpoint.ParseRecord(req.Statement)
	require.NoError(t, err)
	entry, err := hostRecord.EntryHash()
	require.NoError(t, err)
	at = now.Add(time.Minute)
	got := evidencebook.WitnessReceipt{TSURL: hostTestWitness, EntryHash: hex.EncodeToString(entry), Receipt: mintReceiptAt(t, entry, wkey, at), TreeSize: 1}
	check, err := h.RecordReceipt(ctx, req.Size, got)
	require.NoError(t, err)
	require.Equal(t, evidencebook.WitnessVerified, check.State, check.Reason)
	proofs, err := h.MemberProofs(ctx, record.KeyID, record.LogID, 0)
	require.NoError(t, err)
	require.Len(t, proofs, 1)
	rc := proofs[0].Receipt
	rc.HostChain = &proofs[0].Chain
	if edit != nil {
		edit(&rc)
	}
	out, err := json.Marshal(entryProof{StampProof: vector.StampProof, WitnessReceipts: []evidencebook.WitnessReceipt{rc}})
	require.NoError(t, err)
	dir0 := t.TempDir()
	proofPath, dirPath = filepath.Join(dir0, "proof.json"), filepath.Join(dir0, "witnesses.json")
	require.NoError(t, os.WriteFile(proofPath, out, 0o600))
	require.NoError(t, os.WriteFile(dirPath, []byte(dirText), 0o600))
	return proofPath, dirPath, at
}

// A copy stamped through a host verifies from its own proof, and the report
// says it is a stamp through a host log with no fork detection, never a
// receipt over the copy's own checkpoint (HLW §4.3); a chain that is changed
// fails.
func TestV1WitnessedThroughAHost(t *testing.T) {
	keep := filepath.Join(witnessedVectors, "keep.json")
	proof, dir, at := hostProofOfTheVector(t, nil)
	got := pluginVerify(t, "--bundle", keep, "--stamp-proof", proof, "--witness-directory", dir)
	assert.Equal(t, "VALID", got["verdict"])
	w := v1EntryOf(t, got)["witnessed"].(map[string]any)
	assert.Equal(t, "verified", w["status"], "%v", w)
	assert.Equal(t, at.Format(time.RFC3339), w["at"])
	assert.Equal(t, "host log", w["via"])
	assert.Contains(t, w["fork_detection"], "none")
	assert.NotContains(t, w, "at_bounds", "the covered checkpoint is the one the host holds")

	for name, edit := range map[string]func(r *evidencebook.WitnessReceipt){
		"a changed path":      func(r *evidencebook.WitnessReceipt) { r.HostChain.Path[0] = hex.EncodeToString(make([]byte, 32)) },
		"a changed slot":      func(r *evidencebook.WitnessReceipt) { r.HostChain.Index++ },
		"a changed tick salt": func(r *evidencebook.WitnessReceipt) { r.HostChain.TickSalt = hex.EncodeToString(make([]byte, 32)) },
	} {
		proof, dir, _ := hostProofOfTheVector(t, edit)
		got := pluginVerify(t, "--bundle", keep, "--stamp-proof", proof, "--witness-directory", dir)
		assert.Equal(t, "VALID", got["verdict"], "a witness result never changes the verdict")
		w := v1EntryOf(t, got)["witnessed"].(map[string]any)
		assert.NotEqual(t, "verified", w["status"], name)
		assert.NotContains(t, w, "via", name)
	}
}
