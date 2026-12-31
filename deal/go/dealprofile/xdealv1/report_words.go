// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/bits"
	"slices"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/agent-action-capsule/go/canonical"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/checkpointed-local-log/go/mmr"
)

// verifyWords is the checks of a keep copy's words member (actionstate#3405).
// Every checkpoint is signed by the key the agreement names as its
// checkpoint_key; every line's record is this deal's intent or approval, is
// the payload its journal header commits to, that header is the one the
// Capsule commits to, the Capsule is included under its checkpoint, and each
// text opens its commitment. agreedAt, where given, is the agreement's time.
func verifyWords(w ReportWords, audience, dealID string, ag AgreeBody, agreedAt ...string) error {
	if audience != dealprofile.AudienceKeep {
		return fmt.Errorf("the words are carried on a keep copy only, not a %s copy", audience)
	}
	if len(w.Checkpoints) == 0 || len(w.Lines) == 0 {
		return fmt.Errorf("the words carry no checkpoint or no line")
	}
	if w.LimitChangedOutside != nil && string(w.LimitChangedOutside) != "true" {
		return fmt.Errorf("the words' limit_changed_outside is true or left out")
	}
	checkpoints := make([]evidencebook.Checkpoint, len(w.Checkpoints))
	for i, raw := range w.Checkpoints {
		raw, err := plainCheckpoint(raw)
		if err != nil {
			return fmt.Errorf("the words' checkpoint %d: %w", i, err)
		}
		var listed evidencebook.Checkpoint
		if err := strictUnmarshal(raw, &listed); err != nil {
			return fmt.Errorf("the words' checkpoint %d: %w", i, err)
		}
		signed, err := evidencebook.VerifyCheckpoints([]evidencebook.Checkpoint{listed}, nil, ag.CheckpointKey)
		if err != nil {
			return fmt.Errorf("the words' checkpoint %d: %w", i, err)
		}
		checkpoints[i] = signed
	}
	// The intents the copy carries, so that a confirmation of any of them is
	// read as this deal's; verifyWordsChain says which it may carry.
	intents := map[string]bool{}
	if ag.Intent != nil {
		intents[ag.Intent.Digest] = true
	}
	for _, line := range w.Lines {
		if rec, err := Decode(line.Record); err == nil && rec.Block.RecordType == TypeIntent {
			intents[line.RecordID] = true
		}
	}
	seen := map[string]bool{}
	var records []wordsRecord
	var u unknownValues
	for i, line := range w.Lines {
		if line.Checkpoint < 0 || line.Checkpoint >= len(checkpoints) {
			return fmt.Errorf("the words' line %d names no checkpoint", i)
		}
		if seen[line.RecordID] {
			return fmt.Errorf("the words' line %d repeats record %s", i, line.RecordID)
		}
		seen[line.RecordID] = true
		rec, err := verifyWordsLine(line, checkpoints[line.Checkpoint], dealID, ag, intents, &u)
		if err != nil {
			return fmt.Errorf("the words' line %d: %w", i, err)
		}
		at, err := time.Parse(time.RFC3339Nano, rec.Block.At)
		if err != nil {
			return fmt.Errorf("the words' line %d: %w", i, err)
		}
		records = append(records, wordsRecord{digest: line.RecordID, rec: rec, at: at,
			log: checkpoints[line.Checkpoint].LogID, leaf: line.Inclusion.LeafIndex})
	}
	cited := ""
	if ag.Intent != nil {
		cited = ag.Intent.Digest
	}
	var sealed *time.Time
	for _, at := range agreedAt {
		t, err := time.Parse(time.RFC3339Nano, at)
		if err != nil {
			return fmt.Errorf("the words: the agreement's time: %w", err)
		}
		sealed = &t
	}
	if err := verifyWordsChain(records, dealID, cited, sealed); err != nil {
		return err
	}
	return u.verdict(nil)
}

// plainCheckpoint is a listed checkpoint as every reader takes it: exactly
// its members, by their exact names, its statement canonical base64. Its
// strings are written again without JSON escapes, which the other readers
// undo before they read and a time.Time does not.
func plainCheckpoint(raw []byte) ([]byte, error) {
	members := []string{"kind", "log_id", "id", "entries", "root", "tree_size", "key_id", "issued_at", "statement"}
	if err := statedMembers(raw, "a checkpoint of the words", members...); err != nil {
		return nil, err
	}
	var stated map[string]json.RawMessage
	if err := json.Unmarshal(raw, &stated); err != nil {
		return nil, err
	}
	if len(stated) != len(members) {
		return nil, fmt.Errorf("a checkpoint of the words states a member it does not have")
	}
	for name, v := range stated {
		if name == "entries" || name == "tree_size" {
			continue
		}
		var text string
		if err := json.Unmarshal(v, &text); err != nil {
			return nil, fmt.Errorf("a checkpoint of the words does not state its %q as text", name)
		}
		if name == "statement" {
			if b, err := base64.StdEncoding.DecodeString(text); err != nil || base64.StdEncoding.EncodeToString(b) != text {
				return nil, fmt.Errorf("a checkpoint of the words states a statement that is not canonical base64")
			}
		}
		plain, err := json.Marshal(text)
		if err != nil {
			return nil, err
		}
		stated[name] = plain
	}
	return json.Marshal(stated)
}

// committedInput is the capsule's agent_input_digest, its members looked up
// by their exact names, as the other readers look them up.
func committedInput(capsule map[string]any) any { //nolint:antislop // the decoded Capsule its id is computed over; the member may hold any value
	attestation, _ := capsule["model_attestation"].(map[string]any)
	compute, _ := attestation["compute_attestation"].(map[string]any)
	return compute["agent_input_digest"]
}

func verifyWordsLine(line WordsLine, cp evidencebook.Checkpoint, dealID string, ag AgreeBody, intents map[string]bool, u *unknownValues) (Record, error) {
	var none Record
	if _, err := verifyJournalRecord(line.Record, line.RecordID, line.Header, line.Capsule, line.Inclusion, cp, u); err != nil {
		return none, err
	}

	rec, err := Decode(line.Record)
	if err != nil {
		return none, fmt.Errorf("its record: %w", err)
	}
	member, commitment, err := wordsCommitment(rec, dealID, intents)
	if err != nil {
		return none, err
	}
	if len(line.Openings) != 1 || line.Openings[0].Member != member {
		return none, fmt.Errorf("it opens something other than the record's %s", member)
	}
	o := line.Openings[0]
	if !nonceHex.MatchString(o.Nonce) {
		return none, fmt.Errorf("the opening's nonce is not 64 lowercase hex")
	}
	got, err := dealprofile.CommitText(o.Nonce, o.Text)
	if err != nil {
		return none, err
	}
	if got != commitment {
		return none, fmt.Errorf("the text does not open the record's %s", member)
	}
	return rec, nil
}

// WordsCommitment is the member of the deal's journal record that the words
// member opens, and its commitment: the intent the agreement cites
// (verbatim_commitment), or an approval (said_commitment) of this deal by its
// deal_id, or a confirm_limits approval of the cited intent. Any other record
// is refused.
func WordsCommitment(rec Record, digest, dealID string, ag AgreeBody) (member, commitment string, err error) {
	intents := map[string]bool{}
	if ag.Intent != nil {
		intents[ag.Intent.Digest] = true
	}
	if rec.Block.RecordType == TypeIntent && !intents[digest] {
		return "", "", fmt.Errorf("its intent is not the intent the agreement cites")
	}
	return wordsCommitment(rec, dealID, intents)
}

// wordsCommitment is WordsCommitment over the intents of the deal's chain
// (actionstate#3472): any intent among the lines, which verifyWordsChain
// then holds to the chain, and a confirm_limits approval of one of them.
func wordsCommitment(rec Record, dealID string, intents map[string]bool) (member, commitment string, err error) {
	switch body := rec.Body.(type) {
	case *IntentBody:
		return WordsVerbatim, body.VerbatimCommitment, nil
	case *ApprovalBody:
		cites := false
		for digest := range intents {
			cites = cites || body.Choice == ChoiceConfirm && approvesOnly(rec, digest)
		}
		if rec.Block.DealID != dealID && !cites {
			return "", "", fmt.Errorf("its approval is another deal's")
		}
		return WordsSaid, body.SaidCommitment, nil
	}
	return "", "", fmt.Errorf("a %s record carries no words", rec.Block.RecordType)
}

// approvesOnly is whether the one approval rec gives is of the record digest
// names.
func approvesOnly(rec Record, digest string) bool {
	var approved []string
	for _, ref := range rec.Block.Refs {
		if ref.Rel == "approves" {
			approved = append(approved, ref.Digest)
		}
	}
	return len(approved) == 1 && approved[0] == digest
}

func verifyWordsInclusion(p WordsInclusion, cp evidencebook.Checkpoint, capsuleID string, u *unknownValues) error {
	bad := fmt.Errorf("its inclusion proof does not show it under the checkpoint")
	root, err := hex.DecodeString(cp.Root)
	if err != nil || p.V != 1 || p.Kind != "inclusion" || p.Size != cp.TreeSize {
		return bad
	}
	proof := mmr.InclusionProof{V: p.V, Kind: p.Kind, Size: p.Size, LeafIndex: p.LeafIndex}
	for _, list := range []struct {
		from []string
		to   *[][]byte
	}{{p.Witness, &proof.Witness}, {p.PeaksLeft, &proof.PeaksLeft}, {p.PeaksRight, &proof.PeaksRight}} {
		*list.to = make([][]byte, len(list.from))
		for i, text := range list.from {
			b, err := hex.DecodeString(text)
			if err != nil || hex.EncodeToString(b) != text {
				return bad
			}
			(*list.to)[i] = b
		}
	}
	// A proof that names no leaf format is a cll-02 one; a journal whose log
	// has the mmr-profile-01 leaf names it. A proof in any other format is
	// not checked.
	format := mmr.LeafFormatCLL02
	if p.Leaf != "" {
		format = mmr.LeafFormat(p.Leaf)
	}
	if !slices.Contains(knownValues[fieldLeaf], string(format)) {
		// What no leaf format changes is still checked.
		refused := stageErr(StageReport, "the x-deal-v1 extension: an inclusion proof of the words is in a leaf format no reader takes")
		if !inclusionShape(proof) || !u.unknown(fieldLeaf, p.Leaf, refused) {
			return bad
		}
		return nil
	}
	if !mmr.VerifyHexInclusionWithLeafFormat(format, root, p.Size, p.LeafIndex, capsuleID, proof) {
		return bad
	}
	return nil
}

// inclusionShape is whether p has the shape of a proof of its leaf in an MMR
// of its size, whatever the leaf format: the peaks each side of the leaf's and
// the path to it, every hash 32 bytes.
func inclusionShape(p mmr.InclusionProof) bool {
	leaves, ok := mmr.LeafCount(p.Size)
	if !ok || p.LeafIndex >= leaves {
		return false
	}
	for _, list := range [][][]byte{p.Witness, p.PeaksLeft, p.PeaksRight} {
		for _, h := range list {
			if len(h) != sha256.Size {
				return false
			}
		}
	}
	// One peak for each set bit of the leaf count, the highest first, over
	// that many leaves.
	at, before := p.LeafIndex, 0
	for height := bits.Len64(leaves) - 1; height >= 0; height-- {
		under := uint64(1) << height
		switch {
		case leaves&under == 0:
		case at < under:
			return len(p.Witness) == height && len(p.PeaksLeft) == before && len(p.PeaksRight) == bits.OnesCount64(leaves)-before-1
		default:
			at, before = at-under, before+1
		}
	}
	return false
}

// verifyJournalRecord checks that the Capsule commits to the header of the
// journal record of the payload, and is under cp; it returns the record's
// digest. book.words and book.disclosure share it.
func verifyJournalRecord(record json.RawMessage, recordID string, rawHeader, rawCapsule json.RawMessage, inclusion WordsInclusion, cp evidencebook.Checkpoint, u *unknownValues) (string, error) {
	if err := Check(record); err != nil {
		return "", fmt.Errorf("its record: %w", err)
	}
	digest, err := Digest(record)
	if err != nil {
		return "", err
	}
	if digest != recordID {
		return "", fmt.Errorf("record_id %s is not the record's digest", recordID)
	}
	headerDoc, err := decodeJSON(rawHeader)
	if err != nil {
		return "", fmt.Errorf("its header: %w", err)
	}
	// The members are read by their exact names, as the digest commits to them.
	header, _ := headerDoc.(map[string]any)
	payloads, _ := header["payload_commitments"].([]any)
	links, isList := header["links"].([]any)
	if header["book_id"] != cp.LogID || header["record_type"] != "deal_step" ||
		(header["links"] != nil && (!isList || len(links) != 0)) ||
		len(payloads) != 1 || payloads[0] != digest {
		return "", fmt.Errorf("its header is not the journal record of this payload")
	}
	headerDigest, err := canonical.JSONDigest(headerDoc)
	if err != nil {
		return "", fmt.Errorf("its header: %w", err)
	}
	capsuleDoc, err := decodeJSON(rawCapsule)
	if err != nil {
		return "", fmt.Errorf("its Capsule: %w", err)
	}
	capsule, ok := capsuleDoc.(map[string]any)
	if !ok {
		return "", fmt.Errorf("its Capsule is not an object")
	}
	// The id recomputes without these members, so one would carry anything.
	for name := range canonical.LocalOnlyFields {
		if _, ok := capsule[name]; ok {
			return "", fmt.Errorf("its Capsule carries %q, which its id does not commit to", name)
		}
	}
	if committedInput(capsule) != headerDigest {
		return "", fmt.Errorf("its Capsule does not commit to its header")
	}
	id, err := canonical.ComputeCapsuleID(capsule)
	if err != nil {
		return "", fmt.Errorf("its Capsule: %w", err)
	}
	if capsule["capsule_id"] != id {
		return "", fmt.Errorf("its Capsule's id does not recompute")
	}
	if err := verifyWordsInclusion(inclusion, cp, id, u); err != nil {
		return "", err
	}
	return digest, nil
}
