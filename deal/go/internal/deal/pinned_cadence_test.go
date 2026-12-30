// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/cryptotest"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/checkpointed-local-log/go/checkpoint"
	"github.com/action-state-group/checkpointed-local-log/go/cll"
	"github.com/stretchr/testify/require"
)

type pg4CadenceFixture struct {
	Target          string                    `json:"target"`
	PureHelpers     pg4CadencePureSection     `json:"pure_helpers"`
	ProfileAndWords []pg4CadenceProfileCase   `json:"profile_and_words"`
	Staleness       []pg4CadenceStalenessCase `json:"staleness"`
	TicksAtSizes    []pg4TicksAtSizesCase     `json:"ticks_at_sizes"`
	WitnessStates   []pg4WitnessStateCase     `json:"witness_states"`
	WithReanchorDue []pg4ReanchorCase         `json:"with_reanchor_due"`
	DeliverCadence  []pg4DeliverCadenceCase   `json:"deliver_cadence"`
	TickNoWitness   []pg4TickCase             `json:"tick_no_witness"`
	CLITick         []pg4TickCase             `json:"cli_tick"`
}

type pg4CadencePureSection struct {
	RandomHex         []pg4StringCase    `json:"random_hex"`
	LocalOnly         []pg4LocalOnlyCase `json:"local_only"`
	TrimEndpoint      []pg4StringCase    `json:"trim_endpoint"`
	WitnessUnverified pg4JCSCase         `json:"witness_unverified"`
	BundleValue       pg4JCSCase         `json:"bundle_value"`
	AboutDuration     []pg4StringCase    `json:"about_duration"`
	MMRLeafCount      []pg4MMRLeafCase   `json:"mmr_leaf_count"`
	TickStalenessLine []pg4StringCase    `json:"tick_staleness_line"`
}

type pg4LocalOnlyCase struct {
	Name           string `json:"name"`
	EndpointAfter  string `json:"endpoint_after"`
	PublicKeyAfter string `json:"public_key_after"`
	LogIDAfter     string `json:"log_id_after"`
}

type pg4MMRLeafCase struct {
	Size   uint64 `json:"size"`
	Leaves uint64 `json:"leaves"`
}

type pg4CadenceProfileCase struct {
	Name         string `json:"name"`
	LogID        string `json:"log_id,omitempty"`
	CadenceWords string `json:"cadence_words,omitempty"`
	Error        string `json:"error,omitempty"`
}

type pg4CadenceStalenessCase struct {
	Name         string `json:"name"`
	HasTick      bool   `json:"has_tick"`
	TickN        uint64 `json:"tick_n,omitempty"`
	Line         string `json:"line,omitempty"`
	AssuranceJCS string `json:"assurance_jcs,omitempty"`
}

type pg4TicksAtSizesCase struct {
	Name string `json:"name"`
	JCS  string `json:"jcs"`
}

type pg4CheckpointSummary struct {
	LogID     string `json:"log_id"`
	MMRSize   uint64 `json:"mmr_size"`
	Root      string `json:"root"`
	KeyID     string `json:"key_id"`
	Timestamp string `json:"timestamp"`
	SHA256    string `json:"sha256"`
}

type pg4WitnessStateCase struct {
	Name          string                `json:"name"`
	StateJCS      string                `json:"state_jcs,omitempty"`
	StateSHA256   string                `json:"state_sha256,omitempty"`
	ChainVerifies *bool                 `json:"chain_verifies,omitempty"`
	CheckpointCut *pg4CheckpointSummary `json:"checkpoint_cut,omitempty"`
	ErrorKind     string                `json:"error_kind,omitempty"`
	Error         string                `json:"error,omitempty"`
	SafeError     string                `json:"safe_error,omitempty"`
}

type pg4WitnessRowSummary struct {
	WitnessID      string `json:"witness_id"`
	CheckpointSize uint64 `json:"checkpoint_size"`
	Attempts       uint64 `json:"attempts"`
	Permanent      bool   `json:"permanent"`
	HTTPStatus     int    `json:"http_status"`
	LastError      string `json:"last_error,omitempty"`
	HasReceipt     bool   `json:"has_receipt"`
}

type pg4ReanchorCase struct {
	Name string                 `json:"name"`
	Rows []pg4WitnessRowSummary `json:"rows"`
}

type pg4DeliverCadenceCase struct {
	Name               string   `json:"name"`
	Delivered          []uint64 `json:"delivered"`
	DeliveredTicksJCS  string   `json:"delivered_ticks_jcs"`
	PendingJCS         string   `json:"pending_jcs"`
	TickWitnessed      []bool   `json:"tick_witnessed,omitempty"`
	WitnessCalls       int64    `json:"witness_calls,omitempty"`
	SecondRowPermanent *bool    `json:"second_row_permanent,omitempty"`
	SecondRowMarkNames []string `json:"second_row_mark_names,omitempty"`
}

type pg4TickCase struct {
	Name                      string   `json:"name"`
	OutputJCS                 string   `json:"output_jcs,omitempty"`
	OutputSHA256              string   `json:"output_sha256,omitempty"`
	CutTickN                  uint64   `json:"cut_tick_n,omitempty"`
	UnstatedBooks             []string `json:"unstated_books,omitempty"`
	CoveredStepCheckpointTime string   `json:"covered_step_checkpoint_time,omitempty"`
	ScheduleRunning           *bool    `json:"schedule_running,omitempty"`
	SchedCallsBeforeQuiet     *int64   `json:"sched_calls_before_quiet,omitempty"`
	SchedCallsAfterQuiet      *int64   `json:"sched_calls_after_quiet,omitempty"`
	LiveBefore                []string `json:"live_before,omitempty"`
	LiveAfter                 []string `json:"live_after,omitempty"`
	ErrorKind                 string   `json:"error_kind,omitempty"`
	Error                     string   `json:"error,omitempty"`
	SafeError                 string   `json:"safe_error,omitempty"`
}

// pg4FailingStatusProvider is an evidencebook.StatusProvider that fails for
// named log IDs so s.tick produces a known non-zero TickResult.Unstated map
// without patching package variables.
type pg4FailingStatusProvider struct {
	fail map[string]bool
}

func (f pg4FailingStatusProvider) Values(_ context.Context, _, logID string) (string, evidencebook.LinkValue, json.RawMessage, bool, error) {
	if f.fail[logID] {
		return "", evidencebook.LinkValue{}, nil, false, errors.New("synthetic status failure")
	}
	return "pg4-status", evidencebook.LinkValue{}, json.RawMessage(`{"ok":true}`), true, nil
}

func TestPinnedCadence(t *testing.T) {
	ctx := t.Context()
	cryptotest.SetGlobalRandom(t, pg4Seed("TestPinnedCadence"))

	fix := pg4CadenceFixture{
		Target: "deal/go/internal/deal/deal_cadence.go",
	}

	// 1. Pure helpers.
	{
		h8, err := randomHex(8)
		require.NoError(t, err)
		h0, err := randomHex(0)
		require.NoError(t, err)
		fix.PureHelpers.RandomHex = []pg4StringCase{
			{Name: "len_8", Value: h8},
			{Name: "len_0", Value: h0},
		}

		pWith := cli.Profile{Name: "p", LogID: "deal/cadence/p"}
		pWith.Checkpoint.Endpoint = "https://witness.example/"
		pWith.Checkpoint.PublicKey = "abcd"
		lo := localOnly(pWith)
		fix.PureHelpers.LocalOnly = []pg4LocalOnlyCase{
			{Name: "clears_endpoint_keeps_key_and_log", EndpointAfter: lo.Checkpoint.Endpoint, PublicKeyAfter: lo.Checkpoint.PublicKey, LogIDAfter: lo.LogID},
		}

		for _, tc := range []struct{ name, in string }{
			{"empty", ""},
			{"no_slash", "https://witness.example"},
			{"one_slash", "https://witness.example/"},
			{"many_slashes", "https://witness.example///"},
			{"only_slashes", "///"},
		} {
			fix.PureHelpers.TrimEndpoint = append(fix.PureHelpers.TrimEndpoint, pg4StringCase{Name: tc.name, Value: trimEndpoint(tc.in)})
		}

		wuJCS, wuSum := pg4JCS(t, witnessUnverified())
		fix.PureHelpers.WitnessUnverified = pg4JCSCase{Name: "witness_unverified", JCS: wuJCS, SHA256: wuSum}

		bv, err := bundleValue(map[string]any{"count": 7, "nested": map[string]any{"size": uint64(42)}, "label": "ok"})
		require.NoError(t, err)
		_, isNum := bv["count"].(json.Number)
		require.True(t, isNum, "bundleValue must decode numbers as json.Number")
		bvJCS, bvSum := pg4JCS(t, bv)
		fix.PureHelpers.BundleValue = pg4JCSCase{Name: "bundle_value_json_number", JCS: bvJCS, SHA256: bvSum}

		for _, tc := range []struct {
			name string
			d    time.Duration
		}{
			{"zero", 0},
			{"30s", 30 * time.Second},
			{"90s", 90 * time.Second},
			{"7m", 7 * time.Minute},
			{"1h", time.Hour},
			{"1h10m", time.Hour + 10*time.Minute},
			{"1h0m30s", time.Hour + 30*time.Second},
		} {
			fix.PureHelpers.AboutDuration = append(fix.PureHelpers.AboutDuration, pg4StringCase{Name: tc.name, Value: aboutDuration(tc.d)})
		}

		for _, sz := range []uint64{0, 1, 3, 4, 7, 8, 10, 15, 19, 100, 1023} {
			fix.PureHelpers.MMRLeafCount = append(fix.PureHelpers.MMRLeafCount, pg4MMRLeafCase{Size: sz, Leaves: mmrLeafCount(sz)})
		}

		lastAt := time.Date(2026, 2, 10, 12, 0, 0, 0, time.UTC)
		for _, tc := range []struct {
			name     string
			interval time.Duration
			now      time.Time
			witness  bool
		}{
			{"zero_interval", 0, lastAt.Add(time.Hour), true},
			{"within_two_intervals", 5 * time.Minute, lastAt.Add(9 * time.Minute), true},
			{"exact_two_intervals_boundary", 5 * time.Minute, lastAt.Add(10 * time.Minute), true},
			{"clock_behind_last", 5 * time.Minute, lastAt.Add(-time.Minute), true},
			{"stale_without_witness", 5 * time.Minute, lastAt.Add(11 * time.Minute), false},
			{"stale_with_witness", 5 * time.Minute, lastAt.Add(11 * time.Minute), true},
		} {
			fix.PureHelpers.TickStalenessLine = append(fix.PureHelpers.TickStalenessLine, pg4StringCase{
				Name:  tc.name,
				Value: tickStalenessLine(lastAt, tc.interval, tc.now, tc.witness),
			})
		}
	}

	// 2. cadenceProfile, cadenceWords, dealIDs.
	{
		// Existing LogID preserved.
		p1 := newPG4Party(t, "pg4-cad-prof1", "existing", true)
		gotP1, err := p1.session.cadenceProfile()
		require.NoError(t, err)
		fix.ProfileAndWords = append(fix.ProfileAndWords, pg4CadenceProfileCase{
			Name:         "existing_log_id_kept",
			LogID:        gotP1.LogID,
			CadenceWords: p1.session.cadenceWords(),
		})

		// Empty LogID generates deterministic deal-cadence/<hex> and persists it to disk.
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		p2 := newPG4Party(t, "pg4-cad-prof2", "empty-log", true)
		p2.session.p.LogID = ""
		p2.session.p.Cadence.Interval = "10m"
		p2.session.p.Cadence.Jitter = "3m"
		require.NoError(t, cli.SaveProfile(p2.session.p, false))
		// newestTick must NOT create or persist a LogID when p.LogID == "".
		_, hasNoLog, ntErr := p2.session.newestTick(ctx)
		require.NoError(t, ntErr)
		require.False(t, hasNoLog)
		reloadedBefore, lErr := cli.LoadProfile(p2.session.p.Name)
		require.NoError(t, lErr)
		require.Empty(t, reloadedBefore.LogID, "newestTick must not save profile or assign LogID")

		gotP2, err := p2.session.cadenceProfile()
		require.NoError(t, err)
		reloadedAfter, lErr := cli.LoadProfile(p2.session.p.Name)
		require.NoError(t, lErr)
		require.Equal(t, gotP2.LogID, reloadedAfter.LogID, "cadenceProfile must persist generated LogID")
		fix.ProfileAndWords = append(fix.ProfileAndWords, pg4CadenceProfileCase{
			Name:         "empty_log_id_assigned",
			LogID:        gotP2.LogID,
			CadenceWords: p2.session.cadenceWords(),
		})

		// Custom interval with zero jitter.
		p3 := newPG4PartyOpts(t, "pg4-cad-prof3", "no-jitter", true, &pg4WitnessOpts{interval: "15m", jitter: "0s"})
		fix.ProfileAndWords = append(fix.ProfileAndWords, pg4CadenceProfileCase{
			Name:         "custom_interval_zero_jitter",
			LogID:        p3.session.p.LogID,
			CadenceWords: p3.session.cadenceWords(),
		})
	}

	// 3. Witness states, chainVerifiesNow, notYetWitnessed, fileWitnessState, fileCheckpointState, ticksAtSizes, stalenessLine, withStaleness, cutCheckpoint, deliverCadence, withReanchorDue.
	witnessKey := pg4Ed25519Key("cadence-witness")
	otherWitnessKey := pg4Ed25519Key("cadence-witness-other")
	witnessEndpoint := "https://witness.example"

	// a) not_configured (no witness endpoint).
	{
		h := pg4SetupV1Deal(t, "cad-not-cfg", 4500, "USD", true, false, false, nil, nil)
		// Seal a deal-book checkpoint statement via cutCheckpoint using d.OwnLogID.
		d, err := h.buyer.session.v1DealOf(ctx, h.dealID)
		require.NoError(t, err)
		require.NotNil(t, d)
		dp := h.buyer.session.p
		dp.LogID = d.OwnLogID
		target, err := openOwnedTarget(ctx, dp, cli.UseCLL, h.buyer.session)
		require.NoError(t, err)
		cpState, err := cutCheckpoint(ctx, dp, target.Log)
		require.NoError(t, err)
		require.NoError(t, target.Close())
		cpRec, err := checkpoint.ParseRecord(cpState.Bytes)
		require.NoError(t, err)
		_, err = cli.SignedCheckpoint(cpState.Bytes)
		require.NoError(t, err)
		require.Equal(t, cpState.Size, cpRec.MMRSize)

		// dealIDs on session (v1 deals live in deal_v1, v0 in index; verify clean return).
		ids, err := h.buyer.session.dealIDs(ctx)
		require.NoError(t, err)
		require.Empty(t, ids)

		ws, err := h.buyer.session.dealWitnessState(ctx, h.dealID, cpState.Bytes)
		require.NoError(t, err)
		jcs, sum := pg4JCS(t, ws)
		fix.WitnessStates = append(fix.WitnessStates, pg4WitnessStateCase{
			Name:        "not_configured",
			StateJCS:    jcs,
			StateSHA256: sum,
			CheckpointCut: &pg4CheckpointSummary{
				LogID:     cpRec.LogID,
				MMRSize:   cpRec.MMRSize,
				Root:      cpRec.Root,
				KeyID:     cpRec.KeyID,
				Timestamp: cpRec.Timestamp.UTC().Format(time.RFC3339),
				SHA256:    pg4SHA256Hex(cpState.Bytes),
			},
		})

		// newestTick / stalenessLine / withStaleness when no tick yet.
		_, hasTick, err := h.buyer.session.newestTick(ctx)
		require.NoError(t, err)
		sl := h.buyer.session.stalenessLine(ctx)
		assur := h.buyer.session.withStaleness(ctx, map[string]any{"text": "Base assurance."})
		assurJCS, _ := pg4JCS(t, assur)
		fix.Staleness = append(fix.Staleness, pg4CadenceStalenessCase{
			Name:         "no_tick_yet",
			HasTick:      hasTick,
			Line:         sl,
			AssuranceJCS: assurJCS,
		})

		// Tick at pg4BaseTime (in the past -> stale relative to wall clock) without witness.
		h.buyer.now = h.buyer.now.Add(10 * time.Minute)
		_, tErr := h.buyer.session.cadence.Tick(ctx, h.buyer.now)
		require.NoError(t, tErr)
		nt, hasTick, err := h.buyer.session.newestTick(ctx)
		require.NoError(t, err)
		sl = h.buyer.session.stalenessLine(ctx)
		assur = h.buyer.session.withStaleness(ctx, map[string]any{"text": "Base assurance."})
		assurJCS, _ = pg4JCS(t, assur)
		fix.Staleness = append(fix.Staleness, pg4CadenceStalenessCase{
			Name:         "stale_tick_no_witness",
			HasTick:      hasTick,
			TickN:        nt.N,
			Line:         sl,
			AssuranceJCS: assurJCS,
		})

		// Tick at pg4FutureTime (in the future -> never stale relative to wall clock).
		_, tErr = h.buyer.session.cadence.Tick(ctx, pg4FutureTime)
		require.NoError(t, tErr)
		ntFut, hasTick, err := h.buyer.session.newestTick(ctx)
		require.NoError(t, err)
		slFut := h.buyer.session.stalenessLine(ctx)
		assurFut := h.buyer.session.withStaleness(ctx, map[string]any{"text": "Base assurance."})
		assurFutJCS, _ := pg4JCS(t, assurFut)
		fix.Staleness = append(fix.Staleness, pg4CadenceStalenessCase{
			Name:         "future_tick_not_stale",
			HasTick:      hasTick,
			TickN:        ntFut.N,
			Line:         slFut,
			AssuranceJCS: assurFutJCS,
		})
	}

	// b) Configured witness: scheduled -> pending -> deliverCadence (budget<floor) -> witnessed (all) -> fileWitnessState -> witnessed (part) -> unverified (rotated key).
	{
		wopts := &pg4WitnessOpts{
			endpoint: witnessEndpoint,
			pubHex:   pg4PubHex(witnessKey),
			interval: "5m",
			jitter:   "0s",
		}
		// Use an unmigrated (tree-of-deals) cadence so ticks record Deals leaves
		// and Witnessed populates cadence_witnessed for dealWitnessState / Chain.
		p := newPG4PartyOpts(t, "pg4-cad-wit", "witnessed-flow", false, wopts)
		s := p.session
		service, err := cli.ServiceID(s.p)
		require.NoError(t, err)

		// Append one v0 step on a deal book so dealLogID(pg4DealID) has a checkpoint.
		dealID := pg4DealID
		s.v1 = false
		s.dkey = dealprofile.DealKey(s.secret, dealID)
		_, err = s.db.ExecContext(ctx, `INSERT OR IGNORE INTO deal_keys (deal_id, deal_key) VALUES (?, ?)`, dealID, s.dkey)
		require.NoError(t, err)
		s.dp = s.p
		s.dp.LogID = dealLogID(dealID)
		s.onBook = true
		book, err := s.shelf.Open(ctx, s.dp.LogID)
		require.NoError(t, err)
		s.book = book
		target, err := openOwnedTarget(ctx, s.dp, cli.UseRead, s)
		require.NoError(t, err)
		s.t = target

		appendDealStep := func(evs []sealedEvent, ev dealEvent) ([]sealedEvent, []byte) {
			fixed, fErr := s.fixStep(dealID, evs, ev)
			require.NoError(t, fErr)
			fixed.At = p.now.UTC().Format("2006-01-02T15:04:05Z")
			req, _, rErr := s.stepRequest(evs, fixed, dealCapsuleCurrent)
			require.NoError(t, rErr)
			ts, entry, bErr := s.bookStepEntry(evs, fixed, req.Payload)
			require.NoError(t, bErr)
			entry.Fields = map[string]string{dealprofile.LocalField: entry.Fields[dealprofile.LocalField]}
			rec, aErr := s.appendBook(ctx, ts, req, entry)
			require.NoError(t, aErr)
			evs = append(evs, sealedEvent{CapsuleID: rec.RecordID, Digest: rec.Header.PayloadCommitments[0], Sequence: rec.Seq, Event: fixed})
			cp, cpErr := s.book.Checkpoint(ctx)
			require.NoError(t, cpErr)
			return evs, cp.Statement
		}

		var evs []sealedEvent
		var stmt1 []byte
		evs, stmt1 = appendDealStep(evs, dealEvent{
			Kind: "open",
			Open: &dealOpen{
				Type:    "purchase",
				Records: recordsTyped,
				Who:     dealWho{Name: "Kettle Shop", Domain: "kettle.example"},
				Terms:   dealTerms{Item: "lamp", PriceMinor: pg4Int64Ptr(4500), Currency: "USD"},
			},
			Intent: &dealIntent{Verbatim: "buy lamp", PartyRole: dealRoleBuyer},
		})

		// Verify s.dealIDs returns the v0 deal in the shelf index.
		v0IDs, err := s.dealIDs(ctx)
		require.NoError(t, err)
		require.Equal(t, []string{dealID}, v0IDs)

		// State 1: scheduled (no tick yet).
		wsSched, err := s.dealWitnessState(ctx, dealID, stmt1)
		require.NoError(t, err)
		jcs, sum := pg4JCS(t, wsSched)
		fix.WitnessStates = append(fix.WitnessStates, pg4WitnessStateCase{Name: "scheduled_before_tick", StateJCS: jcs, StateSHA256: sum})

		// deliverCadence with nothing pending -> empty slices, zero network.
		cad, cpProf, err := s.cadenceOf(ctx)
		require.NoError(t, err)
		del0, delT0, pend0, err := s.deliverCadence(ctx, cad, cpProf, service, p.now, true, 0)
		require.NoError(t, err)
		dtJCS, _ := pg4JCS(t, delT0)
		pJCS, _ := pg4JCS(t, pend0)
		fix.DeliverCadence = append(fix.DeliverCadence, pg4DeliverCadenceCase{
			Name:              "empty_queue",
			Delivered:         del0,
			DeliveredTicksJCS: dtJCS,
			PendingJCS:        pJCS,
		})

		// Cut cadence tick 1 at fixed time -> deal is now pending delivery.
		p.now = p.now.Add(10 * time.Minute)
		tick1, err := cad.Tick(ctx, p.now)
		require.NoError(t, err)
		require.True(t, tick1.Ticked)

		wsPend, err := s.dealWitnessState(ctx, dealID, stmt1)
		require.NoError(t, err)
		jcs, sum = pg4JCS(t, wsPend)
		fix.WitnessStates = append(fix.WitnessStates, pg4WitnessStateCase{Name: "pending_after_tick", StateJCS: jcs, StateSHA256: sum})

		// stalenessLine with witness configured (tick1 at 2026-02-10 is > 2 intervals old).
		ntW, hasTickW, err := s.newestTick(ctx)
		require.NoError(t, err)
		slW := s.stalenessLine(ctx)
		assurW := s.withStaleness(ctx, map[string]any{"text": "Base assurance."})
		assurWJCS, _ := pg4JCS(t, assurW)
		fix.Staleness = append(fix.Staleness, pg4CadenceStalenessCase{
			Name:         "stale_tick_with_witness",
			HasTick:      hasTickW,
			TickN:        ntW.N,
			Line:         slW,
			AssuranceJCS: assurWJCS,
		})

		// fileWitnessState before receipt -> not_carried (and missing checkpoint -> not_carried).
		fwMissing, err := s.fileWitnessState(ctx, dealID, map[string]any{})
		require.NoError(t, err)
		jcs, sum = pg4JCS(t, fwMissing)
		fix.WitnessStates = append(fix.WitnessStates, pg4WitnessStateCase{Name: "file_witness_missing_cp_not_carried", StateJCS: jcs, StateSHA256: sum})

		bundle1 := map[string]any{"checkpoint": map[string]any{"cose": base64.RawURLEncoding.EncodeToString(stmt1)}}
		fwPending, err := s.fileWitnessState(ctx, dealID, bundle1)
		require.NoError(t, err)
		jcs, sum = pg4JCS(t, fwPending)
		fix.WitnessStates = append(fix.WitnessStates, pg4WitnessStateCase{Name: "file_witness_pending_not_carried", StateJCS: jcs, StateSHA256: sum})

		// deliverCadence with budget = 1ms (< deliverFloor = 2s) -> zero network, reports not_tried_this_run=true.
		delB, delTB, pendB, err := s.deliverCadence(ctx, cad, cpProf, service, p.now, false, time.Millisecond)
		require.NoError(t, err)
		dtJCS, _ = pg4JCS(t, delTB)
		pJCS, _ = pg4JCS(t, pendB)
		fix.DeliverCadence = append(fix.DeliverCadence, pg4DeliverCadenceCase{
			Name:              "budget_below_floor_not_tried",
			Delivered:         delB,
			DeliveredTicksJCS: dtJCS,
			PendingJCS:        pJCS,
		})

		// Deliver offline receipt for tick 1 -> witnessed (extent: "all").
		pg4DeliverOfflineReceipt(t, p, tick1.Tick.CheckpointSize, witnessKey, p.now)
		wsAll, err := s.dealWitnessState(ctx, dealID, stmt1)
		require.NoError(t, err)
		require.Equal(t, "witnessed", wsAll["state"], "expected witnessed state after offline receipt: %v", wsAll)
		require.Equal(t, "all", wsAll["extent"], "expected extent=all: %v", wsAll)
		verifiesNow, err := chainVerifiesNow(ctx, s.p, service, wsAll)
		require.NoError(t, err)
		require.True(t, verifiesNow, "chainVerifiesNow must return true for valid receipt")
		jcs, sum = pg4JCS(t, wsAll)
		fix.WitnessStates = append(fix.WitnessStates, pg4WitnessStateCase{
			Name:          "witnessed_extent_all",
			StateJCS:      jcs,
			StateSHA256:   sum,
			ChainVerifies: pg4BoolPtr(verifiesNow),
		})

		// fileWitnessState on witnessed checkpoint -> witnessed!
		fwWit, err := s.fileWitnessState(ctx, dealID, bundle1)
		require.NoError(t, err)
		require.Equal(t, "witnessed", fwWit["state"], "fileWitnessState must return witnessed: %v", fwWit)
		jcs, sum = pg4JCS(t, fwWit)
		fix.WitnessStates = append(fix.WitnessStates, pg4WitnessStateCase{Name: "file_witness_witnessed", StateJCS: jcs, StateSHA256: sum})

		// Append step 2 on deal book (not yet ticked) -> dealWitnessState returns witnessed extent="part" with steps_witnessed=1, steps=2, rest.state="scheduled".
		p.now = p.now.Add(2 * time.Minute)
		var stmt2 []byte
		evs, stmt2 = appendDealStep(evs, dealEvent{
			Kind:    "message",
			Message: &dealMessage{From: "user", Text: "please deliver by Friday"},
		})
		wsPart, err := s.dealWitnessState(ctx, dealID, stmt2)
		require.NoError(t, err)
		require.Equal(t, "witnessed", wsPart["state"], "expected witnessed state for extent=part: %v", wsPart)
		require.Equal(t, "part", wsPart["extent"], "expected extent=part: %v", wsPart)
		jcs, sum = pg4JCS(t, wsPart)
		fix.WitnessStates = append(fix.WitnessStates, pg4WitnessStateCase{Name: "witnessed_extent_part", StateJCS: jcs, StateSHA256: sum})

		// Cut tick 2 at fixed time so ticksAtSizes exercises multi-tick walk.
		p.now = p.now.Add(10 * time.Minute)
		tick2, err := cad.Tick(ctx, p.now)
		require.NoError(t, err)
		require.True(t, tick2.Ticked)

		for _, tc := range []struct {
			name  string
			sizes []uint64
		}{
			{"empty", nil},
			{"both_ticks_and_missing", []uint64{tick1.Tick.CheckpointSize, tick2.Tick.CheckpointSize, 999999}},
			{"newest_only", []uint64{tick2.Tick.CheckpointSize}},
		} {
			m, tmErr := ticksAtSizes(ctx, cad, tc.sizes)
			require.NoError(t, tmErr)
			mJCS, _ := pg4JCS(t, m)
			fix.TicksAtSizes = append(fix.TicksAtSizes, pg4TicksAtSizesCase{Name: tc.name, JCS: mJCS})
		}

		// Rotate witness key on profile -> chainVerifiesNow is false and dealWitnessState returns {"state":"unverified"}.
		origPub := s.p.Checkpoint.PublicKey
		s.p.Checkpoint.PublicKey = pg4PubHex(otherWitnessKey)
		verifiesRot, err := chainVerifiesNow(ctx, s.p, service, wsAll)
		require.NoError(t, err)
		require.False(t, verifiesRot)
		wsUnv, err := s.dealWitnessState(ctx, dealID, stmt1)
		require.NoError(t, err)
		require.Equal(t, "unverified", wsUnv["state"])
		jcs, sum = pg4JCS(t, wsUnv)
		fix.WitnessStates = append(fix.WitnessStates, pg4WitnessStateCase{
			Name:          "unverified_after_key_rotation",
			StateJCS:      jcs,
			StateSHA256:   sum,
			ChainVerifies: pg4BoolPtr(verifiesRot),
		})
		s.p.Checkpoint.PublicKey = origPub

		// Changed witness endpoint -> chainVerifiesNow gets cll.ErrNotFound (false) -> {"state":"unverified"}.
		origEp := s.p.Checkpoint.Endpoint
		s.p.Checkpoint.Endpoint = "https://other-witness.example"
		otherService, err := cli.ServiceID(s.p)
		require.NoError(t, err)
		verifiesEp, err := chainVerifiesNow(ctx, s.p, otherService, wsAll)
		require.NoError(t, err)
		require.False(t, verifiesEp)
		wsEpUnv, err := s.dealWitnessState(ctx, dealID, stmt1)
		require.NoError(t, err)
		require.Equal(t, "unverified", wsEpUnv["state"])
		jcs, sum = pg4JCS(t, wsEpUnv)
		fix.WitnessStates = append(fix.WitnessStates, pg4WitnessStateCase{
			Name:          "unverified_after_endpoint_change",
			StateJCS:      jcs,
			StateSHA256:   sum,
			ChainVerifies: pg4BoolPtr(verifiesEp),
		})
		s.p.Checkpoint.Endpoint = origEp

		// Tampered stored witness receipt -> chainVerifiesNow fails cli.VerifyWitness -> {"state":"unverified"}.
		tamperTarget, err := openOwnedTarget(ctx, s.p, cli.UseCLL, s)
		require.NoError(t, err)
		tSt, err := tamperTarget.Log.GetWitness(ctx, service, tick1.Tick.CheckpointSize)
		require.NoError(t, err)
		origReceipt := *tSt.Receipt
		badBytes := append([]byte(nil), origReceipt.Bytes...)
		badBytes[len(badBytes)-1] ^= 0xff
		tSt.Receipt = &cll.WitnessReceiptState{
			Bytes:           badBytes,
			EntryHash:       origReceipt.EntryHash,
			EntryHashScheme: origReceipt.EntryHashScheme,
			LeafIndex:       origReceipt.LeafIndex,
			TreeSize:        origReceipt.TreeSize,
		}
		require.NoError(t, tamperTarget.Log.CommitWitness(ctx, tSt.Attempts, tSt))
		require.NoError(t, tamperTarget.Close())
		verifiesTamper, err := chainVerifiesNow(ctx, s.p, service, wsAll)
		require.NoError(t, err)
		require.False(t, verifiesTamper)
		wsTamper, err := s.dealWitnessState(ctx, dealID, stmt1)
		require.NoError(t, err)
		require.Equal(t, "unverified", wsTamper["state"])
		jcs, sum = pg4JCS(t, wsTamper)
		fix.WitnessStates = append(fix.WitnessStates, pg4WitnessStateCase{
			Name:          "unverified_after_tampered_receipt",
			StateJCS:      jcs,
			StateSHA256:   sum,
			ChainVerifies: pg4BoolPtr(verifiesTamper),
		})

		// withReanchorDue: add a permanent-retriable witness row (HTTP 409 conflict / re-anchor due), verify it is added sorted by CheckpointSize.
		cadTarget, err := openOwnedTarget(ctx, s.p, cli.UseCLL, s)
		require.NoError(t, err)
		st2, err := cadTarget.Log.GetWitness(ctx, service, tick2.Tick.CheckpointSize)
		require.NoError(t, err)
		// Baseline waiting list (none permanent yet).
		baseWait := []cll.WitnessState{{WitnessID: service, CheckpointSize: tick2.Tick.CheckpointSize + 100}}
		out0, err := withReanchorDue(ctx, cadTarget.Log, baseWait, service)
		require.NoError(t, err)
		fix.WithReanchorDue = append(fix.WithReanchorDue, pg4ReanchorCase{Name: "no_permanent_rows", Rows: pg4WitnessRowSummaries(out0)})

		// Commit tick2 as Permanent=true with HTTP 409 conflict (retriable re-anchor: cli.WitnessNotRetried == false).
		reanchor := st2
		reanchor.Attempts = 1
		reanchor.Permanent = true
		reanchor.Marks = cll.WitnessMarks{HTTPStatus: 409}
		reanchor.LastError = "witness returned HTTP 400: " + cli.WitnessFailureBody(409)
		require.NoError(t, cadTarget.Log.CommitWitness(ctx, st2.Attempts, reanchor))
		require.False(t, cli.WitnessNotRetried(reanchor), "HTTP 409 must be retriable for re-anchor")
		out1, err := withReanchorDue(ctx, cadTarget.Log, baseWait, service)
		require.NoError(t, err)
		fix.WithReanchorDue = append(fix.WithReanchorDue, pg4ReanchorCase{Name: "adds_reanchor_sorted", Rows: pg4WitnessRowSummaries(out1)})

		// Commit tick2 as Permanent=true with HTTP 400 (truly not retried: cli.WitnessNotRetried == true) -> must NOT be added.
		notRetried := reanchor
		notRetried.Attempts = 2
		notRetried.Permanent = true
		notRetried.Marks = cll.WitnessMarks{HTTPStatus: 400}
		notRetried.LastError = "witness returned HTTP 400: bad request"
		require.True(t, cli.WitnessNotRetried(notRetried), "HTTP 400 Permanent=true must satisfy WitnessNotRetried")
		require.NoError(t, cadTarget.Log.CommitWitness(ctx, reanchor.Attempts, notRetried))
		out2, err := withReanchorDue(ctx, cadTarget.Log, baseWait, service)
		require.NoError(t, err)
		fix.WithReanchorDue = append(fix.WithReanchorDue, pg4ReanchorCase{Name: "excludes_permanent_not_retried", Rows: pg4WitnessRowSummaries(out2)})
		require.NoError(t, cadTarget.Close())
	}

	// c) Real deliverCadence, s.tick scheduled-send recording (recordScheduledSend),
	//    on-demand non-recording, settleEnded on a closed book deal, and CLI
	//    `deal tick --unless-scheduled` quietTick against an in-process loopback
	//    HTTPS mock witness trusted via SSL_CERT_FILE in a child test process
	//    (zero external network, zero patched package variables).
	{
		var p400FirstSize atomic.Uint64
		srvURL, certPEM, callsOf := pg4StartMockWitnessRouter(t, witnessKey, pg4BaseTime, map[string]func(int, []byte) (int, string){
			"ok":         nil,
			"notchecked": nil,
			"sched":      nil,
			"ondem":      nil,
			"ended":      nil,
			"p400": func(_ int, stmt []byte) (int, string) {
				rec, err := checkpoint.ParseRecord(stmt)
				if err == nil {
					p400FirstSize.CompareAndSwap(0, rec.MMRSize)
					if rec.MMRSize == p400FirstSize.Load() {
						return http.StatusBadRequest, "bad checkpoint"
					}
				}
				return http.StatusOK, ""
			},
			"p503": func(_ int, _ []byte) (int, string) {
				return http.StatusServiceUnavailable, "witness busy"
			},
			"p503reanchor": func(_ int, _ []byte) (int, string) {
				return http.StatusServiceUnavailable, "witness busy"
			},
		})
		resPath := filepath.Join(t.TempDir(), "witness-helper-result.json")
		sub := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestPinnedCadenceWitnessHelper$")
		sub.Env = append(os.Environ(),
			"PG4_WITNESS_HELPER_URL="+srvURL,
			"PG4_WITNESS_HELPER_OUT="+resPath,
			"SSL_CERT_FILE="+certPEM,
		)
		subOut, subErr := sub.CombinedOutput()
		require.NoError(t, subErr, "loopback witness subprocess failed:\n%s", string(subOut))

		rawSub, err := os.ReadFile(resPath)
		require.NoError(t, err)
		var subRes pg4WitnessHelperResult
		require.NoError(t, json.Unmarshal(rawSub, &subRes))
		require.Len(t, subRes.DeliverCadence, 5)
		subRes.DeliverCadence[0].WitnessCalls = callsOf("ok")
		subRes.DeliverCadence[1].WitnessCalls = callsOf("p400")
		subRes.DeliverCadence[2].WitnessCalls = callsOf("p503")
		subRes.DeliverCadence[3].WitnessCalls = callsOf("p503reanchor")
		subRes.DeliverCadence[4].WitnessCalls = callsOf("notchecked")
		require.Equal(t, int64(1), callsOf("ok"))
		require.GreaterOrEqual(t, callsOf("p400"), int64(2), "permanent 400 on first tick must still deliver second tick")
		require.Equal(t, int64(1), callsOf("p503"), "transient failure must stop before attempting second tick")
		require.Equal(t, int64(1), callsOf("p503reanchor"), "transient failure must stop before attempting later reanchor row")
		require.Equal(t, int64(1), callsOf("notchecked"))
		require.GreaterOrEqual(t, callsOf("sched"), int64(1), "scheduled tick must deliver to witness")
		require.Equal(t, subRes.SchedCallsBeforeQuiet, callsOf("sched"), "quietTick must not contact witness")
		require.Equal(t, subRes.SchedCallsBeforeQuiet, subRes.SchedCallsAfterQuiet, "quietTick must not add witness calls")
		require.GreaterOrEqual(t, callsOf("ondem"), int64(1))
		require.GreaterOrEqual(t, callsOf("ended"), int64(1))

		fix.DeliverCadence = append(fix.DeliverCadence, subRes.DeliverCadence...)
		fix.TickNoWitness = append(fix.TickNoWitness, subRes.TickCases...)
		fix.CLITick = append(fix.CLITick, subRes.CLITick...)
	}

	// 4. s.tick: cut time recorded (recordSHCutUnstated), books_with_stale_status,
	//    wall-clock window check on `due`, coverLiveSteps cutting uncovered v0 deal
	//    step at step time, and scheduled send recorded vs on-demand stamp.
	{
		readSHCut := func(p cli.Profile, wantTick uint64, lo, hi time.Time) uint64 {
			dir, err := shOwnerDir(p, false)
			require.NoError(t, err)
			raw, err := readSetting(filepath.Join(dir, shCutFile))
			require.NoError(t, err, "recordSHCutUnstated must write %s", shCutFile)
			var cut shCut
			require.NoError(t, cli.DecodeJSON(raw, &cut))
			require.Equal(t, wantTick, cut.Tick)
			cutAt, pErr := time.Parse(time.RFC3339Nano, cut.At)
			require.NoError(t, pErr)
			require.False(t, cutAt.Before(lo), "cut time %s before window %s", cut.At, lo)
			require.False(t, cutAt.After(hi.Add(time.Second)), "cut time %s after window %s", cut.At, hi)
			require.Empty(t, unstatedOf(p, wantTick))
			return cut.Tick
		}

		// Migrated shelf: first scheduled tick ticks and records shCutFile; immediate second is not_due with exact same `due`; stampNow stamps on demand and updates shCutFile.
		p := newPG4PartyOpts(t, "pg4-tick-nowit", "migrated", true, &pg4WitnessOpts{interval: "5m", jitter: "0s"})
		before1 := time.Now().UTC().Truncate(time.Second)
		out1, err := p.session.tick(ctx, false, true, 0)
		after1 := time.Now().UTC().Truncate(time.Second)
		require.NoError(t, err)
		raw1, err := json.Marshal(out1)
		require.NoError(t, err)
		jcs1, sum1, parsed1 := pg4MaskTopWallClockWindow(t, raw1, before1.Add(5*time.Minute), after1.Add(5*time.Minute), "due")
		tick1N, ok := out1["tick"].(uint64)
		require.True(t, ok)
		cutN1 := readSHCut(p.session.p, tick1N, before1, after1)
		fix.TickNoWitness = append(fix.TickNoWitness, pg4TickCase{
			Name:         "migrated_first_tick",
			OutputJCS:    jcs1,
			OutputSHA256: sum1,
			CutTickN:     cutN1,
		})

		out2, err := p.session.tick(ctx, false, true, 0)
		require.NoError(t, err)
		raw2, err := json.Marshal(out2)
		require.NoError(t, err)
		jcs2, sum2, _ := pg4MaskTopWallClockWindow(t, raw2, parsed1["due"], parsed1["due"], "due")
		fix.TickNoWitness = append(fix.TickNoWitness, pg4TickCase{Name: "migrated_immediate_not_due", OutputJCS: jcs2, OutputSHA256: sum2})

		before3 := time.Now().UTC().Truncate(time.Second)
		out3, err := p.session.tick(ctx, true, true, 0)
		after3 := time.Now().UTC().Truncate(time.Second)
		require.NoError(t, err)
		raw3, err := json.Marshal(out3)
		require.NoError(t, err)
		jcs3, sum3, _ := pg4MaskTopWallClockWindow(t, raw3, before3.Add(5*time.Minute), after3.Add(5*time.Minute), "due")
		tick3N, ok := out3["tick"].(uint64)
		require.True(t, ok)
		cutN3 := readSHCut(p.session.p, tick3N, before3, after3)
		fix.TickNoWitness = append(fix.TickNoWitness, pg4TickCase{
			Name:         "migrated_stamp_now",
			OutputJCS:    jcs3,
			OutputSHA256: sum3,
			CutTickN:     cutN3,
		})

		// books_with_stale_status: two books whose StatusProvider returns errors on
		// a migrated shelf -> s.tick records `books_with_stale_status: 2` and persists
		// both log IDs in shCutFile's unstated map.
		{
			pStale := newPG4PartyOpts(t, "pg4-tick-stale", "stale-status", false, &pg4WitnessOpts{interval: "5m", jitter: "0s", skipCadence: true})
			failMap := map[string]bool{}
			cadStale, err := pStale.session.shelf.Cadence(ctx, evidencebook.CadenceConfig{
				LogID:    pStale.session.p.LogID,
				Interval: 5 * time.Minute,
				NoJitter: true,
				Ended:    pStale.session.ended,
				Status:   pg4FailingStatusProvider{fail: failMap},
			})
			require.NoError(t, err)
			pStale.session.cadence = cadStale
			bA, err := pStale.session.shelf.Open(ctx, "deal/pg4stale01")
			require.NoError(t, err)
			bB, err := pStale.session.shelf.Open(ctx, "deal/pg4stale02")
			require.NoError(t, err)
			appendObs := func(b *evidencebook.Book, id string) {
				_, aErr := b.Append(ctx, evidencebook.Entry{
					RecordType:     "observation",
					EpistemicType:  evidencebook.ObservedEvent,
					EventTimeClaim: pg4BaseTime,
					Payloads:       [][]byte{[]byte(`{"id":"` + id + `"}`)},
				})
				require.NoError(t, aErr)
			}
			appendObs(bA, "a1")
			appendObs(bB, "b1")
			_, err = cadStale.Tick(ctx, pg4BaseTime)
			require.NoError(t, err)
			require.NoError(t, cadStale.Migrate(ctx, pg4BaseTime.Add(1*time.Minute)))
			failMap["deal/pg4stale01"] = true
			failMap["deal/pg4stale02"] = true
			appendObs(bA, "a2")
			appendObs(bB, "b2")
			beforeSt := time.Now().UTC().Truncate(time.Second)
			outSt, err := pStale.session.tick(ctx, false, true, 0)
			afterSt := time.Now().UTC().Truncate(time.Second)
			require.NoError(t, err)
			rawSt, err := json.Marshal(outSt)
			require.NoError(t, err)
			jcsSt, sumSt, _ := pg4MaskTopWallClockWindow(t, rawSt, beforeSt.Add(5*time.Minute), afterSt.Add(5*time.Minute), "due")
			stTickN, ok := outSt["tick"].(uint64)
			require.True(t, ok)
			unstatedKeys := append([]string(nil), unstatedOf(pStale.session.p, stTickN)...)
			sort.Strings(unstatedKeys)
			fix.TickNoWitness = append(fix.TickNoWitness, pg4TickCase{
				Name:          "migrated_tick_books_with_stale_status",
				OutputJCS:     jcsSt,
				OutputSHA256:  sumSt,
				CutTickN:      stTickN,
				UnstatedBooks: unstatedKeys,
			})
		}

		// Unmigrated shelf: stampNow falls back to scheduled tick (`stamped_on_demand: false`).
		pUn := newPG4PartyOpts(t, "pg4-tick-unmig", "unmigrated", false, &pg4WitnessOpts{interval: "5m", jitter: "0s"})
		beforeUn := time.Now().UTC().Truncate(time.Second)
		outUn, err := pUn.session.tick(ctx, true, true, 0)
		afterUn := time.Now().UTC().Truncate(time.Second)
		require.NoError(t, err)
		rawUn, err := json.Marshal(outUn)
		require.NoError(t, err)
		jcsUn, sumUn, _ := pg4MaskTopWallClockWindow(t, rawUn, beforeUn.Add(5*time.Minute), afterUn.Add(5*time.Minute), "due")
		fix.TickNoWitness = append(fix.TickNoWitness, pg4TickCase{Name: "unmigrated_stamp_now_falls_back", OutputJCS: jcsUn, OutputSHA256: sumUn})

		// coverLiveSteps: a live v0 deal book with an uncovered step appended at a fixed past timestamp
		// must be checkpointed at the step's own time (2026-02-10T12:05:00Z), NOT wall-clock now.
		pCov := newPG4PartyOpts(t, "pg4-tick-cover", "cover-live", false, &pg4WitnessOpts{interval: "5m", jitter: "0s"})
		sc := pCov.session
		sc.v1 = false
		sc.dkey = dealprofile.DealKey(sc.secret, pg4DealID)
		_, err = sc.db.ExecContext(ctx, `INSERT OR IGNORE INTO deal_keys (deal_id, deal_key) VALUES (?, ?)`, pg4DealID, sc.dkey)
		require.NoError(t, err)
		sc.dp = sc.p
		sc.dp.LogID = dealLogID(pg4DealID)
		sc.onBook = true
		covBook, err := sc.shelf.Open(ctx, sc.dp.LogID)
		require.NoError(t, err)
		sc.book = covBook
		covTarget, err := openOwnedTarget(ctx, sc.dp, cli.UseRead, sc)
		require.NoError(t, err)
		sc.t = covTarget

		appendWithoutCheckpoint := func(evs []sealedEvent, ev dealEvent, at time.Time) []sealedEvent {
			fixed, fErr := sc.fixStep(pg4DealID, evs, ev)
			require.NoError(t, fErr)
			fixed.At = at.UTC().Format("2006-01-02T15:04:05Z")
			req, _, rErr := sc.stepRequest(evs, fixed, dealCapsuleCurrent)
			require.NoError(t, rErr)
			ts, entry, bErr := sc.bookStepEntry(evs, fixed, req.Payload)
			require.NoError(t, bErr)
			entry.Fields = map[string]string{dealprofile.LocalField: entry.Fields[dealprofile.LocalField]}
			rec, aErr := sc.appendBook(ctx, ts, req, entry)
			require.NoError(t, aErr)
			return append(evs, sealedEvent{CapsuleID: rec.RecordID, Digest: rec.Header.PayloadCommitments[0], Sequence: rec.Seq, Event: fixed})
		}
		var covEvs []sealedEvent
		covEvs = appendWithoutCheckpoint(covEvs, dealEvent{
			Kind: "open",
			Open: &dealOpen{
				Type:    "purchase",
				Records: recordsTyped,
				Who:     dealWho{Name: "Kettle Shop", Domain: "kettle.example"},
				Terms:   dealTerms{Item: "lamp", PriceMinor: pg4Int64Ptr(4500), Currency: "USD"},
			},
			Intent: &dealIntent{Verbatim: "buy lamp", PartyRole: dealRoleBuyer},
		}, pg4BaseTime)
		// Tick 1 at pg4BaseTime registers the deal in the live set (and DueNext is in 2026-02-10, so next tick is due).
		cadCov, _, err := sc.cadenceOf(ctx)
		require.NoError(t, err)
		tCov1, err := cadCov.Tick(ctx, pg4BaseTime)
		require.NoError(t, err)
		require.True(t, tCov1.Ticked)
		// Append step 2 at 2026-02-10T12:05:00Z WITHOUT cutting a checkpoint on covBook.
		step2Time := pg4BaseTime.Add(5 * time.Minute)
		appendWithoutCheckpoint(covEvs, dealEvent{
			Kind:    "message",
			Message: &dealMessage{From: "user", Text: "uncovered step"},
		}, step2Time)
		beforeCov := time.Now().UTC().Truncate(time.Second)
		outCov, err := sc.tick(ctx, false, true, 0)
		afterCov := time.Now().UTC().Truncate(time.Second)
		require.NoError(t, err)
		cps, err := covBook.Checkpoints(ctx)
		require.NoError(t, err)
		require.NotEmpty(t, cps)
		lastCP := cps[len(cps)-1]
		require.Equal(t, uint64(2), lastCP.Entries)
		cpParsed, err := checkpoint.ParseRecord(lastCP.Statement)
		require.NoError(t, err)
		require.Equal(t, step2Time.Format(time.RFC3339), cpParsed.Timestamp.UTC().Format(time.RFC3339), "coverLiveSteps must cut checkpoint at the uncovered step's own time")
		rawCov, err := json.Marshal(outCov)
		require.NoError(t, err)
		jcsCov, sumCov, _ := pg4MaskTopWallClockWindow(t, rawCov, beforeCov.Add(5*time.Minute), afterCov.Add(5*time.Minute), "due")
		fix.TickNoWitness = append(fix.TickNoWitness, pg4TickCase{
			Name:                      "cover_live_steps_cuts_at_step_time",
			OutputJCS:                 jcsCov,
			OutputSHA256:              sumCov,
			CoveredStepCheckpointTime: cpParsed.Timestamp.UTC().Format(time.RFC3339),
		})
	}

	// 5. dealTickCommand CLI flag refusals + CLI `deal tick` (no witness + deferred merchant_emails).
	{
		p := newPG4PartyOpts(t, "pg4-cli-tick", "cli", true, &pg4WitnessOpts{interval: "5m", jitter: "0s"})
		prof := p.session.p
		p.close()

		for _, tc := range []struct {
			name string
			args []string
		}{
			{"refuse_negative_wait_up_to", []string{"tick", "--wait-up-to", "-1s"}},
			{"refuse_unless_scheduled_with_now", []string{"tick", "--unless-scheduled", "--now"}},
			{"refuse_unless_scheduled_with_wait", []string{"tick", "--unless-scheduled", "--wait-up-to", "1m"}},
			{"refuse_now_with_wait", []string{"tick", "--now", "--wait-up-to", "1m"}},
			{"refuse_negative_deliver_for", []string{"tick", "--deliver-for", "-1s"}},
		} {
			_, _, cErr := pg4RunCLIProfile(t, prof, "", tc.args...)
			require.Error(t, cErr, tc.name)
			k, txt, safe := pg4ErrInfo(cErr)
			fix.CLITick = append(fix.CLITick, pg4TickCase{Name: tc.name, ErrorKind: k, Error: txt, SafeError: safe})
		}

		// Real CLI `deal tick` (no witness configured).
		beforeT := time.Now().UTC().Truncate(time.Second)
		stdout, _, cErr := pg4RunCLIProfile(t, prof, "", "tick")
		afterT := time.Now().UTC().Truncate(time.Second)
		require.NoError(t, cErr)
		jcs, sum, _ := pg4MaskTopWallClockWindow(t, []byte(stdout), beforeT.Add(5*time.Minute), afterT.Add(5*time.Minute), "due")
		fix.CLITick = append(fix.CLITick, pg4TickCase{Name: "cli_tick_no_witness", OutputJCS: jcs, OutputSHA256: sum})

		// Real CLI `deal tick --now` (stamps on demand immediately).
		beforeNow := time.Now().UTC().Truncate(time.Second)
		stdoutNow, _, cErr := pg4RunCLIProfile(t, prof, "", "tick", "--now")
		afterNow := time.Now().UTC().Truncate(time.Second)
		require.NoError(t, cErr)
		jcs, sum, _ = pg4MaskTopWallClockWindow(t, []byte(stdoutNow), beforeNow.Add(5*time.Minute), afterNow.Add(5*time.Minute), "due")
		fix.CLITick = append(fix.CLITick, pg4TickCase{Name: "cli_tick_now_no_witness", OutputJCS: jcs, OutputSHA256: sum})

		// Real CLI `deal tick --unless-scheduled` (no scheduled send recorded -> stamps now).
		beforeU := time.Now().UTC().Truncate(time.Second)
		stdoutUnless, _, cErr := pg4RunCLIProfile(t, prof, "", "tick", "--unless-scheduled")
		afterU := time.Now().UTC().Truncate(time.Second)
		require.NoError(t, cErr)
		jcs, sum, parsedUnless := pg4MaskTopWallClockWindow(t, []byte(stdoutUnless), beforeU.Add(5*time.Minute), afterU.Add(5*time.Minute), "due")
		fix.CLITick = append(fix.CLITick, pg4TickCase{Name: "cli_tick_unless_scheduled_stamps_now", OutputJCS: jcs, OutputSHA256: sum})

		// Real CLI `deal tick --wait-up-to 1ms` (due is 5m away > until -> returns immediately without sleeping, exact same `due`).
		stdoutWait, _, cErr := pg4RunCLIProfile(t, prof, "", "tick", "--wait-up-to", "1ms")
		require.NoError(t, cErr)
		jcs, sum, _ = pg4MaskTopWallClockWindow(t, []byte(stdoutWait), parsedUnless["due"], parsedUnless["due"], "due")
		fix.CLITick = append(fix.CLITick, pg4TickCase{Name: "cli_tick_wait_up_to_not_due", OutputJCS: jcs, OutputSHA256: sum})

		// Real CLI `deal tick --now` with a refused deferred merchant email row ->
		// sealDeferredEmails returns non-nil map (zero DNS/network) and dealTickCommand outputs `merchant_emails`.
		dbEmail, _, dErr := cli.SqliteConnection(prof)
		require.NoError(t, dErr)
		_, insErr := dbEmail.ExecContext(ctx,
			`INSERT INTO deal_deferred_emails (deal_id, queued_at, evidence, raw, refused) VALUES (?, ?, ?, ?, ?)`,
			pg4DealID, "2026-02-10T12:00:00Z", `{"about":"confirmation","source":"merchant_email"}`,
			[]byte("From: orders@kettle.example\r\nSubject: Order 1\r\n\r\nSynthetic order.\r\n"),
			"deal refused deferred email",
		)
		require.NoError(t, insErr)
		require.NoError(t, dbEmail.Close())
		beforeEm := time.Now().UTC().Truncate(time.Second)
		stdoutEmail, _, cErr := pg4RunCLIProfile(t, prof, "", "tick", "--now")
		afterEm := time.Now().UTC().Truncate(time.Second)
		require.NoError(t, cErr)
		require.Contains(t, stdoutEmail, `"merchant_emails"`)
		jcs, sum, _ = pg4MaskTopWallClockWindow(t, []byte(stdoutEmail), beforeEm.Add(5*time.Minute), afterEm.Add(5*time.Minute), "due")
		fix.CLITick = append(fix.CLITick, pg4TickCase{Name: "cli_tick_with_deferred_merchant_emails", OutputJCS: jcs, OutputSHA256: sum})
	}

	pg4Compare(t, "cadence.json", pg4Marshal(t, fix))
}

func pg4WitnessRowSummaries(ws []cll.WitnessState) []pg4WitnessRowSummary {
	out := make([]pg4WitnessRowSummary, len(ws))
	for i, w := range ws {
		out[i] = pg4WitnessRowSummary{
			WitnessID:      w.WitnessID,
			CheckpointSize: w.CheckpointSize,
			Attempts:       uint64(w.Attempts),
			Permanent:      w.Permanent,
			HTTPStatus:     int(w.Marks.HTTPStatus),
			LastError:      w.LastError,
			HasReceipt:     w.Receipt != nil,
		}
	}
	return out
}

type pg4WitnessHelperResult struct {
	DeliverCadence        []pg4DeliverCadenceCase `json:"deliver_cadence"`
	TickCases             []pg4TickCase           `json:"tick_cases"`
	CLITick               []pg4TickCase           `json:"cli_tick"`
	SchedCallsBeforeQuiet int64                   `json:"sched_calls_before_quiet"`
	SchedCallsAfterQuiet  int64                   `json:"sched_calls_after_quiet"`
}

func pg4FetchRouteCount(t *testing.T, srvURL, route string) int64 {
	t.Helper()
	resp, err := http.Get(srvURL + "/" + route + "/count")
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	n, err := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64)
	require.NoError(t, err)
	return n
}

// TestPinnedCadenceWitnessHelper runs the loopback HTTPS witness-delivery and
// scheduled-send checks inside a child test process whose SSL_CERT_FILE trusts
// TestPinnedCadence's ephemeral loopback TLS server (no package variables patched).
func TestPinnedCadenceWitnessHelper(t *testing.T) {
	srvURL := os.Getenv("PG4_WITNESS_HELPER_URL")
	outPath := os.Getenv("PG4_WITNESS_HELPER_OUT")
	if srvURL == "" || outPath == "" {
		return
	}
	ctx := t.Context()
	cryptotest.SetGlobalRandom(t, pg4Seed("TestPinnedCadenceWitnessHelper"))
	witnessKey := pg4Ed25519Key("cadence-witness")
	var res pg4WitnessHelperResult

	// 1. Single tick delivered successfully (200 OK).
	{
		ep := srvURL + "/ok"
		p1 := newPG4PartyOpts(t, "pg4-del-ok", "del-ok", false, &pg4WitnessOpts{
			endpoint: ep,
			pubHex:   pg4PubHex(witnessKey),
			interval: "5m",
			jitter:   "0s",
		})
		cad1, cp1, err := p1.session.cadenceOf(ctx)
		require.NoError(t, err)
		svc1, err := cli.ServiceID(cp1)
		require.NoError(t, err)
		p1.now = p1.now.Add(10 * time.Minute)
		t1, err := cad1.Tick(ctx, p1.now)
		require.NoError(t, err)
		require.True(t, t1.Ticked)
		del1, delT1, pend1, err := p1.session.deliverCadence(ctx, cad1, cp1, svc1, p1.now, true, 0)
		require.NoError(t, err)
		gotT1, err := cad1.Get(ctx, t1.Tick.N)
		require.NoError(t, err)
		dtJCS, _ := pg4JCS(t, delT1)
		pJCS, _ := pg4JCS(t, pend1)
		res.DeliverCadence = append(res.DeliverCadence, pg4DeliverCadenceCase{
			Name:              "deliver_success_single",
			Delivered:         del1,
			DeliveredTicksJCS: pg4NormURL(dtJCS, srvURL),
			PendingJCS:        pg4NormURL(pJCS, srvURL),
			TickWitnessed:     []bool{gotT1.Witnessed},
		})
	}

	// 2. Two ticks: first permanent HTTP 400 -> second STILL delivers (200 OK).
	{
		ep := srvURL + "/p400"
		p2 := newPG4PartyOpts(t, "pg4-del-400", "del-400", false, &pg4WitnessOpts{
			endpoint: ep,
			pubHex:   pg4PubHex(witnessKey),
			interval: "5m",
			jitter:   "0s",
		})
		cad2, cp2, err := p2.session.cadenceOf(ctx)
		require.NoError(t, err)
		svc2, err := cli.ServiceID(cp2)
		require.NoError(t, err)
		p2.now = p2.now.Add(10 * time.Minute)
		t2a, err := cad2.Tick(ctx, p2.now)
		require.NoError(t, err)
		require.True(t, t2a.Ticked)
		p2.now = p2.now.Add(10 * time.Minute)
		t2b, err := cad2.Tick(ctx, p2.now)
		require.NoError(t, err)
		require.True(t, t2b.Ticked)
		del2, delT2, pend2, err := p2.session.deliverCadence(ctx, cad2, cp2, svc2, p2.now, true, 0)
		require.NoError(t, err)
		got2a, err := cad2.Get(ctx, t2a.Tick.N)
		require.NoError(t, err)
		got2b, err := cad2.Get(ctx, t2b.Tick.N)
		require.NoError(t, err)
		dtJCS, _ := pg4JCS(t, delT2)
		pJCS, _ := pg4JCS(t, pend2)
		res.DeliverCadence = append(res.DeliverCadence, pg4DeliverCadenceCase{
			Name:              "deliver_permanent_400_allows_second_tick",
			Delivered:         del2,
			DeliveredTicksJCS: pg4NormURL(dtJCS, srvURL),
			PendingJCS:        pg4NormURL(pJCS, srvURL),
			TickWitnessed:     []bool{got2a.Witnessed, got2b.Witnessed},
		})
	}

	// 3. Two ticks: first transient HTTP 503 -> stops early, second marked not_tried_this_run.
	{
		ep := srvURL + "/p503"
		p3 := newPG4PartyOpts(t, "pg4-del-503", "del-503", false, &pg4WitnessOpts{
			endpoint: ep,
			pubHex:   pg4PubHex(witnessKey),
			interval: "5m",
			jitter:   "0s",
		})
		cad3, cp3, err := p3.session.cadenceOf(ctx)
		require.NoError(t, err)
		svc3, err := cli.ServiceID(cp3)
		require.NoError(t, err)
		p3.now = p3.now.Add(10 * time.Minute)
		t3a, err := cad3.Tick(ctx, p3.now)
		require.NoError(t, err)
		require.True(t, t3a.Ticked)
		p3.now = p3.now.Add(10 * time.Minute)
		t3b, err := cad3.Tick(ctx, p3.now)
		require.NoError(t, err)
		require.True(t, t3b.Ticked)
		del3, delT3, pend3, err := p3.session.deliverCadence(ctx, cad3, cp3, svc3, p3.now, true, 0)
		require.NoError(t, err)
		dtJCS, _ := pg4JCS(t, delT3)
		pJCS, _ := pg4JCS(t, pend3)
		res.DeliverCadence = append(res.DeliverCadence, pg4DeliverCadenceCase{
			Name:              "deliver_transient_503_stops_later_row",
			Delivered:         del3,
			DeliveredTicksJCS: pg4NormURL(dtJCS, srvURL),
			PendingJCS:        pg4NormURL(pJCS, srvURL),
		})
	}

	// 3b. Two ticks: first transient HTTP 503 -> must stop BEFORE calling
	//     dealDeliverWitness on a later HTTP 409 reanchor row (leaving its
	//     Permanent=true state untouched rather than re-arming it).
	{
		ep := srvURL + "/p503reanchor"
		p3r := newPG4PartyOpts(t, "pg4-del-503r", "del-503r", false, &pg4WitnessOpts{
			endpoint: ep,
			pubHex:   pg4PubHex(witnessKey),
			interval: "5m",
			jitter:   "0s",
		})
		cad3r, cp3r, err := p3r.session.cadenceOf(ctx)
		require.NoError(t, err)
		svc3r, err := cli.ServiceID(cp3r)
		require.NoError(t, err)
		p3r.now = p3r.now.Add(10 * time.Minute)
		t3ra, err := cad3r.Tick(ctx, p3r.now)
		require.NoError(t, err)
		require.True(t, t3ra.Ticked)
		p3r.now = p3r.now.Add(10 * time.Minute)
		t3rb, err := cad3r.Tick(ctx, p3r.now)
		require.NoError(t, err)
		require.True(t, t3rb.Ticked)
		t3rLog, err := openOwnedTarget(ctx, p3r.session.p, cli.UseCLL, p3r.session)
		require.NoError(t, err)
		st3rb, err := t3rLog.Log.GetWitness(ctx, svc3r, t3rb.Tick.CheckpointSize)
		require.NoError(t, err)
		reanchor := st3rb
		reanchor.Attempts = 2
		reanchor.Permanent = true
		reanchor.Marks = cll.WitnessMarks{
			Version:    1,
			Names:      []string{"rearmed"},
			HTTPStatus: 409,
			Tip:        &cll.WitnessTip{Size: 0, Root: "0000000000000000000000000000000000000000000000000000000000000000"},
		}
		reanchor.LastError = "witness returned HTTP 409: continuity conflict"
		require.NoError(t, t3rLog.Log.CommitWitness(ctx, st3rb.Attempts, reanchor))
		require.NoError(t, t3rLog.Close())

		del3r, delT3r, pend3r, err := p3r.session.deliverCadence(ctx, cad3r, cp3r, svc3r, p3r.now, true, 0)
		require.NoError(t, err)
		t3rLog2, err := openOwnedTarget(ctx, p3r.session.p, cli.UseCLL, p3r.session)
		require.NoError(t, err)
		after3rb, err := t3rLog2.Log.GetWitness(ctx, svc3r, t3rb.Tick.CheckpointSize)
		require.NoError(t, err)
		require.NoError(t, t3rLog2.Close())
		dtJCS, _ := pg4JCS(t, delT3r)
		pJCS, _ := pg4JCS(t, pend3r)
		res.DeliverCadence = append(res.DeliverCadence, pg4DeliverCadenceCase{
			Name:               "deliver_transient_503_holds_later_reanchor_row",
			Delivered:          del3r,
			DeliveredTicksJCS:  pg4NormURL(dtJCS, srvURL),
			PendingJCS:         pg4NormURL(pJCS, srvURL),
			SecondRowPermanent: pg4BoolPtr(after3rb.Permanent),
			SecondRowMarkNames: after3rb.Marks.Names,
		})
	}

	// 3c. Receipt verifies against the profile's witness key, but c.Witnessed
	//     returns WitnessNotChecked (cadence opened with empty Witnesses directory)
	//     -> deliverCadence reports pending with reason "not_checked" and tick stays unwitnessed.
	{
		ep := srvURL + "/notchecked"
		pNC := newPG4PartyOpts(t, "pg4-del-nc", "del-nc", false, &pg4WitnessOpts{
			endpoint:    ep,
			pubHex:      pg4PubHex(witnessKey),
			interval:    "5m",
			jitter:      "0s",
			skipCadence: true,
		})
		cpNC := pNC.session.p
		svcNC, err := cli.ServiceID(cpNC)
		require.NoError(t, err)
		cadNoDir, err := pNC.session.shelf.Cadence(ctx, evidencebook.CadenceConfig{
			LogID:      cpNC.LogID,
			Interval:   5 * time.Minute,
			NoJitter:   true,
			Ended:      pNC.session.ended,
			WitnessIDs: []string{svcNC},
		})
		require.NoError(t, err)
		pNC.now = pNC.now.Add(10 * time.Minute)
		tNC, err := cadNoDir.Tick(ctx, pNC.now)
		require.NoError(t, err)
		require.True(t, tNC.Ticked)
		delNC, delTNC, pendNC, err := pNC.session.deliverCadence(ctx, cadNoDir, cpNC, svcNC, pNC.now, true, 0)
		require.NoError(t, err)
		gotNC, err := cadNoDir.Get(ctx, tNC.Tick.N)
		require.NoError(t, err)
		dtJCS, _ := pg4JCS(t, delTNC)
		pJCS, _ := pg4JCS(t, pendNC)
		res.DeliverCadence = append(res.DeliverCadence, pg4DeliverCadenceCase{
			Name:              "deliver_witnessed_not_checked",
			Delivered:         delNC,
			DeliveredTicksJCS: pg4NormURL(dtJCS, srvURL),
			PendingJCS:        pg4NormURL(pJCS, srvURL),
			TickWitnessed:     []bool{gotNC.Witnessed},
		})
	}

	// 4. Scheduled tick delivers -> recordScheduledSend writes deal_scheduled_send -> scheduleRunning == true -> CLI --unless-scheduled runs quietTick without contacting the witness.
	{
		ep := srvURL + "/sched"
		pSched := newPG4PartyOpts(t, "pg4-tick-sched", "sched-send", true, &pg4WitnessOpts{
			endpoint: ep,
			pubHex:   pg4PubHex(witnessKey),
			interval: "5m",
			jitter:   "0s",
		})
		beforeSched := time.Now().UTC().Truncate(time.Second)
		outSched, err := pSched.session.tick(ctx, false, false, 0)
		afterSched := time.Now().UTC().Truncate(time.Second)
		require.NoError(t, err)
		require.NotEmpty(t, outSched["witness_sees"])
		delete(outSched, "witness_sees")
		var sentWitness, sentAt string
		require.NoError(t, pSched.session.db.QueryRowContext(ctx, `SELECT witness, at FROM deal_scheduled_send`).Scan(&sentWitness, &sentAt))
		require.Equal(t, ep+"\n"+pg4PubHex(witnessKey), sentWitness)
		pg4CheckRFC3339InWindow(t, sentAt, beforeSched, afterSched)
		schedRunning := pSched.session.scheduleRunning(ctx, cli.Clock())
		beforeQuiet := pg4FetchRouteCount(t, srvURL, "sched")
		res.SchedCallsBeforeQuiet = beforeQuiet
		rawSched, err := json.Marshal(outSched)
		require.NoError(t, err)
		jcsSched, sumSched, parsedSched := pg4MaskTopWallClockWindow(t, rawSched, beforeSched.Add(5*time.Minute), afterSched.Add(5*time.Minute), "due")

		quietOut, _, qErr := pg4RunCLI(t, pSched, "", "tick", "--unless-scheduled")
		require.NoError(t, qErr)
		afterQuiet := pg4FetchRouteCount(t, srvURL, "sched")
		res.SchedCallsAfterQuiet = afterQuiet
		res.TickCases = append(res.TickCases, pg4TickCase{
			Name:                  "scheduled_tick_delivers_and_records_scheduled_send",
			OutputJCS:             jcsSched,
			OutputSHA256:          sumSched,
			ScheduleRunning:       pg4BoolPtr(schedRunning),
			SchedCallsBeforeQuiet: &beforeQuiet,
			SchedCallsAfterQuiet:  &afterQuiet,
		})
		jcsQ, sumQ, _ := pg4MaskTopWallClockWindow(t, []byte(quietOut), parsedSched["due"], parsedSched["due"], "due")
		res.CLITick = append(res.CLITick, pg4TickCase{
			Name:         "cli_tick_unless_scheduled_quiet_when_running",
			OutputJCS:    jcsQ,
			OutputSHA256: sumQ,
		})
	}

	// 5. On-demand stamp delivers -> must NOT write deal_scheduled_send.
	{
		ep := srvURL + "/ondem"
		pOnDem := newPG4PartyOpts(t, "pg4-tick-ondem", "ondem-send", true, &pg4WitnessOpts{
			endpoint: ep,
			pubHex:   pg4PubHex(witnessKey),
			interval: "5m",
			jitter:   "0s",
		})
		beforeOD := time.Now().UTC().Truncate(time.Second)
		outOD, err := pOnDem.session.tick(ctx, true, false, 0)
		afterOD := time.Now().UTC().Truncate(time.Second)
		require.NoError(t, err)
		require.NotEmpty(t, outOD["witness_sees"])
		delete(outOD, "witness_sees")
		var dummyAt string
		odErr := pOnDem.session.db.QueryRowContext(ctx, `SELECT at FROM deal_scheduled_send`).Scan(&dummyAt)
		require.Error(t, odErr, "on-demand stamp must not record scheduled send")
		if !errors.Is(odErr, sql.ErrNoRows) {
			require.Contains(t, odErr.Error(), "no such table")
		}
		odRunning := pOnDem.session.scheduleRunning(ctx, cli.Clock())
		rawOD, err := json.Marshal(outOD)
		require.NoError(t, err)
		jcsOD, sumOD, _ := pg4MaskTopWallClockWindow(t, rawOD, beforeOD.Add(5*time.Minute), afterOD.Add(5*time.Minute), "due")
		res.TickCases = append(res.TickCases, pg4TickCase{
			Name:            "on_demand_tick_delivers_without_recording_scheduled_send",
			OutputJCS:       jcsOD,
			OutputSHA256:    sumOD,
			ScheduleRunning: pg4BoolPtr(odRunning),
		})
	}

	// 6. s.tick calls s.settleEnded before delivering receipts: a closed v0 book deal
	//    present in c.Live before s.tick leaves c.Live once its tick is witnessed.
	{
		ep := srvURL + "/ended"
		pEnd := newPG4PartyOpts(t, "pg4-tick-ended", "ended-book", false, &pg4WitnessOpts{
			endpoint: ep,
			pubHex:   pg4PubHex(witnessKey),
			interval: "5m",
			jitter:   "0s",
		})
		se := pEnd.session
		se.v1 = false
		se.dkey = dealprofile.DealKey(se.secret, pg4DealID)
		_, err := se.db.ExecContext(ctx, `INSERT OR IGNORE INTO deal_keys (deal_id, deal_key) VALUES (?, ?)`, pg4DealID, se.dkey)
		require.NoError(t, err)
		se.dp = se.p
		se.dp.LogID = dealLogID(pg4DealID)
		se.onBook = true
		endBook, err := se.shelf.Open(ctx, se.dp.LogID)
		require.NoError(t, err)
		se.book = endBook
		endTarget, err := openOwnedTarget(ctx, se.dp, cli.UseRead, se)
		require.NoError(t, err)
		se.t = endTarget

		appendBookEv := func(evs []sealedEvent, ev dealEvent, at time.Time) []sealedEvent {
			fixed, fErr := se.fixStep(pg4DealID, evs, ev)
			require.NoError(t, fErr)
			fixed.At = at.UTC().Format("2006-01-02T15:04:05Z")
			req, _, rErr := se.stepRequest(evs, fixed, dealCapsuleCurrent)
			require.NoError(t, rErr)
			ts, entry, bErr := se.bookStepEntry(evs, fixed, req.Payload)
			require.NoError(t, bErr)
			entry.Fields = map[string]string{dealprofile.LocalField: entry.Fields[dealprofile.LocalField]}
			rec, aErr := se.appendBook(ctx, ts, req, entry)
			require.NoError(t, aErr)
			return append(evs, sealedEvent{CapsuleID: rec.RecordID, Digest: rec.Header.PayloadCommitments[0], Sequence: rec.Seq, Event: fixed})
		}
		var endEvs []sealedEvent
		endEvs = appendBookEv(endEvs, dealEvent{
			Kind: "open",
			Open: &dealOpen{
				Type:    "purchase",
				Records: recordsTyped,
				Who:     dealWho{Name: "Kettle Shop", Domain: "kettle.example"},
				Terms:   dealTerms{Item: "lamp", PriceMinor: pg4Int64Ptr(4500), Currency: "USD"},
			},
			Intent: &dealIntent{Verbatim: "buy lamp", PartyRole: dealRoleBuyer},
		}, pg4BaseTime)
		endEvs = appendBookEv(endEvs, dealEvent{
			Kind:  "close",
			Close: &dealCloseResult{Outcome: "received"},
		}, pg4BaseTime.Add(1*time.Minute))
		cadEnd, _, err := se.cadenceOf(ctx)
		require.NoError(t, err)
		tEnd1, err := cadEnd.Tick(ctx, pg4BaseTime)
		require.NoError(t, err)
		require.True(t, tEnd1.Ticked)
		liveBefore, err := cadEnd.Live(ctx)
		require.NoError(t, err)
		// Clear bookEnded so ONLY s.settleEnded inside s.tick can populate it.
		se.bookEnded = nil
		beforeEnd := time.Now().UTC().Truncate(time.Second)
		outEnd, err := se.tick(ctx, false, false, 0)
		afterEnd := time.Now().UTC().Truncate(time.Second)
		require.NoError(t, err)
		require.NotEmpty(t, outEnd["witness_sees"])
		delete(outEnd, "witness_sees")
		liveAfter, err := cadEnd.Live(ctx)
		require.NoError(t, err)
		rawEnd, err := json.Marshal(outEnd)
		require.NoError(t, err)
		jcsEnd, sumEnd, _ := pg4MaskTopWallClockWindow(t, rawEnd, beforeEnd.Add(5*time.Minute), afterEnd.Add(5*time.Minute), "due")
		res.TickCases = append(res.TickCases, pg4TickCase{
			Name:         "tick_with_witness_settles_ended_book_deal",
			OutputJCS:    jcsEnd,
			OutputSHA256: sumEnd,
			LiveBefore:   liveBefore,
			LiveAfter:    liveAfter,
		})
	}

	require.NoError(t, os.WriteFile(outPath, pg4Marshal(t, res), 0o600))
}
