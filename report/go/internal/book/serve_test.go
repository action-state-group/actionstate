package book

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/internal/plugin/recordkey"
	report "github.com/action-state-group/actionstate/report/go"
	"github.com/action-state-group/actionstate/report/viewer/go/emitter"
	"github.com/action-state-group/agent-action-capsule/go/cosekey"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	store "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// casePage is a sealed case-set page and the holder's keys.
type casePage struct {
	p             cli.Profile
	page          string
	sealed        caseSetSealResult
	checkpointKey string
	responderKey  string
	// root is the Result the page's bundle is rooted at.
	root string
	// partial is that Result disclosed with caseA's bundle left out by its
	// commitment, built before any serve holds the book.
	partial []byte
}

// sealedCasePage seals the two-case set of caseSetProfile, builds its
// Result and seals the page in the profile's own book (payloads mode none:
// the conversation text is withheld in every case bundle).
func sealedCasePage(t *testing.T) casePage {
	t.Helper()
	return sealedCasePageKeyed(t, "")
}

// sealedCasePageKeyed is sealedCasePage over a store with the given record key.
func sealedCasePageKeyed(t *testing.T, recordKey string) casePage {
	t.Helper()
	p := caseSetProfileKeyed(t, recordKey)
	sealed, err := sealSet(t, p)
	require.NoError(t, err)
	built, _, err := runResultBuild(t, p, caseSetResult(t, sealed, sealed.Cases, false))
	require.NoError(t, err)
	bundlePath := filepath.Join(t.TempDir(), "bundle.json")
	out, err := invoke(t, "", "disclose", "--profile", p.Name, "--root", built.RecordID, "--payloads", "all", "--out", bundlePath)
	require.NoError(t, err, out)
	holderKey, err := holderCheckpointKey(p)
	require.NoError(t, err)
	_, page, err := runReportBuild(t, bundlePath, "--card", "outcome", "--holder-checkpoint-key", holderKey, "--profile", p.Name, "--seal")
	require.NoError(t, err)
	signing, err := cli.PrivateKey(p.Signing)
	require.NoError(t, err)
	cp := casePage{p: p, page: page, sealed: sealed, checkpointKey: holderKey, responderKey: hex.EncodeToString(signing.Public().(ed25519.PublicKey)), root: built.RecordID}
	cp.partial = partialBundle(t, cp, caseA)
	return cp
}

// serveCases runs serve's handler for pages over the profile's book, held
// open until the test ends, as `book serve` holds it.
func serveCases(t *testing.T, p cli.Profile, pages ...string) *httptest.Server {
	t.Helper()
	ctx := context.Background()
	setup, err := loadAnswerSetup(p, "")
	require.NoError(t, err)
	opened, err := openBook(ctx, p, false)
	require.NoError(t, err)
	t.Cleanup(func() { _ = opened.release() })
	respond, opts, err := setup.answerer(opened, p, &strings.Builder{})
	require.NoError(t, err)
	for _, path := range pages {
		page, err := pageCases(ctx, opened, path, producerKeysOf(t, p))
		require.NoError(t, err)
		opts.OpenPayloads = append(opts.OpenPayloads, page.cases...)
	}
	srv := httptest.NewUnstartedServer(nil)
	server, err := newCaseServer(respond, opts, "http://"+srv.Listener.Addr().String())
	require.NoError(t, err)
	srv.Config.Handler = server
	srv.Start()
	t.Cleanup(srv.Close)
	return srv
}

func runFetch(t *testing.T, cp casePage, endpoint string, extra ...string) (fetchResult, error) {
	t.Helper()
	args := append([]string{"report", "fetch", "--page", cp.page, "--checkpoint-key", cp.checkpointKey, "--responder-key", cp.responderKey, "--endpoint", endpoint}, extra...)
	out, err := invoke(t, "", args...)
	var result fetchResult
	if strings.HasPrefix(strings.TrimSpace(out), "{") {
		require.NoError(t, json.Unmarshal([]byte(out), &result), out)
	}
	return result, err
}

func lineOf(t *testing.T, r fetchResult, caseID string) fetchCase {
	t.Helper()
	for _, c := range r.Cases {
		if c.Case == caseID {
			return c
		}
	}
	t.Fatalf("no line for %s in %+v", caseID, r)
	return fetchCase{}
}

// TestAFetchedCaseIsChecked: a case the page leaves out is fetched from the
// holder's serve and checked; a carried case is checked from the page.
func TestAFetchedCaseIsChecked(t *testing.T) {
	cp := sealedCasePage(t)
	srv := serveCases(t, cp.p, cp.page)
	got, failed, open, err := fetchOmitted(t, cp, srv.URL, true, cp.responderKey)
	require.NoError(t, err)
	assert.False(t, failed)
	assert.False(t, open)
	assert.Equal(t, fetchChecked, lineOf(t, got, caseA).Line, lineOf(t, got, caseA).Detail)
	assert.Equal(t, fetchCarried, lineOf(t, got, caseB).Line)
}

// pinOf is the checkpoint digest the page anchors, as fetch pins it.
func pinOf(t *testing.T, cp casePage) string {
	t.Helper()
	tp, err := trustPage(mustRead(t, cp.page), cp.checkpointKey)
	require.NoError(t, err)
	return tp.pin
}

// payloadRequest is a record_payload/1 request for record under pin.
func payloadRequest(t *testing.T, record, pin string) []byte {
	t.Helper()
	octets, err := evidencebook.EncodeRequest(evidencebook.EvidenceRequest{
		Profile:    evidencebook.ProfileID,
		Subject:    evidencebook.Subject{Kind: evidencebook.SubjectRecord, Digest: record},
		Derivation: store.DerivationRecordPayload,
		Coverage:   evidencebook.Coverage{ExpectedPin: pin},
	}, evidencebook.MediaTypeJSON)
	require.NoError(t, err)
	return octets
}

// post sends request octets to the server's request URL.
func post(t *testing.T, srv *httptest.Server, media string, body []byte) (int, string, []byte) {
	t.Helper()
	resp, err := http.Post(srv.URL+serveRequestPath, media, bytes.NewReader(body))
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, resp.Header.Get("Content-Type"), raw
}

// ask posts a request and verifies the reply as fetch does.
func ask(t *testing.T, srv *httptest.Server, cp casePage, record, pin string) store.RecordPayloadReply {
	t.Helper()
	req := payloadRequest(t, record, pin)
	status, media, body := post(t, srv, evidencebook.MediaTypeJSON, req)
	require.Equal(t, http.StatusOK, status, string(body))
	require.Equal(t, evidencebook.MediaTypeJSON, media)
	tp, err := trustPage(mustRead(t, cp.page), cp.checkpointKey)
	require.NoError(t, err)
	header := []byte(`{}`)
	for _, c := range tp.cases {
		if c.entry.Record == record {
			header = c.header
		}
	}
	got, err := store.VerifyRecordPayloadReply(evidencebook.Message{Octets: req, MediaType: evidencebook.MediaTypeJSON},
		evidencebook.Message{Octets: body, MediaType: evidencebook.MediaTypeJSON},
		evidencebook.ResponderKeys{Signer: cp.responderKey, Checkpoint: cp.checkpointKey}, pin, header)
	require.NoError(t, err)
	return got
}

// TestServeManifest: the manifest names the request URL, the -05 draft, the
// record form, the http binding, the profile and the derivation, as JCS.
func TestServeManifest(t *testing.T) {
	cp := sealedCasePage(t)
	srv := serveCases(t, cp.p, cp.page)
	resp, err := http.Get(srv.URL + serveManifestPath)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, evidencebook.MediaTypeJSON, resp.Header.Get("Content-Type"))
	assert.JSONEq(t, `{"bindings":["http"],"derivations":["record_payload/1"],"drafts":["draft-mih-agent-evidence-request-05"],"profiles":["evidence-interop/3"],"request_url":"`+srv.URL+`/evidence-request","subject_forms":["record"]}`, string(raw))
	assert.NotContains(t, string(raw), " ", "JCS has no whitespace")
}

// TestServeNamesWhereItIsReached: the manifest's request URL starts with
// --endpoint, an origin, and serve does not start without one.
func TestServeNamesWhereItIsReached(t *testing.T) {
	for raw, want := range map[string]string{"https://cases.example.com": "https://cases.example.com", "https://cases.example.com/": "https://cases.example.com", "http://[::1]:8080": "http://[::1]:8080", "https://cases.example.com:65535": "https://cases.example.com:65535"} {
		got, err := serveOrigin(raw)
		require.NoError(t, err, raw)
		assert.Equal(t, want, got)
	}
	for _, bad := range []string{"cases.example.com", "/x", "ftp://cases.example.com", "https://", "https://u:p@cases.example.com", "https://cases.example.com/x", "https://cases.example.com//", "https://cases.example.com?x", "https://cases.example.com#", "https://cäses.example"} {
		_, err := serveOrigin(bad)
		require.ErrorContains(t, err, "--endpoint must be an origin", bad)
	}
	for _, bad := range []string{"https://cases.example.com:0", "https://cases.example.com:65536", "http://[::1]:99999999999999999999"} {
		_, err := serveOrigin(bad)
		require.ErrorContains(t, err, "from 1 to 65535", bad)
	}
	cp := sealedCasePage(t)
	_, err := invoke(t, "", "serve", "--profile", cp.p.Name, "--page", cp.page, "--listen", "127.0.0.1:0")
	require.ErrorContains(t, err, "--endpoint (the address auditors reach this server at, https://host) are required")
}

// TestServeRefusesABookOnAnOlderLog: such a book answers no request, so serve
// names no manifest for it and says what its owner does. A new book serves.
func TestServeRefusesABookOnAnOlderLog(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	seed := sha256.Sum256([]byte("capsulectl: older log test store"))
	public := hex.EncodeToString(ed25519.NewKeyFromSeed(seed[:]).Public().(ed25519.PublicKey))
	p := cli.Profile{Name: "seller", Type: "jsonl", LogID: "seller-log", Log: Name, Namespace: "capsule", Operator: "test-operator", TrustedKeys: []string{public}}
	p.Connection.Database = filepath.Join(t.TempDir(), "db")
	p.Signing.Value = hex.EncodeToString(seed[:])
	p.Checkpoint.Signing.Value, p.Checkpoint.TrustedKeys = p.Signing.Value, p.TrustedKeys
	require.NoError(t, os.MkdirAll(filepath.Join(p.Connection.Database, "book", "records"), 0o700))
	for from, to := range map[string]string{"artifacts": cli.JSONLArtifactFile, "log": "book/log.jsonl", "records": "book/records/records.jsonl", "checkpoints": "book/records/checkpoints.jsonl"} {
		require.NoError(t, os.WriteFile(filepath.Join(p.Connection.Database, filepath.FromSlash(to)), mustRead(t, filepath.Join("testdata", "older-store", from+".ndjson")), 0o600))
	}
	require.NoError(t, cli.SaveProfile(p, false))
	_, err := invoke(t, "", "serve", "--profile", p.Name, "--page", "none.html", "--listen", "127.0.0.1:0", "--endpoint", "http://127.0.0.1:1")
	require.ErrorContains(t, err, "nothing to serve: "+evidencebook.ErrOlderLog.Error())
	require.ErrorContains(t, err, "seal them and their page again")

	cp := sealedCasePage(t)
	opened, err := openBook(t.Context(), cp.p, false)
	require.NoError(t, err)
	defer func() { require.NoError(t, opened.release()) }()
	require.NoError(t, answersRequests(opened.book))
}

// TestServeAnswersOnlyTheListedCases: a listed case is served; a record the
// book holds that no named page lists, and an id the book does not hold, are
// refused alike, so a requester cannot tell them apart.
func TestServeAnswersOnlyTheListedCases(t *testing.T) {
	cp := sealedCasePage(t)
	srv := serveCases(t, cp.p, cp.page)
	pin := pinOf(t, cp)
	listed := ask(t, srv, cp, cp.sealed.Cases[0].Record, pin)
	require.Nil(t, listed.Refusal)
	assert.NotEmpty(t, listed.Payload)

	// The case_set record is in the book and on the page, but is no case.
	unlisted := ask(t, srv, cp, cp.sealed.Set, pin)
	require.NotNil(t, unlisted.Refusal)
	unknown := ask(t, srv, cp, strings.Repeat("ab", 32), pin)
	require.NotNil(t, unknown.Refusal)
	assert.Equal(t, unknown.Refusal.Reason, unlisted.Refusal.Reason, "an unlisted record reads as an unknown id")
}

// TestServeKeepsAPayloadsNoneCaseWithheld: a case sealed with payloads none
// is served exactly as sealed: its records' payloads stay withheld.
func TestServeKeepsAPayloadsNoneCaseWithheld(t *testing.T) {
	cp := sealedCasePage(t)
	require.Equal(t, report.CasePayloadsNone, cp.sealed.Payloads)
	srv := serveCases(t, cp.p, cp.page)
	got := ask(t, srv, cp, cp.sealed.Cases[0].Record, pinOf(t, cp))
	require.Nil(t, got.Refusal)
	verified, err := evidencebook.VerifyBundle(got.Payload)
	require.NoError(t, err)
	assert.Empty(t, verified.Payloads, "no conversation text travels in a payloads-none case")
}

// TestServeAnswersEveryRequesterAlike: a repeated request, and the same
// request from another client, get the same artifact.
func TestServeAnswersEveryRequesterAlike(t *testing.T) {
	cp := sealedCasePage(t)
	srv := serveCases(t, cp.p, cp.page)
	pin := pinOf(t, cp)
	first := ask(t, srv, cp, cp.sealed.Cases[0].Record, pin)
	second := ask(t, srv, cp, cp.sealed.Cases[0].Record, pin)
	assert.Equal(t, first.Payload, second.Payload)
}

// TestServeHoldsTheStrangerBudgetAcrossRequests: under an adopted policy the
// book stays open, so unsigned asks are counted across HTTP requests until
// the budget is spent.
func TestServeHoldsTheStrangerBudgetAcrossRequests(t *testing.T) {
	cp := sealedCasePage(t)
	out, err := invoke(t, "", "policy", "adopt", "--profile", cp.p.Name, "--holder", "person")
	require.NoError(t, err, out)
	srv := serveCases(t, cp.p, cp.page)
	pin := pinOf(t, cp)
	answered := 0
	for range 1000 {
		got := ask(t, srv, cp, cp.sealed.Cases[0].Record, pin)
		if got.Refusal != nil {
			break
		}
		answered++
	}
	require.Positive(t, answered, "the first asks are answered")
	require.Less(t, answered, 1000, "the budget is spent")
	assert.NotNil(t, ask(t, srv, cp, cp.sealed.Cases[0].Record, pin).Refusal, "and stays spent")
}

// TestServeRefusesAWrongPin: a pin the book never signed is refused, signed.
func TestServeRefusesAWrongPin(t *testing.T) {
	cp := sealedCasePage(t)
	srv := serveCases(t, cp.p, cp.page)
	got := ask(t, srv, cp, cp.sealed.Cases[0].Record, strings.Repeat("cd", 32))
	assert.NotNil(t, got.Refusal)
}

// TestServeRefusesWhatIsNotARequest: another media type is 415, an oversized
// body 413, another method 405 and another path 404, each as problem
// details, never a refusal.
func TestServeRefusesWhatIsNotARequest(t *testing.T) {
	cp := sealedCasePage(t)
	srv := serveCases(t, cp.p, cp.page)
	status, media, _ := post(t, srv, "application/cbor", []byte{0xa0})
	assert.Equal(t, http.StatusUnsupportedMediaType, status)
	assert.Equal(t, "application/problem+json", media)
	status, _, _ = post(t, srv, evidencebook.MediaTypeJSON, bytes.Repeat([]byte(" "), store.DefaultMaxRequestBytes+1))
	assert.Equal(t, http.StatusRequestEntityTooLarge, status)
	resp, err := http.Get(srv.URL + serveRequestPath)
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusMethodNotAllowed, resp.StatusCode)
	resp, err = http.Get(srv.URL + "/other")
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

// TestServeOpensOnlyPagesTheBookSealed: a page the book did not seal opens
// nothing, and serve says why.
func TestServeOpensOnlyPagesTheBookSealed(t *testing.T) {
	cp := sealedCasePage(t)
	sealed, err := sealSet(t, cp.p)
	require.NoError(t, err)
	built, _, err := runResultBuild(t, cp.p, caseSetResult(t, sealed, sealed.Cases, false))
	require.NoError(t, err)
	bundlePath := filepath.Join(t.TempDir(), "bundle.json")
	out, err := invoke(t, "", "disclose", "--profile", cp.p.Name, "--root", built.RecordID, "--payloads", "all", "--out", bundlePath)
	require.NoError(t, err, out)
	_, unsealed, err := runReportBuild(t, bundlePath, "--card", "outcome", "--holder-checkpoint-key", cp.checkpointKey)
	require.NoError(t, err)
	opened, err := openBook(context.Background(), cp.p, false)
	require.NoError(t, err)
	defer func() { _ = opened.release() }()
	_, err = pageCases(context.Background(), opened, unsealed, nil)
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, err.Error(), "not a page this book sealed")
}

// TestServeWarnsWhatAPageOpens: the warning names how many cases a page
// opens, and --page's help says the same.
func TestServeWarnsWhatAPageOpens(t *testing.T) {
	cp := sealedCasePage(t)
	opened, err := openBook(context.Background(), cp.p, false)
	require.NoError(t, err)
	page, err := pageCases(context.Background(), opened, cp.page, nil)
	require.NoError(t, opened.release())
	require.NoError(t, err)
	assert.Len(t, page.cases, 2)
	assert.Equal(t, "Anyone who can reach this endpoint can fetch all 2 cases this page lists, including the conversation text of cases sealed with it.", serveWarning(len(page.cases)))
	help := serveCommand().Flags().Lookup("page").Usage
	assert.Contains(t, help, "anyone who can reach this endpoint can fetch every case it lists, including the conversation text of cases sealed with it")
}

// TestServeHoldsTheBook: while serve holds the book, another verb on the
// profile waits for it (the store's writer lock), and runs once serve stops.
func TestServeHoldsTheBook(t *testing.T) {
	cp := sealedCasePage(t)
	opened, err := openBook(context.Background(), cp.p, false)
	require.NoError(t, err)
	done := make(chan error, 1)
	go func() {
		_, err := invoke(t, "", "report", "check", "--profile", cp.p.Name, "--page", cp.page)
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("report check ran while serve held the book: %v", err)
	case <-time.After(500 * time.Millisecond):
	}
	require.NoError(t, opened.release())
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(30 * time.Second):
		t.Fatal("report check did not run after serve released the book")
	}
}

// TestServeAnswersAPageSealedBeforeTheWindowRolled: a page sealed in an
// earlier window is still found, and its cases are answered from the window
// the request pins.
func TestServeAnswersAPageSealedBeforeTheWindowRolled(t *testing.T) {
	cp := sealedCasePage(t)
	set := bookClock(t, time.Now().UTC().AddDate(0, 2, 0))
	_, err := invoke(t, "", "window", "roll", "--profile", cp.p.Name)
	require.NoError(t, err)
	set(time.Now().UTC().AddDate(0, 2, 1))
	srv := serveCases(t, cp.p, cp.page)
	got := ask(t, srv, cp, cp.sealed.Cases[0].Record, pinOf(t, cp))
	require.Nil(t, got.Refusal)
	assert.NotEmpty(t, got.Payload)
}

// TestServeAsksTheBookThatAnswers: what serve asks whether it can answer is
// the window of the page's own checkpoint, also for a page rebuilt from that
// window's bundle and sealed in a later one.
func TestServeAsksTheBookThatAnswers(t *testing.T) {
	cp := sealedCasePage(t)
	bundle, err := emitter.ExtractBundle(mustRead(t, cp.page))
	require.NoError(t, err)
	set := bookClock(t, time.Now().UTC().AddDate(0, 2, 0))
	_, err = invoke(t, "", "window", "roll", "--profile", cp.p.Name)
	require.NoError(t, err)
	set(time.Now().UTC().AddDate(0, 2, 1))
	bundlePath := filepath.Join(t.TempDir(), "bundle.json")
	require.NoError(t, os.WriteFile(bundlePath, bundle, 0o600))
	_, _, err = runReportBuild(t, bundlePath, "--card", "outcome", "--holder-checkpoint-key", cp.checkpointKey, "--profile", cp.p.Name, "--seal")
	require.NoError(t, err)

	verified, err := evidencebook.VerifyBundle(bundle)
	require.NoError(t, err)
	opened, err := openBook(t.Context(), cp.p, true)
	require.NoError(t, err)
	defer func() { require.NoError(t, opened.release()) }()
	windows, err := opened.shelf.Windows(t.Context())
	require.NoError(t, err)
	earlier, _, err := opened.shelf.WindowBook(t.Context(), windows[0].Label)
	require.NoError(t, err)
	require.NotSame(t, opened.book, earlier)
	answering, err := answeringBook(t.Context(), opened, verified.LogID)
	require.NoError(t, err)
	assert.Same(t, earlier, answering)
}

// TestServeSaysWhatItsHoldDoes: on a one-book store another command's open
// does not wait for the log's lock but stops with an error, and serve's
// start line says so; on a windowed store they wait (TestServeHoldsTheBook).
func TestServeSaysWhatItsHoldDoes(t *testing.T) {
	// The profile goes in this test's own config: the runner sets
	// XDG_CONFIG_HOME, which a private HOME does not override (#2228).
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	p, _ := storedJSONLProfile(t, "onebook")
	opened, err := openBook(context.Background(), p, false)
	require.NoError(t, err)
	t.Cleanup(func() { _ = opened.release() })
	assert.Nil(t, opened.shelf, "a one-book store")
	done := make(chan error, 1)
	go func() {
		other, err := openBook(context.Background(), p, false)
		if err == nil {
			_ = other.release()
		}
		done <- err
	}()
	select {
	case err := <-done:
		require.Error(t, err, "a second open of a one-book store fails while serve holds it")
	case <-time.After(5 * time.Second):
		t.Fatal("a second open of a one-book store waited")
	}
	assert.Contains(t, serveHoldNotice("onebook", false), "stop with an error until serve stops")
	assert.Contains(t, serveHoldNotice("weekly", true), "wait until serve stops")
}

func producerKeysOf(t *testing.T, p cli.Profile) []cosekey.Key {
	t.Helper()
	keys, err := cli.ParseCOSEKeys(p.TrustedCOSEKeys)
	require.NoError(t, err)
	return keys
}

// `book serve` opens the cases of an ML-DSA store's page, checked under the
// store's record key, and still refuses another store's page.
func TestServeOpensAnMLDSAStoresPageAndNoOtherStores(t *testing.T) {
	cp := sealedCasePageKeyed(t, "ml-dsa-65")
	other := sealedCasePageKeyed(t, "ml-dsa-65")
	// Another store's page first: serve then holds cp's book until the test ends.
	opened, err := openBook(context.Background(), cp.p, false)
	require.NoError(t, err)
	_, err = pageCases(context.Background(), opened, other.page, producerKeysOf(t, cp.p))
	require.Error(t, err)
	require.NoError(t, opened.release())

	srv := serveCases(t, cp.p, cp.page)
	got, failed, open, err := fetchCases(context.Background(), trustedOf(t, cp), fetchSelection{all: true}, mustURL(t, srv.URL), true,
		evidencebook.ResponderKeys{Signer: cp.responderKey, Checkpoint: cp.checkpointKey}, producerKeysOf(t, cp.p))
	require.NoError(t, err)
	assert.False(t, failed)
	assert.False(t, open)
	assert.Equal(t, fetchChecked, lineOf(t, got, caseA).Line, lineOf(t, got, caseA).Detail)
}

func trustedOf(t *testing.T, cp casePage) trustedPage {
	t.Helper()
	trusted, err := trustBundle(cp.partial, cp.checkpointKey)
	require.NoError(t, err)
	return trusted
}

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	require.NoError(t, err)
	return u
}

// Nothing an ML-DSA store hands out carries its record private key: not the
// page `report build` writes, not a disclosed bundle, not serve's replies.
func TestNothingAnMLDSAStoreHandsOutCarriesItsSeed(t *testing.T) {
	cp := sealedCasePageKeyed(t, "ml-dsa-65")
	text, err := os.ReadFile(filepath.Join(cp.p.Connection.Database, recordkey.SeedFile))
	require.NoError(t, err)
	seed, err := hex.DecodeString(strings.TrimSpace(string(text)))
	require.NoError(t, err)
	forms := []string{hex.EncodeToString(seed), base64.StdEncoding.EncodeToString(seed), base64.RawURLEncoding.EncodeToString(seed), base64.RawStdEncoding.EncodeToString(seed), string(seed)}

	handedOut := map[string][]byte{"the page": mustRead(t, cp.page), "a disclosed bundle": cp.partial}
	backend := serveCases(t, cp.p, cp.page)
	var replies [][]byte
	srv := relay(t, backend, func(_, reply []byte) []byte {
		replies = append(replies, reply)
		return reply
	})
	_, _, _, err = fetchCases(context.Background(), trustedOf(t, cp), fetchSelection{all: true}, mustURL(t, srv.URL), true,
		evidencebook.ResponderKeys{Signer: cp.responderKey, Checkpoint: cp.checkpointKey}, producerKeysOf(t, cp.p))
	require.NoError(t, err)
	require.NotEmpty(t, replies)
	handedOut["serve's replies"] = bytes.Join(replies, nil)

	for name, data := range handedOut {
		for _, form := range forms {
			assert.False(t, bytes.Contains(data, []byte(form)), "%s carries the seed", name)
		}
	}
}
