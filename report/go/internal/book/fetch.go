package book

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/action-state-group/agent-action-capsule/go/cosekey"

	report "github.com/action-state-group/actionstate/report/go"
	"github.com/action-state-group/actionstate/report/viewer/go/emitter"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	store "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/spf13/cobra"
)

// `book report fetch` is the auditor's side of a case fetch
// (evidencebook#2125, docs/design/er-case-bundle-responder.md): it trusts a
// sealed report page under the holder's keys, asks the holder for a case the
// page lists by record_payload/1 over the Evidence Request -05 HTTP API, and
// verifies the reply with store.VerifyRecordPayloadReply. It opens no book.

// Lines of a fetch, one per case the page lists (the design note's table).
// A case not fetched is never shown as passed.
const (
	fetchCarried    = "carried, checked here"
	fetchCarriedBad = "carried, failed"
	fetchChecked    = "fetched, checked"
	fetchFailed     = "fetched, failed"
	fetchUnverified = "reply failed verification"
	fetchRefused    = "refused"
	fetchNoAnswer   = "no answer"
	fetchNotChecked = "not checked"
)

// fetchTimeout bounds one exchange with the holder.
const fetchTimeout = 60 * time.Second

// fetchCase is one case's line.
type fetchCase struct {
	Case   string `json:"case"`
	Record string `json:"record"`
	Line   string `json:"line"`
	// Detail says why, for every line but checked and not checked.
	Detail string `json:"detail,omitempty"`
}

type fetchResult struct {
	Page       string      `json:"page"`
	RequestURL string      `json:"request_url,omitempty"`
	Cases      []fetchCase `json:"cases"`
	// Findings are the case set's findings that belong to no one case.
	Findings []string `json:"findings,omitempty"`
}

// pageCase is a case a trusted page lists: its set entry, its case_bundle
// header as the page carries it, and its payload when the page carries it.
type pageCase struct {
	entry   report.CaseSetEntry
	header  []byte
	payload []byte
}

// trustedPage is what fetch reads from a page after its evidence verified
// under the holder's checkpoint key: the checkpoint to pin and its cases.
type trustedPage struct {
	pin    string
	bundle []byte
	cases  []pageCase
}

// trustPage verifies a page's embedded bundle in full and anchored under the
// holder's checkpoint key, obtained independently of the page, before
// anything is sent: a wrong key stops here.
func trustPage(page []byte, checkpointKey string) (trustedPage, error) {
	if _, err := report.InspectPage(page); err != nil {
		return trustedPage{}, refused(err)
	}
	raw, err := emitter.ExtractBundle(page)
	if err != nil {
		return trustedPage{}, refused(err)
	}
	return trustBundle(raw, checkpointKey)
}

// trustBundle is trustPage over the page's embedded bundle.
func trustBundle(raw []byte, checkpointKey string) (trustedPage, error) {
	verified, err := evidencebook.VerifyBundle(raw)
	if err != nil {
		return trustedPage{}, refused(err)
	}
	if !verified.AnchorAuthenticated {
		return trustedPage{}, cli.InputError("the page's checkpoint is not signed, so it is anchored under no key: nothing is fetched")
	}
	if err := verified.FullyVerified(); err != nil {
		return trustedPage{}, refused(fmt.Errorf("the page's evidence does not verify in full: %w", err))
	}
	if verified.AnchorKeyID != strings.ToLower(checkpointKey) {
		// The anchor key is never named: a caller could paste it back (#1263).
		return trustedPage{}, cli.InputError("the page is not anchored under --checkpoint-key: obtain the holder's checkpoint key from the holder, never from the page; nothing is fetched")
	}
	sum := sha256.Sum256(verified.AnchorStatement)
	trusted := trustedPage{pin: hex.EncodeToString(sum[:]), bundle: raw}
	headers := map[string][]byte{}
	payloads := map[string][]byte{}
	var sets []report.CaseSetStatement
	for _, r := range verified.Records {
		if r.Header == nil || !r.HeaderVerified {
			continue
		}
		switch r.Header.RecordType {
		case report.RecordTypeCaseSet:
			var set report.CaseSetStatement
			if err := json.Unmarshal(r.Header.Statement, &set); err != nil {
				return trustedPage{}, refused(fmt.Errorf("case set %s: %w", r.RecordID, err))
			}
			sets = append(sets, set)
		case report.RecordTypeCaseBundle:
			header, err := json.Marshal(r.Header)
			if err != nil {
				return trustedPage{}, err
			}
			headers[r.RecordID] = header
			if len(r.Header.PayloadCommitments) == 1 {
				payloads[r.RecordID] = verified.Payloads[r.Header.PayloadCommitments[0]]
			}
		}
	}
	for _, set := range sets {
		for _, entry := range set.Cases {
			trusted.cases = append(trusted.cases, pageCase{entry: entry, header: headers[entry.Record], payload: payloads[entry.Record]})
		}
	}
	if len(trusted.cases) == 0 {
		return trustedPage{}, cli.InputError("the page lists no case set: fetch reads a case-set page")
	}
	return trusted, nil
}

// nonPublicPrefixes are the ranges the standard library's predicates miss,
// as capsule-evidence's `http ask` guard lists them (capsulectl/cli
// commitment_nostr.go at go/v0.10.0). This copy goes when that client is
// exported (capsule-evidence#1021).
var nonPublicPrefixes = func() []netip.Prefix {
	var out []netip.Prefix
	for _, p := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "198.18.0.0/15", "240.0.0.0/4", "fec0::/10", "64:ff9b::/96"} {
		out = append(out, netip.MustParsePrefix(p))
	}
	return out
}()

// publicOnly refuses a connection to an address that is not public, after
// the name was resolved, so a name that resolves to a private address is
// refused too.
func publicOnly(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip := net.ParseIP(host)
	if addr, ok := netip.AddrFromSlice(ip); ok {
		addr = addr.Unmap()
		for _, p := range nonPublicPrefixes {
			if p.Contains(addr) {
				return fmt.Errorf("%s is not a public address (--allow-private-network reaches private hosts)", host)
			}
		}
	}
	if ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsUnspecified() || ip.IsMulticast() || ip.IsInterfaceLocalMulticast() {
		return fmt.Errorf("%s is not a public address (--allow-private-network reaches private hosts)", host)
	}
	return nil
}

// fetchClient is the client of a fetch: it never follows a redirect (a
// redirect is not a reply, and would carry the request to an address the
// auditor never named) and, unless allowPrivate, dials public addresses
// only. It uses no proxy.
func fetchClient(allowPrivate bool) *http.Client {
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	if !allowPrivate {
		dialer.Control = publicOnly
	}
	return &http.Client{
		Timeout:       fetchTimeout,
		Transport:     &http.Transport{DialContext: dialer.DialContext},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// fetchURL checks a URL fetch will contact: absolute, http(s), with no
// credentials or fragment; plain http only with allowPrivate.
func fetchURL(raw, what string, allowPrivate bool) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.Fragment != "" {
		return nil, cli.InputError(what + " must be an absolute https URL with no credentials or fragment")
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !allowPrivate {
			return nil, cli.InputError(what + " is plain http: the request would cross the network unprotected (--allow-private-network for a network of your own)")
		}
	default:
		return nil, cli.InputError(what + " must be an https URL")
	}
	return u, nil
}

// pageOriginHost is the host of an endpoint a page prints inside a command.
var pageOriginHost = regexp.MustCompile(`^[A-Za-z0-9.-]+(:[0-9]+)?$`)

// checkPageEndpoint refuses an endpoint a page cannot name: the page prints it
// inside a command a reader copies, so it is an https origin and nothing more.
func checkPageEndpoint(raw string) error {
	u, err := fetchURL(raw, "--fetch-endpoint", false)
	if err != nil {
		return err
	}
	if !strings.HasPrefix(raw, "https://") || !pageOriginHost.MatchString(u.Host) || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.ForceQuery || strings.HasSuffix(raw, "#") {
		return cli.InputError("--fetch-endpoint must be an origin (https://host), with no path or query")
	}
	return nil
}

// errTooLarge: a body over the read limit.
var errTooLarge = fmt.Errorf("the response is larger than %d bytes", store.MaxReplyBytes)

// exchange is one HTTP response read to at most store.MaxReplyBytes.
type exchange struct {
	status      int
	contentType string
	body        []byte
	err         error
}

func httpExchange(ctx context.Context, client *http.Client, method, target string, body []byte) exchange {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		return exchange{err: err}
	}
	if body != nil {
		req.Header.Set("Content-Type", evidencebook.MediaTypeJSON)
	}
	req.Header.Set("Accept", evidencebook.MediaTypeJSON)
	resp, err := client.Do(req)
	if err != nil {
		return exchange{err: err}
	}
	defer func() { _ = resp.Body.Close() }()
	ex := exchange{status: resp.StatusCode, contentType: resp.Header.Get("Content-Type")}
	// One byte past the limit tells a body at the limit from one over it.
	data, err := io.ReadAll(io.LimitReader(resp.Body, int64(store.MaxReplyBytes)+1))
	switch {
	case err != nil:
		ex.err = err
	case len(data) > store.MaxReplyBytes:
		ex.err = errTooLarge
	default:
		ex.body = data
	}
	return ex
}

// discoverRequestURL reads the manifest at origin and returns its
// request_url, resolved against origin and held to the same URL checks.
func discoverRequestURL(ctx context.Context, client *http.Client, origin *url.URL, allowPrivate bool) (string, error) {
	u := *origin
	u.Path, u.RawQuery = serveManifestPath, ""
	ex := httpExchange(ctx, client, http.MethodGet, u.String(), nil)
	switch {
	case ex.err != nil:
		return "", cli.Hint(cli.ErrNoAnswer, "the holder's manifest could not be read: "+ex.err.Error())
	case ex.status != http.StatusOK:
		return "", cli.Hint(cli.ErrNoAnswer, fmt.Sprintf("the holder's manifest answered HTTP %d", ex.status))
	case ex.contentType != evidencebook.MediaTypeJSON:
		return "", cli.Hint(cli.ErrNoAnswer, fmt.Sprintf("the holder's manifest's Content-Type %q is not application/json", ex.contentType))
	}
	var manifest struct {
		RequestURL string `json:"request_url"`
		Bindings   any    `json:"bindings"`
	}
	if err := json.Unmarshal(ex.body, &manifest); err != nil {
		return "", cli.Hint(cli.ErrNoAnswer, "the holder's manifest is not a JSON object")
	}
	if !manifestLists(manifest.Bindings, "http") || manifest.RequestURL == "" {
		return "", cli.InputError("the holder's manifest names no http request URL")
	}
	resolved, err := origin.Parse(manifest.RequestURL)
	if err != nil {
		return "", cli.InputError("the holder's manifest's request_url is not a URL")
	}
	if _, err := fetchURL(resolved.String(), "the manifest's request_url", allowPrivate); err != nil {
		return "", err
	}
	return resolved.String(), nil
}

// manifestLists reports whether a manifest member, a text string or an
// array of them, lists token.
func manifestLists(v any, token string) bool {
	switch t := v.(type) {
	case string:
		return t == token
	case []any:
		return slices.Contains(t, any(token))
	}
	return false
}

// fetchOne asks for one case and returns its line.
// fetchOne asks for one case and verifies the reply. A verified envelope
// returns the case's bundle and a line the set check completes.
func fetchOne(ctx context.Context, client *http.Client, target string, c pageCase, page trustedPage, keys evidencebook.ResponderKeys) (fetchCase, []byte) {
	line := fetchCase{Case: c.entry.Case, Record: c.entry.Record}
	if len(c.header) == 0 {
		line.Line, line.Detail = fetchNotChecked, "the page does not carry this case's case_bundle header, which the reply is checked against"
		return line, nil
	}
	request, err := evidencebook.EncodeRequest(evidencebook.EvidenceRequest{
		Profile:    evidencebook.ProfileID,
		Subject:    evidencebook.Subject{Kind: evidencebook.SubjectRecord, Digest: c.entry.Record},
		Derivation: store.DerivationRecordPayload,
		Coverage:   evidencebook.Coverage{ExpectedPin: page.pin},
	}, evidencebook.MediaTypeJSON)
	if err != nil {
		line.Line, line.Detail = fetchNotChecked, "the request could not be formed: "+err.Error()
		return line, nil
	}
	ex := httpExchange(ctx, client, http.MethodPost, target, request)
	switch {
	case ex.err != nil && errors.Is(ex.err, errTooLarge) && ex.status == http.StatusOK:
		line.Line, line.Detail = fetchUnverified, ex.err.Error()
		return line, nil
	case ex.err != nil:
		line.Line, line.Detail = fetchNoAnswer, ex.err.Error()
		return line, nil
	case ex.status != http.StatusOK:
		line.Line, line.Detail = fetchNoAnswer, fmt.Sprintf("HTTP %d is not a reply", ex.status)
		return line, nil
	case ex.contentType != evidencebook.MediaTypeJSON:
		line.Line, line.Detail = fetchNoAnswer, fmt.Sprintf("the Content-Type %q is not the request's", ex.contentType)
		return line, nil
	}
	if !replyMarked(ex.body) {
		// A gateway's or proxy's error object is not a reply (-05 "Asking").
		line.Line, line.Detail = fetchNoAnswer, "the body is neither an envelope nor a refusal"
		return line, nil
	}
	got, err := store.VerifyRecordPayloadReply(
		evidencebook.Message{Octets: request, MediaType: evidencebook.MediaTypeJSON},
		evidencebook.Message{Octets: ex.body, MediaType: evidencebook.MediaTypeJSON},
		keys, page.pin, c.header)
	switch {
	case err != nil:
		line.Line, line.Detail = fetchUnverified, cli.SafeError(err)
	case got.Refusal != nil:
		line.Line, line.Detail = fetchRefused, got.Refusal.Reason
		if got.Refusal.Reason == evidencebook.ReasonRequestMalformed {
			// The profile's reason for a version the holder does not answer. The
			// request is this command's own, so it is not shown as its fault.
			line.Detail = "this book can't answer this version, " + evidencebook.ProfileID + " (" + got.Refusal.Reason + ")"
		}
		if note := got.Refusal.Detail; note != "" {
			// The holder's words, quoted (no control character is printed) and
			// cut: the reason is what counts, and the note is checked by nobody.
			line.Detail += "; the holder adds, unchecked: " + strconv.Quote(cutText(note, fetchNoteMax))
		}
	default:
		return line, got.Payload
	}
	return line, nil
}

// fetchNoteMax is how much of a holder's note on a refusal a line shows.
const fetchNoteMax = 400

// cutText is s, or its first limit characters and an ellipsis.
func cutText(s string, limit int) string {
	if r := []rune(s); len(r) > limit {
		return string(r[:limit]) + "…"
	}
	return s
}

// replyMarked reports whether a 200 body is a JSON object naming
// artifact_digest or reason at its top level, as a reply does; anything else
// is not a reply (capsule-evidence `http ask`, classifyHTTPReply).
func replyMarked(body []byte) bool {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(body, &top); err != nil {
		return false
	}
	_, envelope := top["artifact_digest"]
	_, refusal := top["reason"]
	return envelope || refusal
}

// fetchSelection is which cases the auditor asked for.
type fetchSelection struct {
	cases []string
	all   bool
}

func (s fetchSelection) asks(c pageCase) bool {
	return s.all || slices.Contains(s.cases, c.entry.Case) || slices.Contains(s.cases, c.entry.Record)
}

// fetchCases makes one line per case of a trusted page. The case set is
// checked first, before anything is sent: a set with a finding of no one
// case is not fetched from. Then each case the page leaves out and the
// auditor asked for is fetched from origin, and the set is checked again with
// every fetched bundle (report.VerifyCaseSet with CaseSetOptions.Fetched), so
// a fetched case is checked exactly as a carried one. A case neither carried
// nor fetched is not checked. failed is set when the set check found
// anything or a reply failed verification, open when a case asked for was
// refused, not answered or not checked.
func fetchCases(ctx context.Context, trusted trustedPage, sel fetchSelection, origin *url.URL, allowPrivate bool, keys evidencebook.ResponderKeys, producerKeys []cosekey.Key) (result fetchResult, failed, open bool, err error) {
	lines := make([]fetchCase, len(trusted.cases))
	for i, pc := range trusted.cases {
		lines[i] = fetchCase{Case: pc.entry.Case, Record: pc.entry.Record}
	}
	before, err := report.VerifyCaseSet(trusted.bundle, report.CaseSetOptions{CheckpointKey: keys.Checkpoint, ProducerKeys: producerKeys})
	if err != nil {
		return fetchResult{}, false, false, refused(fmt.Errorf("the page's case set does not check, so nothing is fetched: %w", err))
	}
	if stopped, rest := preflightLines(trusted, slices.Clone(lines), before); len(rest) > 0 {
		result.Cases, result.Findings = stopped, rest
		return result, true, true, nil
	}
	client := fetchClient(allowPrivate)
	var discovery error
	fetched := map[string][]byte{}
	for i, pc := range trusted.cases {
		switch {
		case pc.payload != nil:
			// Carried: its line comes from the set check below.
		case !sel.asks(pc):
			lines[i].Line = fetchNotChecked
		default:
			if result.RequestURL == "" && discovery == nil {
				result.RequestURL, discovery = discoverRequestURL(ctx, client, origin, allowPrivate)
				if discovery != nil && !errors.Is(discovery, cli.ErrNoAnswer) {
					return fetchResult{}, false, false, discovery
				}
			}
			if discovery != nil {
				lines[i].Line, lines[i].Detail = fetchNoAnswer, cli.SafeError(discovery)
			} else {
				var payload []byte
				if lines[i], payload = fetchOne(ctx, client, result.RequestURL, pc, trusted, keys); payload != nil {
					fetched[pc.entry.Record] = payload
				}
			}
		}
	}
	coverage, err := report.VerifyCaseSet(trusted.bundle, report.CaseSetOptions{CheckpointKey: keys.Checkpoint, Fetched: fetched, ProducerKeys: producerKeys})
	if err != nil {
		return fetchResult{}, false, false, refused(fmt.Errorf("the page's case set does not check: %w", err))
	}
	result.Cases, result.Findings = caseLines(trusted, lines, fetched, coverage)
	failed, open = fetchOutcome(result, coverage, trusted, sel)
	return result, failed, open, nil
}

// preflightLines is the set check before anything is sent: the carried
// cases' lines and every finding no line shows. When there is such a
// finding the fetch stops there, and each case not carried is not checked.
func preflightLines(trusted trustedPage, lines []fetchCase, coverage report.CaseSetCoverage) ([]fetchCase, []string) {
	lines, rest := caseLines(trusted, lines, nil, coverage)
	for i := range lines {
		if lines[i].Line == "" {
			lines[i].Line = fetchNotChecked
		}
	}
	return lines, rest
}

// fetchOutcome is whether a fetch failed (any finding of the set check, or
// a line that failed) and whether it left a case asked for open.
func fetchOutcome(result fetchResult, coverage report.CaseSetCoverage, trusted trustedPage, sel fetchSelection) (failed, open bool) {
	failed = len(coverage.Findings) > 0
	for i, line := range result.Cases {
		switch line.Line {
		case fetchFailed, fetchUnverified, fetchCarriedBad:
			failed = true
		case fetchRefused, fetchNoAnswer:
			open = true
		case fetchNotChecked:
			open = open || sel.asks(trusted.cases[i])
		}
	}
	return failed, open
}

// caseLines completes the lines of the carried and fetched cases from the
// set check, matching each to its check line by record id in the set's
// order (a set may list one record twice, which is itself a finding), and
// returns every finding no completed line shows, so none is lost.
func caseLines(trusted trustedPage, lines []fetchCase, fetched map[string][]byte, coverage report.CaseSetCoverage) ([]fetchCase, []string) {
	byRecord := map[string][]report.CaseLine{}
	for _, cl := range coverage.Cases {
		byRecord[cl.Record] = append(byRecord[cl.Record], cl)
	}
	// Findings are counted, not just matched: two cases may state the same
	// finding, and each line shows only its own.
	shown := map[string]int{}
	for i, pc := range trusted.cases {
		var cl report.CaseLine
		queue, listed := byRecord[pc.entry.Record]
		if listed = listed && len(queue) > 0; listed {
			cl, byRecord[pc.entry.Record] = queue[0], queue[1:]
		}
		_, wasFetched := fetched[pc.entry.Record]
		if pc.payload == nil && !wasFetched {
			continue
		}
		switch {
		case !listed:
			lines[i].Detail = "the case set check names no line for this case"
		case len(cl.Findings) > 0:
			lines[i].Detail = strings.Join(cl.Findings, "; ")
		}
		for _, f := range cl.Findings {
			shown[f]++
		}
		ok := listed && len(cl.Findings) == 0
		switch {
		case pc.payload != nil && ok:
			lines[i].Line = fetchCarried
		case pc.payload != nil:
			lines[i].Line = fetchCarriedBad
		case ok && cl.Fetched:
			lines[i].Line = fetchChecked
		default:
			lines[i].Line = fetchFailed
		}
	}
	var rest []string
	for _, f := range coverage.Findings {
		if shown[f] > 0 {
			shown[f]--
			continue
		}
		rest = append(rest, f)
	}
	return lines, rest
}

// reportFetchCommand is `capsulectl book report fetch`.
func reportFetchCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "fetch", Short: "Fetch a case a sealed report page lists but does not carry from its holder, and check it", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		f := c.Flags()
		path, _ := f.GetString("page")
		checkpointKey, _ := f.GetString("checkpoint-key")
		responderKey, _ := f.GetString("responder-key")
		endpoint, _ := f.GetString("endpoint")
		allowPrivate, _ := f.GetBool("allow-private-network")
		wanted, _ := f.GetStringArray("page-case")
		all, _ := f.GetBool("all")
		if path == "" || checkpointKey == "" || responderKey == "" || endpoint == "" || (len(wanted) == 0) == !all {
			return cli.InputError("--page, --checkpoint-key and --responder-key (the holder's keys, obtained from the holder, never from the page), --endpoint (the holder's origin) and one of --page-case or --all are required")
		}
		page, err := cli.ReadBundleInput(path)
		if err != nil {
			return err
		}
		producerKeys, err := candidateKeys(c)
		if err != nil {
			return err
		}
		trusted, err := trustPage(page, checkpointKey)
		if err != nil {
			return err
		}
		for _, id := range wanted {
			if !slices.ContainsFunc(trusted.cases, func(pc pageCase) bool { return pc.entry.Case == id || pc.entry.Record == id }) {
				return cli.InputError("--page-case " + id + " is not a case this page lists")
			}
		}
		origin, err := fetchURL(endpoint, "--endpoint", allowPrivate)
		if err != nil {
			return err
		}
		// Each exchange is bounded by the client's own timeout; the command's
		// context only cancels.
		keys := evidencebook.ResponderKeys{Signer: strings.ToLower(responderKey), Checkpoint: strings.ToLower(checkpointKey)}
		result, failed, open, err := fetchCases(c.Context(), trusted, fetchSelection{cases: wanted, all: all}, origin, allowPrivate, keys, producerKeys)
		if err != nil {
			return err
		}
		result.Page = path
		if err := cli.Output(c, result); err != nil {
			return err
		}
		switch {
		case failed:
			return errors.New("a fetched case failed its check or its reply failed verification")
		case open:
			return errors.Join(cli.ErrPartial, errors.New("a case asked for was refused, not answered or not checked"))
		}
		return nil
	}}
	f := cmd.Flags()
	f.String("page", "", "The sealed report page whose cases to fetch")
	f.String("checkpoint-key", "", "The holder's checkpoint key (64-hex), obtained from the holder: the page must be anchored under it")
	f.String("responder-key", "", "The holder's responder key (64-hex), obtained from the holder: each reply must be signed under it")
	f.String("endpoint", "", "The holder's origin (https://host): its /.well-known/evidence-manifest names the request URL")
	f.StringArray("page-case", nil, "A case the page lists, by case id or record id (repeat for each)")
	f.Bool("all", false, "Fetch every case the page lists but does not carry (carried cases are always checked from the page)")
	f.StringArray("candidate-key-file", nil, "A public COSE_Key file (CBOR) of the ML-DSA key that signed records of the page or of a fetched case, obtained from the holder; without it such a record is not checked (repeatable). An Ed25519 record needs none")
	f.Bool("allow-private-network", false, "Reach loopback, private and link-local hosts and plain http, such as a `book serve` on this machine")
	return cmd
}
