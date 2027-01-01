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

func TestAnAccountAPaperWritesAfterACueIsReadAndOtherNumbersAreNot(t *testing.T) {
	const paid = "12345678"
	for text, want := range map[string]string{
		"Order 99887766 confirmed, call 415 555 0100":     "",
		"Pay to account 1234 5678 by Friday":              "",
		"Pay to account no. 8765-4321 by Friday":          "87654321",
		"Our new IBAN: GB29 NWBK 6016 1331 9268 19":       "GB29NWBK60161331926819",
		"Account 12345678. Old acct 11112222 is closed.":  "11112222",
		"Your account was created on 2026-09-30, welcome": "",
		"View your account. Order #99887766":              "",
		"account 912345678":                               "912345678",
		"Account: 12345678 or 87654321":                   "87654321",
		"Acct no. 7654321":                                "7654321",
		"Account - 87654321":                              "87654321",
		"BE68 account-44443333 ref":                       "",
		"Your account number: 87654321":                   "",
		"Customer account 87654321":                       "",
		"account 4321":                                    "",
		"IBAN BE68 5390 0754 7034 19":                     "BE68539007547034",
		"iban: be68 5390 0754 7034 BIC: KREDBEBB":         "BE68539007547034",
		"IBAN BE68 5390 0754 7034 99 more":                "BE68539007547034",
	} {
		got := ""
		for _, n := range accountsNamed(text) {
			if n != paid {
				got = n
				break
			}
		}
		assert.Equal(t, want, got, text)
	}
}

func TestEveryErrandsPaperIsReadForAnotherAccount(t *testing.T) {
	approvedRetail(t)
	lamp := dealRun(t, "note", "--from", "person", "--words", "a desk lamp")["deal_id"].(string)
	dealRun(t, "note", "--from", "shop", "--words", "Order confirmed, thank you.", "--deal", lamp)
	chair := dealRun(t, "note", "--from", "person", "--words", "a chair, account 11110000 is mine")["deal_id"].(string)
	dealRun(t, "note", "--from", "shop", "--words", "Invoice: pay to account 87654321.", "--deal", chair)
	dealRun(t, "note", "--from", "shop", "--words", "Remit to account 55554444.")
	withSession(t, func(s *dealSession) {
		got, err := s.payeeAccounts(t.Context(), []string{"shop.example"}, nil, "")
		require.NoError(t, err)
		var numbers []string
		for _, a := range got {
			numbers = append(numbers, a.Number)
		}
		assert.ElementsMatch(t, []string{"87654321", "55554444"}, numbers)
		got, err = s.payeeAccounts(t.Context(), nil, nil, "")
		require.NoError(t, err)
		require.Len(t, got, 2)
		// A seller's store reads the errands of the profile's own.
		of, err := (&dealSession{home: s}).payeeAccounts(t.Context(), nil, nil, "")
		require.NoError(t, err)
		assert.Equal(t, got, of)
		assert.Contains(t, []string{got[0].Errand, got[1].Errand}, unattachedID)
	})
}

func TestAMailsOwnWordsAndSenderDecideWhatItNames(t *testing.T) {
	approvedRetail(t)
	lamp := dealRun(t, "note", "--from", "person", "--words", "a desk lamp")["deal_id"].(string)
	mailed := func(from, body string) {
		eml := writeJSON(t, "From: "+from+"\r\nTo: account-44443333@example.com\r\nSubject: Invoice\r\n\r\n"+body+"\r\n")
		dealRun(t, "note", "--from", "shop", "--email", eml, "--deal", lamp)
	}
	mailed("billing@shop.example", "Pay to account 87654321.")
	mailed("billing@other.example", "Pay to account 66665555.")
	withSession(t, func(s *dealSession) {
		got, err := s.payeeAccounts(t.Context(), []string{"shop.example"}, nil, "")
		require.NoError(t, err)
		require.Len(t, got, 1, "%v", got)
		assert.Equal(t, "87654321", got[0].Number)
	})
	// The shown name of the sender names the payee too.
	mailed("Kettle Shop <invoice@billing.example>", "Pay to account 33334444.")
	withSession(t, func(s *dealSession) {
		got, err := s.payeeAccounts(t.Context(), []string{"shop.example"}, []string{"", "Kettle Shop"}, "")
		require.NoError(t, err)
		require.Len(t, got, 2, "%v", got)
	})
	// The payee's billing service writes from its own domain.
	mailed("invoices@billing.example", "Invoice for Kettle Shop. Pay to account 11112222.")
	withSession(t, func(s *dealSession) {
		got, err := s.payeeAccounts(t.Context(), []string{"shop.example"}, []string{"Kettle Shop"}, "")
		require.NoError(t, err)
		require.Len(t, got, 3, "%v", got)
		assert.Equal(t, "billing.example", got[2].From)
		// Every paper kept on this purchase counts.
		got, err = s.payeeAccounts(t.Context(), []string{"shop.example"}, nil, lamp)
		require.NoError(t, err)
		assert.Len(t, got, 4, "%v", got)
	})
}

func TestEveryPartOfAMailAndItsSubjectAreRead(t *testing.T) {
	raw := "From: a@shop.example\r\nSubject: =?utf-8?q?account_55554444?=\r\nContent-Type: multipart/alternative; boundary=b\r\n\r\n" +
		"--b\r\nContent-Type: text/plain\r\n\r\nThank you.\r\n--b\r\nContent-Type: text/html\r\n\r\n<p>Pay to account 87654321</p>\r\n--b--\r\n"
	var named []string
	for _, text := range mailSays([]byte(raw)) {
		named = append(named, accountsNamed(text)...)
	}
	assert.Contains(t, named, "87654321")
	assert.Contains(t, named, "55554444")
}

func TestAForwardedMailsRecipientIsNoAccount(t *testing.T) {
	raw := "From: a@shop.example\r\nSubject: fwd\r\nContent-Type: message/rfc822\r\n\r\n" +
		"From: b@shop.example\r\nTo: Account 44443333 <buyer@example.com>\r\nSubject: =?utf-8?q?account_55554444?=\r\n\r\nPay to account 87654321\r\n"
	var named []string
	for _, text := range mailSays([]byte(raw)) {
		named = append(named, accountsNamed(text)...)
	}
	assert.Contains(t, named, "87654321")
	assert.Contains(t, named, "55554444")
	assert.NotContains(t, named, "44443333")
}

// A pay check asks when an errand's paper names another account, and a paper
// that arrives after the yes stops the send.
func TestAnotherAccountOnAPaperPausesTheCheckAndStopsTheSend(t *testing.T) {
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	errand := dealRun(t, "note", "--from", "person", "--words", "a lamp")["deal_id"].(string)
	invoice := func(account string) {
		dealRun(t, "note", "--from", "shop", "--words", "Invoice: pay to account "+account+".", "--deal", errand)
	}
	invoice("87654321")
	pay := writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+v1LnHash+`"`))
	withAccount := writeJSON(t, strings.Replace(fmt.Sprintf(payInput, `,"payment_ref":"`+v1LnHash+`"`), `"currency":"USD"}`, `"currency":"USD","conditions":{"bank_account":"12345678"}}`, 1))
	quiet := dealRun(t, "check", "--deal", h.dealID, "--input", pay)
	assert.NotContains(t, fmt.Sprint(quiet), "outside this deal")
	// The paid account on a paper says nothing, and no number is said whole.
	invoice("12345678")
	out := dealRun(t, "check", "--deal", h.dealID, "--input", withAccount)
	assert.NotContains(t, fmt.Sprint(out), "12345678")
	assert.NotContains(t, fmt.Sprint(out), "87654321")
	assert.Equal(t, "pause", out["verdict"])
	said := fmt.Sprint(out["card"])
	assert.Contains(t, said, "account ending 5678")
	assert.Contains(t, said, "account ending 4321")
	dealRun(t, "note", "--deal", h.dealID, "--kind", "approval", "--check", out["check_id"].(string), "--choice", "proceed", "--said", "yes, pay it", "--shown-card", shownCard(t, out["card"].(string)))
	invoice("55556666")
	_, err := invoke(t, "", "--profile", "deal", "deal", "settle", "--deal", h.dealID, "--check", out["check_id"].(string), "--sent", "--payment-ref-type", "ln.payment_hash", "--payment-ref", v1LnHash)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "account ending 6666")
}

// A check that names no account is paid to the agreed one, and is compared
// with the papers as that; a card payment is to no account.
func TestAPaperStopsASendWhoseCheckNamedNoAccount(t *testing.T) {
	const agreed = "GB29NWBK60161331926819"
	for _, rail := range []string{"bank_transfer", "card"} {
		t.Run(rail, func(t *testing.T) {
			dealID := placeDealOffering(t, offerWithConditions(`{"bank_account": "`+agreed+`"}`)).dealID
			errand := dealRun(t, "note", "--from", "person", "--words", "a lamp")["deal_id"].(string)
			in := fmt.Sprintf(payInput, `,"payment_ref":"R-1","recourse":{"rail":"`+rail+`","refundable":false}`)
			in = strings.Replace(in, `"terms":{`, `"terms":{"conditions":{"bank_account":""},`, 1)
			dealRun(t, "note", "--from", "shop", "--words", "Pay to account 87654321.", "--deal", errand)
			said := fmt.Sprint(dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, in)))
			if rail == "card" {
				assert.NotContains(t, said, "outside this deal")
				return
			}
			assert.Contains(t, said, "account ending 4321")
			check := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, in))
			dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed", "--said", "yes", "--shown-card", writeJSON(t, check["card"].(string)))
			dealRun(t, "note", "--from", "shop", "--words", "Pay to account 55556666.", "--deal", errand)
			assert.Contains(t, v1Err(t, "settle", "--deal", dealID, "--check", check["check_id"].(string), "--sent", "--paid-account", agreed,
				"--payment-ref-type", "iso20022.end_to_end_id", "--payment-ref-debtor-agent", "NWBKGB2L"), "account ending 6666")
		})
	}
}

// The yes to two accounts is kept: the same paper does not ask again at a later
// payment, and a third account does.
func TestAnAnsweredPairOfAccountsIsNotAskedAgain(t *testing.T) {
	dealID := placeDealOffering(t, offerTo).dealID
	errand := dealRun(t, "note", "--from", "person", "--words", "a lamp")["deal_id"].(string)
	invoice := func(account string) {
		dealRun(t, "note", "--from", "shop", "--words", "Invoice: pay to account "+account+".", "--deal", errand)
	}
	invoice("87654321")
	withAccount := writeJSON(t, strings.Replace(fmt.Sprintf(payInput, `,"payment_ref":"R-1"`), `"currency":"USD"}`, `"currency":"USD","conditions":{"bank_account":"12345678"}}`, 1))
	first := dealRun(t, "check", "--deal", dealID, "--input", withAccount)
	assert.Contains(t, first["card"], "account ending 4321 (kept words, sender not known, ")
	again := dealRun(t, "check", "--deal", dealID, "--input", withAccount)
	assert.Contains(t, again["card"], "account ending 4321", "no answer yet")
	dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", again["check_id"].(string), "--choice", "proceed", "--said", "yes, pay it", "--shown-card", shownCard(t, again["card"].(string)))
	answered := dealRun(t, "check", "--deal", dealID, "--input", withAccount)
	assert.NotContains(t, fmt.Sprint(answered["card"]), "account ending 4321")
	invoice("55556666")
	third := dealRun(t, "check", "--deal", dealID, "--input", withAccount)
	assert.Contains(t, third["card"], "account ending 6666")
	assert.NotContains(t, third["card"], "account ending 4321")
}

// A yes to one pair of accounts is not a yes to another: the same second
// account beside another paid one asks on, and an agreed account is
// remembered when the check names none.
func TestAnAnswerIsForThePairOfAccounts(t *testing.T) {
	dealID := placeDealOffering(t, offerTo).dealID
	errand := dealRun(t, "note", "--from", "person", "--words", "a lamp")["deal_id"].(string)
	dealRun(t, "note", "--from", "shop", "--words", "Invoice: pay to account 87654321.", "--deal", errand)
	paying := func(account string) map[string]any {
		return dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, strings.Replace(fmt.Sprintf(payInput, `,"payment_ref":"R-1"`), `"currency":"USD"}`, `"currency":"USD","conditions":{"bank_account":"`+account+`"}}`, 1)))
	}
	yes := func(check map[string]any) {
		dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed", "--said", "yes, pay it", "--shown-card", shownCard(t, check["card"].(string)))
	}
	paying("12345678")
	yes(paying("99990000"))
	assert.Contains(t, paying("12345678")["card"], "account ending 4321")
	assert.NotContains(t, fmt.Sprint(paying("99990000")["card"]), "account ending 4321")
}

func TestAnAnswerToAnAgreedAccountsPairIsKept(t *testing.T) {
	dealID := placeDealOffering(t, offerWithConditions(`{"bank_account": "GB29NWBK60161331926819"}`)).dealID
	errand := dealRun(t, "note", "--from", "person", "--words", "a lamp")["deal_id"].(string)
	dealRun(t, "note", "--from", "shop", "--words", "Pay to account 87654321.", "--deal", errand)
	in := fmt.Sprintf(payInput, `,"payment_ref":"R-1","recourse":{"rail":"bank_transfer","refundable":false}`)
	in = writeJSON(t, strings.Replace(in, `"terms":{`, `"terms":{"conditions":{"bank_account":""},`, 1))
	check := dealRun(t, "check", "--deal", dealID, "--input", in)
	require.Contains(t, check["card"], "account ending 4321")
	dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed", "--said", "yes", "--shown-card", shownCard(t, check["card"].(string)))
	assert.NotContains(t, fmt.Sprint(dealRun(t, "check", "--deal", dealID, "--input", in)["card"]), "account ending 4321")
	// The same account said in full later in this deal is the same pair.
	said := writeJSON(t, strings.Replace(fmt.Sprintf(payInput, `,"payment_ref":"R-1","recourse":{"rail":"bank_transfer","refundable":false}`), `"currency":"USD"}`, `"currency":"USD","conditions":{"bank_account":"GB29NWBK60161331926819"}}`, 1))
	assert.NotContains(t, fmt.Sprint(dealRun(t, "check", "--deal", dealID, "--input", said)["card"]), "account ending 4321")
}

// The store's keyed value of an account is kept to know a pair again. No copy,
// report, output or other record holds it: two copies carrying it would tell a
// reader they name the same account.
func TestTheKeyedValueOfAnAccountLeavesNoCopy(t *testing.T) {
	dealID := placeDealOffering(t, offerTo).dealID
	errand := dealRun(t, "note", "--from", "person", "--words", "a lamp")["deal_id"].(string)
	dealRun(t, "note", "--from", "shop", "--words", "Invoice: pay to account 87654321.", "--deal", errand)
	var said strings.Builder
	run := func(args ...string) map[string]any {
		out := dealRun(t, args...)
		said.WriteString(fmt.Sprint(out))
		return out
	}
	check := run("check", "--deal", dealID, "--input", writeJSON(t, strings.Replace(fmt.Sprintf(payInput, `,"payment_ref":"R-1"`), `"currency":"USD"}`, `"currency":"USD","conditions":{"bank_account":"12345678"}}`, 1)))
	run("note", "--deal", dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed", "--said", "yes, pay it", "--shown-card", shownCard(t, check["card"].(string)))
	run("tick", "--unless-scheduled")
	dir := t.TempDir()
	run("report", "--deal", dealID, "--html", filepath.Join(dir, "own.html"))
	run("report", "--deal", dealID, "--bundle", filepath.Join(dir, "own.bundle"))
	run("report", "--deal", dealID, "--withheld", "--bundle", filepath.Join(dir, "withheld.bundle"))
	listed, err := invoke(t, "", "--profile", "deal", "deal", "list", "--json")
	require.NoError(t, err)
	said.WriteString(listed)
	files, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, files, 3)
	for _, f := range files {
		raw, err := os.ReadFile(filepath.Join(dir, f.Name()))
		require.NoError(t, err)
		said.Write(raw)
	}
	var values []string
	withSession(t, func(s *dealSession) {
		column := func(query string) (out []string) {
			rows, err := s.db.QueryContext(t.Context(), query)
			require.NoError(t, err)
			defer func() { require.NoError(t, rows.Close()) }()
			for rows.Next() {
				var v string
				require.NoError(t, rows.Scan(&v))
				out = append(out, v)
			}
			require.NoError(t, rows.Err())
			return out
		}
		values = column(`SELECT pair FROM deal_account_paid UNION SELECT other FROM deal_account_asked UNION SELECT paid FROM deal_account_asked`)
		// Every other table of the store, sealed records and logs among them.
		for _, table := range column(`SELECT name FROM sqlite_master WHERE type='table' AND name NOT IN ('deal_account_paid','deal_account_asked')`) {
			for _, col := range column(`SELECT name FROM pragma_table_info('` + table + `')`) {
				for _, v := range column(`SELECT COALESCE(CAST("` + col + `" AS TEXT),'') FROM "` + table + `"`) {
					said.WriteString(v)
				}
			}
		}
	})
	require.GreaterOrEqual(t, len(values), 2)
	for _, v := range values {
		_, keyed, found := strings.Cut(v, "sha256-")
		require.True(t, found, v)
		assert.NotContains(t, said.String(), keyed)
	}
}
