// SPDX-License-Identifier: Apache-2.0

package report

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/internal/plugin/contractplugin"
	"github.com/action-state-group/actionstate/report/viewer/go/presentation"
	aacbundle "github.com/action-state-group/agent-action-capsule/go/bundle"
	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/action-state-group/agent-action-capsule/go/evidenceresult"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	emit "github.com/action-state-group/capsule-evidence/go"
	"github.com/action-state-group/capsule-evidence/go/artifact"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Build writes each committed fixture page byte for byte, so the browser
// checks that read the committed page measure what Build writes. A page from
// an older viewer fails here; EVIDENCEBOOK_UPDATE_PRESENTATION_PAGES=1
// rewrites it.
func TestBuildWritesTheCommittedPages(t *testing.T) {
	entries, err := os.ReadDir(presentationDir)
	require.NoError(t, err)
	seen := 0
	for _, entry := range entries {
		dir := filepath.Join(presentationDir, entry.Name())
		raw, err := os.ReadFile(filepath.Join(dir, "meta.json"))
		if !entry.IsDir() || err != nil {
			continue
		}
		var meta struct {
			Rerender      string `json:"rerender"`
			Card          string `json:"card"`
			Wording       string `json:"wording"`
			WordingSHA256 string `json:"wording_sha256"`
		}
		require.NoError(t, json.Unmarshal(raw, &meta))
		if meta.Rerender != "report-build" {
			continue
		}
		seen++
		t.Run(entry.Name(), func(t *testing.T) {
			view := View{Card: meta.Card}
			if meta.Wording != "" {
				view.Wording = &Wording{Pack: string(mustRead(t, filepath.Join(dir, meta.Wording))), SHA256: meta.WordingSHA256}
			}
			page, err := Build(mustRead(t, filepath.Join(dir, "bundle.json")), view)
			require.NoError(t, err, "the page gate must let this fixture's page through")
			assert.Equal(t, "VALID", page.Verdict)
			assert.Empty(t, page.UnmetClaims)
			pageFile := filepath.Join(dir, "page.html")
			if os.Getenv("EVIDENCEBOOK_UPDATE_PRESENTATION_PAGES") == "1" {
				require.NoError(t, os.WriteFile(pageFile, page.HTML, 0o644))
				return
			}
			require.Equal(t, string(mustRead(t, pageFile)), string(page.HTML), "the committed page is not what Build writes now; rewrite it with EVIDENCEBOOK_UPDATE_PRESENTATION_PAGES=1")
		})
	}
	require.Positive(t, seen, "no report-build fixture found")
}

// The book form: the Result is the statement of a disclosed evidence_result
// header, checked by the book's own verifier too.
func TestBuildRendersABookFormResultRoot(t *testing.T) {
	raw := mustRead(t, bookFormBundle)
	before := string(raw)
	page, err := Build(raw, View{Card: "obligation", Presentation: &Presentation{ProducerDisplayName: "Demo Co", Title: "Week 38"}})
	require.NoError(t, err)
	assert.Equal(t, before, string(raw), "Build does not touch its input")
	assert.Equal(t, "VALID", page.Verdict)
	assert.Equal(t, "pass", page.Verification)
	assert.Equal(t, "book", page.Form)
	assert.Equal(t, "agent_input", page.Member)
	assert.Equal(t, decode(t, raw)["root"], page.Root)
	assert.Equal(t, 2, page.Claims)
	assert.Equal(t, 0, page.UnsupportedClaims)
	assert.Equal(t, []string{"ec:airline-week:2026-09-14@1"}, page.ContractRefs)

	html := string(page.HTML)
	assert.Contains(t, html, `renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, {"audience":"*","format":"html","trust":{"copy":"shared"}});`, "a report page is a sent copy: its times print in UTC")
	assert.Contains(t, html, "globalThis.renderEvidenceGraph", "the runtime is inline")
	assertLoadsNothing(t, html)
	embedded, err := embeddedBundle(page.HTML)
	require.NoError(t, err)
	digest, err := aacbundle.BundleDigest(embedded)
	require.NoError(t, err)
	assert.Equal(t, digest, page.BundleDigest)
	extensions, _ := embedded["extensions"].(map[string]interface{})
	assert.Equal(t, map[string]interface{}{"card": "obligation"}, extensions[presentation.CardExtension])
	assert.Equal(t, map[string]interface{}{"producer_display_name": "Demo Co", "title": "Week 38"}, extensions[presentation.PresentationExtension])
	_, hasPayloads := extensions["evidencebook/payloads"]
	assert.True(t, hasPayloads, "the book's own extensions are kept")

	// The permalink carries the same bytes the page embeds.
	link, err := page.Permalink("")
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(link, cli.DefaultBundleURL+"#"))
	decoded, err := aacbundle.DecodeFragment(strings.TrimPrefix(link, cli.DefaultBundleURL+"#"))
	require.NoError(t, err)
	assert.Equal(t, jcs(t, embedded), jcs(t, decoded))
	// A bundle whose link is longer than the viewer plans for gets none, and says why.
	maxLength := permalinkMaxLength
	permalinkMaxLength = len(link) - 1
	_, err = page.Permalink("")
	permalinkMaxLength = maxLength
	require.ErrorContains(t, err, "longer than the")
	require.ErrorContains(t, err, "offline page")
	other, err := page.Permalink("https://viewer.example/bundle#")
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(other, "https://viewer.example/bundle#"), "one # between base and fragment")

	// A bundle may already state the card and header, but not other ones.
	withCard := edited(t, raw, func(value map[string]interface{}) {
		value["extensions"].(map[string]interface{})[presentation.CardExtension] = map[string]interface{}{"card": "outcome"}
	})
	_, err = Build(withCard, View{Card: "process"})
	require.ErrorIs(t, err, ErrRefused)
	assert.Contains(t, err.Error(), "already carries a different report-card/v1 block")
	_, err = Build(withCard, View{Card: "outcome"})
	require.NoError(t, err)
}

func jcs(t *testing.T, value interface{}) string {
	t.Helper()
	encoded, err := canonical.JCS(value)
	require.NoError(t, err)
	return string(encoded)
}

func TestBuildMarksADraft(t *testing.T) {
	raw := mustRead(t, bookFormBundle)
	draft, err := Build(raw, View{Card: "human_role", Draft: true})
	require.NoError(t, err)
	assert.True(t, draft.Draft)
	assert.Equal(t, "VALID", draft.Verdict)
	embedded, err := embeddedBundle(draft.HTML)
	require.NoError(t, err)
	assert.Equal(t, map[string]interface{}{"card": "human_role", "draft": true}, embedded["extensions"].(map[string]interface{})[presentation.CardExtension])
	_, err = draft.Permalink("")
	require.ErrorIs(t, err, ErrRefused)
	_, err = SealPage(t.Context(), newBook(t), draft.HTML)
	require.ErrorIs(t, err, ErrRefused)
	assert.Contains(t, err.Error(), "a draft page is never sealed")

	stamped, err := Build(raw, View{Card: "human_role"})
	require.NoError(t, err)
	assert.NotEqual(t, stamped.BundleDigest, draft.BundleDigest, "a draft page never has a stamped page's digest")
}

// A payload-form bundle with no checkpoint signature and no producer
// signatures verifies but is INCOMPLETE: Build reports what it found, renders
// nothing, and returns the page gate's refusal with capsule-cli's class.
func TestBuildRendersNothingForAnIncompleteBundle(t *testing.T) {
	page, err := Build(mustRead(t, incompleteBundle), View{Card: "outcome"})
	require.ErrorIs(t, err, cli.ErrPartial)
	assert.NotErrorIs(t, err, ErrRefused)
	assert.Contains(t, err.Error(), "no page written")
	require.NotNil(t, page)
	assert.Nil(t, page.HTML)
	assert.Equal(t, "INCOMPLETE", page.Verdict)
	// The verifier withholds interval coverage and membership under an unsigned
	// checkpoint (checkpoint_unverified), so the core names them beside the two
	// facts that cause it.
	assert.Equal(t, []string{"checkpoint withheld", "interval_coverage withheld", "per_record_membership withheld", "producer_signatures withheld"}, page.UnmetClaims)
	assert.Equal(t, "payload", page.Form)
	assert.Equal(t, "agent_input", page.Member)
	assert.Equal(t, 3, page.Claims)
	assert.Equal(t, []string{"ec:airline-week:2026-09-14@1"}, page.ContractRefs)
	_, err = page.Permalink("")
	require.ErrorIs(t, err, ErrRefused)
	_, err = SealPage(t.Context(), newBook(t), page.HTML)
	require.ErrorIs(t, err, ErrRefused)
}

// A record whose signature does not verify is INVALID: no page either.
func TestBuildRendersNothingForAnInvalidBundle(t *testing.T) {
	tampered := edited(t, mustRead(t, bookFormBundle), func(value map[string]interface{}) {
		record := value["records"].([]interface{})[0].(map[string]interface{})
		sig := []byte(record["signature"].(string))
		if sig[len(sig)-1] == '0' {
			sig[len(sig)-1] = '1'
		} else {
			sig[len(sig)-1] = '0'
		}
		record["signature"] = string(sig)
	})
	// Whatever else was asked for, the answer is the verdict.
	for name, view := range map[string]View{
		"plain":    {},
		"receipts": {Receipts: &Receipts{}},
		"coverage": {Coverage: &Coverage{HolderCheckpointKey: strings.Repeat("ab", 32)}},
		"case set": {CaseSet: &CaseSet{HolderCheckpointKey: strings.Repeat("ab", 32)}},
	} {
		t.Run(name, func(t *testing.T) {
			view.Card = "obligation"
			page, err := Build(tampered, view)
			require.ErrorIs(t, err, cli.ErrBundleInvalid)
			require.NotNil(t, page)
			assert.Nil(t, page.HTML)
			assert.Equal(t, "INVALID", page.Verdict)
			assert.Equal(t, []string{"producer_signatures fail"}, page.UnmetClaims)
		})
	}
}

func TestBuildRefusesATamperedBundle(t *testing.T) {
	raw := mustRead(t, bookFormBundle)
	root := decode(t, raw)["root"].(string)
	cases := map[string]func(map[string]interface{}){
		"a verdict edited inside the disclosed Result": func(v map[string]interface{}) {
			header := v["disclosures"].(map[string]interface{})[root].(map[string]interface{})["agent_input"].(map[string]interface{})
			header["statement"].(map[string]interface{})["claims"].([]interface{})[0].(map[string]interface{})["verdict"] = "not_met"
		},
		"the checkpoint size edited": func(v map[string]interface{}) {
			v["checkpoint"].(map[string]interface{})["mmr_size"] = json.Number("99")
		},
		"a record dropped": func(v map[string]interface{}) {
			records := v["records"].([]interface{})
			v["records"] = records[1:]
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			page, err := Build(edited(t, raw, mutate), View{Card: "outcome"})
			require.ErrorIs(t, err, ErrRefused)
			assert.Nil(t, page)
			assert.Contains(t, err.Error(), "does not verify")
			assert.Contains(t, err.Error(), "nothing was rendered")
		})
	}
}

func TestBuildRefusesABadView(t *testing.T) {
	raw := mustRead(t, bookFormBundle)
	for _, card := range []string{"vibes", ""} {
		_, err := Build(raw, View{Card: card})
		require.ErrorIs(t, err, ErrRefused)
		assert.Contains(t, err.Error(), `card must be one of attribution, human_role, obligation, outcome, process, quality, settlement (the contract's profile set); got "`+card+`"`)
	}
	_, err := Build(raw, View{Card: "outcome", Presentation: &Presentation{}})
	require.ErrorIs(t, err, ErrRefused)
	assert.Contains(t, err.Error(), "names none of")
	_, err = Build(raw, View{Card: "outcome", Presentation: &Presentation{LogoDataURL: "https://example.invalid/logo.png"}})
	require.ErrorIs(t, err, ErrRefused)
	_, err = Build(raw, View{Card: "outcome", Presentation: &Presentation{LogoDataURL: "data:image/png;base64,AAAA"}})
	require.NoError(t, err)
	_, err = Build([]byte("not json"), View{Card: "outcome"})
	require.ErrorIs(t, err, ErrRefused, "a bundle that does not decode is refused")
	require.ErrorIs(t, err, cli.ErrInput, "and keeps the decoder's class")
}

func TestDecodePresentation(t *testing.T) {
	block, err := DecodePresentation([]byte(`{"producer_display_name":"Demo Co","logo_data_url":"data:image/png;base64,AAAA"}`))
	require.NoError(t, err)
	assert.Equal(t, Presentation{ProducerDisplayName: "Demo Co", LogoDataURL: "data:image/png;base64,AAAA"}, block)
	cases := map[string]struct{ raw, want string }{
		"an extra member":   {`{"title":"x","badge":"verified"}`, "only producer_display_name, logo_data_url and title"},
		"a remote logo":     {`{"logo_data_url":"https://example.invalid/logo.png"}`, "must be an inline data:image/ URL"},
		"a data: non-image": {`{"logo_data_url":"data:text/html,hi"}`, "must be an inline data:image/ URL"},
		"nothing named":     {`{}`, "names none of"},
		"a non-string":      {`{"title":7}`, "only producer_display_name, logo_data_url and title"},
		"two values":        {`{"title":"x"} {"title":"y"}`, "one JSON value"},
		"a case variant":    {`{"Title":"x"}`, "only producer_display_name, logo_data_url and title"},
		"a member twice":    {`{"title":"x","title":"y"}`, "only producer_display_name, logo_data_url and title"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := DecodePresentation([]byte(tc.raw))
			require.ErrorIs(t, err, ErrRefused)
			assert.Contains(t, err.Error(), tc.want)
		})
	}
}

// The card set is the contract schema's own profile set, nothing invented.
func TestCardsAreTheContractProfiles(t *testing.T) {
	raw := mustRead(t, filepath.Join("..", "..", "internal", "plugin", "contractplugin", "testdata", "contract", "evidence-contract-v0.json"))
	var schema any
	require.NoError(t, json.Unmarshal(raw, &schema))
	assert.Equal(t, contractplugin.DiscriminatorValues(schema, "profile"), Cards())
	got := Cards()
	got[0] = "changed"
	assert.Equal(t, "attribution", Cards()[0], "Cards returns a copy")
}

func TestResultRootOfNamesWhatItFound(t *testing.T) {
	type doc = map[string]interface{}
	refused := func(records ...sealedRecord) string {
		t.Helper()
		_, err := resultRootOf(sealedBundle(t, records...))
		require.ErrorIs(t, err, ErrRefused)
		return err.Error()
	}
	assert.Contains(t, refused(sealedRecord{input: doc{"spec_version": "evaluation-summary/v1"}}), "its agent_input is a evaluation-summary/v1 document")
	assert.Contains(t, refused(sealedRecord{output: doc{"spec_version": "report/v1"}}), "its agent_output is a report/v1 document")
	assert.Contains(t, refused(sealedRecord{input: doc{"hello": "world"}}), "no disclosed member carries an evidence-result-v0 document or an evidence_result record header")
	assert.Contains(t, refused(sealedRecord{input: doc{"record_type": "close"}}), `its agent_input is a book record header of record_type "close"`)
	assert.Contains(t, refused(sealedRecord{input: doc{"hello": "world"}, withheld: true}), "the bundle discloses nothing for it")
	assert.Contains(t, refused(sealedRecord{input: doc{"record_type": evidencebook.RecordTypeEvidenceResult}}), "header carries no statement object")

	root := strings.Repeat("1", 64)
	_, err := resultRootOf(map[string]interface{}{"root": root, "records": []interface{}{}, "disclosures": map[string]interface{}{}})
	require.ErrorIs(t, err, ErrRefused)
	assert.Contains(t, err.Error(), "root "+root+" is not among the bundle's records")
	_, err = resultRootOf(map[string]interface{}{"root": root, "disclosures": map[string]interface{}{}})
	require.ErrorIs(t, err, ErrRefused)
	assert.Contains(t, err.Error(), "the bundle carries no records list, or a disclosures member that is not an object")

	// A bundle that discloses nothing may omit disclosures, as
	// agent-action-capsule's producer writes it: the root is refused for
	// what it discloses, with the hint (agent-action-capsule#788).
	omitted := sealedBundle(t, sealedRecord{input: doc{"hello": "world"}, withheld: true})
	delete(omitted, "disclosures")
	_, err = resultRootOf(omitted)
	require.ErrorIs(t, err, ErrRefused)
	assert.Contains(t, err.Error(), "the bundle discloses nothing for it (build the bundle with disclose, not bundle)")
	_, present := omitted["disclosures"]
	assert.False(t, present, "the caller's bundle is left as it was")

	// A root disclosure entry that is not an object is named for that.
	notObject := sealedBundle(t, sealedRecord{output: doc{"result_version": evidenceresult.Version}})
	notObject["disclosures"].(map[string]interface{})[notObject["root"].(string)] = []interface{}{}
	_, err = resultRootOf(notObject)
	require.ErrorIs(t, err, ErrRefused)
	assert.Contains(t, err.Error(), "the bundle's disclosure entry for it is not an object")
	emptyName := sealedBundle(t, sealedRecord{output: doc{"result_version": evidenceresult.Version}})
	emptyName["disclosures"].(map[string]interface{})[emptyName["root"].(string)] = doc{"": doc{}}
	_, err = resultRootOf(emptyName)
	require.ErrorIs(t, err, ErrRefused)
	assert.NotContains(t, err.Error(), "is not an object", "an object entry naming an ineligible member is not called a non-object")

	// A root whose identity does not verify is never read.
	tampered := sealedBundle(t, sealedRecord{output: doc{"result_version": evidenceresult.Version}})
	tampered["records"].([]interface{})[0].(map[string]interface{})["operator"] = "someone-else"
	_, err = resultRootOf(tampered)
	require.ErrorIs(t, err, ErrRefused)
	assert.Contains(t, err.Error(), "root "+tampered["root"].(string)+" does not verify, so no Result it carries is read")
	raw, err := json.Marshal(tampered)
	require.NoError(t, err)
	page, err := Build(raw, View{Card: "outcome", Diagnostic: true})
	require.ErrorIs(t, err, ErrRefused, "no diagnostic page is rendered from a root that does not verify")
	assert.Nil(t, page)
	assert.Contains(t, err.Error(), "does not verify, so no Result it carries is read")

	found, err := resultRootOf(sealedBundle(t, sealedRecord{output: doc{"result_version": evidenceresult.Version}, input: doc{"record_type": recordTypePublished}}))
	require.NoError(t, err)
	assert.Equal(t, "agent_output", found.member)
	assert.Equal(t, FormPayload, found.form)
	found, err = resultRootOf(sealedBundle(t, sealedRecord{input: doc{"record_type": evidencebook.RecordTypeEvidenceResult, "statement": doc{"result_version": evidenceresult.Version}}}))
	require.NoError(t, err)
	assert.Equal(t, "agent_input", found.member)
	assert.Equal(t, FormBook, found.form)
	assert.Equal(t, doc{"result_version": evidenceresult.Version}, found.document)

	// Exactly one Result: a root carrying one in both members, or any other
	// verified record carrying one, is refused with both named.
	bookResult := doc{"record_type": evidencebook.RecordTypeEvidenceResult, "statement": doc{}}
	both := sealedBundle(t, sealedRecord{output: doc{"result_version": evidenceresult.Version}, input: bookResult})
	_, err = resultRootOf(both)
	require.ErrorIs(t, err, ErrRefused)
	assert.Contains(t, err.Error(), "root "+both["root"].(string)+" carries a Result in both its agent_output and its agent_input; a report is rooted on exactly one Result document")
	two := sealedBundle(t, sealedRecord{input: bookResult}, sealedRecord{output: doc{"result_version": evidenceresult.Version}})
	_, err = resultRootOf(two)
	require.ErrorIs(t, err, ErrRefused)
	assert.Contains(t, err.Error(), "the bundle carries two Result documents: root "+two["root"].(string)+" and record "+recordID(two, 1)+" (its agent_output); a report is rooted on exactly one Result")
	_, err = resultRootOf(sealedBundle(t, sealedRecord{input: bookResult}, sealedRecord{input: doc{"record_type": recordTypePublished, "statement": doc{"result_version": evidenceresult.Version}}}))
	require.NoError(t, err, "a non-Result record whose statement merely mentions a result_version is not a Result")
}

// recordID is the capsule_id of the bundle's i-th record.
func recordID(bundle map[string]interface{}, i int) string {
	return bundle["records"].([]interface{})[i].(map[string]interface{})["capsule_id"].(string)
}

// A root whose Result statement is missing while another verified record
// carries a second Result is refused for the second Result: the order of
// agent-action-capsule's gate (evidenceresult.RootOf), which the report
// keeps (evidencebook#1237). Each caller handles that refusal as it handles
// any other.
func TestASecondResultIsNamedBeforeAMissingStatement(t *testing.T) {
	type doc = map[string]interface{}
	value := sealedBundle(t,
		sealedRecord{input: doc{"record_type": evidencebook.RecordTypeEvidenceResult}},
		sealedRecord{output: doc{"result_version": evidenceresult.Version}})
	raw, err := json.Marshal(value)
	require.NoError(t, err)
	want := "the bundle carries two Result documents: root " + value["root"].(string) + " and record " + recordID(value, 1) + " (its agent_output)"

	_, err = resultRootOf(value)
	require.ErrorIs(t, err, ErrRefused)
	assert.Contains(t, err.Error(), want)
	assert.NotContains(t, err.Error(), "statement")

	// Build: the refusal is the page's (a diagnostic page, since a bundle
	// with no checkpoint does not verify as a whole).
	_, err = Build(raw, View{Card: "outcome", Diagnostic: true})
	require.ErrorIs(t, err, ErrRefused)
	assert.Contains(t, err.Error(), want)

}

// The case-set callers of the root gate (VerifyCaseSet, checkCaseSetView)
// refuse, or read nothing from, a book's Result bundle whose closure reaches
// a second Result: here an own capsule of the profile book whose disclosed
// agent_input is a Result document.
func TestACaseSetIsNotReadFromABundleWithASecondResult(t *testing.T) {
	f := newCaseFixture(t)
	s := f.sealSet(threeCases, CasePayloadsNone, CaseSetSelection{Kind: CaseSetSelectionAll}, nil, nil)
	identity, err := emit.NewEd25519SigningIdentity(caseKey(1))
	require.NoError(t, err)
	seal := func(_ evidencebook.Header, header []byte) (emit.Result, error) {
		in := emit.SealInput{Capsule: emit.Input{ActionID: "second-result", ActionType: emit.ActionTypeFYI, Operator: "tau2-demo", Developer: "report-test", Timestamp: f.clock},
			Payload: map[string]any{"result_version": evidenceresult.Version}, Identity: identity}
		in.Capsule.Extensions = append(in.Capsule.Extensions, emit.Extension{Name: evidencebook.RecordHeaderMember, Value: header})
		return emit.Seal(in)
	}
	// The payload is its own canonical form; bound to agent_input_digest, a
	// bundle with payloads=all discloses it as the capsule's agent_input.
	original := []artifact.Artifact{{Name: "payload", Binding: artifact.PayloadDigest, State: artifact.Present, Content: []byte(`{"result_version":"` + evidenceresult.Version + `"}`)}}
	second, err := f.profile.AppendCapsule(f.ctx, evidencebook.Entry{RecordType: recordTypeOwnCapsule, EpistemicType: evidencebook.ProducerClaim, Links: []evidencebook.Link{}}, original, seal)
	require.NoError(t, err)
	raw := f.resultBundle(caseResult(t, s.set, s.citedAll(), true), append(s.links(), second.RecordID))
	value := decode(t, raw)
	want := "the bundle carries two Result documents: root " + value["root"].(string) + " and record " + second.RecordID + " (its agent_input)"

	_, err = VerifyCaseSet(raw, CaseSetOptions{CheckpointKey: holderKeyID()})
	require.Error(t, err)
	assert.Contains(t, err.Error(), want)

	// checkCaseSetView reads no Result from a root the gate refuses, so it
	// does not take this for a report over case books (which would need
	// View.CaseSet) and returns nothing; Build has refused the bundle first.
	require.NoError(t, checkCaseSetView(raw, View{}, &Page{bundle: value}))
	_, err = Build(raw, View{Card: "outcome"})
	require.ErrorIs(t, err, ErrRefused)
	assert.Contains(t, err.Error(), want)

	// Without the second Result the same Result is a report over case books.
	plain := f.resultBundle(caseResult(t, s.set, s.citedAll(), true), s.links())
	err = checkCaseSetView(plain, View{}, &Page{bundle: decode(t, plain)})
	require.ErrorIs(t, err, ErrRefused)
	assert.Contains(t, err.Error(), "the Result cites case books")
}

// The gate reads only members whose disclosure matched their commitment
// (evidenceresult.RootOf): a mismatched member carries no Result, on the root
// or on any other record. Only a diagnostic page reaches the gate with one,
// since verification refuses such a bundle first otherwise.
func TestAMismatchedMemberCarriesNoResult(t *testing.T) {
	type doc = map[string]interface{}
	result := doc{"result_version": evidenceresult.Version}

	root := sealedBundle(t, sealedRecord{output: result})
	root["disclosures"].(map[string]interface{})[root["root"].(string)].(map[string]interface{})["agent_output"] = doc{"result_version": evidenceresult.Version, "edited": true}
	want := "its disclosed agent_output does not match its commitment (disclosure_mismatch), so no Result it carries is read"
	_, err := resultRootOf(root)
	require.ErrorIs(t, err, ErrRefused)
	assert.Contains(t, err.Error(), want)
	assert.NotContains(t, err.Error(), "discloses nothing", "a member the bundle does disclose is not named withheld")
	raw, err := json.Marshal(root)
	require.NoError(t, err)
	page, err := Build(raw, View{Card: "outcome", Diagnostic: true})
	require.ErrorIs(t, err, ErrRefused, "no diagnostic page is rendered from a Result that does not match its commitment")
	assert.Nil(t, page)
	assert.Contains(t, err.Error(), want)

	other := sealedBundle(t, sealedRecord{output: result}, sealedRecord{output: doc{"note": "x"}})
	other["disclosures"].(map[string]interface{})[recordID(other, 1)].(map[string]interface{})["agent_output"] = result
	found, err := resultRootOf(other)
	require.NoError(t, err, "a second record's mismatched member is not a second Result")
	assert.Equal(t, other["root"], found.id)
}

// A book profile's own capsule as root is named for what it is, whether or
// not the bundle discloses its payload; a payload shaped like an
// evidence_result header is not a Result in book form.
func TestResultRootOfNamesAnOwnCapsule(t *testing.T) {
	type doc = map[string]interface{}
	header := doc{"record_type": "own_capsule"}
	_, err := resultRootOf(sealedBundle(t, sealedRecord{header: header, input: doc{"hello": "world"}, withheld: true}))
	require.ErrorIs(t, err, ErrRefused)
	assert.Contains(t, err.Error(), `is not a sealed Evidence Result v0: it is a book record of record_type "own_capsule", not "evidence_result"`)
	_, err = resultRootOf(sealedBundle(t, sealedRecord{header: header, input: doc{
		"record_type": evidencebook.RecordTypeEvidenceResult, "statement": doc{"result_version": "x"},
	}}))
	require.ErrorIs(t, err, ErrRefused)
	assert.Contains(t, err.Error(), `it is a book record of record_type "own_capsule"`)
}

// graph_closure withheld (the bundle declares records of its closure
// missing) is accepted, and said so; fail is refused, as is anything but
// pass on interval coverage or per-record membership. A sealed fixture
// cannot be withheld and still pass membership (its certificate covers every
// record), so the acceptance rule is pinned on the verdicts.
func TestHeldBundleAcceptanceNamesAWithheldClosure(t *testing.T) {
	verdict := func(graph, interval, membership string) aacbundle.VerificationResult {
		return aacbundle.VerificationResult{GraphClosure: aacbundle.ClaimResult{Status: graph}, IntervalCoverage: aacbundle.ClaimResult{Status: interval}, PerRecordMembership: aacbundle.ClaimResult{Status: membership}}
	}
	label, err := acceptHeldVerification(verdict("pass", "pass", "pass"))
	require.NoError(t, err)
	assert.Equal(t, "pass", label)
	label, err = acceptHeldVerification(verdict("withheld", "pass", "pass"))
	require.NoError(t, err)
	assert.Equal(t, "graph_closure withheld", label)
	for _, v := range []aacbundle.VerificationResult{verdict("fail", "pass", "pass"), verdict("pass", "withheld", "pass"), verdict("pass", "pass", "fail"), verdict("withheld", "pass", "withheld")} {
		_, err = acceptHeldVerification(v)
		require.ErrorIs(t, err, ErrRefused, "%+v", v)
		assert.Contains(t, err.Error(), "nothing was rendered")
	}
}

// A claim may cite the id a request seals to on a plain profile; on a book
// profile the request's own capsule carries that id as its header's
// subject_ref, so a bundle holding that capsule supports the claim.
func TestUnsupportedClaimsReadsAnOwnCapsulesSubject(t *testing.T) {
	plain, own := strings.Repeat("a", 64), strings.Repeat("b", 64)
	claims := []evidenceresult.Claim{{Evidence: []string{plain}}}
	bare := map[string]interface{}{"records": []interface{}{map[string]interface{}{"capsule_id": own}}}
	assert.Equal(t, 1, unsupportedClaims(bare, claims), "a capsule that names nothing does not hold another id")
	assert.Equal(t, 1, unsupportedClaims(bare, []evidenceresult.Claim{{}}), "a claim citing nothing is unsupported")
	headed := map[string]interface{}{"records": []interface{}{map[string]interface{}{
		"capsule_id":                    own,
		evidencebook.RecordHeaderMember: map[string]interface{}{"record_type": "own_capsule", "subject_ref": plain},
	}}}
	assert.Equal(t, 1, unsupportedClaims(headed, claims), "a claim cites an own capsule by its record id, not the sealed id")
	assert.Equal(t, 0, unsupportedClaims(headed, []evidenceresult.Claim{{Evidence: []string{own}}}))
	// A wrapper's disclosed header stands for the published capsule it names.
	wrapped := map[string]interface{}{
		"records": []interface{}{map[string]interface{}{"capsule_id": own}},
		"disclosures": map[string]interface{}{own: map[string]interface{}{"agent_input": map[string]interface{}{
			"record_type": recordTypePublished, "subject_ref": plain, "payload_commitments": []interface{}{plain},
		}}},
	}
	assert.Equal(t, 0, unsupportedClaims(wrapped, claims))
	// Only a published or backfilled wrapper does: another record's header
	// naming the id does not.
	closing := map[string]interface{}{
		"records": wrapped["records"],
		"disclosures": map[string]interface{}{own: map[string]interface{}{"agent_input": map[string]interface{}{
			"record_type": "close", "subject_ref": plain, "payload_commitments": []interface{}{plain},
		}}},
	}
	assert.Equal(t, 1, unsupportedClaims(closing, claims), "only a wrapper stands for the id it names")
	// An own capsule's disclosed agent_input is its payload, which may look
	// like a wrapper's header; it never stands for the id it names.
	posing := map[string]interface{}{
		"records": []interface{}{map[string]interface{}{
			"capsule_id":                    own,
			evidencebook.RecordHeaderMember: map[string]interface{}{"record_type": "own_capsule", "subject_ref": own},
		}},
		"disclosures": wrapped["disclosures"],
	}
	assert.Equal(t, 1, unsupportedClaims(posing, claims), "an own capsule's payload is not read as a header")
}

// hostWording is a wording layer that sets the document title, with its digest.
func hostWording(t *testing.T) *Wording {
	t.Helper()
	pack := `{"wording_pack_version":"aac.wording-pack/v0","id":"example.host/v0","locale":"en","entries":{"page.title":"Monthly outcomes"}}`
	return &Wording{Pack: pack, SHA256: hostWordingDigest(pack)}
}

// A wording pack reaches the runtime, bound to its digest, and its
// page.title is the page title; the contract report is selected by the
// empty contract-report/v1 block the embedded bundle carries.
func TestBuildCarriesAWordingPackAndTheContractReport(t *testing.T) {
	raw := mustRead(t, filepath.Join(presentationDir, "4-monthly-outcome", "bundle.json"))
	wording := hostWording(t)
	page, err := Build(raw, View{Card: "outcome", Wording: wording, ContractReport: true})
	require.NoError(t, err)
	assert.Equal(t, "VALID", page.Verdict)
	html := string(page.HTML)
	assert.Contains(t, html, "<title>Monthly outcomes</title>")
	options, err := canonical.JCS(map[string]interface{}{"audience": "*", "format": "html", "trust": map[string]interface{}{"copy": "shared"}, "wording": map[string]interface{}{"pack": wording.Pack, "sha256": wording.SHA256}})
	require.NoError(t, err)
	assert.Contains(t, html, `renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, `+strings.NewReplacer("<", `\u003c`, ">", `\u003e`, "&", `\u0026`).Replace(string(options))+`);`)
	embedded, err := embeddedBundle(page.HTML)
	require.NoError(t, err)
	assert.Equal(t, map[string]interface{}{}, embedded["extensions"].(map[string]interface{})[contractReportExtension])

	// The fixture's bundle already carries the empty block, so the selection
	// is recorded in it and View.ContractReport adds nothing; the wording
	// pack changes the page, not the bundle it embeds.
	plain, err := Build(raw, View{Card: "outcome"})
	require.NoError(t, err)
	worded, err := Build(raw, View{Card: "outcome", Wording: wording})
	require.NoError(t, err)
	assert.NotEqual(t, plain.HTML, worded.HTML)
	assert.Equal(t, plain.BundleDigest, worded.BundleDigest, "a wording pack changes the page, not the bundle it embeds")
	contract, err := Build(raw, View{Card: "outcome", ContractReport: true})
	require.NoError(t, err)
	assert.Equal(t, plain.BundleDigest, contract.BundleDigest, "the bundle already records the contract report")
	assert.Equal(t, string(plain.HTML), string(contract.HTML))

	// A permalink would carry the bundle without the layer, so the worded
	// page gets none; the contract-report selection is in the bundle, so
	// that page does.
	_, err = page.Permalink("")
	require.ErrorIs(t, err, ErrRefused)
	assert.Contains(t, err.Error(), "wording layer")
	_, err = contract.Permalink("")
	require.NoError(t, err)

	// The page with the wording pack is sealed and checked like any other.
	book := newBook(t)
	_, err = SealPage(t.Context(), book, page.HTML)
	require.NoError(t, err)
	check, err := CheckPage(t.Context(), book, page.HTML)
	require.NoError(t, err)
	assert.Equal(t, PageMatch, check.Outcome)
}

// documentTitle is the text of the page's one <title>, as written.
func documentTitle(t *testing.T, page *Page) string {
	t.Helper()
	html := string(page.HTML)
	require.Equal(t, 1, strings.Count(html, "<title>"))
	_, after, _ := strings.Cut(html, "<title>")
	title, _, found := strings.Cut(after, "</title>")
	require.True(t, found)
	return title
}

// The document <title>, which a browser tab shows, is the presentation title
// the page's header is drawn from (capsule-viewer#1080), unless the wording
// pack names a page.title or the page is a diagnostic one.
func TestBuildNamesThePageByItsPresentationTitle(t *testing.T) {
	raw := mustRead(t, bookFormBundle)
	const name = "Support outcomes — 2025-11-01 to 2025-11-30 (UTC)"
	view := func(title string) View {
		return View{Card: "obligation", Presentation: &Presentation{Title: title}}
	}

	page, err := Build(raw, view(name))
	require.NoError(t, err)
	assert.Equal(t, name, documentTitle(t, page))

	page, err = Build(raw, view("Q&A </title><script>x</script>"))
	require.NoError(t, err)
	assert.Equal(t, "Q&amp;A &lt;/title&gt;&lt;script&gt;x&lt;/script&gt;", documentTitle(t, page))

	carried := edited(t, raw, func(value map[string]interface{}) {
		value["extensions"].(map[string]interface{})[presentation.PresentationExtension] = map[string]interface{}{"title": name}
	})
	page, err = Build(carried, View{Card: "obligation"})
	require.NoError(t, err)
	assert.Equal(t, name, documentTitle(t, page), "a block the bundle already carries names the page too")

	for what, v := range map[string]View{
		"no presentation":       {Card: "obligation"},
		"no title in it":        {Card: "obligation", Presentation: &Presentation{ProducerDisplayName: "Demo Co"}},
		"a title of only space": view("  "),
	} {
		page, err = Build(raw, v)
		require.NoError(t, err, what)
		assert.Equal(t, "Evidence Graph", documentTitle(t, page), what)
	}

	worded := view(name)
	worded.Wording = hostWording(t)
	page, err = Build(raw, worded)
	require.NoError(t, err)
	assert.Equal(t, "Monthly outcomes", documentTitle(t, page), "the pack's page.title is the host's own choice")

	pack := `{"wording_pack_version":"aac.wording-pack/v0","id":"example.host/v0","locale":"en","entries":{"page.heading":"Outcomes"}}`
	worded.Wording = &Wording{Pack: pack, SHA256: hostWordingDigest(pack)}
	page, err = Build(raw, worded)
	require.NoError(t, err)
	assert.Equal(t, name, documentTitle(t, page), "a pack with no page.title leaves the presentation title")

	diagnostic := view(name)
	diagnostic.Wording, diagnostic.Diagnostic = hostWording(t), true
	page, err = Build(tamperedSignature(t), diagnostic)
	require.NoError(t, err)
	assert.Equal(t, diagnosticTitle, documentTitle(t, page))
}

func TestBuildRefusesABadWordingPackOrAnotherContractReportBlock(t *testing.T) {
	raw := mustRead(t, bookFormBundle)
	good := hostWording(t)
	for name, wording := range map[string]*Wording{
		"a digest of other bytes": {Pack: good.Pack, SHA256: strings.Repeat("0", 64)},
		"not a digest":            {Pack: good.Pack, SHA256: "sha256:abc"},
		"not a wording pack":      {Pack: `{"entries":{}}`, SHA256: hostWordingDigest(`{"entries":{}}`)},
	} {
		_, err := Build(raw, View{Card: "outcome", Wording: wording})
		require.ErrorIs(t, err, ErrRefused, name)
		assert.Contains(t, err.Error(), "wording: ", name)
	}
	other := edited(t, raw, func(value map[string]interface{}) {
		value["extensions"].(map[string]interface{})[contractReportExtension] = map[string]interface{}{"grouping": "lines"}
	})
	_, err := Build(other, View{Card: "outcome", ContractReport: true})
	require.ErrorIs(t, err, ErrRefused)
	assert.Contains(t, err.Error(), "already carries a different contract-report/v1 block")
}

func hostWordingDigest(pack string) string {
	sum := sha256.Sum256([]byte(pack))
	return hex.EncodeToString(sum[:])
}

// remoteLoad is a way a page loads from the network: a src, href or action
// that names an http(s) URL, a stylesheet url() or @import. The runtime's own
// source may mention a URL in a comment or as a namespace string (the
// vendored curves name the paper they follow); that loads nothing.
var remoteLoad = regexp.MustCompile(`(?i)\b(src|href|action)\s*=\s*["']?(https?:)?//|url\(\s*["']?(https?:)?//|@import\s+(url\(|["'])|\b(fetch|import)\s*\(\s*["'` + "`" + `]?(https?:)?//|new\s+(WebSocket|EventSource)\s*\(\s*["'` + "`" + `]wss?:|\bXMLHttpRequest\b[^;]{0,80}\bopen\s*\(\s*["'][A-Z]+["']\s*,\s*["'` + "`" + `]https?:`)

func assertLoadsNothing(t *testing.T, html string) {
	t.Helper()
	assert.False(t, remoteLoad.MatchString(html), "the page loads nothing from the network")
}

// An x-deal-v1 deal's bundle is refused, before anything is verified or
// rendered: v1 seals no Evidence Result, and its page reads the v1 deal
// report (evidencebook#485).
func TestBuildRefusesAnXDealV1Bundle(t *testing.T) {
	v1 := edited(t, mustRead(t, bookFormBundle), func(value map[string]interface{}) {
		extensions, _ := value["extensions"].(map[string]interface{})
		if extensions == nil {
			extensions = map[string]interface{}{}
			value["extensions"] = extensions
		}
		extensions["x-deal-v1"] = map[string]interface{}{"sealed_report": "c"}
	})
	page, err := Build(v1, View{Card: "outcome"})
	require.ErrorIs(t, err, ErrRefused)
	assert.Nil(t, page)
	assert.Contains(t, err.Error(), "v1 deal report")
}

// A host's re-check command reaches the page as the render options'
// verifierHint, so the viewer core names it (capsule-viewer#532); a view with
// none passes none.
func TestBuildCarriesTheHostsVerifierHint(t *testing.T) {
	raw := mustRead(t, bookFormBundle)
	with, err := Build(raw, View{Card: "human_role", VerifierHint: "capsulectl verify --bundle report.html"})
	require.NoError(t, err)
	assert.Equal(t, "capsulectl verify --bundle report.html", optionsOf(t, string(with.HTML))["verifierHint"])
	without, err := Build(raw, View{Card: "human_role"})
	require.NoError(t, err)
	assert.NotContains(t, string(without.HTML), `"verifierHint":`, "no host hint, none in the options")
}

// report reads a bundle with evidencebook's VerifyBundle, so the pinned
// evidencebook must be one that holds a bundle to its own limit, not a reply's
// 8 MiB: this module's own users read a case set's bundle of 9 MiB and more
// (evidencebook#1224).
func TestTheEvidencebookThisModulePinsHoldsABundleToItsOwnLimit(t *testing.T) {
	assert.Greater(t, evidencebook.MaxBundleBytes, evidencebook.MaxReplyBytes)
}

// sealedRecord is one record of a sealedBundle: a capsule sealed with input
// as its agent_input and output as its agent_output (nil leaves the member
// out), carrying header as its inline evidence_record_header when set. Each
// member it carries is disclosed unless withheld.
type sealedRecord struct {
	input, output map[string]interface{}
	header        map[string]interface{}
	withheld      bool
}

// sealedBundle is a bundle, decoded as the report decodes one, whose records
// are real capsules, each under its own capsule_id, with every disclosure
// matching its commitment, so that agent-action-capsule's root gate, which
// reads only verified records and matched disclosures, reads them; the first
// record is the root. It is what the gate reads, not a bundle a book wrote:
// it carries no checkpoint, so it does not verify as a whole.
func sealedBundle(t *testing.T, records ...sealedRecord) map[string]interface{} {
	t.Helper()
	identity, err := emit.NewEd25519SigningIdentity(ed25519.NewKeyFromSeed(bytes.Repeat([]byte{7}, ed25519.SeedSize)))
	require.NoError(t, err)
	var list []json.RawMessage
	disclosures := map[string]interface{}{}
	var root string
	for i, r := range records {
		input := emit.Input{ActionID: fmt.Sprintf("root-gate/%d", i), ActionType: emit.ActionTypeFYI, Operator: "report-test", Developer: "report-test",
			Timestamp: time.Date(2026, 12, 4, 12, 0, i, 0, time.UTC)}
		if r.header != nil {
			raw, err := json.Marshal(r.header)
			require.NoError(t, err)
			input.Extensions = append(input.Extensions, emit.Extension{Name: evidencebook.RecordHeaderMember, Value: raw})
		}
		in := emit.SealInput{Capsule: input, Identity: identity}
		if r.input != nil {
			in.Payload = r.input
		}
		if r.output != nil {
			in.AgentOutput = r.output
		}
		sealed, err := emit.Seal(in)
		require.NoError(t, err)
		list = append(list, sealed.Payload)
		if i == 0 {
			root = sealed.CapsuleID
		}
		members := map[string]interface{}{}
		if r.input != nil && !r.withheld {
			members["agent_input"] = r.input
		}
		if r.output != nil && !r.withheld {
			members["agent_output"] = r.output
		}
		if len(members) > 0 {
			disclosures[sealed.CapsuleID] = members
		}
	}
	raw, err := json.Marshal(map[string]interface{}{"root": root, "records": list, "disclosures": disclosures})
	require.NoError(t, err)
	return decode(t, raw)
}

// wordingOfEntries is a pinned wording pack of the given entries.
func wordingOfEntries(t *testing.T, entries map[string]string) *Wording {
	t.Helper()
	pack, err := json.Marshal(map[string]any{"wording_pack_version": "aac.wording-pack/v0", "id": "example.host/v0", "locale": "en", "entries": entries})
	require.NoError(t, err)
	return &Wording{Pack: string(pack), SHA256: hostWordingDigest(string(pack))}
}

// A calendar.* or lane.* key the report views do not read is refused and
// named; the keys they read, and other namespaces, are not (evidencebook#1821).
func TestBuildRefusesAViewKeyTheViewsDoNotRead(t *testing.T) {
	raw := mustRead(t, bookFormBundle)
	build := func(t *testing.T, keys ...string) error {
		entries := map[string]string{}
		for _, key := range keys {
			entries[key] = "{n} sessions"
		}
		_, err := Build(raw, View{Card: "outcome", Wording: wordingOfEntries(t, entries)})
		return err
	}
	longest := "lane." + strings.Repeat("a", 32) + ".title"
	for _, key := range []string{
		"calendar.activty.other", "calendar.month.13", "lane..title", "lane.routed.titel",
		"lane.1bad.title", "lane." + strings.Repeat("a", 33) + ".title",
	} {
		t.Run("refused "+key, func(t *testing.T) {
			err := build(t, key, "calendar.activity.other")
			require.ErrorIs(t, err, ErrRefused)
			assert.EqualError(t, err, `wording: wording pack carries keys the report views do not read (check the spelling): "`+key+`"`)
		})
	}
	t.Run("every refused key is named, sorted", func(t *testing.T) {
		err := build(t, "lane.routed.titel", "calendar.activty.other")
		assert.EqualError(t, err, `wording: wording pack carries keys the report views do not read (check the spelling): "calendar.activty.other", "lane.routed.titel"`)
	})
	t.Run("accepted", func(t *testing.T) {
		require.NoError(t, build(t, "calendar.activity.one", "calendar.activity.other", "calendar.month.12",
			"lane.routed.title", longest, "page.title"))
	})
}

// Every calendar.* and lane.* key the committed packs declare is one the report
// views read.
func TestBuildAcceptsTheCommittedPacksViewKeys(t *testing.T) {
	entries := map[string]string{}
	var walk func(any)
	walk = func(value any) {
		switch v := value.(type) {
		case map[string]any:
			for key, member := range v {
				if strings.HasPrefix(key, "calendar.") || strings.HasPrefix(key, "lane.") {
					entries[key] = "{n}"
				}
				walk(member)
			}
		case []any:
			for _, member := range v {
				walk(member)
			}
		}
	}
	files, err := filepath.Glob("../../packs/*/compiled/*.json")
	require.NoError(t, err)
	for _, file := range files {
		if name := filepath.Base(file); name != "presentation.json" && name != "wording.en.json" {
			continue
		}
		var value any
		require.NoError(t, json.Unmarshal(mustRead(t, file), &value), file)
		walk(value)
	}
	require.Contains(t, entries, "calendar.activity.other")
	require.Contains(t, entries, "lane.routed.title")
	_, err = Build(mustRead(t, bookFormBundle), View{Card: "outcome", Wording: wordingOfEntries(t, entries)})
	require.NoError(t, err)
}

// An unsigned checkpoint makes the verifier withhold interval coverage and
// membership with the one finding checkpoint_unverified: the bundle is
// INCOMPLETE, which the page gate names, so it is not refused here as one that
// does not verify. Anything else withheld, or failed, still is.
func TestAWithheldCoverageIsAcceptedOnlyForAnUnsignedCheckpoint(t *testing.T) {
	claim := func(status string, findings ...string) aacbundle.ClaimResult {
		return aacbundle.ClaimResult{Status: status, Findings: findings}
	}
	result := func(interval, membership aacbundle.ClaimResult) aacbundle.VerificationResult {
		return aacbundle.VerificationResult{GraphClosure: claim("pass"), IntervalCoverage: interval, PerRecordMembership: membership}
	}
	unsigned := claim("withheld", "checkpoint_unverified")
	label, err := acceptHeldVerification(result(unsigned, unsigned))
	require.NoError(t, err)
	assert.Equal(t, VerificationPass, label)
	for name, r := range map[string]aacbundle.VerificationResult{
		"withheld for another reason":    result(claim("withheld", "something_else"), unsigned),
		"withheld with two findings":     result(claim("withheld", "checkpoint_unverified", "something_else"), unsigned),
		"withheld with no finding":       result(claim("withheld"), unsigned),
		"membership failed":              result(unsigned, claim("fail", "checkpoint_unverified")),
		"interval coverage failed":       result(claim("fail"), unsigned),
		"unsigned checkpoint but a miss": result(unsigned, claim("withheld", "missing")),
	} {
		_, err := acceptHeldVerification(r)
		require.Error(t, err, name)
		assert.ErrorIs(t, err, ErrRefused, name)
	}
}
