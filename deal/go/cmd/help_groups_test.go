package cmd_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	// Linked only so that go test's cache, which does not see the sources a
	// `go build` subprocess reads, reruns these tests when this plugin's
	// commands change.
	"github.com/action-state-group/actionstate/deal/go/internal/deal"
)

// helpSection is one heading of a `--help` and the commands listed under it,
// in the order printed.
type helpSection struct {
	heading  string
	commands []string
}

var (
	helpHeading = regexp.MustCompile(`^([A-Z][A-Za-z ]*):$`)
	helpCommand = regexp.MustCompile(`^  ([a-z][a-z0-9-]*)\s`)
)

// helpSections reads the command headings of a cobra `--help`: every heading
// between Usage and Flags, with the commands under it.
func helpSections(t *testing.T, help string) []helpSection {
	t.Helper()
	var sections []helpSection
	listing := false // inside a command heading, not Usage, Aliases, Examples or the added flags
	for _, line := range strings.Split(help, "\n") {
		if m := helpHeading.FindStringSubmatch(line); m != nil {
			switch m[1] {
			case "Usage", "Aliases", "Examples", "Added to core commands", "Verbs": // Verbs is the first screen's summary
				listing = false
				continue
			case "Flags", "Global Flags":
				return sections
			}
			sections = append(sections, helpSection{heading: m[1]})
			listing = true
			continue
		}
		if m := helpCommand.FindStringSubmatch(line); m != nil && listing {
			last := &sections[len(sections)-1]
			last.commands = append(last.commands, m[1])
		}
	}
	return sections
}

// buildLauncher builds one launcher of this module into dir. It first reads
// the launcher's own sources in this process, so go test's cache, which does
// not see what the `go build` subprocess reads, reruns the test when they
// change (the plugin packages are covered by the blank imports above).
func buildLauncher(t *testing.T, dir, name string) string {
	t.Helper()
	sources, err := filepath.Glob(filepath.Join(name, "*.go"))
	require.NoError(t, err)
	require.NotEmpty(t, sources, name)
	for _, src := range sources {
		_, err := os.ReadFile(src)
		require.NoError(t, err)
	}
	bin := filepath.Join(dir, name)
	out, err := exec.Command("go", "build", "-o", bin, "./"+name).CombinedOutput()
	require.NoError(t, err, string(out))
	return bin
}

// runHelp runs the launcher's `--help` for args with an empty home, so no
// profile or installed plugin of the machine running the test is read.
func runHelp(t *testing.T, bin string, args ...string) string {
	t.Helper()
	home := t.TempDir()
	cmd := exec.Command(bin, append(args, "--help")...)
	cmd.Env = append(os.Environ(), "HOME="+home, "XDG_CONFIG_HOME="+filepath.Join(home, ".config"))
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	return string(out)
}

// checkHelp asserts the exact headings, in order, and the exact commands
// under each: every visible subcommand is listed exactly once, and a new
// command fails here until it is placed (capsule-cli#712).
func checkHelp(t *testing.T, bin string, args []string, want []helpSection) {
	t.Helper()
	help := runHelp(t, bin, args...)
	got := helpSections(t, help)
	name := strings.Join(append([]string{filepath.Base(bin)}, args...), " ")
	assert.Equal(t, want, got, "%s --help", name)
	seen := map[string]int{}
	for _, s := range got {
		for _, c := range s.commands {
			seen[c]++
		}
	}
	for c, n := range seen {
		assert.Equal(t, 1, n, "%s --help lists %s once", name, c)
	}
	assert.NotContains(t, help, "Additional Commands", "%s --help", name)
}

// checkOwnCommandsOnly asserts that a plugin's root help says it lists its
// own commands and that the core's still run there (capsule-cli#722).
func checkOwnCommandsOnly(t *testing.T, bin, plugin string) {
	t.Helper()
	help := runHelp(t, bin)
	assert.Contains(t, help, "The capsulectl "+plugin+" plugin. The commands listed here are the plugin's own.")
	assert.Contains(t, help, "Core commands run here too; `capsulectl help all` lists them.")
}

func TestDealHelpGroups(t *testing.T) {
	bin := buildLauncher(t, t.TempDir(), "capsulectl-deal")
	checkOwnCommandsOnly(t, bin, "deal")
	// `capsulectl check` belongs to the actionstate plugin, not to this one.
	assert.Empty(t, deal.DealMetadata.Verbs)
	// The verbs come before anything about the core's commands (ruling B).
	help := runHelp(t, bin)
	require.Contains(t, help, "\nCheck:\n")
	screen := strings.Split(help, "\n")[:10]
	for _, verb := range []string{"check", "record", "ask", "verify", "show"} {
		assert.Regexp(t, "(?m)^  "+verb+" .*first: capsulectl deal ", strings.Join(screen, "\n"), "the first screen names %s", verb)
	}
	// Each command the first screen names runs: a moved one fails here.
	named := regexp.MustCompile(`first: capsulectl deal (.+)`).FindAllStringSubmatch(help, -1)
	require.Len(t, named, 5)
	for _, m := range named {
		var args []string
		for _, word := range strings.Fields(m[1]) {
			if strings.HasPrefix(word, "-") {
				break
			}
			args = append(args, word)
		}
		// Its own usage line: an unknown word would print the root's help,
		// which names the command too.
		usage := "(?m)^Usage:\n  capsulectl deal " + regexp.QuoteMeta(strings.Join(args, " ")) + "( |$)"
		assert.Regexp(t, usage, runHelp(t, bin, args...), "%s --help", m[1])
	}
	assert.Less(t, strings.Index(help, "\nCheck:\n"), strings.Index(help, "Core commands run here too"))
	checkHelp(t, bin, nil, []helpSection{
		{"Check", []string{"admission", "admit", "check", "sample"}},
		{"Record", []string{"agree", "close", "dispute", "note", "offer", "order-checks", "pack", "perform", "receive", "rules-result", "ruling", "settle", "shop", "statement", "terms-leg", "terms-result", "verifier-statement"}},
		{"Ask", []string{"decline", "held", "refuse", "request", "respond"}},
		{"Verify", []string{"countersign", "settlement", "verify-email", "verify-object", "verify-statement"}},
		{"Show", []string{"compose", "deadlines", "disclosures", "export", "history", "list", "report"}},
		{"Expert", []string{"audit-host", "canary", "checkpoint", "doctor", "email-lookup", "found-later", "help", "host", "init", "node", "pin", "rules-verdict", "seller", "set-version", "standard-history", "tick", "window", "witness"}},
	})
	checkHelp(t, bin, []string{"checkpoint"}, []helpSection{
		{"Verify", []string{"proof"}},
		{"Expert", []string{"status"}},
	})
	checkHelp(t, bin, []string{"node"}, []helpSection{
		{"Record", []string{"append", "seal-model-call"}},
		{"Ask", []string{"request", "respond"}},
		{"Verify", []string{"reply-check"}},
		{"Show", []string{"bundle", "records"}},
		{"Expert", []string{"checkpoint"}},
	})
	checkHelp(t, bin, []string{"window"}, []helpSection{
		{"Ask", []string{"respond"}},
		{"Expert", []string{"chain", "list", "roll"}},
	})
	checkHelp(t, bin, []string{"ruling"}, []helpSection{
		{"Show", []string{"entries"}},
		{"Expert", []string{"check"}},
	})
	checkHelp(t, bin, []string{"rules-verdict"}, []helpSection{
		{"Record", []string{"seal"}},
		{"Expert", []string{"policy"}},
	})
	checkHelp(t, bin, []string{"standard-history"}, []helpSection{
		{"Show", []string{"card", "show", "staple"}},
		{"Expert", []string{"declare", "policy"}},
	})
	// A parent whose subcommands serve one verb keeps cobra's plain list.
	for args, want := range map[string][]string{
		"offer":  {"cancel", "decline"},
		"canary": {"run", "watch"},
		"sample": {"never-arrived", "over-limit", "pay"},
		"host":   {"init", "join"},
		// `tick`'s group does not reach the cadence the core grafts here.
	} {
		checkHelp(t, bin, strings.Fields(args), []helpSection{{"Available Commands", want}})
	}
	// The core groups its own checkpoint commands by verb (capsulectl 0.1.29).
	checkHelp(t, bin, []string{"cll", "checkpoint"}, []helpSection{
		{"Record", []string{"create"}},
		{"Expert", []string{"cadence", "publish", "status"}},
	})
}
