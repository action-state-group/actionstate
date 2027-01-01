package deal

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const retailDemo = "../../../../skills/deal/demo/retail-checkout"

// auditHostRun runs `deal audit-host` and decodes its result, which is printed
// whether or not anything is unrecorded.
func auditHostRun(t *testing.T, args ...string) (map[string]any, error) {
	t.Helper()
	out, err := invoke(t, "", append([]string{"--profile", "deal", "deal", "audit-host"}, args...)...)
	var m map[string]any
	require.NoError(t, json.NewDecoder(strings.NewReader(out)).Decode(&m), out)
	return m, err
}

// The approval text is the card: the tag, the question, the facts and the
// reasons. When the check goes stale is in the check's output and its sealed
// record, not in the prompt.
func TestDealCheckApprovalTextCarriesTheFindingAndWhenItGoesStale(t *testing.T) {
	dealFixture(t)
	dealID := openJetSki(t)
	check := dealRun(t, "check", "--deal", dealID, "--stale-after", "5m", "--input", filepath.Join(jetSkiDemo, "06-check-pay.json"))
	assert.Equal(t, "DEMO · STOP: CHECK THIS\n"+
		"Pay $200 to M. Torres (coastal-jet-rentals.example): jet ski rental?\n"+
		"$200 · on the Zelle rail · not refundable\n"+
		"Saying yes also agrees to paying by Zelle (was card) and no refunds (was refunds allowed).\n"+
		"Why I'm asking: the payee was Coastal Jet Rentals LLC when you first talked, and is M. Torres now. The way to get your money back changed. Money paid this way can't be pulled back.\n"+
		"Good to know: they have 2 jet skis for Saturday (not checked).", check["approval_text"])
	assert.NotContains(t, check["approval_text"], "5m", "when the check goes stale is not in the prompt")
	assert.Equal(t, check["approval_text"], check["card"], "one block: the card sealed is the text shown")
	assert.Equal(t, float64(5), check["stale_after_minutes"])
	assert.Equal(t, "2026-09-27T18:00:00Z", check["checked_at"])
	_, err := invoke(t, "", "--profile", "deal", "deal", "check", "--deal", dealID, "--stale-after", "10s", "--input", filepath.Join(jetSkiDemo, "06-check-pay.json"))
	require.ErrorIs(t, err, cli.ErrInput)
}

func TestDealAuditHostListsAPaymentWithNoDeal(t *testing.T) {
	dealFixture(t)
	result, err := auditHostRun(t, "--executions", filepath.Join(bookingFixture, "..", "executions-unrecorded.jsonl"), "--from", "2026-09-27T00:00:00Z", "--to", "2026-09-28T00:00:00Z")
	require.ErrorIs(t, err, cli.ErrPartial, "anything unrecorded exits partial")
	unrecorded := result["unrecorded"].([]any)
	require.Len(t, unrecorded, 1)
	assert.Equal(t, "1 action on this device has no record.", result["say"])
	assert.Equal(t, "c4", unrecorded[0].(map[string]any)["id"], "the sub-task's payment, not the parent's spawn and steer calls")
	assert.Equal(t, "t-browser", unrecorded[0].(map[string]any)["task"])
	assert.Len(t, result["failed_attempts"], 1)
	assert.Equal(t, float64(1), result["outside_period"])
	assert.Equal(t, float64(3), result["not_consequential"])
	assert.True(t, strings.HasPrefix(result["summary"].(string), "1 of 1 consequential actions have no deal record"))
	assert.NotEmpty(t, result["coverage"].(map[string]any)["cannot_see"])
}

func TestDealAuditHostMatchesAChecksDealAndRefusesBadRecords(t *testing.T) {
	dealFixture(t)
	dealID := dealRun(t, "open", "--input", filepath.Join(retailDemo, "open.json"))["deal_id"].(string)
	dealRun(t, "check", "--deal", dealID, "--input", filepath.Join(retailDemo, "check-pay.json"))
	path := writeJSON(t, `{"id":"c1","at":"2026-09-27T18:05:00Z","tool":"make_payment","action":"pay","amount_minor":627,"currency":"USD","status":"unknown","deal_id":"`+dealID+`"}`)
	result, err := auditHostRun(t, "--executions", path, "--to", "2026-09-28T00:00:00Z")
	require.NoError(t, err)
	assert.Equal(t, "check", result["recorded"].([]any)[0].(map[string]any)["matched_by"])

	// A different amount is not the checked payment.
	path = writeJSON(t, `{"id":"c1","at":"2026-09-27T18:05:00Z","tool":"make_payment","action":"pay","amount_minor":9999,"status":"succeeded"}`)
	_, err = auditHostRun(t, "--executions", path, "--to", "2026-09-28T00:00:00Z")
	require.ErrorIs(t, err, cli.ErrPartial)

	for _, bad := range []string{
		`{"id":"c1","at":"2026-09-27T18:05:00Z","tool":"make_payment","action":"pay","status":"succeeded","extra":1}`,
		`{"id":"c1","at":"yesterday","tool":"make_payment","action":"pay","status":"succeeded"}`,
		`{"id":"c1","at":"2026-09-27T18:05:00Z","tool":"make_payment","action":"refund","status":"succeeded"}`,
		`{"id":"c1","at":"2026-09-27T18:05:00Z","tool":"make_payment","action":"pay","status":"done"}`,
	} {
		_, err := invoke(t, "", "--profile", "deal", "deal", "audit-host", "--executions", writeJSON(t, bad))
		require.ErrorIs(t, err, cli.ErrInput, bad)
	}
}

// The reader takes metadata and digests only. A card number, a code or form
// content in an execution or approval record is refused, and never reaches
// the output, the error, or the store.
func TestDealAuditHostNeverCarriesACardNumber(t *testing.T) {
	dir := dealFixture(t)
	const pan = "4111111111111111"
	spaced := "4111 1111 1111 1111"
	good := `{"id":"c1","at":"2026-09-27T18:05:00Z","task":"t-browser","tool":"make_payment","action":"pay","amount_minor":627,"currency":"USD","status":"succeeded"`
	for _, bad := range []string{
		`{"id":"c1","at":"2026-09-27T18:05:00Z","tool":"make_payment","action":"pay","status":"succeeded","card_number":"` + pan + `"}`,
		`{"id":"c1","at":"2026-09-27T18:05:00Z","tool":"make_payment","action":"pay","status":"succeeded","form_body":{"card":"` + spaced + `","cvc":"123"}}`,
		`{"id":"c1","at":"2026-09-27T18:05:00Z","tool":"make_payment","action":"pay","status":"succeeded","verification_code":"482913"}`,
		`{"id":"` + pan + `","at":"2026-09-27T18:05:00Z","tool":"make_payment","action":"pay","status":"succeeded"}`,
		`{"id":"c1","at":"2026-09-27T18:05:00Z","tool":"make_payment card ` + spaced + `","action":"pay","status":"succeeded"}`,
		`{"id":"c1","at":"2026-09-27T18:05:00Z","task":"t-` + pan + `","tool":"make_payment","action":"pay","status":"succeeded"}`,
		`{"id":"c1","at":"2026-09-27T18:05:00Z","tool":"make_payment","action":"pay","status":"succeeded","merchant_domain":"pay.example/` + pan + `"}`,
		`{"id":"c1","at":"2026-09-27T18:05:00Z","tool":"make_payment","action":"pay","status":"succeeded","reference_sha256":"` + pan + `"}`,
	} {
		out, err := invoke(t, "", "--profile", "deal", "deal", "audit-host", "--executions", writeJSON(t, good+"}\n"+bad))
		require.ErrorIs(t, err, cli.ErrInput, bad)
		assert.NotContains(t, out, pan, bad)
		assert.NotContains(t, out, spaced, bad)
		assert.NotContains(t, cli.SafeError(err), pan, bad)
		assert.NotContains(t, err.Error(), pan, bad)
		assert.NotContains(t, err.Error(), "482913", bad)
	}
	for _, bad := range []string{
		`{"id":"a1","at":"2026-09-27T18:00:00Z","execution_id":"` + pan + `","decision":"approved"}`,
		`{"id":"a1","at":"2026-09-27T18:00:00Z","decision":"approved","card_last4":"1111","card":"` + pan + `"}`,
	} {
		out, err := invoke(t, "", "--profile", "deal", "deal", "audit-host", "--executions", writeJSON(t, good+"}"), "--approvals", writeJSON(t, bad))
		require.ErrorIs(t, err, cli.ErrInput, bad)
		assert.NotContains(t, out, pan, bad)
		assert.NotContains(t, err.Error(), pan, bad)
	}
	// Nothing was written to the store either: audit-host seals nothing.
	raw, err := os.ReadFile(filepath.Join(dir, "deal.db"))
	require.NoError(t, err)
	assert.NotContains(t, string(raw), pan)
	assert.NotContains(t, string(raw), spaced)
}

// `deal reconcile`, the name this command shipped under, still runs it for
// one release: the same result on stdout, a warning on stderr only, and no
// entry in the help.
func TestDealReconcileIsADeprecatedAliasOfAuditHost(t *testing.T) {
	dealFixture(t)
	args := []string{"--executions", filepath.Join(bookingFixture, "..", "executions-unrecorded.jsonl"), "--from", "2026-09-27T00:00:00Z", "--to", "2026-09-28T00:00:00Z"}
	run := func(verb string) (string, string, error) {
		c := testCommand()
		var stdout, stderr bytes.Buffer
		c.SetOut(&stdout)
		c.SetErr(&stderr)
		c.SetArgs(append([]string{"--profile", "deal", "deal", verb}, args...))
		err := c.ExecuteContext(t.Context())
		return stdout.String(), stderr.String(), err
	}
	newOut, newErr, err := run("audit-host")
	require.ErrorIs(t, err, cli.ErrPartial)
	assert.NotContains(t, newErr, dealReconcileDeprecation)
	oldOut, oldErr, err := run("reconcile")
	require.ErrorIs(t, err, cli.ErrPartial)
	assert.Equal(t, newOut, oldOut, "the same stdout, byte for byte")
	assert.Contains(t, oldErr, dealReconcileDeprecation)

	help, err := invoke(t, "", "--profile", "deal", "deal", "--help")
	require.NoError(t, err)
	assert.NotContains(t, help, "audit-host", "an operator's command is not listed")
	assert.NotRegexp(t, `(?m)^\s+reconcile\s`, help, "the alias is hidden")
}

// The plugin's subcommand list, which `capsulectl --help` prints under deal and
// `capsulectl plugin ls` names, is every command that runs, those `deal --help`
// leaves out included: the `reconcile` alias is not one (evidencebook#1606).
func TestDealMetadataListsEveryVisibleDealSubcommand(t *testing.T) {
	var names []string
	for _, c := range setHelpGroups(withSample(dealCommands())).Commands() {
		if _, unlisted := dealHidden[c.Name()]; (!c.Hidden || unlisted) && c.Name() != "help" {
			names = append(names, c.Name())
		}
	}
	assert.ElementsMatch(t, DealMetadata.Subcommands, names)
	assert.NotContains(t, DealMetadata.Subcommands, "reconcile")
}

// An x-deal-v1 deal's own records account for the host's actions on it
// (evidencebook#758): a settled payment covers the host's pay record, by deal
// id or by amount, currency, merchant and time; a pay it does not hold stays
// unrecorded. Beside a v0 deal in the same store, each covers its own.
func TestAuditHostReadsAV1Deal(t *testing.T) {
	h, check := buyerChecked(t, v1LnHash)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", filepath.Join(t.TempDir(), "paid.json"))

	run := func(lines ...string) map[string]any {
		t.Helper()
		path := filepath.Join(t.TempDir(), "executions.jsonl")
		require.NoError(t, os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600))
		result, _ := auditHostRun(t, "--executions", path, "--from", "2026-09-27T00:00:00Z", "--to", "2026-09-28T00:00:00Z")
		return result
	}
	unrecorded := func(result map[string]any) []string {
		var ids []string
		for _, u := range result["unrecorded"].([]any) {
			ids = append(ids, u.(map[string]any)["id"].(string))
		}
		return ids
	}
	pay := func(id, extra string) string {
		return `{"id":"` + id + `","at":"2026-09-27T18:00:00Z","task":"t","tool":"make_payment","action":"pay","currency":"USD","status":"succeeded"` + extra + `}`
	}

	db, err := os.ReadFile(v1Profile(t).Connection.Database)
	require.NoError(t, err)
	byID := run(pay("c1", `,"amount_minor":4500,"deal_id":"`+h.dealID+`"`))
	assert.Empty(t, unrecorded(byID), "the v1 deal's payment covers the host's pay by deal id: %v", byID)
	recorded := byID["recorded"].([]any)
	require.Len(t, recorded, 1)
	assert.Equal(t, "act", recorded[0].(map[string]any)["matched_by"], "the payment's act covers it, before the check")
	after, err := os.ReadFile(v1Profile(t).Connection.Database)
	require.NoError(t, err)
	assert.Equal(t, db, after, "the audit writes nothing to the store")
	byMatch := run(pay("c1", `,"amount_minor":4500,"merchant_domain":"kettle.example"`))
	assert.Empty(t, unrecorded(byMatch), "and by amount, currency, merchant and time: %v", byMatch)
	other := run(pay("c1", `,"amount_minor":999,"deal_id":"`+h.dealID+`"`))
	assert.Equal(t, []string{"c1"}, unrecorded(other), "a pay the deal does not hold stays unrecorded")

	// A v0 deal beside it, its payment noted as an act: the profile set to
	// the legacy version, as for a counterparty that runs only x-deal-v0.
	legacyV0(t)
	v0 := openJetSki(t)
	dealRun(t, "note", "--deal", v0, "--kind", "act", "--input", writeJSON(t, `{"action":"pay","amount_minor":20000,"payee":"M. Torres","rail":"zelle","reference":"z1"}`))
	mixed := run(
		pay("c1", `,"amount_minor":4500,"deal_id":"`+h.dealID+`"`),
		pay("c2", `,"amount_minor":20000,"deal_id":"`+v0+`"`),
		pay("c3", `,"amount_minor":4500,"deal_id":"`+v0+`"`),
	)
	assert.Equal(t, []string{"c3"}, unrecorded(mixed), "each deal covers its own action, and only its own: %v", mixed)
}

// A failed v1 payment moved no money, so it covers no pay: after a failed
// send and a settled retry, a second charge of the same amount stays
// unrecorded (#760 review). The pay check of the failed send stays a step,
// used once.
func TestAuditHostAFailedV1PaymentCoversNothing(t *testing.T) {
	h, first := buyerChecked(t, v1LnHash)
	dealRun(t, "settle", "--deal", h.dealID, "--check", first, "--sent", "--payment-ref-type", "ln.payment_hash")
	dealRun(t, "settle", "--deal", h.dealID, "--check", first, "--status", "failed", "--out", filepath.Join(t.TempDir(), "failed.json"))
	retry := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+strings.Repeat("cd", 32)+`"`)))
	// A payment after a failed one asks (actionstate#3587).
	require.Equal(t, "pause", retry["verdict"], "%v", retry)
	second := retry["check_id"].(string)
	payOn(t, h.dealID, retry)
	dealRun(t, "settle", "--deal", h.dealID, "--check", second, "--status", "settled", "--out", filepath.Join(t.TempDir(), "paid.json"))

	path := filepath.Join(t.TempDir(), "executions.jsonl")
	line := func(id string) string {
		return `{"id":"` + id + `","at":"2026-09-27T18:00:00Z","task":"t","tool":"make_payment","action":"pay","amount_minor":4500,"currency":"USD","deal_id":"` + h.dealID + `","status":"succeeded"}`
	}
	require.NoError(t, os.WriteFile(path, []byte(line("c1")+"\n"+line("c2")+"\n"+line("c3")+"\n"), 0o600))
	result, _ := auditHostRun(t, "--executions", path, "--from", "2026-09-27T00:00:00Z", "--to", "2026-09-28T00:00:00Z")
	var by []string
	for _, r := range result["recorded"].([]any) {
		by = append(by, r.(map[string]any)["matched_by"].(string))
	}
	// One settled act and the two pay checks: three steps, and no failed act.
	assert.ElementsMatch(t, []string{"act", "check", "check"}, by, "%v", result)
	withSession(t, func(s *dealSession) {
		steps, err := s.allCoverSteps(t.Context())
		require.NoError(t, err)
		acts := 0
		for _, st := range steps {
			if st.kind == "act" {
				acts++
				require.NotNil(t, st.amount, "no act without an amount covers a pay")
			}
		}
		assert.Equal(t, 1, acts, "the failed send's act is not a step")
	})
}

// Money coming in is the other side's act: a refund received (act cancel,
// direction in) is no step, so it never covers the user's own cancel. A
// perform's act, which carries no amount, stays a step.
func TestV1CoverEventsDropsMoneyInAndFailedSends(t *testing.T) {
	amount := int64(4500)
	ev := func(kind string, a *dealAct) sealedEvent { return sealedEvent{Event: dealEvent{Kind: kind, Act: a}} }
	in := []sealedEvent{
		ev("open", nil),
		ev("act", &dealAct{Action: "pay", AmountMinor: &amount, Direction: "out"}),
		ev("act", &dealAct{Action: "pay"}),                                           // a failed send
		ev("act", &dealAct{Action: "cancel"}),                                        // a failed refund send
		ev("act", &dealAct{Action: "cancel", AmountMinor: &amount, Direction: "in"}), // a refund received
		ev("act", &dealAct{Action: "commit", Description: "deliver"}),                // a perform
	}
	out := v1CoverEvents(in)
	require.Len(t, out, 3)
	assert.Equal(t, "open", out[0].Event.Kind)
	assert.Equal(t, "pay", out[1].Event.Act.Action)
	assert.Equal(t, "commit", out[2].Event.Act.Action)
	assert.Len(t, in, 6, "the input is not changed")
}

// The audit reads a v1 deal's events as stored: a step whose journal record
// a dead run left pending stays pending (v1Events, which other commands use,
// would append it and clear the payload).
func TestAuditHostLeavesAPendingV1RecordPending(t *testing.T) {
	h := openedV1(t)
	withSession(t, func(s *dealSession) {
		events, err := s.v1Events(t.Context(), h.dealID)
		require.NoError(t, err)
		ev := dealEvent{Kind: "message", Message: &dealMessage{From: "counterparty", Channel: "web", Text: "It ships Monday."}}
		p, err := s.prepareV1(h.dealID, events, ev, false)
		require.NoError(t, err)
		_, err = s.db.ExecContext(t.Context(), `INSERT INTO deal_v1_events (deal_id, n, kind, local, record_digest, payload) VALUES (?, ?, ?, ?, ?, ?)`,
			h.dealID, p.se.Event.N, p.se.Event.Kind, string(p.local), p.se.Digest, p.payload)
		require.NoError(t, err)
	})
	pending := func() int {
		var n int
		withSession(t, func(s *dealSession) {
			require.NoError(t, s.db.QueryRowContext(t.Context(), `SELECT count(*) FROM deal_v1_events WHERE deal_id=? AND length(payload) > 0`, h.dealID).Scan(&n))
		})
		return n
	}
	require.Equal(t, 1, pending(), "a dead run left one record pending")
	path := filepath.Join(t.TempDir(), "executions.jsonl")
	require.NoError(t, os.WriteFile(path, []byte(`{"id":"c1","at":"2026-09-27T18:00:00Z","task":"t","tool":"x","action":"other","status":"succeeded"}`+"\n"), 0o600))
	_, err := auditHostRun(t, "--executions", path)
	require.NoError(t, err)
	assert.Equal(t, 1, pending(), "the audit left it pending: it appends nothing")
}
