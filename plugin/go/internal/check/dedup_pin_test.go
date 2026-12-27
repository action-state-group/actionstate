// SPDX-License-Identifier: Apache-2.0

package check

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPinCheckAndPluginCommands(t *testing.T) {
	cmds := Commands()
	require.Len(t, cmds, 2)

	byUse := map[string]int{}
	for i, cmd := range cmds {
		byUse[cmd.Use] = i
		assert.True(t, cmd.Hidden)
		assert.True(t, cmd.DisableFlagParsing)
		assert.NotEmpty(t, cmd.Short)
		require.NotNil(t, cmd.RunE)
	}

	require.Contains(t, byUse, CommandWord)
	require.Contains(t, byUse, "check")

	checkCmd := cmds[byUse["check"]]
	var out bytes.Buffer
	checkCmd.SetIn(bytes.NewReader(nil))
	checkCmd.SetOut(&out)
	err := checkCmd.RunE(checkCmd, []string{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), CheckUsage)

	plugCmd := cmds[byUse[CommandWord]]
	out.Reset()
	plugCmd.SetIn(bytes.NewReader(nil))
	plugCmd.SetOut(&out)
	err = plugCmd.RunE(plugCmd, []string{"--bad-flag"})
	require.Error(t, err)

	t.Run("check command success path matches GuardCheck", func(t *testing.T) {
		raw, err := os.ReadFile(repeatInput)
		require.NoError(t, err)
		var wantBuf bytes.Buffer
		require.NoError(t, GuardCheck(nil, bytes.NewReader(raw), &wantBuf))

		var gotBuf bytes.Buffer
		checkCmd.SetIn(bytes.NewReader(raw))
		checkCmd.SetOut(&gotBuf)
		require.NoError(t, checkCmd.RunE(checkCmd, []string{"--emit", "external-check-result/v0"}))
		assert.JSONEq(t, wantBuf.String(), gotBuf.String())
	})

	t.Run("check-plugin command success path writes valid CheckAnswer", func(t *testing.T) {
		inBytes, err := json.Marshal(input(payloadAs(t, "seller")))
		require.NoError(t, err)
		var gotBuf bytes.Buffer
		plugCmd.SetIn(bytes.NewReader(inBytes))
		plugCmd.SetOut(&gotBuf)
		require.NoError(t, plugCmd.RunE(plugCmd, []string{"--pack", seller}))
		ans, err := cli.ParseCheckAnswer(bytes.TrimSpace(gotBuf.Bytes()))
		require.NoError(t, err, gotBuf.String())
		assert.Equal(t, cli.DecisionAllow, ans.Decision)
		assert.Equal(t, []string{CodeRulesPass, CodeRuleset}, codes(ans))
	})
}
