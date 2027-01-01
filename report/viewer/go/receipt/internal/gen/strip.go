// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/evanw/esbuild/pkg/api"
)

// strip takes the source comments out of a shipped script or stylesheet
// (actionstate#4671). esbuild parses the file and prints it again, so a "//"
// or "/*" inside a string or a regular expression stays. Licence notices
// ("/*!", "@license", "@preserve") stay too. Only whitespace is minified,
// which is what makes esbuild drop every other comment; no name or expression
// is rewritten.
func strip(name string, code []byte) ([]byte, error) {
	loader := api.LoaderJS
	switch filepath.Ext(name) {
	case ".js":
	case ".css":
		loader = api.LoaderCSS
	default:
		return nil, fmt.Errorf("strip %s: not a script or a stylesheet", name)
	}
	r := api.Transform(string(code), api.TransformOptions{
		Loader:           loader,
		Charset:          api.CharsetUTF8,
		MinifyWhitespace: true,
		LegalComments:    api.LegalCommentsInline,
		Sourcefile:       name,
		LogLevel:         api.LogLevelSilent,
	})
	var bad []error
	for _, m := range append(r.Errors, r.Warnings...) {
		bad = append(bad, fmt.Errorf("strip %s: %s", name, m.Text))
	}
	if len(bad) > 0 {
		return nil, errors.Join(bad...)
	}
	return r.Code, nil
}
