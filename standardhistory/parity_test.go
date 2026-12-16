// SPDX-License-Identifier: Apache-2.0

package standardhistory_test

// TEMPORARY (evidencebook#1623, dropped in the Standard History step 2 part 3): this package is a copy of
// agent-action-capsule's go/standardhistory. Every vector, standard-history-v0 and reader, is decoded
// by each package into its own types and run through both; the check results, the errors and the
// rebuilt card bytes must be equal. The root module pins AAC's go module at go.mod's version; CI's
// company-specs job runs this again against AAC's main with a go.work.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	aac "github.com/action-state-group/agent-action-capsule/go/standardhistory"
	"github.com/action-state-group/evidencebook/standardhistory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type parityIn struct {
	Card       json.RawMessage `json:"card"`
	CardText   *string         `json:"card_text"`
	Policy     json.RawMessage `json:"policy"`
	AsOf       json.RawMessage `json:"as_of"`
	Deals      json.RawMessage `json:"deals"`
	Derivation *string         `json:"derivation"`
}

type parityFile struct {
	Derivation string `json:"derivation"`
	Cases      []struct {
		ID     string   `json:"id"`
		Inputs parityIn `json:"inputs"`
	} `json:"cases"`
}

func decode(raw json.RawMessage, dst any) error {
	if len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, dst)
}

// both runs one case through the two packages and compares everything observable.
func both(t *testing.T, derivation string, in parityIn) {
	t.Helper()
	var (
		p1 *standardhistory.Policy
		a1 *standardhistory.AsOf
		d1 []standardhistory.Deal
		p2 *aac.Policy
		a2 *aac.AsOf
		d2 []aac.Deal
	)
	e1 := firstErr(decode(in.Policy, &p1), decode(in.AsOf, &a1), decode(in.Deals, &d1))
	e2 := firstErr(decode(in.Policy, &p2), decode(in.AsOf, &a2), decode(in.Deals, &d2))
	require.Equal(t, e1 != nil, e2 != nil, "decoding: ours %v, AAC %v", e1, e2)
	if e1 != nil {
		assert.Equal(t, e2.Error(), e1.Error())
		return
	}
	card := []byte(in.Card)
	if in.CardText != nil {
		card = []byte(*in.CardText)
	}
	got1, err1 := standardhistory.CheckAs(derivation, card, p1, a1, d1)
	got2, err2 := aac.CheckAs(derivation, card, p2, a2, d2)
	require.Equal(t, err1 != nil, err2 != nil, "CheckAs error: ours %v, AAC %v", err1, err2)
	if err1 != nil {
		assert.Equal(t, err2.Error(), err1.Error())
		return
	}
	assert.Equal(t, got2, got1)
	assert.Equal(t, aac.IsStandard(got2), standardhistory.IsStandard(got1))
	if !standardhistory.IsStandard(got1) || p1 == nil || a1 == nil || d1 == nil {
		return
	}
	var c map[string]any
	if json.Unmarshal(card, &c) != nil {
		return
	}
	hk, ok1 := c["holder_kind"].(string)
	cc, ok2 := c["controller_class"].(string)
	if !ok1 || !ok2 {
		return
	}
	b1, e1 := standardhistory.DeriveAs(derivation, hk, cc, *a1, *p1, d1)
	b2, e2 := aac.DeriveAs(derivation, hk, cc, *a2, *p2, d2)
	require.Equal(t, e1 != nil, e2 != nil, "DeriveAs error: ours %v, AAC %v", e1, e2)
	if e1 != nil {
		assert.Equal(t, e2.Error(), e1.Error())
		return
	}
	assert.Equal(t, string(b2), string(b1))
}

func firstErr(errs ...error) error {
	for _, e := range errs {
		if e != nil {
			return e
		}
	}
	return nil
}

// aacReads6 reports whether the agent-action-capsule module in use reads
// standard_history/6: one before its /6 reader refuses the token.
func aacReads6() bool {
	_, err := aac.CheckAs(standardhistory.Derivation6, []byte("{}"), nil, nil, nil)
	return err == nil
}

func TestParityWithAAC(t *testing.T) {
	assert.Equal(t, aac.Properties, standardhistory.Properties)
	assert.Equal(t, aac.Derivation, standardhistory.Derivation)
	for _, f := range []string{
		"standard-history-v0/vectors.json", "standard-history-v0/vectors-2.json",
		"standard-history-v0/vectors-3.json", "standard-history-v0/vectors-4.json",
		"standard-history-v0/vectors-5.json", "standard-history-v0/vectors-6.json",
		"standard-history-reader/vectors.json",
	} {
		data, err := os.ReadFile(filepath.Join("..", "testdata", f))
		require.NoError(t, err)
		var pf parityFile
		require.NoError(t, json.Unmarshal(data, &pf))
		require.NotEmpty(t, pf.Cases, f)
		for _, tc := range pf.Cases {
			t.Run(f+"/"+tc.ID, func(t *testing.T) {
				// An explicit empty token is an input the reader vectors test, so only an absent one defaults.
				d := pf.Derivation
				if tc.Inputs.Derivation != nil {
					d = *tc.Inputs.Derivation
				} else if d == "" {
					d = standardhistory.Derivation
				}
				if d == standardhistory.Derivation6 && !aacReads6() {
					// go.mod pins an agent-action-capsule release from before
					// its /6 reader (agent-action-capsule#992). CI's
					// company-specs job compares /6 against its main and sets
					// EB_REQUIRE_AAC_SH6, so a /6 regression there fails.
					if os.Getenv("EB_REQUIRE_AAC_SH6") != "" {
						t.Fatal("EB_REQUIRE_AAC_SH6 is set, and agent-action-capsule does not read standard_history/6")
					}
					t.Skip("the pinned agent-action-capsule does not read standard_history/6")
				}
				both(t, d, tc.Inputs)
			})
		}
	}
}
