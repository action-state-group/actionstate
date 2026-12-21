package deal

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/agent-action-capsule/go/controllerbinding"
	"github.com/action-state-group/agent-action-capsule/go/evidencerequest"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/evidencebook/deal/go/dealprofile/xdealv1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// selectedKey is the selected profile's record key.
func selectedKey(t *testing.T) ed25519.PrivateKey {
	t.Helper()
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	k, err := cli.PrivateKey(p.Signing)
	require.NoError(t, err)
	return k
}

func jcs(t *testing.T, v any) []byte {
	t.Helper()
	data, err := evidencerequest.EncodeJCS(v)
	require.NoError(t, err)
	return data
}

// bindingFile writes a same_controller_asserted record over two keys, signed
// by both, valid from 2020 to 2099, and returns its path and the record.
func bindingFile(t *testing.T, a, b ed25519.PrivateKey) (string, map[string]any) {
	t.Helper()
	keys := []ed25519.PrivateKey{a, b}
	id := func(k ed25519.PrivateKey) string { return hex.EncodeToString(k.Public().(ed25519.PublicKey)) }
	if id(keys[0]) > id(keys[1]) {
		keys[0], keys[1] = keys[1], keys[0]
	}
	r := map[string]any{
		"binding_version": controllerbinding.Version, "claim": controllerbinding.ClaimSameController,
		"method": controllerbinding.MethodDualSignature, "keys": []any{id(keys[0]), id(keys[1])},
		"issued_at": "2020-01-01T00:00:00Z", "not_before": "2020-01-01T00:00:00Z",
		"not_after": "2099-01-01T00:00:00Z", "revocation": controllerbinding.RevocationMethod, "nonce": "n1",
	}
	sig := func(k ed25519.PrivateKey) string { return hex.EncodeToString(ed25519.Sign(k, jcs(t, r))) }
	r["sigs"] = []any{map[string]any{"key_id": id(keys[0]), "sig": sig(keys[0])}, map[string]any{"key_id": id(keys[1]), "sig": sig(keys[1])}}
	path := filepath.Join(t.TempDir(), "binding.json")
	require.NoError(t, os.WriteFile(path, jcs(t, r), 0o600))
	return path, r
}

// revocationFile writes a revocation of binding by key k at the time at.
func revocationFile(t *testing.T, k ed25519.PrivateKey, binding map[string]any, at time.Time) string {
	t.Helper()
	unsigned := map[string]any{}
	for name, v := range binding {
		if name != "sigs" {
			unsigned[name] = v
		}
	}
	s := map[string]any{"revocation_version": controllerbinding.RevocationVersion, "binding": evidencerequest.Digest(jcs(t, unsigned)),
		"key_id": hex.EncodeToString(k.Public().(ed25519.PublicKey)), "revoked_at": at.UTC().Format(time.RFC3339)}
	s["sig"] = hex.EncodeToString(ed25519.Sign(k, jcs(t, s)))
	path := filepath.Join(t.TempDir(), "revocation.json")
	require.NoError(t, os.WriteFile(path, jcs(t, s), 0o600))
	return path
}

// A party's deal receive of a ruling says when it was stamped, from the
// adjudicator's receipts from a witness the agreement names, and labels it
// "not independent (shared operator)" when a binding, the party's own or
// the push's, ties the adjudicator's key to a party's at that time. Only
// the party's own revocation counts; with no named receipt the time is
// "unknown" and nothing is labeled (#780, #819).
func TestARulingIsLabeledNotIndependentByABinding(t *testing.T) {
	public, wkey, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	keyID := hex.EncodeToString(public)
	endpoint, _ := countingWitness(t)
	adj := newAdjudicatorSide(t)
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	p.Checkpoint.Endpoint, p.Checkpoint.PublicKey = endpoint, keyID
	require.NoError(t, cli.SaveProfile(p, true))
	adjKey := selectedKey(t)
	h := agreedBoth(t, func(k string) string {
		o := strings.Replace(disputeOffer(k, "auto:twin"), `"key_id": "adjudicator-key"`, `"key_id": "`+adj.party.signer+`"`, 1)
		return strings.Replace(o, `"witnesses": []`, `"witnesses": [{"key_id": "`+keyID+`"}]`, 1)
	})
	h.buyer.act(t)
	buyerKey := selectedKey(t)
	dispute := filepath.Join(t.TempDir(), "dispute.json")
	dealRun(t, "dispute", "--deal", h.dealID, "--row", "paid_as_agreed", "--out", dispute)
	buyerCopy := adjudicatorCopy(t, h.buyer, h.dealID)

	adj.act(t)
	ruling := filepath.Join(t.TempDir(), "ruling.json")
	args := []string{"ruling", "--deal", h.dealID, "--row", "paid_as_agreed", "--value", "met", "--against", "seller", "--offer", h.offerFile, "--final",
		"--dispute", dispute, "--copy", buyerCopy, "--out", ruling}
	dealRun(t, args...)
	// Before any witness receipt: the seller takes the ruling, whose time is
	// unknown, and nothing is labeled.
	h.seller.act(t)
	early := dealRun(t, "receive", ruling)
	assert.Equal(t, stampedAtUnknown, early["stamped_at"])
	assert.NotContains(t, early, "independence")

	// The named witness registers the adjudicator's stamp; the ruling run
	// again writes the file with that receipt.
	adj.act(t)
	iat := cli.Clock().Add(time.Minute).UTC().Truncate(time.Second)
	witnessLastStamp(t, endpoint, wkey, iat)
	// A later stamp, which no witness registered, comes before the run
	// again: the file keeps the earlier, registered stamp.
	clockAt(t, cli.Clock().Add(72*time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	assert.Equal(t, false, dealRun(t, args...)["sealed"])
	var push v1Push
	require.NoError(t, json.Unmarshal(mustRead(t, ruling), &push))
	require.Len(t, push.WitnessReceipts, 1)

	// The time counts only from a proof of this ruling's case book, by the
	// adjudicator, at a size that covers the ruling.
	read, err := xdealv1.VerifyBook(push.Record)
	require.NoError(t, err)
	ag := &xdealv1.AgreeBody{Adjudicator: xdealv1.Some(xdealv1.Adjudicator{KeyID: adj.party.signer}), Witnesses: []xdealv1.Witness{{KeyID: keyID}}}
	assert.Equal(t, iat, rulingStampedAt(push, ag, &read))
	later := read
	later.Seq = read.Seq + 1
	assert.True(t, rulingStampedAt(push, ag, &later).IsZero(), "a stamp from before the ruling")
	other := read
	other.LogID = "case/" + strings.Repeat("0", 32)
	assert.True(t, rulingStampedAt(push, ag, &other).IsZero(), "a stamp of another log")
	notAdj := *ag
	notAdj.Adjudicator = xdealv1.Some(xdealv1.Adjudicator{KeyID: strings.Repeat("ab", 32)})
	assert.True(t, rulingStampedAt(push, &notAdj, &read).IsZero(), "a stamp by another key")
	unnamed := *ag
	unnamed.Witnesses = []xdealv1.Witness{{KeyID: strings.Repeat("cd", 32)}}
	assert.True(t, rulingStampedAt(push, &unnamed, &read).IsZero(), "a receipt from a witness the agreement does not name")

	// The buyer brings a binding between the adjudicator's key and its own.
	binding, record := bindingFile(t, adjKey, buyerKey)
	h.buyer.act(t)
	labeled := dealRun(t, "receive", ruling, "--binding", binding)
	assert.Equal(t, iat.Format(time.RFC3339), labeled["stamped_at"])
	assert.Equal(t, xdealv1.NotIndependentSharedOperator, labeled["independence"])
	// Without it, nothing: there is no positive state.
	plain := dealRun(t, "receive", ruling)
	assert.Equal(t, iat.Format(time.RFC3339), plain["stamped_at"])
	assert.NotContains(t, plain, "independence")
	// A revocation the buyer gives, dated before the stamp, removes it; one
	// dated after does not.
	before := revocationFile(t, adjKey, record, iat.Add(-time.Hour))
	assert.NotContains(t, dealRun(t, "receive", ruling, "--binding", binding, "--revocation", before), "independence")
	after := revocationFile(t, adjKey, record, iat.Add(time.Hour))
	assert.Equal(t, xdealv1.NotIndependentSharedOperator, dealRun(t, "receive", ruling, "--binding", binding, "--revocation", after)["independence"])

	// A binding the adjudicator delivers in its own push counts too.
	adj.act(t)
	withBinding := append(append([]string{}, args[:len(args)-2]...), "--binding", binding, "--out", filepath.Join(t.TempDir(), "ruling-b.json"))
	pushed := dealRun(t, withBinding...)["file"].(string)
	h.seller.act(t)
	assert.Equal(t, xdealv1.NotIndependentSharedOperator, dealRun(t, "receive", pushed)["independence"])

	// --binding goes with a ruling only.
	assert.Contains(t, v1Err(t, "receive", dispute, "--binding", binding), "go with a ruling")
}

// An adjudicator whose key is a party's key is labeled even when no witness
// receipt gives a stamped time: one key is one operator at every time
// (Sherlock2 and the twin on #822).
func TestARulingByAPartysOwnKeyIsLabeledWithNoStampedTime(t *testing.T) {
	var sellerSeed string
	h := agreedBoth(t, func(k string) string {
		return strings.Replace(disputeOffer(k, "auto:twin"), `"key_id": "adjudicator-key"`, `"key_id": "`+k+`"`, 1)
	})
	h.seller.act(t)
	sp, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	sellerSeed = sp.Signing.File
	require.NotEmpty(t, sellerSeed)
	h.buyer.act(t)
	dispute := filepath.Join(t.TempDir(), "dispute.json")
	dealRun(t, "dispute", "--deal", h.dealID, "--row", "paid_as_agreed", "--out", dispute)
	buyerCopy := adjudicatorCopy(t, h.buyer, h.dealID)

	// The adjudicator's home, made with the seller's record key for both.
	dealTestEnv(t, t.TempDir())
	out, err := invoke(t, "", "deal", "init", "--profile", "deal", "--dir", filepath.Join(t.TempDir(), "adj"), "--no-witness",
		"--signing-key-file", sellerSeed, "--checkpoint-key-file", sellerSeed)
	require.NoError(t, err, out)
	dealRun(t, "set-version", "x-deal-v1", "--migrate")
	adj := v1Side{party: thisDealParty(t)}
	require.Equal(t, h.seller.party.signer, adj.party.signer)
	ruling := filepath.Join(t.TempDir(), "ruling.json")
	dealRun(t, "ruling", "--deal", h.dealID, "--row", "paid_as_agreed", "--value", "met", "--against", "none", "--final",
		"--dispute", dispute, "--copy", buyerCopy, "--out", ruling)

	h.buyer.act(t)
	got := dealRun(t, "receive", ruling)
	assert.Equal(t, stampedAtUnknown, got["stamped_at"])
	assert.Equal(t, xdealv1.NotIndependentSharedOperator, got["independence"])
}

// A stamp covers a ruling by the book's entry count, never by its MMR size:
// at two entries the MMR size is 3, so a stamp from before the third ruling
// must not time it, on either side (#822 review).
func TestARulingIsTimedOnlyByAStampThatCoversIt(t *testing.T) {
	public, wkey, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	keyID := hex.EncodeToString(public)
	endpoint, _ := countingWitness(t)
	adj := newAdjudicatorSide(t)
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	p.Checkpoint.Endpoint, p.Checkpoint.PublicKey = endpoint, keyID
	require.NoError(t, cli.SaveProfile(p, true))
	h := agreedBoth(t, func(k string) string {
		o := strings.Replace(disputeOffer(k, "auto:twin"), `"key_id": "adjudicator-key"`, `"key_id": "`+adj.party.signer+`"`, 1)
		return strings.Replace(o, `"witnesses": []`, `"witnesses": [{"key_id": "`+keyID+`"}]`, 1)
	})
	h.buyer.act(t)
	dispute := filepath.Join(t.TempDir(), "dispute.json")
	dealRun(t, "dispute", "--deal", h.dealID, "--row", "paid_as_agreed", "--out", dispute)
	buyerCopy := adjudicatorCopy(t, h.buyer, h.dealID)

	adj.act(t)
	rule := func(value string, final bool) string {
		out := filepath.Join(t.TempDir(), value+".json")
		args := []string{"ruling", "--deal", h.dealID, "--row", "paid_as_agreed", "--value", value, "--against", "none",
			"--dispute", dispute, "--copy", buyerCopy, "--out", out}
		if final {
			args = append(args, "--final")
		}
		dealRun(t, args...)
		return out
	}
	rule("met", false)
	second := rule("not_met", false)
	// The named witness registers the stamp at two entries; the second
	// ruling's file, written again, carries that stamp and its receipt.
	witnessLastStamp(t, endpoint, wkey, cli.Clock().Add(time.Minute).UTC().Truncate(time.Second))
	dealRun(t, "ruling", "--deal", h.dealID, "--row", "paid_as_agreed", "--value", "not_met", "--against", "none",
		"--dispute", dispute, "--copy", buyerCopy, "--out", second)
	var early v1Push
	require.NoError(t, json.Unmarshal(mustRead(t, second), &early))
	require.Len(t, early.WitnessReceipts, 1)
	v, err := evidencebook.VerifyStampProof(*early.StampProof)
	require.NoError(t, err)
	require.Equal(t, uint64(2), v.BookCheckpoint.Entries)
	require.Equal(t, uint64(3), v.BookCheckpoint.TreeSize, "two entries are an MMR of size 3")

	third := rule("met", true)
	var push v1Push
	require.NoError(t, json.Unmarshal(mustRead(t, third), &push))
	got, err := evidencebook.VerifyStampProof(*push.StampProof)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, got.BookCheckpoint.Entries, uint64(3), "the third ruling's file carries a stamp that covers it")
	read, err := xdealv1.VerifyBook(push.Record)
	require.NoError(t, err)
	require.Equal(t, uint64(3), read.Seq)
	// The third ruling with the earlier stamp's proof and receipt: no time.
	forged := push
	forged.StampProof, forged.WitnessReceipts = early.StampProof, early.WitnessReceipts
	ag := &xdealv1.AgreeBody{Adjudicator: xdealv1.Some(xdealv1.Adjudicator{KeyID: adj.party.signer}), Witnesses: []xdealv1.Witness{{KeyID: keyID}}}
	assert.True(t, rulingStampedAt(forged, ag, &read).IsZero(), "a stamp from before the ruling, whose MMR size equals its position")
}
