package deal

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A condition is said by the wording's name for it, and by its field name's
// words where the wording has none (actionstate#3660).
func TestTheNotAskedCardNamesAConditionInWords(t *testing.T) {
	w := cli.BuiltinWording()
	said := func(name string) string {
		asked := dealTerms{Conditions: map[string]string{name: "90"}}
		got := dealTerms{Conditions: map[string]string{name: "88"}}
		r := dealCheckResult{Differences: []dealDifference{{Rule: "not_asked", Field: "conditions." + name}}}
		return notAskedWords(w, r, dealState{terms: got, intent: dealIntent{Asked: asked}}, dealSnapshot{Action: "pay"}, got)
	}
	assert.Equal(t, "it's not what you asked for (battery at least (%): you asked for 90, but this is 88)", said("battery_min_pct"))
	assert.Equal(t, "it's not what you asked for (screen size: you asked for 90, but this is 88)", said("screen_size"))
}

// The payment question says a term the buyer's agent accepted in the seller's signed counter as such,
// and keeps the warning for any other value, a counter not yet agreed and a term never asked for
// (actionstate#3660).
func TestThePayQuestionSaysAnAcceptedCounterTerm(t *testing.T) {
	seller, buyer := newV1Side(t), newV1Side(t)
	battery := func(offer, pct string) string {
		return strings.Replace(offer, `"item": "lamp", `, `"item": "lamp", "conditions": {"battery_min_pct": "`+pct+`"}, `, 1)
	}
	buyer.act(t)
	first := filepath.Join(t.TempDir(), "first.json")
	offered := dealRun(t, "offer", "--input", writeJSON(t, battery(offerTo(seller.party.signer), "90")), "--out", first)
	seller.act(t)
	dealRun(t, "receive", first)
	counter := strings.Replace(battery(offerTo(buyer.party.signer), "88"), `"role": "buyer"`, `"role": "seller"`, 1)
	second := filepath.Join(t.TempDir(), "counter.json")
	countered := dealRun(t, "offer", "--input", writeJSON(t, counter), "--counter-to", offered["offer"].(string), "--out", second)
	buyer.act(t)
	got := dealRun(t, "receive", second)
	dealID, _ := got["deal_id"].(string)
	require.NotEmpty(t, dealID, "%v", got)

	ask := func(deal, pct string) string {
		t.Helper()
		out := dealRun(t, "check", "--deal", deal, "--input", writeJSON(t, `{"action":"commit","terms":{"item":"lamp","price_minor":6000,"currency":"USD","conditions":{"battery_min_pct":"`+pct+`","screen":"15"}}}`))
		card, _ := out["card"].(string)
		require.NotEmpty(t, card, "%v", out)
		return card
	}
	// The first note on a deal opens it.
	note := func(deal string, extra ...string) {
		t.Helper()
		dealRun(t, append([]string{"note", "--deal", deal, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"a lamp, battery at least 90","asked":{"item":"lamp","conditions":{"battery_min_pct":"90"}}}`)}, extra...)...)
	}
	const differs, acceptedSays = "you asked for 90, but this is ", "you asked for 90; the seller's counter, which your agent accepted, says 88"

	note(dealID, "--opening", writeJSON(t, v1Opening))
	before := ask(dealID, "88")
	assert.Contains(t, before, differs+"88", "no agreement yet")

	agreement := filepath.Join(t.TempDir(), "agreement.json")
	agreed := dealRun(t, "agree", countered["offer"].(string), "--admit", sealAdmit(t, "GO"), "--out", agreement)
	dealID = agreed["deal_id"].(string)
	equal := ask(dealID, "88")
	assert.Contains(t, equal, acceptedSays)
	assert.NotContains(t, equal, differs)
	assert.NotContains(t, equal, "screen: you asked", "a term never asked for")
	lower := ask(dealID, "85")
	assert.Contains(t, lower, differs+"85", "the payment says less than the counter")
	assert.NotContains(t, lower, "which your agent accepted")

	// The deal's row does not decide: the offer the agreement cites does.
	withSession(t, func(s *dealSession) {
		s.v1 = true // set by the command path, not by opening the session
		said := func() (string, string) {
			terms, from := s.acceptedCounter(t.Context(), dealID)
			require.NotNil(t, terms)
			return terms.Conditions["battery_min_pct"], from
		}
		pct, from := said()
		assert.Equal(t, []string{"88", "seller"}, []string{pct, from})
		_, err := s.db.ExecContext(t.Context(), `UPDATE deal_v1 SET offer_digest=? WHERE deal_id=?`, offered["offer"].(string), dealID)
		require.NoError(t, err)
		pct, _ = said()
		assert.Equal(t, "88", pct)
	})

	// The seller agrees to its own counter, which it never "accepted".
	seller.act(t)
	dealRun(t, "receive", agreement)
	mine := filepath.Join(t.TempDir(), "mine.json")
	sold := dealRun(t, "agree", countered["offer"].(string), "--admit", sealAdmit(t, "GO"), "--out", mine)
	withSession(t, func(s *dealSession) {
		s.v1 = true
		terms, _ := s.acceptedCounter(t.Context(), sold["deal_id"].(string))
		assert.Nil(t, terms)
	})
}

// A place the counter names and the payment refines is the counter's place.
func TestTheNotAskedCardTakesARefinedPlaceAsAccepted(t *testing.T) {
	w := cli.BuiltinWording()
	got := dealTerms{Place: "San Francisco, CA"}
	state := dealState{terms: got, intent: dealIntent{Asked: dealTerms{Place: "San Jose"}}, accepted: &dealTerms{Place: "San Francisco"}, acceptedFrom: "seller"}
	r := dealCheckResult{Differences: []dealDifference{{Rule: "not_asked", Field: "place"}}}
	line := notAskedWords(w, r, state, dealSnapshot{Action: "pay"}, got)
	assert.Contains(t, line, "you asked for San Jose; the seller's counter, which your agent accepted, says San Francisco)")
}

// The seller's side: its question says the buyer's counter its agent accepted.
func TestASellersQuestionSaysTheBuyersAcceptedCounter(t *testing.T) {
	seller, buyer := newV1Side(t), newV1Side(t)
	battery := func(offer, pct string) string {
		return strings.Replace(offer, `"item": "lamp", `, `"item": "lamp", "conditions": {"battery_min_pct": "`+pct+`"}, `, 1)
	}
	seller.act(t)
	first := filepath.Join(t.TempDir(), "first.json")
	sells := strings.Replace(battery(offerTo(buyer.party.signer), "85"), `"role": "buyer"`, `"role": "seller"`, 1)
	offered := dealRun(t, "offer", "--input", writeJSON(t, sells), "--out", first)
	buyer.act(t)
	dealRun(t, "receive", first)
	second := filepath.Join(t.TempDir(), "counter.json")
	countered := dealRun(t, "offer", "--input", writeJSON(t, battery(offerTo(seller.party.signer), "88")), "--counter-to", offered["offer"].(string), "--out", second)
	seller.act(t)
	dealRun(t, "receive", second)
	agreed := dealRun(t, "agree", countered["offer"].(string), "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(t.TempDir(), "agreement.json"))
	dealID := agreed["deal_id"].(string)
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"sell the lamp, battery at least 85","party_role":"seller","asked":{"item":"lamp","conditions":{"battery_min_pct":"85"}}}`), "--opening", writeJSON(t, v1Opening))
	out := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, `{"action":"commit","terms":{"item":"lamp","price_minor":6000,"currency":"USD","conditions":{"battery_min_pct":"88"}}}`))
	assert.Contains(t, out["card"], "you asked for 85; the buyer's counter, which your agent accepted, says 88")
}
