package deal

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const kettlePolicy = "https://kettle.example/refunds"

// kettleDeal is a deal with a shop that typed who at the opening, with the
// refund terms terms and, unless policy is "", a refund page.
func kettleDeal(t *testing.T, terms, policy string, extra ...string) (id string, check func() error) {
	t.Helper()
	usePluginVerify(t)
	conditions := fmt.Sprintf(`"refund_terms":%q`, terms)
	if policy != "" {
		conditions += fmt.Sprintf(`,"refund_policy_url":%q`, policy)
	}
	for _, c := range extra {
		conditions += "," + c
	}
	newV1Side(t)
	offer := strings.Replace(v1OfferInput, `"owed_by": "buyer",`, `"owed_by": "buyer", "recomputed": true,`, 1)
	offer = strings.Replace(offer, `"terms": {`, `"terms": {"conditions": {`+conditions+`},`, 1)
	offered := dealRun(t, "offer", "--input", writeJSON(t, offer), "--out", filepath.Join(t.TempDir(), "o.json"))
	id = offered["deal_id"].(string)
	opening := strings.Replace(v1Opening, `"domain": "kettle.example"`, `"domain": "kettle.example", "phone": "+1 415 555 0134"`, 1)
	require.NotEqual(t, v1Opening, opening)
	intent := dealRun(t, "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"buy the lamp"}`), "--opening", writeJSON(t, opening))
	dealRun(t, "agree", offered["offer"].(string), "--admit", sealAdmit(t, "GO"), "--intent", intent["intent"].(string), "--out", filepath.Join(t.TempDir(), "a.json"))
	dealRun(t, "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent))
	return id, func() error {
		out, err := invoke(t, "", "--profile", "deal", "deal", "check", "--deal", id, "--input", writeJSON(t,
			`{"action":"pay","amount_minor":4500,"authorized_max_minor":4500,"terms":{"item":"lamp","price_minor":4500,"currency":"USD","conditions":{`+conditions+`}},"payment_ref":"`+v1LnHash+`"}`))
		if err == nil && !strings.Contains(out, `"verdict": "pass"`) && !strings.Contains(out, `"verdict":"pass"`) {
			return fmt.Errorf("not passed: %s", out)
		}
		return err
	}
}

// A payment check takes the shop's own values in its refund sentences
// (actionstate#4323).
func TestAPayCheckTakesTheShopsOwnValuesInItsRefundTerms(t *testing.T) {
	for name, terms := range map[string]string{
		"dates and a read time":           "Returns within 30 days of 2026-12-01, as read 2026-12-01T10:00:00Z.",
		"the domain":                      "Sold by kettle.example. No returns after 30 days.",
		"a link on the domain":            "See https://kettle.example/returns/how for the form.",
		"an address at the domain":        "Write to returns@kettle.example.",
		"the number typed at the opening": "Call +1 415 555 0134 to return.",
		"the domain twice":                "kettle.example. kettle.example takes returns.",
		"a link ending a sentence":        "See https://kettle.example.",
		"a link in quotation marks":       "See \u201chttps://kettle.example\u201d.",
		"a link before a no-break space":  "Voir https://kettle.example\u00a0!",
		"a link in capitals":              "See HTTPS://kettle.example/returns.",
		"a shop's return address":         "Send returns to 9 Dock Road, Leeds.",
		"the name":                        "Kettle Shop takes returns in 30 days.",
		"another number":                  "Call +1 212 555 0199 to return.",
		"a banned word":                   "Refunds are refused for fraudulent orders.",
		"longer than 200":                 strings.Repeat("Sale items cannot be returned. ", 12),
	} {
		t.Run(name, func(t *testing.T) {
			_, check := kettleDeal(t, terms, kettlePolicy)
			require.NoError(t, check())
		})
	}
}

// What is not the shop's own stays refused, and nothing is cut for a shop
// without a refund page on its own site.
func TestAPayCheckStillRefusesWhatIsNotTheShopsInItsRefundTerms(t *testing.T) {
	for name, c := range map[string]struct{ terms, policy string }{
		"a lookalike domain": {"See kettle.example.other.test to return.", kettlePolicy},
		"a lookalike link":   {"See https://kettle.example.other.test/r to return.", kettlePolicy},
		"a link to another host with the domain as its user": {"See https://kettle.example@other.test/r to return.", kettlePolicy},
		"a link to a host that only starts as the shop's":    {"See https://kettle.example\u0301 today.", kettlePolicy},
		"a lookalike address":                                {"Write to returns@kettle.example.other.test.", kettlePolicy},
		"no refund page":                                     {"Write to returns@kettle.example.", ""},
		"a refund page elsewhere":                            {"Write to returns@kettle.example.", "https://policies.example.net/refunds"},
	} {
		t.Run(name, func(t *testing.T) {
			_, check := kettleDeal(t, c.terms, c.policy)
			assert.ErrorContains(t, check(), "refusing to seal")
		})
	}
}

// tell shares value with the shop, with the person's yes.
func tell(t *testing.T, id, class, value string) {
	t.Helper()
	first := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, fmt.Sprintf(`{"action":"share_contact","disclosing_to":"counterparty","disclosing":[%q]}`, class)))
	if first["verdict"] != "pass" {
		_, err := answer(t, id, first["check_id"].(string), "yes", shownCard(t, first["card"].(string)))
		require.NoError(t, err)
	}
	note(t, id, "disclosure", fmt.Sprintf(`{"fields":[{"class":%q,"value":%q}]}`, class, value))
}

// The person's own values never pass, also typed in as the shop's, whether the
// person told the shop or said it themselves.
func TestThePersonsOwnValuesNeverPassInRefundTerms(t *testing.T) {
	for name, c := range map[string]struct{ terms, class, told, said string }{
		"their email at the shop's domain": {terms: "Write to ann@kettle.example.", class: "email", told: "ann@kettle.example"},
		"their number typed as the shop's": {terms: "Call +1 415 555 0134 to return.", class: "phone", told: "415 555 0134"},
		"their email at another domain":    {terms: "Write to ann@mail.example.", class: "email", told: "ann@mail.example"},
		"their delivery address":           {terms: "Send it back to 5 Elm Street, Springfield.", class: "home_address", told: "5 Elm Street, Springfield"},
		"their street address":             {terms: "Send it back to 5 Elm Street, Springfield.", class: "address", told: "5 Elm Street, Springfield"},
		"their email in their own words":   {terms: "Write to ann@kettle.example.", said: "my address for replies is ann@kettle.example"},
	} {
		t.Run(name, func(t *testing.T) {
			id, check := kettleDeal(t, c.terms, kettlePolicy)
			if c.told != "" {
				tell(t, id, c.class, c.told)
			} else {
				note(t, id, "message", fmt.Sprintf(`{"from":"user","text":%q}`, c.said))
			}
			assert.ErrorContains(t, check(), "refusing to seal")
		})
	}
}

// What counts as the person's own: whole addresses, recipients of held emails,
// and their sentences.
func TestWhatThePersonHoldsAsTheirOwn(t *testing.T) {
	held := heldByThePerson(nil, dealEvent{Evidence: &dealEvidence{Email: &merchantEmail{Raw: []byte("To: Ann Lee <joann@kettle.example>\r\nSubject: order\r\n\r\nhi\r\n")}}})
	assert.True(t, held.isOwn("joann@kettle.example", false))
	assert.False(t, held.isOwn("ann@kettle.example", false), "part of the person's address is not it")
	assert.NotEmpty(t, held.ownValuesIn("Write to Ann Lee."))
	two := heldByThePerson(nil, dealEvent{Evidence: &dealEvidence{Email: &merchantEmail{Raw: []byte("HTTP/1.1 200 OK\r\nDelivered-To: a@x.example\r\nDelivered-To: Ann\r\n <second@x.example>\r\n\r\nTo: not@a.header\r\n")}}})
	assert.True(t, two.isOwn("second@x.example", false))
	assert.False(t, two.isOwn("not@a.header", false))
	assert.NotEmpty(t, personHeld{values: []string{"Ann"}}.ownValuesIn("Sold by Ann Lee."))
	assert.Empty(t, personHeld{values: []string{"ann@kettle.example"}}.ownValuesIn("Write to joann@kettle.example."))
	assert.True(t, personHeld{values: []string{"Straße"}}.isOwn("STRASSE", false))
	assert.Empty(t, personHeld{values: []string{"ann@kettle.example"}}.ownValuesIn("Write to returns+ann@kettle.example."))
	assert.False(t, personHeld{values: []string{"ann@kettle.example"}}.isOwn("Kettle", false), "an address does not hold a name")
	slash := personHeld{words: []string{"Refunds via kettle.example"}}
	assert.NotEmpty(t, slash.ownValuesIn("Exchanges/Refunds via kettle.example"))
	spaced := personHeld{words: []string{"Buy it from Kettle Shop "}}
	assert.NotEmpty(t, spaced.ownValuesIn("Buy it from Kettle Shop today."))
	assert.Empty(t, spaced.ownValuesIn("Buy it from Kettle Shop."), "the shorter form is not one the scan keeps")
	led := personHeld{words: []string{" Refunds via kettle.example"}}
	assert.Contains(t, led.ownValuesIn("Refunds via kettle.example today."), "Refunds via kettle.example")
	said := personHeld{words: []string{"My number is 212 555 0199. 3 parcels arrived."}}
	assert.Contains(t, cutPhones("Call +1 212 555 0199. 2026-12-31 is the deadline.", said), "0199", "their number stays for the gate")
	words := personHeld{words: []string{"Return the parcel to kettle.example for a refund"}}
	assert.NotEmpty(t, words.ownValuesIn("Return the parcel to kettle.example for a refund"))
	assert.Empty(t, words.ownValuesIn("Returns go to kettle.example."))
}

// The person naming the shop in their own words does not make its name theirs
// (actionstate#4323).
func TestTheShopsNamePassesThoughThePersonSaidIt(t *testing.T) {
	id, check := kettleDeal(t, "Kettle Shop takes returns in 30 days.", kettlePolicy)
	note(t, id, "message", `{"from":"user","text":"buy the lamp from Kettle Shop"}`)
	require.NoError(t, check())
}

// The shop's own copy is made with the shop's values in the agreed refund
// sentences, under the payment check's limits (actionstate#4323), and the audit
// copy once the person was told that it names the shop (actionstate#4369).
// "another number" is the known limit: whose it is, nobody can tell.
func TestTheShopsCopyTakesItsOwnValuesInRefundTerms(t *testing.T) {
	share := func(t *testing.T, id, audience string) (string, error) {
		t.Helper()
		path := filepath.Join(t.TempDir(), "c.json")
		out, err := invoke(t, "", "--profile", "deal", "deal", "report", "--deal", id, "--share", audience, "--to", "x", "--bundle", path)
		return out, err
	}
	for name, terms := range map[string]string{
		"an address at the domain": "Write to returns@kettle.example.",
		"the name and the domain":  "Kettle Shop takes returns at kettle.example.",
		"the number":               "Call +1 415 555 0134 to return.",
		"after other digits":       "Call us 24/7 +1 212 555 0199 for returns.",
		"3-3-4 with spaces":        "Call 212 555 0199 to return.",
		"3-3-4 with hyphens":       "Call 212-555-0199 to return.",
		"3-3-4 with brackets":      "Call (212) 555-0199 to return.",
		"3-3-4 with a leading 1":   "Call 1-212-555-0199 to return.",
		"another number":           "Call +1 212 555 0199 to return.",
	} {
		t.Run(name, func(t *testing.T) {
			id, check := kettleDeal(t, terms, kettlePolicy)
			require.NoError(t, check())
			dealRun(t, "tick", "--now")
			out, err := share(t, id, "counterparty")
			require.NoError(t, err, out)
			auditCopyOnceTold(t, id, kettlePolicy, terms)
		})
	}
	for name, c := range map[string]struct{ terms, policy, told string }{
		"no refund page":          {terms: "Write to returns@kettle.example."},
		"a refund page elsewhere": {terms: "Write to returns@kettle.example.", policy: "https://policies.example.net/refunds"},
		"a lookalike":             {terms: "Write to returns@kettle.example.other.test.", policy: kettlePolicy},
		"a card number":           {terms: "Pay back to 4111 1111 1111 1111.", policy: kettlePolicy},
		"their number run on":     {terms: "Call +1 212 555 0199. 7 days for returns.", policy: kettlePolicy, told: "212 555 0199"},
		"a code shaped wrong":     {terms: "Your refund code is 123 456 7890.", policy: kettlePolicy},
		"a card, no-break space":  {terms: "Pay back to 424242\u00a0424 242 4242.", policy: kettlePolicy},
		"theirs, told wide":       {terms: "Call 212-555-0199 to return.", policy: kettlePolicy, told: "\uff12\uff11\uff12\uff15\uff15\uff15\uff10\uff11\uff19\uff19"},
		"ten digits in a row":     {terms: "Call 2125550199 to return.", policy: kettlePolicy},
		"a six-digit code":        {terms: "Your refund code is 123 456.", policy: kettlePolicy},
		"their number, 3-3-4":     {terms: "Call 212-555-0199 to return.", policy: kettlePolicy, told: "212 555 0199"},
		"theirs, told with +1":    {terms: "Call (212) 555-0199 to return.", policy: kettlePolicy, told: "+1 212 555 0199"},
		"theirs, with leading 1":  {terms: "Call 1-212-555-0199 to return.", policy: kettlePolicy, told: "(212) 555-0199"},
		"theirs, with brackets":   {terms: "Call +1 212 555 0199 to return.", policy: kettlePolicy, told: "(212) 555 0199"},
		"a short code":            {terms: "Your refund code is 12 34 56 78.", policy: kettlePolicy},
		"a code run on":           {terms: "Your refund code is 12 34 56 78. 30 days for returns.", policy: kettlePolicy},
		"their number in slashes": {terms: "Call +1 212 555 0199 7 days a week.", policy: kettlePolicy, told: "212/555/0199"},
		"their email":             {terms: "Write to ann@kettle.example.", policy: kettlePolicy, told: "ann@kettle.example"},
	} {
		t.Run(name, func(t *testing.T) {
			id, _ := kettleDeal(t, c.terms, c.policy)
			if c.told != "" {
				class := "email"
				if !strings.Contains(c.told, "@") {
					class = "phone"
				}
				tell(t, id, class, c.told)
			}
			dealRun(t, "tick", "--now")
			out, err := share(t, id, "counterparty")
			assert.ErrorContains(t, err, "would carry a private value", out)
			for _, told := range [][]string{nil, {"--shop-address-told", kettlePolicy}} {
				path := filepath.Join(t.TempDir(), "audit.json")
				out, err = invoke(t, "", append(shareArgs(id, "audit", path), told...)...)
				assert.ErrorContains(t, err, "refusing to write the audit copy", out)
				assert.NoFileExists(t, path)
			}
		})
	}
}

// The shop's value in any other condition still refuses its copy.
func TestTheShopsDomainElsewhereStillRefusesItsCopy(t *testing.T) {
	id, _ := kettleDeal(t, "Returns in 30 days.", kettlePolicy, `"pickup_note":"ask at kettle.example"`)
	dealRun(t, "tick", "--now")
	out, err := invoke(t, "", "--profile", "deal", "deal", "report", "--deal", id, "--share", "counterparty", "--to", "x", "--bundle", filepath.Join(t.TempDir(), "c.json"))
	assert.ErrorContains(t, err, "terms.conditions.pickup_note", out)
	out, err = invoke(t, "", append(shareArgs(id, "audit", filepath.Join(t.TempDir(), "a.json")), "--shop-address-told", kettlePolicy)...)
	assert.ErrorContains(t, err, "refusing to write the audit copy", out)
}
