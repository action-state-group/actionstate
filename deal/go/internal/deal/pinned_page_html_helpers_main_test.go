// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	htmlpkg "html"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/actionstate/report/viewer/go/emitter"
	"github.com/action-state-group/actionstate/report/viewer/go/historyselection"
	"github.com/action-state-group/actionstate/report/viewer/go/pageruntime"
	"github.com/action-state-group/actionstate/report/viewer/go/receipt"
	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	emit "github.com/action-state-group/capsule-evidence/go"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/checkpointed-local-log/go/checkpoint"
	"github.com/action-state-group/checkpointed-local-log/go/mmr"
	"github.com/stretchr/testify/require"
)

// Shared Phase 2 HTML-page pinning helpers (all isolated *_main_test.go files
// using PINNED_GROUP6_MAIN_OUT because PR #4304 raised report/viewer/go in
// deal/go from v0.51.0 to v0.52.0, changing every built offline HTML page).

type pg6HTMLResult struct {
	CSP                   string        `json:"csp,omitempty"`
	Title                 string        `json:"title,omitempty"`
	ThemeCSS              string        `json:"theme_css,omitempty"`
	BundleJCS             string        `json:"bundle_jcs,omitempty"`
	BundleSHA256          string        `json:"bundle_sha256,omitempty"`
	ModuleNames           []string      `json:"module_names,omitempty"`
	RenderOptionsJCS      string        `json:"render_options_jcs,omitempty"`
	RenderOptionsSHA256   string        `json:"render_options_sha256,omitempty"`
	ReturnedPage          *string       `json:"returned_page,omitempty"`
	ReturnedPageLen       *int          `json:"returned_page_len,omitempty"`
	ReturnedPageNil       *bool         `json:"returned_page_nil,omitempty"`
	WitnessTempDirCleaned *bool         `json:"witness_temp_dir_cleaned,omitempty"`
	Err                   *pg6ReportErr `json:"err,omitempty"`
}

func pg6PinHTMLErr(page string, err error) pg6HTMLResult {
	p := page
	l := len(page)
	return pg6HTMLResult{
		ReturnedPage:    &p,
		ReturnedPageLen: &l,
		Err:             pg6ErrVal(err),
	}
}

func pg6PinHTMLBytesErr(page []byte, err error) pg6HTMLResult {
	p := string(page)
	l := len(page)
	isNil := page == nil
	return pg6HTMLResult{
		ReturnedPage:    &p,
		ReturnedPageLen: &l,
		ReturnedPageNil: &isNil,
		Err:             pg6ErrVal(err),
	}
}

func pg6CSPHashSource(body string) string {
	sum := sha256.Sum256([]byte(body))
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}

func pg6ExtractTagBodies(t *testing.T, html, openTag, closeTag string) []string {
	t.Helper()
	var out []string
	offset := 0
	for {
		idx := strings.Index(html[offset:], openTag)
		if idx == -1 {
			return out
		}
		start := offset + idx + len(openTag)
		end := strings.Index(html[start:], closeTag)
		require.NotEqual(t, -1, end, "unterminated %s", openTag)
		out = append(out, html[start:start+end])
		offset = start + end + len(closeTag)
	}
}

func pg6ExtractCSP(t *testing.T, html string) string {
	t.Helper()
	const prefix = `<meta http-equiv="Content-Security-Policy" content="`
	idx := strings.Index(html, prefix)
	require.NotEqual(t, -1, idx, "missing CSP meta tag")
	start := idx + len(prefix)
	end := strings.Index(html[start:], `"`)
	require.NotEqual(t, -1, end, "unterminated CSP content attribute")
	return html[start : start+end]
}

const (
	pg6BootstrapPrefix = `renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, `
	pg6BootstrapSuffix = `);`
)

func pg6BootstrapOptionsRaw(t *testing.T, bootstrap string) string {
	t.Helper()
	require.True(t, strings.HasPrefix(bootstrap, pg6BootstrapPrefix), "unexpected bootstrap prefix: %q", bootstrap)
	require.True(t, strings.HasSuffix(bootstrap, pg6BootstrapSuffix), "unexpected bootstrap suffix: %q", bootstrap)
	return bootstrap[len(pg6BootstrapPrefix) : len(bootstrap)-len(pg6BootstrapSuffix)]
}

const pg6BundleLoaderScript = `window.__BUNDLE__ = JSON.parse(document.currentScript.previousElementSibling.textContent);`

func pg6IsCSPSHA256Source(tok string) bool {
	if !strings.HasPrefix(tok, "'sha256-") || !strings.HasSuffix(tok, "'") {
		return false
	}
	b64 := tok[len("'sha256-") : len(tok)-1]
	raw, err := base64.StdEncoding.DecodeString(b64)
	return err == nil && len(raw) == sha256.Size
}

func pg6IsHTMLTagDelim(b byte) bool {
	return b == '>' || b == '/' || b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f'
}

func pg6FindTagStart(lowerHTML string, offset int, tag string) int {
	for pos := offset; pos < len(lowerHTML); {
		rel := strings.Index(lowerHTML[pos:], tag)
		if rel == -1 {
			return -1
		}
		idx := pos + rel
		after := idx + len(tag)
		if after < len(lowerHTML) && pg6IsHTMLTagDelim(lowerHTML[after]) {
			return idx
		}
		pos = idx + 1
	}
	return -1
}

func pg6ASCIILower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + ('a' - 'A')
		}
	}
	return string(b)
}

// pg6ScanInlineElements scans every <script...> and <style...> element in html
// in document order (jumping past raw-text element bodies to their closing
// tags). Every <style...> must be bare <style>, and every <script...> must be
// either <script type="application/json"> or bare <script>.
func pg6ScanInlineElements(t *testing.T, html string) (jsonScripts, bareScripts, styles []string) {
	t.Helper()
	lower := pg6ASCIILower(html)
	offset := 0
	for {
		scriptAt := pg6FindTagStart(lower, offset, "<script")
		styleAt := pg6FindTagStart(lower, offset, "<style")
		if scriptAt == -1 && styleAt == -1 {
			return jsonScripts, bareScripts, styles
		}
		isScript := styleAt == -1 || (scriptAt != -1 && scriptAt < styleAt)
		tagStart := styleAt
		closeTag := "</style>"
		if isScript {
			tagStart = scriptAt
			closeTag = "</script>"
		}
		openEndRel := strings.IndexByte(html[tagStart:], '>')
		require.NotEqual(t, -1, openEndRel, "unterminated opening tag at %d", tagStart)
		openTag := html[tagStart : tagStart+openEndRel+1]
		bodyStart := tagStart + openEndRel + 1
		closeRel := strings.Index(lower[bodyStart:], closeTag)
		require.NotEqual(t, -1, closeRel, "unterminated %s element", openTag)
		body := html[bodyStart : bodyStart+closeRel]
		offset = bodyStart + closeRel + len(closeTag)

		if !isScript {
			require.Equal(t, "<style>", openTag, "unexpected <style> opening tag %q", openTag)
			styles = append(styles, body)
			continue
		}
		switch openTag {
		case `<script type="application/json">`:
			jsonScripts = append(jsonScripts, body)
		case `<script>`:
			bareScripts = append(bareScripts, body)
		default:
			require.Failf(t, "unexpected script element", "opening tag %q is neither <script> nor <script type=\"application/json\">", openTag)
		}
	}
}

// pg6LinkedViewerModules loads every presentation module directly from the
// linked report/viewer/go packages (never from the deal functions under test),
// returning name -> linked emitter.Module and exact script code -> name maps.
func pg6LinkedViewerModules(t *testing.T) (byName map[string]emitter.Module, nameByCode map[string]string) {
	t.Helper()
	byName = map[string]emitter.Module{}
	nameByCode = map[string]string{}
	add := func(id string, mod emitter.Module) {
		require.NotEmpty(t, id, "linked viewer module ID must be non-empty")
		code := string(mod.Code)
		require.NotEmpty(t, code, "linked viewer module %q code must be non-empty", id)
		_, dupName := byName[id]
		require.False(t, dupName, "duplicate linked viewer module ID %q", id)
		_, dupCode := nameByCode[code]
		require.False(t, dupCode, "duplicate linked viewer module code for %q", id)
		byName[id] = mod
		nameByCode[code] = id
	}
	for _, kind := range receipt.Kinds {
		id, err := receipt.ID(kind)
		require.NoError(t, err)
		mod, err := receipt.Module(kind)
		require.NoError(t, err)
		add(id, mod)
	}
	histID, err := historyselection.ID()
	require.NoError(t, err)
	histMod, err := historyselection.Module()
	require.NoError(t, err)
	add(histID, histMod)
	return byName, nameByCode
}

// pg6VerifyAndStripCSP verifies that:
//   - every fixed directive (default-src, img-src, connect-src, base-uri, form-action) is present,
//   - script-src holds exactly the sha256 hashes of bareScripts and nothing else,
//   - style-src holds the sha256 hash of every inline <style> and otherwise only sha256 sources,
//
// and returns the CSP string with all sha256 sources removed while keeping
// every directive and every non-sha256 source intact.
func pg6VerifyAndStripCSP(t *testing.T, csp string, bareScripts, styles []string) string {
	t.Helper()
	parts := strings.Split(csp, ";")
	dirs := make(map[string][]string, len(parts))
	stripped := make([]string, 0, len(parts))
	for _, part := range parts {
		fields := strings.Fields(part)
		require.NotEmpty(t, fields, "empty CSP directive in %q", csp)
		name := fields[0]
		sources := fields[1:]
		_, dup := dirs[name]
		require.False(t, dup, "duplicate CSP directive %q", name)
		dirs[name] = sources

		kept := make([]string, 0, len(sources))
		for _, s := range sources {
			if !pg6IsCSPSHA256Source(s) {
				kept = append(kept, s)
			}
		}
		if len(kept) == 0 {
			stripped = append(stripped, name)
		} else {
			stripped = append(stripped, name+" "+strings.Join(kept, " "))
		}
	}

	for _, fixed := range []string{"default-src", "img-src", "connect-src", "base-uri", "form-action"} {
		_, present := dirs[fixed]
		require.True(t, present, "CSP missing required fixed directive %q", fixed)
	}

	scriptSources, hasScriptSrc := dirs["script-src"]
	require.True(t, hasScriptSrc, "CSP missing script-src directive")
	wantScriptHashes := make([]string, 0, len(bareScripts))
	seenScriptHash := map[string]bool{}
	for _, sc := range bareScripts {
		h := pg6CSPHashSource(sc)
		if !seenScriptHash[h] {
			seenScriptHash[h] = true
			wantScriptHashes = append(wantScriptHashes, h)
		}
	}
	require.Len(t, wantScriptHashes, len(bareScripts), "bare scripts must have distinct hashes")
	require.Equal(t, wantScriptHashes, scriptSources, "script-src must hold exactly the hashes of loader, runtime, modules, and bootstrap and nothing else")

	styleSources, hasStyleSrc := dirs["style-src"]
	require.True(t, hasStyleSrc, "CSP missing style-src directive")
	require.NotEmpty(t, styleSources, "style-src must not be empty")
	styleSet := make(map[string]bool, len(styleSources))
	for _, src := range styleSources {
		require.True(t, pg6IsCSPSHA256Source(src), "style-src must contain only sha256 sources, got %q", src)
		require.False(t, styleSet[src], "duplicate source %q in style-src", src)
		styleSet[src] = true
	}
	for i, st := range styles {
		want := pg6CSPHashSource(st)
		require.True(t, styleSet[want], "style-src missing hash %s for inline <style> %d", want, i)
	}

	return strings.Join(stripped, "; ")
}

// pg6PinHTML verifies every structural, runtime, module, and CSP invariant of
// an emitted offline HTML page against the linked viewer packages and returns
// its viewer-version-stable pinned slots (module names in order, CSP without
// sha256 hashes, title, theme CSS, bundle data, and render options).
func pg6PinHTML(t *testing.T, html string) pg6HTMLResult {
	t.Helper()
	require.True(t, strings.HasPrefix(html, "<!doctype html>"), "HTML must start with doctype")

	csp := pg6ExtractCSP(t, html)
	titles := pg6ExtractTagBodies(t, html, "<title>", "</title>")
	require.Len(t, titles, 1, "expected exactly one <title>")

	jsonScripts, bareScripts, styles := pg6ScanInlineElements(t, html)
	require.Len(t, styles, 2, "expected shell style + theme style")
	require.Len(t, jsonScripts, 1, "expected exactly one JSON bundle data element")
	bundleJCS, bundleDig := pg3RawJCS(t, []byte(jsonScripts[0]))

	extracted, err := emitter.ExtractBundle([]byte(html))
	require.NoError(t, err)
	extractedJCS, _ := pg3RawJCS(t, extracted)
	require.Equal(t, bundleJCS, extractedJCS, "emitter.ExtractBundle must match embedded JSON data element")

	require.GreaterOrEqual(t, len(bareScripts), 3, "expected bundle loader, core runtime, >=0 modules, and bootstrap")
	require.Equal(t, pg6BundleLoaderScript, bareScripts[0], "first bare script must be the bundle loader")
	require.Equal(t, string(pageruntime.IIFE), bareScripts[1], "runtime script must equal linked pageruntime.IIFE")

	byName, nameByCode := pg6LinkedViewerModules(t)
	modScripts := bareScripts[2 : len(bareScripts)-1]
	modNames := make([]string, 0, len(modScripts))
	linkedMods := make([]emitter.Module, 0, len(modScripts))
	for i, modScript := range modScripts {
		name, ok := nameByCode[modScript]
		require.True(t, ok, "module script %d does not equal any linked viewer module", i)
		linkedMod := byName[name]
		require.Equal(t, string(linkedMod.Code), modScript, "module script %d must equal linked viewer module %q", i, name)
		modNames = append(modNames, name)
		linkedMods = append(linkedMods, linkedMod)
	}

	bootstrap := bareScripts[len(bareScripts)-1]
	optsRaw := pg6BootstrapOptionsRaw(t, bootstrap)
	optsJCS, optsDig := pg3RawJCS(t, []byte(optsRaw))
	require.Len(t, bareScripts, 3+len(modNames), "page must contain no bare <script> element besides loader, runtime, modules, and bootstrap")

	strippedCSP := pg6VerifyAndStripCSP(t, csp, bareScripts, styles)

	// Rebuild the full page directly from the linked viewer using the extracted
	// parts (bundle, unescaped title, theme CSS, bootstrap, pageruntime.IIFE +
	// SHA256, and linked modules of the pinned names in order) and require
	// byte-for-byte equality with the whole page under test, with nothing blanked.
	bundleObj := pg6DecodeJSON(t, []byte(jsonScripts[0]))
	expectedPage, err := emitter.EmitEvidenceGraphHTMLWithOptions(bundleObj, pageruntime.IIFE, emitter.Options{
		Title:             htmlpkg.UnescapeString(titles[0]),
		ThemeCSS:          styles[1],
		CoreRuntimeSHA256: pageruntime.SHA256,
		Modules:           linkedMods,
		Bootstrap:         bootstrap,
	})
	require.NoError(t, err, "linked viewer EmitEvidenceGraphHTMLWithOptions must rebuild page")
	require.Equal(t, expectedPage, html, "page under test must equal linked viewer page byte for byte")

	return pg6HTMLResult{
		CSP:                 strippedCSP,
		Title:               titles[0],
		ThemeCSS:            styles[1],
		BundleJCS:           bundleJCS,
		BundleSHA256:        bundleDig,
		ModuleNames:         modNames,
		RenderOptionsJCS:    optsJCS,
		RenderOptionsSHA256: optsDig,
	}
}

// pg6PinOwnV1HTML verifies and pins an own-copy HTML page from v1ReportPage /
// v1ReportPageJudged, where deal_v1_page.go:91 stamps each pass/fail check in
// stampedChecks with wall-clock ranAt := time.Now().
//
// Before normalizing the timestamp, it checks:
//  1. Every stampedChecks entry with status "pass" or "fail" carries
//     "by":"capsulectl" and "at" formatted strictly as UTC RFC3339 inside
//     [before, after], sharing a single timestamp value stampTS.
//  2. Non-pass/fail entries and witnesses carry neither "by" nor "at".
//  3. The real un-normalized bootstrap <script> body hashes to a CSP hash
//     source appearing exactly once in the real HTML's CSP meta tag.
//
// It then replaces ONLY that verified stampTS inside the bootstrap script with
// 2026-02-10T12:00:00Z, updates ONLY that bootstrap script's CSP hash token,
// and passes the resulting normalized HTML to pg6PinHTML, where the whole page
// is compared byte for byte with the linked viewer's page (not with a pinned
// file) while the pinned file fixes the viewer-version-stable slots.
func pg6PinOwnV1HTML(t *testing.T, html string, before, after time.Time) pg6HTMLResult {
	t.Helper()
	_, scripts, _ := pg6ScanInlineElements(t, html)
	require.GreaterOrEqual(t, len(scripts), 3)
	rawBootstrap := scripts[len(scripts)-1]
	optsRaw := pg6BootstrapOptionsRaw(t, rawBootstrap)

	optsMap := pg6DecodeJSON(t, []byte(optsRaw))
	vr, ok := optsMap["verifierReport"].(map[string]any)
	require.True(t, ok, "verifierReport must be a JSON object in renderOptions")

	stampTS := ""
	stampedCount := 0
	for _, name := range stampedChecks {
		rawCheck, present := vr[name]
		if !present {
			continue
		}
		chk, isMap := rawCheck.(map[string]any)
		if !isMap {
			continue
		}
		status, _ := chk["status"].(string)
		if status == "pass" || status == "fail" {
			by, byOK := chk["by"].(string)
			require.True(t, byOK, "check %s must carry 'by'", name)
			require.Equal(t, ownCheckProgram, by, "check %s 'by' must be %q", name, ownCheckProgram)
			atStr, atOK := chk["at"].(string)
			require.True(t, atOK, "check %s must carry 'at'", name)
			pg6CheckRFC3339SecInWindow(t, atStr, before, after)
			if stampTS == "" {
				stampTS = atStr
			} else {
				require.Equal(t, stampTS, atStr, "all stamped checks must share one ranAt timestamp")
			}
			stampedCount++
		} else {
			_, hasBy := chk["by"]
			_, hasAt := chk["at"]
			require.False(t, hasBy, "unstamped check %s must not carry 'by'", name)
			require.False(t, hasAt, "unstamped check %s must not carry 'at'", name)
		}
	}
	if wit, ok := vr["witnesses"].(map[string]any); ok {
		_, hasBy := wit["by"]
		_, hasAt := wit["at"]
		require.False(t, hasBy, "witnesses must not carry 'by'")
		require.False(t, hasAt, "witnesses must not carry 'at'")
	}

	if stampedCount == 0 {
		return pg6PinHTML(t, html)
	}

	origCSPHash := pg6CSPHashSource(rawBootstrap)
	csp := pg6ExtractCSP(t, html)
	require.Equal(t, 1, strings.Count(csp, origCSPHash), "real bootstrap CSP hash must appear once in CSP")

	needle := `"at":"` + stampTS + `"`
	const fixedNeedle = `"at":"2026-02-10T12:00:00Z"`
	require.Equal(t, stampedCount, strings.Count(rawBootstrap, needle), "exact stamped check count in bootstrap")
	normBootstrap := strings.ReplaceAll(rawBootstrap, needle, fixedNeedle)
	normCSPHash := pg6CSPHashSource(normBootstrap)

	normHTML := strings.Replace(html, rawBootstrap, normBootstrap, 1)
	normHTML = strings.Replace(normHTML, origCSPHash, normCSPHash, 1)
	return pg6PinHTML(t, normHTML)
}

// pg6BuildV1BundleForRole builds a deterministic x-deal-v1 bundle for either
// the buyer or seller of a synthetic agreed deal, using fixed keys and clock.
func pg6BuildV1BundleForRole(t *testing.T, label, role, audience string) []byte {
	t.Helper()
	ctx := t.Context()
	h := pg3MakeAgreedDeal(t, label, false)
	party := h.buyer
	if role == dealRoleSeller {
		party = h.seller
	}
	d, err := party.session.v1DealOf(ctx, h.dealID)
	require.NoError(t, err)
	require.NotNil(t, d)

	at := party.now.UTC().Truncate(time.Second)
	prov := &xdealv1.StatusProvider{Shelf: party.session.shelf, OfferPair: party.session.sentOfferPair}
	rc := xdealv1.ReportCopy{
		Audience: audience,
		Nonce:    pg3Hex32("pg6-v1-bundle-nonce:" + label + ":" + role + ":" + audience),
		AsOf:     at.Format("2006-01-02T15:04:05Z"),
	}
	snap, err := prov.ReportSnapshot(ctx, d.OwnLogID, rc)
	require.NoError(t, err)
	pair, digest, err := party.session.sealV1Report(party.session.p, snap.Report, at)
	require.NoError(t, err)
	bundle, err := party.session.v1ReportBundle(ctx, d.OwnLogID, snap, pair, digest, nil, nil, false, nil)
	require.NoError(t, err)
	return bundle
}

// pg6BuildDeterministicV0WithWitness builds a deterministic x-deal-v0 book
// deal with an offline-witnessed cadence chain covering its checkpoint,
// returning the unsealed report bundle and a *v0PageWitness (with directory
// file in t.TempDir()) so dealReportHTML verifies the witness offline.
// pg6SealDeterministicV0Bundle builds a 100% deterministic, cryptographically
// valid x-deal-v0 report bundle with a standalone x-deal-report/v0 sealed at
// pg6BaseTime (zero wall clock), so dealCopyPageGate and selfVerifyReport both
// pass with verdict VALID. When tamperAskedBeforeSeal is true, asked_opening.text
// is mutated before sealing the standalone report so dealCopyPageGate still
// passes while dealPageOpenings refuses the commitment mismatch.
func pg6SealDeterministicV0Bundle(t *testing.T, d *pg6V0Deal, audience, verifyCmd, referee string, tamperAskedBeforeSeal bool) map[string]any {
	t.Helper()
	ctx := t.Context()
	d.session.reportAt = pg6BaseTime
	rep := buildDealReport(d.events, cli.ProfileRulesChecker{})
	b, err := d.session.dealReportBundle(ctx, d.events, rep, audience, verifyCmd, false, referee)
	require.NoError(t, err)

	exts, ok := b["extensions"].(map[string]any)
	require.True(t, ok)
	ext, ok := exts[dealprofile.Profile].(map[string]any)
	require.True(t, ok)
	if tamperAskedBeforeSeal {
		ao, aoOK := ext["asked_opening"].(map[string]any)
		require.True(t, aoOK)
		ao["text"] = "Tampered asked words before sealing"
	}

	bound, err := dealBoundCheckpoint(b)
	require.NoError(t, err)
	req, err := d.session.reportRequest(dealprofile.Report{
		DealID:     d.dealID,
		Audience:   audience,
		Body:       ext,
		Checkpoint: bound,
		Referee:    referee,
	}, pg6BaseTime)
	require.NoError(t, err)
	rec, err := cli.Seal(req, d.ownKey)
	require.NoError(t, err)
	capsule, err := cli.DecodeBundleJSON(rec.Capsule)
	require.NoError(t, err)
	capsule["signature"] = hex.EncodeToString(rec.ProducerEnvelope)
	capsule["key_id"] = pg3PubHex(d.ownKey)
	input, err := cli.DecodeBundleJSON(req.Payload)
	require.NoError(t, err)

	exts[dealprofile.Profile] = map[string]any{dealprofile.ReportPointer: rec.CapsuleID}
	exts[dealprofile.ReportExtension] = map[string]any{"record": capsule, "agent_input": input}

	raw, err := json.Marshal(b)
	require.NoError(t, err)
	decoded, err := cli.DecodeBundleJSON(raw)
	require.NoError(t, err)
	require.NoError(t, checkProducedReport(decoded))
	return decoded
}

// pg6BuildMLDSABundleWithoutEmbeddedKey builds a deterministic ML-DSA-65
// signed bundle without the core-emitted record-keys/v1 extension (matching a
// deal shelf bundle whose ML-DSA key lives only in profile trusted_cose_keys).
// Without withPageKeys, refuseMLDSAPage refuses it; with withPageKeys,
// refuseMLDSAPage passes, selfVerifyReport returns VALID, and pageRecordKeys
// populates CandidateKeys.
func pg6BuildMLDSABundleWithoutEmbeddedKey(t *testing.T, label string) (bundleJSON []byte, coseKeyHex string) {
	t.Helper()
	raw, keyHex := pg6BuildMLDSABundle(t, "noembed-"+label)
	val, err := cli.DecodeBundleJSON(raw)
	require.NoError(t, err)
	if exts, ok := val["extensions"].(map[string]any); ok {
		delete(exts, "record-keys/v1")
	}
	stripped, err := json.Marshal(val)
	require.NoError(t, err)
	return stripped, keyHex
}

// pg6BuildDeterministicV0WithWitness builds a deterministic x-deal-v0 book
// deal with an offline-witnessed cadence chain covering its checkpoint,
// returning a deterministically sealed standalone report bundle and a
// *v0PageWitness so dealReportHTML verifies the witness offline.
func pg6BuildDeterministicV0WithWitness(t *testing.T, label, dealID string) (map[string]any, *v0PageWitness) {
	t.Helper()
	ctx := t.Context()
	d := pg6NewV0BookDeal(t, label, dealID, dealRoleBuyer, false)

	// Cut a cadence tick covering the deal book's checkpoint and store an
	// offline witness receipt signed by a synthetic deterministic witness key.
	witKey := pg3Ed25519Key("pg6-v0-witness:" + label)
	const tsURL = "https://witness.pg6.example"
	d.session.p.Checkpoint.Endpoint = tsURL
	d.session.p.Checkpoint.PublicKey = pg3PubHex(witKey)
	d.session.dp.Checkpoint.Endpoint = tsURL
	d.session.dp.Checkpoint.PublicKey = pg3PubHex(witKey)

	cad, _, err := d.session.cadenceOf(ctx)
	require.NoError(t, err)
	tickAt := pg6BaseTime.Add(10 * time.Minute)
	d.now = tickAt
	_, err = cad.Tick(ctx, tickAt)
	require.NoError(t, err)
	tick, ok, err := cad.Last(ctx)
	require.NoError(t, err)
	require.True(t, ok, "expected a cadence tick after cad.Tick")

	rec, err := checkpoint.ParseRecord(tick.Checkpoint)
	require.NoError(t, err)
	cadEntry, err := rec.EntryHash()
	require.NoError(t, err)
	receiptBytes := pg6MintWitnessReceipt(t, cadEntry, witKey, tickAt, tick.Checkpoint)
	chk, err := cad.Witnessed(ctx, tick.N, evidencebook.WitnessReceipt{
		TSURL:     tsURL,
		EntryHash: hex.EncodeToString(cadEntry),
		Receipt:   receiptBytes,
		LeafIndex: 0,
		TreeSize:  1,
	})
	require.NoError(t, err)
	require.Equal(t, evidencebook.WitnessVerified, chk.State)

	b := pg6SealDeterministicV0Bundle(t, d, dealprofile.AudienceKeep, "capsulectl deal verify --bundle receipt.html", "", false)
	cpMap, ok := b["checkpoint"].(map[string]any)
	require.True(t, ok)
	cpCose, ok := cpMap["cose"].(string)
	require.True(t, ok)
	dealStmt, err := base64.RawURLEncoding.DecodeString(cpCose)
	require.NoError(t, err)
	rawChain, err := cad.Chain(ctx, dealStmt)
	require.NoError(t, err)
	chainMap, err := bundleValue(rawChain)
	require.NoError(t, err)
	_, block, ok := cadenceExtensionEntry(chainMap)
	require.True(t, ok, "witnessed cadence chain must produce a cadenceExtensionEntry")
	blockRaw, err := json.Marshal(block)
	require.NoError(t, err)
	var decodedBlock map[string]any
	dec := json.NewDecoder(bytes.NewReader(blockRaw))
	dec.UseNumber()
	require.NoError(t, dec.Decode(&decodedBlock))
	proof := &v0ChainProof{Kind: v0ChainProofKind, Chain: decodedBlock}

	dirJSON, err := json.Marshal(map[string]any{
		"witnesses": []map[string]any{{
			"name":        "PG6 Synthetic Witness",
			"endpoint":    tsURL,
			"key_ids":     []string{pg3PubHex(witKey)},
			"own_witness": true,
		}},
	})
	require.NoError(t, err)
	dirPath := pg6WriteFile(t, t.TempDir(), "witnesses.json", dirJSON)
	return b, &v0PageWitness{proof: proof, directory: dirPath}
}

// pg6BuildDeterministicHistoryBundle builds a 100% deterministic sent
// x-history-selection/v0 bundle over two synthetic x-deal-v0 deals (one buyer
// deal and one seller deal) signed by ONE shared holder key at pg6BaseTime and
// checkpointed with LeafFormatCLL02, so verify --bundle returns VALID with
// empty findings.
func pg6BuildDeterministicHistoryBundle(t *testing.T, label string) map[string]any {
	t.Helper()
	ctx := t.Context()

	dir := t.TempDir()
	holderKey := pg3Ed25519Key("pg6-history-holder:" + label)
	cpKey := pg3Ed25519Key("pg6-history-cp:" + label)
	holderSeed := pg6WriteFile(t, dir, "holder.seed", []byte(hex.EncodeToString(holderKey.Seed())))
	cpSeed := pg6WriteFile(t, dir, "cp.seed", []byte(hex.EncodeToString(cpKey.Seed())))
	holderPubHex := pg3PubHex(holderKey)

	makeHistoryMember := func(dealID, role string) map[string]any {
		subDir := t.TempDir()
		p := cli.Profile{
			Name:        "pg6-hist-" + dealID,
			Type:        "sqlite",
			Namespace:   "deal",
			LogID:       dealLogID(dealID),
			Signing:     cli.Secret{File: holderSeed},
			TrustedKeys: []string{holderPubHex},
		}
		p.Connection.Database = filepath.Join(subDir, "deal.db")
		p.Checkpoint.Signing = cli.Secret{File: cpSeed}
		p.Checkpoint.TrustedKeys = []string{pg3PubHex(cpKey)}

		target, err := cli.OpenTarget(ctx, p, cli.UseInitialization)
		require.NoError(t, err)
		defer func() { _ = target.Close() }()
		require.NoError(t, target.Artifacts.Init(ctx))

		ev := pg3FixEvent(dealID, nil, pg6BaseTime, pg6OpenEvent(role))
		payload, err := canonical.JCS(map[string]any{"deal_id": dealID, "kind": ev.Kind, "role": role})
		require.NoError(t, err)
		pub, err := target.Publish(ctx, cli.Request{
			Version: "capsule-seal-request/v1",
			Capsule: emit.Input{
				ActionID:   dealID + "#1",
				ActionType: emit.ActionTypeFYI,
				Operator:   "pg6-history-" + label,
				Developer:  "capsulectl-deal",
				Timestamp:  pg6BaseTime,
			},
			Payload: payload,
		}, holderKey)
		require.NoError(t, err)

		cpSigner, err := checkpoint.NewEd25519Signer(cpKey)
		require.NoError(t, err)
		cfg := checkpoint.DefaultRunnerConfig(p.LogID)
		cfg.LeafFormat = mmr.LeafFormatCLL02
		cfg.Cadence = checkpoint.Config{CadenceEntries: 1, CadenceAge: time.Second}
		runner, err := checkpoint.NewRunner(cfg, target.Log, cpSigner)
		require.NoError(t, err)
		ran, err := runner.RunOnce(ctx, pg6BaseTime)
		require.NoError(t, err)
		require.True(t, ran)

		b, err := cli.AssembleBundle(ctx, target.Artifacts, target.Log, p.LogID, cli.BundleOptions{
			Root:           pub.CapsuleID,
			ClosureDepth:   0,
			Payloads:       "selected",
			WithDisclosure: true,
			Withhold:       map[string]bool{pub.CapsuleID: true},
		})
		require.NoError(t, err)
		b["extensions"] = map[string]any{
			dealprofile.Profile: map[string]any{
				"audience": DealAudienceHistory,
				"deal_id":  dealID,
			},
		}
		raw, err := json.Marshal(b)
		require.NoError(t, err)
		val, err := cli.DecodeBundleJSON(raw)
		require.NoError(t, err)
		return val
	}

	buyerID := "deal-aa11bb22cc33dd44"
	sellerID := "deal-ee55ff6600112233"
	buyerCopy := makeHistoryMember(buyerID, dealRoleBuyer)
	sellerCopy := makeHistoryMember(sellerID, dealRoleSeller)

	deals := map[string]any{
		buyerID:  buyerCopy,
		sellerID: sellerCopy,
	}
	selection := []any{
		map[string]any{"deal_id": buyerID, "bundle_digest": JCSDigest(buyerCopy), "steps_after_checkpoint": 0},
		map[string]any{"deal_id": sellerID, "bundle_digest": JCSDigest(sellerCopy), "steps_after_checkpoint": 0},
	}

	// Seal the history_selection record with the SAME holderKey.
	nonce := pg3Hex32("pg6-history-nonce:" + label)
	recObj := map[string]any{
		"type":      "history_selection",
		"profile":   HistorySelectionExtension,
		"audience":  DealAudienceHistory,
		"nonce":     nonce,
		"selection": selection,
		"recipient": "buyer-b@pg6.example",
	}
	recRaw, err := json.Marshal(recObj)
	require.NoError(t, err)
	recVal, err := cli.DecodeBundleJSON(recRaw)
	require.NoError(t, err)
	payload, err := canonical.JCS(recVal)
	require.NoError(t, err)

	p := cli.Profile{
		Name:        "pg6-history-" + label,
		Type:        "sqlite",
		Namespace:   "deal",
		LogID:       HistoryLogPrefix + nonce,
		Signing:     cli.Secret{File: holderSeed},
		TrustedKeys: []string{holderPubHex},
	}
	p.Connection.Database = filepath.Join(dir, "history.db")
	p.Checkpoint.Signing = cli.Secret{File: cpSeed}
	p.Checkpoint.TrustedKeys = []string{pg3PubHex(cpKey)}

	target, err := cli.OpenTarget(ctx, p, cli.UseInitialization)
	require.NoError(t, err)
	defer func() { _ = target.Close() }()
	require.NoError(t, target.Artifacts.Init(ctx))

	pub, err := target.Publish(ctx, cli.Request{
		Version: "capsule-seal-request/v1",
		Capsule: emit.Input{
			ActionID:   HistoryActionID,
			ActionType: emit.ActionTypeFYI,
			Operator:   "pg6-history-" + label,
			Developer:  "capsulectl-deal",
			Timestamp:  pg6BaseTime,
		},
		Payload: payload,
	}, holderKey)
	require.NoError(t, err)

	cpSigner, err := checkpoint.NewEd25519Signer(cpKey)
	require.NoError(t, err)
	cfg := checkpoint.DefaultRunnerConfig(p.LogID)
	cfg.LeafFormat = mmr.LeafFormatCLL02
	cfg.Cadence = checkpoint.Config{CadenceEntries: 1, CadenceAge: time.Second}
	runner, err := checkpoint.NewRunner(cfg, target.Log, cpSigner)
	require.NoError(t, err)
	ran, err := runner.RunOnce(ctx, pg6BaseTime)
	require.NoError(t, err)
	require.True(t, ran)

	b, err := cli.AssembleBundle(ctx, target.Artifacts, target.Log, p.LogID, cli.BundleOptions{
		Root:           pub.CapsuleID,
		Payloads:       "selected",
		WithDisclosure: true,
	})
	require.NoError(t, err)
	b["extensions"] = map[string]any{
		HistorySelectionExtension: map[string]any{
			"selection_record": pub.CapsuleID,
			"selection":        selection,
			"deals":            deals,
		},
	}
	return b
}

// TestPinnedGroup6READMEAndGuards checks Review Points 7 and 8:
//   - testdata/pinned/group6/README.md explicitly documents that the expected
//     HTML page fixtures come from main and lists every difference from
//     deal/go/v0.51.0 (the viewer's own files from #4304 and the verifier
//     report fields from #4213, #4224 and #4048).
//   - In normal test runs (!pg6AllowGenerate), a leftover generation variable
//     (PINNED_GROUP6_OUT or PINNED_GROUP6_MAIN_OUT) returns an error instead of
//     skipping fixture comparison.
func TestPinnedGroup6READMEAndGuards(t *testing.T) {
	pg6IsolateEnv(t)

	raw, err := os.ReadFile(filepath.Join(pg6Dir, "README.md"))
	require.NoError(t, err)
	readme := string(raw)

	for _, needle := range []string{
		"Pinned to `main`",
		"report_html_main.json",
		"v1_page_html_main.json",
		"history_page_main.json",
		"viewer's own files",
		"report/viewer/go",
		"v0.51.0",
		"v0.52.0",
		"#4304",
		"#4213",
		`"voice"`,
		`"say"`,
		`"reason"`,
		"#4224",
		"x-deal-report/v0",
		"#4048",
		"checkpoint_earlier_form",
		"#3980",
		"charge_stated_on",
		"email_dated",
		"-tags=pinned_group6_gen",
		"pinned_shared_helpers_test.go",
	} {
		require.Contains(t, readme, needle, "README.md must document %q", needle)
	}

	// Verify leftover generation variables error (never skip) in normal runs,
	// and verify pgSharedWriteStaged rejects directory and file symlinks.
	if !pg6AllowGenerate {
		t.Run("leftover_PINNED_GROUP6_OUT_errors", func(t *testing.T) {
			t.Setenv("PINNED_GROUP6_OUT", t.TempDir())
			_, checkErr := pg6CheckCompareEnv("PINNED_GROUP6_OUT")
			require.Error(t, checkErr)
			require.Contains(t, checkErr.Error(), "PINNED_GROUP6_OUT")

			_, crossErr := pg6CheckCompareEnv("PINNED_GROUP6_MAIN_OUT")
			require.Error(t, crossErr)
			require.Contains(t, crossErr.Error(), "PINNED_GROUP6_OUT")
		})
		t.Run("leftover_PINNED_GROUP6_MAIN_OUT_errors", func(t *testing.T) {
			t.Setenv("PINNED_GROUP6_MAIN_OUT", t.TempDir())
			_, checkErr := pg6CheckCompareEnv("PINNED_GROUP6_MAIN_OUT")
			require.Error(t, checkErr)
			require.Contains(t, checkErr.Error(), "PINNED_GROUP6_MAIN_OUT")

			_, crossErr := pg6CheckCompareEnv("PINNED_GROUP6_OUT")
			require.Error(t, crossErr)
			require.Contains(t, crossErr.Error(), "PINNED_GROUP6_MAIN_OUT")
		})
	}
	t.Run("symlink_staging_refused", func(t *testing.T) {
		absFix, aErr := filepath.Abs(pg6Dir)
		require.NoError(t, aErr)
		baseTmp := t.TempDir()

		dirLink := filepath.Join(baseTmp, "dir-link")
		require.NoError(t, os.Symlink(absFix, dirLink))
		require.ErrorContains(t, pgSharedWriteStaged(dirLink, pg6Dir, "report.json", []byte("{}")), "symlink")

		fileDir := filepath.Join(baseTmp, "real-dir")
		require.NoError(t, os.Mkdir(fileDir, 0o700))
		require.NoError(t, os.Symlink(filepath.Join(absFix, "report.json"), filepath.Join(fileDir, "report.json")))
		require.ErrorContains(t, pgSharedWriteStaged(fileDir, pg6Dir, "report.json", []byte("{}")), "symlink")
	})
}

// pg6SignBundleEd25519Key helper keeps imports clean if unused.
var _ = bytes.NewReader
var _ = ed25519.PublicKeySize
