package deal

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// deal pin replaces and clears an existing profile's materiality predicate,
// the path the core's removed `profile update --materiality` was
// (capsule-cli#838).
func TestDealPinReplacesAndClearsTheMaterialityPredicate(t *testing.T) {
	materialityFixture(t)
	first := writePredicate(t, `{"type":"materiality-predicate/v0","name":"dates only","version":"1","material":[{"field":"when"}]}`)
	second := writePredicate(t, `{"type":"materiality-predicate/v0","name":"place only","version":"1","material":[{"field":"place"}]}`)

	pin(t, first)
	assert.Equal(t, []string{"when"}, pausedOn(flightCheck(t)))
	pin(t, second)
	assert.Equal(t, []string{"place"}, pausedOn(flightCheck(t)), "a new pin replaces the old one")
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	assert.Equal(t, second, p.Materiality.Predicate)

	pin(t, "")
	p, err = cli.LoadProfile("deal")
	require.NoError(t, err)
	assert.Empty(t, p.Materiality.Predicate)
	assert.Empty(t, p.Materiality.Digest)
	assert.Equal(t, "pause", flightCheck(t)["verdict"], "cleared, every pick pauses again")
}

func TestDealPinRefusesWithNothingToPin(t *testing.T) {
	materialityFixture(t)
	_, err := invoke(t, "", "--profile", "deal", "deal", "pin")
	assert.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, err.Error(), "--materiality or --rules-checker")
}

// A legacy deal checker pins and clears through deal pin; a
// check-plugin pin is the core's and deal pin will not overwrite it.
func TestDealPinSetsAndClearsALegacyRulesChecker(t *testing.T) {
	materialityFixture(t)
	stub := homeStub(t, "legacy-rules", `echo ok`)
	trustRoots(t, stub)
	pinChecker(t, map[string]any{"command": []string{stub}})
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	assert.Equal(t, []string{stub}, p.RulesChecker.Command)
	assert.NotEmpty(t, p.RulesChecker.SHA256)

	out, err := invoke(t, "", "--profile", "deal", "deal", "pin", "--rules-checker", "")
	require.NoError(t, err, out)
	p, err = cli.LoadProfile("deal")
	require.NoError(t, err)
	assert.Empty(t, p.RulesChecker.Command)

	pinChecker(t, map[string]any{"command": []string{stub}, "protocol": cli.CheckProtocol})
	_, err = invoke(t, "", "--profile", "deal", "deal", "pin", "--rules-checker", writePin(t, map[string]any{"command": []string{stub}}))
	assert.ErrorIs(t, err, cli.ErrInput, "a check-plugin pin is changed through profile update")
	p, err = cli.LoadProfile("deal")
	require.NoError(t, err)
	assert.Equal(t, cli.CheckProtocol, p.RulesChecker.Protocol)
}

// deal doctor: no predicate is a notice (checks fail safe), one that no longer
// matches its pin exits 3 with its reason, and a good one reports its digest.
func TestDealDoctorReportsTheMaterialityPinAndExitsThreeOnACorruptOne(t *testing.T) {
	materialityFixture(t)
	out, err := invoke(t, "", "--profile", "deal", "deal", "doctor")
	require.NoError(t, err, out)
	var none map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &none))
	assert.Contains(t, none["materiality"].(map[string]any)["notice"], "every attribute the agent picks pauses the check")

	path := writePredicate(t, `{"type":"materiality-predicate/v0","name":"x","version":"1","material":[]}`)
	pin(t, path)
	out, err = invoke(t, "", "--profile", "deal", "deal", "doctor")
	require.NoError(t, err, out)
	assert.Contains(t, out, `"ok":true`)

	require.NoError(t, os.WriteFile(path, []byte(`{"type":"materiality-predicate/v0","name":"x","version":"2","material":[]}`), 0o600))
	out, err = invoke(t, "", "--profile", "deal", "deal", "doctor")
	require.ErrorIs(t, err, cli.ErrPartial, "a corrupt pin exits 3")
	assert.Contains(t, out, `"ok":false`)
}

// A check-plugin pin is the core's to change or remove: deal pin refuses to
// replace it and refuses to clear it (clearing would let record action run
// with no check). Another plugin's SQLite profile is not a deal profile, for
// pin and for doctor alike.
func TestDealPinLeavesACheckPluginPinAndAnotherPluginsProfileAlone(t *testing.T) {
	materialityFixture(t)
	stub := homeStub(t, "check-own", `echo ok`)
	trustRoots(t, stub)
	pinChecker(t, map[string]any{"command": []string{stub}, "protocol": cli.CheckProtocol})
	for _, value := range []string{"", writePin(t, map[string]any{"command": []string{stub}})} {
		_, err := invoke(t, "", "--profile", "deal", "deal", "pin", "--rules-checker", value)
		require.ErrorIs(t, err, cli.ErrInput)
		assert.Contains(t, err.Error(), "pins a check plugin")
	}
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	assert.Equal(t, cli.CheckProtocol, p.RulesChecker.Protocol, "the check-plugin pin is unchanged")

	p.Name, p.Log, p.Namespace = "other", "book", "book"
	require.NoError(t, cli.SaveProfile(p, false))
	_, err = invoke(t, "", "--profile", "other", "deal", "pin", "--materiality", "")
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, err.Error(), "not a deal profile")
	_, err = invoke(t, "", "--profile", "other", "deal", "doctor")
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, err.Error(), "not a deal profile")
}
