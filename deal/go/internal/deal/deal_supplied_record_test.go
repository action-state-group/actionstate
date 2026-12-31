package deal

import (
	"bytes"
	"context"
	"net/mail"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// Records sealed with a supplied key stay readable, and the released program
// makes no new ones. These build one for tests of how it is read.

// dmarcSupplied marks DMARC as not captured: a hand-supplied key comes with
// no DMARC record (DMARC is looked up for the From domain).
var dmarcSupplied = &dmarcCapture{Source: "not_captured", Records: []dkimKeyRecord{}}

// parseKeyRecord reads a key record file: the TXT value, or a zone-file line
// `selector._domainkey.example.com. IN TXT "v=DKIM1; ..."`. A bare value takes
// its name from the email's first signature.
func parseKeyRecord(b []byte, raw []byte) ([]dkimKeyRecord, error) {
	name, text := zoneTXT(b)
	if !strings.Contains(text, "p=") {
		return nil, cli.InputError("--key-record must hold a DKIM key record (v=DKIM1; k=...; p=...)")
	}
	if name == "" {
		msg, err := mail.ReadMessage(bytes.NewReader(raw))
		if err != nil {
			return nil, cli.InputError("the email is not a raw RFC 822 message")
		}
		sig := msg.Header.Get("DKIM-Signature")
		d, s := dkimTag(sig, "d"), dkimTag(sig, "s")
		if d == "" || s == "" {
			return nil, cli.InputError("the email has no DKIM-Signature to name the key record by; give the record's name in zone-file form")
		}
		name = s + "._domainkey." + d
	}
	return []dkimKeyRecord{{Name: strings.ToLower(strings.TrimSuffix(name, ".")), TXT: []string{text}}}, nil
}

// parseDMARCRecord reads a DMARC record file: the TXT value, or a zone-file
// line `_dmarc.example.com. IN TXT "v=DMARC1; p=reject"`. A bare value is
// named for the From domain.
func parseDMARCRecord(b []byte, from string) ([]dkimKeyRecord, error) {
	name, text := zoneTXT(b)
	if dmarcTags(text)["v"] != "DMARC1" {
		return nil, cli.InputError("--dmarc-record must hold a DMARC record (v=DMARC1; p=...)")
	}
	if name == "" {
		if from == "" {
			return nil, cli.InputError("the email has no From domain to name the DMARC record by")
		}
		name = "_dmarc." + from
	}
	return []dkimKeyRecord{{Name: name, TXT: []string{text}}}, nil
}

// zoneTXT splits a TXT value, or a zone-file TXT line, into its name (if
// given) and its joined value.
func zoneTXT(b []byte) (name, text string) {
	text = strings.TrimSpace(string(b))
	if i := strings.Index(strings.ToUpper(text), " TXT "); i > 0 && !strings.HasPrefix(text, "v=") {
		name = strings.ToLower(strings.TrimSuffix(strings.Fields(text[:i])[0], "."))
		text = strings.TrimSpace(text[i+5:])
	}
	if strings.HasPrefix(text, `"`) {
		var parts []string
		for _, m := range quotedPart.FindAllStringSubmatch(text, -1) {
			parts = append(parts, m[1])
		}
		text = strings.Join(parts, "")
	}
	return name, text
}

func captureSupplied(raw []byte, keys []dkimKeyRecord) (*merchantEmail, error) {
	e := &merchantEmail{Raw: raw, KeySource: "supplied", Keys: keys, DMARC: dmarcSupplied}
	verdict, err := verifyDKIM(raw, sealedLookup(keys), e.DMARC)
	if err != nil {
		return nil, err
	}
	verdict.suppliedKey = true
	e.DKIM, e.Parsed = verdict, parseMerchantEmail(raw)
	return e, nil
}

// attachSupplied is attachEmail for a record with a supplied key, and a
// supplied DMARC record when dmarcPath is not empty.
func attachSupplied(ev *dealEvidence, emailPath, keyPath, dmarcPath string) error {
	raw, err := cli.ReadInput(emailPath)
	if err != nil {
		return err
	}
	b, err := cli.ReadInput(keyPath)
	if err != nil {
		return err
	}
	keys, err := parseKeyRecord(b, raw)
	if err != nil {
		return err
	}
	m, err := captureSupplied(raw, keys)
	if err != nil {
		return err
	}
	if dmarcPath != "" {
		if b, err = cli.ReadInput(dmarcPath); err != nil {
			return err
		}
		rec, err := parseDMARCRecord(b, m.DKIM.FromDomain)
		if err != nil {
			return err
		}
		m.DMARC = &dmarcCapture{Source: "supplied", Records: rec}
		if m.DKIM, err = m.recheck(raw); err != nil {
			return err
		}
	}
	ev.Email, ev.Verified = m, m.DKIM.confirmed()
	return nil
}

// noteWithSuppliedKey has the next `deal note` commands of this test read
// their mail with these records, as an earlier release did.
func noteWithSuppliedKey(t *testing.T, keyPath, dmarcPath string) {
	t.Helper()
	read := func(ev *dealEvidence, emailPath string) error {
		return attachSupplied(ev, emailPath, keyPath, dmarcPath)
	}
	testContexts.Store(testName(t), context.WithValue(testContext(t), noteReaderKey{}, read))
	t.Cleanup(func() { testContexts.Delete(testName(t)) })
}
