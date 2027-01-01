package deal

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/standardhistory"
	"github.com/action-state-group/agent-action-capsule/go/evidencerequest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const askHistory = `{"subject":{"full_history":null},"coverage":{"min_freshness":1}}`

// askForHistory is the request file `deal request` writes for the side acting.
func askForHistory(t *testing.T, input string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "history-request.json")
	out := dealRun(t, "request", "--request", writeJSON(t, input), "--responder", "the other party", "--output", path)
	assert.Contains(t, out["next"], "deal respond")
	assert.FileExists(t, path)
	return path
}

// answerHistory is the reply of the side acting to the request file.
func answerHistory(t *testing.T, request string) (map[string]any, string) {
	t.Helper()
	answer := filepath.Join(t.TempDir(), "answer.json")
	return dealRun(t, "respond", "--request", request, "--requester", "the other party", "--output", answer), answer
}

// A buyer asks the shop for its History with `deal request`, the shop answers
// with `deal respond`, and the buyer's rules check reads that answer.
func TestABuyerAsksForTheShopsHistory(t *testing.T) {
	h := bothAgreed(t)
	c := cardServedBy(t, h, standardhistory.Derivation6)
	h.buyer.act(t)
	request := askForHistory(t, askHistory)

	h.seller.act(t)
	res, answer := answerHistory(t, request)
	require.Equal(t, "artifact", res["outcome"], "%v", res)
	c.answer, c.anchor = answer, answer+cardAnchorSuffix

	c.buyerFor(t)
	c.publishes(t, c.signer)
	got, err := admitWithCard(t, packDeal(t, 4000, 5000, v1Opening), "--card", c.answer, "--card-anchor", c.anchor)
	require.NoError(t, err, "%v", got)
	assert.Equal(t, servedCardVerified, cardStateOf(got), "%v", got["card"])
}

// A seller asks the buyer the same way, and the seller's rules check reads it.
func TestASellerAsksForTheBuyersHistory(t *testing.T) {
	pack := testSellerPack(t)
	s := newSellerSale(t)
	c := cardServedBy(t, &handshakeV1{seller: s.buyer}, standardhistory.Derivation7)
	s.seller.act(t)
	request := askForHistory(t, `{"subject":{"full_history":null},"derivation":"standard_history/7","coverage":{"min_freshness":1}}`)

	s.buyer.act(t)
	res, answer := answerHistory(t, request)
	require.Equal(t, "artifact", res["outcome"], "%v", res)
	c.answer, c.anchor = answer, answer+cardAnchorSuffix

	s.sellerWith(t, pack, c)
	approveSelling(t, pack)
	got, err := admitSale(t, s.dealID, pack, "--card", c.answer, "--card-anchor", c.anchor)
	require.NoError(t, err, "%v", got)
	assert.Equal(t, servedCardVerified, cardStateOf(got), "%v", got["card"])
}

// Answering stays the owner's choice: a person who turned nothing on declines,
// and so does one who turned it off.
func TestAHistoryRequestIsAnsweredOnlyWhenTheOwnerSaysSo(t *testing.T) {
	h := bothAgreed(t)
	h.buyer.act(t)
	request := askForHistory(t, askHistory)
	h.seller.act(t)
	for _, declare := range [][]string{{"--holder-kind", "person"}, {"--holder-kind", "person", "--no-answer"}} {
		dealRun(t, append([]string{"standard-history", "declare"}, declare...)...)
		res, answer := answerHistory(t, request)
		assert.Equal(t, "refusal", res["outcome"], "%v: %v", declare, res)
		assert.Equal(t, "policy_declined", res["reason"], "%v", declare)
		assert.NoFileExists(t, answer+cardAnchorSuffix)
	}
}

// A request cannot name whose history it asks for: it is the receiver's own.
// Neither the asking nor the answering side takes one that names somebody.
func TestAHistoryRequestForSomebodyElsesHistoryIsRefused(t *testing.T) {
	h := bothAgreed(t)
	cardServedBy(t, h, standardhistory.Derivation6)
	named := `{"subject":{"full_history":"somebody else"},"coverage":{"min_freshness":1},"derivation":"standard_history/6","profile":"` + evidencerequest.ProfileID + `"}`

	h.buyer.act(t)
	path := filepath.Join(t.TempDir(), "request.json")
	assert.Contains(t, v1Err(t, "request", "--request", writeJSON(t, named), "--responder", "x", "--output", path), "receiver's own")
	assert.NoFileExists(t, path)

	h.seller.act(t)
	res, answer := answerHistory(t, writeJSON(t, named))
	assert.Equal(t, "refusal", res["outcome"], "%v", res)
	assert.NoFileExists(t, answer+cardAnchorSuffix)
	raw, err := os.ReadFile(answer)
	require.NoError(t, err)
	reply, err := evidencerequest.ParseReply(evidencerequest.Message{Octets: raw, MediaType: evidencerequest.MediaTypeJSON})
	require.NoError(t, err)
	assert.Nil(t, reply.Envelope)
}

// The card command says how a request is answered, and claims none arrived.
func TestTheCardCommandClaimsNoRequest(t *testing.T) {
	assert.Contains(t, cardFileFor, "If the other side sends you a request file")
	for _, claim := range []string{"has asked", "asked you", "has arrived"} {
		assert.NotContains(t, cardFileFor, claim)
	}
}

// A History request this profile cannot send is refused, and a failed write
// still gives the request.
func TestAHistoryRequestThatCannotBeSent(t *testing.T) {
	newV1Side(t)
	path := filepath.Join(t.TempDir(), "request.json")
	ask := func(input string) string {
		return v1Err(t, "request", "--request", writeJSON(t, input), "--responder", "x", "--output", path)
	}
	assert.Contains(t, ask(`{"subject":{"full_history":"somebody else","full_history":null},"coverage":{"min_freshness":1}}`), "--request")
	assert.Contains(t, ask(`{"subject":{"full_history":null}}`), "not a History request")
	assert.Contains(t, ask(`{"subject":{"full_history":null},"coverage":{"min_freshness":1},"derivation":"standard_history/3"}`), "derivation is")
	// A member in another case is not the subject: nothing is written.
	ask(`{"subject":{"checkpoints":null},"Subject":{"full_history":null},"coverage":{"min_freshness":1}}`)
	assert.NoFileExists(t, path)
}

// assertCardChecked holds an admission's answer to actionstate#4612: the
// counts are the holder's own, and only a verified card is said to be signed.
func assertCardChecked(t *testing.T, res map[string]any) {
	t.Helper()
	said, _ := res["card_checked"].(string)
	assert.Contains(t, said, "their own statement, not checked against any deal", "%v", res)
	if cardStateOf(res) == servedCardVerified {
		assert.Contains(t, said, "they sent it and it was not changed")
		return
	}
	assert.NotContains(t, said, "signature")
	assert.NotContains(t, said, "they sent it")
}

// A node book answers its own history too: a request that names whose history
// it wants is not answered.
func TestANodeRefusesAHistoryRequestThatNamesSomebody(t *testing.T) {
	dealFixture(t)
	_, err := nodeAppend(t, "--book", "goose/node", "--type", "goose_joined", "--statement", writeJSON(t, `{"node":"n1"}`))
	require.NoError(t, err)
	for _, subject := range []string{`{"full_history":"somebody else"}`, `{"full_history":"somebody else","full_history":null}`} {
		reply := filepath.Join(t.TempDir(), "reply.json")
		got, err := nodeVerb(t, "respond", "--request", writeJSON(t, `{"subject":`+subject+`,"coverage":{"min_freshness":1}}`), "--requester", "peer-1", "--output", reply)
		require.NoError(t, err)
		assert.NotEqual(t, "artifact", got["outcome"], "%s: %v", subject, got)
		assert.Contains(t, got["reason"], "request_malformed", "%s: %v", subject, got)
	}
}
