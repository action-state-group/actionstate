// SPDX-License-Identifier: Apache-2.0

package dealprofile

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/action-state-group/actionstate/deal/go/standardhistory"
	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testdata/parity-vectors.json is what the Python implementation
// (deal/python/actionstate_deal) is checked against, beside the profile's own
// fixtures and testdata/baseline-vectors.json, which it passes too: Go's
// answers to identifier normalization, the record-level stages and the
// standard_history/1 deal entry for inputs the fixtures do not reach
// (Unicode edges, the number forms, the member types the entry reads).
// Regenerate it only for an intended change:
//
//	EB_WRITE_DEAL_PARITY_VECTORS=1 go test ./dealprofile -run TestParityVectors
//
// A case holds characters Unicode 13 (Python 3.10) already assigns, so every
// Python the package supports reads it as Go does.

const parityVectorsPath = "testdata/parity-vectors.json"

type parityNormalize struct {
	Kind       string  `json:"kind"`
	Raw        string  `json:"raw"`
	Normalized *string `json:"normalized"`
	FP         *string `json:"fp"`
}

type parityCheck struct {
	Name        string   `json:"name"`
	Record      string   `json:"record"`
	LocalValues []string `json:"local_values,omitempty"`
	// Stage is the stage that refused the record, "" for a record that passes.
	Stage string `json:"stage"`
	// Reason is, for a record the stage refuses as a case of the model reference, what it is refused for
	// ("raw phone number" or "raw email address"); the reference checker's self-test reads it.
	Reason  string `json:"reason,omitempty"`
	Payload string `json:"payload,omitempty"`
	Digest  string `json:"digest,omitempty"`
}

type parityRecord struct {
	Payload     string `json:"payload"`
	CommittedAt string `json:"committed_at"`
}

type parityResult struct {
	Result   string `json:"result"`
	Verified bool   `json:"verified"`
}

type parityHistory struct {
	Name                     string                `json:"name"`
	Records                  []parityRecord        `json:"records"`
	Results                  []parityResult        `json:"results,omitempty"`
	CounterpartyHalfVerified bool                  `json:"counterparty_half_verified,omitempty"`
	Entry                    *standardhistory.Deal `json:"entry"`
	// Error is "unpriced" for ErrUnpriced, "other" for any other refusal.
	Error string `json:"error,omitempty"`
}

// parityCard is the card standardhistory.Derive makes over deal entries
// (agent-action-capsule), canonicalized: what the Python derive_card makes of
// the same entries is the same bytes.
type parityCard struct {
	Name   string                 `json:"name"`
	AsOf   standardhistory.AsOf   `json:"as_of"`
	Policy standardhistory.Policy `json:"policy"`
	Deals  []string               `json:"deals"`
	Card   string                 `json:"card"`
}

type parityFile struct {
	Note string `json:"note"`
	// Versions are the tables the answers come from, so that a bump of one
	// that rewrites the vectors shows in their diff.
	Versions       map[string]string `json:"versions"`
	StoreSecretHex string            `json:"store_secret_hex"`
	DealID         string            `json:"deal_id"`
	Normalize      []parityNormalize `json:"normalize"`
	Check          []parityCheck     `json:"check"`
	History        []parityHistory   `json:"history"`
	Cards          []parityCard      `json:"cards"`
	MinorUnits     map[string]*int   `json:"minor_units"`
	// Referees are an adjudicator's report payload for referee names, and
	// SharedReferee's answer over pairs of copies (PROFILE.md §10).
	Referees      []parityRefereePayload `json:"referee_payloads"`
	SharedReferee []paritySharedReferee  `json:"shared_referees"`
}

// parityRefereePayload is ReportPayload over a report naming Referee: the
// payload, or Error "refused".
type parityRefereePayload struct {
	Audience string `json:"audience"`
	Referee  string `json:"referee"`
	Payload  string `json:"payload,omitempty"`
	Error    string `json:"error,omitempty"`
}

type parityCopy struct {
	Payload string `json:"payload"`
	Party   string `json:"party"`
}

// paritySharedReferee is SharedReferee's answer: the referee, or the
// RefereeError's Reason.
type paritySharedReferee struct {
	Name    string       `json:"name"`
	Copies  []parityCopy `json:"copies"`
	Referee string       `json:"referee,omitempty"`
	Reason  string       `json:"reason,omitempty"`
	Named   []string     `json:"named,omitempty"`
}

// The referee names the parity file seals: white space Go's TrimSpace and
// Python's _trim must agree on, and NFC edges (a combining accent, a
// singleton, a CJK compatibility ideograph, Hangul jamo).
var refereeNames = []string{
	"the platform", "  the platform\n", "\u00a0the platform\u3000", "\u0085the platform\u2029", "\u200bthe platform",
	"Cafe\u0301 Disputes", "Caf\u00e9 Disputes", "\u212b Arbitration", "\uf900 Court", "\u1100\u1161\u11a8", "", " \t", "THE PLATFORM",
}

func parityReferees(t *testing.T, dealID string) ([]parityRefereePayload, []paritySharedReferee) {
	const nonce = "5a0f6c1e9b2d4387a6c5e1f0b9d8c7a6e5f4d3c2b1a09f8e7d6c5b4a39281706"
	var payloads []parityRefereePayload
	sealed := map[string]string{}
	for _, audience := range []string{AudienceAdjudicator, AudienceCounterparty} {
		for _, name := range refereeNames {
			v := parityRefereePayload{Audience: audience, Referee: name}
			p, err := ReportPayload(Report{DealID: dealID, Audience: audience, Nonce: nonce, Body: map[string]any{"lines": []any{"one"}}, Referee: name})
			if err != nil {
				v.Error = "refused"
			} else {
				v.Payload = string(p)
				if audience == AudienceAdjudicator {
					sealed[name] = v.Payload
				}
			}
			payloads = append(payloads, v)
		}
	}
	keep, err := ReportPayload(Report{DealID: dealID, Audience: AudienceKeep, Nonce: nonce, Body: map[string]any{}})
	require.NoError(t, err)
	other, err := ReportPayload(Report{DealID: "deal-0000000000000001", Audience: AudienceAdjudicator, Nonce: nonce, Body: map[string]any{}, Referee: "the platform"})
	require.NoError(t, err)
	before := `{"audience":"adjudicator","deal_id":"` + dealID + `","nonce":"` + nonce + `","profile":"x-deal-v0","report":{},"type":"deal_report"}`
	with := func(member string) string { return strings.Replace(before, `"profile"`, member+`,"profile"`, 1) }
	b, s := "buyer-signing-key", "seller-signing-key"
	pairs := []struct {
		name   string
		copies []parityCopy
	}{
		{"the same referee", []parityCopy{{sealed["the platform"], b}, {sealed["  the platform\n"], s}}},
		{"the same referee, other white space", []parityCopy{{sealed["\u00a0the platform\u3000"], b}, {sealed["\u0085the platform\u2029"], s}}},
		{"a zero-width space is not white space", []parityCopy{{sealed["the platform"], b}, {sealed["\u200bthe platform"], s}}},
		{"composed and decomposed", []parityCopy{{sealed["Cafe\u0301 Disputes"], b}, {sealed["Caf\u00e9 Disputes"], s}}},
		{"case differs", []parityCopy{{sealed["the platform"], b}, {sealed["THE PLATFORM"], s}}},
		{"one copy", []parityCopy{{sealed["the platform"], b}}},
		{"three copies", []parityCopy{{sealed["the platform"], b}, {sealed["the platform"], s}, {sealed["the platform"], "c"}}},
		{"one party twice", []parityCopy{{sealed["the platform"], b}, {sealed["the platform"], b}}},
		{"a copy with no party", []parityCopy{{sealed["the platform"], b}, {sealed["the platform"], ""}}},
		{"two deals", []parityCopy{{sealed["the platform"], b}, {string(other), s}}},
		{"a copy for the user", []parityCopy{{sealed["the platform"], b}, {string(keep), s}}},
		{"a copy sealed before", []parityCopy{{before, b}, {sealed["the platform"], s}}},
		{"a null referee", []parityCopy{{sealed["the platform"], b}, {with(`"referee":null`), s}}},
		{"an empty referee", []parityCopy{{sealed["the platform"], b}, {with(`"referee":""`), s}}},
		{"a referee not a string", []parityCopy{{sealed["the platform"], b}, {with(`"referee":["the platform"]`), s}}},
		{"a member in another case", []parityCopy{{sealed["the platform"], b}, {with(`"Referee":"the platform"`), s}}},
		{"a duplicate member, the last read", []parityCopy{{sealed["the platform"], b}, {with(`"referee":"another","referee":"the platform"`), s}}},
		{"not JSON", []parityCopy{{sealed["the platform"], b}, {"{", s}}},
		{"a JSON array", []parityCopy{{sealed["the platform"], b}, {"[]", s}}},
		{"JSON null", []parityCopy{{sealed["the platform"], b}, {"null", s}}},
		{"trailing bytes", []parityCopy{{sealed["the platform"], b}, {sealed["the platform"] + " {}", s}}},
		{"a trailing brace", []parityCopy{{sealed["the platform"], b}, {sealed["the platform"] + "}", s}}},
		{"a trailing bracket", []parityCopy{{sealed["the platform"], b}, {sealed["the platform"] + " ]", s}}},
		{"a 5000-digit number in the report", []parityCopy{{sealed["the platform"], b}, {strings.Replace(sealed["the platform"], `"report":{`, `"report":{"x":`+strings.Repeat("1", 5000)+`,"y":1.5e999,`, 1), s}}},
		{"a NaN in the report", []parityCopy{{sealed["the platform"], b}, {strings.Replace(sealed["the platform"], `"report":{`, `"report":{"x":NaN,`, 1), s}}},
		{"two lone surrogates", []parityCopy{{with(`"referee":"\ud800"`), b}, {with(`"referee":"\udbff"`), s}}},
		{"not a deal report", []parityCopy{{sealed["the platform"], b}, {strings.Replace(sealed["the platform"], `"deal_report"`, `"deal_terms_result"`, 1), s}}},
		{"an audience not a string", []parityCopy{{sealed["the platform"], b}, {strings.Replace(sealed["the platform"], `"audience":"adjudicator"`, `"audience":1`, 1), s}}},
	}
	var shared []paritySharedReferee
	for _, p := range pairs {
		v := paritySharedReferee{Name: p.name, Copies: p.copies}
		copies := make([]ReportCopy, len(p.copies))
		for i, c := range p.copies {
			copies[i] = ReportCopy{Payload: []byte(c.Payload), Party: c.Party}
		}
		got, err := SharedReferee(copies...)
		var re *RefereeError
		switch {
		case err == nil:
			v.Referee = got
		case errors.As(err, &re):
			v.Reason, v.Named = re.Reason, re.Named
		default:
			t.Fatalf("%s: %v", p.name, err)
		}
		shared = append(shared, v)
	}
	return payloads, shared
}

var normalizeCases = []struct{ kind, raw string }{
	// names
	{"name", "Coastal Jet Rentals LLC"}, {"name", "The Example Company, Inc."}, {"name", "   Straße GmbH "},
	{"name", "ÉCOLE d'été"}, {"name", "école"}, {"name", "ΣΊΣΥΦΟΣ ΟΔΟΣ"}, {"name", "İstanbul Co"},
	{"name", "ǅungla"}, {"name", "ﬁnance corp"}, {"name", "A\x1cB"}, {"name", "A\u0085B C"}, {"name", "A\x0bB"},
	{"name", "---"}, {"name", "the"}, {"name", "llc inc"}, {"name", "The The Co"},
	{"name", "O'Brien & Sons, Ltd."}, {"name", "日本語 株式会社"}, {"name", "Ａｂｃ"}, {"name", "a\u00adb"}, {"name", "x_y¿z¡"},
	// Cherokee: both cases of one name fold to the capitals (CaseFolding.txt), not to each other
	{"name", "Ꭰ"}, {"name", "ꭰ"}, {"name", "ᏣᎳᎩ ᎠᏂᏴᏫᏯ"}, {"name", "ꮳꭳꭹ ꭰꮒꮄꮻꮿ"}, {"name", "Ᏸ ᏸ"},
	// phones
	{"phone", "(415) 555-0199"}, {"phone", "+1 415 555 0199 ext. 12"}, {"phone", "415-555-0199 x7"}, {"phone", "415-555-0199 #7"},
	{"phone", "1 415 555 0199"}, {"phone", "+44 20 7946 0958"}, {"phone", "+4"}, {"phone", "12345"}, {"phone", "+1234567"},
	{"phone", "+123456789012345"}, {"phone", "+1234567890123456"}, {"phone", "０１２３４５６７８９０"}, {"phone", "+٤٤٢٠٧٩٤٦٠٩٥٨"},
	{"phone", "415 555 0199 EXT 9"}, {"phone", " +1 (415) 555-0199 "}, {"phone", "415.555.0199\n"},
	// emails
	{"email", "Alice@Example.COM"}, {"email", " a@b "}, {"email", "a@@b"}, {"email", "@b"}, {"email", "a@"}, {"email", "É@É.fr"},
	{"email", "é@x.org"}, {"email", "ΑΣ@x.org"}, {"email", "İ@x.org"}, {"email", "a @b.c"},
	// relay addresses
	{"relay_address", " Relay-ABC@Privaterelay.Example "}, {"relay_address", "İ"}, {"relay_address", "ΑΣ "}, {"relay_address", ""},
	// profile ids
	{"profile_id", " Pr-1 "}, {"profile_id", "é"}, {"profile_id", "   "}, {"profile_id", ""}, {"profile_id", "\x1cA\x1c"},
	// payees route by shape
	{"payee", "Alice@Example.com"}, {"payee", "+1 (415) 555-0199"}, {"payee", "415-555-0199"}, {"payee", "Coastal Jet Rentals LLC"},
	{"payee", "  1234567  "}, {"payee", "12-34"}, {"payee", "+٤٤٢٠٧٩٤٦٠٩٥٨"}, {"payee", "1234567 "},
	// domains
	{"domain", "https://www.Example.COM/path?x=1#f"}, {"domain", "user:pw@shop.example.co.uk:8080"}, {"domain", "a.b.c.example.com."},
	{"domain", "example.com..."}, {"domain", "münchen.de"}, {"domain", "xn--mnchen-3ya.de"}, {"domain", "WWW.XN--MNCHEN-3YA.DE"},
	{"domain", "faß.de"}, {"domain", "www.bücher.example"}, {"domain", "例え.jp"}, {"domain", "www.例え.テスト.jp"}, {"domain", "ex.ample"},
	{"domain", "foo.github.io"}, {"domain", "a.b.kobe.jp"}, {"domain", "city.kobe.jp"}, {"domain", "www.city.kobe.jp"},
	{"domain", "uk.com"}, {"domain", "com"}, {"domain", "localhost"}, {"domain", "192.0.2.1"}, {"domain", "a.cromulent"},
	{"domain", "a..b.com"}, {"domain", ".a.com"}, {"domain", "a_b.com"}, {"domain", "ab--c.com"}, {"domain", "a--b.com"},
	{"domain", "-a.com"}, {"domain", "a-.com"}, {"domain", "xn--.com"}, {"domain", "xn--a.com"}, {"domain", "xn--a-.com"},
	{"domain", "xn--zca.com"}, {"domain", "xn--ls8h.la"}, {"domain", "💩.la"}, {"domain", "ａｂｃ.ｃｏｍ"}, {"domain", "a。b。com"},
	{"domain", "ab\u00ad.com"}, {"domain", "́a.com"}, {"domain", "a\u200db.com"}, {"domain", "ab\u200c.com"},
	{"domain", "אבג.example"}, {"domain", "אבג1.example"}, {"domain", "a.אבג.example"}, {"domain", "ß.com"}, {"domain", "ς.com"},
	{"domain", "ﬁ.com"}, {"domain", "a b.com"}, {"domain", "x@y@z.com"}, {"domain", "http://"}, {"domain", ""},
	{"domain", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.example.com"},
	{"domain", "1a.שלום.co.il"}, {"domain", "www.1a.שלום.com"}, {"domain", "שלום.1a.com"}, {"domain", "a.שלום.com"}, {"domain", "xn--ls8héa-.example"},
	{"domain", "xn--zcaé-.com"}, {"domain", "x.xn--o1ach.xn--с-btb8b"}, {"domain", "x.xn--o1ach.xn--90a3ac"}, {"domain", "[::1]"}, {"domain", "a.b/c@d.example"},
	// an xn-- label maps the part before its last hyphen with UTS46 (the Hebrew case is the #295 regression)
	{"domain", "xn--ﬁcaé-.com"}, {"domain", "xn--µcaé-.com"}, {"domain", "xn--שלום-.com"}, {"domain", "xn--zcaé-。com"},
	// a kind outside the closed set
	{"nickname", "x"},
}

// checkTexts are the strings the personal-data and wording scans read.
var checkTexts = []string{
	"hello", "call 415 555 0199", "call 4155550199", "call +1 (415) 555-0199", "call +١٢١٢٥٥٥٠١٢٣", "a 123456 b", "a 1234567 b",
	"1-2-3-4-5-6-7", "7 4 5 5 5 0 1", "7\x1c4\x1c5\x1c5\x1c5\x1c0\x1c1", "a@b.co", "a@b", "a @ b.co",
	"a@b.c o", "x y@z.co", "contact me: ALICE@EXAMPLE.ORG!", "deal-0123456789abcdef", "deal-0123456789abcdef\n",
	"deal-0123456789abcdef\n\n", "sale-ff", "0123456789abcdef", "0123456789abcde", "0123456789ABCDEF", "2026-10-06", "2026-10-06\n",
	"2026-10-06T09:00:00Z", "٢٠٢٦-١٠-٠٦", "2026-10-06T09:00:00", "acme/tool/1.2.3", "acme/tool/1.2", "acme/tool/١.٢.٣",
	"This is a scam", "A Scammer!", "scam-free", "Scamp", "scamming", "FRAUDULENT", "fraud\u00adster", "rating: 5", "ratings", "reputation",
	"Blacklist", "block list", "trustworthiness", "trustworthy", "ſcam", "ſcore", "İscam", "Kscam", "SCORE",
	"the city of Boston", "Ünïcödé text ok",
}

var checkLocalValues = [][]string{nil, {"Alice Example"}, {"alice example", ""}, {"STRASSE"}, {"straße"}, {"İ"}, {"ǆ"}}

func parityRecordText(s string) string {
	raw, _ := json.Marshal(s)
	return `{"x-deal-v0":{"canonicalization":"jcs"},"body":{"text":` + string(raw) + `}}`
}

// hexDigestCase is a string holding a digest, and what the personal_data stage
// says of it: refused with the reason, or "" for a string the scan passes. The
// string is a member value, or with member a member name.
type hexDigestCase struct {
	name, text, reason string
	local              []string
	member             bool
}

func (c hexDigestCase) record() string {
	if !c.member {
		return parityRecordText(c.text)
	}
	raw, _ := json.Marshal(c.text)
	return `{"x-deal-v0":{"canonicalization":"jcs"},"body":{` + string(raw) + `:1}}`
}

// hexDigestCases are the cases of the sha256 digest the phone scan skips
// (PROFILE.md section 8). The names start "a hex digest: ", which is how
// check_profile.py selects them.
func hexDigestCases() []hexDigestCase {
	// 64 hex digits, ten of them in a row: a phone number to the scan if read.
	h := strings.Repeat("a", 28) + "5550102044" + strings.Repeat("b", 26)
	lead := "5550102044" + strings.Repeat("c", 54)
	plain := strings.Repeat("a", 64)
	const phone, email, local = "raw phone number", "raw email address", "raw local-store identifier"
	cases := []hexDigestCase{
		{name: "sha256:", text: "sha256:" + h},
		{name: "sha256-", text: "sha256-" + h},
		{name: "a model name", text: "local-gguf/sha256-" + h},
		{name: "a member name", text: "sha256:" + h, member: true},
		{name: "a phone in a member name beside it", text: "555-0100 sha256:" + h, reason: phone, member: true},
		{name: "digits straight after the prefix", text: "sha256-" + lead},
		{name: "two digests, the second after a letter", text: "sha256:" + h + " xsha256:" + h},
		{name: "63 hex digits", text: "sha256:" + h[:63], reason: phone},
		{name: "65 hex digits", text: "sha256:" + h + "b", reason: phone},
		{name: "upper case hex", text: "sha256:" + strings.ToUpper(h), reason: phone},
		{name: "an upper case digit after 64", text: "sha256:" + h + "A", reason: phone},
		{name: "digits either side of one", text: "1234 sha256:" + plain + " 5678"},
		{name: "another algorithm", text: "sha512:" + h, reason: phone},
		{name: "no prefix, in text", text: "hash " + h, reason: phone},
		{name: "a phone before it", text: "call 555-0100 sha256:" + h, reason: phone},
		{name: "a phone after it", text: "sha256:" + h + " call 555-0100", reason: phone},
		{name: "a phone glued to it", text: "sha256:" + plain + "555-0100", reason: phone},
		{name: "a phone joined to it", text: "sha256:" + plain + "-555-0100", reason: phone},
		{name: "an email beside it", text: "sha256:" + h + " a@b.co", reason: email},
		{name: "a local value inside it", text: "sha256:" + h, reason: local, local: []string{"5550102044"}},
	}
	for i := range cases {
		cases[i].name = "a hex digest: " + cases[i].name
	}
	return cases
}

func parityChecks(t *testing.T) []parityCheck {
	fixture, err := os.ReadFile("x-deal-v0/fixtures/positive/01-baseline.json")
	require.NoError(t, err)
	var fx struct {
		Record json.RawMessage `json:"record"`
	}
	require.NoError(t, json.Unmarshal(fixture, &fx))
	baseline := string(fx.Record)
	payFixture, err := os.ReadFile("x-deal-v0/fixtures/positive/13-check-pay.json")
	require.NoError(t, err)
	var pfx struct {
		Record map[string]any `json:"record"`
	}
	require.NoError(t, json.Unmarshal(payFixture, &pfx))
	var baselineMap map[string]any
	require.NoError(t, json.Unmarshal(fx.Record, &baselineMap))
	unpostFixture, err := os.ReadFile("x-deal-v0/fixtures/positive-sale-unpost/09-sale-unpost.json")
	require.NoError(t, err)
	var ufx struct {
		Record map[string]any `json:"record"`
	}
	require.NoError(t, json.Unmarshal(unpostFixture, &ufx))
	// unpost is the sale_unpost fixture with one member set: the schema's
	// patterns as Go's validator (RE2) reads them (evidencebook#546). RE2's
	// \s is [\t\n\f\r ] and its $ the end of the text.
	unpost := func(block bool, member, value string) string {
		c := maps.Clone(ufx.Record)
		part := "body"
		if block {
			part = "x-deal-v0"
		}
		m := maps.Clone(c[part].(map[string]any))
		m[member] = value
		c[part] = m
		out, err := json.Marshal(c)
		require.NoError(t, err)
		return string(out)
	}
	// typed is a positive typed fixture with one member set at path: the
	// typed record schemas and the record-common definitions their $refs
	// resolve to, whose patterns Go's validator also reads as RE2
	// (evidencebook#548).
	typed := func(file string, value any, path ...string) string {
		raw, err := os.ReadFile("x-deal-v0/fixtures/positive-typed/" + file)
		require.NoError(t, err)
		var f struct {
			Record map[string]any `json:"record"`
		}
		require.NoError(t, json.Unmarshal(raw, &f))
		m := f.Record
		for _, k := range path[:len(path)-1] {
			next, ok := m[k].(map[string]any)
			if !ok {
				next = map[string]any{}
				m[k] = next
			}
			m = next
		}
		m[path[len(path)-1]] = value
		out, err := json.Marshal(f.Record)
		require.NoError(t, err)
		return string(out)
	}
	// post is a proposed action's body posting a listing to platform: the
	// schema requires action "post" for a posting.
	post := func(platform string) map[string]any {
		return map[string]any{"action": "post",
			"posting": map[string]any{"text_commitment": strings.Repeat("a", 64), "classes": []any{}, "platform": platform}}
	}
	withClass := func(rec map[string]any, class any) string {
		c := maps.Clone(rec)
		c["counterparty_class"] = class
		out, err := json.Marshal(c)
		require.NoError(t, err)
		return string(out)
	}

	records := []struct{ name, text string }{
		{"a positive fixture as written", baseline},
		{"a pay check with a counterparty_class", withClass(pfx.Record, "shop_preauth")},
		{"a counterparty_class not one of the three", withClass(pfx.Record, "shop")},
		{"a counterparty_class that is not a string", withClass(pfx.Record, 1)},
		{"a counterparty_class on a baseline", withClass(baselineMap, "shop_preauth")},
		{"no block", `[1]`}, {"not an object", `"x"`}, {"a null block", `{"x-deal-v0":null,"body":{}}`},
		{"another canonicalization", `{"x-deal-v0":{"canonicalization":"jcs-n"},"body":{}}`},
		{"canonicalization is a number", `{"x-deal-v0":{"canonicalization":5},"body":{}}`},
		{"canonicalization is missing", `{"x-deal-v0":{},"body":{}}`},
		{"a float", `{"x-deal-v0":{"canonicalization":"jcs","seq":1.5},"body":{}}`},
		{"a whole float", `{"x-deal-v0":{"canonicalization":"jcs","seq":1.0},"body":{}}`},
		{"an exponent", `{"x-deal-v0":{"canonicalization":"jcs","seq":1e2},"body":{}}`},
		{"a negative zero", `{"x-deal-v0":{"canonicalization":"jcs","seq":-0},"body":{}}`},
		{"the largest safe integer", `{"x-deal-v0":{"canonicalization":"jcs","seq":9007199254740991},"body":{}}`},
		{"an unsafe integer", `{"x-deal-v0":{"canonicalization":"jcs","seq":9007199254740992},"body":{}}`},
		{"a huge integer", `{"x-deal-v0":{"canonicalization":"jcs","seq":12345678901234567890123},"body":{}}`},
		{"a lone surrogate", `{"x-deal-v0":{"canonicalization":"jcs"},"body":{"text":"\ud800"}}`},
		{"a low surrogate first", `{"x-deal-v0":{"canonicalization":"jcs"},"body":{"text":"\udc00x"}}`},
		{"a surrogate then a letter", `{"x-deal-v0":{"canonicalization":"jcs"},"body":{"text":"\ud800A"}}`},
		{"a surrogate pair", `{"x-deal-v0":{"canonicalization":"jcs"},"body":{"text":"😀"}}`},
		{"an escaped backslash before a u", `{"x-deal-v0":{"canonicalization":"jcs"},"body":{"text":"\\ud800"}}`},
		{"a lone surrogate in a member name", `{"x-deal-v0":{"canonicalization":"jcs"},"body":{"\ud800":1}}`},
		{"an unsafe integer beside a phone", `{"x-deal-v0":{"canonicalization":"jcs","seq":9007199254740993},"body":{"text":"call 415 555 0199"}}`},
		{"off the schema", `{"x-deal-v0":{"canonicalization":"jcs"},"body":{}}`},
		{"an unknown typed record", `{"type":"payment/v0","canonicalization":"jcs"}`},
		{"a typed record without a body", `{"type":"task-authority/v0","canonicalization":"jcs"}`},
		{"a typed type that is not a string", `{"type":5,"canonicalization":"jcs"}`},
		{"a date in text: 2 nights from 2026-12-10", `{"x-deal-v0":{"canonicalization":"jcs"},"body":{"text":"2 nights from 2026-12-10"}}`},
		{"a date in text: from 2026-12-10.", `{"x-deal-v0":{"canonicalization":"jcs"},"body":{"text":"from 2026-12-10."}}`},
		{"a date in text: (2026-12-10)", `{"x-deal-v0":{"canonicalization":"jcs"},"body":{"text":"(2026-12-10)"}}`},
		{"a date in text: 2026-12-10 2026-12-12", `{"x-deal-v0":{"canonicalization":"jcs"},"body":{"text":"2026-12-10 2026-12-12"}}`},
		{"a date in text: call 555-0100 on 2026-12-10", `{"x-deal-v0":{"canonicalization":"jcs"},"body":{"text":"call 555-0100 on 2026-12-10"}}`},
		{"a date in text: +1 202 2026-12-10", `{"x-deal-v0":{"canonicalization":"jcs"},"body":{"text":"+1 202 2026-12-10"}}`},
		{"a date in text: 555 2026-12-10", `{"x-deal-v0":{"canonicalization":"jcs"},"body":{"text":"555 2026-12-10"}}`},
		{"a date in text: +1 202-2026-12-10", `{"x-deal-v0":{"canonicalization":"jcs"},"body":{"text":"+1 202-2026-12-10"}}`},
		{"a date in text: 12026-12-10", `{"x-deal-v0":{"canonicalization":"jcs"},"body":{"text":"12026-12-10"}}`},
		{"a date in text: 2026-12-10 14:00", `{"x-deal-v0":{"canonicalization":"jcs"},"body":{"text":"2026-12-10 14:00"}}`},
		{"a date in text: 2026-12-10T10:00:00Z in text", `{"x-deal-v0":{"canonicalization":"jcs"},"body":{"text":"2026-12-10T10:00:00Z in text"}}`},
		{"a date in text: ２０２６-１２-１０ stay", `{"x-deal-v0":{"canonicalization":"jcs"},"body":{"text":"２０２６-１２-１０ stay"}}`},
		{"a phone in a member name", `{"x-deal-v0":{"canonicalization":"jcs"},"body":{"call 415 555 0199":1}}`},
		{"a grading word in a member name", `{"x-deal-v0":{"canonicalization":"jcs"},"body":{"a scam":1}}`},
		{"a phone and an email", `{"x-deal-v0":{"canonicalization":"jcs"},"body":{"b":"a@b.co","a":"415 555 0199"}}`},
		{"members in other orders", `{"body":{"b":1,"a":2},"x-deal-v0":{"seq":3,"canonicalization":"jcs"}}`},
		{"keys that sort by UTF-16 code unit", `{"x-deal-v0":{"canonicalization":"jcs"},"body":{"😀":1,"～":2,"ö":3}}`},
		{"duplicate members", `{"x-deal-v0":{"canonicalization":"jcs"},"x-deal-v0":{"canonicalization":"jcs-n"},"body":{}}`},
		{"white space around the text", " \n" + baseline + "\n "},
		{"a pattern's $ before a final newline (at)", unpost(true, "at", "2026-10-06T08:00:00Z\n")},
		{"a pattern's $ before a final newline (deal_id)", unpost(true, "deal_id", "sale-3c9e1a7b5d2f8064\n")},
		{"a pattern's \\s: a no-break space, not RE2 white space", unpost(false, "platform", "shop\u00a0x.example")},
		{"a pattern's \\s: a vertical tab, not RE2 white space", unpost(false, "platform", "a\vb.example")},
		{"a pattern's \\s: a tab, RE2 white space", unpost(false, "platform", "a\tb.example")},
		{"a pattern's $ before a final newline (typed chain_id)", typed("02-task-authority.json", "deal-7a1e5c0d9b2f4e68\n", "chain_id")},
		{"a pattern's $ before a final newline (typed at, from record-common)", typed("02-task-authority.json", "2026-10-06T09:02:00Z\n", "at")},
		{"a pattern's \\s: a typed posting platform as written", typed("05-proposed-action.json", post("shop.example"), "body")},
		{"a pattern's \\s: a typed posting platform with a no-break space", typed("05-proposed-action.json", post("shop\u00a0x.example"), "body")},
		{"a pattern's \\s: a typed posting platform with a tab", typed("05-proposed-action.json", post("shop\tx.example"), "body")},
	}
	var out []parityCheck
	add := func(name, text string, local []string) {
		c := parityCheck{Name: name, Record: text, LocalValues: local}
		payload, digest, err := Encode([]byte(text), local)
		var se *StageError
		switch {
		case err == nil:
			c.Payload, c.Digest = string(payload), digest
		case errors.As(err, &se):
			c.Stage = se.Stage
		default:
			c.Stage = "error"
		}
		out = append(out, c)
	}
	for _, r := range records {
		add(r.name, r.text, nil)
	}
	for _, c := range hexDigestCases() {
		add(c.name, c.record(), c.local)
	}
	for _, c := range modelRefCases() {
		add(c.name, c.record(), c.local)
		out[len(out)-1].Reason = c.reason
	}
	for _, s := range checkTexts {
		add("text "+fmt.Sprintf("%q", s), parityRecordText(s), nil)
	}
	for _, local := range checkLocalValues {
		add(fmt.Sprintf("local values %q", local), parityRecordText("Alice Example is in the STRASSE, ǅ İx"), local)
	}
	return out
}

// modelRefCases are the cases of the model reference the email scan skips
// (PROFILE.md section 8). The names start "a model ref: ", which is how
// check_profile.py selects them. A hexDigestCase carries the text, the reason
// the scan refuses it with ("" for a string it passes) and whether it is a
// member name.
func modelRefCases() []hexDigestCase {
	const phone, email = "raw phone number", "raw email address"
	const qwen = "Qwen/Qwen2.5-0.5B-Instruct-GGUF@9217f5db/qwen2.5-0.5b-instruct-q4_k_m.gguf"
	cases := []hexDigestCase{
		{name: "the issue's reference", text: qwen},
		{name: "a member name", text: qwen, member: true},
		{name: "a nested path", text: "org/m@main/sub/dir/model.gguf"},
		{name: "a revision with _ and -", text: "m@v_1-rc/model.bin"},
		{name: "two references", text: qwen + " and " + qwen},
		{name: "a control separator after it", text: "m@rev/f.ext\x1cx"},
		{name: "a U+001C separator before a path", text: "m@rev/f.ext\x1c/sub"},
		{name: "a U+00A0 separator before a path", text: "m@rev/f.ext\u00a0/sub"},
		{name: "a U+2028 separator before a path", text: "m@rev/f.ext\u2028/sub"},
		{name: "an email after it", text: qwen + " a@b.co", reason: email},
		{name: "an email before it", text: "a@b.co " + qwen, reason: email},
		{name: "an email after it past U+00A0", text: "m@rev/f.ext\u00a0a@b.co", reason: email},
		{name: "an email before it past U+2028", text: "a@b.co\u2028m@rev/f.ext", reason: email},
		{name: "an email joined to it", text: "m@rev/f.ext@c.com", reason: email},
		{name: "an email after a second at sign", text: "x@abc/y.z@c.com", reason: email},
		{name: "a dotted revision", text: "a@gmail.com/x.y", reason: email},
		{name: "no dot before the slash is no address", text: "john@example/x.y"},
		{name: "a plain email", text: "a@b.co", reason: email},
		{name: "an email with a trailing slash", text: "a@b.co/", reason: email},
		{name: "a trailing slash", text: "m@rev/f.ext/", reason: email},
		{name: "a path below the file", text: "m@rev/f.ext/sub", reason: email},
		{name: "an empty segment", text: "m@rev//f.ext", reason: email},
		{name: "no text before the dot", text: "m@rev/.gguf", reason: email},
		{name: "an all-digit revision is no phone", text: "m@12345678/f.ext"},
		{name: "digits in the revision are no phone", text: "m@rev12345678/f.ext"},
		{name: "digits in the file are no phone", text: "m@rev/12345678.gguf"},
		{name: "a 40 hex revision with a digit run", text: "m@5550102044aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/f.gguf"},
		{name: "a phone before it", text: "call 555-0100 m@rev/f.ext", reason: phone},
		{name: "a phone after it", text: "m@rev/f.ext call 555-0100", reason: phone},
		{name: "a phone glued to the file by plus and brackets", text: "m@rev/model.gguf+1(202)555-0147", reason: phone},
		{name: "a phone starting inside the file and running past it", text: "m@rev/model.gguf202-555 0147", reason: phone},
		{name: "a non-ASCII file name is no model reference", text: "m@rev/café.gguf", reason: email},
		{name: "an invalid revision that a digest hides", text: "m@sha256:" + strings.Repeat("a", 64) + "/202-555-0147.gguf", reason: phone},
		{name: "a trailing comma is no model reference", text: "m@rev/f.ext,", reason: email},
		{name: "a query is no model reference", text: "m@rev/f.ext?x=1", reason: email},
		{name: "a phone in the part before the at sign", text: "m12345678@rev/f.ext", reason: phone},
		{name: "a phone joined after the path", text: "m@rev/f.ext/555-0100", reason: phone},
		{name: "digits in a path that is no model reference", text: "m@5550102044/f", reason: phone},
		{name: "an empty revision", text: "m@/f.ext", reason: email},
	}
	for i := range cases {
		cases[i].name = "a model ref: " + cases[i].name
	}
	return cases
}

// TestModelRefScan states the answers the parity vectors hold for the model
// reference cases, so regenerating them cannot bless a wrong scan.
func TestModelRefScan(t *testing.T) {
	for _, c := range modelRefCases() {
		_, _, err := Encode([]byte(c.record()), c.local)
		var se *StageError
		require.ErrorAs(t, err, &se, c.name)
		if c.reason == "" {
			// Past the scans: the bare record is then refused by the schema.
			assert.Equal(t, StageSchema, se.Stage, "%s: %v", c.name, err)
			continue
		}
		assert.Equal(t, StagePersonalData, se.Stage, "%s: %v", c.name, err)
		assert.Contains(t, se.Detail, c.reason, c.name)
	}
}

// TestHexDigestScan states the answers the parity vectors hold for the digest
// cases, so regenerating them cannot bless a wrong scan.
func TestHexDigestScan(t *testing.T) {
	for _, c := range hexDigestCases() {
		_, _, err := Encode([]byte(c.record()), c.local)
		var se *StageError
		require.ErrorAs(t, err, &se, c.name)
		if c.reason == "" {
			// Past the scans: the bare record is then refused by the schema.
			assert.Equal(t, StageSchema, se.Stage, "%s: %v", c.name, err)
			continue
		}
		assert.Equal(t, StagePersonalData, se.Stage, "%s: %v", c.name, err)
		assert.Contains(t, se.Detail, c.reason, c.name)
	}
}

func parityHistories(t *testing.T) []parityHistory {
	var out []parityHistory
	add := func(name string, records []HistoryRecord, results []HistoryResult, half bool) {
		h := parityHistory{Name: name, CounterpartyHalfVerified: half}
		for _, r := range records {
			h.Records = append(h.Records, parityRecord{Payload: string(r.Payload), CommittedAt: r.CommittedAt.Format(time.RFC3339Nano)})
		}
		for _, r := range results {
			h.Results = append(h.Results, parityResult{Result: string(r.Result), Verified: r.Verified})
		}
		deal, ok, err := StandardHistoryDeal(HistoryInput{Records: records, Results: results, CounterpartyHalfVerified: half})
		switch {
		case errors.Is(err, ErrUnpriced):
			h.Error = "unpriced"
		case err != nil:
			h.Error = "other"
		case ok:
			h.Entry = &deal
		}
		out = append(out, h)
	}
	typed := fixtureHistory(t, "positive-typed")
	add("a typed deal", typed, nil, false)
	add("a typed deal stamped by both", typed, nil, true)
	resultsCases := map[string][]HistoryResult{
		"held": {result(true, "met", "met")}, "a claim not met": {result(true, "met", "not_met")}, "met and undecided": {result(true, "met", "undecided")},
		"no claim": {result(true)}, "the newest counts": {result(true, "not_met"), result(true, "met")}, "unverified": {result(false, "met")},
		"skips the unverified": {result(true, "met"), result(false, "not_met")}, "unreadable": {{Result: []byte("{"), Verified: true}},
		"claims is null": {{Result: []byte(`{"claims":null}`), Verified: true}}, "a claim of the wrong type": {{Result: []byte(`{"claims":[{"verdict":5}]}`), Verified: true}},
		"a claim that is not an object": {{Result: []byte(`{"claims":[1]}`), Verified: true}}, "a null claim": {{Result: []byte(`{"claims":[null,{"verdict":"met"}]}`), Verified: true}},
		"claims is an object": {{Result: []byte(`{"claims":{}}`), Verified: true}}, "not an object": {{Result: []byte(`[]`), Verified: true}},
		"a float in a claim": {{Result: []byte(`{"claims":[{"verdict":"met","n":1.5}]}`), Verified: true}},
	}
	for _, name := range slices.Sorted(maps.Keys(resultsCases)) {
		add("typed results: "+name, typed, resultsCases[name], false)
	}
	var cut []HistoryRecord
	for i, r := range typed {
		if i != 4 {
			cut = append(cut, r)
		}
	}
	add("a typed deal without its proposal", cut, nil, false)
	for _, dir := range []string{"positive", "positive-typed-seller", "positive-sale"} {
		add("not a deal: "+dir, fixtureHistory(t, dir), nil, false)
	}
	add("no records", nil, nil, false)
	add("a record that is not JSON", []HistoryRecord{{Payload: []byte("not json"), CommittedAt: historyStart}}, nil, false)
	add("a null record", []HistoryRecord{{Payload: []byte("null"), CommittedAt: historyStart}}, nil, false)
	withNull := append([]HistoryRecord{{Payload: []byte("null"), CommittedAt: historyStart}}, typed...)
	add("a typed deal after a null record", withNull, nil, false)
	add("a record that is an array", []HistoryRecord{{Payload: []byte("[]"), CommittedAt: historyStart}}, nil, false)
	add("a block of the wrong type", []HistoryRecord{{Payload: []byte(`{"x-deal-v0":5}`), CommittedAt: historyStart}}, nil, false)
	add("a deal id of the wrong type", []HistoryRecord{{Payload: []byte(`{"x-deal-v0":{"deal_id":5,"record_type":"baseline"},"body":{}}`), CommittedAt: historyStart}}, nil, false)
	add("a ref member of the wrong type", []HistoryRecord{{Payload: []byte(`{"type":"x","refs":[{"rel":"a","digest":"d","type":5}]}`), CommittedAt: historyStart}}, nil, false)
	add("a block ref member of the wrong type", []HistoryRecord{{Payload: []byte(`{"x-deal-v0":{"record_type":"note","deal_id":"d","refs":[{"rel":"a","digest_alg":7}]}}`), CommittedAt: historyStart}}, nil, false)
	add("a byte order mark", []HistoryRecord{{Payload: []byte("\ufeff{\"type\":\"x\"}"), CommittedAt: historyStart}}, nil, false)
	add("a record with a float", []HistoryRecord{{Payload: []byte(`{"x-deal-v0":{"deal_id":"deal-0123456789abcdef","record_type":"baseline"},"body":{"n":1.5}}`), CommittedAt: historyStart}}, nil, false)
	add("a report passed over", []HistoryRecord{{Payload: []byte(`{"type":"deal_report","profile":"x-deal-v0"}`), CommittedAt: historyStart}}, nil, false)

	// An amount_minor of the wrong type (a string, a boolean, an array) is
	// unpriced, as the profile's schema would refuse it (checkCases below). A
	// fraction never gets that far: a record with a float is refused earlier.
	commit := map[string]any{"action": "commit", "amount_minor": 100, "currency": "USD"}
	for _, role := range []string{"", "seller", "buyer", "other"} {
		add("classic role "+role, classicDeal(t, role, commit).records, nil, false)
	}
	for _, c := range []string{"USD", "JPY", "KWD", "CLF", "XAU", "ZZZ", "usd", "", "XCG", "ANG", "BTC"} {
		add("classic currency "+c, classicDeal(t, "", map[string]any{"action": "commit", "amount_minor": 1500, "currency": c}).records, nil, false)
	}
	checkCases := map[string]map[string]any{
		"no amount": {"action": "commit", "currency": "USD"}, "no currency": {"action": "commit", "amount_minor": 100},
		"a negative amount": {"action": "commit", "amount_minor": -1, "currency": "USD"}, "a zero amount": {"action": "commit", "amount_minor": 0, "currency": "USD"},
		"a null amount":      {"action": "commit", "amount_minor": nil, "currency": "USD"},
		"a huge amount":      {"action": "commit", "amount_minor": int64(9007199254740991), "currency": "USD"},
		"a string amount":    {"action": "commit", "amount_minor": "100", "currency": "USD"},
		"a boolean amount":   {"action": "commit", "amount_minor": true, "currency": "USD"},
		"an array amount":    {"action": "commit", "amount_minor": []int{1}, "currency": "USD"},
		"a numeric currency": {"action": "commit", "amount_minor": 100, "currency": 5},
	}
	for _, name := range slices.Sorted(maps.Keys(checkCases)) {
		add("classic check: "+name, classicDeal(t, "", checkCases[name]).records, nil, false)
	}
	pay := classicDeal(t, "", map[string]any{"action": "pay", "amount_minor": 100, "currency": "USD"})
	add("classic pay", pay.records, nil, false)
	payCheck := map[string]any{"action": "pay", "amount_minor": 100, "currency": "USD"}
	classCases := map[string]struct {
		check map[string]any
		top   map[string]map[string]any
	}{
		"person_agent":         {payCheck, map[string]map[string]any{"check": {"counterparty_class": "person_agent"}}},
		"business_agent":       {payCheck, map[string]map[string]any{"check": {"counterparty_class": "business_agent"}}},
		"shop_preauth":         {payCheck, map[string]map[string]any{"check": {"counterparty_class": "shop_preauth"}}},
		"an unknown value":     {payCheck, map[string]map[string]any{"check": {"counterparty_class": "shop"}}},
		"a number":             {payCheck, map[string]map[string]any{"check": {"counterparty_class": 1}}},
		"a null":               {payCheck, map[string]map[string]any{"check": {"counterparty_class": nil}}},
		"an empty string":      {payCheck, map[string]map[string]any{"check": {"counterparty_class": ""}}},
		"on a commit check":    {commit, map[string]map[string]any{"check": {"counterparty_class": "shop_preauth"}}},
		"on an action record":  {payCheck, map[string]map[string]any{"action": {"counterparty_class": "shop_preauth"}}},
		"on two records":       {payCheck, map[string]map[string]any{"check": {"counterparty_class": "shop_preauth"}, "action": {"counterparty_class": "shop_preauth"}}},
		"two records, one bad": {payCheck, map[string]map[string]any{"check": {"counterparty_class": "shop_preauth"}, "action": {"counterparty_class": 1}}},
	}
	for _, name := range slices.Sorted(maps.Keys(classCases)) {
		tc := classCases[name]
		add("counterparty_class: "+name, rebuildClassic(t, tc.check, tc.top).records, nil, false)
	}
	{
		c := classicDeal(t, "", commit)
		c.records[len(c.records)-1].CommittedAt = time.Date(2026, 10, 6, 12, 0, 30, 123456000, time.UTC)
		add("agreed within a minute", c.records, nil, false)
		c.records[len(c.records)-1].CommittedAt = time.Date(2026, 10, 6, 12, 0, 30, 0, time.FixedZone("x", 3600))
		add("agreed in another zone", c.records, nil, false)
	}
	happenedCases := map[string]struct {
		outcomeType string
		closes      []string
	}{
		"received then open": {TypeOutcome, []string{"received", ""}}, "received then not received": {TypeOutcome, []string{"received", "not_received"}},
		"typed received": {TypeActionOutcome, []string{"received"}}, "only open": {TypeOutcome, []string{""}},
		"not received then received": {TypeOutcome, []string{"not_received", "received"}},
	}
	for _, name := range slices.Sorted(maps.Keys(happenedCases)) {
		tc := happenedCases[name]
		c := classicDeal(t, "", commit)
		for i, status := range tc.closes {
			if status == "" {
				c.add(fmt.Sprintf("close%d", i), TypeClose, nil, map[string]any{"outcome": "open"})
				continue
			}
			o := fmt.Sprintf("outcome%d", i)
			c.add(o, tc.outcomeType, nil, map[string]any{"status": status, "outcome": "completed"})
			c.add(fmt.Sprintf("close%d", i), TypeClose, map[string]string{"outcome": o}, map[string]any{"outcome": "completed"})
		}
		add("happened: "+name, c.records, nil, false)
	}
	{
		c := classicDeal(t, "seller", map[string]any{"action": "commit", "amount_minor": 1500, "currency": "JPY"})
		c.add("outcome", TypeOutcome, nil, map[string]any{"status": "received", "outcome": "completed"})
		c.records = append(c.records, HistoryRecord{Payload: []byte(`{"type":"deal_report","profile":"x-deal-v0","deal_id":"deal-0123456789abcdef"}`), CommittedAt: historyStart.Add(10 * time.Hour)})
		c.add("close", TypeClose, map[string]string{"outcome": "outcome"}, map[string]any{"outcome": "completed"})
		add("a seller's received close", c.records, []HistoryResult{result(true, "met")}, false)
	}
	// TEMPORARY (evidencebook#462): the owner's outcome_note, on the close, on
	// no close, and saying another outcome.
	for _, nc := range []struct {
		name, confirms, outcome string
	}{{"on the close", "close", "did_not_hold"}, {"on no close", "outcome", "did_not_hold"}, {"saying held", "close", "held"}} {
		c := classicDeal(t, "seller", map[string]any{"action": "commit", "amount_minor": 1500, "currency": "USD"})
		c.add("outcome", TypeOutcome, nil, map[string]any{"status": "not_received", "outcome": "mismatch"})
		c.add("close", TypeClose, map[string]string{"outcome": "outcome"}, map[string]any{"outcome": "mismatch"})
		c.add("note", TypeOutcomeNote, map[string]string{"confirms": nc.confirms}, map[string]any{"outcome": nc.outcome, "reason": "dispute_lost"})
		add("outcome_note "+nc.name, c.records, []HistoryResult{result(true, "met")}, false)
	}
	return out
}

func parityCards(t *testing.T, histories []parityHistory) []parityCard {
	var entries []standardhistory.Deal
	for _, h := range histories {
		if h.Entry != nil {
			entries = append(entries, *h.Entry)
		}
	}
	require.NotEmpty(t, entries)
	var out []parityCard
	for _, tc := range []struct {
		name       string
		anchorTime string
		window     standardhistory.Window
		deals      []standardhistory.Deal
	}{
		{"every entry, all time", "2026-10-31T00:00:00Z", standardhistory.Window{All: true}, entries},
		{"every entry, three months", "2026-10-31T00:00:00Z", standardhistory.Window{Months: 3}, entries},
		{"every entry, an early anchor", "2026-10-06T12:00:30Z", standardhistory.Window{All: true}, entries},
		{"one entry", "2026-10-31T00:00:00Z", standardhistory.Window{Months: 12}, entries[:1]},
		{"no entry", "2026-10-31T00:00:00Z", standardhistory.Window{All: true}, nil},
	} {
		c := parityCard{
			Name:   tc.name,
			AsOf:   standardhistory.AsOf{Anchor: strings.Repeat("ab", 32), AnchorTime: tc.anchorTime, FirstCheckpointTime: "2026-09-30T08:00:00Z"},
			Policy: standardhistory.Policy{Digest: strings.Repeat("cd", 32), Window: tc.window},
		}
		for _, d := range tc.deals {
			raw, err := json.Marshal(d)
			require.NoError(t, err)
			c.Deals = append(c.Deals, string(raw))
		}
		card, err := standardhistory.Derive("person", "holder", c.AsOf, c.Policy, tc.deals)
		require.NoError(t, err)
		doc, err := decode(card)
		require.NoError(t, err)
		jcs, err := canonical.JCS(doc)
		require.NoError(t, err)
		c.Card = string(jcs)
		out = append(out, c)
	}
	return out
}

func parityVersions() map[string]string {
	v := map[string]string{"go_unicode": unicode.Version}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, d := range info.Deps {
			switch d.Path {
			case "golang.org/x/net":
				v["x_net"] = d.Version
			case "golang.org/x/text":
				v["x_text"] = d.Version
			}
		}
	}
	return v
}

func buildParityFile(t *testing.T) parityFile {
	secret, err := hex.DecodeString("fe97e8dba94984ff1fbdc35647d9cad779866e3abb4ff1cb690352c9cdc6b4fd")
	require.NoError(t, err)
	const dealID = "deal-3f9c2a7be4d15068"
	f := parityFile{
		Versions:       parityVersions(),
		Note:           "Generated by TestParityVectors (EB_WRITE_DEAL_PARITY_VECTORS=1) from Go's dealprofile; the Python package passes the same file.",
		StoreSecretHex: hex.EncodeToString(secret), DealID: dealID, MinorUnits: map[string]*int{},
	}
	key := DealKey(secret, dealID)
	for _, c := range normalizeCases {
		v := parityNormalize{Kind: c.kind, Raw: c.raw}
		if n, err := Normalize(c.kind, c.raw); err == nil {
			fp, err := Fingerprint(key, c.kind, c.raw)
			require.NoError(t, err)
			v.Normalized, v.FP = &n, &fp
		}
		f.Normalize = append(f.Normalize, v)
	}
	f.Check = parityChecks(t)
	f.History = parityHistories(t)
	f.Cards = parityCards(t, f.History)
	f.Referees, f.SharedReferee = parityReferees(t, dealID)
	for _, code := range []string{"USD", "EUR", "JPY", "KRW", "BHD", "CLF", "XCG", "ANG", "XAU", "BTC", "", "usd", "US", "USDX", "AED AFN", "UYW", "ZWG"} {
		if s, ok := MinorUnits(code); ok {
			f.MinorUnits[code] = &s
		} else {
			f.MinorUnits[code] = nil
		}
	}
	return f
}

func TestParityVectors(t *testing.T) {
	got, err := json.MarshalIndent(buildParityFile(t), "", "  ")
	require.NoError(t, err)
	got = append(got, '\n')
	path := filepath.FromSlash(parityVectorsPath)
	if os.Getenv("EB_WRITE_DEAL_PARITY_VECTORS") == "1" {
		require.NoError(t, os.WriteFile(path, got, 0o644))
	}
	want, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, string(want), string(got), "testdata/parity-vectors.json is Go's answers (regenerate with EB_WRITE_DEAL_PARITY_VECTORS=1)")
}
