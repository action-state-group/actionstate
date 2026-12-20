// SPDX-License-Identifier: BSD-3-Clause

package presentation

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"strconv"
)

// count reads a JSON number as the whole number it is, or reports that it is
// not one in range (a count must be a safe integer from 0 to 2^53-1).
func count(v any) (float64, bool) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	f, err := strconv.ParseFloat(string(n), 64)
	if err != nil || f < 0 || f != math.Trunc(f) || f > 1<<53-1 {
		return 0, false
	}
	return f, true
}

// BackfillOnly reports whether a Result document's own coverage_report says
// the Result rests on backfill alone: at least one source, and every source in
// requirements[].sources[] has contemporaneous_count 0 and backfilled_count
// equal to its record_count (a declared source with no records is 0 of 0 and
// does not count against it), and the sources hold at least one record between
// them.
//
// Anything else is false: invalid JSON, a missing coverage_report, a
// requirement or source that is not an object (a JSON null included), a
// sources member that is not an array, or a count that is missing or not a
// whole number from 0 to 2^53-1. The viewer's own `backfillOnly`
// (ts/src/core-strip.ts) is the definition, and both run the shared vectors in
// vectors/backfill-only/cases.json, so a host page and the viewer cannot
// disagree on what "Imported" means.
func BackfillOnly(resultJSON []byte) bool {
	// Numbers stay text until one is read as a count, so a number elsewhere
	// in the document (or an overridden repeat of a member) can never fail
	// the whole read, as it does not in the viewer's JSON.parse.
	decoder := json.NewDecoder(bytes.NewReader(resultJSON))
	decoder.UseNumber()
	var document any
	if decoder.Decode(&document) != nil {
		return false
	}
	// Anything after the value (a stray "]" or "}") is invalid JSON.
	if _, err := decoder.Token(); err != io.EOF {
		return false
	}
	root, ok := document.(map[string]any)
	if !ok {
		return false
	}
	report, ok := root["coverage_report"].(map[string]any)
	if !ok {
		return false
	}
	requirements, ok := report["requirements"].([]any)
	if !ok {
		return false
	}
	records := 0.0
	for _, item := range requirements {
		requirement, ok := item.(map[string]any)
		if !ok {
			return false
		}
		raw, present := requirement["sources"]
		if !present {
			continue
		}
		sources, ok := raw.([]any)
		if !ok {
			return false
		}
		for _, entry := range sources {
			source, ok := entry.(map[string]any)
			if !ok {
				return false
			}
			total, ok := count(source["record_count"])
			if !ok {
				return false
			}
			if live, ok := source["contemporaneous_count"].(json.Number); !ok || !isZero(live) {
				return false
			}
			if backfilled, ok := count(source["backfilled_count"]); !ok || backfilled != total {
				return false
			}
			records += total
		}
	}
	return records > 0
}

// isZero reports whether a JSON number is 0 (also -0, 0.0 and 0e5). A number
// out of float range is not zero.
func isZero(n json.Number) bool {
	f, err := strconv.ParseFloat(string(n), 64)
	return err == nil && f == 0
}
