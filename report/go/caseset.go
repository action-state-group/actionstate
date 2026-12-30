// SPDX-License-Identifier: Apache-2.0

package report

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/action-state-group/actionstate/internal/plugin/resultplugin"
	"github.com/action-state-group/actionstate/report/viewer/go/presentation"
	aacbundle "github.com/action-state-group/agent-action-capsule/go/bundle"
	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/action-state-group/agent-action-capsule/go/cosekey"
	"github.com/action-state-group/agent-action-capsule/go/envelope"
	"github.com/action-state-group/agent-action-capsule/go/evidenceresult"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/checkpointed-local-log/go/mmr"
)

// A report over a set of case books (evidencebook#1210,
// docs/design/1210-case-set-result.md): #689's report over windows with the
// case books of a shelf for the windows. The holder's own book holds one
// case_bundle record per case, whose payload is an Evidence Bundle v2 of
// that case book at a checkpoint, and one case_set record listing them; the
// Result cites those in-book records, so its bundle stays an ordinary
// one-book bundle whose every citation the page resolves. VerifyCaseSet
// checks from that bundle alone that every listed case is carried whole at
// the tree the set lists, under the holder's key, or left out by its payload
// commitment (not carried, which the page states), and that every case is
// cited, and names every gap.

// Record types and statement versions of a case set.
const (
	RecordTypeCaseBundle = "case_bundle"
	CaseBundleVersion    = "case_bundle/v1"
	RecordTypeCaseSet    = "case_set"
	CaseSetVersion       = "case_set/v1"
)

// The payloads a case bundle carries: CasePayloadsNone carries every
// record's Capsule and header and withholds every payload with its digest;
// CasePayloadsSelected carries every payload too, none missing.
const (
	CasePayloadsNone     = "none"
	CasePayloadsSelected = "selected"
)

// A case book (evidencebook#1209) is rooted at a subject_root of kind case;
// the person it is about is that root's salted field commitment
// PersonField, opening held by the holder, absent when the source names no
// person. A person's case set commits its person the same way.
const (
	PersonField     = "counterparty_ref"
	caseSubjectKind = "case"
	caseLogInfix    = "/case/"
)

// The record types a book publishes an action as (capsulectl's booklog.go,
// capsuleIDOf): an own_capsule is the published Capsule itself, a
// published_capsule wraps one sealed elsewhere. Every other record of a case
// book is the book's bookkeeping.
const (
	recordTypeOwnCapsule       = "own_capsule"
	recordTypePublishedCapsule = "published_capsule"
	recordTypeBackfilledEntry  = "backfilled_entry"
	recordTypeBackfillImport   = "backfill_import"
	provenanceBackfilled       = "backfilled"
)

// CaseSetLimit is what no report over a case set shows, stated once per
// report beside its case lines (as evidencebook.ReportLimit is for windows).
const CaseSetLimit = "Each case is the holder's signed snapshot of its book at the tree listed: it does not show that the holder never signed another tree for the same case, nor that this is the case's latest state. The records' field values are the holder's word. The \"added later\" mark is the holder's own word; this page does not check it. The set lists the case books the shelf held when it was sealed; no proof shows that none was left out."

// CaseBundleStatement is the statement of a case_bundle record.
// BundleDigest is the case bundle's own digest (evidencebook.VerifyBundle's
// Digest); the record's payload commitment is the SHA-256 of the bytes held,
// a different digest, as a held_bundle keeps them apart.
type CaseBundleStatement struct {
	RecordVersion string `json:"record_version"`
	Case          string `json:"case"`
	LogID         string `json:"log_id"`
	Entries       uint64 `json:"entries"`
	Root          string `json:"root"`
	Payloads      string `json:"payloads"`
	BundleDigest  string `json:"bundle_digest"`
}

// CaseSetEntry is one case of a set: the placed shape of window_close/v2
// ({log_id, entries, root}) with the case id and its case_bundle record.
type CaseSetEntry struct {
	Case    string `json:"case"`
	LogID   string `json:"log_id"`
	Entries uint64 `json:"entries"`
	Root    string `json:"root"`
	Record  string `json:"record"`
}

// CaseSetStatement is the statement of a case_set record; Cases are sorted
// by log id.
type CaseSetStatement struct {
	RecordVersion string           `json:"record_version"`
	Base          string           `json:"base"`
	Selection     CaseSetSelection `json:"selection"`
	Cases         []CaseSetEntry   `json:"cases"`
}

// CaseSetSelection is which case books of the shelf a set holds: every one
// (all), or one person's (person). A person's set never carries the
// person's id in clear text (Sherlock2 on evidencebook#1210): the case_set
// record commits it as its own PersonField, and a case's commitment uses a
// fresh nonce, so their equality is checked by the holder with its openings
// when the set is sealed and is the holder's word to anyone else. It is an
// object so a later kind needs no new version.
type CaseSetSelection struct {
	Kind string `json:"kind"`
	// Period, when set, keeps only the cases whose first source row falls
	// in it (evidencebook#1219); a set sealed without one has none.
	Period *CasePeriod `json:"period,omitempty"`
}

// CasePeriod is a UTC period of whole calendar days, both ends inclusive:
// from 00:00:00Z of From to the end of To. A case belongs to the period its
// first source row happened in (CaseSourceStart), so the cases of two
// consecutive periods never overlap. The import window and a record's
// committed_at say when the case was imported, never when it happened.
type CasePeriod struct {
	From string `json:"from"`
	To   string `json:"to"`
}

const casePeriodDay = "2006-01-02"

// ParseCasePeriod reads a period's two UTC dates (YYYY-MM-DD) into its
// half-open interval [start, end).
func ParseCasePeriod(p CasePeriod) (start, end time.Time, err error) {
	from, err := time.Parse(casePeriodDay, p.From)
	if err != nil {
		return start, end, fmt.Errorf("period from %q is not a UTC date YYYY-MM-DD", p.From)
	}
	to, err := time.Parse(casePeriodDay, p.To)
	if err != nil {
		return start, end, fmt.Errorf("period to %q is not a UTC date YYYY-MM-DD", p.To)
	}
	if to.Before(from) {
		return start, end, fmt.Errorf("period from %s is after its to %s", p.From, p.To)
	}
	return from, to.AddDate(0, 0, 1), nil
}

// CaseSourceStart is the time that decides which period a case belongs to:
// the earliest first-row time (source_time_span.earliest) over the
// backfill_import statements of its book. ok is false when no import
// statement carries a timed row, so the case cannot be placed in a period.
func CaseSourceStart(importStatements [][]byte) (start time.Time, ok bool, err error) {
	for _, raw := range importStatements {
		var st struct {
			Span *struct {
				Earliest string `json:"earliest"`
			} `json:"source_time_span"`
		}
		if err := json.Unmarshal(raw, &st); err != nil {
			return time.Time{}, false, fmt.Errorf("an import record's statement does not read: %w", err)
		}
		if st.Span == nil || st.Span.Earliest == "" {
			continue
		}
		t, err := time.Parse(time.RFC3339Nano, st.Span.Earliest)
		if err != nil {
			return time.Time{}, false, fmt.Errorf("an import record's first source time %q does not read: %w", st.Span.Earliest, err)
		}
		if !ok || t.Before(start) {
			start, ok = t.UTC(), true
		}
	}
	return start, ok, nil
}

// The selection kinds.
const (
	CaseSetSelectionAll    = "all"
	CaseSetSelectionPerson = "person"
)

// CaseLogID is the log id of case caseID's book under the profile's base log id.
func CaseLogID(base, caseID string) string { return base + caseLogInfix + caseID }

// CaseLine is what a set's check read of one case.
type CaseLine struct {
	Case    string `json:"case"`
	LogID   string `json:"log_id"`
	Entries uint64 `json:"entries"`
	// Record is the id of the case_bundle record the set lists for the case,
	// which the Result's claims cite.
	Record string `json:"record,omitempty"`
	// NotCarried is true when the case's bundle is left out of this copy and
	// only its payload commitment is carried: the case's statement and its place in the set are checked,
	// its book is not in this copy, and it is fetched by Evidence Request.
	NotCarried bool `json:"not_carried,omitempty"`
	// Fetched is true when the case's bundle is not in this copy but was
	// fetched by Evidence Request (CaseSetOptions.Fetched) and checked here
	// exactly as a carried one.
	Fetched bool `json:"fetched,omitempty"`
	// Findings are this case's own findings, also in the set's Findings.
	Findings []string `json:"findings,omitempty"`
	// Person says the case's root commits the person it is about.
	Person bool `json:"person"`
	// FirstSource is the time of the case's first source row, read from the
	// import records its bundle carries; empty when none carries a timed row.
	FirstSource string `json:"first_source,omitempty"`
	// firstSourceErr is why FirstSource could not be read. It is a finding
	// only for a set that states a period: a set without one never read the
	// time, and an unreadable one must not newly refuse it.
	firstSourceErr string
	// Payloads is the case bundle's payloads mode: under CasePayloadsNone
	// the conversation text the case was judged on is not in the copy.
	Payloads string `json:"payloads"`
	// Capsules is how many published Capsules the case holds (its
	// bookkeeping aside), Imported how many of them the holder marked as
	// imported, Own the rest (the holder's other published records, such as
	// such as judgments: the records alone do not tell a judgment from a
	// conversation published live), and BackfillOnly whether every one was
	// imported (Own is 0).
	Capsules     int    `json:"capsules"`
	Imported     int    `json:"imported"`
	Own          int    `json:"own"`
	BackfillOnly bool   `json:"backfill_only"`
	Line         string `json:"line"`
	// recordNames holds, for each record of the case book its bundle carries,
	// the ids it is known by.
	recordNames [][]string
}

// CaseSetCoverage is what a case set's check found. A set passes only when
// Findings is empty.
type CaseSetCoverage struct {
	Selection string `json:"selection"`
	// Period is the UTC period the set states, nil for a set of no period.
	Period *CasePeriod `json:"period,omitempty"`
	Cases  []CaseLine  `json:"cases"`
	// TextWithheld is true when any case's payloads are withheld: the page
	// must then say the conversation text is not in this copy (Sherlock2
	// on evidencebook#1210, rule R13).
	TextWithheld bool `json:"text_withheld"`
	// BackfillOnly is true when every case is (and there is at least one).
	BackfillOnly bool `json:"backfill_only"`
	// SourceBackfillOnly is true when every case holds at least one record
	// the holder marked as imported (and there is at least one case): the
	// imported mark is the holder's own claim, and the check does not read the
	// holder's other published records as conversations or as judgments. A
	// Result may read backfill-only (coverage_report) only when it holds.
	SourceBackfillOnly bool `json:"source_backfill_only"`
	// Own is the number of published records no case marks as imported.
	Own int `json:"own"`
	// NotCarried is how many of the set's cases the holder withheld by
	// commitment (see CaseLine.NotCarried); the rest, len(Cases)-NotCarried,
	// are checked in full.
	NotCarried int `json:"not_carried"`
	// NoExampleFailed and NoExamplePassed name the requirements (claims'
	// requirement_ref) some case of the set failed, or met, that no carried
	// case shows so; set only when NotCarried is not 0 (evidencebook#2486).
	NoExampleFailed []string `json:"no_example_failed,omitempty"`
	NoExamplePassed []string `json:"no_example_passed,omitempty"`
	// noExampleQualified says the two name their contract, so no statement of
	// the page's contract is put on them.
	noExampleQualified bool
	Findings           []string `json:"findings"`
	Limit              string   `json:"limit"`
}

// CaseSetOptions is what a verifier of a case set brings: the holder's
// checkpoint key id, obtained independently of the bundle (a key read from
// it would let whoever built it stand in for the holder).
type CaseSetOptions struct {
	CheckpointKey string
	// Fetched holds case bundles the bundle leaves out (CaseBundleNotCarried)
	// and the verifier fetched by Evidence Request, by case_bundle record id.
	// Each must be the payload its record's signed commitment names; it is
	// then checked exactly as a carried case (evidencebook#2125).
	Fetched map[string][]byte
	// ProducerKeys are the public COSE_Keys the caller accepts for ML-DSA
	// producer signatures (View.ProducerKeys). A record signed with ML-DSA
	// whose key is not among them is not checked, which is a finding.
	ProducerKeys []cosekey.Key
}

// CaseBundleRecord is a case_bundle record as a checker reads it: its id,
// its statement and the bytes of its payload, nil when not carried.
type CaseBundleRecord struct {
	RecordID  string
	Statement []byte
	Payload   []byte
	// Commitment is the payload commitment the record's verified header
	// states, empty when it states none or several.
	Commitment string
	// fetched says Payload was fetched, not carried; fetchMismatch that a
	// fetched payload is not the one Commitment names.
	fetched, fetchMismatch bool
}

// CaseSetRecord is a case_set record as a checker reads it: its statement
// and its field commitments.
type CaseSetRecord struct {
	Statement        []byte
	FieldCommitments map[string]string
}

// CaseSetInput is everything a case set's check reads: the Result document,
// the case_set records it cites (by id), and the case_bundle records it or
// the set names. capsulectl fills it from the book before sealing a Result;
// VerifyCaseSet fills it from a bundle.
type CaseSetInput struct {
	Result  []byte
	Sets    map[string]CaseSetRecord
	Bundles map[string]CaseBundleRecord
	// ProducerKeys are the ML-DSA public COSE_Keys the case bundles' record
	// signatures are checked under (View.ProducerKeys).
	ProducerKeys []cosekey.Key
	// File is the report's own file, or nil when there is none to compare a
	// case book with.
	File *CaseSetFile
}

// CaseSetFile is what the report's own file holds: how many records, and
// every id one of them is known by (recordNames).
type CaseSetFile struct {
	Records int
	Names   map[string]bool
	// IDs are the record ids alone.
	IDs map[string]bool
	// Unread is true when a record's header is withheld, so only its id was
	// compared.
	Unread bool
}

// decodeStrictJSON decodes raw into v, refusing an unknown member and
// trailing data.
func decodeStrictJSON(raw []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errors.New("trailing data")
	}
	return nil
}

// CitesCaseRecords reports whether a Result's claims cite any case_set or
// case_bundle record among records (the record types by id). Such a Result
// is checked as a report over a case set.
func CitesCaseRecords(result []byte, recordTypes map[string]string) bool {
	cited, err := resultEvidence(result)
	if err != nil {
		return false
	}
	for id := range cited {
		if t := recordTypes[id]; t == RecordTypeCaseSet || t == RecordTypeCaseBundle {
			return true
		}
	}
	return false
}

// resultEvidence is every digest any claim of result cites, with the number
// of claims citing it. It reads the document's shape (evidenceresult.Decode)
// but not its record-dependent rules: a close or calibration claim needs the
// records it cites, which the caller's own Result gate (resultplugin.CheckResult)
// supplies, so a Result that passed that gate is never read here as citing
// nothing.
func resultEvidence(result []byte) (map[string]int, error) {
	if _, err := evidenceresult.Decode(result); err != nil {
		return nil, err
	}
	var doc struct {
		Claims []struct {
			Evidence []struct {
				Digest string `json:"digest"`
			} `json:"evidence"`
		} `json:"claims"`
	}
	if err := json.Unmarshal(result, &doc); err != nil {
		return nil, err
	}
	cited := make(map[string]int)
	for _, claim := range doc.Claims {
		seen := make(map[string]bool)
		for _, e := range claim.Evidence {
			if e.Digest != "" && !seen[e.Digest] {
				seen[e.Digest] = true
				cited[e.Digest]++
			}
		}
	}
	return cited, nil
}

// rulesWithoutExample is, from the Result's claims, the requirements some listed case did not meet, and some met, that no case carried
// in this copy shows so, each sorted. A claim is of the case whose
// case_bundle record it cites; one citing none of the set's, or with another
// verdict, is not an example of anything.
func rulesWithoutExample(result []byte, cases []CaseLine) (failed, passed []string, qualified bool, err error) {
	var doc struct {
		Claims []struct {
			Contract    string `json:"contract_ref"`
			Requirement string `json:"requirement_ref"`
			Verdict     string `json:"verdict"`
			Evidence    []struct {
				Digest string `json:"digest"`
			} `json:"evidence"`
		} `json:"claims"`
	}
	if err := json.Unmarshal(result, &doc); err != nil {
		return nil, nil, false, err
	}
	carried := make(map[string]bool, len(cases))
	for _, line := range cases {
		carried[line.Record] = !line.NotCarried
	}
	// shown[verdict][contract, requirement]: false until a carried case shows
	// it. Two contracts may name one requirement id, each with its examples.
	shown := map[string]map[[2]string]bool{"not_met": {}, "met": {}}
	contracts := map[string]bool{}
	for _, claim := range doc.Claims {
		contracts[claim.Contract] = true
		rule, rules := claim.Requirement, shown[claim.Verdict]
		if rule == "" || rules == nil {
			continue
		}
		// A claim over several cases passes in each of them, so any carried one
		// shows a pass; a failure may be in any of them, so it is shown only
		// when all are carried.
		cited, held := 0, 0
		for _, e := range claim.Evidence {
			if isCarried, listed := carried[e.Digest]; listed {
				cited++
				if isCarried {
					held++
				}
			}
		}
		if cited > 0 {
			key := [2]string{claim.Contract, rule}
			shows := held > 0
			if claim.Verdict == "not_met" {
				shows = held == cited
			}
			rules[key] = rules[key] || shows
		}
	}
	uncovered := func(verdict string) []string {
		var out []string
		for key, ok := range shown[verdict] {
			if !ok {
				// Over several contracts the id alone does not say which
				// requirement, so it carries its contract, and no one
				// contract's statement is put on it.
				if len(contracts) > 1 {
					out = append(out, fmt.Sprintf("%s (%s)", key[1], key[0]))
				} else {
					out = append(out, key[1])
				}
			}
		}
		slices.Sort(out)
		return out
	}
	return uncovered("not_met"), uncovered("met"), len(contracts) > 1, nil
}

// CheckCaseSet checks a Result over a case set; the Result gate itself
// (resultplugin.CheckResult) is the caller's, run over its own records before this.
// It checks that the Result cites exactly one
// case_set, every case_bundle it cites is listed there, and every listed
// case is cited; each listed case's bundle, unless it is left out by its
// payload commitment (not carried), is checked by CheckCaseBundle
// under key; the set's identities and selection hold; and the Result's
// coverage_report reads backfill-only exactly when the cases are. Every gap
// is a finding; err is for input that cannot be read at all.
func CheckCaseSet(in CaseSetInput, key string) (CaseSetCoverage, error) {
	out := CaseSetCoverage{Cases: []CaseLine{}, Findings: []string{}, Limit: CaseSetLimit}
	key = checkpointKeyID(key)
	if key == "" {
		return out, errors.New("the holder's checkpoint key is required, obtained independently of the bundle")
	}
	cited, err := resultEvidence(in.Result)
	if err != nil {
		return out, fmt.Errorf("the Result is not a valid Evidence Result v0: %w", err)
	}
	var setIDs []string
	for id := range in.Sets {
		if cited[id] > 0 {
			setIDs = append(setIDs, id)
		}
	}
	sort.Strings(setIDs)
	citedBundles := make([]string, 0)
	for id := range in.Bundles {
		if cited[id] > 0 {
			citedBundles = append(citedBundles, id)
		}
	}
	sort.Strings(citedBundles)
	finding := func(format string, args ...any) { out.Findings = append(out.Findings, fmt.Sprintf(format, args...)) }
	switch len(setIDs) {
	case 0:
		finding("the Result cites %d case bundle(s) but no case set: a report over case books cites exactly one case_set", len(citedBundles))
		return out, nil
	case 1:
	default:
		finding("the Result cites %d case sets (%s), not one", len(setIDs), strings.Join(setIDs, ", "))
		return out, nil
	}
	var set CaseSetStatement
	setRecord := in.Sets[setIDs[0]]
	if err := decodeStrictJSON(setRecord.Statement, &set); err != nil || set.RecordVersion != CaseSetVersion {
		finding("case set %s does not carry a %s statement", setIDs[0], CaseSetVersion)
		return out, nil
	}
	out.Selection = set.Selection.Kind
	var periodStart, periodEnd time.Time
	if p := set.Selection.Period; p != nil {
		out.Period = p
		var err error
		if periodStart, periodEnd, err = ParseCasePeriod(*p); err != nil {
			finding("case set states a period that cannot be read: %v", err)
			out.Period = nil
		}
	}
	byPerson := set.Selection.Kind == CaseSetSelectionPerson
	switch {
	case set.Selection.Kind != CaseSetSelectionAll && !byPerson:
		finding("case set selection %q is neither %q nor %q", set.Selection.Kind, CaseSetSelectionAll, CaseSetSelectionPerson)
	case byPerson && setRecord.FieldCommitments[PersonField] == "":
		finding("case set selects one person's cases but commits no person")
	}
	if set.Base == "" {
		finding("case set names no base log id")
	}
	if len(set.Cases) == 0 {
		finding("the case set lists no case")
	}
	listed := make(map[string]bool, len(set.Cases))
	seenCase := make(map[string]bool, len(set.Cases))
	seenLog := make(map[string]bool, len(set.Cases))
	for i, entry := range set.Cases {
		caseStart := len(out.Findings)
		if i > 0 && set.Cases[i-1].LogID >= entry.LogID {
			finding("case set is not sorted by log id with each once: %s follows %s", entry.LogID, set.Cases[i-1].LogID)
		}
		if seenCase[entry.Case] {
			finding("case %s is listed twice", entry.Case)
		}
		if seenLog[entry.LogID] {
			finding("log %s is listed twice", entry.LogID)
		}
		seenCase[entry.Case], seenLog[entry.LogID], listed[entry.Record] = true, true, true
		if want := CaseLogID(set.Base, entry.Case); entry.LogID != want {
			finding("case %s is listed in log %s, not %s", entry.Case, entry.LogID, want)
		}
		record, ok := in.Bundles[entry.Record]
		if !ok {
			finding("case %s's case_bundle %s is not carried", entry.Case, entry.Record)
			continue
		}
		if cited[entry.Record] == 0 {
			finding("case %s is not cited by any claim", entry.Case)
		}
		line, caseFindings := checkCaseBundleRecord(entry, record, key, in.ProducerKeys)
		if !line.NotCarried && line.Line != "" {
			line.Line += overlapSentence(line.recordNames, line.Entries, in.File)
		}
		out.Findings = append(out.Findings, caseFindings...)
		if byPerson && !line.Person && !line.NotCarried {
			finding("case %s names no person, so it cannot be in one person's set", entry.Case)
		}
		if out.Period != nil && record.Payload != nil {
			switch first, err := time.Parse(time.RFC3339Nano, line.FirstSource); {
			case line.firstSourceErr != "":
				finding("case %s: %s", entry.Case, line.firstSourceErr)
			case line.FirstSource == "":
				finding("case %s carries no timed source row, so it cannot be placed in the period %s to %s", entry.Case, out.Period.From, out.Period.To)
			case err == nil && (first.Before(periodStart) || !first.Before(periodEnd)):
				finding("case %s's first source row is %s, outside the set's period %s to %s (UTC)", entry.Case, line.FirstSource, out.Period.From, out.Period.To)
			}
		}
		out.TextWithheld = out.TextWithheld || line.Payloads != CasePayloadsSelected || line.NotCarried
		if len(out.Findings) > caseStart {
			line.Findings = append([]string(nil), out.Findings[caseStart:]...)
		}
		out.Cases = append(out.Cases, line)
	}
	for _, id := range citedBundles {
		if !listed[id] {
			finding("the Result cites case_bundle %s, which case set %s does not list", id, setIDs[0])
		}
	}
	// Only the carried cases can say whether the set is backfill-only: a case
	// whose book is not in this copy neither confirms nor refutes it.
	for _, line := range out.Cases {
		if line.NotCarried {
			out.NotCarried++
		}
	}
	if out.NotCarried > 0 {
		failed, passed, qualified, err := rulesWithoutExample(in.Result, out.Cases)
		if err != nil {
			return out, err
		}
		out.NoExampleFailed, out.NoExamplePassed, out.noExampleQualified = failed, passed, qualified
	}
	carried := len(out.Cases) - out.NotCarried
	carriedBackfill, carriedSource := carried > 0, carried > 0
	for _, line := range out.Cases {
		if line.NotCarried {
			continue
		}
		carriedBackfill = carriedBackfill && line.BackfillOnly
		carriedSource = carriedSource && line.Imported > 0
		out.Own += line.Own
	}
	// The set reads backfill-only to a page only when every case was read.
	out.BackfillOnly = carriedBackfill && out.NotCarried == 0
	out.SourceBackfillOnly = carriedSource && out.NotCarried == 0
	// The holder's other published records (judgments, say) may
	// sit beside the imported ones: a Result reads backfill-only for the
	// conversations the cases hold, so only a case with no imported record
	// contradicts it (evidencebook#1227).
	switch stated := presentation.BackfillOnly(in.Result); {
	case carried == 0 && out.NotCarried > 0:
		// No carried case to read it from: the Result's reading stays the
		// holder's word.
	case stated && !carriedSource:
		finding("the Result's coverage_report reads backfill-only, but a case of the set holds no record marked as imported")
	case !stated && out.BackfillOnly:
		finding("every record of the case set was imported, but the Result's coverage_report does not read backfill-only")
	}
	return out, nil
}

// checkCaseBundleRecord checks one case_bundle record against its set
// entry, then its bundle.
func checkCaseBundleRecord(entry CaseSetEntry, record CaseBundleRecord, key string, producerKeys []cosekey.Key) (CaseLine, []string) {
	line := CaseLine{Case: entry.Case, LogID: entry.LogID, Entries: entry.Entries, Record: entry.Record}
	var st CaseBundleStatement
	if err := decodeStrictJSON(record.Statement, &st); err != nil || st.RecordVersion != CaseBundleVersion {
		return line, []string{fmt.Sprintf("case %s's record %s does not carry a %s statement", entry.Case, record.RecordID, CaseBundleVersion)}
	}
	var findings []string
	if st.Case != entry.Case || st.LogID != entry.LogID || st.Entries != entry.Entries || st.Root != entry.Root {
		findings = append(findings, fmt.Sprintf("case %s's case_bundle states %s at %d records, not the %s at %d the set lists", entry.Case, st.LogID, st.Entries, entry.LogID, entry.Entries))
	}
	if record.fetchMismatch {
		line.NotCarried, line.Record, line.Payloads = true, entry.Record, st.Payloads
		return line, append(findings, fmt.Sprintf("case %s: the fetched bundle is not the one its case_bundle's payload commitment names", entry.Case))
	}
	if CaseBundleNotCarried(record) {
		if st.Payloads != CasePayloadsNone && st.Payloads != CasePayloadsSelected {
			return line, append(findings, fmt.Sprintf("case %s: its case_bundle states payloads %q, neither %q nor %q", entry.Case, st.Payloads, CasePayloadsNone, CasePayloadsSelected))
		}
		line.NotCarried, line.Record, line.Payloads = true, entry.Record, st.Payloads
		line.Line = fmt.Sprintf("case %s: its own book holds %d records at its signed checkpoint. That book is not in this copy.", entry.Case, entry.Entries)
		return line, findings
	}
	if record.Payload == nil {
		return line, append(findings, fmt.Sprintf("case %s's bundle is not carried", entry.Case))
	}
	checked, more := CheckCaseBundleWithKeys(st, record.Payload, key, producerKeys)
	checked.Case, checked.LogID, checked.Entries, checked.Record = entry.Case, entry.LogID, entry.Entries, entry.Record
	checked.Fetched = record.fetched
	return checked, append(findings, more...)
}

// NotCarriedLimit is the sentence `report coverage` adds to the set's limit
// when some cases are not carried, empty otherwise. The page does not carry it:
// the viewer's case-set banner states the not-carried cases itself.
func (c CaseSetCoverage) NotCarriedLimit() string {
	switch {
	case c.NotCarried == 0:
		return ""
	case c.NotCarried == 1:
		return fmt.Sprintf("1 of the %d cases is not carried in this copy: only its payload commitment is here, so its book is not checked on this page; fetch it by Evidence Request.", len(c.Cases))
	}
	return fmt.Sprintf("%d of the %d cases are not carried in this copy: only the payload commitment of each is here, so their books are not checked on this page; fetch them by Evidence Request.", c.NotCarried, len(c.Cases))
}

// CaseBundleNotCarried reports whether a case_bundle record's bundle is left
// out by its commitment: the record's header is verified and states the one
// payload commitment, and the payload itself is absent. The commitment is
// signed in the header, so a fetched bundle is checked against it; the
// statement and the set entry are checked as for a carried case. It is the one
// place a caller (the case set check, an Evidence Request fetch) reads the
// rule. A record the bundle does not carry at all is a gap, a finding.
func CaseBundleNotCarried(record CaseBundleRecord) bool {
	return record.Payload == nil && record.Commitment != ""
}

// CheckCaseBundle checks a case bundle (the payload of a case_bundle record)
// against the record's statement: it verifies in full; its anchor is signed
// under key at exactly the stated {log_id, entries, root}; it carries every
// record seq 1..entries with its header verified; seq 1 is the case's
// subject_root (kind case, membership log, subject id the case); its payloads are all carried (selected) or all
// withheld (none). Every record's producer signature must check: an Ed25519
// record carries its key, and an ML-DSA record needs it from the caller
// (CheckCaseBundleWithKeys). It returns the case's line and every finding.
func CheckCaseBundle(st CaseBundleStatement, payload []byte, key string) (CaseLine, []string) {
	return CheckCaseBundleWithKeys(st, payload, key, nil)
}

// CheckCaseBundleWithKeys is CheckCaseBundle judging ML-DSA producer
// signatures under keys (View.ProducerKeys); a record signed with a key not
// among them is a finding that says its signature could not be checked.
func CheckCaseBundleWithKeys(st CaseBundleStatement, payload []byte, key string, keys []cosekey.Key) (CaseLine, []string) {
	key = checkpointKeyID(key)
	line := CaseLine{Case: st.Case, LogID: st.LogID, Entries: st.Entries, Payloads: st.Payloads}
	fail := func(format string, args ...any) (CaseLine, []string) {
		return line, []string{fmt.Sprintf("case %s: ", st.Case) + fmt.Sprintf(format, args...)}
	}
	if st.Payloads != CasePayloadsNone && st.Payloads != CasePayloadsSelected {
		return fail("its case_bundle states payloads %q, neither %q nor %q", st.Payloads, CasePayloadsNone, CasePayloadsSelected)
	}
	verified, err := evidencebook.VerifyBundle(payload)
	if err != nil {
		if refusedForRecordSignatures(err) {
			return fail("%s", strings.Join(recordSignatureProblems(payload, keys), "; "))
		}
		return fail("its bundle does not verify: %v", err)
	}
	if verified.Digest != st.BundleDigest {
		return fail("its bundle is %s, not the %s its case_bundle names", verified.Digest, st.BundleDigest)
	}
	// An unsigned checkpoint is said so before anything else: it also makes the
	// verifier withhold interval coverage and membership
	// (checkpoint_unverified), which FullyVerified would report as a failure
	// that sends the caller looking for another fault.
	if !verified.AnchorAuthenticated {
		return fail("its bundle's checkpoint is not signed")
	}
	if err := verified.FullyVerified(); err != nil {
		return fail("its bundle does not verify in full: %v", err)
	}
	// The anchor and interval are checked before any record is read, and
	// the walk below is bounded by the records the bundle verifiably
	// carries, never by a count the statement claims.
	entries, ok := mmr.LeafCount(verified.Anchor.MMRSize)
	switch {
	case !verified.AnchorAuthenticated:
		return fail("its bundle's checkpoint is not signed")
	case verified.AnchorKeyID != key:
		// Never name the key the bundle is anchored under: the holder's key
		// is obtained independently of the bundle (#1263). key is already
		// the holder's here (the set verified under it, or the holder seals),
		// so the fault is the case bundle, not the key.
		return fail("its bundle is not anchored under the holder checkpoint key the set is checked under (%s); a case bundle under another key is not the holder's case", key)
	case verified.LogID != st.LogID || !ok || entries != st.Entries || verified.Anchor.Root != st.Root:
		return fail("its bundle is anchored at log %s, a tree of %d records, not the %s at %d records the set lists", verified.LogID, entries, st.LogID, st.Entries)
	case verified.IntervalFirst != 1 || verified.IntervalLast != st.Entries || uint64(len(verified.Records)) != st.Entries:
		return fail("its bundle covers records %d..%d (%d carried), not 1..%d", verified.IntervalFirst, verified.IntervalLast, len(verified.Records), st.Entries)
	}
	wire, err := readCaseWire(payload)
	if err != nil {
		return fail("its bundle: %v", err)
	}
	var findings []string
	finding := func(format string, args ...any) {
		findings = append(findings, fmt.Sprintf("case %s: ", st.Case)+fmt.Sprintf(format, args...))
	}
	bySeq := make(map[uint64]evidencebook.PeerRecord, len(verified.Records))
	for _, r := range verified.Records {
		bySeq[r.Seq] = r
	}
	if st.Payloads == CasePayloadsNone {
		// Nothing but the records' headers may travel: no payload, and no
		// disclosed member of a record whose header is inside its Capsule
		// (an own_capsule's agent_input is its payload), nor any member but
		// a wrapper record's header.
		if n := len(verified.Payloads); n > 0 {
			finding("its bundle carries %d payloads, under payloads %s", n, st.Payloads)
		}
		for _, id := range sortedKeys(wire.disclosed) {
			for _, member := range wire.disclosed[id] {
				if wire.inlineHeader[id] || member != evidencebook.HeaderMember {
					finding("its bundle discloses %s of record %s, under payloads %s", member, id, st.Payloads)
				}
			}
		}
	}
	for _, problem := range recordSignatureProblems(payload, keys) {
		finding("%s", problem)
	}
	imported, own := 0, 0
	var imports [][]byte
	for seq := uint64(1); seq <= st.Entries; seq++ {
		r, ok := bySeq[seq]
		if ok && r.Header != nil && r.HeaderVerified {
			line.recordNames = append(line.recordNames, recordNames(r))
		}
		if !ok || r.Header == nil || !r.HeaderVerified || !r.CapsuleOK {
			finding("record %d is not carried with its header and Capsule verified", seq)
			continue
		}
		h := *r.Header
		if st.Payloads == CasePayloadsSelected {
			for _, c := range h.PayloadCommitments {
				if _, carried := verified.Payloads[c]; !carried {
					finding("record %d's payload %s is not carried, under payloads %s", seq, c, st.Payloads)
				}
			}
		}
		if seq == 1 {
			var root evidencebook.SubjectRootStatement
			if wire.root != r.RecordID || h.RecordType != evidencebook.RecordTypeSubjectRoot || decodeStrictJSON(h.Statement, &root) != nil ||
				root.SubjectKind != caseSubjectKind || root.SubjectID != st.Case || root.Membership != evidencebook.MembershipLog {
				finding("its bundle is not rooted at record 1, the subject_root of case %s (kind %s, membership %s)", st.Case, caseSubjectKind, evidencebook.MembershipLog)
			}
			line.Person = h.FieldCommitments[PersonField] != ""
			continue
		}
		if h.RecordType == recordTypeBackfillImport {
			imports = append(imports, h.Statement)
		}
		isImported, publishes, readable := publishedProvenance(r, wire.capsules, verified.Payloads)
		if !publishes {
			continue
		}
		line.Capsules++
		if !readable {
			if st.Payloads == CasePayloadsNone && h.RecordType == recordTypePublishedCapsule {
				finding("record %d wraps a Capsule sealed elsewhere, whose provenance mode is in its payload, withheld under payloads none: seal this case with payloads selected", seq)
			} else {
				finding("record %d publishes a Capsule whose provenance mode its bundle does not carry", seq)
			}
		}
		if isImported {
			imported++
		} else {
			own++
		}
	}
	line.Imported, line.Own = imported, own
	line.BackfillOnly = own == 0 && line.Capsules > 0
	if first, ok, err := CaseSourceStart(imports); err != nil {
		line.firstSourceErr = err.Error()
	} else if ok {
		line.FirstSource = first.Format(time.RFC3339Nano)
	}
	// "Imported" is said as what it means to a reader: added later from
	// older logs, on the holder's word (evidencebook#1274).
	var how string
	switch {
	case line.BackfillOnly:
		how = "all marked as added later from older logs"
	case line.Imported == 0:
		how = "none marked as added later from older logs"
	default:
		how = fmt.Sprintf("%d marked as added later from older logs, %d not marked that way", line.Imported, line.Own)
	}
	text := ""
	if st.Payloads != CasePayloadsSelected {
		text = "; its conversation text is not in this copy"
	}
	line.Line = fmt.Sprintf("case %s: its own book, the records of this one conversation, holds %d at its signed checkpoint, %s, %s%s.", st.Case, st.Entries, publishedCount(line.Capsules), how, text)
	return line, findings
}

func publishedCount(n int) string {
	if n == 1 {
		return "1 of them a published Capsule"
	}
	return fmt.Sprintf("%d of them published Capsules", n)
}

// recordNames are the ids a record is known by: its own, and, for a record
// that publishes a Capsule, that Capsule's (subject_ref). A migrated entry
// publishes one only when its statement says so.
func recordNames(r evidencebook.PeerRecord) []string {
	publishes := false
	switch r.Header.RecordType {
	case recordTypeOwnCapsule, recordTypePublishedCapsule:
		publishes = true
	case recordTypeBackfilledEntry:
		var st struct {
			Capsule bool `json:"capsule"`
		}
		publishes = len(r.Header.PayloadCommitments) > 0 || (json.Unmarshal(r.Header.Statement, &st) == nil && st.Capsule)
	}
	if publishes && r.Header.SubjectRef != "" {
		return []string{r.RecordID, r.Header.SubjectRef}
	}
	return []string{r.RecordID}
}

// overlapSentence says how many of the case book's records the report's own
// file also carries (actionstate#3439): a Capsule published into both books
// is in both. It says nothing unless every record was compared.
func overlapSentence(book [][]string, entries uint64, file *CaseSetFile) string {
	if file == nil || uint64(len(book)) != entries {
		return ""
	}
	shared, byID := 0, 0
	for _, names := range book {
		if slices.ContainsFunc(names, func(n string) bool { return file.Names[n] }) {
			shared++
		}
		// names[0] is the record's own id.
		if file.IDs[names[0]] {
			byID++
		}
	}
	// The sentence claims no more than was compared.
	opening, none := " ", "None"
	if file.Unread {
		// Only record ids were compared over the whole file. A Capsule found
		// under another record id leaves no number to state by record id,
		// and no whole count of Capsules, so nothing is said.
		if shared != byID {
			return ""
		}
		opening, none = " By record id, ", "none"
	}
	switch shared {
	case 0:
		return fmt.Sprintf("%s%s of the %d is counted in this file's %d.", opening, none, entries, file.Records)
	case 1:
		return fmt.Sprintf("%s1 of the %d is also among this file's %d.", opening, entries, file.Records)
	}
	return fmt.Sprintf("%s%d of the %d are also among this file's %d.", opening, shared, entries, file.Records)
}

// caseWire is what a case set reads from a bundle's own JSON beyond what
// evidencebook.VerifyBundle returns: its root, the Capsules its records
// are, which of them carry their header inside (an own_capsule), and the
// members it discloses per record.
type caseWire struct {
	root         string
	capsules     map[string]bundleCapsule
	inlineHeader map[string]bool
	disclosed    map[string][]string
}

// readCaseWire reads a bundle that has verified.
func readCaseWire(bundle []byte) (caseWire, error) {
	var wire struct {
		Root        string                                `json:"root"`
		Records     []json.RawMessage                     `json:"records"`
		Disclosures map[string]map[string]json.RawMessage `json:"disclosures"`
	}
	if err := json.Unmarshal(bundle, &wire); err != nil {
		return caseWire{}, err
	}
	out := caseWire{root: wire.Root, capsules: map[string]bundleCapsule{}, inlineHeader: map[string]bool{}, disclosed: map[string][]string{}}
	for _, raw := range wire.Records {
		var c bundleCapsule
		var members map[string]json.RawMessage
		if json.Unmarshal(raw, &c) != nil || json.Unmarshal(raw, &members) != nil || c.CapsuleID == "" {
			return caseWire{}, errors.New("a record is not a Capsule")
		}
		out.capsules[c.CapsuleID] = c
		_, out.inlineHeader[c.CapsuleID] = members[evidencebook.RecordHeaderMember]
	}
	for id, members := range wire.Disclosures {
		for member := range members {
			out.disclosed[id] = append(out.disclosed[id], member)
		}
		sort.Strings(out.disclosed[id])
	}
	return out, nil
}

// publishedProvenance reads whether a case book record publishes a Capsule,
// by capsulectl's rule (booklog.go, capsuleIDOf and backfilledCapsule), and
// whether it was imported: an own_capsule or published_capsule by its
// Capsule's provenance_mode.mode, a backfilled_entry (a retired entry `book
// migrate` carried over) by its own statement's. readable is false when the
// mode cannot be read.
func publishedProvenance(r evidencebook.PeerRecord, capsules map[string]bundleCapsule, payloads map[string][]byte) (imported, publishes, readable bool) {
	h := *r.Header
	switch h.RecordType {
	case recordTypeOwnCapsule:
		capsule, ok := capsules[r.RecordID]
		if !ok {
			return false, true, false
		}
		return capsule.ProvenanceMode != nil && capsule.ProvenanceMode.Mode == provenanceBackfilled, true, true
	case recordTypePublishedCapsule:
		// A wrapper carries the Capsule it publishes (subject_ref) as its
		// first payload, committed by its header; withheld, its mode cannot
		// be read.
		if h.SubjectRef == "" {
			return false, false, true
		}
		if len(h.PayloadCommitments) == 0 {
			return false, true, false
		}
		raw, ok := payloads[h.PayloadCommitments[0]]
		if !ok || !wrappedCapsuleIs(raw, h.SubjectRef) {
			return false, true, false
		}
		var capsule bundleCapsule
		if json.Unmarshal(raw, &capsule) != nil {
			return false, true, false
		}
		return capsule.ProvenanceMode != nil && capsule.ProvenanceMode.Mode == provenanceBackfilled, true, true
	case recordTypeBackfilledEntry:
		var st struct {
			ProvenanceMode struct {
				Mode string `json:"mode"`
			} `json:"provenance_mode"`
			Capsule bool `json:"capsule"`
		}
		if err := json.Unmarshal(h.Statement, &st); err != nil {
			return false, true, false
		}
		if len(h.PayloadCommitments) == 0 && !st.Capsule {
			return false, false, true
		}
		return st.ProvenanceMode.Mode == provenanceBackfilled, true, true
	}
	return false, false, true
}

// wrappedCapsuleIs reports whether raw is the Capsule id names: its id
// recomputes from its content (canonical.ComputeCapsuleID), so a wrapped
// Capsule's provenance cannot be edited under its old id. The payload
// commitment binds the bytes to the holder's header, not the content to the
// id.
func wrappedCapsuleIs(raw []byte, id string) bool {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var capsule map[string]interface{}
	if dec.Decode(&capsule) != nil {
		return false
	}
	computed, err := canonical.ComputeCapsuleID(capsule)
	return err == nil && computed == id && capsule["capsule_id"] == id
}

// bundleCapsule is the part of a carried record (a Capsule) a case set
// reads: its id and provenance mode.
type bundleCapsule struct {
	CapsuleID      string `json:"capsule_id"`
	ProvenanceMode *struct {
		Mode string `json:"mode"`
	} `json:"provenance_mode"`
}

// recordSignatureProblems names every record of a bundle whose producer
// signature does not check out: invalid, absent, or (ML-DSA) under a key not
// given. The bundle verifier judges no signature when it has no key, so each
// record is graded here.
func recordSignatureProblems(bundle []byte, keys []cosekey.Key) []string {
	value, err := cli.DecodeBundleJSON(bundle)
	if err != nil {
		return []string{"its records' signatures cannot be read: " + err.Error()}
	}
	records, _ := value["records"].([]interface{})
	var problems []string
	for _, raw := range records {
		record, _ := raw.(map[string]interface{})
		id, _ := record["capsule_id"].(string)
		switch grade, _ := envelope.VerifyRecordSignatureWithKeys(raw, keys); grade {
		case envelope.Authored:
		case envelope.Unclaimed:
			problems = append(problems, fmt.Sprintf("record %s carries no signature", id))
		case envelope.Unchecked:
			problems = append(problems, fmt.Sprintf("record %s's signature could not be checked: the public key it names was not given (pass it with --candidate-key-file)", id))
		default:
			problems = append(problems, fmt.Sprintf("record %s's signature is invalid", id))
		}
	}
	return problems
}

// refusedForRecordSignatures reports whether err is the bundle verifier's
// refusal of a bundle for a producer signature that fails. The store gives it
// no error of its own, so its text is read, and only its opening, which the
// bundle cannot write. The verifier's other refusals (a size limit, a
// malformed bundle) keep their own words.
func refusedForRecordSignatures(err error) bool {
	return err != nil && strings.HasPrefix(err.Error(), evidencebook.ErrInvalid.Error()+": bundle record signatures: ")
}

// checkpointKeyID is a given holder key in the form an anchor's key id is
// written, lower-case hex: capsulectl trusts a key in any letter case
// (evidencebook#1278).
func checkpointKeyID(key string) string { return strings.ToLower(key) }

// VerifyCaseSet checks a report bundle over a case set from the bundle
// alone: it verifies the bundle in full, finds its one Result, and runs
// CheckCaseSet over the case_set and case_bundle records it carries, under
// the holder's checkpoint key obtained independently. An error is for a
// bundle that does not verify, holds no single Result, or is not a report
// over a case set; every gap in one is a finding.
func VerifyCaseSet(bundle []byte, opts CaseSetOptions) (CaseSetCoverage, error) {
	opts.CheckpointKey = checkpointKeyID(opts.CheckpointKey)
	if opts.CheckpointKey == "" {
		return CaseSetCoverage{}, errors.New("the holder's checkpoint key is required, obtained independently of the bundle")
	}
	verified, err := evidencebook.VerifyBundle(bundle)
	if err != nil {
		return CaseSetCoverage{}, err
	}
	// Unsigned is named before FullyVerified: an unsigned checkpoint makes the
	// verifier withhold interval coverage and membership (checkpoint_unverified),
	// which FullyVerified would report as a bundle that does not verify, never as
	// the unsigned checkpoint it is.
	if !verified.AnchorAuthenticated {
		return CaseSetCoverage{}, errors.New("the bundle's checkpoint is not signed, so it is anchored under no key: check a bundle whose checkpoint the holder signed")
	}
	if err := verified.FullyVerified(); err != nil {
		return CaseSetCoverage{}, fmt.Errorf("the bundle does not verify in full: %w", err)
	}
	// The set, the person it commits and the Result are the holder's only
	// when the bundle is anchored under the holder's key: case bundles
	// copied into a bundle another key signs are not the holder's set.
	if verified.AnchorKeyID != opts.CheckpointKey {
		// The message never names the anchor key, which a caller with a
		// wrong key could paste back (#1263).
		return CaseSetCoverage{}, fmt.Errorf("the bundle is not anchored under the given holder checkpoint key (%s): obtain the holder's checkpoint key from the holder, never from the bundle; if this key came from the holder, the bundle is not the holder's", opts.CheckpointKey)
	}
	wire, err := readCaseWire(bundle)
	if err != nil {
		return CaseSetCoverage{}, err
	}
	// The set's own records (the case_set, the case_bundles and the Result)
	// are signed by the holder too.
	if problems := recordSignatureProblems(bundle, opts.ProducerKeys); len(problems) > 0 {
		return CaseSetCoverage{}, fmt.Errorf("the bundle does not verify in full: %s", strings.Join(problems, "; "))
	}
	in := CaseSetInput{Sets: map[string]CaseSetRecord{}, Bundles: map[string]CaseBundleRecord{}, ProducerKeys: opts.ProducerKeys}
	var results []evidencebook.PeerRecord
	// Every record of the file is compared by its id. A record whose header
	// this copy withholds (every built copy carries some: the log's own
	// index and disclosure records) cannot be read for a Capsule it
	// publishes, and the sentence then says it compared record ids.
	in.File = &CaseSetFile{Records: len(verified.Records), Names: map[string]bool{}, IDs: map[string]bool{}}
	for _, r := range verified.Records {
		in.File.Names[r.RecordID], in.File.IDs[r.RecordID] = true, true
		in.File.Unread = in.File.Unread || r.Header == nil || !r.HeaderVerified
		if r.Header != nil && r.HeaderVerified {
			for _, n := range recordNames(r) {
				in.File.Names[n] = true
			}
		}
		if r.Header == nil || !r.HeaderVerified {
			continue
		}
		switch r.Header.RecordType {
		case evidencebook.RecordTypeEvidenceResult:
			results = append(results, r)
		case RecordTypeCaseSet:
			in.Sets[r.RecordID] = CaseSetRecord{Statement: r.Header.Statement, FieldCommitments: r.Header.FieldCommitments}
		case RecordTypeCaseBundle:
			record := CaseBundleRecord{RecordID: r.RecordID, Statement: r.Header.Statement}
			if len(r.Header.PayloadCommitments) == 1 {
				record.Payload = verified.Payloads[r.Header.PayloadCommitments[0]]
				record.Commitment = r.Header.PayloadCommitments[0]
			}
			if fetched, ok := opts.Fetched[r.RecordID]; ok && CaseBundleNotCarried(record) {
				// The commitment is signed in the record's header, so a
				// fetched bundle is the holder's only when it matches.
				if sum := sha256.Sum256(fetched); hex.EncodeToString(sum[:]) == record.Commitment {
					record.Payload, record.fetched = fetched, true
				} else {
					record.fetchMismatch = true
				}
			}
			in.Bundles[r.RecordID] = record
		}
	}
	if len(results) != 1 || results[0].RecordID != wire.root {
		return CaseSetCoverage{}, fmt.Errorf("the bundle is not rooted at its one Evidence Result (%d Results, root %s)", len(results), wire.root)
	}
	in.Result = results[0].Header.Statement
	// The one Result gate (capsule-cli#473) over the records the bundle
	// discloses, as Build runs it: a case set is read only from a Result that
	// passes it.
	value, err := cli.DecodeBundleJSON(bundle)
	if err != nil {
		return CaseSetCoverage{}, err
	}
	root, err := resultRootOf(value)
	if err != nil {
		return CaseSetCoverage{}, err
	}
	if _, err := resultplugin.CheckResult(root.document, "", resultRecords(value, aacbundle.VerifyBundle(value).Disclosures)); err != nil {
		return CaseSetCoverage{}, fmt.Errorf("the Result does not pass the Result gate: %s", cli.SafeError(err))
	}
	types := make(map[string]string, len(in.Sets)+len(in.Bundles))
	for id := range in.Sets {
		types[id] = RecordTypeCaseSet
	}
	for id := range in.Bundles {
		types[id] = RecordTypeCaseBundle
	}
	if !CitesCaseRecords(in.Result, types) {
		return CaseSetCoverage{}, errors.New("the Result cites no case set or case bundle: it is not a report over case books")
	}
	for id := range opts.Fetched {
		if record, ok := in.Bundles[id]; !ok || !(record.fetched || record.fetchMismatch) {
			return CaseSetCoverage{}, fmt.Errorf("a fetched bundle is given for %s, which is not a case_bundle this bundle leaves out", id)
		}
	}
	coverage, err := CheckCaseSet(in, opts.CheckpointKey)
	if err != nil {
		return coverage, err
	}
	// A fetched bundle is checked only as a case of the set: one for a record
	// the set does not list would be read by nothing.
	for id := range opts.Fetched {
		if !slices.ContainsFunc(coverage.Cases, func(l CaseLine) bool { return l.Record == id }) {
			return CaseSetCoverage{}, fmt.Errorf("a fetched bundle is given for %s, which the case set does not list", id)
		}
	}
	return coverage, nil
}

// citesCaseRecordsInBundle reports whether the bundle's Result cites a
// case_set or case_bundle record the bundle carries. A bundle the book's
// verifier refuses cites none here; its own checks name that.
func citesCaseRecordsInBundle(bundle []byte, result []byte) (cites bool, unknown []string) {
	verified, err := evidencebook.VerifyBundle(bundle)
	if err != nil {
		return false, nil
	}
	cited, err := resultEvidence(result)
	if err != nil {
		return false, nil
	}
	types := make(map[string]string, len(verified.Records))
	for _, r := range verified.Records {
		if r.Header != nil && r.HeaderVerified {
			types[r.RecordID] = r.Header.RecordType
		} else if cited[r.RecordID] > 0 {
			// A record the Result cites whose header the bundle withholds
			// could be a case_set or case_bundle; it is never read as
			// neither.
			unknown = append(unknown, r.RecordID)
		}
	}
	sort.Strings(unknown)
	return CitesCaseRecords(result, types), unknown
}

// checkCaseSetView runs View.CaseSet's check for Build: a Result that cites
// a case set or case bundle needs it, any other refuses it, and a set with
// any finding renders no page.
func checkCaseSetView(bundle []byte, view View, page *Page) error {
	if view.Diagnostic {
		return nil
	}
	var result []byte
	bookForm := false
	if page.bundle != nil {
		if root, err := resultRootOf(page.bundle); err == nil {
			result, _ = json.Marshal(root.document)
			bookForm = root.form == FormBook
		}
	}
	var cites bool
	var unknown []string
	if result != nil {
		cites, unknown = citesCaseRecordsInBundle(bundle, result)
	}
	// Only a book's own bundle can hold a case set, and every record of a
	// book carries a header; a payload-form bundle's records carry none, so
	// an unread header there says nothing.
	if !bookForm {
		unknown = nil
	}
	switch {
	case !cites && len(unknown) > 0 && view.CaseSet == nil:
		return refusal("the Result cites records whose headers this bundle withholds (" + strings.Join(unknown, ", ") + "), so whether it is a report over case books cannot be told; disclose their headers, or build it with the holder's checkpoint key (View.CaseSet)")
	case cites && view.CaseSet == nil:
		return refusal("the Result cites case books (a case set): a report over case books needs the holder's checkpoint key, obtained independently of the bundle (View.CaseSet)")
	case !cites && view.CaseSet != nil:
		return refusal("a case set was asked for, but the Result cites no case set or case bundle: it is not a report over case books")
	case !cites:
		return nil
	}
	// Checked here, from the bundle the page embeds, as the verdict is:
	// the banner is never the caller's word.
	coverage, err := VerifyCaseSet(bundle, CaseSetOptions{CheckpointKey: view.CaseSet.HolderCheckpointKey, ProducerKeys: view.ProducerKeys})
	if err != nil {
		return refusal("case set: " + err.Error())
	}
	if len(coverage.Findings) > 0 {
		return refusal("the report does not cover its case set, so no page was rendered: " + strings.Join(coverage.Findings, "; "))
	}
	page.CaseSet = &coverage
	page.CaseDays = CaseDays(coverage)
	return nil
}

// CaseDays is the page setting that gives the viewer each case's day
// (evidencebook#1227, capsule-viewer#828): the case_bundle record id the
// Result's claims cite, to the UTC day (YYYY-MM-DD) of the case's first
// source row, read by the set's check from the import records the case
// bundle carries. It is derived from what the page's bundle seals, never
// stated by a caller; a case with no timed source row has no entry.
func CaseDays(c CaseSetCoverage) map[string]string {
	days := map[string]string{}
	for _, line := range c.Cases {
		first, err := time.Parse(time.RFC3339Nano, line.FirstSource)
		if line.Record == "" || err != nil {
			continue
		}
		days[line.Record] = first.UTC().Format(time.DateOnly)
	}
	return days
}
