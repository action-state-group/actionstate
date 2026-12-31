package deal

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// lampDeal is mailDeal with the seller's terms in the offer.
func lampDeal(t *testing.T, terms string) (dealID string) {
	t.Helper()
	newV1Side(t)
	offer := strings.Replace(v1OfferInput, `"owed_by": "buyer",`, `"owed_by": "buyer", "recomputed": true,`, 1)
	offer = strings.Replace(offer, `"item": "lamp", "currency": "USD"`, `"conditions": {"seller_terms": "`+terms+`"}, "item": "desk lamp", "quantity": 1, "price_minor": 6000, "currency": "USD"`, 1)
	offered := dealRun(t, "offer", "--input", writeJSON(t, offer), "--out", filepath.Join(t.TempDir(), "o.json"))
	dealID = offered["deal_id"].(string)
	intent := dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"buy the lamp"}`), "--opening", writeJSON(t, v1Opening))
	dealRun(t, "agree", offered["offer"].(string), "--admit", sealAdmit(t, "GO"), "--intent", intent["intent"].(string), "--out", filepath.Join(t.TempDir(), "a.json"))
	return dealID
}

// fileMail notes a mail and returns what was answered of it, with the
// refusal where there is one.
func fileMail(t *testing.T, dealID, file, read string) (map[string]any, error) {
	t.Helper()
	args := []string{"--profile", "deal", "deal", "note", "--deal", dealID, "--kind", "evidence", "--email", file}
	if read != "" {
		args = append(args, "--read-as", read)
	}
	out, err := invoke(t, "", args...)
	var res map[string]any
	require.NoError(t, json.NewDecoder(strings.NewReader(out)).Decode(&res), out)
	return res["paper"].(map[string]any), err
}

func readingWith(terms, line string) string {
	out, _ := json.Marshal(noteReading{Account: readAbsent, Total: readAsAgreed, Currency: readAsAgreed, Quantity: readAsAgreed, DeliveryDate: readAbsent, Terms: terms, Words: "what I read", Line: line})
	return string(out)
}

const lampMail = "Thank you.\nDesk lamp, quantity 1\nOrder total: $60.00\n\n"

// A missing reading is asked back once; then the person is asked, and a
// reading recorded for the same bytes counts.
func TestAMissingReadingIsAskedBackOnce(t *testing.T) {
	dealID := lampDeal(t, "Returns are accepted within 30 days.")
	mail := kettleMail(t)
	file := mail("Order confirmation SO-1001", lampMail, "")
	paper, err := fileMail(t, dealID, file, "")
	require.ErrorContains(t, err, "This is an input to correct")
	assert.Equal(t, paperAwaitingReading, paper["answer"])
	paper, err = fileMail(t, dealID, file, "")
	require.NoError(t, err)
	assert.Equal(t, paperAwaitingReading, paper["answer"])
	assert.Equal(t, askNext[0], paper["next"].([]any)[0])

	paper, err = fileMail(t, dealID, file, readingWith(termsUnchanged, ""))
	require.NoError(t, err)
	require.Equal(t, paperConfirmed, paper["answer"], "%v", paper)
	paper, err = fileMail(t, dealID, file, "")
	require.NoError(t, err)
	assert.Equal(t, paperConfirmed, paper["answer"], "%v", paper)
	assert.Equal(t, false, paper["recorded"])
	assert.Contains(t, fmt.Sprint(paper["why"]), "already read")

	// One changed byte is another mail.
	changed, err := fileMail(t, dealID, mail("Order confirmation SO-1001", strings.Replace(lampMail, "Thank you.", "Thank you!", 1), ""), "")
	// It is asked about, and the reading of the other bytes does not count.
	if err != nil {
		require.ErrorContains(t, err, "This is an input to correct")
	}
	assert.NotEqual(t, paperConfirmed, changed["answer"], "%v", changed)
	assert.NotContains(t, fmt.Sprint(changed["why"]), "already read")
}

// A line not sure of needs no answer when the signed offer holds it, word for
// word however the mail wraps it.
func TestALineInTheSignedOfferNeedsNoAnswer(t *testing.T) {
	const line = "Returns are accepted within 30 days."
	for name, tc := range map[string]struct {
		body, quoted string
		passes       bool
	}{
		"the offer's line, wrapped": {"Returns are accepted\nwithin 30 days.", line, true},
		"one word changed":          {"Returns are accepted within 14 days.", "Returns are accepted within 14 days.", false},
		"part of a changed line":    {"No returns are accepted within 30 days.", "accepted within 30 days.", false},
		"not in the mail":           {"See you soon.", line, false},
		"only in a picture":         {line, "", false},
	} {
		t.Run(name, func(t *testing.T) {
			dealID := lampDeal(t, line)
			paper, err := fileMail(t, dealID, kettleMail(t)("Order confirmation SO-1001", lampMail+tc.body, ""), readingWith(termsNotSure, tc.quoted))
			require.NoError(t, err)
			assert.Equal(t, tc.passes, paper["answer"] == paperConfirmed, "%v", paper)
		})
	}
}

// The person's yes to a line carries to a later mail of the same sender; a
// mail that was only filed does not.
func TestAYesToALineCarries(t *testing.T) {
	const line = "Our shop is closed on Sundays."
	dealID := lampDeal(t, "Returns are accepted within 30 days.")
	mail := kettleMail(t)
	read := readingWith(termsNotSure, line)
	paper, err := fileMail(t, dealID, mail("Order confirmation SO-1001", lampMail+line, ""), read)
	require.NoError(t, err)
	require.NotEqual(t, paperConfirmed, paper["answer"], "%v", paper)
	later := mail("Your order is on its way", lampMail+line, "")
	paper, err = fileMail(t, dealID, later, read)
	require.NoError(t, err)
	require.NotEqual(t, paperConfirmed, paper["answer"], "filed, not yet answered: %v", paper)

	pay := `{"action":"pay","amount_minor":6000,"authorized_max_minor":6000,"payment_ref":"` + v1LnHash + `"}`
	check := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, pay))
	require.Contains(t, check["card"], line, "%v", check)
	dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed", "--said", "yes", "--shown-card", shownCardFile(t, check["card"].(string)))

	paper, err = fileMail(t, dealID, mail("Your parcel", lampMail+line, ""), read)
	require.NoError(t, err)
	assert.Equal(t, paperConfirmed, paper["answer"], "%v", paper)
	assert.Contains(t, fmt.Sprint(paper["why"]), "you said yes to it")
}
