// SPDX-License-Identifier: BSD-3-Clause
package emitter

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// ErrNoBundle is returned (wrapped, with the reason) by ExtractBundle for a
// page that embeds no readable Evidence Bundle.
var ErrNoBundle = errors.New("the page embeds no Evidence Bundle")

// The script the shell writes right after the bundle's data element
// (shell.html): it sets window.__BUNDLE__ from the element immediately before
// it, and the page shows that element, so that is the bundle to read.
const (
	bundleLoaderBody = `window.__BUNDLE__ = JSON.parse(document.currentScript.previousElementSibling.textContent);`
	// legacyPrefix opens the script of a page built before capsule-viewer
	// 0.4.0, which wrote the bundle itself as `window.__BUNDLE__ = <json>;`.
	legacyPrefix = "window.__BUNDLE__ = "
)

// ExtractBundle returns the Evidence Bundle JSON a full built page embeds,
// as the text the page's script element holds (so integers keep their digits;
// an HTML parser reads a CR or CRLF in that text as LF, as a browser does).
//
// It extracts and verifies nothing: the bytes are valid JSON and no more, and
// a caller must verify the bundle itself before it relies on it. It never
// executes or evaluates the page's script, it only reads the page's markup.
//
// The page is parsed as a browser parses it (golang.org/x/net/html), so
// comments, attribute text, tag case and the end of a script's raw text are
// read as the browser reads them. Two shell forms are read: the current one,
// the bundle as the text of the <script type="application/json"> element that
// is the loader script's previous element sibling (every "<" in it escaped, so
// the first "</script" ends it), and the form before capsule-viewer 0.4.0,
// `window.__BUNDLE__ = <json>;`. A document without a doctype, such as an
// embedded fragment (the EmbeddedHostAttribute snippet), is refused: the
// function reads whole built pages only.
//
// It reads pages this package's shells build, not any HTML: a loader script
// with an attribute, one inside a template, or one in the SVG or MathML
// namespace is not the loader. Where the parser stops continuing past markup
// (an SVG foreignObject holding a template, say) it keeps what it parsed
// before, so a loader written before that point is still found, and one
// after it is not (ErrNoBundle). It never returns another page's bundle in
// place of the one the page's own loader reads.
func ExtractBundle(page []byte) ([]byte, error) {
	if !hasDoctype(page) {
		return nil, fmt.Errorf("%w: not a built page", ErrNoBundle)
	}
	doc, err := html.Parse(bytes.NewReader(page))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNoBundle, err)
	}
	var loader, packed, legacy *html.Node
	packedLoaders := 0
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		// Inert content is not the page: a template's contents, and anything in
		// the SVG or MathML namespace, never run as the shell's loader.
		if n.Type == html.ElementNode && n.DataAtom == atom.Template {
			return
		}
		// The shell writes its loader (and the pre-0.4.0 form) with no
		// attribute at all, so a script carrying any (nomodule, type, src,
		// defer ...) is not read as one.
		if n.Type == html.ElementNode && n.DataAtom == atom.Script && n.Namespace == "" && len(n.Attr) == 0 {
			text := scriptText(n)
			switch trimmed := strings.TrimSpace(text); {
			case loader == nil && trimmed == bundleLoaderBody:
				loader = n
			case trimmed == packedLoaderBody:
				packedLoaders++
				if packed == nil {
					packed = n
				}
			case legacy == nil && strings.HasPrefix(trimmed, legacyPrefix):
				legacy = n
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	// A page the browser reads one way and this reads another is refused: a
	// packed loader beside any other loader, or two packed loaders (the
	// second would replace the first's bundle).
	if packedLoaders > 1 || (packedLoaders == 1 && (loader != nil || legacy != nil)) {
		return nil, fmt.Errorf("%w: the page has more than one bundle loader", ErrNoBundle)
	}
	if loader != nil {
		prev := loader.PrevSibling
		for prev != nil && prev.Type != html.ElementNode {
			prev = prev.PrevSibling
		}
		if prev == nil || prev.DataAtom != atom.Script || prev.Namespace != "" || !strings.EqualFold(attr(prev, "type"), "application/json") {
			return nil, fmt.Errorf("%w: no JSON data element before its loader", ErrNoBundle)
		}
		return validJSON(scriptText(prev))
	}
	if packed != nil {
		prev := packed.PrevSibling
		for prev != nil && prev.Type != html.ElementNode {
			prev = prev.PrevSibling
		}
		if prev == nil || prev.DataAtom != atom.Script || prev.Namespace != "" || !strings.EqualFold(attr(prev, "type"), packedDataType) {
			return nil, fmt.Errorf("%w: no packed data element before its loader", ErrNoBundle)
		}
		return inflatePacked(scriptText(prev))
	}
	if legacy != nil {
		body := strings.TrimSpace(scriptText(legacy))
		if !strings.HasSuffix(body, ";") {
			return nil, fmt.Errorf("%w: the embedded bundle is not terminated", ErrNoBundle)
		}
		return validJSON(body[len(legacyPrefix) : len(body)-1])
	}
	return nil, fmt.Errorf("%w: no bundle loader", ErrNoBundle)
}

func hasDoctype(page []byte) bool {
	p := bytes.TrimPrefix(bytes.TrimLeft(page, " \t\r\n"), []byte{0xEF, 0xBB, 0xBF})
	p = bytes.TrimLeft(p, " \t\r\n")
	return len(p) >= 9 && bytes.EqualFold(p[:9], []byte("<!doctype"))
}

func hasAttr(n *html.Node, key string) bool {
	for _, a := range n.Attr {
		if a.Key == key {
			return true
		}
	}
	return false
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

// scriptText is a script element's text, which the parser keeps as raw text.
func scriptText(n *html.Node) string {
	var b strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.TextNode {
			b.WriteString(c.Data)
		}
	}
	return b.String()
}

// validJSON returns a copy of the text when it is JSON (JSON whitespace
// around the value allowed, as JSON.parse allows it), else an error.
// packedDataType is the type of the data element of a packed page (Options.Pack).
const packedDataType = "application/x-aac-bundle-deflate"

// inflatePacked reads a packed block: base64 of one raw-deflate stream of the
// bundle JSON. It fails closed on bad base64, a corrupt or truncated stream,
// bytes after the stream (the browser's DecompressionStream refuses them, so
// both readers agree), a result over MaxPackedBundleBytes, or non-JSON.
func inflatePacked(text string) ([]byte, error) {
	if len(text) > 2*MaxPackedBundleBytes {
		return nil, fmt.Errorf("%w: the packed block is over %d bytes of text", ErrNoBundle, 2*MaxPackedBundleBytes)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(text))
	if err != nil {
		return nil, fmt.Errorf("%w: the packed block is not base64: %v", ErrNoBundle, err)
	}
	source := bytes.NewReader(raw)
	inflated, err := io.ReadAll(io.LimitReader(flate.NewReader(source), MaxPackedBundleBytes+1))
	if err != nil {
		return nil, fmt.Errorf("%w: the packed block is corrupt: %v", ErrNoBundle, err)
	}
	if len(inflated) > MaxPackedBundleBytes {
		return nil, fmt.Errorf("%w: the packed block inflates to over %d bytes", ErrNoBundle, MaxPackedBundleBytes)
	}
	if source.Len() != 0 {
		return nil, fmt.Errorf("%w: the packed block has bytes after its deflate stream", ErrNoBundle)
	}
	if !utf8.Valid(inflated) || bytes.HasPrefix(inflated, []byte("\xef\xbb\xbf")) {
		return nil, fmt.Errorf("%w: the packed block is not UTF-8 without a byte order mark", ErrNoBundle)
	}
	if !json.Valid(inflated) {
		return nil, fmt.Errorf("%w: the embedded text is not JSON", ErrNoBundle)
	}
	return inflated, nil
}

func validJSON(text string) ([]byte, error) {
	raw := []byte(text)
	if !json.Valid(raw) {
		return nil, fmt.Errorf("%w: the embedded text is not JSON", ErrNoBundle)
	}
	return raw, nil
}
