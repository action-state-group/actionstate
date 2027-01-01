package deal

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/internal/plugin/recordkey"
	"github.com/action-state-group/actionstate/internal/plugin/testtmp"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// historyDeals are the five deals historyStore makes:
//   - closed: a retail deal paid and closed;
//   - private: a deal whose baseline holds a home address, a card, a code and
//     the shop's contact details, with a counterparty copy and then the
//     user's own copy sealed (each seals its report and cuts a checkpoint);
//   - floor: a seller's deal with a price floor;
//   - opened: a deal only opened;
//   - other: one more retail deal.
type historyDeals struct{ closed, private, floor, opened, other string }

// storeTemplate is a store built once per package run and copied into
// each test that uses it: under the race detector, making the deals and
// writing Histories of them was most of each History test's time. Each test
// gets its own copy, which it may write to or tamper with.
type storeTemplate struct {
	once  sync.Once
	dir   string // config/ (the XDG config home), deal/ (the profile's store) and the build's own files
	ready bool
}

// use builds the template on first use: build runs in the calling test's
// environment and may keep files under the template's directory, then the
// template keeps that environment's config home and deal store. It then
// points the test at its own copy and returns the copy's directory.
func (s *storeTemplate) use(t *testing.T, build func(t *testing.T, dir string)) string {
	t.Helper()
	s.once.Do(func() {
		// The template is built in the default mode whichever test builds
		// it first: a caller under inLogReports would otherwise give every
		// later test deals made as a build before capsule-cli#294 made them
		// (steps after the last checkpoint, no report), which History
		// rightly refuses until they are covered.
		saved := dealReportsOffLog
		dealReportsOffLog = true
		defer func() { dealReportsOffLog = saved }()
		var err error
		s.dir, err = testtmp.MkdirTemp("capsule-history-store-")
		require.NoError(t, err)
		build(t, s.dir)
		p, err := cli.LoadProfile("deal")
		require.NoError(t, err)
		store := filepath.Dir(p.Connection.Database)
		copyTree(t, os.Getenv("XDG_CONFIG_HOME"), filepath.Join(s.dir, "config"))
		copyTree(t, store, filepath.Join(s.dir, "deal"))
		pointProfile(t, filepath.Join(s.dir, "config"), store, filepath.Join(s.dir, "deal"))
		s.ready = true
	})
	require.True(t, s.ready, "the History store failed to build in an earlier test")
	dir := t.TempDir()
	copyTree(t, s.dir, dir)
	pointProfile(t, filepath.Join(dir, "config"), filepath.Join(s.dir, "deal"), filepath.Join(dir, "deal"))
	dealTestEnv(t, filepath.Join(dir, "config"))
	return dir
}

var (
	dealsTemplate, historiesTemplate storeTemplate
	templateDeals                    historyDeals
	templatePickedSummary            map[string]any
)

func historyStore(t *testing.T) historyDeals {
	t.Helper()
	dealsTemplate.use(t, func(t *testing.T, _ string) { templateDeals = makeHistoryDeals(t) })
	return templateDeals
}

// sentTo is who a History sent in these tests is for (deal history --to).
var sentTo = []string{"--to", "buyer B"}

// historyFiles are Histories of historyStore's deals that tests read, edit
// copies of and verify, written in this order on one store, each on its own
// log:
//   - picked: closed, private and floor (pickedSummary is what the command
//     printed);
//   - other: other alone;
//   - closed: closed alone, and closedKeep, the user's own (keep) copy of it.
type historyFiles struct {
	picked, other, closed, closedKeep string
	pickedSummary                     map[string]any
}

// historyStoreWithFiles is historyStore after historyFiles were written to
// it: writeHistory checked, once, that none of them wrote a deal's log.
func historyStoreWithFiles(t *testing.T) (historyDeals, historyFiles) {
	t.Helper()
	dir := historiesTemplate.use(t, func(t *testing.T, dir string) {
		d := historyStore(t)
		for _, h := range []struct {
			name   string
			args   []string
			picked []string
		}{
			{"picked", sentTo, []string{d.closed, d.private, d.floor}},
			{"other", sentTo, []string{d.other}},
			{"closed", sentTo, []string{d.closed}},
			{"closed-keep", []string{"--audience", "keep"}, []string{d.closed}},
		} {
			path, summary := writeHistory(t, d.all(), h.args, h.picked...)
			if h.name == "picked" {
				templatePickedSummary = summary
			}
			copyTree(t, filepath.Dir(path), filepath.Join(dir, "histories", h.name))
		}
	})
	file := func(name string) string { return filepath.Join(dir, "histories", name, "history.json") }
	return templateDeals, historyFiles{
		picked: file("picked"), other: file("other"), closed: file("closed"), closedKeep: file("closed-keep"),
		pickedSummary: maps.Clone(templatePickedSummary),
	}
}

// copyTree copies the directory src to dst, keeping each file's mode.
func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	require.NoError(t, filepath.WalkDir(src, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		if e.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), info.Mode().Perm())
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), raw, info.Mode().Perm())
	}))
}

// pointProfile rewrites the deal profile under configHome to name store
// paths under to instead of from, and checks none under from is left.
func pointProfile(t *testing.T, configHome, from, to string) {
	t.Helper()
	profile := filepath.Join(configHome, "capsule", "profiles", "deal.yaml")
	raw, err := os.ReadFile(profile)
	require.NoError(t, err)
	sep := string(filepath.Separator)
	raw = bytes.ReplaceAll(raw, []byte(from+sep), []byte(to+sep))
	require.NotContains(t, string(raw), from+sep, "the copy's profile names only its own store")
	require.NoError(t, os.WriteFile(profile, raw, 0o600))
}

func makeHistoryDeals(t *testing.T) historyDeals {
	t.Helper()
	dealFixture(t)
	var d historyDeals
	d.closed = retailDeal(t)
	dealRun(t, "close", "--deal", d.closed, "--input", writeJSON(t, `{"status":"received","delivered":{"item":"cat sticker"}}`))
	d.private = openPrivateDeal(t)
	sharedCopy(t, d.private, dealprofile.AudienceCounterparty, "the shop")
	out, err := invoke(t, "", "--profile", "deal", "bundle", "--deal", d.private, "--out", filepath.Join(t.TempDir(), "own.json"))
	require.NoError(t, err, out)
	d.floor = dealRun(t, "open", "--records", "typed", "--input", writeJSON(t, sellerWithFloor))["deal_id"].(string)
	d.opened = dealRun(t, "open", "--input", filepath.Join(retailDemo, "open.json"))["deal_id"].(string)
	d.other = retailDeal(t)
	return d
}

func (d historyDeals) all() []string {
	return []string{d.closed, d.private, d.floor, d.opened, d.other}
}

// dealLogState is everything the store holds for a deal's own logs (its log
// and its disclosures log): every row of every table with a log_id column
// for those logs, and the deal's rows in every table with a deal_id column.
func dealLogState(t *testing.T, dealID string) string {
	t.Helper()
	return dealStoreState(t, dealID, true)
}

// dealStoreState is dealLogState, without the disclosures when not asked for.
func dealStoreState(t *testing.T, dealID string, disclosures bool) string {
	t.Helper()
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	db, err := sql.Open("sqlite", "file:"+p.Connection.Database+"?mode=ro")
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	tables, err := db.Query(`SELECT name FROM sqlite_master WHERE type='table' ORDER BY name`)
	require.NoError(t, err)
	var names []string
	for tables.Next() {
		var n string
		require.NoError(t, tables.Scan(&n))
		names = append(names, n)
	}
	require.NoError(t, tables.Close())
	h := sha256.New()
	rows := 0
	dump := func(table, column string, values ...any) {
		marks := strings.TrimSuffix(strings.Repeat("?,", len(values)), ",")
		r, err := db.Query(fmt.Sprintf(`SELECT * FROM %q WHERE %q IN (%s) ORDER BY rowid`, table, column, marks), values...)
		require.NoError(t, err)
		cols, err := r.Columns()
		require.NoError(t, err)
		for r.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			require.NoError(t, r.Scan(ptrs...))
			_, _ = fmt.Fprintf(h, "%s%v\n", table, vals)
			rows++
		}
		require.NoError(t, r.Close())
	}
	for _, table := range names {
		info, err := db.Query(fmt.Sprintf(`PRAGMA table_info(%q)`, table))
		require.NoError(t, err)
		var hasLog, hasDeal bool
		for info.Next() {
			var cid, notnull, pk int
			var name, typ string
			var dflt any
			require.NoError(t, info.Scan(&cid, &name, &typ, &notnull, &dflt, &pk))
			hasLog = hasLog || name == "log_id"
			hasDeal = hasDeal || name == "deal_id"
		}
		require.NoError(t, info.Close())
		logs := []any{dealLogID(dealID)}
		if disclosures {
			logs = append(logs, dealDisclosureLogID(dealID))
		}
		if hasLog {
			dump(table, "log_id", logs...)
		}
		if hasDeal && (disclosures || table != "deal_disclosures") {
			dump(table, "deal_id", dealID)
		}
	}
	require.NotZero(t, rows, "the deal's logs are in the store")
	return hex.EncodeToString(h.Sum(nil))
}

func logStates(t *testing.T, ids ...string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, id := range ids {
		out[id] = dealLogState(t, id)
	}
	return out
}

// writeHistory runs `deal history` over picked (with args, e.g. --audience),
// checks it changed nothing of any of the deals in all, and returns the
// file's path and the command's output.
func writeHistory(t *testing.T, all []string, args []string, picked ...string) (string, map[string]any) {
	t.Helper()
	states := func() map[string]string {
		out := map[string]string{}
		for _, id := range all {
			out[id] = dealStoreState(t, id, false)
		}
		return out
	}
	before := states()
	path := filepath.Join(t.TempDir(), "history.json")
	cmd := append([]string{"--profile", "deal", "deal", "history", "--out", path}, args...)
	for _, id := range picked {
		cmd = append(cmd, "--deal", id)
	}
	out, err := invoke(t, "", cmd...)
	require.NoError(t, err, out)
	assert.Equal(t, before, states(), "a History adds to no deal's records: no record sealed, no checkpoint cut")
	var summary map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &summary), out)
	return path, summary
}

func readHistory(t *testing.T, path string) map[string]any {
	t.Helper()
	var b map[string]any
	require.NoError(t, json.Unmarshal(mustRead(t, path), &b))
	return b
}

func historyExt(b map[string]any) map[string]any {
	return b["extensions"].(map[string]any)[HistorySelectionExtension].(map[string]any)
}

// rewrite writes b back to a new file.
func rewrite(t *testing.T, b map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(b)
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "edited.json")
	require.NoError(t, os.WriteFile(path, raw, 0o600))
	return path
}

// verifyHistory runs verify --bundle and returns the verdict, the History
// extension's entry and its findings.
func verifyHistory(t *testing.T, path string) (string, map[string]any, []string, error) {
	t.Helper()
	result, err := verifyBundleOutput(t, path)
	for _, raw := range result["extensions"].([]any) {
		e := raw.(map[string]any)
		if e["kind"] == HistorySelectionExtension {
			var findings []string
			for _, f := range e["findings"].([]any) {
				findings = append(findings, f.(string))
			}
			return result["verdict"].(string), e, findings, err
		}
	}
	t.Fatalf("no %s entry in %v", HistorySelectionExtension, result)
	return "", nil, nil, err
}

// Five deals, three picked: the History is the history copy of each (every
// record's payload withheld), every nested deal checked as its own bundle,
// one signer key (that no deal's log was written is checked where the
// History is written, in historyStoreWithFiles); the pick and who it is for
// are sealed on the History's own log; outcome and action class are
// reported as not proven.
func TestDealHistoryVerifiesEachPickedDeal(t *testing.T) {
	d, h := historyStoreWithFiles(t)
	picked := []string{d.closed, d.private, d.floor}
	path := h.picked
	assert.Equal(t, DealAudienceHistory, h.pickedSummary["audience"], "the history copy unless asked otherwise")

	want := append([]string{}, picked...)
	sort.Strings(want)
	verdict, entry, findings, err := verifyHistory(t, path)
	require.NoError(t, err, "VALID exits 0: %v", findings)
	assert.Equal(t, "VALID", verdict, "withheld payloads are not a finding")
	assert.Empty(t, findings)
	assert.Equal(t, DealAudienceHistory, entry["audience"])
	assert.Equal(t, []any{"outcome", "action_class"}, entry["not_proven"])
	assert.Equal(t, "buyer B", entry["recipient"])
	assert.Equal(t, []any{"recipient", "steps_after_checkpoint"}, entry["holder_stated"])
	holder := entry["holder_key"].(string)
	require.Len(t, holder, 64)
	assert.Equal(t, map[string]any{holder: []any{want[0], want[1], want[2]}}, entry["signer_keys"], "every nested record is signed by the selection's key")
	checked := entry["deals"].([]any)
	require.Len(t, checked, 3)
	for i, raw := range checked {
		m := raw.(map[string]any)
		assert.Equal(t, want[i], m["deal_id"])
		assert.Equal(t, "VALID", m["verdict"], "a history copy verifies VALID on its own")
		assert.Equal(t, DealAudienceHistory, m["audience"])
	}

	b := readHistory(t, path)
	assert.Equal(t, "evidence-bundle/v2", b["bundle_kind"])
	ext := historyExt(b)
	nested := ext["deals"].(map[string]any)
	require.Len(t, nested, 3)
	effects := 0
	for _, id := range picked {
		tb := nested[id].(map[string]any)
		cert := tb["completeness_certificate"].(map[string]any)
		assert.Equal(t, dealLogID(id), cert["log_id"], "each nested bundle is its own deal's log")
		assert.False(t, PayloadDisclosed(tb), "no payload of %s is disclosed", id)
		assert.Equal(t, map[string]any{"audience": DealAudienceHistory, "deal_id": id}, tb["extensions"].(map[string]any)[dealprofile.Profile], "no report text")
		for _, raw := range tb["records"].([]any) {
			r := raw.(map[string]any)
			assert.NotEmpty(t, r["timestamp"], "each record still shows its time")
			if e, ok := r["effect"].(map[string]any); ok {
				assert.NotEmpty(t, e["status"])
				effects++
			}
		}
	}
	assert.NotZero(t, effects, "an act's effect status shows")
	// The sealed selection record is disclosed and is what the file carries.
	sealed := b["disclosures"].(map[string]any)[ext["selection_record"].(string)].(map[string]any)["agent_input"].(map[string]any)
	assert.Equal(t, "history_selection", sealed["type"])
	assert.Equal(t, DealAudienceHistory, sealed["audience"])
	assert.Equal(t, "buyer B", sealed["recipient"])
	assert.Equal(t, ext["selection"], sealed["selection"])
	assert.Equal(t, HistoryLogPrefix+sealed["nonce"].(string), b["completeness_certificate"].(map[string]any)["log_id"], "the History's own log")
	assert.Len(t, b["records"], 1, "its selection is the only record on it")
}

// Two Histories share no log: a recipient learns nothing of any other
// History (how many came before, when, under which key).
func TestDealHistoriesShareNoLog(t *testing.T) {
	_, h := historyStoreWithFiles(t)
	logs := map[string]bool{}
	for _, path := range []string{h.picked, h.other, h.closed, h.closedKeep} {
		b := readHistory(t, path)
		log := b["completeness_certificate"].(map[string]any)["log_id"].(string)
		assert.True(t, strings.HasPrefix(log, HistoryLogPrefix), log)
		assert.False(t, logs[log], "log %s carries two Histories", log)
		logs[log] = true
		require.Len(t, b["records"], 1, "no other selection, not even withheld")
		assert.Equal(t, historyExt(b)["selection_record"], b["records"].([]any)[0].(map[string]any)["capsule_id"])
	}
	verdict, _, findings, err := verifyHistory(t, h.other)
	require.NoError(t, err, "%v", findings)
	assert.Equal(t, "VALID", verdict)
}

// sellerToBuyerA is a seller's deal with one buyer, A, whose name, contact,
// address, the item and its price are all in the deal's opening.
const sellerToBuyerA = `{"type": "purchase", "channel": "web",
 "intent": {"verbatim": "Sell my vintage road bike to Avery for 1450", "party_role": "seller",
            "asked": {"item": "vintage road bike", "quantity": 1}, "allowed": ["commit"]},
 "who": {"name": "Avery Quinlan", "domain": "quinlan.example", "email": "avery@quinlan.example", "phone": "+1 555 014 2233"},
 "terms": {"item": "vintage road bike", "quantity": 1, "price_minor": 145000, "currency": "USD", "place": "12 Juniper Court, Lakeview"},
 "recourse": {"rail": "card", "rail_by": "person", "refundable": false}}`

// Two unrelated buyers: a History the seller sends to buyer B carries none
// of buyer A's name, contact, address, item, price or message text, nor any
// private value of the user's other picked deals; the user's own (keep)
// History of the same deals does (the control).
func TestDealHistoryForAnotherBuyerCarriesNothingOfTheFirst(t *testing.T) {
	raceSkip(t)
	d := historyStore(t)
	sale := dealRun(t, "open", "--records", "typed", "--input", writeJSON(t, sellerToBuyerA))["deal_id"].(string)
	dealRun(t, "note", "--deal", sale, "--kind", "message", "--input", writeJSON(t,
		`{"from":"counterparty","channel":"web","text":"Avery here: please hold the vintage road bike, I will collect it at 12 Juniper Court"}`))
	dealRun(t, "check", "--deal", sale, "--input", writeJSON(t, `{"action":"commit","terms":{"item":"vintage road bike","price_minor":145000}}`))
	for _, id := range []string{sale, d.floor, d.closed} {
		// The user's own copy of each, so every step is under a checkpoint
		// and the keep control can name a current report.
		out, err := invoke(t, "", "--profile", "deal", "bundle", "--deal", id, "--out", filepath.Join(t.TempDir(), "own.json"))
		require.NoError(t, err, out)
	}
	all := append(d.all(), sale)
	picked := []string{sale, d.private, d.floor, d.closed}
	buyerA := append([]string{"Avery", "Quinlan", "quinlan.example", "555 014 2233", "Juniper", "vintage road bike", "145000", "please hold"}, writtenAmounts(1450)...)
	private := append([]string{homeAddress, "Larkspur", cardNumber, verifyCode, shopEmail, shopPhone, "Buy the sticker",
		"example bicycle", "190000", "170000", "min_total_minor", "bounds_openings", "cat sticker"}, writtenAmounts(1700)...)

	path, _ := writeHistory(t, all, sentTo, picked...)
	raw := string(mustRead(t, path))
	texts := historyTexts(t, []byte(raw))
	for _, v := range append(buyerA, private...) {
		assertNoneSays(t, texts, v, "the History sent to buyer B, whole file")
	}
	verdict, _, findings, err := verifyHistory(t, path)
	require.NoError(t, err, "%v", findings)
	assert.Equal(t, "VALID", verdict)

	keepPath, summary := writeHistory(t, all, []string{"--audience", "keep"}, picked...)
	assert.Equal(t, dealprofile.AudienceKeep, summary["audience"])
	keep := string(mustRead(t, keepPath))
	for _, v := range []string{"Avery", "vintage road bike", "145000", "Juniper", "Larkspur Lane", "min_total_minor"} {
		assert.Contains(t, keep, v, "the keep control carries it")
	}
	for _, v := range buyerA {
		t.Logf("keep control: %q x%d", v, strings.Count(keep, v))
	}
	verdict, entry, findings, err := verifyHistory(t, keepPath)
	require.NoError(t, err, "%v", findings)
	assert.Equal(t, "VALID", verdict)
	assert.Equal(t, dealprofile.AudienceKeep, entry["audience"], "verify says the file is the keep copy")
	assert.NotContains(t, entry, "not_proven", "a keep copy discloses every payload")
}

// historyTexts is everything a History file says that a reader could take a
// value from, so a check that a value is absent reads all of it except the
// bundle's own cryptographic fields, outside every disclosed payload (an
// entry of a disclosures map, or a deal report extension, read whole,
// whatever its field names): a 64-hex
// digest under a field that holds one (historyDigestFields), a digest map key
// under memberships or disclosures, and the nonce in the History's own
// log_id (its checkpoint's). A
// record's hex signature envelope is read decoded to its bytes; any other hex
// string is read as written and decoded, and a COSE statement decoded only (its
// base64 text is not a value: a digest inside it spells a digit run by chance); numbers as
// written. The file is read as JSON, field by field: a random digest no longer
// matches a short digit string by chance (capsule-cli#403's run found a
// six-digit amount that way), and no value outside those fields is skipped.
func historyTexts(t *testing.T, raw []byte) []string {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var doc any
	require.NoError(t, dec.Decode(&doc))
	digest := regexp.MustCompile(`^[0-9a-f]{64}$`)
	hexBytes := regexp.MustCompile(`^(?:[0-9a-f]{2})+$`)
	// ownLog is the History's own log id, the one log_id whose digest is
	// skipped: any other log_id (a cadence log a profile configures) is read.
	ownLog := ""
	if top, ok := doc.(map[string]any); ok {
		if cp, ok := top["checkpoint"].(map[string]any); ok {
			ownLog, _ = cp["log_id"].(string)
		}
	}
	var out []string
	// readString reads one key or value; inPayload is anywhere inside a
	// disclosed payload (an entry of a disclosures map), where a field name
	// is the producer's or the user's and nothing is skipped.
	readString := func(key, v string, inPayload bool) {
		switch {
		case inPayload:
			out = append(out, v)
			if len(v) >= 16 && hexBytes.MatchString(v) {
				b, err := hex.DecodeString(v)
				require.NoError(t, err)
				out = append(out, string(b))
			}
		case historyDigestFields[key] && digest.MatchString(v):
			// a digest: no value to read
		case key == "log_id" && v == ownLog && historyLogIDOfDigest.MatchString(v):
			out = append(out, v[:strings.IndexByte(v, '/')])
		case len(v) >= 16 && hexBytes.MatchString(v):
			b, err := hex.DecodeString(v)
			require.NoError(t, err)
			if key != "signature" {
				// a signature's hex is random, like a digest's
				out = append(out, v)
			}
			out = append(out, string(b))
		case key == "cose" || key == "statement":
			// the statement's bytes, not its base64 text: the text of a
			// digest inside it can hold a digit run by chance
			out = append(out, string(base64Bytes(t, v)))
		default:
			out = append(out, v)
		}
	}
	var walk func(key string, v any, inPayload bool)
	walk = func(key string, v any, inPayload bool) {
		switch v := v.(type) {
		case map[string]any:
			for k, e := range v {
				if inPayload || !(digest.MatchString(k) && (key == "memberships" || key == "disclosures")) {
					readString("", k, inPayload)
				}
				walk(k, e, inPayload || key == "disclosures" || historyPayloadExtensions[k])
			}
		case []any:
			for _, e := range v {
				walk(key, e, inPayload)
			}
		case string:
			readString(key, v, inPayload)
		case json.Number:
			out = append(out, v.String())
		default:
			out = append(out, fmt.Sprint(v))
		}
	}
	walk("", doc, false)
	return out
}

// historyPayloadExtensions are the extensions a History carries disclosed
// content in, read whole like a disclosures entry: a deal's report, inline
// (x-deal-v0) or standalone (x-deal-report/v0).
var historyPayloadExtensions = map[string]bool{"x-deal-v0": true, "x-deal-report/v0": true}

// historyLogIDOfDigest is the log id of a History selection: its own log's
// kind and the History's random 64-hex nonce.
var historyLogIDOfDigest = regexp.MustCompile(`^deal-history/[0-9a-f]{64}$`)

// historyDigestFields are the fields of a History file that hold a sha256
// digest, a capsule or key id, or a salted commitment: 64 hex digits that
// carry no readable value.
var historyDigestFields = map[string]bool{
	"agent_input_digest": true, "amount": true, "body_digests": true, "bundle_digest": true,
	"capsule_id": true, "currency": true, "deal_local": true, "key_id": true, "nonce": true,
	"parent_capsule_id": true, "payload_commitments": true, "peaks_left": true, "peaks_right": true,
	"prev_root": true, "range_root": true, "root": true, "selection_record": true, "target": true,
	"witness": true,
}

// base64Bytes decodes a COSE statement, written in base64url or standard
// base64, padded or not.
func base64Bytes(t *testing.T, v string) []byte {
	t.Helper()
	for _, enc := range []*base64.Encoding{base64.RawURLEncoding, base64.RawStdEncoding} {
		if b, err := enc.DecodeString(strings.TrimRight(v, "=")); err == nil {
			return b
		}
	}
	require.Failf(t, "not base64", "%.40s", v)
	return nil
}

// assertNoneSays fails when any text names v.
func assertNoneSays(t *testing.T, texts []string, v, msg string) {
	t.Helper()
	for _, s := range texts {
		if strings.Contains(s, v) {
			assert.Failf(t, msg, "%q is in %q", v, s)
			return
		}
	}
}

// Only a digest field, a digest key under memberships or disclosures, and
// the History log's nonce are skipped: a value next to hex, in long plain
// text, digest-shaped in any other field or key, encoded in hex or a COSE
// statement, or a long number, is still read.
func TestHistoryTextsSkipOnlyDigests(t *testing.T) {
	enc := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
	doc := `{"a":"abcdef170000abcdef","b":"Avery` + strings.Repeat("x", 40) + `","c":"170000170000170000",` +
		`"d":"` + hex.EncodeToString([]byte("private amount 170000 belongs to Avery")) + `",` +
		`"cose":"` + enc("private amount 170000 belongs to Avery") + `",` +
		`"price_minor":170000,"checkpoint":{"log_id":"deal-history/` + strings.Repeat("170000", 10) + `abcd"},` +
		`"capsule_id":"` + strings.Repeat("170000", 10) + `abcd","memberships":{"` + strings.Repeat("170000", 10) + `abcd":1}}`
	texts := historyTexts(t, []byte(doc))
	n := 0
	for _, s := range texts {
		n += strings.Count(s, "170000")
	}
	// a: 1, c: 3, d: 1, cose: 1, price_minor: 1; the capsule_id, the
	// History's log_id nonce and the memberships key: 0.
	assert.Equal(t, 7, n)
	// A COSE statement is read decoded, not as base64 text: bytes whose text
	// holds "190000" by chance say nothing, and an amount inside one is still read.
	chance := "190000AAAA"
	require.Contains(t, chance, "190000")
	for _, s := range historyTexts(t, []byte(`{"cose":"`+chance+`","statement":"`+chance+`"}`)) {
		assert.NotContains(t, s, "190000")
	}
	inCose := historyTexts(t, []byte(`{"cose":"`+enc("amount 190000 here")+`"}`))
	assert.Contains(t, strings.Join(inCose, "|"), "190000")
	// Digest-shaped values outside a digest field, a digest key outside the
	// maps that use them, and a big number are read too.
	padded := hex.EncodeToString(append([]byte("Avery 170000"), make([]byte, 20)...))
	more := historyTexts(t, []byte(`{"recipient":"170000`+strings.Repeat("a", 58)+`","text":"`+padded+`",`+
		`"selection":{"`+padded+`":1},"price_minor":170000170000170000,"log_id":"deal/170000`+strings.Repeat("a", 58)+`"}`))
	hits := 0
	for _, s := range more {
		if strings.Contains(s, "170000") {
			hits++
		}
	}
	// recipient, text (decoded), the selection key (decoded), price_minor,
	// log_id
	assert.Equal(t, 5, hits, "%q", more)
	// Inside a disclosed payload a reserved name is the user's: nothing is
	// skipped there, while the same names outside one still are.
	val := "170000" + strings.Repeat("a", 58)
	inside := historyTexts(t, []byte(`{"disclosures":{"`+strings.Repeat("ab", 32)+`":{"agent_input":{"terms":{"conditions":{`+
		`"amount":"`+val+`","capsule_id":"`+val+`","log_id":"deal-history/`+val+`","signature":"`+hex.EncodeToString([]byte("Avery 170000"))+`",`+
		`"memberships":{"`+val+`":1}}}}}},"capsule_id":"`+val+`","memberships":{"`+val+`":1}}`))
	got := 0
	for _, s := range inside {
		got += strings.Count(s, "170000")
	}
	// amount, capsule_id, log_id, the signature (raw hex has none; decoded:
	// 1) and the memberships key inside the payload; none outside it.
	assert.Equal(t, 5, got, "%q", inside)
	// A log_id other than the History's own checkpoint's is read, even in the
	// History log's shape (a cadence log a profile configures).
	own := "deal-history/" + strings.Repeat("ab", 32)
	logs := historyTexts(t, []byte(`{"checkpoint":{"log_id":"`+own+`"},"deals":{"x":{"extensions":{"x-cadence-witness/v0":`+
		`{"cadence":{"log_id":"deal-history/`+val+`"}}}}},"completeness_certificate":{"log_id":"`+own+`"}}`))
	hit := 0
	for _, s := range logs {
		hit += strings.Count(s, "170000")
	}
	assert.Equal(t, 1, hit, "%q", logs)
	assert.NotContains(t, logs, own, "the History's own log id is read as its kind only")
	// So is a deal report, inline or standalone.
	for _, ext := range []string{"x-deal-v0", "x-deal-report/v0"} {
		report := historyTexts(t, []byte(`{"extensions":{"`+ext+`":{"agent_input":{"report":{"money":{"currency":"`+val+`"}}}}},`+
			`"capsule_id":"`+val+`"}`))
		n := 0
		for _, s := range report {
			n += strings.Count(s, "170000")
		}
		assert.Equal(t, 1, n, "%s: the report's currency, not the record's capsule_id", ext)
	}
	sig := historyTexts(t, []byte(`{"signature":"`+hex.EncodeToString([]byte("Avery 170000"))+`"}`))
	assert.Contains(t, sig, "Avery 170000", "a signature envelope is read decoded")
	found := 0
	for _, s := range texts {
		if strings.Contains(s, "Avery") {
			found++
		}
	}
	assert.Equal(t, 3, found, "b, d and cose")
}

// A step sealed after the deal's latest checkpoint is not in the copy (no
// checkpoint is cut on the deal for it); the output counts it, and so does
// the deal's sealed selection entry, which verify reports (the holder's own
// word: holder_stated).
func TestDealHistoryStopsAtTheLatestCheckpoint(t *testing.T) {
	inLogReports(t)
	d := historyStore(t)
	dealRun(t, "check", "--deal", d.opened, "--input", filepath.Join(retailDemo, "check-pay.json"))
	state := dealRun(t, "checkpoint", "status", "--deal", d.opened)
	path, summary := writeHistory(t, d.all(), sentTo, d.opened)
	line := summary["deals"].([]any)[0].(map[string]any)
	later := state["log_entries"].(float64) - 1
	require.Positive(t, later)
	assert.Equal(t, float64(1), state["checkpoint"].(map[string]any)["entries"])
	assert.Equal(t, float64(1), line["steps_shown"], "the steps the checkpoint covers")
	assert.Equal(t, later, line["steps_after_checkpoint"], "every later step, not shown")
	b := readHistory(t, path)
	sealed := b["disclosures"].(map[string]any)[historyExt(b)["selection_record"].(string)].(map[string]any)["agent_input"].(map[string]any)
	assert.Equal(t, later, sealed["selection"].([]any)[0].(map[string]any)["steps_after_checkpoint"], "sealed in the selection, not only printed")
	verdict, entry, findings, err := verifyHistory(t, path)
	require.NoError(t, err, "%v", findings)
	assert.Equal(t, "VALID", verdict)
	assert.Equal(t, later, entry["deals"].([]any)[0].(map[string]any)["steps_after_checkpoint"])
	assert.Contains(t, entry["holder_stated"], "steps_after_checkpoint")
}

// One record edited inside one nested deal: INVALID, naming that deal and no
// other.
func TestDealHistoryTamperedRecordNamesItsDeal(t *testing.T) {
	d, h := historyStoreWithFiles(t)
	b := readHistory(t, h.picked)
	tb := historyExt(b)["deals"].(map[string]any)[d.closed].(map[string]any)
	tb["records"].([]any)[0].(map[string]any)["timestamp"] = "2020-01-01T00:00:00Z"

	verdict, entry, findings, err := verifyHistory(t, rewrite(t, b))
	require.ErrorIs(t, err, cli.ErrBundleInvalid)
	assert.Equal(t, "INVALID", verdict)
	assert.ElementsMatch(t, []string{"deal_bundle_not_the_selected_one:" + d.closed, "deal_invalid:" + d.closed}, findings)
	for _, raw := range entry["deals"].([]any) {
		m := raw.(map[string]any)
		if m["deal_id"] == d.closed {
			assert.Equal(t, "INVALID", m["verdict"])
		} else {
			assert.Equal(t, "VALID", m["verdict"])
		}
	}
}

// A deal nobody picked cannot be added: not beside the picked ones, not as
// a record inside a picked deal's bundle, not under a picked deal's name; a
// picked deal cannot be dropped; and neither the carried nor the sealed
// selection can be edited to take one in.
func TestDealHistoryRefusesAnUnpickedDeal(t *testing.T) {
	d, h := historyStoreWithFiles(t)
	path := h.picked
	unpicked := historyExt(readHistory(t, h.other))["deals"].(map[string]any)[d.other].(map[string]any)

	t.Run("beside the picked deals", func(t *testing.T) {
		raceSampleKey(t, t.Name())
		b := readHistory(t, path)
		historyExt(b)["deals"].(map[string]any)[d.other] = unpicked
		_, _, findings, err := verifyHistory(t, rewrite(t, b))
		require.ErrorIs(t, err, cli.ErrBundleInvalid)
		assert.Equal(t, []string{"deal_not_in_selection:" + d.other}, findings)
	})
	t.Run("a record inside a picked deal", func(t *testing.T) {
		raceSampleKey(t, t.Name())
		b := readHistory(t, path)
		tb := historyExt(b)["deals"].(map[string]any)[d.closed].(map[string]any)
		tb["records"] = append(tb["records"].([]any), unpicked["records"].([]any)[0])
		_, _, findings, err := verifyHistory(t, rewrite(t, b))
		require.ErrorIs(t, err, cli.ErrBundleInvalid)
		assert.ElementsMatch(t, []string{"deal_bundle_not_the_selected_one:" + d.closed, "deal_invalid:" + d.closed}, findings)
	})
	t.Run("under a picked deal's name", func(t *testing.T) {
		raceSampleKey(t, t.Name())
		b := readHistory(t, path)
		historyExt(b)["deals"].(map[string]any)[d.closed] = unpicked
		_, _, findings, err := verifyHistory(t, rewrite(t, b))
		require.ErrorIs(t, err, cli.ErrBundleInvalid)
		assert.ElementsMatch(t, []string{"deal_bundle_not_the_selected_one:" + d.closed, "deal_not_of_its_log:" + d.closed}, findings)
	})
	t.Run("a picked deal dropped", func(t *testing.T) {
		raceSampleKey(t, t.Name())
		b := readHistory(t, path)
		delete(historyExt(b)["deals"].(map[string]any), d.floor)
		_, _, findings, err := verifyHistory(t, rewrite(t, b))
		require.ErrorIs(t, err, cli.ErrBundleInvalid)
		assert.Equal(t, []string{"deal_missing:" + d.floor}, findings)
	})
	t.Run("the carried selection edited", func(t *testing.T) {
		raceSampleKey(t, t.Name())
		b := readHistory(t, path)
		ext := historyExt(b)
		ext["selection"] = append(ext["selection"].([]any), map[string]any{"deal_id": d.other, "bundle_digest": JCSDigest(unpicked), "steps_after_checkpoint": 0})
		ext["deals"].(map[string]any)[d.other] = unpicked
		_, _, findings, err := verifyHistory(t, rewrite(t, b))
		require.ErrorIs(t, err, cli.ErrBundleInvalid)
		assert.Equal(t, []string{"selection_not_sealed", "deal_not_in_selection:" + d.other}, findings)
	})
	t.Run("the sealed selection edited", func(t *testing.T) {
		raceSampleKey(t, t.Name())
		b := readHistory(t, path)
		ext := historyExt(b)
		sealed := b["disclosures"].(map[string]any)[ext["selection_record"].(string)].(map[string]any)["agent_input"].(map[string]any)
		sealed["selection"] = append(sealed["selection"].([]any), map[string]any{"deal_id": d.other, "bundle_digest": JCSDigest(unpicked), "steps_after_checkpoint": 0})
		ext["selection"] = sealed["selection"]
		ext["deals"].(map[string]any)[d.other] = unpicked
		verdict, _, findings, err := verifyHistory(t, rewrite(t, b))
		require.ErrorIs(t, err, cli.ErrBundleInvalid)
		assert.Equal(t, "INVALID", verdict)
		assert.Equal(t, []string{"selection_record_unverified"}, findings)
	})
}

// The owner's copy of a deal swapped into a History sent to someone is named.
func TestDealHistoryNamesACopyForAnotherAudience(t *testing.T) {
	d, h := historyStoreWithFiles(t)
	keep := historyExt(readHistory(t, h.closedKeep))["deals"].(map[string]any)[d.closed]
	b := readHistory(t, h.closed)
	historyExt(b)["deals"].(map[string]any)[d.closed] = keep
	_, entry, findings, err := verifyHistory(t, rewrite(t, b))
	require.ErrorIs(t, err, cli.ErrBundleInvalid)
	assert.ElementsMatch(t, []string{"deal_bundle_not_the_selected_one:" + d.closed, "deal_audience_not_selected:" + d.closed, "deal_payload_disclosed:" + d.closed}, findings)
	assert.Equal(t, dealprofile.AudienceKeep, entry["deals"].([]any)[0].(map[string]any)["audience"])
}

// rotateSigningKey gives the deal profile a new producer key, trusting both.
func rotateSigningKey(t *testing.T) string {
	t.Helper()
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	seed := make([]byte, ed25519.SeedSize)
	_, err = rand.Read(seed)
	require.NoError(t, err)
	public := hex.EncodeToString(ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey))
	p.Signing = cli.Secret{Value: hex.EncodeToString(seed)}
	p.TrustedKeys = append(p.TrustedKeys, public)
	require.NoError(t, cli.SaveProfile(p, true))
	return public
}

// Deals signed by two keys in one History FAIL, naming each key's deals:
// one person whose key changed between deals included (a known limit).
func TestDealHistoryFailsDealsSignedByTwoKeys(t *testing.T) {
	d := historyStore(t)
	newKey := rotateSigningKey(t)
	after := retailDeal(t)
	path, _ := writeHistory(t, append(d.all(), after), sentTo, d.closed, after)
	verdict, entry, findings, err := verifyHistory(t, path)
	require.ErrorIs(t, err, cli.ErrBundleInvalid)
	assert.Equal(t, "INVALID", verdict)
	assert.Equal(t, newKey, entry["holder_key"], "the selection is signed by the key in use now")
	signers := entry["signer_keys"].(map[string]any)
	require.Len(t, signers, 2, "both keys named")
	assert.Equal(t, []any{after}, signers[newKey])
	for key, ids := range signers {
		if key != newKey {
			assert.Equal(t, []any{d.closed}, ids)
		}
	}
	assert.ElementsMatch(t, []string{"deal_signed_by_other_key:" + d.closed, "deal_signers_differ"}, findings)
}

// A keep History of a deal whose newest report of the user's own does not
// cover every step is refused: its copy would have to name a report written
// before its later steps. A history copy carries no report, so it is not.
func TestDealHistoryRefusesAStaleOwnReport(t *testing.T) {
	inLogReports(t)
	raceSkip(t)
	d := historyStore(t)
	dealRun(t, "note", "--deal", d.private, "--kind", "message", "--input", writeJSON(t, `{"from":"counterparty","channel":"web","text":"shipped"}`))
	sharedCopy(t, d.private, dealprofile.AudienceCounterparty, "the shop")
	before := logStates(t, d.all()...)
	out, err := invoke(t, "", "--profile", "deal", "deal", "history", "--out", filepath.Join(t.TempDir(), "h.json"), "--deal", d.private, "--audience", "keep")
	require.Error(t, err)
	assert.Contains(t, out+err.Error(), "has a sealed report but none of your own that covers its later steps")
	assert.Equal(t, before, logStates(t, d.all()...))
	path, _ := writeHistory(t, d.all(), sentTo, d.private)
	verdict, _, findings, err := verifyHistory(t, path)
	require.NoError(t, err, "%v", findings)
	assert.Equal(t, "VALID", verdict)
}

// The builder takes only deals from `deal list`, each once, and only the
// history copy, for whom --to names (or keep, the user's own, for no one):
// a copy for someone in the deal is refused; a sale is not a deal.
func TestDealHistoryRefusesWhatIsNotAPickedDeal(t *testing.T) {
	d := historyStore(t)
	sale, _ := newSale(t)
	for name, c := range map[string]struct {
		args []string
		want string
	}{
		"unknown":        {[]string{"--to", "B", "--deal", "deal-0000000000000000"}, "unknown deal: deal-0000000000000000"},
		"twice":          {[]string{"--to", "B", "--deal", d.closed, "--deal", d.closed}, "is picked twice"},
		"a sale":         {[]string{"--to", "B", "--deal", sale}, "is a sale, not a deal: pick its buyers' threads"},
		"none":           {[]string{"--to", "B"}, "--deal (one per picked deal"},
		"not a deal":     {[]string{"--to", "B", "--deal", "not-a-deal"}, "must be a deal id"},
		"counterparty":   {[]string{"--to", "B", "--deal", d.closed, "--audience", "counterparty"}, "a History may be sent to anyone"},
		"adjudicator":    {[]string{"--to", "B", "--deal", d.closed, "--audience", "adjudicator"}, "a History may be sent to anyone"},
		"audience":       {[]string{"--to", "B", "--deal", d.closed, "--audience", "everyone"}, "--audience must be history"},
		"no recipient":   {[]string{"--deal", d.closed}, "deal history needs --to"},
		"blank":          {[]string{"--to", " ", "--deal", d.closed}, "deal history needs --to"},
		"keep, for whom": {[]string{"--to", "B", "--deal", d.closed, "--audience", "keep"}, "--audience keep is your own copy"},
	} {
		out, err := invoke(t, "", append([]string{"--profile", "deal", "deal", "history", "--out", filepath.Join(t.TempDir(), "h.json")}, c.args...)...)
		require.Error(t, err, name)
		assert.Contains(t, out+err.Error(), c.want, name)
	}
}

// sealHistory writes a History the holder seals for recipient over any
// selection and deals (as a holder misusing their own key could), through
// the builder's own sealing.
func sealHistory(t *testing.T, audience, recipient string, selection []any, deals map[string]any) string {
	t.Helper()
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	s, err := openDealSession(t.Context(), p)
	require.NoError(t, err)
	defer func() { _ = s.close() }()
	defer func() { require.NoError(t, s.close()) }()
	sel := make([]interface{}, len(selection))
	copy(sel, selection)
	b, id, err := s.historyBundle(t.Context(), audience, recipient, sel)
	require.NoError(t, err)
	b["extensions"] = map[string]interface{}{HistorySelectionExtension: map[string]interface{}{"selection_record": id, "selection": sel, "deals": deals}}
	return rewrite(t, b)
}

// What the History's own records and members must be: the selection signed
// and the bundle's root on the history log; each member a bundle whose
// every record is signed; each selection entry well formed; each member the
// copy for the sealed audience, even when the holder sealed its digest.
func TestDealHistoryChecksItsOwnParts(t *testing.T) {
	d, h := historyStoreWithFiles(t)
	path := h.closed
	keep := historyExt(readHistory(t, h.closedKeep))["deals"].(map[string]any)[d.closed].(map[string]any)

	t.Run("selection unsigned", func(t *testing.T) {
		raceSampleKey(t, t.Name())
		b := readHistory(t, path)
		id := historyExt(b)["selection_record"].(string)
		for _, raw := range b["records"].([]any) {
			if r := raw.(map[string]any); r["capsule_id"] == id {
				delete(r, "signature")
				delete(r, "key_id")
			}
		}
		_, _, findings, _ := verifyHistory(t, rewrite(t, b))
		assert.Contains(t, findings, "selection_record_unsigned")
	})
	t.Run("selection not the root", func(t *testing.T) {
		raceSampleKey(t, t.Name())
		b := readHistory(t, path)
		b["root"] = strings.Repeat("0", 64)
		_, _, findings, err := verifyHistory(t, rewrite(t, b))
		require.ErrorIs(t, err, cli.ErrBundleInvalid)
		assert.Contains(t, findings, "selection_record_not_root")
	})
	t.Run("not on the history log", func(t *testing.T) {
		raceSampleKey(t, t.Name())
		b := readHistory(t, path)
		b["completeness_certificate"].(map[string]any)["log_id"] = dealLogID(d.closed)
		_, _, findings, err := verifyHistory(t, rewrite(t, b))
		require.ErrorIs(t, err, cli.ErrBundleInvalid)
		assert.Contains(t, findings, "not_a_history_log")
	})
	t.Run("a member's deal section edited", func(t *testing.T) {
		raceSampleKey(t, t.Name())
		// The CHANGELOG's known limit: a member's deal section is sealed by
		// no record; the nested deal stays VALID, and only the History's
		// bundle_digest catches the edit.
		b := readHistory(t, path)
		tb := historyExt(b)["deals"].(map[string]any)[d.closed].(map[string]any)
		section := tb["extensions"].(map[string]any)[dealprofile.Profile].(map[string]any)
		require.NotContains(t, section, dealprofile.ReportPointer, "an unsealed section")
		section["deal_id"] = "edited"
		_, entry, findings, err := verifyHistory(t, rewrite(t, b))
		require.ErrorIs(t, err, cli.ErrBundleInvalid)
		assert.Equal(t, []string{"deal_bundle_not_the_selected_one:" + d.closed}, findings)
		assert.Equal(t, "VALID", entry["deals"].([]any)[0].(map[string]any)["verdict"])
	})
	t.Run("a member record unsigned", func(t *testing.T) {
		raceSampleKey(t, t.Name())
		b := readHistory(t, path)
		r := historyExt(b)["deals"].(map[string]any)[d.closed].(map[string]any)["records"].([]any)[0].(map[string]any)
		delete(r, "signature")
		delete(r, "key_id")
		_, _, findings, err := verifyHistory(t, rewrite(t, b))
		require.ErrorIs(t, err, cli.ErrBundleInvalid)
		assert.Contains(t, findings, "deal_record_unsigned:"+d.closed)
	})
	t.Run("a member not a bundle", func(t *testing.T) {
		raceSampleKey(t, t.Name())
		b := readHistory(t, path)
		historyExt(b)["deals"].(map[string]any)[d.closed] = map[string]any{"bundle_kind": "something-else"}
		_, _, findings, err := verifyHistory(t, rewrite(t, b))
		require.ErrorIs(t, err, cli.ErrBundleInvalid)
		assert.Equal(t, []string{"deal_not_a_bundle:" + d.closed}, findings)
	})
	t.Run("a selection entry malformed, sealed by the holder", func(t *testing.T) {
		raceSampleKey(t, t.Name())
		member := historyExt(readHistory(t, path))["deals"].(map[string]any)[d.closed]
		digest := JCSDigest(member.(map[string]any))
		for name, e := range map[string]map[string]any{
			"digest":                    {"deal_id": d.closed, "bundle_digest": "not-a-digest", "steps_after_checkpoint": 0},
			"no steps_after_checkpoint": {"deal_id": d.closed, "bundle_digest": digest},
			"negative steps":            {"deal_id": d.closed, "bundle_digest": digest, "steps_after_checkpoint": -1},
			"steps as text":             {"deal_id": d.closed, "bundle_digest": digest, "steps_after_checkpoint": "1"},
		} {
			edited := sealHistory(t, DealAudienceHistory, "buyer B", []any{e}, map[string]any{d.closed: member})
			_, _, findings, err := verifyHistory(t, edited)
			require.ErrorIs(t, err, cli.ErrBundleInvalid, name)
			assert.Equal(t, []string{"selection_entry_malformed:" + d.closed, "deal_not_in_selection:" + d.closed}, findings, name)
		}
	})
	t.Run("no recipient, sealed by the holder", func(t *testing.T) {
		raceSampleKey(t, t.Name())
		b := readHistory(t, path)
		ext := historyExt(b)
		edited := sealHistory(t, DealAudienceHistory, "", ext["selection"].([]any), ext["deals"].(map[string]any))
		_, entry, findings, err := verifyHistory(t, edited)
		require.ErrorIs(t, err, cli.ErrBundleInvalid)
		assert.Equal(t, []string{"selection_recipient_missing"}, findings)
		assert.NotContains(t, entry, "recipient")
	})
	t.Run("on another History's log", func(t *testing.T) {
		raceSampleKey(t, t.Name())
		b := readHistory(t, path)
		other := readHistory(t, h.other)["completeness_certificate"].(map[string]any)["log_id"]
		b["completeness_certificate"].(map[string]any)["log_id"] = other
		_, _, findings, _ := verifyHistory(t, rewrite(t, b))
		assert.Contains(t, findings, "not_a_history_log")
	})
	t.Run("the keep copy, its digest sealed under history", func(t *testing.T) {
		raceSampleKey(t, t.Name())
		edited := sealHistory(t, DealAudienceHistory, "buyer B", []any{map[string]any{"deal_id": d.closed, "bundle_digest": JCSDigest(keep), "steps_after_checkpoint": 0}}, map[string]any{d.closed: keep})
		_, _, findings, err := verifyHistory(t, edited)
		require.ErrorIs(t, err, cli.ErrBundleInvalid)
		assert.Equal(t, []string{"deal_audience_not_selected:" + d.closed, "deal_payload_disclosed:" + d.closed}, findings)
	})
	t.Run("one payload disclosed, sealed by the holder", func(t *testing.T) {
		raceSampleKey(t, t.Name())
		// A history copy with one record's payload put back (from the keep
		// copy, so it still matches its seal and the member verifies).
		member := historyExt(readHistory(t, path))["deals"].(map[string]any)[d.closed].(map[string]any)
		first := member["records"].([]any)[0].(map[string]any)["capsule_id"].(string)
		// A copy that withholds every payload carries no disclosures member.
		_, present := member["disclosures"]
		require.False(t, present)
		member["disclosures"] = map[string]any{first: keep["disclosures"].(map[string]any)[first]}
		edited := sealHistory(t, DealAudienceHistory, "buyer B", []any{map[string]any{"deal_id": d.closed, "bundle_digest": JCSDigest(member), "steps_after_checkpoint": 0}}, map[string]any{d.closed: member})
		_, entry, findings, err := verifyHistory(t, edited)
		require.ErrorIs(t, err, cli.ErrBundleInvalid)
		assert.Equal(t, []string{"deal_payload_disclosed:" + d.closed}, findings)
		assert.Equal(t, "VALID", entry["deals"].([]any)[0].(map[string]any)["verdict"], "the member itself verifies: only the History's rule catches it")
	})
	t.Run("a selection sealed for the other party", func(t *testing.T) {
		raceSampleKey(t, t.Name())
		member := historyExt(readHistory(t, path))["deals"].(map[string]any)[d.closed].(map[string]any)
		edited := sealHistory(t, dealprofile.AudienceCounterparty, "buyer B", []any{map[string]any{"deal_id": d.closed, "bundle_digest": JCSDigest(member), "steps_after_checkpoint": 0}}, map[string]any{d.closed: member})
		_, entry, findings, err := verifyHistory(t, edited)
		require.ErrorIs(t, err, cli.ErrBundleInvalid)
		assert.Equal(t, []string{"selection_audience_not_history", "deal_audience_not_selected:" + d.closed}, findings)
		assert.NotContains(t, entry, "not_proven")
	})
}

// A History is a bundle a presentation module can match: `presentation
// list` says it verified and names its extension, and `presentation build`
// writes its page. One whose nested deal fails is INVALID through the
// plugin's verify, which reads the History; the core's presentation verbs
// read no deal format since capsule-cli#609 (they pass no reader), so they
// judge only its neutral parts (evidencebook#735).
func TestDealHistoryHasAPage(t *testing.T) {
	d, h := historyStoreWithFiles(t)
	path := h.picked

	out, err := invoke(t, "", "presentation", "list", "--bundle", path)
	require.NoError(t, err, out)
	var list map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &list), out)
	descriptor := list["descriptor"].(map[string]any)
	assert.Equal(t, true, descriptor["verified"])
	assert.Equal(t, "evidence-bundle/v2", descriptor["bundle_kind"])
	assert.Equal(t, []any{HistorySelectionExtension}, descriptor["extensions"])
	page := filepath.Join(t.TempDir(), "page.html")
	out, err = invoke(t, "", "presentation", "build", "--bundle", path, "--out", page)
	require.NoError(t, err, out)
	assert.FileExists(t, page)

	b := readHistory(t, path)
	r := historyExt(b)["deals"].(map[string]any)[d.closed].(map[string]any)["records"].([]any)[0].(map[string]any)
	delete(r, "signature")
	delete(r, "key_id")
	bad := rewrite(t, b)
	_, err = invoke(t, "", "verify", "--bundle", bad)
	require.ErrorIs(t, err, cli.ErrBundleInvalid, "the plugin's verify reads the History and its nested deal")
}

// A History counts deals, not records: its sealed selection names each
// picked deal once (one deal's many steps are one entry), while the
// record-level reads a viewer buckets (each record's time, each act's
// effect status) are per record, in the nested bundles.
func TestDealHistoryCountsDealsNotRecords(t *testing.T) {
	_, h := historyStoreWithFiles(t)
	b := readHistory(t, h.picked)
	ext := historyExt(b)
	selection := ext["selection"].([]any)
	deals := map[string]bool{}
	for _, e := range selection {
		deals[e.(map[string]any)["deal_id"].(string)] = true
	}
	assert.Len(t, selection, 3)
	assert.Len(t, deals, 3, "each deal once")
	records, effects := 0, map[string]int{}
	for _, tb := range ext["deals"].(map[string]any) {
		for _, raw := range tb.(map[string]any)["records"].([]any) {
			records++
			if e, ok := raw.(map[string]any)["effect"].(map[string]any); ok {
				effects[e["status"].(string)]++
			}
		}
	}
	assert.Greater(t, records, len(deals), "records are not deals")
	assert.Equal(t, map[string]int{"dispatched": 1}, effects, "one act, one effect status, in one deal")
}

// An x-deal-v1 deal enters a History as its book's withheld form at the
// book's latest checkpoint, its selection entry naming the book and its
// agreement's header (docs/design/2568-v1-history.md sections 3 and 4).
func TestAV1DealInAHistory(t *testing.T) {
	h := auditDeal(t)
	path := filepath.Join(t.TempDir(), "history.json")
	out := dealRun(t, "history", "--deal", h.dealID, "--to", "buyer B", "--out", path)
	summary := out["deals"].([]any)[0].(map[string]any)
	assert.Equal(t, h.dealID, summary["deal_id"])
	verdict, entry, findings, err := verifyHistory(t, path)
	require.NoError(t, err, "VALID exits 0: %v", findings)
	assert.Equal(t, "VALID", verdict)
	assert.Empty(t, findings)
	assert.Equal(t, DealAudienceHistory, entry["audience"])
}

// paidVector keeps the History at path as name.bundle.json under the History
// page's paid vectors (report/viewer/tests/testdata/history/paid), which its
// twins read: EB_WRITE_PAID_HISTORY_VECTOR=1 rewrites it, and every run checks
// the committed one is still VALID.
func paidVector(t *testing.T, name, path string) {
	t.Helper()
	vector := filepath.Join(v1HistoryVectors, "..", "paid", name+".bundle.json")
	if os.Getenv("EB_WRITE_PAID_HISTORY_VECTOR") == "1" {
		require.NoError(t, os.MkdirAll(filepath.Dir(vector), 0o755))
		require.NoError(t, os.WriteFile(vector, mustRead(t, path), 0o644))
	}
	verdict, _, findings, err := verifyHistory(t, vector)
	require.NoError(t, err, "write the vector with EB_WRITE_PAID_HISTORY_VECTOR=1: %v", findings)
	assert.Equal(t, "VALID", verdict)
}

// Paid deals in a History for someone else (Steven's answer on #2569, through
// Sherlock): a copy that carries a payment, x-deal-v0 or x-deal-v1, is written
// only when the holder passes --with-payments, which the refusal names, and
// a copy whose payment reference is a merchant order (the shop's domain and
// order number) is refused even then. A refusal writes no file.
func TestAPaidDealInAHistory(t *testing.T) {
	history := func(t *testing.T, args ...string) (string, map[string]any, error) {
		t.Helper()
		path := filepath.Join(t.TempDir(), "history.json")
		out, err := invoke(t, "", append([]string{"--profile", "deal", "deal", "history", "--to", "buyer B", "--out", path}, args...)...)
		if err != nil {
			_, statErr := os.Lstat(path)
			assert.ErrorIs(t, statErr, os.ErrNotExist, "nothing written")
			return path, nil, err
		}
		var summary map[string]any
		require.NoError(t, json.Unmarshal([]byte(out), &summary), out)
		return path, summary, nil
	}
	carriesLeg := func(t *testing.T, path, id string) bool {
		t.Helper()
		member := historyExt(readHistory(t, path))["deals"].(map[string]any)[id].(map[string]any)
		for _, raw := range member["records"].([]any) {
			if _, ok := raw.(map[string]any)["settlement"]; ok {
				return true
			}
		}
		return false
	}
	// refused runs a refused history and returns its printed result.
	refused := func(t *testing.T, args ...string) map[string]any {
		t.Helper()
		path := filepath.Join(t.TempDir(), "h.json")
		out, err := invoke(t, "", append([]string{"--profile", "deal", "deal", "history", "--to", "Sam", "--out", path}, args...)...)
		require.Error(t, err)
		_, statErr := os.Lstat(path)
		assert.ErrorIs(t, statErr, os.ErrNotExist, "nothing written")
		var r map[string]any
		require.NoError(t, json.Unmarshal([]byte(out), &r), out)
		assert.Equal(t, historyRequirement, r["requirement"])
		assert.Equal(t, r["say"], r["reason"])
		return r
	}
	const shopSay = "I can't put this deal in a file for someone else, because its payment reference names the shop. No file was written."
	written := func(t *testing.T, id string, args ...string) string {
		t.Helper()
		_, _, err := history(t, append([]string{"--deal", id}, args...)...)
		require.Error(t, err)
		r := refused(t, "--deal", id)
		assert.Equal(t, "ask", r["voice"])
		assert.Equal(t, "This deal has a payment on record. The file for Sam would show its amount and payment reference. Do you want me to include them?", r["say"])
		ask := r["ask"].(map[string]any)
		assert.Equal(t, r["say"], ask["question"])
		assert.Equal(t, "words", ask["reply"])
		assert.Equal(t, []any{}, ask["options"])
		assert.Equal(t, "No file was written.", ask["hold_say"], "no other deal is left")
		assert.Contains(t, err.Error(), "deal "+id+" records a payment: a History carries each payment's amount and payment reference; no file is written. Tell the holder what the file would carry, and pass --with-payments only after they say yes.")
		path, summary, err := history(t, append([]string{"--deal", id, "--with-payments"}, args...)...)
		require.NoError(t, err)
		assert.Equal(t, true, summary["deals"].([]any)[0].(map[string]any)["payments"])
		assert.True(t, carriesLeg(t, path, id), "the copy carries the payment leg")
		verdict, _, findings, err := verifyHistory(t, path)
		require.NoError(t, err, "%v", findings)
		assert.Equal(t, "VALID", verdict)
		return path
	}
	t.Run("a paid x-deal-v1 deal", func(t *testing.T) {
		path := written(t, paidDeal(t, oneForum).dealID)
		// The History page's twins read a paid History from here
		// (report/viewer/tests/testdata/history/paid);
		// EB_WRITE_PAID_HISTORY_VECTOR=1 rewrites it, and every run checks the
		// committed one is still VALID.
		paidVector(t, "history", path)
	})
	t.Run("a paid x-deal-v0 deal", func(t *testing.T) {
		id, _ := sellerDealWithDueDelivery(t)
		terms, _ := newBuyerSide(t).terms()
		notePaymentReceived(t, id, terms, x402Settle(true))
		written(t, id)
	})
	t.Run("a delivered leg is not a payment", func(t *testing.T) {
		id, dueStep := sellerDealWithDueDelivery(t)
		terms, _ := newBuyerSide(t).terms()
		dealRun(t, "note", "--deal", id, "--kind", "delivered", "--terms", terms,
			"--content", writeFile(t, "content.bin", deliveredContent), "--resolves", dueStep)
		path, summary, err := history(t, "--deal", id)
		require.NoError(t, err, "a delivered leg carries no amount or payment reference")
		assert.NotContains(t, summary["deals"].([]any)[0].(map[string]any), "payments")
		assert.True(t, carriesLeg(t, path, id), "the copy carries the delivered leg")
		paidVector(t, "delivered", path)
		// With a payment beside it, the deal is paid.
		notePaymentReceived(t, id, terms, x402Settle(true))
		written(t, id)
	})
	t.Run("a keep History is your own copy and needs no flag", func(t *testing.T) {
		id, _ := sellerDealWithDueDelivery(t)
		terms, _ := newBuyerSide(t).terms()
		notePaymentReceived(t, id, terms, x402Settle(true))
		path := filepath.Join(t.TempDir(), "keep.json")
		dealRun(t, "history", "--audience", "keep", "--deal", id, "--out", path)
		assert.True(t, carriesLeg(t, path, id))
	})
	t.Run("an unpaid deal needs no flag", func(t *testing.T) {
		h := auditDeal(t)
		_, summary, err := history(t, "--deal", h.dealID)
		require.NoError(t, err)
		assert.NotContains(t, summary["deals"].([]any)[0].(map[string]any), "payments")
	})
	t.Run("a payment after the latest checkpoint is not in the copy", func(t *testing.T) {
		h, check := buyerCheckedFor(t, oneForum, 6000, v1LnHash)
		clockAt(t, cli.Clock().Add(72*time.Hour))
		require.Equal(t, "ticked", dealRun(t, "tick")["state"])
		// The check went stale in those days: the payment is checked again.
		out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"pay","amount_minor":6000,"authorized_max_minor":6000,"terms":{"item":"lamp","price_minor":6000,"currency":"USD"},"payment_ref":"`+v1LnHash+`"}`))
		require.Equal(t, "pass", out["verdict"], "%v", out)
		check = out["check_id"].(string)
		dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
		dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--statement", "paid_as_agreed=met", "--out", filepath.Join(t.TempDir(), "payer.json"))
		path, summary, err := history(t, "--deal", h.dealID)
		require.NoError(t, err, "the copy carries no payment, so no flag is needed")
		line := summary["deals"].([]any)[0].(map[string]any)
		assert.NotContains(t, line, "payments")
		assert.NotZero(t, line["steps_after_checkpoint"], "the later records are counted")
		assert.False(t, carriesLeg(t, path, h.dealID))
	})
	t.Run("a merchant order names a shop", func(t *testing.T) {
		dealID := noLayerAgreed(t)
		check := merchantPayCheck(t, dealID, `,"payment_ref_after_payment":true`)
		dealRun(t, "settle", "--deal", dealID, "--check", check, "--sent", "--payment-ref-type", merchantOrderType, "--payment-ref-origin", "https://kettle.example")
		dealRun(t, "settle", "--deal", dealID, "--check", check, "--status", "settled", "--payment-ref", "K-12", "--out", filepath.Join(t.TempDir(), "leg.json"))
		clockAt(t, cli.Clock().Add(72*time.Hour))
		require.Equal(t, "ticked", dealRun(t, "tick")["state"])
		for _, args := range [][]string{{"--deal", dealID}, {"--deal", dealID, "--with-payments"}} {
			_, _, err := history(t, args...)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "deal "+dealID+"'s payment reference names a shop (a merchant order: the shop's domain and order number): a History for someone else does not carry it; no file is written")
			r := refused(t, args...)
			assert.Equal(t, "error", r["voice"])
			assert.Equal(t, true, r["hold"])
			assert.Equal(t, shopSay, r["say"])
			assert.NotContains(t, r, "ask", "no yes gets this deal in")
		}
		// A note that repeats the order number, as Muse's note of the shop's
		// order object does: still the shop's reason, not the gate's
		// (evidencebook#2717).
		dealRun(t, "note", "--deal", dealID, "--kind", "evidence", "--input", writeJSON(t, `{"about":"merchant order object","source":"ucp_order",
			"detail":"UCP order ord_000001 from http://127.0.0.1/orders/ord_000001, received 2026-12-23T00:05:09Z, 1562 bytes"}`))
		require.Equal(t, shopSay, refused(t, "--deal", dealID, "--with-payments")["say"])
	})
	t.Run("a paid deal picked before a shop's order", func(t *testing.T) {
		shopID := noLayerAgreed(t)
		// The second deal, in the same store.
		offered := dealRun(t, "offer", "--input", writeJSON(t, strings.Replace(v1OfferInput, `"owed_by": "buyer",`, `"owed_by": "buyer", "recomputed": true,`, 1)), "--out", filepath.Join(t.TempDir(), "o.json"))
		paidID := offered["deal_id"].(string)
		intent := dealRun(t, "note", "--deal", paidID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"buy the lamp"}`), "--opening", writeJSON(t, v1Opening))
		dealRun(t, "agree", offered["offer"].(string), "--admit", sealAdmit(t, "GO"), "--intent", intent["intent"].(string), "--out", filepath.Join(t.TempDir(), "a.json"))
		// The limit of 50, below the offer, is for the payment check.
		dealRun(t, "note", "--deal", paidID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent))
		paidCheck := merchantPayCheck(t, paidID, `,"payment_ref":"`+v1LnHash+`"`)
		dealRun(t, "settle", "--deal", paidID, "--check", paidCheck, "--sent", "--payment-ref-type", "ln.payment_hash")
		dealRun(t, "settle", "--deal", paidID, "--check", paidCheck, "--status", "settled", "--out", filepath.Join(t.TempDir(), "paid.json"))
		check := merchantPayCheck(t, shopID, `,"payment_ref_after_payment":true`)
		dealRun(t, "settle", "--deal", shopID, "--check", check, "--sent", "--payment-ref-type", merchantOrderType, "--payment-ref-origin", "https://kettle.example")
		dealRun(t, "settle", "--deal", shopID, "--check", check, "--status", "settled", "--payment-ref", "K-12", "--out", filepath.Join(t.TempDir(), "leg.json"))
		clockAt(t, cli.Clock().Add(72*time.Hour))
		require.Equal(t, "ticked", dealRun(t, "tick")["state"])
		// The shop's refusal comes first in either order, and the payment is
		// asked about in the same answer (Sherlock).
		for _, picks := range [][]string{{"--deal", paidID, "--deal", shopID}, {"--deal", shopID, "--deal", paidID}} {
			r := refused(t, picks...)
			assert.Equal(t, "ask", r["voice"])
			assert.Equal(t, shopSay+" I can make the file with the other deals you picked. One of the deals you picked has a payment on record. The file for Sam would show its amount and payment reference. Do you want me to include them?", r["say"])
			assert.Contains(t, r["error"], "Leave out "+shopID+".")
			assert.Equal(t, "No file was written.", r["ask"].(map[string]any)["hold_say"])
			// A yes does not get the shop's deal in.
			r = refused(t, append(picks, "--with-payments")...)
			assert.Equal(t, "error", r["voice"])
			assert.Equal(t, shopSay+" I can make the file with the other deals you picked.", r["say"])
		}
		// The yes, as the refusal says to run it.
		path, _, err := history(t, "--deal", paidID, "--with-payments")
		require.NoError(t, err)
		assert.True(t, carriesLeg(t, path, paidID))
		assert.NotContains(t, historyExt(readHistory(t, path))["deals"], shopID)
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), "kettle.example")
	})
	t.Run("the words count the picked deals", func(t *testing.T) {
		dealFixture(t)
		p, err := cli.LoadProfile("deal")
		require.NoError(t, err)
		s, err := openDealSession(t.Context(), p)
		require.NoError(t, err)
		defer func() { require.NoError(t, s.close()) }()
		const rest = " I can make the file with the other deals you picked."
		for _, tc := range []struct {
			name       string
			picked     int
			paid, shop []string
			say        string
		}{
			{"one of several paid", 3, []string{"a"}, nil, "One of the deals you picked has a payment on record. The file for Sam would show its amount and payment reference. Do you want me to include them?"},
			{"several paid", 3, []string{"a", "b"}, nil, "2 of the deals you picked have a payment on record. The file for Sam would show the amount and payment reference of each one. Do you want me to include them?"},
			{"every one paid", 2, []string{"a", "b"}, nil, "2 of the deals you picked have a payment on record. The file for Sam would show the amount and payment reference of each one. Do you want me to include them?"},
			{"a shop's order among others", 2, nil, []string{"a"}, shopSay + rest},
			{"a shop's order before a paid deal", 2, []string{"b"}, []string{"a"}, shopSay + rest + " One of the deals you picked has a payment on record. The file for Sam would show its amount and payment reference. Do you want me to include them?"},
			{"a shop's order, a paid deal and another", 3, []string{"b"}, []string{"a"}, shopSay + rest + " One of the deals you picked has a payment on record. The file for Sam would show its amount and payment reference. Do you want me to include them?"},
			{"only shops' orders", 2, nil, []string{"a", "b"}, "I can't put 2 of the deals you picked in a file for someone else, because their payment references name the shop. No file was written."},
		} {
			var r *rulesRefusal
			require.ErrorAs(t, s.refusedHistory("Sam", tc.picked, tc.paid, tc.shop), &r, tc.name)
			assert.Equal(t, tc.say, r.reason, tc.name)
			if assert.Equal(t, len(tc.paid) > 0, r.ask != nil, tc.name); r.ask != nil {
				no := "No file was written. I can make it without those deals if you want."
				if len(tc.paid)+len(tc.shop) == tc.picked {
					no = "No file was written."
				}
				assert.Equal(t, no, r.ask.HoldSay, tc.name)
				assert.Equal(t, tc.say, r.ask.Question, tc.name)
				if len(tc.shop) > 0 {
					assert.ErrorContains(t, r, "Leave out a.", tc.name)
				}
			}
		}
		assert.NoError(t, s.refusedHistory("Sam", 2, nil, nil))
	})
}

// v1HistoryVectors holds the x-deal-v1 History files the viewer's twins read
// (report/viewer/tests/testdata/history/v1): what TestAV1HistoryMemberIsChecked
// builds, and in cases.json each file's deal verify verdict and findings.
var v1HistoryVectors = filepath.Join("..", "..", "..", "..", "report", "viewer", "tests", "testdata", "history", "v1")

// v1HistoryVector is one file's line in cases.json.
type v1HistoryVector struct {
	Verdict  string   `json:"verdict"`
	Findings []string `json:"findings"`
}

// What a reader checks of an x-deal-v1 member (docs/design/2568-v1-history.md
// sections 3.2, 3.3 and 7). The v1 History, a mixed v0 and v1 one, and edits
// of the first, each sealed by the holder's own key over an edited selection
// or member so only the v1 checks catch it, each with the finding deal verify
// names. EB_WRITE_V1_HISTORY_VECTORS=1 writes them to v1HistoryVectors; every
// run re-verifies the files there and compares with their cases.json, so the
// twins' vectors stay deal verify's.
func TestAV1HistoryMemberIsChecked(t *testing.T) {
	h := auditDeal(t)
	// A record after the checkpoint: counted, never shown.
	dealRun(t, "statement", "--deal", h.dealID, "--statement", "paid_as_agreed=not_met", "--out", filepath.Join(t.TempDir(), "later.json"))
	second := agreedAgain(t, h)
	legacyV0(t)
	v0 := retailDeal(t)
	clockAt(t, cli.Clock().Add(72*time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])

	written := func(deals ...string) string {
		path := filepath.Join(t.TempDir(), "history.json")
		args := []string{"history", "--to", "buyer B", "--out", path}
		for _, d := range deals {
			args = append(args, "--deal", d)
		}
		dealRun(t, args...)
		return path
	}
	base := written(h.dealID)
	both := written(h.dealID, second)
	fresh := func() (map[string]any, map[string]any) {
		ext := historyExt(readHistory(t, base))
		return ext["selection"].([]any)[0].(map[string]any), ext["deals"].(map[string]any)[h.dealID].(map[string]any)
	}
	reseal := func(audience string, entries []any, deals map[string]any) string {
		return sealHistory(t, audience, map[bool]string{true: "buyer B"}[audience == DealAudienceHistory], entries, deals)
	}
	one := func(e, member map[string]any) string {
		e["bundle_digest"] = JCSDigest(member)
		return reseal(DealAudienceHistory, []any{e}, map[string]any{h.dealID: member})
	}
	header := func(e map[string]any) map[string]any {
		return e["book"].(map[string]any)["agreement_header"].(map[string]any)
	}
	withMember := func(edit func(m map[string]any)) func() string {
		return func() string {
			e, member := fresh()
			edit(member)
			return one(e, member)
		}
	}
	withHeader := func(edit func(hd map[string]any)) func() string {
		return func() string {
			e, member := fresh()
			edit(header(e))
			return one(e, member)
		}
	}
	reordered := func(m map[string]any) {
		records := m["records"].([]any)
		require.Greater(t, len(records), 1)
		records[0], records[len(records)-1] = records[len(records)-1], records[0]
	}
	cases := map[string]struct {
		build func() string
		want  string // the finding, before its ":<deal id>"; "" for VALID
	}{
		"v1":    {func() string { return base }, ""},
		"mixed": {func() string { return written(h.dealID, v0) }, ""},
		"resealed-unchanged": {func() string {
			e, member := fresh()
			return one(e, member)
		}, ""},
		"header-subject-ref":  {withHeader(func(hd map[string]any) { hd["subject_ref"] = "deal-0000000000000000" }), "deal_book_header_mismatch"},
		"header-book-id":      {withHeader(func(hd map[string]any) { hd["book_id"] = "deal/00000000000000000000000000000000" }), "deal_book_header_mismatch"},
		"header-committed-at": {withHeader(func(hd map[string]any) { hd["committed_at"] = "2020-01-01T00:00:00Z" }), "deal_book_header_mismatch"},
		"header-seq":          {withHeader(func(hd map[string]any) { hd["seq"] = json.Number("2") }), "deal_book_header_mismatch"},
		"book-another-log": {func() string {
			e, member := fresh()
			e["book"].(map[string]any)["log_id"] = "deal/00000000000000000000000000000000"
			return one(e, member)
		}, "deal_not_of_its_log"},
		"records-reordered-resealed": {withMember(reordered), ""},
		"records-reordered-unsealed": {func() string {
			e, member := fresh()
			e["bundle_digest"] = JCSDigest(member)
			reordered(member)
			return reseal(DealAudienceHistory, []any{e}, map[string]any{h.dealID: member})
		}, "deal_bundle_not_the_selected_one"},
		// A header without a store header's members, its digest bound into
		// the first record as the record commits it.
		"header-incomplete-rebound": {func() string {
			e, member := fresh()
			hd := header(e)
			delete(hd, "record_type")
			delete(hd, "links")
			for _, raw := range member["records"].([]any) {
				if r := raw.(map[string]any); strings.HasSuffix(r["action_id"].(string), "#1") {
					r["model_attestation"].(map[string]any)["compute_attestation"].(map[string]any)["agent_input_digest"] = JCSDigest(hd)
				}
			}
			return one(e, member)
		}, "deal_book_header_mismatch"},
		// A first record id and first body digest that are not text.
		"capsule-id-not-text": {withMember(func(m map[string]any) {
			for _, raw := range m["records"].([]any) {
				if r := raw.(map[string]any); strings.HasSuffix(r["action_id"].(string), "#1") {
					r["capsule_id"] = map[string]any{}
				}
			}
			m["completeness_certificate"].(map[string]any)["body_digests"].([]any)[0] = map[string]any{}
		}), "deal_book_not_from_start"},
		"member-no-root":         {withMember(func(m map[string]any) { delete(m, "root") }), "deal_not_withheld_form"},
		"member-no-verification": {withMember(func(m map[string]any) { delete(m, "verification") }), "deal_not_withheld_form"},
		"first-seq-2": {withMember(func(m map[string]any) {
			m["completeness_certificate"].(map[string]any)["first_seq"] = json.Number("2")
		}), "deal_book_not_from_start"},
		"no-record-at-seq-1": {withMember(func(m map[string]any) {
			for _, raw := range m["records"].([]any) {
				if r := raw.(map[string]any); strings.HasSuffix(r["action_id"].(string), "#1") {
					r["action_id"] = strings.TrimSuffix(r["action_id"].(string), "#1") + "#9"
				}
			}
		}), "deal_book_not_from_start"},
		"one-book-two-deals": {func() string {
			e, member := fresh()
			e["bundle_digest"] = JCSDigest(member)
			twin := map[string]any{}
			for k, v := range e {
				twin[k] = v
			}
			twin["deal_id"] = "deal-ffffffffffffffff"
			return reseal(DealAudienceHistory, []any{e, twin}, map[string]any{h.dealID: member, "deal-ffffffffffffffff": member})
		}, "deal_book_repeated"},
		"books-swapped": {func() string {
			ext := historyExt(readHistory(t, both))
			entries := ext["selection"].([]any)
			a, b := entries[0].(map[string]any), entries[1].(map[string]any)
			a["book"], b["book"] = b["book"], a["book"]
			return reseal(DealAudienceHistory, entries, ext["deals"].(map[string]any))
		}, "deal_not_of_its_log"},
		"member-effect": {withMember(func(m map[string]any) {
			m["records"].([]any)[0].(map[string]any)["effect"] = map[string]any{"status": "confirmed"}
		}), "deal_not_withheld_form"},
		"member-disclosures": {withMember(func(m map[string]any) { m["disclosures"] = map[string]any{} }), "deal_not_withheld_form"},
		"member-witness-receipt": {withMember(func(m map[string]any) {
			m["checkpoint"].(map[string]any)["witnesses"] = []any{map[string]any{}}
		}), "deal_not_withheld_form"},
		"member-another-extension": {withMember(func(m map[string]any) {
			m["extensions"].(map[string]any)[dealprofile.Profile] = map[string]any{"audience": "history"}
		}), "deal_not_withheld_form"},
		"member-another-leg": {withMember(func(m map[string]any) {
			m["records"].([]any)[0].(map[string]any)["settlement"] = map[string]any{"leg": "other"}
		}), "deal_not_withheld_form"},
		// The log id the member shows, not the one its checkpoint signs:
		// deal verify reads the signed one, the twins compare the shown one.
		"member-shown-log-edited": {withMember(func(m map[string]any) {
			m["checkpoint"].(map[string]any)["log_id"] = "deal/00000000000000000000000000000000"
		}), "deal_invalid"},
		"member-payloads-all": {withMember(func(m map[string]any) {
			m["completeness"].(map[string]any)["payloads_mode"] = "all"
		}), "deal_not_withheld_form"},
		"keep-history": {func() string {
			e, member := fresh()
			e["bundle_digest"] = JCSDigest(member)
			return reseal(dealprofile.AudienceKeep, []any{e}, map[string]any{h.dealID: member})
		}, "deal_audience_not_selected"},
		"another-profile": {func() string {
			e, member := fresh()
			e["profile"] = "x-deal-v9"
			return one(e, member)
		}, "selection_entry_malformed"},
		"entry-without-book": {func() string {
			e, member := fresh()
			delete(e, "profile")
			delete(e, "book")
			return one(e, member)
		}, "deal_not_of_its_log"},
	}
	built := map[string]string{}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			path := c.build()
			built[name] = path
			verdict, _, findings, _ := verifyHistory(t, path)
			if c.want == "" {
				assert.Equal(t, "VALID", verdict)
				assert.Empty(t, findings)
				return
			}
			assert.True(t, slices.ContainsFunc(findings, func(f string) bool { return strings.HasPrefix(f, c.want+":") }), "%s in %v", c.want, findings)
		})
	}
	if os.Getenv("EB_WRITE_V1_HISTORY_VECTORS") == "1" {
		require.NoError(t, os.MkdirAll(v1HistoryVectors, 0o755))
		out := map[string]v1HistoryVector{}
		for name, path := range built {
			raw, err := os.ReadFile(path)
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(filepath.Join(v1HistoryVectors, name+".bundle.json"), raw, 0o644))
			verdict, _, findings, _ := verifyHistory(t, path)
			out[name] = v1HistoryVector{Verdict: verdict, Findings: append([]string{}, findings...)}
		}
		data, err := json.MarshalIndent(out, "", "  ")
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(v1HistoryVectors, "cases.json"), append(data, '\n'), 0o644))
	}
	raw, err := os.ReadFile(filepath.Join(v1HistoryVectors, "cases.json"))
	require.NoError(t, err, "write the vectors with EB_WRITE_V1_HISTORY_VECTORS=1")
	var committed map[string]v1HistoryVector
	require.NoError(t, json.Unmarshal(raw, &committed))
	assert.ElementsMatch(t, slices.Collect(maps.Keys(cases)), slices.Collect(maps.Keys(committed)), "the vectors are this table's")
	for name, want := range committed {
		verdict, _, findings, _ := verifyHistory(t, filepath.Join(v1HistoryVectors, name+".bundle.json"))
		assert.Equal(t, want.Verdict, verdict, name)
		assert.Equal(t, want.Findings, append([]string{}, findings...), name)
	}
}

// agreedAgain is a second x-deal-v1 deal between h's two sides, agreed by
// both, with the buyer's profile selected after, as agreedBoth leaves it.
func agreedAgain(t *testing.T, h *handshakeV1) string {
	t.Helper()
	h.buyer.act(t)
	offerFile := filepath.Join(t.TempDir(), "offer.json")
	res := dealRun(t, "offer", "--input", writeJSON(t, oneForum(h.seller.party.signer)), "--out", offerFile)
	dealID, offer := res["deal_id"].(string), res["offer"].(string)
	require.NotEqual(t, h.dealID, dealID)
	h.seller.act(t)
	dealRun(t, "receive", offerFile)
	sellerAgree := filepath.Join(t.TempDir(), "agreement.json")
	dealRun(t, "agree", offer, "--admit", sealAdmit(t, "GO"), "--out", sellerAgree)
	h.buyer.act(t)
	dealRun(t, "receive", sellerAgree)
	buyerAgree := filepath.Join(t.TempDir(), "buyer-agreement.json")
	dealRun(t, "agree", offer, "--admit", sealAdmit(t, "GO"), "--out", buyerAgree)
	h.seller.act(t)
	dealRun(t, "receive", buyerAgree)
	h.buyer.act(t)
	return dealID
}

// What `deal history` refuses for an x-deal-v1 pick, writing no file
// (docs/design/2568-v1-history.md section 4): no book of the holder's yet and
// a keep History. Paid deals: TestAPaidDealInAHistory.
func TestAV1HistoryPickIsRefused(t *testing.T) {
	refused := func(t *testing.T, want string, args ...string) {
		t.Helper()
		out := filepath.Join(t.TempDir(), "history.json")
		msg := v1Err(t, append([]string{"history", "--out", out}, args...)...)
		assert.Contains(t, msg, want)
		_, err := os.Lstat(out)
		assert.ErrorIs(t, err, os.ErrNotExist, "nothing written")
	}
	t.Run("no agreement of the holder's yet", func(t *testing.T) {
		seller := newV1Side(t)
		offerFile := filepath.Join(t.TempDir(), "offer.json")
		dealID := dealRun(t, "offer", "--input", writeJSON(t, oneForum(seller.party.signer)), "--out", offerFile)["deal_id"].(string)
		newV1Side(t)
		dealRun(t, "receive", offerFile)
		refused(t, "has no deal book of yours yet", "--deal", dealID, "--to", "buyer B")
	})
	t.Run("a keep History", func(t *testing.T) {
		h := auditDeal(t)
		refused(t, "your own copy of it is `deal report --deal "+h.dealID+" --bundle FILE`", "--deal", h.dealID, "--audience", "keep")
	})
	t.Run("the share gate refuses it", func(t *testing.T) {
		h := auditDeal(t)
		// A record after the checkpoint: the gate reads the whole local deal.
		dealRun(t, "statement", "--deal", h.dealID, "--statement", "paid_as_agreed=not_met", "--out", filepath.Join(t.TempDir(), "later.json"))
		var gotAudience string
		var gotEvents []sealedEvent
		v1ShareGate = func(data []byte, events []sealedEvent, audience string, own ...string) error {
			gotAudience, gotEvents = audience, events
			return dealShareGate(data, events, audience, own...)
		}
		t.Cleanup(func() { v1ShareGate = dealShareGate })
		path := filepath.Join(t.TempDir(), "history.json")
		out := dealRun(t, "history", "--deal", h.dealID, "--to", "buyer B", "--out", path)
		assert.Equal(t, dealprofile.AudienceAudit, gotAudience, "the strictest gate a v1 copy has")
		stored := withSessionEvents(t, h.dealID)
		assert.Equal(t, len(stored), len(gotEvents), "the gate read every local step, the one after the checkpoint included")
		summary := out["deals"].([]any)[0].(map[string]any)
		assert.EqualValues(t, 1, summary["steps_after_checkpoint"], "the later record is counted, not shown")

		v1ShareGate = func([]byte, []sealedEvent, string, ...string) error { return assert.AnError }
		refused(t, assert.AnError.Error(), "--deal", h.dealID, "--to", "buyer B")
	})
}

// withSessionEvents is a v1 deal's stored local steps, as the gate reads them.
func withSessionEvents(t *testing.T, dealID string) []sealedEvent {
	t.Helper()
	var events []sealedEvent
	withSession(t, func(s *dealSession) {
		var err error
		events, err = s.v1StoredEvents(t.Context(), dealID)
		require.NoError(t, err)
	})
	return events
}

// A History may hold x-deal-v0 and x-deal-v1 deals together; each member is
// read by its own rule, and the v0 member is the copy it always was.
func TestAMixedHistory(t *testing.T) {
	h := auditDeal(t)
	legacyV0(t)
	v0 := retailDeal(t)
	path := filepath.Join(t.TempDir(), "history.json")
	out := dealRun(t, "history", "--deal", h.dealID, "--deal", v0, "--to", "buyer B", "--out", path)
	require.Len(t, out["deals"], 2)
	verdict, entry, findings, err := verifyHistory(t, path)
	require.NoError(t, err, "VALID exits 0: %v", findings)
	assert.Equal(t, "VALID", verdict)
	for _, raw := range entry["deals"].([]any) {
		m := raw.(map[string]any)
		assert.Equal(t, "VALID", m["verdict"], m["deal_id"])
		assert.Equal(t, DealAudienceHistory, m["audience"], m["deal_id"])
	}
	for _, raw := range historyExt(readHistory(t, path))["selection"].([]any) {
		e := raw.(map[string]any)
		_, hasBook := e["book"]
		assert.Equal(t, e["deal_id"] == h.dealID, hasBook, "only the v1 entry names a book")
	}
	// The v0 member is the copy a v0-only History carries of the same store.
	alone := filepath.Join(t.TempDir(), "v0.json")
	dealRun(t, "history", "--deal", v0, "--to", "buyer B", "--out", alone)
	member := func(path string) string {
		return JCSDigest(historyExt(readHistory(t, path))["deals"].(map[string]any)[v0])
	}
	assert.Equal(t, member(alone), member(path), "a v1 pick beside it changes no v0 member")
}

// An x-deal-v1 History whose records an ML-DSA key signs verifies with that
// key among the candidates (the profile's, or --trusted-cose-key) and fails
// without it; its page is refused as an ML-DSA report's page is
// (docs/design/2568-v1-history.md section 8, test group 1).
func TestAnMLDSAV1History(t *testing.T) {
	h := agreedMLDSA(t, true)
	h.buyer.act(t)
	clockAt(t, cli.Clock().Add(72*time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	path := filepath.Join(t.TempDir(), "history.json")
	dealRun(t, "history", "--deal", h.dealID, "--to", "buyer B", "--out", path)
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	require.Len(t, p.TrustedCOSEKeys, 1)
	verdictOf := func(args ...string) (string, []string) {
		t.Helper()
		out, _ := invoke(t, "", append(args, "verify", "--bundle", path)...)
		var r struct {
			Verdict    string `json:"verdict"`
			Extensions []struct {
				Kind     string   `json:"kind"`
				Findings []string `json:"findings"`
			} `json:"extensions"`
		}
		require.NoError(t, json.Unmarshal([]byte(out), &r), out)
		for _, e := range r.Extensions {
			if e.Kind == HistorySelectionExtension {
				return r.Verdict, e.Findings
			}
		}
		return r.Verdict, nil
	}
	for name, args := range map[string][]string{
		"the profile's key": {"--profile", "deal"},
		"the key given":     {"--trusted-cose-key", p.TrustedCOSEKeys[0]},
	} {
		verdict, findings := verdictOf(args...)
		assert.Equal(t, "VALID", verdict, name)
		assert.Empty(t, findings, name)
	}
	verdict, findings := verdictOf()
	assert.Equal(t, "INVALID", verdict, "without the key")
	assert.Contains(t, findings, "selection_record_unsigned")

	page := filepath.Join(t.TempDir(), "history.html")
	_, err = invoke(t, "", "--profile", "deal", "deal", "history", "--deal", h.dealID, "--to", "buyer B",
		"--out", filepath.Join(t.TempDir(), "again.json"), "--html", page)
	// The profile lists the key, so the page is made and carries it (#2566).
	require.NoError(t, err)
	html, err := os.ReadFile(page)
	require.NoError(t, err)
	assert.Contains(t, string(html), `"candidateKeysSource":"page"`)

	// A trusted key no record names stays out of the page.
	unused, err := recordkey.Create(t.TempDir())
	require.NoError(t, err)
	listed := p.TrustedCOSEKeys
	p.TrustedCOSEKeys = append([]string{mldsaCOSEKey(t, unused)}, listed...)
	require.NoError(t, cli.SaveProfile(p, true))
	both := filepath.Join(t.TempDir(), "both.html")
	dealRun(t, "history", "--deal", h.dealID, "--to", "buyer B", "--out", filepath.Join(t.TempDir(), "both.json"), "--html", both)
	assert.Equal(t, strings.Count(string(html), `"alg":-49,"crv"`), strings.Count(string(mustRead(t, both)), `"alg":-49,"crv"`))

	// With no key listed the page is refused and no file is written.
	p.TrustedCOSEKeys = nil
	require.NoError(t, cli.SaveProfile(p, true))
	refused := filepath.Join(t.TempDir(), "refused.html")
	_, err = invoke(t, "", "--profile", "deal", "deal", "history", "--deal", h.dealID, "--to", "buyer B",
		"--out", filepath.Join(t.TempDir(), "third.json"), "--html", refused)
	require.Error(t, err)
	assert.NoFileExists(t, refused)
}

// `deal history` reads a v1 pick's steps as stored: a step whose journal
// record a dead run left pending stays pending (v1Events, which the
// countersign path uses, would append it; docs/design/2568-v1-history.md
// section 3.4).
func TestAV1HistoryLeavesAPendingRecordPending(t *testing.T) {
	h := auditDeal(t)
	withSession(t, func(s *dealSession) {
		events, err := s.v1StoredEvents(t.Context(), h.dealID)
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
	path := filepath.Join(t.TempDir(), "history.json")
	dealRun(t, "history", "--deal", h.dealID, "--to", "buyer B", "--out", path)
	assert.Equal(t, 1, pending(), "the History appended nothing")
	verdict, _, findings, err := verifyHistory(t, path)
	require.NoError(t, err, "%v", findings)
	assert.Equal(t, "VALID", verdict)
}

// Each pick is checked alone: a v1 deal the History cannot carry refuses a
// selection that names it, writing nothing, and never a selection that does
// not (docs/design/2568-v1-history.md section 8, test group 3).
func TestAV1HistoryPickIsOnlyItsOwn(t *testing.T) {
	seller := newV1Side(t)
	offerFile := filepath.Join(t.TempDir(), "offer.json")
	unagreed := dealRun(t, "offer", "--input", writeJSON(t, oneForum(seller.party.signer)), "--out", offerFile)["deal_id"].(string)
	newV1Side(t)
	dealRun(t, "receive", offerFile)
	legacyV0(t)
	v0 := retailDeal(t)

	out := filepath.Join(t.TempDir(), "mixed.json")
	msg := v1Err(t, "history", "--out", out, "--deal", v0, "--deal", unagreed, "--to", "buyer B")
	assert.Contains(t, msg, "has no deal book of yours yet")
	_, err := os.Lstat(out)
	assert.ErrorIs(t, err, os.ErrNotExist, "nothing written")

	path := filepath.Join(t.TempDir(), "v0.json")
	dealRun(t, "history", "--deal", v0, "--to", "buyer B", "--out", path)
	verdict, _, findings, err := verifyHistory(t, path)
	require.NoError(t, err, "%v", findings)
	assert.Equal(t, "VALID", verdict, "the unpicked v1 deal is not read")
}

// The Histories written before x-deal-v1 picks (report/viewer/tests/
// testdata/history, cut by capsulectl from capsule-cli 88503f96) verify as
// they did when cut: the verdict and the History's findings that
// verify/<name>.json recorded (docs/design/2568-v1-history.md section 8,
// test group 1). The twins re-read the same files in their own tests.
func TestHistoriesWrittenBeforeV1VerifyTheSame(t *testing.T) {
	dir := filepath.Join(v1HistoryVectors, "..")
	recorded, err := filepath.Glob(filepath.Join(dir, "verify", "*.json"))
	require.NoError(t, err)
	require.NotEmpty(t, recorded)
	for _, file := range recorded {
		name := strings.TrimSuffix(filepath.Base(file), ".json")
		t.Run(name, func(t *testing.T) {
			raw, err := os.ReadFile(file)
			require.NoError(t, err)
			var then struct {
				Verdict    string `json:"verdict"`
				Extensions []struct {
					Kind     string   `json:"kind"`
					Findings []string `json:"findings"`
				} `json:"extensions"`
			}
			require.NoError(t, json.Unmarshal(raw, &then))
			var want []string
			for _, e := range then.Extensions {
				if e.Kind == HistorySelectionExtension {
					want = e.Findings
				}
			}
			verdict, _, findings, _ := verifyHistory(t, filepath.Join(dir, name+".bundle.json"))
			assert.Equal(t, then.Verdict, verdict)
			assert.Equal(t, append([]string{}, want...), append([]string{}, findings...))
		})
	}
}

// No flag's help prints a quoted command as the name of its value
// ("--deal deal list", evidencebook#2715); a one-word name stays.
func TestNoFlagHelpNamesItsValueAsACommand(t *testing.T) {
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		c.LocalFlags().VisitAll(func(f *pflag.Flag) {
			name, _ := pflag.UnquoteUsage(f)
			assert.NotContains(t, name, " ", "%s --%s", c.CommandPath(), f.Name)
		})
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(DealGroup())
	out, err := invoke(t, "", "--profile", "deal", "deal", "history", "--help")
	require.NoError(t, err)
	assert.Contains(t, out, "A picked deal id from 'deal list'")
	assert.NotContains(t, out, "--deal deal list")
}

// `deal history --help` says what an x-deal-v1 pick carries, what it refuses
// and which command checks a History.
func TestDealHistoryHelpNamesV1Picks(t *testing.T) {
	dealFixture(t)
	out, err := invoke(t, "", "--profile", "deal", "deal", "history", "--help")
	require.NoError(t, err)
	for _, want := range []string{
		"An x-deal-v1 deal is carried as its deal book's withheld form",
		"A paid deal's copy, x-deal-v0 or x-deal-v1, also carries each payment's amount and payment reference",
		"unless you pass --with-payments. Tell the holder what the file would carry, and pass --with-payments only after they say yes.",
		"A deal whose payment reference names a shop (a merchant order: the shop's domain and order number) is refused",
		"--audience keep is your own copy and carries the payments",
		"--audience keep takes no x-deal-v1 deal",
		"`capsulectl deal verify --bundle FILE`",
	} {
		assert.Contains(t, out, want)
	}
}

// A History onto a file that exists is refused by name, before anything is
// sealed (evidencebook#2781).
func TestDealHistoryOntoAnExistingFileSealsNothing(t *testing.T) {
	dealID := stickerDeal(t, "card", false)
	path := filepath.Join(t.TempDir(), "exists.json")
	require.NoError(t, os.WriteFile(path, []byte("keep"), 0o600))
	// Every row of every table: the store gains nothing.
	count := func() (n int) {
		withSession(t, func(s *dealSession) {
			rows, err := s.db.QueryContext(t.Context(), `SELECT name FROM sqlite_master WHERE type='table'`)
			require.NoError(t, err)
			var tables []string
			for rows.Next() {
				var name string
				require.NoError(t, rows.Scan(&name))
				tables = append(tables, name)
			}
			require.NoError(t, rows.Close())
			require.NotEmpty(t, tables)
			for _, name := range tables {
				var c int
				require.NoError(t, s.db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM "`+name+`"`).Scan(&c))
				n += c
			}
		})
		return n
	}
	before := count()
	_, err := invoke(t, "", "--profile", "deal", "deal", "history", "--to", "Sam", "--deal", dealID, "--with-payments", "--out", path)
	require.ErrorIs(t, err, cli.ErrInput)
	assert.ErrorContains(t, err, path+" already exists. Give --out the name of a file that doesn't exist yet.")
	assert.Equal(t, before, count())
	assert.Equal(t, "keep", string(mustRead(t, path)))
}
