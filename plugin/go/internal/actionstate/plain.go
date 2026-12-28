package actionstate

import (
	"fmt"
	"strings"
)

// plainDoctor is what a person at a terminal reads in place of the doctor's
// JSON (#3964): each issue's own message, or that none was found. It reads
// only members of that JSON. Nothing calls it yet: capsulectl's output
// function registers it when it has the terminal check (capsule-evidence#1503).
func plainDoctor(result map[string]any) string {
	issues, _ := result["issues"].([]any)
	if ok, has := result["ok"].(bool); has && ok && len(issues) == 0 {
		return "Nothing wrong found.\n"
	}
	lines := []string{fmt.Sprintf("Problems found: %d.", len(issues))}
	for _, issue := range issues {
		m, _ := issue.(map[string]any)
		message, _ := m["message"].(string)
		lines = append(lines, "- "+message)
	}
	return strings.Join(lines, "\n") + "\n"
}
