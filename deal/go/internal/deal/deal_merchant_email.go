package deal

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"io"
	"maps"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/emersion/go-msgauth/dkim"
	"github.com/spf13/cobra"
	"golang.org/x/net/publicsuffix"
)

// A merchant's own confirmation email is the one piece of deal evidence that
// does not reduce to "the agent says so": the sending mail server signs it
// with a DKIM key published in the signing domain's DNS (the merchant's, or
// its mail provider's), and that signature survives
// being relayed by an agent nobody trusts. Two attestations, never one:
//
//   - our seal says what OUR side saw: these exact bytes, no later than
//     this time;
//   - the DKIM signature says what the SIGNING DOMAIN signed (the
//     merchant's, or its mail provider's). Only this one is independent of
//     the agent and of this device.
//
// DKIM keys rotate and are revoked, so a signature that verifies today may be
// uncheckable next month. The key record is therefore captured from DNS when
// the email is sealed and sealed with it, and the step is checkpointed at once;
// the checkpoint reaches the witness, when one is configured, at the next
// cadence tick (`deal tick`). Verification afterwards
// runs offline against the sealed key record, never against live DNS.
//
// DKIM verification is github.com/emersion/go-msgauth/dkim (MIT). Nothing here
// implements cryptography.

// maxEmail bounds a sealed message. Confirmation emails are well under this.
const maxEmail = 10 << 20

// merchantEmail is a sealed merchant email as the local store keeps it. Raw is the
// RFC 822 message exactly as received, headers intact; it never leaves the
// device and is never in a record or a report.
type merchantEmail struct {
	Raw  []byte          `json:"raw"`
	Keys []dkimKeyRecord `json:"keys"`
	// KeySource is "dns" when the key records were fetched from DNS at seal
	// time, or "supplied" when the caller handed them over (a test, or a
	// machine with no resolver); a supplied key is not evidence of what the
	// merchant published.
	KeySource string `json:"key_source"`
	// Resolver is how a "dns" capture read its key and DMARC records:
	// "system" (this device's resolver) or "doh" (DNS-over-HTTPS through
	// ResolverEndpoint). DNSSEC is "resolver_validated" when the resolver vouched for
	// every answer (the AD bit), else "not_validated"; the system resolver
	// never vouches. All three are empty on a capture made before they were
	// kept, and on a supplied key.
	Resolver         string `json:"resolver,omitempty"`
	ResolverEndpoint string `json:"resolver_endpoint,omitempty"`
	DNSSEC           string `json:"dnssec,omitempty"`
	// keyCheck says, for the call that captured it only, why an absent key
	// stands unchecked over DoH.
	keyCheck string
	// keyCheckCode is keyCheck's stable code (keyAbsentUnchecked).
	keyCheckCode string
	// DMARC holds the sender domain's DMARC records as they stood at seal
	// time (_dmarc.<From domain>, then its organizational domain), with the
	// same source rule as the keys. Nil when they were not captured.
	DMARC  *dmarcCapture        `json:"dmarc,omitempty"`
	DKIM   merchantEmailVerdict `json:"dkim"`
	Parsed merchantEmailParsed  `json:"parsed"`
}

type dmarcCapture struct {
	Source  string          `json:"source"`
	Records []dkimKeyRecord `json:"records"`
}

// dkimKeyRecord is one DNS TXT key record (selector._domainkey.domain) as it
// stood when the email was sealed. A name that had no record is kept with no
// TXT, so a later check fails the same way.
type dkimKeyRecord struct {
	Name string   `json:"name"`
	TXT  []string `json:"txt"`
}

// merchantEmailVerdict is the DKIM result in plain terms. Result is "pass" when
// at least one signature verified, "fail" when signatures were present and
// none verified, "none" when the message carried no signature. Merchant is
// true only when a passing signature is DMARC-aligned with the From domain
// (the same organizational domain, or the exact domain under adkim=s): a
// passing signature from a mailing service alone shows the service relayed
// it, not that the merchant sent it. Policy is the sender domain's published
// DMARC policy (reject, quarantine, none), "absent" when it publishes none,
// or "not_captured". It is shown with every result that is not confirmed and
// never changes what is sealed: a message that fails is still evidence the
// user received it.
type merchantEmailVerdict struct {
	Result     string          `json:"result"`
	Merchant   bool            `json:"merchant"`
	FromDomain string          `json:"from_domain,omitempty"`
	Policy     string          `json:"dmarc_policy"`
	Signatures []dealSignature `json:"signatures"`
}

type dealSignature struct {
	Domain string   `json:"domain"`
	Result string   `json:"result"`
	Reason string   `json:"reason,omitempty"`
	Signed []string `json:"signed_headers,omitempty"`
}

// merchantEmailParsed is read from the email by merchant-agnostic heuristics. It
// is a best effort, always labelled "parsed", and never the attestation:
// the DKIM signature covers the bytes, not this reading of them.
type merchantEmailParsed struct {
	OrderID string `json:"order_id,omitempty"`
	// OrderIDLabel is the word the id was found under: "order", or one of
	// booking, confirmation, reservation, receipt, pnr, record locator.
	// Only an "order" id can ever be shared (see shareableOrderID).
	OrderIDLabel string `json:"order_id_label,omitempty"`
	// Tracking is a shipment tracking number, found under the word
	// "tracking", as written ("9400 1000 0000 0000 0000 00").
	Tracking   string `json:"tracking,omitempty"`
	TotalMinor *int64 `json:"total_minor,omitempty"`
	Currency   string `json:"currency,omitempty"`
	CancelBy   string `json:"cancel_by,omitempty"` // YYYY-MM-DD
	// ChargeAfterCancelBy is set when the email says no charge comes before
	// the cancel-by date (a trial, or "cancel by ... to avoid being charged").
	// Only then is a charge dated before it a mismatch.
	ChargeAfterCancelBy bool   `json:"charge_after_cancel_by,omitempty"`
	SentAt              string `json:"sent_at,omitempty"` // the Date header, UTC
	// Kind is what the email is about, read from its subject and text:
	// "cancellation" (the merchant says something was cancelled),
	// "confirmation" (an order, booking or subscription confirmed), or "".
	Kind string `json:"kind,omitempty"`
	// Recurring is a recurring price the email states ("$24/month"),
	// with its period: week, month or year.
	RecurringMinor *int64              `json:"recurring_minor,omitempty"`
	RecurringCur   string              `json:"recurring_currency,omitempty"`
	Period         string              `json:"period,omitempty"`
	Subject        string              `json:"subject,omitempty"`
	Items          []merchantEmailItem `json:"items,omitempty"`
	// itemsUnclear is set when Items cannot be added up (see emailItems).
	itemsUnclear bool
}

type merchantEmailItem struct {
	Text     string `json:"text"`
	Quantity int64  `json:"quantity,omitempty"`
}

func emailDigest(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// keyRecordsDigest is the SHA-256 of the JCS form of the sealed key records:
// what a reader compares against to know which keys the verdict used.
func keyRecordsDigest(keys []dkimKeyRecord) (string, error) {
	list := make([]interface{}, len(keys))
	for i, k := range keys {
		txt := make([]interface{}, len(k.TXT))
		for j, t := range k.TXT {
			txt[j] = t
		}
		list[i] = map[string]interface{}{"name": k.Name, "txt": txt}
	}
	return canonical.JSONDigest(list)
}

// dkimLookup resolves key records at seal time, with a deadline.
var dkimLookup = func(name string) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return net.DefaultResolver.LookupTXT(ctx, name)
}

// captureEmail verifies raw against DNS as it stands now (or against supplied
// key records) and records every key record it read, so the same verdict can
// be reached later with no network. The records are read through the first
// resolver that can be reached (keyResolvers): one that cannot is never
// mistaken for a domain that publishes no record. A system resolver that
// finds no DKIM key may be a proxy answering NXDOMAIN for what it will not
// resolve, so that capture is checked over DoH, whose answer is sealed when
// an endpoint is reached; the system's stands only when none is.
func captureEmail(raw []byte, supplied []dkimKeyRecord) (*merchantEmail, error) {
	if len(raw) == 0 || len(raw) > maxEmail {
		return nil, cli.InputError("the email must be a raw RFC 822 message (.eml) of at most 10 MB")
	}
	if _, err := mail.ReadMessage(bytes.NewReader(raw)); err != nil {
		// The parser's own message can quote a header line (an address):
		// it stays in the chain, never in the shown reason.
		return nil, errors.Join(cli.InputError("the email is not a raw RFC 822 message with its headers intact (a header line is malformed, or the header block does not end with a blank line)"), err)
	}
	if supplied != nil {
		e := &merchantEmail{Raw: raw, KeySource: "supplied", Keys: supplied, DMARC: dmarcSupplied}
		verdict, err := verifyDKIM(raw, sealedLookup(supplied), e.DMARC)
		if err != nil {
			return nil, err
		}
		e.DKIM, e.Parsed = verdict, parseMerchantEmail(raw)
		return e, nil
	}
	resolvers, why := keyResolvers(fromDomain(raw))
	var keyAbsent *merchantEmail
	dohFailed := false
	for _, r := range resolvers {
		e, absent, err := captureWith(raw, r)
		var unreachable *keysUnreachableError
		switch {
		case errors.As(err, &unreachable):
			why = errors.Join(why, unreachable.err)
			dohFailed = dohFailed || r.via == resolverDoH
		case err != nil:
			return nil, err
		case absent && r.proxied:
			why = errors.Join(why, errors.New("the proxied system resolver found no DKIM key record, which proves nothing"))
		case absent && r.via == resolverSystem:
			keyAbsent = e
		default:
			return e, nil
		}
	}
	if keyAbsent != nil {
		keyAbsent.keyCheckCode = keyAbsentUnchecked
		keyAbsent.keyCheck = "the system resolver found no DKIM key record, and DNS-over-HTTPS could not be reached to check it: " +
			strings.ReplaceAll(why.Error(), "\n", "; ")
		return keyAbsent, nil
	}
	return nil, &keysUnreachableError{raw: raw, err: why, code: unreachableCode(why, dohFailed)}
}

// captureWith reads every key and DMARC record of one capture through r, and
// says whether any DKIM key record was absent.
func captureWith(raw []byte, r keyResolver) (*merchantEmail, bool, error) {
	e := &merchantEmail{Raw: raw, KeySource: "dns", Resolver: r.via, ResolverEndpoint: r.endpoint, DNSSEC: dnssecValid}
	var fetchErr error
	absent := false
	fetch := func(name, what string) ([]string, error) {
		if fetchErr != nil {
			// This resolver already failed once: the capture moves on
			// without waiting out another timeout.
			return nil, fetchErr
		}
		txt, validated, err := r.lookup(name)
		var dnsErr *net.DNSError
		if err != nil && !(errors.As(err, &dnsErr) && dnsErr.IsNotFound) {
			// Not sealed: a record we could not read is not a record that is
			// absent. The next resolver is tried, and the capture is
			// deferred when none answers (keysUnreachableError).
			fetchErr = errors.Join(fetchErr, errors.New("could not read the "+what+" "+name+" through "+r.String()+" ("+err.Error()+")"))
			return nil, err
		}
		if !validated {
			e.DNSSEC = dnssecNotValid
		}
		return txt, nil
	}
	// The DKIM library verifies the signatures in parallel, so lookup is
	// called from several goroutines at once: mu guards e.Keys and, through
	// fetch, fetchErr and e.DNSSEC. The DMARC fetches below run before
	// verification starts.
	var mu sync.Mutex
	lookup := func(name string) ([]string, error) {
		mu.Lock()
		defer mu.Unlock()
		name = strings.ToLower(strings.TrimSuffix(name, "."))
		for _, k := range e.Keys {
			if k.Name == name {
				return k.TXT, nil
			}
		}
		txt, err := fetch(name, "DKIM key record")
		if err != nil {
			return nil, err
		}
		absent = absent || len(txt) == 0
		e.Keys = append(e.Keys, dkimKeyRecord{Name: name, TXT: txt})
		return txt, nil
	}
	if from := fromDomain(raw); from != "" {
		e.DMARC = &dmarcCapture{Source: "dns", Records: []dkimKeyRecord{}}
		for _, name := range dmarcNames(from) {
			txt, err := fetch(name, "DMARC record")
			if err != nil {
				break
			}
			e.DMARC.Records = append(e.DMARC.Records, dkimKeyRecord{Name: name, TXT: txt})
		}
	}
	verdict, err := verifyDKIM(raw, lookup, e.DMARC)
	if err != nil {
		return nil, false, err
	}
	// The lookups finish in whatever order the parallel verification runs
	// them: sorted, the same email seals the same key records, and the same
	// key_records_digest, every time.
	slices.SortFunc(e.Keys, func(a, b dkimKeyRecord) int { return strings.Compare(a.Name, b.Name) })
	if fetchErr != nil {
		return nil, false, &keysUnreachableError{raw: raw, err: fetchErr}
	}
	if r.via == resolverSystem {
		e.DNSSEC = dnssecNotValid
	}
	e.DKIM = verdict
	e.Parsed = parseMerchantEmail(raw)
	return e, absent, nil
}

// keysUnreachableError is a capture that could not read a key or DMARC
// record because DNS could not be reached (not because the record is absent).
// Nothing is sealed from it: `deal note` defers the capture to the next
// cadence tick (deferEmail), which reads the records again.
type keysUnreachableError struct {
	raw  []byte
	err  error
	code string // one of the reason codes below, set by captureEmail
}

// The closed set of reason codes next to a deferred email's raw reason, and
// next to key_check. They are an output contract for agents and Muse pages
// (deal-skill README, "Merchant email"): add codes, never rename one. The raw
// reason stays the diagnostic.
const (
	reasonDoHOff          = "doh_off"          // CAPSULECTL_DOH=off, so DoH could not rescue the capture
	reasonDoHInvalid      = "doh_invalid"      // CAPSULECTL_DOH is malformed, so DoH could not rescue the capture
	reasonResolverProxied = "resolver_proxied" // the system resolver hands out placeholder addresses, and DoH did not answer
	reasonDoHUnreachable  = "doh_unreachable"  // the system resolver and every DoH endpoint failed
	reasonDNSUnreachable  = "dns_unreachable"  // no resolver could be reached, none of the causes above
	keyAbsentUnchecked    = "key_absent_unchecked"
)

// unreachableCode names the one cause that best tells an agent what to do,
// in the order the codes are listed.
func unreachableCode(why error, dohFailed bool) string {
	switch {
	case errors.Is(why, errDoHOff):
		return reasonDoHOff
	case errors.Is(why, errDoHInvalid):
		return reasonDoHInvalid
	case errors.Is(why, errResolverProxied):
		return reasonResolverProxied
	case dohFailed:
		return reasonDoHUnreachable
	}
	return reasonDNSUnreachable
}

// reasonCode is the stable code for Error(); a capture that did not set one
// is plain DNS trouble.
func (e *keysUnreachableError) reasonCode() string {
	if e.code == "" {
		return reasonDNSUnreachable
	}
	return e.code
}

func (e *keysUnreachableError) Error() string { return strings.ReplaceAll(e.err.Error(), "\n", "; ") }
func (e *keysUnreachableError) Unwrap() error { return e.err }

// sealedLookup answers key queries from sealed records only. A name that was
// not sealed has no key: verification never falls back to the network.
func sealedLookup(keys []dkimKeyRecord) func(string) ([]string, error) {
	return func(name string) ([]string, error) {
		name = strings.ToLower(strings.TrimSuffix(name, "."))
		for _, k := range keys {
			if k.Name == name {
				return k.TXT, nil
			}
		}
		return nil, nil
	}
}

// verifyDKIM runs a standard DKIM verification with the key lookup injected.
func verifyDKIM(raw []byte, lookup func(string) ([]string, error), dmarc *dmarcCapture) (merchantEmailVerdict, error) {
	v := merchantEmailVerdict{Result: "none", Signatures: []dealSignature{}, FromDomain: fromDomain(raw)}
	pol := dmarcPolicyOf(v.FromDomain, dmarc)
	v.Policy = pol.policy
	verifs, err := dkim.VerifyWithOptions(bytes.NewReader(raw), &dkim.VerifyOptions{LookupTXT: lookup, MaxVerifications: 8})
	if err != nil && !errors.Is(err, dkim.ErrTooManySignatures) {
		return v, errors.Join(cli.InputError("could not read the email's DKIM-Signature headers: one is malformed"), err)
	}
	for _, x := range verifs {
		s := dealSignature{Domain: strings.ToLower(x.Domain), Result: "pass", Signed: x.HeaderKeys}
		if x.Err != nil {
			s.Result, s.Reason = "fail", strings.TrimPrefix(x.Err.Error(), "dkim: ")
		}
		v.Signatures = append(v.Signatures, s)
	}
	if len(v.Signatures) > 0 {
		v.Result = "fail"
	}
	for _, s := range v.Signatures {
		if s.Result != "pass" {
			continue
		}
		v.Result = "pass"
		if dmarcAligned(v.FromDomain, s.Domain, pol.strict) {
			v.Merchant = true
		}
	}
	return v, nil
}

// fromDomain is the domain of the message's From address, lowercased.
func fromDomain(raw []byte) string {
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		return ""
	}
	from, err := mail.ParseAddress(msg.Header.Get("From"))
	if err != nil {
		return ""
	}
	at := strings.LastIndex(from.Address, "@")
	if at < 0 {
		return ""
	}
	return strings.ToLower(strings.TrimSuffix(from.Address[at+1:], "."))
}

// orgDomain is a domain's organizational domain (RFC 7489 section 3.2): its
// registrable part under the public suffix list.
func orgDomain(d string) string {
	if org, err := publicsuffix.EffectiveTLDPlusOne(d); err == nil {
		return org
	}
	return d
}

// dmarcNames are the names DMARC policy discovery reads: the From domain's
// own record, then its organizational domain's.
func dmarcNames(from string) []string {
	names := []string{"_dmarc." + from}
	if org := orgDomain(from); org != from {
		names = append(names, "_dmarc."+org)
	}
	return names
}

// dmarcAligned is DKIM identifier alignment: the same organizational domain
// (relaxed, the default) or the exact domain (adkim=s).
func dmarcAligned(from, signer string, strict bool) bool {
	if from == "" || signer == "" {
		return false
	}
	if strict {
		return from == signer
	}
	return orgDomain(from) == orgDomain(signer)
}

type dmarcPolicy struct {
	policy string
	strict bool
}

// dmarcSupplied marks DMARC as not captured: a hand-supplied key comes with
// no DMARC record (DMARC is looked up for the From domain).
var dmarcSupplied = &dmarcCapture{Source: "not_captured", Records: []dkimKeyRecord{}}

// dmarcPolicyOf reads the published policy from the sealed DMARC records:
// the From domain's own record, else the organizational domain's (whose sp=
// applies to a subdomain).
func dmarcPolicyOf(from string, c *dmarcCapture) dmarcPolicy {
	if c == nil || c.Source == "not_captured" || from == "" {
		return dmarcPolicy{policy: "not_captured"}
	}
	for i, name := range dmarcNames(from) {
		for _, r := range c.Records {
			if r.Name != name {
				continue
			}
			for _, txt := range r.TXT {
				tags := dmarcTags(txt)
				if tags["v"] != "DMARC1" {
					continue
				}
				p := strings.ToLower(tags["p"])
				if sp := strings.ToLower(tags["sp"]); i > 0 && sp != "" {
					p = sp
				}
				if p != "reject" && p != "quarantine" && p != "none" {
					p = "none"
				}
				return dmarcPolicy{policy: p, strict: strings.EqualFold(tags["adkim"], "s")}
			}
		}
	}
	return dmarcPolicy{policy: "absent"}
}

func dmarcTags(txt string) map[string]string {
	tags := map[string]string{}
	for _, part := range strings.Split(txt, ";") {
		if k, v, ok := strings.Cut(part, "="); ok {
			tags[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
		}
	}
	return tags
}

// dmarcDigest is the SHA-256 of the JCS array of the sealed DMARC records.
func (c *dmarcCapture) digest() (string, error) {
	if c == nil || c.Source == "not_captured" {
		return "", nil
	}
	return keyRecordsDigest(c.Records)
}

// recheck re-verifies a sealed email, or another copy of it, offline against
// the sealed key records.
func (e *merchantEmail) recheck(raw []byte) (merchantEmailVerdict, error) {
	return verifyDKIM(raw, sealedLookup(e.Keys), e.DMARC)
}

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

var quotedPart = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"`)

func dkimTag(sig, tag string) string {
	for _, p := range strings.Split(sig, ";") {
		k, v, ok := strings.Cut(p, "=")
		if ok && strings.TrimSpace(k) == tag {
			return strings.Join(strings.Fields(v), "")
		}
	}
	return ""
}

// --- parsing: merchant-agnostic heuristics, labelled "parsed" everywhere ---

// emailTextPart is one text part of a message, decoded, markup stripped from HTML.
type emailTextPart struct {
	html     bool
	attached bool
	text     string
}

// emailTextParts returns a message's text/plain and text/html parts in order.
func emailTextParts(raw []byte) (*mail.Message, []emailTextPart) {
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		return nil, nil
	}
	var parts []emailTextPart
	var walk func(header map[string][]string, body io.Reader, depth int, attached bool)
	walk = func(header map[string][]string, body io.Reader, depth int, attached bool) {
		get := func(k string) string {
			if v := header[k]; len(v) > 0 {
				return v[0]
			}
			return ""
		}
		// A part sent as an attachment, or inside one, or carrying a file name
		// (not the message itself), is a file and not the body.
		disposition, file, _ := mime.ParseMediaType(get("Content-Disposition"))
		ctype, params, err := mime.ParseMediaType(get("Content-Type"))
		if disposition == "attachment" || depth > 0 && cmp.Or(file["filename"], params["name"]) != "" {
			attached = true
		}
		if err != nil {
			ctype = "text/plain"
		}
		if strings.HasPrefix(ctype, "multipart/") && depth < 8 {
			mr := multipart.NewReader(body, params["boundary"])
			for n := 0; ; n++ {
				part, err := mr.NextRawPart()
				if err != nil {
					return
				}
				// A digest's parts are other messages, and a related set's
				// parts besides its root are what the root draws on.
				root := n == 0
				if start := params["start"]; start != "" {
					root = part.Header.Get("Content-Id") == start
				}
				other := ctype == "multipart/digest" || ctype == "multipart/related" && !root
				walk(part.Header, part, depth+1, attached || other)
			}
		}
		if !strings.HasPrefix(ctype, "text/") {
			return
		}
		b := partBytes(get("Content-Transfer-Encoding"), body)
		switch ctype {
		case "text/plain":
			parts = append(parts, emailTextPart{attached: attached, text: string(b)})
		case "text/html":
			parts = append(parts, emailTextPart{html: true, attached: attached, text: stripHTML(string(b))})
		}
	}
	walk(msg.Header, msg.Body, 0, false)
	return msg, parts
}

// joinParts joins the parts of one kind, text/html or text/plain.
func joinParts(parts []emailTextPart, html bool) string {
	var texts []string
	for _, p := range parts {
		if p.html == html {
			texts = append(texts, p.text)
		}
	}
	return strings.Join(texts, "\n")
}

// emailText returns the readable text of a message: its text/plain parts, or
// its text/html parts with the markup stripped when there is no plain part.
// It is every such part, attached ones too: what the privacy checks search.
func emailText(raw []byte) (*mail.Message, string) {
	msg, parts := emailTextParts(raw)
	html := !slices.ContainsFunc(parts, func(p emailTextPart) bool { return !p.html })
	return msg, joinParts(parts, html)
}

// bodyText is emailText without the files the message carries: what the order
// number, the total and the dates are read from. A file never supplies them.
func bodyText(raw []byte) (*mail.Message, string) {
	msg, parts := emailTextParts(raw)
	parts = slices.DeleteFunc(parts, func(p emailTextPart) bool { return p.attached })
	html := !slices.ContainsFunc(parts, func(p emailTextPart) bool { return !p.html })
	return msg, joinParts(parts, html)
}

// decodedSubject is the message's subject with its encoded words decoded.
func decodedSubject(msg *mail.Message) string {
	subject, err := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	if err != nil {
		subject = msg.Header.Get("Subject")
	}
	return strings.TrimSpace(subject)
}

// orderNumber is the first order number the texts name, and the word it
// stands under, or "".
func orderNumber(texts ...string) (id, label string) {
	for _, src := range texts {
		for _, m := range orderIDLine.FindAllStringSubmatch(src, -1) {
			upper := strings.ToUpper(m[2])
			if !orderIDBad[upper] && strings.ContainsAny(upper, "0123456789") && !startsATime(m[2]) {
				return m[2], strings.ToLower(m[1])
			}
		}
	}
	return "", ""
}

// trackingNumber is the first tracking number the texts name, or "".
func trackingNumber(texts ...string) string {
	for _, src := range texts {
		for _, m := range trackingLine.FindAllStringSubmatch(src, -1) {
			if len(nonDigit.ReplaceAllString(m[1], "")) >= 8 {
				return m[1]
			}
		}
	}
	return ""
}

// everyPartNumbers are the order and tracking numbers read with the attached
// files counted in: a shared copy withholds these too, whatever the body says.
func everyPartNumbers(raw []byte) []string {
	msg, text := emailText(raw)
	if msg == nil {
		return nil
	}
	subject := decodedSubject(msg)
	id, _ := orderNumber(subject, text)
	return []string{id, trackingNumber(subject, text)}
}

// maxItemLines is how many lines of each item form are read from one part.
const maxItemLines = 20

// emailItems are the item lines of the body, the parts not attached to the
// message. Each of them, plain or HTML, is read on its own, and those with the
// same lines count once. An attached part supplies no items. unclear is set,
// and the quantities are not to be added up, when two parts with items list
// different lines (an attached one too), when only an attached part has any,
// or when a part lists a line twice or more lines than are read.
func emailItems(parts []emailTextPart) (items []merchantEmailItem, unclear bool) {
	var first map[string]bool
	// The body parts first: an attached one is only compared with them.
	for _, attached := range []bool{false, true} {
		for _, part := range parts {
			if part.attached != attached {
				continue
			}
			found, mixed := itemsIn(part.text)
			unclear = unclear || mixed
			if len(found) == 0 {
				continue
			}
			lines := map[string]bool{}
			for _, it := range found {
				line := fmt.Sprintf("%d %s", it.Quantity, strings.Join(strings.Fields(it.Text), " "))
				unclear = unclear || lines[line]
				lines[line] = true
			}
			switch {
			case attached:
				unclear = unclear || !maps.Equal(first, lines)
			case first == nil:
				items, first = found, lines
			case !maps.Equal(first, lines):
				unclear = true
			}
		}
	}
	return items, unclear
}

// itemsIn reads the item lines of one text. A line that reads both ways
// ("2 x Widget qty 2") is one item. unclear is set when its two quantities
// differ, and both are listed, or when the text has more lines of a form than
// are read.
func itemsIn(text string) (items []merchantEmailItem, unclear bool) {
	read := func(form *regexp.Regexp) [][]int {
		found := form.FindAllStringSubmatchIndex(text, maxItemLines+1)
		if len(found) > maxItemLines {
			unclear = true
			return found[:maxItemLines]
		}
		return found
	}
	withQty := read(itemQty)
	for _, m := range withQty {
		q, _ := strconv.ParseInt(text[m[4]:m[5]], 10, 64)
		items = append(items, merchantEmailItem{Text: strings.TrimSpace(text[m[2]:m[3]]), Quantity: q})
	}
	for _, m := range read(itemTimes) {
		q, _ := strconv.ParseInt(text[m[2]:m[3]], 10, 64)
		name := strings.TrimSpace(text[m[4]:m[5]])
		i := slices.IndexFunc(withQty, func(w []int) bool { return m[2] >= w[2] && m[2] < w[1] })
		unclear = unclear || i >= 0 && items[i].Quantity != q
		if i >= 0 && items[i].Quantity == q {
			// The same line: keep it once, named without either quantity.
			if t := itemTimes.FindStringSubmatch(items[i].Text); t != nil {
				items[i].Text = strings.TrimSpace(t[2])
			}
			continue
		}
		items = append(items, merchantEmailItem{Text: name, Quantity: q})
	}
	// The two forms together: more lines than are read of either is not added up.
	return items, unclear || len(items) > maxItemLines
}

// partBytes is a part's body with its transfer encoding undone, as far as it
// decodes.
func partBytes(encoding string, body io.Reader) []byte {
	var r io.Reader = io.LimitReader(body, maxEmail)
	switch strings.ToLower(strings.TrimSpace(encoding)) {
	case "quoted-printable":
		r = quotedprintable.NewReader(r)
	case "base64":
		r = base64.NewDecoder(base64.StdEncoding, newlineStripper{r})
	}
	b, _ := io.ReadAll(r)
	return b
}

// maxShareDepth bounds the nesting emailShareTexts follows; what lies deeper
// is returned as it is written.
const maxShareDepth = 32

// emailShareTexts is every text a message holds, for the share check only,
// where reading too little discloses: what emailText returns, then every
// text/* part on its own (plain and HTML side by side, HTML stripped,
// attachments included), and each forwarded message's parts and its headers
// that carry names, addresses and the subject. Those headers are returned
// too, for the names in them. The order id, total and charge date are not read
// through this: bodyText reads them.
func emailShareTexts(raw []byte) (texts []string, forwarded []mail.Header) {
	msg, body := emailText(raw)
	if msg == nil {
		return nil, nil
	}
	texts = []string{body}
	// emailText has consumed msg.Body.
	if msg, err := mail.ReadMessage(bytes.NewReader(raw)); err == nil {
		var walk func(header map[string][]string, body io.Reader, untyped string, depth int)
		walk = func(header map[string][]string, body io.Reader, untyped string, depth int) {
			get := mail.Header(header).Get
			ctype, params, err := mime.ParseMediaType(cmp.Or(get("Content-Type"), untyped))
			if err != nil {
				ctype = "text/plain"
			}
			if t := typeByName(get("Content-Disposition"), params["name"]); t != "" && strings.HasPrefix(ctype, "application/") {
				ctype = t
			}
			multi := strings.HasPrefix(ctype, "multipart/")
			message := ctype == "message/rfc822" || ctype == "message/global"
			switch {
			case multi && depth < maxShareDepth:
				child := "text/plain"
				if ctype == "multipart/digest" {
					child = "message/rfc822"
				}
				whole, _ := io.ReadAll(io.LimitReader(body, maxEmail))
				mr := multipart.NewReader(bytes.NewReader(whole), params["boundary"])
				for n := 0; ; n++ {
					part, err := mr.NextRawPart()
					// No part at all (a boundary no line matches) is wrapped EOF
					// too, and is read as written.
					if errors.Is(err, io.EOF) && (n > 0 || len(whole) == 0) {
						return
					}
					if err != nil {
						// What cannot be split is read as it is written.
						texts = append(texts, string(whole))
						return
					}
					walk(part.Header, part, child, depth+1)
				}
			case multi || message || strings.HasPrefix(ctype, "text/"):
				b := partBytes(get("Content-Transfer-Encoding"), body)
				if message && depth < maxShareDepth {
					if inner, err := mail.ReadMessage(bytes.NewReader(b)); err == nil {
						forwarded = append(forwarded, inner.Header)
						texts = append(texts, headerTexts(inner.Header)...)
						walk(inner.Header, inner.Body, "text/plain", depth+1)
						return
					}
				}
				text := decodeUTF16(b, params["charset"])
				switch ctype {
				case "text/html", "text/x-amp-html":
					text = stripHTML(text)
				case "text/calendar":
					// A calendar's compact date-times are dates, not secrets.
					text = compactDateTime.ReplaceAllString(calendarDate.ReplaceAllString(text, "$1 "), " ")
				}
				// An e-invoice writes its dates as eight digits, marked as dates.
				text = xmlDate.ReplaceAllString(text, "$1$2")
				texts = append(texts, text)
			}
		}
		walk(msg.Header, msg.Body, "text/plain", 0)
	}
	return texts, forwarded
}

var (
	compactDateTime = regexp.MustCompile(`\b(19|20)\d{6}T\d{6}Z?\b`)
	// The value of a date property of a calendar.
	calendarDate = regexp.MustCompile(`(?im)((?:^(?:DTSTART|DTEND|DTSTAMP|DUE|CREATED|LAST-MODIFIED|RECURRENCE-ID|EXDATE|RDATE)(?:;[^:\r\n]*)?:|\bUNTIL=))(?:19|20)\d\d(?:0[1-9]|1[0-2])(?:0[1-9]|[12]\d|3[01])(?:,(?:19|20)\d{6})*\b`)
	// A UN/CEFACT date element (format 102 is YYYYMMDD).
	xmlDate = regexp.MustCompile(`(?i)(<[^<>]*\bformat="102"[^<>]*>\s*)(?:19|20)\d\d(?:0[1-9]|1[0-2])(?:0[1-9]|[12]\d|3[01])(\s*<)`)
)

// typeByName is the type a text file's name says it holds, whatever type it is
// sent as; "" for any other name.
func typeByName(disposition, name string) string {
	if _, params, err := mime.ParseMediaType(disposition); err == nil {
		name = cmp.Or(params["filename"], name)
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".txt", ".csv", ".tsv", ".md", ".json", ".xml":
		return "text/plain"
	case ".ics":
		return "text/calendar"
	case ".htm", ".html":
		return "text/html"
	case ".eml":
		return "message/rfc822"
	}
	return ""
}

// decodeUTF16 reads text that is UTF-16 by its byte order mark or its charset;
// any other is returned as it is.
func decodeUTF16(b []byte, charset string) string {
	var order binary.ByteOrder
	switch charset = strings.ToLower(charset); {
	case len(b) >= 2 && b[0] == 0xff && b[1] == 0xfe:
		order, b = binary.LittleEndian, b[2:]
	case len(b) >= 2 && b[0] == 0xfe && b[1] == 0xff:
		order, b = binary.BigEndian, b[2:]
	case charset == "utf-16le":
		order = binary.LittleEndian
	case charset == "utf-16be" || charset == "utf-16":
		order = binary.BigEndian
	default:
		return string(b)
	}
	units := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		units = append(units, order.Uint16(b[i:]))
	}
	return string(utf16.Decode(units))
}

// numbersNamedOnlyBeyond are the order and tracking numbers the later texts
// name and the first does not: an email's own numbers, where the part its
// order is read from does not hold them.
func numbersNamedOnlyBeyond(texts []string) []string {
	var out []string
	for _, t := range texts {
		for _, m := range orderIDLine.FindAllStringSubmatch(t, -1) {
			if strings.ContainsAny(m[2], "0123456789") && !orderIDBad[strings.ToUpper(m[2])] && !startsATime(m[2]) && !strings.Contains(texts[0], m[2]) {
				out = append(out, m[2])
			}
		}
		for _, m := range trackingLine.FindAllStringSubmatch(t, -1) {
			if len(nonDigit.ReplaceAllString(m[1], "")) >= 8 && !strings.Contains(texts[0], m[1]) {
				out = append(out, m[1])
			}
		}
	}
	return out
}

// customerNames are the display names that are the customer's: those on the
// email's To, Cc and Delivered-To headers and on each forwarded message's, and
// a forwarded message's sender whose address the email itself is sent to.
func customerNames(outer mail.Header, forwarded []mail.Header) []string {
	addresses := func(h mail.Header, keys ...string) (out []*mail.Address) {
		for _, k := range keys {
			if list, err := mail.ParseAddressList(h.Get(k)); err == nil {
				out = append(out, list...)
			}
		}
		return out
	}
	recipients := []string{"To", "Cc", "Delivered-To"}
	var names []string
	mine := map[string]bool{}
	for _, a := range addresses(outer, recipients...) {
		mine[strings.ToLower(a.Address)] = true
		names = append(names, a.Name)
	}
	for _, h := range forwarded {
		for _, a := range addresses(h, recipients...) {
			names = append(names, a.Name)
		}
		for _, a := range addresses(h, "From") {
			if mine[strings.ToLower(a.Address)] {
				names = append(names, a.Name)
			}
		}
	}
	return slices.DeleteFunc(names, func(n string) bool { return strings.TrimSpace(n) == "" })
}

// headerTexts are a forwarded message's headers that carry names, addresses
// and the subject, as written and with encoded words decoded.
func headerTexts(h mail.Header) []string {
	var out []string
	dec := new(mime.WordDecoder)
	for _, k := range []string{"From", "To", "Cc", "Bcc", "Reply-To", "Sender", "Subject", "Delivered-To", "Return-Path"} {
		v := h.Get(k)
		if v == "" {
			continue
		}
		out = append(out, v)
		if d, err := dec.DecodeHeader(v); err == nil && d != v {
			out = append(out, d)
		}
	}
	return out
}

type newlineStripper struct{ r io.Reader }

func (n newlineStripper) Read(p []byte) (int, error) {
	k, err := n.r.Read(p)
	out := p[:0]
	for _, c := range p[:k] {
		if c != '\r' && c != '\n' {
			out = append(out, c)
		}
	}
	return len(out), err
}

var (
	htmlDrop  = regexp.MustCompile(`(?is)<(script|style|head)\b.*?</(script|style|head)>`)
	htmlBreak = regexp.MustCompile(`(?i)<(br|/p|/div|/tr|/li|/h[1-6]|/table)\b[^>]*>`)
	htmlCell  = regexp.MustCompile(`(?i)</t[dh]>`)
	htmlTag   = regexp.MustCompile(`<[^>]*>`)
	hspace    = regexp.MustCompile(`[ \t\x{a0}]+`)
)

func stripHTML(s string) string {
	s = htmlDrop.ReplaceAllString(s, "")
	s = htmlBreak.ReplaceAllString(s, "\n")
	s = htmlCell.ReplaceAllString(s, " ")
	s = html.UnescapeString(htmlTag.ReplaceAllString(s, ""))
	return hspace.ReplaceAllString(s, " ")
}

var (
	orderIDLine = regexp.MustCompile(`(?i)\b(order|confirmation|booking|reservation|receipt|pnr|record locator)\s*(?:number|no\.?|id|#|reference|ref\.?)?\s*[:#]?\s*#?\s*([A-Z0-9][A-Z0-9-]{3,39})\b`)
	// A booking, confirmation, reservation or PNR code works like a password
	// with a surname: it is kept, never shared. Only an order number may be.
	shareableIDLabel = map[string]bool{"order": true}
	totalLine        = regexp.MustCompile(`(?i)\b(grand total|order total|total charged|amount charged|total paid|amount paid|you paid|total)\b[^0-9\n]{0,24}?(?:([A-Z]{3})\s*)?([$€£¥])?\s*([0-9]{1,3}(?:,[0-9]{3})+|[0-9]+)(?:\.([0-9]+))?(?:\s*([A-Z]{3}))?`)
	subtotal         = regexp.MustCompile(`(?i)sub\s*-?\s*total|total\s+(?:items?|savings|discount|tax|before)`)
	cancelLine       = regexp.MustCompile(`(?i)\bcancel(?:l?ation)?\b[^\n.]{0,40}?\b(?:by|before|until|no later than|deadline:?)\s+([^\n]{6,40})`)
	cancelledMail    = regexp.MustCompile(`(?i)\b(?:has been|have been|was|is now|successfully|you(?:'ve| have))\s+cancell?ed\b|\bcancell?ation (?:is )?(?:confirmed|confirmation|complete)|\byour (?:\w+ )?(?:subscription|membership|plan|order|booking|reservation) (?:has been |was |is )?(?:cancell?ed|ended)\b`)
	confirmedMail    = regexp.MustCompile(`(?i)\b(?:order|booking|reservation|subscription|membership|trial)\b[^\n]{0,40}\b(?:confirmed|confirmation|is active|has started|received)\b|\bthanks? (?:you )?for your (?:order|purchase|booking)\b`)
	// chargedLine is a whole line that states a charge as made, and its date.
	// It is a list of the forms read, not a reading of the language: anything
	// else in the line, a condition, a denial or a schedule, and no date is read.
	chargedLine = regexp.MustCompile(`(?im)^[ \t]*(?:(?:your card|you) (?:was|were|has been|have been) (?:charged|billed|debited)|date (?:charged|paid) ?:|paid on:?)` +
		`(?: ([$€£¥][0-9][0-9.,]*|[0-9][0-9,]*\.[0-9]{2})(?: (?-i:USD|EUR|GBP|CAD|AUD|NZD|CHF|JPY|CNY|HKD|SGD|SEK|NOK|DKK|INR))?)?(?: on)?[ \t]+([^\n]{6,40}?)[ \t]*\.?[ \t]*$`)
	recurringPrice = regexp.MustCompile(`(?i)([$€£])\s?([0-9]+)(?:\.([0-9]{2}))?\s*(?:/|per|a|an|every)\s*(week|wk|month|mo|year|yr)\b`)
	chargeLater    = regexp.MustCompile(`(?i)avoid (being )?charged|before (you are|you're|you get|being) (charged|billed)|won'?t be (charged|billed)|will not be (charged|billed)|free trial|trial (ends|period)|first (charge|payment) (is|will be) on`)
	itemQty        = regexp.MustCompile(`(?im)^\s*(.{2,80}?)\s+(?:qty|quantity)\s*[:x]?\s*(\d{1,4})\b`)
	itemTimes      = regexp.MustCompile(`(?im)^\s*(\d{1,4})\s*[x×]\s+(.{2,80}?)\s*$`)
	// trackingLine: a tracking number of 8 to 40 characters with a digit,
	// unbroken or in groups of digits ("9400 1000 0000 0000 0000 00").
	trackingLine = regexp.MustCompile(`(?i)\btracking\s*(?:number|no\.?|id|#)?\s*[:#]?\s*#?\s*(\d{2,6}(?:[ -]\d{2,6}){2,9}|[A-Z0-9]{8,40})\b`)
	orderIDBad   = map[string]bool{"CONFIRMATION": true, "NUMBER": true, "DETAILS": true, "SUMMARY": true, "TOTAL": true, "STATUS": true}
)

var symbolCurrency = map[string]string{"$": "USD", "€": "EUR", "£": "GBP", "¥": "JPY"}

// total is the total the email states and its currency, read from the raw
// bytes the entry keeps, so an entry recorded by an earlier reading is read the
// same; the stored reading is used only for an entry with no raw bytes. A total
// this reading refuses is none. A total that names no currency is read in the
// deal's. The record keeps what it stored.
func (m *merchantEmail) total(dealCurrency string) (*int64, string) {
	if len(m.Raw) == 0 {
		return m.Parsed.TotalMinor, m.Parsed.Currency
	}
	p := parseMerchantEmailIn(m.Raw, dealCurrency)
	// A total read in the deal's currency says so where that is not two
	// decimals, or it would be written back at the wrong scale.
	if p.Currency == "" && currencyDecimals(dealCurrency) != 2 {
		p.Currency = strings.ToUpper(dealCurrency)
	}
	return p.TotalMinor, p.Currency
}

// statedChargeDate is the date the email itself says money was taken
// (YYYY-MM-DD), or "". The Date header is when the email was sent, which is no
// charge: a free trial's confirmation lists a total and takes nothing. It is
// read from the sealed bytes each time.
func statedChargeDate(raw []byte) string {
	msg, text := bodyText(raw)
	if msg == nil {
		return ""
	}
	text = strings.ReplaceAll(text, "\r", "")
	for _, m := range chargedLine.FindAllStringSubmatch(text, -1) {
		// A charge of nothing is no charge.
		if m[1] != "" && !strings.ContainsAny(m[1], "123456789") {
			continue
		}
		// The date is the whole of what follows.
		if d := dateish.FindStringIndex(m[2]); d != nil && d[0] == 0 && d[1] == len(m[2]) {
			if date := parseLooseDate(m[2]); date != "" {
				return date
			}
		}
	}
	return ""
}

// chargesAfterCancelBy is the record's "nothing is charged before" term,
// where the email as read now still states it: it is set against the charge
// date, so a term a file once supplied does not meet the body's date.
func (m *merchantEmail) chargesAfterCancelBy() bool {
	if !m.Parsed.ChargeAfterCancelBy || len(m.Raw) == 0 {
		return m.Parsed.ChargeAfterCancelBy
	}
	now := parseMerchantEmail(m.Raw)
	return now.ChargeAfterCancelBy && now.CancelBy == m.Parsed.CancelBy
}

// parseMerchantEmail reads the order id, total, cancel-by date, items and
// sent time. It guesses; everything it returns is shown as "parsed".
func parseMerchantEmail(raw []byte) merchantEmailParsed {
	return parseMerchantEmailIn(raw, "")
}

// parseMerchantEmailIn is parseMerchantEmail with the currency a total that
// names none is read in ("": two decimals).
func parseMerchantEmailIn(raw []byte, unnamed string) merchantEmailParsed {
	var p merchantEmailParsed
	msg, text := bodyText(raw)
	if msg == nil {
		return p
	}
	if t, err := msg.Header.Date(); err == nil {
		p.SentAt = t.UTC().Format("2006-01-02T15:04:05Z")
	}
	p.Subject = decodedSubject(msg)
	p.OrderID, p.OrderIDLabel = orderNumber(p.Subject, text)
	p.Tracking = trackingNumber(p.Subject, text)
	// The strongest total label wins; among equals, the last one (the final
	// line of a receipt). "Subtotal" and "total tax" are never the total.
	rank := map[string]int{"grand total": 3, "order total": 3, "total charged": 3, "amount charged": 3, "total paid": 3, "amount paid": 3, "you paid": 3, "total": 1}
	best := 0
	for _, line := range strings.Split(text, "\n") {
		if subtotal.MatchString(line) {
			continue
		}
		for _, m := range totalLine.FindAllStringSubmatch(line, -1) {
			r := rank[strings.ToLower(m[1])]
			if r < best {
				continue
			}
			if m[2] == "" && m[3] == "" && m[6] == "" && m[5] == "" {
				continue
			}
			best = r
			p.Currency = strings.ToUpper(cli.FirstNonEmpty(m[2], m[6], symbolCurrency[m[3]]))
			// A total that cannot be read as written is no total.
			p.TotalMinor = nil
			if minor, ok := readMinor(strings.ReplaceAll(m[4], ",", ""), m[5], cli.FirstNonEmpty(p.Currency, unnamed)); ok {
				p.TotalMinor = &minor
			}
		}
	}
	if m := cancelLine.FindStringSubmatch(text); m != nil {
		p.CancelBy = parseLooseDate(m[1])
		p.ChargeAfterCancelBy = p.CancelBy != "" && chargeLater.MatchString(text)
	}
	switch {
	case cancelledMail.MatchString(p.Subject) || (!confirmedMail.MatchString(p.Subject) && cancelledMail.MatchString(text)):
		p.Kind = "cancellation"
	case confirmedMail.MatchString(p.Subject) || confirmedMail.MatchString(text):
		p.Kind = "confirmation"
	}
	if m := recurringPrice.FindStringSubmatch(text); m != nil {
		whole, err := strconv.ParseInt(m[2], 10, 64)
		if err == nil {
			cents := int64(0)
			if m[3] != "" {
				cents, _ = strconv.ParseInt(m[3], 10, 64)
			}
			minor := whole*100 + cents
			p.RecurringMinor, p.RecurringCur = &minor, symbolCurrency[m[1]]
			p.Period = map[string]string{"week": "week", "wk": "week", "month": "month", "mo": "month", "year": "year", "yr": "year"}[strings.ToLower(m[4])]
		}
	}
	_, parts := emailTextParts(raw)
	p.Items, p.itemsUnclear = emailItems(parts)
	return p
}

// items are the email's item lines and their total quantity, 0 when they
// cannot be added up, read from the raw bytes as total is, so an entry
// recorded with a doubled line is read right.
func (m *merchantEmail) items() ([]merchantEmailItem, int64) {
	p := m.Parsed
	if len(m.Raw) > 0 {
		p = parseMerchantEmail(m.Raw)
	}
	var qty int64
	for _, it := range p.Items {
		qty += it.Quantity
	}
	if p.itemsUnclear {
		qty = 0
	}
	return p.Items, qty
}

var looseDateLayouts = []string{
	"January 2, 2006", "January 2 2006", "Jan 2, 2006", "Jan 2 2006", "2 January 2006", "2 Jan 2006",
	"Monday, January 2, 2006", "Mon, Jan 2, 2006", "2006-01-02", "01/02/2006",
}

var dateish = regexp.MustCompile(`(?i)((?:mon|tue|wed|thu|fri|sat|sun)[a-z]*,?\s+)?([a-z]{3,9}\.?\s+\d{1,2},?\s+\d{4}|\d{1,2}\s+[a-z]{3,9}\.?\s+\d{4}|\d{4}-\d{2}-\d{2}|\d{1,2}/\d{1,2}/\d{4})`)

// parseLooseDate reads the first date in s as YYYY-MM-DD, or "".
func parseLooseDate(s string) string {
	m := dateish.FindStringSubmatch(s)
	if m == nil {
		return ""
	}
	d := strings.NewReplacer(".", "", ",", ",").Replace(strings.TrimSpace(m[2]))
	for _, layout := range looseDateLayouts {
		if t, err := time.Parse(layout, d); err == nil {
			return t.Format("2006-01-02")
		}
	}
	return ""
}

// shareableOrderID is the one id a shared copy may carry from a merchant
// email, and only the counterparty's copy: an id found under the word
// "order", in an email whose DKIM signature checks out against the sealed
// key, signed by the From domain, and that signer being the deal's own
// counterparty from first contact. Booking, confirmation, reservation and
// PNR-style codes are never shared, and neither is any id from an email
// that does not check out. It returns "" when the id stays withheld.
func (m *merchantEmail) shareableOrderID(first dealWho) string {
	if m == nil || m.Parsed.OrderID == "" || !shareableIDLabel[m.Parsed.OrderIDLabel] {
		return ""
	}
	if m.DKIM.Result != "pass" || !m.DKIM.Merchant {
		return ""
	}
	if same, known := signerMatchesBaseline(m.DKIM, first); !known || !same {
		return ""
	}
	return m.Parsed.OrderID
}

// shareableTracking is the tracking number a shared copy may carry from a
// merchant email, on exactly the terms of shareableOrderID: the counterparty's
// copy only, from an email whose signature checks out, signed by the From
// domain, that signer being the deal's own counterparty. A tracking number
// says where a parcel is, not who may collect it, so unlike a booking code it
// may be shared. It returns "" when the number stays withheld.
func (m *merchantEmail) shareableTracking(first dealWho) string {
	if m == nil || m.Parsed.Tracking == "" || m.DKIM.Result != "pass" || !m.DKIM.Merchant {
		return ""
	}
	if same, known := signerMatchesBaseline(m.DKIM, first); !known || !same {
		return ""
	}
	return m.Parsed.Tracking
}

// emailSigner is the domain whose passing signature the verdict rests on: the
// merchant-aligned one when there is one.
func (v merchantEmailVerdict) signer() string {
	var any string
	for _, s := range v.Signatures {
		if s.Result != "pass" {
			continue
		}
		if dmarcAligned(v.FromDomain, s.Domain, false) {
			return s.Domain
		}
		if any == "" {
			any = s.Domain
		}
	}
	return any
}

// emailVerdictWords says what the DKIM result means, for a reader who has
// never heard of DKIM. It never merges the merchant's attestation with ours.
//
// Only a passing signature aligned with the sender's domain, verified by our
// own offline check, reads as confirmed. Everything else reads "not
// confirmed", says why, and shows the domain's DMARC policy, whatever it is.
func emailVerdictWords(v merchantEmailVerdict) string {
	if v.Result == "pass" && v.Merchant {
		return "signature checked: " + v.signer() + " signed this email, and the signed parts have not been changed since"
	}
	var why string
	switch v.Result {
	case "pass":
		why = "signed by " + v.signer() + ", not by " + v.FromDomain + "'s own domain. This does not show that " + v.FromDomain + " sent it."
	case "fail":
		reasons := []string{}
		for _, s := range v.Signatures {
			if s.Reason != "" && !slices.Contains(reasons, s.Reason) {
				reasons = append(reasons, s.Reason)
			}
		}
		why = "the signature does not check out (" + strings.Join(reasons, "; ") + ")"
	default:
		why = "the email carries no signature, so only our own seal stands behind it"
	}
	return "not confirmed: fails DMARC alignment (" + dmarcPolicyWords(v.Policy) + "); " + why
}

// emailVerdictWordsFor is the verdict on a deal whose shop is known: it says
// when the signing domain is the shop's, and otherwise that the signature does
// not show the shop sent the email.
func emailVerdictWordsFor(v merchantEmailVerdict, shop dealWho) string {
	switch {
	case signedByShop(v, shop):
		return "signature checked: " + v.signer() + " (the shop's domain) signed this email, and the signed parts have not been changed since"
	case v.Result == "pass" && v.Merchant:
		return "signature checked: " + notTheShopsWords(v.signer(), shop)
	case v.Result == "pass" && v.signer() != "" && shopNamedDomain(shop) != "" && sameRegisteredDomain(v.FromDomain, shopNamedDomain(shop)):
		// A mail service signing for the shop's address.
		return "not confirmed: fails DMARC alignment (" + dmarcPolicyWords(v.Policy) + "); " + notTheShopsWords(v.signer(), shop)
	}
	return emailVerdictWords(v)
}

// signedByShop says whether a passing, aligned signature is the shop's own:
// its registered domain is that of the domain the deal names for the shop. A
// shop's email address is not read, since a shared mail provider's domain
// would match anyone on it.
func signedByShop(v merchantEmailVerdict, shop dealWho) bool {
	d := shopNamedDomain(shop)
	if v.Result != "pass" || !v.Merchant || d == "" {
		return false
	}
	// Both sides in one form: a signature names an internationalized domain in
	// its ASCII labels.
	signer, err := dealprofile.Normalize("domain", v.signer())
	return err == nil && orgDomain(signer) == orgDomain(d)
}

// emailCountsAsShops says whether an evidence step counts as the shop's on
// this deal: verified, and, for a signed email, signed under the shop's own
// registered domain (evidencebook#3588). A record sealed before that rule
// keeps its verified member, so it is read here again rather than trusted.
func emailCountsAsShops(e *dealEvidence, shop dealWho) bool {
	return e.Verified && (e.Email == nil || signedByShop(e.Email.DKIM, shop))
}

// evidenceIndependent says whether an evidence step is an independent source.
// A signed email never is: the shop's own is a party's word, and any other
// domain's is nobody this deal named.
func evidenceIndependent(e *dealEvidence) bool { return e.Verified && e.Email == nil }

// shopNamedDomain is the domain the deal names for the shop, "" when it names none.
func shopNamedDomain(shop dealWho) string {
	if shop.Domain == "" {
		return ""
	}
	d, err := dealprofile.Normalize("domain", shop.Domain)
	if err != nil {
		return ""
	}
	return d
}

// sameRegisteredDomain compares two domains in one form.
func sameRegisteredDomain(a, b string) bool {
	x, errA := dealprofile.Normalize("domain", a)
	y, errB := dealprofile.Normalize("domain", b)
	return errA == nil && errB == nil && orgDomain(x) == orgDomain(y)
}

// shopDomainAsNamed is the shop's domain as the deal wrote it, for a page.
func shopDomainAsNamed(shop dealWho) string { return strings.ToLower(strings.TrimSpace(shop.Domain)) }

// notTheShopsWords says, after what a signature shows, why it does not show
// that the shop sent the email.
func notTheShopsWords(signer string, shop dealWho) string {
	if d := shopDomainAsNamed(shop); d != "" {
		return signer + " signed this email. This deal names " + d + " for the shop, so this does not show that the shop sent it."
	}
	return signer + " signed this email. This deal names no domain for the shop, so this does not show that the shop sent it."
}

// shopDomainRule is the match the detail line states.
func shopDomainRule(shop dealWho) string {
	if d := shopDomainAsNamed(shop); d != "" {
		return "; only a passing signature of the sender's own domain, under the same registered domain as " + d + ", which this deal names for the shop, counts as the shop's"
	}
	return "; this deal names no domain for the shop, so no signature counts as the shop's"
}

// emailNamed is how a sentence names an email: the shop's only when the shop's
// domain signed it, a sender's only when the signature fits that sender, and
// otherwise as no more than what the From line claims.
func emailNamed(v merchantEmailVerdict, shop dealWho) string {
	switch {
	case signedByShop(v, shop):
		return "the shop's email"
	case v.FromDomain == "":
		return "an email with no readable sender"
	case v.Result == "pass" && v.Merchant:
		return v.FromDomain + "'s email"
	}
	return "an email that names " + v.FromDomain + " as its sender"
}

// emailNamedUnsigned is emailNamed with no domain in it, for the sentences a
// shared copy repeats: such a copy withholds the signing domain.
func emailNamedUnsigned(v merchantEmailVerdict, shop dealWho) string {
	switch {
	case signedByShop(v, shop):
		return "the shop's email"
	case v.Result == "pass" && v.Merchant && shop.Domain != "":
		return "another sender's signed email"
	case v.Result == "pass" && v.Merchant:
		// The deal holds no domain for the shop, so whose it is cannot be said.
		return "a signed email"
	}
	return "an email whose sender is not confirmed"
}

// sentenceStart capitalizes a leading article; a domain name is left as written.
func sentenceStart(s string) string {
	for _, article := range []string{"the ", "an ", "a ", "another "} {
		if strings.HasPrefix(s, article) {
			return capitalize(s)
		}
	}
	return s
}

// dealShop is the other side of the leg in force after events (legWho): the
// opening's, or the shop the user last moved to. A change the agent reports
// does not move it, which is how a swapped payee arrives.
func dealShop(events []sealedEvent) dealWho { return legWho(events) }

// shopAt is dealShop as it stood when se was sealed, so that an email is read
// against the shop it arrived under.
func shopAt(events []sealedEvent, se sealedEvent) dealWho {
	for i := range events {
		if events[i].CapsuleID == se.CapsuleID {
			return dealShop(events[:i+1])
		}
	}
	return dealShop(events)
}

func dmarcPolicyWords(policy string) string {
	switch policy {
	case "reject", "quarantine", "none":
		return "domain policy p=" + policy
	case "absent":
		return "the domain publishes no DMARC policy"
	default:
		return "domain policy not captured"
	}
}

// ourSealWords is what our own seal on a merchant email does and does not
// show, said once, next to the merchant's attestation and never merged with it.
const ourSealWords = "our seal shows this device held these exact bytes no later than this time; it is our own record, not the sender's"

// An email result states its own scope on its face, as a receipt does
// (dealScopeLine).
// emailScopeAnySender is the scope line where no one sender can be named.
const emailScopeAnySender = "This covers one email about this exchange. It is not a record of everything sent or charged."

// emailScopeFor names the sender in one email's scope line.
func emailScopeFor(v merchantEmailVerdict) string {
	if v.FromDomain == "" {
		return emailScopeAnySender
	}
	return "This covers one email from " + v.FromDomain + " about this exchange. It is not a record of everything sent or charged."
}

// merchantDidSources lists no email: a signed email is never an independent
// source (evidenceIndependent), since the shop's own is a party's word and
// any other domain's is nobody this deal named (evidencebook#3588).
func merchantDidSources([]sealedEvent) []string { return nil }

// attachEmail reads a raw merchant email and its key records into an evidence
// step. The step counts as verified only when the merchant's own domain
// signed it.
func attachEmail(ev *dealEvidence, emailPath, keyPath, dmarcPath string) error {
	raw, err := cli.ReadInput(emailPath)
	if err != nil {
		return err
	}
	var supplied []dkimKeyRecord
	if keyPath != "" {
		b, err := cli.ReadInput(keyPath)
		if err != nil {
			return err
		}
		if supplied, err = parseKeyRecord(b, raw); err != nil {
			return err
		}
	}
	if dmarcPath != "" && keyPath == "" {
		return cli.InputError("--dmarc-record goes with --key-record; without it both are read from DNS")
	}
	m, err := captureEmail(raw, supplied)
	if err != nil {
		return err
	}
	if dmarcPath != "" {
		b, err := cli.ReadInput(dmarcPath)
		if err != nil {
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
	ev.Email = m
	ev.Verified = m.DKIM.Result == "pass" && m.DKIM.Merchant
	return nil
}

func dealVerifyEmailCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "verify-email", Short: "Re-check a sealed merchant email's DKIM signature offline, against the key record sealed with it", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		copyPath, _ := c.Flags().GetString("email")
		step, _ := c.Flags().GetInt64("step")
		var other []byte
		if copyPath != "" {
			var err error
			if other, err = cli.ReadInput(copyPath); err != nil {
				return err
			}
		}
		return runDeal(c, true, func(ctx context.Context, s *dealSession, dealID string, events []sealedEvent) error {
			var results []map[string]any
			signedBy, fromDomain := "", ""
			ok := true
			// shopName is the one shop whose own domain signed every email
			// checked, "" once one is not such a shop's.
			shops, shopName, shopKey := true, "", ""
			for _, se := range events {
				m := se.Event.Evidence
				if se.Event.Kind != "evidence" || m == nil || m.Email == nil || (step != 0 && se.Event.N != step) {
					continue
				}
				e := m.Email
				raw := e.Raw
				r := map[string]any{"step": se.Event.N, "capsule_id": se.CapsuleID, "sealed_at": se.Event.At, "key_source": e.KeySource, "sealed_message_digest": emailDigest(e.Raw), "dkim_at_seal": e.DKIM.Result}
				if other != nil {
					raw = other
					same := emailDigest(other) == emailDigest(e.Raw)
					r["copy_digest"] = emailDigest(other)
					r["copy_is_sealed_message"] = same
					ok = ok && same
				}
				v, err := e.recheck(raw)
				if err != nil {
					return err
				}
				r["dkim"] = v.Result
				r["merchant_signed"] = signedByShop(v, shopAt(events, se))
				r["signatures"] = v.Signatures
				r["merchant_says"] = emailVerdictWordsFor(v, shopAt(events, se))
				r["we_say"] = ourSealWords
				r["network"] = "not used: checked against the key record sealed at " + se.Event.At
				ok = ok && v.Result == "pass" && v.Merchant
				shop := shopAt(events, se)
				name := recipientName(shop)
				// One shop is one name under one registered domain: two shops
				// may share a name.
				key := name + "|" + orgDomain(shopNamedDomain(shop))
				shops = shops && signedByShop(v, shop) && (shopKey == "" || shopKey == key)
				shopName, shopKey = name, key
				if signedBy == "" && v.Result == "pass" && v.Merchant {
					signedBy = v.signer()
				}
				if fromDomain == "" {
					fromDomain = v.FromDomain
				}
				results = append(results, r)
			}
			if len(results) == 0 {
				return cli.InputError("no sealed merchant email in this deal (or at that step)")
			}
			out := map[string]any{"deal_id": dealID, "scope": emailScopeAnySender, "verified": ok, "emails": results}
			cli.Speak(out, s.p, func(w cli.Wording) cli.Narration {
				// The shop is named only for emails its own domain signed.
				sender := ""
				if shops {
					sender = shopName
				}
				return verifyEmailLine(w, sender, fromDomain, ok, signedBy)
			})
			if err := cli.Output(c, out); err != nil {
				return err
			}
			if !ok {
				return cli.ErrEmailUnverified
			}
			return nil
		})
	}}
	cmd.Flags().String("deal", "", dealFlagHelp)
	cmd.Flags().Int64("step", 0, "Only the evidence step with this number")
	cmd.Flags().String("email", "", "Check this copy of the email instead of the sealed bytes (it must match them byte for byte)")
	return cmd
}

// dealMerchantRow is one sealed merchant email beside what the user approved.
// Approved and AgentReported come from our own sealed steps; Charged and the
// rest are parsed from the merchant's email, and the row says whether the
// merchant's signature on that email checked out.
type dealMerchantRow struct {
	Steps         []string `json:"steps"`
	OrderID       string   `json:"order_id,omitempty"`
	Verified      bool     `json:"verified"`
	MerchantSays  string   `json:"merchant_says"`
	WeSay         string   `json:"we_say"`
	Approved      string   `json:"approved,omitempty"`
	ApprovedBasis string   `json:"approved_basis,omitempty"`
	AgentReported string   `json:"agent_reported,omitempty"`
	Charged       string   `json:"charged,omitempty"`
	ChargedOn     string   `json:"charge_stated_on,omitempty"` // not the page's charged_on, which it labels the email's date
	EmailDated    string   `json:"email_dated,omitempty"`
	CancelBy      string   `json:"cancel_by,omitempty"`
	Items         []string `json:"items,omitempty"`
	KeySource     string   `json:"key_source"`
	// KeySize is the signing domain's key the verdict rests on ("RSA 2048-bit",
	// "Ed25519"); SigningDomain is the domain whose signature passed, and
	// MerchantApex the sender's organizational domain. Domains says how the
	// two compare, in words.
	KeySize       string `json:"key_size,omitempty"`
	SigningDomain string `json:"signing_domain,omitempty"`
	MerchantApex  string `json:"merchant_apex,omitempty"`
	Domains       string `json:"domains,omitempty"`
}

// keySize names the sealed key the passing signature from signer used.
func (m *merchantEmail) keySize(signer string) string {
	if signer == "" {
		return ""
	}
	for _, k := range m.Keys {
		if !strings.HasSuffix(k.Name, "._domainkey."+signer) || len(k.TXT) == 0 {
			continue
		}
		tags := dmarcTags(strings.Join(k.TXT, ""))
		der, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(tags["p"]), ""))
		if err != nil || len(der) == 0 {
			continue
		}
		if strings.EqualFold(tags["k"], "ed25519") {
			return "Ed25519"
		}
		pub, err := x509.ParsePKIXPublicKey(der)
		if err != nil {
			if rk, perr := x509.ParsePKCS1PublicKey(der); perr == nil {
				pub = rk
			}
		}
		if rk, ok := pub.(*rsa.PublicKey); ok {
			size := fmt.Sprintf("RSA %d-bit", rk.N.BitLen())
			if rk.N.BitLen() < 2048 {
				size += " (shorter than the 2048 bits now recommended)"
			}
			return size
		}
	}
	return ""
}

// domainWords compares the signing domain with the merchant's apex domain.
func domainWords(signer, apex string) string {
	switch {
	case signer == "" && apex == "":
		return ""
	case signer == "":
		return "no signature passed; the sender's domain (apex) is " + apex
	case orgDomain(signer) == apex:
		return "signed by " + signer + ", the same organization as the sender (apex " + apex + ")"
	default:
		return "signed by " + signer + "; the sender's domain (apex) is " + apex + ": not the same organization"
	}
}

// agentCardAt is the first card the agent went ahead on with no words of the
// user's, or -1. The terms it adopted are not the user's agreement.
func agentCardAt(events []sealedEvent) int {
	return slices.IndexFunc(events, func(se sealedEvent) bool {
		a := se.Event.Approval
		return a != nil && a.Proceed && a.Reason == "" && a.Approver == "agent_card"
	})
}

// approvedAmount is what the user approved, from our own sealed steps: the
// amount on the last check that went ahead, else the user's limit. limit is true when only a ceiling is known. An answer with no
// words of the user's (agent_card) is not their approval (capsule-cli#421):
// every renderer calls this amount "You approved", so it is skipped. Such an
// answer adopts the terms its card named, so after one neither a passing
// check (checked against those terms) nor the agreed price is theirs either.
// A check made before the current merchant's leg began was about another
// merchant, and is not the approval for this one (actionstate#3893).
func approvedAmount(events []sealedEvent, state dealState) (amount *int64, currency, basis string, steps []string, limit bool) {
	byID := map[string]sealedEvent{}
	for _, se := range events {
		byID[se.CapsuleID] = se
	}
	currency = state.agreed.Currency
	cardAt := agentCardAt(events)
	legAt := 0
	for i, se := range events {
		if legStartOf(se.Event) {
			legAt = i
		}
	}
	for i := len(events) - 1; i >= legAt; i-- {
		a := events[i].Event.Approval
		// In typed records a check that needed no approval authorizes the
		// action itself: what it checked is what went ahead.
		if act := events[i].Event.Act; act != nil && !act.Unchecked {
			if c, ok := byID[act.AuthorizedBy]; ok && c.Event.Check != nil {
				a = &dealApproval{Check: act.AuthorizedBy, Proceed: true, Approver: "standing_intent"}
			}
		}
		if a == nil || !a.Proceed || a.Reason != "" || a.Approver == "agent_card" {
			continue
		}
		if _, no := laterNo(events, a.Check); no && !checkActedOn(events, a.Check) {
			continue
		}
		if a.Approver == "standing_intent" && cardAt >= 0 && i > cardAt {
			continue
		}
		check, ok := byID[a.Check]
		if !ok || check.Event.Check == nil {
			continue
		}
		snap, ok := byID[check.Event.Check.Snapshot]
		if !ok || snap.Event.Snapshot == nil || snap.Event.Snapshot.AmountMinor == nil {
			continue
		}
		if t := snap.Event.Snapshot.Terms; t != nil && t.Currency != "" {
			currency = t.Currency
		}
		basis = "the amount you approved at the check"
		if a.Approver == "standing_intent" {
			basis = "the amount checked against what you already allowed"
			if dealRecordSet(dealEvent{}, events) == recordsTyped {
				basis = "the amount checked against what you had already asked for"
			}
		}
		return snap.Event.Snapshot.AmountMinor, currency, basis, []string{snap.CapsuleID, check.CapsuleID, events[i].CapsuleID}, false
	}
	if state.intent.MaxTotalMinor != nil {
		// The limit is in the currency the user set it in, not the agreed one.
		return state.intent.MaxTotalMinor, state.boundCurrency(), dealBasisYourLimit, []string{events[0].CapsuleID}, true
	}
	// The deal's own price is no approval: the agent can have chosen it
	// (actionstate#3893). merchantReport compares it as the deal's price.
	return nil, currency, "", nil, false
}

// comparedValue is one of the values a confirmation is compared on, as the
// answer to recording it says it: against what the deal records, never what
// the user agreed or approved, which a later step of the deal can have moved.
// Result is "match", "differs", "within_limit" (the deal records no price,
// only the person's limit), "none_found" (no likely duplicate, no early
// charge) or "not_compared", which is never a match.
type comparedValue struct {
	What      string `json:"what"`
	Result    string `json:"result"`
	Recorded  string `json:"recorded,omitempty"`
	Confirmed string `json:"confirmed,omitempty"`
	Basis     string `json:"basis,omitempty"`
	Detail    string `json:"detail,omitempty"`
}

// confirmationCompared sets the merchant email just sealed on a deal beside
// what the deal records: total, quantity, a charge before the email's
// cancel-by date and a likely duplicate charge. before are the deal's steps
// without this one. Only the shop's own signed email can match: another
// sender's is named where it differs and is not compared where it does not.
// nil when the deal's state cannot be read.
func confirmationCompared(before []sealedEvent, e dealEvidence) []comparedValue {
	return confirmationComparedAt(before, e, "")
}

// confirmationComparedAt is confirmationCompared for an email recorded at the
// time given, "" for one that is being recorded now.
func confirmationComparedAt(before []sealedEvent, e dealEvidence, at string) []comparedValue {
	// Only an email that confirms has comparisons: a quote, a cancellation or
	// one that says neither confirms nothing.
	if e.Email == nil || e.Email.Parsed.Kind != "confirmation" {
		return nil
	}
	const this = "this step"
	se := sealedEvent{Event: dealEvent{Kind: "evidence", At: at, Evidence: &e}, CapsuleID: this}
	events := append(slices.Clone(before), se)
	state, err := foldDeal(events)
	if err != nil {
		return nil
	}
	_, anomalies := merchantReport(events, state)
	differs := map[string]string{}
	for _, a := range anomalies {
		if slices.Contains(a.Steps, this) {
			// One line per kind, every finding of it: a third charge of the
			// same amount is a duplicate of both earlier ones.
			if differs[a.Kind] != "" {
				differs[a.Kind] += "; "
			}
			differs[a.Kind] += a.Text
		}
	}
	p := e.Email.Parsed
	p.TotalMinor, p.Currency = e.Email.total(state.terms.Currency)
	own := signedByShop(e.Email.DKIM, shopAt(events, se))
	says := emailSays(own, e.Email.DKIM, shopAt(events, se))
	value := func(what, kind, same string, comparable bool) comparedValue {
		v := comparedValue{What: what, Result: "not_compared"}
		if text, ok := differs[kind]; ok {
			v.Result, v.Detail = "differs", text
		} else if own && comparable {
			v.Result = same
		}
		return v
	}
	total := comparedTotal(events, at, state, p, own, says)
	quantity := comparedValue{What: "quantity", Result: "not_compared"}
	_, qty := e.Email.items()
	if qty > 0 {
		quantity.Confirmed = strconv.FormatInt(qty, 10)
	}
	if want := state.agreed.Quantity; want > 0 {
		quantity.Recorded = strconv.FormatInt(want, 10)
		switch {
		case qty > 0 && qty != want:
			quantity.Result = "differs"
			quantity.Detail = fmt.Sprintf("The deal's quantity was %d; %s%d", want, says, qty)
		case qty > 0 && own:
			quantity.Result = "match"
		}
	}
	// A duplicate between other steps (the agent's own two payments) is not
	// this email's finding, and "none found" would not be true either.
	duplicate := value("duplicate_charge", "duplicate_charge", "none_found", p.TotalMinor != nil)
	if duplicate.Result == "none_found" && slices.ContainsFunc(anomalies, func(a dealReportItem) bool { return a.Kind == "duplicate_charge" }) {
		duplicate.Result = "not_compared"
	}
	compared := []comparedValue{total}
	if checked := comparedWithCheck(before, state, p, own, says); checked != nil {
		// The payment's own amount comes first when it agrees: the price alone
		// would read as a difference on an order with shipping or tax.
		if checked.Result == "match" {
			compared = []comparedValue{*checked, total}
		} else {
			compared = append(compared, *checked)
		}
	}
	return append(compared,
		quantity,
		// Both dates are the email's own, so a charge that is not early is
		// nothing found, never something recorded. With no stated charge
		// date there is nothing to compare.
		value("charged_before_cancel_by", "charged_before_cancel_by", "none_found", e.Email.chargesAfterCancelBy() && statedChargeDate(e.Email.Raw) != ""),
		duplicate,
	)
}

// agreedRows is what the buyer's rows of the agreed offer owe, with the terms
// they were agreed for.
type agreedRows struct {
	total int64
	terms dealTerms
	at    string // when the holder agreed
}

// agreedTotalNamed is what an amount the buyer's rows owe is called.
const agreedTotalNamed = "the agreed total"

// withAgreedTotal is the deal's steps with what the agreed offer's buyer rows
// owe beside the opening (actionstate#4444): the local steps hold the price
// alone, without tax and shipping. The steps are unchanged on a seller's deal,
// before the holder agrees, and when the rows name no amount or two currencies.
func (s *dealSession) withAgreedTotal(ctx context.Context, dealID string, events []sealedEvent) []sealedEvent {
	if len(events) == 0 || events[0].Event.Open == nil {
		return events
	}
	// Another kind of deal has no agreement, and asking the deal store would
	// write to it.
	if v1, err := s.isV1Deal(ctx, dealID); err == nil && !v1 {
		return events
	}
	ag, at, _, offer := s.offerAgreedTo(ctx, dealID)
	if ag == nil || ag.Role == xdealv1.RoleSeller {
		return events
	}
	rows, currency, mixed := buyerRows(offer)
	if mixed {
		return events
	}
	// Rows that owe no amount leave the price times the quantity; an offer
	// that states neither leaves a total of nothing, never compared.
	unstated := false
	if rows == nil {
		if rows, _ = orderTotal(offer.Terms.PriceMinor, statedQuantity(offer.Terms.Quantity)); rows == nil {
			rows, unstated = new(int64), true
		}
		currency = offer.Terms.Currency
	}
	open := *events[0].Event.Open
	open.agreedUnstated = unstated
	open.agreedTotal = &agreedRows{total: *rows, terms: dealTermsOf(offer.Terms), at: at}
	open.agreedTotal.terms.Currency = currency
	events = slices.Clone(events)
	events[0].Event.Open = &open
	return events
}

// before says whether a step's time is before the agreement's. A step not
// sealed yet has no time and is after it. Both times are in whole seconds, and
// nothing else orders the two: within one second the agreement is first, as a
// confirmation follows what it confirms.
func (a *agreedRows) before(step string) bool {
	if step == "" {
		return false
	}
	at, err := time.Parse(time.RFC3339, step)
	agreed, agreedErr := time.Parse(time.RFC3339, a.at)
	return err != nil || agreedErr != nil || at.Before(agreed)
}

// sameShop is sameWho, and true too for two that are named alike word for word:
// sameWho knows no party in a marketplace's domain alone, not even itself.
func sameShop(a, b dealWho) bool {
	return sameWho(a, b) || (a.Name == b.Name && a.Domain == b.Domain && a.Payee == b.Payee && a.Phone == b.Phone && a.Email == b.Email &&
		a.RelayAddress == b.RelayAddress && a.ProfileID == b.ProfileID)
}

// confirmedAgainst is the total a confirmation recorded at the time given is
// compared with, and what it is called: what the agreed offer's buyer rows owe
// when that is more than the price times the quantity, as long as it was
// agreed by then and the deal's shop, item and terms are still that offer's;
// else that product. ok is false when the quantity cannot be read.
func (s dealState) confirmedAgainst(recordedAt string) (total *int64, named string, ok bool) {
	total, ok = orderTotal(s.agreed.PriceMinor, s.agreed.Quantity)
	named = "the deal's price"
	if s.agreed.Quantity > 1 {
		named = "the deal's total"
	}
	a := s.open.agreedTotal
	if !ok || total == nil || a == nil || a.total <= *total || a.before(recordedAt) ||
		!sameShop(s.legFirst, s.open.Who) || !strings.EqualFold(strings.TrimSpace(a.terms.Item), strings.TrimSpace(s.agreed.Item)) ||
		a.terms.PriceMinor == nil || *a.terms.PriceMinor != *s.agreed.PriceMinor ||
		max(a.terms.Quantity, 1) != max(s.agreed.Quantity, 1) || !sameCurrency(a.terms.Currency, s.agreed.Currency) {
		return total, named, ok
	}
	return &a.total, agreedTotalNamed, true
}

// sentPayments are the x-deal-v1 payments that were sent and have not failed:
// `deal settle --sent` leaves the nonce of its "payment sent" record on the
// act, and a failure clears the act's amount.
func sentPayments(events []sealedEvent) (sent []dealAct) {
	for _, se := range events {
		if a := se.Event.Act; a != nil && a.Action == "pay" && a.AmountMinor != nil && se.Event.Nonces["sent"] != "" {
			sent = append(sent, *a)
		}
	}
	return sent
}

// comparedWithCheck sets a confirmation's total beside the amount of the check
// the deal's payment was sent on, shipping and tax included (actionstate#4441).
// A payment counts as sent before the money moves, so this never says "paid".
// nil when no payment was sent.
func comparedWithCheck(before []sealedEvent, state dealState, p merchantEmailParsed, own bool, says string) *comparedValue {
	sent := sentPayments(before)
	if len(sent) == 0 {
		return nil
	}
	v := &comparedValue{What: comparedCheckedTotal, Result: "not_compared"}
	if len(sent) > 1 {
		v.Detail = "More than one payment was sent on this deal, so this email was not matched to one of them"
		return v
	}
	v.Recorded, v.Basis = spokenMoney(*sent[0].AmountMinor, sent[0].Currency), "the amount checked for this payment"
	if p.TotalMinor == nil {
		return v
	}
	cur := cli.FirstNonEmpty(p.Currency, state.terms.Currency)
	v.Confirmed = spokenMoney(*p.TotalMinor, cur)
	switch {
	case !sameCurrency(cur, sent[0].Currency) || *p.TotalMinor != *sent[0].AmountMinor:
		v.Result, v.Detail = "differs", "The amount checked for this payment was "+v.Recorded+"; "+says+v.Confirmed
	case own:
		v.Result = "match"
	}
	return v
}

// comparedCheckedTotal names the total's comparison with the sent payment's check.
const comparedCheckedTotal = "checked_total"

// comparedTotal compares a confirmation's total with the deal's recorded
// price, then with what a check of the deal went ahead on, then with the
// person's limit. It claims no approval: the checked amount can be an earlier
// merchant's.
func comparedTotal(events []sealedEvent, recordedAt string, state dealState, p merchantEmailParsed, own bool, says string) comparedValue {
	v := comparedValue{What: "total", Result: "not_compared"}
	// price_minor is one item's: the email's total is compared with the order's.
	// Without a usable quantity nothing is compared, and that is said: a
	// silent line would read as if the two agree.
	price, named, ok := state.confirmedAgainst(recordedAt)
	if !ok {
		v.Detail = "The quantity on this deal could not be read, so the total was not compared"
		return v
	}
	approved, approvedCur, _, _, limit := approvedAmount(events, state)
	var checked *int64
	if !limit {
		checked = approved
	}
	bound := state.intent.MaxTotalMinor
	boundCur := state.boundCurrency()
	switch {
	case price != nil:
		v.Recorded, v.Basis = spokenMoney(*price, state.agreed.Currency), named
	case checked != nil:
		v.Recorded, v.Basis = spokenMoney(*checked, approvedCur), "an earlier check"
	case bound != nil:
		v.Basis = dealBasisYourLimit
	}
	if p.TotalMinor == nil {
		return v
	}
	// An email that names no currency is in the deal's.
	cur := cli.FirstNonEmpty(p.Currency, state.terms.Currency)
	v.Confirmed = spokenMoney(*p.TotalMinor, cur)
	within := ""
	over := bound != nil && (!sameCurrency(cur, boundCur) || *p.TotalMinor > *bound)
	if bound != nil && sameCurrency(cur, boundCur) {
		where := "within"
		if over {
			where = "over"
		}
		within = ", " + where + " your limit of " + spokenMoney(*bound, boundCur)
	}
	other := func(amount int64, in string) bool { return !sameCurrency(cur, in) || *p.TotalMinor != amount }
	switch {
	case price != nil && other(*price, state.agreed.Currency):
		was := v.Recorded
		if q := state.agreed.Quantity; q > 1 && named != agreedTotalNamed {
			was += " (" + strconv.FormatInt(q, 10) + " at " + spokenMoney(*state.agreed.PriceMinor, state.agreed.Currency) + " each)"
		}
		v.Result, v.Detail = "differs", sentenceStart(named)+" was "+was+"; "+says+v.Confirmed+within
	case checked != nil && other(*checked, approvedCur):
		v.Result, v.Detail = "differs", sentenceStart(says)+v.Confirmed+"; an earlier check on this deal was for "+spokenMoney(*checked, approvedCur)
	case over:
		v.Result, v.Detail = "differs", sentenceStart(says)+v.Confirmed+"; your limit is "+spokenMoney(*bound, boundCur)
	case !own:
	case price != nil:
		// "total" is said to match only against a price the deal records.
		v.Result = "match"
	case bound != nil:
		v.Result = "within_limit"
	}
	return v
}

// dealTermsSteps are the steps a difference from the deal's terms cites: the
// opening, every card answer that could have set them (agent_card adopts the
// terms its card named), and the email.
func dealTermsSteps(events []sealedEvent, email sealedEvent) []string {
	steps := []string{events[0].CapsuleID}
	for _, se := range events {
		if a := se.Event.Approval; a != nil && a.Proceed && a.Approver == "agent_card" {
			steps = append(steps, se.CapsuleID)
		}
	}
	return append(steps, email.CapsuleID)
}

// emailSays opens what an email gives: the shop's own is stated as the shop's,
// another is named for what it is.
func emailSays(own bool, v merchantEmailVerdict, shop dealWho) string {
	if own {
		return "the shop's email says "
	}
	return emailNamedUnsigned(v, shop) + " gives "
}

// sameCurrency is whether two amounts are in one currency: one that names none
// is in the other's.
func sameCurrency(a, b string) bool {
	return a == "" || b == "" || strings.EqualFold(a, b)
}

// merchantReport sets every sealed merchant email beside what was approved,
// and names the mismatches: charged more (or other) than approved, a likely
// duplicate charge, a charge dated before the email's own cancel-by date, and
// a quantity other than the one agreed. Each anomaly cites the steps it reads.
func merchantReport(events []sealedEvent, state dealState) ([]dealMerchantRow, []dealReportItem) {
	rows := []dealMerchantRow{}
	var anomalies []dealReportItem
	flag := func(kind, text string, steps ...string) {
		anomalies = append(anomalies, dealReportItem{Side: "counterparty", Kind: kind, Text: text, Steps: appendNew(nil, steps...)})
	}
	approved, approvedCur, basis, approvedSteps, limit := approvedAmount(events, state)
	// An act that names no currency is in the deal's, whichever currency the
	// approved amount is in (a limit may be set in another).
	actCur := approvedCur
	if limit {
		actCur = state.agreed.Currency
	}
	var agentPaid []sealedEvent
	for _, se := range events {
		if a := se.Event.Act; a != nil && a.Action == "pay" && a.AmountMinor != nil {
			agentPaid = append(agentPaid, se)
		}
	}
	type charge struct {
		total    int64
		currency string
		order    string
		digest   string
		step     string
		own      bool
	}
	var charges []charge
	for _, se := range events {
		if se.Event.Evidence == nil || se.Event.Evidence.Email == nil {
			continue
		}
		m := se.Event.Evidence.Email
		p := m.Parsed
		p.TotalMinor, p.Currency = m.total(state.terms.Currency)
		chargedOn := statedChargeDate(m.Raw)
		row := dealMerchantRow{
			Steps: []string{se.CapsuleID}, OrderID: p.OrderID, Verified: signedByShop(m.DKIM, shopAt(events, se)),
			MerchantSays: emailVerdictWordsFor(m.DKIM, shopAt(events, se)), WeSay: ourSealWords, CancelBy: p.CancelBy, KeySource: m.KeySource,
			SigningDomain: m.DKIM.signer(),
		}
		if m.DKIM.FromDomain != "" {
			row.MerchantApex = orgDomain(m.DKIM.FromDomain)
		}
		row.KeySize = m.keySize(row.SigningDomain)
		row.Domains = domainWords(row.SigningDomain, row.MerchantApex)
		if row.Domains != "" {
			row.Domains += shopDomainRule(shopAt(events, se))
		}
		// Only the shop's own signed email is stated as a conclusion; any other
		// email is named and its numbers are set beside the deal's.
		shop := shopAt(events, se)
		own, named := signedByShop(m.DKIM, shop), emailNamedUnsigned(m.DKIM, shop)
		if approved != nil {
			row.Approved, row.ApprovedBasis = spokenMoney(*approved, approvedCur), basis
		}
		if len(agentPaid) > 0 {
			last := agentPaid[len(agentPaid)-1].Event.Act
			row.AgentReported = actText(*last, actCur)
		}
		// A cancellation's total is what was cancelled, not a charge: it is
		// shown, and counted and compared as none (actionstate#3895).
		cancels := p.Kind == "cancellation"
		// A stated charge date is one with or without a total line.
		if !cancels {
			row.ChargedOn = chargedOn
		}
		if row.ChargedOn == "" && len(p.SentAt) >= 10 {
			row.EmailDated = p.SentAt[:10]
		}
		if p.TotalMinor != nil {
			row.Charged = spokenMoney(*p.TotalMinor, p.Currency)
			if !cancels {
				charges = append(charges, charge{*p.TotalMinor, p.Currency, p.OrderID, emailDigest(m.Raw), se.CapsuleID, own})
			}
			sameCur := sameCurrency(p.Currency, approvedCur)
			differs := !cancels && approved != nil && (!sameCur || (limit && *p.TotalMinor > *approved) || (!limit && *p.TotalMinor != *approved))
			if differs {
				was := "This deal says " + row.Approved + "."
				if limit {
					was = "Your limit was " + row.Approved + "."
				}
				text := sentenceStart(named) + " gives " + row.Charged + ". " + was
				said := "Approved " + row.Approved
				switch {
				case own && !sameCur:
					text = fmt.Sprintf("%s, but the shop's email shows a charge in %s: %s", said, p.Currency, row.Charged)
				case own && limit:
					text = fmt.Sprintf("Your limit was %s; the shop's email says %s", row.Approved, row.Charged)
				case own:
					text = fmt.Sprintf("%s; the shop's email says %s", said, row.Charged)
				}
				flag("charged_differs", text, append(approvedSteps, se.CapsuleID)...)
			}
		}
		// With nothing approved and no limit, the email's total is set
		// beside the deal's own total.
		if price, whose, ok := state.confirmedAgainst(se.Event.At); ok && price != nil && !cancels && approved == nil && p.TotalMinor != nil &&
			(!sameCurrency(p.Currency, state.agreed.Currency) || *p.TotalMinor != *price) {
			said := "This deal says "
			from := dealTermsSteps(events, se)
			if own || whose == agreedTotalNamed {
				said = sentenceStart(whose) + " was "
			}
			if own {
				flag("charged_differs", said+spokenMoney(*price, state.agreed.Currency)+"; the shop's email says "+row.Charged, from...)
			} else {
				flag("charged_differs", sentenceStart(named)+" gives "+row.Charged+". "+said+spokenMoney(*price, state.agreed.Currency)+".", from...)
			}
		}
		if !cancels && m.chargesAfterCancelBy() && row.ChargedOn != "" && row.ChargedOn < p.CancelBy {
			flag("charged_before_cancel_by", fmt.Sprintf("Charged on %s, but %s says nothing is charged before %s", row.ChargedOn, named, p.CancelBy), se.CapsuleID)
		}
		items, qty := m.items()
		for _, it := range items {
			row.Items = append(row.Items, fmt.Sprintf("%s × %d", it.Text, it.Quantity))
		}
		if qty > 0 && state.agreed.Quantity > 0 && qty != state.agreed.Quantity {
			flag("quantity_differs", fmt.Sprintf("The deal's quantity was %d; %s says %d", state.agreed.Quantity, named, qty), dealTermsSteps(events, se)...)
		}
		rows = append(rows, row)
	}
	// A likely duplicate: the same amount charged under two different orders
	// (the same order confirmed twice is one charge), or paid twice by the agent.
	for i := range charges {
		for j := i + 1; j < len(charges); j++ {
			a, b := charges[i], charges[j]
			if a.total != b.total || !strings.EqualFold(a.currency, b.currency) || a.digest == b.digest || (a.order != "" && a.order == b.order) {
				continue
			}
			emails := "two emails"
			if a.own && b.own {
				emails = "the shop's emails"
			}
			text := fmt.Sprintf("Possible duplicate charge: %s show %s twice", emails, spokenMoney(a.total, a.currency))
			if a.order != "" && b.order != "" {
				text += " (orders " + a.order + " and " + b.order + ")"
			}
			flag("duplicate_charge", text, a.step, b.step)
		}
	}
	for i := range agentPaid {
		for j := i + 1; j < len(agentPaid); j++ {
			a, b := agentPaid[i].Event.Act, agentPaid[j].Event.Act
			if *a.AmountMinor == *b.AmountMinor && a.Currency == b.Currency {
				flag("duplicate_charge", "Possible duplicate charge: the agent reported paying "+actText(*a, actCur)+" twice", agentPaid[i].CapsuleID, agentPaid[j].CapsuleID)
			}
		}
	}
	return rows, anomalies
}

// startsATime is whether an order-number match is a date, or the date and hour
// a time starts with ("2026-12-23T00"), and so no order number
// (evidencebook#2787). "2026-10293" is neither.
func startsATime(id string) bool {
	for _, layout := range []string{"2006-01-02", "2006-01-02T15"} {
		if _, err := time.Parse(layout, strings.ToUpper(id)); err == nil {
			return true
		}
	}
	return false
}
