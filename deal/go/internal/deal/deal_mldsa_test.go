// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"crypto/ed25519"
	"crypto/mldsa"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/agent-action-capsule/go/envelope"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	emit "github.com/action-state-group/capsule-evidence/go"
	"github.com/fxamacker/cbor/v2"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/internal/plugin/recordkey"
)

// mldsaCOSEKey is an ML-DSA-65 key as trusted_cose_keys writes it.
func mldsaCOSEKey(t *testing.T, public []byte) string {
	t.Helper()
	mode, err := cbor.CoreDetEncOptions().EncMode()
	require.NoError(t, err)
	encoded, err := mode.Marshal(map[int]any{1: 7, 3: -49, -1: public})
	require.NoError(t, err)
	return hex.EncodeToString(encoded)
}

// trustCOSE adds keys to the current profile's trusted_cose_keys.
func trustCOSE(t *testing.T, keys ...string) {
	t.Helper()
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	p.TrustedCOSEKeys = append(p.TrustedCOSEKeys, keys...)
	require.NoError(t, cli.SaveProfile(p, true))
}

// newMLDSASide is newV1Side with a store `deal init --record-key ml-dsa-65`
// made, so its records are signed with the key that init made and listed.
func newMLDSASide(t *testing.T) (v1Side, string) {
	t.Helper()
	dealTestEnv(t, t.TempDir())
	dir := filepath.Join(t.TempDir(), "deal")
	legacyInit(t)
	out, err := invoke(t, "", "deal", "init", "--profile", "deal", "--dir", dir, "--no-witness", "--materiality", neutralMateriality, "--record-key", "ml-dsa-65")
	require.NoError(t, err, out)
	legacyV0(t)
	dealRun(t, "set-version", "x-deal-v1", "--migrate")
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	require.Len(t, p.TrustedCOSEKeys, 1)
	public, err := recordkey.PublicKey(dir)
	require.NoError(t, err)
	party := thisDealParty(t)
	party.signer = hex.EncodeToString(public.Bytes())
	return v1Side{party: party}, p.TrustedCOSEKeys[0]
}

// agreedMLDSA runs offer and both agreements between a side whose records an
// ML-DSA key signs and an Ed25519 side, the ML-DSA side offering or accepting.
func agreedMLDSA(t *testing.T, mldsaOffers bool) *handshakeV1 {
	t.Helper()
	h := &handshakeV1{}
	var key string
	if mldsaOffers {
		h.seller = newV1Side(t)
		h.buyer, key = newMLDSASide(t)
		h.seller.act(t)
		trustCOSE(t, key)
	} else {
		h.seller, key = newMLDSASide(t)
		h.buyer = newV1Side(t)
		trustCOSE(t, key)
	}
	h.buyer.act(t)
	h.offerFile = filepath.Join(t.TempDir(), "offer.json")
	res := dealRun(t, "offer", "--input", writeJSON(t, oneForum(h.seller.party.signer)), "--out", h.offerFile)
	h.dealID, h.offer = res["deal_id"].(string), res["offer"].(string)
	h.seller.act(t)
	got := dealRun(t, "receive", h.offerFile)
	require.Equal(t, "kept, and counted", got["record"], "%v", got)
	h.sellerAgree = filepath.Join(t.TempDir(), "agreement.json")
	dealRun(t, "agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", h.sellerAgree)
	h.buyer.act(t)
	dealRun(t, "receive", h.sellerAgree)
	h.buyerAgr = filepath.Join(t.TempDir(), "buyer-agreement.json")
	dealRun(t, "agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", h.buyerAgr)
	h.seller.act(t)
	dealRun(t, "receive", h.buyerAgr)
	return h
}

// A deal between an ML-DSA side and an Ed25519 side runs from the offer
// through an act and a dispute to a report each side exports and verifies,
// whichever side offers.
func TestAnMLDSADealRunsEndToEnd(t *testing.T) {
	for name, mldsaOffers := range map[string]bool{"ML-DSA offers": true, "ML-DSA accepts": false} {
		t.Run(name, func(t *testing.T) {
			h := agreedMLDSA(t, mldsaOffers)

			h.buyer.act(t)
			dispute := filepath.Join(t.TempDir(), "dispute.json")
			dealRun(t, "dispute", "--deal", h.dealID, "--row", "paid_as_agreed", "--out", dispute)
			h.seller.act(t)
			got := dealRun(t, "receive", dispute)
			assert.Equal(t, "kept, and counted", got["record"], "%v", got)
			statement := filepath.Join(t.TempDir(), "statement.json")
			dealRun(t, "statement", "--deal", h.dealID, "--statement", "paid_as_agreed=met", "--out", statement)
			h.buyer.act(t)
			dealRun(t, "receive", statement)

			for side, v := range map[string]v1Side{"buyer": h.buyer, "seller": h.seller} {
				v.act(t)
				clockAt(t, cli.Clock().Add(72*time.Hour))
				require.Equal(t, "ticked", dealRun(t, "tick")["state"], side)
				pair := filepath.Join(t.TempDir(), "report.json")
				sealed := dealRun(t, "report", "--deal", h.dealID, "--read-only=false", "--out", pair)
				require.NotEmpty(t, sealed["sealed_report"], side)
				bundle := filepath.Join(t.TempDir(), "bundle.json")
				dealRun(t, "report", "--deal", h.dealID, "--bundle", bundle)
				out, err := invoke(t, "", "--profile", "deal", "verify", "--bundle", bundle)
				require.NoError(t, err, "%s: %s", side, out)
				assert.Contains(t, out, `"verdict":"VALID"`, side)
			}
		})
	}
}

// mldsaOffer is a deal offer addressed to no key, to a new file.
func mldsaOffer(t *testing.T) []string {
	t.Helper()
	return []string{"offer", "--input", writeJSON(t, v1OfferInput), "--out", filepath.Join(t.TempDir(), "offer.json")}
}

func removeKeyFiles(t *testing.T, names ...string) {
	t.Helper()
	dir := filepath.Dir(v1Profile(t).Connection.Database)
	for _, name := range names {
		require.NoError(t, os.Remove(filepath.Join(dir, name)))
	}
}

// A store with only its public record key reads and does not write: a missing
// seed is refused, never answered with the Ed25519 key.
func TestAnMLDSAStoreWithoutItsSeedDoesNotWrite(t *testing.T) {
	newMLDSASide(t)
	dealRun(t, mldsaOffer(t)...)
	removeKeyFiles(t, recordkey.SeedFile)
	assert.Contains(t, v1Err(t, mldsaOffer(t)...), recordkey.SeedFile)
	out, err := invoke(t, "", "--profile", "deal", "deal", "list")
	require.NoError(t, err, out)
}

// An ML-DSA key the profile does not list writes nothing.
func TestAnUnlistedRecordKeyDoesNotWrite(t *testing.T) {
	newMLDSASide(t)
	p := v1Profile(t)
	p.TrustedCOSEKeys = nil
	require.NoError(t, cli.SaveProfile(p, true))
	assert.Contains(t, v1Err(t, mldsaOffer(t)...), "trusted_cose_keys")
}

// A store that lost both key files does not read as an Ed25519 one, even when
// all it holds is an offer, which only the journal has.
func TestAStoreThatLostItsKeyFilesDoesNotSignWithEd25519(t *testing.T) {
	newMLDSASide(t)
	dealRun(t, mldsaOffer(t)...)
	removeKeyFiles(t, recordkey.File, recordkey.SeedFile)
	assert.Contains(t, v1Err(t, mldsaOffer(t)...), recordkey.File)
}

// The same loss is found in a deal's book when an earlier book of the shelf is
// an Ed25519 one.
func TestALostKeyIsFoundInALaterBook(t *testing.T) {
	h := agreedMLDSA(t, true)
	h.buyer.act(t)
	removeKeyFiles(t, recordkey.File, recordkey.SeedFile)
	assert.Contains(t, v1Err(t, mldsaOffer(t)...), recordkey.File)
}

// Re-running an offer before it is delivered returns the stored pair, since an
// ML-DSA signature differs on every signing; with the pair lost, the record
// cannot be rebuilt and the run is refused.
func TestARerunOfAnMLDSAOfferReturnsTheStoredPair(t *testing.T) {
	newMLDSASide(t)
	input := writeJSON(t, v1OfferInput)
	first := filepath.Join(t.TempDir(), "offer.json")
	run := func(out string) (string, error) {
		return invoke(t, "", "--profile", "deal", "deal", "offer", "--input", input, "--out", out)
	}
	_, err := run(first)
	require.NoError(t, err)
	_, err = openWritableDB(t).Exec(`UPDATE deal_sent SET state=?, written=0`, sentSealed)
	require.NoError(t, err)
	again := filepath.Join(t.TempDir(), "again.json")
	out, err := run(again)
	require.NoError(t, err, out)
	assert.Equal(t, string(mustRead(t, first)), string(mustRead(t, again)))

	_, err = openWritableDB(t).Exec(`UPDATE deal_sent SET state=?, pair=NULL, written=0`, sentSealing)
	require.NoError(t, err)
	_, err = run(filepath.Join(t.TempDir(), "lost.json"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "was sealed but its file was not made")
}

// An ML-DSA deal's bundle verifies with the signer's key, and not with another
// key or none. A report section whose public key is removed or replaced fails.
func TestAnMLDSABundleNeedsItsSignersKey(t *testing.T) {
	h := agreedMLDSA(t, true)
	h.buyer.act(t)
	clockAt(t, cli.Clock().Add(72*time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	bundle := filepath.Join(t.TempDir(), "bundle.json")
	dealRun(t, "report", "--deal", h.dealID, "--bundle", bundle)
	listed := v1Profile(t).TrustedCOSEKeys
	verify := func(path string) string {
		out, _ := invoke(t, "", "--profile", "deal", "verify", "--bundle", path)
		return out
	}
	assert.Contains(t, verify(bundle), `"verdict":"VALID"`)

	other, err := recordkey.Create(t.TempDir())
	require.NoError(t, err)
	for name, keys := range map[string][]string{"another key": {mldsaCOSEKey(t, other)}, "no key": nil} {
		p := v1Profile(t)
		p.TrustedCOSEKeys = keys
		require.NoError(t, cli.SaveProfile(p, true))
		assert.NotContains(t, verify(bundle), `"verdict":"VALID"`, name)
	}
	p := v1Profile(t)
	p.TrustedCOSEKeys = listed
	require.NoError(t, cli.SaveProfile(p, true))

	var value map[string]any
	require.NoError(t, json.Unmarshal(mustRead(t, bundle), &value))
	section := value["extensions"].(map[string]any)["x-deal-report/v0"].(map[string]any)
	require.Contains(t, section, "public_key")
	for name, replacement := range map[string]any{"removed": nil, "replaced": hex.EncodeToString(other)} {
		if replacement == nil {
			delete(section, "public_key")
		} else {
			section["public_key"] = replacement
		}
		raw, err := json.Marshal(value)
		require.NoError(t, err)
		changed := filepath.Join(t.TempDir(), "changed.json")
		require.NoError(t, os.WriteFile(changed, raw, 0o600))
		assert.NotContains(t, verify(changed), `"verdict":"VALID"`, name)
	}

	// The page carries the profile's keys and says its writer supplied them (#2566).
	page := filepath.Join(t.TempDir(), "page.html")
	dealRun(t, "report", "--deal", h.dealID, "--html", page)
	assert.Contains(t, string(mustRead(t, page)), `candidateKeysSource: "page"`)

	// A trusted key no record names stays out of the page.
	p.TrustedCOSEKeys = append([]string{mldsaCOSEKey(t, other)}, listed...)
	require.NoError(t, cli.SaveProfile(p, true))
	both := filepath.Join(t.TempDir(), "both.html")
	dealRun(t, "report", "--deal", h.dealID, "--html", both)
	assert.Equal(t, strings.Count(string(mustRead(t, page)), `"alg":-49,"crv"`), strings.Count(string(mustRead(t, both)), `"alg":-49,"crv"`))

	// With another key or none the page is refused and no file is written.
	for name, keys := range map[string][]string{"another key": {mldsaCOSEKey(t, other)}, "no key": nil} {
		p.TrustedCOSEKeys = keys
		require.NoError(t, cli.SaveProfile(p, true))
		refused := filepath.Join(t.TempDir(), "refused.html")
		_, err := invoke(t, "", "--profile", "deal", "deal", "report", "--deal", h.dealID, "--html", refused)
		require.Error(t, err, name)
		assert.NoFileExists(t, refused, name)

		// The page writers' own refusal, over the same records and keys.
		err = refuseMLDSAPage(withPageKeys(t.Context(), keys), value)
		require.ErrorContains(t, err, "the ML-DSA signatures on these records could not be verified with the keys in the profile's trusted_cose_keys", name)
		assert.ErrorContains(t, err, "because it replaces the list", name)
	}
}

// A record signed with ML-DSA-87 is checked by the plugin's own signature
// reads with its key, and not with another or none.
func TestThePluginReadsAnMLDSA87Record(t *testing.T) {
	signer := func() (emit.SigningIdentity, []byte) {
		key, err := mldsa.GenerateKey(mldsa.MLDSA87())
		require.NoError(t, err)
		identity, err := emit.NewMLDSA87SigningIdentity(key)
		require.NoError(t, err)
		return identity, key.PublicKey().Bytes()
	}
	identity, public := signer()
	_, other := signer()
	sealed, err := cli.SealWith(cli.Request{Version: "capsule-seal-request/v1", Capsule: emit.Input{
		ActionID: "mldsa87", ActionType: emit.ActionTypeFYI, Operator: "o", Developer: "d", Timestamp: time.Date(2026, 9, 27, 0, 0, 0, 0, time.UTC),
	}, Payload: []byte(`{"a":1}`)}, identity)
	require.NoError(t, err)
	var record map[string]any
	require.NoError(t, json.Unmarshal(sealed.Capsule, &record))
	record["signature"] = hex.EncodeToString(sealed.ProducerEnvelope)
	record["key_id"] = hex.EncodeToString(envelope.ProtectedKID(sealed.ProducerEnvelope))

	key, ok := verifiedProducerKey(record, public)
	require.True(t, ok)
	assert.Equal(t, hex.EncodeToString(public), key)
	assert.True(t, signedBy(record, sealed.CapsuleID, hex.EncodeToString(public)))
	for name, wrong := range map[string][]byte{"another key": other, "no key": nil} {
		_, ok = verifiedProducerKey(record, wrong)
		assert.False(t, ok, name)
	}
	assert.False(t, signedBy(record, sealed.CapsuleID, hex.EncodeToString(other)))
	assert.True(t, isRecordKeyHex(hex.EncodeToString(public)))
	assert.False(t, isRecordKeyHex("ab"))
}

// An Ed25519 record does not pass as an ML-DSA key's: its envelope verifies
// under the key it carries, which is not the key asked for.
func TestAnEd25519RecordIsNotAnMLDSAKeys(t *testing.T) {
	_, key, err := ed25519.GenerateKey(nil)
	require.NoError(t, err)
	sealed, err := cli.Seal(cli.Request{Version: "capsule-seal-request/v1", Capsule: emit.Input{
		ActionID: "ed25519", ActionType: emit.ActionTypeFYI, Operator: "o", Developer: "d", Timestamp: time.Date(2026, 9, 27, 0, 0, 0, 0, time.UTC),
	}, Payload: []byte(`{"a":1}`)}, key)
	require.NoError(t, err)
	var record map[string]any
	require.NoError(t, json.Unmarshal(sealed.Capsule, &record))
	record["signature"] = hex.EncodeToString(sealed.ProducerEnvelope)
	record["key_id"] = hex.EncodeToString(envelope.ProtectedKID(sealed.ProducerEnvelope))
	public, err := recordkey.Create(t.TempDir())
	require.NoError(t, err)

	assert.False(t, signedBy(record, sealed.CapsuleID, hex.EncodeToString(public)))
	_, ok := verifiedProducerKey(record, public)
	assert.False(t, ok)
}

// The store itself says it signs with ML-DSA: losing both key files and the
// profile's trusted_cose_keys does not turn it into an Ed25519 store.
func TestAStoreThatLostItsKeysAndTheirTrustDoesNotWrite(t *testing.T) {
	newMLDSASide(t)
	dealRun(t, mldsaOffer(t)...)
	removeKeyFiles(t, recordkey.File, recordkey.SeedFile)
	p := v1Profile(t)
	p.TrustedCOSEKeys = nil
	require.NoError(t, cli.SaveProfile(p, true))
	assert.Contains(t, v1Err(t, mldsaOffer(t)...), recordkey.File)
}

// An Ed25519 store with a window that lists another party's ML-DSA key to
// verify with still writes.
func TestAWindowedEd25519StoreThatTrustsAnMLDSAKeyWrites(t *testing.T) {
	dealTestEnv(t, t.TempDir())
	out, err := invoke(t, "", "deal", "init", "--profile", "deal", "--dir", filepath.Join(t.TempDir(), "deal"), "--no-witness", "--materiality", neutralMateriality, "--window", "month")
	require.NoError(t, err, out)
	public, err := recordkey.Create(t.TempDir())
	require.NoError(t, err)
	trustCOSE(t, mldsaCOSEKey(t, public))
	dealRun(t, mldsaOffer(t)...)
	dealRun(t, mldsaOffer(t)...)
}

// deal init sets up no store around a record key, and writes nothing.
func TestDealInitRefusesADirectoryWithARecordKey(t *testing.T) {
	dealTestEnv(t, t.TempDir())
	dir := t.TempDir()
	_, err := recordkey.Create(dir)
	require.NoError(t, err)
	_, err = invoke(t, "", "deal", "init", "--profile", "deal", "--dir", dir, "--no-witness", "--materiality", neutralMateriality)
	require.ErrorIs(t, err, cli.ErrInput)
	assert.NoFileExists(t, filepath.Join(dir, "signing.seed"))
}

// An ML-DSA store's report needs its record seed, not the Ed25519 signing key.
func TestAnMLDSAReportNeedsNoEd25519SigningKey(t *testing.T) {
	h := agreedMLDSA(t, true)
	h.buyer.act(t)
	clockAt(t, cli.Clock().Add(72*time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	p := v1Profile(t)
	p.Signing = cli.Secret{}
	require.NoError(t, cli.SaveProfile(p, true))
	sealed := dealRun(t, "report", "--deal", h.dealID, "--read-only=false", "--out", filepath.Join(t.TempDir(), "report.json"))
	assert.NotEmpty(t, sealed["sealed_report"])
}

// A bundle of ML-DSA records is refused where no key verifies them.
func TestAnMLDSABundleWithNoKeyIsRefused(t *testing.T) {
	h := agreedMLDSA(t, true)
	h.buyer.act(t)
	clockAt(t, cli.Clock().Add(72*time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	bundle := filepath.Join(t.TempDir(), "bundle.json")
	dealRun(t, "report", "--deal", h.dealID, "--bundle", bundle)
	value, err := cli.DecodeBundleJSON(mustRead(t, bundle))
	require.NoError(t, err)
	keys, err := cli.ParseCOSEKeys(v1Profile(t).TrustedCOSEKeys)
	require.NoError(t, err)
	assert.NoError(t, verifyProducedWith(value, true, keys))
	assert.Error(t, verifyProducedWith(value, true, nil))
}

// verify's own --trusted-cose-key reaches the plugin's reader.
func TestVerifyReadsTheTrustedCOSEKeyFlag(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	public, err := recordkey.Create(t.TempDir())
	require.NoError(t, err)
	c := &cobra.Command{}
	c.Flags().StringSlice("trusted-cose-key", nil, "")
	c.Flags().String("profile", "", "")
	require.NoError(t, c.Flags().Set("trusted-cose-key", mldsaCOSEKey(t, public)))
	keys, err := verifyCOSEKeys(c)
	require.NoError(t, err)
	require.Len(t, keys, 1)
	assert.Equal(t, public, []byte(keys[0].Pub))
}

// An x-deal-v0 deal on an ML-DSA store exports no report, and the refusal
// appends nothing.
func TestAnMLDSAStoreExportsNoV0Report(t *testing.T) {
	dealFixture(t)
	p := v1Profile(t)
	public, err := recordkey.Create(filepath.Dir(p.Connection.Database))
	require.NoError(t, err)
	trustCOSE(t, mldsaCOSEKey(t, public))
	id := dealRun(t, "open", "--input", writeJSON(t, v0BuyerOpen))["deal_id"].(string)
	bundle := filepath.Join(t.TempDir(), "bundle.json")
	assert.Contains(t, v1Err(t, "report", "--deal", id, "--bundle", bundle), "cannot be signed with an ML-DSA record key")
	assert.NoFileExists(t, bundle)
}

// Another record key restored over the store's own does not write, even when
// the profile lists it.
func TestAStoreRefusesAnotherRecordKey(t *testing.T) {
	newMLDSASide(t)
	dealRun(t, mldsaOffer(t)...)
	var first string
	require.NoError(t, openWritableDB(t).QueryRow(`SELECT key_id FROM deal_record_key`).Scan(&first))
	removeKeyFiles(t, recordkey.File, recordkey.SeedFile)
	public, err := recordkey.Create(filepath.Dir(v1Profile(t).Connection.Database))
	require.NoError(t, err)
	trustCOSE(t, mldsaCOSEKey(t, public))
	identity, err := recordkey.Identity(filepath.Dir(v1Profile(t).Connection.Database), false)
	require.NoError(t, err)
	refused := v1Err(t, mldsaOffer(t)...)
	assert.Contains(t, refused, "this store's records are signed with key "+first)
	assert.Contains(t, refused, "holds ML-DSA key "+hex.EncodeToString(identity.KeyID()))
}

// A read session signs no report with the Ed25519 key on an ML-DSA store that
// lost its key files.
func TestAReadSessionDoesNotSignAfterTheKeysAreLost(t *testing.T) {
	newMLDSASide(t)
	dealRun(t, mldsaOffer(t)...)
	removeKeyFiles(t, recordkey.File, recordkey.SeedFile)
	s, err := openDealStoreRead(t.Context(), v1Profile(t))
	require.NoError(t, err)
	defer func() { require.NoError(t, s.close()) }()
	_, err = s.recordSigningIdentity()
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, cli.SafeError(err), recordkey.File)
}

// `deal init --record-key ml-dsa-65` makes the store's record key, lists it in
// the profile and seals under it; a failed init leaves no key behind, and an
// orphan seed is finished only when ML-DSA-65 is named.
func TestDealInitMakesAnMLDSARecordKey(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var notice bytes.Buffer
	old := dealNoticeOut
	dealNoticeOut = &notice
	t.Cleanup(func() { dealNoticeOut = old })
	var printed bytes.Buffer
	init := func(name, dir string, more ...string) error {
		printed.Reset()
		cmd := dealInitCommand()
		cmd.SetOut(&printed)
		cmd.Flags().String("profile", "", "")
		cmd.SetArgs(append([]string{"--profile", name, "--dir", dir, "--no-witness"}, more...))
		cmd.SetContext(t.Context())
		return cmd.Execute()
	}

	for _, window := range []string{"none", "day"} {
		dir := t.TempDir()
		require.NoError(t, init("pq-"+window, dir, "--record-key", "ml-dsa-65", "--window", window))
		p, err := cli.LoadProfile("pq-" + window)
		require.NoError(t, err)
		data, err := os.ReadFile(filepath.Join(dir, recordkey.File))
		require.NoError(t, err)
		var doc recordkey.Doc
		require.NoError(t, json.Unmarshal(data, &doc))
		assert.Equal(t, []string{doc.COSEKey}, p.TrustedCOSEKeys)
		// The printed key is the one an offer names (actionstate#3092).
		var out struct {
			PublicKey string `json:"public_key"`
		}
		require.NoError(t, json.Unmarshal(printed.Bytes(), &out), printed.String())
		assert.Equal(t, doc.PublicKey, out.PublicKey)
	}
	assert.Contains(t, notice.String(), "signed with ML-DSA-65")

	dir := t.TempDir()
	require.NoError(t, init("ed", dir))
	p, err := cli.LoadProfile("ed")
	require.NoError(t, err)
	assert.Empty(t, p.TrustedCOSEKeys)
	assert.NoFileExists(t, filepath.Join(dir, recordkey.File))
	require.ErrorContains(t, init("ed-again", dir, "--record-key", "ml-dsa-65"), "fixed when it is created")
	assert.NoFileExists(t, filepath.Join(dir, recordkey.SeedFile))

	require.ErrorContains(t, init("bad", t.TempDir(), "--record-key", "rsa"), "--record-key must be")

	// A failure after the key is made takes the key files with it.
	dir = t.TempDir()
	require.Error(t, init("failed", dir, "--record-key", "ml-dsa-65", "--materiality", filepath.Join(dir, "none.json")))
	assert.NoFileExists(t, filepath.Join(dir, recordkey.File))
	assert.NoFileExists(t, filepath.Join(dir, recordkey.SeedFile))
	assert.NoFileExists(t, filepath.Join(dir, "signing.seed"))
	assert.NoFileExists(t, filepath.Join(dir, "checkpoint.seed"))

	// The same run again succeeds once the cause is gone.
	require.NoError(t, init("failed", dir, "--record-key", "ml-dsa-65", "--window", "day"))

	// So does a profile that cannot be saved, after the windowed store exists.
	profiles, err := cli.ProfilesDir()
	require.NoError(t, err)
	require.NoError(t, os.Chmod(profiles, 0o500))
	dir = t.TempDir()
	require.Error(t, init("unsaved", dir, "--record-key", "ml-dsa-65", "--window", "day"))
	require.NoError(t, os.Chmod(profiles, 0o700))
	for _, name := range []string{"signing.seed", "checkpoint.seed", "deal.db", recordkey.File, recordkey.SeedFile} {
		assert.NoFileExists(t, filepath.Join(dir, name))
	}
	require.NoError(t, init("unsaved", dir, "--record-key", "ml-dsa-65", "--window", "day"))

	// A file that was there before the failed run stays.
	dir = t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "deal.db-wal"), []byte("kept"), 0o600))
	require.Error(t, init("wal", dir, "--materiality", filepath.Join(dir, "none.json")))
	assert.FileExists(t, filepath.Join(dir, "deal.db-wal"))
	assert.NoFileExists(t, filepath.Join(dir, "signing.seed"))

	// A seed alone is refused, and kept.
	dir = t.TempDir()
	_, err = recordkey.Create(dir)
	require.NoError(t, err)
	require.NoError(t, os.Remove(filepath.Join(dir, recordkey.File)))
	require.ErrorContains(t, init("orphan", dir), "already holds a record key")
	require.ErrorContains(t, init("orphan", dir, "--record-key", "ml-dsa-65"), "already holds a record key")
	assert.FileExists(t, filepath.Join(dir, recordkey.SeedFile))
	assert.NoFileExists(t, filepath.Join(dir, "signing.seed"))
}
