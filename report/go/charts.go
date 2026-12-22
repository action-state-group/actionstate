// SPDX-License-Identifier: Apache-2.0

package report

import (
	"encoding/json"
	"sort"
	"time"

	"github.com/action-state-group/actionstate/report/viewer/go/chartspec"
)

// runRecordType is the record type of a daily run, which dates a day as run
// (capsule-viewer docs/design/chart-spec.md section 4).
const runRecordType = "daily_run"

// fillCharts completes the view entries of a pack's chart-views/v1 `charts`
// from the sealed dataset (capsule-viewer docs/design/chart-spec.md section
// 3): every chart spec in them gets the `range` filter on the sealed window
// and its usermeta.capsule statement (population, window, runs, values),
// which the pack compiler cannot state because it never sees the dataset.
// chartspec.Check then recomputes every statement from the same rows, so a
// wrong fill refuses the build and the viewer's own check is the only judge.
//
// It fills the charts the compiler emits: day-unit bar and rect counts whose
// filters are equal, oneOf and and. Any other chart is refused by name.
func fillCharts(entries []json.RawMessage, dataset *chartspec.Dataset) ([]json.RawMessage, error) {
	if dataset == nil {
		return nil, refusal("charts: the Result names no dataset (plan_ref and dataset_ref), or the bundle does not disclose it; the chart statements cannot be stated")
	}
	window, err := sealedWindow(dataset)
	if err != nil {
		return nil, err
	}
	out := make([]json.RawMessage, len(entries))
	for i, raw := range entries {
		var entry map[string]interface{}
		if err := json.Unmarshal(raw, &entry); err != nil || entry == nil {
			return nil, refusef("charts[%d] is not a JSON object", i)
		}
		for _, holder := range chartHoldersOf(entry) {
			// Fill returns a copy: the filled chart replaces the one it was
			// given (capsule-viewer chartspec.Fill).
			filled, err := chartspec.Fill(withoutNullTransform(holder.m[holder.key]), dataset, window)
			if err != nil {
				return nil, refusef("charts[%d]: %s", i, err)
			}
			holder.m[holder.key] = filled
			spec := filled
			// Check reads the spec as decoded JSON, so numbers are float64.
			encoded, err := json.Marshal(spec)
			if err != nil {
				return nil, err
			}
			var decoded interface{}
			if err := json.Unmarshal(encoded, &decoded); err != nil {
				return nil, err
			}
			if _, err := chartspec.Check(decoded, dataset); err != nil {
				return nil, refusef("charts[%d]: the filled chart is refused: %s", i, err)
			}
		}
		if out[i], err = json.Marshal(entry); err != nil {
			return nil, err
		}
		// The view rules (a calendar's whole month, the lanes together)
		// refuse here as ErrRefused, not later in the emitter.
		var decoded interface{}
		if err := json.Unmarshal(out[i], &decoded); err != nil {
			return nil, err
		}
		if chartspec.IsView(decoded) {
			if _, err := chartspec.CheckView(decoded, dataset); err != nil {
				return nil, refusef("charts[%d]: the filled view is refused: %s", i, err)
			}
		}
	}
	return out, nil
}

// withoutNullTransform is spec without an explicit `transform: null`, which
// reads as no filters here as it always has; chartspec.Fill takes only a list
// or no member. Any other spec is returned as it is.
func withoutNullTransform(spec interface{}) interface{} {
	m, ok := spec.(map[string]interface{})
	if !ok {
		return spec
	}
	if v, has := m["transform"]; !has || v != nil {
		return spec
	}
	out := make(map[string]interface{}, len(m))
	for k, v := range m {
		if k != "transform" {
			out[k] = v
		}
	}
	return out
}

// chartHolder is a view entry's member that holds one chart spec.
type chartHolder struct {
	m   map[string]interface{}
	key string
}

// chartHoldersOf returns where a view entry holds its chart specs: each lane's
// `chart` (calendar, timeline) and the `count` chart of a co-failure.
func chartHoldersOf(entry map[string]interface{}) []chartHolder {
	var holders []chartHolder
	lanes, _ := entry["lanes"].([]interface{})
	for _, raw := range lanes {
		if lane, ok := raw.(map[string]interface{}); ok {
			if _, ok := lane["chart"].(map[string]interface{}); ok {
				holders = append(holders, chartHolder{lane, "chart"})
			}
		}
	}
	if count, ok := entry["count"].(map[string]interface{}); ok {
		if _, ok := count["chart"].(map[string]interface{}); ok {
			holders = append(holders, chartHolder{count, "chart"})
		}
	}
	return holders
}

// sealedWindow is the dataset plan's one traditional.window node: the sealed
// window a chart states. A plan with none or several has no window a chart
// can state without choosing, so it is refused.
func sealedWindow(dataset *chartspec.Dataset) (chartspec.Window, error) {
	var found []chartspec.Window
	nodes, _ := dataset.Plan["nodes"].([]interface{})
	for _, raw := range nodes {
		node, _ := raw.(map[string]interface{})
		if node["operator"] != "traditional.window" {
			continue
		}
		p, _ := node["params"].(map[string]interface{})
		field, _ := p["field"].(string)
		from, _ := p["from"].(string)
		to, _ := p["to"].(string)
		found = append(found, chartspec.Window{Field: field, From: from, To: to})
	}
	if len(found) != 1 {
		return chartspec.Window{}, refusef("charts: the dataset plan has %d window nodes; the chart statements need exactly one sealed window", len(found))
	}
	// The bundle is not verified yet: a malformed window is refused here, not
	// sliced by dateTime.
	from, fromErr := time.Parse("2006-01-02", found[0].From)
	to, toErr := time.Parse("2006-01-02", found[0].To)
	if fromErr != nil || toErr != nil || to.Before(from) {
		return chartspec.Window{}, refusef("charts: the plan's window %q to %q is not a YYYY-MM-DD range from <= to", found[0].From, found[0].To)
	}
	return found[0], nil
}

// chartSpecsOf returns the chart specs a view entry holds (chartHoldersOf).
func chartSpecsOf(entry map[string]interface{}) []map[string]interface{} {
	var specs []map[string]interface{}
	for _, holder := range chartHoldersOf(entry) {
		specs = append(specs, holder.m[holder.key].(map[string]interface{}))
	}
	return specs
}

// sortedKeys is m's keys in code point order.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
