// SPDX-License-Identifier: Apache-2.0

// The checks that hold this repository's schemas/ and testdata/disclosure-pack copies to the store
// (capsule-evidence/go/store); they were the root package's parity_test.go (evidencebook#1294).
package parity_test

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	. "github.com/action-state-group/capsule-evidence/go/store"
	store "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func readJSON[T any](t *testing.T, path string) T {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out T
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

type headerSchema struct {
	Defs struct {
		EpistemicType  struct{ Enum []string } `json:"epistemicType"`
		LinkType       struct{ Enum []string } `json:"linkType"`
		RetentionState struct{ Enum []string } `json:"retentionState"`
	} `json:"$defs"`
}

func sorted(values []string) []string {
	out := slices.Clone(values)
	slices.Sort(out)
	return out
}

// TestEpistemicTypeThreeWayParity: one value set, three places. The vendored
// JSON is a byte-for-byte copy of the file the other implementations' parity
// tests read (the Rust evidencebook crate vendors the same file); the Go
// constants and the published header schema must both equal it. The vendored copy is upper-case and the wire form lower-case, so the
// set is compared case-folded; the wire casing itself is pinned by the
// schema enum and the Go constants, which must match exactly.
func TestEpistemicTypeThreeWayParity(t *testing.T) {
	vendored := readJSON[struct{ Values []string }](t, "../../../schemas/vendor/epistemic-types.json").Values
	var folded []string
	for _, v := range vendored {
		folded = append(folded, strings.ToLower(v))
	}
	var implementation []string
	for _, v := range EpistemicTypes() {
		implementation = append(implementation, string(v))
	}
	schema := readJSON[headerSchema](t, "../../../schemas/record-header.schema.json")
	if !slices.Equal(sorted(folded), sorted(implementation)) {
		t.Fatalf("Go EpistemicTypes %v drifted from vendored set %v", implementation, folded)
	}
	if !slices.Equal(sorted(schema.Defs.EpistemicType.Enum), sorted(implementation)) {
		t.Fatalf("header schema enum %v drifted from Go EpistemicTypes %v", schema.Defs.EpistemicType.Enum, implementation)
	}
	for _, v := range implementation {
		if !EpistemicType(v).Valid() {
			t.Fatalf("%s is listed but not Valid", v)
		}
	}
	if EpistemicType("verified_fact").Valid() {
		t.Fatal("an unregistered epistemic type validated")
	}
}

func TestLinkAndRetentionVocabularyParity(t *testing.T) {
	schema := readJSON[headerSchema](t, "../../../schemas/record-header.schema.json")
	for _, v := range []LinkType{Amends, Disputes, Resolves} {
		if !slices.Contains(LinkTypes(), v) {
			t.Fatalf("LinkTypes() lacks %s", v)
		}
	}
	var links []string
	for _, v := range LinkTypes() {
		links = append(links, string(v))
	}
	if !slices.Equal(sorted(schema.Defs.LinkType.Enum), sorted(links)) {
		t.Fatalf("schema link types %v != Go %v", schema.Defs.LinkType.Enum, links)
	}
	for _, v := range schema.Defs.RetentionState.Enum {
		if !RetentionState(v).Valid() {
			t.Fatalf("schema retention state %s is not Valid in Go", v)
		}
	}
	if len(schema.Defs.RetentionState.Enum) != 5 || RetentionState("ARCHIVED").Valid() {
		t.Fatal("retention states are not exactly the five registered values")
	}
}

// A book that answers no standard_history derivation, as a node loop's
// join.sh makes, lists none although its setting defaults to on (disclosure
// pack profile section 7, evidencebook#1558). One that says it answers lists
// standard_history/5.
func TestAJoinedBooksPolicyListsNoStandardHistory(t *testing.T) {
	raw, err := os.ReadFile("../../../testdata/disclosure-pack/shapes.json")
	require.NoError(t, err)
	var shapes []struct {
		Name   string          `json:"name"`
		Policy json.RawMessage `json:"policy"`
		Reads  struct {
			Identified []string `json:"identified"`
		} `json:"reads"`
	}
	require.NoError(t, json.Unmarshal(raw, &shapes))
	const joined = "loop join.sh default SharePolicy"
	for _, s := range shapes {
		if s.Name != joined {
			continue
		}
		silent, err := ReadEarlierPolicy(s.Policy, store.EarlierDefinitions{})
		require.NoError(t, err)
		require.NotNil(t, silent.Identified)
		assert.Empty(t, *silent.Identified)
		assert.Equal(t, s.Reads.Identified, *silent.Identified, "the shared vector")

		answering, err := ReadEarlierPolicy(s.Policy, store.EarlierDefinitions{StandardHistory: true})
		require.NoError(t, err)
		require.NotNil(t, answering.Identified)
		assert.Equal(t, []string{"standard_history/5"}, *answering.Identified)
		return
	}
	t.Fatalf("no shape %q", joined)
}

// The two shapes that share Service History are read for the definitions the
// book's key serves: a key minted for inference-service-history/1 serves
// service_history/3 and /4, one minted for /3 serves /5 and /6, never both
// (ISH section 6.1 item 10). The shapes carry that input beside `policy` and
// `reads`, and the earlier member is the same, so its digest is too
// (evidencebook#1907).
func TestServiceHistoryShapesAreReadPerServedRevision(t *testing.T) {
	raw, err := os.ReadFile("../../../testdata/disclosure-pack/shapes.json")
	require.NoError(t, err)
	var shapes []struct {
		Name         string          `json:"name"`
		Policy       json.RawMessage `json:"policy"`
		PolicyDigest string          `json:"policy_digest"`
		Served       []string        `json:"service_history_served"`
		Reads        struct {
			Identified []string `json:"identified"`
		} `json:"reads"`
	}
	require.NoError(t, json.Unmarshal(raw, &shapes))
	const settlement = "4bb371d34b195831017aff7da15cec952f0dbdb053da323b762fe44a839103db"
	const corroboration = "c545ac977a0bb17f297a5fb4857909d3d81aa63ea7127ab149caa00e470feeb8"
	byName := map[string][]string{}
	var digests []string
	for _, s := range shapes {
		if !strings.HasPrefix(s.Name, "mesh plugin sharing Service History") {
			assert.Empty(t, s.Served, s.Name)
			continue
		}
		require.Len(t, s.Served, 2, s.Name)
		byName[s.Name] = s.Served
		digests = append(digests, s.PolicyDigest)
		read, err := ReadEarlierPolicy(s.Policy, store.EarlierDefinitions{
			StandardHistory: true, ExchangeCorroboration: corroboration, ServiceHistory: s.Served})
		require.NoError(t, err, s.Name)
		require.NotNil(t, read.Identified, s.Name)
		assert.Equal(t, s.Reads.Identified, *read.Identified, s.Name)
		assert.NotContains(t, *read.Identified, settlement, s.Name)
	}
	const oneKey, threeKey = "mesh plugin sharing Service History", "mesh plugin sharing Service History, /3 key"
	require.Len(t, byName, 2, "the /1 key's shape and the /3 key's shape")
	require.Contains(t, byName, oneKey)
	require.Contains(t, byName, threeKey)
	// Each shape names its own revision's definitions, in order, by the files check-cases.json resolves them to.
	rawCases, err := os.ReadFile("../../../testdata/disclosure-pack/check-cases.json")
	require.NoError(t, err)
	var cases struct {
		Known []struct {
			Digest     string `json:"digest"`
			Definition string `json:"definition"`
		} `json:"known_definitions"`
	}
	require.NoError(t, json.Unmarshal(rawCases, &cases))
	fileOf := map[string]string{}
	for _, k := range cases.Known {
		fileOf[k.Digest] = k.Definition[strings.LastIndex(k.Definition, "/")+1:]
	}
	files := func(digests []string) []string {
		var out []string
		for _, d := range digests {
			out = append(out, fileOf[d])
		}
		return out
	}
	assert.Equal(t, []string{"service-history-3.json", "service-history-4.json"}, files(byName[oneKey]))
	assert.Equal(t, []string{"service-history-5.json", "service-history-6.json"}, files(byName[threeKey]))
	assert.Equal(t, digests[0], digests[1], "the same earlier member")
	one, three := byName[oneKey], byName[threeKey]
	require.NotEmpty(t, three)
	for _, d := range three {
		assert.NotContains(t, one, d, "a key serves one revision")
	}
}
