// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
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
				assert.Contains(t, first["say"], "Nothing was sent to anyone. No witness has seen these records")
				assert.NotContains(t, second, "checkpoint_made")
				for _, out := range []map[string]any{first, second} {
					assert.Equal(t, map[string]any{"status": "none_held"}, out["witnessed"])
					assert.Contains(t, out["say"], "No witness has seen these records")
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
	assert.Equal(t, "none_held", witnessedStatus(dealRun(t, "report", "--deal", dealID)))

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
		got := dealRun(t, command, "--deal", dealID)["witnessed"].(map[string]any)
		assert.Equal(t, "withheld", got["status"])
		assert.Equal(t, "a witness receipt verifies but carries no time", got["reason"])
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
		assert.Contains(t, out["say"], "I couldn't read whether a witness has seen", args)
	}
	assert.FileExists(t, page)
}
