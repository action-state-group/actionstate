package deal

import (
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
	gateHit = func(rule, needle string, matched []byte) {
		*hits = append(*hits, gateHitLine(rule, needle, matched))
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

// gateHitLine is one refusal: the rule, the needle and the text it matched in.
func gateHitLine(rule, needle string, matched []byte) string {
	return fmt.Sprintf("%s %q in %q", rule, needle, matched)
}

// Each rule that refuses a private value records its needle and the text where
// it matched, not an earlier near miss.
func TestTheGateRecordsTheNeedleItRefused(t *testing.T) {
	hits := recordGateHits(t)
	// An earlier, longer word that holds the name does not match it.
	far := "disgrace " + strings.Repeat("and then ", 20)
	for name, c := range map[string]struct {
		data                       string
		secrets, words, placeWords []string
		want                       []string
	}{
		"a value":          {data: `{"a":"ref 4471 x"}`, secrets: []string{"4471"}, want: []string{`private value "4471"`, "ref 4471 x"}},
		"a word":           {data: `{"a":"` + far + `ask grace today"}`, words: []string{"Grace"}, want: []string{`word "grace"`, "ask grace today"}},
		"an encoded word":  {data: `{"a":"AAAAR3JhY2U="}`, words: []string{"Grace"}, want: []string{`encoded word "R3JhY2U="`, "aaaar3jhy2u="}},
		"an encoded place": {data: `{"a":"AAAAR3JhY2U="}`, placeWords: []string{"Grace"}, want: []string{`encoded place word "R3JhY2U="`, "aaaar3jhy2u="}},
		"a place word":     {data: `{"a":"` + far + `by the grace gate"}`, placeWords: []string{"Grace"}, want: []string{`place word "grace"`, "by the grace gate"}},
		"a reversed place": {data: `{"a":"by the ecarg gate"}`, placeWords: []string{"Grace"}, want: []string{`place word "ecarg"`, "by the ecarg gate"}},
		"a spelled word":   {data: `{"a":"L-a-r-k-s-p-u-r"}`, words: []string{"Larkspur"}, want: []string{"spelled word", "L-a-r-k-s-p-u-r"}},
		"a spelled number": {data: `{"a":"7/3/9/1/4/2"}`, secrets: []string{"739142"}, want: []string{`spelled number "739142"`, "739142"}},
		"a spelled value":  {data: `{"a":"h/u/n/t/e/r/k"}`, secrets: []string{"hunterk"}, want: []string{"spelled value", "h/u/n/t/e/r/k"}},
	} {
		*hits = nil
		require.Error(t, gateCheck([]byte(c.data), c.secrets, c.words, c.placeWords, nil, 0), name)
		require.Len(t, *hits, 1, name)
		for _, want := range c.want {
			assert.Contains(t, (*hits)[0], want, name)
		}
		assert.NotContains(t, (*hits)[0], "disgrace", name)
	}
	*hits = nil
	require.NoError(t, gateCheck([]byte(`{"a":"nothing private"}`), []string{"4471"}, nil, nil, nil, 0))
	assert.Empty(t, *hits)
	for i := range gateHitsKept + 1 {
		require.Error(t, gateCheck(fmt.Appendf(nil, `{"a":"n%d 4471"}`, i), []string{"4471"}, nil, nil, nil, 0))
	}
	require.Len(t, *hits, gateHitsKept)
	assert.Contains(t, (*hits)[0], "n1 4471")
}
