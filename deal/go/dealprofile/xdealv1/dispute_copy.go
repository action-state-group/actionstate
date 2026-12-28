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
	"fmt"
	"maps"
	"reflect"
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
	// Checked are the ids of the rows whose verdict is checked against the
	// copy's records, and Stated those of every other row, whose verdict is
	// stated by the sender and not checked (rule 17). Each row is in one.
	Checked []string
	Stated  []string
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
		v, ok := err.(*jsonschema.ValidationError)
		if !ok {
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
	if _, err := verifyJournalRecord(d.Record, d.RecordID, d.Header, d.Capsule, d.Inclusion, signed); err != nil {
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
	roles := map[string]string{first.KeyID: ag.Role}
	if k := ag.CounterpartyKey.V; k != nil {
		roles[*k] = RoleBuyer
		if ag.Role == RoleBuyer {
			roles[*k] = RoleSeller
		}
	}
	records := []factRecord{}
	for _, id := range slices.Sorted(maps.Keys(x.Book.ReliedOn)) {
		b, err := VerifyBook(x.Book.ReliedOn[id])
		if err != nil {
			return DisputeRead{}, err
		}
		carried[b.Digest] = true
		// A record of neither party states no fact.
		if role, party := roles[b.KeyID]; party {
			records = append(records, factRecord{role: role, body: b.Record.Body})
		}
	}
	var offered []Row
	if x.Book.Offer != nil {
		sent, err := VerifySent(x.Book.Offer, nil)
		if err != nil {
			return DisputeRead{}, err
		}
		carried[sent.Digest] = true
		if body, ok := sent.Record.Body.(*ProposeBody); ok {
			offered = body.TermsRows.Rows
		}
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
	if err := disputeDisclosures(top, named, r.DealID); err != nil {
		return bad("%v", err)
	}
	if err := disputeCapsules(top); err != nil {
		return bad("%v", err)
	}
	if err := disputePayloads(exts[payloadsExtension], named); err != nil {
		return bad("%v", err)
	}
	rowSet, rows, err := checkReadiness(*r.Readiness, *yes, first.Digest, definition)
	if err != nil {
		return bad("%v", err)
	}
	checked, stated, err := checkVerdicts(r.Readiness.Rows, rows, disputeFacts(yes.Reason, offered, records))
	if err != nil {
		return bad("%v", err)
	}
	return DisputeRead{Report: read, Yes: *yes, At: rec.Block.At, RowSet: rowSet, Checked: checked, Stated: stated}, nil
}

// disputeCapsules refuses a Capsule in records that is not its pair's, which
// the pair's verification reads.
func disputeCapsules(top map[string]any) error {
	ext, _ := top["extensions"].(map[string]any)
	mine, _ := ext[Profile].(map[string]any)
	book, _ := mine["book"].(map[string]any)
	pairs := []any{book["agreement"], book["offer"]}
	reliedOn, _ := book["relied_on"].(map[string]any)
	for _, pair := range reliedOn {
		pairs = append(pairs, pair)
	}
	capsules := map[string]any{}
	for _, one := range pairs {
		pair, _ := one.(map[string]any)
		capsule, _ := pair["record"].(map[string]any)
		if id, ok := capsule["capsule_id"].(string); ok {
			capsules[id] = capsule
		}
	}
	records, _ := top["records"].([]any)
	for _, one := range records {
		capsule, _ := one.(map[string]any)
		id, _ := capsule["capsule_id"].(string)
		// The bundle's Capsule is the pair's, with or without the two members
		// the pair's signature adds.
		pair, _ := capsules[id].(map[string]any)
		unsigned := maps.Clone(pair)
		delete(unsigned, "signature")
		delete(unsigned, "key_id")
		if pair == nil || (!reflect.DeepEqual(pair, one) && !reflect.DeepEqual(unsigned, one)) {
			return fmt.Errorf("the Capsule %s is not the one its record is carried with", id)
		}
	}
	return nil
}

// disputeDisclosures refuses a bundle that carries anything of a record the
// yes does not name: the log's records and their proofs are those the bundle
// discloses, and each disclosed header is of a named record of this deal.
func disputeDisclosures(top map[string]any, named map[string]bool, dealID string) error {
	log, _ := top["checkpoint"].(map[string]any)
	all, _ := top["disclosures"].(map[string]any)
	for id, one := range all {
		d, _ := one.(map[string]any)
		header, _ := d["agent_input"].(map[string]any)
		payloads, _ := header["payload_commitments"].([]any)
		for _, p := range payloads {
			if digest, _ := p.(string); !named[digest] {
				return fmt.Errorf("the disclosure %s is of a record the yes does not name", id)
			}
		}
		if header["subject_ref"] != dealID || header["book_id"] != log["log_id"] {
			return fmt.Errorf("the disclosure %s is of another deal or log", id)
		}
	}
	records, _ := top["records"].([]any)
	carried := map[string]bool{}
	for _, one := range records {
		capsule, _ := one.(map[string]any)
		id, _ := capsule["capsule_id"].(string)
		if _, ok := all[id]; !ok || carried[id] {
			return fmt.Errorf("the bundle carries the Capsule %s of a record it does not disclose, or twice", id)
		}
		carried[id] = true
	}
	if root, _ := top["root"].(string); !carried[root] {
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
func checkReadiness(rd ReportReadiness, yes DisclosureYesBody, agreement string, definition []byte) (string, []definitionRow, error) {
	switch {
	case rd.Pack != yes.Pack || rd.Edition != yes.Edition || rd.Reason != yes.Reason || rd.Side != yes.Side:
		return "", nil, fmt.Errorf("the readiness member's pack, edition, reason or side is not the yes's")
	case rd.Rows == nil || len(rd.Rows) > maxReadinessRows:
		return "", nil, fmt.Errorf("readiness.rows is a list of 0 to %d rows", maxReadinessRows)
	}
	inManifest := map[string]bool{}
	for _, m := range yes.Manifest {
		inManifest[m.Digest] = true
	}
	used := map[string]bool{agreement: true}
	ids := map[string]bool{}
	for _, row := range rd.Rows {
		switch {
		case row.ID == "" || ids[row.ID]:
			return "", nil, fmt.Errorf("a readiness row has no id or the id %q twice", row.ID)
		case !slices.Contains([]string{"met", "not_met", "not_evaluable", "does_not_apply"}, row.Verdict):
			return "", nil, fmt.Errorf("row %q: verdict %q", row.ID, row.Verdict)
		case !row.Disclosed && row.Records != nil:
			return "", nil, fmt.Errorf("row %q: records on a row that is not disclosed", row.ID)
		case row.Disclosed && (len(row.Records) == 0 || len(row.Records) > maxRowRecords):
			return "", nil, fmt.Errorf("row %q: a disclosed row has 1 to %d records", row.ID, maxRowRecords)
		}
		ids[row.ID] = true
		seen := map[string]bool{}
		for _, digest := range row.Records {
			if seen[digest] || !inManifest[digest] {
				return "", nil, fmt.Errorf("row %q: the record %s is named twice or not in the manifest", row.ID, digest)
			}
			seen[digest], used[digest] = true, true
		}
	}
	for _, m := range yes.Manifest {
		if !used[m.Digest] {
			return "", nil, fmt.Errorf("the record %s is evidence for no row", m.Digest)
		}
	}
	if definition == nil {
		return RowSetNotEvaluable, nil, nil
	}
	want, err := definitionRows(definition, yes)
	if err != nil {
		return "", nil, err
	}
	if !slices.EqualFunc(want, rd.Rows, func(d definitionRow, row ReadinessRow) bool { return d.id == row.ID }) {
		return "", nil, fmt.Errorf("the rows are not the definition's for reason %q and side %q, each once, in its order", rd.Reason, rd.Side)
	}
	return RowSetMatched, want, nil
}

// definitionRow is a row of a compiled pack: its id and the check it names.
type definitionRow struct{ id, check string }

// definitionRows are the ids and checks of a compiled pack's rows for the yes's reason
// and side, after the pack's digest, id, version and edition are checked
// against the yes. The digest is the compiler's: SHA-256 over the JCS of the
// pack's id, version, rows without their row_digest, and its judge, sample
// policy and edition when it has them.
func definitionRows(definition []byte, yes DisclosureYesBody) ([]definitionRow, error) {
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
	var want []definitionRow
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
			if id == "" {
				return nil, fmt.Errorf("the definition: a row of this reason and side has no id")
			}
			check, _ := row["check"].(string)
			want = append(want, definitionRow{id, check})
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
	return want, nil
}

// factRecord is a disclosed record of one of the two parties: the role of
// the party that signed it, and its body.
type factRecord struct {
	role string
	body Body
}

// disputeFacts are the checks whose fact the disclosed records hold on their
// own, so that no record left out of the copy can undo it (PROFILE rule 17).
// They are the readiness evaluator's (deal/go/readiness) for these checks.
func disputeFacts(reason string, offered []Row, records []factRecord) map[string]bool {
	held := map[string]bool{}
	delivery := map[string]bool{}
	for _, row := range offered {
		if row.Kind == RowKindDelivery {
			delivery[row.ID] = true
			if row.Due.At != "" {
				held["expected_date_or_address"] = true
				// Under 13.7 (a cancelled order) the day it was expected
				// answers the date received row.
				if reason == "13.7" {
					held["date_received"] = true
				}
			}
		}
	}
	received := func(items []StatementItem) {
		if slices.ContainsFunc(items, func(s StatementItem) bool { return s.Value == "met" && delivery[s.Row] }) {
			held["date_received"] = true
		}
	}
	for _, r := range records {
		buyer := r.role == RoleBuyer
		if b, ok := bodyOf[SettleBody](r.body); ok {
			if !buyer && b.Leg == LegPayer && (b.Reverses != nil || b.RemedyFor != nil) {
				held["credit_due"] = true
			}
			if buyer && b.Reverses == nil {
				received(b.Statements)
			}
		}
		if b, ok := bodyOf[PerformBody](r.body); ok && buyer {
			received(b.Statements)
			if b.Act == "return_used" || b.Act == "return_unused" {
				held["return_made"] = true
				if b.Carrier != "" && b.Tracking != "" {
					held["return_details"] = true
				}
			}
		}
		if b, ok := bodyOf[StatementBody](r.body); ok && buyer {
			received(b.Statements)
			if b.CancelRequest {
				held["cancellation_date"] = true
			}
		}
	}
	return held
}

// recordedChecks are the checks a record decides (PROFILE rule 17): those
// disputeFacts can report.
var recordedChecks = map[string]bool{
	"expected_date_or_address": true, "date_received": true, "return_made": true,
	"return_details": true, "cancellation_date": true, "credit_due": true,
}

// checkVerdicts lists each row once, as checked against the disclosed records
// or as stated by the sender, and refuses a verdict they contradict (PROFILE
// rule 17). held are the checks whose record the copy carries. rows is empty
// without the pack's definition: every row is stated then.
func checkVerdicts(verdicts []ReadinessRow, rows []definitionRow, held map[string]bool) (checked, stated []string, err error) {
	for i, v := range verdicts {
		if len(rows) == 0 || !recordedChecks[rows[i].check] || v.Verdict == "does_not_apply" {
			stated = append(stated, v.ID)
			continue
		}
		switch has := held[rows[i].check]; {
		case has && v.Verdict == "met", !has && v.Verdict == "not_evaluable":
			checked = append(checked, v.ID)
		case !has && v.Verdict == "not_met":
			stated = append(stated, v.ID)
		case has:
			return nil, nil, fmt.Errorf("row %q: the verdict %s contradicts the disclosed records", v.ID, v.Verdict)
		default:
			return nil, nil, fmt.Errorf("row %q: the verdict %s contradicts the disclosed records, which hold no record that shows it", v.ID, v.Verdict)
		}
	}
	return checked, stated, nil
}
