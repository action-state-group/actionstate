package deal

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// An --out file that is already there is named, and asking again with a new
// name writes the same agreement (actionstate#4045).
func TestAgreeNamesAnOutFileThatIsAlreadyThere(t *testing.T) {
	h := newHandshakeV1(t)
	admit := sealAdmit(t, "GO")
	taken := filepath.Join(t.TempDir(), "taken.json")
	require.NoError(t, os.WriteFile(taken, []byte("{}"), 0o600))
	msg := v1Err(t, "agree", h.offer, "--admit", admit, "--out", taken)
	assert.Contains(t, msg, "--out "+taken+" already exists with other contents; the record is sealed, so ask again with a new file name")
	again := filepath.Join(t.TempDir(), "again.json")
	dealRun(t, "agree", h.offer, "--admit", admit, "--out", again)
	assert.Equal(t, readPush(t, h.sellerAgree).Record, readPush(t, again).Record)
}
