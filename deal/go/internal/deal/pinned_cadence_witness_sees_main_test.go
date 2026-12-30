// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"testing"
	"testing/cryptotest"
	"time"

	"github.com/stretchr/testify/require"
)

// TestPinnedCadenceWitnessSeesMain pins the two `witness_sees` strings returned
// by `dealSession.tick` when a witness is configured (`dealWitnessSees` and
// `dealWitnessSeesNow` in deal_cadence.go:26,30).
//
// Expected bytes come from main (PR #4116, commit fca8fd5cc), which
// intentionally updated both sentences after deal/go/v0.51.0 (see
// testdata/pinned/group4/README.md). Controlled by PINNED_GROUP4_MAIN_OUT so
// regenerating v0.51.0 fixtures via PINNED_GROUP4_OUT never overwrites it.
type pg4CadenceWitnessSeesFixture struct {
	Target string        `json:"target"`
	Cases  []pg4TickCase `json:"cases"`
}

func TestPinnedCadenceWitnessSeesMain(t *testing.T) {
	ctx := t.Context()
	cryptotest.SetGlobalRandom(t, pg4Seed("TestPinnedCadenceWitnessSeesMain"))

	witnessKey := pg4Ed25519Key("cadence-witness-sees")
	wopts := &pg4WitnessOpts{
		endpoint: "https://witness.example",
		pubHex:   pg4PubHex(witnessKey),
		interval: "5m",
		jitter:   "0s",
	}
	p := newPG4PartyOpts(t, "pg4-cad-sees", "witness-sees", true, wopts)

	fix := pg4CadenceWitnessSeesFixture{
		Target: "deal/go/internal/deal/deal_cadence.go (main-pinned witness_sees: PR #4116)",
	}

	// Scheduled tick with budget = 1ms (< deliverFloor = 2s) -> zero network,
	// exercises dealWitnessSees.
	before1 := time.Now().UTC().Truncate(time.Second)
	out1, err := p.session.tick(ctx, false, false, time.Millisecond)
	after1 := time.Now().UTC().Truncate(time.Second)
	require.NoError(t, err)
	raw1, err := json.Marshal(out1)
	require.NoError(t, err)
	jcs1, sum1, _ := pg4MaskTopWallClockWindow(t, raw1, before1.Add(5*time.Minute), after1.Add(5*time.Minute), "due")
	fix.Cases = append(fix.Cases, pg4TickCase{Name: "scheduled_tick_witness_sees", OutputJCS: jcs1, OutputSHA256: sum1})

	// On-demand stamp with budget = 1ms (< deliverFloor = 2s) -> zero network,
	// exercises dealWitnessSeesNow.
	before2 := time.Now().UTC().Truncate(time.Second)
	out2, err := p.session.tick(ctx, true, true, time.Millisecond)
	after2 := time.Now().UTC().Truncate(time.Second)
	require.NoError(t, err)
	raw2, err := json.Marshal(out2)
	require.NoError(t, err)
	jcs2, sum2, _ := pg4MaskTopWallClockWindow(t, raw2, before2.Add(5*time.Minute), after2.Add(5*time.Minute), "due")
	fix.Cases = append(fix.Cases, pg4TickCase{Name: "on_demand_tick_witness_sees_now", OutputJCS: jcs2, OutputSHA256: sum2})

	pg4CompareMain(t, "cadence_witness_sees_main.json", pg4Marshal(t, fix))
}
