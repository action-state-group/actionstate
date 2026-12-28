package deal

import (
	"encoding/json"
	"slices"
	"strings"
)

// gateRefusedFieldsMax bounds the fields a refusal names.
const gateRefusedFieldsMax = 5

// gateRefusedFields names the record fields, as kind.member, that hold a value
// the gate refuses and the refused page holds, so the party can see what to
// change; never a value. A value the page holds only in part, in other words
// or encoded is not traced, and the refusal then stays unnamed.
func gateRefusedFields(data []byte, events []sealedEvent, secrets, words, placeWords, allowed []string) string {
	page := strings.ToLower(foldText(string(data)))
	refused := func(v string) bool {
		return gateCheck(removeAllowed([]byte(foldText(v)), allowed), secrets, words, placeWords, allowed, 0) != nil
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
			if !found[path] && pageHolds(page, v) && refused(v) {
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
