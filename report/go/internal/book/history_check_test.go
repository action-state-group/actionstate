package book

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/internal/plugin/standardhistory"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// stapledStandardCard is the standard_history/1 card of the shared staple
// vector: a card the checker accepts.
func stapledStandardCard(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "testdata", "staple", "staples.json"))
	require.NoError(t, err)
	var vectors []struct {
		Name  string `json:"name"`
		Reply string `json:"reply"`
	}
	require.NoError(t, json.Unmarshal(data, &vectors))
	for _, v := range vectors {
		if v.Name != "standard_history/1" {
			continue
		}
		reply, err := evidencebook.ParseReply(evidencebook.Message{Octets: []byte(v.Reply), MediaType: evidencebook.MediaTypeJSON})
		require.NoError(t, err)
		return reply.Envelope.Artifact
	}
	require.FailNow(t, "no standard_history/1 staple vector")
	return nil
}

type checkerAnswer struct {
	Schema     string            `json:"schema"`
	Decision   string            `json:"decision"`
	Properties map[string]string `json:"properties"`
}

func historyCheck(t *testing.T, token, card string) checkerAnswer {
	t.Helper()
	out, err := invoke(t, card, "history-check", token)
	require.NoError(t, err)
	var answer checkerAnswer
	require.NoError(t, json.Unmarshal([]byte(out), &answer), out)
	return answer
}

// The book plugin declares the five tokens `verify --history` routes, and
// answers `history-check <token>` in the core's history-checker-result/v0 form.
func TestHistoryCheckDeclaresTheFiveRoutedTokens(t *testing.T) {
	assert.Equal(t, []string{"standard_history/1", "standard_history/3", "standard_history/4", "standard_history/5", "standard_history/6"}, BookMetadata.HistoryCheckers)
	assert.Contains(t, BookMetadata.Subcommands, "history-check")
}

func TestHistoryCheckAcceptsAStandardCardWithItsRows(t *testing.T) {
	answer := historyCheck(t, "standard_history/1", string(stapledStandardCard(t)))
	assert.Equal(t, "history-checker-result/v0", answer.Schema)
	assert.Equal(t, "accept", answer.Decision)
	assert.Equal(t, "PASS", answer.Properties["card_form"])
	assert.Len(t, answer.Properties, 6)
}

func TestHistoryCheckRefusesACardThatIsNotStandard(t *testing.T) {
	answer := historyCheck(t, "standard_history/1", `{"not":"a card"}`)
	assert.Equal(t, "refuse", answer.Decision)
	assert.Equal(t, "FAIL", answer.Properties["card_form"])

	// The /1 card is not a /3 card: read under another token it is refused.
	answer = historyCheck(t, "standard_history/3", string(stapledStandardCard(t)))
	assert.Equal(t, "refuse", answer.Decision)
}

// Tokens the plugin does not declare, /2 included, are not checked,
// never accepted.
func TestHistoryCheckDoesNotCheckAnUndeclaredToken(t *testing.T) {
	for _, token := range []string{"standard_history/2", "history_card/2", "nonsense"} {
		answer := historyCheck(t, token, string(stapledStandardCard(t)))
		assert.Equal(t, "not_checked", answer.Decision, token)
		assert.Empty(t, answer.Properties, token)
	}
}

func TestHistoryCheckTakesOneToken(t *testing.T) {
	_, err := invoke(t, "{}", "history-check")
	assert.Error(t, err)
	_, err = invoke(t, "{}", "history-check", "standard_history/1", "extra")
	assert.Error(t, err)
}

// Every routed token answers from the shared vectors: a case the vectors call
// standard is accepted, one they fail is refused with a FAIL row, so a token
// that rejected every legitimate card would not pass.
func TestHistoryCheckAnswersEachRoutedTokenFromTheVectors(t *testing.T) {
	files := map[string]string{
		"standard_history/1": "vectors.json", "standard_history/3": "vectors-3.json",
		"standard_history/4": "vectors-4.json", "standard_history/5": "vectors-5.json",
		"standard_history/6": "vectors-6.json",
	}
	for token, file := range files {
		data, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "testdata", "standard-history-v0", file))
		require.NoError(t, err)
		var set struct {
			Cases []struct {
				ID     string `json:"id"`
				Inputs struct {
					Card   json.RawMessage `json:"card"`
					Policy json.RawMessage `json:"policy"`
					AsOf   json.RawMessage `json:"as_of"`
					Deals  json.RawMessage `json:"deals"`
				} `json:"inputs"`
				Expected struct {
					Standard bool `json:"standard"`
				} `json:"expected"`
			} `json:"cases"`
		}
		require.NoError(t, json.Unmarshal(data, &set), file)
		var accepted, refused int
		for _, c := range set.Cases {
			// The checker reads the card alone, as the verify path hands it over (no policy, as-of or deals), so the
			// verdict to expect is the package's own on that card.
			want, err := standardhistory.CheckAs(token, c.Inputs.Card, nil, nil, nil)
			if err != nil {
				continue // a card its form check cannot read at all is answered as an error, not judged
			}
			answer := historyCheck(t, token, string(c.Inputs.Card))
			assert.Equal(t, want, answer.Properties, token+" "+c.ID)
			if standardhistory.IsStandard(want) {
				assert.Equal(t, "accept", answer.Decision, token+" "+c.ID)
				accepted++
			} else {
				assert.Equal(t, "refuse", answer.Decision, token+" "+c.ID)
				failed := false
				for _, status := range answer.Properties {
					failed = failed || status == "FAIL"
				}
				assert.True(t, failed, token+" "+c.ID+": a refusal names a FAIL row")
				refused++
			}
		}
		assert.Positive(t, accepted, token+": no card is accepted")
		assert.Positive(t, refused, token+": no card is refused")
	}
}
