package xdealv1

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	aacbundle "github.com/action-state-group/agent-action-capsule/go/bundle"
	"github.com/action-state-group/agent-action-capsule/go/canonical"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const disclosureYesVectors = "../../../../testdata/deal-v1/dispute-copy/disclosure-yes.json"

// The yes record of a dispute copy (actionstate#3542, PROFILE §10): the
// profile's example passes, and each broken rule is refused at its stage.
// The cases are written to testdata/deal-v1/dispute-copy/disclosure-yes.json
// (EB_WRITE_DEAL_V1_VECTORS=1), which the Rust and Python ports replay.
func TestDisclosureYesRecords(t *testing.T) {
	type vcase struct {
		Name   string          `json:"name"`
		Record json.RawMessage `json:"record"`
		Valid  bool            `json:"valid"`
		Stage  string          `json:"stage,omitempty"`
	}
	d := func(c string) string { return strings.Repeat(c, 64) }
	record := func(mutate func(block, body map[string]any)) json.RawMessage {
		block := map[string]any{"profile": "x-deal-v1", "canonicalization": "jcs", "deal_id": "deal-6a1f0c93b27d4e58",
			"record_type": "disclosure_yes", "at": "2026-11-01T13:00:00Z"}
		body := map[string]any{
			"agreement":       map[string]any{"type": RecordRef, "digest_alg": DigestAlg, "digest": d("a")},
			"reader":          map[string]any{"name": "Card issuer", "key": d("1")},
			"not_other_party": true, "reason": "13.1", "side": "cardholder",
			"pack":             map[string]any{"pack_id": "dispute-readiness", "pack_version": "0.1.0", "definition_digest": d("b")},
			"rulebook_edition": "24 October 2026",
			"checkpoints":      []any{map[string]any{"log_id": "deal/b0", "mmr_size": 3, "root": d("f")}},
			"manifest":         []any{map[string]any{"digest": d("a")}},
			"copy_digest":      d("2"),
		}
		if mutate != nil {
			mutate(block, body)
		}
		raw, err := json.Marshal(map[string]any{"x-deal-v1": block, "body": body})
		require.NoError(t, err)
		return raw
	}
	with := func(k string, v any) func(map[string]any, map[string]any) {
		return func(_, body map[string]any) { body[k] = v }
	}
	block := func(k string, v any) func(map[string]any, map[string]any) {
		return func(b, _ map[string]any) { b[k] = v }
	}
	cases := []vcase{
		{Name: "the reader by key and name", Record: record(nil), Valid: true},
		{Name: "the reader by name only", Record: record(with("reader", map[string]any{"name": "Card issuer"})), Valid: true},
		{Name: "a side the pack of another kind names", Record: record(with("side", "payer")), Valid: true},
		{Name: "no reader", Record: record(with("reader", map[string]any{})), Stage: StageSchema},
		{Name: "an unknown member", Record: record(with("note", "x")), Stage: StageSchema},
		{Name: "no copy digest", Record: record(func(_, b map[string]any) { delete(b, "copy_digest") }), Stage: StageSchema},
		{Name: "the reader may be the other party", Record: record(with("not_other_party", false)), Stage: StageSchema},
		{Name: "an empty manifest", Record: record(with("manifest", []any{})), Stage: StageSchema},
		{Name: "a record twice", Record: record(with("manifest", []any{map[string]any{"digest": d("a")}, map[string]any{"digest": d("a"), "content": true}})), Stage: StageRecord},
		{Name: "no deal id", Record: record(func(b, _ map[string]any) { delete(b, "deal_id") }), Stage: StageRecord},
		{Name: "a seq", Record: record(block("seq", 2)), Stage: StageRecord},
		{Name: "seen", Record: record(block("seen", nil)), Stage: StageRecord},
	}
	for _, c := range cases {
		err := Check(c.Record)
		if c.Valid {
			assert.NoError(t, err, c.Name)
			continue
		}
		var se *StageError
		if assert.True(t, errors.As(err, &se), "%s: %v", c.Name, err) {
			assert.Equal(t, c.Stage, se.Stage, "%s: %v", c.Name, err)
		}
	}
	out, err := json.MarshalIndent(cases, "", "  ")
	require.NoError(t, err)
	out = append(out, '\n')
	if os.Getenv("EB_WRITE_DEAL_V1_VECTORS") == "1" {
		require.NoError(t, os.MkdirAll("../../../../testdata/deal-v1/dispute-copy", 0o755))
		require.NoError(t, os.WriteFile(disclosureYesVectors, out, 0o644))
	}
	held, err := os.ReadFile(disclosureYesVectors)
	require.NoError(t, err)
	assert.JSONEq(t, string(held), string(out), "rewrite with EB_WRITE_DEAL_V1_VECTORS=1")
}

// The yes is not an approval: it changes no detail and authorizes nothing.
func TestDisclosureYesIsInert(t *testing.T) {
	r := Record{Block: Block{RecordType: TypeDisclosureYes}, Body: &DisclosureYesBody{}}
	assert.False(t, ChangesDetails(r))
	assert.Equal(t, PlacementJournal, PlacementOf(r))
}

// disputeCase is a buyer's dispute copy for the card issuer (actionstate#3542):
// the report, the extension and the bundle, built as a writer would, with the
// yes sealed in the buyer's journal. edit changes them before the yes is
// sealed, so each case is a copy the yes names and only the edited rule fails.
type disputeCase struct {
	report  Report
	book    ReportBook
	include []string
	before  func(map[string]any)
	// yesSubject, when set, is the subject_ref the yes is filed under; the
	// journal writer sets none.
	yesSubject string
	// leafless drops the leaf format from the yes's inclusion proof.
	leafless bool
	// full, payer and rows are the holder's own: what the copy selects from.
	full  ReportBook
	payer string
	rows  [][]ReportSource
	yes   map[string]any
	exts  map[string]json.RawMessage
}

// pays, when set, changes the settlement member of the deal's payment legs.
func disputeCopy(t *testing.T, edit func(*disputeCase), after func(map[string]any), pays ...func(map[string]any)) []byte {
	t.Helper()
	if len(pays) > 0 {
		return disputeCopyOf(t, newBundleDealPaying(t, nil, nil, pays[0]), edit, after)
	}
	return disputeCopyOf(t, newBundleDeal(t), edit, after)
}

// disputeCopyOf is disputeCopy of a deal already built. Each call adds its
// yes to the buyer's journal and changes nothing else of the deal.
func disputeCopyOf(t *testing.T, d bundleDeal, edit func(*disputeCase), after func(map[string]any)) []byte {
	t.Helper()
	ctx := context.Background()
	r, book, err := d.buyer.status.ReportWithBook(ctx, d.buyerLog, copyAt(d.at, dealprofile.AudienceKeep))
	require.NoError(t, err)
	agreement, err := VerifyBook(book.Agreement)
	require.NoError(t, err)
	offer, err := VerifySent(book.Offer, nil)
	require.NoError(t, err)

	r.Audience = dealprofile.AudienceDispute
	full, payer := book, ""
	payerLeg, err := VerifyBook(d.payer)
	require.NoError(t, err)
	payer = payerLeg.RecordID
	require.Contains(t, full.ReliedOn, payer)
	var rows [][]ReportSource
	for _, row := range r.Rows {
		rows = append(rows, row.ReliedOn)
	}
	for i := range r.Rows {
		r.Rows[i].ReliedOn = []ReportSource{}
	}
	book.ReliedOn = map[string]json.RawMessage{}
	pack := disputePack(t)
	r.Readiness = &ReportReadiness{Pack: pack, Edition: disputeEdition, Reason: "13.1", Side: "cardholder", Rows: []ReadinessRow{
		{ID: "r13_1_cardholder_item_not_received", Verdict: "not_evaluable"},
		{ID: "r13_1_cardholder_expected_date_or_address", Verdict: "met", Disclosed: true, Records: []string{offer.Digest}},
		{ID: "r13_1_cardholder_purchase_description", Verdict: "met", Disclosed: true, Records: []string{agreement.Digest, offer.Digest}},
		{ID: "r13_1_cardholder_attempt_to_resolve", Verdict: "not_met"},
	}}
	c := &disputeCase{full: full, payer: payer, rows: rows, report: r, book: book, include: []string{agreement.RecordID}, yes: map[string]any{
		"agreement":       map[string]any{"type": RecordRef, "digest_alg": DigestAlg, "digest": agreement.Digest},
		"reader":          map[string]any{"name": "Card issuer", "key": strings.Repeat("1", 64)},
		"not_other_party": true, "reason": "13.1", "side": "cardholder", "pack": pack, "rulebook_edition": disputeEdition,
		"checkpoints": []any{r.DealCheckpoint},
		"manifest":    []any{map[string]any{"digest": agreement.Digest}, map[string]any{"digest": offer.Digest}},
	}}
	if edit != nil {
		edit(c)
	}

	payload, err := ReportPayload(c.report)
	require.NoError(t, err)
	pair := sealReport(t, "buyer", payload, "")
	var carried map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(pair, &carried))
	var sealed struct {
		ID string `json:"capsule_id"`
	}
	require.NoError(t, json.Unmarshal(carried["record"], &sealed))
	reportExt := extJSON(t, map[string]json.RawMessage{"record": carried["record"], "agent_input": carried["agent_input"]})

	log, err := d.buyer.shelf.Open(ctx, d.buyerLog)
	require.NoError(t, err)
	cps, err := log.Checkpoints(ctx)
	require.NoError(t, err)
	var at *evidencebook.Checkpoint
	for i := range cps {
		if cps[i].Root == c.report.DealCheckpoint.Root {
			at = &cps[i]
		}
	}
	require.NotNil(t, at)
	b, err := log.Bundle(ctx, evidencebook.BundleRequest{
		Root: c.include[len(c.include)-1], Include: c.include, At: at, DisclosureRecordedElsewhere: true,
		Extensions: map[string]json.RawMessage{
			Profile: extJSON(t, ReportBundle{SealedReport: sealed.ID, Book: c.book}), dealprofile.ReportExtension: reportExt,
		},
	})
	require.NoError(t, err)
	doc, err := decodeJSON(b.JSON)
	require.NoError(t, err)
	top := doc.(map[string]any)
	namedOnly(top)

	// The yes names the copy without it; it is sealed in the journal and
	// added with its proof.
	if c.before != nil {
		c.before(top)
	}
	proposed, err := canonical.JCS(top)
	require.NoError(t, err)
	sum := sha256.Sum256(proposed)
	if _, ok := c.yes["copy_digest"]; !ok {
		c.yes["copy_digest"] = hex.EncodeToString(sum[:])
	}
	record := extJSON(t, map[string]any{"x-deal-v1": map[string]any{"profile": Profile, "canonicalization": "jcs",
		"deal_id": c.report.DealID, "record_type": TypeDisclosureYes, "at": d.at}, "body": c.yes})
	top["extensions"].(map[string]any)[Profile].(map[string]any)["book"].(map[string]any)["disclosure"] = journalLine(t, d.buyer, record, c.yesSubject)
	if c.leafless {
		line := top["extensions"].(map[string]any)[Profile].(map[string]any)["book"].(map[string]any)["disclosure"].(ReportDisclosure)
		line.Inclusion.Leaf = ""
		top["extensions"].(map[string]any)[Profile].(map[string]any)["book"].(map[string]any)["disclosure"] = line
	}
	if after != nil {
		after(top)
	}
	out, err := json.Marshal(top)
	require.NoError(t, err)
	return out
}

// payerLeg discloses the buyer's payment leg too: the record the yes names, the
// row that relies on it and the readiness row it is evidence for.
func payerLeg(c *disputeCase) {
	leg, err := VerifyBook(c.full.ReliedOn[c.payer])
	if err != nil {
		panic(err)
	}
	c.book.ReliedOn = map[string]json.RawMessage{c.payer: c.full.ReliedOn[c.payer]}
	for i := range c.report.Rows {
		for _, src := range c.rows[i] {
			if src.Record == c.payer {
				c.report.Rows[i].ReliedOn = append(c.report.Rows[i].ReliedOn, src)
			}
		}
	}
	c.include = append(c.include, leg.RecordID)
	c.yes["manifest"] = append(c.yes["manifest"].([]any), map[string]any{"digest": leg.Digest})
	row := &c.report.Readiness.Rows[2]
	row.Records = append(row.Records, leg.Digest)
}

// namedOnly makes the bundle a selection: it drops the Capsules of records the
// bundle does not disclose (the closure of the agreement brings in the records
// that cite it, whose Capsules state amounts and references) and the interval
// certificate, which needs every Capsule of the log.
func namedOnly(top map[string]any) {
	disclosed, _ := top["disclosures"].(map[string]any)
	var records []any
	for _, one := range top["records"].([]any) {
		if _, ok := disclosed[one.(map[string]any)["capsule_id"].(string)]; ok {
			records = append(records, one)
		}
	}
	top["records"] = records
	delete(top, "completeness_certificate")
}

// journalLine seals record in the party's journal and gives it with its
// header, Capsule and inclusion under the journal's checkpoint.
func journalLine(t *testing.T, p *party, record []byte, subject string) ReportDisclosure {
	t.Helper()
	ctx := context.Background()
	require.NoError(t, Check(record), "the yes record")
	var r Record
	r, err := Decode(record)
	require.NoError(t, err)
	// As the store's journal writer appends it: to the shelf's journal, with
	// no subject_ref.
	log, err := p.shelf.Journal(ctx)
	require.NoError(t, err)
	p.tick()
	sealed, err := log.Append(ctx, evidencebook.Entry{RecordType: "deal_step", EpistemicType: evidencebook.ProducerClaim,
		Payloads: [][]byte{jcsOf(t, r)}, SubjectRef: subject})
	require.NoError(t, err)
	id := sealed.RecordID
	p.tick()
	_, err = p.cadence.Stamp(ctx, p.now)
	require.NoError(t, err)
	cps, err := log.Checkpoints(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, cps)
	at := cps[len(cps)-1]
	b, err := log.Bundle(ctx, evidencebook.BundleRequest{Root: id, Include: []string{id}, At: &at, DisclosureRecordedElsewhere: true})
	require.NoError(t, err)
	var doc struct {
		Records     []json.RawMessage `json:"records"`
		Disclosures map[string]struct {
			Header json.RawMessage `json:"agent_input"`
		} `json:"disclosures"`
		Certificate struct {
			Leaf        string `json:"leaf"`
			Memberships map[string]struct {
				Proof WordsInclusion `json:"inclusion_proof"`
			} `json:"memberships"`
		} `json:"completeness_certificate"`
	}
	require.NoError(t, json.Unmarshal(b.JSON, &doc))
	out := ReportDisclosure{Checkpoint: extJSON(t, at), Record: record, Header: doc.Disclosures[id].Header, Inclusion: doc.Certificate.Memberships[id].Proof}
	// The certificate names the log's leaf once; a copy names it on the proof.
	out.Inclusion.Leaf = doc.Certificate.Leaf
	out.RecordID, err = Digest(record)
	require.NoError(t, err)
	for _, capsule := range doc.Records {
		if strings.Contains(string(capsule), `"capsule_id":"`+id+`"`) {
			var m map[string]json.RawMessage
			require.NoError(t, json.Unmarshal(capsule, &m))
			for name := range canonical.LocalOnlyFields {
				delete(m, name)
			}
			out.Capsule = extJSON(t, m)
		}
	}
	return out
}

const disputeEdition = "Visa Core Rules and Visa Product and Service Rules, 24 October 2026"

func disputeDefinition(t *testing.T) []byte {
	t.Helper()
	// The definition the vectors were written with: a yes names its digest, so
	// the shipped pack may change without them.
	raw, err := os.ReadFile("../../../../testdata/deal-v1/dispute-copy/definition.json")
	require.NoError(t, err)
	return raw
}

func disputePack(t *testing.T) DisputePack {
	t.Helper()
	var p struct {
		Ref    string `json:"contract_ref"`
		Digest string `json:"definition_digest"`
	}
	require.NoError(t, json.Unmarshal(disputeDefinition(t), &p))
	id, version, _ := strings.Cut(p.Ref, "@")
	return DisputePack{ID: id, Version: version, DefinitionDigest: p.Digest}
}

// The card issuer opens the buyer's dispute file and reads what the buyer
// disclosed.
func TestDisputeCopyIsReadByItsReader(t *testing.T) {
	file := disputeCopy(t, nil, nil)
	got, err := VerifyDisputeCopy(file, disputeDefinition(t))
	require.NoError(t, err)
	assert.Equal(t, RowSetMatched, got.RowSet)
	// The Evidence Bundle's own proofs hold without the records that cite
	// the agreement.
	whole, err := decodeJSON(file)
	require.NoError(t, err)
	out, err := json.Marshal(aacbundle.VerifyBundle(whole.(map[string]any)))
	require.NoError(t, err)
	assert.Contains(t, string(out), `"GraphClosure":{"Status":"pass"`)
	assert.Contains(t, string(out), `"IntervalCoverage":{"Status":"withheld"`, "it does not read as complete")
	assert.NotContains(t, string(out), `"Status":"fail"`)
	assert.Equal(t, "Card issuer", got.Yes.Reader.Name)
	rows := got.Report.Report.Readiness.Rows
	require.Len(t, rows, 4)
	assert.True(t, rows[1].Disclosed)
	assert.Len(t, got.Yes.Manifest, 2)

	got, err = VerifyDisputeCopy(file, nil)
	require.NoError(t, err)
	assert.Equal(t, RowSetNotEvaluable, got.RowSet)
}

const disputeVectors = "../../../../testdata/deal-v1/dispute-copy/copies.json"

// Every refusal is a copy the yes names, unless the case changes the file
// after the yes: only the broken rule fails. The copies are written to
// testdata/deal-v1/dispute-copy/copies.json (EB_WRITE_DEAL_V1_VECTORS=1),
// which the Rust and Python ports replay; without it each is built anew and
// judged the same.
func TestDisputeCopyRefusals(t *testing.T) {
	section := func(top map[string]any) map[string]any {
		return top["extensions"].(map[string]any)[Profile].(map[string]any)["book"].(map[string]any)
	}
	row := func(c *disputeCase, i int) *ReadinessRow { return &c.report.Readiness.Rows[i] }
	agreementAlone := func(c *disputeCase) {
		c.yes["manifest"] = c.yes["manifest"].([]any)[:1]
	}
	otherKey := func(c *disputeCase) {
		read, err := VerifyBook(c.book.Agreement)
		require.NoError(t, err)
		ag, _ := asAgree(read.Record.Body)
		c.yes["reader"] = map[string]any{"key": *ag.CounterpartyKey.V}
	}
	cases := []struct {
		name  string
		edit  func(*disputeCase)
		after func(map[string]any)
		pays  func(map[string]any)
		want  string
	}{
		{name: "the card issuer reads it"},
		{name: "the reader is the other party's key", edit: otherKey, want: "is the other party"},
		{name: "a member added after the yes", after: func(top map[string]any) { top["root"] = strings.Repeat("0", 64) }, want: "copy_digest"},
		{name: "a disclosure removed after the yes", after: func(top map[string]any) { top["disclosures"] = map[string]any{} }, want: "copy_digest"},
		{name: "a yes to another file", edit: func(c *disputeCase) { c.yes["copy_digest"] = strings.Repeat("2", 64) }, want: "copy_digest"},
		{name: "no yes", after: func(top map[string]any) { delete(section(top), "disclosure") }, want: "carries book.disclosure"},
		{name: "another yes of the reader", after: func(top map[string]any) {
			d := section(top)["disclosure"].(ReportDisclosure)
			d.Record = []byte(strings.Replace(string(d.Record), "Card issuer", "Card issuer 2", 1))
			section(top)["disclosure"] = d
		}, want: "record_id"},
		{name: "a record the yes does not name", edit: agreementAlone, want: "does not name"},
		{name: "a record named and not carried", edit: func(c *disputeCase) {
			c.yes["manifest"] = append(c.yes["manifest"].([]any), map[string]any{"digest": strings.Repeat("3", 64)})
		}, want: "does not carry"},
		{name: "a record no row uses", edit: func(c *disputeCase) {
			*row(c, 1) = ReadinessRow{ID: row(c, 1).ID, Verdict: "not_evaluable"}
			*row(c, 2) = ReadinessRow{ID: row(c, 2).ID, Verdict: "not_evaluable"}
		}, want: "evidence for no row"},
		{name: "bytes on a record that has none", edit: func(c *disputeCase) {
			c.yes["manifest"].([]any)[0].(map[string]any)["content"] = false
		}, want: "bytes"},
		{name: "another reason than the yes", edit: func(c *disputeCase) { c.report.Readiness.Reason = "13.3" }, want: "not the yes's"},
		{name: "a row twice", edit: func(c *disputeCase) { row(c, 3).ID = row(c, 0).ID }, want: "twice"},
		{name: "a row missing", edit: func(c *disputeCase) {
			c.report.Readiness.Rows = c.report.Readiness.Rows[1:]
		}, want: "the definition's"},
		{name: "a row of another reason", edit: func(c *disputeCase) { row(c, 0).ID = "r13_3_cardholder_other" }, want: "the definition's"},
		{name: "a verdict of its own", edit: func(c *disputeCase) { row(c, 3).Verdict = "missing" }, want: "verdict"},
		{name: "records on a row not disclosed", edit: func(c *disputeCase) { row(c, 0).Records = []string{} }, want: "not disclosed"},
		{name: "a disclosed row with no record", edit: func(c *disputeCase) { row(c, 0).Disclosed = true }, want: "1 to 64"},
		{name: "a checkpoint the yes does not name", edit: func(c *disputeCase) {
			c.yes["checkpoints"] = []any{map[string]any{"log_id": "deal/other", "mmr_size": 1, "root": strings.Repeat("4", 64)}}
		}, want: "checkpoint the yes does not name"},
		{name: "a dispute report with no readiness", edit: func(c *disputeCase) { c.report.Readiness = nil }, want: "readiness"},
		{name: "a payload in a header", after: func(top map[string]any) {
			for _, one := range top["disclosures"].(map[string]any) {
				one.(map[string]any)["agent_input"].(map[string]any)["payload"] = "private"
			}
		}, want: "its shape"},
		{name: "a member in the yes's header", after: func(top map[string]any) {
			d := section(top)["disclosure"].(ReportDisclosure)
			d.Header = []byte(strings.Replace(string(d.Header), "{", `{"note":"private",`, 1))
			section(top)["disclosure"] = d
		}, want: `"note". It could not be checked against the holder's yes`},
		{name: "a member in the verification", after: func(top map[string]any) {
			top["verification"].(map[string]any)["note"] = "private"
		}, want: `"note". It is not the copy the holder's yes names.`},
		{name: "a field this reader does not know, in the copy the yes names", edit: func(c *disputeCase) {
			c.before = func(top map[string]any) { top["verification"].(map[string]any)["added_later"] = "x" }
		}, want: `This copy has a field I don't know: "added_later". It is the copy the holder's yes names. It may need a newer reader.`},
		{name: "a bundle member this reader does not know, in the copy the yes names", edit: func(c *disputeCase) {
			c.before = func(top map[string]any) { top["added_later"] = "x" }
		}, want: `"added_later". It is the copy the holder's yes names. It may need a newer reader.`},
		{name: "a field this reader does not know, added after the yes", after: func(top map[string]any) {
			top["completeness"].(map[string]any)["added_later"] = "x"
		}, want: `This copy has a field I don't know: "added_later". It is not the copy the holder's yes names.`},
		{name: "a field this reader does not know on a payment leg", edit: payerLeg, pays: func(m map[string]any) {
			m["added_later"] = "x"
		}, want: `This copy has a field I don't know: "added_later".`},
		{name: "a yes filed under another deal, with a field this reader does not know", edit: func(c *disputeCase) {
			c.yesSubject = "deal-another"
			c.before = func(top map[string]any) { top["verification"].(map[string]any)["added_later"] = "x" }
		}, want: `"added_later". It could not be checked against the holder's yes`},
		{name: "a known field where no shape has it", edit: payerLeg, pays: func(m map[string]any) {
			m["cose"] = "x"
		}, want: "its shape"},
		{name: "a known field at the top of the bundle", edit: func(c *disputeCase) {
			c.before = func(top map[string]any) { top["cose"] = "x" }
		}, want: `its shape: the bundle has a member "cose"`},
		{name: "a field name with a control character", after: func(top map[string]any) {
			top["verification"].(map[string]any)["a\x01\""] = "x"
		}, want: `This copy has a field I don't know: "a\u{1}\"". It is not the copy`},
		{name: "disclosures of another type", after: func(top map[string]any) { top["disclosures"] = []any{"x"} }, want: "its shape"},
		{name: "a float", after: func(top map[string]any) { top["root"] = 1.5 }, want: "a float"},
		{name: "an integral float", after: func(top map[string]any) {
			top["completeness"].(map[string]any)["closure_depth"] = json.Number("2.0")
		}, want: "a float"},
		{name: "the payment leg is disclosed", edit: payerLeg},
		{name: "a routing fee on the leg", edit: payerLeg, pays: func(m map[string]any) {
			if m["leg"] == "payer_observed" {
				m["routing_fee"] = m["amount"]
			}
		}},
		{name: "a merchant order on the legs", edit: payerLeg, pays: func(m map[string]any) {
			m["payment_ref"] = map[string]any{"type": MerchantOrderType, "value": "order-0001", "origin": "https://shop.example"}
		}},
		{name: "a long reference on the legs", edit: payerLeg, pays: func(m map[string]any) {
			m["payment_ref"] = map[string]any{"type": "open_payments.incoming_payment", "value": "https://pay.example/" + strings.Repeat("a", 300)}
		}},
		{name: "cash on the payer's leg", edit: payerLeg, pays: func(m map[string]any) {
			if m["leg"] == "payer_observed" {
				m["payment_ref"] = map[string]any{"type": CashType, "value": ""}
			}
		}, want: "its shape"},
		{name: "a settlement in the report's Capsule", after: func(top map[string]any) {
			pair := top["extensions"].(map[string]any)["x-deal-report/v0"].(map[string]any)
			pair["record"].(map[string]any)["settlement"] = map[string]any{"version": "0", "leg": "terms", "sealer_role": "payer",
				"amount": map[string]any{"assetCode": "USD", "assetScale": 2, "value": "1"}}
		}, want: "its shape"},
		{name: "another Capsule in records than the pair's", edit: func(c *disputeCase) {
			c.before = func(top map[string]any) {
				top["records"].([]any)[0].(map[string]any)["developer"] = "private words"
			}
		}, want: "carried with"},
		{name: "a yes filed under another deal", edit: func(c *disputeCase) { c.yesSubject = "deal-another" }, want: "another deal"},
		{name: "a settlement in the yes's Capsule", after: func(top map[string]any) {
			d := section(top)["disclosure"].(ReportDisclosure)
			d.Capsule = []byte(strings.Replace(string(d.Capsule), "{", `{"settlement":{"leg":"terms","sealer_role":"payer","version":"0"},`, 1))
			section(top)["disclosure"] = d
		}, want: "its shape"},
		{name: "a Capsule of a record it does not disclose", edit: func(c *disputeCase) {
			c.before = func(top map[string]any) {
				records := top["records"].([]any)
				other := maps.Clone(records[0].(map[string]any))
				other["capsule_id"] = strings.Repeat("5", 64)
				top["records"] = append(records, other)
			}
		}, want: "does not disclose"},
		{name: "another records mode", after: func(top map[string]any) {
			top["completeness"].(map[string]any)["records_mode"] = "selected"
		}, want: "its shape"},
		{name: "a producer key", after: func(top map[string]any) {
			top["extensions"].(map[string]any)["producer-key/v1"] = map[string]any{}
		}, want: `"producer-key/v1". It is not the copy the holder's yes names.`},
		{name: "another extension", after: func(top map[string]any) {
			top["extensions"].(map[string]any)["x-notes/v0"] = map[string]any{}
		}, want: `"x-notes/v0". It is not the copy the holder's yes names.`},
		{name: "the yes under a journal with the mmr-profile-01 leaf"},
		{name: "an mmr-profile-01 proof that names no leaf", edit: func(c *disputeCase) { c.leafless = true }, want: "inclusion proof"},
		{name: "an mmr-profile-01 proof named cll-02", after: func(top map[string]any) {
			d := section(top)["disclosure"].(ReportDisclosure)
			d.Inclusion.Leaf = "cll-02"
			section(top)["disclosure"] = d
		}, want: "inclusion proof"},
		{name: "a leaf format no reader takes", after: func(top map[string]any) {
			d := section(top)["disclosure"].(ReportDisclosure)
			d.Inclusion.Leaf = "cll-03"
			section(top)["disclosure"] = d
		}, want: "leaf"},
	}
	type vcase struct {
		Name   string          `json:"name"`
		Bundle json.RawMessage `json:"bundle"`
		Want   string          `json:"want,omitempty"`
	}
	var written []vcase
	// Building a deal is most of a case's time, so the cases that keep its
	// payment share one. The vectors are written from a deal for each case.
	writing := os.Getenv("EB_WRITE_DEAL_V1_VECTORS") == "1"
	shared := newBundleDeal(t)
	for _, c := range cases {
		var file []byte
		switch {
		case c.pays != nil:
			file = disputeCopy(t, c.edit, c.after, c.pays)
		case writing:
			file = disputeCopy(t, c.edit, c.after)
		default:
			file = disputeCopyOf(t, shared, c.edit, c.after)
		}
		written = append(written, vcase{c.name, file, c.want})
		_, err := VerifyDisputeCopy(file, disputeDefinition(t))
		if c.want == "" {
			assert.NoError(t, err, c.name)
		} else {
			assert.ErrorContains(t, err, c.want, c.name)
		}
	}

	// A copy's extension alone never verifies, and no other reader takes the
	// audience.
	var raw struct {
		Extensions map[string]json.RawMessage `json:"extensions"`
	}
	require.NoError(t, json.Unmarshal(written[0].Bundle, &raw))
	_, err := VerifyReportBundle(raw.Extensions[dealprofile.ReportExtension], raw.Extensions[Profile])
	assert.ErrorContains(t, err, "VerifyDisputeCopy")

	// Another definition than the yes's is refused.
	_, err = VerifyDisputeCopy(written[0].Bundle, []byte(strings.Replace(string(disputeDefinition(t)), "You say what did not arrive", "You say nothing", 1)))
	assert.ErrorContains(t, err, "definition_digest")

	if os.Getenv("EB_WRITE_DEAL_V1_VECTORS") == "1" {
		out, err := json.Marshal(written)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(disputeVectors, append(out, '\n'), 0o644))
	}
	held, err := os.ReadFile(disputeVectors)
	require.NoError(t, err)
	var replay []vcase
	require.NoError(t, json.Unmarshal(held, &replay))
	require.Len(t, replay, len(cases))
	for i, c := range replay {
		require.Equal(t, cases[i].name, c.Name, "rewrite with EB_WRITE_DEAL_V1_VECTORS=1")
		_, err := VerifyDisputeCopy(c.Bundle, disputeDefinition(t))
		if c.Want == "" {
			assert.NoError(t, err, c.Name)
		} else {
			assert.ErrorContains(t, err, c.Want, c.Name)
		}
	}
}

// An unknown value in the report does not stop the reading of the dispute
// copy: a later check that fails is the verdict.
func TestDisputeCopyUnknownValueHidesNoFailure(t *testing.T) {
	file := disputeCopy(t, func(c *disputeCase) { c.report.RowsState = "later" }, nil)

	_, err := VerifyDisputeCopy(file, disputeDefinition(t))
	var unknown *UnknownValueError
	require.ErrorAs(t, err, &unknown)
	assert.Equal(t, fieldRowsState, unknown.Field)

	_, err = VerifyDisputeCopy(file, []byte(strings.Replace(string(disputeDefinition(t)), "You say what did not arrive", "You say nothing", 1)))
	require.ErrorContains(t, err, "definition_digest")
	assert.False(t, errors.As(err, &unknown), "a failed check is not an unknown value")
}
