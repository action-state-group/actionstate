package deal

import (
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
)

// A street or postal address the shop's email holds refuses a shared copy
// that carries it in any field a party types, whichever part of the email
// holds it.
func TestAShareRefusesAnEmailsStreetAddressInATypedField(t *testing.T) {
	const address = "482 Larkspur Lane, Fernhollow"
	fieldsOf := func(address string) map[string]string {
		return map[string]string{
			"carrier":               fmt.Sprintf(`{"body":{"carrier":%q}}`, address),
			"adjudicator rules url": fmt.Sprintf(`{"body":{"adjudicator":{"rules_url":%q}}}`, "https://rules.test/?at="+url.QueryEscape(address)),
			"adjudicator key id":    fmt.Sprintf(`{"body":{"adjudicator":{"key_id":%q}}}`, address),
			"witness url":           fmt.Sprintf(`{"body":{"witnesses":[{"url":%q}]}}`, "https://witness.test/?at="+url.PathEscape(address)),
		}
	}
	for name, email := range map[string]string{
		"html only": emailOfParts("alternative", emailPart("text/plain", "Please view this email in a browser."),
			emailPart("text/html", "<p>Ship to:</p><p>482 Larkspur Lane<br>Fernhollow</p>")),
		"plain":  emailOfParts("mixed", emailPart("text/plain", "Order 10423 ships to "+address)),
		"po box": emailOfParts("mixed", emailPart("text/plain", "Returns: P.O. Box 77, Fernhollow")),
	} {
		events := []sealedEvent{{Event: dealEvent{Evidence: &dealEvidence{Email: &merchantEmail{Raw: []byte(email)}}}}}
		gate := func(page string) error {
			return v1GateScrubbed([]byte(page), events, dealprofile.AudienceAdjudicator)
		}
		fields := fieldsOf(address)
		if name == "po box" {
			fields = fieldsOf("P.O. Box 77")
		} else {
			fields["rail"] = `{"body":{"rail":"larkspur"}}`
		}
		for field, page := range fields {
			assert.Error(t, gate(page), "%s: %s", name, field)
		}
	}
}

// The order number of an email that also holds an address still stands as the
// payment's reference.
func TestAnOrderNumberBesideAnAddressIsStillAReference(t *testing.T) {
	email := emailOfParts("mixed", emailPart("text/plain", "Order 739142\r\nShipping address\r\nDr. Jane Smith\r\n100 Market Street"))
	events := []sealedEvent{{Event: dealEvent{Evidence: &dealEvidence{Email: &merchantEmail{Raw: []byte(email), Parsed: merchantEmailParsed{OrderID: "739142"}}}}}}
	leg := []byte(`{"payment_ref":{"type":"x-deal-v1.merchant_order","value":"739142"}}`)
	assert.NoError(t, v1GateScrubbed(leg, events, dealprofile.AudienceAdjudicator))
	// The same as one line, as an HTML table reads.
	for _, body := range []string{"Order 73914 Shipping address Dr. Jane Smith", "Ref 73914 Mr Church Road", "Order AB-73914 Mr Church Road"} {
		events[0].Event.Evidence.Email = &merchantEmail{Raw: []byte(emailOfParts("mixed", emailPart("text/plain", body))), Parsed: merchantEmailParsed{OrderID: "73914"}}
		assert.NoError(t, v1GateScrubbed([]byte(`{"payment_ref":{"type":"x-deal-v1.merchant_order","value":"73914"}}`), events, dealprofile.AudienceAdjudicator), body)
	}
}

// An ordinary sentence with a number in it is no address.
func TestASentenceIsNotAStreetAddress(t *testing.T) {
	for _, text := range []string{"Order 739142 is on the way", "1 gift card on the way", "2 items are on the way", "Order 73914\nShipping address\nDr. Jane Smith", "Order 73914 Shipping address Dr. Jane Smith", "Order AB-73914 Mr Church Road", "Ref #73914 Mr Church Road"} {
		assert.Empty(t, gateAddresses(text), text)
	}
	assert.Equal(t, []string{"3 The Green Road"}, gateAddresses("Deliver to 3 The Green Road today"))
}

// An ordinary carrier, host or rail is not an address, also beside an email
// whose footer holds one.
func TestAShopsFooterAddressRefusesNoOrdinaryValue(t *testing.T) {
	email := emailOfParts("mixed", emailPart("text/plain",
		"Your 2 items are on the way. Order 739142 is on the way. 1 gift card on the way.\r\nShop Example, 100 Lightning Lane, Springfield\r\n100 Market Street, Springfield"))
	events := []sealedEvent{{Event: dealEvent{Evidence: &dealEvidence{Email: &merchantEmail{Raw: []byte(email)}}}}}
	for _, page := range []string{
		`{"body":{"carrier":"Royal Mail"}}`,
		`{"body":{"carrier":"Market Street Couriers"}}`,
		`{"body":{"adjudicator":{"rules_url":"https://springfield.example/market/rules"}}}`,
		`{"body":{"witnesses":[{"url":"https://witness.example/log"}]}}`,
		`{"body":{"rail":"lightning"}}`,
		`{"body":{"rail":"simulated"}}`,
		`{"body":{"rail":"card"}}`,
	} {
		require.NoError(t, v1GateScrubbed([]byte(page), events, dealprofile.AudienceAdjudicator), page)
	}
}

func disputeOfferAt(key, rules string) string {
	return strings.Replace(oneForum(key), "https://rules.test/r", rules, 1)
}

// End to end: an agreement whose adjudicator fields hold the address writes no
// copy for that adjudicator.
func TestAnAdjudicatorsCopyNamingTheEmailsStreetIsNotWritten(t *testing.T) {
	const street = "482 Larkspur Lane"
	h := agreedBoth(t, func(key string) string {
		return disputeOfferAt(key, "https://rules.test/?at="+url.QueryEscape(street))
	})
	h.buyer.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1Intent), "--opening", writeJSON(t, v1Opening))
	dealRun(t, "note", "--deal", h.dealID, "--kind", "evidence", "--email", writeFile(t, "m.eml", []byte(emailOfParts("alternative",
		emailPart("text/plain", "Please view this email in a browser."),
		emailPart("text/html", "<p>"+street+"</p>")))))
	out := filepath.Join(t.TempDir(), "copy.json")
	refusal := v1Err(t, "report", "--deal", h.dealID, "--share", "adjudicator", "--to", "the adjudicator", "--bundle", out)
	assert.Contains(t, refusal, "private value")
	assert.NoFileExists(t, out)
}

// Honest orders are written for all three copies: a product named like an
// address, and an agreed delivery address the shop's confirmation repeats.
// The same address typed into the adjudicator's rules URL is refused.
func TestAnHonestOrderIsStillSharedBesideTheShopsEmail(t *testing.T) {
	const street = "482 Larkspur Lane"
	agreed := `"item": "lamp", "conditions": {"delivery_address": "` + street + `, Fernhollow"}`
	for _, c := range []struct {
		name, terms, body, rules string
		refused                  bool
	}{
		{name: "hard drive", terms: `"item": "Seagate 4 TB Portable Hard Drive"`, body: "Your Seagate 4 TB Portable Hard Drive has shipped"},
		{name: "flash drive", terms: `"item": "Kingston 64 GB USB Flash Drive"`, body: "Kingston 64 GB USB Flash Drive x1"},
		{name: "agreed address", terms: agreed, body: "Delivering to " + street + ", Fernhollow"},
		{name: "agreed address typed", terms: agreed, body: "Delivering to " + street + ", Fernhollow", rules: street, refused: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := agreedBoth(t, func(key string) string {
				offer := oneForum(key)
				require.Contains(t, offer, `"item": "lamp"`)
				offer = strings.Replace(offer, `"item": "lamp"`, c.terms, 1)
				if c.rules != "" {
					offer = strings.Replace(offer, "https://rules.test/r", "https://rules.test/?at="+url.QueryEscape(c.rules), 1)
				}
				return offer
			})
			h.buyer.act(t)
			dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1Intent), "--opening", writeJSON(t, v1Opening))
			dealRun(t, "note", "--deal", h.dealID, "--kind", "evidence", "--email",
				writeFile(t, "m.eml", []byte(emailOfParts("mixed", emailPart("text/plain", c.body)))))
			for _, share := range []string{"adjudicator", "counterparty", "audit"} {
				out := filepath.Join(t.TempDir(), share+".json")
				args := []string{"report", "--deal", h.dealID, "--share", share, "--to", "the reader", "--bundle", out}
				if c.refused {
					v1Err(t, args...)
					assert.NoFileExists(t, out, share)
				} else {
					dealRun(t, args...)
					assert.FileExists(t, out, share)
				}
			}
		})
	}
}

// The same street in another form, or written with a curly apostrophe, is the
// same address.
func TestAnEmailsAddressIsReadInItsOtherForms(t *testing.T) {
	for held, typed := range map[string]string{
		"482 Larkspur Lane":    "482 Larkspur Ln",
		"482 Larkspur Ln":      "482 Larkspur Lane",
		"12 Bishop\u2019s Way": "12 Bishop's Way",
		"15 Elm Grove":         "15 Elm Grove",
		"15 Oak Square":        "15 Oak Sq",
		"482 Larkspur Trail":   "482 Larkspur Trail",
		"Post Office Box 77":   "PO Box 77",
		"P.O. Box 77":          "Post Office Box 77",
		"1/22 Baker Street":    "1/22 Baker Street",
	} {
		events := []sealedEvent{{Event: dealEvent{Evidence: &dealEvidence{Email: &merchantEmail{Raw: []byte(emailOfParts("mixed", emailPart("text/plain", "Ship to "+held)))}}}}}
		page := []byte(fmt.Sprintf(`{"body":{"carrier":%q}}`, typed))
		assert.Error(t, v1GateScrubbed(page, events, dealprofile.AudienceAdjudicator), "%s typed as %s", held, typed)
	}
}

// An address is read whole, and only in a typed field: not its numbers alone,
// and not a condition that happens to be named like one.
func TestOnlyAWholeAddressInATypedFieldRefuses(t *testing.T) {
	events := []sealedEvent{{Event: dealEvent{Evidence: &dealEvidence{Email: &merchantEmail{Raw: []byte(emailOfParts("mixed", emailPart("text/plain", "Ship to 20 W 26th Street")))}}}}}
	for page, refused := range map[string]bool{
		`{"body":{"adjudicator":{"rules_url":"https://rules.example/2026/terms"}}}`: false,
		`{"body":{"terms":{"conditions":{"carrier":"20 W 26th Street"}}}}`:          false,
		`{"body":{"carrier":"20W26thStreet"}}`:                                      true,
		`{"body":{"carrier":"120 W 26th Street"}}`:                                  false,
		`{"body":{"carrier":"20 w 26th st."}}`:                                      true,
		`{"body":{"carrier":"MjAgVyAyNnRoIFN0cmVldA=="}}`:                           true,
	} {
		err := v1GateScrubbed([]byte(page), events, dealprofile.AudienceAdjudicator)
		assert.Equal(t, refused, err != nil, "%s: %v", page, err)
	}
}

// A post office box is not another box whose number starts the same.
func TestAnotherPostOfficeBoxIsNotTheEmails(t *testing.T) {
	events := []sealedEvent{{Event: dealEvent{Evidence: &dealEvidence{Email: &merchantEmail{Raw: []byte(emailOfParts("mixed", emailPart("text/plain", "Returns: PO Box 77")))}}}}}
	assert.NoError(t, v1GateScrubbed([]byte(`{"body":{"carrier":"PO Box 770"}}`), events, dealprofile.AudienceAdjudicator))
	assert.Error(t, v1GateScrubbed([]byte(`{"body":{"carrier":"POBox77"}}`), events, dealprofile.AudienceAdjudicator))
}
