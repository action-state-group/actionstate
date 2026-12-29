package rowstatus

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fixedRefusals pins what ParseInput accepts and refuses, and in which words
// (actionstate#4053). The expected values were written by actionstate/v0.51.0:
// set PIN_PRINT=1 to print what this code says.
func pin(t *testing.T, name, got string) {
	t.Helper()
	if os.Getenv("PIN_PRINT") != "" {
		fmt.Printf("PIN\t%q: %q,\n", name, got)
	}
	assert.Equal(t, fixedRefusals[name], got, name)
}

func TestFixedRefusalsOfParseInput(t *testing.T) {
	for _, raw := range []string{
		`{}`, `[]`, `null`, `1`, `"x"`, ``, `{`, `{} {}`, `{}]`,
		`{"at":null}`, `{"row":null}`, `{"parties":null}`, `{"parties":[null]}`, `{"parties":{}}`, `{"parties":[1]}`,
		`{"At":"x"}`, `{"at":"x","at":"y"}`, `{"nope":1}`, `{"at":1}`, `{"at":{"x":1}}`, `{"at":[]}`,
		`{"row":{"id":"a","id":"b"}}`, `{"row":{"ID":"a"}}`, `{"row":{"nope":1}}`, `{"row":[]}`, `{"row":{"id":null}}`,
		`{"statements":[{"nope":1}]}`, `{"statements":[null]}`, `{"statements":null}`, `{"statements":{}}`, `{"statements":[{"by":"a","by":"a"}]}`,
		`{"named":{"x":{"latest":"t"}}}`, `{"named":{"x":{"nope":1}}}`, `{"named":{"x":null}}`, `{"named":null}`, `{"named":[]}`, `{"named":{"x":{},"x":{}}}`,
		`{"at":"x","zzz":1,"at":"y"}`, `{"zzz":{"a":1,"a":2}}`, `{"row":{"zzz":1},"at":1}`,
		`{"at":"x"}`, `{"row":{}}`, `{"parties":["a","b"],"row":{},"at":"2026-11-02T00:00:00Z"}`,
	} {
		_, err := ParseInput([]byte(raw))
		pin(t, raw, fmt.Sprint(err))
	}
}

// declared is the shape of the type name as rowstatus.go declares it, read
// from the source so that the table ParseInput walks is held to it.
func declared(t *testing.T, name string) *shape {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "rowstatus.go", nil, 0)
	require.NoError(t, err)
	types := map[string]ast.Expr{}
	ast.Inspect(file, func(n ast.Node) bool {
		if spec, ok := n.(*ast.TypeSpec); ok {
			types[spec.Name.Name] = spec.Type
		}
		return true
	})
	var of func(expr ast.Expr) *shape
	of = func(expr ast.Expr) *shape {
		switch x := expr.(type) {
		case *ast.StarExpr:
			s := of(x.X)
			s.optional = true
			return s
		case *ast.ArrayType:
			return &shape{element: of(x.Elt)}
		case *ast.MapType:
			return &shape{values: of(x.Value)}
		case *ast.StructType:
			s := &shape{members: map[string]*shape{}}
			for _, f := range x.Fields.List {
				require.NotNil(t, f.Tag, "every member is named by its tag")
				_, tag, ok := strings.Cut(f.Tag.Value, `json:"`)
				require.True(t, ok, f.Tag.Value)
				member, _, _ := strings.Cut(tag, `"`)
				member, _, _ = strings.Cut(member, ",")
				s.members[member] = of(f.Type)
			}
			return s
		case *ast.Ident:
			if decl, ok := types[x.Name]; ok {
				return of(decl)
			}
			return &shape{}
		}
		t.Fatalf("a member of a form the table has no shape for: %v", expr)
		return nil
	}
	require.Contains(t, types, name)
	return of(types[name])
}

// The member table ParseInput walks is Input's own types.
func TestInputShapeIsInput(t *testing.T) {
	assert.Equal(t, declared(t, "Input"), inputShape)
}

// Every member of every type ParseInput reads, met under its own name, under
// another case, twice and as null: the walk's answer for each.
func TestFixedRefusalsOfEveryMember(t *testing.T) {
	input := declared(t, "Input")
	var paths []string
	var walk func(s *shape, at string)
	walk = func(s *shape, at string) {
		for s.element != nil || s.values != nil {
			if s.element != nil {
				s = s.element
			} else {
				s = s.values
			}
		}
		for name, member := range s.members {
			paths = append(paths, at+name)
			walk(member, at+name+"/")
		}
	}
	walk(input, "")
	slices.Sort(paths)

	for _, path := range paths {
		names := strings.Split(path, "/")
		for _, form := range []string{"null", "number", "object", "array", "upper", "twice"} {
			_, err := ParseInput([]byte(nest(input, names, form)))
			pin(t, path+" "+form, fmt.Sprint(err))
		}
	}
}

// nest is the input holding one member at the path names, in the shape s has.
func nest(s *shape, names []string, form string) string {
	switch {
	case s.element != nil:
		return "[" + nest(s.element, names, form) + "]"
	case s.values != nil:
		return `{"k":` + nest(s.values, names, form) + "}"
	}
	member := func(name, value string) string {
		key, _ := json.Marshal(name)
		return string(key) + ":" + value
	}
	if len(names) > 1 {
		return "{" + member(names[0], nest(s.members[names[0]], names[1:], form)) + "}"
	}
	value := map[string]string{"null": "null", "number": "7", "object": "{}", "array": "[]", "upper": "null", "twice": "null"}[form]
	switch form {
	case "upper":
		return "{" + member(strings.ToUpper(names[0]), value) + "}"
	case "twice":
		return "{" + member(names[0], value) + "," + member(names[0], value) + "}"
	}
	return "{" + member(names[0], value) + "}"
}

var fixedRefusals = map[string]string{
	"{}":                                    "<nil>",
	"[]":                                    "rowstatus: invalid input: json: cannot unmarshal array into Go value of type rowstatus.Input",
	"null":                                  "rowstatus: invalid input: null where a value is required",
	"1":                                     "rowstatus: invalid input: json: cannot unmarshal number into Go value of type rowstatus.Input",
	"\"x\"":                                 "rowstatus: invalid input: json: cannot unmarshal string into Go value of type rowstatus.Input",
	"":                                      "rowstatus: invalid input: EOF",
	"{":                                     "rowstatus: invalid input: unexpected end of JSON input",
	"{} {}":                                 "rowstatus: invalid input: trailing data",
	"{}]":                                   "rowstatus: invalid input: trailing data",
	"{\"at\":null}":                         "rowstatus: invalid input: null where a value is required",
	"{\"row\":null}":                        "rowstatus: invalid input: null where a value is required",
	"{\"parties\":null}":                    "rowstatus: invalid input: null where a value is required",
	"{\"parties\":[null]}":                  "rowstatus: invalid input: null where a value is required",
	"{\"parties\":{}}":                      "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.parties of type []string",
	"{\"parties\":[1]}":                     "rowstatus: invalid input: json: cannot unmarshal number into Input.parties.0 of type string",
	"{\"At\":\"x\"}":                        "rowstatus: invalid input: unknown member \"At\"",
	"{\"at\":\"x\",\"at\":\"y\"}":           "rowstatus: invalid input: member \"at\" repeated",
	"{\"nope\":1}":                          "rowstatus: invalid input: unknown member \"nope\"",
	"{\"at\":1}":                            "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.at of type string",
	"{\"at\":{\"x\":1}}":                    "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.at of type string",
	"{\"at\":[]}":                           "rowstatus: invalid input: json: cannot unmarshal array into Go struct field Input.at of type string",
	"{\"row\":{\"id\":\"a\",\"id\":\"b\"}}": "rowstatus: invalid input: member \"id\" repeated",
	"{\"row\":{\"ID\":\"a\"}}":              "rowstatus: invalid input: unknown member \"ID\"",
	"{\"row\":{\"nope\":1}}":                "rowstatus: invalid input: unknown member \"nope\"",
	"{\"row\":[]}":                          "rowstatus: invalid input: json: cannot unmarshal array into Go struct field Input.row of type rowstatus.Row",
	"{\"row\":{\"id\":null}}":               "rowstatus: invalid input: null where a value is required",
	"{\"statements\":[{\"nope\":1}]}":       "rowstatus: invalid input: unknown member \"nope\"",
	"{\"statements\":[null]}":               "rowstatus: invalid input: null where a value is required",
	"{\"statements\":null}":                 "rowstatus: invalid input: null where a value is required",
	"{\"statements\":{}}":                   "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.statements of type []rowstatus.Statement",
	"{\"statements\":[{\"by\":\"a\",\"by\":\"a\"}]}": "rowstatus: invalid input: unknown member \"by\"",
	"{\"named\":{\"x\":{\"latest\":\"t\"}}}":         "<nil>",
	"{\"named\":{\"x\":{\"nope\":1}}}":               "rowstatus: invalid input: unknown member \"nope\"",
	"{\"named\":{\"x\":null}}":                       "rowstatus: invalid input: null where a value is required",
	"{\"named\":null}":                               "rowstatus: invalid input: null where a value is required",
	"{\"named\":[]}":                                 "rowstatus: invalid input: json: cannot unmarshal array into Go struct field Input.named of type map[string]rowstatus.Named",
	"{\"named\":{\"x\":{},\"x\":{}}}":                "rowstatus: invalid input: member \"x\" repeated",
	"{\"at\":\"x\",\"zzz\":1,\"at\":\"y\"}":          "rowstatus: invalid input: unknown member \"zzz\"",
	"{\"zzz\":{\"a\":1,\"a\":2}}":                    "rowstatus: invalid input: unknown member \"zzz\"",
	"{\"row\":{\"zzz\":1},\"at\":1}":                 "rowstatus: invalid input: unknown member \"zzz\"",
	"{\"at\":\"x\"}":                                 "<nil>",
	"{\"row\":{}}":                                   "<nil>",
	"{\"parties\":[\"a\",\"b\"],\"row\":{},\"at\":\"2026-11-02T00:00:00Z\"}": "<nil>",
	"at null":                          "rowstatus: invalid input: null where a value is required",
	"at number":                        "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.at of type string",
	"at object":                        "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.at of type string",
	"at array":                         "rowstatus: invalid input: json: cannot unmarshal array into Go struct field Input.at of type string",
	"at upper":                         "rowstatus: invalid input: unknown member \"AT\"",
	"at twice":                         "rowstatus: invalid input: null where a value is required",
	"check null":                       "rowstatus: invalid input: null where a value is required",
	"check number":                     "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.check of type string",
	"check object":                     "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.check of type string",
	"check array":                      "rowstatus: invalid input: json: cannot unmarshal array into Go struct field Input.check of type string",
	"check upper":                      "rowstatus: invalid input: unknown member \"CHECK\"",
	"check twice":                      "rowstatus: invalid input: null where a value is required",
	"conflicting_final_rulings null":   "rowstatus: invalid input: null where a value is required",
	"conflicting_final_rulings number": "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.conflicting_final_rulings of type bool",
	"conflicting_final_rulings object": "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.conflicting_final_rulings of type bool",
	"conflicting_final_rulings array":  "rowstatus: invalid input: json: cannot unmarshal array into Go struct field Input.conflicting_final_rulings of type bool",
	"conflicting_final_rulings upper":  "rowstatus: invalid input: unknown member \"CONFLICTING_FINAL_RULINGS\"",
	"conflicting_final_rulings twice":  "rowstatus: invalid input: null where a value is required",
	"disputes null":                    "rowstatus: invalid input: null where a value is required",
	"disputes number":                  "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.disputes of type []rowstatus.Dispute",
	"disputes object":                  "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.disputes of type []rowstatus.Dispute",
	"disputes array":                   "<nil>",
	"disputes upper":                   "rowstatus: invalid input: unknown member \"DISPUTES\"",
	"disputes twice":                   "rowstatus: invalid input: null where a value is required",
	"disputes/seen_in_time null":       "rowstatus: invalid input: null where a value is required",
	"disputes/seen_in_time number":     "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.disputes.0.seen_in_time of type bool",
	"disputes/seen_in_time object":     "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.disputes.0.seen_in_time of type bool",
	"disputes/seen_in_time array":      "rowstatus: invalid input: json: cannot unmarshal array into Go struct field Input.disputes.0.seen_in_time of type bool",
	"disputes/seen_in_time upper":      "rowstatus: invalid input: unknown member \"SEEN_IN_TIME\"",
	"disputes/seen_in_time twice":      "rowstatus: invalid input: null where a value is required",
	"disputes/side null":               "rowstatus: invalid input: null where a value is required",
	"disputes/side number":             "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.disputes.0.side of type string",
	"disputes/side object":             "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.disputes.0.side of type string",
	"disputes/side array":              "rowstatus: invalid input: json: cannot unmarshal array into Go struct field Input.disputes.0.side of type string",
	"disputes/side upper":              "rowstatus: invalid input: unknown member \"SIDE\"",
	"disputes/side twice":              "rowstatus: invalid input: null where a value is required",
	"disputes/time null":               "<nil>",
	"disputes/time number":             "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.disputes.0.time of type string",
	"disputes/time object":             "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.disputes.0.time of type string",
	"disputes/time array":              "rowstatus: invalid input: json: cannot unmarshal array into Go struct field Input.disputes.0.time of type string",
	"disputes/time upper":              "rowstatus: invalid input: unknown member \"TIME\"",
	"disputes/time twice":              "rowstatus: invalid input: member \"time\" repeated",
	"named null":                       "rowstatus: invalid input: null where a value is required",
	"named number":                     "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.named of type map[string]rowstatus.Named",
	"named object":                     "<nil>",
	"named array":                      "rowstatus: invalid input: json: cannot unmarshal array into Go struct field Input.named of type map[string]rowstatus.Named",
	"named upper":                      "rowstatus: invalid input: unknown member \"NAMED\"",
	"named twice":                      "rowstatus: invalid input: null where a value is required",
	"named/latest null":                "rowstatus: invalid input: null where a value is required",
	"named/latest number":              "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.named.k.latest of type string",
	"named/latest object":              "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.named.k.latest of type string",
	"named/latest array":               "rowstatus: invalid input: json: cannot unmarshal array into Go struct field Input.named.k.latest of type string",
	"named/latest upper":               "rowstatus: invalid input: unknown member \"LATEST\"",
	"named/latest twice":               "rowstatus: invalid input: null where a value is required",
	"named/time null":                  "<nil>",
	"named/time number":                "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.named.k.time of type string",
	"named/time object":                "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.named.k.time of type string",
	"named/time array":                 "rowstatus: invalid input: json: cannot unmarshal array into Go struct field Input.named.k.time of type string",
	"named/time upper":                 "rowstatus: invalid input: unknown member \"TIME\"",
	"named/time twice":                 "rowstatus: invalid input: member \"time\" repeated",
	"no_concession null":               "rowstatus: invalid input: null where a value is required",
	"no_concession number":             "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.no_concession of type bool",
	"no_concession object":             "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.no_concession of type bool",
	"no_concession array":              "rowstatus: invalid input: json: cannot unmarshal array into Go struct field Input.no_concession of type bool",
	"no_concession upper":              "rowstatus: invalid input: unknown member \"NO_CONCESSION\"",
	"no_concession twice":              "rowstatus: invalid input: null where a value is required",
	"parties null":                     "rowstatus: invalid input: null where a value is required",
	"parties number":                   "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.parties of type []string",
	"parties object":                   "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.parties of type []string",
	"parties array":                    "<nil>",
	"parties upper":                    "rowstatus: invalid input: unknown member \"PARTIES\"",
	"parties twice":                    "rowstatus: invalid input: null where a value is required",
	"remedies null":                    "rowstatus: invalid input: null where a value is required",
	"remedies number":                  "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.remedies of type []rowstatus.Remedy",
	"remedies object":                  "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.remedies of type []rowstatus.Remedy",
	"remedies array":                   "<nil>",
	"remedies upper":                   "rowstatus: invalid input: unknown member \"REMEDIES\"",
	"remedies twice":                   "rowstatus: invalid input: null where a value is required",
	"remedies/time null":               "<nil>",
	"remedies/time number":             "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.remedies.0.time of type string",
	"remedies/time object":             "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.remedies.0.time of type string",
	"remedies/time array":              "rowstatus: invalid input: json: cannot unmarshal array into Go struct field Input.remedies.0.time of type string",
	"remedies/time upper":              "rowstatus: invalid input: unknown member \"TIME\"",
	"remedies/time twice":              "rowstatus: invalid input: member \"time\" repeated",
	"row null":                         "rowstatus: invalid input: null where a value is required",
	"row number":                       "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.row of type rowstatus.Row",
	"row object":                       "<nil>",
	"row array":                        "rowstatus: invalid input: json: cannot unmarshal array into Go struct field Input.row of type rowstatus.Row",
	"row upper":                        "rowstatus: invalid input: unknown member \"ROW\"",
	"row twice":                        "rowstatus: invalid input: null where a value is required",
	"row/due null":                     "rowstatus: invalid input: null where a value is required",
	"row/due number":                   "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.row.due of type rowstatus.Date",
	"row/due object":                   "<nil>",
	"row/due array":                    "rowstatus: invalid input: json: cannot unmarshal array into Go struct field Input.row.due of type rowstatus.Date",
	"row/due upper":                    "rowstatus: invalid input: unknown member \"DUE\"",
	"row/due twice":                    "rowstatus: invalid input: null where a value is required",
	"row/due/after null":               "rowstatus: invalid input: null where a value is required",
	"row/due/after number":             "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.row.due.after of type string",
	"row/due/after object":             "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.row.due.after of type string",
	"row/due/after array":              "rowstatus: invalid input: json: cannot unmarshal array into Go struct field Input.row.due.after of type string",
	"row/due/after upper":              "rowstatus: invalid input: unknown member \"AFTER\"",
	"row/due/after twice":              "rowstatus: invalid input: null where a value is required",
	"row/due/at null":                  "<nil>",
	"row/due/at number":                "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.row.due.at of type string",
	"row/due/at object":                "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.row.due.at of type string",
	"row/due/at array":                 "rowstatus: invalid input: json: cannot unmarshal array into Go struct field Input.row.due.at of type string",
	"row/due/at upper":                 "rowstatus: invalid input: unknown member \"AT\"",
	"row/due/at twice":                 "rowstatus: invalid input: member \"at\" repeated",
	"row/due/seconds null":             "rowstatus: invalid input: null where a value is required",
	"row/due/seconds number":           "<nil>",
	"row/due/seconds object":           "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.row.due.seconds of type int64",
	"row/due/seconds array":            "rowstatus: invalid input: json: cannot unmarshal array into Go struct field Input.row.due.seconds of type int64",
	"row/due/seconds upper":            "rowstatus: invalid input: unknown member \"SECONDS\"",
	"row/due/seconds twice":            "rowstatus: invalid input: null where a value is required",
	"row/id null":                      "rowstatus: invalid input: null where a value is required",
	"row/id number":                    "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.row.id of type string",
	"row/id object":                    "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.row.id of type string",
	"row/id array":                     "rowstatus: invalid input: json: cannot unmarshal array into Go struct field Input.row.id of type string",
	"row/id upper":                     "rowstatus: invalid input: unknown member \"ID\"",
	"row/id twice":                     "rowstatus: invalid input: null where a value is required",
	"row/owed_by null":                 "rowstatus: invalid input: null where a value is required",
	"row/owed_by number":               "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.row.owed_by of type string",
	"row/owed_by object":               "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.row.owed_by of type string",
	"row/owed_by array":                "rowstatus: invalid input: json: cannot unmarshal array into Go struct field Input.row.owed_by of type string",
	"row/owed_by upper":                "rowstatus: invalid input: unknown member \"OWED_BY\"",
	"row/owed_by twice":                "rowstatus: invalid input: null where a value is required",
	"row/recomputed null":              "rowstatus: invalid input: null where a value is required",
	"row/recomputed number":            "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.row.recomputed of type bool",
	"row/recomputed object":            "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.row.recomputed of type bool",
	"row/recomputed array":             "rowstatus: invalid input: json: cannot unmarshal array into Go struct field Input.row.recomputed of type bool",
	"row/recomputed upper":             "rowstatus: invalid input: unknown member \"RECOMPUTED\"",
	"row/recomputed twice":             "rowstatus: invalid input: null where a value is required",
	"row/window_end null":              "rowstatus: invalid input: null where a value is required",
	"row/window_end number":            "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.row.window_end of type rowstatus.Date",
	"row/window_end object":            "<nil>",
	"row/window_end array":             "rowstatus: invalid input: json: cannot unmarshal array into Go struct field Input.row.window_end of type rowstatus.Date",
	"row/window_end upper":             "rowstatus: invalid input: unknown member \"WINDOW_END\"",
	"row/window_end twice":             "rowstatus: invalid input: null where a value is required",
	"row/window_end/after null":        "rowstatus: invalid input: null where a value is required",
	"row/window_end/after number":      "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.row.window_end.after of type string",
	"row/window_end/after object":      "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.row.window_end.after of type string",
	"row/window_end/after array":       "rowstatus: invalid input: json: cannot unmarshal array into Go struct field Input.row.window_end.after of type string",
	"row/window_end/after upper":       "rowstatus: invalid input: unknown member \"AFTER\"",
	"row/window_end/after twice":       "rowstatus: invalid input: null where a value is required",
	"row/window_end/at null":           "<nil>",
	"row/window_end/at number":         "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.row.window_end.at of type string",
	"row/window_end/at object":         "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.row.window_end.at of type string",
	"row/window_end/at array":          "rowstatus: invalid input: json: cannot unmarshal array into Go struct field Input.row.window_end.at of type string",
	"row/window_end/at upper":          "rowstatus: invalid input: unknown member \"AT\"",
	"row/window_end/at twice":          "rowstatus: invalid input: member \"at\" repeated",
	"row/window_end/seconds null":      "rowstatus: invalid input: null where a value is required",
	"row/window_end/seconds number":    "<nil>",
	"row/window_end/seconds object":    "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.row.window_end.seconds of type int64",
	"row/window_end/seconds array":     "rowstatus: invalid input: json: cannot unmarshal array into Go struct field Input.row.window_end.seconds of type int64",
	"row/window_end/seconds upper":     "rowstatus: invalid input: unknown member \"SECONDS\"",
	"row/window_end/seconds twice":     "rowstatus: invalid input: null where a value is required",
	"rulings null":                     "rowstatus: invalid input: null where a value is required",
	"rulings number":                   "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.rulings of type []rowstatus.Ruling",
	"rulings object":                   "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.rulings of type []rowstatus.Ruling",
	"rulings array":                    "<nil>",
	"rulings upper":                    "rowstatus: invalid input: unknown member \"RULINGS\"",
	"rulings twice":                    "rowstatus: invalid input: null where a value is required",
	"rulings/final null":               "rowstatus: invalid input: null where a value is required",
	"rulings/final number":             "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.rulings.0.final of type bool",
	"rulings/final object":             "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.rulings.0.final of type bool",
	"rulings/final array":              "rowstatus: invalid input: json: cannot unmarshal array into Go struct field Input.rulings.0.final of type bool",
	"rulings/final upper":              "rowstatus: invalid input: unknown member \"FINAL\"",
	"rulings/final twice":              "rowstatus: invalid input: null where a value is required",
	"rulings/remedy_due null":          "<nil>",
	"rulings/remedy_due number":        "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.rulings.0.remedy_due of type string",
	"rulings/remedy_due object":        "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.rulings.0.remedy_due of type string",
	"rulings/remedy_due array":         "rowstatus: invalid input: json: cannot unmarshal array into Go struct field Input.rulings.0.remedy_due of type string",
	"rulings/remedy_due upper":         "rowstatus: invalid input: unknown member \"REMEDY_DUE\"",
	"rulings/remedy_due twice":         "rowstatus: invalid input: member \"remedy_due\" repeated",
	"rulings/time null":                "<nil>",
	"rulings/time number":              "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.rulings.0.time of type string",
	"rulings/time object":              "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.rulings.0.time of type string",
	"rulings/time array":               "rowstatus: invalid input: json: cannot unmarshal array into Go struct field Input.rulings.0.time of type string",
	"rulings/time upper":               "rowstatus: invalid input: unknown member \"TIME\"",
	"rulings/time twice":               "rowstatus: invalid input: member \"time\" repeated",
	"rulings/value null":               "rowstatus: invalid input: null where a value is required",
	"rulings/value number":             "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.rulings.0.value of type string",
	"rulings/value object":             "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.rulings.0.value of type string",
	"rulings/value array":              "rowstatus: invalid input: json: cannot unmarshal array into Go struct field Input.rulings.0.value of type string",
	"rulings/value upper":              "rowstatus: invalid input: unknown member \"VALUE\"",
	"rulings/value twice":              "rowstatus: invalid input: null where a value is required",
	"statements null":                  "rowstatus: invalid input: null where a value is required",
	"statements number":                "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.statements of type []rowstatus.Statement",
	"statements object":                "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.statements of type []rowstatus.Statement",
	"statements array":                 "<nil>",
	"statements upper":                 "rowstatus: invalid input: unknown member \"STATEMENTS\"",
	"statements twice":                 "rowstatus: invalid input: null where a value is required",
	"statements/side null":             "rowstatus: invalid input: null where a value is required",
	"statements/side number":           "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.statements.0.side of type string",
	"statements/side object":           "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.statements.0.side of type string",
	"statements/side array":            "rowstatus: invalid input: json: cannot unmarshal array into Go struct field Input.statements.0.side of type string",
	"statements/side upper":            "rowstatus: invalid input: unknown member \"SIDE\"",
	"statements/side twice":            "rowstatus: invalid input: null where a value is required",
	"statements/time null":             "<nil>",
	"statements/time number":           "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.statements.0.time of type string",
	"statements/time object":           "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.statements.0.time of type string",
	"statements/time array":            "rowstatus: invalid input: json: cannot unmarshal array into Go struct field Input.statements.0.time of type string",
	"statements/time upper":            "rowstatus: invalid input: unknown member \"TIME\"",
	"statements/time twice":            "rowstatus: invalid input: member \"time\" repeated",
	"statements/value null":            "rowstatus: invalid input: null where a value is required",
	"statements/value number":          "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.statements.0.value of type string",
	"statements/value object":          "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.statements.0.value of type string",
	"statements/value array":           "rowstatus: invalid input: json: cannot unmarshal array into Go struct field Input.statements.0.value of type string",
	"statements/value upper":           "rowstatus: invalid input: unknown member \"VALUE\"",
	"statements/value twice":           "rowstatus: invalid input: null where a value is required",
	"withdrawals null":                 "rowstatus: invalid input: null where a value is required",
	"withdrawals number":               "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.withdrawals of type []rowstatus.Withdrawal",
	"withdrawals object":               "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.withdrawals of type []rowstatus.Withdrawal",
	"withdrawals array":                "<nil>",
	"withdrawals upper":                "rowstatus: invalid input: unknown member \"WITHDRAWALS\"",
	"withdrawals twice":                "rowstatus: invalid input: null where a value is required",
	"withdrawals/side null":            "rowstatus: invalid input: null where a value is required",
	"withdrawals/side number":          "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.withdrawals.0.side of type string",
	"withdrawals/side object":          "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.withdrawals.0.side of type string",
	"withdrawals/side array":           "rowstatus: invalid input: json: cannot unmarshal array into Go struct field Input.withdrawals.0.side of type string",
	"withdrawals/side upper":           "rowstatus: invalid input: unknown member \"SIDE\"",
	"withdrawals/side twice":           "rowstatus: invalid input: null where a value is required",
	"withdrawals/time null":            "<nil>",
	"withdrawals/time number":          "rowstatus: invalid input: json: cannot unmarshal number into Go struct field Input.withdrawals.0.time of type string",
	"withdrawals/time object":          "rowstatus: invalid input: json: cannot unmarshal object into Go struct field Input.withdrawals.0.time of type string",
	"withdrawals/time array":           "rowstatus: invalid input: json: cannot unmarshal array into Go struct field Input.withdrawals.0.time of type string",
	"withdrawals/time upper":           "rowstatus: invalid input: unknown member \"TIME\"",
	"withdrawals/time twice":           "rowstatus: invalid input: member \"time\" repeated",
}
