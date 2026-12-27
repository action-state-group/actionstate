package xdealv1

// The dispute copy (PROFILE §10, actionstate#3542): a copy the holder makes
// for one named decider, under the person's recorded yes. Nothing writes
// one yet; these are what a reader reads.

// TypeDisclosureYes is the journal record of the yes. It is inert for act
// authorization and travels only as book.disclosure of the copy it
// authorizes.
const TypeDisclosureYes = "disclosure_yes"

// DisclosureYesBody is the body of a disclosure_yes record.
type DisclosureYesBody struct {
	Agreement     Ref                   `json:"agreement"`
	Reader        DisputeReader         `json:"reader"`
	NotOtherParty bool                  `json:"not_other_party"`
	Reason        string                `json:"reason"`
	Side          string                `json:"side"`
	Pack          DisputePack           `json:"pack"`
	Edition       string                `json:"rulebook_edition"`
	Checkpoints   []DisclosedCheckpoint `json:"checkpoints"`
	Manifest      []ManifestEntry       `json:"manifest"`
	CopyDigest    string                `json:"copy_digest"`
}

// RecordType is disclosure_yes.
func (DisclosureYesBody) RecordType() string { return TypeDisclosureYes }

// DisputeReader names the reader: a name, a key, or both. With a key, the
// key is matched and the name is a label.
type DisputeReader struct {
	Name string `json:"name,omitzero"`
	Key  string `json:"key,omitzero"`
}

// DisputePack is the readiness pack a copy is cut by.
type DisputePack struct {
	ID               string `json:"pack_id"`
	Version          string `json:"pack_version"`
	DefinitionDigest string `json:"definition_digest"`
}

// DisclosedCheckpoint is an evidence checkpoint the yes names.
type DisclosedCheckpoint struct {
	LogID   string `json:"log_id"`
	MMRSize uint64 `json:"mmr_size"`
	Root    string `json:"root"`
}

// ManifestEntry names a record the copy carries. Content says whether a
// book.attachments line's bytes go, and is set on such a line only.
type ManifestEntry struct {
	Digest  string `json:"digest"`
	Content *bool  `json:"content,omitzero"`
}

// maxDisclosureYes bounds the yes record's JCS bytes.
const maxDisclosureYes = 262144

// checkDisclosureYes holds the rules the schema cannot.
func checkDisclosureYes(r Record, b *DisclosureYesBody, size int) error {
	k := r.Block
	switch {
	case k.Seq != 0 || k.Seen.Present || k.AgreementRef != nil || k.Refs != nil || k.Counterparty != nil:
		return stageErr(StageRecord, "a disclosure_yes carries no seq, seen, agreement_ref, refs or counterparty")
	case size > maxDisclosureYes:
		return stageErr(StageRecord, "a disclosure_yes is at most %d bytes", maxDisclosureYes)
	}
	seen := map[string]bool{}
	for _, m := range b.Manifest {
		if seen[m.Digest] {
			return stageErr(StageRecord, "the manifest names the record %s twice", m.Digest)
		}
		seen[m.Digest] = true
	}
	return nil
}
