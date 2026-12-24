// SPDX-License-Identifier: Apache-2.0

package check

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The engine command this module pins, which the release ships, allows a change
// of only the cabin on a basic-economy reservation (evidencebook#3059).
func TestPinnedEngineAllowsABasicEconomyCabinChange(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the engine command")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "capsule-engine")
	if out, err := exec.Command("go", "build", "-o", bin, "github.com/action-state-group/actionstate/engine/go/cmd/capsule-engine").CombinedOutput(); err != nil {
		t.Fatalf("build the engine command: %v\n%s", err, out)
	}
	policy := filepath.Join(dir, "policy.md")
	require.NoError(t, os.WriteFile(policy, []byte("The current time is 2024-05-15 15:00:00 EST.\n"), 0o600))
	bookings := filepath.Join(dir, "db.json")
	require.NoError(t, os.WriteFile(bookings, []byte(`{"flights":{"HAT001":{"dates":{"2024-05-20":{"status":"available"}}}}}`), 0o600))
	request, err := json.Marshal(map[string]any{
		"clause": map[string]any{"id": "policy_compliance.within_fare_rules"},
		"policy": policy, "booking_db": bookings,
		"agent_interaction": map[string]any{"messages": []any{
			map[string]any{"role": "tool", "content": `{"reservation_id":"R","cabin":"basic_economy","flights":[{"flight_number":"HAT001","date":"2024-05-20"}]}`},
			map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{"id": "u", "name": "update_reservation_flights",
				"arguments": map[string]any{"reservation_id": "R", "cabin": "economy",
					"flights": []any{map[string]any{"flight_number": "HAT001", "date": "2024-05-20"}}}}}},
		}},
	})
	require.NoError(t, err)
	cmd := exec.Command(bin, "outcomes", "check")
	cmd.Stdin = strings.NewReader(string(request))
	out, err := cmd.Output()
	require.NoError(t, err)
	var answer struct{ Verdict, Rationale string }
	require.NoError(t, json.Unmarshal(out, &answer))
	assert.Equal(t, "met", answer.Verdict, answer.Rationale)
}
