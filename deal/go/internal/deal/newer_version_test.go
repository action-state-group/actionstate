// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newerStore is a two-sided deal whose last step is a note a newer version
// would have left: its record is what the step was sealed under, changed by
// change.
func newerStore(t *testing.T, change func(body map[string]any)) (h *handshakeV1) {
	t.Helper()
	h, _ = checkedStore(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "evidence", "--input", writeJSON(t, `{"about":"a note"}`),
		"--object", writeFile(t, "o.txt", []byte("a paper")), "--object-type", "order.confirmation")
	db := openWritableDB(t)
	var n int
	var digest string
	require.NoError(t, db.QueryRow(`SELECT n, record_digest FROM deal_v1_events WHERE deal_id=? ORDER BY n DESC LIMIT 1`, h.dealID).Scan(&n, &digest))
	var content []byte
	require.NoError(t, db.QueryRow(`SELECT content_bytes FROM capsule_store_artifacts WHERE name LIKE 'payload%' AND instr(CAST(content_bytes AS TEXT),'order.confirmation')>0`).Scan(&content))
	var record map[string]any
	require.NoError(t, json.Unmarshal(content, &record))
	change(record["body"].(map[string]any))
	raw, err := json.Marshal(record)
	require.NoError(t, err)
	sealed, err := dealprofile.Digest(json.RawMessage(raw))
	require.NoError(t, err)
	execStore(t, `UPDATE deal_v1_events SET record_digest=?, payload=? WHERE deal_id=? AND n=?`, sealed, raw, h.dealID, n)
	return h
}

// payAfter asserts the next payment check gives no verdict and returns what it
// says.
func payAfter(t *testing.T, dealID string) string {
	t.Helper()
	before := sendCount(t)
	out, err := invoke(t, "", "--profile", "deal", "deal", "check", "--deal", dealID, "--input", writeJSON(t, storedPay()))
	require.Error(t, err, "%s", out)
	assert.NotContains(t, out, `"verdict":"pass"`)
	assert.Equal(t, before, sendCount(t))
	return cli.SafeError(err)
}

// A record with a member this version does not know, under its own digest, is
// said to be from a newer version, and the payment holds (actionstate#4506).
func TestARecordFromANewerVersionSaysSoAndHoldsThePayment(t *testing.T) {
	h := newerStore(t, func(body map[string]any) { body["signature_unchecked"] = true })
	msg := payAfter(t, h.dealID)
	assert.Contains(t, msg, "The record still matches its seal, so it was probably made with a newer version. Update capsulectl and its plugins")
	assert.Contains(t, msg, "signature_unchecked")
	assert.NotContains(t, msg, "no longer match what was sealed")
	assert.True(t, strings.HasSuffix(msg, "Nothing was paid or recorded by this."), "%s", msg)
	assert.True(t, strings.HasPrefix(msg, "This version can't read record "), "%s", msg)
}

// An edited record keeps today's words: a changed value of a known member, and
// a record that is not the one the digest names.
func TestAnEditedRecordKeepsItsWords(t *testing.T) {
	h := newerStore(t, func(body map[string]any) { body["source"] = "user" })
	assert.Contains(t, payAfter(t, h.dealID), "no longer match what was sealed")
}

// The sentence's last words hold for every command that shows it: none of them
// writes a step or a record.
func TestNoCommandThatSaysNewerVersionRecordsAnything(t *testing.T) {
	h := newerStore(t, func(body map[string]any) { body["signature_unchecked"] = true })
	db := openWritableDB(t)
	stored := func() (steps, records int) {
		require.NoError(t, db.QueryRow(`SELECT count(*) FROM deal_v1_events`).Scan(&steps))
		require.NoError(t, db.QueryRow(`SELECT count(*) FROM capsule_store_artifacts`).Scan(&records))
		return
	}
	check := strings.Repeat("a", 64)
	sends := sendCount(t)
	for _, args := range [][]string{
		{"check", "--deal", h.dealID, "--input", writeJSON(t, storedPay())},
		{"settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash"},
		{"note", "--deal", h.dealID, "--kind", "approval", "--check", check, "--choice", "proceed", "--said", "yes"},
		{"agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(t.TempDir(), "again.json")},
	} {
		steps, records := stored()
		out, err := invoke(t, "", append([]string{"--profile", "deal", "deal"}, args...)...)
		require.Error(t, err, "%v: %s", args[0], out)
		assert.Contains(t, cli.SafeError(err), "probably made with a newer version", "%v", args[0])
		after, afterRecords := stored()
		assert.Equal(t, []int{steps, records}, []int{after, afterRecords}, "%v wrote", args[0])
	}
	assert.Equal(t, sends, sendCount(t), "nothing was sent")
}

func TestNewerMembersNeedTheSealedBytes(t *testing.T) {
	h := newerStore(t, func(body map[string]any) { body["signature_unchecked"] = true })
	db := openWritableDB(t)
	var raw []byte
	var digest string
	require.NoError(t, db.QueryRow(`SELECT payload, record_digest FROM deal_v1_events WHERE deal_id=? ORDER BY n DESC LIMIT 1`, h.dealID).Scan(&raw, &digest))
	assert.Equal(t, []string{"signature_unchecked"}, newerMembers(raw, digest))
	assert.Nil(t, newerMembers(raw, "00"))
	assert.Nil(t, newerMembers([]byte("{"), digest))
}

// The same of an x-deal-v0 record.
func TestNewerMembersOfAnXDealV0Record(t *testing.T) {
	raw, err := os.ReadFile("../../dealprofile/x-deal-v0/fixtures/positive/04-evidence.json")
	require.NoError(t, err)
	var fixture struct{ Record map[string]any }
	require.NoError(t, json.Unmarshal(raw, &fixture))
	record := fixture.Record
	sealed := func() ([]byte, string) {
		out, err := json.Marshal(record)
		require.NoError(t, err)
		digest, err := dealprofile.Digest(json.RawMessage(out))
		require.NoError(t, err)
		return out, digest
	}
	assert.Empty(t, newerMembers(sealed()))
	record["body"].(map[string]any)["signature_unchecked"] = true
	assert.Equal(t, []string{"signature_unchecked"}, newerMembers(sealed()))
	record["body"].(map[string]any)["source"] = 7
	assert.Empty(t, newerMembers(sealed()), "a second fault is not a newer version's")
}

// A payment already handed over keeps its reference in the refusal, as a
// changed record's refusal does.
func TestANewerVersionRefusalRepeatsThePaymentReference(t *testing.T) {
	h := newerStore(t, func(body map[string]any) { body["signature_unchecked"] = true })
	reference := strings.Repeat("b", 64)
	out, err := invoke(t, "", "--profile", "deal", "deal", "settle", "--deal", h.dealID, "--check", strings.Repeat("a", 64),
		"--status", "settled", "--payment-ref-type", "ln.payment_hash", "--payment-ref", reference, "--out", filepath.Join(t.TempDir(), "sent.json"))
	require.Error(t, err, "%s", out)
	assert.Contains(t, cli.SafeError(err), "probably made with a newer version")
	assert.True(t, strings.HasSuffix(cli.SafeError(err), " Payment reference: "+reference+"."), "%s", cli.SafeError(err))
}
