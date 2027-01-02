package deal

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// actionstate#3853: an amount in minor units, a quantity, a date and a date
// with a time in an offer's conditions are ordinary terms, not private data.

func offerWithConditions(conditions string) func(string) string {
	return func(key string) string {
		return strings.Replace(offerTo(key), `"terms": {`, `"terms": {"conditions": `+conditions+`,`, 1)
	}
}

func TestOrdinaryTermsReachTheCounterpartyCopy(t *testing.T) {
	for name, conditions := range map[string]string{
		"a refundable deposit": `{"seller_terms": "A deposit of $60.00 is charged.", "refundable": "part", "non_refundable_minor": "6000", "return_until": "2027-01-08"}`,
		"a fee":                `{"seller_terms": "A $25.00 return fee is deducted.", "refundable": "true", "fee_minor": "2500"}`,
		"a fee and a date":     `{"fee_minor": "5000", "cancel_until": "2027-01-01"}`,
		"a quantity":           `{"quantity": "1200"}`,
	} {
		t.Run(name, func(t *testing.T) {
			h := placeDealOffering(t, offerWithConditions(conditions))
			dealRun(t, "report", "--deal", h.dealID, "--share", "counterparty", "--to", "the reader", "--bundle", filepath.Join(t.TempDir(), "copy.json"))
		})
	}
}

// dealWithTerms runs an agreed deal whose offer holds conditions up to the
// buyer's counterparty copy, and returns the first refusal and what the steps
// wrote to standard error.
func dealWithTerms(t *testing.T, conditions string, copies ...func(audience, bundle string)) (refusal, told string) {
	t.Helper()
	usePluginVerify(t)
	seller, buyer := newV1Side(t), newV1Side(t)
	dir := t.TempDir()
	offerFile := filepath.Join(dir, "offer.json")
	agreementFile := filepath.Join(dir, "agreement.json")
	var errs bytes.Buffer
	run := func(args ...string) (map[string]any, bool) {
		full := append([]string{"--profile", "deal", "deal"}, args...)
		confirmTypedBuyerOpen(t, full)
		cmd := testCommand()
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&errs)
		cmd.SetArgs(full)
		if err := cmd.ExecuteContext(t.Context()); err != nil {
			refusal = err.Error()
			return nil, false
		}
		var v map[string]any
		_ = json.Unmarshal(out.Bytes(), &v)
		return v, true
	}
	res, ok := run("offer", "--input", writeJSON(t, offerWithConditions(conditions)(seller.party.signer)), "--out", offerFile)
	if !ok {
		return refusal, errs.String()
	}
	dealID, offer := res["deal_id"].(string), res["offer"].(string)
	seller.act(t)
	for _, step := range [][]string{{"receive", offerFile}, {"agree", offer, "--admit", sealAdmit(t, "GO"), "--out", agreementFile}} {
		if _, ok = run(step...); !ok {
			return refusal, errs.String()
		}
	}
	buyer.act(t)
	for _, step := range [][]string{
		{"receive", agreementFile},
		{"agree", offer, "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(dir, "buyer.json")},
		{"note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening)},
		{"tick", "--now"},
		{"report", "--deal", dealID, "--share", "counterparty", "--to", "the reader", "--bundle", filepath.Join(dir, "copy.json")},
	} {
		if _, ok = run(step...); !ok {
			return refusal, errs.String()
		}
	}
	for _, seen := range copies {
		for _, audience := range []string{"counterparty", "audit"} {
			path := filepath.Join(dir, audience+"-copy.json")
			if _, ok = run("report", "--deal", dealID, "--share", audience, "--to", "the reader", "--bundle", path); !ok {
				return refusal, errs.String()
			}
			raw, err := os.ReadFile(path)
			require.NoError(t, err)
			seen(audience, string(raw))
		}
	}
	return "", errs.String()
}

// A code, a card, an account number, a phone or a house number in the same
// terms is refused as before, and the refusal names the term, never a value.
func TestPrivateDigitsInTermsAreStillRefused(t *testing.T) {
	for name, c := range map[string]struct{ conditions, term, value string }{
		"a one-time code":             {`{"note": "your code is 481516"}`, "note", "481516"},
		"the same digits, other name": {`{"pickup": "481516"}`, "pickup", "481516"},
		"a house number":              {`{"house": "4815"}`, "house", "4815"},
		"a card under a fee's name":   {`{"fee_minor": "4111111111111111"}`, "fee_minor", "4111111111111111"},
		"seven digits as a fee":       {`{"fee_minor": "1000000"}`, "fee_minor", "1000000"},
		"a code beside an amount":     {`{"fee_minor": "6000", "door_code": "6000"}`, "door_code", "6000"},
		"a phone":                     {`{"contact": "+1 555 010 7788"}`, "contact", "010 7788"},
		"an account under a new name": {`{"payout": "12345678901"}`, "payout", "12345678901"},
	} {
		t.Run(name, func(t *testing.T) {
			refusal, _ := dealWithTerms(t, c.conditions)
			require.NotEmpty(t, refusal)
			assert.Contains(t, refusal, "terms.conditions."+c.term)
			assert.NotContains(t, refusal, c.value)
		})
	}
}

// Six digits are an amount; seven are not, and the refusal says how to write
// a larger one.
func TestAnAmountOfUpToSixDigitsPasses(t *testing.T) {
	for _, conditions := range []string{`{"fee_minor": "999999"}`, `{"fee": "$15,000.00"}`, `{"deposit_minor": "$15,000.00"}`} {
		refusal, _ := dealWithTerms(t, conditions)
		assert.Empty(t, refusal, conditions)
	}
	refusal, _ := dealWithTerms(t, `{"deposit_minor": "1000000"}`)
	assert.Contains(t, refusal, "too long for this version")
	assert.Contains(t, refusal, "$15,000.00")
}

func TestOrdinaryTermsWithATimeReachTheCounterpartyCopy(t *testing.T) {
	for _, conditions := range []string{
		`{"seller_terms": "Check-in is 2026-12-28 11:09.", "refundable": "true", "cancel_before_check_in_hours": "48"}`,
		`{"check_in": "2026-12-28 21:30"}`,
	} {
		refusal, _ := dealWithTerms(t, conditions)
		assert.Empty(t, refusal, conditions)
	}
}

// The party's own input is rewritten and says so; the other forms of a time
// pass or are refused by name, and none is changed unsaid.
func TestATimeInATermIsWrittenWithATBeforeSigning(t *testing.T) {
	for given, written := range map[string]string{
		"2026-12-28 21:30":       "2026-12-28T21:30",
		"2026-12-28 21:30:05":    "2026-12-28T21:30:05",
		"2026-12-28 21:30Z":      "2026-12-28T21:30Z",
		"2026-12-28 21:30+01:00": "2026-12-28T21:30+01:00",
	} {
		refusal, told := dealWithTerms(t, `{"check_in": "`+given+`"}`)
		assert.Empty(t, refusal, given)
		assert.Contains(t, told, "terms.conditions.check_in: written as "+written+"\n", given)
	}
	for _, given := range []string{"2026-12-28T21:30:05Z", "2026-12-28T21:30+01:00"} {
		refusal, told := dealWithTerms(t, `{"check_in": "`+given+`"}`)
		assert.Empty(t, refusal, given)
		assert.NotContains(t, told, "written as", given)
	}
}

// A record that arrives signed is not rewritten.
func TestWriteTermTimesLeavesOtherTextAlone(t *testing.T) {
	c := map[string]string{"a": "until 2026-13-40 21:30", "b": "room 12 2026-12-28", "c": "2026-12-28T21:30"}
	var told bytes.Buffer
	writeTermTimes(&told, c)
	assert.Equal(t, map[string]string{"a": "until 2026-13-40 21:30", "b": "room 12 2026-12-28", "c": "2026-12-28T21:30"}, c)
	assert.Empty(t, told.String())
}

func TestAnIntentNotesTermTimeIsWrittenWithAT(t *testing.T) {
	var told bytes.Buffer
	out := writeIntentTimes(&told, []byte(`{"verbatim":"x 2026-12-28 21:30","asked":{"item":"room","conditions":{"check_in":"2026-12-28 21:30"}}}`))
	assert.JSONEq(t, `{"verbatim":"x 2026-12-28 21:30","asked":{"item":"room","conditions":{"check_in":"2026-12-28T21:30"}}}`, string(out))
	assert.Contains(t, told.String(), "terms.conditions.check_in: written as 2026-12-28T21:30")

	for _, raw := range []string{`not json`, `{"verbatim":"x"}`, `{"asked":{"conditions":{"a":"b"}}}`,
		`{"asked":{"conditions":{"a":"2026-12-28 21:30"}}} {"verbatim":"y"}`,
		`{"asked":{"conditions":{"a":"2026-12-28 21:30"}}} trailing`} {
		told.Reset()
		assert.Equal(t, raw, string(writeIntentTimes(&told, []byte(raw))))
		assert.Empty(t, told.String())
	}
}

// A condition the refused page does not hold is not blamed for the refusal.
func TestARefusalNamesOnlyTermsThePageHolds(t *testing.T) {
	events := []sealedEvent{{Event: dealEvent{Intent: &dealIntent{Asked: dealTerms{Conditions: map[string]string{"door_code": "481516"}}}}}}
	secrets := []string{"481516"}
	assert.Equal(t, "terms.conditions.door_code", gateRefusedTerms([]byte(`{"door_code":"481516"}`), events, secrets, nil, nil, nil))
	assert.Empty(t, gateRefusedTerms([]byte(`{"other":"999999"}`), events, secrets, nil, nil, nil))
	assert.Empty(t, gateRefusedTerms([]byte(`{"other":"94815169"}`), events, secrets, nil, nil, nil), "the value inside a longer number is another number")
}

// actionstate#3827: a fingerprinted account shows the buyer its last four; a
// full number never reaches a shared copy.
func TestASharedCopyShowsNoMoreOfAnAccountThanTheLastFour(t *testing.T) {
	form := "ending 6819 sha256-" + strings.Repeat("0123456789abcdef", 4)
	seen := 0
	refusal, _ := dealWithTerms(t, `{"bank_account": "`+form+`"}`, func(audience, bundle string) {
		seen++
		assert.Contains(t, bundle, "ending 6819", audience)
	})
	assert.Empty(t, refusal)
	assert.Equal(t, 2, seen)
	for _, full := range []string{"GB29NWBK60161331926819", "GB29 NWBK 6016 1331 9268 19", "12-34-56 31926819"} {
		refusal, _ = dealWithTerms(t, `{"bank_account": "`+full+`"}`)
		assert.NotEmpty(t, refusal, full)
		assert.NotContains(t, refusal, "31926819", full)
	}
}

// actionstate#3827: a check records the account as a fingerprint and the last
// four, sees the same account as unchanged however it is written, catches
// another with the same last four, and keeps a phone elsewhere refused.
func TestACheckFingerprintsTheAccount(t *testing.T) {
	h := placeDealOffering(t, offerWithConditions(`{"bank_account": "GB29 NWBK 6016 1331 9268 19"}`))
	check := func(account string) string {
		out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"commit","terms":{"conditions":{"bank_account":"`+account+`"}}}`))
		raw, err := json.Marshal(out)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), "31926819")
		assert.NotContains(t, string(raw), "33331119")
		raw, err = json.Marshal(out["differences"])
		require.NoError(t, err)
		return string(raw)
	}
	const changed = "conditions.bank_account"
	assert.NotContains(t, check("gb29nwbk60161331926819"), changed)
	assert.NotContains(t, check("GB29-NWBK-6016-1331-9268-19"), changed, "a second check")
	assert.Contains(t, check("GB94BARC10201533336819"), changed, "another account with the same last four")

	assert.Contains(t, v1Err(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"commit","terms":{"conditions":{"contact":"+1 555 010 7788"}}}`)), "terms.conditions.contact")

	withSession(t, func(s *dealSession) {
		_, err := s.db.ExecContext(t.Context(), `UPDATE deal_store SET secret = randomblob(32)`)
		require.NoError(t, err)
	})
	assert.NotContains(t, check("GB29NWBK60161331926819"), changed, "the store secret changed")

	withSession(t, func(s *dealSession) {
		_, err := s.db.ExecContext(t.Context(), `DELETE FROM deal_account_keys`)
		require.NoError(t, err)
	})
	assert.Contains(t, v1Err(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"commit","terms":{"conditions":{"bank_account":"GB29NWBK60161331926819"}}}`)), "cannot compare the bank account")
}

// actionstate#3827: the recheck at the send compares the account in the form
// the check sealed it, so an unchanged one is not read as changed.
func TestTheSendRecheckComparesTheSealedAccountForm(t *testing.T) {
	t.Run("as it is read now", func(t *testing.T) { sendAfterCheck(t, func() {}) })
	// A form this version would write otherwise is still the one compared.
	t.Run("read in another form since", func(t *testing.T) {
		sendAfterCheck(t, func() {
			withSession(t, func(s *dealSession) {
				_, err := s.db.ExecContext(t.Context(), `UPDATE deal_account_keys SET account_key = ?`, bytes.Repeat([]byte{7}, 32))
				require.NoError(t, err)
			})
		})
	})
}

// sendAfterCheck checks a payment to the agreed account, runs since, and
// records the payment as sent.
func sendAfterCheck(t *testing.T, since func()) {
	t.Helper()
	const account = "GB29NWBK60161331926819"
	h := agreedBoth(t, offerWithConditions(`{"bank_account": "`+account+`"}`))
	h.buyer.act(t)
	esc := checkerPrints("escalate", newMerchant)
	sequencedChecker(t, esc, esc)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	in := fmt.Sprintf(payInput, `,"payment_ref":"`+strings.Repeat("ab", 32)+`"`)
	in = strings.Replace(in, `"currency":"USD"}`, `"currency":"USD","conditions":{"bank_account":"`+account+`"}}`, 1)
	out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, in))
	require.Equal(t, "pause", out["verdict"], "%v", out)
	_, err := answer(t, h.dealID, out["check_id"].(string), "yes", shownCard(t, out["card"].(string)))
	require.NoError(t, err)
	var digest string
	withSession(t, func(s *dealSession) {
		journal, err := s.v1DealJournal(t.Context(), h.dealID)
		require.NoError(t, err)
		digest = checkDigest(t, journal)
	})
	since()
	dealRun(t, "settle", "--deal", h.dealID, "--check", digest, "--sent", "--payment-ref-type", "ln.payment_hash")
}

// actionstate#3827: a shared copy carries an account's last four digits, as a
// business order gives them; other digits there, and under other names, stay
// refused.
func TestASharedCopyCarriesAnAccountsEnding(t *testing.T) {
	seen := 0
	refusal, _ := dealWithTerms(t, `{"payment_term": "30 days after the invoice", "bank_account": "account ending 4471"}`, func(audience, bundle string) {
		seen++
		assert.Contains(t, bundle, "account ending 4471", audience)
	})
	assert.Empty(t, refusal)
	assert.Equal(t, 2, seen)
	for _, conditions := range []string{
		`{"bank_account": "31926819 ending 4471"}`,
		`{"bank_account": "ending 931926819"}`,
		`{"payout": "account ending 4471"}`,
	} {
		refusal, _ = dealWithTerms(t, conditions)
		assert.NotEmpty(t, refusal, conditions)
	}
}

// actionstate#3827: the rule inputs, the card and the close compare an account
// as the check seals it, and say it by its last four.
func TestAnAccountIsComparedEverywhereAsTheCheckSealsIt(t *testing.T) {
	const account = "GB29NWBK60161331926819"
	h := placeDealOffering(t, offerWithConditions(`{"bank_account": "`+account+`"}`))
	in := func(a string) string {
		return `{"action":"commit","terms":{"conditions":{"bank_account":"` + a + `"}}}`
	}
	checker := stubChecker(t, "rules", checkerPrints("allow", passFinding))
	pinChecker(t, map[string]any{"command": []string{checker}})
	// material_fields_changed as the rules checker is given it.
	changed := func(a string) any {
		dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, in(a)))
		raw, err := os.ReadFile(checker + ".input")
		require.NoError(t, err)
		assert.NotContains(t, string(raw), "31926819")
		var input map[string]any
		require.NoError(t, json.Unmarshal(raw, &input))
		return input["record"].(map[string]any)["agent_input"].(map[string]any)["body"].(map[string]any)["material_fields_changed"]
	}
	assert.Equal(t, float64(0), changed(account), "the agreed account")
	assert.Equal(t, float64(1), changed("GB94BARC10201533336819"), "another account")

	out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, in("GB94BARC10201533336819")))
	card := out["card"].(string)
	assert.Contains(t, card, "Both end in 6819, but they are not the same account.")
	assert.NotContains(t, card, "sha256-")
}

// actionstate#3827: a delivered account is compared as the check sealed the
// agreed one, and recorded without its number.
func TestADeliveredAccountIsComparedAsTheAgreedOne(t *testing.T) {
	const account = "GB29NWBK60161331926819"
	for delivered, outcome := range map[string]string{account: "completed", "GB94BARC10201533336819": "mismatch"} {
		id := stickerDeal(t, "card", false)
		share := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"share_contact","disclosing_to":"counterparty","disclosing":["name"],"terms":{"conditions":{"bank_account":"`+account+`"}}}`))
		_, err := answer(t, id, share["check_id"].(string), "yes", shownCard(t, share["card"].(string)))
		require.NoError(t, err)
		closed := dealRun(t, "close", "--deal", id, "--input", writeJSON(t, `{"status":"received","delivered":{"conditions":{"bank_account":"`+delivered+`"}}}`))
		raw, err := json.Marshal(closed)
		require.NoError(t, err)
		assert.Equal(t, outcome, closed["outcome"], string(raw))
		assert.NotContains(t, string(raw), delivered)
		if outcome == "mismatch" {
			assert.Contains(t, string(raw), "agreed ending 6819, delivered another account ending 6819")
		}
	}
}

// actionstate#3827: an account a signed offer wrote as no check would take it
// is still compared, and no later step or card carries its number.
func TestASignedOffersUnusualAccountIsNotCarriedInFull(t *testing.T) {
	refuseNamedOfferAccounts = false
	t.Cleanup(func() { refuseNamedOfferAccounts = true })
	h := placeDealOffering(t, offerWithConditions(`{"bank_account": "12345:67890"}`))
	out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"commit","terms":{"conditions":{"bank_account":"GB94BARC10201533336819"}}}`))
	raw, err := json.Marshal(out)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "12345:67890")
	assert.NotContains(t, string(raw), "sha256-")
	assert.Contains(t, out["card"], "isn't written as one account number")
	assert.NotContains(t, out["card"], "different bank account")
	withSession(t, func(s *dealSession) {
		var n int
		require.NoError(t, s.db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM deal_account_keys`).Scan(&n))
		assert.Equal(t, 1, n)
	})
}

// actionstate#3827: a check that stated no account still holds what it
// compared, so a key lost after it is not silently made again.
func TestAKeyLostAfterAComparisonIsNotMadeAgain(t *testing.T) {
	h := placeDealOffering(t, offerWithConditions(`{"bank_account": "GB29NWBK60161331926819"}`))
	dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"commit"}`))
	withSession(t, func(s *dealSession) {
		_, err := s.db.ExecContext(t.Context(), `DELETE FROM deal_account_keys`)
		require.NoError(t, err)
	})
	assert.Contains(t, v1Err(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"commit","terms":{"conditions":{"bank_account":"GB29NWBK60161331926819"}}}`)), "cannot compare the bank account")
}

// actionstate#3827: the two shapes of a changed account, as Sherlock worded
// them.
func TestAChangedAccountIsSaidInItsShape(t *testing.T) {
	h := placeDealOffering(t, offerWithConditions(`{"bank_account": "GB29NWBK60161331926819"}`))
	for account, want := range map[string][2]string{
		"GB33BUKB20201555554471": {"Bank account changed since it was agreed: ending 4471 (before: ending 6819)",
			"Saying yes also agrees to a different bank account: ending 4471 (before: ending 6819)."},
		"GB94BARC10201533336819": {"Bank account changed since it was agreed. Both end in 6819, but they are not the same account",
			"Saying yes also agrees to a different bank account. Both end in 6819, but they are not the same account."},
	} {
		out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"commit","terms":{"conditions":{"bank_account":"`+account+`"}}}`))
		assert.Contains(t, differenceTexts(out), want[0], account)
		assert.Contains(t, out["card"], "\n"+want[1]+"\n", account)
		assert.NotContains(t, out["card"], "sha256-")
	}
}

// actionstate#3827: a full number against an agreed ending is neither the same
// account nor shown to be another.
func TestAFullNumberAgainstAnAgreedEndingSaysItCannotTell(t *testing.T) {
	h := placeDealOffering(t, offerWithConditions(`{"bank_account": "ending 6819"}`))
	out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"commit","terms":{"conditions":{"bank_account":"GB29NWBK60161331926819"}}}`))
	assert.Contains(t, out["card"], "\nSaying yes also agrees to a full bank account number ending 6819. The offer said only \"ending 6819\", so I cannot tell whether it is the same account.\n")
	assert.NotContains(t, out["card"], "sha256-")
}

// actionstate#3827: your own page cannot cut a signed offer, so it says when
// the full account number is in its file.
func TestTheOwnPageSaysItHoldsTheFullAccount(t *testing.T) {
	const line = "full number is in the offer record inside this file. Share this file only with someone who may see that number."
	for account, full := range map[string]bool{"GB29NWBK60161331926819": true, "account ending 6819": false, "account ending  6819 ": false} {
		h := placeDealOffering(t, offerWithConditions(`{"bank_account": "`+account+`"}`))
		file := filepath.Join(t.TempDir(), "report.html")
		dealRun(t, "report", "--deal", h.dealID, "--html", file)
		page, err := os.ReadFile(file)
		require.NoError(t, err)
		assert.Equal(t, full, strings.Contains(withoutViewerRuntime(page), line), account)
	}
}

// The sentence comes from the file, so it is there before you have noted
// anything on the deal.
func TestTheOwnPageSaysSoBeforeYouNoteAnything(t *testing.T) {
	usePluginVerify(t)
	h := agreedBoth(t, offerWithConditions(`{"bank_account": "GB29NWBK60161331926819"}`))
	h.buyer.act(t)
	file := filepath.Join(t.TempDir(), "report.html")
	dealRun(t, "report", "--deal", h.dealID, "--html", file)
	page, err := os.ReadFile(file)
	require.NoError(t, err)
	assert.Contains(t, withoutViewerRuntime(page), "full number is in the offer record inside this file.")
}

// notedAccount is the account notedAccountDeal's request states.
const notedAccount = "482913"

// notedAccountDeal is an agreed deal whose buyer's request states
// notedAccount, so the deal's account gate knows it; the buyer is acting and
// the deal is not yet ticked. It returns the deal and its files' folder.
func notedAccountDeal(t *testing.T) (*handshakeV1, string) {
	t.Helper()
	usePluginVerify(t)
	h := &handshakeV1{seller: newV1Side(t), buyer: newV1Side(t)}
	dir := t.TempDir()
	offerFile, agreement := filepath.Join(dir, "offer.json"), filepath.Join(dir, "agreement.json")
	res := dealRun(t, "offer", "--input", writeJSON(t, oneForum(h.seller.party.signer)), "--out", offerFile)
	h.dealID, h.offer = res["deal_id"].(string), res["offer"].(string)
	h.seller.act(t)
	dealRun(t, "receive", offerFile)
	dealRun(t, "agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", agreement)
	h.buyer.act(t)
	dealRun(t, "receive", agreement)
	intent := strings.Replace(strings.Replace(v1BuyerIntent, "5000", "9000", 1), `{`, `{"asked":{"conditions":{"bank_account":"`+notedAccount+`"}},`, 1)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, intent), "--opening", writeJSON(t, v1Opening))
	dealRun(t, "agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(dir, "buyer.json"))
	return h, dir
}

// actionstate#3827: an account the request states is in no record and in no
// file by its number, the holder's own included.
func TestANotedAccountIsInNoFileByItsNumber(t *testing.T) {
	const account = notedAccount
	h, dir := notedAccountDeal(t)
	dealRun(t, "tick", "--now")

	withSession(t, func(s *dealSession) {
		assert.ErrorContains(t, s.refuseAccounts(t.Context(), []string{h.dealID}, []byte(`{"value":"`+account+`"}`)), "bank account number")
		journal, err := s.v1DealJournal(t.Context(), h.dealID)
		require.NoError(t, err)
		raw, err := json.Marshal(journal)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), account, "the intent record")
		assert.Contains(t, string(raw), "ending 2913 sha256-", "the intent record")
	})
	// A dispute seals a record, so it goes last: a report rests on a checkpoint.
	for _, c := range []struct {
		name string
		args []string
	}{
		{"own bundle", []string{"report", "--deal", h.dealID, "--bundle"}},
		{"own page", []string{"report", "--deal", h.dealID, "--html"}},
		{"counterparty", []string{"report", "--deal", h.dealID, "--share", "counterparty", "--to", "the reader", "--bundle"}},
		{"audit", []string{"report", "--deal", h.dealID, "--share", "audit", "--to", "the reader", "--bundle"}},
		{"adjudicator", []string{"report", "--deal", h.dealID, "--share", "adjudicator", "--to", "the reader", "--bundle"}},
		{"dispute", []string{"dispute", "--deal", h.dealID, "--row", "paid_as_agreed", "--out"}},
	} {
		path := filepath.Join(dir, strings.ReplaceAll(c.name, " ", "-"))
		dealRun(t, append(c.args, path)...)
		assert.NotContains(t, string(mustRead(t, path)), account, c.name)
	}
}

// The same on an x-deal-v0 deal, for the request and for a change, and a
// value that cannot be recorded safely is refused without being repeated.
func TestANotedAccountOnAV0Deal(t *testing.T) {
	const account = "482913"
	id := stickerDeal(t, "card", false)
	note := func(kind, in string) []string {
		return []string{"note", "--deal", id, "--kind", kind, "--input", writeJSON(t, in)}
	}
	dealRun(t, note("intent", `{"verbatim":"buy the sticker","asked":{"conditions":{"bank_account":"`+account+`"}}}`)...)
	dealRun(t, note("change", `{"source":"the shop","terms":{"conditions":{"bank_account":"`+account+`"}}}`)...)
	for _, kind := range [][2]string{
		{"intent", `{"verbatim":"buy it","asked":{"conditions":{"bank_account":"12345:67890"}}}`},
		{"change", `{"source":"the shop","terms":{"conditions":{"bank_account":"12345:67890"}}}`},
	} {
		refusal := v1Err(t, note(kind[0], kind[1])...)
		assert.Contains(t, refusal, "terms.conditions.bank_account", kind[0])
		assert.NotContains(t, refusal, "12345:67890", kind[0])
	}
	_, export := exportRecords(t, id)
	assert.NotContains(t, string(mustRead(t, export)), account, "the records")
	dir := t.TempDir()
	for name, args := range map[string][]string{
		"own bundle":   {"report", "--deal", id, "--bundle"},
		"own page":     {"report", "--deal", id, "--html"},
		"counterparty": {"report", "--deal", id, "--share", "counterparty", "--to", "the reader", "--html"},
	} {
		path := filepath.Join(dir, strings.ReplaceAll(name, " ", "-"))
		dealRun(t, append(args, path)...)
		assert.NotContains(t, string(mustRead(t, path)), account, name)
	}
}

// actionstate#3827: a copy for others that writes a noted account is refused,
// though no step holds the number.
func TestACopyWritingANotedAccountIsRefused(t *testing.T) {
	const account = "482913"
	usePluginVerify(t)
	for item, refused := range map[string]bool{"lamp 482913": true, "lamp mk2": false} {
		h := &handshakeV1{seller: newV1Side(t), buyer: newV1Side(t)}
		dir := t.TempDir()
		offerFile, agreement := filepath.Join(dir, "offer.json"), filepath.Join(dir, "agreement.json")
		offer := strings.Replace(oneForum(h.seller.party.signer), `"item": "lamp"`, `"item": "`+item+`"`, 1)
		require.Contains(t, offer, item)
		res := dealRun(t, "offer", "--input", writeJSON(t, offer), "--out", offerFile)
		h.dealID, h.offer = res["deal_id"].(string), res["offer"].(string)
		h.seller.act(t)
		dealRun(t, "receive", offerFile)
		dealRun(t, "agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", agreement)
		h.buyer.act(t)
		dealRun(t, "receive", agreement)
		intent := strings.Replace(strings.Replace(v1BuyerIntent, "5000", "9000", 1), `{`, `{"asked":{"conditions":{"bank_account":"`+account+`"}},`, 1)
		dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, intent), "--opening", writeJSON(t, v1Opening))
		dealRun(t, "agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(dir, "buyer.json"))
		dealRun(t, "tick", "--now")
		args := []string{"report", "--deal", h.dealID, "--share", "counterparty", "--to", "the reader", "--bundle", filepath.Join(dir, "copy.json")}
		if !refused {
			dealRun(t, args...)
			continue
		}
		refusal := v1Err(t, args...)
		// The older gate may refuse it first, under its own reason.
		assert.Regexp(t, "refusing to write|Not written", refusal)
		assert.NotContains(t, refusal, account)
	}
}

// The recipient goes into a History after every deal's own copy is made: the
// finished file is what is read.
func TestAHistoryNamingTheAccountInItsRecipientIsNotWritten(t *testing.T) {
	const account = "482913"
	id := stickerDeal(t, "card", false)
	dealRun(t, "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"buy the sticker","asked":{"conditions":{"bank_account":"`+account+`"}}}`))
	out := filepath.Join(t.TempDir(), "history.json")
	refusal := v1Err(t, "history", "--deal", id, "--to", "Accounts "+account, "--out", out, "--with-payments")
	assert.Contains(t, refusal, "bank account number")
	assert.NotContains(t, refusal, account)
	assert.NoFileExists(t, out)
	dealRun(t, "history", "--deal", id, "--to", "Accounts", "--out", out, "--with-payments")
}

// A record to send that writes the account is refused before it is sealed.
func TestARecordToSendNamingTheAccountIsNotSealed(t *testing.T) {
	const account = "482913"
	h, _ := adjudicatedDeal(t)
	dir := t.TempDir()
	h.seller.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1Intent), "--opening", writeJSON(t, v1Opening))
	dealRun(t, "note", "--deal", h.dealID, "--kind", "change", "--input", writeJSON(t, `{"source":"the bank","terms":{"conditions":{"bank_account":"`+account+`"}}}`))
	check := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, v1SellerCommit))
	sent := filepath.Join(dir, "sent.json")
	send := func(tracking string) []string {
		return []string{"perform", "--deal", h.dealID, "--check", check["check_id"].(string), "--act", "deliver", "--observed", "carrier_scan",
			"--carrier", "Post", "--tracking", tracking, "--confirm", "--out", sent}
	}
	refusal := v1Err(t, send(account)...)
	assert.Contains(t, refusal, "bank account number")
	assert.NotContains(t, refusal, account)
	assert.NoFileExists(t, sent)
	leg := filepath.Join(dir, "paid.json")
	// An amount is sealed too, so every typed value is read.
	refusal = v1Err(t, "settle", "--deal", h.dealID, "--received", account, "--receive-fee", "0", "--payment-ref-type", "x-deal-v1.cash", "--status", "settled", "--out", leg)
	assert.Contains(t, refusal, "bank account number")
	assert.NotContains(t, refusal, account)
	assert.NoFileExists(t, leg)
	// Nothing was sealed, so the act is still to be done.
	dealRun(t, send("771100")...)
	// A record sealed before its number was noted as an account is not
	// written again.
	dealRun(t, "note", "--deal", h.dealID, "--kind", "change", "--input", writeJSON(t, `{"source":"the bank","terms":{"conditions":{"bank_account":"771100"}}}`))
	// The writer reads the pair it is given, whenever it was sealed.
	var push v1Push
	require.NoError(t, json.Unmarshal(mustRead(t, sent), &push))
	again := filepath.Join(dir, "again.json")
	withSession(t, func(s *dealSession) {
		err := s.writePush(t.Context(), testCommand(), h.dealID, push.Record, again, map[string]any{})
		assert.ErrorContains(t, err, "bank account number")
	})
	assert.NoFileExists(t, again)
}

// actionstate#3827: within one deal a number always gives the same value;
// values from different deals cannot be compared.
func TestAnAccountsValueIsOfItsDeal(t *testing.T) {
	const note = `{"source":"the shop","terms":{"conditions":{"bank_account":"%s"}}}`
	first := stickerDeal(t, "card", false)
	second := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"web",
		"intent":{"verbatim":"buy another sticker","max_total_minor":500,"allowed":["pay"]},
		"who":{"name":"Sticker Marketplace","domain":"stickers.example"},
		"terms":{"item":"otter sticker","price_minor":454,"currency":"USD"},
		"recourse":{"rail":"card","refundable":true}}`))["deal_id"].(string)
	values := func(id string, accounts ...string) []string {
		for _, account := range accounts {
			dealRun(t, "note", "--deal", id, "--kind", "change", "--input", writeJSON(t, fmt.Sprintf(note, account)))
		}
		var out []string
		withSession(t, func(s *dealSession) {
			events, err := s.accountSteps(t.Context(), id)
			require.NoError(t, err)
			for _, se := range events {
				for _, terms := range eventTerms(se.Event) {
					if v := terms.Conditions[bankAccountCondition]; v != "" {
						out = append(out, v)
					}
				}
			}
		})
		require.Len(t, out, len(accounts))
		return out
	}
	one := values(first, "GB29 NWBK 6016 1331 9268 19", "gb29nwbk60161331926819")
	assert.Equal(t, one[0], one[1])
	other := values(second, "GB29NWBK60161331926819")
	assert.NotEqual(t, one[0], other[0])
}

// A bank's own reference is a fact: it is recorded and sent to the other side
// as given, and a copy for anyone else that carries it is refused, naming it.
func TestAReferenceNamingTheAccountIsRecordedAndNotPassedOn(t *testing.T) {
	// One on record from before the check refused such a reference, or one a
	// bank returns.
	refuseAccountReferences = false
	t.Cleanup(func() { refuseAccountReferences = true })
	const account = "771100"
	dealID := noLayerAgreed(t)
	dealRun(t, "note", "--deal", dealID, "--kind", "change", "--input", writeJSON(t, `{"source":"the bank","terms":{"conditions":{"bank_account":"`+account+`"}}}`))
	out := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+account+`"`)))
	check := out["check_id"].(string)
	if out["verdict"] != "pass" {
		dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", check, "--choice", "proceed", "--said", "yes", "--shown-card", writeJSON(t, out["card"].(string)))
	}
	dealRun(t, "settle", "--deal", dealID, "--check", check, "--sent", "--payment-ref-type", merchantOrderType, "--payment-ref-origin", shop)
	// What follows a payment already sent is done under today's rules.
	refuseAccountReferences = true
	leg := filepath.Join(t.TempDir(), "paid.json")
	dealRun(t, "settle", "--deal", dealID, "--check", check, "--status", "settled", "--out", leg)
	assert.Equal(t, account, legRef(t, leg)["value"])
	dealRun(t, "tick", "--now")
	// The holder's own copy is theirs: it carries the reference.
	dealRun(t, "report", "--deal", dealID, "--bundle", filepath.Join(t.TempDir(), "own.json"))
	copyFile := filepath.Join(t.TempDir(), "copy.json")
	refusal := v1Err(t, "report", "--deal", dealID, "--share", "audit", "--to", "the reader", "--bundle", copyFile)
	assert.Contains(t, refusal, "refusing to write")
	assert.NotContains(t, refusal, account)
	assert.NoFileExists(t, copyFile)
}

// A field other than the bank account that writes it is refused before the
// step is sealed, and named.
func TestAnotherFieldNamingTheAccountIsNotRecorded(t *testing.T) {
	const account = "771100"
	id := stickerDeal(t, "card", false)
	note := func(conditions string) []string {
		return []string{"note", "--deal", id, "--kind", "change", "--input", writeJSON(t, `{"source":"the shop","terms":{"conditions":`+conditions+`}}`)}
	}
	refusal := v1Err(t, note(`{"bank_account":"`+account+`","pay_to":"`+account+`"}`)...)
	assert.Contains(t, refusal, `"pay to" contains this deal's bank account number`, "in the same step")
	assert.NotContains(t, refusal, account)
	dealRun(t, note(`{"bank_account":"`+account+`"}`)...)
	assert.Contains(t, v1Err(t, note(`{"pay_to":"account `+account+`"}`)...), `"pay to"`)
	// Any other member of the terms, a change's source, and a member that
	// borrows what the offer states elsewhere.
	assert.Contains(t, v1Err(t, "note", "--deal", id, "--kind", "change", "--input", writeJSON(t, `{"source":"bank","terms":{"place":"desk `+account+`"}}`)), `"place"`)
	assert.Contains(t, v1Err(t, "note", "--deal", id, "--kind", "change", "--input", writeJSON(t, `{"source":"desk `+account+`","terms":{"item":"sticker"}}`)), `"source"`)
	// A name, a condition beside a member of the same name, and an evidence
	// note's source.
	for _, args := range [][]string{
		note(`{"bank_` + account + `":"confirmed"}`),
		{"note", "--deal", id, "--kind", "change", "--input", writeJSON(t, `{"source":"bank","terms":{"place":"office","conditions":{"place":"`+account+`"}}}`)},
		{"note", "--deal", id, "--kind", "evidence", "--input", writeJSON(t, `{"about":"payment","source":"bank_`+account+`"}`)},
		{"note", "--deal", id, "--kind", "evidence", "--object", writeFile(t, "proof", []byte("paid")), "--object-type", "receipt." + account},
		{"note", "--deal", id, "--kind", "change", "--input", writeJSON(t, `{"source":"bank","terms":{"price_minor":`+account+`}}`)},
	} {
		refusal = v1Err(t, args...)
		assert.Contains(t, refusal, "bank account number")
		assert.NotContains(t, refusal, account)
	}
	_, export := exportRecords(t, id)
	assert.NotContains(t, string(mustRead(t, export)), account)

	// An order check's file, and a request record, are read before they are kept.
	withSession(t, func(s *dealSession) {
		_, err := s.recordExchange(t.Context(), id, dealExchangeRequest, "", map[string]interface{}{"responder": account})
		assert.ErrorContains(t, err, "bank account number")
		_, err = s.recordExchange(t.Context(), id, dealExchangeRequest, "", map[string]interface{}{"responder": "the shop"})
		assert.NoError(t, err)
	})
}

// A held object is a copy when it is written out, and an order check's file is
// read before it is sealed.
func TestAHeldFileNamingTheAccountIsNotCopiedOrSealed(t *testing.T) {
	const account = "771100"
	dealID := noLayerAgreed(t)
	noteOrder(t, dealID, "ucp_order")
	dealRun(t, "note", "--deal", dealID, "--kind", "change", "--input", writeJSON(t, `{"source":"the bank","terms":{"conditions":{"bank_account":"`+account+`"}}}`))
	good := orderChecksJSON(t, "ucp")
	bad := strings.Replace(good, `"SHA-256 of the held bytes"`, `"paid to `+account+`"`, 1)
	require.NotEqual(t, good, bad)
	out, err := keepOrderChecks(t, dealID, bad)
	require.Error(t, err, out)
	assert.Contains(t, err.Error(), "bank account number")
}

// An approval's own option label is read before the approval is sealed, and a
// held object before it is written out.
func TestALabelOrAHeldObjectNamingTheAccountIsRefused(t *testing.T) {
	const account = "771100"
	dealFixture(t)
	id := retailDeal(t)
	dealRun(t, "note", "--deal", id, "--kind", "change", "--input", writeJSON(t, `{"source":"the bank","terms":{"conditions":{"bank_account":"`+account+`"}}}`))
	dealRun(t, "note", "--deal", id, "--kind", "evidence", "--object", writeFile(t, "o", []byte("pay to "+account)), "--object-type", "delivery.proof")
	dir := t.TempDir()
	_, err := verifyObject(t, "--deal", id, "--out", dir)
	require.ErrorContains(t, err, "bank account number")
	assert.NoFileExists(t, filepath.Join(dir, "object"))

	check := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"commit","amount_minor":100}`))
	_, err = approvalSaying(t, check, "proceed", "yes", `{"hold":"Hold","proceed":"Pay `+account+`"}`)
	require.ErrorContains(t, err, `"the proceed option"`)
	assert.NotContains(t, err.Error(), account)
}

// A send reads past a payment reference's value and nothing else.
func TestASendReadsPastOnlyThePaymentReference(t *testing.T) {
	key := make([]byte, 32)
	g := &accountGate{key: key, pastRefs: true, forms: map[string]bool{accountForm(key, "771100"): true}, endings: map[string]bool{"1100": true}}
	// Padded to a record's length: a short string is read as text.
	b64 := func(s string) string {
		return base64.StdEncoding.EncodeToString([]byte(s + strings.Repeat(" ", maxAccountText)))
	}
	for _, passes := range []string{
		`{"payment_ref":"771100"}`, `{"settlement":{"payment_ref":{"value":"771100"}}}`, `{"record":"` + b64(`{"body":{"payment_ref":"771100"}}`) + `"}`,
	} {
		assert.NoError(t, g.check([]byte(passes)), passes)
	}
	m := &accountGate{key: key, pastRefs: true, forms: map[string]bool{accountForm(key, "m123456a"): true, accountForm(key, "M123456A"): true}, endings: map[string]bool{"456a": true, "456A": true}}
	assert.ErrorContains(t, m.check([]byte(`{"tracking":"M123456A"}`)), "bank account number")
	// An account number that is also base64 of a JSON array is read as text.
	const coded = "WzE0MDA0M10"
	a := &accountGate{key: key, pastRefs: true, forms: map[string]bool{accountForm(key, strings.ToUpper(coded)): true}, endings: map[string]bool{"0M10": true}}
	assert.ErrorContains(t, a.check([]byte(`{"tracking":"`+coded+`"}`)), "bank account number")
	const object = "eyJpZCI6NDQ0NDQ0NDR9"
	o := &accountGate{key: key, pastRefs: true, forms: map[string]bool{accountForm(key, strings.ToUpper(object)): true}, endings: map[string]bool{"NDR9": true}}
	assert.ErrorContains(t, o.check([]byte(`{"tracking":"`+object+`"}`)), "bank account number")
	short := base64.StdEncoding.EncodeToString([]byte(`{"tracking":"T000000000000000000","account":"771100"}`))
	assert.ErrorContains(t, g.check([]byte(`{"tracking":"`+short[:64]+`\n`+short[64:]+`"}`)), "bank account number")
	for _, refused := range []string{
		`{"payment_ref":"771100","rail":"wire_771100"}`, `{"payment_ref":[{"memo":"771100"}]}`, `{"payment_ref":{"value":"771100","origin":"https://shop771100.example"}}`,
		`{"record":"` + b64(`{"body":{"payment_ref":"771100","note":"771100"}}`) + `"}`, `{"tracking":771100}`,
	} {
		assert.ErrorContains(t, g.check([]byte(refused)), "bank account number", refused)
	}
}

// The referee's copy shows an account in a payment reference only on the
// sender's yes, asked each time; "no" makes no copy. Both answers are recorded.
func TestARefereeCopyAsksBeforeShowingAnAccountInAReference(t *testing.T) {
	const account = "771100"
	dealID := noLayerAgreed(t)
	dealRun(t, "note", "--deal", dealID, "--kind", "change", "--input", writeJSON(t, `{"source":"the bank","terms":{"conditions":{"bank_account":"`+account+`"}}}`))
	withSession(t, func(s *dealSession) {
		asked := func(answer, file string) error {
			c := &cobra.Command{}
			c.SetContext(t.Context())
			c.Flags().String(refereeAccountFlag, answer, "")
			s.refereeSeesAccount = false
			return s.refereeAccount(c, dealID, "referee-key", []byte(file))
		}
		ref := `{"payment_ref":"` + account + `"}`
		assert.ErrorContains(t, asked("", ref), "Include it?")
		assert.ErrorContains(t, asked("no", ref), "cannot go to them")
		assert.Error(t, s.refuseAccounts(t.Context(), []string{dealID}, []byte(ref)))
		require.NoError(t, asked("yes", ref))
		assert.NoError(t, s.refuseAccounts(t.Context(), []string{dealID}, []byte(ref)))
		assert.ErrorContains(t, asked("yes", `{"memo":"`+account+`"}`), "bank account number", "a yes covers the reference alone")
		rows, err := s.exchangeRows(t.Context(), `kind=?`, dealExchangeRefereeAccount)
		require.NoError(t, err)
		assert.Len(t, rows, 2)
	})
}
