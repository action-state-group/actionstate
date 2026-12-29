// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/base64"
	"encoding/json"
	"testing"
	"testing/cryptotest"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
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

type pg4WitnessStateCase struct {
	Name              string `json:"name"`
	StateJCS          string `json:"state_jcs,omitempty"`
	StateSHA256       string `json:"state_sha256,omitempty"`
	ChainVerifies     *bool  `json:"chain_verifies,omitempty"`
	CheckpointCutSize uint64 `json:"checkpoint_cut_size,omitempty"`
	ErrorKind         string `json:"error_kind,omitempty"`
	Error             string `json:"error,omitempty"`
	SafeError         string `json:"safe_error,omitempty"`
}

type pg4ReanchorCase struct {
	Name  string   `json:"name"`
	Sizes []uint64 `json:"sizes"`
}

type pg4DeliverCadenceCase struct {
	Name              string   `json:"name"`
	Delivered         []uint64 `json:"delivered"`
	DeliveredTicksJCS string   `json:"delivered_ticks_jcs"`
	PendingJCS        string   `json:"pending_jcs"`
}

type pg4TickCase struct {
	Name         string `json:"name"`
	OutputJCS    string `json:"output_jcs,omitempty"`
	OutputSHA256 string `json:"output_sha256,omitempty"`
	ErrorKind    string `json:"error_kind,omitempty"`
	Error        string `json:"error,omitempty"`
	SafeError    string `json:"safe_error,omitempty"`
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

		// dealIDs on session (v1 deals live in deal_v1, v0 in index; verify clean return).
		ids, err := h.buyer.session.dealIDs(ctx)
		require.NoError(t, err)
		require.Empty(t, ids)

		ws, err := h.buyer.session.dealWitnessState(ctx, h.dealID, cpState.Bytes)
		require.NoError(t, err)
		jcs, sum := pg4JCS(t, ws)
		fix.WitnessStates = append(fix.WitnessStates, pg4WitnessStateCase{
			Name:              "not_configured",
			StateJCS:          jcs,
			StateSHA256:       sum,
			CheckpointCutSize: cpState.Size,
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
		slW := s.stalenessLine(ctx)
		assurW := s.withStaleness(ctx, map[string]any{"text": "Base assurance."})
		assurWJCS, _ := pg4JCS(t, assurW)
		fix.Staleness = append(fix.Staleness, pg4CadenceStalenessCase{
			Name:         "stale_tick_with_witness",
			HasTick:      true,
			TickN:        tick1.Tick.N,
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
		fix.WithReanchorDue = append(fix.WithReanchorDue, pg4ReanchorCase{Name: "no_permanent_rows", Sizes: pg4WitnessSizes(out0)})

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
		fix.WithReanchorDue = append(fix.WithReanchorDue, pg4ReanchorCase{Name: "adds_reanchor_sorted", Sizes: pg4WitnessSizes(out1)})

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
		fix.WithReanchorDue = append(fix.WithReanchorDue, pg4ReanchorCase{Name: "excludes_permanent_not_retried", Sizes: pg4WitnessSizes(out2)})
		require.NoError(t, cadTarget.Close())
	}

	// 4. s.tick without witness configured (validates wall-clock `due` as RFC3339, masks to <wall-clock-rfc3339>).
	{
		// Migrated shelf: first scheduled tick ticks, immediate second scheduled tick is not_due, stampNow stamps on demand.
		p := newPG4PartyOpts(t, "pg4-tick-nowit", "migrated", true, &pg4WitnessOpts{interval: "5m", jitter: "0s"})
		out1, err := p.session.tick(ctx, false, true, 0)
		require.NoError(t, err)
		raw1, err := json.Marshal(out1)
		require.NoError(t, err)
		jcs1, sum1 := pg4MaskTopWallClock(t, raw1, "due")
		fix.TickNoWitness = append(fix.TickNoWitness, pg4TickCase{Name: "migrated_first_tick", OutputJCS: jcs1, OutputSHA256: sum1})

		out2, err := p.session.tick(ctx, false, true, 0)
		require.NoError(t, err)
		raw2, err := json.Marshal(out2)
		require.NoError(t, err)
		jcs2, sum2 := pg4MaskTopWallClock(t, raw2, "due")
		fix.TickNoWitness = append(fix.TickNoWitness, pg4TickCase{Name: "migrated_immediate_not_due", OutputJCS: jcs2, OutputSHA256: sum2})

		out3, err := p.session.tick(ctx, true, true, 0)
		require.NoError(t, err)
		raw3, err := json.Marshal(out3)
		require.NoError(t, err)
		jcs3, sum3 := pg4MaskTopWallClock(t, raw3, "due")
		fix.TickNoWitness = append(fix.TickNoWitness, pg4TickCase{Name: "migrated_stamp_now", OutputJCS: jcs3, OutputSHA256: sum3})

		// Unmigrated shelf: stampNow falls back to scheduled tick (`stamped_on_demand: false`).
		pUn := newPG4PartyOpts(t, "pg4-tick-unmig", "unmigrated", false, &pg4WitnessOpts{interval: "5m", jitter: "0s"})
		outUn, err := pUn.session.tick(ctx, true, true, 0)
		require.NoError(t, err)
		rawUn, err := json.Marshal(outUn)
		require.NoError(t, err)
		jcsUn, sumUn := pg4MaskTopWallClock(t, rawUn, "due")
		fix.TickNoWitness = append(fix.TickNoWitness, pg4TickCase{Name: "unmigrated_stamp_now_falls_back", OutputJCS: jcsUn, OutputSHA256: sumUn})
	}

	// 5. dealTickCommand CLI flag refusals + CLI `deal tick` (no witness).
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
		stdout, _, cErr := pg4RunCLIProfile(t, prof, "", "tick")
		require.NoError(t, cErr)
		jcs, sum := pg4MaskTopWallClock(t, []byte(stdout), "due")
		fix.CLITick = append(fix.CLITick, pg4TickCase{Name: "cli_tick_no_witness", OutputJCS: jcs, OutputSHA256: sum})

		// Real CLI `deal tick --now` (stamps on demand immediately).
		stdoutNow, _, cErr := pg4RunCLIProfile(t, prof, "", "tick", "--now")
		require.NoError(t, cErr)
		jcs, sum = pg4MaskTopWallClock(t, []byte(stdoutNow), "due")
		fix.CLITick = append(fix.CLITick, pg4TickCase{Name: "cli_tick_now_no_witness", OutputJCS: jcs, OutputSHA256: sum})

		// Real CLI `deal tick --unless-scheduled` (no scheduled send recorded -> stamps now).
		stdoutUnless, _, cErr := pg4RunCLIProfile(t, prof, "", "tick", "--unless-scheduled")
		require.NoError(t, cErr)
		jcs, sum = pg4MaskTopWallClock(t, []byte(stdoutUnless), "due")
		fix.CLITick = append(fix.CLITick, pg4TickCase{Name: "cli_tick_unless_scheduled_stamps_now", OutputJCS: jcs, OutputSHA256: sum})

		// Real CLI `deal tick --wait-up-to 1ms` (due is 5m away > until -> returns immediately without sleeping).
		stdoutWait, _, cErr := pg4RunCLIProfile(t, prof, "", "tick", "--wait-up-to", "1ms")
		require.NoError(t, cErr)
		jcs, sum = pg4MaskTopWallClock(t, []byte(stdoutWait), "due")
		fix.CLITick = append(fix.CLITick, pg4TickCase{Name: "cli_tick_wait_up_to_not_due", OutputJCS: jcs, OutputSHA256: sum})
	}

	pg4Compare(t, "cadence.json", pg4Marshal(t, fix))
}

func pg4WitnessSizes(ws []cll.WitnessState) []uint64 {
	out := make([]uint64, len(ws))
	for i, w := range ws {
		out[i] = w.CheckpointSize
	}
	return out
}
