package deal

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/emersion/go-msgauth/dkim"
	"github.com/stretchr/testify/require"
)

// mailDeal is an agreed order of one desk lamp for $60 from kettle.example,
// with no limit of the buyer's noted.
func mailDeal(t *testing.T) (dealID string) {
	t.Helper()
	newV1Side(t)
	offer := strings.Replace(v1OfferInput, `"owed_by": "buyer",`, `"owed_by": "buyer", "recomputed": true,`, 1)
	offer = strings.Replace(offer, `"item": "lamp", "currency": "USD"`, `"item": "desk lamp", "quantity": 1, "price_minor": 6000, "currency": "USD"`, 1)
	offered := dealRun(t, "offer", "--input", writeJSON(t, offer), "--out", filepath.Join(t.TempDir(), "o.json"))
	dealID = offered["deal_id"].(string)
	intent := dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"buy the lamp"}`), "--opening", writeJSON(t, v1Opening))
	dealRun(t, "agree", offered["offer"].(string), "--admit", sealAdmit(t, "GO"), "--intent", intent["intent"].(string), "--out", filepath.Join(t.TempDir(), "a.json"))
	return dealID
}

// kettleMail signs emails for kettle.example with one throwaway key, whose
// record the stubbed DNS answers.
func kettleMail(t *testing.T) (write func(subject, body, attachment string) string) {
	t.Helper()
	sign := kettleSigner(t)
	return func(subject, body, attachment string) string {
		return sign(invoiceMessage(subject, body, attachment))
	}
}

// kettleSigner signs a message as kettle.example and writes it to a file.
func kettleSigner(t *testing.T) (write func(msg string) string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	require.NoError(t, err)
	stubDNS(t, map[string]string{
		"s1._domainkey.kettle.example": "v=DKIM1; k=rsa; p=" + base64.StdEncoding.EncodeToString(der),
		"_dmarc.kettle.example":        "v=DMARC1; p=reject",
	})
	return func(msg string) string {
		var signed bytes.Buffer
		require.NoError(t, dkim.Sign(&signed, strings.NewReader(msg), &dkim.SignOptions{
			Domain: "kettle.example", Selector: "s1", Signer: key, Hash: crypto.SHA256,
			HeaderCanonicalization: dkim.CanonicalizationRelaxed, BodyCanonicalization: dkim.CanonicalizationRelaxed,
			HeaderKeys: []string{"From", "To", "Subject", "Date", "Message-ID", "MIME-Version", "Content-Type"},
		}))
		file := filepath.Join(t.TempDir(), "mail.eml")
		require.NoError(t, os.WriteFile(file, signed.Bytes(), 0o600))
		return file
	}
}

func invoiceMessage(subject, body, attachment string) string {
	body = strings.ReplaceAll(body, "\n", "\r\n")
	head := "From: Kettle Shop <sales@kettle.example>\r\nTo: Sam Customer <sam.customer@mail.example>\r\nSubject: " + subject +
		"\r\nDate: Sat, 03 Oct 2026 21:14:05 +0000\r\nMessage-ID: <1@kettle.example>\r\nMIME-Version: 1.0\r\n"
	if attachment == "" {
		return head + "Content-Type: text/plain; charset=utf-8\r\n\r\n" + body + "\r\n"
	}
	return head + "Content-Type: multipart/mixed; boundary=\"b1\"\r\n\r\n--b1\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n" + body +
		"\r\n--b1\r\nContent-Type: application/pdf; name=\"" + attachment + "\"\r\nContent-Disposition: attachment; filename=\"" + attachment +
		"\"\r\nContent-Transfer-Encoding: base64\r\n\r\nJVBERi0xLjQK\r\n--b1--\r\n"
}
