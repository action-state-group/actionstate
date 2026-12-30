package xdealv1

// The dispute copy (PROFILE §10, actionstate#3542): a copy the holder makes
// for one named decider, under the person's recorded yes. Nothing writes
// one yet; these are what a reader reads.

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	xdealv1files "github.com/action-state-group/actionstate/deal/go/dealprofile/x-deal-v1"
	"github.com/action-state-group/agent-action-capsule/go/canonical"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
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

// unknownField is a field of the copy that no closed shape of it names.
type unknownField struct {
	at   []string
	name string
}

// disputeShape refuses a container of the copy that is not its closed shape.
// Fields no shape names are returned instead, when the copy is well shaped
// without them; the one place any name is read is an offer's conditions, free
// text that the copy carries inside the offer's payload.
func disputeShape(bundle []byte) ([]unknownField, error) {
	s, err := disputeCopySchema()
	if err != nil {
		return nil, err
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(bundle))
	if err != nil {
		return nil, err
	}
	// A field is unknown only when no shape of the copy declares its name
	// anywhere: a known field in the wrong place is a broken shape.
	declared, err := declaredNames()
	if err != nil {
		return nil, err
	}
	var unknown []unknownField
	top, _ := doc.(map[string]any)
	for name := range top {
		if !slices.Contains(disputeMembers, name) {
			if declared[name] {
				return nil, fmt.Errorf("its shape: the bundle has a member %s", quotedName(name))
			}
			unknown = append(unknown, unknownField{nil, name})
			delete(top, name)
		}
	}
	exts, _ := top["extensions"].(map[string]any)
	for name := range exts {
		if name != Profile && name != dealprofile.ReportExtension && name != payloadsExtension {
			if declared[name] {
				return nil, fmt.Errorf("its shape: the bundle has an extension %s", quotedName(name))
			}
			unknown = append(unknown, unknownField{[]string{"extensions"}, name})
			delete(exts, name)
		}
	}
	first := s.Validate(doc)
	if first != nil {
		var v *jsonschema.ValidationError
		if !errors.As(first, &v) {
			return nil, first
		}
		refused := map[string]unknownFields{}
		unnamedFields(v, declared, refused)
		for _, place := range refused {
			node := any(top)
			for _, step := range place.at {
				if m, ok := node.(map[string]any); ok {
					node = m[step]
					continue
				}
				a, _ := node.([]any)
				i, err := strconv.Atoi(step)
				if err != nil || i >= len(a) {
					return nil, fmt.Errorf("its shape: no %q in an array", step)
				}
				node = a[i]
			}
			m, _ := node.(map[string]any)
			for name := range place.names {
				unknown = append(unknown, unknownField{place.at, name})
				delete(m, name)
			}
		}
		if s.Validate(doc) != nil {
			var leaves []string
			schemaLeaves(v, &leaves)
			return nil, fmt.Errorf("its shape: %s", leaves[0])
		}
	}
	slices.SortFunc(unknown, func(a, b unknownField) int {
		return cmp.Or(slices.Compare(a.at, b.at), strings.Compare(a.name, b.name))
	})
	return unknown, nil
}

type unknownFields struct {
	at    []string
	names map[string]bool
}

// unnamedFields collects, place by place, the names an "additional
// properties" refusal under v holds that are not declared.
func unnamedFields(v *jsonschema.ValidationError, declared map[string]bool, out map[string]unknownFields) {
	if k, ok := v.ErrorKind.(*kind.AdditionalProperties); ok {
		place := strings.Join(v.InstanceLocation, "\x00")
		found, ok := out[place]
		if !ok {
			found = unknownFields{v.InstanceLocation, map[string]bool{}}
		}
		for _, name := range k.Properties {
			if !declared[name] {
				found.names[name] = true
			}
		}
		out[place] = found
	}
	for _, c := range v.Causes {
		unnamedFields(c, declared, out)
	}
}

// declaredNames are the property names the copy's schema declares anywhere.
func declaredNames() (map[string]bool, error) {
	raw := xdealv1files.DisputeCopySchema
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	out := map[string]bool{}
	var walk func(any)
	walk = func(v any) {
		if n, ok := v.(map[string]any); ok {
			if props, ok := n["properties"].(map[string]any); ok {
				for name := range props {
					out[name] = true
				}
			}
			for _, c := range n {
				walk(c)
			}
			return
		}
		a, _ := v.([]any)
		for _, c := range a {
			walk(c)
		}
	}
	walk(doc)
	return out, nil
}

// quotedName writes a field's name the one way all three readers write it.
func quotedName(name string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range name {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r >= 0x20 && r < 0x7f:
			b.WriteRune(r)
		default:
			fmt.Fprintf(&b, "\\u{%x}", r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// newerCopy refuses a copy with a field this reader does not know. It says the
// copy may need a newer reader only when the copy is the one the holder's yes
// names; a changed copy and one that cannot be checked say so instead.
func newerCopy(bundle []byte, f unknownField) error {
	said := "This copy has a field I don't know: " + quotedName(f.name) + "."
	named, err := namedByYes(bundle, f)
	switch {
	case err != nil:
		return fmt.Errorf("%s It could not be checked against the holder's yes: %w", said, err)
	case !named:
		return fmt.Errorf("%s It is not the copy the holder's yes names.", said)
	}
	return fmt.Errorf("%s It is the copy the holder's yes names. It may need a newer reader.", said)
}

// namedByYes reports whether the copy is the one its recorded yes names, after
// checking the yes and its proof; a field inside the yes's own proof, which
// copy_digest does not cover, cannot be checked.
func namedByYes(bundle []byte, f unknownField) (bool, error) {
	if len(f.at) >= 4 && f.at[1] == Profile && f.at[3] == "disclosure" {
		return false, errors.New("the field is in the yes's own proof")
	}
	doc, err := decodeJSON(bundle)
	if err != nil {
		return false, err
	}
	top, _ := doc.(map[string]any)
	exts, _ := top["extensions"].(map[string]any)
	section, _ := exts[Profile].(map[string]any)
	book, _ := section["book"].(map[string]any)
	if book == nil || book["disclosure"] == nil || book["agreement"] == nil {
		return false, errors.New("it carries no yes")
	}
	agreement, err := json.Marshal(book["agreement"])
	if err != nil {
		return false, err
	}
	raw, err := json.Marshal(book["disclosure"])
	if err != nil {
		return false, err
	}
	var d ReportDisclosure
	if err := strictUnmarshal(raw, &d); err != nil {
		return false, err
	}
	var u unknownValues
	first, rec, yes, err := openYes(agreement, d, &u)
	if err != nil {
		return false, err
	}
	// The yes is of this deal, as the reading of the whole copy checks.
	header, _ := book["disclosure"].(map[string]any)["header"].(map[string]any)
	if subject, ok := header["subject_ref"]; (ok && subject != first.Record.Block.DealID) || rec.Block.DealID != first.Record.Block.DealID {
		return false, errors.New("the yes is of another deal")
	}
	delete(book, "disclosure")
	proposed, err := canonical.JCS(doc)
	if err != nil {
		return false, err
	}
	sum := sha256.Sum256(proposed)
	return hex.EncodeToString(sum[:]) == yes.CopyDigest && yes.Agreement.Digest == first.Digest, nil
}

// openYes reads the recorded yes d: the agreement, then the yes's proof under
// a journal checkpoint signed by the agreement's checkpoint_key.
func openYes(agreement json.RawMessage, d ReportDisclosure, u *unknownValues) (BookRead, Record, *DisclosureYesBody, error) {
	bad := func(format string, args ...any) (BookRead, Record, *DisclosureYesBody, error) {
		return BookRead{}, Record{}, nil, stageErr(StageReport, "the dispute copy: "+format, args...)
	}
	first, err := VerifyBook(agreement)
	if err != nil {
		return BookRead{}, Record{}, nil, err
	}
	ag, _ := asAgree(first.Record.Body)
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
	if _, err := verifyJournalRecord(d.Record, d.RecordID, d.Header, d.Capsule, d.Inclusion, signed, u); err != nil {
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
	return first, rec, yes, nil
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
	if err := noFloats(doc, "$"); err != nil {
		return DisputeRead{}, err
	}
	unknown, err := disputeShape(bundle)
	if err != nil {
		return bad("%v", err)
	}
	if len(unknown) > 0 {
		return bad("%v", newerCopy(bundle, unknown[0]))
	}
	top, _ := doc.(map[string]any)
	exts, _ := top["extensions"].(map[string]any)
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
	// A value this version does not know is the verdict only once every
	// check has passed, so the reading goes on past it.
	var u unknownValues
	read, _, err := verifyReportBundle(report, ext, true)
	if err := u.passes(err); err != nil {
		return DisputeRead{}, err
	}
	var x ReportBundle
	if err := strictUnmarshal(ext, &x); err != nil {
		return bad("%v", err)
	}
	d := *x.Book.Disclosure
	first, rec, yes, err := openYes(x.Book.Agreement, d, &u)
	if err != nil {
		return DisputeRead{}, err
	}
	ag, _ := asAgree(first.Record.Body)
	r := read.Report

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
	var carriedBy disputeCarried
	if err := json.Unmarshal(bundle, &carriedBy); err != nil {
		return bad("%v", err)
	}
	if err := disputeDisclosures(carriedBy, named, r.DealID); err != nil {
		return bad("%v", err)
	}
	if err := disputeCapsules(x.Book, carriedBy.Records); err != nil {
		return bad("%v", err)
	}
	if err := disputePayloads(exts[payloadsExtension], named); err != nil {
		return bad("%v", err)
	}
	rowSet, err := checkReadiness(*r.Readiness, *yes, first.Digest, definition)
	if err != nil {
		return bad("%v", err)
	}
	if err := u.verdict(nil); err != nil {
		return DisputeRead{}, err
	}
	return DisputeRead{Report: read, Yes: *yes, At: rec.Block.At, RowSet: rowSet}, nil
}

// disputeCarried is what the bundle carries of records, beside the report and
// its book: the shape is checked before it is read.
type disputeCarried struct {
	Root       string `json:"root"`
	Checkpoint struct {
		LogID string `json:"log_id"`
	} `json:"checkpoint"`
	Disclosures map[string]struct {
		AgentInput struct {
			PayloadCommitments []string `json:"payload_commitments"`
			SubjectRef         string   `json:"subject_ref"`
			BookID             string   `json:"book_id"`
		} `json:"agent_input"`
	} `json:"disclosures"`
	Records []json.RawMessage `json:"records"`
}

// signedCapsule is a book pair's Capsule as it stands in records: as the pair
// has it, and without the two members the pair's signature adds.
type pairCapsule struct{ signed, unsigned string }

// disputeCapsules refuses a Capsule in records that is not its pair's, which
// the pair's verification reads.
func disputeCapsules(book ReportBook, records []json.RawMessage) error {
	pairs := []json.RawMessage{book.Agreement, book.Offer}
	for _, pair := range book.ReliedOn {
		pairs = append(pairs, pair)
	}
	capsules := map[string]pairCapsule{}
	for _, one := range pairs {
		if one == nil {
			continue
		}
		var pair struct {
			Record json.RawMessage `json:"record"`
		}
		if err := json.Unmarshal(one, &pair); err != nil {
			return err
		}
		id, signed, err := capsuleOf(pair.Record)
		if err != nil {
			return err
		}
		_, unsigned, err := capsuleOf(pair.Record, "signature", "key_id")
		if err != nil {
			return err
		}
		capsules[id] = pairCapsule{signed: signed, unsigned: unsigned}
	}
	for _, one := range records {
		id, got, err := capsuleOf(one)
		if err != nil {
			return err
		}
		pair, ok := capsules[id]
		if !ok || (got != pair.signed && got != pair.unsigned) {
			return fmt.Errorf("the Capsule %s is not the one its record is carried with", id)
		}
	}
	return nil
}

// capsuleOf is a Capsule's capsule_id and its text without the members
// dropped: keys sorted, numbers as written.
func capsuleOf(raw json.RawMessage, dropped ...string) (string, string, error) {
	v, err := decodeJSON(raw)
	if err != nil {
		return "", "", err
	}
	m, _ := v.(map[string]any)
	id, _ := m["capsule_id"].(string)
	for _, name := range dropped {
		delete(m, name)
	}
	text, err := json.Marshal(v)
	return id, string(text), err
}

// disputeDisclosures refuses a bundle that carries anything of a record the
// yes does not name: the log's records and their proofs are those the bundle
// discloses, and each disclosed header is of a named record of this deal.
func disputeDisclosures(c disputeCarried, named map[string]bool, dealID string) error {
	for id, one := range c.Disclosures {
		header := one.AgentInput
		for _, digest := range header.PayloadCommitments {
			if !named[digest] {
				return fmt.Errorf("the disclosure %s is of a record the yes does not name", id)
			}
		}
		if header.SubjectRef != dealID || header.BookID != c.Checkpoint.LogID {
			return fmt.Errorf("the disclosure %s is of another deal or log", id)
		}
	}
	carried := map[string]bool{}
	for _, one := range c.Records {
		id, _, err := capsuleOf(one)
		if err != nil {
			return err
		}
		if _, ok := c.Disclosures[id]; !ok || carried[id] {
			return fmt.Errorf("the bundle carries the Capsule %s of a record it does not disclose, or twice", id)
		}
		carried[id] = true
	}
	if !carried[c.Root] {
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
func checkReadiness(rd ReportReadiness, yes DisclosureYesBody, agreement string, definition []byte) (string, error) {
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
	used := map[string]bool{agreement: true}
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
