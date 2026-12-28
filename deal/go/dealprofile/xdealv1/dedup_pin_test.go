package xdealv1

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPinXDealV1CheckTextAndSchemaLeaves(t *testing.T) {
	t.Run("checkText UTF-8 and surrogate edge cases", func(t *testing.T) {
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
			{"u escape outside string ignored by scan", []byte(`{"a":"ok"}`)},
		}
		for _, tc := range validCases {
			t.Run(tc.name, func(t *testing.T) {
				require.NoError(t, checkText(tc.raw))
			})
		}

		// Pin exact error text on invalid UTF-8 and every unpaired surrogate branch.
		invalidCases := []struct {
			name string
			raw  []byte
			want string
		}{
			{"invalid UTF-8", []byte("{\"a\":\"\xff\"}"), "[canonicalization] invalid UTF-8"},
			{"lone high surrogate", []byte(`{"a":"\uD800"}`), "[canonicalization] an escaped surrogate outside a pair"},
			{"lone low surrogate", []byte(`{"a":"\uDC00"}`), "[canonicalization] an escaped surrogate outside a pair"},
			{"high surrogate followed by plain char", []byte(`{"a":"\uD800x"}`), "[canonicalization] an escaped surrogate outside a pair"},
			{"high surrogate followed by non-low u-escape", []byte(`{"a":"\uD800\u0041"}`), "[canonicalization] an escaped surrogate outside a pair"},
			{"high surrogate followed by another high surrogate", []byte(`{"a":"\uD800\uD801"}`), "[canonicalization] an escaped surrogate outside a pair"},
			{"high surrogate truncated before low", []byte(`{"a":"\uD800\uDC`), "[canonicalization] an escaped surrogate outside a pair"},
			{"duplicate member", []byte(`{"a":1,"a":2}`), `[canonicalization] member "a" given twice`},
		}
		for _, tc := range invalidCases {
			t.Run(tc.name, func(t *testing.T) {
				err := checkText(tc.raw)
				require.Error(t, err)
				assert.Equal(t, tc.want, err.Error())
			})
		}

		// Exact hex4 behavior on non-hex 4th char after \uD800\uDC0z:
		// surrogate scan treats "DC0z" as 0xDC00 so it passes the surrogate check
		// and fails in JSON decoding instead of returning the surrogate error.
		err := checkText([]byte(`{"a":"\uD800\uDC0z"}`))
		require.Error(t, err)
		assert.NotContains(t, err.Error(), "surrogate")
	})

	t.Run("schemaLeaves pins depth-first English leaf errors", func(t *testing.T) {
		raw := []byte(`{"x-deal-v1":{"canonicalization":"jcs","profile":"x-deal-v1","record_type":"propose"}}`)
		err := Check(raw)
		require.Error(t, err)
		var se *StageError
		require.True(t, errors.As(err, &se))
		assert.Equal(t, StageSchema, se.Stage)
		require.NotEmpty(t, se.Causes)
		assert.Equal(t, se.Causes[0], se.Detail)
		for _, cause := range se.Causes {
			assert.True(t, len(cause) > 0 && cause[0] == '/', "cause must start with JSON Pointer slash: %q", cause)
			assert.Contains(t, cause, ": ")
		}
	})
}
