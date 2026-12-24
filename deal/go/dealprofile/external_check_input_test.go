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

// externalCheckInputSchema compiles external-check-input-v0.schema.json as it
// ships beside PROFILE.md.
func externalCheckInputSchema(t *testing.T) *jsonschema.Schema {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("x-deal-v0", "external-check-input-v0.schema.json"))
	require.NoError(t, err)
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	require.NoError(t, err)
	c := jsonschema.NewCompiler()
	require.NoError(t, c.AddResource("external-check-input-v0.schema.json", doc))
	s, err := c.Compile("external-check-input-v0.schema.json")
	require.NoError(t, err)
	return s
}

// TestExternalCheckInputRulesPin holds the optional rules_pin member (#230) to
// the acting role's pack and digests: an input without it stays valid, and any
// other shape of it is refused.
func TestExternalCheckInputRulesPin(t *testing.T) {
	s := externalCheckInputSchema(t)
	digestA := strings.Repeat("a", 64)
	digestB := strings.Repeat("b", 64)
	input := func(pin string) string {
		in := `{"schema":"external-check-input/v0","party_role":"seller",` +
			`"record":{"capsule_id":"c1","agent_input":{}},"history":[],` +
			`"history_scope":{"days":31,"max_records":1000,"complete":true}`
		if pin != "" {
			in += `,"rules_pin":` + pin
		}
		return in + `}`
	}
	valid := map[string]string{
		"absent":       "",
		"pack only":    `{"pack":"asg/seller"}`,
		"digests only": `{"definition_digests":["` + digestA + `"]}`,
		"both":         `{"pack":"asg/seller","definition_digests":["` + digestA + `","` + digestB + `"]}`,
	}
	invalid := map[string]string{
		"null":             `null`,
		"empty":            `{}`,
		"extra member":     `{"pack":"asg/seller","role":"seller"}`,
		"single digest":    `{"definition_digest":"` + digestA + `"}`,
		"empty pack":       `{"pack":""}`,
		"empty digests":    `{"definition_digests":[]}`,
		"repeated digest":  `{"definition_digests":["` + digestA + `","` + digestA + `"]}`,
		"uppercase digest": `{"definition_digests":["` + strings.Repeat("A", 64) + `"]}`,
		"short digest":     `{"definition_digests":["abc"]}`,
		"digests as one":   `{"definition_digests":"` + digestA + `"}`,
	}
	for name, pin := range valid {
		doc, err := jsonschema.UnmarshalJSON(strings.NewReader(input(pin)))
		require.NoError(t, err, name)
		assert.NoError(t, s.Validate(doc), name)
	}
	for name, pin := range invalid {
		doc, err := jsonschema.UnmarshalJSON(strings.NewReader(input(pin)))
		require.NoError(t, err, name)
		assert.Error(t, s.Validate(doc), name)
	}
}

// TestExternalCheckInputReceivedCards holds the optional received_cards member
// to a non-empty array of objects: an input without it stays valid.
func TestExternalCheckInputReceivedCards(t *testing.T) {
	s := externalCheckInputSchema(t)
	input := func(cards string) string {
		in := `{"schema":"external-check-input/v0","party_role":"buyer",` +
			`"record":{"capsule_id":"c1","agent_input":{}},"history":[],` +
			`"history_scope":{"days":31,"max_records":1000,"complete":true}`
		if cards != "" {
			in += `,"received_cards":` + cards
		}
		return in + `}`
	}
	valid := map[string]string{
		"absent": "",
		"one":    `[{"schema":"history_card/1"}]`,
		"two":    `[{"schema":"history_card/1"},{"x":1}]`,
		"64":     `[` + strings.TrimSuffix(strings.Repeat(`{},`, 64), ",") + `]`,
	}
	invalid := map[string]string{
		"null":       `null`,
		"empty":      `[]`,
		"an object":  `{"schema":"history_card/1"}`,
		"a string":   `["card"]`,
		"null entry": `[null]`,
		"65 cards":   `[` + strings.TrimSuffix(strings.Repeat(`{},`, 65), ",") + `]`,
	}
	for name, cards := range valid {
		doc, err := jsonschema.UnmarshalJSON(strings.NewReader(input(cards)))
		require.NoError(t, err, name)
		assert.NoError(t, s.Validate(doc), name)
	}
	for name, cards := range invalid {
		doc, err := jsonschema.UnmarshalJSON(strings.NewReader(input(cards)))
		require.NoError(t, err, name)
		assert.Error(t, s.Validate(doc), name)
	}
}

// TestExternalCheckInputOffer holds the optional offer member to a digest and
// a record: an input without it stays valid.
func TestExternalCheckInputOffer(t *testing.T) {
	s := externalCheckInputSchema(t)
	input := func(offer string) string {
		in := `{"schema":"external-check-input/v0","party_role":"seller",` +
			`"record":{"capsule_id":"c1","agent_input":{}},"history":[],` +
			`"history_scope":{"days":31,"max_records":1000,"complete":true}`
		if offer != "" {
			in += `,"offer":` + offer
		}
		return in + `}`
	}
	digest := strings.Repeat("a", 64)
	valid := map[string]string{
		"absent": "",
		"offer":  `{"digest":"` + digest + `","record":{"x-deal-v1":{},"body":{}}}`,
	}
	invalid := map[string]string{
		"null":             `null`,
		"empty":            `{}`,
		"no record":        `{"digest":"` + digest + `"}`,
		"no digest":        `{"record":{"x-deal-v1":{},"body":{}}}`,
		"record no body":   `{"digest":"` + digest + `","record":{"x-deal-v1":{}}}`,
		"short digest":     `{"digest":"abc","record":{}}`,
		"uppercase digest": `{"digest":"` + strings.Repeat("A", 64) + `","record":{}}`,
		"record a string":  `{"digest":"` + digest + `","record":"x"}`,
		"extra member":     `{"digest":"` + digest + `","record":{},"accepted":true}`,
	}
	for name, offer := range valid {
		doc, err := jsonschema.UnmarshalJSON(strings.NewReader(input(offer)))
		require.NoError(t, err, name)
		assert.NoError(t, s.Validate(doc), name)
	}
	for name, offer := range invalid {
		doc, err := jsonschema.UnmarshalJSON(strings.NewReader(input(offer)))
		require.NoError(t, err, name)
		assert.Error(t, s.Validate(doc), name)
	}
}

// The Go and Python engines each carry a copy of this schema for what they read: a member the
// profile's copy has and an engine's lacks is refused or unknown there, so all stay byte for byte
// the same (the offer was once only in this one).
func TestTheEnginesCopiesOfTheCheckInputSchemaAreThisOne(t *testing.T) {
	ours, err := os.ReadFile(filepath.Join("x-deal-v0", "external-check-input-v0.schema.json"))
	require.NoError(t, err)
	for _, path := range []string{
		"engine/go/guard/external/schemas/external-check-input-v0.schema.json",
		"engine/python/capsule_engine/schemas/vendor/external-check-input-v0.json",
	} {
		theirs, err := os.ReadFile(filepath.Join("..", "..", "..", filepath.FromSlash(path)))
		require.NoError(t, err)
		assert.True(t, bytes.Equal(ours, theirs), "%s differs from this file: copy it over", path)
	}
}
