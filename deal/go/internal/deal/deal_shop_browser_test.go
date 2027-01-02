// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	webshop "github.com/action-state-group/actionstate/deal/go/test/webmcpshop/shop"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/websocket"
)

// standIn is a browser for one test shop that speaks the debugging protocol as
// Chrome 161 was measured to (pageRecordings, and the trials named in
// actionstate#4376). Its pages' tools call the shop over HTTP as the shop's own
// page.html does, so submits are counted at the shop.
type standIn struct {
	t    *testing.T
	srv  *httptest.Server
	path string
	port string // the test shop's
	lock *os.File

	mu       sync.Mutex
	last     int
	tabs     []*standInTab
	links    map[*standInLink]bool
	exited   chan struct{}
	started  int // how many browsers were started
	addrs    []string
	cut      func(method string) bool // break the connection at this message
	noID     bool                     // answer a call without its id
	cutLate  bool                     // and only once the browser did what it asks
	received []string                 // the input of every call
	// leave says whether the page loads anew at this read instead of answering
	// it, and whether the call's id is told. reads counts them from 1.
	leave   func(read int) (left, id bool)
	reads   int
	refuse  string // the tool whose calls are refused
	loading int    // how many more lists show a tab between two pages, without an address
	// crash says whether the tab crashes at this message of a command; with
	// crashLate only once the browser did what it asks. asked counts what the
	// commands still ask a crashed tab.
	crash     func(method string) bool
	crashLate bool
	// slow is how long the tab takes over the first thing it is asked. probed,
	// when set, runs as the browser itself is asked whether it is there.
	slow   time.Duration
	probed func()
	asked  int
}

// errNoReply is a request the browser never answers.
var errNoReply = errors.New("no reply")

type standInTab struct {
	id, frame, kind, checkout string
	tools                     []pageTool
	reads                     int
	config                    []string
	gone, crashed             bool
}

// down crashes a tab, as Chrome tells it: to the sessions that are there, and
// to none that come later. b.mu is held.
func (b *standIn) down(tab *standInTab) {
	tab.crashed, tab.tools = true, nil
	for l := range b.links {
		for _, s := range l.sessions {
			if s.tab == tab {
				l.out <- map[string]any{"method": "Inspector.targetCrashed", "params": map[string]any{}, "sessionId": s.id}
			}
		}
	}
}

type standInLink struct {
	out      chan any
	auto     bool
	sessions map[string]*standInSession
	recorder bool
}

type standInSession struct {
	id          string
	tab         *standInTab
	page, tools bool
}

func (b *standIn) id(kind string) string {
	b.last++
	return fmt.Sprintf("%s-%d", kind, b.last)
}

// launch takes the place of launchChrome.
func (b *standIn) launch(_ string, args []string, lock *os.File) (shopBrowser, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	arg := func(name string) string {
		for _, a := range args {
			if v, ok := strings.CutPrefix(a, name+"="); ok {
				return v
			}
		}
		return ""
	}
	if arg("--remote-allow-origins") != debugCaller || arg("--remote-debugging-port") != "0" || !slices.Contains(args, "about:blank") {
		return nil, errors.New("not as deal shop starts a browser")
	}
	_, b.port, _ = strings.Cut(arg("--host-resolver-rules"), " 127.0.0.1:")
	// The browser holds the same open file, as a child process does.
	fd, err := syscall.Dup(int(lock.Fd()))
	if err != nil {
		return nil, err
	}
	b.lock = os.NewFile(uintptr(fd), "browser.lock")
	b.started++
	b.links, b.exited = map[*standInLink]bool{}, make(chan struct{})
	b.tabs = []*standInTab{{id: b.id("tab"), frame: b.id("frame"), kind: "blank"}}
	b.path = "/devtools/browser/" + b.id("run")
	b.srv = httptest.NewServer(websocket.Server{Handler: b.serve, Handshake: func(_ *websocket.Config, r *http.Request) error {
		b.mu.Lock()
		defer b.mu.Unlock()
		if r.Header.Get("Origin") != debugCaller || r.URL.Path != b.path {
			return errors.New("bad status")
		}
		return nil
	}})
	profile := arg("--user-data-dir")
	_, port, _ := strings.Cut(b.srv.Listener.Addr().String(), ":")
	return b, os.WriteFile(filepath.Join(profile, shopPortFile), []byte(port+"\n"+b.path), 0o600)
}

func (b *standIn) Wait() error { <-b.exited; return nil }

func (b *standIn) Kill() error { b.exit(); return nil }

// exit ends the browser, and with it its hold on the lock.
func (b *standIn) exit() {
	b.mu.Lock()
	defer b.mu.Unlock()
	select {
	case <-b.exited:
		return
	default:
	}
	for l := range b.links {
		close(l.out)
	}
	b.links = map[*standInLink]bool{}
	_ = b.srv.Listener.Close()
	_ = b.lock.Close()
	close(b.exited)
}

func (b *standIn) serve(ws *websocket.Conn) {
	l := &standInLink{out: make(chan any, 1000), sessions: map[string]*standInSession{}}
	b.mu.Lock()
	b.links[l] = true
	b.mu.Unlock()
	written := make(chan struct{})
	go func() {
		defer close(written)
		for m := range l.out {
			if websocket.JSON.Send(ws, m) != nil {
				break
			}
		}
		_ = ws.Close()
	}()
	for {
		var m struct {
			ID      int             `json:"id"`
			Method  string          `json:"method"`
			Session string          `json:"sessionId"`
			Params  json.RawMessage `json:"params"`
		}
		if websocket.JSON.Receive(ws, &m) != nil {
			break
		}
		if m.Method == "Browser.close" {
			b.exit()
			break
		}
		b.mu.Lock()
		if !b.links[l] {
			b.mu.Unlock()
			break
		}
		if !l.recorder && b.cut != nil && b.cut(m.Method) {
			if b.cutLate {
				if _, after, err := b.do(l, l.sessions[m.Session], m.Method, m.Params); err == nil && after != nil {
					after()
				}
			}
			delete(b.links, l)
			close(l.out)
			b.mu.Unlock()
			break
		}
		if s := l.sessions[m.Session]; s != nil && !l.recorder && b.crash != nil && b.crash(m.Method) {
			if b.crashLate {
				if _, after, err := b.do(l, s, m.Method, m.Params); err == nil && after != nil {
					after()
				}
			}
			b.down(s.tab)
			b.mu.Unlock()
			continue
		} else if s != nil && s.tab.crashed {
			if !l.recorder {
				b.asked++
			}
			b.mu.Unlock()
			continue // never answered
		}
		if m.Method == "Browser.getVersion" && b.probed != nil {
			b.probed()
		}
		if m.Method == "Page.enable" && b.slow > 0 {
			b.mu.Unlock()
			time.Sleep(b.slow)
			b.mu.Lock()
		}
		result, after, err := b.do(l, l.sessions[m.Session], m.Method, m.Params)
		if errors.Is(err, errNoReply) {
			after()
			b.mu.Unlock()
			continue
		}
		reply := map[string]any{"id": m.ID, "sessionId": m.Session}
		if err != nil {
			reply["error"] = map[string]any{"message": err.Error()}
		} else {
			reply["result"] = result
		}
		l.out <- reply
		if after != nil {
			after()
		}
		b.mu.Unlock()
	}
	b.mu.Lock()
	if b.links[l] {
		delete(b.links, l)
		close(l.out)
	}
	b.mu.Unlock()
	<-written
}

// tell sends an event to every session of a tab that listens. b.mu is held.
func (b *standIn) tell(tab *standInTab, method string, params any) {
	for l := range b.links {
		for _, s := range l.sessions {
			if s.tab == tab && (strings.HasPrefix(method, "Page.") && s.page || strings.HasPrefix(method, "WebMCP.") && s.tools) {
				l.out <- map[string]any{"method": method, "params": params, "sessionId": s.id}
			}
		}
	}
}

func (tab *standInTab) url() string {
	switch tab.kind {
	case "blank":
		return "about:blank"
	case "product":
		return webshop.Origin + "/"
	}
	return webshop.Origin + "/" + tab.kind + "/" + tab.checkout
}

func (tab *standInTab) shown() map[string]any {
	return map[string]any{"id": tab.frame, "url": tab.url(), "securityOrigin": strings.TrimSuffix(webshop.Origin, "/")}
}

func (b *standIn) attach(l *standInLink, tab *standInTab) string {
	s := &standInSession{id: b.id("session"), tab: tab}
	l.sessions[s.id] = s
	return s.id
}

func (b *standIn) attached(l *standInLink, tab *standInTab) {
	id := b.attach(l, tab)
	l.out <- map[string]any{"method": "Target.attachedToTarget", "params": map[string]any{"sessionId": id,
		"targetInfo": map[string]any{"targetId": tab.id, "type": "page", "url": tab.url()}}}
}

func (b *standIn) do(l *standInLink, s *standInSession, method string, raw json.RawMessage) (result any, after func(), err error) {
	var p struct {
		Target string          `json:"targetId"`
		URL    string          `json:"url"`
		Tool   string          `json:"toolName"`
		Frame  string          `json:"frameId"`
		Input  json.RawMessage `json:"input"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, nil, err
	}
	done := map[string]any{}
	switch method {
	case "Target.setAutoAttach":
		l.auto, l.recorder = true, true
		return done, func() {
			for _, tab := range b.tabs {
				b.attached(l, tab)
			}
		}, nil
	case "Target.getTargets":
		list := []any{}
		for _, tab := range b.tabs {
			if !tab.gone {
				address := tab.url()
				if b.loading > 0 {
					address = ""
				}
				list = append(list, map[string]any{"targetId": tab.id, "type": "page", "url": address})
			}
		}
		b.loading--
		return map[string]any{"targetInfos": list}, nil, nil
	case "Target.attachToTarget":
		for _, tab := range b.tabs {
			if tab.id == p.Target {
				return map[string]any{"sessionId": b.attach(l, tab)}, nil, nil
			}
		}
		return nil, nil, errors.New("no target")
	}
	if s == nil {
		return nil, nil, errors.New("no session")
	}
	switch method {
	case "Page.enable":
		s.page = true
	case "WebMCP.disable":
		s.tools = false
	case "WebMCP.enable":
		again := s.tools
		s.tools = true
		return done, func() {
			if !again && len(s.tab.tools) > 0 {
				l.out <- map[string]any{"method": "WebMCP.toolsAdded", "sessionId": s.id, "params": map[string]any{"tools": s.tab.tools}}
			}
		}, nil
	case "Page.getFrameTree":
		return map[string]any{"frameTree": map[string]any{"frame": s.tab.shown()}}, nil, nil
	case "Page.navigate":
		return done, func() { b.goTo(s.tab, p.URL) }, nil
	case "WebMCP.invokeTool":
		i := slices.IndexFunc(s.tab.tools, func(t pageTool) bool { return t.Name == p.Tool && t.Frame == p.Frame })
		if i < 0 {
			return nil, nil, errors.New("no tool")
		}
		if b.refuse != "" && p.Tool == b.refuse {
			return nil, nil, errors.New("refused")
		}
		b.received = append(b.received, string(p.Input))
		if p.Tool == pageReadTool && b.leave != nil {
			b.reads++
			// As Chrome does it: the lost call is told to nobody.
			if left, id := b.leave(b.reads); left {
				again := func() { b.goTo(s.tab, s.tab.url()) }
				if id {
					return map[string]any{"invocationId": b.id("call")}, again, nil
				}
				return nil, again, errNoReply
			}
		}
		call, run := b.invoke(s.tab, s.tab.tools[i])
		if b.noID {
			return done, run, nil
		}
		return map[string]any{"invocationId": call}, run, nil
	}
	return done, nil, nil
}

// goTo shows another page of the shop in a tab. b.mu is held.
func (b *standIn) goTo(tab *standInTab, address string) {
	b.addrs = append(b.addrs, address)
	path := strings.TrimPrefix(address, webshop.Origin)
	kind, checkout, _ := strings.Cut(strings.Trim(path, "/"), "/")
	if kind == "" {
		kind = "product"
	}
	tab.kind, tab.checkout, tab.reads = kind, checkout, 0
	tab.tools = nil
	if tab.crashed {
		return // only loading it anew brings it back
	}
	b.tell(tab, "Page.frameNavigated", map[string]any{"frame": tab.shown()})
	names := []string{pageReadTool}
	switch kind {
	case "product":
		names = []string{"add_to_cart"}
	case "checkout":
		names = append(names, pageSubmitTool)
	}
	for _, name := range names {
		b.offer(tab, name, tab.frame)
	}
	if kind == "checkout" && slices.Contains(tab.config, "inner-frame") {
		b.offer(tab, pageReadTool, "inner")
	}
}

func (b *standIn) offer(tab *standInTab, name, frame string) {
	t := pageTool{ID: b.id("tool"), Name: name, Frame: frame}
	tab.tools = append(tab.tools, t)
	b.tell(tab, "WebMCP.toolsAdded", map[string]any{"tools": []pageTool{t}})
}

func (b *standIn) replaceSubmit(tab *standInTab) {
	i := slices.IndexFunc(tab.tools, func(t pageTool) bool { return t.Name == pageSubmitTool })
	if i < 0 {
		return
	}
	old := tab.tools[i]
	tab.tools = slices.Delete(slices.Clone(tab.tools), i, i+1)
	b.tell(tab, "WebMCP.toolsRemoved", map[string]any{"tools": []pageTool{old}})
	b.offer(tab, pageSubmitTool, tab.frame)
}

func (b *standIn) ask(method, path string) (json.RawMessage, error) {
	req, err := http.NewRequest(method, "http://127.0.0.1:"+b.port+path, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return raw, nil
}

// invoke is one call of a page's tool, whoever makes it. The events of the call
// come after run is called. b.mu is held.
func (b *standIn) invoke(tab *standInTab, tool pageTool) (id string, run func()) {
	id = b.id("call")
	return id, func() {
		b.tell(tab, "WebMCP.toolInvoked", map[string]any{"toolName": tool.Name, "frameId": tool.Frame, "invocationId": id, "toolId": tool.ID, "input": "{}"})
		go b.execute(tab, tool, id, tab.checkout, tab.kind)
	}
}

func (b *standIn) execute(tab *standInTab, tool pageTool, id, checkout, kind string) {
	on := func(name string) bool { return slices.Contains(tab.config, name) }
	var out json.RawMessage
	var err error
	next := ""
	var then func()
	switch tool.Name {
	case "add_to_cart":
		if out, err = b.ask("POST", "/cart"); err == nil {
			var got struct {
				URL string `json:"checkout_url"`
			}
			err = json.Unmarshal(out, &got)
			next = got.URL
		}
	case pageReadTool:
		out, err = b.ask("GET", "/checkout/"+checkout+"/state")
		b.mu.Lock()
		if tab.reads++; tab.reads == 1 && kind == "checkout" {
			if on("replaced-tool") {
				then = func() { b.replaceSubmit(tab) }
			}
			if on("other-submit") {
				then = func() { b.submitIn(tab) }
			}
		}
		b.mu.Unlock()
	case pageSubmitTool:
		if on("tool-throws") { // before the shop gets anything
			err = errors.New("thrown")
			break
		}
		out, err = b.ask("POST", "/checkout/"+checkout+"/complete")
		var got struct {
			Status string `json:"status"`
		}
		_ = json.Unmarshal(out, &got)
		if got.Status == "completed" {
			next = "/receipt/" + checkout
		}
		if on("lost-answer") {
			b.mu.Lock()
			b.goTo(tab, webshop.Origin+"/receipt/"+checkout)
			b.tell(tab, "WebMCP.toolResponded", map[string]any{"invocationId": id, "status": "Completed", "output": []any{}})
			b.mu.Unlock()
			return
		}
		if on("changed-tools") && got.Status == "requires_escalation" {
			then = func() { b.replaceSubmit(tab); b.offer(tab, "get_help", tab.frame) }
		}
	}
	b.mu.Lock()
	answer := map[string]any{"invocationId": id, "status": "Completed", "output": out}
	if err != nil {
		answer = map[string]any{"invocationId": id, "status": "Error", "errorText": ""}
	}
	b.tell(tab, "WebMCP.toolResponded", answer)
	b.mu.Unlock()
	if next != "" || then != nil {
		time.Sleep(50 * time.Millisecond)
		b.mu.Lock()
		if then != nil {
			then()
		}
		if next != "" {
			b.goTo(tab, webshop.Origin+next)
		}
		b.mu.Unlock()
	}
}

// submitIn is a submit by the page's own script or another program. b.mu is
// held.
func (b *standIn) submitIn(tab *standInTab) {
	if i := slices.IndexFunc(tab.tools, func(t pageTool) bool { return t.Name == pageSubmitTool }); i >= 0 {
		_, run := b.invoke(tab, tab.tools[i])
		run()
	}
}

// open opens another tab, and is done when the tab shows the address.
func (b *standIn) open(address string) *standInTab {
	b.mu.Lock()
	defer b.mu.Unlock()
	tab := &standInTab{id: b.id("tab"), frame: b.id("frame"), kind: "blank", config: b.tabs[0].config}
	b.tabs = append(b.tabs, tab)
	for l := range b.links {
		if l.auto {
			b.attached(l, tab)
		}
	}
	b.goTo(tab, address)
	return tab
}

// webShop is a test shop with one lamp, served on this machine.
func webShop(t *testing.T, cases string) (s *webshop.Shop, port int) {
	t.Helper()
	s, err := webshop.New(cases)
	require.NoError(t, err)
	s.SKU, s.Title, s.Price = "LAMP-1", "lamp", 4500
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	_, raw, _ := strings.Cut(srv.Listener.Addr().String(), ":")
	port, err = strconv.Atoi(raw)
	require.NoError(t, err)
	return s, port
}
