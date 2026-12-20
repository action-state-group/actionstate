// SPDX-License-Identifier: Apache-2.0

package dealprofile

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestExternalCheckResultNotice holds the optional notice member to one line
// of text: a result without it stays valid.
func TestExternalCheckResultNotice(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("x-deal-v0", "external-check-result-v0.schema.json"))
	require.NoError(t, err)
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	require.NoError(t, err)
	c := jsonschema.NewCompiler()
	require.NoError(t, c.AddResource("external-check-result-v0.schema.json", doc))
	s, err := c.Compile("external-check-result-v0.schema.json")
	require.NoError(t, err)
	result := func(notice string) string {
		r := `{"schema":"external-check-result/v0","ruleset_id":"asg/x","definition_digest":"` + strings.Repeat("a", 64) + `","verdict":"allow","findings":[]`
		if notice != "" {
			r += `,"notice":` + notice
		}
		return r + `}`
	}
	valid := map[string]string{
		"absent":    "",
		"a line":    `{"line":"ASK: the card names a different counterparty"}`,
		"500 chars": `{"line":"` + strings.Repeat("a", 500) + `"}`,
		"non-ASCII": `{"line":"Prüfung: kein Treffer"}`,
	}
	invalid := map[string]string{
		"null":                `null`,
		"a string":            `"ASK"`,
		"no line":             `{}`,
		"empty line":          `{"line":""}`,
		"line break":          `{"line":"a\nb"}`,
		"trailing newline":    `{"line":"a\n"}`,
		"carriage return":     `{"line":"a\rb"}`,
		"escape":              `{"line":"a\u001b[31mb"}`,
		"C1 control":          `{"line":"a\u0085b"}`,
		"line separator":      `{"line":"a\u2028b"}`,
		"paragraph separator": `{"line":"a\u2029b"}`,
		"extra member":        `{"line":"a","decision":"ask"}`,
		"too long":            `{"line":"` + strings.Repeat("a", 501) + `"}`,
	}
	for name, notice := range valid {
		d, err := jsonschema.UnmarshalJSON(strings.NewReader(result(notice)))
		require.NoError(t, err, name)
		assert.NoError(t, s.Validate(d), name)
	}
	for name, notice := range invalid {
		d, err := jsonschema.UnmarshalJSON(strings.NewReader(result(notice)))
		require.NoError(t, err, name)
		assert.Error(t, s.Validate(d), name)
	}
}

// TestExternalCheckResultMatchedCapsuleID holds matched_capsule_id to a
// finding, as 64 lowercase hex.
func TestExternalCheckResultMatchedCapsuleID(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("x-deal-v0", "external-check-result-v0.schema.json"))
	require.NoError(t, err)
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	require.NoError(t, err)
	c := jsonschema.NewCompiler()
	require.NoError(t, c.AddResource("external-check-result-v0.schema.json", doc))
	s, err := c.Compile("external-check-result-v0.schema.json")
	require.NoError(t, err)
	id := strings.Repeat("b", 64)
	head := `{"schema":"external-check-result/v0","ruleset_id":"asg/x","definition_digest":"` + strings.Repeat("a", 64) + `","verdict":"allow",`
	finding := func(member string) string {
		return head + `"findings":[{"id":"dedupe","verdict":"fail",` + member + `}]}`
	}
	for name, tc := range map[string]struct {
		doc   string
		valid bool
	}{
		"on a finding": {finding(`"matched_capsule_id":"` + id + `"`), true},
		"too short":    {finding(`"matched_capsule_id":"abc"`), false},
		"upper case":   {finding(`"matched_capsule_id":"` + strings.ToUpper(id) + `"`), false},
		"not a string": {finding(`"matched_capsule_id":1`), false},
		"top level":    {head + `"findings":[],"matched_capsule_id":"` + id + `"}`, false},
	} {
		d, err := jsonschema.UnmarshalJSON(strings.NewReader(tc.doc))
		require.NoError(t, err, name)
		assert.Equal(t, tc.valid, s.Validate(d) == nil, name)
	}
}
