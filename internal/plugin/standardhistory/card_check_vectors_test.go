// SPDX-License-Identifier: Apache-2.0

package standardhistory_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strconv"
	"testing"

	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/action-state-group/evidencebook/internal/plugin/standardhistory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The card checks a staple check runs with nothing but the card (card_form,
// counts_integral and denominator, /1 and /3) give the same results in Go,
// Python and Rust: testdata/staple/card-check.json holds the cards and this
// package's properties and verdicts, which the Python test
// test_standard_history_card_check_vectors.py and the Rust crate
// evidencebook-deal's standard_history_check tests read
// (evidencebook#1624). Every card there is in JCS form, as a signed card
// travels. The file is written from the standard-history-v0 vectors and
// mutations of two of their cards; EB_WRITE_CARD_CHECK_VECTORS=1 rewrites it.

const cardCheckPath = "../../../testdata/staple/card-check.json"

type cardCheckCase struct {
	Name           string `json:"name"`
	Derivation     string `json:"derivation"`
	Card           string `json:"card"`
	CardForm       string `json:"card_form"`
	CountsIntegral string `json:"counts_integral"`
	Denominator    string `json:"denominator"`
	Accept         bool   `json:"accept"`
}

func cardCheck(t *testing.T, name, derivation string, card []byte) cardCheckCase {
	t.Helper()
	got, err := standardhistory.CheckAs(derivation, card, nil, nil, nil)
	require.NoError(t, err)
	accept := got["card_form"] == standardhistory.Pass && got["counts_integral"] == standardhistory.Pass &&
		got["denominator"] == standardhistory.Pass
	return cardCheckCase{Name: name, Derivation: derivation, Card: string(card), CardForm: got["card_form"],
		CountsIntegral: got["counts_integral"], Denominator: got["denominator"], Accept: accept}
}

// decodeCard reads a card keeping its numbers as written.
func decodeCard(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var card map[string]any
	require.NoError(t, dec.Decode(&card))
	return card
}

// mutations calls emit with every one-value change of v, naming the place:
// a member removed or added, a value retyped, a count moved by one or made
// negative.
func mutations(v any, at string, emit func(name string, changed any)) {
	switch x := v.(type) {
	case map[string]any:
		added := maps.Clone(x)
		added["zz"] = json.Number("1")
		emit(at+" with another member", added)
		for _, k := range slices.Sorted(maps.Keys(x)) {
			less := maps.Clone(x)
			delete(less, k)
			emit(at+"."+k+" removed", less)
			mutations(x[k], at+"."+k, func(name string, changed any) {
				with := maps.Clone(x)
				with[k] = changed
				emit(name, with)
			})
		}
	case []any:
		if len(x) > 1 {
			reversed := slices.Clone(x)
			slices.Reverse(reversed)
			emit(at+" reversed", reversed)
		}
		if len(x) > 0 {
			emit(at+" with a repeated element", append(slices.Clone(x), x[0]))
		}
		for i := range min(len(x), 1) {
			mutations(x[i], at+"["+strconv.Itoa(i)+"]", func(name string, changed any) {
				with := slices.Clone(x)
				with[i] = changed
				emit(name, with)
			})
		}
	default:
		emit(at+" a string", "x")
		n, ok := v.(json.Number)
		if !ok {
			emit(at+" null", nil)
			return
		}
		if i, err := strconv.Atoi(string(n)); err == nil {
			emit(at+" one more", json.Number(strconv.Itoa(i+1)))
			emit(at+" negated", json.Number(strconv.Itoa(-i-1)))
		}
	}
}

func cardCheckCases(t *testing.T) []cardCheckCase {
	t.Helper()
	var cases []cardCheckCase
	bases := map[string][]byte{}
	for _, file := range []string{"vectors.json", "vectors-2.json", "vectors-3.json"} {
		for _, tc := range loadFile(t, file).Cases {
			derivation := tc.derivation()
			// A /2 card is checked as the /1 or /3 card it is not.
			if derivation == standardhistory.Derivation2 {
				derivation = standardhistory.Derivation
				if file == "vectors-3.json" {
					derivation = standardhistory.Derivation3
				}
			}
			card, err := canonical.JCS(decodeCard(t, tc.Inputs.Card))
			if err != nil {
				continue // no JCS form, so no signed card carries it
			}
			cases = append(cases, cardCheck(t, file+" "+tc.ID, derivation, card))
			switch tc.ID {
			case "person-3-months", "outcomes-from-rows":
				bases[derivation] = card
			}
		}
	}
	require.Len(t, bases, 2)
	for _, derivation := range []string{standardhistory.Derivation, standardhistory.Derivation3} {
		base := bases[derivation]
		require.True(t, cardCheck(t, "base", derivation, base).Accept, derivation)
		mutations(decodeCard(t, base), "card", func(name string, changed any) {
			card, err := canonical.JCS(changed)
			require.NoError(t, err, name)
			cases = append(cases, cardCheck(t, fmt.Sprintf("%s %s", derivation, name), derivation, card))
		})
		// An object Rust's JSON library could read as a number.
		changed := decodeCard(t, base)
		counts := changed["class_missing"].(map[string]any)
		counts["count"] = map[string]any{"$serde_json::private::Number": string(counts["count"].(json.Number))}
		card, err := canonical.JCS(changed)
		require.NoError(t, err)
		cases = append(cases, cardCheck(t, derivation+" a count that is an object", derivation, card))
	}
	// Two changes can make one card; the first name stands.
	seen := map[[2]string]bool{}
	return slices.DeleteFunc(cases, func(c cardCheckCase) bool {
		key := [2]string{c.Derivation, c.Card}
		again := seen[key]
		seen[key] = true
		return again
	})
}

func TestCardCheckVectors(t *testing.T) {
	cases := cardCheckCases(t)
	var out bytes.Buffer
	out.WriteString("[\n")
	for i, c := range cases {
		var line bytes.Buffer
		enc := json.NewEncoder(&line)
		enc.SetEscapeHTML(false)
		require.NoError(t, enc.Encode(c))
		out.Write(bytes.TrimSuffix(line.Bytes(), []byte("\n")))
		if i < len(cases)-1 {
			out.WriteByte(',')
		}
		out.WriteByte('\n')
	}
	out.WriteString("]\n")
	if os.Getenv("EB_WRITE_CARD_CHECK_VECTORS") == "1" {
		require.NoError(t, os.WriteFile(cardCheckPath, out.Bytes(), 0o644))
	}
	committed, err := os.ReadFile(cardCheckPath)
	require.NoError(t, err)
	assert.True(t, bytes.Equal(committed, out.Bytes()), "%s is not what this package gives", cardCheckPath)
}
