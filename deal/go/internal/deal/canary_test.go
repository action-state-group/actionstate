package deal

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/action-state-group/checkpointed-local-log/go/checkpoint"
	"github.com/action-state-group/checkpointed-local-log/go/cll"
	"github.com/action-state-group/checkpointed-local-log/go/witness"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeWitness answers GET /checkpoints/{log_id} with whatever the test last
// set, as the gated witness does (capsule-anchor#110): the checkpoint only to
// a read signed with the log's key (watchKey), only the equivocations to an
// unsigned read, and 403 to a read signed by another key.
type fakeWitness struct {
	mu       sync.Mutex
	status   int
	refusal  string // a 403 code to answer with, whatever the read
	unsigned bool   // answer as if the read headers never arrived
	cp       witnessCheckpoint
	server   *httptest.Server
}

// watchSeed is the canary profile's checkpoint seed these tests sign with.
var watchSeed = strings.Repeat("ab", 32)

func watchKey() ed25519.PublicKey {
	seed, _ := hex.DecodeString(watchSeed)
	return ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)
}

func newFakeWitness(t *testing.T) *fakeWitness {
	t.Helper()
	w := &fakeWitness{status: http.StatusOK}
	w.server = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		w.mu.Lock()
		defer w.mu.Unlock()
		if r.Method != http.MethodGet || r.URL.Path != "/checkpoints/deal-cadence/00aa" {
			http.NotFound(rw, r)
			return
		}
		if w.status != http.StatusOK {
			rw.WriteHeader(w.status)
			return
		}
		code := w.refusal
		if code == "" && !readSignedBy(r, "deal-cadence/00aa", watchKey()) {
			code = "read_key_mismatch"
		}
		if code != "" {
			rw.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(rw).Encode(map[string]any{"detail": map[string]string{"code": code, "error": "refused"}})
			return
		}
		if w.unsigned {
			_ = json.NewEncoder(rw).Encode(map[string]any{"log_id": w.cp.LogID, "equivocations": w.cp.Equivocations})
			return
		}
		_ = json.NewEncoder(rw).Encode(w.cp)
	}))
	t.Cleanup(w.server.Close)
	return w
}

// readSignedBy checks a read's headers as capsule-anchor's checkpoint_read.py does.
func readSignedBy(r *http.Request, logID string, pub ed25519.PublicKey) bool {
	sig, err := base64.RawURLEncoding.DecodeString(r.Header.Get(readSignatureHeader))
	if err != nil {
		return false
	}
	return ed25519.Verify(pub, []byte(readDomain+"\n"+logID+"\n"+r.Header.Get(readTimeHeader)), sig)
}

func (w *fakeWitness) set(size, prevSize uint64, root, prevRoot, key string, at time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.status = http.StatusOK
	w.cp = witnessCheckpoint{LogID: "deal-cadence/00aa", MMRSize: size, Root: root, PrevSize: prevSize, PrevRoot: prevRoot,
		KeyID: key, Timestamp: at.UTC().Truncate(time.Minute).Format(time.RFC3339), Equivocations: []json.RawMessage{}}
}

func watch(t *testing.T, w *fakeWitness, state string) (string, error) {
	t.Helper()
	t.Setenv("CANARY_TEST_SEED", watchSeed)
	return invoke(t, "", "deal", "canary", "watch", "--log-id", "deal-cadence/00aa", "--witness", w.server.URL,
		"--expect-every", "26h", "--state", state, "--read-key-env", "CANARY_TEST_SEED")
}

func TestCanaryWatchPassesWhileTheLogAdvances(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	now := clockAt(t, time.Date(2026, 10, 4, 12, 0, 0, 0, time.UTC))
	w := newFakeWitness(t)
	state := filepath.Join(t.TempDir(), "state.json")

	w.set(3, 1, "r3", "r1", "k", *now)
	out, err := watch(t, w, state)
	require.NoError(t, err, out)
	assert.Contains(t, out, `"state":"advancing"`)

	// A day later the log is further on, chaining from what was seen.
	*now = now.Add(24 * time.Hour)
	w.set(5, 3, "r5", "r3", "k", *now)
	out, err = watch(t, w, state)
	require.NoError(t, err, out)

	// Ticks between polls are normal: the next checkpoint need not chain
	// directly from the last one this watcher saw.
	*now = now.Add(24 * time.Hour)
	w.set(9, 7, "r9", "r7", "k", *now)
	out, err = watch(t, w, state)
	require.NoError(t, err, out)
}

func TestCanaryWatchAlarmsWhenTheLogStalls(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	now := clockAt(t, time.Date(2026, 10, 4, 12, 0, 0, 0, time.UTC))
	w := newFakeWitness(t)
	state := filepath.Join(t.TempDir(), "state.json")

	w.set(3, 1, "r3", "r1", "k", *now)
	_, err := watch(t, w, state)
	require.NoError(t, err)

	*now = now.Add(27 * time.Hour)
	_, err = watch(t, w, state)
	require.ErrorIs(t, err, cli.ErrAlarm)
	assert.Equal(t, 6, cli.ExitCode(err))
	assert.Equal(t, "canary alarm: deal-cadence/00aa has not advanced since 2026-10-04T12:00:00Z (27h0m0s ago; expected every 26h0m0s)", cli.SafeError(err))
}

func TestCanaryWatchAlarmsWhenTheSizeHoldsAlthoughTheTimeMoves(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	now := clockAt(t, time.Date(2026, 10, 4, 12, 0, 0, 0, time.UTC))
	w := newFakeWitness(t)
	state := filepath.Join(t.TempDir(), "state.json")
	w.set(3, 1, "r3", "r1", "k", *now)
	_, err := watch(t, w, state)
	require.NoError(t, err)

	// A checkpoint whose time moves but whose size does not.
	*now = now.Add(27 * time.Hour)
	w.set(3, 1, "r3", "r1", "k", *now)
	_, err = watch(t, w, state)
	require.ErrorIs(t, err, cli.ErrAlarm)
	assert.Contains(t, cli.SafeError(err), "has stayed at size 3 since 2026-10-04T12:00:00Z")
}

func TestCanaryWatchAlarmsWhenTheHistoryIsRewritten(t *testing.T) {
	for name, tc := range map[string]struct {
		size, prevSize uint64
		root, prevRoot string
		key            string
		equivocations  int
		want           string
	}{
		"went back":        {2, 1, "r2", "r1", "k", 0, "it went back from size 5 to 2"},
		"same size, other": {5, 3, "x5", "r3", "k", 0, "size 5 now has root x5, not r5"},
		"broken link":      {7, 5, "r7", "x5", "k", 0, "the checkpoint after size 5 says that size had root x5, not r5"},
		"other key id":     {7, 5, "r7", "r5", "k2", 0, "its checkpoints are now signed by key k2, not k"},
		"equivocation":     {7, 5, "r7", "r5", "k", 1, "the witness has flagged 1 conflicting checkpoint(s) for this log"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			now := clockAt(t, time.Date(2026, 10, 4, 12, 0, 0, 0, time.UTC))
			w := newFakeWitness(t)
			state := filepath.Join(t.TempDir(), "state.json")
			w.set(5, 3, "r5", "r3", "k", *now)
			_, err := watch(t, w, state)
			require.NoError(t, err)

			*now = now.Add(time.Hour)
			w.set(tc.size, tc.prevSize, tc.root, tc.prevRoot, tc.key, *now)
			w.mu.Lock()
			for i := 0; i < tc.equivocations; i++ {
				w.cp.Equivocations = append(w.cp.Equivocations, json.RawMessage(`{"mmr_size":5}`))
			}
			w.mu.Unlock()
			_, err = watch(t, w, state)
			require.ErrorIs(t, err, cli.ErrAlarm)
			assert.Equal(t, "canary alarm: deal-cadence/00aa history was rewritten: "+tc.want, cli.SafeError(err))

			// The last good observation is kept: it keeps alarming.
			_, err = watch(t, w, state)
			require.ErrorIs(t, err, cli.ErrAlarm)
		})
	}
}

func TestCanaryWatchNeverWitnessedIsAnAlarmButAnUnreadableWitnessIsNot(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	clockAt(t, time.Date(2026, 10, 4, 12, 0, 0, 0, time.UTC))
	w := newFakeWitness(t)
	state := filepath.Join(t.TempDir(), "state.json")

	w.mu.Lock()
	w.status = http.StatusNotFound
	w.mu.Unlock()
	_, err := watch(t, w, state)
	require.ErrorIs(t, err, cli.ErrAlarm)
	assert.Contains(t, cli.SafeError(err), "has never been witnessed")

	w.mu.Lock()
	w.status = http.StatusBadGateway
	w.mu.Unlock()
	_, err = watch(t, w, state)
	require.ErrorIs(t, err, errWitnessUnread)
	assert.NotErrorIs(t, err, cli.ErrAlarm)
	assert.Equal(t, 1, cli.ExitCode(err))
	_, statErr := os.Stat(state)
	assert.ErrorIs(t, statErr, os.ErrNotExist, "nothing observed, nothing saved")
}

// canaryFixture is a fresh deal profile (x-deal-v1, the default) with a
// witness on a cadence; the witness is never reached unless a test hooks
// delivery with canaryWitness.
func canaryFixture(t *testing.T) {
	t.Helper()
	dealTestEnv(t, t.TempDir())
	out, err := invoke(t, "", "deal", "init", "--profile", "deal", "--dir", filepath.Join(t.TempDir(), "deal"), "--no-witness", "--materiality", neutralMateriality)
	require.NoError(t, err, out)
	canaryWitnessed(t)
}

// canaryWitnessed gives the profile a witness and a cadence.
func canaryWitnessed(t *testing.T) {
	t.Helper()
	endpoint, _ := countingWitness(t)
	pub, _, err := ed25519.GenerateKey(nil)
	require.NoError(t, err)
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	p.Checkpoint.Endpoint, p.Checkpoint.PublicKey = endpoint, hex.EncodeToString(pub)
	p.Cadence.Interval, p.Cadence.Jitter, p.Cadence.PadBucket = "1h", "10m", 1
	require.NoError(t, cli.SaveProfile(p, true))
}

// canaryWitness hooks cadence delivery to a witness whose key the profile
// pins: it takes a checkpoint when take says so, answering with a receipt,
// and leaves it pending otherwise.
// It returns the sizes it was sent and the sizes it took.
func canaryWitness(t *testing.T, take func(n int, size uint64) bool) (sent, taken *[]uint64) {
	t.Helper()
	public, witnessKey, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	p.Checkpoint.PublicKey = hex.EncodeToString(public)
	require.NoError(t, cli.SaveProfile(p, true))
	old := dealDeliverWitness
	t.Cleanup(func() { dealDeliverWitness = old })
	sent, taken = &[]uint64{}, &[]uint64{}
	dealDeliverWitness = func(_ context.Context, _ cli.Profile, store cll.WitnessStateStore, service string, size uint64, _ time.Time) (cll.WitnessState, error) {
		state, err := store.GetWitness(t.Context(), service, size)
		require.NoError(t, err)
		*sent = append(*sent, size)
		if !take(len(*sent), size) {
			return state, nil
		}
		record, err := checkpoint.ParseRecord(state.Checkpoint)
		require.NoError(t, err)
		entry, err := record.EntryHash()
		require.NoError(t, err)
		next := state
		next.Attempts++
		next.LastError = ""
		next.Marks = cll.WitnessMarks{}
		next.Receipt = &cll.WitnessReceiptState{Bytes: mintReceipt(t, entry, witnessKey, state.Checkpoint), EntryHash: hex.EncodeToString(entry), EntryHashScheme: witness.EntryHashSchemeCheckpointDigest, LeafIndex: ptr(int64(0)), TreeSize: ptr(int64(1))}
		require.NoError(t, store.CommitWitness(t.Context(), state.Attempts, next))
		*taken = append(*taken, size)
		return next, nil
	}
	return sent, taken
}

func takeAll(int, uint64) bool { return true }

func canaryRun(t *testing.T, args ...string) (map[string]any, error) {
	t.Helper()
	out, err := invoke(t, "", append([]string{"--profile", "deal", "deal", "canary", "run"}, args...)...)
	if err != nil && out == "" {
		return nil, err
	}
	var m map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &m), out)
	return m, err
}

// The whole x-deal-v1 flow runs on the canary profile alone, then one tick
// stamps it and the witness takes that checkpoint.
func TestCanaryRunSealsTheFlowThenTicks(t *testing.T) {
	canaryFixture(t)
	_, taken := canaryWitness(t, takeAll)
	skill := filepath.Join(t.TempDir(), "SKILL.md")
	require.NoError(t, os.WriteFile(skill, []byte("# deal skill\n"), 0o600))
	sum := sha256.Sum256([]byte("# deal skill\n"))

	got, err := canaryRun(t, "--skill", skill, "--expect-version", cli.CLIVersion, "--expect-skill-sha256", hex.EncodeToString(sum[:]))
	require.NoError(t, err)
	assert.Equal(t, "ok", got["canary"])
	assert.Equal(t, "ticked", got["tick"])
	assert.Equal(t, hex.EncodeToString(sum[:]), got["skill_sha256"])
	assert.Equal(t, cli.CLIVersion, got["binary_version"])
	assert.NotEmpty(t, got["check_id"])
	assert.NotEmpty(t, got["approval_id"], "the check's answer is part of the flow")
	assert.True(t, strings.HasPrefix(got["cadence_log"].(string), "deal-cadence/"))
	assert.Contains(t, got["delivered"], got["checkpoint"], "the witness took this run's checkpoint")
	assert.Contains(t, *taken, uint64(got["checkpoint"].(float64)))

	// The tick is spent: the next one is not due for an interval.
	assert.Equal(t, "not_due", dealRun(t, "tick")["state"])

	// The run sealed the whole flow on the deal's x-deal-v1 journal, the
	// version and skill note among it.
	dealID := got["deal_id"].(string)
	types, _ := journalTypes(t, dealID)
	// The second evidence record is the shop's key file, read when agreeing.
	assert.Equal(t, []string{"intent", "evidence", "evidence", "check", "verdict"}, types[:5])
	assert.Contains(t, types, "approval", "the run's answer to the check")
	withSession(t, func(s *dealSession) {
		events, err := s.v1Events(t.Context(), dealID)
		require.NoError(t, err)
		var note *dealEvidence
		for _, se := range events {
			if se.Event.Kind == "evidence" {
				note = se.Event.Evidence
			}
		}
		require.NotNil(t, note)
		assert.Equal(t, "canary self-check", note.About)
		assert.Equal(t, "capsulectl_deal_canary_run", note.Source)
		assert.Contains(t, note.Detail, "binary "+cli.CLIVersion)
		assert.Contains(t, note.Detail, "skill sha256 "+hex.EncodeToString(sum[:]))
	})
	report := dealRun(t, "report", "--deal", dealID)
	assert.NotNil(t, report["report"])
}

// The witness took only an older checkpoint (the one the agreement stamped):
// the flow succeeded, but this run's checkpoint is still pending, and the run
// says so instead of reporting ok.
func TestCanaryRunSaysWhenTheWitnessHasNotTakenItsCheckpoint(t *testing.T) {
	canaryFixture(t)
	sent, taken := canaryWitness(t, func(n int, _ uint64) bool { return n == 1 })
	got, err := canaryRun(t)
	require.ErrorIs(t, err, cli.ErrPending)
	assert.Contains(t, cli.SafeError(err), "the witness has not taken this run's checkpoint yet")
	assert.Equal(t, "pending", got["canary"], "a reader of the JSON alone sees it is not ok")
	require.Len(t, *sent, 2, "the agreement's stamp and the run's own")
	assert.Equal(t, (*sent)[:1], *taken)
}

// A scheduled canary runs again and again on one profile: each run's deal
// carries an admission of its own, and each run's checkpoint is delivered.
func TestCanaryRunRunsAgainOnTheSameProfile(t *testing.T) {
	canaryFixture(t)
	sent, taken := canaryWitness(t, takeAll)
	first, err := canaryRun(t)
	require.NoError(t, err)
	second, err := canaryRun(t)
	require.NoError(t, err)
	assert.Equal(t, "ok", second["canary"])
	assert.NotEqual(t, first["deal_id"], second["deal_id"])
	assert.Greater(t, second["checkpoint"], first["checkpoint"])
	assert.Equal(t, *sent, *taken)
}

// A run cuts two checkpoints, so its tick gets a delivery budget for both and
// a backlog, not a scheduled poll's few seconds (a witness taking 3s a
// request would otherwise fall behind by one checkpoint a run).
func TestCanaryRunGivesItsTickTimeToDeliver(t *testing.T) {
	canaryFixture(t)
	canaryWitness(t, takeAll)
	var tick []string
	canaryRunStep = func(ctx context.Context, profile string, args ...string) (map[string]any, error) {
		if args[0] == "tick" {
			tick = args
		}
		return canaryStep(ctx, profile, args...)
	}
	t.Cleanup(func() { canaryRunStep = nil })
	_, err := canaryRun(t)
	require.NoError(t, err)
	assert.Equal(t, []string{"tick", "--now", "--deliver-for", "2m0s"}, tick)
}

// A step that fails after the agreement stamped its checkpoint stops the run
// before its tick: nothing reaches the witness, so the public log stops.
func TestCanaryRunStopsBeforeTheTickWhenAStepAfterTheAgreementFails(t *testing.T) {
	canaryFixture(t)
	sent, _ := canaryWitness(t, takeAll)
	var ran []string
	canaryRunStep = func(ctx context.Context, profile string, args ...string) (map[string]any, error) {
		ran = append(ran, args[0])
		if args[0] == "check" {
			return nil, cli.Hint(cli.ErrPartial, "canary: `deal check` failed: the rules checker did not answer; stopped before the tick")
		}
		return canaryStep(ctx, profile, args...)
	}
	t.Cleanup(func() { canaryRunStep = nil })
	_, err := canaryRun(t)
	require.ErrorIs(t, err, cli.ErrPartial)
	assert.Contains(t, cli.SafeError(err), "stopped before the tick")
	assert.Equal(t, []string{"offer", "admit", "note", "agree", "note", "check"}, ran)
	assert.Empty(t, *sent, "nothing was delivered")
}

// A verb that fails stops the run with that verb's own reason.
func TestCanaryRunStopsBeforeTheTickWhenAVerbFails(t *testing.T) {
	canaryFixture(t)
	sent, _ := canaryWitness(t, takeAll)
	// A profile whose pinned witness key has been damaged: the first verb fails.
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	p.Checkpoint.PublicKey = "not-a-key"
	require.NoError(t, cli.SaveProfile(p, true))

	_, err = canaryRun(t)
	require.Error(t, err)
	assert.Contains(t, cli.SafeError(err), "canary: `deal offer` failed: ")
	assert.Regexp(t, "failed: [^;]*[a-zA-Z]", cli.SafeError(err), "the verb's own reason follows, not an empty one")
	assert.Contains(t, cli.SafeError(err), "; stopped before the tick")
	assert.Empty(t, *sent)
}

// A deployed canary profile set to the legacy x-deal-v0 is refused with the
// one step its operator takes; after `set-version x-deal-v1 --migrate` the
// canary runs on it.
func TestCanaryRunOnALegacyProfileNamesTheMoveThenRunsAfterIt(t *testing.T) {
	dealFixture(t) // x-deal-v0, its store in the old layout
	canaryWitnessed(t)
	canaryWitness(t, takeAll)
	_, err := canaryRun(t)
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, cli.SafeError(err), "deal set-version x-deal-v1 --migrate")
	assert.Contains(t, cli.SafeError(err), "nothing was sealed")
	assert.NotContains(t, cli.SafeError(err), "deal open")

	dealRun(t, "set-version", "x-deal-v1", "--migrate")
	got, err := canaryRun(t)
	require.NoError(t, err)
	assert.Equal(t, "ok", got["canary"])
}

// assertNothingSealed: the store holds no deal, so the run sealed nothing.
func assertNothingSealed(t *testing.T) {
	t.Helper()
	out, err := invoke(t, "", "--profile", "deal", "deal", "list", "--json")
	require.NoError(t, err, out)
	var listed []any
	require.NoError(t, json.Unmarshal([]byte(out), &listed), out)
	assert.Empty(t, listed, "the canary sealed nothing")
}

// A capsulectl-deal release is tagged on its own: --expect-version takes that
// tag, not the capsulectl core it was built against, and the run seals the
// tag and the core's version side by side.
func TestCanaryRunNamesThePluginsOwnVersion(t *testing.T) {
	canaryFixture(t)
	canaryWitness(t, takeAll)
	oldV, oldC, oldCore := cli.PluginVersion, cli.PluginCommit, cli.CLIVersion
	cli.PluginVersion, cli.PluginCommit, cli.CLIVersion = "v0.1.0-rc99", "deadbeef", "v0.1.0-rc24"
	t.Cleanup(func() { cli.PluginVersion, cli.PluginCommit, cli.CLIVersion = oldV, oldC, oldCore })

	_, err := canaryRun(t, "--expect-version", "v0.1.0-rc24")
	require.ErrorIs(t, err, cli.ErrConflict, "the core's tag is not this binary's")
	assert.Contains(t, cli.SafeError(err), "this binary is v0.1.0-rc99, expected v0.1.0-rc24")

	got, err := canaryRun(t, "--expect-version", "v0.1.0-rc99")
	require.NoError(t, err)
	assert.Equal(t, "v0.1.0-rc99", got["binary_version"])
	assert.Equal(t, "deadbeef", got["binary_commit"])
	assert.Equal(t, "v0.1.0-rc24", got["core_version"])
}

func TestCanaryRunStopsBeforeSealingOnDrift(t *testing.T) {
	canaryFixture(t)
	sent, _ := canaryWitness(t, takeAll)
	_, err := canaryRun(t, "--expect-version", "v9.9.9")
	require.ErrorIs(t, err, cli.ErrConflict)
	assert.Equal(t, cli.ErrConflict.Error()+": canary: this binary is "+cli.CLIVersion+", expected v9.9.9; nothing was sealed", cli.SafeError(err))

	skill := filepath.Join(t.TempDir(), "SKILL.md")
	require.NoError(t, os.WriteFile(skill, []byte("# drifted\n"), 0o600))
	_, err = canaryRun(t, "--skill", skill, "--expect-skill-sha256", strings.Repeat("ab", 32))
	require.ErrorIs(t, err, cli.ErrConflict)
	assert.Contains(t, cli.SafeError(err), "expected "+strings.Repeat("ab", 32)+"; nothing was sealed")

	_, err = canaryRun(t, "--skill", filepath.Join(t.TempDir(), "gone", "SKILL.md"))
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, cli.SafeError(err), "(no such file); nothing was sealed")

	assertNothingSealed(t)
	assert.Empty(t, *sent)
}

func TestCanaryRunRefusesAProfileNobodyCanSeeFromOutside(t *testing.T) {
	dealFixture(t) // no witness
	_, err := canaryRun(t)
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, cli.SafeError(err), "this profile has no witness")
}

func TestCanaryWatchRefusesAWitnessNotOnHTTPS(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, witness := range []string{"http://witness.example", "ftp://witness.example", "witness.example"} {
		_, err := invoke(t, "", "deal", "canary", "watch", "--log-id", "deal-cadence/00aa", "--witness", witness, "--expect-every", "26h")
		require.ErrorIs(t, err, cli.ErrInput, witness)
		assert.Contains(t, cli.SafeError(err), "--witness must be an https URL")
	}
}

func TestCanaryWatchDoesNotFollowARedirectOffHTTPS(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	clockAt(t, time.Date(2026, 10, 4, 12, 0, 0, 0, time.UTC))
	server := httptest.NewTLSServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		http.Redirect(rw, r, "http://witness.example"+r.URL.Path, http.StatusFound)
	}))
	t.Cleanup(server.Close)
	old := canaryHTTP
	canaryHTTP = canaryClient(server.Client().Transport)
	t.Cleanup(func() { canaryHTTP = old })

	state := filepath.Join(t.TempDir(), "state.json")
	t.Setenv("CANARY_TEST_SEED", watchSeed)
	_, err := invoke(t, "", "deal", "canary", "watch", "--log-id", "deal-cadence/00aa", "--witness", server.URL,
		"--expect-every", "26h", "--state", state, "--read-key-env", "CANARY_TEST_SEED")
	require.ErrorIs(t, err, errWitnessUnread)
	assert.Contains(t, cli.SafeError(err), "a signed read follows no redirect")
	assert.NotErrorIs(t, err, cli.ErrAlarm)
}

func TestCanaryWatchSendsItsSignedReadToNoOtherServer(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	clockAt(t, time.Date(2026, 10, 4, 12, 0, 0, 0, time.UTC))
	var leaked sync.Map
	other := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		leaked.Store("hit", r.Header.Get(readSignatureHeader))
	}))
	t.Cleanup(other.Close)
	first := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		http.Redirect(rw, r, other.URL+r.URL.Path, http.StatusFound)
	}))
	t.Cleanup(first.Close)
	t.Setenv("CANARY_TEST_SEED", watchSeed)
	_, err := invoke(t, "", "deal", "canary", "watch", "--log-id", "deal-cadence/00aa", "--witness", first.URL,
		"--expect-every", "26h", "--state", filepath.Join(t.TempDir(), "s.json"), "--read-key-env", "CANARY_TEST_SEED")
	require.ErrorIs(t, err, errWitnessUnread)
	_, hit := leaked.Load("hit")
	assert.False(t, hit, "the redirect target must never be asked")
}

func TestCanaryWatchAlarmsWhenTheWitnessRefusesTheKey(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	now := clockAt(t, time.Date(2026, 10, 4, 12, 0, 0, 0, time.UTC))
	w := newFakeWitness(t)
	state := filepath.Join(t.TempDir(), "state.json")
	w.set(5, 3, "r5", "r3", "k", *now)
	_, err := watch(t, w, state)
	require.NoError(t, err)
	before, err := os.ReadFile(state)
	require.NoError(t, err)

	// Another seed signs the read: the witness's key for the log is not it.
	t.Setenv("OTHER_SEED", strings.Repeat("cd", 32))
	_, err = invoke(t, "", "deal", "canary", "watch", "--log-id", "deal-cadence/00aa", "--witness", w.server.URL,
		"--expect-every", "26h", "--state", state, "--read-key-env", "OTHER_SEED")
	require.ErrorIs(t, err, cli.ErrAlarm)
	assert.Contains(t, cli.SafeError(err), "the witness refused this key for the log")
	after, err := os.ReadFile(state)
	require.NoError(t, err)
	assert.Equal(t, string(before), string(after), "the last good observation is kept")
}

func TestCanaryWatchLeavesTheLogUnreadOnOtherRefusals(t *testing.T) {
	for code, want := range map[string]string{
		"read_time_skew":           "this machine's clock is more than 5 minutes from the witness's",
		"read_signature_malformed": "refused the read as malformed",
		"":                         "answered without the checkpoint, as to an unsigned read",
	} {
		t.Run(want, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			now := clockAt(t, time.Date(2026, 10, 4, 12, 0, 0, 0, time.UTC))
			w := newFakeWitness(t)
			w.set(5, 3, "r5", "r3", "k", *now)
			w.refusal, w.unsigned = code, code == ""
			_, err := watch(t, w, filepath.Join(t.TempDir(), "state.json"))
			require.ErrorIs(t, err, errWitnessUnread)
			assert.NotErrorIs(t, err, cli.ErrAlarm)
			assert.Contains(t, cli.SafeError(err), want)
		})
	}
}

func TestCanaryWatchStillAlarmsOnAPublicForkWhenTheReadIsAnsweredUnsigned(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	now := clockAt(t, time.Date(2026, 10, 4, 12, 0, 0, 0, time.UTC))
	w := newFakeWitness(t)
	w.set(5, 3, "r5", "r3", "k", *now)
	w.unsigned = true
	w.cp.Equivocations = append(w.cp.Equivocations, json.RawMessage(`{"mmr_size":5}`))
	_, err := watch(t, w, filepath.Join(t.TempDir(), "state.json"))
	require.ErrorIs(t, err, cli.ErrAlarm)
	assert.Equal(t, "canary alarm: deal-cadence/00aa history was rewritten: the witness has flagged 1 conflicting checkpoint(s) for this log", cli.SafeError(err))
}

func TestCanaryWatchReadsAMalformedRefusalAsUnreadNotAKeyChange(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	now := clockAt(t, time.Date(2026, 10, 4, 12, 0, 0, 0, time.UTC))
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.WriteHeader(http.StatusForbidden)
		_, _ = rw.Write([]byte(`{"detail":{"code":"read_key_mismatch"},"detail":42}`))
	}))
	t.Cleanup(server.Close)
	w := newFakeWitness(t)
	w.set(5, 3, "r5", "r3", "k", *now)
	state := filepath.Join(t.TempDir(), "state.json")
	_, err := watch(t, w, state)
	require.NoError(t, err)
	before, err := os.ReadFile(state)
	require.NoError(t, err)

	t.Setenv("CANARY_TEST_SEED", watchSeed)
	_, err = invoke(t, "", "deal", "canary", "watch", "--log-id", "deal-cadence/00aa", "--witness", server.URL,
		"--expect-every", "26h", "--state", state, "--read-key-env", "CANARY_TEST_SEED")
	require.ErrorIs(t, err, errWitnessUnread)
	assert.NotErrorIs(t, err, cli.ErrAlarm)
	after, err := os.ReadFile(state)
	require.NoError(t, err)
	assert.Equal(t, string(before), string(after))
}

func TestCanaryWatchNeedsAKeyToSignWith(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	_, err := invoke(t, "", "deal", "canary", "watch", "--log-id", "deal-cadence/00aa", "--witness", "https://witness.example",
		"--expect-every", "26h")
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, cli.SafeError(err), "only to the log's own key")

	t.Setenv("CANARY_TEST_SEED", watchSeed)
	_, err = invoke(t, "", "deal", "canary", "watch", "--witness", "https://witness.example",
		"--expect-every", "26h", "--read-key-env", "CANARY_TEST_SEED")
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, cli.SafeError(err), "--log-id is required")
}

func TestCanaryWatchSignsWithTheProfilesCheckpointKey(t *testing.T) {
	canaryFixture(t)
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	p.LogID = "deal-cadence/00aa"
	require.NoError(t, cli.SaveProfile(p, true))
	key, err := cli.PrivateKey(p.Checkpoint.Signing)
	require.NoError(t, err)
	watchSeed = hex.EncodeToString(key.Seed())
	t.Cleanup(func() { watchSeed = strings.Repeat("ab", 32) })

	now := clockAt(t, time.Date(2026, 10, 4, 12, 0, 0, 0, time.UTC))
	w := newFakeWitness(t)
	w.set(5, 3, "r5", "r3", "k", *now)
	state := filepath.Join(t.TempDir(), "state.json")
	// --log-id defaults to the profile's own cadence log.
	out, err := invoke(t, "", "--profile", "deal", "deal", "canary", "watch", "--witness", w.server.URL,
		"--expect-every", "26h", "--state", state)
	require.NoError(t, err, out)
	assert.Contains(t, out, `"state":"advancing"`)

	_, err = invoke(t, "", "--profile", "deal", "deal", "canary", "watch", "--log-id", "deal-cadence/00bb",
		"--witness", w.server.URL, "--expect-every", "26h", "--state", state)
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, cli.SafeError(err), "is not profile deal's cadence log")
}

// The read's bytes match capsule-anchor's (its tests check the same file).
func TestCanaryReadSignatureMatchesTheWitnessVectors(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "checkpoint-read-vectors.json"))
	require.NoError(t, err)
	var doc struct {
		Seed  string `json:"seed_hex"`
		Pub   string `json:"public_key_hex"`
		Cases []struct {
			LogID     string `json:"log_id"`
			Time      string `json:"time"`
			Signature string `json:"signature"`
		} `json:"cases"`
	}
	require.NoError(t, json.Unmarshal(raw, &doc))
	seed, err := hex.DecodeString(doc.Seed)
	require.NoError(t, err)
	key := ed25519.NewKeyFromSeed(seed)
	assert.Equal(t, doc.Pub, hex.EncodeToString(key.Public().(ed25519.PublicKey)))
	require.NotEmpty(t, doc.Cases)
	for _, c := range doc.Cases {
		at, err := strconv.ParseInt(c.Time, 10, 64)
		require.NoError(t, err)
		gotTime, gotSig := signRead(key, c.LogID, time.Unix(at, 0))
		assert.Equal(t, c.Time, gotTime)
		assert.Equal(t, c.Signature, gotSig, c.LogID)
	}
}
