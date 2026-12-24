package deal

import (
	"encoding/base64"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A payload that holds a byte no text holds (mojibake pasted with the words)
// is still read, key by key and string by string (actionstate#3027, item 2).
func TestTheShareGateReadsAPayloadWithANonPrintableByte(t *testing.T) {
	bundle := func(payload string) []byte {
		return []byte(`{"extensions":{"evidencebook/payloads":{"p":"` + base64.RawURLEncoding.EncodeToString([]byte(payload)) + `"}}}`)
	}
	for name, payload := range map[string]string{
		"escape before":  "{\"note\":\"meet\\nGrace\",\"raw\":\"\x7f\"}",
		"escaped text":   "{\"note\":\"meet\\nGrace\"}",
		"leading space":  " \n{\"note\":\"meet Grace\",\"raw\":\"\x7f\"}",
		"DEL":            "{\"note\":\"meet Grace\\u007f\",\"raw\":\"\x7f\"}",
		"U+0092":         "{\"note\":\"it\u0092s for Grace\"}",
		"replacement":    "{\"note\":\"\ufffd Grace\"}",
		"invalid UTF-8":  "{\"note\":\"\x92 Grace\"}",
		"in a key":       "{\"Grace\":\"\u0092\"}",
		"nested in list": "{\"a\":[{\"b\":\"\u0092\"},\"Grace\"]}",
	} {
		assert.Error(t, gateCheck(bundle(payload), nil, []string{"Grace"}, nil, nil, 0), "a word, "+name)
		assert.Error(t, gateCheck(bundle(payload), []string{"Grace"}, nil, nil, nil, 0), "a private value, "+name)
	}
	require.NoError(t, gateCheck(bundle("[1234]"), []string{"12341234"}, nil, nil, nil, 0), "two readings of one number are not one number")
	require.NoError(t, gateCheck(bundle("{\"note\":\"it\u0092s a disgrace\"}"), nil, []string{"Grace"}, nil, nil, 0))
}
