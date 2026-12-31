package deal

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Somebody who can place a mail can place a key file beside it. No command
// takes that file, so the mail is checked against DNS alone.
func TestAPlantedKeyFileBesideAPlantedMailChangesNothing(t *testing.T) {
	const name = "s1._domainkey.kettle.example"
	dealID := mailDeal(t)
	mail := kettleMail(t)("Your order", "Desk lamp, total $60.00. Thank you.", "")
	txt, err := dkimLookup(name)
	require.NoError(t, err)
	planted := writeFile(t, "key-record.txt", []byte(name+`. IN TXT "`+txt[0]+`"`))
	// The domain publishes another key, or none: here none.
	stubDNS(t, map[string]string{})
	for _, flag := range []string{"--key-record", "--dmarc-record"} {
		_, err = invoke(t, "", "--profile", "deal", "deal", "note", "--deal", dealID, "--kind", "evidence", "--email", mail, flag, planted)
		require.Error(t, err, flag)
		assert.Contains(t, err.Error(), "has no flag", flag)
	}
	out := dealRun(t, "note", "--deal", dealID, "--kind", "evidence", "--email", mail)
	assert.NotEqual(t, true, out["merchant_signed"], "no key at the domain, no sender")
	assert.Equal(t, "dns", out["key_source"])
}

// A record sealed with a supplied key, even the key the domain publishes, is
// never read as sent by the seller's domain.
func TestASuppliedKeyDoesNotConfirmTheSender(t *testing.T) {
	const name = "s1._domainkey.kettle.example"
	dealID := mailDeal(t)
	mail := kettleMail(t)("Your order", "Desk lamp, total $60.00. Thank you.", "")
	txt, err := dkimLookup(name)
	require.NoError(t, err)
	noteWithSuppliedKey(t, writeFile(t, "key.txt", []byte(name+`. IN TXT "`+txt[0]+`"`)), "")

	out := dealRun(t, "note", "--deal", dealID, "--kind", "evidence", "--email", mail, "--read-as",
		`{"account":"not in this paper","total":"as agreed","currency":"as agreed","quantity":"not in this paper","delivery_date":"not in this paper","terms":"nothing changes","words":"an ordinary confirmation"}`)
	assert.Equal(t, "supplied", out["key_source"])
	assert.NotEqual(t, true, out["merchant_signed"])

	assert.Contains(t, out["merchant_says"], "a key that was given with the email")
	assert.NotContains(t, out["merchant_says"], "signature checked")
	// The same reading passes a mail whose key came from DNS; here it asks.
	paper, ok := out["paper"].(map[string]any)
	require.True(t, ok)
	assert.NotEqual(t, paperConfirmed, paper["answer"], "%v", paper)
}

// The same record read back keeps the rule: the verdict is marked from the
// record's key source, not from anything the mail carries.
func TestASuppliedKeyIsMarkedWhenARecordIsRead(t *testing.T) {
	for source, confirmed := range map[string]bool{"dns": true, "supplied": false} {
		var m merchantEmail
		require.NoError(t, m.UnmarshalJSON([]byte(`{"key_source":"`+source+`","dkim":{"result":"pass","merchant":true}}`)))
		assert.Equal(t, confirmed, m.DKIM.confirmed(), source)
	}
}
