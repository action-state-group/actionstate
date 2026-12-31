// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/agent-action-capsule/go/canonical"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testdata/deal-v1/own-words/chain.json is what a reader decides on the
// chain of a deal's intents (actionstate#3472), one journal and the lines
// each case carries of it. Go, Rust and Python read it.
const chainVectors = wordsVectors + "chain.json"

const (
	chainDeal  = "deal-00000000000000aa"
	otherDeal  = "deal-00000000000000bb"
	chainNonce = "1111111111111111111111111111111111111111111111111111111111111111"
)

func chainCommit(t *testing.T, text string) string {
	t.Helper()
	c, err := dealprofile.CommitText(chainNonce, text)
	require.NoError(t, err)
	return c
}

func chainJCS(t *testing.T, v any) []byte {
	t.Helper()
	plain, err := json.Marshal(v)
	require.NoError(t, err)
	doc, err := decodeJSON(plain)
	require.NoError(t, err)
	out, err := canonical.JCS(doc)
	require.NoError(t, err)
	return out
}

type chainRecord struct {
	rec    Record
	raw    []byte
	digest string
	text   string
	member string
	sealed string
}

func chainRecordOf(t *testing.T, block, body map[string]any, member, text string) *chainRecord {
	t.Helper()
	block["canonicalization"], block["profile"], block["commit_alg"] = "jcs", Profile, "sha256-jcs-nonce256"
	block["producer"] = map[string]any{"name": "capsulectl", "version": "0.1.0-dev", "commit": "unknown"}
	raw := chainJCS(t, map[string]any{Profile: block, "body": body})
	rec, err := Decode(raw)
	require.NoError(t, err)
	digest, err := Digest(raw)
	require.NoError(t, err)
	return &chainRecord{rec: rec, raw: raw, digest: digest, member: member, text: text}
}

// chainIntent is an intent "up to max": the opening one with replaces "",
// else a later one, made for deal where deal is not "".
func chainIntent(t *testing.T, at string, max int, replaces *chainRecord, deal string) *chainRecord {
	t.Helper()
	text := "up to " + string(rune('0'+max/1000)) + "0"
	block := map[string]any{"record_type": "intent", "at": at}
	if replaces != nil {
		block["refs"] = []any{map[string]any{"rel": "replaces", "type": "deal-record", "digest_alg": "SHA-256", "digest": replaces.digest}}
	}
	if deal != "" {
		block["deal_id"] = deal
	}
	return chainRecordOf(t, block, map[string]any{"party_role": "buyer", "max_total_minor": max, "verbatim_commitment": chainCommit(t, text)}, WordsVerbatim, text)
}

func chainYes(t *testing.T, at string, proceed bool, of *chainRecord) *chainRecord {
	t.Helper()
	text := "yes"
	if !proceed {
		text = "yes, too late"
	}
	block := map[string]any{"record_type": "approval", "at": at,
		"refs": []any{map[string]any{"rel": "approves", "type": "deal-record", "digest_alg": "SHA-256", "digest": of.digest}}}
	body := map[string]any{"approver": "user", "choice": "confirm_limits", "proceed": proceed, "nonce": chainNonce,
		"said_commitment": chainCommit(t, text),
		"limits":          map[string]any{"previous": map[string]any{"max_total_minor": 3000}, "new": map[string]any{"max_total_minor": 7000}}}
	return chainRecordOf(t, block, body, WordsSaid, text)
}

// chainCases appends the records of every case to one buyer's journal, in
// the order given, and makes each case's words from the lines it carries.
func chainCases(t *testing.T) []wordsCase {
	t.Helper()
	ctx := context.Background()
	at := func(minute string) string { return "2026-09-30T18:" + minute + ":00Z" }

	// Deal A "up to $50", then deal B "up to $30"; shop A asks $65 and the
	// person says yes, up to $70.
	opening := chainIntent(t, at("00"), 5000, nil, "")
	ofB := chainIntent(t, at("01"), 3000, opening, otherDeal)
	raise := chainIntent(t, at("02"), 7000, ofB, chainDeal)
	raiseYes := chainYes(t, at("03"), true, raise)
	// A raise of the opening, one of that raise, and one that passes it over.
	first := chainIntent(t, at("04"), 6000, opening, chainDeal)
	firstYes := chainYes(t, at("05"), true, first)
	second := chainIntent(t, at("06"), 8000, first, chainDeal)
	stale := chainIntent(t, at("07"), 9000, opening, chainDeal)
	// A request answered only too late, and one that names it.
	passed := chainIntent(t, at("08"), 4000, opening, chainDeal)
	tooLate := chainYes(t, at("09"), false, passed)
	ofPassed := chainIntent(t, at("10"), 6000, passed, chainDeal)
	// Recorded before the intent it names.
	early := chainIntent(t, at("11"), 7000, chainIntent(t, at("12"), 2000, nil, ""), chainDeal)
	later := chainIntent(t, at("12"), 2000, nil, "")
	shared := chainIntent(t, at("13"), 2000, opening, "")
	second2 := chainIntent(t, at("14"), 3000, nil, "")
	all := []*chainRecord{opening, ofB, raise, raiseYes, first, firstYes, second, stale, passed, tooLate, ofPassed, early, later, shared, second2, chainIntent(t, at("15"), 6000, later, chainDeal)}
	ofLater := all[len(all)-1]
	secondYes := chainYes(t, at("19"), true, second)
	// Records the record checks refuse.
	text := "up to 70"
	refused := func(at string, block map[string]any) *chainRecord {
		block["record_type"], block["at"] = "intent", at
		canonicalization := chainRecord{text: text, member: WordsVerbatim}
		block["canonicalization"], block["profile"], block["commit_alg"] = "jcs", Profile, "sha256-jcs-nonce256"
		block["producer"] = map[string]any{"name": "capsulectl", "version": "0.1.0-dev", "commit": "unknown"}
		canonicalization.raw = chainJCS(t, map[string]any{Profile: block,
			"body": map[string]any{"party_role": "buyer", "max_total_minor": 7000, "verbatim_commitment": chainCommit(t, text)}})
		var err error
		canonicalization.digest, err = Digest(canonicalization.raw)
		require.NoError(t, err)
		return &canonicalization
	}
	ref := func(rel string) map[string]any {
		return map[string]any{"rel": rel, "type": "deal-record", "digest_alg": "SHA-256", "digest": opening.digest}
	}
	dealOnly := refused(at("16"), map[string]any{"deal_id": chainDeal})
	twoRefs := refused(at("17"), map[string]any{"refs": []any{ref("replaces"), ref("replaces")}})
	mixed := refused(at("18"), map[string]any{"refs": []any{ref("replaces"), ref("source")}})
	// A yes asked of the opening intent only after a later one replaced it.
	openingLate := chainYes(t, at("20"), false, opening)
	all = append(all, dealOnly, twoRefs, mixed, secondYes, openingLate)

	d := newBundleDealCiting(t, nil, func(string) Record { return opening.rec })
	log, err := d.buyer.shelf.Journal(ctx)
	require.NoError(t, err)
	var include []string
	for _, r := range all {
		d.buyer.tick()
		sealed, err := log.Append(ctx, evidencebook.Entry{RecordType: "deal_step", EpistemicType: evidencebook.ProducerClaim, Payloads: [][]byte{r.raw}})
		require.NoError(t, err)
		r.sealed = sealed.RecordID
		include = append(include, sealed.RecordID)
	}
	d.buyer.tick()
	_, err = d.buyer.cadence.Stamp(ctx, d.buyer.now)
	require.NoError(t, err)
	cps, err := log.Checkpoints(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, cps)
	cp := cps[len(cps)-1]
	bundle, err := log.Bundle(ctx, evidencebook.BundleRequest{Root: include[len(include)-1], Include: include, At: &cp, DisclosureRecordedElsewhere: true})
	require.NoError(t, err)
	var doc struct {
		Records     []map[string]json.RawMessage `json:"records"`
		Disclosures map[string]struct {
			Header json.RawMessage `json:"agent_input"`
		} `json:"disclosures"`
		Certificate struct {
			Leaf        string `json:"leaf"`
			Memberships map[string]struct {
				Proof WordsInclusion `json:"inclusion_proof"`
			} `json:"memberships"`
		} `json:"completeness_certificate"`
	}
	require.NoError(t, json.Unmarshal(bundle.JSON, &doc))
	capsules := map[string]map[string]json.RawMessage{}
	for _, c := range doc.Records {
		var id string
		require.NoError(t, json.Unmarshal(c["capsule_id"], &id))
		for name := range canonical.LocalOnlyFields {
			delete(c, name)
		}
		capsules[id] = c
	}
	line := func(r *chainRecord) WordsLine {
		require.Contains(t, capsules, r.sealed)
		proof := doc.Certificate.Memberships[r.sealed].Proof
		if doc.Certificate.Leaf != "" {
			proof.Leaf = doc.Certificate.Leaf
		}
		return WordsLine{RecordID: r.digest, Record: r.raw, Header: doc.Disclosures[r.sealed].Header,
			Capsule: extJSON(t, capsules[r.sealed]), Inclusion: proof,
			Openings: []WordsOpening{{Member: r.member, Nonce: chainNonce, Text: r.text}}}
	}
	agreement, err := VerifyBook(d.buyerAgPair)
	require.NoError(t, err)
	ag, ok := asAgree(agreement.Record.Body)
	require.True(t, ok)

	var cases []wordsCase
	add := func(name string, ok bool, cited *chainRecord, edit func(w map[string]any), records ...*chainRecord) {
		words := ReportWords{Checkpoints: []json.RawMessage{extJSON(t, cp)}}
		for _, r := range records {
			words.Lines = append(words.Lines, line(r))
		}
		var w map[string]any
		require.NoError(t, json.Unmarshal(extJSON(t, words), &w))
		if edit != nil {
			edit(w)
		}
		cases = append(cases, wordsCase{Name: name, Audience: dealprofile.AudienceKeep, DealID: chainDeal,
			CheckpointKey: ag.CheckpointKey, Intent: cited.digest, Words: extJSON(t, w), OK: ok})
	}
	member := func(v any) func(map[string]any) { return func(w map[string]any) { w["limit_changed_outside"] = v } }

	// The spec's test case: the raise before the agreement, which cites it,
	// and after it, where the agreement cites the opening intent.
	add("a raise before the agreement, over another deal's limit", true, raise, member(true), raise, raiseYes)
	add("a raise after the agreement, over another deal's limit", true, opening, member(true), opening, raise, raiseYes)
	add("the same without the member", true, opening, nil, opening, raise, raiseYes)
	for name, v := range map[string]any{"false": false, "null": nil, "a string": "true", "a number": 1} {
		add("limit_changed_outside "+name, false, opening, member(v), opening, raise, raiseYes)
	}
	add("limit_changed_outside with no later intent", true, opening, member(true), opening)
	add("a chain of two raises", true, second, nil, opening, first, firstYes, second, secondYes)
	agreed := func(at string) {
		cases[len(cases)-1].AgreedAt = at
	}
	add("the cited raise had its yes before the agreement", true, first, nil, opening, first, firstYes)
	agreed("2026-09-30T18:05:00Z")
	add("the cited raise had its yes only after the agreement", false, first, nil, opening, first, firstYes)
	agreed("2026-09-30T18:04:00Z")
	add("the cited raise without the opening it replaces", true, first, nil, first, firstYes)
	add("a raise not yet answered", true, opening, nil, opening, stale)
	// The opening intent never waits for a yes.
	add("the cited opening answered too late", true, opening, nil, opening, stale, openingLate)
	add("a raise over an opening answered too late", true, first, nil, opening, first, firstYes, openingLate)
	add("the agreement cites a raise with no yes", false, first, nil, opening, first)
	add("the agreement cites a request only answered too late", false, passed, nil, opening, passed, tooLate)
	add("another deal's intent", false, opening, nil, opening, ofB)
	add("a shared change that the agreement does not cite", false, opening, nil, opening, shared)
	add("a later intent without the cited one", false, second, nil, opening, first, firstYes)
	add("an opening the agreement does not cite and nothing replaces", false, first, nil, second2, first, firstYes)
	add("two opening intents", false, opening, nil, opening, first, later, ofLater)
	add("a confirmation of an intent not carried", false, opening, nil, opening, raiseYes)
	add("a raise that passes over one that had its yes", false, opening, nil, opening, first, firstYes, stale)
	add("a raise that names one only answered too late", false, opening, nil, opening, passed, tooLate, ofPassed)
	add("an intent recorded before the one it replaces", false, later, nil, later, early)
	add("an intent with a deal_id and nothing it replaces", false, dealOnly, nil, dealOnly)
	add("an intent that replaces two", false, twoRefs, nil, opening, twoRefs)
	add("an intent with replaces beside another ref", false, mixed, nil, opening, mixed)
	add("the cited intent is another deal's", false, ofB, nil, ofB)
	add("a raise over one that never had its yes", false, opening, nil, opening, first, second)
	return cases
}

func TestOwnWordsChainVectors(t *testing.T) {
	if os.Getenv("EB_WRITE_WORDS_VECTORS") == "1" {
		raw, err := json.MarshalIndent(chainCases(t), "", " ")
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(chainVectors, append(raw, '\n'), 0o644))
	}
	raw, err := os.ReadFile(chainVectors)
	require.NoError(t, err)
	var cases []wordsCase
	require.NoError(t, json.Unmarshal(raw, &cases))
	require.NotEmpty(t, cases)
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			var w ReportWords
			if err := strictUnmarshal(c.Words, &w); err != nil {
				require.False(t, c.OK, "%v", err)
				return
			}
			var agreed []string
			if c.AgreedAt != "" {
				agreed = []string{c.AgreedAt}
			}
			err := verifyWords(w, c.Audience, c.DealID, AgreeBody{CheckpointKey: c.CheckpointKey, Intent: &Ref{Digest: c.Intent}}, agreed...)
			if c.OK {
				require.NoError(t, err)
				return
			}
			assert.Error(t, err)
		})
	}
}

// A later intent carries one replaces ref and nothing else in refs, and only
// such an intent carries deal_id.
func TestALaterIntentsRecord(t *testing.T) {
	opening := chainIntent(t, "2026-09-30T18:00:00Z", 5000, nil, "")
	ref := map[string]any{"rel": "replaces", "type": "deal-record", "digest_alg": "SHA-256", "digest": opening.digest}
	check := func(block map[string]any) error {
		block["record_type"], block["at"] = "intent", "2026-09-30T18:01:00Z"
		block["canonicalization"], block["profile"], block["commit_alg"] = "jcs", Profile, "sha256-jcs-nonce256"
		block["producer"] = map[string]any{"name": "capsulectl", "version": "0.1.0-dev", "commit": "unknown"}
		return Check(chainJCS(t, map[string]any{Profile: block,
			"body": map[string]any{"party_role": "buyer", "verbatim_commitment": chainCommit(t, "x")}}))
	}
	assert.NoError(t, check(map[string]any{"refs": []any{ref}}))
	assert.NoError(t, check(map[string]any{"refs": []any{ref}, "deal_id": chainDeal}))
	assert.Error(t, check(map[string]any{"deal_id": chainDeal}), "an opening intent carries no deal_id")
	assert.Error(t, check(map[string]any{"refs": []any{ref, ref}}))
	other := map[string]any{"rel": "source", "type": "deal-record", "digest_alg": "SHA-256", "digest": strings.Repeat("a", 64)}
	// An intent sealed before replaces may carry another ref, as it could.
	assert.NoError(t, check(map[string]any{"refs": []any{other}}))
	assert.Error(t, check(map[string]any{"refs": []any{ref, other}}))
}
