// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"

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
// text opens its commitment.
func verifyWords(w ReportWords, audience, dealID string, ag AgreeBody) error {
	if audience != dealprofile.AudienceKeep {
		return fmt.Errorf("the words are carried on a keep copy only, not a %s copy", audience)
	}
	if len(w.Checkpoints) == 0 || len(w.Lines) == 0 {
		return fmt.Errorf("the words carry no checkpoint or no line")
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
	seen := map[string]bool{}
	for i, line := range w.Lines {
		if line.Checkpoint < 0 || line.Checkpoint >= len(checkpoints) {
			return fmt.Errorf("the words' line %d names no checkpoint", i)
		}
		if seen[line.RecordID] {
			return fmt.Errorf("the words' line %d repeats record %s", i, line.RecordID)
		}
		seen[line.RecordID] = true
		if err := verifyWordsLine(line, checkpoints[line.Checkpoint], dealID, ag); err != nil {
			return fmt.Errorf("the words' line %d: %w", i, err)
		}
	}
	return nil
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
func committedInput(capsule map[string]any) any {
	attestation, _ := capsule["model_attestation"].(map[string]any)
	compute, _ := attestation["compute_attestation"].(map[string]any)
	return compute["agent_input_digest"]
}

func verifyWordsLine(line WordsLine, cp evidencebook.Checkpoint, dealID string, ag AgreeBody) error {
	digest, err := verifyJournalRecord(line.Record, line.RecordID, line.Header, line.Capsule, line.Inclusion, cp)
	if err != nil {
		return err
	}

	rec, err := Decode(line.Record)
	if err != nil {
		return fmt.Errorf("its record: %w", err)
	}
	member, commitment, err := WordsCommitment(rec, digest, dealID, ag)
	if err != nil {
		return err
	}
	if len(line.Openings) != 1 || line.Openings[0].Member != member {
		return fmt.Errorf("it opens something other than the record's %s", member)
	}
	o := line.Openings[0]
	if !nonceHex.MatchString(o.Nonce) {
		return fmt.Errorf("the opening's nonce is not 64 lowercase hex")
	}
	got, err := dealprofile.CommitText(o.Nonce, o.Text)
	if err != nil {
		return err
	}
	if got != commitment {
		return fmt.Errorf("the text does not open the record's %s", member)
	}
	return nil
}

// WordsCommitment is the member of the deal's journal record that the words
// member opens, and its commitment: the intent the agreement cites
// (verbatim_commitment), or an approval (said_commitment) of this deal by its
// deal_id, or a confirm_limits approval of the cited intent. Any other record
// is refused.
func WordsCommitment(rec Record, digest, dealID string, ag AgreeBody) (member, commitment string, err error) {
	switch body := rec.Body.(type) {
	case *IntentBody:
		if ag.Intent == nil || ag.Intent.Digest != digest {
			return "", "", fmt.Errorf("its intent is not the intent the agreement cites")
		}
		return WordsVerbatim, body.VerbatimCommitment, nil
	case *ApprovalBody:
		cites := body.Choice == "confirm_limits" && ag.Intent != nil && approvesOnly(rec, ag.Intent.Digest)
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

func verifyWordsInclusion(p WordsInclusion, cp evidencebook.Checkpoint, capsuleID string) error {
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
	// has the mmr-profile-01 leaf names it.
	format := mmr.LeafFormatCLL02
	if p.Leaf != "" {
		format = mmr.LeafFormat(p.Leaf)
	}
	if format.Validate() != nil {
		return bad
	}
	if !mmr.VerifyHexInclusionWithLeafFormat(format, root, p.Size, p.LeafIndex, capsuleID, proof) {
		return bad
	}
	return nil
}

// verifyJournalRecord checks that the Capsule commits to the header of the
// journal record of the payload, and is under cp; it returns the record's
// digest. book.words and book.disclosure share it.
func verifyJournalRecord(record json.RawMessage, recordID string, rawHeader, rawCapsule json.RawMessage, inclusion WordsInclusion, cp evidencebook.Checkpoint) (string, error) {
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
	if err := verifyWordsInclusion(inclusion, cp, id); err != nil {
		return "", err
	}
	return digest, nil
}
