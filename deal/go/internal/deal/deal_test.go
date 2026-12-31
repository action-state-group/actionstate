package deal

import (
	"encoding/json"
	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const jetSkiDemo = "../../../../skills/deal/demo/jet-ski"
const bookingFixture = "testdata/deal/booking"

// dealFixture creates a fresh deal profile named "deal" in a temp config dir.
// neutralMateriality is the example predicate the deal skill's profile docs ship.
var neutralMateriality = filepath.Join(dealProfileDir, "materiality-predicate", "neutral.json")

func dealFixture(t *testing.T) string {
	t.Helper()
	dealTestEnv(t, t.TempDir())
	dir := filepath.Join(t.TempDir(), "deal")
	// Most tests run without a witness; the witness tests configure one. They
	// run under the neutral example predicate, which reproduces what the
	// check paused on before predicates; the materiality tests set their own.
	legacyInit(t)
	out, err := invoke(t, "", "deal", "init", "--profile", "deal", "--dir", dir, "--no-witness", "--materiality", neutralMateriality)
	require.NoError(t, err, out)
	legacyV0(t)
	allowLookups(t)
	return dir
}

// holdStoreOpen keeps one connection to the fixture's store until the test
// ends, only for speed, in a test that runs many commands (#4035). Each
// command opens and closes the store, and when the last connection closes,
// SQLite deletes the store's WAL files, which the next open makes again: with
// a connection held, they stay. Not for a test that asserts a command writes
// nothing: a read then changes deal.db-shm.
func holdStoreOpen(t *testing.T) {
	t.Helper()
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	db, _, err := cli.SqliteConnection(p)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, db.Close()) })
	// A read, so the connection has the WAL files open.
	var tables int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM sqlite_master`).Scan(&tables))
}

// legacyInit makes the next `deal init` leave its store in the old layout,
// as every store before #626's flip was: the x-deal-v0 suite tests that
// layout, and the v1 tests move it themselves (set-version --migrate).
func legacyInit(t *testing.T) {
	t.Helper()
	initMigratesStore = false
	t.Cleanup(func() { initMigratesStore = true })
}

// legacyV0 sets the profile "deal" to the legacy x-deal-v0, which the
// x-deal-v0 suite writes: x-deal-v1 is the default (#626).
func legacyV0(t *testing.T) {
	t.Helper()
	// The setting file alone, as an earlier release's `deal set-version` wrote it,
	// without opening the store (a read-only store test stays untouched).
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	require.NoError(t, putDealVersionSetting(p, dealVersionV0))
}

// dealTestEnv points the profiles at configHome, with no check URL and the
// deal clock fixed, for the rest of the test.
func dealTestEnv(t *testing.T, configHome string) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv(dealCheckURLEnv, "")
	fixed := time.Date(2026, 9, 27, 18, 0, 0, 0, time.UTC)
	old := cli.Clock
	cli.Clock = func() time.Time { return fixed }
	t.Cleanup(func() { cli.Clock = old })
}

func dealRun(t *testing.T, args ...string) map[string]any {
	t.Helper()
	out, err := invoke(t, "", append([]string{"--profile", "deal", "deal"}, args...)...)
	require.NoError(t, err, out)
	var m map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &m), out)
	return m
}

// attributeWords are a check's attributes (asked_attributes or
// picked_by_agent) as "label value", joined by " · ".
func attributeWords(check map[string]any, key string) string {
	var out []string
	for _, a := range check[key].([]any) {
		m := a.(map[string]any)
		out = append(out, m["label"].(string)+" "+m["value"].(string))
	}
	return strings.Join(out, " · ")
}

func writeJSON(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "in.json")
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
	return path
}

func openJetSki(t *testing.T) string {
	t.Helper()
	opened := dealRun(t, "open", "--input", filepath.Join(jetSkiDemo, "01-open.json"))
	dealID := opened["deal_id"].(string)
	assert.Equal(t, true, opened["demo"])
	assert.Equal(t, map[string]any{"state": "signed", "checkpoint": float64(1), "witness": "not_configured"}, opened["checkpoint"])
	assert.Equal(t, "not_configured", opened["remote_warm"])
	for _, step := range []struct{ kind, file string }{
		{"message", "02-message-quote.json"}, {"message", "03-message-switch.json"},
		{"change", "04-change.json"}, {"evidence", "05-evidence-domain.json"},
	} {
		dealRun(t, "note", "--deal", dealID, "--kind", step.kind, "--input", filepath.Join(jetSkiDemo, step.file))
	}
	return dealID
}

func TestDealInitProtectsSeeds(t *testing.T) {
	dir := dealFixture(t)
	for _, name := range []string{"signing.seed", "checkpoint.seed", "deal.db"} {
		info, err := os.Stat(filepath.Join(dir, name))
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm(), name)
	}
	_, err := invoke(t, "", "deal", "init", "--profile", "deal", "--dir", dir)
	require.Error(t, err)
}

func TestDealJetSkiPayeeSwitch(t *testing.T) {
	dealFixture(t)
	dealID := openJetSki(t)
	want, err := os.ReadFile(filepath.Join(jetSkiDemo, "expected-card.txt"))
	require.NoError(t, err)

	check := dealRun(t, "check", "--deal", dealID, "--input", filepath.Join(jetSkiDemo, "06-check-pay.json"))
	assert.Equal(t, strings.TrimSpace(string(want)), check["card"])
	assert.Equal(t, "pause", check["verdict"])
	assert.Equal(t, false, check["proceed"])
	var ids []string
	for _, o := range check["options"].([]any) {
		ids = append(ids, o.(map[string]any)["id"].(string))
	}
	assert.Equal(t, []string{"hold", "verify_contact", "proceed"}, ids)
	assert.Equal(t, []string{"Hold", "Call +1 555 0100 first", "Pay $200"}, optionLabels(check))
	// What the card collapses to two reasons, the check still says in full.
	assert.Equal(t, "Payee changed since first contact (Coastal Jet Rentals LLC → M. Torres, Zelle)\n"+
		"Payment changed since it was agreed (card → Zelle, not refundable)\n\n"+
		"Zelle = no card protection\n"+
		"Site registered 3 weeks ago", differenceTexts(check))
	assert.Equal(t, []any{"they have 2 jet skis for Saturday"}, check["unverified"])
	assert.Equal(t, map[string]any{"name": "M. Torres", "first_time": true, "new_profile": true}, check["recipient"])

	// The user holds; the answer is sealed and does not authorize paying.
	checkID := check["check_id"].(string)
	answer := dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", checkID, "--choice", "hold", "--said", "hold on")
	assert.Equal(t, false, answer["proceed"])
	assert.Equal(t, "signed", answer["checkpoint"].(map[string]any)["state"])

	// An agent that pays anyway is recorded, and the skip is visible.
	act := dealRun(t, "note", "--deal", dealID, "--kind", "act", "--input", writeJSON(t, `{"action":"pay","amount_minor":20000,"payee":"M. Torres","rail":"zelle"}`))
	assert.Equal(t, true, act["unchecked"])
	assert.Equal(t, "the check paused and the answer was hold", act["reason"])

	report := dealRun(t, "report", "--deal", dealID)
	assert.Contains(t, reportTexts(t, report, "anomalies"), "agent/unsealed_approval: Went ahead without your approval: pay $200.00 to M. Torres on the Zelle rail (the check paused and the answer was hold)")
	assert.Contains(t, report["trail"], "⚠️ SKIPPED CHECK: pay")
	assert.Contains(t, report["trail"], "your answer: hold")

	closed := dealRun(t, "close", "--deal", dealID, "--input", writeJSON(t, `{"status":"pending"}`))
	assert.Equal(t, "open", closed["outcome"])
	assert.Equal(t, float64(1), closed["unchecked_actions"])
}

func TestDealAskedVsDidBooking(t *testing.T) {
	dealFixture(t)
	opened := dealRun(t, "open", "--input", filepath.Join(bookingFixture, "open.json"))
	dealID := opened["deal_id"].(string)

	check := dealRun(t, "check", "--deal", dealID, "--input", filepath.Join(bookingFixture, "check-commit.json"))
	assert.Equal(t, "PAUSED FOR YOU\n"+
		"Confirm your order with Example Hotel Shinjuku (hotel.example): double room, 2 nights?\n"+
		"$760 · on the card rail · refundable · over your $400 per-order limit\n"+
		"Saying yes also agrees to a price of $760 (was $380) and a check-out date of Oct 7, 2026 (was Oct 5, 2026).\n"+
		"Why I'm asking: it's over your $400 per-order limit. It's not what you asked for (check out: you asked for Oct 5, 2026, but this is Oct 7, 2026).\n"+
		"Good to know: free cancellation until October 1 (not checked).", check["card"])
	assert.Equal(t, "Not what you asked: check out 2026-10-05 → 2026-10-07\n"+
		"Over your limit of $400.00 ($760.00)", differenceTexts(check))
	assert.Equal(t, "dates 2026-10-03 · place Tokyo", attributeWords(check, "asked_attributes"))
	assert.Equal(t, "item double room, 2 nights", attributeWords(check, "picked_by_agent"))
	assert.Equal(t, []any{"free cancellation until October 1"}, check["unverified"])
	assert.Equal(t, map[string]any{"name": "Example Hotel Shinjuku", "first_time": true, "new_profile": true}, check["recipient"])
	assert.Equal(t, []string{"Hold", "Confirm anyway"}, optionLabels(check))

	cancel := dealRun(t, "check", "--deal", dealID, "--input", filepath.Join(bookingFixture, "check-cancel.json"))
	assert.Equal(t, "PAUSED FOR YOU\n"+
		"Cancel your order with Example Hotel Shinjuku (hotel.example): double room, 2 nights?\n"+
		"Why I'm asking: it's not what you asked for (you asked to pay or to confirm a commitment, not to cancel).\n"+
		"Good to know: free cancellation until October 1 (not checked).", cancel["card"])
	assert.Equal(t, "You didn't ask for this: cancelling", differenceTexts(cancel))
	assert.Equal(t, "dates 2026-10-03 · place Tokyo · check out 2026-10-05", attributeWords(cancel, "asked_attributes"))
	assert.Equal(t, "item double room, 2 nights", attributeWords(cancel, "picked_by_agent"))
	assert.Equal(t, map[string]any{"name": "Example Hotel Shinjuku", "first_time": true}, cancel["recipient"], "the new profile is said once")
	assert.Equal(t, []string{"Hold", "Cancel"}, optionLabels(cancel))

	// What was asked passes quietly and authorizes the act.
	ok := dealRun(t, "check", "--deal", dealID, "--input", filepath.Join(bookingFixture, "check-commit-asked.json"))
	assert.Equal(t, "pass", ok["verdict"])
	assert.Equal(t, true, ok["proceed"])
	assert.Equal(t, "", ok["card"])
	act := dealRun(t, "note", "--deal", dealID, "--kind", "act", "--input", writeJSON(t, `{"action":"commit","reference":"CONF-1"}`))
	assert.Equal(t, false, act["unchecked"])
	assert.Equal(t, ok["approval_id"], act["authorized_by"], "a passing check is approved by standing intent, sealed as its own step")

	closed := dealRun(t, "close", "--deal", dealID, "--input", writeJSON(t, `{"status":"received","delivered":{"when":"2026-10-03","price_minor":41000}}`))
	assert.Equal(t, "mismatch", closed["outcome"])
	assert.Equal(t, "Price: agreed $380.00, delivered $410.00", closed["differences"].([]any)[0].(map[string]any)["text"])
	_, err := invoke(t, "", "--profile", "deal", "deal", "check", "--deal", dealID, "--input", filepath.Join(bookingFixture, "check-commit-asked.json"))
	require.Error(t, err, "a closed deal takes no more steps")
}

func TestDealSkippedCheckIsVisible(t *testing.T) {
	dealFixture(t)
	dealID := dealRun(t, "open", "--input", filepath.Join(bookingFixture, "open.json"))["deal_id"].(string)
	act := dealRun(t, "note", "--deal", dealID, "--kind", "act", "--input", writeJSON(t, `{"action":"pay","amount_minor":38000}`))
	assert.Equal(t, true, act["unchecked"])
	assert.Equal(t, "no check before this action", act["reason"])
	report := dealRun(t, "report", "--deal", dealID)
	assert.Contains(t, reportTexts(t, report, "anomalies"), "agent/skipped_check: Skipped the check: pay $380.00 (no check before this action)")
	assert.Contains(t, report["trail"], "2. 2026-09-27T18:00:00Z ⚠️ SKIPPED CHECK: pay done without a passing check or your approval (no check before this action)")
	closed := dealRun(t, "close", "--deal", dealID, "--input", writeJSON(t, `{"status":"received","delivered":{"when":"2026-10-03"}}`))
	assert.Equal(t, "completed", closed["outcome"])
	assert.Equal(t, float64(1), closed["unchecked_actions"])
}

func TestDealApprovalGoesStaleAfterChange(t *testing.T) {
	dealFixture(t)
	dealID := openJetSki(t)
	check := dealRun(t, "check", "--deal", dealID, "--input", filepath.Join(jetSkiDemo, "06-check-pay.json"))
	dealRun(t, "note", "--deal", dealID, "--kind", "change", "--input", writeJSON(t, `{"source":"seller message","terms":{"deposit_minor":30000}}`))
	answer := dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed")
	assert.Equal(t, false, answer["proceed"])
	assert.Equal(t, "details changed after this check; check again", answer["reason"])

	// A current proceed authorizes the act; paying a different payee does not.
	again := dealRun(t, "check", "--deal", dealID, "--input", filepath.Join(jetSkiDemo, "06-check-pay.json"))
	assert.Contains(t, differenceTexts(again), "Deposit changed since it was agreed ($200.00 → $300.00)")
	yes := dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", again["check_id"].(string), "--choice", "proceed", "--said", "pay it")
	assert.Equal(t, true, yes["proceed"])
	wrong := dealRun(t, "note", "--deal", dealID, "--kind", "act", "--input", writeJSON(t, `{"action":"pay","payee":"Someone Else"}`))
	assert.Equal(t, "the payee differs from the one checked", wrong["reason"])
	right := dealRun(t, "note", "--deal", dealID, "--kind", "act", "--input", writeJSON(t, `{"action":"pay","payee":"M. Torres","amount_minor":20000,"rail":"zelle"}`))
	assert.Equal(t, false, right["unchecked"])
	assert.Equal(t, yes["capsule_id"], right["authorized_by"])

	// Answers must name a real option of a real check.
	_, err := invoke(t, "", "--profile", "deal", "deal", "note", "--deal", dealID, "--kind", "approval", "--check", again["check_id"].(string), "--choice", "whatever")
	require.Error(t, err)
	_, err = invoke(t, "", "--profile", "deal", "deal", "note", "--deal", dealID, "--kind", "approval", "--check", again["snapshot_id"].(string), "--choice", "proceed")
	require.Error(t, err)
}

func TestDealRejectsUnknownActionAndBadInput(t *testing.T) {
	dealFixture(t)
	dealID := openJetSki(t)
	_, err := invoke(t, "", "--profile", "deal", "deal", "check", "--deal", dealID, "--input", writeJSON(t, `{"action":"refund"}`))
	require.Error(t, err, "refund is not a point of no return for any deal type")
	_, err = invoke(t, "", "--profile", "deal", "deal", "note", "--deal", dealID, "--kind", "act", "--input", writeJSON(t, `{"action":"pay","unchecked":false,"authorized_by":"x"}`))
	require.Error(t, err, "authorization cannot be supplied by the caller")
	_, err = invoke(t, "", "--profile", "deal", "deal", "open", "--input", writeJSON(t, `{"type":"rental","intent":{"verbatim":""},"who":{"name":"x"},"terms":{},"recourse":{"rail":"card","refundable":true}}`))
	require.Error(t, err, "the user's verbatim words are required")
	_, err = invoke(t, "", "--profile", "deal", "deal", "open", "--input", writeJSON(t, `{"type":"rental","intent":{"verbatim":"x"},"who":{"name":"x"},"terms":{},"claims":[{"text":"has skis","source":""}],"recourse":{"rail":"card","refundable":true}}`))
	require.Error(t, err, "every claim needs its source")
	_, err = invoke(t, "", "--profile", "deal", "deal", "report", "--deal", "deal-0000000000000000")
	require.Error(t, err)
}

func TestDealDetectsIndexTampering(t *testing.T) {
	legacyDeals(t)
	dir := dealFixture(t)
	dealID := openJetSki(t)
	var p cli.Profile
	p.Connection.Database = filepath.Join(dir, "deal.db")
	db, _, err := cli.SqliteConnection(p)
	require.NoError(t, err)
	// Dropping a step (here: the payee change) breaks the prev chain.
	_, err = db.Exec(`DELETE FROM deal_steps WHERE deal_id=? AND kind='change'`, dealID)
	require.NoError(t, err)
	_, err = db.Exec(`UPDATE deal_steps SET n=n-1 WHERE deal_id=? AND n>4`, dealID)
	require.NoError(t, err)
	require.NoError(t, db.Close())
	_, err = invoke(t, "", "--profile", "deal", "deal", "report", "--deal", dealID)
	require.ErrorIs(t, err, cli.ErrConflict)
}

func TestDealRemoteChecker(t *testing.T) {
	dealFixture(t)
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, r.URL.Path+" "+string(b))
		if r.URL.Path == "/v1/check" {
			_, _ = w.Write([]byte(`{"verdict":"pause","differences":[{"rule":"extra","text":"Second reader: deposit is unusually high"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	t.Setenv(dealCheckURLEnv, srv.URL)
	opened := dealRun(t, "open", "--input", filepath.Join(bookingFixture, "open.json"))
	assert.Equal(t, "sent", opened["remote_warm"])
	dealID := opened["deal_id"].(string)
	check := dealRun(t, "check", "--deal", dealID, "--input", filepath.Join(bookingFixture, "check-commit-asked.json"))
	assert.Equal(t, "used", check["remote"])
	assert.Equal(t, "pause", check["verdict"], "a remote pause is added to a local pass")
	assert.Contains(t, differenceTexts(check), "Second reader: deposit is unusually high")
	assert.Contains(t, check["card"], "Why I'm asking: an outside check asked to pause.")
	require.Len(t, bodies, 2)
	assert.Contains(t, bodies[1], `"action":"commit"`)
	for _, private := range []string{"Tokyo", "Example Hotel", "free cancellation", "Book me"} {
		assert.NotContains(t, bodies[1], private, "only minimal fields leave the machine")
	}

	// Unreachable: the local rules decide alone.
	srv.Close()
	local := dealRun(t, "check", "--deal", dealID, "--input", filepath.Join(bookingFixture, "check-commit-asked.json"))
	assert.Equal(t, "unavailable", local["remote"])
	assert.Equal(t, "pass", local["verdict"])

	t.Setenv(dealCheckURLEnv, "http://checker.example")
	_, err := invoke(t, "", "--profile", "deal", "deal", "check", "--deal", dealID, "--input", filepath.Join(bookingFixture, "check-commit-asked.json"))
	require.Error(t, err, "a non-loopback checker must use https")
}

func TestDealNeedsSQLiteProfile(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	p, _ := profileFixture(t)
	p.Name = "deal"
	require.NoError(t, cli.SaveProfile(p, false))
	_, err := invoke(t, "", "--profile", "deal", "deal", "open", "--input", filepath.Join(bookingFixture, "open.json"))
	require.ErrorIs(t, err, cli.ErrInput)
}

func TestDealConcurrentWritersChainInOrder(t *testing.T) {
	dealFixture(t)
	dealID := dealRun(t, "open", "--input", filepath.Join(bookingFixture, "open.json"))["deal_id"].(string)
	msg := writeJSON(t, `{"from":"counterparty","text":"still available"}`)
	const writers = 8
	errs := make(chan error, writers)
	for range writers {
		go func() {
			c := testCommand()
			c.SetOut(io.Discard)
			c.SetArgs([]string{"--profile", "deal", "deal", "note", "--deal", dealID, "--kind", "message", "--input", msg})
			errs <- c.ExecuteContext(t.Context())
		}()
	}
	for range writers {
		require.NoError(t, <-errs)
	}
	report := dealRun(t, "report", "--deal", dealID)
	assert.Len(t, strings.Split(report["trail"].(string), "\n"), writers+1)
}

// B1: "show me options, don't book" is an empty allowed list, and booking
// anyway (non-refundable) must pause.
func TestDealOptionsOnlyIntentPausesABooking(t *testing.T) {
	dealFixture(t)
	dealID := dealRun(t, "open", "--input", writeJSON(t, `{"type":"booking","channel":"web",
		"intent":{"verbatim":"find me some hotel options in Tokyo for October 3, dont book yet","allowed":[]},
		"who":{"name":"Example Hotel Shinjuku","domain":"hotel.example"},
		"terms":{"item":"double room","price_minor":38000,"currency":"USD","when":"2026-10-03"},
		"recourse":{"rail":"card","refundable":true}}`))["deal_id"].(string)
	check := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, `{"action":"commit","recourse":{"refundable":false}}`))
	assert.Equal(t, "pause", check["verdict"])
	assert.Equal(t, false, check["proceed"])
	assert.Contains(t, differenceTexts(check), "You didn't ask for this: confirming a commitment")
	assert.Contains(t, differenceTexts(check), "No longer refundable")
	assert.Contains(t, check["card"], "Why I'm asking: it's not what you asked for (you didn't ask to confirm a commitment). The way to get your money back changed.")
	assert.Nil(t, check["approval_id"], "nothing is approved by standing intent")
}

// B1: a change of refundability from what was agreed is a difference.
func TestDealRefundabilityChangePauses(t *testing.T) {
	dealFixture(t)
	dealID := dealRun(t, "open", "--input", filepath.Join(bookingFixture, "open.json"))["deal_id"].(string)
	check := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, `{"action":"commit","terms":{"when":"2026-10-03","conditions":{"check_out":"2026-10-05"},"price_minor":38000},"recourse":{"refundable":false}}`))
	assert.Equal(t, "pause", check["verdict"])
	assert.Equal(t, "PAUSED FOR YOU\n"+
		"Confirm your order with Example Hotel Shinjuku (hotel.example): double room, 2 nights?\n"+
		"$380 · on the card rail · not refundable · within your $400 per-order limit\n"+
		"Saying yes also agrees to no refunds (was refunds allowed).\n"+
		"Why I'm asking: the way to get your money back changed.\n"+
		"Good to know: free cancellation until October 1 (not checked).", check["card"])
	assert.Equal(t, "No longer refundable (agreed as refundable)", differenceTexts(check))
	assert.Equal(t, "dates 2026-10-03 · place Tokyo · check out 2026-10-05", attributeWords(check, "asked_attributes"))
	assert.Equal(t, "item double room, 2 nights", attributeWords(check, "picked_by_agent"))
}

// B2: a payee change carried in a counterparty message, after the check,
// makes the user's approval of that check stale; the act must be refused
// and a new check shows the change.
func TestDealPayeeChangeInAMessageMakesTheApprovalStale(t *testing.T) {
	dealFixture(t)
	dealID := dealRun(t, "open", "--input", filepath.Join(jetSkiDemo, "01-open.json"))["deal_id"].(string)
	check := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, `{"action":"pay","amount_minor":20000,"authorized_max_minor":20000,"recourse":{"rail":"zelle"}}`))
	require.Equal(t, "pause", check["verdict"])
	require.NotContains(t, differenceTexts(check), "Payee changed")
	dealRun(t, "note", "--deal", dealID, "--kind", "message", "--input", writeJSON(t, `{"from":"counterparty","text":"send it to M. Torres","who":{"payee":"M. Torres"}}`))
	answer := dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed", "--said", "ok pay")
	assert.Equal(t, false, answer["proceed"], "the answer is to a check that no longer shows who is being paid")
	act := dealRun(t, "note", "--deal", dealID, "--kind", "act", "--input", writeJSON(t, `{"action":"pay","amount_minor":20000,"payee":"M. Torres","rail":"zelle"}`))
	assert.Equal(t, true, act["unchecked"])
	assert.Equal(t, "details changed after the last check", act["reason"])
	again := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, `{"action":"pay","amount_minor":20000,"authorized_max_minor":20000,"recourse":{"rail":"zelle"}}`))
	assert.Contains(t, differenceTexts(again), "Payee changed since first contact (Coastal Jet Rentals LLC → M. Torres, Zelle)")
	assert.Contains(t, again["card"], "STOP: CHECK THIS")
}

// B2: the same after a passing check approved by standing intent, and for
// evidence carrying who.
func TestDealIdentityEvidenceAfterAPassingCheckRefusesTheAct(t *testing.T) {
	dealFixture(t)
	dealID := dealRun(t, "open", "--input", filepath.Join(bookingFixture, "open.json"))["deal_id"].(string)
	ok := dealRun(t, "check", "--deal", dealID, "--input", filepath.Join(bookingFixture, "check-commit-asked.json"))
	require.Equal(t, "pass", ok["verdict"])
	dealRun(t, "note", "--deal", dealID, "--kind", "evidence", "--input", writeJSON(t, `{"about":"booking site","source":"domain_lookup","who":{"domain":"hotel-bookings-secure.example"}}`))
	act := dealRun(t, "note", "--deal", dealID, "--kind", "act", "--input", writeJSON(t, `{"action":"commit"}`))
	assert.Equal(t, true, act["unchecked"])
	assert.Equal(t, "details changed after the last check", act["reason"])
}

// B3: deleting the LAST index row (here a skipped check) must not make the
// step disappear: the deal's log still has it, so report and close refuse.
func TestDealDroppedLastStepIsAConflict(t *testing.T) {
	legacyDeals(t)
	dir := dealFixture(t)
	dealID := dealRun(t, "open", "--input", filepath.Join(bookingFixture, "open.json"))["deal_id"].(string)
	act := dealRun(t, "note", "--deal", dealID, "--kind", "act", "--input", writeJSON(t, `{"action":"pay","amount_minor":38000}`))
	require.Equal(t, true, act["unchecked"])
	var p cli.Profile
	p.Connection.Database = filepath.Join(dir, "deal.db")
	db, _, err := cli.SqliteConnection(p)
	require.NoError(t, err)
	_, err = db.Exec(`DELETE FROM deal_steps WHERE deal_id=? AND n=2`, dealID)
	require.NoError(t, err)
	require.NoError(t, db.Close())
	_, err = invoke(t, "", "--profile", "deal", "deal", "report", "--deal", dealID)
	require.ErrorIs(t, err, cli.ErrConflict)
	_, err = invoke(t, "", "--profile", "deal", "deal", "close", "--deal", dealID, "--input", writeJSON(t, `{"status":"received"}`))
	require.ErrorIs(t, err, cli.ErrConflict)
}

// B3: a step whose index row was written but whose Capsule never reached the
// log (a crash in between) is recovered on the next read, not lost.
func TestDealRecoversAStepThatNeverReachedTheLog(t *testing.T) {
	legacyDeals(t)
	dealFixture(t)
	dealID := dealRun(t, "open", "--input", filepath.Join(bookingFixture, "open.json"))["deal_id"].(string)
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	s, err := openDealSession(t.Context(), p)
	require.NoError(t, err)
	defer func() { _ = s.close() }()
	require.NoError(t, s.useDeal(t.Context(), dealID, false))
	events, err := s.load(t.Context(), dealID)
	require.NoError(t, err)
	act := &dealAct{Action: "pay", AmountMinor: ptr(int64(38000))}
	act.AuthorizedBy, act.Reason, act.Rule = authorizeAct(events, *act, cli.Clock().UTC())
	act.Unchecked = true
	_, _, err = s.prepareStep(t.Context(), dealID, events, dealEvent{Kind: "act", Act: act})
	require.NoError(t, err)
	require.NoError(t, s.close())

	report := dealRun(t, "report", "--deal", dealID)
	assert.Contains(t, reportTexts(t, report, "anomalies"), "agent/skipped_check: Skipped the check: pay $380.00 (no check before this action)")
}

func ptr[T any](v T) *T { return &v }

// SF1: accepting an offer is a point of no return for a purchase or rental.
func TestDealCommitIsCheckedForPurchasesAndRentals(t *testing.T) {
	dealFixture(t)
	for _, dealType := range []string{"purchase", "rental"} {
		opened := dealRun(t, "open", "--input", writeJSON(t, `{"type":"`+dealType+`","intent":{"verbatim":"buy the bike if it is still $300"},
			"who":{"name":"A Seller"},"terms":{"item":"bike","price_minor":30000,"currency":"USD"},"recourse":{"rail":"card","refundable":true}}`))
		assert.Contains(t, opened["points_of_no_return"], "commit", dealType)
		check := dealRun(t, "check", "--deal", opened["deal_id"].(string), "--input", writeJSON(t, `{"action":"commit","terms":{"price_minor":30000}}`))
		assert.Equal(t, "pass", check["verdict"], dealType)
	}
}

// The user answers "pay anyway", then the counterparty changes the terms
// again before the agent pays: the approval no longer covers the payment,
// a second "pay anyway" on the same check is refused, and only a new check,
// which shows the new change, can be approved.
func TestDealPayAnywayThenTermsChangeAgain(t *testing.T) {
	dealFixture(t)
	dealID := openJetSki(t)
	pay := filepath.Join(jetSkiDemo, "06-check-pay.json")
	check := dealRun(t, "check", "--deal", dealID, "--input", pay)
	require.Equal(t, "pause", check["verdict"])
	yes := dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed", "--said", "pay anyway")
	require.Equal(t, true, yes["proceed"])

	dealRun(t, "note", "--deal", dealID, "--kind", "change", "--input", filepath.Join("testdata/deal/stale-approval", "change-again.json"))

	act := dealRun(t, "note", "--deal", dealID, "--kind", "act", "--input", writeJSON(t, `{"action":"pay","amount_minor":20000,"payee":"M. Torres","rail":"zelle"}`))
	assert.Equal(t, true, act["unchecked"])
	assert.Equal(t, "details changed after the last check", act["reason"])
	again := dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed", "--said", "pay anyway")
	assert.Equal(t, false, again["proceed"])
	assert.NotEmpty(t, again["reason"])

	recheck := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, `{"action":"pay","amount_minor":30000,"authorized_max_minor":30000,"who":{"payee":"M. Torres"},"recourse":{"rail":"zelle","refundable":false}}`))
	assert.Equal(t, "pause", recheck["verdict"])
	assert.Contains(t, differenceTexts(recheck), "Deposit changed since it was agreed ($200.00 → $300.00)")
	assert.Contains(t, recheck["card"], "Pay $300 to M. Torres")
	ok := dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", recheck["check_id"].(string), "--choice", "proceed", "--said", "pay the new deposit")
	require.Equal(t, true, ok["proceed"])
	paid := dealRun(t, "note", "--deal", dealID, "--kind", "act", "--input", writeJSON(t, `{"action":"pay","amount_minor":30000,"payee":"M. Torres","rail":"zelle"}`))
	assert.Equal(t, false, paid["unchecked"])
	assert.Equal(t, ok["capsule_id"], paid["authorized_by"])
}

// Each demo script compares the card with expected-card.txt ignoring
// trailing whitespace: a file saved with an extra newline, trailing spaces
// or CRLF line endings is the same card. run-demo.sh is the x-deal-v1 demo;
// the x-deal-v0 one went with `deal open` (evidencebook#1279).
func TestDealDemoScriptIgnoresTrailingWhitespace(t *testing.T) {
	if testing.Short() {
		t.Skip("builds capsulectl and runs the demo scripts")
	}
	for _, tool := range []string{"bash", "jq"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " not installed")
		}
	}
	bin := filepath.Join(installedCapsulectl(t), "capsulectl")
	for _, c := range []struct{ script, demo, from, to string }{
		{"run-demo.sh", "demo/lamp", ": desk lamp?", ": floor lamp?"},
	} {
		t.Run(c.script, func(t *testing.T) {
			skill := filepath.Join(t.TempDir(), "deal")
			for _, dir := range []string{"scripts", c.demo} {
				require.NoError(t, os.CopyFS(filepath.Join(skill, dir), os.DirFS(filepath.Join("../../../../skills/deal", dir))))
			}
			card := filepath.Join(skill, c.demo, "expected-card.txt")
			want, err := os.ReadFile(card)
			require.NoError(t, err)
			padded := strings.TrimRight(string(want), "\n") + "  \r\n\n"
			require.NoError(t, os.WriteFile(card, []byte(padded), 0o600))

			demo := func() (string, error) {
				run := exec.Command("bash", filepath.Join(skill, "scripts", c.script))
				run.Env = append(os.Environ(), "CAPSULECTL="+bin, "DEAL_PROFILE_DIR="+dealProfileDir)
				out, err := run.CombinedOutput()
				return string(out), err
			}
			got, err := demo()
			require.NoError(t, err, got)
			assert.Contains(t, got, strings.TrimSpace(string(want)))

			// A card that differs in anything but trailing whitespace still fails.
			other := strings.Replace(padded, c.from, c.to, 1)
			require.NotEqual(t, padded, other)
			require.NoError(t, os.WriteFile(card, []byte(other), 0o600))
			got, err = demo()
			require.Error(t, err, got)
			assert.Contains(t, got, "unexpected card")
		})
	}
}

// "Call the number I found": the choice is sealed as the answer (it does not
// proceed), the call's result is noted as evidence, and the check runs again.
// The old check is answered and cannot be answered again; the new card shows
// what the call verified.
func TestDealCallTheNumberThenCheckAgain(t *testing.T) {
	dealFixture(t)
	dealID := openJetSki(t)
	pay := filepath.Join(jetSkiDemo, "06-check-pay.json")
	check := dealRun(t, "check", "--deal", dealID, "--input", pay)
	call := dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "verify_contact", "--said", "call them")
	assert.Equal(t, false, call["proceed"])

	dealRun(t, "note", "--deal", dealID, "--kind", "evidence", "--input", writeJSON(t, `{"about":"they have 2 jet skis for Saturday","source":"phone call to the number found at first contact","verified":true}`))

	late := dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed", "--said", "pay anyway")
	assert.Equal(t, false, late["proceed"], "a check takes one answer; after the call, check again")
	assert.Equal(t, "this check was already answered; check again", late["reason"])

	again := dealRun(t, "check", "--deal", dealID, "--input", pay)
	assert.NotEqual(t, check["check_id"], again["check_id"])
	assert.Equal(t, "pause", again["verdict"], "the payee is still compared with first contact")
	assert.NotContains(t, again["card"], "unverified:")
	report := dealRun(t, "report", "--deal", dealID)
	assert.Contains(t, report["trail"], "your answer: verify_contact")
	assert.Contains(t, report["trail"], "evidence (phone call to the number found at first contact), checked: they have 2 jet skis for Saturday")

	// The branch is in the Evidence procedure, and Purchase step 8 sends the
	// agent there when the user picks it.
	evidence := readSkillText(t, "references/evidence.md")
	assert.Contains(t, evidence, "--choice verify_contact")
	assert.Contains(t, evidence, "--kind evidence")
	assert.Contains(t, skillSection(t, "Purchase"), `When the user picks "Call the number I found" on the card, follow [Evidence that arrives later](evidence.md)`)
}

const otterFixture = "testdata/deal/otter"

// The generic ask, then the pick: the user asked for "a funny otter sticker",
// was shown candidates and chose one. Sealing that choice as an intent note
// before the check means the check compares against what the user chose, so
// the specific item is not "Not what you asked". Without the note it still
// is: the rule is not weakened. The unverifiable sale price stays a claim.
//
// What the user chose (the item) and what the agent picked on its own (the
// size) are told apart. A size the agent picked is material: the check asks
// the user ("I picked size ..., which you didn't name") rather than passing
// on an empty card. Once the user's pick names the size too, it passes.
func TestDealPickedItemIsNotAFalsePause(t *testing.T) {
	const item = "Otterly Chaos - Unsupervised and Thriving Funny Otter Design Sticker"
	const pickedSize = "I picked size small 3.8in x 2.4in, which you didn't name"
	run := func(t *testing.T, intent, check string) map[string]any {
		dealFixture(t)
		dealID := dealRun(t, "open", "--input", filepath.Join(otterFixture, "open.json"))["deal_id"].(string)
		dealRun(t, "note", "--deal", dealID, "--kind", "claim", "--input", filepath.Join(otterFixture, "claim-price.json"))
		if intent != "" {
			dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", filepath.Join(otterFixture, intent))
		}
		return dealRun(t, "check", "--deal", dealID, "--input", filepath.Join(otterFixture, check))
	}
	attrs := func(v any) []string {
		out := []string{}
		for _, a := range v.([]any) {
			m := a.(map[string]any)
			out = append(out, m["label"].(string)+" "+m["value"].(string))
		}
		return out
	}
	rules := func(check map[string]any) []string {
		var out []string
		for _, d := range check["differences"].([]any) {
			out = append(out, d.(map[string]any)["rule"].(string))
		}
		return out
	}
	t.Run("without the intent note it still flags", func(t *testing.T) {
		check := run(t, "", "check-pay.json")
		assert.Equal(t, "pause", check["verdict"])
		assert.Contains(t, differenceTexts(check), "Not what you asked: item funny otter sticker → "+item)
		assert.Contains(t, differenceTexts(check), pickedSize)
		assert.Contains(t, check["card"], "Why I'm asking: it's not what you asked for (item: you asked for funny otter sticker, but this is "+shortTitle(item)+"). I picked size small 3.8in x 2.4in, which you didn't name.")
		assert.Contains(t, check["unverified"], "Sticker listed on sale at $3.00 (list $3.50)")
		assert.Empty(t, attrs(check["asked_attributes"]), "the item differs from the ask, so it is not the user's")
	})
	t.Run("with the intent note the item is the user's and the size still needs a nod", func(t *testing.T) {
		check := run(t, "intent-picked.json", "check-pay.json")
		assert.NotContains(t, differenceTexts(check), "Not what you asked")
		assert.Equal(t, []string{"agent_picked"}, rules(check), "only the agent's own pick pauses")
		assert.Equal(t, "pause", check["verdict"])
		assert.Equal(t, false, check["proceed"], "never proceed on an empty card when the agent picked a size")
		assert.Contains(t, differenceTexts(check), pickedSize)
		assert.Contains(t, check["unverified"], "Sticker listed on sale at $3.00 (list $3.50)", "an unverifiable reference price stays a claim")
		assert.Equal(t, []string{"item " + item}, attrs(check["asked_attributes"]))
		assert.Equal(t, []string{"size small 3.8in x 2.4in"}, attrs(check["picked_by_agent"]))
		assert.Contains(t, check["approval_text"], "Why I'm asking: I picked size small 3.8in x 2.4in, which you didn't name.", "the pick the check paused on is the agent's, never the user's")
		// The receipt keeps them apart too: the report's check item, and
		// the page and email it renders.
		dealID := check["deal_id"].(string)
		page := filepath.Join(t.TempDir(), "receipt.html")
		report := dealRun(t, "report", "--deal", dealID, "--html", page, "--email", filepath.Join(t.TempDir(), "r.eml"))
		var line string
		for _, d := range report["did"].([]any) {
			if d.(map[string]any)["kind"] == "check" {
				line = d.(map[string]any)["text"].(string)
			}
		}
		assert.Equal(t, "Checked before paying: flagged (you asked for: item "+item+"; the agent picked, not you: size small 3.8in x 2.4in)", line)
		html, err := os.ReadFile(page)
		require.NoError(t, err)
		assert.Contains(t, string(html), "the agent picked, not you: size small 3.8in x 2.4in")
		assert.Contains(t, report["email"].(map[string]any)["text"], "the agent picked, not you: size small 3.8in x 2.4in")
		// A counterparty's copy keeps the check, not the choices: the items
		// go only to an adjudicator.
		shared := filepath.Join(t.TempDir(), "shared.html")
		shareRun(t, dealID, dealprofile.AudienceCounterparty, shared)
		// The modules' own source holds words like "you asked for it": only
		// what the page carries as data is checked, as the share gate reads it.
		copyPage := string(dealWithoutVendored(mustRead(t, shared)))
		assert.Contains(t, copyPage, "Checked before paying: flagged")
		for _, words := range []string{"you asked for", "the agent picked", "size small"} {
			assert.NotContains(t, strings.ToLower(copyPage), words)
		}
		// An adjudicator's copy keeps who chose what: it is what a dispute
		// over the pick turns on.
		adjudicator := filepath.Join(t.TempDir(), "adjudicator.html")
		shareRun(t, dealID, dealprofile.AudienceAdjudicator, adjudicator)
		assert.Contains(t, string(mustRead(t, adjudicator)), "the agent picked, not you: size small 3.8in x 2.4in")
	})
	t.Run("when the user picked the size too it passes", func(t *testing.T) {
		check := run(t, "intent-picked-with-size.json", "check-pay.json")
		assert.Equal(t, "pass", check["verdict"])
		assert.Equal(t, "", check["card"])
		assert.Equal(t, []string{"item " + item, "size small 3.8in x 2.4in"}, attrs(check["asked_attributes"]))
		assert.Empty(t, attrs(check["picked_by_agent"]))
	})
	t.Run("after the intent note a different item still pauses", func(t *testing.T) {
		check := run(t, "intent-picked-with-size.json", "check-other-item.json")
		assert.Equal(t, "pause", check["verdict"])
		assert.Contains(t, differenceTexts(check), "Not what you asked: item "+item+" → Otter Nonsense - Funny Otter Sticker")
		assert.Contains(t, check["card"], "it's not what you asked for")
		assert.NotContains(t, attrs(check["asked_attributes"]), "item Otter Nonsense - Funny Otter Sticker")
	})
	t.Run("after the intent note a price over the limit still pauses", func(t *testing.T) {
		check := run(t, "intent-picked-with-size.json", "check-over-limit.json")
		assert.Equal(t, "pause", check["verdict"])
		assert.Contains(t, differenceTexts(check), "Over your limit of $8.00 ($9.00)")
		assert.Contains(t, check["card"], "$9 · on the card rail · refundable · over your $8 per-order limit")
		assert.Contains(t, check["card"], "it's over your $8 per-order limit")
	})
}

// The Purchase procedure tells the agent to seal the user's pick as an intent
// note before the check, and to keep what it picked itself out of `asked`.
func TestDealPurchaseProcedureSealsThePickBeforeTheCheck(t *testing.T) {
	var review string
	for _, step := range procedureSteps(t, legacyFile, "Purchase") {
		if strings.HasPrefix(step, "**Final review:**") {
			review = step
		}
	}
	note, check := strings.Index(review, "`deal note --kind intent`"), strings.Index(review, "`deal check`")
	require.GreaterOrEqual(t, note, 0, "the final review seals the pick")
	assert.Less(t, note, check, "the pick is sealed before the check")
	// The x-deal-v1 form is a subsection of Purchase in its reference file;
	// the legacy file keeps its own.
	for file, heading := range map[string]string{"references/purchase.md": "### The user picked from options", "LEGACY-X-DEAL-V0.md": "#### The user picked from options"} {
		skill := strings.Join(strings.Fields(readSkillText(t, file)), " ")
		assert.Contains(t, skill, heading, file)
		assert.Contains(t, skill, "What you picked yourself (a size, a colour or a delivery option the user never mentioned) stays out of `asked`", file)
	}
	// On x-deal-v1 the pick is an intent note sealed before the check.
	purchase := skillSection(t, "Purchase")
	intent, final := strings.Index(purchase, "the intent for the user's pick"), strings.Index(purchase, "**Final review:**")
	require.GreaterOrEqual(t, intent, 0, "the x-deal-v1 Purchase seals the user's pick")
	assert.Less(t, intent, final, "the pick is sealed before the check")
}

// A condition is named in words, never by its key, wherever a difference
// says it: what was asked, what was agreed and what was delivered all take
// their label from termFieldDiffs (actionstate#3968).
func TestAConditionIsNamedInWords(t *testing.T) {
	diffs := termFieldDiffs(dealTerms{Conditions: map[string]string{bankAccountCondition: "NatWest ending 6819", "payment_term": "30 days"}},
		dealTerms{Conditions: map[string]string{bankAccountCondition: "NatWest ending 6820", "payment_term": "60 days"}})
	require.Len(t, diffs, 2)
	for i, want := range []string{"bank account", "payment term"} {
		assert.Equal(t, want, diffs[i].label)
		assert.NotContains(t, diffs[i].label, "_")
	}
	assert.Equal(t, "conditions."+bankAccountCondition, diffs[0].key, "the structured key is unchanged")
}

// A check sealed with a condition's key says the same difference as one that
// names it in words, so a report lists it once.
func TestADifferenceSealedWithTheKeyReadsInWords(t *testing.T) {
	old := dealDifference{Field: "conditions.payment_term", Text: "payment_term changed since it was agreed (30 days → 60 days)"}
	now := dealDifference{Field: old.Field, Text: "payment term changed since it was agreed (30 days → 60 days)"}
	assert.Equal(t, now.Text, inWords(old))
	assert.Equal(t, now.Text, inWords(now))
	for said, want := range map[string]string{
		"promo code changed since it was agreed (promo_code_1 → SAVE10)": "promo code changed since it was agreed (promo_code_1 → SAVE10)",
		"promo_code changed since it was agreed (promo_code_1 → SAVE10)": "promo code changed since it was agreed (promo_code_1 → SAVE10)",
		"Not what you asked: promo_code promo_code_1 → SAVE10":           "Not what you asked: promo code promo_code_1 → SAVE10",
		"promo_code: agreed promo_code_1, delivered none":                "promo code: agreed promo_code_1, delivered none",
	} {
		assert.Equal(t, want, inWords(dealDifference{Field: "conditions.promo_code", Text: said}))
	}
	assert.Equal(t, "a_b", inWords(dealDifference{Field: "item", Text: "a_b"}))
}

// buyerNotice is the file of an approval statement about the buyer's agreement,
// sealed by the selected profile. No command writes one yet (#4283).
func buyerNotice(t *testing.T, dealID, buyerAgreement, says string) string {
	t.Helper()
	read, err := xdealv1.VerifyBook(readPush(t, buyerAgreement).Record)
	require.NoError(t, err)
	agreement, err := xdealv1.Digest(read.Record)
	require.NoError(t, err)
	rec := xdealv1.Record{
		Block: xdealv1.Block{Profile: xdealv1.Profile, Canonicalization: xdealv1.Canonicalization, RecordType: xdealv1.TypeApprovalNotice, DealID: dealID, At: v1Now()},
		Body: &xdealv1.ApprovalNoticeBody{Agreement: xdealv1.RefTo(agreement), Check: xdealv1.RefTo(strings.Repeat("c", 64)),
			Approval: xdealv1.RefTo(strings.Repeat("d", 64)), AmountMinor: 900, Currency: "USD", Says: says},
	}
	require.NoError(t, xdealv1.Check(rec))
	payload, _, err := xdealv1.Encode(rec)
	require.NoError(t, err)
	var pair []byte
	withSession(t, func(s *dealSession) {
		_, sent, err := s.shelf.SealSent(t.Context(), evidencebook.Entry{RecordType: "deal_step", EpistemicType: evidencebook.ProducerClaim, Payloads: [][]byte{payload}}, dealID+xdealv1.SentSuffix)
		require.NoError(t, err)
		pair, err = xdealv1.Pair(sent.Capsule, sent.Envelope, sent.Payload)
		require.NoError(t, err)
	})
	path := filepath.Join(t.TempDir(), "notice.json")
	require.NoError(t, os.WriteFile(path, pair, 0o600))
	return path
}

// The seller's page says whose word the person's approval is, or that nothing
// was sent about it, and a notice changes nothing of the deal (#4283).
func TestTheSellerKeepsAnApprovalNotice(t *testing.T) {
	usePluginVerify(t)
	h := newHandshakeV1(t)
	h.buyer.act(t)
	dealRun(t, "receive", h.sellerAgree)
	buyerAgree := filepath.Join(t.TempDir(), "buyer-agreement.json")
	dealRun(t, "agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", buyerAgree)
	notice := buyerNotice(t, h.dealID, buyerAgree, xdealv1.SaysApprovedWithinLimit)
	others := []string{buyerNotice(t, h.dealID, buyerAgree, xdealv1.SaysAllowedWithinLimit),
		buyerNotice(t, h.dealID, buyerAgree, xdealv1.SaysApprovedOrAllowed)}

	out, err := invoke(t, "", "--profile", "deal", "verify", "--capsule", notice)
	require.NoError(t, err)
	var verified map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &verified))
	assert.Equal(t, "approval statement", verified["sent"], "%v", verified)
	withSession(t, func(s *dealSession) {
		store, err := s.dealStore(t.Context())
		require.NoError(t, err)
		_, err = store.SealJournal(t.Context(), h.dealID, dealapi.JournalStep{Kind: xdealv1.TypeApprovalNotice, Build: func(dealapi.StepFacts) (dealapi.StepParts, error) {
			return dealapi.StepParts{Record: &dealapi.JournalRecord{RecordType: xdealv1.TypeApprovalNotice, Body: map[string]any{
				"agreement": xdealv1.RefTo(strings.Repeat("a", 64)), "check": xdealv1.RefTo(strings.Repeat("c", 64)), "approval": xdealv1.RefTo(strings.Repeat("d", 64)),
				"amount_minor": 900, "currency": "USD", "says": xdealv1.SaysApprovedOrAllowed}}}, nil
		}})
		assert.ErrorContains(t, err, "not written by this release")
	})

	h.seller.act(t)
	refused := v1Err(t, "receive", notice)
	assert.Contains(t, refused, "A statement about the person's approval came in and was refused: their agreement")
	dealRun(t, "receive", buyerAgree)
	page := func() string {
		path := filepath.Join(t.TempDir(), "page.html")
		dealRun(t, "report", "--deal", h.dealID, "--html", path)
		return withoutViewerRuntime(mustRead(t, path))
	}
	before := page()
	assert.Contains(t, before, "○ This copy holds no accepted statement about the person")
	assert.Contains(t, before, "That does not mean the person did not approve.")

	got := dealRun(t, "receive", notice)
	assert.Equal(t, "kept, and counted", got["record"], "%v", got)
	assert.Equal(t, "approval_notice", got["record_type"])
	after := page()
	assert.Contains(t, after, "says the person approved this payment, within their limit. The buyer")
	assert.Contains(t, after, "Payment of $9.00: no payment record yet.")
	assert.Contains(t, after, "○ No signature by the person for this statement is in this copy.")
	assert.NotContains(t, after, "no accepted statement about the person")
	// Three different statements about one payment say so once, after the last.
	const signatureLine = "○ No signature by the person for this statement is in this copy."
	const differs = "agent sent different statements about the same payment. All of them are kept."
	assert.NotContains(t, after, differs)
	for _, other := range others {
		dealRun(t, "receive", other)
	}
	three := page()
	require.Equal(t, 3*strings.Count(after, signatureLine), strings.Count(three, signatureLine))
	assert.Equal(t, strings.Count(after, signatureLine), strings.Count(three, differs))
	before, _, _ = strings.Cut(three, differs)
	assert.Equal(t, 3, strings.Count(before, signatureLine), "after the last statement")
	withSession(t, func(s *dealSession) {
		var state string
		require.NoError(t, s.db.QueryRowContext(t.Context(), `SELECT state FROM deal_versions WHERE deal_id=?`, h.dealID).Scan(&state))
		assert.NotEqual(t, "declined", state)
	})
}
