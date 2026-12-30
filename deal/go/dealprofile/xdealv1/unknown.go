package xdealv1

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"sync"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	xdealv1files "github.com/action-state-group/actionstate/deal/go/dealprofile/x-deal-v1"
)

// vocabulary is every member name the v0 and v1 record schemas hold.
var vocabulary = sync.OnceValue(func() map[string]bool {
	names := map[string]bool{}
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) { //nolint:antislop // it walks a JSON schema, which holds any JSON value
		case map[string]any:
			if p, ok := x["properties"].(map[string]any); ok {
				for n := range p {
					names[n] = true
				}
			}
			for _, c := range x {
				walk(c)
			}
		case []any:
			for _, c := range x {
				walk(c)
			}
		}
	}
	for _, raw := range [][]byte{dealprofile.ProfileSchema(), xdealv1files.Schema} {
		var doc any
		if json.Unmarshal(raw, &doc) == nil {
			walk(doc)
		}
	}
	return names
})

// decoderRefused is the whole of what encoding/json says of a member it does
// not know.
var decoderRefused = regexp.MustCompile(`^json: unknown field ("(?:[^"\\]|\\.)*")$`)

// undecoded is the member name the strict decoder's error err names, "" for
// any other error. Only the decoder's own error is read: other messages carry
// the sender's text.
func undecoded(err error) string {
	for errors.Unwrap(err) != nil {
		err = errors.Unwrap(err)
	}
	if m := decoderRefused.FindStringSubmatch(err.Error()); m != nil {
		if name, err := strconv.Unquote(m[1]); err == nil {
			return name
		}
	}
	return ""
}

// unknownMembers are the members of the record raw, which failed the schema
// stage, that are its only fault: each is refused and held by no schema of
// this version, and without them the record passes every check. Nil otherwise.
// Taking them out and checking again, not reading the error tree, keeps a oneOf
// branch's failures, and a known member in the wrong place, from deciding.
func unknownMembers(raw []byte) []string {
	names, _ := withoutUnknownMembers(raw)
	return names
}

// withoutUnknownMembers is unknownMembers with the record they were taken out
// of, which passes every check; nil and nil where they are not its only fault.
func withoutUnknownMembers(raw []byte) ([]string, []byte) {
	// The decoder names one member a round: more members than this is no newer
	// version's record.
	const most = 64
	var found []string
	for len(found) <= most {
		doc, cur, err := decode(raw)
		if err != nil {
			return nil, nil
		}
		if err = check(doc, cur); err == nil {
			slices.Sort(found)
			return slices.Compact(found), cur
		}
		var se *StageError
		if !errors.As(err, &se) {
			return nil, nil
		}
		d := json.NewDecoder(bytes.NewReader(cur))
		d.UseNumber()
		var v any
		if d.Decode(&v) != nil {
			return nil, nil
		}
		before := len(found)
		// A schema says where the member is, so only that one goes: the same
		// name elsewhere may be a fault of its own.
		for _, path := range se.Refused {
			if name := path[len(path)-1]; !vocabulary()[name] && without(v, path) {
				found = append(found, name)
			}
		}
		// The strict decoder gives only the name, and runs before the typed v0
		// schemas: a name held twice could take a bad value out with it, so it
		// keeps the old words.
		if name := se.Undecoded; name != "" && !vocabulary()[name] && takeOne(v, name) {
			found = append(found, name)
		}
		if len(found) == before {
			return nil, nil
		}
		if raw, err = json.Marshal(v); err != nil {
			return nil, nil
		}
	}
	return nil, nil
}

// without takes the member at path out of v; false when there is none.
func without(v any, path []string) bool {
	for _, step := range path[:len(path)-1] {
		switch x := v.(type) { //nolint:antislop // it walks an arbitrary record JSON: a member of an unknown version may sit anywhere
		case map[string]any:
			v = x[step]
		case []any:
			i, err := strconv.Atoi(step)
			if err != nil || i < 0 || i >= len(x) {
				return false
			}
			v = x[i]
		default:
			return false
		}
	}
	m, _ := v.(map[string]any)
	name := path[len(path)-1]
	_, ok := m[name]
	delete(m, name)
	return ok
}

// takeOne takes the named member out of v when exactly one object holds it.
func takeOne(v any, name string) bool {
	holders := holding(v, name)
	if len(holders) != 1 {
		return false
	}
	delete(holders[0], name)
	return true
}

// holding are the objects of v that hold the named member.
func holding(v any, name string) []map[string]any {
	var out []map[string]any
	switch x := v.(type) { //nolint:antislop // it walks an arbitrary record JSON: a member of an unknown version may sit anywhere
	case map[string]any:
		if _, ok := x[name]; ok {
			out = append(out, x)
		}
		for _, c := range x {
			out = append(out, holding(c, name)...)
		}
	case []any:
		for _, c := range x {
			out = append(out, holding(c, name)...)
		}
	}
	return out
}
