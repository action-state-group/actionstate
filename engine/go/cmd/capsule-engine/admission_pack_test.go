// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/engine/go/admission"
)

func TestAdmissionPack(t *testing.T) {
	shared := filepath.Join("..", "..", "..", "..", "packs", "admission-baseline", "compiled", "pack-definition.json")
	dir := t.TempDir()
	runPack := func(args ...string) (int, string, string) {
		var stdout, stderr bytes.Buffer
		code := run(append([]string{"admission", "pack"}, args...), strings.NewReader(""), &stdout, &stderr)
		return code, stdout.String(), stderr.String()
	}
	own := filepath.Join(dir, "own.json")
	code, stdout, stderr := runPack("--from", shared, "--id", "mine/rules/1.0.0", "--witness", "my witness", "--controller", "c1", "--controller", "c2", "--out", own)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	load := func(path string) *admission.Pack {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		p, err := admission.Load(raw)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	source, copied := load(shared), load(own)
	if copied.ID != "mine/rules/1.0.0" || copied.Version != "1.0.0" || copied.Digest == source.Digest {
		t.Errorf("copy is %s %s %s", copied.ID, copied.Version, copied.Digest)
	}
	if !slices.Equal(copied.TrustRoots.Witnesses, []string{"my witness"}) || !slices.Equal(copied.TrustRoots.Controllers, []string{"c1", "c2"}) ||
		!slices.Equal(copied.TrustRoots.Judges, source.TrustRoots.Judges) || len(copied.Rows) != len(source.Rows) {
		t.Errorf("trust roots %+v", copied.TrustRoots)
	}
	if !strings.Contains(stderr, "placeholder-judge") {
		t.Errorf("the placeholder left is not said: %q", stderr)
	}
	var line struct {
		DefinitionDigest string `json:"definition_digest"`
		From             struct {
			PackID           string `json:"pack_id"`
			DefinitionDigest string `json:"definition_digest"`
		} `json:"from"`
	}
	if err := json.Unmarshal([]byte(stdout), &line); err != nil {
		t.Fatal(err)
	}
	if line.DefinitionDigest != copied.Digest || line.From.PackID != source.ID || line.From.DefinitionDigest != source.Digest {
		t.Errorf("stdout %s", stdout)
	}

	other := filepath.Join(dir, "other.json")
	// A source without trust_roots, copied with no list named, gains none.
	bare, err := withRoots([]byte(`{"pack_id":"a/b/1.0.0","pack_version":"1.0.0"}`), "mine/b/2.0.0", map[string]*packList{"witnesses": {}})
	if err != nil || string(bare) != `{"pack_id":"mine/b/2.0.0","pack_version":"2.0.0"}` {
		t.Errorf("%s %v", bare, err)
	}

	for name, c := range map[string]struct {
		args []string
		want string
	}{
		"a published owner":   {[]string{"--from", shared, "--id", "asg/admission_baseline/1.4.0", "--out", other}, "published packs'"},
		"an existing file":    {[]string{"--from", shared, "--id", "mine/rules/1.0.0", "--out", own}, "exists"},
		"a placeholder given": {[]string{"--from", shared, "--id", "mine/rules/1.0.0", "--witness", "placeholder-witness", "--out", other}, "not a name"},
		"an empty name":       {[]string{"--from", shared, "--id", "mine/rules/1.0.0", "--witness", "", "--out", other}, "not a name"},
		"a bad id":            {[]string{"--from", shared, "--id", "rules", "--out", other}, "would not load"},
		"the source itself":   {[]string{"--from", own, "--id", "mine/rules/1.0.0", "--out", other}, "the source itself"},
		"no source":           {[]string{"--id", "mine/rules/1.0.0", "--out", other}, "required"},
	} {
		t.Run(name, func(t *testing.T) {
			code, stdout, stderr := runPack(c.args...)
			if code != exitUnusable || stdout != inputFailure || !strings.Contains(stderr, c.want) {
				t.Errorf("exit %d, stdout %q, stderr %q, want %q", code, stdout, stderr, c.want)
			}
			if _, err := os.Stat(other); err == nil {
				t.Errorf("a refused copy was written")
			}
		})
	}
}
