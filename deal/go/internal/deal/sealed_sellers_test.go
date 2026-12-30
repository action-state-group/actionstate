// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"os"
	"path/filepath"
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

func TestAGoneSellerIsSaidForAPayment(t *testing.T) {
	deal, _, kestrelDir := twoSellers(t)
	require.NoError(t, os.RemoveAll(kestrelDir))
	got := payAgain(t, deal)
	assert.Contains(t, got, `The records of "Kestrel" are missing on this computer (`)
	assert.Contains(t, got, "Until then your agent can't make payments to this seller")

	_, err := invoke(t, "", "--profile", "deal", "deal", "list", "--json")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "an older copy could hide a payment.")
	assert.NotContains(t, err.Error(), "Until then")
}

func TestAGoneSellerIsInTheTotal(t *testing.T) {
	line := sellerGoneLine("A", "p", true, true)
	assert.Equal(t, `The records of "A" are missing on this computer (p). If you moved that folder, put the same one back; an older copy could hide a payment. Until then your agent can't make payments to this seller, or any payment that counts toward a total that includes this seller.`, line)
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
	const rest = ". Rename only that file and leave everything else in the folder: a new one is made the next time your agent records something for this seller."
	const first = `The record key file for "A" can't be read on this computer (p). Until this is fixed, your agent can't do anything with this seller`
	assert.Equal(t, first+rest, recordKeyUnreadableLine("A", "p", false))
	assert.Equal(t, first+", or make payments that count toward a total that includes this seller"+rest, recordKeyUnreadableLine("A", "p", true))
}
