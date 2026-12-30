// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/rowstatus"
	"github.com/action-state-group/agent-action-capsule/go/canonical"
	emit "github.com/action-state-group/capsule-evidence/go"
)

// StageReport is a sealed report read against its deal's first record
// (VerifyReport).
const StageReport = "report"

// ReportPair is a sealed report as it travels: the report Capsule with its
// signature and key_id, and the report payload as its agent_input, the form
// of a sent pair (Pair).
func ReportPair(capsule, envelope, payload []byte, signerKey ...[]byte) ([]byte, error) {
	return Pair(capsule, envelope, payload, signerKey...)
}

// ReportRead is what a verified report shows: the report, its Capsule id and
// the key that signed it, which is the key that signed its deal's first
// record.
type ReportRead struct {
	Report    Report
	CapsuleID string
	KeyID     string
	// AgreementUnchecked are the ids, rising, of the records a bundle
	// carries whose book's agreement it does not carry: their agreement_ref
	// was not checked.
	AgreementUnchecked []string
}

// VerifyReport checks a sealed v1 report (design §9, "Verifying a report")
// against its deal's first record, first, the book pair of the record at seq
// 1 of the holder's deal book. The report Capsule verifies under its key_id,
// is a report Capsule (action_id dealprofile.ReportActionID, fyi) and commits
// its payload as its agent_input_digest; the payload is a deal_report of
// x-deal-v1 that reads as Report and would encode to the same bytes. The
// first record is a verified book pair at seq 1 holding an agreement of the
// report's deal, in the log the report rests on (rests_on.own.log_id). The
// report is signed by the key that signed that record: in x-deal-v1 a deal
// book has one signing key, since the counterparty admits a deal-book record
// only from the key its agreement names. Each row's ruling is against buyer,
// seller or null.
//
// A report that fails none of these checks and holds a value this version does
// not know is an *UnknownValueError.
func VerifyReport(report, first []byte) (ReportRead, error) {
	bad := func(format string, args ...any) (ReportRead, error) {
		return ReportRead{}, stageErr(StageReport, format, args...)
	}
	if err := checkText(report); err != nil {
		return ReportRead{}, err
	}
	var p struct {
		Record     map[string]json.RawMessage `json:"record"`
		AgentInput json.RawMessage            `json:"agent_input"`
		PublicKey  json.RawMessage            `json:"public_key"`
	}
	if err := strictUnmarshal(report, &p); err != nil || p.Record == nil || p.AgentInput == nil {
		return bad("not a report pair {record, agent_input}: %v", err)
	}
	if err := exactObject(report, reflect.TypeOf(p), false, "the pair"); err != nil {
		return bad("not a report pair {record, agent_input}: %v", err)
	}
	capsule, id, keyID, err := verifyCapsule(StageReport, p.Record, p.PublicKey)
	if err != nil {
		return ReportRead{}, err
	}
	c, err := readCapsule(capsule)
	if err != nil {
		return bad("%v", err)
	}
	if c.ActionID != dealprofile.ReportActionID || c.ActionType != string(emit.ActionTypeFYI) {
		return bad("not a report Capsule: action_id %q, action_type %q", c.ActionID, c.ActionType)
	}
	doc, err := decodeJSON(p.AgentInput)
	if err != nil {
		return bad("the payload: %v", err)
	}
	payload, err := canonical.JCS(doc)
	if err != nil {
		return bad("the payload: %v", err)
	}
	if sum := sha256.Sum256(payload); c.AgentInputDigest != hex.EncodeToString(sum[:]) {
		return bad("the payload is not the one the Capsule commits (agent_input_digest)")
	}
	var r Report
	if err := strictUnmarshal(payload, &r); err != nil {
		return bad("the payload does not read as a report: %v", err)
	}
	if err := sameRecord(payload, r); err != nil {
		return bad("the payload does not read as a report: %v", err)
	}
	// Go reads a null list or object as nil and writes nil back as null, so
	// the round trip keeps these; BuildReport never writes them, and a page
	// would read a null rows as no rows.
	var u unknownValues
	if err := u.passes(reportNulls(r)); err != nil {
		return bad("the payload does not read as a report: %v", err)
	}
	if err := u.passes(conflictCheck(r)); err != nil {
		return bad("the payload does not read as a report: %v", err)
	}
	if r.Type != dealprofile.ReportType || r.Profile != Profile {
		return bad("not a deal_report of %s", Profile)
	}
	// Whether the deal names a backup adjudicator is read from its agreement,
	// verified below; a first record that does not verify is refused there.
	b, bookErr := VerifyBook(first)
	backup := bookErr == nil && BackupNamed(b.Record)
	for _, row := range r.Rows {
		// With a backup named no ruling counts, so no row is ruled, with a
		// ruling line or without one.
		if backup && row.Status == rowstatus.Ruled {
			return bad("row %q: a ruled row with a backup adjudicator named: this version cannot tell which ruling counts", row.ID)
		}
		if row.Ruling != nil && row.Ruling.Independence != "" && row.Ruling.Independence != IndependenceSharedOperator {
			_, refused := bad("row %q: ruling.independence is %q, not %q or absent", row.ID, row.Ruling.Independence, IndependenceSharedOperator)
			if !u.unknown(fieldIndependence, row.Ruling.Independence, refused) {
				return ReportRead{}, refused
			}
		}
		if row.Ruling != nil && row.Ruling.ChallengeBy != "" {
			if t, err := time.Parse(time.RFC3339, row.Ruling.ChallengeBy); err != nil || t.UTC().Format(time.RFC3339) != row.Ruling.ChallengeBy {
				return bad("row %q: ruling.challenge_by %q must be a UTC time to the second ending in Z, like 2026-12-17T09:38:10Z", row.ID, row.Ruling.ChallengeBy)
			}
		}
		if row.Ruling != nil {
			// A final ruling is the one rowstatus applied, so only a ruled row
			// shows one; a provisional ruling (final false) shows on a row
			// that is not ruled, and always with its record digest, which a
			// final ruling from before evidencebook#2550 may lack.
			// With a backup named a ruling marked final shows on a row that
			// is not ruled, stated provisional.
			switch ruled := row.Status == rowstatus.Ruled; {
			case backup && row.Ruling.Final && row.Ruling.Finality != FinalityProvisional:
				return bad("row %q: ruling.finality is %q with a backup adjudicator named, not %q: this version cannot tell which ruling counts", row.ID, row.Ruling.Finality, FinalityProvisional)
			case row.Ruling.Final && !ruled && !backup:
				return bad("row %q: a final ruling on a row whose status is %q, not %q", row.ID, row.Status, rowstatus.Ruled)
			case !row.Ruling.Final && ruled:
				return bad("row %q: a ruled row's ruling is not final", row.ID)
			case !row.Ruling.Final && row.Ruling.Digest == "":
				return bad("row %q: a provisional ruling has no digest", row.ID)
			}
			// The finality is the producer's finding as of as_of, which a reader
			// cannot recompute from the report; it is refused only where it is
			// impossible: another word, "final" on a ruling not marked final, or
			// "final" at or before the ruling's challenge_by (evidencebook#2593).
			switch f := row.Ruling.Finality; {
			case f == "" || f == FinalityProvisional:
			case f != FinalityFinal:
				_, refused := bad("row %q: ruling.finality is %q, not %q, %q or absent", row.ID, f, FinalityFinal, FinalityProvisional)
				if !u.unknown(fieldFinality, f, refused) {
					return ReportRead{}, refused
				}
			case !row.Ruling.Final:
				return bad("row %q: ruling.finality is %q on a ruling that is not final", row.ID, f)
			case row.Ruling.ChallengeBy != "" && !utcAfter(r.AsOf, row.Ruling.ChallengeBy):
				return bad("row %q: ruling.finality is %q at as_of %s, not after challenge_by %s", row.ID, f, r.AsOf, row.Ruling.ChallengeBy)
			}
			if d := row.Ruling.Digest; d != "" && (len(d) != 64 || strings.Trim(d, "0123456789abcdef") != "") {
				return bad("row %q: ruling.digest %q is not 64 lowercase hex", row.ID, d)
			}
		}
		if row.Ruling == nil || row.Ruling.Against == nil {
			continue
		}
		if a := *row.Ruling.Against; a != RoleBuyer && a != RoleSeller {
			_, refused := bad("row %q: a ruling is against buyer, seller or null, not %q", row.ID, a)
			if !u.unknown(fieldAgainst, a, refused) {
				return ReportRead{}, refused
			}
		}
	}
	if r.Audience == dealprofile.AudienceAudit {
		if err := auditWithholds(r); err != nil {
			return bad("%v", err)
		}
	}
	if (r.Readiness != nil) != (r.Audience == dealprofile.AudienceDispute) {
		return bad("a dispute report, and only it, has a readiness member")
	}
	if bookErr != nil {
		return ReportRead{}, bookErr
	}
	if ag, ok := asAgree(b.Record.Body); !ok || ag.Kind != KindAgreement || b.Seq != 1 {
		return bad("the first record is not the agreement at seq 1 of a deal book")
	}
	if b.Record.Block.DealID != r.DealID || b.LogID != r.RestsOn.Own.LogID {
		return bad("the first record is not of the book the report rests on")
	}
	if keyID != b.KeyID {
		return bad("the report is signed by another key than its deal's first record")
	}
	return ReportRead{Report: r, CapsuleID: id, KeyID: keyID}, u.verdict(nil)
}

// reportNulls refuses what the round trip keeps but BuildReport never
// writes: a null rows, report text, relied_on or late list, an owed that is
// not an object, a negative rulings_unnamed, and a relied_on record whose
// witnessed is not whether it has a time. The payload is JCS, so a raw
// member has no leading white space.
func reportNulls(r Report) error {
	var u unknownValues
	switch {
	case r.Rows == nil:
		return fmt.Errorf("rows is null")
	case r.Text == nil:
		return fmt.Errorf("report is null")
	case r.RulingsUnnamed < 0:
		return fmt.Errorf("rulings_unnamed is negative")
	case r.ChallengeDecisionsUnnamed < 0:
		return fmt.Errorf("challenge_decisions_unnamed is negative")
	}
	listed := map[string]bool{}
	for i, n := range r.NotCounted {
		listed[n.RecordID] = true
		if !isRecordID(n.RecordID) || i > 0 && n.RecordID <= r.NotCounted[i-1].RecordID {
			return fmt.Errorf("not_counted is not record ids in rising order")
		}
		if n.Why != NotCountedPrev && n.Why != NotCountedAgreement && n.Why != NotCountedAfter {
			// The stage error VerifyReport would give it.
			refused := stageErr(StageReport, "the payload does not read as a report: not_counted[%d].why is not one of the reasons", i)
			if !u.unknown(fieldWhy, n.Why, refused) {
				return fmt.Errorf("not_counted[%d].why is not one of the reasons", i)
			}
		}
	}
	for _, row := range r.Rows {
		switch {
		case row.ReliedOn == nil:
			return fmt.Errorf("row %q: relied_on is null", row.ID)
		case row.Late.Statements == nil || row.Late.Disputes == nil:
			return fmt.Errorf("row %q: a late list is null", row.ID)
		case len(row.Owed) == 0 || row.Owed[0] != '{':
			return fmt.Errorf("row %q: owed is not an object", row.ID)
		}
		for _, src := range row.ReliedOn {
			if listed[src.Record] {
				return fmt.Errorf("row %q: relied_on %q is in not_counted", row.ID, src.Record)
			}
			if src.Witnessed != (src.Time != nil) {
				return fmt.Errorf("row %q: relied_on %q is witnessed exactly when it has a time", row.ID, src.Record)
			}
		}
	}
	return u.verdict(nil)
}

// auditWithholds refuses an audit copy's report that carries witness
// evidence (evidencebook#1058, u219): a witness, or a relied_on record's
// witnessed time, or a referee.
func auditWithholds(r Report) error {
	if r.Referee != "" {
		return fmt.Errorf("an audit copy names no referee")
	}
	if len(r.RestsOn.Witnesses) > 0 {
		return fmt.Errorf("an audit copy names no witnesses")
	}
	for _, row := range r.Rows {
		for _, src := range row.ReliedOn {
			if src.Time != nil || src.Witnessed {
				return fmt.Errorf("an audit copy gives no witnessed time: row %q, relied_on %s", row.ID, src.Record)
			}
		}
	}
	return nil
}

// conflictCheck refuses a counterparty conflict member that BuildReport never
// writes: it rests on a counterparty log; its basis is one of the two; its
// others are not empty, by strictly rising log id, none the counted log, each
// with a record id no other holds and not the counted agreement's; and the
// counted agreement is named exactly when something of the book counts.
func conflictCheck(r Report) error {
	var u unknownValues
	cp := r.RestsOn.Counterparty
	if cp == nil || cp.Conflict == nil {
		return nil
	}
	c := cp.Conflict
	if c.Basis != ConflictFirstReceived && c.Basis != ConflictNamed {
		said := fmt.Sprintf("conflict.basis is %q, not %q or %q", c.Basis, ConflictFirstReceived, ConflictNamed)
		// The stage error VerifyReport would give it.
		if !u.unknown(fieldBasis, c.Basis, stageErr(StageReport, "the payload does not read as a report: %s", said)) {
			return errors.New(said)
		}
	}
	if (cp.Counted > 0) != (c.Agreement != "") {
		return fmt.Errorf("conflict.agreement is named exactly when the counterparty book counts a record")
	}
	if c.Agreement != "" && !isRecordID(c.Agreement) {
		return fmt.Errorf("conflict.agreement %q is not a record id", c.Agreement)
	}
	if len(c.Others) == 0 {
		return fmt.Errorf("conflict.others is empty")
	}
	seen := map[string]bool{c.Agreement: c.Agreement != ""}
	for i, o := range c.Others {
		switch {
		case o.LogID == "" || o.LogID == cp.LogID:
			return fmt.Errorf("conflict.others[%d].log_id %q is empty or the counted log", i, o.LogID)
		case i > 0 && o.LogID <= c.Others[i-1].LogID:
			return fmt.Errorf("conflict.others is not in rising log id order")
		case !isRecordID(o.RecordID):
			return fmt.Errorf("conflict.others[%d].record_id %q is not a record id", i, o.RecordID)
		case seen[o.RecordID]:
			return fmt.Errorf("conflict.others[%d].record_id repeats another agreement", i)
		}
		seen[o.RecordID] = true
	}
	return u.verdict(nil)
}

// isRecordID is whether s is a record id: 64 lowercase hex characters.
func isRecordID(s string) bool { return reportNonce.MatchString(s) }

// utcAfter says whether a is later than b, both RFC 3339 UTC to the second with
// Z; a value that is not one is not after anything, so a malformed as_of cannot
// pass a deadline check by sorting after it as text.
func utcAfter(a, b string) bool {
	ta, err := time.Parse(time.RFC3339, a)
	if err != nil || ta.UTC().Format(time.RFC3339) != a {
		return false
	}
	tb, err := time.Parse(time.RFC3339, b)
	if err != nil || tb.UTC().Format(time.RFC3339) != b {
		return false
	}
	return ta.After(tb)
}
