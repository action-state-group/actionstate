// SPDX-License-Identifier: Apache-2.0

package ucp

import (
	"os"
	"regexp"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
)

// neutralReaderTime is the commit time (UTC, yyyymmddhhmmss) of capsule-evidence's
// 48aa8c2fe (PR 955): the first commit whose adapter reads the protocol-neutral
// record names (commerce.*) of the evidence-link extension. Pins before it
// (go/v0.8.1 and older, and its parent 86f4f4fce) reject a commerce.deal record,
// and the ARD demo's UCP checkout writes them (evidencebook#2011, PR 0).
const neutralReaderTime = 20261217072428

var pinLine = regexp.MustCompile(`(?m)^\s*github\.com/action-state-group/capsule-evidence/go (v\S+)`)
var pseudo = regexp.MustCompile(`^v0\.\d+\.\d+-(?:0\.)?(\d{14})-[0-9a-f]{12}$`)
var release = regexp.MustCompile(`^v0\.(\d+)\.(\d+)$`)

// TestPinnedAdapterReadsNeutralNames fails if either module's capsule-evidence
// pin moves behind the neutral-name reader. The reader's own tests run over
// agent-action-capsule's vectors upstream; this keeps both pins from going
// behind them. A pseudo-version must be at or after the reader's commit time;
// a release must be later than v0.8.1, the newest tag when the reader landed.
func TestPinnedAdapterReadsNeutralNames(t *testing.T) {
	for _, mod := range []string{"../../go.mod", "../../capsulectl/go.mod"} {
		b, err := os.ReadFile(mod)
		require.NoError(t, err)
		m := pinLine.FindSubmatch(b)
		require.NotNilf(t, m, "%s has no capsule-evidence/go pin", mod)
		v := string(m[1])
		if p := pseudo.FindStringSubmatch(v); p != nil {
			ts, _ := strconv.ParseInt(p[1], 10, 64)
			require.GreaterOrEqualf(t, ts, int64(neutralReaderTime), "%s pins %s, before the neutral-name reader", mod, v)
			continue
		}
		r := release.FindStringSubmatch(v)
		require.NotNilf(t, r, "%s pins %s, neither a release nor a pseudo-version", mod, v)
		minor, _ := strconv.Atoi(r[1])
		patch, _ := strconv.Atoi(r[2])
		require.Truef(t, minor > 8 || (minor == 8 && patch > 1), "%s pins %s, a release before the neutral-name reader", mod, v)
	}
}
