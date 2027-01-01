// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// bookCheckpoints is how many checkpoints the deal's own book has.
func bookCheckpoints(t *testing.T, dealID string) (n int) {
	t.Helper()
	withSession(t, func(s *dealSession) {
		d, err := s.v1DealOf(t.Context(), dealID)
		require.NoError(t, err)
		book, err := s.shelf.Open(t.Context(), d.OwnLogID)
		require.NoError(t, err)
		held, err := book.Checkpoints(t.Context())
		require.NoError(t, err)
		n = len(held)
	})
	return n
}

func say(t *testing.T, dealID string) {
	t.Helper()
	dealRun(t, "statement", "--deal", dealID, "--statement", "paid_as_agreed=met", "--out", filepath.Join(t.TempDir(), "s.json"))
}

func witnessedStatus(out map[string]any) any { return out["witnessed"].(map[string]any)["status"] }

// One `deal report`, and one `deal settlement`, right after a step is enough,
// whoever the profile sends to: the checkpoint is made here, no one is
// contacted, no tick is cut, and the answer says that no witness has seen it.
// A second one makes no further checkpoint (actionstate#4585).
func TestOneReportIsEnoughWhoeverTheProfileSendsTo(t *testing.T) {
	setups := map[string]func(t *testing.T) (setUp func(), contacts func() int64){
		"nobody": func(*testing.T) (func(), func() int64) { return func() {}, func() int64 { return 0 } },
		"a witness, no schedule": func(t *testing.T) (func(), func() int64) {
			endpoint, connections := countingWitness(t)
			return func() { witnessThisProfile(t, endpoint) }, connections.Load
		},
		"a running schedule": func(t *testing.T) (func(), func() int64) {
			endpoint, connections := countingWitness(t)
			return func() { witnessThisProfile(t, endpoint); scheduleSent(t, time.Minute) }, connections.Load
		},
		"a host": func(t *testing.T) (func(), func() int64) {
			key, requests := hostWitness(t)
			return func() {
				hostDir := filepath.Join(t.TempDir(), "host")
				out, err := invoke(t, "", "deal", "host", "init", "--dir", hostDir, "--witness-url", hostTestWitness, "--witness-key", hex.EncodeToString(key))
				require.NoError(t, err, out)
				dealRun(t, "host", "join", "--host-dir", hostDir, "--accept-witness", hostTestWitness)
			}, requests.Load
		},
	}
	outputs := map[string]func(dir string) []string{
		"report":          func(string) []string { return []string{"report"} },
		"report --out":    func(dir string) []string { return []string{"report", "--out", filepath.Join(dir, "r.json")} },
		"report --bundle": func(dir string) []string { return []string{"report", "--bundle", filepath.Join(dir, "b.json")} },
		"report --html":   func(dir string) []string { return []string{"report", "--html", filepath.Join(dir, "p.html")} },
		"report --share": func(dir string) []string {
			return []string{"report", "--share", "counterparty", "--to", "the seller", "--bundle", filepath.Join(dir, "c.json")}
		},
		"settlement": func(string) []string { return []string{"settlement"} },
	}
	for name, setup := range setups {
		for command, args := range outputs {
			t.Run(name+"/"+command, func(t *testing.T) {
				setUp, contacts := setup(t)
				dealID := noLayerAgreedWith(t, func(o string) string { return o }, setUp)
				say(t, dealID)
				before, ticks, sent := bookCheckpoints(t, dealID), cadenceTicks(t), contacts()
				run := func() map[string]any {
					a := args(t.TempDir())
					return dealRun(t, append([]string{a[0], "--deal", dealID}, a[1:]...)...)
				}
				first, second := run(), run()
				assert.Equal(t, true, first["checkpoint_made"])
				assert.Contains(t, first["say"], "Nothing was sent to anyone. No witness has signed for these records")
				assert.NotContains(t, second, "checkpoint_made")
				for _, out := range []map[string]any{first, second} {
					assert.Equal(t, map[string]any{"status": "none_held"}, out["witnessed"])
					assert.Contains(t, out["say"], "No witness has signed for these records")
				}
				assert.Equal(t, before+1, bookCheckpoints(t, dealID))
				assert.Equal(t, ticks, cadenceTicks(t))
				assert.Equal(t, sent, contacts())
			})
		}
	}
}

// A send that comes later covers the checkpoint the report made: the next
// report says so by its proof, and says when the receipt can't be relied on.
// The first report's answer was given for good.
func TestALaterSendIsReadFromItsProof(t *testing.T) {
	endpoint, _ := countingWitness(t)
	public, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	var p cli.Profile
	dealID := noLayerAgreedWith(t, func(o string) string { return o }, func() {
		p, err = cli.LoadProfile("deal")
		require.NoError(t, err)
		p.Checkpoint.Endpoint, p.Checkpoint.PublicKey = endpoint, hex.EncodeToString(public)
		require.NoError(t, cli.SaveProfile(p, true))
		scheduleSent(t, time.Minute)
	})
	say(t, dealID)
	first := filepath.Join(t.TempDir(), "first.html")
	assert.Equal(t, "none_held", witnessedStatus(dealRun(t, "report", "--deal", dealID, "--html", first)))
	written, err := os.ReadFile(first)
	require.NoError(t, err)
	assert.NotEqual(t, "verified", witnessedStatusOf(t, written)["status"])

	clockAt(t, cli.Clock().Add(7*time.Minute))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	assert.Equal(t, "none_held", witnessedStatus(dealRun(t, "report", "--deal", dealID)), "a stamp without a receipt is no witness")
	at := cli.Clock().Truncate(time.Second)
	deliverAt(t, p, cadenceSize(t, p), key, at)
	for _, args := range [][]string{{"report", "--deal", dealID}, {"report", "--deal", dealID, "--read-only"}, {"settlement", "--deal", dealID}} {
		out := dealRun(t, args...)
		got := out["witnessed"].(map[string]any)
		assert.Equal(t, "verified", got["status"], "%v", got)
		assert.Equal(t, at.UTC().Format(time.RFC3339), got["at"])
		assert.NotContains(t, out, "say")
	}

	again, err := os.ReadFile(first)
	require.NoError(t, err)
	assert.Equal(t, string(written), string(again), "the first page stays as it was")
	later := filepath.Join(t.TempDir(), "later.html")
	dealRun(t, "report", "--deal", dealID, "--html", later)
	now, err := os.ReadFile(later)
	require.NoError(t, err)
	assert.Equal(t, "verified", witnessedStatusOf(t, now)["status"])

	unpinned := p
	unpinned.Checkpoint.Endpoint, unpinned.Checkpoint.PublicKey = "", ""
	require.NoError(t, cli.SaveProfile(unpinned, true))
	out := dealRun(t, "report", "--deal", dealID)
	assert.Equal(t, "withheld", witnessedStatus(out))
	assert.Contains(t, out["say"], "I couldn't check it")

	other, _, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	changed := p
	changed.Checkpoint.PublicKey = hex.EncodeToString(other)
	require.NoError(t, cli.SaveProfile(changed, true))
	out = dealRun(t, "report", "--deal", dealID)
	assert.Equal(t, "failed", witnessedStatus(out))
	assert.Contains(t, out["say"], "doesn't check out")

	require.NoError(t, cli.SaveProfile(p, true))
	dealRun(t, "statement", "--deal", dealID, "--statement", "paid_as_agreed=not_met", "--out", filepath.Join(t.TempDir(), "s.json"))
	grown := dealRun(t, "report", "--deal", dealID)
	assert.Equal(t, true, grown["checkpoint_made"])
	assert.Equal(t, "none_held", witnessedStatus(grown), "the book grew past what the witness saw")
}

// A receipt that verifies and states no time, and one over a host's checkpoint,
// read as verify reads them.
func TestAReceiptWithoutATimeIsNotCalledWitnessed(t *testing.T) {
	endpoint, _ := countingWitness(t)
	public, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	var p cli.Profile
	dealID := noLayerAgreedWith(t, func(o string) string { return o }, func() {
		p, err = cli.LoadProfile("deal")
		require.NoError(t, err)
		p.Checkpoint.Endpoint, p.Checkpoint.PublicKey = endpoint, hex.EncodeToString(public)
		require.NoError(t, cli.SaveProfile(p, true))
		scheduleSent(t, time.Minute)
	})
	clockAt(t, cli.Clock().Add(7*time.Minute))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	deliver(t, p, cadenceSize(t, p), key)
	for _, command := range []string{"report", "settlement"} {
		out := dealRun(t, command, "--deal", dealID)
		got := out["witnessed"].(map[string]any)
		assert.Equal(t, "withheld", got["status"])
		assert.Equal(t, "a witness receipt verifies but carries no time", got["reason"])
		assert.Contains(t, out["say"], "A witness has signed for these records, but its answer gives no time")
		assert.NotContains(t, got, "at")
	}
}

// What can't be read about a witness never stops a report: it says so. A
// witness directory the caller names and that does not read is refused.
func TestAnUnreadableWitnessNeverStopsAReport(t *testing.T) {
	dealID := noLayerAgreedWith(t, func(o string) string { return o }, func() {})
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	dir, err := profileDir(p)
	require.NoError(t, err)
	bad := filepath.Join(t.TempDir(), "witnesses.json")
	require.NoError(t, os.WriteFile(bad, []byte("not json"), 0o600))
	assert.Contains(t, v1Err(t, "report", "--deal", dealID, "--html", filepath.Join(t.TempDir(), "p.html"), "--witness-directory", bad), "is not a witness directory")

	require.NoError(t, os.WriteFile(filepath.Join(dir, hostMemberFile), []byte("not json"), 0o600))
	page := filepath.Join(t.TempDir(), "p.html")
	for _, args := range [][]string{{"report", "--read-only"}, {"report", "--html", page}, {"settlement"}} {
		stdout, err := invoke(t, "", append([]string{"--profile", "deal", "deal", args[0], "--deal", dealID}, args[1:]...)...)
		require.NoError(t, err)
		if i := strings.Index(stdout, "{"); i > 0 {
			assert.Contains(t, stdout[:i], "witness check was skipped")
			stdout = stdout[i:]
		}
		var out map[string]any
		require.NoError(t, json.Unmarshal([]byte(stdout), &out), stdout)
		assert.Equal(t, "unknown", witnessedStatus(out), args)
		assert.Contains(t, out["say"], "I couldn't read whether a witness has signed", args)
	}
	assert.FileExists(t, page)
}

// A report's checkpoint disturbs no send: with a host's request still
// unanswered, and the book growing between two reports, the later ticks go
// out, the host takes them, and the report reads what its receipt covers.
func TestAHostMembersReportsDisturbNoSend(t *testing.T) {
	for name, grows := range map[string]bool{"unchanged": false, "grown in between": true} {
		t.Run(name, func(t *testing.T) { hostMemberReports(t, grows) })
	}
}

func hostMemberReports(t *testing.T, grows bool) {
	t.Helper()
	key, requests := hostWitness(t)
	dealID := noLayerAgreedWith(t, func(o string) string { return o }, func() {
		hostDir := filepath.Join(t.TempDir(), "host")
		out, err := invoke(t, "", "deal", "host", "init", "--dir", hostDir, "--witness-url", hostTestWitness, "--witness-key", hex.EncodeToString(key))
		require.NoError(t, err, out)
		dealRun(t, "host", "join", "--host-dir", hostDir, "--accept-witness", hostTestWitness)
	})
	now := clockAt(t, cli.Clock())
	answer := dealSendToHostWitness
	refused := 0
	dealSendToHostWitness = func(context.Context, hostSettings, []byte) (evidencebook.WitnessReceipt, error) {
		refused++
		return evidencebook.WitnessReceipt{}, errors.New("the witness is away")
	}
	say(t, dealID)
	assert.Equal(t, true, dealRun(t, "report", "--deal", dealID)["checkpoint_made"])
	*now = now.Add(7 * time.Minute)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	require.Positive(t, refused, "a request is outstanding")
	if grows {
		dealRun(t, "statement", "--deal", dealID, "--statement", "paid_as_agreed=not_met", "--out", filepath.Join(t.TempDir(), "s.json"))
	}
	second := dealRun(t, "report", "--deal", dealID)
	assert.Equal(t, grows, second["checkpoint_made"] == true)
	assert.Equal(t, "none_held", witnessedStatus(second))

	dealSendToHostWitness = answer
	for range 3 { // the host's own retries and interval
		*now = now.Add(70 * time.Minute)
		dealRun(t, "tick")
	}
	require.Positive(t, requests.Load())
	for _, command := range []string{"report", "settlement"} {
		out := dealRun(t, command, "--deal", dealID)
		assert.NotContains(t, out, "checkpoint_made")
		got := out["witnessed"].(map[string]any)
		assert.Equal(t, "verified", got["status"], "%v", got)
		assert.Equal(t, "host log", got["via"])
	}
	withSession(t, func(s *dealSession) {
		cad, err := s.requireMigrated(t.Context())
		require.NoError(t, err)
		d, err := s.v1DealOf(t.Context(), dealID)
		require.NoError(t, err)
		evidence, err := cad.BookEvidence(t.Context(), d.OwnAgreementID, 0)
		require.NoError(t, err)
		require.NotEmpty(t, evidence.Facts)
		for _, fact := range evidence.Facts {
			_, err := evidencebook.VerifyStampProof(fact.Proof)
			assert.NoError(t, err)
		}
	})
}

// Two stamps before the host sends: the receipt covers the first one through
// the later one, and the answer says that its time bounds only the entries up
// to it.
func TestAHostsReceiptThroughALaterStampSaysWhatItCovers(t *testing.T) {
	key, requests := hostWitness(t)
	dealID := noLayerAgreedWith(t, func(o string) string { return o }, func() {
		hostDir := filepath.Join(t.TempDir(), "host")
		out, err := invoke(t, "", "deal", "host", "init", "--dir", hostDir, "--witness-url", hostTestWitness, "--witness-key", hex.EncodeToString(key), "--interval", "1h", "--jitter", "1m")
		require.NoError(t, err, out)
		dealRun(t, "host", "join", "--host-dir", hostDir, "--accept-witness", hostTestWitness)
	})
	now := clockAt(t, cli.Clock().Add(7*time.Minute))
	dealRun(t, "tick", "--now")
	sent := requests.Load()
	require.Positive(t, sent)
	say(t, dealID)
	assert.Equal(t, "none_held", witnessedStatus(dealRun(t, "report", "--deal", dealID)))
	for range 2 {
		*now = now.Add(7 * time.Minute)
		require.Equal(t, "ticked", dealRun(t, "tick", "--wait-up-to", "1s")["state"])
	}
	require.Equal(t, sent, requests.Load(), "the host isn't due yet")
	*now = now.Add(70 * time.Minute)
	dealRun(t, "tick", "--wait-up-to", "1s")
	require.Greater(t, requests.Load(), sent)
	for _, command := range []string{"report", "settlement"} {
		got := dealRun(t, command, "--deal", dealID)["witnessed"].(map[string]any)
		assert.Equal(t, "verified", got["status"], "%v", got)
		assert.Contains(t, got["at_bounds"], "the log entries up to this checkpoint")
	}
}

// A proof that reads and does not verify is a failed one; one that can't be
// read is not known.
func TestAProofThatDoesNotVerifyIsNotOneThatCannotBeRead(t *testing.T) {
	assert.Equal(t, "failed", witnessedReadError(errors.Join(errStampProofFails, evidencebook.ErrInvalid))["status"])
	assert.Equal(t, "unknown", witnessedReadError(os.ErrPermission)["status"])
}
