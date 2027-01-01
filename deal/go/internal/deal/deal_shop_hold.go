// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"golang.org/x/net/http/httpproxy"
)

// The holding folder of one ordinary web shop (actionstate#4340): what the
// shop sent to this tool, exactly as received, from before a deal exists until
// it is sealed in one. Every command that reads or writes a folder holds the
// deal store's writer lock (openDealSession), so two runs never share one.
//
//	shop/HOLD/shop.json          the shop, its deal, the test shop's session
//	shop/HOLD/N.answer           a line of JSON (shopAnswer), then the body
//	shop/HOLD/N.body             the body alone, made again from N.answer
//	shop/HOLD/go-CHECK           deal settle --sent gave the go on this check
//	shop/HOLD/order-CHECK.json   the one order request of this check
//	shop/HOLD/N.dropped          a page tool's answer that was not kept, and why
//
// deal_shop_browser.go names the files of a purchase through a page's tools.
const (
	shopDir       = "shop"
	shopStateFile = "shop.json"
	shopAnswerExt = ".answer"
	// shopHoldUntied and shopHoldTied are how long a folder stays with no
	// deal, and after its last answer with a deal that has no open payment.
	shopHoldUntied = 24 * time.Hour
	shopHoldTied   = 30 * 24 * time.Hour
	// shopHoldSettled is how long one stays, read only, once its payment settled.
	shopHoldSettled = 120 * 24 * time.Hour
	shopTimeout     = 60 * time.Second
)

// The types a kept answer is sealed under: the request it answers, and nothing
// about whether an order exists.
const (
	shopTypePage  = "shop.page"
	shopTypeCart  = "shop.cart"
	shopTypeOrder = "shop.order"
)

var shopHoldPattern = regexp.MustCompile(`^[0-9a-f]{16}$`)

// shopSeams is what a test puts in a command's context: a server that stands in
// for a shop, and a named point at which the run ends. A command run by a person
// has none. No proxy is used: it would hide the address dialled.
type shopSeams struct {
	connect func(ctx context.Context, origin, network, addr string) (net.Conn, error)
	tls     *tls.Config
	stop    func(point string)
	launch  func(chrome string, args []string, lock *os.File) (shopBrowser, error)
	hearing func() // before the recorder takes in an event
}

type shopSeamsKey struct{}

func shopSeamsOf(ctx context.Context) shopSeams {
	s, _ := ctx.Value(shopSeamsKey{}).(shopSeams)
	if s.connect == nil {
		s.connect = shopDial
	}
	if s.stop == nil {
		s.stop = func(string) {}
	}
	if s.launch == nil {
		s.launch = launchChrome
	}
	if s.hearing == nil {
		s.hearing = func() {}
	}
	return s
}

// shopState is shop.json. The session (cookies, nonce) is a test shop's only.
type shopState struct {
	Origin    string            `json:"origin"`
	CreatedAt time.Time         `json:"created_at"`
	Deal      string            `json:"deal,omitempty"`
	Cookies   map[string]string `json:"cookies,omitempty"`
	Nonce     string            `json:"nonce,omitempty"`
	// Port is where a test shop listens on this machine, once deal shop browser
	// has started there.
	Port int `json:"port,omitempty"`
	// UCP is the interface the shop's profile named, once it was read.
	UCP *ucpWay `json:"ucp,omitempty"`
	// TiedAt is the deal's last step when the folder was tied to it.
	TiedAt int64 `json:"tied_at,omitempty"`
	// Asked are the addresses of a filed paper that the person was to be asked
	// about, by the digest of the address.
	Asked map[string]shopAsked `json:"asked,omitempty"`
	// SettledAt is when the clean-up first saw the payment settled. From then on
	// the folder has no session and only reads.
	SettledAt time.Time `json:"settled_at,omitzero"`
}

// readOnly refuses, once the payment settled, what could lead to another
// purchase from this folder.
func (h *shopHold) readOnly(no func(string) error) error {
	if h.SettledAt.IsZero() {
		return nil
	}
	return no("this folder's payment settled, and the folder only reads from then on. A new purchase needs a folder of its own (deal shop open)")
}

type shopHold struct {
	shopState
	id, dir string
	// look sees an answer before it is written: with drop it is written nowhere,
	// and only that it came.
	look func(a *shopAnswer) (drop bool, err error)
	// words are the person's, given with deal shop fetch --yes before a deal.
	words string
	// probe is set while deal shop open asks the shop what it offers: only a
	// profile that names an interface is kept.
	probe bool
}

// shopAnswer is a kept answer's first line, and its body beside it. Address
// has no query: an order's holds its access key. A page read and an answer of a
// page's tool (Tool) have the full address in Page, and it is never printed.
type shopAnswer struct {
	N           int       `json:"n"`
	Type        string    `json:"type"`
	Method      string    `json:"method"`
	Address     string    `json:"address"`
	Status      int       `json:"status"`
	ContentType string    `json:"content_type"`
	ReceivedAt  time.Time `json:"received_at"`
	Length      int       `json:"length"`
	SHA256      string    `json:"sha256"`
	Tool        string    `json:"tool,omitempty"`
	Page        string    `json:"page,omitempty"`
	// Own says that the deal names the answer as deal shop's in its detail.
	Own bool `json:"own,omitempty"`
	// Found is where a page read's address was found (deal_shop_source.go).
	Found string `json:"found,omitempty"`
	// Head is the status line of an answer over the shop's UCP interface and,
	// when the answer is signed, the fields its signature is checked with.
	Head []byte `json:"headers,omitempty"`
	body []byte
	// location is where the shop sent the reader on to, without its query. It
	// is printed and not kept. next is an address of this shop a page read is
	// sent on to, and never printed: a value in its path may be a key.
	location, next string
	// retryAfter is the header of that name, as sent.
	retryAfter string
}

// about names the answer in the deal: its number is unique in the folder, and
// a deal has one folder.
func (a *shopAnswer) about() string {
	if a.Tool != "" {
		return pageAbout(a.N, a.Tool, a.Address, a.ReceivedAt)
	}
	return fmt.Sprintf("answer %d: %s %s, HTTP %d, received %s", a.N, a.Method, a.Address, a.Status, a.ReceivedAt.Format(time.RFC3339))
}

// shopAbout is about's form: the method, the path and nothing else is read from
// it. deal note refuses an object note in this form, so one in a deal is an
// answer deal shop kept.
var shopAbout = regexp.MustCompile(`^answer [1-9][0-9]*: (?:(GET|POST) https?://[^/, ]+(/\S*)?, HTTP [0-9]{3}|page tool \S+ at \S+), received \S+$`)

// writeShopFile replaces a file whole, so a stopped run leaves the old one or
// the new one and never a part.
func writeShopFile(ctx context.Context, path string, data []byte) (err error) {
	defer func() { err = notWritten(err) }()
	tmp := filepath.Join(filepath.Dir(path), ".new")
	defer func() { _ = os.Remove(tmp) }()
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	shopSeamsOf(ctx).stop("before rename " + filepath.Base(path))
	if err = os.Rename(tmp, path); err != nil {
		return err
	}
	return v1SyncDir(filepath.Dir(path))
}

// notWritten says that the folder could not be written. The person is shown no
// more of the cause than that.
func notWritten(err error) error {
	if err == nil {
		return nil
	}
	return errors.Join(shopFailed("a file of the holding folder could not be written. Look at the free space and the rights of the folder shop beside the deal's store"), err)
}

func (s *dealSession) shopRoot() string { return filepath.Join(s.root().storeDir(), shopDir) }

func (h *shopHold) save(ctx context.Context) error {
	raw, err := json.Marshal(h.shopState)
	if err != nil {
		return err
	}
	return writeShopFile(ctx, filepath.Join(h.dir, shopStateFile), raw)
}

// newShopHold makes a folder for one shop. It is filled under another name, so
// a folder with an id always holds its state.
func (s *dealSession) newShopHold(ctx context.Context, origin string) (*shopHold, error) {
	id, err := randomHex(8)
	if err != nil {
		return nil, err
	}
	h := &shopHold{id: id, shopState: shopState{Origin: origin, CreatedAt: cli.Clock().UTC()}}
	root := s.shopRoot()
	h.dir = filepath.Join(root, "."+h.id)
	if err := os.MkdirAll(h.dir, 0o700); err != nil {
		return nil, notWritten(err)
	}
	if err := h.save(ctx); err != nil {
		return nil, err
	}
	dir := filepath.Join(root, h.id)
	if err := os.Rename(h.dir, dir); err != nil {
		return nil, notWritten(err)
	}
	h.dir = dir
	return h, notWritten(syncDir(root))
}

func (s *dealSession) shopHoldOf(id string) (*shopHold, error) {
	if !shopHoldPattern.MatchString(id) {
		return nil, cli.InputError("--hold is the id deal shop open printed: 16 lowercase hex characters")
	}
	h := &shopHold{id: id, dir: filepath.Join(s.shopRoot(), id)}
	raw, err := os.ReadFile(filepath.Join(h.dir, shopStateFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, cli.InputError("no holding folder " + id + " here: it was deleted, or deal shop open never made it")
	}
	if err == nil {
		err = json.Unmarshal(raw, &h.shopState)
	}
	if origin, oerr := shopOrigin(h.Origin); err == nil && (oerr != nil || origin != h.Origin) {
		err = shopFailed("its shop's address is not one this tool wrote")
	}
	if err != nil {
		return nil, shopFailed("the holding folder %s cannot be read", id)
	}
	return h, nil
}

// shopHolds are the ids of the folders here.
func (s *dealSession) shopHolds() ([]string, error) {
	entries, err := os.ReadDir(s.shopRoot())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	var ids []string
	for _, e := range entries {
		if shopHoldPattern.MatchString(e.Name()) {
			ids = append(ids, e.Name())
		}
	}
	return ids, err
}

// shopHoldOfDeal is the folder tied to a deal, nil when there is none. One whose
// payment settled is given only when the deal has no other.
func (s *dealSession) shopHoldOfDeal(dealID string) (*shopHold, error) {
	var settled *shopHold
	ids, err := s.shopHolds()
	for _, id := range ids {
		h, herr := s.shopHoldOf(id)
		if herr == nil && h.Deal == dealID {
			if h.SettledAt.IsZero() {
				return h, nil
			}
			settled = h
		}
		err = errors.Join(err, herr)
	}
	if settled != nil {
		return settled, nil
	}
	return nil, err
}

// readAnswer is a kept answer. A file whose length or digest does not fit is
// not one.
func (h *shopHold) readAnswer(n int) (*shopAnswer, error) {
	raw, err := os.ReadFile(filepath.Join(h.dir, strconv.Itoa(n)+shopAnswerExt))
	if err != nil {
		return nil, err
	}
	head, body, _ := bytes.Cut(raw, []byte("\n"))
	a := &shopAnswer{body: body}
	if err := json.Unmarshal(head, a); err != nil || a.N != n || a.Length != len(body) || a.SHA256 != digestBytesHex(body) {
		return nil, shopFailed("the kept file of answer %d is damaged: it is not what the shop sent", n)
	}
	return a, nil
}

// answers are the kept answers in order, and the numbers of the damaged ones.
func (h *shopHold) answers() (kept []*shopAnswer, damaged []int, err error) {
	numbers, err := h.numbers()
	for _, n := range numbers {
		if a, rerr := h.readAnswer(n); rerr == nil {
			kept = append(kept, a)
		} else {
			damaged = append(damaged, n)
		}
	}
	return kept, damaged, err
}

func (h *shopHold) numbers() ([]int, error) {
	entries, err := os.ReadDir(h.dir)
	var out []int
	for _, e := range entries {
		if name, ok := strings.CutSuffix(e.Name(), shopAnswerExt); ok {
			if n, nerr := strconv.Atoi(name); nerr == nil {
				out = append(out, n)
			}
		}
	}
	slices.Sort(out)
	return out, err
}

// nextNumber is the number of the next answer: never one an order request
// reserved, whose answer may be lost, nor one of an answer that was not kept.
func (h *shopHold) nextNumber() (int, error) {
	used, err := h.numbers()
	if err != nil {
		return 0, err
	}
	dropped, err := h.dropped()
	if err != nil {
		return 0, err
	}
	for _, d := range dropped {
		used = append(used, d.N)
	}
	orders, err := h.orderStates()
	if err != nil {
		return 0, err
	}
	for _, st := range orders {
		used = append(used, st.N)
	}
	return slices.Max(append(used, 0)) + 1, nil
}

func (h *shopHold) keep(ctx context.Context, a *shopAnswer) error {
	head, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return writeShopFile(ctx, filepath.Join(h.dir, strconv.Itoa(a.N)+shopAnswerExt), slices.Concat(head, []byte("\n"), a.body))
}

// bodyFile is the path of an answer's body alone, for the agent to read.
func (h *shopHold) bodyFile(ctx context.Context, a *shopAnswer) (string, error) {
	path := filepath.Join(h.dir, strconv.Itoa(a.N)+".body")
	if held, err := os.ReadFile(path); err == nil && bytes.Equal(held, a.body) {
		return path, nil
	}
	return path, writeShopFile(ctx, path, a.body)
}

func (h *shopHold) goFile(check string) string { return filepath.Join(h.dir, "go-"+check) }

// goGiven is whether the folder holds the go for a check's order.
func (h *shopHold) goGiven(check string) bool {
	mark, err := os.ReadFile(h.goFile(check))
	return err == nil && len(mark) > 0
}

// markShopGo records, in the folder tied to the deal, that `deal settle
// --sent` gave the go on check: `deal shop order` needs it, since a send alone
// also stands after a run that only completed an earlier send's check record.
// The send stands whatever happens here, so a mark that is not there afterwards
// is a warning; the order reads it the same way (goGiven), so the warning is
// given exactly when the order will be refused. A deal with no folder says nothing: a folder of another deal that
// cannot be read is not this payment's matter.
func (s *dealSession) markShopGo(ctx context.Context, dealID, check string, warn io.Writer) {
	h, _ := s.shopHoldOfDeal(dealID)
	if h == nil {
		return
	}
	if _ = writeShopFile(ctx, h.goFile(check), []byte(cli.Clock().UTC().Format(time.RFC3339)+"\n")); !h.goGiven(check) {
		fmt.Fprintln(warn, "warning: the payment is recorded as sent and counts as in flight, but the shop's holding folder could not take the go for its order: deal shop order will refuse it. Tell the person")
	}
}

// cleanShopHolds deletes the folders whose time is over and says what it did.
// One whose payment is open, or whose deal cannot be read, always stays: its
// order file is what keeps a second order from going out.
func (s *dealSession) cleanShopHolds(ctx context.Context, say io.Writer) {
	root := s.shopRoot()
	// A folder still under its first name is what a stopped open left.
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		if id, ok := strings.CutPrefix(e.Name(), "."); ok && e.IsDir() && shopHoldPattern.MatchString(id) {
			if err := os.RemoveAll(filepath.Join(root, e.Name())); err != nil {
				fmt.Fprintln(say, "warning: a folder a stopped deal shop open left could not be deleted: "+filepath.Join(root, e.Name()))
			}
		}
	}
	ids, err := s.shopHolds()
	if err != nil {
		fmt.Fprintln(say, "warning: the shop holding folders could not be listed for clean-up")
	}
	for _, id := range ids {
		h, err := s.shopHoldOf(id)
		if err != nil {
			fmt.Fprintln(say, "warning:", err)
			continue
		}
		over, closed, settled, unsealed, err := s.shopHoldOver(ctx, h)
		if err != nil {
			fmt.Fprintln(say, "warning: the holding folder "+id+" is kept: the payments of its deal "+h.Deal+" could not be read")
			continue
		}
		if settled && h.SettledAt.IsZero() {
			h.SettledAt, h.Cookies, h.Nonce = cli.Clock().UTC(), nil, ""
			if err := h.save(ctx); err != nil {
				fmt.Fprintln(say, "warning: the session of the holding folder "+id+", whose payment settled, could not be deleted:", err)
			}
		}
		if !over && !closed {
			continue
		}
		if !h.browserGone() {
			fmt.Fprintln(say, "warning: the holding folder "+id+" is kept, since its browser still runs and has the shop's session: close that browser")
			continue
		}
		if !over {
			if err := os.RemoveAll(h.profile()); err != nil {
				fmt.Fprintln(say, "warning: the browser's profile of the holding folder "+id+" could not be deleted: remove "+h.profile())
			}
			continue
		}
		if len(unsealed) > 0 {
			fmt.Fprintf(say, "warning: the holding folder %s of deal %s is deleted, as its time is over, and these answers of it were never sealed in the deal: %s\n", id, h.Deal, strings.Trim(fmt.Sprint(unsealed), "[]"))
		}
		if err := os.RemoveAll(h.dir); err != nil {
			fmt.Fprintln(say, "warning: the holding folder "+id+" could not be deleted: remove "+h.dir)
		}
	}
}

// shopHoldOver is whether a folder's time is over, whether its deal's payments
// are closed and one of them settled, and its answers no step of the deal holds.
func (s *dealSession) shopHoldOver(ctx context.Context, h *shopHold) (over, closed, settled bool, unsealed []int, err error) {
	now := cli.Clock()
	if h.Deal == "" {
		return now.Sub(h.CreatedAt) > shopHoldUntied, false, false, nil, nil
	}
	ds, err := s.root().storeOfDeal(ctx, h.Deal)
	if err != nil {
		return false, false, false, nil, err
	}
	events, err := ds.v1Events(ctx, h.Deal)
	if err != nil {
		return false, false, false, nil, err
	}
	if len(events) == 0 {
		return false, false, false, nil, shopFailed("the deal is not here")
	}
	open, closed, settled, err := ds.shopPayments(ctx, h.Deal, events)
	if err != nil || open {
		return false, false, false, nil, err
	}
	kept, damaged, err := h.answers()
	if err != nil {
		return false, false, false, nil, err
	}
	dropped, err := h.dropped()
	if err != nil {
		return false, false, false, nil, err
	}
	last := h.CreatedAt
	unsealed = damaged
	for _, d := range dropped {
		if d.ReceivedAt.After(last) {
			last = d.ReceivedAt
		}
		if !d.sealed(events) {
			unsealed = append(unsealed, d.N)
		}
	}
	for _, a := range kept {
		if a.ReceivedAt.After(last) {
			last = a.ReceivedAt
		}
		if !shopSealed(events, a) {
			unsealed = append(unsealed, a.N)
		}
	}
	over = now.Sub(last) > shopHoldTied
	if settled {
		over = !h.SettledAt.IsZero() && now.Sub(h.SettledAt) > shopHoldSettled
	}
	return over, closed, settled, unsealed, nil
}

// shopPayments is whether one of the deal's sends is open, a refund's too, and
// whether one was closed at all and whether a payment settled.
func (s *dealSession) shopPayments(ctx context.Context, dealID string, events []sealedEvent) (open, closed, settled bool, err error) {
	st, err := s.dealStore(ctx)
	if err != nil {
		return false, false, false, err
	}
	for _, se := range events {
		if se.Event.Snapshot == nil {
			continue
		}
		send, err := st.SendOf(ctx, dealID, se.Digest)
		if err != nil {
			return false, false, false, err
		}
		if send == nil {
			continue
		}
		if send.Leg == "" {
			return true, closed, settled, nil
		}
		closed = true
		settled = settled || send.Reverses == "" && slices.ContainsFunc(events, func(e sealedEvent) bool {
			return e.Event.N == send.N && e.Event.Act != nil && !failedAct(e.Event)
		})
	}
	return false, closed, settled, nil
}

// shopOrigin is a shop's origin in normal form: https, or http at a test shop.
func shopOrigin(raw string) (origin string, err error) {
	if origin, err = xdealv1.NormalOrigin(raw); err != nil {
		// The address itself may hold a key, so it is not repeated.
		return "", cli.InputError("--origin" + strings.TrimPrefix(err.Error(), raw))
	}
	if strings.HasPrefix(origin, "http://") && !isTestShop(origin) {
		return "", cli.InputError(origin + " is not https: this tool reads a shop over https only")
	}
	return origin, nil
}

func shopHost(origin string) string {
	_, host, _ := strings.Cut(origin, "://")
	return host
}

// isTestShop is whether a shop's host is a name reserved for this machine (RFC
// 6761): localhost, or one ending in .localhost.
func isTestShop(origin string) bool {
	host := shopHost(origin)
	return host == "localhost" || strings.HasSuffix(host, ".localhost")
}

func (h *shopHold) test() bool { return isTestShop(h.Origin) }

// shopDial connects to a shop: a test shop on this machine whatever its name
// resolves to, any other at a public address only, checked at the dial.
func shopDial(ctx context.Context, origin, network, addr string) (net.Conn, error) {
	if isTestShop(origin) {
		_, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp4", net.JoinHostPort("127.0.0.1", port))
	}
	return (&net.Dialer{Timeout: 5 * time.Second, Control: publicAddressOnly}).DialContext(ctx, network, addr)
}

// shopProxySaid is what the person is told where a proxy may be in the way.
const shopProxySaid = "This computer's settings send web traffic through a proxy, and this command can't use one. " +
	"If this computer has no direct way to the web, use one that has, or ask whoever runs this network to let this command reach the shop directly"

// unreachedBesideProxy is whether a shop was never connected to on a computer
// whose settings name a proxy for its address. Shops are read without the
// proxy: what it would connect to can't be held to public addresses from here,
// nor can it be told whether it opened the encrypted connection
// (actionstate#4593). An address refused here is no matter of a proxy.
func unreachedBesideProxy(shop *url.URL, err error) bool {
	var failed *net.OpError
	if !errors.As(err, &failed) || failed.Op != "dial" || errors.Is(err, errNotPublicAddress) {
		return false
	}
	proxy, err := httpproxy.FromEnvironment().ProxyFunc()(shop)
	return err == nil && proxy != nil
}

// readAddress is an address of this shop in the form it is asked for and
// compared in: its query is sent as it was given.
func (h *shopHold) readAddress(path string) (string, error) {
	base, err := url.Parse(h.Origin + "/")
	if err != nil {
		return "", err
	}
	u, err := base.Parse(path)
	if err != nil || path == "" {
		return "", cli.InputError("give one address of the shop, such as /product/mug/")
	}
	u.Scheme, u.Host = strings.ToLower(u.Scheme), strings.ToLower(u.Host)
	u.Host = strings.TrimSuffix(u.Host, map[string]string{"https": ":443", "http": ":80"}[u.Scheme])
	if u.User != nil || u.Scheme != base.Scheme || u.Host != base.Host {
		return "", cli.InputError("this folder is for one shop, " + h.Origin + ": open another folder for another shop (deal shop open)")
	}
	if u.Path == "" {
		u.Path = "/"
	}
	u.Fragment, u.RawFragment = "", ""
	return u.String(), nil
}

// ask reads one address of the folder's shop, or, with a body, sends a POST to
// a test shop's cart or checkout, and nowhere else, whoever asks.
func (h *shopHold) ask(ctx context.Context, kind, address string, body any, n int) (*shopAnswer, error) {
	if body != nil && (!h.test() || address != h.Origin+wooAddItem && address != h.Origin+wooCheckout) {
		return nil, shopFailed("this tool changes nothing at %s: nothing was sent", h.Origin)
	}
	if body != nil {
		if err := h.readOnly(noOrder); err != nil {
			return nil, err
		}
	}
	c := &ucpCall{method: http.MethodGet, address: address, header: map[string]string{}, session: h.test() && h.SettledAt.IsZero(), body: body}
	c.shown, _, _ = strings.Cut(address, "?")
	if body != nil {
		c.method, c.header["Nonce"] = http.MethodPost, h.Nonce
	}
	return h.send(ctx, kind, c, n)
}

// read asks for one page, found where found says. It carries no cookie and no
// nonce of the held cart and takes none, so whatever the address does, it does
// not do it to that cart (actionstate#4565). An empty answer that sends the
// reader on in this shop is returned and not kept: its number is 0. first is
// whether the run asked the shop nothing before it.
func (h *shopHold) read(ctx context.Context, address, found string, first bool) (*shopAnswer, error) {
	c := &ucpCall{method: http.MethodGet, address: address, found: found, follows: true, first: first}
	c.shown, _, _ = strings.Cut(address, "?")
	return h.send(ctx, shopTypePage, c, 0)
}

// shopNotFound is an empty answer that nothing is at the address.
type shopNotFound struct{ error }

func (e shopNotFound) Unwrap() error { return e.error }

// shopBusy is whether a status says that the shop can't answer now: it is no
// word on what the shop has.
func shopBusy(status int) bool { return status == http.StatusTooManyRequests || status/100 == 5 }

// send sends one request and keeps the answer exactly as received under number
// n (0: the next one). The errors name the call by its shown name only: no
// query, cookie, key or checkout's id.
func (h *shopHold) send(ctx context.Context, kind string, c *ucpCall, n int) (*shopAnswer, error) {
	if n == 0 {
		var err error
		if n, err = h.nextNumber(); err != nil {
			return nil, err
		}
	}
	payload := io.Reader(http.NoBody)
	if c.body != nil {
		raw, err := json.Marshal(c.body)
		if err != nil {
			return nil, err
		}
		payload = bytes.NewReader(raw)
	}
	shown, asked, page := c.shown, c.shown, ""
	if c.found != "" {
		page = c.address
	}
	switch c.found {
	case shopFoundOn, shopFoundAskedOn:
		shown = h.Origin
		asked = shown + ", where the shop sent the reader on"
	case shopFoundAsked, shopFoundSaid:
		shown = h.Origin
		asked = shown + ", at the address asked about"
	case shopFoundStatus:
		if u, err := url.Parse(c.address); err == nil {
			shown = u.Scheme + "://" + u.Host
		}
		asked = shown + ", at the order's status page"
	}
	failed := func(why string) error {
		return shopFailed("%s %s: %s. Nothing of it was kept", c.method, asked, why)
	}
	req, err := http.NewRequestWithContext(ctx, c.method, c.address, payload)
	if err != nil {
		return nil, failed("the address cannot be asked")
	}
	p := currentProducer()
	req.Header.Set("User-Agent", p.Name+"/"+p.Version)
	req.Header.Set("Accept-Encoding", "identity")
	if c.body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for name, v := range c.header {
		req.Header.Set(name, v)
	}
	if c.session {
		for _, name := range slices.Sorted(maps.Keys(h.Cookies)) {
			req.AddCookie(&http.Cookie{Name: name, Value: h.Cookies[name]})
		}
	}
	seams := shopSeamsOf(ctx)
	client := &http.Client{Timeout: shopTimeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{DisableCompression: true, DisableKeepAlives: true, TLSHandshakeTimeout: 10 * time.Second, TLSClientConfig: seams.tls,
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				return seams.connect(ctx, h.Origin, network, addr)
			}}}
	resp, err := client.Do(req)
	if err != nil {
		if c.first && n == 1 && !h.test() && unreachedBesideProxy(req.URL, err) {
			return nil, failed("no answer came from the shop. " + shopProxySaid)
		}
		return nil, failed("no answer came from the shop")
	}
	defer func() { _ = resp.Body.Close() }()
	got, err := io.ReadAll(io.LimitReader(resp.Body, maxWrappedObject+1))
	seams.stop("answer received")
	location, next := "", ""
	if u, lerr := resp.Location(); lerr == nil {
		if c.follows {
			if next, _ = h.readAddress(u.String()); c.found == shopFoundStatus {
				next = u.String() // checked by orderPageOf before it is asked
			}
			u.Path, u.RawPath = "", ""
		}
		if u.Host != "" && (u.Scheme == "https" || u.Scheme == "http") { // another shop's address in no usual form is not shown
			location = (&url.URL{Scheme: u.Scheme, Host: u.Host, Path: u.Path, RawPath: u.RawPath}).String()
		}
	}
	switch {
	case err != nil:
		return nil, failed("the shop's answer broke off")
	case len(got) > maxWrappedObject:
		return nil, failed("the shop's answer is over 4 MiB")
	case !slices.Contains([]string{"", "identity"}, strings.ToLower(resp.Header.Get("Content-Encoding"))):
		return nil, failed("the shop's answer is compressed, which this tool did not ask for")
	}
	if c.session {
		if err := h.keepSession(ctx, resp); err != nil {
			return nil, err
		}
	}
	if h.probe {
		if shopBusy(resp.StatusCode) {
			return nil, failed(fmt.Sprintf("the shop could not answer (HTTP %d)", resp.StatusCode))
		}
		if _, other, err := readUCPProfile(h.Origin, got, false); err != nil || other != "" || resp.StatusCode != 200 || kind != shopTypePage {
			return &shopAnswer{Status: resp.StatusCode, body: got}, nil
		}
	}
	// Where the status page sends the reader on is private, and so is a page
	// that names it.
	if (len(got) == 0 || c.found == shopFoundStatus) && next != "" && resp.StatusCode/100 == 3 {
		return &shopAnswer{next: next}, nil
	}
	if len(got) == 0 {
		why := fmt.Sprintf("the shop's answer is empty (HTTP %d)", resp.StatusCode)
		switch location { // the shop's own words may repeat a session value
		case "":
		case h.Origin + "/cart/":
			why += " and sends the reader on to its cart"
		default:
			why += " and sends the reader on to another address"
			if c.follows {
				why += ", at " + location
			}
		}
		if resp.StatusCode == http.StatusNotFound {
			return nil, shopNotFound{failed(why)}
		}
		return nil, failed(why)
	}
	a := &shopAnswer{N: n, Own: true, Type: kind, Method: c.method, Address: shown, Status: resp.StatusCode, ContentType: resp.Header.Get("Content-Type"),
		ReceivedAt: cli.Clock().UTC().Truncate(time.Second), Length: len(got), SHA256: digestBytesHex(got), body: got, location: location,
		Page: page, Found: c.found, retryAfter: resp.Header.Get("Retry-After")}
	if resp.StatusCode/100 == 3 {
		a.next = next
	}
	if c.signs {
		a.Head = signedHead(resp)
	}
	if h.look != nil {
		if drop, err := h.look(a); err != nil {
			return a, err // an answer came: this failure is the device's
		} else if drop {
			return a, h.drop(ctx, a)
		}
	}
	return a, h.keep(ctx, a)
}

// keepSession keeps the newest cookies and nonce a test shop gave.
func (h *shopHold) keepSession(ctx context.Context, resp *http.Response) error {
	if nonce := resp.Header.Get("Nonce"); nonce != "" {
		h.Nonce = nonce
	}
	if h.Cookies == nil {
		h.Cookies = map[string]string{}
	}
	for _, c := range resp.Cookies() {
		if c.MaxAge < 0 || !c.Expires.IsZero() && c.Expires.Before(time.Now()) {
			delete(h.Cookies, c.Name)
		} else {
			h.Cookies[c.Name] = c.Value
		}
	}
	return h.save(ctx)
}
