package canon_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/engine/go/canon"
	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"gopkg.in/yaml.v3"
)

func nestedArrayValue(depth int) canon.Value {
	v := canon.Int(1)
	for range depth {
		v = canon.Arr([]canon.Value{v})
	}
	return v
}

func nestedArrayAny(depth int) any {
	var v any = json.Number("1")
	for range depth {
		v = []any{v}
	}
	return v
}

func nestedObjectValue(depth int) canon.Value {
	v := canon.Int(1)
	for range depth {
		v = canon.Obj(canon.M("a", v))
	}
	return v
}

func nestedObjectAny(depth int) any {
	var v any = json.Number("1")
	for range depth {
		v = map[string]any{"a": v}
	}
	return v
}

// TestPinCanonJCSAndDigest pins every JCS/Digest behavior of engine/go/canon
// on main: escaping, UTF-16 key order, safe/unsafe integer bounds, duplicate
// keys, error precedence, empty containers, and deep nesting.
func TestPinCanonJCSAndDigest(t *testing.T) {
	t.Run("scalars and empty containers", func(t *testing.T) {
		cases := []struct {
			name string
			val  canon.Value
			want string
		}{
			{"zero value is empty string", canon.Value{}, `""`},
			{"empty string", canon.Str(""), `""`},
			{"null", canon.Null(), `null`},
			{"bool true", canon.Bool(true), `true`},
			{"bool false", canon.Bool(false), `false`},
			{"int zero", canon.Int(0), `0`},
			{"int negative", canon.Int(-42), `-42`},
			{"max safe int", canon.Int(9007199254740991), `9007199254740991`},
			{"min safe int", canon.Int(-9007199254740991), `-9007199254740991`},
			{"nil array", canon.Arr(nil), `[]`},
			{"empty array", canon.Arr([]canon.Value{}), `[]`},
			{"nil strs", canon.Strs(nil), `[]`},
			{"strs", canon.Strs([]string{"b", "a"}), `["b","a"]`},
			{"empty obj", canon.Obj(), `{}`},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				got, err := canon.JCS(tc.val)
				if err != nil {
					t.Fatalf("JCS(%s): %v", tc.name, err)
				}
				if got != tc.want {
					t.Fatalf("JCS(%s) = %q, want %q", tc.name, got, tc.want)
				}
				d, err := canon.Digest(tc.val)
				if err != nil {
					t.Fatalf("Digest(%s): %v", tc.name, err)
				}
				sum := sha256.Sum256([]byte(tc.want))
				if wantD := hex.EncodeToString(sum[:]); d != wantD {
					t.Fatalf("Digest(%s) = %s, want %s", tc.name, d, wantD)
				}
			})
		}
	})

	t.Run("string escapes and invalid utf8", func(t *testing.T) {
		var ctrl strings.Builder
		for r := rune(0); r < 0x20; r++ {
			ctrl.WriteRune(r)
		}
		ctrl.WriteString(`"\</>&` + "\x7f" + "é€😀\uE000\uFFFF")
		v := canon.Str(ctrl.String())
		got, err := canon.JCS(v)
		if err != nil {
			t.Fatal(err)
		}
		const wantCtrl = `"\u0000\u0001\u0002\u0003\u0004\u0005\u0006\u0007\b\t\n\u000b\f\r\u000e\u000f` +
			`\u0010\u0011\u0012\u0013\u0014\u0015\u0016\u0017\u0018\u0019\u001a\u001b\u001c\u001d\u001e\u001f` +
			`\"\\</>&` + "\x7f" + "é€😀\uE000\uFFFF" + `"`
		if got != wantCtrl {
			t.Fatalf("JCS control/unicode mismatch:\ngot:  %q\nwant: %q", got, wantCtrl)
		}
		// Invalid UTF-8 bytes and CESU-8 surrogates are mapped to U+FFFD via rune iteration.
		rawBad := "a\xff\xed\xa0\x80b"
		gotBad, err := canon.JCS(canon.Str(rawBad))
		if err != nil {
			t.Fatal(err)
		}
		const wantBad = "\"a\ufffd\ufffd\ufffd\ufffdb\""
		if gotBad != wantBad {
			t.Fatalf("unexpected invalid utf8 JCS: got %q want %q", gotBad, wantBad)
		}
	})

	t.Run("utf16 code unit key order", func(t *testing.T) {
		// RFC 8785 §3.2.3: BMP < 0xD800 < astral U+10000..U+10FFFF (surrogate pairs) < BMP 0xE000..0xFFFF.
		obj := canon.Obj(
			canon.M("\uFFFF", canon.Int(5)),
			canon.M("\uE000", canon.Int(4)),
			canon.M("\U0001F600", canon.Int(3)),
			canon.M("\uD7FF", canon.Int(2)),
			canon.M("a", canon.Int(1)),
		)
		got, err := canon.JCS(obj)
		if err != nil {
			t.Fatal(err)
		}
		want := "{\"a\":1,\"\uD7FF\":2,\"\U0001F600\":3,\"\uE000\":4,\"\uFFFF\":5}"
		if got != want {
			t.Fatalf("UTF-16 order mismatch:\ngot:  %q\nwant: %q", got, want)
		}
	})

	t.Run("unsafe integers outside safe range", func(t *testing.T) {
		for _, n := range []int64{9007199254740992, -9007199254740992, math.MaxInt64, math.MinInt64} {
			_, err := canon.JCS(canon.Int(n))
			if err == nil {
				t.Fatalf("JCS(Int(%d)) succeeded, want error", n)
			}
			want := "integer " + strconv.FormatInt(n, 10) + " outside the safe range"
			if err.Error() != want {
				t.Fatalf("JCS(Int(%d)) err = %q, want %q", n, err.Error(), want)
			}
			if _, derr := canon.Digest(canon.Int(n)); derr == nil || derr.Error() != want {
				t.Fatalf("Digest(Int(%d)) err = %v, want %q", n, derr, want)
			}
		}
	})

	t.Run("duplicate object keys and error precedence", func(t *testing.T) {
		dup := canon.Obj(canon.M("z", canon.Int(1)), canon.M("a", canon.Int(2)), canon.M("a", canon.Int(3)))
		_, err := canon.JCS(dup)
		if err == nil || err.Error() != `duplicate object key "a"` {
			t.Fatalf("duplicate key err = %v, want %q", err, `duplicate object key "a"`)
		}
		// Because canon sorts members first and checks each member in UTF-16 order:
		// key "a" unsafe int fires before key "b" duplicate; key "a" duplicate fires before key "z" unsafe int.
		unsafeFirst := canon.Obj(
			canon.M("b", canon.Int(1)),
			canon.M("a", canon.Int(9007199254740992)),
			canon.M("b", canon.Int(2)),
		)
		if _, err := canon.JCS(unsafeFirst); err == nil || err.Error() != "integer 9007199254740992 outside the safe range" {
			t.Fatalf("unsafeFirst err = %v", err)
		}
		dupFirst := canon.Obj(
			canon.M("z", canon.Int(9007199254740992)),
			canon.M("a", canon.Int(1)),
			canon.M("a", canon.Int(2)),
		)
		if _, err := canon.JCS(dupFirst); err == nil || err.Error() != `duplicate object key "a"` {
			t.Fatalf("dupFirst err = %v", err)
		}
	})
}

// TestPinCanonFromYAML pins FromYAML acceptance, refusal, and interaction with
// JCS on large integers, non-decimal ints, floats, timestamps, duplicate keys,
// aliases, and deep nesting.
func TestPinCanonFromYAML(t *testing.T) {
	parse := func(t *testing.T, doc string) yaml.Node {
		t.Helper()
		var n yaml.Node
		if err := yaml.Unmarshal([]byte(doc), &n); err != nil {
			t.Fatalf("yaml.Unmarshal(%q): %v", doc, err)
		}
		return n
	}

	t.Run("valid yaml documents", func(t *testing.T) {
		cases := []struct {
			name    string
			yamlDoc string
			wantJCS string
		}{
			{"scalars and mapping", "b: [1, true, false, null, ~, \"hi\"]\na: -0\n", `{"a":0,"b":[1,true,false,null,null,"hi"]}`},
			{"bool case variants", "t: True\nf: FALSE\n", `{"f":false,"t":true}`},
			{"max safe int", "n: 9007199254740991\n", `{"n":9007199254740991}`},
			{"min safe int", "n: -9007199254740991\n", `{"n":-9007199254740991}`},
			{"alias expansion", "x: &a [1, 2]\ny: *a\n", `{"x":[1,2],"y":[1,2]}`},
			{"quoted float stays string", "v: \"1.5\"\n", `{"v":"1.5"}`},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				n := parse(t, tc.yamlDoc)
				v, err := canon.FromYAML(&n)
				if err != nil {
					t.Fatalf("FromYAML: %v", err)
				}
				got, err := canon.JCS(v)
				if err != nil {
					t.Fatalf("JCS: %v", err)
				}
				if got != tc.wantJCS {
					t.Fatalf("got %s, want %s", got, tc.wantJCS)
				}
			})
		}
	})

	t.Run("fromYAML accepts unsafe int64 and duplicate keys then JCS refuses", func(t *testing.T) {
		for _, doc := range []string{"n: 9007199254740992\n", "n: -9007199254740992\n", "n: 9223372036854775807\n"} {
			n := parse(t, doc)
			v, err := canon.FromYAML(&n)
			if err != nil {
				t.Fatalf("FromYAML(%q) unexpected error: %v", doc, err)
			}
			if _, err := canon.JCS(v); err == nil || !strings.Contains(err.Error(), "outside the safe range") {
				t.Fatalf("JCS(%q) err = %v, want outside the safe range", doc, err)
			}
		}
		dupNode := parse(t, "a: 1\na: 2\n")
		v, err := canon.FromYAML(&dupNode)
		if err != nil {
			t.Fatalf("FromYAML(dup) unexpected error: %v", err)
		}
		if _, err := canon.JCS(v); err == nil || err.Error() != `duplicate object key "a"` {
			t.Fatalf("JCS(dup) err = %v, want duplicate object key", err)
		}
	})

	t.Run("fromYAML refusals", func(t *testing.T) {
		cases := []struct {
			name    string
			doc     string
			wantSub string
		}{
			{"empty document", "", "unsupported YAML node kind"},
			{"int64 overflow", "n: 9223372036854775808\n", "is not plain decimal"},
			{"hex int", "n: 0x10\n", "is not plain decimal"},
			{"octal int", "n: 0o10\n", "is not plain decimal"},
			{"underscore int", "n: 1_000\n", "is not plain decimal"},
			{"float", "n: 1.5\n", "in a digest-bearing field"},
			{"float dot zero", "n: 1.0\n", "in a digest-bearing field"},
			{"float inf", "n: .inf\n", "in a digest-bearing field"},
			{"float nan", "n: .nan\n", "in a digest-bearing field"},
			{"timestamp tag", "d: 2026-12-27\n", "unsupported scalar tag !!timestamp"},
			{"non-string key int", "1: a\n", "is not a string"},
			{"non-string key bool", "true: a\n", "is not a string"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				n := parse(t, tc.doc)
				_, err := canon.FromYAML(&n)
				if err == nil || !strings.Contains(err.Error(), tc.wantSub) {
					t.Fatalf("FromYAML(%s) err = %v, want substring %q", tc.name, err, tc.wantSub)
				}
			})
		}
		// DocumentNode with 0 content entries.
		emptyDoc := &yaml.Node{Kind: yaml.DocumentNode, Line: 1}
		if _, err := canon.FromYAML(emptyDoc); err == nil || !strings.Contains(err.Error(), "expected one document") {
			t.Fatalf("empty DocumentNode err = %v", err)
		}
	})
}

// TestPinCanonFromJSON pins FromJSON on large integers, -0, floats, duplicates,
// trailing data, invalid UTF-8, and unpaired UTF-16 surrogates.
func TestPinCanonFromJSON(t *testing.T) {
	t.Run("negative zero and safe bounds", func(t *testing.T) {
		for _, tc := range []struct {
			raw  string
			want string
		}{
			{`-0`, `0`},
			{`9007199254740991`, `9007199254740991`},
			{`-9007199254740991`, `-9007199254740991`},
			{`null`, `null`},
			{`true`, `true`},
			{`false`, `false`},
			{`[]`, `[]`},
			{`{}`, `{}`},
		} {
			v, err := canon.FromJSON([]byte(tc.raw))
			if err != nil {
				t.Fatalf("FromJSON(%s): %v", tc.raw, err)
			}
			got, err := canon.JCS(v)
			if err != nil {
				t.Fatalf("JCS(%s): %v", tc.raw, err)
			}
			if got != tc.want {
				t.Fatalf("FromJSON+JCS(%s) = %s, want %s", tc.raw, got, tc.want)
			}
		}
	})

	t.Run("fromJSON accepts unsafe int64 then JCS refuses", func(t *testing.T) {
		for _, raw := range []string{`9007199254740992`, `-9007199254740992`, `9223372036854775807`, `-9223372036854775808`} {
			v, err := canon.FromJSON([]byte(raw))
			if err != nil {
				t.Fatalf("FromJSON(%s) unexpected error: %v", raw, err)
			}
			if _, err := canon.JCS(v); err == nil || !strings.Contains(err.Error(), "outside the safe range") {
				t.Fatalf("JCS(%s) err = %v, want outside the safe range", raw, err)
			}
		}
	})

	t.Run("fromJSON refusals", func(t *testing.T) {
		for _, raw := range []string{
			``,
			`1.0`,
			`1.5`,
			`1e0`,
			`1e3`,
			`9223372036854775808`,
			`-9223372036854775809`,
			`{"a":1,"a":2}`,
			`{"a":1} {}`,
			`1 2`,
			`{bad`,
		} {
			if _, err := canon.FromJSON([]byte(raw)); err == nil {
				t.Errorf("FromJSON(%s) succeeded, want error", raw)
			}
		}
	})
}

// TestPinCopyVsCoreAgreementAndDifferences directly compares engine/go/canon
// (the copy) against agent-action-capsule/go/canonical (the core) and pins:
//  1. Byte-for-byte agreement on all valid inputs at nesting depth <= 128.
//  2. Every concrete input on which the copy and the core differ today.
func TestPinCopyVsCoreAgreementAndDifferences(t *testing.T) {
	t.Run("agreement at depth <= 128", func(t *testing.T) {
		cases := []struct {
			name    string
			val     canon.Value
			coreVal any
		}{
			{"null", canon.Null(), nil},
			{"bool", canon.Bool(true), true},
			{"int max safe", canon.Int(9007199254740991), json.Number("9007199254740991")},
			{"int min safe", canon.Int(-9007199254740991), json.Number("-9007199254740991")},
			{"nested utf16 keys", canon.Obj(
				canon.M("\uE000", canon.Str("bmp-hi")),
				canon.M("\U0001F600", canon.Arr([]canon.Value{canon.Int(0), canon.Bool(false), canon.Null()})),
				canon.M("a\tb\nc", canon.Str("\"\\\x00\x1f")),
			), map[string]any{
				"\uE000":     "bmp-hi",
				"\U0001F600": []any{json.Number("0"), false, nil},
				"a\tb\nc":    "\"\\\x00\x1f",
			}},
			{"array depth 128", nestedArrayValue(128), nestedArrayAny(128)},
			{"object depth 128", nestedObjectValue(128), nestedObjectAny(128)},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				copyJCS, err := canon.JCS(tc.val)
				if err != nil {
					t.Fatalf("canon.JCS: %v", err)
				}
				coreJCS, err := canonical.JCS(tc.coreVal)
				if err != nil {
					t.Fatalf("canonical.JCS: %v", err)
				}
				if copyJCS != string(coreJCS) {
					t.Fatalf("JCS mismatch:\ncopy: %s\ncore: %s", copyJCS, string(coreJCS))
				}
				copyDig, err := canon.Digest(tc.val)
				if err != nil {
					t.Fatalf("canon.Digest: %v", err)
				}
				coreDig, err := canonical.JSONDigest(tc.coreVal)
				if err != nil {
					t.Fatalf("canonical.JSONDigest: %v", err)
				}
				if copyDig != coreDig {
					t.Fatalf("Digest mismatch: copy=%s core=%s", copyDig, coreDig)
				}
			})
		}
	})

	// DIFFERENCE 1: Nesting depth > 128 (input changes side: accepted vs refused).
	// engine/go/canon has no nesting-depth limit (also reachable via FromJSON and FromYAML);
	// agent-action-capsule/go/canonical enforces MaxNestingDepth == 128 via TooDeep.
	t.Run("difference 1: nesting depth 129 accepted by copy, refused by core", func(t *testing.T) {
		const (
			wantArr129Digest = "84aaf90be3265f8e148bdcc72153a59156d358f74e3dedd2d6a5dd566f5944f5"
			wantObj129Digest = "eeb23e8c9c090d0303063348ae7ca4a5914992972fc20e295e8e386802e2a95a"
		)
		rawArr129 := strings.Repeat("[", 129) + "1" + strings.Repeat("]", 129)
		rawObj129 := strings.Repeat(`{"a":`, 129) + "1" + strings.Repeat("}", 129)

		// Array depth 129 via constructor, FromJSON, and FromYAML.
		arr129 := nestedArrayValue(129)
		if s, err := canon.JCS(arr129); err != nil || s != rawArr129 {
			t.Fatalf("copy JCS(arr129) = (%q, %v), want %q", s, err, rawArr129)
		}
		if d, err := canon.Digest(arr129); err != nil || d != wantArr129Digest {
			t.Fatalf("copy Digest(arr129) = (%q, %v), want %q", d, err, wantArr129Digest)
		}
		if _, err := canonical.JCS(nestedArrayAny(129)); err == nil || !strings.Contains(err.Error(), "nested too deeply") {
			t.Fatalf("core JCS(arr129) err = %v, want nested too deeply", err)
		}
		if _, err := canonical.JSONDigest(nestedArrayAny(129)); err == nil || !strings.Contains(err.Error(), "nested too deeply") {
			t.Fatalf("core JSONDigest(arr129) err = %v, want nested too deeply", err)
		}

		// Same depth-129 array via FromJSON and FromYAML.
		if v, err := canon.FromJSON([]byte(rawArr129)); err != nil {
			t.Fatalf("FromJSON(arr129): %v", err)
		} else {
			if s, err := canon.JCS(v); err != nil || s != rawArr129 {
				t.Fatalf("JCS(FromJSON(arr129)) = (%q, %v), want %q", s, err, rawArr129)
			}
			if d, err := canon.Digest(v); err != nil || d != wantArr129Digest {
				t.Fatalf("Digest(FromJSON(arr129)) = (%q, %v), want %q", d, err, wantArr129Digest)
			}
		}
		var ydoc yaml.Node
		if err := yaml.Unmarshal([]byte(rawArr129+"\n"), &ydoc); err != nil {
			t.Fatalf("yaml.Unmarshal(arr129): %v", err)
		}
		if v, err := canon.FromYAML(&ydoc); err != nil {
			t.Fatalf("FromYAML(arr129): %v", err)
		} else {
			if s, err := canon.JCS(v); err != nil || s != rawArr129 {
				t.Fatalf("JCS(FromYAML(arr129)) = (%q, %v), want %q", s, err, rawArr129)
			}
			if d, err := canon.Digest(v); err != nil || d != wantArr129Digest {
				t.Fatalf("Digest(FromYAML(arr129)) = (%q, %v), want %q", d, err, wantArr129Digest)
			}
		}

		// Object depth 129.
		obj129 := nestedObjectValue(129)
		if s, err := canon.JCS(obj129); err != nil || s != rawObj129 {
			t.Fatalf("copy JCS(obj129) = (%q, %v), want %q", s, err, rawObj129)
		}
		if d, err := canon.Digest(obj129); err != nil || d != wantObj129Digest {
			t.Fatalf("copy Digest(obj129) = (%q, %v), want %q", d, err, wantObj129Digest)
		}
		if _, err := canonical.JCS(nestedObjectAny(129)); err == nil || !strings.Contains(err.Error(), "nested too deeply") {
			t.Fatalf("core JCS(obj129) err = %v, want nested too deeply", err)
		}
	})

	// DIFFERENCE 2: Unsafe integer error text/type (both refuse, error text differs).
	t.Run("difference 2: unsafe integer error text differs between copy and core", func(t *testing.T) {
		_, copyErr := canon.JCS(canon.Int(9007199254740992))
		_, coreErr := canonical.JCS(json.Number("9007199254740992"))
		if copyErr == nil || coreErr == nil {
			t.Fatalf("expected both to refuse: copy=%v core=%v", copyErr, coreErr)
		}
		const wantCopyErr = "integer 9007199254740992 outside the safe range"
		if copyErr.Error() != wantCopyErr {
			t.Fatalf("copy err = %q, want %q", copyErr.Error(), wantCopyErr)
		}
		var unsafeErr *canonical.UnsafeIntError
		if !errors.As(coreErr, &unsafeErr) {
			t.Fatalf("expected core *canonical.UnsafeIntError, got %T (%v)", coreErr, coreErr)
		}
		const wantCoreErr = "unsafe integer at $: outside ±9007199254740991 (§5.1)"
		if unsafeErr.Path != "$" || coreErr.Error() != wantCoreErr {
			t.Fatalf("core err = %q (Path=%q), want %q (Path=%q)", coreErr.Error(), unsafeErr.Path, wantCoreErr, "$")
		}
	})

	// DIFFERENCE 3: Invalid UTF-8 and unpaired UTF-16 surrogate escapes in JSON text.
	// canon.FromJSON accepts both (encoding/json replaces with U+FFFD);
	// canonical.CheckJSONText refuses both.
	t.Run("difference 3: invalid utf8 and lone surrogates in FromJSON vs CheckJSONText", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			raw     []byte
			wantJCS string
		}{
			{"invalid utf8", []byte("\"a\xffb\""), "\"a\ufffdb\""},
			{"lone high surrogate", []byte(`"\uD800"`), "\"\ufffd\""},
			{"lone low surrogate", []byte(`"\uDC00"`), "\"\ufffd\""},
		} {
			t.Run(tc.name, func(t *testing.T) {
				v, err := canon.FromJSON(tc.raw)
				if err != nil {
					t.Fatalf("canon.FromJSON(%s) refused: %v", tc.name, err)
				}
				if s, err := canon.JCS(v); err != nil || s != tc.wantJCS {
					t.Fatalf("canon.JCS(%s) = (%q, %v), want %q", tc.name, s, err, tc.wantJCS)
				}
				if err := canonical.CheckJSONText(tc.raw); err == nil {
					t.Fatalf("canonical.CheckJSONText(%s) accepted, want refusal", tc.name)
				}
			})
		}
	})
}
