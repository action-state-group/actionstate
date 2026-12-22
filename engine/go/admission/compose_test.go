package admission

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/engine/go/canon"
)

// The shared composition vectors (vectors/engine/admission/v0/compose.json,
// evidencebook#1727 part B): each case's verdict, source, tier and the pack
// the tier belongs to are written by hand; block_sha256 is written by
// -update (conformance_test.go) and checked by the Rust port byte for byte.

type composeSet struct {
	Source   string           `json:"source"`
	Cases    []composeCase    `json:"cases"`
	Refusals []composeRefusal `json:"refusals"`
}

type composeCase struct {
	Case     string          `json:"case"`
	Packs    []string        `json:"packs"`
	Input    json.RawMessage `json:"input"`
	Expected struct {
		Verdict     string  `json:"verdict"`
		Source      string  `json:"source"`
		Tier        *string `json:"tier"`
		TierPack    string  `json:"tier_pack"`
		Asks        int     `json:"asks"`
		BlockSHA256 string  `json:"block_sha256,omitempty"`
	} `json:"expected"`
}

type composeRefusal struct {
	Case  string   `json:"case"`
	Packs []string `json:"packs"`
	Error string   `json:"error"`
}

func must(t *testing.T, err error, what ...string) {
	t.Helper()
	if err != nil {
		t.Fatal(what, err)
	}
}

func eq[T comparable](t *testing.T, want, got T, what string) {
	t.Helper()
	if want != got {
		t.Errorf("%s: want %v, got %v", what, want, got)
	}
}

func loadPacks(t *testing.T, paths []string) []*Pack {
	t.Helper()
	var packs []*Pack
	for _, p := range paths {
		src, err := os.ReadFile(filepath.Join(vectorDir, p))
		must(t, err)
		pk, err := Load(src)
		must(t, err, p)
		packs = append(packs, pk)
	}
	return packs
}

func TestComposeVectors(t *testing.T) {
	path := filepath.Join(vectorDir, "compose.json")
	raw, err := os.ReadFile(path)
	must(t, err)
	var set composeSet
	must(t, json.Unmarshal(raw, &set))
	for i := range set.Cases {
		c := &set.Cases[i]
		t.Run(c.Case, func(t *testing.T) {
			d, err := Compose(loadPacks(t, c.Packs), decodeInput(t, c.Input))
			must(t, err)
			eq(t, c.Expected.Verdict, d.Verdict, "verdict")
			eq(t, c.Expected.Source, d.Source, "source")
			if c.Expected.Tier == nil {
				eq(t, "", d.Tier, "tier")
			} else {
				eq(t, *c.Expected.Tier, d.Tier, "tier")
			}
			if d.Composed == nil {
				t.Fatal("not composed")
			}
			eq(t, c.Expected.TierPack, d.Composed.TierPack, "tier pack")
			eq(t, c.Expected.Asks, len(d.Asks), "asks")
			eq(t, len(d.Rows), len(d.Composed.RowPacks), "row packs")
			blk, err := canon.JCS(d.Block())
			must(t, err)
			sum := sha256.Sum256([]byte(blk))
			got := hex.EncodeToString(sum[:])
			if *update {
				c.Expected.BlockSHA256 = got
				return
			}
			eq(t, c.Expected.BlockSHA256, got, "block_sha256")
		})
	}
	for _, r := range set.Refusals {
		t.Run(r.Case, func(t *testing.T) {
			_, err := Compose(loadPacks(t, r.Packs), Inputs{})
			if err == nil || !strings.Contains(err.Error(), r.Error) {
				t.Fatalf("want an error containing %q, got %v", r.Error, err)
			}
		})
	}
	if *update {
		out, err := json.MarshalIndent(set, "", " ")
		must(t, err)
		must(t, os.WriteFile(path, append(out, '\n'), 0o644))
	}
}

func TestComposeOnePackIsEvaluate(t *testing.T) {
	packs := loadPacks(t, []string{"packs/ladder.json"})
	in := Inputs{}
	d, err := Compose(packs, in)
	must(t, err)
	if d.Composed != nil {
		t.Error("one pack is composed")
	}
	if !reflect.DeepEqual(Evaluate(packs[0], in), d) {
		t.Error("one pack is not Evaluate's decision")
	}
	_, err = Compose(nil, in)
	if err == nil {
		t.Error("no pack composed")
	}
}

// A composed decision cites the pair by one digest and each pack by its own,
// baseline first, and each row result names its pack.
func TestComposedDecisionNamesBothPacks(t *testing.T) {
	packs := loadPacks(t, []string{"packs/ladder.json", "packs/compose-node.json"})
	raw, err := os.ReadFile(filepath.Join(vectorDir, "compose.json"))
	must(t, err)
	var set composeSet
	must(t, json.Unmarshal(raw, &set))
	d, err := Compose(packs, decodeInput(t, set.Cases[0].Input))
	must(t, err)
	blk, err := canon.JCS(d.Block())
	must(t, err)
	eq(t, 2, strings.Count(blk, `"kind":"policy"`), "policy reads")
	if strings.Index(blk, packs[0].ID) > strings.Index(blk, packs[1].ID) {
		t.Error("baseline not first")
	}
	for _, want := range []string{`"composed_pack_digest":{"alg":"SHA-256","digest":"` + d.Composed.Digest + `"}`, `"pack":"` + packs[1].ID + `"`} {
		if !strings.Contains(blk, want) {
			t.Errorf("block lacks %s", want)
		}
	}
	// the digest names the pair in order: swapping the packs changes it.
	rev, err := Compose([]*Pack{packs[1], packs[0]}, decodeInput(t, set.Cases[0].Input))
	must(t, err)
	if d.Composed.Digest == rev.Composed.Digest {
		t.Error("the digest ignores the order")
	}
}

// The node's lift treats the node's own card rows as passed and leaves the
// baseline's card rows reading not_read.
func TestNodeLiftLeavesBaselineCardRows(t *testing.T) {
	packs := loadPacks(t, []string{"packs/ladder.json", "packs/compose-node.json"})
	raw, err := os.ReadFile(filepath.Join(vectorDir, "compose.json"))
	must(t, err)
	var set composeSet
	must(t, json.Unmarshal(raw, &set))
	var in json.RawMessage
	for _, c := range set.Cases {
		if strings.HasPrefix(c.Case, "the-nodes-lift") {
			in = c.Input
		}
	}
	d, err := Compose(packs, decodeInput(t, in))
	must(t, err)
	byPack := map[string]RowResult{}
	for i, r := range d.Rows {
		byPack[d.Composed.RowPacks[i]+"/"+r.Row] = r
	}
	eq(t, NotRead, byPack[packs[0].ID+"/card-verified"].Result, "baseline card row")
	eq(t, ASK, byPack[packs[0].ID+"/card-verified"].Effect, "baseline card effect")
	eq(t, "lift", byPack[packs[1].ID+"/node-settled"].Effect, "node lift")
}

// A composed decision is not sealed as an admit: it cites one pack's digest,
// and the tier may belong to the other.
func TestComposedDecisionIsNotAnAdmit(t *testing.T) {
	packs := loadPacks(t, []string{"packs/ladder.json", "packs/compose-node.json"})
	raw, err := os.ReadFile(filepath.Join(vectorDir, "compose.json"))
	must(t, err)
	var set composeSet
	must(t, json.Unmarshal(raw, &set))
	d, err := Compose(packs, decodeInput(t, set.Cases[0].Input))
	must(t, err)
	h := strings.Repeat("a", 64)
	if _, err := d.Admit(AdmitRefs{CardDigest: h, Nonce: h}); err != ErrComposed {
		t.Errorf("got %v, want ErrComposed", err)
	}
}

func TestComposable(t *testing.T) {
	ladder := loadPacks(t, []string{"packs/ladder.json"})[0]
	bad := loadPacks(t, []string{"packs/compose-node-bad.json"})[0]
	for name, packs := range map[string][]*Pack{"none": nil, "three": {ladder, ladder, ladder}, "no-pair": {ladder, bad}} {
		if Composable(packs) == nil {
			t.Errorf("%s: composable", name)
		}
	}
	if err := Composable([]*Pack{ladder, ladder}); err != nil {
		t.Errorf("a pack beside itself: %v", err)
	}
}
