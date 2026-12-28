// Package agentdocs holds one check: that the commands and flags the skill files in
// this repository name exist in the launchers' --help.
package agentdocs

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

// R4.2 (evidencebook#2427): the command lists in the SKILL.md and AGENTS.md
// files of the products whose files live in this repository must match the
// CLI's own --help (the core capsulectl skill is capsule-evidence's, checked there). The skill files are checked docs -> CLI only: every
// command path and flag a file names must exist in the CLI's help; the CLI may
// have commands the skill chooses not to teach (the four-verb split).
//
// The CLI is the real launcher, built from this checkout: capsulectl, and the
// plugin launchers that own the `deal`, `book` and `discover` commands, the
// same binaries skills/deal/scripts/check-book-verbs.sh builds. A plugin
// launcher's own tree has no group word (`capsulectl-deal offer`, not
// `capsulectl-deal deal offer`), so the first word of a documented path routes
// it. CI builds them once and sets AGENT_DOCS_BINDIR; otherwise the test builds
// them itself.

const repoRoot = "../../.."

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(b)
}

// launcher is the binary that answers --help for a documented path, and the
// words left for it to resolve.
type launcher struct {
	binary string
	words  []string
}

// pluginGroups maps the first word of a documented path to the plugin
// launcher that owns it. Any other first word is a core capsulectl command.
var pluginGroups = map[string]string{
	"deal":         "capsulectl-deal",
	"book":         "capsulectl-book",
	"discover":     "capsulectl-discover",
	"presentation": "capsulectl-presentation",
}

// pluginExtended lists the core commands the deal plugin extends with flags of
// its own (`cll checkpoint cadence --wait-up-to`, skills/deal/references/setup.md):
// the plugin's tree holds them under its group word, and only these are retried
// there, so a deal command written without `deal` still fails.
var pluginExtended = map[string]bool{"cll checkpoint cadence": true}

func route(words []string) launcher {
	if bin, ok := pluginGroups[words[0]]; ok {
		return launcher{bin, words[1:]}
	}
	return launcher{"capsulectl", words}
}

var (
	buildOnce sync.Once
	binDir    string
	ownBinDir bool // binDir was made by launchers, so TestMain removes it
	buildErr  error
)

func TestMain(m *testing.M) {
	code := m.Run()
	if ownBinDir {
		_ = os.RemoveAll(binDir)
	}
	os.Exit(code)
}

// launchers returns the directory holding the four launcher binaries.
func launchers(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		if dir := os.Getenv("AGENT_DOCS_BINDIR"); dir != "" {
			binDir = dir
			return
		}
		dir, err := os.MkdirTemp("", "agent-docs-bin")
		if err != nil {
			buildErr = err
			return
		}
		binDir, ownBinDir = dir, true
		type build struct{ module, pkg, out string }
		for _, b := range []build{
			// the core at this module's pin
			{repoRoot + "/internal/plugin", "github.com/action-state-group/capsule-evidence/capsulectl/cmd/capsulectl", "capsulectl"},
			{repoRoot + "/deal/go", "./cmd/capsulectl-deal", "capsulectl-deal"},
			{repoRoot + "/deal/go", "./cmd/capsulectl-discover", "capsulectl-discover"},
			{repoRoot + "/report/go", "./cmd/capsulectl-book", "capsulectl-book"},
			{repoRoot + "/internal/plugin", "./cmd/capsulectl-presentation", "capsulectl-presentation"},
		} {
			cmd := exec.Command("go", "build", "-o", filepath.Join(dir, b.out), b.pkg)
			cmd.Dir = b.module
			if out, err := cmd.CombinedOutput(); err != nil {
				buildErr = fmt.Errorf("go build %s in %s: %v\n%s", b.pkg, b.module, err, out)
				return
			}
		}
	})
	require.NoError(t, buildErr)
	return binDir
}

type helpResult struct {
	ok   bool
	text string
}

var helpCache sync.Map

// help runs `<binary> <words> --help` and returns whether the CLI knows the
// command and what it printed.
func help(t *testing.T, binary string, words []string) helpResult {
	t.Helper()
	key := binary + " " + strings.Join(words, " ")
	if v, ok := helpCache.Load(key); ok {
		return v.(helpResult)
	}
	cmd := exec.Command(filepath.Join(launchers(t), binary), append(append([]string{}, words...), "--help")...)
	cmd.Env = append(os.Environ(), "HOME="+t.TempDir(), "XDG_CONFIG_HOME="+t.TempDir())
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	res := helpResult{ok: cmd.Run() == nil, text: out.String()}
	helpCache.Store(key, res)
	return res
}

// docCommand is one command a document names: where, its words and its flags.
type docCommand struct {
	where string
	words []string
	flags []string
}

var (
	wordRe  = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	flagRe  = regexp.MustCompile(`^--[a-z][a-z0-9-]*`)
	spanRe  = regexp.MustCompile("`([^`\n]+)`")
	fenceRe = regexp.MustCompile("^\\s*```")
)

// tokens splits a span the way a reader does: whitespace, with the brackets
// and punctuation of usage notation stripped.
func tokens(s string) []string {
	s = strings.NewReplacer("[", " ", "]", " ", "(", " ", ")", " ", "|", " ", ",", " ", ";", " ", "\\", " ", "=", "= ").Replace(s)
	return strings.Fields(s)
}

// commandsIn pulls the commands out of one span or fenced line. A command
// starts at the word `capsulectl`; when assume reports the span's first word
// as a command, the span is one too (skills/deal's tables write `deal offer`
// and the report skill's `verify --bundle`, not `capsulectl deal offer`).
// Global flags before the command (`capsulectl --profile deal deal settle`)
// are skipped, `--profile` with its value.
func commandsIn(where, s string, assume func(first string) bool) []docCommand {
	toks := tokens(s)
	var cmds []docCommand
	for i := 0; i < len(toks); i++ {
		var rest []string
		switch {
		case toks[i] == "capsulectl":
			rest = toks[i+1:]
		case i == 0 && assume != nil && assume(toks[0]):
			rest = toks
		default:
			continue
		}
		c := docCommand{where: where}
		// Leading flags and their values, in any number: --profile NAME, --flag=value,
		// or a placeholder (`--bogus NAME`) after a flag.
		for len(rest) > 0 {
			if strings.HasPrefix(rest[0], "--") {
				if f := flagRe.FindString(rest[0]); f != "" {
					c.flags = append(c.flags, f)
				}
				n := 1
				if rest[0] == "--profile" || strings.HasSuffix(rest[0], "=") { // tokens() splits --flag=value
					n = 2
				}
				rest = rest[min(n, len(rest)):]
			} else if len(c.flags) > 0 && !wordRe.MatchString(rest[0]) {
				rest = rest[1:]
			} else {
				break
			}
		}
		j := 0
		for ; j < len(rest) && wordRe.MatchString(rest[j]); j++ {
			c.words = append(c.words, rest[j])
		}
		for ; j < len(rest) && rest[j] != "capsulectl" && rest[j] != "--"; j++ {
			if f := flagRe.FindString(rest[j]); f != "" {
				c.flags = append(c.flags, f)
			}
		}
		if len(c.words) > 0 {
			cmds = append(cmds, c)
		}
	}
	return cmds
}

// knownCommand reports whether a word is a top-level command of one of the
// launchers: a plugin group, or a core command capsulectl's own help knows.
func knownCommand(t *testing.T) func(string) bool {
	return func(w string) bool {
		if !wordRe.MatchString(w) {
			return false
		}
		if _, ok := pluginGroups[w]; ok {
			return true
		}
		r := help(t, "capsulectl", []string{w})
		return r.ok && strings.Join(usagePath(r.text), " ") == w
	}
}

// docCommands reads every command a Markdown file names in a code span or a
// fenced block. A span may break across the lines of a paragraph, and a
// fenced command across the lines of a shell continuation, so both are joined
// first. A span that writes a command without `capsulectl` (`deal offer`,
// `verify --bundle`) is one when assumeShorthand is set and its first word is
// a command of a launcher.
func docCommands(t *testing.T, path string, assumeShorthand bool) []docCommand {
	t.Helper()
	var cmds []docCommand
	fenced := false
	var para []string
	paraAt := 0
	flush := func() {
		if len(para) == 0 {
			return
		}
		text := strings.Join(para, " ")
		table := strings.HasPrefix(strings.TrimSpace(para[0]), "|")
		var assume func(string) bool
		if assumeShorthand {
			assume = knownCommand(t)
		}
		if !table || assume != nil || strings.Contains(text, "capsulectl") {
			for _, m := range spanRe.FindAllStringSubmatch(text, -1) {
				cmds = append(cmds, commandsIn(fmt.Sprintf("%s:%d", path, paraAt), m[1], assume)...)
			}
		}
		para = nil
	}
	var cont string
	contAt := 0
	for n, line := range strings.Split(readFile(t, path), "\n") {
		if fenceRe.MatchString(line) {
			flush()
			fenced = !fenced
			cont = ""
			continue
		}
		if fenced {
			if cont == "" {
				contAt = n + 1
			}
			if strings.HasSuffix(strings.TrimRight(line, " "), "\\") {
				cont += strings.TrimSuffix(strings.TrimRight(line, " "), "\\") + " "
				continue
			}
			cmds = append(cmds, commandsIn(fmt.Sprintf("%s:%d", path, contAt), cont+line, nil)...)
			cont = ""
			continue
		}
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		if len(para) == 0 {
			paraAt = n + 1
		}
		para = append(para, line)
	}
	flush()
	return cmds
}

// usagePath is the command path the first line of a --help Usage block
// names (`capsulectl cll [command]` -> cll). Cobra prints a parent's help for
// an unknown word after a group, so a word is known only when the usage line
// carries it.
func usagePath(text string) []string {
	f := usageFields(text)
	var path []string
	for _, w := range f {
		if !wordRe.MatchString(w) {
			break
		}
		path = append(path, w)
	}
	return path
}

// usageFields are the words of a Usage block's first line after `capsulectl`.
func usageFields(text string) []string {
	usage := strings.Split(between2(text, "Usage:", "\n\n"), "\n")
	if len(usage) < 2 {
		return nil
	}
	f := strings.Fields(usage[1])
	if len(f) == 0 || f[0] != "capsulectl" {
		return nil
	}
	return f[1:]
}

// takesArgs reports whether the usage line of a command, past its path,
// shows a positional argument (anything but [flags] and [command]).
func takesArgs(text string) bool {
	f := usageFields(text)[len(usagePath(text)):]
	for _, w := range f {
		if w != "[flags]" && w != "[command]" {
			return true
		}
	}
	return false
}

// declaredFlags is the set of flags a --help text declares in its Flags and
// Global Flags sections (not the flags its prose mentions).
func declaredFlags(text string) map[string]bool {
	flags := map[string]bool{}
	in := false
	for _, line := range strings.Split(text, "\n") {
		switch {
		case strings.HasSuffix(line, "Flags:"):
			in = true
		case strings.TrimSpace(line) == "":
			in = false
		case in:
			for _, m := range regexp.MustCompile(`(?:^|[\s,])(--[a-z][a-z0-9-]*)`).FindAllStringSubmatch(strings.SplitN(strings.TrimSpace(line), "  ", 2)[0], -1) {
				flags[m[1]] = true
			}
		}
	}
	return flags
}

// checkCommand returns what is wrong with one documented command, or "".
func checkCommand(t *testing.T, c docCommand) string {
	t.Helper()
	l := route(c.words)
	msg := checkOn(t, c, l, c.words[:len(c.words)-len(l.words)])
	if msg != "" && l.binary == "capsulectl" && pluginExtended[strings.Join(c.words, " ")] {
		if alt := checkOn(t, c, launcher{"capsulectl-deal", c.words}, []string{"deal"}); alt == "" {
			return ""
		}
	}
	return msg
}

// checkOn checks one documented command against one launcher. group is the
// plugin's own word, which its launcher does not take.
func checkOn(t *testing.T, c docCommand, l launcher, group []string) string {
	t.Helper()
	// The longest prefix the CLI knows. A word past it is an argument, unless
	// the last known command is a group with no action of its own.
	known := -1
	var h helpResult
	for k := len(l.words); k >= 0; k-- {
		r := help(t, l.binary, l.words[:k])
		want := append(append([]string{}, group...), l.words[:k]...)
		if r.ok && strings.Join(usagePath(r.text), " ") == strings.Join(want, " ") {
			known, h = k, r
			break
		}
	}
	name := strings.TrimSpace("capsulectl " + strings.Join(append(append([]string{}, group...), l.words[:max(known, 0)]...), " "))
	switch {
	case known < 0:
		return fmt.Sprintf("`%s`: the CLI has no command %q", strings.Join(c.words, " "), c.words[0])
	case known < len(l.words) && (groupOnly(h.text) || !takesArgs(h.text)):
		return fmt.Sprintf("`%s`: %q is not a command of `%s` (its --help lists: %s)", strings.Join(c.words, " "), l.words[known], name, subcommands(h.text))
	}
	var missing []string
	declared := declaredFlags(h.text)
	for _, f := range c.flags {
		if !declared[f] {
			missing = append(missing, f)
		}
	}
	if len(missing) > 0 {
		return fmt.Sprintf("`%s`: --help of `%s` does not list %s", strings.Join(c.words, " "), name, strings.Join(missing, ", "))
	}
	return ""
}

// groupOnly reports whether a --help text shows a command that only holds
// subcommands (cobra prints `x [command]` without `x [flags]`).
func groupOnly(text string) bool {
	usage := between2(text, "Usage:", "\n\n")
	return strings.Contains(usage, "[command]") && !strings.Contains(usage, "[flags]")
}

func between2(s, start, end string) string {
	i := strings.Index(s, start)
	if i < 0 {
		return ""
	}
	j := strings.Index(s[i:], end)
	if j < 0 {
		return s[i:]
	}
	return s[i : i+j]
}

var subcommandLine = regexp.MustCompile(`^  ([a-z][a-z0-9-]*)\s{2,}\S`)

// subcommands lists the commands a --help text offers: the indented
// `name  description` lines before its flags, grouped or not.
func subcommands(text string) string {
	var names []string
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "Flags:") {
			break
		}
		if m := subcommandLine.FindStringSubmatch(line); m != nil {
			names = append(names, m[1])
		}
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

func checkDocs(t *testing.T, cmds []docCommand) {
	t.Helper()
	require.NotEmpty(t, cmds, "no command found in the documents: the extraction is broken")
	for _, c := range cmds {
		assert.Empty(t, checkCommand(t, c), "%s", c.where)
	}
}

// specVerb is what a skill spec says about one verb that this check reads; the spec's
// format is capsule-evidence's (capsulectl/skills/SKILL-SPEC.md), rendered by its skillgen.
type specVerb struct {
	Name string   `yaml:"name"`
	Args []string `yaml:"args"`
}

// specCommands turns a spec's verbs into the commands its rendered files
// document: the verb's words, and the flags of its args.
func specCommands(t *testing.T, specPath string) []docCommand {
	t.Helper()
	raw, err := os.ReadFile(specPath)
	require.NoError(t, err)
	var spec struct {
		Verbs       []specVerb `yaml:"verbs"`
		ExpertVerbs []specVerb `yaml:"expert_verbs"`
	}
	require.NoError(t, yaml.Unmarshal(raw, &spec))
	require.NotEmpty(t, spec.Verbs, "%s names no verb", specPath)
	var cmds []docCommand
	for _, v := range append(append([]specVerb{}, spec.Verbs...), spec.ExpertVerbs...) {
		words := strings.Fields(v.Name)
		for _, w := range words {
			require.Regexp(t, wordRe, w, "verb %q", v.Name)
		}
		for _, args := range v.Args {
			c := docCommand{where: specPath + ": " + v.Name, words: words}
			for _, tok := range tokens(strings.SplitN(args, " -- ", 2)[0]) {
				if f := flagRe.FindString(tok); f != "" {
					c.flags = append(c.flags, f)
				}
			}
			cmds = append(cmds, c)
		}
		if len(v.Args) == 0 {
			cmds = append(cmds, docCommand{where: specPath + ": " + v.Name, words: words})
		}
	}
	return cmds
}

func markdownIn(t *testing.T, dir string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.md"))
	require.NoError(t, err)
	refs, err := filepath.Glob(filepath.Join(dir, "references", "*.md"))
	require.NoError(t, err)
	return append(files, refs...)
}

// TestDiscoverSkillCommandsMatchHelp: the discover plugin skill's spec and every
// command its files name resolve in the launchers' --help.
func TestDiscoverSkillCommandsMatchHelp(t *testing.T) {
	const dir = "skills/capsulectl-discover"
	cmds := specCommands(t, dir+"/spec.yaml")
	for _, f := range markdownIn(t, dir) {
		cmds = append(cmds, docCommands(t, f, false)...)
	}
	checkDocs(t, cmds)
}

// TestDiscoverGuardrailsStayVerbatim: the two `discover` guardrails are
// human-ruled (the PM ruling on capsule-cli#742, comment 7494394770), and the
// plugin is installed by the operator. Editing the spec and rendering again
// passes the drift check, so the wording is pinned here.
func TestDiscoverGuardrailsStayVerbatim(t *testing.T) {
	for _, name := range []string{"SKILL.md", "AGENTS.md"} {
		body := readFile(t, "skills/capsulectl-discover/"+name)
		assert.Contains(t, body, "- run `discover` against a scope file supplied by the operator\n", name)
		assert.Contains(t, body, "- Stop and ask a human before `discover` traverses a root not already authorized by the scope file.\n", name)
		assert.Contains(t, body, "`capsulectl plugin install ./capsulectl-discover`", name)
		assert.Contains(t, body, "installed by the operator, never by you", name)
	}
}

// TestDealSkillCommandsMatchHelp: the deal skill's tables and reference name
// deal, book and core commands; each is checked against the launcher that owns it.
func TestDealSkillCommandsMatchHelp(t *testing.T) {
	var cmds []docCommand
	refs, err := filepath.Glob(repoRoot + "/skills/deal/references/*.md")
	require.NoError(t, err)
	for _, f := range append([]string{repoRoot + "/skills/deal/SKILL.md", repoRoot + "/skills/deal/AGENTS.md"}, refs...) {
		cmds = append(cmds, docCommands(t, f, true)...)
	}
	checkDocs(t, cmds)
}

// TestReportSkillCommandsMatchHelp: the report skill's SKILL.md and AGENTS.md.
func TestReportSkillCommandsMatchHelp(t *testing.T) {
	var cmds []docCommand
	for _, f := range []string{"SKILL.md", "AGENTS.md"} {
		cmds = append(cmds, docCommands(t, repoRoot+"/skills/evidencebook-report/"+f, true)...)
	}
	checkDocs(t, cmds)
}

// The check itself must fail on a skill that drifted from the CLI, and pass
// on the same shapes written correctly.
func TestDocsDriftCheckCatchesDrift(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "SKILL.md")
	body := "Run `capsulectl verify --bundle FILE`, then `capsulectl verify --no-such-flag`.\n" +
		"Then `capsulectl nosuchverb --profile x`, `capsulectl cll appnd --capsule F`,\n" +
		"and a span that breaks `capsulectl cll\nlist --nope-wrapped`.\n\n" +
		"A prose `deal report --deal ID\nwrapped --nope-prose` and `capsulectl --bogus-lead verify`, `capsulectl --bogus-val NAME verify`, `capsulectl --bogus-two NAME --profile deal verify` and `capsulectl --profile=deal deal settle --deal ID` and `capsulectl offer --input F`.\n\n| Command |\n|---|\n| `deal nosuchdealverb` |\n| `deal offer cancle` |\n| `deal offer --pack X` |\n| `verify --nope-table` |\n\n" +
		"```\ncapsulectl cll list --profile NAME\ncapsulectl --profile deal deal settle \\\n  --no-such-continued\ncapsulectl cll list --nope\n```\n"
	require.NoError(t, os.WriteFile(doc, []byte(body), 0o600))
	var problems []string
	for _, c := range docCommands(t, doc, true) {
		if p := checkCommand(t, c); p != "" {
			problems = append(problems, p)
		}
	}
	joined := strings.Join(problems, "\n")
	require.Len(t, problems, 15, "%v", problems)
	for _, want := range []string{
		"--no-such-flag", "--nope-prose", "--bogus-lead", "--bogus-val", "--bogus-two", `"offer" is not a command`, `"nosuchverb" is not a command`, `"appnd" is not a command`, "--nope-wrapped",
		`"nosuchdealverb" is not a command`, `"cancle" is not a command`, "--pack", "--nope-table", "--no-such-continued",
	} {
		assert.Contains(t, joined, want)
	}
	assert.NotContains(t, joined, "does not list --profile")
}

// A document that names only commands and flags the CLI has passes.
func TestDocsDriftCheckAcceptsCorrectDocs(t *testing.T) {
	doc := filepath.Join(t.TempDir(), "SKILL.md")
	body := "| Command |\n|---|\n| `deal offer --input FILE`, `deal offer cancel OFFER` |\n| `verify --bundle`, `book report build` |\n\n" +
		"```\ncapsulectl --profile deal deal settle \\\n  --deal ID\n```\n"
	require.NoError(t, os.WriteFile(doc, []byte(body), 0o600))
	cmds := docCommands(t, doc, true)
	require.Len(t, cmds, 5)
	for _, c := range cmds {
		assert.Empty(t, checkCommand(t, c), "%v", c)
	}
}
