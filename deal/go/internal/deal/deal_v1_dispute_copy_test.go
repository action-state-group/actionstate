package deal

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

const disputeWritten = "../../../../testdata/deal-v1/dispute-copy/written.json"

// paidByCard is a buyer's deal agreed by both sides, paid by card, with every
// record checkpointed.
func paidByCard(t *testing.T) string {
	t.Helper()
	h, check := buyerCheckedFor(t, paymentOffer, 6000, v1LnHash)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--rail", "card", "--out", filepath.Join(t.TempDir(), "payer.json"))
	cancel := filepath.Join(t.TempDir(), "cancel.json")
	dealRun(t, "statement", "--deal", h.dealID, "--cancel-request", "--out", cancel)
	asked := dealRun(t, "statement", "--deal", h.dealID, "--cancel-request", "--confirm", "--out", cancel)
	checkpointDeals(t)
	// A request dates something only once the seller shows it arrived.
	answered := filepath.Join(t.TempDir(), "answer.json")
	h.seller.act(t)
	dealRun(t, "receive", cancel)
	dealRun(t, "statement", "--deal", h.dealID, "--answer-cancel", asked["digest"].(string)+"=refused", "--out", answered)
	h.buyer.act(t)
	dealRun(t, "receive", answered)
	checkpointDeals(t)
	return h.dealID
}

// The proposal writes nothing; the yes to it writes a copy the reader of
// PROFILE §10 reads.
func TestDisputeCopyIsMadeAfterAYes(t *testing.T) {
	dealID := paidByCard(t)
	out := filepath.Join(t.TempDir(), "dispute.json")
	args := []string{"report", "--deal", dealID, "--share", "dispute", "--to", "Card issuer", "--reason", "13.7", "--bundle", out}

	shown := dealRun(t, args...)
	id := shown["proposal_id"].(string)
	say := shown["say"].(string)
	for _, want := range []string{"Nothing has been made or approved yet", "for Card issuer", "the buyer says they cancelled and were still charged", "It will not hold the words you used",
		"a file you have handed over cannot be taken back", "not tied to a key of theirs", out, "By saying yes you also state that Card issuer is not Kettle Shop, the other side of this deal.", "Say yes to have this copy made."} {
		assert.Contains(t, strings.ReplaceAll(say, "/private/var/", "/var/"), want)
	}
	assert.Contains(t, say, "met in your records, but the record that shows it does not go with this copy, so Card issuer cannot check it")
	assert.NoFileExists(t, out)

	dealRun(t, append(args, "--confirm", id)...)
	file, err := os.ReadFile(out)
	require.NoError(t, err)
	read, err := xdealv1.VerifyDisputeCopy(file, nil)
	require.NoError(t, err)
	assert.Equal(t, "Card issuer", read.Yes.Reader.Name)
	assert.Equal(t, "13.7", read.Yes.Reason)
	// The cancel request meets a point, and no row of the report relies on it,
	// so it does not travel.
	rows := read.Report.Report.Readiness.Rows
	assert.Equal(t, "met", rows[0].Verdict)
	assert.False(t, rows[0].Disclosed)
	assert.Equal(t, "cardholder", read.Yes.Side)
	// The yes is used up.
	assert.Error(t, dealRunErr(t, append(args, "--confirm", id)...))
}

// A yes is to one proposal: anything else makes and writes nothing.
func TestDisputeCopyRefusals(t *testing.T) {
	dealID := paidByCard(t)
	out := filepath.Join(t.TempDir(), "dispute.json")
	args := func(change ...string) []string {
		a := []string{"report", "--deal", dealID, "--share", "dispute", "--to", "Card issuer", "--reason", "13.7", "--bundle", out}
		return append(a, change...)
	}
	// No proposal, so no yes.
	assert.ErrorContains(t, dealRunErr(t, args("--confirm", "00")...), "ask for the proposal first")
	id := dealRun(t, args()...)["proposal_id"].(string)
	for name, change := range map[string][]string{
		"another proposal": {"--confirm", "00"},
		"another reader":   {"--confirm", id, "--to", "Someone else"},
		"a key":            {"--confirm", id, "--reader-key", "1111111111111111111111111111111111111111111111111111111111111111"},
		"another reason":   {"--confirm", id, "--reason", "13.3"},
		"another file":     {"--confirm", id, "--bundle", out + ".other"},
		"the other side":   {"--confirm", id, "--side", "merchant"},
	} {
		assert.ErrorContains(t, dealRunErr(t, args(change...)...), "what would be written is not what was shown", name)
		assert.NoFileExists(t, out, name)
		assert.NoFileExists(t, out+".other", name)
	}
	assert.ErrorContains(t, dealRunErr(t, args("--side", "merchant")...), "not your side")
	assert.ErrorContains(t, dealRunErr(t, args("--to", "Kettle Shop")...), "not for the other party")
	assert.ErrorContains(t, dealRunErr(t, args("--out", out)...), "does not take --out")
	assert.ErrorContains(t, dealRunErr(t, args("--shop-address-told", "post")...), "does not take --shop-address-told")
	assert.ErrorContains(t, dealRunErr(t, "report", "--deal", dealID, "--reason", "13.7"), "--reason goes with --share dispute")
}

// A seller after a refund: the other side of the rules, with its payment legs.
func TestDisputeCopyOfASeller(t *testing.T) {
	h, check := buyerCheckedFor(t, paymentOffer, 6000, v1LnHash)
	payer := filepath.Join(t.TempDir(), "payer.json")
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--rail", "card", "--out", payer)
	h.seller.act(t)
	dealRun(t, "receive", payer)
	received := dealRun(t, "settle", "--deal", h.dealID, "--payment-ref-type", "ln.payment_hash", "--payment-ref", v1LnHash,
		"--received", "6000", "--receive-fee", "0", "--status", "settled", "--out", filepath.Join(t.TempDir(), "received.json"))
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1Intent), "--opening", writeJSON(t, v1Opening))
	cancel := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"cancel","amount_minor":6000,"terms":{"item":"lamp","price_minor":6000,"currency":"USD"}}`))
	refund := []string{"settle", "--deal", h.dealID, "--check", cancel["check_id"].(string), "--reverses", received["digest"].(string)}
	dealRun(t, append(refund, "--sent", "--payment-ref-type", "ln.payment_hash", "--payment-ref", strings.Repeat("71", 32))...)
	dealRun(t, append(refund, "--status", "settled", "--rail", "card", "--out", filepath.Join(t.TempDir(), "refund.json"))...)
	checkpointDeals(t)

	out := filepath.Join(t.TempDir(), "dispute.json")
	args := []string{"report", "--deal", h.dealID, "--share", "dispute", "--to", "Card issuer", "--reason", "13.6", "--bundle", out}
	shown := dealRun(t, args...)
	assert.Contains(t, shown["say"], "the other side of this deal.")
	assert.Contains(t, shown["say"], "a payment record")
	made := dealRun(t, append(args, "--confirm", shown["proposal_id"].(string))...)
	assert.Contains(t, made["say"], "The copy has been written to ")
	file, err := os.ReadFile(out)
	require.NoError(t, err)
	read, err := xdealv1.VerifyDisputeCopy(file, nil)
	require.NoError(t, err)
	assert.Equal(t, "merchant", read.Yes.Side)
	assert.True(t, read.Report.Report.Readiness.Rows[0].Disclosed)
	// Kept as the vector the Go, Python and Rust readers replay.
	if os.Getenv("EB_WRITE_DEAL_V1_VECTORS") == "1" {
		require.NoError(t, os.WriteFile(disputeWritten, file, 0o644))
	}
}

// The seller's opening names the buyer, who is never the reader; a name with
// an ampersand, a key, and a write that fails are each handled.
func TestDisputeCopyReaderAndRetry(t *testing.T) {
	dealID := paidByCard(t)
	dir := t.TempDir()
	args := func(change ...string) []string {
		return append([]string{"report", "--deal", dealID, "--share", "dispute", "--to", "Card & Co", "--reason", "13.7",
			"--bundle", filepath.Join(dir, "d.json")}, change...)
	}
	assert.ErrorContains(t, dealRunErr(t, args("--reader-key", "abc")...), "64 hex characters")
	key := strings.Repeat("e5", 32)
	shown := dealRun(t, args("--reader-key", key)...)
	assert.Contains(t, shown["say"], "Card & Co (key "+key+")")
	require.NoError(t, os.Chmod(dir, 0o500))
	confirm := args("--reader-key", key, "--confirm", shown["proposal_id"].(string))
	assert.ErrorContains(t, dealRunErr(t, confirm...), "cannot be written to")
	require.NoError(t, os.Chmod(dir, 0o700))
	dealRun(t, confirm...)
	raw, err := os.ReadFile(filepath.Join(dir, "d.json"))
	require.NoError(t, err)
	// Every point of the definition is there, one that does not arise included.
	read, err := xdealv1.VerifyDisputeCopy(raw, readinessDefinition(t))
	require.NoError(t, err)
	assert.Equal(t, xdealv1.RowSetMatched, read.RowSet)
	listed := dealRun(t, "disclosures", "--deal", dealID)
	assert.Contains(t, fmt.Sprint(listed), "dispute")
}

func readinessDefinition(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile("../../readiness/pack.json")
	require.NoError(t, err)
	return raw
}

// A kept proposal reads back as the same one, whatever its text holds, and a
// kept file that is not the copy shown is not written.
func TestDisputeProposalKeepsItsID(t *testing.T) {
	p := disputeProposal{DealID: "deal-1", Out: "/tmp/d.json", Reason: "13.7", Copy: []byte(`{"a":"Card & <Co>"}`)}
	id, err := p.id()
	require.NoError(t, err)
	raw, err := json.Marshal(p)
	require.NoError(t, err)
	var back disputeProposal
	require.NoError(t, json.Unmarshal(raw, &back))
	again, err := back.id()
	require.NoError(t, err)
	assert.Equal(t, id, again)
}

func TestDisputeCopyRefusesAnotherKeptFile(t *testing.T) {
	dealID := paidByCard(t)
	out := filepath.Join(t.TempDir(), "d.json")
	args := []string{"report", "--deal", dealID, "--share", "dispute", "--to", "Card issuer", "--reason", "13.7", "--bundle", out}
	id := dealRun(t, args...)["proposal_id"].(string)
	withSession(t, func(s *dealSession) {
		name, err := disputeFileName(s.p, dealID)
		require.NoError(t, err)
		raw, err := os.ReadFile(name)
		require.NoError(t, err)
		var p disputeProposal
		require.NoError(t, json.Unmarshal(raw, &p))
		p.Sealed = []byte(`{"extensions":{}}`)
		require.NoError(t, s.keepDisputeCopy(p))
	})
	assert.ErrorContains(t, dealRunErr(t, append(args, "--confirm", id)...), "what would be written is not what was shown")
	assert.NoFileExists(t, out)
}

// A yes given again after the copy was put on record, as after a write that
// was cut off, lists it once.
func TestDisputeCopyRetryIsRecordedOnce(t *testing.T) {
	dealID := paidByCard(t)
	out := filepath.Join(t.TempDir(), "d.json")
	args := []string{"report", "--deal", dealID, "--share", "dispute", "--to", "Card issuer", "--reason", "13.7", "--bundle", out}
	id := dealRun(t, args...)["proposal_id"].(string)
	var kept []byte
	var name string
	withSession(t, func(s *dealSession) {
		var err error
		name, err = disputeFileName(s.p, dealID)
		require.NoError(t, err)
	})
	raw, err := os.ReadFile(name)
	require.NoError(t, err)
	dealRun(t, append(args, "--confirm", id)...)
	first, err := os.ReadFile(out)
	require.NoError(t, err)
	// As if the process had stopped before the file was written: the proposal
	// is still there with the sealed copy, and the file is not.
	var p disputeProposal
	require.NoError(t, json.Unmarshal(raw, &p))
	p.Sealed = first[:len(first)-1]
	kept, err = json.Marshal(p)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(name, kept, 0o600))
	require.NoError(t, os.Remove(out))
	dealRun(t, append(args, "--confirm", id)...)
	again, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Equal(t, string(first), string(again))
	assert.Len(t, dealRun(t, "disclosures", "--deal", dealID)["disclosures"], 1)
}

// A copy that would carry a tracking number is made only after the person
// agreed to it, at the proposal and at the yes.
func TestDisputeCopyAsksBeforeATrackingNumber(t *testing.T) {
	dealID := paidByCard(t)
	dealRun(t, "note", "--deal", dealID, "--kind", "message", "--input", writeJSON(t, `{"from":"user","text":"it is unused"}`))
	// The return states a row, so a row of the report relies on it
	// and it travels with the copy.
	dealRun(t, "perform", "--deal", dealID, "--act", "return_unused", "--observed", "carrier_scan", "--statement", "paid_as_agreed=cannot_tell",
		"--carrier", "Post", "--tracking", "R123", "--confirm", "--out", filepath.Join(t.TempDir(), "return.json"))
	checkpointDeals(t)
	out := filepath.Join(t.TempDir(), "d.json")
	args := []string{"report", "--deal", dealID, "--share", "dispute", "--to", "Card issuer", "--reason", "13.7", "--bundle", out}
	assert.ErrorContains(t, dealRunErr(t, args...), trackingNotShared)
	agreed := append(args, "--include-tracking-numbers")
	id := dealRun(t, agreed...)["proposal_id"].(string)
	assert.ErrorContains(t, dealRunErr(t, append(args, "--confirm", id)...), trackingNotShared)
	assert.NoFileExists(t, out)
	dealRun(t, append(agreed, "--confirm", id)...)
	assert.FileExists(t, out)
}

// The kept proposals are never the destination, and a record added after the
// proposal, checkpointed here or not, needs a new yes.
func TestDisputeCopyKeepsTheProposalApartAndAsksAgain(t *testing.T) {
	dealID := paidByCard(t)
	args := []string{"report", "--deal", dealID, "--share", "dispute", "--to", "Card issuer", "--reason", "13.7", "--bundle"}
	out := filepath.Join(t.TempDir(), "d.json")
	id := dealRun(t, append(args, out)...)["proposal_id"].(string)
	var kept string
	withSession(t, func(s *dealSession) {
		var err error
		kept, err = disputeFileName(s.p, dealID)
		require.NoError(t, err)
	})
	assert.ErrorContains(t, dealRunErr(t, append(args, filepath.Join(filepath.Dir(kept), "x.json"))...), "among the kept proposals")
	// Another spelling of the same directory, where the file system has one.
	other := filepath.Join(filepath.Dir(filepath.Dir(kept)), strings.ToUpper(filepath.Base(filepath.Dir(kept))))
	if _, err := os.Stat(other); err == nil {
		assert.ErrorContains(t, dealRunErr(t, append(args, filepath.Join(other, "x.json"))...), "among the kept proposals")
	}
	dealRun(t, "statement", "--deal", dealID, "--statement", "paid_as_agreed=cannot_tell", "--out", filepath.Join(t.TempDir(), "s.json"))
	assert.ErrorContains(t, dealRunErr(t, append(args, out, "--confirm", id)...), "what would be written is not what was shown")
	assert.NoFileExists(t, out)
}

// A book past its checkpoint gets one here where nobody is sent it, as for
// any other copy (actionstate#4560).
func TestDisputeCopyMakesItsOwnCheckpoint(t *testing.T) {
	dealID := paidByCard(t)
	dealRun(t, "statement", "--deal", dealID, "--statement", "paid_as_agreed=cannot_tell", "--out", filepath.Join(t.TempDir(), "s.json"))
	out := filepath.Join(t.TempDir(), "d.json")
	args := []string{"report", "--deal", dealID, "--share", "dispute", "--to", "Card issuer", "--reason", "13.7", "--bundle", out}
	assert.Error(t, dealRunErr(t, append(args, "--read-only")...), "--read-only makes no checkpoint and keeps no proposal")
	proposed := dealRun(t, args...)
	assert.Equal(t, true, proposed["checkpoint_made"])
	assert.NotNil(t, proposed["witnessed"])
	written := dealRun(t, append(args, "--confirm", proposed["proposal_id"].(string))...)
	assert.NotNil(t, written["witnessed"])
	assert.Nil(t, written["checkpoint_made"], "the yes is to the book as it was shown")
	assert.FileExists(t, out)
}

// A copy already written is never reported as failed because its witness
// answer could not be looked up.
func TestDisputeCopySaysUnknownWhereTheLookupFails(t *testing.T) {
	dealID := paidByCard(t)
	withSession(t, func(s *dealSession) {
		var out bytes.Buffer
		c := &cobra.Command{}
		c.SetOut(&out)
		c.SetContext(context.Background())
		err := s.sayDisputeCopy(c, disputeSaid{DealID: dealID, Bundle: "d.json"},
			disputeProposal{DealID: "no-such-deal", Report: json.RawMessage(`{}`)}, noCheckpoint,
			func(cli.Wording) string { return "written" })
		require.NoError(t, err)
		assert.Contains(t, out.String(), `"unknown"`)
		assert.Contains(t, out.String(), "d.json")
	})
}

// The other side is refused as the reader by any name or key held for them.
func TestDisputeReaderIsNotTheOtherSide(t *testing.T) {
	key := strings.Repeat("e5", 32)
	for _, reader := range []xdealv1.DisputeReader{{Name: "amy"}, {Name: "Alder"}, {Name: "Card issuer", Key: key}} {
		err := checkDisputeReader(reader, &xdealv1.AgreeBody{Role: xdealv1.RoleSeller}, []string{"Amy", "Alder"}, []string{key}, nil)
		assert.ErrorContains(t, err, "not for the other party", "%v", reader)
	}
	require.NoError(t, checkDisputeReader(xdealv1.DisputeReader{Name: "Card issuer"}, &xdealv1.AgreeBody{Role: xdealv1.RoleSeller}, []string{"Amy", ""}, nil, nil))
}

// The copy the writer wrote is kept as a vector: every reader reads it.
func TestDisputeCopyWrittenVector(t *testing.T) {
	file, err := os.ReadFile(disputeWritten)
	require.NoError(t, err)
	read, err := xdealv1.VerifyDisputeCopy(file, nil)
	require.NoError(t, err)
	assert.Equal(t, "merchant", read.Yes.Side)
}
