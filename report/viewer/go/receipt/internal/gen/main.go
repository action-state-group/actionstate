// SPDX-License-Identifier: Apache-2.0

// Command gen writes the receipt package's generated files (go generate in
// go/receipt): each module's script and manifest, from receipt_core.js, the
// hand-edited manifests, wording-en.json and the kit stylesheet. It is a module
// of its own so that the viewer module does not require esbuild, which takes
// the comments out of what ships. Its one argument is go/receipt.
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/action-state-group/actionstate/report/viewer/go/receipt/internal/writer"
)

// outputs is what the generator writes for the receipt package at dir.
func outputs(dir string) (map[string][]byte, error) {
	src := writer.DefaultSources(dir)
	src.Strip = strip
	return writer.Outputs(src)
}

func main() {
	if len(os.Args) != 2 {
		fail(errors.New("usage: gen <go/receipt directory>"))
	}
	dir := os.Args[1]
	out, err := outputs(dir)
	if err != nil {
		fail(err)
	}
	names := make([]string, 0, len(out))
	for name := range out {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), out[name], 0o644); err != nil {
			fail(err)
		}
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "receipt gen:", err)
	os.Exit(1)
}
