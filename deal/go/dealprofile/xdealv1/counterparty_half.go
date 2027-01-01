// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"bytes"
	"context"
	"crypto/mldsa"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/action-state-group/agent-action-capsule/go/cosekey"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// The other party's half in a holder's own copy (evidencebook#850; PROFILE
// §10, "The counterparty's half"). It is exactly what the holder's History
// card reads for "stamped by both" (StatusBooks.ProofHeld, proofCovers): the
// counterparty's agreement, the first record of its deal book, signed with
// its key, and the stamp proof it sent that covers it. A copy carries it so
// that a reader checks it from the copy alone, not from the holder's word.
// It shows their signed, stamped agreement, not that they confirmed any
// later record of the deal (Sherlock2, evidencebook#850).

// StageCounterpartyHalf is the counterparty's half read on its own
// (VerifyCounterpartyHalf).
const StageCounterpartyHalf = "counterparty_half"

// CounterpartyHalfExtension is the bundle extension that carries the half,
// on a keep copy only. It is a private x- kind (AAC REGISTRY §14): a neutral
// bundle verifier leaves it uninterpreted, so the rule that a copy whose
// half fails is INVALID binds an x-deal-v1 reader, not the neutral verifier.
const CounterpartyHalfExtension = "x-deal-v1-counterparty-half"

// CounterpartyHalf is the extension: an Evidence Bundle of the
// counterparty's deal book, rooted at its agreement (seq 1) and anchored on
// the book checkpoint its stamp proof carries, every record up to that
// checkpoint carried and only the agreement disclosed; and the stamp proof
// as the counterparty sent it.
type CounterpartyHalf struct {
	Bundle     json.RawMessage         `json:"bundle"`
	StampProof evidencebook.StampProof `json:"stamp_proof"`
}

// HalfRead is what a verified half shows: the counterparty's key, its
// agreement's record id, its deal book's log id, and how many of its records
// the checkpoint covers.
type HalfRead struct {
	Key      string
	RecordID string
	LogID    string
	Size     uint64
}

// MakeCounterpartyHalf builds the extension from the counterparty's deal
// book pairs, seq 1 to the proof's book checkpoint, in order, as the holder
// received them, and the stamp proof the holder holds for them. It builds
// the bundle only; the caller carries it only once VerifyCounterpartyHalf
// passes against its own agreement.
func MakeCounterpartyHalf(ctx context.Context, pairs [][]byte, proof evidencebook.StampProof) ([]byte, error) {
	bad := func(format string, args ...any) ([]byte, error) {
		return nil, stageErr(StageCounterpartyHalf, format, args...)
	}
	if len(pairs) == 0 {
		return bad("no record of theirs")
	}
	records := make([]evidencebook.ForeignRecord, len(pairs))
	var root string
	var keys []cosekey.Key
	for i, pair := range pairs {
		read, err := VerifyBook(pair)
		if err != nil {
			return nil, err
		}
		if read.Seq != uint64(i+1) {
			return bad("the record at %d is at seq %d of its book", i+1, read.Seq)
		}
		if records[i], err = foreignRecord(pair, read); err != nil {
			return nil, err
		}
		if i == 0 {
			root = read.RecordID
		}
		// VerifyBook checked that an ML-DSA pair's KeyID is the public key
		// it carries; the bundle builder needs it to read the envelope.
		if key, ok := mldsaKey(read.KeyID); ok {
			keys = append(keys, key)
		}
	}
	bundle, err := evidencebook.ForeignBundleWithKeys(ctx, proof.BookCheckpoint, records, root, keys)
	if err != nil {
		return nil, err
	}
	return json.Marshal(CounterpartyHalf{Bundle: bundle, StampProof: proof})
}

// foreignRecord is a verified book pair as the bundle producer takes it.
func foreignRecord(pair []byte, read BookRead) (evidencebook.ForeignRecord, error) {
	var p struct {
		Record    map[string]json.RawMessage `json:"record"`
		Header    json.RawMessage            `json:"header"`
		Payload   json.RawMessage            `json:"payload"`
		PublicKey json.RawMessage            `json:"public_key"`
	}
	if err := json.Unmarshal(pair, &p); err != nil {
		return evidencebook.ForeignRecord{}, err
	}
	capsule, _, _, err := verifyCapsule(StageCounterpartyHalf, p.Record, p.PublicKey)
	if err != nil {
		return evidencebook.ForeignRecord{}, err
	}
	var sig string
	if err := json.Unmarshal(p.Record["signature"], &sig); err != nil {
		return evidencebook.ForeignRecord{}, err
	}
	envelope, err := hex.DecodeString(sig)
	if err != nil {
		return evidencebook.ForeignRecord{}, err
	}
	header, err := canonicalOf(p.Header)
	if err != nil {
		return evidencebook.ForeignRecord{}, err
	}
	// The bundle keys the payload by the header's commitment, which is the
	// digest of the payload's JCS bytes: carry those bytes, not the pair's
	// text, which the same record can write with other whitespace or
	// escapes (evidencebook#1977).
	payload, err := canonicalOf(p.Payload)
	if err != nil {
		return evidencebook.ForeignRecord{}, err
	}
	if sum := sha256.Sum256(payload); hex.EncodeToString(sum[:]) != read.Digest {
		return evidencebook.ForeignRecord{}, stageErr(StageCounterpartyHalf, "the counterparty's record bytes in the bundle do not match the digest its header commits to (%s); the bundle was changed or damaged", read.Digest)
	}
	return evidencebook.ForeignRecord{Capsule: capsule, Envelope: envelope, Header: header,
		Payloads: map[string][]byte{read.Digest: payload}}, nil
}

func canonicalOf(raw []byte) ([]byte, error) {
	doc, err := decodeJSON(raw)
	if err != nil {
		return nil, err
	}
	return canonical.JCS(doc)
}

// VerifyCounterpartyHalf checks the extension ext against the holder's own
// agreement (its book pair). It is refused unless:
//
//   - the bundle verifies in full (every claim passes) and its anchor is
//     signed by the checkpoint key the counterparty's agreement names;
//   - its root is the record at seq 1 of the bundle's log, disclosed with
//     its header and payload, and that record, read as a book pair, is an
//     agreement of the holder's deal and offer, of the other role, signed
//     by the counterparty key the holder's agreement names, which runs the
//     counterparty layer;
//   - the stamp proof verifies, is signed by that same checkpoint key on
//     the shelf log the counterparty's agreement names, its fact is of that
//     agreement, and its book checkpoint is byte for byte the bundle's
//     anchor.
//
// A half that passes shows that the counterparty signed this agreement and
// stamped it in its own book. It does not show that the counterparty's log
// has not forked since that checkpoint: the copy speaks as of it.
func VerifyCounterpartyHalf(holderAgreement, ext []byte) (HalfRead, error) {
	bad := func(format string, args ...any) (HalfRead, error) {
		return HalfRead{}, stageErr(StageCounterpartyHalf, format, args...)
	}
	if err := checkText(ext); err != nil {
		return HalfRead{}, err
	}
	var half CounterpartyHalf
	if err := strictUnmarshal(ext, &half); err != nil || half.Bundle == nil {
		return bad("not {bundle, stamp_proof}: %v", err)
	}
	if err := exactAs(ext, half, false, "the half"); err != nil {
		return bad("%v", err)
	}
	holder, err := VerifyBook(holderAgreement)
	if err != nil {
		return HalfRead{}, err
	}
	hAg, ok := asAgree(holder.Record.Body)
	switch {
	case !ok || hAg.Kind != KindAgreement || holder.Seq != 1:
		return bad("the holder's record is not its agreement")
	case hAg.CounterpartyLayer == nil || !*hAg.CounterpartyLayer || hAg.CounterpartyKey.V == nil:
		return bad("the holder's agreement names no counterparty that keeps its own book")
	}
	vb, err := evidencebook.VerifyBundle(half.Bundle)
	if err != nil {
		return bad("the bundle: %v", err)
	}
	if err := vb.FullyVerified(); err != nil {
		return bad("the bundle: %v", err)
	}
	pair, rootID, err := rootPair(half.Bundle, vb, *hAg.CounterpartyKey.V)
	if err != nil {
		return bad("%v", err)
	}
	theirs, err := VerifyBook(pair)
	if err != nil {
		return bad("their record: %v", err)
	}
	tAg, ok := asAgree(theirs.Record.Body)
	switch {
	case theirs.RecordID != rootID || theirs.Seq != 1 || theirs.LogID != vb.LogID:
		return bad("the bundle's root is not the first record of its log")
	case !slices.ContainsFunc(vb.Records, func(r evidencebook.PeerRecord) bool { return r.RecordID == rootID && r.Seq == 1 && r.HeaderVerified }):
		return bad("the bundle does not prove its root at seq 1")
	case !ok || tAg.Kind != KindAgreement:
		return bad("their record is not an agreement")
	case theirs.KeyID != *hAg.CounterpartyKey.V:
		return bad("their agreement is not signed by the counterparty key the holder's agreement names")
	case theirs.Record.Block.DealID != holder.Record.Block.DealID:
		return bad("their agreement is of another deal")
	case tAg.Offer.Digest != hAg.Offer.Digest:
		return bad("their agreement is of another offer")
	case !sameAgreedDeal(&tAg, &hAg):
		return bad("their agreement names another referee or backup")
	case tAg.Role == hAg.Role || (tAg.Role != RoleBuyer && tAg.Role != RoleSeller):
		return bad("their agreement is not of the other role")
	case tAg.CounterpartyLayer == nil || !*tAg.CounterpartyLayer || tAg.CounterpartyKey.V == nil:
		return bad("their agreement names no %s with records of their own", hAg.Role)
	case !namesCounterparty(tAg, holder.KeyID):
		return bad("their agreement names another %s", hAg.Role)
	case !vb.AnchorAuthenticated || vb.AnchorKeyID != tAg.CheckpointKey:
		return bad("the bundle is not anchored on a checkpoint signed by their checkpoint key")
	}
	v, err := evidencebook.VerifyStampProof(half.StampProof)
	switch {
	case err != nil:
		return bad("the stamp proof: %v", err)
	case v.KeyID != tAg.CheckpointKey:
		return bad("the stamp proof is not signed by their checkpoint key")
	case v.ShelfCheckpoint.LogID != tAg.ShelfLogID:
		return bad("the stamp proof is not of the shelf log their agreement names")
	case v.Fact.BookID != theirs.RecordID:
		return bad("the stamp proof is not of their agreement")
	case !bytes.Equal(half.StampProof.BookCheckpoint, vb.AnchorStatement):
		return bad("the stamp proof's book checkpoint is not the bundle's anchor")
	}
	return HalfRead{Key: theirs.KeyID, RecordID: theirs.RecordID, LogID: theirs.LogID, Size: vb.IntervalLast}, nil
}

// mldsaKey is the ML-DSA key a party's key id is, ok false for an Ed25519 one.
func mldsaKey(keyID string) (cosekey.Key, bool) {
	raw, err := hex.DecodeString(keyID)
	if err != nil {
		return cosekey.Key{}, false
	}
	switch len(raw) {
	case mldsa.MLDSA65().PublicKeySize():
		return cosekey.Key{Kty: cosekey.KtyAKP, Alg: cosekey.AlgMLDSA65, Pub: raw}, true
	case mldsa.MLDSA87().PublicKeySize():
		return cosekey.Key{Kty: cosekey.KtyAKP, Alg: cosekey.AlgMLDSA87, Pub: raw}, true
	}
	return cosekey.Key{}, false
}

// rootPair rebuilds the bundle root's book pair from what the bundle
// verified: the root's record as the bundle carries it (a signed Capsule),
// its disclosed header and its one payload. A bundle carries no ML-DSA key,
// so an ML-DSA pair gets counterpartyKey, the key the holder's agreement
// names, as its public_key; VerifyBook then checks the record is signed with
// it.
func rootPair(bundle []byte, vb evidencebook.VerifiedBundle, counterpartyKey string) ([]byte, string, error) {
	var b struct {
		Root        string                                `json:"root"`
		Records     []map[string]json.RawMessage          `json:"records"`
		Disclosures map[string]map[string]json.RawMessage `json:"disclosures"`
	}
	if err := json.Unmarshal(bundle, &b); err != nil {
		return nil, "", fmt.Errorf("the bundle: %v", err)
	}
	var record map[string]json.RawMessage
	for _, r := range b.Records {
		var id string
		if json.Unmarshal(r["capsule_id"], &id) == nil && id == b.Root {
			record = r
		}
	}
	header := b.Disclosures[b.Root][evidencebook.HeaderMember]
	if record == nil || header == nil {
		return nil, "", fmt.Errorf("the bundle does not disclose its root's record and header")
	}
	h, err := canonicalOf(header)
	if err != nil {
		return nil, "", fmt.Errorf("the root's header: %v", err)
	}
	var commits struct {
		PayloadCommitments []string `json:"payload_commitments"`
	}
	if err := json.Unmarshal(h, &commits); err != nil || len(commits.PayloadCommitments) != 1 {
		return nil, "", fmt.Errorf("the root's header commits no single payload")
	}
	payload, ok := vb.Payloads[commits.PayloadCommitments[0]]
	if !ok {
		return nil, "", fmt.Errorf("the bundle withholds its root's payload")
	}
	signed, err := json.Marshal(record)
	if err != nil {
		return nil, "", err
	}
	var publicKey json.RawMessage
	if _, ok := mldsaKey(counterpartyKey); ok {
		publicKey, _ = json.Marshal(counterpartyKey)
	}
	pair, err := marshalPair(map[string]json.RawMessage{"record": signed, "header": h, "payload": payload}, publicKey)
	return pair, b.Root, err
}

// HeldCounterpartyHalf is the half a holder's copy carries, from what its
// shelf holds for the deal of its agreement (holderAgreement, its book
// pair): the counterparty's counted records from its agreement up to the
// largest held stamp proof that covers that agreement (as proofCovers reads
// it, so the copy and the History card read one rule) and reaches no record
// past their counted prefix, with that proof. It is nil when the
// counterparty keeps no book, nothing of theirs is held, their agreement is
// not of this offer or of the other role, no held proof covers it, or a
// record the proof covers is no longer held (forgotten under retention):
// the copy then carries no half, which reads absent. A half it builds that
// does not verify is an error, never carried.
func HeldCounterpartyHalf(ctx context.Context, shelf *evidencebook.Shelf, holderAgreement []byte) ([]byte, error) {
	return HeldCounterpartyHalfSeen(ctx, shelf, holderAgreement, nil)
}

// HeldCounterpartyHalfSeen is HeldCounterpartyHalf for a holder that has more
// than one agreement of the other side's held: ownSeen are the record ids the
// holder's own records name in seen, which pick the book the holder's report
// reads (counterpartyAgreementLog), so the copy's half and the report agree.
func HeldCounterpartyHalfSeen(ctx context.Context, shelf *evidencebook.Shelf, holderAgreement []byte, ownSeen []string) ([]byte, error) {
	return heldCounterpartyHalf(ctx, shelf, holderAgreement, ownSeen, func(held []evidencebook.HeldRecord, key string) string {
		return ChooseCounterpartyLog(held, key, ownSeen).Log
	})
}

// HeldCounterpartyHalfLog is HeldCounterpartyHalf for the book of the log the
// holder's report reads (its rests_on.counterparty.log_id): the half never
// selects again from a partial view of the holder's own records, so it cannot
// differ from the report (evidencebook#2240).
func HeldCounterpartyHalfLog(ctx context.Context, shelf *evidencebook.Shelf, holderAgreement []byte, logID string) ([]byte, error) {
	if logID == "" {
		return nil, nil
	}
	return heldCounterpartyHalf(ctx, shelf, holderAgreement, nil, func([]evidencebook.HeldRecord, string) string { return logID })
}

func heldCounterpartyHalf(ctx context.Context, shelf *evidencebook.Shelf, holderAgreement []byte, ownSeen []string, choose func(held []evidencebook.HeldRecord, key string) string) ([]byte, error) {
	holder, err := VerifyBook(holderAgreement)
	if err != nil {
		return nil, err
	}
	hAg, ok := asAgree(holder.Record.Body)
	if !ok || hAg.Kind != KindAgreement || hAg.CounterpartyLayer == nil || !*hAg.CounterpartyLayer || hAg.CounterpartyKey.V == nil {
		return nil, nil
	}
	key := *hAg.CounterpartyKey.V
	held, err := shelf.HeldByDeal(ctx, holder.Record.Block.DealID)
	if err != nil {
		return nil, err
	}
	// Nothing is carried where the report takes nothing: an agreement of
	// theirs that decides does not name the holder.
	seen, err := dealSeen(ctx, shelf, holder.Record.Block.DealID)
	if err != nil {
		return nil, err
	}
	offers := shelfOffers(ctx, shelf, nil)
	if _, why := namingHolder(held, key, holder.KeyID, append(seen, ownSeen...), offers); why != "" || offers.err != nil {
		return nil, offers.err
	}
	logID := choose(held, key)
	if logID == "" {
		return nil, nil
	}
	theirs, _, err := countedWith(ctx, shelf, held, key, logID)
	if err != nil || len(theirs) == 0 {
		return nil, err
	}
	// Their agreement must be of this offer, of the other role, name the
	// holder and match the offer before anything is built: one that is not is theirs to answer for, and the
	// holder's copy then carries no half rather than failing to be written.
	tAg, _ := asAgree(theirs[0].rec.Record.Body)
	if !sameAgreedDeal(&tAg, &hAg) || tAg.Role == hAg.Role || agreementFault(theirs[0].rec.Record, holder.KeyID, offers) != "" {
		return nil, offers.err
	}
	proofs, err := shelf.HeldProofs(ctx, key, logID)
	if err != nil {
		return nil, err
	}
	best := coveringProof(proofs, theirs[0].rec.RecordID, tAg, uint64(len(theirs)))
	if best == nil {
		return nil, nil
	}
	pairs := make([][]byte, best.Verified.BookCheckpoint.Entries)
	for i := range pairs {
		pairs[i] = theirs[i].pair
	}
	ext, err := MakeCounterpartyHalf(ctx, pairs, best.Proof)
	if err != nil {
		return nil, err
	}
	if _, err := VerifyCounterpartyHalf(holderAgreement, ext); err != nil {
		return nil, err
	}
	return ext, nil
}

// coveringProof is the held proof a half carries: of the largest book
// checkpoint, among those proofCovers accepts for their agreement
// (agreementID, tAg), that reaches no record past the counted prefix
// (counted), so the copy never anchors on a checkpoint past a fork. A
// larger proof that reaches past it does not hide a smaller one that fits.
func coveringProof(proofs []evidencebook.HeldProof, agreementID string, tAg AgreeBody, counted uint64) *evidencebook.HeldProof {
	var best *evidencebook.HeldProof
	for i, hp := range proofs {
		v := hp.Verified
		if v.Fact.BookID != agreementID || v.KeyID != tAg.CheckpointKey || v.ShelfCheckpoint.LogID != tAg.ShelfLogID ||
			hp.Covers < 1 || v.BookCheckpoint.Entries > counted {
			continue
		}
		if best == nil || v.BookCheckpoint.Entries > best.Verified.BookCheckpoint.Entries {
			best = &proofs[i]
		}
	}
	return best
}
