// SPDX-License-Identifier: BSD-3-Clause
package emitter

import (
	"bytes"
	"compress/flate"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/action-state-group/agent-action-capsule/go/canonical"
)

const (
	cspSlot         = "__CSP_SLOT__"
	titleSlot       = "__TITLE_SLOT__"
	themeSlot       = "__THEME_SLOT__"
	bundleSlot      = "__BUNDLE_SLOT__"
	coreRuntimeSlot = "__CORE_RUNTIME_SLOT__"
	moduleSlot      = "__MODULE_SLOT__"
	bootstrapSlot   = "__BOOTSTRAP_SLOT__"

	// DefaultTitle is the page title used when Options.Title is empty.
	DefaultTitle = "Evidence Graph"
	// DefaultBootstrap is the bootstrap script used when Options.Bootstrap is empty.
	DefaultBootstrap = `renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"));`
)

const (
	// MaxPackedBundleBytes bounds what a packed bundle may inflate to, in the
	// browser loader and in ExtractBundle alike (capsulectl's bundle limit).
	MaxPackedBundleBytes = 64 << 20

	// packedDataElement and packedLoader replace the shell's JSON data element
	// and its loader (shell.html) on a packed page: the data element holds the
	// base64 of the raw deflate (RFC 1951) of the bundle JSON, under a type no
	// legacy page uses, and the loader inflates it with DecompressionStream
	// before the bootstrap runs. The sealed bytes are the inflated bytes.
	packedDataElement = `<script type="application/x-aac-bundle-deflate">` + bundleSlot + `</script>`
	packedLoaderBody  = `window.__BUNDLE_READY__ = (async function (el) { if (!el || el.tagName !== "SCRIPT" || el.type !== "application/x-aac-bundle-deflate" || el.textContent.length > 134217728) throw new Error("no packed bundle"); var b = atob(el.textContent.trim()), a = new Uint8Array(b.length); for (var i = 0; i < b.length; i++) a[i] = b.charCodeAt(i); var r = new Blob([a]).stream().pipeThrough(new DecompressionStream("deflate-raw")).getReader(), n = 0, c = []; for (;;) { var x = await r.read(); if (x.done) break; n += x.value.length; if (n > 67108864) { await r.cancel(); throw new Error("packed bundle is over 64 MiB"); } c.push(x.value); } return JSON.parse(new TextDecoder("utf-8", { fatal: true, ignoreBOM: true }).decode(await new Blob(c).arrayBuffer())); })(document.currentScript.previousElementSibling);`
	// packedFailure is what the page shows when the packed block cannot be
	// read: the page fails closed and renders nothing from it.
	packedFailure = `document.getElementById("app").textContent = "This report cannot be read: its packed data is damaged or too large. Do not rely on it.";`
)

var slots = []string{cspSlot, titleSlot, themeSlot, bundleSlot, coreRuntimeSlot, moduleSlot, bootstrapSlot}

//go:embed shell.html
var shell string

// runtimeStyleHashes lists the CSP hash sources of the stylesheets the
// reference core runtime inserts as <style> elements at render time. The
// runtime's build (ts/scripts/build-iife.mjs) writes the file, and only a
// refresh of go/pageruntime commits it, with the runtime, so the CSP always
// matches the committed runtime (capsule-viewer#946).
//
//go:embed runtime-style-hashes.txt
var runtimeStyleHashes string

var hexPin = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Module is a digest-pinned script the builder knowingly incorporates.
type Module struct {
	// Code is the script source, inlined byte for byte.
	Code []byte
	// SHA256 is the lowercase hex SHA-256 of Code (a .sha256 pin).
	SHA256 string
	// StyleSHA256 lists the lowercase hex SHA-256 of each stylesheet the
	// module inserts at render time (the manifest's style_sha256). Each is
	// added to the page's style-src.
	StyleSHA256 []string
	// Manifest is the module's presentation manifest as JSON, optional. The
	// emitter does not read it; the offline builder (BuildOfflineHTML)
	// checks that it pins this script and, as a set, these stylesheets.
	Manifest json.RawMessage
}

// Options fills the shell's optional slots. The zero value reproduces the
// default page: title "Evidence Graph", no theme CSS, no modules and the
// renderEvidenceGraph bootstrap.
type Options struct {
	// Title is HTML-escaped into <title>; empty uses DefaultTitle.
	Title string
	// ThemeCSS is placed in the theme <style> element (token overrides).
	ThemeCSS string
	// CoreRuntimeSHA256 is the lowercase hex pin of the core runtime; checked when set.
	CoreRuntimeSHA256 string
	// Modules run after the core runtime, in order.
	Modules []Module
	// Bootstrap is the final script; empty uses DefaultBootstrap.
	Bootstrap string
	// Notices are the banners the page carries around its mount point; the
	// emitter draws them from these facts (notices.go), and a diagnostic
	// page's title wins over Title.
	Notices *Notices
	// Pack writes the bundle as a packed block (packedDataElement): the page
	// is smaller, the sealed bytes are unchanged, and ExtractBundle returns the
	// same JSON. It needs a browser with DecompressionStream, so it is off by
	// default; an unpacked page is what every earlier build wrote.
	Pack bool
}

func replaceSingle(template, placeholder, value string) (string, error) {
	parts := strings.Split(template, placeholder)
	if len(parts) != 2 {
		return "", fmt.Errorf("emitter shell must contain exactly one %s slot", placeholder)
	}
	return parts[0] + value + parts[1], nil
}

func escapeJSONForHTMLScript(json string) string {
	return strings.NewReplacer(
		"<", `\u003c`,
		">", `\u003e`,
		"&", `\u0026`,
		"\u2028", `\u2028`,
		"\u2029", `\u2029`,
	).Replace(json)
}

func escapeHTMLText(value string) string {
	return strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&#34;",
		"'", "&#39;",
	).Replace(value)
}

func cspHashSource(value string) string {
	sum := sha256.Sum256([]byte(value))
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}

// CSPHashSourceFromHex converts a lowercase hex SHA-256 pin (the form of a
// .sha256 file) to the CSP hash source for the same digest.
func CSPHashSourceFromHex(pin string) (string, error) {
	if !hexPin.MatchString(pin) {
		return "", fmt.Errorf("SHA-256 pin must be 64 lowercase hex characters")
	}
	sum, err := hex.DecodeString(pin)
	if err != nil {
		return "", err
	}
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum) + "'", nil
}

// checkInline keeps inline content byte-exact through the HTML parser: no end
// tag or comment opener that moves where the element ends, and no CR or NUL
// that the parser rewrites before the CSP check hashes the text.
func checkInline(name, value, endTag string) error {
	lower := strings.ToLower(value)
	if strings.Contains(lower, endTag) || strings.Contains(lower, "<!--") {
		return fmt.Errorf("%s must not contain %s or <!--", name, endTag)
	}
	if strings.ContainsAny(value, "\r\x00") {
		return fmt.Errorf("%s must not contain CR or NUL characters", name)
	}
	return nil
}

func checkPin(name, pin, value string) error {
	want, err := CSPHashSourceFromHex(pin)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	if want != cspHashSource(value) {
		return fmt.Errorf("%s does not match its SHA-256 pin", name)
	}
	return nil
}

// inlineElements returns the text of every bare <script> and <style> element
// in document order: the ones the CSP hashes. The shell writes their start
// tags bare, and checkInline guarantees each element's text runs to the first
// matching end tag. The bundle's <script type="application/json"> element is
// skipped on purpose: it is data the browser never runs, so it needs no hash,
// and hashing it would put a per-bundle source in script-src.
func inlineElements(html string) (scripts, styles []string, err error) {
	offset := 0
	for {
		script := strings.Index(html[offset:], "<script>")
		style := strings.Index(html[offset:], "<style>")
		if script == -1 && style == -1 {
			return scripts, styles, nil
		}
		kind, at := "script", script
		if script == -1 || (style != -1 && style < script) {
			kind, at = "style", style
		}
		start := offset + at + len(kind) + 2
		end := strings.Index(html[start:], "</"+kind+">")
		if end == -1 {
			return nil, nil, fmt.Errorf("unterminated %s element", kind)
		}
		if kind == "script" {
			scripts = append(scripts, html[start:start+end])
		} else {
			styles = append(styles, html[start:start+end])
		}
		offset = start + end + len(kind) + 3
	}
}

func unique(values []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, value := range values {
		if !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	return out
}

func coreRuntimeStyleSources() []string {
	sources := []string{}
	for _, line := range strings.Split(runtimeStyleHashes, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || strings.HasPrefix(fields[0], "#") {
			continue
		}
		sources = append(sources, "'"+fields[0]+"'")
	}
	return sources
}

// EmitEvidenceGraphHTML embeds an evidence bundle and browser runtime in the
// self-contained evidence graph HTML shell with the default options.
func EmitEvidenceGraphHTML(bundle map[string]interface{}, browserIIFE []byte) (string, error) {
	return EmitEvidenceGraphHTMLWithOptions(bundle, browserIIFE, Options{})
}

// EmitEvidenceGraphHTMLWithOptions embeds an evidence bundle, the browser
// runtime and any digest-pinned modules in the HTML shell, and writes a
// Content-Security-Policy whose script-src and style-src list the SHA-256 of
// every inline element actually emitted, then the stylesheets the core
// runtime and each module insert at render time.
func EmitEvidenceGraphHTMLWithOptions(bundle map[string]interface{}, browserIIFE []byte, options Options) (string, error) {
	bundleJSON, err := canonical.JCS(bundle)
	if err != nil {
		return "", err
	}
	bundleText := string(bundleJSON)
	browserText := string(browserIIFE)
	if err := checkNotices(options.Notices); err != nil {
		return "", err
	}
	title := options.Title
	if title == "" {
		title = DefaultTitle
	}
	if diagnostic := noticeTitle(options.Notices); diagnostic != "" {
		title = diagnostic
	}
	noticesBefore, noticesAfter := renderNotices(options.Notices)
	bootstrap := options.Bootstrap
	if bootstrap == "" {
		bootstrap = DefaultBootstrap
	}
	template := shell
	if options.Pack {
		// The packed loader sets a promise, so the bootstrap runs once it
		// resolves, and the page fails closed when it rejects.
		if len(bundleJSON) > MaxPackedBundleBytes {
			return "", fmt.Errorf("the bundle is %d bytes, over the %d a packed page may inflate to; no page is written", len(bundleJSON), MaxPackedBundleBytes)
		}
		bootstrap = "window.__BUNDLE_READY__.then(function () { window.__BUNDLE__ = arguments[0]; }).then(function () { " + bootstrap + "\n}, function () { " + packedFailure + " });"
		var err error
		if template, err = replaceSingle(template, `<script type="application/json">`+bundleSlot+`</script>`, packedDataElement); err != nil {
			return "", err
		}
		if template, err = replaceSingle(template, "<script>"+bundleLoaderBody+"</script>", "<script>"+packedLoaderBody+"</script>"); err != nil {
			return "", err
		}
	}

	type input struct{ name, value string }
	inputs := []input{
		{"bundle JSON", bundleText},
		{"browser IIFE", browserText},
		{"title", title},
		{"theme CSS", options.ThemeCSS},
		{"bootstrap", bootstrap},
	}
	for index, module := range options.Modules {
		inputs = append(inputs, input{fmt.Sprintf("module %d", index), string(module.Code)})
	}
	for _, in := range inputs {
		for _, slot := range slots {
			if strings.Contains(in.value, slot) {
				return "", fmt.Errorf("%s must not contain emitter placeholders", in.name)
			}
		}
	}
	if err := checkInline("browser IIFE", browserText, "</script"); err != nil {
		return "", err
	}
	if err := checkInline("bootstrap", bootstrap, "</script"); err != nil {
		return "", err
	}
	if err := checkInline("theme CSS", options.ThemeCSS, "</style"); err != nil {
		return "", err
	}
	if options.CoreRuntimeSHA256 != "" {
		if err := checkPin("browser IIFE", options.CoreRuntimeSHA256, browserText); err != nil {
			return "", err
		}
	}
	moduleScripts := make([]string, 0, len(options.Modules))
	moduleStyleSources := []string{}
	for index, module := range options.Modules {
		name := fmt.Sprintf("module %d", index)
		if err := checkInline(name, string(module.Code), "</script"); err != nil {
			return "", err
		}
		if err := checkPin(name, module.SHA256, string(module.Code)); err != nil {
			return "", err
		}
		moduleScripts = append(moduleScripts, "<script>"+string(module.Code)+"</script>")
		for styleIndex, pin := range module.StyleSHA256 {
			source, err := CSPHashSourceFromHex(pin)
			if err != nil {
				return "", fmt.Errorf("%s style %d: %w", name, styleIndex, err)
			}
			moduleStyleSources = append(moduleStyleSources, source)
		}
	}

	// The shell carries the bundle in a JSON data element that a fixed script
	// reads with JSON.parse, so every member, "__proto__" included, stays data
	// (an object literal would make "__proto__" the object's prototype, #109).
	embeddedBundleText := escapeJSONForHTMLScript(bundleText)
	if options.Pack {
		var packed bytes.Buffer
		writer, err := flate.NewWriter(&packed, flate.BestCompression)
		if err != nil {
			return "", err
		}
		if _, err := writer.Write(bundleJSON); err != nil {
			return "", err
		}
		if err := writer.Close(); err != nil {
			return "", err
		}
		embeddedBundleText = base64.StdEncoding.EncodeToString(packed.Bytes())
	}
	// The shell is split once at its own mount point, a constant of the shell,
	// and each slot is filled in the half that holds it; the notices go between
	// the halves as the last step, so notice text is placed, never read for a
	// slot, and no caller text is ever mistaken for the mount point.
	pre, post, err := splitAtMountPoint(template)
	if err != nil {
		return "", err
	}
	for _, fill := range []struct{ slot, value string }{
		{titleSlot, escapeHTMLText(title)},
		{themeSlot, options.ThemeCSS},
		{bundleSlot, embeddedBundleText},
		{coreRuntimeSlot, browserText},
		{moduleSlot, strings.Join(moduleScripts, "\n    ")},
		{bootstrapSlot, bootstrap},
	} {
		if pre, post, err = fillHalf(pre, post, fill.slot, fill.value); err != nil {
			return "", err
		}
	}

	// The notices hold no script or style, so the CSP is computed without them.
	scripts, styles, err := inlineElements(pre + appElement + post)
	if err != nil {
		return "", err
	}
	scriptSources := []string{}
	for _, script := range scripts {
		scriptSources = append(scriptSources, cspHashSource(script))
	}
	styleSources := []string{}
	for _, style := range styles {
		styleSources = append(styleSources, cspHashSource(style))
	}
	styleSources = append(styleSources, coreRuntimeStyleSources()...)
	styleSources = append(styleSources, moduleStyleSources...)
	csp := strings.Join([]string{
		"default-src 'none'",
		"script-src " + strings.Join(unique(scriptSources), " "),
		"style-src " + strings.Join(unique(styleSources), " "),
		"img-src data:",
		"connect-src 'none'",
		"base-uri 'none'",
		"form-action 'none'",
	}, "; ")
	if pre, post, err = fillHalf(pre, post, cspSlot, csp); err != nil {
		return "", err
	}

	html := pre + appElement + post
	bundleOffset := strings.Index(html, embeddedBundleText)
	for _, slot := range slots {
		if strings.Contains(html, slot) {
			return "", fmt.Errorf("emitter shell embed invariant failed")
		}
	}
	if bundleOffset == -1 || strings.Contains(html[bundleOffset+len(embeddedBundleText):], embeddedBundleText) {
		return "", fmt.Errorf("emitter shell embed invariant failed")
	}
	return pre + noticesBefore + appElement + noticesAfter + post, nil
}

// splitAtMountPoint cuts the shell at its one mount point.
func splitAtMountPoint(template string) (pre, post string, err error) {
	if strings.Count(template, appElement) != 1 {
		return "", "", fmt.Errorf("emitter shell must contain exactly one %s", appElement)
	}
	pre, post, _ = strings.Cut(template, appElement)
	return pre, post, nil
}

// fillHalf fills a slot that occurs exactly once across the two halves of the shell.
func fillHalf(pre, post, slot, value string) (string, string, error) {
	switch {
	case strings.Count(pre, slot)+strings.Count(post, slot) != 1:
		return "", "", fmt.Errorf("emitter shell must contain exactly one %s slot", slot)
	case strings.Contains(pre, slot):
		return strings.Replace(pre, slot, value, 1), post, nil
	default:
		return pre, strings.Replace(post, slot, value, 1), nil
	}
}
