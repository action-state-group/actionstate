package deal

import (
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// storeBytes is every file beside the profile's database, by content.
func storeBytes(t *testing.T) map[string][32]byte {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(filepath.Dir(v1Profile(t).Connection.Database), "*"))
	require.NoError(t, err)
	out := map[string][32]byte{}
	for _, f := range files {
		info, err := os.Stat(f)
		require.NoError(t, err)
		// The shared-memory index of an open database holds no record.
		if info.IsDir() || strings.HasSuffix(f, "-shm") {
			continue
		}
		data, err := os.ReadFile(f)
		require.NoError(t, err)
		out[filepath.Base(f)] = sha256.Sum256(data)
	}
	require.NotEmpty(t, out)
	return out
}

func askResults(t *testing.T, out map[string]any) map[string]string {
	t.Helper()
	got := map[string]string{}
	values, _ := out["values"].([]any)
	for _, v := range values {
		m := v.(map[string]any)
		got[m["field"].(string)] = m["result"].(string)
	}
	return got
}

func TestAQuestionAboutAPaperComparesAndChangesNothing(t *testing.T) {
	const account = "12345678"
	h := placeDealOffering(t, func(key string) string {
		return strings.Replace(offerWithConditions(`{"bank_account": "`+account+`"}`)(key), `"currency": "USD"`, `"currency": "USD", "price_minor": 4000000`, 1)
	})
	ask := func(paper string) map[string]any {
		return dealRun(t, "check", "--ask", "--input", writeJSON(t, paper))
	}
	before := storeBytes(t)

	same := ask(`{"seller":"Kettle Shop","amount":"$40,000.00","currency":"usd","bank_account":"Acme Bank 1234 5678","tax":"$3.00"}`)
	assert.Equal(t, h.dealID, same["deal_id"], "%v", same)
	assert.Equal(t, "yes", same["seller_fits"])
	got := askResults(t, same)
	assert.Equal(t, askMatches, got["amount"], "%v", same)
	assert.Equal(t, askMatches, got["currency"])
	assert.Equal(t, askMatches, got["conditions.bank_account"], "%v", same)
	assert.Equal(t, askNotCompared, got["tax"])
	assert.Equal(t, false, same["record_checked"])
	assert.NotContains(t, same, "proceed")
	assert.Contains(t, same["say"], "does not allow a payment")
	assert.Nil(t, same["next"])

	other := ask(`{"seller":"https://www.kettle.example/","amount_minor":4100000,"bank_account":"99990000","order_number":"A-7","quantity":2}`)
	got = askResults(t, other)
	assert.Equal(t, askDiffers, got["amount"], "%v", other)
	assert.Equal(t, askDiffers, got["conditions.bank_account"], "%v", other)
	assert.Equal(t, askNotAgreed, got["order_number"])
	assert.Equal(t, askNotAgreed, got["quantity"])
	assert.Contains(t, other["next"], "deal note --deal "+h.dealID)

	stranger := ask(`{"seller":"Somebody Else","amount":"40000"}`)
	assert.Equal(t, "no", stranger["seller_fits"])
	assert.Contains(t, stranger["say"], "No deal here is with the seller")
	assert.Equal(t, askNotCompared, askResults(t, stranger)["conditions.bank_account"])
	assert.Equal(t, "not_stated", ask(`{"amount":"40000"}`)["seller_fits"])
	text, err := json.Marshal([]any{same, other, stranger})
	require.NoError(t, err)
	assert.NotContains(t, string(text), account)

	unread := v1Err(t, "check", "--ask", "--input", writeJSON(t, `{"amount_minor":-1,"quantity":"a few","bank_account":"Acme Bank"}`))
	for _, name := range []string{"amount_minor", "quantity", "bank_account"} {
		assert.Contains(t, unread, name)
	}
	assert.Equal(t, before, storeBytes(t), "a question changes nothing")

	// The payment check finds the same differences on the same values.
	out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"pay","amount_minor":4100000,"authorized_max_minor":4100000,"terms":{"price_minor":4100000,"conditions":{"bank_account":"99990000"}},"recourse":{"rail":"card","refundable":true},"payment_ref":"A-7"}`))
	var fields []string
	for _, d := range out["differences"].([]any) {
		if f, ok := d.(map[string]any)["field"].(string); ok {
			fields = append(fields, f)
		}
	}
	assert.Contains(t, fields, "price")
	assert.Contains(t, fields, "conditions.bank_account")
}

// With no second account fingerprint and no key yet, the question still
// compares, and makes none.
func TestAQuestionBeforeAnyAccountKeyMakesNone(t *testing.T) {
	h := placeDealOffering(t, offerWithConditions(`{"bank_account": "12345678"}`))
	before := storeBytes(t)
	out := dealRun(t, "check", "--ask", "--input", writeJSON(t, `{"seller":"Kettle Shop","bank_account":"12345678"}`))
	assert.Equal(t, askMatches, askResults(t, out)["conditions.bank_account"], "%v", out)
	assert.Equal(t, before, storeBytes(t))
	withSession(t, func(s *dealSession) {
		var n int
		require.NoError(t, s.db.QueryRow(`SELECT COUNT(*) FROM deal_account_keys WHERE deal_id=?`, h.dealID).Scan(&n))
		assert.Zero(t, n)
	})
}

func TestAQuestionNeverGuessesBetweenDeals(t *testing.T) {
	h := placeDealOffering(t, offerTo)
	second := dealRun(t, "offer", "--input", writeJSON(t, v1OfferInput), "--out", filepath.Join(t.TempDir(), "second.json"))["deal_id"].(string)
	dealRun(t, "note", "--deal", second, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	before := storeBytes(t)
	out := dealRun(t, "check", "--ask", "--input", writeJSON(t, `{"seller":"Kettle Shop","amount":"5"}`))
	assert.Len(t, out["choose"], 2, "%v", out)
	assert.Nil(t, out["deal_id"])
	assert.Nil(t, out["values"])
	assert.Contains(t, out["next"], "--deal ID")
	assert.Equal(t, before, storeBytes(t))
	named := dealRun(t, "check", "--ask", "--deal", h.dealID, "--input", writeJSON(t, `{"amount":"5"}`))
	assert.Equal(t, h.dealID, named["deal_id"])
	empty := v1Err(t, "check", "--ask", "--deal", "deal-nope", "--input", writeJSON(t, `{"amount":"5"}`))
	assert.Contains(t, empty, "no deal deal-nope")
}

func TestAQuestionReadsAmountsAsWritten(t *testing.T) {
	for written, want := range map[string]int64{"$40,000.00": 4000000, "USD 40000": 4000000, "40000.5 USD": 4000050} {
		n, other, ok := askMinor(written, "USD")
		assert.True(t, ok && !other, written)
		assert.Equal(t, want, n, written)
	}
	for _, written := range []string{"40,00", "4,0000", "-40", "forty", "40.001"} {
		_, _, ok := askMinor(written, "USD")
		assert.False(t, ok, written)
	}
	_, _, ok := askMinor("oops40", "")
	assert.False(t, ok)
	_, err := readAskPaper([]byte(`{"amount":"oops40"}`))
	assert.ErrorContains(t, err, "amount")
	_, err = readAskPaper([]byte(`{"amount":"1.234"}`))
	assert.NoError(t, err, "three decimals are some currency's")
	n, _, ok := askMinor("KWD 1.234", "")
	assert.True(t, ok)
	assert.Equal(t, int64(1234), n)
	n, _, ok = askMinor("1.234", "KWD")
	assert.True(t, ok)
	assert.Equal(t, int64(1234), n)
	_, other, _ := askMinor("€40.00", "USD")
	assert.True(t, other)
	_, err = readAskPaper([]byte(`{"amount":"oops","quantity":"many"}`))
	assert.ErrorContains(t, err, "amount")
	assert.ErrorContains(t, err, "quantity")
}

// What `next` names runs as written, on a deal that differs, and files the paper.
func TestAQuestionsNextCommandFilesThePaper(t *testing.T) {
	h := placeDealOffering(t, offerWithConditions(`{"bank_account": "12345678"}`))
	paper := writeJSON(t, `{"seller":"Kettle Shop","bank_account":"99990000"}`)
	out := dealRun(t, "check", "--ask", "--input", paper)
	assert.Equal(t, true, out["agreed"], "%v", out)
	next := out["next"].(string)
	assert.Contains(t, out["say"], next)
	args := strings.Fields(strings.ReplaceAll(next[strings.LastIndex(next, " deal ")+len(" deal "):], "'", ""))
	dealRun(t, args...)
	assert.Contains(t, args, h.dealID)
}

// An older store is read as it is.
func TestAQuestionMigratesNothing(t *testing.T) {
	placeDealOffering(t, offerTo)
	withSession(t, func(s *dealSession) {
		_, err := s.db.Exec(`ALTER TABLE deal_v1_events DROP COLUMN record_type`)
		require.NoError(t, err)
	})
	before := storeBytes(t)
	_, _ = invoke(t, "", "--profile", "deal", "deal", "check", "--ask", "--input", writeJSON(t, `{"amount":"5"}`))
	assert.Equal(t, before, storeBytes(t))
}

// Before the other side agrees, the values are the offer's, and said so.
func TestAQuestionAboutAnOfferSaysItIsOne(t *testing.T) {
	placeDealOffering(t, offerTo)
	second := dealRun(t, "offer", "--input", writeJSON(t, v1OfferInput), "--out", filepath.Join(t.TempDir(), "second.json"))["deal_id"].(string)
	dealRun(t, "note", "--deal", second, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	out := dealRun(t, "check", "--ask", "--deal", second, "--input", writeJSON(t, `{"currency":"EUR"}`))
	assert.Equal(t, false, out["agreed"], "%v", out)
	assert.Nil(t, out["agreed_on"])
	assert.Contains(t, out["say"], "the offer USD")
	for _, v := range out["values"].([]any) {
		assert.Nil(t, v.(map[string]any)["agreed"], "%v", v)
	}
}

// An amount in any currency is read by its own precision, then told apart from
// the agreed currency: never refused for the other one's decimals.
func TestAnAmountInAnotherCurrencyIsADifference(t *testing.T) {
	for _, written := range []string{"KWD 1.234", "1.234 KWD", "JPY 40", "€40.00", "EUR 40.5", "BHD 0.001"} {
		for _, agreed := range []string{"USD", "JPY", "KWD"} {
			if strings.Contains(written, agreed) {
				continue
			}
			_, other, ok := askMinor(written, agreed)
			assert.True(t, ok && other, "%s against %s", written, agreed)
		}
	}
	placeDealOffering(t, func(key string) string {
		return strings.Replace(offerTo(key), `"currency": "USD"`, `"currency": "USD", "price_minor": 4000`, 1)
	})
	out := dealRun(t, "check", "--ask", "--input", writeJSON(t, `{"seller":"Kettle Shop","amount":"KWD 1.234"}`))
	assert.Equal(t, askDiffers, askResults(t, out)["amount"], "%v", out)
}
