// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	webshop "github.com/action-state-group/actionstate/deal/go/test/webmcpshop/shop"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// pagePurchase is a purchase at the test shop whose page has tools.
type pagePurchase struct {
	t      *testing.T
	b      *standIn // nil with a real browser
	shop   *webshop.Shop
	port   int
	hold   string
	dealID string
	check  string
	root   string     // the folder's own
	ended  chan error // the recorder's end
	said   string     // everything the commands printed
	review int        // the number of the review answer printed last
}

var pagePay = strings.Replace(shopPay, "store-a.localhost", "shop-a.localhost", 1)

// webPage is a folder with its browser running, at the checkout.
func webPage(t *testing.T, cases string) *pagePurchase {
	t.Helper()
	newV1Side(t)
	p := &pagePurchase{t: t, b: &standIn{t: t}}
	p.useStandIn()
	p.shop, p.port = webShop(t, cases)
	p.hold = shopOpened(t, webshop.Origin)
	p.browse()
	p.b.tabs[0].config = strings.Split(cases, ",")
	p.fill()
	return p
}

func (p *pagePurchase) useStandIn() {
	seams := shopSeamsOf(testContext(p.t))
	seams.launch = p.b.launch
	// The recorder ends in the test's clean-up, after the test's own context.
	setTestContext(p.t, context.WithValue(context.WithoutCancel(testContext(p.t)), shopSeamsKey{}, seams))
}

func (p *pagePurchase) folder() (h *shopHold) {
	p.t.Helper()
	withSession(p.t, func(s *dealSession) {
		var err error
		h, err = s.shopHoldOf(p.hold)
		require.NoError(p.t, err)
	})
	return h
}

// realChrome starts the browser CAPSULECTL_CHROME names without its sandbox, as
// the other browser tests do: a CI machine lets it have none.
func realChrome(t *testing.T) string {
	t.Helper()
	chrome := os.Getenv("CAPSULECTL_CHROME")
	if chrome == "" {
		t.Skip("CAPSULECTL_CHROME is not set")
	}
	path := filepath.Join(t.TempDir(), "chrome")
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\nexec '"+chrome+"' --no-sandbox \"$@\"\n"), 0o700))
	return path
}

// clearsShops deletes the shops' folders at the end of a test with a real browser.
// A helper process of the browser can outlive it for a moment and write to its
// profile, which the test's own clean-up of its folder would fail on.
func clearsShops(t *testing.T) {
	t.Helper()
	withSession(t, func(s *dealSession) {
		root := s.shopRoot()
		t.Cleanup(func() {
			err := os.RemoveAll(root)
			for until := time.Now().Add(20 * time.Second); err != nil && time.Now().Before(until); err = os.RemoveAll(root) {
				time.Sleep(100 * time.Millisecond)
			}
			assert.NoError(t, err)
		})
	})
}

// browse starts deal shop browser and waits until its tab shows the shop.
func (p *pagePurchase) browse(extra ...string) {
	p.t.Helper()
	chrome := "chrome" // the stand-in's
	if p.b == nil {
		chrome = realChrome(p.t)
		clearsShops(p.t)
	}
	args := append([]string{"--profile", "deal", "deal", "shop", "browser", "--hold", p.hold, "--chrome", chrome, "--headless", "--shop-port", strconv.Itoa(p.port)}, extra...)
	ended := make(chan error, 1)
	p.ended = ended
	go func() {
		_, err := invokeRaw(p.t, "", args...)
		ended <- err
	}()
	p.t.Cleanup(func() {
		p.quit()
	})
	h := p.folder()
	p.root = h.dir
	for until := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if w, err := h.watched(); err == nil && len(w.tabs) > 0 {
			if l, err := h.linkPage(p.t.Context(), "", ""); err == nil {
				l.close()
				return
			}
		}
		select {
		case err := <-ended:
			p.ended = nil
			require.FailNow(p.t, "the recorder ended", "%v", err)
		default:
		}
		require.True(p.t, time.Now().Before(until), "the browser shows no shop")
	}
}

// driver is the agent's own program in the browser: a connection beside deal
// shop's.
func (p *pagePurchase) driver(use func(l *pageLink)) {
	p.t.Helper()
	l, err := p.folder().linkPage(p.t.Context(), "", "")
	require.NoError(p.t, err)
	defer l.close()
	use(l)
}

// fill puts the lamp in the cart, and the tab goes on to its checkout.
func (p *pagePurchase) fill() {
	p.t.Helper()
	p.driver(func(l *pageLink) {
		tool, err := l.find("add_to_cart", pageLoad)
		require.NoError(p.t, err)
		a, _, err := l.invoke(tool)
		require.NoError(p.t, err)
		require.NotNil(p.t, a.Object)
		_, err = l.find(pageReadTool, pageLoad)
		require.NoError(p.t, err)
	})
}

// quit closes the browser and waits for the recorder's end.
func (p *pagePurchase) quit() {
	if p.ended == nil {
		return
	}
	if conn, _, err := dialBrowser(context.Background(), p.profile()); err == nil {
		_, _ = conn.send("", "Browser.close", map[string]any{})
		defer func() { _ = conn.ws.Close() }()
	}
	select {
	case err := <-p.ended:
		assert.NoError(p.t, err)
	case <-time.After(20 * time.Second):
		assert.Fail(p.t, "the recorder does not end")
	}
	p.ended = nil
}

func (p *pagePurchase) profile() string { return filepath.Join(p.dir(), shopProfileDir) }

// dir is the holding folder, there or not.
func (p *pagePurchase) dir() string { return p.root }

// run runs a deal shop command of this folder. A pause is no failure.
func (p *pagePurchase) run(args ...string) map[string]any {
	p.t.Helper()
	out, err := p.try(args...)
	if err != nil {
		require.ErrorIs(p.t, err, cli.ErrPaused, "%s", out)
	}
	return decodeOut(p.t, out)
}

// try runs the command as an agent does: a yes names the review printed last.
func (p *pagePurchase) try(args ...string) (string, error) {
	p.t.Helper()
	if slices.Contains(args, "--yes") && !slices.Contains(args, "--review") {
		args = append(slices.Clone(args), "--review", strconv.Itoa(max(p.review, 1)))
	}
	out, err := invoke(p.t, "", append([]string{"--profile", "deal", "deal", "shop", args[0], "--hold", p.hold}, args[1:]...)...)
	p.said += out
	if err != nil {
		p.said += err.Error()
	}
	var shown struct {
		Result string `json:"result"`
		Answer int    `json:"answer"`
	}
	if json.NewDecoder(strings.NewReader(out)).Decode(&shown) == nil && shown.Result == pageReview {
		p.review = shown.Answer
	}
	assert.NotContains(p.t, p.said, "/checkout/co-", "no command prints a checkout's address")
	assert.NotContains(p.t, p.said, "/devtools/")
	return out, err
}

func (p *pagePurchase) submit(extra ...string) map[string]any {
	p.t.Helper()
	return p.run(append([]string{"submit", "--check", p.check}, extra...)...)
}

// submits is how many the shop has had for the first checkout.
func (p *pagePurchase) submits() (n int) {
	p.t.Helper()
	resp, err := http.Get("http://127.0.0.1:" + strconv.Itoa(p.port) + "/checkout/co-1/submits")
	require.NoError(p.t, err)
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(p.t, err)
	require.NoError(p.t, json.Unmarshal(raw, &n))
	return n
}

// approved reads the checkout, agrees, ties the folder and passes the check.
func (p *pagePurchase) approved() {
	p.t.Helper()
	read := p.run("page")
	require.Equal(p.t, "ready", read["step"], "%v", read)
	p.dealID = shopAgreeAt(p.t, p.hold, webshop.Origin, shopTerms, 1)
	text, _ := invoke(p.t, "", "--profile", "deal", "deal", "check", "--deal", p.dealID, "--input", writeJSON(p.t, pagePay))
	out := decodeOut(p.t, text)
	p.check = out["check_id"].(string)
	if out["verdict"] == "pause" { // the same purchase again
		dealRun(p.t, "note", "--deal", p.dealID, "--kind", "approval", "--check", p.check, "--choice", "proceed", "--said", "yes, buy it again",
			"--shown-card", writeFile(p.t, "card.txt", []byte(out["approval_text"].(string))))
		return
	}
	require.Equal(p.t, "pass", out["verdict"], "%v", out)
}

func (p *pagePurchase) sentArgs() []string {
	args := shopSentArgs(p.dealID, p.check)
	args[len(args)-1] = webshop.Origin
	return args
}

// sent is a purchase up to its recorded payment.
func (p *pagePurchase) sent() map[string]any {
	p.t.Helper()
	p.approved()
	return dealRun(p.t, p.sentArgs()...)
}

func webSent(t *testing.T, cases string) *pagePurchase {
	t.Helper()
	p := webPage(t, cases)
	p.sent()
	return p
}

// records are the evidence steps of one source, as words.
func (p *pagePurchase) records(source string) (out []string) {
	p.t.Helper()
	withSession(p.t, func(s *dealSession) {
		_, events, err := s.shopDeal(p.t.Context(), p.dealID)
		require.NoError(p.t, err)
		for _, se := range events {
			if e := se.Event.Evidence; e != nil && e.Source == source {
				out = append(out, e.About+" | "+e.Detail)
			}
		}
	})
	return out
}

// open is whether the payment still waits for its end.
func (p *pagePurchase) open() (open bool) {
	p.t.Helper()
	withSession(p.t, func(s *dealSession) {
		ds, events, err := s.shopDeal(p.t.Context(), p.dealID)
		require.NoError(p.t, err)
		open, _, _, err = ds.shopPayments(p.t.Context(), p.dealID, events)
		require.NoError(p.t, err)
	})
	return open
}

// edit changes the shop's answers from here on.
func (p *pagePurchase) edit(change func(submits int, answer map[string]any)) {
	p.shop.Edit = func(submits int, raw []byte) []byte {
		answer := map[string]any{}
		assert.NoError(p.t, json.Unmarshal(raw, &answer))
		change(submits, answer)
		raw, err := json.Marshal(answer)
		assert.NoError(p.t, err)
		return raw
	}
}

// settle closes the payment and returns what was printed.
func (p *pagePurchase) settle(status string, extra ...string) string {
	p.t.Helper()
	if status == "failed" && !slices.Contains(extra, "--no-order") {
		extra = append(extra, "--no-order", "the shop has none")
	}
	out, err := invoke(p.t, "", append([]string{"--profile", "deal", "deal", "settle", "--deal", p.dealID, "--check", p.check, "--status", status, "--rail", "simulated",
		"--out", filepath.Join(p.t.TempDir(), "leg.json")}, extra...)...)
	require.NoError(p.t, err, "%s", out)
	return out
}

// A purchase from the first read to the receipt, with the shop's review step:
// two submits, the second after the person's yes.
func TestWebShopPurchase(t *testing.T) {
	p := webPage(t, "review")
	first := p.sent()
	assert.Contains(t, first["next"], "deal shop submit --hold "+p.hold)

	got := p.submit()
	require.Equal(t, pageReview, got["result"], "%v", got)
	assert.Equal(t, 1, p.submits())
	assert.Equal(t, pageReview, p.submit()["result"], "asked again, nothing is sent")
	assert.Equal(t, 1, p.submits())

	got = p.submit("--yes", "yes, that is the lamp")
	require.Equal(t, pagePlaced, got["result"], "%v", got)
	assert.Equal(t, "1001", got["order_number"])
	assert.Contains(t, got["next"], "--payment-ref 1001")
	assert.Equal(t, 2, p.submits())
	assert.Equal(t, pagePlaced, p.submit()["result"], "a rerun reads the receipt")
	assert.Equal(t, 2, p.submits())

	yes := p.records(reviewYesSource)
	require.Len(t, yes, 1)
	assert.Regexp(t, `^the person's yes after the shop's review step, for the check of step \d+ and the checkout answer with digest [0-9a-f]{64} \| yes, that is the lamp$`, yes[0])
	for _, input := range p.b.received {
		assert.Equal(t, "{}", input, "no address and no payment method is sent")
	}
	report := dealRun(t, "report", "--deal", p.dealID)
	assert.Contains(t, report["confirmation"].(map[string]any)["lines"], reviewYesLine)

	assert.Contains(t, p.settle("settled", "--payment-ref", "1001"), "close that browser")
	assert.DirExists(t, p.dir(), "kept while the browser runs")
	p.quit()
	assert.NoDirExists(t, p.profile(), "settled, sealed and the browser shut: the shop's session goes")
	assert.DirExists(t, p.dir(), "the order can be read again")
}

// What the shop's page does, and what one submit comes to: the submits are
// counted at the shop.
func TestWebShopCases(t *testing.T) {
	for _, tc := range []struct {
		cases, result string
		submits       int
		readOnly      bool
	}{
		{"", pagePlaced, 1, true},
		{"changed-total", shopNotOrdered, 1, false},
		{"replaced-tool", pagePlaced, 1, true},
		{"lost-answer", pagePlaced, 1, true},
		{"challenge", pagePersons, 1, true},
		{"both-asks", pagePersons, 1, true},
		{"inner-frame", pagePlaced, 1, true},
		{"slow-submit", pagePlaced, 1, true},
	} {
		t.Run("cases="+tc.cases, func(t *testing.T) {
			p := webSent(t, tc.cases)
			got := p.submit()
			assert.Equal(t, tc.result, got["result"], "%v", got)
			assert.Equal(t, tc.submits, p.submits())
			assert.Equal(t, tc.readOnly, got["read_only"] != nil, "%v", got)
			again := p.submit()
			assert.Equal(t, tc.result, again["result"], "%v", again)
			assert.Equal(t, tc.submits, p.submits(), "a rerun sends nothing")
			assert.True(t, p.open())
			assert.Equal(t, tc.result == shopNotOrdered, strings.Contains(got["next"].(string), "--status failed"), "%v", got["next"])
			if tc.result != pagePlaced {
				_, err := p.try("submit", "--check", p.check, "--yes", "yes")
				require.ErrorIs(t, err, cli.ErrPaused)
				assert.Equal(t, tc.submits, p.submits(), "nor does a yes there")
				assert.Empty(t, p.records(reviewYesSource))
			}
		})
	}
}

// New tools at the review step are listed again before the second submit.
func TestWebShopChangedTools(t *testing.T) {
	p := webSent(t, "changed-tools")
	require.Equal(t, pageReview, p.submit()["result"])
	assert.Equal(t, pagePlaced, p.submit("--yes", "yes")["result"])
	assert.Equal(t, 2, p.submits())
}

// The page's own script submits after the first read: this tool sends nothing,
// whatever the checkout shows later.
func TestWebShopOtherSubmit(t *testing.T) {
	p := webPage(t, "other-submit,review")
	p.approved()
	dealRun(t, p.sentArgs()...)
	got := p.submit()
	assert.Equal(t, pagePersons, got["result"], "%v", got)
	assert.Equal(t, pageOtherSubmit, got["read_only"])
	assert.Equal(t, 1, p.submits(), "the page's own")
	p.edit(func(_ int, answer map[string]any) {
		answer["status"] = "ready_for_complete"
		delete(answer, "messages")
	})
	assert.Equal(t, shopUnknown, p.submit()["result"], "ready again changes nothing")
	assert.Equal(t, 1, p.submits())
}

// other runs a submit of another program in the first tab, and leaves it going.
func (p *pagePurchase) other() {
	p.b.mu.Lock()
	defer p.b.mu.Unlock()
	p.b.submitIn(p.b.tabs[0])
}

// A slow submit by another program is on its way while the checkout still reads
// as ready. Without the recorder this tool's own would then place the order
// without the person's yes.
func TestWebShopSlowOtherSubmit(t *testing.T) {
	for _, held := range []bool{false, true} {
		t.Run("events held back="+strconv.FormatBool(held), func(t *testing.T) {
			p := &pagePurchase{}
			hold := make(chan struct{})
			newV1Side(t)
			*p = pagePurchase{t: t, b: &standIn{t: t}}
			p.useStandIn()
			var on atomic.Bool
			seams := shopSeamsOf(testContext(t))
			seams.hearing = func() {
				if on.Load() {
					<-hold
				}
			}
			setTestContext(t, context.WithValue(testContext(t), shopSeamsKey{}, seams))
			p.shop, p.port = webShop(t, "review,slow-submit")
			p.hold = shopOpened(t, webshop.Origin)
			p.browse()
			p.fill()
			p.sent()
			on.Store(held)
			p.other()
			if held {
				time.AfterFunc(700*time.Millisecond, func() { close(hold) })
			}
			got := p.submit()
			assert.Equal(t, shopUnknown, got["result"], "%v", got)
			assert.Equal(t, "ready", got["step"], "the checkout did not show it yet")
			assert.Equal(t, pageOtherSubmit, got["read_only"])
			require.Eventually(t, func() bool { return p.submits() == 1 }, 5*time.Second, 50*time.Millisecond)
			assert.Equal(t, pagePersons, p.submit()["result"])
			_, err := p.try("submit", "--check", p.check, "--yes", "yes")
			require.Error(t, err, "this check asked for no review")
			assert.Equal(t, 1, p.submits())
			assert.True(t, p.open())
		})
	}
}

// Another program submits at the review step, while the person thinks.
func TestWebShopOtherSubmitAtReview(t *testing.T) {
	p := webSent(t, "review")
	require.Equal(t, pageReview, p.submit()["result"])
	p.other()
	require.Eventually(t, func() bool { return p.submits() == 2 }, 5*time.Second, 20*time.Millisecond)
	got := p.submit("--yes", "yes")
	assert.Equal(t, pagePlaced, got["result"], "the shop shows one completed order: %v", got)
	assert.Equal(t, 2, p.submits())
	assert.Empty(t, p.records(reviewYesSource))
}

// A second tab ends the submits, also when it is closed again, and whenever it
// was there.
func TestWebShopSecondTab(t *testing.T) {
	shut := func(p *pagePurchase, tab *standInTab) {
		p.b.mu.Lock()
		defer p.b.mu.Unlock()
		tab.gone = true
	}
	t.Run("before the first read", func(t *testing.T) {
		p := webPage(t, "")
		shut(p, p.b.open(webshop.Origin+"/"))
		assert.Equal(t, pageSecondTab, p.run("page")["read_only"])
	})
	t.Run("with a slow submit in it", func(t *testing.T) {
		p := webSent(t, "slow-submit")
		tab := p.b.open(webshop.Origin + "/checkout/co-1")
		p.b.mu.Lock()
		p.b.submitIn(tab)
		p.b.mu.Unlock()
		shut(p, tab)
		got := p.submit()
		assert.Equal(t, shopUnknown, got["result"], "%v", got)
		assert.NotEmpty(t, got["read_only"])
		require.Eventually(t, func() bool { return p.submits() == 1 }, 5*time.Second, 50*time.Millisecond)
	})
	t.Run("two tabs at the shop", func(t *testing.T) {
		p := webSent(t, "")
		p.b.open(webshop.Origin + "/checkout/co-1")
		assert.Equal(t, shopUnknown, p.submit()["result"])
		assert.Zero(t, p.submits())
	})
}

// Another checkout in the tab is refused, and its answer is not kept.
func TestWebShopOtherCheckout(t *testing.T) {
	p := webSent(t, "")
	resp, err := http.Post("http://127.0.0.1:"+strconv.Itoa(p.port)+"/cart", "", nil)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	p.b.mu.Lock()
	p.b.goTo(p.b.tabs[0], webshop.Origin+"/checkout/co-2")
	p.b.mu.Unlock()
	kept := len(p.records(wrappedSource))
	assert.Contains(t, p.submit()["note"], "another checkout")
	assert.Len(t, p.records(wrappedSource), kept)
	p.b.mu.Lock()
	p.b.goTo(p.b.tabs[0], webshop.Origin+"/checkout/co-1")
	p.b.mu.Unlock()
	assert.Equal(t, shopUnknown, p.submit()["result"], "for good")
	assert.Zero(t, p.submits())
}

// What the checkout shows after the person's yes decides, and any difference
// stops the second submit.
func TestWebShopAfterTheYes(t *testing.T) {
	person := map[string]any{"type": "error", "severity": "requires_buyer_input"}
	review := map[string]any{"type": "error", "severity": "requires_buyer_review"}
	line := func(a map[string]any) map[string]any { return a["line_items"].([]any)[0].(map[string]any) }
	p := webSent(t, "review")
	require.Equal(t, pageReview, p.submit()["result"])
	defer func() { p.t = t }()
	files := map[string][]byte{}
	for _, name := range []string{shopPageFile, "order-" + p.digest() + ".json"} {
		raw, err := os.ReadFile(filepath.Join(p.dir(), name))
		require.NoError(t, err)
		files[name] = raw
	}
	for name, tc := range map[string]struct {
		edit   func(a map[string]any)
		result string
	}{
		"total":            {func(a map[string]any) { a["totals"].([]any)[0].(map[string]any)["amount"] = 4650 }, shopNotOrdered},
		"item":             {func(a map[string]any) { line(a)["item"].(map[string]any)["title"] = "chair" }, shopNotOrdered},
		"quantity":         {func(a map[string]any) { line(a)["quantity"] = 2 }, shopNotOrdered},
		"id":               {func(a map[string]any) { a["id"] = "co-9" }, shopUnknown},
		"order number":     {func(a map[string]any) { a["order"] = map[string]any{"id": "5"} }, shopUnknown},
		"in progress":      {func(a map[string]any) { a["status"] = "complete_in_progress"; delete(a, "messages") }, shopUnknown},
		"ready again":      {func(a map[string]any) { a["status"] = "ready_for_complete"; delete(a, "messages") }, shopUnknown},
		"status not known": {func(a map[string]any) { a["status"] = "resting" }, shopUnknown},
		"challenge first":  {func(a map[string]any) { a["messages"] = []any{person, review} }, pagePersons},
		"challenge second": {func(a map[string]any) { a["messages"] = []any{review, person} }, pagePersons},
		"severity unknown": {func(a map[string]any) {
			a["messages"] = []any{review, map[string]any{"type": "error", "severity": "x"}}
		}, pagePersons},
		"input asked in a message of no type": {func(a map[string]any) {
			a["messages"] = []any{review, map[string]any{"severity": "requires_buyer_input"}}
		}, pagePersons},
		"input asked in a warning": {func(a map[string]any) {
			a["messages"] = []any{map[string]any{"type": "warning", "severity": "requires_buyer_input"}, review}
		}, pagePersons},
		"no message":        {func(a map[string]any) { delete(a, "messages") }, pagePersons},
		"payment data then": {func(a map[string]any) { a["payment"] = map[string]any{"instruments": []any{"Visa 1111"}} }, pagePersons},
	} {
		t.Run(name, func(t *testing.T) {
			p.t, p.shop.Edit = t, nil
			for name, raw := range files { // each case starts at the review
				require.NoError(t, os.WriteFile(filepath.Join(p.dir(), name), raw, 0o600))
			}
			p.edit(func(_ int, a map[string]any) { tc.edit(a) })
			got := p.submit("--yes", "yes")
			assert.Equal(t, tc.result, got["result"], "%v", got)
			assert.Equal(t, tc.result == shopNotOrdered, strings.Contains(got["next"].(string), "--status failed"))
			assert.Equal(t, 1, p.submits())
			assert.Empty(t, p.records(reviewYesSource), "no yes is sealed for a submit that is not made")
			assert.True(t, p.open())
			p.shop.Edit = nil
			p.submit("--yes", "yes")
			assert.Equal(t, 1, p.submits(), "for good, also when the review is back")
		})
	}
}

// Each stop leaves a run that the next one finishes without another submit.
func TestWebShopStopped(t *testing.T) {
	for _, tc := range []struct {
		point          string
		submits, after int
		result         string
	}{
		{"order state written", 0, 0, shopUnknown}, // whether it went out is not known to the next run
		{"answer kept", 0, 1, pagePlaced},          // the read before the submit
		{"answer sealed", 0, 1, pagePlaced},
		{"submit answered", 1, 1, pagePlaced},
	} {
		t.Run(tc.point, func(t *testing.T) {
			p := webSent(t, "")
			stopAt(t, tc.point, 1, func() { _, _ = p.try("submit", "--check", p.check) })
			assert.Equal(t, tc.submits, p.submits())
			assert.Equal(t, tc.result, p.submit()["result"])
			assert.Equal(t, tc.after, p.submits())
			p.submit()
			assert.Equal(t, tc.after, p.submits())
		})
	}
	t.Run("yes sealed", func(t *testing.T) {
		p := webSent(t, "review")
		require.Equal(t, pageReview, p.submit()["result"])
		stopAt(t, "yes sealed", 1, func() { _, _ = p.try("submit", "--check", p.check, "--yes", "go on") })
		assert.Equal(t, pagePlaced, p.submit("--yes", "go on")["result"])
		assert.Len(t, p.records(reviewYesSource), 1, "the same yes is sealed once")
		assert.Equal(t, 2, p.submits())
	})
	t.Run("the review not shown yet", func(t *testing.T) {
		p := webSent(t, "review")
		stopAt(t, "submit answered", 1, func() { _, _ = p.try("submit", "--check", p.check) })
		assert.Equal(t, pageReview, p.submit("--yes", "yes")["result"], "a yes before anybody saw the review is none")
		assert.Equal(t, 1, p.submits())
		assert.Empty(t, p.records(reviewYesSource))
		assert.Equal(t, pagePlaced, p.submit("--yes", "yes")["result"])
		assert.Equal(t, 2, p.submits())
	})
	t.Run("the review not printed", func(t *testing.T) {
		p := webSent(t, "review")
		c := testCommand()
		c.SetOut(noOutput{})
		c.SetErr(io.Discard)
		c.SetArgs([]string{"--profile", "deal", "deal", "shop", "submit", "--hold", p.hold, "--check", p.check})
		require.Error(t, c.ExecuteContext(testContext(t)))
		require.Equal(t, 1, p.submits())
		assert.Equal(t, pageReview, p.submit("--yes", "yes")["result"], "nobody saw it")
		assert.Equal(t, 1, p.submits())
		assert.Equal(t, pagePlaced, p.submit("--yes", "yes")["result"])
	})
	t.Run("the review not printed by the installed program", func(t *testing.T) {
		p := webSent(t, "review")
		dir, err := buildInstalled()
		require.NoError(t, err, installed.out)
		full, err := os.Open(os.DevNull) // open for reading: every write fails
		require.NoError(t, err)
		defer func() { _ = full.Close() }()
		// Every run is the program's, whose clock is ahead of the test's.
		submit := func(out io.Writer, more ...string) {
			c := exec.CommandContext(t.Context(), filepath.Join(dir, "capsulectl"), append([]string{"--profile", "deal", "deal", "shop", "submit", "--hold", p.hold, "--check", p.check}, more...)...)
			c.Env, c.Stdout = append(os.Environ(), "CAPSULECTL_PLUGIN_ROOTS="+filepath.Join(dir, "plugins")), out
			require.Error(t, c.Run())
		}
		submit(full)
		require.Equal(t, 1, p.submits())
		var out bytes.Buffer
		submit(&out, "--yes", "yes", "--review", "1")
		got := decodeOut(t, out.String())
		assert.Equal(t, pageReview, got["result"], "nobody saw it")
		assert.Equal(t, "paused", got["error_class"])
		assert.Equal(t, "capsule-cli-result/v1", got["spec_version"])
		assert.Equal(t, 1, p.submits())
	})
	t.Run("another review printed and not noted", func(t *testing.T) {
		p := webSent(t, "review")
		require.Equal(t, pageReview, p.submit()["result"])
		p.edit(func(_ int, a map[string]any) { a["note"] = "delivery on Friday" })
		stopAt(t, "review printed", 1, func() { _, _ = p.try("submit", "--check", p.check) })
		assert.Equal(t, pageReview, p.submit("--yes", "yes")["result"])
		assert.Equal(t, 1, p.submits())
		assert.Empty(t, p.records(reviewYesSource))
	})
	t.Run("the second submit's state written", func(t *testing.T) {
		p := webSent(t, "review")
		require.Equal(t, pageReview, p.submit()["result"])
		stopAt(t, "order state written", 1, func() { _, _ = p.try("submit", "--check", p.check, "--yes", "go on") })
		assert.Equal(t, pagePersons, p.submit("--yes", "go on")["result"])
		assert.Equal(t, 1, p.submits())
	})
}

// What the person is told when the recorder has ended, by what is known of the
// submits.
func TestWebShopRecorderStopped(t *testing.T) {
	const gone = " The browser is closed too."
	for name, tc := range map[string]struct {
		cases  string
		before func(p *pagePurchase)
		said   string
	}{
		"no payment yet":  {"", func(p *pagePurchase) { p.approved() }, stoppedNoOrder + gone},
		"paid, no submit": {"", func(p *pagePurchase) { p.sent() }, stoppedNoOrder + stoppedPaid + gone},
		"state written": {"", func(p *pagePurchase) {
			p.sent()
			stopAt(p.t, "order state written", 1, func() { _, _ = p.try("submit", "--check", p.check) })
		}, stoppedMaybe + gone},
		"tool failed":          {"tool-throws", func(p *pagePurchase) { p.sent(); p.submit(); assert.Zero(p.t, p.submits()) }, stoppedMaybe + gone},
		"review":               {"review", func(p *pagePurchase) { p.sent(); p.submit() }, stoppedAsked + gone},
		"challenge":            {"challenge", func(p *pagePurchase) { p.sent(); p.submit() }, stoppedAsked + gone},
		"review and challenge": {"review,challenge", func(p *pagePurchase) { p.sent(); p.submit(); p.submit("--yes", "yes") }, stoppedAsked + gone},
	} {
		t.Run(name, func(t *testing.T) {
			p := webPageCases(t, tc.cases)
			tc.before(p)
			before := p.submits()
			p.quit()
			read := p.run("page")
			assert.True(t, strings.HasPrefix(read["note"].(string), recorderStopped+tc.said), "%v", read["note"])
			assert.Contains(t, read["note"], "deal shop browser --hold "+p.hold)
			assert.Equal(t, p.open(), strings.Contains(read["next"].(string), "The payment stays open"), "%v", read["next"])
			assert.Contains(t, read["note"], "Cause: deal shop: ")
			if p.open() {
				assert.Equal(t, shopUnknown, p.submit()["result"])
			}

			// A new run opens the same checkout, for reading only.
			p.browse()
			read = p.run("page")
			assert.NotNil(t, read["step"], "%v", read)
			assert.NotNil(t, read["read_only"])
			assert.True(t, strings.HasPrefix(read["note"].(string), recorderStopped), "%v", read["note"])
			assert.NotContains(t, read["note"], gone)
			if p.open() {
				p.submit()
				if _, err := p.try("submit", "--check", p.check, "--yes", "yes"); err != nil {
					assert.NotErrorIs(t, err, errBrowserLost)
				}
			}
			assert.Equal(t, before, p.submits())
		})
	}
}

// webPageCases takes tool-throws too, which is the browser's and not the shop's.
func webPageCases(t *testing.T, cases string) *pagePurchase {
	t.Helper()
	if cases != "tool-throws" {
		return webPage(t, cases)
	}
	p := webPage(t, "")
	p.b.mu.Lock()
	p.b.tabs[0].config = []string{cases}
	p.b.mu.Unlock()
	return p
}

// After a restart the address may show another checkout, and another shop on
// another port is refused before a browser starts.
func TestWebShopRestart(t *testing.T) {
	p := webSent(t, "")
	p.quit()
	other, port := webShop(t, "")
	_ = other
	started := p.b.started
	out, err := p.try("browser", "--chrome", "chrome", "--shop-port", strconv.Itoa(port))
	require.ErrorContains(t, err, "another port is another shop", "%s", out)
	assert.Equal(t, started, p.b.started)

	p.edit(func(_ int, a map[string]any) { a["id"] = "co-7" })
	p.browse()
	got := p.submit()
	assert.Equal(t, shopUnknown, got["result"], "%v", got)
	assert.Contains(t, got["note"], "another checkout")
	assert.True(t, p.open())
	assert.Zero(t, p.submits())
}

// Two first starts at once: one runs, and only its port is kept.
func TestWebShopTwoStarts(t *testing.T) {
	newV1Side(t)
	p := &pagePurchase{t: t, b: &standIn{t: t}}
	p.useStandIn()
	p.shop, p.port = webShop(t, "")
	_, other := webShop(t, "")
	p.hold = shopOpened(t, webshop.Origin)
	p.root = p.folder().dir
	ends := make(chan error, 2)
	for _, port := range []int{p.port, other} {
		go func() {
			_, err := invokeRaw(t, "", "--profile", "deal", "deal", "shop", "browser", "--hold", p.hold, "--chrome", "chrome", "--shop-port", strconv.Itoa(port))
			ends <- err
		}()
	}
	select {
	case err := <-ends:
		require.ErrorContains(t, err, "nothing was started")
	case <-time.After(20 * time.Second):
		require.Fail(t, "both run")
	}
	h := p.folder()
	require.Eventually(t, func() bool { w, err := h.watched(); return err == nil && len(w.tabs) == 1 }, 10*time.Second, 20*time.Millisecond)
	p.b.mu.Lock()
	assert.Equal(t, strconv.Itoa(h.Port), p.b.port)
	assert.Equal(t, 1, p.b.started)
	p.b.mu.Unlock()
	p.ended = ends
	p.quit()
}

// Payment data in an answer is in no file, no record and no output, and the
// record says that the answer was not kept.
func TestWebShopPaymentData(t *testing.T) {
	const card = "4111 1111 1111 1111"
	nowhere := func(t *testing.T, p *pagePurchase) {
		t.Helper()
		leaks := func(text, where string) {
			// Not the last digits alone: a random id may hold them.
			for _, v := range []string{"4111 1111", "41111111", "card of Pat"} {
				assert.NotContains(t, text, v, where)
			}
		}
		leaks(p.said, "printed")
		require.NoError(t, filepath.WalkDir(p.dir(), func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			raw, err := os.ReadFile(path)
			leaks(string(raw), path)
			return err
		}))
		if p.dealID != "" {
			_, bodies := shopJournal(t, p.dealID)
			leaks(bodies, "the journal")
			leaks(strings.Join(append(p.records(wrappedSource), p.records(shopCompareSource)...), "\n"), "the records")
		}
	}
	for name, edit := range map[string]func(a map[string]any){
		"saved card": func(a map[string]any) {
			a["payment"] = map[string]any{"instruments": []any{map[string]any{"last_digits": "1111", "name": "card of Pat"}}}
		},
		"in a message": func(a map[string]any) {
			a["messages"] = []any{map[string]any{"type": "info", "content": "Paid with " + card + " today"}}
		},
		"as a number": func(a map[string]any) { a["x"] = json.Number("4111111111111111") },
	} {
		t.Run(name, func(t *testing.T) {
			p := webPage(t, "")
			p.edit(func(_ int, a map[string]any) { edit(a) })
			for range 2 {
				first := p.run("page")
				assert.Equal(t, paymentDataNote, first["payment_data"], "%v", first)
				assert.Nil(t, first["items"])
			}
			p.dealID = shopAgreeAt(t, p.hold, webshop.Origin, shopTerms, 0)
			dealRun(t, "shop", "seal", "--hold", p.hold, "--deal", p.dealID)
			said := p.records(shopCompareSource)
			require.Len(t, said, 2, "one for each answer")
			for _, line := range said {
				assert.Contains(t, line, "not compared, there was no approval yet, and not kept: it holds payment data")
			}
			p.check = dealRun(t, "check", "--deal", p.dealID, "--input", writeJSON(t, pagePay))["check_id"].(string)
			dealRun(t, p.sentArgs()...)
			stopAt(t, "answer dropped", 1, func() { _, _ = p.try("submit", "--check", p.check) })
			got := p.submit()
			assert.Equal(t, pagePlaced, got["result"], "%v", got)
			assert.Contains(t, got["next"], "--payment-ref THE_ORDER_NUMBER --out")
			assert.Nil(t, got["order_number"])
			raw, err := os.ReadFile(filepath.Join(p.dir(), "order-"+p.digest()+".json"))
			require.NoError(t, err)
			assert.NotContains(t, string(raw), `"review"`, "nor its digest")
			said = p.records(shopCompareSource)[2:]
			require.Len(t, said, 4, "the stopped read, the read, the submit's answer, the receipt: %v", said)
			for _, line := range said {
				assert.Contains(t, line, "and not kept: it holds payment data. currency same, total same, item same, article_number same, quantity same")
			}
			assert.Empty(t, p.records(wrappedSource))
			nowhere(t, p)
		})
	}
	t.Run("in the review answer", func(t *testing.T) {
		p := webSent(t, "review")
		p.edit(func(submits int, a map[string]any) {
			if submits > 0 {
				a["payment"] = map[string]any{"instruments": []any{card}}
			}
		})
		for _, args := range [][]string{nil, {"--yes", "yes"}, {"--yes", "yes"}} {
			got := p.submit(args...)
			assert.Equal(t, pagePersons, got["result"], "%v", got)
			assert.Contains(t, got["note"], pageReviewHidden)
			assert.NotNil(t, got["read_only"])
			raw, err := os.ReadFile(filepath.Join(p.dir(), "order-"+p.digest()+".json"))
			require.NoError(t, err)
			assert.NotContains(t, string(raw), `"review":`, "no digest of it")
		}
		p.quit()
		p.browse()
		assert.Contains(t, p.submit("--yes", "yes")["note"], pageReviewHidden)
		assert.Empty(t, p.records(reviewYesSource))
		assert.Equal(t, 1, p.submits())
		assert.True(t, p.open())
		nowhere(t, p)
	})
	t.Run("as the checkout's id", func(t *testing.T) {
		p := webPage(t, "")
		p.edit(func(_ int, a map[string]any) { a["id"] = card })
		_, err := p.try("page")
		require.ErrorContains(t, err, "was not kept")
		assert.NoFileExists(t, filepath.Join(p.dir(), shopPageFile))
		nowhere(t, p)
	})
	t.Run("nothing in the member", func(t *testing.T) {
		p := webPage(t, "")
		p.edit(func(_ int, a map[string]any) { a["payment"] = map[string]any{"instruments": []any{}, "selected": nil} })
		assert.Nil(t, p.run("page")["payment_data"])
	})
}

// The clean-up waits for the browser, takes the profile as soon as the payment
// is closed, and leaves the answers.
func TestWebShopCleanUp(t *testing.T) {
	t.Run("failed, then the browser shut, then a new purchase", func(t *testing.T) {
		p := webSent(t, "changed-total")
		require.Equal(t, shopNotOrdered, p.submit()["result"])
		p.quit()
		assert.DirExists(t, p.profile(), "the payment is open")
		p.browse()
		assert.Contains(t, p.settle("failed"), "close that browser")
		assert.DirExists(t, p.profile())
		p.quit()
		assert.NoDirExists(t, p.profile())
		assert.FileExists(t, filepath.Join(p.dir(), "1.answer"))
		for _, args := range [][]string{{"page"}, {"submit", "--check", p.check}, {"browser", "--chrome", "chrome"}} {
			_, err := p.try(args...)
			assert.ErrorContains(t, err, "closed", "%v", args)
		}
		old := p.dir()
		p.shop, p.port = webShop(t, "")
		p.hold = shopOpened(t, webshop.Origin)
		p.browse()
		p.fill()
		p.sent()
		assert.Equal(t, pagePlaced, p.submit()["result"])
		assert.DirExists(t, old)
	})
	t.Run("the browser shut first", func(t *testing.T) {
		p := webSent(t, "changed-total")
		p.submit()
		p.quit()
		p.settle("failed")
		assert.NoDirExists(t, p.profile(), "at the settle")
	})
	t.Run("the recorder killed", func(t *testing.T) {
		p := webSent(t, "changed-total")
		p.submit()
		p.settle("failed")
		// The browser holds its lock alone, as after a kill of the recorder.
		h := p.folder()
		lock, err := lockShopFile(filepath.Join(h.dir, shopWatchLock))
		require.NoError(t, err)
		require.Nil(t, lock, "the recorder runs")
		p.b.mu.Lock()
		fd, err := syscall.Dup(int(p.b.lock.Fd()))
		p.b.mu.Unlock()
		require.NoError(t, err)
		left := os.NewFile(uintptr(fd), "left")
		p.quit()
		assert.DirExists(t, p.profile(), "a browser still has the profile")
		require.NoError(t, left.Close())
		out := dealRunText(t, "shop", "open", "--origin", webshop.Origin)
		assert.NotContains(t, out, "warning")
		assert.NoDirExists(t, p.profile())
	})
	t.Run("ended by a signal", func(t *testing.T) {
		p := webPage(t, "changed-total")
		p.quit()
		ctx, end := context.WithCancel(context.WithoutCancel(testContext(t)))
		restore := setTestContext(t, ctx)
		p.browse()
		p.fill()
		ended := p.ended
		restore()
		p.sent()
		p.settle("failed")
		require.DirExists(t, p.profile())
		end()
		assert.NoError(t, <-ended)
		p.ended = nil
		assert.NoDirExists(t, p.profile(), "the clean-up runs all the same")
	})
	t.Run("a clean-up that fails does not fail the settle", func(t *testing.T) {
		p := webSent(t, "changed-total")
		p.submit()
		p.quit()
		require.NoError(t, os.WriteFile(filepath.Join(p.profile(), "x"), nil, 0o600))
		require.NoError(t, os.Chmod(p.profile(), 0o500))
		t.Cleanup(func() { _ = os.Chmod(p.profile(), 0o700) })
		assert.Contains(t, p.settle("failed"), "could not be deleted")
		assert.False(t, p.open())
	})
}

func dealRunText(t *testing.T, args ...string) string {
	t.Helper()
	out, err := invoke(t, "", append([]string{"--profile", "deal", "deal"}, args...)...)
	require.NoError(t, err, "%s", out)
	return out
}

// Only a completed checkout's order number may stand in a shared copy: one that
// a page gives with another status stays private.
func TestWebShopSharedCopyNotCompleted(t *testing.T) {
	p := webSent(t, "")
	p.edit(func(_ int, a map[string]any) { a["order"] = map[string]any{"id": "739142"} })
	require.Equal(t, shopUnknown, p.submit()["result"])
	p.settle("settled", "--payment-ref", "739142")
	tickCovering(t)
	assert.Contains(t, v1Err(t, "report", "--deal", p.dealID, "--share", "counterparty", "--to", "Kettle Shop", "--bundle", filepath.Join(t.TempDir(), "c.json")), "a payment's reference repeats one held in")
}

// An object a person noted themselves frees no number, whatever its label.
func TestPageOrderIDs(t *testing.T) {
	object := []byte(`{"id":"co-1","status":"completed","order":{"id":"739142"}}`)
	at := time.Date(2026, 12, 30, 15, 0, 0, 0, time.UTC)
	e := &dealEvidence{About: pageAbout(3, pageReadTool, webshop.Origin, at), Wrapped: &dealWrapped{Type: shopTypePageTool, Object: object}}
	assert.Equal(t, []string{"739142"}, wooOrderIDs(e))
	e.About = "the receipt the shop showed me"
	assert.Empty(t, wooOrderIDs(e))
	e.About, e.Wrapped.Object = pageAbout(3, pageReadTool, webshop.Origin, at), []byte(`{"id":"co-1","status":"ready_for_complete","order":{"id":"739142"}}`)
	assert.Empty(t, wooOrderIDs(e))
}

// The recorder cannot write its notes: it ends, and nothing is submitted.
func TestWebShopNotesNotWritten(t *testing.T) {
	r := &shopRecorder{hearing: func() {}, tabs: map[string]string{}}
	f, err := os.CreateTemp(t.TempDir(), "x")
	require.NoError(t, err)
	require.NoError(t, f.Close())
	r.log = f
	params := []byte(`{"toolName":"` + pageSubmitTool + `","invocationId":"c"}`)
	assert.ErrorContains(t, r.heard(debugMessage{Method: "WebMCP.toolInvoked", Params: params}), "so it stopped")
}

// Who may submit where: `order` and `submit` never share a check, a yes needs a
// review step, a real shop is refused without a connection.
func TestWebShopRefuses(t *testing.T) {
	p := webSent(t, "")
	_, err := p.try("submit", "--check", p.check, "--yes", "yes")
	assert.ErrorContains(t, err, "this check has none")
	_, err = p.try("submit", "--check", p.check, "--yes", " ")
	assert.ErrorContains(t, err, "own words")
	_, err = p.try("order", "--check", p.check, "--input", writeJSON(t, shopPeople))
	assert.ErrorContains(t, err, "deal shop submit orders there")
	out, err := invoke(t, "", append([]string{"--profile", "deal", "deal"}, p.sentArgs()...)...)
	require.Error(t, err)
	assert.Contains(t, out+err.Error(), "deal shop submit --hold "+p.hold, "a repeated --sent names it too")
	_, err = p.try("browser", "--chrome", "chrome")
	assert.ErrorContains(t, err, "still runs")
	assert.Zero(t, p.submits())

	h := p.folder()
	require.NoError(t, os.WriteFile(filepath.Join(h.dir, "order-"+p.digest()+".json"), []byte(`{"n":9}`), 0o600))
	_, err = p.try("submit", "--check", p.check)
	assert.ErrorContains(t, err, "deal shop order was used")
	assert.Zero(t, p.submits())

	started := p.b.started
	p.hold = shopOpened(t, "https://shop.example")
	for _, args := range [][]string{{"page"}, {"submit", "--check", p.check}, {"browser", "--chrome", "chrome"}} {
		_, err := p.try(args...)
		assert.ErrorContains(t, err, "is not a test shop", "%v", args)
	}
	assert.Equal(t, started, p.b.started)
	p.hold = h.id
}

func (p *pagePurchase) digest() string {
	_, digest := shopGoOf(p.t, p.hold, p.dealID, p.check)
	return digest
}

// What deal shop cart prints of an item keeps every member, also one the shop
// left out; a page's checkout has no id and no price of an item to print.
func TestShopItemMembers(t *testing.T) {
	for want, item := range map[string]any{
		`{"article_number":"","id":0,"item":"mug","price_minor":"","quantity":1}`: shopCartLine{Item: "mug", Quantity: 1},
		`{"article_number":"","item":"mug","quantity":1}`:                         pageItem{Item: "mug", Quantity: 1},
	} {
		data, err := json.Marshal(item)
		require.NoError(t, err)
		assert.Equal(t, want, string(data))
	}
}

// Only deal shop seals a review_yes.
func TestWebShopYesReserved(t *testing.T) {
	_, dealID := func() (string, string) { newTestShop(t); return shopAgreed(t) }()
	for _, source := range []string{reviewYesSource, shopCompareSource} {
		_, err := invoke(t, "", "--profile", "deal", "deal", "note", "--deal", dealID, "--kind", "evidence", "--input", writeJSON(t, `{"about":"x","source":"`+source+`","detail":"yes"}`))
		assert.ErrorContains(t, err, "is sealed only by deal shop")
	}
}

// The connection breaks at each message of a submit: no run submits after one
// that may have.
func TestWebShopConnectionCut(t *testing.T) {
	for _, method := range []string{"Target.getTargets", "Target.attachToTarget", "Page.enable", "WebMCP.enable", "WebMCP.disable", "Page.getFrameTree", "WebMCP.invokeTool"} {
		t.Run(method, func(t *testing.T) {
			p := webSent(t, "")
			n := 0
			p.b.mu.Lock()
			p.b.cut = func(m string) bool {
				if m == method {
					n++
				}
				return m == method && n == 1
			}
			p.b.mu.Unlock()
			out, _ := p.try("submit", "--check", p.check)
			assert.NotContains(t, out, `"result":"placed"`)
			assert.Zero(t, p.submits())
			p.submit()
			assert.LessOrEqual(t, p.submits(), 1)
		})
	}
	t.Run("at the submit itself", func(t *testing.T) {
		p := webSent(t, "")
		n := 0
		p.b.mu.Lock()
		p.b.cut = func(m string) bool {
			if m == "WebMCP.invokeTool" {
				n++
			}
			return m == "WebMCP.invokeTool" && n == 2
		}
		p.b.mu.Unlock()
		assert.Equal(t, shopUnknown, p.submit()["result"])
		assert.Equal(t, shopUnknown, p.submit()["result"])
		assert.Zero(t, p.submits())
	})
	late := func(p *pagePurchase, nth int) {
		p.b.mu.Lock()
		defer p.b.mu.Unlock()
		p.b.cutLate = true
		p.b.cut = func(m string) bool {
			if m == "WebMCP.invokeTool" {
				nth--
			}
			return m == "WebMCP.invokeTool" && nth == 0
		}
	}
	t.Run("the read made, its id lost", func(t *testing.T) {
		p := webSent(t, "")
		late(p, 1)
		_, err := p.try("page")
		require.ErrorIs(t, err, errBrowserLost)
		assert.Contains(t, cli.SafeError(err), "the call may have been made")
		p.neverSubmits()
	})
	t.Run("the browser gives no id", func(t *testing.T) {
		p := webSent(t, "")
		p.b.mu.Lock()
		p.b.noID = true
		p.b.mu.Unlock()
		_, err := p.try("page")
		assert.Equal(t, "deal shop: the browser gave no usable id for the call of get_checkout, and the call may have been made", cli.SafeError(err))
		p.b.mu.Lock()
		p.b.noID = false
		p.b.mu.Unlock()
		p.neverSubmits()
	})
	t.Run("the submit made, its id lost", func(t *testing.T) {
		p := webSent(t, "")
		late(p, 2)
		assert.Equal(t, shopUnknown, p.submit()["result"])
		require.Eventually(t, func() bool { return p.submits() == 1 }, 5*time.Second, 20*time.Millisecond)
		assert.Equal(t, pagePlaced, p.submit()["result"])
		assert.Equal(t, 1, p.submits())
	})
}

// The page goes on while the checkout is read, as to the receipt right after an
// order. Chrome then answers the read never, or gives its id and nothing more.
func TestWebShopPageMovesDuringRead(t *testing.T) {
	leaves := func(p *pagePurchase, leave func(read int) (left, id bool)) {
		p.b.mu.Lock()
		defer p.b.mu.Unlock()
		p.b.reads, p.b.leave = 0, leave
	}
	for name, read := range map[string]int{"before the submit": 1, "after it": 2} {
		for told, id := range map[string]bool{"no id": false, "an id": true} {
			t.Run(name+", "+told, func(t *testing.T) {
				p := webSent(t, "")
				leaves(p, func(n int) (bool, bool) { return n == read, id })
				got := p.submit()
				assert.Equal(t, pagePlaced, got["result"], "%v", got)
				assert.Equal(t, 1, p.submits())
			})
		}
	}
	t.Run("while the tab is looked for", func(t *testing.T) {
		p := webSent(t, "")
		p.b.mu.Lock()
		p.b.loading = 3
		p.b.mu.Unlock()
		assert.Equal(t, pagePlaced, p.submit()["result"])
		assert.Equal(t, 1, p.submits())
	})
	// The first read had no answer, and the next gives none: nothing is submitted
	// at this checkout any more, also when the page is well again.
	for name, spoil := range map[string]func(b *standIn){
		"then the tool is gone":    func(b *standIn) { b.tabs[0].tools = nil },
		"then the call is refused": func(b *standIn) { b.refuse = pageReadTool },
	} {
		t.Run(name, func(t *testing.T) {
			p := webSent(t, "")
			leaves(p, func(int) (bool, bool) {
				b := p.b // after the page has loaded anew
				time.AfterFunc(0, func() { b.mu.Lock(); defer b.mu.Unlock(); spoil(b) })
				return true, false
			})
			_, err := p.try("submit", "--check", p.check)
			require.Error(t, err)
			leaves(p, nil)
			p.b.mu.Lock()
			p.b.refuse = ""
			p.b.goTo(p.b.tabs[0], p.b.tabs[0].url())
			p.b.mu.Unlock()
			p.neverSubmits()
		})
	}
	t.Run("no request starts after the limit", func(t *testing.T) {
		p := webSent(t, "")
		p.driver(func(l *pageLink) {
			l.conn.limit = time.Now().Add(-time.Second)
			assert.ErrorIs(t, l.settle(), errBrowserLost)
		})
	})
	t.Run("at every read", func(t *testing.T) {
		p := webSent(t, "")
		leaves(p, func(int) (bool, bool) { return true, false })
		_, err := p.try("submit", "--check", p.check)
		assert.Equal(t, "deal shop: the page moved on while the checkout was read", cli.SafeError(err))
		leaves(p, nil)
		p.neverSubmits()
	})
}

// A person is told why the browser or the page could not be used.
func TestWebShopFailuresAreShown(t *testing.T) {
	newV1Side(t)
	hold := shopOpened(t, webshop.Origin)
	_, err := invoke(t, "", "--profile", "deal", "deal", "shop", "browser", "--hold", hold, "--chrome", "/usr/bin/true")
	assert.Equal(t, "deal shop: the browser ended before the recorder could listen", cli.SafeError(err))
	p := webSent(t, "")
	p.edit(func(_ int, a map[string]any) { delete(a, "status") })
	_, err = p.try("page")
	assert.Equal(t, "deal shop: the answer of get_checkout does not read as a checkout, and was not kept", cli.SafeError(err))
}

// An old port file names a port another program has: it is not taken for the
// browser.
func TestWebShopStalePortFile(t *testing.T) {
	dir := t.TempDir()
	b := &standIn{t: t}
	lock, err := lockShopFile(filepath.Join(dir, "lock"))
	require.NoError(t, err)
	_, err = b.launch("", []string{"--remote-allow-origins=" + debugCaller, "--remote-debugging-port=0", "--user-data-dir=" + dir, "about:blank"}, lock)
	require.NoError(t, err)
	defer b.exit()
	conn, _, err := dialBrowser(t.Context(), dir)
	require.NoError(t, err)
	require.NoError(t, conn.ws.Close())
	raw, err := os.ReadFile(filepath.Join(dir, shopPortFile))
	require.NoError(t, err)
	port, _, _ := strings.Cut(string(raw), "\n")
	for _, file := range []string{port + "\n/devtools/browser/another", port + "\n/json", "0\n/devtools/browser/x", "x", ""} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, shopPortFile), []byte(file), 0o600))
		_, _, err = dialBrowser(t.Context(), dir)
		assert.Equal(t, errBrowserLost, err, file)
	}
}

// A shared copy of a purchase through the page's tools passes the gate, and
// holds neither the yes nor a page's address.
func TestWebShopSharedCopy(t *testing.T) {
	p := webSent(t, "review")
	p.edit(func(_ int, a map[string]any) {
		if order, ok := a["order"].(map[string]any); ok {
			order["id"] = "739142" // of a real length
		}
	})
	p.submit()
	placed := p.submit("--yes", "yes, go on")
	require.Equal(t, pagePlaced, placed["result"])
	require.Contains(t, placed["next"], "--payment-ref 739142 ")
	p.settle("settled", "--payment-ref", "739142")
	tickCovering(t)
	out := filepath.Join(t.TempDir(), "copy.json")
	dealRun(t, "report", "--deal", p.dealID, "--share", "counterparty", "--to", "Kettle Shop", "--bundle", out)
	raw, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "yes, go on")
	assert.NotContains(t, string(raw), "/checkout/co-")
	assert.NotContains(t, string(raw), "after the shop's review step")

	// The same number held by another step is a private value as before.
	dealRun(t, "note", "--deal", p.dealID, "--kind", "evidence", "--input", writeJSON(t, `{"about":"a call","source":"phone","detail":"the caller gave 739142"}`))
	tickCovering(t)
	assert.Contains(t, v1Err(t, "report", "--deal", p.dealID, "--share", "counterparty", "--to", "Kettle Shop", "--bundle", filepath.Join(t.TempDir(), "c.json")), "a payment's reference repeats one held in")
}

// The installed program prints the browser's address while it runs, which is
// when the agent needs it, and ends well on Ctrl-C.
func TestPresentationWebShopProcess(t *testing.T) {
	chrome := realChrome(t)
	newV1Side(t)
	clearsShops(t)
	_, port := webShop(t, "")
	dir, err := buildInstalled()
	require.NoError(t, err, installed.out)
	shop := func(args ...string) *exec.Cmd {
		c := exec.CommandContext(t.Context(), filepath.Join(dir, "capsulectl"), append([]string{"--profile", "deal", "deal", "shop"}, args...)...)
		c.Env = append(os.Environ(), "CAPSULECTL_PLUGIN_ROOTS="+filepath.Join(dir, "plugins"))
		return c
	}
	// Opened by the program too: the test's clock is not the program's.
	opened, err := shop("open", "--origin", webshop.Origin).Output()
	require.NoError(t, err, "%s", opened)
	c := shop("browser", "--hold", decodeOut(t, string(opened))["hold"].(string), "--chrome", chrome, "--headless", "--shop-port", strconv.Itoa(port))
	var said bytes.Buffer
	c.Stderr = &said
	out, err := c.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, c.Start())
	lines := bufio.NewScanner(out)
	require.True(t, lines.Scan(), "%s", &said)
	started := shopBrowserStarted{}
	require.NoError(t, json.Unmarshal(lines.Bytes(), &started), "%s", lines.Text())
	resp, err := http.Get(started.Address + "/json/list")
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	require.NoError(t, c.Process.Signal(os.Interrupt))
	assert.False(t, lines.Scan(), "%s", lines.Text())
	assert.NoError(t, c.Wait(), "%s", &said)
	assert.Empty(t, said.String())
}

// The main cases in a real browser. It runs where CAPSULECTL_CHROME names one.
func TestPresentationWebShopChrome(t *testing.T) {
	realChrome(t)
	for _, tc := range []struct {
		cases, result string
		submits       int
	}{
		{"review", pageReview, 1},
		{"changed-tools", pageReview, 1},
		{"changed-total", shopNotOrdered, 1},
		{"replaced-tool", pagePlaced, 1},
		{"lost-answer", pagePlaced, 1},
		{"challenge", pagePersons, 1},
		{"inner-frame", pagePlaced, 1},
		{"other-submit", pagePlaced, 1}, // the page's own, noticed at the first read
	} {
		t.Run("cases="+tc.cases, func(t *testing.T) {
			newV1Side(t)
			setTestContext(t, context.WithoutCancel(testContext(t)))
			p := &pagePurchase{t: t}
			p.shop, p.port = webShop(t, tc.cases)
			p.hold = shopOpened(t, webshop.Origin)
			p.browse()
			p.fill()
			p.sent()
			got := p.pastCrash(p.submit())
			assert.Equal(t, tc.result, got["result"], "%v", got)
			if tc.result == pageReview {
				got = p.pastCrash(p.submit("--yes", "yes, that is the lamp"))
				assert.Equal(t, pagePlaced, got["result"], "%v", got)
				tc.submits++
			}
			assert.Equal(t, tc.submits, p.submits())
			if tc.cases == "other-submit" {
				assert.Contains(t, got["next"], "this tool sent no order")
			}
			p.quit()
			assert.DirExists(t, p.profile(), "the payment is open")
			before := p.submits()
			p.browse()
			assert.Contains(t, p.submit()["note"], recorderStopped)
			assert.Equal(t, before, p.submits())
			p.quit()
			if tc.result == shopNotOrdered {
				p.settle("failed")
			} else if got["result"] == pagePlaced {
				p.settle("settled", "--payment-ref", "1001")
			} else {
				return
			}
			// A helper process of the browser can outlive it for a moment: the folder is
			// kept then, with a warning, and the next command deletes it.
			for until := time.Now().Add(20 * time.Second); time.Now().Before(until); time.Sleep(100 * time.Millisecond) {
				if _, err := os.Stat(p.profile()); err != nil {
					break
				}
				withSession(t, func(s *dealSession) { s.root().cleanShopHolds(t.Context(), t.Output()) })
			}
			assert.NoDirExists(t, p.profile())
		})
	}
}

// Payment data by where it stands in an answer.
func TestHoldsPaymentData(t *testing.T) {
	for object, want := range map[string]bool{
		`{}`:             false,
		`{"payment":{}}`: false,
		`{"payment":{"instruments":[],"selected":null,"name":""}}`: false,
		`{"payment":{"instruments":[{"type":"card"}]}}`:            true,
		`{"Payment":{"ready":false}}`:                              true,
		`{"payment":"x"}`:                                          true,
		`{"a":{"payment":{"type":"card"}}}`:                        false, // another object's member
		`{"a":[{"b":"card 4111 1111 1111 1111."}]}`:                true,
		`{"a":4111111111111111}`:                                   true,
		`{"4111111111111111":1}`:                                   true,
		`{"totals":[{"type":"total","amount":4500}],"id":"co-1"}`:  false,
		`[1]`: true,
	} {
		assert.Equal(t, want, holdsPaymentData(json.RawMessage(object)), object)
	}
}

// A checkout seen once at another step than ready is never submitted, also when
// it is ready again and whichever command saw it.
func TestWebShopUnusualStep(t *testing.T) {
	for name, edit := range map[string]func(a map[string]any){
		"challenge": func(a map[string]any) {
			a["messages"] = []any{map[string]any{"type": "error", "severity": "requires_buyer_input"}}
		},
		"in progress":      func(a map[string]any) { a["status"] = "complete_in_progress" },
		"status not known": func(a map[string]any) { a["status"] = "resting" },
		"completed":        func(a map[string]any) { a["status"], a["order"] = "completed", map[string]any{"id": "5"} },
		"no checkout":      func(a map[string]any) { delete(a, "status") },
	} {
		for _, args := range [][]string{{"page"}, {"submit"}} {
			t.Run(name+" at "+args[0], func(t *testing.T) {
				p := webSent(t, "")
				p.edit(func(_ int, a map[string]any) { edit(a) })
				_, err := p.try(append(args, "--check", p.check)...)
				if name == "no checkout" {
					require.ErrorContains(t, err, "does not read as a checkout")
				}
				p.shop.Edit = nil
				p.neverSubmits()
			})
		}
	}
	for _, answer := range []string{`[]`, `null`, `"undefined"`, `7`} {
		for _, args := range [][]string{{"page"}, {"submit"}} {
			t.Run(answer+" at "+args[0], func(t *testing.T) {
				p := webSent(t, "")
				p.shop.Edit = func(int, []byte) []byte { return []byte(answer) }
				_, err := p.try(append(args, "--check", p.check)...)
				require.ErrorContains(t, err, "the page gave no answer")
				p.shop.Edit = nil
				p.neverSubmits()
			})
		}
	}
}

// neverSubmits is that a checkout that is ready again is only read.
func (p *pagePurchase) neverSubmits() {
	p.t.Helper()
	got := p.submit()
	assert.Equal(p.t, shopUnknown, got["result"], "%v", got)
	assert.NotNil(p.t, got["read_only"])
	assert.Zero(p.t, p.submits())
	assert.True(p.t, p.open())
}

// A review that changed is not submitted when it is as before again, whatever
// saw the change and wherever that run stopped.
func TestWebShopChangedReview(t *testing.T) {
	for _, tc := range []struct{ args, stop string }{{"page", ""}, {"submit", ""}, {"submit", "answer kept"}, {"page", "answer kept"}, {"submit", "answer sealed"}} {
		t.Run(tc.args+" "+tc.stop, func(t *testing.T) {
			p := webSent(t, "review")
			require.Equal(t, pageReview, p.submit()["result"])
			p.edit(func(_ int, a map[string]any) { a["totals"].([]any)[0].(map[string]any)["amount"] = 4650 })
			args := []string{tc.args, "--check", p.check}
			if tc.args == "page" {
				args = args[:1] // the check is the submit's then
			}
			if tc.stop == "" {
				p.run(args...)
			} else {
				stopAt(t, tc.stop, 1, func() { _, _ = p.try(args...) })
			}
			p.shop.Edit = nil
			assert.Equal(t, pagePersons, p.submit("--yes", "yes")["result"])
			assert.Equal(t, 1, p.submits())
			assert.Empty(t, p.records(reviewYesSource))
		})
	}
}

// A yes holds for the very answer the person was shown. When anything in the
// checkout has changed since, nothing is sent and the person is asked again.
func TestWebShopYesNamesTheReview(t *testing.T) {
	p := webSent(t, "review")
	first := p.submit()
	require.Equal(t, pageReview, first["result"])
	assert.Nil(t, first["note"])
	assert.Nil(t, p.submit()["note"], "the same answer again")

	p.edit(func(_ int, a map[string]any) { a["note"] = "deliver to 2 Other Street" })
	old := strconv.Itoa(p.review)
	again := p.submit("--yes", "yes to the first", "--review", old)
	require.Equal(t, pageReview, again["result"], "%v", again)
	assert.Contains(t, again["note"], pageYesOutdated)
	assert.Contains(t, again["next"], "--review "+strconv.Itoa(p.review))
	retried := p.submit("--yes", "yes to the first", "--review", old)
	assert.Equal(t, pageReview, retried["result"], "the same command once more is no yes to the new answer")
	assert.Contains(t, retried["note"], pageYesUnused)
	assert.Equal(t, 1, p.submits())
	assert.Empty(t, p.records(reviewYesSource), "that yes is not sealed")
	assert.Contains(t, again["note"], "something else changed")
	assert.Contains(t, again["note"], again["file"].(string)+"; the one shown before is in "+filepath.Join(p.root, ""))
	raw, err := os.ReadFile(again["file"].(string))
	require.NoError(t, err)
	require.Contains(t, string(raw), "2 Other Street")
	digest, err := wrappedDigest(raw, wrappedJCS)
	require.NoError(t, err)

	require.Equal(t, pagePlaced, p.submit("--yes", "yes, there")["result"])
	assert.Equal(t, 2, p.submits())
	yes := p.records(reviewYesSource)
	require.Len(t, yes, 1)
	assert.Contains(t, yes[0], digest+" | yes, there")
}

// A review that could not be printed was not shown, and the change is still told.
func TestWebShopChangedReviewStopped(t *testing.T) {
	p := webSent(t, "review")
	require.Equal(t, pageReview, p.submit()["result"])
	p.edit(func(_ int, a map[string]any) { a["note"] = "deliver to 2 Other Street" })
	stopAt(t, "review printed", 1, func() { _, _ = p.try("submit", "--check", p.check, "--yes", "yes to the first") })
	again := p.submit("--yes", "yes to the first")
	assert.Equal(t, pageReview, again["result"])
	assert.Contains(t, again["note"], "something else changed")
	assert.Equal(t, 1, p.submits())
}

// refusedFailed is `deal settle --status failed` as it is refused.
func (p *pagePurchase) refusedFailed(extra ...string) string {
	p.t.Helper()
	out, err := invoke(p.t, "", append([]string{"--profile", "deal", "deal", "settle", "--deal", p.dealID, "--check", p.check, "--status", "failed", "--rail", "simulated",
		"--out", filepath.Join(p.t.TempDir(), "leg.json")}, extra...)...)
	require.Error(p.t, err, "%s", out)
	assert.True(p.t, p.open(), "the payment stays open")
	return err.Error()
}

// A payment whose order the shop has is never closed as failed, whether the
// answer that showed the order was kept or not, and whatever is said.
func TestWebShopPlacedIsNotFailed(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(p *pagePurchase)
		result string
	}{
		{"placed", func(*pagePurchase) {}, pagePlaced},
		{"another total", func(p *pagePurchase) {
			p.edit(func(submits int, a map[string]any) {
				if submits > 0 {
					a["totals"] = []any{map[string]any{"type": "total", "amount": 1}}
				}
			})
		}, shopDifferent},
		{"not kept", func(p *pagePurchase) {
			p.edit(func(submits int, a map[string]any) {
				if submits > 0 {
					a["payment"] = map[string]any{"instruments": []any{map[string]any{"id": "x"}}}
				}
			})
		}, pagePlaced},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := webSent(t, "")
			tc.change(p)
			require.Equal(t, tc.result, p.submit()["result"])
			assert.Contains(t, p.refusedFailed(), "the shop has an order")
			assert.Contains(t, p.refusedFailed("--no-order", "there is none"), "the shop has an order")
			assert.Empty(t, p.records(noOrderSource))
		})
	}
}

// A payment whose order is not known is closed as failed only on the person's
// word, and the record says so.
func TestWebShopUnknownIsFailedOnTheWord(t *testing.T) {
	const word = "I looked at the shop, it has no order"
	for name, stop := range map[string]func(p *pagePurchase){
		"an answer that was lost": func(p *pagePurchase) {
			stopAt(p.t, "order state written", 1, func() { _, _ = p.try("submit", "--check", p.check) })
		},
		"another program's submit": func(p *pagePurchase) {
			p.edit(func(_ int, a map[string]any) { a["status"] = "complete_in_progress"; delete(a, "order") })
			p.other()
			require.Equal(p.t, shopUnknown, p.submit()["result"])
		},
		"a folder's state that cannot be read": func(p *pagePurchase) {
			require.NoError(p.t, os.WriteFile(filepath.Join(p.root, shopPageFile), []byte("{"), 0o600))
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := webSent(t, "")
			stop(p)
			assert.Contains(t, p.refusedFailed(), "it is not known whether the shop has an order")
			assert.Contains(t, p.refusedFailed("--no-order", " "), "the person's own words")
			assert.Empty(t, p.records(noOrderSource))
			p.settle("failed", "--no-order", word)
			assert.False(t, p.open())
			said := p.records(noOrderSource)
			require.Len(t, said, 1)
			assert.Regexp(t, `^the person's word that the shop has no order, for the payment on the check of step [1-9]\d* \| `+word+`$`, said[0])
			tickCovering(t)
			assert.Contains(t, dealRun(t, "report", "--deal", p.dealID)["confirmation"].(map[string]any)["lines"], noOrderLine)
		})
	}
}

// Whatever this tool read last, somebody else can have ordered in the browser
// since: a checkout there is closed as failed only on the word.
func TestWebShopFailedNeedsTheWord(t *testing.T) {
	for name, at := range map[string]func(p *pagePurchase){
		"at the review":        func(p *pagePurchase) { require.Equal(t, pageReview, p.submit()["result"]) },
		"nothing submitted":    func(*pagePurchase) {},
		"another submit":       func(p *pagePurchase) { p.submit(); p.other() },
		"the browser is gone":  func(p *pagePurchase) { p.submit(); p.quit() },
		"no checkout was read": func(p *pagePurchase) { require.NoError(t, os.Remove(filepath.Join(p.root, shopPageFile))) },
	} {
		t.Run(name, func(t *testing.T) {
			p := webSent(t, "review")
			at(p)
			assert.Contains(t, p.refusedFailed(), "it is not known whether the shop has an order")
			p.settle("failed")
			assert.Len(t, p.records(noOrderSource), 1)
		})
	}
}

// A run that stopped after it sealed the failed leg is finished by the same
// command, whatever is known of the order by then.
func TestWebShopFailedFinished(t *testing.T) {
	p := webSent(t, "review")
	require.Equal(t, pageReview, p.submit()["result"])
	p.settle("failed")
	withSession(t, func(s *dealSession) {
		_, err := s.db.ExecContext(t.Context(), `UPDATE deal_v1_sends SET leg_digest=''`)
		require.NoError(t, err)
	})
	require.True(t, p.open())
	// No word this time: the leg is sealed.
	dealRunText(t, "settle", "--deal", p.dealID, "--check", p.check, "--status", "failed", "--rail", "simulated", "--out", filepath.Join(t.TempDir(), "leg.json"))
	assert.False(t, p.open())
	assert.Len(t, p.records(noOrderSource), 1)
}

// The word is sealed only with a payment that can be closed.
func TestWebShopWordNotSealed(t *testing.T) {
	p := webSent(t, "review")
	require.Equal(t, pageReview, p.submit()["result"])
	taken := writeFile(t, "leg.json", []byte("x"))
	assert.NotEmpty(t, v1Err(t, "settle", "--deal", p.dealID, "--check", p.check, "--status", "failed", "--rail", "simulated", "--out", taken, "--no-order", "none"))
	assert.Empty(t, p.records(noOrderSource))
	assert.True(t, p.open())
}

// What happens in the browser while the state is written still stops the call,
// and the state says again that nothing was sent.
func TestWebShopLastLook(t *testing.T) {
	during := func(p *pagePurchase, act func()) {
		seams := shopSeamsOf(testContext(p.t))
		seams.stop = func(point string) {
			if point == "order state written" {
				act()
			}
		}
		restore := setTestContext(p.t, context.WithValue(testContext(p.t), shopSeamsKey{}, seams))
		defer restore()
		_, _ = p.try("submit", "--check", p.check)
	}
	t.Run("another submit", func(t *testing.T) {
		p := webSent(t, "slow-submit")
		during(p, func() { p.other(); time.Sleep(300 * time.Millisecond) })
		require.Eventually(t, func() bool { return p.submits() == 1 }, 5*time.Second, 50*time.Millisecond, "only the other one")
		assert.NoFileExists(t, filepath.Join(p.dir(), "order-"+p.digest()+".json"))
		assert.Contains(t, p.submit()["next"], "this tool sent no order")
		assert.Equal(t, 1, p.submits())
	})
	t.Run("a second tab", func(t *testing.T) {
		p := webSent(t, "")
		during(p, func() { p.b.open(webshop.Origin + "/"); time.Sleep(300 * time.Millisecond) })
		assert.Equal(t, pageSecondTab, p.submit()["read_only"])
		assert.Zero(t, p.submits())
	})
	t.Run("the page moved", func(t *testing.T) {
		p := webSent(t, "")
		during(p, func() {
			p.b.mu.Lock()
			defer p.b.mu.Unlock()
			p.b.goTo(p.b.tabs[0], webshop.Origin+"/checkout/co-1")
		})
		assert.Zero(t, p.submits())
		assert.NoFileExists(t, filepath.Join(p.dir(), "order-"+p.digest()+".json"))
		assert.Equal(t, pagePlaced, p.submit()["result"], "nothing was sent, so the next run may")
		assert.Equal(t, 1, p.submits())
	})
}

// Without the shop's own page showing the order, the submit's answer alone
// settles nothing.
func TestWebShopReceiptNotRead(t *testing.T) {
	for name, edit := range map[string]func(a map[string]any){
		"another checkout": func(a map[string]any) { a["id"] = "co-9" },
		"not a checkout":   func(a map[string]any) { delete(a, "status") },
	} {
		t.Run(name, func(t *testing.T) {
			p := webSent(t, "")
			n := 0
			p.edit(func(submits int, a map[string]any) {
				if submits > 0 {
					if n++; n > 1 { // the first is the submit's own answer
						edit(a)
					}
				}
			})
			got := p.submit()
			assert.Equal(t, shopUnknown, got["result"], "%v", got)
			assert.NotContains(t, got["next"], "deal settle")
			assert.True(t, p.open())
			p.shop.Edit = nil
			assert.Equal(t, pagePlaced, p.submit()["result"], "once it can be read")
			assert.Equal(t, 1, p.submits())
		})
	}
}
