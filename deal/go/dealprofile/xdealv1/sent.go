// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"bytes"
	"crypto"
	"crypto/mldsa"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect" //nolint:antislop // exactObject (record.go) takes the wire type it holds member names to as a reflect.Type

	"github.com/action-state-group/agent-action-capsule/go/cosekey"
	emit "github.com/action-state-group/capsule-evidence/go"
)

// A sent journal record (design §3.1, §3.5): an offer, a message, a decline
// or a cancellation leaves the shelf whole as a standalone Capsule, appended to no
// log, whose action_id is "<deal_id>/sent", fyi, with no chain and no
// evidence_record_header, carrying the record as its payload, so that its
// agent_input_digest is the record digest. It travels as a pair,
// {"record": the Capsule with its signature and key_id, "agent_input": the
// record}, the shape v0's standalone report uses (x-deal-report/v0).

// SentSuffix ends a sent record's action_id: "<deal_id>/sent".
const SentSuffix = "/sent"

// StageSent is a sent pair read on its own (VerifySent).
const StageSent = "sent"

// Pair is a sent record's pair from its sealed Capsule, its Producer
// Envelope and its payload (the record's JCS bytes): the Capsule's members
// with signature (the envelope, lowercase hex) and key_id added, and the
// record as agent_input. For Ed25519, key_id is the signer's public key.
//
// An ML-DSA envelope names its key by thumbprint, so signerKey must hold the
// signer's raw ML-DSA-65 or ML-DSA-87 public key; key_id is then that
// thumbprint, as AAC defines it, and the pair carries the key as public_key.
func Pair(capsule, envelope, payload []byte, signerKey ...[]byte) ([]byte, error) {
	signed, publicKey, err := signedCapsule(capsule, envelope, signerKey...)
	if err != nil {
		return nil, err
	}
	return marshalPair(map[string]json.RawMessage{"record": signed, "agent_input": payload}, publicKey)
}

// Sent is what a verified sent pair shows: the record, its record digest,
// the Capsule's id and the public key that signed it (lowercase hex).
type Sent struct {
	Record    Record
	Digest    string
	CapsuleID string
	KeyID     string
	// PersonSignatures is the pair's person_signatures member as received,
	// nil when it has none. Nothing here verifies it.
	PersonSignatures json.RawMessage
}

// OfferContext is the offer a sent decline or cancellation answers, when the
// reader holds it: the offer record and its signer's key (lowercase hex).
type OfferContext struct {
	Offer  Record
	Signer string
}

// VerifySent checks a sent pair on its own (§3.5, "How a third party checks
// a declined buyer's copy"): the Capsule verifies and its signature is the
// key_id's; it is a standalone sent Capsule (action_id "<deal_id>/sent", or
// "<conversation>/sent" for a sent_message; fyi, no references, no
// evidence_record_header); its agent_input_digest is SHA-256 over the JCS
// bytes of agent_input; and agent_input is a v1 propose, sent_message,
// decline or cancellation that passes Check and whose deal_id, or
// conversation, is the action_id's. Given the offer, a decline must cite its
// record digest and be signed by the key the offer was sent to, and a
// cancellation must cite it and be signed by the offer's signer. Only an
// offer's Capsule may carry a settlement member, and then it is exactly the
// offer's TermsLeg (§6.3).
func VerifySent(pair []byte, offer *OfferContext) (Sent, error) {
	bad := func(format string, args ...any) (Sent, error) {
		return Sent{}, stageErr(StageSent, format, args...)
	}
	// Text read other than as written (a member given twice, a lone
	// surrogate) would let two readers see two records in one pair.
	if err := checkText(pair); err != nil {
		return Sent{}, err
	}
	var p struct {
		Record     map[string]json.RawMessage `json:"record"`
		AgentInput json.RawMessage            `json:"agent_input"`
		PublicKey  json.RawMessage            `json:"public_key"`
		// Person signatures travel beside the signed record (Person
		// Signature v0 §5); only an approval statement's pair carries them.
		PersonSignatures json.RawMessage `json:"person_signatures"`
	}
	if err := strictUnmarshal(pair, &p); err != nil || p.Record == nil || p.AgentInput == nil {
		return bad("not a pair {record, agent_input}: %v", err)
	}
	if err := exactObject(pair, reflect.TypeOf(p), false, "the pair"); err != nil {
		return bad("not a pair {record, agent_input}: %v", err)
	}
	capsule, capsuleID, signer, err := verifyCapsule(StageSent, p.Record, p.PublicKey)
	if err != nil {
		return Sent{}, err
	}
	c, err := readCapsule(capsule)
	if err != nil {
		return bad("%v", err)
	}
	_, header := p.Record["evidence_record_header"]
	chain, chained := p.Record["chain"]
	chained = chained && string(chain) != "null"
	if header || chained || c.ActionType != string(emit.ActionTypeFYI) || len(c.References) > 0 {
		return bad("not a standalone sent Capsule: fyi, no chain, no references, no evidence_record_header")
	}
	digest, err := Digest([]byte(p.AgentInput))
	if err != nil {
		return bad("agent_input: %v", err)
	}
	if c.AgentInputDigest != digest {
		return bad("agent_input is not the record the Capsule commits (agent_input_digest)")
	}
	if err := Check([]byte(p.AgentInput)); err != nil {
		// "From a newer version" is said only of a file whose one fault is
		// members this version does not know, so a fault of the pair takes it
		// away (actionstate#4028).
		var se *StageError
		if errors.As(err, &se) && len(se.Unknown) > 0 && !pairStands(c.ActionID, p.Record[SettlementMember], p.AgentInput, p.PersonSignatures) {
			se.Unknown = nil
		}
		return Sent{}, err
	}
	r, err := Decode(p.AgentInput)
	if err != nil {
		return Sent{}, err
	}
	if err := checkPair(c.ActionID, p.Record[SettlementMember], r, p.PersonSignatures); err != nil {
		return Sent{}, err
	}
	ag, isAgree := asAgree(r.Body)
	out := Sent{Record: r, Digest: digest, CapsuleID: capsuleID, KeyID: signer, PersonSignatures: p.PersonSignatures}
	if offer == nil || !isAgree {
		return out, nil
	}
	if err := Check(offer.Offer); err != nil {
		return Sent{}, err
	}
	of, ok := asPropose(offer.Offer.Body)
	if !ok {
		return bad("the offer given is a %s", offer.Offer.Block.RecordType)
	}
	od, err := Digest(offer.Offer)
	if err != nil {
		return Sent{}, err
	}
	if ag.Offer != RefTo(od) || r.Block.DealID != offer.Offer.Block.DealID {
		return bad("the %s does not answer this offer", ag.Kind)
	}
	switch ag.Kind {
	case KindDecline:
		if !of.To.Present || of.To.V == nil || *of.To.V != signer {
			return bad("a decline is signed by the key the offer was sent to")
		}
	case KindCancellation:
		if offer.Signer != signer {
			return bad("a cancellation is signed by the offer's signer")
		}
	}
	return out, nil
}

// publicKeyMember is the pair member that carries an ML-DSA signer's raw
// public key. An Ed25519 pair has none.
const publicKeyMember = "public_key"

// marshalPair is a pair's members, with publicKey when there is one.
func marshalPair(members map[string]json.RawMessage, publicKey json.RawMessage) ([]byte, error) {
	if publicKey != nil {
		members[publicKeyMember] = publicKey
	}
	return json.Marshal(members)
}

// verifySignature verifies the Producer Envelope of a pair's Capsule and
// returns the signer's public key in lowercase hex. publicKey is the pair's
// public_key member, nil when it has none: then key_id is the signer's
// Ed25519 public key. Otherwise public_key is an ML-DSA key, key_id its RFC
// 9679 COSE Key Thumbprint (SHA-256, or SHA-384 for ML-DSA-87), and the
// envelope verifies under it. A public_key the pair itself carries shows the
// bytes are unaltered, not who signed.
func verifySignature(capsuleID string, envelope []byte, keyID string, publicKey json.RawMessage) (string, error) {
	if publicKey == nil {
		verified, err := emit.VerifyEnvelope(capsuleID, envelope)
		if err != nil {
			return "", fmt.Errorf("the signature does not verify: %w", err)
		}
		if hex.EncodeToString(verified.PublicKey) != keyID {
			return "", errors.New("the Capsule is signed by another key than its key_id")
		}
		return keyID, nil
	}
	var text string
	if err := json.Unmarshal(publicKey, &text); err != nil {
		return "", errors.New("public_key is not a string")
	}
	key, err := hex.DecodeString(text)
	var alg int64
	switch {
	case err != nil || hex.EncodeToString(key) != text:
	case len(key) == mldsa.MLDSA65PublicKeySize:
		alg = cosekey.AlgMLDSA65
	case len(key) == mldsa.MLDSA87PublicKeySize:
		alg = cosekey.AlgMLDSA87
	}
	if alg == 0 {
		return "", errors.New("public_key is not an ML-DSA-65 or ML-DSA-87 public key in lowercase hex")
	}
	kid, err := hex.DecodeString(keyID)
	hash := cosekey.ThumbprintHash(kid)
	if err != nil || hex.EncodeToString(kid) != keyID || hash == 0 || (hash == crypto.SHA384 && alg != cosekey.AlgMLDSA87) ||
		!bytes.Equal(cosekey.Thumbprint(cosekey.Key{Kty: cosekey.KtyAKP, Alg: alg, Pub: key}, hash), kid) {
		return "", errors.New("key_id is not the thumbprint of public_key")
	}
	verified, err := emit.VerifyEnvelopeWithKeys(capsuleID, envelope, key)
	if err != nil {
		return "", fmt.Errorf("the signature does not verify: %w", err)
	}
	if !bytes.Equal(verified.PublicKey, key) {
		return "", errors.New("the Capsule is signed by another key than its public_key")
	}
	return text, nil
}

// checkPair is what a sent pair's Capsule and record must agree on: the
// settlement member, the action_id, and a record that is sent whole.
func checkPair(actionID string, member json.RawMessage, r Record, personSignatures json.RawMessage) error {
	if err := checkTermsMember(member, r); err != nil {
		return err
	}
	// A message may be sent before there is a deal, so its action_id is its
	// conversation's (#3410); every other sent record's is its deal's.
	scope, scopeName := r.Block.DealID, "deal_id"
	msg, isMessage := r.Body.(*SentMessageBody)
	if isMessage {
		scope, scopeName = msg.Conversation, "conversation"
	}
	if actionID != scope+SentSuffix {
		return stageErr(StageSent, "action_id %q is not the record's %s followed by %s", actionID, scopeName, SentSuffix)
	}
	isNotice := r.Block.RecordType == TypeApprovalNotice
	if personSignatures != nil && !isNotice {
		return stageErr(StageSent, "not a pair {record, agent_input}: a %s carries no person_signatures", r.Block.RecordType)
	}
	ag, isAgree := asAgree(r.Body)
	switch {
	case r.Block.RecordType == TypePropose, isMessage, isNotice:
	case isAgree && (ag.Kind == KindDecline || ag.Kind == KindCancellation):
	default:
		return stageErr(StageSent, "a %s is not sent whole: only an offer, a message, a decline, a cancellation or an approval statement is", r.Block.RecordType)
	}
	return nil
}

// pairStands is whether the pair passes checkPair once the members this
// version does not know are taken out of its record.
func pairStands(actionID string, member, input, personSignatures json.RawMessage) bool {
	_, known := withoutUnknownMembers(input)
	if known == nil {
		return false
	}
	r, err := Decode(known)
	return err == nil && checkPair(actionID, member, r, personSignatures) == nil
}
