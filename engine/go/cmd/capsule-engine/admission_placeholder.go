package main

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/action-state-group/actionstate/engine/go/admission"
)

// placeholderPrefix starts every name a shipped pack puts in its trust roots
// where its operator is meant to put their own.
const placeholderPrefix = "placeholder-"

// packReadmes are the shared packs' READMEs, which say how to put one's own
// names in. A full link, because an installed command has no packs folder.
var packReadmes = map[string]string{
	"asg/admission_baseline/":   "https://github.com/action-state-group/actionstate/blob/main/packs/admission-baseline/README.md",
	"asg/admission_muse_buyer/": "https://github.com/action-state-group/actionstate/blob/main/packs/admission-muse-buyer/README.md",
}

// warnPlaceholders writes one line to w for each pack of d whose witness or
// controller row failed while that row's trust roots are placeholder names only
// (actionstate#1799): such a row fails for every real counterparty, and the
// decision alone does not say why. It changes nothing in the decision.
func warnPlaceholders(w io.Writer, packs []*admission.Pack, d admission.Decision) {
	// Two composed packs share row ids, so a failed row is its pack's alone.
	failed := map[[2]string]bool{}
	for i, r := range d.Rows {
		if r.Result != admission.Fail {
			continue
		}
		pack := ""
		if d.Composed != nil {
			pack = d.Composed.RowPacks[i]
		}
		failed[[2]string{pack, r.Row}] = true
	}
	for _, p := range packs {
		of := ""
		if d.Composed != nil {
			of = p.ID
		}
		var rows []string
		for _, row := range p.Rows {
			var roots []string
			switch row.Check {
			case "card.witnessed":
				roots = p.TrustRoots.Witnesses
			case "card.controller_trusted":
				roots = p.TrustRoots.Controllers
			}
			if failed[[2]string{of, row.ID}] && onlyPlaceholders(roots) {
				rows = append(rows, "`"+row.ID+"`")
			}
		}
		if len(rows) == 0 {
			continue
		}
		see := "the pack's source"
		for prefix, link := range packReadmes {
			if strings.HasPrefix(p.ID, prefix) {
				see = link
			}
		}
		fmt.Fprintf(w, "capsule-engine: `%s` still trusts placeholder names, so %s can't pass; see %s\n", p.ID, strings.Join(rows, " and "), see)
	}
}

// onlyPlaceholders is true when roots names someone, and every name is a
// placeholder: one real name among them lets the row pass for that one.
func onlyPlaceholders(roots []string) bool {
	return len(roots) > 0 && !slices.ContainsFunc(roots, func(n string) bool { return !strings.HasPrefix(n, placeholderPrefix) })
}
