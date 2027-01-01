// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/deal/go/standardhistory"
	"github.com/action-state-group/actionstate/engine/go/admission"
	"github.com/action-state-group/agent-action-capsule/go/evidencerequest"
	evidencecli "github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

const (
	siteNotReached = "I couldn't reach this shop's website to check the History card it showed, so I can't place this order now. Nothing was ordered or paid."
	siteTryAgain   = " I can try again later."
)

func siteAnswers(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}
}

// A shop's website that gives no answer stops the order, says so, and the same
// call with the same card goes through once it answers.
func TestACardWhoseShopsWebsiteIsNotReachedCanBeTriedAgain(t *testing.T) {
	c := servedShopCard(t, standardhistory.Derivation5)
	c.buyerFor(t)
	raw, err := os.ReadFile(c.answer)
	require.NoError(t, err)
	reply, err := evidencerequest.ParseReply(evidencerequest.Message{Octets: raw, MediaType: evidencerequest.MediaTypeJSON})
	require.NoError(t, err)
	named := ucpProfile(t, c.signer)
	hangUp := func(w http.ResponseWriter, _ *http.Request) {
		conn, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			_ = conn.Close()
		}
	}
	for name, site := range map[string]http.HandlerFunc{
		"no answer": hangUp,
		"too slow": func(_ http.ResponseWriter, r *http.Request) {
			<-r.Context().Done()
		},
		"breaks off": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "100000")
			_, _ = io.WriteString(w, named)
		},
		"503": siteAnswers(503, ""),
		"429": siteAnswers(429, named),
	} {
		t.Run(name, func(t *testing.T) {
			shopWebsite(t, site)
			shopProfileHTTP.Timeout = time.Second
			dealID := packDeal(t, 4000, 5000, v1Opening)
			res, err := admitWithCard(t, dealID, "--card", c.answer, "--card-anchor", c.anchor)
			require.ErrorIs(t, err, evidencecli.ErrRefused)
			assert.Equal(t, siteNotReached+siteTryAgain, res["reason"])
			assert.Equal(t, true, res["retryable"])
			assert.Equal(t, "LIMIT", res["verdict"])
			assert.Contains(t, err.Error(), cardNotTied, "the agent reads the exact reason")
			kept := admissionEvents(t, dealID)
			require.Len(t, kept, 1)
			assert.Equal(t, servedCardUntied, kept[0].Card.State)
			assert.True(t, kept[0].Card.Unreached)
			assert.Equal(t, reply.Envelope.ArtifactDigest, kept[0].Card.Digest)
			assert.True(t, kept[0].CardReceived)
			assert.Contains(t, string(kept[0].Inputs), `"unverifiable"`, "decided on a card that was not checked")

			// "Nothing was ordered or paid": the order has no step but its opening and the refusal.
			for _, step := range v1Steps(t, dealID) {
				assert.Contains(t, []string{"open", "intent", "admission"}, step.Event.Kind)
			}
			withSession(t, func(s *dealSession) {
				d, err := s.v1DealOf(t.Context(), dealID)
				require.NoError(t, err)
				assert.Empty(t, d.OwnAgreementID)
			})

			// The rules need no card for such an order, and the one shown still
			// stops it: left out, it is no way round.
			assert.Equal(t, "GO", dealRun(t, "admit", "--deal", packDeal(t, 4000, 5000, v1Opening), "--pack", retailPackPath(t))["verdict"])
			assert.Contains(t, v1Err(t, "admit", "--deal", dealID, "--pack", retailPackPath(t)), "showed a History card for this order")

			c.publishes(t, c.signer)
			res, err = admitWithCard(t, dealID, "--card", c.answer, "--card-anchor", c.anchor)
			require.NoError(t, err, "%v", res)
			assert.Equal(t, "GO", res["verdict"])
			assert.Equal(t, servedCardVerified, cardStateOf(res))
			assert.NotContains(t, res["card"], "unreached")
		})
	}
}

// A website that answered, or that this tool doesn't ask, is the same the next
// time.
func TestACardTheWebsiteSettlesIsNotTriedAgain(t *testing.T) {
	c := servedShopCard(t, standardhistory.Derivation5)
	c.buyerFor(t)
	named := ucpProfile(t, c.signer)
	for name, site := range map[string]http.HandlerFunc{
		"404":        siteAnswers(404, ""),
		"a redirect": siteAnswers(302, named),
		"too large":  siteAnswers(200, named+strings.Repeat(" ", shopProfileLimit)),
		"600":        siteAnswers(600, ""),
		"a redirect to no address": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", "https://%zz/")
			w.WriteHeader(302)
		},
		"compressed, and not": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Encoding", "gzip")
			_, _ = io.WriteString(w, named)
		},
		"another key": siteAnswers(200, ucpProfile(t, strings.Repeat("11", 32))),
	} {
		t.Run(name, func(t *testing.T) {
			shopWebsite(t, site)
			res, err := admitWithCard(t, packDeal(t, 4000, 5000, v1Opening), "--card", c.answer, "--card-anchor", c.anchor)
			require.ErrorIs(t, err, evidencecli.ErrRefused)
			assert.NotEqual(t, true, res["retryable"])
			assert.NotContains(t, res["reason"], "couldn't reach")
			assert.NotContains(t, res["reason"], "try again")
			assert.NotContains(t, res["card"], "unreached")
		})
	}
}

func TestAnAddressOrCertificateOfNoShopIsNotUnreached(t *testing.T) {
	_, err := shopProfileBytes(t.Context(), "127.0.0.1")
	require.Error(t, err)
	assert.NotErrorAs(t, err, &siteUnreached{}, "an address inside the person's network, by the real client")

	shopWebsite(t, siteAnswers(200, ""))
	dial := shopProfileHTTP.Transport.(*http.Transport).DialContext
	for _, fault := range []error{&net.DNSError{Err: "no such host", Name: "kettle.example", IsNotFound: true}, syscall.ECONNREFUSED} {
		shopProfileHTTP.Transport.(*http.Transport).DialContext = (&net.Dialer{Control: func(string, string, syscall.RawConn) error { return fault }}).DialContext
		_, err = shopProfileBytes(t.Context(), "127.0.0.1")
		require.ErrorAs(t, err, &siteUnreached{}, "%v", fault)
	}
	shopProfileHTTP.Transport.(*http.Transport).DialContext = dial
	shopProfileHTTP.Transport.(*http.Transport).TLSClientConfig.ServerName = "other.test"
	_, err = shopProfileBytes(t.Context(), "kettle.example")
	require.Error(t, err)
	assert.NotErrorAs(t, err, &siteUnreached{}, "a certificate that is not the site's")
}

// Trying again is offered only where it can help: what else stands in the
// way of the order is said, and no later try is promised.
func TestTryingTheWebsiteAgainIsOfferedOnlyWhereItHelps(t *testing.T) {
	c := servedShopCard(t, standardhistory.Derivation5)
	c.buyerFor(t)
	shopWebsite(t, siteAnswers(503, ""))
	for name, tc := range map[string]struct {
		price, limit int64
		opening      string
		noAnchor     bool
		again        bool
		says         string
	}{
		"the card alone":                   {4000, 5000, v1Opening, false, true, ""},
		"over the limit":                   {6000, 5000, v1Opening, false, false, "more than the $50 you set"},
		"no way to pay":                    {4000, 5000, withRecourse(t, `{"refundable":true}`), false, false, "how this order is paid"},
		"no word of refunds":               {4000, 5000, withRecourse(t, `{"rail":"card"}`), false, false, "whether this payment can be refunded"},
		"neither needed for a small order": {900, 5000, withRecourse(t, `{}`), false, true, ""},
		"no time by a witness they know":   {4000, 5000, v1Opening, true, false, ""},
	} {
		t.Run(name, func(t *testing.T) {
			args := []string{"--card", c.answer, "--card-anchor", c.anchor}
			if tc.noAnchor {
				args = args[:2]
			}
			res, err := admitWithCard(t, packDeal(t, tc.price, tc.limit, tc.opening), args...)
			require.ErrorIs(t, err, evidencecli.ErrRefused)
			assert.Equal(t, tc.again, res["retryable"] == true, "%v", res["reason"])
			assert.Equal(t, tc.again, strings.Contains(res["reason"].(string), strings.TrimSpace(siteTryAgain)))
			assert.True(t, strings.HasPrefix(res["reason"].(string), "I couldn't reach this shop's website"), "%v", res["reason"])
			assert.Equal(t, 1, strings.Count(res["reason"].(string), "website"))
			assert.Contains(t, res["reason"], tc.says)
			assert.NotContains(t, res["reason"], "key")
		})
	}
	t.Run("a card too old", func(t *testing.T) {
		*c.now = c.now.Add(8 * 24 * time.Hour)
		res, err := admitWithCard(t, packDeal(t, 4000, 5000, v1Opening), "--card", c.answer, "--card-anchor", c.anchor)
		require.ErrorIs(t, err, evidencecli.ErrRefused)
		assert.Equal(t, siteNotReached, res["reason"])
	})
	t.Run("disputes against the shop", func(t *testing.T) {
		p, err := retailPackOf(mustRead(t, retailPackPath(t)))
		require.NoError(t, err)
		// What the rules read of a real order, under a card of its own.
		dealID := packDeal(t, 4000, 5000, v1Opening)
		_, err = admitWithCard(t, dealID, "--card", c.answer, "--card-anchor", c.anchor)
		require.ErrorIs(t, err, evidencecli.ErrRefused)
		var order retailWire
		require.NoError(t, json.Unmarshal(admissionEvents(t, dealID)[0].Inputs, &order))
		card := func(against int64) *servedCard {
			return &servedCard{State: servedCardUntied, Unreached: true, witness: "w", witnessedTime: c.now.Add(-time.Hour), disputes: &admission.Disputes{Decided: &admission.Decided{Against: against, Of: 3}}}
		}
		assert.True(t, siteWouldAdmit(p, order, card(0)))
		assert.False(t, siteWouldAdmit(p, order, card(2)))
		older := card(0)
		older.Unreached = false
		assert.False(t, siteWouldAdmit(p, order, older), "a card kept before this was told apart")
	})
}

// The business rules say it in their own words.
func TestABusinessOrderWhoseSellersWebsiteIsNotReached(t *testing.T) {
	c := servedShopCard(t, standardhistory.Derivation5)
	c.buyerFor(t)
	keys := pinApprover(t)
	approve := []string{"--profile", "deal", "deal", "pack", "approve", "--pack", businessPackPath(t)}
	out, err := invoke(t, "", approve...)
	require.ErrorIs(t, err, evidencecli.ErrPaused, out)
	caps := checkLogCapsules(t)
	asked := caps[len(caps)-1]
	out, err = invoke(t, "", append(approve, "--approval", humanAnswer(t, keys.person, asked.Payload, asked.ID, "allow"))...)
	require.NoError(t, err, out)

	offer := strings.Replace(retailOffer(4000), `"currency": "USD"}`, `"currency": "USD", "conditions": {"payment_term": "30 days after the invoice"}}`, 1)
	dealID := dealRun(t, "offer", "--input", writeJSON(t, offer), "--out", filepath.Join(t.TempDir(), "offer.json"))["deal_id"].(string)
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"order the lamp on invoice, at most 50 dollars","max_total_minor":5000}`),
		"--opening", writeJSON(t, withRecourse(t, `{"rail":"invoice"}`)))
	admit := func() (map[string]any, error) {
		out, err := invoke(t, "", "--profile", "deal", "deal", "admit", "--deal", dealID, "--pack", businessPackPath(t), "--card", c.answer, "--card-anchor", c.anchor)
		var res map[string]any
		require.NoError(t, json.NewDecoder(strings.NewReader(out)).Decode(&res), out)
		return res, err
	}
	shopWebsite(t, siteAnswers(503, ""))
	res, err := admit()
	require.ErrorIs(t, err, evidencecli.ErrRefused)
	assert.Equal(t, strings.Replace(siteNotReached, "this shop's", "this seller's", 1)+siteTryAgain, res["reason"])
	assert.Equal(t, true, res["retryable"])
	c.publishes(t, c.signer)
	res, err = admit()
	require.NoError(t, err, "%v", res)
	assert.Equal(t, "GO", res["verdict"])
}
