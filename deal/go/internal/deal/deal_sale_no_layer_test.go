// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	evidencecli "github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// saleOffer is a seller's offer to a buyer who keeps no records, at price.
func saleOffer(t *testing.T, price int64) string {
	t.Helper()
	in := strings.Replace(retailOffer(price), `"role": "buyer"`, `"role": "seller"`, 1)
	require.Contains(t, in, `"to": null`)
	return in
}

// openSale is a sale to such a buyer, offered and opened.
func openSale(t *testing.T, offer string) string {
	t.Helper()
	dealID := dealRun(t, "offer", "--input", writeJSON(t, offer), "--out", filepath.Join(t.TempDir(), "offer.json"))["deal_id"].(string)
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"sell the lamp"}`), "--opening", writeJSON(t, sellerOpening))
	return dealID
}

// A sale to a buyer who keeps no records is recorded from the offer to the
// page; the type is what is sold, and the offer's role says who sells.
func TestASaleToABuyerWithoutRecords(t *testing.T) {
	newV1Side(t)
	pack := testSellerPack(t)
	approveSelling(t, pack)
	dealID := openSale(t, saleOffer(t, 4000))
	assert.Equal(t, dealRoleSeller, v1Steps(t, dealID)[0].Event.Open.Intent.PartyRole, "from the offer")

	res, err := admitSale(t, dealID, pack)
	require.NoError(t, err, "%v", res)
	assert.Equal(t, "GO", res["verdict"])
	agreed := dealRun(t, "agree", offerOf(t, dealID), "--out", filepath.Join(t.TempDir(), "agreement.json"))
	dealRun(t, "settle", "--deal", dealID, "--received", "4000", "--receive-fee", "0", "--status", "settled", "--payment-ref-type", "x-deal-v1.cash", "--out", filepath.Join(t.TempDir(), "leg.json"))
	page := filepath.Join(t.TempDir(), "page.html")
	report := dealRun(t, "report", "--deal", dealID, "--html", page)
	said, err := json.Marshal([]any{res, agreed, report, dealRun(t, "settlement", "--deal", dealID)})
	require.NoError(t, err)
	assert.Contains(t, string(said), "the other side keeps no signed records of its own, so this record is one-sided")
	for _, buying := range []string{"shopping rules", "place this order", "from the shop", "ordered or paid", "buyer signed nothing"} {
		assert.NotContains(t, string(said), buying)
		assert.NotContains(t, string(pageBootstrapField(t, mustRead(t, page), "approvalNotes")), buying)
	}
}

func TestATypeThatSaysSaleNamesTheRole(t *testing.T) {
	newV1Side(t)
	dealID := dealRun(t, "offer", "--input", writeJSON(t, saleOffer(t, 4000)), "--out", filepath.Join(t.TempDir(), "offer.json"))["deal_id"].(string)
	open := func(from, to string) string {
		return v1Err(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"sell the lamp"}`), "--opening", writeJSON(t, strings.Replace(sellerOpening, from, to, 1)))
	}
	for _, kind := range []string{"sale", "sell", "selling"} {
		got := open(`"purchase"`, `"`+kind+`"`)
		assert.Contains(t, got, "open.type is what is sold")
		assert.Contains(t, got, `"role": "seller"`)
	}
	assert.Contains(t, open(`"purchase"`, `"barter"`), "open.type must be purchase, rental, booking or service")
	assert.Contains(t, v1Err(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"sell the lamp","party_role":"buyer"}`), "--opening", writeJSON(t, sellerOpening)),
		"party_role", "a role that contradicts the offer's")
}

// A refusal on a sale speaks of the sale, to the person and to the agent.
func TestARefusedSaleIsNotCalledAPurchase(t *testing.T) {
	newV1Side(t)
	pack := testSellerPack(t)
	dealID := openSale(t, saleOffer(t, 4000))
	refused := func(id, reason string, in ...string) {
		t.Helper()
		res, err := admitSale(t, id, pack)
		require.Error(t, err)
		assert.Equal(t, reason, res["reason"])
		for _, part := range in {
			assert.Contains(t, err.Error(), part)
		}
		for _, buying := range []string{"retail", "the shop", "shop's"} {
			assert.NotContains(t, err.Error(), buying)
		}
	}
	end := " I haven't agreed to anything."
	pinApprover(t)
	refused(dealID, "You haven't approved the selling rules yet, so I can't accept this order."+end)

	approveSelling(t, pack)
	unpriced := openSale(t, strings.Replace(saleOffer(t, 4000), `"price_minor": 4000, `, "", 1))
	refused(unpriced, "The offer doesn't state the item's price, so your selling rules can't check this order."+end+" I can make the offer again with the price.", "the selling rules read the price")

	nameless := dealRun(t, "offer", "--input", writeJSON(t, saleOffer(t, 4000)), "--out", filepath.Join(t.TempDir(), "offer.json"))["deal_id"].(string)
	dealRun(t, "note", "--deal", nameless, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"sell the lamp"}`), "--opening", writeJSON(t, strings.Replace(sellerOpening, `, "domain": "buyer.example"`, "", 1)))
	_, err := admitSale(t, nameless, pack)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "names the buyer by no identifier")
	assert.Contains(t, err.Error(), "the buyer's domain, email, phone or profile id")

	dealRun(t, "pack", "withdraw", "--pack", pack)
	refused(dealID, "Your approval of the selling rules is no longer in force, so I can't accept this order. To use these rules again, approve them again."+end)
	assert.ErrorIs(t, err, evidencecli.ErrInput)
}

// The deal skill's example for such a sale runs as written.
func TestTheSkillsSaleToABuyerWithoutRecordsRuns(t *testing.T) {
	guide := string(mustRead(t, filepath.Join("..", "..", "..", "..", "skills", "deal", "references", "sale.md")))
	_, guide, _ = strings.Cut(guide, "### A buyer who keeps no records")
	_, guide, _ = strings.Cut(guide, "```sh\n")
	commands, _, found := strings.Cut(guide, "```")
	require.True(t, found)
	newV1Side(t)
	pack := testSellerPack(t)
	approveSelling(t, pack)
	dir := t.TempDir()
	files := map[string]string{
		"OFFER.json": writeJSON(t, saleOffer(t, 4000)), "SAID.json": writeJSON(t, `{"verbatim": "sell the lamp"}`), "OPENING.json": writeJSON(t, sellerOpening),
		"PACK": pack, "offer.json": filepath.Join(dir, "offer.json"), "agreement.json": filepath.Join(dir, "agreement.json"), "PAGE.html": filepath.Join(dir, "page.html"),
	}
	for _, line := range strings.Split(strings.TrimSpace(commands), "\n") {
		args := strings.Fields(line)[1:]
		for i, a := range args {
			if f, ok := files[a]; ok {
				args[i] = f
			}
		}
		out, err := invoke(t, "", args...)
		require.NoError(t, err, "%s\n%s", line, out)
		if args[3] == "offer" {
			var res map[string]string
			_ = json.Unmarshal([]byte(out), &res)
			files["ID"], files["OFFER"] = res["deal_id"], res["offer"]
			require.NotEmpty(t, files["ID"], out)
		}
	}
	assert.FileExists(t, files["PAGE.html"])
}
