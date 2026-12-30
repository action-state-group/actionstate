// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	aacbundle "github.com/action-state-group/agent-action-capsule/go/bundle"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// `deal report` on a v1 deal prints the holder's own copy and seals nothing;
// --out seals the report, whose pair verifies against the deal's first
// record; --read-only prints too.
func TestAV1ReportPrintsAndSealsOnOut(t *testing.T) {
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	db := v1Profile(t).Connection.Database
	files := func() map[string][]byte {
		got := map[string][]byte{}
		for _, f := range []string{db, db + "-wal"} {
			if b, err := os.ReadFile(f); err == nil {
				got[f] = b
			}
		}
		return got
	}
	before := files()
	out := dealRun(t, "report", "--deal", h.dealID)
	assert.Equal(t, before, files(), "printing a report writes nothing to the store or its log")
	report, ok := out["report"].(map[string]any)
	require.True(t, ok, "%v", out)
	assert.Equal(t, "keep", report["audience"])
	assert.Nil(t, out["sealed_report"], "printing seals nothing")
	assert.Contains(t, out["settled_note"], "No act on this deal carries the person's own signature yet")

	file := filepath.Join(t.TempDir(), "report.json")
	sealed := dealRun(t, "report", "--deal", h.dealID, "--read-only=false", "--out", file)
	require.NotEmpty(t, sealed["sealed_report"])
	pair, err := os.ReadFile(file)
	require.NoError(t, err)
	read, err := xdealv1.VerifyReport(pair, readPush(t, h.buyerAgr).Record)
	require.NoError(t, err)
	assert.Equal(t, sealed["sealed_report"], read.CapsuleID)
	assert.Contains(t, v1Err(t, "report", "--deal", h.dealID, "--out", file), "exists")

	ro := dealRun(t, "report", "--deal", h.dealID, "--read-only")
	assert.NotNil(t, ro["report"])
}

// A book with records after its last checkpoint has no report yet, and the
// refusal names the cadence; a deal with no book names deal agree; the v0
// flags with no v1 form are refused, each with why.
func TestAV1ReportRefusals(t *testing.T) {
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	dealRun(t, "statement", "--deal", h.dealID, "--statement", "paid_as_agreed=met", "--out", filepath.Join(t.TempDir(), "s.json"))
	assert.Contains(t, v1Err(t, "report", "--deal", h.dealID), "run `capsulectl --profile deal deal tick`, then the same command again")
	for flag, want := range map[string]string{"--share": "needs --out FILE or --bundle FILE, and --to",
		"--email": "receipt email", "--from-bundle": "countersignatures", "--directory": "countersignatures"} {
		arg := filepath.Join(t.TempDir(), "x")
		if flag == "--share" {
			arg = "counterparty"
		}
		assert.Contains(t, v1Err(t, "report", "--deal", h.dealID, flag, arg), want, flag)
	}
	for _, flag := range []string{"--" + includeAgentClaimsFlag, "--" + includeUnauthorizedFlag} {
		assert.Contains(t, v1Err(t, "report", "--deal", h.dealID, flag), "does not apply to an x-deal-v1 report", flag)
	}
	assert.Contains(t, v1Err(t, "report", "--deal", h.dealID, "--read-only", "--out", filepath.Join(t.TempDir(), "r.json")), "writes nothing")

	r := receivedOffer(t)
	assert.Contains(t, v1Err(t, "report", "--deal", r.dealID), "has no agreement of yours recorded yet")
}

// --out is an x-deal-v1 report's; an x-deal-v0 deal refuses it.
func TestAV0ReportRefusesOut(t *testing.T) {
	dealFixture(t)
	id := dealRun(t, "open", "--input", writeJSON(t, v0BuyerOpen))["deal_id"].(string)
	assert.Contains(t, v1Err(t, "report", "--deal", id, "--out", filepath.Join(t.TempDir(), "r.json")), "an x-deal-v0 deal's report goes to --html or --bundle")
}

// A report is signed by the key that signed the agreement: after the profile
// rotates its signing key (the old one kept trusted), --out is refused and no
// file is written; a profile with no signing key is refused too.
func TestAV1ReportOutNeedsTheAgreementsKey(t *testing.T) {
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	p := dealProfile(t)
	public, private, err := ed25519.GenerateKey(nil)
	require.NoError(t, err)
	seed := filepath.Join(t.TempDir(), "rotated.seed")
	require.NoError(t, os.WriteFile(seed, []byte(hex.EncodeToString(private.Seed())), 0o600))
	rotated := p
	rotated.Signing = cli.Secret{File: seed}
	rotated.TrustedKeys = append(append([]string{}, p.TrustedKeys...), hex.EncodeToString(public))
	require.NoError(t, cli.SaveProfile(rotated, true))
	file := filepath.Join(t.TempDir(), "report.json")
	assert.Contains(t, v1Err(t, "report", "--deal", h.dealID, "--out", file), "does not verify against your agreement")
	_, err = os.Lstat(file)
	assert.ErrorIs(t, err, os.ErrNotExist, "no file is written")

	unsigned := p
	unsigned.Signing = cli.Secret{}
	require.NoError(t, cli.SaveProfile(unsigned, true))
	assert.Contains(t, v1Err(t, "report", "--deal", h.dealID, "--out", file), "has none")
	_, err = os.Lstat(file)
	assert.ErrorIs(t, err, os.ErrNotExist)
}

// The refusal's promise holds: once a cadence tick is due and deal tick runs
// it, the book is checkpointed and the report is computed.
func TestAV1ReportAfterADueTick(t *testing.T) {
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	dealRun(t, "statement", "--deal", h.dealID, "--statement", "paid_as_agreed=met", "--out", filepath.Join(t.TempDir(), "s.json"))
	require.Contains(t, v1Err(t, "report", "--deal", h.dealID), "the next one covers them in about 5 minutes")
	clockAt(t, cli.Clock().Add(72*time.Hour))
	assert.Equal(t, "ticked", dealRun(t, "tick")["state"])
	out := dealRun(t, "report", "--deal", h.dealID)
	assert.NotNil(t, out["report"], "%v", out)

	// A record right after a tick: the next tick is not due yet, and the
	// report stays refused until the tick is run again when it is.
	dealRun(t, "statement", "--deal", h.dealID, "--statement", "paid_as_agreed=not_met", "--out", filepath.Join(t.TempDir(), "s2.json"))
	early := dealRun(t, "tick")
	require.Equal(t, "not_due", early["state"])
	require.Contains(t, v1Err(t, "report", "--deal", h.dealID), "run it again first")
	due, err := time.Parse(time.RFC3339, early["due"].(string))
	require.NoError(t, err)
	clockAt(t, due.Add(time.Second))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	assert.NotNil(t, dealRun(t, "report", "--deal", h.dealID)["report"])
}

// A shared copy is put on record before it is written: the disclosure record
// names the audience, the recipient and the digest of the exact file; an
// adjudicator's copy names its referee. A failed share gate writes and
// records nothing.
func TestAV1SharedReportIsOnRecordFirst(t *testing.T) {
	h := agreedBoth(t, oneForum)
	h.buyer.act(t)
	disclosures := func() []map[string]any {
		var out []map[string]any
		rows, err := v1DB(t).Query(`SELECT record FROM deal_disclosures WHERE deal_id=? ORDER BY n`, h.dealID)
		require.NoError(t, err)
		defer rows.Close()
		for rows.Next() {
			var raw string
			require.NoError(t, rows.Scan(&raw))
			var m map[string]any
			require.NoError(t, json.Unmarshal([]byte(raw), &m))
			out = append(out, m)
		}
		require.NoError(t, rows.Err())
		return out
	}
	file := filepath.Join(t.TempDir(), "cp.json")
	out := dealRun(t, "report", "--deal", h.dealID, "--share", "counterparty", "--to", "Kettle Shop", "--out", file)
	data, err := os.ReadFile(file)
	require.NoError(t, err)
	read, err := xdealv1.VerifyReport(data, readPush(t, h.buyerAgr).Record)
	require.NoError(t, err)
	assert.Equal(t, out["sealed_report"], read.CapsuleID)
	recs := disclosures()
	require.Len(t, recs, 1)
	assert.Equal(t, "counterparty", recs[0]["audience"])
	assert.Equal(t, "Kettle Shop", recs[0]["recipient"])
	sum := sha256.Sum256(data)
	assert.Equal(t, hex.EncodeToString(sum[:]), recs[0]["receipt_sha256"], "the digest of the exact copy written")

	adj := filepath.Join(t.TempDir(), "adj.json")
	got := dealRun(t, "report", "--deal", h.dealID, "--share", "adjudicator", "--to", "Lamp Court", "--out", adj)
	report := got["report"].(map[string]any)
	assert.Equal(t, "Lamp Court", report["referee"])
	recs = disclosures()
	require.Len(t, recs, 2)
	assert.Equal(t, "adjudicator", recs[1]["audience"])
	assert.Equal(t, "Lamp Court", recs[1]["recipient"])
	assert.Equal(t, "adjudicator-key", recs[1]["adjudicator_key_id"], "the agreement's adjudicator, by key")
	assert.Nil(t, recs[0]["adjudicator_key_id"])

	taken := filepath.Join(t.TempDir(), "taken.json")
	require.NoError(t, os.WriteFile(taken, []byte("x"), 0o600))
	assert.Contains(t, v1Err(t, "report", "--deal", h.dealID, "--share", "counterparty", "--to", "Kettle Shop", "--out", taken), "exists")
	assert.Contains(t, v1Err(t, "report", "--deal", h.dealID, "--share", "adjudicator", "--to", "Lamp Court", "--out", ""), "cannot be empty")
	assert.Len(t, disclosures(), 2, "an existing or empty --out records nothing")

	v1ShareGate = func([]byte, []sealedEvent, string, ...string) error {
		return cli.InputError("the copy would spell out a private value")
	}
	t.Cleanup(func() { v1ShareGate = dealShareGate })
	refused := filepath.Join(t.TempDir(), "refused.json")
	assert.Contains(t, v1Err(t, "report", "--deal", h.dealID, "--share", "counterparty", "--to", "Kettle Shop", "--out", refused), "private value")
	_, err = os.Lstat(refused)
	assert.ErrorIs(t, err, os.ErrNotExist, "nothing written")
	assert.Len(t, disclosures(), 2, "nothing recorded")

	assert.Contains(t, v1Err(t, "report", "--deal", h.dealID, "--share", "counterparty", "--out", filepath.Join(t.TempDir(), "x.json")), "needs --out FILE or --bundle FILE, and --to")
	assert.Contains(t, v1Err(t, "report", "--deal", h.dealID, "--to", "Kettle Shop"), "use it with --share counterparty, adjudicator or audit")
	assert.Contains(t, v1Err(t, "report", "--deal", h.dealID, "--read-only", "--share", "counterparty", "--to", "x"), "writes nothing")
}

// The real share gate runs on a v1 shared copy with the deal's own local
// events, the opening and its plain counterparty values among them, and the
// copy's audience, over the exact bytes then written.
func TestTheRealShareGateReadsAV1DealsPlainValues(t *testing.T) {
	h := agreedBoth(t, oneForum)
	h.buyer.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	var gotEvents []sealedEvent
	var gotAudience string
	var gotBytes []byte
	v1ShareGate = func(data []byte, events []sealedEvent, audience string, own ...string) error {
		gotEvents, gotAudience, gotBytes = events, audience, data
		return dealShareGate(data, events, audience, own...)
	}
	t.Cleanup(func() { v1ShareGate = dealShareGate })
	file := filepath.Join(t.TempDir(), "adj.json")
	dealRun(t, "report", "--deal", h.dealID, "--share", "adjudicator", "--to", "Lamp Court", "--out", file)
	assert.Equal(t, "adjudicator", gotAudience)
	require.NotEmpty(t, gotEvents)
	require.NotNil(t, gotEvents[0].Event.Open, "the opening, which holds the plain counterparty values")
	assert.Equal(t, "Kettle Shop", gotEvents[0].Event.Open.Who.Name)
	written, err := os.ReadFile(file)
	require.NoError(t, err)
	assert.Equal(t, scrubPaymentRefs(written), gotBytes, "the gate read the bytes written, payment references blanked")
}

// An adjudicator's copy goes only to a deal whose agreement chose one.
func TestAV1AdjudicatorCopyNeedsTheAgreementsAdjudicator(t *testing.T) {
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	file := filepath.Join(t.TempDir(), "adj.json")
	assert.Contains(t, v1Err(t, "report", "--deal", h.dealID, "--share", "adjudicator", "--to", "Lamp Court", "--out", file), "names no adjudicator")
	_, err := os.Lstat(file)
	assert.ErrorIs(t, err, os.ErrNotExist)
}

// The bytes are staged before the record: a failed record leaves no file
// (and no staging file); an unwritable directory or an existing file runs no
// record; a file that appears at the path after the record is never
// replaced and the error says the copy is on record; a failed folder sync
// says the copy is written and recorded.
func TestWriteNewFileAfterStagesBeforeTheRecord(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "c.json")
	assert.Error(t, writeNewFileAfter(out, []byte("x\n"), func() error { return errors.New("no record") }))
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Empty(t, entries, "no file, no staging file")

	ro := filepath.Join(dir, "ro")
	require.NoError(t, os.Mkdir(ro, 0o500))
	t.Cleanup(func() { _ = os.Chmod(ro, 0o700) })
	ran := false
	assert.Error(t, writeNewFileAfter(filepath.Join(ro, "c.json"), []byte("x\n"), func() error { ran = true; return nil }))
	assert.False(t, ran, "an unwritable directory fails before the record")

	require.NoError(t, os.WriteFile(out, []byte("theirs"), 0o600))
	assert.ErrorContains(t, writeNewFileAfter(out, []byte("mine\n"), func() error { ran = true; return nil }), "exists")
	assert.False(t, ran, "an existing file fails before the record")
	require.NoError(t, os.Remove(out))

	// Another writer takes the path while the record is made: its file is
	// never replaced.
	err = writeNewFileAfter(out, []byte("mine\n"), func() error { return os.WriteFile(out, []byte("theirs"), 0o600) })
	assert.ErrorContains(t, err, "on record, but")
	got, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Equal(t, "theirs", string(got), "never replaced")
	require.NoError(t, os.Remove(out))

	v1SyncDir = func(string) error { return errors.New("sync failed") }
	t.Cleanup(func() { v1SyncDir = syncDir })
	err = writeNewFileAfter(out, []byte("mine\n"), func() error { return nil })
	assert.ErrorContains(t, err, "on record and written to")
	got, err = os.ReadFile(out)
	require.NoError(t, err)
	assert.Equal(t, "mine\n", string(got))
	v1SyncDir = syncDir

	fresh := filepath.Join(dir, "d.json")
	require.NoError(t, writeNewFileAfter(fresh, []byte("y\n"), func() error { return nil }))
	got, err = os.ReadFile(fresh)
	require.NoError(t, err)
	assert.Equal(t, "y\n", string(got))
	info, err := os.Stat(fresh)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	entries, err = os.ReadDir(dir)
	require.NoError(t, err)
	names := []string{}
	for _, e := range entries {
		names = append(names, e.Name())
	}
	assert.ElementsMatch(t, []string{"c.json", "d.json", "ro"}, names, "no staging or probe file left")
}

// v1BundleOf reads a written bundle file and checks it as a reader does: the
// core's standalone-report check with the profile's rule registered, and
// xdealv1.VerifyReportBundle on its report and extension.
func v1BundleOf(t *testing.T, file string) map[string]interface{} {
	t.Helper()
	raw, err := os.ReadFile(file)
	require.NoError(t, err)
	value, err := cli.DecodeBundleJSON(raw)
	require.NoError(t, err)
	// TestMain installs the profile's report rule (InstallDealHooks), so the
	// producer's own check before writing ran it too.
	entry := DealReportEntry(value, aacbundle.VerificationResult{})
	assert.Equal(t, "pass", entry["status"], entry)
	require.NoError(t, CheckDealStandaloneReport(value))
	exts := value["extensions"].(map[string]interface{})
	carried := exts[dealprofile.ReportExtension].(map[string]interface{})
	report, err := json.Marshal(carried)
	require.NoError(t, err)
	ext, err := json.Marshal(exts[xdealv1.Profile])
	require.NoError(t, err)
	_, err = xdealv1.VerifyReportBundle(report, ext)
	require.NoError(t, err)
	return value
}

// --bundle writes the deal book's Evidence Bundle with the report beside it,
// which verifies as a reader checks it, and writes nothing to the store: a
// report after it still computes, on the same book.
func TestAV1ReportBundleVerifiesAndWritesNothing(t *testing.T) {
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	db := v1Profile(t).Connection.Database
	files := func() map[string][]byte {
		got := map[string][]byte{}
		for _, f := range []string{db, db + "-wal"} {
			if b, err := os.ReadFile(f); err == nil {
				got[f] = b
			}
		}
		return got
	}
	before := files()
	file := filepath.Join(t.TempDir(), "bundle.json")
	out := dealRun(t, "report", "--deal", h.dealID, "--bundle", file)
	assert.Equal(t, file, out["bundle"])
	assert.Equal(t, before, files(), "a bundle of your own copy writes nothing to the store or its log")
	value := v1BundleOf(t, file)
	assert.Equal(t, out["sealed_report"], value["extensions"].(map[string]interface{})[xdealv1.Profile].(map[string]interface{})["sealed_report"])
	assert.NotNil(t, dealRun(t, "report", "--deal", h.dealID)["report"], "a later report still computes")

	assert.Contains(t, v1Err(t, "report", "--deal", h.dealID, "--bundle", file), "exists")
	assert.Contains(t, v1Err(t, "report", "--deal", h.dealID, "--bundle", file+"2", "--out", file+"3"), "choose one")
	assert.Contains(t, v1Err(t, "report", "--deal", h.dealID, "--read-only", "--bundle", file+"2"), "writes nothing")
	assert.Contains(t, v1Err(t, "report", "--deal", h.dealID, "--bundle", ""), "cannot be empty")
}

// Every audience's bundle carries the same relied-on records, an
// adjudicator's lists no rows, a shared bundle is on record (kind bundle,
// the records it carries, the digest of the exact file), and none of the
// deal's local plain values (the intent's words, the opening's who) appears
// in any bundle's bytes.
func TestAV1ReportBundleAudiencesAndMarkers(t *testing.T) {
	h := agreedBoth(t, oneForum)
	// The rows rely on a record of each side: the seller's statement, which
	// the buyer receives, and the buyer's own; a due tick checkpoints them.
	h.seller.act(t)
	sellerStmt := filepath.Join(t.TempDir(), "seller-s.json")
	dealRun(t, "statement", "--deal", h.dealID, "--statement", "paid_as_agreed=met", "--out", sellerStmt)
	h.buyer.act(t)
	dealRun(t, "receive", sellerStmt)
	dealRun(t, "statement", "--deal", h.dealID, "--statement", "paid_as_agreed=met", "--out", filepath.Join(t.TempDir(), "buyer-s.json"))
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	clockAt(t, cli.Clock().Add(72*time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	dir := t.TempDir()
	paths := map[string]string{"keep": filepath.Join(dir, "keep.json"), "counterparty": filepath.Join(dir, "cp.json"), "adjudicator": filepath.Join(dir, "adj.json")}
	dealRun(t, "report", "--deal", h.dealID, "--bundle", paths["keep"])
	dealRun(t, "report", "--deal", h.dealID, "--share", "counterparty", "--to", "Kettle Shop", "--bundle", paths["counterparty"])
	dealRun(t, "report", "--deal", h.dealID, "--share", "adjudicator", "--to", "Lamp Court", "--bundle", paths["adjudicator"])
	var reliedOn []interface{}
	for audience, path := range paths {
		value := v1BundleOf(t, path)
		book := value["extensions"].(map[string]interface{})[xdealv1.Profile].(map[string]interface{})["book"].(map[string]interface{})
		ids := []interface{}{}
		for id := range book["relied_on"].(map[string]interface{}) {
			ids = append(ids, id)
		}
		if reliedOn == nil {
			reliedOn = ids
			require.GreaterOrEqual(t, len(ids), 2, "the rows rely on records of both sides")
		}
		assert.ElementsMatch(t, reliedOn, ids, audience)
		input := value["extensions"].(map[string]interface{})[dealprofile.ReportExtension].(map[string]interface{})["agent_input"].(map[string]interface{})
		assert.Equal(t, audience, input["audience"])
		if audience == "adjudicator" {
			assert.Equal(t, "withheld", input["rows_state"])
			assert.Empty(t, input["rows"])
		}
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		// The offer the agreement cites (book.offer, evidencebook#1065):
		// the keep and counterparty copies carry its sent pair as received;
		// an adjudicator's carries none (unruled).
		var carried struct {
			Extensions map[string]struct {
				Book struct {
					Offer json.RawMessage `json:"offer"`
				} `json:"book"`
			} `json:"extensions"`
		}
		require.NoError(t, json.Unmarshal(raw, &carried))
		offer := carried.Extensions[xdealv1.Profile].Book.Offer
		if audience == "adjudicator" {
			assert.Nil(t, offer, "an adjudicator's copy carries no offer")
		} else {
			sent, err := xdealv1.VerifySent(offer, nil)
			require.NoError(t, err, audience)
			assert.Equal(t, h.offer, sent.Digest, "%s carries the offer the agreement cites", audience)
		}
		// The file's text, and every payload it carries decoded: the book's
		// (evidencebook/payloads, base64url) and each relied-on pair's.
		texts := []string{string(raw)}
		payloads, _ := value["extensions"].(map[string]interface{})[evidencebook.ExtensionPayloads].(map[string]interface{})
		require.NotEmpty(t, payloads, audience)
		for _, v := range payloads {
			b, err := base64.RawURLEncoding.DecodeString(v.(string))
			require.NoError(t, err)
			texts = append(texts, string(b))
		}
		for _, pair := range book["relied_on"].(map[string]interface{}) {
			if s, ok := pair.(map[string]interface{})["payload"].(string); ok {
				if b, err := base64.RawURLEncoding.DecodeString(s); err == nil {
					texts = append(texts, string(b))
				}
				if b, err := base64.StdEncoding.DecodeString(s); err == nil {
					texts = append(texts, string(b))
				}
			}
		}
		for _, text := range texts {
			for _, marker := range []string{"buy the lamp", "max_total_minor", "Kettle Shop", "kettle.example"} {
				assert.NotContains(t, text, marker, "%s carries %q", audience, marker)
			}
		}
	}
	rows, err := v1DB(t).Query(`SELECT record FROM deal_disclosures WHERE deal_id=? ORDER BY n`, h.dealID)
	require.NoError(t, err)
	defer rows.Close()
	var recs []map[string]any
	for rows.Next() {
		var raw string
		require.NoError(t, rows.Scan(&raw))
		var m map[string]any
		require.NoError(t, json.Unmarshal([]byte(raw), &m))
		recs = append(recs, m)
	}
	require.NoError(t, rows.Err())
	require.Len(t, recs, 2, "the shared bundles only")
	for i, audience := range []string{"counterparty", "adjudicator"} {
		assert.Equal(t, "bundle", recs[i]["kind"])
		assert.Equal(t, audience, recs[i]["audience"])
		assert.ElementsMatch(t, reliedOn, recs[i]["relied_on"])
		if audience == "counterparty" {
			assert.Equal(t, h.offer, recs[i]["offer"], "the share names the offer it carries")
		} else {
			assert.NotContains(t, recs[i], "offer", "an adjudicator's copy carries no offer to name")
		}
		raw, err := os.ReadFile(paths[audience])
		require.NoError(t, err)
		sum := sha256.Sum256(raw)
		assert.Equal(t, hex.EncodeToString(sum[:]), recs[i]["receipt_sha256"])
	}
}

// An x-deal-v1 deal with no journey record has no event to carry its id, so
// the report passes the deal id to the gate itself: a deal id whose hex holds
// a Luhn-valid digit run is taken out, as a v0 deal's is (evidencebook#787).
func TestAV1ShareTakesTheDealsOwnIDOut(t *testing.T) {
	const dealID = "deal-b416473025966117" // a letter, then a card-like run (network prefix and Luhn)
	page := []byte(`<!doctype html><script>window.__BUNDLE__ = {"deal_id":"` + dealID + `"};</script>`)
	assert.ErrorContains(t, dealShareGate(page, nil, dealprofile.AudienceCounterparty), "card number", "without the id")
	assert.NoError(t, dealShareGate(page, nil, dealprofile.AudienceCounterparty, dealID))
	assert.NoError(t, dealShareGate(page, nil, dealprofile.AudienceAdjudicator, dealID))
	leaked := []byte(`<!doctype html><script>window.__BUNDLE__ = {"deal_id":"` + dealID + `","line":"Paid with 4111 1111 1111 1111"};</script>`)
	assert.ErrorContains(t, dealShareGate(leaked, nil, dealprofile.AudienceCounterparty, dealID), "card number", "a card beside the id")

	// A bundle carries a record's payload as base64, and the gate reads the
	// decoded text too: the id is taken out there as well, and a card number
	// in the same payload is still refused.
	encode := func(s string) []byte {
		return []byte(`{"payload":"` + base64.StdEncoding.EncodeToString([]byte(s)) + `"}`)
	}
	payload := `{"canonicalization":"jcs","deal_id":"` + dealID + `","prev":{}}`
	assert.ErrorContains(t, dealShareGate(encode(payload), nil, dealprofile.AudienceCounterparty), "card number", "without the id")
	assert.NoError(t, dealShareGate(encode(payload), nil, dealprofile.AudienceCounterparty, dealID))
	assert.ErrorContains(t, dealShareGate(encode(`{"deal_id":"`+dealID+`","note":"card 4111111111111111"}`), nil, dealprofile.AudienceCounterparty, dealID), "card number")

	// A shelf log id an agreement names (deal-cadence/<16 hex>) is one of the
	// deal's own ids too.
	const shelfLog = "deal-cadence/4261641132323889"
	agreement := []byte(`{"shelf_log_id":"` + shelfLog + `"}`)
	assert.ErrorContains(t, dealShareGate(agreement, nil, dealprofile.AudienceCounterparty, dealID), "card number", "without it")
	assert.NoError(t, dealShareGate(agreement, nil, dealprofile.AudienceCounterparty, dealID, shelfLog))
}

const termsPackTestDigest = "50841e3cd2c23140a2a626007ed4bbc98657721e5a0888e6da4f95b109d15e7d"

// termsPackDeal is an agreed no-layer deal whose offer adds a delivery row
// owing under a deal terms pack, as the ARD example signs it (evidencebook#1727).
func termsPackDeal(t *testing.T) string {
	t.Helper()
	return noLayerAgreedWith(t, func(o string) string {
		row := `{"id": "delivered", "owed_by": "seller", "owed": {"terms_pack_id": "ard-demo", "terms_pack_version": "1.0.0", "terms_pack_digest": "` + termsPackTestDigest + `"},
       "due": {"at": "2026-11-01T23:59:59Z"}, "window_end": {"at": "2026-11-04T23:59:59Z"}},
      {"id": "paid_as_agreed"`
		return strings.Replace(o, `{"id": "paid_as_agreed"`, row, 1)
	})
}

func termsPackFile(t *testing.T, ref, scope, digest string) string {
	t.Helper()
	return writeJSON(t, `{"contract_ref": "`+ref+`", "scope": "`+scope+`", "definition_digest": "`+digest+`"}`)
}

// The report shows terms_pack from the signed offer, beside the sealed
// payload; a pack file that matches changes nothing, one that does not is
// refused; an offer that names no pack shows none and refuses a file.
func TestAV1ReportShowsTheTermsPackTheOfferNames(t *testing.T) {
	dealID := termsPackDeal(t)
	tickCovering(t)
	report := dealRun(t, "report", "--deal", dealID)
	assert.Equal(t, map[string]any{"id": "ard-demo", "version": "1.0.0", "definition_digest": termsPackTestDigest}, report["terms_pack"])
	payload, _ := json.Marshal(report["report"])
	assert.NotContains(t, string(payload), "terms_pack\":{\"id\"", "the sealed payload gains no member")

	ok := termsPackFile(t, "ard-demo@1.0.0", "deal", termsPackTestDigest)
	assert.Equal(t, report["terms_pack"], dealRun(t, "report", "--deal", dealID, "--terms-pack", ok)["terms_pack"])
	assert.Contains(t, v1Err(t, "report", "--deal", dealID, "--terms-pack", termsPackFile(t, "ard-demo@1.0.0", "deal", strings.Repeat("b", 64))), "definition digest")
	assert.Contains(t, v1Err(t, "report", "--deal", dealID, "--terms-pack", filepath.Join(t.TempDir(), "none.json")), "--terms-pack")
}

func TestAV1ReportWithoutATermsPackShowsNoneAndRefusesAFile(t *testing.T) {
	dealID := noLayerAgreed(t)
	tickCovering(t)
	report := dealRun(t, "report", "--deal", dealID)
	assert.NotContains(t, report, "terms_pack")
	assert.Contains(t, v1Err(t, "report", "--deal", dealID, "--terms-pack", termsPackFile(t, "ard-demo@1.0.0", "deal", termsPackTestDigest)), "names no deal terms pack")
}

func TestAV0ReportRefusesTermsPack(t *testing.T) {
	dealFixture(t)
	id := openJetSki(t)
	err := dealRunErr(t, "report", "--deal", id, "--terms-pack", "x.json")
	require.ErrorContains(t, err, "an x-deal-v0 deal has none")
}

// An empty --terms-pack is refused, not read as absent; an adjudicator's copy
// withholds the rows, so it shows no pack and refuses a file.
func TestAV1ReportTermsPackEmptyAndAdjudicatorCopy(t *testing.T) {
	dealID := termsPackDeal(t)
	tickCovering(t)
	assert.Contains(t, v1Err(t, "report", "--deal", dealID, "--terms-pack", ""), "cannot be empty")
	assert.Contains(t, v1Err(t, "report", "--deal", dealID, "--terms-pack=", "--share", "keep"), "cannot be empty")

	h := agreedBoth(t, func(key string) string {
		row := `{"id": "delivered", "owed_by": "seller", "owed": {"terms_pack_id": "ard-demo", "terms_pack_version": "1.0.0", "terms_pack_digest": "` + termsPackTestDigest + `"}, "due": {"at": "2026-11-01T23:59:59Z"}, "window_end": {"at": "2026-11-04T23:59:59Z"}},
      {"id": "paid_as_agreed"`
		return strings.Replace(oneForum(key), `{"id": "paid_as_agreed"`, row, 1)
	})
	adj := filepath.Join(t.TempDir(), "adj.json")
	got := dealRun(t, "report", "--deal", h.dealID, "--share", "adjudicator", "--to", "Lamp Court", "--out", adj)
	assert.NotContains(t, got, "terms_pack")
	ok := termsPackFile(t, "ard-demo@1.0.0", "deal", termsPackTestDigest)
	assert.Contains(t, v1Err(t, "report", "--deal", h.dealID, "--share", "adjudicator", "--to", "Lamp Court", "--terms-pack", ok, "--out", filepath.Join(t.TempDir(), "x.json")), "withholds the rows")
}

// A pack name the report cannot read (a bad id, or two rows naming different
// packs) never stops the report: it is produced without terms_pack and says
// the name cannot be read, and a pack file you pass is still refused.
func TestAV1ReportWithAnUnreadablePackNameStillReports(t *testing.T) {
	owed := func(id string) string {
		return `{"terms_pack_id": "` + id + `", "terms_pack_version": "1.0.0", "terms_pack_digest": "` + termsPackTestDigest + `"}`
	}
	row := func(rowID, id string) string {
		return `{"id": "` + rowID + `", "owed_by": "seller", "owed": ` + owed(id) + `, "due": {"at": "2026-11-01T23:59:59Z"}, "window_end": {"at": "2026-11-04T23:59:59Z"}},
      `
	}
	for name, rows := range map[string]string{
		"a bad pack id":             row("delivered", "Bad Id"),
		"two rows, different packs": row("delivered", "ard-demo") + row("shipped", "other-pack"),
	} {
		t.Run(name, func(t *testing.T) {
			dealID := noLayerAgreedWith(t, func(o string) string {
				return strings.Replace(o, `{"id": "paid_as_agreed"`, rows+`{"id": "paid_as_agreed"`, 1)
			})
			tickCovering(t)
			report := dealRun(t, "report", "--deal", dealID)
			assert.NotContains(t, report, "terms_pack")
			assert.Contains(t, report["terms_pack_note"], "the offer's pack name cannot be read")
			assert.Contains(t, report, "report", "the report itself is still produced")
			ok := termsPackFile(t, "ard-demo@1.0.0", "deal", termsPackTestDigest)
			assert.Contains(t, v1Err(t, "report", "--deal", dealID, "--terms-pack", ok), "cannot be read")
		})
	}
}
