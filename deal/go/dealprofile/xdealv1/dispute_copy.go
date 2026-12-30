package xdealv1

// The dispute copy (PROFILE §10, actionstate#3542): a copy the holder makes
// for one named decider, under the person's recorded yes. Nothing writes
// one yet; these are what a reader reads.

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	xdealv1files "github.com/action-state-group/actionstate/deal/go/dealprofile/x-deal-v1"
	"github.com/action-state-group/agent-action-capsule/go/canonical"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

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

// ReportDisclosure is book.disclosure: the yes record, the journal record
// that commits to it and its inclusion under a journal checkpoint.
type ReportDisclosure struct {
	Checkpoint json.RawMessage `json:"checkpoint"`
	RecordID   string          `json:"record_id"`
	Record     json.RawMessage `json:"record"`
	Header     json.RawMessage `json:"header"`
	Capsule    json.RawMessage `json:"capsule"`
	Inclusion  WordsInclusion  `json:"inclusion"`
}

// ReportReadiness is a dispute report's rows, apart from the agreement's
// status rows.
type ReportReadiness struct {
	Pack    DisputePack    `json:"pack"`
	Edition string         `json:"rulebook_edition"`
	Reason  string         `json:"reason"`
	Side    string         `json:"side"`
	Rows    []ReadinessRow `json:"rows"`
}

// ReadinessRow is one dispute row: the holder's verdict, and the records
// that are evidence for it when the copy discloses them.
type ReadinessRow struct {
	ID        string   `json:"id"`
	Verdict   string   `json:"verdict"`
	Disclosed bool     `json:"disclosed"`
	Records   []string `json:"records,omitzero"`
}

// What a reader found about a dispute copy's row set.
const (
	// RowSetMatched: the rows are the definition's for the reason and side.
	RowSetMatched = "matched"
	// RowSetNotEvaluable: the reader holds no definition.
	RowSetNotEvaluable = "not_evaluable"
)

// DisputeRead is a verified dispute copy.
type DisputeRead struct {
	Report ReportRead
	// Yes is the holder's recorded yes, and At its time. It is the holder's
	// record of an answer, not proof a person gave it.
	Yes DisclosureYesBody
	At  string
	// RowSet is RowSetMatched or RowSetNotEvaluable.
	RowSet string
	// OtherSideKey is the key the holder's agreement names as the other
	// side's, when the copy carries their agreement signed by it; empty when
	// it carries none.
	OtherSideKey string
	// Role is the holder's role in its agreement.
	Role string
}

const (
	payloadsExtension = "evidencebook/payloads"
	maxReadinessRows  = 256
	maxRowRecords     = 64
)

var disputeCopySchema = sync.OnceValues(func() (*jsonschema.Schema, error) {
	const id = "https://agentactioncapsule.org/profiles/x-deal-v1/dispute-copy.schema.json"
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(xdealv1files.DisputeCopySchema))
	if err != nil {
		return nil, err
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource(id, doc); err != nil {
		return nil, err
	}
	return c.Compile(id)
})

// disputeShape refuses a container of the copy that is not its closed shape.
func disputeShape(bundle []byte) error {
	s, err := disputeCopySchema()
	if err != nil {
		return err
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(bundle))
	if err != nil {
		return err
	}
	if err := s.Validate(doc); err != nil {
		var v *jsonschema.ValidationError
		if !errors.As(err, &v) {
			return err
		}
		var leaves []string
		schemaLeaves(v, &leaves)
		return fmt.Errorf("its shape: %s", leaves[0])
	}
	return nil
}

// disputeMembers are the members of an Evidence Bundle a dispute copy has.
var disputeMembers = []string{"bundle_kind", "bundle_version", "checkpoint", "completeness",
	"disclosures", "extensions", "records", "root", "verification"}

// VerifyDisputeCopy reads a whole dispute copy (PROFILE §10): the report and
// its extension, the recorded yes and its proof, that the file is the one the
// yes names (copy_digest), and that it carries nothing the yes does not.
// definition is the compiled readiness pack the reader holds, nil when none.
// It does not check the Evidence Bundle's own proofs, which the bundle
// verifier does.
func VerifyDisputeCopy(bundle, definition []byte) (DisputeRead, error) {
	bad := func(format string, args ...any) (DisputeRead, error) {
		return DisputeRead{}, stageErr(StageReport, "the dispute copy: "+format, args...)
	}
	if err := checkText(bundle); err != nil {
		return DisputeRead{}, err
	}
	doc, err := decodeJSON(bundle)
	if err != nil {
		return bad("%v", err)
	}
	top, _ := doc.(map[string]any)
	for name := range top {
		if !slices.Contains(disputeMembers, name) {
			return bad("the bundle has a member %q", name)
		}
	}
	exts, _ := top["extensions"].(map[string]any)
	for name := range exts {
		if name != Profile && name != dealprofile.ReportExtension && name != payloadsExtension {
			return bad("the bundle has an extension %q", name)
		}
	}
	if err := noFloats(doc, "$"); err != nil {
		return DisputeRead{}, err
	}
	if err := disputeShape(bundle); err != nil {
		return bad("%v", err)
	}
	var raw struct {
		Extensions map[string]json.RawMessage `json:"extensions"`
	}
	if err := json.Unmarshal(bundle, &raw); err != nil {
		return bad("%v", err)
	}
	ext, report := raw.Extensions[Profile], raw.Extensions[dealprofile.ReportExtension]
	if ext == nil || report == nil {
		return bad("the bundle carries no %s or no %s extension", Profile, dealprofile.ReportExtension)
	}
	read, _, err := verifyReportBundle(report, ext, true)
	if err != nil {
		return DisputeRead{}, err
	}
	var x ReportBundle
	if err := strictUnmarshal(ext, &x); err != nil {
		return bad("%v", err)
	}
	first, err := VerifyBook(x.Book.Agreement)
	if err != nil {
		return DisputeRead{}, err
	}
	ag, _ := asAgree(first.Record.Body)
	r := read.Report

	d := *x.Book.Disclosure
	listed, err := plainCheckpoint(d.Checkpoint)
	if err != nil {
		return bad("the yes's checkpoint: %v", err)
	}
	var cp evidencebook.Checkpoint
	if err := strictUnmarshal(listed, &cp); err != nil {
		return bad("the yes's checkpoint: %v", err)
	}
	signed, err := evidencebook.VerifyCheckpoints([]evidencebook.Checkpoint{cp}, nil, ag.CheckpointKey)
	if err != nil {
		return bad("the yes's checkpoint: %v", err)
	}
	// A dispute copy takes no value this version does not know.
	var unknown unknownValues
	_, err = verifyJournalRecord(d.Record, d.RecordID, d.Header, d.Capsule, d.Inclusion, signed, &unknown)
	if err = unknown.verdict(err); err != nil {
		return bad("the yes: %v", err)
	}
	rec, err := Decode(d.Record)
	if err != nil {
		return bad("the yes: %v", err)
	}
	yes, ok := rec.Body.(*DisclosureYesBody)
	if !ok {
		return bad("book.disclosure holds a %s record", rec.Block.RecordType)
	}

	// The file is the one the yes names.
	section, _ := exts[Profile].(map[string]any)
	book, _ := section["book"].(map[string]any)
	// The yes's header goes with it, so it is read first: the journal writes
	// no subject_ref, and one that is there names this deal.
	sealed, _ := book["disclosure"].(map[string]any)
	header, _ := sealed["header"].(map[string]any)
	if subject, ok := header["subject_ref"]; ok && subject != r.DealID {
		return bad("the yes is filed under another deal")
	}
	delete(book, "disclosure")
	proposed, err := canonical.JCS(doc)
	if err != nil {
		return bad("%v", err)
	}
	if sum := sha256.Sum256(proposed); hex.EncodeToString(sum[:]) != yes.CopyDigest {
		return bad("the file is not the copy the yes names (copy_digest)")
	}

	switch {
	case rec.Block.DealID != r.DealID:
		return bad("the yes is of deal %q, not the report's", rec.Block.DealID)
	case yes.Agreement.Digest != first.Digest:
		return bad("the yes names another agreement")
	case !slices.ContainsFunc(yes.Checkpoints, func(c DisclosedCheckpoint) bool {
		return c.LogID == r.DealCheckpoint.LogID && c.MMRSize == r.DealCheckpoint.MMRSize && c.Root == r.DealCheckpoint.Root
	}):
		return bad("the report rests on a checkpoint the yes does not name")
	}
	if key := yes.Reader.Key; key != "" && ag.CounterpartyKey.V != nil && key == *ag.CounterpartyKey.V {
		return bad("the reader the yes names is the other party of the deal")
	}

	// Every record the copy carries is one the yes names, and no other.
	carried := map[string]bool{first.Digest: true}
	for _, pair := range x.Book.ReliedOn {
		b, err := VerifyBook(pair)
		if err != nil {
			return DisputeRead{}, err
		}
		carried[b.Digest] = true
	}
	if x.Book.Offer != nil {
		sent, err := VerifySent(x.Book.Offer, nil)
		if err != nil {
			return DisputeRead{}, err
		}
		carried[sent.Digest] = true
	}
	var other *BookRead
	if x.Book.CounterpartyAgreement != nil {
		theirs, err := otherSideAgreement(x.Book.CounterpartyAgreement, first)
		if err != nil {
			return bad("the other side's agreement: %v", err)
		}
		other, carried[theirs.Digest] = &theirs, true
	}
	named := map[string]bool{}
	for _, m := range yes.Manifest {
		if m.Content != nil {
			return bad("the manifest says whether bytes go of a record that has none")
		}
		if !carried[m.Digest] {
			return bad("the yes names the record %s, which the copy does not carry", m.Digest)
		}
		named[m.Digest] = true
	}
	for _, digest := range slices.Sorted(maps.Keys(carried)) {
		if !named[digest] {
			return bad("the copy carries the record %s, which the yes does not name", digest)
		}
	}
	if err := disputeDisclosures(bundle, named, r.DealID); err != nil {
		return bad("%v", err)
	}
	if err := disputeCapsules(bundle); err != nil {
		return bad("%v", err)
	}
	if err := disputePayloads(exts[payloadsExtension], named); err != nil {
		return bad("%v", err)
	}
	agreements := []string{first.Digest}
	if other != nil {
		agreements = append(agreements, other.Digest)
	}
	rowSet, err := checkReadiness(*r.Readiness, *yes, agreements, definition)
	if err != nil {
		return bad("%v", err)
	}
	out := DisputeRead{Report: read, Yes: *yes, At: rec.Block.At, RowSet: rowSet, Role: ag.Role}
	if key := ag.CounterpartyKey.V; other != nil && key != nil {
		out.OtherSideKey = *key
	}
	return out, nil
}

// otherSideAgreement reads book.counterparty_agreement against the holder's
// agreement: the other role's agreement of the same deal, offer and
// referees, the first record of their book, signed by the key the holder's
// agreement names. That the key is theirs is the holder's word.
func otherSideAgreement(pair []byte, holder BookRead) (BookRead, error) {
	theirs, err := VerifyBook(pair)
	if err != nil {
		return BookRead{}, err
	}
	hAg, ok := asAgree(holder.Record.Body)
	if !ok || hAg.CounterpartyLayer == nil || !*hAg.CounterpartyLayer || hAg.CounterpartyKey.V == nil {
		return BookRead{}, fmt.Errorf("the holder's agreement names no counterparty that keeps its own book")
	}
	tAg, ok := asAgree(theirs.Record.Body)
	switch {
	case !ok || tAg.Kind != KindAgreement || theirs.Seq != 1:
		return BookRead{}, fmt.Errorf("it is not an agreement at the start of their book")
	case theirs.KeyID != *hAg.CounterpartyKey.V:
		return BookRead{}, fmt.Errorf("it is not signed by the counterparty key the holder's agreement names")
	case theirs.Record.Block.DealID != holder.Record.Block.DealID:
		return BookRead{}, fmt.Errorf("it is of another deal")
	case tAg.Offer.Digest != hAg.Offer.Digest:
		return BookRead{}, fmt.Errorf("it is of another offer")
	case !sameAgreedDeal(&tAg, &hAg):
		return BookRead{}, fmt.Errorf("it names another referee or backup")
	case tAg.Role == hAg.Role || (tAg.Role != RoleBuyer && tAg.Role != RoleSeller):
		return BookRead{}, fmt.Errorf("it is not of the other role")
	}
	return theirs, nil
}

// jsonMembers are an object's members by their exact names, as a digest
// commits to them; nil for a value that is not an object.
type jsonMembers map[string]json.RawMessage

func membersOf(raw json.RawMessage) jsonMembers {
	var m jsonMembers
	if json.Unmarshal(raw, &m) != nil {
		return nil
	}
	return m
}

// itemsOf is a list's items, nil for a value that is not a list.
func itemsOf(raw json.RawMessage) []json.RawMessage {
	var items []json.RawMessage
	if json.Unmarshal(raw, &items) != nil {
		return nil
	}
	return items
}

// textOf is a string value, and false for any other.
func textOf(raw json.RawMessage) (string, bool) {
	var s *string
	if json.Unmarshal(raw, &s) != nil || s == nil {
		return "", false
	}
	return *s, true
}

// sameValue is whether two JSON values are equal: members in any order, each
// number as written.
func sameValue(a, b json.RawMessage) bool {
	written := func(raw json.RawMessage) ([]byte, error) {
		v, err := decodeJSON(raw)
		if err != nil {
			return nil, err
		}
		return json.Marshal(v)
	}
	x, errX := written(a)
	y, errY := written(b)
	return errX == nil && errY == nil && bytes.Equal(x, y)
}

// disputeCapsules refuses a Capsule in records that is not its pair's, which
// the pair's verification reads.
func disputeCapsules(bundle []byte) error {
	top := membersOf(bundle)
	book := membersOf(membersOf(membersOf(top["extensions"])[Profile])["book"])
	pairs := []json.RawMessage{book["agreement"], book["offer"]}
	for _, pair := range membersOf(book["relied_on"]) {
		pairs = append(pairs, pair)
	}
	capsules := jsonMembers{}
	for _, pair := range pairs {
		capsule := membersOf(pair)["record"]
		if id, ok := textOf(membersOf(capsule)["capsule_id"]); ok {
			capsules[id] = capsule
		}
	}
	for _, one := range itemsOf(top["records"]) {
		id, _ := textOf(membersOf(one)["capsule_id"])
		// The bundle's Capsule is the pair's, with or without the two members
		// the pair's signature adds.
		pair := capsules[id]
		unsigned := membersOf(pair)
		delete(unsigned, "signature")
		delete(unsigned, "key_id")
		stripped, err := json.Marshal(unsigned)
		if err != nil || unsigned == nil || (!sameValue(pair, one) && !sameValue(stripped, one)) {
			return fmt.Errorf("the Capsule %s is not the one its record is carried with", id)
		}
	}
	return nil
}

// disputeDisclosures refuses a bundle that carries anything of a record the
// yes does not name: the log's records and their proofs are those the bundle
// discloses, and each disclosed header is of a named record of this deal.
func disputeDisclosures(bundle []byte, named map[string]bool, dealID string) error {
	top := membersOf(bundle)
	logID, hasLog := textOf(membersOf(top["checkpoint"])["log_id"])
	all := membersOf(top["disclosures"])
	for id, one := range all {
		header := membersOf(membersOf(one)["agent_input"])
		for _, p := range itemsOf(header["payload_commitments"]) {
			if digest, _ := textOf(p); !named[digest] {
				return fmt.Errorf("the disclosure %s is of a record the yes does not name", id)
			}
		}
		deal, _ := textOf(header["subject_ref"])
		book, ok := textOf(header["book_id"])
		if deal != dealID || !ok || !hasLog || book != logID {
			return fmt.Errorf("the disclosure %s is of another deal or log", id)
		}
	}
	carried := map[string]bool{}
	for _, one := range itemsOf(top["records"]) {
		id, _ := textOf(membersOf(one)["capsule_id"])
		if _, ok := all[id]; !ok || carried[id] {
			return fmt.Errorf("the bundle carries the Capsule %s of a record it does not disclose, or twice", id)
		}
		carried[id] = true
	}
	if root, ok := textOf(top["root"]); !ok || !carried[root] {
		return fmt.Errorf("the bundle's root is no record it carries")
	}
	return nil
}

// disputePayloads refuses a payload the bundle carries of a record the yes
// does not name, keyed by the record's digest.
func disputePayloads(v any, named map[string]bool) error {
	if v == nil {
		return nil
	}
	all, ok := v.(map[string]any)
	if !ok {
		return fmt.Errorf("%s is not an object", payloadsExtension)
	}
	for digest, one := range all {
		text, _ := one.(string)
		raw, err := base64.RawURLEncoding.DecodeString(text)
		// Canonical: the decoder alone takes line breaks and stray bits.
		sum := sha256.Sum256(raw)
		if err != nil || base64.RawURLEncoding.EncodeToString(raw) != text || hex.EncodeToString(sum[:]) != digest || !named[digest] {
			return fmt.Errorf("the bundle carries a payload of a record the yes does not name")
		}
	}
	return nil
}

// checkReadiness holds the report's rows against the yes and, when the
// reader holds it, the pack's definition.
func checkReadiness(rd ReportReadiness, yes DisclosureYesBody, agreements []string, definition []byte) (string, error) {
	switch {
	case rd.Pack != yes.Pack || rd.Edition != yes.Edition || rd.Reason != yes.Reason || rd.Side != yes.Side:
		return "", fmt.Errorf("the readiness member's pack, edition, reason or side is not the yes's")
	case rd.Rows == nil || len(rd.Rows) > maxReadinessRows:
		return "", fmt.Errorf("readiness.rows is a list of 0 to %d rows", maxReadinessRows)
	}
	inManifest := map[string]bool{}
	for _, m := range yes.Manifest {
		inManifest[m.Digest] = true
	}
	// The agreements go without a row that uses them.
	used := map[string]bool{}
	for _, digest := range agreements {
		used[digest] = true
	}
	ids := map[string]bool{}
	for _, row := range rd.Rows {
		switch {
		case row.ID == "" || ids[row.ID]:
			return "", fmt.Errorf("a readiness row has no id or the id %q twice", row.ID)
		case !slices.Contains([]string{"met", "not_met", "not_evaluable", "does_not_apply"}, row.Verdict):
			return "", fmt.Errorf("row %q: verdict %q", row.ID, row.Verdict)
		case !row.Disclosed && row.Records != nil:
			return "", fmt.Errorf("row %q: records on a row that is not disclosed", row.ID)
		case row.Disclosed && (len(row.Records) == 0 || len(row.Records) > maxRowRecords):
			return "", fmt.Errorf("row %q: a disclosed row has 1 to %d records", row.ID, maxRowRecords)
		}
		ids[row.ID] = true
		seen := map[string]bool{}
		for _, digest := range row.Records {
			if seen[digest] || !inManifest[digest] {
				return "", fmt.Errorf("row %q: the record %s is named twice or not in the manifest", row.ID, digest)
			}
			seen[digest], used[digest] = true, true
		}
	}
	for _, m := range yes.Manifest {
		if !used[m.Digest] {
			return "", fmt.Errorf("the record %s is evidence for no row", m.Digest)
		}
	}
	if definition == nil {
		return RowSetNotEvaluable, nil
	}
	want, err := definitionRows(definition, yes)
	if err != nil {
		return "", err
	}
	if !slices.EqualFunc(want, rd.Rows, func(id string, row ReadinessRow) bool { return id == row.ID }) {
		return "", fmt.Errorf("the rows are not the definition's for reason %q and side %q, each once, in its order", rd.Reason, rd.Side)
	}
	return RowSetMatched, nil
}

// definitionRows are the ids of a compiled pack's rows for the yes's reason
// and side, after the pack's digest, id, version and edition are checked
// against the yes. The digest is the compiler's: SHA-256 over the JCS of the
// pack's id, version, rows without their row_digest, and its judge, sample
// policy and edition when it has them.
func definitionRows(definition []byte, yes DisclosureYesBody) ([]string, error) {
	doc, err := decodeJSON(definition)
	if err != nil {
		return nil, fmt.Errorf("the definition: %w", err)
	}
	pack, _ := doc.(map[string]any)
	rows, _ := pack["rows"].([]any)
	body := map[string]any{"pack_id": yes.Pack.ID, "pack_version": yes.Pack.Version}
	for _, key := range []string{"judge", "sample_policy", "rulebook_edition"} {
		if v, ok := pack[key]; ok {
			body[key] = v
		}
	}
	var ids []string
	stripped := make([]any, len(rows))
	for i, one := range rows {
		row, ok := one.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("the definition: a row is not an object")
		}
		row = maps.Clone(row)
		delete(row, "row_digest")
		stripped[i] = row
		if row["reason"] == yes.Reason && row["side"] == yes.Side {
			id, _ := row["id"].(string)
			ids = append(ids, id)
		}
	}
	body["rows"] = stripped
	canon, err := canonical.JCS(body)
	if err != nil {
		return nil, fmt.Errorf("the definition: %w", err)
	}
	sum := sha256.Sum256(canon)
	switch {
	case hex.EncodeToString(sum[:]) != yes.Pack.DefinitionDigest:
		return nil, fmt.Errorf("the definition is not the one the yes names (definition_digest)")
	case pack["contract_ref"] != yes.Pack.ID+"@"+yes.Pack.Version:
		return nil, fmt.Errorf("the definition's contract_ref is not the yes's pack")
	case pack["rulebook_edition"] != yes.Edition:
		return nil, fmt.Errorf("the definition's rulebook_edition is not the yes's")
	}
	return ids, nil
}
