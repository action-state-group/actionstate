// Package drawndom reads a report page as a browser has drawn it, for the
// tests of this module: it waits for the page's verification to be on screen
// (evidencebook#1304, #3084).
package drawndom

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// Selector matches the first screen's check counts once the page's
// verification has run: the viewer runtime's fillCoreCounts writes these
// attributes after renderVerificationPage, and the rest of that render is
// synchronous (capsule-viewer ts/src/core-strip.ts and
// ts/src/evidence-graph-view.ts at the commit report/go.mod pins), so a DOM
// read once they hold numbers sees the finished page (evidencebook#1304).
const Selector = "[data-core-counts][data-passed][data-failed][data-not-checked]"

// Drawn is what the page held once Selector appeared.
type Drawn struct {
	HTML string `json:"html"`
	// Offset is getTimezoneOffset at the fixed clock: minutes behind UTC.
	Offset int `json:"offset"`
}

// DOM opens url in a fresh headless Chrome in zone with its clock at
// now, waits up to wait for Selector and returns the document.
//
// It drives Chrome over the DevTools protocol on --remote-debugging-pipe
// rather than with --dump-dom, whose virtual-time budget can run out before
// the page's verification does on a loaded host (evidencebook#1304).
func DOM(ctx context.Context, chrome, dir, zone, url string, now time.Time, wait time.Duration) (Drawn, error) {
	page, err := runDrawn(ctx, chrome, dir, zone, url, now, wait)
	if err != nil {
		return page, fmt.Errorf("headless Chrome in %s, waiting for %s: %w", zone, Selector, err)
	}
	return page, nil
}

// closeWait is how long Chrome may take to exit after Browser.close: a loaded
// host has taken more than ten seconds (actionstate#1338).
const closeWait = time.Minute

func runDrawn(ctx context.Context, chrome, dir, zone, url string, now time.Time, wait time.Duration) (Drawn, error) {
	// Chrome reads commands on fd 3 and writes replies on fd 4.
	cmdR, cmdW, err := os.Pipe()
	if err != nil {
		return Drawn{}, err
	}
	defer cmdW.Close()
	replyR, replyW, err := os.Pipe()
	if err != nil {
		cmdR.Close()
		return Drawn{}, err
	}
	defer replyR.Close()
	cmd := exec.CommandContext(ctx, chrome, "--headless=new", "--disable-gpu", "--no-first-run", "--no-sandbox",
		"--use-mock-keychain", "--password-store=basic",
		"--user-data-dir="+filepath.Join(dir, "profile"), "--disable-dev-shm-usage", "--window-size=1280,1000",
		"--remote-debugging-pipe", "about:blank")
	cmd.Env = append(os.Environ(), "TZ="+zone)
	cmd.Stdin = nil
	// Chrome's log goes to a file, not a pipe: Wait then copies nothing and
	// cannot wait on a process Chrome started that still holds the log open,
	// and the log is read only after Wait.
	logPath := filepath.Join(dir, "chrome-stderr.log")
	log, err := os.Create(logPath)
	if err != nil {
		cmdR.Close()
		replyW.Close()
		return Drawn{}, err
	}
	cmd.Stderr = log
	cmd.ExtraFiles = []*os.File{cmdR, replyW}
	err = cmd.Start()
	// The child has its own copies of its ends and of the log.
	cmdR.Close()
	replyW.Close()
	log.Close()
	if err != nil {
		return Drawn{}, err
	}
	// At the deadline the pipes close, so a read ends even if a process
	// Chrome started still holds the other end.
	stop := context.AfterFunc(ctx, func() {
		replyR.Close()
		cmdW.Close()
	})
	c := &devtools{w: cmdW, r: bufio.NewReader(replyR)}
	page, err := drive(c, url, now, wait)
	// Close Chrome through the protocol, so it ends the processes it started
	// before the test removes their profile; on Linux a killed browser leaves
	// them writing there (evidencebook#1304). Only a clean exit counts as
	// success: a Chrome that has to be killed fails the read, since its
	// children may outlive it.
	var waitErr error
	exited := make(chan struct{})
	go func() {
		waitErr = cmd.Wait()
		close(exited)
	}()
	// killed says why Chrome had to be killed, if it was.
	var killed error
	if _, closeErr := c.send("", "Browser.close", nil); closeErr != nil {
		killed = fmt.Errorf("chrome was killed: %w", closeErr)
	} else if ctx.Err() != nil {
		killed = fmt.Errorf("chrome was killed: %w", ctx.Err())
	}
	if killed != nil {
		_ = cmd.Process.Kill()
	}
	select {
	case <-exited:
	case <-time.After(closeWait):
		killed = fmt.Errorf("chrome did not exit within %s of Browser.close and was killed", closeWait)
		_ = cmd.Process.Kill()
		<-exited
	}
	stop()
	switch {
	case err != nil:
	case killed != nil:
		err = killed
	case waitErr != nil:
		err = fmt.Errorf("chrome exited after Browser.close: %w", waitErr)
	}
	if err == nil {
		return page, nil
	}
	if ctx.Err() != nil {
		err = fmt.Errorf("%w (%w)", err, ctx.Err())
	}
	if out, _ := os.ReadFile(logPath); len(out) > 0 {
		err = fmt.Errorf("%w; chrome stderr: %s", err, out[max(0, len(out)-4096):])
	}
	return Drawn{}, err
}

// drive opens url in a new page with the clock fixed at now, waits for the
// page to draw its verification and returns the page.
func drive(c *devtools, url string, now time.Time, wait time.Duration) (Drawn, error) {
	var target struct{ TargetID string }
	if err := c.call("", "Target.createTarget", map[string]any{"url": "about:blank"}, &target); err != nil {
		return Drawn{}, err
	}
	var attached struct{ SessionID string }
	if err := c.call("", "Target.attachToTarget", map[string]any{"targetId": target.TargetID, "flatten": true}, &attached); err != nil {
		return Drawn{}, err
	}
	s := attached.SessionID
	for _, step := range []struct {
		method string
		params any
	}{
		{"Page.enable", nil},
		{"Page.setLifecycleEventsEnabled", map[string]any{"enabled": true}},
		{"Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": fixedClock(now)}},
	} {
		if err := c.call(s, step.method, step.params, nil); err != nil {
			return Drawn{}, err
		}
	}
	var nav struct{ FrameID, LoaderID, ErrorText string }
	if err := c.call(s, "Page.navigate", map[string]any{"url": url}, &nav); err != nil {
		return Drawn{}, err
	}
	if nav.ErrorText != "" {
		return Drawn{}, fmt.Errorf("navigate to %s: %s", url, nav.ErrorText)
	}
	// Wait for this navigation's document, not the about:blank one before it.
	if err := c.waitEvent(s, "Page.lifecycleEvent", func(params json.RawMessage) bool {
		var e struct{ FrameID, LoaderID, Name string }
		return json.Unmarshal(params, &e) == nil && e.FrameID == nav.FrameID && e.LoaderID == nav.LoaderID && e.Name == "load"
	}); err != nil {
		return Drawn{}, err
	}
	var page Drawn
	if err := c.evaluate(s, waitForDrawn(wait), &page); err != nil {
		return Drawn{}, err
	}
	return page, nil
}

// fixedClock is a script run before the page's own that makes a no-argument
// new Date() read now, the way the runtime takes the time it checked the
// page. Date.now(), Date() and a Date made from a value stay native, and
// every Date is still a native one.
func fixedClock(now time.Time) string {
	return fmt.Sprintf(`(() => {
  const fixed = %d;
  globalThis.Date = new Proxy(Date, {
    construct: (target, args, newTarget) => Reflect.construct(target, args.length === 0 ? [fixed] : args, newTarget),
  });
})();`, now.UnixMilli())
}

// waitForDrawn resolves to the page's markup and time zone offset once
// Selector holds numeric counts, and rejects naming the selector after
// wait.
func waitForDrawn(wait time.Duration) string {
	return fmt.Sprintf(`new Promise((resolve, reject) => {
  const selector = %q, end = performance.now() + %d;
  const numeric = (node, name) => /^\d+$/.test(node.getAttribute(name) || "");
  const poll = () => {
    const node = document.querySelector(selector);
    if (node && ["data-passed", "data-failed", "data-not-checked"].every((name) => numeric(node, name)))
      return resolve({ html: document.documentElement.outerHTML, offset: new Date().getTimezoneOffset() });
    if (performance.now() > end) return reject(new Error("the page did not draw " + selector + " with numeric counts within %s"));
    setTimeout(poll, 50);
  };
  poll();
})`, Selector, wait.Milliseconds(), wait)
}

// devtools is one Chrome DevTools protocol connection over
// --remote-debugging-pipe: NUL-terminated JSON messages each way. Commands
// are sent one at a time; events read while waiting for a reply are kept for
// waitEvent.
type devtools struct {
	w      io.Writer
	r      *bufio.Reader
	next   int
	events []devtoolsMessage
}

type devtoolsMessage struct {
	ID        int             `json:"id"`
	Method    string          `json:"method"`
	SessionID string          `json:"sessionId"`
	Params    json.RawMessage `json:"params"`
	Result    json.RawMessage `json:"result"`
	Error     *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (c *devtools) read() (devtoolsMessage, error) {
	var m devtoolsMessage
	raw, err := c.r.ReadBytes(0)
	if err != nil {
		return m, fmt.Errorf("read from chrome: %w", err)
	}
	if err := json.Unmarshal(raw[:len(raw)-1], &m); err != nil {
		return m, fmt.Errorf("decode chrome message %q: %w", raw, err)
	}
	return m, nil
}

// send writes method to session ("" for the browser) without reading a
// reply, and returns the command's id.
func (c *devtools) send(session, method string, params any) (int, error) {
	c.next++
	msg := map[string]any{"id": c.next, "method": method}
	if params != nil {
		msg["params"] = params
	}
	if session != "" {
		msg["sessionId"] = session
	}
	raw, err := json.Marshal(msg)
	if err != nil {
		return 0, err
	}
	if _, err := c.w.Write(append(raw, 0)); err != nil {
		return 0, fmt.Errorf("%s: write to chrome: %w", method, err)
	}
	return c.next, nil
}

// call sends method to session ("" for the browser) and decodes its result
// into out (nil to ignore it).
func (c *devtools) call(session, method string, params any, out any) error {
	id, err := c.send(session, method, params)
	if err != nil {
		return err
	}
	for {
		m, err := c.read()
		if err != nil {
			return fmt.Errorf("%s: %w", method, err)
		}
		if m.ID == 0 {
			c.events = append(c.events, m)
			continue
		}
		if m.ID != id {
			continue
		}
		if m.Error != nil {
			return fmt.Errorf("%s: %s", method, m.Error.Message)
		}
		if out == nil {
			return nil
		}
		return json.Unmarshal(m.Result, out)
	}
}

// waitEvent returns once session has sent method with params that match,
// counting the events kept while earlier replies were awaited.
func (c *devtools) waitEvent(session, method string, match func(json.RawMessage) bool) error {
	is := func(m devtoolsMessage) bool {
		return m.Method == method && m.SessionID == session && match(m.Params)
	}
	for i, m := range c.events {
		if is(m) {
			c.events = c.events[i+1:]
			return nil
		}
	}
	c.events = nil
	for {
		m, err := c.read()
		if err != nil {
			return fmt.Errorf("waiting for %s: %w", method, err)
		}
		if m.ID == 0 && is(m) {
			return nil
		}
	}
}

// evaluate runs expression in the page, awaiting a promise, and decodes its
// value into out.
func (c *devtools) evaluate(session, expression string, out any) error {
	var res struct {
		Result struct {
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text      string `json:"text"`
			Exception *struct {
				Description string `json:"description"`
			} `json:"exception"`
		} `json:"exceptionDetails"`
	}
	if err := c.call(session, "Runtime.evaluate", map[string]any{
		"expression": expression, "awaitPromise": true, "returnByValue": true,
	}, &res); err != nil {
		return err
	}
	if d := res.ExceptionDetails; d != nil {
		if d.Exception != nil && d.Exception.Description != "" {
			return errors.New(d.Exception.Description)
		}
		return errors.New(d.Text)
	}
	return json.Unmarshal(res.Result.Value, out)
}
