package deal

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	evidencecli "github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The holder a served card must match, read from the agreement the card's
// holder sealed.
func holderOf(t *testing.T, path, recordKey string) cardHolder {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	var found cardHolder
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			if k, ok := x["checkpoint_key"].(string); ok {
				found = cardHolder{recordKey: recordKey, checkpointKey: k, shelfLogID: x["shelf_log_id"].(string)}
			}
			for _, c := range x {
				walk(c)
			}
		case []any:
			for _, c := range x {
				walk(c)
			}
		}
	}
	var doc any
	require.NoError(t, json.Unmarshal(raw, &doc))
	walk(doc)
	require.NotEmpty(t, found.checkpointKey, "%s", raw)
	return found
}

// A card is a buyer's only when their agreement's record key signed the answer
// and its checkpoint is of the log and key that agreement names.
func TestABuyerCardIsTiedByRecordKeyAndCheckpoint(t *testing.T) {
	h := bothAgreed(t)
	c := cardServedBy(t, h, "standard_history/7")
	holder := holderOf(t, h.sellerAgree, c.signer)
	raw, err := os.ReadFile(c.answer)
	require.NoError(t, err)
	anchor, err := os.ReadFile(c.anchor)
	require.NoError(t, err)

	card, err := readBuyerCard(raw, anchor, holder, nil, time.Time{})
	require.NoError(t, err)
	assert.Equal(t, servedCardUnread, card.State, "no trusted witness time: %s", card.Reason)

	for name, tc := range map[string]struct {
		holder cardHolder
		anchor []byte
		why    string
	}{
		"another record key":     {cardHolder{h.buyer.party.signer, holder.checkpointKey, holder.shelfLogID}, anchor, "record key"},
		"another checkpoint key": {cardHolder{holder.recordKey, h.buyer.party.signer, holder.shelfLogID}, anchor, "log and key"},
		"another log":            {cardHolder{holder.recordKey, holder.checkpointKey, "other"}, anchor, "log and key"},
		"no checkpoint":          {holder, nil, "no checkpoint came with the card"},
	} {
		card, err := readBuyerCard(raw, tc.anchor, tc.holder, nil, time.Time{})
		require.NoError(t, err, name)
		assert.Equal(t, servedCardUntied, card.State, name)
		assert.Contains(t, card.Reason, tc.why, name)
		assert.NotEmpty(t, card.Digest, "%s: the received card is still named", name)
	}

	card, err = readBuyerCard([]byte(`{}`), anchor, holder, nil, time.Time{})
	require.NoError(t, err)
	assert.Equal(t, servedCardUntied, card.State)
}

const sellerOpening = `{"type": "purchase", "who": {"name": "A Buyer", "domain": "buyer.example"}, "recourse": {"rail": "card", "refundable": true}}`

// testSellerPack is the published selling pack, as this repository holds it.
func testSellerPack(t *testing.T) string {
	t.Helper()
	path, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "packs", "admission-seller", "compiled", "pack-definition.json"))
	require.NoError(t, err)
	return path
}

// sale is a seller's offer the buyer agreed to first, the seller holding
// their agreement and an opening that names them.
type sellerSale struct {
	seller, buyer v1Side
	dealID, offer string
	agreement     string
}

func newSellerSale(t *testing.T) sellerSale {
	t.Helper()
	return newSellerSaleAt(t, 4000)
}

func newSellerSaleAt(t *testing.T, price int64) sellerSale {
	t.Helper()
	var s sellerSale
	s.buyer = newV1Side(t)
	s.seller = newV1Side(t)
	in := strings.Replace(retailOffer(price), `"role": "buyer"`, `"role": "seller"`, 1)
	in = strings.Replace(in, `"to": null`, `"to": "`+s.buyer.party.signer+`"`, 1)
	in = strings.Replace(in, "2026-11-02T10:00:00Z", "2026-12-31T10:00:00Z", 1)
	offer := filepath.Join(t.TempDir(), "offer.json")
	res := dealRun(t, "offer", "--input", writeJSON(t, in), "--out", offer)
	s.dealID, s.offer = res["deal_id"].(string), res["offer"].(string)
	dealRun(t, "note", "--deal", s.dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"sell the lamp"}`), "--opening", writeJSON(t, sellerOpening))

	s.buyer.act(t)
	dealRun(t, "receive", offer)
	s.agreement = filepath.Join(t.TempDir(), "buyer-agreement.json")
	dealRun(t, "agree", s.offer, "--admit", sealAdmit(t, "GO"), "--out", s.agreement)
	return s
}

// sellerWith is the seller's side holding the buyer's agreement, its person
// having approved the selling pack, and pinning the card's witness.
func (s sellerSale) sellerWith(t *testing.T, pack string, c shopCard) {
	t.Helper()
	s.seller.act(t)
	setClock(t, func() time.Time { return *c.now })
	dealRun(t, "receive", s.agreement)
	p, err := evidencecli.LoadProfile("deal")
	require.NoError(t, err)
	p.Checkpoint.Endpoint, p.Checkpoint.PublicKey = c.endpoint, hex.EncodeToString(c.witnessKey.Public().(ed25519.PublicKey))
	require.NoError(t, evidencecli.SaveProfile(p, true))
}

func approveSelling(t *testing.T, pack string) {
	t.Helper()
	keys := pinApprover(t)
	out, err := invoke(t, "", "--profile", "deal", "deal", "pack", "approve", "--pack", pack)
	require.ErrorIs(t, err, evidencecli.ErrPaused, out)
	assert.Contains(t, out, "Approve the selling rules")
	caps := checkLogCapsules(t)
	answer := caps[len(caps)-1]
	approval := humanAnswer(t, keys.person, answer.Payload, answer.ID, "allow")
	out, err = invoke(t, "", "--profile", "deal", "deal", "pack", "approve", "--pack", pack, "--approval", approval)
	require.NoError(t, err, out)
}

func admitSale(t *testing.T, dealID, pack string, more ...string) (map[string]any, error) {
	t.Helper()
	out, err := invoke(t, "", append([]string{"--profile", "deal", "deal", "admit", "--deal", dealID, "--pack", pack}, more...)...)
	var res map[string]any
	_ = json.NewDecoder(strings.NewReader(out)).Decode(&res)
	return res, err
}

// A seller admits a buyer on the card that buyer served, and agrees on it.
func TestASellerAdmitsABuyerByTheirCard(t *testing.T) {
	pack := testSellerPack(t)
	s := newSellerSale(t)
	c := cardServedBy(t, &handshakeV1{seller: s.buyer}, "standard_history/7")
	s.sellerWith(t, pack, c)

	_, err := admitSale(t, s.dealID, pack, "--card", c.answer, "--card-anchor", c.anchor)
	require.ErrorIs(t, err, evidencecli.ErrRefused, "no approval yet")
	approveSelling(t, pack)

	res, err := admitSale(t, s.dealID, pack, "--card", c.answer, "--card-anchor", c.anchor)
	require.NoError(t, err, "%v", res)
	assert.Equal(t, "GO", res["verdict"])
	assert.Equal(t, servedCardVerified, cardStateOf(res), "%v", res["card"])
	assertCardChecked(t, res)
	assert.Contains(t, res, "claims_raised")
	again, err := admitSale(t, s.dealID, pack, "--card", c.answer, "--card-anchor", c.anchor)
	require.NoError(t, err, "%v", again)
	assert.Equal(t, res["claims_raised"], again["claims_raised"])
	dealRun(t, "agree", s.offer, "--admit", res["admit"].(string), "--out", filepath.Join(t.TempDir(), "seller-agreement.json"))
}

// A buyer with no card, and one whose card is not tied to them, are admitted
// the same on a first order; the untied card is still named, and why.
func TestASellerTreatsAnUntiedCardAsNoCard(t *testing.T) {
	pack := testSellerPack(t)
	s := newSellerSale(t)
	c := cardServedBy(t, &handshakeV1{seller: s.buyer}, "standard_history/7")
	s.sellerWith(t, pack, c)
	approveSelling(t, pack)

	res, err := admitSale(t, s.dealID, pack, "--card", c.answer)
	require.NoError(t, err, "%v", res)
	assert.Equal(t, "GO", res["verdict"])
	assert.Equal(t, servedCardUntied, cardStateOf(res))
	assertCardChecked(t, res)
	assert.Contains(t, res["card"].(map[string]any)["reason"], cardNotTiedToBuyer)
	assert.Contains(t, res["decision"].(map[string]any)["admit"].(map[string]any)["card_digest"], res["card"].(map[string]any)["digest"])
}

// A selling pack decides no purchase, and no outside evaluation of it is taken.
func TestASellingPackIsForSalesOnly(t *testing.T) {
	pack := testSellerPack(t)
	approvedRetail(t)
	dealID := packDeal(t, 4000, 5000, v1Opening)
	_, err := admitSale(t, dealID, pack)
	require.ErrorIs(t, err, evidencecli.ErrRefused)
	assert.Contains(t, err.Error(), "is for sales")
}

// A withdrawn approval stops a sale not yet agreed, and a decision made for
// one sale is not cited on another.
func TestASaleIsNotAgreedOnAWithdrawnApprovalOrAnotherDealsDecision(t *testing.T) {
	pack := testSellerPack(t)
	s := newSellerSale(t)
	s.seller.act(t)
	dealRun(t, "receive", s.agreement)
	approveSelling(t, pack)
	res, err := admitSale(t, s.dealID, pack)
	require.NoError(t, err, "%v", res)
	admit := res["admit"].(string)

	other := strings.Replace(retailOffer(4000), `"role": "buyer"`, `"role": "seller"`, 1)
	offered := dealRun(t, "offer", "--input", writeJSON(t, strings.Replace(other, "lamp", "other lamp", 1)), "--out", filepath.Join(t.TempDir(), "other.json"))
	_, err = invoke(t, "", "--profile", "deal", "deal", "agree", offered["offer"].(string), "--admit", admit, "--out", filepath.Join(t.TempDir(), "x.json"))
	require.Error(t, err)

	dealRun(t, "pack", "withdraw", "--pack", pack)
	_, err = invoke(t, "", "--profile", "deal", "deal", "agree", s.offer, "--admit", admit, "--out", filepath.Join(t.TempDir(), "y.json"))
	require.ErrorIs(t, err, evidencecli.ErrRefused)
	assert.Contains(t, err.Error(), "withdrew")
}

// A card the rules cannot use costs no more than none: a stale one is
// decided as no card.
func TestASellersUnusableCardCountsAsNone(t *testing.T) {
	for name, tc := range map[string]struct {
		derivation string
		age        time.Duration
		why        string
	}{
		"stale": {"standard_history/7", 8 * 24 * time.Hour, "not within the 7 days"},
	} {
		t.Run(name, func(t *testing.T) {
			pack := testSellerPack(t)
			s := newSellerSale(t)
			c := cardServedBy(t, &handshakeV1{seller: s.buyer}, tc.derivation)
			s.sellerWith(t, pack, c)
			approveSelling(t, pack)
			*c.now = c.now.Add(tc.age)
			res, err := admitSale(t, s.dealID, pack, "--card", c.answer, "--card-anchor", c.anchor)
			require.NoError(t, err, "%v", res)
			assert.Equal(t, "GO", res["verdict"])
			assert.Equal(t, servedCardUnread, cardStateOf(res))
			assertCardChecked(t, res)
			assert.Contains(t, res["card"].(map[string]any)["reason"], tc.why)
		})
	}
}

// A card that could not be used on an order does not then have to be shown.
func TestAnUnusableCardNeedNotBeShownAgain(t *testing.T) {
	pack := testSellerPack(t)
	s := newSellerSaleAt(t, 500000)
	c := cardServedBy(t, &handshakeV1{seller: s.buyer}, "standard_history/7")
	s.sellerWith(t, pack, c)
	approveSelling(t, pack)
	*c.now = c.now.Add(8 * 24 * time.Hour)
	res, err := admitSale(t, s.dealID, pack, "--card", c.answer, "--card-anchor", c.anchor)
	require.ErrorIs(t, err, evidencecli.ErrRefused, "$5,000 is over the no-card amount: %v", res)
	_, err = admitSale(t, s.dealID, pack)
	require.ErrorIs(t, err, evidencecli.ErrRefused)
	assert.NotContains(t, err.Error(), "showed a History card")
	assert.Contains(t, err.Error(), "do not admit this order")
}

// A witness pinned after the approval times no card until the rules are
// approved again.
func TestAWitnessPinnedAfterTheApprovalDoesNotCount(t *testing.T) {
	pack := testSellerPack(t)
	s := newSellerSale(t)
	c := cardServedBy(t, &handshakeV1{seller: s.buyer}, "standard_history/7")
	s.seller.act(t)
	setClock(t, func() time.Time { return *c.now })
	dealRun(t, "receive", s.agreement)
	approveSelling(t, pack)
	p, err := evidencecli.LoadProfile("deal")
	require.NoError(t, err)
	p.Checkpoint.Endpoint, p.Checkpoint.PublicKey = c.endpoint, hex.EncodeToString(c.witnessKey.Public().(ed25519.PublicKey))
	require.NoError(t, evidencecli.SaveProfile(p, true))

	res, err := admitSale(t, s.dealID, pack, "--card", c.answer, "--card-anchor", c.anchor)
	require.NoError(t, err, "%v", res)
	assert.Equal(t, servedCardUnread, cardStateOf(res), "%v", res["card"])
	assertCardChecked(t, res)
}

// The approval covers each witness's key as well as its address, and a
// witness the profile no longer pins stops counting.
func TestASellingApprovalCoversItsWitnesses(t *testing.T) {
	for _, tc := range []struct {
		name            string
		approved, after func(c shopCard, other string) (string, string)
		want            string
	}{
		{"the approved witness", pinnedRight, pinnedRight, servedCardVerified},
		{"no longer pinned", pinnedRight, pinnedNone, servedCardUnread},
		{"another key since", pinnedRight, pinnedOther, servedCardUnread},
		{"approved with another key", pinnedOther, pinnedRight, servedCardUnread},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pack := testSellerPack(t)
			s := newSellerSale(t)
			c := cardServedBy(t, &handshakeV1{seller: s.buyer}, "standard_history/7")
			s.sellerWith(t, pack, c)
			public, _, err := ed25519.GenerateKey(rand.Reader)
			require.NoError(t, err)
			pin := func(at func(shopCard, string) (string, string)) {
				p, err := evidencecli.LoadProfile("deal")
				require.NoError(t, err)
				p.Checkpoint.Endpoint, p.Checkpoint.PublicKey = at(c, hex.EncodeToString(public))
				require.NoError(t, evidencecli.SaveProfile(p, true))
			}
			pin(tc.approved)
			approveSelling(t, pack)
			pin(tc.after)
			res, _ := admitSale(t, s.dealID, pack, "--card", c.answer, "--card-anchor", c.anchor)
			assert.Equal(t, tc.want, cardStateOf(res), "%v", res)
		})
	}
}

func pinnedRight(c shopCard, _ string) (string, string) {
	return c.endpoint, hex.EncodeToString(c.witnessKey.Public().(ed25519.PublicKey))
}
func pinnedOther(c shopCard, other string) (string, string) { return c.endpoint, other }
func pinnedNone(shopCard, string) (string, string)          { return "", "" }

// A witness pinned after the person was asked changes the request, so their
// signed answer to the earlier page approves nothing.
func TestASellingAnswerToAnotherWitnessListIsRefused(t *testing.T) {
	pack := testSellerPack(t)
	s := newSellerSale(t)
	s.seller.act(t)
	keys := pinApprover(t)
	out, err := invoke(t, "", "--profile", "deal", "deal", "pack", "approve", "--pack", pack)
	require.ErrorIs(t, err, evidencecli.ErrPaused, out)
	caps := checkLogCapsules(t)
	approval := humanAnswer(t, keys.person, caps[len(caps)-1].Payload, caps[len(caps)-1].ID, "allow")
	p, err := evidencecli.LoadProfile("deal")
	require.NoError(t, err)
	p.Checkpoint.Endpoint, p.Checkpoint.PublicKey = "https://witness.example", strings.Repeat("ab", 32)
	require.NoError(t, evidencecli.SaveProfile(p, true))

	out, err = invoke(t, "", "--profile", "deal", "deal", "pack", "approve", "--pack", pack, "--approval", approval)
	require.Error(t, err, out)
}

// A yes in chat is not tied to the page shown, so it covers the shipped
// witness alone; once approved, the page shown is the one in force.
func TestAChatYesToSellingRulesCoversOnlyTheShippedWitness(t *testing.T) {
	pack := testSellerPack(t)
	s := newSellerSale(t)
	s.seller.act(t)
	p, err := evidencecli.LoadProfile("deal")
	require.NoError(t, err)
	p.Checkpoint.Endpoint, p.Checkpoint.PublicKey = "https://witness.example", strings.Repeat("ab", 32)
	require.NoError(t, evidencecli.SaveProfile(p, true))

	card := dealRun(t, "pack", "approve", "--pack", pack, "--show-card", "--under-no-card", "100", "--under-card", "1000")["card"].(string)
	assert.Contains(t, card, "Witnesses you trust: "+DealDefaultWitness+" (")
	assert.Contains(t, card, "none shown does not mean that none was raised.\n")
	assert.NotContains(t, card, "witness.example")
	assert.Contains(t, v1Err(t, "pack", "approve", "--pack", pack, "--chat-yes", "yes", "--under-no-card", "100", "--under-card", "1000"), "missing amounts")
	dealRun(t, "pack", "approve", "--pack", pack, "--chat-yes", "yes", "--under-missed", "10", "--under-no-card", "100", "--under-card", "1000")
	shown := dealRun(t, "pack", "approve", "--pack", pack, "--show-card")
	assert.Equal(t, card, shown["card"], "the standing page, not one at the starting amounts")
}

// The shop sets its own sizes when it approves, and admission holds to them.
func TestAShopSetsItsOwnAmounts(t *testing.T) {
	pack := testSellerPack(t)
	// $500: under the $1,000 a shop starts from, not under the $100 set here.
	s := newSellerSaleAt(t, 50000)
	s.seller.act(t)
	dealRun(t, "receive", s.agreement)
	keys := pinApprover(t)
	approve := []string{"--profile", "deal", "deal", "pack", "approve", "--pack", pack, "--under-missed", "10", "--under-no-card", "100", "--under-card", "1000"}
	out, err := invoke(t, "", approve...)
	require.ErrorIs(t, err, evidencecli.ErrPaused, out)
	assert.Contains(t, out, "under $100 is allowed")
	assert.Contains(t, out, "adding --under-missed 10 --under-no-card 100 --under-card 1000")
	caps := checkLogCapsules(t)
	answer := caps[len(caps)-1]
	out, err = invoke(t, "", append(approve, "--approval", humanAnswer(t, keys.person, answer.Payload, answer.ID, "allow"))...)
	require.NoError(t, err, out)

	out, err = invoke(t, "", "--profile", "deal", "deal", "pack", "approve", "--pack", pack, "--under-no-card", "10000", "--under-card", "100000")
	require.ErrorIs(t, err, evidencecli.ErrInput, out)
	res, err := admitSale(t, s.dealID, pack)
	require.ErrorIs(t, err, evidencecli.ErrRefused, "a $500 order is over $100: %v", res)
	assert.Equal(t, "LIMIT", res["verdict"])
}

func TestSellerAmountsArePowersOfTen(t *testing.T) {
	pack := testSellerPack(t)
	_, err := invoke(t, "", "--profile", "deal", "deal", "admission", "check-card", "--pack", pack, "--amount", "40", "--under-no-card", "2500")
	require.ErrorIs(t, err, evidencecli.ErrInput)
	assert.Equal(t, "$1,000", dollars(2))
}

// A seller with no agent reads a buyer's card with one command: the same
// answer each time, the unread rules named, and nothing sealed.
func TestCheckCardAnswersWithoutADealBook(t *testing.T) {
	pack := testSellerPack(t)
	s := newSellerSale(t)
	c := cardServedBy(t, &handshakeV1{seller: s.buyer}, "standard_history/7")
	s.sellerWith(t, pack, c)
	at := c.now.Format(time.RFC3339)
	run := func(amount string, more ...string) (string, error) {
		return invoke(t, "", append([]string{"--profile", "deal", "deal", "admission", "check-card", "--pack", pack, "--amount", amount, "--at", at}, more...)...)
	}
	card := []string{"--card", c.answer, "--card-anchor", c.anchor, "--buyer-agreement", s.agreement}

	// The card shows no deals, so it lifts nothing: $5,000 is over the
	// no-card amount, and $500 is under it (actionstate#3586).
	over, err := run("5000", card...)
	require.ErrorIs(t, err, evidencecli.ErrPaused, over)
	out, err := run("500", card...)
	assert.NotContains(t, out, "0001-01-01", "every time the check prints is one it has")
	require.NoError(t, err, out)
	assert.Contains(t, out, `"verdict":"GO"`)
	assert.Contains(t, out, `"claims_raised"`)
	assert.Contains(t, out, "not_checked")
	// A second run a minute later says the same.
	*c.now = c.now.Add(time.Minute)
	again, err := run("500", card...)
	require.NoError(t, err)
	assert.Equal(t, out, again)

	// With no card an order is admitted under $1,000 and limited above it.
	out, err = run("40")
	require.NoError(t, err, out)
	out, err = run("5000")
	require.ErrorIs(t, err, evidencecli.ErrPaused, out)
	out, err = run("5000", "--under-no-card", "10000", "--under-card", "100000")
	require.NoError(t, err, "the shop's own sizes: %s", out)
	// With no agreement the card is not tied, and says so.
	out, err = run("5000", "--card", c.answer, "--card-anchor", c.anchor)
	require.ErrorIs(t, err, evidencecli.ErrPaused, out)
	assert.Contains(t, out, cardNotTiedToBuyer)
}

func TestAMissingBuiltInLineFailsLoudly(t *testing.T) {
	assert.NotEmpty(t, builtInLine("disputes.taken_in_only"))
	assert.Panics(t, func() { builtInLine("no.such.key") })
}
