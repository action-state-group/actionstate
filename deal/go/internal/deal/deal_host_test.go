package deal

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/action-state-group/agent-action-capsule/go/witness"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/checkpointed-local-log/go/checkpoint"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const hostTestWitness = "https://host-witness.test"

// hostWitness stands in for the host's witness: it counts the requests it gets
// and gives a genuine receipt over each checkpoint it is sent.
func hostWitness(t *testing.T) (ed25519.PublicKey, *atomic.Int64) {
	t.Helper()
	key, requests, _ := hostWitnessAway(t)
	return key, requests
}

// hostWitnessAway is hostWitness with a switch: while away is set, a request is
// counted and gets no receipt.
func hostWitnessAway(t *testing.T) (ed25519.PublicKey, *atomic.Int64, *atomic.Bool) {
	t.Helper()
	var away atomic.Bool
	_, key, err := ed25519.GenerateKey(nil)
	require.NoError(t, err)
	var n atomic.Int64
	old := dealSendToHostWitness
	dealSendToHostWitness = func(_ context.Context, hs hostSettings, statement []byte) (evidencebook.WitnessReceipt, error) {
		n.Add(1)
		if away.Load() {
			return evidencebook.WitnessReceipt{}, errors.New("the witness is away")
		}
		record, err := checkpoint.ParseRecord(statement)
		require.NoError(t, err)
		entry, err := record.EntryHash()
		require.NoError(t, err)
		return evidencebook.WitnessReceipt{TSURL: hs.Endpoint, EntryHash: hex.EncodeToString(entry),
			Receipt: mintReceiptAt(t, entry, key, cli.Clock()), TreeSize: 1}, nil
	}
	t.Cleanup(func() { dealSendToHostWitness = old })
	return key.Public().(ed25519.PublicKey), &n, &away
}

// Profiles that joined one host make one request per host interval to the
// host's witness, however many there are, and each holds a verifying proof of
// its own.
func TestProfilesOnOneHostMakeOneRequestPerInterval(t *testing.T) {
	for _, n := range []int{1, 4} {
		n := n
		t.Run(string(rune('0'+n)), func(t *testing.T) {
			dealTestEnv(t, t.TempDir())
			now := clockAt(t, time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC))
			witnessKey, requests := hostWitness(t)
			hostDir := filepath.Join(t.TempDir(), "host")
			out, err := invoke(t, "", "deal", "host", "init", "--dir", hostDir, "--witness-url", hostTestWitness, "--witness-key", hex.EncodeToString(witnessKey), "--interval", "5m", "--jitter", "1m")
			require.NoError(t, err, out)
			names := make([]string, n)
			for i := range names {
				names[i] = "p" + string(rune('a'+i))
				out, err := invoke(t, "", "deal", "init", "--profile", names[i], "--dir", filepath.Join(t.TempDir(), names[i]), "--no-witness", "--materiality", neutralMateriality)
				require.NoError(t, err, out)
				// Joining names the witness; without accepting it nothing changes.
				out, err = invoke(t, "", "--profile", names[i], "deal", "host", "join", "--host-dir", hostDir)
				require.Error(t, err)
				assert.Contains(t, out+err.Error(), hostTestWitness)
				out, err = invoke(t, "", "--profile", names[i], "deal", "host", "join", "--host-dir", hostDir, "--accept-witness", hostTestWitness)
				require.NoError(t, err, out)
			}
			const intervals = 4
			for i := 0; i < intervals; i++ {
				*now = now.Add(6 * time.Minute)
				for _, name := range names {
					out, err := invoke(t, "", "--profile", name, "deal", "tick")
					require.NoError(t, err, out)
					assert.Contains(t, out, `"witness":"host"`)
					assert.Contains(t, out, `"delivered_ticks":[`, "a list, as a tick on the profile's own witness gives")
				}
			}
			assert.LessOrEqual(t, requests.Load(), int64(intervals), "at most one request per host interval, whatever the number of profiles")
			assert.Positive(t, requests.Load())
			// One more round takes the proofs of the last request.
			for _, name := range names {
				out, err := invoke(t, "", "--profile", name, "deal", "tick")
				require.NoError(t, err, out)
			}
			for _, name := range names {
				p, err := cli.LoadProfile(name)
				require.NoError(t, err)
				s, err := openDealSession(t.Context(), p)
				require.NoError(t, err)
				c, _, err := s.cadenceOf(t.Context())
				require.NoError(t, err)
				tick, ok, err := c.Last(t.Context())
				require.NoError(t, err)
				require.True(t, ok)
				witnessed := 0
				for k := uint64(1); k <= tick.N; k++ {
					got, err := c.Get(t.Context(), k)
					require.NoError(t, err)
					if !got.Witnessed {
						continue
					}
					receipts, err := c.Receipts(t.Context(), got.Checkpoint)
					require.NoError(t, err)
					require.Len(t, receipts, 1)
					require.NotNil(t, receipts[0].HostChain, "a member's receipt is over the host's checkpoint")
					dir, err := witness.ParseDirectory([]byte(`{"witnesses":[{"name":"host witness","endpoint":"` + hostTestWitness + `","key_ids":["` + hex.EncodeToString(witnessKey) + `"]}]}`))
					require.NoError(t, err)
					check, _, err := evidencebook.VerifyWitnessReceipt(got.Checkpoint, receipts[0], dir)
					require.NoError(t, err)
					assert.Equal(t, evidencebook.WitnessVerified, check.State, check.Reason)
					witnessed++
				}
				assert.Positive(t, witnessed, "%s has a witnessed stamp through the host", name)
				require.NoError(t, s.close())
			}
		})
	}
}

// A profile that did not join stamps as before: no host is involved.
func TestAProfileThatDidNotJoinHasNoHost(t *testing.T) {
	dealTestEnv(t, t.TempDir())
	out, err := invoke(t, "", "deal", "init", "--profile", "solo", "--dir", filepath.Join(t.TempDir(), "solo"), "--no-witness", "--materiality", neutralMateriality)
	require.NoError(t, err, out)
	p, err := cli.LoadProfile("solo")
	require.NoError(t, err)
	dir, err := joinedHost(p)
	require.NoError(t, err)
	assert.Empty(t, dir)
}

func TestHostInitNeedsAWitness(t *testing.T) {
	dealTestEnv(t, t.TempDir())
	_, err := invoke(t, "", "deal", "host", "init", "--dir", filepath.Join(t.TempDir(), "h"))
	require.Error(t, err)
	_, err = invoke(t, "", "deal", "host", "init", "--dir", filepath.Join(t.TempDir(), "h"), "--witness-url", "http://insecure.test", "--witness-key", hex.EncodeToString(make([]byte, 32)))
	require.Error(t, err, "a witness must be HTTPS")
}

// Runs of many profiles at once, as a scheduler starts them, still make one
// request per host interval: the host's lock lets one at a time cut the tick
// and claim the request.
func TestProfilesTickingAtOnceMakeOneRequestPerInterval(t *testing.T) {
	dealTestEnv(t, t.TempDir())
	now := clockAt(t, time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC))
	witnessKey, requests := hostWitness(t)
	hostDir := filepath.Join(t.TempDir(), "host")
	out, err := invoke(t, "", "deal", "host", "init", "--dir", hostDir, "--witness-url", hostTestWitness, "--witness-key", hex.EncodeToString(witnessKey))
	require.NoError(t, err, out)
	names := []string{"pa", "pb", "pc", "pd", "pe", "pf"}
	for _, name := range names {
		out, err := invoke(t, "", "deal", "init", "--profile", name, "--dir", filepath.Join(t.TempDir(), name), "--no-witness", "--materiality", neutralMateriality)
		require.NoError(t, err, out)
		out, err = invoke(t, "", "--profile", name, "deal", "host", "join", "--host-dir", hostDir, "--accept-witness", hostTestWitness)
		require.NoError(t, err, out)
	}
	const intervals = 3
	for i := 0; i < intervals; i++ {
		*now = now.Add(6 * time.Minute)
		var wg sync.WaitGroup
		for _, name := range names {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if out, err := invoke(t, "", "--profile", name, "deal", "tick"); err != nil {
					t.Errorf("%s: %v: %s", name, err, out)
				}
			}()
		}
		wg.Wait()
	}
	assert.LessOrEqual(t, requests.Load(), int64(intervals))
	assert.Positive(t, requests.Load())
}

// lastJSON is the JSON object a command printed, among any lines of stderr.
func lastJSON(t *testing.T, out string) map[string]any {
	t.Helper()
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if strings.HasPrefix(line, "{") {
			var m map[string]any
			require.NoError(t, json.Unmarshal([]byte(line), &m), line)
			return m
		}
	}
	t.Fatalf("no JSON in %q", out)
	return nil
}

func hostWith(t *testing.T, extra ...string) (hostDir string, witnessKey ed25519.PublicKey, requests *atomic.Int64) {
	t.Helper()
	witnessKey, requests = hostWitness(t)
	hostDir = filepath.Join(t.TempDir(), "host")
	args := append([]string{"deal", "host", "init", "--dir", hostDir, "--witness-url", hostTestWitness, "--witness-key", hex.EncodeToString(witnessKey), "--interval", "1m", "--jitter", "10s"}, extra...)
	out, err := invoke(t, "", args...)
	require.NoError(t, err, out)
	return hostDir, witnessKey, requests
}

func joinedProfile(t *testing.T, name, hostDir string) {
	t.Helper()
	out, err := invoke(t, "", "deal", "init", "--profile", name, "--dir", filepath.Join(t.TempDir(), name), "--no-witness")
	require.NoError(t, err, out)
	out, err = invoke(t, "", "--profile", name, "deal", "host", "join", "--host-dir", hostDir, "--accept-witness", hostTestWitness)
	require.NoError(t, err, out)
}

// A legacy x-deal-v0 profile cannot join: its proof path reads receipts over
// its own checkpoint only.
func TestALegacyProfileCannotJoinAHost(t *testing.T) {
	dealFixture(t)
	hostDir, _, _ := hostWith(t)
	out, err := invoke(t, "", "--profile", "deal", "deal", "host", "join", "--host-dir", hostDir, "--accept-witness", hostTestWitness)
	require.Error(t, err)
	assert.Contains(t, out+err.Error(), "legacy x-deal-v0")
	p, perr := cli.LoadProfile("deal")
	require.NoError(t, perr)
	dir, perr := joinedHost(p)
	require.NoError(t, perr)
	assert.Empty(t, dir, "a refused join changes nothing")
}

// A profile with checkpoints still queued for its own witness cannot join:
// they would never reach it.
func TestAProfileWithPendingCheckpointsCannotJoinAHost(t *testing.T) {
	dealTestEnv(t, t.TempDir())
	now := clockAt(t, time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC))
	hostDir, _, _ := hostWith(t)
	endpoint, _ := countingWitness(t)
	out, err := invoke(t, "", "deal", "init", "--profile", "solo", "--dir", filepath.Join(t.TempDir(), "solo"), "--no-witness")
	require.NoError(t, err, out)
	p, err := cli.LoadProfile("solo")
	require.NoError(t, err)
	p.Checkpoint.Endpoint, p.Checkpoint.PublicKey = endpoint, hex.EncodeToString(make([]byte, 32))
	require.NoError(t, cli.SaveProfile(p, true))
	*now = now.Add(6 * time.Minute)
	out, err = invoke(t, "", "--profile", "solo", "deal", "tick", "--deliver-for", "2s")
	require.NoError(t, err, out)
	require.Contains(t, out, `"state":"ticked"`)
	out, err = invoke(t, "", "--profile", "solo", "deal", "host", "join", "--host-dir", hostDir, "--accept-witness", hostTestWitness)
	require.Error(t, err)
	assert.Contains(t, out+err.Error(), "queued for its own witness")
}

// A member's readers trust the host's witness and, beside it, the profile's own.
func TestAMembersDirectoryHoldsTheHostsWitnessAndItsOwn(t *testing.T) {
	dealTestEnv(t, t.TempDir())
	hostDir, witnessKey, _ := hostWith(t)
	joinedProfile(t, "member", hostDir)
	p, err := cli.LoadProfile("member")
	require.NoError(t, err)
	dir, err := pinnedWitnessDirectory(p)
	require.NoError(t, err)
	_, hostRow := dir.RowFor(hostTestWitness)
	_, ownRow := dir.RowFor("https://own.test")
	assert.True(t, hostRow, "the host's witness is trusted")
	assert.False(t, ownRow, "the profile has none of its own")
	p.Checkpoint.Endpoint, p.Checkpoint.PublicKey = "https://own.test", hex.EncodeToString(make([]byte, 32))
	dir, err = pinnedWitnessDirectory(p)
	require.NoError(t, err)
	_, hostRow = dir.RowFor(hostTestWitness)
	_, ownRow = dir.RowFor("https://own.test")
	assert.True(t, hostRow && ownRow, "its own pin stays for receipts held from before it joined")
	_ = witnessKey
}

// The scheduler's next run is the earlier of the profile's tick and the host's.
func TestAMembersDueIsTheEarlierOfItsOwnAndTheHosts(t *testing.T) {
	dealTestEnv(t, t.TempDir())
	clockAt(t, time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC))
	hostDir, _, _ := hostWith(t)
	joinedProfile(t, "member", hostDir)
	out, err := invoke(t, "", "--profile", "member", "deal", "tick")
	require.NoError(t, err, out)
	m := lastJSON(t, out)
	require.Contains(t, m, "host_due")
	due, err := time.Parse(time.RFC3339, m["due"].(string))
	require.NoError(t, err)
	hostDue, err := time.Parse(time.RFC3339, m["host_due"].(string))
	require.NoError(t, err)
	assert.False(t, due.After(hostDue), "the host's 1m cadence is served, not the profile's 5m")
}

// A run's delivery budget bounds its requests to the host's witness, and with
// less than the delivery floor left nothing is claimed or sent.
func TestAMembersTickKeepsToItsDeliveryBudget(t *testing.T) {
	for name, c := range map[string]struct {
		budget   string
		sends    bool
		receipt  string
		maxTotal time.Duration
	}{
		// The send hangs for 30s unless the budget cuts it, so a limit well under 30s still shows the
		// budget bounds the run; the headroom over the budget keeps a loaded runner from failing it
		// (evidencebook#1673).
		"under the floor": {"1s", false, "", 20 * time.Second},
		"over the floor":  {"3s", true, "pending", 25 * time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			dealTestEnv(t, t.TempDir())
			clockAt(t, time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC))
			hostDir, _, _ := hostWith(t)
			joinedProfile(t, "member", hostDir)
			old := dealSendToHostWitness
			runStart := time.Now()
			oldNow := dealDeliverNow
			dealDeliverNow = func() time.Time { return runStart }
			t.Cleanup(func() { dealDeliverNow = oldNow })
			var sent atomic.Int32
			dealSendToHostWitness = func(ctx context.Context, _ hostSettings, _ []byte) (evidencebook.WitnessReceipt, error) {
				sent.Add(1)
				// The request's deadline is exactly the budget past the run's start, whatever the load: a
				// send given a longer one would pass the loose wall-clock limit below.
				budget, _ := time.ParseDuration(c.budget)
				dl, ok := ctx.Deadline()
				assert.True(t, ok, "the request has a deadline")
				assert.True(t, dl.Equal(runStart.Add(budget)), "the deadline is the delivery budget: %v", dl)
				select {
				case <-ctx.Done():
					return evidencebook.WitnessReceipt{}, ctx.Err()
				case <-time.After(30 * time.Second):
					return evidencebook.WitnessReceipt{}, nil
				}
			}
			t.Cleanup(func() { dealSendToHostWitness = old })
			start := time.Now()
			out, err := invoke(t, "", "--profile", "member", "deal", "tick", "--deliver-for", c.budget)
			require.NoError(t, err, out)
			assert.Less(t, time.Since(start), c.maxTotal)
			m := lastJSON(t, out)
			assert.Equal(t, c.sends, sent.Load() > 0)
			assert.Equal(t, c.sends, m["host_request"])
			if c.sends {
				assert.Equal(t, c.receipt, m["host_receipt"])
			}
		})
	}
}

// The host's token file is kept as an absolute path and must be an
// owner-protected regular file with a token in it.
func TestAHostsTokenFileIsCheckedAndKeptAbsolute(t *testing.T) {
	dealTestEnv(t, t.TempDir())
	witnessKey, _ := hostWitness(t)
	dir := t.TempDir()
	run := func(token string, mode os.FileMode) (string, error) {
		path := filepath.Join(dir, "token")
		_ = os.Remove(path)
		require.NoError(t, os.WriteFile(path, []byte(token), mode))
		require.NoError(t, os.Chmod(path, mode))
		return invoke(t, "", "deal", "host", "init", "--dir", filepath.Join(t.TempDir(), "h"), "--witness-url", hostTestWitness, "--witness-key", hex.EncodeToString(witnessKey), "--token-file", path)
	}
	_, err := run("secret\n", 0o644)
	assert.Error(t, err, "a token file others can read is refused")
	_, err = run("  \n", 0o600)
	assert.Error(t, err, "an empty token is refused")
	_, err = run("secret\n", 0o600)
	assert.NoError(t, err)
	// A relative path is made absolute where it is given.
	cwd, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(dir))
	t.Cleanup(func() { _ = os.Chdir(cwd) })
	h := filepath.Join(t.TempDir(), "rel")
	out, err := invoke(t, "", "deal", "host", "init", "--dir", h, "--witness-url", hostTestWitness, "--witness-key", hex.EncodeToString(witnessKey), "--token-file", "token")
	require.NoError(t, err, out)
	hs, _, err := readHost(h)
	require.NoError(t, err)
	assert.True(t, filepath.IsAbs(hs.TokenFile), hs.TokenFile)
}

// A SCRAPI witness is refused at init: the host sends CLL checkpoints.
func TestAHostRefusesAScrapiWitness(t *testing.T) {
	dealTestEnv(t, t.TempDir())
	_, err := invoke(t, "", "deal", "host", "init", "--dir", filepath.Join(t.TempDir(), "h"), "--witness-url", "scrapi+https://witness.example", "--witness-key", hex.EncodeToString(make([]byte, 32)))
	assert.Error(t, err)
}

// An init that stopped after it made the key is finished by running it again,
// with the same key.
func TestAnInterruptedHostInitIsFinishedWithTheSameKey(t *testing.T) {
	dealTestEnv(t, t.TempDir())
	witnessKey, _ := hostWitness(t)
	dir := filepath.Join(t.TempDir(), "h")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	seed := strings.Repeat("ab", 32)
	require.NoError(t, os.WriteFile(filepath.Join(dir, hostSeedFile), []byte(seed), 0o600))
	out, err := invoke(t, "", "deal", "host", "init", "--dir", dir, "--witness-url", hostTestWitness, "--witness-key", hex.EncodeToString(witnessKey))
	require.NoError(t, err, out)
	got, err := os.ReadFile(filepath.Join(dir, hostSeedFile))
	require.NoError(t, err)
	assert.Equal(t, seed, string(got), "the key is the one that was there")
	_, err = invoke(t, "", "deal", "host", "init", "--dir", dir, "--witness-url", hostTestWitness, "--witness-key", hex.EncodeToString(witnessKey))
	assert.Error(t, err, "an established host is not initialized again")
}

// The request goes to the witness's /checkpoints with the host's token, through
// the transport a profile's own requests use, and its receipt is read.
func TestTheHostsRequestReachesAWitnessOverHTTPS(t *testing.T) {
	_, wkey, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	var auth atomic.Value
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth.Store(r.Header.Get("Authorization"))
		assert.Equal(t, "/checkpoints", r.URL.Path)
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		record, err := checkpoint.ParseRecord(body)
		require.NoError(t, err)
		entry, err := record.EntryHash()
		require.NoError(t, err)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"receipt_b64": base64.StdEncoding.EncodeToString(mintReceiptAt(t, entry, wkey, time.Time{})),
			"entry_hash":  hex.EncodeToString(entry), "entry_hash_scheme": "legacy", "leaf_index": 0, "tree_size": 1,
		})
	}))
	t.Cleanup(srv.Close)
	old := hostTransportBase
	hostTransportBase = srv.Client().Transport
	t.Cleanup(func() { hostTransportBase = old })
	token := filepath.Join(t.TempDir(), "token")
	require.NoError(t, os.WriteFile(token, []byte("s3cret\n"), 0o600))

	// A signed checkpoint: the vector copy's shelf checkpoint.
	raw, err := os.ReadFile(filepath.Join(witnessedVectors, "proof.json"))
	require.NoError(t, err)
	var vector entryProof
	require.NoError(t, json.Unmarshal(raw, &vector))
	got, err := sendToHostWitness(t.Context(), hostSettings{Endpoint: srv.URL, TokenFile: token}, vector.StampProof.ShelfCheckpoint)
	require.NoError(t, err)
	assert.Equal(t, srv.URL, got.TSURL)
	assert.NotEmpty(t, got.Receipt)
	assert.Equal(t, "Bearer s3cret", auth.Load())
}

// Keys at one witness URL are one row, so an old key does not hide a newer one.
func TestKeysAtOneWitnessURLShareARow(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(witnessedVectors, "proof.json"))
	require.NoError(t, err)
	var vector entryProof
	require.NoError(t, json.Unmarshal(raw, &vector))
	record, err := checkpoint.ParseRecord(vector.StampProof.ShelfCheckpoint)
	require.NoError(t, err)
	entry, err := record.EntryHash()
	require.NoError(t, err)
	oldPub, oldKey, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	newPub, newKey, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	dir, err := directoryOf([][2]string{{hostTestWitness, hex.EncodeToString(oldPub)}, {hostTestWitness + "/", hex.EncodeToString(newPub)}})
	require.NoError(t, err)
	for name, key := range map[string]ed25519.PrivateKey{"old": oldKey, "new": newKey} {
		rc := evidencebook.WitnessReceipt{TSURL: hostTestWitness, EntryHash: hex.EncodeToString(entry), Receipt: mintReceiptAt(t, entry, key, time.Time{}), TreeSize: 1}
		check, _, err := evidencebook.VerifyWitnessReceipt(vector.StampProof.ShelfCheckpoint, rc, dir)
		require.NoError(t, err, name)
		assert.Equal(t, evidencebook.WitnessVerified, check.State, "%s: %s", name, check.Reason)
	}
}

// A refused delivery marked for a re-anchor is outstanding work too: a profile
// with one cannot join.
func TestAProfileWithAReanchorDueCannotJoinAHost(t *testing.T) {
	dealTestEnv(t, t.TempDir())
	now := clockAt(t, time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC))
	hostDir, _, _ := hostWith(t)
	endpoint, _ := countingWitness(t)
	out, err := invoke(t, "", "deal", "init", "--profile", "solo", "--dir", filepath.Join(t.TempDir(), "solo"), "--no-witness")
	require.NoError(t, err, out)
	p, err := cli.LoadProfile("solo")
	require.NoError(t, err)
	p.Checkpoint.Endpoint, p.Checkpoint.PublicKey = endpoint, hex.EncodeToString(make([]byte, 32))
	require.NoError(t, cli.SaveProfile(p, true))
	*now = now.Add(6 * time.Minute)
	tick, err := invoke(t, "", "--profile", "solo", "deal", "tick", "--deliver-for", "2s")
	require.NoError(t, err, tick)
	size := uint64(lastJSON(t, tick)["checkpoint"].(float64))
	service, err := cli.ServiceID(p)
	require.NoError(t, err)
	target, err := openOwnedTarget(t.Context(), p, cli.UseCLL, &dealStoreLock{held: true})
	require.NoError(t, err)
	state, err := target.Log.GetWitness(t.Context(), service, size)
	require.NoError(t, err)
	refused := state
	refused.Permanent = true
	refused.LastError = "witness returned HTTP 400: checkpoint submission failed (the witness answered HTTP 403); response details suppressed"
	refused.Marks = marksFromCause(refused.LastError)
	require.NoError(t, target.Log.CommitWitness(t.Context(), state.Attempts, refused))
	require.NoError(t, target.Close())
	out, err = invoke(t, "", "--profile", "solo", "deal", "host", "join", "--host-dir", hostDir, "--accept-witness", hostTestWitness)
	require.Error(t, err)
	assert.Contains(t, out+err.Error(), "queued for its own witness")
}

// A seed that is not a readable key is not taken for the host's key.
func TestAnUnreadableHostSeedIsRefused(t *testing.T) {
	dealTestEnv(t, t.TempDir())
	witnessKey, _ := hostWitness(t)
	dir := filepath.Join(t.TempDir(), "h")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, hostSeedFile), nil, 0o600))
	_, err := invoke(t, "", "deal", "host", "init", "--dir", dir, "--witness-url", hostTestWitness, "--witness-key", hex.EncodeToString(witnessKey))
	require.Error(t, err)
	_, statErr := os.Lstat(filepath.Join(dir, hostSettingsFile))
	assert.True(t, os.IsNotExist(statErr), "no settings are written over a bad key")
}
