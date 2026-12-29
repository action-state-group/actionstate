// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var errRefused = errors.New("refused")

func TestUnknownValues(t *testing.T) {
	for field, known := range knownValues {
		var u unknownValues
		for _, value := range append([]string{""}, known...) {
			assert.False(t, u.unknown(field, value, errRefused), "%s %q", field, value)
		}
		require.NoError(t, u.verdict(nil), field)
		assert.True(t, u.unknown(field, "later_value", errRefused), field)
		var got *UnknownValueError
		require.ErrorAs(t, u.verdict(nil), &got)
		assert.Equal(t, UnknownValueError{Field: field, Value: "later_value", Refusal: errRefused}, *got)
		require.ErrorIs(t, got, errRefused)
	}
}

func TestUnknownValueLosesToAFailedCheck(t *testing.T) {
	var u unknownValues
	require.True(t, u.unknown(fieldRowsState, "partly", errRefused))
	broken := errors.New("a signature does not verify")
	err := u.verdict(broken)
	require.Equal(t, broken, err)
	assert.NotContains(t, err.Error(), "newer version")
}

func TestAPartsUnknownValueIsKeptAndItsFailureIsNot(t *testing.T) {
	var u unknownValues
	broken := errors.New("broken")
	require.Equal(t, broken, u.passes(broken))
	require.NoError(t, u.passes(nil))
	require.NoError(t, u.passes(&UnknownValueError{Field: fieldLeaf, Value: "mmr-profile-01", Refusal: errRefused}))
	require.ErrorIs(t, u.verdict(nil), errRefused)
}

func TestUnknownValueKeepsTheFirst(t *testing.T) {
	var u unknownValues
	require.True(t, u.unknown(fieldLeaf, "mmr-profile-01", errRefused))
	require.True(t, u.unknown(fieldRowsState, "partly", errRefused))
	var got *UnknownValueError
	require.ErrorAs(t, u.verdict(nil), &got)
	assert.Contains(t, got.Note(), `(words.inclusion.leaf: "mmr-profile-01")`)
}

func TestUnknownValuePrintsOnlyPlainShortValues(t *testing.T) {
	said := func(value string) string { return (&UnknownValueError{Field: fieldLeaf, Value: value}).Note() }
	assert.Contains(t, said(strings.Repeat("a", 64)), `: "`+strings.Repeat("a", 64)+`")`)
	for _, value := range []string{strings.Repeat("a", 65), "two words", "line\nbreak", "plain\n", "\x1b[2J", `quo"te`, "é", "\u202e"} {
		assert.Contains(t, said(value), "does not know (words.inclusion.leaf), so", "%q", value)
	}
}
