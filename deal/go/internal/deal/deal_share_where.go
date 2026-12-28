package deal

import (
	"encoding/json"
	"slices"
	"strings"
)

// gateRefusedFieldsMax bounds the fields a refusal names, and
// gateRefusedValueMax the length of a value it traces: a longer one is a text
// or a sealed file (a merchant's email runs to megabytes), not a value to name.
const (
	gateRefusedFieldsMax = 5
	gateRefusedValueMax  = 256
)

// pageValues are the values a page holds, its member names left out: a JSON
// page's strings, else the gate's own value units (a page with a bundle), else
// the page whole.
func pageValues(data []byte) []string {
	var doc any
	var out []string
	if json.Unmarshal(data, &doc) != nil {
		for _, u := range gateUnits(data) {
			if u.value {
				out = append(out, u.text)
			}
		}
		return out
	}
	var walk func(any)
	walk = func(value any) {
		switch v := value.(type) {
		case map[string]any:
			for _, member := range v {
				walk(member)
			}
		case []any:
			for _, member := range v {
				walk(member)
			}
		case string:
			out = append(out, v)
		}
	}
	walk(doc)
	return out
}

// gateRefusedFields names the record fields, as kind.member, that hold a value
// the gate refuses and that a refused value of the page holds, so the party can see what to
// change; never a value. A value the page holds only in part, in other words
// or encoded is not traced, and the refusal then stays unnamed.
func gateRefusedFields(page []byte, events []sealedEvent, secrets, words, placeWords, allowed []string) string {
	// Split before folding: folding can decode an escape into a quote and
	// break the JSON, and each value is folded on its own.
	values := pageValues(dealGateText(page, nil))
	for i := range values {
		// Case is kept: allowed values are removed by their own case.
		values[i] = foldText(values[i])
	}
	refused := func(v string) bool {
		return gateCheck(removeAllowed([]byte(foldText(v)), allowed), secrets, words, placeWords, allowed, 0) != nil
	}
	// held reports that a value of the page the gate refuses holds v.
	held := func(v string) bool {
		low := strings.ToLower(foldText(v))
		return slices.ContainsFunc(values, func(s string) bool {
			lower := strings.ToLower(s)
			return strings.Contains(lower, low) && pageHolds(lower, v) && refused(s)
		})
	}
	found := map[string]bool{}
	var walk func(path string, value any)
	walk = func(path string, value any) {
		switch v := value.(type) {
		case map[string]any:
			for key, member := range v {
				// A key a party wrote can itself be a private value.
				if !tokenPattern.MatchString(key) || manyDigits.MatchString(key) || refused(key) {
					key = "(a name not shown)"
				}
				walk(path+"."+key, member)
			}
		case []any:
			for _, member := range v {
				walk(path, member)
			}
		case string:
			if !found[path] && len(v) <= gateRefusedValueMax && refused(v) && held(v) {
				found[path] = true
			}
		}
	}
	for _, se := range events {
		raw, err := json.Marshal(se.Event)
		if err != nil {
			continue
		}
		var members map[string]any
		if json.Unmarshal(raw, &members) != nil {
			continue
		}
		for key, member := range members {
			// The event's body is under its kind's name.
			if key == se.Event.Kind {
				walk(se.Event.Kind, member)
			}
		}
	}
	var names []string
	for path := range found {
		names = append(names, path)
	}
	slices.Sort(names)
	if len(names) > gateRefusedFieldsMax {
		names = append(names[:gateRefusedFieldsMax], "and others")
	}
	return strings.Join(names, ", ")
}
