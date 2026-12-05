// SPDX-License-Identifier: Apache-2.0

package chartspec

import (
	"encoding/json"
	"errors"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// vectorFixtures reads the shared chart-spec vectors by name and their
// datasets as Check reads them.
func vectorFixtures(t *testing.T) (map[string]vector, map[string]*Dataset) {
	t.Helper()
	var cases []vector
	var raw map[string]vectorDataset
	decodeFile(t, "cases.json", &cases)
	decodeFile(t, "datasets.json", &raw)
	byName := map[string]vector{}
	for _, c := range cases {
		byName[c.Name] = c
	}
	datasets := map[string]*Dataset{}
	for name, d := range raw {
		dataset := &Dataset{Plan: d.Plan}
		for _, r := range d.Rows {
			dataset.Rows = append(dataset.Rows, Row{Seq: r.Seq, RecordType: r.RecordType, Digest: r.Digest, Header: r.Header})
		}
		datasets[name] = dataset
	}
	return byName, datasets
}

// unfilled is a committed spec as a pack compiler emits it: no usermeta and
// no range filter on the window.
func unfilled(t *testing.T, spec interface{}) map[string]interface{} {
	t.Helper()
	out := plain(spec).(map[string]interface{})
	delete(out, "usermeta")
	var kept []interface{}
	for _, item := range out["transform"].([]interface{}) {
		if filter := item.(map[string]interface{})["filter"].(map[string]interface{}); filter["range"] == nil {
			kept = append(kept, item)
		}
	}
	require.Len(t, kept, len(out["transform"].([]interface{}))-1, "one range filter")
	out["transform"] = kept
	return out
}

// windowOf is the committed statement's window.
func windowOf(spec interface{}) Window {
	w := plain(spec).(map[string]interface{})["usermeta"].(map[string]interface{})["capsule"].(map[string]interface{})["window"].(map[string]interface{})
	return Window{Field: w["field"].(string), From: w["from"].(string), To: w["to"].(string)}
}

// roundTrip is a value as JSON decodes it, so a test compares what a
// consumer marshals and reads back.
func roundTrip(t *testing.T, value interface{}) interface{} {
	t.Helper()
	encoded, err := json.Marshal(value)
	require.NoError(t, err)
	var out interface{}
	require.NoError(t, json.Unmarshal(encoded, &out))
	return out
}

func refusalOf(t *testing.T, err error) *Refusal {
	t.Helper()
	var refusal *Refusal
	require.True(t, errors.As(err, &refusal), "not a refusal: %v", err)
	return refusal
}

// TestFillMatchesTheCommittedStatements strips the statement and the window
// filter from each committed positive Fill covers and fills it again. The
// committed statements are stated by the TypeScript fixtures, not by Fill,
// so a defect in the code Fill and Check share cannot pass here by checking
// itself.
func TestFillMatchesTheCommittedStatements(t *testing.T) {
	cases, datasets := vectorFixtures(t)
	for _, name := range []string{
		"pos-bar-cases-by-day",
		"pos-line-cases-by-day",
		"pos-rect-outcome-by-day",
		"pos-bar-color-series",
		// A day with selected rows and no run record reads not_run.
		"pos-case-on-a-not-run-day",
	} {
		t.Run(name, func(t *testing.T) {
			c, ok := cases[name]
			require.True(t, ok)
			dataset := datasets[*c.Dataset]
			input := unfilled(t, c.Spec)
			before := roundTrip(t, input)
			filled, err := Fill(input, dataset, windowOf(c.Spec))
			require.NoError(t, err)
			assert.Equal(t, plain(c.Spec), roundTrip(t, filled))
			assert.Equal(t, before, roundTrip(t, input), "Fill leaves its input unchanged")
			_, err = Check(filled, dataset)
			require.NoError(t, err)
		})
	}
}

func TestFillNotRunDayKeepsItsRows(t *testing.T) {
	cases, datasets := vectorFixtures(t)
	c := cases["pos-case-on-a-not-run-day"]
	filled, err := Fill(unfilled(t, c.Spec), datasets[*c.Dataset], windowOf(c.Spec))
	require.NoError(t, err)
	chart, err := Check(filled, datasets[*c.Dataset])
	require.NoError(t, err)
	found := false
	for _, g := range chart.Groups {
		if g.NotRun && len(g.Rows) > 0 {
			found = true
		}
	}
	assert.True(t, found, "a not-run day with selected rows")
	st := filled["usermeta"].(map[string]interface{})["capsule"].(map[string]interface{})
	assert.Equal(t, float64(chart.Population), st["population"].(map[string]interface{})["count"])
}

// TestCheckRefusesAHandEditedFill keeps Check an independent judge: a filled
// statement edited afterwards is refused from the rows.
func TestCheckRefusesAHandEditedFill(t *testing.T) {
	cases, datasets := vectorFixtures(t)
	c := cases["pos-bar-cases-by-day"]
	dataset := datasets[*c.Dataset]
	for name, edit := range map[string]struct {
		change func(st map[string]interface{})
		reason string
	}{
		"population": {func(st map[string]interface{}) {
			st["population"] = map[string]interface{}{"count": float64(1)}
		}, ReasonPopulationMismatch},
		"a value": {func(st map[string]interface{}) {
			for _, v := range st["values"].([]interface{}) {
				if g := v.(map[string]interface{}); g["y"] != nil {
					g["y"] = g["y"].(float64) + 1
					return
				}
			}
		}, ReasonAggregateMismatch},
		"a not-run day": {func(st map[string]interface{}) {
			g := st["values"].([]interface{})[0].(map[string]interface{})
			delete(g, "y")
			g["not_run"] = true
		}, ReasonAggregateMismatch},
		"the window": {func(st map[string]interface{}) {
			st["window"].(map[string]interface{})["to"] = "2026-09-29"
		}, ReasonWindowMismatch},
	} {
		t.Run(name, func(t *testing.T) {
			filled, err := Fill(unfilled(t, c.Spec), dataset, windowOf(c.Spec))
			require.NoError(t, err)
			edit.change(filled["usermeta"].(map[string]interface{})["capsule"].(map[string]interface{}))
			_, err = Check(filled, dataset)
			require.Error(t, err)
			assert.Equal(t, edit.reason, refusalOf(t, err).Reason)
		})
	}
}

// TestFillEmptySelection: a keyed chart that selects no row has an empty
// domain, and its values are an empty list, never null (evidencebook#1226).
func TestFillEmptySelection(t *testing.T) {
	cases, datasets := vectorFixtures(t)
	c := cases["pos-rect-outcome-by-day"]
	dataset := datasets[*c.Dataset]
	input := unfilled(t, c.Spec)
	input["transform"] = []interface{}{map[string]interface{}{"filter": map[string]interface{}{"field": "record_type", "equal": "no-such-record"}}}
	filled, err := Fill(input, dataset, windowOf(c.Spec))
	require.NoError(t, err)
	st := filled["usermeta"].(map[string]interface{})["capsule"].(map[string]interface{})
	encoded, err := json.Marshal(st["values"])
	require.NoError(t, err)
	assert.Equal(t, "[]", string(encoded))
	assert.Equal(t, float64(0), st["population"].(map[string]interface{})["count"])
	_, err = Check(roundTrip(t, filled), dataset)
	require.NoError(t, err)
}

func TestFillRefuses(t *testing.T) {
	cases, datasets := vectorFixtures(t)
	book := cases["pos-bar-cases-by-day"]
	window := windowOf(book.Spec)
	withFilter := func(filter map[string]interface{}) map[string]interface{} {
		spec := unfilled(t, book.Spec)
		spec["transform"] = []interface{}{map[string]interface{}{"filter": filter}}
		return spec
	}
	withheld := &Dataset{Plan: datasets["book"].Plan, Rows: append([]Row{}, datasets["book"].Rows...)}
	withheld.Rows[0].Header = nil
	for _, tc := range []struct {
		name    string
		spec    interface{}
		dataset *Dataset
		window  Window
		reason  string
		pointer string
	}{
		{"a sum", unfilled(t, cases["pos-point-sum-by-day"].Spec), datasets["book"], window, ReasonUnsupportedMember, "/encoding/y/aggregate"},
		{"no time axis", cases["pos-bar-by-outcome"].Spec, datasets["book"], window, ReasonUnsupportedMember, "/encoding"},
		{"a month axis", unfilled(t, cases["pos-bar-month"].Spec), datasets["book"], window, ReasonUnsupportedMember, "/encoding/x"},
		{"a time axis on another field", func() interface{} {
			spec := unfilled(t, book.Spec)
			spec["encoding"].(map[string]interface{})["x"].(map[string]interface{})["field"] = "committed_at"
			return spec
		}(), datasets["book"], window, ReasonUnsupportedMember, "/encoding/x"},
		{"a range filter", withFilter(map[string]interface{}{"field": "event_time_claim", "timeUnit": "utcyearmonthdate", "range": []interface{}{
			map[string]interface{}{"year": 2026.0, "month": 9.0, "date": 1.0, "utc": true},
			map[string]interface{}{"year": 2026.0, "month": 9.0, "date": 30.0, "utc": true},
		}}), datasets["book"], window, ReasonUnsupportedMember, "/transform/0/filter/range"},
		{"an or filter", withFilter(map[string]interface{}{"or": []interface{}{map[string]interface{}{"field": "record_type", "equal": "case"}}}), datasets["book"], window, ReasonUnsupportedMember, "/transform/0/filter/or"},
		{"a not inside and", withFilter(map[string]interface{}{"and": []interface{}{map[string]interface{}{"not": map[string]interface{}{"field": "record_type", "equal": "case"}}}}), datasets["book"], window, ReasonUnsupportedMember, "/transform/0/filter/and/0/not"},
		{"no dataset", unfilled(t, book.Spec), nil, window, ReasonNoDataset, ""},
		{"a withheld row", unfilled(t, book.Spec), withheld, window, ReasonRowWithheld, ""},
		{"a plan without a window", unfilled(t, book.Spec), datasets["plan-without-window"], window, ReasonRunsUnsealed, "/usermeta/capsule/runs"},
		{"a plan with two windows", unfilled(t, book.Spec), datasets["plan-with-two-windows"], Window{Field: window.Field, From: "2026-09-05", To: window.To}, ReasonRunsUnsealed, "/usermeta/capsule/runs"},
		{"another window than the seal", unfilled(t, book.Spec), datasets["book"], Window{Field: window.Field, From: "2026-09-02", To: window.To}, ReasonWindowMismatch, "/usermeta/capsule/window"},
		{"a window day that is no day", unfilled(t, book.Spec), datasets["book"], Window{Field: window.Field, From: "2026-09-31", To: window.To}, ReasonUnsupportedMember, "/usermeta/capsule/window/from"},
		{"a transform that is no list", func() interface{} {
			spec := unfilled(t, book.Spec)
			spec["transform"] = map[string]interface{}{"filter": map[string]interface{}{"field": "record_type", "equal": "case"}}
			return spec
		}(), datasets["book"], window, ReasonUnsupportedMember, "/transform"},
		{"a fraction in a filter at its own index", withFilter(map[string]interface{}{"field": "statement.score", "equal": 1.5}), datasets["book"], window, ReasonUnsupportedMember, "/transform/0/filter/equal"},
		{"a bad filter at its own index", withFilter(map[string]interface{}{"field": "record_type"}), datasets["book"], window, ReasonUnsupportedMember, "/transform/0/filter"},
		{"not an object", []interface{}{}, datasets["book"], window, ReasonUnsupportedMember, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Fill(tc.spec, tc.dataset, tc.window)
			require.Error(t, err)
			refusal := refusalOf(t, err)
			assert.Equal(t, tc.reason, refusal.Reason, refusal.Message)
			assert.Equal(t, tc.pointer, refusal.Pointer, refusal.Message)
		})
	}
}

// small is a two-day dataset whose statements are worked out by hand below:
// a run on 2026-01-01 only; cases of kind a and b with a numeric n.
func small(n2 interface{}) *Dataset {
	at := func(day string) string { return day + "T12:00:00Z" }
	row := func(seq int64, recordType, day string, statement map[string]interface{}) Row {
		header := map[string]interface{}{"record_type": recordType, "t": at(day)}
		if statement != nil {
			header["statement"] = statement
		}
		return Row{Seq: seq, RecordType: recordType, Digest: "sha256:" + strconv.FormatInt(seq, 10), Header: header}
	}
	return &Dataset{
		Plan: map[string]interface{}{"nodes": []interface{}{map[string]interface{}{
			"operator": "traditional.window",
			"params":   map[string]interface{}{"field": "t", "from": "2026-01-01", "to": "2026-01-02"},
		}}},
		Rows: []Row{
			row(1, "daily_run", "2026-01-01", nil),
			row(2, "case", "2026-01-01", map[string]interface{}{"kind": "a", "n": 10.0}),
			row(3, "case", "2026-01-01", map[string]interface{}{"kind": "a", "n": n2}),
			row(4, "case", "2026-01-01", map[string]interface{}{"kind": "b", "n": 10.0}),
			row(5, "case", "2026-01-02", map[string]interface{}{"kind": "a", "n": 10.0}),
			row(6, "case", "2025-12-31", map[string]interface{}{"kind": "a", "n": 10.0}),
		},
	}
}

func smallSpec(encoding map[string]interface{}, filter interface{}) map[string]interface{} {
	return map[string]interface{}{
		"$schema":   schemaURL,
		"data":      map[string]interface{}{"name": "dataset"},
		"mark":      "bar",
		"transform": []interface{}{map[string]interface{}{"filter": filter}},
		"encoding":  encoding,
	}
}

var (
	smallWindow = Window{Field: "t", From: "2026-01-01", To: "2026-01-02"}
	smallX      = map[string]interface{}{"field": "t", "type": "temporal", "timeUnit": "utcyearmonthdate"}
	smallY      = map[string]interface{}{"aggregate": "count", "type": "quantitative"}
	smallKindA  = map[string]interface{}{"and": []interface{}{
		map[string]interface{}{"field": "record_type", "equal": "case"},
		map[string]interface{}{"field": "statement.kind", "oneOf": []interface{}{"a"}},
	}}
)

func statementOf(filled map[string]interface{}) map[string]interface{} {
	return filled["usermeta"].(map[string]interface{})["capsule"].(map[string]interface{})
}

// TestFillByHand: an and of oneOf, a numeric key ordered by value (2 before
// 10, where evidencebook's fill ordered by JSON text), a run day and a
// not-run day, against a statement worked out by hand.
func TestFillByHand(t *testing.T) {
	dataset := small(2.0)
	spec := smallSpec(map[string]interface{}{"x": smallX, "y": smallY, "color": map[string]interface{}{"field": "statement.n", "type": "nominal"}}, smallKindA)
	filled, err := Fill(spec, dataset, smallWindow)
	require.NoError(t, err)
	assert.Equal(t, map[string]interface{}{
		"population": map[string]interface{}{"count": 3.0},
		"window":     map[string]interface{}{"field": "t", "from": "2026-01-01", "to": "2026-01-02"},
		"runs": map[string]interface{}{
			"filter": map[string]interface{}{"field": "record_type", "equal": "daily_run"},
			"field":  "t",
		},
		"values": []interface{}{
			map[string]interface{}{"x": "2026-01-01", "color": 2.0, "y": 1.0},
			map[string]interface{}{"x": "2026-01-01", "color": 10.0, "y": 1.0},
			map[string]interface{}{"x": "2026-01-02", "color": 2.0, "not_run": true},
			map[string]interface{}{"x": "2026-01-02", "color": 10.0, "not_run": true},
		},
	}, roundTrip(t, statementOf(filled)))
	_, err = Check(filled, dataset)
	require.NoError(t, err)
}

// TestFillTimeAxisOnlySelectsNothing: with no other key the domain is the
// window's days, so an empty selection still states every day, 0 or not run.
func TestFillTimeAxisOnlySelectsNothing(t *testing.T) {
	dataset := small(2.0)
	spec := smallSpec(map[string]interface{}{"x": smallX, "y": smallY}, map[string]interface{}{"field": "record_type", "equal": "none"})
	filled, err := Fill(spec, dataset, smallWindow)
	require.NoError(t, err)
	st := statementOf(filled)
	assert.Equal(t, map[string]interface{}{"count": 0.0}, st["population"])
	assert.Equal(t, []interface{}{
		map[string]interface{}{"x": "2026-01-01", "y": 0.0},
		map[string]interface{}{"x": "2026-01-02", "not_run": true},
	}, roundTrip(t, st["values"]))
	_, err = Check(filled, dataset)
	require.NoError(t, err)
}

// TestFillRefusesAnInexactKey: a key Check would refuse in the statement is
// refused by Fill, not returned.
func TestFillRefusesAnInexactKey(t *testing.T) {
	for name, n := range map[string]interface{}{"a fraction": 1.5, "beyond 2^53": 1e17} {
		t.Run(name, func(t *testing.T) {
			spec := smallSpec(map[string]interface{}{"x": smallX, "y": smallY, "color": map[string]interface{}{"field": "statement.n", "type": "nominal"}}, smallKindA)
			_, err := Fill(spec, small(n), smallWindow)
			require.Error(t, err)
			refusal := refusalOf(t, err)
			assert.Equal(t, ReasonUnsupportedMember, refusal.Reason)
			assert.Contains(t, refusal.Pointer, "/usermeta/capsule/values/")
		})
	}
}
