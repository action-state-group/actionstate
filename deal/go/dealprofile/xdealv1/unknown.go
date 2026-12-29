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
		switch x := v.(type) {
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

// decoderRefused is what the strict decoder says of a member it does not know.
var decoderRefused = regexp.MustCompile(`unknown field ("(?:[^"\\]|\\.)*")`)

// unknownMembers are the members of the record raw, which failed the schema
// stage, that are its only fault: each is refused and held by no schema of
// this version, and without them the record passes every check. Nil otherwise.
// Taking them out and checking again, not reading the error tree, keeps a oneOf
// branch's failures, and a known member in the wrong place, from deciding.
func unknownMembers(raw []byte) []string {
	const rounds = 8
	var found []string
	for range rounds {
		doc, cur, err := decode(raw)
		if err != nil {
			return nil
		}
		if err = check(doc, cur); err == nil {
			slices.Sort(found)
			return slices.Compact(found)
		}
		var se *StageError
		if !errors.As(err, &se) {
			return nil
		}
		refused := slices.Clone(se.Refused)
		if m := decoderRefused.FindStringSubmatch(se.Detail); m != nil {
			if n, err := strconv.Unquote(m[1]); err == nil {
				refused = append(refused, n)
			}
		}
		refused = slices.DeleteFunc(refused, func(n string) bool { return vocabulary()[n] })
		if len(refused) == 0 {
			return nil
		}
		found = append(found, refused...)
		d := json.NewDecoder(bytes.NewReader(cur))
		d.UseNumber()
		var v any
		if d.Decode(&v) != nil {
			return nil
		}
		without(v, refused)
		if raw, err = json.Marshal(v); err != nil {
			return nil
		}
	}
	return nil
}

// without takes the named members out of every object of v.
func without(v any, names []string) {
	switch x := v.(type) {
	case map[string]any:
		for _, n := range names {
			delete(x, n)
		}
		for _, c := range x {
			without(c, names)
		}
	case []any:
		for _, c := range x {
			without(c, names)
		}
	}
}
