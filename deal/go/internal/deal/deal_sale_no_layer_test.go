// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/engine/go/admission"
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
	dealRun(t, "settle", "--deal", dealID, "--received", "1000", "--receive-fee", "0", "--status", "settled", "--payment-ref-type", "x-deal-v1.cash", "--out", filepath.Join(t.TempDir(), "leg.json"))
	page := filepath.Join(t.TempDir(), "page.html")
	report := dealRun(t, "report", "--deal", dealID, "--html", page)
	said, err := json.Marshal([]any{res, agreed, report, dealRun(t, "settlement", "--deal", dealID)})
	require.NoError(t, err)
	assert.Contains(t, string(said), "the other side keeps no signed records of its own, so this record is one-sided")
	assert.Contains(t, string(mustRead(t, page)), "No signed records from the buyer are part of this sale")
	for _, buying := range []string{"shopping rules", "place this order", "from the shop", "ordered or paid", "buyer signed nothing"} {
		assert.NotContains(t, string(said), buying)
		assert.NotContains(t, string(pageBootstrapField(t, mustRead(t, page), "approvalNotes")), buying)
	}
}

// Every sentence of a stopped sale is the sale's own, those a test can't
// bring about without breaking a store included.
func TestEachSellingSentenceStandsForItsEntry(t *testing.T) {
	p, err := admission.Load(mustRead(t, testSellerPack(t)))
	require.NoError(t, err)
	for _, key := range []string{"record_unreadable", "deny_unreadable", "answered_no", "no_approver", "unpayable_pin"} {
		plain, w := keyWords(evidencecli.BuiltinWording(), packKey(p, "retail.refused."+key))
		said := w.Line(plain, nil)
		assert.Contains(t, said, "accept", key)
		for _, buying := range []string{"shopping", "place", "shop"} {
			assert.NotContains(t, said, buying, key)
		}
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
	end := " No agreement of yours was recorded."
	pinApprover(t)
	refused(dealID, "You haven't approved the selling rules yet, so I can't accept this order."+end)

	approveSelling(t, pack)
	unpriced := openSale(t, strings.Replace(saleOffer(t, 4000), `"price_minor": 4000, `, "", 1))
	refused(unpriced, "The offer doesn't state the item's price, so your selling rules can't check this order."+end+" I can make the offer again once you tell me the price.", "the selling rules read the price")

	nameless := dealRun(t, "offer", "--input", writeJSON(t, saleOffer(t, 4000)), "--out", filepath.Join(t.TempDir(), "offer.json"))["deal_id"].(string)
	dealRun(t, "note", "--deal", nameless, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"sell the lamp"}`), "--opening", writeJSON(t, strings.Replace(sellerOpening, `, "domain": "buyer.example"`, "", 1)))
	_, err := admitSale(t, nameless, pack)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "names the buyer by no identifier")
	assert.Contains(t, err.Error(), "the buyer's domain, email, phone or profile id")

	dealRun(t, "pack", "deny", "--domain", "buyer.example")
	refused(dealID, "This buyer is on your list of who not to deal with, so I can't accept this order."+end)
}

// Each stop after the rules were approved, on a sale and word for word as
// before on a purchase: what the person hears and what the agent reads.
func TestAStoppedSaleAndPurchaseEachInTheirWords(t *testing.T) {
	type words struct{ reason, agent string }
	for name, tc := range map[string]struct {
		stop           func(t *testing.T, pack, dealID string)
		sale, purchase words
	}{
		"the approval withdrawn": {func(t *testing.T, pack, _ string) { dealRun(t, "pack", "withdraw", "--pack", pack) },
			words{"Your approval of the selling rules is no longer in force, so I can't accept this order. To use these rules again, approve them again. No agreement of yours was recorded.", "(or withdrew it): run `deal pack approve --pack PACK`"},
			words{"Your approval of the shopping rules is no longer in force, so I can't place this order. To use these rules again, approve them again. Nothing was ordered or paid.", "(or withdrew it): run `deal pack approve --pack PACK`"}},
		"a program that checks set up wrong": {func(t *testing.T, _, _ string) {
			stub := homeStub(t, "capsulectl-actionstate", "echo '{}'")
			trustRoots(t, filepath.Dir(stub))
			pinChecker(t, map[string]any{"command": []string{stub, "check-plugin"}, "protocol": evidencecli.CheckProtocol, "approver_keys": sessionPinOf(t).ApproverKeys})
		},
			words{"I can't accept this order. The program that checks your rules isn't set up correctly. The fix is one step you run yourself. Ask me to show it to you. When it's done, ask me to try this order again. No agreement of yours was recorded.", "no sale can be admitted"},
			words{"I can't place this order. The program that checks your rules isn't set up correctly, so every payment would be stopped. The fix is one step you run yourself. Ask me to show it to you. When it's done, ask me to try this order again. Nothing was ordered or paid.", "no order can be paid"}},
	} {
		for side, run := range map[string]struct {
			want words
			pack string
			open func() string
		}{
			"sale":     {tc.sale, testSellerPack(t), func() string { return openSale(t, saleOffer(t, 4000)) }},
			"purchase": {tc.purchase, retailPackPath(t), func() string { return packDeal(t, 4000, 5000, v1Opening) }},
		} {
			t.Run(name+", "+side, func(t *testing.T) {
				newV1Side(t)
				if side == "sale" {
					approveSelling(t, run.pack)
				} else {
					approvedRetail(t)
				}
				dealID := run.open()
				tc.stop(t, run.pack, dealID)
				res, err := admitSale(t, dealID, run.pack)
				require.ErrorIs(t, err, evidencecli.ErrRefused)
				assert.Equal(t, run.want.reason, res["reason"])
				assert.Contains(t, err.Error(), run.want.agent)
			})
		}
	}
}

// After the agreement a purchase still stops when its approval ends, and the
// agent is told not to order again; a sale is decided and goes on, whatever
// happened to the rules since.
func TestOnlyAnAgreedPurchaseStopsWhenItsRulesEnd(t *testing.T) {
	agreed := func(t *testing.T, dealID, pack string) {
		dealRun(t, "admit", "--deal", dealID, "--pack", pack)
		dealRun(t, "agree", offerOf(t, dealID), "--out", filepath.Join(t.TempDir(), "agreement.json"))
	}
	for name, end := range map[string]func(t *testing.T, pack, domain string){
		"withdrawn": func(t *testing.T, pack, _ string) { dealRun(t, "pack", "withdraw", "--pack", pack) },
		"denied":    func(t *testing.T, _, domain string) { dealRun(t, "pack", "deny", "--domain", domain) },
	} {
		t.Run(name+", sale", func(t *testing.T) {
			newV1Side(t)
			pack := testSellerPack(t)
			approveSelling(t, pack)
			dealID := openSale(t, saleOffer(t, 4000))
			agreed(t, dealID, pack)
			end(t, pack, "buyer.example")
			res, err := admitSale(t, dealID, pack)
			require.ErrorIs(t, err, evidencecli.ErrInput)
			assert.Contains(t, err.Error(), "is already agreed")
			assert.NotContains(t, res, "reason")
			dealRun(t, "settle", "--deal", dealID, "--received", "4000", "--receive-fee", "0", "--status", "settled", "--payment-ref-type", "x-deal-v1.cash",
				"--out", filepath.Join(t.TempDir(), "settled.json"))
		})
		t.Run(name+", purchase", func(t *testing.T) {
			newV1Side(t)
			approvedRetail(t)
			dealID := packDeal(t, 4000, 5000, v1Opening)
			agreed(t, dealID, retailPackPath(t))
			end(t, retailPackPath(t), "kettle.example")
			res, err := admitSale(t, dealID, retailPackPath(t))
			require.ErrorIs(t, err, evidencecli.ErrRefused)
			assert.Contains(t, err.Error(), "the deal is already agreed: pay nothing, start no second deal for this order, and tell the person")
			assert.Contains(t, res["reason"], "Nothing was paid.")
		})
	}
}

// An agreement a stopped run appended but did not record counts as made: the
// agent is never told to start a second deal for it.
func TestAStoppedAgreementCountsAsMade(t *testing.T) {
	for side, run := range map[string]struct{ pack, said string }{
		"sale":     {testSellerPack(t), "is already agreed"},
		"purchase": {retailPackPath(t), "start no second deal for this order"},
	} {
		t.Run(side, func(t *testing.T) {
			newV1Side(t)
			var dealID string
			if side == "sale" {
				approveSelling(t, run.pack)
				dealID = openSale(t, saleOffer(t, 4000))
			} else {
				approvedRetail(t)
				dealID = packDeal(t, 4000, 5000, v1Opening)
			}
			dealRun(t, "admit", "--deal", dealID, "--pack", run.pack)
			dealRun(t, "agree", offerOf(t, dealID), "--out", filepath.Join(t.TempDir(), "agreement.json"))
			dealRun(t, "pack", "withdraw", "--pack", run.pack)
			withSession(t, func(s *dealSession) {
				_, err := s.db.ExecContext(t.Context(), `UPDATE deal_v1 SET own_agreement_id='', own_agreement_digest='' WHERE deal_id=?`, dealID)
				require.NoError(t, err)
				_, err = s.db.ExecContext(t.Context(), `UPDATE deal_versions SET state='agreeing' WHERE deal_id=?`, dealID)
				require.NoError(t, err)
			})
			_, err := admitSale(t, dealID, run.pack)
			require.Error(t, err)
			assert.Contains(t, err.Error(), run.said)

			rules, err := admission.Load(mustRead(t, run.pack))
			require.NoError(t, err)
			for name, edit := range map[string]func(out map[string]any){"another decision": nil, "one under these rules": func(out map[string]any) {
				out["pack"] = map[string]any{"id": rules.ID, "digest": rules.Digest}
				out["admit"].(map[string]any)["pack_digest"] = rules.Digest
			}} {
				out, err := invoke(t, "", "--profile", "deal", "deal", "admit", "--deal", dealID, "--input", engineOutput(t, "GO", true, edit))
				require.ErrorIs(t, err, evidencecli.ErrInput, name)
				assert.Contains(t, err.Error(), "is already agreed", name)
				assert.NotContains(t, out, "decided nothing", name)
			}

			// Nor when the deal can't be read.
			p, err := evidencecli.LoadProfile("deal")
			require.NoError(t, err)
			p.ReadOnly = true
			require.NoError(t, evidencecli.SaveProfile(p, true))
			brought := engineOutput(t, "GO", true, func(out map[string]any) {
				out["pack"] = map[string]any{"id": rules.ID, "digest": rules.Digest}
				out["admit"].(map[string]any)["pack_digest"] = rules.Digest
			})
			out, err := invoke(t, "", "--profile", "deal", "deal", "admit", "--deal", dealID, "--input", brought)
			require.ErrorIs(t, err, evidencecli.ErrReadOnlyCLL)
			assert.NotContains(t, out, "decided nothing")
			path, err := evidencecli.ProfilePath("deal")
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(path, []byte("no profile"), 0o600))
			out, err = invoke(t, "", "--profile", "deal", "deal", "admit", "--deal", dealID, "--input", brought)
			require.ErrorIs(t, err, evidencecli.ErrRefused)
			assert.NotContains(t, out, "decided nothing")
		})
	}
}

// A yes in chat to the selling rules is the seller's, in every copy.
func TestAChatYesToSellingRulesIsTheSellers(t *testing.T) {
	newV1Side(t)
	pack := testSellerPack(t)
	dealRun(t, "pack", "approve", "--pack", pack, "--chat-yes", "yes", "--under-missed", "10", "--under-no-card", "1000", "--under-card", "10000")
	dealID := openSale(t, saleOffer(t, 4000))
	dealRun(t, "admit", "--deal", dealID, "--pack", pack)
	dealRun(t, "agree", offerOf(t, dealID), "--out", filepath.Join(t.TempDir(), "agreement.json"))
	assert.Contains(t, dealRun(t, "report", "--deal", dealID)["rules_approval_note"], "You approved these rules in chat on ")
	shared := dealRun(t, "report", "--deal", dealID, "--share", "counterparty", "--to", "A Buyer", "--out", filepath.Join(t.TempDir(), "copy.json"))
	assert.Contains(t, shared["rules_approval_note"], "The seller's agent recorded that the seller approved these rules in chat on ")
	assert.Contains(t, shared["rules_approval_note"], "The seller did not sign this approval.")
}

// Agreeing and admitting by hand name the selling rules too.
func TestTheSellingRulesAreNamedWhereverASaleStops(t *testing.T) {
	newV1Side(t)
	pack := testSellerPack(t)
	approveSelling(t, pack)
	rules, err := admission.Load(mustRead(t, pack))
	require.NoError(t, err)
	input := engineOutput(t, "GO", true, func(out map[string]any) {
		out["pack"] = map[string]any{"id": rules.ID, "digest": rules.Digest}
		out["admit"].(map[string]any)["pack_digest"] = rules.Digest
	})
	dealID := openSale(t, saleOffer(t, 4000))
	out, err := invoke(t, "", "--profile", "deal", "deal", "admit", "--deal", "deal-0123456789abcdef", "--input", input)
	require.ErrorIs(t, err, evidencecli.ErrInput)
	assert.NotContains(t, out, "decided nothing", "no such deal")
	out, err = invoke(t, "", "--profile", "deal", "deal", "admit", "--deal", dealID, "--input", input)
	require.ErrorIs(t, err, evidencecli.ErrRefused)
	assert.Contains(t, err.Error(), "under the selling rules pack")
	assert.Contains(t, out, "I tried to check this order against your selling rules in the wrong way, so this try decided nothing.")
	dealRun(t, "admit", "--deal", dealID, "--pack", pack)
	withdrawn := dealRun(t, "pack", "withdraw", "--pack", pack)
	assert.Equal(t, "I accept no new orders until you approve your selling rules again. Orders you already agreed to stay agreed: delivery and payment go on.", withdrawn["say"])
	_, err = invoke(t, "", "--profile", "deal", "deal", "agree", offerOf(t, dealID), "--out", filepath.Join(t.TempDir(), "agreement.json"))
	require.ErrorIs(t, err, evidencecli.ErrRefused)
	assert.Contains(t, err.Error(), "the person withdrew the selling rules this deal was admitted under")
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
	t.Chdir(t.TempDir())
	for name, text := range map[string]string{"OFFER.json": saleOffer(t, 4000), "SAID.json": `{"verbatim": "sell the lamp"}`, "OPENING.json": sellerOpening} {
		require.NoError(t, os.WriteFile(name, []byte(text), 0o600))
	}
	files := map[string]string{"PACK": pack}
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
	assert.FileExists(t, "PAGE.html")
}
