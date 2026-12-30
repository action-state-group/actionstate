package deal

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/deal/go/standardhistory"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/action-state-group/checkpointed-local-log/go/checkpoint"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// bothForms is statement and the same checkpoint signed again by key with its
// claims in the earlier form of draft -01.
func bothForms(t *testing.T, statement []byte, key ed25519.PrivateKey) map[string][]byte {
	t.Helper()
	record, err := checkpoint.ParseRecord(statement)
	require.NoError(t, err)
	require.False(t, record.EarlierForm())
	payload, err := record.Payload().CanonicalJSON()
	require.NoError(t, err)
	signer, err := checkpoint.NewEd25519Signer(key)
	require.NoError(t, err)
	earlier, err := signer.SignCheckpointLegacy(context.Background(), payload, record.NewPeaks, record.PrevPeaks, record.ConsistencyProof)
	require.NoError(t, err)
	again, err := checkpoint.ParseRecord(earlier)
	require.NoError(t, err)
	require.True(t, again.EarlierForm())
	return map[string][]byte{"current": statement, "earlier": earlier}
}

// checkpointKeyOf is the key p signs its checkpoints with.
func checkpointKeyOf(t *testing.T, p cli.Profile) ed25519.PrivateKey {
	t.Helper()
	key, err := cli.PrivateKey(p.Checkpoint.Signing)
	require.NoError(t, err)
	return key
}

// receiptEntry is a witness entry of a receipt by key, at iat, that says
// statement continues the log.
func receiptEntry(t *testing.T, url string, statement []byte, key ed25519.PrivateKey, iat time.Time) map[string]any {
	t.Helper()
	record, err := checkpoint.ParseRecord(statement)
	require.NoError(t, err)
	entry, err := record.EntryHash()
	require.NoError(t, err)
	return map[string]any{"ts_url": url, "entry_hash": hex.EncodeToString(entry), "leaf_index": "0", "tree_size": json.Number("1"),
		"receipt_b64": base64.StdEncoding.EncodeToString(mintReceiptAt(t, entry, key, iat, statement))}
}

// A copy's receipt over a checkpoint in the earlier form reads as one over the
// current form does: it counts when the pinned witness signed it, and not when
// another key did.
func TestReceiptsOverAnEarlierFormCheckpoint(t *testing.T) {
	public, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	_, stranger, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	endpoint, _ := countingWitness(t)
	p := cadenceFixture(t, endpoint, public, "1h", "0s", 0)
	id := retailDeal(t)
	path := filepath.Join(t.TempDir(), "copy.json")
	dealRun(t, "report", "--deal", id, "--bundle", path)
	carried, err := base64.RawURLEncoding.DecodeString(readBundle(t, path)["checkpoint"].(map[string]any)["cose"].(string))
	require.NoError(t, err)
	at := time.Date(2026, 10, 4, 9, 0, 0, 0, time.UTC)

	for form, statement := range bothForms(t, carried, checkpointKeyOf(t, p)) {
		for _, c := range []struct {
			name, state, claim string
			key                ed25519.PrivateKey
		}{{"pinned", "witnessed", "pass", key}, {"stranger", "unverified", "fail", stranger}} {
			t.Run(form+" "+c.name, func(t *testing.T) {
				entries := []any{receiptEntry(t, endpoint, statement, c.key, at)}
				b := readBundle(t, path)
				cp := b["checkpoint"].(map[string]any)
				cp["cose"], cp["witnesses"] = base64.RawURLEncoding.EncodeToString(statement), entries
				withSession(t, func(s *dealSession) {
					producer, err := s.markCopyReceipts(b, map[string]any{"state": "not_carried"})
					require.NoError(t, err)
					assert.Equal(t, c.state, dealAssurance(b, producer)["witness_state"])
				})
				directory, err := pinnedWitnessDirectory(p)
				require.NoError(t, err)
				assert.Equal(t, c.state == "witnessed", receiptsAssertContinuity(entries, statement, directory))
				claim, _ := receiptsClaim(entries, statement, &directory, "")
				assert.Equal(t, c.claim, claim.Status, "%v", claim.Findings)
				if form == "earlier" && c.claim == "pass" {
					assert.Equal(t, []string{checkpointEarlierForm}, claim.Findings)
				} else {
					assert.NotContains(t, claim.Findings, checkpointEarlierForm)
				}
			})
		}
	}
}

// A holder's chain whose cadence checkpoint is in the earlier form gives an
// x-deal-v0 copy the same witness time.
func TestV0WitnessedFromAnEarlierFormChain(t *testing.T) {
	at := time.Date(2026, 10, 4, 9, 5, 0, 0, time.UTC)
	f := newV0WitnessFixture(t, at)
	copyPath, proofPath, _ := f.copyAndProof(t, "all")
	want, _ := v0WitnessedOf(t, copyPath, "--stamp-proof", proofPath, "--witness-directory", f.directory)
	require.Equal(t, "verified", want["status"])
	var proof v0ChainProof
	require.NoError(t, json.Unmarshal(mustRead(t, proofPath), &proof))
	inner := proof.Chain["parent"].(map[string]any)
	cp := inner["checkpoint"].(map[string]any)
	statement, err := base64.RawURLEncoding.DecodeString(cp["cose"].(string))
	require.NoError(t, err)
	earlier := bothForms(t, statement, checkpointKeyOf(t, f.p))["earlier"]
	cp["cose"] = base64.RawURLEncoding.EncodeToString(earlier)
	inner["witnesses"] = []any{receiptEntry(t, f.endpoint, earlier, f.key, at)}
	path := filepath.Join(f.dir, "earlier.proof.json")
	data, err := json.Marshal(proof)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, data, 0o600))
	got, _ := v0WitnessedOf(t, copyPath, "--stamp-proof", path, "--witness-directory", f.directory)
	assert.Equal(t, want, got)
}

// A shop card's checkpoint in the earlier form gives the card the same age.
func TestCardWitnessedAtAnEarlierFormCheckpoint(t *testing.T) {
	c := servedShopCard(t, standardhistory.Derivation5)
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	var file map[string]any
	require.NoError(t, json.Unmarshal(mustRead(t, c.anchor), &file))
	asOf := file[shExtension].(map[string]any)["as_of"].(map[string]any)
	carried, err := hex.DecodeString(asOf["checkpoint"].(string))
	require.NoError(t, err)
	trusted := [][2]string{{c.endpoint, hex.EncodeToString(c.witnessKey.Public().(ed25519.PublicKey))}}
	for form, statement := range bothForms(t, carried, checkpointKeyOf(t, p)) {
		asOf["checkpoint"] = hex.EncodeToString(statement)
		file[shAnchorWitnessExtension] = map[string]any{"witnesses": []any{receiptEntry(t, c.endpoint, statement, c.witnessKey, *c.now)}}
		raw, err := json.Marshal(file)
		require.NoError(t, err)
		who, when, why := cardWitnessedAt(cli.BytesDigest(statement), raw, trusted)
		assert.Empty(t, why, form)
		assert.NotEmpty(t, who, form)
		assert.True(t, when.Equal(*c.now), "%s: %s", form, when)
	}
}
