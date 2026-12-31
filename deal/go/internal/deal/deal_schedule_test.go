// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func witnessThisProfile(t *testing.T, endpoint string) {
	t.Helper()
	public, _, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	p.Checkpoint.Endpoint, p.Checkpoint.PublicKey = endpoint, hex.EncodeToString(public)
	require.NoError(t, cli.SaveProfile(p, true))
}

func scheduleSent(t *testing.T, ago time.Duration) {
	t.Helper()
	withSession(t, func(s *dealSession) {
		require.NoError(t, s.recordScheduledSend(t.Context(), cli.Clock().Add(-ago)))
	})
}

func cadenceTicks(t *testing.T) (n uint64) {
	t.Helper()
	withSession(t, func(s *dealSession) {
		last, ok, err := s.newestTick(t.Context())
		require.NoError(t, err)
		if ok {
			n = last.N
		}
	})
	return n
}

func running(t *testing.T, at time.Time) (yes bool) {
	t.Helper()
	withSession(t, func(s *dealSession) { yes = s.scheduleRunning(t.Context(), at) })
	return yes
}

// With the schedule running, a shop purchase and opening its receipt cut no
// tick and contact no one, and the receipt is made at once (actionstate#2033).
func TestAPurchaseWhileTheScheduleRunsSendsNothing(t *testing.T) {
	endpoint, connections := countingWitness(t)
	var before uint64
	dealID := noLayerAgreedWith(t, func(o string) string { return o }, func() {
		witnessThisProfile(t, endpoint)
		scheduleSent(t, time.Minute)
		before = cadenceTicks(t)
	})
	assert.Equal(t, before, cadenceTicks(t), "agreeing cut no tick")

	// A real payment, so the deal's own book grows after its last checkpoint.
	check := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+v1LnHash+`"`)))
	require.Equal(t, "pass", check["verdict"], "%v", check)
	id := check["check_id"].(string)
	dealRun(t, "settle", "--deal", dealID, "--check", id, "--sent", "--payment-ref-type", "ln.payment_hash")
	dealRun(t, "settle", "--deal", dealID, "--check", id, "--status", "settled", "--out", filepath.Join(t.TempDir(), "paid.json"))
	out := dealRun(t, "tick", "--unless-scheduled")
	assert.Equal(t, "scheduled", out["state"], "%v", out)
	assert.Equal(t, false, out["witnessed"])
	dealRun(t, "report", "--deal", dealID, "--html", filepath.Join(t.TempDir(), "receipt.html"))
	assert.Equal(t, before, cadenceTicks(t))
	assert.Zero(t, connections.Load(), "no one was contacted")
}

// With no schedule, or one that stopped, the send is immediate; a stamp on
// demand never makes the schedule look as if it runs.
func TestAPurchaseWithNoRunningScheduleStampsAtOnce(t *testing.T) {
	for name, set := range map[string]func(*testing.T){
		"never sent": func(*testing.T) {},
		"stopped":    func(t *testing.T) { scheduleSent(t, time.Hour) },
	} {
		t.Run(name, func(t *testing.T) {
			endpoint, _ := countingWitness(t)
			dealID := noLayerAgreedWith(t, func(o string) string { return o }, func() {
				witnessThisProfile(t, endpoint)
				set(t)
			})
			require.NotEmpty(t, dealID)
			agreed := cadenceTicks(t)
			assert.NotZero(t, agreed, "agreeing stamped")
			dealRun(t, "note", "--deal", dealID, "--kind", "evidence", "--input", writeJSON(t, `{"about":"the delivery","source":"agent"}`))
			out := dealRun(t, "tick", "--unless-scheduled")
			assert.Equal(t, true, out["stamped_on_demand"], "%v", out)
			assert.Greater(t, cadenceTicks(t), agreed)
			assert.False(t, running(t, cli.Clock()))
		})
	}
}

// A two-sided agreement keeps its stamp: the other side's first act waits on it.
func TestATwoSidedAgreementStillStampsWhileTheScheduleRuns(t *testing.T) {
	h := newHandshakeV1With(t, offerTo, func() { scheduleSent(t, time.Minute) })
	assert.NotNil(t, readPush(t, h.sellerAgree).StampProof)
}

// Only a tick the schedule made (--wait-up-to) and the witness was sent marks
// the schedule running.
func TestAScheduledSendMarksTheScheduleRunning(t *testing.T) {
	endpoint, _ := countingWitness(t)
	noLayerAgreedWith(t, func(o string) string { return o }, func() {
		witnessThisProfile(t, endpoint)
		canaryWitness(t, takeAll)
	})
	assert.False(t, running(t, cli.Clock()), "the agreement's stamp is no scheduled send")
	later := cli.Clock().Add(10 * time.Minute)
	clockAt(t, later)
	dealRun(t, "tick", "--wait-up-to", "1s")
	assert.True(t, running(t, later))
}

// Drawing a receipt contacts no one, with or without a schedule; the verb a
// host runs before drawing it is what sends when no schedule runs.
func TestDrawingAReceiptContactsNoOne(t *testing.T) {
	endpoint, connections := countingWitness(t)
	dealID := noLayerAgreedWith(t, func(o string) string { return o }, func() { witnessThisProfile(t, endpoint) })
	after := connections.Load()
	dealRun(t, "report", "--deal", dealID, "--html", filepath.Join(t.TempDir(), "receipt.html"))
	assert.Equal(t, after, connections.Load())
	dealRun(t, "tick", "--unless-scheduled")
	assert.Greater(t, connections.Load(), after, "no schedule: the verb sends at once")
	// Opening the same receipt again, with nothing new, sends nothing.
	sent := connections.Load()
	dealRun(t, "report", "--deal", dealID, "--html", filepath.Join(t.TempDir(), "again.html"))
	assert.Equal(t, sent, connections.Load())
}

// Agreeing only stamps on this computer: a member of a host asks it nothing
// (actionstate#2033).
func TestAHostMembersAgreementContactsNoOne(t *testing.T) {
	witnessKey, requests := hostWitness(t)
	noLayerAgreedWith(t, func(o string) string { return o }, func() {
		hostDir := filepath.Join(t.TempDir(), "host")
		out, err := invoke(t, "", "deal", "host", "init", "--dir", hostDir, "--witness-url", hostTestWitness, "--witness-key", hex.EncodeToString(witnessKey))
		require.NoError(t, err, out)
		dealRun(t, "host", "join", "--host-dir", hostDir, "--accept-witness", hostTestWitness)
	})
	assert.Zero(t, requests.Load())
}

// A ruling only stamps on this computer (actionstate#2033).
func TestARulingContactsNoOne(t *testing.T) {
	endpoint, connections := countingWitness(t)
	h, adj := adjudicatedDeal(t)
	dispute := filepath.Join(t.TempDir(), "dispute.json")
	h.buyer.act(t)
	dealRun(t, "dispute", "--deal", h.dealID, "--row", "paid_as_agreed", "--out", dispute)
	buyerCopy := adjudicatorCopy(t, h.buyer, h.dealID)
	sellerCopy := adjudicatorCopy(t, h.seller, h.dealID)
	adj.act(t)
	witnessThisProfile(t, endpoint)
	before := connections.Load()
	dealRun(t, "ruling", "--deal", h.dealID, "--row", "paid_as_agreed", "--value", "met", "--against", "seller", "--offer", h.offerFile, "--final",
		"--dispute", dispute, "--copy", buyerCopy, "--copy", sellerCopy, "--out", filepath.Join(t.TempDir(), "ruling.json"))
	assert.Equal(t, before, connections.Load())
	dealRun(t, "tick", "--now")
	assert.Greater(t, connections.Load(), before, "the tick is what sends")
}

// A quiet purchase reads "scheduled" until the schedule's next send, and
// "witnessed" once the witness has taken it (actionstate#2033).
func TestAQuietPurchaseIsWitnessedByTheNextScheduledSend(t *testing.T) {
	endpoint, connections := countingWitness(t)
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
	require.Equal(t, "scheduled", dealRun(t, "tick", "--unless-scheduled")["state"])
	state := func() any { return checkpointStatusOf(t, dealID)["witness"].(map[string]any)["state"] }
	assert.Equal(t, "scheduled", state())
	assert.Zero(t, connections.Load())

	clockAt(t, cli.Clock().Add(7*time.Minute))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	deliver(t, p, cadenceSize(t, p), key)
	assert.Equal(t, "witnessed", state())
}

// A finished deal, weeks later, with a record after its last checkpoint and the
// schedule running: the command a report's refusal names covers its book, so
// the same report is then made (actionstate#4311).
func TestAWeeksOldFinishedDealIsCoveredWhileTheScheduleRuns(t *testing.T) {
	endpoint, connections := countingWitness(t)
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
	check := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+v1LnHash+`"`)))
	require.Equal(t, "pass", check["verdict"], "%v", check)
	id := check["check_id"].(string)
	dealRun(t, "settle", "--deal", dealID, "--check", id, "--sent", "--payment-ref-type", "ln.payment_hash")
	dealRun(t, "settle", "--deal", dealID, "--check", id, "--status", "settled", "--out", filepath.Join(t.TempDir(), "paid.json"))
	clockAt(t, cli.Clock().Add(10*time.Minute))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	deliver(t, p, cadenceSize(t, p), key)

	clockAt(t, cli.Clock().Add(30*24*time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	deliver(t, p, cadenceSize(t, p), key)
	withSession(t, func(s *dealSession) { require.NoError(t, s.recordScheduledSend(t.Context(), cli.Clock())) })
	dealRun(t, "statement", "--deal", dealID, "--statement", "paid_as_agreed=not_met", "--out", filepath.Join(t.TempDir(), "s.json"))
	require.Contains(t, v1Err(t, "report", "--deal", dealID), "after its last checkpoint")
	ticks, sent := cadenceTicks(t), connections.Load()

	out := dealRun(t, "tick", "--unless-scheduled")
	assert.Equal(t, "scheduled", out["state"], "%v", out)
	assert.NotNil(t, dealRun(t, "report", "--deal", dealID)["report"])
	assert.Equal(t, ticks, cadenceTicks(t))
	assert.Equal(t, sent, connections.Load(), "no one was contacted")
}

// A host member's refusal says its host sends, and asks first (actionstate#4311).
func TestAHostMembersRefusalSaysItsHostSends(t *testing.T) {
	witnessKey, requests := hostWitness(t)
	dealID := noLayerAgreedWith(t, func(o string) string { return o }, func() {
		hostDir := filepath.Join(t.TempDir(), "host")
		out, err := invoke(t, "", "deal", "host", "init", "--dir", hostDir, "--witness-url", hostTestWitness, "--witness-key", hex.EncodeToString(witnessKey))
		require.NoError(t, err, out)
		dealRun(t, "host", "join", "--host-dir", hostDir, "--accept-witness", hostTestWitness)
	})
	dealRun(t, "statement", "--deal", dealID, "--statement", "paid_as_agreed=met", "--out", filepath.Join(t.TempDir(), "s.json"))
	for _, extra := range [][]string{nil, {"--dispute-readiness", "13.6"}} {
		stdout, err := invoke(t, "", append([]string{"--profile", "deal", "deal", "report", "--deal", dealID}, extra...)...)
		require.Error(t, err)
		var got map[string]any
		require.NoError(t, json.Unmarshal([]byte(stdout), &got), stdout)
		assert.Contains(t, got["say"], "your host is asked to send a fingerprint to its witness now, never the records. I may also look up an email sender's domain on the internet. Shall I?", extra)
		assert.Contains(t, got["error"], "Your host is asked to send a fingerprint", extra)
	}
	assert.Zero(t, requests.Load())
}
