package deal

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/action-state-group/evidencebook/deal/go/dealprofile/xdealv1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// rulingRow is the report's row for the ruled row, as printed JSON.
func rulingRow(t *testing.T, out map[string]any) map[string]any {
	t.Helper()
	report, ok := out["report"].(map[string]any)
	require.True(t, ok, "%v", out)
	for _, r := range report["rows"].([]any) {
		row := r.(map[string]any)
		if row["id"] == "paid_as_agreed" {
			ruling, ok := row["ruling"].(map[string]any)
			require.True(t, ok, "the row is ruled: %v", row)
			return ruling
		}
	}
	require.Fail(t, "no paid_as_agreed row")
	return nil
}

// deal report writes ruling.independence ("shared_operator") only from a
// controller binding that ties the adjudicator's key to a party's key at the
// ruling's stamped time, read from the ruling file the holder names; with no
// binding, a binding to an unrelated key, one revoked before the stamp, or no
// ruling file, the member is absent (#1186). It never says "independent".
func TestReportWritesTheSharedOperatorFindingOnlyFromABinding(t *testing.T) {
	public, wkey, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	keyID := hex.EncodeToString(public)
	endpoint, _ := countingWitness(t)
	adj := newAdjudicatorSide(t)
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	p.Checkpoint.Endpoint, p.Checkpoint.PublicKey = endpoint, keyID
	require.NoError(t, cli.SaveProfile(p, true))
	adjKey := selectedKey(t)
	h := agreedBoth(t, func(k string) string {
		o := strings.Replace(disputeOffer(k, "auto:twin"), `"key_id": "adjudicator-key"`, `"key_id": "`+adj.party.signer+`"`, 1)
		return strings.Replace(o, `"witnesses": []`, `"witnesses": [{"key_id": "`+keyID+`"}]`, 1)
	})
	h.buyer.act(t)
	buyerKey := selectedKey(t)
	dispute := filepath.Join(t.TempDir(), "dispute.json")
	dealRun(t, "dispute", "--deal", h.dealID, "--row", "paid_as_agreed", "--out", dispute)
	buyerCopy := adjudicatorCopy(t, h.buyer, h.dealID)

	adj.act(t)
	ruling := filepath.Join(t.TempDir(), "ruling.json")
	dealRun(t, "ruling", "--deal", h.dealID, "--row", "paid_as_agreed", "--value", "met", "--against", "seller", "--offer", h.offerFile, "--final",
		"--dispute", dispute, "--copy", buyerCopy, "--out", ruling)
	iat := cli.Clock().Add(time.Minute).UTC().Truncate(time.Second)
	witnessLastStamp(t, endpoint, wkey, iat)
	dealRun(t, "ruling", "--deal", h.dealID, "--row", "paid_as_agreed", "--value", "met", "--against", "seller", "--offer", h.offerFile, "--final",
		"--dispute", dispute, "--copy", buyerCopy, "--out", ruling)
	var push v1Push
	require.NoError(t, json.Unmarshal(mustRead(t, ruling), &push))

	h.buyer.act(t)
	dealRun(t, "receive", ruling)
	clockAt(t, cli.Clock().Add(72*time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	binding, record := bindingFile(t, adjKey, buyerKey)
	otherPub, other, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	_ = otherPub
	unrelated, _ := bindingFile(t, adjKey, other)

	report := func(args ...string) map[string]any {
		return dealRun(t, append([]string{"report", "--deal", h.dealID}, args...)...)
	}
	// The ruling file as the buyer received it, with no binding: it was
	// stamped by the witness, the buyer has no binding: nothing.
	assert.NotContains(t, rulingRow(t, report("--ruling", ruling)), "independence")
	// No ruling file: a binding alone is not judged.
	assert.Contains(t, v1Err(t, "report", "--deal", h.dealID, "--binding", binding), "go with --ruling")
	// A binding to an unrelated key: nothing.
	assert.NotContains(t, rulingRow(t, report("--ruling", ruling, "--binding", unrelated)), "independence")
	// The binding between the adjudicator and the buyer: the finding.
	got := rulingRow(t, report("--ruling", ruling, "--binding", binding))
	assert.Equal(t, xdealv1.IndependenceSharedOperator, got["independence"])
	// A revocation dated before the stamp removes it; one after does not.
	before := revocationFile(t, adjKey, record, iat.Add(-time.Hour))
	assert.NotContains(t, rulingRow(t, report("--ruling", ruling, "--binding", binding, "--revocation", before)), "independence")
	after := revocationFile(t, adjKey, record, iat.Add(time.Hour))
	assert.Equal(t, xdealv1.IndependenceSharedOperator, rulingRow(t, report("--ruling", ruling, "--binding", binding, "--revocation", after))["independence"])
	assert.NotContains(t, rulingRow(t, report()), "independence", "no --ruling: nothing is read")
	// A binding the adjudicator delivered in its own push counts too, and
	// the push's own revocations never do (only --revocation).
	adj.act(t)
	pushed := dealRun(t, "ruling", "--deal", h.dealID, "--row", "paid_as_agreed", "--value", "met", "--against", "seller", "--offer", h.offerFile, "--final",
		"--dispute", dispute, "--copy", buyerCopy, "--binding", binding, "--out", filepath.Join(t.TempDir(), "ruling-b.json"))["file"].(string)
	h.buyer.act(t)
	assert.Equal(t, xdealv1.IndependenceSharedOperator, rulingRow(t, report("--ruling", pushed))["independence"])

	// The sealed report carries it and verifies; the printed word is only
	// "shared_operator", never "independent".
	sealed := filepath.Join(t.TempDir(), "report.json")
	out := report("--ruling", ruling, "--binding", binding, "--out", sealed)
	assert.Equal(t, xdealv1.IndependenceSharedOperator, rulingRow(t, out)["independence"])
	raw := mustRead(t, sealed)
	assert.Contains(t, string(raw), "shared_operator")
	assert.NotContains(t, strings.ToLower(string(raw)), `"independent`)

	// An audit copy keeps the finding and still discloses no times; an
	// adjudicator's copy withholds the rows, so it carries no finding.
	audit := filepath.Join(t.TempDir(), "audit.json")
	report("--ruling", ruling, "--binding", binding, "--share", "audit", "--to", "the auditor", "--bundle", audit)
	assert.Contains(t, string(mustRead(t, audit)), "shared_operator")
	assert.NotContains(t, string(mustRead(t, audit)), `"witnessed":true`)
	adjCopy := filepath.Join(t.TempDir(), "adjcopy.json")
	report("--ruling", ruling, "--binding", binding, "--share", "adjudicator", "--to", "the referee", "--bundle", adjCopy)
	assert.NotContains(t, string(mustRead(t, adjCopy)), "shared_operator")

	// The bundle carries it, and capsulectl verify accepts the bundle: the
	// verifier reads the sealed report, member included (the page draws the
	// member from that sealed report in the bundle).
	bundle := filepath.Join(t.TempDir(), "bundle.json")
	report("--ruling", ruling, "--binding", binding, "--bundle", bundle)
	assert.Contains(t, string(mustRead(t, bundle)), "shared_operator")
	verified, verr := invoke(t, "", "verify", "--bundle", bundle)
	require.NoError(t, verr, verified)
	assert.Contains(t, verified, `"verdict":"VALID"`)
}

// An adjudicator whose key is a party's key is the same operator at every
// time: the finding needs no binding and no stamped time, only the ruling
// file.
func TestReportWritesTheFindingForAPartysOwnKeyAsAdjudicator(t *testing.T) {
	h := agreedBoth(t, func(k string) string {
		return strings.Replace(disputeOffer(k, "auto:twin"), `"key_id": "adjudicator-key"`, `"key_id": "`+k+`"`, 1)
	})
	h.seller.act(t)
	sp, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	sellerSeed := sp.Signing.File
	h.buyer.act(t)
	dispute := filepath.Join(t.TempDir(), "dispute.json")
	dealRun(t, "dispute", "--deal", h.dealID, "--row", "paid_as_agreed", "--out", dispute)
	buyerCopy := adjudicatorCopy(t, h.buyer, h.dealID)
	dealTestEnv(t, t.TempDir())
	out, err := invoke(t, "", "deal", "init", "--profile", "deal", "--dir", filepath.Join(t.TempDir(), "adj"), "--no-witness",
		"--signing-key-file", sellerSeed, "--checkpoint-key-file", sellerSeed)
	require.NoError(t, err, out)
	dealRun(t, "set-version", "x-deal-v1", "--migrate")
	ruling := filepath.Join(t.TempDir(), "ruling.json")
	dealRun(t, "ruling", "--deal", h.dealID, "--row", "paid_as_agreed", "--value", "met", "--against", "none", "--final",
		"--dispute", dispute, "--copy", buyerCopy, "--out", ruling)
	h.buyer.act(t)
	dealRun(t, "receive", ruling)
	clockAt(t, cli.Clock().Add(96*time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	got := dealRun(t, "report", "--deal", h.dealID, "--ruling", ruling)
	assert.Equal(t, xdealv1.IndependenceSharedOperator, rulingRow(t, got)["independence"])
	assert.NotContains(t, rulingRow(t, dealRun(t, "report", "--deal", h.dealID)), "independence")
}
