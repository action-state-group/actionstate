package deal

import (
	"encoding/base64"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A presented checkpoint's cose is strict base64url: no line break, padding or
// stray trailing bits (#2643).
func TestDecodeCheckpointCOSEIsStrict(t *testing.T) {
	good := base64.RawURLEncoding.EncodeToString([]byte("checkpoint"))
	got, err := decodeCheckpointCOSE(good)
	require.NoError(t, err)
	assert.Equal(t, []byte("checkpoint"), got)

	for name, bad := range map[string]string{
		"wrapped":       good[:4] + "\n" + good[4:],
		"carriage":      good + "\r",
		"padded":        good + "==",
		"trailing bits": "QR",
	} {
		_, err := decodeCheckpointCOSE(bad)
		assert.Error(t, err, name)
	}
}
