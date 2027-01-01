// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/report/viewer/go/receipt/internal/writer"
)

var receiptDir = filepath.Join("..", "..")

// The committed files are what `go generate` writes from receipt_core.js, the
// manifests, the wording packs and the stylesheets.
func TestGeneratedFilesAreCurrent(t *testing.T) {
	out, err := outputs(receiptDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := out[writer.PageCSS]; !ok {
		t.Fatalf("%s is not written", writer.PageCSS)
	}
	for name, want := range out {
		got, err := os.ReadFile(filepath.Join(receiptDir, name))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(want) {
			t.Errorf("%s is stale: run go generate ./receipt", name)
		}
	}
}

// reference is a pointer to one of our issues or pull requests.
var reference = regexp.MustCompile(`(actionstate|evidencebook|capsule-[a-z]+)#[0-9]+|\(#[0-9]+\)`)

// A shipped script or stylesheet holds no comment at all, so none with an
// issue number or a person's name (actionstate#4671). "/*" and a line opening
// "//" are looked for in the whole text: no string in these files holds either.
func TestShippedFilesHoldNoComment(t *testing.T) {
	names := []string{writer.PageCSS}
	names = append(names, writer.StyleCopies...)
	for _, kind := range writer.Kinds {
		names = append(names, "receipt_"+kind+".js")
	}
	for _, name := range names {
		b, err := os.ReadFile(filepath.Join(receiptDir, name))
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(b), "\n") {
			if strings.Contains(line, "/*") || strings.HasPrefix(strings.TrimSpace(line), "//") {
				t.Errorf("%s:%d holds a comment", name, i+1)
			}
		}
		if m := reference.Find(b); m != nil {
			t.Errorf("%s names %s", name, m)
		}
	}
}

func TestStrip(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		{"a.js", "// note (#12)\nvar a = \"// kept /* kept */\"; /* gone */\n", "var a=\"// kept /* kept */\";\n"},
		{"a.js", "var r = /a\\/\\/b/; // gone\n", "var r=/a\\/\\/b/;\n"},
		{"a.js", "f(x, /* gone */ y, [\n// gone\n1]);\n", "f(x,y,[1]);\n"},
		{"a.js", "var s = \"é →\";\n", "var s=\"é →\";\n"},
		{"a.js", "/*! @license MIT */\nvar a = 1;\n", "/*! @license MIT */var a=1;\n"},
		{"a.css", "/* gone */\n.a { content: \"/* kept */\"; } /* gone */\n", ".a{content:\"/* kept */\"}\n"},
	} {
		got, err := strip(c.name, []byte(c.in))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != c.want {
			t.Errorf("strip(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestStripRefuses(t *testing.T) {
	if _, err := strip("a.json", []byte("{}")); err == nil {
		t.Error("a file that is neither a script nor a stylesheet is taken")
	}
	if _, err := strip("a.js", []byte("var = ;")); err == nil {
		t.Error("a script that does not parse is taken")
	}
}
