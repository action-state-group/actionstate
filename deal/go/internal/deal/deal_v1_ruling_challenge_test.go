// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"crypto/ed25519"
	"encoding/hex"
	"path/filepath"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/action-state-group/evidencebook/deal/go/dealprofile/xdealv1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// rulingChallengeBy is the ruling's challenge_by and at, read from the file
// the command wrote.
func rulingChallengeBy(t *testing.T, file string) (challengeBy, at string) {
	t.Helper()
	read, err := xdealv1.VerifyBook(readPush(t, file).Record)
	require.NoError(t, err)
	rb, ok := read.Record.Body.(*xdealv1.RulingBody)
	require.True(t, ok)
	return rb.ChallengeBy, read.Record.Block.At
}

// The adjudicator sets challenge_by to the ruling's time plus 7 days when it
// first decides the ruling, and a retry sends the ruling it first sealed, a
// recomputed deadline never turning it into another one: with a new --out
// file and with the file the first run wrote (evidencebook#2006).
func TestARulingStatesItsChallengeDeadlineOnceAndRetriesKeepIt(t *testing.T) {
	h, adj := adjudicatedDeal(t)
	h.buyer.act(t)
	dispute := filepath.Join(t.TempDir(), "dispute.json")
	dealRun(t, "dispute", "--deal", h.dealID, "--row", "paid_as_agreed", "--out", dispute)
	buyerCopy := adjudicatorCopy(t, h.buyer, h.dealID)

	adj.act(t)
	file := filepath.Join(t.TempDir(), "ruling.json")
	args := []string{"ruling", "--deal", h.dealID, "--row", "paid_as_agreed", "--value", "met", "--against", "seller", "--offer", h.offerFile, "--final",
		"--dispute", dispute, "--copy", buyerCopy}
	first := dealRun(t, append(args, "--out", file)...)
	require.Equal(t, true, first["sealed"])
	deadline, at := rulingChallengeBy(t, file)
	sealedAt, err := time.Parse(time.RFC3339, at)
	require.NoError(t, err)
	assert.Equal(t, sealedAt.Add(ChallengeWindow).Format(time.RFC3339), deadline, "the ruling's at plus 7 days")
	assert.Equal(t, 7*24*time.Hour, ChallengeWindow)

	// An hour later a retry would compute another deadline.
	clockAt(t, cli.Clock().Add(time.Hour))
	again := dealRun(t, append(args, "--out", filepath.Join(t.TempDir(), "again.json"))...)
	assert.Equal(t, false, again["sealed"], "a retry seals nothing")
	assert.Equal(t, first["ruling"], again["ruling"])

	// The same --out the first run wrote: accepted, not refused as another
	// record, and still the first deadline.
	clockAt(t, cli.Clock().Add(time.Hour))
	same := dealRun(t, append(args, "--out", file)...)
	assert.Equal(t, false, same["sealed"])
	assert.Equal(t, first["ruling"], same["ruling"])
	kept, _ := rulingChallengeBy(t, file)
	assert.Equal(t, deadline, kept)
}

// A ruling sealed before the member existed keeps stating none: the command
// run again sends it as it is, and seals nothing (evidencebook#2006).
func TestALegacyRulingKeepsStatingNoChallengeDeadline(t *testing.T) {
	h, adj := adjudicatedDeal(t)
	h.buyer.act(t)
	dispute := filepath.Join(t.TempDir(), "dispute.json")
	dealRun(t, "dispute", "--deal", h.dealID, "--row", "paid_as_agreed", "--out", dispute)
	buyerCopy := adjudicatorCopy(t, h.buyer, h.dealID)

	adj.act(t)
	withSession(t, func(s *dealSession) {
		d, copies, err := readCaseInputs(dispute, []string{buyerCopy}, s.coseKeys...)
		require.NoError(t, err)
		cs, err := xdealv1.CheckCase(d, copies, hex.EncodeToString(s.key.Public().(ed25519.PublicKey)))
		require.NoError(t, err)
		body := cs.RulingOf("met", xdealv1.Some("seller"), nil, true, "")
		require.Empty(t, body.ChallengeBy)
		_, err = xdealv1.SealRuling(t.Context(), s.shelf, cs, body, cli.Clock())
		require.NoError(t, err)
	})

	clockAt(t, cli.Clock().Add(time.Hour))
	file := filepath.Join(t.TempDir(), "ruling.json")
	out := dealRun(t, "ruling", "--deal", h.dealID, "--row", "paid_as_agreed", "--value", "met", "--against", "seller", "--offer", h.offerFile, "--final",
		"--dispute", dispute, "--copy", buyerCopy, "--out", file)
	assert.Equal(t, false, out["sealed"], "the legacy ruling is the one sent again")
	deadline, _ := rulingChallengeBy(t, file)
	assert.Empty(t, deadline)
}
