package deal

import (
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
		equal, unequal, loose := paperAmounts(text, 500, "USD", "A-77")
		return []bool{equal, len(unequal) > 0, loose}
	}
	assert.Equal(t, []bool{true, false, false}, amounts("Order A-77 of 2026-12-31: pay $5.00 to account 11112222."))
	assert.Equal(t, []bool{true, false, false}, amounts("5,00 USD"))
	for _, text := range []string{"$5.00, due 900", "$5.00 and $5 000", "$5.00 (nine) 9", "Pay $5.00. Ref 12"} {
		assert.True(t, amounts(text)[2] || amounts(text)[1], text)
	}
	assert.Equal(t, []bool{false, true, false}, amounts("5.00 EUR"))
	assert.True(t, amounts("Amount due: -$5.00.")[2], "a negative amount")
	equal, _, loose := paperAmounts("Order 99. Pay $599 to account 11112222.", 500, "USD", "99")
	assert.False(t, equal && !loose)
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
		return strings.Replace(offerWithConditions(`{"bank_account": "11112222"}`)(key), `"currency": "USD"`, `"currency": "USD", "price_minor": 500`, 1)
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
	assert.Contains(t, v1Err(t, "check", "--ask", "--paper", paperFile(t, bad)), "--paper")
}

// A paper that states no account and no amount asks nothing; an invoice as a
// picture does.
func TestAPaperWithNoFigureAsksNothing(t *testing.T) {
	h := placeDealOffering(t, func(key string) string {
		return strings.Replace(offerWithConditions(`{"bank_account": "11112222"}`)(key), `"currency": "USD"`, `"currency": "USD", "price_minor": 500`, 1)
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
	asked := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, pay))
	assert.Equal(t, "pause", asked["verdict"], "%v", asked)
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

// A noted confirmation passes without a question only when every check the
// program can make holds; then the assistant is shown its text.
func TestAConfirmationPassesOnlyWhenEveryCheckHolds(t *testing.T) {
	const ok = "Thank you for your order.\nOrder number: SO-1001\nDesk lamp, quantity 1\nOrder total: $60.00\nSee https://kettle.example/orders/1001"
	for name, tc := range map[string]struct {
		body     string
		unsigned bool
		passes   bool
	}{
		"ordinary":            {body: ok, passes: true},
		"a file name":         {body: ok + "\nKeep invoice.pdf for your records.", passes: true},
		"unsigned":            {body: ok, unsigned: true},
		"another total":       {body: strings.Replace(ok, "$60.00", "$66.00", 1)},
		"an account":          {body: ok + "\nAccount number 99998888"},
		"words to pay":        {body: ok + "\nPlease send the payment by wire."},
		"a link elsewhere":    {body: strings.Replace(ok, "kettle.example/orders", "kettle-pay.example/orders", 1)},
		"a name before an at": {body: ok + "\nhttps://kettle.example@evil.example/pay"},
		"a bare domain":       {body: ok + "\nvisit evil.com"},
		"a long token":        {body: ok + "\nbc1qxy2kgdygjrsqtzq2n0yrf2493p83kkfjhx0wlh"},
	} {
		t.Run(name, func(t *testing.T) {
			dealID := mailDeal(t)
			var file string
			if tc.unsigned {
				stubDNS(t, map[string]string{"_dmarc.kettle.example": "v=DMARC1; p=reject"})
				file = paperFile(t, invoiceMessage("Order confirmation SO-1001", tc.body, ""))
				named := file + ".eml"
				require.NoError(t, os.Rename(file, named))
				file = named
			} else {
				file = kettleMail(t)("Order confirmation SO-1001", tc.body, "")
			}
			out := dealRun(t, "note", "--deal", dealID, "--kind", "evidence", "--email", file)
			paper, found := out["paper"].(map[string]any)
			require.True(t, found, "%v", out)
			if !tc.passes {
				assert.NotEqual(t, paperConfirmed, paper["answer"], "%v", paper)
				return
			}
			assert.Equal(t, paperConfirmed, paper["answer"], "%v", out)
			assert.Equal(t, paperByAssistant, paper["change_to_terms"])
			assert.Contains(t, paper["text"], "SO-1001")
		})
	}
}

// A picture asks nothing by itself: the assistant says what each shows, and the
// same quiet rule reads that. A mail that is mostly picture asks.
func TestAPictureInAMailIsDescribedByTheAssistant(t *testing.T) {
	const words = "Thank you for your order. We are getting your parcel ready and will write again when it leaves our shop.\nOrder number: SO-1001\nDesk lamp, quantity 1\nOrder total: $60.00"
	html := func(text string, pictures int) string {
		body := "<html><head><style>p { margin: 0 }</style></head><body><p>" + strings.ReplaceAll(text, "\n", "</p><p>") + "</p>" +
			strings.Repeat(`<img src="cid:logo">`, pictures) + "</body></html>"
		return strings.Replace(strings.Replace(invoiceMessage("Order confirmation SO-1001", "", ""), "text/plain", "text/html", 1), "\r\n\r\n\r\n", "\r\n\r\n"+body+"\r\n", 1)
	}
	for name, tc := range map[string]struct {
		mail   string
		said   []string
		passes bool
	}{
		"a plain logo":         {mail: html(words, 1), said: []string{"Company logo, no text"}, passes: true},
		"a term in a picture":  {mail: html(words, 1), said: []string{"A banner: delivery now takes 30 days"}},
		"money in a picture":   {mail: html(words, 1), said: []string{"A banner asking for a new payment"}},
		"one picture left out": {mail: html(words, 2), said: []string{"Company logo, no text"}},
		"all picture":          {mail: html("Order total: $60.00", 1), said: []string{"Company logo, no text"}},
	} {
		t.Run(name, func(t *testing.T) {
			dealID := mailDeal(t)
			file := kettleSigner(t)(tc.mail)
			note := func(said ...string) map[string]any {
				args := []string{"note", "--deal", dealID, "--kind", "evidence", "--email", file}
				for _, s := range said {
					args = append(args, "--picture", s)
				}
				paper, found := dealRun(t, args...)["paper"].(map[string]any)
				require.True(t, found)
				return paper
			}
			first := note()
			assert.NotEqual(t, paperConfirmed, first["answer"], "%v", first)
			got := note(tc.said...)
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
			if tc.passes {
				assert.Equal(t, paperPicturesUnread, first["answer"], "%v", first)
				assert.Equal(t, paperConfirmed, got["answer"], "%v", got)
				assert.Zero(t, open(), "describing the logo closes what waited for it")
				return
			}
			assert.NotEqual(t, paperConfirmed, got["answer"], "%v", got)
			assert.NotZero(t, open())
		})
	}
}

// A yes covers the papers its card named, even after one of them left the list.
func TestAYesCoversOnlyThePapersItsCardNamed(t *testing.T) {
	const words = "Thank you for your order. We are getting your parcel ready and will write again when it leaves our shop.\r\nDesk lamp, quantity 1\r\nOrder total: "
	dealID := mailDeal(t)
	sign := kettleSigner(t)
	mail := func(total, extra string) string {
		body := "<p>" + strings.ReplaceAll(words+total, "\r\n", "</p><p>") + "</p>" + extra
		head := strings.Replace(invoiceMessage("Order confirmation", "", ""), "text/plain", "text/html", 1)
		return sign(strings.Replace(head, "\r\n\r\n\r\n", "\r\n\r\n"+body+"\r\n", 1))
	}
	note := func(file string, said ...string) {
		args := []string{"note", "--deal", dealID, "--kind", "evidence", "--email", file}
		for _, s := range said {
			args = append(args, "--picture", s)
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
	logo := mail("$60.00", `<img src="cid:logo">`)
	note(logo)
	check := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, `{"action":"pay","amount_minor":6000,"authorized_max_minor":6000,"terms":{"item":"desk lamp","price_minor":6000,"currency":"USD","conditions":{"bank_account":""}},"payment_ref_after_payment":true}`))
	require.Equal(t, "pause", check["verdict"])
	note(logo, "Company logo, no text")
	require.Zero(t, open())
	note(mail("$66.00", ""))
	require.Equal(t, 1, open())
	dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed", "--said", "yes", "--shown-card", writeJSON(t, check["card"].(string)))
	assert.Equal(t, 1, open(), "the yes was to a card that did not name the second mail")
}

// A mail whose sender cannot be checked yet is refused and leaves nothing to
// ask about.
func TestAMailRefusedForDNSIsNotFiled(t *testing.T) {
	dealID := mailDeal(t)
	file := kettleMail(t)("Order confirmation SO-1001", "Thank you.\nDesk lamp, quantity 1\nOrder total: $60.00", "")
	args := []string{"note", "--deal", dealID, "--kind", "evidence", "--email", file}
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
