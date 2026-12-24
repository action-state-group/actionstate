// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"encoding/base64"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A second order note adds an opening and replaces none, and an opening is no
// order check: no copy says checks were left out because of it
// (actionstate#3185).
func TestOrderOpeningsAreKeptInOrder(t *testing.T) {
	h := buyerOpenedV1(t)
	first := orderOpening{Protocol: "ucp", SHA256: strings.Repeat("1", 64), Nonce: strings.Repeat("a", 64)}
	second := orderOpening{Protocol: "ucp", SHA256: strings.Repeat("2", 64), Nonce: strings.Repeat("b", 64)}
	withSession(t, func(s *dealSession) {
		none, err := s.orderOpeningsOf(t.Context(), h.dealID)
		require.NoError(t, err)
		assert.Empty(t, none)
		require.NoError(t, s.keepOrderOpening(t.Context(), h.dealID, first))
		require.NoError(t, s.keepOrderOpening(t.Context(), h.dealID, second))
		got, err := s.orderOpeningsOf(t.Context(), h.dealID)
		require.NoError(t, err)
		assert.Equal(t, []orderOpening{first, second}, got)
		has, err := s.hasOrderChecks(t.Context(), h.dealID)
		require.NoError(t, err)
		assert.False(t, has)
	})
}

// On a deal that names an adjudicator, noting the order seals a commitment to
// it, the adjudicator's copy carries it and neither the nonce nor the plain
// hash, and the dispute tells the buyer what opens it (actionstate#3185).
func TestAnOrderNoteCommitsToTheOrderForTheAdjudicator(t *testing.T) {
	h, _ := adjudicatedDeal(t)
	h.buyer.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	sha := strings.Repeat("3", 64)
	toSend := filepath.Join(t.TempDir(), "order-statement.json")
	note := dealRun(t, "note", "--deal", h.dealID, "--kind", "evidence", "--out", toSend, "--input",
		writeJSON(t, `{"about":"the order as received","source":"ucp_order","detail":"sha256:`+sha+`"}`))
	require.Equal(t, "sealed", note["order_hash"], "%v", note)
	var o orderOpening
	withSession(t, func(s *dealSession) {
		kept, err := s.orderOpeningsOf(t.Context(), h.dealID)
		require.NoError(t, err)
		require.Len(t, kept, 1)
		o = kept[0]
	})
	commitment, err := dealapi.OrderCommitment(o.Nonce, sha)
	require.NoError(t, err)

	// An opening kept for a seal that failed opens nothing, so it is not listed.
	withSession(t, func(s *dealSession) {
		require.NoError(t, s.keepOrderOpening(t.Context(), h.dealID, orderOpening{Protocol: "ucp", SHA256: strings.Repeat("4", 64), Nonce: strings.Repeat("5", 64)}))
	})

	dispute := dealRun(t, "dispute", "--deal", h.dealID, "--row", "paid_as_agreed", "--out", filepath.Join(t.TempDir(), "d.json"))
	assert.Len(t, dispute["order_openings"], 1)
	sent := openedText(t, toSend)
	assert.Contains(t, sent, commitment)
	assert.NotContains(t, sent, o.Nonce)
	assert.NotContains(t, sent, sha)

	// The seller counts the dispute only with the statement before it.
	h.seller.act(t)
	assert.Equal(t, "kept, and counted", dealRun(t, "receive", toSend)["record"])
	assert.Equal(t, "kept, and counted", dealRun(t, "receive", dispute["file"].(string))["record"])
	h.buyer.act(t)

	text := openedText(t, adjudicatorCopy(t, h.buyer, h.dealID))
	assert.Contains(t, text, commitment)
	assert.NotContains(t, text, o.Nonce)
	assert.NotContains(t, text, sha)
}

// A deal with no adjudicator seals nothing new for an order note.
func TestAnOrderNoteOnADealWithNoAdjudicatorCommitsToNothing(t *testing.T) {
	h := buyerOpenedV1(t)
	note := dealRun(t, "note", "--deal", h.dealID, "--kind", "evidence", "--input",
		writeJSON(t, `{"about":"the order as received","source":"ucp_order","detail":"sha256:`+strings.Repeat("3", 64)+`"}`))
	assert.NotContains(t, note, "order_hash", "%v", note)
	withSession(t, func(s *dealSession) {
		kept, err := s.orderOpeningsOf(t.Context(), h.dealID)
		require.NoError(t, err)
		assert.Empty(t, kept)
	})
}

// openedText is a bundle file with every encoded payload opened, so a search
// sees what a reader of it sees.
func openedText(t *testing.T, path string) string {
	t.Helper()
	text := string(mustRead(t, path))
	for _, m := range regexp.MustCompile(`"([A-Za-z0-9+/_-]{40,}={0,2})"`).FindAllStringSubmatch(text, -1) {
		for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawURLEncoding} {
			if raw, err := enc.DecodeString(m[1]); err == nil {
				text += "\n" + string(raw)
				break
			}
		}
	}
	return text
}

// noteAdjudicatedOrder agrees an adjudicated deal and notes the order on the buyer's side,
// with no --out, returning what the note printed.
func noteAdjudicatedOrder(t *testing.T) (*handshakeV1, map[string]any) {
	t.Helper()
	h, _ := adjudicatedDeal(t)
	h.buyer.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	note := dealRun(t, "note", "--deal", h.dealID, "--kind", "evidence", "--input",
		writeJSON(t, `{"about":"the order as received","source":"ucp_order","detail":"sha256:`+strings.Repeat("3", 64)+`"}`))
	return h, note
}

// Without --out, the note's send_file is what the seller receives, and the
// dispute's standard output is the file to send alone, the opening on standard
// error.
func TestAnOrderStatementAndItsOpeningWithoutOut(t *testing.T) {
	h, note := noteAdjudicatedOrder(t)
	send, ok := note["send_file"].(map[string]any)
	require.True(t, ok, "%v", note)

	c := testCommand()
	var stdout, stderr bytes.Buffer
	c.SetOut(&stdout)
	c.SetErr(&stderr)
	c.SetArgs([]string{"--profile", "deal", "deal", "dispute", "--deal", h.dealID, "--row", "paid_as_agreed"})
	require.NoError(t, c.ExecuteContext(t.Context()))
	var push v1Push
	require.NoError(t, cli.DecodeJSONAs("stdout", stdout.Bytes(), &push))
	assert.NotContains(t, stdout.String(), "order_openings")
	assert.Contains(t, stderr.String(), strings.Repeat("3", 64))

	h.seller.act(t)
	assert.Equal(t, "kept, and counted", dealRun(t, "receive", writeJSONFile(t, "statement.json", send))["record"])
	assert.Equal(t, "kept, and counted", dealRun(t, "receive", writeJSON(t, stdout.String()))["record"])
}

// An opening that cannot be read is said, and holds back neither a dispute nor
// its withdrawal.
func TestAnUnreadableOpeningDoesNotHoldBackADispute(t *testing.T) {
	h, _ := noteAdjudicatedOrder(t)
	withSession(t, func(s *dealSession) {
		book, err := s.shelf.Open(t.Context(), dealOrderLogID(h.dealID))
		require.NoError(t, err)
		_, err = book.Append(t.Context(), evidencebook.Entry{RecordType: orderOpeningRecordType, EpistemicType: evidencebook.ProducerClaim, Payloads: [][]byte{[]byte(`"not an opening"`)}})
		require.NoError(t, err)
	})
	file := filepath.Join(t.TempDir(), "dispute.json")
	out := dealRun(t, "dispute", "--deal", h.dealID, "--row", "paid_as_agreed", "--out", file)
	assert.NotEmpty(t, out["order_openings_error"], "%v", out)
	assert.FileExists(t, file)
	back := dealRun(t, "dispute", "--deal", h.dealID, "--row", "paid_as_agreed", "--withdraw", "--out", filepath.Join(t.TempDir(), "w.json"))
	assert.NotContains(t, back, "order_openings_error")
}
