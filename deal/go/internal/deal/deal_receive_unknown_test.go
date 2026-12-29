package deal

import (
	"crypto/ed25519"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	emit "github.com/action-state-group/capsule-evidence/go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
)

// offerWith is the offer at path with its record changed, sealed again.
func offerWith(t *testing.T, path string, change func(record, terms map[string]any)) string {
	t.Helper()
	var pair struct {
		AgentInput json.RawMessage `json:"agent_input"`
	}
	require.NoError(t, json.Unmarshal(mustRead(t, path), &pair))
	var record map[string]any
	require.NoError(t, json.Unmarshal(pair.AgentInput, &record))
	change(record, record["body"].(map[string]any)["terms"].(map[string]any))
	payload, err := json.Marshal(record)
	require.NoError(t, err)
	_, key, err := ed25519.GenerateKey(nil)
	require.NoError(t, err)
	identity, err := emit.NewEd25519SigningIdentity(key)
	require.NoError(t, err)
	block := record["x-deal-v1"].(map[string]any)
	sealed, err := emit.Seal(emit.SealInput{
		Capsule: emit.Input{ActionID: block["deal_id"].(string) + xdealv1.SentSuffix, ActionType: emit.ActionTypeFYI,
			Operator: "another", Developer: "test", Timestamp: cli.Clock()},
		Payload: json.RawMessage(payload), Identity: identity,
	})
	require.NoError(t, err)
	out, err := xdealv1.Pair(sealed.Payload, sealed.Envelope, payload)
	require.NoError(t, err)
	return writeJSON(t, string(out))
}

// A file whose only fault is members this version does not know is refused as
// one from a newer version; any other fault keeps its own words.
func TestReceiveSaysAFileOfANewerVersion(t *testing.T) {
	v1Fixture(t)
	dealRun(t, "set-version", "x-deal-v1", "--migrate")
	in := strings.Replace(v1OfferInput, `"to": null`, `"to": "`+strings.Repeat("ab", 32)+`"`, 1)
	offer := filepath.Join(t.TempDir(), "offer.json")
	dealRun(t, "offer", "--input", writeJSON(t, in), "--out", offer)

	const newer = "This version can't read this file: it holds something this version doesn't know%s. It was probably made with a newer version. Update capsulectl and its plugins, then receive it again. Nothing was recorded."
	long := strings.Repeat("x", 500)
	for _, c := range []struct {
		name   string
		change func(record, terms map[string]any)
		names  string
	}{
		{"one", func(_, terms map[string]any) { terms["refunds"] = map[string]any{} }, " (refunds)"},
		{"two", func(record, terms map[string]any) { terms["refunds"], record["body"].(map[string]any)["later"] = 1, 2 }, " (later, refunds)"},
		// The pair is read without it, not as the conversation it looks like.
		{"a name that differs in case", func(record, _ map[string]any) { record["body"].(map[string]any)["Conversation"] = "other" }, " (Conversation)"},
		{"a long name", func(_, terms map[string]any) { terms[long] = 1 }, " (" + strings.Repeat("x", 40) + "…)"},
		{"line break and terminal codes", func(_, terms map[string]any) { terms["a\x1b[31m\n\u202eb"], terms["refunds"] = 1, 2 }, ""},
		{"many", func(_, terms map[string]any) {
			for _, n := range []string{"a", "b", "c", "d", "e", "f", "g"} {
				terms["m_"+n] = 1
			}
		}, " (m_a, m_b, m_c, m_d, m_e, and 2 more)"},
	} {
		got := v1Err(t, "receive", offerWith(t, offer, c.change))
		assert.Contains(t, got, strings.Replace(newer, "%s", c.names, 1), c.name)
		assert.NotContains(t, got, "\x1b", c.name)
	}

	got := v1Err(t, "receive", offerWith(t, offer, func(_, terms map[string]any) { terms["refunds"], terms["price_minor"] = 1, "much" }))
	assert.Contains(t, got, "the sent record does not verify: [schema]")
	assert.NotContains(t, got, "newer version")

	// A known member where it does not go is a fault of this version's, not a
	// newer one's.
	got = v1Err(t, "receive", offerWith(t, offer, func(_, terms map[string]any) { terms["deal_id"] = "x" }))
	assert.NotContains(t, got, "newer version")

	// A forged file with an unknown member is not one of a newer version: its
	// signature, or what its signature commits, does not verify.
	unknown := offerWith(t, offer, func(_, terms map[string]any) { terms["refunds"] = 1 })
	for name, forge := range map[string]func(pair map[string]any){
		"changed after signing": func(pair map[string]any) {
			pair["agent_input"].(map[string]any)["body"].(map[string]any)["terms"].(map[string]any)["extra"] = 1
		},
		"a signature of another record": func(pair map[string]any) {
			var other map[string]any
			require.NoError(t, json.Unmarshal(mustRead(t, offer), &other))
			pair["record"].(map[string]any)["signature"] = other["record"].(map[string]any)["signature"]
		},
	} {
		var pair map[string]any
		require.NoError(t, json.Unmarshal(mustRead(t, unknown), &pair))
		forge(pair)
		raw, err := json.Marshal(pair)
		require.NoError(t, err)
		got := v1Err(t, "receive", writeJSON(t, string(raw)))
		assert.Contains(t, got, "does not verify", name)
		assert.NotContains(t, got, "newer version", name)
	}
}

// An unknown member beside a fault of the pair keeps the words of a file that
// does not verify.
func TestReceiveDoesNotSayNewerOfAPairWithAnotherFault(t *testing.T) {
	v1Fixture(t)
	dealRun(t, "set-version", "x-deal-v1", "--migrate")
	in := strings.Replace(v1OfferInput, `"to": null`, `"to": "`+strings.Repeat("ab", 32)+`"`, 1)
	offer := filepath.Join(t.TempDir(), "offer.json")
	dealRun(t, "offer", "--input", writeJSON(t, in), "--out", offer)
	// offerWith seals the record without the terms leg this offer must carry.
	got := v1Err(t, "receive", offerWith(t, offer, func(record, terms map[string]any) {
		terms["refunds"] = 1
		rows := record["body"].(map[string]any)["terms_rows"].(map[string]any)["rows"].([]any)
		rows[0].(map[string]any)["recomputed"] = true
	}))
	assert.Contains(t, got, "the sent record does not verify")
	assert.NotContains(t, got, "newer version")
}
