// SPDX-License-Identifier: Apache-2.0

package book

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	emit "github.com/action-state-group/capsule-evidence/go"
	"github.com/fxamacker/cbor/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/evidencebook/internal/plugin/recordkey"
)

// mldsaProfile is a book profile whose store has an ML-DSA record key, listed
// in its trusted_cose_keys.
func mldsaProfile(t *testing.T) (cli.Profile, []byte) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	p, _ := bookProfile(t, "effects")
	public, err := recordkey.Create(p.Connection.Database)
	require.NoError(t, err)
	p.TrustedCOSEKeys = []string{coseKeyHex(t, public)}
	require.NoError(t, cli.SaveProfile(p, true))
	return p, public
}

// coseKeyHex is an ML-DSA-65 key as trusted_cose_keys writes it.
func coseKeyHex(t *testing.T, public []byte) string {
	t.Helper()
	mode, err := cbor.CoreDetEncOptions().EncMode()
	require.NoError(t, err)
	encoded, err := mode.Marshal(map[int]any{1: 7, 3: -49, -1: public})
	require.NoError(t, err)
	return hex.EncodeToString(encoded)
}

func appendOne(t *testing.T, p cli.Profile, id string) (evidencebook.Record, error) {
	t.Helper()
	opened, err := openBook(t.Context(), p, true)
	if err != nil {
		return evidencebook.Record{}, err
	}
	defer func() { require.NoError(t, opened.release()) }()
	record, err := opened.book.Append(t.Context(), evidencebook.Entry{
		RecordType: "exchange", EpistemicType: evidencebook.ObservedEvent,
		Correlation: evidencebook.Correlation{ExchangeID: id},
		Payloads:    [][]byte{[]byte(`{"id":"` + id + `"}`)},
	})
	return record, err
}

func assertSignedBy(t *testing.T, p cli.Profile, capsuleID string, public []byte) {
	t.Helper()
	originals, err := openBookOriginals(t.Context(), p, false)
	require.NoError(t, err)
	held, err := originals.Get(t.Context(), capsuleID)
	require.NoError(t, err)
	verified, err := emit.VerifyEnvelopeWithKeys(capsuleID, held.ProducerEnvelope, public)
	require.NoError(t, err)
	assert.Equal(t, public, []byte(verified.PublicKey))
}

func TestCreateRecordKeyKeepsItsKey(t *testing.T) {
	dir := t.TempDir()
	first, err := recordkey.Create(dir)
	require.NoError(t, err)
	again, err := recordkey.Create(dir)
	require.NoError(t, err)
	assert.Equal(t, first, again)
	// The file gives the key in the form a profile's trusted_cose_keys takes.
	data, err := os.ReadFile(filepath.Join(dir, recordkey.File))
	require.NoError(t, err)
	var doc recordkey.Doc
	require.NoError(t, json.Unmarshal(data, &doc))
	assert.Equal(t, coseKeyHex(t, first), doc.COSEKey)
	parsed, err := cli.ParseCOSEKeys([]string{doc.COSEKey})
	require.NoError(t, err)
	assert.Equal(t, first, []byte(parsed[0].Pub))
	info, err := os.Stat(filepath.Join(dir, recordkey.SeedFile))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	// A run stopped between the two files finishes with the seed it wrote.
	require.NoError(t, os.Remove(filepath.Join(dir, recordkey.File)))
	_, err = recordkey.Identity(dir, false)
	require.ErrorIs(t, err, cli.ErrInput, "a seed alone never reads as an Ed25519 store")
	again, err = recordkey.Create(dir)
	require.NoError(t, err)
	assert.Equal(t, first, again)

	// A lost seed is not replaced.
	require.NoError(t, os.Remove(filepath.Join(dir, recordkey.SeedFile)))
	_, err = recordkey.Create(dir)
	require.ErrorIs(t, err, cli.ErrInput)
	assert.NoFileExists(t, filepath.Join(dir, recordkey.SeedFile))
}

func TestRecordIdentityRefusals(t *testing.T) {
	identity, err := recordkey.Identity(t.TempDir(), false)
	require.NoError(t, err)
	assert.Nil(t, identity, "a store with no record key signs with Ed25519")

	dir, other := t.TempDir(), t.TempDir()
	_, err = recordkey.Create(dir)
	require.NoError(t, err)
	_, err = recordkey.Create(other)
	require.NoError(t, err)
	seed, err := os.ReadFile(filepath.Join(other, recordkey.SeedFile))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, recordkey.SeedFile), seed, 0o600))
	_, err = recordkey.Identity(dir, false)
	require.ErrorIs(t, err, cli.ErrInput, "another key's seed")

	for name, doc := range map[string]string{
		"not JSON":          `x`,
		"another algorithm": `{"algorithm":"ed25519","public_key":"00"}`,
		"a short key":       `{"algorithm":"ml-dsa-65","public_key":"00"}`,
	} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, recordkey.File), []byte(doc), 0o600))
		_, err = recordkey.Identity(dir, true)
		assert.ErrorIs(t, err, cli.ErrInput, name)
	}
}

func TestBookSignsWithItsMLDSARecordKey(t *testing.T) {
	p, public := mldsaProfile(t)
	first, err := appendOne(t, p, "one")
	require.NoError(t, err)
	second, err := appendOne(t, p, "two")
	require.NoError(t, err, "the book reopens")
	assertSignedBy(t, p, first.RecordID, public)
	assertSignedBy(t, p, second.RecordID, public)

	// Reading needs no private key; writing does, and never uses Ed25519.
	require.NoError(t, os.Remove(filepath.Join(p.Connection.Database, recordkey.SeedFile)))
	opened, err := openBookKeyed(t.Context(), p, false, nil, true)
	require.NoError(t, err)
	size := opened.book.Size()
	require.NoError(t, opened.release())
	_, err = appendOne(t, p, "three")
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, cli.SafeError(err), recordkey.SeedFile)
	opened, err = openBookKeyed(t.Context(), p, false, nil, true)
	require.NoError(t, err)
	assert.Equal(t, size, opened.book.Size())
	require.NoError(t, opened.release())
}

func TestMLDSAWindowedStoreRolls(t *testing.T) {
	p, public := mldsaProfile(t)
	backfillPinClock(t, "2026-09-27T19:05:00Z")
	_, err := invoke(t, "", "book", "window", "init", "--profile", p.Name, "--period", "day")
	require.NoError(t, err)
	_, err = invoke(t, "", "store", "init", "--profile", p.Name)
	require.NoError(t, err)
	first, err := appendOne(t, p, "one")
	require.NoError(t, err)
	backfillPinClock(t, "2026-09-29T19:05:00Z")
	second, err := appendOne(t, p, "two")
	require.NoError(t, err, "the chain rolls under the same key")
	assertSignedBy(t, p, first.RecordID, public)
	assertSignedBy(t, p, second.RecordID, public)
}

func TestEd25519WindowChainRefusesAnMLDSAKey(t *testing.T) {
	p := windowInitOnly(t, "day")
	_, err := invoke(t, "", "store", "init", "--profile", p.Name)
	require.NoError(t, err)
	_, err = appendOne(t, p, "one")
	require.NoError(t, err)

	public, err := recordkey.Create(p.Connection.Database)
	require.NoError(t, err)
	listed := p
	listed.TrustedCOSEKeys = []string{coseKeyHex(t, public)}
	require.NoError(t, cli.SaveProfile(listed, true))
	p = listed
	backfillPinClock(t, "2026-09-29T19:05:00Z")
	_, err = appendOne(t, p, "two")
	require.Error(t, err)

	// With the key gone the chain continues as before.
	require.NoError(t, os.Remove(filepath.Join(p.Connection.Database, recordkey.File)))
	require.NoError(t, os.Remove(filepath.Join(p.Connection.Database, recordkey.SeedFile)))
	_, err = appendOne(t, p, "three")
	require.NoError(t, err)
}

func TestMLDSABookIsNotConvertedToWindows(t *testing.T) {
	p, _ := mldsaProfile(t)
	_, err := appendOne(t, p, "one")
	require.NoError(t, err)
	before := bookSize(t, p)
	_, err = invoke(t, "", "book", "window", "convert", "--profile", p.Name, "--period", "day", "--yes")
	require.Error(t, err)
	assert.Equal(t, before, bookSize(t, p), "nothing was written")
	assert.NoFileExists(t, shelfFile(p))
}

func TestMLDSABookPublishesAndReadsItsRecords(t *testing.T) {
	p, public := mldsaProfile(t)
	_, err := invoke(t, "", "store", "init", "--profile", p.Name)
	require.NoError(t, err)
	published := publishFile(t, p.Name, sealRequestFile(t, "mldsa-publish"))
	assertSignedBy(t, p, published.CapsuleID, public)
	again := publishFile(t, p.Name, sealRequestFile(t, "mldsa-publish"))
	assert.Equal(t, published.CapsuleID, again.CapsuleID, "a retry returns the record")

	opened, err := openBook(t.Context(), p, false)
	require.NoError(t, err)
	defer func() { require.NoError(t, opened.release()) }()
	keys, err := cli.ParseCOSEKeys(p.TrustedCOSEKeys)
	require.NoError(t, err)
	signer, err := verifiedKeyID(t.Context(), keyedStore{opened.store, keys}, published.CapsuleID)
	require.NoError(t, err)
	assert.Equal(t, hex.EncodeToString(public), signer)
	_, err = verifiedKeyID(t.Context(), opened.store, published.CapsuleID)
	require.ErrorIs(t, err, errUnverifiedSigner, "without the key the signer is not known")

	// exportRecord takes a record whose payload is its header, as a Close's is.
	own, err := opened.book.Append(t.Context(), evidencebook.Entry{
		RecordType: "exchange", EpistemicType: evidencebook.ObservedEvent,
		Correlation: evidencebook.Correlation{ExchangeID: "one"},
	})
	require.NoError(t, err)
	require.NoError(t, exportRecord(t.Context(), opened.store, p, own.RecordID, filepath.Join(t.TempDir(), "record.json")))
	untrusting := p
	untrusting.TrustedCOSEKeys = nil
	require.Error(t, exportRecord(t.Context(), opened.store, untrusting, own.RecordID, filepath.Join(t.TempDir(), "untrusted.json")))
}

func TestMLDSAStoreRefusals(t *testing.T) {
	p, _ := mldsaProfile(t)
	_, err := appendOne(t, p, "one")
	require.NoError(t, err)

	unlisted := p
	unlisted.TrustedCOSEKeys = nil
	_, err = appendOne(t, unlisted, "two")
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, cli.SafeError(err), "trusted_cose_keys")

	// Both key files lost: the store does not read as an Ed25519 one.
	require.NoError(t, os.Remove(filepath.Join(p.Connection.Database, recordkey.File)))
	require.NoError(t, os.Remove(filepath.Join(p.Connection.Database, recordkey.SeedFile)))
	_, err = appendOne(t, p, "two")
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, cli.SafeError(err), recordkey.File)
}

func TestMLDSACaseShelfThatLostItsKeyFiles(t *testing.T) {
	p, _ := mldsaProfile(t)
	_, err := appendOne(t, caseProfile(p, passLogID(p)), "one")
	require.NoError(t, err)
	require.NoError(t, os.Remove(filepath.Join(p.Connection.Database, recordkey.File)))
	require.NoError(t, os.Remove(filepath.Join(p.Connection.Database, recordkey.SeedFile)))
	for _, logID := range []string{passLogID(p), p.LogID + caseSegment + "second"} {
		_, err = appendOne(t, caseProfile(p, logID), "two")
		require.ErrorIs(t, err, cli.ErrInput, logID)
		assert.Contains(t, cli.SafeError(err), recordkey.File)
	}
}
