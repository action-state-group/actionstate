package deal

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func paperFile(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "paper.txt")
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
	return path
}

// "Same" needs the value plainly in the file, and no second one of its kind.
func TestSameIsSaidOnlyOfOnePlainValue(t *testing.T) {
	amounts := func(text string) []bool {
		read := paperAmounts(text, 500, nil, "USD", "A-77")
		return []bool{read.equal, len(read.wrongTotal)+len(read.wrongUnit)+len(read.unsure) > 0, read.loose}
	}
	assert.Equal(t, []bool{true, false, false}, amounts("Order A-77 of 2026-12-31: pay $5.00 to account 11112222."))
	assert.Equal(t, []bool{true, false, false}, amounts("5,00 USD"))
	for _, text := range []string{"$5.00, due 900", "$5.00 and $5 000", "$5.00 (nine) 9", "Pay $5.00. Ref 12"} {
		assert.True(t, amounts(text)[2] || amounts(text)[1], text)
	}
	assert.Equal(t, []bool{false, true, false}, amounts("5.00 EUR"))
	assert.True(t, amounts("Amount due: -$5.00.")[2], "a negative amount")
	other99 := paperAmounts("Order 99. Pay $599 to account 11112222.", 500, nil, "USD", "99")
	assert.False(t, other99.equal && !other99.loose)
	_, other := paperAccounts("Account 11112222. Pay $5.00, 99998888")
	assert.True(t, other)
	_, other = paperAccounts("account 11112222, new 99.99.88.88")
	assert.True(t, other)
	accounts, others := paperAccounts("to account 1111 2222, IBAN DE89 3704 0044 0532 0130 00")
	assert.Len(t, accounts, 2)
	assert.False(t, others)
	for _, text := range []string{"account 11112222, or 99998888", "account 11112222. New: 9999  8888", "account 11112222 / 9999-8888"} {
		_, others = paperAccounts(text)
		assert.True(t, others, text)
	}
	mail := "From: A <billing@shop.example>\r\nReply-To: x@other.example\r\nSubject: s\r\nContent-Type: multipart/alternative; boundary=b\r\n\r\n" +
		"--b\r\nContent-Type: text/plain\r\n\r\naccount 11112222\r\n--b\r\nContent-Type: text/html\r\n\r\n<p>account 99998888</p>\r\n--b--\r\n"
	got := readPaperText("m.eml", []byte(mail))
	assert.Equal(t, []string{"billing@shop.example"}, got.from)
	assert.Equal(t, []string{"x@other.example"}, got.replyTo)
	assert.True(t, got.partsDiffer)
	assert.False(t, readPaperText("p.pdf", []byte(" %PDF-1.7 account 11112222")).readable)
	assert.False(t, readPaperText("x.txt", []byte("<!-- invoice --><svg>account 11112222</svg>")).readable)
	assert.True(t, readPaperText("x.txt", []byte("Subject: invoice\nReply-To: a@b.example\n\naccount 11112222\n")).senderUnread)
	attached := readPaperText("m.eml", []byte("From: a@shop.example\r\nContent-Type: multipart/mixed; boundary=b\r\n\r\n"+
		"--b\r\nContent-Type: text/plain\r\n\r\nsee attached\r\n--b\r\nContent-Type: text/plain\r\nContent-Disposition: attachment\r\n\r\naccount 11112222\r\n"+
		"--b\r\nContent-Type: application/pdf\r\nContent-Disposition: attachment\r\n\r\n%PDF\r\n--b--\r\n"))
	accounts, _ = paperAccounts(attached.text)
	assert.Equal(t, []string{"11112222"}, accounts)
	assert.Equal(t, 1, attached.attached)
}

// A reading that copies the record while the paper states another account is
// not a match, and the payment then asks the person, whatever comes later.
func TestAPaperThatDoesNotFitAsksAtThePayment(t *testing.T) {
	h := placeDealOffering(t, func(key string) string {
		offer := strings.Replace(offerWithConditions(`{"bank_account": "11112222"}`)(key), `"currency": "USD"`, `"currency": "USD", "price_minor": 500`, 1)
		// The buyer's row owes the listed price.
		return strings.Replace(offer, `"amount_minor": 6000`, `"amount_minor": 500`, 1)
	})
	ask := func(body, reading string) map[string]any {
		return dealRun(t, "check", "--paper", paperFile(t, body), "--about-to", "pay", "--deal", h.dealID, "--reading", writeJSON(t, reading))
	}
	const copied = `{"amount":"$5.00","currency":"USD","bank_account":"11112222"}`
	good := ask("Pay $5.00 to account 11112222.", copied)
	require.Equal(t, "nothing_found_that_differs", good["answer"], "%v", good)
	pay := `{"action":"pay","amount_minor":500,"authorized_max_minor":500,"payment_ref":"` + v1LnHash + `"}`
	passed := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, pay))
	require.Equal(t, "pass", passed["verdict"], "%v", passed)

	bad := "Pay $5.00 to account 99998888."
	first := ask(bad, copied)
	assert.Equal(t, "differs", first["answer"], "%v", first)
	assert.Contains(t, first["line"], "1 same, 1 differ", "%v", first)
	assert.Contains(t, fmt.Sprint(first["fields"]), "record:ending 2222", "%v", first)
	assert.Contains(t, fmt.Sprint(first["fields"]), "mail:ending 8888", "%v", first)
	thanks := ask("Thank you.", copied)
	assert.Equal(t, "Not compared: bank account and amount. 0 same, 0 differ, 2 not compared", thanks["line"])
	assert.Equal(t, true, first["recorded"])
	assert.Equal(t, false, ask(bad, `{"bank_account":"11112222","currency":"USD","amount":"$5.00"}`)["recorded"], "the same file and reading: no second record")
	// The check passed before the paper came: it sends nothing.
	assert.Contains(t, v1Err(t, "settle", "--deal", h.dealID, "--check", passed["check_id"].(string), "--sent", "--payment-ref-type", "ln.payment_hash"), "paper")
	// A later clean paper does not clear it.
	ask("Pay $5.00 to account 11112222 today.", copied)
	check := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, pay))
	assert.Equal(t, "pause", check["verdict"], "%v", check)
	assert.Contains(t, check["card"], "what they sent in paper.txt")
	dealRun(t, "note", "--deal", h.dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed", "--said", "yes, I have seen the paper", "--shown-card", shownCardFile(t, check["card"].(string)))
	after := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, pay))
	assert.NotContains(t, after["card"], "what they sent in", "%v", after)
	assert.Contains(t, v1Err(t, "note", "--deal", h.dealID, "--kind", "evidence", "--input", writeJSON(t, `{"about":"x","source":"paper"}`)), "check --paper")
}

// A paper that states no account and no amount asks nothing; an invoice as a
// picture does.
func TestAPaperWithNoFigureAsksNothing(t *testing.T) {
	h := placeDealOffering(t, func(key string) string {
		offer := strings.Replace(offerWithConditions(`{"bank_account": "11112222"}`)(key), `"currency": "USD"`, `"currency": "USD", "price_minor": 500`, 1)
		// The buyer's row owes the listed price.
		return strings.Replace(offer, `"amount_minor": 6000`, `"amount_minor": 500`, 1)
	})
	ask := func(about, body, reading string) map[string]any {
		args := []string{"check", "--paper", paperFile(t, body), "--about-to", about, "--deal", h.dealID}
		if reading != "" {
			args = append(args, "--reading", writeJSON(t, reading))
		}
		return dealRun(t, args...)
	}
	pay := `{"action":"pay","amount_minor":500,"authorized_max_minor":500,"payment_ref":"` + v1LnHash + `"}`
	for name, body := range map[string]string{"shipping note": "Your lamp left our shop on 2026-12-31 and arrives Friday.", "thank-you": "Thank you for your order, we enjoyed helping you."} {
		got := ask("ship", body, "")
		assert.Equal(t, "states_no_account_or_amount", got["answer"], "%s: %v", name, got)
		assert.Contains(t, got["line"], "States no account or amount.", name)
	}
	check := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, pay))
	assert.Equal(t, "pass", check["verdict"], "%v", check)
	for _, body := range []string{"Please use our new bank details.", "Überweisung bitte heute.", "请付款到新账户。", "Ref 99998888"} {
		assert.NotEqual(t, "states_no_account_or_amount", ask("ship", body, "")["answer"], body)
	}
	picture := ask("agree", "%PDF-1.7 ...", `{"seller":"shop.example"}`) // an invoice as a picture: nothing can be searched
	assert.Equal(t, "reading_fits_paper_not_checked", picture["answer"], "%v", picture)
	assert.Contains(t, fmt.Sprint(picture["why"]), "I can't read a PDF, so nothing written in it was checked", "%v", picture)
	asked := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, pay))
	assert.Equal(t, "pause", asked["verdict"], "%v", asked)
	assert.Contains(t, asked["card"], "I can't read a PDF", "%v", asked)
}

// Only a note of thanks or delivery, with no number, is said to state neither.
func TestOnlyAQuietNoteStatesNeither(t *testing.T) {
	stated := func(body string, p askPaper) map[string]bool {
		return statedFields("ship", readPaperText("p.txt", []byte(body)), p, "desk lamp")
	}
	for _, body := range []string{
		"Our banking details have changed, thank you.", "Please wire the balance for your lamp.",
		"The new number is 1234-56-78, thank you.", "It is now 900 usd for the lamp.", "The price has gone up for you.",
		"Thank you. \u0646 \u0669\u0660\u0660", "Наш банк изменился.", "Unsere neue Bankverbindung folgt.",
		"Betalningsuppgifterna har ändrats.", "Thank you for your order =?gb2312?B?x?=",
		"Our billing information has changed, thank you.", "Our pricing has changed, thank you.",
		"Our sort-code has changed, thank you.", "Please settle the outstanding sum for your lamp by Friday.",
		"Please use Zelle for your lamp from now on.", "Nuestra cuenta ha cambiado.\n\nThank you for your order.",
	} {
		assert.Len(t, stated(body, askPaper{}), 2, body)
	}
	const quiet = "Thank you for your order, we enjoyed helping you."
	assert.Empty(t, stated(quiet, askPaper{}))
	assert.Len(t, stated(quiet, askPaper{other: []string{"iban"}}), 2)
	assert.True(t, stated(quiet, askPaper{Currency: "EUR"})["amount"])
	_, others := paperAccounts("Account 11112222. NEW 99998888")
	assert.True(t, others)

	mail := func(headers, body string) map[string]bool {
		return statedFields("ship", readPaperText("m.eml", []byte("From: a@shop.example\r\n"+headers+"\r\n"+body)), askPaper{}, "")
	}
	assert.Empty(t, mail("Content-Type: text/plain\r\n", quiet+"\r\n"))
	assert.Len(t, mail("Content-Type: text/html\r\n", `<p>`+quiet+`</p><img src="https://shop.example/n.png">`), 2)
	assert.Len(t, mail("Content-Type: text/plain\r\nContent-Transfer-Encoding: x-uuencode\r\n", quiet), 2)
	assert.Len(t, mail("Content-Type: multipart/mixed; boundary=b\r\n",
		"--b\r\nContent-Type: text/plain\r\n\r\n"+quiet+"\r\n--b\r\nContent-Type: multipart/mixed; boundary=x\r\n\r\n"+
			"--y\r\nContent-Type: text/plain\r\n\r\nHello\r\n--y--\r\n--b--\r\n"), 2)
}

// Noting a mail that arrived is the one call: it is read and answered as
// `deal check --paper` would, and the payment asks.
func TestANotedMailIsReadInTheSameCall(t *testing.T) {
	h := placeDealOffering(t, offerWithConditions(`{"bank_account": "11112222"}`))
	mail := paperFile(t, "From: a@shop.example\r\nSubject: invoice\r\n\r\nPlease pay to account 99998888\r\n")
	got := dealRun(t, "note", "--deal", h.dealID, "--kind", "evidence", "--email", mail)
	paper, ok := got["paper"].(map[string]any)
	require.True(t, ok, "%v", got)
	assert.Equal(t, "differs", paper["answer"], "%v", paper)
	paid := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"pay","amount_minor":500,"authorized_max_minor":500,"payment_ref":"`+v1LnHash+`"}`))
	assert.Equal(t, "pause", paid["verdict"], "%v", paid)
}

// A noted mail passes without a question when the program knows no reason to
// ask and the agent's reading finds none, in the same call.
func TestANotedMailAsksOnlyWhereTheProgramOrTheReadingSays(t *testing.T) {
	const words = "Thank you for your order. We are getting your parcel ready and will write again when it leaves our shop.\nOrder number: SO-1001\nDesk lamp, quantity 1\nOrder total: $60.00"
	html := func(text, extra string) string {
		body := "<html><head><style>p { margin: 0 }</style></head><body><p>" + strings.ReplaceAll(text, "\n", "</p><p>") + "</p>" + extra + "</body></html>"
		return strings.Replace(strings.Replace(invoiceMessage("Order confirmation SO-1001", "", ""), "text/plain", "text/html", 1), "\r\n\r\n\r\n", "\r\n\r\n"+body+"\r\n", 1)
	}
	const (
		inside = `<img src="data:image/png;base64,iVBORw0KGgo=">`
		away   = `<img src="https://cdn.example/logo.png">`
	)
	reading := func(total, terms string) string {
		return `{"account":"not in this paper","total":"` + total + `","currency":"as agreed","quantity":"as agreed","delivery_date":"not in this paper","terms":"` + terms + `","words":"what I read"}`
	}
	ok := reading("as agreed", "nothing changes")
	plain := func(body string) string { return invoiceMessage("Order confirmation SO-1001", body, "") }
	both := func(plainText, htmlText string) string {
		body := "--b2\r\nContent-Type: text/plain\r\n\r\n" + strings.ReplaceAll(plainText, "\n", "\r\n") + "\r\n--b2\r\nContent-Type: text/html\r\n\r\n<p>" + strings.ReplaceAll(htmlText, "\n", "</p><p>") + "</p>\r\n--b2--\r\n"
		return strings.Replace(strings.Replace(plain(""), "text/plain; charset=utf-8", `multipart/alternative; boundary="b2"`, 1), "\r\n\r\n\r\n", "\r\n\r\n"+body, 1)
	}
	for name, tc := range map[string]struct {
		mail, read string
		unsigned   bool
		attach     bool
		passes     bool
	}{
		"ordinary":                            {mail: plain(words), read: ok, passes: true},
		"a logo in the mail":                  {mail: html(words, inside), read: ok, passes: true},
		"a logo from another host":            {mail: html(words, away), read: ok, passes: true},
		"no total at all":                     {mail: plain("We have your order and are getting it ready."), read: reading("not in this paper", "nothing changes"), passes: true},
		"the reading finds a change":          {mail: plain(words + "\nNo returns."), read: reading("as agreed", "changes something")},
		"the reading is not sure":             {mail: plain(words), read: reading("as agreed", "not sure")},
		"a field of the reading differs":      {mail: plain(words), read: reading("differs", "nothing changes")},
		"the program finds another total":     {mail: plain(strings.Replace(words, "$60.00", "$66.00", 1)), read: ok},
		"all picture from another host":       {mail: html("Order total: $60.00", away), read: ok},
		"all picture as a background":         {mail: html("Order total: $60.00", `<table background="https://cdn.example/a.png"></table>`), read: ok},
		"all picture in the mail":             {mail: html("Order total: $60.00", inside), read: ok},
		"all picture with a hidden preheader": {mail: html("Order total: $60.00", `<div style="display: none">`+strings.Repeat("&zwnj;&nbsp;one two ", 20)+`</div>`+inside), read: ok},
		"a picture and no shown text":         {mail: html("", away), read: ok},
		"a picture from a style sheet":        {mail: html("Order total: $60.00", `<style>.a{background:url(https://cdn.example/a.png)}</style>`), read: ok},
		"a text file attached":                {mail: invoiceMessage("Order confirmation SO-1001", words, "") + "", read: ok, attach: true},
		"the shown part states more":          {mail: both(words, strings.Replace(words, "$60.00", "$66.00", 1)), read: ok},
		"short, and not checked":              {mail: plain("Thank you, your order has shipped."), read: ok, unsigned: true},
		"a layout wrapper of no size":         {mail: html("", `<table><tr><td style="font-size:0px"><div style="font-size:13px">`+strings.ReplaceAll(words, "\n", " ")+`</div>`+inside+`</td></tr></table>`), read: ok, passes: true},
		"a footer only the shown part has":    {mail: both(words, words+"\nNew York, NY 10001 USA"), read: ok, passes: true},
		"another amount by its code":          {mail: both(words+"\nPaid JPY 6000", words+"\nPaid JPY 6600"), read: ok},
		"a file attached":                     {mail: invoiceMessage("Order confirmation SO-1001", words, "terms.pdf"), read: ok},
		"the sender is not checked":           {mail: plain(words), read: ok, unsigned: true},
	} {
		t.Run(name, func(t *testing.T) {
			dealID := mailDeal(t)
			if tc.attach {
				tc.mail = "From: Kettle Shop <sales@kettle.example>\r\nTo: s@mail.example\r\nSubject: Order\r\nDate: Sat, 03 Oct 2026 21:14:05 +0000\r\nMessage-ID: <2@kettle.example>\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=\"b1\"\r\n\r\n--b1\r\nContent-Type: text/plain\r\n\r\n" + strings.ReplaceAll(words, "\n", "\r\n") + "\r\n--b1\r\nContent-Type: text/plain\r\nContent-Disposition: attachment; filename=\"terms.txt\"\r\n\r\nNo returns.\r\n--b1--\r\n"
			}
			var file string
			if tc.unsigned {
				stubDNS(t, map[string]string{"_dmarc.kettle.example": "v=DMARC1; p=reject"})
				file = paperFile(t, tc.mail) + ".eml"
				require.NoError(t, os.Rename(strings.TrimSuffix(file, ".eml"), file))
			} else {
				file = kettleSigner(t)(tc.mail)
			}
			paper, found := dealRun(t, "note", "--deal", dealID, "--kind", "evidence", "--email", file, "--read-as", tc.read)["paper"].(map[string]any)
			require.True(t, found)
			assert.Equal(t, paperByAssistant, paper["change_to_terms"])
			var open int
			withSession(t, func(s *dealSession) {
				events, err := s.v1StoredEvents(t.Context(), dealID)
				require.NoError(t, err)
				state, err := foldDeal(events)
				require.NoError(t, err)
				open = len(state.paperOpen)
			})
			if tc.passes {
				assert.Equal(t, paperConfirmed, paper["answer"], "%v", paper)
				assert.Zero(t, open)
				return
			}
			assert.NotEqual(t, paperConfirmed, paper["answer"], "%v", paper)
			assert.NotZero(t, open)
		})
	}
}

// Without a reading the mail asks, and the answer says how to give one; a
// reading that finds a change is not taken back by a later one.
func TestANotedMailWaitsForTheReading(t *testing.T) {
	const ok = `{"account":"not in this paper","total":"as agreed","currency":"as agreed","quantity":"as agreed","delivery_date":"not in this paper","terms":"nothing changes","words":"an ordinary confirmation"}`
	for name, first := range map[string]string{"no reading": "", "a change": strings.Replace(ok, "nothing changes", "changes something", 1)} {
		t.Run(name, func(t *testing.T) {
			dealID := mailDeal(t)
			file := kettleMail(t)("Order confirmation SO-1001", "Thank you.\nDesk lamp, quantity 1\nOrder total: $60.00", "")
			note := func(read string) map[string]any {
				args := []string{"note", "--deal", dealID, "--kind", "evidence", "--email", file}
				if read != "" {
					args = append(args, "--read-as", read)
				}
				if read == "" {
					out, _ := invoke(t, "", append([]string{"--profile", "deal", "deal"}, args...)...)
					var res map[string]any
					require.NoError(t, json.NewDecoder(strings.NewReader(out)).Decode(&res), out)
					return res["paper"].(map[string]any)
				}
				return dealRun(t, args...)["paper"].(map[string]any)
			}
			got := note(first)
			assert.NotEqual(t, paperConfirmed, got["answer"])
			note(ok)
			var open int
			withSession(t, func(s *dealSession) {
				events, err := s.v1StoredEvents(t.Context(), dealID)
				require.NoError(t, err)
				state, err := foldDeal(events)
				require.NoError(t, err)
				open = len(state.paperOpen)
			})
			if first == "" {
				assert.Equal(t, paperAwaitingReading, got["answer"])
				assert.Contains(t, got["next"].([]any)[0], "--read-as")
				assert.Zero(t, open)
				return
			}
			assert.NotZero(t, open)
		})
	}
	assert.Contains(t, v1Err(t, "note", "--deal", "deal-0000000000000000", "--kind", "evidence", "--email", "x.eml", "--read-as", `{"total":"fine"}`), "--read-as is not a reading")
}

// A yes covers the papers its card named, and a repeated reading says what is
// open now.
func TestAYesCoversOnlyThePapersItsCardNamed(t *testing.T) {
	const quiet = `{"account":"not in this paper","total":"as agreed","currency":"as agreed","quantity":"as agreed","delivery_date":"not in this paper","terms":"nothing changes","words":"ordinary"}`
	dealID := mailDeal(t)
	mail := kettleMail(t)
	first := mail("Order confirmation SO-1001", "Thank you.\nDesk lamp, quantity 1\nOrder total: $60.00", "")
	second := mail("Order confirmation SO-1001", "Thank you.\nDesk lamp, quantity 1\nOrder total: $66.00", "")
	note := func(file string, read ...string) {
		args := []string{"note", "--deal", dealID, "--kind", "evidence", "--email", file}
		for _, r := range read {
			args = append(args, "--read-as", r)
		}
		// A first filing without a reading is refused; the mail is filed.
		if len(read) == 0 {
			_, _ = invoke(t, "", append([]string{"--profile", "deal", "deal"}, args...)...)
			return
		}
		dealRun(t, args...)
	}
	open := func() (n int) {
		withSession(t, func(s *dealSession) {
			events, err := s.v1StoredEvents(t.Context(), dealID)
			require.NoError(t, err)
			state, err := foldDeal(events)
			require.NoError(t, err)
			n = len(state.paperOpen)
		})
		return n
	}
	note(first)
	check := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, `{"action":"pay","amount_minor":6000,"authorized_max_minor":6000,"terms":{"item":"desk lamp","price_minor":6000,"currency":"USD","conditions":{"bank_account":""}},"payment_ref_after_payment":true}`))
	require.Equal(t, "pause", check["verdict"])
	note(first, quiet)
	require.Zero(t, open())
	note(second, quiet)
	require.Equal(t, 1, open())
	dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed", "--said", "yes", "--shown-card", writeJSON(t, check["card"].(string)))
	assert.Equal(t, 1, open(), "the yes was to a card that did not name the second mail")
}

// The same reading given again, after a note without one, closes what waited.
func TestAReadingGivenAgainClosesWhatWaited(t *testing.T) {
	const quiet = `{"account":"not in this paper","total":"as agreed","currency":"as agreed","quantity":"as agreed","delivery_date":"not in this paper","terms":"nothing changes","words":"ordinary"}`
	dealID := mailDeal(t)
	file := kettleMail(t)("Order confirmation SO-1001", "Thank you.\nDesk lamp, quantity 1\nOrder total: $60.00", "")
	for _, read := range []string{quiet, "", quiet} {
		args := []string{"note", "--deal", dealID, "--kind", "evidence", "--email", file}
		if read != "" {
			args = append(args, "--read-as", read)
		}
		dealRun(t, args...)
	}
	withSession(t, func(s *dealSession) {
		events, err := s.v1StoredEvents(t.Context(), dealID)
		require.NoError(t, err)
		state, err := foldDeal(events)
		require.NoError(t, err)
		assert.Empty(t, state.paperOpen)
	})

}

// A short mail from a reply address elsewhere differs, and stays asked about.
func TestAShortMailThatDiffersSaysSo(t *testing.T) {
	dealID := mailDeal(t)
	mail := strings.Replace(invoiceMessage("Order confirmation", "Thank you, your order has shipped.", ""), "To: ", "Reply-To: desk@elsewhere.example\r\nTo: ", 1)
	paper := dealRun(t, "note", "--deal", dealID, "--kind", "evidence", "--email", kettleSigner(t)(mail))["paper"].(map[string]any)
	assert.Equal(t, paperDiffers, paper["answer"], "%v", paper)
	withSession(t, func(s *dealSession) {
		events, err := s.v1StoredEvents(t.Context(), dealID)
		require.NoError(t, err)
		state, err := foldDeal(events)
		require.NoError(t, err)
		require.Len(t, state.paperOpen, 1)
		assert.ElementsMatch(t, []string{"bank_account", "amount"}, state.paperOpen[0].Open)
	})
}

// A mail whose sender cannot be checked yet is refused and leaves nothing to
// ask about.
func TestAMailRefusedForDNSIsNotFiled(t *testing.T) {
	const quiet = `{"account":"not in this paper","total":"as agreed","currency":"as agreed","quantity":"as agreed","delivery_date":"not in this paper","terms":"nothing changes","words":"ordinary"}`
	dealID := mailDeal(t)
	file := kettleMail(t)("Order confirmation SO-1001", "Thank you.\nDesk lamp, quantity 1\nOrder total: $60.00", "")
	args := []string{"note", "--deal", dealID, "--kind", "evidence", "--email", file, "--read-as", quiet}
	t.Run("refused", func(t *testing.T) { // DNS is back when it ends
		blockDNS(t)
		assert.Contains(t, v1Err(t, args...), "could not reach DNS")
	})
	paper := dealRun(t, args...)["paper"].(map[string]any)
	assert.Equal(t, paperConfirmed, paper["answer"], "%v", paper)
	withSession(t, func(s *dealSession) {
		events, err := s.v1StoredEvents(t.Context(), dealID)
		require.NoError(t, err)
		state, err := foldDeal(events)
		require.NoError(t, err)
		assert.Empty(t, state.paperOpen)
	})
}

// A PDF is not read: the answer says so, and it is never the same or a
// difference.
func TestAPDFIsNotReadAndTheAnswerSaysSo(t *testing.T) {
	bare := readPaperText("invoice.pdf", []byte("%PDF-1.7 account 11112222"))
	assert.True(t, bare.pdf)
	assert.False(t, bare.readable)
	for _, media := range []string{"application/pdf", "application/octet-stream", "text/plain", "text/html"} {
		got := readPaperText("m.eml", []byte("From: a@shop.example\r\nContent-Type: multipart/mixed; boundary=b\r\n\r\n"+
			"--b\r\nContent-Type: text/plain\r\n\r\nsee attached\r\n--b\r\nContent-Type: "+media+"\r\nContent-Disposition: attachment\r\n\r\n%PDF account 11112222\r\n--b--\r\n"))
		assert.True(t, got.pdf, media)
		assert.True(t, got.readable, media)
		assert.Equal(t, 1, got.attached, media)
		accounts, _ := paperAccounts(got.text)
		assert.Empty(t, accounts, media)
	}
}

// A part with no type is text by default; a PDF in it is still not read.
func TestAPDFInAPartWithNoTypeIsNotRead(t *testing.T) {
	got := readPaperText("m.eml", []byte("From: a@shop.example\r\nContent-Type: multipart/mixed; boundary=b\r\n\r\n"+
		"--b\r\nContent-Type: text/plain\r\n\r\nsee attached\r\n--b\r\nContent-Transfer-Encoding: base64\r\n\r\nJVBERiBhY2NvdW50IDExMTEyMjIy\r\n--b--\r\n"))
	assert.True(t, got.pdf)
	assert.Equal(t, 1, got.attached)
	accounts, _ := paperAccounts(got.text)
	assert.Empty(t, accounts)
}

// A part shown twice is one picture, and none is left unloaded.
func TestAPictureUsedTwiceIsOnePicture(t *testing.T) {
	got := readPaperText("m.eml", []byte("From: a@shop.example\r\nContent-Type: multipart/related; boundary=b\r\n\r\n"+
		"--b\r\nContent-Type: text/html\r\n\r\n<p>Your order</p><img src=\"cid:logo\"><img src=\"cid:logo\">\r\n"+
		"--b\r\nContent-Type: image/png\r\nContent-ID: <logo>\r\nContent-Disposition: inline\r\n\r\nx\r\n--b--\r\n"))
	assert.Equal(t, 1, got.pictures)
	assert.Zero(t, got.unloaded)
}

// A picture the markup names and no part carries is not loaded, whatever other
// picture the mail holds.
func TestAPictureNoPartCarriesIsNotLoaded(t *testing.T) {
	got := readPaperText("m.eml", []byte("From: a@shop.example\r\nContent-Type: multipart/related; boundary=b\r\n\r\n"+
		"--b\r\nContent-Type: text/html\r\n\r\n<p>Your order</p><img src=\"cid:Invoice\"><img src=\"cid:invoice\">\r\n"+
		"--b\r\nContent-Type: image/png\r\nContent-ID: <logo>\r\nContent-Disposition: inline\r\n\r\nx\r\n--b--\r\n"))
	assert.Equal(t, 1, got.pictures)
	assert.Equal(t, 1, got.unloaded)
}

// A picture sent as a file and shown in the text is in the mail, and a
// reference's escapes are read as the name's characters.
func TestAPictureIsFoundByItsNameHoweverItIsSent(t *testing.T) {
	got := readPaperText("m.eml", []byte("From: a@shop.example\r\nContent-Type: multipart/related; boundary=b\r\n\r\n"+
		"--b\r\nContent-Type: text/html\r\n\r\n<p>Your order</p><img src=\"cid:invoice\"><img src=\"cid:logo%40shop.example\">\r\n"+
		"--b\r\nContent-Type: image/png\r\nContent-ID: <invoice>\r\nContent-Disposition: attachment\r\n\r\nx\r\n"+
		"--b\r\nContent-Type: image/png\r\nContent-ID: <logo@shop.example>\r\n\r\nx\r\n--b--\r\n"))
	assert.Equal(t, 2, got.pictures)
	assert.Zero(t, got.unloaded)
}
