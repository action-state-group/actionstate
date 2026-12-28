package main

import (
	"fmt"
	"io"

	"github.com/action-state-group/actionstate/engine/go/admission"
)

// warnPlaceholders writes admission.PlaceholderWarnings to w, one line each.
func warnPlaceholders(w io.Writer, packs []*admission.Pack, d admission.Decision) {
	for _, line := range admission.PlaceholderWarnings(packs, d) {
		fmt.Fprintf(w, "capsule-engine: %s\n", line)
	}
}
