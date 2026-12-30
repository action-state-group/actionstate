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

// A name written with an escape, or given twice, is still the member it names:
// in a free place both are read (actionstate#4385).
func TestAFreeNameWrittenWithAnEscapeOrTwiceIsRead(t *testing.T) {
	const account = "4829130012345678"
	key := make([]byte, 32)
	g := &accountGate{key: key, forms: map[string]bool{accountForm(key, account): true}, endings: map[string]bool{"5678": true}}
	id := "deal-" + account
	for _, doc := range []string{
		`{"x-deal-v1":{"terms":{"conditions":{"deal\u005fid":"` + id + `"}}}}`,
		`{"x-deal-v1":{"terms":{"conditions":{"deal_id":"` + id + `","deal_id":"x"}}}}`,
		`{"deal_id":"` + id + `"}`,
	} {
		assert.ErrorContains(t, g.check([]byte(doc)), "bank account number", doc)
	}
}

// The report on its own and a full copy's records carry software's values at
// their own places.
func TestTheReportAndAFullCopySkipTheirOwnValues(t *testing.T) {
	const account = "482913"
	key := make([]byte, 32)
	g := &accountGate{key: key, forms: map[string]bool{accountForm(key, account): true}, endings: map[string]bool{"2913": true}}
	d := "7d40c69140b3bda8c54482913776e8cae2180d51a02a8b0aec769b6f14d0a1b2"
	pair := `{"record":{"capsule_id":"` + d + `"},"agent_input":{"nonce":"` + d + `","deal_id":"deal-482913aaaaaaaaaa"}}`
	full := `{"extensions":{"x-deal-v1":{"book":{"received_other":[{"records":{"` + strings.Repeat("a", 64) + `":{"record":{"capsule_id":"` + d + `"}}}}]}}}}`
	history := `{"extensions":{"x-history-selection/v0":{"deals":{"deal-aaaaaaaaaaaaaaaa":{"records":[{"capsule_id":"` + d + `"}]}}}}}`
	for _, doc := range []string{pair, full, history} {
		assert.NoError(t, g.check([]byte(doc)), doc)
	}
}

// Every name the read once skipped a value under, by the name alone, is read
// in a free place (actionstate#4385). The list is that whole old list.
func TestEveryOnceSkippedNameIsReadInAFreePlace(t *testing.T) {
	const account = "4829130012345678"
	key := make([]byte, 32)
	g := &accountGate{key: key, forms: map[string]bool{accountForm(key, account): true}, endings: map[string]bool{"5678": true}}
	digest := strings.Repeat("0", 48) + account
	for _, name := range []string{
		"root", "checkpoint/root", "checkpoint/key_id", "checkpoint/cose", "deal_checkpoint/root",
		"records[]/capsule_id", "records[]/key_id", "records[]/signature",
		"record/capsule_id", "record/key_id", "record/signature",
		"compute_attestation/agent_input_digest", "evidence_record_header/payload_commitments[]", "field_commitments/any",
		"completeness_certificate/body_digests[]", "completeness_certificate/range_root",
		"intent/verbatim_commitment", "prev/digest", "agreement_ref/digest",
		"materiality/digest", "materiality/label_commitment", "ids/domain", "ids/name", "ids/payee",
		"materiality_openings[]/nonce", "materiality_openings[]/step", "journey[]/step", "chain/parent_capsule_id",
		"steps[]/step", "steps[]/capsule_id", "report/asked_step", "asked_opening/nonce", "agent_input/nonce",
		"counterparty_openings/key", "x-deal-v0/sealed_report",
		"terms/deal_id", "terms/action_id", "terms/subject_ref", "terms/book_id", "terms/log_id",
	} {
		parent, member, ok := strings.Cut(name, "/")
		if !ok {
			parent, member = "terms", name
		}
		value := digest
		switch {
		case strings.HasSuffix(member, "signature"):
			value = strings.Repeat("a", 112) + account
		case member == "cose":
			value = strings.Repeat("A", 100) + account
		case member == "deal_id", member == "action_id", member == "subject_ref":
			value = "deal-" + account
		case member == "book_id", member == "log_id":
			value = "deal/deal-" + account
		}
		v := `"` + value + `"`
		if inner := strings.TrimSuffix(member, "[]"); inner != member {
			member, v = inner, `[`+v+`]`
		}
		doc := `{"` + member + `":` + v + `}`
		if list := strings.TrimSuffix(parent, "[]"); list != parent {
			doc = `{"` + list + `":[` + doc + `]}`
		} else {
			doc = `{"` + parent + `":` + doc + `}`
		}
		for _, in := range []string{
			`{"x-deal-v1":{"terms":{"conditions":` + doc + `}}}`,
			`<!doctype html><script type="application/json">{"terms":{"conditions":` + doc + `}}</script>`,
		} {
			assert.ErrorContains(t, g.check([]byte(in)), "bank account number", "%s: %s", name, in)
		}
	}
	for _, maps := range []string{"disclosures", "memberships"} {
		in := `{"x-deal-v1":{"terms":{"conditions":{"` + maps + `":{"` + digest + `":1}}}}}`
		assert.ErrorContains(t, g.check([]byte(in)), "bank account number", in)
	}
}

// A recipient's name is its writer's whole text, so a document's shape in it
// leaves nothing out (actionstate#4385).
func TestARecipientShapedAsADocumentIsReadWhole(t *testing.T) {
	const account = "482913"
	id := stickerDeal(t, "card", false)
	dealRun(t, "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"buy the sticker","asked":{"conditions":{"bank_account":"`+account+`"}}}`))
	name := `{"records":[{"deal_id":"deal-482913aaaaaaaaaa"}]}`
	withSession(t, func(s *dealSession) {
		assert.NoError(t, s.refuseAccounts(t.Context(), []string{id}, []byte(name)), "as a document the id is left out")
		assert.ErrorContains(t, s.refuseAccountInName(t.Context(), []string{id}, name), "bank account number")
		assert.NoError(t, s.refuseAccountInName(t.Context(), []string{id}, "the reader"))
	})
}

// actionstate#4275: an answer file carries its bundle under "bundle", and the
// formats' own digests and ids are left out there and at the further places
// they fill; what a person or an agent writes is still read.
func TestTheAnswerFileAndTheFormatsFurtherPlacesAreSkipped(t *testing.T) {
	const account = "482913"
	id := stickerDeal(t, "card", false)
	dealRun(t, "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"buy the sticker","asked":{"conditions":{"bank_account":"`+account+`"}}}`))
	digest := account + strings.Repeat("a", 58)
	logID := "deal/" + account + strings.Repeat("a", 26)
	withSession(t, func(s *dealSession) {
		refused := func(doc string) error { return s.refuseAccounts(t.Context(), []string{id}, []byte(doc)) }
		for _, doc := range []string{
			`{"bundle":{"records":[{"capsule_id":"` + digest + `"}]}}`,
			`{"bundle":{"checkpoint":{"prev_root":"` + digest + `"}}}`,
			`{"checkpoint":{"log_id":"` + logID + `"}}`,
			`{"records":[{"action_id":"` + logID + `#2"}]}`,
			`{"payload":{"body":{"shelf_log_id":"deal-cadence/` + account + `aaaaaaaaaa"}}}`,
			`{"extensions":{"x-history-selection/v0":{"deals":{"deal-` + account + `aaaaaaaaaa":{}}}}}`,
			`{"extensions":{"producer-key/v1":{"public_key":"` + digest + `"}}}`,
			`{"extensions":{"evidencebook/payloads":{"` + digest + `":""}}}`,
			`{"extensions":{"x-deal-v1":{"sealed_report":"` + digest + `"}}}`,
			`{"facts":{"book_id":"` + digest + `"}}`,
			`{"disclosures":{"` + digest + `":{"agent_input":{"body":{"said_commitment":"` + digest + `"}}}}}`,
		} {
			assert.NoError(t, refused(doc), doc)
		}
		for _, doc := range []string{
			`{"terms":{"bundle":{"records":[{"capsule_id":"` + digest + `"}]}}}`,
			`{"records":[{"settlement":{"payment_ref":{"value":"` + digest + `"}}}]}`,
			`{"request":{"nonce":"` + digest + `"}}`,
			`{"payload":{"body":{"adjudicator":{"rules_digest":"` + digest + `"}}}}`,
			`{"payload":{"body":{"witnesses":[{"key_id":"` + digest + `"}]}}}`,
			`{"records":[{"settlement":{"delivery":{"content_digest":"` + digest + `"}}}]}`,
			`{"checkpoint":{"log_id":"` + account + `"}}`,
			`{"records":[{"action_id":"` + logID + `#2 ` + account + `"}]}`,
		} {
			assert.ErrorContains(t, refused(doc), "bank account number", doc)
		}
	})
}
