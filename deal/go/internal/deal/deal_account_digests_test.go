package deal

import (
	"encoding/base64"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// A digest that holds the account's digits by chance does not refuse a copy;
// the account anywhere else still does (actionstate#4275).
func TestTheAccountReadSkipsOnlyEncodedMembers(t *testing.T) {
	const account = "482913"
	key := make([]byte, 32)
	g := &accountGate{key: key, forms: map[string]bool{accountForm(key, account): true}, endings: map[string]bool{"2913": true}}
	digest := "7d40c69140b3bda8c54482913776e8cae2180d51a02a8b0aec769b6f14d0a1b2"
	require := func(refused bool, doc string) {
		t.Helper()
		err := g.check([]byte(doc))
		if refused {
			assert.Error(t, err, doc)
		} else {
			assert.NoError(t, err, doc)
		}
	}
	member := `{"records":[{"evidence_record_header":{"field_commitments":{"deal_local":"` + digest + `"}}}]}`
	require(false, member)
	require(false, `<html><script type="application/json">`+member+`</script></html>`)
	require(false, `{"x-deal-v1":{"prev":{"digest":"`+digest+`"}}}`)
	require(false, `{"x-deal-v1":{"agreement_ref":{"digest":"`+digest+`"}}}`)
	require(false, `{"records":[{"action_id":"deal-482913aaaaaaaaaa/1","evidence_record_header":{"book_id":"deal/deal-482913aaaaaaaaaa"}}]}`)
	require(true, `{"records":[{"capsule_id":"`+digest+`"}],"note":"see \"`+digest+`\""}`)
	require(true, `{"note":"refdeal-482913aaaaaaaaaax"}`)
	require(false, `{"records":[{"action_id":"deal-482913aaaaaaaaaa/1000"}]}`)
	require(true, `{"note":"deal-482913aaaaaaaaaa/482913"}`)
	require(true, `{"deal_id":"deal-482913aaaaaaaaaa","note":"deal-aaaaaaaaaaaaa482/913"}`)
	// The same value as a member's and as free text: the text is read.
	require(true, `{"action_id":"deal-aaaaaaaaaaaaa482/913","note":"deal-aaaaaaaaaaaaa482/913"}`)
	require(true, `{"records":[{"capsule_id":"`+digest+`"}],"note":"`+digest+`"}`)
	require(false, `{"records":[{"chain":{"parent_capsule_id":"`+digest+`"}}]}`)
	require(false, `{"root":"`+digest+`"}`)
	// Two blanked keys stay two members: the first is still decoded and read.
	require(true, `{"disclosures":{"`+strings.Repeat("a", 64)+`":"482\t913","`+strings.Repeat("b", 64)+`":""}}`)
	require(false, `{"checkpoint":{"cose":"`+strings.Repeat("A", 100)+account+`"}}`)
	require(false, `{"records":[{"signature":"`+strings.Repeat("a", 128)+account+`"}]}`)
	// The same digest inside a longer text is read.
	require(true, `{"records":[{"capsule_id":"`+digest+`"}],"note":"see `+digest+`"}`)
	require(false, `{"disclosures":{"`+digest+`":{}},"records":[{"deal_id":"deal-482913aaaaaaaaaa"}]}`)

	require(true, `{"note":"pay to `+account+`"}`)
	require(true, `{"note":"ref`+account+`x"}`)
	require(true, `{"header":"`+account+`"}`)
	require(true, `{"records":[{"capsule_id":"`+account+`"}]}`)
	require(true, `{"records":[{"capsule_id":"`+digest+` or `+account+`"}]}`)
	// A digest's shape under a name no record gives it is read.
	require(true, `{"terms":{"conditions":{"digest":"`+digest+`"}}}`)
	require(true, `{"note":"`+strings.Repeat("0", 58)+account+`"}`)
}

// Every place a copy can show the account is refused, beside digests that are
// left out (actionstate#4275). The same list is refused without that change.
func TestTheAccountReadRefusesEveryPlaceACopyShowsIt(t *testing.T) {
	const account = "482913"
	key := make([]byte, 32)
	g := &accountGate{key: key, forms: map[string]bool{accountForm(key, account): true}, endings: map[string]bool{"2913": true}}
	d := strings.Repeat("ab", 32)
	records := `"root":"` + d + `","records":[{"capsule_id":"` + d + `"}]`
	encoded := base64.StdEncoding.EncodeToString([]byte("pay to " + account + " today"))
	places := map[string]string{
		"a text":                     "pay to " + account,
		"spaced":                     "pay to 48-29 13",
		"a string value":             `{` + records + `,"note":"` + account + `"}`,
		"a longer string":            `{` + records + `,"note":"ref` + account + `x"}`,
		"a member name":              `{` + records + `,"` + account + `":1}`,
		"a number value":             `{` + records + `,"note":` + account + `}`,
		"a list item":                `{` + records + `,"notes":["` + account + `"]}`,
		"a JSON document in a text":  `{` + records + `,"note":"{\"account\":\"` + account + `\"}"}`,
		"base64":                     `{` + records + `,"note":"` + encoded + `"}`,
		"a page's text":              `<!doctype html><p>` + account + `</p><script type="application/json">{` + records + `}</script>`,
		"a page's data block":        `<!doctype html><script type="application/json">{` + records + `,"note":"` + account + `"}</script>`,
		"a page's attribute":         `<!doctype html><meta content="` + account + `">`,
		"a URL escape":               `{` + records + `,"url":"https://x/?a=%34%38%32%39%31%33"}`,
		"a header":                   `{"records":[{"evidence_record_header":{"subject_ref":"` + account + `"}}]}`,
		"a subject beside a deal id": `{"deal_id":"deal-aaaaaaaaaaaaaaaa","subject_ref":"deal-aaaaaaaaaaaaaaaa/` + account + `"}`,
	}
	// The account under each listed member's own name, anywhere but at its
	// place, is read.
	for _, path := range slices.Sorted(maps.Keys(encodedPaths)) {
		name := path[strings.LastIndex(path, "/")+1:]
		name = strings.TrimSuffix(strings.Replace(name, "~", "any", 1), "[]")
		places["a condition named "+name] = `{"terms":{"conditions":{"` + name + `":"` + account + `"}}}`
	}
	for place, doc := range places {
		assert.ErrorContains(t, g.check([]byte(doc)), "bank account number", "%s: %s", place, doc)
	}
}

// A free value takes any name, so no member's name makes the account read
// skip it: only its place from the document's root (actionstate#4385).
func TestAFreeValueNamedAsAnEncodedMemberIsRead(t *testing.T) {
	const account = "4829130012345678"
	key := make([]byte, 32)
	g := &accountGate{key: key, forms: map[string]bool{accountForm(key, account): true}, endings: map[string]bool{"5678": true}}
	id, digest := "deal-"+account, strings.Repeat("0", 48)+account
	free := map[string]string{
		"deal_id": `{"deal_id":"` + id + `"}`, "action_id": `{"action_id":"` + id + `/1"}`,
		"book_id": `{"book_id":"deal/` + id + `"}`, "log_id": `{"log_id":"deal/` + id + `"}`,
		"subject_ref": `{"subject_ref":"` + id + `"}`,
		"root":        `{"root":"` + digest + `"}`, "digest": `{"prev":{"digest":"` + digest + `"}}`,
		"capsule_id":         `{"record":{"capsule_id":"` + digest + `"}}`,
		"records":            `{"records":[{"capsule_id":"` + digest + `","deal_id":"` + id + `"}]}`,
		"signature":          `{"record":{"signature":"` + strings.Repeat("a", 112) + account + `"}}`,
		"cose":               `{"checkpoint":{"cose":"` + strings.Repeat("A", 100) + account + `"}}`,
		"disclosures":        `{"disclosures":{"` + digest + `":1}}`,
		"memberships":        `{"completeness_certificate":{"memberships":{"` + digest + `":1}}}`,
		"a path in one name": `{"records[]":{"capsule_id":"` + digest + `"},"record/capsule_id":"` + digest + `"}`,
	}
	// Where a document holds free values.
	places := map[string]func(string) string{
		"conditions": func(v string) string { return `{"x-deal-v1":{"terms":{"conditions":` + v + `}}}` },
		"a notice":   func(v string) string { return `{"payload":{"x-deal-v1":{"notice":` + v + `}}}` },
		"a note":     func(v string) string { return `{"records":[{"evidence_record_header":{"note":` + v + `}}]}` },
		"a disclosed condition": func(v string) string {
			return `{"disclosures":{"` + strings.Repeat("a", 64) + `":{"agent_input":{"conditions":` + v + `}}}}`
		},
		"a page's data block": func(v string) string {
			return `<!doctype html><script type="application/json">{"terms":{"conditions":` + v + `}}</script>`
		},
	}
	for where, in := range places {
		for name, value := range free {
			doc := in(value)
			assert.ErrorContains(t, g.check([]byte(doc)), "bank account number", "%s, %s: %s", name, where, doc)
		}
	}
	// A reference a person types is read again with its punctuation gone, so a
	// document's shape in it skips nothing.
	for _, ref := range []string{`{"root":"` + digest + `"}`, `{"records":[{"deal_id":"` + id + `"}]}`} {
		assert.ErrorContains(t, g.checkReference(ref), "bank account number", ref)
	}
}
