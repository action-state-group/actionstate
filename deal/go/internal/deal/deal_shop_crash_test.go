// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"strings"
	"testing"
	"time"

	webshop "github.com/action-state-group/actionstate/deal/go/test/webmcpshop/shop"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// crashes has the tab crash at the nth message of that method, counted from now.
func (p *pagePurchase) crashes(method string, nth int, late bool) {
	p.b.mu.Lock()
	defer p.b.mu.Unlock()
	p.b.crashLate, p.b.asked = late, 0
	p.b.crash = func(m string) bool {
		if m == method {
			nth--
		}
		return m == method && nth == 0
	}
}

// reload is the agent loading the same address again in the tab.
func (p *pagePurchase) reload() {
	p.b.mu.Lock()
	defer p.b.mu.Unlock()
	p.b.crash, p.b.tabs[0].crashed = nil, false
	p.b.goTo(p.b.tabs[0], p.b.tabs[0].url())
}

func (p *pagePurchase) askedAfter() int {
	p.b.mu.Lock()
	defer p.b.mu.Unlock()
	return p.b.asked
}

// quick holds that use ends well before the 20 s a lost answer takes.
func quick(t *testing.T, use func()) {
	t.Helper()
	start := time.Now()
	use()
	assert.Less(t, time.Since(start), 10*time.Second)
}

const crashStep = "load the same address again in that same tab, then run this command again"

// A tab that crashes before the submit ends the command at once, and nothing
// was sent. Nothing more is asked of the tab.
func TestWebShopTabCrashesBeforeTheSubmit(t *testing.T) {
	for name, c := range map[string]struct {
		method string
		reads  bool // the reading tool was asked, so nothing is submitted here any more
	}{
		"while the tab is opened":  {"WebMCP.enable", false},
		"while the tool is sought": {"WebMCP.disable", false},
		"while the tool reads":     {"WebMCP.invokeTool", true},
	} {
		t.Run(name, func(t *testing.T) {
			p := webSent(t, "")
			for _, command := range [][]string{{"page"}, {"submit", "--check", p.check}} {
				p.crashes(c.method, 1, false)
				quick(t, func() {
					_, err := p.try(command...)
					require.ErrorIs(t, err, errTabCrashed)
					assert.Equal(t, "deal shop: the page in the browser stopped working: "+crashStep, cli.SafeError(err))
				})
				assert.Zero(t, p.askedAfter())
				p.reload()
			}
			if c.reads {
				p.neverSubmits()
				return
			}
			assert.Equal(t, pagePlaced, p.submit()["result"])
			assert.Equal(t, 1, p.submits())
		})
	}
}

// After a submit a crash leaves the result unknown until a later read finds the
// order. The shop has one submit, and the payment can be closed.
func TestWebShopTabCrashesAfterTheSubmit(t *testing.T) {
	for name, c := range map[string]struct {
		nth    int  // of the calls of the page's tools
		late   bool // the shop had it
		placed bool
		first  string // what the next command says first
	}{
		"the shop never got the submit": {2, false, false, "it is not known whether the shop has an order"},
		"the shop got the submit":       {2, true, true, "it is not known whether the shop has an order"},
		"while the receipt is read":     {3, false, true, "the shop's page showed a completed order"},
	} {
		t.Run(name, func(t *testing.T) {
			p := webSent(t, "")
			p.crashes("WebMCP.invokeTool", c.nth, c.late)
			var got map[string]any
			quick(t, func() { got = p.submit() })
			assert.Equal(t, shopUnknown, got["result"], "%v", got)
			assert.Contains(t, got["note"], "The page in the browser stopped working.")
			assert.Regexp(t, "^it is not known whether the shop has an order", got["next"])
			assert.Contains(t, got["next"], crashStep+": it only reads")
			assert.Zero(t, p.askedAfter())
			assert.True(t, p.open())
			if c.placed {
				require.Eventually(t, func() bool { return p.submits() == 1 }, 5*time.Second, 20*time.Millisecond)
			}

			// The tab as it is: it says nothing to whoever comes now.
			for _, command := range [][]string{{"page"}, {"submit", "--check", p.check}} {
				quick(t, func() {
					_, err := p.try(command...)
					assert.Equal(t, "deal shop: "+c.first+", and now the page in the browser does not answer. Never order again for it. To look again, "+crashStep, cli.SafeError(err))
				})
			}

			p.reload()
			got = p.submit()
			if !c.placed {
				assert.Equal(t, shopUnknown, got["result"], "%v", got)
				assert.Zero(t, p.submits(), "never submitted again")
				return
			}
			assert.Equal(t, pagePlaced, got["result"], "%v", got)
			assert.Equal(t, 1, p.submits())
			p.quit()
			p.settle("settled", "--payment-ref", "1001")
			assert.False(t, p.open())
		})
	}
}

// A tab that crashed after the shop's review and before the confirming call
// stops nothing: with the page back, the person's yes still counts.
func TestWebShopTabCrashedAtTheReview(t *testing.T) {
	p := webSent(t, "review")
	require.Equal(t, pageReview, p.submit()["result"])
	p.b.mu.Lock()
	p.b.down(p.b.tabs[0])
	p.b.mu.Unlock()
	quick(t, func() {
		_, err := p.try("submit", "--check", p.check, "--yes", "yes, that is the lamp")
		require.ErrorIs(t, err, errTabSilent)
		assert.NotContains(t, cli.SafeError(err), "only reads")
	})
	p.reload()
	got := p.submit("--yes", "yes, that is the lamp")
	assert.Equal(t, pagePlaced, got["result"], "%v", got)
	assert.Equal(t, 2, p.submits())
}

// So does one that crashes while the page's tool is sought, or right before the
// confirming call.
func TestWebShopTabCrashesBeforeTheConfirmingCall(t *testing.T) {
	for name, c := range map[string]struct {
		method string
		nth    int
	}{
		"while the reading tool is sought": {"WebMCP.disable", 1},
		"while the submit tool is sought":  {"WebMCP.disable", 2},
		"at the last look":                 {"Page.getFrameTree", 3},
	} {
		t.Run(name, func(t *testing.T) {
			p := webSent(t, "review")
			require.Equal(t, pageReview, p.submit()["result"])
			p.crashes(c.method, c.nth, false)
			quick(t, func() {
				_, err := p.try("submit", "--check", p.check, "--yes", "yes, that is the lamp")
				require.ErrorIs(t, err, errTabCrashed)
				assert.NotContains(t, cli.SafeError(err), "only reads")
			})
			assert.Equal(t, 1, p.submits())
			p.reload()
			got := p.submit("--yes", "yes, that is the lamp")
			assert.Equal(t, pagePlaced, got["result"], "%v", got)
			assert.Equal(t, 2, p.submits())
		})
	}
	t.Run("the first submit, at the last look", func(t *testing.T) {
		p := webSent(t, "")
		p.crashes("Page.getFrameTree", 3, false)
		_, err := p.try("submit", "--check", p.check)
		require.ErrorIs(t, err, errTabCrashed)
		assert.Zero(t, p.submits())
		p.reload()
		assert.Equal(t, pagePlaced, p.submit()["result"])
		assert.Equal(t, 1, p.submits())
	})
}

// The crash is told while the browser is asked whether it is still there.
func TestWebShopTabCrashToldLate(t *testing.T) {
	p := webSent(t, "")
	p.b.mu.Lock()
	tab := p.b.tabs[0]
	tab.crashed = true
	p.b.probed = func() { p.b.down(tab) }
	p.b.mu.Unlock()
	_, err := p.try("submit", "--check", p.check)
	require.ErrorIs(t, err, errTabCrashed)
	p.reload()
	assert.Equal(t, pagePlaced, p.submit()["result"])
}

func TestWebShopSlowTabIsWaitedFor(t *testing.T) {
	p := webSent(t, "")
	p.b.mu.Lock()
	p.b.slow = tabAnswer / 2
	p.b.mu.Unlock()
	assert.Equal(t, pagePlaced, p.submit()["result"])
	assert.Equal(t, 1, p.submits())
}

// The same with a real browser: its tab is crashed on purpose, before a command
// and while one listens, and loaded again.
func TestPresentationWebShopTabCrash(t *testing.T) {
	realChrome(t)
	newV1Side(t)
	setTestContext(t, context.WithoutCancel(testContext(t)))
	p := &pagePurchase{t: t}
	p.shop, p.port = webShop(t, "")
	p.hold = shopOpened(t, webshop.Origin)
	p.browse()
	p.fill()
	p.sent()
	require.Equal(t, pagePlaced, p.submit()["result"])
	p.driver(func(l *pageLink) {
		_, err := l.find(pageReadTool, pageLoad)
		require.NoError(t, err)
		quick(t, func() {
			_, err = l.conn.send(l.lister, "Page.crash", map[string]any{})
			require.NoError(t, err)
			_, err = l.find("no_such_tool", pageLoad)
			assert.ErrorIs(t, err, errTabCrashed)
		})
	})
	quick(t, func() {
		_, err := p.try("submit", "--check", p.check)
		require.Error(t, err)
		assert.Contains(t, cli.SafeError(err), crashStep)
	})
	assert.Equal(t, pagePlaced, p.loadedAgain()["result"])
	assert.Equal(t, 1, p.submits())
}

// loadedAgain loads the crashed tab's address in it again, as the person is told
// to, and returns what the same command then reads.
func (p *pagePurchase) loadedAgain() map[string]any {
	p.t.Helper()
	conn, _, err := dialBrowser(p.t.Context(), p.profile())
	require.NoError(p.t, err)
	defer func() { _ = conn.ws.Close() }()
	w, err := p.folder().watched()
	require.NoError(p.t, err)
	var tab struct {
		Info struct {
			URL string `json:"url"`
		} `json:"targetInfo"`
	}
	require.NoError(p.t, conn.call("", "Target.getTargetInfo", map[string]any{"targetId": w.tabs[0]}, &tab))
	var at struct {
		Session string `json:"sessionId"`
	}
	require.NoError(p.t, conn.call("", "Target.attachToTarget", map[string]any{"targetId": w.tabs[0], "flatten": true}, &at))
	_, err = conn.send(at.Session, "Page.navigate", map[string]any{"url": tab.Info.URL})
	require.NoError(p.t, err)
	var got map[string]any
	require.Eventually(p.t, func() bool {
		out, err := p.try("submit", "--check", p.check)
		if err == nil {
			got = decodeOut(p.t, out)
		}
		return err == nil && got["result"] != shopUnknown
	}, 30*time.Second, 200*time.Millisecond)
	return got
}

// pastCrash is got, or what the page says once it is loaded again where Chrome
// itself lost the tab as the page moved on to its receipt (#4615).
func (p *pagePurchase) pastCrash(got map[string]any) map[string]any {
	p.t.Helper()
	if note, _ := got["note"].(string); got["result"] != shopUnknown || !strings.Contains(note, "The page in the browser stopped working.") {
		return got
	}
	p.t.Log("Chrome lost the tab; loading the page again")
	return p.loadedAgain()
}
