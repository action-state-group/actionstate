// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

const ucpGoodInput = `{"item_id":"gid://shopify/ProductVariant/12345678901234","quantity":2,"email":"pat@example.com",
 "address":{"first_name":"Pat","last_name":"Doe","street_address":"1 Test St","address_locality":"Austin","address_region":"TX","postal_code":"78701","address_country":"US"}}`

func TestReadUCPInput(t *testing.T) {
	for name, c := range map[string]struct{ old, new, fails string }{
		"good":                 {},
		"a delivery":           {`"quantity":2`, `"quantity":2,"delivery_option":"std"`, ""},
		"a payment method":     {`"quantity":2`, `"quantity":2,"payment_method":"card"`, "never takes a payment method"},
		"another address name": {`"first_name"`, `"card"`, "more than an address"},
		"a card number":        {"1 Test St", "4111 1111 1111 1111", "reads as a card"},
		"a card as delivery":   {`"quantity":2`, `"quantity":2,"delivery_option":"4111111111111111"`, "reads as a card"},
		"a card as item":       {"12345678901234", "30569309025904", "item_id reads as a card"},
		"no quantity":          {`"quantity":2`, `"quantity":0`, "quantity of 1 or more"},
		"an item id with text": {"gid://shopify", "x y", "item_id"},
		"no email":             {"pat@example.com", "", "needs email"},
		"no country":           {`"US"`, `""`, "address_country"},
	} {
		body := ucpGoodInput
		if c.old != "" {
			body = strings.Replace(body, c.old, c.new, 1)
		}
		in, err := readUCPInput(writeJSON(t, body))
		if c.fails == "" && (err != nil || in.Item == "") || c.fails != "" && (err == nil || !strings.Contains(err.Error(), c.fails)) {
			t.Errorf("%s: want %q, got %v", name, c.fails, err)
		}
		if err != nil && strings.Contains(err.Error(), "4111") {
			t.Errorf("%s: the refusal repeats the number: %v", name, err)
		}
	}
	if _, err := readUCPInput(""); err == nil {
		t.Error("no file was read as one")
	}
}

func TestUCPPayload(t *testing.T) {
	mcp, rest := ucpWay{Transport: "mcp"}, ucpWay{Transport: "rest"}
	in, err := readUCPInput(writeJSON(t, ucpGoodInput))
	if err != nil {
		t.Fatal(err)
	}
	text := func(v any) string { raw, _ := json.Marshal(v); return string(raw) }
	if got := text(in.payload(mcp)); !strings.Contains(got, `"destinations":[{"address_country":"US"`) || strings.Contains(got, "shipping_address") {
		t.Errorf("mcp: %s", got)
	}
	if got := text(in.payload(rest)); !strings.Contains(got, `"shipping_address":{"address_country":"US"`) || strings.Contains(got, "fulfillment") {
		t.Errorf("rest: %s", got)
	}
	in.Delivery = "std"
	got, err := in.choose(mcp, ucpCheckoutOf(t))
	if s := text(got); err != nil || !strings.Contains(s, `"groups":[{"id":"g1","selected_option_id":"std"}]`) || !strings.Contains(s, `"id":"l1"`) ||
		!strings.Contains(s, "pat@example.com") || !strings.Contains(s, "1 Test St") {
		t.Errorf("the choice sends not everything again: %s %v", s, err)
	}
	in.Delivery = "express"
	if _, err := in.choose(mcp, ucpCheckoutOf(t)); err == nil || !strings.Contains(err.Error(), "does not offer") {
		t.Errorf("a delivery the shop does not offer: %v", err)
	}
}

// One yes leads to one checkout: a pair is written once, for a check newer
// than the checkout, and a newer checkout needs a check of its own.
func TestUCPPair(t *testing.T) {
	ctx := t.Context()
	h := &shopHold{dir: t.TempDir()}
	refused := func(check string, step int64, want string) {
		t.Helper()
		if err := h.pair(ctx, check, step); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("want %q, got %v", want, err)
		}
	}
	open := func(id string, step int64) {
		t.Helper()
		if err := writeShopState(ctx, h.openedFile(), ucpOpened{ID: id, Step: step}); err != nil {
			t.Fatal(err)
		}
	}
	refused("a", 9, "no checkout was opened")
	open("c1", 5)
	refused("a", 5, "older than the checkout")
	for range 2 {
		if err := h.pair(ctx, "a", 6); err != nil {
			t.Fatal(err)
		}
	}
	open("c2", 7) // another address, at the same total
	refused("a", 6, "earlier checkout")
	refused("b", 6, "older than the checkout")
	if err := h.pair(ctx, "b", 8); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(h.pairFile("b"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	refused("b", 8, "not known")
}

func TestUCPLinkResult(t *testing.T) {
	mcp := ucpWay{Transport: "mcp"}
	want := approvedOrder{currency: "USD", amount: 2100, item: "Mug '24", sku: "gid://shopify/ProductVariant/12345678901234", quantity: 2}
	status := func(s string) []string { return []string{"ready_for_complete", s} }
	for name, c := range map[string]struct {
		edits         []string
		before, after string // the result with no link given yet, and after one
	}{
		"the same":               {nil, linkReady, linkReady},
		"needs the person":       {status("requires_escalation"), linkReady, linkReady},
		"another total":          {[]string{"2100", "2200"}, shopNotOrdered, shopUnknown},
		"incomplete":             {status("incomplete"), linkNotReady, shopUnknown},
		"canceled":               {status("canceled"), linkNotReady, shopUnknown},
		"completed":              {status("completed"), linkOrdered, linkOrdered},
		"completed, other total": {append(status("completed"), "2100", "1"), linkOrdered, linkOrdered},
		"in progress":            {status("complete_in_progress"), linkOrdered, linkOrdered},
	} {
		d := ucpCheckoutOf(t, c.edits...)
		if got, _, _ := ucpLinkResult(mcp, d, want, false); got != c.before {
			t.Errorf("%s, no link yet: want %s, got %s", name, c.before, got)
		}
		if got, _, _ := ucpLinkResult(mcp, d, want, true); got != c.after {
			t.Errorf("%s, a link given: want %s, got %s", name, c.after, got)
		}
	}
	for _, given := range []bool{false, true} {
		if got, _, _ := ucpLinkResult(mcp, nil, want, given); got != shopUnknown {
			t.Errorf("no answer: %s", got)
		}
	}
	for _, result := range []string{linkReady, linkOrdered, shopUnknown, linkNotReady, shopNotOrdered} {
		next := ucpLinkNext(result, "the shop canceled the checkout", "deal settle --deal D --check C")
		if failed := result == linkNotReady || result == shopNotOrdered; strings.Contains(next, "--status failed") != failed {
			t.Errorf("%s: %s", result, next)
		}
	}
}
