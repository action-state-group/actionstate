package deal

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// v1Side is one side of a deal in a test: its profile's config and the offer
// it holds.
type v1Side struct {
	party dealParty
}

func newV1Side(t *testing.T) v1Side {
	t.Helper()
	dealFixture(t)
	dealRun(t, "set-version", "x-deal-v1", "--migrate")
	return v1Side{party: thisDealParty(t)}
}

func (v v1Side) act(t *testing.T) { party(t, v.party.config) }

// sealAdmit seals an admission decision in the profile's journal and returns
// its record digest, as an agreement cites it.
func sealAdmit(t *testing.T, outcome string) string {
	t.Helper()
	// A fresh nonce for every admit: the agreement cites it by digest, and
	// without one the other side could test guesses at the outcome (u528).
	nonce, err := xdealv1.NewNonce()
	require.NoError(t, err)
	return sealAdmitBody(t, xdealv1.AdmitBody{Outcome: outcome, Tier: "standard", Rows: []string{"paid_as_agreed"}, Asks: []xdealv1.Ref{},
		PackDigest: strings.Repeat("a", 64), CardDigest: xdealv1.Some(strings.Repeat("b", 64)), Answers: []xdealv1.Ref{}, Nonce: nonce})
}

// sealAdmitBody seals an admit record with the given body in the profile's
// journal, after the profile's own check, and returns its record digest.
func sealAdmitBody(t *testing.T, body xdealv1.AdmitBody) string {
	t.Helper()
	rec := xdealv1.Record{
		Block: xdealv1.Block{Profile: xdealv1.Profile, Canonicalization: xdealv1.Canonicalization, RecordType: xdealv1.TypeAdmit, At: v1Now()},
		Body:  body,
	}
	payload, digest, err := xdealv1.Encode(rec)
	require.NoError(t, err)
	require.NoError(t, xdealv1.Check(payload))
	withSession(t, func(s *dealSession) {
		_, _, err := s.shelf.SealSent(t.Context(), evidencebook.Entry{RecordType: "deal_step", EpistemicType: evidencebook.ProducerClaim, Payloads: [][]byte{payload}}, "admit/sent")
		require.NoError(t, err)
	})
	return digest
}

func readPush(t *testing.T, path string) v1Push {
	t.Helper()
	var p v1Push
	require.NoError(t, json.Unmarshal(mustRead(t, path), &p))
	return p
}

// handshakeV1 runs the offer, the acceptor's agreement with its stamp proof
// and the offerer's agreement, between two profiles.
type handshakeV1 struct {
	buyer, seller         v1Side
	dealID, offer         string
	offerFile             string
	sellerAgree, buyerAgr string
}

// offerTo is v1OfferInput addressed to a key: the push rule lets only the key
// an offer was sent to push the answer (evidencebook design §3.3, §8.3).
func offerTo(key string) string {
	return strings.Replace(v1OfferInput, `"to": null`, `"to": "`+key+`"`, 1)
}

func newHandshakeV1(t *testing.T) *handshakeV1 {
	t.Helper()
	return newHandshakeV1With(t, offerTo)
}

// newHandshakeV1With is newHandshakeV1 with the offer input made from the
// acceptor's key by offer.
func newHandshakeV1With(t *testing.T, offer func(key string) string, beforeAgree ...func()) *handshakeV1 {
	t.Helper()
	h := &handshakeV1{}
	h.seller = newV1Side(t)
	h.buyer = newV1Side(t)
	h.offerFile = filepath.Join(t.TempDir(), "offer.json")
	res := dealRun(t, "offer", "--input", writeJSON(t, offer(h.seller.party.signer)), "--out", h.offerFile)
	h.dealID, h.offer = res["deal_id"].(string), res["offer"].(string)

	h.seller.act(t)
	got := dealRun(t, "receive", h.offerFile)
	require.Equal(t, "kept, and counted", got["record"], "%v", got)
	h.sellerAgree = filepath.Join(t.TempDir(), "agreement.json")
	admit := sealAdmit(t, "GO")
	for _, set := range beforeAgree {
		set()
	}
	agreed := dealRun(t, "agree", h.offer, "--admit", admit, "--out", h.sellerAgree)
	require.Equal(t, true, agreed["stamp_proof"], "the acceptor's file carries its stamp proof: %v", agreed)
	return h
}

func TestTheAcceptorAgreesAndTheOffererReceivesItsProof(t *testing.T) {
	h := newHandshakeV1(t)
	push := readPush(t, h.sellerAgree)
	read, err := xdealv1.VerifyBook(push.Record)
	require.NoError(t, err)
	assert.Equal(t, uint64(1), read.Seq)
	assert.True(t, strings.HasPrefix(read.LogID, "deal/"))
	assert.NotContains(t, read.LogID, strings.TrimPrefix(h.dealID, "deal-"), "the book's log id is random, never the deal id")
	ag, ok := agreeOf(read.Record)
	require.True(t, ok)
	assert.Equal(t, xdealv1.KindAgreement, ag.Kind)
	assert.Equal(t, xdealv1.SideAcceptor, ag.Side)
	assert.Equal(t, xdealv1.RoleSeller, ag.Role, "the opposite of the offer's buyer")
	assert.Equal(t, h.offer, ag.Offer.Digest)
	require.NotNil(t, push.StampProof)

	h.buyer.act(t)
	got := dealRun(t, "receive", h.sellerAgree)
	assert.Equal(t, "kept, and counted", got["record"], "%v", got)
	assert.Equal(t, "kept", got["stamp_proof"], "%v", got)
	again := dealRun(t, "receive", h.sellerAgree)
	assert.Equal(t, "already kept", again["record"])
	assert.Equal(t, "already kept", again["stamp_proof"])

	// The offerer agrees, naming the acceptor's agreement in `seen`.
	buyerAgree := filepath.Join(t.TempDir(), "buyer-agreement.json")
	admit := sealAdmit(t, "GO")
	out := dealRun(t, "agree", h.offer, "--admit", admit, "--out", buyerAgree)
	assert.Equal(t, true, out["stamp_proof"], "the offerer stamps right after its agreement too (§13 item 7)")
	own, err := xdealv1.VerifyBook(readPush(t, buyerAgree).Record)
	require.NoError(t, err)
	ownAg, _ := agreeOf(own.Record)
	assert.Equal(t, xdealv1.SideOfferer, ownAg.Side)
	assert.Equal(t, xdealv1.RoleBuyer, ownAg.Role)
	require.NotNil(t, own.Record.Block.Seen.V)
	assert.Equal(t, read.RecordID, *own.Record.Block.Seen.V, "the offerer's agreement names the acceptor's")
	assert.NotEqual(t, read.LogID, own.LogID, "the two sides' book log ids differ")

	// Run again: the same agreement is written again, never sealed twice.
	again2 := filepath.Join(t.TempDir(), "buyer-agreement-again.json")
	dealRun(t, "agree", h.offer, "--admit", admit, "--out", again2)
	second, err := xdealv1.VerifyBook(readPush(t, again2).Record)
	require.NoError(t, err)
	assert.Equal(t, own.RecordID, second.RecordID)

	// The acceptor receives it.
	h.seller.act(t)
	got = dealRun(t, "receive", buyerAgree)
	assert.Equal(t, "kept, and counted", got["record"], "%v", got)
}

func TestAnAgreementRefusesWhatItCannotCite(t *testing.T) {
	h := newV1Side(t)
	_ = h
	buyerOffer := filepath.Join(t.TempDir(), "o.json")
	// An offer naming a key: one to no key (to null) is agreed alone (#762).
	res := dealRun(t, "offer", "--input", writeJSON(t, offerTo(strings.Repeat("e", 64))), "--out", buyerOffer)
	digest := res["offer"].(string)

	assert.Contains(t, v1Err(t, "agree", digest, "--out", filepath.Join(t.TempDir(), "a.json")), "has no admission decision: run `capsulectl deal admission evaluate --admit FILE` and seal its output with `deal admit")
	assert.Contains(t, v1Err(t, "agree", strings.Repeat("0", 64), "--admit", strings.Repeat("c", 64)), "holds no offer")
	assert.Contains(t, v1Err(t, "agree", digest, "--admit", strings.Repeat("c", 64)), "not a record in your journal")
	// The offerer agrees only once it holds the acceptor's agreement.
	admit := sealAdmit(t, "GO")
	assert.Contains(t, v1Err(t, "agree", digest, "--admit", admit), "has not been received")
	// An agreement cites a GO, or a LIMIT whose tier holds the deal; never an
	// ASK, whose questions are open, or a NO (evidencebook-deal#240).
	for _, outcome := range []string{"ASK", "NO"} {
		assert.Contains(t, v1Err(t, "agree", digest, "--admit", sealAdmit(t, outcome)), "is an admission decision of "+outcome, outcome)
	}
	assert.Contains(t, v1Err(t, "agree", digest, "--admit", sealAdmit(t, "LIMIT")), "has not been received")
}

// engineAdmit is the admit body capsule-engine's admission evaluate emits for
// conformance-vectors/admission/v0/admit.json case
// t0-attestation-unknown-is-missing (capsule-engine go/v0.5.0, #311): a LIMIT
// at the tier that holds the deal, whose rows carry the admission pack's
// hyphenated ids.
const engineAdmit = `{"answers":[{"digest":"b752ebd2ceed2379f1342389d96e32d3d6acd6a72018998dc9c8ab0501d3c0e7","digest_alg":"SHA-256","type":"deal-record"}],"asks":[{"digest":"94fd5e8499aba5d80c4607b540405c154c698dadd6f380c0eadb5eef03e1a46e","digest_alg":"SHA-256","type":"deal-record"}],"card_digest":"cbc5d785b2bb67b0729471a00a9d1de4e3c4dc207e12bd0c25b78153d580a11e","nonce":"76683c64e0e225c7d1b0238eb54b0bf3efae9be6bc4f0c0a9018cc5d60831512","outcome":"LIMIT","pack_digest":"9eee5bce2771ed8f0523b628c4536bdfbfff80ddd8ef37f041cb55ed7d28ab66","rows":["attestation","deny-list","adverse","halves"],"tier":"T0"}`

// An admit body the engine emits passes the x-deal-v1 check when sealed, and
// an agreement may cite it (capsule-engine#303).
func TestAnAgreementCitesAnEngineAdmit(t *testing.T) {
	newV1Side(t)
	buyerOffer := filepath.Join(t.TempDir(), "o.json")
	digest := dealRun(t, "offer", "--input", writeJSON(t, offerTo(strings.Repeat("e", 64))), "--out", buyerOffer)["offer"].(string)
	dec := json.NewDecoder(strings.NewReader(engineAdmit))
	dec.DisallowUnknownFields()
	var body xdealv1.AdmitBody
	require.NoError(t, dec.Decode(&body))
	admit := sealAdmitBody(t, body)
	// It passes the admit check and stops only at the offerer's wait for the
	// acceptor's agreement.
	assert.Contains(t, v1Err(t, "agree", digest, "--admit", admit), "has not been received")
}

func TestReceiveRefusesWhatItCannotRead(t *testing.T) {
	newV1Side(t)
	bad := filepath.Join(t.TempDir(), "bad.json")
	require.NoError(t, os.WriteFile(bad, []byte(`{"hello":"world"}`), 0o600))
	assert.Contains(t, v1Err(t, "receive", bad), "no record this profile reads")
	assert.Contains(t, v1Err(t, "receive", writeJSON(t, `[1]`)), "not a JSON object")
}

func TestAV0ProfileThatReceivesAV1OfferAnswersInV1(t *testing.T) {
	// A profile reads both versions whatever its setting: its setting only
	// governs the offers it writes (design §3).
	seller := newV1Side(t) // a v0 profile, store migrated by the user's choice only
	legacyV0(t)
	buyer := newV1Side(t)
	buyer.act(t)
	offerFile := filepath.Join(t.TempDir(), "offer.json")
	res := dealRun(t, "offer", "--input", writeJSON(t, offerTo(seller.party.signer)), "--out", offerFile)

	seller.act(t)
	got := dealRun(t, "receive", offerFile)
	assert.Equal(t, "kept, and counted", got["record"])
	admit := sealAdmit(t, "GO")
	out := dealRun(t, "agree", res["offer"].(string), "--admit", admit, "--out", filepath.Join(t.TempDir(), "a.json"))
	assert.Equal(t, "acceptor", out["side"])
}

func performAct(dealID string) xdealv1.Record {
	return xdealv1.Record{
		Block: xdealv1.Block{Profile: xdealv1.Profile, Canonicalization: xdealv1.Canonicalization, DealID: dealID, RecordType: xdealv1.TypePerform, At: v1Now()},
		Body:  xdealv1.PerformBody{Act: "deliver", Observed: "self", Statements: []xdealv1.StatementItem{}},
	}
}

// A first perform is refused until the other side's stamp proof covers its
// agreement (u610); a proof alone, sent later, opens it (the same file the
// acceptor wrote, with no record); a commitment naming another shelf log
// closes it; a statement is never gated.
func TestTheFirstActWaitsForTheOtherSidesStampProof(t *testing.T) {
	h := newHandshakeV1(t)
	push := readPush(t, h.sellerAgree)
	recordOnly := filepath.Join(t.TempDir(), "record-only.json")
	data, err := json.Marshal(v1Push{Record: push.Record})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(recordOnly, data, 0o600))
	proofOnly := filepath.Join(t.TempDir(), "proof-only.json")
	data, err = json.Marshal(v1Push{StampProof: push.StampProof})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(proofOnly, data, 0o600))

	h.buyer.act(t)
	got := dealRun(t, "receive", recordOnly)
	assert.Equal(t, "kept, and counted", got["record"])
	assert.Nil(t, got["stamp_proof"])
	buyerAgree := filepath.Join(t.TempDir(), "b.json")
	dealRun(t, "agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", buyerAgree)

	gate := func(shelfLog string) xdealv1.ActGate {
		var g xdealv1.ActGate
		ctx := context.WithValue(t.Context(), v1ReceiveKey{}, true)
		s, err := openDealSession(ctx, dealProfile(t))
		require.NoError(t, err)
		defer func() { require.NoError(t, s.close()) }()
		g, err = s.gateFirstAct(ctx, h.dealID, performAct(h.dealID), shelfLog)
		require.NoError(t, err)
		return g
	}
	g := gate("")
	assert.True(t, g.Gated)
	assert.False(t, g.Allowed, "no stamp proof yet")
	assert.Equal(t, xdealv1.GateNoProof, g.Reason)

	got = dealRun(t, "receive", proofOnly)
	assert.Equal(t, "kept", got["stamp_proof"])
	assert.Nil(t, got["record"])
	g = gate("")
	assert.True(t, g.Allowed, "the proof covers the acceptor's agreement: %+v", g)

	assert.False(t, gate("deal-cadence/ffffffffffffffff").Allowed, "a commitment naming another shelf log closes it")
	sellerAgreement, err := xdealv1.VerifyBook(push.Record)
	require.NoError(t, err)
	named, _ := agreeOf(sellerAgreement.Record)
	assert.True(t, gate(named.ShelfLogID).Allowed, "a commitment naming the agreement's own shelf log keeps it open")

	// The acceptor's own first act is gated on the offerer's proof too: the
	// offerer's agreement alone leaves it refused, and the stamp proof the
	// offerer's agreement file carries opens it (xdealv1-write-path §13 item 7).
	offererPush := readPush(t, buyerAgree)
	require.NotNil(t, offererPush.StampProof, "the offerer stamps right after its agreement")
	offererRecord := filepath.Join(t.TempDir(), "offerer-record.json")
	data, err = json.Marshal(v1Push{Record: offererPush.Record})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(offererRecord, data, 0o600))
	h.seller.act(t)
	dealRun(t, "receive", offererRecord)
	sellerGate := func() xdealv1.ActGate {
		ctx := context.WithValue(t.Context(), v1ReceiveKey{}, true)
		s, err := openDealSession(ctx, dealProfile(t))
		require.NoError(t, err)
		defer func() { require.NoError(t, s.close()) }()
		g, err := s.gateFirstAct(ctx, h.dealID, performAct(h.dealID), "")
		require.NoError(t, err)
		return g
	}
	g = sellerGate()
	assert.False(t, g.Allowed)
	assert.Equal(t, xdealv1.GateNoProof, g.Reason)
	got = dealRun(t, "receive", buyerAgree)
	assert.Equal(t, "kept", got["stamp_proof"], "%v", got)
	assert.True(t, sellerGate().Allowed, "the offerer's proof covers its agreement")
}

// The writer chains every later record of the deal book: seq, prev (the record
// digest before it), agreement_ref (the book's agreement), `seen` (the last
// record held from the other side) and one cites link; the pair verifies on
// its own and the other side counts it. A verb that seals a statement, a
// perform, a settle or a dispute adds none of this itself.
func TestTheBookWriterChainsALaterRecord(t *testing.T) {
	h := newHandshakeV1(t)
	h.buyer.act(t)
	dealRun(t, "receive", h.sellerAgree)
	buyerAgree := filepath.Join(t.TempDir(), "b.json")
	dealRun(t, "agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", buyerAgree)

	var sealed bookSealed
	var agreementDigest string
	ctx := context.WithValue(t.Context(), v1ReceiveKey{}, true)
	s, err := openDealSession(ctx, dealProfile(t))
	require.NoError(t, err)
	d, err := s.v1DealOf(ctx, h.dealID)
	require.NoError(t, err)
	agreementDigest = d.OwnAgreementDigest
	sealed, err = s.sealBookV1(ctx, h.dealID, bookRecordIn{Body: xdealv1.StatementBody{Statements: []xdealv1.StatementItem{{Row: "paid_as_agreed", Value: "met"}}}})
	require.NoError(t, err)
	require.NoError(t, s.close())

	assert.Equal(t, uint64(2), sealed.Seq)
	read, err := xdealv1.VerifyBook(sealed.Pair)
	require.NoError(t, err)
	assert.Equal(t, uint64(2), read.Seq)
	b := read.Record.Block
	require.NotNil(t, b.Prev)
	assert.Equal(t, agreementDigest, b.Prev.Digest, "prev is the record digest of seq-1")
	require.NotNil(t, b.AgreementRef)
	assert.Equal(t, agreementDigest, b.AgreementRef.Digest)
	require.NotNil(t, b.Seen.V, "seen names the acceptor's agreement the offerer holds")
	assert.NotEmpty(t, read.Prev, "the record cites the one before it")

	// The sealed record reads back from the book, in order, for the gate.
	withSession(t, func(s *dealSession) {
		d, err := s.v1DealOf(t.Context(), h.dealID)
		require.NoError(t, err)
		book, err := s.ownBookV1(t.Context(), d)
		require.NoError(t, err)
		require.Len(t, book, 2)
		assert.Equal(t, xdealv1.TypeAgree, book[0].Block.RecordType)
		assert.Equal(t, xdealv1.TypeStatement, book[1].Block.RecordType)
	})

	// No second record opens the book: only an agreement does, and a record
	// before an agreement is refused without making a book.
	withSession(t, func(s *dealSession) {
		_, err := s.sealBookV1(t.Context(), h.dealID, bookRecordIn{Body: xdealv1.AgreeBody{Kind: xdealv1.KindAgreement}})
		require.Error(t, err, "an agreement that fails the checks is not sealed")
	})
}

func TestAStatementBeforeAnAgreementOpensNoBook(t *testing.T) {
	v := newV1Side(t)
	_ = v
	res := dealRun(t, "offer", "--input", writeJSON(t, v1OfferInput), "--out", filepath.Join(t.TempDir(), "o.json"))
	withSession(t, func(s *dealSession) {
		_, err := s.sealBookV1(t.Context(), res["deal_id"].(string), bookRecordIn{Body: xdealv1.StatementBody{Statements: []xdealv1.StatementItem{{Row: "paid_as_agreed", Value: "met"}}}})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "opens at your agreement")
		d, err := s.v1DealOf(t.Context(), res["deal_id"].(string))
		require.NoError(t, err)
		assert.Empty(t, d.OwnLogID, "no log id was made")
	})
}

// An agreement appended by a run that stopped before recording it is found
// again, never sealed twice, and its file is written.
func TestAnAgreementAStoppedRunAppendedIsFoundAgain(t *testing.T) {
	h := newHandshakeV1(t)
	first := readPush(t, h.sellerAgree)
	// Forget what the run recorded after appending.
	_, err := openWritableDB(t).Exec(`UPDATE deal_v1 SET own_agreement_id='', own_agreement_digest='' WHERE deal_id=?`, h.dealID)
	require.NoError(t, err)
	again := filepath.Join(t.TempDir(), "again.json")
	dealRun(t, "agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", again)
	a, err := xdealv1.VerifyBook(first.Record)
	require.NoError(t, err)
	b, err := xdealv1.VerifyBook(readPush(t, again).Record)
	require.NoError(t, err)
	assert.Equal(t, a.RecordID, b.RecordID, "the same record, not a second agreement")
	assert.Equal(t, a.LogID, b.LogID, "the same book")
}

// A bare deal-book pair is received as it is (the form `sealBookV1` returns),
// and the offerer's agreement names the acceptor's agreement in `seen` even
// when a later record of the acceptor was received before it agreed.
func TestTheOfferersAgreementNamesTheAcceptorsAgreementNotALaterRecord(t *testing.T) {
	h := newHandshakeV1(t)
	// The acceptor seals a statement after its agreement and sends it bare.
	h.seller.act(t)
	var later bookSealed
	withSession(t, func(s *dealSession) {
		var err error
		later, err = s.sealBookV1(t.Context(), h.dealID, bookRecordIn{Body: xdealv1.StatementBody{Statements: []xdealv1.StatementItem{{Row: "paid_as_agreed", Value: "met"}}}})
		require.NoError(t, err)
	})
	laterFile := filepath.Join(t.TempDir(), "later.json")
	require.NoError(t, os.WriteFile(laterFile, later.Pair, 0o600))

	h.buyer.act(t)
	dealRun(t, "receive", h.sellerAgree)
	got := dealRun(t, "receive", laterFile)
	assert.Equal(t, "kept, and counted", got["record"], "a bare book pair is received: %v", got)

	out := filepath.Join(t.TempDir(), "b.json")
	dealRun(t, "agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", out)
	own, err := xdealv1.VerifyBook(readPush(t, out).Record)
	require.NoError(t, err)
	acceptor, err := xdealv1.VerifyBook(readPush(t, h.sellerAgree).Record)
	require.NoError(t, err)
	require.NotNil(t, own.Record.Block.Seen.V)
	assert.Equal(t, acceptor.RecordID, *own.Record.Block.Seen.V, "the acceptor's agreement, not the statement after it")
	assert.NotEqual(t, later.RecordID, *own.Record.Block.Seen.V)
}

// --admit and --intent must be records of those types: another journal record,
// such as the holder's own offer, is refused.
func TestAnAgreementCitesAnAdmissionDecisionAndAnIntentOnly(t *testing.T) {
	h := newHandshakeV1(t)
	h.buyer.act(t)
	dealRun(t, "receive", h.sellerAgree)
	admit := sealAdmit(t, "GO")
	// The buyer's own offer is a journal record, not an admission decision.
	msg := v1Err(t, "agree", h.offer, "--admit", h.offer)
	assert.Contains(t, msg, "is a record of type propose in your journal, not an admission decision")
	msg = v1Err(t, "agree", h.offer, "--admit", admit, "--intent", admit)
	assert.Contains(t, msg, "is a record of type admit in your journal, not an intent")
}

// A store outcome with nothing set is a fault the verb says in words and
// exits non-zero on, for a record and for a proof (Sherlock2, buzz 694e4902).
func TestAnOutcomeNoneOfTheDefinedIsAFault(t *testing.T) {
	h := newHandshakeV1(t)
	real := receiveFromStore
	t.Cleanup(func() { receiveFromStore = real })
	receiveFromStore = func(context.Context, *evidencebook.Shelf, []byte, *evidencebook.StampProof) (evidencebook.ReceiveResult, error) {
		return evidencebook.ReceiveResult{Record: &evidencebook.RecordOutcome{}, Proof: &evidencebook.ProofOutcome{}}, nil
	}
	h.buyer.act(t)
	out, err := invoke(t, "", "--profile", "deal", "deal", "receive", h.sellerAgree)
	require.Error(t, err, "a fault exits non-zero")
	assert.Contains(t, out+err.Error(), "not kept: the store returned no outcome, which is a fault; report it")
	assert.Equal(t, 2, strings.Count(out, "not kept: the store returned no outcome, which is a fault; report it"), "for the record and for the proof: %s", out)
}

// A cancellation the offerer sends is received against the offer it names; the
// state follows, and the deal is not agreed to.
func TestACancellationIsReceivedAgainstItsOffer(t *testing.T) {
	seller := newV1Side(t)
	buyer := newV1Side(t)
	offerFile := filepath.Join(t.TempDir(), "offer.json")
	res := dealRun(t, "offer", "--input", writeJSON(t, offerTo(seller.party.signer)), "--out", offerFile)
	cancelFile := filepath.Join(t.TempDir(), "cancel.json")
	dealRun(t, "offer", "cancel", res["offer"].(string), "--out", cancelFile)

	// The offerer holds its own offer: echoed back to it, the offer is refused.
	assert.Contains(t, v1Err(t, "receive", offerFile), "already holds deal")

	seller.act(t)
	dealRun(t, "receive", offerFile)
	again := dealRun(t, "receive", offerFile)
	assert.Equal(t, "already kept", again["record"], "an offer received twice is a duplicate, not a refusal")
	got := dealRun(t, "receive", cancelFile)
	assert.Equal(t, "agree", got["record_type"])
	var state string
	require.NoError(t, v1DB(t).QueryRow(`SELECT state FROM deal_versions WHERE deal_id=?`, res["deal_id"]).Scan(&state))
	assert.Equal(t, "cancelled", state)
	assert.Contains(t, v1Err(t, "agree", res["offer"].(string), "--admit", sealAdmit(t, "GO")), "is cancelled")
	_ = buyer
}

// The acceptor's stamp is taken once: running `deal agree` again writes the
// same stamp proof.
func TestARerunOfTheAcceptorsAgreeTakesNoSecondStamp(t *testing.T) {
	h := newHandshakeV1(t)
	h.seller.act(t)
	again := filepath.Join(t.TempDir(), "again.json")
	dealRun(t, "agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", again)
	first, second := readPush(t, h.sellerAgree), readPush(t, again)
	require.NotNil(t, second.StampProof)
	assert.Equal(t, first.StampProof.ShelfCheckpoint, second.StampProof.ShelfCheckpoint, "the same shelf checkpoint: no second stamp")
}

// A book record for a deal the profile does not hold is not taken.
func TestABookRecordForADealNotHeldIsNotTaken(t *testing.T) {
	h := newHandshakeV1(t)
	_ = h
	newV1Side(t) // a third profile that holds no such deal
	assert.Error(t, errOf(t, "receive", h.sellerAgree))
}

func errOf(t *testing.T, args ...string) error {
	t.Helper()
	_, err := invoke(t, "", append([]string{"--profile", "deal", "deal"}, args...)...)
	return err
}

// An offer written by slice 1 (no deal_v1 row) is rebuilt from the stored
// offer when the acceptor's agreement arrives, and the offerer can agree.
func TestAnOfferWithoutADealRowIsRebuiltWhenTheAgreementArrives(t *testing.T) {
	h := newHandshakeV1(t)
	h.buyer.act(t)
	_, err := openWritableDB(t).Exec(`DELETE FROM deal_v1 WHERE deal_id=?`, h.dealID)
	require.NoError(t, err)
	got := dealRun(t, "receive", h.sellerAgree)
	assert.Equal(t, "kept, and counted", got["record"])
	out := dealRun(t, "agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(t.TempDir(), "b.json"))
	assert.Equal(t, "offerer", out["side"])
}

// An agreement recorded while the deal's state still says `agreeing` (a stop
// between the two updates) is repaired by running `deal agree` again.
func TestADealLeftAgreeingIsRepairedByAgreeingAgain(t *testing.T) {
	h := newHandshakeV1(t)
	h.seller.act(t)
	_, err := openWritableDB(t).Exec(`UPDATE deal_versions SET state='agreeing' WHERE deal_id=?`, h.dealID)
	require.NoError(t, err)
	dealRun(t, "agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(t.TempDir(), "again.json"))
	var state string
	require.NoError(t, v1DB(t).QueryRow(`SELECT state FROM deal_versions WHERE deal_id=?`, h.dealID).Scan(&state))
	assert.Equal(t, "agreed", state)
}

// A journal record that is not an x-deal-v1 record (a v0 record on a migrated
// store) is said so, not described by an empty type.
func TestAnAdmitThatIsNotAV1RecordIsSaidSo(t *testing.T) {
	h := newHandshakeV1(t)
	h.buyer.act(t)
	dealRun(t, "receive", h.sellerAgree)
	var digest string
	withSession(t, func(s *dealSession) {
		payload := []byte(`{"not":"a record"}`)
		_, _, err := s.shelf.SealSent(t.Context(), evidencebook.Entry{RecordType: "deal_step", EpistemicType: evidencebook.ProducerClaim, Payloads: [][]byte{payload}}, "x/sent")
		require.NoError(t, err)
		digest = hexSHA256(payload)
	})
	msg := v1Err(t, "agree", h.offer, "--admit", digest)
	assert.Contains(t, msg, "is not an x-deal-v1 record")
	assert.NotContains(t, msg, "type  in")
}

// Two admission decisions with the same outcome have different digests: each
// carries its own fresh nonce, so a counterparty cannot test a guess at the
// outcome against the digest an agreement cites (u528, evidencebook v0.17.0).
func TestEachAdmitCarriesItsOwnNonce(t *testing.T) {
	newV1Side(t)
	assert.NotEqual(t, sealAdmit(t, "GO"), sealAdmit(t, "GO"))
}

// An ErrBusy that does not come from the append (here, from the caller's own
// validation) is returned as it is: it is not retried, and nothing is
// appended, so a retry can never seal a record twice.
func TestABusyThatIsNotTheAppendIsNotRetried(t *testing.T) {
	h := newHandshakeV1(t)
	h.buyer.act(t)
	dealRun(t, "receive", h.sellerAgree)
	dealRun(t, "agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(t.TempDir(), "b.json"))
	withSession(t, func(s *dealSession) {
		d, err := s.v1DealOf(t.Context(), h.dealID)
		require.NoError(t, err)
		book, err := s.shelf.Open(t.Context(), d.OwnLogID)
		require.NoError(t, err)
		before := book.Size()
		calls := 0
		_, err = s.sealBookV1(t.Context(), h.dealID, bookRecordIn{
			Body: xdealv1.StatementBody{Statements: []xdealv1.StatementItem{{Row: "paid_as_agreed", Value: "met"}}},
			Validate: func(xdealv1.Record) error {
				calls++
				return evidencebook.ErrBusy
			},
		})
		require.ErrorIs(t, err, evidencebook.ErrBusy)
		assert.Equal(t, 1, calls, "not retried")
		assert.Equal(t, before, book.Size(), "nothing appended")
	})
}

// Every deal-book record's header says deal_step, as design §3.1 has it, not
// the record's own type (evidencebook v0.18.0's BookEntry sets that; #530).
func TestADealBookRecordsHeaderSaysDealStep(t *testing.T) {
	h := newHandshakeV1(t)
	h.buyer.act(t)
	dealRun(t, "receive", h.sellerAgree)
	dealRun(t, "agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(t.TempDir(), "b.json"))
	withSession(t, func(s *dealSession) {
		_, err := s.sealBookV1(t.Context(), h.dealID, bookRecordIn{Body: xdealv1.StatementBody{Statements: []xdealv1.StatementItem{{Row: "paid_as_agreed", Value: "met"}}}})
		require.NoError(t, err)
		d, err := s.v1DealOf(t.Context(), h.dealID)
		require.NoError(t, err)
		book, err := s.shelf.Open(t.Context(), d.OwnLogID)
		require.NoError(t, err)
		all, err := book.Query(t.Context(), evidencebook.Filter{FromSeq: 1, ToSeq: book.Size()})
		require.NoError(t, err)
		require.Len(t, all, 2)
		for _, r := range all {
			assert.Equal(t, "deal_step", r.Header.RecordType, "seq %d", r.Seq)
			assert.Equal(t, evidencebook.ProducerClaim, r.Header.EpistemicType)
		}
	})
}

// agreementFromAFreshStore is the seller keeping its keys but not its
// store, taking the same offer again and agreeing again: a second agreement
// for the offer, in a new book with a new log id, signed with the same key.
// It returns the file.
func agreementFromAFreshStore(t *testing.T, h *handshakeV1) string {
	t.Helper()
	h.seller.act(t)
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	dir := filepath.Dir(p.Connection.Database)
	seeds := map[string][]byte{}
	for _, n := range []string{"signing.seed", "checkpoint.seed"} {
		seeds[n] = mustRead(t, filepath.Join(dir, n))
	}
	file := filepath.Join(h.seller.party.config, "capsule", "profiles", "deal.yaml")
	require.NoError(t, os.Remove(file))
	fresh := filepath.Join(t.TempDir(), "deal")
	legacyInit(t)
	_, err = invoke(t, "", "deal", "init", "--profile", "deal", "--dir", fresh, "--no-witness", "--materiality", neutralMateriality)
	require.NoError(t, err)
	for n, b := range seeds {
		require.NoError(t, os.WriteFile(filepath.Join(fresh, n), b, 0o600))
	}
	// The profile names the keys it trusts: put the old ones back.
	np, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	yaml := string(mustRead(t, file))
	yaml = strings.ReplaceAll(yaml, np.TrustedKeys[0], p.TrustedKeys[0])
	yaml = strings.ReplaceAll(yaml, np.Checkpoint.TrustedKeys[0], p.Checkpoint.TrustedKeys[0])
	require.NoError(t, os.WriteFile(file, []byte(yaml), 0o600))
	dealRun(t, "set-version", "x-deal-v1", "--migrate")
	dealRun(t, "receive", h.offerFile)
	again := filepath.Join(t.TempDir(), "agreement-again.json")
	dealRun(t, "agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", again)
	return again
}

// The other side's first agreement stays the one the holder's report reads:
// a second agreement for the offer, whatever its log id, is kept and said to
// be a second agreement, and the report, its copies and the book it counts
// are what they were.
func TestCounterpartyBookIsTheFirstReceived(t *testing.T) {
	h := newHandshakeV1(t)
	h.buyer.act(t)
	dealRun(t, "receive", h.sellerAgree)
	dealRun(t, "agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(t.TempDir(), "buyer-agreement.json"))
	// conflict is the report's second-agreement member, which a second
	// agreement adds and nothing else about the report changes.
	conflict := func() any {
		report := dealRun(t, "report", "--deal", h.dealID)["report"].(map[string]any)
		return report["rests_on"].(map[string]any)["counterparty"].(map[string]any)["conflict"]
	}
	countedBook := func() map[string]any {
		report := dealRun(t, "report", "--deal", h.dealID)["report"].(map[string]any)
		rests := report["rests_on"].(map[string]any)
		cp := map[string]any{}
		for k, v := range rests["counterparty"].(map[string]any) {
			if k != "conflict" {
				cp[k] = v
			}
		}
		rests["counterparty"] = cp
		return map[string]any{"rests_on": rests, "start": report["start"], "rows": report["rows"]}
	}
	before := countedBook()
	assert.Nil(t, conflict(), "no second agreement, no conflict member")
	firstAgreement := dealRun(t, "report", "--deal", h.dealID)["report"].(map[string]any)["rests_on"].(map[string]any)["counterparty"].(map[string]any)["log_id"]
	halfOf := func() any {
		file := filepath.Join(t.TempDir(), "keep.json")
		dealRun(t, "report", "--deal", h.dealID, "--bundle", file)
		return v1BundleOf(t, file)["extensions"].(map[string]any)[xdealv1.CounterpartyHalfExtension]
	}
	halfBefore := halfOf()
	require.NotNil(t, halfBefore, "the copy carries the other side's half")

	again := agreementFromAFreshStore(t, h)
	h.buyer.act(t)
	got := dealRun(t, "receive", again)
	assert.Contains(t, got["record"], "second agreement", "%v", got)
	assert.Contains(t, got["record"], "not counted")
	assert.NotContains(t, got["record"], "send it again", "a resend is not what the holder needs to ask for")
	assert.Contains(t, got["record"], "do not ask them for a resend")
	assert.Equal(t, before, countedBook(), "the deal the holder finished is still in its report")
	cf, ok := conflict().(map[string]any)
	require.True(t, ok, "the report says a second agreement exists")
	// first_received, or named when the two agreements were stamped within one
	// clock tick (the order then falls to log id, and the holder's own seen
	// names the one it counts): either says the one it counts.
	assert.Contains(t, []any{xdealv1.ConflictFirstReceived, xdealv1.ConflictNamed}, cf["basis"])
	assert.Len(t, cf["agreement"], 64, "the counted agreement is named by its record id")
	others := cf["others"].([]any)
	require.Len(t, others, 1)
	assert.NotEqual(t, firstAgreement, others[0].(map[string]any)["log_id"], "the other agreement is the other book")
	assert.NotEqual(t, cf["agreement"], others[0].(map[string]any)["record_id"])
	assert.Equal(t, got["record"], dealRun(t, "receive", again)["record"], "the same file again says the same")
	assert.Equal(t, halfBefore, halfOf(), "the copy's half is still of the first agreement")

	// Every copy of the report with the conflict member verifies from the
	// bundle alone.
	keep := filepath.Join(t.TempDir(), "keep.json")
	dealRun(t, "report", "--deal", h.dealID, "--bundle", keep)
	shared := filepath.Join(t.TempDir(), "counterparty.json")
	dealRun(t, "report", "--deal", h.dealID, "--share", "counterparty", "--to", "the other side", "--bundle", shared)
	for _, f := range []string{keep, shared} {
		res, err := verifyBundleOutput(t, f)
		require.NoError(t, err, "%v", res)
		assert.Equal(t, "VALID", res["verdict"])
	}
}

// copyDir copies the files of a store directory, to roll the store back.
func copyDir(t *testing.T, from, to string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(to, 0o700))
	ents, err := os.ReadDir(from)
	require.NoError(t, err)
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		require.NoError(t, os.WriteFile(filepath.Join(to, e.Name()), mustRead(t, filepath.Join(from, e.Name())), 0o600))
	}
}

// Two different records for one place of the other side's book is said to be
// that, not a record that waits for an earlier one: the holder is not told to
// ask for a resend, and the report shows the fork as it did.
func TestCounterpartyBookForkIsSaid(t *testing.T) {
	h := agreedBoth(t, offerTo)
	h.seller.act(t)
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	dir := filepath.Dir(p.Connection.Database)
	saved := filepath.Join(t.TempDir(), "saved")
	copyDir(t, dir, saved)
	first := filepath.Join(t.TempDir(), "first.json")
	dealRun(t, "statement", "--deal", h.dealID, "--statement", "paid_as_agreed=met", "--out", first)
	third := filepath.Join(t.TempDir(), "third.json")
	dealRun(t, "statement", "--deal", h.dealID, "--statement", "paid_as_agreed=cannot_tell", "--out", third)
	copyDir(t, saved, dir) // the store as it was before that statement
	second := filepath.Join(t.TempDir(), "second.json")
	dealRun(t, "statement", "--deal", h.dealID, "--statement", "paid_as_agreed=not_met", "--out", second)

	h.buyer.act(t)
	assert.Equal(t, "kept, and counted", dealRun(t, "receive", first)["record"])
	got := dealRun(t, "receive", second)
	assert.Contains(t, got["record"], "two different records for this place", "%v", got)
	assert.NotContains(t, got["record"], "send it again")
	fork := dealRun(t, "report", "--deal", h.dealID)["report"].(map[string]any)["rests_on"].(map[string]any)["counterparty"].(map[string]any)["fork_at"]
	assert.EqualValues(t, 2, fork)
	// A record after the place in conflict names that place, not its own.
	late := dealRun(t, "receive", third)
	assert.Contains(t, late["record"], "for place 2", "%v", late)
	assert.NotContains(t, late["record"], "send it again")
}

// A store that holds both agreements answers the adjudicator in full, from
// the first one, with the copy of the other side's book it counts.
func TestAFullAnswerFromAStoreHoldingTwoAgreements(t *testing.T) {
	h, adj := adjudicatedDeal(t)
	first, err := xdealv1.VerifyBook(readPush(t, h.sellerAgree).Record)
	require.NoError(t, err)
	again := agreementFromAFreshStore(t, h)
	h.buyer.act(t)
	require.Contains(t, dealRun(t, "receive", again)["record"], "second agreement")
	answer := filepath.Join(t.TempDir(), "answer.json")
	out := dealRun(t, "respond", "--request", adjudicatorRequest(t, h.dealID), "--requester", adj.party.signer, "--output", answer)
	assert.Equal(t, evidencebook.OutcomeArtifact, out["outcome"], "%v", out)
	var a v1Answer
	require.NoError(t, json.Unmarshal(mustRead(t, answer), &a))
	cc, err := caseCopyOfBundle(a.Bundle)
	require.NoError(t, err)
	_, full, err := xdealv1.VerifyFullCopy(cc.Report, cc.Extension)
	require.NoError(t, err)
	assert.NotEmpty(t, full.Received, "the copy of the other side's book the holder counts")
	assert.Equal(t, first.LogID, full.LogID, "the book of the first agreement")
	for _, r := range full.Received {
		assert.Equal(t, first.LogID, r.LogID)
	}
	// The second agreement's book travels beside it, never mixed in: a
	// referee reads the case from the book the holder counts.
	require.Len(t, full.Others, 1, "the other agreement's book")
	assert.NotEqual(t, first.LogID, full.Others[0].LogID)
	assert.NotEmpty(t, full.Others[0].Received)
	for _, r := range full.Others[0].Received {
		assert.Equal(t, full.Others[0].LogID, r.LogID)
	}
}

// With no second agreement the answer carries no other books: the copy is
// what it was.
func TestAFullAnswerCarriesNoOtherBooksWithoutASecondAgreement(t *testing.T) {
	h, adj := adjudicatedDeal(t)
	answer := filepath.Join(t.TempDir(), "answer.json")
	out := dealRun(t, "respond", "--request", adjudicatorRequest(t, h.dealID), "--requester", adj.party.signer, "--output", answer)
	require.Equal(t, evidencebook.OutcomeArtifact, out["outcome"], "%v", out)
	var a v1Answer
	require.NoError(t, json.Unmarshal(mustRead(t, answer), &a))
	assert.NotContains(t, string(mustRead(t, answer)), "received_other")
	cc, err := caseCopyOfBundle(a.Bundle)
	require.NoError(t, err)
	_, full, err := xdealv1.VerifyFullCopy(cc.Report, cc.Extension)
	require.NoError(t, err)
	assert.Empty(t, full.Others)
}
