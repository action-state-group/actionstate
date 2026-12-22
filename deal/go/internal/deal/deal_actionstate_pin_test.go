// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/internal/plugin/testtmp"
)

// A profile's rules checker pinned to capsulectl-actionstate's `guard check`
// gets what a pin of capsule-engine's `guard check` gets (evidencebook#1694).

var (
	actionstateOnce sync.Once
	actionstatePath string
	actionstateErr  error
)

// checkerPins are the engine and the launcher, in one trusted plugin root.
func checkerPins(t *testing.T) (engine, launcher string) {
	t.Helper()
	actionstateOnce.Do(func() {
		dir, err := testtmp.MkdirTemp("actionstate-")
		if err != nil {
			actionstateErr = err
			return
		}
		actionstatePath = filepath.Join(dir, "capsulectl-actionstate")
		out, err := testtmp.Exec("go", "-C", filepath.Join("..", "..", "..", "..", "plugin", "go"), "build", "-o", actionstatePath, "./cmd/capsulectl-actionstate")
		if err != nil {
			actionstateErr = fmt.Errorf("go build capsulectl-actionstate: %v: %s", err, out)
		}
	})
	require.NoError(t, actionstateErr)
	engine = everydayEngine(t)
	launcher = filepath.Join(filepath.Dir(engine), "capsulectl-actionstate")
	copyFile(t, actionstatePath, launcher)
	return engine, launcher
}

// withoutSHA is a check's rules block less the one member that names the
// executable, which it must name truly.
func withoutSHA(t *testing.T, check map[string]any, binary string) map[string]any {
	t.Helper()
	rules, ok := check["rules"].(map[string]any)
	require.True(t, ok, "%v", check)
	assert.Equal(t, fileSHA(t, binary), rules["checker_sha256"])
	delete(rules, "checker_sha256")
	return rules
}

func TestAnActionstatePinChecksAsTheEnginePinDoes(t *testing.T) {
	for _, tc := range []struct {
		name string
		// limits writes the limits file and returns the pin's flags.
		flags func(t *testing.T) []string
		want  func(t *testing.T, check map[string]any)
	}{
		{"within the limits", func(t *testing.T) []string {
			return []string{"--limits", writeJSON(t, everydayLimits(7000, 10000))}
		}, func(t *testing.T, c map[string]any) {
			assertCaps(t, c, "per_purchase", "pass", 7000, 6000)
			assertCaps(t, c, "7d", "pass", 10000, 6000)
		}},
		{"over the per-order limit, with a rule that is no limit", func(t *testing.T) []string {
			return []string{"--limits", writeJSON(t, everydayLimits(5000, 100000))}
		}, func(t *testing.T, c map[string]any) {
			assert.Equal(t, "pause", c["verdict"])
			assertCaps(t, c, "per_purchase", "fail", 5000, 6000)
			assert.Equal(t, "fail", rulesFinding(t, c, "r06-new-merchant")["verdict"])
		}},
		{"a period left unchecked", func(t *testing.T) []string {
			limits := `{"format":"policy-profile/v0","packs":[{"pack":"asg/everyday","parameters":{"caps":{"per_action_minor":{"money.purchase":5000}}}}]}`
			return []string{"--limits", writeJSON(t, limits), "--unchecked-caps", "window"}
		}, func(t *testing.T, c map[string]any) {
			assertCaps(t, c, "per_purchase", "fail", 5000, 6000)
		}},
		{"a relative limits path", func(t *testing.T) []string {
			dir := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(dir, "limits.json"), []byte(everydayLimits(5000, 100000)), 0o600))
			t.Chdir(dir)
			return []string{"--limits", "limits.json"}
		}, func(t *testing.T, c map[string]any) {
			assertCaps(t, c, "per_purchase", "fail", 5000, 6000)
		}},
		{"a limits file that is no profile: no checker answer", func(t *testing.T) []string {
			return []string{"--limits", writeJSON(t, `{}`)}
		}, func(t *testing.T, c map[string]any) {
			rules := c["rules"].(map[string]any)
			assert.Equal(t, "not_evaluated", rules["status"])
			assert.Equal(t, "refused", rules["cause"])
			assert.Nil(t, rules["findings"])
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := everydayBuyer(t)
			engine, launcher := checkerPins(t)
			flags := tc.flags(t)

			pinChecker(t, map[string]any{"command": slices.Concat([]string{engine, "guard", "check"}, flags)})
			of := everydayPayCheck(t, h.dealID, 6000, v1LnHash)
			tc.want(t, of)
			pinChecker(t, map[string]any{"command": slices.Concat([]string{launcher, "guard", "check"}, flags)})
			got := everydayPayCheck(t, h.dealID, 6000, v1LnHash)
			tc.want(t, got)

			assert.Equal(t, of["verdict"], got["verdict"])
			assert.Equal(t, of["card"], got["card"])
			// A checker that could not answer says so under its own name.
			assert.Equal(t, differenceTexts(of), strings.ReplaceAll(differenceTexts(got), "capsulectl-actionstate:", "capsule-engine:"))
			wantRules, gotRules := withoutSHA(t, of, engine), withoutSHA(t, got, launcher)
			if wantRules["status"] == "not_evaluated" {
				// The words of a refusal are each checker's own.
				delete(wantRules, "reason")
				delete(gotRules, "reason")
			}
			assert.Equal(t, wantRules, gotRules)
		})
	}
}

// The send runs the pinned checker again, on the original arguments: limits
// lowered after the person approved the check refuse it, and nothing is sent.
func TestAnActionstatePinIsRunAgainAtSend(t *testing.T) {
	h := everydayBuyer(t)
	_, launcher := checkerPins(t)
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "limits.json"), []byte(everydayLimits(7000, 10000)), 0o600))
	t.Chdir(dir)
	pinChecker(t, map[string]any{"command": []string{launcher, "guard", "check", "--limits", "limits.json"}})
	out := everydayPayCheck(t, h.dealID, 6000, v1LnHash)
	assertCaps(t, out, "per_purchase", "pass", 7000, 6000)
	check := out["check_id"].(string)
	require.Equal(t, "pause", out["verdict"], "a first payment asks")
	_, err := answer(t, h.dealID, check, "Buy anyway", shownCard(t, out["card"].(string)))
	require.NoError(t, err)
	send := []string{"settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash"}

	require.NoError(t, os.WriteFile(filepath.Join(dir, "limits.json"), []byte(everydayLimits(5000, 10000)), 0o600))
	err = dealRunErr(t, send...)
	assert.ErrorContains(t, err, "r05-spending-limits")
	noSideEffect(t, h, check)

	require.NoError(t, os.WriteFile(filepath.Join(dir, "limits.json"), []byte(everydayLimits(7000, 10000)), 0o600))
	dealRun(t, send...)
}

// A caps finding carries the pinned file's figure, so a host that expects
// another figure can tell.
func TestAnActionstatePinCarriesTheFiguresOfItsLimits(t *testing.T) {
	h := everydayBuyer(t)
	_, launcher := checkerPins(t)
	pinChecker(t, map[string]any{"command": []string{launcher, "guard", "check", "--limits", writeJSON(t, everydayLimits(4200, 100000))}})
	out := everydayPayCheck(t, h.dealID, 6000, v1LnHash)
	assertCaps(t, out, "per_purchase", "fail", 4200, 6000)
}

// The rules input of a launcher pin is kept and replays, and the deal reads
// the same in its report as under the engine's pin.
func TestAnActionstatePinReplaysAndReportsAsTheEnginePinDoes(t *testing.T) {
	run := func(t *testing.T, useLauncher bool) (claims []string, report []string) {
		h := everydayBuyer(t)
		engine, launcher := checkerPins(t)
		if useLauncher {
			engine = launcher
		}
		pinChecker(t, map[string]any{"command": []string{engine, "guard", "check", "--limits", writeJSON(t, everydayLimits(5000, 100000))}})
		check := everydayPayCheck(t, h.dealID, 6000, v1LnHash)
		result := rulesResultOf(t, h.dealID, check)
		require.Equal(t, rulesResultSealed, result["status"], "%v", result)
		for _, c := range result["result"].(map[string]any)["claims"].([]any) {
			m := c.(map[string]any)
			claims = append(claims, fmt.Sprint(m["id"], " ", m["verdict"]))
		}
		payOn(t, h.dealID, check)
		out := dealRun(t, "report", "--deal", h.dealID)
		body := out["report"].(map[string]any)
		report = []string{string(mustJSON(t, out["you_chose"])), string(mustJSON(t, body["rows"])), string(mustJSON(t, out["voice"]))}
		return claims, report
	}
	var engineClaims, engineReport []string
	t.Run("engine", func(t *testing.T) { engineClaims, engineReport = run(t, false) })
	t.Run("launcher", func(t *testing.T) {
		claims, report := run(t, true)
		assert.Equal(t, engineClaims, claims)
		assert.Equal(t, engineReport, report)
		assert.NotContains(t, report[0], "you chose", "no label the host showed: nothing is said of the choice")
	})
}

// A failing run is one stderr line and a nonzero exit, with capsule-engine's
// words under the launcher's name. The engine prints nothing on stdout; the
// launcher prints the one capsule-cli-result/v1 failure object (evidencebook
// #2447), which a deal check never reads: it rejects a nonzero exit before
// parsing stdout and takes only stderr's first line.
func TestTheActionstateGuardCheckFailsAsTheEngineDoes(t *testing.T) {
	engine, launcher := checkerPins(t)
	out, err := testtmp.Exec("go", "list", "-m", "-f", "{{.Dir}}", "github.com/action-state-group/actionstate/engine/go")
	require.NoError(t, err, string(out))
	valid, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(out)), "guard", "external", "testdata", "ard-hold", "input.json"))
	require.NoError(t, err)
	run := func(t *testing.T, binary string, stdin []byte, args []string, object bool) string {
		var stdout, stderr bytes.Buffer
		cmd := exec.CommandContext(t.Context(), binary, args...)
		cmd.Stdin = bytes.NewReader(stdin)
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		var exit *exec.ExitError
		require.True(t, errors.As(err, &exit), "%v", err)
		assert.Equal(t, 2, exit.ExitCode())
		if object {
			var failure map[string]any
			require.NoError(t, json.Unmarshal(stdout.Bytes(), &failure), stdout.String())
			assert.Equal(t, "capsule-cli-result/v1", failure["spec_version"])
			assert.Equal(t, "invalid_input", failure["error_class"])
		} else {
			assert.Empty(t, stdout.String())
		}
		assert.Equal(t, 1, strings.Count(stderr.String(), "\n"), stderr.String())
		return stderr.String()
	}
	for name, tc := range map[string]struct {
		stdin []byte
		args  []string
	}{
		"a limits file that is no profile": {valid, []string{"--limits", writeJSON(t, `{}`)}},
		"a limits file that is not there":  {valid, []string{"--limits", "nowhere.json"}},
		"an input that does not validate":  {[]byte(`{}`), nil},
		"an unknown flag":                  {valid, []string{"--nope"}},
		"an argument":                      {valid, []string{"extra"}},
	} {
		t.Run(name, func(t *testing.T) {
			args := slices.Concat([]string{"guard", "check"}, tc.args)
			want, got := run(t, engine, tc.stdin, args, false), run(t, launcher, tc.stdin, args, true)
			// Each names itself and its own flags in its usage line.
			if strings.Contains(want, "usage: ") {
				assert.Contains(t, got, "usage: capsulectl-actionstate guard check")
			} else {
				assert.Equal(t, want, strings.Replace(got, "capsulectl-actionstate: ", "capsule-engine: ", 1))
			}
		})
	}
}
