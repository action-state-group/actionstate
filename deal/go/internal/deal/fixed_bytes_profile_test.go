// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/stretchr/testify/require"
)

// The record members deal_profile.go builds (actionstate#4054), each branch
// of each builder, present-empty apart from absent.
func TestFixedBytesOfTheProfileMembers(t *testing.T) {
	commit := func(name string) (string, error) { return dealprofile.CommitText(fixedHex("5"), name) }
	got := map[string]string{}
	must := func(name string, v any, err error) {
		require.NoError(t, err, name)
		got[name] = fixedJCS(t, v)
	}
	full := dealLimitSet{MaxTotalMinor: fixedInt(5000), BoundsCommitment: fixedHex("9"), Allowed: []string{"pay"}, OrderedRepresentations: &[]string{"condition"}, Delegated: []string{"price"}}
	must("limit set, full", limitSetBody(full), nil)
	must("limit set, empty", limitSetBody(dealLimitSet{}), nil)
	must("limit set, nothing allowed", limitSetBody(dealLimitSet{Allowed: []string{}, OrderedRepresentations: &[]string{}}), nil)

	intent := dealIntent{Verbatim: "buy it", PartyRole: "buyer", Asked: dealTerms{Item: "lamp", PriceMinor: fixedInt(100), Currency: "USD"}, AskedItemCommitted: true,
		MaxTotalMinor: fixedInt(5000), MinTotalMinor: fixedInt(100), Allowed: []string{}, OrderedRepresentations: &[]string{}, Delegated: []string{"price"}}
	m, err := intentBody(intent, commit)
	must("intent, committed item", m, err)
	intent.AskedOption = 2
	m, err = intentBody(intent, commit)
	must("intent, shown option", m, err)
	m, err = intentBody(dealIntent{Verbatim: "x"}, commit)
	must("intent, minimal", m, err)

	refundable := false
	must("terms, empty", termsBody(dealTerms{}), nil)
	must("recourse", recourseBody(dealRecourse{Rail: "Card", Refundable: &refundable}), nil)
	must("differences, none", differencesBody(nil), nil)

	a, err := actionBody(dealAct{Action: "pay", AmountMinor: fixedInt(1), Rail: "card", Direction: "out", FeeMinor: fixedInt(2), Reference: "r", Description: "d"}, "USD", commit)
	must("action, full", a, err)
	a, err = actionBody(dealAct{Action: "cancel"}, "", commit)
	must("action, minimal", a, err)

	r, err := rulesBody(dealRules{Status: "evaluated", Cause: "c", RulesetID: "rs", Kind: "k", DefinitionDigest: fixedHex("1"), CheckerSHA256: fixedHex("2"), Verdict: "pause",
		Findings: []dealRulesFinding{{ID: "f1", Check: "cap", Verdict: "fail", Disposition: "ask", Limit: json.RawMessage(`100`), Value: json.RawMessage(`{"n":9007199254740991}`)}, {ID: "f2", Verdict: "pass"}},
		History:  &dealRulesHistory{Days: 30, Acts: 2, Complete: true}, Tier: "exact", Grade: "a"})
	must("rules, evaluated", r, err)
	r, err = rulesBody(dealRules{Status: "evaluated"})
	must("rules, evaluated with nothing stated", r, err)
	r, err = rulesBody(dealRules{Status: "not_evaluated", Cause: "no_checker"})
	must("rules, not evaluated", r, err)

	mat := dealCheckResult{}.Materiality
	mat.Name, mat.Version, mat.Digest = "mine", "1", fixedHex("3")
	mb, err := materialityBody(mat, map[string]string{"materiality": fixedHex("5")}, commit)
	must("materiality, committed label", mb, err)
	mb, err = materialityBody(mat, nil, commit)
	must("materiality, label in the clear", mb, err)
	got["materiality label text"] = materialityLabelText(mat)

	email := &merchantEmail{Raw: []byte("Subject: order\r\n\r\nbody"), Keys: []dkimKeyRecord{{Name: "s._domainkey.shop.example", TXT: []string{"v=DKIM1; p=AAAA"}}},
		KeySource: "dns", Resolver: "doh", DNSSEC: "ad", DMARC: &dmarcCapture{Source: "dns", Records: []dkimKeyRecord{{Name: "_dmarc.shop.example", TXT: []string{"v=DMARC1; p=reject"}}}},
		DKIM:   merchantEmailVerdict{Result: "pass", Merchant: true, FromDomain: "shop.example", Policy: "reject", Signatures: []dealSignature{{Domain: "shop.example", Result: "pass"}}},
		Parsed: merchantEmailParsed{OrderID: "A1", TotalMinor: fixedInt(4540), Currency: "USD", CancelBy: "2026-11-05", SentAt: "2026-11-01T09:00:00Z", Kind: "order", Items: []merchantEmailItem{{}}}}
	e, err := merchantEmailBody(email, dealWho{Domain: "shop.example"}, commit)
	must("merchant email, full", e, err)
	e, err = merchantEmailBody(&merchantEmail{Raw: []byte("x"), KeySource: "file", DKIM: merchantEmailVerdict{Result: "none"}}, dealWho{}, commit)
	must("merchant email, unsigned", e, err)
	e, err = merchantEmailBody(email, dealWho{Email: "not a domain", Domain: "other.example"}, commit)
	must("merchant email, another signer", e, err)

	must("record ref", digestRef(fixedHex("a")), nil)
	must("rel ref", relRef("source", fixedHex("a")), nil)
	must("counterparty profile", counterpartyProfileBlock(fixedHex("b")), nil)
	assertFixedBytes(t, "profile-members.json", got)
}
