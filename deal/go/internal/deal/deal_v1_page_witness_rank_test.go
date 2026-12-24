package deal

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// lastShelfCheckpoint is the shelf checkpoint of the selected profile's last
// cadence tick.
func lastShelfCheckpoint(t *testing.T) []byte {
	t.Helper()
	var out []byte
	withSession(t, func(s *dealSession) {
		c, _, err := s.cadenceOf(t.Context())
		require.NoError(t, err)
		last, ok, err := c.Last(t.Context())
		require.NoError(t, err)
		require.True(t, ok)
		out = last.Checkpoint
	})
	return out
}

// When the agreement names no witness, a newer stamp whose receipt verifies
// but carries no registration time must not hide the pinned witness's time on
// an older stamp of the same book: the report page ranks stamps by a receipt
// that verifies under its directory and supplies a time, while `checkpoint
// proof` keeps its agreement-based ranking and still writes the newer stamp
// (evidencebook#1680).
func TestV1ReportPageRanksStampsByAWitnessTimeNotByTheNewestReceipt(t *testing.T) {
	usePluginVerify(t)
	public, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	keyID := hex.EncodeToString(public)
	endpoint, _ := countingWitness(t)
	dealFixture(t)
	h := agreedBoth(t, offerTo) // the agreement names no witness
	h.buyer.act(t)
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	p.Checkpoint.Endpoint, p.Checkpoint.PublicKey = endpoint, keyID
	require.NoError(t, cli.SaveProfile(p, true))

	// The older stamp: the pinned witness registered it, with a time.
	clockAt(t, cli.Clock().Add(time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	olderAt := cli.Clock().UTC().Truncate(time.Second)
	witnessLastStamp(t, endpoint, key, olderAt)
	older := lastShelfCheckpoint(t)

	// A newer stamp of the unchanged book: a receipt that verifies, no time.
	clockAt(t, cli.Clock().Add(72*time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	witnessLastStamp(t, endpoint, key, time.Time{})
	newer := lastShelfCheckpoint(t)
	require.NotEqual(t, older, newer, "the second tick made a second stamp")

	dir := t.TempDir()
	html, copyFile := filepath.Join(dir, "page.html"), filepath.Join(dir, "copy.json")
	dealRun(t, "report", "--deal", h.dealID, "--html", html)
	dealRun(t, "report", "--deal", h.dealID, "--bundle", copyFile)
	page, err := os.ReadFile(html)
	require.NoError(t, err)
	got := witnessedStatusOf(t, page)
	require.NotNil(t, got)
	assert.Equal(t, "verified", got["status"], "%v", got)
	assert.Equal(t, olderAt.Format(time.RFC3339), got["at"], "the older stamp's time, not withheld")

	// `checkpoint proof` is unchanged: no witness is named, so the newest
	// stamp with a receipt is the proof.
	proofFile := filepath.Join(dir, "proof.json")
	dealRun(t, "checkpoint", "proof", "--deal", h.dealID, "--copy", copyFile, "--out", proofFile)
	var written struct {
		StampProof struct {
			ShelfCheckpoint json.RawMessage `json:"shelf_checkpoint"`
		} `json:"stamp_proof"`
	}
	require.NoError(t, json.Unmarshal(mustRead(t, proofFile), &written))
	var wrote []byte
	require.NoError(t, json.Unmarshal(written.StampProof.ShelfCheckpoint, &wrote))
	assert.True(t, bytes.Equal(newer, wrote), "checkpoint proof keeps the newest stamp with a receipt")
}

// The page's witness time is the first one the witness signed over the copy's
// records: a later stamp of the unchanged book does not move it, while
// `checkpoint proof` still writes the newest (evidencebook#2001).
func TestV1ReportPageKeepsTheEarliestWitnessTime(t *testing.T) {
	usePluginVerify(t)
	public, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	keyID := hex.EncodeToString(public)
	endpoint, _ := countingWitness(t)
	dealFixture(t)
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	p.Checkpoint.Endpoint, p.Checkpoint.PublicKey = endpoint, keyID
	require.NoError(t, cli.SaveProfile(p, true))

	// A stamp from before the book's last record does not cover the copy, however
	// early its time.
	clockAt(t, cli.Clock().Add(time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	witnessLastStamp(t, endpoint, key, cli.Clock().UTC().Truncate(time.Second))
	dealRun(t, "statement", "--deal", h.dealID, "--statement", "paid_as_agreed=met", "--out", filepath.Join(t.TempDir(), "buyer-s.json"))

	clockAt(t, cli.Clock().Add(time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	firstAt := cli.Clock().UTC().Truncate(time.Second)
	witnessLastStamp(t, endpoint, key, firstAt)
	dir := t.TempDir()
	seen := func(name string) any {
		html := filepath.Join(dir, name)
		dealRun(t, "report", "--deal", h.dealID, "--html", html)
		page, err := os.ReadFile(html)
		require.NoError(t, err)
		got := witnessedStatusOf(t, page)
		require.NotNil(t, got)
		require.Equal(t, "verified", got["status"], "%v", got)
		return got["at"]
	}
	assert.Equal(t, firstAt.Format(time.RFC3339), seen("first.html"))

	clockAt(t, cli.Clock().Add(72*time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	witnessLastStamp(t, endpoint, key, cli.Clock().UTC().Truncate(time.Second))
	newer := lastShelfCheckpoint(t)
	assert.Equal(t, firstAt.Format(time.RFC3339), seen("later.html"), "a later stamp does not move the time")

	// Receipts can arrive out of stamp order: a later stamp signed earlier is
	// the earlier time.
	clockAt(t, cli.Clock().Add(time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	witnessLastStamp(t, endpoint, key, firstAt.Add(-time.Minute))
	newer = lastShelfCheckpoint(t)
	assert.Equal(t, firstAt.Add(-time.Minute).Format(time.RFC3339), seen("out-of-order.html"))

	copyFile, proofFile := filepath.Join(dir, "copy.json"), filepath.Join(dir, "proof.json")
	dealRun(t, "report", "--deal", h.dealID, "--bundle", copyFile)
	dealRun(t, "checkpoint", "proof", "--deal", h.dealID, "--copy", copyFile, "--out", proofFile)
	var written struct {
		StampProof struct {
			ShelfCheckpoint json.RawMessage `json:"shelf_checkpoint"`
		} `json:"stamp_proof"`
	}
	require.NoError(t, json.Unmarshal(mustRead(t, proofFile), &written))
	var wrote []byte
	require.NoError(t, json.Unmarshal(written.StampProof.ShelfCheckpoint, &wrote))
	assert.True(t, bytes.Equal(newer, wrote), "checkpoint proof keeps the newest stamp with a receipt")
}

// With no receipt that supplies a time under the directory, the page keeps the
// newest stamp holding any receipt: the answer is the same `withheld` as
// before, not a failure (evidencebook#1680).
func TestV1ReportPageWithNoTimedReceiptStaysWithheld(t *testing.T) {
	usePluginVerify(t)
	public, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	endpoint, _ := countingWitness(t)
	dealFixture(t)
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	p.Checkpoint.Endpoint, p.Checkpoint.PublicKey = endpoint, hex.EncodeToString(public)
	require.NoError(t, cli.SaveProfile(p, true))
	clockAt(t, cli.Clock().Add(time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	witnessLastStamp(t, endpoint, key, time.Time{})

	html := filepath.Join(t.TempDir(), "page.html")
	dealRun(t, "report", "--deal", h.dealID, "--html", html)
	page, err := os.ReadFile(html)
	require.NoError(t, err)
	got := witnessedStatusOf(t, page)
	require.NotNil(t, got)
	assert.Equal(t, "withheld", got["status"], "%v", got)
}
