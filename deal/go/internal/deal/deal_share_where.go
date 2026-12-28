package deal

import (
	"bytes"
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// gateRefusedFieldsMax bounds the fields a refusal names, gateRefusedValueMax
// the length of a value it traces (a longer one is a text or a sealed file,
// not a value to name), and gateRefusedValuesMax how many values it tries.
const (
	gateRefusedFieldsMax = 5
	gateRefusedValueMax  = 256
	gateRefusedValuesMax = 20
)

// gateRefusedFields names the record fields, as kind.member, whose values are
// why the gate refuses data, the text it just refused; never a value. The gate
// itself decides: with all the named values taken off the page it passes, and
// with any one of them left on it refuses. A value the page holds in part or
// encoded is not traced, and the refusal then stays unnamed.
func gateRefusedFields(data []byte, events []sealedEvent, secrets, words, placeWords, allowed []string) string {
	data = removeAllowed(data, allowed)
	// A record and a page may write one name in another case.
	// Only a whole word is taken off, as the gate reads a word: "side" does
	// not take the end off "Lakeside".
	whole := func(v string) *regexp.Regexp {
		return regexp.MustCompile(`(?i)(^|[^\p{L}\p{N}])` + regexp.QuoteMeta(v) + `($|[^\p{L}\p{N}])`)
	}
	without := func(text []byte, values []string) []byte {
		for _, v := range values {
			re := whole(v)
			// A digit stands where the value was, so a number taken off a
			// bundle leaves it JSON. Twice: two neighbours share the
			// character between them.
			for range 2 {
				text = re.ReplaceAll(text, []byte("${1}0${2}"))
			}
		}
		return text
	}
	passes := func(values []string) bool {
		rest := without(data, values)
		return gateCheck(rest, secrets, words, placeWords, allowed, 0) == nil
	}
	// The values of the records that the gate refuses on their own and the
	// page holds, each with the fields that record it.
	fields := map[string]map[string]bool{}
	var walk func(path string, value any)
	walk = func(path string, value any) {
		switch v := value.(type) {
		case map[string]any:
			for key, member := range v {
				// A key a party wrote can itself be a private value.
				if !tokenPattern.MatchString(key) || manyDigits.MatchString(key) ||
					gateCheck([]byte(key), secrets, words, placeWords, allowed, 0) != nil {
					key = "(a name not shown)"
				}
				walk(path+"."+key, member)
			}
		case []any:
			for _, member := range v {
				walk(path, member)
			}
		case string:
			folded := foldText(v)
			if len(folded) > gateRefusedValueMax || gateCheck(removeAllowed([]byte(folded), allowed), secrets, words, placeWords, allowed, 0) == nil ||
				bytes.Equal(without(data, []string{folded}), data) {
				return
			}
			// One value in two cases is one value.
			folded = strings.ToLower(folded)
			if fields[folded] == nil {
				fields[folded] = map[string]bool{}
			}
			fields[folded][path] = true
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
		// The event's body is under its kind's name.
		if body, ok := members[se.Event.Kind]; ok {
			walk(se.Event.Kind, body)
		}
	}
	// Before anything that compares them in pairs.
	if len(fields) > gateRefusedValuesMax {
		return ""
	}
	// A value that holds another whole is taken off with it, and its fields
	// are blamed with it: taking them off apart would hide each behind the
	// other.
	for _, long := range slices.Sorted(maps.Keys(fields)) {
		for short := range fields {
			if short != long && whole(short).MatchString(long) {
				maps.Copy(fields[short], fields[long])
				delete(fields, long)
				break
			}
		}
	}
	values := slices.Sorted(maps.Keys(fields))
	if len(values) == 0 || !passes(values) {
		return ""
	}
	found := map[string]bool{}
	for i, v := range values {
		if !passes(slices.Delete(slices.Clone(values), i, i+1)) {
			maps.Copy(found, fields[v])
		}
	}
	names := slices.Sorted(maps.Keys(found))
	if len(names) > gateRefusedFieldsMax {
		names = append(names[:gateRefusedFieldsMax], "and others")
	}
	return strings.Join(names, ", ")
}
