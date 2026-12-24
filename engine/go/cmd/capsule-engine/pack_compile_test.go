package main

import (
	"bytes"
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
