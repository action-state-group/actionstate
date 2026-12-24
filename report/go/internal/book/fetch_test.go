package book

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	report "github.com/action-state-group/actionstate/report/go"
	"github.com/action-state-group/agent-action-capsule/go/evidencerequest"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	store "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fetchOmitted asks endpoint for caseA from the page's bundle as the holder
// discloses it with caseA's bundle left out by its commitment
// (`disclose --payloads selected --withhold-payload`). The page over such a
// bundle is built once evidencebook#2102's page change lands; fetch reads the
// page's embedded bundle, so the path from here on is the same.
func fetchOmitted(t *testing.T, cp casePage, endpoint string, allowPrivate bool, responderKey string) (fetchResult, bool, bool, error) {
	t.Helper()
	return fetchOmittedWith(t, cp, endpoint, fetchSelection{cases: []string{caseA}}, allowPrivate, responderKey)
}

// fetchOmittedWith is fetchOmitted with a selection.
func fetchOmittedWith(t *testing.T, cp casePage, endpoint string, sel fetchSelection, allowPrivate bool, responderKey string) (fetchResult, bool, bool, error) {
	t.Helper()
	trusted, err := trustBundle(cp.partial, cp.checkpointKey)
	require.NoError(t, err)
	origin, err := url.Parse(endpoint)
	require.NoError(t, err)
	keys := evidencebook.ResponderKeys{Signer: responderKey, Checkpoint: cp.checkpointKey}
	return fetchCases(context.Background(), trusted, sel, origin, allowPrivate, keys, nil)
}

// partialBundle is the page's Result disclosed with the named cases' bundles
// left out by their commitments.
func partialBundle(t *testing.T, cp casePage, cases ...string) []byte {
	t.Helper()
	full, err := trustPage(mustRead(t, cp.page), cp.checkpointKey)
	require.NoError(t, err)
	args := []string{"disclose", "--profile", cp.p.Name, "--root", cp.root, "--payloads", "selected"}
	for _, pc := range full.cases {
		if slices.Contains(cases, pc.entry.Case) {
			args = append(args, "--withhold-payload", pc.entry.Record)
		}
	}
	path := filepath.Join(t.TempDir(), "partial.json")
	out, err := invoke(t, "", append(args, "--out", path)...)
	require.NoError(t, err, out)
	return mustRead(t, path)
}

// relay stands between fetch and serve, as a holder's proxy does: its manifest
// sends requests to the relay, which hands each reply to change before fetch
// reads it.
func relay(t *testing.T, backend *httptest.Server, change func(request, reply []byte) []byte) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var resp *http.Response
		var err error
		if r.Method == http.MethodGet {
			resp, err = http.Get(backend.URL + r.URL.Path)
		} else {
			resp, err = http.Post(backend.URL+r.URL.Path, r.Header.Get("Content-Type"), bytes.NewReader(body))
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer func() { _ = resp.Body.Close() }()
		reply, _ := io.ReadAll(resp.Body)
		if r.Method == http.MethodPost {
			reply = change(body, reply)
		} else {
			reply = bytes.Replace(reply, []byte(backend.URL), []byte("http://"+r.Host), 1)
		}
		w.Header().Set("Content-Type", resp.Header.Get("Content-Type"))
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(reply)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// editReply decodes a reply, edits its members and encodes it again.
func editReply(t *testing.T, reply []byte, edit func(map[string]any)) []byte {
	t.Helper()
	var m map[string]any
	require.NoError(t, json.Unmarshal(reply, &m))
	edit(m)
	out, err := json.Marshal(m)
	require.NoError(t, err)
	return out
}

// flip changes the first character of a text member.
func flip(s string) string {
	if strings.HasPrefix(s, "a") {
		return "b" + s[1:]
	}
	return "a" + s[1:]
}

// TestAFetchChecksCarriedCasesWithoutAsking: carried cases are checked from
// the page, by --all or by name, and nothing is sent.
func TestAFetchChecksCarriedCasesWithoutAsking(t *testing.T) {
	cp := sealedCasePage(t)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { hits.Add(1) }))
	t.Cleanup(srv.Close)
	for _, sel := range [][]string{{"--all"}, {"--page-case", caseA}} {
		got, err := runFetch(t, cp, srv.URL, append([]string{"--allow-private-network"}, sel...)...)
		require.NoError(t, err, sel)
		assert.Equal(t, fetchCarried, lineOf(t, got, caseA).Line, sel)
		assert.Equal(t, fetchCarried, lineOf(t, got, caseB).Line, sel)
	}
	assert.Zero(t, hits.Load())
}

// TestAFetchStopsOnAWrongCheckpointKey: a page not anchored under the key
// given is refused before anything is sent.
func TestAFetchStopsOnAWrongCheckpointKey(t *testing.T) {
	cp := sealedCasePage(t)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { hits.Add(1) }))
	t.Cleanup(srv.Close)
	cp.checkpointKey = cp.responderKey
	_, err := runFetch(t, cp, srv.URL, "--allow-private-network", "--page-case", caseA)
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, err.Error(), "not anchored under --checkpoint-key")
	assert.Zero(t, hits.Load(), "nothing is sent")
}

// TestAFetchedReplyThatFailsIsNeverARefusal: a wrong responder key, a
// tampered artifact, an envelope for another case and a broken signature
// each read as a reply that failed verification.
func TestAFetchedReplyThatFailsIsNeverARefusal(t *testing.T) {
	cp := sealedCasePage(t)
	backend := serveCases(t, cp.p, cp.page)
	other := payloadRequest(t, cp.sealed.Cases[1].Record, pinOf(t, cp))

	got, failed, _, err := fetchOmitted(t, cp, backend.URL, true, cp.checkpointKey)
	require.NoError(t, err)
	assert.True(t, failed)
	assert.Equal(t, fetchUnverified, lineOf(t, got, caseA).Line, "a wrong responder key fails after the reply")

	for name, change := range map[string]func(request, reply []byte) []byte{
		"tampered artifact": func(_, reply []byte) []byte {
			return editReply(t, reply, func(m map[string]any) {
				raw, err := base64.RawURLEncoding.DecodeString(m["artifact"].(string))
				require.NoError(t, err)
				m["artifact"] = base64.RawURLEncoding.EncodeToString(bytes.Replace(raw, []byte(`"`), []byte(`'`), 1))
			})
		},
		"another case's envelope": func(_, _ []byte) []byte {
			resp, err := http.Post(backend.URL+serveRequestPath, evidencebook.MediaTypeJSON, bytes.NewReader(other))
			require.NoError(t, err)
			defer func() { _ = resp.Body.Close() }()
			raw, err := io.ReadAll(resp.Body)
			require.NoError(t, err)
			return raw
		},
		"broken signature": func(_, reply []byte) []byte {
			return editReply(t, reply, func(m map[string]any) { m["sig"] = flip(m["sig"].(string)) })
		},
	} {
		got, failed, _, err := fetchOmitted(t, cp, relay(t, backend, change).URL, true, cp.responderKey)
		require.NoError(t, err, name)
		assert.True(t, failed, name)
		assert.Equal(t, fetchUnverified, lineOf(t, got, caseA).Line, name)
	}
}

// TestAFetchedCaseThatFailsItsCheck: a fetched case whose set check finds
// something is "fetched, failed" with the finding, a carried one "carried,
// failed"; a finding no printed line shows (of the set, or of a case neither
// carried nor fetched) is kept and fails the fetch on its own.
func TestAFetchedCaseThatFailsItsCheck(t *testing.T) {
	trusted := trustedPage{cases: []pageCase{
		{entry: report.CaseSetEntry{Case: caseA, Record: "ra"}},
		{entry: report.CaseSetEntry{Case: caseB, Record: "rb"}, payload: []byte("{}")},
		{entry: report.CaseSetEntry{Case: "c", Record: "rc"}},
		{entry: report.CaseSetEntry{Case: "d", Record: "rd"}},
	}}
	fresh := func() []fetchCase {
		return []fetchCase{{Case: caseA, Record: "ra"}, {Case: caseB, Record: "rb"}, {Case: "c", Record: "rc"}, {Case: "d", Record: "rd", Line: fetchNotChecked}}
	}
	coverage := report.CaseSetCoverage{
		Cases: []report.CaseLine{
			{Case: caseA, Record: "ra", Fetched: true, Findings: []string{"case a: outside the period"}},
			{Case: caseB, Record: "rb", Findings: []string{"case b: root"}},
			{Case: "c", Record: "rc", Fetched: true},
			{Case: "d", Record: "rd", NotCarried: true, Findings: []string{"case d is not cited by any claim"}},
		},
		Findings: []string{"case a: outside the period", "case b: root", "case d is not cited by any claim", "the Result reads backfill-only"},
	}
	got, rest := caseLines(trusted, fresh(), map[string][]byte{"ra": {}, "rc": {}}, coverage)
	assert.Equal(t, fetchFailed, got[0].Line)
	assert.Equal(t, "case a: outside the period", got[0].Detail)
	assert.Equal(t, fetchCarriedBad, got[1].Line)
	assert.Equal(t, fetchChecked, got[2].Line)
	assert.Equal(t, fetchNotChecked, got[3].Line)
	assert.Equal(t, []string{"case d is not cited by any claim", "the Result reads backfill-only"}, rest, "no finding is lost")

	// A finding of no printed line alone fails the fetch.
	clean := report.CaseSetCoverage{Cases: coverage.Cases[2:3], Findings: []string{"the Result reads backfill-only"}}
	failed, _ := fetchOutcome(fetchResult{Cases: []fetchCase{{Line: fetchChecked}}}, clean, trustedPage{cases: trusted.cases[2:3]}, fetchSelection{all: true})
	assert.True(t, failed)

	// A fetched bundle the set check does not mark fetched (not the one the
	// commitment names) is never "checked".
	coverage.Cases[2].Fetched = false
	got, _ = caseLines(trusted, fresh(), map[string][]byte{"rc": {}}, coverage)
	assert.Equal(t, fetchFailed, got[2].Line)
}

// TestAFetchMatchesASetListingOneRecordTwice: each occurrence gets its own
// line from the check, in the set's order, not the last one's.
func TestAFetchMatchesASetListingOneRecordTwice(t *testing.T) {
	trusted := trustedPage{cases: []pageCase{
		{entry: report.CaseSetEntry{Case: caseA, Record: "r"}, payload: []byte("{}")},
		{entry: report.CaseSetEntry{Case: caseA, Record: "r"}, payload: []byte("{}")},
	}}
	coverage := report.CaseSetCoverage{
		Cases:    []report.CaseLine{{Case: caseA, Record: "r"}, {Case: caseA, Record: "r", Findings: []string{"case a is listed twice"}}},
		Findings: []string{"case a is listed twice"},
	}
	got, rest := caseLines(trusted, make([]fetchCase, 2), nil, coverage)
	assert.Equal(t, fetchCarried, got[0].Line)
	assert.Equal(t, fetchCarriedBad, got[1].Line)
	assert.Empty(t, rest)
}

// TestAFetchOfAllChecksEveryCase: --all fetches the case the bundle leaves
// out and checks the carried one from the page.
func TestAFetchOfAllChecksEveryCase(t *testing.T) {
	cp := sealedCasePage(t)
	srv := serveCases(t, cp.p, cp.page)
	got, failed, open, err := fetchOmittedWith(t, cp, srv.URL, fetchSelection{all: true}, true, cp.responderKey)
	require.NoError(t, err)
	assert.False(t, failed)
	assert.False(t, open)
	assert.Equal(t, fetchChecked, lineOf(t, got, caseA).Line, lineOf(t, got, caseA).Detail)
	assert.Equal(t, fetchCarried, lineOf(t, got, caseB).Line)
	assert.Empty(t, got.Findings)
}

// TestAFetchShowsASignedRefusal: once the stranger budget is spent, the
// holder's signed refusal is shown as refused, with its reason.
func TestAFetchShowsASignedRefusal(t *testing.T) {
	cp := sealedCasePage(t)
	out, err := invoke(t, "", "policy", "adopt", "--profile", cp.p.Name, "--holder", "person")
	require.NoError(t, err, out)
	srv := serveCases(t, cp.p, cp.page)
	pin := pinOf(t, cp)
	for range 1000 {
		if ask(t, srv, cp, cp.sealed.Cases[0].Record, pin).Refusal != nil {
			break
		}
	}
	got, failed, open, err := fetchOmitted(t, cp, srv.URL, true, cp.responderKey)
	require.NoError(t, err)
	assert.False(t, failed)
	assert.True(t, open)
	line := lineOf(t, got, caseA)
	assert.Equal(t, fetchRefused, line.Line)
	assert.NotEmpty(t, line.Detail)
}

// TestAFetchShowsWhyTheHolderRefuses: the note on a refusal is shown, quoted
// and cut, and said to be unchecked, since the signature covers the reason.
func TestAFetchShowsWhyTheHolderRefuses(t *testing.T) {
	cp := sealedCasePage(t)
	key, err := cli.PrivateKey(cp.p.Signing)
	require.NoError(t, err)
	signer, err := evidencebook.NewEd25519Signer(key)
	require.NoError(t, err)
	for name, c := range map[string]struct{ note, shown string }{
		"none":    {"", ""},
		"a note":  {"profiles supported: evidence-interop/1", `; the holder adds, unchecked: "profiles supported: evidence-interop/1"`},
		"control": {"a\nb\x1b[2J", `; the holder adds, unchecked: "a\nb\x1b[2J"`},
		"long":    {strings.Repeat("x", fetchNoteMax+1), `; the holder adds, unchecked: "` + strings.Repeat("x", fetchNoteMax) + `…"`},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", evidencebook.MediaTypeJSON)
			if r.URL.Path == serveManifestPath {
				_, _ = w.Write([]byte(`{"bindings":["http"],"request_url":"` + serveRequestPath + `"}`))
				return
			}
			raw, _ := io.ReadAll(r.Body)
			sum := sha256.Sum256(raw)
			refusal, err := evidencebook.Refusal{RequestDigest: hex.EncodeToString(sum[:]), Reason: evidencebook.ReasonRequestMalformed,
				IssuedAt: evidencerequest.ProfileTime(time.Now().UTC()), KeyID: evidencebook.KeyID(signer), Detail: c.note}.Sign(r.Context(), signer)
			if err == nil {
				err = json.NewEncoder(w).Encode(refusal.Value())
			}
			if err != nil {
				t.Error(err)
			}
		}))
		t.Cleanup(srv.Close)
		got, _, _, err := fetchOmitted(t, cp, srv.URL, true, cp.responderKey)
		require.NoError(t, err, name)
		line := lineOf(t, got, caseA)
		assert.Equal(t, fetchRefused, line.Line, name)
		assert.Equal(t, "this book can't answer this version, evidence-interop/3 (request_malformed)"+c.shown, line.Detail, name)
	}
}

// TestWhatIsNotAReplyIsNoAnswer: an HTTP error, another media type, a 200
// error object, a redirect, a dropped connection and a manifest that cannot
// be read each read as no answer, never refused and never failed.
func TestWhatIsNotAReplyIsNoAnswer(t *testing.T) {
	cp := sealedCasePage(t)
	manifest, err := json.Marshal(map[string]any{"request_url": serveRequestPath, "bindings": []string{"http"}})
	require.NoError(t, err)
	for name, answer := range map[string]http.HandlerFunc{
		"HTTP 500": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) },
		"another media": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("{}"))
		},
		"a 200 error object": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", evidencebook.MediaTypeJSON)
			_, _ = w.Write([]byte(`{"error":"unavailable"}`))
		},
		"a redirect": func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/elsewhere", http.StatusFound) },
		"dropped connect": func(w http.ResponseWriter, _ *http.Request) {
			conn, _, _ := w.(http.Hijacker).Hijack()
			_ = conn.Close()
		},
		"no manifest": nil,
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == serveManifestPath {
				if answer == nil {
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
				w.Header().Set("Content-Type", evidencebook.MediaTypeJSON)
				_, _ = w.Write(manifest)
				return
			}
			answer(w, r)
		}))
		got, failed, open, err := fetchOmitted(t, cp, srv.URL, true, cp.responderKey)
		srv.Close()
		require.NoError(t, err, name)
		assert.False(t, failed, name)
		assert.True(t, open, name)
		assert.Equal(t, fetchNoAnswer, lineOf(t, got, caseA).Line, name)
		assert.Equal(t, fetchCarried, lineOf(t, got, caseB).Line, name)
	}
}

// TestAFetchReadsAReplyUpToTheLimit: a reply of exactly MaxReplyBytes is
// read, one byte more is refused as too large.
func TestAFetchReadsAReplyUpToTheLimit(t *testing.T) {
	for _, size := range []int{store.MaxReplyBytes, store.MaxReplyBytes + 1} {
		body := append([]byte(`{"reason":"`), bytes.Repeat([]byte("x"), size-len(`{"reason":""}`))...)
		body = append(body, `"}`...)
		require.Len(t, body, size)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", evidencebook.MediaTypeJSON)
			_, _ = w.Write(body)
		}))
		ex := httpExchange(context.Background(), srv.Client(), http.MethodPost, srv.URL, []byte("{}"))
		srv.Close()
		if size == store.MaxReplyBytes {
			require.NoError(t, ex.err)
			assert.Len(t, ex.body, size)
		} else {
			require.ErrorIs(t, ex.err, errTooLarge)
		}
	}
}

// TestAFetchReachesPrivateHostsOnlyWhenAllowed: plain http is refused and
// loopback is not reached unless --allow-private-network; a manifest that
// points at plain http is refused the same way.
func TestAFetchReachesPrivateHostsOnlyWhenAllowed(t *testing.T) {
	cp := sealedCasePage(t)
	srv := serveCases(t, cp.p, cp.page)
	_, err := runFetch(t, cp, srv.URL, "--page-case", caseA)
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, err.Error(), "plain http")

	tls := httptest.NewTLSServer(http.NotFoundHandler())
	t.Cleanup(tls.Close)
	got, _, open, err := fetchOmitted(t, cp, tls.URL, false, cp.responderKey)
	require.NoError(t, err)
	assert.True(t, open)
	assert.Equal(t, fetchNoAnswer, lineOf(t, got, caseA).Line)
	assert.Contains(t, lineOf(t, got, caseA).Detail, "not a public address")

	for _, addr := range []string{"127.0.0.1:443", "10.1.2.3:443", "100.64.0.1:443", "[::1]:443", "169.254.1.1:443"} {
		assert.Error(t, publicOnly("tcp", addr, nil), addr)
	}
	assert.NoError(t, publicOnly("tcp", "93.184.216.34:443", nil))

	pointsAtHTTP := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", evidencebook.MediaTypeJSON)
		_, _ = w.Write([]byte(`{"bindings":["http"],"request_url":"http://10.0.0.1/ask"}`))
	}))
	t.Cleanup(pointsAtHTTP.Close)
	origin, err := url.Parse(pointsAtHTTP.URL)
	require.NoError(t, err)
	_, err = discoverRequestURL(context.Background(), pointsAtHTTP.Client(), origin, false)
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, err.Error(), "the manifest's request_url is plain http")
}

// TestAFetchAsksOnlyForListedCases: an id the page does not list is refused
// before anything is sent.
func TestAFetchAsksOnlyForListedCases(t *testing.T) {
	cp := sealedCasePage(t)
	_, err := runFetch(t, cp, "https://holder.example", "--page-case", "no-such-case")
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, err.Error(), "not a case this page lists")
}

// TestServeRefusesAnInvalidPolicyAtStart: a policy the store would refuse to
// answer under stops serve (and respond) before anything is answered.
func TestServeRefusesAnInvalidPolicyAtStart(t *testing.T) {
	cp := sealedCasePage(t)
	path := filepath.Join(t.TempDir(), "policy.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"record_at_completion":"sometimes","history_segments":"deny","adjudications":"deny"}`), 0o600))
	_, err := loadAnswerSetup(cp.p, path)
	require.ErrorIs(t, err, cli.ErrInput)
}

// TestServeDrainsAnswersBeforeItStops: stopping serve cancels the answers
// in flight and returns only after each has returned, so the book is never
// released under one. An answer that waits on its context (as one waiting
// for the book does) would hold a shutdown with a deadline until that
// deadline, then be left running.
func TestServeDrainsAnswersBeforeItStops(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	started := make(chan struct{})
	var finished atomic.Bool
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
		time.Sleep(100 * time.Millisecond)
		finished.Store(true)
	})
	ctx, cancel := context.WithCancel(context.Background())
	returned := make(chan error, 1)
	go func() { returned <- runCaseServer(ctx, ln, h) }()
	answered := make(chan error, 1)
	go func() {
		resp, err := http.Get("http://" + ln.Addr().String() + "/")
		if err == nil {
			_ = resp.Body.Close()
		}
		answered <- err
	}()
	<-started
	cancel()
	select {
	case err := <-returned:
		require.NoError(t, err)
		assert.True(t, finished.Load(), "serve returned before the answer in flight did")
	case <-time.After(3 * time.Second):
		t.Fatal("serve did not cancel the answer in flight")
	}
	<-answered
}

// TestServeQueuedAnswerGivesUpWhenStopped: an answer waiting for its turn
// returns 503 once its context ends, instead of waiting for the answer
// ahead of it.
func TestServeQueuedAnswerGivesUpWhenStopped(t *testing.T) {
	s, err := newCaseServer(func(context.Context, evidencebook.Message, evidencebook.RespondOptions) (evidencebook.Reply, evidencebook.Record, error) {
		t.Fatal("a queued answer was answered")
		return evidencebook.Reply{}, evidencebook.Record{}, nil
	}, evidencebook.RespondOptions{}, "https://cases.example.com")
	require.NoError(t, err)
	s.turn <- struct{}{} // another answer holds the turn
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := httptest.NewRequestWithContext(ctx, http.MethodPost, serveRequestPath, strings.NewReader("{}"))
	r.Header.Set("Content-Type", evidencebook.MediaTypeJSON)
	w := httptest.NewRecorder()
	done := make(chan struct{})
	go func() { s.ServeHTTP(w, r); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("a queued answer waited past its context")
	}
	assert.Equal(t, http.StatusServiceUnavailable, w.Code)

	// With the turn free, an answer whose context has already ended still
	// does not answer, whichever ready case select picks; and it returns
	// the turn.
	<-s.turn
	for range 50 {
		w := httptest.NewRecorder()
		r := httptest.NewRequestWithContext(ctx, http.MethodPost, serveRequestPath, strings.NewReader("{}"))
		r.Header.Set("Content-Type", evidencebook.MediaTypeJSON)
		s.ServeHTTP(w, r)
		require.Equal(t, http.StatusServiceUnavailable, w.Code)
	}
	assert.Empty(t, s.turn, "the turn is returned")
}

// failingListener accepts one connection, then fails once released.
type failingListener struct {
	net.Listener
	accepted atomic.Int32
	fail     chan struct{}
}

func (l *failingListener) Accept() (net.Conn, error) {
	if l.accepted.Add(1) == 1 {
		return l.Listener.Accept()
	}
	<-l.fail
	return nil, io.ErrUnexpectedEOF
}

// TestServeDrainsWhenTheListenerFails: a listener that fails ends serve the
// same way a stop does: answers are cancelled and waited for before serve
// returns and the book is released.
func TestServeDrainsWhenTheListenerFails(t *testing.T) {
	inner, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	ln := &failingListener{Listener: inner, fail: make(chan struct{})}
	started := make(chan struct{})
	var finished atomic.Bool
	h := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
		time.Sleep(100 * time.Millisecond)
		finished.Store(true)
	})
	returned := make(chan error, 1)
	go func() { returned <- runCaseServer(context.Background(), ln, h) }()
	go func() {
		if resp, err := http.Get("http://" + inner.Addr().String() + "/"); err == nil {
			_ = resp.Body.Close()
		}
	}()
	<-started
	close(ln.fail)
	select {
	case err := <-returned:
		require.ErrorIs(t, err, io.ErrUnexpectedEOF)
		assert.True(t, finished.Load(), "serve returned before the answer in flight did")
	case <-time.After(3 * time.Second):
		t.Fatal("serve did not cancel the answer in flight")
	}
}

// TestAFetchChecksTheSetBeforeAsking: a bundle whose case set does not
// check is refused before anything is sent.
func TestAFetchChecksTheSetBeforeAsking(t *testing.T) {
	cp := sealedCasePage(t)
	trusted, err := trustBundle(cp.partial, cp.checkpointKey)
	require.NoError(t, err)
	var carried []byte
	for _, pc := range trusted.cases {
		if pc.payload != nil {
			carried = pc.payload
		}
	}
	require.NotNil(t, carried)
	trusted.bundle = carried // a case's own bundle: verified, but not a Result over a case set
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { hits.Add(1) }))
	t.Cleanup(srv.Close)
	origin, err := url.Parse(srv.URL)
	require.NoError(t, err)
	_, _, _, err = fetchCases(context.Background(), trusted, fetchSelection{all: true}, origin, true,
		evidencebook.ResponderKeys{Signer: cp.responderKey, Checkpoint: cp.checkpointKey}, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "nothing is fetched")
	assert.Zero(t, hits.Load(), "nothing is sent")
}

// TestAFetchStoppedByTheSetKeepsWhatItChecked: a set check before asking that
// finds something no line shows stops the fetch, keeps the carried cases'
// lines, a carried failure included, and every finding, each once per case
// that states it.
func TestAFetchStoppedByTheSetKeepsWhatItChecked(t *testing.T) {
	trusted := trustedPage{cases: []pageCase{
		{entry: report.CaseSetEntry{Case: caseA, Record: "ra"}, payload: []byte("{}")},
		{entry: report.CaseSetEntry{Case: caseA, Record: "rb"}},
		{entry: report.CaseSetEntry{Case: caseB, Record: "rc"}, payload: []byte("{}")},
	}}
	lines := []fetchCase{{Case: caseA, Record: "ra"}, {Case: caseA, Record: "rb"}, {Case: caseB, Record: "rc"}}
	same := "case a is not cited by any claim"
	coverage := report.CaseSetCoverage{
		Cases: []report.CaseLine{
			{Case: caseA, Record: "ra", Findings: []string{same}},
			{Case: caseA, Record: "rb", NotCarried: true, Findings: []string{same}},
			{Case: caseB, Record: "rc"},
		},
		Findings: []string{same, same, "the Result reads backfill-only"},
	}
	got, rest := preflightLines(trusted, lines, coverage)
	assert.Equal(t, fetchCarriedBad, got[0].Line, "a carried failure is kept")
	assert.Equal(t, fetchNotChecked, got[1].Line)
	assert.Equal(t, fetchCarried, got[2].Line)
	assert.Equal(t, []string{same, "the Result reads backfill-only"}, rest, "the not-carried case's own copy of the finding is kept")
}

// An ML-DSA store's page is fetched from only under the record key the
// caller was given (actionstate#2213).
func TestReportFetchChecksAnMLDSAPageUnderTheCandidateKey(t *testing.T) {
	cp := sealedCasePageKeyed(t, "ml-dsa-65")
	// The holder answers nothing here: what is checked is the page itself.
	srv := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(srv.Close)
	args := []string{"report", "fetch", "--page", cp.page, "--checkpoint-key", cp.checkpointKey, "--responder-key", cp.responderKey,
		"--endpoint", srv.URL, "--all", "--allow-private-network"}
	out, err := invoke(t, "", args...)
	require.Error(t, err, out)
	assert.Contains(t, err.Error(), "signature could not be checked")

	keys, err := cli.ParseCOSEKeys(cp.p.TrustedCOSEKeys)
	require.NoError(t, err)
	raw, err := hex.DecodeString(coseKeyHex(t, keys[0].Pub))
	require.NoError(t, err)
	keyFile := filepath.Join(t.TempDir(), "record-key.cbor")
	require.NoError(t, os.WriteFile(keyFile, raw, 0o600))
	out, err = invoke(t, "", append(args, "--candidate-key-file", keyFile)...)
	require.NoError(t, err, out)
	assert.Contains(t, out, "carried, checked here")
}
