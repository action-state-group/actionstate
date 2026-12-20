// SPDX-License-Identifier: Apache-2.0

package chartspec

import (
	"strconv"
)

// runRecordType is the record type that dates a day as run
// (docs/design/chart-spec.md section 4).
const runRecordType = "daily_run"

// Fill completes a chart spec from the sealed dataset (docs/design/chart-spec.md
// section 3): it returns a copy of spec with a first `range` filter on window
// and the usermeta.capsule statement (population, window, runs, values) that a
// producer cannot state without the rows. Check accepts what Fill returns over
// the same dataset; Check still recomputes every number from the rows, so Fill
// is never its own judge.
//
// Fill fills the charts a pack compiler emits: a count aggregate, a time axis
// on window.Field by utcyearmonthdate, at most one other key channel, and
// equal, oneOf and and filters. Runs are the rows whose record_type is
// daily_run. Any other chart is a *Refusal that names what Fill does not fill.
// A usermeta already on spec is replaced. The result holds spec's own members,
// not copies of them; numbers Fill writes are float64, as decoded JSON holds
// them.
func Fill(spec interface{}, dataset *Dataset, window Window) (filled map[string]interface{}, err error) {
	defer catch(&err)
	return fill(spec, dataset, window), nil
}

func fill(value interface{}, dataset *Dataset, window Window) map[string]interface{} {
	in, ok := isObj(value)
	need(ok, "", "a Vega-Lite object")
	out := make(map[string]interface{}, len(in)+2)
	for k, v := range in {
		out[k] = v
	}

	// The window is read as a statement's window is, so a bad one refuses
	// before any of it is written.
	w := readWindow(map[string]interface{}{"field": window.Field, "from": window.From, "to": window.To}, "/usermeta/capsule/window")
	transform := []interface{}{map[string]interface{}{"filter": map[string]interface{}{
		"field":    w.Field,
		"timeUnit": "utcyearmonthdate",
		"range":    []interface{}{dateTime(w.From), dateTime(w.To)},
	}}}
	if has(in, "transform") {
		// Read at the input's own pointers: once the window filter is first,
		// readChartSpec would name /transform/0 as /transform/1.
		list, ok := in["transform"].([]interface{})
		need(ok, "/transform", "a list of filters")
		if inexact := inexactNumber(list, "/transform"); inexact != "" {
			refuse(ReasonUnsupportedMember, inexact+" is a fraction or an integer beyond 2^53; a spec holds integers only", inexact)
		}
		for i, t := range list {
			at := indexOf("/transform", i)
			tm, ok := isObj(t)
			need(ok, at, "{filter: predicate}")
			onlyKeys(tm, []string{"filter"}, at)
			need(has(tm, "filter"), at, "{filter: predicate}")
			fillable(readPredicate(tm["filter"], pointerOf(at, "filter")), pointerOf(at, "filter"))
		}
		transform = append(transform, list...)
	}
	out["transform"] = transform

	values := []interface{}{}
	capsule := map[string]interface{}{
		"population": map[string]interface{}{"count": float64(0)},
		"window":     map[string]interface{}{"field": w.Field, "from": w.From, "to": w.To},
		"runs": map[string]interface{}{
			"filter": map[string]interface{}{"field": "record_type", "equal": runRecordType},
			"field":  w.Field,
		},
		"values": values,
	}
	out["usermeta"] = map[string]interface{}{"capsule": capsule}

	spec := readChartSpec(out)
	if c := spec.channels[spec.aggregate]; c.Aggregate != "count" {
		refuse(ReasonUnsupportedMember, "/encoding/"+spec.aggregate+" aggregates "+c.Aggregate+"; Fill fills only a count", pointerOf(pointerOf("/encoding", spec.aggregate), "aggregate"))
	}
	if spec.temporal == "" {
		refuse(ReasonUnsupportedMember, "Fill fills only a chart with a time axis on "+window.Field+" by utcyearmonthdate", "/encoding")
	}
	if c := spec.channels[spec.temporal]; c.TimeUnit != "utcyearmonthdate" || c.Field != window.Field {
		refuse(ReasonUnsupportedMember, "the time axis reads "+c.Field+" by "+c.TimeUnit+"; Fill fills only "+window.Field+" by utcyearmonthdate", pointerOf("/encoding", spec.temporal))
	}

	p := plot(spec, dataset)
	groups := p.groups()
	values = make([]interface{}, 0, len(groups))
	for _, g := range groups {
		values = append(values, valueOf(g, spec.aggregate))
	}
	// A key value Check would refuse in the statement (a fraction, an
	// integer beyond 2^53) refuses here, so Fill returns only what Check reads.
	if inexact := inexactNumber(values, "/usermeta/capsule/values"); inexact != "" {
		refuse(ReasonUnsupportedMember, inexact+" is a fraction or an integer beyond 2^53; a spec holds integers only", inexact)
	}
	capsule["population"] = map[string]interface{}{"count": float64(len(p.selected))}
	capsule["values"] = values
	return out
}

// fillable refuses a filter Fill does not fill: anything but equal, oneOf
// and and.
func fillable(p *predicate, at string) {
	switch p.kind {
	case "equal", "oneOf":
		return
	case "and":
		for i, item := range p.items {
			fillable(item, indexOf(pointerOf(at, "and"), i))
		}
		return
	}
	refuse(ReasonUnsupportedMember, at+" is a "+p.kind+" filter; Fill fills only equal, oneOf and and (it adds the window's range itself)", pointerOf(at, p.kind))
}

// dateTime is the Vega-Lite UTC DateTime of a calendar day YYYY-MM-DD.
func dateTime(day string) map[string]interface{} {
	y, _ := strconv.Atoi(day[0:4])
	m, _ := strconv.Atoi(day[5:7])
	d, _ := strconv.Atoi(day[8:10])
	return map[string]interface{}{"year": float64(y), "month": float64(m), "date": float64(d), "utc": true}
}
