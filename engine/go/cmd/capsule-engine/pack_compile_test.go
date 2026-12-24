package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPackCommands(t *testing.T) {
	committed, err := os.ReadFile("../../../../packs/inference-deals/compiled/compiled.json")
	if err != nil {
		t.Fatal(err)
	}
	source, err := filepath.Abs("../../../../packs/inference-deals/pack-source.yaml")
	if err != nil {
		t.Fatal(err)
	}
	stub := filepath.Join(t.TempDir(), "capsulectl")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\necho '{\"cards\":[\"settlement\"]}'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CAPSULECTL", stub)
	root := t.TempDir()
	t.Chdir(root)
	bad := filepath.Join(root, "bad.yaml")
	if err := os.WriteFile(bad, []byte("scope: {kind: later}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args   []string
		exit   int
		stdout string
	}{
		{[]string{"pack", "validate", source}, 0, `"valid": true`},
		{[]string{"pack", "validate", bad}, 1, `"valid": false`},
		{[]string{"pack", "compile", bad, "--out", "a/b"}, 1, `"valid": false`},
		{[]string{"pack", "compile", source, "--out", "a"}, 1, "two path segments"},
		{[]string{"pack", "compile", source, "--out", "a/b"}, 0, `"out": "a/b"`},
		{[]string{"pack", "compile", source}, 2, ""},
		{[]string{"pack", "validate"}, 2, ""},
		{[]string{"pack", "validate", "missing.yaml"}, 2, ""},
	} {
		var stdout, stderr bytes.Buffer
		if exit := run(c.args, strings.NewReader(""), &stdout, &stderr); exit != c.exit || !strings.Contains(stdout.String(), c.stdout) {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", c.args, exit, stdout.String(), stderr.String())
		}
	}
	got, err := os.ReadFile(filepath.Join(root, "a", "b", "compiled.json"))
	if err != nil {
		t.Fatal(err)
	}
	// The committed file cites no path, so any --out writes it.
	if !bytes.Equal(got, committed) {
		t.Error("compiled.json differs from packs/inference-deals/compiled/compiled.json")
	}
}

func TestPackCompileReportsARefusalAsAnIssue(t *testing.T) {
	text, err := os.ReadFile("../../pack/testdata/compile/deal_judged.yaml")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	if err := os.WriteFile("big.yaml", bytes.Replace(text, []byte("sales: 3"), []byte("sales: 9007199254740992"), 1), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	exit := run([]string{"pack", "compile", "big.yaml", "--out", "a/b"}, strings.NewReader(""), &stdout, &stderr)
	if exit != 1 || !strings.Contains(stdout.String(), `"9007199254740992 exceeds safe integer domain for JSON floats"`) {
		t.Errorf("exit %d, stdout %q, stderr %q", exit, stdout.String(), stderr.String())
	}
}

// A failed pack command prints one capsule-cli-result/v1 object, and nothing
// else, with the exit status it had (actionstate#3181).
func TestPackFailuresPrintOneObject(t *testing.T) {
	t.Chdir(t.TempDir())
	for name, text := range map[string]string{"bad.yaml": "a: [\n", "wrong.yaml": "scope: {kind: later}\n"} {
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, verb := range [][]string{{"validate"}, {"compile", "--out", "a/b"}} {
		for file, exit := range map[string]int{"missing.yaml": 2, "bad.yaml": 2, "wrong.yaml": 1} {
			var stdout, stderr bytes.Buffer
			args := append([]string{"pack", verb[0], file}, verb[1:]...)
			got := run(args, strings.NewReader(""), &stdout, &stderr)
			var object struct {
				SpecVersion string   `json:"spec_version"`
				ErrorClass  string   `json:"error_class"`
				Issues      []string `json:"issues"`
			}
			dec := json.NewDecoder(&stdout)
			err := dec.Decode(&object)
			if got != exit || err != nil || dec.More() || object.SpecVersion != "capsule-cli-result/v1" || object.ErrorClass != "invalid_input" {
				t.Errorf("%v: exit %d, %+v, %v, stderr %q", args, got, object, err, stderr.String())
			}
			// a refusal says nothing on stderr; exit 2 says its one line
			if (exit == 1) != (stderr.Len() == 0) || (exit == 2 && !strings.HasPrefix(stderr.String(), "capsule-engine: ")) {
				t.Errorf("%v: stderr %q", args, stderr.String())
			}
			if (exit == 1) != (len(object.Issues) > 0) {
				t.Errorf("%v: issues %v", args, object.Issues)
			}
		}
	}
}
