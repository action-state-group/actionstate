package deal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// skuDeal is a deal agreed at a shop whose cart gives the article number
// inCart, with offered in the offer's terms and the shop's
// answers sealed. The agreement names an adjudicator.
func skuDeal(t *testing.T, w *testShop, inCart, offered string) (hold, dealID string) {
	t.Helper()
	w.sku = inCart
	newV1Side(t)
	named := strings.Replace(v1OfferInput, `"adjudicator": null,
  "forums": []`, `"adjudicator": {"key_id": "adjudicator-key", "rules_digest": "`+strings.Repeat("b", 64)+`", "rules_url": "https://rules.test/r"},
  "forums": ["auto:twin"]`, 1)
	require.NotEqual(t, v1OfferInput, named)
	return shopDealOffered(t, named, storeA, strings.Replace(shopTerms, "LAMP-1", offered, 1), true)
}

func skuPay(t *testing.T, dealID, sku string) []string {
	return []string{"check", "--deal", dealID, "--input", writeJSON(t, strings.Replace(shopPay, "LAMP-1", sku, 1))}
}

// skuPeople lives in a street whose name is no word of a copy's own fields.
var skuPeople = strings.ReplaceAll(shopPeople, "Made Up", "Larch")

// skuSettled is skuDeal's purchase to its settled payment.
func skuSettled(t *testing.T, w *testShop, sku string) (hold, dealID string) {
	t.Helper()
	hold, dealID = skuDeal(t, w, sku, sku)
	check := dealRun(t, skuPay(t, dealID, sku)...)
	require.Equal(t, "pass", check["verdict"], "%v", check)
	id := check["check_id"].(string)
	assert.Equal(t, "same", dealRun(t, "shop", "cart", "--hold", hold, "--check", id)["result"])
	dealRun(t, shopSentArgs(dealID, id)...)
	detailsAllowed(t, dealID)
	require.Equal(t, shopPlaced, dealRun(t, "shop", "order", "--hold", hold, "--check", id, "--input", writeJSON(t, skuPeople))["result"])
	dealRun(t, "settle", "--deal", dealID, "--check", id, "--status", "settled", "--rail", "simulated", "--payment-ref", w.orderNumber, "--out", filepath.Join(t.TempDir(), "leg.json"))
	return hold, dealID
}

func skuShare(t *testing.T, dealID, audience string) error {
	t.Helper()
	_, err := skuCopy(t, dealID, audience)
	return err
}

// skuCopy is the copy written for audience.
func skuCopy(t *testing.T, dealID, audience string) (string, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "copy.json")
	if err := dealRunErr(t, "report", "--deal", dealID, "--share", audience, "--to", "Someone Else", "--bundle", path); err != nil {
		return "", err
	}
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(raw), nil
}

func skuTick(t *testing.T, after time.Duration) {
	t.Helper()
	clockAt(t, cli.Clock().Add(after))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
}

var skuCopies = []string{"audit", "counterparty", "adjudicator"}

// The shop's own article number is no phone number and no private value,
// whatever digits it has (actionstate#4389), and stays so once the folder is
// deleted. "04500" is also the amount of the purchase, written another way.
func TestShopArticleNumberWithDigits(t *testing.T) {
	for _, sku := range []string{"4821", "04500", "4821337", "48213375", "4821337590", "4006381333931", "04821337590125", "LAMP-4821", "LAMP-48213375"} {
		t.Run(sku, func(t *testing.T) {
			hold, dealID := skuSettled(t, newTestShop(t), sku)
			skuTick(t, 72*time.Hour)
			for _, audience := range skuCopies {
				assert.NoError(t, skuShare(t, dealID, audience), audience)
			}
			theirs, err := skuCopy(t, dealID, "counterparty")
			require.NoError(t, err)
			assert.Contains(t, theirs, `"`+sku+`"`)
			judge, err := skuCopy(t, dealID, "adjudicator")
			require.NoError(t, err)
			assert.NotContains(t, judge, `"`+sku+`"`, "the adjudicator's copy never holds the number")
			dealRun(t, "shop", "open", "--origin", storeA) // begins the time a settled folder stays
			skuTick(t, shopHoldSettled+time.Hour)
			dealRun(t, "shop", "open", "--origin", storeA) // deletes the folders whose time is over
			require.False(t, shopHeld(t, hold))
			for _, audience := range skuCopies {
				assert.NoError(t, skuShare(t, dealID, audience), audience+", the folder deleted")
			}
		})
	}
}

// One purchase with all of it: an article number shaped like a phone number, the
// shop's refund page, its refund sentences with its own address and number, and
// a total with shipping. It is paid, and the shop's copy is written.
func TestShopPurchaseWithRefundTermsAndShipping(t *testing.T) {
	const sku = "48213375"
	const refunds = `, "refund_policy_url": "http://store-a.localhost/refunds/", "refund_terms": "Returns within 30 days. Write to returns@store-a.localhost or call 212 555 0199. No refunds for fraudulent orders."}`
	w := newTestShop(t)
	w.sku, w.total = sku, "5000"
	newV1Side(t)
	with := func(s string) string {
		s = strings.Replace(s, "LAMP-1", sku, 1)
		return strings.Replace(s, sku+`"}`, sku+`"`+refunds, 1)
	}
	terms := with(shopTerms)
	require.Contains(t, terms, "refund_terms")
	offer := strings.Replace(strings.Replace(v1OfferInput, `"amount_minor": 6000`, `"amount_minor": 5000`, 1), `{"item": "lamp"`, `{"item": "lamp", "price_minor": 4500`, 1)
	hold, dealID := shopDealOffered(t, offer, storeA, terms, true)
	pay := strings.NewReplacer(`"amount_minor":4500`, `"amount_minor":5000`, `"authorized_max_minor":4500`, `"authorized_max_minor":5000`).Replace(with(shopPay))
	check := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, pay))
	require.Equal(t, "pass", check["verdict"], "%v", check)
	id := check["check_id"].(string)
	assert.Equal(t, "same", dealRun(t, "shop", "cart", "--hold", hold, "--check", id)["result"])
	dealRun(t, shopSentArgs(dealID, id)...)
	detailsAllowed(t, dealID)
	require.Equal(t, shopPlaced, dealRun(t, "shop", "order", "--hold", hold, "--check", id, "--input", writeJSON(t, skuPeople))["result"])
	dealRun(t, "settle", "--deal", dealID, "--check", id, "--status", "settled", "--rail", "simulated", "--payment-ref", w.orderNumber, "--out", filepath.Join(t.TempDir(), "leg.json"))
	skuTick(t, 72*time.Hour)
	theirs, err := skuCopy(t, dealID, "counterparty")
	require.NoError(t, err)
	for _, whole := range []string{`"` + sku + `"`, "http://store-a.localhost/refunds/", "returns@store-a.localhost or call 212 555 0199"} {
		assert.Contains(t, theirs, whole)
	}
}

// Only the number the shop's sealed cart gives for this very item passes.
func TestShopArticleNumberNotTheShops(t *testing.T) {
	const phone = "terms.conditions.shop_sku reads as a phone number"
	const second = `,{"id":13,"name":%q,"sku":"48213376","quantity":1,"variation":[],"prices":{"price":"0"}}`
	for name, c := range map[string]struct {
		cart, offered string
		shop          func(*testShop)
	}{
		"a phone number":        {"LAMP-1", "2025550147", nil},
		"another number":        {"48213375", "48213376", nil},
		"part of the number":    {"48213375-B", "48213375", nil},
		"another line's number": {"48213375", "48213376", func(w *testShop) { w.second = strings.Replace(second, "%q", `"bulb"`, 1) }},
		"two lines of one name": {"48213375", "48213375", func(w *testShop) { w.second = strings.Replace(second, "%q", `"lamp"`, 1) }},
		"a variation":           {"48213375", "48213375", func(w *testShop) { w.variation = `{"attribute":"Size"}` }},
		"another item":          {"48213375", "48213375", func(w *testShop) { w.name = "bulb" }},
	} {
		t.Run(name, func(t *testing.T) {
			w := newTestShop(t)
			if c.shop != nil {
				c.shop(w)
			}
			_, dealID := skuDeal(t, w, c.cart, c.offered)
			assert.ErrorContains(t, dealRunErr(t, skuPay(t, dealID, c.offered)...), phone)
		})
	}
}

// Under another name the shop's number is a phone number as before.
func TestShopArticleNumberUnderAnotherName(t *testing.T) {
	_, dealID := skuDeal(t, newTestShop(t), "48213375", "48213375")
	pay := strings.Replace(strings.Replace(shopPay, "LAMP-1", "48213375", 1), `"shop_sku"`, `"call_us_at": "48213375", "shop_sku"`, 1)
	assert.ErrorContains(t, dealRunErr(t, "check", "--deal", dealID, "--input", writeJSON(t, pay)), "raw phone number in terms.conditions.call_us_at")
}

// Without the shop's sealed cart the refusal stays and says what is missing.
func TestShopArticleNumberBeforeSeal(t *testing.T) {
	w := newTestShop(t)
	w.sku = "48213375"
	newV1Side(t)
	hold, dealID := shopDealAt(t, storeA, strings.Replace(shopTerms, "LAMP-1", "48213375", 1), false)
	refused := dealRunErr(t, skuPay(t, dealID, "48213375")...)
	assert.ErrorContains(t, refused, "The deal holds no cart of the shop that shows it is its article number")
	assert.NotContains(t, refused.Error(), "deal shop seal` first", "it states what is missing and gives no order")
	dealRun(t, "shop", "seal", "--hold", hold, "--deal", dealID)
	assert.NoError(t, dealRunErr(t, skuPay(t, dealID, "48213375")...))
}

// The same digits private anywhere else in the deal refuse the copy, though
// the step that holds them is not in it.
func TestShopArticleNumberAlsoPrivate(t *testing.T) {
	_, dealID := skuSettled(t, newTestShop(t), "4821")
	dealRun(t, "note", "--deal", dealID, "--kind", "message", "--input", writeJSON(t, `{"from":"user","text":"the door code is 4821"}`))
	skuTick(t, 72*time.Hour)
	for _, audience := range skuCopies[:2] { // the adjudicator's copy never holds the number
		assert.Error(t, skuShare(t, dealID, audience), audience)
	}
}

// An order number, which is the payment's reference, that is or holds the
// article number is judged as before, so the copy is refused.
func TestShopArticleNumberInTheOrderNumber(t *testing.T) {
	for number, id := range map[string]int{"4821": 4821, "ORDER-4821": 77} {
		t.Run(number, func(t *testing.T) {
			w := newTestShop(t)
			w.orderNumber, w.orderID = number, id
			_, dealID := skuSettled(t, w, "4821")
			skuTick(t, 72*time.Hour)
			assert.ErrorContains(t, skuShare(t, dealID, "counterparty"), "private value")
		})
	}
}

// A number that reads as a card number is refused before any payment, and the
// person hears why.
func TestShopArticleNumberLikeACard(t *testing.T) {
	for _, sku := range []string{"30569309025904", "4111111111111111", "04821337590124", "LAMP-4111111111111111"} {
		t.Run(sku, func(t *testing.T) {
			_, dealID := skuDeal(t, newTestShop(t), sku, sku)
			out, err := invoke(t, "", append([]string{"--profile", "deal", "deal"}, skuPay(t, dealID, sku)...)...)
			assert.ErrorContains(t, err, "looks like a card number")
			assert.Contains(t, out, "This shop's item number looks like a card number, so I can't record this purchase.")
		})
	}
}

// Which answer proves a number, and what the gate then still reads.
func TestShopArticleNumberProof(t *testing.T) {
	const cart = `{"items":[{"id":12,"name":"lamp","sku":"48213375","quantity":1,"variation":[]}]}`
	const added = "answer 3: POST http://store-a.localhost" + wooAddItem + ", HTTP 201, received 2026-09-27T18:00:00Z"
	step := func(kind, about, object string) sealedEvent {
		return sealedEvent{Event: dealEvent{Kind: "evidence", Evidence: &dealEvidence{About: about, Source: wrappedSource,
			Wrapped: &dealWrapped{Type: kind, Octets: wrappedAsTransmitted, Object: []byte(object)}}}}
	}
	terms := sealedEvent{Event: dealEvent{Kind: "snapshot", Snapshot: &dealSnapshot{Terms: &dealTerms{Item: "Lamp ", Conditions: map[string]string{shopSKUCondition: "48213375"}}}}}
	lamp := terms
	lamp.Event.Snapshot = &dealSnapshot{Terms: &dealTerms{Item: "lamp", Conditions: map[string]string{shopSKUCondition: "48213375"}}}
	refused := func(events ...sealedEvent) bool {
		secrets, words, places := gateSecretsFor(events, false)
		return gateCheck([]byte(`{"shop_sku":"48213375"}`), secrets, words, places, nil, 0) != nil
	}
	assert.False(t, refused(lamp, step(shopTypeCart, added, cart)))
	assert.True(t, refused(terms, step(shopTypeCart, added, cart)), "another name")
	assert.True(t, refused(lamp), "no cart")
	assert.True(t, refused(lamp, step(shopTypeCart, strings.Replace(added, "HTTP 201", "HTTP 500", 1), cart)), "an error")
	assert.True(t, refused(lamp, step(shopTypeCart, "the cart, copied by hand", cart)), "noted by hand")
	assert.True(t, refused(lamp, step(shopTypePage, added, cart)), "not a cart")
	digest := step(shopTypeCart, added, "")
	digest.Event.Evidence.Wrapped.Object = nil
	assert.True(t, refused(lamp, digest), "a digest alone")
	order := strings.Replace(added, "answer 3", "answer 5", 1)
	assert.False(t, refused(lamp, step(shopTypeCart, added, cart), step(shopTypeOrder, order, `{"items":[{"sku":"48213375"}]}`)), "in the order")
	for _, other := range []string{`{"items":[{"sku":"48213375","name":"call 48213375"}]}`, `{"phone":"48213375"}`, `{"48213375":"sku"}`, `{"sku":["48213375"]}`, `{"sku":"48213375 "}`} {
		assert.True(t, refused(lamp, step(shopTypeCart, added, cart), step(shopTypeOrder, order, other)), other)
	}
	assert.True(t, refused(lamp, step(shopTypeCart, added, cart), sealedEvent{Event: dealEvent{Kind: "message", Message: &dealMessage{Text: "call me on 48213375"}}}), "the person's own words")
}
