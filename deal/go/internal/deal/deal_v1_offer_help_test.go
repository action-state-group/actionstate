package deal

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The help of `deal offer` carries an example input a person can run as it is
// (evidencebook#1119): the test seals the example from the help text itself,
// so the help cannot drift from what the command accepts.
func TestDealOfferHelpExampleSealsAnOffer(t *testing.T) {
	help, err := invoke(t, "", "--profile", "deal", "deal", "offer", "--help")
	require.NoError(t, err)
	start := strings.Index(help, "{\n  \"role\"")
	require.GreaterOrEqual(t, start, 0, "the help holds an example input")
	end := strings.Index(help[start:], "\n}")
	require.GreaterOrEqual(t, end, 0)
	example := help[start : start+end+2]

	v1Fixture(t)
	dealRun(t, "set-version", "x-deal-v1", "--migrate")
	out := t.TempDir() + "/offer.sent.json"
	res := dealRun(t, "offer", "--input", writeJSON(t, example), "--out", out)
	assert.NotEmpty(t, res["deal_id"])
	assert.NotEmpty(t, res["offer"])
	// The example's payment row is marked recomputed, as the help says: the
	// file to send then carries the terms leg.
	sent, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Contains(t, string(sent), `"leg":"terms"`)
}

// A field the command does not accept is refused with a pointer to --help, and
// the help names every member the input takes.
func TestDealOfferRefusalPointsAtTheHelpThatNamesTheMembers(t *testing.T) {
	v1Fixture(t)
	refused := strings.Replace(v1OfferInput, `"role": "buyer",`, `"role": "buyer", "price": 60,`, 1)
	msg := v1Err(t, "offer", "--input", writeJSON(t, refused))
	assert.Contains(t, msg, `"price"`)
	assert.Contains(t, msg, "--help")

	help, err := invoke(t, "", "--profile", "deal", "deal", "offer", "--help")
	require.NoError(t, err)
	// Every member the input takes is named in the help; counter_to is set by
	// --counter-to instead, which the help says.
	typ := reflect.TypeFor[xdealv1.ProposeBody]()
	for i := range typ.NumField() {
		name, _, _ := strings.Cut(typ.Field(i).Tag.Get("json"), ",")
		if name == "stated_at" { // the store sets it from the clock (deal/open.go)
			continue
		}
		// Read by this release, written by none of its tools (#3410, #3416): refused below.
		if name == "conversation" || name == "messages" || name == "replaces" || name == "sharing" {
			continue
		}
		// The referee members and committed files (#668, #3420), likewise.
		if name == "backup_adjudicator" || name == "adjudicator_statement" || name == "backup_adjudicator_statement" || name == "files" {
			continue
		}
		if name == "counter_to" {
			assert.Contains(t, help, "--counter-to")
			continue
		}
		assert.Contains(t, help, name, "the help names every member of the offer input")
	}
	dealRun(t, "set-version", "x-deal-v1", "--migrate")
	digest := strings.Repeat("a", 64)
	for _, member := range []string{
		`"conversation": "` + digest + `"`,
		`"messages": {"sent": "` + digest + `", "seen": null}`,
		`"replaces": {"type": "record", "digest_alg": null, "digest": "` + digest + `"}`,
		`"sharing": [{"row": "s1", "who": {"role": "buyer"}, "what": ["handover"], "until": {"at": "2027-01-01T00:00:00Z"}}]`,
	} {
		with := strings.Replace(v1OfferInput, `"role": "buyer",`, `"role": "buyer", `+member+`,`, 1)
		assert.Contains(t, v1Err(t, "offer", "--input", writeJSON(t, with)), "conversation", member)
	}
	for _, member := range []string{"price_minor", "deposit_minor", "handover", "conditions", "quantity"} {
		assert.Contains(t, help, member, "the help names every member of terms")
	}
}

// `deal verify --capsule` names a sent message as one, not as an offer
// (#3410). The pair is the shared vectors'.
func TestDealVerifyNamesASentMessage(t *testing.T) {
	raw, err := os.ReadFile("../../../../testdata/deal-v1/sent-message/vectors.json")
	require.NoError(t, err)
	var v struct {
		Cases []struct {
			Name string          `json:"name"`
			Pair json.RawMessage `json:"pair"`
		} `json:"cases"`
	}
	require.NoError(t, json.Unmarshal(raw, &v))
	var pair []byte
	for _, c := range v.Cases {
		if c.Name == "a sent message before any deal" {
			pair = c.Pair
		}
	}
	require.NotNil(t, pair)
	v1Fixture(t)
	out, err := invoke(t, "", "--profile", "deal", "verify", "--capsule", writeJSON(t, string(pair)))
	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &got))
	assert.Equal(t, "message", got["sent"])
	assert.NotEmpty(t, got["conversation"])
	assert.NotContains(t, got, "deal_id")
}
