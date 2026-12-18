package report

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
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// drawnSelector matches the first screen's check counts once the page's
// verification has run: the viewer runtime's fillCoreCounts writes these
// attributes after renderVerificationPage, and the rest of that render is
// synchronous (capsule-viewer ts/src/core-strip.ts and
// ts/src/evidence-graph-view.ts at the commit report/go.mod pins), so a DOM
// read once they hold numbers sees the finished page (evidencebook#1304).
const drawnSelector = "[data-core-counts][data-passed][data-failed][data-not-checked]"

// chromeFor is the browser EVIDENCEBOOK_CHROME names; unset, the test is
// skipped.
func chromeFor(t *testing.T) string {
	t.Helper()
	chrome := os.Getenv("EVIDENCEBOOK_CHROME")
	if chrome == "" {
		t.Skip("EVIDENCEBOOK_CHROME is not set; the page's times are read in headless Chrome")
	}
	return chrome
}

// pageDOMIn is the page's DOM once its verification has drawn, in a headless
// Chrome whose time zone is zone (TZ) and whose clock reads now when the page
// asks for the current time. The page prints the time it checked itself from
// that clock, so a fixed now makes the line the same in every run and on
// either side of UTC midnight.
func pageDOMIn(t *testing.T, html []byte, zone string, now time.Time) string {
	t.Helper()
	chrome := chromeFor(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "page.html")
	require.NoError(t, os.WriteFile(file, html, 0o600))
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	page, err := drawnDOM(ctx, chrome, dir, zone, "file://"+file, now, 60*time.Second)
	require.NoError(t, err)
	// The browser really ran in zone: otherwise both runs could be UTC and
	// the comparison would prove nothing.
	loc, err := time.LoadLocation(zone)
	require.NoError(t, err)
	_, offset := now.In(loc).Zone()
	require.Equal(t, -offset/60, page.Offset, "the browser's offset from UTC in minutes, as getTimezoneOffset says it, in %s", zone)
	return page.HTML
}

// drawn is what the page held once drawnSelector appeared.
type drawn struct {
	HTML string `json:"html"`
	// Offset is getTimezoneOffset at the fixed clock: minutes behind UTC.
	Offset int `json:"offset"`
}

// drawnDOM opens url in a fresh headless Chrome in zone with its clock at
// now, waits up to wait for drawnSelector and returns the document.
//
// It drives Chrome over the DevTools protocol on --remote-debugging-pipe
// rather than with --dump-dom, whose virtual-time budget can run out before
// the page's verification does on a loaded host (evidencebook#1304).
func drawnDOM(ctx context.Context, chrome, dir, zone, url string, now time.Time, wait time.Duration) (drawn, error) {
	page, err := runDrawn(ctx, chrome, dir, zone, url, now, wait)
	if err != nil {
		return page, fmt.Errorf("headless Chrome in %s, waiting for %s: %w", zone, drawnSelector, err)
	}
	return page, nil
}

func runDrawn(ctx context.Context, chrome, dir, zone, url string, now time.Time, wait time.Duration) (drawn, error) {
	// Chrome reads commands on fd 3 and writes replies on fd 4.
	cmdR, cmdW, err := os.Pipe()
	if err != nil {
		return drawn{}, err
	}
	defer cmdW.Close()
	replyR, replyW, err := os.Pipe()
	if err != nil {
		cmdR.Close()
		return drawn{}, err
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
		return drawn{}, err
	}
	cmd.Stderr = log
	cmd.ExtraFiles = []*os.File{cmdR, replyW}
	err = cmd.Start()
	// The child has its own copies of its ends and of the log.
	cmdR.Close()
	replyW.Close()
	log.Close()
	if err != nil {
		return drawn{}, err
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
	case <-time.After(10 * time.Second):
		killed = errors.New("chrome did not exit within 10s of Browser.close and was killed")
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
	return drawn{}, err
}

// drive opens url in a new page with the clock fixed at now, waits for the
// page to draw its verification and returns the page.
func drive(c *devtools, url string, now time.Time, wait time.Duration) (drawn, error) {
	var target struct{ TargetID string }
	if err := c.call("", "Target.createTarget", map[string]any{"url": "about:blank"}, &target); err != nil {
		return drawn{}, err
	}
	var attached struct{ SessionID string }
	if err := c.call("", "Target.attachToTarget", map[string]any{"targetId": target.TargetID, "flatten": true}, &attached); err != nil {
		return drawn{}, err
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
			return drawn{}, err
		}
	}
	var nav struct{ FrameID, LoaderID, ErrorText string }
	if err := c.call(s, "Page.navigate", map[string]any{"url": url}, &nav); err != nil {
		return drawn{}, err
	}
	if nav.ErrorText != "" {
		return drawn{}, fmt.Errorf("navigate to %s: %s", url, nav.ErrorText)
	}
	// Wait for this navigation's document, not the about:blank one before it.
	if err := c.waitEvent(s, "Page.lifecycleEvent", func(params json.RawMessage) bool {
		var e struct{ FrameID, LoaderID, Name string }
		return json.Unmarshal(params, &e) == nil && e.FrameID == nav.FrameID && e.LoaderID == nav.LoaderID && e.Name == "load"
	}); err != nil {
		return drawn{}, err
	}
	var page drawn
	if err := c.evaluate(s, waitForDrawn(wait), &page); err != nil {
		return drawn{}, err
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
// drawnSelector holds numeric counts, and rejects naming the selector after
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
})`, drawnSelector, wait.Milliseconds(), wait)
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

// The wait returns only once the counts hold numbers, polling until the page
// writes them: this page fills its counts only on the wait's third look, so
// a single look would fail. The fixed clock reaches only a no-argument
// new Date().
func TestDrawnDOMWaitsForTheCounts(t *testing.T) {
	chrome := chromeFor(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "page.html")
	require.NoError(t, os.WriteFile(file, []byte(`<!doctype html><body>
<section data-core-counts data-passed=""></section>
<script>
const counts = document.querySelector("[data-core-counts]"), look = document.querySelector.bind(document);
let looks = 0;
document.querySelector = (selector) => {
  if (selector.startsWith("[data-core-counts]") && ++looks === 3) {
    const at = document.createElement("p");
    at.id = "clock";
    at.textContent = [new Date().toISOString(), new Date(0).toISOString(), Date.now() > 1e12, typeof Date(), new Date() instanceof Date, looks].join(" ");
    document.body.append(at);
    Object.assign(counts.dataset, { passed: "3", failed: "0", notChecked: "1" });
  }
  return look(selector);
};
</script></body>`), 0o600))
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	page, err := drawnDOM(ctx, chrome, dir, "Asia/Tokyo", "file://"+file, time.Date(2001, time.February, 3, 4, 5, 0, 0, time.UTC), 30*time.Second)
	require.NoError(t, err)
	assert.Contains(t, page.HTML, `data-passed="3" data-failed="0" data-not-checked="1"`)
	assert.Contains(t, page.HTML, `<p id="clock">2001-02-03T04:05:00.000Z 1970-01-01T00:00:00.000Z true string true 3</p>`)
	assert.Equal(t, -9*60, page.Offset, "Asia/Tokyo is nine hours ahead of UTC")
}

// A page that never draws its counts fails at the wait, naming the selector.
func TestDrawnDOMNamesTheSelectorWhenTheCountsNeverDraw(t *testing.T) {
	chrome := chromeFor(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "page.html")
	require.NoError(t, os.WriteFile(file, []byte(`<!doctype html><body><section data-core-counts data-passed="" data-failed="0" data-not-checked="0"></section></body>`), 0o600))
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	_, err := drawnDOM(ctx, chrome, dir, "UTC", "file://"+file, time.Now(), 500*time.Millisecond)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "the page did not draw "+drawnSelector+" with numeric counts within 500ms")
}

var (
	// A data-time span not marked data-zone="utc" is one the runtime re-says
	// in the reader's zone after drawing.
	zonedSpan = regexp.MustCompile(`<[a-z]+[^>]*\bdata-time="\d{4}-[^>]*>`)
	utcSpan   = regexp.MustCompile(`\bdata-zone="utc"`)
	checkedAt = regexp.MustCompile(`Checked by this page \w+ \d+, \d{4}, \d\d:\d\d UTC ?:`)
	generated = regexp.MustCompile(`generated \w+ \d+, \d{4}, \d\d:\d\d UTC`)
)

// checkTime is the clock both browsers check the page at: a time when the
// UTC and Asia/Tokyo dates differ (Tokyo is on the next day), so a page that
// said its check time in the reader's zone would print another date and hour.
var checkTime = time.Date(2026, time.December, 4, 22, 47, 0, 0, time.UTC)

// A report page is made to send, so a reader in another zone reads the times
// the sender saw: named UTC, sealed or draft (evidencebook#1170, capsule-viewer
// receipt-presentation.md R6). The page's own times, the pack's generated time
// and the check time, print the same text in a UTC and an Asia/Tokyo browser,
// and any time span the page draws says data-zone="utc".
func TestReportPagePrintsNamedUTCInEveryReadersZone(t *testing.T) {
	for _, draft := range []bool{false, true} {
		name := map[bool]string{false: "sealed", true: "draft"}[draft]
		t.Run(name, func(t *testing.T) {
			page, err := Build(mustRead(t, settlementBundle), View{Card: "settlement", ContractReport: true, Draft: draft})
			require.NoError(t, err)
			assert.Equal(t, draft, page.Draft)

			utc, tokyo := pageDOMIn(t, page.HTML, "UTC", checkTime), pageDOMIn(t, page.HTML, "Asia/Tokyo", checkTime)
			flat := func(dom string) string { return strings.Join(strings.Fields(visibleText(dom)), " ") }
			assert.Regexp(t, generated, flat(tokyo), "the pack's time is named UTC")
			assert.Equal(t, "Checked by this page Dec 4, 2026, 22:47 UTC:", strings.ReplaceAll(checkedAt.FindString(flat(tokyo)), " :", ":"),
				"the check time is the browser's clock, named UTC")
			assert.Equal(t, flat(utc), flat(tokyo), "the same text, the check time's minute included, in a UTC and an Asia/Tokyo browser")
			for _, span := range zonedSpan.FindAllString(tokyo, -1) {
				assert.Regexp(t, utcSpan, span, "every time span is said in UTC")
			}
		})
	}
}
