// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// twoSellers is a buyer with a paid deal with Alder and one with Kestrel, and
// the directories their records are in.
func twoSellers(t *testing.T) (deal string, root, kestrelDir string) {
	t.Helper()
	alder, kestrel, buyer := newV1Side(t), newV1Side(t), newV1Side(t)
	buyer.act(t)
	dealRun(t, "seller", "on")
	deal = buyFrom(t, buyer, alder, "Alder")
	buyFrom(t, buyer, kestrel, "Kestrel")
	withSession(t, func(s *dealSession) {
		st, err := s.namedSeller(t.Context(), "Kestrel")
		require.NoError(t, err)
		root, kestrelDir = s.storeDir(), st.storeDir()
	})
	return deal, root, kestrelDir
}

func payAgain(t *testing.T, deal string) string {
	t.Helper()
	out, err := invoke(t, "", "--profile", "deal", "deal", "check", "--deal", deal, "--input", writeJSON(t, cardPay))
	require.Error(t, err, out)
	return err.Error()
}

const goneTail = "Until then your agent can't make any payments, because it can't tell whether one was already made. You can still pay yourself, but this check won't cover it."

// A gone seller stops a payment to another seller, with no total set; a settle
// and an answer on the gone seller's deal say the same.
func TestAGoneSellerIsSaidForAPayment(t *testing.T) {
	deal, _, kestrelDir := twoSellers(t)
	var gone string
	withSession(t, func(s *dealSession) {
		st, err := s.namedSeller(t.Context(), "Kestrel")
		require.NoError(t, err)
		ids, err := st.v1DealIDs(t.Context())
		require.NoError(t, err)
		require.Len(t, ids, 1)
		gone = ids[0]
	})
	require.NoError(t, os.RemoveAll(kestrelDir))
	got := payAgain(t, deal)
	assert.Contains(t, got, `The records of "Kestrel" are missing on this computer (`)
	assert.Contains(t, got, goneTail)
	for _, args := range [][]string{
		{"settle", "--deal", gone, "--check", strings.Repeat("a", 64), "--sent", "--payment-ref-type", "ln.payment_hash"},
		{"note", "--deal", gone, "--kind", "approval", "--check", strings.Repeat("a", 64), "--choice", "proceed", "--said", "yes"},
	} {
		assert.Contains(t, v1Err(t, args...), goneTail, args[0])
	}

	_, err := invoke(t, "", "--profile", "deal", "deal", "list", "--json")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "put the same one back, not an older copy.")
	assert.NotContains(t, err.Error(), "Until then")
}

// The list of sellers and a seller's folder both gone: the missing list is not
// read as no sellers yet.
func TestALostListAndSellerStopAPayment(t *testing.T) {
	deal, root, kestrelDir := twoSellers(t)
	require.NoError(t, os.Remove(filepath.Join(root, sellersMadeFile)))
	require.NoError(t, os.RemoveAll(kestrelDir))
	got := payAgain(t, deal)
	assert.Contains(t, got, "The list of your sellers (")
	assert.Contains(t, got, "Until it can be read, your agent can't make payments.")
	assert.NoFileExists(t, filepath.Join(root, sellersMadeFile))
}

func TestALostListAndOnlySellerStopAPayment(t *testing.T) {
	alder, buyer := newV1Side(t), newV1Side(t)
	buyer.act(t)
	dealRun(t, "seller", "on")
	deal := buyFrom(t, buyer, alder, "Alder")
	var root string
	withSession(t, func(s *dealSession) { root = s.storeDir() })
	require.NoError(t, os.Remove(filepath.Join(root, sellersMadeFile)))
	require.NoError(t, os.RemoveAll(filepath.Join(root, sellersDir)))
	assert.Contains(t, payAgain(t, deal), "The list of your sellers (")
}

func TestAnUnreadableRecordKeyIsSaid(t *testing.T) {
	assert.Equal(t, `The record key file for "A" can't be read on this computer (p). Until this is fixed, your agent can't make any payments. Rename only that file and leave everything else in the folder: a new one is made the next time your agent records something for this seller.`,
		recordKeyUnreadableLine("A", "p"))
	path := filepath.Join(t.TempDir(), "key.json")
	assert.True(t, recordKeyReadable(path), "a missing file is made again")
	require.NoError(t, os.WriteFile(path, []byte("{"), 0o600))
	assert.False(t, recordKeyReadable(path))
}
