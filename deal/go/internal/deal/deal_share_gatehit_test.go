package deal

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// gateHitsKept is how many of a test's last refusals are logged.
const gateHitsKept = 5

// recordGateHits keeps the needles the share gate refused in this test, and
// logs them only if the test fails, so a test that expects a refusal says
// nothing (evidencebook#2856). Every value it can print is a test's own.
func recordGateHits(t *testing.T) *[]string {
	t.Helper()
	hits := new([]string)
	old := gateHit
	gateHit = func(rule, needle string, scanned []byte) {
		*hits = append(*hits, gateHitLine(rule, needle, scanned))
		*hits = (*hits)[max(0, len(*hits)-gateHitsKept):]
	}
	t.Cleanup(func() {
		gateHit = old
		if t.Failed() {
			t.Logf("share gate refusals (evidencebook#2856):\n%s", strings.Join(*hits, "\n"))
		}
	})
	return hits
}

// gateHitLine is one refusal: the rule, the needle and the text around it. A
// needle found only after folding or joining is not in the text as it stands,
// so the text's start is shown then.
func gateHitLine(rule, needle string, scanned []byte) string {
	const around = 80
	at := max(0, bytes.Index(bytes.ToLower(scanned), []byte(strings.ToLower(needle))))
	return fmt.Sprintf("%s %q in %q", rule, needle, scanned[max(0, at-around):min(len(scanned), at+len(needle)+around)])
}

// Each rule that refuses a private value records its needle.
func TestTheGateRecordsTheNeedleItRefused(t *testing.T) {
	hits := recordGateHits(t)
	for name, c := range map[string]struct {
		data                       string
		secrets, words, placeWords []string
		rule, needle               string
	}{
		"a value":        {data: `{"a":"ref 4471 x"}`, secrets: []string{"4471"}, rule: "private value", needle: "4471"},
		"a word":         {data: `{"a":"ask grace today"}`, words: []string{"Grace"}, rule: "word", needle: "grace"},
		"a place word":   {data: `{"a":"by the larkspur gate"}`, placeWords: []string{"Larkspur"}, rule: "place word", needle: "larkspur"},
		"a spelled word": {data: `{"a":"L-a-r-k-s-p-u-r"}`, words: []string{"Larkspur"}, rule: "spelled word", needle: ""},
	} {
		*hits = nil
		require.Error(t, gateCheck([]byte(c.data), c.secrets, c.words, c.placeWords, nil, 0), name)
		require.Len(t, *hits, 1, name)
		assert.Contains(t, (*hits)[0], c.rule, name)
		assert.Contains(t, (*hits)[0], c.needle, name)
	}
	*hits = nil
	require.NoError(t, gateCheck([]byte(`{"a":"nothing private"}`), []string{"4471"}, nil, nil, nil, 0))
	assert.Empty(t, *hits)
}
