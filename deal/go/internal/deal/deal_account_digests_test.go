package deal

import (
	"encoding/base64"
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
	require(false, `{"book_id":"deal/deal-482913aaaaaaaaaa","action_id":"deal-482913aaaaaaaaaa/1"}`)
	require(true, `{"records":[{"capsule_id":"`+digest+`"}],"note":"see \"`+digest+`\""}`)
	require(true, `{"note":"refdeal-482913aaaaaaaaaax"}`)
	require(false, `{"action_id":"deal-482913aaaaaaaaaa/1000"}`)
	require(true, `{"note":"deal-482913aaaaaaaaaa/482913"}`)
	require(true, `{"deal_id":"deal-482913aaaaaaaaaa","note":"deal-aaaaaaaaaaaaa482/913"}`)
	// The same value as a member's and as free text: the text is read.
	require(true, `{"action_id":"deal-aaaaaaaaaaaaa482/913","note":"deal-aaaaaaaaaaaaa482/913"}`)
	require(true, `{"records":[{"capsule_id":"`+digest+`"}],"note":"`+digest+`"}`)
	require(false, `{"chain":{"parent_capsule_id":"`+digest+`"}}`)
	require(false, `{"root":"`+digest+`"}`)
	// Two blanked keys stay two members: the first is still decoded and read.
	require(true, `{"disclosures":{"`+strings.Repeat("a", 64)+`":"482\t913","`+strings.Repeat("b", 64)+`":""}}`)
	require(false, `{"checkpoint":{"cose":"`+strings.Repeat("A", 100)+account+`"}}`)
	require(false, `{"records":[{"signature":"`+strings.Repeat("a", 128)+account+`"}]}`)
	// The same digest inside a longer text is read.
	require(true, `{"records":[{"capsule_id":"`+digest+`"}],"note":"see `+digest+`"}`)
	require(false, `{"disclosures":{"`+digest+`":{}},"deal_id":"deal-482913aaaaaaaaaa"}`)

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
	for name := range encodedMembers {
		parent, member, _ := strings.Cut(name, "/")
		if parent == "" {
			continue
		}
		value, inner := `"`+account+`"`, strings.TrimSuffix(member, "[]")
		if inner != member {
			value = `[` + value + `]`
		}
		if inner == "*" {
			inner = "any"
		}
		doc := `{"` + inner + `":` + value + `}`
		if list := strings.TrimSuffix(parent, "[]"); list != parent {
			places["under "+name] = `{"` + list + `":[` + doc + `]}`
		} else {
			places["under "+name] = `{"` + parent + `":` + doc + `}`
		}
	}
	for place, doc := range places {
		assert.ErrorContains(t, g.check([]byte(doc)), "bank account number", "%s: %s", place, doc)
	}
}
