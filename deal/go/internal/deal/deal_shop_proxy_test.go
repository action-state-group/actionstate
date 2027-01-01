// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// noProxy has the test start on a computer without a proxy.
func noProxy(t *testing.T) {
	t.Helper()
	for _, name := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "NO_PROXY", "no_proxy", "REQUEST_METHOD"} {
		t.Setenv(name, "")
	}
}

// proxyShop is a shop on the web that stands on this machine; while away, it
// can't be connected to.
type proxyShop struct {
	away  atomic.Bool
	hold  string
	moved atomic.Bool // the first page sends the reader on, with nothing in it
}

func newProxyShop(t *testing.T, origin string) *proxyShop {
	t.Helper()
	w := &proxyShop{}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		if w.moved.Load() {
			w.away.Store(true)
			rw.Header().Set("Location", "/mug")
			rw.WriteHeader(http.StatusFound)
			return
		}
		_, _ = rw.Write([]byte("a mug"))
	}))
	t.Cleanup(srv.Close)
	config := srv.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	config.ServerName = "example.com"
	setTestContext(t, context.WithValue(t.Context(), shopSeamsKey{}, shopSeams{tls: config,
		connect: func(ctx context.Context, _, network, _ string) (net.Conn, error) {
			if w.away.Load() {
				return nil, &net.OpError{Op: "dial", Net: network, Err: errors.New("no route")}
			}
			return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
		}}))
	newV1Side(t)
	w.hold = shopOpened(t, origin)
	return w
}

// fetched is what the person reads when a page can't be read, "" when it can.
func (w *proxyShop) fetched(t *testing.T) string {
	t.Helper()
	_, err := invoke(t, "", "--profile", "deal", "deal", "shop", "fetch", "--hold", w.hold, "/mug?size=2")
	if err == nil {
		return ""
	}
	return cli.SafeError(err)
}

const (
	proxyShopAt = "https://shop.example"
	unreached   = "deal shop: GET " + proxyShopAt + "/mug: no answer came from the shop. Nothing of it was kept"
	behindProxy = "deal shop: GET " + proxyShopAt + "/mug: no answer came from the shop. This computer's settings send web traffic through a proxy, and this command can't use one. " +
		"If this computer has no direct way to the web, use one that has, or ask whoever runs this network to let this command reach the shop directly. Nothing of it was kept"
)

// On a computer that reaches the web only through a proxy the person is told
// so, with what to do; the proxy is asked for nothing, whatever it would do
// with the connection, and its sign-in is never shown (actionstate#4593).
func TestAShopBehindAProxySaysWhatToDo(t *testing.T) {
	noProxy(t)
	var asked atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { asked.Add(1) }))
	t.Cleanup(proxy.Close)
	w := newProxyShop(t, proxyShopAt)
	w.away.Store(true)
	assert.Equal(t, unreached, w.fetched(t), "no proxy")
	t.Setenv("HTTPS_PROXY", "http://someone:"+shopSecret+"@"+proxy.Listener.Addr().String())
	assert.Equal(t, behindProxy, w.fetched(t))
	t.Setenv("NO_PROXY", "shop.example")
	assert.Equal(t, unreached, w.fetched(t), "a shop the settings leave out")
	assert.Zero(t, asked.Load())
}

// A shop that answered before is reached without the proxy, so the sentence
// would mislead: in the same read, or earlier in the folder.
func TestAShopThatAnsweredBlamesNoProxy(t *testing.T) {
	noProxy(t)
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:9")
	w := newProxyShop(t, proxyShopAt)
	w.moved.Store(true)
	assert.Equal(t, "deal shop: GET "+proxyShopAt+", where the shop sent the reader on: no answer came from the shop. Nothing of it was kept", w.fetched(t))
	w.moved.Store(false)
	w.away.Store(false)
	require.Empty(t, w.fetched(t))
	w.away.Store(true)
	assert.Equal(t, unreached, w.fetched(t))
}

// A test shop on this machine and an address inside the network never name the
// proxy: no other computer would reach them.
func TestAnAddressOfThisNetworkBlamesNoProxy(t *testing.T) {
	noProxy(t)
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:9")
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:9")
	w := newProxyShop(t, storeA)
	w.away.Store(true)
	assert.Equal(t, "deal shop: GET "+storeA+"/mug: no answer came from the shop. Nothing of it was kept", w.fetched(t))
	// The command's own dial refuses it before anything is sent.
	const inside = "https://10.255.255.1"
	setTestContext(t, t.Context())
	w.hold = shopOpened(t, inside)
	assert.Equal(t, "deal shop: GET "+inside+"/mug: no answer came from the shop. Nothing of it was kept", w.fetched(t))
}
