package deal

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/actionstate/deal/go/rowstatus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A report asked before the checkpoint says what it waits for, not that the
// request was wrong (evidencebook#1491): plain and with --out a new file, and
// no file is written; once checkpointed, both work.
func TestAReportBeforeItsCheckpointSaysItIsWaiting(t *testing.T) {
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	// A witness it could be sent to: with none, the report makes it itself.
	endpoint, _ := countingWitness(t)
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	p.Checkpoint.Endpoint, p.Checkpoint.PublicKey = endpoint, strings.Repeat("ab", 32)
	require.NoError(t, cli.SaveProfile(p, true))
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+v1LnHash+`"`)))
	check := out["check_id"].(string)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", filepath.Join(t.TempDir(), "paid.json"))
	file := filepath.Join(t.TempDir(), "report.json")
	for _, args := range [][]string{nil, {"--out", file}} {
		stdout, err := invoke(t, "", append([]string{"--profile", "deal", "deal", "report", "--deal", h.dealID}, args...)...)
		require.Error(t, err)
		var got map[string]any
		require.NoError(t, json.Unmarshal([]byte(stdout), &got), stdout)
		assert.Equal(t, "I can't write the report yet: some of this deal's records aren't in a checkpoint. I can make one now and then write the report. That works without a network; a witness, if one is set up, may get a fingerprint and the time, never the records. I may also look up an email sender's domain on the internet. Shall I?", got["say"])
		assert.Contains(t, got["error"], "records after its last checkpoint")
		assert.NoFileExists(t, file)
	}
	require.Equal(t, "ticked", dealRun(t, "tick", "--now")["state"])
	dealRun(t, "report", "--deal", h.dealID, "--out", file)
	assert.FileExists(t, file)
}

// The notes say the window's end month-first in UTC; a value that is not a
// time is said as written, and the row keeps its own.
func TestTheRowNotesSayTheWindowEndInWords(t *testing.T) {
	assert.Equal(t, "Dec 5, 2099, 00:00 UTC", readInstant("2099-12-05T00:00:00Z"))
	assert.Equal(t, "Nov 5, 2026, 04:59 UTC", readInstant("2026-11-04T23:59:59-05:00"))
	assert.Equal(t, xdealv1.NotSet, readInstant(xdealv1.NotSet))
	rows := []xdealv1.ReportRow{{ID: "p", Status: rowstatus.Waiting, Check: xdealv1.CheckPassed, WindowEnd: "2026-11-04T23:59:59Z"}}
	v1RowStateNotes(nil, rows, true, nil, nil)
	assert.Equal(t, "2026-11-04T23:59:59Z", rows[0].WindowEnd)
}

// The command says the window end in words beside the report, which keeps it.
func TestDealReportSaysAWaitingRowsWindowEndMonthFirst(t *testing.T) {
	h := agreedBoth(t, oneForum)
	h.buyer.act(t)
	dealRun(t, "statement", "--deal", h.dealID, "--statement", "paid_as_agreed=met", "--out", filepath.Join(t.TempDir(), "s.json"))
	clockAt(t, cli.Clock().Add(72*time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	out := dealRun(t, "report", "--deal", h.dealID)
	var row map[string]any
	for _, r := range out["report"].(map[string]any)["rows"].([]any) {
		if m := r.(map[string]any); m["id"] == "paid_as_agreed" {
			row = m
		}
	}
	require.Equal(t, "waiting", row["status"], "%v", out)
	assert.Equal(t, "2026-11-04T23:59:59Z", row["window_end"], "the row keeps its time")
	assert.Contains(t, out["row_notes"].(map[string]any)["paid_as_agreed"], "waiting: only one side has said how this went; it counts as uncontested if the other side says nothing by Nov 4, 2026, 23:59 UTC")
}

// A row the report leaves open or unchecked says why beside the report.
func TestTheReportExplainsAWaitingAndAnUncheckedRow(t *testing.T) {
	rows := []xdealv1.ReportRow{
		{ID: "paid", Status: rowstatus.Waiting, Check: xdealv1.CheckNotRun, WindowEnd: "2026-11-04T23:59:59Z"},
		{ID: "keys", Status: rowstatus.NotDue, Check: xdealv1.CheckNotRun},
		{ID: "ok", Status: rowstatus.Agreed, Check: xdealv1.CheckPassed},
	}
	notes := v1RowStateNotes(map[string][]string{"paid": {"first"}}, rows, true,
		map[string]xdealv1.PaymentResult{"paid": {Reason: xdealv1.ReasonNotAgreed}},
		map[string]string{"keys": xdealv1.NotRunNoAcceptorKey})
	assert.Equal(t, []string{"first",
		"waiting: only one side has said how this went; it counts as uncontested if the other side says nothing by Nov 4, 2026, 23:59 UTC",
		"the payment check did not run: it needs both sides' records of the payment, and this report has at most one side's"}, notes["paid"])
	assert.Equal(t, []string{v1NotRunNotes[xdealv1.NotRunNoAcceptorKey]}, notes["keys"])
	assert.NotContains(t, notes, "ok")
	for reason, want := range map[string]string{
		xdealv1.ReasonSeveralPayments: "more than one payment row",
		xdealv1.ReasonUnjoined:        "cannot be matched",
	} {
		got := v1RowStateNotes(nil, []xdealv1.ReportRow{{ID: "p", Check: xdealv1.CheckNotRun}}, true, map[string]xdealv1.PaymentResult{"p": {Reason: reason}}, nil)["p"]
		require.Len(t, got, 1, reason)
		assert.Contains(t, got[0], want)
	}
	assert.Equal(t, []string{"agreed by both sides so far; the dispute window ends Nov 4, 2026, 23:59 UTC"},
		v1RowStateNotes(nil, []xdealv1.ReportRow{{ID: "p", Status: rowstatus.AgreedSoFar, Check: xdealv1.CheckPassed, WindowEnd: "2026-11-04T23:59:59Z"}}, true, nil, nil)["p"])
	assert.Equal(t, []string{"the payment check did not run: the payment is still recorded as pending"},
		v1RowStateNotes(nil, []xdealv1.ReportRow{{ID: "p", Check: xdealv1.CheckNotRun}}, true, map[string]xdealv1.PaymentResult{"p": {Reason: xdealv1.ReasonPending}}, nil)["p"])
}

func TestTheIntervalIsSaidInWords(t *testing.T) {
	for d, want := range map[time.Duration]string{time.Minute: "1 minute", 5 * time.Minute: "5 minutes", 90 * time.Second: ShortDuration(90 * time.Second)} {
		assert.Equal(t, want, spokenInterval(d), d)
	}
}

// Where the shop signed nothing, the notes never present the window's end as a dispute
// deadline: the row is the person's own record (Sherlock, Muse 4009dd0a).
func TestAShopThatSignedNothingHasNoDisputeDeadlineInTheNotes(t *testing.T) {
	rows := []xdealv1.ReportRow{
		{ID: "w", Status: rowstatus.Waiting, Check: xdealv1.CheckPassed, WindowEnd: "2026-11-04T23:59:59Z"},
		{ID: "a", Status: rowstatus.AgreedSoFar, Check: xdealv1.CheckPassed, WindowEnd: "2026-11-04T23:59:59Z"},
	}
	notes := v1RowStateNotes(nil, rows, false, nil, nil)
	for _, id := range []string{"w", "a"} {
		require.Equal(t, []string{shopSignedNothingNote}, notes[id], id)
		assert.NotContains(t, notes[id][0], "Nov 4")
		assert.NotContains(t, notes[id][0], "window")
	}
}

// Sherlock's case, on the real command: a purchase whose shop signs nothing (the deal
// starts at the buyer's first act), the buyer records "not delivered" ten days after
// delivery was due. The row shows not_met and its notes give no dispute deadline; before
// any statement the notes give none either.
func TestAShopThatSignedNothingNeverGetsADisputeDeadlineInTheReport(t *testing.T) {
	dealID := noLayerAgreedWith(t, func(o string) string {
		return strings.Replace(o, `"window_end": {"at": "2026-11-04T23:59:59Z"}}
    ],`, `"window_end": {"at": "2026-11-04T23:59:59Z"}},
      {"id": "item_delivered", "owed_by": "seller", "owed": {"item": "lamp"}, "due": {"at": "2026-11-01T23:59:59Z"}, "window_end": {"at": "2026-12-01T23:59:59Z"}}
    ],`, 1)
	})
	check := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+v1LnHash+`"`)))
	id := check["check_id"].(string)
	dealRun(t, "settle", "--deal", dealID, "--check", id, "--sent", "--payment-ref-type", "ln.payment_hash")
	dealRun(t, "settle", "--deal", dealID, "--check", id, "--status", "settled", "--out", filepath.Join(t.TempDir(), "paid.json"))
	rowOf := func() (map[string]any, string) {
		t.Helper()
		clockAt(t, cli.Clock().Add(10*time.Minute))
		dealRun(t, "tick")
		out := dealRun(t, "report", "--deal", dealID)
		raw, err := json.Marshal(out["row_notes"])
		require.NoError(t, err)
		for _, r := range out["report"].(map[string]any)["rows"].([]any) {
			if m := r.(map[string]any); m["id"] == "item_delivered" {
				return m, string(raw)
			}
		}
		require.Fail(t, "no item_delivered row", "%v", out)
		return nil, ""
	}
	for _, notes := range func() []string { _, n := rowOf(); return []string{n} }() {
		assert.NotContains(t, notes, "uncontested if")
		assert.NotContains(t, notes, "dispute window ends")
	}
	clockAt(t, time.Date(2026, 11, 11, 12, 0, 0, 0, time.UTC)) // ten days after delivery was due
	dealRun(t, "statement", "--deal", dealID, "--statement", "item_delivered=not_met", "--out", filepath.Join(t.TempDir(), "s.json"))
	row, notes := rowOf()
	assert.Equal(t, "not_met", row["value"], "%v", row)
	assert.Contains(t, notes, shopSignedNothingNote)
	// The sentence itself (actionstate#3531), not the constant against itself.
	assert.Equal(t, "Only you have said how this went. No signed records from the shop are part of this purchase, so no answer from it will appear here.", shopSignedNothingNote)
	assert.NotContains(t, notes, "uncontested if")
	assert.NotContains(t, notes, "dispute window ends")
}
