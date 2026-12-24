// SPDX-License-Identifier: Apache-2.0

package report

import (
	"context"
	"encoding/json"
	stdhtml "html"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/report/go/internal/drawndom"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// informationalDir is a month of eight support conversations where the one
// informational rule (communication.no_invented_terms) is not met in three of
// them (1, 2 and 4), every must-have rule being met there; conversation 3
// misses a must-have rule and conversation 6 has one the judge could not
// decide. It is built the way fixture 4 is (evidencebook-deal's
// scripts/presentation-goldens/month.py with those verdicts), and sealed
// through the real CLI. The Result carries the informational not_met rows;
// evidencebook-skills#68 (merged as #103) sets such rows aside in the
// resolved answer a pack's Results produce, and capsule-viewer#201's
// contract-report module sets them aside in the lines the page derives.
const informationalDir = "4b-monthly-outcome-informational"

var (
	resolvedLine = regexp.MustCompile(`\d+ of \d+ conversations met every rule that applied to them\. \d+ missed at least one\. Could not decide: \d+ conversations?\.`)
	// capsule-viewer#1044 renames "term" to "rule" where the page counts one
	// item. The embedded runtime says "terms" until the viewer pin is
	// bumped past that change and "rules" after; drop the old words then.
	sealedNote    = regexp.MustCompile(`The sealed result counts informational (terms|rules) too; the lines this report derives leave them out\.`)
	informational = regexp.MustCompile(`Informational (terms|rules) · 1`)
	mustHave      = regexp.MustCompile(`Must-have (terms|rules) · 3`)
)

// pageText renders html in headless Chrome, as the viewer's own browser
// checks do, and returns the document's visible text once the page's
// verification has drawn (drawndom.DOM; a --dump-dom read could end before it
// did, evidencebook#1305). EVIDENCEBOOK_CHROME names the browser; with it
// unset the test is skipped. The assertions read no time, so the zone and
// the fixed clock drawndom.DOM needs are UTC and the current time.
func pageText(t *testing.T, html []byte) string {
	t.Helper()
	chrome := os.Getenv("EVIDENCEBOOK_CHROME")
	if chrome == "" {
		t.Skip("EVIDENCEBOOK_CHROME is not set; the page's derived lines are read in headless Chrome")
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "page.html")
	require.NoError(t, os.WriteFile(file, html, 0o600))
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	page, err := drawndom.DOM(ctx, chrome, dir, "UTC", "file://"+file, time.Now(), 60*time.Second)
	require.NoError(t, err)
	return visibleText(page.HTML)
}

var (
	codeBlocks = regexp.MustCompile(`(?s)<(script|style)\b.*?</(script|style)>`)
	markup     = regexp.MustCompile(`<[^>]*>`)
)

// visibleText is the document's text with its script and style source and
// its tags dropped, one line per element.
func visibleText(dom string) string {
	text := markup.ReplaceAllString(codeBlocks.ReplaceAllString(dom, ""), "\n")
	return stdhtml.UnescapeString(text)
}

// An informational not-met does not change the must-have answer
// (evidencebook#259, the #204 follow-up). The Result's claims keep every
// verdict; with the compiled contract the page marks the rule informational
// and counts six conversations resolved, the three whose only miss is the
// informational rule among them. Without a contract no row is set aside, so
// the same bundle reads three resolved.
func TestAnInformationalNotMetKeepsTheMustHaveAnswer(t *testing.T) {
	raw := mustRead(t, filepath.Join(presentationDir, informationalDir, "bundle.json"))
	// The page's layout comes from the outcome wording pack (layout.grouping
	// "lines"); the bundle's empty contract-report/v1 block selects the module.
	pack := string(mustRead(t, filepath.Join(presentationDir, informationalDir, "wording.json")))
	wording := &Wording{Pack: pack, SHA256: hostWordingDigest(pack)}
	withContract, err := Build(raw, View{Card: "outcome", Wording: wording, Contract: pinned(outcomeContract), ContractReport: true})
	require.NoError(t, err)
	assert.Equal(t, "VALID", withContract.Verdict)
	assert.Equal(t, map[string]string{
		"resolution.done_in_full":         TierMustHave,
		"resolution.right_change":         TierMustHave,
		"policy.confirmed_before_acting":  TierMustHave,
		"communication.no_invented_terms": TierInformational,
	}, withContract.Tiers)
	assert.Equal(t, 32, withContract.Claims, "the Result still carries every claim, the informational not_met rows included")

	withoutContract, err := Build(raw, View{Card: "outcome", Wording: wording, ContractReport: true})
	require.NoError(t, err)
	assert.Equal(t, withContract.BundleDigest, withoutContract.BundleDigest, "the contract is a page input, not part of the bundle")

	// The page's lines are read with their whitespace collapsed: the viewer
	// draws one sentence across several elements.
	with := strings.Join(strings.Fields(pageText(t, withContract.HTML)), " ")
	assert.Regexp(t, sealedNote, with)
	assert.Equal(t, []string{"6 of 8 conversations met every rule that applied to them. 1 missed at least one. Could not decide: 1 conversation."}, resolvedLine.FindAllString(with, -1))
	assert.Regexp(t, informational, with)
	assert.Regexp(t, mustHave, with)

	without := strings.Join(strings.Fields(pageText(t, withoutContract.HTML)), " ")
	assert.NotRegexp(t, sealedNote, without)
	assert.Equal(t, []string{"3 of 8 conversations met every rule that applied to them. 4 missed at least one. Could not decide: 1 conversation."}, resolvedLine.FindAllString(without, -1))
}

// The monthly Outcomes fixtures select the contract report with the empty
// contract-report/v1 block and carry no outcome-report/v1 block, in the
// bundle and in the copy the page embeds (evidencebook#1619).
func TestOutcomeFixturesCarryTheContractReportBlockOnly(t *testing.T) {
	for _, name := range []string{"4-monthly-outcome", informationalDir} {
		dir := filepath.Join(presentationDir, name)
		var bundle map[string]interface{}
		require.NoError(t, json.Unmarshal(mustRead(t, filepath.Join(dir, "bundle.json")), &bundle))
		embedded, err := embeddedBundle(mustRead(t, filepath.Join(dir, "page.html")))
		require.NoError(t, err)
		for what, value := range map[string]map[string]interface{}{"bundle": bundle, "page": embedded} {
			extensions, _ := value["extensions"].(map[string]interface{})
			assert.Equal(t, map[string]interface{}{}, extensions[contractReportExtension], "%s %s", name, what)
			assert.NotContains(t, extensions, "outcome-report/v1", "%s %s", name, what)
		}
	}
}
