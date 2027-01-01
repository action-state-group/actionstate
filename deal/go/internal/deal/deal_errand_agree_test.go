package deal

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const errandPay = `{"action":"pay","payment_ref":"ord-1","amount_minor":2000,"authorized_max_minor":4500,` +
	`"who":{"name":"Kettle Shop","domain":"kettle.example"},"terms":{"item":"lamp","price_minor":4500,"currency":"USD"},"recourse":{"rail":"card","refundable":true}}`

// errandOfCheck is the errand the last errandCheck began.
var errandOfCheck string

// errandCheck is an errand with a shop's stated offer, checked: the program has
// sealed the intent and the admission and asks the person.
func errandCheck(t *testing.T) (dealID string, check map[string]any) {
	t.Helper()
	dealID = stoodOffer(t)
	check = dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, errandPay))
	return dealID, check
}

// stoodOffer is an errand with a shop's stated offer, not yet checked.
func stoodOffer(t *testing.T) (dealID string) {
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
	errandOfCheck = errand
	return dealID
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
	assert.Contains(t, check["card"], "your yes agrees to the offer")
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

// A yes taken back, a replaced check, an answer without the person's words and
// a paper that came later seal no agreement.
func TestAnErrandIsNotAgreedOnAYesThatNoLongerStands(t *testing.T) {
	for name, then := range map[string]func(t *testing.T, dealID string, check map[string]any){
		"taken back": func(t *testing.T, dealID string, check map[string]any) {
			answerErrand(t, dealID, "proceed", check)
			answerErrand(t, dealID, "hold", check)
		},
		"no words of theirs": func(t *testing.T, dealID string, check map[string]any) {
			dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed",
				"--shown-card", shownCard(t, check["card"].(string)))
		},
		"replaced": func(t *testing.T, dealID string, check map[string]any) {
			answerErrand(t, dealID, "proceed", check)
			dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, errandPay))
		},
		"a lower amount than the most it may take": func(t *testing.T, dealID string, check map[string]any) {
			answerErrand(t, dealID, "proceed", check)
			dealRun(t, "note", "--from", "person", "--words", "a new top amount", "--deal", errandOfCheck,
				"--input", writeJSON(t, `{"max_total_minor":4400,"currency":"USD"}`))
		},
		"a lower amount in another currency": func(t *testing.T, dealID string, check map[string]any) {
			answerErrand(t, dealID, "proceed", check)
			dealRun(t, "note", "--from", "person", "--words", "a new top amount", "--deal", errandOfCheck,
				"--input", writeJSON(t, `{"max_total_minor":9000,"currency":"EUR"}`))
		},
		"a later paper": func(t *testing.T, dealID string, check map[string]any) {
			answerErrand(t, dealID, "proceed", check)
			dealRun(t, "note", "--from", "person", "--words", "never more than 10 dollars", "--deal", errandOfCheck,
				"--input", writeJSON(t, `{"max_total_minor":1000,"currency":"USD"}`))
		},
	} {
		t.Run(name, func(t *testing.T) {
			dealID, check := errandCheck(t)
			then(t, dealID, check)
			_, err := invoke(t, "", append([]string{"--profile", "deal", "deal"}, errandSend(dealID, check)...)...)
			assert.Error(t, err)
			assert.False(t, agreed(t, dealID))
		})
	}
}

// An amount lowered again after a yes to a payment already over it is asked
// again.
func TestAnErrandAmountLoweredAgainStopsTheSend(t *testing.T) {
	dealID, _ := errandCheck(t)
	lower := func(to string) {
		dealRun(t, "note", "--from", "person", "--words", "a new top amount", "--deal", errandOfCheck,
			"--input", writeJSON(t, `{"max_total_minor":`+to+`,"currency":"USD"}`))
	}
	lower("4000")
	check := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, errandPay))
	assert.Contains(t, check["card"], "$40")
	answerErrand(t, dealID, "proceed", check)
	lower("2500")
	assert.Contains(t, v1Err(t, errandSend(dealID, check)...), "$25")
	assert.False(t, agreed(t, dealID))
}

// The amount said is held to the most a payment may take: the authorized
// maximum, or the price times the quantity, whichever is more.
func TestAnErrandAmountHoldsTheMostThatMayBeTaken(t *testing.T) {
	for name, pay := range map[string]string{
		"the authorized maximum": `"amount_minor":2000,"authorized_max_minor":4500,"terms":{"item":"lamp","price_minor":2000,"currency":"USD"}`,
		"price times quantity":   `"amount_minor":2000,"authorized_max_minor":2000,"terms":{"item":"lamp","price_minor":2250,"quantity":2,"currency":"USD"}`,
		"no currency said":       `"amount_minor":4500,"authorized_max_minor":4500,"terms":{"item":"lamp","price_minor":4500}`,
	} {
		t.Run(name, func(t *testing.T) {
			dealID, _ := errandCheck(t)
			limit, say := `{"max_total_minor":4200,"currency":"USD"}`, "more than the $42"
			if name == "no currency said" {
				// The offer's currency stands, and a larger number in another one
				// holds nothing.
				limit, say = `{"max_total_minor":9000,"currency":"EUR"}`, "this payment is in USD"
			}
			dealRun(t, "note", "--from", "person", "--words", "a new top amount", "--deal", errandOfCheck, "--input", writeJSON(t, limit))
			check := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, `{"action":"pay","payment_ref":"ord-1",`+pay+`,`+
				`"who":{"name":"Kettle Shop","domain":"kettle.example"},"recourse":{"rail":"card","refundable":true}}`))
			assert.Contains(t, check["card"], say)
		})
	}
}

// A date the shop never named passes with one line in the report's answer.
func TestAPassedDateTheShopNeverNamedIsSaid(t *testing.T) {
	dealID, check := errandCheck(t)
	answerErrand(t, dealID, "proceed", check)
	dealRun(t, errandSend(dealID, check)...)
	assert.NotContains(t, dealRun(t, "report", "--deal", dealID), "dates_note")
	later(t, 200*time.Hour)
	assert.Contains(t, dealRun(t, "report", "--deal", dealID)["dates_note"], "the seller never named it")
}

// An offer whose time to agree ran out is not agreed, and the refusal says
// whose date that was.
func TestAnOfferPastItsUnnamedTimeToAgreeSaysSo(t *testing.T) {
	dealID, _ := errandCheck(t)
	later(t, 25*time.Hour)
	check := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, errandPay))
	answerErrand(t, dealID, "proceed", check)
	assert.Contains(t, v1Err(t, errandSend(dealID, check)...), "the seller never named it")
	assert.False(t, agreed(t, dealID))
}

// later moves the clock on for the rest of the test.
func later(t *testing.T, by time.Duration) {
	t.Helper()
	setClock(t, frozenAt(cli.Clock().Add(by)))
}

// Sharing details before paying states no way to pay. The rules then read it
// from the payment check, the one the person's card shows.
func TestAnErrandSharedWithBeforeThePaymentCanStillBePaid(t *testing.T) {
	for name, share := range map[string]string{
		"the share states a way to pay that the payment does not use": `{"action":"share_contact","disclosing_to":"counterparty","disclosing":["home_address"],"who":{"domain":"kettle.example"},"recourse":{"rail":"card","refundable":false}}`,
		"the share names the shop":                                    `{"action":"share_contact","disclosing_to":"counterparty","disclosing":["home_address"],"who":{"name":"Kettle Shop","domain":"kettle.example"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			dealID := stoodOffer(t)
			first := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, share))
			answerErrand(t, dealID, "proceed", first)
			check := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, errandPay))
			require.Equal(t, "pause", check["verdict"], "%v", check)
			assert.Contains(t, check["card"], "on the card rail · refundable")
			answerErrand(t, dealID, "proceed", check)
			assert.NotEmpty(t, dealRun(t, errandSend(dealID, check)...)["sent"])
			assert.True(t, agreed(t, dealID))
		})
	}
}

// A payment whose way to pay nobody stated is refused, with or without a share
// before it.
func TestAnErrandPaymentWithNoStatedWayToPayIsRefused(t *testing.T) {
	bare := strings.Replace(errandPay, `,"recourse":{"rail":"card","refundable":true}`, "", 1)
	for _, before := range []string{"", `{"action":"share_contact","disclosing_to":"counterparty","disclosing":["home_address"],"who":{"name":"Kettle Shop","domain":"kettle.example"}}`} {
		dealID := stoodOffer(t)
		if before != "" {
			dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, before))
		}
		assert.Contains(t, v1Err(t, "check", "--deal", dealID, "--input", writeJSON(t, bare)), "retail rules do not admit")
		assert.False(t, agreed(t, dealID))
	}
}

// A first check that names the shop by nothing the rules match by seals nothing, so the errand can still be
// checked.
func TestAnErrandsFirstCheckNamesTheShop(t *testing.T) {
	dealID := stoodOffer(t)
	assert.Contains(t, v1Err(t, "check", "--deal", dealID, "--input",
		writeJSON(t, `{"action":"share_contact","disclosing_to":"counterparty","disclosing":["home_address"],"who":{"name":"Kettle Shop"}}`)), "who it is with")
	assert.Equal(t, "pause", dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, errandPay))["verdict"])
}

// A run stopped between the admission event and its admit is finished by the
// next payment check, and the errand can be agreed.
func TestAnErrandsStoppedAdmissionIsFinishedAtTheNextCheck(t *testing.T) {
	dealID := stoodOffer(t)
	orig := admissionStored
	admissionStored = func() error { return errors.New("stopped") } //nolint:antislop // the only way to stop a run between the two writes
	t.Cleanup(func() { admissionStored = orig })                    //nolint:antislop // puts the hook back
	v1Err(t, "check", "--deal", dealID, "--input", writeJSON(t, errandPay))
	admissionStored = orig //nolint:antislop // the only way to stop a run between the two writes
	check := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, errandPay))
	answerErrand(t, dealID, "proceed", check)
	assert.NotEmpty(t, dealRun(t, errandSend(dealID, check)...)["sent"])
	assert.True(t, agreed(t, dealID))
}

// A payment the rules refused leaves no way to pay behind: the next one is
// judged by its own.
func TestAnErrandRefusedForOneWayToPayCanBePaidAnother(t *testing.T) {
	dealID := stoodOffer(t)
	kept := strings.Replace(errandPay, `"refundable":true`, `"refundable":false`, 1)
	assert.Contains(t, v1Err(t, "check", "--deal", dealID, "--input", writeJSON(t, kept)), "retail rules do not admit")
	check := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, errandPay))
	answerErrand(t, dealID, "proceed", check)
	assert.NotEmpty(t, dealRun(t, errandSend(dealID, check)...)["sent"])
	assert.True(t, agreed(t, dealID))
}
