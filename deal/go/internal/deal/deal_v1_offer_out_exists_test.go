package deal

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/action-state-group/evidencebook/deal/go/dealprofile/xdealv1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// An --out file that already exists is refused in plain words naming the
// file before anything is sealed, and is left as it was; asking again with a
// new name seals one offer.
func TestOfferOutOnAnExistingFileSaysSo(t *testing.T) {
	h := &handshakeV1{seller: newV1Side(t), buyer: newV1Side(t)}
	input := writeJSON(t, offerTo(h.seller.party.signer))
	file := filepath.Join(t.TempDir(), "offer.json")
	require.NoError(t, os.WriteFile(file, []byte("not an offer\n"), 0o600))
	sealed := func() int {
		var n int
		withSession(t, func(s *dealSession) {
			// No table yet is nothing sealed: the first offer makes it.
			if err := s.db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM deal_sent WHERE kind=?`, xdealv1.TypePropose).Scan(&n); err != nil {
				require.Contains(t, err.Error(), "no such table")
			}
		})
		return n
	}

	_, err := invoke(t, "", "--profile", "deal", "deal", "offer", "--input", input, "--out", file)
	require.Error(t, err)
	assert.Contains(t, err.Error(), file)
	assert.Contains(t, err.Error(), "exists")
	got, rerr := os.ReadFile(file)
	require.NoError(t, rerr)
	assert.Equal(t, "not an offer\n", string(got), "the existing file is untouched")
	assert.Equal(t, 0, sealed(), "a refused ask seals nothing")

	// The offer just written is an existing file too: asking again onto it is
	// refused before a second offer is sealed.
	fresh := filepath.Join(t.TempDir(), "fresh.json")
	dealRun(t, "offer", "--input", input, "--out", fresh)
	raw, rerr := os.ReadFile(fresh)
	require.NoError(t, rerr)
	_, verr := xdealv1.VerifySent(raw, nil)
	require.NoError(t, verr)
	require.Equal(t, 1, sealed())
	_, err = invoke(t, "", "--profile", "deal", "deal", "offer", "--input", input, "--out", fresh)
	require.Error(t, err)
	assert.Equal(t, 1, sealed(), "no second offer is sealed")
}
