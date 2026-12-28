package book

import (
	"fmt"
	"strings"
)

// plainDoctor is what a person at a terminal reads in place of the doctor's
// JSON (#3964): every finding with its state and detail, read only from that
// JSON. Nothing calls it yet: capsulectl's output function registers it when
// it has the terminal check (capsule-evidence#1503).
func plainDoctor(result map[string]any) string {
	findings, _ := result["findings"].([]any)
	lines := []string{fmt.Sprintf("Findings: %d.", len(findings))}
	for _, finding := range findings {
		m, _ := finding.(map[string]any)
		check, _ := m["check"].(string)
		state, _ := m["state"].(string)
		detail, _ := m["detail"].(string)
		lines = append(lines, "- "+check+": "+state+". "+detail)
	}
	return strings.Join(lines, "\n") + "\n"
}
