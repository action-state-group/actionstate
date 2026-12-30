package deal

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	partsHTML = "<html><body><p>Thanks. Ship to:</p><p>482 Larkspur Lane, Fernhollow</p></body></html>"
	partsHead = "From: Shop Example <orders@shop.example>\r\nTo: Sam Customer <sam.customer@mail.example>\r\nSubject: Your order\r\nDate: Sat, 03 Oct 2026 21:14:05 +0000\r\nMessage-ID: <x1@shop.example>\r\nMIME-Version: 1.0\r\n"
)

func emailPart(contentType, body string) string {
	return "--b1\r\nContent-Type: " + contentType + "\r\n\r\n" + body + "\r\n"
}

func emailOfParts(kind string, parts ...string) string {
	return partsHead + "Content-Type: multipart/" + kind + "; boundary=\"b1\"\r\n\r\n" + strings.Join(parts, "") + "--b1--\r\n"
}

// shareWithEmail shares a deal that holds the email and a counterparty
// message, and returns each audience's page.
func shareWithEmail(t *testing.T, email, message string) map[string]string {
	t.Helper()
	dealFixture(t)
	stubDNS(t, map[string]string{merchantSelector + "._domainkey.shop.example": merchantKeyTXT(t), dmarcName: merchantDMARC(t)})
	id := openMerchantDeal(t)
	f := filepath.Join(t.TempDir(), "m.eml")
	require.NoError(t, os.WriteFile(f, []byte(email), 0o600))
	dealRun(t, "note", "--deal", id, "--kind", "evidence", "--email", f)
	dealRun(t, "note", "--deal", id, "--kind", "message", "--input", writeJSON(t, fmt.Sprintf(`{"from":"counterparty","text":%q}`, message)))
	pages := map[string]string{}
	for _, audience := range []string{"adjudicator", "counterparty"} {
		page := filepath.Join(t.TempDir(), audience+".html")
		shareRun(t, id, audience, page)
		raw, err := os.ReadFile(page)
		require.NoError(t, err)
		pages[audience] = string(raw)
	}
	return pages
}

// A street that stands anywhere in a merchant email is withheld where a
// message repeats it, whichever part of the email holds it.
func TestAShareReadsEveryPartOfAMerchantEmail(t *testing.T) {
	for _, c := range []struct{ name, email string }{
		{"html only (control)", emailOfParts("mixed", emailPart("text/html; charset=utf-8", partsHTML))},
		{"html and a text attachment", emailOfParts("mixed", emailPart("text/html; charset=utf-8", partsHTML), emailPart("text/plain; name=terms.txt", "Terms apply."))},
		{"plain stub and html", emailOfParts("alternative", emailPart("text/plain; charset=utf-8", "Please view this email in a browser."), emailPart("text/html; charset=utf-8", partsHTML))},
		{"plain holds it too (control)", emailOfParts("alternative", emailPart("text/plain; charset=utf-8", "Ship to: 482 Larkspur Lane, Fernhollow"), emailPart("text/html; charset=utf-8", partsHTML))},
		{"plain only (control)", emailOfParts("mixed", emailPart("text/plain; charset=utf-8", "Ship to: 482 Larkspur Lane, Fernhollow"))},
		{"only in a forwarded email", emailOfParts("mixed", emailPart("message/rfc822", partsHead+"Content-Type: text/html\r\n\r\n"+partsHTML))},
		{"only in a csv attachment", emailOfParts("mixed", emailPart("text/html", "<p>Thanks</p>"), emailPart("text/csv", "482 Larkspur Lane, Fernhollow"))},
	} {
		t.Run(c.name, func(t *testing.T) {
			for audience, page := range shareWithEmail(t, c.email, "It left for Larkspur today") {
				assert.NotContains(t, page, "Larkspur", audience)
			}
		})
	}
}

// The customer's name on a forwarded message is withheld as one on the
// email's own headers is.
func TestAShareWithholdsAForwardedRecipientsName(t *testing.T) {
	inner := "From: Shop Example <orders@shop.example>\r\nTo: Quillon Marbury <qm@mail.example>\r\nContent-Type: text/plain\r\n\r\nThanks."
	email := emailOfParts("mixed", emailPart("text/plain", "See below."), emailPart("message/rfc822", inner))
	for audience, page := range shareWithEmail(t, email, "I sent it to Quillon Marbury today") {
		assert.NotContains(t, page, "Marbury", audience)
	}
}

// A normal deal whose email carries long terms as a text attachment is still
// shared.
func TestADealWithALongTermsAttachmentIsStillShared(t *testing.T) {
	var terms strings.Builder
	for i := 1; i <= 300; i++ {
		fmt.Fprintf(&terms, "%d. Returns are accepted within 30 days of delivery, under the Consumer Rights Act 2015. "+
			"Orders over $%d.00 ship free. Company number 08%06d. Call +1 (555) 010-%04d, 9:00 to 17:00. "+
			"Updated 2026-01-15, January 15, 2026. Write to legal@shop.example or PO Box %d.\r\n", i, 40+i, 4000+i, i, 1000+i)
	}
	email := emailOfParts("mixed", emailPart("text/plain; charset=utf-8", "Order number: SE-10423\r\nOrder total: $48.00"),
		emailPart("text/plain; name=terms.txt", terms.String()))
	// shareWithEmail fails on a refused share; the counterparty's copy carries
	// no message of theirs, so the text is looked for in the adjudicator's.
	pages := shareWithEmail(t, email, "It ships within 30 days")
	assert.Contains(t, pages["adjudicator"], "It ships within 30 days")
}

// What the reader adds refuses no normal deal: a calendar invite dated the day
// of the order, and a footer's copyright year, in a part read only by it.
func TestACalendarInviteAndACopyrightYearDoNotRefuseAShare(t *testing.T) {
	year := time.Now().UTC().Format("2006")
	ics := "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nDTSTAMP:" + time.Now().UTC().Format("20060102T150405Z") + "\r\nDTSTART:20261003T211405Z\r\nEND:VEVENT\r\nEND:VCALENDAR"
	email := emailOfParts("mixed", emailPart("text/plain; charset=utf-8", "Your order total: $48.00"),
		emailPart("text/html; charset=utf-8", "<p>Thanks.</p><p>&copy; "+year+" Shop Example</p><p>Copyright 2019-"+year+"</p>"),
		emailPart("text/calendar; name=invite.ics", ics), emailPart("application/ics; name=again.ics", ics),
		emailPart("text/calendar", "BEGIN:VEVENT\r\nDTSTART;VALUE=DATE:"+time.Now().UTC().Format("20060102")+"\r\nEND:VEVENT"),
		emailPart("text/csv", "© Shop Example "+year),
		emailPart("application/xml; name=invoice.xml", `<udt:DateTimeString format="102">`+time.Now().UTC().Format("20060102")+`</udt:DateTimeString>`),
		emailPart("text/calendar", "EXDATE:"+time.Now().UTC().Format("20060102")+",20261010\r\nRRULE:FREQ=DAILY;UNTIL="+time.Now().UTC().Format("20060102")))
	pages := shareWithEmail(t, email, "It ships soon")
	assert.Contains(t, pages["adjudicator"], "It ships soon")
}

// An order number only a part the order is not read from names is still the
// email's own for a payment reference.
func TestAnOrderNumberOnlyInTheHTMLIsNotASecretForAPaymentReference(t *testing.T) {
	texts := []string{"Please view this in a browser.", "Order number: SE-10423\nTracking number: 1Z999AA10123456784"}
	assert.Equal(t, []string{"SE-10423", "1Z999AA10123456784"}, numbersNamedOnlyBeyond(texts))
	assert.Empty(t, numbersNamedOnlyBeyond([]string{texts[1], texts[1]}))
}

// Text the reader could skip: a text file sent as bytes, UTF-16, and what
// follows a part that cannot be read.
func TestEmailShareTextsReadsTextSentOtherWays(t *testing.T) {
	utf := "\xff\xfeL\x00a\x00r\x00k\x00"
	for name, email := range map[string]string{
		"octet-stream csv":  emailOfParts("mixed", emailPart("text/plain", "x"), emailPart("application/octet-stream; name=a.csv", "Larkspur")),
		"utf-16":            emailOfParts("mixed", emailPart("text/plain", "x"), emailPart("text/csv; charset=utf-16", utf)),
		"wrong boundary":    partsHead + "Content-Type: multipart/mixed; boundary=\"b2\"\r\n\r\n" + emailPart("text/plain", "Larkspur") + "--b1--\r\n",
		"utf-16le":          emailOfParts("mixed", emailPart("text/plain", "x"), emailPart("text/plain; charset=utf-16le", "L\x00a\x00r\x00k\x00")),
		"eml sent as bytes": emailOfParts("mixed", emailPart("text/plain", "x"), emailPart("application/octet-stream; name=m.eml", "Content-Type: text/html\r\n\r\n<p>L<b></b>ark</p>")),
		"broken header":     emailOfParts("mixed", emailPart("text/plain", "x"), "--b1\r\nnot a header\r\n\r\nLarkspur\r\n"),
	} {
		texts, _ := emailShareTexts([]byte(email))
		assert.Contains(t, strings.Join(texts, "\n"), "Lark", name)
	}
}

// The wiring of the above: the order number only in the HTML does not refuse a
// payment reference equal to it.
func TestAPaymentReferenceMayEqualAnOrderNumberOnlyInTheHTML(t *testing.T) {
	m := &merchantEmail{Raw: []byte(emailOfParts("alternative", emailPart("text/plain", "Please view this in a browser."),
		emailPart("text/html", "<p>Order number: SE-10423</p>")))}
	events := []sealedEvent{{Event: dealEvent{Evidence: &dealEvidence{Email: m}}}}
	secrets, _, _ := gateSecretsFor(events, true)
	assert.NotContains(t, secrets, "10423")
	secrets, _, _ = gateSecretsFor(events, false)
	assert.Contains(t, secrets, "10423")
}

// A year the deal's own records are dated in refuses no copy where it stands
// alone in a shop's email; any other code still does.
func TestAYearTheRecordsShowDoesNotRefuseAShare(t *testing.T) {
	year := time.Now().UTC().Format("2006")
	for _, line := range []string{year + " Shop Example. All rights reserved.", "Winter Sale " + year, "Newsletter December " + year} {
		t.Run(line, func(t *testing.T) {
			email := emailOfParts("alternative", emailPart("text/plain; charset=utf-8", "Please view this email in a browser."),
				emailPart("text/html; charset=utf-8", "<p>"+line+"</p>"))
			pages := shareWithEmail(t, email, "It ships soon")
			assert.Contains(t, pages["adjudicator"], "It ships soon")
		})
	}
	for text, want := range map[string]string{"© 2026\n12 High Street": "", "December 2026 10% off": "", "2026 7392": "7392"} {
		events := []sealedEvent{{Event: dealEvent{At: "2026-10-03T21:14:05Z", Evidence: &dealEvidence{Detail: text}}}}
		secrets, _, _ := gateSecretsFor(events, false)
		if want == "" {
			assert.Empty(t, secrets, text)
		} else {
			assert.Contains(t, secrets, want, text)
		}
	}
	events := []sealedEvent{{Event: dealEvent{At: "2026-10-03T21:14:05Z", Evidence: &dealEvidence{Detail: "Sale 2026, locker 7392, since 2019"}}}}
	secrets, _, _ := gateSecretsFor(events, false)
	assert.NotContains(t, secrets, "2026")
	assert.Contains(t, secrets, "7392")
	assert.Contains(t, secrets, "2019")
}

// A customer's name that stands only as the sender of an attached email (their
// own message, sent back by the shop) is withheld.
func TestAShareWithholdsTheCustomersNameAsAForwardedSender(t *testing.T) {
	inner := "From: Quillon Marbury <sam.customer@mail.example>\r\nTo: Shop Example <orders@shop.example>\r\nContent-Type: text/plain\r\n\r\nWhere is it?"
	email := emailOfParts("mixed", emailPart("text/plain", "Your question is below."), emailPart("message/rfc822", inner))
	pages := shareWithEmail(t, email, "I signed it Quillon Marbury")
	assert.NotContains(t, pages["adjudicator"], "Marbury")
}

// A year a shared copy shows in one of the deal's own deadlines is a record
// year too: a shop's email naming it refuses no copy.
func TestAYearADeadlineShowsDoesNotRefuseAShare(t *testing.T) {
	email := emailOfParts("alternative", emailPart("text/plain; charset=utf-8", "Please view this email in a browser."),
		emailPart("text/html; charset=utf-8", "<p>Happy New Year 2031</p>"))
	for name, c := range map[string]struct{ expect, obligation string }{
		"cancel by":      {obligation: `{"kind":"renewal","cancel_by":"2031-01-05"}`},
		"due by":         {obligation: `{"kind":"deliver_by","due_by":"2031-01-05"}`},
		"expected close": {expect: "2031-01-05"},
	} {
		t.Run(name, func(t *testing.T) {
			dealFixture(t)
			stubDNS(t, map[string]string{merchantSelector + "._domainkey.shop.example": merchantKeyTXT(t), dmarcName: merchantDMARC(t)})
			expect := ""
			if c.expect != "" {
				expect = fmt.Sprintf(`"expect_close_by":%q,`, c.expect)
			}
			id := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"web",`+expect+`
				"intent":{"verbatim":"Buy the sticker pack, no more than $50","max_total_minor":5000,"allowed":["pay"]},
				"who":{"name":"Shop Example","domain":"shop.example"},
				"terms":{"item":"sticker pack","quantity":1,"price_minor":4800,"currency":"USD"},
				"recourse":{"rail":"card","refundable":true}}`))["deal_id"].(string)
			f := filepath.Join(t.TempDir(), "m.eml")
			require.NoError(t, os.WriteFile(f, []byte(email), 0o600))
			dealRun(t, "note", "--deal", id, "--kind", "evidence", "--email", f)
			if c.obligation != "" {
				dealRun(t, "note", "--deal", id, "--kind", "evidence", "--input", writeJSON(t, `{"about":"the plan","source":"agent","obligation":`+c.obligation+`}`))
			}
			page := filepath.Join(t.TempDir(), "adjudicator.html")
			shareRun(t, id, "adjudicator", page)
			raw, err := os.ReadFile(page)
			require.NoError(t, err)
			shown := strings.Contains(string(raw), "2031-01-05") || strings.Contains(string(raw), "Jan 5, 2031")
			assert.True(t, shown, "the copy shows the date")
		})
	}
}
