// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// linkShop is a test shop with address names of its own. It changes the cart of
// whoever brings that cart's cookie to a page, and gives every reader of a page
// another session (actionstate#4565).
type linkShop struct {
	*testShop
	pages map[string]string // what stands at a path with its query
	moved map[string]string // where a path with its query sends the reader on
	text  string            // the body of a redirect
	types map[string]string // the type of a page that is not HTML
}

func (w *linkShop) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	at := r.URL.RequestURI()
	page, ok := w.pages[at]
	to, moves := w.moved[at]
	if !ok && !moves {
		w.testShop.ServeHTTP(rw, r)
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.requests = append(w.requests, r.Method+" "+at)
	if r.Header.Get("Cookie") != "" || r.Header.Get("Nonce") != "" {
		w.quantity++
	}
	http.SetCookie(rw, &http.Cookie{Name: shopCookie, Value: "another-session"})
	rw.Header().Set("Nonce", "another-nonce")
	if moves {
		rw.Header().Set("Location", to)
		rw.WriteHeader(http.StatusFound)
		_, _ = rw.Write([]byte(w.text))
		return
	}
	rw.Header().Set("Content-Type", cli.FirstNonEmpty(w.types[at], "text/html; charset=UTF-8"))
	w.say(rw, 200, "<!DOCTYPE html><html><body>"+page+"</body></html>")
}

const (
	itemPage   = "/see?article=42"
	refundPage = "/info/view?doc=refunds"
	cancelLink = "/account/close/key-7f3a91?go=1"
)

func newLinkShop(t *testing.T) *linkShop {
	t.Helper()
	w := &linkShop{testShop: newTestShop(t), moved: map[string]string{}, pages: map[string]string{
		"/":              `<a href="see?article=42">Lamp</a>`,
		itemPage:         `<base href="/info/"><a href="view?doc=refunds">Refunds</a> <a href="/basket/put/12">Add</a> <a href="/see?article=42&amp;put=1">Buy</a>`,
		refundPage:       "Money back within 14 days.",
		"/basket/put/12": "In your cart.", "/see?article=42&put=1": "In your cart.",
	}}
	srv := httptest.NewServer(w)
	t.Cleanup(srv.Close)
	setShopServer(t, srv)
	newV1Side(t)
	return w
}

func fetchAt(t *testing.T, hold, address string) map[string]any {
	t.Helper()
	return dealRun(t, "shop", "fetch", "--hold", hold, address)
}

// refusedAt is the refusal of an address, which reaches no shop and repeats
// nothing of the address.
func (w *linkShop) refusedAt(t *testing.T, hold, address string) string {
	t.Helper()
	before := len(w.requests)
	out, err := invoke(t, "", "--profile", "deal", "deal", "shop", "fetch", "--hold", hold, address)
	require.Error(t, err, address)
	assert.Empty(t, w.since(before), address)
	said := out + cli.SafeError(err)
	assert.Contains(t, said, "nothing was sent to the shop")
	if u, perr := url.Parse(address); perr == nil && len(u.RequestURI()) > 2 {
		assert.NotContains(t, said, u.RequestURI())
	}
	return said
}

func personSays(t *testing.T, dealID, words string) {
	t.Helper()
	dealRun(t, "note", "--deal", dealID, "--kind", "message", "--input", writeJSON(t, fmt.Sprintf(`{"from":"user","text":%q}`, words)))
}

// file keeps a seller's mail in the deal.
func fileMail(t *testing.T, dealID, body string) {
	t.Helper()
	stubDNS(t, nil)
	path := filepath.Join(t.TempDir(), "mail.eml")
	require.NoError(t, os.WriteFile(path, []byte("From: Kettle Shop <orders@store-a.localhost>\r\nTo: pat@buyer.example\r\nSubject: Your order\r\nMIME-Version: 1.0\r\n"+body), 0o600))
	dealRun(t, "note", "--deal", dealID, "--kind", "evidence", "--email", path)
}

const plainMail = "Content-Type: text/plain; charset=utf-8\r\n\r\n"

func shopAbouts(t *testing.T, dealID string) (abouts []string) {
	t.Helper()
	withSession(t, func(s *dealSession) {
		events, err := s.v1Events(t.Context(), dealID)
		require.NoError(t, err)
		for _, se := range events {
			if e := se.Event.Evidence; e != nil && shopAbout.MatchString(e.About) {
				abouts = append(abouts, e.About+", "+e.Detail)
			}
		}
	})
	return abouts
}

func addressDigest(path string) string { return ", sha256:" + digestBytesHex([]byte(storeA+path)) }

// The whole purchase at a shop with address names of its own stays in the
// tool, from the shop's front page and from the link the person gave, and no
// read changes the held cart.
func TestAPurchaseByTheShopsOwnAddresses(t *testing.T) {
	for name, c := range map[string]struct {
		said, start, found string
	}{
		"from the front page":       {"buy the lamp", "/", "address of the shop's front page"},
		"from the person's link":    {"Please order this: " + storeA + itemPage + ".", itemPage, "address given by the person"},
		"from a link nobody named":  {"buy the lamp", itemPage, "address not in the person's words"},
		"from another of its pages": {"buy the lamp like " + storeA + "/see?article=43", itemPage, "address not in the person's words"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newLinkShop(t)
			hold := shopOpened(t, storeA)
			fetchAt(t, hold, c.start)
			if c.start != itemPage {
				fetchAt(t, hold, itemPage)
			}
			fetchAt(t, hold, refundPage)
			dealRun(t, "shop", "cart", "--hold", hold, "--add", "12")
			session := heldSession(t, hold)
			for _, acting := range []string{"/basket/put/12", "/see?article=42&put=1"} {
				fetchAt(t, hold, acting)
			}
			sealed := 6
			if c.start != itemPage {
				sealed++
			}
			dealID := shopAgreeSaying(t, c.said, v1OfferInput, hold, storeA, shopTerms, sealed)
			fetchAt(t, hold, refundPage)
			assert.Equal(t, session, heldSession(t, hold), "a page's cookie and nonce are not taken")
			assert.Equal(t, 1, w.quantity, "no read brought the cart's cookie")

			check := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, shopPay))
			require.Equal(t, "pass", check["verdict"], "%v", check)
			abouts := shopAbouts(t, dealID)
			assert.Contains(t, abouts[0], ", read without the cart's cookies, "+c.found+addressDigest(c.start))
			assert.Contains(t, abouts[len(abouts)-1], "address found on a page of this shop, answer ")
			assert.Contains(t, abouts[len(abouts)-1], addressDigest(refundPage)+", answer ")
			const told = "I opened 1 page of this shop. Its address came neither from the shop's pages nor from you. Ask me which page and why before you say yes."
			assert.Equal(t, strings.Contains(c.found, "not in"), strings.Contains(textOfAny(t, check), told), "%v", check)

			id := check["check_id"].(string)
			assert.Equal(t, "same", dealRun(t, "shop", "cart", "--hold", hold, "--check", id)["result"])
			dealRun(t, shopSentArgs(dealID, id)...)
			assert.Equal(t, shopPlaced, ordered(t, hold, id)["result"])
			assert.Equal(t, 1, w.count("POST "+wooCheckout))
			_, bodies := shopJournal(t, dealID)
			copied := filepath.Join(t.TempDir(), "copy.json")
			dealRun(t, "report", "--deal", dealID, "--share", "counterparty", "--to", "the shop", "--bundle", copied)
			for _, query := range []string{"article=", "doc=refunds", "put=1"} {
				assert.NotContains(t, bodies, query)
				assert.NotContains(t, decodedDeep(string(mustRead(t, copied))), query)
			}
		})
	}
}

// decodedDeep is data with what its base64 runs hold, at any depth.
func decodedDeep(data string) string {
	out := data
	for _, run := range refundEncodedRun.FindAllString(data, -1) {
		for _, enc := range []*base64.Encoding{base64.RawURLEncoding, base64.RawStdEncoding} {
			if raw, err := enc.DecodeString(strings.TrimRight(run, "=")); err == nil {
				out += "\n" + decodedDeep(string(raw))
				break
			}
		}
	}
	return out
}

func textOfAny(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	require.NoError(t, err)
	return string(raw)
}

func heldSession(t *testing.T, hold string) (held string) {
	t.Helper()
	withSession(t, func(s *dealSession) {
		h, err := s.shopHoldOf(hold)
		require.NoError(t, err)
		require.NotEmpty(t, h.Nonce)
		held = fmt.Sprint(h.Cookies, h.Nonce)
	})
	return held
}

// linkDeal is a deal at the link shop whose folder is tied, with its front page
// read.
func linkDeal(t *testing.T) (w *linkShop, hold, dealID string) {
	t.Helper()
	w = newLinkShop(t)
	hold = shopOpened(t, storeA)
	fetchAt(t, hold, "/")
	return w, hold, shopAgreeAt(t, hold, storeA, shopTerms, 1)
}

// Once there is a deal, an address is read when it is a link of a page read
// here or stands in the person's words, whole, and otherwise asked about.
func TestAnAddressIsReadByWhereItCameFrom(t *testing.T) {
	w, hold, dealID := linkDeal(t)
	w.pages["/data"] = `<a href="//store-a.localhost/a/1"></a><a href="https://elsewhere.example/a/2"></a><area href=" /a/3 "><!-- <a href="/a/4"> -->
<script type="application/ld+json">{"at":["` + storeA + `/a/5"],"id":"/a/6","` + storeA + `/a/10":[{"` + storeA + `/a/11":1},"x"]}</script><script>var x="` + storeA + `/a/7"</script>
<form action="/a/8"></form><noscript><a href="/a/9">x</a></noscript>`
	for _, n := range []string{"1", "3", "5", "9"} {
		w.pages["/a/"+n] = "ok"
	}
	said := w.refusedAt(t, hold, "/data")
	assert.Contains(t, said, "Ask the person")
	assert.Contains(t, said, "Never read the shop's page in another way")
	personSays(t, dealID, "yes, read it")
	w.refusedAt(t, hold, "/data")
	personSays(t, dealID, "look at (HTTP://Store-A.localhost/data)! And "+storeA+"/view_")
	w.refusedAt(t, hold, "/view")
	fetchAt(t, hold, "/data")
	for _, n := range []string{"1", "3", "5", "9"} {
		fetchAt(t, hold, "/a/"+n)
	}
	for _, path := range []string{"/a/2", "/a/4", "/a/6", "/a/10", "/a/11", "/a/7", "/a/8", "/data?x=1", "/a/1?x=1", "/see", "/see?article=43", "/see?article=42&x=1", "/a/1/"} {
		w.refusedAt(t, hold, path)
	}
	// What a cart sends is no page: its links give nothing.
	w.name = "lamp"
	w.second = `,{"id":13,"permalink":"` + storeA + `/a/20"}`
	dealRun(t, "shop", "cart", "--hold", hold, "--add", "12")
	w.refusedAt(t, hold, "/a/20")
	fetchAt(t, hold, "/wp-json/wc/store/v1/products?search=lamp")
}

// Where the shop sends the reader on in the shop, the tool goes to the exact
// address, a few times at most, and prints nothing of it.
func TestAReadFollowsTheShopWithinTheShop(t *testing.T) {
	for _, text := range []string{"", "moved"} {
		t.Run("body "+text, func(t *testing.T) {
			w, hold, dealID := linkDeal(t)
			w.text = text
			w.pages["/"] += `<a href="/old/1">1</a><a href="/old/2">2</a><a href="/loop">3</a><a href="/away">4</a><a href="/gone">5</a><a href="/named">6</a><a href="/mail">7</a><a href="/view/` + shopSecret + `?n=1">8</a>`
			fetchAt(t, hold, "/")
			w.moved["/old/1"], w.moved["/old/2"] = "/hop", "/view/"+shopSecret+"?n=2"
			w.moved["/hop"] = "/view/" + shopSecret + "?n=1"
			w.pages["/view/"+shopSecret+"?n=1"], w.pages["/view/"+shopSecret+"?n=2"] = "first", "second"
			w.moved["/loop"], w.moved["/away"] = "/loop", "https://other.example/x/"+shopSecret
			var said string
			for path, want := range map[string]string{"/old/1": "first", "/old/2": "second"} {
				got := fetchAt(t, hold, path)
				body, err := os.ReadFile(got["file"].(string))
				require.NoError(t, err)
				assert.Contains(t, string(body), want)
				assert.Equal(t, text != "", got["kept_on_the_way"] != nil)
				said += textOfAny(t, got)
			}
			before := len(w.requests)
			out, err := invoke(t, "", "--profile", "deal", "deal", "shop", "fetch", "--hold", hold, "/loop")
			assert.Equal(t, text == "", err != nil)
			said += out + cli.SafeError(err)
			assert.Len(t, w.since(before), 1+shopFollows)
			out, err = invoke(t, "", "--profile", "deal", "deal", "shop", "fetch", "--hold", hold, "/away")
			said += out + cli.SafeError(err)
			assert.Contains(t, said, "https://other.example")
			abouts := shopAbouts(t, dealID)
			assert.Contains(t, strings.Join(abouts, "\n"), "GET "+storeA+", HTTP 200, received ")
			assert.Contains(t, strings.Join(abouts, "\n"), "address the shop sent the reader on to"+addressDigest("/view/"+shopSecret+"?n=1"))
			sealed := textOfAny(t, dealRun(t, "shop", "seal", "--hold", hold, "--deal", dealID))
			for _, shown := range []string{said, strings.Join(abouts, "\n"), sealed} {
				assert.NotContains(t, shown, shopSecret)
				assert.NotContains(t, shown, "n=1")
			}

			// Neither user information nor an address of no usual form is shown.
			for path, to := range map[string]string{"/named": "http://" + shopSecret + "@store-a.localhost/", "/mail": "mailto:" + shopSecret} {
				w.moved[path] = to
				before = len(w.requests)
				out, err = invoke(t, "", "--profile", "deal", "deal", "shop", "fetch", "--hold", hold, path)
				assert.Equal(t, text == "", err != nil)
				assert.NotContains(t, out+cli.SafeError(err), shopSecret)
				assert.Len(t, w.since(before), 1)
			}

			// One it is sent on to that stands in a filed mail asks first.
			fileMail(t, dealID, plainMail+"Close it: "+storeA+cancelLink+"\r\n")
			w.moved["/gone"] = cancelLink
			before = len(w.requests)
			_, err = invoke(t, "", "--profile", "deal", "deal", "shop", "fetch", "--hold", hold, "/gone")
			require.Error(t, err)
			assert.Equal(t, []string{"GET /gone"}, w.since(before))
			assert.Contains(t, cli.SafeError(err), "the shop sent the reader on, and nothing was sent to the address it named")
			assert.NotContains(t, cli.SafeError(err), "nothing was sent to the shop")
		})
	}
}

// An address that stands in a filed message is read only on the person's words
// after they were to be asked, unless a page of the shop links it.
func TestAnAddressInAFiledMailAsksFirst(t *testing.T) {
	link := storeA + cancelLink
	for name, mail := range map[string]string{
		"plain":            plainMail + "Close it: " + link + ".\r\n",
		"without a scheme": plainMail + "Close it: store-a.localhost" + cancelLink + "\r\n",
		"html":             "Content-Type: text/html\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n<a href=3D\"" + strings.Replace(strings.ReplaceAll(link, "=", "=3D"), "key", "k=\r\ney", 1) + "\">Close</a>\r\n",
		"html beside text": "Content-Type: multipart/alternative; boundary=b\r\n\r\n--b\r\nContent-Type: text/plain\r\n\r\nhello\r\n--b\r\nContent-Type: text/html\r\n\r\n<a href='" + link + "'>Close</a>\r\n--b--\r\n",
		"forwarded":        "Content-Type: message/rfc822\r\n\r\nFrom: a@b.example\r\nContent-Type: text/plain\r\n\r\n" + link + "\r\n",
		"spelled apart":    plainMail + "HTTPS://WWW.Store-A.localhost/account/close/key-7f3a91/?go=%31\r\n",
	} {
		t.Run(name, func(t *testing.T) {
			w, hold, dealID := linkDeal(t)
			w.pages[cancelLink] = "Closed."
			personSays(t, dealID, "they wrote me "+link)
			fileMail(t, dealID, mail)
			assert.Contains(t, w.refusedAt(t, hold, cancelLink), "stands in a message filed in deal "+dealID)
			w.refusedAt(t, hold, cancelLink)
			personSays(t, dealID, "yes")
			w.refusedAt(t, hold, cancelLink)
			personSays(t, dealID, "yes, read "+link)
			fetchAt(t, hold, cancelLink)
			abouts := shopAbouts(t, dealID)
			assert.Contains(t, abouts[len(abouts)-1], "GET "+storeA+", HTTP 200")
			assert.Contains(t, abouts[len(abouts)-1], "address the person gave when asked about it"+addressDigest(cancelLink))
			assert.NotContains(t, textOfAny(t, abouts), "key-7f3a91")
		})
	}

	w, hold, dealID := linkDeal(t)
	fileMail(t, dealID, plainMail+"Our refund page: "+storeA+refundPage+" and "+storeA+refundPage+"&order=77\r\n")
	w.pages[refundPage+"&order=77"] = "Closed."
	fetchAt(t, hold, itemPage)
	fetchAt(t, hold, refundPage)
	w.refusedAt(t, hold, refundPage+"&order=77")
}

// Before a deal, a link of an earlier order asks too; the front page of a
// seller an earlier deal names and what its pages link are read.
func TestTheSecondPurchaseAtAShop(t *testing.T) {
	w, _, first := linkDeal(t)
	w.pages[cancelLink] = "Closed."
	fileMail(t, first, plainMail+"Thank you! "+storeA+" Refunds: "+storeA+refundPage+" Close: "+storeA+cancelLink+" "+storeA+"/wp-json/wc/store/v1/products?search=lamp\r\n")
	hold := shopOpened(t, storeA)
	assert.Contains(t, w.refusedAt(t, hold, cancelLink), "It can be read once this purchase's deal is recorded")
	w.refusedAt(t, hold, "/wp-json/wc/store/v1/products?search=lamp")
	fetchAt(t, hold, "/")
	fetchAt(t, hold, itemPage)
	fetchAt(t, hold, refundPage)

	// A key can stand in the host's name: only a seller's own site, exactly as
	// an earlier deal names it, is excepted.
	const keyed = "http://close-7f3a91.store-a.localhost"
	fileMail(t, first, plainMail+keyed+"\r\n")
	w.refusedAt(t, shopOpened(t, keyed), "/")
}

// What decides is held to the sealed records: with a step altered or a mail's
// step deleted, no such address is read.
func TestAnAlteredDealReadsNoAddressOfItsOwn(t *testing.T) {
	t.Run("altered words", func(t *testing.T) {
		w, hold, dealID := linkDeal(t)
		personSays(t, dealID, "look at the green one")
		execStore(t, `UPDATE deal_v1_events SET local=replace(local,'the green one',?) WHERE deal_id=?`, storeA+itemPage+"&x=1", dealID)
		before := len(w.requests)
		require.Error(t, dealRunErr(t, "shop", "fetch", "--hold", hold, itemPage+"&x=1"))
		assert.Empty(t, w.since(before))
	})
	t.Run("altered source", func(t *testing.T) {
		newLinkShop(t)
		hold := shopOpened(t, storeA)
		fetchAt(t, hold, itemPage)
		dealID := shopAgreeAt(t, hold, storeA, shopTerms, 1)
		execStore(t, `UPDATE deal_v1_events SET local=replace(local,?,?) WHERE deal_id=?`, shopNotInWords, shopFoundWords, dealID)
		_, err := invoke(t, "", "--profile", "deal", "deal", "check", "--deal", dealID, "--input", writeJSON(t, shopPay))
		require.ErrorContains(t, err, "no longer match what was sealed")
	})
	for name, c := range map[string]struct {
		alter   func(*shopAnswer)
		address string
	}{
		"altered page address": {func(a *shopAnswer) { a.Page = storeA + "/account/" }, "/account/see?article=42"},
		"called a cart":        {func(a *shopAnswer) { a.Type = shopTypeCart }, itemPage},
		"altered type":         {func(a *shopAnswer) { a.ContentType = "text/html" }, "/hidden"},
		"source taken off":     {func(a *shopAnswer) { a.Found, a.Page, a.Own = "", "", false }, itemPage},
	} {
		t.Run(name, func(t *testing.T) {
			w := newLinkShop(t)
			w.types = map[string]string{"/plain": "text/plain"}
			w.pages["/plain"] = `<a href="/hidden">x</a>`
			w.pages["/"] += `<a href="/plain">y</a>`
			hold := shopOpened(t, storeA)
			fetchAt(t, hold, "/")
			fetchAt(t, hold, "/plain")
			dealID := shopAgreeAt(t, hold, storeA, shopTerms, 2)
			w.refusedAt(t, hold, "/hidden")
			withSession(t, func(s *dealSession) {
				h, err := s.shopHoldOf(hold)
				require.NoError(t, err)
				for n := 1; n <= 2; n++ {
					a, err := h.readAnswer(n)
					require.NoError(t, err)
					c.alter(a)
					require.NoError(t, h.keep(testContext(t), a))
				}
			})
			w.refusedAt(t, hold, c.address)
			assert.Len(t, shopAbouts(t, dealID), 2, "an altered page is not sealed as another")
		})
	}
	t.Run("a mail's step with a message added", func(t *testing.T) {
		mailed := dealEvent{Kind: "evidence", Message: &dealMessage{From: "counterparty", Text: "hello"},
			Evidence: &dealEvidence{Email: &merchantEmail{Raw: []byte(plainMail + storeA + cancelLink)}}}
		assert.True(t, paperHolds(mailed, storeA+cancelLink))
		held := func(kind, detail string) dealEvent {
			return dealEvent{Kind: "evidence", Evidence: &dealEvidence{Detail: detail, About: "answer 1: GET " + storeA + "/, HTTP 200, received 2026-12-31T09:00:00Z",
				Wrapped: &dealWrapped{Type: kind, Object: []byte(storeA + cancelLink)}}}
		}
		assert.True(t, paperHolds(held("shop.invoice", shopKeptBy+"answer 1"), storeA+cancelLink))
		assert.True(t, paperHolds(held(shopTypeCart, ""), storeA+cancelLink), "an object an earlier version let in by hand")
		assert.False(t, paperHolds(held(shopTypeCart, shopKeptBy+"answer 1"), storeA+cancelLink))
		for _, detail := range []string{shopKeptBy + "supplied by merchant", shopKeptBy + "answer 1 of the merchant", shopReadHow + "by hand",
			shopReadHow + "address supplied by merchant, sha256:" + strings.Repeat("ab", 32) + ", answer 1 as text/html"} {
			for _, kind := range shopTypes {
				assert.True(t, paperHolds(held(kind, detail), storeA+cancelLink), "%s: %s", kind, detail)
			}
		}
		for _, found := range []string{shopFoundFront, shopFoundList, shopFoundLink + "12", shopFoundOn, shopFoundWords, shopFoundAsked, shopNotInWords} {
			for _, media := range []string{"text/html; charset=UTF-8", ""} {
				page := &shopAnswer{N: 3, Own: true, Page: storeA + "/", Found: found, ContentType: media}
				assert.False(t, paperHolds(held(shopTypePage, page.source()), storeA+cancelLink), page.source())
			}
		}
	})
	t.Run("words in another step", func(t *testing.T) {
		h := &shopHold{shopState: shopState{Origin: storeA}}
		said := dealEvent{Kind: "intent", Intent: &dealIntent{Verbatim: storeA + itemPage}}
		assert.True(t, h.inWords([]sealedEvent{{Event: said}}, storeA+itemPage))
		said.Kind = "admission"
		assert.False(t, h.inWords([]sealedEvent{{Event: said}}, storeA+itemPage))
	})
	t.Run("a seller's message deleted", func(t *testing.T) {
		w, _, dealID := linkDeal(t)
		dealRun(t, "note", "--deal", dealID, "--kind", "message", "--input", writeJSON(t, `{"from":"counterparty","text":"close it: `+storeA+cancelLink+`"}`))
		execStore(t, `DELETE FROM deal_v1_events WHERE deal_id=? AND n=(SELECT MAX(n) FROM deal_v1_events WHERE deal_id=?)`, dealID, dealID)
		assert.Contains(t, w.refusedAt(t, shopOpened(t, storeA), cancelLink), "can't all be read")
	})
	t.Run("the mail's step deleted", func(t *testing.T) {
		w, hold, dealID := linkDeal(t)
		fileMail(t, dealID, plainMail+storeA+cancelLink+"\r\n")
		execStore(t, `DELETE FROM deal_v1_events WHERE deal_id=? AND n=(SELECT MAX(n) FROM deal_v1_events WHERE deal_id=?)`, dealID, dealID)
		personSays(t, dealID, "read "+storeA+cancelLink)
		assert.Contains(t, w.refusedAt(t, hold, cancelLink), "can't all be read")
		personSays(t, dealID, "yes, read "+storeA+cancelLink)
		w.pages[cancelLink] = "Closed."
		fetchAt(t, hold, cancelLink)
	})
}

// A run that stops while it seals a page read before the deal is finished by
// the next with the same words, and a page kept before its source was recorded
// is sealed as it was.
func TestTheSourceIsSettledOnce(t *testing.T) {
	newLinkShop(t)
	hold := shopOpened(t, storeA)
	fetchAt(t, hold, itemPage)
	fetchAt(t, hold, "/")
	fetchAt(t, hold, "/shipping")
	old := ""
	withSession(t, func(s *dealSession) {
		h, err := s.shopHoldOf(hold)
		require.NoError(t, err)
		a, err := h.readAnswer(2)
		require.NoError(t, err)
		a.Found, a.Page, a.Own = "", "", false
		require.NoError(t, h.keep(testContext(t), a))
		old = a.about()
	})
	assert.NotContains(t, old, "cookies")
	offered := shopAgreeAt(t, hold, storeA, shopTerms, 0)
	stopAt(t, "answer sealed", 1, func() {
		_, _ = invoke(t, "", "--profile", "deal", "deal", "shop", "seal", "--hold", hold, "--deal", offered)
	})
	personSays(t, offered, "it was "+storeA+itemPage+" and "+storeA+"/shipping")
	dealRun(t, "shop", "seal", "--hold", hold, "--deal", offered)
	abouts := shopAbouts(t, offered)
	require.Len(t, abouts, 3)
	assert.Contains(t, abouts[0], "address not in the person's words")
	assert.Equal(t, old+", ", abouts[1])
	assert.Contains(t, abouts[2], shopNotInWords, "said after the folder was tied")
	require.Error(t, dealRunErr(t, "note", "--deal", offered, "--kind", "evidence", "--input", writeJSON(t, fmt.Sprintf(`{"about":"a page","source":"shop","detail":%q}`, shopReadHow+shopNotInWords))))
	for _, about := range abouts {
		about, _, _ = strings.Cut(about, ", "+shopReadHow)
		about = strings.TrimSuffix(about, ", ")
		require.Error(t, dealRunErr(t, "note", "--deal", offered, "--kind", "evidence", "--input", writeJSON(t, fmt.Sprintf(`{"about":%q,"source":"shop"}`, about))))
		_, err := invoke(t, "", "--profile", "deal", "deal", "note", "--deal", offered, "--kind", "evidence", "--object", writeJSON(t, `{}`), "--object-type", "x", "--input", writeJSON(t, fmt.Sprintf(`{"about":%q}`, about)))
		require.Error(t, err)
	}
}

// The tool orders only where the shop offers its simulated payment for the
// cart: said when the cart is filled, and asked again before the order.
func TestAShopWithoutTheSimulatedPayment(t *testing.T) {
	w := newTestShop(t)
	newV1Side(t)
	w.methods = `"cod"`
	out, err := invoke(t, "", "--profile", "deal", "deal", "shop", "cart", "--hold", shopOpened(t, storeA), "--add", "12")
	require.ErrorIs(t, err, cli.ErrPaused)
	assert.Contains(t, out, "you can't place this order")

	w, hold, _, check := shopSent(t)
	w.methods = `"cod"`
	got, err := invoke(t, "", orderArgs(t, hold, check, shopPeople)...)
	require.ErrorIs(t, err, cli.ErrPaused)
	assert.Contains(t, got, shopNotOrdered)
	assert.Contains(t, got, "payment_method")
	assert.Zero(t, w.count("POST "+wooCheckout))
}

func TestAddressesIn(t *testing.T) {
	for text, want := range map[string][]string{
		"see https://shop.example/a?b=1.":                     {"https://shop.example/a?b=1.", "https://shop.example/a?b=1"},
		"see (shop.example/a)":                                {"shop.example/a)", "shop.example/a"},
		"write to info@shop.example or shop.example":          nil,
		"https://shop.example.evil.test/ and xshop.example/a": nil,
		"https://www.shop.example":                            {"https://www.shop.example"},
		"at https://shop.example.":                            {"https://shop.example.", "https://shop.example"},
	} {
		assert.Equal(t, want, addressesIn(text, "shop.example", sentenceEnd), text)
	}
}
