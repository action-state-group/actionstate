// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	emit "github.com/action-state-group/capsule-evidence/go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const reportVerifyVectors = "../../../../testdata/deal-v1/report-verify/vectors.json"

// verifyCase is one VerifyReport vector: a report pair and the first record
// it is read against, and what VerifyReport gives (the key, or the stage and
// a fragment of its error).
type verifyCase struct {
	Name   string `json:"name"`
	Report string `json:"report"`
	First  string `json:"first"`
	Want   struct {
		KeyID string `json:"key_id,omitempty"`
		Stage string `json:"stage,omitempty"`
		Error string `json:"error,omitempty"`
	} `json:"want"`
}

// sampleReport is the report vector name, its deal and the log it rests on
// moved to the handshake seller's book, as a mutable JSON object.
func sampleReport(t *testing.T, h *handshake, name string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile("../../../../testdata/deal-v1/report/vectors.json")
	require.NoError(t, err)
	var f struct {
		Cases []struct {
			Name   string         `json:"name"`
			Report map[string]any `json:"report"`
		} `json:"cases"`
	}
	require.NoError(t, json.Unmarshal(raw, &f))
	for _, c := range f.Cases {
		if c.Name == name {
			r := c.Report
			r["deal_id"] = h.agreement.Block.DealID
			r["deal_checkpoint"].(map[string]any)["log_id"] = h.sellerLog
			r["rests_on"].(map[string]any)["own"].(map[string]any)["log_id"] = h.sellerLog
			return r
		}
	}
	t.Fatalf("no report vector %q", name)
	return nil
}

// sealReport seals payload as a report Capsule under key (actionID
// dealprofile.ReportActionID unless given) and returns its pair.
func sealReport(t *testing.T, key string, payload []byte, actionID string) []byte {
	t.Helper()
	if actionID == "" {
		actionID = dealprofile.ReportActionID
	}
	identity, err := emit.NewEd25519SigningIdentity(seed(key + " record key"))
	require.NoError(t, err)
	in, err := dealprofile.ReportCapsule(key, "xdealv1-test", time.Date(2026, 11, 21, 12, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	in.ActionID = actionID
	sealed, err := emit.Seal(emit.SealInput{Capsule: in, Payload: json.RawMessage(payload), Identity: identity})
	require.NoError(t, err)
	pair, err := ReportPair(sealed.Payload, sealed.Envelope, payload)
	require.NoError(t, err)
	return pair
}

func payloadOf(t *testing.T, r map[string]any) []byte {
	t.Helper()
	raw, err := json.Marshal(r)
	require.NoError(t, err)
	doc, err := decodeJSON(raw)
	require.NoError(t, err)
	out, err := jcsJSON(doc)
	require.NoError(t, err)
	return out
}

// rulingRow is the ruling of the sample's first ruled row, as a mutable map.
func rulingRow(t *testing.T, r map[string]any) map[string]any {
	t.Helper()
	for _, row := range r["rows"].([]any) {
		if m := row.(map[string]any); m["ruling"] != nil {
			return m["ruling"].(map[string]any)
		}
	}
	t.Fatal("no ruled row")
	return nil
}

// firstSource is the sample's first relied_on record, as a mutable map.
func firstSource(t *testing.T, r map[string]any) map[string]any {
	t.Helper()
	for _, row := range r["rows"].([]any) {
		if src := row.(map[string]any)["relied_on"].([]any); len(src) > 0 {
			return src[0].(map[string]any)
		}
	}
	t.Fatal("no relied_on record")
	return nil
}

// verifyCases builds every VerifyReport case from one handshake: the
// seller's report of its deal against the seller's agreement, and each way
// it is refused.
func verifyCases(t *testing.T) []verifyCase {
	t.Helper()
	h := newHandshake(t, nil)
	other := "deal/" + hex.EncodeToString(seed("another seller log")[:16])
	h.seller.tick()
	_, otherFirst := h.seller.seal(other, h.agreement)
	// A book whose first record is not an agreement: a case book opening
	// with a ruling of the same deal (a deal book's record checks already
	// make its seq 1 an agreement).
	notAgreement := "case/" + hex.EncodeToString(seed("a case book")[:16])
	ruling := validRecords(t)["ruling"]
	ruling.Block.DealID, ruling.Block.Seq, ruling.Block.Prev = h.agreement.Block.DealID, 1, nil
	h.seller.tick()
	_, caseFirst := h.seller.seal(notAgreement, ruling)
	var cases []verifyCase
	add := func(name string, report, first []byte, stage, fragment string) {
		c := verifyCase{Name: name, Report: hex.EncodeToString(report), First: hex.EncodeToString(first)}
		if stage == "" {
			c.Want.KeyID = h.seller.key()
		}
		c.Want.Stage, c.Want.Error = stage, fragment
		cases = append(cases, c)
	}
	withRuling := func(against any) []byte {
		r := sampleReport(t, h, "appendix-a-21-nov")
		rulingRow(t, r)["against"] = against
		return payloadOf(t, r)
	}
	seal := func(payload []byte) []byte { return sealReport(t, "seller", payload, "") }

	add("ruled-against-seller", seal(withRuling(RoleSeller)), h.agreementPair, "", "")
	add("ruled-against-buyer", seal(withRuling(RoleBuyer)), h.agreementPair, "", "")
	add("ruling-against-null", seal(withRuling(nil)), h.agreementPair, "", "")
	add("no-ruling", seal(payloadOf(t, sampleReport(t, h, "appendix-a-12-nov"))), h.agreementPair, "", "")
	{
		// A provisional ruling (evidencebook#2550): final false on a row that
		// is not ruled, always with its record digest; a final ruling only on
		// a ruled row; a final ruling from before #2550 carries no digest.
		add("provisional-ruling", seal(payloadOf(t, sampleReport(t, h, "appendix-a-provisional-ruling"))), h.agreementPair, "", "")
		legacy := sampleReport(t, h, "appendix-a-21-nov")
		delete(rulingRow(t, legacy), "digest")
		add("final-ruling-without-digest", seal(payloadOf(t, legacy)), h.agreementPair, "", "")
		r := sampleReport(t, h, "appendix-a-provisional-ruling")
		delete(rulingRow(t, r), "digest")
		add("provisional-ruling-without-digest", seal(payloadOf(t, r)), h.agreementPair, StageReport, "a provisional ruling has no digest")
		r = sampleReport(t, h, "appendix-a-provisional-ruling")
		rulingRow(t, r)["final"] = true
		add("final-ruling-on-a-row-not-ruled", seal(payloadOf(t, r)), h.agreementPair, StageReport, "a final ruling on a row whose status is")
		r = sampleReport(t, h, "appendix-a-21-nov")
		rulingRow(t, r)["final"] = false
		add("provisional-ruling-on-a-ruled-row", seal(payloadOf(t, r)), h.agreementPair, StageReport, "a ruled row's ruling is not final")
		r = sampleReport(t, h, "appendix-a-21-nov")
		rulingRow(t, r)["final"] = "true"
		add("final-not-a-boolean", seal(payloadOf(t, r)), h.agreementPair, StageReport, "does not read as a report")
		r = sampleReport(t, h, "appendix-a-provisional-ruling")
		rulingRow(t, r)["digest"] = strings.ToUpper(rulingRow(t, r)["digest"].(string))
		add("ruling-digest-not-lowercase-hex", seal(payloadOf(t, r)), h.agreementPair, StageReport, "is not 64 lowercase hex")
	}
	add("against-the-adjudicator", seal(withRuling(SideAdjudicator)), h.agreementPair, StageReport, "against buyer, seller or null")
	add("against-in-another-case", seal(withRuling("Seller")), h.agreementPair, StageReport, "against buyer, seller or null")
	add("against-empty", seal(withRuling("")), h.agreementPair, StageReport, "against buyer, seller or null")
	{
		// A ruling with no against member, or with it in another case, is not
		// the report's form: a null against is written out.
		r := sampleReport(t, h, "appendix-a-21-nov")
		delete(rulingRow(t, r), "against")
		add("ruling-without-against", seal(payloadOf(t, r)), h.agreementPair, StageReport, "does not read as a report")
		r = sampleReport(t, h, "appendix-a-21-nov")
		ru := rulingRow(t, r)
		ru["Against"] = ru["against"]
		delete(ru, "against")
		add("against-misnamed", seal(payloadOf(t, r)), h.agreementPair, StageReport, "does not read as a report")
	}
	{
		// What the round trip keeps but BuildReport never writes.
		for _, c := range []struct {
			name string
			mut  func(r map[string]any)
		}{
			{"rows-null", func(r map[string]any) { r["rows"] = nil }},
			{"report-text-null", func(r map[string]any) { r["report"] = nil }},
			{"relied-on-null", func(r map[string]any) { r["rows"].([]any)[0].(map[string]any)["relied_on"] = nil }},
			{"late-statements-null", func(r map[string]any) {
				r["rows"].([]any)[0].(map[string]any)["late"].(map[string]any)["statements"] = nil
			}},
			{"late-disputes-null", func(r map[string]any) {
				r["rows"].([]any)[0].(map[string]any)["late"].(map[string]any)["disputes"] = nil
			}},
			{"owed-null", func(r map[string]any) { r["rows"].([]any)[0].(map[string]any)["owed"] = nil }},
			{"owed-a-number", func(r map[string]any) { r["rows"].([]any)[0].(map[string]any)["owed"] = 5 }},
			{"owed-a-list", func(r map[string]any) { r["rows"].([]any)[0].(map[string]any)["owed"] = []any{} }},
			{"witnessed-without-a-time", func(r map[string]any) {
				src := firstSource(t, r)
				src["time"], src["witnessed"] = nil, true
			}},
			{"a-time-not-witnessed", func(r map[string]any) {
				src := firstSource(t, r)
				src["time"], src["witnessed"] = "2026-11-03T10:00:00Z", false
			}},
			{"rulings-unnamed-negative", func(r map[string]any) { r["rulings_unnamed"] = -1 }},
			// A member the report leaves out when empty, written out empty.
			{"rulings-unnamed-zero", func(r map[string]any) { r["rulings_unnamed"] = 0 }},
			{"disputes-empty", func(r map[string]any) { r["disputes"] = []any{} }},
			// A member left out when empty, given a value of another kind.
			{"disputes-a-number", func(r map[string]any) { r["disputes"] = 1 }},
			{"witnesses-false", func(r map[string]any) { r["rests_on"].(map[string]any)["witnesses"] = false }},
		} {
			r := sampleReport(t, h, "appendix-a-21-nov")
			c.mut(r)
			add(c.name, seal(payloadOf(t, r)), h.agreementPair, StageReport, "does not read as a report")
		}
	}
	{
		// ruling.finality (evidencebook#2593): the producer's finding, accepted
		// as "provisional" and refused as another word, in every port.
		withFinality := func(v any) []byte {
			r := sampleReport(t, h, "appendix-a-21-nov")
			rulingRow(t, r)["finality"] = v
			return seal(payloadOf(t, r))
		}
		add("ruling-finality-provisional", withFinality("provisional"), h.agreementPair, "", "")
		add("ruling-finality-unknown-word", withFinality("open"), h.agreementPair, StageReport, "ruling.finality")
	}
	{
		// The conflict member (evidencebook#2240): a second agreement of the
		// other side, as basis, the counted agreement and the others.
		rid := func(c string) string { return strings.Repeat(c, 64) }
		withConflict := func(mut func(cp, cf map[string]any)) []byte {
			r := sampleReport(t, h, "appendix-a-21-nov")
			cp := r["rests_on"].(map[string]any)["counterparty"].(map[string]any)
			cf := map[string]any{
				"basis":     ConflictFirstReceived,
				"agreement": rid("a"),
				"others":    []any{map[string]any{"log_id": "deal/6f6f6f6f6f6f6f6f6f6f6f6f6f6f6f6f", "record_id": rid("b")}},
			}
			cp["conflict"] = cf
			if mut != nil {
				mut(cp, cf)
			}
			return seal(payloadOf(t, r))
		}
		add("conflict-first-received", withConflict(nil), h.agreementPair, "", "")
		add("conflict-named", withConflict(func(_, cf map[string]any) { cf["basis"] = ConflictNamed }), h.agreementPair, "", "")
		add("conflict-nothing-counted", withConflict(func(cp, cf map[string]any) {
			cp["counted"], cp["last"], cp["fork_at"] = 0, "", 1
			delete(cf, "agreement")
		}), h.agreementPair, "", "")
		add("conflict-basis-unknown", withConflict(func(_, cf map[string]any) { cf["basis"] = "later" }), h.agreementPair, StageReport, "conflict.basis")
		add("conflict-agreement-missing", withConflict(func(_, cf map[string]any) { delete(cf, "agreement") }), h.agreementPair, StageReport, "conflict.agreement")
		add("conflict-no-others", withConflict(func(_, cf map[string]any) { cf["others"] = []any{} }), h.agreementPair, StageReport, "conflict.others")
		add("conflict-other-is-the-counted-log", withConflict(func(cp, cf map[string]any) {
			cf["others"].([]any)[0].(map[string]any)["log_id"] = cp["log_id"]
		}), h.agreementPair, StageReport, "counted log")
		add("conflict-record-id-repeated", withConflict(func(_, cf map[string]any) {
			cf["others"].([]any)[0].(map[string]any)["record_id"] = cf["agreement"]
		}), h.agreementPair, StageReport, "repeats another agreement")
		add("conflict-record-id-trailing-newline", withConflict(func(_, cf map[string]any) {
			cf["others"].([]any)[0].(map[string]any)["record_id"] = rid("b") + "\n"
		}), h.agreementPair, StageReport, "not a record id")
		add("conflict-unknown-member", withConflict(func(_, cf map[string]any) { cf["extra"] = true }), h.agreementPair, StageReport, "does not read as a report")
	}
	add("signed-by-the-counterparty", sealReport(t, "buyer", withRuling(RoleSeller), ""), h.agreementPair, StageReport,
		"signed by another key than its deal's first record")
	{
		r := sampleReport(t, h, "appendix-a-21-nov")
		r["rests_on"].(map[string]any)["own"].(map[string]any)["log_id"] = notAgreement
		add("first-record-not-an-agreement", seal(payloadOf(t, r)), caseFirst, StageReport, "not the agreement at seq 1")
	}
	add("first-record-of-another-book", seal(withRuling(RoleSeller)), otherFirst, StageReport, "not of the book the report rests on")
	{
		r := sampleReport(t, h, "appendix-a-21-nov")
		r["deal_id"] = "deal-9999999999999999"
		add("first-record-of-another-deal", seal(payloadOf(t, r)), h.agreementPair, StageReport, "not of the book the report rests on")
	}
	add("not-a-report-capsule", sealReport(t, "seller", withRuling(RoleSeller), "something-else"), h.agreementPair, StageReport,
		"not a report Capsule")
	{
		r := sampleReport(t, h, "appendix-a-21-nov")
		r["profile"] = dealprofile.Profile
		add("a-v0-profile", seal(payloadOf(t, r)), h.agreementPair, StageReport, "not a deal_report of x-deal-v1")
	}
	{
		r := sampleReport(t, h, "appendix-a-21-nov")
		r["extra"] = true
		add("an-unknown-member", seal(payloadOf(t, r)), h.agreementPair, StageReport, "does not read as a report")
	}
	{
		r := sampleReport(t, h, "appendix-a-21-nov")
		var id any
		for _, row := range r["rows"].([]any) {
			if on := row.(map[string]any)["relied_on"].([]any); len(on) > 0 {
				id = on[0].(map[string]any)["record"]
			}
		}
		require.NotNil(t, id)
		r["not_counted"] = []any{map[string]any{"record_id": id, "why": NotCountedPrev}}
		add("relies-on-a-record-not-counted", seal(payloadOf(t, r)), h.agreementPair, StageReport, "is in not_counted")
	}
	{
		// The pair's agent_input is another payload than the Capsule commits.
		pair := seal(withRuling(RoleSeller))
		var m map[string]json.RawMessage
		require.NoError(t, json.Unmarshal(pair, &m))
		m["agent_input"] = withRuling(RoleBuyer)
		swapped, err := json.Marshal(m)
		require.NoError(t, err)
		add("payload-not-committed", swapped, h.agreementPair, StageReport, "not the one the Capsule commits")
	}
	{
		// The pair's own member names, exactly: another case, or a second
		// agent_input so spelled, is refused.
		var m map[string]json.RawMessage
		require.NoError(t, json.Unmarshal(seal(withRuling(RoleSeller)), &m))
		renamed, err := json.Marshal(map[string]json.RawMessage{"Record": m["record"], "agent_input": m["agent_input"]})
		require.NoError(t, err)
		add("pair-member-in-another-case", renamed, h.agreementPair, StageReport, "not a report pair")
		twice, err := json.Marshal(map[string]json.RawMessage{"record": m["record"], "agent_input": m["agent_input"],
			"Agent_Input": withRuling(RoleBuyer)})
		require.NoError(t, err)
		add("pair-agent-input-twice", twice, h.agreementPair, StageReport, "not a report pair")
	}
	add("the-first-record-is-the-report", seal(withRuling(RoleSeller)), seal(withRuling(RoleSeller)), StageBook, "")
	add("the-report-is-a-book-pair", h.agreementPair, h.agreementPair, StageReport, "not a report pair")
	return cases
}

func TestVerifyReport(t *testing.T) {
	for _, c := range verifyCases(t) {
		report, err := hex.DecodeString(c.Report)
		require.NoError(t, err)
		first, err := hex.DecodeString(c.First)
		require.NoError(t, err)
		got, err := VerifyReport(report, first)
		if c.Want.Stage == "" {
			require.NoError(t, err, c.Name)
			assert.Equal(t, c.Want.KeyID, got.KeyID, c.Name)
			assert.Equal(t, Profile, got.Report.Profile, c.Name)
			continue
		}
		var se *StageError
		require.ErrorAs(t, err, &se, c.Name)
		assert.Equal(t, c.Want.Stage, se.Stage, c.Name)
		assert.Contains(t, err.Error(), c.Want.Error, c.Name)
	}
}

// TestReportVerifyVectors writes and checks testdata/deal-v1/report-verify
// (EB_WRITE_DEAL_V1_VECTORS=1), which the Rust and Python ports replay.
func TestReportVerifyVectors(t *testing.T) {
	out := map[string]any{
		"description": "VerifyReport (design §9, \"Verifying a report\"): each case a sealed v1 report pair and the first record of the holder's deal book it is read against, as hex, and what Go gives: the signer's key_id, or the stage and a fragment of the error. Written by dealprofile/xdealv1 TestReportVerifyVectors (EB_WRITE_DEAL_V1_VECTORS=1).",
		"cases":       verifyCases(t),
	}
	b, err := json.MarshalIndent(out, "", "  ")
	require.NoError(t, err)
	b = append(b, '\n')
	if os.Getenv("EB_WRITE_DEAL_V1_VECTORS") == "1" {
		require.NoError(t, os.MkdirAll(filepath.Dir(reportVerifyVectors), 0o755))
		require.NoError(t, os.WriteFile(reportVerifyVectors, b, 0o644))
	}
	want, err := os.ReadFile(reportVerifyVectors)
	require.NoError(t, err)
	require.True(t, bytes.Equal(want, b), "%s differs; rerun with EB_WRITE_DEAL_V1_VECTORS=1", reportVerifyVectors)
}

// ruling.independence is the producer's finding (#1186): absent, or the one
// value "shared_operator", which a report passes with; any other value, such
// as a positive "independent", is refused. These cases stay out of the
// shared vectors the frozen Rust and Python ports replay (#782).
func TestVerifyReportRulingIndependence(t *testing.T) {
	h := newHandshake(t, nil)
	verify := func(value any) error {
		r := sampleReport(t, h, "appendix-a-21-nov")
		if value != nil {
			rulingRow(t, r)["independence"] = value
		}
		_, err := VerifyReport(sealReport(t, "seller", payloadOf(t, r), ""), h.agreementPair)
		return err
	}
	require.NoError(t, verify(nil))
	require.NoError(t, verify(IndependenceSharedOperator))
	for _, bad := range []any{"independent", "", "not independent (shared operator)", true, nil} {
		if bad == nil {
			continue
		}
		assert.Error(t, verify(bad), "%v", bad)
	}
	// The member is omitted from the JSON when empty.
	raw, err := json.Marshal(ReportRuling{Record: "r", Value: "met"})
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "independence")
}

// A counterparty conflict member refuses what BuildReport never writes.
func TestConflictCheck(t *testing.T) {
	id := func(c byte) string { return strings.Repeat(string(c), 64) }
	good := func() Report {
		return Report{RestsOn: ReportRestsOn{Counterparty: &ReportCounterpartLog{
			LogID: "deal/b", Counted: 2,
			Conflict: &ReportConflict{Basis: ConflictFirstReceived, Agreement: id('a'),
				Others: []ReportOtherAgreement{{LogID: "deal/c", RecordID: id('b')}, {LogID: "deal/d", RecordID: id('c')}}},
		}}}
	}
	require.NoError(t, conflictCheck(good()))
	require.NoError(t, conflictCheck(Report{}), "no counterparty, no conflict")
	r := good()
	r.RestsOn.Counterparty.Conflict = nil
	require.NoError(t, conflictCheck(r), "no conflict member")

	for name, edit := range map[string]func(*ReportConflict, *ReportCounterpartLog){
		"basis":                                func(c *ReportConflict, _ *ReportCounterpartLog) { c.Basis = "later" },
		"no others":                            func(c *ReportConflict, _ *ReportCounterpartLog) { c.Others = nil },
		"others out of order":                  func(c *ReportConflict, _ *ReportCounterpartLog) { c.Others[0].LogID = "deal/e" },
		"other is the counted log":             func(c *ReportConflict, cp *ReportCounterpartLog) { c.Others[0].LogID = cp.LogID },
		"empty other log":                      func(c *ReportConflict, _ *ReportCounterpartLog) { c.Others[0].LogID = "" },
		"bad record id":                        func(c *ReportConflict, _ *ReportCounterpartLog) { c.Others[1].RecordID = "xyz" },
		"repeated record id":                   func(c *ReportConflict, _ *ReportCounterpartLog) { c.Others[1].RecordID = c.Others[0].RecordID },
		"other repeats the counted agreement":  func(c *ReportConflict, _ *ReportCounterpartLog) { c.Others[0].RecordID = c.Agreement },
		"agreement missing while counting":     func(c *ReportConflict, _ *ReportCounterpartLog) { c.Agreement = "" },
		"agreement named with nothing counted": func(_ *ReportConflict, cp *ReportCounterpartLog) { cp.Counted = 0 },
		"agreement not a record id":            func(c *ReportConflict, _ *ReportCounterpartLog) { c.Agreement = "nope" },
	} {
		r := good()
		edit(r.RestsOn.Counterparty.Conflict, r.RestsOn.Counterparty)
		assert.Error(t, conflictCheck(r), name)
	}
	// Nothing counted (a fork at the first record) names no agreement.
	r = good()
	r.RestsOn.Counterparty.Counted, r.RestsOn.Counterparty.Conflict.Agreement = 0, ""
	require.NoError(t, conflictCheck(r))
}
