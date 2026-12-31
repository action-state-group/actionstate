// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const agreedAccount = "GB29NWBK60161331926819"

// invoiceDeal is an agreed purchase paid by invoice to an agreed account.
func invoiceDeal(t *testing.T) string {
	t.Helper()
	newV1Side(t)
	offer := strings.Replace(v1OfferInput, `"currency": "USD"},`, `"currency": "USD", "price_minor": 6000, "conditions": {"bank_account": "`+agreedAccount+`"}},`, 1)
	offered := dealRun(t, "offer", "--input", writeJSON(t, offer), "--out", filepath.Join(t.TempDir(), "o.json"))
	id := offered["deal_id"].(string)
	intent := dealRun(t, "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"buy the lamp"}`), "--opening", writeJSON(t, strings.Replace(v1Opening, `"card"`, `"invoice"`, 1)))
	dealRun(t, "agree", offered["offer"].(string), "--admit", sealAdmit(t, "GO"), "--intent", intent["intent"].(string), "--out", filepath.Join(t.TempDir(), "a.json"))
	return id
}

func steps(t *testing.T, id string) (n int) {
	t.Helper()
	withSession(t, func(s *dealSession) {
		events, err := s.v1Events(t.Context(), id)
		require.NoError(t, err)
		n = len(events)
	})
	return n
}

// The first refusal names all that the invoice has to fill, and a second call
// built from it runs. The account comes from the invoice, so another one than
// the agreed pauses, as a change and not as the agent's pick (actionstate#4289).
func TestAFirstRefusalIsEnoughToBuildTheCheck(t *testing.T) {
	for name, account := range map[string]string{"agreed": agreedAccount, "another": "GB29NWBK60161331926820", "none": ""} {
		t.Run(name, func(t *testing.T) {
			id := invoiceDeal(t)
			before := steps(t, id)
			err := v1Err(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","amount_minor":6000}`))
			for _, member := range []string{"payment_ref", "authorized_max_minor", "terms.conditions.bank_account"} {
				assert.Equal(t, 1, strings.Count(err, `"`+member+`"`), "%s in %s", member, err)
			}
			assert.True(t, strings.HasSuffix(err, correctableInput), err)
			assert.Equal(t, before, steps(t, id), "nothing was sealed")

			check := dealCheckOf(t, id, `{"action":"pay","amount_minor":6000,"payment_ref":"INV-A1","authorized_max_minor":6000,"terms":{"conditions":{"bank_account":"`+account+`"}}}`)
			var rules []string
			for _, d := range check["differences"].([]any) {
				d := d.(map[string]any)
				if d["field"] == "conditions.bank_account" {
					rules = append(rules, d["rule"].(string))
				}
			}
			switch name {
			case "agreed":
				assert.Empty(t, rules)
			case "another":
				assert.Equal(t, "pause", check["verdict"])
				assert.Equal(t, []string{"terms_changed"}, rules)
				assert.NotContains(t, check["card"], "which you didn't name")
				assert.NotContains(t, attributeWords(check, "picked_by_agent"), "account")
				report := dealRun(t, "report", "--deal", id)
				assert.NotContains(t, string(pv1Marshal(t, report)), "the agent picked, not you: bank account")
			case "none":
				assert.Equal(t, "pause", check["verdict"])
				assert.Equal(t, []string{ruleTermsNotCompared}, rules)
			}
		})
	}
}

// Every missing and every wrong member is named once, in one refusal, and no
// value of the input is repeated.
func TestARefusalNamesEveryFaultOfTheInput(t *testing.T) {
	id := invoiceDeal(t)
	const mail = "eve@mail.example"
	err := v1Err(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","currency":"USD","note":"x","amount_minor":6000,"fee_minor":5,"disclosing":["`+mail+`"],"recourse":{"rail":"`+mail+`","refundable":true},"who":{"domain_age_days":3},"`+mail+`":1,"terms":{"colour":"red","quantity":0,"handover":"drone","conditions":{"`+mail+`":"a","Bad Name":"b","bank_account":""}}}`))
	for _, want := range []string{"accept: currency, note, terms.colour, 1 whose name is not a field's (", `"payment_ref",`, `"authorized_max_minor",`, "terms.quantity", "terms.handover", "2 in terms.conditions", "fee_minor", "website's age", "never its value"} {
		assert.Equal(t, 1, strings.Count(err, want), "%s in %s", want, err)
	}
	assert.NotContains(t, err, mail)
	assert.Equal(t, 1, strings.Count(err, strings.TrimSpace(correctableInput)))
	err = v1Err(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"cancel","payment_ref":"INV-A1","payment_ref_after_payment":true}`))
	assert.Contains(t, err, "payment_ref goes on a pay check only")
	assert.Contains(t, err, "payment_ref_after_payment goes on a pay check only")
}

// One fault keeps the words it had, and says that it can be corrected.
func TestASingleFaultKeepsItsWords(t *testing.T) {
	id := invoiceDeal(t)
	const mail = "eve@mail.example"
	pay := func(more string) string {
		return `{"action":"pay","amount_minor":6000,"terms":{"conditions":{"bank_account":""}},"payment_ref":"INV-A1"` + more + `}`
	}
	for in, want := range map[string]string{
		pay(``):                                                      "a pay by invoice must state authorized_max_minor",
		pay(`,"authorized_max_minor":5000`):                          "is less than amount_minor",
		pay(`,"authorized_max_minor":-1`):                            "authorized_max_minor must not be negative",
		pay(`,"authorized_max_minor":6000,"fee_minor":5`):            "fee_minor is a cancellation fee",
		pay(`,"recourse":{"rail":"` + mail + `","refundable":true}`): "a pay by the rail stated must state authorized_max_minor",
		strings.Replace(pay(`,"authorized_max_minor":6000`), `"payment_ref":"INV-A1",`, ``, 1):         "records payment_ref, the reference fixed before paying",
		`{"action":"cancel","currency":"USD"}`:                                                         "does not accept: currency",
		`{"action":"cancel","payment_ref":"INV-A1"}`:                                                   "payment_ref goes on a pay check only",
		`{"action":"cancel","terms":{"quantity":0}}`:                                                   "a quantity below one",
		`{"action":"cancel","terms":{"conditions":{"` + mail + `":"x"}}}`:                              "condition names must be lowercase words",
		`{"action":"cancel","disclosing_to":"counterparty"}`:                                           "go with a share check",
		`{"action":"share_contact","disclosing":["name"]}`:                                             `a share check needs "disclosing_to"`,
		`{"action":"share_contact","disclosing_to":"counterparty"}`:                                    `needs "disclosing"`,
		`{"action":"share_contact","disclosing_to":"other","disclosing":["name"]}`:                     "needs a recipient",
		`{"action":"share_contact","disclosing_to":"` + mail + `","disclosing":["name"]}`:              "disclosing_to must be",
		`{"action":"share_contact","disclosing_to":"counterparty","disclosing":["` + mail + `"]}`:      "never its value",
		`{"action":"share_contact","disclosing_to":"counterparty","disclosing":["name","credential"]}`: "mixes contact details and credentials",
		`{"action":"share_contact","disclosing_to":"counterparty","disclosing":["credential"]}`:        "goes with action share_credentials",
	} {
		err := v1Err(t, "check", "--deal", id, "--input", writeJSON(t, in))
		assert.Contains(t, err, want, in)
		assert.True(t, strings.HasSuffix(err, correctableInput), err)
		assert.NotContains(t, err, mail)
	}
}

// What is no input to correct never says that it is.
func TestOtherRefusalsAreNotCorrectable(t *testing.T) {
	id := invoiceDeal(t)
	pay := `{"action":"pay","amount_minor":6000,"payment_ref":"INV-A1","authorized_max_minor":6000,"terms":{"conditions":{"bank_account":"","note":"kettle.example"}}}`
	err := v1Err(t, "check", "--deal", id, "--input", writeJSON(t, pay))
	assert.Contains(t, err, "refusing to seal")
	assert.NotContains(t, err, strings.TrimSpace(correctableInput))
	err = v1Err(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"sign"}`))
	assert.Contains(t, err, "not a point of no return")
	assert.NotContains(t, err, strings.TrimSpace(correctableInput))
	t.Setenv(dealCheckURLEnv, "http://checker.example")
	err = v1Err(t, "check", "--deal", id, "--input", writeJSON(t, strings.Replace(pay, `,"note":"kettle.example"`, "", 1)))
	assert.Contains(t, err, "must use https")
	assert.NotContains(t, err, strings.TrimSpace(correctableInput))
}

// The payment gate, on a deal whose shop named another buyer.
func TestThePaymentGateIsNotCorrectable(t *testing.T) {
	h := namesAgreed(t, "seller", false)
	err := v1Err(t, h.payCheck(t)...)
	assert.Contains(t, err, "I haven't paid.")
	assert.NotContains(t, err, strings.TrimSpace(correctableInput))
}

// A closed deal takes no check, however wrong its input is.
func TestAClosedDealIsNotCorrectable(t *testing.T) {
	dealFixture(t)
	id := openMerchantDeal(t)
	dealRun(t, "close", "--deal", id, "--input", writeJSON(t, `{"status":"received","delivered":{"item":"sticker pack"}}`))
	err := v1Err(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"cancel","terms":{"quantity":0}}`))
	assert.Contains(t, err, closedDealRefusal)
	assert.NotContains(t, err, strings.TrimSpace(correctableInput))
}

// A blank handover is none, and an account noted earlier is held to its form
// in a payment that states no terms.
func TestWhatTheInputLeavesOutIsReadAsBefore(t *testing.T) {
	id := invoiceDeal(t)
	dealCheckOf(t, id, `{"action":"cancel","terms":{"handover":" "}}`)
	noted := placeDealOffering(t, offerTo).dealID
	dealRun(t, "note", "--deal", noted, "--kind", "change", "--input", writeJSON(t, `{"source":"the bank","terms":{"conditions":{"bank_account":"unknown-to-me"}}}`))
	err := v1Err(t, "check", "--deal", noted, "--input", writeJSON(t, `{"action":"pay","amount_minor":4500,"authorized_max_minor":4500,"payment_ref":"R-1"}`))
	assert.Contains(t, err, "is not an account number")
}

// The result of a refusal to correct tells the agent nothing to stop for and
// has no sentence for the person.
func TestARefusalToCorrectIsSilent(t *testing.T) {
	id := invoiceDeal(t)
	out, err := invoke(t, "", "--profile", "deal", "deal", "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","amount_minor":6000}`))
	require.ErrorIs(t, err, cli.ErrInput)
	var got map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &got), out)
	assert.True(t, strings.HasSuffix(got["error"].(string), correctableInput))
	assert.Equal(t, true, got["retryable"])
	assert.Equal(t, false, got["proceed"])
	for _, absent := range []string{"hold", "say", "ask", "card", "check_id"} {
		assert.NotContains(t, got, absent)
	}
}

// A member of the wrong type is named with the unknown and the missing ones.
func TestAWrongTypeIsNamedWithTheOthers(t *testing.T) {
	id := invoiceDeal(t)
	err := v1Err(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","amount_minor":"6000","authorized_max_minor":"6000","disclosing":"name","terms":{"colour":"red","conditions":{"note":7}}}`))
	for _, want := range []string{" amount_minor is of the wrong type: it takes a whole number", "authorized_max_minor is of the wrong type", "disclosing is of the wrong type: it takes a list", "terms.conditions", "is of the wrong type: it takes text", "terms.colour", `"payment_ref",`, `"authorized_max_minor",`, `"terms.conditions.bank_account",`, correctableInput} {
		assert.Contains(t, err, want)
	}
	assert.NotContains(t, err, "6000")
	// No recovery makes an input pass that is not one JSON object.
	before := steps(t, id)
	for _, in := range []string{`{"action":"cancel"} trailing`, `{"action":"cancel"}{"action":"cancel"}`, `null`, `[]`} {
		_, err := invoke(t, "", "--profile", "deal", "deal", "check", "--deal", id, "--input", writeJSON(t, in))
		assert.Error(t, err, in)
	}
	assert.Equal(t, before, steps(t, id))
}

// A short name noted for the seller refuses the place it is a word of, and no
// place that only has its letters.
func TestAShortNameRefusesOnlyItsOwnWord(t *testing.T) {
	for _, c := range []struct {
		place, name string
		held        bool
	}{
		{"14 Calder Yard", "Al", false}, {"Al, 14 Calder Yard", "Al", true}, {"14 Calder Yard (AL)", "al", true},
		{"14 Calder Al", "Al", true}, {"Calal al", "Al", true}, {"14\u5c71\u7530", "\u5c71", false},
		{"14 Calderyard", "Calder", true}, {"Gro\u00dfmarkt 1", "Gro\u00df", false}, {"Gro\u00df, Markt 1", "Gro\u00df", true}, {"\u5c71\u7530\u753a 14", "\u5c71\u7530", false},
	} {
		assert.Equal(t, c.held, holdsWords(c.place, c.name), "%q in %q", c.name, c.place)
	}
}

// Each entry of a list or of the conditions is judged alone: the good ones
// stay, and every bad one is named, by its place when its name may be private.
func TestEveryEntryOfTheInputIsJudgedAlone(t *testing.T) {
	var snap dealSnapshot
	got, err := decodeCheckInput([]byte(`{"action":"pay","amount_minor":60.5,"quantity":1,"authorized_max_minor":6000,
		"disclosing":["phone",7,"name",{}],"who":[],"terms":{"quantity":"1","conditions":{"note":7,"colour":false,"bank_account":"","a@b.example":1}}}`), &snap)
	require.NoError(t, err)
	for _, want := range []string{"amount_minor is of", "disclosing[1] is of", "disclosing[3] is of", "who is of the wrong type: it takes an object",
		"terms.quantity is of", "terms.conditions.note is of", "terms.conditions.colour is of", "a member of terms.conditions is of", "does not accept: quantity ("} {
		assert.Contains(t, got, want)
	}
	assert.NotContains(t, got, "a@b.example")
	assert.Equal(t, []string{"phone", "name"}, snap.Disclosing)
	assert.Equal(t, map[string]string{"bank_account": ""}, snap.Terms.Conditions)
	assert.Nil(t, snap.AmountMinor)
}

// A bank's name in the account's place is an input to correct on the order
// check and on the payment check, not a changed account to ask the person
// about. The account itself, "" and the very words agreed are none.
func TestABanksNameIsNoAccount(t *testing.T) {
	id := invoiceDeal(t)
	order := func(account string) string {
		return `{"action":"commit","amount_minor":6000,"recourse":{"rail":"invoice","refundable":true},"terms":{"item":"lamp","price_minor":6000,"currency":"USD","conditions":{"bank_account":"` + account + `"}}}`
	}
	pay := func(account string) string {
		return strings.Replace(order(account), `"commit",`, `"pay","payment_ref":"INV-7","authorized_max_minor":6000,`, 1)
	}
	before := steps(t, id)
	for in, paper := range map[string]string{order("First Example Bank"): "the seller's confirmation states", pay("First Example Bank"): "the invoice states"} {
		err := v1Err(t, "check", "--deal", id, "--input", writeJSON(t, in))
		assert.Contains(t, err, "is not an account number")
		assert.Contains(t, err, paper)
		assert.True(t, strings.HasSuffix(err, correctableInput), err)
		assert.NotContains(t, err, "First Example")
	}
	assert.Equal(t, before, steps(t, id))
	for _, account := range []string{agreedAccount, ""} {
		dealCheckOf(t, id, order(account))
		dealCheckOf(t, id, pay(account))
	}
	words := dealState{agreed: dealTerms{Conditions: map[string]string{bankAccountCondition: "the usual one"}}}
	same := dealSnapshot{Action: "commit", Terms: &dealTerms{Conditions: map[string]string{bankAccountCondition: "The usual one"}}}
	assert.Empty(t, wrongInCheck(same, []byte(`{}`), words, nil, true))
}

// A field's name is read in any case, and named as it was written; a name
// where any is taken is shown only when it is a plain word.
func TestAWrongTypeIsNamedByItsPathInAnyCase(t *testing.T) {
	var snap dealSnapshot
	undecoded, err := decodeCheckInput([]byte(`{"action":"pay","Amount_minor":"6000","Terms":{"quantity":"2","conditions":{"call 415 555 0100":7,"color":8}},"4155550100":1}`), &snap)
	require.NoError(t, err)
	assert.Contains(t, undecoded, "Amount_minor is of the wrong type")
	assert.Contains(t, undecoded, "Terms.quantity is of the wrong type")
	assert.Contains(t, undecoded, "Terms.conditions.color is of the wrong type")
	assert.Contains(t, undecoded, "a member of Terms.conditions is of the wrong type")
	assert.Contains(t, undecoded, "1 whose name is not a field's")
	assert.NotContains(t, undecoded, "555")
	assert.Equal(t, "pay", snap.Action)
}
