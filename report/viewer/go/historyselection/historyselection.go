// SPDX-License-Identifier: Apache-2.0

// Package historyselection carries capsuleviewer.history-selection/v0, the
// sent-History page over an x-history-selection/v0 bundle (one-viewer row 9b,
// capsule-viewer#576), for Go page builders: the module as a module-slot
// script with the manifest that pins it and the stylesheet the manifest pins,
// ready for go/emitter's module slot, as go/receipt carries the receipt
// modules.
//
// The page's code is not here. The module is TypeScript
// (ts/src/history-selection-module.ts) and ships inside the page runtime
// go/pageruntime as EvidenceGraph.historySelectionModule; its words are that
// module's pack. The script this package carries is the one line that
// registers it, so a Go consumer draws the page without a second copy of the
// reader rule or of the wording. The manifest is the module's own, apart from
// executable: it names this script (carrier "module-slot", script_sha256),
// because go/emitter's offline builder checks that a manifest pins the script
// it inlines. history-selection.css is a byte copy of the stylesheet the
// module inserts (historySelectionStyles); the TypeScript tests hold the copy,
// the manifest and the TypeScript constant together.
package historyselection

import (
	_ "embed"
	"encoding/json"
	"fmt"

	"github.com/action-state-group/actionstate/report/viewer/go/emitter"
)

var (
	//go:embed history_selection.js
	script []byte
	//go:embed manifest.json
	manifestJSON []byte
	//go:embed history-selection.css
	styleCSS []byte
)

type manifest struct {
	ID         string `json:"id"`
	Executable struct {
		ScriptSHA256 string   `json:"script_sha256"`
		StyleSHA256  []string `json:"style_sha256"`
	} `json:"executable"`
}

func parse() (manifest, error) {
	var m manifest
	if err := json.Unmarshal(manifestJSON, &m); err != nil {
		return manifest{}, fmt.Errorf("historyselection: the manifest: %w", err)
	}
	return m, nil
}

// ID is the presentation module id, as the manifest names it.
func ID() (string, error) {
	m, err := parse()
	return m.ID, err
}

// Module is the module as go/emitter's module slot takes it: the script, its
// pin, the stylesheet pin and the manifest, which the offline builder checks
// pins the script and the stylesheet. A page that draws it carries the page
// runtime of go/pageruntime, whose build includes the module. The slices are
// copies.
func Module() (emitter.Module, error) {
	m, err := parse()
	if err != nil {
		return emitter.Module{}, err
	}
	return emitter.Module{
		Code:        append([]byte(nil), script...),
		SHA256:      m.Executable.ScriptSHA256,
		StyleSHA256: append([]string(nil), m.Executable.StyleSHA256...),
		Manifest:    append(json.RawMessage(nil), manifestJSON...),
	}, nil
}

// Styles are the stylesheets the manifest pins, in its style_sha256 order:
// each slice's SHA-256 is the manifest's entry at that index. A page builder
// that loads modules from files, such as capsulectl presentation build, takes
// them beside Module's script. The slices are copies.
func Styles() [][]byte {
	return [][]byte{append([]byte(nil), styleCSS...)}
}
