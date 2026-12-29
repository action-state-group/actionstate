// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/checkpointed-local-log/go/mmr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var errRefused = errors.New("refused")

func TestUnknownValues(t *testing.T) {
	for field, known := range knownValues {
		var u unknownValues
		for _, value := range append([]string{""}, known...) {
			assert.False(t, u.unknown(field, value, errRefused), "%s %q", field, value)
		}
		require.NoError(t, u.verdict(nil), field)
		assert.True(t, u.unknown(field, "later_value", errRefused), field)
		var got *UnknownValueError
		require.ErrorAs(t, u.verdict(nil), &got)
		assert.Equal(t, UnknownValueError{Field: field, Value: "later_value", Refusal: errRefused}, *got)
		require.ErrorIs(t, got, errRefused)
	}
}

func TestUnknownValueLosesToAFailedCheck(t *testing.T) {
	var u unknownValues
	require.True(t, u.unknown(fieldRowsState, "partly", errRefused))
	broken := errors.New("a signature does not verify")
	err := u.verdict(broken)
	require.Equal(t, broken, err)
	assert.NotContains(t, err.Error(), "newer version")
}

func TestAPartsUnknownValueIsKeptAndItsFailureIsNot(t *testing.T) {
	var u unknownValues
	broken := errors.New("broken")
	require.Equal(t, broken, u.passes(broken))
	require.NoError(t, u.passes(nil))
	require.NoError(t, u.passes(&UnknownValueError{Field: fieldLeaf, Value: "mmr-profile-01", Refusal: errRefused}))
	require.ErrorIs(t, u.verdict(nil), errRefused)
}

func TestUnknownValueKeepsTheFirst(t *testing.T) {
	var u unknownValues
	require.True(t, u.unknown(fieldLeaf, "mmr-profile-01", errRefused))
	require.True(t, u.unknown(fieldRowsState, "partly", errRefused))
	var got *UnknownValueError
	require.ErrorAs(t, u.verdict(nil), &got)
	assert.Contains(t, got.Note(), `(words.inclusion.leaf: "mmr-profile-01")`)
}

func TestUnknownValuePrintsOnlyPlainShortValues(t *testing.T) {
	said := func(value string) string { return (&UnknownValueError{Field: fieldLeaf, Value: value}).Note() }
	assert.Contains(t, said(strings.Repeat("a", 64)), `: "`+strings.Repeat("a", 64)+`")`)
	for _, value := range []string{strings.Repeat("a", 65), "two words", "line\nbreak", "plain\n", "\x1b[2J", `quo"te`, "é", "\u202e"} {
		assert.Contains(t, said(value), "does not know (words.inclusion.leaf), so", "%q", value)
	}
}

// A sealed report that is sound and holds a later value reads as that, and
// one that also fails a check reads as the failed check (actionstate#3787).
func TestVerifyReportWithAnUnknownValue(t *testing.T) {
	h := newHandshake(t, nil)
	read := func(edit ...func(r map[string]any)) error {
		r := sampleReport(t, h, "appendix-a-21-nov")
		for _, e := range edit {
			e(r)
		}
		_, err := VerifyReport(sealReport(t, "seller", payloadOf(t, r), ""), h.agreementPair)
		return err
	}
	require.NoError(t, read())
	broken := func(r map[string]any) { r["rulings_unnamed"] = -1 }
	for field, edit := range map[string]func(r map[string]any){
		fieldAgainst:      func(r map[string]any) { rulingRow(t, r)["against"] = "later_value" },
		fieldFinality:     func(r map[string]any) { rulingRow(t, r)["finality"] = "later_value" },
		fieldIndependence: func(r map[string]any) { rulingRow(t, r)["independence"] = "later_value" },
	} {
		var unknown *UnknownValueError
		require.ErrorAs(t, read(edit), &unknown, field)
		assert.Equal(t, []string{field, "later_value"}, []string{unknown.Field, unknown.Value})
		err := read(edit, broken)
		require.Error(t, err, field)
		assert.False(t, errors.As(err, &unknown), "%s: %v", field, err)
	}
}

func TestVerifyReportBundleWithAnUnknownRowsState(t *testing.T) {
	h, buyerLog, _ := rulingHolder(t)
	at := h.buyer.now.UTC().Truncate(time.Second).Format(time.RFC3339)
	r, _, x := holderBundle(t, h.buyer, "buyer", buyerLog, copyAt(at, dealprofile.AudienceKeep))
	r.RowsState = "later_value"
	payload, err := ReportPayload(r)
	require.NoError(t, err)
	pair := sealReport(t, "buyer", payload, "")
	_, err = VerifyReport(pair, x.Book.Agreement)
	require.NoError(t, err) // VerifyReport reads no rows_state

	var unknown *UnknownValueError
	_, err = VerifyReportBundle(pair, extJSON(t, x))
	require.Error(t, err) // the extension still names the first report
	assert.False(t, errors.As(err, &unknown), "%v", err)

	var p struct {
		Record struct {
			CapsuleID string `json:"capsule_id"`
		} `json:"record"`
	}
	require.NoError(t, json.Unmarshal(pair, &p))
	x.SealedReport = p.Record.CapsuleID
	_, err = VerifyReportBundle(pair, extJSON(t, x))
	require.ErrorAs(t, err, &unknown)
	assert.Equal(t, []string{fieldRowsState, "later_value"}, []string{unknown.Field, unknown.Value})

	// The rows it carries are still checked against the book.
	x.Book.ReliedOn = map[string]json.RawMessage{}
	_, err = VerifyReportBundle(pair, extJSON(t, x))
	require.Error(t, err)
	assert.False(t, errors.As(err, new(*UnknownValueError)), "%v", err)
}

func TestWordsInAnUnknownLeafFormat(t *testing.T) {
	cases := wordsCases(t)
	verify := func(c wordsCase, edit func(w *ReportWords)) error {
		var w ReportWords
		require.NoError(t, json.Unmarshal(c.Words, &w))
		edit(&w)
		return verifyWords(w, c.Audience, c.DealID, AgreeBody{CheckpointKey: c.CheckpointKey, Intent: &Ref{Digest: c.Intent}})
	}
	later := func(w *ReportWords) { w.Lines[0].Inclusion.Leaf = "mmr-profile-01" }
	var unknown *UnknownValueError
	require.ErrorAs(t, verify(cases[0], later), &unknown)
	assert.Equal(t, []string{fieldLeaf, "mmr-profile-01"}, []string{unknown.Field, unknown.Value})

	require.ErrorContains(t, verify(cases[0], later), "in a leaf format no reader takes")
	var stage *dealprofile.StageError
	require.ErrorAs(t, verify(cases[0], later), &stage)

	for name, fault := range map[string]func(w *ReportWords){
		"a text that does not open":      func(w *ReportWords) { w.Lines[0].Openings[0].Text += "x" },
		"a leaf index outside the proof": func(w *ReportWords) { w.Lines[0].Inclusion.LeafIndex = w.Lines[0].Inclusion.Size },
		"a witness too many": func(w *ReportWords) {
			w.Lines[0].Inclusion.Witness = append(w.Lines[0].Inclusion.Witness, strings.Repeat("0", 64))
		},
	} {
		err := verify(cases[0], func(w *ReportWords) { later(w); fault(w) })
		require.Error(t, err, name)
		assert.False(t, errors.As(err, new(*UnknownValueError)), "%s: %v", name, err)
	}
}

// The shape a proof in an unknown leaf format is held to is the one the
// journal's own proofs have, at every size and leaf.
func TestInclusionShape(t *testing.T) {
	tree, err := mmr.New(nil)
	require.NoError(t, err)
	for leaf := range 40 {
		_, err := tree.Append(make([]byte, 32))
		require.NoError(t, err)
		for index := range leaf + 1 {
			p, err := tree.InclusionProof(uint64(index), tree.Size())
			require.NoError(t, err)
			require.True(t, inclusionShape(p), "leaf %d of %d", index, leaf+1)
			for name, fault := range map[string]func(p *mmr.InclusionProof){
				"a leaf past the last":  func(p *mmr.InclusionProof) { p.LeafIndex = uint64(leaf) + 1 },
				"a size no MMR has":     func(p *mmr.InclusionProof) { p.Size = 2 },
				"a witness too many":    func(p *mmr.InclusionProof) { p.Witness = append(p.Witness, make([]byte, 32)) },
				"a left peak too many":  func(p *mmr.InclusionProof) { p.PeaksLeft = append(p.PeaksLeft, make([]byte, 32)) },
				"a right peak too many": func(p *mmr.InclusionProof) { p.PeaksRight = append(p.PeaksRight, make([]byte, 32)) },
				"a short hash": func(p *mmr.InclusionProof) {
					// The count stays: only the width is wrong.
					for _, list := range []*[][]byte{&p.Witness, &p.PeaksLeft, &p.PeaksRight} {
						if len(*list) > 0 {
							*list = append([][]byte{{1}}, (*list)[1:]...)
							return
						}
					}
					p.LeafIndex++ // a lone leaf proof has no hash
					p.Size = 2
				},
			} {
				changed := p
				fault(&changed)
				require.False(t, inclusionShape(changed), "%s: leaf %d of %d", name, index, leaf+1)
			}
		}
	}
}
