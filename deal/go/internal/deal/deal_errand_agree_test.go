package deal

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// errandCheck is an errand with a shop's stated offer, checked: the program has
// sealed the intent and the admission and asks the person.
func errandCheck(t *testing.T) (dealID string, check map[string]any) {
	t.Helper()
	newV1Side(t)
	keys := pinAdapter(t, checkerPrints("allow", passFinding), checkerPrints("allow", passFinding), nil)
	out, err := approveRetail(t, keys, "allow")
	require.NoError(t, err, out)
	errand := dealRun(t, "note", "--from", "person", "--words", "buy the lamp, at most 50 dollars",
		"--input", writeJSON(t, `{"item":"lamp","max_total_minor":5000,"currency":"USD"}`))["deal_id"].(string)
	made := dealRun(t, "note", "--from", "shop", "--deal", errand,
		"--input", writeJSON(t, `{"item":"lamp","price_minor":4500,"currency":"USD","paid_by":"card"}`))
	dealID = made["offer_deal_id"].(string)
	check = dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, `{"action":"pay","payment_ref":"ord-1","amount_minor":4500,"authorized_max_minor":4500,`+
		`"who":{"name":"Kettle Shop","domain":"kettle.example"},"terms":{"item":"lamp","price_minor":4500,"currency":"USD"},"recourse":{"rail":"card","refundable":true}}`))
	return dealID, check
}

func errandSend(dealID string, check map[string]any) []string {
	return []string{"settle", "--deal", dealID, "--check", check["check_id"].(string), "--sent", "--payment-ref-type", "acp.order_id", "--payment-ref", "ord-1"}
}

func agreed(t *testing.T, dealID string) (yes bool) {
	t.Helper()
	withSession(t, func(s *dealSession) {
		d, err := s.v1DealOf(t.Context(), dealID)
		require.NoError(t, err)
		yes = d != nil && d.OwnAgreementID != ""
	})
	return yes
}

func answerErrand(t *testing.T, dealID, choice string, check map[string]any) {
	t.Helper()
	dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", choice,
		"--said", choice, "--shown-card", shownCard(t, check["card"].(string)))
}

// The yes to an errand's first payment seals the agreement, and only then.
func TestAnErrandsYesSealsTheAgreementBeforeTheSend(t *testing.T) {
	dealID, check := errandCheck(t)
	require.Equal(t, "pause", check["verdict"], "%v", check)
	assert.Contains(t, check["card"], "retail rules allowed this order")
	assert.Contains(t, check["next"], "seals the agreement")
	assert.False(t, agreed(t, dealID), "a check agrees nothing")
	answerErrand(t, dealID, "proceed", check)
	assert.False(t, agreed(t, dealID), "noting the yes agrees nothing")
	assert.NotEmpty(t, dealRun(t, errandSend(dealID, check)...)["sent"])
	assert.True(t, agreed(t, dealID))
}

// With no yes, or a no, nothing is agreed and nothing is sent.
func TestAnErrandWithoutAYesIsNotAgreed(t *testing.T) {
	for _, choice := range []string{"", "hold"} {
		t.Run("answer "+choice, func(t *testing.T) {
			dealID, check := errandCheck(t)
			if choice != "" {
				answerErrand(t, dealID, choice, check)
			}
			assert.Contains(t, v1Err(t, errandSend(dealID, check)...), "no agreement of yours")
			assert.False(t, agreed(t, dealID))
		})
	}
}

func TestAPersonsRequestKeepsAnAmountOnlyWithItsCurrency(t *testing.T) {
	newV1Side(t)
	for _, bad := range []string{`{"max_total_minor":5000}`, `{"max_total_minor":0,"currency":"USD"}`, `{"price_minor":5}`} {
		_, err := invoke(t, "", "--profile", "deal", "deal", "note", "--from", "person", "--words", "a lamp", "--input", writeJSON(t, bad))
		assert.Error(t, err, bad)
	}
}
