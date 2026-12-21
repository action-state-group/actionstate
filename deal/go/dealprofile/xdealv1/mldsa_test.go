// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"bytes"
	"crypto"
	"crypto/ed25519"
	"crypto/mldsa"
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/action-state-group/agent-action-capsule/go/cosekey"
	upstreamenvelope "github.com/action-state-group/agent-action-capsule/go/envelope"
	emit "github.com/action-state-group/capsule-evidence/go"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mldsaVectors are sent, book and report pairs signed with ML-DSA, which Go,
// Rust and Python read the same way. An ML-DSA signature differs on every
// signing, so the file is committed and never regenerated to compare:
// EB_WRITE_MLDSA_VECTORS=1 rewrites it.
const mldsaVectors = "../../../../testdata/x-deal-v1-mldsa/vectors.json"

type mldsaCase struct {
	Name string `json:"name"`
	// Kind is the reader: "sent" (VerifySent), "book" (VerifyBook) or
	// "report" (VerifyReport, against First).
	Kind  string          `json:"kind"`
	Pair  json.RawMessage `json:"pair"`
	First json.RawMessage `json:"first,omitempty"`
	Valid bool            `json:"valid"`
}

func mldsaIdentity(t *testing.T, params mldsa.Parameters, seed byte) emit.SigningIdentity {
	t.Helper()
	key, err := mldsa.NewPrivateKey(params, bytes.Repeat([]byte{seed}, mldsa.PrivateKeySize))
	require.NoError(t, err)
	var identity emit.SigningIdentity
	if params == mldsa.MLDSA65() {
		identity, err = emit.NewMLDSA65SigningIdentity(key)
	} else {
		identity, err = emit.NewMLDSA87SigningIdentity(key)
	}
	require.NoError(t, err)
	return identity
}

// resignPair is pair with its record's Capsule signed again under identity,
// in the form Pair writes: for ML-DSA, key_id is the envelope's thumbprint and
// the pair carries publicKey as public_key; for Ed25519, key_id is publicKey.
func resignPair(t *testing.T, pair []byte, identity emit.SigningIdentity, publicKey []byte) []byte {
	t.Helper()
	var members map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(pair, &members))
	var record map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(members["record"], &record))
	delete(record, "signature")
	delete(record, "key_id")
	raw, err := json.Marshal(record)
	require.NoError(t, err)
	doc, err := decodeJSON(raw)
	require.NoError(t, err)
	capsule, err := canonical.JCS(doc)
	require.NoError(t, err)
	var id string
	require.NoError(t, json.Unmarshal(record["capsule_id"], &id))
	envelope, err := emit.Sign(emit.BuiltPayload{CapsuleID: id, JSON: capsule}, identity)
	require.NoError(t, err)
	record["signature"] = jsonString(t, hex.EncodeToString(envelope))
	keyID := publicKey
	delete(members, publicKeyMember)
	if len(publicKey) != ed25519.PublicKeySize {
		keyID = upstreamenvelope.ProtectedKID(envelope)
		members[publicKeyMember] = jsonString(t, hex.EncodeToString(publicKey))
	}
	record["key_id"] = jsonString(t, hex.EncodeToString(keyID))
	members["record"], err = json.Marshal(record)
	require.NoError(t, err)
	out, err := json.Marshal(members)
	require.NoError(t, err)
	return out
}

func jsonString(t *testing.T, s string) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(s)
	require.NoError(t, err)
	return raw
}

// withPublicKey is pair with its public_key member set to value, or dropped
// when value is nil.
func withPublicKey(t *testing.T, pair []byte, value json.RawMessage) []byte {
	t.Helper()
	var members map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(pair, &members))
	delete(members, publicKeyMember)
	if value != nil {
		members[publicKeyMember] = value
	}
	out, err := json.Marshal(members)
	require.NoError(t, err)
	return out
}

// withKeyID is pair with its record's key_id set to keyID.
func withKeyID(t *testing.T, pair []byte, keyID []byte) []byte {
	t.Helper()
	var members, record map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(pair, &members))
	require.NoError(t, json.Unmarshal(members["record"], &record))
	record["key_id"] = jsonString(t, hex.EncodeToString(keyID))
	var err error
	members["record"], err = json.Marshal(record)
	require.NoError(t, err)
	out, err := json.Marshal(members)
	require.NoError(t, err)
	return out
}

// alterSignature is pair with the last byte of its envelope, which is the
// last byte of the signature, changed. Its key_id and kid stay right.
func alterSignature(t *testing.T, pair []byte) []byte {
	t.Helper()
	var members map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(pair, &members))
	var record map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(members["record"], &record))
	var sigHex string
	require.NoError(t, json.Unmarshal(record["signature"], &sigHex))
	envelope, err := hex.DecodeString(sigHex)
	require.NoError(t, err)
	envelope[len(envelope)-1] ^= 1
	record["signature"], err = json.Marshal(hex.EncodeToString(envelope))
	require.NoError(t, err)
	members["record"], err = json.Marshal(record)
	require.NoError(t, err)
	out, err := json.Marshal(members)
	require.NoError(t, err)
	return out
}

// ed25519Pairs are one valid sent pair, and one valid report with its deal's
// first record (a book pair), from the committed vectors.
func ed25519Pairs(t *testing.T) (sent, report, first []byte) {
	t.Helper()
	var decline struct {
		Cases []struct {
			Name string          `json:"name"`
			Pair json.RawMessage `json:"pair"`
		} `json:"cases"`
	}
	raw, err := os.ReadFile(declineDir + "/vectors.json")
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, &decline))
	require.Equal(t, "decline-alone", decline.Cases[1].Name)
	var verify struct {
		Cases []struct {
			Name   string `json:"name"`
			Report string `json:"report"`
			First  string `json:"first"`
		} `json:"cases"`
	}
	raw, err = os.ReadFile(reportVerifyVectors)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, &verify))
	report, err = hex.DecodeString(verify.Cases[0].Report)
	require.NoError(t, err)
	first, err = hex.DecodeString(verify.Cases[0].First)
	require.NoError(t, err)
	return decline.Cases[1].Pair, report, first
}

func buildMLDSACases(t *testing.T) []mldsaCase {
	t.Helper()
	sent, report, first := ed25519Pairs(t)
	cases := []mldsaCase{
		{Name: "ed25519-sent", Kind: "sent", Pair: sent, Valid: true},
		{Name: "ed25519-book", Kind: "book", Pair: first, Valid: true},
		{Name: "ed25519-report", Kind: "report", Pair: report, First: first, Valid: true},
	}
	edKey := []byte(testKey(1).Public().(ed25519.PublicKey))
	for _, alg := range []struct {
		name   string
		id     int64
		params mldsa.Parameters
	}{{"mldsa65", cosekey.AlgMLDSA65, mldsa.MLDSA65()}, {"mldsa87", cosekey.AlgMLDSA87, mldsa.MLDSA87()}} {
		signer := mldsaIdentity(t, alg.params, 7)
		other := mldsaIdentity(t, alg.params, 8)
		key := signer.PublicKey()
		thumbprint := func(public []byte, hash crypto.Hash) []byte {
			return cosekey.Thumbprint(cosekey.Key{Kty: cosekey.KtyAKP, Alg: alg.id, Pub: public}, hash)
		}
		signedSent := resignPair(t, sent, signer, key)
		signedFirst := resignPair(t, first, signer, key)
		otherKey := jsonString(t, hex.EncodeToString(other.PublicKey()))
		cases = append(cases,
			mldsaCase{Name: alg.name + "-sent", Kind: "sent", Pair: signedSent, Valid: true},
			mldsaCase{Name: alg.name + "-sent-signature-altered", Kind: "sent", Pair: alterSignature(t, signedSent)},
			mldsaCase{Name: alg.name + "-sent-public-key-missing", Kind: "sent", Pair: withPublicKey(t, signedSent, nil)},
			mldsaCase{Name: alg.name + "-sent-public-key-null", Kind: "sent", Pair: withPublicKey(t, signedSent, json.RawMessage("null"))},
			mldsaCase{Name: alg.name + "-sent-public-key-uppercase", Kind: "sent", Pair: withPublicKey(t, signedSent, jsonString(t, strings.ToUpper(hex.EncodeToString(key))))},
			mldsaCase{Name: alg.name + "-sent-public-key-of-another-key", Kind: "sent", Pair: withPublicKey(t, signedSent, otherKey)},
			mldsaCase{Name: alg.name + "-sent-key-id-of-another-key", Kind: "sent", Pair: withKeyID(t, signedSent, thumbprint(other.PublicKey(), crypto.SHA256))},
			mldsaCase{Name: alg.name + "-sent-key-id-is-the-public-key", Kind: "sent", Pair: withKeyID(t, signedSent, key)},
			mldsaCase{Name: alg.name + "-sent-key-id-of-an-ed25519-key", Kind: "sent", Pair: withKeyID(t, signedSent, edKey)},
			// The signature is another key's; key_id and public_key are the signer's.
			mldsaCase{Name: alg.name + "-sent-signed-by-another-key", Kind: "sent",
				Pair: withKeyID(t, withPublicKey(t, resignPair(t, sent, other, other.PublicKey()), jsonString(t, hex.EncodeToString(key))), thumbprint(key, crypto.SHA256))},
			mldsaCase{Name: alg.name + "-book", Kind: "book", Pair: signedFirst, Valid: true},
			mldsaCase{Name: alg.name + "-book-public-key-missing", Kind: "book", Pair: withPublicKey(t, signedFirst, nil)},
			mldsaCase{Name: alg.name + "-book-public-key-of-another-key", Kind: "book", Pair: withPublicKey(t, signedFirst, otherKey)},
			mldsaCase{Name: alg.name + "-report", Kind: "report", Pair: resignPair(t, report, signer, key), First: signedFirst, Valid: true},
			mldsaCase{Name: alg.name + "-report-public-key-missing", Kind: "report", Pair: withPublicKey(t, resignPair(t, report, signer, key), nil), First: signedFirst},
			mldsaCase{Name: alg.name + "-report-signed-by-another-key", Kind: "report", Pair: resignPair(t, report, other, other.PublicKey()), First: signedFirst},
		)
	}
	signer65 := mldsaIdentity(t, mldsa.MLDSA65(), 7)
	sent65 := resignPair(t, sent, signer65, signer65.PublicKey())
	// Under CNSA 2.0 an ML-DSA-87 envelope names its key by a SHA-384
	// thumbprint. ML-DSA-65 has no such form.
	cnsa, err := mldsaIdentity(t, mldsa.MLDSA87(), 7).WithCNSA2()
	require.NoError(t, err)
	sha384 := cosekey.Thumbprint(cosekey.Key{Kty: cosekey.KtyAKP, Alg: cosekey.AlgMLDSA65, Pub: signer65.PublicKey()}, crypto.SHA384)
	return append(cases,
		mldsaCase{Name: "mldsa87-cnsa2-sent", Kind: "sent", Pair: resignPair(t, sent, cnsa, cnsa.PublicKey()), Valid: true},
		mldsaCase{Name: "mldsa65-sent-sha384-key-id", Kind: "sent", Pair: withKeyID(t, sent65, sha384)},
		mldsaCase{Name: "ed25519-sent-with-its-key-as-public-key", Kind: "sent", Pair: withPublicKey(t, sent, jsonString(t, hex.EncodeToString(edKey)))},
		mldsaCase{Name: "ed25519-sent-with-an-mldsa-public-key", Kind: "sent", Pair: withPublicKey(t, sent, jsonString(t, hex.EncodeToString(signer65.PublicKey())))},
		mldsaCase{Name: "ed25519-sent-with-public-key-null", Kind: "sent", Pair: withPublicKey(t, sent, json.RawMessage("null"))},
	)
}

func TestMLDSAPairVectors(t *testing.T) {
	if os.Getenv("EB_WRITE_MLDSA_VECTORS") == "1" {
		out, err := json.MarshalIndent(map[string]any{
			"description": "x-deal-v1 sent, book and report pairs signed with Ed25519, ML-DSA-65 and ML-DSA-87 (evidencebook#1355). Written by TestMLDSAPairVectors.",
			"cases":       buildMLDSACases(t),
		}, "", " ")
		require.NoError(t, err)
		require.NoError(t, os.MkdirAll("../../../../testdata/x-deal-v1-mldsa", 0o755))
		require.NoError(t, os.WriteFile(mldsaVectors, append(out, '\n'), 0o644))
	}
	raw, err := os.ReadFile(mldsaVectors)
	require.NoError(t, err)
	var vectors struct {
		Cases []mldsaCase `json:"cases"`
	}
	require.NoError(t, json.Unmarshal(raw, &vectors))
	require.Len(t, vectors.Cases, 40)
	for _, c := range vectors.Cases {
		t.Run(c.Name, func(t *testing.T) {
			// The file is indented; a pair is read as the compact bytes.
			pair := compact(t, c.Pair)
			var err error
			switch c.Kind {
			case "sent":
				_, err = VerifySent(pair, nil)
			case "book":
				_, err = VerifyBook(pair)
			case "report":
				_, err = VerifyReport(pair, compact(t, c.First))
			default:
				t.Fatalf("unknown kind %q", c.Kind)
			}
			if c.Valid {
				assert.NoError(t, err)
			} else {
				assert.Error(t, err)
			}
		})
	}
}

// agent-action-capsule's own record check, which knows nothing of pairs,
// grades the record of every valid pair authored, given the key public_key
// carries: key_id means what AAC says it means.
func TestAACGradesEveryValidPairAuthored(t *testing.T) {
	raw, err := os.ReadFile(mldsaVectors)
	require.NoError(t, err)
	var vectors struct {
		Cases []mldsaCase `json:"cases"`
	}
	require.NoError(t, json.Unmarshal(raw, &vectors))
	checked := 0
	for _, c := range vectors.Cases {
		if !c.Valid {
			continue
		}
		t.Run(c.Name, func(t *testing.T) {
			var p struct {
				Record    json.RawMessage `json:"record"`
				PublicKey string          `json:"public_key"`
			}
			require.NoError(t, json.Unmarshal(c.Pair, &p))
			record, err := decodeJSON(compact(t, p.Record))
			require.NoError(t, err)
			var keys []cosekey.Key
			if p.PublicKey != "" {
				public, err := hex.DecodeString(p.PublicKey)
				require.NoError(t, err)
				alg := cosekey.AlgMLDSA65
				if len(public) == mldsa.MLDSA87PublicKeySize {
					alg = cosekey.AlgMLDSA87
				}
				keys = []cosekey.Key{{Kty: cosekey.KtyAKP, Alg: alg, Pub: public}}
			}
			verdict, messages := upstreamenvelope.VerifyRecordSignatureWithKeys(record, keys)
			assert.Equal(t, upstreamenvelope.Authored, verdict, messages)
		})
		checked++
	}
	assert.Equal(t, 10, checked)
}

func compact(t *testing.T, raw []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	require.NoError(t, json.Compact(&out, raw))
	return out.Bytes()
}

// A pair is made from an ML-DSA envelope only with the signer's public key.
func TestPairNeedsTheMLDSASignerKey(t *testing.T) {
	sent, _, _ := ed25519Pairs(t)
	signer := mldsaIdentity(t, mldsa.MLDSA65(), 7)
	var p struct {
		Record     map[string]json.RawMessage `json:"record"`
		AgentInput json.RawMessage            `json:"agent_input"`
	}
	require.NoError(t, json.Unmarshal(resignPair(t, sent, signer, signer.PublicKey()), &p))
	var sigHex string
	require.NoError(t, json.Unmarshal(p.Record["signature"], &sigHex))
	envelope, err := hex.DecodeString(sigHex)
	require.NoError(t, err)
	delete(p.Record, "signature")
	delete(p.Record, "key_id")
	capsule, err := json.Marshal(p.Record)
	require.NoError(t, err)

	_, err = Pair(capsule, envelope, p.AgentInput)
	assert.ErrorContains(t, err, "xdealv1: the envelope")
	_, err = Pair(capsule, envelope, p.AgentInput, mldsaIdentity(t, mldsa.MLDSA65(), 8).PublicKey())
	assert.Error(t, err)
	pair, err := Pair(capsule, envelope, p.AgentInput, signer.PublicKey())
	require.NoError(t, err)
	read, err := VerifySent(pair, nil)
	require.NoError(t, err)
	assert.Equal(t, hex.EncodeToString(signer.PublicKey()), read.KeyID)
}

// The party rules read the ML-DSA key as they read an Ed25519 one: a
// cancellation is the offer signer's, a decline the addressee's.
func TestAnMLDSAKeyIsAuthorizedAsItsParty(t *testing.T) {
	var vectors struct {
		Cases []struct {
			Name  string          `json:"name"`
			Pair  json.RawMessage `json:"pair"`
			Offer json.RawMessage `json:"offer"`
		} `json:"cases"`
	}
	raw, err := os.ReadFile(declineDir + "/vectors.json")
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, &vectors))
	signer := mldsaIdentity(t, mldsa.MLDSA65(), 7)
	own := hex.EncodeToString(signer.PublicKey())
	read := func(name, offerSigner string) error {
		for _, c := range vectors.Cases {
			if c.Name != name {
				continue
			}
			offer, err := Decode(compact(t, c.Offer))
			require.NoError(t, err)
			_, err = VerifySent(resignPair(t, compact(t, c.Pair), signer, signer.PublicKey()), &OfferContext{Offer: offer, Signer: offerSigner})
			return err
		}
		t.Fatalf("no case %s", name)
		return nil
	}
	assert.NoError(t, read("cancellation", own))
	assert.ErrorContains(t, read("cancellation", keyHex(testKey(1))), "a cancellation is signed by the offer's signer")
	assert.ErrorContains(t, read("decline", own), "a decline is signed by the key the offer was sent to")
}

// A book pair and a report pair are made from an ML-DSA envelope only with
// the signer's public key, as a sent pair is.
func TestBookAndReportPairsTakeTheMLDSASignerKey(t *testing.T) {
	_, report, first := ed25519Pairs(t)
	signer := mldsaIdentity(t, mldsa.MLDSA65(), 7)
	parts := func(pair []byte) (map[string]json.RawMessage, []byte, []byte) {
		var members map[string]json.RawMessage
		require.NoError(t, json.Unmarshal(resignPair(t, pair, signer, signer.PublicKey()), &members))
		var record map[string]json.RawMessage
		require.NoError(t, json.Unmarshal(members["record"], &record))
		var sigHex string
		require.NoError(t, json.Unmarshal(record["signature"], &sigHex))
		envelope, err := hex.DecodeString(sigHex)
		require.NoError(t, err)
		delete(record, "signature")
		delete(record, "key_id")
		capsule, err := json.Marshal(record)
		require.NoError(t, err)
		return members, capsule, envelope
	}

	members, capsule, envelope := parts(first)
	sealed := evidencebook.StoredRecord{Capsule: capsule, Envelope: envelope, Header: members["header"]}
	_, err := BookPair(sealed, members["payload"])
	assert.ErrorContains(t, err, "xdealv1: the envelope")
	book, err := BookPair(sealed, members["payload"], signer.PublicKey())
	require.NoError(t, err)
	_, err = VerifyBook(book)
	require.NoError(t, err)

	members, capsule, envelope = parts(report)
	_, err = ReportPair(capsule, envelope, members["agent_input"])
	assert.ErrorContains(t, err, "xdealv1: the envelope")
	pair, err := ReportPair(capsule, envelope, members["agent_input"], signer.PublicKey())
	require.NoError(t, err)
	_, err = VerifyReport(pair, book)
	require.NoError(t, err)
}
