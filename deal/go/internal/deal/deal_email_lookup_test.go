package deal

import (
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/dns/dnsmessage"
)

// allowLookups keeps a yes to the services in use now, in the profile named
// deal where there is one.
func allowLookups(t *testing.T) {
	t.Helper()
	p, err := cli.LoadProfile("deal")
	if err != nil {
		return
	}
	hosts, _, err := lookupServices()
	require.NoError(t, err)
	answerLookups(t, p, true, hosts)
}

func answerLookups(t *testing.T, p cli.Profile, allowed bool, hosts []string) {
	t.Helper()
	db, _, err := cli.SqliteConnection(p)
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	_, err = db.ExecContext(t.Context(), emailLookupTable)
	require.NoError(t, err)
	services := strings.Join(hosts, ",")
	if services == "" {
		services = noServices
	}
	_, err = db.ExecContext(t.Context(), `INSERT OR REPLACE INTO deal_email_lookup (id, allowed, said, answered_at, services) VALUES (1,?,'yes','2026-09-27T18:00:00Z',?)`, allowed, services)
	require.NoError(t, err)
}

// neverAsked takes the fixture's yes away: a profile that never answered.
func neverAsked(t *testing.T) {
	t.Helper()
	db, _, err := cli.SqliteConnection(v1Profile(t))
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), `DROP TABLE IF EXISTS deal_email_lookup`)
	require.NoError(t, err)
	require.NoError(t, db.Close())
}

// waysOut counts every way a check of an email leaves the device: the key
// lookup, the probe of the sender's domain, and the DNS-over-HTTPS service.
type waysOut struct {
	keys, probe, doh atomic.Int32
	service          string
	records          map[string]string
	down             atomic.Bool // no lookup is answered
}

func (w *waysOut) none(t *testing.T, msg string) {
	t.Helper()
	assert.Zero(t, w.keys.Swap(0)+w.probe.Swap(0)+w.doh.Swap(0), msg)
}

func (w *waysOut) some(t *testing.T, msg string) {
	t.Helper()
	assert.NotZero(t, w.keys.Swap(0)+w.probe.Swap(0)+w.doh.Swap(0), msg)
}

func countWaysOut(t *testing.T) *waysOut {
	t.Helper()
	w := &waysOut{records: merchantRecords(t)}
	stub := newDoHStub(t, nil)
	stub.answer = func(rw http.ResponseWriter, q dnsmessage.Message) {
		w.doh.Add(1)
		stub.reply(rw, q, dnsmessage.Message{Header: dnsmessage.Header{Response: true, RCode: dnsmessage.RCodeServerFailure}, Questions: q.Questions})
	}
	w.service = strings.TrimSuffix(strings.TrimPrefix(stub.url(), "https://"), "/dns-query")
	oldProbe, oldLookup := systemProbe, dkimLookup
	t.Cleanup(func() { systemProbe, dkimLookup = oldProbe, oldLookup })
	systemProbe = func(string) ([]net.IP, error) {
		w.probe.Add(1)
		return []net.IP{net.ParseIP("93.184.216.34")}, nil
	}
	dkimLookup = func(name string) ([]string, error) {
		w.keys.Add(1)
		if txt, ok := w.records[name]; ok && !w.down.Load() {
			return []string{txt}, nil
		}
		return nil, &net.DNSError{Err: "server misbehaving", Name: name, IsTemporary: true}
	}
	return w
}

// filing runs the command that files the merchant's email, and gives what it
// printed and whether it ended as a pause.
func filing(t *testing.T, id string, more ...string) (map[string]any, bool) {
	t.Helper()
	return pausedRun(t, append([]string{"note", "--deal", id, "--kind", "evidence", "--email", filepath.Join(merchantFixture, "confirmation.eml")}, more...)...)
}

func pausedRun(t *testing.T, args ...string) (map[string]any, bool) {
	t.Helper()
	out, err := invoke(t, "", append([]string{"--profile", "deal", "deal"}, args...)...)
	if err != nil {
		require.ErrorIs(t, err, cli.ErrPaused, out)
	}
	return decodeOut(t, out), err != nil
}

func tickWaiting(t *testing.T) []any {
	t.Helper()
	emails, _ := dealRun(t, "tick")["merchant_emails"].(map[string]any)
	if emails == nil {
		return nil
	}
	require.NotContains(t, emails, "error")
	waiting, _ := emails["waiting"].([]any)
	return waiting
}

func lookupAnswer(t *testing.T, allow, said, services string) {
	t.Helper()
	dealRun(t, "email-lookup", "--allow", allow, "--said", said, "--services", services)
}

// Filing a seller's email asks the person first: nothing is looked up or kept
// before a yes, a no holds, and a later yes files it.
func TestFilingAnEmailAsksBeforeItLooksUpTheSender(t *testing.T) {
	dealFixture(t)
	setDealClock(t, "2026-10-03T21:00:00Z")
	id := openMerchantDeal(t)
	w := countWaysOut(t)
	neverAsked(t)

	asked, paused := filing(t, id)
	assert.True(t, paused)
	w.none(t, "no answer yet")
	assert.Equal(t, reasonLookupNotAsked, asked["reason_code"])
	assert.Contains(t, asked["say"], "It asks the lookup service this device already uses, or "+w.service+"'s when that one can't answer.")
	assert.Contains(t, asked["next"], "email-lookup --allow yes --services '"+w.service+"'")

	lookupAnswer(t, "no", "rather not", w.service)
	first, paused := filing(t, id)
	assert.True(t, paused)
	again, _ := filing(t, id)
	assert.Equal(t, first, again, "the same line each time")
	assert.Equal(t, words("say.email.lookup_refused"), first["say"])
	assert.Equal(t, reasonLookupRefused, first["reason_code"])
	w.none(t, "after a no")

	lookupAnswer(t, "yes", "fine, look it up", w.service)
	got, paused := filing(t, id)
	assert.False(t, paused)
	assert.Equal(t, "pass", got["dkim"], "the refused email is filed by the same command")
	w.some(t, "after a yes")

	lookupAnswer(t, "no", "stop that", w.service)
	_, paused = filing(t, id)
	assert.True(t, paused)
	w.none(t, "a later no stops it again")

	// The person's words stay on the device.
	records, bundle := filepath.Join(t.TempDir(), "records.json"), filepath.Join(t.TempDir(), "copy.json")
	dealRun(t, "export", "--deal", id, "--output", records)
	dealRun(t, "report", "--deal", id, "--bundle", bundle)
	for _, file := range []string{records, bundle} {
		copied, err := os.ReadFile(file)
		require.NoError(t, err)
		for _, said := range []string{"rather not", "fine, look it up", "stop that"} {
			assert.NotContains(t, string(copied), said)
		}
	}
}

// Key records the caller supplies need no lookup, so they need no yes; a no is
// a no for them too.
func TestSuppliedKeysNeedNoYesButKeepToANo(t *testing.T) {
	dealFixture(t)
	setDealClock(t, "2026-10-03T21:00:00Z")
	id := openMerchantDeal(t)
	w := countWaysOut(t)
	keys := []string{"--key-record", filepath.Join(merchantFixture, "key-record.txt")}

	neverAsked(t)
	_, paused := filing(t, id, keys...)
	assert.False(t, paused, "no answer")
	lookupAnswer(t, "yes", "yes", w.service)
	_, paused = filing(t, id, keys...)
	assert.False(t, paused, "a yes")
	lookupAnswer(t, "no", "no", w.service)
	got, paused := filing(t, id, keys...)
	assert.True(t, paused, "a no")
	assert.Equal(t, reasonLookupRefused, got["reason_code"])
	w.none(t, "supplied keys")
}

// The scheduled tick asks nobody, so it looks nothing up without a yes. The
// email an older deal holds waits, and the tick itself passes.
func TestTheTickLooksNothingUpWithoutAYes(t *testing.T) {
	dealFixture(t)
	setDealClock(t, "2026-10-03T21:00:00Z")
	id := openMerchantDeal(t)
	w := countWaysOut(t)
	w.down.Store(true)
	allowLookups(t)
	held, _ := filing(t, id)
	require.Equal(t, "deferred", held["state"])
	w.some(t, "the first try")
	w.down.Store(false)

	neverAsked(t)
	waiting := tickWaiting(t)
	require.Len(t, waiting, 1)
	assert.Equal(t, reasonLookupNotAsked, waiting[0].(map[string]any)["reason_code"])
	lookupAnswer(t, "no", "no", w.service)
	waiting = tickWaiting(t)
	require.Len(t, waiting, 1)
	assert.Equal(t, reasonLookupRefused, waiting[0].(map[string]any)["reason_code"])
	w.none(t, "the tick without a yes")

	lookupAnswer(t, "yes", "ok now", w.service)
	emails := dealRun(t, "tick")["merchant_emails"].(map[string]any)
	assert.Len(t, emails["sealed"], 1)
	w.some(t, "the tick after a yes")
}

// A no that arrives while the tick checks one email holds for the next.
func TestANoBetweenTwoHeldEmailsLeavesTheSecond(t *testing.T) {
	dealFixture(t)
	setDealClock(t, "2026-10-03T21:00:00Z")
	id := openMerchantDeal(t)
	w := countWaysOut(t)
	w.down.Store(true)
	allowLookups(t)
	for range 2 {
		held, _ := filing(t, id)
		require.Equal(t, "deferred", held["state"])
	}
	w.down.Store(false)
	lookup, p := dkimLookup, v1Profile(t)
	dkimLookup = func(name string) ([]string, error) {
		answerLookups(t, p, false, nil)
		return lookup(name)
	}
	waiting := tickWaiting(t)
	require.Len(t, waiting, 1)
	assert.Equal(t, reasonLookupRefused, waiting[0].(map[string]any)["reason_code"])
}

// A yes covers the services the question named, and no other one.
func TestAYesCoversOnlyTheServicesItWasAskedAbout(t *testing.T) {
	dealFixture(t)
	setDealClock(t, "2026-10-03T21:00:00Z")
	id := openMerchantDeal(t)
	w := countWaysOut(t)
	used := os.Getenv(dohEnv)

	t.Setenv(dohEnv, "")
	neverAsked(t)
	asked, _ := filing(t, id)
	assert.Equal(t, words("say.email.lookup_ask"), asked["say"])
	assert.Contains(t, asked["next"], "--services 'cloudflare-dns.com,dns.google,1.1.1.1,8.8.8.8'")

	// The device changes between the question and the answer.
	t.Setenv(dohEnv, used)
	lookupAnswer(t, "yes", "yes", "cloudflare-dns.com,dns.google,1.1.1.1,8.8.8.8")
	asked, paused := filing(t, id)
	assert.True(t, paused)
	assert.Equal(t, reasonLookupNotAsked, asked["reason_code"])
	assert.Contains(t, asked["say"], w.service)
	w.none(t, "a service nobody was asked about")
	assert.Equal(t, false, dealRun(t, "email-lookup")["covers_services_in_use"])

	lookupAnswer(t, "yes", "yes, that one too", w.service)
	_, paused = filing(t, id)
	assert.False(t, paused)

	// With the services turned off only the device's own is asked.
	t.Setenv(dohEnv, "off")
	neverAsked(t)
	asked, _ = filing(t, id)
	assert.Equal(t, words("say.email.lookup_ask.device_only"), asked["say"])
	assert.Contains(t, asked["next"], "--services 'none'")
	lookupAnswer(t, "yes", "yes", noServices)
	t.Setenv(dohEnv, used)
	_, paused = filing(t, id)
	assert.True(t, paused, "a service turned on later")

	t.Setenv(dohEnv, "https://a$(id).example/dns-query")
	assert.Error(t, dealRunErr(t, "email-lookup"), "a host that can't be printed in a command")
}

func TestEmailLookupKeepsOnlyAWholeAnswer(t *testing.T) {
	dealFixture(t)
	neverAsked(t)
	for name, args := range map[string][]string{
		"no services":      {"--allow", "yes", "--said", "yes"},
		"no words":         {"--allow", "yes", "--services", "none", "--said", " "},
		"another answer":   {"--allow", "maybe", "--services", "none", "--said", "hm"},
		"no answer":        {"--said", "yes"},
		"a malformed host": {"--allow", "yes", "--said", "yes", "--services", "a.example;b"},
	} {
		assert.Error(t, dealRunErr(t, append([]string{"email-lookup"}, args...)...), name)
	}
	shown := dealRun(t, "email-lookup")
	assert.Equal(t, "none", shown["answer"])
	assert.NotEmpty(t, shown["say"])
	lookupAnswer(t, "no", "no thanks", noServices)
	shown = dealRun(t, "email-lookup")
	assert.Equal(t, "no", shown["answer"])
	assert.Equal(t, "no thanks", shown["said"])
	assert.Contains(t, shown["next"], "don't ask again by yourself")
}
