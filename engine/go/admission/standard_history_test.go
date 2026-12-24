package admission

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/engine/go/canon"
)

// The shared standard_history/1 mapping vectors
// (vectors/engine/admission/v0/standard-history.json), which the Rust
// port reads too.
func TestStandardHistoryVectors(t *testing.T) {
	runStandardHistoryVectors(t, "standard-history.json", StandardHistoryCounts)
}

// The standard_history/3 vectors (standard-history-3.json), read the same way.
func TestStandardHistory3Vectors(t *testing.T) {
	runStandardHistoryVectors(t, "standard-history-3.json", StandardHistory3Counts)
}

// The standard_history/5 vectors (standard-history-5.json), read the same way.
func TestStandardHistory5Vectors(t *testing.T) {
	runStandardHistoryVectors(t, "standard-history-5.json", StandardHistory5Counts)
}

// The standard_history/6 vectors (standard-history-6.json), read the same way.
func TestStandardHistory6Vectors(t *testing.T) {
	runStandardHistoryVectors(t, "standard-history-6.json", StandardHistory6Counts)
}

// Each reader given another token's passing card reports the derivation as
// unknown (evidencebook#461 §4; AAC standard-history-v0 §14).
func TestStandardHistoryReadersRefuseTheOtherToken(t *testing.T) {
	for _, f := range []struct {
		file string
		read func([]byte) ([]BandCount, *Disputes, error)
	}{
		{"standard-history.json", StandardHistory3Counts}, {"standard-history.json", StandardHistory5Counts},
		{"standard-history-3.json", StandardHistoryCounts}, {"standard-history-3.json", StandardHistory5Counts},
		{"standard-history-5.json", StandardHistoryCounts}, {"standard-history-5.json", StandardHistory3Counts},
		{"standard-history-5.json", StandardHistory6Counts}, {"standard-history-6.json", StandardHistory5Counts},
		{"standard-history-6.json", StandardHistoryCounts}, {"standard-history-6.json", StandardHistory3Counts},
	} {
		raw, err := os.ReadFile(filepath.Join(vectorDir, f.file))
		if err != nil {
			t.Fatal(err)
		}
		var set struct {
			Cases []struct {
				Case     string    `json:"case"`
				Artifact string    `json:"artifact"`
				Expected *struct{} `json:"expected"`
			} `json:"cases"`
		}
		if err := json.Unmarshal(raw, &set); err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, c := range set.Cases {
			if c.Expected == nil {
				continue
			}
			n++
			if _, _, err := f.read([]byte(c.Artifact)); err == nil || !strings.Contains(err.Error(), "derivation is") {
				t.Errorf("%s %s: got %v, want a derivation refusal", f.file, c.Case, err)
			}
		}
		if n == 0 {
			t.Fatalf("%s: no passing cards", f.file)
		}
	}
}

func runStandardHistoryVectors(t *testing.T, file string, read func([]byte) ([]BandCount, *Disputes, error)) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(vectorDir, file))
	if err != nil {
		t.Fatal(err)
	}
	var set struct {
		Cases []struct {
			Case     string `json:"case"`
			Artifact string `json:"artifact"`
			Want     string `json:"want"`
			Expected *struct {
				Bands    []BandCount `json:"bands"`
				Disputes Disputes    `json:"disputes"`
			} `json:"expected"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &set); err != nil {
		t.Fatal(err)
	}
	if len(set.Cases) == 0 {
		t.Fatal("no vectors in " + file)
	}
	for _, c := range set.Cases {
		bands, disputes, err := read([]byte(c.Artifact))
		if c.Expected == nil {
			if err == nil || !strings.Contains(err.Error(), c.Want) {
				t.Errorf("%s: got error %v, want one containing %q", c.Case, err, c.Want)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", c.Case, err)
			continue
		}
		got, _ := json.Marshal(struct {
			B []BandCount
			D Disputes
		}{bands, *disputes})
		want, _ := json.Marshal(struct {
			B []BandCount
			D Disputes
		}{c.Expected.Bands, c.Expected.Disputes})
		if string(got) != string(want) {
			t.Errorf("%s: got %s, want %s", c.Case, got, want)
		}
	}
}

const (
	standardHistory7Vectors = "../../../testdata/standard-history-v0/vectors-7.json"
	standardHistory8Vectors = "../../../testdata/standard-history-v0/vectors-8.json"
	standardHistory9Vectors = "../../../testdata/standard-history-v0/vectors-9.json"
)

// sh7Cards returns each case of the AAC standard_history/7 vectors with its
// card as JCS bytes and whether the case passes every property.
func sh7Cards(t *testing.T) (ids []string, cards map[string][]byte, passes map[string]bool) {
	t.Helper()
	return shCards(t, standardHistory7Vectors)
}

// shCards returns each case of the vectors at path with its card as JCS bytes
// and whether the case passes every property.
func shCards(t *testing.T, path string) (ids []string, cards map[string][]byte, passes map[string]bool) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var set struct {
		Cases []struct {
			ID     string `json:"id"`
			Inputs struct {
				Card json.RawMessage `json:"card"`
			} `json:"inputs"`
			Expected struct {
				Fails []string `json:"fails"`
			} `json:"expected"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &set); err != nil {
		t.Fatal(err)
	}
	cards, passes = map[string][]byte{}, map[string]bool{}
	for _, c := range set.Cases {
		v, err := canon.FromJSON(c.Inputs.Card)
		if err != nil {
			t.Fatalf("%s: %v", c.ID, err)
		}
		jcs, err := canon.JCS(v)
		if err != nil {
			t.Fatalf("%s: %v", c.ID, err)
		}
		ids = append(ids, c.ID)
		cards[c.ID], passes[c.ID] = []byte(jcs), len(c.Expected.Fails) == 0
	}
	if len(ids) == 0 {
		t.Fatal("no cases in " + path)
	}
	return ids, cards, passes
}

// sh7Card is a /7 card with the given received by_outcome parts.
func sh7Card(parts map[string]int64, derivation string) []byte {
	of := int64(0)
	var ms []canon.Member
	for k, n := range parts {
		of += max(n, 0) // a negative part reaches the part's own check, not the card's of
		ms = append(ms, canon.M(k, canon.Int(n)))
	}
	by := canon.Obj(ms...)
	jcs, err := canon.JCS(canon.Obj(
		canon.M("derivation", canon.Str(derivation)),
		canon.M("bands", canon.Arr([]canon.Value{})),
		canon.M("disputes", canon.Obj(canon.M("received", canon.Obj(canon.M("of", canon.Int(of)), canon.M("by_outcome", by)))))))
	if err != nil {
		panic(err)
	}
	return []byte(jcs)
}

// The valid /7 vectors read: Decided is the four _final parts and Against is
// against_final, taken from each card's own received tally.
func TestStandardHistory7Vectors(t *testing.T) {
	readFinalVectors(t, standardHistory7Vectors, StandardHistory7Counts)
}

// The valid /8 vectors read as /7's: the seller tallies /8 adds change none of
// the counts the ladder reads.
func TestStandardHistory8Vectors(t *testing.T) {
	readFinalVectors(t, standardHistory8Vectors, StandardHistory8Counts)
}

func readFinalVectors(t *testing.T, path string, counts func([]byte) ([]BandCount, *Disputes, error)) {
	t.Helper()
	ids, cards, passes := shCards(t, path)
	read := 0
	for _, id := range ids {
		if !passes[id] {
			continue
		}
		read++
		var card struct {
			Bands []struct {
				Decade *int `json:"decade"`
			} `json:"bands"`
			Disputes struct {
				Received struct {
					Of        int64            `json:"of"`
					ByOutcome map[string]int64 `json:"by_outcome"`
				} `json:"received"`
			} `json:"disputes"`
		}
		if err := json.Unmarshal(cards[id], &card); err != nil {
			t.Fatal(err)
		}
		by := card.Disputes.Received.ByOutcome
		wantOf := by["for_final"] + by["against_final"] + by["split_final"] + by["no_finding_final"]
		bands, d, err := counts(cards[id])
		if err != nil {
			t.Errorf("%s: %v", id, err)
			continue
		}
		wantBands := 0
		for _, b := range card.Bands {
			if b.Decade != nil {
				wantBands++
			}
		}
		if len(bands) != wantBands || wantBands == 0 {
			t.Errorf("%s: read %d bands, want %d (nonzero)", id, len(bands), wantBands)
		}
		if d.Decided == nil || d.Decided.Against != by["against_final"] || d.Decided.Of != wantOf {
			t.Errorf("%s: decided %+v, want %d of %d", id, d.Decided, by["against_final"], wantOf)
		}
		if d.Open != by["open"] || d.Of != card.Disputes.Received.Of {
			t.Errorf("%s: open %d of %d, want %d of %d", id, d.Open, d.Of, by["open"], card.Disputes.Received.Of)
		}
		if p := by["for_provisional"] + by["against_provisional"] + by["split_provisional"] + by["no_finding_provisional"]; d.Provisional != p {
			t.Errorf("%s: provisional %d, want %d", id, d.Provisional, p)
		}
	}
	if read == 0 {
		t.Fatal("no passing cards in " + path)
	}
}

// A final loss counts against the holder and a provisional one does not, and
// the same by_outcome with only provisional rulings reads 0 of 0 (§16.3).
func TestStandardHistory7CountsOnlyFinalRulings(t *testing.T) {
	zero := map[string]int64{"open": 0, "withdrawn": 0}
	for _, o := range []string{"for", "against", "split", "no_finding"} {
		zero[o+"_provisional"], zero[o+"_final"] = 0, 0
	}
	with := func(over map[string]int64) []byte {
		m := map[string]int64{}
		for k, v := range zero {
			m[k] = v
		}
		for k, v := range over {
			m[k] = v
		}
		return sh7Card(m, "standard_history/7")
	}
	for _, tc := range []struct {
		name                string
		parts               map[string]int64
		against, of, provis int64
	}{
		{"final losses", map[string]int64{"against_final": 3, "for_final": 2, "split_final": 1, "no_finding_final": 4, "open": 1, "withdrawn": 2}, 3, 10, 0},
		{"provisional loss is not lost", map[string]int64{"against_provisional": 5, "for_final": 1}, 0, 1, 5},
		{"provisional only", map[string]int64{"against_provisional": 2, "for_provisional": 1, "split_provisional": 1, "no_finding_provisional": 1}, 0, 0, 5},
		{"mixed", map[string]int64{"against_final": 1, "against_provisional": 2, "for_final": 1, "for_provisional": 3}, 1, 2, 5},
	} {
		_, d, err := StandardHistory7Counts(with(tc.parts))
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if d.Decided == nil || d.Decided.Against != tc.against || d.Decided.Of != tc.of || d.Provisional != tc.provis {
			t.Errorf("%s: got %+v provisional %d, want %d of %d provisional %d", tc.name, d.Decided, d.Provisional, tc.against, tc.of, tc.provis)
		}
	}
}

// The /7 reader refuses another derivation and a by_outcome without the /7
// parts; the other readers refuse a /7 card; the bands of a /7 card read.
func TestStandardHistory7Refusals(t *testing.T) {
	ids, cards, passes := sh7Cards(t)
	for _, id := range ids {
		if !passes[id] {
			continue
		}
		for name, read := range map[string]func([]byte) ([]BandCount, *Disputes, error){
			"/1": StandardHistoryCounts, "/3": StandardHistory3Counts, "/5": StandardHistory5Counts, "/8": StandardHistory8Counts} {
			if _, _, err := read(cards[id]); err == nil || !strings.Contains(err.Error(), "derivation is") {
				t.Errorf("%s: the %s reader got %v, want a derivation refusal", id, name, err)
			}
		}
	}
	for _, other := range []string{"standard_history/1", "standard_history/3", "standard_history/4", "standard_history/5", "standard_history/6"} {
		if _, _, err := StandardHistory7Counts(sh7Card(map[string]int64{"open": 1}, other)); err == nil || !strings.Contains(err.Error(), "derivation is") {
			t.Errorf("%s: got %v, want a derivation refusal", other, err)
		}
	}
	// A /6 shaped by_outcome (no _final parts) is not a /7 tally.
	if _, _, err := StandardHistory7Counts(sh7Card(map[string]int64{"open": 1, "against": 2}, "standard_history/7")); err == nil || !strings.Contains(err.Error(), "for_final") {
		t.Errorf("a /6 by_outcome: got %v, want a refusal naming for_final", err)
	}
	if _, _, err := StandardHistory7Counts(sh7Card(map[string]int64{"open": -1}, "standard_history/7")); err == nil || !strings.Contains(err.Error(), "by_outcome.open") {
		t.Errorf("a negative open count: got %v, want a refusal naming by_outcome.open", err)
	}
}

// The /8 reader refuses another derivation, /7 included; the other readers
// refuse a /8 card.
func TestStandardHistory8Refusals(t *testing.T) {
	ids, cards, passes := shCards(t, standardHistory8Vectors)
	for _, id := range ids {
		if !passes[id] {
			continue
		}
		for name, read := range map[string]func([]byte) ([]BandCount, *Disputes, error){
			"/1": StandardHistoryCounts, "/3": StandardHistory3Counts, "/5": StandardHistory5Counts, "/7": StandardHistory7Counts} {
			if _, _, err := read(cards[id]); err == nil || !strings.Contains(err.Error(), "derivation is") {
				t.Errorf("%s: the %s reader got %v, want a derivation refusal", id, name, err)
			}
		}
	}
	for _, other := range []string{"standard_history/1", "standard_history/5", "standard_history/6", "standard_history/7", "standard_history/9"} {
		if _, _, err := StandardHistory8Counts(sh7Card(map[string]int64{"open": 1}, other)); err == nil || !strings.Contains(err.Error(), "derivation is") {
			t.Errorf("%s: got %v, want a derivation refusal", other, err)
		}
	}
	if _, _, err := StandardHistory8Counts(sh7Card(map[string]int64{"open": 1, "against": 2}, "standard_history/8")); err == nil || !strings.Contains(err.Error(), "for_final") {
		t.Errorf("a /6 by_outcome: got %v, want a refusal naming for_final", err)
	}
}

// The valid /9 vectors read as /7's and /8's: what /9 adds changes none of the
// counts the ladder reads. The /9 reader refuses another derivation, and the
// others refuse a /9 card.
func TestStandardHistory9Vectors(t *testing.T) {
	readFinalVectors(t, standardHistory9Vectors, StandardHistory9Counts)
	ids, cards, passes := shCards(t, standardHistory9Vectors)
	for _, id := range ids {
		var card struct {
			Derivation string `json:"derivation"`
		}
		if !passes[id] || json.Unmarshal(cards[id], &card) != nil || card.Derivation != "standard_history/9" {
			continue
		}
		if _, _, err := StandardHistory8Counts(cards[id]); err == nil || !strings.Contains(err.Error(), "derivation is") {
			t.Errorf("%s: the /8 reader got %v, want a derivation refusal", id, err)
		}
	}
	if _, _, err := StandardHistory9Counts(sh7Card(map[string]int64{"open": 1}, "standard_history/8")); err == nil ||
		!strings.Contains(err.Error(), "derivation is") {
		t.Errorf("a /8 card: got %v, want a derivation refusal", err)
	}
}
