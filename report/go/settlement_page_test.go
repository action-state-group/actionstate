package report

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"compress/zlib"
	"encoding/base64"
	"encoding/json"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/report/viewer/go/pageruntime"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// packedPageBytes is the bundle the page carries, inflated.
func packedPageBytes(t *testing.T, page []byte) []byte {
	t.Helper()
	m := regexp.MustCompile(`(?s)<script type="application/x-aac-bundle-deflate">(.*?)</script>`).FindSubmatch(page)
	require.NotNil(t, m, "the page embeds a packed bundle")
	packed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(m[1])))
	require.NoError(t, err)
	for _, open := range []func(io.Reader) (io.Reader, error){
		func(r io.Reader) (io.Reader, error) { return zlib.NewReader(r) },
		func(r io.Reader) (io.Reader, error) { return gzip.NewReader(r) },
		func(r io.Reader) (io.Reader, error) { return flate.NewReader(r), nil },
	} {
		if r, err := open(bytes.NewReader(packed)); err == nil {
			if out, err := io.ReadAll(r); err == nil {
				return out
			}
		}
	}
	require.Fail(t, "the packed bundle does not inflate")
	return nil
}

func packedPageBundle(t *testing.T, page []byte) map[string]interface{} {
	t.Helper()
	return decodedBundle(t, packedPageBytes(t, page))
}

// everything is the page's text with its packed bundle inflated and every long
// base64 string read as text, so a value left anywhere in the file is found.
func everything(t *testing.T, page []byte) string {
	t.Helper()
	all := string(page) + string(packedPageBytes(t, page))
	for _, run := range regexp.MustCompile(`[A-Za-z0-9+/_-]{40,}`).FindAllString(all, -1) {
		if b, err := base64.RawURLEncoding.DecodeString(strings.NewReplacer("+", "-", "/", "_").Replace(run)); err == nil {
			all += string(b)
		}
	}
	return all
}

// recordValues are the values only a record's payload holds: every string of
// eight characters or more and every number of four digits or more, in any
// disclosure but the Result's, that the bundle's records and checkpoint do not
// state themselves. The Result is not excused: none of them belongs in it.
func recordValues(t *testing.T) []string {
	t.Helper()
	bundle := decodedBundle(t, mustRead(t, settlementBundle))
	root := bundle["root"].(string)
	envelope := string(mustMarshal(t, []interface{}{bundle["records"], bundle["checkpoint"]}))
	found := map[string]bool{}
	var walk func(v interface{})
	walk = func(v interface{}) {
		switch v := v.(type) {
		case map[string]interface{}:
			for _, m := range v {
				walk(m)
			}
		case []interface{}:
			for _, m := range v {
				walk(m)
			}
		case string:
			if len(v) >= 8 && !strings.Contains(envelope, v) {
				found[v] = true
			}
		case float64:
			if s := string(mustMarshal(t, v)); len(s) >= 4 && !strings.Contains(envelope, s) {
				found[s] = true
			}
		}
	}
	for id, members := range bundle["disclosures"].(map[string]interface{}) {
		if id != root {
			walk(members)
		}
	}
	require.NotEmpty(t, found, "the fixture's records hold values of their own")
	return slices.Sorted(maps.Keys(found))
}

// A settlement report embeds no record payload, whatever card draws it, with
// or without receipts (actionstate#2908): nothing only a record states is
// anywhere in the file, but for what a carried receipt itself states.
func TestASettlementReportEmbedsNoRecordPayload(t *testing.T) {
	values := recordValues(t)
	raw := mustRead(t, settlementBundle)
	owners, err := Build(raw, View{Card: "settlement", ContractReport: true, OwnerPage: true})
	require.NoError(t, err)
	ownersText := everything(t, owners.HTML)
	for _, value := range values {
		assert.Contains(t, ownersText, value, "the owner's page holds the records")
	}
	for name, view := range map[string]View{
		"settlement card": {Card: "settlement", ContractReport: true},
		"with a receipt":  settlementView(t, carried(t)),
	} {
		page := mustBuild(t, raw, view)
		assert.Equal(t, "VALID", page.Verdict, name)
		html := string(page.HTML)
		if view.Receipts == nil {
			assert.Contains(t, html, "The deal records are not in this file.", name)
			assert.NotContains(t, html, "Apart from the receipts", name)
		} else {
			assert.Contains(t, html, "Apart from the receipts included here, the deal records are not in this file.", name)
			// The receipt is carried, and states its own records: it is taken
			// out of the file, and everything else is searched.
			options := optionsCall.FindStringSubmatch(html)
			require.NotNil(t, options)
			rest := optionsOf(t, html)
			require.Contains(t, rest["receipts"], "d1")
			delete(rest, "receipts") // that member alone: every other setting is searched
			html = strings.Replace(html, options[1], string(mustMarshal(t, rest)), 1)
		}
		all := everything(t, []byte(html))
		for _, value := range values {
			// A value the page's own code spells anyway says nothing about a record.
			if !strings.Contains(string(pageruntime.IIFE), value) {
				assert.NotContains(t, all, value, name)
			}
		}
		// Structurally too: the Result alone is disclosed and no extension carries a record.
		embedded := packedPageBundle(t, page.HTML)
		root := embedded["root"].(string)
		assert.Equal(t, []string{root}, slices.Collect(maps.Keys(embedded["disclosures"].(map[string]interface{}))), name)
		assert.Len(t, embedded["disclosures"].(map[string]interface{})[root], 1, name)
		assert.NotContains(t, embedded["extensions"], payloadsExtension, name)
		_, err := page.Permalink("")
		assert.ErrorContains(t, err, "permalink", name)
	}
}

func mustBuild(t *testing.T, raw []byte, view View) *Page {
	t.Helper()
	page, err := Build(raw, view)
	require.NoError(t, err)
	return page
}

// The owner's page keeps the records, says so, and lists the exchanges it was
// given; nothing else may ask for either.
func TestTheOwnersPageKeepsTheRecordsAndNamesTheExchanges(t *testing.T) {
	raw := mustRead(t, settlementBundle)
	page, err := Build(raw, View{Card: "settlement", ContractReport: true, OwnerPage: true, Exchanges: []string{"d1 · bought from <Becket> · 300 msat paid"}})
	require.NoError(t, err)
	html := string(page.HTML)
	assert.Contains(t, html, "This is your own page. Don&#39;t forward it")
	assert.Contains(t, html, "<li>d1 · bought from &lt;Becket&gt; · 300 msat paid</li>")
	assert.Contains(t, html, `<div class="aac-banner" data-settlement-owner role="status" data-state="partial">`, "the page's caution style")
	assert.Contains(t, html, `"trust":{"copy":"private"}`)
	assert.NotContains(t, html, "The deal records are not in this file.")

	shared, err := Build(raw, View{Card: "settlement", ContractReport: true})
	require.NoError(t, err)
	assert.NotContains(t, string(shared.HTML), "This is your own page")
	assert.Contains(t, string(shared.HTML), `"trust":{"copy":"shared"}`)

	_, err = Build(raw, View{Card: "settlement", ContractReport: true, Exchanges: []string{"d1"}})
	assert.ErrorContains(t, err, "owner's page alone")
}

func decodedBundle(t *testing.T, raw []byte) map[string]interface{} {
	t.Helper()
	var bundle map[string]interface{}
	require.NoError(t, json.Unmarshal(raw, &bundle))
	return bundle
}

func mustMarshal(t *testing.T, value interface{}) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	require.NoError(t, err)
	return raw
}

// The inference-deals contract makes a settlement report under any card, so a
// card override can't bring the records back; another pack's page is unchanged.
func TestWhichPagesAreSettlementReports(t *testing.T) {
	record := func(compute string) map[string]map[string]interface{} {
		return map[string]map[string]interface{}{"r": {"model_attestation": map[string]interface{}{"compute_attestation": map[string]interface{}{compute: map[string]interface{}{}}}}}
	}
	other := []string{"airline-support@1.0.0"}
	for _, card := range Cards() {
		assert.True(t, settlementPage(card, []string{"inference-deals@0.1.4"}, nil, nil), card)
		assert.Equal(t, card == "settlement", settlementPage(card, other, []string{"support.refund"}, record("invocation")), card)
		assert.True(t, settlementPage(card, other, []string{"come_through.served_as_agreed"}, nil), card)
		for _, compute := range []string{"x-mesh-poc-v1", "x-mesh-settlement-v1", "adjudication_received"} {
			assert.True(t, settlementPage(card, other, nil, record(compute)), card+" "+compute)
		}
	}
}

// Only the Result stays disclosed: not the root's other member, not a record,
// and not an extension the page is not drawn from.
func TestOnlyTheResultStaysDisclosed(t *testing.T) {
	bundle := map[string]interface{}{
		"disclosures": map[string]interface{}{
			"root": map[string]interface{}{"agent_input": "result", "agent_output": "records"},
			"deal": map[string]interface{}{"agent_input": "record"},
		},
		"extensions": map[string]interface{}{payloadsExtension: "records", "added/later": "records", producerKeyExtension: "key"},
	}
	withoutRecords(bundle, "root", "agent_input")
	assert.Equal(t, map[string]interface{}{"root": map[string]interface{}{"agent_input": "result"}}, bundle["disclosures"])
	assert.Equal(t, map[string]interface{}{producerKeyExtension: "key"}, bundle["extensions"])
}
