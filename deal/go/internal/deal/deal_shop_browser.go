// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
	"golang.org/x/net/websocket"
)

// The browser of one purchase at a test shop, and the recorder that stays with
// it (actionstate#4376). The recorder notes every tab and every call of the
// checkout's tools from the start to the end, so a later command can tell
// whether another program submitted; it notes no input, no answer and no
// address. In the holding folder:
//
//	shop/HOLD/browser/       the browser's profile, with the shop's session
//	shop/HOLD/watch.jsonl    the run's id, then a line for each tab and call
//	shop/HOLD/watch.lock     held while the recorder listens
//	shop/HOLD/browser.lock   held until recorder and browser are both gone
//	shop/HOLD/page.json      the tab and the checkout of this purchase
const (
	shopProfileDir  = "browser"
	shopWatchFile   = "watch.jsonl"
	shopWatchLock   = "watch.lock"
	shopBrowserLock = "browser.lock"
	// shopPortFile is where the browser writes its debugging port and path.
	shopPortFile = "DevToolsActivePort"
	// debugCaller is the one origin the browser lets connect. No web page can
	// have it: .invalid names nothing.
	debugCaller = "http://deal-shop.invalid"
	debugAnswer = 20 * time.Second
	// tabAnswer is how long the tab may take over the first thing it is asked.
	// One that crashed before never answers, and nothing says so.
	tabAnswer      = 3 * time.Second
	maxDebugAnswer = 4 * maxWrappedObject
)

// shopBrowser is a started browser.
type shopBrowser interface {
	Kill() error
	Wait() error
}

type chromeProcess struct{ *exec.Cmd }

func (p chromeProcess) Kill() error { return p.Process.Kill() }

// launchChrome starts the browser and hands it the lock's open file.
func launchChrome(path string, args []string, lock *os.File) (shopBrowser, error) {
	cmd := exec.Command(path, args...)
	cmd.ExtraFiles = []*os.File{lock}
	if err := cmd.Start(); err != nil {
		return nil, cli.InputError("the browser named by --chrome does not start")
	}
	return chromeProcess{cmd}, nil
}

// debugMessage is one message of the browser's debugging protocol: an answer
// has the id of its request, an event a method.
type debugMessage struct {
	ID      int             `json:"id"`
	Method  string          `json:"method"`
	Session string          `json:"sessionId"`
	Params  json.RawMessage `json:"params"`
	Result  json.RawMessage `json:"result"`
	Error   json.RawMessage `json:"error"`
}

// errBrowserLost is every end of a connection. Its reason is not told, since
// the library's errors hold the browser's address.
var errBrowserLost = shopFailed("the connection to the browser of deal shop broke")

// errRefused is the browser's own error in answer to a request.
var errRefused = shopFailed("the browser refused")

// The page's tab stopped while this tool listened, or doesn't answer at all. This
// tool never loads the page again itself: one reached by a form could send the
// form a second time.
const (
	tabCrashed = "the page in the browser stopped working"
	tabSilent  = "the page in the browser does not answer"
	tabReload  = "load the same address again in that same tab, then run this command again"
)

var (
	errTabCrashed = shopFailed(tabCrashed + ": " + tabReload)
	errTabSilent  = shopFailed(tabSilent + ": " + tabReload)
)

// debugConn is one connection to the browser, used by one goroutine. Messages
// are taken in the order they came: event sees each event before the answer of
// a request made after it.
type debugConn struct {
	ws    *websocket.Conn
	last  int
	event func(debugMessage) error
	limit time.Time // when set, no wait goes on and no request starts after it
	ended error     // when set, nothing more is sent or taken, and this is why
}

// dialBrowser connects to the browser whose profile this is, on this machine
// only. The path in the file is that browser's own, so another program on an
// old file's port is not taken for it.
func dialBrowser(ctx context.Context, profile string) (*debugConn, string, error) {
	raw, err := os.ReadFile(filepath.Join(profile, shopPortFile))
	if err != nil {
		return nil, "", errBrowserLost
	}
	port, path, _ := strings.Cut(strings.TrimSpace(string(raw)), "\n")
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 || !strings.HasPrefix(path, "/devtools/browser/") {
		return nil, "", errBrowserLost
	}
	config, err := websocket.NewConfig("ws://127.0.0.1:"+port+path, debugCaller)
	if err != nil {
		return nil, "", errBrowserLost
	}
	config.Dialer = &net.Dialer{Timeout: 5 * time.Second}
	ctx, cancel := context.WithTimeout(ctx, debugAnswer)
	defer cancel()
	ws, err := config.DialContext(ctx)
	if err != nil {
		return nil, "", errBrowserLost
	}
	ws.MaxPayloadBytes = maxDebugAnswer
	return &debugConn{ws: ws}, port, nil
}

// within is until, or the connection's limit when that comes first.
func (d *debugConn) within(until time.Time) time.Time {
	if !d.limit.IsZero() && (until.IsZero() || d.limit.Before(until)) {
		return d.limit
	}
	return until
}

func (d *debugConn) send(session, method string, params any) (int, error) {
	if d.ended != nil {
		return 0, d.ended
	}
	d.last++
	m := map[string]any{"id": d.last, "method": method, "params": params}
	if session != "" {
		m["sessionId"] = session
	}
	if d.ws.SetWriteDeadline(d.within(time.Now().Add(debugAnswer))) != nil || websocket.JSON.Send(d.ws, m) != nil {
		return 0, errBrowserLost
	}
	return d.last, nil
}

// next takes one message, and hands an event on. until zero waits without end.
func (d *debugConn) next(until time.Time) (debugMessage, error) {
	var m debugMessage
	if d.ws.SetReadDeadline(d.within(until)) != nil || websocket.JSON.Receive(d.ws, &m) != nil {
		return m, errBrowserLost
	}
	if m.Method != "" && d.event != nil {
		err := d.event(m)
		if errors.Is(err, errTabCrashed) {
			d.ended = err
		}
		return m, err
	}
	return m, nil
}

// call sends a request and waits for its answer.
func (d *debugConn) call(session, method string, params, out any) error {
	id, err := d.send(session, method, params)
	if err != nil {
		return err
	}
	until := time.Now().Add(debugAnswer)
	for {
		m, err := d.next(until)
		if err != nil {
			return err
		}
		if m.ID != id {
			continue
		}
		if m.Error != nil {
			return fmt.Errorf("%w %s", errRefused, method)
		}
		if out != nil && json.Unmarshal(m.Result, out) != nil {
			return shopFailed("the browser's answer to %s does not read", method)
		}
		return nil
	}
}

type targetInfo struct {
	ID   string `json:"targetId"`
	Type string `json:"type"`
	URL  string `json:"url"`
}

// watchLine is one line of watch.jsonl.
type watchLine struct {
	Run  string `json:"run,omitempty"`
	Tab  string `json:"tab,omitempty"`
	Call string `json:"call,omitempty"`
	Tool string `json:"tool,omitempty"`
}

// shopWatched is what the recorder noted.
type shopWatched struct {
	run   string
	tabs  []string
	calls []watchLine
}

// watched reads the recorder's notes. A last line without its end is one being
// written, and is left for the next read.
func (h *shopHold) watched() (w shopWatched, err error) {
	raw, err := os.ReadFile(filepath.Join(h.dir, shopWatchFile))
	if err != nil {
		return w, err
	}
	raw = raw[:bytes.LastIndexByte(raw, '\n')+1]
	lines := bufio.NewScanner(bytes.NewReader(raw))
	for lines.Scan() {
		var l watchLine
		if err := json.Unmarshal(lines.Bytes(), &l); err != nil {
			return w, shopFailed("the recorder's notes in %s are damaged", shopWatchFile)
		}
		switch {
		case l.Run != "":
			w.run = l.Run
		case l.Call != "":
			w.calls = append(w.calls, l)
		case l.Tab != "" && !slices.Contains(w.tabs, l.Tab):
			w.tabs = append(w.tabs, l.Tab)
		}
	}
	return w, lines.Err()
}

// free is whether nobody holds one of the folder's locks. A folder that never
// had the file has nobody.
func (h *shopHold) free(lock string) bool {
	path := filepath.Join(h.dir, lock)
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return true
	}
	f, err := lockShopFile(path)
	if err != nil || f == nil {
		return false
	}
	return f.Close() == nil
}

// browserGone is whether recorder and browser are both known to have ended.
func (h *shopHold) browserGone() bool { return h.free(shopWatchLock) && h.free(shopBrowserLock) }

func (h *shopHold) profile() string { return filepath.Join(h.dir, shopProfileDir) }

// cleanShopBrowser runs the clean-up when a payment was closed and the deal's
// folder holds the shop's session, its own or in a browser's profile. It says what
// failed and returns nothing: the payment stays closed.
func (s *dealSession) cleanShopBrowser(ctx context.Context, dealID string, say io.Writer) {
	h, _ := s.shopHoldOfDeal(dealID)
	if h == nil {
		return
	}
	if _, err := os.Stat(h.profile()); err == nil || len(h.Cookies) > 0 || h.Nonce != "" {
		s.cleanShopHolds(ctx, say)
	}
}

// shopBrowserStarted is what deal shop browser prints once the recorder listens.
type shopBrowserStarted struct {
	Hold     string `json:"hold"`
	TestShop bool   `json:"test_shop"`
	Address  string `json:"debugging_address"`
	Tab      string `json:"tab"`
	Note     string `json:"note"`
}

// shopRecorder is a run of deal shop browser.
type shopRecorder struct {
	h       *shopHold
	run     string
	start   string // the address the tab is sent to; it may hold a key
	watch   *os.File
	browser *os.File
	log     *os.File
	conn    *debugConn
	tabs    map[string]string // by debugging session
	first   string            // the first tab's session
	hearing func()            // a test holds an event back here
}

const shopBrowserLong = `Start a browser for one purchase at a test shop, and record in it, until the
browser closes, which tabs it has and which calls of the checkout's tools are
made. Run it in the background and leave it running: without it, deal shop
submit sends no order.

Drive the browser at the printed address, in the one tab that is open. A second
tab, whatever it shows, ends the right to submit in this browser. The browser
has a profile of its own inside the folder. It is deleted once the payment is
closed and the browser is shut.`

// shopBrowse is `deal shop browser`. It holds the store's lock only to prepare
// the folder and to clean up, so the other commands run beside it.
func shopBrowse(c *cobra.Command, _ []string) error {
	ctx, stop := signal.NotifyContext(c.Context(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	chrome, _ := c.Flags().GetString("chrome")
	if chrome == "" {
		return cli.InputError("--chrome is required: the path of Chrome or Chromium")
	}
	r := &shopRecorder{tabs: map[string]string{}, hearing: shopSeamsOf(ctx).hearing}
	defer r.close()
	port := 0
	err := runDeal(c, false, func(ctx context.Context, s *dealSession, _ string, _ []sealedEvent) (err error) {
		s = s.root()
		s.cleanShopHolds(ctx, c.ErrOrStderr())
		port, err = r.prepare(ctx, c, s)
		return err
	})
	if err != nil {
		return err
	}
	args := []string{"--user-data-dir=" + r.h.profile(), "--remote-debugging-port=0", "--remote-allow-origins=" + debugCaller,
		"--enable-features=WebMCP", "--no-first-run", "--no-default-browser-check", "--use-mock-keychain", "--password-store=basic",
		fmt.Sprintf("--host-resolver-rules=MAP %s:80 127.0.0.1:%d", shopHost(r.h.Origin), port)}
	if headless, _ := c.Flags().GetBool("headless"); headless {
		args = append(args, "--headless=new")
	}
	if err = r.record(ctx, c, chrome, append(args, "about:blank")); ctx.Err() != nil {
		err = nil // the person ended it
	}
	r.close()
	// The clean-up runs also when a signal ended the recorder.
	last, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	c.SetContext(last)
	return errors.Join(err, runDeal(c, false, func(ctx context.Context, s *dealSession, _ string, _ []sealedEvent) error {
		s.root().cleanShopHolds(ctx, c.ErrOrStderr())
		return nil
	}))
}

// prepare takes the folder's locks and makes it ready for a new run, and
// returns the port the test shop listens on.
func (r *shopRecorder) prepare(ctx context.Context, c *cobra.Command, s *dealSession) (int, error) {
	id, _ := c.Flags().GetString("hold")
	h, err := s.shopHoldOf(id)
	if err != nil {
		return 0, err
	}
	if err := h.pageShop(); err != nil {
		return 0, err
	}
	if err := s.shopAttemptOpen(ctx, h); err != nil {
		return 0, err
	}
	for lock, f := range map[string]**os.File{shopWatchLock: &r.watch, shopBrowserLock: &r.browser} {
		if *f, err = lockShopFile(filepath.Join(h.dir, lock)); err != nil {
			return 0, err
		}
		if *f == nil {
			return 0, shopFailed("this folder's browser still runs: nothing was started")
		}
	}
	port, _ := c.Flags().GetInt("shop-port")
	switch {
	case port < 1 || port > 65535:
		return 0, cli.InputError("--shop-port is a port of this machine")
	case h.Port == 0:
		h.Port = port
		if err := h.save(ctx); err != nil {
			return 0, err
		}
	case c.Flags().Changed("shop-port") && port != h.Port:
		return 0, cli.InputError(fmt.Sprintf("this folder's shop listens on port %d: another port is another shop, and needs a folder of its own", h.Port))
	}
	r.h, r.start = h, h.Origin+"/"
	p, err := h.page()
	if err != nil {
		return 0, err
	}
	if p != nil {
		// Nobody listened between the two runs.
		if err := p.onlyRead(ctx, h, pageRecorderStopped); err != nil {
			return 0, err
		}
		r.start = p.Address
	}
	if err := os.MkdirAll(h.profile(), 0o700); err != nil {
		return 0, notWritten(err)
	}
	if err := os.Remove(filepath.Join(h.profile(), shopPortFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return 0, notWritten(err)
	}
	if r.run, err = randomHex(8); err != nil {
		return 0, err
	}
	if r.log, err = os.OpenFile(filepath.Join(h.dir, shopWatchFile), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600); err != nil {
		return 0, notWritten(err)
	}
	return h.Port, r.note(watchLine{Run: r.run})
}

func (r *shopRecorder) note(l watchLine) error {
	raw, err := json.Marshal(l)
	if err == nil {
		_, err = r.log.Write(append(raw, '\n'))
	}
	if err != nil {
		return shopFailed("the recorder could not write its notes, so it stopped")
	}
	return nil
}

// close lets go of the locks. browser.lock stays held by a browser that still
// runs: closing this copy does not free it.
func (r *shopRecorder) close() {
	for _, f := range []**os.File{&r.watch, &r.browser, &r.log} {
		if *f != nil {
			_ = (*f).Close()
			*f = nil
		}
	}
}

// record starts the browser and notes what happens in it until it ends.
func (r *shopRecorder) record(ctx context.Context, c *cobra.Command, chrome string, args []string) (err error) {
	browser, err := shopSeamsOf(ctx).launch(chrome, args, r.browser)
	if err != nil {
		return err
	}
	exited := make(chan struct{})
	go func() { _ = browser.Wait(); close(exited) }()
	defer func() {
		// The browser does not outlive its recorder.
		if r.conn != nil {
			_, _ = r.conn.send("", "Browser.close", map[string]any{})
			_ = r.conn.ws.Close()
		}
		select {
		case <-exited:
		case <-time.After(5 * time.Second):
			_ = browser.Kill()
			<-exited
		}
	}()
	port := ""
	for deadline := time.Now().Add(debugAnswer); ; {
		if r.conn, port, err = dialBrowser(ctx, r.h.profile()); err == nil {
			break
		}
		select {
		case <-exited:
			return shopFailed("the browser ended before the recorder could listen")
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			return shopFailed("the browser did not open its debugging port")
		}
	}
	defer context.AfterFunc(ctx, func() { _ = r.conn.ws.Close() })()
	r.conn.event = r.heard
	if err := r.conn.call("", "Target.setAutoAttach", map[string]any{"autoAttach": true, "waitForDebuggerOnStart": true, "flatten": true,
		"filter": []map[string]any{{"type": "page"}}}, nil); err != nil {
		return err
	}
	for until := time.Now().Add(debugAnswer); r.first == ""; {
		if _, err := r.conn.next(until); err != nil {
			return err
		}
	}
	// The recorder listens to this tab already, so nothing the shop's first page
	// does is missed.
	if err := r.conn.call(r.first, "WebMCP.enable", map[string]any{}, nil); err != nil {
		return err
	}
	if err := r.conn.call(r.first, "Page.navigate", map[string]any{"url": r.start}, nil); err != nil {
		return err
	}
	// Written at once: cli.Output's object would be held until the command ends.
	if err := json.NewEncoder(c.OutOrStdout()).Encode(shopBrowserStarted{Hold: r.h.id, TestShop: true, Address: "http://127.0.0.1:" + port, Tab: r.tabs[r.first],
		Note: "the recorder runs until this browser closes. Work in this one tab; then run deal shop page --hold " + r.h.id}); err != nil {
		return err
	}
	for {
		if _, err := r.conn.next(time.Time{}); err != nil {
			if errors.Is(err, errBrowserLost) {
				return nil // the browser was closed, or this command was ended
			}
			return err
		}
	}
}

// heard notes a tab before anything else is done with it, and each call of the
// checkout's tools. A call without a name is of a tool that was gone already.
func (r *shopRecorder) heard(m debugMessage) error {
	var e struct {
		Session string     `json:"sessionId"`
		Target  targetInfo `json:"targetInfo"`
		Tool    string     `json:"toolName"`
		Call    string     `json:"invocationId"`
	}
	if m.Method != "Target.attachedToTarget" && m.Method != "WebMCP.toolInvoked" {
		return nil
	}
	if err := json.Unmarshal(m.Params, &e); err != nil {
		return shopFailed("the browser's event %s does not read, so the recorder stopped", m.Method)
	}
	r.hearing()
	if m.Method == "WebMCP.toolInvoked" {
		if e.Tool != "" && e.Tool != pageReadTool && e.Tool != pageSubmitTool {
			return nil
		}
		return r.note(watchLine{Call: e.Call, Tool: e.Tool, Tab: r.tabs[m.Session]})
	}
	if err := r.note(watchLine{Tab: e.Target.ID}); err != nil {
		return err
	}
	r.tabs[e.Session] = e.Target.ID
	if r.first == "" {
		r.first = e.Session
	}
	// Sent together: some versions answer the first only after the second.
	if _, err := r.conn.send(e.Session, "WebMCP.enable", map[string]any{}); err != nil {
		return err
	}
	_, err := r.conn.send(e.Session, "Runtime.runIfWaitingForDebugger", map[string]any{})
	return err
}

// pageLink is a command's own connection to the tab: one debugging session
// listens and calls, the other reads the list of tools.
type pageLink struct {
	conn         *debugConn
	tab          pageTab
	id           string // the tab's
	ear, lister  string
	added        []pageTool
	answered     map[string]*pageAnswer
	origin       string
	clock        func() time.Time
	lastCall     string // the browser's id of our last call
	reading      bool   // a call of the reading tool waits
	afterInvoked func(id string) error
}

// linkPage connects to the shop's tab: the one named, else the pinned one when
// it is still there, else the only one that shows the shop.
func (h *shopHold) linkPage(ctx context.Context, tab, pinned string) (l *pageLink, err error) {
	conn, _, err := dialBrowser(ctx, h.profile())
	if err != nil {
		return nil, err
	}
	l = &pageLink{conn: conn, origin: h.Origin, answered: map[string]*pageAnswer{}, clock: cli.Clock}
	defer func() {
		if err != nil {
			_ = conn.ws.Close()
		}
	}()
	var list struct {
		Targets []targetInfo `json:"targetInfos"`
	}
	for until := time.Now().Add(pageLoad); ; time.Sleep(50 * time.Millisecond) {
		list.Targets = nil
		if err := conn.call("", "Target.getTargets", map[string]any{}, &list); err != nil {
			return nil, err
		}
		// A tab has no address while it goes from one page to the next.
		if !slices.ContainsFunc(list.Targets, func(t targetInfo) bool { return t.Type == "page" && t.URL == "" }) || time.Now().After(until) {
			break
		}
	}
	var found []string
	for _, t := range list.Targets {
		at := pageOrigin(t.URL)
		if t.Type == "page" && at == h.Origin && (tab == "" || t.ID == tab) {
			found = append(found, t.ID)
		}
	}
	if slices.Contains(found, pinned) {
		found = []string{pinned}
	}
	if len(found) != 1 {
		return nil, shopFailed("%d tabs of this folder's browser show %s, and one is needed (--tab names one)", len(found), h.Origin)
	}
	l.id = found[0]
	conn.event = l.heard
	for _, session := range []*string{&l.ear, &l.lister} {
		var got struct {
			Session string `json:"sessionId"`
		}
		if err := conn.call("", "Target.attachToTarget", map[string]any{"targetId": l.id, "flatten": true}, &got); err != nil {
			return nil, err
		}
		*session = got.Session
	}
	until := time.Now().Add(tabAnswer)
	conn.limit = until
	err = conn.call(l.ear, "Page.enable", map[string]any{}, nil)
	if errors.Is(err, errBrowserLost) && !time.Now().Before(until) {
		// The tab, or the whole browser.
		conn.limit = time.Now().Add(tabAnswer)
		if perr := conn.call("", "Browser.getVersion", map[string]any{}, nil); perr == nil || errors.Is(perr, errRefused) {
			err = errTabSilent
		} else {
			err = perr
		}
	}
	conn.limit = time.Time{}
	if err == nil {
		err = conn.call(l.ear, "WebMCP.enable", map[string]any{}, nil)
	}
	if err != nil {
		return nil, err
	}
	return l, nil
}

func (l *pageLink) close() { _ = l.conn.ws.Close() }

// pageOrigin is the origin of an address, "" when it is no shop's.
func pageOrigin(address string) string {
	scheme, rest, ok := strings.Cut(address, "://")
	if !ok {
		return ""
	}
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		rest = rest[:i]
	}
	origin, err := shopOrigin(scheme + "://" + rest)
	if err != nil {
		return ""
	}
	return origin
}

func (l *pageLink) heard(m debugMessage) error {
	// This connection has sessions of its one tab only.
	if m.Method == "Inspector.targetCrashed" {
		return errTabCrashed
	}
	if m.Session == l.lister && l.lister != "" {
		if m.Method == "WebMCP.toolsAdded" {
			var e struct {
				Tools []pageTool `json:"tools"`
			}
			if err := json.Unmarshal(m.Params, &e); err != nil {
				return shopFailed("the browser's list of tools does not read")
			}
			l.added = append(l.added, e.Tools...)
		}
		return nil
	}
	if m.Session != l.ear || l.ear == "" {
		return nil
	}
	moves := l.tab.moves
	a, err := l.tab.event(m.Method, m.Params, l.clock())
	if err == nil && l.reading && l.tab.moves != moves {
		return errPageLeft
	}
	if a != nil {
		var e struct {
			Call string `json:"invocationId"`
		}
		_ = json.Unmarshal(m.Params, &e)
		l.answered[e.Call] = a
	}
	return err
}

// list takes the tab's tools whole. Enabling a session anew makes the browser
// tell it all the tools of the page shown now.
func (l *pageLink) list() error {
	if err := l.conn.call(l.lister, "WebMCP.disable", map[string]any{}, nil); err != nil {
		return err
	}
	// A change that the listening session tells of from here on makes this list
	// stale before it is whole.
	l.added, l.tab.fresh = nil, true
	if err := l.conn.call(l.lister, "WebMCP.enable", map[string]any{}, nil); err != nil {
		return err
	}
	// The browser tells the tools after it answered; the next call takes in what
	// came meanwhile.
	time.Sleep(150 * time.Millisecond)
	var tree struct {
		Tree struct {
			Frame pageFrame `json:"frame"`
		} `json:"frameTree"`
	}
	if err := l.conn.call(l.lister, "Page.getFrameTree", map[string]any{}, &tree); err != nil {
		return err
	}
	if !l.tab.fresh {
		return shopFailed("the page or its tools changed while they were read")
	}
	l.tab.listed(tree.Tree.Frame, l.added)
	return nil
}

// settle takes in all that the browser told of the tab so far.
func (l *pageLink) settle() error {
	return l.conn.call(l.ear, "Page.getFrameTree", map[string]any{}, nil)
}

// find is the page's one tool of that name, waiting a little for a page that is
// still loading.
func (l *pageLink) find(name string, wait time.Duration) (t pageTool, err error) {
	for until := time.Now().Add(wait); ; {
		lerr := l.list()
		if errors.Is(lerr, errBrowserLost) || errors.Is(lerr, errTabCrashed) {
			l.tab.lost()
			return t, lerr
		}
		if t, err = l.tab.match(name, l.origin); err == nil && lerr == nil {
			return t, nil
		}
		err = errors.Join(err, lerr)
		if time.Now().After(until) {
			return t, err
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// errPageLeft is that the page went away while its reading tool was asked. The
// browser then tells neither the call's id nor an answer.
var errPageLeft = shopFailed("the page moved on while the checkout was read")

// invoke makes one call of a tool, with an empty input, and waits for what
// comes of it. sent is whether the browser may have made the call. An answer that does
// not come in time ends the listening.
func (l *pageLink) invoke(t pageTool) (a *pageAnswer, sent bool, err error) {
	var got struct {
		Call string `json:"invocationId"`
	}
	l.reading = t.Name == pageReadTool
	defer func() { l.reading = false }()
	params := map[string]any{"frameId": t.Frame, "toolName": t.Name, "input": map[string]any{}}
	if err := l.conn.call(l.ear, "WebMCP.invokeTool", params, &got); err != nil || got.Call == "" {
		if errors.Is(err, errPageLeft) || errors.Is(err, errTabCrashed) {
			return nil, true, err
		}
		// Only the browser's own refusal says that no call was made.
		if errors.Is(err, errRefused) {
			return nil, false, shopFailed("the browser did not take the call of %s", t.Name)
		}
		return nil, true, errors.Join(shopFailed("the browser gave no usable id for the call of %s, and the call may have been made", t.Name), err)
	}
	l.tab.called(got.Call, t)
	l.lastCall = got.Call
	if l.afterInvoked != nil {
		if err := l.afterInvoked(got.Call); err != nil {
			return nil, true, err
		}
	}
	for until := time.Now().Add(shopTimeout); l.answered[got.Call] == nil; {
		if _, err := l.conn.next(until); errors.Is(err, errPageLeft) {
			return nil, true, err
		} else if err != nil {
			l.tab.lost()
			return nil, true, err
		}
	}
	return l.answered[got.Call], true, nil
}
