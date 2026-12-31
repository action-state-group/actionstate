// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/go/store/adapter"
	"github.com/action-state-group/capsule-evidence/go/store/adapter/ucp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	sigSaidHere   = " This shop ran on this computer; it isn't a shop on the internet."
	sigSaidSigned = "The shop's answer, kept on 27 September 2026, carries a signature made with a key listed at " + storeA + ucpProfilePath + " on 26 September 2026. The signature covers the answer only. " +
		"It does not show when the answer was signed or which request it answers, and it says nothing about the order or the payment." + sigSaidHere
	sigSaidNot   = "The shop's answer, kept on 27 September 2026, was not signed. UCP does not require a signature on this kind of answer."
	sigSaidWrong = "The shop's answer, kept on 27 September 2026, has a signature that does not match it. The answer or the signature is not what the key signed."
	sigSaidOpen  = "The shop's answer, kept on 27 September 2026, has a signature that this tool could not check: "
)

// listOf is the member name of a profile with the policy's keys.
func listOf(name string, policy adapter.TrustPolicy) string {
	_, keys, _ := strings.Cut(string(policy.KeySets[ucp.KeySetName]), ":")
	return `"` + name + `":` + strings.TrimSuffix(keys, "}") + `,`
}

// sigStep is a kept answer as the deal holds it.
func sigStep(t *testing.T, a *shopAnswer) sealedEvent {
	t.Helper()
	w, err := a.held()
	require.NoError(t, err)
	return sealedEvent{Event: dealEvent{Kind: "evidence", Evidence: &dealEvidence{About: a.about(), Detail: a.source(), Source: wrappedSource, Wrapped: w}}}
}

func sigProfile(t *testing.T, n int, address, version, members string) sealedEvent {
	t.Helper()
	body := strings.Replace(string(ucpProfileOf(version, ucpServiceOf(ucpVersion, ucpMCP, storeA+"/ucp"), ucpBothCaps, `,"supported_versions":{"`+ucpVersion+`":"`+storeA+`/ucp-older.json"}`)), "{", "{"+members, 1)
	return sigStep(t, &shopAnswer{N: n, Own: true, Type: shopTypePage, Method: "GET", Address: address, Page: address, Found: shopFoundUCP, Status: 200, ContentType: "application/json",
		ReceivedAt: time.Date(2026, 9, 26, 18, 0, 0, 0, time.UTC), body: []byte(body)})
}

func TestShopSignatureLines(t *testing.T) {
	sign, policy := answerSigner(t)
	_, others := answerSigner(t)
	const body = `{"id":"c1","status":"completed"}`
	head := func(change ...string) []byte {
		h := http.Header{"Content-Type": {"application/json"}}
		sign(h, body)
		return []byte(strings.NewReplacer(change...).Replace(string(signedHead(&http.Response{Proto: "HTTP/1.1", Status: "200 OK", Header: h}))))
	}
	answer := func(n int, head []byte, body string) sealedEvent {
		return sigStep(t, &shopAnswer{N: n, Own: true, Type: shopTypeCheckout, Method: "GET", Address: storeA + "/ucp/checkout-sessions/c1", Status: 200, ContentType: "application/json",
			ReceivedAt: time.Date(2026, 9, 27, 18, 0, 0, 0, time.UTC), Head: head, body: []byte(body)})
	}
	at := storeA + ucpProfilePath
	listed := sigProfile(t, 1, at, ucpVersion, listOf("signing_keys", policy))
	bare := []byte("HTTP/1.1 200 OK")
	byHand := func(se sealedEvent) sealedEvent {
		e := *se.Event.Evidence
		e.About, e.Detail = "the shop's answer", ""
		se.Event.Evidence = &e
		return se
	}
	real := func(se sealedEvent) sealedEvent { // the same step at a shop on the internet
		e := *se.Event.Evidence
		kept := *e.Wrapped
		e.About, kept.Object = strings.ReplaceAll(e.About, storeA, ucpReal), []byte(strings.ReplaceAll(string(kept.Object), storeA, ucpReal))
		e.Wrapped, se.Event.Evidence = &kept, &e
		return se
	}
	listedAtReal := strings.Replace(sigSaidSigned, storeA, ucpReal, 1)
	// Each signing makes another signature, so the byte is changed in one of them.
	tampered := head()
	first := strings.Index(string(tampered), "sig1=:") + len("sig1=:")
	if tampered[first]++; !strings.Contains("BCDEFGHIJKLMNOPQRSTUVWXYZbcdefghijklmnopqrstuvwxyz123456789", string(tampered[first])) {
		tampered[first] = 'A'
	}

	for name, c := range map[string]struct {
		events []sealedEvent
		want   string
	}{
		"signed":                      {[]sealedEvent{listed, answer(2, head(), body)}, sigSaidSigned},
		"signed by a real shop":       {[]sealedEvent{real(listed), real(answer(2, head(), body))}, strings.TrimSuffix(listedAtReal, sigSaidHere)},
		"its list alone is real":      {[]sealedEvent{real(listed), answer(2, head(), body)}, listedAtReal},
		"its answer alone is real":    {[]sealedEvent{listed, real(answer(2, head(), body))}, sigSaidSigned},
		"two lists, only one its own": {[]sealedEvent{sigProfile(t, 1, at, ucpVersion, listOf("keys", others)+listOf("signing_keys", policy)), answer(2, head(), body)}, sigSaidSigned},
		"the other way round":         {[]sealedEvent{sigProfile(t, 1, at, ucpVersion, listOf("keys", policy)+listOf("signing_keys", others)), answer(2, head(), body)}, sigSaidWrong},
		"the mirror alone":            {[]sealedEvent{sigProfile(t, 1, at, ucpVersion, listOf("keys", policy)), answer(2, head(), body)}, sigSaidOpen + sigNoList + "."},
		"no profile":                  {[]sealedEvent{answer(2, head(), body)}, sigSaidOpen + sigNoList + "."},
		"a profile after the answer":  {[]sealedEvent{answer(2, head(), body), listed}, sigSaidOpen + sigNoList + "."},
		"a profile added by hand":     {[]sealedEvent{byHand(listed), answer(2, head(), body)}, sigSaidOpen + sigNoList + "."},
		"a byte of the body":          {[]sealedEvent{listed, answer(2, head(), strings.Replace(body, "c1", "c2", 1))}, sigSaidWrong},
		"a byte of the signature":     {[]sealedEvent{listed, answer(2, tampered, body)}, sigSaidWrong},
		"the status":                  {[]sealedEvent{listed, answer(2, head("200 OK", "201 Created"), body)}, sigSaidWrong},
		"a key not listed":            {[]sealedEvent{listed, answer(2, head(`"shop-1"`, `"shop-2"`), body)}, sigSaidOpen + sigNoKey + "."},
		"a kind of key not read":      {[]sealedEvent{sigProfile(t, 1, at, ucpVersion, `"signing_keys":[{"kid":"shop-1","kty":"RSA","n":"AQAB","e":"AQAB"}],`), answer(2, head(), body)}, sigSaidOpen + sigKind + "."},
		"another algorithm named":     {[]sealedEvent{listed, answer(2, head(`;keyid=`, `;alg="rsa-pss-sha512";keyid=`), body)}, sigSaidOpen + sigKind + "."},
		"a tag not known":             {[]sealedEvent{listed, answer(2, head(`;keyid=`, `;tag="x";keyid=`), body)}, sigSaidOpen + sigKind + "."},
		"a part of the request":       {[]sealedEvent{listed, answer(2, head(`("@status"`, `("@path" "@status"`), body)}, sigSaidOpen + sigKind + "."},
		"a field not kept":            {[]sealedEvent{listed, answer(2, head(`("@status"`, `("x-more" "@status"`), body)}, sigSaidOpen + sigNotKept + "."},
		"the body not covered":        {[]sealedEvent{listed, answer(2, head(` "content-digest"`, ""), body)}, sigSaidOpen + sigNotCovered + "."},
		"fields that cannot be read":  {[]sealedEvent{listed, answer(2, head("sig1=(", "sig1=(("), body)}, sigSaidOpen + sigUnreadable + "."},
		"Signature alone":             {[]sealedEvent{listed, answer(2, []byte("HTTP/1.1 200 OK\r\nSignature: sig1=:AA==:"), body)}, sigSaidOpen + sigUnreadable + "."},
		"an empty Signature":          {[]sealedEvent{listed, answer(2, []byte("HTTP/1.1 200 OK\r\nSignature: "), body)}, sigSaidOpen + sigUnreadable + "."},
		"an empty one before":         {[]sealedEvent{listed, answer(2, head("\r\nSignature: ", "\r\nSignature: \r\nSignature: "), body)}, sigSaidOpen + sigUnreadable + "."},
		"unsigned":                    {[]sealedEvent{listed, answer(2, bare, body)}, sigSaidNot},
		"unsigned, no keys":           {[]sealedEvent{sigProfile(t, 1, at, ucpVersion, ""), answer(2, bare, body)}, sigSaidNot},
		"unsigned, no profile":        {[]sealedEvent{answer(2, bare, body)}, sigSaidNot},
		"signed, then unsigned":       {[]sealedEvent{listed, answer(2, head(), body), answer(3, bare, body)}, sigSaidNot},
		"signed, then refused unsigned": {[]sealedEvent{listed, answer(2, head(), body), sigStep(t, &shopAnswer{N: 3, Own: true, Type: shopTypeCheckout, Method: "GET", Address: storeA + "/ucp/checkout-sessions/c1", Status: 404,
			ContentType: "application/json", ReceivedAt: time.Date(2026, 9, 27, 18, 0, 0, 0, time.UTC), Head: []byte("HTTP/1.1 404 Not Found"), body: []byte("{}")})}, sigSaidNot},
		"signed, then one by hand":     {[]sealedEvent{listed, answer(2, head(), body), byHand(answer(3, bare, body))}, sigSaidSigned},
		"kept by a released version":   {[]sealedEvent{listed, answer(2, nil, body)}, ""},
		"nothing kept from a checkout": {[]sealedEvent{listed}, ""},
		"no answer at all":             {nil, ""},
		"the profile of our own version": {[]sealedEvent{sigProfile(t, 1, at, "2026-08-25", listOf("signing_keys", others)), sigProfile(t, 2, storeA+"/ucp-older.json", ucpVersion, listOf("signing_keys", policy)), answer(3, head(), body)},
			strings.Replace(sigSaidSigned, ucpProfilePath, "/ucp-older.json", 1)},
	} {
		t.Run(name, func(t *testing.T) {
			got := shopSignatureLines(c.events)
			if c.want == "" {
				assert.Empty(t, got)
				return
			}
			assert.Equal(t, []string{c.want}, got)
		})
	}
}

func TestShopRanHere(t *testing.T) {
	for said, here := range map[string]bool{
		"answer 2: POST " + storeA + "/ucp#get_checkout, HTTP 200, received x": true, "answer 2: GET http://localhost, HTTP 200": true,
		storeA + ucpProfilePath: true, "http://localhost#x": true,
		"answer 2: POST " + ucpReal + "/ucp#get_checkout, HTTP 200": false, ucpReal + "/a.localhost": false, "": false,
	} {
		assert.Equal(t, here, shopRanHere(said), said)
	}
}

// unsignedDeal is the start of another deal's steps, with an answer of a shop
// that signs nothing.
func unsignedDeal(t *testing.T) []sealedEvent {
	t.Helper()
	return []sealedEvent{
		{Event: dealEvent{Kind: "intent", Intent: &dealIntent{Verbatim: "buy a kettle"}}},
		sigStep(t, &shopAnswer{N: 1, Own: true, Type: shopTypeCheckout, Method: "GET", Address: storeA + "/ucp/checkout-sessions/other", Status: 200, ContentType: "application/json",
			ReceivedAt: time.Date(2026, 9, 25, 18, 0, 0, 0, time.UTC), Head: []byte("HTTP/1.1 200 OK"), body: []byte(`{"id":"other"}`)}),
	}
}

// The line stands in the buyer's own report, over both ways of calling, and in
// no copy for others.
func TestUCPReportSaysWhetherSigned(t *testing.T) {
	for _, transport := range []string{ucpMCP, ucpREST} {
		t.Run(transport, func(t *testing.T) {
			w := newUCPShop(t, transport, false)
			sign, policy := answerSigner(t)
			w.sign, w.lists = sign, listOf("signing_keys", policy)
			b := ucpAgreed(t, w, storeA).approved()
			line := func() string {
				t.Helper()
				var said []string
				for _, l := range b.must("report", "--deal", b.dealID)["confirmation"].(map[string]any)["lines"].([]any) {
					if strings.HasPrefix(l.(string), "The shop's answer, ") {
						said = append(said, l.(string))
					}
				}
				require.Len(t, said, 1)
				return said[0]
			}
			assert.Contains(t, line(), "carries a signature made with a key listed at "+storeA+ucpProfilePath+" on ")
			for _, audience := range skuCopies[:2] {
				copied, err := skuCopy(t, b.dealID, audience)
				require.NoError(t, err, audience)
				assert.NotContains(t, copied, "The shop's answer", audience)
			}
			page := filepath.Join(t.TempDir(), "report.html")
			b.must("report", "--deal", b.dealID, "--html", page)
			assert.Contains(t, string(mustRead(t, page)), "carries a signature made with a key listed at")
			assert.Contains(t, line(), sigSaidHere)
			assert.Contains(t, string(mustRead(t, page)), strings.TrimSpace(sigSaidHere))

			// The same answers beside another deal's steps: the same words, and
			// nothing that ties them to an order.
			own := line()
			var kept []sealedEvent
			for _, se := range withSessionEvents(t, b.dealID) {
				if e := se.Event.Evidence; e != nil && e.Wrapped != nil {
					kept = append(kept, se)
				}
			}
			assert.Equal(t, []string{own}, shopSignatureLines(append(unsignedDeal(t), kept...)))

			b.send()
			w.mu.Lock()
			w.sign = nil
			w.mu.Unlock()
			w.ordersIt(storeA)
			_, err := b.read()
			require.NoError(t, err)
			assert.Contains(t, line(), "was not signed. UCP does not require")
		})
	}
}
