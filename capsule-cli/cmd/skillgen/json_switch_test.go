// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A shipped skill that runs capsulectl sets CAPSULECTL_JSON=1, so that a run
// at a terminal reads the JSON its instructions describe (actionstate#3964).
func TestShippedSkillsKeepTheJSONOutput(t *testing.T) {
	skills, err := filepath.Glob(repoRoot + "/skills/*/SKILL.md")
	if err != nil || len(skills) == 0 {
		t.Fatalf("no skills: %v", err)
	}
	skills = append(skills,
		repoRoot+"/capsule-cli/skills/capsulectl/SKILL.md",
		repoRoot+"/deal/go/examples/check-allowlist/SKILL.md")
	for _, skill := range skills {
		paths := []string{skill}
		agents := filepath.Join(filepath.Dir(skill), "AGENTS.md")
		// skills/deal/AGENTS.md only points at SKILL.md.
		if _, err := os.Stat(agents); err == nil && !strings.HasSuffix(filepath.Dir(skill), "skills/deal") {
			paths = append(paths, agents)
		}
		for _, path := range paths {
			text := readText(t, path)
			// otel-capsules names no capsulectl command.
			if strings.Contains(path, "skills/otel-capsules/") || !strings.Contains(text, "capsulectl ") {
				continue
			}
			if !strings.Contains(text, "export CAPSULECTL_JSON=1") {
				t.Errorf("%s runs capsulectl without exporting CAPSULECTL_JSON=1", path)
			}
		}
	}
}

// Each shipped script exports the switch before it does anything else.
func TestShippedScriptsExportTheJSONSwitchFirst(t *testing.T) {
	for _, path := range []string{
		"skills/deal/scripts/run-demo.sh",
		"skills/deal/scripts/run-book-demo.sh",
		"capsule-cli/skills/capsulectl/scripts/run-scripted-demo.sh",
	} {
		for _, line := range strings.Split(readText(t, repoRoot+"/"+path), "\n") {
			if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "set ") {
				continue
			}
			if !strings.HasPrefix(line, "export CAPSULECTL_JSON=1") {
				t.Errorf("%s: the first statement is %q, not the CAPSULECTL_JSON=1 export", path, line)
			}
			break
		}
	}
}

func readText(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
