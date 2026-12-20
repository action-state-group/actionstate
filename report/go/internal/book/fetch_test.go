package book

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	store "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/evidencebook"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// relay stands between fetch and serve: it passes the manifest through and
// hands each request's reply to change before fetch reads it.
func relay(t *testing.T, backend *httptest.Server, change func(request, reply []byte) []byte) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		resp, err := http.Post(backend.URL+r.URL.Path, r.Header.Get("Content-Type"), bytes.NewReader(body))
		if r.Method == http.MethodGet {
			resp, err = http.Get(backend.URL + r.URL.Path)
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer func() { _ = resp.Body.Close() }()
		reply, _ := io.ReadAll(resp.Body)
		if r.Method == http.MethodPost {
			reply = change(body, reply)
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

// TestAFetchDoesNotAskForCarriedCases: --all asks only the cases the page
// does not carry; a page that carries them all asks nothing.
func TestAFetchDoesNotAskForCarriedCases(t *testing.T) {
	cp := sealedCasePage(t)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { hits.Add(1) }))
	t.Cleanup(srv.Close)
	got, err := runFetch(t, cp, srv.URL, "--allow-private-network", "--all")
	require.NoError(t, err)
	assert.Equal(t, fetchCarried, lineOf(t, got, caseA).Line)
	assert.Equal(t, fetchCarried, lineOf(t, got, caseB).Line)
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

	wrongKey := cp
	wrongKey.responderKey = cp.checkpointKey
	got, err := runFetch(t, wrongKey, backend.URL, "--allow-private-network", "--page-case", caseA)
	require.Error(t, err)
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
		got, err := runFetch(t, cp, relay(t, backend, change).URL, "--allow-private-network", "--page-case", caseA)
		require.Error(t, err, name)
		assert.Equal(t, fetchUnverified, lineOf(t, got, caseA).Line, name)
	}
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
	got, err := runFetch(t, cp, srv.URL, "--allow-private-network", "--page-case", caseA)
	require.ErrorIs(t, err, cli.ErrPartial)
	line := lineOf(t, got, caseA)
	assert.Equal(t, fetchRefused, line.Line)
	assert.NotEmpty(t, line.Detail)
}

// TestWhatIsNotAReplyIsNoAnswer: an HTTP error, another media type, a
// redirect and a dropped connection each read as no answer, never refused.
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
		"a redirect": func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/elsewhere", http.StatusFound) },
		"dropped connect": func(w http.ResponseWriter, _ *http.Request) {
			conn, _, _ := w.(http.Hijacker).Hijack()
			_ = conn.Close()
		},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == serveManifestPath {
				w.Header().Set("Content-Type", evidencebook.MediaTypeJSON)
				_, _ = w.Write(manifest)
				return
			}
			answer(w, r)
		}))
		got, err := runFetch(t, cp, srv.URL, "--allow-private-network", "--page-case", caseA)
		srv.Close()
		require.ErrorIs(t, err, cli.ErrPartial, name)
		assert.Equal(t, fetchNoAnswer, lineOf(t, got, caseA).Line, name)
	}
}

// TestAFetchReadsAReplyUpToTheLimit: a reply of exactly MaxReplyBytes is
// read (and fails verification on its own), one byte more is refused as
// too large; neither is a refusal.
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

// TestAFetchReachesPrivateHostsOnlyWhenAllowed: plain http and loopback are
// refused unless --allow-private-network; a manifest that points at plain
// http is refused the same way.
func TestAFetchReachesPrivateHostsOnlyWhenAllowed(t *testing.T) {
	cp := sealedCasePage(t)
	srv := serveCases(t, cp.p, cp.page)
	_, err := runFetch(t, cp, srv.URL, "--page-case", caseA)
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, err.Error(), "plain http")

	tls := httptest.NewTLSServer(http.NotFoundHandler())
	t.Cleanup(tls.Close)
	_, err = runFetch(t, cp, tls.URL, "--page-case", caseA)
	require.ErrorIs(t, err, cli.ErrNoAnswer)
	assert.Contains(t, err.Error(), "not a public address")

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
