// SPDX-License-Identifier: Apache-2.0

package report

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	htmlstd "html"
	"io"
	"math"
	"sort"
	"strings"
	"time"

	aacbundle "github.com/action-state-group/agent-action-capsule/go/bundle"
	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/action-state-group/agent-action-capsule/go/evidenceresult"
	"github.com/action-state-group/capsule-cli/cli"
	"github.com/action-state-group/capsule-cli/resultplugin"
	"github.com/action-state-group/checkpointed-local-log/go/mmr"
	"github.com/action-state-group/evidencebook"
)

// A report over a set of case books (evidencebook#1210,
// docs/design/1210-case-set-result.md): #689's report over windows with the
// case books of a shelf for the windows. The holder's own book holds one
// case_bundle record per case, whose payload is an Evidence Bundle v2 of
// that case book at a checkpoint, and one case_set record listing them; the
// Result cites those in-book records, so its bundle stays an ordinary
// one-book bundle whose every citation the page resolves. VerifyCaseSet
// checks from that bundle alone that every listed case is carried whole at
// the tree the set lists, under the holder's key, and cited, and names every
// gap.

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
	Own      int      `json:"own"`
	Findings []string `json:"findings"`
	Limit    string   `json:"limit"`
}

// CaseSetOptions is what a verifier of a case set brings: the holder's
// checkpoint key id, obtained independently of the bundle (a key read from
// it would let whoever built it stand in for the holder).
type CaseSetOptions struct {
	CheckpointKey string
}

// CaseBundleRecord is a case_bundle record as a checker reads it: its id,
// its statement and the bytes of its payload, nil when not carried.
type CaseBundleRecord struct {
	RecordID  string
	Statement []byte
	Payload   []byte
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

// CheckCaseSet checks a Result over a case set; the Result gate itself
// (resultplugin.CheckResult) is the caller's, run over its own records before this.
// It checks that the Result cites exactly one
// case_set, every case_bundle it cites is listed there, and every listed
// case is cited; each listed case's bundle is checked by CheckCaseBundle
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
		line, caseFindings := checkCaseBundleRecord(entry, record, key)
		out.Findings = append(out.Findings, caseFindings...)
		if byPerson && !line.Person {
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
		out.TextWithheld = out.TextWithheld || line.Payloads != CasePayloadsSelected
		out.Cases = append(out.Cases, line)
	}
	for _, id := range citedBundles {
		if !listed[id] {
			finding("the Result cites case_bundle %s, which case set %s does not list", id, setIDs[0])
		}
	}
	out.BackfillOnly = len(out.Cases) > 0
	out.SourceBackfillOnly = len(out.Cases) > 0
	for _, line := range out.Cases {
		out.BackfillOnly = out.BackfillOnly && line.BackfillOnly
		out.SourceBackfillOnly = out.SourceBackfillOnly && line.Imported > 0
		out.Own += line.Own
	}
	// The holder's other published records (judgments, say) may
	// sit beside the imported ones: a Result reads backfill-only for the
	// conversations the cases hold, so only a case with no imported record
	// contradicts it (evidencebook#1227).
	switch stated := ResultBackfillOnly(in.Result); {
	case stated && !out.SourceBackfillOnly:
		finding("the Result's coverage_report reads backfill-only, but a case of the set holds no record marked as imported")
	case !stated && out.BackfillOnly:
		finding("every record of the case set was imported, but the Result's coverage_report does not read backfill-only")
	}
	return out, nil
}

// checkCaseBundleRecord checks one case_bundle record against its set
// entry, then its bundle.
func checkCaseBundleRecord(entry CaseSetEntry, record CaseBundleRecord, key string) (CaseLine, []string) {
	line := CaseLine{Case: entry.Case, LogID: entry.LogID, Entries: entry.Entries}
	var st CaseBundleStatement
	if err := decodeStrictJSON(record.Statement, &st); err != nil || st.RecordVersion != CaseBundleVersion {
		return line, []string{fmt.Sprintf("case %s's record %s does not carry a %s statement", entry.Case, record.RecordID, CaseBundleVersion)}
	}
	var findings []string
	if st.Case != entry.Case || st.LogID != entry.LogID || st.Entries != entry.Entries || st.Root != entry.Root {
		findings = append(findings, fmt.Sprintf("case %s's case_bundle states %s at %d records, not the %s at %d the set lists", entry.Case, st.LogID, st.Entries, entry.LogID, entry.Entries))
	}
	if record.Payload == nil {
		return line, append(findings, fmt.Sprintf("case %s's bundle is not carried", entry.Case))
	}
	checked, more := CheckCaseBundle(st, record.Payload, key)
	checked.Case, checked.LogID, checked.Entries, checked.Record = entry.Case, entry.LogID, entry.Entries, entry.Record
	return checked, append(findings, more...)
}

// CheckCaseBundle checks a case bundle (the payload of a case_bundle record)
// against the record's statement: it verifies in full; its anchor is signed
// under key at exactly the stated {log_id, entries, root}; it carries every
// record seq 1..entries with its header verified; seq 1 is the case's
// subject_root (kind case, membership log, subject id the case); its payloads are all carried (selected) or all
// withheld (none). It returns the case's line and every finding.
func CheckCaseBundle(st CaseBundleStatement, payload []byte, key string) (CaseLine, []string) {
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
		return fail("its bundle does not verify: %v", err)
	}
	if verified.Digest != st.BundleDigest {
		return fail("its bundle is %s, not the %s its case_bundle names", verified.Digest, st.BundleDigest)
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
	imported, own := 0, 0
	var imports [][]byte
	for seq := uint64(1); seq <= st.Entries; seq++ {
		r, ok := bySeq[seq]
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
	line.Line = fmt.Sprintf("case %s: %d records at its signed checkpoint, %d published Capsules, %s%s", st.Case, st.Entries, line.Capsules, how, text)
	return line, findings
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

// ResultBackfillOnly is capsule-viewer's reading of a Result as based only
// on backfill (ts/src/core-strip.ts, backfillOnly; capsule-viewer#303): every
// source of every requirement of coverage_report has contemporaneous_count
// 0 and backfilled_count equal to its record_count, a whole number, and the
// sources hold at least one record. The viewer draws the Imported line from
// it, so a case set checks it against the records.
func ResultBackfillOnly(result []byte) bool {
	var doc struct {
		CoverageReport *struct {
			Requirements []map[string]json.RawMessage `json:"requirements"`
		} `json:"coverage_report"`
	}
	if json.Unmarshal(result, &doc) != nil || doc.CoverageReport == nil || doc.CoverageReport.Requirements == nil {
		return false
	}
	records := 0.0
	for _, requirement := range doc.CoverageReport.Requirements {
		raw, ok := requirement["sources"]
		if !ok {
			continue
		}
		var sources []map[string]any
		if json.Unmarshal(raw, &sources) != nil || sources == nil {
			return false
		}
		for _, source := range sources {
			if source == nil {
				return false
			}
			count, ok := source["record_count"].(float64)
			if !ok || count < 0 || count != math.Trunc(count) || count > 1<<53-1 {
				return false
			}
			contemporaneous, ok := source["contemporaneous_count"].(float64)
			if !ok || contemporaneous != 0 {
				return false
			}
			backfilled, ok := source["backfilled_count"].(float64)
			if !ok || backfilled != count {
				return false
			}
			records += count
		}
	}
	return records > 0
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
	if err := verified.FullyVerified(); err != nil {
		return CaseSetCoverage{}, fmt.Errorf("the bundle does not verify in full: %w", err)
	}
	// The set, the person it commits and the Result are the holder's only
	// when the bundle is anchored under the holder's key: case bundles
	// copied into a bundle another key signs are not the holder's set.
	if !verified.AnchorAuthenticated {
		return CaseSetCoverage{}, errors.New("the bundle's checkpoint is not signed, so it is anchored under no key: check a bundle whose checkpoint the holder signed")
	}
	if verified.AnchorKeyID != opts.CheckpointKey {
		// The message never names the anchor key, which a caller with a
		// wrong key could paste back (#1263).
		return CaseSetCoverage{}, fmt.Errorf("the bundle is not anchored under the given holder checkpoint key (%s): obtain the holder's checkpoint key from the holder, never from the bundle; if this key came from the holder, the bundle is not the holder's", opts.CheckpointKey)
	}
	wire, err := readCaseWire(bundle)
	if err != nil {
		return CaseSetCoverage{}, err
	}
	in := CaseSetInput{Sets: map[string]CaseSetRecord{}, Bundles: map[string]CaseBundleRecord{}}
	var results []evidencebook.PeerRecord
	for _, r := range verified.Records {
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
	return CheckCaseSet(in, opts.CheckpointKey)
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
	coverage, err := VerifyCaseSet(bundle, CaseSetOptions{CheckpointKey: view.CaseSet.HolderCheckpointKey})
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

// markCaseSet states a checked case set in a notice after the report: how
// many cases, that each is carried whole at its signed tree and cited, that
// the conversation text is not in this copy when it is withheld (Sherlock2
// on evidencebook#1210), the limit, and each case's line. The notice is the
// element directly after the viewer's mount point, so the page opens with
// the report's title band (capsule-viewer#963, B-lite) and the runtime's
// frame guard, which checks only what is inside the mount point, is not
// touched.
func markCaseSet(page string, c CaseSetCoverage) (string, error) {
	if strings.Count(page, appElement) != 1 {
		return "", fmt.Errorf("the page shell has no single %s to mark with its case set", appElement)
	}
	n := len(c.Cases)
	// The lead and the sentence after it are fixed text and a number,
	// nothing from the bundle.
	books := plural(n, "the 1 case book", fmt.Sprintf("the %d case books", n))
	lead, after := "Covers "+books+" the holder's shelf held when the set was sealed.", ""
	if c.Selection == CaseSetSelectionPerson {
		lead = "Covers " + books + " whose source names one person."
		after = " The holder keeps who that person is; that each case is theirs is the holder's word."
	}
	if c.Period != nil {
		// Both dates were read as dates by the set's check, so they carry
		// no markup.
		when := " whose first source row is on " + c.Period.From + " to " + c.Period.To + " (UTC, both days included)"
		if c.Period.From == c.Period.To {
			// One date, no "to ... both days included" (Sherlock2,
			// evidencebook#1683). "First" stays: a set selects a case by its
			// first source row only, so a case may hold later rows on
			// another day and "all from" would claim what no check made.
			when = " whose first source row is on " + c.Period.From + " (UTC)"
		}
		if c.Selection == CaseSetSelectionPerson {
			lead = "Covers " + books + " whose source names one person and" + strings.TrimPrefix(when, " whose") + "."
		} else {
			lead = "Covers " + books + when + "; the holder's shelf may hold others outside it."
		}
	}
	withheld := 0
	for _, line := range c.Cases {
		if line.Payloads != CasePayloadsSelected {
			withheld++
		}
	}
	text := ""
	switch {
	case withheld == len(c.Cases) && withheld > 0:
		text = " The conversation text the cases were judged on is not in this copy: each case carries its records' Capsules and headers, with their payloads withheld by digest."
	case withheld > 0:
		text = fmt.Sprintf(" The conversation text %d of the %d cases were judged on is not in this copy: those cases carry their records' Capsules and headers, with their payloads withheld by digest; their lines below say so.", withheld, len(c.Cases))
	}
	imported := ""
	switch {
	case c.BackfillOnly:
		imported = " The holder marks every published Capsule of every case as added later from older logs, not recorded as it happened."
	case c.SourceBackfillOnly:
		imported = fmt.Sprintf(" Every case holds records the holder marks as added later from older logs, not recorded as they happened. The %d other published %s that way; this page does not check what %s.", c.Own,
			plural(c.Own, "Capsule is not marked", "Capsules are not marked"), plural(c.Own, "it is", "they are"))
	}
	var items strings.Builder
	for _, line := range c.Cases {
		items.WriteString("<li>" + htmlstd.EscapeString(line.Line) + "</li>")
	}
	list := fmt.Sprintf(`<details><summary>%s</summary><ul>%s</ul></details>`, plural(len(c.Cases), "The case and what it carries", fmt.Sprintf("The %d cases and what each carries", len(c.Cases))), items.String())
	banner := fmt.Sprintf(`<div class="aac-banner" data-state="verified" data-case-set="%d" role="status"><strong>%s</strong>%s Each case carries every record of its own book, from record 1 to the count its line gives, at a tree the holder signed, and the Result cites it.%s%s The page's builder checked this from this page's bundle, under the holder checkpoint key the builder obtained, when the page was built; the page does not check it again when opened. %s %s</div>`,
		n, lead, after, text, imported, htmlstd.EscapeString(c.Limit), list)
	return strings.Replace(page, appElement, appElement+banner, 1), nil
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
