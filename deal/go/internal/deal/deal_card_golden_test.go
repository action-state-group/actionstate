// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The whole card, line by line, for an offer as the adapters write it (testdata/card-golden/*-offer.json,
// taken from a real run), with the shop's refund link on its own host, on another host, with none, with
// only a delivery date, and with another item picked too. The goldens are the files beside the offers;
// EB_WRITE_CARD_GOLDEN=1 rewrites them for an intended change. No pick that has nothing to say prints
// "I picked ," or a sentence with an empty list.
func TestTheCardGoldensForRealOffers(t *testing.T) {
	// set replaces conditions (an empty value deletes one) in the offer; the shop's own site is
	// kettle.example, where the opening of these deals puts it.
	cases := []struct {
		name  string
		offer string
		set   map[string]string
		item  string // the item the pay check names; "" the offer's
		over  int    // an amount the pay check names beyond the offer's price; 0 the price
	}{
		{"ucp-same-host", "ucp", nil, "", 0},
		{"ucp-other-host", "ucp", map[string]string{"refund_policy_url": "https://elsewhere.example/refunds"}, "", 0},
		{"ucp-no-link", "ucp", map[string]string{"refund_policy_url": ""}, "", 0},
		{"ucp-only-delivery", "ucp", map[string]string{"refund_policy_url": "", "delivery_date_shop_text": "by Friday, see kettle.example/help"}, "", 0},
		{"ucp-other-item-too", "ucp", nil, "Pour-over kettle", 0},
		{"ucp-over-the-limit", "ucp", nil, "", 6000},
		// What the shop's own words for the date say: a stamp with an offset, one ending in Z, one with no
		// zone, an invalid stamp (quoted as written), plain text (quoted).
		{"ucp-date-offset", "ucp", map[string]string{"refund_policy_url": "", "delivery_date_shop_text": "2027-01-05T23:30:00-08:00"}, "", 0},
		{"ucp-date-z", "ucp", map[string]string{"refund_policy_url": "", "delivery_date_shop_text": "2027-01-06T07:30:00Z"}, "", 0},
		{"ucp-date-no-zone", "ucp", map[string]string{"refund_policy_url": "", "delivery_date_shop_text": "2027-01-05T23:30:00"}, "", 0},
		{"ucp-date-invalid", "ucp", map[string]string{"refund_policy_url": "", "delivery_date_shop_text": "2027-13-45T23:30:00Z"}, "", 0},
		{"ucp-date-plain", "ucp", map[string]string{"refund_policy_url": "", "delivery_date_shop_text": "in about two weeks"}, "", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join("testdata", "card-golden", c.offer+"-offer.json"))
			require.NoError(t, err)
			var offer map[string]any
			require.NoError(t, json.Unmarshal([]byte(strings.ReplaceAll(string(raw), "coffee.example", "kettle.example")), &offer))
			terms := offer["terms"].(map[string]any)
			cond := terms["conditions"].(map[string]any)
			for k, v := range c.set {
				if v == "" {
					delete(cond, k)
				} else {
					cond[k] = v
				}
			}
			offered, err := json.Marshal(offer)
			require.NoError(t, err)
			id := noLayerAgreedWith(t, func(string) string { return string(offered) })
			item := fmt.Sprint(terms["item"])
			if c.item != "" {
				item = c.item
			}
			amount := fmt.Sprint(terms["price_minor"])
			if c.over != 0 {
				amount = fmt.Sprint(c.over)
			}
			pay := fmt.Sprintf(`{"action":"pay","amount_minor":%s,"authorized_max_minor":%s,"terms":{"item":%q,"price_minor":%v,"currency":"USD"},"payment_ref":"%s"}`,
				amount, amount, item, terms["price_minor"], strings.Repeat("ab", 32))
			out := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, pay))
			card, _ := out["card"].(string)
			require.NotEmpty(t, card, "%v", out)
			assert.NotContains(t, card, "I picked ,", "an empty pick never prints its sentence")
			assert.NotRegexp(t, `I picked\s*[,.]`, card)
			path := filepath.Join("testdata", "card-golden", c.name+".txt")
			if os.Getenv("EB_WRITE_CARD_GOLDEN") != "" {
				require.NoError(t, os.WriteFile(path, []byte(card+"\n"), 0o644))
			}
			want, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, strings.Split(strings.TrimRight(string(want), "\n"), "\n"), strings.Split(card, "\n"))
		})
	}
}

// The cards of four real runs (testdata/card-golden/real: a UCP and an ACP offer, each with the shop's
// refund link on its own host and on another, with the intent and the pay check input as the adapters
// pass them): the whole card, line by line. The first of them printed "I picked , which you didn't
// name." beside a limit reason; an empty pick prints nothing.
func TestTheCardGoldensOfRealRuns(t *testing.T) {
	for _, name := range []string{"ucp-same", "ucp-other", "acp-same", "acp-other"} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join("testdata", "card-golden", "real")
			read := func(kind string) string {
				b, err := os.ReadFile(filepath.Join(dir, name+"-"+kind+".json"))
				require.NoError(t, err)
				return string(b)
			}
			var pay struct {
				Who      map[string]any `json:"who"`
				Recourse map[string]any `json:"recourse"`
			}
			require.NoError(t, json.Unmarshal([]byte(read("check-pay")), &pay))
			// The shop's own site, as the opening names it: the offer's links are on it or elsewhere.
			offer := read("offer")
			opening, err := json.Marshal(map[string]any{"type": "purchase", "who": pay.Who, "recourse": pay.Recourse})
			require.NoError(t, err)
			newV1Side(t)
			offered := dealRun(t, "offer", "--input", writeJSON(t, offer), "--out", filepath.Join(t.TempDir(), "o.json"))
			id := offered["deal_id"].(string)
			intent := dealRun(t, "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, read("intent")), "--opening", writeJSON(t, string(opening)))
			dealRun(t, "agree", offered["offer"].(string), "--admit", sealAdmit(t, "GO"), "--intent", intent["intent"].(string), "--out", filepath.Join(t.TempDir(), "a.json"))
			out := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, read("check-pay")))
			card, _ := out["card"].(string)
			require.NotEmpty(t, card, "%v", out)
			assert.NotRegexp(t, `I picked\s*[,.]`, card, "an empty pick never prints its sentence")
			path := filepath.Join(dir, name+"-card.txt")
			if os.Getenv("EB_WRITE_CARD_GOLDEN") != "" {
				require.NoError(t, os.WriteFile(path, []byte(card+"\n"), 0o644))
			}
			want, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, strings.Split(strings.TrimRight(string(want), "\n"), "\n"), strings.Split(card, "\n"))
		})
	}
}

func TestShopSaidDate(t *testing.T) {
	for in, want := range map[string]string{
		"2027-01-05T23:30:00-08:00":     "Jan 5, 2027",
		"2027-01-06T07:30:00Z":          "Jan 6, 2027 (UTC)",
		"2027-01-05T23:30:00":           "Jan 5, 2027",
		"2027-01-05T23:30:00.250+05:30": "Jan 5, 2027",
		"2027-13-45T23:30:00Z":          "\"\u20682027-13-45T23:30:00Z\u2069\"",
		"by Friday":                     "\"\u2068by Friday\u2069\"",
		"":                              "",
	} {
		assert.Equal(t, want, shopSaidDate(in), in)
	}
}
