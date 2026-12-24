package book

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	report "github.com/action-state-group/actionstate/report/go"
	"github.com/action-state-group/actionstate/report/viewer/go/emitter"
	"github.com/action-state-group/agent-action-capsule/go/cosekey"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	store "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/spf13/cobra"
)

// `book serve` is the holder's side of a case fetch (evidencebook#2125,
// docs/design/er-case-bundle-responder.md): a report page lists every case
// of its set but may carry only some, and an auditor asks the holder for
// another by record_payload/1 (Evidence Request -05, capsule-evidence
// go/v0.10.0). serve answers the -05 HTTP API over the book's own Respond,
// with the payloads of the cases the named pages list opened to anyone.

const (
	// serveManifestPath is the registered well-known URI of the manifest
	// (-05, "Discovery: the Manifest").
	serveManifestPath = "/.well-known/evidence-manifest"
	// serveRequestPath is where requests are POSTed to. The manifest names the
	// whole URL (evidence-interop/3 §11.4.2): --endpoint, then this path.
	serveRequestPath = "/evidence-request"
	// serveAnswerTimeout bounds one answer, the wait for the book included.
	serveAnswerTimeout = 30 * time.Second
	// serveDraft is the request map revision serve accepts.
	serveDraft = "draft-mih-agent-evidence-request-05"
)

// serveWarning is what naming a page opens, said at start and in --page's
// help (wording confirmed by the product owner, evidencebook#2126).
func serveWarning(n int) string {
	return fmt.Sprintf("Anyone who can reach this endpoint can fetch all %d cases this page lists, including the conversation text of cases sealed with it.", n)
}

// servedPage is a page serve was named, with the case_bundle records its
// sets list.
type servedPage struct {
	path  string
	cases []string
}

// pageCases reads the case_bundle record ids the case sets of a page's
// embedded bundle list, after the book confirms it sealed this page: a page
// the book did not seal opens nothing.
func pageCases(ctx context.Context, opened openedBook, path string, producerKeys []cosekey.Key) (servedPage, error) {
	page, err := cli.ReadBundleInput(path)
	if err != nil {
		return servedPage{}, err
	}
	if _, err = report.InspectPage(page); err != nil {
		return servedPage{}, refused(fmt.Errorf("--page %s: %w", path, err))
	}
	check, err := report.CheckPageWithKeys(ctx, opened.book, page, producerKeys)
	if err != nil {
		return servedPage{}, refused(err)
	}
	if opened.shelf != nil {
		// A page sealed in an earlier window: its seal is in that window's
		// book (evidencebook#689, #1269).
		if check, err = checkPageInWindowsWithKeys(ctx, opened, page, check, producerKeys); err != nil {
			return servedPage{}, refused(err)
		}
	}
	if check.Refusal != nil || check.Outcome != report.PageMatch {
		return servedPage{}, cli.InputError(fmt.Sprintf("--page %s is not a page this book sealed (%s): serve opens only the cases of pages the book sealed; check it with `capsulectl book report check`", path, check.Outcome))
	}
	raw, err := emitter.ExtractBundle(page)
	if err != nil {
		return servedPage{}, refused(err)
	}
	verified, err := evidencebook.VerifyBundle(raw)
	if err != nil {
		return servedPage{}, refused(err)
	}
	answering, err := answeringBook(ctx, opened, verified.LogID)
	if err != nil {
		return servedPage{}, refused(err)
	}
	if err = answersRequests(answering); err != nil {
		return servedPage{}, fmt.Errorf("--page %s: %w", path, err)
	}
	served := servedPage{path: path}
	for _, r := range verified.Records {
		if r.Header == nil || !r.HeaderVerified || r.Header.RecordType != report.RecordTypeCaseSet {
			continue
		}
		var set report.CaseSetStatement
		if err := json.Unmarshal(r.Header.Statement, &set); err != nil {
			return servedPage{}, refused(fmt.Errorf("--page %s: case set %s: %w", path, r.RecordID, err))
		}
		for _, entry := range set.Cases {
			if !slices.Contains(served.cases, entry.Record) {
				served.cases = append(served.cases, entry.Record)
			}
		}
	}
	if len(served.cases) == 0 {
		return servedPage{}, cli.InputError(fmt.Sprintf("--page %s lists no case set: serve opens the cases of a case-set page", path))
	}
	return served, nil
}

// answeringBook is the book that answers a request for a case of a page whose
// checkpoint is one of the log logID: the request pins that checkpoint, so a
// windowed store answers it from that log's window, whichever window's book
// holds the page's seal.
func answeringBook(ctx context.Context, opened openedBook, logID string) (*evidencebook.Book, error) {
	if opened.shelf == nil {
		return opened.book, nil
	}
	windows, err := opened.shelf.Windows(ctx)
	if err != nil {
		return nil, err
	}
	for _, w := range windows {
		if w.LogID == logID {
			book, _, err := opened.shelf.WindowBook(ctx, w.Label)
			return book, err
		}
	}
	return opened.book, nil
}

// caseServer answers the -05 HTTP API for one opened book. Answers are made
// one at a time: the book stays open for the server's life, so its
// unsigned-request limiter counts across requests, and one turn keeps every
// answer and its record in order.
type caseServer struct {
	// turn holds one token: the answer holding it is the one answering. A
	// channel, unlike a mutex, lets a queued answer give up when its
	// context ends.
	turn     chan struct{}
	respond  respondFunc
	opts     evidencebook.RespondOptions
	manifest []byte
	maxBytes int
}

func newCaseServer(respond respondFunc, opts evidencebook.RespondOptions, origin string) (*caseServer, error) {
	// Every value is a text string or a sorted array of them, so the
	// encoding below is already the JCS form (-05: "two honest copies of one
	// responder's manifest are byte-equal under JCS"); keys sort as
	// encoding/json writes a map.
	manifest, err := json.Marshal(map[string]any{
		"request_url":   origin + serveRequestPath,
		"drafts":        []string{serveDraft},
		"subject_forms": []string{"record"},
		"bindings":      []string{"http"},
		"profiles":      []string{evidencebook.ProfileID},
		"derivations":   []string{store.DerivationRecordPayload},
	})
	if err != nil {
		return nil, err
	}
	// The transport's bound is the store's default request limit, which the
	// book's own Respond holds requests to as well.
	return &caseServer{turn: make(chan struct{}, 1), respond: respond, opts: opts, manifest: manifest, maxBytes: store.DefaultMaxRequestBytes}, nil
}

// serveEndpointHost is a host name or an IP address, with an optional port.
var serveEndpointHost = regexp.MustCompile(`^([A-Za-z0-9.-]+|\[[0-9A-Fa-f:.]+\])(:[0-9]+)?$`)

// serveOrigin is --endpoint without its trailing slash, or an error when it is
// not an http or https origin. The holder states it: a listen address or a
// request's Host header need not be where auditors reach the server.
func serveOrigin(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || !serveEndpointHost.MatchString(u.Host) || strings.TrimSuffix(raw, "/") != u.Scheme+"://"+u.Host {
		return "", cli.InputError("--endpoint must be an origin (https://host or http://host:port), with no path, query or credentials")
	}
	if port := u.Port(); port != "" {
		if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
			return "", cli.InputError("--endpoint names port " + port + ": a port is a number from 1 to 65535")
		}
	}
	return u.Scheme + "://" + u.Host, nil
}

// problem writes RFC 9457 problem details: a transport error, never a
// refusal (a refusal is always a signed reply).
func problem(w http.ResponseWriter, status int, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	body, _ := json.Marshal(map[string]any{"status": status, "title": http.StatusText(status), "detail": detail})
	_, _ = w.Write(body)
}

func (s *caseServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case serveManifestPath:
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			problem(w, http.StatusMethodNotAllowed, "the manifest is read with GET")
			return
		}
		w.Header().Set("Content-Type", evidencebook.MediaTypeJSON)
		_, _ = w.Write(s.manifest)
	case serveRequestPath:
		s.answer(w, r)
	default:
		problem(w, http.StatusNotFound, "this responder serves "+serveManifestPath+" and "+serveRequestPath)
	}
}

func (s *caseServer) answer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		problem(w, http.StatusMethodNotAllowed, "a request is sent with POST")
		return
	}
	if media := r.Header.Get("Content-Type"); media != evidencebook.MediaTypeJSON {
		problem(w, http.StatusUnsupportedMediaType, "requests are application/json")
		return
	}
	// The body is read to one byte past the limit, so an oversized request
	// is refused here without reading the rest.
	body, err := io.ReadAll(io.LimitReader(r.Body, int64(s.maxBytes)+1))
	if err != nil {
		problem(w, http.StatusBadRequest, "the request could not be read")
		return
	}
	if len(body) > s.maxBytes {
		problem(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("a request is at most %d bytes", s.maxBytes))
		return
	}
	// One answer is bounded, and every answer, queued or running, ends
	// when serve stops (the request context derives from serve's), so a
	// stop drains in bounded time and only then releases the book.
	ctx, cancel := context.WithTimeout(r.Context(), serveAnswerTimeout)
	defer cancel()
	select {
	case s.turn <- struct{}{}:
	case <-ctx.Done():
		problem(w, http.StatusServiceUnavailable, "the holder is stopping or busy")
		return
	}
	// select picks at random when the turn and the end are both ready: an
	// answer whose context has already ended does not answer.
	if ctx.Err() != nil {
		<-s.turn
		problem(w, http.StatusServiceUnavailable, "the holder is stopping or busy")
		return
	}
	reply, _, err := s.respond(ctx, evidencebook.Message{Octets: body, MediaType: evidencebook.MediaTypeJSON}, s.opts)
	<-s.turn
	if err != nil {
		// The book could not answer: a server fault, not a refusal.
		problem(w, http.StatusInternalServerError, "the holder's book could not answer")
		return
	}
	w.Header().Set("Content-Type", evidencebook.MediaTypeJSON)
	_, _ = w.Write(reply.Octets)
}

// serveHoldNotice says what serve's hold on the book does to other book
// commands on the profile: on a windowed store they wait for the shelf's
// lock; on a one-book store the log's lock is taken without waiting, so they
// stop with an error.
func serveHoldNotice(profile string, windowed bool) string {
	if windowed {
		return fmt.Sprintf("other book commands on profile %s wait until serve stops", profile)
	}
	return fmt.Sprintf("other book commands that open profile %s's book stop with an error until serve stops", profile)
}

// answersRequests refuses to serve a book on a log in the older format: it
// answers no request, so it has no manifest to serve either. A page's cases
// are records of the log they were sealed in, so a new log, or a later window
// of a windowed store, needs them sealed again.
func answersRequests(book *evidencebook.Book) error {
	_, err := book.Manifest(evidencebook.ManifestOptions{Bindings: []string{evidencebook.BindingStream}})
	if errors.Is(err, evidencebook.ErrOlderLog) {
		return cli.InputError("nothing to serve: " + err.Error() + ". The cases a page lists stay in the old log: seal them and their page again in the new one, or in the current window of a store that is already on a newer log")
	}
	return err
}

// serveCommand is `capsulectl book serve`.
func serveCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "serve", Short: "Answer auditors' fetches of the cases a sealed report page lists, over the Evidence Request HTTP API", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) (err error) {
		p, e := selectedProfile(c)
		if e != nil {
			return e
		}
		if p.Type == "sqlite" {
			return cli.InputError("this is a deal profile: serve answers from a book")
		}
		pages, _ := c.Flags().GetStringArray("page")
		listen, _ := c.Flags().GetString("listen")
		policyPath, _ := c.Flags().GetString("policy")
		endpoint, _ := c.Flags().GetString("endpoint")
		if len(pages) == 0 || listen == "" || endpoint == "" {
			return cli.InputError("--page (a report page this book sealed; repeat for each), --listen (host:port) and --endpoint (the address auditors reach this server at, https://host) are required")
		}
		origin, e := serveOrigin(endpoint)
		if e != nil {
			return e
		}
		setup, e := loadAnswerSetup(p, policyPath)
		if e != nil {
			return e
		}
		ctx, stop := signal.NotifyContext(c.Context(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		// The book is opened once and held until serve stops: its rate
		// limiter lives on the open book, and reopening it per request would
		// reset the count. The open book holds the profile's lock, so other
		// book verbs on this profile wait until serve stops on a windowed
		// store; on a one-book store the log's lock is not waited for, so
		// they stop with an error instead.
		opened, e := openBook(ctx, p, false)
		if e != nil {
			return e
		}
		defer func() { err = errors.Join(err, opened.release()) }()
		if e = answersRequests(opened.book); e != nil {
			return e
		}
		respond, opts, e := setup.answerer(opened, p, c.ErrOrStderr())
		if e != nil {
			return e
		}
		// A page of an ML-DSA store is checked under the store's own record
		// key, which the profile's trusted_cose_keys name.
		producerKeys, e := cli.ParseCOSEKeys(p.TrustedCOSEKeys)
		if e != nil {
			return e
		}
		var served []servedPage
		for _, path := range pages {
			page, e := pageCases(ctx, opened, path, producerKeys)
			if e != nil {
				return e
			}
			served = append(served, page)
			for _, id := range page.cases {
				if !slices.Contains(opts.OpenPayloads, id) {
					opts.OpenPayloads = append(opts.OpenPayloads, id)
				}
			}
		}
		server, e := newCaseServer(respond, opts, origin)
		if e != nil {
			return e
		}
		ln, e := net.Listen("tcp", listen)
		if e != nil {
			return cli.InputError("--listen " + listen + ": " + e.Error())
		}
		out := c.ErrOrStderr()
		for _, page := range served {
			fmt.Fprintf(out, "%s: %s\n", page.path, serveWarning(len(page.cases)))
		}
		fmt.Fprintf(out, "listening on %s; the manifest (%s) sends requests to %s%s; until Ctrl-C, %s\n", ln.Addr(), serveManifestPath, origin, serveRequestPath, serveHoldNotice(p.Name, opened.shelf != nil))
		return runCaseServer(ctx, ln, server)
	}}
	f := cmd.Flags()
	f.StringArray("page", nil, "A report page this book sealed: anyone who can reach this endpoint can fetch every case it lists, including the conversation text of cases sealed with it (repeat for each page)")
	f.String("listen", "", "The address to listen on, host:port (127.0.0.1:8080 for this machine only)")
	f.String("endpoint", "", "The address auditors reach this server at (https://host), which its manifest names (http://127.0.0.1:8080 for this machine only)")
	f.String("policy", "", "The share policy to answer under (JSON); the default policy otherwise")
	return cmd
}

// runCaseServer serves on ln until ctx ends, then cancels every answer and
// waits for each to return: the caller releases the book only after, so no
// answer runs on a released book.
func runCaseServer(ctx context.Context, ln net.Listener, h http.Handler) error {
	base, cancelAnswers := context.WithCancel(context.WithoutCancel(ctx))
	defer cancelAnswers()
	srv := &http.Server{Handler: h, BaseContext: func(net.Listener) context.Context { return base },
		ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 60 * time.Second}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	// Either end, a stop or a listener that fails, cancels the answers and
	// waits for every one: Shutdown waits for active handlers even after
	// Serve has returned. A cancelled answer returns once the book's own
	// calls see its context (waiting for the shelf lock does).
	var served error
	select {
	case served = <-done:
	case <-ctx.Done():
	}
	cancelAnswers()
	err := srv.Shutdown(context.Background())
	if served == nil {
		served = <-done
	}
	if !errors.Is(served, http.ErrServerClosed) {
		err = errors.Join(err, served)
	}
	return err
}
