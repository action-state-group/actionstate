package deal

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A pay check never says proceed where `settle --sent` would refuse the
// first payment: it asks the same gate.
func TestAPayCheckAsksWhatThePaymentAsks(t *testing.T) {
	h := namesParties(t)
	tmp := t.TempDir()
	offerFile, ours, theirs := filepath.Join(tmp, "offer.json"), filepath.Join(tmp, "buyer.json"), filepath.Join(tmp, "seller.json")
	h.offerer.act(t)
	res := dealRun(t, "offer", "--input", writeJSON(t, strings.Replace(offerTo(h.acceptor.party.signer), `"role": "buyer"`, `"role": "seller"`, 1)), "--out", offerFile)
	h.dealID, h.offer = res["deal_id"].(string), res["offer"].(string)
	h.acceptor.act(t)
	dealRun(t, "receive", offerFile)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, strings.Replace(v1BuyerIntent, "5000", "7000", 1)), "--opening", writeJSON(t, v1Opening))
	dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"commit","terms":{"item":"lamp","price_minor":4500,"currency":"USD"}}`))
	pay := []string{"check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+strings.Repeat("ab", 32)+`"`))}

	// Before anything is agreed: the check runs and gives the card, and
	// neither it nor the yes says to proceed.
	const agreeFirst = "Nothing is agreed yet. Agree first (`deal agree`), then `deal settle --sent`; pay only after that."
	held := func(out map[string]any, next string) {
		t.Helper()
		assert.Equal(t, false, out["proceed"], "%v", out)
		assert.Equal(t, next, out["next"], "%v", out)
	}
	early := dealRun(t, pay...)
	held(early, agreeFirst)
	assert.Equal(t, "pass", early["verdict"])
	sendIt := func(check any) []string {
		return []string{"settle", "--deal", h.dealID, "--check", check.(string), "--sent", "--payment-ref-type", "ln.payment_hash"}
	}
	assert.Contains(t, v1Err(t, sendIt(early["check_id"])...), "has no agreement of yours yet")
	asked := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"pay","amount_minor":7100,"authorized_max_minor":7100,"terms":{"item":"lamp","price_minor":7100,"currency":"USD"},"payment_ref":"`+strings.Repeat("cd", 32)+`"}`))
	held(asked, agreeFirst)
	require.NotEqual(t, "pass", asked["verdict"])
	yes := []string{"note", "--deal", h.dealID, "--kind", "approval", "--check", asked["check_id"].(string), "--choice", "proceed", "--said", "yes", "--shown-card", writeJSON(t, asked["card"].(string))}
	said := dealRun(t, yes...)
	held(said, agreeFirst)
	assert.Contains(t, fmt.Sprint(said["say"]), "Got it, you OK'd paying $71. The deal isn't agreed yet, so I haven't paid.")
	// A yes to a card a newer one replaced says so, and not that it is
	// approved.
	other := func(amount int) map[string]any {
		return dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(`{"action":"pay","amount_minor":%d,"authorized_max_minor":%d,"terms":{"item":"lamp","price_minor":%d,"currency":"USD"},"payment_ref":%q}`, amount, amount, amount, strings.Repeat("ef", 32))))
	}
	older := other(7200)
	require.NotEqual(t, "pass", older["verdict"])
	require.NotEqual(t, "pass", other(7250)["verdict"])
	late := dealRun(t, "note", "--deal", h.dealID, "--kind", "approval", "--check", older["check_id"].(string), "--choice", "proceed", "--said", "yes", "--shown-card", writeJSON(t, older["card"].(string)))
	assert.Equal(t, false, late["proceed"], "%v", late)
	assert.NotContains(t, fmt.Sprint(late["say"]), "you OK'd paying", "%v", late)
	assert.NotEqual(t, agreeFirst, late["next"], "%v", late)

	dealRun(t, "agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", ours)
	held(dealRun(t, pay...), "The shop's signed agreement hasn't arrived yet. I haven't paid.")

	h.offerer.act(t)
	dealRun(t, "receive", ours)
	dealRun(t, "agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", theirs)
	h.acceptor.act(t)
	dealRun(t, "receive", theirs)
	// Our agreement lost: the check and the yes say so, and seal nothing.
	setLog := func(logID string) string {
		ctx := context.WithValue(t.Context(), v1ReceiveKey{}, true)
		s, err := openDealSession(ctx, dealProfile(t))
		require.NoError(t, err)
		defer func() { require.NoError(t, s.close()) }()
		var was string
		require.NoError(t, s.db.QueryRowContext(ctx, `SELECT own_log_id FROM deal_versions WHERE deal_id=?`, h.dealID).Scan(&was))
		_, err = s.db.ExecContext(ctx, `UPDATE deal_versions SET own_log_id=? WHERE deal_id=?`, logID, h.dealID)
		require.NoError(t, err)
		return was
	}
	own := setLog("deal/" + strings.Repeat("0", 32))
	lost := "Your signed agreement on deal " + h.dealID + " can't be read here, so it can't be checked against the other side's. I haven't paid."
	held(dealRun(t, pay...), lost)
	setLog(own)

	// Both agreements count: the yes given before stands, with no new card.
	dealRun(t, sendIt(asked["check_id"])...)
	check := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+strings.Repeat("ef", 32)+`"`)))
	assert.Nil(t, check["next"], "%v", check)
}

// A yes given before anything was agreed pays nothing on another offer: the
// person is asked again when what is agreed is not what the card showed.
func TestAYesBeforeAgreementDoesNotPayAnotherOffer(t *testing.T) {
	h := namesParties(t)
	tmp := t.TempDir()
	first, second := filepath.Join(tmp, "offer.json"), filepath.Join(tmp, "counter.json")
	ours, theirs := filepath.Join(tmp, "buyer.json"), filepath.Join(tmp, "seller.json")
	h.offerer.act(t)
	sells := strings.Replace(offerTo(h.acceptor.party.signer), `"role": "buyer"`, `"role": "seller"`, 1)
	res := dealRun(t, "offer", "--input", writeJSON(t, sells), "--out", first)
	h.dealID, h.offer = res["deal_id"].(string), res["offer"].(string)
	h.acceptor.act(t)
	dealRun(t, "receive", first)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, strings.Replace(v1BuyerIntent, "5000", "7000", 1)), "--opening", writeJSON(t, v1Opening))
	dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"commit","terms":{"item":"lamp","price_minor":6000,"currency":"USD"}}`))
	check := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"pay","amount_minor":6000,"authorized_max_minor":6000,"terms":{"item":"lamp","price_minor":6000,"currency":"USD"},"payment_ref":"`+strings.Repeat("ab", 32)+`"}`))
	require.Equal(t, false, check["proceed"], "%v", check)

	counter := strings.Replace(offerTo(h.offerer.party.signer), "6000", "6500", -1)
	countered := dealRun(t, "offer", "--input", writeJSON(t, counter), "--counter-to", h.offer, "--out", second)
	h.offerer.act(t)
	dealRun(t, "receive", second)
	dealRun(t, "agree", countered["offer"].(string), "--admit", sealAdmit(t, "GO"), "--out", theirs)
	h.acceptor.act(t)
	dealRun(t, "receive", theirs)
	dealRun(t, "agree", countered["offer"].(string), "--admit", sealAdmit(t, "GO"), "--out", ours)
	t.Log(countered["deal_id"] == h.dealID, v1Err(t, "settle", "--deal", h.dealID, "--check", check["check_id"].(string), "--sent", "--payment-ref-type", "ln.payment_hash"))
}
