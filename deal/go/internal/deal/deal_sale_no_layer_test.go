// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	aacbundle "github.com/action-state-group/agent-action-capsule/go/bundle"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/actionstate/engine/go/admission"
	evidencecli "github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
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
		assert.NotContains(t, string(pageBootstrapData(t, mustRead(t, page))), buying)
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
	t.Run("under rules", func(t *testing.T) { runSkillsSale(t, true) })
	t.Run("never shown any", func(t *testing.T) { runSkillsSale(t, false) })
}

func runSkillsSale(t *testing.T, rules bool) {
	t.Helper()
	guide := string(mustRead(t, filepath.Join("..", "..", "..", "..", "skills", "deal", "references", "sale.md")))
	_, guide, _ = strings.Cut(guide, "### A buyer who keeps no records")
	_, guide, _ = strings.Cut(guide, "```sh\n")
	commands, _, found := strings.Cut(guide, "```")
	require.True(t, found)
	newV1Side(t)
	pack := testSellerPack(t)
	if rules {
		approveSelling(t, pack)
	}
	t.Chdir(t.TempDir())
	for name, text := range map[string]string{"OFFER.json": saleOffer(t, 4000), "SAID.json": `{"verbatim": "sell the lamp"}`, "OPENING.json": sellerOpening} {
		require.NoError(t, os.WriteFile(name, []byte(text), 0o600))
	}
	files := map[string]string{"PACK": pack}
	for _, line := range strings.Split(strings.TrimSpace(commands), "\n") {
		args := strings.Fields(line)[1:]
		if !rules && args[3] == "admit" {
			continue // as the guide says
		}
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
	assert.FileExists(t, "agreement.json")
	dealRun(t, "report", "--deal", files["ID"], "--html", "PAGE.html")
	assert.FileExists(t, "PAGE.html")
}

// ruleless is a sale to a buyer without records by a person who was never
// shown selling rules, agreed.
func ruleless(t *testing.T) string {
	t.Helper()
	newV1Side(t)
	dealID := openSale(t, saleOffer(t, 4000))
	res := dealRun(t, "agree", offerOf(t, dealID), "--out", filepath.Join(t.TempDir(), "agreement.json"))
	assert.Equal(t, noRulesRun, res["selling_rules"])
	assert.Equal(t, noRulesSaid, res["selling_rules_note"])
	return dealID
}

// The empty pack is in the packs' own form: it names no row and no currency, and
// only that keeps the engine from reading it.
func TestTheEmptyPackIsOne(t *testing.T) {
	_, err := admission.Load(noRulesPack)
	require.Error(t, err)
	assert.Equal(t, "admission pack "+noRulesPackID+": accept must name at least one currency\nrows must not be empty", err.Error())
	var doc struct {
		PackID string `json:"pack_id"`
		Tiers  []struct {
			ID string `json:"id"`
		} `json:"tiers"`
	}
	require.NoError(t, json.Unmarshal(noRulesPack, &doc))
	require.Len(t, doc.Tiers, 1)
	assert.Equal(t, []string{noRulesPackID, noRulesTier}, []string{doc.PackID, doc.Tiers[0].ID})
}

// Every copy of a sale without rules says so, in the sealed report and on its
// page, and nothing calls it admitted.
func TestEveryCopyOfASaleWithoutRulesSaysSo(t *testing.T) {
	dealID := ruleless(t)
	tickCovering(t)
	own := dealRun(t, "report", "--deal", dealID)
	assert.Equal(t, noRulesRun, own["selling_rules"])
	page := filepath.Join(t.TempDir(), "page.html")
	dealRun(t, "report", "--deal", dealID, "--html", page)
	assert.Contains(t, string(pageBootstrapField(t, mustRead(t, page), "approvalNotes")), noRulesSaid)
	for _, share := range []string{"keep", "counterparty", "audit"} {
		bundle, html := filepath.Join(t.TempDir(), "copy.json"), filepath.Join(t.TempDir(), "copy.html")
		args := []string{"report", "--deal", dealID, "--bundle", bundle}
		if share != "keep" {
			args = append(args, "--share", share, "--to", "A Reader")
		}
		out, err := invoke(t, "", append([]string{"--profile", "deal", "deal"}, args...)...)
		require.NoError(t, err, "%s: %s", share, out)
		raw := mustRead(t, bundle)
		var b map[string]any
		require.NoError(t, json.Unmarshal(raw, &b))
		assert.True(t, reportSaysNoRules(b), share)
		assert.Contains(t, string(raw), `"selling_rules_note":"`+noRulesSaid+`"`, share)
		assert.NotContains(t, string(raw), noRulesDigest, "the decision itself travels in no copy")
		drawn, err := v1ReportPage(testContext(t), raw, "verify", nil, "", nil, false, false, nil, false, nil)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(html, drawn, 0o600))
		assert.Contains(t, string(pageBootstrapField(t, drawn, "approvalNotes")), noRulesSaid, share)
		verified, err := invokeShipped(t, "verify", "--bundle", bundle)
		assert.Contains(t, verified, `"selling_rules":"`+noRulesRun+`"`, "%s: %v", share, err)
		var said struct {
			Say string `json:"say"`
		}
		require.NoError(t, json.NewDecoder(strings.NewReader(verified)).Decode(&said))
		assert.Contains(t, said.Say, noRulesSaid, share)
		for _, rules := range []string{"admitted", "allowed by your"} {
			assert.NotContains(t, out+verified, rules, share)
		}
	}
	// A sale under rules says nothing of it.
	pack := testSellerPack(t)
	approveSelling(t, pack)
	under := openSale(t, saleOffer(t, 4100))
	_, err := admitSale(t, under, pack)
	require.NoError(t, err)
	assert.NotContains(t, dealRun(t, "agree", offerOf(t, under), "--out", filepath.Join(t.TempDir(), "a.json")), "selling_rules")
	tickCovering(t)
	report := dealRun(t, "report", "--deal", under)
	assert.NotContains(t, report, "selling_rules")
	assert.Equal(t, map[string]any{}, report["report"].(map[string]any)["report"])
}

// A later version may say something else of the selling rules. This one then
// says that it can't check the copy, never that it is checked. A report that
// says nothing of them is read as ever.
func TestACopyThatSaysSomethingElseOfTheRulesIsNotChecked(t *testing.T) {
	type text = map[string]any
	note := text{"selling_rules_note": noRulesSaid}
	for _, side := range []struct {
		name string
		deal func(*testing.T) string
		read map[string][]text
	}{
		{"a sale", ruleless, map[string][]text{
			"VALID":      {{}, {"selling_rules": noRulesRun}, {"selling_rules": noRulesRun, "selling_rules_note": noRulesSaid}},
			"INCOMPLETE": {{"selling_rules": "some_run"}, {"selling_rules": nil}, {"selling_rules": true}, note},
		}},
		{"a purchase", func(t *testing.T) string {
			approvedRetail(t)
			dealID := packDeal(t, 4000, 5000, v1Opening)
			dealRun(t, "admit", "--deal", dealID, "--pack", retailPackPath(t))
			dealRun(t, "agree", offerOf(t, dealID), "--out", filepath.Join(t.TempDir(), "a.json"))
			return dealID
		}, map[string][]text{
			"VALID":      {{}},
			"INCOMPLETE": {{"selling_rules": noRulesRun, "selling_rules_note": noRulesSaid}, {"selling_rules": "some_run"}, note},
		}},
	} {
		t.Run(side.name, func(t *testing.T) {
			dealID := side.deal(t)
			tickCovering(t)
			for want, texts := range side.read {
				for _, said := range texts {
					copied := copyThatSays(t, dealID, said)
					value, err := evidencecli.DecodeBundleJSON(copied)
					require.NoError(t, err)
					verdict, _, _, err := dealAssess(value)
					require.NoError(t, err)
					assert.Equal(t, want, verdict, "%v", said)
					if want == "VALID" {
						continue
					}
					file := filepath.Join(t.TempDir(), "copy.json")
					require.NoError(t, os.WriteFile(file, copied, 0o600))
					out, err := invokeShipped(t, "verify", "--bundle", file)
					require.Error(t, err)
					if side.name == "a purchase" {
						assert.Contains(t, out, rulesOnAPurchase)
						assert.NotContains(t, out, "update capsulectl", "no update helps")
					} else {
						assert.Contains(t, out, "holds a value this version does not know (selling_rules")
						assert.Contains(t, out, rulesNotTold)
					}
					assert.NotContains(t, out, `"`+noRulesSaid+`"`)
				}
			}
		})
	}
}

// Another unknown value in the same report doesn't hide what is said of the
// rules, and a broken report stays broken.
func TestAnotherUnknownValueDoesNotHideTheRules(t *testing.T) {
	dealID := ruleless(t)
	tickCovering(t)
	value, err := evidencecli.DecodeBundleJSON(copyThatSays(t, dealID, map[string]any{"selling_rules": "some_run"}))
	require.NoError(t, err)
	//nolint:antislop // dealV1ReportVerifier is the seam the report rule keeps for tests; this version signs no report with an unknown rows_state
	t.Cleanup(func() { dealV1ReportVerifier = verifyV1Report })
	for _, c := range []struct {
		err    error
		status string
	}{{&xdealv1.UnknownValueError{Field: "rows_state", Value: "partly", Refusal: io.EOF}, "incomplete"}, {io.EOF, "fail"}} {
		//nolint:antislop // the same seam
		dealV1ReportVerifier = func([]byte, []byte) error { return c.err }
		entry := DealReportEntry(value, aacbundle.VerificationResult{})
		assert.Equal(t, c.status, entry["status"], "%v", entry)
		if c.status == "incomplete" {
			assert.Contains(t, entry["note"], "rows_state")
			assert.Contains(t, entry["note"], rulesNotTold)
		}
	}
}

// copyThatSays is a counterparty's copy of the deal whose sealed report says
// text, which this version's own writer would refuse to write.
func copyThatSays(t *testing.T, dealID string, text map[string]any) (copied []byte) {
	t.Helper()
	withSession(t, func(s *dealSession) {
		ctx := testContext(t)
		d, err := s.v1DealOf(ctx, dealID)
		require.NoError(t, err)
		at := evidencecli.Clock().UTC().Truncate(time.Second)
		prov := &xdealv1.StatusProvider{Shelf: s.shelf, OfferPair: s.sentOfferPair}
		snap, err := prov.ReportSnapshot(ctx, d.OwnLogID, xdealv1.ReportCopy{Audience: dealprofile.AudienceCounterparty, Nonce: strings.Repeat("ab", 32),
			AsOf: at.Format("2006-01-02T15:04:05Z")})
		require.NoError(t, err)
		pair, digest, err := s.sealV1Report(s.p, snap.Report, at)
		require.NoError(t, err)
		made, err := s.v1ReportBundle(ctx, d.OwnLogID, snap, pair, digest, nil, nil, false)
		require.NoError(t, err)
		snap.Report.Text = text
		pair, digest, err = s.sealV1Report(s.p, snap.Report, at)
		require.NoError(t, err)
		value, err := evidencecli.DecodeBundleJSON(made)
		require.NoError(t, err)
		exts := value["extensions"].(map[string]any)
		exts[DealReportExtension] = json.RawMessage(pair)
		exts[DealProfileV1].(map[string]any)[DealReportPointer] = digest
		copied, err = json.Marshal(value)
		require.NoError(t, err)
	})
	return copied
}

// The agreement printed for sending keeps its form, and the sentence goes
// beside it.
func TestAPrintedAgreementWithoutRulesSaysSoBesideIt(t *testing.T) {
	newV1Side(t)
	dealID := openSale(t, saleOffer(t, 4000))
	c := testCommand()
	var out, errs bytes.Buffer
	c.SetOut(&out)
	c.SetErr(&errs)
	c.SetArgs([]string{"--profile", "deal", "deal", "agree", offerOf(t, dealID)})
	require.NoError(t, c.ExecuteContext(testContext(t)))
	assert.NotContains(t, out.String(), "selling_rules")
	assert.Contains(t, errs.String(), noRulesSaid)
}

// Selling rules in any state end this way, each with its one step; also for a
// sale a stopped run had already decided.
func TestSellingRulesInAnyStateEndTheSaleWithoutRules(t *testing.T) {
	show := func(t *testing.T, pack string) {
		res := dealRun(t, "pack", "approve", "--pack", pack, "--show-card")
		assert.NotContains(t, res, "approval")
	}
	for name, tc := range map[string]struct {
		rules  func(t *testing.T, pack string)
		person string
		step   string
	}{
		"shown in chat": {show, "You have seen the selling rules but haven't answered yet", "show them the rules again"},
		"a signed answer asked for": {func(t *testing.T, pack string) {
			pinApprover(t)
			_, err := invoke(t, "", "--profile", "deal", "deal", "pack", "approve", "--pack", pack)
			require.ErrorIs(t, err, evidencecli.ErrPaused)
		}, "You have seen the selling rules but haven't answered yet", "ask for their answer"},
		"withdrawn": {func(t *testing.T, pack string) {
			approveSelling(t, pack)
			dealRun(t, "pack", "withdraw", "--pack", pack)
		}, "no longer in force", "have them answer it"},
		"approved": {approveSelling, "", "deal admit"},
	} {
		for _, stopped := range []bool{false, true} {
			t.Run(name+map[bool]string{true: ", after a stopped run"}[stopped], func(t *testing.T) {
				newV1Side(t)
				dealID := openSale(t, saleOffer(t, 4000))
				var admit string
				if stopped {
					offer := offerOf(t, dealID)
					withSession(t, func(s *dealSession) {
						require.NoError(t, s.admitWithoutRules(testContext(t), offer, ""))
						var err error
						admit, _, err = s.boundAdmit(testContext(t), dealID)
						require.NoError(t, err)
						require.NotEmpty(t, admit)
					})
				}
				tc.rules(t, testSellerPack(t))
				agree := []string{"agree", offerOf(t, dealID), "--out", filepath.Join(t.TempDir(), "agreement.json")}
				for _, args := range [][]string{agree, append(slices.Clone(agree), "--admit", admit)} {
					if args[len(args)-1] == "" {
						continue
					}
					out, err := invoke(t, "", append([]string{"--profile", "deal", "deal"}, args...)...)
					require.Error(t, err)
					assert.Contains(t, err.Error(), tc.step)
					if stopped {
						assert.Contains(t, err.Error(), "make a new offer")
						assert.NotContains(t, out, "I check this order under them", "this deal has its decision")
					}
					if tc.person != "" {
						var refusal struct {
							Reason string `json:"reason"`
						}
						said := json.NewDecoder(strings.NewReader(out))
						require.NoError(t, said.Decode(&refusal), out)
						assert.Contains(t, refusal.Reason, tc.person)
						assert.ErrorIs(t, said.Decode(&struct{}{}), io.EOF, "one result object: %s", out)
						assert.Contains(t, out, "No agreement of yours was recorded.")
					}
					assert.NotContains(t, out, noRulesSaid)
				}
				withSession(t, func(s *dealSession) {
					d, err := s.v1DealOf(testContext(t), dealID)
					require.NoError(t, err)
					assert.Empty(t, d.OwnAgreementID)
				})
			})
		}
	}
	t.Run("asked again and approved", func(t *testing.T) {
		newV1Side(t)
		pack := testSellerPack(t)
		show(t, pack)
		show(t, pack)
		withSession(t, func(s *dealSession) {
			checker, err := s.packChecker(testContext(t))
			require.NoError(t, err)
			entries, err := s.packEntries(testContext(t), checker)
			require.NoError(t, err)
			assert.Len(t, entries, 1, "noted once")
		})
		dealID := openSale(t, saleOffer(t, 4000))
		require.Error(t, dealRunErr(t, "agree", offerOf(t, dealID), "--out", filepath.Join(t.TempDir(), "a.json")))
		approveSelling(t, pack)
		_, err := admitSale(t, dealID, pack)
		require.NoError(t, err)
		assert.NotContains(t, dealRun(t, "agree", offerOf(t, dealID), "--out", filepath.Join(t.TempDir(), "a.json")), "selling_rules")
	})
	t.Run("a log that can't be read", func(t *testing.T) {
		newV1Side(t)
		dealID := openSale(t, saleOffer(t, 4000))
		dealRun(t, "pack", "deny", "--domain", "other.example")
		entry := checkLogCapsules(t)[0]
		withSession(t, func(s *dealSession) {
			_, err := s.db.ExecContext(testContext(t), `DELETE FROM capsule_store_artifacts WHERE capsule_id = ?`, entry.ID)
			require.NoError(t, err)
		})
		out, err := invoke(t, "", "--profile", "deal", "deal", "agree", offerOf(t, dealID), "--out", filepath.Join(t.TempDir(), "a.json"))
		require.ErrorIs(t, err, evidencecli.ErrRefused)
		assert.Contains(t, out, "can't be read, so I can't accept this order")
	})
	// A run that stopped between deciding and agreeing goes on with the same
	// decision.
	t.Run("a stopped run goes on", func(t *testing.T) {
		newV1Side(t)
		dealID := openSale(t, saleOffer(t, 4000))
		offer := offerOf(t, dealID)
		withSession(t, func(s *dealSession) {
			require.NoError(t, s.admitWithoutRules(testContext(t), offer, ""))
			first, _, err := s.boundAdmit(testContext(t), dealID)
			require.NoError(t, err)
			require.NoError(t, s.admitWithoutRules(testContext(t), offer, first))
			again, _, err := s.boundAdmit(testContext(t), dealID)
			require.NoError(t, err)
			assert.Equal(t, first, again)
		})
		assert.Equal(t, noRulesRun, dealRun(t, "agree", offerOf(t, dealID), "--out", filepath.Join(t.TempDir(), "a.json"))["selling_rules"])
	})
}

// The buyer is still compared with the person's deny list, so they have to be
// named by something it can be compared with.
func TestASaleWithoutRulesKeepsTheDenyList(t *testing.T) {
	newV1Side(t)
	dealRun(t, "pack", "deny", "--domain", "buyer.example")
	dealID := openSale(t, saleOffer(t, 4000))
	out, err := invoke(t, "", "--profile", "deal", "deal", "agree", offerOf(t, dealID), "--out", filepath.Join(t.TempDir(), "a.json"))
	require.ErrorIs(t, err, evidencecli.ErrRefused)
	assert.Contains(t, out, "This buyer is on your list of who not to deal with")

	nameless := dealRun(t, "offer", "--input", writeJSON(t, saleOffer(t, 4100)), "--out", filepath.Join(t.TempDir(), "offer.json"))["deal_id"].(string)
	dealRun(t, "note", "--deal", nameless, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"sell the lamp"}`), "--opening", writeJSON(t, strings.Replace(sellerOpening, `, "domain": "buyer.example"`, "", 1)))
	assert.ErrorContains(t, dealRunErr(t, "agree", offerOf(t, nameless), "--out", filepath.Join(t.TempDir(), "b.json")), "names the buyer by no identifier")
}

// No purchase takes this way: not by an output that names the empty pack, not
// by citing another deal's decision, and not by calling the person the seller.
func TestAPurchaseCantTakeTheSellersWay(t *testing.T) {
	sale := ruleless(t)
	var cited string
	withSession(t, func(s *dealSession) {
		var err error
		cited, _, err = s.boundAdmit(testContext(t), sale)
		require.NoError(t, err)
	})
	buy := dealRun(t, "offer", "--input", writeJSON(t, retailOffer(4000)), "--out", filepath.Join(t.TempDir(), "offer.json"))["deal_id"].(string)
	a := filepath.Join(t.TempDir(), "a.json")
	assert.ErrorContains(t, dealRunErr(t, "agree", offerOf(t, buy), "--out", a), "admission decision")
	assert.ErrorContains(t, dealRunErr(t, "agree", offerOf(t, buy), "--admit", cited, "--out", a), "`deal agree` alone makes that decision")
	input := writeJSON(t, `{"verdict":"GO","tier":"no-rules","rows":[],"card_received":false,"admits_deal":true,"pack":{"id":"mine/rules/1.0.0","digest":"`+noRulesDigest+`"},
		"admit":{"outcome":"GO","tier":"no-rules","rows":[],"asks":[],"answers":[],"pack_digest":"`+noRulesDigest+`","card_digest":null,"nonce":"`+strings.Repeat("ab", 32)+`"}}`)
	second := openSale(t, saleOffer(t, 4200))
	for _, dealID := range []string{buy, second} {
		assert.ErrorContains(t, dealRunErr(t, "admit", "--deal", dealID, "--input", input), "`deal agree` alone makes that decision")
	}

	// Bound by other means than this command, it still decides no purchase and no
	// sale to a buyer with records.
	keyed := dealRun(t, "offer", "--input", writeJSON(t, strings.Replace(saleOffer(t, 4300), `"to": null`, `"to": "`+strings.Repeat("ab", 32)+`"`, 1)), "--out", filepath.Join(t.TempDir(), "offer.json"))["deal_id"].(string)
	for _, dealID := range []string{buy, keyed} {
		withSession(t, func(s *dealSession) {
			a, err := noRulesDecision(nil)
			require.NoError(t, err)
			st, err := s.dealStore(testContext(t))
			require.NoError(t, err)
			_, err = st.Admit(testContext(t), dealID, a)
			require.NoError(t, err)
		})
		assert.ErrorContains(t, dealRunErr(t, "agree", offerOf(t, dealID), "--out", a), "only a sale to a buyer who keeps no records is decided so")
	}

	// Calling the person the seller gets an agreement, and nothing can be paid on it.
	pay := writeJSON(t, `{"action":"pay","amount_minor":4000,"authorized_max_minor":4000,"terms":{"item":"lamp","price_minor":4000,"currency":"USD"},"payment_ref":"r1"}`)
	const refused = "nothing is paid on this deal: this side sells on it"
	assert.ErrorContains(t, dealRunErr(t, "check", "--deal", sale, "--input", pay), refused)

	// Nor after a run that stopped before it recorded the agreement.
	setRow := func(dealID, role, agreed string) {
		withSession(t, func(s *dealSession) {
			_, err := s.db.ExecContext(testContext(t), `UPDATE deal_v1 SET role = ?, own_agreement_id = ? WHERE deal_id = ?`, role, agreed, dealID)
			require.NoError(t, err)
		})
	}
	setRow(sale, "buyer", "")
	assert.ErrorContains(t, dealRunErr(t, "check", "--deal", sale, "--input", pay), refused)

	// Nor on a check from before that was refused, here made while the deal's row
	// said that the person buys.
	later := openSale(t, saleOffer(t, 4000))
	setRow(later, "buyer", "")
	passed := dealCheckOf(t, later, string(mustRead(t, pay)))
	require.Equal(t, "pass", passed["verdict"], "%v", passed)
	paused := dealCheckOf(t, later, strings.ReplaceAll(string(mustRead(t, pay)), `4000`, `9000`))
	require.Equal(t, "pause", paused["verdict"], "%v", paused)
	setRow(later, dealRoleSeller, "")
	dealRun(t, "agree", offerOf(t, later), "--out", filepath.Join(t.TempDir(), "b.json"))
	answer := []string{"note", "--deal", later, "--kind", "approval", "--check", paused["check_id"].(string), "--said", "my word", "--shown-card", shownCardFile(t, paused["card"].(string)), "--choice"}
	assert.ErrorContains(t, dealRunErr(t, append(slices.Clone(answer), "proceed")...), refused)
	dealRun(t, append(answer, "hold")...)
	assert.ErrorContains(t, dealRunErr(t, "settle", "--deal", later, "--sent", "--check", passed["check_id"].(string), "--payment-ref-type", merchantOrderType, "--payment-ref-origin", "https://kettle.example"), "you do not owe row")
}

// A shop's folder is tied to no sale. One that already is can still be read and
// closed.
func TestAShopsOrderIsNoSale(t *testing.T) {
	sale := ruleless(t)
	withSession(t, func(s *dealSession) {
		ds, events, err := s.shopDeal(testContext(t), sale)
		require.NoError(t, err)
		assert.NotEmpty(t, events)
		assert.ErrorContains(t, ds.refuseSalesShop(testContext(t), sale), "is a sale")
	})
}

// Terms by which the seller owes money too are not agreed without rules; where
// they were agreed, that money can be paid.
func TestASaleByWhichThePersonPaysToo(t *testing.T) {
	newV1Side(t)
	owes := strings.Replace(saleOffer(t, 4000), `"rows": [`, `"rows": [
      {"id": "deposit_back", "owed_by": "seller", "owed": {"amount_minor": 500, "currency": "USD"},
       "due": {"at": "2026-11-01T23:59:59Z"}, "window_end": {"at": "2026-11-04T23:59:59Z"}},`, 1)
	both, plain := openSale(t, owes), openSale(t, saleOffer(t, 4000))
	assert.ErrorContains(t, dealRunErr(t, "agree", offerOf(t, both), "--out", filepath.Join(t.TempDir(), "a.json")), "the person pays money too")
	withSession(t, func(s *dealSession) {
		assert.NoError(t, s.refuseSellersPay(testContext(t), both))
		assert.Error(t, s.refuseSellersPay(testContext(t), plain))
		hold, err := s.v1PayHold(testContext(t), plain, "cancel", "")
		assert.NoError(t, err, "money back")
		assert.Nil(t, hold)
	})
	// Only an amount that a payment can settle is owed.
	for owed, want := range map[string]bool{
		`{"amount_minor":500,"currency":"USD"}`:  true,
		`{"amount_minor":null,"currency":"USD"}`: false,
		`{"amount_minor":500}`:                   false,
		`{"item":"lamp"}`:                        false,
	} {
		rows := xdealv1.TermsRows{Rows: []xdealv1.Row{{OwedBy: dealRoleSeller, Owed: json.RawMessage(owed)}}}
		assert.Equal(t, want, owesMoney(rows, dealRoleSeller), owed)
		assert.False(t, owesMoney(rows, "buyer"), owed)
	}
}

// A copy is not made when it could leave the sentence out.
func TestNoCopyWhenTheDecisionCantBeRead(t *testing.T) {
	dealID := ruleless(t)
	tickCovering(t)
	withSession(t, func(s *dealSession) {
		admit, _, err := s.boundAdmit(testContext(t), dealID)
		require.NoError(t, err)
		_, records, err := s.journalRecords(testContext(t))
		require.NoError(t, err)
		at := slices.IndexFunc(records, func(r evidencebook.Record) bool { return slices.Contains(r.Header.PayloadCommitments, admit) })
		require.NotEqual(t, -1, at)
		_, err = s.db.ExecContext(testContext(t), `DELETE FROM capsule_store_artifacts WHERE capsule_id = ?`, records[at].RecordID)
		require.NoError(t, err)
	})
	require.Error(t, dealRunErr(t, "report", "--deal", dealID, "--bundle", filepath.Join(t.TempDir(), "copy.json")))
}

// A deal can hold more than one offer. The one agreed to decides, so a purchase
// under a sale's deal id isn't decided without rules.
func TestAnotherOfferOfTheSalesDealIsHeldToItself(t *testing.T) {
	newV1Side(t)
	dealID := openSale(t, saleOffer(t, 4000))
	first := offerOf(t, dealID)
	var second string
	withSession(t, func(s *dealSession) {
		ctx := testContext(t)
		held, err := s.offerByDigest(ctx, first)
		require.NoError(t, err)
		raw, err := json.Marshal(held.Record)
		require.NoError(t, err)
		payload, digest, err := xdealv1.Encode(bytes.Replace(raw, []byte(`"role":"seller"`), []byte(`"role":"buyer"`), 1))
		require.NoError(t, err)
		require.NotEqual(t, first, digest)
		second = digest
		_, err = s.db.ExecContext(ctx, `INSERT INTO deal_sent (record_digest, request_digest, deal_id, kind, payload, state) VALUES (?,?,?,?,?,?)`, digest, digest, dealID, xdealv1.TypePropose, payload, "sent")
		require.NoError(t, err)
	})
	out := filepath.Join(t.TempDir(), "a.json")
	assert.ErrorContains(t, dealRunErr(t, "agree", second, "--out", out), "admission decision")
	withSession(t, func(s *dealSession) {
		bound, _, err := s.boundAdmit(testContext(t), dealID)
		require.NoError(t, err)
		assert.Empty(t, bound, "nothing was decided for it")
		require.NoError(t, s.admitWithoutRules(testContext(t), first, ""))
	})
	assert.ErrorContains(t, dealRunErr(t, "agree", second, "--out", out), "only a sale to a buyer who keeps no records is decided so")
	assert.Equal(t, noRulesRun, dealRun(t, "agree", first, "--out", out)["selling_rules"])
}

// Who sells is never guessed: not from the deal's row once there is an
// agreement, not from another deal's, and not without the offer it cites.
func TestWhoSellsIsReadOrRefused(t *testing.T) {
	refused := func(t *testing.T, sale string) {
		withSession(t, func(s *dealSession) {
			assert.ErrorContains(t, s.refuseSellersPay(testContext(t), sale), "can't be read")
			assert.ErrorContains(t, s.refuseSalesShop(testContext(t), sale), "can't be read")
		})
	}
	t.Run("no offer", func(t *testing.T) {
		sale := ruleless(t)
		execStore(t, `UPDATE deal_sent SET record_digest = 'x' WHERE kind = 'propose' AND deal_id = ?`, sale)
		refused(t, sale)
	})
	t.Run("an empty book", func(t *testing.T) {
		sale := ruleless(t)
		execStore(t, `UPDATE deal_versions SET own_log_id = ? WHERE deal_id = ?`, "deal/"+strings.Repeat("0", 32), sale)
		held := dealCheckOf(t, sale, `{"action":"pay","amount_minor":4000,"authorized_max_minor":4000,"terms":{"item":"lamp","price_minor":4000,"currency":"USD"},"payment_ref":"r1"}`)
		assert.Equal(t, false, held["proceed"], "%v", held)
		lost := "Your signed agreement on deal " + sale + " can't be read here"
		assert.Contains(t, held["next"], lost)
		withSession(t, func(s *dealSession) {
			assert.ErrorContains(t, s.refuseSalesShop(testContext(t), sale), "can't be read")
		})
		paused := dealCheckOf(t, sale, `{"action":"pay","amount_minor":9000,"authorized_max_minor":9000,"terms":{"item":"lamp","price_minor":9000,"currency":"USD"},"payment_ref":"r2"}`)
		require.Equal(t, "pause", paused["verdict"], "%v", paused)
		said := dealRun(t, "note", "--deal", sale, "--kind", "approval", "--check", paused["check_id"].(string), "--said", "my word", "--choice", "proceed", "--shown-card", shownCardFile(t, paused["card"].(string)))
		assert.Equal(t, false, said["proceed"], "%v", said)
		assert.Contains(t, said["next"], lost)
		assert.Contains(t, said["say"], lost)
	})
	t.Run("a book that can be read again a moment later", func(t *testing.T) {
		sale := ruleless(t)
		ctx := context.WithValue(testContext(t), v1ReceiveKey{}, true)
		s, err := openDealSession(ctx, dealProfile(t))
		require.NoError(t, err)
		defer func() { require.NoError(t, s.close()) }()
		free, err := s.payHoldOf(ctx, sale, "", false)
		require.NoError(t, err)
		require.Nil(t, free, "the gate itself holds nothing here")
		hold, err := s.payHoldOf(ctx, sale, "", true)
		require.NoError(t, err)
		require.NotNil(t, hold)
		assert.Contains(t, hold.say, "can't be read here")
	})
	t.Run("another deal's agreement", func(t *testing.T) {
		approvedRetail(t)
		sale := openSale(t, saleOffer(t, 4000))
		dealRun(t, "agree", offerOf(t, sale), "--out", filepath.Join(t.TempDir(), "a.json"))
		purchase := packDeal(t, 4000, 5000, v1Opening)
		dealRun(t, "admit", "--deal", purchase, "--pack", retailPackPath(t))
		dealRun(t, "agree", offerOf(t, purchase), "--out", filepath.Join(t.TempDir(), "b.json"))
		execStore(t, `UPDATE deal_versions SET own_log_id=(SELECT own_log_id FROM deal_versions WHERE deal_id=?) WHERE deal_id=?`, purchase, sale)
		refused(t, sale)
		withSession(t, func(s *dealSession) {
			d, err := s.v1DealOf(testContext(t), sale)
			require.NoError(t, err)
			_, err = s.soldWithoutRules(testContext(t), d)
			assert.ErrorContains(t, err, "can't be read", "no copy leaves the sentence out")
		})
	})
}

// The value we write is never called unknown, also where the agreement that
// says who sells can't be read.
func TestTheKnownSellingRulesValueOverAnUnreadableAgreement(t *testing.T) {
	report := map[string]any{"report": map[string]any{"selling_rules": noRulesRun, "selling_rules_note": noRulesSaid}}
	for name, section := range map[string]map[string]any{"none": {}, "not one": {"book": map[string]any{"agreement": "x"}}} {
		assert.Equal(t, rulesNotTold, unknownSellingRules(report, section), name)
	}
}
