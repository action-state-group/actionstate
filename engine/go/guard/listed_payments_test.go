package guard

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/engine/go/canon"
)

// The offer counts only when its digest is its record's and it is of the
// action's deal; then an amount the buyer owes twice is listed twice
// (actionstate#3898).
func TestTheOfferListsAPaymentTwice(t *testing.T) {
	record := []byte(`{"x-deal-v1":{"deal_id":"d-1"},"body":{"terms_rows":{"rows":[
		{"id":"deposit","owed_by":"buyer","owed":{"amount_minor":4000,"currency":"USD"}},
		{"id":"balance","owed_by":"buyer","owed":{"amount_minor":4000,"currency":"USD"}},
		{"id":"goods","owed_by":"seller","owed":{"amount_minor":"one crate"}},
		{"id":"back","owed_by":"seller","owed":{"amount_minor":900,"currency":"USD"}},
		{"id":"fee","owed_by":"buyer","owed":{"amount_minor":900,"currency":"USD"}}]}}}`)
	v, err := canon.FromJSON(record)
	if err != nil {
		t.Fatal(err)
	}
	digest, err := canon.Digest(v)
	if err != nil {
		t.Fatal(err)
	}
	offer := func(digest string) json.RawMessage {
		raw, err := json.Marshal(map[string]any{"digest": digest, "record": json.RawMessage(record)})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	deal, other, usd := "d-1", "d-2", "USD"
	a, b := Action{DealID: &deal, Currency: &usd}, Action{DealID: &other, Currency: &usd}
	for _, c := range []struct {
		name   string
		action Action
		amount int64
		want   bool
	}{
		{"two rows of the buyer", withOffer(a, offer(digest)), 4000, true},
		{"one of the two rows is the seller's", withOffer(a, offer(digest)), 900, false},
		{"the digest is not the record's", withOffer(a, offer("0000")), 4000, false},
		{"another deal's offer", withOffer(b, offer(digest)), 4000, false},
		{"no offer", withOffer(a, nil), 4000, false},
	} {
		if got := c.action.listedTwice(c.amount); got != c.want {
			t.Errorf("%s: listedTwice(%d) = %v, want %v", c.name, c.amount, got, c.want)
		}
	}
}

// Listed twice asks whatever the history holds, a repeat under the same key
// included, which dedupe/1.1.0 refuses.
func TestAnAmountListedTwiceAsks(t *testing.T) {
	deal, usd, target, key := "d-1", "USD", "shop", "k"
	amount := int64(4000)
	class := "money.purchase"
	a := Action{DealID: &deal, Currency: &usd, Target: &target, AmountMinor: &amount, ActionClass: &class,
		EquivalenceKey: &key, listed: []listedPayment{{4000, "USD"}, {4000, "USD"}}}
	e := &Engine{repeats: &repeatConfig{ActionClasses: []string{class}, ListedTwice: "ask"}, dedupeWindowDays: 30}
	c, err := e.checkRepeatPayment(a, nil, time.Time{}, amount)
	if err != nil {
		t.Fatal(err)
	}
	if c.Result != Fail || !c.asksApprover {
		t.Fatalf("%+v", c)
	}
}
