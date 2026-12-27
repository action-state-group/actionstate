// SPDX-License-Identifier: Apache-2.0

// Package studioreplay tests scripts/studio-replay-v1.sh, the x-deal-v1 replay of the Terms Pack
// Studio's ten sticker trades (evidencebook#1344), as two parties run it: a seller and a buyer,
// each its own profile and store, and a referee profile, all through the built capsulectl and the
// built deal plugin. `deal canary run` is one party and does not stand in for it.
package studioreplay

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/deal/go/standardhistory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/internal/plugin/testtmp"
)

func TestMain(m *testing.M) { os.Exit(testtmp.Run(m)) }

// bins is the directory holding capsulectl, with the deal plugin in bins/plugins.
func bins(t *testing.T) string {
	t.Helper()
	dir, err := testtmp.MkdirTemp("studio-bin-")
	require.NoError(t, err)
	plugins := filepath.Join(dir, "plugins")
	require.NoError(t, os.Mkdir(plugins, 0o700))
	for path, pkg := range map[string]string{
		filepath.Join(dir, "capsulectl.real"):     "github.com/action-state-group/capsule-evidence/capsulectl/cmd/capsulectl",
		filepath.Join(plugins, "capsulectl-deal"): "github.com/action-state-group/actionstate/deal/go/cmd/capsulectl-deal",
	} {
		// One stamp for the core and the plugins, as a release build gives them:
		// a plugin built for another core version is warned about on every run.
		out, err := testtmp.Exec("go", "build", "-ldflags", "-X github.com/action-state-group/capsule-evidence/capsulectl/cli.CLIVersion=v0.0.0-test", "-o", path, pkg)
		require.NoError(t, err, string(out))
	}
	require.NoError(t, os.WriteFile(filepath.Join(dir, "capsulectl"), []byte(retryingLauncher), 0o700))
	return dir
}

// retryingLauncher stands in for capsulectl on the replay's PATH. capsule-cli kills a plugin that has
// not answered its metadata handshake within a hard-coded 3 seconds, which a loaded machine can
// exceed (evidencebook#1673). That failure comes before the command runs, though cli.Exit still
// writes a narration error object to stdout, so both stdout and stderr are buffered per attempt and
// discarded on retry; any other failure, and a failure that persists through every attempt, passes
// through unchanged.
const retryingLauncher = `#!/bin/bash
real="$(dirname "$0")/capsulectl.real"
out=$(mktemp) || exit 1
err=$(mktemp) || exit 1
trap 'rm -f "$out" "$err"' EXIT
for attempt in 1 2 3 4 5; do
  "$real" "$@" >"$out" 2>"$err"; rc=$?
  if [ "$rc" -eq 0 ] || ! grep -q 'could not complete its start-up check (cli-plugin-metadata, signal: killed' "$err" || [ "$attempt" -eq 5 ]; then
    cat "$out"
    cat "$err" >&2
    exit "$rc"
  fi
done
`

// replay runs scripts/studio-replay-v1.sh with the built capsulectl on PATH.
type replay struct {
	t                    *testing.T
	env                  []string
	seller, buyer, ref   string
	script, fixture, dir string
	bin                  string
}

func newReplay(t *testing.T) *replay {
	t.Helper()
	b := bins(t)
	home, err := testtmp.MkdirTemp("studio-homes-")
	require.NoError(t, err)
	r := &replay{t: t, dir: home, bin: b, script: "../studio-replay-v1.sh", fixture: "../../testdata/studio/sticker-trades.json"}
	r.seller, r.buyer, r.ref = filepath.Join(home, "seller"), filepath.Join(home, "buyer"), filepath.Join(home, "referee")
	r.env = append(os.Environ(), "PATH="+b+string(os.PathListSeparator)+os.Getenv("PATH"), "CAPSULECTL_PLUGIN_ROOTS="+filepath.Join(b, "plugins"))
	return r
}

func (r *replay) command(args ...string) *exec.Cmd {
	cmd := exec.Command("bash", append([]string{r.script}, args...)...)
	cmd.Env = r.env
	return cmd
}

func (r *replay) run(args ...string) ([]byte, error) { return r.command(args...).CombinedOutput() }

func (r *replay) stage(mode string, extra ...string) []byte {
	r.t.Helper()
	// The result is stdout alone: capsulectl prints its notice about older readers on stderr.
	cmd := r.command(append([]string{mode, r.fixture, r.seller, r.buyer, r.ref}, extra...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	require.NoError(r.t, err, "%s%s", out, &stderr)
	return out
}

// deal runs capsulectl deal VERB... on the profile `deal` under one party's config home.
func (r *replay) deal(home string, args ...string) map[string]any {
	r.t.Helper()
	out, err := r.capsulectl(home, args...)
	require.NoError(r.t, err, "deal %v: %s", args, out)
	var v map[string]any
	require.NoError(r.t, json.Unmarshal(out, &v), string(out))
	return v
}

// row is the report row of a deal, as one party's book reads it.
func (r *replay) row(home, dealID, id string) map[string]any {
	r.t.Helper()
	rep := r.deal(home, "report", "--deal", dealID)["report"].(map[string]any)
	for _, x := range rep["rows"].([]any) {
		if row := x.(map[string]any); row["id"] == id {
			return row
		}
	}
	require.Failf(r.t, "no such row", "%s has no row %s", dealID, id)
	return nil
}

type historyCard struct {
	InWindow struct {
		Counted int `json:"counted"`
	} `json:"in_window"`
	Outcomes struct {
		DidNotHold int `json:"did_not_hold"`
		Undecided  int `json:"undecided"`
	} `json:"outcomes"`
	Disputes map[string]struct {
		ByOutcome map[string]int `json:"by_outcome"`
	} `json:"disputes"`
}

// historyCard writes one party's own History card (`standard-history card`, as of a checkpoint
// cut after the declaration) and returns it with the deal entries its bundle holds beside it.
func (r *replay) historyCard(home string) (historyCard, []standardhistory.Deal) {
	r.t.Helper()
	r.deal(home, "standard-history", "declare", "--holder-kind", "node")
	r.deal(home, "tick", "--now")
	out := filepath.Join(r.dir, filepath.Base(home)+"-card.json")
	r.deal(home, "standard-history", "card", "--out", out)
	raw, err := os.ReadFile(out)
	require.NoError(r.t, err)
	var bundle struct {
		Disclosures map[string]struct {
			AgentInput json.RawMessage `json:"agent_input"`
		} `json:"disclosures"`
		Extensions struct {
			History struct {
				Deals []standardhistory.Deal `json:"deals"`
			} `json:"x-standard-history/v0"`
		} `json:"extensions"`
	}
	require.NoError(r.t, json.Unmarshal(raw, &bundle))
	for _, d := range bundle.Disclosures {
		var head struct {
			Derivation string `json:"derivation"`
		}
		if json.Unmarshal(d.AgentInput, &head) == nil && head.Derivation == standardhistory.Derivation6 {
			var card historyCard
			require.NoError(r.t, json.Unmarshal(d.AgentInput, &card))
			return card, bundle.Extensions.History.Deals
		}
	}
	require.Fail(r.t, "no History card in the bundle", string(raw))
	return historyCard{}, nil
}

type trade struct {
	Trade                              int    `json:"trade"`
	Deal                               string `json:"deal_id"`
	OfferMinor, CommitMinor, PaidMinor int
	// PayeePaused is whether the pay check said the payee changed.
	PayeePaused bool
}

func (tr *trade) UnmarshalJSON(b []byte) error {
	var raw struct {
		PayeePaused bool   `json:"payee_paused"`
		Trade       int    `json:"trade"`
		Deal        string `json:"deal_id"`
		Offer       int    `json:"offer_minor"`
		Commit      int    `json:"commit_minor"`
		Paid        int    `json:"paid_minor"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	*tr = trade{raw.Trade, raw.Deal, raw.Offer, raw.Commit, raw.Paid, raw.PayeePaused}
	return nil
}

// The seed tells ten trades between two real profiles, leaves the price-changed one open to
// dispute; the dispute, the ruling and both parties' receipt of it follow in the second stage.
func TestTheStudioReplayOnXDealV1(t *testing.T) {
	r := newReplay(t)
	lines := strings.Split(strings.TrimSpace(string(r.stage("seed"))), "\n")
	require.Len(t, lines, 11, "ten trades and the summary")

	var trades []trade
	seen := map[string]bool{}
	for _, l := range lines[:10] {
		var tr trade
		require.NoError(t, json.Unmarshal([]byte(l), &tr), l)
		trades = append(trades, tr)
		assert.False(t, seen[tr.Deal], "one deal per trade")
		seen[tr.Deal] = true
	}
	var summary struct {
		Replayed   int    `json:"replayed"`
		Disputable string `json:"disputable"`
	}
	require.NoError(t, json.Unmarshal([]byte(lines[10]), &summary))
	assert.Equal(t, 10, summary.Replayed)
	require.Equal(t, trades[6].Deal, summary.Disputable, "trade 7 is the one left open to dispute")

	// Each store holds all ten deals, the buyer's under the id its own offer made.
	for _, home := range []string{r.seller, r.buyer} {
		out, err := listDeals(r, home)
		require.NoError(t, err)
		for _, tr := range trades {
			assert.Contains(t, out, tr.Deal)
		}
	}

	// The story of the v0 replay: what each trade offered and what the buyer paid.
	offers := []int{150, 150, 200, 150, 175, 150, 150, 150, 200, 150}
	for i, tr := range trades {
		require.Equal(t, i+1, tr.Trade)
		assert.False(t, tr.PayeePaused, "trade %d: a receiving address is not another payee", tr.Trade)
		assert.Equal(t, offers[i], tr.OfferMinor, "trade %d offer", tr.Trade)
		assert.Equal(t, offers[i], tr.CommitMinor, "trade %d commit", tr.Trade)
		if i == 6 {
			assert.Equal(t, 175, tr.PaidMinor, "trade 7 is paid at the raised price")
		} else {
			assert.Equal(t, offers[i], tr.PaidMinor, "trade %d paid as offered", tr.Trade)
		}
		for _, home := range []string{r.seller, r.buyer} {
			delivered := r.row(home, tr.Deal, "delivered")
			assert.Equal(t, "met", delivered["value"], "trade %d delivered", tr.Trade)
			assert.Equal(t, "agreed_so_far", delivered["status"], "trade %d delivered", tr.Trade)
			charged := r.row(home, tr.Deal, "charged_as_agreed")
			assert.Equal(t, "seller", charged["owed_by"], "trade %d", tr.Trade)
			assert.Equal(t, map[string]any{"price_minor": float64(tr.OfferMinor), "currency": "USD"}, charged["owed"], "trade %d", tr.Trade)
			assert.Equal(t, "not_recomputed", charged["check"], "trade %d", tr.Trade)
			if i == 6 {
				assert.Equal(t, "in_disagreement", charged["status"], "trade 7: the sides read the charge differently")
			} else {
				assert.Equal(t, "agreed_so_far", charged["status"], "trade %d", tr.Trade)
				assert.Equal(t, "met", charged["value"], "trade %d", tr.Trade)
			}
			paid := r.row(home, tr.Deal, "paid_as_agreed")
			owed := paid["owed"].(map[string]any)
			assert.EqualValues(t, tr.OfferMinor, owed["amount_minor"], "trade %d owed", tr.Trade)
			if i == 6 {
				assert.EqualValues(t, 175, tr.PaidMinor)
				assert.Equal(t, "in_disagreement", paid["status"], "trade 7: the buyer paid 175 for a 150 offer")
				assert.Equal(t, "failed", paid["check"], "trade 7: the payment does not match the row")
				assert.Nil(t, paid["ruling"], "trade 7: no ruling yet")
				assert.Empty(t, r.deal(home, "report", "--deal", tr.Deal)["report"].(map[string]any)["disputes"], "trade 7: not disputed by the seed")
			} else {
				assert.Equal(t, "agreed_so_far", paid["status"], "trade %d", tr.Trade)
				assert.Equal(t, "met", paid["value"], "trade %d", tr.Trade)
				assert.Equal(t, "passed", paid["check"], "trade %d: the payment matches the row", tr.Trade)
			}
		}
	}

	// The second stage refuses a deal that is not the disputable one, before it seals anything.
	out, err := r.run("rule", r.fixture, r.seller, r.buyer, r.ref, trades[0].Deal)
	var ee *exec.ExitError
	require.ErrorAs(t, err, &ee, string(out))
	assert.Equal(t, 2, ee.ExitCode(), string(out))
	assert.Contains(t, string(out), "not in_disagreement")
	assert.Empty(t, r.deal(r.buyer, "report", "--deal", trades[0].Deal)["report"].(map[string]any)["disputes"], "nothing was disputed")

	// Second stage: the buyer disputes, the referee rules, both parties keep the ruling.
	ruled := r.stage("rule", summary.Disputable)
	var got struct {
		Ruled, Row, Value, Against, Ruling string
	}
	require.NoError(t, json.Unmarshal(ruled, &got), string(ruled))
	assert.Equal(t, summary.Disputable, got.Ruled)
	assert.Equal(t, "charged_as_agreed", got.Row)
	assert.Equal(t, "not_met", got.Value)
	assert.Equal(t, "seller", got.Against)
	require.Len(t, got.Ruling, 64)

	for _, home := range []string{r.seller, r.buyer} {
		charged := r.row(home, summary.Disputable, "charged_as_agreed")
		ruling, ok := charged["ruling"].(map[string]any)
		require.True(t, ok, "the ruling is on the row in %s's book: %v", filepath.Base(home), charged)
		assert.Equal(t, "ruled", charged["status"], "the ruling settles the row")
		assert.Equal(t, "not_met", charged["value"])
		assert.Equal(t, "not_met", ruling["value"])
		assert.Equal(t, "seller", ruling["against"])
		assert.Equal(t, true, ruling["final"])
		disputes := r.deal(home, "report", "--deal", summary.Disputable)["report"].(map[string]any)["disputes"].([]any)
		require.Len(t, disputes, 1, "one dispute, the buyer's")
		assert.Equal(t, map[string]any{"row": "charged_as_agreed", "claimant": "buyer", "outcome": "for_claimant", "forum": "auto:twin"}, disputes[0])
		// The payment evidence stays on the buyer's own row, which no ruling touches.
		paid := r.row(home, summary.Disputable, "paid_as_agreed")
		assert.Equal(t, "in_disagreement", paid["status"])
		assert.Equal(t, "failed", paid["check"])
		assert.Nil(t, paid["ruling"])
	}
	// The other nine are as the seed left them.
	other := trades[0].Deal
	assert.Equal(t, "agreed_so_far", r.row(r.buyer, other, "paid_as_agreed")["status"])

	// A second rule on the ruled deal is refused: the guard reads the disputed row, not the
	// payment row, which is still in disagreement.
	out, err = r.run("rule", r.fixture, r.seller, r.buyer, r.ref, summary.Disputable)
	require.ErrorAs(t, err, &ee, string(out))
	assert.Equal(t, 2, ee.ExitCode(), string(out))
	assert.Contains(t, string(out), "row charged_as_agreed is ruled")
	assert.Len(t, r.deal(r.buyer, "report", "--deal", summary.Disputable)["report"].(map[string]any)["disputes"], 1)

	// The History cards (evidencebook#1384): the disputed deal counts on both, it is not
	// did_not_hold for the buyer who won it, and it is for the seller (ruling u603 (1)).
	// A card's time is its checkpoint's, cut to the minute, and it counts only deals agreed by
	// then: wait for the next minute, so the checkpoint is after every agreement above.
	time.Sleep(time.Until(time.Now().Truncate(time.Minute).Add(time.Minute)))
	for _, c := range []struct {
		home, outcome, disputes, found string
		didNotHold                     int
	}{{r.buyer, "undecided", "raised", "for", 0}, {r.seller, "did_not_hold", "received", "against", 1}} {
		card, deals := r.historyCard(c.home)
		assert.Equal(t, 10, card.InWindow.Counted, "%s: every deal counts", filepath.Base(c.home))
		assert.Equal(t, c.didNotHold, card.Outcomes.DidNotHold, filepath.Base(c.home))
		assert.Equal(t, 10-c.didNotHold, card.Outcomes.Undecided, filepath.Base(c.home))
		assert.Equal(t, 1, card.Disputes[c.disputes].ByOutcome[c.found], filepath.Base(c.home))
		// A card entry is named by its book, not its deal: the disputed deal is the one with a dispute.
		i := slices.IndexFunc(deals, func(d standardhistory.Deal) bool { return len(d.Disputes) > 0 })
		require.GreaterOrEqual(t, i, 0, "%s: the disputed deal is on the card", filepath.Base(c.home))
		outcome, _ := standardhistory.Outcome(deals[i].Rows)
		assert.Equal(t, c.outcome, outcome, filepath.Base(c.home))
	}
}

func listDeals(r *replay, home string) (string, error) {
	out, err := r.capsulectl(home, "list")
	return string(out), err
}

// capsulectl runs the built capsulectl (by its path, never one found on the caller's PATH) with
// deal VERB... on the profile `deal` under one party's config home.
func (r *replay) capsulectl(home string, args ...string) ([]byte, error) {
	cmd := exec.Command(filepath.Join(r.bin, "capsulectl"), append([]string{"--profile", "deal", "deal"}, args...)...)
	cmd.Env = append(r.env, "XDG_CONFIG_HOME="+home)
	return cmd.Output()
}

// A script given the wrong arguments or an unreadable fixture stops before it touches a store.
func TestTheStudioReplayRefusesBadArguments(t *testing.T) {
	r := newReplay(t)
	for name, args := range map[string][]string{
		"no arguments":       {},
		"unknown mode":       {"replay", r.fixture, r.seller, r.buyer, r.ref},
		"rule without deal":  {"rule", r.fixture, r.seller, r.buyer, r.ref},
		"seed with a deal":   {"seed", r.fixture, r.seller, r.buyer, r.ref, "deal-1"},
		"no fixture on disk": {"seed", filepath.Join(r.dir, "none.json"), r.seller, r.buyer, r.ref},
	} {
		out, err := r.run(args...)
		var ee *exec.ExitError
		require.ErrorAs(t, err, &ee, name+": "+string(out))
		assert.Equal(t, 2, ee.ExitCode(), name+": "+string(out))
	}
	_, err := os.Stat(filepath.Join(r.seller, "deal-store"))
	assert.True(t, os.IsNotExist(err), "no store was made")
}

// The launcher retries only the killed start-up handshake, and passes every other outcome through.
func TestTheRetryingLauncherRetriesOnlyTheKilledHandshake(t *testing.T) {
	const killed = "x could not complete its start-up check (cli-plugin-metadata, signal: killed)"
	for name, c := range map[string]struct {
		failures int    // runs that fail with stderr before one succeeds
		stderr   string // the failure's stderr
		wantRC   int
		wantRuns int
	}{
		"handshake killed twice then ok":        {2, killed, 0, 3},
		"handshake killed every time":           {99, killed, 1, 5},
		"another failure is not retried":        {99, "boom", 1, 1},
		"a handshake that exits is not retried": {99, "x could not complete its start-up check (cli-plugin-metadata, exit status 2)", 1, 1},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			counter := filepath.Join(dir, "n")
			fake := "#!/bin/bash\nn=$(cat \"$COUNTER\" 2>/dev/null || echo 0); echo $((n+1)) > \"$COUNTER\"\n" +
				"if [ \"$n\" -lt " + strconv.Itoa(c.failures) + " ]; then echo '{\"voice\":\"error\",\"hold\":true}'; echo '" + c.stderr + "' >&2; exit 1; fi\necho ok\n"
			require.NoError(t, os.WriteFile(filepath.Join(dir, "capsulectl.real"), []byte(fake), 0o700))
			require.NoError(t, os.WriteFile(filepath.Join(dir, "capsulectl"), []byte(retryingLauncher), 0o700))
			cmd := exec.Command(filepath.Join(dir, "capsulectl"))
			cmd.Env = append(os.Environ(), "COUNTER="+counter)
			out, err := cmd.Output()
			rc := 0
			if ee, ok := err.(*exec.ExitError); ok {
				rc = ee.ExitCode()
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, c.wantRC, rc, string(out))
			if c.wantRC == 0 {
				assert.Equal(t, "ok", strings.TrimSpace(string(out)), "retried error narration on stdout must be discarded")
			} else {
				assert.Equal(t, `{"voice":"error","hold":true}`, strings.TrimSpace(string(out)), "final failure stdout passes through")
			}
			runs, rerr := os.ReadFile(counter)
			require.NoError(t, rerr)
			assert.Equal(t, strconv.Itoa(c.wantRuns), strings.TrimSpace(string(runs)))
		})
	}
}
