package deal

import (
	"math/rand/v2"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A word is found exactly where the expression alone finds it, on text as it
// comes and folded as the gate folds it: letters whose other case is a letter
// of its own (the Kelvin sign, the long s), spaces and line breaks inside the
// word, accents in one character or two, and bytes that are no UTF-8.
func TestAWholeWordIsFoundWhereTheExpressionFindsIt(t *testing.T) {
	assert.Nil(t, wholeWord("lakeside", "side"))
	assert.Equal(t, []int{4, 9}, wholeWord("lake side", "side"))
	assert.Equal(t, []int{0, 3}, wholeWord("al calder", "al"))
	assert.Equal(t, []int{0, 3}, wholeWord("(\xff)", "\uFFFD"), "U+FFFD matches a byte that is no UTF-8")
	parts := []string{"al", "side", "k", "K", "\u212A", "s", "S", "\u017F", "ß", "\u00E9", "e\u0301", "É", "7", "東",
		" ", "  ", "\n", "\r\n", "\t", "\u00A0", "\u2009", "-", ".", "(", "\\", "\xff", "\uFFFD"}
	rng := rand.New(rand.NewPCG(1, 2))
	some := func(least, most int) string {
		var b strings.Builder
		for range least + rng.IntN(most-least+1) {
			b.WriteString(parts[rng.IntN(len(parts))])
		}
		return b.String()
	}
	asTheGate := func(s string) string { return strings.ToLower(foldText(s)) }
	var held, found, apart int
	for i := range 4000 {
		word := strings.ToValidUTF8(some(1, 4), "\uFFFD")
		text := some(0, 8)
		if i%2 == 0 {
			// The word is there, whole or run into a neighbour.
			text = some(0, 3) + word + some(0, 3)
		}
		for _, c := range [][2]string{{text, word}, {asTheGate(text), asTheGate(word)}} {
			want := regexp.MustCompile(`(?:^|[^\p{L}\p{N}])` + regexp.QuoteMeta(c[1]) + `(?:$|[^\p{L}\p{N}])`).FindStringIndex(c[0])
			require.Equal(t, want, wholeWord(c[0], c[1]), "%q in %q", c[1], c[0])
			switch in := strings.Contains(c[0], c[1]); {
			case want != nil:
				found++
			case in:
				held++
			default:
				apart++
			}
		}
	}
	t.Logf("of 8000 pairs: %d found whole, %d held inside a longer word, %d absent", found, held, apart)
	assert.Greater(t, found, 1500)
	assert.Greater(t, held, 500)
	assert.Greater(t, apart, 1500)
}
