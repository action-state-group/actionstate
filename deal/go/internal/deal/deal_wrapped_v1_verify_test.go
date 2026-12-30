// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/base64"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

const (
	keptPage    = "<html><h1>Refunds</h1><p>Returns accepted for 30 days.</p><p>We ship on Mondays.</p></html>"
	changedPage = "<html><h1>Refunds</h1><p>Final sale. No returns or refunds.</p><p>We ship on Mondays.</p></html>"
)

// The buyer gets the kept page back from a v1 deal and compares it with the
// shop's page of today, which differs in one sentence (actionstate#4273).
func TestAKeptPageIsWrittenBackAndComparedOnAV1Deal(t *testing.T) {
	h := everydayBuyer(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "evidence", "--object", writeFile(t, "page.html", []byte(keptPage)),
		"--headers", writeFile(t, "h", []byte("HTTP/1.1 200 OK")), "--object-type", "shop.refund-page")

	dir := t.TempDir()
	res, err := verifyObject(t, "--deal", h.dealID, "--out", dir)
	require.NoError(t, err)
	got := res["objects"].([]any)[0].(map[string]any)
	assert.Equal(t, verifyPass, got["sealed_record"])
	assert.Equal(t, verifyPass, got["object_digest"])
	assert.Equal(t, verifyPass, got["carrier_headers"])
	assert.NotContains(t, got, "note")
	assert.Equal(t, keptPage, string(mustRead(t, filepath.Join(dir, "object"))))
	_, err = verifyObject(t, "--deal", h.dealID, "--out", dir)
	require.ErrorIs(t, err, cli.ErrInput, "never over a file already there")

	res, err = verifyObject(t, "--deal", h.dealID, "--object", writeFile(t, "now.html", []byte(changedPage)))
	require.ErrorIs(t, err, cli.ErrObjectUnverified)
	got = res["objects"].([]any)[0].(map[string]any)
	assert.Equal(t, verifyFail, got["object_digest"])
	assert.Equal(t, verifyPass, got["sealed_record"])
	assert.Regexp(t, `^The file you gave differs from the one kept at step \d+\. The kept copy still matches its sealed record\.$`, got["note"])

	out := t.TempDir()
	res, err = verifyObject(t, "--deal", h.dealID, "--object", writeFile(t, "now.html", []byte(changedPage)), "--out", out)
	require.ErrorIs(t, err, cli.ErrObjectUnverified)
	assert.Contains(t, res["objects"].([]any)[0].(map[string]any)["note"], "It is written to "+filepath.Join(out, "object")+".")
	assert.Equal(t, keptPage, string(mustRead(t, filepath.Join(out, "object"))))

	res, err = verifyObject(t, "--deal", h.dealID, "--headers", writeFile(t, "h2", []byte("HTTP/1.1 404 Not Found")))
	require.ErrorIs(t, err, cli.ErrObjectUnverified)
	assert.Equal(t, verifyFail, res["objects"].([]any)[0].(map[string]any)["carrier_headers"])
}

// A local step that no longer says what was sealed fails, and is not told as
// a difference in the file given.
func TestAChangedLocalStepFailsAgainstTheSealedRecord(t *testing.T) {
	h := everydayBuyer(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "evidence", "--object", writeFile(t, "page.html", []byte(keptPage)), "--object-type", "shop.refund-page")
	withSession(t, func(s *dealSession) {
		events, err := s.useV1Held(t.Context(), h.dealID)
		require.NoError(t, err)
		se := events[len(events)-1]
		require.NotNil(t, se.Event.Evidence)
		ok, err := s.v1SealedHolds(t.Context(), h.dealID, se)
		require.NoError(t, err)
		assert.True(t, ok)
		ok, err = s.v1SealedHolds(t.Context(), "deal-0000000000000000", se)
		require.NoError(t, err)
		assert.False(t, ok, "another deal's record does not stand for this one")
		for name, change := range map[string]func(*dealWrapped){
			"bytes and digest": func(w *dealWrapped) {
				w.Object = []byte(changedPage)
				w.Digest, err = wrappedDigest(w.Object, w.Octets)
				require.NoError(t, err)
			},
			"type":          func(w *dealWrapped) { w.Type = "delivery.proof" },
			"bytes removed": func(w *dealWrapped) { w.Object = nil },
		} {
			changed := *se.Event.Evidence.Wrapped
			change(&changed)
			other := se
			other.Event.Evidence = &dealEvidence{Wrapped: &changed}
			ok, err = s.v1SealedHolds(t.Context(), h.dealID, other)
			require.NoError(t, err)
			assert.False(t, ok, name)
		}
	})
}

// A kept copy that no longer matches its digest is never written out, even
// beside a good file given with --object.
func TestAChangedKeptCopyIsNotWrittenBesideAGoodFile(t *testing.T) {
	h := everydayBuyer(t)
	page := writeFile(t, "page.html", []byte(keptPage))
	dealRun(t, "note", "--deal", h.dealID, "--kind", "evidence", "--object", page, "--object-type", "shop.refund-page")
	withSession(t, func(s *dealSession) {
		res, err := s.db.ExecContext(t.Context(), `UPDATE deal_v1_events SET local=json_set(local, '$.evidence.wrapped.object', ?) WHERE deal_id=? AND kind='evidence'`,
			base64.StdEncoding.EncodeToString([]byte(changedPage)), h.dealID)
		require.NoError(t, err)
		n, err := res.RowsAffected()
		require.NoError(t, err)
		require.EqualValues(t, 1, n)
	})
	dir := t.TempDir()
	_, err := verifyObject(t, "--deal", h.dealID, "--object", page, "--out", dir)
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, err.Error(), "nothing written")
	assert.NoFileExists(t, filepath.Join(dir, "object"))
}
