package gooselimit_test

import (
	"math/big"
	"os"
	"regexp"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// The Goose mailbox keeps a Python copy of MaxReplyBytes. The check lives here,
// not in the Goose job, so a go.mod bump that moves the limit runs it too (this
// module's go.mod and go.sum are in the goose job's path filter).
func TestGooseMailboxReplyLimit(t *testing.T) {
	text, err := os.ReadFile("../../../python/examples/goose/nostr_mailbox.py")
	require.NoError(t, err)
	m := regexp.MustCompile(`(?m)^MAX_REPLY_BYTES = (\d+) << (\d+)$`).FindSubmatch(text)
	require.NotNil(t, m, "nostr_mailbox.py no longer defines MAX_REPLY_BYTES as N << M")
	n, ok := new(big.Int).SetString(string(m[1]), 10)
	require.True(t, ok)
	shift, err := strconv.ParseUint(string(m[2]), 10, 8)
	require.NoError(t, err)
	// big.Int, as Python's integers: an int would wrap and could compare equal.
	assert.Equal(t, big.NewInt(int64(evidencebook.MaxReplyBytes)).String(), n.Lsh(n, uint(shift)).String())
}
