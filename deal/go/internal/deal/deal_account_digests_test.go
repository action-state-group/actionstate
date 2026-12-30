package deal

import (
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
