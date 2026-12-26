// SPDX-License-Identifier: Apache-2.0

package check

import (
	"bytes"
	"testing"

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
}
