package deal

import (
	"bytes"
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func layeredHelp(t *testing.T, args ...string) string {
	t.Helper()
	root := LayeredHelp(VerbsFirst(cli.NewCommandWith(DealGroup())))
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(append([]string{"deal"}, args...))
	require.NoError(t, root.Execute(), strings.Join(args, " "))
	return out.String()
}

func lineCount(page string) int { return strings.Count(page, "\n") }

func TestHelpShowsTheFirstPage(t *testing.T) {
	for _, verb := range []string{"note", "settle", "report"} {
		page := layeredHelp(t, verb, "--help")
		assert.Equal(t, helpPage(verb), page, verb)
		assert.Less(t, lineCount(page), 45, verb)
		last := page[strings.LastIndex(strings.TrimSuffix(page, "\n"), "\n")+1:]
		assert.True(t, strings.HasPrefix(last, "All arguments"), verb)
		assert.True(t, strings.HasSuffix(last, "`capsulectl deal "+verb+" --help all`\n"), verb)
		assert.Equal(t, page, layeredHelp(t, verb, "-h"), verb)
	}
}

func TestHelpShowsTheNoteKindsPage(t *testing.T) {
	named := regexp.MustCompile(`note --kind ([a-z]+) --help`).FindAllStringSubmatch(helpPage("note"), -1)
	require.Len(t, named, 12)
	for _, m := range named {
		page := layeredHelp(t, "note", "--kind", m[1], "--help")
		assert.Equal(t, helpPage("note."+m[1]), page, m[1])
		assert.NotEmpty(t, page, m[1])
		assert.Less(t, lineCount(page), 130, m[1])
		assert.True(t, strings.HasSuffix(page, "All arguments: `capsulectl deal note --help all`\n"), m[1])
	}
	for kind := range oldDealKinds {
		assert.Equal(t, helpPage("note.all"), layeredHelp(t, "note", "--kind", kind, "--help"), kind)
	}
	assert.Equal(t, helpPage("note"), layeredHelp(t, "note", "--kind", "no-such-kind", "--help"))
}

// Every flag of the three commands is on one of their written pages, and
// `--help all` lists it.
func TestEveryArgumentIsOnAPage(t *testing.T) {
	deal := DealGroup()
	files, err := fs.Glob(helpPages, "assets/help/*.md")
	require.NoError(t, err)
	for _, verb := range []string{"note", "settle", "report"} {
		var written strings.Builder
		for _, file := range files {
			name := strings.TrimSuffix(strings.TrimPrefix(file, "assets/help/"), ".md")
			if name == verb || strings.HasPrefix(name, verb+".") {
				written.WriteString(helpPage(name))
			}
		}
		all := layeredHelp(t, verb, "--help", "all")
		assert.True(t, strings.HasPrefix(all, helpPage(verb+".all")), verb)
		cmd, _, err := deal.Find([]string{verb})
		require.NoError(t, err)
		require.Equal(t, verb, cmd.Name())
		cmd.LocalFlags().VisitAll(func(f *pflag.Flag) {
			if f.Hidden || f.Name == "help" {
				return
			}
			named := regexp.MustCompile(`--` + regexp.QuoteMeta(f.Name) + `([^a-z-]|$)`)
			assert.Regexp(t, named, written.String(), "%s --%s", verb, f.Name)
			assert.Regexp(t, named, all, "%s --help all: --%s", verb, f.Name)
		})
	}
}

// Other commands keep their help.
func TestHelpOfOtherCommandsIsUnchanged(t *testing.T) {
	assert.Contains(t, layeredHelp(t, "agree", "--help"), "Usage:")
	var note *cobra.Command
	note, _, err := DealGroup().Find([]string{"note"})
	require.NoError(t, err)
	assert.Contains(t, layeredHelp(t, "note", "--help", "all"), note.Short)
}
