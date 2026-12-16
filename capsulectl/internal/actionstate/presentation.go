// SPDX-License-Identifier: Apache-2.0

package actionstate

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// ModuleID is the rules page module the plugin offers the core's page builder
// (`capsulectl presentation build --module`): a declarative module over the
// comparison `rules compare` seals, so it carries no code, only a manifest and
// a wording pack.
const ModuleID = "actionstate.rules/v0"

// presentationDir is where the module's files sit, beside the launcher.
const presentationDir = "capsulectl-actionstate.d"

const wordingFile = "rules-wording.json"

// wordingEntries are the module's words. The platform's baseline and the
// dispositions use the same words as table.md (baselineWords, dispositionWords).
func wordingEntries() map[string]string {
	entries := map[string]string{
		"module.title":       "My Rules",
		"page.title":         "My Rules",
		"heading.l0":         "Your rules",
		"heading.l1":         "Each rule",
		"count.rules":        "Rules",
		"column.rule":        "Rule",
		"column.today":       "Platform today",
		"column.disposition": "With Action State",
		"label.pack":         "Rules",
	}
	for k, v := range dispositionWords {
		entries["disposition."+lower(k)] = v
	}
	for k, v := range baselineWords {
		entries["baseline."+k] = v
	}
	return entries
}

func lower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

// presentationFiles returns the files the handshake states, by name.
func presentationFiles() (map[string][]byte, error) {
	wording, err := json.MarshalIndent(map[string]any{
		"wording_pack_version": "aac.wording-pack/v0",
		"id":                   "actionstate.rules.wording/v0",
		"locale":               "en",
		"entries":              wordingEntries(),
	}, "", "  ")
	if err != nil {
		return nil, err
	}
	return map[string][]byte{wordingFile: append(wording, '\n')}, nil
}

func manifest(wordingSHA string) ([]byte, error) {
	return json.Marshal(map[string]any{
		"spec_version":     "aac.presentation-manifest/v0",
		"id":               ModuleID,
		"presentation_api": "aac.presentation-api/v0",
		"runtime_min":      "0.1.0",
		"trust_class":      "declarative",
		"requires": map[string]any{
			"bundle_kind": "evidence-bundle/v2",
			"profiles":    []string{"spec_version:" + recordKind},
		},
		// A comparison is no Evidence Result: forbidding that profile states
		// the precedence over the viewer's Result modules, which the registry
		// otherwise reports as ambiguous.
		"forbids":   map[string]any{"profiles": []string{"result_version:evidence-result-v0"}},
		"audiences": []string{"*"},
		"formats":   []string{"html", "fragment", "embedded"},
		"fallback":  false,
		"priority":  1,
		"declarative": map[string]any{
			"renderer":       "aac.declarative-renderer/v0",
			"wording_sha256": wordingSHA,
			"fields": []map[string]any{
				{"level": "L0", "source": "/pack/pack_id", "kind": "identifier", "label_key": "label.pack"},
				{"level": "L1", "source": "/rows", "kind": "rows", "label_key": "heading.l1", "columns": []map[string]any{
					{"source": "/rule_id", "kind": "identifier", "label_key": "column.rule"},
					{"source": "/platform_baseline/status", "kind": "enum", "label_key": "column.today", "value_key_prefix": "baseline."},
					{"source": "/action_state/disposition", "kind": "enum", "label_key": "column.disposition", "value_key_prefix": "disposition."},
				}},
			},
		},
	})
}

// Presentations are the modules the handshake offers.
func Presentations() []cli.PluginPresentation {
	files, err := presentationFiles()
	if err != nil {
		panic(err) // embedded values: a failure is a build defect the handshake test catches
	}
	sha := sha256Hex(files[wordingFile])
	m, err := manifest(sha)
	if err != nil {
		panic(err)
	}
	return []cli.PluginPresentation{{Manifest: m, Files: []cli.PluginPresentationFile{
		{Role: "wording", Path: presentationDir + "/" + wordingFile, SHA256: sha},
	}}}
}

func presentationCommand() *cobra.Command {
	group := &cobra.Command{Use: "presentation", Short: "The page modules this plugin offers"}
	install := &cobra.Command{
		Use:   "install",
		Short: "Write the plugin's page modules beside the launcher, where capsulectl reads them",
		Args:  cli.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			exe, err := os.Executable()
			if err != nil {
				return err
			}
			if exe, err = filepath.EvalSymlinks(exe); err != nil {
				return err
			}
			dir := filepath.Join(filepath.Dir(exe), presentationDir)
			return installPresentations(c, dir)
		},
	}
	install.Flags().Bool("json", false, "Print the result as one JSON object")
	group.AddCommand(install)
	return group
}

type installedFile struct {
	Path      string `json:"path"`
	SHA256    string `json:"sha256"`
	Installed bool   `json:"installed"`
}

// installPresentations writes each file into dir: a file that already holds
// exactly the bytes is left, other bytes there are replaced.
func installPresentations(c *cobra.Command, dir string) error {
	files, err := presentationFiles()
	if err != nil {
		return err
	}
	if err = os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	var out []installedFile
	for name, data := range files {
		path := filepath.Join(dir, name)
		have, rerr := os.ReadFile(path)
		switch {
		case rerr == nil && string(have) == string(data):
			// already installed
		case rerr == nil || errors.Is(rerr, os.ErrNotExist):
			if rerr == nil {
				if err = os.Remove(path); err != nil {
					return err
				}
			}
			if err = cli.AtomicFile(path, data, false); err != nil {
				return fmt.Errorf("write %s: %w", path, err)
			}
		default:
			return fmt.Errorf("read %s: %w", path, rerr)
		}
		out = append(out, installedFile{Path: path, SHA256: sha256Hex(data), Installed: true})
	}
	return cli.Output(c, map[string]any{"directory": dir, "files": out})
}
