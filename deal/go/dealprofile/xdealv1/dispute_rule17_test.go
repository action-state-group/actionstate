// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/deal/go/rowstatus"
)

// The cases of rule 17 and the referee's ruling (actionstate#668), one file
// each, which the Rust and Python ports replay.
const disputeCaseDir = "../../../../testdata/deal-v1/dispute-copy/cases"

type sharedCase struct {
	Kind string `json:"kind"`
	// copy
	Bundle     json.RawMessage `json:"bundle,omitempty"`
	Definition json.RawMessage `json:"definition,omitempty"`
	Checked    []string        `json:"checked,omitempty"`
	Stated     []string        `json:"stated,omitempty"`
	// verdicts
	Verdicts       []ReadinessRow `json:"verdicts,omitempty"`
	DefinitionRows []sharedRow    `json:"definition_rows,omitempty"`
	Held           []string       `json:"held,omitempty"`
	// facts
	AgreementRole string         `json:"agreement_role,omitempty"`
	Reason        string         `json:"reason,omitempty"`
	Offered       []Row          `json:"offered,omitempty"`
	Records       []sharedRecord `json:"records,omitempty"`
	Facts         []string       `json:"facts,omitempty"`
	// ruling
	Ruling    json.RawMessage `json:"ruling,omitempty"`
	Agreement json.RawMessage `json:"agreement,omitempty"`
	// status
	Books  json.RawMessage   `json:"books,omitempty"`
	At     string            `json:"at,omitempty"`
	Stamps json.RawMessage   `json:"stamps,omitempty"`
	Rows   map[string]string `json:"rows,omitempty"`
	Want   string            `json:"want,omitempty"`
}

type sharedRow struct {
	ID    string `json:"id"`
	Check string `json:"check"`
}

type sharedRecord struct {
	Role   string          `json:"role"`
	Record json.RawMessage `json:"record"`
}

// shared writes c to its file (EB_WRITE_DEAL_V1_VECTORS=1) and gives what the
// file holds; a bundle is built anew each run, so it is read from the file.
func shared(t *testing.T, name string, c sharedCase) sharedCase {
	t.Helper()
	path := filepath.Join(disputeCaseDir, name+".json")
	if os.Getenv("EB_WRITE_DEAL_V1_VECTORS") == "1" {
		require.NoError(t, os.MkdirAll(disputeCaseDir, 0o755))
		require.NoError(t, os.WriteFile(path, append(extJSON(t, c), '\n'), 0o644))
	}
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	var out sharedCase
	require.NoError(t, json.Unmarshal(raw, &out))
	return out
}

func encoded(t *testing.T, r Record) json.RawMessage {
	t.Helper()
	payload, _, err := Encode(r)
	require.NoError(t, err)
	return payload
}

func TestDisputeRule17Copies(t *testing.T) {
	const due = "r13_1_cardholder_expected_date_or_address"
	const (
		notReceived = "r13_1_cardholder_item_not_received"
		described   = "r13_1_cardholder_purchase_description"
		attempt     = "r13_1_cardholder_attempt_to_resolve"
	)
	stated := []string{notReceived, described, attempt}
	pack, err := os.ReadFile("../../readiness/pack.json")
	require.NoError(t, err)
	noID := map[string]any{}
	require.NoError(t, json.Unmarshal(pack, &noID))
	for _, one := range noID["rows"].([]any) {
		if row := one.(map[string]any); row["id"] == due {
			delete(row, "id")
		}
	}
	for name, c := range map[string]sharedCase{
		"copy-met-borne-out": {Bundle: disputeCopy(t, nil, nil), Checked: []string{due}, Stated: stated},
		"copy-not-met-contradicted": {Bundle: disputeCopy(t, func(c *disputeCase) {
			c.report.Readiness.Rows[1].Verdict = "not_met"
		}, nil), Want: "contradicts"},
		"definition-row-without-id": {Bundle: disputeCopy(t, nil, nil), Definition: extJSON(t, noID), Want: "has no id"},
	} {
		t.Run(name, func(t *testing.T) {
			c.Kind = "copy"
			c = shared(t, name, c)
			definition := []byte(c.Definition)
			if definition == nil {
				definition = pack
			}
			got, err := VerifyDisputeCopy(c.Bundle, definition)
			if c.Want != "" {
				require.ErrorContains(t, err, c.Want)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, c.Checked, got.Checked)
			assert.Equal(t, c.Stated, got.Stated)
			bare, err := VerifyDisputeCopy(c.Bundle, nil)
			require.NoError(t, err)
			assert.Empty(t, bare.Checked, "nothing is checked without the definition")
			assert.Len(t, bare.Stated, len(c.Checked)+len(c.Stated), "every row is stated")
		})
	}
}

// One case for each line of rule 17's table (actionstate#3823).
func TestDisputeRule17Verdicts(t *testing.T) {
	one := func(verdict, check string, held bool, checked, stated []string, want string) sharedCase {
		c := sharedCase{Verdicts: []ReadinessRow{{ID: "r", Verdict: verdict}},
			DefinitionRows: []sharedRow{{ID: "r", Check: check}}, Checked: checked, Stated: stated, Want: want}
		if held {
			c.Held = []string{check}
		}
		return c
	}
	row := []string{"r"}
	noDefinition := one("met", "return_made", true, nil, row, "")
	noDefinition.DefinitionRows = nil
	for name, c := range map[string]sharedCase{
		"verdicts-met-with-record":              one("met", "return_made", true, row, nil, ""),
		"verdicts-met-without-record":           one("met", "return_made", false, nil, nil, "contradicts"),
		"verdicts-not-evaluable-with-record":    one("not_evaluable", "return_made", true, nil, nil, "contradicts"),
		"verdicts-not-evaluable-without-record": one("not_evaluable", "return_made", false, row, nil, ""),
		"verdicts-not-met-with-record":          one("not_met", "return_made", true, nil, nil, "contradicts"),
		"verdicts-not-met-without-record":       one("not_met", "return_made", false, nil, row, ""),
		"verdicts-does-not-apply":               one("does_not_apply", "return_made", true, nil, row, ""),
		"verdicts-other-check":                  one("met", "delivery_proof", false, nil, row, ""),
		"verdicts-no-definition":                noDefinition,
	} {
		t.Run(name, func(t *testing.T) {
			c.Kind = "verdicts"
			c = shared(t, name, c)
			var rows []definitionRow
			for _, r := range c.DefinitionRows {
				rows = append(rows, definitionRow{r.ID, r.Check})
			}
			held := map[string]bool{}
			for _, check := range c.Held {
				held[check] = true
			}
			checked, stated, err := checkVerdicts(c.Verdicts, rows, held)
			if c.Want != "" {
				require.ErrorContains(t, err, c.Want)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, c.Checked, checked)
			assert.Equal(t, c.Stated, stated)
		})
	}
}

func TestDisputeRule17Facts(t *testing.T) {
	a := buildAppendixA(t)
	record := func(role, path string, body Body) sharedRecord {
		r := a.record(path)
		r.Body = body
		r.Block.RecordType = body.RecordType()
		return sharedRecord{Role: role, Record: encoded(t, r)}
	}
	delivery := []Row{a.record("appendix-a/buyer-journal/05-offer.json").Body.(*ProposeBody).TermsRows.Rows[1]}
	delivery[0].Kind, delivery[0].Due = RowKindDelivery, Date{At: "2026-11-05T23:59:59Z"}
	perform := *a.record("appendix-a/seller-book/03-delivery.json").Body.(*PerformBody)
	perform.Act, perform.Carrier, perform.Tracking = "return_unused", "Parcel Co", "PC123"
	perform.Statements = statements()
	bare := perform
	bare.Carrier, bare.Tracking = "", ""
	cancel := *a.record("appendix-a/buyer-book/04-not-as-described.json").Body.(*StatementBody)
	cancel.CancelRequest = true
	cancel.Statements = statements(StatementItem{Row: delivery[0].ID, Value: "met"})
	refund := *a.record("appendix-a/seller-book/07-refund.json").Body.(*SettleBody)
	for name, c := range map[string]sharedCase{
		"facts-offer-states-a-date": {AgreementRole: RoleBuyer, Offered: delivery, Facts: []string{"expected_date_or_address"}},
		"facts-cancelled-order-expected-date": {AgreementRole: RoleBuyer, Reason: "13.7", Offered: delivery,
			Facts: []string{"date_received", "expected_date_or_address"}},
		"facts-not-as-described-expected-date": {AgreementRole: RoleBuyer, Reason: "13.3", Offered: delivery,
			Facts: []string{"expected_date_or_address"}},
		"facts-buyer-return": {AgreementRole: RoleBuyer, Records: []sharedRecord{
			record(RoleBuyer, "appendix-a/seller-book/03-delivery.json", &perform)},
			Facts: []string{"return_details", "return_made"}},
		"facts-buyer-return-without-carrier": {AgreementRole: RoleBuyer, Records: []sharedRecord{
			record(RoleBuyer, "appendix-a/seller-book/03-delivery.json", &bare)}, Facts: []string{"return_made"}},
		"facts-seller-return-states-nothing": {AgreementRole: RoleBuyer, Records: []sharedRecord{
			record(RoleSeller, "appendix-a/seller-book/03-delivery.json", &perform)}, Facts: []string{}},
		"facts-buyer-cancel-and-receipt": {AgreementRole: RoleBuyer, Offered: delivery, Records: []sharedRecord{
			record(RoleBuyer, "appendix-a/buyer-book/04-not-as-described.json", &cancel)},
			Facts: []string{"cancellation_date", "date_received", "expected_date_or_address"}},
		"facts-seller-refund": {AgreementRole: RoleBuyer, Records: []sharedRecord{
			record(RoleSeller, "appendix-a/seller-book/07-refund.json", &refund)}, Facts: []string{"credit_due"}},
		"facts-buyer-refund-states-no-credit": {AgreementRole: RoleBuyer, Records: []sharedRecord{
			record(RoleBuyer, "appendix-a/seller-book/07-refund.json", &refund)}, Facts: []string{}},
	} {
		t.Run(name, func(t *testing.T) {
			c.Kind = "facts"
			c = shared(t, name, c)
			var records []factRecord
			for _, one := range c.Records {
				r, err := Decode(one.Record)
				require.NoError(t, err)
				records = append(records, factRecord{role: one.Role, body: r.Body})
			}
			got := slices.Sorted(maps.Keys(disputeFacts(c.Reason, c.Offered, records)))
			assert.ElementsMatch(t, c.Facts, got)
		})
	}
}

func TestRefereeRulingUnderABackup(t *testing.T) {
	a := buildAppendixA(t)
	ruling := a.record("appendix-a/case-book/01-ruling.json")
	agreement := a.record("appendix-a/buyer-book/01-agreement.json")
	body := *ruling.Body.(*RulingBody)
	stepped := body
	stepped.SteppedIn, stepped.Dispute = "refusal", a.ref("appendix-a/buyer-book/05-dispute.json")
	with := func(r Record, b Body) json.RawMessage {
		r.Body = b
		return encoded(t, r)
	}
	backed := *agreement.Body.(*AgreeBody)
	backup := *backed.Adjudicator.V
	backup.KeyID = backed.CheckpointKey
	backed.BackupAdjudicator = Some(backup)
	statement := &RefereeStatement{Operator: "Lamp Court Ltd", Ties: "none", FeePayer: "the buyer", RecordURL: "https://referee.example/record"}
	backed.AdjudicatorStatement, backed.BackupAdjudicatorStatement = statement, statement
	backed.OwnTies = &OwnTies{Adjudicator: "none", BackupAdjudicator: Some("none")}
	named := body
	named.Dispute = stepped.Dispute
	for name, c := range map[string]sharedCase{
		"ruling-stepped-in-under-the-referee": {Ruling: with(ruling, &stepped), Agreement: with(agreement, &backed), Want: "stepped_in"},
		"ruling-stepped-in-with-no-backup":    {Ruling: with(ruling, &stepped), Agreement: encoded(t, agreement), Want: "stepped_in"},
		"ruling-without-dispute-under-backup": {Ruling: encoded(t, ruling), Agreement: with(agreement, &backed), Want: "carries dispute"},
		"ruling-with-dispute-under-backup":    {Ruling: with(ruling, &named), Agreement: with(agreement, &backed)},
	} {
		t.Run(name, func(t *testing.T) {
			c.Kind = "ruling"
			c = shared(t, name, c)
			r, err := Decode(c.Ruling)
			require.NoError(t, err)
			ag, err := Decode(c.Agreement)
			require.NoError(t, err)
			if c.Want == "" {
				require.NoError(t, CheckRuling(r, ag))
				return
			}
			require.ErrorContains(t, CheckRuling(r, ag), c.Want)
		})
	}
}

func TestRefusedRulingDecidesNoRow(t *testing.T) {
	for name, edit := range map[string]func(map[string]any){
		"status-stepped-in-ruling-decides-no-row": func(books map[string]any) {
			for _, one := range books["case_book"].([]any) {
				rec := one.(map[string]any)["record"].(map[string]any)
				rec["body"].(map[string]any)["stepped_in"] = "refusal"
			}
		},
		"status-ruling-without-dispute-under-backup-decides-no-row": func(books map[string]any) {
			// The offer and both agreements name a backup, so the rulings,
			// which carry no dispute, are refused.
			body := func(rec any) map[string]any { return rec.(map[string]any)["body"].(map[string]any) }
			offer := body(books["offer"])
			backup := maps.Clone(offer["adjudicator"].(map[string]any))
			backup["key_id"] = strings.Repeat("2", 64)
			offer["backup_adjudicator"] = backup
			digest, err := Digest(extJSON(t, books["offer"]))
			require.NoError(t, err)
			for _, side := range []string{"own", "counterpart"} {
				list, _ := books[side].([]any)
				if len(list) == 0 {
					continue
				}
				agreement := body(list[0].(map[string]any)["record"])
				agreement["backup_adjudicator"] = backup
				agreement["offer"].(map[string]any)["digest"] = digest
			}
		},
	} {
		t.Run(name, func(t *testing.T) { refusedRulingDecidesNoRow(t, name, edit) })
	}
}

func refusedRulingDecidesNoRow(t *testing.T, name string, edit func(map[string]any)) {
	t.Helper()
	var all struct {
		Cases []map[string]json.RawMessage `json:"cases"`
	}
	raw, err := os.ReadFile(filepath.Join(statusDir, "vectors.json"))
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, &all))
	base := all.Cases[0]
	var books map[string]any
	require.NoError(t, json.Unmarshal(base["books"], &books))
	edit(books)
	rowsOf := func(c sharedCase) map[string]string {
		var b StatusBooks
		require.NoError(t, json.Unmarshal(c.Books, &b))
		v, err := BuildStatus(b)
		require.NoError(t, err)
		stamps := map[uint64]string{}
		if c.Stamps != nil {
			require.NoError(t, json.Unmarshal(c.Stamps, &stamps))
		}
		out := map[string]string{}
		for _, row := range v.Rows {
			res, err := rowstatus.Compute(resolve(t, row, c.At, stamps))
			require.NoError(t, err)
			out[row.ID] = string(res.Status)
		}
		return out
	}
	c := sharedCase{Kind: "status", Books: extJSON(t, books), Stamps: base["stamps"]}
	require.NoError(t, json.Unmarshal(base["at"], &c.At))
	c.Rows = rowsOf(c)
	c = shared(t, name, c)
	assert.Equal(t, c.Rows, rowsOf(c))
	// The same books, their rulings made acceptable, decide a row.
	for _, one := range books["case_book"].([]any) {
		body := one.(map[string]any)["record"].(map[string]any)["body"].(map[string]any)
		delete(body, "stepped_in")
		body["dispute"] = map[string]any{"type": RecordRef, "digest_alg": DigestAlg, "digest": strings.Repeat("3", 64)}
	}
	accepted := c
	accepted.Books = extJSON(t, books)
	assert.NotEqual(t, rowsOf(accepted), c.Rows, "the ruling decides a row where it is not refused")
}
