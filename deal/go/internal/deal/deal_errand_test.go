// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"path/filepath"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAnErrandBegunFromThePersonsWordsIsListedAndReadBack(t *testing.T) {
	newV1Side(t)
	first := dealRun(t, "note", "--from", "person", "--words", "find me a used road bike under 600")
	id := first["deal_id"].(string)
	require.Regexp(t, errandIDPattern, id)
	assert.Equal(t, "errand", first["kind"])
	assert.Equal(t, errandState, first["state"])
	dealRun(t, "note", "--from", "person", "--words", "size 56", "--deal", id)

	// A new session reads both back, with who said them.
	deals, _ := v1List(t)
	noted := deals[id]["noted"].([]any)
	require.Len(t, noted, 2)
	assert.Equal(t, "find me a used road bike under 600", noted[0].(map[string]any)["words"])
	assert.Equal(t, "size 56", noted[1].(map[string]any)["words"])
	assert.Equal(t, "person", noted[1].(map[string]any)["from"])
	assert.Contains(t, dealRunText(t, "list"), id+"\terrand\t"+errandState)

	ranged, _ := v1List(t, "--since", "2026-09-27")
	assert.Contains(t, ranged, id)
	later, _ := v1List(t, "--since", "2026-09-28")
	assert.NotContains(t, later, id)

	// Sealed as messages from the user, under no deal id, and without the words.
	withSession(t, func(s *dealSession) {
		st, err := s.dealStore(t.Context())
		require.NoError(t, err)
		records, err := st.DealJournal(t.Context(), id)
		require.NoError(t, err)
		require.Len(t, records, 2)
		for _, r := range records {
			assert.Equal(t, xdealv1.TypeMessage, r.Block.RecordType)
			assert.Empty(t, r.Block.DealID)
			payload, _, err := xdealv1.Encode(r)
			require.NoError(t, err)
			require.NoError(t, xdealv1.Check(payload))
			assert.NotContains(t, string(payload), "road bike")
		}
	})

	// A deal begun afterwards in the same store runs as before.
	offer := dealRun(t, "offer", "--input", writeJSON(t, v1OfferInput), "--out", filepath.Join(t.TempDir(), "o.json"))
	deals, _ = v1List(t)
	assert.Contains(t, deals, offer["deal_id"].(string))
	assert.Contains(t, deals, id)
}

func TestNoteFromRefusesWhatIsNotAnErrand(t *testing.T) {
	newV1Side(t)
	for name, c := range map[string]struct {
		args []string
		want string
	}{
		"another speaker": {[]string{"--from", "shop", "--words", "x"}, "--from must be person"},
		"no words":        {[]string{"--from", "person"}, "needs --words"},
		"another option":  {[]string{"--from", "person", "--words", "x", "--kind", "message"}, "not --kind"},
		"a deal id":       {[]string{"--from", "person", "--words", "x", "--deal", "deal-0123456789abcdef"}, "errand- id"},
		"unknown errand":  {[]string{"--from", "person", "--words", "x", "--deal", "errand-0123456789abcdef"}, "unknown errand"},
	} {
		t.Run(name, func(t *testing.T) {
			err := dealRunErr(t, append([]string{"note"}, c.args...)...)
			require.ErrorContains(t, err, c.want)
		})
	}
	id := dealRun(t, "note", "--from", "person", "--words", "x")["deal_id"].(string)
	require.ErrorContains(t, dealRunErr(t, "report", "--deal", id), "--deal must be")
}
