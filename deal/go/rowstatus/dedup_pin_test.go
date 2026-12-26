package rowstatus

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPinRowstatusValidUnicode(t *testing.T) {
	validCases := []struct {
		name string
		raw  []byte
	}{
		{"plain ASCII", []byte(`{"a":"hello"}`)},
		{"valid UTF-8 multi-byte", []byte(`{"a":"café 🚀 日本語"}`)},
		{"valid surrogate pair", []byte(`{"a":"\uD83D\uDE00"}`)},
		{"lowercase surrogate pair", []byte(`{"a":"\ud83d\ude00"}`)},
		{"escaped backslash before uD800", []byte(`{"a":"\\uD800"}`)},
		{"non-surrogate unicode escape", []byte(`{"a":"\u0041\u00e9"}`)},
		{"truncated u escape less than 4 bytes before EOF", []byte(`{"a":"\uD8`)},
		{"hex4 non-hex 4th char matches xdealv1 scan", []byte(`{"a":"\uD800\uDC0z"}`)},
	}
	for _, tc := range validCases {
		t.Run(tc.name, func(t *testing.T) {
			require.NoError(t, validUnicode(tc.raw))
		})
	}

	invalidCases := []struct {
		name string
		raw  []byte
		want string
	}{
		{"invalid UTF-8", []byte("{\"a\":\"\xff\"}"), "invalid UTF-8"},
		{"short uD8 closed by quote yields 0xD800 in hex4", []byte(`{"a":"\uD8"}`), "an unpaired surrogate"},
		{"lone high surrogate", []byte(`{"a":"\uD800"}`), "an unpaired surrogate"},
		{"lone low surrogate", []byte(`{"a":"\uDC00"}`), "an unpaired surrogate"},
		{"high surrogate followed by plain char", []byte(`{"a":"\uD800x"}`), "an unpaired surrogate"},
		{"high surrogate followed by non-low u-escape", []byte(`{"a":"\uD800\u0041"}`), "an unpaired surrogate"},
		{"high surrogate followed by another high surrogate", []byte(`{"a":"\uD800\uD801"}`), "an unpaired surrogate"},
		{"high surrogate truncated before low", []byte(`{"a":"\uD800\uDC`), "an unpaired surrogate"},
	}
	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			err := validUnicode(tc.raw)
			require.Error(t, err)
			assert.Equal(t, tc.want, err.Error())
		})
	}
}
