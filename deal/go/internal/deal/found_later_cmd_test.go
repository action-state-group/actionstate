package deal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// dealRunRaw runs a deal command and returns what it printed.
func dealRunRaw(t *testing.T, args ...string) string {
	t.Helper()
	out, err := invoke(t, "", append([]string{"--profile", "deal", "deal"}, args...)...)
	require.NoError(t, err, out)
	return out
}

func TestFoundLaterCommands(t *testing.T) {
	h, _ := buyerChecked(t, v1LnHash)
	rows := func(lines ...string) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), "executions.jsonl")
		require.NoError(t, os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600))
		return path
	}
	row := func(id, extra string) string {
		return `{"id":"` + id + `","at":"2027-03-01T18:00:00Z","tool":"link","action":"pay","currency":"USD","amount_minor":1100,"amount_kind":"ceiling","observed":"approval","merchant_domain":"foundmarker.example"` + extra + `}`
	}
	run := func(args ...string) (map[string]any, error) {
		t.Helper()
		out, err := invoke(t, "", append([]string{"--profile", "deal", "deal", "found-later"}, args...)...)
		var m map[string]any
		if err == nil {
			require.NoError(t, json.Unmarshal([]byte(out), &m), out)
		} else if out != "" {
			// A refusal that speaks prints its result before its error.
			require.NoError(t, json.NewDecoder(strings.NewReader(out)).Decode(&m), out)
		}
		return m, err
	}
	add := func(file, id string) (map[string]any, error) {
		return run("add", "--executions", file, "--id", id, "--source", "muse_stripe_link", "--from", "2027-03-01T00:00:00Z", "--to", "2027-04-01T00:00:00Z")
	}

	empty, err := run("list")
	require.NoError(t, err)
	assert.Empty(t, empty["found"])
	assert.Empty(t, empty["say"])
	listBefore, err := invoke(t, "", "--profile", "deal", "deal", "list")
	require.NoError(t, err)

	file := rows(row("found-777", `,"status":"succeeded"`))
	first, err := add(file, "found-777")
	require.NoError(t, err)
	assert.Equal(t, false, first["existing"])
	assert.Equal(t, "Approval found later", first["card"].(map[string]any)["title"])
	again, err := add(file, "found-777")
	require.NoError(t, err)
	assert.Equal(t, true, again["existing"])
	assert.Equal(t, first["record_id"], again["record_id"])
	_, err = add(rows(row("found-777", `,"status":"unknown"`)), "found-777")
	require.ErrorContains(t, err, "other content: a known outcome does not go back to not known")
	refused, err := add(rows(strings.Replace(row("found-777", `,"status":"declined"`), "foundmarker.example", "other.example", 1)), "found-777")
	require.ErrorContains(t, err, "the shop differs")
	// The person is told which, in one sentence.
	assert.Equal(t, "I didn't change what is recorded for this purchase, because this row does not give the same shop.", refused["say"])
	// A row that leaves out the currency it had says the same, truly. The
	// printed error and the exit stay.
	bare := strings.Replace(row("found-777", `,"status":"declined"`), `"currency":"USD","amount_minor":1100,"amount_kind":"ceiling",`, "", 1)
	require.NotContains(t, bare, "currency")
	refused, err = add(rows(bare), "found-777")
	require.ErrorIs(t, err, cli.ErrInput)
	require.ErrorContains(t, err, "the currency differs")
	assert.Equal(t, "I didn't change what is recorded for this purchase, because this row does not give the same currency.", refused["say"])
	// An approval seen is not final: the refusal of the payment is recorded
	// beside it, and counts.
	declined, err := add(rows(row("found-777", `,"status":"declined"`)), "found-777")
	require.NoError(t, err)
	assert.Equal(t, false, declined["existing"])
	assert.NotEqual(t, first["record_id"], declined["record_id"])
	assert.Equal(t, "Purchase attempt found later", declined["card"].(map[string]any)["title"])
	updated := declined["card"].(map[string]any)["lines"].([]any)
	assert.Equal(t, "Muse's Stripe Link list says: not paid (declined)", updated[3])
	day := cli.Clock().UTC().Format("Jan 2, 2006")
	assert.Equal(t, "Updated "+day+". First recorded "+day+" as approval seen.", updated[4])
	// An input error, so the reason is printed: a conflict's text is replaced.
	final, err := add(file, "found-777")
	require.ErrorIs(t, err, cli.ErrInput)
	require.ErrorContains(t, err, "it was recorded as declined, which is final")
	assert.Contains(t, final["say"], "already shows a final outcome")

	// buyerChecked's check of the same payment, long before: recorded, and said.
	checked := `{"id":"found-888","at":"2027-03-01T18:00:00Z","tool":"link","action":"pay","status":"failed","observed":"approval","amount_minor":4500,"amount_kind":"ceiling","currency":"USD","merchant_domain":"kettle.example"}`
	noted, err := add(rows(checked), "found-888")
	require.NoError(t, err)
	earlier := noted["record"].(map[string]any)["earlier_check"].(map[string]any)
	assert.Equal(t, h.dealID, earlier["deal_id"])
	lines := noted["card"].(map[string]any)["lines"].([]any)
	assert.Contains(t, lines[0], "An earlier deal check, on ")

	// An update names the earlier check of what it now says: another amount
	// is not what buyerChecked checked.
	unknownRow := strings.Replace(strings.Replace(checked, `"failed"`, `"unknown"`, 1), "found-888", "found-999", 1)
	noted, err = add(rows(unknownRow), "found-999")
	require.NoError(t, err)
	require.NotNil(t, noted["record"].(map[string]any)["earlier_check"])
	paidLess := strings.Replace(strings.Replace(unknownRow, `"unknown"`, `"succeeded"`, 1), "4500", "627", 1)
	noted, err = add(rows(paidLess), "found-999")
	require.NoError(t, err)
	assert.Nil(t, noted["record"].(map[string]any)["earlier_check"])

	_, err = add(rows(`{"id":"s1","at":"2027-03-01T18:00:00Z","tool":"sign","action":"sign","status":"succeeded"}`), "s1")
	require.ErrorContains(t, err, "only a payment")

	listed, err := run("list")
	require.NoError(t, err)
	assert.Equal(t, "1 approval and 2 attempts found later", listed["say"])
	assert.Len(t, listed["found"], 3)
	shown, err := run("show", "--source", "muse_stripe_link", "--id", "found-777")
	require.NoError(t, err)
	assert.Equal(t, declined["record_id"], shown["record_id"])
	assert.Equal(t, first["record_id"], shown["earlier_record_id"])
	assert.Equal(t, first["record_id"], declined["earlier_record_id"])
	assert.NotContains(t, first, "earlier_record_id")
	_, err = run("show", "--source", "goose_activity", "--id", "found-777")
	require.ErrorContains(t, err, "nothing is recorded")

	// The user's own: no deal listing, History, export or node command carries it.
	listAfter, err := invoke(t, "", "--profile", "deal", "deal", "list")
	require.NoError(t, err)
	assert.Equal(t, listBefore, listAfter)
	_, err = invoke(t, "", "--profile", "deal", "deal", "node", "append", "--book", foundLaterLogID, "--type", foundLaterRecordType, "--statement", writeJSON(t, `{}`))
	require.ErrorContains(t, err, "shelf's own logs")
	history := filepath.Join(t.TempDir(), "history.json")
	dealRun(t, "history", "--deal", h.dealID, "--to", "buyer B", "--out", history)
	written, err := os.ReadFile(history)
	require.NoError(t, err)
	report, err := invoke(t, "", "--profile", "deal", "deal", "report", "--deal", h.dealID)
	require.NoError(t, err)
	bundle := filepath.Join(t.TempDir(), "counterparty.json")
	shared := dealRunRaw(t, "report", "--deal", h.dealID, "--share", "counterparty", "--bundle", bundle, "--to", "seller S")
	sent, err := os.ReadFile(bundle)
	require.NoError(t, err)
	auditBundle := filepath.Join(t.TempDir(), "audit.json")
	audit := dealRunRaw(t, "report", "--deal", h.dealID, "--share", "audit", "--bundle", auditBundle, "--to", "auditor A")
	audited, err := os.ReadFile(auditBundle)
	require.NoError(t, err)
	for what, copied := range map[string]string{"history": string(written), "report": report, "counterparty report": shared, "counterparty bundle": string(sent), "audit share": audit, "audit bundle": string(audited)} {
		assert.NotEmpty(t, copied, what)
		assert.NotContains(t, copied, "foundmarker.example", what)
		assert.NotContains(t, copied, "found-777", what)
	}
	// The card a counterparty is given (the History card's shared copy).
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	clockAt(t, cli.Clock().Add(time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	card := filepath.Join(t.TempDir(), "card.json")
	dealRun(t, "standard-history", "card", "--shared", "--out", card)
	carried, err := os.ReadFile(card)
	require.NoError(t, err)
	assert.NotContains(t, string(carried), "foundmarker.example")
	assert.NotContains(t, string(carried), "found-777")

	// The other readers of the shelf still run over a store that holds the log.
	dealRun(t, "doctor")
}

// A run interrupted after the append is completed by the same command; a
// record in the log that is not a found_later one is reported, never skipped.
func TestFoundLaterInterruptedAndForeignRecords(t *testing.T) {
	buyerChecked(t, v1LnHash)
	want := testFoundRecord(foundSourceMuse, "approval", "unknown", "ceiling")
	appendRaw := func(s *dealSession, recordType string, statement any) evidencebook.Record {
		t.Helper()
		book, err := s.shelf.Open(t.Context(), foundLaterLogID)
		require.NoError(t, err)
		raw, err := json.Marshal(statement)
		require.NoError(t, err)
		record, err := book.Append(t.Context(), evidencebook.Entry{RecordType: recordType, EpistemicType: evidencebook.ProducerClaim, Statement: raw})
		require.NoError(t, err)
		return record
	}
	withSession(t, func(s *dealSession) {
		left := appendRaw(s, foundLaterRecordType, want)
		// A reader shows it only once a checkpoint covers it.
		book, err := s.shelf.Open(t.Context(), foundLaterLogID)
		require.NoError(t, err)
		covered, err := book.CheckpointCovers(t.Context(), left.Seq)
		require.NoError(t, err)
		require.False(t, covered)
		shown, err := s.foundRecordsOf(t.Context())
		require.NoError(t, err)
		assert.Len(t, shown, 1)
		covered, err = book.CheckpointCovers(t.Context(), left.Seq)
		require.NoError(t, err)
		require.True(t, covered)
		entry, existing, err := s.sealFoundRecord(t.Context(), want)
		require.NoError(t, err)
		assert.True(t, existing)
		assert.Equal(t, left.RecordID, entry.recordID)

		// A second record that may not follow the first is reported too.
		other := want
		other.MerchantDomain = "other.example"
		appendRaw(s, foundLaterRecordType, other)
		_, err = s.foundRecordsOf(t.Context())
		require.ErrorContains(t, err, "may not follow the one before it: only a new outcome is recorded")
	})
}

// A record of another type in the log is reported, never skipped.
func TestFoundLaterForeignRecord(t *testing.T) {
	buyerChecked(t, v1LnHash)
	withSession(t, func(s *dealSession) {
		book, err := s.shelf.Open(t.Context(), foundLaterLogID)
		require.NoError(t, err)
		_, err = book.Append(t.Context(), evidencebook.Entry{RecordType: "note", EpistemicType: evidencebook.ProducerClaim, Statement: []byte(`{}`)})
		require.NoError(t, err)
		_, err = s.foundRecordsOf(t.Context())
		require.ErrorContains(t, err, "is not a found_later record")
	})
}

func TestFoundLaterShowPage(t *testing.T) {
	buyerChecked(t, v1LnHash)
	dir := t.TempDir()
	run := func(args ...string) (map[string]any, error) {
		t.Helper()
		out, err := invoke(t, "", append([]string{"--profile", "deal", "deal", "found-later"}, args...)...)
		var m map[string]any
		if err == nil {
			require.NoError(t, json.Unmarshal([]byte(out), &m), out)
		}
		return m, err
	}
	add := func(source, row string) {
		t.Helper()
		file := filepath.Join(t.TempDir(), "executions.jsonl")
		require.NoError(t, os.WriteFile(file, []byte(row+"\n"), 0o600))
		var r struct{ ID string }
		require.NoError(t, json.Unmarshal([]byte(row), &r))
		_, err := run("add", "--executions", file, "--id", r.ID, "--source", source, "--from", "2027-03-01T00:00:00Z", "--to", "2027-04-01T00:00:00Z")
		require.NoError(t, err)
	}
	// page shows one record into a new file and checks it against the card.
	page := func(source, id string) (string, map[string]any) {
		t.Helper()
		path := filepath.Join(dir, source+"-"+strconv.Itoa(len(mustReadDir(t, dir)))+".html")
		out, err := run("show", "--source", source, "--id", id, "--html", path)
		require.NoError(t, err)
		assert.Equal(t, path, out["html"])
		words := cli.BuiltinWording()
		assert.Equal(t, map[string]any{"path": path, "media_type": "text/html", "label": words.Line("report.private", nil)}, out["attach"])
		assert.Equal(t, words.Line("report.view_details", nil), out["say"])
		// The voice is what has a host deliver the attachment (SKILL.md).
		assert.Equal(t, cli.VoiceReport, out["voice"])
		raw, err := json.Marshal(out["card"])
		require.NoError(t, err)
		var card foundCard
		require.NoError(t, json.Unmarshal(raw, &card))
		written := string(mustRead(t, path))
		assertFoundPage(t, written, card)
		return path, out
	}

	add(foundSourceMuse, `{"id":"p-1","at":"2027-03-01T18:00:00Z","tool":"link","action":"pay","status":"succeeded","observed":"approval","currency":"USD","amount_minor":1100,"amount_kind":"ceiling","merchant_domain":"stickers.example"}`)
	add(foundSourceGoose, `{"id":"p-2","at":"2027-03-01T19:00:00Z","tool":"link","action":"pay","status":"succeeded"}`)
	first, out := page(foundSourceMuse, "p-1")
	assert.Equal(t, "Approval found later", out["card"].(map[string]any)["title"])
	_, out = page(foundSourceGoose, "p-2")
	assert.Equal(t, "Purchase found later", out["card"].(map[string]any)["title"])

	// Without --html the output is as before.
	plain, err := run("show", "--source", foundSourceMuse, "--id", "p-1")
	require.NoError(t, err)
	for _, member := range []string{"html", "attach", "say"} {
		assert.NotContains(t, plain, member)
	}
	assert.Equal(t, cli.VoiceSilent, plain["voice"])

	// An updated record's page says when it changed.
	add(foundSourceMuse, `{"id":"p-1","at":"2027-03-01T18:00:00Z","tool":"link","action":"pay","status":"declined","observed":"approval","currency":"USD","amount_minor":1100,"amount_kind":"ceiling","merchant_domain":"stickers.example"}`)
	updated, _ := page(foundSourceMuse, "p-1")
	assert.Contains(t, string(mustRead(t, updated)), "First recorded ")

	// Refusals write no file, and an existing file stays as it was.
	before := mustRead(t, first)
	files := mustReadDir(t, dir)
	never := filepath.Join(dir, "never.html")
	for want, args := range map[string][]string{
		"--source and --id are required":  {"--id", "p-1", "--html", never},
		"--source and --id are required ": {"--source", foundSourceMuse, "--html", never},
		"nothing is recorded":             {"--source", foundSourceMuse, "--id", "p-9", "--html", never},
		"nothing is recorded ":            {"--source", foundSourceGoose, "--id", "p-1", "--html", never},
		"needs the name of a new file":    {"--source", foundSourceMuse, "--id", "p-1", "--html", ""},
		"already exists":                  {"--source", foundSourceMuse, "--id", "p-1", "--html", first},
	} {
		_, err := run(append([]string{"show"}, args...)...)
		require.ErrorIs(t, err, cli.ErrInput, want)
		require.ErrorContains(t, err, strings.TrimSpace(want))
	}
	assert.Equal(t, files, mustReadDir(t, dir))
	assert.Equal(t, before, mustRead(t, first))

	// A log with a record that is not one of ours, or a bad one, gives no page.
	for _, bad := range []evidencebook.Entry{
		{RecordType: "note", EpistemicType: evidencebook.ProducerClaim, Statement: []byte(`{}`)},
		{RecordType: foundLaterRecordType, EpistemicType: evidencebook.ProducerClaim, Statement: []byte(`{"schema":"found-later/v0"}`)},
	} {
		t.Run(bad.RecordType, func(t *testing.T) {
			buyerChecked(t, v1LnHash)
			withSession(t, func(s *dealSession) {
				book, err := s.shelf.Open(t.Context(), foundLaterLogID)
				require.NoError(t, err)
				_, err = book.Append(t.Context(), bad)
				require.NoError(t, err)
			})
			_, err := invoke(t, "", "--profile", "deal", "deal", "found-later", "show", "--source", foundSourceMuse, "--id", "p-1", "--html", never)
			require.ErrorIs(t, err, cli.ErrConflict)
			assert.NoFileExists(t, never)
		})
	}
}

func mustReadDir(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	names := []string{}
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}
