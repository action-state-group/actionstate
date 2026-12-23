package report

import (
	"bytes"
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A page sealed before the viewer said US dollars as "$200.00" keeps its own
// words and still verifies: the seal is over the page's bytes (#1783).
func TestAPageSealedWithTheOldDollarWordsStillVerifies(t *testing.T) {
	ctx := context.Background()
	bundle, err := os.ReadFile("testdata/book-form-bundle.json")
	require.NoError(t, err)
	page, err := Build(bundle, View{Card: "obligation", Presentation: &Presentation{Title: "Week 38"}})
	require.NoError(t, err)
	old := bytes.Replace(page.HTML, []byte("</body>"), []byte("<p>Paid 200.00 USD</p></body>"), 1)
	require.NotEqual(t, page.HTML, old)
	book := newBook(t)
	_, err = SealPage(ctx, book, old)
	require.NoError(t, err)
	check, err := CheckPage(ctx, book, old)
	require.NoError(t, err)
	assert.Equal(t, "match", string(check.Outcome))
}
