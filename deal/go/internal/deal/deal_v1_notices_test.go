package deal

import (
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// signRefusal is the adjudicator's signature over a notice.
func signRefusal(t *testing.T, key ed25519.PrivateKey, n refusalSigned) []byte {
	t.Helper()
	signed, err := JCSOf(n)
	require.NoError(t, err)
	raw, err := json.Marshal(refusalNotice{refusalSigned: n, Signature: hex.EncodeToString(ed25519.Sign(key, append([]byte(refusalDomain), signed...)))})
	require.NoError(t, err)
	return raw
}

func sideKey(t *testing.T) ed25519.PrivateKey {
	t.Helper()
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	key, err := cli.PrivateKey(p.Signing)
	require.NoError(t, err)
	return key
}

func notices(t *testing.T, dealID string) (out struct{ Challenges, Refusals []json.RawMessage }) {
	t.Helper()
	withSession(t, func(s *dealSession) {
		require.NoError(t, s.ensureV1Tables(t.Context()))
		d, err := s.v1DealOf(t.Context(), dealID)
		require.NoError(t, err)
		raw, err := s.v1Notices(t.Context(), d)
		require.NoError(t, err)
		if raw != nil {
			require.NoError(t, json.Unmarshal(raw, &out))
		}
	})
	return out
}

func noticeFile(t *testing.T, raw []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "refusal.json")
	require.NoError(t, os.WriteFile(path, raw, 0o600))
	return path
}

// A party takes the adjudicator's signed refusal of a dispute: it is checked
// against the deal and kept beside it, and nothing else is taken.
func TestAReceivedRefusal(t *testing.T) {
	h, adj := adjudicatedDeal(t)
	h.buyer.act(t)
	dispute := filepath.Join(t.TempDir(), "dispute.json")
	printed := dealRun(t, "dispute", "--deal", h.dealID, "--row", "paid_as_agreed", "--out", dispute)["dispute"].(string)
	// The digest deal dispute prints is the record digest of the file, which
	// is what the referee files the dispute and its refusal under.
	read, err := xdealv1.VerifyBook(readPush(t, dispute).Record)
	require.NoError(t, err)
	require.Equal(t, printed, read.Digest)

	var offer string
	withSession(t, func(s *dealSession) {
		d, err := s.v1DealOf(t.Context(), h.dealID)
		require.NoError(t, err)
		offer = d.OfferDigest
	})
	adj.act(t)
	key := sideKey(t)
	good := refusalSigned{
		Ruling: refusalRuling, Adjudicator: adj.party.signer, CaseLog: xdealv1.CaseLogID(offer, adj.party.signer), Dispute: printed,
		Row: "paid_as_agreed", Keys: refusalKeys{Buyer: h.buyer.party.signer, Seller: h.seller.party.signer}, Reason: "not_a_case",
		RefusedAt: "2026-10-01T10:00:00Z", Note: refusalNotes["not_a_case"],
	}

	h.buyer.act(t)
	with := func(change func(*refusalSigned)) string {
		n := good
		change(&n)
		return noticeFile(t, signRefusal(t, key, n))
	}
	for name, c := range map[string]struct{ file, want string }{
		"changed after signing":   {noticeFile(t, []byte(strings.Replace(string(signRefusal(t, key, good)), `"row":"paid_as_agreed"`, `"row":"delivery"`, 1))), "signature does not verify"},
		"a member added":          {noticeFile(t, []byte(strings.Replace(string(signRefusal(t, key, good)), `"note"`, `"why":"x","note"`, 1))), "not a refusal notice"},
		"an unknown reason":       {with(func(n *refusalSigned) { n.Reason = "because" }), "reason codes"},
		"another note":            {with(func(n *refusalSigned) { n.Note = "you lose" }), "reason codes"},
		"the other reason's note": {with(func(n *refusalSigned) { n.Note = refusalNotes["rules_unavailable"] }), "reason codes"},
		"no such case":            {with(func(n *refusalSigned) { n.CaseLog = "case/00000000000000000000000000000000" }), "no deal of yours"},
		"other parties":           {with(func(n *refusalSigned) { n.Keys.Seller = strings.Repeat("1", 64) }), "other parties"},
		"the sides swapped":       {with(func(n *refusalSigned) { n.Keys.Buyer, n.Keys.Seller = n.Keys.Seller, n.Keys.Buyer }), "other parties"},
		"another row":             {with(func(n *refusalSigned) { n.Row = "delivery" }), "is on row paid_as_agreed"},
		"no dispute digest":       {with(func(n *refusalSigned) { n.Dispute = "dispute" }), "no dispute digest"},
		"a part of a second":      {with(func(n *refusalSigned) { n.RefusedAt = "2026-10-01T10:00:00.5Z" }), "UTC time to the second"},
		"a member twice":          {noticeFile(t, []byte(strings.Replace(string(signRefusal(t, key, good)), `"row":`, `"row":"x","row":`, 1))), "given twice"},
		"a name re-cased":         {noticeFile(t, []byte(strings.Replace(string(signRefusal(t, key, good)), `"row":`, `"Row":`, 1))), "under its own name"},
		"a party twice":           {noticeFile(t, []byte(strings.Replace(string(signRefusal(t, key, good)), `"buyer":`, `"buyer":"x","buyer":`, 1))), "given twice"},
	} {
		assert.Contains(t, v1Err(t, "receive", c.file), c.want, name)
	}
	file := noticeFile(t, signRefusal(t, key, good))
	assert.Contains(t, v1Err(t, "receive", file, "--out", filepath.Join(t.TempDir(), "x.json")), "--out does not go with a refusal")
	assert.Empty(t, notices(t, h.dealID).Refusals, "nothing refused was kept")

	got := dealRun(t, "receive", file)
	assert.Equal(t, "refusal", got["record_type"])
	assert.Equal(t, h.dealID, got["deal_id"])
	assert.Equal(t, true, got["dispute_held"])
	dealRun(t, "receive", file)
	assert.Contains(t, v1Err(t, "receive", with(func(n *refusalSigned) {
		n.Reason, n.Note = "rules_unavailable", refusalNotes["rules_unavailable"]
	})), "the first stands")
	require.Len(t, notices(t, h.dealID).Refusals, 1)
	assert.JSONEq(t, string(mustRead(t, file)), string(notices(t, h.dealID).Refusals[0]))

	// The other side takes it before it has the dispute. A notice it cannot
	// check yet, naming another row, is kept until the dispute shows it wrong:
	// then it is no notice, and the right one takes its place.
	h.seller.act(t)
	wrong := with(func(n *refusalSigned) { n.Row = "delivery" })
	assert.Equal(t, false, dealRun(t, "receive", wrong)["dispute_held"])
	assert.Len(t, notices(t, h.dealID).Refusals, 1)
	dealRun(t, "receive", dispute)
	assert.Empty(t, notices(t, h.dealID).Refusals)
	assert.Equal(t, true, dealRun(t, "receive", file)["dispute_held"])
	require.Len(t, notices(t, h.dealID).Refusals, 1)
	assert.JSONEq(t, string(mustRead(t, file)), string(notices(t, h.dealID).Refusals[0]))
	onTheOwnPageAlone(t, h.dealID, 0, 1)

	// What a copy for someone else carries: the refusal as received.
	withSession(t, func(s *dealSession) {
		d, err := s.v1DealOf(t.Context(), h.dealID)
		require.NoError(t, err)
		raw, err := s.v1RefusalNotices(t.Context(), d)
		require.NoError(t, err)
		assert.JSONEq(t, `{"refusals":[`+string(mustRead(t, file))+`]}`, string(raw))

		book, err := s.ownBookV1(t.Context(), d)
		require.NoError(t, err)
		refused, err := s.refusedDisputes(t.Context(), d, book)
		require.NoError(t, err)
		require.Len(t, refused, 1, "the other side's dispute, matched by its record")
		assert.Equal(t, "paid_as_agreed", refused[0].row)
		assert.Equal(t, xdealv1.RoleBuyer, refused[0].claimant)
		assert.Len(t, refused[0].notice, 64)
	})

	// The list: the row's refusal beside its status, which stays the records'.
	var rows []any
	out, err := invoke(t, "", "deal", "list", "--profile", "deal", "--json")
	require.NoError(t, err, out)
	var listed []map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &listed))
	for _, m := range listed {
		if m["deal_id"] == h.dealID {
			assert.Equal(t, "open", m["state"])
			rows, _ = m["open_rows"].([]any)
		}
	}
	var marked []string
	for _, r := range rows {
		if m := r.(map[string]any); m["adjudicator_refusals"] != nil {
			marked = append(marked, m["id"].(string))
		}
	}
	assert.Equal(t, []string{"paid_as_agreed"}, marked)
}

// onTheOwnPageAlone checks that the holder's own page carries the notices and
// that no bundle written to a file does: not the holder's, nor a copy for the
// other side, the adjudicator or an auditor.
func onTheOwnPageAlone(t *testing.T, dealID string, challenges, refusals int) {
	t.Helper()
	dealRun(t, "tick", "--now")
	page := embeddedBundle(t, reportFile(t, dealID, "--html"))
	got, ok := page["extensions"].(map[string]interface{})[v1NoticesExtension].(map[string]interface{})
	require.True(t, ok, "the page carries the notices")
	gotChallenges, _ := got["challenges"].([]interface{})
	gotRefusals, _ := got["refusals"].([]interface{})
	assert.Len(t, gotChallenges, challenges)
	assert.Len(t, gotRefusals, refusals)
	for name, extra := range map[string][]string{
		"own bundle":   nil,
		"counterparty": {"--share", "counterparty", "--to", "the other side"},
		"adjudicator":  {"--share", "adjudicator", "--to", "the adjudicator"},
		"audit":        {"--share", "audit", "--to", "the auditor"},
	} {
		assert.NotContains(t, reportFile(t, dealID, "--bundle", extra...), v1NoticesExtension, name)
	}
}

// A refusal signed by a key the agreement does not name is not taken.
func TestARefusalFromAnotherKey(t *testing.T) {
	h, _ := adjudicatedDeal(t)
	h.buyer.act(t)
	var offer string
	withSession(t, func(s *dealSession) {
		d, err := s.v1DealOf(t.Context(), h.dealID)
		require.NoError(t, err)
		offer = d.OfferDigest
	})
	_, other, err := ed25519.GenerateKey(nil)
	require.NoError(t, err)
	id := hex.EncodeToString(other.Public().(ed25519.PublicKey))
	file := noticeFile(t, signRefusal(t, other, refusalSigned{
		Ruling: refusalRuling, Adjudicator: id, CaseLog: xdealv1.CaseLogID(offer, id), Dispute: strings.Repeat("a", 64),
		Row: "paid_as_agreed", Keys: refusalKeys{Buyer: h.buyer.party.signer, Seller: h.seller.party.signer}, Reason: "not_a_case",
		RefusedAt: "2026-10-01T10:00:00Z", Note: refusalNotes["not_a_case"],
	}))
	assert.Contains(t, v1Err(t, "receive", file), "not signed by the adjudicator your agreement names")
}

// The other side's challenge, once received, is among its notices; the
// challenger's own is not.
func TestAReceivedChallengeIsANotice(t *testing.T) {
	for name, final := range map[string]bool{"of a final ruling": true, "of a ruling that is not final": false} {
		t.Run(name, func(t *testing.T) { challengeIsANotice(t, final) })
	}
}

func challengeIsANotice(t *testing.T, final bool) {
	t.Helper()
	h, adj := adjudicatedDeal(t)
	h.buyer.act(t)
	dispute := filepath.Join(t.TempDir(), "dispute.json")
	dealRun(t, "dispute", "--deal", h.dealID, "--row", "paid_as_agreed", "--out", dispute)
	buyerCopy := adjudicatorCopy(t, h.buyer, h.dealID)
	adj.act(t)
	rulingFile := filepath.Join(t.TempDir(), "ruling.json")
	args := []string{"ruling", "--deal", h.dealID, "--row", "paid_as_agreed", "--value", "met", "--against", "seller", "--offer", h.offerFile, "--dispute", dispute, "--copy", buyerCopy, "--out", rulingFile}
	if final {
		args = append(args, "--final")
	}
	digest := dealRun(t, args...)["ruling"].(string)
	read0, err := xdealv1.VerifyBook(readPush(t, rulingFile).Record)
	require.NoError(t, err)
	ruled, ok := read0.Record.Body.(*xdealv1.RulingBody)
	require.True(t, ok)
	require.NotEmpty(t, ruled.ChallengeBy, "deal ruling states challenge_by, final or not")

	h.seller.act(t)
	grounds := filepath.Join(t.TempDir(), "grounds.txt")
	require.NoError(t, os.WriteFile(grounds, []byte("the parcel was delivered on time"), 0o600))
	naming, challenge := filepath.Join(t.TempDir(), "naming.json"), filepath.Join(t.TempDir(), "challenge.json")
	dealRun(t, "receive", rulingFile, "--out", naming)
	dealRun(t, "dispute", "--deal", h.dealID, "--challenge", digest, "--grounds", grounds, "--out", challenge)
	assert.Empty(t, notices(t, h.dealID).Challenges, "a party's own challenge is no notice to it")

	// Before the ruling it names is held, a challenge is no notice.
	h.buyer.act(t)
	dealRun(t, "receive", challenge)
	assert.Empty(t, notices(t, h.dealID).Challenges)
	dealRun(t, "receive", rulingFile, "--out", filepath.Join(t.TempDir(), "buyer-naming.json"))
	// Then it is one, ahead of the statement naming the ruling: the other side
	// signed it.
	assert.Len(t, notices(t, h.dealID).Challenges, 1)
	dealRun(t, "receive", naming)
	got := notices(t, h.dealID).Challenges
	require.Len(t, got, 1)
	read, err := xdealv1.VerifyBook(got[0])
	require.NoError(t, err)
	body, isDispute := disputeOf(read.Record)
	require.True(t, isDispute)
	assert.Equal(t, digest, body.Ruling.Digest)
	onTheOwnPageAlone(t, h.dealID, 1, 0)
	// A challenge alone gives a copy for someone else nothing.
	withSession(t, func(s *dealSession) {
		d, err := s.v1DealOf(t.Context(), h.dealID)
		require.NoError(t, err)
		raw, err := s.v1RefusalNotices(t.Context(), d)
		require.NoError(t, err)
		assert.Nil(t, raw)
	})
}

// The vector of REFUSAL-NOTICE.md: a producer that signs these bytes writes a
// notice this reader takes.
func TestRefusalNoticeVector(t *testing.T) {
	doc := string(mustRead(t, "REFUSAL-NOTICE.md"))
	i := strings.Index(doc, `{"ruling":"refused"`)
	require.Positive(t, i)
	raw, _, _ := strings.Cut(doc[i:], "\n")
	n, err := parseRefusalNotice([]byte(raw))
	require.NoError(t, err)
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{7}, ed25519.SeedSize))
	var signed refusalNotice
	require.NoError(t, json.Unmarshal(signRefusal(t, key, n.refusalSigned), &signed))
	assert.Equal(t, n, signed, "the vector's signature is this signer's")
	old := strings.Replace(raw, n.Signature, hex.EncodeToString(ed25519.Sign(key, []byte("another domain\n"+raw))), 1)
	_, err = parseRefusalNotice([]byte(old))
	assert.ErrorContains(t, err, "does not verify")
	// An escaped lone surrogate decodes to U+FFFD: it is refused, not read as
	// the text the signature covers.
	other := n.refusalSigned
	other.Row = "\ufffd"
	for _, text := range []string{`\ud800`, "\xff"} {
		forged := strings.Replace(string(signRefusal(t, key, other)), "\ufffd", text, 1)
		_, err = parseRefusalNotice([]byte(forged))
		assert.ErrorContains(t, err, "not a refusal notice", "%q", text)
	}
	// Members in any order, spaced or not, are the same notice.
	var members map[string]any
	require.NoError(t, json.Unmarshal([]byte(raw), &members))
	sorted, err := json.MarshalIndent(members, "", "  ")
	require.NoError(t, err)
	again, err := parseRefusalNotice(sorted)
	require.NoError(t, err)
	assert.Equal(t, n, again)
}

func TestARefusalUnderARefusedKey(t *testing.T) {
	doc := string(mustRead(t, "REFUSAL-NOTICE.md"))
	raw, _, _ := strings.Cut(doc[strings.Index(doc, `{"ruling":"refused"`):], "\n")
	n, err := parseRefusalNotice([]byte(raw))
	require.NoError(t, err)
	n.Adjudicator, n.Signature = refusedKeyHex, refusedSignatureHex
	forged, err := json.Marshal(n)
	require.NoError(t, err)
	_, err = parseRefusalNotice(forged)
	assert.ErrorContains(t, err, "does not verify")
}

// A second book the other side opens for the deal is not the one the holder's
// report reads, so a challenge in it is no notice.
func TestAChallengeInASecondBookIsNoNotice(t *testing.T) {
	h, adj := adjudicatedDeal(t)
	h.buyer.act(t)
	dispute := filepath.Join(t.TempDir(), "dispute.json")
	dealRun(t, "dispute", "--deal", h.dealID, "--row", "paid_as_agreed", "--out", dispute)
	buyerCopy := adjudicatorCopy(t, h.buyer, h.dealID)
	adj.act(t)
	rulingFile := filepath.Join(t.TempDir(), "ruling.json")
	digest := dealRun(t, "ruling", "--deal", h.dealID, "--row", "paid_as_agreed", "--value", "met", "--against", "seller", "--offer", h.offerFile,
		"--dispute", dispute, "--copy", buyerCopy, "--out", rulingFile)["ruling"].(string)
	h.buyer.act(t)
	dealRun(t, "receive", rulingFile, "--out", filepath.Join(t.TempDir(), "buyer-naming.json"))

	again := agreementFromAFreshStore(t, h)
	grounds := filepath.Join(t.TempDir(), "grounds.txt")
	require.NoError(t, os.WriteFile(grounds, []byte("late"), 0o600))
	naming, challenge := filepath.Join(t.TempDir(), "naming.json"), filepath.Join(t.TempDir(), "challenge.json")
	dealRun(t, "receive", rulingFile, "--out", naming)
	dealRun(t, "dispute", "--deal", h.dealID, "--challenge", digest, "--grounds", grounds, "--out", challenge)

	h.buyer.act(t)
	dealRun(t, "receive", again)
	dealRun(t, "receive", naming)
	dealRun(t, "receive", challenge)
	assert.Empty(t, notices(t, h.dealID).Challenges)
}

// A notice marks the one entry it names, never one of two alike by order.
func TestARefusalMarksOnlyTheEntryItNames(t *testing.T) {
	entry := func(row, claimant string) xdealv1.StatusDispute {
		return xdealv1.StatusDispute{Row: row, Claimant: claimant, Outcome: xdealv1.OutcomeOpen}
	}
	refused := []refusedDispute{{row: "delivery", claimant: xdealv1.RoleBuyer, notice: "n"}}
	got := refusedEntries([]xdealv1.StatusDispute{entry("delivery", xdealv1.RoleSeller), entry("delivery", xdealv1.RoleBuyer), entry("paid_as_agreed", xdealv1.RoleBuyer)}, refused)
	assert.Equal(t, map[int]adjudicatorRefusal{1: {NoticeDigest: "n"}}, got)
	assert.Empty(t, refusedEntries([]xdealv1.StatusDispute{entry("delivery", xdealv1.RoleBuyer), entry("delivery", xdealv1.RoleBuyer)}, refused), "two alike: neither")
	assert.Empty(t, refusedEntries(nil, refused))
}

// A row reads as refused only when every open dispute on it is refused.
func TestARowIsRefusedOnlyWhenEveryOpenDisputeOnItIs(t *testing.T) {
	entry := func(row, claimant, outcome string) xdealv1.StatusDispute {
		return xdealv1.StatusDispute{Row: row, Claimant: claimant, Outcome: outcome}
	}
	refused := []refusedDispute{{row: "delivery", claimant: xdealv1.RoleBuyer, notice: "n"}}
	mine := entry("delivery", xdealv1.RoleBuyer, xdealv1.OutcomeOpen)
	assert.Equal(t, map[string][]adjudicatorRefusal{"delivery": {{NoticeDigest: "n"}}},
		refusedRows([]xdealv1.StatusDispute{mine, entry("delivery", xdealv1.RoleSeller, xdealv1.OutcomeNoFinding)}, refused), "a decided one does not stand")
	assert.Empty(t, refusedRows([]xdealv1.StatusDispute{mine, entry("delivery", xdealv1.RoleSeller, xdealv1.OutcomeOpen)}, refused), "one still open")
}
