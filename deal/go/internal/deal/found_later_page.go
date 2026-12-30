package deal

import (
	"bytes"
	"html/template"
)

// The page of a record found later (actionstate#4326): the card as one local
// file, for the person whose store holds the record. It is not the receipt
// writer's: the audit matched this payment to no deal step, so the page carries
// no seal, mark or checking script, and looks like no receipt. It has no script
// and asks for nothing outside itself. The theme is the deal page's tokens.
var foundPageTemplate = template.Must(template.New("found-later").Parse(`<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'">
<meta name="referrer" content="no-referrer">
<title>{{.Title}}</title>
<style>` + dealThemeCSS + `
body { margin: 0; padding: var(--aac-gutter); color: var(--aac-fg); background: var(--aac-bg); font: 16px/1.5 -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Helvetica, Arial, sans-serif; overflow-wrap: anywhere; }
main { max-width: var(--aac-page-width); margin: 0 auto; }
h1 { font-size: 22px; line-height: 1.3; margin: 0 0 12px; }
p { margin: 0; padding: 8px 0; border-top: 1px solid var(--aac-line); }
details { margin-top: 16px; color: var(--aac-muted); }
details p { border-top: 0; }
</style></head>
<body><main>
<h1>{{.Title}}</h1>
{{range .Lines}}<p>{{.}}</p>
{{end}}<details><summary>Details</summary>
{{range .Details}}<p>{{.}}</p>
{{end}}</details>
</main></body></html>
`))

// foundPageHTML is the page of card: its title, its lines in order, and its
// details, and nothing else.
func foundPageHTML(card foundCard) ([]byte, error) {
	var page bytes.Buffer
	if err := foundPageTemplate.Execute(&page, card); err != nil {
		return nil, err
	}
	return page.Bytes(), nil
}
